// ui_newui_test.go —— 新前端切换通道（路由登记表 / QING_NEW_UI / dist 嵌入 / /assets/*）
// 的接缝 B 护栏：一律走真实 Handler() + httptest，环境变量切开关；
// 「产物存在」态用 fstest.MapFS 注入内存产物（见 CONTRACTS #21），不依赖 Node。
package uisrv

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"qing/core/internal/shellapi"
)

// getUI 走真实 Handler()（lanGuard→cors→csrfGuard→mux）请求一个界面 URL。
func getUI(t *testing.T, srv *Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.RemoteAddr = "127.0.0.1:1234" // lanGuard 只放行回环
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

// injectDist 注入内存产物（接缝 B 的「产物存在」态模拟，见 CONTRACTS #21）。
func injectDist(srv *Server, files map[string]string) {
	m := fstest.MapFS{}
	for name, data := range files {
		m[name] = &fstest.MapFile{Data: []byte(data)}
	}
	srv.dist = m
}

// injectEmptyDist 注入一份明确「无产物」的产物 FS：断言「产物缺失」行为的用例
// 必须用它，不得依赖编译期嵌进来的真实 dist 恰好没有产物——#26 之后 frontend
// 构建会把产物写进 dist/app/（Phase 4 起入库），内核测试在「产物缺失」「产物存在」
// 两种状态下都必须通过。
func injectEmptyDist(srv *Server) {
	injectDist(srv, nil)
}

// 路由登记表钉子（工单 #21 验收）：登记路由必须全部属于壳能力契约包
// shellapi.Specs 的 25 路独立窗口表（主窗 "/" 留到 Phase 4）；
// 不要照抄 childlibs 裁剪表（那张漏了 /upstream）。Phase 0 只登记 /qr 且未切换。
func TestNewUIRoutes_MembershipPin(t *testing.T) {
	if len(newUIRoutes) != 1 {
		t.Fatalf("Phase 0 只应登记 /qr 一条，实登记 %d 条：%v", len(newUIRoutes), newUIRoutes)
	}
	e, ok := newUIRoutes["/qr"]
	if !ok {
		t.Fatal("/qr（试点窗口）必须已登记")
	}
	if e.entry != "app/qr.html" {
		t.Fatalf("/qr 的入口应为 app/qr.html，实得 %q", e.entry)
	}
	if e.switched {
		t.Fatal("Phase 0 的 /qr 应为未切换（登记 ≠ 默认启用，GLOSSARY「路由切换」）")
	}
	if _, ok := newUIRoutes["/"]; ok {
		t.Fatal("主窗 / 属 Phase 4，Phase 0 不得登记")
	}
	for route := range newUIRoutes {
		if _, ok := shellapi.ByPath(route); !ok {
			t.Fatalf("登记路由 %s 不在 shellapi.Specs 25 路独立窗口表内", route)
		}
	}
}

// 命中链（登记 + 开关允许 + 产物可读）⇒ /qr 直接返回新入口 HTML，
// Content-Type 与缓存头同旧 index.html 的契约（text/html + no-store）；
// 查询串不影响命中（多实例 ?id= 只看路径）。
func TestHandleUI_QRServesNewEntryWhenEnabled(t *testing.T) {
	srv := newTestServerWithProxy(t)
	injectDist(srv, map[string]string{"app/qr.html": "<!doctype html><title>qr</title>NEW-QR-MARKER"})
	t.Setenv(newUIEnv, "qr")

	for _, path := range []string{"/qr", "/qr?id=abc123"} {
		rec := getUI(t, srv, path)
		if rec.Code != 200 {
			t.Fatalf("GET %s = %d，应 200（新前端通道）", path, rec.Code)
		}
		if body := rec.Body.String(); !strings.Contains(body, "NEW-QR-MARKER") {
			t.Fatalf("GET %s 应返回注入的新入口 HTML，实得 %.120q", path, body)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Fatalf("GET %s Content-Type = %q", path, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("GET %s 入口 HTML 不长缓存，Cache-Control = %q", path, cc)
		}
	}
}

// allUIRoutes 汇出「25 路独立窗口 + 主窗」的界面 URL，供逐字节对照。
func allUIRoutes() []string {
	paths := []string{"/", "/index.html"}
	for _, s := range shellapi.Specs {
		paths = append(paths, s.Path)
	}
	return paths
}

// uiResponseSnapshot 保留一次界面响应的「状态码 + 响应头 + 响应体」，供逐字节对照
// （评审 m7：只比响应体会漏掉状态码/响应头上的回归）。httptest 直连 Handler 时
// 响应头不含服务器自动加的 Date，全部由中间件/handler 显式设置，均为确定值，
// 故整头比较、无需归一化。
type uiResponseSnapshot struct {
	code   int
	header http.Header
	body   []byte
}

func snapshotUI(t *testing.T, srv *Server, path string) uiResponseSnapshot {
	t.Helper()
	rec := getUI(t, srv, path)
	return uiResponseSnapshot{code: rec.Code, header: rec.Header(), body: rec.Body.Bytes()}
}

func (s uiResponseSnapshot) sameAs(o uiResponseSnapshot) bool {
	return s.code == o.code && reflect.DeepEqual(s.header, o.header) && bytesEqual(s.body, o.body)
}

// withTempRegistry 临时替换路由登记表（测「未设置⇒仅已切换」需要一条已切换登记），
// 测试结束恢复。注意：newUIRoutes 是包级全局，本助手没有任何并行保护——
// 使用它的测试与同包其他测试都不得 t.Parallel()，否则会互相污染（评审 n4）。
func withTempRegistry(t *testing.T, entries map[string]newUIEntry) {
	t.Helper()
	orig := newUIRoutes
	newUIRoutes = entries
	t.Cleanup(func() { newUIRoutes = orig })
}

// QING_NEW_UI 四态语义（工单表格逐行，接缝 B 走真实 Handler）：
//
//	未设置        → 仅已切换的已迁移路由（Phase 0 没有已切换项 ⇒ 一律旧前端）
//	否定值 ×6    → 全部旧前端（哪怕产物在、哪怕列表里写了名字）
//	逗号列表     → 列表内的已登记路由走新前端（含未切换的）；未知/未登记项忽略
//	all          → 全部已登记路由（含未切换的）
func TestHandleUI_QINGNewUI_FourStates(t *testing.T) {
	markerQR := "<!doctype html>NEW-QR-MARKER"
	markerSettings := "<!doctype html>NEW-SETTINGS-MARKER"
	newSrv := func() *Server {
		srv := newTestServerWithProxy(t)
		injectDist(srv, map[string]string{
			"app/qr.html":       markerQR,
			"app/settings.html": markerSettings,
		})
		return srv
	}
	// 临时把 /settings 也登记为「已切换」，才能区分「未设置 ⇒ 仅已切换」两半语义。
	withTempRegistry(t, map[string]newUIEntry{
		"/qr":       {entry: "app/qr.html"},
		"/settings": {entry: "app/settings.html", switched: true},
	})

	t.Run("未设置_仅已切换", func(t *testing.T) {
		srv := newSrv()
		t.Setenv(newUIEnv, "")
		if body := getUI(t, srv, "/qr").Body.String(); strings.Contains(body, "NEW-QR-MARKER") {
			t.Fatal("未设置时未切换的 /qr 必须走旧前端")
		}
		if body := getUI(t, srv, "/settings").Body.String(); !strings.Contains(body, "NEW-SETTINGS-MARKER") {
			t.Fatal("未设置时已切换的 /settings 必须走新前端")
		}
	})
	t.Run("否定值_全部旧前端", func(t *testing.T) {
		for _, v := range []string{"0", "false", "off", "no", "disable", "disabled"} {
			srv := newSrv()
			t.Setenv(newUIEnv, v)
			for _, route := range []string{"/qr", "/settings"} {
				if body := getUI(t, srv, route).Body.String(); strings.Contains(body, "NEW-") {
					t.Fatalf("QING_NEW_UI=%s 时 %s 必须走旧前端", v, route)
				}
			}
		}
	})
	t.Run("列表_含未切换_未知项忽略", func(t *testing.T) {
		srv := newSrv()
		t.Setenv(newUIEnv, "qr,ghost") // ghost 未登记 ⇒ 忽略
		if body := getUI(t, srv, "/qr").Body.String(); !strings.Contains(body, "NEW-QR-MARKER") {
			t.Fatal("列表里的已迁移路由（含未切换）必须走新前端")
		}
		if body := getUI(t, srv, "/settings").Body.String(); strings.Contains(body, "NEW-SETTINGS-MARKER") {
			t.Fatal("不在列表里的已切换路由必须走旧前端（列表是定向试用）")
		}
		// 未登记路由即使被点名也不走新前端（没有入口可回退到新前端）
		srv2 := newSrv()
		t.Setenv(newUIEnv, "rewrite,upstream,/")
		for _, route := range []string{"/rewrite", "/upstream"} {
			if body := getUI(t, srv2, route).Body.String(); strings.Contains(body, "NEW-") {
				t.Fatalf("未登记路由 %s 不得走新前端", route)
			}
		}
		// 项可带前导 "/"、夹空白
		srv3 := newSrv()
		t.Setenv(newUIEnv, " /qr ")
		if body := getUI(t, srv3, "/qr").Body.String(); !strings.Contains(body, "NEW-QR-MARKER") {
			t.Fatal("列表项应容忍空白与前导 /")
		}
	})
	t.Run("all_全部已迁移", func(t *testing.T) {
		srv := newSrv()
		t.Setenv(newUIEnv, "all")
		for route, marker := range map[string]string{"/qr": "NEW-QR-MARKER", "/settings": "NEW-SETTINGS-MARKER"} {
			if body := getUI(t, srv, route).Body.String(); !strings.Contains(body, marker) {
				t.Fatalf("all 时 %s 必须走新前端", route)
			}
		}
	})
}

// 优先级钉子（评审 m1）：否定值只在**整个取值**恰为否定值时生效；逗号列表模式里
// 的否定 token 按「未知项」忽略——`off,qr` / `0,qr` 等会服务新前端。这是工单表格的
// 字面语义（「列表里未知或未迁移的路由名忽略」），文件头表格已写明该优先级；
// 本用例钉住行为，将来改优先级必须同时改两处。
func TestHandleUI_QINGNewUI_NegativeTokenInsideListIgnored(t *testing.T) {
	srv := newTestServerWithProxy(t)
	injectDist(srv, map[string]string{"app/qr.html": "<!doctype html>NEW-QR-MARKER"})
	for _, v := range []string{"off,qr", "0,qr", "no,qr", "false,qr", "disable,qr", "disabled,qr"} {
		t.Setenv(newUIEnv, v)
		if body := getUI(t, srv, "/qr").Body.String(); !strings.Contains(body, "NEW-QR-MARKER") {
			t.Fatalf("QING_NEW_UI=%q：列表内的否定 token 应被忽略，/qr 应走新前端", v)
		}
	}
	// 对照：整个取值是否定值 ⇒ 仍然全部旧前端（哪怕列表里点了名）
	for _, v := range []string{"off", "0"} {
		t.Setenv(newUIEnv, v)
		if body := getUI(t, srv, "/qr").Body.String(); strings.Contains(body, "NEW-QR-MARKER") {
			t.Fatalf("QING_NEW_UI=%q：整个取值为否定值 ⇒ 必须走旧前端", v)
		}
	}
}

// 硬契约：入口产物缺失时，25 路 + 主窗在**任何**开关取值下都返回旧前端，
// 与基线逐字节相同（对照基准 = 同一服务器在未注入产物、开关未设时的响应）。
// 产物缺失态用 injectEmptyDist 显式注入——不依赖编译期嵌入的真实 dist 内容。
func TestHandleUI_ArtifactsAbsent_ByteForByteOldUI(t *testing.T) {
	srv := newTestServerWithProxy(t)
	injectEmptyDist(srv) // 明确无产物
	baseline := map[string]uiResponseSnapshot{}
	for _, path := range allUIRoutes() {
		baseline[path] = snapshotUI(t, srv, path)
	}
	for _, v := range []string{"", "0", "qr", "all"} {
		t.Setenv(newUIEnv, v)
		for _, path := range allUIRoutes() {
			got := snapshotUI(t, srv, path)
			if !got.sameAs(baseline[path]) {
				t.Fatalf("产物缺失 + QING_NEW_UI=%q 时 GET %s 与基线不一致：code got=%d want=%d; headers got=%v want=%v; body len got=%d want=%d",
					v, path, got.code, baseline[path].code, got.header, baseline[path].header, len(got.body), len(baseline[path].body))
			}
		}
	}
}

// 硬契约：产物**存在**时，未迁移的 24 路（含 /rewriteedit、/bpedit、/upstream 三个
// 保留页内形态入口）+ 主窗在任何开关取值下行为逐字节不变（状态码 + 响应头 + 响应体，
// 评审 m7）；/qr 仅在开关点名它时才变。
func TestHandleUI_UnmigratedRoutes_ByteForByteUnchanged(t *testing.T) {
	srv := newTestServerWithProxy(t)
	baseline := map[string]uiResponseSnapshot{}
	for _, path := range allUIRoutes() {
		baseline[path] = snapshotUI(t, srv, path)
	}
	injectDist(srv, map[string]string{"app/qr.html": "<!doctype html>NEW-QR-MARKER"})
	for _, v := range []string{"", "0", "qr", "all"} {
		t.Setenv(newUIEnv, v)
		for _, path := range allUIRoutes() {
			got := snapshotUI(t, srv, path)
			qrWantsNew := path == "/qr" && (v == "qr" || v == "all")
			if qrWantsNew {
				if !strings.Contains(string(got.body), "NEW-QR-MARKER") {
					t.Fatalf("QING_NEW_UI=%q 时 /qr 应走新前端", v)
				}
				continue
			}
			if !got.sameAs(baseline[path]) {
				t.Fatalf("产物存在 + QING_NEW_UI=%q 时未迁移路由 GET %s 与基线不一致：code got=%d want=%d; headers got=%v want=%v; body len got=%d want=%d",
					v, path, got.code, baseline[path].code, got.header, baseline[path].header, len(got.body), len(baseline[path].body))
			}
		}
	}
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// /assets/* 正常面：映射 dist/app/assets/<name>，按扩展名给 Content-Type，
// 带内容哈希（Vite [name]-[8位hash].[ext]）的分片长缓存 immutable，
// 无哈希的不得长缓存。走真实 Handler（mux 注册 → lanGuard → csrfGuard GET 放行）。
func TestHandleNewUIAssets_ServesDistAssets(t *testing.T) {
	srv := newTestServerWithProxy(t)
	injectDist(srv, map[string]string{
		"app/assets/qr-De2FaB1c.js":       "console.log('QR-CHUNK')",
		"app/assets/qr-De2FaB1c.css":      ".qr{}",
		"app/assets/fonts-mi1XyZ9e.woff2": "WOFF2",
		"app/assets/logo-A1b2C3d4.svg":    "<svg/>",
		"app/assets/logo.png":             "PNG",
	})
	cases := []struct {
		path        string
		contentType string
		cache       string
		body        string
	}{
		{"/assets/qr-De2FaB1c.js", "application/javascript; charset=utf-8", "public, max-age=31536000, immutable", "console.log('QR-CHUNK')"},
		{"/assets/qr-De2FaB1c.css", "text/css; charset=utf-8", "public, max-age=31536000, immutable", ".qr{}"},
		{"/assets/fonts-mi1XyZ9e.woff2", "font/woff2", "public, max-age=31536000, immutable", "WOFF2"},
		{"/assets/logo-A1b2C3d4.svg", "image/svg+xml", "public, max-age=31536000, immutable", "<svg/>"},
		// 无内容哈希 ⇒ 内容可能原地变 ⇒ 禁长缓存（但也不得给 immutable）
		{"/assets/logo.png", "image/png", "no-cache", "PNG"},
	}
	for _, c := range cases {
		rec := getUI(t, srv, c.path)
		if rec.Code != 200 {
			t.Fatalf("GET %s = %d，应 200", c.path, rec.Code)
		}
		if rec.Body.String() != c.body {
			t.Fatalf("GET %s body = %q，应 %q", c.path, rec.Body.String(), c.body)
		}
		if ct := rec.Header().Get("Content-Type"); ct != c.contentType {
			t.Fatalf("GET %s Content-Type = %q，应 %q", c.path, ct, c.contentType)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != c.cache {
			t.Fatalf("GET %s Cache-Control = %q，应 %q", c.path, cc, c.cache)
		}
	}
}

// /assets/* 路径清洗：.. 与越界路径一律拒（404）。ServeMux 会先把含 ..
// 的 URL 重定向到清洗后的路径，所以每种形态都按「跟随重定向后的最终码」断言。
func TestHandleNewUIAssets_RejectsTraversal(t *testing.T) {
	srv := newTestServerWithProxy(t)
	// 注入一份「诱饵」：若清洗失效，/assets/../app/qr.html 就该把它读出来
	injectDist(srv, map[string]string{"app/qr.html": "SECRET-ENTRY", "app/assets/ok.js": "OK"})
	for _, bad := range []string{
		"/assets/../app/qr.html",
		"/assets/..%2Fapp%2Fqr.html",
		"/assets/%2e%2e/app/qr.html",
		"/assets/ok.js/../../../app/qr.html",
		"/assets/",
	} {
		rec := getUI(t, srv, bad)
		if rec.Code == 301 || rec.Code == 307 || rec.Code == 308 {
			rec = getUI(t, srv, rec.Header().Get("Location"))
		}
		if rec.Code != 404 {
			t.Fatalf("越界路径 %s 最终应 404，实得 %d（body=%.80q）", bad, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "SECRET-ENTRY") {
			t.Fatalf("越界路径 %s 读到了产物内容（路径穿越未挡住）", bad)
		}
	}
	// 正常分片不受影响
	if rec := getUI(t, srv, "/assets/ok.js"); rec.Code != 200 || rec.Body.String() != "OK" {
		t.Fatalf("清洗不得误伤正常分片，实得 %d %q", rec.Code, rec.Body.String())
	}
}

// 产物缺失：/assets/* 一律 404（与基线上该 URL 落进 handleUI 的 404 同形同码）。
func TestHandleNewUIAssets_MissingArtifacts404(t *testing.T) {
	srv := newTestServerWithProxy(t)
	injectEmptyDist(srv) // 明确无产物（不赌编译期嵌入的 dist 里没有同名分片）
	for _, path := range []string{"/assets/qr-De2FaB1c.js", "/assets/anything.txt"} {
		rec := getUI(t, srv, path)
		if rec.Code != 404 {
			t.Fatalf("产物缺失时 GET %s = %d，应 404", path, rec.Code)
		}
	}
	// 产物在但该分片不在，同样 404
	injectDist(srv, map[string]string{"app/qr.html": "x"})
	if rec := getUI(t, srv, "/assets/gone-De2FaB1c.js"); rec.Code != 404 {
		t.Fatalf("分片不在时 GET = %d，应 404", rec.Code)
	}
}

// 占位文件钉子：dist 目录必须恒有至少一个文件入库（.gitkeep），
// 保证 `//go:embed all:dist` 在任何检出状态下都能编译——纯 Go 开发者不装 Node 也能 build。
func TestNewUIDist_EmbedPlaceholderAlwaysPresent(t *testing.T) {
	if _, err := fs.ReadFile(distFS, "dist/.gitkeep"); err != nil {
		t.Fatalf("dist/.gitkeep 必须入库且能从 embed 读到（all:dist 编译保证）：%v", err)
	}
}
