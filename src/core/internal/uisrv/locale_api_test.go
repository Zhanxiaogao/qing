package uisrv

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestHandleLocaleGetPostAndValidation(t *testing.T) {
	srv := &Server{
		mux:        http.NewServeMux(),
		configPath: filepath.Join(t.TempDir(), "config.json"),
	}
	srv.ui = newUIAssets()

	// 默认 GET
	req := httptest.NewRequest(http.MethodGet, "/api/locale", nil)
	rec := httptest.NewRecorder()
	srv.handleLocale(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/locale status = %d", rec.Code)
	}
	var got struct {
		OK        bool     `json:"ok"`
		Mode      string   `json:"mode"`
		Locale    string   `json:"locale"`
		Supported []string `json:"supported"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if !got.OK || got.Mode != "system" || len(got.Supported) != 5 {
		t.Fatalf("unexpected GET response: %+v", got)
	}

	// POST 切换为 en 并验证回调与 SSE 广播
	var notified string
	srv.SetOnLocaleChange(func(eff string) { notified = eff })
	subCh := srv.subscribeConfigChanged()
	defer srv.unsubscribeConfigChanged(subCh)
	postReq := httptest.NewRequest(http.MethodPost, "/api/locale", bytes.NewBufferString(`{"mode":"en"}`))
	postRec := httptest.NewRecorder()
	srv.handleLocale(postRec, postReq)
	if postRec.Code != http.StatusOK {
		t.Fatalf("POST /api/locale status = %d, body=%s", postRec.Code, postRec.Body.String())
	}
	if notified != "en" || srv.EffectiveLocale() != "en" {
		t.Fatalf("expected notified=en effective=en, got notified=%q effective=%q", notified, srv.EffectiveLocale())
	}
	select {
	case ev := <-subCh:
		if ev.Domain != "locale" {
			t.Fatalf("expected config_changed domain=locale, got %+v", ev)
		}
	default:
		t.Fatalf("expected config_changed event for locale")
	}

	// POST 非法语言模式：已显式设置 en 时应优先按显式语言返回错误，不被 Accept-Language 劫持
	badReq := httptest.NewRequest(http.MethodPost, "/api/locale", bytes.NewBufferString(`{"mode":"zz-INVALID"}`))
	badReq.Header.Set("Accept-Language", "ja-JP,en;q=0.8")
	badRec := httptest.NewRecorder()
	srv.handleLocale(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("bad POST status = %d", badRec.Code)
	}
	var errOut struct {
		OK    bool   `json:"ok"`
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(badRec.Body.Bytes(), &errOut); err != nil {
		t.Fatalf("decode bad POST: %v", err)
	}
	if errOut.OK || errOut.Code != "INVALID_LOCALE" || !strings.Contains(errOut.Error, "zz-INVALID") {
		t.Fatalf("unexpected error payload: %+v", errOut)
	}
	if strings.Contains(errOut.Error, "サポート") {
		t.Fatalf("explicit en locale should take precedence over Accept-Language ja-JP, got %q", errOut.Error)
	}

	// 切回 system 后，Accept-Language 应参与协商
	sysReq := httptest.NewRequest(http.MethodPost, "/api/locale", bytes.NewBufferString(`{"mode":"system"}`))
	sysRec := httptest.NewRecorder()
	srv.handleLocale(sysRec, sysReq)
	if sysRec.Code != http.StatusOK {
		t.Fatalf("POST system status = %d", sysRec.Code)
	}
	jaReq := httptest.NewRequest(http.MethodGet, "/api/locale", nil)
	jaReq.Header.Set("Accept-Language", "ja-JP,en;q=0.8")
	if gotLoc := srv.RequestLocale(jaReq); gotLoc != "ja" {
		t.Fatalf("system mode RequestLocale with Accept-Language=ja-JP = %q, want ja", gotLoc)
	}
}

func TestHandleLocaleDualTrackClipboardError(t *testing.T) {
	srv := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/api/clipboard/image", bytes.NewBufferString(`{not-json`))
	req.Header.Set("Accept-Language", "en-US")
	rec := httptest.NewRecorder()
	srv.handleClipboardImage(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
	var out struct {
		OK    bool   `json:"ok"`
		Code  string `json:"code"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.OK || out.Code != "INVALID_JSON" || out.Error != "Request body is not valid JSON" {
		t.Fatalf("unexpected payload: %+v", out)
	}
}

func TestHandleUIServesLocaleJSON(t *testing.T) {
	srv := &Server{ui: newUIAssets()}
	req := httptest.NewRequest(http.MethodGet, "/web/i18n/en.json", nil)
	rec := httptest.NewRecorder()
	srv.handleUI(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /web/i18n/en.json status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("unexpected Content-Type: %q", ct)
	}
}
