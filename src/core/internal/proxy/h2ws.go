package proxy

// RFC 8441：HTTP/2 上的 WebSocket（扩展 CONNECT）。
//
// 现状：Go 1.24+ 默认关闭
// SETTINGS_ENABLE_CONNECT_PROTOCOL，本项目改用 golang.org/x/net/http2 并通过
// h2xconnect.go 的 go:linkname 打开（构建必须带 -tags http2legacy，见该文件）。
//
// 客户端腿完整接住 h2 扩展 CONNECT（应答 200，之后该 stream 就是 WS 字节流）；
// 上游腿桥接成标准 h1 WebSocket 升级（GET + Upgrade: websocket → 101）。
// 两者对浏览器等价，且任何支持 h1 WS 的源站都能用；帧字节原样转发，
// 现有 wsRelay 的消息解析/挂起/改写全部复用。
//
// ：握手请求不再绕过策略链 —— 与 h1 各路径共用同一条流水线：
// 网关 L7 → 请求重写（含重定向/替换/修改三阶段）→ A13 复判 → 断点 → 脚本 → 镜像 →
// MapLocal → 转发 → 响应重写。断点只作用于**握手请求**（WS 帧沿用 wsSession 的能力）。
//
// 不使用 Sec-WebSocket-Key/Accept（RFC 8441 §5 明确取消）；只透传
// Sec-WebSocket-Protocol / Extensions / Origin / Cookie 等业务头。

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// flushWriter 每次写后 Flush，让 h2 DATA 帧立刻到达浏览器。
type flushWriter struct {
	w  io.Writer
	rc *http.ResponseController
}

func (f *flushWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if f.rc != nil {
		_ = f.rc.Flush()
	}
	return n, err
}

func isH2WebSocketRequest(r *http.Request) bool {
	if r == nil || r.Method != http.MethodConnect {
		return false
	}
	return strings.EqualFold(r.Header.Get(":protocol"), "websocket") ||
		strings.EqualFold(r.Header.Get("Protocol"), "websocket")
}

// h2wsSkipHeader 判断某个请求头是否不该转发给上游的 h1 握手。
//
// 除了 h2 伪头，还要去掉逐跳头与 WS 自己的握手头（由我们重新生成）。
func h2wsSkipHeader(lk string) bool {
	switch lk {
	case "host", "connection", "upgrade", "sec-websocket-key", "sec-websocket-accept",
		"sec-websocket-version", "content-length", "transfer-encoding", "te", "trailer",
		"keep-alive", "proxy-connection", "proxy-authorization", "proxy-authenticate",
		// 客户端自报的安卓包名：只用于展示，绝不能转发给第三方源站。
		"x-qing-app-package":
		return true
	}
	return strings.HasPrefix(lk, ":")
}

// handleH2WebSocket 接住 h2 扩展 CONNECT，并把它桥接成上游 h1 WebSocket。
func (s *Server) handleH2WebSocket(w http.ResponseWriter, r *http.Request, connHost, pkg, clientAddr string, opt tunnelOpt) {
	start := time.Now()

	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = connHost
	}
	hostOnly := stripPort(host)
	scheme := "https"
	if strings.EqualFold(r.URL.Scheme, "http") {
		scheme = "http"
	}

	// A13 拦截名单 / 网关 L4：必须在拨号之前（否则 WS 成了绕过拦截的后门）。
	if blocked, why := s.ShouldBlockHostForClient(hostOnly, opt.localApp, pkg); blocked {
		s.publishGateBlock(gateBlock{
			Method: http.MethodConnect, Scheme: scheme, Host: hostOnly, Path: r.URL.Path,
			URL: scheme + "://" + host + r.URL.RequestURI(), ClientAddr: clientAddr,
			Package: pkg, LocalApp: opt.localApp, Protocol: "HTTP/2", ProxyProto: opt.proto("https"), Reason: why,
		})
		http.Error(w, "blocked by qing: "+why, http.StatusForbidden)
		return
	}
	if gw := s.GatewayL4DecisionForClient(hostOnly, opt.localApp, pkg); gw.Block {
		reason := "网关屏蔽（L4）" // i18n-ignore: internal gateway block reason
		if gw.EntryName != "" {
			reason = "网关屏蔽（L4）：" + gw.EntryName // i18n-ignore: internal gateway block reason
		}
		if gw.ShowInList {
			s.publishGateBlock(gateBlock{
				Method: http.MethodConnect, Scheme: scheme, Host: hostOnly, Path: r.URL.Path,
				URL: scheme + "://" + host + r.URL.RequestURI(), ClientAddr: clientAddr,
				Package: pkg, LocalApp: opt.localApp, Protocol: "HTTP/2", ProxyProto: opt.proto("https"), Reason: reason,
			})
		}
		http.Error(w, "blocked by qing: gateway", http.StatusForbidden)
		return
	}

	f := &Flow{
		// Method 记 GET（与 h1 的 WS 会话一致）：线上是扩展 CONNECT，但用户在列表里
		// 看到的是「一个 WebSocket 请求」，按 GET 过滤两边都能命中。
		ID: s.nextID(), Method: http.MethodGet, Scheme: scheme, Host: hostOnly, Path: r.URL.Path,
		URL: scheme + "://" + hostForURL(host) + r.URL.RequestURI(), ReqHeaders: headersToSlice(r.Header),
		ClientModel: clientModelFromUA(r.Header.Get("User-Agent")),
		Time:        start, Protocol: "HTTP/2", ProxyProto: opt.proto("https"), Source: "qing",
	}
	f.setClientWithLocalApp(clientAddr, pkg, opt.localApp)
	f.ConnID = s.connIDFor(clientAddr)
	f.StreamID = s.nextStreamID(clientAddr, r.Proto)

	// 网关 L7：按**原始请求**判定（安全边界不看重写后的 URL）。
	// 挂起时等这条流结束（客户端取消或断开）。
	switch s.gatewayL7Gate(f, r, func() { <-r.Context().Done() }) {
	case gwGateBlocked:
		http.Error(w, "blocked by qing: gateway", http.StatusForbidden)
		return
	case gwGateSuspended:
		return
	}

	s.publishStarted(f)
	defer s.finishPending(f)

	// 握手请求没有正文（200 之后这个 stream 才是字节流）。
	// 为了与 h1 共用同一条策略链，这里传一个空 body：头 / URL / 重定向 / 断点 / 脚本
	// 都能生效；正文类规则作用在空串上，等价于不命中。
	empty := []byte{}
	if s.applyRequestRules(f, r, &empty) {
		f.StatusCode = http.StatusForbidden
		f.Error = "被拦截：网关（L7）"
		http.Error(w, "blocked by qing: gateway", http.StatusForbidden)
		s.publish(f)
		return
	}
	if !s.awaitRequestBreakpoint(f, r, &empty, true) {
		f.Error = "断点中止"
		// 中止 = 断开连接（模拟网络中断）。**不设 StatusCode** —— 服务端没回任何东西，
		// 列表里状态码留空、由前端显示灰色「—」（不能落 statusClass(0) 的绿色）。
		s.publish(f)
		panic(http.ErrAbortHandler)
	}
	// 脚本可改 method / URL / 头；镜像会在 f.URL 上改向。
	s.ApplyScriptRequest(f, r, empty, true)
	mirrorT := s.ApplyMirror(f, empty)

	// 目标以「重写之后的 URL」为准（规则/脚本可能把它改到别的域名）。
	targetURL, uerr := url.Parse(f.URL)
	if uerr != nil || targetURL.Host == "" {
		f.StatusCode = http.StatusBadGateway
		f.Error = "目标 URL 无效：" + f.URL
		http.Error(w, "bad gateway: invalid target url", http.StatusBadGateway)
		s.publish(f)
		return
	}
	urlHost := stripPort(targetURL.Host)
	urlPath := targetURL.Path
	if urlPath == "" {
		urlPath = "/"
	}

	// A13：按**最终要连的 host** 判 —— 必须放在断点/脚本之后（脚本能把 URL 改到
	// 被拦截的域名，h1 各路径同样是在这条链的末尾才判）。
	if blocked, why := s.ShouldBlockHost(urlHost); blocked {
		diagLog("GATE-BLOCK", "h2ws host=%s reason=%s", urlHost, why)
		f.StatusCode = http.StatusForbidden
		f.Error = "被拦截：" + why
		f.markInterceptor("gate", "", "", HitDirRequest)
		w.Header().Set("X-Qing-Blocked", why)
		http.Error(w, "blocked by qing: "+why, http.StatusForbidden)
		s.publish(f)
		return
	}

	// 本地映射：文件映射在**扩展 CONNECT 流**上不能回 2xx ——
	// RFC 8441 §5 规定 2xx = 隧道已建立，客户端会立刻按 WS 帧解析，文件正文会被当成
	// 帧头（用户只会看到「Invalid WebSocket frame」，根本看不出是映射造成的）。
	// 因此回 404 + 说明头，并写进 Notes，行为可诊断。
	var mapDial string
	hostsHit := false
	if rule, ok := s.MapTargetFor(urlHost, urlPath); ok {
		if rule.IsFile {
			diagLog("MAP-LOCAL", "file-on-h2ws->404 host=%s path=%s", urlHost, urlPath)
			f.StatusCode = http.StatusNotFound
			f.StatusText = "本地文件映射无法用于 WebSocket"
			f.AddNote("命中本地文件映射，但 WebSocket 升级无法用文件响应；已回 404（h1 路径同样不会升级）")
			w.Header().Set("X-Qing-Map-Local", "websocket-unsupported")
			http.Error(w, "local file mapping cannot serve a websocket upgrade", http.StatusNotFound)
			s.publish(f)
			return
		}
		mapDial = mapDialTarget(rule, f.Scheme)
		if mapDial != "" {
			f.markInterceptor("mapLocal", "", rule.Pattern, HitDirRequest)
		}
	}
	// 设备 Hosts：优先级 Mirror > MapLocal > 设备 Hosts > 系统 DNS/hosts，命中时强制直连绕过二级代理。
	if mirrorT == nil && mapDial == "" {
		if dial, ok := s.HostsTargetFor(f.ClientIP, urlHost, hostsDefaultPort(f.URL, f.Scheme)); ok {
			diagLog("HOSTS", "dial->%s client=%s host=%s", dial, f.ClientIP, urlHost)
			mapDial = dial
			hostsHit = true
		}
	}
	tlsUpstream := !strings.EqualFold(targetURL.Scheme, "http")
	target := targetURL.Host
	// 镜像：ApplyMirror 只改 f.URL；Host 头与 SNI 的覆盖值
	// 在返回结构里，必须由调用方落地（h1/h2 都这么做）。丢掉它会让镜像服务器按 vhost
	// 路由到错站点、或用错证书名握手。
	hostHeader := targetURL.Host
	sniHost := stripPort(targetURL.Host)
	if mirrorT != nil {
		if mirrorT.HostHeader != "" {
			hostHeader = mirrorT.HostHeader
		}
		if mirrorT.SNI != "" {
			sniHost = mirrorT.SNI
		}
	}
	if _, _, err := net.SplitHostPort(target); err != nil {
		defPort := 443
		if !tlsUpstream {
			defPort = 80
		}
		target = net.JoinHostPort(strings.Trim(target, "[]"), strconv.Itoa(defPort))
	}
	if mapDial != "" {
		target = mapDial
	}
	reqPath := targetURL.RequestURI()
	if reqPath == "" {
		reqPath = "/"
	}

	var upstream net.Conn
	var err error
	if hostsHit {
		upstream, err = s.dialTargetTimeoutDirect(target)
	} else {
		upstream, err = s.dialTargetTimeout(target)
	}
	if err != nil {
		f.StatusCode = http.StatusBadGateway
		f.Error = "上游拨号失败：" + err.Error()
		http.Error(w, "bad gateway: upstream dial failed", http.StatusBadGateway)
		s.publish(f)
		return
	}
	defer upstream.Close()
	if tlsUpstream {
		s.mu.RLock()
		base := s.transport.TLSClientConfig
		s.mu.RUnlock()
		var cfg *tls.Config
		if base != nil {
			cfg = base.Clone()
		} else {
			cfg = &tls.Config{}
		}
		cfg.ServerName = sniHost
		cfg.NextProtos = []string{"http/1.1"} // 上游强制 h1，才能做 Upgrade
		tc := tls.Client(upstream, cfg)
		_ = tc.SetDeadline(time.Now().Add(10 * time.Second))
		if herr := tc.Handshake(); herr != nil {
			f.StatusCode = http.StatusBadGateway
			f.Error = "上游 TLS 握手失败：" + herr.Error()
			http.Error(w, "bad gateway: upstream TLS handshake failed", http.StatusBadGateway)
			s.publish(f)
			return
		}
		_ = tc.SetDeadline(time.Time{})
		upstream = tc
	}

	// 生成一个 h1 用的 Sec-WebSocket-Key（RFC 8441 不再使用它，但上游 h1 需要）。
	var rawKey [16]byte
	_, _ = rand.Read(rawKey[:])
	key := base64.StdEncoding.EncodeToString(rawKey[:])

	var reqBuf bytes.Buffer
	fmt.Fprintf(&reqBuf, "GET %s HTTP/1.1\r\n", reqPath)
	fmt.Fprintf(&reqBuf, "Host: %s\r\n", hostHeader)
	reqBuf.WriteString("Upgrade: websocket\r\nConnection: Upgrade\r\n")
	fmt.Fprintf(&reqBuf, "Sec-WebSocket-Key: %s\r\n", key)
	reqBuf.WriteString("Sec-WebSocket-Version: 13\r\n")
	for k, vs := range r.Header {
		if h2wsSkipHeader(strings.ToLower(k)) {
			continue
		}
		for _, v := range vs {
			fmt.Fprintf(&reqBuf, "%s: %s\r\n", k, v)
		}
	}
	reqBuf.WriteString("\r\n")
	// 握手写/读都要有上限：上游只 accept 不回应时，没有 deadline 会永久占住
	// h2 stream 与上游 fd，而客户端断开也解不开（这里没有监听 r.Context）。
	_ = upstream.SetDeadline(time.Now().Add(10 * time.Second))
	if _, werr := upstream.Write(reqBuf.Bytes()); werr != nil {
		f.StatusCode = http.StatusBadGateway
		f.Error = "上游写握手请求失败：" + werr.Error()
		http.Error(w, "bad gateway: upstream write failed", http.StatusBadGateway)
		s.publish(f)
		return
	}

	br := bufio.NewReader(upstream)
	resp, rerr := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if rerr != nil {
		f.StatusCode = http.StatusBadGateway
		f.Error = "上游读握手应答失败：" + rerr.Error()
		http.Error(w, "bad gateway: upstream websocket handshake failed", http.StatusBadGateway)
		s.publish(f)
		return
	}
	_ = upstream.SetDeadline(time.Time{})
	f.RespStartMs = time.Now().UnixMilli()
	// 响应头重写：与 h1 同一条链（这里是 101，没有正文）。
	// 先落状态码再跑规则 —— 否则按 `~s 101` 过滤的响应规则永远不命中（与 h2 普通路径同理）。
	f.StatusCode = resp.StatusCode
	f.StatusText = cleanStatusText(resp.StatusCode, resp.Status)
	// WS 协商头先存一份：「替换响应」规则是整体替换（会 delete 全部响应头），
	// 把 Sec-WebSocket-Protocol/Extensions 删掉会让客户端不启压缩/子协议，
	// 而上游按压缩发帧 ⇒ 帧解析错乱、连接用一会儿就断（relayWS 头部注释记过这个故障）。
	keepWSProto := resp.Header.Values("Sec-WebSocket-Protocol")
	keepWSExt := resp.Header.Values("Sec-WebSocket-Extensions")
	s.applyResponseRules(f, resp, nil)
	if len(keepWSProto) > 0 && len(resp.Header.Values("Sec-WebSocket-Protocol")) == 0 {
		resp.Header["Sec-Websocket-Protocol"] = keepWSProto
	}
	if len(keepWSExt) > 0 && len(resp.Header.Values("Sec-WebSocket-Extensions")) == 0 {
		resp.Header["Sec-Websocket-Extensions"] = keepWSExt
	}
	f.RespHeaders = headersToSlice(resp.Header)
	f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)

	if resp.StatusCode != http.StatusSwitchingProtocols {
		// 上游拒绝：状态码原样回给浏览器（401/403/404 对排查很重要），并留一条会话。
		f.StatusCode = resp.StatusCode
		f.StatusText = cleanStatusText(resp.StatusCode, resp.Status)
		f.Error = "上游 WebSocket 握手失败：" + resp.Status
		f.RespEndMs = time.Now().UnixMilli()
		for k, vs := range resp.Header {
			if h2wsSkipHeader(strings.ToLower(k)) || strings.EqualFold(k, "Content-Length") ||
				strings.EqualFold(k, "Transfer-Encoding") {
				continue
			}
			for _, v := range vs {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		s.publish(f)
		return
	}

	// 回 200（RFC 8441 §5.1），只带 WS 协商头；随后该 stream 变成字节流。
	for k, vs := range resp.Header {
		lk := strings.ToLower(k)
		if lk == "connection" || lk == "upgrade" || lk == "sec-websocket-accept" ||
			lk == "content-length" || lk == "transfer-encoding" {
			continue
		}
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	rc := http.NewResponseController(w)
	// h2 允许同一 stream 上同时读 request body 与写 response body；
	// 不打开的话标准库会在第一次写后拒绝继续读客户端帧。
	_ = rc.EnableFullDuplex()
	w.WriteHeader(http.StatusOK)
	_ = rc.Flush()

	setServerAddr(f, target, opt.portOr(443))
	applyConnServerIP(f, upstream)
	f.ReqStartMs = start.UnixMilli()
	f.StatusCode = 101
	f.StatusText = "Switching Protocols (RFC 8441)"
	f.WS = s.newWSSessionFor(f.ID)

	// 必须先挂 f.WS 再由 relayWS 统一 publish(cloneFlow(f))，避免前端收到 101 后
	// 立即拉取 /api/flow/{id}/ws 偶发 404，也消除裸指针并发竞争。
	s.relayWS(&flushWriter{w: w, rc: rc}, r.Body, &bufferedConn{Conn: upstream, r: br},
		f, f.WS, start, "Switching Protocols", "", resp.Header, true)
}
