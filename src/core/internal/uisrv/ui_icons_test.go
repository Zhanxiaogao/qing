package uisrv

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestIconSprite_ServeAndCache(t *testing.T) {
	srv := newTestServerWithProxy(t)
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "127.0.0.1:1234"
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}

	rec := get("/web/icons/sprite.svg")
	if rec.Code != 200 {
		t.Fatalf("GET /web/icons/sprite.svg = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Fatalf("Content-Type = %q, want %q", ct, "image/svg+xml")
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("Cache-Control without ?v = %q, want %q", cc, "no-store")
	}

	h := srv.ui.hashOf("web/icons/sprite.svg")
	if len(h) != 8 {
		t.Fatalf("hashOf(web/icons/sprite.svg) = %q, want 8-char hex", h)
	}
	rec = get("/web/icons/sprite.svg?v=" + h)
	if rec.Code != 200 {
		t.Fatalf("GET /web/icons/sprite.svg?v=%s = %d", h, rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Fatalf("Content-Type = %q, want %q", ct, "image/svg+xml")
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control with ?v = %q, want immutable", cc)
	}
}

func TestIconSprite_VersionHTML(t *testing.T) {
	u := newUIAssetsAt(filepath.Join(t.TempDir(), "missing"))
	h := u.hashOf("web/icons/sprite.svg")
	if len(h) != 8 {
		t.Fatalf("hashOf(web/icons/sprite.svg) = %q, want 8-char hex", h)
	}

	in := []byte(`<meta name="qing-icon-sprite" content="/web/icons/sprite.svg"><svg><use href="/web/icons/sprite.svg#ic_tab_capture"/></svg><use href="/unknown/not_in_whitelist.svg#x"/>`)
	got := string(u.versionHTML(in))

	wantMeta := `content="/web/icons/sprite.svg?v=` + h + `"`
	wantUse := `href="/web/icons/sprite.svg?v=` + h + `#ic_tab_capture"`
	wantUnknown := `href="/unknown/not_in_whitelist.svg#x"`
	if !strings.Contains(got, wantMeta) {
		t.Fatalf("versionHTML did not rewrite meta content: %s", got)
	}
	if !strings.Contains(got, wantUse) {
		t.Fatalf("versionHTML did not rewrite <use href>: %s", got)
	}
	if !strings.Contains(got, wantUnknown) {
		t.Fatalf("versionHTML modified non-whitelisted SVG ref: %s", got)
	}
}

func TestIconSprite_MatchesSourceSVGs(t *testing.T) {
	iconsDir := filepath.Join("..", "..", "..", "..", "assets", "icons")
	entries, err := os.ReadDir(iconsDir)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("assets/icons not found at %s", iconsDir)
		}
		t.Fatalf("ReadDir(%s): %v", iconsDir, err)
	}

	var srcIDs []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".svg") {
			continue
		}
		srcIDs = append(srcIDs, strings.TrimSuffix(e.Name(), ".svg"))
	}
	sort.Strings(srcIDs)
	if len(srcIDs) == 0 {
		t.Fatalf("no .svg files found in %s", iconsDir)
	}

	spriteBytes, err := uiFS.ReadFile("web/icons/sprite.svg")
	if err != nil {
		t.Fatalf("ReadFile(web/icons/sprite.svg): %v", err)
	}
	symRe := regexp.MustCompile(`<symbol id="([a-z][a-z0-9_]*)"`)
	matches := symRe.FindAllSubmatch(spriteBytes, -1)
	var symIDs []string
	for _, m := range matches {
		symIDs = append(symIDs, string(m[1]))
	}
	sort.Strings(symIDs)

	if len(srcIDs) != len(symIDs) {
		t.Fatalf("source SVG count (%d) != sprite symbol count (%d)", len(srcIDs), len(symIDs))
	}
	for i := range srcIDs {
		if srcIDs[i] != symIDs[i] {
			t.Fatalf("mismatch at index %d: source=%q sprite=%q", i, srcIDs[i], symIDs[i])
		}
	}
}
