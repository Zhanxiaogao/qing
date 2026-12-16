package uisrv

// ：新增的两个「抓包性能」观测端点回归。
//
// - POST /api/perf-log —— 前端安全阀（自动降级 / 恢复）的**静默日志出口**。
// 它跑在流量高频路径上，要求：落 startup.log、键序固定（事后可 diff）、
// 字段缺失 / 非 JSON 也不能 500（宁可少记一条，也不能扰动抓包）。
// - GET /api/perf-stats —— SSE 推送健康度：dropped 可读，供「列表缺行」定位。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPerfLog_WritesStartupLog(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "startup.log")
	t.Setenv("QING_STARTUP_LOG", logPath) // startup_log.go 支持该环境变量覆盖落盘路径
	srv := newTestServerWithProxy(t)

	body := `{"tag":"perf","kv":{"msg":"degrade-on","rate":812,"pending":40}}`
	w := httptest.NewRecorder()
	srv.handlePerfLog(w, httptest.NewRequest(http.MethodPost, "/api/perf-log", strings.NewReader(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("POST /api/perf-log 状态码 %d，期望 200", w.Code)
	}

	b, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("日志未落盘：%v", err)
	}
	s := string(b)
	for _, want := range []string{"perf", "degrade-on", "rate=812", "pending=40"} {
		if !strings.Contains(s, want) {
			t.Fatalf("日志缺少 %q：\n%s", want, s)
		}
	}
	// 键序固定为字典序（map 遍历顺序随机 ⇒ 不排序每行都不一样，事后没法 diff）
	i, j := strings.Index(s, "pending=40"), strings.Index(s, "rate=812")
	if i < 0 || j < 0 || i > j {
		t.Fatalf("键序不稳定（期望 pending 在 rate 之前）：\n%s", s)
	}
}

func TestPerfLog_TolerantAndMethodGuarded(t *testing.T) {
	t.Setenv("QING_STARTUP_LOG", filepath.Join(t.TempDir(), "s.log"))
	srv := newTestServerWithProxy(t)

	// 空 body / 非 JSON / 空对象：一律 200（高频路径上容错优先，不能 500）
	for _, body := range []string{"", "not-json", "{}", `{"kv":null}`} {
		w := httptest.NewRecorder()
		srv.handlePerfLog(w, httptest.NewRequest(http.MethodPost, "/api/perf-log", strings.NewReader(body)))
		if w.Code != http.StatusOK {
			t.Fatalf("body=%q 状态码 %d，期望 200", body, w.Code)
		}
	}

	w := httptest.NewRecorder()
	srv.handlePerfLog(w, httptest.NewRequest(http.MethodGet, "/api/perf-log", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET 应 405，实际 %d", w.Code)
	}
}

func TestPerfStats_DroppedReadable(t *testing.T) {
	srv := newTestServerWithProxy(t)

	w := httptest.NewRecorder()
	srv.handlePerfStats(w, httptest.NewRequest(http.MethodGet, "/api/perf-stats", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("状态码 %d，期望 200", w.Code)
	}
	var got struct {
		OK      bool  `json:"ok"`
		Dropped int64 `json:"dropped"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是 JSON：%v（body=%s）", err, w.Body.String())
	}
	if !got.OK || got.Dropped < 0 {
		t.Fatalf("响应异常：%+v", got)
	}

	w2 := httptest.NewRecorder()
	srv.handlePerfStats(w2, httptest.NewRequest(http.MethodPost, "/api/perf-stats", nil))
	if w2.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST 应 405，实际 %d", w2.Code)
	}
}
