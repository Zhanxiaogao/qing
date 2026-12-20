package uisrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIErrorDualTrackMultiLocale(t *testing.T) {
	s := newTestServerWithProxy(t)
	cases := []struct {
		name       string
		acceptLang string
		wantCode   string
		wantSubstr string
	}{
		{"zh-CN", "zh-CN", "INVALID_LOCALE", "不支持的语言模式"},
		{"en", "en-US,en;q=0.9", "INVALID_LOCALE", "Unsupported locale"},
		{"ja", "ja-JP,ja;q=0.9", "INVALID_LOCALE", "サポートされていない言語モード"},
		{"ko", "ko-KR,ko;q=0.9", "INVALID_LOCALE", "지원하지 않는 언어"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/locale", strings.NewReader(`{"mode":"xx-YY"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept-Language", tc.acceptLang)
			s.handleLocale(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got, _ := body["code"].(string); got != tc.wantCode {
				t.Fatalf("code = %q, want %q", got, tc.wantCode)
			}
			msg, _ := body["error"].(string)
			if !strings.Contains(msg, tc.wantSubstr) {
				t.Fatalf("error = %q, want substring %q", msg, tc.wantSubstr)
			}
		})
	}
}

func TestMigratedEndpointsMultiLocale(t *testing.T) {
	s := newTestServerWithProxy(t)
	endpoints := []struct {
		name    string
		method  string
		path    string
		body    string
		handler func(*Server, http.ResponseWriter, *http.Request)
		want    map[string]string
		status  int
	}{
		{
			name:    "replay_batch_hint",
			method:  http.MethodPost,
			path:    "/api/replay",
			body:    `{"ids":["1","2"]}`,
			handler: (*Server).handleReplay,
			status:  http.StatusBadRequest,
			want: map[string]string{
				"zh-CN": "多条请用 /api/replay-batch",
				"en":    "Use /api/replay-batch for multiple requests",
				"ja":    "複数件は /api/replay-batch を使用してください",
				"ko":    "여러 요청에는 /api/replay-batch를 사용하세요",
			},
		},
		{
			name:    "throttle_import_bad_shape",
			method:  http.MethodPost,
			path:    "/api/throttle/import",
			body:    `"not-an-object"`,
			handler: (*Server).handleThrottleImport,
			status:  http.StatusBadRequest,
			want: map[string]string{
				"zh-CN": "JSON 既不是配置对象也不是规则数组",
				"en":    "JSON must be a config object or rule array",
				"ja":    "JSON は設定オブジェクトまたはルール配列である必要があります",
				"ko":    "JSON은 구성 객체 또는 규칙 배열이어야 합니다",
			},
		},
		{
			name:    "mcp_tokens_missing_enabled",
			method:  http.MethodPut,
			path:    "/api/mcp/tokens",
			body:    `{}`,
			handler: (*Server).handleMCPTokens,
			status:  http.StatusBadRequest,
			want: map[string]string{
				"zh-CN": "enabled 必填",
				"en":    "enabled is required",
				"ja":    "enabled は必須です",
				"ko":    "enabled는 필수입니다",
			},
		},
		{
			name:    "ssl_autobypass_missing_host",
			method:  http.MethodPost,
			path:    "/api/ssl-proxying/autobypass",
			body:    `{"action":"promote"}`,
			handler: (*Server).handleSSLAutoBypass,
			status:  http.StatusBadRequest,
			want: map[string]string{
				"zh-CN": "host 必填",
				"en":    "host is required",
				"ja":    "host は必須です",
				"ko":    "host는 필수입니다",
			},
		},
		{
			name:    "ai_chat_empty_message",
			method:  http.MethodPost,
			path:    "/api/ai/chat",
			body:    `{"message":"   "}`,
			handler: (*Server).handleAIChat,
			status:  http.StatusBadRequest,
			want: map[string]string{
				"zh-CN": "message 不能为空",
				"en":    "Message cannot be empty",
				"ja":    "メッセージは必須です",
				"ko":    "메시지는 비워둘 수 없습니다",
			},
		},
	}
	for _, ep := range endpoints {
		for loc, wantSub := range ep.want {
			t.Run(ep.name+"/"+loc, func(t *testing.T) {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Accept-Language", loc)
				ep.handler(s, rec, req)
				if rec.Code != ep.status {
					t.Fatalf("status = %d, want %d; body=%s", rec.Code, ep.status, rec.Body.String())
				}
				if !strings.Contains(rec.Body.String(), wantSub) {
					t.Fatalf("body = %q, want substring %q", rec.Body.String(), wantSub)
				}
			})
		}
	}
}
