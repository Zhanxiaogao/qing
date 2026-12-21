package proxy

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// handleConnect 接管 HTTPS 隧道并做 MITM 解密。
//
// 自动解密增强：
// - 用 ClientHello 中的 SNI 作为真实域名签发证书（CDN 多域名/泛解析场景更准确）。
// - 若与客户端握手失败（如证书固定 pinning、非常规 TLS 实现），
// 自动降级为「盲转发隧道」，保证不影响用户正常上网（抓不到但不断网）。
func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	// 手机端（CMFA）自报的应用包名。只在**最外层 CONNECT 头**里 —— 解密后的 TLS
	// 请求里没有这个头，所以只能在这里读。一条 CONNECT 隧道可能承载多条流
	// （keep-alive / 连接复用 / ws 升级），因此包名绑定到**连接**，
	// 由本函数一路传给隧道内的各条流（handlePlainTunnel / handleMITMRequest）。
	// 校验失败（空 / 超长 / 非法字符）得到空串，按「未知」处理，不影响转发。
	pkg := sanitizeAppPackage(r.Header.Get(appPackageHeader))
	hij, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "不支持 Hijack", http.StatusInternalServerError)
		return
	}
	clientConn, brw, err := hij.Hijack()
	if err != nil {
		return
	}
	defer clientConn.Close()
	tunnelConn := net.Conn(clientConn)
	// 客户端可能把 CONNECT 与后续 TLS/协议首包一次发出；http.Server 已把这些字节
	// 预读进 brw.Reader。直接丢掉会得到「抓到了但握手失败」。
	if brw != nil && brw.Reader != nil && brw.Reader.Buffered() > 0 {
		tunnelConn = &bufferedConn{Conn: clientConn, r: brw.Reader}
	}

	// 诊断（问题⑤）：CONNECT 入口。一行都没有 = 请求根本没进 qing。
	clientAddr := ""
	if ra := tunnelConn.RemoteAddr(); ra != nil {
		clientAddr = ra.String()
	}
	diagLog("CONNECT", "host=%s client=%s pkg=%q autoDecrypt=%v",
		host, clientAddr, pkg, s.autoDecrypt.Load())

	// A13 拦截名单 / 网关 L4：必须在 200 之前判定（原因见 TunnelPreflight 注释）。
	dec := s.TunnelPreflight(host, clientAddr, pkg, "http")
	if dec.Block {
		extra := "X-Qing-Blocked: " + dec.Reason + "\r\n"
		if dec.Gateway {
			extra = "X-Qing-Gateway: block\r\n" + extra
		}
		clientConn.Write([]byte("HTTP/1.1 403 Forbidden\r\n" +
			"Content-Length: 0\r\n" + extra + "Connection: close\r\n\r\n"))
		return
	}

	// 告诉客户端隧道已建立
	tunnelConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))

	// 隧道内默认端口按 CONNECT 目标取（非 443 的 HTTPS / 明文端口都靠它）。
	port := 443
	if _, p, err := net.SplitHostPort(host); err == nil {
		if v, cerr := strconv.Atoi(p); cerr == nil && v > 0 {
			port = v
		}
	}
	s.serveTunnelWithLocalApp(tunnelConn, host, port, pkg, "http", dec.Bypass, dec.LocalApp)
}

// handleMITMRequest 处理一条解密后的 HTTPS 请求。
// pkg 来自外层 CONNECT 的 X-Qing-App-Package 头，绑定整条隧道（连接复用时会传给该隧道内每条流）。
func (s *Server) handleMITMRequest(conn net.Conn, req *http.Request, host string, br *bufio.Reader, pkg string, opts ...tunnelOpt) {
	start := time.Now()
	opt := tunnelOpt{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	hostOnly := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		hostOnly = h
	}
	// 客户端地址：从解密连接取得实际对端（谁在连本代理）
	clientAddr := ""
	if ra := conn.RemoteAddr(); ra != nil {
		clientAddr = ra.String()
	}
	f := &Flow{
		Method:      req.Method,
		Scheme:      "https",
		Host:        hostOnly,
		Path:        req.URL.Path,
		URL:         "https://" + hostForURL(host) + req.URL.RequestURI(),
		ReqHeaders:  headersToSliceOrdered(req.Header, reqHeaderOrderFrom(req.Context())),
		ClientModel: clientModelFromUA(req.Header.Get("User-Agent")),
		Time:        start,
		Protocol:    protoLabel(req.Proto),
		// 官方列语义补充
		ProxyProto: opt.proto("https"),
		Source:     "qing",
	}
	f.setClientWithLocalApp(clientAddr, pkg, opt.localApp)
	f.ConnID = s.connIDFor(clientAddr)
	f.StreamID = s.nextStreamID(clientAddr, req.Proto)
	// 填充会话的 TLS 与证书元数据，供详情面板展示。
	// 优先用上游（真实站点证书）；上游缓存未命中时回退到客户端腿
	// （至少拿到版本/套件/ALPN/mTLS 客户端证书）。
	if s.clientTLS != nil {
		if ti := s.clientTLS.take(clientAddr); ti != nil {
			f.TLS = ti
		}
	}
	// 服务器地址：目标 host:port（HTTPS 默认 443）。只记 IP 字面量，域名留空（见 setServerAddr）
	setServerAddr(f, host, opt.portOr(443))
	f.ReqStartMs = start.UnixMilli()
	// 在 setClient 之后、gatewayL7Gate/publishStarted 之前分配 ID，避免占号后阻塞导致跳号晚到。
	f.ID = s.nextID()

	// 网关 L7：在 publishStarted 之前判，见 handlePlainHTTP 的说明。
	// 裸连接路径的「挂起」靠 Peek 等客户端断开。
	switch s.gatewayL7Gate(f, req, func() { waitClientGone(br) }) {
	case gwGateBlocked:
		s.writeError(conn, http.StatusForbidden, "blocked by qing: gateway")
		return
	case gwGateSuspended:
		return
	}

	// （用户需求）：**请求一开始就上屏**一条「进行中」，完成时由各路径的
	// publish(f) 原地更新成最终状态；finishPending 兜住任何漏 publish 的 return 分支。
	s.publishStarted(f)
	defer s.finishPending(f)

	// T4：先把 100 Continue 回了，再读体（否则客户端与代理互等，上传卡死）
	answerExpectContinue(conn, req)

	// 完整性修复 #2：请求体一律「边转发边捕获」，绝不按截断结果转发
	rb, _, rberr := s.prepareReqBody(f, req, s.reqCaptureLimit(f))
	if rberr != nil {
		// 修：这条分支原先只回 502 就 return，**漏了 s.publish** ——
		// 会话从列表里静默消失，用户只能看到「没抓到」。同函数的网关拦截分支会正常上屏。
		f.Error = "读取请求体失败：" + rberr.Error()
		// 读体失败时 body 可能只被读走一部分（io.ReadAll 中途返回），同样要排空，
		// 否则残余字节会污染隧道读循环里的下一条请求。此处 rb 为 nil，直接关原始 body。
		if req.Body != nil {
			_ = req.Body.Close()
		}
		s.writeError(conn, 502, "Bad Request")
		s.publish(f)
		return
	}
	reqBody := rb.full
	var ruleBody *[]byte
	if rb.cap == nil {
		rb.recordFull(f, req)
		// A5：请求尾字段（整读分支下值已齐）
		rb.recordReqTrailers(f, req)
		ruleBody = &reqBody
	} else if hasRequestBodyRule(s.rulesForFlow(f), f) {
		// B8：正文长度未知或超过记录上限时走「边转发边捕获」，规则引擎拿不到完整正文，
		// 请求体重写会静默失效 —— 明确提示，而不是让用户以为规则已生效。
		f.noteReqBodyRulesSkipped(req.ContentLength, s.maxBodyCapture)
	}
	// 网关 L7 每次都要判（跟正文无关），所以放在上面那个分支之外。
	if s.applyRequestRules(f, req, ruleBody) {
		s.writeError(conn, http.StatusForbidden, "blocked by qing: gateway")
		return
	}
	f.ReqEndMs = time.Now().UnixMilli()

	// 请求断点：命中则挂起等用户查看/修改/放行（同 handlePlainHTTP）
	// 中止 = **断开连接**（模拟网络中断）。MITM 这条链自己拿着 conn，直接 Close。
	if !s.awaitRequestBreakpoint(f, req, &reqBody, rb.cap == nil) {
		// 修：这条分支原先漏了 s.publish —— 用户在断点里点「中止」后，
		// 会话只会从列表里静默消失（看起来像「没抓到」）。
		f.Error = "断点中止"
		s.publish(f)
		// （复核 GAP-3）：**先关连接，再收尾**。
		// 旧顺序是 drain → Close，而 drain 内部会 io.Copy 到 EOF 排空请求体 ——
		// 大 body 下要等客户端发完或读超时，与「立即断开」的语义相悖。
		// 关掉连接后底层读立刻失败，drain 只剩 spool 收尾（幂等、不阻塞），
		// 既拿到了「立即断连」，又不会留下半截 spool 文件。
		_ = conn.Close()
		rb.drain()
		return
	}
	// 扩展拦截器：先跑请求阶段脚本（可能改 method / URL / 头 / 正文），
	// 再把**最终即将发出的那一份**请求复制给镜像。
	// 顺序不能反 —— 镜像的语义是「真的发出去的那一份的副本」。
	// bodyComplete=false 表示正文走了流式（长度未知或超捕获上限）：
	// 此时脚本仍可改头/改 URL，但对正文的修改无法生效，ApplyScriptRequest 会给出提示。
	reqBody = s.ApplyScriptRequest(f, req, reqBody, rb.cap == nil)
	// 镜像：改向。命中会改写 f.URL，下面的 http.NewRequest 自然接住。
	mirrorT := s.ApplyMirror(f, reqBody)
	// ：CONNECT 目标是 IP 时修正「上游身份」（见 upstream_identity.go）。
	// 有 SNI 就把 URL 的 authority 换成真域名（拨号仍回原 IP），
	// 没 SNI 就让这条请求降级校验；域名目标原样返回、零改动。
	// 传 hostForURL(host) 作「原始 authority」：函数内部据此判断有没有被镜像/脚本改向过。
	ipDialTarget, ipInsecure := applyUpstreamIdentity(f, host, opt.sni, hostForURL(host))

	outReq, err := http.NewRequest(req.Method, f.URL, rb.forwardReader(reqBody))
	if err != nil {
		// 修：这条分支原先只回 502 就 return，**漏了 s.publish**（同 handlePlainTunnelRequest
		// proxy.go:2608-2614 的写法）。构造出站请求失败多见于断点改出了非法 URL，
		// 不 publish 的话用户改错了也看不到任何反馈。
		f.Error = "构造出站请求失败：" + err.Error()
		// P2-g：同断点中止分支 —— 流式请求体还没读走，转发前就返回了，必须先排空。
		rb.drain()
		s.writeError(conn, 502, "Bad Request")
		s.publish(f)
		return
	}
	outReq.Header = cloneHeader(req.Header)
	hostHeader := resolveOutboundHost(f, outReq, req.Host, hostForURL(host))
	outReq.Host = hostHeader
	// 镜像：Host 头策略 + SNI（必须在 outReq.Host 定稿之后）
	mirrorT.applyTo(outReq)

	// A13：按解密后看到的 Host 再判一次拦截（理由同 handlePlainTunnelRequest：
	// CONNECT 目标常常是 IP，真正的域名只有到这里才知道）。
	if blocked, why := s.ShouldBlockHostForClient(hostHeader, f.AppName, f.AppPackage); blocked {
		diagLog("GATE-BLOCK", "mitm host=%s reason=%s", hostHeader, why)
		f.StatusCode = http.StatusForbidden
		f.Error = "被拦截：" + why
		f.markInterceptor("gate", "", "", HitDirRequest) // 标记「网关」，让「拦截器 = 网关」这条搜索条件能命中
		s.writeError(conn, 403, "Blocked by qing: "+why)
		s.publish(f)
		return
	}

	// A10：本地映射（文件映射直接回；地址映射只改拨号目标）
	// mapDialHit 记录「用户显式配置的地址映射是否已改写过拨号目标」——
	// ：用户显式规则优先于 IP 目标的自动修正，
	// 两者都写 mapTargetCtxKey（后写覆盖先写），所以这里必须留痕、后面让路。
	mapDialHit := ""
	if rule, ok := s.MapTargetFor(f.Host, f.Path); ok {
		if rule.IsFile {
			diagLog("MAP-LOCAL", "file->%s host=%s path=%s", rule.Target, f.Host, f.Path)
			s.respondMapLocalConn(f, conn, rule, req.Method, start)
			return
		}
		if dial := mapDialTarget(rule, f.Scheme); dial != "" {
			diagLog("MAP-LOCAL", "dial->%s host=%s path=%s", dial, f.Host, f.Path)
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
	// T8：剥离逐跳头（ws 升级请求保留 Connection/Upgrade）
	sanitizeRequestHeaders(outReq.Header, isWebSocketRequest(req.Header.Get))
	// A11：anticache / anticomp
	s.sanitizeAntiHeaders(outReq.Header)
	// A12：会话粘性 —— 补齐 Cookie / Authorization（默认关，关闭时只有一次原子读）
	s.stickyApplyToRequest(outReq)
	// A5：命中请求尾字段 → 改成 chunked 带出去；
	// 完整性修复 #2：旁听分支需补回原始 Content-Length（两者互斥）。
	if !forwardReqTrailers(outReq, req.Trailer) {
		if rb.cap == nil {
			// 同 handlePlainHTTP：整读分支显式给长度，否则会退化成 chunked。
			outReq.ContentLength = int64(len(reqBody))
		} else if req.ContentLength >= 0 {
			outReq.ContentLength = req.ContentLength
		}
	}

	// 网速限制·请求级：丢包掷骰 +「延迟放行」的请求前等待。
	// 放在本地映射之后：Map Local 直接回文件、不去上游，不该被丢包打断。
	// 定板：「离线（无响应）」挂住、其余丢包断开连接，都不再回 502。
	switch s.throttleBeforeRequest(req.Context(), f, hostOnly) {
	case throttleHang:
		// 挂住：不读 body、不写响应，等客户端自己放弃（与网关「挂起」同款）。
		waitClientGone(br)
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	case throttleDrop:
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		// 与相邻的「断点中止」分支同理：先关连接让底层读立刻
		// 失败，再收尾 spool —— 旧顺序 drain 会等客户端把 body 发完，与「立即断开」相悖。
		_ = conn.Close()
		rb.drain()
		return
	case throttleAbort:
		return
	}

	// 用 httptrace 捕获真实的服务器端 IP（DNS 解析后的地址）
	ipt := &fetchTrace{}
	outReq = outReq.WithContext(ipt.withTrace(outReq.Context()))

	outReq = outReq.WithContext(withDialFlow(outReq.Context(), f))

	// ：IP 目标的两项修正（见 upstream_identity.go）。
	// · dialTarget 非空 ⇒ 拨号仍回原 IP（URL 已换成真域名，只改「连到哪」）；
	// · ipInsecure ⇒ 该请求降级为「跳过域名校验，仍校验证书链」。
	//
	// ⚠ 复核Gap 2：用户显式配的地址映射（mapDialHit）优先。
	// 两者写的是同一个 mapTargetCtxKey，后写会覆盖先写 ⇒ 命中映射时让路。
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
	// 「指定设备」限速必须绕开共享连接池：否则 A 设备被限速的连接会被 B 设备复用（反之亦然）。
	resp, err := s.roundTrip(s.throttleTransportFor(s.transport, f, hostOnly), outReq, f) // 复用连接池 + 二级代理不可达自动回退直连
	// ：上游 TLS 采集的**唯一正确时机**就在 RoundTrip 之后。
	//
	// 为什么不能在建 Flow 时取（那是一开始的写法，端到端实测 serverCert 恒为空）：
	// VerifyConnection 是 Transport 内部建连/握手时才触发的，
	// 而 Flow 在请求发出**之前**就已构造 ⇒ 那一刻缓存必然为空。
	// 只有「同 host 的第二个请求」才可能命中 —— 这是时序 bug，不是键不匹配。
	// ⇒ 等 RoundTrip 返回（握手已完成、回调已写进缓存）再回填。
	applyUpstreamTLSInfo(f, hostOnly)
	if rb.cap != nil {
		rb.recordCaptured(f, req)
		rb.recordReqTrailers(f, req)
	}
	if err != nil {
		// 失败也要回填 trace 拿到的 IP（DNSDone 兜底），否则服务器列只剩 "-"
		ipt.apply(f)
		f.Error = err.Error()
		s.writeError(conn, 502, "Bad Gateway")
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	}

	// WebSocket 升级：
	// 客户端连接（MITM 解密后的 conn）已在手，服务器侧用 Go Transport 对
	// 101 提供的双向通道。**客户端读端必须传 br**（bufio.Reader）——
	// handleConnect 的循环用 bufio 读请求，升级后的 ws 帧很可能已被预读进
	// 缓冲区，直接读底层 conn 会把这些字节丢掉。
	if resp.StatusCode == http.StatusSwitchingProtocols && isWebSocketRequest(req.Header.Get) {
		ipt.apply(f)
		f.RespStartMs = time.Now().UnixMilli()
		if order := getRespOrder(); len(order) > 0 {
			f.RespHeaders = headersToSliceOrdered(resp.Header, order)
		} else {
			f.RespHeaders = headersToSlice(resp.Header)
		}
		f.ReqHeadersSize = headersByteSize(f.ReqHeaders, req.Method+" "+req.URL.RequestURI()+" "+req.Proto)
		f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)
		if serverRW, ok := resp.Body.(io.ReadWriter); ok {
			f.WS = s.newWSSessionFor(f.ID)
			accept := resp.Header.Get("Sec-WebSocket-Accept")
			if accept == "" {
				accept = wsAcceptKey(req.Header.Get("Sec-WebSocket-Key"))
			}
			s.relayWS(conn, br, serverRW, f, f.WS, start,
				strings.TrimPrefix(resp.Status, "101 "), accept, resp.Header)
			return
		}
		_ = resp.Body.Close()
		f.Error = "101 响应不提供双向通道（Transport 层）"
		s.writeError(conn, 502, "WebSocket Upgrade Failed")
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	}
	// 真实解析到的 IP 优先（本机/回环地址不冒充「服务器IP」，见 isSelfServerIP）
	ipt.apply(f)
	f.RespStartMs = time.Now().UnixMilli()
	defer resp.Body.Close()

	// 网关「屏蔽（入）/ 挂起（入）」：见 gatewayInboundOnConn。
	if s.gatewayInboundOnConn(f, resp, conn, br) {
		return
	}

	// 健壮性修复：少数服务器在 HTTP/1.0 响应里带 Transfer-Encoding: chunked。
	// 这种组合是非法的（HTTP/1.0 无 chunked 概念），Go 的 Transport 不会解帧，
	// 会把 "4\r\naaaa\r\n…0\r\n\r\n" 原样当作 body 交给我们（ContentLength = -1）。
	// 若不处理，用户会在正文里看到一堆 chunk 长度标记。此处主动解帧。
	if resp.ContentLength < 0 && len(resp.TransferEncoding) == 0 && resp.ProtoMajor == 1 && resp.ProtoMinor == 0 {
		resp.Body = newDechunkReader(resp.Body)
	}

	ct := resp.Header.Get("Content-Type")
	f.RespContentType = ct
	if order := getRespOrder(); len(order) > 0 {
		f.RespHeaders = headersToSliceOrdered(resp.Header, order)
	} else {
		f.RespHeaders = headersToSlice(resp.Header)
	}
	f.StatusCode = resp.StatusCode
	f.StatusText = cleanStatusText(resp.StatusCode, resp.Status)
	capture, omitReason := shouldCaptureBodyReason(ct, resp.ContentLength)

	// 响应重写规则（BUG-5）：需要拿到完整 body 才能改，因此先整读再决定发送方式。
	// 未命中 body 规则时保持原「流式转发」路径，不牺牲大文件性能。
	respRules := s.rulesForFlow(f)
	// 响应断点命中时也必须整读：否则执行器里根本没有响应体可编辑。
	// 完整性修复 #3：再加「长度已知且不超上限」门控，否则超限响应会被整读成
	// 截断内容却按完整响应回写，客户端拿到的大文件就被截断了。
	// 代价：body 规则与响应断点对超限大响应不生效 —— 宁可少改，不可改坏。
	// B8：把门控拆成两步 —— 「本应生效」与「能否整读」分开，前者成立而后者不成立时给出提示，
	// 否则用户配好的响应改写规则会**静默失效**（配了没反应，只会怀疑工具坏了）。
	// 脚本的响应阶段同样要整读正文 —— 它必须拿到完整响应体才谈得上改写。
	// 顺带修一处既有语义缺陷：响应阶段求值过滤表达式时 `f.StatusCode` 必须已经是真实状态码，
	// 否则 `~s 200` 这类响应条件在**门控**阶段永远不成立 —— 规则配了却不生效，
	// 与 A9 那批「条件永不生效」缺陷同族。（赋值只是把后面 finish 时的那次提前，无副作用。）
	f.StatusCode = resp.StatusCode
	respLimit := s.respCaptureLimit(f)
	wantRespBody := hasResponseBodyRule(respRules, f) || s.hasBreakpointRule(f, phaseResponse) || s.HasScriptRule(f, phaseResponse)
	// 门控从「长度必须已知」放宽为
	// 「长度已知 → 直接整读；长度未知（分块传输）→ 先缓冲后决定」。
	// 此前长度未知被直接判死，分块响应的改写/断点/脚本静默失效 ——
	// 而现代动态接口大量是分块，用户反馈「部分重写不生效」。详见 respbuf.go。
	respCT := resp.Header.Get("Content-Type")
	isBinProto := isBinaryProtoContentType(respCT)
	unknownLen := wantRespBody && resp.ContentLength < 0 && respAllowsBody(resp) &&
		!isNoBufferRespContentType(respCT)
	needRespBody := wantRespBody &&
		resp.ContentLength >= 0 && resp.ContentLength <= respLimit
	if wantRespBody && !needRespBody && !unknownLen {
		f.noteRespBodyRulesSkipped(resp.ContentLength, respLimit)
	}
	// 请求重写可能已把请求体解码/修改，转发时长度以实际字节为准。
	// 旁听分支（rb.cap != nil）没有参与规则/断点改写，body 一定未被改动。
	reqChanged := rb.cap == nil && requestBodyChanged(f, reqBody)

	var respHead []byte
	var respBodyBytes []byte
	var respTrunc bool
	// 放弃缓冲时「已收到的字节」与「剩余流」：必须先原样写出前者，再从后者续读
	var respPre []byte
	var respRest io.ReadCloser

	// full 非 nil = 已拿到完整正文，进入改写分支（二进制 gRPC/Protobuf 保留原始字节，避免 escapeBinary 损坏帧）
	var full []byte
	var origRaw []byte

	if needRespBody {
		// 整读响应体（受 maxBodyCapture 限制，超出部分丢弃并标记截断）
		all, trunc := readBodyCapped(resp.Body, respLimit)
		respTrunc = trunc
		// 解码为明文后交给规则引擎（规则在可读文本上匹配替换）
		enc := contentEncodingOf(resp.Header)
		f.RespBody = decodeContent(all, enc)
		f.captureImageBody(respCT, enc, all)
		f.RespBodyKept = int64(len(all))
		origRaw = all
		if isBinProto {
			full = all
		} else {
			full = []byte(f.RespBody)
		}
		f.RespTruncated = respTrunc || f.RespTruncated
	} else if unknownLen {
		// 先缓冲后决定：读得完就照常改写，读不完则退回流式（字节零改动）
		r := s.bufferUnknownRespBody(resp)
		if r.Complete {
			enc := contentEncodingOf(resp.Header)
			f.RespBody = decodeContent(r.Body, enc)
			f.captureImageBody(respCT, enc, r.Body)
			origRaw = r.Body
			if isBinProto {
				full = r.Body
			} else {
				full = []byte(f.RespBody)
			}
		} else {
			respPre, respRest = r.Pre, r.Rest
			defer respRest.Close()
			if r.Trunc {
				f.RespTruncated = true
			}
			f.noteRespBodyBuffered(r.GaveUp)
		}
	}

	if full != nil {
		respBodyBytes = full
		// 应用响应规则（header / body / status）
		s.applyResponseRules(f, resp, &respBodyBytes)
		// 响应断点：命中则在响应写出前挂起，等用户查看/修改/放行。
		// 放在规则之后，用户看到/编辑的就是最终内容（同明文路径的理由）。
		// 返回 false = 用户选择「中止」⇒ **断开连接**（模拟网络中断）。
		if !s.awaitResponseBreakpoint(f, resp, &respBodyBytes) {
			s.publish(f)
			_ = conn.Close()
			return
		}
		// 扩展拦截器：响应阶段脚本。
		// 放在断点**之后** —— 与重写/断点的既有顺序一致：
		// 用户（以及后续的镜像/脚本）看到的应当是前序处理过的最终内容。
		respBodyBytes = s.ApplyScriptResponse(f, resp, respBodyBytes)
		// 经规则/断点修改后 body 已与原始编码不符：去掉编码头与长度头，按实际长度发送
		stripResponseHopByHop(resp.Header)
		s.stripAltSvcIfEnabled(resp.Header)
		unchangedBin := isBinProto && bytes.Equal(respBodyBytes, origRaw)
		if !unchangedBin {
			resp.Header.Del("Content-Encoding")
		}
		resp.Header.Del("Content-Length")
		// A5：有尾字段时不写 Content-Length，改用 chunked（h1 只有 chunked 装得下尾字段）
		if len(trailerNames(resp.Trailer)) > 0 {
			resp.Header.Set("Transfer-Encoding", "chunked")
		} else {
			resp.Header.Set("Content-Length", strconv.Itoa(len(respBodyBytes)))
			resp.ContentLength = int64(len(respBodyBytes))
		}
		needRespBody = true
	} else if hasResponseRule(respRules, f) {
		// 未整读 body（流式转发）——但「只改状态码 / 响应头」的规则仍需在此应用，
		// 且必须赶在下面拼响应头之前。body 传 nil：该分支本就不处理响应体。
		s.applyResponseRules(f, resp, nil)
	}

	// 网速限制·响应延迟：拿到上游响应、跑完规则/断点/脚本之后再等，
	// 保证等待发生在「最终内容」确定之后；WS 升级（101）已在上面 return，不会走到这里。
	s.throttleBeforeResponse(req.Context(), f, hostOnly)
	// 「最小耗时」：同一写回点补齐总时长下限（上游慢于下限时不再额外等）。
	s.throttleBeforeResponseDeadline(req.Context(), f, hostOnly, start)

	// 状态行 + 响应头
	var headBuf bytes.Buffer
	fmt.Fprintf(&headBuf, "HTTP/1.1 %d %s\r\n", resp.StatusCode, http.StatusText(resp.StatusCode))

	if !needRespBody {
		// 未改 body：保持服务端原始长度语义。
		// 原实现无条件改成 chunked（BUG-2），会导致：
		// 1) HEAD/204/304 等不允许有 body 的响应仍带 chunked，违反 RFC；
		// 2) 本可 Content-Length 精确传输的响应变成流式，客户端进度条失效。
		//
		// 注意：http.Transport 在读响应时已剥离 Transfer-Encoding 并还原为
		// resp.ContentLength，因此我们这里统一以 Content-Length 回复即可；
		// 但原上游是 chunked（长度未知）时不能凭空造长度，那种情况回退到 chunked。
		// T8：剥掉逐跳头；Transfer-Encoding / Content-Length 由下面的分支重新决定
		stripResponseHopByHop(resp.Header)
		s.stripAltSvcIfEnabled(resp.Header)
		// A5：上游声明了尾字段 → 必须 chunked（长度已知也装不下尾字段，RFC 9112 §7.1）
		respTrailerKeys := trailerNames(resp.Trailer)
		switch {
		case resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotModified ||
			(resp.StatusCode >= 100 && resp.StatusCode < 200):
			// T2 配套：1xx/204/304 **不能**带 Content-Length 或 chunked，
			// 否则客户端会去读一个并不存在的正文，或把下一条响应读串。
		case resp.ContentLength >= 0 && len(respTrailerKeys) == 0:
			// 已知长度（含上游本为 chunked 但 Go 已聚合出长度）
			resp.Header.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
		case reqChanged:
			// 请求被改过、上游长度未知：必须用 chunked 才能正确界定边界
			resp.Header.Set("Transfer-Encoding", "chunked")
		default:
			// 长度未知且未改包：保持 chunked
			resp.Header.Set("Transfer-Encoding", "chunked")
		}
		if resp.Header.Get("Transfer-Encoding") == "chunked" && len(respTrailerKeys) > 0 {
			resp.Header.Set("Trailer", strings.Join(respTrailerKeys, ", "))
		}
		if resp.Close {
			// 上游要求关连接：如实转达，让客户端也别复用这条连接
			resp.Header.Set("Connection", "close")
		}
	}
	for k, vs := range resp.Header {
		for _, v := range vs {
			fmt.Fprintf(&headBuf, "%s: %s\r\n", k, v)
		}
	}
	headBuf.WriteString("\r\n")
	if _, err := conn.Write(headBuf.Bytes()); err != nil {
		s.publish(f)
		return
	}

	if needRespBody {
		// 规则改过 body：按 Content-Length 精确写出（可能为空，如 204）；
		// A5：若上游还有尾字段，则改走 chunked，在终止块之后补尾字段。
		var total int64
		var copyErr error
		if len(trailerNames(resp.Trailer)) > 0 {
			cw := newChunkedWriter(conn)
			if len(respBodyBytes) > 0 {
				if n, werr := cw.Write(respBodyBytes); werr != nil {
					copyErr = werr
				} else {
					total = int64(n)
				}
			}
			if cerr := cw.CloseWithTrailers(resp.Trailer); cerr != nil && copyErr == nil {
				copyErr = cerr
			}
		} else if len(respBodyBytes) > 0 {
			if n, werr := conn.Write(respBodyBytes); werr != nil {
				copyErr = werr
			} else {
				total = int64(n)
			}
		}
		if copyErr != nil {
			f.Error = copyErr.Error()
		}
		f.RespTrailers = headersToSlice(realTrailers(resp.Trailer))
		// 没声明键名却拿到了值 → 只可能是 h2 上游，而这里走的是 Content-Length 分帧
		noteDroppedRespTrailers("mitm-rewritten", len(trailerNames(resp.Trailer)) == 0, resp)
		f.RespSize = int(total)
		f.RespBodySize = int(total)
		if !f.RespTruncated {
			f.RespBodyKept = total
		}
		f.ReqHeadersSize = headersByteSize(f.ReqHeaders, req.Method+" "+req.URL.RequestURI()+" "+req.Proto)
		f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)
		f.ReqSize = f.ReqHeadersSize + f.ReqBodySize
		f.TotalSize = f.ReqHeadersSize + f.ReqBodySize + f.RespHeadersSize + f.RespBodySize
		f.RespEndMs = time.Now().UnixMilli()
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	}
	respHead = headBuf.Bytes()
	_ = respHead

	// 流式转发 body：边读边写，用限制器捕获前 N 字节
	bodyWriter := io.Writer(conn)
	if resp.Header.Get("Transfer-Encoding") == "chunked" {
		bodyWriter = newChunkedWriter(conn)
	}
	// body 来源可能是「放弃缓冲后的剩余流」（respRest），也可能是原始 body
	bodySrc := io.Reader(resp.Body)
	if respRest != nil {
		bodySrc = respRest
	}
	var captured []byte
	var copyErr error
	var readErr error
	var total int64
	if capture {
		captured = append([]byte(nil), respPre...)
	}
	// 落盘（A+C）：完整原始字节旁路写盘，内存副本仍只留前 maxBodyCapture。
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
	// 放弃缓冲时已收到的字节必须先原样写出 —— 保证「零改动、零丢失」
	if len(respPre) > 0 {
		if _, werr := bodyWriter.Write(respPre); werr != nil {
			copyErr = werr
		} else {
			total += int64(len(respPre))
		}
	}
	if copyErr == nil {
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
				if _, werr := bodyWriter.Write(buf[:n]); werr != nil {
					copyErr = werr
					break
				}
				total += int64(n)
			}
			if rerr != nil {
				if !errors.Is(rerr, io.EOF) {
					readErr = rerr
				}
				break
			}
		}
	}
	spool.Close()
	// 仅在读写均完整结束时才写 chunked 终止块；上游中途断流绝不伪造 0\r\n\r\n 欺骗客户端。
	if copyErr == nil && readErr == nil {
		if cw, ok := bodyWriter.(*chunkedWriter); ok {
			// A5：终止块之后补尾字段（body 读完，值此刻才齐）
			if cerr := cw.CloseWithTrailers(resp.Trailer); cerr != nil {
				copyErr = cerr
			}
		}
	}
	if copyErr != nil {
		f.Error = copyErr.Error()
	} else if readErr != nil {
		f.Error = readErr.Error()
	}
	f.RespTrailers = headersToSlice(realTrailers(resp.Trailer))
	noteDroppedRespTrailers("mitm", resp.Header.Get("Transfer-Encoding") != "chunked", resp)
	if capture {
		if int64(len(captured)) > s.maxBodyCapture {
			captured = captured[:s.maxBodyCapture]
		}
		enc := contentEncodingOf(resp.Header)
		f.RespBody = decodeContent(captured, enc)
		f.captureImageBody(resp.Header.Get("Content-Type"), enc, captured)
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
	f.RespSize = int(total)
	f.RespBodySize = int(total)
	f.ReqHeadersSize = headersByteSize(f.ReqHeaders, req.Method+" "+req.URL.RequestURI()+" "+req.Proto)
	f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)
	f.ReqSize = f.ReqHeadersSize + f.ReqBodySize
	f.TotalSize = f.ReqHeadersSize + f.ReqBodySize + f.RespHeadersSize + f.RespBodySize
	f.RespEndMs = time.Now().UnixMilli()
	f.DurationMs = time.Since(start).Milliseconds()
	s.publish(f)
	// 上游响应体读错或下游写错时主动断开连接，避免残缺响应或帧错位污染后续 keep-alive 请求。
	if readErr != nil || copyErr != nil {
		_ = conn.Close()
	}
}
