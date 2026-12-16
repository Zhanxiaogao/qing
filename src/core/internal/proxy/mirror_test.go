package proxy

// 镜像「改向」语义 + 三组策略的单测。
//
// 背景：镜像语义从「异步复制一份」改成「域名映射 / 整体重定向」，
// 原先 ext_test.go 里那 4 条测试钉的正是**复制**语义，已随语义一起重写（见本文件）。
// 改向的理由与三策略的可实现性，见 internal/proxy/mirror.go 文件头。
//
// 测试分组：
// A. 改向基本行为（命中/未命中/非法目标/不改 f.Error）
// B. Host 头三策略
// C. SNI 三策略
// D. 证书CN 策略的校验（只有 preserve 可实现）
// E. 端到端：真起一个上游，验证请求真的打到了镜像目标

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// mirrorTestServer 造一个「镜像总开关打开」的测试 Server。
func mirrorTestServer(t *testing.T) *Server {
	t.Helper()
	s := extTestServer(t)
	s.SetExtConfig(&ExtConfig{MirrorEnabled: true})
	return s
}

// ---------------------------------------------------------------------------
// A. 改向基本行为
// ---------------------------------------------------------------------------

// A1：命中规则后，f.URL 被改写成镜像目标（保留原 path 与 query）。
func TestMirror_RewritesURL(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "http://mirror.local:8080/base",
	}})

	f := makeFlow("f", "GET", "http://a.com/api/echo?a=1&b=2")
	tgt := s.ApplyMirror(f, nil)

	if tgt == nil {
		t.Fatal("命中规则应返回改向目标")
	}
	u, err := url.Parse(f.URL)
	if err != nil {
		t.Fatalf("改向后的 f.URL 非法：%v", err)
	}
	if u.Host != "mirror.local:8080" {
		t.Errorf("目标 host = %q，期望 mirror.local:8080", u.Host)
	}
	// 目标自带的 /base 作前缀，原 path 接在后面
	if u.Path != "/base/api/echo" {
		t.Errorf("目标 path = %q，期望 /base/api/echo", u.Path)
	}
	if u.RawQuery != "a=1&b=2" {
		t.Errorf("query = %q，期望 a=1&b=2", u.RawQuery)
	}
	// 拦截器明细必须打上（列表里要能看到命中了镜像）
	if !hasStr(f.Interceptors, ExtKindMirror) {
		t.Errorf("应打 mirror 标记，实际 %v", f.Interceptors)
	}
}

// A2：未命中规则时，f.URL 一个字都不能变，也不能打标记。
func TestMirror_NoMatchKeepsURL(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /never/", Target: "http://mirror.local",
	}})

	before := "http://a.com/api/x"
	f := makeFlow("f", "GET", before)
	if tgt := s.ApplyMirror(f, nil); tgt != nil {
		t.Fatalf("未命中不该返回目标，实际 %+v", tgt)
	}
	if f.URL != before {
		t.Errorf("未命中时 f.URL 不该变：%q -> %q", before, f.URL)
	}
	if hasStr(f.Interceptors, ExtKindMirror) {
		t.Error("未命中时不该打 mirror 标记")
	}
}

// A3：总开关关着时，即使规则启用也不改向。
func TestMirror_DisabledGlobally(t *testing.T) {
	s := extTestServer(t) // 注意：不打开 MirrorEnabled
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "http://mirror.local",
	}})
	before := "http://a.com/api/x"
	f := makeFlow("f", "GET", before)
	if tgt := s.ApplyMirror(f, nil); tgt != nil {
		t.Fatal("总开关关着时不该改向")
	}
	if f.URL != before {
		t.Errorf("总开关关着时 f.URL 不该变：%q", f.URL)
	}
}

// A4：目标地址非法时**退回原目标**（不 panic、不阻断业务），且不写 f.Error。
//
// 这条替代了原来的 TestApplyMirror_InvalidTargetNoPanic。
// 语义变化：改向在主链路上，但「规则配错」只让该规则失效，不能让请求失败。
func TestMirror_InvalidTargetFallsBack(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "不是地址",
	}})
	before := "http://a.com/api/x"
	f := makeFlow("f", "GET", before)

	tgt := s.ApplyMirror(f, nil) // 不应 panic
	if tgt != nil {
		t.Fatalf("非法目标不该返回改向结果，实际 %+v", tgt)
	}
	if f.URL != before {
		t.Errorf("非法目标时应退回原 URL，实际 %q", f.URL)
	}
	if f.Error != "" {
		t.Errorf("规则配错不该把会话记成失败：%q", f.Error)
	}
}

// A5：不支持跨协议改向（https → http），应退回原目标并留日志。
//
// 约束：HTTPS 请求无法直接跨协议映射到纯 HTTP 服务（如本地 localhost 服务），
// 处理此问题请使用重写——重定向」。
func TestMirror_RejectsSchemeChange(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "http://mirror.local", // 目标是 http
	}})
	before := "https://a.com/api/x" // 原请求是 https
	f := makeFlow("f", "GET", before)

	if tgt := s.ApplyMirror(f, nil); tgt != nil {
		t.Fatal("https→http 不该改向")
	}
	if f.URL != before {
		t.Errorf("跨协议时应退回原 URL，实际 %q", f.URL)
	}
}

// A6：规则未启用（Enabled=false）时不该改向。
func TestMirror_RuleDisabled(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: false,
		Filter: "~u /api/", Target: "http://mirror.local",
	}})
	before := "http://a.com/api/x"
	f := makeFlow("f", "GET", before)
	if tgt := s.ApplyMirror(f, nil); tgt != nil {
		t.Fatal("规则未启用时不该改向")
	}
	if f.URL != before {
		t.Errorf("规则未启用时 f.URL 不该变：%q", f.URL)
	}
}

// ---------------------------------------------------------------------------
// B. Host 头三策略
// ---------------------------------------------------------------------------

// B1：Host 头默认策略 = 用镜像地址（避免对端按错误虚拟主机路由）。
func TestMirror_HostHeader_DefaultIsMirror(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "http://mirror.local:8080",
		// HeaderHost 留空 = 默认
	}})
	f := makeFlow("f", "GET", "http://a.com/api/x")
	f.ReqHeaders = [][2]string{{"Host", "a.com"}}

	tgt := s.ApplyMirror(f, nil)
	if tgt == nil {
		t.Fatal("应改向")
	}
	if tgt.HostHeader != "mirror.local:8080" {
		t.Errorf("Host 头 = %q，期望镜像地址 mirror.local:8080", tgt.HostHeader)
	}
}

// B2：Host 头 = 保留 ⇒ 用客户端真实发来的 Host。
func TestMirror_HostHeader_Preserve(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "http://mirror.local:8080",
		HeaderHost: MirrorStrategyPreserve,
	}})
	f := makeFlow("f", "GET", "http://a.com/api/x")
	f.ReqHeaders = [][2]string{{"Host", "real.example.com:8443"}}

	tgt := s.ApplyMirror(f, nil)
	if tgt == nil {
		t.Fatal("应改向")
	}
	if tgt.HostHeader != "real.example.com:8443" {
		t.Errorf("Host 头 = %q，期望保留客户端原值 real.example.com:8443", tgt.HostHeader)
	}
}

// B3：Host 头 = 用CONNECT地址 ⇒ 用原 URL 的 host。
func TestMirror_HostHeader_Connect(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "http://mirror.local:8080",
		HeaderHost: MirrorStrategyConnect,
	}})
	// 客户端发来的 Host 故意与 URL host 不同，验证策略取的是 URL（CONNECT 地址）
	f := makeFlow("f", "GET", "http://a.com:9000/api/x")
	f.ReqHeaders = [][2]string{{"Host", "something-else.com"}}

	tgt := s.ApplyMirror(f, nil)
	if tgt == nil {
		t.Fatal("应改向")
	}
	if tgt.HostHeader != "a.com:9000" {
		t.Errorf("Host 头 = %q，期望 CONNECT 地址 a.com:9000", tgt.HostHeader)
	}
}

// ---------------------------------------------------------------------------
// C. SNI 三策略
// ---------------------------------------------------------------------------

// C1：SNI 默认 = 用镜像域名（镜像域名与真实域名通常不是同一张证书）。
func TestMirror_SNI_DefaultIsMirror(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "https://mirror.local:8443",
	}})
	f := makeFlow("f", "GET", "https://a.com/api/x")

	tgt := s.ApplyMirror(f, nil)
	if tgt == nil {
		t.Fatal("应改向")
	}
	if tgt.SNI != "mirror.local" {
		t.Errorf("SNI = %q，期望镜像域名 mirror.local", tgt.SNI)
	}
}

// C2：SNI = 保留 ⇒ 用原始域名（不带端口）。
func TestMirror_SNI_Preserve(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "https://mirror.local:8443",
		SNI: MirrorStrategyPreserve,
	}})
	f := makeFlow("f", "GET", "https://a.com:9443/api/x")

	tgt := s.ApplyMirror(f, nil)
	if tgt == nil {
		t.Fatal("应改向")
	}
	if tgt.SNI != "a.com" {
		t.Errorf("SNI = %q，期望保留原域名 a.com（不带端口）", tgt.SNI)
	}
}

// C3：SNI = 用CONNECT地址 ⇒ 用原 URL 的 host（去端口）。
func TestMirror_SNI_Connect(t *testing.T) {
	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "https://mirror.local:8443",
		SNI: MirrorStrategyConnect,
	}})
	f := makeFlow("f", "GET", "https://origin.example.com/api/x")

	tgt := s.ApplyMirror(f, nil)
	if tgt == nil {
		t.Fatal("应改向")
	}
	if tgt.SNI != "origin.example.com" {
		t.Errorf("SNI = %q，期望 CONNECT 域名 origin.example.com", tgt.SNI)
	}
}

// ---------------------------------------------------------------------------
// D. 证书CN 策略校验
// ---------------------------------------------------------------------------

// D1：证书CN = preserve 是可接受的（也是唯一可实现的）。
func TestValidateMirrorStrategy_CertCNPreserveOK(t *testing.T) {
	if err := ValidateMirrorStrategy("", "", MirrorStrategyPreserve); err != nil {
		t.Fatalf("preserve 应可接受，实际报错：%v", err)
	}
	if err := ValidateMirrorStrategy("", "", ""); err != nil {
		t.Fatalf("空值应收敛为默认（preserve），实际报错：%v", err)
	}
}

// D2：证书CN 配成 connect/mirror 必须被拒绝 —— 否则就是「存下来但永不生效」的开关。
func TestValidateMirrorStrategy_CertCNOthersRejected(t *testing.T) {
	for _, v := range []string{MirrorStrategyConnect, MirrorStrategyMirror} {
		if err := ValidateMirrorStrategy("", "", v); err == nil {
			t.Errorf("证书CN=%q 应被拒绝（当前实现无法做到）", v)
		}
	}
}

// D3：Host/SNI 三个取值都应可接受。
func TestValidateMirrorStrategy_HostAndSNIAcceptAll(t *testing.T) {
	for _, v := range []string{MirrorStrategyPreserve, MirrorStrategyConnect, MirrorStrategyMirror} {
		if err := ValidateMirrorStrategy(v, v, MirrorStrategyPreserve); err != nil {
			t.Errorf("Host=%q SNI=%q 应可接受，实际：%v", v, v, err)
		}
	}
}

// ---------------------------------------------------------------------------
// E. 端到端：请求真的打到了镜像目标
// ---------------------------------------------------------------------------

// E1：请求一个**不存在**的域名，规则把它改向到镜像目标 —— 验证改向真的接管了请求。
//
// 为什么用不存在的域名：这是「改向」与「复制」最本质的判据。
// - 复制：原请求仍要发往原域名 ⇒ 域名不存在会直接 DNS 失败，客户端拿不到响应。
// - 改向：请求在拨号前就被改写到镜像目标 ⇒ 域名存不存在都无所谓，客户端拿到镜像的响应。
//
// ⚠ 不能用 127.0.0.1 当「原目标」：那段地址被 isLocalHost 判为本地，
// 会走 passthroughHTTP（完全透传、不跑任何规则），这是既有设计（避免界面自身
// 的 API 请求污染列表），见 proxy.go 的 isLocalHost 注释。
func TestMirror_EndToEnd_RedirectsToTarget(t *testing.T) {
	var mirrorHits int32
	var mu sync.Mutex
	var gotPath, gotHost, gotQuery string

	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&mirrorHits, 1)
		mu.Lock()
		gotPath, gotHost, gotQuery = r.URL.Path, r.Host, r.URL.RawQuery
		mu.Unlock()
		w.WriteHeader(200)
		_, _ = w.Write([]byte("mirror"))
	}))
	defer mirror.Close()

	s := mirrorTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~d mirror-probe.test", // 这个域名在 DNS 里不存在
		Target: mirror.URL,
	}})

	proxyAddr := startProxy(t, s)
	client := proxyClient(t, proxyAddr)

	resp, err := client.Get("http://mirror-probe.test/api/echo?a=1")
	if err != nil {
		t.Fatalf("改向生效时不该失败（原域名不存在也能改向）：%v", err)
	}
	body := make([]byte, 32)
	n, _ := resp.Body.Read(body)
	_ = resp.Body.Close()
	got := string(body[:n])

	time.Sleep(150 * time.Millisecond)

	if atomic.LoadInt32(&mirrorHits) != 1 {
		t.Errorf("镜像目标应收到 1 次请求，实际 %d", mirrorHits)
	}
	if got != "mirror" {
		t.Errorf("客户端应拿到镜像目标的响应，实际 %q", got)
	}
	mu.Lock()
	p, h, q := gotPath, gotHost, gotQuery
	mu.Unlock()
	if p != "/api/echo" {
		t.Errorf("镜像目标收到的 path = %q，期望 /api/echo", p)
	}
	if q != "a=1" {
		t.Errorf("镜像目标收到的 query = %q，期望 a=1", q)
	}
	// 默认 Host 策略 = 用镜像地址
	if h == "" || strings.Contains(h, "mirror-probe.test") {
		t.Errorf("Host 头不该是原始域名，实际 %q", h)
	}
}
