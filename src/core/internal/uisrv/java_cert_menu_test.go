package uisrv

import (
	"encoding/json"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"testing"

	"qing/core/internal/certmgr"
)

func TestJavaCertImportIsolatedKeystore(t *testing.T) {
	keytool, _, err := findKeytool()
	if err != nil {
		t.Skip("keytool unavailable")
	}
	srv := newTestServerWithProxy(t)
	other, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	newStore := func(alias string) string {
		path := filepath.Join(t.TempDir(), "cacerts")
		cmd := exec.Command(keytool, "-importcert", "-noprompt", "-alias", alias, "-file", other.CAPEMPath(), "-keystore", path, "-storepass", "changeit")
		applyHideWindow(cmd)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("create temporary store: %v %s", err, output)
		}
		return path
	}
	check := func(path string, want bool) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.importJavaCert(rec, httptest.NewRequest("POST", "/", nil), keytool, "temporary", path)
		var result struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.OK != want {
			t.Fatalf("ok=%v error=%s", result.OK, result.Error)
		}
	}
	store := newStore("seed")
	check(store, true)
	check(store, true)
	check(newStore("qing-proxy-ca"), false)
}
