// ui_assets_test.go —— 外置 UI（磁盘优先 / 内嵌兜底 / 热重载 / 降级）的回归护栏。
//
// 为什么必须有：这条通道让「改前端不重编 exe」，但它同时引入了一堆**静默**失败模式 ——
// 低分回落错了（该用磁盘却用了旧内嵌）、半写文件把界面弄白屏、URL 穿越读到任意文件。
// 这些都不会让构建报错，也不会有任何 UI 断言发现，只能靠这里的定向用例钉住。
package uisrv

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeUI 在 dir 下写一个资源文件，并把 mtime 固定为指定时刻（避免文件系统时间戳精度干扰）。
func writeUI(t *testing.T, dir, name, content string, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
}

func embedOf(t *testing.T, name string) []byte {
	t.Helper()
	b, err := uiFS.ReadFile(name)
	if err != nil {
		t.Fatalf("embed 里没有 %s：%v", name, err)
	}
	return b
}

// 磁盘优先：ui\index.html 存在 ⇒ 用它，而不是内嵌那份。
func TestUIAssets_DiskPriority(t *testing.T) {
	dir := t.TempDir()
	writeUI(t, dir, "index.html", "<html>DISK</html>", time.Now())
	u := newUIAssetsAt(dir)
	got, err := u.read("index.html")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != "<html>DISK</html>" {
		t.Fatalf("应取磁盘那份，实得 %q", got)
	}
	if bytes.Equal(got, embedOf(t, "index.html")) {
		t.Fatal("取到的竟是内嵌那份（磁盘优先失效）")
	}
	if u.sourceOf("index.html") != "disk" {
		t.Fatalf("来源应记为 disk，实得 %q", u.sourceOf("index.html"))
	}
}

// 内嵌兜底：ui 目录不存在（= 未启用外置的常态）⇒ 必须拿到内嵌内容，且不报错。
func TestUIAssets_EmbedFallbackWhenDirMissing(t *testing.T) {
	u := newUIAssetsAt(filepath.Join(t.TempDir(), "不存在的ui目录"))
	got, err := u.read("index.html")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, embedOf(t, "index.html")) {
		t.Fatal("ui 目录缺失时应回落内嵌")
	}
	if u.sourceOf("index.html") != "embed" {
		t.Fatalf("来源应记为 embed，实得 %q", u.sourceOf("index.html"))
	}
}

// 逐文件回落：目录里只放了 favicon.ico，index.html 必须仍走内嵌。
func TestUIAssets_PerFileFallback(t *testing.T) {
	dir := t.TempDir()
	writeUI(t, dir, "favicon.ico", "ICO-DISK", time.Now())
	u := newUIAssetsAt(dir)
	if got, _ := u.read("favicon.ico"); string(got) != "ICO-DISK" {
		t.Fatalf("favicon 应取磁盘那份，实得 %q", got)
	}
	if got, err := u.read("index.html"); err != nil || !bytes.Equal(got, embedOf(t, "index.html")) {
		t.Fatal("没放 index.html 时应逐文件回落内嵌")
	}
}

// 热重载：同一份资源的 mtime 变了就要重读（**同长度**改写也要生效 ⇒ 证明看的是 mtime 而非仅 size）。
func TestUIAssets_HotReload(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-time.Hour)
	writeUI(t, dir, "index.html", "AAAA", base)
	u := newUIAssetsAt(dir)

	if got, _ := u.read("index.html"); string(got) != "AAAA" {
		t.Fatalf("首读应得 AAAA，实得 %q", got)
	}
	// 同长度、mtime 前进 ⇒ 必须重读
	writeUI(t, dir, "index.html", "BBBB", base.Add(2*time.Second))
	if got, _ := u.read("index.html"); string(got) != "BBBB" {
		t.Fatalf("mtime 变化后应得 BBBB（同长度也要重载），实得 %q", got)
	}
	// 长度也变 ⇒ 同样重读
	writeUI(t, dir, "index.html", "CCCCCC", base.Add(4*time.Second))
	if got, _ := u.read("index.html"); string(got) != "CCCCCC" {
		t.Fatalf("改长度后应得 CCCCCC，实得 %q", got)
	}
	// 不变 ⇒ 命中缓存（内容一致即可，这条主要防「每次重读」回归）
	if got, _ := u.read("index.html"); string(got) != "CCCCCC" {
		t.Fatalf("未变更时应命中缓存，实得 %q", got)
	}
}

// 降级 · 有上次成功缓存：文件被截断成 0 字节（编辑器 truncate 后正在写）⇒ 用上一次成功的那份。
func TestUIAssets_EmptyFileUsesLastGood(t *testing.T) {
	dir := t.TempDir()
	base := time.Now().Add(-time.Hour)
	writeUI(t, dir, "index.html", "GOOD-CONTENT", base)
	u := newUIAssetsAt(dir)
	if got, _ := u.read("index.html"); string(got) != "GOOD-CONTENT" {
		t.Fatalf("首读应得 GOOD-CONTENT，实得 %q", got)
	}
	writeUI(t, dir, "index.html", "", base.Add(2*time.Second))
	if got, _ := u.read("index.html"); string(got) != "GOOD-CONTENT" {
		t.Fatalf("读到 0 字节时应退回上一次成功缓存，实得 %q", got)
	}
}

// 降级 · 无缓存：一上来就是 0 字节 ⇒ 回落内嵌（不能白屏、不能报错）。
func TestUIAssets_EmptyFileFallsBackToEmbed(t *testing.T) {
	dir := t.TempDir()
	writeUI(t, dir, "index.html", "", time.Now())
	u := newUIAssetsAt(dir)
	got, err := u.read("index.html")
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, embedOf(t, "index.html")) {
		t.Fatal("无缓存时读到 0 字节应回落内嵌")
	}
}

// 降级 · 文件被删：仍给「上一次成功」那份 —— 编辑器「写临时文件 + 改名」的空窗
// 不该让界面闪回旧的内嵌版。想真正回内嵌：QING_UI_DISK=0 或重启（缓存清空）。
func TestUIAssets_DeletedFileKeepsLastGood(t *testing.T) {
	dir := t.TempDir()
	writeUI(t, dir, "index.html", "LAST-GOOD", time.Now())
	u := newUIAssetsAt(dir)
	if got, _ := u.read("index.html"); string(got) != "LAST-GOOD" {
		t.Fatalf("首读应得 LAST-GOOD，实得 %q", got)
	}
	if err := os.Remove(filepath.Join(dir, "index.html")); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if got, _ := u.read("index.html"); string(got) != "LAST-GOOD" {
		t.Fatalf("文件被删时应保留上一次成功缓存，实得 %q", got)
	}
}

// 安全：白名单以外的资源名**不得**读磁盘（防 URL 路径穿越 / 误读任意文件）。
func TestUIAssets_AllowListBlocksOtherNames(t *testing.T) {
	dir := t.TempDir()
	writeUI(t, dir, "secret.txt", "TOP-SECRET", time.Now())
	u := newUIAssetsAt(dir)
	if _, err := u.read("secret.txt"); err == nil {
		t.Fatal("白名单以外的名字必须走 embed（此处应 404），却读到了磁盘内容")
	}
}

// QING_UI_DISK=0 ⇒ 即使磁盘有文件也强制走内嵌（排障 / 对照验证）。
func TestUIAssets_DiskDisabledByEnv(t *testing.T) {
	dir := t.TempDir()
	writeUI(t, dir, "index.html", "<html>DISK</html>", time.Now())
	t.Setenv(uiDiskEnv, "0")
	u := newUIAssetsAt(dir)
	if u.diskOn {
		t.Fatal("QING_UI_DISK=0 时 diskOn 应为 false")
	}
	if got, _ := u.read("index.html"); !bytes.Equal(got, embedOf(t, "index.html")) {
		t.Fatal("QING_UI_DISK=0 时应强制内嵌")
	}
}

// QING_UI_DIR 覆盖「去哪找」；未设时默认 = exe 同级 ui\。
func TestUIAssets_DirFromEnv(t *testing.T) {
	t.Setenv(uiDirEnv, `D:\some\custom\ui`)
	if got := uiDirFromEnv(); got != `D:\some\custom\ui` {
		t.Fatalf("QING_UI_DIR 未生效，实得 %q", got)
	}
	t.Setenv(uiDirEnv, "")
	exe, err := os.Executable()
	if err != nil {
		t.Skipf("拿不到 exe 路径：%v", err)
	}
	want := filepath.Join(filepath.Dir(exe), "ui")
	if got := uiDirFromEnv(); got != want {
		t.Fatalf("默认 ui 目录应为 exe 同级，want %q got %q", want, got)
	}
}

// 一致性检查：磁盘那份与内嵌不同 ⇒ mismatch 要点名它（启动日志据此告警）。
func TestUIAssets_StartupSummaryReportsMismatch(t *testing.T) {
	dir := t.TempDir()
	writeUI(t, dir, "index.html", "<html>DIFFERENT</html>", time.Now())
	t.Setenv("QING_STARTUP_LOG", filepath.Join(t.TempDir(), "startup.log"))
	u := newUIAssetsAt(dir)
	src, mm := u.startupSummary()
	if !strings.Contains(src, "index.html:disk") || !strings.Contains(src, "favicon.ico:embed") {
		t.Fatalf("来源摘要不对：%s", src)
	}
	if mm != "index.html" {
		t.Fatalf("应点名 index.html 不一致，实得 %q", mm)
	}
}

// 端到端（走真实 Handler）：/ 与 /settings 都返回磁盘那份 index.html，
// 未放 favicon 时仍回落内嵌；放了 favicon 则走磁盘且**禁长缓存**（复核 G5）。
func TestHandleUI_ServesExternalIndex(t *testing.T) {
	root := t.TempDir()
	uiDir := filepath.Join(root, "ui")
	writeUI(t, uiDir, "index.html", "<!doctype html><title>EXT</title>disk-marker", time.Now())
	t.Setenv(uiDirEnv, uiDir)
	t.Setenv("QING_STARTUP_LOG", filepath.Join(root, "startup.log"))
	srv := newTestServerWithProxy(t)

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "127.0.0.1:1234" // lanGuard 只放行回环
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}
	for _, p := range []string{"/", "/settings", "/ai"} {
		rec := get(p)
		if rec.Code != 200 {
			t.Fatalf("GET %s = %d", p, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "disk-marker") {
			t.Fatalf("GET %s 应返回磁盘那份（含 disk-marker）", p)
		}
	}
	rec := get("/favicon.ico")
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), embedOf(t, "favicon.ico")) {
		t.Fatalf("favicon.ico 应回落内嵌（code=%d len=%d）", rec.Code, rec.Body.Len())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Fatalf("内嵌 favicon 应保留长缓存，实得 %q", cc)
	}

	// 外置 favicon ⇒ 走磁盘 + 禁长缓存（否则「刷新即生效」对 favicon 不成立）
	writeUI(t, uiDir, "favicon.ico", "ICO-DISK", time.Now())
	rec = get("/favicon.ico")
	if rec.Code != 200 || rec.Body.String() != "ICO-DISK" {
		t.Fatalf("外置 favicon 应走磁盘（code=%d body=%q）", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("外置 favicon 必须禁长缓存（复核 G5），实得 %q", cc)
	}
}

func TestHandleUI_WebAssets(t *testing.T) {
	root := t.TempDir()
	uiDir := filepath.Join(root, "ui")
	t.Setenv(uiDirEnv, uiDir)
	t.Setenv("QING_STARTUP_LOG", filepath.Join(root, "startup.log"))
	srv := newTestServerWithProxy(t)

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "127.0.0.1:1234"
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}

	var firstCSS, firstJS string
	for _, n := range uiAssetNames {
		if strings.HasPrefix(n, "web/css/") && firstCSS == "" {
			firstCSS = n
		}
		if strings.HasPrefix(n, "web/js/") && firstJS == "" {
			firstJS = n
		}
	}
	if firstCSS == "" || firstJS == "" {
		t.Fatalf("uiAssetNames 应自动收录 web/css 与 web/js 资产: %v", uiAssetNames)
	}

	rec := get("/" + firstCSS)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("GET /%s code=%d ct=%q", firstCSS, rec.Code, rec.Header().Get("Content-Type"))
	}
	rec = get("/" + firstJS)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/javascript") {
		t.Fatalf("GET /%s code=%d ct=%q", firstJS, rec.Code, rec.Header().Get("Content-Type"))
	}

	// 外置磁盘覆盖
	extPath := filepath.Join(uiDir, filepath.FromSlash(firstJS))
	if err := os.MkdirAll(filepath.Dir(extPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(extPath, []byte("/* disk-web-js */"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = get("/" + firstJS)
	if rec.Code != 200 || rec.Body.String() != "/* disk-web-js */" {
		t.Fatalf("外置 /%s 应走磁盘，实得 code=%d body=%q", firstJS, rec.Code, rec.Body.String())
	}

	// 路径穿越应被阻断：ServeMux 清洗重定向后最终 404，编码斜杠直达 handleUI 也返回 404
	for _, bad := range []string{"/web/../uisrv.go", "/../uisrv.go", "/web/..%2Fuisrv.go"} {
		rec = get(bad)
		if rec.Code == 307 {
			loc := rec.Header().Get("Location")
			rec = get(loc)
		}
		if rec.Code != 404 {
			t.Fatalf("路径穿越 %s 最终应返回 404，实得 %d", bad, rec.Code)
		}
	}
}

func TestResolveDefaultUIDir_DarwinBundlePrefersResources(t *testing.T) {
	exe := "/Applications/qing.app/Contents/MacOS/qing"
	got := resolveDefaultUIDir(exe, "darwin", func(dir string) bool {
		return filepath.ToSlash(dir) == "/Applications/qing.app/Contents/Resources/ui"
	})
	if filepath.ToSlash(got) != "/Applications/qing.app/Contents/Resources/ui" {
		t.Fatalf("resolveDefaultUIDir = %q, want Contents/Resources/ui", got)
	}
	fallback := resolveDefaultUIDir(exe, "darwin", func(string) bool { return false })
	if filepath.ToSlash(fallback) != "/Applications/qing.app/Contents/MacOS/ui" {
		t.Fatalf("fallback = %q, want Contents/MacOS/ui", fallback)
	}
}
