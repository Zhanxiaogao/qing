package proxy

// R3 重写四行为的单测 。
//
// 见 SPEC/ref §14
// 而不是实现细节。最容易写错、也最容易被后续改动悄悄破坏的四条：
//
// ① 优先级 **重定向 > 替换 > 修改**；
// ② **一个请求最多一条重定向**；
// ③ **替换与修改匹配的是「重定向之后」的新 URL**，不是原始 URL；
// ④ 目录匹配（目标以 `/*` 结尾）要把**原地址的子目录**接上去 —— 文档给了一个可逐字对照的例子。
//
// 另外两条"不许坏"的边界：`Content-Length` 永远不碰（自动重算）；正则写错时**原样返回**，
// 绝不能把报文改坏。

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatalf("解析 %q: %v", s, err)
	}
	return u
}

// 文档 §18.1 的原文例子：原 https://hello.com/foo/bar/ok?abc=123 → 目标 https://world.com/new/*
// ⇒ 实际 https://world.com/new/foo/bar/ok?abc=123
func TestRedirectTarget_DocExample(t *testing.T) {
	orig := mustURL(t, "https://hello.com/foo/bar/ok?abc=123")
	got, ok := redirectTarget(orig, "https://world.com/new/*", "")
	if !ok {
		t.Fatal("目录匹配应命中")
	}
	if want := "https://world.com/new/foo/bar/ok?abc=123"; got != want {
		t.Fatalf("目录匹配结果 = %q，期望 %q（文档 §18.1 的原文例子）", got, want)
	}
}

func TestRedirectTarget_WithoutWildcardIsVerbatim(t *testing.T) {
	orig := mustURL(t, "https://hello.com/foo/bar?abc=123")
	got, ok := redirectTarget(orig, "https://world.com/exact", "")
	if !ok || got != "https://world.com/exact" {
		t.Fatalf("不以 /* 结尾应整条替换，得到 (%q,%v)", got, ok)
	}
}

func TestRedirectTarget_ExcludeURLWins(t *testing.T) {
	orig := mustURL(t, "https://hello.com/foo/bar")
	if _, ok := redirectTarget(orig, "https://world.com/*", "*hello.com/foo*"); ok {
		t.Fatal("命中 Exclude URL 时不应重定向（文档：Exclude URL 用于排除）")
	}
}

func TestRedirectTarget_RejectsBadTarget(t *testing.T) {
	orig := mustURL(t, "https://hello.com/x")
	for _, bad := range []string{"", "   ", "/only/path", "not a url"} {
		if got, ok := redirectTarget(orig, bad, ""); ok {
			t.Fatalf("目标 %q 不合法，不应产出重定向（得到 %q）", bad, got)
		}
	}
}

// 查询串的三类动作：set（存在即覆盖、不存在即新增）/ replace（局部替换）/ remove（删除）。
func TestApplyModifyQuery_NewModel(t *testing.T) {
	orig := "key=12345&foo=bar&hello=world"
	// ① set 覆盖已有参数（保持顺序）
	if got := applyModifyQuery(orig, []ModifyOp{{Scope: modScopeQuery, Action: modActSet, Key: "key", Value: "54321"}}); got != "key=54321&foo=bar&hello=world" {
		t.Fatalf("set 覆盖 = %q", got)
	}
	// ② set 新增不存在的参数
	if got := applyModifyQuery(orig, []ModifyOp{{Scope: modScopeQuery, Action: modActSet, Key: "site", Value: "cn"}}); got != orig+"&site=cn" {
		t.Fatalf("set 新增 = %q", got)
	}
	// ③ replace 按键正则 + $1 分组加前缀
	if got := applyModifyQuery(orig, []ModifyOp{{Scope: modScopeQuery, Action: modActReplace, Key: "key", Pattern: `(\w+)`, Replace: "api-$1", Regex: true}}); got != "key=api-12345&foo=bar&hello=world" {
		t.Fatalf("按键正则替换 = %q", got)
	}
	// ④ replace 留空键名时对整段查询串做替换
	if got := applyModifyQuery(orig, []ModifyOp{{Scope: modScopeQuery, Action: modActReplace, Pattern: "foo=bar", Replace: "foo=baz"}}); got != "key=12345&foo=baz&hello=world" {
		t.Fatalf("整串替换 = %q", got)
	}
	// ⑤ remove 按键无条件删
	if got := applyModifyQuery(orig, []ModifyOp{{Scope: modScopeQuery, Action: modActRemove, Key: "foo"}}); got != "key=12345&hello=world" {
		t.Fatalf("按键删 = %q", got)
	}
	// ⑥ remove 带条件值：值不匹配不删，匹配才删
	if got := applyModifyQuery(orig, []ModifyOp{{Scope: modScopeQuery, Action: modActRemove, Key: "foo", Value: "nope"}}); got != orig {
		t.Fatalf("条件值不匹配不应删 = %q", got)
	}
	if got := applyModifyQuery(orig, []ModifyOp{{Scope: modScopeQuery, Action: modActRemove, Key: "foo", Value: "bar"}}); got != "key=12345&hello=world" {
		t.Fatalf("条件值匹配应删 = %q", got)
	}
	// ⑦ 停用的操作不生效
	no := false
	if got := applyModifyQuery(orig, []ModifyOp{{Scope: modScopeQuery, Action: modActRemove, Key: "foo", Enabled: &no}}); got != orig {
		t.Fatalf("停用的操作不应生效，得到 %q", got)
	}
}

func TestApplyModifyHeaders(t *testing.T) {
	h := http.Header{}
	h.Set("X-Compat-Id", "123")
	h.Set("Authorization", "Bearer old_token")
	h.Set("Accept", "*/*")
	h.Set("Content-Length", "42")
	applyModifyHeaders(h, []ModifyOp{
		{Scope: modScopeHeader, Action: modActRemove, Key: "x-compat-id", Value: "123"},
		{Scope: modScopeHeader, Action: modActSet, Key: "X-New", Value: "1"},
		{Scope: modScopeHeader, Action: modActReplace, Key: "authorization", Pattern: `old_(\w+)`, Replace: "new_$1", Regex: true},
		{Scope: modScopeHeader, Action: modActSet, Key: "Content-Length", Value: "999"},
	})
	if h.Get("X-Compat-Id") != "" {
		t.Fatal("Remove Header 未生效")
	}
	if h.Get("X-New") != "1" {
		t.Fatal("Set Header 未生效")
	}
	if h.Get("Authorization") != "Bearer new_token" {
		t.Fatalf("Replace Header 未生效：%q", h.Get("Authorization"))
	}
	if h.Get("Content-Length") != "42" {
		t.Fatal("Content-Length 必须原样不动（文档：最终值会自动重算）")
	}
	if h.Get("Accept") != "*/*" {
		t.Fatal("无关头被改动了")
	}
}

func TestApplyModifyBody_JSONAndText(t *testing.T) {
	body := `{"data":{"user":{"isVip":false,"name":"alice"},"list":[{"status":0},{"status":1}]},"token":"abc123"}`
	// ① JSON 字段修改（布尔 + 数组通配 + 新增字段）+ 文本替换混排
	got := applyModifyBody(body, []ModifyOp{
		{Scope: modScopeBody, Action: modActJSONSet, Key: "data.user.isVip", Value: "true", ValueType: modValBool},
		{Scope: modScopeBody, Action: modActJSONSet, Key: "data.list[*].status", Value: "9", ValueType: modValNumber},
		{Scope: modScopeBody, Action: modActJSONSet, Key: "data.user.role", Value: "admin", ValueType: modValString}, // 默认 createMissing=true
		{Scope: modScopeBody, Action: modActJSONRemove, Key: "data.user.name"},
		{Scope: modScopeBody, Action: modActTextReplace, Pattern: "abc123", Replace: "zzz"},
	})
	want := `{"data":{"list":[{"status":9},{"status":9}],"user":{"isVip":true,"role":"admin"}},"token":"zzz"}`
	if got != want {
		t.Fatalf("JSON+文本混排结果 = %s\n期望 = %s", got, want)
	}

	// ② createMissing=false 时，不存在的字段跳过，已存在的字段仍会修改
	noCreate := false
	got2 := applyModifyBody(`{"a":1}`, []ModifyOp{
		{Scope: modScopeBody, Action: modActJSONSet, Key: "b", Value: "2", ValueType: modValNumber, CreateMissing: &noCreate},
		{Scope: modScopeBody, Action: modActJSONSet, Key: "a", Value: "10", ValueType: modValNumber, CreateMissing: &noCreate},
	})
	if got2 != `{"a":10}` {
		t.Fatalf("createMissing=false 行为错误：%s", got2)
	}

	// ③ 非 JSON 正文时 JSON 操作静默跳过，后续文本替换照常执行
	got3 := applyModifyBody("plain hello", []ModifyOp{
		{Scope: modScopeBody, Action: modActJSONSet, Key: "a", Value: "1", ValueType: modValNumber},
		{Scope: modScopeBody, Action: modActTextReplace, Pattern: "hello", Replace: "world"},
	})
	if got3 != "plain world" {
		t.Fatalf("非 JSON 容错错误：%q", got3)
	}
}

// 正则写错时必须**原样返回**：规则写坏就应当不生效，而不是把报文改残。
func TestReplaceText_BadRegexLeavesInputIntact(t *testing.T) {
	in := "hello world"
	if got := replaceText(in, ModifyOp{Pattern: "([", Replace: "x", Regex: true}); got != in {
		t.Fatalf("坏正则应原样返回，得到 %q", got)
	}
}

func TestApplyReplaceLine(t *testing.T) {
	f := &Flow{Method: "GET", Path: "/a?x=1", URL: "https://h/a?x=1"}
	req := httptest.NewRequest("GET", "https://h/a?x=1", nil)
	applyReplaceLine(f, req, "post", "/b?y=2")
	if req.Method != "POST" || f.Method != "POST" {
		t.Fatalf("方法未替换：req=%q f=%q", req.Method, f.Method)
	}
	if req.URL.Path != "/b" || req.URL.RawQuery != "y=2" {
		t.Fatalf("路径/查询未替换：%q ? %q", req.URL.Path, req.URL.RawQuery)
	}
	if f.Path != "/b?y=2" {
		t.Fatalf("Flow.Path 未同步：%q", f.Path)
	}
	// 空串 = 该项不替换（与"三部分各自独立"的口径一致）
	f2 := &Flow{Method: "GET", Path: "/keep"}
	req2 := httptest.NewRequest("GET", "https://h/keep", nil)
	applyReplaceLine(f2, req2, "", "")
	if req2.Method != "GET" || req2.URL.Path != "/keep" {
		t.Fatal("空值不应改动任何东西")
	}
}

// ---- 编排：优先级、条数、以及"匹配新 URL" ----

func reqFlow(f *Flow) *http.Request {
	return httptest.NewRequest(f.Method, f.URL, nil)
}

func newTestFlow() *Flow {
	return &Flow{ID: "f", Method: "GET", Scheme: "https", Host: "old.example.com",
		Path: "/api/x?key=1", URL: "https://old.example.com/api/x?key=1"}
}

func TestRewriteRequestPhase_PriorityRedirectFirstAndNewURL(t *testing.T) {
	f := newTestFlow()
	body := []byte("{}")
	req := reqFlow(f)
	s := New("127.0.0.1:0", nil)
	setRulesInMemory(s, []*Rule{
		{ID: "mod", Enabled: true, Kind: "request", Type: typeModifyRequest, URLPattern: "*",
			Mods: []ModifyOp{{Scope: modScopeQuery, Action: modActSet, Key: "m", Value: "1"}}},
		{ID: "rep", Enabled: true, Kind: "request", Type: typeReplaceRequest, URLPattern: "*",
			ReqMethod: "PUT",
			// 匹配的是**新** URL 才会生效的路径 —— 用它来证明"替换匹配重定向后的新 URL"
			ReqPath:   "/new/api/x?key=1",
			HeadersOn: boolPtr(true), HeadersValue: "X-Only: new"},
		{ID: "red", Enabled: true, Kind: "request", Type: typeRedirect, URLPattern: "*old.example.com*",
			RedirectTo: "https://new.example.com/new/*"},
	})
	n := s.rewriteRequestPhase(f, req, &body)
	if n != 3 {
		t.Fatalf("三条规则都应命中，实际 %d", n)
	}
	// 期望里带上 `&m=1`：修改阶段是**最后**跑的，它会在这条新 URL 上再加一个参数。
	// （第一版漏了这半截，于是把"重定向对了"误报成失败 —— 断言自身的期望值 bug。）
	if f.Host != "new.example.com" || f.URL != "https://new.example.com/new/api/x?key=1&m=1" {
		t.Fatalf("重定向未按目录匹配执行：host=%q url=%q", f.Host, f.URL)
	}
	if req.Host != "new.example.com" {
		t.Fatalf("默认应改写 Host 头（文档：Preserve host 默认不开），实际 %q", req.Host)
	}
	if req.Method != "PUT" {
		t.Fatalf("替换请求的方法未生效：%q", req.Method)
	}
	if req.Header.Get("X-Only") != "new" {
		t.Fatal("替换请求的头未生效（说明是在重定向**之后**才匹配的）")
	}
	if got := req.URL.RawQuery; got != "key=1&m=1" {
		t.Fatalf("修改请求未在新 URL 上执行：query=%q", got)
	}
}

func TestRewriteRequestPhase_OnlyOneRedirect(t *testing.T) {
	f := newTestFlow()
	body := []byte("x")
	req := reqFlow(f)
	s := New("127.0.0.1:0", nil)
	setRulesInMemory(s, []*Rule{
		{ID: "r1", Enabled: true, Kind: "request", Type: typeRedirect, URLPattern: "*", RedirectTo: "https://one.example.com/*"},
		{ID: "r2", Enabled: true, Kind: "request", Type: typeRedirect, URLPattern: "*", RedirectTo: "https://two.example.com/*"},
	})
	s.rewriteRequestPhase(f, req, &body)
	if f.Host != "one.example.com" {
		t.Fatalf("文档：一个请求最多一条重定向 ⇒ 应取列表顺序第一条，实际 %q", f.Host)
	}
}

func TestRewriteRequestPhase_ReplaceRulesRunInListOrder(t *testing.T) {
	f := newTestFlow()
	body := []byte("A")
	req := reqFlow(f)
	s := New("127.0.0.1:0", nil)
	setRulesInMemory(s, []*Rule{
		{ID: "a", Enabled: true, Kind: "request", Type: typeReplaceRequest, URLPattern: "*",
			BodyOn: boolPtr(true), BodyValue: "B"},
		{ID: "b", Enabled: true, Kind: "request", Type: typeReplaceRequest, URLPattern: "*",
			BodyOn: boolPtr(true), BodyValue: "C"},
	})
	s.rewriteRequestPhase(f, req, &body)
	if string(body) != "C" {
		t.Fatalf("多条替换按列表顺序执行 ⇒ 后者覆盖前者，实际 %q", string(body))
	}
}

func TestRewriteRequestPhase_PreserveHost(t *testing.T) {
	f := newTestFlow()
	body := []byte("x")
	req := reqFlow(f)
	s := New("127.0.0.1:0", nil)
	setRulesInMemory(s, []*Rule{{
		ID: "r", Enabled: true, Kind: "request", Type: typeRedirect, URLPattern: "*",
		RedirectTo: "https://new.example.com/*", PreserveHost: true,
	}})
	s.rewriteRequestPhase(f, req, &body)
	if req.Host != "old.example.com" {
		t.Fatalf("勾了 Preserve host 就应保留原 Host，实际 %q", req.Host)
	}
	if f.Host != "new.example.com" {
		t.Fatalf("但 Flow 的目标主机仍应更新，实际 %q", f.Host)
	}
}

func TestRewriteRequestPhase_BodyKindEmpty(t *testing.T) {
	f := newTestFlow()
	body := []byte("payload")
	req := reqFlow(f)
	s := New("127.0.0.1:0", nil)
	setRulesInMemory(s, []*Rule{{
		ID: "r", Enabled: true, Kind: "request", Type: typeReplaceRequest, URLPattern: "*",
		BodyOn: boolPtr(true), BodyValue: "ignored", BodyType: bodyTypeEmpty,
	}})
	s.rewriteRequestPhase(f, req, &body)
	if len(body) != 0 || f.ReqBody != "" {
		t.Fatalf("bodyType=empty 应把正文清空，实际 %q / %q", string(body), f.ReqBody)
	}
}

func TestRewriteResponsePhase_NoStatusCodeChange(t *testing.T) {
	f := newTestFlow()
	body := []byte("orig")
	resp := &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{}}
	resp.Header.Set("X-Old", "1")
	s := New("127.0.0.1:0", nil)
	setRulesInMemory(s, []*Rule{{
		ID: "m", Enabled: true, Kind: "response", Type: typeModifyResponse, URLPattern: "*",
		Mods: []ModifyOp{
			{Scope: modScopeHeader, Action: modActRemove, Key: "x-old"},
			{Scope: modScopeHeader, Action: modActSet, Key: "X-New", Value: "1"},
			{Scope: modScopeBody, Action: modActTextReplace, Pattern: "orig", Replace: "patched"},
			// 文档：修改响应**不支持**改状态码 —— 下面这条即便写了也不该生效
			{Scope: modScopeHeader, Action: modActSet, Key: "X-Status", Value: "500"},
		},
	}})
	if n := s.rewriteResponsePhase(f, resp, &body); n != 1 {
		t.Fatalf("应命中 1 条，实际 %d", n)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("修改响应不得改状态码，实际 %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Old") != "" || resp.Header.Get("X-New") != "1" {
		t.Fatal("响应头增删未按预期")
	}
	if string(body) != "patched" || f.RespBody != "patched" {
		t.Fatalf("响应正文未修改：%q / %q", string(body), f.RespBody)
	}
}

// 门控：新模式要用到正文时，必须让调用方去整读正文，否则规则静默不生效。
func TestBodyRuleGatingCoversNewTypes(t *testing.T) {
	f := newTestFlow()
	bodyOn := true
	cases := []struct {
		name   string
		rule   *Rule
		wantOn bool
	}{
		{"替换请求+启用正文", &Rule{Enabled: true, Kind: "request", Type: typeReplaceRequest, URLPattern: "*",
			BodyOn: &bodyOn, BodyValue: "x"}, true},
		{"替换请求+未启用正文", &Rule{Enabled: true, Kind: "request", Type: typeReplaceRequest, URLPattern: "*"}, false},
		{"修改请求+改正文", &Rule{Enabled: true, Kind: "request", Type: typeModifyRequest, URLPattern: "*",
			Mods: []ModifyOp{{Scope: modScopeBody, Action: modActTextReplace, Pattern: "a", Replace: "b"}}}, true},
		{"修改请求+只改头", &Rule{Enabled: true, Kind: "request", Type: typeModifyRequest, URLPattern: "*",
			Mods: []ModifyOp{{Scope: modScopeHeader, Action: modActRemove, Key: "x"}}}, false},
	}
	for _, c := range cases {
		if got := hasRequestBodyRule([]*Rule{c.rule}, f); got != c.wantOn {
			t.Fatalf("[%s] hasRequestBodyRule = %v，期望 %v", c.name, got, c.wantOn)
		}
	}
	rcases := []struct {
		name   string
		rule   *Rule
		wantOn bool
	}{
		{"修改响应+改正文", &Rule{Enabled: true, Kind: "response", Type: typeModifyResponse, URLPattern: "*",
			Mods: []ModifyOp{{Scope: modScopeBody, Action: modActJSONSet, Key: "a", Value: "1", ValueType: modValNumber}}}, true},
		{"修改响应+只改头", &Rule{Enabled: true, Kind: "response", Type: typeModifyResponse, URLPattern: "*",
			Mods: []ModifyOp{{Scope: modScopeHeader, Action: modActSet, Key: "x", Value: "1"}}}, false},
	}
	for _, c := range rcases {
		if got := hasResponseBodyRule([]*Rule{c.rule}, f); got != c.wantOn {
			t.Fatalf("[%s] hasResponseBodyRule = %v，期望 %v", c.name, got, c.wantOn)
		}
	}
}

// 旧版单目标规则（Type 为空）必须原样保留语义 —— 它带着历史配置，改坏就是静默回归。
func TestLegacySingleTargetStillWorks(t *testing.T) {
	f := newTestFlow()
	body := []byte("orig")
	req := reqFlow(f)
	s := New("127.0.0.1:0", nil)
	setRulesInMemory(s, []*Rule{{
		ID: "legacy", Enabled: true, Kind: "request", URLPattern: "*",
		Target: "header", HeaderName: "X-Legacy", Value: "1", Op: "set",
	}})
	s.applyRequestRules(f, req, &body)
	if req.Header.Get("X-Legacy") != "1" {
		t.Fatal("旧版单目标规则未生效（Type 为空的老配置路径被破坏了）")
	}
}

func TestDescribeModOp(t *testing.T) {
	got := describeModOp(ModifyOp{Scope: modScopeQuery, Action: modActSet, Key: "uid", Value: "10086"})
	if want := `设置参数 uid=10086`; got != want {
		t.Fatalf("摘要 = %q，期望 %q", got, want)
	}
}

// 修改类：`Aa`（大小写匹配）与 `.*`（正则）是两个**独立**开关 —— 中文版截图分别圈过它们
// （rewrite_09 圈 Aa 标「启用大小写匹配」、rewrite_10 圈 .* 标「启用正则表达式」；英文页把 Aa 标成
// "Regex Enabled" 是文档自己写错了）。这条测试把两者钉死。
func TestModifyOps_CaseSensitiveAndRegexAreIndependent(t *testing.T) {
	// 默认（都不勾）= 字面、忽略大小写
	if got := replaceText("Key=ABC", ModifyOp{Pattern: "key=", Replace: "k="}); got != "k=ABC" {
		t.Fatalf("默认应忽略大小写做字面替换，得到 %q", got)
	}
	// 只勾 Aa = 字面、区分大小写
	if got := replaceText("Key=ABC", ModifyOp{Pattern: "key=", Replace: "k=", CaseSensitive: true}); got != "Key=ABC" {
		t.Fatalf("勾了大小写匹配就不该命中，得到 %q", got)
	}
	// 只勾 .* = 正则、忽略大小写
	if got := replaceText("Key=ABC", ModifyOp{Pattern: `key=(\w+)`, Replace: "k=$1", Regex: true}); got != "k=ABC" {
		t.Fatalf("正则 + 忽略大小写应命中，得到 %q", got)
	}
	// 两个都勾 = 正则、区分大小写
	if got := replaceText("Key=ABC", ModifyOp{Pattern: `key=(\w+)`, Replace: "k=$1", Regex: true, CaseSensitive: true}); got != "Key=ABC" {
		t.Fatalf("两个都勾时区分大小写，不该命中，得到 %q", got)
	}
}

func TestModifyScopeEnableFlags(t *testing.T) {
	f := newTestFlow()
	req := reqFlow(f)
	body := []byte(`{"a":"old"}`)
	s := New("127.0.0.1:0", nil)
	off := false
	on := true
	setRulesInMemory(s, []*Rule{{
		ID: "mod-scope", Enabled: true, Kind: "request", Type: typeModifyRequest, URLPattern: "*",
		QueryOn: &off, HeadersOn: &on, BodyOn: &off,
		Mods: []ModifyOp{
			{Scope: modScopeQuery, Action: modActSet, Key: "q", Value: "1"},
			{Scope: modScopeHeader, Action: modActSet, Key: "X-On", Value: "yes"},
			{Scope: modScopeBody, Action: modActJSONSet, Key: "a", Value: "new", ValueType: modValString},
		},
	}})
	s.applyRequestRules(f, req, &body)
	if req.URL.Query().Get("q") != "" {
		t.Fatalf("QueryOn=false 时不应修改参数，得到 %q", req.URL.RawQuery)
	}
	if req.Header.Get("X-On") != "yes" {
		t.Fatalf("HeadersOn=true 时应修改请求头，得到 %q", req.Header.Get("X-On"))
	}
	if string(body) != `{"a":"old"}` {
		t.Fatalf("BodyOn=false 时不应修改请求体，得到 %q", string(body))
	}
	if hasRequestBodyRule(s.Rules(), f) {
		t.Fatal("BodyOn=false 时 hasRequestBodyRule 应返回 false")
	}
}

func TestModifyBody_FormActions(t *testing.T) {
	orig := "app_id=10002&ts=1797578175026&sign=abc123&" +
		"data=%7B%22authCmInfo%22%3A%7B%22brand%22%3A%22kbtc%22%7D%2C%22wayBillDatas%22%3A%5B%7B%22scan_time%22%3A%222026-12-18%2011%3A00%3A36%22%2C%22resType%22%3A1%2C%22weight%22%3A0.0%7D%5D%2C%22scan_type%22%3A%22%E5%88%B0%E4%BB%B6%22%7D&" +
		"did=07968a5d&devDetail=%7B%22brand%22%3A%22Redmi%22%2C%22dfp1_token%22%3A%22tok%22%7D&clientAgent=app-native"

	noCreate := false
	ops := []ModifyOp{
		{Scope: modScopeBody, Action: modActFormSet, Key: "app_id", Value: "20005"},
		{Scope: modScopeBody, Action: modActFormSet, Key: "extra", Value: "a b"},
		{Scope: modScopeBody, Action: modActFormReplace, Key: "clientAgent", Pattern: "native", Replace: "h5"},
		{Scope: modScopeBody, Action: modActFormRemove, Key: "ts"},
		{Scope: modScopeBody, Action: modActFormJSONSet, Field: "data", Key: "authCmInfo.brand", Value: "zto", ValueType: modValString},
		{Scope: modScopeBody, Action: modActFormJSONSet, Field: "data", Key: "wayBillDatas[*].resType", Value: "9", ValueType: modValNumber},
		{Scope: modScopeBody, Action: modActFormJSONSet, Field: "data", Key: "not_exists", Value: "1", ValueType: modValString, CreateMissing: &noCreate},
		{Scope: modScopeBody, Action: modActFormJSONRemove, Field: "devDetail", Key: "dfp1_token"},
	}

	got := applyModifyBody(orig, ops)
	segs := parseRawFormSegments(got)
	byKey := map[string]rawFormSeg{}
	for _, seg := range segs {
		byKey[seg.decKey] = seg
	}
	if _, ok := byKey["ts"]; ok {
		t.Fatalf("ts 应已被删除: %s", got)
	}
	if byKey["app_id"].decVal != "20005" {
		t.Fatalf("app_id = %q", byKey["app_id"].decVal)
	}
	if byKey["extra"].rawVal != "a%20b" {
		t.Fatalf("extra 应采用 %%20 编码，实际 %q", byKey["extra"].rawVal)
	}
	if byKey["clientAgent"].decVal != "app-h5" {
		t.Fatalf("clientAgent = %q", byKey["clientAgent"].decVal)
	}
	if byKey["did"].rawVal != "07968a5d" {
		t.Fatalf("未修改字段 did 不应变化: %q", byKey["did"].rawVal)
	}
	// data 原本不含 + 而含 %20，回写时应保留 %20 编码风格
	if !strings.Contains(byKey["data"].rawVal, "2026-12-18%2011%3A00%3A36") {
		t.Fatalf("data 回写未保留 %%20 编码风格: %s", byKey["data"].rawVal)
	}
	if !strings.Contains(byKey["data"].decVal, `"brand":"zto"`) || !strings.Contains(byKey["data"].decVal, `"resType":9`) {
		t.Fatalf("data JSON 修改未生效: %s", byKey["data"].decVal)
	}
	if strings.Contains(byKey["data"].decVal, `"not_exists"`) {
		t.Fatalf("CreateMissing=false 不应新增字段: %s", byKey["data"].decVal)
	}
	if strings.Contains(byKey["devDetail"].decVal, "dfp1_token") {
		t.Fatalf("devDetail.dfp1_token 应已被删除: %s", byKey["devDetail"].decVal)
	}
}
