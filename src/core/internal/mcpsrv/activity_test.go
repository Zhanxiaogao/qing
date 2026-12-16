package mcpsrv

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func reqWith(ip, ua, token string) *http.Request {
	r, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1:9001/mcp", nil)
	r.RemoteAddr = ip + ":54321"
	r.Header.Set("User-Agent", ua)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return r
}

func TestClientKey_DedupesSameClient(t *testing.T) {
	a := clientKey(reqWith("192.168.1.10", "opencode/1.0", ""), false)
	b := clientKey(reqWith("192.168.1.10", "opencode/1.0", ""), false)
	if a != b {
		t.Fatalf("同一 IP+UA 应得到同一身份：%q != %q", a, b)
	}
	if a == clientKey(reqWith("192.168.1.11", "opencode/1.0", ""), false) {
		t.Fatal("不同 IP 不应合并")
	}
	if a == clientKey(reqWith("192.168.1.10", "other/2.0", ""), false) {
		t.Fatal("不同 UA 不应合并")
	}
}

func TestClientKey_TokenTakesPrecedence(t *testing.T) {
	a := clientKey(reqWith("192.168.1.10", "ua-a", "tok-1"), true)
	b := clientKey(reqWith("192.168.1.11", "ua-b", "tok-1"), true)
	if a != b {
		t.Fatal("启用令牌时，同一令牌即使 IP/UA 不同也应算同一客户端")
	}
	c := clientKey(reqWith("192.168.1.10", "ua-a", "tok-2"), true)
	if a == c {
		t.Fatal("不同令牌不应合并")
	}
	// 未启用令牌时，即使带 Authorization 也按 IP+UA 算。
	d := clientKey(reqWith("192.168.1.10", "ua-a", "tok-1"), false)
	e := clientKey(reqWith("192.168.1.11", "ua-a", "tok-1"), false)
	if d == e {
		t.Fatal("未启用令牌时不应按令牌合并")
	}
}

func TestTracker_CountsDistinctClientsInWindow(t *testing.T) {
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.Local)
	tr := newClientTracker()
	tr.now = func() time.Time { return now }

	tr.touch(clientKey(reqWith("10.0.0.1", "ai", ""), false))
	tr.touch(clientKey(reqWith("10.0.0.1", "ai", ""), false)) // 同一客户端重复请求
	if got := tr.count(ActiveClientWindow); got != 1 {
		t.Fatalf("同一客户端重复请求应只算 1，得到 %d", got)
	}
	tr.touch(clientKey(reqWith("10.0.0.2", "ai", ""), false))
	if got := tr.count(ActiveClientWindow); got != 2 {
		t.Fatalf("第二个客户端应算 2，得到 %d", got)
	}

	// 5 分钟窗口过期。
	now = now.Add(ActiveClientWindow + time.Second)
	if got := tr.count(ActiveClientWindow); got != 0 {
		t.Fatalf("窗口过期后应为 0，得到 %d", got)
	}
}

func TestServer_HandlerTracksAndDedupesClients(t *testing.T) {
	newSrv := func(auth func(*http.Request) error) *Server {
		tool := testTool("list_flows", false)
		srv, err := New(Options{
			Tools:   []ExposedTool{{MCPName: "qing_list_flows", Tool: &tool}},
			Invoker: InvokerFunc(func(context.Context, string, json.RawMessage) (string, error) { return "", nil }),
			Auth:    auth,
		})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		return srv
	}
	hit := func(h http.Handler, ip, ua, token string) {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.RemoteAddr = ip + ":12345"
		req.Header.Set("User-Agent", ua)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	srv := newSrv(nil)
	h := srv.Handler()
	hit(h, "10.0.0.1", "ai", "")
	hit(h, "10.0.0.1", "ai", "")
	hit(h, "10.0.0.1", "ai", "")
	if got := srv.ActiveClients(ActiveClientWindow); got != 1 {
		t.Fatalf("同一客户端重复请求应只算 1 个实例，得到 %d", got)
	}
	hit(h, "10.0.0.2", "ai", "")
	if got := srv.ActiveClients(ActiveClientWindow); got != 2 {
		t.Fatalf("第二个客户端应算 2 个实例，得到 %d", got)
	}

	// 启用令牌后按令牌去重（IP/UA 不同也算同一个）。
	authSrv := newSrv(func(r *http.Request) error {
		if _, ok := bearerToken(r); !ok {
			return errors.New("unauthorized")
		}
		return nil
	})
	ah := authSrv.Handler()
	hit(ah, "10.0.0.1", "ai-a", "") // 未授权，不记账
	hit(ah, "10.0.0.1", "ai-a", "tok-1")
	hit(ah, "10.0.0.2", "ai-b", "tok-1")
	if got := authSrv.ActiveClients(ActiveClientWindow); got != 1 {
		t.Fatalf("同一令牌应算 1 个实例，得到 %d", got)
	}
	hit(ah, "10.0.0.3", "ai-c", "tok-2")
	if got := authSrv.ActiveClients(ActiveClientWindow); got != 2 {
		t.Fatalf("不同令牌应算 2 个实例，得到 %d", got)
	}
}
