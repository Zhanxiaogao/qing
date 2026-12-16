package proxy

// IP 目标的上游身份修正 —— 回归测试。
//
// 这些用例钉住的是一个真实线上缺陷：CONNECT 目标是 IP 字面量时，
// Go 的 Transport 拿 IP 当上游 SNI 与证书校验名，真实站点证书没有 IP SAN
// ⇒ x509 校验失败 ⇒ 客户端收到 502。
//
// ⚠ 本文件**不设置 InsecureSkipVerify: true**。
// 既有 socks5_capture_e2e_test.go 的 newSOCKSTestProxy 为了跑自签证书把上游校验
// 整个关掉了，于是这个缺陷在 488 个测试全绿的情况下依然在现场必挂。
// 新用例必须走「真实校验」，否则等于没测。

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"testing"

	"qing/core/internal/certmgr"
)

// TestUpstreamIdentity_DomainUnchanged 钉住「域名目标零改动」。
// 这是所有其它用例的前提：本次修复绝不能影响正常域名链路。
func TestUpstreamIdentity_DomainUnchanged(t *testing.T) {
	cases := []string{
		"example.com",
		"example.com:443",
		"api.example.com:38861",
		"api.example.org",
	}
	for _, host := range cases {
		urlHost, dial, insecure := upstreamIdentity(host, "")
		if dial != "" || insecure {
			t.Errorf("host=%q 是域名，不应产生拨号改写或降级（dial=%q insecure=%v）", host, dial, insecure)
		}
		if urlHost != hostForURL(host) {
			t.Errorf("host=%q 的 URL authority 被改成了 %q", host, urlHost)
		}
	}
}

// TestUpstreamIdentity_IPWithSNI 是 A2 类（266 条）的核心：
// 客户端连 IP 但发了 SNI ⇒ URL 换域名、拨号仍回原 IP、**不降级**。
func TestUpstreamIdentity_IPWithSNI(t *testing.T) {
	cases := []struct {
		host, sni         string
		wantURL, wantDial string
	}{
		{"203.0.113.10", "api.example.com", "api.example.com", "203.0.113.10:443"},
		{"203.0.113.10:38861", "gateway.example.com", "gateway.example.com:38861", "203.0.113.10:38861"},
		{"203.0.113.20:38861", "gateway.example.com", "gateway.example.com:38861", "203.0.113.20:38861"},
		// SNI 带尾点（RFC 允许）应被规整
		{"198.51.100.30", "cdn.example.net.", "cdn.example.net", "198.51.100.30:443"},
	}
	for _, c := range cases {
		urlHost, dial, insecure := upstreamIdentity(c.host, c.sni)
		if insecure {
			t.Errorf("host=%q sni=%q 有域名可用，不应降级", c.host, c.sni)
		}
		if urlHost != c.wantURL {
			t.Errorf("host=%q sni=%q URL authority = %q，期望 %q", c.host, c.sni, urlHost, c.wantURL)
		}
		if dial != c.wantDial {
			t.Errorf("host=%q sni=%q 拨号目标 = %q，期望 %q", c.host, c.sni, dial, c.wantDial)
		}
	}
}

// TestUpstreamIdentity_IPWithoutSNI 是 A1 类（63 条真 502）的核心：
// 连 IP 且没有域名可用 ⇒ 只能降级（但拨号目标不变，仍是那个 IP）。
func TestUpstreamIdentity_IPWithoutSNI(t *testing.T) {
	cases := []struct{ host, sni string }{
		{"203.0.113.20:38861", ""},
		{"203.0.113.40:38861", ""},
		{"203.0.113.10", ""},
		// SNI 本身就是 IP ⇒ 与没有等价（拿 IP 校验 IP 一样会失败）
		{"203.0.113.10", "203.0.113.10"},
		{"203.0.113.10", "  "},
	}
	for _, c := range cases {
		urlHost, dial, insecure := upstreamIdentity(c.host, c.sni)
		if !insecure {
			t.Errorf("host=%q sni=%q 无域名可用，应降级校验", c.host, c.sni)
		}
		if dial != "" {
			t.Errorf("host=%q 无 SNI 时不应改写拨号目标，实际 %q", c.host, dial)
		}
		if urlHost != hostForURL(c.host) {
			t.Errorf("host=%q URL authority 不应改变，实际 %q", c.host, urlHost)
		}
	}
}

// TestUpstreamIdentity_IPv6 覆盖 IPv6 字面量（SocksDroid 开 IPv6 时会遇到）。
func TestUpstreamIdentity_IPv6(t *testing.T) {
	// 有 SNI：换域名，拨号回原 IPv6
	urlHost, dial, insecure := upstreamIdentity("[2400:3200::1]:443", "example.com")
	if insecure {
		t.Error("IPv6 + SNI 不应降级")
	}
	if urlHost != "example.com" {
		t.Errorf("URL authority = %q，期望 example.com", urlHost)
	}
	if dial != "[2400:3200::1]:443" {
		t.Errorf("拨号目标 = %q，期望 [2400:3200::1]:443", dial)
	}

	// 无 SNI：降级
	_, _, insecure = upstreamIdentity("[2400:3200::1]:443", "")
	if !insecure {
		t.Error("IPv6 无 SNI 应降级")
	}
}

// TestApplyUpstreamIdentity_RewritesURL 验证 f.URL 真的被改写，且路径/查询保留。
func TestApplyUpstreamIdentity_RewritesURL(t *testing.T) {
	f := &Flow{URL: "https://203.0.113.10:38861/gateway/interface?x=1&y=2"}
	dial, insecure := applyUpstreamIdentity(f, "203.0.113.10:38861", "gateway.example.com", "203.0.113.10:38861")
	if insecure {
		t.Error("有 SNI 不应降级")
	}
	want := "https://gateway.example.com:38861/gateway/interface?x=1&y=2"
	if f.URL != want {
		t.Errorf("f.URL = %q，期望 %q", f.URL, want)
	}
	if dial != "203.0.113.10:38861" {
		t.Errorf("拨号目标 = %q", dial)
	}
}

// TestApplyUpstreamIdentity_NotesOnInsecure 钉住「不许静默降级」：
// 降级必须在会话里留下可见说明（项目原则：界面不能撒谎）。
func TestApplyUpstreamIdentity_NotesOnInsecure(t *testing.T) {
	f := &Flow{URL: "https://203.0.113.20:38861/gateway/interface"}
	_, insecure := applyUpstreamIdentity(f, "203.0.113.20:38861", "", "203.0.113.20:38861")
	if !insecure {
		t.Fatal("应降级")
	}
	if len(f.Notes) == 0 {
		t.Fatal("降级必须在会话备注里标注，不能静默改变行为")
	}
	found := false
	for _, n := range f.Notes {
		if len(n) > 0 {
			found = true
		}
	}
	if !found {
		t.Error("备注内容为空")
	}
}

// TestApplyUpstreamIdentity_NilFlow 确保 f 为 nil 时不 panic（各路径都可能传 nil）。
func TestApplyUpstreamIdentity_NilFlow(t *testing.T) {
	dial, insecure := applyUpstreamIdentity(nil, "203.0.113.10", "", "203.0.113.10")
	if !insecure {
		t.Error("IP 无 SNI 应降级")
	}
	if dial != "" {
		t.Errorf("不应有拨号改写，实际 %q", dial)
	}
}

// TestVerifyChainOnly 验证降级**不等于完全不校验**：
// 无受信根时必须失败，有受信根时必须通过。
func TestVerifyChainOnly(t *testing.T) {
	// 用测试自带的叶子证书构造 ConnectionState。
	leaf := mustTestLeaf(t)
	empty := x509.NewCertPool() // 空根池：任何链都验不过

	cs := tlsConnStateWith(leaf)
	if err := verifyChainOnly(cs, empty); err == nil {
		t.Error("空根池下不应通过（降级 ≠ 不校验链）")
	}

	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	if err := verifyChainOnly(cs, roots); err != nil {
		t.Errorf("受信根下应通过，实际: %v", err)
	}
}

// TestVerifyChainOnly_NoPeerCert 无证书时必须报错，不能放行。
func TestVerifyChainOnly_NoPeerCert(t *testing.T) {
	if err := verifyChainOnly(tlsConnStateWith(nil), nil); err == nil {
		t.Error("上游未提供证书时不应通过")
	}
}

// TestUpstreamIdentity_RealWorldHosts 用「IP 目标 + 有/无 SNI」两类真实形态做一轮回归。
// 这些组合取自 的历史库统计（360 条 A 类会话），域名已脱敏。
func TestUpstreamIdentity_RealWorldHosts(t *testing.T) {
	// 有 SNI 的组合（真实形态：客户端连 CDN 的 IP，但 ClientHello 带域名）
	withSNI := map[string]string{
		"198.51.100.30": "cdn.example.net",
		"198.51.100.31": "static.example.org",
		"198.51.100.32": "logs.example.com",
	}
	for ip, sni := range withSNI {
		urlHost, dial, insecure := upstreamIdentity(ip, sni)
		if insecure {
			t.Errorf("%s/%s 不应降级", ip, sni)
		}
		if urlHost != sni {
			t.Errorf("%s URL authority = %q，期望 %q", ip, urlHost, sni)
		}
		if dial == "" {
			t.Errorf("%s 应保留原 IP 拨号", ip)
		}
	}

	// 无 SNI 的组合（真实形态：客户端连 IP 且不发 SNI）
	noSNI := []string{"203.0.113.20:38861", "203.0.113.40:38861", "203.0.113.50"}
	for _, h := range noSNI {
		if _, _, insecure := upstreamIdentity(h, ""); !insecure {
			t.Errorf("%s 无 SNI 应降级", h)
		}
	}
}

// TestApplyUpstreamIdentity_DoesNotOverrideMirror 钉住复核Gap 1：
// applyUpstreamIdentity 在 ApplyMirror / ApplyScriptRequest **之后**执行，
// 那两者都能把 f.URL 改成**另一个 IP 字面量**。
// 若用「当前 host 是不是 IP」当判据，就会把改向目标静默丢弃 —— 必须按
// 「URL 是否仍等于原始 authority」判断。
func TestApplyUpstreamIdentity_DoesNotOverrideMirror(t *testing.T) {
	const orig = "203.0.113.10:443"

	// ① 镜像把 URL 改成了**另一个域名**
	f := &Flow{URL: "https://mirror.example.net/path?q=1"}
	dial, insecure := applyUpstreamIdentity(f, "203.0.113.10:443", "orig.example.com", orig)
	if f.URL != "https://mirror.example.net/path?q=1" {
		t.Errorf("镜像改向被覆盖了：%q", f.URL)
	}
	if dial != "" || insecure {
		t.Errorf("镜像已生效时不应再干预（dial=%q insecure=%v）", dial, insecure)
	}

	// ② 镜像/脚本把 URL 改成了**另一个 IP 字面量**（Gap 1 的原始漏测场景）
	f2 := &Flow{URL: "https://198.51.100.40:8080/inner"}
	dial2, insecure2 := applyUpstreamIdentity(f2, "203.0.113.10:443", "orig.example.com", orig)
	if f2.URL != "https://198.51.100.40:8080/inner" {
		t.Errorf("改到另一个 IP 时被覆盖了：%q", f2.URL)
	}
	if dial2 != "" || insecure2 {
		t.Errorf("改到另一个 IP 时不应再干预（dial=%q insecure=%v）", dial2, insecure2)
	}

	// ③ 反向保护：URL 没被改过时，必须正常改写（别把功能改没了）
	f3 := &Flow{URL: "https://203.0.113.10:443/x"}
	dial3, _ := applyUpstreamIdentity(f3, "203.0.113.10:443", "orig.example.com", orig)
	if f3.URL != "https://orig.example.com:443/x" && f3.URL != "https://orig.example.com/x" {
		t.Errorf("未被改向时应改写 URL，实际 %q", f3.URL)
	}
	if dial3 == "" {
		t.Error("未被改向时应给出拨号目标")
	}
}

// ---- 测试辅助 ----

// mustTestLeaf 生成一张自签叶子证书（只用于链校验逻辑测试）。
func mustTestLeaf(t *testing.T) *x509.Certificate {
	t.Helper()
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	leaf, err := cm.LeafCert("chain-only.example.com")
	if err != nil {
		t.Fatalf("签发测试证书失败: %v", err)
	}
	c, perr := x509.ParseCertificate(leaf.Certificate[0])
	if perr != nil {
		t.Fatalf("解析测试证书失败: %v", perr)
	}
	return c
}

// tlsConnStateWith 用给定证书构造一个最小 ConnectionState。
func tlsConnStateWith(c *x509.Certificate) tls.ConnectionState {
	if c == nil {
		return tls.ConnectionState{}
	}
	return tls.ConnectionState{PeerCertificates: []*x509.Certificate{c}}
}

// 确保 net 包被使用（IPv6 用例依赖 JoinHostPort 的方括号语义）。
var _ = net.JoinHostPort
