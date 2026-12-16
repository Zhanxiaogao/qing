package uisrv

// HAR 1.2 导入导出与 .flow 存档的测试。
//
// 为什么这些断言值得写：HAR 是**跨工具交换格式**，字段语义全靠约定，写错了不会报错 ——
// 别家工具只是「少显示了点什么」。所以这里逐条钉住那些容易静默出错的点：
// 二进制走 base64、timings 用 -1 表示未知、httpVersion 的 h2 写法、postData 的三种形态、
// query 重复键、以及「导出 → 导入 → 再导出」是否稳定。

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"qing/core/internal/proxy"
)

// sampleHARFlow 造一条「什么坑都占一点」的会话：二进制响应体、h2、重复 query 键、
// Cookie/Set-Cookie、完整时间线。
func sampleHARFlow() (*proxy.Flow, []byte) {
	binResp := []byte{0x00, 0x01, 0xff, 0xfe, 'A'}
	return &proxy.Flow{
		ID:              "f-1",
		Method:          "POST",
		URL:             "http://example.com/a/b?x=1&x=2&y=z",
		Scheme:          "http",
		Host:            "example.com",
		Path:            "/a/b",
		StatusCode:      200,
		StatusText:      "200 OK",
		Protocol:        "HTTP/2",
		ReqHeaders:      [][2]string{{"Content-Type", "application/json"}, {"Cookie", "a=1; b=2"}},
		RespHeaders:     [][2]string{{"Content-Type", "application/octet-stream"}, {"Set-Cookie", "s=1; Path=/"}},
		RespContentType: "application/octet-stream",
		RespBodyBase64:  base64.StdEncoding.EncodeToString(binResp),
		ReqBody:         `{"a":1}`,
		ReqBodySize:     7,
		RespBodySize:    5,
		DurationMs:      123,
		ServerIP:        "1.2.3.4",
		ConnID:          7,
		ReqStartMs:      1000,
		ReqEndMs:        1010,
		RespStartMs:     1040,
		RespEndMs:       1123,
		Time:            time.UnixMilli(1000),
	}, binResp
}

func TestHAR_ExportImportRoundTrip(t *testing.T) {
	src, binResp := sampleHARFlow()
	hf := flowsToHAR([]*proxy.Flow{src})

	if hf.Log.Version != "1.2" {
		t.Fatalf("HAR version = %q，期望 1.2", hf.Log.Version)
	}
	if hf.Log.Creator.Name != "qing" || hf.Log.Creator.Version == "" {
		t.Fatalf("creator 不完整：%+v", hf.Log.Creator)
	}
	if len(hf.Log.Entries) != 1 {
		t.Fatalf("entries = %d，期望 1", len(hf.Log.Entries))
	}
	e := hf.Log.Entries[0]

	// 协议名必须转成通行写法（Chrome 写 h2，不写 HTTP/2）
	if e.Request.HTTPVersion != "h2" {
		t.Errorf("httpVersion = %q，期望 h2", e.Request.HTTPVersion)
	}
	// 重复 query 键必须都保留、顺序不变（丢掉一个 = 导出失真）
	wantQ := []harNameValue{{"x", "1"}, {"x", "2"}, {"y", "z"}}
	if len(e.Request.QueryString) != len(wantQ) {
		t.Fatalf("queryString = %+v，期望 %+v", e.Request.QueryString, wantQ)
	}
	for i := range wantQ {
		if e.Request.QueryString[i] != wantQ[i] {
			t.Fatalf("queryString[%d] = %+v，期望 %+v", i, e.Request.QueryString[i], wantQ[i])
		}
	}
	// Cookie 拆成键值对；Set-Cookie 只取 name/value（属性丢弃）
	if len(e.Request.Cookies) != 2 || e.Request.Cookies[0] != (harNameValue{"a", "1"}) {
		t.Errorf("请求 cookies = %+v", e.Request.Cookies)
	}
	if len(e.Response.Cookies) != 1 || e.Response.Cookies[0] != (harNameValue{"s", "1"}) {
		t.Errorf("响应 cookies = %+v", e.Response.Cookies)
	}
	// 二进制响应体：base64 + encoding 标注，size 是**解码后**的字节数
	if e.Response.Content.Encoding != "base64" || e.Response.Content.Text != src.RespBodyBase64 {
		t.Errorf("二进制响应体没有被 base64 化：encoding=%q", e.Response.Content.Encoding)
	}
	if e.Response.Content.Size != int64(len(binResp)) {
		t.Errorf("content.size = %d，期望 %d", e.Response.Content.Size, len(binResp))
	}
	// timings：未知项按规范写 -1，已知项是各阶段毫秒
	if e.Timings.Blocked != -1 || e.Timings.DNS != -1 || e.Timings.Connect != -1 || e.Timings.SSL != -1 {
		t.Errorf("未知 timings 应写 -1，实际 %+v", e.Timings)
	}
	if e.Timings.Send != 10 || e.Timings.Wait != 30 || e.Timings.Receive != 83 {
		t.Errorf("timings 不对：send=%v wait=%v receive=%v，期望 10/30/83",
			e.Timings.Send, e.Timings.Wait, e.Timings.Receive)
	}
	if e.ServerIPAddress != "1.2.3.4" || e.Connection != "7" {
		t.Errorf("serverIPAddress/connection 丢了：%q %q", e.ServerIPAddress, e.Connection)
	}
	// postData 是 JSON 文本 → 直接放 text，不该被 base64 化
	if e.Request.PostData == nil || e.Request.PostData.Text != `{"a":1}` || e.Request.PostData.Encoding != "" {
		t.Fatalf("postData 不对：%+v", e.Request.PostData)
	}

	// ---- 回到 Flow ----
	got, warns := harToFlows(hf)
	if len(warns) != 0 {
		t.Errorf("往返不该有 warning：%v", warns)
	}
	if len(got) != 1 {
		t.Fatalf("导入条数 = %d，期望 1", len(got))
	}
	g := got[0]
	if g.Method != "POST" || g.URL != src.URL || g.StatusCode != 200 {
		t.Errorf("方法/URL/状态没还原：%q %q %d", g.Method, g.URL, g.StatusCode)
	}
	if g.Protocol != "HTTP/2" {
		t.Errorf("h2 没还原成内部写法：%q", g.Protocol)
	}
	if g.Source != "HAR" {
		t.Errorf("来源标记 = %q，期望 HAR", g.Source)
	}
	// 二进制响应体必须原样还原（若这里退化成转义文本，就说明「导入→再导出」会损坏数据）
	if g.RespBodyBase64 != src.RespBodyBase64 {
		t.Fatalf("二进制响应体往返后不一致：%q vs %q", g.RespBodyBase64, src.RespBodyBase64)
	}
	if raw, err := base64.StdEncoding.DecodeString(g.RespBodyBase64); err != nil || string(raw) != string(binResp) {
		t.Fatalf("响应体解码后与原始字节不一致：%v", err)
	}
	if g.ReqBody != `{"a":1}` {
		t.Errorf("请求体没还原：%q", g.ReqBody)
	}
	// 时间线各阶段要一致
	if g.ReqEndMs-g.ReqStartMs != 10 || g.RespStartMs-g.ReqEndMs != 30 || g.RespEndMs-g.RespStartMs != 83 {
		t.Errorf("时间线没还原：req=%d..%d resp=%d..%d", g.ReqStartMs, g.ReqEndMs, g.RespStartMs, g.RespEndMs)
	}
	if g.Time.UnixMilli() != 1000 {
		t.Errorf("startedDateTime 没还原：%v", g.Time.UnixMilli())
	}

	// ---- 再导出一次，二进制仍应走 base64（稳定性）----
	hf2 := flowsToHAR(got)
	if hf2.Log.Entries[0].Response.Content.Encoding != "base64" {
		t.Fatal("二次导出丢失了 base64 编码标记 —— 「导入→导出」会损坏二进制")
	}
}

func TestHAR_ImportSkipsEntryWithoutURL(t *testing.T) {
	hf := &harFile{Log: harLog{Version: "1.2", Entries: []harEntry{
		{Request: harRequest{Method: "GET", URL: ""}},
		{Request: harRequest{Method: "GET", URL: "http://ok.com/x"}, Response: harResponse{Status: 204}},
	}}}
	flows, warns := harToFlows(hf)
	if len(flows) != 1 {
		t.Fatalf("应只导入 1 条，实际 %d", len(flows))
	}
	if len(warns) != 1 || !strings.Contains(warns[0], "request.url") {
		t.Fatalf("应给出「缺少 request.url」的说明，实际 %v", warns)
	}
	if flows[0].URL != "http://ok.com/x" || flows[0].StatusCode != 204 {
		t.Errorf("导入结果不对：%+v", flows[0])
	}
}

func TestHAR_ImportReconstructsFormParams(t *testing.T) {
	hf := &harFile{Log: harLog{Version: "1.2", Entries: []harEntry{{
		Request: harRequest{
			Method: "POST", URL: "http://ok.com/form",
			PostData: &harPostData{
				MimeType: "application/x-www-form-urlencoded",
				Params:   []harNameValue{{"a", "1"}, {"b", "2"}},
			},
		},
		Response: harResponse{Status: 200},
	}}}}
	flows, warns := harToFlows(hf)
	if len(warns) != 0 {
		t.Errorf("不该有 warning：%v", warns)
	}
	if got := flows[0].ReqBody; got != "a=1&b=2" {
		t.Fatalf("只有 params 没有 text 时应还原成 urlencoded 串，实际 %q", got)
	}
}

func TestHAR_ImportBase64PostData(t *testing.T) {
	binReq := []byte{0x00, 0x02, 0xff}
	hf := &harFile{Log: harLog{Version: "1.2", Entries: []harEntry{{
		Request: harRequest{
			Method: "POST", URL: "http://ok.com/up",
			PostData: &harPostData{
				MimeType: "application/octet-stream",
				Text:     base64.StdEncoding.EncodeToString(binReq),
				Encoding: "base64",
			},
		},
		Response: harResponse{Status: 200},
	}}}}
	flows, _ := harToFlows(hf)
	f := flows[0]
	if f.ReqBodyRawB64 != base64.StdEncoding.EncodeToString(binReq) {
		t.Fatalf("base64 请求体没保住原始字节：%q", f.ReqBodyRawB64)
	}
	// 原始字节保住了，重放才能逐字节还原
	spec := proxy.SpecFromFlow(f)
	if spec.BodyB64 != base64.StdEncoding.EncodeToString(binReq) || spec.Body != "" {
		t.Fatalf("SpecFromFlow 应优先用原始字节：%+v", spec)
	}
}

func TestFlowFile_RoundTrip(t *testing.T) {
	src, _ := sampleHARFlow()
	ff := flowsToFlowFile([]*proxy.Flow{src})
	if ff.Type != flowFileType || ff.Version != 1 {
		t.Fatalf("文件头不对：%+v", ff)
	}
	raw, err := json.Marshal(ff)
	if err != nil {
		t.Fatalf("序列化失败：%v", err)
	}
	got, perr := flowFileToFlows(raw)
	if perr != nil {
		t.Fatalf("解析失败：%v", perr)
	}
	if len(got) != 1 || got[0].ID != "f-1" || got[0].URL != src.URL {
		t.Fatalf("往返不一致：%+v", got)
	}
	// 二进制体在 .flow 里是无损的（这是它相对 HAR 的价值）
	if got[0].RespBodyBase64 != src.RespBodyBase64 {
		t.Fatal(".flow 往返丢了二进制响应体")
	}

	// 也接受「直接是一个数组」的形态
	arr, err2 := json.Marshal([]*proxy.Flow{src})
	if err2 != nil {
		t.Fatalf("序列化数组失败：%v", err2)
	}
	got2, perr2 := flowFileToFlows(arr)
	if perr2 != nil || len(got2) != 1 {
		t.Fatalf("数组形态应被接受：%v", perr2)
	}

	// 类型不对要明确报错，而不是当成空文件静默通过
	bad, _ := json.Marshal(flowFile{Type: "something-else", Flows: []*proxy.Flow{src}})
	if _, perr3 := flowFileToFlows(bad); perr3 == nil {
		t.Fatal("类型不匹配时应报错")
	}
	if _, perr4 := flowFileToFlows([]byte("不是 json")); perr4 == nil {
		t.Fatal("非法 JSON 应报错")
	}
}

// TestExportInlineFlows 钉住「界面直接送一批会话上来导出」这条契约
// （历史批次 / 导入的数据不在内核里，只认 id 会导出空文档）。
func TestExportInlineFlows(t *testing.T) {
	s := newTestServerWithProxy(t)
	src, _ := sampleHARFlow() // id = "f-1"，**没有**进过这个内核实例

	post := func(handler http.HandlerFunc, payload interface{}) *httptest.ResponseRecorder {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("构造请求体失败：%v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(raw))
		rec := httptest.NewRecorder()
		handler(rec, req)
		return rec
	}

	// 只送 id（内核里没有这条会话）→ 空文档。这正是需要 flows 形态的理由。
	rec := post(s.handleExportHAR, exportIDsBody{IDs: []string{"f-1"}})
	var empty harFile
	if err := json.Unmarshal(rec.Body.Bytes(), &empty); err != nil {
		t.Fatalf("解析空导出结果失败：%v", err)
	}
	if len(empty.Log.Entries) != 0 {
		t.Fatalf("内核里没有的 id 不该导出内容，实际 %d 条", len(empty.Log.Entries))
	}

	// 送 flows → 完整导出，且二进制响应体仍走 base64
	rec2 := post(s.handleExportHAR, exportIDsBody{Flows: []*proxy.Flow{src}})
	var hf harFile
	if err := json.Unmarshal(rec2.Body.Bytes(), &hf); err != nil {
		t.Fatalf("解析 HAR 失败：%v", err)
	}
	if len(hf.Log.Entries) != 1 {
		t.Fatalf("内联 flows 应导出 1 条，实际 %d 条", len(hf.Log.Entries))
	}
	if got := hf.Log.Entries[0].Response.Content.Encoding; got != "base64" {
		t.Errorf("二进制响应体应走 base64，encoding=%q", got)
	}
	if hf.Log.Entries[0].Request.PostData == nil || hf.Log.Entries[0].Request.PostData.Text != `{"a":1}` {
		t.Errorf("请求体没被导出：%+v", hf.Log.Entries[0].Request.PostData)
	}

	// .flow 同样认 flows 形态
	rec3 := post(s.handleExportFlow, exportIDsBody{Flows: []*proxy.Flow{src}})
	var ff flowFile
	if err := json.Unmarshal(rec3.Body.Bytes(), &ff); err != nil {
		t.Fatalf("解析 .flow 失败：%v", err)
	}
	if ff.Type != flowFileType || len(ff.Flows) != 1 || ff.Flows[0].URL != src.URL {
		t.Fatalf(".flow 内联导出不对：type=%q flows=%d", ff.Type, len(ff.Flows))
	}
	// 两种来源同时给出时以 flows 为准（界面不会这么发，但要有个确定的行为）
	rec4 := post(s.handleExportHAR, exportIDsBody{IDs: []string{"不存在"}, Flows: []*proxy.Flow{src}})
	var both harFile
	if err := json.Unmarshal(rec4.Body.Bytes(), &both); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if len(both.Log.Entries) != 1 {
		t.Fatalf("flows 与 ids 同时给出时应以 flows 为准，实际 %d 条", len(both.Log.Entries))
	}
}

// TestExportInlineFlowsBodyLimit 守住「大批次也能导出」：请求体上限按 128MB 放行
// （与导入端点同一口径）。曾经写成 8MB —— 一批二进制正文较大的会话会被 LimitReader
// 截断成非法 JSON，界面收到 400，用户看到的是「导出失败」却不知为什么。
func TestExportInlineFlowsBodyLimit(t *testing.T) {
	s := newTestServerWithProxy(t)
	src, _ := sampleHARFlow()
	// 约 12MB 的 body：超过旧的 8MB 上限，远低于新的 128MB
	src.ReqBody = strings.Repeat("A", 12<<20)
	raw, err := json.Marshal(exportIDsBody{Flows: []*proxy.Flow{src}})
	if err != nil {
		t.Fatalf("构造请求体失败：%v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(raw))
	rec := httptest.NewRecorder()
	s.handleExportFlow(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("大 body 导出应成功，实际 %d（%s）", rec.Code, strings.TrimSpace(rec.Body.String()))
	}
	var ff flowFile
	if err := json.Unmarshal(rec.Body.Bytes(), &ff); err != nil {
		t.Fatalf("解析 .flow 失败：%v", err)
	}
	if len(ff.Flows) != 1 || len(ff.Flows[0].ReqBody) != 12<<20 {
		t.Fatalf("大正文被截断了：flows=%d len=%d", len(ff.Flows), len(ff.Flows[0].ReqBody))
	}
}

func TestSelfLoopReason(t *testing.T) {
	mk := func(s string) *url.URL {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatalf("bad url %q: %v", s, err)
		}
		return u
	}
	cases := []struct {
		target string
		uiHost string
		reject bool
		why    string
	}{
		// 界面就开在 127.0.0.1:9001 —— 这些都会打到界面自己
		{"http://127.0.0.1:9001/api/capturing", "127.0.0.1:9001", true, "回环同端口"},
		{"http://localhost:9001/api/capturing", "127.0.0.1:9001", true, "别名同端口"},
		{"http://127.0.0.1:9001/x", "localhost:9001", true, "别名同端口（反向）"},
		{"http://192.168.1.5:9001/x", "192.168.1.5:9001", true, "同一主机同端口"},
		// 不该拦的
		{"http://127.0.0.1:8080/x", "127.0.0.1:9001", false, "端口不同"},
		{"https://example.com/x", "127.0.0.1:9001", false, "外站默认端口"},
		{"http://example.com:9001/x", "127.0.0.1:9001", false, "外站同端口但主机不同（不能误拦）"},
		{"http://192.168.1.9:9001/x", "127.0.0.1:9001", false, "同一网段另一台机器"},
	}
	for _, c := range cases {
		got := selfLoopReason(mk(c.target), c.uiHost) != ""
		if got != c.reject {
			t.Errorf("%s（%s）：reject=%v，期望 %v", c.target, c.why, got, c.reject)
		}
	}
	// uiHost 缺失时一律不拦（例如非 HTTP 场景调用）
	if selfLoopReason(mk("http://127.0.0.1:9001/x"), "") != "" {
		t.Error("uiHost 为空时不该拦")
	}
}

func TestHostHelpers(t *testing.T) {
	if got := portOfHost("127.0.0.1:9001"); got != "9001" {
		t.Errorf("portOfHost = %q", got)
	}
	if got := portOfHost("127.0.0.1"); got != "" {
		t.Errorf("无端口时应返回空串，实际 %q", got)
	}
	if got := hostOnly("127.0.0.1:9001"); got != "127.0.0.1" {
		t.Errorf("hostOnly = %q", got)
	}
	if got := hostOnly("[::1]:9001"); got != "[::1]" {
		t.Errorf("IPv6 hostOnly = %q", got)
	}
	for _, h := range []string{"127.0.0.1", "localhost", "::1", "[::1]"} {
		if !isLoopbackAlias(h) {
			t.Errorf("%q 应判为回环别名", h)
		}
	}
	if isLoopbackAlias("example.com") {
		t.Error("example.com 不是回环别名")
	}
}

// TestHAR_ExportStrictFields 验证严格 HAR 1.2 解析器所需的格式约束：
// - queryString 必须永远是数组：无 query 时输出 []，不能是 null；
// - startedDateTime 固定「毫秒 3 位 + Z」，不能随实际精度伸缩成 7 位（RFC3339Nano 的老毛病）；
// - statusText 不带状态码前缀（内部存的是 "200 OK"，HAR 要的是 "OK"）。
func TestHAR_ExportStrictFields(t *testing.T) {
	flow := &proxy.Flow{
		ID:          "f-9",
		Method:      "GET",
		URL:         "http://example.com/",
		Scheme:      "http",
		Host:        "example.com",
		Path:        "/",
		StatusCode:  200,
		StatusText:  "200 OK",
		Protocol:    "HTTP/1.1",
		ReqHeaders:  [][2]string{{"Host", "example.com"}},
		RespHeaders: [][2]string{{"Content-Type", "text/html"}},
		Time:        time.Date(2026, 11, 10, 8, 28, 42, 223456789, time.UTC),
	}
	hf := flowsToHAR([]*proxy.Flow{flow})
	if len(hf.Log.Entries) != 1 {
		t.Fatalf("entries = %d，期望 1", len(hf.Log.Entries))
	}
	e := hf.Log.Entries[0]

	if e.Request.QueryString == nil {
		t.Fatal("无 query 时 queryString 不能是 nil（会序列化成 null）")
	}
	rawReq, err := json.Marshal(e.Request)
	if err != nil {
		t.Fatalf("marshal request：%v", err)
	}
	if !bytes.Contains(rawReq, []byte(`"queryString":[]`)) {
		t.Errorf("request 里 queryString 不是空数组：%s", string(rawReq))
	}

	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z$`).MatchString(e.StartedDateTime) {
		t.Errorf("startedDateTime = %q，期望毫秒 3 位 + Z", e.StartedDateTime)
	}
	if e.StartedDateTime != "2026-11-10T08:28:42.223Z" {
		t.Errorf("startedDateTime = %q，期望 2026-11-10T08:28:42.223Z", e.StartedDateTime)
	}

	if e.Response.StatusText != "OK" {
		t.Errorf("response.statusText = %q，期望 OK", e.Response.StatusText)
	}
	if got := harStatusText(204, "204"); got != http.StatusText(204) {
		t.Errorf("statusText(204,\"204\") = %q，期望 %q", got, http.StatusText(204))
	}
	if got := harStatusText(200, ""); got != "OK" {
		t.Errorf("statusText(200,\"\") = %q，期望 OK", got)
	}
	if got := harStatusText(200, "2000 items"); got != "2000 items" {
		t.Errorf("statusText 误剥前缀：%q", got)
	}
}
