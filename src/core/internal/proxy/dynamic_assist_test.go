package proxy

import (
	"net/url"
	"strings"
	"testing"
)

func TestInspectDynamicSample_FormWithJSONDataAndReverseLookup(t *testing.T) {
	data := url.QueryEscape(`{"vendor":"demo","order_no":"ORD100001","items":[{"code":"A1"}]}`)
	raw := "app_id=10001&data=" + data + "&devInfo=iPhone"

	res := InspectDynamicSample(nil, DynamicSampleInput{Raw: raw, Scope: "auto"}, "ORD100001", "", "")
	if !res.OK {
		t.Fatalf("期望 ok=true")
	}
	if res.DetectedFormat != "form" {
		t.Fatalf("期望识别为 form，实际 %q", res.DetectedFormat)
	}
	if len(res.Matches) == 0 {
		t.Fatalf("应反查命中 order_no，实际为空")
	}
	top := res.Matches[0]
	if top.Path != "req.data.order_no" || top.Expr != "{{req.data.order_no}}" {
		t.Fatalf("首选命中应为 req.data.order_no，实际 %+v", top)
	}
	if top.Rendered != "ORD100001" {
		t.Fatalf("渲染结果不符：got=%q", top.Rendered)
	}
	if top.RenderedList != `["ORD100001"]` {
		t.Fatalf("| list 渲染结果不符：got=%q", top.RenderedList)
	}
}

func TestInspectDynamicSample_ExplicitDataScopeForPartialJSON(t *testing.T) {
	// 用户只复制了 form 里 data 解包出来的子 JSON，并显式切到 req.data 域
	raw := `{"order_no":"ORD998877","count":2}`
	res := InspectDynamicSample(nil, DynamicSampleInput{Raw: raw, Scope: "data"}, "ORD998877", "{{req.data.order_no | list}}", `{"ok":true,"list":{{req.data.order_no | list}}}`)

	if res.DetectedFormat != "data" || res.ScopeUsed != "data" {
		t.Fatalf("期望 data 域，实际 format=%q scope=%q", res.DetectedFormat, res.ScopeUsed)
	}
	if len(res.Matches) == 0 || res.Matches[0].Path != "req.data.order_no" {
		t.Fatalf("显式 data 域反查失败：%+v", res.Matches)
	}
	if res.ExprError != "" || res.ExprPreview != `["ORD998877"]` {
		t.Fatalf("表达式试算失败：err=%q preview=%q", res.ExprError, res.ExprPreview)
	}
	if res.TemplateError != "" || res.TemplatePreview != `{"ok":true,"list":["ORD998877"]}` {
		t.Fatalf("模板试算失败：err=%q preview=%q", res.TemplateError, res.TemplatePreview)
	}
}

func TestInspectDynamicSample_RawHTTPAndTemplateError(t *testing.T) {
	rawHTTP := "POST /api/order/create?scene=app HTTP/1.1\r\n" +
		"Host: api.example.com\r\n" +
		"X-Token: tok_999\r\n" +
		"Content-Type: application/json\r\n\r\n" +
		`{"order_id":"ORD2026","tags":"A,B"}`

	res := InspectDynamicSample(nil, DynamicSampleInput{Raw: rawHTTP}, "tok_999", "{{req.headers.X-Token}}", `{"id":"{{req.json.missing}}"}`)
	if res.DetectedFormat != "http" {
		t.Fatalf("期望识别为 http，实际 %q", res.DetectedFormat)
	}
	if len(res.Matches) == 0 || res.Matches[0].Path != "req.headers.X-Token" {
		t.Fatalf("期望命中 req.headers.X-Token，实际 %+v", res.Matches)
	}
	if res.ExprPreview != "tok_999" {
		t.Fatalf("表达式预览不符：got=%q", res.ExprPreview)
	}
	if res.TemplateError == "" || !strings.Contains(res.TemplateError, "missing") {
		t.Fatalf("缺失变量时应返回模板错误，实际 %q", res.TemplateError)
	}

	// CSV 子项反查
	res2 := InspectDynamicSample(nil, DynamicSampleInput{Raw: rawHTTP}, "B", "", "")
	if len(res2.Matches) == 0 || res2.Matches[0].Path != "req.json.tags" {
		t.Fatalf("逗号列表子项应命中 req.json.tags，实际 %+v", res2.Matches)
	}
	if res2.Matches[0].RenderedList != `["A","B"]` {
		t.Fatalf("| list 应拆成数组，实际 %q", res2.Matches[0].RenderedList)
	}
}

func TestInspectDynamicSample_FlowSourcePreview(t *testing.T) {
	f := &Flow{
		ID:      "f-1",
		Method:  "POST",
		URL:     "https://api.example.com/v1/submit?uid=42",
		Path:    "/v1/submit?uid=42",
		ReqBody: `{"user":{"name":"alice"}}`,
		ReqHeaders: [][2]string{
			{"Content-Type", "application/json"},
			{"X-Req-Id", "req-77"},
		},
	}
	res := InspectDynamicSample(f, DynamicSampleInput{}, "alice", "", `{"u":"{{req.json.user.name}}","q":"{{req.query.uid}}"}`)
	if res.DetectedFormat != "flow" {
		t.Fatalf("期望 detectedFormat=flow，实际 %q", res.DetectedFormat)
	}
	if !strings.Contains(res.SampleRaw, "POST /v1/submit?uid=42 HTTP/1.1") {
		t.Fatalf("应返回格式化后的原始请求文本，实际 %q", res.SampleRaw)
	}
	if res.TemplateError != "" || res.TemplatePreview != `{"u":"alice","q":"42"}` {
		t.Fatalf("模板渲染不符：err=%q preview=%q", res.TemplateError, res.TemplatePreview)
	}
}
