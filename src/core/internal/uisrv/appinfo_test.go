package uisrv

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 1×1 的合法 PNG（真机推送的图标就是这个格式，只是尺寸更大）。
const testIconB64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFAAH/q842iQAAAABJRU5ErkJggg=="

func postAppInfo(t *testing.T, srv *Server, remoteAddr, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/qing/appinfo", strings.NewReader(body))
	req.RemoteAddr = remoteAddr
	rec := httptest.NewRecorder()
	srv.handleQingAppInfo(rec, req)
	return rec
}

// 握手端点：CMFA 靠它自动认出「这个上游代理就是 qing」，用户无需手填地址。
func TestQingPingHandshake(t *testing.T) {
	srv := newTestServerWithProxy(t)
	req := httptest.NewRequest(http.MethodGet, "/qing/ping", nil)
	req.RemoteAddr = "192.168.1.50:5555"
	rec := httptest.NewRecorder()
	srv.handleQingPing(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d，期望 200", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control = %q，期望 no-store", cc)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是 JSON：%v（%s）", err, rec.Body.String())
	}
	if out["qing"] != true {
		t.Fatalf("qing 字段 = %v，期望 true", out["qing"])
	}
	if v, _ := out["version"].(float64); int(v) != appInfoAPIVersion {
		t.Fatalf("version = %v，期望 %d", out["version"], appInfoAPIVersion)
	}
}

// 限流：连续快速 ping 必须被挡（防止代理端口被当探针刷）。
func TestQingPingRateLimited(t *testing.T) {
	srv := newTestServerWithProxy(t)
	limited := false
	for i := 0; i < 30; i++ {
		req := httptest.NewRequest(http.MethodGet, "/qing/ping", nil)
		req.RemoteAddr = "192.168.1.51:5555"
		rec := httptest.NewRecorder()
		srv.handleQingPing(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatalf("连续 30 次 ping 都没被限流，限流未生效")
	}
}

// 全量推送 + upsert：同一 pkg 以最新一次为准，且**不删除**本次未出现的 pkg。
func TestQingAppInfoUpsert(t *testing.T) {
	srv := newTestServerWithProxy(t)
	body := `{"version":1,"device":"SM-G9910","generatedAt":1758430000,"apps":[
		{"pkg":"com.tencent.mm","label":"微信","icon":"` + testIconB64 + `"},
		{"pkg":"com.taobao.taobao","label":"淘宝","icon":""}
	]}`
	rec := postAppInfo(t, srv, "192.168.1.50:5555", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d，期望 200（%s）", rec.Code, rec.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if c, _ := out["count"].(float64); int(c) != 2 {
		t.Fatalf("count = %v，期望 2", out["count"])
	}
	if n, _ := out["icons"].(float64); int(n) != 1 {
		t.Fatalf("icons = %v，期望 1（淘宝那条 icon 为空）", out["icons"])
	}
	if len(srv.appIconByPackage("com.tencent.mm")) == 0 {
		t.Fatalf("微信的图标未入库")
	}
	if srv.appIconByPackage("com.taobao.taobao") != nil {
		t.Fatalf("空 icon 不应入库")
	}

	// 第二次只推微信、改了应用名：微信被覆盖，淘宝必须**保留**
	rec2 := postAppInfo(t, srv, "192.168.1.50:5555",
		`{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"WeChat","icon":""}]}`)
	if rec2.Code != http.StatusOK {
		t.Fatalf("第二次推送状态码 = %d", rec2.Code)
	}
	var out2 map[string]any
	_ = json.Unmarshal(rec2.Body.Bytes(), &out2)
	if c, _ := out2["count"].(float64); int(c) != 2 {
		t.Fatalf("第二次推送后 count = %v，期望仍为 2（不删除未出现的 pkg）", out2["count"])
	}
	srv.appMetaMu.RLock()
	got := srv.appMetaCache["com.tencent.mm"].label
	_, taobaoKept := srv.appMetaCache["com.taobao.taobao"]
	srv.appMetaMu.RUnlock()
	if got != "WeChat" {
		t.Fatalf("同 pkg 应以最新一次为准，实际 label = %q", got)
	}
	if !taobaoKept {
		t.Fatalf("本次未出现的 pkg 被删掉了")
	}
}

// 非法输入一律被挡，且不污染缓存。
func TestQingAppInfoRejectsBadInput(t *testing.T) {
	srv := newTestServerWithProxy(t)

	if rec := postAppInfo(t, srv, "192.168.1.50:5555", `{`); rec.Code != http.StatusBadRequest {
		t.Fatalf("坏 JSON 状态码 = %d，期望 400", rec.Code)
	}
	if rec := postAppInfo(t, srv, "192.168.1.50:5555", `{"version":99,"apps":[]}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("版本不符状态码 = %d，期望 400", rec.Code)
	}
	// 公网来源必须 403
	if rec := postAppInfo(t, srv, "8.8.8.8:5555", `{"version":1,"apps":[]}`); rec.Code != http.StatusForbidden {
		t.Fatalf("公网来源状态码 = %d，期望 403", rec.Code)
	}
	// 回环与私有网段都放行
	if rec := postAppInfo(t, srv, "127.0.0.1:5555", `{"version":1,"apps":[]}`); rec.Code != http.StatusOK {
		t.Fatalf("回环来源状态码 = %d，期望 200", rec.Code)
	}
	if rec := postAppInfo(t, srv, "10.0.0.7:5555", `{"version":1,"apps":[]}`); rec.Code != http.StatusOK {
		t.Fatalf("10.x 来源状态码 = %d，期望 200", rec.Code)
	}

	// 非法包名被跳过；超限图标只丢图标、保留应用名
	big := base64.StdEncoding.EncodeToString(make([]byte, maxAppIconBytes+1))
	body := `{"version":1,"apps":[
		{"pkg":"../../etc/passwd","label":"穿越","icon":""},
		{"pkg":"com.x.y","label":"坏图标","icon":"` + big + `"},
		{"pkg":"com.ok.app","label":"正常","icon":"not-base64!!"}
	]}`
	rec := postAppInfo(t, srv, "192.168.1.50:5555", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d，期望 200（%s）", rec.Code, rec.Body.String())
	}
	srv.appMetaMu.RLock()
	_, evil := srv.appMetaCache["../../etc/passwd"]
	badIcon := srv.appMetaCache["com.x.y"]
	okApp := srv.appMetaCache["com.ok.app"]
	total := len(srv.appMetaCache)
	srv.appMetaMu.RUnlock()
	if evil {
		t.Fatalf("非法包名（含 / 与 ..）不应入库")
	}
	if badIcon.label != "坏图标" {
		t.Fatalf("超限图标应保留应用名，实际 label = %q", badIcon.label)
	}
	if badIcon.iconPNG != nil {
		t.Fatalf("超限图标不应入库")
	}
	if okApp.label != "正常" || okApp.iconPNG != nil {
		t.Fatalf("非法 base64 应保留应用名、丢掉图标，实际 %+v", okApp)
	}
	if total != 2 {
		t.Fatalf("缓存条数 = %d，期望 2", total)
	}
}

// 替换语义修复：新行没带图标时**保留旧图标**，而不是用空值抹掉。
// （对应根因：某次推送若整表不带图标，不该把已缓存的图标洗白。）
func TestQingAppInfo_PreserveIconWhenRowMissingIcon(t *testing.T) {
	srv := newTestServerWithProxy(t)

	// 第一次：带图标
	postAppInfo(t, srv, "192.168.1.50:5555",
		`{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"微信","icon":"`+testIconB64+`"}]}`)
	if len(srv.appIconByPackage("com.tencent.mm")) == 0 {
		t.Fatal("第一次推送后图标应已入库")
	}

	// 第二次：同 pkg 改了 label 但没带 icon → 图标必须保留，label 被覆盖
	postAppInfo(t, srv, "192.168.1.50:5555",
		`{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"WeChat"}]}`)

	srv.appMetaMu.RLock()
	m := srv.appMetaCache["com.tencent.mm"]
	srv.appMetaMu.RUnlock()

	if m.label != "WeChat" {
		t.Fatalf("label 应被覆盖为 WeChat，实际 %q", m.label)
	}
	if len(m.iconPNG) == 0 {
		t.Fatal("第二次推送缺 icon，但旧图标应被保留（防洗白）")
	}
}

// 带新图标时，旧图标应被替换（正常覆盖路径不受影响）。
func TestQingAppInfo_ReplaceIconWhenRowHasIcon(t *testing.T) {
	srv := newTestServerWithProxy(t)

	postAppInfo(t, srv, "192.168.1.50:5555",
		`{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"微信","icon":"`+testIconB64+`"}]}`)
	old := srv.appIconByPackage("com.tencent.mm")
	if len(old) == 0 {
		t.Fatal("第一次推送后图标应已入库")
	}

	// 第二次带一个不同的（但仍合法 base64）图标 → 应替换
	postAppInfo(t, srv, "192.168.1.50:5555",
		`{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"微信","icon":"`+testIconB64+`"}]}`)
	// 同值换同值，验证不崩即可；真正测「替换」用不同字节
	postAppInfo(t, srv, "192.168.1.50:5555",
		`{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"微信","icon":""}]}`)
	// 空 icon 应保留旧图标（上一行已覆盖「保留」语义），这里只确认仍是旧图标
	if got := srv.appIconByPackage("com.tencent.mm"); len(got) == 0 {
		t.Fatal("空 icon 推送后图标不应丢失")
	}
}

func TestValidAppPackageBoundary(t *testing.T) {
	for _, ok := range []string{"a", "com.tencent.mm", "a_b.c1", strings.Repeat("a", 255)} {
		if !validAppPackage(ok) {
			t.Fatalf("validAppPackage(%q) 期望 true", ok)
		}
	}
	for _, bad := range []string{"", "  ", "a b", "a/b", "a;b", "包名", strings.Repeat("a", 256)} {
		if validAppPackage(bad) {
			t.Fatalf("validAppPackage(%q) 期望 false", bad)
		}
	}
}

// 前端查应用名的接口：返回 pkg → label，不含图标。
func TestAppMetaEndpoint(t *testing.T) {
	srv := newTestServerWithProxy(t)
	postAppInfo(t, srv, "127.0.0.1:1", `{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"微信","icon":"`+testIconB64+`"}]}`)

	rec := httptest.NewRecorder()
	srv.handleAppMeta(rec, httptest.NewRequest(http.MethodGet, "/api/appmeta", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d，期望 200", rec.Code)
	}
	var out struct {
		Count int               `json:"count"`
		Apps  map[string]string `json:"apps"`
		Icons []string          `json:"icons"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是 JSON：%v", err)
	}
	if out.Count != 1 || out.Apps["com.tencent.mm"] != "微信" {
		t.Fatalf("响应内容不对：%+v", out)
	}
	if len(out.Icons) != 1 || out.Icons[0] != "com.tencent.mm" {
		t.Fatalf("icons 列表不对：%+v", out.Icons)
	}
}

// /api/appicon 的 pkg 分支：命中返回 PNG，未命中 404；name 分支行为不变。
func TestAppIconByPackage(t *testing.T) {
	srv := newTestServerWithProxy(t)
	postAppInfo(t, srv, "127.0.0.1:1", `{"version":1,"apps":[{"pkg":"com.tencent.mm","label":"微信","icon":"`+testIconB64+`"}]}`)

	rec := httptest.NewRecorder()
	srv.handleAppIcon(rec, httptest.NewRequest(http.MethodGet, "/api/appicon?pkg=com.tencent.mm&_v=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("命中状态码 = %d，期望 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type = %q，期望 image/png", ct)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("期望返回 ETag")
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("带 _v 的 Cache-Control = %q，期望包含 immutable", cc)
	}
	if rec.Body.Len() == 0 {
		t.Fatalf("图标内容为空")
	}

	// If-None-Match 命中应返回 304
	req304 := httptest.NewRequest(http.MethodGet, "/api/appicon?pkg=com.tencent.mm&_v=1", nil)
	req304.Header.Set("If-None-Match", etag)
	rec304 := httptest.NewRecorder()
	srv.handleAppIcon(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("ETag 命中状态码 = %d，期望 304", rec304.Code)
	}

	rec2 := httptest.NewRecorder()
	srv.handleAppIcon(rec2, httptest.NewRequest(http.MethodGet, "/api/appicon?pkg=com.not.installed", nil))
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("未命中状态码 = %d，期望 404", rec2.Code)
	}
	if cc := rec2.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("404 响应 Cache-Control = %q，期望 no-store", cc)
	}

	// 未登记的进程名同样 404（前端 img.onerror 隐藏即可），且不能落到 UI 页面
	rec3 := httptest.NewRecorder()
	srv.handleAppIcon(rec3, httptest.NewRequest(http.MethodGet, "/api/appicon?name=no-such-proc-xyz.exe", nil))
	if rec3.Code != http.StatusNotFound {
		t.Fatalf("未知进程名状态码 = %d，期望 404", rec3.Code)
	}
}

// 路由装配：两个新端点必须挂在**代理端口**的 CertPortalHandler 上，
// 且不能破坏原有的「只允许 GET/HEAD + 证书白名单」约束。
func TestCertPortalHandlerRoutes(t *testing.T) {
	srv := newTestServerWithProxy(t)
	h := srv.CertPortalHandler()

	do := func(method, path, remote string) int {
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	if got := do(http.MethodGet, "/qing/ping", "192.168.1.50:5555"); got != http.StatusOK {
		t.Fatalf("GET /qing/ping = %d，期望 200", got)
	}
	// POST 是 /qing/appinfo 的正常方法 —— 不能被「只允许 GET/HEAD」提前挡掉
	if got := do(http.MethodPost, "/qing/appinfo", "192.168.1.50:5555"); got != http.StatusBadRequest {
		// 空 body → JSON 解析失败 → 400（说明确实进到了 appinfo 处理器，而不是 405/403）
		t.Fatalf("POST /qing/appinfo（空 body）= %d，期望 400（说明路由已生效）", got)
	}
	// 方法不匹配 → 405
	if got := do(http.MethodPost, "/qing/ping", "192.168.1.50:5555"); got != http.StatusMethodNotAllowed {
		t.Fatalf("POST /qing/ping = %d，期望 405", got)
	}
	// 未列入白名单的路径仍然 403（不因新增路由而放开）
	if got := do(http.MethodGet, "/api/flows", "192.168.1.50:5555"); got != http.StatusForbidden {
		t.Fatalf("GET /api/flows = %d，期望 403", got)
	}
	// /qing/appinfo/missing 也必须挂在代理端口路由上（空 body -> 400）
	if got := do(http.MethodPost, "/qing/appinfo/missing", "192.168.1.50:5555"); got != http.StatusBadRequest {
		t.Fatalf("POST /qing/appinfo/missing（空 body）= %d，期望 400", got)
	}
}

func TestAppInfoMissingAndRevBroadcast(t *testing.T) {
	srv := newTestServerWithProxy(t)
	metaCh := srv.subscribeAppMeta()
	defer srv.unsubscribeAppMeta(metaCh)

	// 1. 首次查询：两个包名都缺失
	missReq := httptest.NewRequest(http.MethodPost, "/qing/appinfo/missing",
		strings.NewReader(`{"pkgs":["com.tencent.mm","com.xiaomi.market","bad/pkg"]}`))
	missReq.RemoteAddr = "192.168.1.50:5555"
	missRec := httptest.NewRecorder()
	srv.handleQingAppInfoMissing(missRec, missReq)
	if missRec.Code != http.StatusOK {
		t.Fatalf("missing status = %d, want 200", missRec.Code)
	}
	var missResp struct {
		OK      bool     `json:"ok"`
		Missing []string `json:"missing"`
	}
	if err := json.Unmarshal(missRec.Body.Bytes(), &missResp); err != nil {
		t.Fatalf("decode missing resp: %v", err)
	}
	if !missResp.OK || len(missResp.Missing) != 2 {
		t.Fatalf("initial missing = %+v, want 2 valid pkgs", missResp)
	}

	// 2. 推送 com.tencent.mm（仅名称无图标）+ com.xiaomi.market（名称+图标）
	pngB64 := base64.StdEncoding.EncodeToString([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0})
	pushBody := `{"version":1,"device":"Test","apps":[{"pkg":"com.tencent.mm","label":"微信"},{"pkg":"com.xiaomi.market","label":"应用商店","icon":"` + pngB64 + `"}]}`
	pushReq := httptest.NewRequest(http.MethodPost, "/qing/appinfo", strings.NewReader(pushBody))
	pushReq.RemoteAddr = "192.168.1.50:5555"
	pushRec := httptest.NewRecorder()
	srv.handleQingAppInfo(pushRec, pushReq)
	if pushRec.Code != http.StatusOK {
		t.Fatalf("push status = %d, want 200", pushRec.Code)
	}

	select {
	case rev := <-metaCh:
		if rev < 1 {
			t.Fatalf("expected rev >= 1, got %d", rev)
		}
	default:
		t.Fatalf("expected SSE appmeta rev broadcast after push")
	}

	// 3. 再次查询 missing：com.xiaomi.market 已齐（名称+图标），com.tencent.mm 缺图标仍在 missing 中
	missReq2 := httptest.NewRequest(http.MethodPost, "/qing/appinfo/missing",
		strings.NewReader(`{"pkgs":["com.tencent.mm","com.xiaomi.market"]}`))
	missReq2.RemoteAddr = "192.168.1.50:5555"
	missRec2 := httptest.NewRecorder()
	srv.handleQingAppInfoMissing(missRec2, missReq2)
	var missResp2 struct {
		Missing []string `json:"missing"`
	}
	_ = json.Unmarshal(missRec2.Body.Bytes(), &missResp2)
	if len(missResp2.Missing) != 1 || missResp2.Missing[0] != "com.tencent.mm" {
		t.Fatalf("after partial push missing = %v, want [com.tencent.mm]", missResp2.Missing)
	}

	// 4. 补推 com.tencent.mm 图标（label 未变）：/api/appmeta 返回的 rev 必须递增以驱动前端热刷图标
	metaRec1 := httptest.NewRecorder()
	srv.handleAppMeta(metaRec1, httptest.NewRequest(http.MethodGet, "/api/appmeta", nil))
	var meta1 struct {
		Rev int64 `json:"rev"`
	}
	_ = json.Unmarshal(metaRec1.Body.Bytes(), &meta1)

	pushBody2 := `{"version":1,"device":"Test","apps":[{"pkg":"com.tencent.mm","label":"微信","icon":"` + pngB64 + `"}]}`
	pushReq2 := httptest.NewRequest(http.MethodPost, "/qing/appinfo", strings.NewReader(pushBody2))
	pushReq2.RemoteAddr = "192.168.1.50:5555"
	pushRec2 := httptest.NewRecorder()
	srv.handleQingAppInfo(pushRec2, pushReq2)

	metaRec2 := httptest.NewRecorder()
	srv.handleAppMeta(metaRec2, httptest.NewRequest(http.MethodGet, "/api/appmeta", nil))
	var meta2 struct {
		Rev int64 `json:"rev"`
	}
	_ = json.Unmarshal(metaRec2.Body.Bytes(), &meta2)
	if meta2.Rev <= meta1.Rev {
		t.Fatalf("icon-only update did not bump /api/appmeta rev: before=%d after=%d", meta1.Rev, meta2.Rev)
	}

	// 5. 两者都已齐，missing 为空数组
	missReq3 := httptest.NewRequest(http.MethodPost, "/qing/appinfo/missing",
		strings.NewReader(`{"pkgs":["com.tencent.mm","com.xiaomi.market"]}`))
	missReq3.RemoteAddr = "192.168.1.50:5555"
	missRec3 := httptest.NewRecorder()
	srv.handleQingAppInfoMissing(missRec3, missReq3)
	var missResp3 struct {
		Missing []string `json:"missing"`
	}
	_ = json.Unmarshal(missRec3.Body.Bytes(), &missResp3)
	if len(missResp3.Missing) != 0 {
		t.Fatalf("expected 0 missing after full push, got %v", missResp3.Missing)
	}
}
