package proxy

import (
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SetProxyAuth 设置代理认证账号；user 传空表示关闭认证（保持历史行为）。
// 用于手机/局域网场景：绑局域网 IP 时加一道口令，避免被同网段借用。
func (s *Server) SetProxyAuth(user, pass string) {
	user = strings.TrimSpace(user)
	if user == "" {
		s.authState.Store((*proxyAuth)(nil))
		return
	}
	s.authState.Store(&proxyAuth{user: user, pass: pass})
}

// ProxyAuthEnabled 报告是否已开启代理认证。
func (s *Server) ProxyAuthEnabled() bool {
	v := s.authState.Load()
	a, _ := v.(*proxyAuth)
	return a != nil && a.user != ""
}

// SetProxyAllowClients 设置代理端口的来源白名单。
// spec 支持 IP 或 CIDR，用逗号/分号/空白分隔；空串 = 不限制来源（保持历史行为）。
// 回环地址在任何情况下都放行（本机自用不受影响）。
func (s *Server) SetProxyAllowClients(spec string) error {
	rules, err := parseAllowRules(spec)
	if err != nil {
		return err
	}
	s.allowNets.Store(rules)
	return nil
}

// ProxyAllowClients 返回当前来源规则的文本形式（供 UI 回显）。
func (s *Server) ProxyAllowClients() string {
	rules, _ := s.allowNets.Load().([]allowRule)
	if len(rules) == 0 {
		return ""
	}
	parts := make([]string, 0, len(rules))
	for _, r := range rules {
		if r.net != nil {
			parts = append(parts, r.net.String())
		} else {
			parts = append(parts, r.pat)
		}
	}
	return strings.Join(parts, ",")
}

// SetProxyAccessMode 设置来源控制模式（H4）："allow"（默认，命中才放行）| "deny"（命中则拒绝）。
// 空串 = 缺省 allow；非法值报错（由上层「先校验后落地」把关）。
func (s *Server) SetProxyAccessMode(mode string) error {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = "allow"
	}
	if m != "allow" && m != "deny" {
		return fmt.Errorf("来源控制模式只能是 allow（允许）或 deny（禁止），收到 %q", mode)
	}
	s.accessMode.Store(m)
	return nil
}

// ProxyAccessMode 返回当前来源控制模式（缺省 allow）。
func (s *Server) ProxyAccessMode() string {
	m, _ := s.accessMode.Load().(string)
	if m == "" {
		return "allow"
	}
	return m
}

// allowRule 是一条来源规则（H4）：网段（CIDR / 单个 IP）或 IP 通配模式（含 `*` / `?`）。
// 见 SPEC/ref §7
type allowRule struct {
	net *net.IPNet // 非 nil ⇒ 按网段匹配
	pat string     // 非空 ⇒ 按通配匹配（已小写）
}

// match 判断某个 IP 字符串是否命中本规则。
func (r allowRule) match(ipStr string) bool {
	if r.net != nil {
		if ip := net.ParseIP(ipStr); ip != nil {
			return r.net.Contains(ip)
		}
		return false
	}
	return wildcardMatch(r.pat, strings.ToLower(ipStr))
}

// parseAllowRules 解析来源规则列表：IP / CIDR / 含 `*`·`?` 的 IP 通配。
// 单个 IP 会转成 /32（IPv4）或 /128（IPv6）。
// 非法条目**必须报错**（否则用户填错会静默失效，规则形同虚设）——通配也只放行 IP 字符 + `*`·`?`。
func parseAllowRules(spec string) ([]allowRule, error) {
	fields := strings.FieldsFunc(spec, func(r rune) bool {
		switch r {
		case ',', ';', ' ', '\t', '\r', '\n':
			return true
		}
		return false
	})
	var out []allowRule
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if _, n, err := net.ParseCIDR(f); err == nil {
			out = append(out, allowRule{net: n})
			continue
		}
		if ip := net.ParseIP(f); ip != nil {
			bits := 128
			if ip.To4() != nil {
				bits = 32
				ip = ip.To4()
			}
			out = append(out, allowRule{net: &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}})
			continue
		}
		if strings.ContainsAny(f, "*?") {
			pat := strings.ToLower(f)
			for _, r := range pat {
				okCh := r == '*' || r == '?' || r == '.' || r == ':' ||
					(r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')
				if !okCh {
					return nil, fmt.Errorf("无效的 IP 通配：%s", f)
				}
			}
			out = append(out, allowRule{pat: pat})
			continue
		}
		return nil, fmt.Errorf("无效的 IP / CIDR / 通配：%s", f)
	}
	return out, nil
}

// clientAllowed 判断代理请求的来源是否被允许（B3 + H4）。
// 规则为空表示不限制（保持历史行为）；回环地址永远放行。
// 模式：allow（默认）⇒ 命中才放行；deny ⇒ 命中则拒绝。
func (s *Server) clientAllowed(remoteAddr string) bool {
	rules, _ := s.allowNets.Load().([]allowRule)
	if len(rules) == 0 {
		return true
	}
	ip := ipOfAddr(remoteAddr)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	hit := false
	for _, r := range rules {
		if r.match(ip.String()) {
			hit = true
			break
		}
	}
	if s.ProxyAccessMode() == "deny" {
		return !hit
	}
	return hit
}

// ClientAllowed 是 clientAllowed 的导出形式，供 SOCKS5 侧复用同一份来源判定，
// 避免 HTTP 端口限制了来源、SOCKS5 端口却敞着。
func (s *Server) ClientAllowed(remoteAddr string) bool { return s.clientAllowed(remoteAddr) }

// ipOfAddr 从 "ip:port"（IPv6 形如 "[::1]:9000"）里取出 IP。
func ipOfAddr(addr string) net.IP {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	return net.ParseIP(strings.Trim(host, "[]"))
}

// proxyAuthorized 校验 Proxy-Authorization（A4）。
// 未配置账号时一律放行；配置后要求 Basic 凭据完全匹配（常量时间比较，避免时序侧信道）。
func (s *Server) proxyAuthorized(r *http.Request) bool {
	v := s.authState.Load()
	a, _ := v.(*proxyAuth)
	if a == nil || a.user == "" {
		return true
	}
	user, pass, ok := proxyBasicAuth(r.Header.Get("Proxy-Authorization"))
	if !ok {
		return false
	}
	uOK := subtle.ConstantTimeCompare([]byte(user), []byte(a.user)) == 1
	pOK := subtle.ConstantTimeCompare([]byte(pass), []byte(a.pass)) == 1
	return uOK && pOK
}

// proxyBasicAuth 解析 "Proxy-Authorization: Basic base64(user:pass)"。
// 注意：http.Request.BasicAuth 读的是 Authorization，代理认证用的是
// Proxy-Authorization，所以要自己解析。
func proxyBasicAuth(header string) (user, pass string, ok bool) {
	const prefix = "Basic "
	if len(header) < len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", "", false
	}
	dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(header[len(prefix):]))
	if err != nil {
		return "", "", false
	}
	u, p, found := strings.Cut(string(dec), ":")
	if !found {
		return "", "", false
	}
	return u, p, true
}

// SetCapturing 设置抓包总开关。关闭时不接受新流量（由上层停止监听实现）。
// 这里仅记录状态，便于接口查询与实际运行状态对照。
func (s *Server) SetCapturing(on bool) { s.capturing.Store(on) }

// isDirectAccess 判断请求是否为「直接访问代理自身」而非正常代理流量：
//
// - origin-form（r.URL 无 Scheme）：浏览器把代理端口当目标直连、手机访问
// http://<抓包IP>:<抓包端口>/ 发证书页请求时是 origin-form + Host 指向代理自身；
// 但**部分代理客户端（尤其 ws 客户端）对目标也发 origin-form + Host 指向外部目标**，
// 不能一律拦截，必须靠 Host 是否指向本机+监听端口区分（见 hostPointsToSelf）；
// - 绝对 URI 但目标就是代理本身：手机已配置代理后再访问
// http://<抓包IP>:<抓包端口>/，浏览器仍会包装成绝对 URI ——
// 目标端口等于监听端口、目标主机是本机地址时按直连处理。
func (s *Server) isDirectAccess(r *http.Request) bool {
	if r.URL == nil {
		return false
	}
	if !r.URL.IsAbs() {
		// origin-form：只有 Host 头指向代理自身（本机 IP + 监听端口）才算「直连证书页」。
		// Host 指向外部目标的是不规范的代理客户端 —— 典型是部分 ws 客户端对 ws:// 走
		// HTTP 代理时发 origin-form（GET /path + Host 头）而非 absolute-form。这类请求
		// 必须按正常代理流量转发，否则 WebSocket 握手会被 403 拦掉、永远抓不到
		// 。
		return s.hostPointsToSelf(r.Host)
	}
	port, err := strconv.Atoi(r.URL.Port())
	if err != nil || port == 0 {
		return false
	}
	if port != s.listenPort() {
		return false
	}
	return isLocalIPv4(r.URL.Hostname())
}

// listenPort 返回当前监听端口（未监听时返回 0）。
func (s *Server) listenPort() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if _, p, e := net.SplitHostPort(s.runningAddr); e == nil {
		if port, err := strconv.Atoi(p); err == nil {
			return port
		}
	}
	return 0
}

// hostPointsToSelf 判断 origin-form 请求的 Host 头是否指向代理自身。
// 直连证书页时手机访问 http://<抓包IP>:<抓包端口>/，Host 必带监听端口；
// 无端口（SplitHostPort 失败）或端口不符、主机非本机，都不拦截。
func (s *Server) hostPointsToSelf(host string) bool {
	h, p, err := net.SplitHostPort(host)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(p)
	if err != nil {
		return false
	}
	if port != s.listenPort() {
		return false
	}
	return isLocalIPv4(h)
}

// localIPCache 本机 IPv4 集合缓存：首次使用时同步填充一次，之后每 10 秒
// 后台刷新（网卡热插拔/换网络时自动跟上）。
type localIPCacheType struct {
	once sync.Once
	mu   sync.RWMutex
	set  map[string]struct{}
}

func (c *localIPCacheType) start() {
	c.once.Do(func() {
		c.reload()
		go func() {
			t := time.NewTicker(10 * time.Second)
			defer t.Stop()
			for range t.C {
				c.reload()
			}
		}()
	})
}

func (c *localIPCacheType) reload() {
	m := make(map[string]struct{}, 16)
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if v4 := ipnet.IP.To4(); v4 != nil {
				m[strings.ToLower(v4.String())] = struct{}{}
			}
		}
	}
	c.mu.Lock()
	c.set = m
	c.mu.Unlock()
}

var isLocalIPv4Cache = &localIPCacheType{set: map[string]struct{}{}}

// isLocalIPv4 判断主机地址是否为本机：回环段或当前任一网卡 IPv4。
// 网卡集合短缓存（10 秒），避免每次请求都枚举。
func isLocalIPv4(host string) bool {
	h := strings.ToLower(strings.Trim(host, "[]"))
	switch {
	case h == "localhost", h == "::1":
		return true
	case strings.HasPrefix(h, "127."):
		return true
	}
	isLocalIPv4Cache.start()
	isLocalIPv4Cache.mu.RLock()
	_, ok := isLocalIPv4Cache.set[h]
	isLocalIPv4Cache.mu.RUnlock()
	return ok
}

// passthroughHTTP 对本地/自身地址做透明转发，不记录、不改写。
func (s *Server) passthroughHTTP(w http.ResponseWriter, r *http.Request) {
	// 还原目标 URL（代理请求里 r.URL 通常是绝对地址）
	target := r.URL.String()
	if !strings.HasPrefix(target, "http") {
		target = "http://" + r.Host + r.URL.RequestURI()
	}
	outReq, err := http.NewRequest(r.Method, target, r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	outReq.Header = cloneHeader(r.Header)
	// T8：剥离逐跳头
	sanitizeRequestHeaders(outReq.Header, isWebSocketRequest(r.Header.Get))
	// A11：anticache / anticomp（去缓存协商 / 去压缩协商）
	s.sanitizeAntiHeaders(outReq.Header)
	outReq.Header.Del("Expect")
	outReq.Header.Del(appPackageHeader)
	// T5：必须回填原始请求体长度。http.NewRequest 拿到 io.ReadCloser 型 body 时
	// 会把 ContentLength 当 0（即「未知」），于是请求变成 chunked 上传 ——
	// 部分本地服务 / 网关直接拒绝 chunked，表现为「本地接口上传失败」。
	// A5：但命中了请求 trailers 时**必须** chunked（见 forwardReqTrailers 的说明），
	// 两者互斥，所以这里先问 trailers。
	if !forwardReqTrailers(outReq, r.Trailer) && r.ContentLength >= 0 {
		outReq.ContentLength = r.ContentLength
	}
	resp, err := s.roundTrip(s.transport, outReq, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	stripResponseHopByHop(resp.Header)
	// A5：上游声明了尾字段 → h1 客户端腿只有 chunked 装得下（RFC 9112 §7.1），
	// 所以必须去掉 Content-Length，让 http.Server 改用 chunked 分帧。
	if len(trailerNames(resp.Trailer)) > 0 {
		resp.Header.Del("Content-Length")
	}
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	// T3：本地服务也常见流式响应（日志流、事件流），同样要边写边 flush
	flusher, _ := w.(http.Flusher)
	_, _ = copyAndFlush(w, resp.Body, flusher)
	// A5：body 转发完，trailers 的值才齐 —— 此刻交给标准库落到尾字段区
	writeTrailersToResponseWriter(w, resp.Trailer)
}

// isLocalHost 判断目标是否为本地/环回地址（自身 UI、localhost、127.0.0.1、::1）。
func isLocalHost(host string) bool {
	h := host
	if i := strings.LastIndex(h, ":"); i >= 0 {
		h = h[:i]
	}
	h = strings.Trim(h, "[]")
	switch h {
	case "127.0.0.1", "localhost", "::1", "0.0.0.0":
		return true
	}
	// 127.0.0.0/8 全段
	if strings.HasPrefix(h, "127.") {
		return true
	}
	return false
}

// AddSelfPorts 登记 qing 自身服务监听的端口（如管理 UI 端口），避免经代理访问自身形成自环或污染列表。
func (s *Server) AddSelfPorts(ports ...int) {
	s.selfPortsMu.Lock()
	if s.selfPorts == nil {
		s.selfPorts = make(map[int]struct{}, len(ports))
	}
	for _, p := range ports {
		if p > 0 && p <= 65535 {
			s.selfPorts[p] = struct{}{}
		}
	}
	s.selfPortsMu.Unlock()
}

// AddSelfAddr 解析 "host:port" 中的端口并登记为自身端口。
func (s *Server) AddSelfAddr(addr string) {
	if p := portOfHostPort(addr, 0); p > 0 {
		s.AddSelfPorts(p)
	}
}

func portOfHostPort(hostport string, defaultPort int) int {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return defaultPort
	}
	if _, p, err := net.SplitHostPort(h); err == nil {
		if n, perr := strconv.Atoi(p); perr == nil && n > 0 {
			return n
		}
	}
	// 兜底：无方括号的单冒号写法（如 127.0.0.1:9001）
	if strings.Count(h, ":") == 1 {
		if i := strings.LastIndex(h, ":"); i >= 0 {
			if n, perr := strconv.Atoi(h[i+1:]); perr == nil && n > 0 {
				return n
			}
		}
	}
	return defaultPort
}

// isSelfLocalTarget 判断目标是否指向 qing 自身端口（代理主端口 / AI 端口 / 已登记 UI 端口）。
func (s *Server) isSelfLocalTarget(hostport string, defaultPort int) bool {
	if !isLocalHost(hostport) {
		return false
	}
	p := portOfHostPort(hostport, defaultPort)
	if p <= 0 {
		return false
	}
	s.selfPortsMu.RLock()
	_, ok := s.selfPorts[p]
	s.selfPortsMu.RUnlock()
	if ok {
		return true
	}
	s.mu.RLock()
	runAddr, cfgAddr := s.runningAddr, s.Addr
	s.mu.RUnlock()
	if p == portOfHostPort(runAddr, 0) || p == portOfHostPort(cfgAddr, 0) {
		return true
	}
	if aiAddr := s.AIProxyAddr(); aiAddr != "" && p == portOfHostPort(aiAddr, 0) {
		return true
	}
	return false
}

// SetSkipLocalhost 设置是否跳过全部本机回环流量（默认 false：仅豁免 qing 自身端口，其余本机服务允许抓包）。
func (s *Server) SetSkipLocalhost(on bool) { s.skipLocalhost.Store(on) }

// SkipLocalhost 返回是否跳过全部本机回环流量。
func (s *Server) SkipLocalhost() bool { return s.skipLocalhost.Load() }

// shouldBypassLocal 判定某个目标是否应按「本机直连透传」处理（不抓包、不拦截）。
// - 非本机目标恒为 false；
// - 指向 qing 自身端口的目标恒为 true（防自环与 UI 污染）；
// - 其余本机回环服务取决于 skipLocalhost 开关（默认 false = 允许抓包）。
func (s *Server) shouldBypassLocal(hostport string, defaultPort int) bool {
	if !isLocalHost(hostport) {
		return false
	}
	if s.isSelfLocalTarget(hostport, defaultPort) {
		return true
	}
	return s.skipLocalhost.Load()
}

// SetStripAltSvc 设置是否在写回客户端的响应头中剥离 Alt-Svc（防止浏览器升级至 QUIC/HTTP3 逃逸抓包）。
func (s *Server) SetStripAltSvc(on bool) { s.stripAltSvc.Store(on) }

// StripAltSvc 返回是否开启响应头 Alt-Svc 剥离。
func (s *Server) StripAltSvc() bool { return s.stripAltSvc.Load() }

func (s *Server) stripAltSvcIfEnabled(h http.Header) {
	if h != nil && s.stripAltSvc.Load() {
		h.Del("Alt-Svc")
	}
}

// SetAllowLegacyTLS 设置 MITM 客户端腿与上游腿是否允许降级兼容 TLS 1.0 / 1.1（默认关闭，最低 TLS 1.2）。
func (s *Server) SetAllowLegacyTLS(on bool) {
	c := s.UpstreamTLS()
	c.AllowLegacyTLS = on
	_ = s.SetUpstreamTLS(c)
}

// AllowLegacyTLS 返回是否开启 TLS 1.0 / 1.1 兼容。
func (s *Server) AllowLegacyTLS() bool { return s.allowLegacyTLS.Load() }

// QUIC / HTTP3 处理模式枚举（三档可配）。
const (
	QUICModeBlock       = "block"       // 阻断 QUIC 强制客户端回落 TCP
	QUICModeMITM        = "mitm"        // HTTP/3 MITM 解密（握手失败自动降级阻断回落 TCP）
	QUICModePassthrough = "passthrough" // UDP 透传不阻断、不解密
)

// ValidateQUICMode 校验 QUIC 模式取值。空串视为默认 block。
func ValidateQUICMode(mode string) error {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "", QUICModeBlock, QUICModeMITM, QUICModePassthrough:
		return nil
	default:
		return fmt.Errorf("无效的 QUIC 模式：%q（仅支持 block / mitm / passthrough）", mode)
	}
}

// SetQUICMode 设置 QUIC / HTTP3 处理模式。
func (s *Server) SetQUICMode(mode string) error {
	if err := ValidateQUICMode(mode); err != nil {
		return err
	}
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = QUICModeBlock
	}
	s.quicMode.Store(m)
	return nil
}

// QUICMode 返回当前生效的 QUIC 处理模式（默认 block）。
func (s *Server) QUICMode() string {
	if v, ok := s.quicMode.Load().(string); ok && v != "" {
		return v
	}
	return QUICModeBlock
}
