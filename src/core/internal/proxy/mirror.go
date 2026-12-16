package proxy

// 镜像（mirror）—— 代理层域名映射 / 整体重定向。
//
// 核心语义：将发往域名 A 的请求在代理层直接改向发往域名 B，客户端收到 B 的响应，
// 原域名 A 不会收到请求（类似在代理层生效的域名级转发映射）。
//
// ============================ 三组策略 ============================
//
// 镜像规则提供三组「改写策略」，每组支持 3 种取值（preserve / connect / mirror）：
//
// Host 头 captureMirrorHeaderStrategy —— HTTP 请求头里的 Host
// SNI captureMirrorSNIStrategy —— TLS ClientHello 里的 SNI
// 证书CN captureMirrorCertStrategy —— MITM 给客户端签发的叶子证书 Common Name
//
// 三者在 Go 里的可实现性**不对称**，这是本轮最关键的工程约束：
//
// 1. Host 头：最简单。`outReq.Host = <策略值>` 即可。
//
// 2. SNI：`net/http.Transport` 没有 per-request SNI 注入点 —— 它取 URL 的 hostname。
// 唯一可靠做法是给这份请求挂一个**专用的** DialTLSContext，自己拨号 + 自己
// `tls.Client` 并显式指定 ServerName。
// ⚠ 不能用 `Transport.Clone` 做「带定制 TLS 的副本」：Clone 内部会
// `onceSetNextProtoDefaults`，把 h2 配置定型（replay.go:340 与 h2_e2e_test.go:67
// 都记着这个坑，实测表现是「明明 ForceAttemptHTTP2=false 上游却回 h2 帧」）。
// 所以这里走 DialTLSContext，完全不碰 NextProtos/TLSNextProto。
//
// 3. 证书CN：**不由镜像决定**，而由「MITM 解密时用的是哪个 host」决定
// （certmgr.go:276 `CommonName: host`）。
// qing 的镜像在**请求层**改向（URL host 变了，但 MITM 早已用 CONNECT 的原始域名
// 完成了与客户端的握手）⇒ 证书CN **天然就是「保留」**。
// 其余两个取值无法在不重建整条 MITM 链路的前提下做到，因此：
// - 存在该字段（配置可存、界面可显）；
// - 但只有 `preserve` 是可实现的，其余取值会被 Validate 拒绝并给出明确原因。
// ⚠ 宁可不提供，也不做一个存起来永远不生效的开关（那会让界面撒谎）。
//
// ============================ 与网关 mapLocal 的关系 ============================
//
// 两者都「把请求送到别处」，但语义不同，不要合并：
// - 网关 mapLocal（gate.go）：把**某个 host+path** 指向本地文件/地址，URL 与 Host 不动。
// - 镜像（本文件）：把**整个域名**重定向到另一个域名，URL 的 host 会变。
//
// ============================ 失败处理 ============================
//
// 改向是**主链路**上的行为（不像复制那样可以 fire-and-forget），所以规则自身不合法时
// 必须能判定出来并**退回原目标**，绝不能把业务请求打死：
// - 规则 Target 非法（空 / 解析不出 scheme+host）⇒ 跳过该规则，原请求照发；
// - 该判定在 MirrorTargetFor 里做，调用方拿到空串就当没命中。

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	nethttp "net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// 镜像三组改写策略的可选取值：
//
// captureMirrorStrategyPreserve = 保留
// captureMirrorStrategyReplaceWithOriginHost / MirrorHost = 使用CONNECT域名 / 使用镜像域名
// captureMirrorStrategyReplaceWithOriginAddress / MirrorAddress = 使用CONNECT地址 / 使用镜像地址
const (
	// MirrorStrategyPreserve 保持原值不变。
	MirrorStrategyPreserve = "preserve"
	// MirrorStrategyConnect 用 CONNECT 目标（= 原始域名 / 地址）。
	MirrorStrategyConnect = "connect"
	// MirrorStrategyMirror 用镜像目标（= 镜像域名 / 地址）。
	MirrorStrategyMirror = "mirror"
)

// MirrorStrategyDefault 是未配置时的默认策略。
//
// 为什么默认 mirror（而不是 preserve）：
// - Host 头：镜像目标是另一台机器，带原 Host 过去只会让对端按错误的虚拟主机路由
// （这正是旧实现 req.Header.Del("Host") 那条注释的原因）。
// - SNI：镜像域名与真实域名通常不是同一张证书，用原 SNI 会握手失败。
//
// 因此「默认 mirror」是开箱即用的合理默认值。
const MirrorStrategyDefault = MirrorStrategyMirror

// normalizeMirrorStrategy 把空串/未知值收敛到默认值。
func normalizeMirrorStrategy(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case MirrorStrategyPreserve:
		return MirrorStrategyPreserve
	case MirrorStrategyConnect:
		return MirrorStrategyConnect
	case MirrorStrategyMirror:
		return MirrorStrategyMirror
	default:
		return MirrorStrategyDefault
	}
}

// mirrorCertCNDefault 是「证书CN」未配置时的取值。
//
// 为什么它和 Host/SNI 的默认不同：Host/SNI 的默认 mirror 是「开箱可用」的值，
// 而 CN 只有 preserve 可实现（见文件头第 3 点）⇒ 默认只能是 preserve。
// 否则「什么都不配」的规则会被自己的校验拒掉，等于功能默认不可用。
const mirrorCertCNDefault = MirrorStrategyPreserve

// normalizeCertCN 把证书CN 的取值收敛：空串 = 未配置 = preserve。
func normalizeCertCN(s string) string {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return mirrorCertCNDefault
	}
	return v
}

// ValidateMirrorStrategy 校验一组策略是否可接受，返回人类可读的错误。
//
// 为什么要校验而不是静默接受：证书CN 只有 preserve 能实现（见文件头第 3 点）。
// 若用户配了 cn=mirror，存下来却毫无效果 —— 那比拒绝保存更糟。
func ValidateMirrorStrategy(headerHost, sni, certCN string) error {
	for name, v := range map[string]string{
		"Host头部": headerHost,
		"SNI":    sni,
	} {
		// ⚠ 必须先判**原始值**再归一化：normalizeMirrorStrategy 会把任何未知值
		// 收敛成默认值 mirror，若直接拿归一化结果去 switch，default 分支永远进不去
		// ⇒ "bogus" 会被静默当成 mirror 写进磁盘（ 由
		// TestInterceptors_MirrorPolicyInvalidValueRejected 抓到的真缺陷）。
		raw := strings.ToLower(strings.TrimSpace(v))
		switch raw {
		case "", MirrorStrategyPreserve, MirrorStrategyConnect, MirrorStrategyMirror:
			// 空 = 未配置，由内核侧收敛为默认值，允许
		default:
			return fmt.Errorf("%s 策略取值非法：%q（可选 preserve/connect/mirror）", name, v)
		}
	}
	// 证书CN：只有 preserve 可实现。详见文件头「证书CN」段。
	// 同样先判原始值，避免未知值被 normalizeCertCN 静默收敛。
	rawCN := strings.ToLower(strings.TrimSpace(certCN))
	switch rawCN {
	case "", MirrorStrategyPreserve:
		// 允许
	default:
		if normalizeCertCN(certCN) != MirrorStrategyPreserve {
			return fmt.Errorf("证书CN 策略目前只支持 preserve（保留）："+
				"镜像在请求层改向，MITM 已按 CONNECT 原始域名签发证书，无法回溯改写 CN；"+
				"当前取值 %q", certCN)
		}
		return fmt.Errorf("证书CN 策略取值非法：%q（只支持 preserve）", certCN)
	}
	return nil
}

// mirrorTarget 描述一条命中规则算出来的改向结果。
type mirrorTarget struct {
	// URL 是改向后的完整目标（保留原 path/query）。
	URL *url.URL
	// HostHeader 是要写进 outReq.Host 的值（已按策略算好）。空串表示不改。
	HostHeader string
	// SNI 是上游 TLS 握手要用的 ServerName。空串表示交给 Go 按 URL host 决定。
	SNI string
	// RuleID 用于拦截器明细定位。
	RuleID string
	// RuleName 用于日志。
	RuleName string
}

// MirrorTargetFor 计算镜像改向结果。
//
// 返回 nil 表示「不该改向」（无命中、总开关关、规则不合法）—— 调用方按原逻辑继续。
//
// 为什么把「规则不合法」也归为 nil 而不是报错：
// 镜像在转发主链路上。一条配错的镜像规则不该让用户的业务请求失败，
// 而应表现为「这条规则没生效」（并被 mirrorLog 记一次，便于排查）。
func (s *Server) MirrorTargetFor(f *Flow) *mirrorTarget {
	if f == nil {
		return nil
	}
	cfg := s.ExtConfig()
	if cfg == nil || !cfg.MirrorEnabled {
		return nil
	}
	rules := s.matchExtRules(ExtKindMirror, f, phaseRequest)
	if len(rules) == 0 {
		return nil
	}
	// 规则按从上到下顺序匹配，同一请求可命中多条规则，靠前者优先执行。
	// 改向只能有一个落点，所以取**第一条**可用规则（后面的规则不再叠加改向，
	// 但仍会在拦截器明细里各自记一行，便于用户看到「命中了哪些」）。
	first := rules[0]
	for _, r := range rules {
		if t := s.buildMirrorTarget(r, f); t != nil {
			first = r
			break
		}
	}
	t := s.buildMirrorTarget(first, f)
	if t == nil {
		return nil
	}
	// 明细逐条打（多条命中时各出现一行），与旧行为一致。
	for _, r := range rules {
		f.markInterceptor(ExtKindMirror, r.ID, interceptorNameFallback(r.Name, r.Filter, ""), HitDirRequest)
	}
	return t
}

// buildMirrorTarget 把一条规则 + 一条流量算成改向目标。返回 nil 表示该规则不可用。
func (s *Server) buildMirrorTarget(rule *ExtRule, f *Flow) *mirrorTarget {
	if rule == nil || !rule.Enabled {
		return nil
	}
	base := strings.TrimSpace(rule.Target)
	if base == "" {
		s.mirrorLog(rule.ID, "镜像目标为空，已跳过")
		return nil
	}
	bu, err := url.Parse(base)
	if err != nil || bu.Scheme == "" || bu.Host == "" {
		s.mirrorLog(rule.ID, "镜像目标非法（需形如 https://host[:port][/prefix]），已跳过："+base)
		return nil
	}
	orig, err := url.Parse(f.URL)
	if err != nil || orig.Host == "" {
		s.mirrorLog(rule.ID, "原 URL 非法，已跳过："+f.URL)
		return nil
	}

	// ---- 目标 URL：镜像的 scheme+host + 目标自带路径前缀 + 原 path/query ----
	final := *bu
	prefix := strings.TrimRight(bu.Path, "/")
	final.Path = prefix + orig.Path
	if final.Path == "" {
		final.Path = "/"
	}
	if orig.RawQuery != "" {
		if final.RawQuery != "" {
			final.RawQuery += "&" + orig.RawQuery
		} else {
			final.RawQuery = orig.RawQuery
		}
	}
	// 未指定镜像目标端口时，沿用原始请求的端口号。
	// url.Parse 对未写端口的 host 给的是空 Port，此处按原 scheme 的默认端口语义处理即可
	// （https→443 / http→80 由 URL 自身表达，无需显式补端口）。

	// ---- 三个策略 ----
	// connectHost = CONNECT 目标（= 原始域名带端口），mirrorHost = 镜像目标。
	connectHost := orig.Host
	mirrorHost := bu.Host

	hostStrategy := normalizeMirrorStrategy(rule.HeaderHost)
	var hostHeader string
	switch hostStrategy {
	case MirrorStrategyPreserve:
		hostHeader = connectHost // 原值原样
	case MirrorStrategyMirror:
		hostHeader = mirrorHost
	default: // MirrorStrategyConnect
		hostHeader = connectHost
	}
	// preserve 与 connect 在这里取值相同（都是原始 host）——
	// 区别在于：Host 头「保留」策略指**保留客户端实际发来的 Host 值**，
	// 而 f.ReqHeaders 里可能带着它。优先用真实发来的 Host，取不到才回落到 URL host。
	if hostStrategy == MirrorStrategyPreserve {
		if raw := headerValue(f.ReqHeaders, "Host"); raw != "" {
			hostHeader = raw
		}
	}

	sniStrategy := normalizeMirrorStrategy(rule.SNI)
	var sniName string
	switch sniStrategy {
	case MirrorStrategyPreserve:
		if raw := headerValue(f.ReqHeaders, "Host"); raw != "" {
			if h, _, err := net.SplitHostPort(raw); err == nil && h != "" {
				sniName = h
			} else {
				sniName = raw
			}
		}
		if sniName == "" {
			sniName = hostOnly(connectHost)
		}
	case MirrorStrategyConnect:
		sniName = hostOnly(connectHost)
	default: // MirrorStrategyMirror
		sniName = hostOnly(mirrorHost)
	}

	return &mirrorTarget{
		URL:        &final,
		HostHeader: hostHeader,
		SNI:        sniName,
		RuleID:     rule.ID,
		RuleName:   rule.Name,
	}
}

// ---------- 工具 ----------

// hostOnly 去掉 host 里的端口。
func hostOnly(h string) string {
	if v, _, err := net.SplitHostPort(h); err == nil && v != "" {
		return v
	}
	return h
}

// 注：headerValue 复用 breakpoint.go:554 的同名函数（签名一致，避免重复声明）。

// ---------- SNI：per-request DialTLSContext ----------

// mirrorSNICtxKey 是「本次请求的上游 TLS 该用哪个 SNI」的 context 键。
//
// 为什么用 context 而不是改 transport：Transport 的 SNI 取自 URL hostname，
// 没有 per-request 入口；而为每条规则 Clone 一份 transport 又会被 Clone 的
// h2 定型副作用坑到（见文件头第 2 点）。context 能一路带到拨号点，
// 和网关 mapLocal 的 withMapTarget（gate.go:543）是同一手法。
type mirrorSNICtxKey struct{}

// withMirrorSNI 把 SNI 塞进请求 context。
func withMirrorSNI(ctx context.Context, sni string) context.Context {
	return context.WithValue(ctx, mirrorSNICtxKey{}, sni)
}

// mirrorSNIFrom 取出本次请求要用的 SNI。空串表示「按 URL host 由 Go 决定」。
func mirrorSNIFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(mirrorSNICtxKey{}).(string)
	return v
}

// mirrorTLSConfig 为一次改向构造「显式指定 SNI」的 TLS 配置。
//
// 为什么需要它：http.Transport 的 ServerName 取自 URL hostname，没有 per-request
// 覆盖入口。要在「连镜像地址」的同时用「原始域名作 SNI」，只能自己握手。
//
// base 是 transport 现有的 TLSClientConfig（可能带证书采集回调 / 自定义 RootCAs /
// InsecureSkipVerify）。必须 Clone 后只改 ServerName，其余校验语义一律不动 ——
// 否则镜像会悄悄绕过用户配置的证书校验策略。
func mirrorTLSConfig(base *tls.Config, sni string) *tls.Config {
	var cfg *tls.Config
	if base != nil {
		cfg = base.Clone()
	} else {
		cfg = &tls.Config{}
	}
	cfg.ServerName = sni
	// NextProtos 置空：这条连接只服务一次改向请求，不参与 h2 协商，
	// 避免与 transport 的 h2 定型逻辑纠缠（见文件头第 2 点）。改向请求一律 h1。
	cfg.NextProtos = nil
	return cfg
}

// mirrorDialTLS 返回一个 DialTLSContext：连 dialAddr，但按 sni 握手。
//
// ⚠ 这是**全量接管** TLS 拨号：只要 transport 上设了 DialTLSContext，Go 就不再走
// DialContext + 内置 TLS 的逻辑 —— 所以本函数必须在**所有**情况下都返回一个
// **已握手完成**的 *tls.Conn，不能把裸 TCP 连接交回去（否则 Go 会拿明文当 TLS 用，
// 表现为「client sent an HTTP request to an HTTPS server」）。
//
// ⚠⚠ 必须**运行时**读 `tr.TLSClientConfig`，不能在构造时把它的值捕获进来：
// 测试与 SetUpstreamTLS/SetUpstreamProxy 都会在 transport 建好之后替换
// TLSClientConfig（典型是塞 InsecureSkipVerify 或自定义 RootCAs）。
// 若捕获旧值，那些改动就被静默丢弃 —— 实测表现是「Bad Gateway」。
//
// baseDial 是 transport 原本的 DialContext（s.dialWithMap），用它拨号可保留
// 「网关地址映射 / 本地绑定 / 超时」等既有语义 —— 这正是
// TestGate_MapLocalAddressKeepsHostAndSNI 钉住的点：映射只改「拨到哪」，Host 与 SNI 不变。
func mirrorDialTLS(tr **nethttp.Transport, baseDial func(context.Context, string, string) (net.Conn, error), hostCertFn ...func(sni, addr string) *tls.Certificate) func(context.Context, string, string) (net.Conn, error) {
	var pickCert func(sni, addr string) *tls.Certificate
	if len(hostCertFn) > 0 {
		pickCert = hostCertFn[0]
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		var raw net.Conn
		var err error
		if baseDial != nil {
			raw, err = baseDial(ctx, network, addr)
		} else {
			d := &net.Dialer{Timeout: 15 * time.Second}
			raw, err = d.DialContext(ctx, network, addr)
		}
		if err != nil {
			return nil, err
		}

		// 运行时取当前配置（可能已被 SetUpstreamTLS / 测试替换）
		var base *tls.Config
		allowH2 := false
		if tr != nil && *tr != nil {
			base = (*tr).TLSClientConfig
			allowH2 = (*tr).ForceAttemptHTTP2
		}

		mirrorSNI := mirrorSNIFrom(ctx)
		sni := mirrorSNI
		if sni == "" {
			// 非镜像请求：保持 Go 的默认语义 —— 用 addr 里的 host 作 SNI。
			if h := hostOnly(addr); h != "" {
				sni = h
			}
		}
		cfg := mirrorTLSConfig(base, sni)
		// 非镜像请求且所属 transport 启用了 HTTP/2 时恢复 ALPN 协商，
		// 避免所有普通请求因共用 DialTLSContext 被迫降级为 HTTP/1.1。
		if allowH2 && mirrorSNI == "" {
			cfg.NextProtos = []string{"h2", "http/1.1"}
		}
		// 按域名 mTLS 客户端证书：优先按 SNI / 目标主机匹配，未命中时保留全局 cfg.Certificates。
		if pickCert != nil {
			if hc := pickCert(sni, addr); hc != nil {
				certCopy := *hc
				cfg.Certificates = []tls.Certificate{certCopy}
				cfg.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
					return &certCopy, nil
				}
			}
		}
		// ：IP 目标且客户端未发 SNI ⇒ 本请求降级为「只校验证书链」。
		// 这是唯一能让「连 IP 且无域名可用」的请求通行的办法（见 upstream_identity.go）。
		//
		// ⚠ 若用户/调用方**已经**显式关了校验（sslInsecure 或测试用的 InsecureSkipVerify），
		// 就不能再强加链校验 —— 那会把「本来能通」变成「不通」（实测：4 个 SOCKS5 端到端用例
		// 因此回归）。此时保持「完全不校验」，语义与改动前一致。
		if upstreamInsecureFrom(ctx) && !(base != nil && base.InsecureSkipVerify) {
			cfg.InsecureSkipVerify = true
			cfg.VerifyConnection = chainOnlyVerifier(base)
		}
		tc := tls.Client(raw, cfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			_ = raw.Close()
			return nil, err
		}
		// IP 字面量目标不发送 SNI，Handshake 后 cs.ServerName 为空导致 VerifyConnection 回调无法按主机入缓存；
		// 此处用拨号主机兜底入缓存，保证 127.0.0.1 等 IP 目标也能拿到上游证书与告警。
		cs := tc.ConnectionState()
		if cs.ServerName == "" && sni != "" {
			recordUpstreamTLSFromState(sni, cs, cfg)
		}
		// 仅在协商非 h2 时包装响应头嗅探；h2 连接必须原样返回 *tls.Conn 以通过标准库类型断言。
		if cs.NegotiatedProtocol == "h2" {
			return tc, nil
		}
		return newH1RespOrderConn(tc), nil
	}
}

// chainOnlyVerifier 返回一个「只校验证书链、不校验主机名」的回调。
//
// InsecureSkipVerify=true 会让 Go 跳过内置校验，因此链校验必须由我们自己做，
// 否则就成了「任何证书都放行」。同时**串联**原有 VerifyConnection（TLS 采集回调），
// 保证详情页的上游证书信息照旧可用。
func chainOnlyVerifier(base *tls.Config) func(tls.ConnectionState) error {
	var roots *x509.CertPool
	var orig func(tls.ConnectionState) error
	if base != nil {
		roots = base.RootCAs
		orig = base.VerifyConnection
	}
	return func(cs tls.ConnectionState) error {
		if err := verifyChainOnly(cs, roots); err != nil {
			return err
		}
		if orig != nil {
			return orig(cs)
		}
		return nil
	}
}

// mirrorPort 推断某个 scheme 的默认端口。
func mirrorPort(scheme string) string {
	if strings.EqualFold(scheme, "https") {
		return "443"
	}
	return "80"
}

// mirrorDialAddr 把镜像 URL 转成拨号用的 host:port（补默认端口）。
func mirrorDialAddr(u *url.URL) string {
	if u == nil {
		return ""
	}
	if _, _, err := net.SplitHostPort(u.Host); err == nil {
		return u.Host
	}
	return net.JoinHostPort(hostOnly(u.Host), mirrorPort(u.Scheme))
}

// mirrorPortInt 仅用于日志/断言里把端口转成 int。
func mirrorPortInt(u *url.URL) int {
	_, p, err := net.SplitHostPort(u.Host)
	if err != nil {
		return 0
	}
	v, _ := strconv.Atoi(p)
	return v
}

// applyTo 把改向结果落到一个已构造好的出站请求上。
//
// 为什么不在 ApplyMirror 里就做完：Host 头必须覆盖**各条转发链自己算出来的值**。
// 四条链路对 Host 的计算规则各不相同（有的保留客户端原值、有的按断点改动重算、
// 有的在 h2 里用 :authority），所以只能在 outReq 成型之后统一覆盖 —— 那才是
// 「最终要发出去的那一份」。SNI 则挂在请求 context 上（见 withMirrorSNI），
// 由 transport 的 DialTLSContext 取用。
func (t *mirrorTarget) applyTo(outReq *nethttp.Request) {
	if t == nil || outReq == nil {
		return
	}
	// Host 头：按策略算好的值。空串 = 不改（保持调用方算出来的）。
	if t.HostHeader != "" {
		outReq.Host = t.HostHeader
	}
	// SNI：塞进 context，由 dialTLSForMirror 读取。
	if t.SNI != "" {
		*outReq = *outReq.WithContext(withMirrorSNI(outReq.Context(), t.SNI))
	}
}
