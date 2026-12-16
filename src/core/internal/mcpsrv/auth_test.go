package mcpsrv

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// SPEC §8.1 U2：未带 token / 错 token → 401。
func TestBearerAuth_Rejects(t *testing.T) {
	const want = "correct-token-value"
	h := BearerAuth(want, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	cases := []struct {
		name string
		auth string
	}{
		{"无 Authorization 头", ""},
		{"错 token", "Bearer wrong-token-value"},
		{"只有 scheme 没有 token", "Bearer "},
		{"不是 Bearer scheme", "Basic dXNlcjpwYXNz"},
		{"前缀正确但截断", "Bearer correct-token-val"},
		{"多了字符", "Bearer correct-token-valueX"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
			if c.auth != "" {
				req.Header.Set("Authorization", c.auth)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("状态码 = %d，want 401", rec.Code)
			}
			if rec.Header().Get("WWW-Authenticate") == "" {
				t.Fatal("401 应带 WWW-Authenticate 头（客户端据此提示用户填 token）")
			}
			if rec.Body.String() == "ok" {
				t.Fatal("被拒的请求绝不能走到 next")
			}
		})
	}
}

func TestBearerAuth_Accepts(t *testing.T) {
	const want = "correct-token-value"
	h := BearerAuth(want, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	// scheme 大小写不敏感（RFC 9110）
	for _, auth := range []string{
		"Bearer correct-token-value",
		"bearer correct-token-value",
		"BEARER correct-token-value",
		// 实现故意容错 scheme 后的多余空白（无安全代价，token 仍精确比对）
		"Bearer  correct-token-value",
	} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("Authorization", auth)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%q 状态码 = %d，want 200", auth, rec.Code)
		}
	}
}

// 空 token 绝不能等于「谁都能进」。
func TestBearerAuth_EmptyWantedAlwaysRejects(t *testing.T) {
	h := BearerAuth("", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("want 为空时不应走到 next")
	}))
	for _, auth := range []string{"", "Bearer ", "Bearer anything"} {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("Authorization", auth)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("auth=%q 状态码 = %d，want 401", auth, rec.Code)
		}
	}
}

func TestNewToken(t *testing.T) {
	a, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken 失败: %v", err)
	}
	b, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken 失败: %v", err)
	}
	if a == b {
		t.Fatal("两次生成的 token 不该相同")
	}
	// 32 字节 base64url 无填充 = 43 字符
	if len(a) != 43 {
		t.Fatalf("token 长度 = %d，want 43", len(a))
	}
	// 必须只含 URL 安全字符（否则塞进配置文件/URL 会出问题）
	for _, r := range a {
		ok := (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') ||
			(r >= '0' && r <= '9') || r == '-' || r == '_'
		if !ok {
			t.Fatalf("token 含非 URL 安全字符 %q", r)
		}
	}
}
