package uisrv

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qing/core/internal/proxy"
)

func TestServeIndexWithChildLibsTrimDetailAndRoutes(t *testing.T) {
	indexHTML, err := uiFS.ReadFile("index.html")
	if err != nil {
		t.Fatalf("读取内嵌 index.html 失败: %v", err)
	}
	if workerData, err := uiFS.ReadFile("web/js/detail_hl_worker.js"); err != nil || len(workerData) == 0 {
		t.Fatalf("detail_hl_worker.js 应通过 go:embed web 自动内嵌: err=%v len=%d", err, len(workerData))
	}
	if coreData, err := uiFS.ReadFile("web/js/detail_hl_core.js"); err != nil || len(coreData) == 0 {
		t.Fatalf("detail_hl_core.js 应通过 go:embed web 自动内嵌: err=%v len=%d", err, len(coreData))
	}

	// /detail 应保留详情与高亮依赖，裁剪无关重模块
	rec := httptest.NewRecorder()
	if !serveIndexWithChildLibs(rec, indexHTML, "/detail") {
		t.Fatalf("期望 /detail 命中子路由裁剪")
	}
	body := rec.Body.String()
	for _, mustHave := range []string{
		`<script src="/detail.js"></script>`,
		`<script src="/hljs.bundle.js"></script>`,
		`<script src="/editor.bundle.js"></script>`,
	} {
		if !strings.Contains(body, mustHave) {
			t.Errorf("/detail 缺少必需脚本: %s", mustHave)
		}
	}
	for _, mustDrop := range []string{
		`/rest.js`,
		`/qrcode.min.js`,
		`/web/js/ai_chat_settings.js`,
		`/web/js/ai_cards_tasks.js`,
		`/web/css/rules_scripts.css`,
		`/web/js/rules_scripts.js`,
		`/web/js/rules_mirror.js`,
		`/web/js/rules_throttle_mcp.js`,
		`/web/css/rules_hosts.css`,
		`/web/js/rules_hosts.js`,
	} {
		if strings.Contains(body, mustDrop) {
			t.Errorf("/detail 不应加载无关脚本: %s", mustDrop)
		}
	}

	// 各专属路由必须保留自身模块
	checks := []struct {
		route string
		want  string
	}{
		{"/ai", "/web/js/ai_chat_settings.js"},
		{"/ai", "/web/js/ai_cards_tasks.js"},
		{"/ai", "/web/js/rules_throttle_mcp.js"},
		{"/settings", "/web/js/ai_chat_settings.js"},
		{"/settings", "/web/js/rules_throttle_mcp.js"},
		{"/script", "/web/css/rules_scripts.css"},
		{"/script", "/web/js/rules_scripts.js"},
		{"/mirror", "/web/js/rules_mirror.js"},
		{"/throttlewin", "/web/js/rules_throttle_mcp.js"},
		{"/hostswin", "/web/js/rules_throttle_mcp.js"},
		{"/mcpwin", "/web/js/rules_throttle_mcp.js"},
		{"/modassist", "/detail.css"},
		{"/modassist", "/hljs.bundle.js"},
		{"/modassist", "/web/js/detail_forms.js"},
		{"/modassist", "/web/js/rules_mod_assist.js"},
	}
	for _, tc := range checks {
		r := httptest.NewRecorder()
		if !serveIndexWithChildLibs(r, indexHTML, tc.route) {
			t.Fatalf("路由 %s 应命中裁剪", tc.route)
		}
		if !strings.Contains(r.Body.String(), tc.want) {
			t.Errorf("路由 %s 丢失自身必需脚本: %s", tc.route, tc.want)
		}
	}

	// 所有已登记子路由都必须保留全局引导与入口脚本，避免卡在 #bootMask
	for route := range childLibNeedsByRoute {
		r := httptest.NewRecorder()
		if !serveIndexWithChildLibs(r, indexHTML, route) {
			t.Fatalf("路由 %s 应命中裁剪", route)
		}
		body := r.Body.String()
		for _, coreScript := range []string{
			`<script src="/web/js/rules_gateway_qr.js"></script>`,
			`<script src="/web/js/app_boot.js"></script>`,
		} {
			if !strings.Contains(body, coreScript) {
				t.Errorf("路由 %s 丢失核心引导脚本: %s", route, coreScript)
			}
		}
	}

	// 主窗不走子路由裁剪
	rMain := httptest.NewRecorder()
	if serveIndexWithChildLibs(rMain, indexHTML, "/") {
		t.Fatalf("主窗 / 不应走子路由裁剪")
	}
}

func TestHandleUIInjectInitialTheme(t *testing.T) {
	srv := &Server{ui: newUIAssetsAt("")}

	for _, tc := range []struct {
		theme     string
		wantHTML  string
		wantBody  string
		forbidStr string
	}{
		{
			theme:     "light",
			wantHTML:  `<html lang="zh-CN" class="stale-hover light" data-ssr-theme="light">`,
			wantBody:  `<body class="booting light">`,
			forbidStr: `<body class="booting">`,
		},
		{
			theme:     "dark",
			wantHTML:  `<html lang="zh-CN" class="stale-hover" data-ssr-theme="dark">`,
			wantBody:  `<body class="booting">`,
			forbidStr: `<body class="booting light">`,
		},
	} {
		srv.cfgMu.Lock()
		srv.cfg.Theme = tc.theme
		srv.cfg.EffectiveTheme = tc.theme
		srv.cfgMu.Unlock()

		for _, route := range []string{"/", "/bpexec", "/settings"} {
			req := httptest.NewRequest(http.MethodGet, route, nil)
			rec := httptest.NewRecorder()
			srv.handleUI(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("theme=%s route=%s status=%d", tc.theme, route, rec.Code)
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.wantHTML) {
				t.Errorf("theme=%s route=%s 缺少 %s", tc.theme, route, tc.wantHTML)
			}
			if !strings.Contains(body, tc.wantBody) {
				t.Errorf("theme=%s route=%s 缺少 %s", tc.theme, route, tc.wantBody)
			}
			if strings.Contains(body, tc.forbidStr) {
				t.Errorf("theme=%s route=%s 不应出现 %s", tc.theme, route, tc.forbidStr)
			}
			if !strings.Contains(body, `/web/js/app_boot.js`) && !strings.Contains(body, `/__bundle/js/`) {
				t.Errorf("theme=%s route=%s 缺少启动脚本引用", tc.theme, route)
			}
		}
	}
}

func TestHandleUIAllChildRoutesReturn200(t *testing.T) {
	srv := &Server{ui: newUIAssetsAt("")}
	for route := range childLibNeedsByRoute {
		req := httptest.NewRequest(http.MethodGet, route, nil)
		rec := httptest.NewRecorder()
		srv.handleUI(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("子窗口路由 %s 返回状态码 %d, 期望 200", route, rec.Code)
		}
	}
}

func TestHandleUIStaticAssetVersionedImmutableCache(t *testing.T) {
	t.Setenv("QING_UI_BUNDLE", "0")
	srv := &Server{ui: newUIAssetsAt("")}

	// 1. HTML 输出应为静态 JS/CSS 注入 ?v=<hash8>
	recHTML := httptest.NewRecorder()
	srv.handleUI(recHTML, httptest.NewRequest(http.MethodGet, "/settings", nil))
	html := recHTML.Body.String()
	h := srv.ui.hashOf("web/js/app_boot.js")
	if len(h) != 8 {
		t.Fatalf("期望 8 位短哈希, 实际=%q", h)
	}
	wantTag := `/web/js/app_boot.js?v=` + h
	if !strings.Contains(html, wantTag) {
		t.Fatalf("期望 HTML 包含版本化脚本 %s", wantTag)
	}
	// /settings 应裁剪掉主窗与无关工具/重写编辑器脚本
	for _, drop := range []string{
		"/web/js/history_workbench.js",
		"/web/js/rules_rewrite_editor.js",
		"/web/js/tool_windows.js",
		"/web/js/detail_ws_decode.js",
		"/web/js/detail_forms.js",
	} {
		if strings.Contains(html, drop) {
			t.Errorf("/settings 不应加载无关脚本 %s", drop)
		}
	}

	// 2. 携带匹配 ?v=<hash> 请求 JS/CSS 应返回 immutable 长缓存
	recHit := httptest.NewRecorder()
	srv.handleUI(recHit, httptest.NewRequest(http.MethodGet, "/web/js/app_boot.js?v="+h, nil))
	if cc := recHit.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("匹配 ?v= 应返回 immutable 缓存, 实际=%q", cc)
	}

	// 3. 无 ?v= 或不匹配 ?v= 应保持 no-store
	recMiss := httptest.NewRecorder()
	srv.handleUI(recMiss, httptest.NewRequest(http.MethodGet, "/web/js/app_boot.js", nil))
	if cc := recMiss.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("无 ?v= 应返回 no-store, 实际=%q", cc)
	}
	recWrong := httptest.NewRecorder()
	srv.handleUI(recWrong, httptest.NewRequest(http.MethodGet, "/web/js/app_boot.js?v=00000000", nil))
	if cc := recWrong.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("不匹配 ?v= 应返回 no-store, 实际=%q", cc)
	}
}

func TestBreakpointPrewarmNeeds(t *testing.T) {
	ps := proxy.New(":0", nil)
	srv := &Server{srv: ps}

	// 总开关关闭 ⇒ 双 false
	_ = ps.SetBreakpointsE(&proxy.BreakpointStore{
		Enabled: false,
		Items: []*proxy.Breakpoint{
			{ID: "1", Enabled: true, OnRequest: true, OnResponse: true, URLPattern: "*"},
		},
	})
	if req, resp := srv.BreakpointPrewarmNeeds(); req || resp {
		t.Fatalf("总开关关闭时不应预热, got req=%v resp=%v", req, resp)
	}

	// 仅启用请求规则 ⇒ req=true, resp=false
	_ = ps.SetBreakpointsE(&proxy.BreakpointStore{
		Enabled: true,
		Items: []*proxy.Breakpoint{
			{ID: "1", Enabled: true, OnRequest: true, OnResponse: false, URLPattern: "*"},
			{ID: "2", Enabled: false, OnRequest: false, OnResponse: true, URLPattern: "*"},
		},
	})
	if req, resp := srv.BreakpointPrewarmNeeds(); !req || resp {
		t.Fatalf("仅请求规则启用时应只预热请求窗, got req=%v resp=%v", req, resp)
	}

	// 同时启用响应规则 ⇒ 双 true
	_ = ps.SetBreakpointsE(&proxy.BreakpointStore{
		Enabled: true,
		Items: []*proxy.Breakpoint{
			{ID: "1", Enabled: true, OnRequest: true, OnResponse: false, URLPattern: "*"},
			{ID: "2", Enabled: true, OnRequest: false, OnResponse: true, URLPattern: "*"},
		},
	})
	if req, resp := srv.BreakpointPrewarmNeeds(); !req || !resp {
		t.Fatalf("双阶段规则均启用时应双预热, got req=%v resp=%v", req, resp)
	}
}
