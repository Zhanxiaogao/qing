package proxy

// SOCKS5 UDP ASSOCIATE 中继。
//
// 目标：
// - DNS / 游戏 / 音视频等 UDP 客户端不再因为「不支持 UDP ASSOCIATE」直接失败；
// - 按 RFC 9000/9369 识别 QUIC/HTTP3 并拒绝，引导客户端自动回落 TCP 以便 MITM 解密；
// - 每条 UDP 会话完整记录字节（走 bodyspool 落盘；落盘关闭时退回内存副本并如实标注截断）。

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"qing/core/internal/socks5"
)

// udpIdleTimeout 是单条 UDP 会话「没有任何收发」后的回收时间。
// 抽成变量便于测试注入小值。
var udpIdleTimeout = 60 * time.Second

// udpRelay 一次 UDP ASSOCIATE 的运行时状态（与一条 SOCKS 控制连接绑定）。
type udpRelay struct {
	s          *Server
	conn       *net.UDPConn
	clientIP   net.IP
	clientPort int
	clientAddr *net.UDPAddr
	proxyProto string
	localApp   string
	mu         sync.Mutex
	sessions   map[string]*udpSession
	quicSeen   map[string]*udpSession
	h3Sessions map[string]*h3MITMSession
	closed     bool
}

type udpSession struct {
	relay      *udpRelay
	key        string
	host       string
	port       int
	conn       *net.UDPConn
	up         *upstreamUDP
	flow       *Flow
	reqBody    *udpBody
	respBody   *udpBody
	lastActive time.Time
	mu         sync.Mutex
	// 建连期间的缓存：上游还没连上时先攒包，连上后按序补发。
	pending      [][]byte
	pendingBytes int
	ready        bool
	// closed 由 close 置起：session 建好 Flow 后会复查它，避免「stop 先到、
	// Flow 后建」留下一条永远进行中的会话 + 泄漏的上游 socket。
	closed bool
}

type udpBody struct {
	sp        *spoolWriter
	buf       []byte
	limit     int
	n         int64
	truncated bool
}

func (b *udpBody) write(p []byte) {
	if b == nil {
		return
	}
	b.n += int64(len(p))
	if b.sp != nil {
		_, _ = b.sp.Write(p)
	}
	if b.limit <= 0 {
		b.limit = 512 * 1024
	}
	memCap := b.limit
	if b.sp != nil && memCap > 64*1024 {
		// 已落盘时内存仅保留前 64KB，避免大 UDP 流双倍占用内存，同时保障小包可直接渲染与解码。
		memCap = 64 * 1024
	}
	if len(b.buf) < memCap {
		remain := memCap - len(b.buf)
		if remain > len(p) {
			remain = len(p)
		}
		b.buf = append(b.buf, p[:remain]...)
	}
	if int64(len(b.buf)) < b.n {
		b.truncated = true
	}
}

// updateUDPFlow 在 s.mu 内更新已入库 Flow 的字节数，再 publish。
// 直接在 sess.mu 里改 Flow 字段会与 /api/flows 的 Summary 读并发（数据竞争）。
func (s *Server) updateUDPFlow(f *Flow, req, resp int) {
	if f == nil {
		return
	}
	s.mu.Lock()
	f.ReqSize = req
	f.RespSize = resp
	f.TotalSize = req + resp
	s.mu.Unlock()
	s.publish(f)
}

func (b *udpBody) close() (file string, size int64, capped, ok bool, raw []byte) {
	if b == nil {
		return "", 0, false, false, nil
	}
	if b.sp != nil {
		name, n, capd, ok := b.sp.Close()
		return name, n, capd, ok, b.buf
	}
	return "", int64(len(b.buf)), b.truncated, len(b.buf) > 0, b.buf
}

// StartUDPAssociate 由 socks5.Server 在收到 UDP ASSOCIATE 后调用。
// 返回的 RelayAddr 要写回 SOCKS 应答；Stop 在控制连接断开时调用。
func (s *Server) StartUDPAssociate(ctrl net.Conn, clientIP net.IP, clientPort int, proxyProto string) (*socks5.UDPAssociation, error) {
	localIP := net.IPv4(127, 0, 0, 1)
	if la, ok := ctrl.LocalAddr().(*net.TCPAddr); ok && la.IP != nil && !la.IP.IsUnspecified() {
		localIP = la.IP
	}
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: localIP, Port: 0})
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadBuffer(1 << 20)
	_ = conn.SetWriteBuffer(1 << 20)
	localApp := ""
	if ctrl != nil {
		localApp = resolveLocalApp(remoteAddrString(ctrl))
	}
	r := &udpRelay{
		s:          s,
		conn:       conn,
		clientIP:   clientIP,
		clientPort: clientPort,
		proxyProto: proxyProto,
		localApp:   localApp,
		sessions:   make(map[string]*udpSession),
		quicSeen:   make(map[string]*udpSession),
		h3Sessions: make(map[string]*h3MITMSession),
	}
	go r.readLoop()
	go r.janitor()
	addr := conn.LocalAddr().(*net.UDPAddr)
	return &socks5.UDPAssociation{RelayAddr: addr, Stop: r.stop}, nil
}

func (r *udpRelay) stop() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	sessions := make([]*udpSession, 0, len(r.sessions))
	for _, sess := range r.sessions {
		sessions = append(sessions, sess)
	}
	for _, sess := range r.quicSeen {
		sessions = append(sessions, sess)
	}
	h3s := make([]*h3MITMSession, 0, len(r.h3Sessions))
	for _, h := range r.h3Sessions {
		h3s = append(h3s, h)
	}
	r.mu.Unlock()
	_ = r.conn.Close()
	for _, h := range h3s {
		h.Close()
	}
	for _, sess := range sessions {
		sess.close("")
	}
}

func (r *udpRelay) janitor() {
	t := time.NewTicker(udpIdleTimeout / 4)
	defer t.Stop()
	for range t.C {
		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			return
		}
		var stale []*udpSession
		for k, sess := range r.sessions {
			sess.mu.Lock()
			idle := time.Since(sess.lastActive) > udpIdleTimeout
			sess.mu.Unlock()
			if idle {
				delete(r.sessions, k)
				stale = append(stale, sess)
			}
		}
		for k, sess := range r.quicSeen {
			sess.mu.Lock()
			idle := time.Since(sess.lastActive) > udpIdleTimeout
			sess.mu.Unlock()
			if idle {
				delete(r.quicSeen, k)
				stale = append(stale, sess)
			}
		}
		var staleH3 []*h3MITMSession
		for k, h := range r.h3Sessions {
			if time.Since(time.Unix(0, h.lastActive.Load())) > udpIdleTimeout {
				delete(r.h3Sessions, k)
				staleH3 = append(staleH3, h)
			}
		}
		r.mu.Unlock()
		for _, h := range staleH3 {
			h.Close()
		}
		for _, sess := range stale {
			sess.close("")
		}
	}
}

func (r *udpRelay) readLoop() {
	buf := make([]byte, 65535)
	for {
		n, addr, err := r.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		if r.clientIP != nil && !addr.IP.Equal(r.clientIP) {
			continue
		}
		r.mu.Lock()
		if r.clientAddr == nil {
			if r.clientPort != 0 && addr.Port != r.clientPort {
				// 有些客户端在 ASSOCIATE 里填占位端口、实际用另一个 socket 发包。
				// 不能因此静默丢弃整个关联：学到实际端口并记一次诊断，之后严格按
				// IP+端口 收包（安全边界仍是「同一客户端 socket」）。
				diagLog("UDP-PORT-MISMATCH", "declared=%d actual=%d client=%s", r.clientPort, addr.Port, addr.String())
			}
			r.clientAddr = addr
		}
		expected := r.clientAddr
		r.mu.Unlock()
		// RFC 1928 §7：只接受该客户端（IP+端口）的数据报，避免本机其它进程复用中继。
		if expected == nil || !addr.IP.Equal(expected.IP) || addr.Port != expected.Port {
			continue
		}
		pkt := buf[:n]
		host, port, payload, ok := parseSOCKS5UDPDatagram(pkt)
		if !ok {
			continue
		}
		target := net.JoinHostPort(host, strconv.Itoa(port))
		if r.s.blockHostForUDP(host, r.localApp) {
			continue
		}
		gwBypass := r.s.bypassForUDP(host, r.localApp)
		// QUIC/HTTP3 三档模式（Phase 5 D1/D2）：
		// - mitm：真实 HTTP/3 MITM 解密（若该域名近期触发证书固定则自动降级为 block 回落 TCP）
		// - block：阻断并促使客户端回落 TCP
		// - passthrough：按普通 UDP 透传并记录
		r.mu.Lock()
		existingH3 := r.h3Sessions[target]
		r.mu.Unlock()
		if existingH3 != nil {
			existingH3.Feed(payload)
			continue
		}
		if !gwBypass && isQUICPacket(payload) {
			mode := r.s.QUICMode()
			// 自动绕行按「设备 + 域名」查询：仅在开启自动绕行时解析设备，避免关闭后仍触发设备登记。
			autoBypassed := false
			if r.s.AutoBypassEnabled() && !r.s.IsExplicitlyIncludedHost(host) {
				abClientIP := ""
				if r.clientIP != nil {
					abClientIP = r.clientIP.String()
				}
				_, autoBypassed = r.s.MatchAutoBypassDevice(r.s.autoBypassDeviceID(abClientIP), host)
			}
			if mode == QUICModeMITM && !r.s.isH3PinFallback(host) && !autoBypassed && r.s.autoDecrypt.Load() && r.s.ShouldDecrypt(host) {
				r.handleQUICMITM(host, port, target, expected, payload)
				continue
			}
			if mode != QUICModePassthrough {
				r.recordQUIC(host, port, payload)
				continue
			}
		}
		sess := r.session(host, port, target, gwBypass)
		if sess == nil {
			continue
		}
		sess.applyDNSName(payload)
		sess.mu.Lock()
		sess.lastActive = time.Now()
		sess.reqBody.write(payload)
		reqN, respN := int(sess.reqBody.n), int(sess.respBody.n)
		f := sess.flow
		ready := sess.ready
		queued := false
		if !ready {
			if len(sess.pending) < udpPendingPackets && sess.pendingBytes+len(payload) <= udpPendingBytes {
				sess.pending = append(sess.pending, append([]byte(nil), payload...))
				sess.pendingBytes += len(payload)
				queued = true
			}
		}
		sess.mu.Unlock()
		if f != nil {
			r.s.updateUDPFlow(f, reqN, respN)
		}
		switch {
		case ready:
			sess.send(payload)
		case !queued:
			// 建连还没完成、缓存也满了：丢这一包（UDP 语义允许），但要让「未捕获」徽标能看出来。
			NoteUncaptured("UDP-PENDING-FULL", "target=%s len=%d", target, len(payload))
		}
	}
}

// UDP 会话缓存的上下限：上游还没连上时先攒着，超了就丢后来的包。
// UDP 本身不保证送达，缓存无限只会吃内存；不能因此把 readLoop 堵住。
const (
	udpPendingPackets = 256
	udpPendingBytes   = 256 << 10
)

func (r *udpRelay) session(host string, port int, target string, hidden bool) *udpSession {
	key := target
	r.mu.Lock()
	if sess := r.sessions[key]; sess != nil {
		r.mu.Unlock()
		return sess
	}
	// 先占位、再异步建连。
	//
	// 旧实现把「DNS 解析 + 上游 SOCKS5 的 UDP ASSOCIATE 握手」直接跑在 readLoop 里：
	// 上游黑洞时该客户端所有 UDP 包会被堵住 10s，内核缓冲满了就整片丢包。
	// 现在建会话是纯内存操作，建连在独立 goroutine 里做，期间的报文按序缓存。
	sess := &udpSession{relay: r, key: key, host: host, port: port, lastActive: time.Now()}
	r.sessions[key] = sess
	clientIP := r.clientIP
	r.mu.Unlock()

	clientAddr := net.JoinHostPort(clientIP.String(), "0")
	f := &Flow{
		ID:         r.s.nextID(),
		Method:     "UDP",
		Scheme:     "udp",
		Host:       host,
		Path:       "/",
		URL:        "udp://" + target,
		StatusText: "UDP",
		Time:       time.Now(),
		Protocol:   "UDP",
		ProxyProto: r.proxyProto,
		Source:     "qing",
		ServerPort: port,
		ReqStartMs: time.Now().UnixMilli(),
		Hidden:     hidden,
	}
	if port == 53 {
		f.Scheme = "dns"
		f.URL = "dns://" + host
	}
	f.setClientWithLocalApp(clientAddr, "", r.localApp)
	sess.mu.Lock()
	if sess.closed {
		sess.mu.Unlock()
		return nil
	}
	// Flow 与两个 body 必须在**同一次**临界区内一起可见：
	// close 是「先看 flow、再用 body」，分两次赋值会留下 nil body 的窗口
	// （实测会 nil pointer dereference，把整个进程打挂）。
	sess.flow = f
	// reqKey(f.ID) 对应请求侧落盘，f.ID 对应响应侧落盘，与 bodydecoded.go 约定一致。
	sess.reqBody = &udpBody{sp: r.s.spool.open(reqKey(f.ID)), limit: int(r.s.maxBodyCapture)}
	sess.respBody = &udpBody{sp: r.s.spool.open(f.ID), limit: int(r.s.maxBodyCapture)}
	sess.mu.Unlock()

	// 关停检查必须**早于发布**：stop 一旦跑过，这条会话就不该再上屏。
	r.mu.Lock()
	relayClosed := r.closed
	r.mu.Unlock()
	if relayClosed {
		sess.close("")
		return nil
	}
	r.s.publishStarted(f)

	// publishStarted 期间 stop 仍可能到：此时 close 已把行收尾，但我们的
	// publishStarted 又把它标回「进行中」——补一次 finishPending 折回完成态。
	sess.mu.Lock()
	closedNow := sess.closed
	sess.mu.Unlock()
	if closedNow {
		r.s.finishPending(f)
		return nil
	}

	go sess.connect()
	return sess
}

// connect 异步建立上游（直连 UDP 或上游 SOCKS5 UDP ASSOCIATE），
// 成功后把缓存的报文按序发出去，并启动回包循环。
func (s *udpSession) connect() {
	target := net.JoinHostPort(s.host, strconv.Itoa(s.port))
	var (
		conn        *net.UDPConn
		up          *upstreamUDP
		upErr       error
		note        string
		upAttempted bool
	)
	if u := s.relay.s.upstreamSOCKSUrl(); u != "" && !isLocalHost(target) {
		if pu, degraded := s.relay.s.shouldRouteViaUpstream(context.Background(), target); pu != nil {
			upAttempted = true
			ctx, cancel := context.WithTimeout(context.Background(), s.relay.s.upstreamDialTimeout())
			up, upErr = openUpstreamUDP(ctx, u, s.host, s.port)
			cancel()
			if upErr != nil {
				s.relay.s.markUpstreamFailure(upErr)
			} else if up != nil {
				s.relay.s.markUpstreamHealthy()
			}
		} else if degraded {
			note = "UDP 二级代理不可达，已自动回退直连（冷却恢复中）"
		}
	}
	// socks5h 的语义在 openUpstreamUDP 里处理（remoteDNS 时把域名交给上游解析）；
	// 直连分支永远本地解析。
	if up == nil {
		if ip, err := s.relay.resolve(s.host); err == nil {
			// ：目标在回环时显式绑回环源地址。
			// 原来传 nil 会让 Windows 绑 0.0.0.0 的临时端口 —— 本机/局域网测试每跑一次
			// 都会触发一次防火墙弹窗（测试二进制路径每次编译都变，规则永远对不上）。
			// 对回环目标绑 127.0.0.1 / ::1 语义等价，且不再产生通配监听。
			var laddr *net.UDPAddr
			if ip.IsLoopback() {
				if ip.To4() != nil {
					laddr = &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}
				} else {
					laddr = &net.UDPAddr{IP: net.IPv6loopback}
				}
			}
			if c, derr := net.DialUDP("udp", laddr, &net.UDPAddr{IP: ip, Port: s.port}); derr == nil {
				conn = c
			} else {
				upErr = derr
			}
		} else {
			upErr = err
		}
		if note == "" && s.relay.s.UpstreamProxyEnabled() && strings.TrimSpace(s.relay.s.UpstreamProxy()) != "" {
			switch {
			case upAttempted && upErr != nil:
				note = "UDP 上游 SOCKS5 中继失败（" + upErr.Error() + "），已直连"
			case !upAttempted:
				note = "UDP 按二级代理规则/本地目标直连"
			case conn != nil:
				note = "UDP 未走二级代理（上游 " + s.relay.s.UpstreamProxy() + " 不支持 UDP），已直连"
			}
		}
	}

	if conn == nil && up == nil {
		// 建不起来：留一条带原因的行（用户至少知道「这个目标不通」），然后结束会话。
		s.mu.Lock()
		f := s.flow
		s.flow = nil
		pendN := len(s.pending)
		s.pending = nil
		s.pendingBytes = 0
		s.mu.Unlock()
		if f != nil {
			msg := "UDP 会话建立失败"
			if upErr != nil {
				msg += "：" + upErr.Error()
			}
			s.relay.s.mu.Lock()
			f.Error = msg
			f.Pending = false
			f.RespEndMs = time.Now().UnixMilli()
			s.relay.s.mu.Unlock()
			s.relay.s.publish(f)
		}
		if pendN > 0 {
			NoteUncaptured("UDP-CONNECT-FAIL", "target=%s dropped=%d err=%v", target, pendN, upErr)
		}
		s.relay.forget(s)
		return
	}

	s.mu.Lock()
	if s.flow == nil { // 已被 close/stop
		s.mu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
		if up != nil {
			up.Close()
		}
		return
	}
	s.conn, s.up = conn, up
	f := s.flow
	s.mu.Unlock()
	// Notes 落在**已入库**的 Flow 上：必须与 /api/flows 的读共用 server 锁，
	// 否则前端 cloneFlow 可能读到撕裂的 slice header（与 updateUDPFlow 同族规则）。
	if note != "" && f != nil {
		s.relay.s.mu.Lock()
		f.Notes = append(f.Notes, note)
		s.relay.s.mu.Unlock()
		s.relay.s.publish(f)
	}

	// 先补发建连期间缓存的报文，再切到「直发」模式。
	// 用循环而不是一次性切换：补发期间新到的包仍会入队（ready=false），必须一并排空。
	for {
		s.mu.Lock()
		pending := s.pending
		s.pending = nil
		s.pendingBytes = 0
		if len(pending) == 0 {
			s.ready = true
			s.mu.Unlock()
			break
		}
		s.mu.Unlock()
		for _, p := range pending {
			s.send(p)
		}
	}

	go s.readLoop()
}

// send 把一条载荷发给当前上游（直连 UDP 或上游 SOCKS5 中继）。
func (s *udpSession) send(payload []byte) {
	if s.up != nil {
		if err := s.up.send(payload); err != nil {
			s.relay.dropSession(s, err.Error())
		}
		return
	}
	if s.conn != nil {
		if _, err := s.conn.Write(payload); err != nil {
			s.relay.dropSession(s, err.Error())
		}
	}
}

// forget 把会话从 relay 的索引里摘掉（不发布、不关连接 —— 由调用方负责）。
func (r *udpRelay) forget(sess *udpSession) {
	r.mu.Lock()
	if r.sessions[sess.key] == sess {
		delete(r.sessions, sess.key)
	}
	r.mu.Unlock()
}

func (r *udpRelay) resolve(host string) (net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return ip, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		if err == nil {
			err = fmt.Errorf("no IP")
		}
		return nil, err
	}
	return ips[0].IP, nil
}

func (s *udpSession) readLoop() {
	buf := make([]byte, 65535)
	for {
		var (
			n   int
			err error
		)
		if s.up != nil {
			n, err = s.up.recv(buf)
		} else if s.conn != nil {
			n, err = s.conn.Read(buf)
		} else {
			return
		}
		if err != nil {
			s.close("")
			return
		}
		payload := buf[:n]
		s.mu.Lock()
		s.lastActive = time.Now()
		s.respBody.write(payload)
		reqN, respN := int(s.reqBody.n), int(s.respBody.n)
		f := s.flow
		s.mu.Unlock()
		if f != nil {
			s.relay.s.updateUDPFlow(f, reqN, respN)
		}
		// 回给客户端的 SOCKS5 UDP 头：用客户端请求里的目标地址（域名优先），
		// 客户端据此把响应归到正确的会话。
		out := makeSOCKS5UDPDatagram(s.host, s.port, payload)
		r := s.relay
		r.mu.Lock()
		ca := r.clientAddr
		if ca == nil {
			ca = &net.UDPAddr{IP: r.clientIP, Port: r.clientPort}
		}
		r.mu.Unlock()
		if ca != nil && ca.Port != 0 {
			_, _ = r.conn.WriteToUDP(out, ca)
		}
	}
}

func (s *udpSession) close(errMsg string) {
	s.mu.Lock()
	// 无条件置 closed：语义是「这条会话已被要求关闭」。
	// close 走 flow != nil 分支时不会再被 session 观察到，所以不能只在
	// flow==nil 那一支置 —— 否则「stop 落在 publishStarted 之前」会留下僵尸进行中行。
	s.closed = true
	if s.flow == nil {
		s.mu.Unlock()
		return
	}
	f := s.flow
	reqB, respB := s.reqBody, s.respBody
	s.flow = nil
	conn, up := s.conn, s.up
	s.pending = nil
	s.pendingBytes = 0
	// body 可能为 nil：类型上 close 是 nil 安全的，但 .n / .truncated 是字段访问，
	// 必须显式兜底（历史上就是这里缺兜底 ⇒ nil deref 打挂进程）。
	reqFile, reqSize, reqCap, reqOK, reqRaw := reqB.close()
	respFile, respSize, respCap, respOK, respRaw := respB.close()
	reqN, respN := 0, 0
	reqTrunc, respTrunc := false, false
	if reqB != nil {
		reqN = int(reqB.n)
		reqTrunc = reqB.truncated
	}
	if respB != nil {
		respN = int(respB.n)
		respTrunc = respB.truncated
	}
	s.mu.Unlock()

	// Flow 已入库，字段更新必须与 /api/flows 的 Summary 读共用 s.mu。
	s.relay.s.mu.Lock()
	if reqRaw != nil {
		f.ReqBodyBase64 = base64.StdEncoding.EncodeToString(reqRaw)
		f.ReqTruncated = reqTrunc
	}
	if respRaw != nil {
		f.RespBodyBase64 = base64.StdEncoding.EncodeToString(respRaw)
		f.RespTruncated = respTrunc
	}
	if reqOK {
		f.ReqBodyFile, f.ReqBodyFileSize, f.ReqBodyFileCapped = reqFile, reqSize, reqCap
	} else if reqN > 0 {
		f.ReqBodyOmitted = "spool_failed"
	}
	if respOK {
		f.RespBodyFile, f.RespBodyFileSize, f.RespBodyFileCapped = respFile, respSize, respCap
	} else if respN > 0 {
		f.RespBodyOmitted = "spool_failed"
	}
	f.ReqSize = reqN
	f.ReqBodySize = reqN
	f.ReqBodyKept = int64(len(reqRaw))
	f.RespSize = respN
	f.RespBodySize = respN
	f.RespBodyKept = int64(len(respRaw))
	f.TotalSize = reqN + respN
	f.DurationMs = time.Since(f.Time).Milliseconds()
	f.RespEndMs = time.Now().UnixMilli()
	f.Pending = false
	if errMsg != "" {
		f.Error = errMsg
	}
	s.relay.s.mu.Unlock()
	s.relay.s.publish(f)
	if conn != nil {
		_ = conn.Close()
	}
	if up != nil {
		up.Close()
	}
}

func reqBodyTruncated(b *udpBody) bool  { return b != nil && b.truncated }
func respBodyTruncated(b *udpBody) bool { return b != nil && b.truncated }

func (r *udpRelay) dropSession(sess *udpSession, errMsg string) {
	r.mu.Lock()
	if r.sessions[sess.key] == sess {
		delete(r.sessions, sess.key)
	}
	r.mu.Unlock()
	sess.close(errMsg)
}

// recordQUIC 把被阻断的 QUIC 数据包聚合成一条会话（同一目标只建一条）。
func (r *udpRelay) recordQUIC(host string, port int, payload []byte) {
	target := net.JoinHostPort(host, strconv.Itoa(port))
	r.mu.Lock()
	sess := r.quicSeen[target]
	if sess == nil {
		clientAddr := net.JoinHostPort(r.clientIP.String(), "0")
		f := &Flow{
			ID:         r.s.nextID(),
			Method:     "UDP",
			Scheme:     "https",
			Host:       host,
			Path:       "/",
			URL:        "https://" + target + "/",
			StatusText: "QUIC 已阻断（强制回落 TCP）",
			Time:       time.Now(),
			Protocol:   "QUIC",
			ProxyProto: r.proxyProto,
			Source:     "qing",
			ServerPort: port,
			ReqStartMs: time.Now().UnixMilli(),
		}
		f.setClientWithLocalApp(clientAddr, "", r.localApp)
		f.Notes = append(f.Notes, "已阻断 HTTP3/QUIC，客户端将回落 TCP 以便完整抓包")
		r.s.publishStarted(f)
		sess = &udpSession{
			relay:      r,
			key:        target,
			host:       host,
			port:       port,
			flow:       f,
			reqBody:    &udpBody{sp: r.s.spool.open(f.ID), limit: int(r.s.maxBodyCapture)},
			respBody:   &udpBody{limit: int(r.s.maxBodyCapture)},
			lastActive: time.Now(),
		}
		r.quicSeen[target] = sess
	}
	r.mu.Unlock()
	sess.mu.Lock()
	sess.reqBody.write(payload)
	sess.lastActive = time.Now()
	reqN, respN := int(sess.reqBody.n), int(sess.respBody.n)
	f := sess.flow
	sess.mu.Unlock()
	if f != nil {
		r.s.updateUDPFlow(f, reqN, respN)
	}
}

// blockHostForUDP 复用 A13 拦截名单与网关 L4（含按应用屏蔽）。
func (s *Server) blockHostForUDP(host, appName string) bool {
	if isLocalHost(host) {
		return false
	}
	blocked, _, _ := s.ShouldBlockHostExForClient(host, appName, "")
	if blocked {
		return true
	}
	return s.GatewayL4DecisionForClient(host, appName, "").Block
}

// bypassForUDP 判断该 UDP 目标/发起应用是否命中网关绕行（直通转发、不解密、不上屏）。
func (s *Server) bypassForUDP(host, appName string) bool {
	if isLocalHost(host) {
		return false
	}
	return s.GatewayL4DecisionForClient(host, appName, "").Bypass
}

func parseSOCKS5UDPDatagram(b []byte) (host string, port int, payload []byte, ok bool) {
	if len(b) < 4 || b[0] != 0 || b[1] != 0 || b[2] != 0 {
		return "", 0, nil, false
	}
	atyp := b[3]
	p := 4
	switch atyp {
	case 0x01:
		if len(b) < p+4+2 {
			return "", 0, nil, false
		}
		host = net.IP(b[p : p+4]).String()
		p += 4
	case 0x04:
		if len(b) < p+16+2 {
			return "", 0, nil, false
		}
		host = net.IP(b[p : p+16]).String()
		p += 16
	case 0x03:
		if len(b) < p+1 {
			return "", 0, nil, false
		}
		l := int(b[p])
		p++
		if len(b) < p+l+2 {
			return "", 0, nil, false
		}
		host = string(b[p : p+l])
		p += l
	default:
		return "", 0, nil, false
	}
	port = int(binary.BigEndian.Uint16(b[p : p+2]))
	p += 2
	return host, port, b[p:], true
}

func makeSOCKS5UDPDatagram(host string, port int, payload []byte) []byte {
	out := make([]byte, 0, 4+len(host)+2+len(payload))
	out = append(out, 0, 0, 0)
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			out = append(out, 0x01)
			out = append(out, ip4...)
		} else {
			out = append(out, 0x04)
			out = append(out, ip.To16()...)
		}
	} else {
		out = append(out, 0x03, byte(len(host)))
		out = append(out, host...)
	}
	var pb [2]byte
	binary.BigEndian.PutUint16(pb[:], uint16(port))
	out = append(out, pb[:]...)
	out = append(out, payload...)
	return out
}

// isQUICPacket 按 RFC 9000 / RFC 9369 识别 QUIC 长包头数据包：
// - 首字节高两位为 11（0xC0，Long Header + Fixed Bit）；
// - 版本号为 0x00000001（QUIC v1）或 0x6b3343cf（QUIC v2）；
// - DCID 与 SCID 长度均 ≤ 20 字节（RFC 9000 协议上限）。
//
// 不按端口判断 —— 非 443 端口的 HTTP/3 流量同样能被识别。
func isQUICPacket(p []byte) bool {
	if len(p) < 7 {
		return false
	}
	if p[0]&0xc0 != 0xc0 {
		return false
	}
	ver := binary.BigEndian.Uint32(p[1:5])
	if ver != 0x00000001 && ver != 0x6b3343cf {
		return false
	}
	dcidLen := int(p[5])
	if dcidLen > 20 || len(p) < 7+dcidLen {
		return false
	}
	scidLen := int(p[6+dcidLen])
	if scidLen > 20 || len(p) < 7+dcidLen+scidLen {
		return false
	}
	return true
}

// parseDNSName 从 DNS 查询/响应里取出第一个 QNAME，用于列表展示。
// 解析失败返回空串（不影响转发/记录）。
func parseDNSName(p []byte) string {
	if len(p) < 12 {
		return ""
	}
	qd := binary.BigEndian.Uint16(p[4:6])
	if qd == 0 {
		return ""
	}
	off := 12
	var labels []string
	for off < len(p) {
		l := int(p[off])
		off++
		if l == 0 {
			break
		}
		if l&0xc0 != 0 || off+l > len(p) || len(labels) >= 16 {
			return ""
		}
		labels = append(labels, string(p[off:off+l]))
		off += l
	}
	return strings.Join(labels, ".")
}

// 供测试使用：把 DNS 名字挂到 UDP 会话的 URL 上（创建时调用）。
func (s *udpSession) applyDNSName(payload []byte) {
	if s.port != 53 {
		return
	}
	s.mu.Lock()
	f := s.flow
	s.mu.Unlock()
	if f == nil {
		return
	}
	if name := parseDNSName(payload); name != "" {
		s.relay.s.mu.Lock()
		f.Host = name
		f.URL = "dns://" + name
		s.relay.s.mu.Unlock()
		s.relay.s.publish(f)
	}
}

// IsQUICPacket 导出 QUIC 长包头识别函数，供 tunbridge 等跨包复用。
func IsQUICPacket(payload []byte) bool {
	return isQUICPacket(payload)
}

// handleQUICMITM 在 SOCKS5 UDP ASSOCIATE 上为一条 QUIC 四元组建立真实 HTTP/3 MITM 会话。
func (r *udpRelay) handleQUICMITM(host string, port int, target string, clientAddr *net.UDPAddr, firstPkt []byte) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	sess := r.h3Sessions[target]
	if sess == nil {
		writeBack := func(p []byte) error {
			dgram := makeSOCKS5UDPDatagram(host, port, p)
			_, err := r.conn.WriteToUDP(dgram, clientAddr)
			return err
		}
		sess = r.s.StartHTTP3MITMSession(host, port, clientAddr, "", "socks5-h3", writeBack, r.localApp)
		r.h3Sessions[target] = sess
	}
	r.mu.Unlock()
	sess.Feed(firstPkt)
}
