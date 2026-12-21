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
	"sync"
	"time"
)

// handlePlainTunnel 处理 CONNECT 隧道内的明文 HTTP 流量（典型：Clash Meta 转发的 ws 升级）。
// 循环读明文请求，检测 ws 升级走 relayWS，其余简单转发。
// pkg 来自外层 CONNECT 的 X-Qing-App-Package 头，绑定整条隧道（隧道内可能有多条流）。
func (s *Server) handlePlainTunnel(clientConn net.Conn, host string, pre []byte, pkg string, opts ...tunnelOpt) {
	opt := tunnelOpt{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	prefixed := &prefixConn{Conn: clientConn, prefix: pre, record: true}
	pr := &prependReader{r: prefixed}
	reader := bufio.NewReader(pr)
	first := true
	for {
		_ = clientConn.SetReadDeadline(time.Now().Add(h2IdleTimeout))
		req, reqOrder, err := readHTTP1RequestOrdered(reader, pr)
		if err != nil {
			_ = clientConn.SetReadDeadline(time.Time{})
			// 首包不是 HTTP（或 HTTP 畸形）：不能直接断连 —— 回放已读字节后降级为裸 TCP。
			// 这是「非 HTTP 协议经 CONNECT 隧道」不再挂起/断开的关键。
			if first {
				replay := append(append([]byte{}, pre...), prefixed.extras()...)
				s.rawTunnelWithPrefix(clientConn, host, replay, nil, pkg, opt)
			}
			return
		}
		_ = clientConn.SetReadDeadline(time.Time{})
		if len(reqOrder) > 0 {
			req = req.WithContext(withReqHeaderOrder(req.Context(), reqOrder))
		}
		if first {
			first = false
			prefixed.stopRecording()
		}
		s.handlePlainTunnelRequest(clientConn, req, host, reader, pkg, opt)
		if req.Close || strings.EqualFold(req.Header.Get("Connection"), "close") {
			return
		}
	}
}

// handlePlainTunnelRequest 处理隧道内的一条明文 HTTP 请求。
// 与 handlePlainHTTP 的区别：这里没有 http.ResponseWriter（是裸连接），客户端连接即 clientConn，
// 读端 br 含 bufio 预读字节（ws 升级后首帧可能已被预读）。
// pkg 是外层 CONNECT 上报的包名（隧道级，随每条流写入 Flow.AppPackage）。
func (s *Server) handlePlainTunnelRequest(clientConn net.Conn, req *http.Request, host string, br *bufio.Reader, pkg string, opts ...tunnelOpt) {
	start := time.Now()
	opt := tunnelOpt{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	// 目标 URL 一律用「隧道建立时的权威」（CONNECT / SOCKS 目标），
	// 不用请求里的 Host 头 —— Host 只是虚拟主机名，不是路由目标。
	// 客户端 Host 的保留由下面的 outReq.Host 负责（B1 修复）。
	// 目标 URL：隧道内请求可能是 origin-form（GET /ws + Host）或 absolute-form
	targetURL := req.URL.String()
	if !req.URL.IsAbs() {
		targetURL = "http://" + host + req.URL.RequestURI()
	} else if strings.HasPrefix(targetURL, "ws://") || strings.HasPrefix(targetURL, "wss://") {
		targetURL = "http://" + req.URL.Host + req.URL.RequestURI()
	}

	f := &Flow{
		ID:          s.nextID(),
		Method:      req.Method,
		Scheme:      "http",
		Host:        host,
		Path:        req.URL.Path,
		URL:         targetURL,
		ReqHeaders:  headersToSliceOrdered(req.Header, reqHeaderOrderFrom(req.Context())),
		ClientModel: clientModelFromUA(req.Header.Get("User-Agent")),
		Time:        start,
		Protocol:    req.Proto,
		ProxyProto:  opt.proto("http"),
		Source:      "qing",
	}
	clientAddr := ""
	if ra := clientConn.RemoteAddr(); ra != nil {
		clientAddr = ra.String()
	}
	f.setClientWithLocalApp(clientAddr, pkg, opt.localApp)
	f.ConnID = s.connIDFor(clientAddr)
	f.StreamID = s.nextStreamID(clientAddr, req.Proto)
	setServerAddr(f, host, opt.portOr(80))
	f.ReqStartMs = start.UnixMilli()

	// 网关 L7：在 publishStarted 之前判，见 handlePlainHTTP 的说明。
	// 裸连接路径的「挂起」靠 Peek 等客户端断开。
	switch s.gatewayL7Gate(f, req, func() { waitClientGone(br) }) {
	case gwGateBlocked:
		s.writeError(clientConn, http.StatusForbidden, "blocked by qing: gateway")
		return
	case gwGateSuspended:
		return
	}

	// （用户需求）：**请求一开始就上屏**一条「进行中」，完成时由各路径的
	// publish(f) 原地更新成最终状态；finishPending 兜住任何漏 publish 的 return 分支。
	s.publishStarted(f)
	defer s.finishPending(f)

	// T4：先把 100 Continue 回了，再读体（否则客户端与代理互等）
	answerExpectContinue(clientConn, req)

	// 完整性修复 #2：请求体一律「边转发边捕获」，绝不按截断结果转发
	rb, _, rberr := s.prepareReqBody(f, req, s.reqCaptureLimit(f))
	if rberr != nil {
		f.Error = rberr.Error()
		s.writeError(clientConn, 502, "Bad Request")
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
	// 网关 L7 每次都要判（跟正文无关），所以放在上面那个分支之外；
	// 拿不到完整正文时 ruleBody 为 nil，applyRequestRules 只判网关、跳过改写。
	if s.applyRequestRules(f, req, ruleBody) {
		s.writeError(clientConn, http.StatusForbidden, "blocked by qing: gateway")
		return
	}
	f.ReqEndMs = time.Now().UnixMilli()

	// 请求断点：命中则挂起等用户查看/修改/放行（同 handlePlainHTTP）
	// 中止 = **断开连接**（模拟网络中断）。这条链自己拿着 clientConn，直接 Close。
	if !s.awaitRequestBreakpoint(f, req, &reqBody, rb.cap == nil) {
		f.Error = "断点中止"
		s.publish(f)
		_ = clientConn.Close()
		return
	}
	// 扩展拦截器：先跑请求阶段脚本（可能改 method / URL / 头 / 正文），
	// 再把**最终即将发出的那一份**请求复制给镜像。
	// 顺序不能反 —— 镜像的语义是「真的发出去的那一份的副本」。
	// bodyComplete=false 表示正文走了流式（长度未知或超捕获上限）：
	// 此时脚本仍可改头/改 URL，但对正文的修改无法生效，ApplyScriptRequest 会给出提示。
	reqBody = s.ApplyScriptRequest(f, req, reqBody, rb.cap == nil)
	// 镜像：改向。命中会改写 f.URL，下面的 targetURL = f.URL 自然接住。
	mirrorT := s.ApplyMirror(f, reqBody)
	// 用户可能在执行器里改过目标 URL：本函数的 targetURL 是开头算好的局部变量，
	// 断点改的是 f.URL，这里必须重新对齐，否则修改不生效。
	targetURL = f.URL

	outReq, err := http.NewRequest(req.Method, targetURL, rb.forwardReader(reqBody))
	if err != nil {
		f.Error = err.Error()
		s.writeError(clientConn, 502, "Bad Request")
		s.publish(f)
		return
	}
	outReq.Header = cloneHeader(req.Header)

	// A13：按**隧道内声明的 Host** 再判一次拦截。
	// 为什么 CONNECT 时判过还要再判：CONNECT 目标经常只是个 IP，真正的域名只有
	// 解密后（SNI / Host 头）才看得到 —— 用户想拦 ads.example.com，靠 CONNECT 那一跳
	// 是判不出来的。
	if blocked, why := s.ShouldBlockHostForClient(f.Host, f.AppName, f.AppPackage); blocked {
		diagLog("GATE-BLOCK", "tunnel host=%s reason=%s", f.Host, why)
		f.StatusCode = http.StatusForbidden
		f.Error = "被拦截：" + why
		f.markInterceptor("gate", "", "", HitDirRequest) // 标记「网关」，让「拦截器 = 网关」这条搜索条件能命中
		s.writeError(clientConn, 403, "Blocked by qing: "+why)
		s.publish(f)
		return
	}

	// A10：本地映射（同上，文件映射直接回；地址映射只改拨号目标）
	mapLocalHit := false
	if rule, ok := s.MapTargetFor(f.Host, f.Path); ok {
		if rule.IsFile {
			diagLog("MAP-LOCAL", "file->%s host=%s path=%s", rule.Target, f.Host, f.Path)
			s.respondMapLocalConn(f, clientConn, rule, req.Method, start)
			return
		}
		if dial := mapDialTarget(rule, f.Scheme); dial != "" {
			diagLog("MAP-LOCAL", "dial->%s host=%s path=%s", dial, f.Host, f.Path)
			outReq = outReq.WithContext(withMapTarget(outReq.Context(), dial))
			f.markInterceptor("mapLocal", "", rule.Pattern, HitDirRequest)
			mapLocalHit = true
		}
	}
	// 设备 Hosts：优先级 Mirror > MapLocal > 设备 Hosts > 系统 DNS/hosts。
	if mirrorT == nil && !mapLocalHit {
		if dial, ok := s.HostsTargetFor(f.ClientIP, f.Host, hostsDefaultPort(f.URL, f.Scheme)); ok {
			diagLog("HOSTS", "dial->%s client=%s host=%s", dial, f.ClientIP, f.Host)
			outReq = outReq.WithContext(withHostsTarget(outReq.Context(), dial))
		}
	}
	// 统一消费重定向 PreserveHost、客户端原 Host 与断点改向后的目标主机
	if h := resolveOutboundHost(f, outReq, req.Host, host); h != "" {
		outReq.Host = h
	}
	// 镜像：Host 头策略 + SNI 必须放在**最后**，
	// 否则会被上面「保留客户端 Host」与「断点改目标」两段覆盖掉。
	mirrorT.applyTo(outReq)
	// T8：剥离逐跳头（ws 升级请求必须保留 Connection/Upgrade）
	sanitizeRequestHeaders(outReq.Header, isWebSocketRequest(req.Header.Get))
	// A11：anticache / anticomp
	s.sanitizeAntiHeaders(outReq.Header)
	// A12：会话粘性 —— 补齐 Cookie / Authorization（默认关，关闭时只有一次原子读）
	s.stickyApplyToRequest(outReq)
	// 包名头只在本机与客户端之间流转，不外泄给目标服务器
	outReq.Header.Del(appPackageHeader)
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
	// 放在本地映射之后；裸连接路径与 handleMITMRequest 同理。
	// 定板：「离线（无响应）」挂住、其余丢包断开连接，都不再回 502。
	switch s.throttleBeforeRequest(req.Context(), f, host) {
	case throttleHang:
		// 挂住：不读 body、不写响应，等客户端自己放弃（与网关「挂起」同款）。
		waitClientGone(br)
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	case throttleDrop:
		// 断开连接：不再 drain —— 连接都要关了，排空只会白等客户端把 body 发完。
		f.Pending = false
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		_ = clientConn.Close()
		return
	case throttleAbort:
		return
	}

	// 捕获真实服务器 IP（此前只有 h1 MITM 装了，隧道明文路径一直显示域名）
	ipt := &fetchTrace{}
	outReq = outReq.WithContext(ipt.withTrace(outReq.Context()))

	outReq = outReq.WithContext(withDialFlow(outReq.Context(), f))
	var getRespOrder func() []string
	{
		var tracedCtx context.Context
		tracedCtx, getRespOrder = withRespOrderTrace(outReq.Context())
		outReq = outReq.WithContext(tracedCtx)
	}
	resp, err := s.roundTrip(s.throttleTransportFor(s.transport, f, host), outReq, f)
	if rb.cap != nil {
		rb.recordCaptured(f, req)
		rb.recordReqTrailers(f, req)
	}
	if err != nil {
		// 失败也要回填 trace 拿到的 IP（DNSDone 兜底），否则服务器列只剩 "-"
		ipt.apply(f)
		f.Error = err.Error()
		s.writeError(clientConn, 502, "Bad Gateway")
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	}

	// WebSocket 升级：复用 relayWS（客户端连接即 clientConn，读端 br 含预读字节）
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
		serverRW, rwOK := resp.Body.(io.ReadWriter)
		if !rwOK {
			_ = resp.Body.Close()
			f.Error = "101 响应不提供双向通道（Transport 层）"
			s.writeError(clientConn, 502, "WebSocket Upgrade Failed")
			f.DurationMs = time.Since(start).Milliseconds()
			s.publish(f)
			return
		}
		f.WS = s.newWSSessionFor(f.ID)
		accept := resp.Header.Get("Sec-WebSocket-Accept")
		if accept == "" {
			accept = wsAcceptKey(req.Header.Get("Sec-WebSocket-Key"))
		}
		s.relayWS(clientConn, br, serverRW, f, f.WS, start,
			strings.TrimPrefix(resp.Status, "101 "), accept, resp.Header)
		return
	}
	defer resp.Body.Close()

	// 真实解析到的 IP 优先（本机/回环地址不冒充「服务器IP」）
	ipt.apply(f)

	// ：明文隧道（SOCKS→HTTP）这条路径此前**不记录响应头与 Content-Type**，
	// 详情页「响应结果」只有状态码。必须在 stripResponseHopByHop 之前记，
	// 否则 Transfer-Encoding 等已被剥掉，与真实回包不一致。
	if order := getRespOrder(); len(order) > 0 {
		f.RespHeaders = headersToSliceOrdered(resp.Header, order)
	} else {
		f.RespHeaders = headersToSlice(resp.Header)
	}
	f.RespContentType = resp.Header.Get("Content-Type")

	// 网关「屏蔽（入）/ 挂起（入）」：见 gatewayInboundOnConn。
	if s.gatewayInboundOnConn(f, resp, clientConn, br) {
		return
	}

	// 普通响应：写回客户端连接（响应行 + 头 + 流式转发 body）
	//
	//
	// 原因：Go 的 Transport 会把上游的 `Transfer-Encoding` 从 resp.Header 里**删掉**
	// （只保留在 resp.TransferEncoding 字段），于是 chunked 响应直接透传出去就变成
	// 「既无 Content-Length 也无 chunked」的响应。按 RFC 7230 §3.3.3，客户端只能读到
	// 连接关闭为止；而本函数之后还要在同一条连接上读下一个请求（不关连接）→
	// 客户端永远等不到下载结束（表现为下载卡死/被中断）。
	stripResponseHopByHop(resp.Header)
	s.stripAltSvcIfEnabled(resp.Header)
	noBody := resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotModified ||
		(resp.StatusCode >= 100 && resp.StatusCode < 200)
	// A5：上游声明了尾字段（h1 上游在 `Trailer` 头里给键名）→ 必须 chunked：
	// 长度已知也装不下尾字段（RFC 9112 §7.1）。键名此刻就有，值要等 body 读完。
	respTrailerKeys := trailerNames(resp.Trailer)
	useChunked := false
	switch {
	case noBody:
		// 无正文状态码不得带任何 framing 头
	case resp.ContentLength >= 0 && len(respTrailerKeys) == 0:
		resp.Header.Set("Content-Length", strconv.FormatInt(resp.ContentLength, 10))
	default:
		resp.Header.Set("Transfer-Encoding", "chunked")
		useChunked = true
	}
	if useChunked && len(respTrailerKeys) > 0 {
		resp.Header.Set("Trailer", strings.Join(respTrailerKeys, ", "))
	}
	if resp.Close {
		resp.Header.Set("Connection", "close")
	}

	// 网速限制·响应延迟：在拼状态行之前等待。
	s.throttleBeforeResponse(req.Context(), f, host)
	// 「最小耗时」：同一写回点补齐总时长下限。
	s.throttleBeforeResponseDeadline(req.Context(), f, host, start)

	var head bytes.Buffer
	fmt.Fprintf(&head, "%s %s\r\n", resp.Proto, resp.Status)
	for k, vs := range resp.Header {
		for _, v := range vs {
			fmt.Fprintf(&head, "%s: %s\r\n", k, v)
		}
	}
	head.WriteString("\r\n")
	if _, err := clientConn.Write(head.Bytes()); err != nil {
		f.Error = err.Error()
		s.publish(f)
		return
	}
	f.RespStartMs = time.Now().UnixMilli()
	ct := resp.Header.Get("Content-Type")
	enc := contentEncodingOf(resp.Header)
	var (
		n       int64
		seen    int64
		copyErr error
	)
	if noBody {
		_, _ = io.Copy(io.Discard, resp.Body)
	} else {
		capture, omitReason := shouldCaptureBodyReason(ct, resp.ContentLength)
		var captured []byte
		spool := s.newRespSpoolRun(f, ct, resp.ContentLength, func() []byte { return captured })
		sseSess, sseLive := f.attachSSE(ct, enc, nil)
		if sseSess != nil {
			f.StatusCode = resp.StatusCode
			// 流尚未结束，保持 Pending=true 上屏，避免被提前判定为已完成状态。
			s.publishStarted(f)
		}
		var cw *chunkedWriter
		var dst io.Writer = clientConn
		if useChunked {
			cw = newChunkedWriter(clientConn)
			dst = cw
		}
		bufPtr := blindTunnelBufPool.Get().(*[]byte)
		buf := *bufPtr
		for {
			rn, rerr := resp.Body.Read(buf)
			if rn > 0 {
				seen += int64(rn)
				if capture && int64(len(captured)) < s.maxBodyCapture {
					captured = append(captured, buf[:rn]...)
				}
				if sseLive {
					sseSess.Feed(buf[:rn])
				}
				spool.Write(buf[:rn])
				wn, werr := dst.Write(buf[:rn])
				n += int64(wn)
				if werr != nil {
					copyErr = werr
					break
				}
			}
			if rerr != nil {
				if !errors.Is(rerr, io.EOF) {
					copyErr = rerr
				}
				break
			}
		}
		blindTunnelBufPool.Put(bufPtr)
		if cw != nil && copyErr == nil {
			copyErr = cw.CloseWithTrailers(resp.Trailer)
		}
		spool.Close()
		if capture {
			if int64(len(captured)) > s.maxBodyCapture {
				captured = captured[:s.maxBodyCapture]
			}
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
	}
	if copyErr != nil {
		f.Error = copyErr.Error()
	}
	f.RespTrailers = headersToSlice(realTrailers(resp.Trailer))
	noteDroppedRespTrailers("plainTunnel", !useChunked && !noBody, resp)
	f.RespContentType = ct
	f.RespHeaders = headersToSliceOrdered(resp.Header, headerOrderFromSlice(f.RespHeaders))
	f.RespSize = int(n)
	f.RespBodySize = int(n)
	f.StatusCode = resp.StatusCode
	f.StatusText = cleanStatusText(resp.StatusCode, resp.Status)
	f.ReqHeadersSize = headersByteSize(f.ReqHeaders, req.Method+" "+req.URL.RequestURI()+" "+req.Proto)
	f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)
	f.ReqSize = f.ReqHeadersSize + f.ReqBodySize
	f.TotalSize = f.ReqHeadersSize + f.ReqBodySize + f.RespHeadersSize + f.RespBodySize
	f.RespEndMs = time.Now().UnixMilli()
	f.DurationMs = time.Since(start).Milliseconds()
	s.publish(f)
	if copyErr != nil {
		_ = clientConn.Close()
	}
}

// prefixConn 先返回预读的前缀字节，再返回底层连接的后续数据。
// 用于"嗅探首包但不消费"的场景。
//
// 补记 seen：**前缀之外**从底层连接读走的字节。
// 原实现只回放 prefix，之后从连接读到的字节直接丢弃 —— 一旦握手失败要降级盲转发，
// 回放的就只剩 prefix，TLS 解析器吃掉的那段永久丢失 ⇒ 上游收到残缺 ClientHello 必然断开。
// 触发条件正是 peekClientHello 会返回**半截**的场景（它打了 PEEK-SHORT 诊断标记：
// ClientHello 跨 TCP 段到达 + 读超时，弱网 / 手机端首包慢）。
// 调用方降级时要一并回放 extras。
type prefixConn struct {
	net.Conn
	prefix []byte
	seen   []byte // prefix 之后真正从底层连接读走的字节
	record bool   // 是否记录 seen；TLS/HTTP 握手成功后必须关掉，否则整条连接的上传字节永久驻留
}

func (c *prefixConn) Read(p []byte) (int, error) {
	if len(c.prefix) > 0 {
		n := copy(p, c.prefix)
		c.prefix = c.prefix[n:]
		return n, nil
	}
	n, err := c.Conn.Read(p)
	if n > 0 && c.record {
		c.seen = append(c.seen, p[:n]...)
	}
	return n, err
}

// stopRecording 在「确定不会降级回放」后调用：释放 extras 并停止累积。
// ：此前 seen 只在构造时初始化、从不关闭，MITM/明文隧道上传多少字节
// 就多留一份，长连接/大文件会线性吃内存。
func (c *prefixConn) stopRecording() {
	c.record = false
	c.seen = nil
}

// extras 返回「前缀之后」从底层连接读走的字节。
// 降级盲转发时必须与 prefix 一起回放给上游，否则上游会收到残缺的 TLS 流。
func (c *prefixConn) extras() []byte { return c.seen }

// CloseWrite 透传半关闭写方向给底层 TCP 连接，避免被 bufferedConn 等外层包装后丧失半关闭能力。
func (c *prefixConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return fmt.Errorf("底层连接不支持 CloseWrite")
}

// peekTimeout 是嗅探 ClientHello 时允许客户端首包到达的最长时间。
// 抽成包级变量是为了让测试能把它缩短，从而复现「ClientHello 跨 TCP 段到达 +
// 读超时」这一现实场景（弱网、手机端首包慢）；生产取值不变。
var peekTimeout = 2 * time.Second

// peekClientHello 尝试从连接读取 TLS ClientHello 并解析出 SNI。
// 返回：已读出的原始字节（需原样还回给上游）+ SNI（失败时回退到 CONNECT 行里的 host）。
//
// P2-4：返回的前缀必须**恰好等于实际从连接读走的字节**。
// 原实现有两处会破坏这个不变量，两处都表现为「上游收到与客户端发出的不一致的流」，
// 而 TLS 记录层对字节数极其敏感 —— 结果是握手必失败、连接被上游断开：
//
// 1. 读 5 字节记录头时 `io.ReadFull` 失败（超时/短读）后返回**整个 5 字节切片**，
// 没读到的位置是 0x00 → 回放给上游的流**凭空多出若干零字节**。
// 现实触发：手机/弱网下 ClientHello 跨段，前 3 个字节能到、后 2 个超时。
// 2. 读记录体失败后返回**只含记录头的 5 字节**，把已经读走的 body 字节**丢掉** →
// 回放给上游的 ClientHello **少掉若干字节**（残缺记录）。
//
// 两处都已改为按 ReadFull 的返回值 n 精确截断。修好之后「读超时」不再是致命错误：
// 已读部分作为前缀回放，剩余字节由后续读取补齐，流依旧完整。
func peekClientHello(conn net.Conn, fallback string) ([]byte, string) {
	_ = conn.SetReadDeadline(time.Now().Add(peekTimeout))
	pre, sni := peekClientHelloUntil(conn, fallback)
	_ = conn.SetReadDeadline(time.Time{})
	return pre, sni
}

// peekClientHelloUntil 只负责「读 + 解析」，**不设也不清 deadline**。
//
// 拆出来的原因：两端并发嗅探时，deadline 必须由调用方统一掌管 ——
// 否则「取消探测」会被本函数开头的 SetReadDeadline(now+peekTimeout) 覆盖掉，
// 取消就静默失效（实测表现为 banner-first 又退回白等 2s）。
func peekClientHelloUntil(conn net.Conn, fallback string) ([]byte, string) {
	if fallback != "" {
		if h, _, err := net.SplitHostPort(fallback); err == nil {
			fallback = h
		}
	}

	hdr := make([]byte, 5)
	n, err := io.ReadFull(conn, hdr)
	// 只保留实际读到的字节：hdr[:n] 之后的位置是 make 出来的零值，不是网络字节。
	pre := append([]byte{}, hdr[:n]...)
	if err != nil {
		diagLog("PEEK-SHORT", "hdr read n=%d err=%v -> replay %d bytes as prefix", n, err, len(pre))
		return pre, fallback
	}
	if hdr[0] != 0x16 { // 非 TLS handshake
		return pre, fallback
	}
	recLen := int(hdr[3])<<8 | int(hdr[4])
	// 修复（BUG-7）：TLS 记录层单条上限为 16384(2^14)+2048 开销。
	// 原上限 8192 会让「ClientHello 较大」的现代浏览器（大量扩展/后量子密钥共享
	// 的 X25519Kyber768 等）被判为非 TLS，直接降级为盲转发 → 该站点永远抓不到包。
	if recLen <= 0 || recLen > 18432 {
		return pre, fallback
	}
	body := make([]byte, recLen)
	bn, err := io.ReadFull(conn, body)
	// 同样按实际读到的字节数拼接：失败时 body[:bn] 里是**真实收到的**那段。
	full := append(pre, body[:bn]...)
	if err != nil {
		diagLog("PEEK-SHORT", "body read bn=%d/%d err=%v -> replay %d bytes as prefix",
			bn, recLen, err, len(full))
		return full, fallback
	}
	if sni := parseSNI(body); sni != "" {
		return full, sni
	}
	return full, fallback
}

// parseSNI 从 TLS ClientHello 的 handshake body 中解析 server_name 扩展。
func parseSNI(b []byte) string {
	// b 是 handshake 记录体：type(1)+len(3)+version(2)+random(32)+sessionID...
	if len(b) < 42 || b[0] != 0x01 { // 0x01 = ClientHello
		return ""
	}
	p := 4 + 2 + 32 // handshake header + version + random
	if p >= len(b) {
		return ""
	}
	sidLen := int(b[p])
	p += 1 + sidLen
	if p+2 > len(b) {
		return ""
	}
	csLen := int(b[p])<<8 | int(b[p+1])
	p += 2 + csLen
	if p >= len(b) {
		return ""
	}
	compLen := int(b[p])
	p += 1 + compLen
	if p+2 > len(b) {
		return ""
	}
	extTotal := int(b[p])<<8 | int(b[p+1])
	p += 2
	end := p + extTotal
	if end > len(b) {
		end = len(b)
	}
	for p+4 <= end {
		et := int(b[p])<<8 | int(b[p+1])
		el := int(b[p+2])<<8 | int(b[p+3])
		p += 4
		if p+el > end {
			break
		}
		if et == 0x00 && el > 5 { // server_name 扩展
			d := b[p : p+el]
			nameLen := int(d[3])<<8 | int(d[4])
			if 5+nameLen <= len(d) {
				return string(d[5 : 5+nameLen])
			}
		}
		p += el
	}
	return ""
}

// blindTunnel 在 MITM 握手失败时，直接把客户端连接与真实服务器打通做纯转发。
//
// 修复（BUG-1）：原实现用 `done` 缓冲通道只等待一个方向，任一方向的 io.Copy
// 结束后函数立即返回并 defer 关闭 upstream，但另一个方向的 goroutine 仍阻塞在
// 读上，形成永久泄漏（每发生一次盲转发就漏一个 goroutine 与一条连接）。
//
// 正确做法：任一方向结束 → 关闭两端连接（解除对端阻塞）→ 等待两个 goroutine
// 都退出后返回。用 sync.Once 保证 close 只执行一次。
// blindTunnelBufPool 复用 256 KB 转发缓冲，减少盲转发大流（如应用下载/更新）时的
// 32 KB 默认 io.Copy 小块系统调用开销。
const blindTunnelBufSize = 256 * 1024

var blindTunnelBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, blindTunnelBufSize)
		return &b
	},
}

// enableTCPNoDelay 穿透常见 net.Conn 包装层并开启底层 TCP_NODELAY，
// 降低盲转发阶段 TLS 握手与小包交互的 Nagle 延迟。
func enableTCPNoDelay(c net.Conn) {
	for depth := 0; depth < 8 && c != nil; depth++ {
		if nd, ok := c.(interface{ SetNoDelay(bool) error }); ok {
			_ = nd.SetNoDelay(true)
			return
		}
		switch w := c.(type) {
		case *bufferedConn:
			c = w.Conn
		case *prefixConn:
			c = w.Conn
		case *peekedConn:
			c = w.Conn
		case *http1ReqOrderConn:
			c = w.Conn
		case *originConn:
			c = w.Conn
		case *throttleConn:
			c = w.Conn
		case *readErrConn:
			c = w.Conn
		default:
			if u, ok := c.(interface{ NetConn() net.Conn }); ok {
				c = u.NetConn()
				continue
			}
			return
		}
	}
}

func (s *Server) blindTunnel(clientConn net.Conn, host, sni string, opts ...tunnelOpt) {
	s.blindTunnelWithPrefix(clientConn, host, sni, nil, "", false, opts...)
}

// blindTunnelSilent 是「网关绕行」专用：照常盲转发，但**不留任何会话行**
// （语义对齐参考实现的「不对其进行抓包」，见 blindTunnelWithPrefix 的 silent 说明）。
func (s *Server) blindTunnelSilent(clientConn net.Conn, host, sni string, opts ...tunnelOpt) {
	s.blindTunnelWithPrefix(clientConn, host, sni, nil, "", true, opts...)
}

// blindTunnelWithPrefix 与 blindTunnel 相同，但会先把 prefix 字节回放给上游。
//
// 完整性修复 #6：MITM 握手失败降级时，ClientHello 已被 peekClientHello 预先读走，
// 只把裸连接对接上游的话，真实服务器收到的是**残缺 ClientHello** → 直接断开，
// 表现为「证书固定/非标准 TLS 的站点直接连不上」。这里把预读到的原始字节原样补发。

// countingConn 是「边转发边计数」的连接包装。
//
// 用途：绕行隧道不解密，拿不到 HTTP 语义，但**至少能报上下行字节数**；
// 用它在 io.Copy 两端各包一层即可，零侵入（Read/Write 语义完全不变）。
type countingConn struct {
	net.Conn
	n int64
}

func (c *countingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *countingConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.n += int64(n)
	return n, err
}

// openBypassFlow 为一条「绕行（不解密）」的隧道建一条会话记录并上屏。
//
// 返回 nil 表示**不记录**（silent=true 时），调用方据此跳过所有后续动作。
//
// silent 绕行记录语义：
// - silent=false（默认）⇒ 绕行流量也进列表，带 Tunnel 标记（前端显示🔒）
// - silent=true ⇒ 完全不留痕
//
// ⚠ 绕行没有 HTTP 内容：只有 CONNECT 元信息。StatusCode 用 0，
// 前端靠 Tunnel 字段显示「未解密」而不是拿 0 当错误。
func (s *Server) openBypassFlow(clientAddr, host, sni string, proto ...string) *Flow {
	return s.openBypassFlowWithStatus(clientAddr, host, sni, "未解密（绕行）", proto...)
}

// openBypassFlowWithStatus 允许绕行分支自定义状态文案（例如自动绕行与手动配置绕行区分展示），
// 且不写入 Error 字段，避免在会话列表中被标红为异常。
func (s *Server) openBypassFlowWithStatus(clientAddr, host, sni, statusText string, proto ...string) *Flow {
	opt := tunnelOpt{}
	if len(proto) > 0 {
		opt.proxyProto = proto[0]
	}
	return s.openBypassFlowWithStatusOpt(clientAddr, host, sni, statusText, opt)
}

func (s *Server) openBypassFlowWithStatusOpt(clientAddr, host, sni, statusText string, opt tunnelOpt) *Flow {
	if s.SSLSilentBypass() {
		return nil
	}
	if statusText == "" {
		statusText = "未解密（绕行）"
	}
	return s.openTunnelFlowOpt(clientAddr, host, sni, statusText, "", opt)
}

// openFailFlow 为一条「qing 想抓但没抓成」的隧道建一条会话记录并上屏。
//
// 与 openBypassFlow 的分工：前者对应用户主动配置的绕行（可由 silent 开关隐藏），
// 这个是 **qing 自己失败**（签发叶子证书失败、TLS 握手失败…）。
// 失败**不看 SSLSilentBypass** —— 用户必须看见「为什么这条没内容」，
// 否则只会以为是网络问题（诊断文档问题⑤：手机 OSS PUT 上传失败却在列表里什么都没有）。
func (s *Server) openFailFlow(clientAddr, host, sni, reason string, proto ...string) *Flow {
	opt := tunnelOpt{}
	if len(proto) > 0 {
		opt.proxyProto = proto[0]
	}
	return s.openFailFlowOpt(clientAddr, host, sni, reason, opt)
}

func (s *Server) openFailFlowOpt(clientAddr, host, sni, reason string, opt tunnelOpt) *Flow {
	return s.openTunnelFlowOpt(clientAddr, host, sni, reason, reason, opt)
}

// openTunnelFlow 是上面两个入口的公共实现：一条**没有 HTTP 内容**的隧道会话。
//
// ⚠ 绕行/失败都没有 HTTP 内容：只有 CONNECT 元信息。StatusCode 用 0，
// 前端靠 Tunnel 字段显示「未解密」而不是拿 0 当错误；具体原因写 StatusText/Error。
func (s *Server) openTunnelFlow(clientAddr, host, sni, statusText, errMsg string, proto ...string) *Flow {
	opt := tunnelOpt{}
	if len(proto) > 0 {
		opt.proxyProto = proto[0]
	}
	return s.openTunnelFlowOpt(clientAddr, host, sni, statusText, errMsg, opt)
}

func (s *Server) openTunnelFlowOpt(clientAddr, host, sni, statusText, errMsg string, opt tunnelOpt) *Flow {
	proxyProto := "https"
	if strings.TrimSpace(opt.proxyProto) != "" {
		proxyProto = opt.proxyProto
	}
	hostOnly := host
	port := 443
	if h, p, err := net.SplitHostPort(host); err == nil {
		hostOnly = h
		if v, cerr := strconv.Atoi(p); cerr == nil {
			port = v
		}
	}
	scheme := "https"
	if port == 80 {
		scheme = "http"
	}
	// sni 比 host 更准（CDN 场景 CONNECT 目标是 IP），有就用它做展示名
	display := hostOnly
	if sni != "" {
		display = sni
	}
	f := &Flow{
		ID:         s.nextID(),
		Method:     "CONNECT",
		Scheme:     scheme,
		Host:       hostOnly,
		Path:       "/",
		URL:        scheme + "://" + display + "/",
		StatusCode: 0,
		StatusText: statusText,
		Time:       time.Now(),
		Protocol:   "TLS",
		ClientAddr: clientAddr,
		ProxyProto: proxyProto,
		Source:     "qing",
		Tunnel:     true,
		// ServerIP 留空：隧道会话没有真正解析出上游 IP（未解密 / 握手中断），
		// 早先这里填的是 hostOnly ⇒ 列表「服务器IP」列把**域名**当成 IP 显示。
		// 界面按「没有 IP」渲染成 "-"（见 index.html 的 serverIP 列）。
		ServerPort: port,
		StreamID:   1,
		ConnID:     s.connIDFor(clientAddr),
		ReqStartMs: time.Now().UnixMilli(),
	}
	if errMsg != "" {
		// 用 Error 而不是 Notes：Notes 的语义是「转发完好、只是记录/改写打了折扣」，
		// 而这里是**没抓成** —— 用 Error 界面上才是红点，详情里也带原因。
		f.Error = errMsg
	}
	f.setClientWithLocalApp(clientAddr, opt.pkg, opt.localApp)
	s.publish(f)
	return f
}

// publishNoRequestTunnel 在「TLS 建连成功但客户端没发 HTTP 请求」时补一条隧道行。
// 这样「到了 qing、但没内容」的连接也有行 + 原因，不再完全不可见。
func (s *Server) publishNoRequestTunnel(clientAddr, host, sni, reason string, proto ...string) {
	s.openTunnelFlow(clientAddr, host, sni, "未发出 HTTP 请求", reason, proto...)
}

func (s *Server) publishNoRequestTunnelOpt(clientAddr, host, sni, reason string, opt tunnelOpt) {
	s.openTunnelFlowOpt(clientAddr, host, sni, "未发出 HTTP 请求", reason, opt)
}

// closeBypassFlow 在绕行隧道结束时回填字节与时长。
func (s *Server) closeBypassFlow(f *Flow, up, down int64, d time.Duration, errMsg string) {
	if f == nil {
		return
	}
	// 复用 publish 的「同 ID 原地更新」：只改字段再 publish 一次即可，
	// 不要另造广播路径（publish 里已含自动高亮接力、内存核算、SSE 下发）。
	s.mu.Lock()
	cur, ok := s.flowIdx[f.ID]
	if !ok {
		// 会话已被上限淘汰：静默忽略（与 OnTunnelClose 同款防御）
		s.mu.Unlock()
		return
	}
	cur.ReqSize = int(up)
	cur.RespSize = int(down)
	cur.TotalSize = int(up + down)
	cur.DurationMs = d.Milliseconds()
	cur.RespEndMs = time.Now().UnixMilli()
	if errMsg != "" {
		cur.Error = errMsg
	}
	s.mu.Unlock()

	s.publish(cur)
}

// blindTunnelWithPrefix 建一条盲转发隧道（不解密、原样搬运字节）。
//
// failReason 非空 ⇒ 这条是 **qing 抓不成**（签发叶子证书失败 / TLS 握手失败…），
// 会话行按该原因标注，且**不受 SSLSilentBypass 影响**（失败必须可见）；
// 为空 ⇒ 用户配置的绕行，按 openBypassFlow 的 silent 语义走。
//
// silent：网关「绕行」传 true —— 语义是「不对其进行抓包」，
// 连「未解密（绕行）」那条隧道行都不留（用户实测 icloud 绕行后仍满屏 CONNECT 行）。
// 它与 SSLSilentBypass 解耦：后者是全局开关，网关绕行按规则逐条决定。
func (s *Server) blindTunnelWithPrefix(clientConn net.Conn, host, sni string, prefix []byte, failReason string, silent bool, opts ...tunnelOpt) {
	opt := tunnelOpt{}
	if len(opts) > 0 {
		opt = opts[0]
	}
	if opt.clientAddr == "" {
		opt.clientAddr = remoteAddrString(clientConn)
	}
	target := targetHostPort(host, 443)
	upstream, err := s.dialBranch(opt, target)
	if err != nil {
		if silent {
			// 网关绕行语义是彻底不抓包、不留痕：拨号失败同样不上屏、不计入未捕获计数。
			diagLog("BRANCH-1a-FAIL", "gateway-bypass-dial-fail host=%s sni=%q err=%v", host, sni, err)
			return
		}
		// 连不上上游也要在列表里留一行 + 原因（用户 定板：
		// 「拨号失败」属于必须可见的 100% 场景，不能只加未捕获计数）。
		clientAddr := ""
		if ra := clientConn.RemoteAddr(); ra != nil {
			clientAddr = ra.String()
		}
		s.openFailFlowOpt(clientAddr, host, sni, "上游拨号失败："+err.Error(), opt)
		NoteUncaptured("UPSTREAM-DIAL-FAIL", "host=%s err=%v", host, err)
		return
	}
	enableTCPNoDelay(clientConn)
	enableTCPNoDelay(upstream)
	// 默认记录绕行流量；当 silent=true 时 openBypassFlow 返回 nil 跳过记录。
	// ⚠ 必须在**拨号成功之后**建记录：连不上上游的隧道没有意义，记了只会脏列表。
	bypassStart := time.Now()
	clientAddr := ""
	if ra := clientConn.RemoteAddr(); ra != nil {
		clientAddr = ra.String()
	}
	var bypassFlow *Flow
	switch {
	case silent:
		// 网关绕行：不抓包，也不留痕
	case failReason != "":
		bypassFlow = s.openFailFlowOpt(clientAddr, host, sni, failReason, opt)
	case opt.bypassStatus != "":
		bypassFlow = s.openBypassFlowWithStatusOpt(clientAddr, host, sni, opt.bypassStatus, opt)
	default:
		bypassFlow = s.openBypassFlowWithStatusOpt(clientAddr, host, sni, "未解密（绕行）", opt)
	}
	if bypassFlow == nil && !silent {
		// 没有会话行（SSLSilentBypass 静音）⇒ 用户在列表里看不到这条，计入徽标。
		// 注意：会产生隧道行的路径不计数 —— 那些用户能看见、能点开，不属于「抓不到」。
		NoteUncaptured("SILENT-BYPASS", "host=%s sni=%q silent=on", host, sni)
	}
	// 包一层计数：只统计「写出去」的字节。
	// 修：原先用 countingConn（Read/Write 都加），两个方向各包一层后
	// 每条会话的 up/down 都变成总流量（双向重复计数），列表里的上下行大小是错的。
	upCount := &countingWriter{w: upstream}
	downCount := &countingWriter{w: clientConn}
	if len(prefix) > 0 {
		if _, werr := upstream.Write(prefix); werr != nil {
			_ = upstream.Close()
			return
		}
		upCount.n += int64(len(prefix))
	}
	// 并发嗅探时已经从上游读走的 banner：这条分支复用了预建连接，字节不会再从 socket 来，
	// 必须原样补写给客户端（否则客户端永远等不到服务端问候）。
	if len(opt.banner) > 0 {
		if _, werr := downCount.Write(opt.banner); werr != nil {
			_ = upstream.Close()
			return
		}
	}

	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			// 两端都关，让另一方向阻塞中的 Read 立即返回
			_ = upstream.Close()
			_ = clientConn.Close()
		})
	}

	//
	// 原实现在任一方向 io.Copy 返回时立刻 closeBoth，把另一条方向一起掐断。
	// 而 HTTP 客户端发完请求常会 shutdown(SHUT_WR)（下载器 / curl -T / 部分 SDK），
	// 于是「客户端→服务器」先 EOF，正在下载的「服务器→客户端」被连带关闭 ——
	// 大文件下载在中途被腰斩。
	var wg sync.WaitGroup
	wg.Add(2)
	upDone := make(chan struct{})
	go func() {
		defer wg.Done()
		defer close(upDone)
		bufPtr := blindTunnelBufPool.Get().(*[]byte)
		defer blindTunnelBufPool.Put(bufPtr)
		n, cerr := io.CopyBuffer(upCount, clientConn, *bufPtr) // 上行 = 客户端→服务器
		diagLog("BLIND-UP", "client->server 结束 bytes=%d err=%v", n, cerr)
		// 客户端不再发数据：给上游发 FIN，但保留读方向继续收响应
		ok := halfCloseWrite(upstream)
		diagLog("BLIND-UP", "halfCloseWrite(upstream)=%v", ok)
		if !ok {
			closeBoth()
		}
	}()
	go func() {
		defer wg.Done()
		bufPtr := blindTunnelBufPool.Get().(*[]byte)
		defer blindTunnelBufPool.Put(bufPtr)
		n, cerr := io.CopyBuffer(downCount, upstream, *bufPtr) // 下行 = 服务器→客户端
		diagLog("BLIND-DOWN", "server->client 结束 bytes=%d err=%v", n, cerr)
		// 上游响应结束：同样只半关闭客户端方向
		ok := halfCloseWrite(clientConn)
		diagLog("BLIND-DOWN", "halfCloseWrite(client)=%v", ok)
		if !ok {
			closeBoth()
		}
		<-upDone
		diagLog("BLIND-DOWN", "两个方向都结束，关闭两端")
		closeBoth() // 两个方向都真的结束了，才彻底关闭
	}()
	wg.Wait() // 两个方向都退出后才返回，杜绝 goroutine 泄漏

	// ：回填字节与时长（bypassFlow 为 nil 时 closeBypassFlow 直接返回）。
	// 上行 = 客户端→服务器；下行 = 服务器→客户端（只统计写出去的字节）。
	s.closeBypassFlow(bypassFlow, upCount.n, downCount.n, time.Since(bypassStart), "")
}
