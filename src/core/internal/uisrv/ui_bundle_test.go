package uisrv

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestUIBundleAllRoutes(t *testing.T) {
	t.Setenv(uiDiskEnv, "0")
	t.Setenv(uiBundleEnv, "1")
	t.Setenv(childLibsEnv, "1")

	srv := &Server{
		ui:      newUIAssetsAt(""),
		bundler: newUIBundler(),
	}
	srv.ui.diskOn = false

	cssRe := regexp.MustCompile(`<link\s+rel="stylesheet"\s+href="([^"]+)"`)
	jsRe := regexp.MustCompile(`<script\s+src="([^"]+)"`)

	// 主窗口：18 CSS -> 1 Bundle，75 JS -> <= 4 个脚本标签，完整 DOM 不裁剪
	mainHTML, err := srv.renderIndexHTML("/", "dark")
	if err != nil {
		t.Fatalf("renderIndexHTML(/): %v", err)
	}
	mainStr := string(mainHTML)
	mainCSS := cssRe.FindAllStringSubmatch(mainStr, -1)
	if len(mainCSS) != 1 {
		t.Fatalf("主窗 CSS 标签数=%d，期望合并为 1 个 Bundle", len(mainCSS))
	}
	if !strings.HasPrefix(mainCSS[0][1], "/__bundle/css/") {
		t.Fatalf("主窗 CSS 未走内存 Bundle: %s", mainCSS[0][1])
	}
	mainJS := jsRe.FindAllStringSubmatch(mainStr, -1)
	if len(mainJS) > 5 {
		t.Fatalf("主窗 JS 标签数=%d，期望 <= 5 个 Bundle", len(mainJS))
	}
	for _, mustDOM := range []string{`id="bodyRow"`, `id="setDrawer"`, `id="aiPage"`, `id="bootMask"`, `id="toast"`, `id="cfmDlg"`} {
		if !strings.Contains(mainStr, mustDOM) {
			t.Fatalf("主窗缺少必备 DOM %s", mustDOM)
		}
	}
	if strings.Contains(mainStr, `id="hostsPage"`) {
		t.Fatalf("主窗不应再下发仅子窗专属的 #hostsPage 容器")
	}

	// 验证 Bundle 端点返回 200 + immutable
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, mainCSS[0][1], nil)
	srv.handleUIBundle(rec, req)
	if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
		t.Fatalf("GET %s code=%d len=%d", mainCSS[0][1], rec.Code, rec.Body.Len())
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("Bundle Cache-Control=%q 缺少 immutable", rec.Header().Get("Cache-Control"))
	}

	// 验证全部 29 个子路由：
	// 1. CSS 合并为 1 个，JS 合并为 <= 4 个；
	// 2. 公共容器（childTitleBar / bootMask / toast / cfmDlg）全部保留；
	// 3. 路由专属容器保留，且总 HTML 显著小于主窗。
	routeMustDOM := map[string]string{
		"/settings":     `id="setDrawer"`,
		"/detail":       `id="bodyRow"`,
		"/ai":           `id="aiPage"`,
		"/terminal":     `id="termPage"`,
		"/codec":        `id="codecPage"`,
		"/devtools":     `id="dtPage"`,
		"/ipquery":      `id="ipqPage"`,
		"/curlopt":      `id="coPage"`,
		"/reverseproxy": `id="rpPage"`,
		"/shortcuts":    `id="scPage"`,
		"/mcpwin":       `id="mcpPage"`,
		"/throttlewin":  `id="throttlePage"`,
		"/hostswin":     `id="hostsPage"`,
		"/gateway":      `id="gwPage"`,
		"/ssl":          `id="sslPage"`,
		"/qr":           `id="qwPage"`,
		"/breakpoint":   `id="bpPage"`,
		"/bpexec":       `id="bpexecPage"`,
		"/bpresp":       `id="bpexecPage"`,
		"/mirror":       `id="itcPage"`,
		"/script":       `id="itcPage"`,
	}

	for route := range childLibNeedsByRoute {
		html, err := srv.renderIndexHTML(route, "dark")
		if err != nil {
			t.Fatalf("renderIndexHTML(%s): %v", route, err)
		}
		s := string(html)
		cMatches := cssRe.FindAllStringSubmatch(s, -1)
		if len(cMatches) != 1 {
			t.Fatalf("路由 %s CSS 标签数=%d，期望 1", route, len(cMatches))
		}
		jMatches := jsRe.FindAllStringSubmatch(s, -1)
		if len(jMatches) == 0 || len(jMatches) > 5 {
			t.Fatalf("路由 %s JS 标签数=%d，期望 1..5", route, len(jMatches))
		}
		for _, common := range []string{`id="childTitleBar"`, `id="bootMask"`, `id="toast"`, `id="cfmDlg"`} {
			if !strings.Contains(s, common) {
				t.Fatalf("路由 %s 误裁了公共 DOM %s", route, common)
			}
		}
		if must, ok := routeMustDOM[route]; ok && !strings.Contains(s, must) {
			t.Fatalf("路由 %s 缺少自身主容器 %s", route, must)
		}
		if len(html) >= len(mainHTML) {
			t.Fatalf("路由 %s DOM 裁剪未生效：len=%d >= main=%d", route, len(html), len(mainHTML))
		}
		// 抽查所有生成的 JS Bundle 均可在端点读取到非空内容
		for _, jm := range jMatches {
			if !strings.HasPrefix(jm[1], "/__bundle/js/") {
				continue
			}
			r2 := httptest.NewRecorder()
			srv.handleUIBundle(r2, httptest.NewRequest(http.MethodGet, jm[1], nil))
			if r2.Code != http.StatusOK || r2.Body.Len() == 0 {
				t.Fatalf("路由 %s JS Bundle %s 读取失败 code=%d", route, jm[1], r2.Code)
			}
		}
	}
}

func TestUIBundleDisableAndHotReload(t *testing.T) {
	dir := t.TempDir()
	// 写一份最小外置 CSS 用于验证热重载使 Bundle 哈希自动更新
	if err := os.MkdirAll(filepath.Join(dir, "web", "css"), 0o755); err != nil {
		t.Fatal(err)
	}
	tokPath := filepath.Join(dir, "web", "css", "tokens.css")
	if err := os.WriteFile(tokPath, []byte(":root{--x:1}"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv(uiDiskEnv, "1")
	t.Setenv(uiBundleEnv, "1")
	srv := &Server{
		ui:      newUIAssetsAt(dir), // statTTL=0，立刻感知磁盘修改
		bundler: newUIBundler(),
	}
	cssRe := regexp.MustCompile(`href="(/__bundle/css/[^"]+)"`)

	h1, err := srv.renderIndexHTML("/settings", "dark")
	if err != nil {
		t.Fatal(err)
	}
	m1 := cssRe.FindSubmatch(h1)
	if len(m1) != 2 {
		t.Fatalf("首次渲染未生成 CSS Bundle")
	}

	// 修改磁盘文件 -> Bundle URL 哈希必须变化
	if err := os.WriteFile(tokPath, []byte(":root{--x:2;/* changed */}"), 0o644); err != nil {
		t.Fatal(err)
	}
	h2, err := srv.renderIndexHTML("/settings", "dark")
	if err != nil {
		t.Fatal(err)
	}
	m2 := cssRe.FindSubmatch(h2)
	if len(m2) != 2 {
		t.Fatalf("热更新后未生成 CSS Bundle")
	}
	if string(m1[1]) == string(m2[1]) {
		t.Fatalf("磁盘修改后 CSS Bundle URL 未更新: %s", m1[1])
	}

	// 关闭开关 QING_UI_BUNDLE=0 -> 回退零散资源
	t.Setenv(uiBundleEnv, "0")
	hOff, err := srv.renderIndexHTML("/settings", "dark")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(hOff), "/__bundle/") {
		t.Fatalf("QING_UI_BUNDLE=0 时不应包含 /__bundle/ 引用")
	}
}
