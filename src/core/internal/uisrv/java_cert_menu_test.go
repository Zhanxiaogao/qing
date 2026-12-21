package uisrv

import (
	"context"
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
	check := func(path string, replace bool, want bool) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.importJavaCertWithOptions(rec, httptest.NewRequest("POST", "/", nil), keytool, "temporary", path, replace)
		var result map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result["ok"] != want {
			t.Fatalf("ok=%v want=%v body=%+v", result["ok"], want, result)
		}
		return result
	}

	store := newStore("seed")
	if st, code, detail := srv.inspectJavaCertStatus(context.Background(), keytool, store); st != "not_installed" || code != "" {
		t.Fatalf("clean store status=%q code=%q detail=%q", st, code, detail)
	}
	check(store, false, true)
	if st, code, detail := srv.inspectJavaCertStatus(context.Background(), keytool, store); st != "installed" || code != "" {
		t.Fatalf("installed store status=%q code=%q detail=%q", st, code, detail)
	}
	rRepeat := check(store, false, true)
	if rRepeat["alreadyInstalled"] != true {
		t.Fatalf("repeat import should mark alreadyInstalled=true: %+v", rRepeat)
	}

	conflictStore := newStore("qing-proxy-ca")
	if st, code, detail := srv.inspectJavaCertStatus(context.Background(), keytool, conflictStore); st != "alias_conflict" || code != "" {
		t.Fatalf("conflict store status=%q code=%q detail=%q", st, code, detail)
	}
	rConflict := check(conflictStore, false, false)
	if rConflict["code"] != "JAVA_ALIAS_CONFLICT" {
		t.Fatalf("conflict without replace should return JAVA_ALIAS_CONFLICT: %+v", rConflict)
	}
	rReplaced := check(conflictStore, true, true)
	if rReplaced["replaced"] != true {
		t.Fatalf("conflict with replace=true should succeed with replaced=true: %+v", rReplaced)
	}
	if st, code, detail := srv.inspectJavaCertStatus(context.Background(), keytool, conflictStore); st != "installed" || code != "" {
		t.Fatalf("after replace status=%q code=%q detail=%q", st, code, detail)
	}
}
