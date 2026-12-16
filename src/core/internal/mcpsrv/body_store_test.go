package mcpsrv

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *BodyStore {
	t.Helper()
	dir := t.TempDir()
	s, err := NewBodyStore(filepath.Join(dir, "mcp-body"))
	if err != nil {
		t.Fatalf("NewBodyStore: %v", err)
	}
	return s
}

// SPEC §8.1 U3：文本 body 内联 ≤8KB，且落盘文件字节数 == 原始长度。
func TestBodyStore_TextInlineAndFileExact(t *testing.T) {
	s := newTestStore(t)
	body := strings.Repeat("a", 100*1024) // 100KB 文本

	info, err := s.Save("flow1", "resp", []byte(body), "application/json")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if info.Binary {
		t.Fatal("application/json 应判为文本")
	}
	if !info.Truncated {
		t.Fatal("100KB > 8KB，Truncated 应为 true")
	}
	if len(info.Inline) != InlineBodyLimit {
		t.Fatalf("内联长度 = %d，want %d", len(info.Inline), InlineBodyLimit)
	}
	if info.Size != int64(len(body)) {
		t.Fatalf("Size = %d，want %d", info.Size, len(body))
	}
	onDisk, err := os.ReadFile(info.Path)
	if err != nil {
		t.Fatalf("读落盘文件: %v", err)
	}
	if len(onDisk) != len(body) {
		t.Fatalf("落盘 %d 字节，want %d（必须全量，不截断）", len(onDisk), len(body))
	}
}

// 小 body 不截断、完整内联。
func TestBodyStore_SmallTextFullyInline(t *testing.T) {
	s := newTestStore(t)
	body := `{"ok":true}`
	info, err := s.Save("f", "resp", []byte(body), "application/json")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if info.Truncated {
		t.Fatal("小 body 不该标 Truncated")
	}
	if info.Inline != body {
		t.Fatalf("Inline = %q，want %q", info.Inline, body)
	}
}

// SPEC §8.1 U3：二进制只给路径，不做内联。
func TestBodyStore_BinaryNoInline(t *testing.T) {
	s := newTestStore(t)
	// PNG 头 + NUL 字节
	body := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d}
	info, err := s.Save("f", "resp", body, "image/png")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !info.Binary {
		t.Fatal("image/png 应判为二进制")
	}
	if info.Inline != "" {
		t.Fatal("二进制不该内联")
	}
	if info.Path == "" {
		t.Fatal("二进制仍必须给出落盘路径")
	}
	onDisk, _ := os.ReadFile(info.Path)
	if len(onDisk) != len(body) {
		t.Fatalf("落盘 %d 字节，want %d", len(onDisk), len(body))
	}
}

// 文件权限位：Windows 上不是隔离手段（见 bodyFileMode 注释），
// 这里只断言「我们确实传了 0600」这一意图在非 Windows 上生效。
// Windows 上的实际值可能是 0666，所以不做跨平台硬断言。
func TestBodyStore_FileMode(t *testing.T) {
	s := newTestStore(t)
	info, err := s.Save("f", "resp", []byte("secret"), "text/plain")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	fi, err := os.Stat(info.Path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if runtime.GOOS == "windows" {
		// 实测：Windows 上 WriteFile(0o600) 的 perm 是 0666，Go 把 perm 映射成
		// 只读属性而非 ACL。真正隔离来自 %APPDATA%\qing 的目录 ACL。
		t.Logf("Windows: perm=%o（预期 666，实际隔离靠目录 ACL）", fi.Mode().Perm())
		return
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Fatalf("文件权限 = %o，want 600", got)
	}
}

// 目录穿越必须被挡住（flowID 来自外部客户端的参数）。
func TestBodyStore_PathTraversalBlocked(t *testing.T) {
	s := newTestStore(t)
	for _, evil := range []string{"../../etc", "..\\..\\windows", "..", ".", "/abs/path", ""} {
		info, err := s.Save(evil, "resp", []byte("x"), "text/plain")
		if err == nil && info.Path != "" {
			// 允许成功，但路径必须仍在根目录下
			rel, relErr := filepath.Rel(s.Dir(), info.Path)
			if relErr != nil || strings.HasPrefix(rel, "..") {
				t.Fatalf("flowId=%q 写到了目录外: %s", evil, info.Path)
			}
		}
	}
	// flowId 为空应直接报错
	if _, err := s.Save("", "resp", []byte("x"), "text/plain"); err == nil {
		t.Fatal("空 flowId 应报错")
	}
}

// base64 body（qing 对二进制就是这么存的）要能解出原始字节。
func TestBodyStore_ParseBodyBase64(t *testing.T) {
	s := newTestStore(t)
	// "PNG\0\0" 的 base64 是 UE5HAAA=（实测：解出 5 字节 PNG\0\0）
	info, err := s.ParseBody("f", "resp", "", "UE5HAAA=", "image/png")
	if err != nil {
		t.Fatalf("ParseBody: %v", err)
	}
	if info.Size != 5 {
		t.Fatalf("Size = %d，want 5", info.Size)
	}
	raw, _ := os.ReadFile(info.Path)
	if string(raw) != "PNG\x00\x00" {
		t.Fatalf("落盘内容 = %q，want %q", string(raw), "PNG\x00\x00")
	}
	if !info.Binary {
		t.Fatal("含 NUL 应判为二进制")
	}
}

// 空的 body 不落盘（避免生成一堆 0 字节文件）。
func TestBodyStore_EmptyBodyNoFile(t *testing.T) {
	s := newTestStore(t)
	info, err := s.Save("f", "req", nil, "text/plain")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if info.Path != "" {
		t.Fatalf("空 body 不该落盘，实际 %q", info.Path)
	}
	if info.Size != 0 {
		t.Fatalf("Size = %d，want 0", info.Size)
	}
}

// SPEC §8.1 U8：超过 24 小时的被清掉。
func TestBodyStore_CleanupExpired(t *testing.T) {
	s := newTestStore(t)
	info, err := s.Save("old", "resp", []byte("old content"), "text/plain")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	// 把文件 mtime 改成 25 小时前
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(info.Path, old, old); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	removed, err := s.Cleanup()
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d，want 1", removed)
	}
	if _, err := os.Stat(info.Path); !os.IsNotExist(err) {
		t.Fatal("过期文件应被删除")
	}
}

// 新鲜文件不该被删。
func TestBodyStore_CleanupKeepsFresh(t *testing.T) {
	s := newTestStore(t)
	info, _ := s.Save("fresh", "resp", []byte("x"), "text/plain")
	removed, err := s.Cleanup()
	if err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if removed != 0 {
		t.Fatalf("removed = %d，want 0", removed)
	}
	if _, err := os.Stat(info.Path); err != nil {
		t.Fatal("新鲜文件不该被删")
	}
}

// SPEC §8.1 U8：总量超 512MB 时从旧到新删。
// 用注入的 now + 小文件模拟：不真的写 512MB。
func TestBodyStore_CleanupByTotalSize(t *testing.T) {
	s := newTestStore(t)
	// 造 3 个文件，然后把总量上限临时压低到只容得下 1 个
	base := time.Now()
	var paths []string
	for i := 0; i < 3; i++ {
		info, err := s.Save("f"+string(rune('a'+i)), "resp", []byte(strings.Repeat("x", 1000)), "text/plain")
		if err != nil {
			t.Fatalf("Save: %v", err)
		}
		ts := base.Add(time.Duration(i) * time.Minute) // a 最旧
		_ = os.Chtimes(info.Path, ts, ts)
		paths = append(paths, info.Path)
	}

	// 直接把上限压到 1500 字节，验证「旧的先走」
	s.totalLimit = 1500
	if _, err := s.Cleanup(); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}

	if _, err := os.Stat(paths[0]); !os.IsNotExist(err) {
		t.Fatal("最旧的文件应被删")
	}
	if _, err := os.Stat(paths[1]); !os.IsNotExist(err) {
		t.Fatal("次旧的文件应被删")
	}
	if _, err := os.Stat(paths[2]); err != nil {
		t.Fatal("最新的文件应保留")
	}
}

// 空 flow 子目录要被清掉，否则留下几千个空目录。
func TestBodyStore_CleanupRemovesEmptyDirs(t *testing.T) {
	s := newTestStore(t)
	info, _ := s.Save("willbeempty", "resp", []byte("x"), "text/plain")
	old := time.Now().Add(-25 * time.Hour)
	_ = os.Chtimes(info.Path, old, old)
	if _, err := s.Cleanup(); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	entries, _ := os.ReadDir(s.Dir())
	for _, e := range entries {
		if e.IsDir() {
			t.Fatalf("残留空目录: %s", e.Name())
		}
	}
}

// MIME 判定的边界。
func TestIsTextMIME(t *testing.T) {
	text := []string{
		"", "text/html", "text/plain; charset=utf-8", "application/json",
		"application/problem+json", "application/xml", "image/svg+xml",
		"application/xhtml+xml", "application/x-ndjson", "APPLICATION/JSON",
	}
	binary := []string{
		"image/png", "application/octet-stream", "application/zip",
		"image/jpeg", "application/pdf", "font/woff2",
	}
	for _, m := range text {
		if !isTextMIME(m) {
			t.Fatalf("%q 应判为文本", m)
		}
	}
	for _, m := range binary {
		if isTextMIME(m) {
			t.Fatalf("%q 应判为二进制", m)
		}
	}
}
