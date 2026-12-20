package uisrv

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"qing/core/internal/certmgr"
	"qing/core/internal/history"
	"qing/core/internal/proxy"
	"testing"
	"time"
)

func newStorageTestServer(t *testing.T) (*Server, string) {
	t.Helper()
	cfgDir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", cfgDir)
	cm, err := certmgr.NewManager(filepath.Join(cfgDir, "certs"))
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	srv := proxy.New("127.0.0.1:0", cm)
	api := New(srv, cm, Config{
		ProxyType:   "http",
		ListenIP:    "127.0.0.1",
		Port:        0,
		AutoDecrypt: false,
		Capturing:   false,
	})
	return api, cfgDir
}

func TestStorageMigration_CopyKeepAndRemoveOld(t *testing.T) {
	api, cfgDir := newStorageTestServer(t)

	// 写入配置目录标识文件，验证 removeOldStorage 绝不误删配置根目录本身
	sentinelCfg := filepath.Join(cfgDir, "config-sentinel.txt")
	if err := os.WriteFile(sentinelCfg, []byte("keep-me"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, err := api.hist.Save(history.SaveInput{
		AppRunID:  "mig-run-1",
		StartedAt: time.Now().UnixMilli(),
		Reason:    "manual",
		Flows: []history.FlowInput{
			{Flow: &proxy.Flow{ID: "f1", Method: "GET", URL: "https://example.com/a", Host: "example.com", StatusCode: 200}},
		},
	})
	if err != nil {
		t.Fatalf("seed history failed: %v", err)
	}

	oldBodies, oldHist := api.storageRoots(api.cfg)
	writeFileOfSize(t, filepath.Join(oldBodies, "resp-1.bin"), 32)

	// 1. 迁往 dir1，默认保留旧目录
	dir1 := filepath.Join(t.TempDir(), "custom1")
	payload1, _ := json.Marshal(map[string]any{"storagePath": dir1})
	rec1 := httptest.NewRecorder()
	api.handleProxyConfig(rec1, httptest.NewRequest(http.MethodPost, "/api/proxy/config", bytes.NewReader(payload1)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("migrate to dir1 failed: code=%d body=%s", rec1.Code, rec1.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir1, "history", "batches")); err != nil {
		t.Fatalf("expected migrated history dir in dir1: %v", err)
	}
	if _, err := os.Stat(oldHist); err != nil {
		t.Fatalf("expected old history dir kept by default: %v", err)
	}

	// 2. 迁往 dir2，开启 removeOldStorage=true，验证旧 subdirs 被删但 cfgDir 完好
	dir2 := filepath.Join(t.TempDir(), "custom2")
	payload2, _ := json.Marshal(map[string]any{"storagePath": dir2, "removeOldStorage": true})
	rec2 := httptest.NewRecorder()
	api.handleProxyConfig(rec2, httptest.NewRequest(http.MethodPost, "/api/proxy/config", bytes.NewReader(payload2)))
	if rec2.Code != http.StatusOK {
		t.Fatalf("migrate to dir2 failed: code=%d body=%s", rec2.Code, rec2.Body.String())
	}
	m := decodeBody(t, rec2)
	if m["removedOldStorage"] != true {
		t.Fatalf("expected removedOldStorage=true, got %v", m["removedOldStorage"])
	}
	if m["effectiveStoragePath"] != dir2 {
		t.Fatalf("expected effectiveStoragePath=%q, got %v", dir2, m["effectiveStoragePath"])
	}
	if _, err := os.Stat(filepath.Join(dir1, "history")); !os.IsNotExist(err) {
		t.Fatalf("expected dir1/history removed, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir1, "bodies")); !os.IsNotExist(err) {
		t.Fatalf("expected dir1/bodies removed, err=%v", err)
	}
	if _, err := os.Stat(sentinelCfg); err != nil {
		t.Fatalf("sentinel in config dir must not be deleted: %v", err)
	}
	if list, err := api.hist.ListLite(); err != nil || len(list) != 1 {
		t.Fatalf("expected 1 batch after migration, len=%d err=%v", len(list), err)
	}
}

func TestStorageMigration_RejectsFilePathAndSelfNesting(t *testing.T) {
	api, cfgDir := newStorageTestServer(t)

	// 文件路径应被拒绝且不污染当前配置
	fileTarget := filepath.Join(t.TempDir(), "not-a-dir.txt")
	if err := os.WriteFile(fileTarget, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	payload1, _ := json.Marshal(map[string]any{"storagePath": fileTarget})
	rec1 := httptest.NewRecorder()
	api.handleProxyConfig(rec1, httptest.NewRequest(http.MethodPost, "/api/proxy/config", bytes.NewReader(payload1)))
	if rec1.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for file path, got %d body=%s", rec1.Code, rec1.Body.String())
	}
	if api.cfg.StoragePath != "" {
		t.Fatalf("config should stay unchanged on failure, got %q", api.cfg.StoragePath)
	}

	// 嵌套在当前 history 目录内应被拒绝
	nested := filepath.Join(cfgDir, "history", "nested")
	payload2, _ := json.Marshal(map[string]any{"storagePath": nested})
	rec2 := httptest.NewRecorder()
	api.handleProxyConfig(rec2, httptest.NewRequest(http.MethodPost, "/api/proxy/config", bytes.NewReader(payload2)))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for nested path, got %d body=%s", rec2.Code, rec2.Body.String())
	}
}

func TestHistoryConfig_ReturnsRemovedCount(t *testing.T) {
	api, _ := newStorageTestServer(t)
	oldTs := time.Now().Add(-10 * 24 * time.Hour).UnixMilli()
	imported, err := api.hist.ImportLegacy([]*history.Batch{
		{
			ID:        "expired-run",
			StartedAt: oldTs,
			EndedAt:   oldTs + 1000,
			Reason:    "manual",
			Flows: []*proxy.Flow{
				{ID: "f-old", Method: "GET", URL: "https://example.com/old", Host: "example.com", StatusCode: 200},
			},
		},
	})
	if err != nil || imported != 1 {
		t.Fatalf("seed expired history failed: imported=%d err=%v", imported, err)
	}
	payload, _ := json.Marshal(map[string]any{"retentionDays": 3})
	rec := httptest.NewRecorder()
	api.handleHistoryConfig(rec, httptest.NewRequest(http.MethodPost, "/api/history/config", bytes.NewReader(payload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	m := decodeBody(t, rec)
	if removed, _ := m["removed"].(float64); removed != 1 {
		t.Fatalf("expected removed=1, got %v", m["removed"])
	}
}

func TestStorageSwitch_SkipMigrationKeepsOldUntouched(t *testing.T) {
	api, _ := newStorageTestServer(t)
	customDir := filepath.Join(t.TempDir(), "external-qing")
	p1, _ := json.Marshal(map[string]any{"storagePath": customDir})
	r1 := httptest.NewRecorder()
	api.handleProxyConfig(r1, httptest.NewRequest(http.MethodPost, "/api/proxy/config", bytes.NewReader(p1)))
	if r1.Code != http.StatusOK {
		t.Fatalf("switch to custom failed: code=%d body=%s", r1.Code, r1.Body.String())
	}
	_, _, err := api.hist.Save(history.SaveInput{
		AppRunID:  "keep-in-old",
		StartedAt: time.Now().UnixMilli(),
		Reason:    "manual",
		Flows: []history.FlowInput{
			{Flow: &proxy.Flow{ID: "f-old-1", Method: "GET", URL: "https://example.com/1", Host: "example.com", StatusCode: 200}},
		},
	})
	if err != nil {
		t.Fatalf("save in custom dir failed: %v", err)
	}

	// skipMigration=true 切回默认目录时，旧目录数据保留不动且不被复制到默认目录。
	p2, _ := json.Marshal(map[string]any{"storagePath": "", "skipMigration": true, "removeOldStorage": true})
	r2 := httptest.NewRecorder()
	api.handleProxyConfig(r2, httptest.NewRequest(http.MethodPost, "/api/proxy/config", bytes.NewReader(p2)))
	if r2.Code != http.StatusOK {
		t.Fatalf("skipMigration switch back failed: code=%d body=%s", r2.Code, r2.Body.String())
	}
	m := decodeBody(t, r2)
	if m["removedOldStorage"] == true {
		t.Fatalf("skipMigration must never delete old storage, got %v", m)
	}
	if list, err := api.hist.ListLite(); err != nil || len(list) != 0 {
		t.Fatalf("expected default dir empty when skipMigration=true, len=%d err=%v", len(list), err)
	}
	if entries, err := os.ReadDir(filepath.Join(customDir, "history", "batches")); err != nil || len(entries) == 0 {
		t.Fatalf("expected old batches preserved in customDir, entries=%v err=%v", entries, err)
	}
}
