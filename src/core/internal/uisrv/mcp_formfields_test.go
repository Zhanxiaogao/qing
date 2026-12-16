package uisrv

import (
	"strings"
	"testing"

	"qing/core/internal/proxy"
)

// ：MCP 的表单字段结构化输出。
// 为什么值得单测：这段只在「外部 AI 读取」时跑，界面上看不见；
// 一旦解析写错，表现是「模型拿到半截字段」而不报错，很难被发现。
func TestFormFieldsFrom_Urlencoded(t *testing.T) {
	got := formFieldsFrom("application/x-www-form-urlencoded; charset=utf-8", "a=1&b=%E4%B8%AD%E6%96%87&a=2&empty=")
	if len(got) != 4 {
		t.Fatalf("字段数 = %d，期望 4: %#v", len(got), got)
	}
	if got[0][0] != "a" || got[0][1] != "1" {
		t.Fatalf("第 1 项 = %#v", got[0])
	}
	if got[1][0] != "b" || got[1][1] != "中文" {
		t.Fatalf("解码结果 = %#v", got[1])
	}
	// 重复键必须保留两行（与界面一致，不聚合）
	if got[2][0] != "a" || got[2][1] != "2" {
		t.Fatalf("重复键 = %#v", got[2])
	}
	if got[3][0] != "empty" || got[3][1] != "" {
		t.Fatalf("空值 = %#v", got[3])
	}
}

func TestFormFieldsFrom_Multipart(t *testing.T) {
	body := strings.Join([]string{
		"------B", `Content-Disposition: form-data; name="title"`, "", "hello", "",
		"------B", `Content-Disposition: form-data; name="doc"; filename="a.pdf"`, "Content-Type: application/pdf", "", "%PDF", "",
		"------B--", "",
	}, "\r\n")
	got := formFieldsFrom("multipart/form-data; boundary=----B", body)
	if len(got) != 2 {
		t.Fatalf("字段数 = %d，期望 2: %#v", len(got), got)
	}
	if got[0][0] != "title" || got[0][1] != "hello" {
		t.Fatalf("文本字段 = %#v", got[0])
	}
	if got[1][0] != "doc" || !strings.Contains(got[1][1], "a.pdf") || !strings.Contains(got[1][1], "application/pdf") {
		t.Fatalf("文件字段 = %#v", got[1])
	}
}

func TestFormFieldsFrom_IgnoresOtherTypes(t *testing.T) {
	for _, ct := range []string{"application/json", "text/plain", ""} {
		if got := formFieldsFrom(ct, `{"a":1}`); got != nil {
			t.Fatalf("%q 不该被当表单: %#v", ct, got)
		}
	}
}

func TestAppendFormFields_LimitAndLayout(t *testing.T) {
	var pairs []string
	for i := 0; i < 60; i++ {
		pairs = append(pairs, "k"+string(rune('a'+i%26))+"=v")
	}
	var b strings.Builder
	appendFormFields(&b, "表单字段", "application/x-www-form-urlencoded", strings.Join(pairs, "&"))
	out := b.String()
	if !strings.Contains(out, "## 表单字段（60 项）") {
		t.Fatalf("缺标题或计数: %s", out)
	}
	if strings.Count(out, "\n- ") != 51 { // 50 条 + 1 行省略说明
		t.Fatalf("列表行数不符（期望 50 条 + 1 行省略）: %d\n%s", strings.Count(out, "\n- "), out)
	}
	if !strings.Contains(out, "共 60 项，已列前 50 项") {
		t.Fatalf("缺省略说明: %s", out)
	}
}

// GET 没有正文时不应输出「请求体」段（ReqSize 含头部，>0 会误判）。
func TestRenderFlowDetail_NoBodySectionForEmptyBody(t *testing.T) {
	f := &proxy.Flow{
		ID: "f-empty", Method: "GET", URL: "http://example.com/x", Protocol: "HTTP/1.1",
		StatusCode: 200, StatusText: "OK",
		ReqHeaders: [][2]string{{"Host", "example.com"}}, ReqSize: 68,
		RespHeaders: [][2]string{{"Content-Type", "application/json"}}, RespSize: 2, RespBodySize: 2, RespBody: "{}",
	}
	out := renderFlowDetail(f, nil)
	if strings.Contains(out, "## 请求体") {
		t.Fatalf("空请求体不该出「请求体」段:\n%s", out)
	}
	if !strings.Contains(out, "## 响应体（2 字节）") {
		t.Fatalf("响应体段缺失或字节数不对:\n%s", out)
	}
}

// 有表单正文时：正文段 + 结构化字段段都在，且顺序是「正文 → 表单字段」。
func TestRenderFlowDetail_FormSectionAfterBody(t *testing.T) {
	f := &proxy.Flow{
		ID: "f-form", Method: "POST", URL: "http://example.com/login", Protocol: "HTTP/1.1",
		StatusCode: 200, StatusText: "OK",
		ReqHeaders: [][2]string{{"Content-Type", "application/x-www-form-urlencoded"}},
		ReqBody:    "u=a&p=b", ReqBodySize: 7,
	}
	out := renderFlowDetail(f, nil)
	iBody := strings.Index(out, "## 请求体（7 字节）")
	iForm := strings.Index(out, "## 表单字段（2 项）")
	if iBody < 0 || iForm < 0 || iForm < iBody {
		t.Fatalf("表单字段段缺失或顺序不对:\n%s", out)
	}
	if !strings.Contains(out, "- u = a") || !strings.Contains(out, "- p = b") {
		t.Fatalf("字段内容不对:\n%s", out)
	}
}

func TestListFlowCT(t *testing.T) {
	f := &proxy.Flow{ReqHeaders: [][2]string{{"Content-Type", "application/x-www-form-urlencoded; charset=utf-8"}}}
	if got := listFlowCT(f); got != " [application/x-www-form-urlencoded]" {
		t.Fatalf("请求 CT = %q", got)
	}
	f2 := &proxy.Flow{RespHeaders: [][2]string{{"Content-Type", "multipart/form-data; boundary=x"}}}
	if got := listFlowCT(f2); got != " [multipart/form-data]" {
		t.Fatalf("响应 CT 回落 = %q", got)
	}
	if got := listFlowCT(&proxy.Flow{}); got != "" {
		t.Fatalf("无 CT 应为空串，实得 %q", got)
	}
}
