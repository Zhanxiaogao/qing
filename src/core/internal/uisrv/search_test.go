package uisrv

// /api/flows/search 的协议级测试 + 「body 能被 /api/flows 的 q 过滤命中」防回归测试。
//
// 为什么这组测试关键：
// ① 搜索端点要能按 fields/op/cs/negate/limit/rows 正确取数、且 rows 只在显式请求时给短摘要；
// ② 旧的 /api/flows?q= 过滤读的是 Summary（头/体被清空）⇒「搜 body」恒不命中。
// 修好后必须能真的搜到 body —— 这是本轮要消灭的死代码，必须有回归护栏。

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"qing/core/internal/proxy"
)

type searchResp struct {
	IDs       []string     `json:"ids"`
	Total     int          `json:"total"`
	Scanned   int          `json:"scanned"`
	Truncated bool         `json:"truncated"`
	Rows      []proxy.Flow `json:"rows"`
}

func getSearch(t *testing.T, srv *Server, query string) searchResp {
	t.Helper()
	rec := jsonReqCT(t, srv, http.MethodGet, "/api/flows/search?"+query, "", "")
	if rec.Code != 200 {
		t.Fatalf("GET /api/flows/search = %d（body=%s）", rec.Code, rec.Body.String())
	}
	var out searchResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是 JSON：%v / %s", err, rec.Body.String())
	}
	return out
}

func containsID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func TestFlowSearchHandler_QueryFieldsLimitRows(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "api.example.com:443", "cdn.example.com:443")

	// fields=host 命中 api 那条
	got := getSearch(t, srv, "q=api&fields=host")
	if !containsID(got.IDs, ids[0]) || containsID(got.IDs, ids[1]) {
		t.Fatalf("q=api fields=host 应只命中 %q，实际 %v", ids[0], got.IDs)
	}
	if got.Total != len(got.IDs) {
		t.Errorf("total(%d) 应等于 len(ids)(%d)", got.Total, len(got.IDs))
	}

	// op=eq + fields=method（隧道会话 method = CONNECT）
	got = getSearch(t, srv, "q=CONNECT&fields=method&op=eq")
	if len(got.IDs) != 2 {
		t.Fatalf("method=CONNECT 应命中 2 条，实际 %v", got.IDs)
	}

	// limit=1 → 截断
	got = getSearch(t, srv, "q=CONNECT&fields=method&op=eq&limit=1")
	if len(got.IDs) != 1 || !got.Truncated {
		t.Fatalf("limit=1 应命中 1 条且 truncated=true：ids=%v truncated=%v", got.IDs, got.Truncated)
	}

	// 不带 rows → 无 rows 键
	rec := jsonReqCT(t, srv, http.MethodGet, "/api/flows/search?q=CONNECT&fields=method", "", "")
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if _, ok := raw["rows"]; ok {
		t.Error("未带 rows=1 时不应返回 rows 键")
	}

	// 带 rows=1 → 给命中前若干条摘要（不含 body）
	got = getSearch(t, srv, "q=CONNECT&fields=method&rows=1")
	if len(got.Rows) != 2 {
		t.Fatalf("rows=1 应返回 2 条摘要，实际 %d", len(got.Rows))
	}
	if got.Rows[0].ReqBody != "" || got.Rows[0].RespBody != "" || got.Rows[0].ReqHeaders != nil {
		t.Errorf("rows 必须是摘要（不含 body/头）：%+v", got.Rows[0])
	}
}

// seedBodyFlow 通过真实「重放」链路造一条带 body 的会话（uisrv 包内没有直接写库的入口）。
func seedBodyFlow(t *testing.T, srv *Server, reqBody, respBody string) *proxy.Flow {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, respBody)
	}))
	t.Cleanup(up.Close)
	f, err := srv.srv.Replay(proxy.ReplaySpec{Method: "POST", URL: up.URL + "/echo", Body: reqBody})
	if err != nil {
		t.Fatalf("Replay 造会话失败：%v", err)
	}
	return f
}

// 回归护栏：修好 keywordHit 后，/api/flows?q= 必须能命中 body。
func TestFlowsKeywordFilter_MatchesBody(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	f := seedBodyFlow(t, srv, "REQ_UNIQUE_MARK", "RESP_UNIQUE_MARK")

	// 请求体 / 响应体命中
	for _, q := range []string{"req_unique_mark", "RESP_UNIQUE_MARK"} {
		rec := jsonReqCT(t, srv, http.MethodGet, "/api/flows?q="+q, "", "")
		if rec.Code != 200 {
			t.Fatalf("GET /api/flows?q=%s = %d", q, rec.Code)
		}
		var out []proxy.Flow
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("解析失败：%v", err)
		}
		if !containsID(flowIDs(out), f.ID) {
			t.Errorf("q=%s 应命中带 body 的会话 %q（body 过滤修复的回归护栏），实际 %v", q, f.ID, flowIDs(out))
		}
	}
}

// 搜索端点同样能搜到 body（走内核全量数据）。
func TestFlowSearchHandler_MatchesBody(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	f := seedBodyFlow(t, srv, "REQ_UNIQUE_MARK", "RESP_UNIQUE_MARK")

	if got := getSearch(t, srv, "q=resp_unique_mark&fields=respBody"); !containsID(got.IDs, f.ID) {
		t.Errorf("fields=respBody 应命中 %q，实际 %v", f.ID, got.IDs)
	}
	if got := getSearch(t, srv, "q=req_unique_mark&fields=reqBody"); !containsID(got.IDs, f.ID) {
		t.Errorf("fields=reqBody 应命中 %q，实际 %v", f.ID, got.IDs)
	}
}

// 协议级回归：deep=1 深度搜索 Unicode 转义 & fields=all 命中自定义请求/响应头。
func TestFlowSearchHandler_DeepAndAllHeaders(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Custom-Resp", "resp-hdr-val-77")
		_, _ = io.WriteString(w, `{"text":"\u6d4b\u8bd5\u4e2d\u6587"}`) // 测试中文
	}))
	t.Cleanup(up.Close)
	f, err := srv.srv.Replay(proxy.ReplaySpec{
		Method:  "POST",
		URL:     up.URL + "/hdr",
		Headers: [][2]string{{"X-Custom-Req", "req-hdr-val-88"}},
		Body:    `{"k":"v"}`,
	})
	if err != nil {
		t.Fatalf("Replay 失败：%v", err)
	}
	if got := getSearch(t, srv, "q=req-hdr-val-88&fields=all"); !containsID(got.IDs, f.ID) {
		t.Errorf("fields=all 应命中请求头，实际 %v", got.IDs)
	}
	if got := getSearch(t, srv, "q=x-custom-resp:resp-hdr-val-77&fields=all"); !containsID(got.IDs, f.ID) {
		t.Errorf("fields=all 应命中无空格响应头，实际 %v", got.IDs)
	}
	if got := getSearch(t, srv, "q=%E6%B5%8B%E8%AF%95%E4%B8%AD%E6%96%87&fields=all&deep=1"); !containsID(got.IDs, f.ID) {
		t.Errorf("deep=1 应命中 \\uXXXX 转义中文，实际 %v", got.IDs)
	}
}

func flowIDs(flows []proxy.Flow) []string {
	out := make([]string, 0, len(flows))
	for i := range flows {
		out = append(out, flows[i].ID)
	}
	return out
}
