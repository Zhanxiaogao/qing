package uisrv

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"qing/core/internal/history"
	"qing/core/internal/proxy"
)

func TestC18_ReplayHistoryFlowPreservesRawBinaryReqBin(t *testing.T) {
	rawBin := []byte{0x00, 0x01, 0x02, 0xff, 0xfe, 0x80, 'Q', 'I', 'N', 'G', 0x00, 0x7f}
	var gotBody []byte
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer target.Close()

	srv := proxy.New("127.0.0.1:0", nil)
	hist := history.New(t.TempDir())
	reqBin := filepath.Join(t.TempDir(), "spool-req.bin")
	if err := os.WriteFile(reqBin, rawBin, 0o600); err != nil {
		t.Fatal(err)
	}

	b, _, err := hist.Save(history.SaveInput{
		AppRunID:  "run-c18",
		StartedAt: 2000,
		Flows: []history.FlowInput{{
			Flow: &proxy.Flow{
				ID:           "f-hist-bin",
				Method:       http.MethodPost,
				URL:          target.URL + "/upload",
				ReqHeaders:   [][2]string{{"Content-Type", "application/octet-stream"}},
				ReqBody:      "truncated-preview-text",
				ReqTruncated: true,
			},
			ReqBodyPath: reqBin,
		}},
	})
	if err != nil {
		t.Fatalf("hist.Save failed: %v", err)
	}

	ui := &Server{srv: srv, hist: hist}
	payload, _ := json.Marshal(map[string]any{
		"historyBatchId": b.ID,
		"historyFlowId":  "f-hist-bin",
	})
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:19001/api/replay", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	ui.handleReplay(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK {
		t.Fatalf("expected replay ok, got err=%q", out.Error)
	}
	if !bytes.Equal(gotBody, rawBin) {
		t.Fatalf("replayed body mismatch: got %x, want %x", gotBody, rawBin)
	}
}
