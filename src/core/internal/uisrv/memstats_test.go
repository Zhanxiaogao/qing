package uisrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDebugMemStats(t *testing.T) {
	srv := newTestServerWithProxy(t)
	RegisterMemStatsProvider("test_provider", func() map[string]any {
		return map[string]any{"items": 42}
	})
	defer func() {
		memProvidersMu.Lock()
		delete(memProviders, "test_provider")
		memProvidersMu.Unlock()
	}()

	// 1. POST 返回 405
	recPost := httptest.NewRecorder()
	srv.handleDebugMemStats(recPost, httptest.NewRequest(http.MethodPost, "/api/debug/memstats", nil))
	if recPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/debug/memstats 状态码=%d，want 405", recPost.Code)
	}

	// 2. GET 返回完整诊断结构 + extra provider
	rec := httptest.NewRecorder()
	srv.handleDebugMemStats(rec, httptest.NewRequest(http.MethodGet, "/api/debug/memstats", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/debug/memstats 状态码=%d，want 200", rec.Code)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if ok, _ := out["ok"].(bool); !ok {
		t.Fatalf("预期 ok=true，实际 %v", out["ok"])
	}
	for _, key := range []string{"runtime", "proxy", "uisrv", "extra"} {
		if _, exists := out[key]; !exists {
			t.Fatalf("缺少字段 %q", key)
		}
	}
	extra, _ := out["extra"].(map[string]any)
	tp, _ := extra["test_provider"].(map[string]any)
	if items, _ := tp["items"].(float64); items != 42 {
		t.Fatalf("extra.test_provider.items=%v，want 42", tp["items"])
	}

	// 3. ?gc=1 正常返回 200
	recGC := httptest.NewRecorder()
	srv.handleDebugMemStats(recGC, httptest.NewRequest(http.MethodGet, "/api/debug/memstats?gc=1", nil))
	if recGC.Code != http.StatusOK {
		t.Fatalf("GET /api/debug/memstats?gc=1 状态码=%d，want 200", recGC.Code)
	}
}
