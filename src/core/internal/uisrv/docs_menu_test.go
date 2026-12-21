package uisrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"qing/core/internal/i18n"
	"qing/core/internal/sysproc"
)

func TestDocsMenuStatusEndpoint(t *testing.T) {
	s := newTestServerWithProxy(t)
	w := httptest.NewRecorder()
	s.handleAppPath(w, httptest.NewRequest(http.MethodGet, "/api/apppath?what=docs", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("docs status: got %d, want 200", w.Code)
	}
}

func TestDocsMenuAvailabilityAndOpen(t *testing.T) {
	root := t.TempDir()
	exe := filepath.Join(root, "本体", "qing.exe")
	docs := filepath.Join(root, "docs")
	for _, dir := range []string{filepath.Dir(exe), docs, filepath.Join(root, "core")} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "core", "go.mod"), []byte("module qing/core\n"), 0644); err != nil {
		t.Fatal(err)
	}
	previous := currentRevealHook()
	t.Cleanup(func() { SetRevealHook(previous) })
	var opened string
	opens := 0
	SetRevealHook(func(path string) error { opened = path; opens++; return nil })
	s := &Server{}
	call := func(method string) map[string]any {
		w := httptest.NewRecorder()
		s.handleDocsFolderAt(w, httptest.NewRequest(method, "/api/apppath?what=docs", nil), exe)
		if w.Code != 200 {
			t.Fatalf("%s: status %d", method, w.Code)
		}
		var j map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil {
			t.Fatal(err)
		}
		return j
	}
	wantMissing := i18n.T(s.EffectiveLocale(), i18n.KeyCoreDocsDirMissing)
	if j := call("GET"); j["available"] != false || j["reason"] != wantMissing {
		t.Fatalf("empty: %v", j)
	}
	if err := os.WriteFile(filepath.Join(docs, "guide.md"), []byte("docs"), 0644); err != nil {
		t.Fatal(err)
	}
	if j := call("GET"); j["available"] != true || opened != "" {
		t.Fatalf("available: %v opened=%q", j, opened)
	}
	if j := call("POST"); j["available"] != true || opened != docs {
		t.Fatalf("open: %v opened=%q", j, opened)
	}
	if err := os.Remove(filepath.Join(docs, "guide.md")); err != nil {
		t.Fatal(err)
	}
	if j := call("POST"); j["available"] != false || opens != 1 {
		t.Fatalf("removed before open: %v opens=%d", j, opens)
	}
	if err := os.WriteFile(filepath.Join(docs, "guide.md"), []byte("docs"), 0644); err != nil {
		t.Fatal(err)
	}
	SetRevealHook(nil)
	wantUnsupported := i18n.T(s.EffectiveLocale(), i18n.KeyCoreDocsOpenFolderUnsupported)
	if j := call("GET"); j["available"] != false || j["reason"] != wantUnsupported {
		t.Fatalf("no shell: %v", j)
	}
	if j := call("POST"); j["available"] != false {
		t.Fatalf("no shell post: %v", j)
	}
	if got := docsFolderForExecutable(filepath.Join(root, "other", "app.exe")); got != "" {
		t.Fatalf("unrelated directory selected: %s", got)
	}
	localDocs := filepath.Join(filepath.Dir(exe), "docs")
	if err := os.MkdirAll(localDocs, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(localDocs, "manual.html"), []byte("doc"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := docsFolderForExecutable(exe); got != localDocs {
		t.Fatalf("bundled directory: %q", got)
	}
}

func TestDocsMenuPreservesAppPath(t *testing.T) {
	regPath := filepath.Join(t.TempDir(), "qing-docs-test.exe")
	sysproc.RegisterApp("qing-docs-test.exe", regPath)
	w := httptest.NewRecorder()
	(&Server{}).handleAppPath(w, httptest.NewRequest(http.MethodGet, "/api/apppath?name=qing-docs-test.exe&what=docs", nil))
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		// Linux 下 sysproc 为空操作桩，登记不会生效，查询应安全降级为 404。
		if w.Code != http.StatusNotFound {
			t.Fatalf("linux stub app path expected 404, got %d body=%s", w.Code, w.Body.String())
		}
		return
	}
	var j map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || j["path"] != regPath {
		t.Fatalf("app path: %d %v (want %q)", w.Code, j, regPath)
	}
	w = httptest.NewRecorder()
	(&Server{}).handleAppPath(w, httptest.NewRequest(http.MethodGet, "/api/apppath?name=unregistered-docs-test.exe", nil))
	if w.Code != 404 {
		t.Fatalf("unregistered: %d", w.Code)
	}
}
