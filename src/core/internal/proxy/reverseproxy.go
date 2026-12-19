package proxy

// 反向代理（Reverse Proxy）规则引擎。
//
// # 它是什么（取证结论，别按名字想当然）
//
// 不是「把外部请求转发到本地服务」，也不是「把本地端口暴露出去」。真实语义是：
// qing 在本地起一个 listener，把**发往这个端口的流量转发到远程服务器**，并在过程中抓包。
// 使用者把代码里的 URL 从 https://test.com 改成 http://localhost:9001（远程设备改成 PC 的 LAN IP）。
//
// 解决的痛点：有些 App 的网络框架不支持配置系统代理 / 网络代理 —— 那种情况下
// 传统抓包手段完全够不着。反向代理让客户端「以为在访问本地」，实际被转发到远程。
// 附带好处：HTTPS 到本地 listener 这一段用的证书由 qing 根 CA 现签，
// 客户端只需信任 qing 根 CA（不需要为每个目标站点单独处理）。
//
// # 与网关（gateway.go）的区别
//
// 网关 ：对**已经过 MITM 代理**的流量做路由/屏蔽/放行/绕行的规则引擎，不改客户端 URL。
// 反向代理 ：另起 listener、改写客户端 URL，面向「不能设代理」的框架。
// 两者互不替代，配置也各自独立落盘。
//
// # 支持范围
//
// http ：本地明文 listener → 远程 http 或 https
// https ：本地 TLS listener（证书用 qing 根 CA 现签）→ 远程 http 或 https
// ws ：本地 listener 收到 Upgrade 后按原始 TCP 双向转发（不解析帧、不逐条记录消息），
// 只记录一条带 101 的会话与上下行字节数 —— 与 qing 现有 CONNECT 隧道的记法一致。
//
// # 默认必须是「关」
//
// 与网关/断点同策略：新功能、老机器上没有 reverse_proxy.json，默认开会凭空多出监听端口。

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"qing/core/internal/sysnet"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// ---- 枚举：监听协议 ----

const (
	RPProtoHTTP  = "http"
	RPProtoHTTPS = "https"
	RPProtoWS    = "ws"
)

// ReverseProxyRule 是一条反向代理规则。
//
// ListenPort 为 0 表示「启动时自动挑一个空闲端口」，实际端口在 RuntimePort 里回报
// （不落盘，只用于界面显示）。
type ReverseProxyRule struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Enabled      bool   `json:"enabled"`
	ListenPort   int    `json:"listenPort"`
	Remote       string `json:"remote"`   // host 或 host:port，可带 scheme
	Protocol     string `json:"protocol"` // http | https | ws
	PreserveHost bool   `json:"preserveHost"`
	RuntimePort  int    `json:"runtimePort,omitempty"` // 只读：实际监听端口
	RuntimeErr   string `json:"runtimeErr,omitempty"`  // 只读：启动失败原因
}

// ReverseProxyConfig 是反向代理的全局配置（落盘 reverse_proxy.json）。
type ReverseProxyConfig struct {
	Enabled bool               `json:"enabled"`
	Rules   []ReverseProxyRule `json:"rules"`
}

// rpListener 是一条规则对应的运行时监听。
type rpListener struct {
	ruleID   string
	port     int
	ln       net.Listener
	srv      *http.Server
	rawClose io.Closer
}

// reverseProxyState 是运行时监听表，由 Server.rpMu 保护。
type reverseProxyState struct {
	listeners map[string]*rpListener // ruleID -> listener
}

var rpSeq atomic.Uint64

// SetReverseProxyFilePathForTest 仅供测试：固定反向代理配置的落盘路径。
func (s *Server) SetReverseProxyFilePathForTest(path string) { s.rpPathOverride.Store(path) }

func (s *Server) reverseProxyFilePath() string {
	if v, ok := s.rpPathOverride.Load().(string); ok && v != "" {
		return v
	}
	if s.certMgr == nil {
		return "reverse_proxy.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "reverse_proxy.json"
	}
	return filepath.Join(dir, "reverse_proxy.json")
}

// ReverseProxyConfig 返回当前配置快照（永不返回 nil），并合入运行时端口。
func (s *Server) ReverseProxyConfig() *ReverseProxyConfig {
	v, _ := s.rpStore.Load().(*ReverseProxyConfig)
	if v == nil {
		v = &ReverseProxyConfig{Rules: []ReverseProxyRule{}}
	}
	out := &ReverseProxyConfig{Enabled: v.Enabled, Rules: make([]ReverseProxyRule, len(v.Rules))}
	copy(out.Rules, v.Rules)
	s.rpMu.Lock()
	for i := range out.Rules {
		if ln, ok := s.rp.listeners[out.Rules[i].ID]; ok && ln != nil {
			out.Rules[i].RuntimePort = ln.port
			out.Rules[i].RuntimeErr = ""
		}
	}
	s.rpMu.Unlock()
	return out
}

// ReverseProxyEnabled 返回总开关状态。未初始化时视为**关**（见文件头）。
func (s *Server) ReverseProxyEnabled() bool {
	v, _ := s.rpStore.Load().(*ReverseProxyConfig)
	return v != nil && v.Enabled
}

// SetReverseProxyConfig 更新配置：内存态 + 落盘 + 重建监听。
func (s *Server) SetReverseProxyConfig(c *ReverseProxyConfig) error {
	if c == nil {
		c = &ReverseProxyConfig{}
	}
	if c.Rules == nil {
		c.Rules = []ReverseProxyRule{}
	}
	for i := range c.Rules {
		r := &c.Rules[i]
		r.Name = strings.TrimSpace(r.Name)
		if r.Name == "" {
			r.Name = "未命名"
		}
		if r.ID == "" {
			r.ID = fmt.Sprintf("rp-%d-%d", time.Now().UnixNano(), rpSeq.Add(1))
		}
		r.Protocol = strings.ToLower(strings.TrimSpace(r.Protocol))
		switch r.Protocol {
		case "":
			r.Protocol = RPProtoHTTP
		case RPProtoHTTP, RPProtoHTTPS, RPProtoWS:
		default:
			return fmt.Errorf("规则 %q 的协议非法：%q（只能是 http / https / ws）", r.Name, r.Protocol)
		}
		r.Remote = strings.TrimSpace(r.Remote)
		if r.Remote == "" {
			return fmt.Errorf("规则 %q 缺少远程地址", r.Name)
		}
		if r.ListenPort < 0 || r.ListenPort > 65535 {
			return fmt.Errorf("规则 %q 的本地端口非法：%d", r.Name, r.ListenPort)
		}
	}
	s.rpStore.Store(c)
	s.persistReverseProxy(c)
	return s.rebuildReverseProxyListeners(c)
}

// LoadReverseProxyConfig 启动时载入。文件不存在 → 空配置 + 总开关关。
func (s *Server) LoadReverseProxyConfig() *ReverseProxyConfig {
	path := s.reverseProxyFilePath()
	data, err := os.ReadFile(path)
	if err != nil {
		c := &ReverseProxyConfig{Enabled: false, Rules: []ReverseProxyRule{}}
		s.rpStore.Store(c)
		return c
	}
	var c ReverseProxyConfig
	if err := json.Unmarshal(data, &c); err != nil {
		log.Printf("反向代理配置解析失败(%s): %v（按「无规则 + 关闭」处理）", path, err)
		c = ReverseProxyConfig{Enabled: false}
	}
	if c.Rules == nil {
		c.Rules = []ReverseProxyRule{}
	}
	s.rpStore.Store(&c)
	log.Printf("反向代理配置已载入：总开关=%v，规则 %d 条", c.Enabled, len(c.Rules))
	// （复核 P1#1）：只 Store 不重建 = 重启后规则在、监听没了。
	// 载入即按配置把监听拉起来，否则「持久化」只是把 JSON 写回磁盘而已。
	if c.Enabled {
		if err := s.rebuildReverseProxyListeners(&c); err != nil {
			log.Printf("反向代理监听重建失败（规则已载入，可在界面里改端口重试）: %v", err)
		}
	}
	return &c
}

func (s *Server) persistReverseProxy(c *ReverseProxyConfig) {
	saved := &ReverseProxyConfig{Enabled: c.Enabled, Rules: make([]ReverseProxyRule, len(c.Rules))}
	copy(saved.Rules, c.Rules)
	for i := range saved.Rules {
		saved.Rules[i].RuntimePort = 0
		saved.Rules[i].RuntimeErr = ""
	}
	data, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		log.Printf("反向代理配置序列化失败: %v", err)
		return
	}
	writeJSONAtomic(s.reverseProxyFilePath(), data)
}

// rebuildReverseProxyListeners 按新配置重建全部监听：
// 先全关（端口要释放干净，否则改端口时会撞自己），再按需全开。
func (s *Server) rebuildReverseProxyListeners(c *ReverseProxyConfig) error {
	s.stopAllReverseProxyListeners()
	if !c.Enabled {
		return nil
	}
	var errs []string
	for i := range c.Rules {
		r := c.Rules[i]
		if !r.Enabled {
			continue
		}
		if err := s.startReverseProxyListener(r); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", r.Name, err))
			for j := range c.Rules {
				if c.Rules[j].ID == r.ID {
					c.Rules[j].RuntimeErr = err.Error()
				}
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("部分反向代理规则启动失败：%s", strings.Join(errs, "；"))
	}
	return nil
}

// StopReverseProxy 关闭全部反向代理监听（**进程退出**时调用）。
//
// ⚠ （复核 P1#2 回归）：不要把它挂到「暂停抓包」上。
// 暂停/继续抓包是 MITM 代理的开关，与反向代理是**两套独立监听** ——
// 挂上去的结果是「用户点一次暂停，反代端口就没了，继续也不会回来」
// （StartBackground 不重建反代），配置却仍显示启用，功能静默失效。
// 所以 Stop（暂停）只关主监听；只有 Shutdown（退出）才调这里。
func (s *Server) StopReverseProxy() { s.stopAllReverseProxyListeners() }

func (s *Server) stopAllReverseProxyListeners() {
	s.rpMu.Lock()
	list := make([]*rpListener, 0, len(s.rp.listeners))
	for _, ln := range s.rp.listeners {
		list = append(list, ln)
	}
	s.rp.listeners = map[string]*rpListener{}
	s.rpMu.Unlock()
	for _, ln := range list {
		if ln.srv != nil {
			_ = ln.srv.Close()
		}
		if ln.rawClose != nil {
			_ = ln.rawClose.Close()
		}
		if ln.ln != nil {
			_ = ln.ln.Close()
		}
	}
}

// startReverseProxyListener 启动一条规则的监听。
func (s *Server) startReverseProxyListener(r ReverseProxyRule) error {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(r.ListenPort))
	ln, err := sysnet.ListenTCP(addr)
	if err != nil && r.ListenPort != 0 {
		// 指定端口被占用时不静默换端口 —— 用户明确指定了，换掉会让人找不到。
		return fmt.Errorf("监听 %s 失败（端口可能被占用）: %w", addr, err)
	}
	if err != nil {
		ln, err = sysnet.ListenTCP("127.0.0.1:0")
		if err != nil {
			return fmt.Errorf("监听失败: %w", err)
		}
	}
	actual := ln.Addr().(*net.TCPAddr).Port
	entry := &rpListener{ruleID: r.ID, port: actual, ln: ln}

	if r.Protocol == RPProtoWS {
		// rawClose 记下监听本身：WS 没有 http.Server 可 Close，靠关 listener
		// 让 Accept 返回错误、serveReverseProxyRaw 的循环自然退出。
		entry.rawClose = ln
		go s.serveReverseProxyRaw(ln, r)
	} else {
		srv := &http.Server{
			ReadHeaderTimeout: 30 * time.Second,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				s.serveReverseProxyHTTP(w, req, r)
			}),
		}
		entry.srv = srv
		if r.Protocol == RPProtoHTTPS {
			cert, cerr := s.reverseProxyCert()
			if cerr != nil {
				_ = ln.Close()
				return fmt.Errorf("签发本地证书失败: %w", cerr)
			}
			minVer := uint16(tls.VersionTLS12)
			if s.allowLegacyTLS.Load() {
				minVer = tls.VersionTLS10
			}
			tlsLn := tls.NewListener(ln, &tls.Config{
				Certificates: []tls.Certificate{*cert},
				MinVersion:   minVer,
			})
			entry.ln = tlsLn
			go func() {
				if serr := srv.Serve(tlsLn); serr != nil && serr != http.ErrServerClosed {
					log.Printf("反向代理(https) %s 监听退出: %v", r.Name, serr)
				}
			}()
		} else {
			go func() {
				if serr := srv.Serve(ln); serr != nil && serr != http.ErrServerClosed {
					log.Printf("反向代理(http) %s 监听退出: %v", r.Name, serr)
				}
			}()
		}
	}

	s.rpMu.Lock()
	if s.rp.listeners == nil {
		s.rp.listeners = map[string]*rpListener{}
	}
	s.rp.listeners[r.ID] = entry
	s.rpMu.Unlock()
	log.Printf("反向代理已启动：%s %s -> %s（本地端口 %d）", r.Protocol, r.Name, r.Remote, actual)
	return nil
}

// reverseProxyCert 用 qing 根 CA 现签一张给 localhost 用的服务器证书。
// 这样客户端只要信任 qing 根 CA，本地 https listener 就能被信任。
func (s *Server) reverseProxyCert() (*tls.Certificate, error) {
	if s.certMgr == nil {
		return nil, fmt.Errorf("证书管理器未初始化")
	}
	return s.certMgr.LeafCert("localhost")
}

// reverseProxyRemoteURL 把规则里的远程地址 + 客户端请求路径拼成真实目标 URL。
func reverseProxyRemoteURL(r ReverseProxyRule, req *http.Request) (*url.URL, error) {
	remote := strings.TrimSpace(r.Remote)
	if remote == "" {
		return nil, fmt.Errorf("远程地址为空")
	}
	scheme := "http"
	if strings.Contains(remote, "://") {
		if u, err := url.Parse(remote); err == nil && u.Host != "" {
			scheme = u.Scheme
			remote = u.Host
		}
	}
	if _, _, err := net.SplitHostPort(remote); err != nil {
		def := 80
		if scheme == "https" {
			def = 443
		}
		remote = net.JoinHostPort(remote, strconv.Itoa(def))
	}
	return &url.URL{
		Scheme:   scheme,
		Host:     remote,
		Path:     req.URL.Path,
		RawPath:  req.URL.RawPath,
		RawQuery: req.URL.RawQuery,
	}, nil
}

// serveReverseProxyHTTP 处理一次反向代理请求：转发 + 记录成一条会话。
func (s *Server) serveReverseProxyHTTP(w http.ResponseWriter, req *http.Request, rule ReverseProxyRule) {
	target, err := reverseProxyRemoteURL(rule, req)
	if err != nil {
		http.Error(w, "qing reverse proxy: "+err.Error(), http.StatusBadGateway)
		return
	}

	start := time.Now()
	f := &Flow{
		ID:         s.nextID(),
		Method:     req.Method,
		Scheme:     strings.ToLower(target.Scheme),
		Host:       target.Hostname(),
		Path:       req.URL.Path,
		URL:        target.String(),
		Time:       start,
		Protocol:   protoLabel(req.Proto),
		ProxyProto: "reverse",
		Source:     "qing",
		ReqHeaders: headersToSlice(req.Header),
	}
	f.ClientAddr = req.RemoteAddr
	setServerAddr(f, target.Host, defaultPortForScheme(target.Scheme))
	f.ReqStartMs = start.UnixMilli()

	s.publishStarted(f)
	defer s.finishPending(f)

	// 请求体：整读（反向代理的请求体通常很小），完整转发。
	var bodyBytes []byte
	if req.Body != nil {
		bodyBytes, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}
	if len(bodyBytes) > 0 {
		limit := int64(s.maxBodyCapture)
		preview := bodyBytes
		if int64(len(preview)) > limit {
			preview = preview[:limit]
		}
		f.ReqBody = decodeContent(preview, req.Header.Get("Content-Encoding"))
		f.ReqBodyRawB64 = base64.StdEncoding.EncodeToString(bodyBytes)
		f.ReqBodyKept = int64(len(preview))
		f.ReqBodySize = len(bodyBytes)
		f.ReqSize = len(bodyBytes)
	}

	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}
	outReq, rerr := http.NewRequest(req.Method, target.String(), bodyReader)
	if rerr != nil {
		f.Error = rerr.Error()
		s.publish(f)
		http.Error(w, "qing reverse proxy: "+rerr.Error(), http.StatusBadGateway)
		return
	}
	outReq.Header = cloneHeader(req.Header)
	sanitizeRequestHeaders(outReq.Header, isWebSocketRequest(req.Header.Get))
	if rule.PreserveHost {
		outReq.Host = req.Host
	} else {
		outReq.Host = target.Host
	}
	outReq.Header.Del(appPackageHeader)
	if len(bodyBytes) > 0 {
		outReq.ContentLength = int64(len(bodyBytes))
	}

	ipt := &fetchTrace{}
	outReq = outReq.WithContext(ipt.withTrace(outReq.Context()))
	tracedCtx, getRespOrder := withRespOrderTrace(outReq.Context())
	outReq = outReq.WithContext(tracedCtx)

	resp, derr := s.roundTrip(s.throttleTransportFor(s.transport, f, f.Host), outReq, f)
	if derr != nil {
		ipt.apply(f)
		f.Error = derr.Error()
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		http.Error(w, "qing reverse proxy: "+derr.Error(), http.StatusBadGateway)
		return
	}
	ipt.apply(f)
	f.RespStartMs = time.Now().UnixMilli()
	// WebSocket 升级（http/https 反向代理规则同样支持完整 WS 帧解析）
	if resp.StatusCode == http.StatusSwitchingProtocols && isWebSocketRequest(req.Header.Get) {
		if order := getRespOrder(); len(order) > 0 {
			f.RespHeaders = headersToSliceOrdered(resp.Header, order)
		} else {
			f.RespHeaders = headersToSlice(resp.Header)
		}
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
					accept = wsAcceptKey(req.Header.Get("Sec-WebSocket-Key"))
				}
				s.relayWS(brw, brw.Reader, serverRW, f, f.WS, start,
					strings.TrimPrefix(resp.Status, "101 "), accept, resp.Header)
				return
			}
			f.Error = herr.Error()
		}
		_ = resp.Body.Close()
		s.publish(f)
		http.Error(w, "qing reverse proxy: websocket upgrade failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	s.stripAltSvcIfEnabled(resp.Header)
	f.StatusCode = resp.StatusCode
	f.StatusText = cleanStatusText(resp.StatusCode, resp.Status)
	f.RespHeaders = headersToSlice(resp.Header)
	f.RespContentType = resp.Header.Get("Content-Type")

	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)

	limit := int64(s.maxBodyCapture)
	captured := make([]byte, 0, 4096)
	buf := make([]byte, 32*1024)
	var total int64
	for {
		n, rerr2 := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				break
			}
			if int64(len(captured)) < limit {
				room := limit - int64(len(captured))
				if int64(n) < room {
					room = int64(n)
				}
				captured = append(captured, buf[:room]...)
			}
			total += int64(n)
		}
		if rerr2 != nil {
			break
		}
	}
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}

	if len(captured) > 0 {
		f.RespBody = decodeContent(captured, contentEncodingOf(resp.Header))
		f.RespBodyKept = int64(len(captured))
	}
	f.RespSize = int(total)
	f.RespTruncated = total > int64(len(captured))
	f.DurationMs = time.Since(start).Milliseconds()
	s.publish(f)
}

// serveReverseProxyRaw 处理 WebSocket 规则：原始 TCP 双向转发 + 记录一条会话。
//
// 刻意不解析帧：qing 现有 ws 解析依赖 MITM 的握手上下文，反向代理这边没有；
// 按原始字节转发是「能用且不骗人」的做法（不假装记录了消息内容）。
func (s *Server) serveReverseProxyRaw(ln net.Listener, rule ReverseProxyRule) {
	for {
		client, err := ln.Accept()
		if err != nil {
			return
		}
		go s.handleReverseProxyRawConn(client, rule)
	}
}

// wsBufferedConn 把 bufio.Reader 与底层 net.Conn 合为 io.ReadWriteCloser，
// 确保读取 101 响应头后已预读进缓冲区的首帧字节不会丢失。
type wsBufferedConn struct {
	r *bufio.Reader
	c net.Conn
}

func (b *wsBufferedConn) Read(p []byte) (int, error)  { return b.r.Read(p) }
func (b *wsBufferedConn) Write(p []byte) (int, error) { return b.c.Write(p) }
func (b *wsBufferedConn) Close() error                { return b.c.Close() }

func (s *Server) handleReverseProxyRawConn(client net.Conn, rule ReverseProxyRule) {
	defer client.Close()

	br := bufio.NewReader(client)
	req, err := http.ReadRequest(br)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "too large") {
			_, _ = client.Write([]byte("HTTP/1.1 431 Request Header Fields Too Large\r\nConnection: close\r\n\r\n"))
		}
		return
	}

	remote := strings.TrimSpace(rule.Remote)
	scheme := "http"
	if strings.Contains(remote, "://") {
		if u, perr := url.Parse(remote); perr == nil && u.Host != "" {
			scheme = strings.ToLower(u.Scheme)
			if scheme == "ws" {
				scheme = "http"
			} else if scheme == "wss" {
				scheme = "https"
			}
			remote = u.Host
		}
	}
	if _, _, serr := net.SplitHostPort(remote); serr != nil {
		def := 80
		if scheme == "https" {
			def = 443
		}
		remote = net.JoinHostPort(remote, strconv.Itoa(def))
	}

	start := time.Now()
	hostOnly, _, _ := net.SplitHostPort(remote)
	if hostOnly == "" {
		hostOnly = remote
	}
	path := req.URL.RequestURI()
	if path == "" {
		path = "/"
	}
	f := &Flow{
		ID:         s.nextID(),
		Method:     req.Method,
		Scheme:     scheme,
		Host:       hostOnly,
		Path:       req.URL.Path,
		URL:        scheme + "://" + remote + path,
		Time:       start,
		Protocol:   protoLabel(req.Proto),
		ProxyProto: "reverse",
		Source:     "qing",
		ReqHeaders: headersToSlice(req.Header),
	}
	f.ClientAddr = client.RemoteAddr().String()
	setServerAddr(f, remote, defaultPortForScheme(scheme))
	f.ReqStartMs = start.UnixMilli()
	s.publishStarted(f)
	defer s.finishPending(f)

	var upstream net.Conn
	var derr error
	if scheme == "https" {
		minVer := uint16(tls.VersionTLS12)
		if s.allowLegacyTLS.Load() {
			minVer = tls.VersionTLS10
		}
		tlsCfg := &tls.Config{
			MinVersion:         minVer,
			ServerName:         hostOnly,
			InsecureSkipVerify: s.UpstreamTLS().Insecure,
		}
		if hc := s.clientCertForHost(hostOnly, remote); hc != nil {
			tlsCfg.Certificates = []tls.Certificate{*hc}
		}
		upstream, derr = tls.Dial("tcp", remote, tlsCfg)
	} else {
		upstream, derr = net.DialTimeout("tcp", remote, 15*time.Second)
	}
	if derr != nil {
		f.Error = derr.Error()
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		_, _ = client.Write([]byte("HTTP/1.1 502 Bad Gateway\r\nConnection: close\r\nContent-Length: 0\r\n\r\n"))
		return
	}
	defer upstream.Close()
	applyConnServerIP(f, upstream)

	if !rule.PreserveHost {
		req.Host = remote
	}
	if werr := req.Write(upstream); werr != nil {
		f.Error = werr.Error()
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	}

	upBr := bufio.NewReader(upstream)
	resp, rerr := http.ReadResponse(upBr, req)
	if rerr != nil {
		f.Error = rerr.Error()
		f.DurationMs = time.Since(start).Milliseconds()
		s.publish(f)
		return
	}

	f.RespStartMs = time.Now().UnixMilli()
	f.StatusCode = resp.StatusCode
	f.StatusText = cleanStatusText(resp.StatusCode, resp.Status)
	f.RespHeaders = headersToSlice(resp.Header)
	f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)
	f.RespContentType = resp.Header.Get("Content-Type")

	// 101 升级成功：直接接入 relayWS，完整支持帧解析 / 消息列表 / permessage-deflate / 挂起改写！
	if resp.StatusCode == http.StatusSwitchingProtocols {
		f.WS = s.newWSSessionFor(f.ID)
		accept := resp.Header.Get("Sec-WebSocket-Accept")
		if accept == "" && req.Header.Get("Sec-WebSocket-Key") != "" {
			accept = wsAcceptKey(req.Header.Get("Sec-WebSocket-Key"))
		}
		s.relayWS(client, br, &wsBufferedConn{r: upBr, c: upstream}, f, f.WS, start,
			strings.TrimPrefix(resp.Status, "101 "), accept, resp.Header)
		return
	}

	// 非 101（例如鉴权 401/403 或普通 HTTP 响应）：完整回写并记录
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, s.maxBodyCapture))
	resp.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	_ = resp.Write(client)
	if len(bodyBytes) > 0 {
		f.RespBody = decodeContent(bodyBytes, contentEncodingOf(resp.Header))
		f.RespBodyKept = int64(len(bodyBytes))
		f.RespSize = len(bodyBytes)
	}
	f.DurationMs = time.Since(start).Milliseconds()
	s.publish(f)
}

// rewriteHostHeader 把原始请求头里的 Host 行替换成远程地址。
func rewriteHostHeader(head []byte, remote string) []byte {
	lines := strings.Split(string(head), "\r\n")
	for i, ln := range lines {
		if len(ln) >= 5 && strings.EqualFold(ln[:5], "Host:") {
			lines[i] = "Host: " + remote
		}
	}
	return []byte(strings.Join(lines, "\r\n"))
}
