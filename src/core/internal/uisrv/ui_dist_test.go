// ui_dist_test.go —— 新前端 dist 磁盘热重载（工单 #22）的接缝 B 护栏：
// 一律走真实 Handler() + httptest，环境变量切开关、临时目录造磁盘产物；
// 内嵌兜底态用 fstest.MapFS 注入（不依赖 Node，风格同 ui_newui_test.go）。
//
// 钉住的行为：
//   - 磁盘 ui/dist/app/（或 QING_UI_DIR/dist/app/）优先于内嵌；
//   - 拿掉磁盘目录后回落内嵌；
//   - 目录级快照：一次页面加载的入口与分片同源，重建替换后不错配；
//   - 快照缓存有界；
//   - 界面指纹随 dist 清单变化、启动日志可见、卡顿状态接口跟随。
package uisrv

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// writeDistFiles 在 baseDir 下按 dist 根相对路径（如 "app/qr.html"）写产物文件，
// 落成 <baseDir>/dist/app/...。mtime 统一固定，避免文件系统时间戳精度干扰。
func writeDistFiles(t *testing.T, baseDir string, files map[string]string) {
	t.Helper()
	for rel, data := range files {
		full := filepath.Join(baseDir, "dist", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("MkdirAll %s: %v", filepath.Dir(full), err)
		}
		if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
			t.Fatalf("WriteFile %s: %v", full, err)
		}
		if err := os.Chtimes(full, testMtime, testMtime); err != nil {
			t.Fatalf("Chtimes %s: %v", full, err)
		}
	}
}

var testMtime = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

// withFakeClock 给磁盘源注入可推进的假钟（评审 m4 的签名 TTL 用），返回「推进时钟」
// 的闭包：每次调用把当前时刻跨过 distSigTTL，下一次读取就会重新探查目录签名。
// 目录状态在中途被改动的用例都必须在断言前推进时钟（TTL 内快照原样是有意行为）。
func withFakeClock(t *testing.T, src *distSource) func() {
	t.Helper()
	now := testMtime
	src.now = func() time.Time { return now }
	return func() { now = now.Add(distSigTTL) }
}

// 磁盘优先与回落（验收第 1 条）：
//
//	a) QING_UI_DIR/dist/app/ 有产物 ⇒ /qr 与 /assets/* 都取磁盘那份（优先于内嵌）；
//	b) 拿掉磁盘 dist 目录 ⇒ 回落内嵌（内嵌那份被重新服务的即证回落成立）；
//	c) QING_UI_DISK=0 ⇒ 即便磁盘有产物也强制内嵌（与旧前端共用同一开关语义：排障/对照）；
//	d) 两个识别位置：QING_UI_DIR 下与 exe 同级 ui/ 下。
func TestHandleUI_DiskDist_PriorityAndFallback(t *testing.T) {
	embedFS := fstest.MapFS{
		"app/qr.html":               &fstest.MapFile{Data: []byte("<!doctype html>EMBED-QR-MARKER")},
		"app/assets/qr-EmBeDd01.js": &fstest.MapFile{Data: []byte("console.log('EMBED-CHUNK')")},
	}
	diskV1 := map[string]string{
		"app/qr.html":               "<!doctype html>DISK-QR-MARKER",
		"app/assets/qr-De2FaB1c.js": "console.log('DISK-CHUNK')",
	}

	t.Run("磁盘优先_QING_UI_DIR", func(t *testing.T) {
		base := t.TempDir()
		writeDistFiles(t, base, diskV1)
		t.Setenv(uiDirEnv, base)
		srv := newTestServerWithProxy(t) // New() 装配 dist 磁盘源（生产路径）
		t.Setenv(newUIEnv, "qr")

		rec := getUI(t, srv, "/qr")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "DISK-QR-MARKER") {
			t.Fatalf("/qr 应取磁盘入口，实得 code=%d body=%.120q", rec.Code, rec.Body.String())
		}
		rec = getUI(t, srv, "/assets/qr-De2FaB1c.js")
		if rec.Code != 200 || rec.Body.String() != "console.log('DISK-CHUNK')" {
			t.Fatalf("/assets 应取磁盘分片，实得 code=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("拿掉磁盘目录_回落内嵌", func(t *testing.T) {
		base := t.TempDir()
		writeDistFiles(t, base, diskV1)
		diskDir := filepath.Join(base, "dist", "app")
		srv := newTestServerWithProxy(t)
		src := newDistSourceAt(diskDir, embedFS, true)
		srv.dist = src
		advanceClock := withFakeClock(t, src)
		t.Setenv(newUIEnv, "qr")

		if rec := getUI(t, srv, "/qr"); !strings.Contains(rec.Body.String(), "DISK-QR-MARKER") {
			t.Fatalf("磁盘在时应取磁盘入口，实得 %.120q", rec.Body.String())
		}
		if err := os.RemoveAll(filepath.Dir(diskDir)); err != nil { // 整个 dist/ 连根拿掉
			t.Fatalf("RemoveAll: %v", err)
		}
		advanceClock() // 跨过签名 TTL ⇒ 下一次读取重新探查（目录已消失）
		rec := getUI(t, srv, "/qr")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "EMBED-QR-MARKER") {
			t.Fatalf("磁盘目录消失后 /qr 应回落内嵌入口，实得 code=%d body=%.120q", rec.Code, rec.Body.String())
		}
		rec = getUI(t, srv, "/assets/qr-EmBeDd01.js")
		if rec.Code != 200 || rec.Body.String() != "console.log('EMBED-CHUNK')" {
			t.Fatalf("磁盘目录消失后 /assets 应回落内嵌分片，实得 code=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("QING_UI_DISK=0_强制内嵌", func(t *testing.T) {
		base := t.TempDir()
		writeDistFiles(t, base, diskV1)
		srv := newTestServerWithProxy(t)
		srv.dist = newDistSourceAt(filepath.Join(base, "dist", "app"), embedFS, false)
		t.Setenv(newUIEnv, "qr")

		rec := getUI(t, srv, "/qr")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "EMBED-QR-MARKER") {
			t.Fatalf("QING_UI_DISK=0 时应强制内嵌，实得 code=%d body=%.120q", rec.Code, rec.Body.String())
		}
	})

	t.Run("两个识别位置", func(t *testing.T) {
		t.Setenv(uiDirEnv, filepath.FromSlash("/custom/ui-dir"))
		if got, want := distDirFromEnv(), filepath.Join("/custom/ui-dir", "dist", "app"); got != want {
			t.Fatalf("QING_UI_DIR 下应找 %s，实得 %s", want, got)
		}
		t.Setenv(uiDirEnv, "")
		exe, err := os.Executable()
		if err != nil {
			t.Skipf("拿不到 exe 路径：%v", err)
		}
		want := filepath.Join(filepath.Dir(exe), "ui", "dist", "app")
		if got := distDirFromEnv(); got != want {
			t.Fatalf("默认应找 exe 同级 %s，实得 %s", want, got)
		}
	})
}

// distFSOf 取出 Server.dist 背后的磁盘源（测试注入的就是它）。
func distFSOf(t *testing.T, srv *Server) *distSource {
	t.Helper()
	src, ok := srv.dist.(*distSource)
	if !ok {
		t.Fatalf("srv.dist 应为 *distSource，实得 %T", srv.dist)
	}
	return src
}

// 目录级快照（验收第 2 条）：v1 在服务 → 整体替换为 v2（入口换名、旧分片删除）→
// 新请求拿到的入口与其分片必须同属一份快照（v2），不存在「新入口配旧分片」的错配；
// 已开着的 v1 旧页面来取它的分片，仍能从保留的那份 v1 快照拿全（同源不白屏）。
func TestHandleUI_DiskDist_SnapshotSwapConsistency(t *testing.T) {
	base := t.TempDir()
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               `<!doctype html>V1-ENTRY<script src="/assets/qr-AaAaAa1a.js"></script>`,
		"app/assets/qr-AaAaAa1a.js": "console.log('V1-CHUNK')",
	})
	srv := newTestServerWithProxy(t)
	src := newDistSourceAt(filepath.Join(base, "dist", "app"), fstest.MapFS{}, true)
	srv.dist = src
	advanceClock := withFakeClock(t, src)
	t.Setenv(newUIEnv, "qr")

	// v1 在服务：入口与分片都是 v1
	if rec := getUI(t, srv, "/qr"); !strings.Contains(rec.Body.String(), "V1-ENTRY") {
		t.Fatalf("v1 应在服务，实得 %.120q", rec.Body.String())
	}
	if rec := getUI(t, srv, "/assets/qr-AaAaAa1a.js"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "V1-CHUNK") {
		t.Fatalf("v1 分片应在服务，实得 code=%d body=%q", rec.Code, rec.Body.String())
	}

	// 整体替换为 v2：入口内容换、旧分片删除、新分片换名（模拟一次完整重建）
	if err := os.RemoveAll(filepath.Join(base, "dist")); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               `<!doctype html>V2-ENTRY<script src="/assets/qr-BbBbBb2b.js"></script>`,
		"app/assets/qr-BbBbBb2b.js": "console.log('V2-CHUNK')",
	})
	advanceClock() // 跨过签名 TTL ⇒ 下一次读取重新探查到 v2

	// 替换后的新请求：入口是 v2，入口引用的分片（qr-BbBbBb2b.js）也必须取得到且是 v2 那份
	rec := getUI(t, srv, "/qr")
	if !strings.Contains(rec.Body.String(), "V2-ENTRY") || strings.Contains(rec.Body.String(), "V1-ENTRY") {
		t.Fatalf("替换后 /qr 应为 v2 入口，实得 %.120q", rec.Body.String())
	}
	rec = getUI(t, srv, "/assets/qr-BbBbBb2b.js")
	if rec.Code != 200 || rec.Body.String() != "console.log('V2-CHUNK')" {
		t.Fatalf("替换后 /assets 应取 v2 分片，实得 code=%d body=%q", rec.Code, rec.Body.String())
	}
	// 仍开着的 v1 旧页面取它的分片：从保留的 v1 快照拿全（内容确为 v1，不是 404 白屏）
	rec = getUI(t, srv, "/assets/qr-AaAaAa1a.js")
	if rec.Code != 200 || rec.Body.String() != "console.log('V1-CHUNK')" {
		t.Fatalf("旧页面取 v1 分片应从保留快照取到，实得 code=%d body=%q", rec.Code, rec.Body.String())
	}
}

// emptyOutDir 窗口保留上一份快照（评审 M1）：`vite build --watch` 每次重建先把
// dist/app/ 清空再写入——目录还在但没有文件的窗口里，上一份完整快照必须继续服务：
// 入口请求不得闪旧前端、在途页面取 v1 分片不得 404 白屏。只有目录整个消失才回落
// 内嵌（工单验收「拿掉磁盘目录后回落内嵌」由 PriorityAndFallback 单独钉住）。
func TestHandleUI_DiskDist_EmptyDirWindowKeepsLastSnapshot(t *testing.T) {
	base := t.TempDir()
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               `<!doctype html>V1-ENTRY<script src="/assets/qr-AaAaAa1a.js"></script>`,
		"app/assets/qr-AaAaAa1a.js": "console.log('V1-CHUNK')",
	})
	// 旧前端基线（目录消失后 /qr 应回到这份响应，逐字节）
	oldBody := getUI(t, newTestServerWithProxy(t), "/qr").Body.String()

	srv := newTestServerWithProxy(t)
	src := newDistSourceAt(filepath.Join(base, "dist", "app"), fstest.MapFS{}, true)
	srv.dist = src
	advanceClock := withFakeClock(t, src)
	t.Setenv(newUIEnv, "qr")

	if rec := getUI(t, srv, "/qr"); !strings.Contains(rec.Body.String(), "V1-ENTRY") {
		t.Fatalf("v1 应在服务，实得 %.120q", rec.Body.String())
	}

	// emptyOutDir 窗口：dist/app/ 被清空但目录还在（重建进行中）
	if err := os.RemoveAll(filepath.Join(base, "dist", "app")); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(base, "dist", "app"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	advanceClock() // 跨过签名 TTL ⇒ 探查真的发生（而非被 TTL 跳过）

	// 窗口内入口请求：继续用上一份快照的 v1 入口（不闪旧前端）
	rec := getUI(t, srv, "/qr")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "V1-ENTRY") {
		t.Fatalf("窗口内 /qr 应继续用 v1 快照入口，实得 code=%d body=%.120q", rec.Code, rec.Body.String())
	}
	// 窗口内在途页面取 v1 分片：从保留快照取到（不白屏）
	rec = getUI(t, srv, "/assets/qr-AaAaAa1a.js")
	if rec.Code != 200 || rec.Body.String() != "console.log('V1-CHUNK')" {
		t.Fatalf("窗口内 v1 分片应从保留快照取到，实得 code=%d body=%q", rec.Code, rec.Body.String())
	}

	// v2 写入完成 ⇒ 下一次请求切换到 v2
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               `<!doctype html>V2-ENTRY<script src="/assets/qr-BbBbBb2b.js"></script>`,
		"app/assets/qr-BbBbBb2b.js": "console.log('V2-CHUNK')",
	})
	advanceClock() // 跨过签名 TTL ⇒ 探查到 v2
	rec = getUI(t, srv, "/qr")
	if !strings.Contains(rec.Body.String(), "V2-ENTRY") || strings.Contains(rec.Body.String(), "V1-ENTRY") {
		t.Fatalf("v2 写入后 /qr 应切换到 v2，实得 %.120q", rec.Body.String())
	}

	// 目录整个拿掉 ⇒ 回落旧前端（与基线逐字节一致）
	if err := os.RemoveAll(filepath.Join(base, "dist")); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	advanceClock() // 跨过签名 TTL ⇒ 探查到目录消失
	rec = getUI(t, srv, "/qr")
	if rec.Code != 200 || rec.Body.String() != oldBody {
		t.Fatalf("目录消失后 /qr 应回落旧前端（逐字节基线），实得 code=%d len=%d want len=%d",
			rec.Code, len(rec.Body.String()), len(oldBody))
	}
}

// 磁盘层不跟随软链（评审 m2）：产物目录里出现指向任意路径的符号链接时，
// 链接名不得进入快照（404），链接目标的内容不得被服务；正常分片不受影响。
func TestHandleUI_DiskDist_SkipsSymlinkedFiles(t *testing.T) {
	base := t.TempDir()
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               "<!doctype html>V1-ENTRY",
		"app/assets/qr-AaAaAa1a.js": "console.log('V1-CHUNK')",
	})
	// 指向产物目录之外的符号链接（等价于把 /etc/hosts 链进产物目录）
	secret := filepath.Join(base, "outside-secret.txt")
	if err := os.WriteFile(secret, []byte("OUTSIDE-SECRET"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	link := filepath.Join(base, "dist", "app", "assets", "link-AbCdEf12.js")
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("本环境建不了符号链接（限制，非缺陷）：%v", err)
	}

	srv := newTestServerWithProxy(t)
	srv.dist = newDistSourceAt(filepath.Join(base, "dist", "app"), fstest.MapFS{}, true)
	t.Setenv(newUIEnv, "qr")

	rec := getUI(t, srv, "/assets/link-AbCdEf12.js")
	if rec.Code != 404 || strings.Contains(rec.Body.String(), "OUTSIDE-SECRET") {
		t.Fatalf("软链名不得进快照（应 404，内容不得外泄），实得 code=%d body=%q", rec.Code, rec.Body.String())
	}
	rec = getUI(t, srv, "/assets/qr-AaAaAa1a.js")
	if rec.Code != 200 || rec.Body.String() != "console.log('V1-CHUNK')" {
		t.Fatalf("正常分片不受软链影响，实得 code=%d body=%q", rec.Code, rec.Body.String())
	}
}

// 合法的 0 字节产物必须进快照并被服务（评审 m3）：完工构建里出现的空文件
// 应 200 + 空响应体 + 与正常分片同一套头，而不是永远 404（签名不变就不再重建）；
// 「0 字节 = 半成品」的防护由读毕签名复核兜底，不靠长度判断。
func TestHandleUI_DiskDist_ServesZeroByteArtifacts(t *testing.T) {
	base := t.TempDir()
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":                   `<!doctype html>V1-ENTRY<link rel="stylesheet" href="/assets/empty-A1b2C3d4.css">`,
		"app/assets/qr-AaAaAa1a.js":     "console.log('V1-CHUNK')",
		"app/assets/empty-A1b2C3d4.css": "",
	})
	srv := newTestServerWithProxy(t)
	srv.dist = newDistSourceAt(filepath.Join(base, "dist", "app"), fstest.MapFS{}, true)
	t.Setenv(newUIEnv, "qr")

	rec := getUI(t, srv, "/assets/empty-A1b2C3d4.css")
	if rec.Code != 200 || rec.Body.Len() != 0 {
		t.Fatalf("0 字节产物应 200 + 空响应体，实得 code=%d len=%d", rec.Code, rec.Body.Len())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/css; charset=utf-8" {
		t.Fatalf("0 字节产物也应给正确 Content-Type，实得 %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("0 字节产物带内容哈希名应 immutable，实得 %q", cc)
	}
	if rec := getUI(t, srv, "/assets/qr-AaAaAa1a.js"); rec.Code != 200 || rec.Body.String() != "console.log('V1-CHUNK')" {
		t.Fatalf("同快照的正常分片不受影响，实得 code=%d body=%q", rec.Code, rec.Body.String())
	}
}

// 目录签名刷新有 TTL（评审 m4）：磁盘态不再每次 ReadFile 都整目录遍历——签名的
// 重新探查至多每 distSigTTL 一次，TTL 内沿用当前快照；时钟可注入，测试不靠 sleep。
func TestHandleUI_DiskDist_SignatureRefreshBoundedByTTL(t *testing.T) {
	base := t.TempDir()
	writeDistFiles(t, base, map[string]string{"app/qr.html": "<!doctype html>V1-ENTRY"})
	srv := newTestServerWithProxy(t)
	src := newDistSourceAt(filepath.Join(base, "dist", "app"), fstest.MapFS{}, true)
	srv.dist = src
	now := testMtime
	src.now = func() time.Time { return now }
	t.Setenv(newUIEnv, "qr")

	if rec := getUI(t, srv, "/qr"); !strings.Contains(rec.Body.String(), "V1-ENTRY") {
		t.Fatalf("v1 应在服务，实得 %.120q", rec.Body.String())
	}

	// TTL 内目录变了 ⇒ 不重新探查，快照原样（v2 最多延迟 distSigTTL 才被看到）。
	// v2 内容长度不同 ⇒ 签名必变（writeDistFiles 固定 mtime，等长内容签名看不出变化）。
	writeDistFiles(t, base, map[string]string{"app/qr.html": "<!doctype html>V2-ENTRY-SWITCHED"})
	now = now.Add(50 * time.Millisecond)
	if rec := getUI(t, srv, "/qr"); !strings.Contains(rec.Body.String(), "V1-ENTRY") {
		t.Fatalf("TTL 内不得重新探查目录（应继续 v1），实得 %.120q", rec.Body.String())
	}

	// TTL 过后 ⇒ 重新探查并切到 v2
	now = now.Add(distSigTTL)
	if rec := getUI(t, srv, "/qr"); !strings.Contains(rec.Body.String(), "V2-ENTRY") {
		t.Fatalf("TTL 过后应重新探查并切到 v2，实得 %.120q", rec.Body.String())
	}
}

// 重建中途不产出混合快照：一次读盘进行到一半时目录被整体换成 v2（模拟 vite
// 重建恰好撞上这次读盘），这份「读了一半 v1 一半 v2」的产物必须整体作废重读。
// 钩子 afterRead 在「文件读毕、目录签名复核前」触发，替换动作因此是确定性的。
func TestHandleUI_DiskDist_NoTornSnapshotMidRebuild(t *testing.T) {
	base := t.TempDir()
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               `<!doctype html>V1-ENTRY<script src="/assets/qr-AaAaAa1a.js"></script>`,
		"app/assets/qr-AaAaAa1a.js": "console.log('V1-CHUNK')",
	})
	srv := newTestServerWithProxy(t)
	src := newDistSourceAt(filepath.Join(base, "dist", "app"), fstest.MapFS{}, true)
	srv.dist = src
	distFSOf(t, srv).afterRead = func() {
		_ = os.RemoveAll(filepath.Join(base, "dist"))
		writeDistFiles(t, base, map[string]string{
			"app/qr.html":               `<!doctype html>V2-ENTRY<script src="/assets/qr-BbBbBb2b.js"></script>`,
			"app/assets/qr-BbBbBb2b.js": "console.log('V2-CHUNK')",
		})
	}
	t.Setenv(newUIEnv, "qr")

	if rec := getUI(t, srv, "/qr"); !strings.Contains(rec.Body.String(), "V2-ENTRY") {
		t.Fatalf("读盘中途被换目录 ⇒ 应作废重读到完整的 v2，实得 %.120q", rec.Body.String())
	}
	if rec := getUI(t, srv, "/assets/qr-BbBbBb2b.js"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "V2-CHUNK") {
		t.Fatalf("v2 分片应在重读后的快照里，实得 code=%d body=%q", rec.Code, rec.Body.String())
	}
	// 混合快照若存在，v1 分片名就会被「v1 那一半」留下——这里必须取不到（404）
	if rec := getUI(t, srv, "/assets/qr-AaAaAa1a.js"); rec.Code != 404 {
		t.Fatalf("作废的半份读盘不得留下 v1 分片，实得 code=%d", rec.Code)
	}
}

// 快照缓存有界（验收第 3 条）：`vite build --watch` 连续重建 10 次（远超上限），
// 保留的快照份数不得超过 distSnapshotsMax；且每次重建后请求都拿到**最新**那份。
func TestHandleUI_DiskDist_SnapshotCacheBounded(t *testing.T) {
	base := t.TempDir()
	srv := newTestServerWithProxy(t)
	src := newDistSourceAt(filepath.Join(base, "dist", "app"), fstest.MapFS{}, true)
	srv.dist = src
	advanceClock := withFakeClock(t, src)
	t.Setenv(newUIEnv, "qr")

	const rebuilds = 10
	for i := 0; i < rebuilds; i++ {
		if err := os.RemoveAll(filepath.Join(base, "dist")); err != nil {
			t.Fatalf("RemoveAll: %v", err)
		}
		writeDistFiles(t, base, map[string]string{
			"app/qr.html": fmt.Sprintf("<!doctype html>V%d-ENTRY", i),
			fmt.Sprintf("app/assets/chunk-%02d-De2FaB1c.js", i): fmt.Sprintf("console.log('CHUNK-%d')", i),
		})
		advanceClock() // 跨过签名 TTL ⇒ 每次重建都能被下一次读取探查到
		if rec := getUI(t, srv, "/qr"); !strings.Contains(rec.Body.String(), fmt.Sprintf("V%d-ENTRY", i)) {
			t.Fatalf("第 %d 次重建后 /qr 应取最新快照，实得 %.120q", i, rec.Body.String())
		}
	}

	src = distFSOf(t, srv)
	src.mu.Lock()
	n := len(src.kept)
	src.mu.Unlock()
	if n > distSnapshotsMax {
		t.Fatalf("重建 %d 次后保留快照 %d 份，超过上限 %d（内存会随重建无界增长）", rebuilds, n, distSnapshotsMax)
	}
	if n == 0 {
		t.Fatal("至少应保留当前那份快照")
	}
}

// ---- 界面指纹（验收第 5 条：随 dist 清单变化、与清单一一对应、启动日志可见）----

// fpOf 是测试侧独立的指纹实现（spec 定义：清单 = 排序后的入口+分片文件名列表，
// 每名一行对其求 sha256 取前 16 个十六进制位；与 janklog 旧版 index.html 指纹
// 同长度同字符集）。
func fpOf(t *testing.T, names ...string) string {
	t.Helper()
	sort.Strings(names)
	sum := sha256.Sum256([]byte(strings.Join(names, "\n") + "\n"))
	return hex.EncodeToString(sum[:8])
}

// 指纹纯函数性质：确定（同清单同值）、有序无关（乱序输入同值）、
// 与清单一一对应（差一个名字就不同）、入口与分片都计入、空清单为空串。
func TestDistManifestFingerprint(t *testing.T) {
	m := []string{"app/assets/qr-De2FaB1c.js", "app/qr.html"}
	if got := distManifestFingerprint(m); got != fpOf(t, m...) {
		t.Fatalf("指纹应与独立实现一致，实得 %q", got)
	}
	if got := distManifestFingerprint(m); got != distManifestFingerprint([]string{"app/qr.html", "app/assets/qr-De2FaB1c.js"}) {
		t.Fatal("指纹应与清单顺序无关")
	}
	if distManifestFingerprint(m) == distManifestFingerprint([]string{"app/qr.html"}) {
		t.Fatal("少一个分片的名字指纹必须变（入口与分片都计入清单）")
	}
	if distManifestFingerprint(m) == distManifestFingerprint([]string{"app/qr.html", "app/assets/other-A1b2C3d4.js"}) {
		t.Fatal("分片名不同指纹必须变")
	}
	if got := distManifestFingerprint(nil); got != "" {
		t.Fatalf("空清单（无产物）指纹应为空串，实得 %q", got)
	}
	if len(distManifestFingerprint(m)) != 16 {
		t.Fatalf("指纹应为 16 个十六进制位，实得 %q", distManifestFingerprint(m))
	}
}

// 指纹跟随实际生效的产物：磁盘 v1 → v2 指纹变且等于 v2 清单的指纹；
// 拿掉磁盘目录回落内嵌（内嵌无产物）⇒ 指纹为空；同一清单换个目录再建 ⇒ 指纹不变。
func TestHandleUI_DiskDist_FingerprintTracksManifest(t *testing.T) {
	base := t.TempDir()
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               "<!doctype html>V1",
		"app/assets/qr-AaAaAa1a.js": "V1-CHUNK",
	})
	srv := newTestServerWithProxy(t)
	src := newDistSourceAt(filepath.Join(base, "dist", "app"), fstest.MapFS{}, true)
	srv.dist = src
	advanceClock := withFakeClock(t, src)
	t.Setenv(newUIEnv, "qr")
	_ = getUI(t, srv, "/qr") // 驱动一次快照建立

	fpV1 := srv.distFingerprint()
	if fpV1 != fpOf(t, "app/qr.html", "app/assets/qr-AaAaAa1a.js") {
		t.Fatalf("指纹应等于 v1 清单的指纹，实得 %q", fpV1)
	}

	// 整体重建为 v2（入口换名、旧分片删除、多一个分片）
	if err := os.RemoveAll(filepath.Join(base, "dist")); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               "<!doctype html>V2",
		"app/assets/qr-BbBbBb2b.js": "V2-CHUNK",
		"app/assets/qr-CcCcCc3c.js": "V2-CHUNK2",
	})
	advanceClock() // 跨过签名 TTL ⇒ 探查到 v2
	_ = getUI(t, srv, "/qr")
	fpV2 := srv.distFingerprint()
	if fpV2 == fpV1 {
		t.Fatal("产物重建后指纹必须变")
	}
	if fpV2 != fpOf(t, "app/qr.html", "app/assets/qr-BbBbBb2b.js", "app/assets/qr-CcCcCc3c.js") {
		t.Fatalf("指纹应等于 v2 清单的指纹，实得 %q", fpV2)
	}

	// 拿掉磁盘目录 ⇒ 回落内嵌，内嵌无产物 ⇒ 指纹为空
	if err := os.RemoveAll(filepath.Join(base, "dist")); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	advanceClock() // 跨过签名 TTL ⇒ 探查到目录消失
	_ = getUI(t, srv, "/qr")
	if fp := srv.distFingerprint(); fp != "" {
		t.Fatalf("回落内嵌（无产物）后指纹应为空串，实得 %q", fp)
	}

	// 与清单一一对应：不同目录、不同 mtime，只要清单一字不差 ⇒ 指纹一字不差
	base2 := t.TempDir()
	writeDistFiles(t, base2, map[string]string{
		"app/qr.html":               "<!doctype html>V1",
		"app/assets/qr-AaAaAa1a.js": "V1-CHUNK",
	})
	srv2 := newTestServerWithProxy(t)
	srv2.dist = newDistSourceAt(filepath.Join(base2, "dist", "app"), fstest.MapFS{}, true)
	_ = getUI(t, srv2, "/qr")
	if srv2.distFingerprint() != fpV1 {
		t.Fatalf("同清单不同目录应有相同指纹：%q vs %q", srv2.distFingerprint(), fpV1)
	}
}

// 启动摘要能看到指纹（验收第 5 条）：newui 行带 dir/src/files/fp；
// 产物变则行内 fp 变；无产物时 fp 记为 "-"，照常成行。
func TestStartupLog_RecordsDistFingerprint(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "startup.log")
	t.Setenv("QING_STARTUP_LOG", logPath)

	lastNewUILine := func(t *testing.T) string {
		t.Helper()
		b, err := os.ReadFile(logPath)
		if err != nil {
			t.Fatalf("读启动日志：%v", err)
		}
		var line string
		for _, l := range strings.Split(string(b), "\n") {
			if strings.Contains(l, " newui ") {
				line = l
			}
		}
		if line == "" {
			t.Fatalf("启动日志里没有 newui 行：\n%s", b)
		}
		return line
	}

	base := t.TempDir()
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               "<!doctype html>V1",
		"app/assets/qr-AaAaAa1a.js": "V1-CHUNK",
	})
	t.Setenv(uiDirEnv, base)
	srv1 := newTestServerWithProxy(t)
	line1 := lastNewUILine(t)
	if !strings.Contains(line1, "src=disk") || !strings.Contains(line1, "files=2") || !strings.Contains(line1, "fp="+fpOf(t, "app/qr.html", "app/assets/qr-AaAaAa1a.js")) {
		t.Fatalf("newui 行应记 dir/src/files/fp（磁盘态），实得 %q", line1)
	}
	if srv1.distFingerprint() == "" || !strings.Contains(line1, srv1.distFingerprint()) {
		t.Fatalf("启动日志的 fp 应等于实际生效产物的指纹，实得 %q", line1)
	}

	// 产物重建为不同清单 ⇒ 新启动的进程记下不同 fp
	if err := os.RemoveAll(filepath.Join(base, "dist")); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}
	writeDistFiles(t, base, map[string]string{
		"app/qr.html":               "<!doctype html>V2",
		"app/assets/qr-BbBbBb2b.js": "V2-CHUNK",
	})
	_ = newTestServerWithProxy(t)
	line2 := lastNewUILine(t)
	if !strings.Contains(line2, "fp="+fpOf(t, "app/qr.html", "app/assets/qr-BbBbBb2b.js")) {
		t.Fatalf("重建后的 newui 行应记新清单的 fp，实得 %q", line2)
	}
	if line1 == line2 {
		t.Fatal("产物变了，两行 newui 摘要不应完全相同")
	}

	// 磁盘目录不存在 + 内嵌明确无产物 ⇒ 回落内嵌，fp 记 "-"，来源 embed。
	// 直接驱动 logNewUIDist 并注入「空内嵌」的 distSource——不依赖编译期嵌入的
	// 真实 dist 恰好没有产物（frontend 构建后它有产物，见下一段的对照态）。
	logNewUIDist(newDistSourceAt(filepath.Join(t.TempDir(), "missing"), fstest.MapFS{}, true))
	line3 := lastNewUILine(t)
	if !strings.Contains(line3, "fp=-") || !strings.Contains(line3, "src=embed") {
		t.Fatalf("无产物时 newui 行应记 src=embed fp=-，实得 %q", line3)
	}

	// 对照态：内嵌带产物（显式注入）⇒ newui 行记内嵌清单的文件数与指纹（评审 m5）
	embedWithArtifacts := fstest.MapFS{
		"app/qr.html":               &fstest.MapFile{Data: []byte("<!doctype html>EMBED-V1")},
		"app/assets/qr-EmBeDd01.js": &fstest.MapFile{Data: []byte("console.log('EMBED-CHUNK')")},
	}
	logNewUIDist(newDistSourceAt(filepath.Join(t.TempDir(), "missing"), embedWithArtifacts, true))
	line4 := lastNewUILine(t)
	if !strings.Contains(line4, "src=embed") || !strings.Contains(line4, "files=2") || !strings.Contains(line4, "fp="+fpOf(t, "app/qr.html", "app/assets/qr-EmBeDd01.js")) {
		t.Fatalf("内嵌带产物时 newui 行应记内嵌清单的 files/fp，实得 %q", line4)
	}
}

// 回落内嵌时，启动摘要必须报告内嵌清单的文件数与指纹（评审 m5）：
// 与 distFingerprint 的内嵌分支（内嵌清单 fp）一致，不得硬编码 files=0 fp=-。
func TestStartupSummary_EmbedWithArtifacts(t *testing.T) {
	embedFS := fstest.MapFS{
		"app/qr.html":               &fstest.MapFile{Data: []byte("<!doctype html>EMBED-QR")},
		"app/assets/qr-EmBeDd01.js": &fstest.MapFile{Data: []byte("console.log('EMBED-CHUNK')")},
	}
	srv := newTestServerWithProxy(t)
	src := newDistSourceAt(filepath.Join(t.TempDir(), "no-such-dir"), embedFS, true)
	srv.dist = src
	t.Setenv(newUIEnv, "qr")
	_ = getUI(t, srv, "/qr") // 驱动一次 refresh（磁盘目录不存在 ⇒ 内嵌兜底）

	srcName, files, fp := src.startupSummary()
	if srcName != "embed" || files != 2 {
		t.Fatalf("内嵌兜底态应报告内嵌清单的文件数，实得 src=%s files=%d", srcName, files)
	}
	if want := fpOf(t, "app/qr.html", "app/assets/qr-EmBeDd01.js"); fp != want {
		t.Fatalf("内嵌兜底态的 fp 应为内嵌清单指纹 %q，实得 %q", want, fp)
	}
	if fp != srv.distFingerprint() {
		t.Fatalf("startupSummary 与 distFingerprint 必须一致：%q vs %q", fp, srv.distFingerprint())
	}
}

// 卡顿状态接口的界面版本号跟随实际生效的 dist 清单（spec：卡顿日志的界面指纹
// 反映实际运行的 dist 清单）；无产物时保持旧语义（内嵌 index.html 的 sha256 前 16 位）。
func TestHandleJankStatus_VerFollowsDist(t *testing.T) {
	srv := newTestServerWithProxy(t)
	injectEmptyDist(srv) // 「无产物」态显式注入，不依赖编译期嵌入的真实 dist
	// 无产物：保持旧指纹语义
	rec := getUI(t, srv, "/api/jank/status")
	if rec.Code != 200 {
		t.Fatalf("/api/jank/status = %d", rec.Code)
	}
	var st map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("响应不是 JSON：%v", err)
	}
	if st["ver"] != jankUIVersion() {
		t.Fatalf("无产物时 ver 应为内嵌 index.html 指纹 %q，实得 %v", jankUIVersion(), st["ver"])
	}

	// 注入产物清单 ⇒ ver 变为 dist 清单指纹
	injectDist(srv, map[string]string{
		"app/qr.html":               "<!doctype html>x",
		"app/assets/qr-AaAaAa1a.js": "c",
	})
	rec = getUI(t, srv, "/api/jank/status")
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("响应不是 JSON：%v", err)
	}
	if st["ver"] != fpOf(t, "app/qr.html", "app/assets/qr-AaAaAa1a.js") {
		t.Fatalf("有产物时 ver 应为 dist 清单指纹，实得 %v", st["ver"])
	}
}
