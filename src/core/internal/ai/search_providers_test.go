package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 用假端点验证三家官方搜索源的「请求形状 + 响应解析」（本机无 Key，形状按官方文档）。
func TestProviderSearchShapes(t *testing.T) {
	type probe struct {
		method string
		path   string
		header map[string]string
		query  map[string]string
		body   map[string]any
	}
	var got probe

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = probe{method: r.Method, path: r.URL.Path, header: map[string]string{}, query: map[string]string{}}
		for k := range r.URL.Query() {
			got.query[k] = r.URL.Query().Get(k)
		}
		for _, k := range []string{"X-Subscription-Token", "x-api-key", "Content-Type"} {
			got.header[k] = r.Header.Get(k)
		}
		raw, _ := io.ReadAll(r.Body)
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &got.body)
		}
		body := `{"results":[{"title":"T1","url":"https://a/1","content":"S1","text":"S1"}]}`
		if strings.Contains(r.URL.Path, "brave") {
			body = `{"web":{"results":[{"title":"T1","url":"https://a/1","description":"S1"}]}}`
		}
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	c := srv.Client()

	// Exa：POST + x-api-key
	hits, err := ProviderSearch(context.Background(), c, "exa", "k1", "q", 3, srv.URL+"/exa")
	if err != nil {
		t.Fatalf("exa: %v", err)
	}
	if got.method != http.MethodPost || got.header["x-api-key"] != "k1" {
		t.Fatalf("exa 请求不对: %+v", got)
	}
	if got.body["query"] != "q" || len(hits) != 1 || hits[0].snippet != "S1" {
		t.Fatalf("exa 解析不对: %+v %+v", got.body, hits)
	}

	// Tavily：POST JSON，key 在 body
	if _, err := ProviderSearch(context.Background(), c, "tavily", "k2", "q", 3, srv.URL+"/tavily"); err != nil {
		t.Fatalf("tavily: %v", err)
	}
	if got.body["api_key"] != "k2" || got.body["query"] != "q" {
		t.Fatalf("tavily 请求不对: %+v", got.body)
	}

	// Brave：GET + X-Subscription-Token + q/count 查询串
	hits3, err := ProviderSearch(context.Background(), c, "brave", "k3", "hello world", 5, srv.URL+"/brave")
	if err != nil {
		t.Fatalf("brave: %v", err)
	}
	if got.method != http.MethodGet || got.header["X-Subscription-Token"] != "k3" {
		t.Fatalf("brave 请求不对: %+v", got)
	}
	if got.query["q"] != "hello world" || got.query["count"] != "5" {
		t.Fatalf("brave 查询串不对: %+v", got.query)
	}
	if len(hits3) != 1 || hits3[0].snippet != "S1" {
		t.Fatalf("brave 解析不对: %+v", hits3)
	}
}

func TestProviderSearchGuards(t *testing.T) {
	c := &http.Client{}
	if _, err := ProviderSearch(context.Background(), c, "nope", "k", "q", 3, ""); err == nil {
		t.Fatal("未知 provider 应报错")
	}
	if _, err := ProviderSearch(context.Background(), c, "tavily", "  ", "q", 3, ""); err == nil {
		t.Fatal("缺 Key 应报错")
	}
	if !ValidSearchProvider("tavily") || ValidSearchProvider("google") {
		t.Fatal("ValidSearchProvider 不对")
	}
	if len(SearchProviderIDs()) < 3 {
		t.Fatalf("支持的搜索源太少: %v", SearchProviderIDs())
	}
}

// 429 ⇒ RateLimitedError（上层据此换一家），Retry-After 解析正确。
func TestProviderRateLimited(t *testing.T) {
	for _, p := range []struct{ id, path string }{{"exa", "/exa"}, {"tavily", "/t"}, {"brave", "/brave"}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		_, err := ProviderSearch(context.Background(), srv.Client(), p.id, "k", "q", 3, srv.URL+p.path)
		srv.Close()
		var rl *RateLimitedError
		if !errors.As(err, &rl) {
			t.Fatalf("%s: 应返回 RateLimitedError，得到 %v", p.id, err)
		}
		if rl.RetryAfter.Seconds() != 7 {
			t.Fatalf("%s: Retry-After 解析不对: %v", p.id, rl.RetryAfter)
		}
	}
	// 缺 Retry-After ⇒ 60s
	resp := &http.Response{Header: http.Header{}}
	if d := retryAfter(resp); d.Seconds() != 60 {
		t.Fatalf("默认冷却应为 60s，得到 %v", d)
	}
}

// web_search 配了 provider+Key 时优先走官方 API。
func TestWebSearchPrefersProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"results":[{"title":"官方结果","url":"https://x/1","content":"来自 API"}]}`)
	}))
	defer srv.Close()
	tools := WebTools(srv.URL+"/search", "exa", "fake-key")
	var search Tool
	for _, x := range tools {
		if x.Name == "web_search" {
			search = x
		}
	}
	if search.Name == "" {
		t.Fatal("没有 web_search 工具")
	}
	out, err := search.Run(context.Background(), json.RawMessage(`{"query":"hello"}`))
	if err != nil {
		t.Fatalf("web_search: %v", err)
	}
	if !strings.Contains(out, "官方结果") || !strings.Contains(out, "来源 exa") {
		t.Fatalf("未走官方 API: %q", out)
	}
}
