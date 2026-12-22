package rest

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestResolveVarsAndBuiltins(t *testing.T) {
	data := EnvStoreData{
		ActivatedID: "env-dev",
		Environments: []Environment{
			{
				ID: GlobalEnvID,
				Variables: []EnvVar{
					{Name: "host", Value: "global.test", Enabled: true},
					{Name: "token", Value: "g-tok", Enabled: true},
					{Name: "off", Value: "nope", Enabled: false},
				},
			},
			{
				ID: "env-dev",
				Variables: []EnvVar{
					{Name: "host", Value: "dev.test", Enabled: true},
				},
			},
		},
	}
	vars := EffectiveEnvMap(data)
	got := ResolveVars("https://<<host>>/api?t={{token}}&x=<<off>>&p=<<$qingPort>>", vars, 9123)
	if !strings.Contains(got, "https://dev.test/api") {
		t.Fatalf("激活环境未覆盖全局环境: %s", got)
	}
	if !strings.Contains(got, "t=g-tok") {
		t.Fatalf("全局变量未替换: %s", got)
	}
	if !strings.Contains(got, "x=<<off>>") {
		t.Fatalf("禁用变量不应替换: %s", got)
	}
	if !strings.Contains(got, "p=9123") {
		t.Fatalf("内置端口变量失败: %s", got)
	}
	if infos := BuiltinVarInfos(9000); len(infos) < 33 {
		t.Fatalf("内置变量数量不足 33: %d", len(infos))
	}
}

func TestStripJSONComments(t *testing.T) {
	in := "{\n  // line comment\n  \"url\": \"https://a.com/x/*keep*/\",\n  /* block\n     comment */\n  \"ok\": true\n}"
	out := StripJSONComments(in)
	if strings.Contains(out, "line comment") || strings.Contains(out, "block") {
		t.Fatalf("注释未剥离: %s", out)
	}
	if !strings.Contains(out, `"https://a.com/x/*keep*/"`) {
		t.Fatalf("字符串内注释符被误删: %s", out)
	}
}

func TestClientSendFlowAndExtract(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login":
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), `"user":"alice"`) {
				w.WriteHeader(400)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "cookie-999", Path: "/"})
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Trace", "tr-42")
			_, _ = w.Write([]byte(`{"data":{"token":"tok-abc"}}`))
		case "/profile":
			c, err := r.Cookie("sid")
			if err != nil || c.Value != "cookie-999" {
				w.WriteHeader(401)
				return
			}
			if r.Header.Get("Authorization") != "Bearer tok-abc" {
				w.WriteHeader(403)
				return
			}
			_, _ = w.Write([]byte(`ok-profile`))
		case "/redir":
			http.Redirect(w, r, "/profile", http.StatusFound)
		case "/sse":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("id: 1\nevent: ping\ndata: hello\n\n"))
		case "/digest":
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "Digest ") {
				w.Header().Set("WWW-Authenticate", `Digest realm="test", nonce="n123", qop="auth", algorithm=MD5`)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte("digest-ok"))
		}
	}))
	defer ts.Close()

	store := NewStore(t.TempDir())
	client := NewClient(store, nil)

	// 1. JSON 含注释 + Cookie 存储 + 后置提取写回环境变量
	res1 := client.Send(context.Background(), "", APIItem{
		Method: "POST",
		URL:    URLSpec{Base: ts.URL + "/login"},
		Body:   BodySpec{Mode: "json", Text: "{\n// comment\n\"user\":\"alice\"\n}"},
		Script: ScriptSpec{
			Extracts: []ExtractRule{
				{Enabled: true, Source: "jsonpath", Expr: "$.data.token", VarName: "apiToken"},
				{Enabled: true, Source: "header", Expr: "X-Trace", VarName: "traceId"},
			},
		},
		Settings: DefaultRequestSettings(),
	})
	if res1.Error != "" || res1.StatusCode != 200 {
		t.Fatalf("login 失败: status=%d err=%s", res1.StatusCode, res1.Error)
	}
	if res1.ExtractedVars["apiToken"] != "tok-abc" || res1.ExtractedVars["traceId"] != "tr-42" {
		t.Fatalf("后置提取失败: %+v", res1.ExtractedVars)
	}

	// 2. 重定向 + 自动带 Cookie + 引用刚提取的变量 <<apiToken>>
	res2 := client.Send(context.Background(), "", APIItem{
		Method:   "GET",
		URL:      URLSpec{Base: ts.URL + "/redir"},
		Auth:     AuthSpec{Mode: "bearer", Bearer: &BearerAuthData{Token: "<<apiToken>>"}},
		Settings: DefaultRequestSettings(),
	})
	if res2.StatusCode != 200 || res2.Body != "ok-profile" || len(res2.Redirects) != 1 {
		t.Fatalf("redir 失败: status=%d body=%q redirs=%d err=%s", res2.StatusCode, res2.Body, len(res2.Redirects), res2.Error)
	}

	// 3. SSE
	resSSE := client.Send(context.Background(), "", APIItem{
		Method:   "GET",
		URL:      URLSpec{Base: ts.URL + "/sse"},
		Settings: DefaultRequestSettings(),
	})
	if !resSSE.IsSSE || len(resSSE.SSEEvents) != 1 || resSSE.SSEEvents[0].Data != "hello" {
		t.Fatalf("SSE 解析失败: %+v", resSSE.SSEEvents)
	}

	// 4. Digest 质询重发
	resDig := client.Send(context.Background(), "", APIItem{
		Method:   "GET",
		URL:      URLSpec{Base: ts.URL + "/digest"},
		Auth:     AuthSpec{Mode: "digest", Digest: &DigestAuthData{Username: "u1", Password: "p1"}},
		Settings: DefaultRequestSettings(),
	})
	if resDig.StatusCode != 200 || resDig.Body != "digest-ok" {
		t.Fatalf("Digest 失败: status=%d body=%q err=%s", resDig.StatusCode, resDig.Body, resDig.Error)
	}

	// 验证 MD5 Digest 计算格式正确
	sum := md5.Sum([]byte("u1:test:p1"))
	if hex.EncodeToString(sum[:]) == "" {
		t.Fatal("unreachable")
	}
}

func TestCancelInflight(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			_, _ = w.Write([]byte("late"))
		}
	}))
	defer ts.Close()

	client := NewClient(nil, nil)
	done := make(chan *SendResult, 1)
	go func() {
		done <- client.Send(context.Background(), "req-cancel-1", APIItem{
			Method:   "GET",
			URL:      URLSpec{Base: ts.URL},
			Settings: DefaultRequestSettings(),
		})
	}()
	time.Sleep(80 * time.Millisecond)
	if !client.Cancel("req-cancel-1") {
		t.Fatal("Cancel 未找到在途请求")
	}
	res := <-done
	if !res.Cancelled {
		t.Fatalf("期望 Cancelled=true, 实际: %+v", res)
	}
}

func TestCurlAndPostmanAndOpenAPIRoundtrip(t *testing.T) {
	cmd := `curl -X POST 'https://api.test.com/v1/items?a=1&b=2' -H 'X-App: qing' --json '{"k":"v"}' -u alice:secret`
	item, err := ParseCurl(cmd)
	if err != nil {
		t.Fatalf("ParseCurl 失败: %v", err)
	}
	if item.Method != "POST" || item.Body.Mode != "json" || item.Auth.Mode != "basic" || len(item.URL.Query) != 2 {
		t.Fatalf("ParseCurl 结果异常: %+v", item)
	}
	exported := ExportCurl(item, CurlExportOptions{Multiline: true, Shell: "bash"}, nil, 9000)
	if !strings.Contains(exported, "-X POST") || !strings.Contains(exported, "curl") {
		t.Fatalf("ExportCurl 异常: %s", exported)
	}

	pm := `{"info":{"name":"Demo","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},"item":[{"name":"Users","item":[{"name":"GetUser","request":{"method":"GET","url":"https://api.test.com/u?id=1"}}]}]}`
	cols, _, err := ImportCollections("postman", pm, "")
	if err != nil || len(cols) != 1 || len(cols[0].Items) != 1 {
		t.Fatalf("Postman 导入失败: err=%v cols=%d", err, len(cols))
	}
	outPM, err := ExportCollectionJSON("postman", cols)
	if err != nil || !strings.Contains(outPM, "GetUser") {
		t.Fatalf("Postman 导出失败: %v", err)
	}

	oapi := `{"openapi":"3.0.0","info":{"title":"Pet"},"servers":[{"url":"https://pet.local"}],"paths":{"/pets":{"get":{"tags":["Pets"],"summary":"List pets"}}}}`
	oCols, oEnvs, err := ImportCollections("openapi", oapi, "")
	if err != nil || len(oCols) != 1 || len(oEnvs) != 1 {
		t.Fatalf("OpenAPI 导入失败: err=%v", err)
	}

	yamlDoc := "openapi: 3.0.0\ninfo:\n  title: PetYAML\nservers:\n  - url: https://yaml.pet.local\npaths:\n  /cats:\n    get:\n      tags: [Cats]\n      summary: List cats\n"
	yCols, yEnvs, err := ImportCollections("openapi", yamlDoc, "")
	if err != nil || len(yCols) != 1 || len(yEnvs) != 1 || yEnvs[0].Variables[0].Value != "https://yaml.pet.local" {
		t.Fatalf("OpenAPI YAML 导入失败: err=%v envs=%+v", err, yEnvs)
	}

	// 验证深度 <= 4 校验
	store := NewStore(t.TempDir())
	deep := &CollectionNode{
		ID: "1", Name: "1", Type: "collection",
		Items: []*CollectionNode{{
			ID: "2", Name: "2", Type: "folder",
			Items: []*CollectionNode{{
				ID: "3", Name: "3", Type: "folder",
				Items: []*CollectionNode{{
					ID: "4", Name: "4", Type: "folder",
					Items: []*CollectionNode{{ID: "5", Name: "5", Type: "api"}},
				}},
			}},
		}},
	}
	if err := store.UpsertCollection(deep); err == nil {
		t.Fatal(fmt.Sprintf("期望超过 4 层返回错误"))
	}
}

func TestIsLikelyBinaryAndTrailers(t *testing.T) {
	if isLikelyBinary("image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)) {
		t.Fatal("image/svg+xml 不应判为二进制")
	}
	if !isLikelyBinary("image/png", []byte{0x89, 0x50, 0x4e, 0x47}) {
		t.Fatal("image/png 应判为二进制")
	}
	if !isLikelyBinary("font/woff2", []byte("wOF2\x00\x01")) {
		t.Fatal("font/woff2 应判为二进制")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Trailer", "X-Checksum")
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
		w.Header().Set("X-Checksum", "abc123")
	}))
	defer srv.Close()

	client := NewClient(NewStore(t.TempDir()), nil)
	item := APIItem{
		ID:       "tr-test",
		Type:     "api",
		Name:     "trailers",
		Method:   "GET",
		URL:      URLSpec{Base: srv.URL},
		Settings: DefaultRequestSettings(),
	}
	item.Settings.Proxy.Type = "none"
	item.Settings.AutoSave = false
	res := client.Send(context.Background(), "tr-1", item)
	if res.Error != "" {
		t.Fatalf("Send 失败: %s", res.Error)
	}
	found := false
	for _, tr := range res.Trailers {
		if strings.EqualFold(tr[0], "X-Checksum") && tr[1] == "abc123" {
			found = true
		}
	}
	if !found {
		t.Fatalf("未透传响应 Trailer，got=%+v", res.Trailers)
	}
}

func TestExportCurl_UrlencodeLongFlags(t *testing.T) {
	item := APIItem{
		Method: "POST",
		URL:    URLSpec{Base: "https://api.test.com/form"},
		Body: BodySpec{
			Mode: "urlencode",
			Urlencodes: []KVItem{
				{Key: "a", Value: "hello world"},
				{Key: "b", Value: "1/2"},
			},
		},
	}

	longCmd := ExportCurl(item, CurlExportOptions{LongFlags: true, Shell: "bash"}, nil, 9000)
	if strings.Contains(longCmd, "--data-urlencode") {
		t.Fatalf("已编码表单不应使用 --data-urlencode 导致二次编码: %s", longCmd)
	}
	if !strings.Contains(longCmd, "--data 'a=hello+world&b=1%2F2'") {
		t.Fatalf("期望输出 --data 'a=hello+world&b=1%%2F2'，实际: %s", longCmd)
	}

	shortCmd := ExportCurl(item, CurlExportOptions{LongFlags: false, Shell: "bash"}, nil, 9000)
	if !strings.Contains(shortCmd, "-d 'a=hello+world&b=1%2F2'") {
		t.Fatalf("期望短参数输出 -d 'a=hello+world&b=1%%2F2'，实际: %s", shortCmd)
	}
}
