package uisrv

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

func TestP1_ConfigRoundtripAndValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)

	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv := proxy.New("127.0.0.1:0", cm)
	api := New(srv, cm, Config{ProxyType: "http", ListenIP: "127.0.0.1", Port: 9000, AutoDecrypt: true})

	// 1. 合法 P1 字段保存
	payload := `{
		"skipLocalhost": true,
		"stripAltSvc": true,
		"allowLegacyTls": true,
		"quicMode": "passthrough"
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config", bytes.NewBufferString(payload))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("POST /api/proxy/config status=%d body=%s", w.Code, w.Body.String())
	}
	if !srv.SkipLocalhost() || !srv.StripAltSvc() || !srv.AllowLegacyTLS() || srv.QUICMode() != proxy.QUICModePassthrough {
		t.Fatalf("proxy state mismatch: skip=%v alt=%v legacy=%v quic=%q",
			srv.SkipLocalhost(), srv.StripAltSvc(), srv.AllowLegacyTLS(), srv.QUICMode())
	}

	// 2. 非法 quicMode 必须返回 400 且回滚不破坏已有配置
	badReq := httptest.NewRequest(http.MethodPost, "/api/proxy/config", bytes.NewBufferString(`{"quicMode":"bogus"}`))
	badReq.RemoteAddr = "127.0.0.1:12345"
	badReq.Header.Set("Content-Type", "application/json")
	wBad := httptest.NewRecorder()
	api.Handler().ServeHTTP(wBad, badReq)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid quicMode, got %d", wBad.Code)
	}
	if srv.QUICMode() != proxy.QUICModePassthrough {
		t.Fatalf("expected rollback to keep passthrough, got %q", srv.QUICMode())
	}

	// 3. 模拟重启：新建 Server 从同一 QING_CONFIG_DIR 回读
	srv2 := proxy.New("127.0.0.1:0", cm)
	api2 := New(srv2, cm, Config{ProxyType: "http", ListenIP: "127.0.0.1", Port: 9000, AutoDecrypt: true})
	wGet := httptest.NewRecorder()
	getReq := httptest.NewRequest(http.MethodGet, "/api/proxy/config", nil)
	getReq.RemoteAddr = "127.0.0.1:12345"
	api2.Handler().ServeHTTP(wGet, getReq)
	if wGet.Code != http.StatusOK {
		t.Fatalf("GET config status=%d", wGet.Code)
	}
	var got Config
	if err := json.Unmarshal(wGet.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.SkipLocalhost || !got.StripAltSvc || !got.AllowLegacyTLS || got.QUICMode != proxy.QUICModePassthrough {
		t.Fatalf("reloaded config lost P1 fields: %+v", got)
	}
}
