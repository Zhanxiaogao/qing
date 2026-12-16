package uisrv

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"qing/core/internal/proxy"
)

// newSSLTestServer 造一个只带配置目录的 Server（走 QING_CONFIG_DIR 隔离）。
func newSSLTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	return newAIServerIn(t, dir), dir
}

// ① GET 默认配置：两个内置 profile + 选中 include-all + 开
func TestSSLProxyingAPI_GetDefault(t *testing.T) {
	a, _ := newSSLTestServer(t)
	rec := httptest.NewRecorder()
	a.handleSSLProxying(rec, httptest.NewRequest(http.MethodGet, "/api/sslproxying", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var got proxy.SSLProxyingConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Profiles) != 2 {
		t.Fatalf("应有 2 个内置 profile，实际 %d", len(got.Profiles))
	}
	if got.Index != 0 || !got.IsEnabled {
		t.Errorf("默认 index=%d isEnabled=%v，期望 0/true", got.Index, got.IsEnabled)
	}
	if got.Profiles[0].ID != proxy.SSLInternalIncludeAllID {
		t.Errorf("第 0 个应是 include-all，实际 %q", got.Profiles[0].ID)
	}
}

// ② PUT 落盘并在新 Server 上能读回（验证 json 文件真的写了）
func TestSSLProxyingAPI_PutPersists(t *testing.T) {
	a, dir := newSSLTestServer(t)

	base := proxy.DefaultSSLProxyingConfig()
	in := base
	in.Profiles = append(append([]proxy.SSLProxyingProfile{}, base.Profiles...), proxy.SSLProxyingProfile{
		ID: "p1", Name: "只解密内网", Mode: proxy.SSLModeInclude, Rules: []string{"*.corp.local"},
	})
	in.Index = len(in.Profiles) - 1
	in.IsEnabled = true
	body, _ := json.Marshal(in)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/sslproxying", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	a.handleSSLProxying(rec, req)
	if rec.Code != 200 {
		t.Fatalf("PUT status = %d; body=%s", rec.Code, rec.Body.String())
	}

	// 文件存在
	p := filepath.Join(dir, sslProxyingFileName)
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("sslproxying.json 未落盘: %v", err)
	}

	// 新 Server 能读回
	a2 := newAIServerIn(t, dir)
	rec2 := httptest.NewRecorder()
	a2.handleSSLProxying(rec2, httptest.NewRequest(http.MethodGet, "/api/sslproxying", nil))
	var got proxy.SSLProxyingConfig
	if err := json.Unmarshal(rec2.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Profiles) != len(in.Profiles) || got.Profiles[len(got.Profiles)-1].ID != "p1" {
		t.Fatalf("读回不对: %+v", got)
	}
	p1 := got.Profiles[len(got.Profiles)-1]
	if p1.Mode != proxy.SSLModeInclude {
		t.Errorf("mode 丢失: %q", p1.Mode)
	}
	if len(p1.Rules) != 1 || p1.Rules[0] != "*.corp.local" {
		t.Errorf("rules 丢失: %v", p1.Rules)
	}
}

// ③ PUT 非法配置要被拒（先校验后落地）
func TestSSLProxyingAPI_PutRejectsInvalid(t *testing.T) {
	a, _ := newSSLTestServer(t)
	cases := []string{
		`{"profiles":[],"index":0,"isEnabled":true}`,
		`{"profiles":[{"id":"a","mode":"bogus"}],"index":0,"isEnabled":true}`,
		`{"profiles":[{"id":"","mode":"include"}],"index":0,"isEnabled":true}`,
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/sslproxying", bytes.NewReader([]byte(c)))
		req.Header.Set("Content-Type", "application/json")
		a.handleSSLProxying(rec, req)
		if rec.Code != 400 {
			t.Errorf("非法配置应 400，实际 %d（%s）", rec.Code, c)
		}
	}
}

// ④ PUT 未知字段要被拒（DisallowUnknownFields，防前端拼错字段静默失效）
func TestSSLProxyingAPI_RejectsUnknownField(t *testing.T) {
	a, _ := newSSLTestServer(t)
	bad := `{"profiles":[{"id":"a","mode":"include"}],"index":0,"isEnabled":true,"typo":1}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/sslproxying", bytes.NewReader([]byte(bad)))
	req.Header.Set("Content-Type", "application/json")
	a.handleSSLProxying(rec, req)
	if rec.Code != 400 {
		t.Errorf("未知字段应 400，实际 %d", rec.Code)
	}
}

// ⑤ 迁移：旧 ignoreHosts → exclude profile，且 config.json 里的字段被删掉
//
// ⚠ 注意：迁移发生在 Server **构造时**（见 uisrv.go 的 New 里那次调用），
// 所以这里不能「先造 Server 再手动调 migrate」——那时 sslproxying.json 已存在，
// 第二次调用会正确地返回 false（这正是「不重复迁移」的保证，见 ⑥）。
// 正确验法：造 Server 之前先把带 ignoreHosts 的 config.json 摆好，然后**只看构造结果**。
func TestSSLProxyingAPI_MigrateIgnoreHosts(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)

	cfgPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfgPath,
		[]byte(`{"port":9000,"ignoreHosts":"*.pinned.com,internal.local"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// 构造即触发 loadConfig + 迁移
	a := newAIServerIn(t, dir)

	// 1) sslproxying.json 里应多了一个 exclude profile
	s := a.loadSSLProxying()
	var found *proxy.SSLProxyingProfile
	for i := range s.Cfg.Profiles {
		if s.Cfg.Profiles[i].ID == "migrated-ignore-hosts" {
			found = &s.Cfg.Profiles[i]
		}
	}
	if found == nil {
		t.Fatalf("迁移后的 profile 不存在；profiles=%+v", s.Cfg.Profiles)
	}
	if found.Mode != proxy.SSLModeExclude {
		t.Errorf("迁移应使用 exclude 模式，实际 %q", found.Mode)
	}
	if len(found.Rules) != 2 {
		t.Errorf("应迁移 2 条规则，实际 %v", found.Rules)
	}
	if s.Cfg.Index != len(s.Cfg.Profiles)-1 {
		t.Errorf("迁移后应选中新 profile，实际 index=%d", s.Cfg.Index)
	}

	// 2) 语义等价：命中旧列表的域名现在应当绕行
	if s.Cfg.Decide("api.pinned.com") {
		t.Error("迁移后 *.pinned.com 仍应绕行")
	}
	if !s.Cfg.Decide("other.com") {
		t.Error("迁移后非命中域名应解密")
	}

	// 3) config.json 里的 ignoreHosts 已删，其它字段保留
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if _, ok := m["ignoreHosts"]; ok {
		t.Error("config.json 里的 ignoreHosts 应被删除")
	}
	if _, ok := m["port"]; !ok {
		t.Error("其它字段不该被误删")
	}
}

// ⑥ 已有 sslproxying.json 时不再迁移（用户现配置优先）
func TestSSLProxyingAPI_NoMigrateWhenFileExists(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)

	// 先写一份 sslproxying.json
	exist := proxy.DefaultSSLProxyingConfig()
	exist.Profiles = append(exist.Profiles, proxy.SSLProxyingProfile{
		ID: "user-own", Name: "用户自己的", Mode: proxy.SSLModeInclude, Rules: []string{"x.com"},
	})
	exist.Index = 2
	raw, _ := json.Marshal(exist)
	if err := os.WriteFile(filepath.Join(dir, sslProxyingFileName), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	a := newAIServerIn(t, dir)
	a.sslmu.Lock()
	migrated := a.migrateIgnoreHostsLocked("*.pinned.com")
	a.sslmu.Unlock()

	if migrated {
		t.Error("已有 sslproxying.json 时不应迁移")
	}
	s := a.loadSSLProxying()
	if s.Cfg.Index != 2 {
		t.Errorf("用户配置被改了：index=%d", s.Cfg.Index)
	}
	for _, p := range s.Cfg.Profiles {
		if p.ID == "migrated-ignore-hosts" {
			t.Error("不应插入迁移 profile")
		}
	}
}

// ⑦ 空 ignoreHosts 不迁移
func TestSSLProxyingAPI_NoMigrateWhenEmpty(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)
	a := newAIServerIn(t, dir)
	a.sslmu.Lock()
	migrated := a.migrateIgnoreHostsLocked("   ,  ;  ")
	a.sslmu.Unlock()
	if migrated {
		t.Error("空列表不应迁移")
	}
}

// ⑧ 下发内核：PUT 之后 srv 侧能读到新配置
func TestSSLProxyingAPI_AppliesToKernel(t *testing.T) {
	a, _ := newSSLTestServer(t)
	base := proxy.DefaultSSLProxyingConfig()
	in := base
	in.Profiles = append(append([]proxy.SSLProxyingProfile{}, base.Profiles...), proxy.SSLProxyingProfile{
		ID: "only-a", Name: "只解密 a", Mode: proxy.SSLModeInclude, Rules: []string{"a.com"},
	})
	in.Index = len(in.Profiles) - 1
	in.IsEnabled = true
	body, _ := json.Marshal(in)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/sslproxying", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	a.handleSSLProxying(rec, req)
	if rec.Code != 200 {
		t.Fatalf("PUT 失败: %s", rec.Body.String())
	}

	got := a.srv.SSLProxying()
	if got == nil {
		t.Fatal("内核侧没拿到配置")
	}
	if !a.srv.ShouldDecrypt("a.com") {
		t.Error("a.com 应解密")
	}
	if a.srv.ShouldDecrypt("b.com") {
		t.Error("b.com 应绕行")
	}
}

// ⑨ 自动绕行 HTTP API：GET / DELETE(单条 & 清空) / POST(promote 转永久策略)
func TestSSLAutoBypassAPI_GetDeletePromote(t *testing.T) {
	a, _ := newSSLTestServer(t)
	sub := a.subscribeConfigChanged()
	defer a.unsubscribeConfigChanged(sub)

	// 默认关闭，验证开启后再进行后续 API 链路测试。
	if a.srv.AutoBypassEnabled() {
		t.Fatal("默认应关闭自动绕行")
	}
	cfg := proxy.DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	a.srv.SetSSLProxying(&cfg)

	a.srv.RecordTLSFailure("store.apple.com", errors.New("remote error: tls: bad certificate"), true)
	a.srv.RecordTLSFailure("cdn.pinned.io", errors.New("remote error: tls: unknown ca"), true)

	// GET 返回 enabled=true、silentPin=false 与 2 条临时绕行
	rec := httptest.NewRecorder()
	a.handleSSLAutoBypass(rec, httptest.NewRequest(http.MethodGet, "/api/sslproxying/autobypass", nil))
	if rec.Code != 200 {
		t.Fatalf("GET status = %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Enabled   bool                    `json:"enabled"`
		SilentPin bool                    `json:"silentPin"`
		Items     []proxy.AutoBypassEntry `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Enabled || got.SilentPin || len(got.Items) != 2 {
		t.Fatalf("GET 返回异常: %+v", got)
	}

	// DELETE ?host= 移除单条并广播 ssl
	recDel := httptest.NewRecorder()
	a.handleSSLAutoBypass(recDel, httptest.NewRequest(http.MethodDelete, "/api/sslproxying/autobypass?host=cdn.pinned.io", nil))
	if recDel.Code != 200 {
		t.Fatalf("DELETE host status = %d", recDel.Code)
	}
	if ev := waitConfigEvent(t, sub); ev.Domain != "ssl" {
		t.Fatalf("DELETE host broadcast = %q", ev.Domain)
	}
	if len(a.srv.AutoBypassList()) != 1 {
		t.Fatalf("移除后应剩 1 条，实际 %d", len(a.srv.AutoBypassList()))
	}

	// POST promote：当前是内置「全部拦截」⇒ 新建「自动绕行转永久」exclude 策略并激活，同时移出临时表
	recProm := httptest.NewRecorder()
	a.handleSSLAutoBypass(recProm, httptest.NewRequest(http.MethodPost, "/api/sslproxying/autobypass",
		strings.NewReader(`{"action":"promote","host":"store.apple.com:443"}`)))
	if recProm.Code != 200 {
		t.Fatalf("POST promote status = %d: %s", recProm.Code, recProm.Body.String())
	}
	if ev := waitConfigEvent(t, sub); ev.Domain != "ssl" {
		t.Fatalf("promote broadcast = %q", ev.Domain)
	}
	if len(a.srv.AutoBypassList()) != 0 {
		t.Fatalf("转永久后临时表应清空，实际 %d", len(a.srv.AutoBypassList()))
	}
	if a.srv.ShouldDecrypt("store.apple.com") {
		t.Fatal("转永久后 store.apple.com 应永久绕行")
	}
	a.sslmu.Lock()
	act := a.loadSSLProxying().Cfg.Active()
	profileCount := len(a.loadSSLProxying().Cfg.Profiles)
	a.sslmu.Unlock()
	if act == nil || act.Name != autoBypassPromoteProfileName || act.Mode != proxy.SSLModeExclude {
		t.Fatalf("激活策略不对: %+v", act)
	}

	// 再次 promote 另一域名：当前已是自定义 exclude 策略 ⇒ 直接追加而不新建重复策略
	a.srv.RecordTLSFailure("auth.apple.com", errors.New("remote error: tls: bad certificate"), true)
	recProm2 := httptest.NewRecorder()
	a.handleSSLAutoBypass(recProm2, httptest.NewRequest(http.MethodPost, "/api/sslproxying/autobypass",
		strings.NewReader(`{"action":"promote","host":"auth.apple.com"}`)))
	if recProm2.Code != 200 {
		t.Fatalf("第二次 promote status = %d", recProm2.Code)
	}
	_ = waitConfigEvent(t, sub)
	a.sslmu.Lock()
	profileCount2 := len(a.loadSSLProxying().Cfg.Profiles)
	act2 := a.loadSSLProxying().Cfg.Active()
	a.sslmu.Unlock()
	if profileCount2 != profileCount {
		t.Fatalf("不应新建重复策略: before=%d after=%d", profileCount, profileCount2)
	}
	if len(act2.Rules) != 2 || a.srv.ShouldDecrypt("auth.apple.com") {
		t.Fatalf("第二次 promote 未追加生效: %+v", act2)
	}

	// DELETE ?all=1 清空全部
	a.srv.RecordTLSFailure("temp1.example.com", errors.New("remote error: tls: bad certificate"), true)
	a.srv.RecordTLSFailure("temp2.example.com", errors.New("remote error: tls: bad certificate"), true)
	recAll := httptest.NewRecorder()
	a.handleSSLAutoBypass(recAll, httptest.NewRequest(http.MethodDelete, "/api/sslproxying/autobypass?all=1", nil))
	if recAll.Code != 200 {
		t.Fatalf("DELETE all status = %d", recAll.Code)
	}
	_ = waitConfigEvent(t, sub)
	if len(a.srv.AutoBypassList()) != 0 {
		t.Fatalf("DELETE all 后应为 0，实际 %d", len(a.srv.AutoBypassList()))
	}
}

// 自动绕行已升级为「设备 + 域名」主键：下面两个联动用例仍按域名验证链路，
// 因此统一走「不限设备」的记录入口（devID 空串），并显式打开默认关闭的父域联动。
func enableAutoBypassPromoteParentForTest(t *testing.T, a *Server) {
	t.Helper()
	cfg := proxy.DefaultSSLProxyingConfig()
	on := true
	cfg.AutoBypassOnFail = &on
	cfg.AutoBypassPromoteParent = &on
	a.srv.SetSSLProxying(&cfg)
}

func recordAutoBypassCertAlert(t *testing.T, a *Server, host string) {
	t.Helper()
	if !a.srv.RecordTLSFailureDevice("", host, errors.New("remote error: tls: bad certificate"), true) {
		t.Fatalf("记录自动绕行失败: %s", host)
	}
}

// ⑩ 自动绕行通配符联动 API：GET ?host= 命中 *.parent、DELETE ?host=&match=1 移出、POST promote *.parent
func TestSSLAutoBypassAPI_WildcardMatchDeleteAndPromote(t *testing.T) {
	a, _ := newSSLTestServer(t)
	sub := a.subscribeConfigChanged()
	defer a.unsubscribeConfigChanged(sub)
	// 父域联动默认关：本用例验证联动链路，显式打开。
	enableAutoBypassPromoteParentForTest(t, a)

	// 同一父域 3 个不同子域触发失败 ⇒ 晋升 *.mzstatic.com
	recordAutoBypassCertAlert(t, a, "a1.mzstatic.com")
	recordAutoBypassCertAlert(t, a, "a2.mzstatic.com")
	recordAutoBypassCertAlert(t, a, "ax.mzstatic.com")

	// GET ?host=a3.mzstatic.com 应返回 matched=*.mzstatic.com（不递增 BypassCount）
	rec := httptest.NewRecorder()
	a.handleSSLAutoBypass(rec, httptest.NewRequest(http.MethodGet, "/api/sslproxying/autobypass?host=a3.mzstatic.com", nil))
	if rec.Code != 200 {
		t.Fatalf("GET ?host= status = %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Enabled bool                    `json:"enabled"`
		Items   []proxy.AutoBypassEntry `json:"items"`
		Matched *proxy.AutoBypassEntry  `json:"matched"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Matched == nil || got.Matched.Host != "*.mzstatic.com" {
		t.Fatalf("GET ?host= matched = %+v, want *.mzstatic.com", got.Matched)
	}
	if got.Matched.BypassCount != 0 {
		t.Fatalf("只读查询不应递增 BypassCount, got %d", got.Matched.BypassCount)
	}

	// GET ?host=other.example.com 未命中应返回 matched=null
	recMiss := httptest.NewRecorder()
	a.handleSSLAutoBypass(recMiss, httptest.NewRequest(http.MethodGet, "/api/sslproxying/autobypass?host=other.example.com", nil))
	var miss struct {
		Matched *proxy.AutoBypassEntry `json:"matched"`
	}
	if err := json.Unmarshal(recMiss.Body.Bytes(), &miss); err != nil {
		t.Fatal(err)
	}
	if miss.Matched != nil {
		t.Fatalf("未命中域名应返回 matched=null, got %+v", miss.Matched)
	}

	// DELETE ?host=a3.mzstatic.com&match=1 应移出命中的 *.mzstatic.com
	recDel := httptest.NewRecorder()
	a.handleSSLAutoBypass(recDel, httptest.NewRequest(http.MethodDelete, "/api/sslproxying/autobypass?host=a3.mzstatic.com&match=1", nil))
	if recDel.Code != 200 {
		t.Fatalf("DELETE match=1 status = %d: %s", recDel.Code, recDel.Body.String())
	}
	if ev := waitConfigEvent(t, sub); ev.Domain != "ssl" {
		t.Fatalf("DELETE match=1 broadcast = %q", ev.Domain)
	}
	var delResp struct {
		OK      bool   `json:"ok"`
		Removed bool   `json:"removed"`
		Host    string `json:"host"`
	}
	if err := json.Unmarshal(recDel.Body.Bytes(), &delResp); err != nil {
		t.Fatal(err)
	}
	if !delResp.Removed || delResp.Host != "*.mzstatic.com" {
		t.Fatalf("DELETE match=1 resp = %+v, want removed=true host=*.mzstatic.com", delResp)
	}
	if _, ok := a.srv.MatchAutoBypass("a3.mzstatic.com"); ok {
		t.Fatal("移出 *.mzstatic.com 后 a3.mzstatic.com 不应再命中临时绕行")
	}

	// 重新生成 *.itunes.apple.com，测试 POST promote 支持通配符并移出临时表
	recordAutoBypassCertAlert(t, a, "p1-buy.itunes.apple.com")
	recordAutoBypassCertAlert(t, a, "p2-buy.itunes.apple.com")
	recordAutoBypassCertAlert(t, a, "p3-buy.itunes.apple.com")
	recProm := httptest.NewRecorder()
	a.handleSSLAutoBypass(recProm, httptest.NewRequest(http.MethodPost, "/api/sslproxying/autobypass",
		strings.NewReader(`{"action":"promote","host":"*.itunes.apple.com"}`)))
	if recProm.Code != 200 {
		t.Fatalf("POST promote wildcard status = %d: %s", recProm.Code, recProm.Body.String())
	}
	_ = waitConfigEvent(t, sub)
	if a.srv.ShouldDecrypt("p9-buy.itunes.apple.com") {
		t.Fatal("转永久 *.itunes.apple.com 后任意子域均应永久绕行")
	}
	if _, ok := a.srv.MatchAutoBypass("p9-buy.itunes.apple.com"); ok {
		t.Fatal("转永久后临时表中的 *.itunes.apple.com 应已移出")
	}
}

// 自动绕行 API 的 host 命中查询、match=1 精准移出通配符，以及 *.parent 转永久。
func TestSSLAutoBypassAPI_MatchQueryAndWildcardRemoval(t *testing.T) {
	a, _ := newSSLTestServer(t)
	sub := a.subscribeConfigChanged()
	defer a.unsubscribeConfigChanged(sub)

	// 同一父域三个不同子域第 1 次即拒认 ⇒ 触发 *.pinned.io 联动条目。
	enableAutoBypassPromoteParentForTest(t, a)
	recordAutoBypassCertAlert(t, a, "a1.pinned.io")
	recordAutoBypassCertAlert(t, a, "b1.pinned.io")
	recordAutoBypassCertAlert(t, a, "b2.pinned.io")

	// 未单独记录的 c1.pinned.io 应通过 GET ?host=（含端口归一化）命中 *.pinned.io。
	rec := httptest.NewRecorder()
	a.handleSSLAutoBypass(rec, httptest.NewRequest(http.MethodGet, "/api/sslproxying/autobypass?host=c1.pinned.io:443", nil))
	if rec.Code != 200 {
		t.Fatalf("GET host status = %d", rec.Code)
	}
	var got struct {
		Enabled bool                    `json:"enabled"`
		Items   []proxy.AutoBypassEntry `json:"items"`
		Matched *proxy.AutoBypassEntry  `json:"matched"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Matched == nil || got.Matched.Host != "*.pinned.io" {
		t.Fatalf("GET ?host= 未命中通配符: %+v", got.Matched)
	}

	before := len(a.srv.AutoBypassList())

	// DELETE ?host=&match=1 应精准移出命中的 *.pinned.io。
	recDel := httptest.NewRecorder()
	a.handleSSLAutoBypass(recDel, httptest.NewRequest(http.MethodDelete, "/api/sslproxying/autobypass?host=c1.pinned.io&match=1", nil))
	if recDel.Code != 200 {
		t.Fatalf("DELETE match status = %d", recDel.Code)
	}
	var delResp struct {
		Removed bool   `json:"removed"`
		Host    string `json:"host"`
	}
	if err := json.Unmarshal(recDel.Body.Bytes(), &delResp); err != nil {
		t.Fatal(err)
	}
	if !delResp.Removed || delResp.Host != "*.pinned.io" {
		t.Fatalf("DELETE match 响应异常: %+v", delResp)
	}
	if ev := waitConfigEvent(t, sub); ev.Domain != "ssl" {
		t.Fatalf("DELETE match broadcast = %q", ev.Domain)
	}
	if len(a.srv.AutoBypassList()) != before-1 {
		t.Fatalf("移出通配符后条数 = %d, want %d", len(a.srv.AutoBypassList()), before-1)
	}
	rec2 := httptest.NewRecorder()
	a.handleSSLAutoBypass(rec2, httptest.NewRequest(http.MethodGet, "/api/sslproxying/autobypass?host=c1.pinned.io", nil))
	_ = json.Unmarshal(rec2.Body.Bytes(), &got)
	if got.Matched != nil {
		t.Fatalf("移出后不应再命中: %+v", got.Matched)
	}

	// 重新触发通配符后，POST promote 支持 *.parent 直接转永久 exclude 策略。
	recordAutoBypassCertAlert(t, a, "c3.pinned.io")
	recordAutoBypassCertAlert(t, a, "d3.pinned.io")
	recordAutoBypassCertAlert(t, a, "e3.pinned.io")
	recProm := httptest.NewRecorder()
	a.handleSSLAutoBypass(recProm, httptest.NewRequest(http.MethodPost, "/api/sslproxying/autobypass",
		strings.NewReader(`{"action":"promote","host":"*.pinned.io"}`)))
	if recProm.Code != 200 {
		t.Fatalf("promote wildcard status = %d: %s", recProm.Code, recProm.Body.String())
	}
	_ = waitConfigEvent(t, sub)
	if a.srv.ShouldDecrypt("z9.pinned.io") {
		t.Fatal("promote *.parent 后 z9.pinned.io 应永久绕行")
	}
	if _, ok := a.srv.MatchAutoBypass("z9.pinned.io"); ok {
		t.Fatal("promote *.parent 后临时表通配符应已移出")
	}
}
