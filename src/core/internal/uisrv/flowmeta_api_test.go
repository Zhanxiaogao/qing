package uisrv

// 会话元数据接口（高亮 / 备注）的闸门与回环测试。
//
// 为什么这组测试不可省：
// 本轮交付的核心承诺是「**每个搜索条件都能生效**」。而高亮/备注原本连**数据来源**都没有
// （前端读的是 f.highlights / f.note，后端根本没这两个字段），所以光写接口是不够的 ——
// 必须证明「写进去的值经过完整 HTTP 链路（lanGuard → csrfGuard → handler → proxy 内存）
// 之后，能原样从 /api/flows 读回来」，否则用户看到的就是又一次「设了但搜不到」。
//
// 与 proxy 包内单测的分工：
// - proxy/flowmeta_test.go 负责 PatchFlows 的语义细节（patch 语义、未命中、深拷贝）；
// - 本文件负责**协议与链路**：Content-Type 闸门、非法取值拒绝、GET 回环、计数正确。
// 两者都不覆盖的部分（前端 searchHits 的字段取值）由 CDP 界面自验的 assert_find.js 兜底。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// jsonReqCT 是 jsonReq 的可控版本：contentType 传空串可复现「浏览器简单请求」场景。
func jsonReqCT(t *testing.T, srv *Server, method, path, body, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Accept-Language", i18n.DefaultLocale)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

// seedTunnelFlows 真实播两条会话并返回它们的 id。
//
// 为什么用 OnTunnelOpen 而不是伪造 Flow：它是 proxy 包**唯一**对外的「入库并上屏」入口，
// 走的是和真实抓包完全相同的 publish 路径 —— 这样测试里的会话与线上会话同源，
// 不存在「测试能过但真机上字段在哪一层丢了」的盲区。
func seedTunnelFlows(t *testing.T, srv *Server, targets ...string) []string {
	t.Helper()
	ids := make([]string, 0, len(targets))
	for _, tg := range targets {
		id := srv.srv.OnTunnelOpen("127.0.0.1:49999", tg)
		if id == "" {
			t.Fatalf("OnTunnelOpen(%q) 未返回 id", tg)
		}
		ids = append(ids, id)
	}
	return ids
}

// getFlows 读回 GET /api/flows 的完整列表（摘要）。
func getFlows(t *testing.T, srv *Server) []proxy.Flow {
	t.Helper()
	rec := jsonReqCT(t, srv, http.MethodGet, "/api/flows", "", "")
	if rec.Code != 200 {
		t.Fatalf("GET /api/flows = %d（body=%s）", rec.Code, rec.Body.String())
	}
	var out []proxy.Flow
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("GET /api/flows 不是 Flow 数组：%v / %s", err, rec.Body.String())
	}
	return out
}

func flowByID(t *testing.T, flows []proxy.Flow, id string) *proxy.Flow {
	t.Helper()
	for i := range flows {
		if flows[i].ID == id {
			return &flows[i]
		}
	}
	return nil
}

// metaResp 是两个端点共用的响应体。
type metaResp struct {
	OK      bool   `json:"ok"`
	Updated int    `json:"updated"`
	Value   string `json:"value"`
	Error   string `json:"error"`
}

func decodeMeta(t *testing.T, rec *httptest.ResponseRecorder) metaResp {
	t.Helper()
	var got metaResp
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是 JSON：%v / %s", err, rec.Body.String())
	}
	return got
}

func postMeta(t *testing.T, srv *Server, path string, ids []string, value string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"ids": ids, "value": value})
	return jsonReqCT(t, srv, http.MethodPost, path, string(body), "application/json")
}

// ===========================================================================
// 高亮
// ===========================================================================

func TestFlowHighlightEndpoint_RejectsMissingContentType(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "api.example.com:443")

	// 浏览器「简单请求」（text/plain）不带预检，csrfGuard 必须把它挡在业务之前
	body := `{"ids":["` + ids[0] + `"],"value":"red"}`
	if rec := jsonReqCT(t, srv, http.MethodPost, "/api/flows/highlight", body, "text/plain"); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain 状态码 = %d，期望 415（body=%s）", rec.Code, rec.Body.String())
	}
	// 完全不带 Content-Type
	if rec := jsonReqCT(t, srv, http.MethodPost, "/api/flows/highlight", body, ""); rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("无 Content-Type 状态码 = %d，期望 415", rec.Code)
	}
	// 关键：被拒之后内存里不能有半点改动
	if f := flowByID(t, getFlows(t, srv), ids[0]); f == nil || f.Highlight != "" {
		t.Fatalf("被 415 拒绝的请求竟然改动了数据：%+v", f)
	}
}

func TestFlowMetaEndpoints_MethodNotAllowed(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	for _, p := range []string{"/api/flows/highlight", "/api/flows/remark"} {
		rec := jsonReqCT(t, srv, http.MethodGet, p, "", "")
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s = %d，期望 405", p, rec.Code)
		}
	}
}

func TestFlowHighlightEndpoint_RejectsInvalidValue(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "api.example.com:443")

	// 先设一个合法值当基线，验证「拒绝后状态不变」
	if rec := postMeta(t, srv, "/api/flows/highlight", ids, "blue"); rec.Code != 200 {
		t.Fatalf("基线设置失败：%d %s", rec.Code, rec.Body.String())
	}

	for _, bad := range []string{"pink", "Red", "gray", "strikethrough"} {
		rec := postMeta(t, srv, "/api/flows/highlight", ids, bad)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("非法高亮 %q 状态码 = %d，期望 400", bad, rec.Code)
			continue
		}
		got := decodeMeta(t, rec)
		if got.OK {
			t.Errorf("非法高亮 %q 的响应 ok=true", bad)
		}
		// 报错必须列出可用取值，否则界面只能弹一句"失败"
		if !strings.Contains(got.Error, "red") || !strings.Contains(got.Error, "strike") {
			t.Errorf("非法高亮 %q 的错误信息没列出可用取值：%q", bad, got.Error)
		}
	}
	// 非法写入一律不得落库 —— 否则会制造出「搜不出来」的脏数据，正是本轮要消灭的
	if f := flowByID(t, getFlows(t, srv), ids[0]); f == nil || f.Highlight != "blue" {
		t.Fatalf("非法写入污染了数据：%+v", f)
	}
}

func TestFlowHighlightEndpoint_BadJSON(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	if rec := jsonReqCT(t, srv, http.MethodPost, "/api/flows/highlight", "not-json", "application/json"); rec.Code != http.StatusBadRequest {
		t.Fatalf("非 JSON 请求体状态码 = %d，期望 400", rec.Code)
	}
}

// 主路径回环：POST 写入 → 从 /api/flows 读回，字段必须原样在。
func TestFlowHighlightEndpoint_RoundTrip(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "a.example.com:443", "b.example.com:443", "c.example.com:443")

	rec := postMeta(t, srv, "/api/flows/highlight", ids, "teal")
	if rec.Code != 200 {
		t.Fatalf("状态码 = %d（body=%s）", rec.Code, rec.Body.String())
	}
	got := decodeMeta(t, rec)
	if !got.OK || got.Updated != 3 {
		t.Fatalf("ok=%v updated=%d，期望 true/3", got.OK, got.Updated)
	}
	if got.Value != "teal" {
		t.Errorf("回显 value = %q，期望 teal", got.Value)
	}

	flows := getFlows(t, srv)
	for _, id := range ids {
		f := flowByID(t, flows, id)
		if f == nil {
			t.Fatalf("列表里找不到 %s", id)
		}
		if f.Highlight != "teal" {
			t.Errorf("%s 的高亮 = %q，期望 teal（写进去没读回来 = 搜索条件失效）", id, f.Highlight)
		}
	}

	// 取消高亮：空串是**合法且必要**的取值（Control+0）
	rec = postMeta(t, srv, "/api/flows/highlight", ids, "")
	if rec.Code != 200 {
		t.Fatalf("取消高亮状态码 = %d（body=%s）", rec.Code, rec.Body.String())
	}
	if got := decodeMeta(t, rec); got.Updated != 3 {
		t.Fatalf("取消高亮 updated=%d，期望 3", got.Updated)
	}
	flows = getFlows(t, srv)
	for _, id := range ids {
		if f := flowByID(t, flows, id); f == nil || f.Highlight != "" {
			t.Fatalf("%s 取消高亮后仍为 %+v", id, f)
		}
	}
}

// 会话可能已因 5000 条上限被淘汰 —— 界面不该为此弹错误框，返回 ok=true / updated=0。
func TestFlowMetaEndpoints_UnknownIDsAreNotErrors(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	for _, p := range []string{"/api/flows/highlight", "/api/flows/remark"} {
		v := "red"
		if strings.HasSuffix(p, "remark") {
			v = "备注"
		}
		rec := postMeta(t, srv, p, []string{"f-999999"}, v)
		if rec.Code != 200 {
			t.Fatalf("%s 未知 id 状态码 = %d，期望 200", p, rec.Code)
		}
		got := decodeMeta(t, rec)
		if !got.OK || got.Updated != 0 {
			t.Fatalf("%s 未知 id：ok=%v updated=%d，期望 true/0", p, got.OK, got.Updated)
		}
	}
	// 空 ids 同理
	if rec := postMeta(t, srv, "/api/flows/highlight", nil, "red"); rec.Code != 200 {
		t.Fatalf("空 ids 状态码 = %d，期望 200", rec.Code)
	}
}

// ===========================================================================
// 备注
// ===========================================================================

func TestFlowRemarkEndpoint_RoundTripAndTrim(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "login.example.com:443", "pay.example.com:443")

	// 首尾空白必须被去掉：备注框里手滑敲的空格会污染「备注」搜索结果
	rec := postMeta(t, srv, "/api/flows/remark", ids, "  待复测：改了签名  ")
	if rec.Code != 200 {
		t.Fatalf("状态码 = %d（body=%s）", rec.Code, rec.Body.String())
	}
	got := decodeMeta(t, rec)
	if !got.OK || got.Updated != 2 {
		t.Fatalf("ok=%v updated=%d，期望 true/2", got.OK, got.Updated)
	}
	if got.Value != "待复测：改了签名" {
		t.Errorf("回显 value = %q，期望已去空白", got.Value)
	}

	flows := getFlows(t, srv)
	for _, id := range ids {
		f := flowByID(t, flows, id)
		if f == nil {
			t.Fatalf("列表里找不到 %s", id)
		}
		if f.Remark != "待复测：改了签名" {
			t.Errorf("%s 的备注 = %q", id, f.Remark)
		}
		// 写备注不该顺手设高亮（两条独立的搜索条件）
		if f.Highlight != "" {
			t.Errorf("%s 只写备注，高亮却被设成了 %q", id, f.Highlight)
		}
	}

	// 空串 = 清除备注（不是错误）
	rec = postMeta(t, srv, "/api/flows/remark", ids, "   ") // 纯空白也归一成空 = 清除
	if rec.Code != 200 {
		t.Fatalf("清除备注状态码 = %d（body=%s）", rec.Code, rec.Body.String())
	}
	flows = getFlows(t, srv)
	for _, id := range ids {
		if f := flowByID(t, flows, id); f == nil || f.Remark != "" {
			t.Fatalf("%s 清除备注后仍为 %+v", id, f)
		}
	}
}

func TestFlowRemarkEndpoint_TooLong(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "api.example.com:443")

	// 上限按**字符数**算：中文 2001 字应被拒（若按字节算 667 字就会被误拒）
	long := strings.Repeat("测", remarkMaxRunes+1)
	rec := postMeta(t, srv, "/api/flows/remark", ids, long)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("超长备注状态码 = %d，期望 400（body=%s）", rec.Code, rec.Body.String())
	}
	if errMsg := decodeMeta(t, rec).Error; !strings.Contains(errMsg, "2000") {
		t.Errorf("错误信息应写明上限字数，实际 %q", errMsg)
	}
	// 恰好等长必须通过
	ok := strings.Repeat("测", remarkMaxRunes)
	if rec := postMeta(t, srv, "/api/flows/remark", ids, ok); rec.Code != 200 {
		t.Fatalf("恰好 %d 字应被接受，实际 %d（body=%s）", remarkMaxRunes, rec.Code, rec.Body.String())
	}
	// 被拒的写入不得落库，通过的这条要在
	f := flowByID(t, getFlows(t, srv), ids[0])
	if f == nil || len([]rune(f.Remark)) != remarkMaxRunes {
		t.Fatalf("备注落库长度不对：%+v", f)
	}
}

// 备注里存 CJK 与 JSON 特殊字符必须原样往返（否则「备注」搜索永远搜不中）。
func TestFlowRemarkEndpoint_SpecialCharactersSurvive(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "api.example.com:443")

	want := `引号"与反斜杠\与换行\n与emoji✅`
	rec := postMeta(t, srv, "/api/flows/remark", ids, want)
	if rec.Code != 200 {
		t.Fatalf("状态码 = %d（body=%s）", rec.Code, rec.Body.String())
	}
	f := flowByID(t, getFlows(t, srv), ids[0])
	if f == nil {
		t.Fatal("取不到会话")
	}
	if f.Remark != want {
		t.Fatalf("备注往返后变了：\n got=%q\nwant=%q", f.Remark, want)
	}
}

// 高亮与备注是**两条独立**的搜索条件，一次请求只该动其中一个。
func TestFlowMetaEndpoints_FieldsAreIndependent(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "api.example.com:443")

	if rec := postMeta(t, srv, "/api/flows/highlight", ids, "yellow"); rec.Code != 200 {
		t.Fatalf("设高亮失败：%s", rec.Body.String())
	}
	if rec := postMeta(t, srv, "/api/flows/remark", ids, "备注A"); rec.Code != 200 {
		t.Fatalf("设备注失败：%s", rec.Body.String())
	}
	f := flowByID(t, getFlows(t, srv), ids[0])
	if f == nil {
		t.Fatal("取不到会话")
	}
	if f.Highlight != "yellow" || f.Remark != "备注A" {
		t.Fatalf("两个字段未同时保留：highlight=%q remark=%q", f.Highlight, f.Remark)
	}

	// 再改其中一个，另一个必须不动
	if rec := postMeta(t, srv, "/api/flows/remark", ids, "备注B"); rec.Code != 200 {
		t.Fatalf("改备注失败：%s", rec.Body.String())
	}
	f = flowByID(t, getFlows(t, srv), ids[0])
	if f.Highlight != "yellow" {
		t.Errorf("改备注把高亮冲掉了：%q", f.Highlight)
	}
	if f.Remark != "备注B" {
		t.Errorf("备注未更新：%q", f.Remark)
	}
}
