package proxy

// 见 SPEC/ref §6
//
// 本文件集中三块与「TLS 与上游」相关的策略，它们都只影响**转发行为**，不改变 Flow 的数据结构：
//
// —— 命中的域名根本不尝试 MITM，直接盲转发。
// 价值：带证书固定（pinning）的 App 每次都要先走一次**注定失败**的握手再降级，
// 多一次 RTT、服务端还会记到异常握手；配好之后再也不用试。
//
// —— 允许自签名/内网测试上游，以及额外信任一个 CA 文件。
// 不修的话：内网自签名上游经本工具会**直接 502**。
//
// —— 双向认证（mTLS）站点必须带客户端证书才能访问。
//
// 见 SPEC/ref §6
// —— 去掉会让服务端返回 304/压缩内容的请求头，保证抓到的是**完整、可读**的交换。
// 这不是锦上添花：用户开了抓包点页面，命中浏览器缓存时列表里就是缺请求，
// 会被当成「qing 漏抓」。

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// ---------------------------------------------------------------------------
// A2：按域名跳过解密
// ---------------------------------------------------------------------------

// parseHostPatterns 把「逗号/分号/换行/空白分隔」的模式串解析成列表（去空、去重、保持顺序）。
func parseHostPatterns(spec string) []string {
	fields := strings.FieldsFunc(spec, func(r rune) bool {
		switch r {
		case ',', ';', ' ', '\t', '\r', '\n':
			return true
		}
		return false
	})
	out := make([]string, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		p := strings.ToLower(strings.TrimSpace(f))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// SetIgnoreHosts 设置「跳过解密」的域名列表。空串 = 全部解密（默认）。
//
// 模式写法（大小写不敏感，端口/方括号会被忽略）：
//
// example.com 精确匹配该主机
// *.example.com 匹配 example.com 本身以及它的任意子域
// 10.0.0.0/8 匹配该网段内的 IP
// *api.example.* 含 * ? 时按通配匹配
//
// 非法条目（含 / 但不是合法 CIDR）会返回错误，避免用户填错了却静默失效。
func (s *Server) SetIgnoreHosts(spec string) error {
	pats := parseHostPatterns(spec)
	for _, p := range pats {
		if strings.Contains(p, "/") {
			if _, _, err := net.ParseCIDR(p); err != nil {
				return fmt.Errorf("无效的网段：%s", p)
			}
		}
	}
	s.ignoreHosts.Store(pats)
	return nil
}

// ValidateIgnoreHosts 只校验不落地，供上层「先校验后应用」用。
func ValidateIgnoreHosts(spec string) error {
	for _, p := range parseHostPatterns(spec) {
		if strings.Contains(p, "/") {
			if _, _, err := net.ParseCIDR(p); err != nil {
				return fmt.Errorf("无效的网段：%s", p)
			}
		}
	}
	return nil
}

// ValidateUpstreamTLS 只校验不落地（读 CA / 证书文件），避免「应用了一半才报错」。
func ValidateUpstreamTLS(c UpstreamTLSConfig) error {
	_, err := buildUpstreamTLSConfig(c)
	return err
}

// IgnoreHosts 返回当前的跳过解密列表（文本形式，供 UI 回显）。
func (s *Server) IgnoreHosts() string {
	pats, _ := s.ignoreHosts.Load().([]string)
	return strings.Join(pats, ",")
}

// ShouldDecrypt 判断某个 host（可带端口）是否应当解密。
//
// ：判定来源从「旧 ignoreHosts 列表」改为「SSL 代理 profile」。
// 语义保持等价：profile 的 exclude 模式 + 旧列表 ≡ 旧行为（见 sslproxying.go 的 Decide）。
//
// 优先级：sslCfg（若已设置）> 旧 ignoreHosts（向后兼容，未设 profile 时仍走老路）。
func (s *Server) ShouldDecrypt(host string) bool {
	// ：profile 与旧 ignoreHosts 是**叠加**关系，不是互相替代。
	// 此前 profile 一旦下发就完全忽略 ignoreHosts，导致「设置里明明填了跳过解密、
	// 实际仍解密」的静默失效（tls_config 回归用例即由此变红）。
	if v, ok := s.sslCfg.Load().(*SSLProxyingConfig); ok && v != nil {
		if !v.Decide(host) {
			return false
		}
	}
	// 兜底 / 叠加：旧的「跳过解密」列表。
	pats, _ := s.ignoreHosts.Load().([]string)
	for _, p := range pats {
		if hostPatternMatch(p, host) {
			return false
		}
	}
	return true
}

// SetSSLProxying 下发 SSL 代理配置（由 uisrv 在读写 sslproxying.json 后调用）。
//
// 传 nil 表示「清除 profile 配置，回到旧的 ignoreHosts 判定」。
func (s *Server) SetSSLProxying(cfg *SSLProxyingConfig) {
	if cfg == nil {
		s.sslCfg.Store((*SSLProxyingConfig)(nil))
		s.ClearAutoBypass()
		return
	}
	// 存一份拷贝：调用方可能在别处继续改原对象
	cp := *cfg
	if cfg.AutoBypassOnFail != nil {
		v := *cfg.AutoBypassOnFail
		cp.AutoBypassOnFail = &v
	}
	if cfg.AutoBypassSilentPin != nil {
		v := *cfg.AutoBypassSilentPin
		cp.AutoBypassSilentPin = &v
	}
	// 新开关同理：浅拷贝会把「已存配置」和「调用方手里的对象」指向同一个 bool，
	// 之后任何一方改开关都会串到对方身上。
	if cfg.AutoBypassPromoteParent != nil {
		v := *cfg.AutoBypassPromoteParent
		cp.AutoBypassPromoteParent = &v
	}
	cp.Profiles = append([]SSLProxyingProfile(nil), cfg.Profiles...)
	for i := range cp.Profiles {
		cp.Profiles[i].Rules = append([]string(nil), cp.Profiles[i].Rules...)
	}
	s.sslCfg.Store(&cp)
	// 关闭总开关时自动清空临时绕行表、失败计次与强制解密保护，避免旧条目残留或重开后恢复生效。
	if !cp.AutoBypassEnabled() {
		s.ClearAutoBypass()
	}
}

// IsExplicitlyIncludedHost 报告域名是否命中用户自定义「拦截模式」的显式非通配规则。
func (s *Server) IsExplicitlyIncludedHost(host string) bool {
	if s == nil {
		return false
	}
	if v, ok := s.sslCfg.Load().(*SSLProxyingConfig); ok && v != nil {
		return v.ExplicitlyIncluded(host)
	}
	return false
}

// SSLProxying 返回当前下发的 SSL 代理配置（无则 nil）。
func (s *Server) SSLProxying() *SSLProxyingConfig {
	if v, ok := s.sslCfg.Load().(*SSLProxyingConfig); ok {
		return v
	}
	return nil
}

// SSLSilentBypass 报告绕行流量是否静默跳过列表记录（silent 模式）。
//
// 默认 false（绕行流量照常进列表，与 qing 历史行为一致）。
func (s *Server) SSLSilentBypass() bool {
	if v, ok := s.sslCfg.Load().(*SSLProxyingConfig); ok && v != nil {
		return v.Silent()
	}
	return false
}

// hostPatternMatch 判断 host（可带端口 / 方括号 IPv6）是否命中某个模式。
func hostPatternMatch(pattern, host string) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	if p == "" {
		return false
	}
	// 网段：按 IP 判定（域名解析不参与 —— 抓包工具不该为主机名做 DNS 查询）
	if strings.Contains(p, "/") {
		_, n, err := net.ParseCIDR(p)
		if err != nil {
			return false
		}
		ip := net.ParseIP(hostOnlyLower(host))
		return ip != nil && n.Contains(ip)
	}
	h := hostOnlyLower(host)
	if h == "" {
		return false
	}
	p = strings.Trim(p, "[]") // 模式写成 [::1] 时也要能匹配
	// *.example.com：既匹配 example.com 本身，也匹配任意子域
	if strings.HasPrefix(p, "*.") {
		apex := p[2:]
		return h == apex || strings.HasSuffix(h, "."+apex)
	}
	if strings.ContainsAny(p, "*?") {
		return wildcardMatch(p, h)
	}
	return h == p
}

// hostOnlyLower 从 "host:port" / "[::1]:443" / "host" 里取出小写主机名。
func hostOnlyLower(hostport string) string {
	h := strings.TrimSpace(hostport)
	if h == "" {
		return ""
	}
	if strings.HasPrefix(h, "[") {
		if i := strings.Index(h, "]"); i >= 0 {
			h = h[1:i]
		}
	} else if i := strings.LastIndex(h, ":"); i >= 0 && strings.Count(h, ":") == 1 {
		// 只有一个冒号 → 是 host:port；多个冒号说明是没带方括号的 IPv6，原样保留
		h = h[:i]
	}
	return strings.ToLower(strings.Trim(h, "[]"))
}

// ---------------------------------------------------------------------------
// A3 / A6：上游 TLS（校验开关、额外信任 CA、客户端证书）
// ---------------------------------------------------------------------------

// HostClientCert 按域名绑定的上游 mTLS 客户端证书（支持 PEM 成对文件 / 单文件组合 PEM / PKCS#12 .p12/.pfx）。
type HostClientCert struct {
	Host     string `json:"host"`               // 域名 / *.通配 / CIDR
	CertFile string `json:"certFile"`           // 证书路径（PEM 或 .p12/.pfx）
	KeyFile  string `json:"keyFile,omitempty"`  // 私钥路径（PEM 成对时填写；.p12/.pfx 留空）
	Password string `json:"password,omitempty"` // PKCS#12 口令（可空）
	Enabled  *bool  `json:"enabled,omitempty"`  // 缺省 true
}

func (h HostClientCert) isEnabled() bool {
	return h.Enabled == nil || *h.Enabled
}

type compiledHostCert struct {
	pattern string
	cert    tls.Certificate
}

// UpstreamTLSConfig 描述上游 TLS 行为。
type UpstreamTLSConfig struct {
	// 场景：内网自签名 / 测试环境。**默认关闭**：开了就等于放弃中间人风险防护。
	Insecure bool
	// ExtraCAFile 额外信任的 CA（PEM 文件路径）。用于「上游是自签但我知道它是谁」。
	ExtraCAFile string
	// ClientCertFile / ClientKeyFile 是全局 mTLS 客户端证书与私钥（支持 PEM 成对，或 .p12/.pfx 配合 ClientCertPassword）。
	ClientCertFile     string
	ClientKeyFile      string
	ClientCertPassword string
	// HostCerts 按域名绑定的 mTLS 客户端证书列表（优先于全局客户端证书）。
	HostCerts []HostClientCert
	// AllowLegacyTLS 允许降级至 TLS 1.0/1.1（默认关闭，按需兼容老旧设备或内网服务）。
	AllowLegacyTLS bool
}

// isZero 报告该配置是否为「全默认」（此时不应给 transport 设置 TLSClientConfig，
// 保持与补齐前完全一致的行为）。
func (c UpstreamTLSConfig) isZero() bool {
	return !c.Insecure &&
		!c.AllowLegacyTLS &&
		strings.TrimSpace(c.ExtraCAFile) == "" &&
		strings.TrimSpace(c.ClientCertFile) == "" &&
		strings.TrimSpace(c.ClientKeyFile) == "" &&
		len(c.HostCerts) == 0
}

// SetUpstreamTLS 应用上游 TLS 配置；传全默认值即恢复「校验系统根证书」的行为。
// 立即生效（关闭闲置连接，避免旧连接继续用旧配置）。
func (s *Server) SetUpstreamTLS(c UpstreamTLSConfig) error {
	cfg, hostCerts, err := buildUpstreamTLSConfigEx(c)
	if err != nil {
		return err
	}
	// ：无论配置是否为空，都要挂上 TLS 采集回调，
	// 否则默认路径（cfg == nil）拿不到真实站点证书 ⇒ 详情页 TLS 区块永远是空的。
	cfg = attachTLSCollector(cfg, s)
	s.allowLegacyTLS.Store(c.AllowLegacyTLS)
	s.hostClientCerts.Store(hostCerts)
	s.mu.Lock()
	s.upstreamTLS = cloneUpstreamTLSConfig(c)
	if s.transport != nil {
		s.transport.TLSClientConfig = cfg
	}
	if s.transportH2 != nil {
		// 两份 transport 各自持有一份 TLS 配置：Go 在装配 h2 时会往 NextProtos 里
		// 写入 "h2"，共享同一个 *tls.Config 会让两份配置互相干扰。
		if cfg == nil {
			s.transportH2.TLSClientConfig = nil
		} else {
			h2cfg := cfg.Clone()
			if len(h2cfg.NextProtos) == 0 {
				h2cfg.NextProtos = []string{"h2", "http/1.1"}
			}
			s.transportH2.TLSClientConfig = h2cfg
		}
	}
	s.mu.Unlock()

	// 关闲置连接要在锁外做（避免持锁做 IO）
	if s.transport != nil {
		s.transport.CloseIdleConnections()
	}
	if s.transportH2 != nil {
		s.transportH2.CloseIdleConnections()
	}
	return nil
}

func cloneUpstreamTLSConfig(c UpstreamTLSConfig) UpstreamTLSConfig {
	out := c
	if len(c.HostCerts) > 0 {
		out.HostCerts = append([]HostClientCert(nil), c.HostCerts...)
	}
	return out
}

// UpstreamTLS 返回当前的上游 TLS 配置（供 UI 回显）。
func (s *Server) UpstreamTLS() UpstreamTLSConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneUpstreamTLSConfig(s.upstreamTLS)
}

// clientCertForHost 按 SNI 或目标主机查找按域名绑定的 mTLS 客户端证书。未命中返回 nil。
func (s *Server) clientCertForHost(sni, addr string) *tls.Certificate {
	list, _ := s.hostClientCerts.Load().([]compiledHostCert)
	if len(list) == 0 {
		return nil
	}
	candidates := make([]string, 0, 2)
	if h := strings.TrimSpace(sni); h != "" {
		candidates = append(candidates, h)
	}
	if h := strings.TrimSpace(addr); h != "" {
		candidates = append(candidates, h)
	}
	for _, entry := range list {
		for _, cand := range candidates {
			if hostPatternMatch(entry.pattern, cand) {
				c := entry.cert
				return &c
			}
		}
	}
	return nil
}

// buildUpstreamTLSConfig 由配置构造 *tls.Config；全默认时返回 (nil, nil)。
//
// ⚠ 这里**不能**在设置 TLSClientConfig 的同时丢掉 ForceAttemptHTTP2 的语义：
// transport 上 ForceAttemptHTTP2 是显式给的 true，所以自定义 TLSClientConfig 不会
// 关掉 h2（这一点在 h2 端到端测试里有断言守着）。
func buildUpstreamTLSConfig(c UpstreamTLSConfig) (*tls.Config, error) {
	cfg, _, err := buildUpstreamTLSConfigEx(c)
	return cfg, err
}

func buildUpstreamTLSConfigEx(c UpstreamTLSConfig) (*tls.Config, []compiledHostCert, error) {
	var compiled []compiledHostCert
	for i, hc := range c.HostCerts {
		if !hc.isEnabled() {
			continue
		}
		pat := strings.TrimSpace(hc.Host)
		if pat == "" {
			return nil, nil, fmt.Errorf("第 %d 条按域名客户端证书缺少域名规则", i+1)
		}
		if strings.Contains(pat, "/") {
			if _, _, err := net.ParseCIDR(pat); err != nil {
				return nil, nil, fmt.Errorf("第 %d 条按域名客户端证书网段无效：%s", i+1, pat)
			}
		}
		pair, err := loadClientCertPair(hc.CertFile, hc.KeyFile, hc.Password)
		if err != nil {
			return nil, nil, fmt.Errorf("按域名客户端证书(%s)加载失败：%v", pat, err)
		}
		compiled = append(compiled, compiledHostCert{pattern: pat, cert: pair})
	}
	if c.isZero() {
		return nil, nil, nil
	}
	cfg := &tls.Config{
		// 用户显式打开才跳过校验；默认仍是系统根证书校验。
		InsecureSkipVerify: c.Insecure,
	}
	if c.AllowLegacyTLS {
		cfg.MinVersion = tls.VersionTLS10
	}
	if f := strings.TrimSpace(c.ExtraCAFile); f != "" {
		pemBytes, err := os.ReadFile(f)
		if err != nil {
			return nil, nil, fmt.Errorf("读取额外信任的 CA 失败：%v", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, nil, fmt.Errorf("该文件里没有可用的 PEM 证书：%s", f)
		}
		cfg.RootCAs = pool
	}
	certFile := strings.TrimSpace(c.ClientCertFile)
	keyFile := strings.TrimSpace(c.ClientKeyFile)
	if certFile != "" || keyFile != "" {
		pair, err := loadClientCertPair(certFile, keyFile, c.ClientCertPassword)
		if err != nil {
			return nil, nil, fmt.Errorf("加载客户端证书失败：%v", err)
		}
		cfg.Certificates = []tls.Certificate{pair}
	}
	return cfg, compiled, nil
}

// loadClientCertPair 加载单套客户端证书：
// 1. 扩展名为 .p12/.pfx（或未填私钥且内容为 DER PKCS#12）：按 PKCS#12 解码（含完整 CA 链）；
// 2. 同时提供证书与私钥文件：按 PEM 证书对加载；
// 3. 仅提供证书文件：尝试组合 PEM（证书+私钥同文件），失败再回退尝试 PKCS#12。
func loadClientCertPair(certFile, keyFile, password string) (tls.Certificate, error) {
	certFile = strings.TrimSpace(certFile)
	keyFile = strings.TrimSpace(keyFile)
	if certFile == "" {
		return tls.Certificate{}, fmt.Errorf("客户端证书与私钥必须成对填写")
	}
	ext := strings.ToLower(filepath.Ext(certFile))
	if keyFile == "" && (ext == ".p12" || ext == ".pfx") {
		return loadPKCS12ClientCert(certFile, password)
	}
	if keyFile != "" {
		return tls.LoadX509KeyPair(certFile, keyFile)
	}
	raw, err := os.ReadFile(certFile)
	if err != nil {
		return tls.Certificate{}, err
	}
	if pair, perr := tls.X509KeyPair(raw, raw); perr == nil {
		return pair, nil
	}
	if pair, p12err := decodePKCS12ClientCert(raw, password); p12err == nil {
		return pair, nil
	}
	return tls.Certificate{}, fmt.Errorf("客户端证书与私钥必须成对填写（或使用 .p12/.pfx / 含私钥的组合 PEM）")
}

func loadPKCS12ClientCert(path, password string) (tls.Certificate, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return tls.Certificate{}, err
	}
	return decodePKCS12ClientCert(raw, password)
}

func decodePKCS12ClientCert(raw []byte, password string) (tls.Certificate, error) {
	privKey, leaf, caCerts, err := pkcs12.DecodeChain(raw, password)
	if err != nil {
		return tls.Certificate{}, err
	}
	if leaf == nil || privKey == nil {
		return tls.Certificate{}, fmt.Errorf("PKCS#12 文件缺少叶子证书或私钥")
	}
	chain := make([][]byte, 0, 1+len(caCerts))
	chain = append(chain, leaf.Raw)
	for _, ca := range caCerts {
		if ca != nil && len(ca.Raw) > 0 {
			chain = append(chain, ca.Raw)
		}
	}
	return tls.Certificate{
		Certificate: chain,
		PrivateKey:  privKey,
		Leaf:        leaf,
	}, nil
}

// ---------------------------------------------------------------------------
// A11：anticache / anticomp
// ---------------------------------------------------------------------------

// SetAntiCache 打开/关闭 anticache：去掉 If-None-Match / If-Modified-Since，
// 让服务端直接返回完整内容而不是 304（否则列表里会缺请求，用户会以为漏抓）。
func (s *Server) SetAntiCache(on bool) { s.antiCache.Store(on) }

// AntiCache 报告 anticache 是否开启。
func (s *Server) AntiCache() bool { return s.antiCache.Load() }

// SetAntiComp 打开/关闭 anticomp：去掉 Accept-Encoding，让服务端返回未压缩内容
// （抓到的正文可直接读，代价是传输体积变大）。
func (s *Server) SetAntiComp(on bool) { s.antiComp.Store(on) }

// AntiComp 报告 anticomp 是否开启。
func (s *Server) AntiComp() bool { return s.antiComp.Load() }

// sanitizeAntiHeaders 按开关清理**要发往上游**的请求头。
//
// 只删与缓存/压缩协商相关的两个头，其余一律不动 —— 尤其不碰 If-Range
// （那是断点续传的语义，删了会破坏大文件续传）。
func (s *Server) sanitizeAntiHeaders(h http.Header) {
	if h == nil {
		return
	}
	if s.antiCache.Load() {
		h.Del("If-None-Match")
		h.Del("If-Modified-Since")
	}
	if s.antiComp.Load() {
		// ⚠ 这里**不能只删** Accept-Encoding：Go 的 Transport 在请求头缺失时会自动补上
		// `Accept-Encoding: gzip`（除非把 DisableCompression 设成 true，而那是 transport 上
		// 的普通字段、运行期改它会造成数据竞争）。显式声明 identity（"不做任何编码"）
		// 既达到「抓未压缩正文」的目的，又不碰 transport 状态。
		// 本机实测：只删的话上游收到的仍是 gzip —— 等于没生效。
		h.Set("Accept-Encoding", "identity")
	}
}
