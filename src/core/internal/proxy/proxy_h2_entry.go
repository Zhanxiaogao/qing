package proxy

// Phase 2：代理入口补全
// - B2：明文 HTTP/2（h2c Prior Knowledge 与 Upgrade: h2c）上游转发与隧道接管
// - B3：HTTPS 正向代理（TLS-wrapped proxy，代理端口首字节 0x16）
// - F4：HTTP/2 正向代理（ALPN=h2 接管 + RFC 9113 CONNECT stream 桥接 ServeTunnel）

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/http2"
)

type h2cAttemptCtxKey struct{}

type h2cAttempt struct {
	dialFailed atomic.Bool
}

func withH2CAttempt(ctx context.Context, a *h2cAttempt) context.Context {
	return context.WithValue(ctx, h2cAttemptCtxKey{}, a)
}

func h2cAttemptFrom(ctx context.Context) *h2cAttempt {
	a, _ := ctx.Value(h2cAttemptCtxKey{}).(*h2cAttempt)
	return a
}

// isH2CProtocolRejection 判断错误是否表明上游根本不支持 h2c 序言（如返回明文 HTTP/1.1 响应或帧解析错误），
// 此时上游未解析任何 HTTP/2 业务帧，可安全降级到 HTTP/1.1。
func isH2CProtocolRejection(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, kw := range []string{
		"http2: frame",
		"frameerror",
		"protocol_error",
		"connection preface",
		"http/1.",
		"malformed http response",
		"failed reading server preface",
	} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

// canFallbackFromH2C 判定 h2c 失败后能否安全降级到 HTTP/1.1：
// 排除取消与超时；未拨通或上游拒绝 h2c 序言时任意方法可降级；结果未知时仅允许只读安全方法降级。
func canFallbackFromH2C(reqCtx context.Context, method string, dialFailed bool, err error) bool {
	if err == nil {
		return false
	}
	if reqCtx != nil && reqCtx.Err() != nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() && !dialFailed {
		return false
	}
	if dialFailed || isH2CProtocolRejection(err) {
		return true
	}
	return isSafeReadOnlyMethod(method)
}

// newH2CUpstreamTransport 构造明文 HTTP/2（h2c）上游 transport。
// AllowHTTP=true 且自定义 DialTLSContext 返回明文 TCP 连接（走 s.dialWithMap，支持二级代理与地址映射）。
func (s *Server) newH2CUpstreamTransport() *http2.Transport {
	return &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
			conn, err := s.dialWithMap(ctx, network, addr)
			if err != nil {
				if att := h2cAttemptFrom(ctx); att != nil {
					att.dialFailed.Store(true)
				}
				return nil, err
			}
			return conn, nil
		},
	}
}

// roundTripH2C 将明文 HTTP/2（h2c）请求发往上游：
// 优先使用 h2c transport（完整保留 gRPC trailers 等 h2 语义）；
// 若上游不支持 h2c（仅说 HTTP/1.1）且请求体可重放，则自动降级为 HTTP/1.1 transport。
func (s *Server) roundTripH2C(outReq *http.Request, f *Flow) (*http.Response, error) {
	if s.transportH2C == nil {
		return s.roundTrip(s.throttleTransportFor(s.transport, f, f.Host), outReq, f)
	}
	// 复制可重放体快照（仅当请求体为内存缓冲时），以便上游拒绝 h2c 时无损降级到 h1。
	var bodyBackup []byte
	canFallback := outReq.Body == nil || outReq.Body == http.NoBody
	if !canFallback && outReq.GetBody != nil {
		canFallback = true
	} else if !canFallback && outReq.ContentLength >= 0 && outReq.ContentLength <= 2*1024*1024 {
		if b, err := io.ReadAll(outReq.Body); err == nil {
			bodyBackup = b
			outReq.Body = io.NopCloser(bytes.NewReader(bodyBackup))
			outReq.GetBody = func() (io.ReadCloser, error) {
				return io.NopCloser(bytes.NewReader(bodyBackup)), nil
			}
			canFallback = true
		}
	}

	att := &h2cAttempt{}
	h2cReq := outReq.WithContext(withH2CAttempt(outReq.Context(), att))
	h2cTr := s.transportH2C
	isolatedH2C := false
	// 设备 Hosts 或指定设备限速命中时使用一次性 H2C transport，避免跨设备串用连接池。
	if s.hostsNeedsPoolIsolation(f, f.Host) || s.throttleNeedsPoolIsolation(f, f.Host) {
		h2cTr = s.newH2CUpstreamTransport()
		isolatedH2C = true
	}
	resp, err := h2cTr.RoundTrip(h2cReq)
	if err == nil {
		if isolatedH2C {
			resp.Body = wrapBodyOnClose(resp.Body, func() { h2cTr.CloseIdleConnections() })
		}
		return resp, nil
	}
	if isolatedH2C {
		h2cTr.CloseIdleConnections()
	}
	if !canFallback || !canFallbackFromH2C(outReq.Context(), outReq.Method, att.dialFailed.Load(), err) {
		return nil, err
	}
	// 上游只支持 HTTP/1.1 时，h2c 握手会报帧错误 / EOF / preface 错；降级走标准 h1 transport。
	fallbackReq := outReq.Clone(outReq.Context())
	if fallbackReq.GetBody != nil {
		if rc, gerr := fallbackReq.GetBody(); gerr == nil {
			fallbackReq.Body = rc
		}
	} else if bodyBackup != nil {
		fallbackReq.Body = io.NopCloser(bytes.NewReader(bodyBackup))
	}
	diagLog("H2C-FALLBACK", "host=%s h2cErr=%v -> fallback h1", outReq.URL.Host, err)
	return s.roundTrip(s.throttleTransportFor(s.transport, f, f.Host), fallbackReq, f)
}

// looksLikeH2C 判断首包前缀是否为 HTTP/2 客户端连接序言（"PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"）。
func looksLikeH2C(pre []byte) bool {
	if len(pre) < 4 {
		return false
	}
	return bytes.HasPrefix(pre, []byte("PRI "))
}

// serveH2CTunnel 在明文隧道内（HTTP CONNECT / SOCKS5）接管 h2c（明文 HTTP/2 / gRPC-h2c）。
func (s *Server) serveH2CTunnel(clientConn net.Conn, target string, pre []byte, pkg string, opt tunnelOpt) {
	prefixed := &prefixConn{Conn: clientConn, prefix: pre}
	if opt.proxyProto == "" || opt.proxyProto == "http" {
		opt.proxyProto = "h2c"
	}
	if !s.serveH2TunnelScheme(prefixed, target, pkg, "http", opt) {
		clientAddr := ""
		if ra := clientConn.RemoteAddr(); ra != nil {
			clientAddr = ra.String()
		}
		s.publishNoRequestTunnelOpt(clientAddr, target, "",
			"h2c 隧道已建立，但客户端未发送 HTTP/2 请求", opt)
	}
}

// handleHTTPSProxyConn 处理发往代理主端口的 TLS 连接（首字节 0x16）：
// - B3：ALPN=http/1.1（或无 ALPN）→ 投递回 httpCh，由标准 http.Server 提供 HTTPS 正向代理
// - F4：ALPN=h2 → 由 x/net/http2 提供 HTTP/2 正向代理（含 RFC 9113 CONNECT 隧道）
func (s *Server) handleHTTPSProxyConn(raw net.Conn, httpCh chan<- net.Conn, closed <-chan struct{}) {
	if s.certMgr == nil {
		_ = raw.Close()
		return
	}
	// 默认证书主体：优先用本端监听 IP，回退 localhost。
	defaultHost := "localhost"
	if la, ok := raw.LocalAddr().(*net.TCPAddr); ok && la.IP != nil && !la.IP.IsUnspecified() {
		defaultHost = la.IP.String()
	}
	tlsCfg := &tls.Config{
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			host := strings.TrimSpace(hello.ServerName)
			if host == "" {
				host = defaultHost
			}
			return s.certMgr.LeafCert(host)
		},
	}
	if s.allowLegacyTLS.Load() {
		tlsCfg.MinVersion = tls.VersionTLS10
	}
	if s.http2Enabled.Load() {
		tlsCfg.NextProtos = []string{"h2", "http/1.1"}
	} else {
		tlsCfg.NextProtos = []string{"http/1.1"}
	}

	tlsConn := tls.Server(raw, tlsCfg)
	_ = tlsConn.SetDeadline(time.Now().Add(10 * time.Second))
	if err := tlsConn.Handshake(); err != nil {
		diagLog("HTTPS-PROXY", "handshake failed client=%v err=%v", raw.RemoteAddr(), err)
		_ = tlsConn.Close()
		return
	}
	_ = tlsConn.SetDeadline(time.Time{})

	proto := tlsConn.ConnectionState().NegotiatedProtocol
	diagLog("HTTPS-PROXY", "accepted client=%v alpn=%q sni=%q",
		raw.RemoteAddr(), proto, tlsConn.ConnectionState().ServerName)

	if proto == "h2" {
		defer tlsConn.Close()
		s.serveH2ForwardProxyConn(tlsConn)
		return
	}

	// HTTPS/1.1 正向代理：直接交回主 http.Server（保持全部认证 / CONNECT / 证书页语义）。
	select {
	case <-closed:
		_ = tlsConn.Close()
		return
	default:
	}
	select {
	case httpCh <- newHTTP1ReqOrderConn(tlsConn):
	case <-closed:
		_ = tlsConn.Close()
	}
}

// serveH2ForwardProxyConn 用 HTTP/2 服务端接管一条面向客户端的正向代理连接。
func (s *Server) serveH2ForwardProxyConn(conn net.Conn) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			diagLog("H2-PROXY-PANIC", "host=%s method=%s panic=%v", r.Host, r.Method, rec)
			defer func() { _ = recover() }()
			http.Error(w, "Bad Gateway", http.StatusBadGateway)
		}()
		s.handle(w, r)
	})
	srv := newH2Server(handler)
	srv.ServeConn(conn, &http2.ServeConnOpts{
		Handler:    handler,
		BaseConfig: &http.Server{ErrorLog: log.New(h2ErrorWriter{}, "", 0)},
	})
}

// handleH2Connect 处理 HTTP/2 正向代理上的 CONNECT 隧道请求（RFC 9113 §8.5）。
// 与 HTTP/1.1 不同，h2 不能 Hijack 底层 TCP（同一连接上还有其它流），
// 而是回复 200 OK + Flush，然后把该 stream 的 r.Body + ResponseWriter 包装为 net.Conn 交给 ServeTunnel。
func (s *Server) handleH2Connect(w http.ResponseWriter, r *http.Request) {
	host := strings.TrimSpace(r.Host)
	if host == "" {
		http.Error(w, "missing CONNECT authority", http.StatusBadRequest)
		return
	}
	pkg := sanitizeAppPackage(r.Header.Get(appPackageHeader))
	clientAddr := r.RemoteAddr
	proxyProto := "https-h2"
	if r.TLS == nil {
		proxyProto = "h2c"
	}

	diagLog("H2-CONNECT", "host=%s client=%s pkg=%q proto=%s", host, clientAddr, pkg, proxyProto)

	dec := s.TunnelPreflight(host, clientAddr, pkg, proxyProto)
	if dec.Block {
		w.Header().Set("X-Qing-Blocked", dec.Reason)
		if dec.Gateway {
			w.Header().Set("X-Qing-Gateway", "block")
		}
		http.Error(w, "blocked by qing: "+dec.Reason, http.StatusForbidden)
		return
	}

	w.WriteHeader(http.StatusOK)
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}

	port := 443
	if _, p, err := net.SplitHostPort(host); err == nil {
		if v, cerr := strconv.Atoi(p); cerr == nil && v > 0 {
			port = v
		}
	}

	sc := newH2StreamConn(r, w)
	defer sc.Close()
	s.serveTunnelWithLocalApp(sc, host, port, pkg, proxyProto, dec.Bypass, dec.LocalApp)
}

// ---- h2StreamConn：把一条 HTTP/2 stream（r.Body + ResponseWriter）适配为支持 ReadDeadline 的 net.Conn ----

type h2ReadChunk struct {
	data []byte
	err  error
}

type h2StreamConn struct {
	ctx        context.Context
	r          io.ReadCloser
	w          http.ResponseWriter
	flusher    http.Flusher
	localAddr  net.Addr
	remoteAddr net.Addr

	readCh chan h2ReadChunk
	buf    []byte
	eofErr error

	rmu        sync.Mutex
	readDL     time.Time
	deadlineCh chan struct{}

	wmu       sync.Mutex
	closed    atomic.Bool
	done      chan struct{}
	closeOnce sync.Once
}

type h2StaticAddr string

func (a h2StaticAddr) Network() string { return "tcp" }
func (a h2StaticAddr) String() string  { return string(a) }

func newH2StreamConn(r *http.Request, w http.ResponseWriter) *h2StreamConn {
	fl, _ := w.(http.Flusher)
	var la net.Addr = h2StaticAddr("h2-proxy")
	if v, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok && v != nil {
		la = v
	}
	sc := &h2StreamConn{
		ctx:        r.Context(),
		r:          r.Body,
		w:          w,
		flusher:    fl,
		localAddr:  la,
		remoteAddr: h2StaticAddr(r.RemoteAddr),
		readCh:     make(chan h2ReadChunk, 8),
		deadlineCh: make(chan struct{}, 1),
		done:       make(chan struct{}),
	}
	go sc.readPump()
	return sc
}

func (c *h2StreamConn) readPump() {
	defer close(c.readCh)
	tmp := make([]byte, 32*1024)
	for {
		n, err := c.r.Read(tmp)
		if n > 0 {
			cp := make([]byte, n)
			copy(cp, tmp[:n])
			select {
			case c.readCh <- h2ReadChunk{data: cp}:
			case <-c.done:
				return
			case <-c.ctx.Done():
				return
			}
		}
		if err != nil {
			select {
			case c.readCh <- h2ReadChunk{err: err}:
			case <-c.done:
			case <-c.ctx.Done():
			}
			return
		}
	}
}

func (c *h2StreamConn) Read(p []byte) (int, error) {
	if len(c.buf) > 0 {
		n := copy(p, c.buf)
		c.buf = c.buf[n:]
		return n, nil
	}
	if c.eofErr != nil {
		return 0, c.eofErr
	}
	for {
		c.rmu.Lock()
		dl := c.readDL
		c.rmu.Unlock()

		var timer *time.Timer
		var timerCh <-chan time.Time
		if !dl.IsZero() {
			d := time.Until(dl)
			if d <= 0 {
				return 0, os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(d)
			timerCh = timer.C
		}

		select {
		case ch, ok := <-c.readCh:
			if timer != nil {
				timer.Stop()
			}
			if !ok {
				c.eofErr = io.EOF
				return 0, io.EOF
			}
			if len(ch.data) > 0 {
				n := copy(p, ch.data)
				if n < len(ch.data) {
					c.buf = ch.data[n:]
				}
				return n, nil
			}
			if ch.err != nil {
				c.eofErr = ch.err
				return 0, ch.err
			}
		case <-timerCh:
			return 0, os.ErrDeadlineExceeded
		case <-c.deadlineCh:
			if timer != nil {
				timer.Stop()
			}
			// 重新评估新的 deadline
		case <-c.ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return 0, io.EOF
		}
	}
}

func (c *h2StreamConn) Write(p []byte) (int, error) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.closed.Load() {
		return 0, net.ErrClosed
	}
	n, err := c.w.Write(p)
	if err == nil && c.flusher != nil {
		c.flusher.Flush()
	}
	return n, err
}

func (c *h2StreamConn) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	c.closeOnce.Do(func() {
		if c.done != nil {
			close(c.done)
		}
	})
	_ = c.r.Close()
	c.notifyDeadline()
	return nil
}

func (c *h2StreamConn) CloseWrite() error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if c.flusher != nil {
		c.flusher.Flush()
	}
	return nil
}

func (c *h2StreamConn) LocalAddr() net.Addr  { return c.localAddr }
func (c *h2StreamConn) RemoteAddr() net.Addr { return c.remoteAddr }

func (c *h2StreamConn) SetDeadline(t time.Time) error {
	return c.SetReadDeadline(t)
}

func (c *h2StreamConn) SetReadDeadline(t time.Time) error {
	c.rmu.Lock()
	c.readDL = t
	c.rmu.Unlock()
	c.notifyDeadline()
	return nil
}

func (c *h2StreamConn) SetWriteDeadline(t time.Time) error { return nil }

func (c *h2StreamConn) notifyDeadline() {
	select {
	case c.deadlineCh <- struct{}{}:
	default:
	}
}
