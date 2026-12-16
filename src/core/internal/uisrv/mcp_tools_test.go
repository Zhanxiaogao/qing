package uisrv

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"qing/core/internal/mcpsrv"
	"qing/core/internal/proxy"
)

func newTestBodyStore(t *testing.T) *mcpsrv.BodyStore {
	t.Helper()
	s, err := mcpsrv.NewBodyStore(filepath.Join(t.TempDir(), "mcp-body"))
	if err != nil {
		t.Fatalf("NewBodyStore: %v", err)
	}
	return s
}

// SPEC §8.1 U3 / U6：渲染单条会话 —— 头全量、文本 body 内联≤8KB、二进制只给路径。
func TestRenderFlowDetail_TextBody(t *testing.T) {
	store := newTestBodyStore(t)
	big := strings.Repeat("x", 200*1024)

	f := &proxy.Flow{
		ID:         "f1",
		Method:     "POST",
		URL:        "https://api.example/login",
		StatusCode: 200,
		StatusText: "OK",
		Protocol:   "h2",
		DurationMs: 42,
		Time:       time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC),
		ReqHeaders: [][2]string{
			{"Content-Type", "application/json"},
			{"Authorization", "Bearer secret"},
		},
		RespHeaders: [][2]string{{"Content-Type", "text/plain; charset=utf-8"}},
		ReqBody:     `{"user":"a"}`,
		ReqSize:     13,
		RespBody:    big,
		RespSize:    len(big),
	}

	out := renderFlowDetail(f, store)

	if !strings.Contains(out, "POST https://api.example/login") {
		t.Fatalf("缺请求行：%s", out)
	}
	// 头部必须全量（AI 排查经常要看 Authorization / Content-Type）
	if !strings.Contains(out, "Authorization: Bearer secret") {
		t.Fatalf("请求头应全量输出：%s", out)
	}
	// 文本 body 内联，且必须标出截断
	if !strings.Contains(out, "已截断") {
		t.Fatalf("200KB body 应标截断：%s", out[:200])
	}
	// 必须给落盘路径
	if !strings.Contains(out, "完整内容已落盘") {
		t.Fatalf("应给出落盘路径：%s", out[:400])
	}
	// 内联长度不该超过 8KB（加上其它段落留点余量）
	if len(out) > 40*1024 {
		t.Fatalf("输出 %d 字节，明显超预期（内联应≤8KB）", len(out))
	}
}

func TestRenderFlowDetail_BinaryBody(t *testing.T) {
	store := newTestBodyStore(t)
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01, 0x02}
	f := &proxy.Flow{
		ID:             "bin1",
		Method:         "GET",
		URL:            "https://a.example/logo.png",
		StatusCode:     200,
		RespHeaders:    [][2]string{{"Content-Type", "image/png"}},
		RespBodyBase64: encodeStd(png),
		RespSize:       len(png),
	}

	out := renderFlowDetail(f, store)
	if !strings.Contains(out, "二进制") {
		t.Fatalf("应标为二进制：%s", out)
	}
	if !strings.Contains(out, "image/png") {
		t.Fatalf("应给出 mime：%s", out)
	}
	if !strings.Contains(out, "完整内容已落盘") {
		t.Fatalf("二进制也必须给路径：%s", out)
	}
}

// store 为 nil 时不能崩，且仍要给出内容（内置 AI 在 MCP 未启用时走这条路）。
func TestRenderFlowDetail_NilStore(t *testing.T) {
	f := &proxy.Flow{
		ID:       "x",
		Method:   "GET",
		URL:      "https://a/",
		RespBody: "hello body",
		RespSize: 10,
	}
	out := renderFlowDetail(f, nil)
	if !strings.Contains(out, "hello body") {
		t.Fatalf("没有 store 时也应内联文本：%s", out)
	}
}

// 过滤语义：URL 子串 / 方法 / 状态码三者任一命中都算。
func TestFlowMatches(t *testing.T) {
	f := &proxy.Flow{
		Method:     "POST",
		URL:        "https://api.example.com/v1/login",
		StatusCode: 401,
	}
	cases := []struct {
		q    string
		want bool
	}{
		{"example.com", true},  // URL 子串
		{"login", true},        // URL 子串
		{"post", true},         // 方法（大小写不敏感）
		{"401", true},          // 状态码
		{"delete", false},      // 方法不对
		{"200", false},         // 状态码不对
		{"example.org", false}, // URL 不匹配
	}
	for _, c := range cases {
		if got := flowMatches(f, strings.ToLower(c.q)); got != c.want {
			t.Fatalf("flowMatches(%q) = %v，want %v", c.q, got, c.want)
		}
	}
}

func encodeStd(b []byte) string {
	const std = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var out strings.Builder
	for i := 0; i < len(b); i += 3 {
		var n uint32
		rem := len(b) - i
		n |= uint32(b[i]) << 16
		if rem > 1 {
			n |= uint32(b[i+1]) << 8
		}
		if rem > 2 {
			n |= uint32(b[i+2])
		}
		out.WriteByte(std[(n>>18)&0x3F])
		out.WriteByte(std[(n>>12)&0x3F])
		if rem > 1 {
			out.WriteByte(std[(n>>6)&0x3F])
		} else {
			out.WriteByte('=')
		}
		if rem > 2 {
			out.WriteByte(std[n&0x3F])
		} else {
			out.WriteByte('=')
		}
	}
	return out.String()
}
