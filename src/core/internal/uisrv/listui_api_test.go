package uisrv

// 列表视图配置端点（/api/listui）的闸门测试。
//
// 为什么必须有这组测试：
// 这两个键原来是「前端 localStorage 的私事」，迁移到内核配置文件之后，它们就成了
// **会被整体覆盖写的用户数据**。这里最容易出的事故有两类，且都不会有任何报错：
//
// 1. **局部更新写成整体覆盖** —— 前端保存列配置时若把 filters 一起写成空数组，
// 用户存了半天的搜索条件就没了（/api/rewrite/config 的注释里记着同类事故）。
// 2. **字段名写错 / 漏搬字段** —— 列序 order 是 B1-4 才加的键，迁移时漏掉它，
// 用户的列序会静默退回默认顺序；字段名拼错则整份配置落成全空。
//
// 所以下面既钉「另一个键必须原样保留」，也钉「order 能穿到磁盘再穿回来」，
// 还钉「未知字段必须 400 而不是静默吃掉」。

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

// listUINewServer 在 dir 上起一个管理服务。
// 与 newTestServerWithProxy 同款构造，区别是配置目录由调用方给 ——
// 「换一个进程还在不在」只能这么验（t.TempDir 每次调用都是新目录）。
func listUINewServer(t *testing.T, dir string) *Server {
	t.Helper()
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return New(proxy.New("127.0.0.1:0", cm), cm, Config{
		ProxyType: "http",
		ListenIP:  "127.0.0.1",
		Port:      9000,
		Theme:     "dark",
	})
}

func listUIGet(t *testing.T, srv *Server) map[string]json.RawMessage {
	t.Helper()
	rec := jsonReq(t, srv, http.MethodGet, "/api/listui", "")
	if rec.Code != 200 {
		t.Fatalf("GET /api/listui = %d, body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("GET 返回不是 JSON: %v (%s)", err, rec.Body.String())
	}
	return out
}

// TestListUI_EmptyIsNotAnError：全新安装（还没有 listui.json）时 GET 必须是 200 + 空配置，
// 而不是 404/500 —— 前端启动时就会拉一次，报错会被当成"内核有问题"。
func TestListUI_EmptyIsNotAnError(t *testing.T) {
	srv := listUINewServer(t, t.TempDir())
	out := listUIGet(t, srv)
	if string(out["columns"]) != "null" {
		t.Errorf("未存过列配置时 columns 应为 null，得到 %s", out["columns"])
	}
	if string(out["filters"]) != "[]" {
		t.Errorf("未存过条件时 filters 应为 []，得到 %s", out["filters"])
	}
}

// TestListUI_PartialUpdateKeepsOtherKey：只写一个键时，另一个键必须原样保留。
// 这是本端点最核心的契约（前端保存列配置时并不总是同时带着 filters）。
func TestListUI_PartialUpdateKeepsOtherKey(t *testing.T) {
	srv := listUINewServer(t, t.TempDir())

	cols := `{"columns":{"visible":["id","url"],"widths":{"url":320},"order":["id","url"],"sort":{"key":"id","dir":"asc"}}}`
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", cols); rec.Code != 200 {
		t.Fatalf("PUT columns = %d, body=%s", rec.Code, rec.Body.String())
	}
	filters := `{"filters":[{"name":"n1","options":{"options":[{"type":"url","payload":{"keyword":"/api/","caseSensitive":false,"deepSearch":false,"matchType":"contains"},"isEnabled":true}],"logic":0}}]}`
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", filters); rec.Code != 200 {
		t.Fatalf("PUT filters = %d, body=%s", rec.Code, rec.Body.String())
	}

	out := listUIGet(t, srv)
	var got ListUIColumns
	if err := json.Unmarshal(out["columns"], &got); err != nil {
		t.Fatalf("columns 丢了: %v (%s)", err, out["columns"])
	}
	if len(got.Visible) != 2 || got.Visible[1] != "url" || got.Widths["url"] != 320 || got.Sort.Dir != "asc" {
		t.Errorf("列配置在写 filters 之后被改动了: %+v", got)
	}
	if len(got.Order) != 2 || got.Order[0] != "id" {
		t.Errorf("列序 order 丢了（B1-4 的字段必须一起搬）: %+v", got.Order)
	}

	// 反向：写 columns 之后 filters 还在
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", `{"columns":{"visible":["id"],"widths":{},"order":[],"sort":{"key":"id","dir":"desc"}}}`); rec.Code != 200 {
		t.Fatalf("PUT columns#2 = %d", rec.Code)
	}
	out = listUIGet(t, srv)
	var fs []SearchFilter
	if err := json.Unmarshal(out["filters"], &fs); err != nil || len(fs) != 1 || fs[0].Name != "n1" {
		t.Errorf("保存的搜索条件在写 columns 之后丢了: %v (%s)", err, out["filters"])
	}
}

// TestListUI_PersistsAcrossRestart：落盘路径必须是 config.json 同目录的 listui.json，
// 且换一个服务实例（= 重启程序）还能读回来。
func TestListUI_PersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	srv := listUINewServer(t, dir)

	body := `{"columns":{"visible":["id","url","device"],"widths":{"url":300},"order":["id","url","device"],"sort":{"key":"url","dir":"asc"}},` +
		`"filters":[{"name":"广告请求","options":{"options":[{"type":"url","payload":{"keyword":"adSdk","caseSensitive":true,"deepSearch":true,"matchType":"contains"},"isEnabled":true}],"logic":0}}]}`
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", body); rec.Code != 200 {
		t.Fatalf("PUT = %d, body=%s", rec.Code, rec.Body.String())
	}

	// 磁盘上真的有了，且带 order 与 filters
	path := filepath.Join(dir, "listui.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("listui.json 没落盘: %v", err)
	}
	var onDisk ListUI
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("落盘的 JSON 读不回来: %v", err)
	}
	if onDisk.Columns == nil || len(onDisk.Columns.Order) != 3 || onDisk.Columns.Order[2] != "device" {
		t.Errorf("order 没穿到磁盘: %+v", onDisk.Columns)
	}
	if len(onDisk.Filters) != 1 || onDisk.Filters[0].Name != "广告请求" {
		t.Errorf("filters 没穿到磁盘: %+v", onDisk.Filters)
	}
	item := onDisk.Filters[0].Options.Options
	if len(item) != 1 || item[0].Type != "url" || item[0].Payload.Keyword != "adSdk" ||
		!item[0].Payload.CaseSensitive || !item[0].Payload.DeepSearch || item[0].Payload.MatchType != "contains" ||
		!item[0].IsEnabled {
		t.Errorf("外部工具 的 searchFilters schema 没逐字段保留: %+v", onDisk.Filters[0])
	}

	// 新实例（= 重启）读回来
	srv2 := listUINewServer(t, dir)
	out := listUIGet(t, srv2)
	var cols ListUIColumns
	if err := json.Unmarshal(out["columns"], &cols); err != nil || len(cols.Visible) != 3 {
		t.Fatalf("重启后列配置读不回来: %v (%s)", err, out["columns"])
	}
	var fs2 []SearchFilter
	if err := json.Unmarshal(out["filters"], &fs2); err != nil || len(fs2) != 1 || fs2[0].Name != "广告请求" {
		t.Fatalf("重启后保存的条件读不回来: %v (%s)", err, out["filters"])
	}
}

// TestListUI_EmptyFiltersClears：前端删掉最后一个保存条件时发的是 {"filters":[]}，
// 这必须被理解成「清空」—— 若把它当成"没带这个键"，用户就永远删不掉最后一个条件。
func TestListUI_EmptyFiltersClears(t *testing.T) {
	srv := listUINewServer(t, t.TempDir())
	one := `{"filters":[{"name":"x","options":{"options":[],"logic":0}}]}`
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", one); rec.Code != 200 {
		t.Fatalf("PUT = %d", rec.Code)
	}
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", `{"filters":[]}`); rec.Code != 200 {
		t.Fatalf("PUT clear = %d", rec.Code)
	}
	out := listUIGet(t, srv)
	var fs []SearchFilter
	if err := json.Unmarshal(out["filters"], &fs); err != nil {
		t.Fatalf("filters 不是数组: %s", out["filters"])
	}
	if len(fs) != 0 {
		t.Errorf("空数组应当清空，得到 %s", out["filters"])
	}
}

// TestListUI_RejectsBadPayload：字段名拼错 / 空请求体必须 400，不能静默落一份空配置。
func TestListUI_RejectsBadPayload(t *testing.T) {
	srv := listUINewServer(t, t.TempDir())
	cases := []struct{ name, body string }{
		{"未知顶层字段", `{"column":{"visible":["id"]}}`},
		{"未知列字段", `{"columns":{"visible":["id"],"widhts":{}}}`},
		{"未知条件字段", `{"filters":[{"name":"a","options":{"options":[],"logic":0},"extra":1}]}`},
		{"空请求体", `{}`},
		{"不是 JSON", `not json`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := jsonReq(t, srv, http.MethodPut, "/api/listui", c.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("%s：期望 400，得到 %d（body=%s）", c.name, rec.Code, rec.Body.String())
			}
		})
	}
	// 拒绝之后配置不能被改动
	out := listUIGet(t, srv)
	if string(out["columns"]) != "null" || string(out["filters"]) != "[]" {
		t.Errorf("被拒的请求不该改动配置: %s / %s", out["columns"], out["filters"])
	}
}

// TestListUI_MethodNotAllowed：只认 GET/PUT/POST。
func TestListUI_MethodNotAllowed(t *testing.T) {
	srv := listUINewServer(t, t.TempDir())
	if rec := jsonReq(t, srv, http.MethodDelete, "/api/listui", `{}`); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE 期望 405，得到 %d", rec.Code)
	}
}

// TestListUI_NoConfigDirKeepsMemoryOnly：没有配置目录时（configPath 为空）只存内存，不报错。
func TestListUI_NoConfigDirKeepsMemoryOnly(t *testing.T) {
	srv := listUINewServer(t, t.TempDir())
	srv.configPath = "" // 模拟"没有可用的配置目录"
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", `{"columns":{"visible":["id"],"widths":{},"order":[],"sort":{"key":"id","dir":"desc"}}}`); rec.Code != 200 {
		t.Fatalf("PUT = %d, body=%s", rec.Code, rec.Body.String())
	}
	out := listUIGet(t, srv)
	var cols ListUIColumns
	if err := json.Unmarshal(out["columns"], &cols); err != nil || len(cols.Visible) != 1 {
		t.Fatalf("内存里应当能读回: %v (%s)", err, out["columns"])
	}
}

// listUIDoc 是 /api/listui 的**类型化**读法。
//
// 为什么不复用 listUIGet（map[string]json.RawMessage）：那套对「键不存在 / 值 null / 值 false」
// 分不清（第一次写这个测试时就栽在上面 —— 断言与报错打印看起来一模一样却判不等）。
// 按类型解出来，用 *bool 判 nil、判值，语义才明确。
func listUIDoc(t *testing.T, srv *Server) (cols *ListUIColumns, filters []SearchFilter, markRead *bool) {
	t.Helper()
	rec := jsonReq(t, srv, http.MethodGet, "/api/listui", "")
	if rec.Code != 200 {
		t.Fatalf("GET /api/listui = %d, body=%s", rec.Code, rec.Body.String())
	}
	var doc struct {
		Columns  *ListUIColumns `json:"columns"`
		Filters  []SearchFilter `json:"filters"`
		MarkRead *bool          `json:"markRead"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("GET 返回不是 JSON: %v (%s)", err, rec.Body.String())
	}
	return doc.Columns, doc.Filters, doc.MarkRead
}

func listUIPut(t *testing.T, srv *Server, body string) {
	t.Helper()
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", body); rec.Code != 200 {
		t.Fatalf("PUT %s = %d, body=%s", body, rec.Code, rec.Body.String())
	}
}

// TestListUI_MarkRead：markRead 必须能「显式关掉」—— 这就是它用 *bool 而不是 bool 的理由。
// 若用 bool，「用户关掉」（false）与「从没配过」（缺失 = 零值 false）在 JSON 里就分不开，用户永远关不掉。
func TestListUI_MarkRead(t *testing.T) {
	dir := t.TempDir()
	srv := listUINewServer(t, dir)

	// 从未配置过 → 字段缺失（出厂默认「开」由**前端**决定，内核不替用户拍板）
	if _, _, mr := listUIDoc(t, srv); mr != nil {
		t.Errorf("未配置过时 markRead 应为 nil，得到 %v", *mr)
	}

	// 显式关掉
	listUIPut(t, srv, `{"markRead":false}`)
	if _, _, mr := listUIDoc(t, srv); mr == nil || *mr != false {
		t.Fatalf("显式 false 必须原样保留（*bool 的理由），得到 %v", mr)
	}

	// 写别的键不能把它冲掉（局部更新契约）
	listUIPut(t, srv, `{"columns":{"visible":["id"],"widths":{},"order":[],"sort":{"key":"id","dir":"desc"}}}`)
	if _, _, mr := listUIDoc(t, srv); mr == nil || *mr != false {
		t.Errorf("写 columns 之后 markRead 丢了：%v", mr)
	}
	// 反向：写 markRead 也不能把那时的 columns 冲掉
	if cols, _, _ := listUIDoc(t, srv); cols == nil || len(cols.Visible) != 1 {
		t.Errorf("写 markRead 之后 columns 丢了：%+v", cols)
	}

	// 再打开
	listUIPut(t, srv, `{"markRead":true}`)
	if _, _, mr := listUIDoc(t, srv); mr == nil || *mr != true {
		t.Errorf("应能重新打开：%v", mr)
	}

	// 重启（新实例、同一个配置目录）后仍在
	srv2 := listUINewServer(t, dir)
	if _, _, mr := listUIDoc(t, srv2); mr == nil || *mr != true {
		t.Errorf("重启后 markRead 应保留：%v", mr)
	}

	// 空请求体仍然 400
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", `{}`); rec.Code != http.StatusBadRequest {
		t.Errorf("空请求体应 400，得到 %d", rec.Code)
	}
}

// TestListUI_TablesMergeAndPersist：共享层列表（QLIST）的列宽按表 id 分片。
//
// 两个必须钉住的点（都是「静默丢用户数据」型事故）：
// 1. 每个窗口只发自己那张表 ⇒ 必须是**按 id 合并**，不能整体替换（否则开一次断点窗，
// 网关/重写窗的列宽就没了）；
// 2. 写 columns / markRead 时不能把 tables 冲掉，反之亦然。
func TestListUI_TablesMergeAndPersist(t *testing.T) {
	dir := t.TempDir()
	srv := listUINewServer(t, dir)

	readTables := func(s *Server) map[string]ListUITable {
		t.Helper()
		rec := jsonReq(t, s, http.MethodGet, "/api/listui", "")
		if rec.Code != 200 {
			t.Fatalf("GET /api/listui = %d", rec.Code)
		}
		var doc struct {
			Tables map[string]ListUITable `json:"tables"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("tables 不是合法 JSON: %v (%s)", err, rec.Body.String())
		}
		return doc.Tables
	}

	listUIPut(t, srv, `{"tables":{"thRows":{"widths":{"name":210,"mode":280}}}}`)
	listUIPut(t, srv, `{"tables":{"gwRows":{"widths":{"cond":400}}}}`)

	tb := readTables(srv)
	if got := tb["thRows"].Widths["name"]; got != 210 {
		t.Errorf("thRows.name 应为 210，得到 %v", got)
	}
	if got := tb["gwRows"].Widths["cond"]; got != 400 {
		t.Errorf("第二次 PUT 必须按 id 合并，gwRows.cond 应为 400，得到 %v", got)
	}

	// 写别的键不能把 tables 冲掉
	listUIPut(t, srv, `{"markRead":true}`)
	if tb = readTables(srv); tb["thRows"].Widths["name"] != 210 {
		t.Errorf("写 markRead 之后 tables 丢了: %+v", tb)
	}

	// 空 widths 允许（= 该表回到默认），但不能影响别的表
	listUIPut(t, srv, `{"tables":{"sslRows":{"widths":{}}}}`)
	if tb = readTables(srv); tb["gwRows"].Widths["cond"] != 400 {
		t.Errorf("写空 widths 把别的表冲掉了: %+v", tb)
	}

	// 重启后仍在（真源是 listui.json）
	srv2 := listUINewServer(t, dir)
	if tb = readTables(srv2); tb["thRows"].Widths["mode"] != 280 || tb["gwRows"].Widths["cond"] != 400 {
		t.Errorf("重启后 tables 应保留: %+v", tb)
	}

	// 完整表配置（order / visible / sort）写入、合并与重启持久化
	listUIPut(t, srv2, `{"tables":{"upRows":{"widths":{"name":200,"addr":260},"order":["chk","addr","name","proto"],"visible":["chk","name","addr"],"sort":{"key":"name","dir":"asc"}}}}`)
	srv3 := listUINewServer(t, dir)
	tb3 := readTables(srv3)
	up := tb3["upRows"]
	if up.Widths["addr"] != 260 || len(up.Order) != 4 || up.Order[1] != "addr" ||
		len(up.Visible) != 3 || up.Visible[2] != "addr" ||
		up.Sort == nil || up.Sort.Key != "name" || up.Sort.Dir != "asc" {
		t.Errorf("upRows 完整列配置重启后未保留: %+v", up)
	}
	// 其他旧表（仅 widths）仍完好保留
	if tb3["thRows"].Widths["mode"] != 280 {
		t.Errorf("写入 upRows 不应冲掉 thRows: %+v", tb3["thRows"])
	}
	// 清空排序（sort.key 为空或省略）后，读回 Sort 应为 nil
	listUIPut(t, srv3, `{"tables":{"upRows":{"widths":{"name":200},"order":["chk","name"],"visible":["chk","name"],"sort":{"key":"","dir":""}}}}`)
	if got := readTables(srv3)["upRows"].Sort; got != nil {
		t.Errorf("清空排序后 Sort 应为 nil，得到 %+v", got)
	}
}

func TestListUI_QuickBarAndShortcuts(t *testing.T) {
	dir := t.TempDir()
	srv := listUINewServer(t, dir)

	listUIPut(t, srv, `{"quickbar":{"order":["tbSsl","tbAI"],"hidden":["tbQr"]}}`)
	listUIPut(t, srv, `{"shortcuts":{"hlMod":"ctrl","bindings":{"flows.clear":{"ctrl":true,"shift":true,"alt":false,"meta":false,"key":"x"},"tools.ipquery":{"ctrl":false,"shift":false,"alt":false,"meta":false,"key":""}}}}`)

	// 非法 hlMod 必须报错
	if rec := jsonReq(t, srv, http.MethodPut, "/api/listui", `{"shortcuts":{"hlMod":"bogus"}}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 hlMod 应返回 400，得到 %d", rec.Code)
	}

	// 写其他键不能冲掉 quickbar / shortcuts
	listUIPut(t, srv, `{"markRead":false}`)

	// 重启后仍在
	srv2 := listUINewServer(t, dir)
	rec := jsonReq(t, srv2, http.MethodGet, "/api/listui", "")
	if rec.Code != 200 {
		t.Fatalf("GET /api/listui = %d", rec.Code)
	}
	var doc struct {
		QuickBar  *ListUIQuickBar  `json:"quickbar"`
		Shortcuts *ListUIShortcuts `json:"shortcuts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("parse json: %v", err)
	}
	if doc.QuickBar == nil || len(doc.QuickBar.Order) != 2 || doc.QuickBar.Order[0] != "tbSsl" || len(doc.QuickBar.Hidden) != 1 || doc.QuickBar.Hidden[0] != "tbQr" {
		t.Fatalf("quickbar 未正确持久化: %+v", doc.QuickBar)
	}
	if doc.Shortcuts == nil || doc.Shortcuts.HlMod != "ctrl" {
		t.Fatalf("shortcuts.hlMod 未正确持久化: %+v", doc.Shortcuts)
	}
	if b, ok := doc.Shortcuts.Bindings["flows.clear"]; !ok || b.Key != "x" || !b.Ctrl || !b.Shift {
		t.Fatalf("shortcuts.bindings[flows.clear] 异常: %+v", doc.Shortcuts.Bindings)
	}
	if b, ok := doc.Shortcuts.Bindings["tools.ipquery"]; !ok || b.Key != "" {
		t.Fatalf("shortcuts.bindings[tools.ipquery] 解绑异常: %+v", doc.Shortcuts.Bindings)
	}
}
