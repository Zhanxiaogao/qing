// Package socks5 实现一个精简但完整的 SOCKS5 代理服务器。
//
// 支持的 SOCKS5 特性：
// - NO AUTH 与 RFC 1929 用户名/口令认证
// - CONNECT 命令（TCP）：交给 proxy.Server.ServeSOCKSTunnel 复用 MITM 主流程
// - BIND 命令（TCP 反向连接，RFC 1928 §4/§6）：监听临时端口并完成两次应答后转发
// - UDP ASSOCIATE：交给 proxy.Server.StartUDPAssociate 中继
// - IPv4 / IPv6 / 域名 地址类型
//
// 起，CONNECT 隧道不再由本包自己做 Dial + io.Copy：
// proxy.Server 会接管连接，因此 SOCKS 通道内也能看到明文 URL / 请求头 / 请求体。
// 未注入 TunnelHandler 时（独立内核/单测）仍保留旧的纯隧道行为。
package socks5

import (
	"bufio"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"qing/core/internal/certmgr"
	"qing/core/internal/sysnet"
)

// FlowSink 用于把捕获到的流量上报给上层（与 proxy.Flow 的发布通道对接）。
type FlowSink interface {
	// OnTunnelOpen 在隧道建立成功时调用，创建并上屏一条会话，返回其 ID。
	OnTunnelOpen(clientAddr, target string) string
	// OnTunnelClose 在隧道关闭时调用：按 ID 更新字节数/时长并再次推送。
	OnTunnelClose(id string, upBytes, downBytes int64, d time.Duration, errMsg string)
}

// TunnelHandler 由 proxy.Server 实现：
// SOCKS CONNECT 成功后把连接交给它，复用 HTTP 代理同一条 MITM / 明文解析 /
// 降级盲转发流水线。未注入时退回旧的「纯隧道」行为（仅测试/独立内核使用）。
type TunnelHandler interface {
	// SOCKSPreflight 在建连前判定拦截名单 / 网关 L4。
	SOCKSPreflight(host, clientAddr, proxyProto string) (block, bypass bool, reason string)
	// DialSOCKSTarget 在**回成功应答之前**拨号目标。
	//
	// 为什么提前：旧实现先回 0x00 再拨号，目标拒绝时客户端看到的是「成功后被 reset」，
	// 无法区分「代理不通」与「目标拒绝」。提前拨号后可以回真正的 0x03/0x04/0x05/0x06。
	// 代价是每条连接多一个 RTT —— 用拨出来的这条连接复用给裸 TCP / 明文分支来抵消。
	DialSOCKSTarget(host string, port int, clientAddr string) (net.Conn, error)
	// ServeSOCKSTunnel 接管一条已回成功应答的 SOCKS 隧道（阻塞到隧道结束）。
	// pre 为 DialSOCKSTarget 的返回值，可能为 nil（测试或降级路径）。
	ServeSOCKSTunnel(conn net.Conn, pre net.Conn, host string, port int, proxyProto string, bypass bool)
}

// 见 SPEC/ref §2
// 任一字段为 nil 表示该项不限制。HTTP 代理与 SOCKS5 共用同一份策略，避免两个端口松紧不一。
type AccessPolicy struct {
	// AllowClient 判断来源地址（"ip:port"）是否允许使用代理；nil = 不限制。
	AllowClient func(remoteAddr string) bool
	// Credentials 返回 SOCKS5 用户名/口令；user 为空 = 不认证。
	Credentials func() (user, pass string)
	// AllowTarget 判断目标主机是否允许访问（A13 域名拦截名单）；nil = 不限制。
	// 返回 false 时按 SOCKS5 的「connection not allowed by ruleset」应答。
	AllowTarget func(host string) bool
}

// Server 是 SOCKS5 代理服务器。
type Server struct {
	mu      sync.Mutex
	addr    string
	certMgr *certmgr.Manager
	ln      net.Listener
	sink    FlowSink
	policy  atomic.Value // *AccessPolicy 只读快照
	handler atomic.Value // TunnelHandler（nil = 旧版纯隧道）

	// hsTimeout 握手阶段的读超时；0 = 用包级默认 handshakeTimeout。
	// 留成字段只是为了**测试能注入小值**（否则验证"静默连接会被踢掉"要等 30 秒）。
	hsTimeout time.Duration
	// bindTimeout BIND 命令等待远端回连的超时；0 = 默认 defaultBindTimeout（60s）。
	bindTimeout time.Duration
}

const defaultBindTimeout = 60 * time.Second

func (s *Server) bindAcceptTimeout() time.Duration {
	if s.bindTimeout > 0 {
		return s.bindTimeout
	}
	return defaultBindTimeout
}

// handshakeTimeout 是握手阶段（读版本字节 / 认证子协商 / 请求行）的读超时。
//
// P2-c：此前握手全程没有任何 deadline —— 一个连上却不发字节的
// 客户端就能把 handleConn 的 goroutine **永久**挂住（每连接一个 goroutine + 一个 fd），
// 属于慢速资源耗尽。真实客户端连上后会立刻发出问候，30 秒对握手绰绰有余。
//
// ⚠ 只约束**握手**：请求读完后必须 clearHandshakeDeadline 解除，
// 否则长连接隧道（一次下载/上传可能持续几分钟）会在 30 秒处被无声掐断。
const handshakeTimeout = 30 * time.Second

// handshakeTimeout 返回本实例实际使用的握手超时。
func (s *Server) handshakeTimeout() time.Duration {
	if s.hsTimeout > 0 {
		return s.hsTimeout
	}
	return handshakeTimeout
}

// armHandshakeDeadline 给连接装上握手读超时。
func (s *Server) armHandshakeDeadline(conn net.Conn) {
	_ = conn.SetReadDeadline(time.Now().Add(s.handshakeTimeout()))
}

// clearHandshakeDeadline 解除握手读超时。握手一读完就调用 ——
// 之后进入长连接转发，绝不能带着 deadline。
func clearHandshakeDeadline(conn net.Conn) {
	_ = conn.SetReadDeadline(time.Time{})
}

// SetAccessPolicy 注入访问控制策略；传 nil 表示不限制（默认）。
func (s *Server) SetAccessPolicy(p *AccessPolicy) { s.policy.Store(p) }

// SetTunnelHandler 注入隧道接管器（通常为 proxy.Server）。传 nil 退回纯隧道。
func (s *Server) SetTunnelHandler(h TunnelHandler) {
	if h == nil {
		s.handler.Store(TunnelHandler(nil))
		return
	}
	s.handler.Store(h)
}

func (s *Server) tunnelHandler() TunnelHandler {
	v, _ := s.handler.Load().(TunnelHandler)
	return v
}

// ServeConn 处理一条已经 accept 的连接（供单端口协议复用调用）。
// 内部按首字节分发 SOCKS4/4a/5，与独立监听时的行为完全一致。
func (s *Server) ServeConn(conn net.Conn) { s.handleConn(conn) }

// allowClient 判断来源是否放行（无策略 = 放行）。
func (s *Server) allowClient(remoteAddr string) bool {
	p, _ := s.policy.Load().(*AccessPolicy)
	if p == nil || p.AllowClient == nil {
		return true
	}
	return p.AllowClient(remoteAddr)
}

// targetAllowed 判断目标主机是否允许（无策略 = 放行）。
func (s *Server) targetAllowed(host string) bool {
	p, _ := s.policy.Load().(*AccessPolicy)
	if p == nil || p.AllowTarget == nil {
		return true
	}
	return p.AllowTarget(host)
}

// credentials 取当前配置的用户名/口令（无策略或未配置 = 不认证）。
func (s *Server) credentials() (string, string) {
	p, _ := s.policy.Load().(*AccessPolicy)
	if p == nil || p.Credentials == nil {
		return "", ""
	}
	return p.Credentials()
}

// halfCloseWrite 只关闭连接的写方向（TCP 半关闭），保留读方向继续收数据。
// 返回 false 表示底层不支持半关闭，调用方应回落到「整条关闭」。
func halfCloseWrite(c net.Conn) bool {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite() == nil
	}
	return false
}

// New 创建 SOCKS5 服务器。sink 可为 nil（不记录隧道流）。
func New(addr string, cm *certmgr.Manager, sink FlowSink) *Server {
	return &Server{addr: addr, certMgr: cm, sink: sink}
}

// StartAt 在指定地址启动监听（阻塞）。用于运行时切换端口/网卡。
func (s *Server) StartAt(addr string) error {
	ln, err := sysnet.ListenTCP(addr)
	if err != nil {
		return fmt.Errorf("SOCKS5 监听 %s 失败: %w", addr, err)
	}
	s.ln = ln
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go s.handleConn(conn) // 按版本字节分发 SOCKS4/4a/5
	}
}

// Restart 切换到新的监听地址：先关旧监听，再异步启动新的。
func (s *Server) Restart(newAddr string) {
	s.Close()
	s.addr = newAddr
	go func() {
		if err := s.StartAt(newAddr); err != nil {
			// 端口切换时旧 accept 会正常返回，忽略非致命错误
			_ = err
		}
	}()
}

// StartBackground 同步绑定监听地址后，在后台运行 accept 循环。
//
// 与异步 Restart 的关键区别：
// - 绑定同步完成并带重试（Windows 下刚关闭的监听端口可能短暂无法立即复用），
// 调用方返回 nil 即代表端口已在监听，可以安全地把系统代理指向它；
// - 绑定最终失败时错误上抛，不再被静默吞掉（旧实现失败后系统代理指向死端口，
// 表现为整机断网、内核未连接）。
func (s *Server) StartBackground(addr string) error {
	var ln net.Listener
	var err error
	deadline := time.Now().Add(3 * time.Second)
	for {
		ln, err = sysnet.ListenTCP(addr)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("SOCKS5 监听 %s 失败: %w", addr, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.mu.Lock()
	s.addr = addr
	s.ln = ln
	s.mu.Unlock()
	go func() {
		for {
			conn, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go s.handleConn(conn)
		}
	}()
	return nil
}

// Start 启动监听（阻塞），使用构造时的地址。
func (s *Server) Start() error {
	ln, err := sysnet.ListenTCP(s.addr)
	if err != nil {
		return fmt.Errorf("SOCKS5 监听 %s 失败: %w", s.addr, err)
	}
	s.ln = ln
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go s.handleConn(conn) // 按版本字节分发 SOCKS4/4a/5
	}
}

// Close 停止监听。
func (s *Server) Close() error {
	s.mu.Lock()
	ln := s.ln
	s.ln = nil
	s.mu.Unlock()
	if ln != nil {
		return ln.Close()
	}
	return nil
}

const (
	methodNoAuth   = 0x00
	methodUserPass = 0x02
)

// hasMethod 判断客户端声明的认证方式列表里是否包含 m。
func hasMethod(methods []byte, m byte) bool {
	for _, v := range methods {
		if v == m {
			return true
		}
	}
	return false
}

// readSOCKS5UserPass 完成 RFC 1929 用户名/口令子协商。
// 校验失败时回写 0x01 0x01 并返回 false（调用方直接断开）。
func readSOCKS5UserPass(br *bufio.Reader, conn net.Conn, wantUser, wantPass string) bool {
	ver, err := br.ReadByte()
	if err != nil || ver != 0x01 {
		return false
	}
	ulen, err := br.ReadByte()
	if err != nil {
		return false
	}
	ub := make([]byte, ulen)
	if _, err := io.ReadFull(br, ub); err != nil {
		return false
	}
	plen, err := br.ReadByte()
	if err != nil {
		return false
	}
	pb := make([]byte, plen)
	if _, err := io.ReadFull(br, pb); err != nil {
		return false
	}
	// 常量时间比较，避免时序侧信道
	uOK := subtle.ConstantTimeCompare(ub, []byte(wantUser)) == 1
	pOK := subtle.ConstantTimeCompare(pb, []byte(wantPass)) == 1
	if uOK && pOK {
		conn.Write([]byte{0x01, 0x00})
		return true
	}
	conn.Write([]byte{0x01, 0x01})
	return false
}

// UDPAssociation 是一次 SOCKS5 UDP ASSOCIATE 的句柄。
// Stop 在控制连接断开时调用，关闭中继 socket 与会话。
type UDPAssociation struct {
	RelayAddr *net.UDPAddr
	Stop      func()
}

// UDPHandler 由 proxy.Server 实现：绑定 UDP 中继 socket 并开始转发。
type UDPHandler interface {
	StartUDPAssociate(ctrl net.Conn, clientIP net.IP, clientPort int, proxyProto string) (*UDPAssociation, error)
}

// bufferedConn 把「已经预读进 bufio 的字节」交回给上层隧道处理。
// SOCKS 握手用的 bufio.Reader 可能已经把客户端首个业务包读进来了；
// 不包一层的话，MITM/裸 TCP 会丢掉这几百字节，表现为握手随机失败。
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *bufferedConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return fmt.Errorf("底层连接不支持 CloseWrite")
}

// writeSOCKS5AddrReply 回 SOCKS5 应答（REP + BND.ADDR + BND.PORT）。
// writeSOCKS5ReplyIP 回 SOCKS5 应答（REP + BND.ADDR + BND.PORT）。
func writeSOCKS5ReplyIP(conn net.Conn, rep byte, ip net.IP, port int) {
	out := []byte{0x05, rep, 0x00}
	switch {
	case ip == nil:
		out = append(out, 0x01, 0, 0, 0, 0, 0, 0)
	case ip.To4() != nil:
		out = append(out, 0x01)
		out = append(out, ip.To4()...)
	default:
		out = append(out, 0x04)
		out = append(out, ip.To16()...)
	}
	if ip != nil {
		var pb [2]byte
		binary.BigEndian.PutUint16(pb[:], uint16(port))
		out = append(out, pb[:]...)
	}
	_, _ = conn.Write(out)
}

// replyForDialError 把拨号错误映射成 RFC 1928 的 REP 码。
//
// 语义对齐真实 SOCKS 服务器：客户端据此能区分「目标拒绝」（0x05）与「网络不可达」（0x03），
// 而不是旧实现的「先成功、随后连接被 reset」。
// ReplyCoder 由上层（proxy）的拨号错误实现，用来把「上游代理怎么拒绝的」翻译成 SOCKS REP 码。
//
// 为什么用接口而不是直接 import proxy：socks5 不能反向依赖 proxy（会成环）。
type ReplyCoder interface {
	SOCKSReplyCode() byte
}

func replyForDialError(err error) byte {
	if err == nil {
		return 0x00
	}
	// 上游代理拒绝时带回来的原 REP（0x02/0x05/0x03…）优先：那是目标/代理的真实语义。
	var rc ReplyCoder
	if errors.As(err, &rc) {
		return rc.SOCKSReplyCode()
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return 0x04 // host unreachable：域名解析不出来，客户端重试别的目标没有意义
	}
	// Windows 的 WSA 错误码要单独认：本机实测 dial 拒绝时是 syscall.Errno(10061)，
	// 而 syscall.ECONNREFUSED 在 Windows 上等于 536870934（WSAE* 的映射值），
	// errors.Is 根本匹配不到 —— 只写 errors.Is 会把「连接被拒绝」误报成 0x01。
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch int(errno) {
		case 10061:
			return 0x05 // WSAECONNREFUSED
		case 10051:
			return 0x03 // WSAENETUNREACH
		case 10065:
			return 0x04 // WSAEHOSTUNREACH
		case 10060:
			return 0x06 // WSAETIMEDOUT
		}
	}
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return 0x05
	case errors.Is(err, syscall.ENETUNREACH):
		return 0x03
	case errors.Is(err, syscall.EHOSTUNREACH):
		return 0x04
	case errors.Is(err, os.ErrDeadlineExceeded):
		return 0x06 // TTL expired：超时在 SOCKS 语义里最贴近
	}
	return 0x01 // general SOCKS server failure
}

func writeSOCKS5AddrReply(conn net.Conn, rep byte, addr *net.UDPAddr) {
	if addr == nil {
		writeSOCKS5ReplyIP(conn, rep, nil, 0)
		return
	}
	writeSOCKS5ReplyIP(conn, rep, addr.IP, addr.Port)
}

// handle 处理一个 SOCKS5 客户端连接。
//
// 调用方（handleConn）已在进入前装上握手读超时；本函数在请求读完、
// 进入转发之前解除它（clearHandshakeDeadline）。
func (s *Server) handle(conn net.Conn) {
	defer conn.Close()
	start := time.Now()
	br := bufio.NewReader(conn)

	// ---- 1) 握手：版本 + 认证方法 ----
	ver, err := br.ReadByte()
	if err != nil || ver != 0x05 {
		return
	}
	nMethods, err := br.ReadByte()
	if err != nil {
		return
	}
	methods := make([]byte, nMethods)
	if _, err := io.ReadFull(br, methods); err != nil {
		return
	}
	// 补齐：配置了账号就走 RFC 1929 用户名/口令认证，否则沿用 NO AUTH。
	if user, pass := s.credentials(); user != "" {
		if !hasMethod(methods, methodUserPass) {
			// 客户端没提供「用户名/口令」方式 → 无可用认证方式
			conn.Write([]byte{0x05, 0xFF})
			return
		}
		conn.Write([]byte{0x05, methodUserPass})
		if !readSOCKS5UserPass(br, conn, user, pass) {
			return
		}
	} else {
		conn.Write([]byte{0x05, methodNoAuth})
	}

	// ---- 2) 请求：命令 + 地址 ----
	reqVer, err := br.ReadByte()
	if err != nil || reqVer != 0x05 {
		return
	}
	cmd, err := br.ReadByte()
	if err != nil {
		return
	}
	if _, err := br.ReadByte(); err != nil { // RSV
		return
	}
	atyp, err := br.ReadByte()
	if err != nil {
		return
	}

	// 地址字段一律 io.ReadFull 并**检查返回值**：
	// 原先忽略错误时，短读会把「零值数组」当成地址用 —— 例如 IPv4 只到了 2/4 字节，
	// host 会变成 "0.0.0.0"，于是「拨号到一个无意义地址并把它上屏」，
	// 真正的错因（客户端半途断开 / 发的是坏包）反而被藏起来。
	var host string
	switch atyp {
	case 0x01: // IPv4
		b := make([]byte, 4)
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		host = net.IP(b).String()
	case 0x03: // 域名
		l, err := br.ReadByte()
		if err != nil {
			return
		}
		b := make([]byte, l)
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		host = string(b)
	case 0x04: // IPv6
		b := make([]byte, 16)
		if _, err := io.ReadFull(br, b); err != nil {
			return
		}
		host = net.IP(b).String()
	default:
		return
	}

	portB := make([]byte, 2)
	if _, err := io.ReadFull(br, portB); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portB)
	target := net.JoinHostPort(host, fmt.Sprintf("%d", port))

	// 握手（含请求行）已读完 —— 立刻解除读超时，之后是长连接转发（P2-c）。
	clearHandshakeDeadline(conn)

	// ：UDP ASSOCIATE（RFC 1928 §7）。
	// 控制连接只负责保活；真正的数据报走 relay socket。
	if cmd == 0x03 {
		if h, ok := s.tunnelHandler().(UDPHandler); ok {
			clientIP := net.ParseIP(host)
			if clientIP == nil || clientIP.IsUnspecified() {
				if ra, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
					clientIP = ra.IP
				}
			}
			assoc, err := h.StartUDPAssociate(conn, clientIP, int(port), "socks5")
			if err != nil {
				conn.Write([]byte{0x05, 0x01, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
				return
			}
			writeSOCKS5AddrReply(conn, 0x00, assoc.RelayAddr)
			// RFC 1928：关联一直活到控制连接关闭。
			_, _ = io.Copy(io.Discard, br)
			if assoc.Stop != nil {
				assoc.Stop()
			}
			return
		}
		conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	// BIND（RFC 1928 §4 / §6，FTP 主动模式 / P2P 反向连接）：
	// 1) 在与客户端同网段的本地 IP 上监听临时端口，回第一次应答（BND.ADDR / BND.PORT）；
	// 2) 等待远端主动连入（带 bindAcceptTimeout 保护），收到连接后立即关闭监听；
	// 3) 回第二次应答（对端 IP / Port），随后进入双向转发（接入 TunnelHandler 或纯转发）。
	if cmd == 0x02 {
		s.handleBind(conn, br, host, start)
		return
	}

	if cmd != 0x01 { // 仅支持 CONNECT (0x01) / BIND (0x02) / UDP ASSOCIATE (0x03)
		conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	// A13：域名拦截名单。
	// 判定放在**建连之前** —— 被拦的目标一个字节都不发出去；应答用 0x02
	// （connection not allowed by ruleset），这是 SOCKS5 里语义最贴的拒绝码。
	if !s.targetAllowed(host) {
		conn.Write([]byte{0x05, 0x02, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}

	// ：交给 proxy.Server 的隧道主流程（MITM / 明文解析 / 裸 TCP / 二级代理）。
	// 这是「SOCKS5 抓不到明文」的根治点：不再在这里 Dial + io.Copy。
	if h := s.tunnelHandler(); h != nil {
		clientAddr := ""
		if ra := conn.RemoteAddr(); ra != nil {
			clientAddr = ra.String()
		}
		block, bypass, _ := h.SOCKSPreflight(host, clientAddr, "socks5")
		if block {
			conn.Write([]byte{0x05, 0x02, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
			return
		}
		// ：先拨号，再回成功应答。
		// 失败时回真正的 REP 码，而不是「先 0x00、随后被 reset」。
		pre, derr := h.DialSOCKSTarget(host, int(port), clientAddr)
		if derr != nil {
			log.Printf("SOCKS5 拨号失败 target=%s rep=0x%02x err=%v", target, replyForDialError(derr), derr)
			writeSOCKS5ReplyIP(conn, replyForDialError(derr), nil, 0)
			return
		}
		// BND.ADDR/PORT 用真实本地地址（对齐 RFC 1928；客户端一般不依赖，但这样才正确）。
		if ta, ok := pre.LocalAddr().(*net.TCPAddr); ok {
			writeSOCKS5ReplyIP(conn, 0x00, ta.IP, ta.Port)
		} else {
			writeSOCKS5ReplyIP(conn, 0x00, nil, 0)
		}
		h.ServeSOCKSTunnel(&bufferedConn{Conn: conn, r: br}, pre, host, int(port), "socks5", bypass)
		return
	}

	// ---- 3) 建立到目标的连接（无 TunnelHandler 时的旧路径）----
	upstream, err := net.DialTimeout("tcp", target, 10*time.Second)
	if err != nil {
		conn.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer upstream.Close()

	// 应答成功
	conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})

	// 隧道建立即上屏（长连接 keep-alive 期间也能看到会话，而非等关闭才冒出来）
	tunnelID := ""
	if s.sink != nil {
		tunnelID = s.sink.OnTunnelOpen(conn.RemoteAddr().String(), target)
	}

	// ---- 4) 转发（带双向计数）----
	// 修复（同 proxy BUG-1）：原实现只等一个方向的 io.Copy 就返回并关闭 upstream，
	// 另一方向的 goroutine 永久阻塞 → goroutine 与连接双泄漏；同时 up/down 在
	// goroutine 中写入、在主流程读取，存在数据竞争。
	// 现在用原子计数 + Once 关两端 + WaitGroup 等待两个方向都退出。
	var up, down int64
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = upstream.Close()
			_ = conn.Close()
		})
	}
	var wg sync.WaitGroup
	upDone := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer close(upDone)
		n, cerr := io.Copy(upstream, br)
		atomic.AddInt64(&up, n)
		// 修复（与 proxy 的 T1 同一缺陷类）：单向 EOF 只半关闭对端写方向。
		// 原实现「任一方向结束就 closeBoth」—— 客户端发完请求就 shutdown(SHUT_WR)
		// 的场景很常见，这会把「下载方向」一起掐断，表现为大文件下载被腰斩。
		if cerr != nil || !halfCloseWrite(upstream) {
			closeBoth()
		}
	}()
	go func() {
		defer wg.Done()
		n, _ := io.Copy(conn, upstream)
		atomic.AddInt64(&down, n)
		if !halfCloseWrite(conn) {
			closeBoth()
		} else {
			<-upDone // 下载方向结束，但客户端可能还在上传：等另一方向也结束再彻底关闭
		}
	}()
	wg.Wait()

	if s.sink != nil && tunnelID != "" {
		s.sink.OnTunnelClose(tunnelID,
			atomic.LoadInt64(&up), atomic.LoadInt64(&down), time.Since(start), "")
	}
}

// handleBind 实现 RFC 1928 SOCKS5 BIND 命令（0x02）。
func (s *Server) handleBind(conn net.Conn, br *bufio.Reader, dstHost string, start time.Time) {
	checkHost := dstHost
	if ip := net.ParseIP(dstHost); ip != nil && ip.IsUnspecified() {
		checkHost = ""
	}
	if checkHost != "" && !s.targetAllowed(checkHost) {
		writeSOCKS5ReplyIP(conn, 0x02, nil, 0)
		return
	}
	bypass := false
	h := s.tunnelHandler()
	if h != nil && checkHost != "" {
		clientAddr := ""
		if ra := conn.RemoteAddr(); ra != nil {
			clientAddr = ra.String()
		}
		block, bp, _ := h.SOCKSPreflight(checkHost, clientAddr, "socks5-bind")
		if block {
			writeSOCKS5ReplyIP(conn, 0x02, nil, 0)
			return
		}
		bypass = bp
	}

	bindIP := net.IPv4zero
	if la, ok := conn.LocalAddr().(*net.TCPAddr); ok && la.IP != nil {
		bindIP = la.IP
	}
	ln, err := net.ListenTCP("tcp", &net.TCPAddr{IP: bindIP, Port: 0})
	if err != nil {
		writeSOCKS5ReplyIP(conn, 0x01, nil, 0)
		return
	}
	defer ln.Close()

	la, _ := ln.Addr().(*net.TCPAddr)
	if la == nil {
		writeSOCKS5ReplyIP(conn, 0x01, nil, 0)
		return
	}
	// 第一次应答：告知客户端代理已监听的 IP 与端口
	writeSOCKS5ReplyIP(conn, 0x00, la.IP, la.Port)

	// 等待远端连入（带超时，防止僵尸监听泄漏）
	_ = ln.SetDeadline(time.Now().Add(s.bindAcceptTimeout()))
	peerConn, aerr := ln.AcceptTCP()
	_ = ln.Close()
	if aerr != nil {
		rep := replyForDialError(aerr)
		if errors.Is(aerr, os.ErrDeadlineExceeded) {
			rep = 0x06
		}
		writeSOCKS5ReplyIP(conn, rep, nil, 0)
		return
	}

	peerIP := net.IPv4zero
	peerPort := 0
	peerHost := ""
	if pa, ok := peerConn.RemoteAddr().(*net.TCPAddr); ok && pa != nil {
		peerIP = pa.IP
		peerPort = pa.Port
		peerHost = pa.IP.String()
	}
	// 第二次应答：告知客户端实际连入的远端 IP 与端口
	writeSOCKS5ReplyIP(conn, 0x00, peerIP, peerPort)

	// 若注入了 TunnelHandler，则接入统一抓包隧道流水线（可捕获明文 / TLS / 原始 TCP 流）。
	if h != nil {
		targetHost := peerHost
		if checkHost != "" {
			targetHost = checkHost
		}
		h.ServeSOCKSTunnel(&bufferedConn{Conn: conn, r: br}, peerConn, targetHost, peerPort, "socks5-bind", bypass)
		return
	}

	defer peerConn.Close()
	target := net.JoinHostPort(peerHost, fmt.Sprintf("%d", peerPort))
	tunnelID := ""
	if s.sink != nil {
		tunnelID = s.sink.OnTunnelOpen(conn.RemoteAddr().String(), target)
	}
	var up, down int64
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = peerConn.Close()
			_ = conn.Close()
		})
	}
	var wg sync.WaitGroup
	upDone := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		defer close(upDone)
		n, cerr := io.Copy(peerConn, br)
		atomic.AddInt64(&up, n)
		if cerr != nil || !halfCloseWrite(peerConn) {
			closeBoth()
		}
	}()
	go func() {
		defer wg.Done()
		n, _ := io.Copy(conn, peerConn)
		atomic.AddInt64(&down, n)
		if !halfCloseWrite(conn) {
			closeBoth()
		} else {
			<-upDone
		}
	}()
	wg.Wait()
	if s.sink != nil && tunnelID != "" {
		s.sink.OnTunnelClose(tunnelID, atomic.LoadInt64(&up), atomic.LoadInt64(&down), time.Since(start), "")
	}
}
