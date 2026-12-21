package proxy

// Phase 5 D1/D2：真实 HTTP/3 (QUIC) MITM 解密引擎（基于纯 Go quic-go v0.66）。
//
// 能力：
// 1) 将 SOCKS5 UDP ASSOCIATE 或 TUN UDP 的单条 QUIC 四元组流封装为虚拟 net.PacketConn；
// 2) 由 quic-go + http3.Server 执行真实 QUIC/TLS 1.3 握手、动态提取 SNI、遵循 SSLProxying/autoDecrypt、
//    动态签发叶子证书并解密所有 HTTP/3 流（复用全部重写/断点/脚本/镜像/MapLocal/SSE/限速流水线）；
// 3) 上游优先走 http3.Transport（真实 H3），若上游不支持 QUIC/H3 且请求体可重放则自动无损回退 H2/H1；
// 4) 若客户端证书固定（pinning）导致 QUIC 握手失败，自动记入短时 h3PinFallback 表（5 分钟），
//    后续同一目标 QUIC 自动降级为阻断模式以促使客户端回落 TCP。

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

const h3PinFallbackTTL = 5 * time.Minute

// SetOutboundDialControl 注入出站 socket 控制钩子（供 Windows Wintun TUN 通过 IP_UNICAST_IF 绑物理网卡防环）。
func (s *Server) SetOutboundDialControl(fn func(network, address string, c syscall.RawConn) error) {
	if fn == nil {
		s.outboundCtl.Store((func(string, string, syscall.RawConn) error)(nil))
		return
	}
	s.outboundCtl.Store(fn)
}

func (s *Server) outboundDialControl() func(network, address string, c syscall.RawConn) error {
	if v, ok := s.outboundCtl.Load().(func(string, string, syscall.RawConn) error); ok {
		return v
	}
	return nil
}

// SetOutboundResolver 注入可选的纯 Go 出站 DNS 解析器（Windows Wintun TUN 运行期防止系统解析器回流 TUN）。
func (s *Server) SetOutboundResolver(r *net.Resolver) {
	s.outboundRes.Store(r)
}

func (s *Server) outboundResolver() *net.Resolver {
	if v, ok := s.outboundRes.Load().(*net.Resolver); ok {
		return v
	}
	return nil
}

// isH3PinFallback 判断某域名是否刚刚因客户端证书固定触发过 QUIC 握手失败。
func (s *Server) isH3PinFallback(host string) bool {
	key := strings.ToLower(stripPort(host))
	if key == "" {
		return false
	}
	s.h3PinMu.Lock()
	defer s.h3PinMu.Unlock()
	if s.h3PinUntil == nil {
		return false
	}
	exp, ok := s.h3PinUntil[key]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(s.h3PinUntil, key)
		return false
	}
	return true
}

func (s *Server) markH3PinFallback(host string) {
	key := strings.ToLower(stripPort(host))
	if key == "" {
		return
	}
	s.h3PinMu.Lock()
	if s.h3PinUntil == nil {
		s.h3PinUntil = make(map[string]time.Time)
	}
	s.h3PinUntil[key] = time.Now().Add(h3PinFallbackTTL)
	s.h3PinMu.Unlock()
}

type h3AttemptCtxKey struct{}

type h3Attempt struct {
	dialFailed atomic.Bool
}

func withH3Attempt(ctx context.Context, a *h3Attempt) context.Context {
	return context.WithValue(ctx, h3AttemptCtxKey{}, a)
}

func h3AttemptFrom(ctx context.Context) *h3Attempt {
	a, _ := ctx.Value(h3AttemptCtxKey{}).(*h3Attempt)
	return a
}

// canFallbackFromH3 判定 H3 失败后能否安全降级到 H2/H1：
// - 调用方取消或外层超时绝不降级；
// - 明确在 QUIC 拨号/握手阶段失败（未送出任何请求字节）时任意方法均可降级；
// - 连接已建立后发生的结果未知错误，仅允许只读安全方法降级。
func canFallbackFromH3(reqCtx context.Context, method string, dialFailed bool, err error) bool {
	if err == nil {
		return false
	}
	if reqCtx != nil && reqCtx.Err() != nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if dialFailed {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return isSafeReadOnlyMethod(method)
}

// newH3UpstreamTransport 构造上游 HTTP/3 Transport，动态继承上游 TLS 安全策略与 mTLS 证书。
func (s *Server) newH3UpstreamTransport() *http3.Transport {
	return &http3.Transport{
		QUICConfig: &quic.Config{
			HandshakeIdleTimeout: 1800 * time.Millisecond,
			MaxIdleTimeout:       45 * time.Second,
		},
		Dial: func(ctx context.Context, addr string, tlsCfg *tls.Config, cfg *quic.Config) (*quic.Conn, error) {
			if target, _ := ctx.Value(mapTargetCtxKey{}).(string); target != "" {
				addr = target
			}
			tcfg := tlsCfg.Clone()
			if tcfg == nil {
				tcfg = &tls.Config{}
			}
			// 继承上游 TLS 策略（Insecure / RootCAs / Per-host mTLS）
			if s.transportH2 != nil && s.transportH2.TLSClientConfig != nil {
				base := s.transportH2.TLSClientConfig
				tcfg.InsecureSkipVerify = tcfg.InsecureSkipVerify || base.InsecureSkipVerify
				if base.RootCAs != nil {
					tcfg.RootCAs = base.RootCAs
				}
			}
			if sni := tcfg.ServerName; sni != "" {
				if cert := s.clientCertForHost(addr, sni); cert != nil {
					tcfg.Certificates = []tls.Certificate{*cert}
				}
			}
			// 通过受控 UDP socket 拨号（支持 Windows TUN 出站防环）
			markDialFail := func() {
				if att := h3AttemptFrom(ctx); att != nil {
					att.dialFailed.Store(true)
				}
			}
			var udpAddr *net.UDPAddr
			if res := s.outboundResolver(); res != nil {
				if h, p, splitErr := net.SplitHostPort(addr); splitErr == nil && net.ParseIP(strings.Trim(h, "[]")) == nil {
					if portNum, perr := strconv.Atoi(p); perr == nil {
						if ips, lerr := res.LookupIPAddr(ctx, h); lerr == nil && len(ips) > 0 {
							udpAddr = &net.UDPAddr{IP: ips[0].IP, Port: portNum, Zone: ips[0].Zone}
						}
					}
				}
			}
			var err error
			if udpAddr == nil {
				udpAddr, err = net.ResolveUDPAddr("udp", addr)
			}
			if err != nil {
				markDialFail()
				return nil, err
			}
			// 目标为本机回环时仅绑回环源地址，避免 Windows 测试/本地调试触发防火墙入站弹窗
			bindAddr := ":0"
			if udpAddr.IP != nil && udpAddr.IP.IsLoopback() {
				if udpAddr.IP.To4() != nil {
					bindAddr = "127.0.0.1:0"
				} else {
					bindAddr = "[::1]:0"
				}
			}
			lc := net.ListenConfig{Control: s.outboundDialControl()}
			pc, err := lc.ListenPacket(ctx, "udp", bindAddr)
			if err != nil {
				markDialFail()
				return nil, err
			}
			tr := &quic.Transport{Conn: pc}
			dialCtx, dialCancel := context.WithTimeout(ctx, 1800*time.Millisecond)
			defer dialCancel()
			conn, err := tr.Dial(dialCtx, udpAddr, tcfg, cfg)
			if err != nil {
				_ = tr.Close()
				_ = pc.Close()
				markDialFail()
				return nil, err
			}
			// 自建 quic.Transport 与底层 UDP socket 不受外层 http3.Transport 管理，
			// 在该 QUIC 连接结束时立即释放，避免重连累积 socket 与读循环 goroutine 泄漏。
			go func() {
				<-conn.Context().Done()
				_ = tr.Close()
				_ = pc.Close()
			}()
			return conn, nil
		},
	}
}

// roundTripH3 优先使用 HTTP/3 (QUIC) 发往上游；若上游不支持 H3（且请求体可重放）则自动回退 H2/H1。
func (s *Server) roundTripH3(outReq *http.Request, f *Flow) (*http.Response, error) {
	// 若配置了上游二级代理（HTTP/SOCKS5 不承载直连 H3）且未绕过二级代理，直接走 transportH2。
	if s.transportH3 == nil || (strings.TrimSpace(s.UpstreamProxy()) != "" && !skipUpstreamFrom(outReq.Context())) {
		return s.roundTrip(s.throttleTransportFor(s.transportH2, f, f.Host), outReq, f)
	}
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

	att := &h3Attempt{}
	h3Req := outReq.WithContext(withH3Attempt(outReq.Context(), att))
	h3Tr := s.transportH3
	isolatedH3 := false
	// 设备 Hosts 或指定设备限速命中时使用一次性 H3 transport，避免跨设备串用 QUIC 连接池。
	if s.hostsNeedsPoolIsolation(f, f.Host) || s.throttleNeedsPoolIsolation(f, f.Host) {
		h3Tr = s.newH3UpstreamTransport()
		isolatedH3 = true
	}
	resp, err := h3Tr.RoundTrip(h3Req)
	if err == nil {
		if isolatedH3 {
			resp.Body = wrapBodyOnClose(resp.Body, func() { _ = h3Tr.Close() })
		}
		return resp, nil
	}
	if isolatedH3 {
		_ = h3Tr.Close()
	}
	if !canFallback || !canFallbackFromH3(outReq.Context(), outReq.Method, att.dialFailed.Load(), err) {
		return nil, err
	}
	fallbackReq := outReq.Clone(outReq.Context())
	if fallbackReq.GetBody != nil {
		if rc, gerr := fallbackReq.GetBody(); gerr == nil {
			fallbackReq.Body = rc
		}
	} else if bodyBackup != nil {
		fallbackReq.Body = io.NopCloser(bytes.NewReader(bodyBackup))
	}
	diagLog("H3-FALLBACK", "host=%s h3Err=%v -> fallback h2/h1", outReq.URL.Host, err)
	return s.roundTrip(s.throttleTransportFor(s.transportH2, f, f.Host), fallbackReq, f)
}

// ServeHTTP3PacketConn 在任意 net.PacketConn 上运行真实 HTTP/3 MITM 解密服务端（阻塞直到 pc 关闭或空闲结束）。
func (s *Server) ServeHTTP3PacketConn(pc net.PacketConn, targetHost string, targetPort int, pkg, proxyProto string, localApp ...string) error {
	if s.certMgr == nil {
		return errors.New("certMgr is nil")
	}
	if targetPort <= 0 {
		targetPort = 443
	}
	target := targetHostPort(targetHost, targetPort)

	var gotReq atomic.Bool
	var skippedByPolicy atomic.Bool
	var sniffedSNI atomic.Value

	tlsCfg := &tls.Config{
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{http3.NextProtoH3},
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			sni := strings.TrimSpace(hello.ServerName)
			if sni != "" {
				sniffedSNI.Store(sni)
			}
			leafHost := sni
			if leafHost == "" {
				leafHost = stripPort(target)
			}
			if !s.autoDecrypt.Load() || !s.ShouldDecrypt(leafHost) {
				skippedByPolicy.Store(true)
				return nil, fmt.Errorf("ssl proxying skipped for %s", leafHost)
			}
			if s.AutoBypassEnabled() && !s.IsExplicitlyIncludedHost(leafHost) {
				// 自动绕行按「设备 + 域名」查询：quic-go 会把 ClientHelloInfo.Conn 填成只带地址的
				// 伪连接（见其 tls_config setupConfigForServer），用它解析设备；解析不到时退化为「不限设备」。
				abDevID := ""
				if hello.Conn != nil {
					abDevID = s.autoBypassDeviceID(clientIPOfAddr(remoteAddrString(hello.Conn)))
				}
				if _, hit := s.MatchAutoBypassDevice(abDevID, leafHost); hit {
					skippedByPolicy.Store(true)
					return nil, fmt.Errorf("ssl auto-bypass active for %s", leafHost)
				}
			}
			if s.isH3PinFallback(leafHost) {
				skippedByPolicy.Store(true)
				return nil, fmt.Errorf("h3 pin fallback active for %s", leafHost)
			}
			var upstream *x509.Certificate
			if needUpstreamCert(leafHost) {
				upstream = s.upstreamCertFor(target, leafHost)
			}
			leaf, err := s.certMgr.LeafCertWithUpstream(leafHost, upstream)
			if err != nil {
				return nil, err
			}
			return &tls.Config{
				Certificates: []tls.Certificate{*leaf},
				MinVersion:   tls.VersionTLS13,
				NextProtos:   []string{http3.NextProtoH3},
			}, nil
		},
	}

	opt := tunnelOpt{proxyProto: proxyProto, port: targetPort, pkg: pkg}
	if len(localApp) > 0 {
		opt.localApp = localApp[0]
	}
	h3Srv := &http3.Server{
		TLSConfig: tlsCfg,
		QUICConfig: &quic.Config{
			HandshakeIdleTimeout: 6 * time.Second,
			MaxIdleTimeout:       30 * time.Second,
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !gotReq.Swap(true) && s.AutoBypassEnabled() {
				// 首条 H3 请求被真正解密 ⇒ 证书被信任：开启免疫期，静默断连不再升级为绕行。
				leaf := stripPort(target)
				if v, ok := sniffedSNI.Load().(string); ok && strings.TrimSpace(v) != "" {
					leaf = strings.TrimSpace(v)
				}
				s.RecordMITMSuccess(s.autoBypassDeviceID(clientIPOfAddr(r.RemoteAddr)), leaf)
			}
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				diagLog("H3-PANIC", "host=%s path=%s panic=%v", target, r.URL.Path, rec)
				defer func() { _ = recover() }()
				http.Error(w, "Bad Gateway", http.StatusBadGateway)
			}()
			o := opt
			if v, ok := sniffedSNI.Load().(string); ok {
				o.sni = v
			}
			s.handleH3Request(w, r, target, pkg, r.RemoteAddr, o)
		}),
	}

	diagLog("H3-MITM", "start target=%s proto=%s", target, proxyProto)
	err := h3Srv.Serve(pc)
	_ = h3Srv.Close()
	if !gotReq.Load() && !skippedByPolicy.Load() {
		if v, ok := sniffedSNI.Load().(string); ok && v != "" && err != nil {
			// 客户端建连/握手未完成即断开，很可能是证书固定（pinning）→ 短期回落阻断促其走 TCP，
			// 并同步写入自动绕行表，避免回落 TCP 后再经历一次 MITM 失败。
			s.markH3PinFallback(v)
			// 不再在此处直接写自动绕行表：QUIC 的 Serve 返回错误多为 packetconn 关闭/超时等，无法可靠区分
			// 「客户端拒认证书」与偶发失败，写入会把正常域名误判成证书固定。改为 short 期阻断 H3 促其回落 TCP，
			// 由 TCP 路径据明确的证书告警文本独立判定是否入表。
			diagLog("H3-PIN-FALLBACK", "host=%s sni=%q err=%v", target, v, err)
		}
	}
	return err
}

// handleH3Request 处理一条解密后的 HTTP/3 请求（与 handleH2RequestWithScheme 同构，协议列显示 HTTP/3）。
func (s *Server) handleH3Request(w http.ResponseWriter, r *http.Request, connHost, pkg, clientAddr string, opt tunnelOpt) {
	start := time.Now()
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = connHost
	}
	hostOnly := stripPort(host)

	f := &Flow{
		Method:      r.Method,
		Scheme:      "https",
		Host:        hostOnly,
		Path:        r.URL.Path,
		URL:         "https://" + hostForURL(host) + r.URL.RequestURI(),
		ReqHeaders:  headersToSlice(r.Header),
		ClientModel: clientModelFromUA(r.Header.Get("User-Agent")),
		Time:        start,
		Protocol:    "HTTP/3",
		ProxyProto:  opt.proto("h3"),
		Source:      "qing",
	}
	f.setClientWithLocalApp(clientAddr, pkg, opt.localApp)
	f.ConnID = s.connIDFor(clientAddr)
	f.StreamID = s.nextStreamID(clientAddr, "HTTP/3")
	setServerAddr(f, host, opt.portOr(443))
	f.ReqStartMs = start.UnixMilli()
	f.ID = s.nextID()

	switch s.gatewayL7Gate(f, r, func() { <-r.Context().Done() }) {
	case gwGateBlocked:
		s.finish(f, w, http.StatusForbidden, "blocked by qing: gateway", nil, start)
		return
	case gwGateSuspended:
		return
	}

	s.publishStarted(f)
	defer s.finishPending(f)

	rb, _, rberr := s.prepareReqBody(f, r, s.reqCaptureLimit(f))
	if rberr != nil {
		s.finish(f, w, 502, "Bad Request", nil, start)
		return
	}
	reqBody := rb.full
	var ruleBody *[]byte
	if rb.cap == nil {
		rb.recordFull(f, r)
		rb.recordReqTrailers(f, r)
		ruleBody = &reqBody
	} else if hasRequestBodyRule(s.rulesForFlow(f), f) {
		f.noteReqBodyRulesSkipped(r.ContentLength, s.maxBodyCapture)
	}
	if s.applyRequestRules(f, r, ruleBody) {
		s.finish(f, w, http.StatusForbidden, "blocked by qing: gateway", nil, start)
		return
	}
	f.ReqEndMs = time.Now().UnixMilli()

	if !s.awaitRequestBreakpoint(f, r, &reqBody, rb.cap == nil) {
		f.Error = "断点中止"
		s.publish(f)
		panic(http.ErrAbortHandler)
	}
	reqBody = s.ApplyScriptRequest(f, r, reqBody, rb.cap == nil)
	mirrorT := s.ApplyMirror(f, reqBody)
	ipDialTarget, ipInsecure := applyUpstreamIdentity(f, host, opt.sni, hostForURL(host))

	outReq, err := http.NewRequestWithContext(r.Context(), r.Method, f.URL, rb.forwardReader(reqBody))
	if err != nil {
		s.finish(f, w, 502, "Bad Request", nil, start)
		return
	}
	outReq.Header = cloneHeader(r.Header)
	sanitizeRequestHeaders(outReq.Header, false)
	if rb.cap == nil && len(r.Trailer) == 0 {
		outReq.ContentLength = int64(len(reqBody))
	}

	if blocked, why := s.ShouldBlockHostForClient(f.Host, f.AppName, f.AppPackage); blocked {
		f.StatusCode = http.StatusForbidden
		f.Error = "被拦截：" + why
		f.markInterceptor("gate", "", "", HitDirRequest)
		w.Header().Set("X-Qing-Blocked", why)
		http.Error(w, "blocked by qing: "+why, http.StatusForbidden)
		s.publish(f)
		return
	}

	mapDialHit := ""
	if rule, ok := s.MapTargetFor(f.Host, r.URL.Path); ok {
		if rule.IsFile {
			s.respondMapLocal(f, w, rule, r.Method, start)
			return
		}
		if dial := mapDialTarget(rule, f.Scheme); dial != "" {
			outReq = outReq.WithContext(withMapTarget(outReq.Context(), dial))
			f.markInterceptor("mapLocal", "", rule.Pattern, HitDirRequest)
			mapDialHit = dial
		}
	}
	// 设备 Hosts：优先级 Mirror > MapLocal > 设备 Hosts > 系统 DNS/hosts。
	if mirrorT == nil && mapDialHit == "" {
		if dial, ok := s.HostsTargetFor(f.ClientIP, f.Host, hostsDefaultPort(f.URL, f.Scheme)); ok {
			diagLog("HOSTS", "dial->%s client=%s host=%s", dial, f.ClientIP, f.Host)
			outReq = outReq.WithContext(withHostsTarget(outReq.Context(), dial))
			mapDialHit = dial
		}
	}
	s.sanitizeAntiHeaders(outReq.Header)
	s.stickyApplyToRequest(outReq)
	outReq.Header.Del("Expect")
	outReq.Header.Del(appPackageHeader)
	if h := resolveOutboundHost(f, outReq, r.Host, host); h != "" {
		outReq.Host = h
	}
	mirrorT.applyTo(outReq)

	switch s.throttleBeforeRequest(r.Context(), f, f.Host) {
	case throttleHang:
		<-r.Context().Done()
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	case throttleDrop:
		rb.drain()
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		panic(http.ErrAbortHandler)
	case throttleAbort:
		return
	}

	ipt := &fetchTrace{}
	outReq = outReq.WithContext(ipt.withTrace(outReq.Context()))
	outReq = outReq.WithContext(withDialFlow(outReq.Context(), f))
	if dial, _ := chooseDialTarget(mapDialHit, ipDialTarget); dial != "" {
		outReq = outReq.WithContext(withMapTarget(outReq.Context(), dial))
	}
	if ipInsecure {
		outReq = outReq.WithContext(withUpstreamInsecure(outReq.Context()))
	}

	resp, err := s.roundTripH3(outReq, f)
	if rb.cap != nil {
		rb.recordCaptured(f, r)
		rb.recordReqTrailers(f, r)
	}
	if err != nil {
		ipt.apply(f)
		f.Error = err.Error()
		s.finish(f, w, 502, "Bad Gateway", nil, start)
		return
	}
	defer resp.Body.Close()

	ipt.apply(f)
	if act := s.gatewayResponseAction(f); act != gwRespNone {
		if act == gwRespSuspendIn {
			<-r.Context().Done()
		}
		s.markGatewayInbound(f, resp, act)
		panic(http.ErrAbortHandler)
	}

	f.StatusCode = resp.StatusCode
	respRules := s.rulesForFlow(f)
	respLimit := s.respCaptureLimit(f)
	wantRespBody := hasResponseBodyRule(respRules, f) || s.hasBreakpointRule(f, phaseResponse) || s.HasScriptRule(f, phaseResponse)
	needRespBody := wantRespBody && resp.ContentLength >= 0 && resp.ContentLength <= respLimit

	if needRespBody {
		raw, trunc := readBodyCapped(resp.Body, respLimit)
		respCT := resp.Header.Get("Content-Type")
		isBinProto := isBinaryProtoContentType(respCT)
		enc := contentEncodingOf(resp.Header)
		f.RespBody = decodeContent(raw, enc)
		f.captureImageBody(respCT, enc, raw)
		f.RespBodyKept = int64(len(raw))
		f.RespTruncated = trunc || f.RespTruncated
		bodyBytes := []byte(f.RespBody)
		if isBinProto {
			bodyBytes = raw
		}
		s.applyResponseRules(f, resp, &bodyBytes)
		if !s.awaitResponseBreakpoint(f, resp, &bodyBytes) {
			s.publish(f)
			panic(http.ErrAbortHandler)
		}
		bodyBytes = s.ApplyScriptResponse(f, resp, bodyBytes)
		unchangedBin := isBinProto && bytes.Equal(bodyBytes, raw)
		if !unchangedBin {
			resp.Header.Del("Content-Encoding")
		}
		resp.Header.Del("Transfer-Encoding")
		resp.Header.Del("Content-Length")
		s.stripAltSvcIfEnabled(resp.Header)
		hasTrailers := len(resp.Trailer) > 0 || resp.Header.Get("Trailer") != "" || IsGRPCContentType(respCT)
		if !hasTrailers {
			resp.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
		}
		s.throttleBeforeResponse(r.Context(), f, f.Host)
		s.throttleBeforeResponseDeadline(r.Context(), f, f.Host, start)
		for k, vs := range resp.Header {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		f.RespStartMs = time.Now().UnixMilli()
		total := 0
		if len(bodyBytes) > 0 {
			if n, werr := w.Write(bodyBytes); werr != nil {
				f.Error = werr.Error()
			} else {
				total = n
			}
		}
		writeTrailersToResponseWriter(w, resp.Trailer)
		if !f.RespTruncated {
			f.RespBodyKept = int64(total)
		}
		s.finishUpstream(f, resp, r, total, start)
		return
	}

	if hasResponseRule(respRules, f) {
		s.applyResponseRules(f, resp, nil)
	}
	stripResponseHopByHop(resp.Header)
	s.stripAltSvcIfEnabled(resp.Header)
	s.throttleBeforeResponse(r.Context(), f, f.Host)
	s.throttleBeforeResponseDeadline(r.Context(), f, f.Host, start)
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	f.RespStartMs = time.Now().UnixMilli()

	flusher, _ := w.(http.Flusher)
	ct := resp.Header.Get("Content-Type")
	capture, omitReason := shouldCaptureBodyReason(ct, resp.ContentLength)
	var captured []byte
	spool := s.newRespSpoolRun(f, ct, resp.ContentLength, func() []byte { return captured })
	sseSess, sseLive := f.attachSSE(ct, contentEncodingOf(resp.Header), nil)
	if sseSess != nil {
		s.publish(f)
	}
	var seen, total int64
	var readErr error
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			seen += int64(n)
			if capture && int64(len(captured)) < s.maxBodyCapture {
				captured = append(captured, buf[:n]...)
			}
			if sseLive {
				sseSess.Feed(buf[:n])
			}
			spool.Write(buf[:n])
			if _, werr := w.Write(buf[:n]); werr != nil {
				f.Error = werr.Error()
				break
			}
			total += int64(n)
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				readErr = rerr
				if f.Error == "" {
					f.Error = rerr.Error()
				}
			}
			break
		}
	}
	spool.Close()
	if capture {
		if int64(len(captured)) > s.maxBodyCapture {
			captured = captured[:s.maxBodyCapture]
		}
		enc := contentEncodingOf(resp.Header)
		f.RespBody = decodeContent(captured, enc)
		f.captureImageBody(ct, enc, captured)
		f.RespBodyKept = int64(len(captured))
		if seen > int64(len(captured)) {
			f.RespTruncated = true
		}
	} else {
		f.RespBody = ""
		if f.RespBodyOmitted == "" {
			f.RespBodyOmitted = omitReason
		}
	}
	f.finishSSE(sseSess, sseLive, f.RespBody)
	if readErr == nil {
		writeTrailersToResponseWriter(w, resp.Trailer)
	}
	s.finishUpstream(f, resp, r, int(total), start)
	if readErr != nil {
		panic(http.ErrAbortHandler)
	}
}

// ---- 虚拟 PacketConn（把 SOCKS5 UDP / TUN UDP 会话接入 quic-go） ----

type h3Packet struct {
	data []byte
	addr net.Addr
}

type h3VirtualPacketConn struct {
	localAddr  net.Addr
	remoteAddr net.Addr
	writeBack  func([]byte) error
	inCh       chan h3Packet
	dlMu       sync.Mutex
	readDL     time.Time
	dlCh       chan struct{}
	closed     atomic.Bool
	closeCh    chan struct{}
}

func newH3VirtualPacketConn(localAddr, remoteAddr net.Addr, writeBack func([]byte) error) *h3VirtualPacketConn {
	return &h3VirtualPacketConn{
		localAddr:  localAddr,
		remoteAddr: remoteAddr,
		writeBack:  writeBack,
		inCh:       make(chan h3Packet, 256),
		dlCh:       make(chan struct{}, 1),
		closeCh:    make(chan struct{}),
	}
}

func (c *h3VirtualPacketConn) Feed(data []byte) bool {
	if c.closed.Load() {
		return false
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	select {
	case c.inCh <- h3Packet{data: cp, addr: c.remoteAddr}:
		return true
	default:
		return false
	}
}

func (c *h3VirtualPacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	for {
		if c.closed.Load() {
			return 0, nil, net.ErrClosed
		}
		c.dlMu.Lock()
		dl := c.readDL
		c.dlMu.Unlock()

		var timer *time.Timer
		var timerCh <-chan time.Time
		if !dl.IsZero() {
			d := time.Until(dl)
			if d <= 0 {
				return 0, nil, os.ErrDeadlineExceeded
			}
			timer = time.NewTimer(d)
			timerCh = timer.C
		}

		select {
		case pkt := <-c.inCh:
			if timer != nil {
				timer.Stop()
			}
			n := copy(p, pkt.data)
			return n, pkt.addr, nil
		case <-timerCh:
			return 0, nil, os.ErrDeadlineExceeded
		case <-c.dlCh:
			if timer != nil {
				timer.Stop()
			}
		case <-c.closeCh:
			if timer != nil {
				timer.Stop()
			}
			return 0, nil, net.ErrClosed
		}
	}
}

func (c *h3VirtualPacketConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	if c.closed.Load() {
		return 0, net.ErrClosed
	}
	if err := c.writeBack(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *h3VirtualPacketConn) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	close(c.closeCh)
	return nil
}

func (c *h3VirtualPacketConn) LocalAddr() net.Addr           { return c.localAddr }
func (c *h3VirtualPacketConn) SetDeadline(t time.Time) error { return c.SetReadDeadline(t) }
func (c *h3VirtualPacketConn) SetReadDeadline(t time.Time) error {
	c.dlMu.Lock()
	c.readDL = t
	c.dlMu.Unlock()
	select {
	case c.dlCh <- struct{}{}:
	default:
	}
	return nil
}
func (c *h3VirtualPacketConn) SetWriteDeadline(time.Time) error { return nil }

// h3MITMSession 封装一条 SOCKS5 UDP 四元组的 HTTP/3 MITM 会话。
type h3MITMSession struct {
	vpc        *h3VirtualPacketConn
	lastActive atomic.Int64
}

func (s *Server) StartHTTP3MITMSession(targetHost string, targetPort int, clientAddr net.Addr, pkg, proxyProto string, writeBack func([]byte) error, localApp ...string) *h3MITMSession {
	local := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: targetPort}
	if clientAddr == nil {
		clientAddr = &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0}
	}
	vpc := newH3VirtualPacketConn(local, clientAddr, writeBack)
	sess := &h3MITMSession{vpc: vpc}
	sess.lastActive.Store(time.Now().UnixNano())
	go func() {
		_ = s.ServeHTTP3PacketConn(vpc, targetHost, targetPort, pkg, proxyProto, localApp...)
	}()
	return sess
}

func (h *h3MITMSession) Feed(data []byte) {
	h.lastActive.Store(time.Now().UnixNano())
	h.vpc.Feed(data)
}

func (h *h3MITMSession) Close() {
	if h != nil && h.vpc != nil {
		_ = h.vpc.Close()
	}
}

// ServeHTTP3Conn 把一条已连接的 UDP net.Conn（如 TUN 的 gonet.UDPConn）接入真实 HTTP/3 MITM。
func (s *Server) ServeHTTP3Conn(conn net.Conn, targetHost string, targetPort int, pkg, proxyProto string) {
	s.ServeHTTP3ConnWithLocalApp(conn, targetHost, targetPort, pkg, "", proxyProto)
}

// ServeHTTP3ConnWithLocalApp 在 ServeHTTP3Conn 基础上支持显式传入桌面端本机发起进程名。
func (s *Server) ServeHTTP3ConnWithLocalApp(conn net.Conn, targetHost string, targetPort int, pkg, localApp, proxyProto string) {
	if conn == nil {
		return
	}
	vpc := newH3VirtualPacketConn(conn.LocalAddr(), conn.RemoteAddr(), func(p []byte) error {
		_, err := conn.Write(p)
		return err
	})
	defer vpc.Close()
	go func() {
		buf := make([]byte, 65535)
		for {
			_ = conn.SetReadDeadline(time.Now().Add(35 * time.Second))
			n, err := conn.Read(buf)
			if n > 0 {
				vpc.Feed(buf[:n])
			}
			if err != nil {
				_ = vpc.Close()
				return
			}
		}
	}()
	if localApp != "" {
		_ = s.ServeHTTP3PacketConn(vpc, targetHost, targetPort, pkg, proxyProto, localApp)
		return
	}
	_ = s.ServeHTTP3PacketConn(vpc, targetHost, targetPort, pkg, proxyProto)
}
