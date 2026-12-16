package uisrv

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// TestWindowPagesHideBootMask 守护所有子窗口页在初始化收尾必须淡出整页启动遮罩 #bootMask，
// 否则窗口能被打开却整页白屏。历史上 /mcpwin、/throttlewin 就因漏调 hideBootMask 而白屏。
func TestWindowPagesHideBootMask(t *testing.T) {
	data1, err := uiFS.ReadFile("web/js/rules_throttle_mcp.js")
	if err != nil {
		t.Fatalf("读取 rules_throttle_mcp.js 失败: %v", err)
	}
	data2, err := uiFS.ReadFile("web/js/rules_throttle_win.js")
	if err != nil {
		t.Fatalf("读取 rules_throttle_win.js 失败: %v", err)
	}
	src := string(data1) + "\n" + string(data2)
	for _, fn := range []string{"bindMcpWin", "thInit"} {
		body, ok := extractJSFuncBody(src, fn)
		if !ok {
			t.Fatalf("未找到函数 %s", fn)
		}
		if !strings.Contains(body, "hideBootMask(") {
			t.Fatalf("函数 %s 收尾必须调用 hideBootMask() 淡出 #bootMask，否则子窗白屏", fn)
		}
	}
}

// TestAllChildRoutesNoMissingWindowFlagsOrUnguardedInit 守护全部 26 个子路由：
// 1. 常驻脚本 core_icons_state.js 统一声明 AI_WIN/MCP_WIN_PAGE/THROTTLE_WIN_PAGE，原按需脚本不重复声明；
// 2. rules_gateway_qr.js 的 init() 对被裁剪模块的入口函数具备 typeof 守卫，且 /mcpwin /throttlewin 早退；
// 3. thInit/bindMcpIcon 对非主窗/非自身路由早退；app_boot.js 具备跨窗 BroadcastChannel 广播与异常淡出兜底；
// 4. 全部 26 个子路由经 serveIndexWithChildLibs 裁剪后均保留核心引导脚本。
func TestAllChildRoutesNoMissingWindowFlagsOrUnguardedInit(t *testing.T) {
	readJS := func(rel string) string {
		t.Helper()
		b, err := uiFS.ReadFile(rel)
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", rel, err)
		}
		return string(b)
	}

	coreIcons := readJS("web/js/core_icons_state.js")
	for _, flag := range []string{"const AI_WIN =", "const MCP_WIN_PAGE =", "const THROTTLE_WIN_PAGE ="} {
		if !strings.Contains(coreIcons, flag) {
			t.Fatalf("core_icons_state.js 必须常驻声明 %q", flag)
		}
	}

	aiChat := readJS("web/js/ai_chat_settings.js")
	if strings.Contains(aiChat, "const AI_WIN =") {
		t.Fatal("ai_chat_settings.js 不应重复声明 const AI_WIN")
	}

	tmJS := readJS("web/js/rules_throttle_mcp.js") + "\n" + readJS("web/js/rules_throttle_win.js")
	for _, dup := range []string{"const MCP_WIN_PAGE =", "const THROTTLE_WIN_PAGE ="} {
		if strings.Contains(tmJS, dup) {
			t.Fatalf("rules_throttle_mcp.js 不应重复声明 %q", dup)
		}
	}
	for _, fn := range []string{"bindMcpIcon", "thInit"} {
		body, ok := extractJSFuncBody(tmJS, fn)
		if !ok {
			t.Fatalf("rules_throttle_mcp.js 未找到函数 %s", fn)
		}
		if !strings.Contains(body, "isMainWinPage()") {
			t.Fatalf("rules_throttle_mcp.js 函数 %s 缺少 isMainWinPage() 早退守卫", fn)
		}
	}

	rgq := readJS("web/js/rules_gateway_qr.js")
	initBody, ok := extractJSFuncBody(rgq, "init")
	if !ok {
		t.Fatal("rules_gateway_qr.js 未找到 init()")
	}
	if !strings.Contains(initBody, "MCP_WIN_PAGE || THROTTLE_WIN_PAGE") {
		t.Fatal("rules_gateway_qr.js init() 缺少 MCP_WIN_PAGE || THROTTLE_WIN_PAGE 早退分支")
	}
	for _, fn := range []string{"initAIWindow", "initScriptWindow", "initScriptEditWindow", "initScriptTplWindow", "initInterceptWindow"} {
		if !strings.Contains(initBody, "typeof "+fn+" === 'function'") {
			t.Fatalf("rules_gateway_qr.js init() 调用 %s 前缺少 typeof 守卫", fn)
		}
	}

	bootJS := readJS("web/js/app_boot.js")
	for _, must := range []string{"BroadcastChannel", "navigator.locks", "runBootStep", "hideBootMask"} {
		if !strings.Contains(bootJS, must) {
			t.Fatalf("app_boot.js 缺少关键机制 %q", must)
		}
	}

	indexHTML, err := uiFS.ReadFile("index.html")
	if err != nil {
		t.Fatalf("读取内嵌 index.html 失败: %v", err)
	}
	if len(childLibNeedsByRoute) != 29 {
		t.Fatalf("childLibNeedsByRoute 路由数=%d, 期望 29", len(childLibNeedsByRoute))
	}
	for route := range childLibNeedsByRoute {
		rec := httptest.NewRecorder()
		if !serveIndexWithChildLibs(rec, indexHTML, route) {
			t.Fatalf("子路由 %s 未命中 serveIndexWithChildLibs", route)
		}
		html := rec.Body.String()
		for _, coreTag := range []string{
			`<script src="/web/js/core_icons_state.js"></script>`,
			`<script src="/web/js/child_shared.js"></script>`,
			`<script src="/web/js/rules_gateway_qr.js"></script>`,
			`<script src="/web/js/app_boot.js"></script>`,
		} {
			if !strings.Contains(html, coreTag) {
				t.Fatalf("子路由 %s 裁剪后缺少核心脚本 %s", route, coreTag)
			}
		}
	}

	// 5. 守护 rules_gateway_qr.js init()：bindMenuShortcuts / bindTabNavAltArrows 必须在全部子窗早退之后，
	// 防止非工具子窗裁剪 tool_windows.js 后抛 ReferenceError 导致主窗口 DOM 外露。
	for _, marker := range []string{"if(BPEXEC_WIN)", "if(BPRES_WIN)", "if(GATEWAY_WIN)", "if(QR_WIN)", "if(AI_WIN)", "if(SSL_WIN)", "if(UPSTREAM_WIN)", "if(SCRIPT_WIN)", "if(SCRIPT_EDIT_WIN)", "if(SCRIPT_TPL_WIN)", "if(MIRROR_WIN)"} {
		mIdx := strings.Index(initBody, marker)
		sIdx := strings.Index(initBody, "bindMenuShortcuts(")
		if mIdx < 0 || sIdx < 0 {
			t.Fatalf("init() 缺少关键标记 %s 或 bindMenuShortcuts", marker)
		}
		if sIdx < mIdx {
			t.Fatalf("rules_gateway_qr.js init() 中 bindMenuShortcuts 位于 %s 之前，裁剪 tool_windows.js 后会导致该子窗崩溃并露出主窗口", marker)
		}
	}

	// 6. 守护 index.html 顶部同步子窗 class 映射覆盖全部 27 个子路由，防止任何初始化异常露出主窗口 DOM。
	idxStr := string(indexHTML)
	for route := range childLibNeedsByRoute {
		if !strings.Contains(idxStr, "'"+route+"':") {
			t.Fatalf("index.html 顶部同步子窗 class 映射缺少路由 %s", route)
		}
	}

	// 7. 守护静态 CSS 对 scripteditwin / scripttplwin 隐藏主窗壳，避免首屏闪烁或异常外露（M5 已迁至 rules_scripts.css）。
	scriptsCSS, err := uiFS.ReadFile("web/css/rules_scripts.css")
	if err != nil {
		t.Fatalf("读取 rules_scripts.css 失败: %v", err)
	}
	for _, cls := range []string{"body.scripteditwin .menubar", "body.scripttplwin .menubar"} {
		if !strings.Contains(string(scriptsCSS), cls) {
			t.Fatalf("rules_scripts.css 缺少静态主窗隐藏规则 %q", cls)
		}
	}

	// 8. 守护跨子路由公共符号在常驻脚本 child_shared.js 中定义且不与裁剪脚本重复声明。
	sharedJS := readJS("web/js/child_shared.js")
	for _, sym := range []string{
		"function codeHLFor(",
		"async function filterValidate(",
		"function filterShowErr(",
		"function mountTooltips(",
		"const THEME_KEY =",
		"function applyTheme(",
		"function applyThemeKernel(",
		"async function syncThemeFromKernel(",
		"function initAccent(",
		"function initSurface(",
		"function bindPendingNewIntents(",
		"function flowRefKey(",
		"function flowApiBase(",
		"function isFavTabId(",
	} {
		if !strings.Contains(sharedJS, sym) {
			t.Fatalf("child_shared.js 缺少公共符号 %q", sym)
		}
	}
	rwEd := readJS("web/js/rules_rewrite_editor.js")
	for _, dup := range []string{"const THEME_KEY =", "const ACCENT_KEY =", "const SURFACE_KEY =", "const CODE_HL_BOUND =", "function filterShowErr(", "function codeHLFor("} {
		if strings.Contains(rwEd, dup) {
			t.Fatalf("rules_rewrite_editor.js 不应重复声明已迁出的 %q", dup)
		}
	}
	histJS := readJS("web/js/history_workbench.js")
	for _, dup := range []string{"const HIST_PANE_KEY =", "const HIST_RETAIN_KEY =", "const FAV_TAB_ID =", "function flowRefKey(", "function isFavTabId("} {
		if strings.Contains(histJS, dup) {
			t.Fatalf("history_workbench.js 不应重复声明已迁出的 %q", dup)
		}
	}
	toolJS := readJS("web/js/tool_windows.js")
	if strings.Contains(toolJS, "function bindPendingNewIntents(") {
		t.Fatal("tool_windows.js 不应重复声明已迁出的 bindPendingNewIntents")
	}
}

// extractJSFuncBody 粗略提取 `function name(` 起、花括号配平到结尾的一段源码。
func extractJSFuncBody(src, name string) (string, bool) {
	idx := strings.Index(src, "function "+name+"(")
	if idx < 0 {
		return "", false
	}
	open := strings.IndexByte(src[idx:], '{')
	if open < 0 {
		return "", false
	}
	start := idx + open
	depth := 0
	for i := start; i < len(src); i++ {
		switch src[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return src[start : i+1], true
			}
		}
	}
	return "", false
}
