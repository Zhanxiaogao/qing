package uisrv

// A23：流量统计报表的口径测试。
//
// 这份报表最容易出错的不是「算不出来」，而是**算得看起来对但口径错了**：
// 体积用错字段（body 长度 vs 含头总量）、异常把 4xx/5xx 与真失败混成一锅、
// 同体积的行每次刷新顺序都在跳、keyword 过滤后总计却没跟着变……
// 这些错误在没有断言时几乎不可能被发现（表就是一张表，数字看着都挺合理）。
// 所以这里逐条把口径钉死。

import (
	"encoding/json"
	"net/http"
	"testing"

	"qing/core/internal/proxy"
)

// fl 造一条会话（只填统计用到的字段）。
func fl(host string, req, resp int, status int, errMsg string, durMs int64) *proxy.Flow {
	return &proxy.Flow{Host: host, ReqSize: req, RespSize: resp, StatusCode: status, Error: errMsg, DurationMs: durMs}
}

func TestStatsAggregateByHost(t *testing.T) {
	flows := []*proxy.Flow{
		fl("a.com", 100, 900, 200, "", 10),
		fl("a.com", 200, 800, 200, "", 30),
		fl("b.com", 50, 50, 404, "", 5),
		fl("c.com", 10, 20, 200, "connection reset", 1),
		fl("c.com", 10, 20, 200, "", 1),
	}
	rep := buildStatsReport(flows, "host", "size", 0, "")

	if rep.TotalFlows != 5 {
		t.Fatalf("总条数 = %d，期望 5", rep.TotalFlows)
	}
	if rep.ReqBytes != 370 {
		t.Fatalf("请求字节 = %d，期望 370", rep.ReqBytes)
	}
	if rep.RespBytes != 1790 {
		t.Fatalf("响应字节 = %d，期望 1790", rep.RespBytes)
	}
	if rep.TotalBytes != 2160 {
		t.Fatalf("总字节 = %d，期望 2160", rep.TotalBytes)
	}
	if rep.HostCount != 3 {
		t.Fatalf("去重域名数 = %d，期望 3", rep.HostCount)
	}
	if rep.GroupTotal != 3 || len(rep.Rows) != 3 {
		t.Fatalf("分组数 = %d/%d，期望 3", rep.GroupTotal, len(rep.Rows))
	}
	if rep.Errors != 1 {
		t.Fatalf("真失败数 = %d，期望 1（只有 Error 非空那条）", rep.Errors)
	}
	if rep.Bad != 1 {
		t.Fatalf(">=400 数 = %d，期望 1（只有 404 那条）", rep.Bad)
	}
	if rep.Truncated {
		t.Fatal("未指定 top 时不该标记截断")
	}
	// 按体积降序：a(2000) > b(100) > c(60)
	if rep.Rows[0].Key != "a.com" || rep.Rows[1].Key != "b.com" || rep.Rows[2].Key != "c.com" {
		t.Fatalf("按体积降序应为 a.com,b.com,c.com，实际 %s,%s,%s",
			rep.Rows[0].Key, rep.Rows[1].Key, rep.Rows[2].Key)
	}
	if rep.Rows[0].Count != 2 || rep.Rows[0].TotalBytes != 2000 {
		t.Fatalf("a.com 应为 2 条 / 2000 字节，实际 %d/%d", rep.Rows[0].Count, rep.Rows[0].TotalBytes)
	}
	if rep.Rows[0].AvgMs != 20 {
		t.Fatalf("a.com 平均耗时 = %d，期望 20", rep.Rows[0].AvgMs)
	}
	if rep.Rows[0].MaxMs != 30 {
		t.Fatalf("a.com 最大耗时 = %d，期望 30", rep.Rows[0].MaxMs)
	}
}

func TestStatsSorts(t *testing.T) {
	flows := []*proxy.Flow{
		fl("big.com", 10, 5000, 200, "", 100), // 体积最大
		fl("many.com", 10, 10, 200, "", 1),    // 条数最多（下面再补两条）
		fl("many.com", 10, 10, 200, "", 1),
		fl("many.com", 10, 10, 200, "", 1),
		fl("slow.com", 10, 10, 200, "", 5000), // 平均耗时最大
		fl("bad.com", 10, 10, 500, "boom", 1), // 异常最多
		fl("bad.com", 10, 10, 500, "", 1),
	}
	get := func(order string) []StatsGroup { return buildStatsReport(flows, "host", order, 0, "").Rows }

	if r := get("size"); r[0].Key != "big.com" {
		t.Errorf("sort=size 首行应为 big.com，实际 %s", r[0].Key)
	}
	if r := get("count"); r[0].Key != "many.com" {
		t.Errorf("sort=count 首行应为 many.com，实际 %s", r[0].Key)
	}
	if r := get("name"); r[0].Key != "bad.com" {
		t.Errorf("sort=name 首行应为 bad.com（键名升序），实际 %s", r[0].Key)
	}
	if r := get("errors"); r[0].Key != "bad.com" {
		t.Errorf("sort=errors 首行应为 bad.com，实际 %s", r[0].Key)
	}
	if r := get("avg"); r[0].Key != "slow.com" {
		t.Errorf("sort=avg 首行应为 slow.com，实际 %s", r[0].Key)
	}
	// 未知排序口径 → 回落 size（不能报错、也不能不排序）
	if r := get("nonsense"); r[0].Key != "big.com" {
		t.Errorf("未知 sort 应回落 size，首行 = %s", r[0].Key)
	}
}

// TestStatsStableOrderOnTie 钉住「同体积的行顺序必须稳定」。
// 否则用户每次刷新报表，同体积的行都在换位置，"看着像数据在变"。
func TestStatsStableOrderOnTie(t *testing.T) {
	flows := []*proxy.Flow{
		fl("z.com", 10, 10, 200, "", 1),
		fl("m.com", 10, 10, 200, "", 1),
		fl("a.com", 10, 10, 200, "", 1),
	}
	for i := 0; i < 5; i++ {
		rep := buildStatsReport(flows, "host", "size", 0, "")
		got := rep.Rows[0].Key + "," + rep.Rows[1].Key + "," + rep.Rows[2].Key
		if got != "a.com,m.com,z.com" {
			t.Fatalf("第 %d 次：同体积应按键名升序，实际 %s", i, got)
		}
	}
}

func TestStatsTopTruncation(t *testing.T) {
	var flows []*proxy.Flow
	for i := 0; i < 20; i++ {
		flows = append(flows, fl("h"+string(rune('a'+i))+".com", 1, i, 200, "", 1))
	}
	rep := buildStatsReport(flows, "host", "size", 5, "")
	if len(rep.Rows) != 5 {
		t.Fatalf("top=5 应只回 5 行，实际 %d", len(rep.Rows))
	}
	if !rep.Truncated {
		t.Fatal("被截断时必须标记 truncated")
	}
	if rep.GroupTotal != 20 {
		t.Fatalf("groupTotal 应是截断前的总数 20，实际 %d", rep.GroupTotal)
	}
	if rep.TotalFlows != 20 {
		t.Fatalf("总计不该被 top 影响，实际 %d", rep.TotalFlows)
	}
	// top 超硬上限时按上限夹紧（这里只验证不 panic 且不超过上限）
	rep2 := buildStatsReport(flows, "host", "size", statsMaxTop+1000, "")
	if len(rep2.Rows) != 20 {
		t.Fatalf("行数不超过实际分组数，实际 %d", len(rep2.Rows))
	}
}

// TestStatsKeywordFilter 钉住 keyword 的语义：过滤的是**分组键**，
// 且总计与分组同时收窄（否则会出现「总计 100MB，但表里所有行加起来 3MB」这种自相矛盾）。
func TestStatsKeywordFilter(t *testing.T) {
	flows := []*proxy.Flow{
		fl("api.example.com", 100, 100, 200, "", 1),
		fl("cdn.example.com", 200, 200, 200, "", 1),
		fl("other.test", 400, 400, 200, "", 1),
	}
	rep := buildStatsReport(flows, "host", "size", 0, "example.com")
	if len(rep.Rows) != 2 {
		t.Fatalf("keyword=example.com 应命中 2 个域名，实际 %d", len(rep.Rows))
	}
	if rep.TotalFlows != 2 || rep.TotalBytes != 600 {
		t.Fatalf("总计应随过滤收窄：flows=%d bytes=%d（期望 2/600）", rep.TotalFlows, rep.TotalBytes)
	}
	// 不区分大小写
	if n := len(buildStatsReport(flows, "host", "size", 0, "EXAMPLE").Rows); n != 2 {
		t.Fatalf("keyword 应不区分大小写，命中 %d", n)
	}
	// hostCount 与总计、表格同一口径 —— 随过滤一起收窄
	if rep.HostCount != 2 {
		t.Fatalf("hostCount 应与表格同口径（2），实际 %d", rep.HostCount)
	}
}

func TestStatsDims(t *testing.T) {
	a := &proxy.Flow{Host: "x.com", Method: "get", Protocol: "HTTP/2", RespContentType: "Application/JSON; charset=utf-8",
		AppName: "chrome.exe", DeviceName: "本机", StatusCode: 200, ReqSize: 1, RespSize: 2}
	b := &proxy.Flow{Host: "y.com", Method: "", Protocol: "", RespContentType: "",
		ReqSize: 1, RespSize: 2} // 全空：走各种占位符（含 StatusCode 0 = 无响应）
	c := &proxy.Flow{Host: "z.com", Method: "POST", Protocol: "HTTP/1.1", RespContentType: "text/html",
		StatusCode: 404, ReqSize: 1, RespSize: 2}

	keys := func(by string) map[string]bool {
		m := map[string]bool{}
		for _, g := range buildStatsReport([]*proxy.Flow{a, b, c}, by, "name", 0, "").Rows {
			m[g.Key] = true
		}
		return m
	}

	if m := keys("method"); !m["GET"] || !m["POST"] || !m["(未知方法)"] {
		t.Errorf("by=method 应大写归一并有占位符，实际 %v", m)
	}
	if m := keys("proto"); !m["HTTP/2"] || !m["HTTP/1.1"] || !m["(未知协议)"] {
		t.Errorf("by=proto 结果不对：%v", m)
	}
	if m := keys("mime"); !m["application/json"] || !m["text/html"] || !m["(无响应类型)"] {
		t.Errorf("by=mime 应去参数并转小写，实际 %v", m)
	}
	if m := keys("app"); !m["chrome.exe"] || !m["(未知应用)"] {
		t.Errorf("by=app 结果不对：%v", m)
	}
	if m := keys("device"); !m["本机"] || !m["(未知设备)"] {
		t.Errorf("by=device 结果不对：%v", m)
	}
	if m := keys("status"); !m["200"] || !m["404"] || !m["(无响应)"] {
		t.Errorf("by=status 应把 0 归到占位符，实际 %v", m)
	}
	if m := keys("nonsense"); !m["x.com"] {
		t.Errorf("未知维度应回落到 host，实际 %v", m)
	}
	// 空 Host 也要有归属，不能凭空出现一个 "" 分组
	empty := buildStatsReport([]*proxy.Flow{{ReqSize: 1}}, "host", "size", 0, "")
	if empty.Rows[0].Key != "(无主机)" {
		t.Errorf("空 Host 应归到 (无主机)，实际 %q", empty.Rows[0].Key)
	}
}

// TestStatsHostKeyNormalization 钉住「按域名」必须**去端口**。
// 真实场景：抓包路径记的 Host 带端口（r.Host 原文），重发路径记的是纯域名 ——
// 不归一就会把同一个站点拆成两行，用户会以为抓漏了。
func TestStatsHostKeyNormalization(t *testing.T) {
	cases := map[string]string{
		"Example.COM:8443": "example.com",
		"example.com":      "example.com",
		"[::1]:443":        "::1",
		"::1":              "::1",
		"127.0.0.1:19444":  "127.0.0.1",
		"   ":              "(无主机)",
		"":                 "(无主机)",
	}
	for in, want := range cases {
		if got := statsHostKey(in); got != want {
			t.Errorf("statsHostKey(%q) = %q，期望 %q", in, got, want)
		}
	}
	flows := []*proxy.Flow{fl("example.com:443", 1, 1, 200, "", 1), fl("example.com", 1, 1, 200, "", 1)}
	rep := buildStatsReport(flows, "host", "size", 0, "")
	if rep.GroupTotal != 1 || rep.HostCount != 1 {
		t.Fatalf("去端口后应合成 1 组 / 1 个域名，实际 %d/%d", rep.GroupTotal, rep.HostCount)
	}
	if rep.Rows[0].Count != 2 || rep.Rows[0].Key != "example.com" {
		t.Fatalf("合并结果不对：%d 条 / key=%q", rep.Rows[0].Count, rep.Rows[0].Key)
	}
}

func TestStatsTimeWindowAndNil(t *testing.T) {
	flows := []*proxy.Flow{
		nil, // 必须被跳过，不能 panic
		{Host: "a.com", ReqStartMs: 1000, RespEndMs: 1500, ReqSize: 1, RespSize: 1, DurationMs: 500},
		{Host: "b.com", ReqStartMs: 1200, RespEndMs: 2000, ReqSize: 1, RespSize: 1, DurationMs: 800},
	}
	rep := buildStatsReport(flows, "host", "size", 0, "")
	if rep.TotalFlows != 2 {
		t.Fatalf("nil 会话应被跳过，实际统计 %d 条", rep.TotalFlows)
	}
	if rep.StartedMs != 1000 || rep.EndedMs != 2000 || rep.DurationMs != 1000 {
		t.Fatalf("时间窗口 = %d~%d (%d)，期望 1000~2000 (1000)",
			rep.StartedMs, rep.EndedMs, rep.DurationMs)
	}
	// 空输入：不得 panic，且 rows 必须是 [] 而不是 null（前端会直接 .map）
	empty := buildStatsReport(nil, "host", "size", 0, "")
	if empty.Rows == nil || len(empty.Rows) != 0 {
		t.Fatal("空输入应回空数组而非 null")
	}
}

// TestStatsHTTPLayer 覆盖协议层：方法闸门、参数回落、JSON 形状。
func TestStatsHTTPLayer(t *testing.T) {
	srv := newTestServerWithProxy(t)

	// 非 GET → 405
	if rec := jsonReqCT(t, srv, http.MethodPost, "/api/stats", "{}", "application/json"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/stats 应 405，实际 %d", rec.Code)
	}

	// GET 且参数非法 → 回落默认（by=host / sort=size），200 且 rows 是数组
	rec := jsonReqCT(t, srv, http.MethodGet, "/api/stats?by=%E4%B9%B1&sort=nope&top=-3", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/stats 应 200，实际 %d（body=%s）", rec.Code, rec.Body.String())
	}
	var rep StatsReport
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if rep.By != "host" || rep.Sort != "size" {
		t.Fatalf("非法参数应回落 host/size，实际 %s/%s", rep.By, rep.Sort)
	}
	if rep.Rows == nil {
		t.Fatal("rows 必须是 []（前端直接 .map）")
	}
	if rep.TotalFlows != 0 {
		t.Fatalf("未捕获流量时总条数应为 0，实际 %d", rep.TotalFlows)
	}

	// top 也可以是合法值
	rec2 := jsonReqCT(t, srv, http.MethodGet, "/api/stats?by=status&sort=count&top=10", "", "")
	var rep2 StatsReport
	if err := json.Unmarshal(rec2.Body.Bytes(), &rep2); err != nil {
		t.Fatalf("响应不是合法 JSON: %v", err)
	}
	if rep2.By != "status" || rep2.Sort != "count" {
		t.Fatalf("参数未生效：%s/%s", rep2.By, rep2.Sort)
	}
}
