package uisrv

import (
	"encoding/json"
	"net/http"
	"testing"

	"qing/core/internal/proxy"
)

func TestDynamicAssistEndpoints(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	// 1) POST /api/rewrite/dynamic/inspect 正常反查 + 模板试算
	reqBody, _ := json.Marshal(dynamicInspectReq{
		Raw:      `{"data":{"order_no":"ORD888888"}}`,
		Scope:    "auto",
		Target:   "ORD888888",
		Expr:     "{{req.data.order_no | list}}",
		Template: `{"code":0,"success":{{req.data.order_no | list}}}`,
	})
	rec := jsonReq(t, srv, http.MethodPost, "/api/rewrite/dynamic/inspect", string(reqBody))
	if rec.Code != 200 {
		t.Fatalf("inspect 状态码 = %d，期望 200：%s", rec.Code, rec.Body.String())
	}
	var got proxy.DynamicInspectResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析 inspect 响应失败：%v", err)
	}
	if !got.OK || len(got.Matches) == 0 || got.Matches[0].Path != "req.data.order_no" {
		t.Fatalf("反查结果不符：%+v", got)
	}
	if got.TemplateError != "" || got.TemplatePreview != `{"code":0,"success":["ORD888888"]}` {
		t.Fatalf("模板试算结果不符：err=%q preview=%q", got.TemplateError, got.TemplatePreview)
	}

	// 2) 不存在的 flowId 应返回 200 + ok=false 友好提示
	missBody, _ := json.Marshal(dynamicInspectReq{FlowID: "no-such-flow"})
	rec2 := jsonReq(t, srv, http.MethodPost, "/api/rewrite/dynamic/inspect", string(missBody))
	if rec2.Code != 200 {
		t.Fatalf("缺失 flowId 状态码 = %d，期望 200", rec2.Code)
	}
	var missResp map[string]any
	_ = json.Unmarshal(rec2.Body.Bytes(), &missResp)
	if missResp["ok"] != false || missResp["error"] == "" {
		t.Fatalf("期望 ok=false 且有错误说明，实际 %+v", missResp)
	}

	// 3) 非法 HTTP 方法检查
	if r := jsonReq(t, srv, http.MethodGet, "/api/rewrite/dynamic/inspect", ""); r.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET inspect 期望 405，实际 %d", r.Code)
	}
	if r := jsonReq(t, srv, http.MethodPost, "/api/rewrite/dynamic/recent", ""); r.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST recent 期望 405，实际 %d", r.Code)
	}

	// 4) GET /api/rewrite/dynamic/recent 空库正常返回 200 + items=[]
	rec3 := jsonReq(t, srv, http.MethodGet, "/api/rewrite/dynamic/recent?url=https://api.example.com/*&limit=10", "")
	if rec3.Code != 200 {
		t.Fatalf("recent 状态码 = %d，期望 200：%s", rec3.Code, rec3.Body.String())
	}
	var recent dynamicRecentResp
	if err := json.Unmarshal(rec3.Body.Bytes(), &recent); err != nil {
		t.Fatalf("解析 recent 响应失败：%v", err)
	}
	if !recent.OK || recent.Items == nil {
		t.Fatalf("recent 返回结构不符：%+v", recent)
	}
}
