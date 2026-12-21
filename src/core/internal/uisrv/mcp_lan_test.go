package uisrv

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCSRFGuard_ExemptsMCPDelete(t *testing.T) {
	srv := newTestServerWithProxy(t)
	req := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	req.RemoteAddr = "127.0.0.1:50000"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	// 不应再被 csrfGuard 以 415 拒绝（可能因 MCP 未 init 返回 503 或由 MCP SDK 处理返回 400/404/405）
	if rec.Code == http.StatusUnsupportedMediaType {
		t.Fatalf("DELETE /mcp 被 csrfGuard 误挡为 415: %s", rec.Body.String())
	}
}

func TestMCPLan_StartStopAndPrivateGuard(t *testing.T) {
	srv := newAIServerIn(t, t.TempDir())
	if srv.mcp.server == nil {
		t.Fatalf("预期 MCP 已初始化，实际 lastErr=%s", srv.mcplastErr())
	}

	// 启动随机空闲端口（传 0 回落 defaultMCPLanPort，此处直接测 StartMCPLan 实际逻辑用动态端口或先启默认再验证）
	srv.mcpLan.listenHost = "127.0.0.1"
	st, err := srv.StartMCPLan(0)
	if err != nil {
		t.Fatalf("StartMCPLan 失败: %v", err)
	}
	defer srv.StopMCPLan()
	if !st.Enabled || st.Port <= 0 {
		t.Fatalf("局域网 MCP 状态异常: %+v", st)
	}

	// 1. 非 /mcp 路径一律 404（绝不暴露管理 API）
	h := srv.mcpLanHandler()
	apiReq := httptest.NewRequest(http.MethodGet, "/api/flows", nil)
	apiReq.RemoteAddr = "192.168.1.50:5555"
	apiRec := httptest.NewRecorder()
	h.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusNotFound {
		t.Fatalf("局域网监听器访问 /api/flows 应返回 404，实际=%d", apiRec.Code)
	}

	// 2. 公网 IP 一律 403
	pubReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}"))
	pubReq.RemoteAddr = "8.8.8.8:5555"
	pubRec := httptest.NewRecorder()
	h.ServeHTTP(pubRec, pubReq)
	if pubRec.Code != http.StatusForbidden {
		t.Fatalf("公网来源访问局域网 /mcp 应返回 403，实际=%d", pubRec.Code)
	}

	// 3. 停止后状态为未开启
	stopped := srv.StopMCPLan()
	if stopped.Enabled {
		t.Fatalf("StopMCPLan 后 Enabled 应为 false")
	}
}

func TestHandleMCPLan_AutoEnablesToken(t *testing.T) {
	srv := newAIServerIn(t, t.TempDir())
	srv.mcpLan.listenHost = "127.0.0.1"
	defer srv.StopMCPLan()

	body := `{"enabled":true,"port":19092}`
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/lan", bytes.NewBufferString(body))
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/mcp/lan = %d, body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		OK               bool         `json:"ok"`
		TokenEnabled     bool         `json:"tokenEnabled"`
		TokenAutoEnabled bool         `json:"tokenAutoEnabled"`
		Lan              mcpLanStatus `json:"lan"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if !resp.OK || !resp.Lan.Enabled || !resp.TokenEnabled || !resp.TokenAutoEnabled {
		t.Fatalf("开启局域网 MCP 应自动开启令牌校验，实际=%+v", resp)
	}

	// 关掉再确认不影响
	offReq := httptest.NewRequest(http.MethodPost, "/api/mcp/lan", bytes.NewBufferString(`{"enabled":false}`))
	offReq.RemoteAddr = "127.0.0.1:50000"
	offReq.Header.Set("Content-Type", "application/json")
	offRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(offRec, offReq)
	if offRec.Code != http.StatusOK {
		t.Fatalf("关闭局域网 MCP 失败: %d %s", offRec.Code, offRec.Body.String())
	}
}

func TestHandleCollabMCPInfo_AllowsLANAndNoSecrets(t *testing.T) {
	srv := newAIServerIn(t, t.TempDir())
	srv.SetAPIAddr("127.0.0.1:9001")

	// 私有网段放行
	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:9001/qing/collab/mcp-info", nil)
	req.RemoteAddr = "192.168.1.50:5555"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("LAN GET /qing/collab/mcp-info = %d, body=%s", rec.Code, rec.Body.String())
	}
	raw, _ := io.ReadAll(rec.Body)
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("解析 JSON 失败: %v", err)
	}
	if out["ok"] != true || out["endpoint"] != "http://127.0.0.1:9001/mcp" {
		t.Fatalf("返回字段异常: %v", out)
	}
	if _, leaked := out["tokens"]; leaked {
		t.Fatalf("安全违规：不得下发 tokens")
	}
	if _, leaked := out["audit"]; leaked {
		t.Fatalf("安全违规：不得下发 audit")
	}

	// 公网 IP 拒绝
	pubReq := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:9001/qing/collab/mcp-info", nil)
	pubReq.RemoteAddr = "8.8.8.8:5555"
	pubRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(pubRec, pubReq)
	if pubRec.Code != http.StatusForbidden {
		t.Fatalf("公网 IP 应返回 403，实际=%d", pubRec.Code)
	}
}

func TestCaptureControl_UsesInjectedController(t *testing.T) {
	srv := newAIServerIn(t, t.TempDir())
	called := ""
	srv.SetCaptureController(func(action string) (string, error) {
		called = action
		return "ok-android-" + action, nil
	})
	tool := srv.aiToolCapture()
	got, err := tool.Run(t.Context(), json.RawMessage(`{"action":"pause"}`))
	if err != nil {
		t.Fatalf("capture_control 失败: %v", err)
	}
	if called != "pause" || got != "ok-android-pause" {
		t.Fatalf("预期走注入回调，实际 called=%q got=%q", called, got)
	}
}
