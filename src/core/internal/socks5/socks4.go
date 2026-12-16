// SOCKS4/4a 兼容（jfix6）。
//
// 背景：Windows WinINET（IE/资源管理器/大量传统 Win32 程序）对 socks 代理
// 只实现了 SOCKS4 协议；若服务端只支持 SOCKS5，开启系统代理后这些程序的
// 请求会在版本字节处被断开，表现为整机网络不可用。本文件让服务端在同一
// 端口同时兼容 SOCKS4、SOCKS4a（域名扩展）与原有的 SOCKS5。
package socks5

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const socks4Version = 0x04

// handleConn 读取协议版本字节并分发：
// - 0x05 → 原有 SOCKS5 处理（版本字节回填给读取方）
// - 0x04 → SOCKS4/4a
// - 其他 → 直接关闭
func (s *Server) handleConn(conn net.Conn) {
	// 补齐：来源白名单（HTTP 代理与 SOCKS5 共用同一份策略）。
	// 放在读版本字节之前 —— 被拒的连接一个字节都不该被解析。
	if !s.allowClient(conn.RemoteAddr().String()) {
		conn.Close()
		return
	}
	// P2-c：握手阶段必须有读超时 —— 否则一个「连上但不发字节」的
	// 客户端就能把本 goroutine 永久挂住（每连接一个 goroutine + 一个 fd）。
	// 读版本字节、SOCKS4/5 的请求行都在这个窗口内；进入转发前各自解除。
	s.armHandshakeDeadline(conn)
	br := bufio.NewReader(conn)
	ver, err := br.ReadByte()
	if err != nil {
		conn.Close()
		return
	}
	client := &versionConn{Conn: conn, r: br, first: ver}
	switch ver {
	case 0x05:
		s.handle(client)
	case socks4Version:
		s.handleSOCKS4(client)
	default:
		client.Close()
	}
}

// CloseWrite 透传到内层连接：versionConn 包装了 net.Conn，会吃掉 CloseWrite 能力，
// 若不显式转发，半关闭优化会在 SOCKS 路径上静默失效（退回「整条关闭」）。
func (c *versionConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return fmt.Errorf("底层连接不支持 CloseWrite")
}

// versionConn 在底层连接前注入已读出的版本字节，使后续处理无需关心预读。
type versionConn struct {
	net.Conn
	r     *bufio.Reader
	first byte
	given bool
}

func (c *versionConn) Read(p []byte) (int, error) {
	if !c.given {
		c.given = true
		p[0] = c.first
		n := 1
		if len(p) > 1 {
			if nn, err := c.r.Read(p[1:]); err == nil {
				n += nn
			} else if nn > 0 {
				n += nn
			}
		}
		return n, nil
	}
	return c.r.Read(p)
}

// SOCKS4 应答码。
const (
	socks4Granted     = 0x5A // 请求已授权
	socks4Rejected    = 0x5B // 请求被拒绝或失败
	socks4NoIdent     = 0x5C // 无法连接 ident 服务
	socks4IdentBadUID = 0x5D // ident 与用户名不一致
)

// writeSOCKS4Reply 回复 8 字节：VN(0)+CD+DSTPORT(2)+DSTIP(4)。
// 端口/IP 对客户端无实际意义，按惯例回零。
func writeSOCKS4Reply(conn net.Conn, code byte) {
	conn.Write([]byte{0x00, code, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00})
}

// readUntilNull 读取到 NUL 为止，返回 NUL 之前的内容。
func readUntilNull(br *bufio.Reader) ([]byte, error) {
	var out []byte
	for {
		b, err := br.ReadByte()
		if err != nil {
			return out, err
		}
		if b == 0x00 {
			return out, nil
		}
		out = append(out, b)
	}
}

// handleSOCKS4 处理一个 SOCKS4/4a 连接。
// CONNECT 语义与 SOCKS5 路径一致：拨号、双向透传、原子计数、OnTunnel 上报。
//
// 握手读超时由调用方（handleConn）装好；本函数在请求读完、进入转发之前解除。
func (s *Server) handleSOCKS4(conn net.Conn) {
	defer conn.Close()
	start := time.Now()
	br := bufio.NewReader(conn)

	// 请求头：VN(4) CD(1) DSTPORT(2) DSTIP(4)。VN 由入口注入，在此读出。
	if vn, err := br.ReadByte(); err != nil || vn != socks4Version {
		return
	}
	cmd, err := br.ReadByte()
	if err != nil {
		return
	}
	portB := make([]byte, 2)
	if _, err := io.ReadFull(br, portB); err != nil {
		return
	}
	ipB := make([]byte, 4)
	if _, err := io.ReadFull(br, ipB); err != nil {
		return
	}
	// USERID：必有的 NUL 结尾字段（内容不校验）
	if _, err := readUntilNull(br); err != nil {
		return
	}
	port := binary.BigEndian.Uint16(portB)

	// SOCKS4a：IP 形如 0.0.0.x（x≠0）时，USERID 后再跟一个 NUL 结尾的域名
	var host string
	is4a := ipB[0] == 0 && ipB[1] == 0 && ipB[2] == 0 && ipB[3] != 0
	if is4a {
		domain, err := readUntilNull(br)
		if err != nil || len(domain) == 0 {
			writeSOCKS4Reply(conn, socks4Rejected)
			return
		}
		host = string(domain)
	} else {
		host = net.IP(ipB).String()
	}
	target := net.JoinHostPort(host, fmt.Sprintf("%d", port))

	// 握手（请求行 + USERID + 可选域名）已读完 —— 立刻解除读超时（P2-c）。
	clearHandshakeDeadline(conn)

	// 仅支持 CONNECT
	if cmd != 0x01 {
		writeSOCKS4Reply(conn, socks4Rejected)
		return
	}

	// ：SOCKS4 没有认证字段。开启代理认证时必须拒绝，
	// 否则同网段任何人都能用 SOCKS4 白嫖代理（SOCKS5 的 RFC1929 校验形同虚设）。
	if user, _ := s.credentials(); user != "" {
		writeSOCKS4Reply(conn, socks4Rejected)
		return
	}

	// A13：SOCKS4 也必须共用同一份域名拦截名单（此前漏了，等于开了一个后门）。
	if !s.targetAllowed(host) {
		writeSOCKS4Reply(conn, socks4Rejected)
		return
	}

	// ：交给 proxy.Server 的隧道主流程（与 SOCKS5 同一条 MITM/明文/裸 TCP 流水线）。
	if h := s.tunnelHandler(); h != nil {
		clientAddr := ""
		if ra := conn.RemoteAddr(); ra != nil {
			clientAddr = ra.String()
		}
		block, bypass, _ := h.SOCKSPreflight(host, clientAddr, "socks4")
		if block {
			writeSOCKS4Reply(conn, socks4Rejected)
			return
		}
		// ：先拨号再回 0x5A（与 SOCKS5 一致：目标不可达时回 0x5B）。
		pre, derr := h.DialSOCKSTarget(host, int(port), clientAddr)
		if derr != nil {
			log.Printf("SOCKS4 拨号失败 target=%s err=%v", target, derr)
			writeSOCKS4Reply(conn, socks4Rejected)
			return
		}
		writeSOCKS4Reply(conn, socks4Granted)
		h.ServeSOCKSTunnel(&bufferedConn{Conn: conn, r: br}, pre, host, int(port), "socks4", bypass)
		return
	}

	upstream, err := net.DialTimeout("tcp", target, 10*time.Second)
	if err != nil {
		writeSOCKS4Reply(conn, socks4Rejected)
		return
	}
	defer upstream.Close()
	writeSOCKS4Reply(conn, socks4Granted)

	// 隧道建立即上屏
	tunnelID := ""
	if s.sink != nil {
		tunnelID = s.sink.OnTunnelOpen(conn.RemoteAddr().String(), target)
	}

	// 双向透传（计数/关连接数与 SOCKS5 路径一致）
	var up, down int64
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = upstream.Close()
			_ = conn.Close()
		})
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		n, _ := io.Copy(upstream, br)
		atomic.AddInt64(&up, n)
		closeBoth()
	}()
	go func() {
		defer wg.Done()
		n, _ := io.Copy(conn, upstream)
		atomic.AddInt64(&down, n)
		closeBoth()
	}()
	wg.Wait()

	if s.sink != nil && tunnelID != "" {
		s.sink.OnTunnelClose(tunnelID,
			atomic.LoadInt64(&up), atomic.LoadInt64(&down), time.Since(start), "")
	}
}
