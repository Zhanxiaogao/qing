package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SetDirectHandler 注入「直连代理自身」时的处理器（证书安装页）。
func (s *Server) SetDirectHandler(h http.Handler) {
	if h != nil {
		s.directHandler.Store(h)
	}
}

// handlePlainHTTP 处理明文 HTTP / h2c / HTTPS 正向代理的非 CONNECT 请求。
func (s *Server) handlePlainHTTP(w http.ResponseWriter, r *http.Request) {
	scheme := "http"
	defaultPort := 80
	if strings.EqualFold(r.URL.Scheme, "https") {
		scheme = "https"
		defaultPort = 443
	}
	proxyProto := "http"
	switch {
	case r.TLS != nil && r.ProtoMajor == 2:
		proxyProto = "https-h2"
	case r.TLS != nil:
		proxyProto = "https"
	case r.ProtoMajor == 2:
		proxyProto = "h2c"
	}
	// 自身端口（或开启跳过本机回环时）直连透传，不记录（避免界面自身 API 污染与自环）
	if s.shouldBypassLocal(r.Host, defaultPort) {
		NoteUncaptured("BRANCH-5", "local-host->passthroughHTTP host=%s client=%s（本机透传不进列表）", r.Host, r.RemoteAddr)
		s.passthroughHTTP(w, r)
		return
	}
	// 明文 HTTP 代理路径（absolute-form，没有 CONNECT）：提前识别包名与本机进程名，
	// 使 L4 网关的按应用绕行/屏蔽规则在建流与抓包前即时生效。
	pkg := sanitizeAppPackage(r.Header.Get(appPackageHeader))
	clientAddr := r.RemoteAddr
	localApp := ""
	if pkg == "" {
		localApp = resolveLocalApp(clientAddr)
	}
	// A13：拦截名单（明文 HTTP 路径）。
	//
	// 「拦截器 = 网关」这条搜索条件也才有数据可匹配 —— 所以先记一条最小会话再回 403。
	if blocked, why := s.ShouldBlockHostForClient(r.Host, localApp, pkg); blocked {
		diagLog("GATE-BLOCK", "http host=%s reason=%s", r.Host, why)
		s.publishGateBlock(gateBlock{
			Method:     r.Method,
			Scheme:     scheme,
			Host:       r.Host,
			Path:       r.URL.Path,
			URL:        scheme + "://" + r.Host + r.URL.RequestURI(),
			ClientAddr: clientAddr,
			Package:    pkg,
			LocalApp:   localApp,
			Protocol:   protoLabel(r.Proto),
			ProxyProto: proxyProto,
			Reason:     why,
		})
		w.Header().Set("X-Qing-Blocked", why)
		http.Error(w, "blocked by qing: "+why, http.StatusForbidden)
		return
	}
	if gwL4 := s.GatewayL4DecisionForClient(r.Host, localApp, pkg); gwL4.Hit {
		if gwL4.Block {
			reason := "网关屏蔽（L4）" // i18n-ignore: internal gateway block reason
			if gwL4.EntryName != "" {
				reason = "网关屏蔽（L4）：" + gwL4.EntryName // i18n-ignore: internal gateway block reason
			}
			diagLog("GATEWAY-L4", "http block host=%s app=%q pkg=%q entry=%q", r.Host, localApp, pkg, gwL4.EntryName)
			if gwL4.ShowInList {
				s.publishGateBlock(gateBlock{
					Method:     r.Method,
					Scheme:     scheme,
					Host:       r.Host,
					Path:       r.URL.Path,
					URL:        scheme + "://" + r.Host + r.URL.RequestURI(),
					ClientAddr: clientAddr,
					Package:    pkg,
					LocalApp:   localApp,
					Protocol:   protoLabel(r.Proto),
					ProxyProto: proxyProto,
					Reason:     reason,
				})
			}
			w.Header().Set("X-Qing-Gateway", "block")
			w.Header().Set("X-Qing-Blocked", reason)
			http.Error(w, "blocked by qing: "+reason, http.StatusForbidden)
			return
		}
		if gwL4.Bypass {
			diagLog("GATEWAY-L4", "http bypass host=%s app=%q pkg=%q entry=%q", r.Host, localApp, pkg, gwL4.EntryName)
			s.passthroughHTTP(w, r)
			return
		}
	}
	start := time.Now()
	f := &Flow{
		Method:      r.Method,
		Scheme:      scheme,
		Host:        r.Host,
		Path:        r.URL.Path,
		URL:         r.URL.String(),
		ReqHeaders:  headersToSliceOrdered(r.Header, takeConnReqHeaderOrder(r.Context())),
		ClientModel: clientModelFromUA(r.Header.Get("User-Agent")),
		Time:        start,
		Protocol:    protoLabel(r.Proto),
		// 官方列语义补充
		ProxyProto: proxyProto,
		Source:     "qing",
	}
	f.setClientWithLocalApp(clientAddr, pkg, localApp)
	f.ConnID = s.connIDFor(clientAddr)
	f.StreamID = s.nextStreamID(clientAddr, r.Proto)
	origHost := r.Host
	f.URL = scheme + "://" + r.Host + r.URL.RequestURI()
	// 服务器地址：目标 host:port（明文默认 80，https 默认 443）。只记 IP 字面量，域名留空（见 setServerAddr）
	setServerAddr(f, r.Host, defaultPort)

	f.ReqStartMs = start.UnixMilli()
	// 在 setClient（可能触发本机 TCP 表进程反查）之后、gatewayL7Gate/publishStarted 之前分配 ID，
	// 避免慢请求先占低序号、被后续请求超车导致列表出现跳号与晚到。
	f.ID = s.nextID()

	// 网关 L7：必须在 publishStarted **之前**判 —— 屏蔽默认不上屏，
	// 先上屏再撤会闪一行。挂起要等客户端断开，这里用请求 context 判断。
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

	// 完整性修复 #2：请求体一律「边转发边捕获」，绝不按截断结果转发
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
		// 应用请求重写规则（只有拿到完整体才改写）
		ruleBody = &reqBody
	} else if hasRequestBodyRule(s.rulesForFlow(f), f) {
		// B8：同 handleMITMRequest —— 拿不到完整正文时请求体重写会静默失效。
		f.noteReqBodyRulesSkipped(r.ContentLength, s.maxBodyCapture)
	}
	// 网关 L7 每次都要判（跟正文无关），所以放在上面那个分支之外。
	if s.applyRequestRules(f, r, ruleBody) {
		s.finish(f, w, http.StatusForbidden, "blocked by qing: gateway", nil, start)
		return
	}
	f.ReqEndMs = time.Now().UnixMilli()

	// 请求断点：命中则在转发**之前**挂起，等用户在断点执行器里
	// 查看/修改/放行；超时（breakpointTimeout）会自动放行，避免把客户端一直吊着。
	// 用户返回「中止」时**断开连接**（模拟网络中断，不发任何状态码）——
	// 采用 Abort（Drop Connection）语义，直接断开连接以模拟网络中断。
	// panic(http.ErrAbortHandler) 是标准库给的手段：h1 关连接、h2 发 RST_STREAM，
	// 且不往日志里打堆栈（与 gatewayInboundOnWriter 的做法一致）。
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
	// 镜像：从「异步复制」改成「改向」。返回 nil = 没命中，
	// 此时下面的 http.NewRequest 仍用 f.URL；命中时 f.URL 已被改写成镜像目标。
	// 必须在构造 outReq 之**前**调用 —— outReq 的 URL 是从 f.URL 读的。
	mirrorT := s.ApplyMirror(f, reqBody)
	// A5：请求尾字段的**键**此刻已知（客户端声明过 Trailer 头），值要等 body 读完；
	// 是否改成 chunked 必须在构造请求时定 —— 由上面的 forwardReqTrailers 负责。
	outReq, err := http.NewRequestWithContext(r.Context(), r.Method, f.URL, rb.forwardReader(reqBody))
	if err != nil {
		s.finish(f, w, 502, "Bad Request", nil, start)
		return
	}
	outReq.Header = cloneHeader(r.Header)
	// T8：剥离逐跳头（ws 升级请求保留 Connection/Upgrade）
	sanitizeRequestHeaders(outReq.Header, isWebSocketRequest(r.Header.Get))
	if r.ProtoMajor == 2 && strings.Contains(strings.ToLower(r.Header.Get("Te")), "trailers") {
		outReq.Header.Set("Te", "trailers")
	}
	// A11：anticache / anticomp
	s.sanitizeAntiHeaders(outReq.Header)
	// A12：会话粘性 —— 补齐 Cookie / Authorization（默认关，关闭时只有一次原子读）
	s.stickyApplyToRequest(outReq)
	// T4：Go 的 http.Server 已替我们回过 100 Continue（读体时自动发），
	// 这里只需确保不把 Expect 透传给上游，免得白等一个 ExpectContinueTimeout
	outReq.Header.Del("Expect")
	if h := resolveOutboundHost(f, outReq, r.Host, origHost); h != "" {
		outReq.Host = h
	}

	// 镜像：Host 头策略 + SNI。
	// 必须放在 Header 系列改写**之后** —— 否则算好的 Host 又被 sanitize 覆盖掉。
	mirrorT.applyTo(outReq)

	// A10：本地映射。
	// 命中文件映射 → 直接回本地文件（根本不发往上游）；
	// 命中地址映射 → 只改「拨到哪」，URL / Host / SNI / 证书校验名保持原样。
	mapLocalHit := false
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
			mapLocalHit = true
		}
	}
	// 设备 Hosts：优先级 Mirror > MapLocal > 设备 Hosts > 系统 DNS/hosts，命中时强制直连绕过二级代理。
	if mirrorT == nil && !mapLocalHit {
		if dial, ok := s.HostsTargetFor(f.ClientIP, f.Host, hostsDefaultPort(f.URL, f.Scheme)); ok {
			diagLog("HOSTS", "dial->%s client=%s host=%s", dial, f.ClientIP, f.Host)
			outReq = outReq.WithContext(withHostsTarget(outReq.Context(), dial))
		}
	}
	// 包名头只在本机与客户端之间流转，不外泄给目标服务器（列表里仍能看到它，便于核对）
	outReq.Header.Del(appPackageHeader)
	// A5：命中请求尾字段 → 改成 chunked 把尾字段带出去；
	// 完整性修复 #2：旁听分支的 body 长度对 Transport 是未知的，必须显式补回
	// 原始 Content-Length，否则会退化成 chunked（部分服务端不接受 chunked 上传）。
	// 两者互斥：有尾字段就必须 chunked，此时不能再回填 Content-Length。
	if !forwardReqTrailers(outReq, r.Trailer) {
		if rb.cap == nil {
			// 整读分支：显式给长度。否则 http.NewRequest 拿到的是 NopCloser，
			// ContentLength 未知 ⇒ Go 会按 chunked 发（上游收不到 Content-Length）；
			// 断点改过正文后，长度头还必须跟着新字节走。
			outReq.ContentLength = int64(len(reqBody))
		} else if r.ContentLength >= 0 {
			outReq.ContentLength = r.ContentLength
		}
	}

	// 网速限制·请求级：丢包掷骰 +「延迟放行」的请求前等待。
	// 放在本地映射之后：Map Local 直接回文件、不去上游，不该被丢包打断。
	// 定板：丢包不再回 502 —— 「离线（无响应）」挂住、其余丢包断开连接。
	switch s.throttleBeforeRequest(r.Context(), f, f.Host) {
	case throttleHang:
		// 「离线（无响应）」：一个字节都不写，挂到客户端自己放弃。
		// 客户端断开/超时会让 r.Context 取消；这里也不排空 body ——
		// 「没人读、也没人回」才是断网的真实形态。
		<-r.Context().Done()
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	case throttleDrop:
		// 部分丢包：立即断开连接（与断点中止同款，不发任何状态码）。
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		panic(http.ErrAbortHandler)
	case throttleAbort:
		return
	}

	// 捕获真实服务器 IP（此前只有 h1 MITM 装了，明文路径一直显示域名）
	ipt := &fetchTrace{}
	outReq = outReq.WithContext(ipt.withTrace(outReq.Context()))

	outReq = outReq.WithContext(withDialFlow(outReq.Context(), f))
	var getRespOrder func() []string
	{
		var tracedCtx context.Context
		tracedCtx, getRespOrder = withRespOrderTrace(outReq.Context())
		outReq = outReq.WithContext(tracedCtx)
	}
	var resp *http.Response
	if scheme == "http" && r.ProtoMajor == 2 {
		resp, err = s.roundTripH2C(outReq, f)
	} else if r.ProtoMajor == 2 {
		resp, err = s.roundTrip(s.throttleTransportFor(s.transportFor(r.Proto), f, f.Host), outReq, f)
	} else {
		// 「指定设备」限速必须绕开共享连接池，避免不同设备串用同一条被限速的连接。
		resp, err = s.roundTrip(s.throttleTransportFor(s.transport, f, f.Host), outReq, f) // 复用连接池 + 二级代理不可达自动回退直连
	}
	if rb.cap != nil {
		rb.recordCaptured(f, r) // 转发结束后旁听到的字节才收全
		rb.recordReqTrailers(f, r)
	}
	if err != nil {
		// 失败也要回填 trace 拿到的 IP（DNSDone 兜底），否则服务器列只剩 "-"
		ipt.apply(f)
		f.Error = err.Error()
		s.finish(f, w, 502, "Bad Gateway", nil, start)
		return
	}

	// WebSocket 升级：
	// 101 之后是双向长连接，常规响应路径处理不了 —— Hijack 接管客户端连接，
	// 服务器侧用 Go Transport 对 101 提供的双向通道，双向透传 + 记录消息。
	if resp.StatusCode == http.StatusSwitchingProtocols && isWebSocketRequest(r.Header.Get) {
		ipt.apply(f)
		f.RespStartMs = time.Now().UnixMilli()
		if order := getRespOrder(); len(order) > 0 {
			f.RespHeaders = headersToSliceOrdered(resp.Header, order)
		} else {
			f.RespHeaders = headersToSlice(resp.Header)
		}
		f.ReqHeadersSize = headersByteSize(f.ReqHeaders, r.Method+" "+r.URL.RequestURI()+" "+r.Proto)
		f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)
		serverRW, rwOK := resp.Body.(io.ReadWriter)
		hij, hijOK := w.(http.Hijacker)
		if rwOK && hijOK {
			f.WS = s.newWSSessionFor(f.ID)
			clientConn, brw, herr := hij.Hijack()
			if herr == nil {
				defer clientConn.Close()
				accept := resp.Header.Get("Sec-WebSocket-Accept")
				if accept == "" {
					accept = wsAcceptKey(r.Header.Get("Sec-WebSocket-Key"))
				}
				// clientW/clientR 都传 brw：写端带缓冲、读端含 Server 预读的字节
				s.relayWS(brw, brw.Reader, serverRW, f, f.WS, start,
					strings.TrimPrefix(resp.Status, "101 "), accept, resp.Header)
				return
			}
			f.Error = herr.Error()
		} else if !rwOK {
			f.Error = "101 响应不提供双向通道（Transport 层）"
		} else {
			f.Error = "ResponseWriter 不支持 Hijack"
		}
		_ = resp.Body.Close()
		s.finish(f, w, 502, "WebSocket Upgrade Failed", nil, start)
		return
	}
	// 真实解析到的 IP 优先（本机/回环地址不冒充「服务器IP」）
	ipt.apply(f)
	defer resp.Body.Close()

	if order := getRespOrder(); len(order) > 0 {
		f.RespHeaders = headersToSliceOrdered(resp.Header, order)
	}

	// 网关「屏蔽（入）/ 挂起（入）」：请求已经发出去、响应已经回来了，
	// 在这一刻决定要不要交给客户端（见 gatewayInboundOnWriter）。
	if s.gatewayInboundOnWriter(f, resp, w) {
		return
	}

	// 健壮性修复：少数服务器在 HTTP/1.0 响应里带 Transfer-Encoding: chunked。
	// 这种组合非法（HTTP/1.0 无 chunked 概念），Go 的 Transport 不会解帧，
	// 会把 "4\r\naaaa\r\n…0\r\n\r\n" 原样当作 body（ContentLength = -1）。
	// 此处主动解帧，避免用户在正文里看到 chunk 长度标记。
	if resp.ContentLength < 0 && len(resp.TransferEncoding) == 0 && resp.ProtoMajor == 1 && resp.ProtoMinor == 0 {
		resp.Body = newDechunkReader(resp.Body)
	}

	// 响应重写规则（BUG-5）：仅当存在命中当前请求的 body 规则时才整读响应体；
	// 未命中时保持流式转发，不牺牲大文件吞吐。
	respRules := s.rulesForFlow(f)
	// 响应断点命中时也必须整读：否则执行器里根本没有响应体可编辑。
	// 完整性修复 #3：还要加「长度已知且不超捕获上限」门控。少了它，超限响应只会
	// 被整读前 maxBodyCapture 字节，随后按完整响应回写 —— 客户端拿到的大文件被截断。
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
			f.RespBodyKept = int64(len(rr.Body))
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
		// 响应断点：命中则在响应写出前挂起，等用户查看/修改/放行。
		// 必须放在 applyResponseRules 之后 —— 用户在执行器里看到并编辑的应当是
		// 「重写规则处理过之后」的最终内容，否则会出现「改完放行又被规则覆盖」的困惑。
		// 返回 false = 用户选择「中止」⇒ **断开连接**（模拟网络中断，不发任何状态码）。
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
		// A5：有尾字段时不能写 Content-Length（h1 只有 chunked 装得下尾字段），
		// 去掉长度头后 http.Server 会自动改用 chunked 分帧。
		hasRespTrailers := len(trailerNames(resp.Trailer)) > 0
		if !hasRespTrailers {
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
		// A5：body 写完才拿得到尾字段的值
		writeTrailersToResponseWriter(w, resp.Trailer)
		f.RespTrailers = headersToSlice(realTrailers(resp.Trailer))
		f.RespSize = total
		f.RespBodySize = total
		if !f.RespTruncated {
			f.RespBodyKept = int64(total)
		}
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
		return
	}

	// 未整读 body（流式转发）——但「只改状态码 / 响应头」的规则仍需在此应用，
	// 且必须赶在下面写响应头之前。body 传 nil：该分支本就不处理响应体。
	// （原实现把 applyResponseRules 只写在整读分支里，导致这类规则完全不生效。）
	if hasResponseRule(respRules, f) {
		s.applyResponseRules(f, resp, nil)
	}

	// 响应头透传（剥掉逐跳头；Transfer-Encoding/Content-Length 由 http.Server 按实际写出量管理）
	stripResponseHopByHop(resp.Header)
	s.stripAltSvcIfEnabled(resp.Header)
	// A5：上游声明了尾字段 → h1 客户端腿只有 chunked 装得下，去掉长度头让
	// http.Server 改用 chunked（它的分帧由标准库负责，我们只在 body 之后补尾字段）。
	if len(trailerNames(resp.Trailer)) > 0 {
		resp.Header.Del("Content-Length")
	}
	// 本次是否落在「按 Content-Length 分帧」上：决定尾字段有没有传输位置（见下面的 DROP 日志）
	clFramed := resp.Header.Get("Content-Length") != ""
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
	f.RespStartMs = time.Now().UnixMilli() // 收到响应头，视为响应开始

	// 流式转发 + 边转边捕获（受大小与类型限制，避免大文件占内存）
	//
	// Go 的 ResponseWriter 内部有 2~4KB 缓冲，不 Flush 时小片段会一直攒着：
	// SSE / 长轮询 / 流式接口在客户端看就是「一直没反应」，直到缓冲写满才突然来一堆。
	flusher, _ := w.(http.Flusher)
	ct := resp.Header.Get("Content-Type")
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
	// 流式转发的统一循环：转发、内存捕获（前 maxBodyCapture 字节）、落盘（完整字节）三件事
	// 各管各的 —— 任何一件出错都不许影响另外两件（落盘见 bodyspool.go）。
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
	af := newAdaptiveFlusher(flusher, ct, resp.ContentLength)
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
				spool.Write(buf[:n])                          // 未启用 / 未达门槛时是空操作
				if _, werr := w.Write(buf[:n]); werr != nil { // 立即转发，不等完整读取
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
		// 截断判据必须是「读到的比留下的多」，不能是「追加时溢出」——
		// 读取块恰好对齐 512KB 时后者永远不成立。
		if seen > int64(len(captured)) {
			f.RespTruncated = true
		}
	} else {
		f.RespBody = ""
		// 落盘失败时 spool.Close 已经写过更具体的原因（spool_failed），别覆盖掉。
		if f.RespBodyOmitted == "" {
			f.RespBodyOmitted = omitReason
		}
	}
	f.finishSSE(sseSess, sseLive, f.RespBody)
	f.RespSize = int(total) // 记录完整转发大小
	f.RespBodySize = int(total)
	if readErr == nil {
		// A5：body 转发完，尾字段的值才齐 —— 此刻补写并记录
		writeTrailersToResponseWriter(w, resp.Trailer)
	}
	f.RespTrailers = headersToSlice(realTrailers(resp.Trailer))
	// 按 Content-Length 分帧（说明上游当时没声明键名，只可能是 h2 上游）→ 真装不下
	noteDroppedRespTrailers("plainHTTP", clFramed, resp)
	f.RespContentType = ct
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
	if readErr != nil {
		// 上游中途断流时中止下游流/连接，避免将截断响应伪装为完整响应。
		panic(http.ErrAbortHandler)
	}
}

// adaptiveFlusher 对 ResponseWriter 做分级 Flush：
// - SSE / ndjson / gRPC / multipart-replace：逐块立即 Flush，保证实时流零延迟；
// - 未知长度普通响应（ContentLength < 0）：首块立即 Flush 保证 TTFB，之后按 16ms 或 256KB 节流 Flush；
// - 已知长度普通响应：不主动调用 Flush，交由底层缓冲自然聚合以跑满吞吐。
const (
	adaptiveFlushInterval = 16 * time.Millisecond
	adaptiveFlushBytes    = 256 * 1024
)

type adaptiveFlusher struct {
	flusher   http.Flusher
	immediate bool
	throttled bool
	flushed   bool
	pending   int
	lastFlush time.Time
}

func isImmediateFlushContentType(ct string) bool {
	if isStreamingContentType(ct) {
		return true
	}
	c := strings.ToLower(strings.TrimSpace(ct))
	if i := strings.IndexByte(c, ';'); i >= 0 {
		c = strings.TrimSpace(c[:i])
	}
	return c == "application/grpc" || strings.HasPrefix(c, "application/grpc+")
}

func newAdaptiveFlusher(flusher http.Flusher, ct string, contentLength int64) adaptiveFlusher {
	if flusher == nil {
		return adaptiveFlusher{}
	}
	if isImmediateFlushContentType(ct) {
		return adaptiveFlusher{flusher: flusher, immediate: true}
	}
	if contentLength < 0 {
		return adaptiveFlusher{flusher: flusher, throttled: true}
	}
	return adaptiveFlusher{}
}

func (a *adaptiveFlusher) AfterWrite(n int) {
	if a.flusher == nil || n <= 0 {
		return
	}
	if a.immediate {
		a.flusher.Flush()
		return
	}
	if !a.throttled {
		return
	}
	a.pending += n
	now := time.Now()
	if !a.flushed || a.pending >= adaptiveFlushBytes || now.Sub(a.lastFlush) >= adaptiveFlushInterval {
		a.flusher.Flush()
		a.flushed = true
		a.pending = 0
		a.lastFlush = now
	}
}

// chunkedWriter 把响应体以 HTTP chunked 编码写入连接。
// 写端是 io.Writer 而不是 net.Conn：分帧逻辑（尤其终止块与尾字段区）需要能单测，
// 用内存 buffer 就能逐字节断言，不必为了测试造一个假的 net.Conn。
type chunkedWriter struct {
	w    io.Writer
	done bool
	buf  []byte
}

func newChunkedWriter(w io.Writer) *chunkedWriter { return &chunkedWriter{w: w} }

func (cw *chunkedWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	// 单次合并写出 "<hex>\r\n<payload>\r\n"，将原先 3 次底层 Write 压成 1 次，减少 TLS 分片与 syscall。
	need := len(p) + 24
	if cap(cw.buf) < need {
		cw.buf = make([]byte, 0, need)
	}
	b := cw.buf[:0]
	b = strconv.AppendInt(b, int64(len(p)), 16)
	b = append(b, '\r', '\n')
	b = append(b, p...)
	b = append(b, '\r', '\n')
	cw.buf = b
	if _, err := cw.w.Write(b); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (cw *chunkedWriter) Close() error { return cw.CloseWithTrailers(nil) }

// CloseWithTrailers 写完 chunked 终止块，并在其后补上尾字段（RFC 9112 §7.1.2）：
//
// 0\r\n
// <尾部字段>\r\n
// \r\n
//
// trailers 为空时与原来的 Close 逐字节一致（`0\r\n\r\n`）——
// 「没有尾字段时的报文与原实现完全相同」是这里唯一必须守住的性质。
func (cw *chunkedWriter) CloseWithTrailers(trailers http.Header) error {
	if cw.done {
		return nil
	}
	cw.done = true
	if len(realTrailers(trailers)) == 0 {
		_, err := cw.w.Write([]byte("0\r\n\r\n"))
		return err
	}
	var b bytes.Buffer
	b.WriteString("0\r\n")
	for _, k := range trailerNames(trailers) {
		for _, v := range trailers[k] {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	b.WriteString("\r\n")
	_, err := cw.w.Write(b.Bytes())
	return err
}

func (s *Server) finish(f *Flow, w http.ResponseWriter, code int, text string, _ interface{}, start time.Time) {
	f.StatusCode = code
	f.StatusText = text
	f.DurationMs = time.Since(start).Milliseconds()
	if f.Error != "" {
		http.Error(w, f.Error, code)
	} else {
		http.Error(w, text, code)
	}
	s.publish(f)
}

// writeError 向裸连接写一条错误响应。
//
// ⚠ 刻意**不**写 `Connection: close`：
// 隧道读循环靠「把请求体排空」维持连接可复用 —— 排空动作是 `bodyCaptureReader.Close`
// 转发到底层 `*http.body.Close`（见其注释），由
// `TestKeepAlive_EarlyFailureLeavesNoStaleBody` 的「CONNECT 次数必须为 1」钉住。
// 若错误响应声明 close，客户端会立刻放弃复用、重建 CONNECT → 该断言从 1 变 2，
// 等于把「隧道是干净的」这条证据抹掉（故障被掩盖成「反正都重连」）。
// 真正的风险（流式请求体在少数分支未被排空）应当在源头补排空，而不是在这里一刀切关连接
// —— 已记入下一批候选（见 SKILL 第 8 节）。
func (s *Server) writeError(conn net.Conn, code int, text string) {
	fmt.Fprintf(conn, "HTTP/1.1 %d %s\r\nContent-Length: %d\r\n\r\n%s", code, text, len(text), text)
}

// 见 SPEC/ref §7

// halfCloseWrite 尽力做 TCP/TLS 半关闭：只发 FIN（TLS 则发 close_notify），
// **保留读方向**，让对端知道「我不再发了」但仍能把剩下的响应读完。
//
// 为什么必须半关闭：HTTP 客户端（下载器、curl -T、部分 SDK）发完请求就会
// shutdown(SHUT_WR)，然后安心等响应体。若此时把整条连接关掉，正在下载的
// 那条通道会一起被切断 —— 这正是「下载过程被中断」的典型形态。
//
// *net.TCPConn 与 *tls.Conn 都实现了 CloseWrite；其他连接类型返回 false，
// 调用方据此退化为「直接关闭」。
func halfCloseWrite(c net.Conn) bool {
	type closeWriter interface{ CloseWrite() error }
	if cw, ok := c.(closeWriter); ok {
		return cw.CloseWrite() == nil
	}
	return false
}

// hopByHopHeaders 是 HTTP/1.1 的逐跳头（RFC 7230 §6.1）：只对当前这一跳有意义，
// 代理**必须**在转发前剥掉，不能传给下一跳、也不能回给客户端。
var hopByHopHeaders = []string{
	"Connection", "Proxy-Connection", "Keep-Alive",
	"Proxy-Authenticate", "Proxy-Authorization",
	"Te", "Trailer", "Transfer-Encoding", "Upgrade",
}

// stripHopByHop 删除逐跳头，并连带删除 Connection 头里列出的自定义逐跳头。
func stripHopByHop(h http.Header) {
	for _, v := range h.Values("Connection") {
		for _, name := range strings.Split(v, ",") {
			if name = strings.TrimSpace(name); name != "" {
				h.Del(name)
			}
		}
	}
	for _, k := range hopByHopHeaders {
		h.Del(k)
	}
}

// sanitizeRequestHeaders 处理要发往上游的请求头。
//
// keepUpgrade=true 时保留 Connection / Upgrade —— 那是 WebSocket 协议升级的
// **握手信号**，不是普通逐跳头，删了握手就废了（Rails/部分框架靠它判断升级）。
//
// 不剥离的实际后果：客户端常见的 `Connection: close` 会原样传给上游，
// 上游于是每次都主动关连接（连接池失效）；`Keep-Alive` / `Te` / `Trailer`
// 也会把本跳的协商细节泄漏给下一跳。
func sanitizeRequestHeaders(h http.Header, keepUpgrade bool) {
	if keepUpgrade {
		for _, k := range []string{
			"Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
			"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding",
		} {
			h.Del(k)
		}
		return
	}
	stripHopByHop(h)
}

// stripResponseHopByHop 处理要回给客户端的响应头（101 升级响应除外）。
func stripResponseHopByHop(h http.Header) {
	h.Del("Transfer-Encoding") // 由我们自己按内容重新分帧
	h.Del("Connection")
	h.Del("Keep-Alive")
	h.Del("Proxy-Authenticate")
	h.Del("Proxy-Authorization")
	h.Del("Te")
	h.Del("Trailer")
}

// 见 SPEC/ref §7
//
// 此前 trailers 被整条丢弃，两处后果都是实的：
// - gRPC 的 `grpc-status` / `grpc-message` 走的正是 HTTP/2 尾部 HEADERS 帧
// （gRPC over HTTP2 规范里 Trailers 是 RPC 结果的唯一载体）；
// 丢了它们，客户端只会报「missing grpc-status」—— RPC 看起来失败了却没有原因；
// - 带尾字段的 chunked 响应（校验和、分页游标等业务信息）静默消失。
//
// 下面三条约束都来自 Go 标准库的实际行为，写错就是**静默失效**（不报错、功能没有）：
//
// 1. **请求方向必须 chunked**。`net/http/transfer.go` 里有一句
// `if !chunked(t.TransferEncoding) { t.Trailer = nil }` —— 长度已知（带
// Content-Length）的请求即使设了 Trailer 也会被直接丢掉。所以要转请求 trailers
// 就必须把这次请求改成 chunked。（h2 腿无此限制：那里 chunks 是帧不是编码，
// 标准库看到 Trailer 非 nil 就会补一个尾部 HEADERS 帧。）
// 2. **响应方向的 framing 决策可以提前做**。h1 上游的 trailers 键名在解析响应头时
// 就已知道（`Trailer` 头声明过），只有**值**要等 body 读到 EOF —— 所以
// 「要不要按 chunked 回给客户端」能在写响应头之前定，值最后再补。
// 3. **只有 chunked 消息装得下尾字段**（RFC 9112 §7.1）。一旦确定要转发 trailers，
// 即使长度已知也不能写 Content-Length。

// trailerNames 返回 trailers 的键名（升序）。
// 含「只声明、值还没到」的键 —— 这正是写响应头阶段唯一可用的信息。
func trailerNames(t http.Header) []string {
	if len(t) == 0 {
		return nil
	}
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// realTrailers 挑出「真的有值」的 trailers 并复制一份。
// 只声明没发的不算 —— 否则等于凭空给客户端造字段（也避免把上游没发的键记进 Flow）。
func realTrailers(t http.Header) http.Header {
	var out http.Header
	for k, vs := range t {
		if len(vs) == 0 {
			continue
		}
		if out == nil {
			out = make(http.Header, len(t))
		}
		out[k] = append([]string(nil), vs...)
	}
	return out
}

// forwardReqTrailers 把客户端请求的 trailers 交给上游，返回是否已改成 chunked。
//
// 注意传的是**上游请求自己的那张 map 引用**（不复制）：trailers 的值要等请求体
// 读到 EOF 才填好，而那正是 Transport 写请求体的同一 goroutine —— 顺序上
// 「填值 → 写尾字段」，所以共享引用才能让值真正传出去。
func forwardReqTrailers(outReq *http.Request, in http.Header) bool {
	if len(trailerNames(in)) == 0 {
		return false
	}
	outReq.Trailer = in
	outReq.ContentLength = -1
	outReq.TransferEncoding = []string{"chunked"}
	return true
}

// writeTrailersToResponseWriter 把 trailers 交给 net/http 的服务端落到报文尾字段区。
//
// 为什么用 `Trailer:` 前缀（http.TrailerPrefix）而不是「先声明后赋值」那套：
// 声明与赋值都得赶在写响应头之前，而我们的 trailers 值是**转发完 body 才拿到**的。
// 前缀写法正是标准库为这种情况准备的（server.go 里 promoteUndeclaredTrailers 的注释
// 写着「第一个真实用户就是 gRPC —— 它允许中途设 trailers 而不预先声明」）。
func writeTrailersToResponseWriter(w http.ResponseWriter, trailers http.Header) {
	for k, vs := range realTrailers(trailers) {
		for _, v := range vs {
			w.Header().Add(http.TrailerPrefix+k, v)
		}
	}
}

// noteDroppedRespTrailers 记录「拿到了尾字段却没法转发」的情况（仅在需要排障时开日志）。
// 只有一种触发方式：上游是 h2（尾字段键名要等 EOF 才知道），而我们已经按
// Content-Length 分好了帧 —— h1 客户端腿装不下尾字段。gRPC 响应普遍不带
// Content-Length，所以实际极少触发；但**静默丢弃**必须留痕，否则现场无法解释。
//
// framedByCL 由调用点给出：**只有真按 Content-Length 分帧时才该报** ——
// chunked 路径上尾字段是能出去的（写在终止块之后），报了就是误导排障。
func noteDroppedRespTrailers(path string, framedByCL bool, resp *http.Response) {
	if !framedByCL {
		return
	}
	if tr := realTrailers(resp.Trailer); len(tr) > 0 {
		diagLog("TRAILER-DROP", "%s 上游尾字段无法转发（已按 Content-Length 分帧）keys=%v",
			path, trailerNames(tr))
	}
}

// answerExpectContinue 应答客户端的 `Expect: 100-continue`（RFC 7231 §5.1.1）。
//
// 为什么必须自己应答：MITM / 隧道内明文这两条路径的请求是我们用 http.ReadRequest
// 自己解析的，**没有 http.Server 那套自动 100-continue 支持**。而请求体是「联系上游
// 之前」就要读出来的（prepareReqBody），客户端却要等到 100 才肯发体 → 双方互等：
// curl 白等 1 秒，部分客户端（老 .NET / 某些 Java SDK）会直接卡死到超时。
//
// RFC 明确允许代理自行生成 100（"A proxy MAY generate a 100 Continue response"）。
// 同时把 Expect 头摘掉：体已经在我们手里了，再让上游白等一次 ExpectContinueTimeout
// 毫无意义，而且上游可能压根不支持 100-continue。
func answerExpectContinue(conn net.Conn, req *http.Request) {
	if !strings.Contains(strings.ToLower(req.Header.Get("Expect")), "100-continue") {
		return
	}
	_, _ = conn.Write([]byte("HTTP/1.1 100 Continue\r\n\r\n"))
	req.Header.Del("Expect")
}

// copyAndFlush 边拷贝边 flush：流式响应（SSE、chunked 长轮询、大文件进度）必须
// 即时送达。Go 的 ResponseWriter 内部有 2~4KB 缓冲，不 Flush 的话小片段会一直
// 攒着 —— 客户端看起来就是「流卡住了」，直到缓冲写满或响应结束才突然收到一堆。
func copyAndFlush(dst io.Writer, src io.Reader, flusher http.Flusher) (int64, error) {
	buf := make([]byte, 32*1024)
	var total int64
	for {
		n, rerr := src.Read(buf)
		if n > 0 {
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return total, werr
			}
			total += int64(n)
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				return total, nil
			}
			return total, rerr
		}
	}
}
