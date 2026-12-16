package proxy

// 全量搜索（/api/flows/search 的内核实现）单测， 。
//
// 覆盖点（对应本轮定板）：
// ① 各字段取值正确（含 reqType/respType/highlight 中文标签/interceptor 标签去重/server 双候选）；
// ② 六种算子 + 大小写敏感 + 取反；
// ③ 搜到「更旧的、未加载的」会话（造 >600 条）；
// ④ 缓存复用且有界（超预算清空而非无限增长）；
// ⑤ 命中上限 / 时间预算触发 Truncated。

import (
	"fmt"
	"strings"
	"testing"
)

// pubSearchFlow 造一条字段齐全的会话并入库（走真实 publish，与线上同源）。
func pubSearchFlow(s *Server, f *Flow) {
	if f.ID == "" {
		f.ID = s.nextID()
	}
	s.publish(f)
}

func searchIDs(s *Server, q SearchQuery) []string {
	return s.SearchFlows(q).IDs
}

func hasID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// ---- ① 各字段取值 ----

func TestSearchFlows_FieldValues(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := &Flow{
		ID:              "F1",
		Method:          "POST",
		Scheme:          "https",
		Host:            "api.example.com",
		Path:            "/v1/login",
		URL:             "https://api.example.com/v1/login",
		StatusCode:      401,
		RespContentType: "application/json",
		ReqHeaders:      [][2]string{{"Content-Type", "application/x-www-form-urlencoded"}, {"X-Token", "ABC123"}},
		RespHeaders:     [][2]string{{"Set-Cookie", "sid=z"}},
		ReqBody:         "user=alice&pass=SECRETvalue",
		RespBody:        `{"ok":false,"msg":"bad"}`,
		Highlight:       HighlightRed,
		Interceptors:    []string{"rewrite", "mapLocal", "gate"},
		Remark:          "登录失败",
		Notes:           []string{"响应体超过记录上限未保存"},
		Error:           "EOF",
		ServerIP:        "10.0.0.5",
		ServerPort:      443,
		ClientIP:        "127.0.0.1",
		ClientPort:      5555,
	}
	pubSearchFlow(s, f)

	cases := []struct {
		name   string
		field  string
		op     string
		q      string
		cs     bool
		negate bool
		want   bool
	}{
		{"url 子串", "url", "contains", "/v1/login", false, false, true},
		{"host 子串", "host", "contains", "API.EXAMPLE", false, false, true},
		{"method 大小写不敏感", "method", "eq", "post", false, false, true},
		{"status 十进制", "status", "eq", "401", false, false, true},
		{"reqType=请求头 content-type", "reqType", "eq", "application/x-www-form-urlencoded", false, false, true},
		{"respType=RespContentType", "respType", "eq", "application/json", false, false, true},
		{"reqHeader 拼 Name: Value", "reqHeader", "contains", "X-Token: ABC123", false, false, true},
		{"respHeader 拼 Name: Value", "respHeader", "contains", "Set-Cookie: sid=z", false, false, true},
		{"reqBody 命中（默认不敏感）", "reqBody", "contains", "secretVALUE", false, false, true},
		{"reqBody 大小写敏感不命中", "reqBody", "contains", "secretVALUE", true, false, false},
		{"respBody 命中", "respBody", "contains", "msg\":\"bad", false, false, true},
		{"highlight 中文标签（红）", "highlight", "eq", "红色", false, false, true},
		{"highlight 无高亮不命中", "highlight", "eq", "无", false, false, false},
		{"interceptor 去重（重写）", "interceptor", "eq", "重写", false, false, true},
		{"interceptor 网关", "interceptor", "eq", "网关", false, false, true},
		{"interceptor 断点不命中", "interceptor", "eq", "断点", false, false, false},
		{"remark 备注", "remark", "eq", "登录失败", false, false, true},
		{"console=Notes", "console", "contains", "超过记录上限", false, false, true},
		{"console=Error", "console", "eq", "EOF", false, false, true},
		{"server 纯 IP", "server", "eq", "10.0.0.5", false, false, true},
		{"server IP:端口（双候选）", "server", "eq", "10.0.0.5:443", false, false, true},
		{"client 纯 IP", "client", "eq", "127.0.0.1", false, false, true},
		{"client IP:端口（双候选）", "client", "eq", "127.0.0.1:5555", false, false, true},
		{"all 含响应体", "all", "contains", "bad", false, false, true},
		// ：`all` 此前**不含任何 header** ⇒ 这两条曾经必红。
		{"all 命中请求头", "all", "contains", "X-Token: ABC123", false, false, true},
		{"all 命中响应头", "all", "contains", "Set-Cookie: sid=z", false, false, true},
		{"all 含 url", "all", "contains", "api.example.com", false, false, true},
		{"未知字段退化为 all", "nope", "contains", "api.example.com", false, false, true},
		{"negate 返回不匹配", "reqBody", "contains", "绝不出现的串", false, true, true},
	}
	for _, c := range cases {
		got := hasID(searchIDs(s, SearchQuery{
			Q: c.q, Fields: []string{c.field}, Op: c.op, CaseSensitive: c.cs, Negate: c.negate,
		}), "F1")
		if got != c.want {
			t.Errorf("%s：field=%s op=%s q=%q cs=%v negate=%v → 命中=%v，want %v",
				c.name, c.field, c.op, c.q, c.cs, c.negate, got, c.want)
		}
	}

	// 空字段列表 = all
	if !hasID(searchIDs(s, SearchQuery{Q: "api.example.com"}), "F1") {
		t.Error("空 Fields 应退化为 all 并命中")
	}
}

// ---- ② 六种算子 + cs + negate + 坏正则 ----

func TestSearchFlows_Operators(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	pubSearchFlow(s, &Flow{ID: "OP", Method: "GET", Host: "api.example.com", URL: "https://api.example.com/v1", ReqBody: "Hello World"})

	body := func(q, op string, cs bool) bool {
		return hasID(searchIDs(s, SearchQuery{Q: q, Fields: []string{"reqBody"}, Op: op, CaseSensitive: cs}), "OP")
	}
	cases := []struct {
		q    string
		op   string
		cs   bool
		want bool
	}{
		{"hello", "contains", false, true},
		{"hello", "contains", true, false},
		{"Hello World", "eq", false, true},
		{"hello world", "eq", false, true},
		{"Hello", "eq", false, false},
		{"Hello", "startsWith", false, true},
		{"World", "endsWith", false, true},
		{"World", "startsWith", false, false},
		{"Hello*", "wildcard", false, true},
		{"*World", "wildcard", false, true},
		{"H?llo World", "wildcard", false, true},
		{"Hello", "wildcard", false, false}, // 整串锚定：无 * 时要求完全相等
		{"^Hel+o", "regex", false, true},
		{"world$", "regex", false, true},
		{"^xyz", "regex", false, false},
		{"(", "regex", false, false}, // 坏正则 = 无命中，不 panic
	}
	for _, c := range cases {
		if got := body(c.q, c.op, c.cs); got != c.want {
			t.Errorf("op=%s q=%q cs=%v → %v，want %v", c.op, c.q, c.cs, got, c.want)
		}
	}
}

// ---- ③ 命中「更旧的、未加载的」会话 ----

func TestSearchFlows_FindsOldestFlowBody(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	const total = 700 // > 前端首屏会加载的条数，证明搜的是**全量**而非已加载列表
	oldestID := ""
	for i := 0; i < total; i++ {
		id := fmt.Sprintf("old-%03d", i)
		if i == 0 {
			oldestID = id
		}
		body := fmt.Sprintf("item-%03d body", i)
		if i == 0 {
			body = "unique marker OLDMARK in oldest body"
		}
		pubSearchFlow(s, &Flow{ID: id, Method: "POST", Host: "svc.test", URL: "https://svc.test/x", ReqBody: body})
	}
	ids := searchIDs(s, SearchQuery{Q: "oldmark", Fields: []string{"reqBody"}})
	if len(ids) != 1 || ids[0] != oldestID {
		t.Fatalf("应只命中最旧那条 %q，实际 %v", oldestID, ids)
	}
}

// ---- ④ 缓存：复用且有界 ----

func TestSearchFlows_CacheReuseAndBounded(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	pubSearchFlow(s, &Flow{ID: "C1", Host: "c.test", URL: "https://c.test/", ReqBody: "CacheMeBody", RespBody: "RespCache"})

	q := SearchQuery{Q: "cachemebody", Fields: []string{"reqBody"}}
	if !hasID(s.SearchFlows(q).IDs, "C1") {
		t.Fatal("首次搜索应命中")
	}
	if s.searchCacheBytes <= 0 || len(s.searchCache) == 0 {
		t.Fatalf("不敏感查询应已建缓存：bytes=%d entries=%d", s.searchCacheBytes, len(s.searchCache))
	}
	// 第二次搜索仍命中（缓存复用路径）
	if !hasID(s.SearchFlows(q).IDs, "C1") {
		t.Fatal("第二次搜索应命中（走缓存）")
	}

	// 大小写敏感查询**不建缓存**（就地计算）
	before := len(s.searchCache)
	if !hasID(s.SearchFlows(SearchQuery{Q: "CacheMeBody", Fields: []string{"reqBody"}, CaseSensitive: true}).IDs, "C1") {
		t.Fatal("大小写敏感查询应命中")
	}
	if len(s.searchCache) != before {
		t.Errorf("大小写敏感查询不应改动缓存：before=%d after=%d", before, len(s.searchCache))
	}

	// 超预算 → 整体清空而非无限增长
	old := searchCacheBudget
	searchCacheBudget = 300
	defer func() { searchCacheBudget = old }()
	s.Clear()
	for i := 0; i < 20; i++ {
		pubSearchFlow(s, &Flow{
			ID:      fmt.Sprintf("big-%02d", i),
			Host:    "big.test",
			URL:     "https://big.test/",
			ReqBody: strings.Repeat("A", 400),
		})
	}
	s.SearchFlows(SearchQuery{Q: "a", Fields: []string{"reqBody"}})
	// 每条缓存 ≈ 400B > 预算 300B ⇒ 每次写入前都会清空，最终只留最后一条左右。
	if len(s.searchCache) > 2 {
		t.Errorf("超预算应整体清空：缓存条目=%d（应为 0/1 量级）", len(s.searchCache))
	}
	if s.searchCacheBytes > searchCacheBudget+1024 {
		t.Errorf("缓存字节应保持在预算附近：bytes=%d budget=%d", s.searchCacheBytes, searchCacheBudget)
	}
}

// ---- ⑤ 上限 / 预算触发 Truncated ----

func TestSearchFlows_LimitTruncates(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	for i := 0; i < 5; i++ {
		pubSearchFlow(s, &Flow{ID: fmt.Sprintf("L%d", i), Host: "lim.test", URL: "https://lim.test/"})
	}
	res := s.SearchFlows(SearchQuery{Q: "lim.test", Fields: []string{"host"}, Limit: 2})
	if len(res.IDs) != 2 || !res.Truncated {
		t.Fatalf("limit=2 应命中 2 条并 Truncated：ids=%v truncated=%v", res.IDs, res.Truncated)
	}
	// 新→旧：应拿到最新的两条
	if !hasID(res.IDs, "L4") || !hasID(res.IDs, "L3") {
		t.Errorf("新→旧应命中最新两条，实际 %v", res.IDs)
	}
}

func TestSearchFlows_BudgetTruncates(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	const total = 3000
	body := strings.Repeat("x", 12*1024) // 每条 12KB：保证扫描耗时远超 1ms 预算
	for i := 0; i < total; i++ {
		pubSearchFlow(s, &Flow{ID: fmt.Sprintf("B%04d", i), Host: "bud.test", URL: "https://bud.test/", ReqBody: body})
	}
	res := s.SearchFlows(SearchQuery{Q: "不存在的串", Fields: []string{"reqBody"}, BudgetMs: 1})
	if !res.Truncated {
		t.Fatalf("预算 1ms 应触发 Truncated（scanned=%d/%d）", res.Scanned, total)
	}
	if res.Scanned >= total {
		t.Errorf("Truncated 时 scanned(%d) 应 < 总条数(%d)", res.Scanned, total)
	}
}

// ---- ⑥ 「全部(all)」字段补全 / note 别名 / Header 无空格 / 缓存头指纹 / 64KB-512KB 盲区 / 深度搜索 ----

func TestSearchFlows_AllFieldsCompleteAndHeaderFormats(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	pubSearchFlow(s, &Flow{
		ID:              "full-1",
		Method:          "POST",
		URL:             "https://all.test/v1/order",
		Host:            "all.test",
		StatusCode:      201,
		ReqHeaders:      [][2]string{{"Content-Type", "application/vnd.custom+json"}, {"X-Req-Trace", "trace-abc-999"}},
		RespHeaders:     [][2]string{{"X-Resp-Server", "edge-hk-02"}},
		RespContentType: "application/json",
		ReqBody:         `{"req":"hello"}`,
		RespBody:        `{"resp":"world"}`,
		ServerIP:        "10.20.30.40",
		ServerPort:      8443,
		ClientIP:        "192.168.1.88",
		ClientPort:      54321,
		Highlight:       "red",
		Interceptors:    []string{"rewrite"},
		Remark:          "关键订单备注",
		Notes:           []string{"控制台提示信息"},
		Error:           "upstream timeout warn",
	})
	pubSearchFlow(s, &Flow{
		ID:         "plain-2",
		Method:     "GET",
		URL:        "https://plain.test/ping",
		Host:       "plain.test",
		StatusCode: 200,
	})

	cases := []struct {
		name string
		q    SearchQuery
		want []string
	}{
		{"all 命中请求头", SearchQuery{Q: "trace-abc-999", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中响应头", SearchQuery{Q: "edge-hk-02", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中无空格请求头", SearchQuery{Q: "x-req-trace:trace-abc-999", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中带空格响应头", SearchQuery{Q: "x-resp-server: edge-hk-02", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中请求类型", SearchQuery{Q: "vnd.custom+json", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中服务器地址", SearchQuery{Q: "10.20.30.40:8443", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中客户端地址", SearchQuery{Q: "192.168.1.88", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中高亮标签", SearchQuery{Q: "红色", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中拦截器标签", SearchQuery{Q: "重写", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中备注", SearchQuery{Q: "关键订单备注", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中控制台 Notes", SearchQuery{Q: "控制台提示信息", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 命中控制台 Error", SearchQuery{Q: "upstream timeout", Fields: []string{"all"}}, []string{"full-1"}},
		{"all 搜「无」不误命中未高亮会话", SearchQuery{Q: "无", Fields: []string{"all"}}, nil},
		{"note 别名与 remark 同口径", SearchQuery{Q: "关键订单备注", Fields: []string{"note"}}, []string{"full-1"}},
		{"reqHeader 支持无空格 Name:Value", SearchQuery{Q: "x-req-trace:trace-abc-999", Fields: []string{"reqHeader"}}, []string{"full-1"}},
	}
	for _, tc := range cases {
		res := s.SearchFlows(tc.q)
		if len(res.IDs) != len(tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, res.IDs, tc.want)
			continue
		}
		for _, id := range tc.want {
			if !hasID(res.IDs, id) {
				t.Errorf("%s: missing %q in %v", tc.name, id, res.IDs)
			}
		}
	}
}

func TestSearchFlows_HeaderMutationInvalidatesCache(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := &Flow{
		ID:          "hdr-mut",
		URL:         "https://mut.test/",
		Host:        "mut.test",
		RespHeaders: [][2]string{{"X-Tag", "before"}},
	}
	pubSearchFlow(s, f)
	if res := s.SearchFlows(SearchQuery{Q: "before", Fields: []string{"all"}}); !hasID(res.IDs, "hdr-mut") {
		t.Fatalf("改写前应命中 before，实际 %v", res.IDs)
	}
	// 原地同条数改写响应头值：指纹必须识别并刷新缓存
	s.mu.Lock()
	f.RespHeaders[0][1] = "after-rewrite"
	s.mu.Unlock()
	if res := s.SearchFlows(SearchQuery{Q: "after-rewrite", Fields: []string{"all"}}); !hasID(res.IDs, "hdr-mut") {
		t.Fatalf("同条数改写头值后应命中 after-rewrite，实际 %v", res.IDs)
	}
	if res := s.SearchFlows(SearchQuery{Q: "before", Fields: []string{"all"}}); hasID(res.IDs, "hdr-mut") {
		t.Fatalf("同条数改写头值后不应再命中旧值 before，实际 %v", res.IDs)
	}
}

func TestSearchFlows_BodyBetween64KAnd512KNotBlind(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	body := strings.Repeat("a", 80*1024) + "NEEDLE_BEYOND_64K" + strings.Repeat("b", 20*1024)
	pubSearchFlow(s, &Flow{
		ID:           "mid-body",
		URL:          "https://mid.test/",
		Host:         "mid.test",
		RespBody:     body,
		RespBodySize: len(body),
		RespBodyKept: int64(len(body)),
	})
	for _, q := range []SearchQuery{
		{Q: "needle_beyond_64k", Fields: []string{"all"}},
		{Q: "needle_beyond_64k", Fields: []string{"respBody"}},
		{Q: "NEEDLE_BEYOND_64K", Fields: []string{"respBody"}, CaseSensitive: true},
	} {
		if res := s.SearchFlows(q); !hasID(res.IDs, "mid-body") {
			t.Errorf("64KB–512KB 内存正文应命中（query=%+v），实际 %v", q, res.IDs)
		}
	}
}

func TestSearchFlows_DeepUnicodeUnescape(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	pubSearchFlow(s, &Flow{
		ID:       "uni-1",
		URL:      "https://uni.test/",
		Host:     "uni.test",
		RespBody: `{"msg":"\u8ba2\u5355\u6210\u529f"}`, // 订单成功
	})
	if res := s.SearchFlows(SearchQuery{Q: "订单成功", Fields: []string{"all"}, Deep: false}); hasID(res.IDs, "uni-1") {
		t.Errorf("非深度搜索不应命中转义串，实际 %v", res.IDs)
	}
	if res := s.SearchFlows(SearchQuery{Q: "订单成功", Fields: []string{"all"}, Deep: true}); !hasID(res.IDs, "uni-1") {
		t.Errorf("深度搜索(Deep=true)应命中 \\uXXXX 解码后的中文，实际 %v", res.IDs)
	}
}
