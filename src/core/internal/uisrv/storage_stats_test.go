package uisrv

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// 「保存路径」占用统计：只测内存里的目录统计与接口契约，不碰真实用户目录
// （storageRoots 用 configPath 推导，测试里给临时目录即可）。

func writeFileOfSize(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
}

func TestDirStat_CountsFilesAndBytes(t *testing.T) {
	root := t.TempDir()
	writeFileOfSize(t, filepath.Join(root, "a.bin"), 100)
	writeFileOfSize(t, filepath.Join(root, "sub", "b.bin"), 250)
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := dirStat(root)
	if got.Files != 2 || got.Bytes != 350 {
		t.Fatalf("统计不对：files=%d bytes=%d（期望 2 / 350）", got.Files, got.Bytes)
	}
	if got.Truncated {
		t.Fatal("小目录不应标记 truncated")
	}
}

func TestDirStat_MissingOrEmptyRootIsZero(t *testing.T) {
	for _, root := range []string{"", filepath.Join(t.TempDir(), "not-exist")} {
		got := dirStat(root)
		if got.Files != 0 || got.Bytes != 0 {
			t.Fatalf("%q 应统计为 0，实际 %+v", root, got)
		}
	}
}

func TestEffectiveStorageRoot_EmptyConfigFallsBackToConfigDir(t *testing.T) {
	dir := t.TempDir()
	s := &Server{configPath: filepath.Join(dir, "config.json")}
	if got := s.effectiveStorageRoot(Config{}); got != dir {
		t.Fatalf("空 StoragePath 应回落到配置目录 %q，实际 %q", dir, got)
	}
	custom := filepath.Join(dir, "data")
	if got := s.effectiveStorageRoot(Config{StoragePath: custom}); got != custom {
		t.Fatalf("自定义 StoragePath 应原样返回，实际 %q", got)
	}
}

func TestStorageStats_Endpoint(t *testing.T) {
	dir := t.TempDir()
	s := &Server{configPath: filepath.Join(dir, "config.json")}
	writeFileOfSize(t, filepath.Join(dir, "bodies", "x.bin"), 10)
	writeFileOfSize(t, filepath.Join(dir, "history", "y.json"), 20)

	rec := httptest.NewRecorder()
	s.handleStorageStats(rec, httptest.NewRequest(http.MethodGet, "/api/storage/stats", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("应回 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	m := decodeBody(t, rec)
	if m["ok"] != true {
		t.Fatalf("缺 ok=true：%v", m)
	}
	if total, _ := m["totalBytes"].(float64); total != 30 {
		t.Fatalf("totalBytes 应为 30，实际 %v", m["totalBytes"])
	}
	if m["root"] != dir {
		t.Fatalf("root 应为 %q，实际 %v", dir, m["root"])
	}

	rec = httptest.NewRecorder()
	s.handleStorageStats(rec, httptest.NewRequest(http.MethodPost, "/api/storage/stats", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST 应 405，实际 %d", rec.Code)
	}
}
