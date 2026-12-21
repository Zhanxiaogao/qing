package uisrv

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleClipboardText(t *testing.T) {
	srv := &Server{}

	t.Run("method_not_allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/clipboard/text", nil)
		rec := httptest.NewRecorder()
		srv.handleClipboardText(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
	})

	t.Run("invalid_json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/clipboard/text", bytes.NewBufferString(`{bad`))
		req.Header.Set("Accept-Language", "en-US")
		rec := httptest.NewRecorder()
		srv.handleClipboardText(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
		var out struct {
			OK   bool   `json:"ok"`
			Code string `json:"code"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if out.OK || out.Code != "INVALID_JSON" {
			t.Fatalf("unexpected payload: %+v", out)
		}
	})

	t.Run("ok_and_error", func(t *testing.T) {
		orig := setClipboardTextFn
		defer func() { setClipboardTextFn = orig }()

		var got string
		setClipboardTextFn = func(s string) error {
			got = s
			return nil
		}
		req := httptest.NewRequest(http.MethodPost, "/api/clipboard/text", bytes.NewBufferString(`{"text":"接口摘要\nline2"}`))
		rec := httptest.NewRecorder()
		srv.handleClipboardText(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got != "接口摘要\nline2" {
			t.Fatalf("captured text = %q", got)
		}

		setClipboardTextFn = func(string) error {
			return errors.New("clipboard busy")
		}
		req2 := httptest.NewRequest(http.MethodPost, "/api/clipboard/text", bytes.NewBufferString(`{"text":"x"}`))
		rec2 := httptest.NewRecorder()
		srv.handleClipboardText(rec2, req2)
		if rec2.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec2.Code)
		}
	})
}
