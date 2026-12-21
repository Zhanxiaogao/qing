package proxy

// 见 SPEC/ref §7
//
// # 为什么需要
//
// 此前 MITM 的 tls.Config **没有声明 ALPN**，于是：
// - gRPC / 只跑 h2 的客户端**根本连不上**（协商不到 h2 就放弃，不会「降级」）；
// - 浏览器只能回落 HTTP/1.1，抓包现场与现代流量的真实链路不一致
// （h2 的多路复用、`:authority`、头部压缩、RST_STREAM 全都观察不到）。
//
// # 怎么做的
//
// **客户端腿**：MITM 的 tls.Config 声明 `NextProtos: ["h2","http/1.1"]`。
// 客户端选中 h2 时，把这条**已经握手完成**的 TLS 连接交给 golang.org/x/net/http2
// 的 `Server.ServeConn` —— 帧层、HPACK、流控、多路复用、流优先级全部由它负责，
// 我们只在 `http.Handler` 这一层做「记录 → 重写规则 → 断点 → 转发上游 → 回写」，
// 与 HTTP/1.1 各条路径共用同一套构件（prepareReqBody / applyRequestRules /
// awaitRequestBreakpoint / transport / finish / publish）。
//
// 为什么不用 net/http 内置的 h2：Go 1.24 起它默认不声明
// SETTINGS_ENABLE_CONNECT_PROTOCOL（RFC 8441），只有进程启动前设置
// GODEBUG=http2xconnect=1 才打开。本程序要无条件支持 RFC 8441，
// 因此改用 x/net/http2（固定 v0.62.0）并用 h2xconnect.go 的 go:linkname
// 打开它的包级开关。
//
// **上游腿**：客户端腿是 h2 时用启用 ALPN 的 transport 转发，让上游协议与真实客户端一致；
// 客户端腿是 h1 时仍走 h1（该 transport 上 ForceAttemptHTTP2=false）——
// 不能把 h1 语义的请求（典型是 `Upgrade: websocket` 的 ws 握手）强行塞进 h2，
// h2 根本没有 101 / Upgrade。
//
// # 已知边界（如实标注）
//
// - **h2 上的 WebSocket（RFC 8441 扩展 CONNECT）已支持**：
// 客户端腿完整接住 h2 扩展 CONNECT，上游桥接标准 h1 WebSocket（见 h2ws.go）。
// - **请求方向的 trailers 需要客户端预先声明**：标准库 h2 服务端只把 `trailer` 头里
// 声明过的键回填给 handler（internal/http2/server.go 的 copyTrailersToHandlerRequest
// 注释写着「Only copy it over it was pre-declared」）。gRPC 的尾字段只在响应方向，
// 所以这条限制实际影响面极小。响应方向无此限制，已完整转发。
// - **CONNECT / 反向代理类 h2 扩展方法**中，只有 `:protocol=websocket` 被实现；
// 其它协议（webtransport 等）返回 501。

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/http2"
)

// h2ErrorWriter 把 h2 协议级错误转给 diagLog（GUI 版没有 stderr）。
type h2ErrorWriter struct{}

func (h2ErrorWriter) Write(p []byte) (int, error) {
	line := strings.TrimSpace(string(p))
	if line != "" {
		diagLog("H2-ERR", "%s", line)
	}
	return len(p), nil
}

// h2IdleTimeout 是「整条连接上没有任何活跃流」时允许的空闲时长。
//
// 只设 IdleTimeout，**不设**读/写总超时：
// - IdleTimeout 只在「没有活跃流」时计时，对长下载 / SSE / ws 流零影响；
// - 读/写总超时按「整条连接」计时，会直接掐断长流，必须保持 0。
const (
	h2IdleTimeout              = 120 * time.Second
	h2MaxReadFrameSize         = 256 * 1024
	h2MaxUploadBufferPerConn   = 8 << 20
	h2MaxUploadBufferPerStream = 4 << 20
)

// newH2Server 构造「接管一条 ALPN 已协商为 h2 的 TLS 连接」用的 h2 服务端。
//
// ：从 net/http 内置 h2 改为 golang.org/x/net/http2。
// 原因：Go 1.24 起内置 h2 默认**不**声明 SETTINGS_ENABLE_CONNECT_PROTOCOL，
// 只有 GODEBUG=http2xconnect=1 才打开；而我们要无条件支持 RFC 8441。
// x/net 的开关同样是包级变量，见 h2xconnect.go 的 go:linkname（固定 v0.62.0）。
func newH2Server(handler http.Handler) *http2.Server {
	// 构建漏带 -tags http2legacy 时，RFC 8441 会静默失效（见 h2xconnect.go）。
	// 这里只提醒一次，方便现场从日志判断「为什么浏览器不走 h2 WS」。
	if !h2LegacyBuild {
		h2NoLegacyWarnOnce.Do(func() {
			log.Printf("警告：本构建未带 -tags http2legacy，RFC 8441（h2 WebSocket 扩展 CONNECT）不会生效，浏览器会回落 h1 WS")
		})
	}
	return &http2.Server{
		IdleTimeout:                  h2IdleTimeout,
		MaxReadFrameSize:             h2MaxReadFrameSize,
		MaxUploadBufferPerConnection: h2MaxUploadBufferPerConn,
		MaxUploadBufferPerStream:     h2MaxUploadBufferPerStream,
	}
}

var h2NoLegacyWarnOnce sync.Once

// serveH2Tunnel 用 h2 服务端接管一条已握手的 TLS 连接（阻塞到连接结束）。
func (s *Server) serveH2Tunnel(tlsConn net.Conn, host, pkg string, opts ...tunnelOpt) (handled bool) {
	return s.serveH2TunnelScheme(tlsConn, host, pkg, "https", opts...)
}

// serveH2TunnelScheme 用 h2 服务端接管一条连接（scheme="https" 为 TLS h2；scheme="http" 为明文 h2c）。
func (s *Server) serveH2TunnelScheme(tlsConn net.Conn, host, pkg, scheme string, opts ...tunnelOpt) (handled bool) {
	if scheme == "" {
		scheme = "https"
	}
	opt := tunnelOpt{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	clientAddr := ""
	if ra := tlsConn.RemoteAddr(); ra != nil {
		clientAddr = ra.String()
	}

	var did atomic.Bool
	oc := newH2ReqOrderConn(tlsConn)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !did.Swap(true) && opt.onFirstReq != nil {
			// 首条 H2 请求抵达即刻标记成功解密，避免长连接未关闭前并发冗余连接误触静默绕行。
			opt.onFirstReq()
		}
		if reqOrder := oc.takeOrder(r.Method, r.URL.RequestURI()); len(reqOrder) > 0 {
			r = r.WithContext(withReqHeaderOrder(r.Context(), reqOrder))
		}
		// 单条流处理失败（panic）不能拖垮整条连接上的其它流 —— h2 是多路复用的，
		// 一个请求炸掉就让整条连接报废的话，用户会看到「一访问某接口整站就断」。
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			// （关键）：断点「中止」用 panic(http.ErrAbortHandler) 表达
			// 「模拟网络中断」。这个哨兵值必须**原样再抛**，交给标准库去发 RST_STREAM；
			// 若在这里被吞成 http.Error(502)，中止就又变回「回 502」了（本轮要修掉的正是它）。
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			diagLog("H2-PANIC", "host=%s path=%s panic=%v", host, r.URL.Path, rec)
			defer func() { _ = recover() }() // 已经写过响应头时 http.Error 会 panic，忽略
			http.Error(w, "Bad Gateway", http.StatusBadGateway)
		}()
		// RFC 8441：扩展 CONNECT（:protocol=websocket）走 WS 桥接，不能当普通 h2 请求处理。
		if isH2WebSocketRequest(r) {
			s.handleH2WebSocket(w, r, host, pkg, clientAddr, opt)
			return
		}
		// 其它 :protocol（webtransport 等）当前不支持，明确 501，避免被当成普通 CONNECT 误转发。
		if r.Method == http.MethodConnect && strings.TrimSpace(r.Header.Get(":protocol")) != "" {
			http.Error(w, "unsupported extended CONNECT protocol", http.StatusNotImplemented)
			return
		}
		s.handleH2RequestWithScheme(w, r, host, pkg, clientAddr, scheme, opt)
	})

	srv := newH2Server(handler)

	diagLog("H2-TUNNEL", "host=%s client=%s pkg=%q scheme=%s 接管", host, clientAddr, pkg, scheme)
	srv.ServeConn(oc, &http2.ServeConnOpts{
		Handler:    handler,
		BaseConfig: &http.Server{ErrorLog: log.New(h2ErrorWriter{}, "", 0)},
	})
	diagLog("H2-TUNNEL", "host=%s client=%s 结束", host, clientAddr)
	return did.Load()
}

// handleH2Request 处理一条解密后的 HTTPS HTTP/2 请求（兼容旧调用签名）。
func (s *Server) handleH2Request(w http.ResponseWriter, r *http.Request, connHost, pkg, clientAddr string, opt tunnelOpt) {
	s.handleH2RequestWithScheme(w, r, connHost, pkg, clientAddr, "https", opt)
}

// handleH2RequestWithScheme 处理一条 HTTP/2 请求（scheme="https" 或 "http"/h2c）。
func (s *Server) handleH2RequestWithScheme(w http.ResponseWriter, r *http.Request, connHost, pkg, clientAddr, scheme string, opt tunnelOpt) {
	if scheme == "" {
		scheme = "https"
	}
	defaultPort := 443
	if scheme == "http" {
		defaultPort = 80
	}
	start := time.Now()

	// h2 的目标由 `:authority` 决定（Go 把它放进 r.Host）；缺省时回落到 CONNECT 目标。
	// 注意这里**不做**「去掉端口」的处理 —— 非 443 的 HTTPS 靠端口路由，
	// 这正是 B1 修复（Host 头丢端口）在 h2 路径上的对应要求。
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = connHost
	}
	hostOnly := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		hostOnly = h
	}

	f := &Flow{
		Method:      r.Method,
		Scheme:      scheme,
		Host:        hostOnly,
		Path:        r.URL.Path,
		URL:         scheme + "://" + hostForURL(host) + r.URL.RequestURI(),
		ReqHeaders:  headersToSliceOrdered(r.Header, reqHeaderOrderFrom(r.Context())),
		ClientModel: clientModelFromUA(r.Header.Get("User-Agent")),
		Time:        start,
		// 与 h1 路径一致地展示协议名（h2 统一显示 HTTP/2，不写 2.0）
		Protocol:   protoLabel(r.Proto),
		ProxyProto: opt.proto(scheme),
		Source:     "qing",
	}
	f.setClientWithLocalApp(clientAddr, pkg, opt.localApp)
	f.ConnID = s.connIDFor(clientAddr)
	f.StreamID = s.nextStreamID(clientAddr, r.Proto)
	setServerAddr(f, host, opt.portOr(defaultPort))
	f.ReqStartMs = start.UnixMilli()
	// 在 setClient 之后、gatewayL7Gate/publishStarted 之前分配 ID，避免占号后阻塞导致跳号晚到。
	f.ID = s.nextID()

	// 网关 L7：在 publishStarted 之前判，见 handlePlainHTTP 的说明。
	// h2 的「挂起」等请求 context 结束（客户端取消该流或断开连接）。
	switch s.gatewayL7Gate(f, r, func() { <-r.Context().Done() }) {
	case gwGateBlocked:
		s.finish(f, w, http.StatusForbidden, "blocked by qing: gateway", nil, start)
		return
	case gwGateSuspended:
		return
	}

	// （用户需求）：**请求一开始就上屏**一条「进行中」，完成时由各路径的
	// publish(f) 原地更新成最终状态；finishPending 兜住任何漏 publish 的 return 分支。
	s.publishStarted(f)
	defer s.finishPending(f)

	// 请求体：与其它路径同一套「边转发边捕获」（未知长度时走 bodyCaptureReader 旁听）
	rb, _, rberr := s.prepareReqBody(f, r, s.reqCaptureLimit(f))
	if rberr != nil {
		s.finish(f, w, 502, "Bad Request", nil, start)
		return
	}
	reqBody := rb.full
	var ruleBody *[]byte
	if rb.cap == nil {
		rb.recordFull(f, r)
		// A5：请求尾字段（整读分支下值已齐）
		rb.recordReqTrailers(f, r)
		ruleBody = &reqBody
	} else if hasRequestBodyRule(s.rulesForFlow(f), f) {
		// B8：同 h1 各条路径 —— 拿不到完整正文时请求体重写会静默失效。
		f.noteReqBodyRulesSkipped(r.ContentLength, s.maxBodyCapture)
	}
	// 网关 L7 每次都要判（跟正文无关），所以放在上面那个分支之外。
	if s.applyRequestRules(f, r, ruleBody) {
		s.finish(f, w, http.StatusForbidden, "blocked by qing: gateway", nil, start)
		return
	}
	f.ReqEndMs = time.Now().UnixMilli()

	// 中止 = **断开连接**（模拟网络中断）。h2 下 panic(http.ErrAbortHandler)
	// 让标准库只发 RST_STREAM，不拆整条复用连接（同 gatewayResponseAction 的做法）。
	if !s.awaitRequestBreakpoint(f, r, &reqBody, rb.cap == nil) {
		f.Error = "断点中止"
		s.publish(f)
		panic(http.ErrAbortHandler)
	}
	// 扩展拦截器：先跑请求阶段脚本（可能改 method / URL / 头 / 正文），
	// 再把**最终即将发出的那一份**请求复制给镜像。
	// 顺序不能反 —— 镜像的语义是「真的发出去的那一份的副本」。
	// bodyComplete=false 表示正文走了流式（长度未知或超捕获上限）：
	// 此时脚本仍可改头/改 URL，但对正文的修改无法生效，ApplyScriptRequest 会给出提示。
	reqBody = s.ApplyScriptRequest(f, r, reqBody, rb.cap == nil)
	// 镜像：改向。命中会改写 f.URL，下面的 http.NewRequest 自然接住。
	mirrorT := s.ApplyMirror(f, reqBody)

	// ：IP 目标的上游身份修正（与 h1 的 handleMITMRequest 同语义）。
	// h2 的 :authority 通常已是域名，但「客户端连 IP」同样存在（SocksDroid 走 h2 时）。
	// 嗅探到的 SNI 由 tunnelOpt 带下来；没有就降级校验。
	// 传 hostForURL(host) 作「原始 authority」：函数内部据此判断有没有被镜像/脚本改向过。
	ipDialTarget, ipInsecure := applyUpstreamIdentity(f, host, opt.sni, hostForURL(host))

	outReq, err := http.NewRequestWithContext(r.Context(), r.Method, f.URL, rb.forwardReader(reqBody))
	if err != nil {
		s.finish(f, w, 502, "Bad Request", nil, start)
		return
	}
	outReq.Header = cloneHeader(r.Header)
	// 逐跳头剥离：h2 没有 Connection / Upgrade 语义，keepUpgrade 一律 false
	sanitizeRequestHeaders(outReq.Header, false)
	// 整读分支显式给长度（同 h1 各路径）：http.NewRequest 拿到的是 NopCloser、长度未知，
	// 不补就会退化成 chunked；断点改过正文后长度头也得跟着新字节走。
	if rb.cap == nil && len(r.Trailer) == 0 {
		outReq.ContentLength = int64(len(reqBody))
	}

	// A13：按 h2 :authority（= f.Host）判拦截；A10：本地映射。
	// 与 h1 各条路径同语义 —— h2 只是换了个帧层，策略必须一致，
	// 否则「浏览器走 h2 就绕过了拦截名单」，等于没拦。
	if blocked, why := s.ShouldBlockHostForClient(f.Host, f.AppName, f.AppPackage); blocked {
		diagLog("GATE-BLOCK", "h2 host=%s reason=%s", f.Host, why)
		f.StatusCode = http.StatusForbidden
		f.Error = "被拦截：" + why
		f.markInterceptor("gate", "", "", HitDirRequest) // 标记「网关」，让「拦截器 = 网关」这条搜索条件能命中
		w.Header().Set("X-Qing-Blocked", why)
		http.Error(w, "blocked by qing: "+why, http.StatusForbidden)
		s.publish(f)
		return
	}
	// mapDialHit 记录用户显式地址映射是否已改写拨号目标（同 h1，见 Gap 2 说明）。
	mapDialHit := ""
	if rule, ok := s.MapTargetFor(f.Host, r.URL.Path); ok {
		if rule.IsFile {
			diagLog("MAP-LOCAL", "file->%s host=%s path=%s", rule.Target, f.Host, r.URL.Path)
			s.respondMapLocal(f, w, rule, r.Method, start)
			return
		}
		if dial := mapDialTarget(rule, f.Scheme); dial != "" {
			diagLog("MAP-LOCAL", "dial->%s host=%s path=%s", dial, f.Host, r.URL.Path)
			outReq = outReq.WithContext(withMapTarget(outReq.Context(), dial))
			f.markInterceptor("mapLocal", "", rule.Pattern, HitDirRequest)
			mapDialHit = dial
		}
	}
	// 设备 Hosts：优先级 Mirror > MapLocal > 设备 Hosts > 系统 DNS/hosts，命中时强制直连并让 IP 自动修正让路。
	if mirrorT == nil && mapDialHit == "" {
		if dial, ok := s.HostsTargetFor(f.ClientIP, f.Host, hostsDefaultPort(f.URL, f.Scheme)); ok {
			diagLog("HOSTS", "dial->%s client=%s host=%s", dial, f.ClientIP, f.Host)
			outReq = outReq.WithContext(withHostsTarget(outReq.Context(), dial))
			mapDialHit = dial
		}
	}
	// A11：anticache / anticomp
	s.sanitizeAntiHeaders(outReq.Header)
	// A12：会话粘性 —— 补齐 Cookie / Authorization（默认关，关闭时只有一次原子读）
	s.stickyApplyToRequest(outReq)
	// h2 明确允许、且 gRPC / gRPC-Web 依赖 `te: trailers`（RFC 7540 §8.1.2.2）。
	// 上面的逐跳头剥离会把 Te 一起删掉，这里只把合法的 trailers 值补回去 ——
	// 即使上游最终是 h1，转发「值为 trailers 的 TE」也是 RFC 7230 §4.3 允许的那一种。
	if strings.Contains(strings.ToLower(r.Header.Get("Te")), "trailers") {
		outReq.Header.Set("Te", "trailers")
	}
	outReq.Header.Del("Expect")
	outReq.Header.Del(appPackageHeader)
	// 统一消费重定向 PreserveHost 与客户端声明的权威（:authority → Host / :authority）
	if h := resolveOutboundHost(f, outReq, r.Host, host); h != "" {
		outReq.Host = h
	}
	// 镜像：Host 头策略 + SNI（必须在 :authority 定稿之后）
	mirrorT.applyTo(outReq)
	// A5：请求尾字段（h2 客户端腿要生效**必须**由客户端预先声明 `trailer` 头 ——
	// 标准库 h2 服务端只把「声明过的键」回填给 handler，未声明的进不来。
	// gRPC 的尾字段只在响应方向，所以这条限制实际影响面极小，但要知道）。
	if !forwardReqTrailers(outReq, r.Trailer) && rb.cap != nil && r.ContentLength >= 0 {
		outReq.ContentLength = r.ContentLength
	}

	// 网速限制·请求级：丢包掷骰 +「延迟放行」的请求前等待。
	// 放在本地映射之后：Map Local 直接回文件、不去上游，不该被丢包打断。
	// 定板：「离线（无响应）」挂住、其余丢包断开当前流，都不再回 502。
	switch s.throttleBeforeRequest(r.Context(), f, f.Host) {
	case throttleHang:
		// 「离线（无响应）」：不发任何帧，挂到客户端自己放弃（这里也不排空 body）。
		<-r.Context().Done()
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	case throttleDrop:
		// 排空请求体：下面立刻 abort，不排空客户端会继续上传一个没人读的 body。
		rb.drain()
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		// 与断点中止同款：panic(ErrAbortHandler) 让 net/http 发 RST_STREAM。
		panic(http.ErrAbortHandler)
	case throttleAbort:
		return
	}

	// 捕获真实服务器 IP。
	// 此前只有 h1 MITM 装了 httptrace，而现代站点绝大多数走 HTTP/2 ——
	// 于是「服务器IP」列大面积显示成域名。
	ipt := &fetchTrace{}
	outReq = outReq.WithContext(ipt.withTrace(outReq.Context()))

	// 上游协议跟随客户端腿：h2 客户端 → 允许协商 h2；h1 客户端 → 强制 h1
	outReq = outReq.WithContext(withDialFlow(outReq.Context(), f))

	// ：IP 目标的拨号 / 降级修正（同 h1，见 upstream_identity.go）。
	// ⚠ 用户显式配的地址映射优先（Gap 2）：命中时不让 ipDialTarget 覆盖它。
	if dial, userWins := chooseDialTarget(mapDialHit, ipDialTarget); dial != "" {
		outReq = outReq.WithContext(withMapTarget(outReq.Context(), dial))
	} else if userWins {
		diagLog("IP-IDENTITY", "mapLocal 优先，跳过 IP 自动拨号改写 host=%s mapDial=%s", f.Host, mapDialHit)
	}
	if ipInsecure {
		outReq = outReq.WithContext(withUpstreamInsecure(outReq.Context()))
	}

	var getRespOrder func() []string
	{
		var tracedCtx context.Context
		tracedCtx, getRespOrder = withRespOrderTrace(outReq.Context())
		outReq = outReq.WithContext(tracedCtx)
	}
	var resp *http.Response
	if scheme == "http" {
		resp, err = s.roundTripH2C(outReq, f)
	} else {
		resp, err = s.roundTrip(s.throttleTransportFor(s.transportFor(r.Proto), f, host), outReq, f)
		applyUpstreamTLSInfo(f, hostOnly)
	}
	if rb.cap != nil {
		rb.recordCaptured(f, r)
		rb.recordReqTrailers(f, r)
	}
	if err != nil {
		// 失败也要回填 trace 拿到的 IP（DNSDone 兜底），否则服务器列只剩 "-"
		ipt.apply(f)
		f.Error = err.Error()
		s.finish(f, w, 502, "Bad Gateway", nil, start)
		return
	}
	defer resp.Body.Close()

	// 规则/断点前先记录原始响应头顺序，供后续写回保留原序。
	if order := getRespOrder(); len(order) > 0 {
		f.RespHeaders = headersToSliceOrdered(resp.Header, order)
	}
	// h2 客户端腿拿不到 101（没有 Upgrade 机制）。真出现就明确报错，不要静默乱写 ——
	// Go 的 h2 ResponseWriter 也不允许写 101。
	if resp.StatusCode == http.StatusSwitchingProtocols {
		f.Error = "h2 客户端腿不支持 101 协议升级（RFC 8441 扩展 CONNECT 未实现）"
		s.finish(f, w, 502, "WebSocket Upgrade over h2 is not supported", nil, start)
		return
	}

	// 健壮性修复（与 h1 路径同款）：HTTP/1.0 响应带 chunked 属非法组合，
	// Go 的 Transport 不解帧，会在正文里留下 chunk 长度标记。
	if resp.ContentLength < 0 && len(resp.TransferEncoding) == 0 &&
		resp.ProtoMajor == 1 && resp.ProtoMinor == 0 {
		resp.Body = newDechunkReader(resp.Body)
	}

	respRules := s.rulesForFlow(f)
	// 真实解析到的 IP 优先（本机/回环地址不冒充「服务器IP」）
	ipt.apply(f)

	// 网关「屏蔽（入）/ 挂起（入）」。
	// h2 客户端腿没有 Hijack，用 panic(http.ErrAbortHandler) 让 net/http 发 RST_STREAM
	// —— 等价于「立即断开这条流」，而不是把整条复用连接拆掉。
	if act := s.gatewayResponseAction(f); act != gwRespNone {
		if act == gwRespSuspendIn {
			diagLog("GATEWAY-L7", "suspend-in host=%s entry=%q", f.Host, f.gwInRule)
			<-r.Context().Done()
		} else {
			diagLog("GATEWAY-L7", "block-in host=%s entry=%q", f.Host, f.gwInRule)
		}
		s.markGatewayInbound(f, resp, act)
		panic(http.ErrAbortHandler)
	}
	// B8：与 h1 各条路径同款 —— 「本应生效」与「能否整读」分开，前者成立而后者不成立时给出提示。
	// 脚本的响应阶段同样要整读正文 —— 它必须拿到完整响应体才谈得上改写。
	// 顺带修一处既有语义缺陷：响应阶段求值过滤表达式时 `f.StatusCode` 必须已经是真实状态码，
	// 否则 `~s 200` 这类响应条件在**门控**阶段永远不成立 —— 规则配了却不生效，
	// 与 A9 那批「条件永不生效」缺陷同族。（赋值只是把后面 finish 时的那次提前，无副作用。）
	f.StatusCode = resp.StatusCode
	respLimit := s.respCaptureLimit(f)
	wantRespBody := hasResponseBodyRule(respRules, f) || s.hasBreakpointRule(f, phaseResponse) || s.HasScriptRule(f, phaseResponse)
	// 门控从「长度必须已知」放宽为
	// 「长度已知 → 直接整读；长度未知（分块传输）→ 先缓冲后决定」。详见 respbuf.go。
	respCT := resp.Header.Get("Content-Type")
	isBinProto := isBinaryProtoContentType(respCT)
	unknownLen := wantRespBody && resp.ContentLength < 0 && respAllowsBody(resp) &&
		!isNoBufferRespContentType(respCT)
	needRespBody := wantRespBody &&
		resp.ContentLength >= 0 && resp.ContentLength <= respLimit
	if wantRespBody && !needRespBody && !unknownLen {
		f.noteRespBodyRulesSkipped(resp.ContentLength, respLimit)
	}

	// 放弃缓冲时「已收到的字节」与「剩余流」
	var respPre []byte
	var respRest io.ReadCloser
	// all 非 nil = 已拿到完整正文，进入改写分支（二进制 gRPC/Protobuf 保留原始字节，避免 escapeBinary 损坏帧）
	var all []byte
	var origRaw []byte

	if needRespBody {
		raw, trunc := readBodyCapped(resp.Body, respLimit)
		enc := contentEncodingOf(resp.Header)
		f.RespBody = decodeContent(raw, enc)
		f.captureImageBody(respCT, enc, raw)
		f.RespBodyKept = int64(len(raw))
		origRaw = raw
		if isBinProto {
			all = raw
		} else {
			all = []byte(f.RespBody)
		}
		f.RespTruncated = trunc || f.RespTruncated
	} else if unknownLen {
		rr := s.bufferUnknownRespBody(resp)
		if rr.Complete {
			enc := contentEncodingOf(resp.Header)
			f.RespBody = decodeContent(rr.Body, enc)
			f.captureImageBody(respCT, enc, rr.Body)
			origRaw = rr.Body
			if isBinProto {
				all = rr.Body
			} else {
				all = []byte(f.RespBody)
			}
		} else {
			respPre, respRest = rr.Pre, rr.Rest
			defer respRest.Close()
			if rr.Trunc {
				f.RespTruncated = true
			}
			f.noteRespBodyBuffered(rr.GaveUp)
		}
	}

	if all != nil {
		bodyBytes := all
		s.applyResponseRules(f, resp, &bodyBytes)
		// 返回 false = 用户选择「中止」⇒ 断开连接（h2 下只 reset 该 stream）。
		if !s.awaitResponseBreakpoint(f, resp, &bodyBytes) {
			s.publish(f)
			panic(http.ErrAbortHandler)
		}
		// 扩展拦截器：响应阶段脚本。
		// 放在断点**之后** —— 与重写/断点的既有顺序一致：
		// 用户（以及后续的镜像/脚本）看到的应当是前序处理过的最终内容。
		bodyBytes = s.ApplyScriptResponse(f, resp, bodyBytes)
		all = bodyBytes
		unchangedBin := isBinProto && bytes.Equal(all, origRaw)
		if !unchangedBin {
			resp.Header.Del("Content-Encoding")
		}
		resp.Header.Del("Transfer-Encoding")
		resp.Header.Del("Content-Length")
		s.stripAltSvcIfEnabled(resp.Header)
		hasTrailers := len(resp.Trailer) > 0 || resp.Header.Get("Trailer") != "" || IsGRPCContentType(respCT)
		if !hasTrailers {
			resp.Header.Set("Content-Length", strconv.Itoa(len(all)))
		}

		// 网速限制·响应延迟：必须在写状态行之前等待。
		s.throttleBeforeResponse(r.Context(), f, f.Host)
		// 「最小耗时」：从请求到达到写响应头至少 N 毫秒（不足才补）。
		s.throttleBeforeResponseDeadline(r.Context(), f, f.Host, start)

		for k, vs := range resp.Header {
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		f.RespStartMs = time.Now().UnixMilli()
		total := 0
		if len(all) > 0 {
			if n, werr := w.Write(all); werr != nil {
				f.Error = werr.Error()
			} else {
				total = n
			}
		}
		// A5：h2 的尾字段是独立的尾部 HEADERS 帧，body 写完才拿得到值
		writeTrailersToResponseWriter(w, resp.Trailer)
		if !f.RespTruncated {
			f.RespBodyKept = int64(total)
		}
		s.finishUpstream(f, resp, r, total, start)
		return
	}

	// 未整读响应体：只改状态码 / 响应头的规则仍要应用，且必须在写响应头之前
	if hasResponseRule(respRules, f) {
		s.applyResponseRules(f, resp, nil)
	}

	// 回给客户端前剥掉逐跳头（h2 不允许 Connection / Transfer-Encoding 等）
	stripResponseHopByHop(resp.Header)
	s.stripAltSvcIfEnabled(resp.Header)
	// 网速限制·响应延迟：流式分支同样在写状态行之前等待。
	s.throttleBeforeResponse(r.Context(), f, f.Host)
	// 「最小耗时」：同一个写回点，按总时长下限补齐。
	s.throttleBeforeResponseDeadline(r.Context(), f, f.Host, start)
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	f.RespStartMs = time.Now().UnixMilli()

	// 流式转发 + 分级 Flush（SSE/ndjson/gRPC 逐块即时 Flush；未知长度普通响应按时间/大块节流 Flush；
	// 已知长度大响应交由底层缓冲自然聚合，避免每块强制拆帧拖慢吞吐）
	flusher, _ := w.(http.Flusher)
	ct := resp.Header.Get("Content-Type")
	af := newAdaptiveFlusher(flusher, ct, resp.ContentLength)
	// body 来源可能是「放弃缓冲后的剩余流」，也可能是原始 body
	bodySrc := io.Reader(resp.Body)
	if respRest != nil {
		bodySrc = respRest
	}
	var total int64
	// 放弃缓冲时已收到的字节必须先原样吐出 —— 保证「零改动、零丢失」
	var preErr error
	if len(respPre) > 0 {
		if _, werr := w.Write(respPre); werr != nil {
			preErr = werr
			f.Error = werr.Error()
		} else {
			total += int64(len(respPre))
			if flusher != nil {
				flusher.Flush()
			}
		}
	}
	// 流式转发的统一循环：转发 / 内存捕获 / 完整落盘（同明文路径，见 bodyspool.go）
	capture, omitReason := shouldCaptureBodyReason(ct, resp.ContentLength)
	var captured []byte
	if capture {
		captured = append([]byte(nil), respPre...)
	}
	spool := s.newRespSpoolRun(f, ct, resp.ContentLength, func() []byte { return captured })
	if len(respPre) > 0 && !capture {
		spool.Write(respPre)
	}
	sseSess, sseLive := f.attachSSE(ct, contentEncodingOf(resp.Header), respPre)
	if sseSess != nil {
		f.StatusCode = resp.StatusCode
		s.publish(f)
	}
	seen := int64(len(respPre))
	var readErr error
	if preErr == nil {
		bufPtr := blindTunnelBufPool.Get().(*[]byte)
		buf := *bufPtr
		defer blindTunnelBufPool.Put(bufPtr)
		for {
			n, rerr := bodySrc.Read(buf)
			if n > 0 {
				seen += int64(n)
				if capture && int64(len(captured)) < s.maxBodyCapture {
					captured = append(captured, buf[:n]...)
				}
				if sseLive {
					sseSess.Feed(buf[:n])
				}
				spool.Write(buf[:n]) // 未启用 / 未达门槛时是空操作
				if _, werr := w.Write(buf[:n]); werr != nil {
					f.Error = werr.Error()
					break
				}
				total += int64(n)
				af.AfterWrite(n)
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
		// 判据同明文路径：读到的比留下的多才算截断（块对齐时旧判据会漏标）。
		if seen > int64(len(captured)) {
			f.RespTruncated = true
		}
	} else {
		f.RespBody = ""
		// 落盘失败时 spool.Close 已写过更具体的原因，别覆盖掉。
		if f.RespBodyOmitted == "" {
			f.RespBodyOmitted = omitReason
		}
	}
	f.finishSSE(sseSess, sseLive, f.RespBody)
	if readErr == nil {
		// A5：h2 的尾字段（gRPC 的 grpc-status / grpc-message 就在这里）——
		// 必须等 resp.Body 读到 EOF 才拿得到值，故放在转发之后。
		writeTrailersToResponseWriter(w, resp.Trailer)
	}
	s.finishUpstream(f, resp, r, int(total), start)
	if readErr != nil {
		// 上游中途断流时发 RST_STREAM 告知客户端响应不完整，避免静默 END_STREAM 伪装为完整响应。
		panic(http.ErrAbortHandler)
	}
}

// finishUpstream 收尾一条已成功转发到上游的 h2 流：补齐大小/耗时字段并上屏。
// 抽出来是为了让「整读改写」与「流式转发」两个分支的收尾逻辑保持一致，
// 不会因为改了一个分支而让另一个分支的统计字段漂移。
func (s *Server) finishUpstream(f *Flow, resp *http.Response, r *http.Request, total int, start time.Time) {
	f.RespSize = total
	f.RespBodySize = total
	// A5：尾字段（调用点都在 body 转发完之后，所以值已齐）
	f.RespTrailers = headersToSlice(realTrailers(resp.Trailer))
	f.RespContentType = resp.Header.Get("Content-Type")
	f.RespHeaders = headersToSliceOrdered(resp.Header, headerOrderFromSlice(f.RespHeaders))
	f.StatusCode = resp.StatusCode
	f.StatusText = cleanStatusText(resp.StatusCode, resp.Status)
	f.ReqHeadersSize = headersByteSize(f.ReqHeaders, r.Method+" "+r.URL.RequestURI()+" "+r.Proto)
	f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)
	f.ReqSize = f.ReqHeadersSize + f.ReqBodySize
	f.TotalSize = f.ReqHeadersSize + f.ReqBodySize + f.RespHeadersSize + f.RespBodySize
	f.RespEndMs = time.Now().UnixMilli()
	f.DurationMs = time.Since(start).Milliseconds()
	s.publish(f)
}

// protoLabel 把 Go 的 Proto 字符串规范成界面展示用的协议名。
func protoLabel(p string) string {
	if strings.HasPrefix(p, "HTTP/2") {
		return "HTTP/2"
	}
	return p
}
