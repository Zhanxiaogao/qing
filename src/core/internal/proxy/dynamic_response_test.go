package proxy

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// 动态请求 / 动态响应模板。用户场景：请求 data 里的单号回显到响应
// data.success，单号可能是字符串或数组。

func formFlow(body string) *Flow {
	f := newTestFlow()
	f.Method = "POST"
	f.ReqBody = body
	f.ReqHeaders = [][2]string{
		{"Content-Type", "application/x-www-form-urlencoded"},
		{"X-Token", "abc123"},
	}
	return f
}

const dynamicTemplate = `{"code":0,"msg":"成功","data":{"success":{{req.data.order_no | list}},"fail":{},"detail":{}}}`
const dynamicTemplateWithNos = `{"code":0,"msg":"成功","data":{"success":{{req.data.order_nos | list}},"fail":{},"detail":{}}}`

func TestRenderDynamic_SingleOrderNoToList(t *testing.T) {
	data := url.QueryEscape(`{"vendor":"demo","order_no":"ORD100001"}`)
	f := formFlow("app_id=10001&data=" + data + "&devInfo=iPhone")
	out, err := renderDynamicResponse(dynamicTemplate, f)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	want := `{"code":0,"msg":"成功","data":{"success":["ORD100001"],"fail":{},"detail":{}}}`
	if out != want {
		t.Fatalf("单号没有变成单元素数组\n got=%s\nwant=%s", out, want)
	}
}

func TestRenderDynamic_ArrayOrderNo(t *testing.T) {
	data := url.QueryEscape(`{"order_no":["ORD1","ORD2"]}`)
	f := formFlow("data=" + data)
	out, err := renderDynamicResponse(dynamicTemplate, f)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, `"success":["ORD1","ORD2"]`) {
		t.Fatalf("数组单号应原样输出，实际 %s", out)
	}
}

func TestRenderDynamic_MultipartData(t *testing.T) {
	crlf := "\r\n"
	body := "--B" + crlf +
		`Content-Disposition: form-data; name="data"` + crlf + crlf +
		`{"order_no":"ORD100002"}` + crlf +
		"--B" + crlf +
		`Content-Disposition: form-data; name="img"; filename="a.jpg"` + crlf +
		"Content-Type: image/jpeg" + crlf + crlf + "<binary>" + crlf +
		"--B--" + crlf
	f := newTestFlow()
	f.Method = "POST"
	f.ReqBody = body
	f.ReqHeaders = [][2]string{{"Content-Type", "multipart/form-data; boundary=B"}}
	out, err := renderDynamicResponse(dynamicTemplate, f)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, `["ORD100002"]`) {
		t.Fatalf("multipart 的 data 未解析出来：%s", out)
	}
}

func TestRenderDynamic_JSONBodyData(t *testing.T) {
	f := newTestFlow()
	f.Method = "POST"
	f.ReqBody = `{"data":{"order_no":"ORD9"}}`
	f.ReqHeaders = [][2]string{{"Content-Type", "application/json; charset=utf-8"}}
	out, err := renderDynamicResponse(dynamicTemplate, f)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, `["ORD9"]`) {
		t.Fatalf("JSON body 的 data 未解析出来：%s", out)
	}
}

func TestRenderDynamic_RequestContext(t *testing.T) {
	f := formFlow("a=1&data=%7B%22order_no%22%3A%22ORD9%22%7D")
	f.URL = "https://api.example.com/x?q=hello&multi=1&multi=2"
	f.Path = "/x?q=hello&multi=1&multi=2"
	tpl := `{"m":"{{req.method}}","p":"{{req.path}}","q":"{{req.query.q}}","h":"{{req.headers.X-Token}}","f":"{{req.form.a}}"}`
	out, err := renderDynamicResponse(tpl, f)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("结果不是 JSON: %v / %s", err, out)
	}
	if got["m"] != "POST" || got["p"] != "/x" || got["q"] != "hello" || got["h"] != "abc123" || got["f"] != "1" {
		t.Fatalf("请求上下文取值不符：%+v", got)
	}
}

func TestRenderDynamic_NestedAndEscaping(t *testing.T) {
	data := url.QueryEscape(`{"list":[{"order_no":"A"}],"msg":"a\"b"}`)
	f := formFlow("data=" + data)
	tpl := `{"n":"{{req.data.list[0].order_no}}","msg":"{{req.data.msg}}"}`
	out, err := renderDynamicResponse(tpl, f)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("结果不是 JSON: %v / %s", err, out)
	}
	if got["n"] != "A" || got["msg"] != `a"b` {
		t.Fatalf("嵌套/转义不符：%+v", got)
	}
}

func TestRenderDynamic_MissingOrInvalid(t *testing.T) {
	f := formFlow("data=%7B%7D")
	if _, err := renderDynamicResponse(`{"x":"{{req.data.nope}}"}`, f); err == nil {
		t.Fatal("变量不存在时应报错")
	}
	if _, err := renderDynamicResponse(`{"x":1,}`, f); err == nil {
		t.Fatal("模板不是合法 JSON 时应报错")
	}
	if _, err := renderDynamicResponse(`{"x":"{{req.data.nope | upper}}"}`, f); err == nil {
		t.Fatal("不支持的修饰符应报错")
	}
}

func TestApplyReplaceResponse_Dynamic(t *testing.T) {
	f := formFlow("data=" + url.QueryEscape(`{"order_no":"ORD7"}`))
	resp := &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{}}
	body := []byte(`{"code":0,"data":{}}`)
	r := &Rule{
		ID: "r", Enabled: true, Kind: "response", Type: typeReplaceResponse, URLPattern: "*",
		BodyOn: boolPtr(true), BodyValue: dynamicTemplate, BodyType: bodyTypeDynamic,
	}
	applyReplaceResponse(f, resp, &body, r)
	if !strings.Contains(string(body), `"success":["ORD7"]`) {
		t.Fatalf("动态响应未写入，实际 %s", string(body))
	}
	if f.RespBody != string(body) {
		t.Fatalf("f.RespBody 未同步：%q", f.RespBody)
	}
}

func TestApplyReplaceResponse_DynamicFailureKeepsBody(t *testing.T) {
	f := formFlow("data=%7B%7D")
	resp := &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{}}
	orig := `{"code":0,"data":{"orig":1}}`
	body := []byte(orig)
	r := &Rule{
		ID: "r", Enabled: true, Kind: "response", Type: typeReplaceResponse, URLPattern: "*",
		BodyOn: boolPtr(true), BodyValue: `{"x":"{{req.data.nope}}"}`, BodyType: bodyTypeDynamic,
	}
	applyReplaceResponse(f, resp, &body, r)
	if string(body) != orig {
		t.Fatalf("渲染失败必须原样放行，实际 %q", string(body))
	}
	found := false
	for _, n := range f.Notes {
		if strings.Contains(n, "动态响应未应用") {
			found = true
		}
	}
	if !found {
		t.Fatalf("应记录一条备注，实际 %v", f.Notes)
	}
}

func TestRewriteRequestPhase_Dynamic(t *testing.T) {
	f := formFlow("data=" + url.QueryEscape(`{"order_no":"ORD7","vendor":"demo"}`) + "&devInfo=iPhone")
	body := []byte(f.ReqBody)
	req := reqFlow(f)
	s := New("127.0.0.1:0", nil)
	setRulesInMemory(s, []*Rule{{
		ID: "r", Enabled: true, Kind: "request", Type: typeReplaceRequest, URLPattern: "*",
		BodyOn: boolPtr(true), BodyType: bodyTypeDynamic,
		BodyValue: `{"key":"{{req.data.order_no}}","vendor":"{{req.data.vendor}}"}`,
	}})
	s.rewriteRequestPhase(f, req, &body)
	if string(body) != `{"key":"ORD7","vendor":"demo"}` {
		t.Fatalf("动态请求未写入，实际 %s", string(body))
	}
	if f.ReqBody != string(body) {
		t.Fatalf("f.ReqBody 未同步：%q", f.ReqBody)
	}
}

func TestRewriteRequestPhase_DynamicFailureKeepsBody(t *testing.T) {
	f := formFlow("data=%7B%7D")
	orig := f.ReqBody
	body := []byte(orig)
	req := reqFlow(f)
	s := New("127.0.0.1:0", nil)
	setRulesInMemory(s, []*Rule{{
		ID: "r", Enabled: true, Kind: "request", Type: typeReplaceRequest, URLPattern: "*",
		BodyOn: boolPtr(true), BodyType: bodyTypeDynamic,
		BodyValue: `{"x":"{{req.data.nope}}"}`,
	}})
	s.rewriteRequestPhase(f, req, &body)
	if string(body) != orig {
		t.Fatalf("渲染失败必须原样放行，实际 %q", string(body))
	}
	found := false
	for _, n := range f.Notes {
		if strings.Contains(n, "动态请求未应用") {
			found = true
		}
	}
	if !found {
		t.Fatalf("应记录一条备注，实际 %v", f.Notes)
	}
}

func TestRenderDynamic_CommaSeparatedList(t *testing.T) {
	data := url.QueryEscape(`{"order_nos":"ORD1,ORD2, ORD3"}`)
	f := formFlow("data=" + data)
	out, err := renderDynamicResponse(dynamicTemplateWithNos, f)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, `"success":["ORD1","ORD2","ORD3"]`) {
		t.Fatalf("逗号分隔单号应拆成数组，实际 %s", out)
	}
}

func TestRenderDynamic_CommaEmptyAndSingle(t *testing.T) {
	f := formFlow("data=" + url.QueryEscape(`{"order_nos":"ORD1"}`))
	out, err := renderDynamicResponse(dynamicTemplateWithNos, f)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, `"success":["ORD1"]`) {
		t.Fatalf("单值应包成单元素数组，实际 %s", out)
	}
	f = formFlow("data=" + url.QueryEscape(`{"order_nos":""}`))
	out, err = renderDynamicResponse(dynamicTemplateWithNos, f)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, `"success":[]`) {
		t.Fatalf("空串应输出空数组，实际 %s", out)
	}
}
