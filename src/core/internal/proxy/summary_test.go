package proxy

import "testing"

// ：Summary 必须清掉正文 base64。
//
// 背景（实测）：只清 RespBody/ReqBody 时，图片/二进制会话的 base64 会随**每一帧 SSE**
// 下发（1MB PNG → 单个完成帧 700KB）。前端解析巨帧占主线程，夹在中间的完成帧被推后，
// 表现为「接口 0.1s 就完了，列表却晚一拍才显示完成态」。
//
// 这里守两件事：
// 1. Summary 不能带任何正文（文本 / base64 / 原始字节）与头；
// 2. 列表该有的元数据（类型、体积、落盘文件名）必须保留 —— 详情页靠它们决定怎么取正文。
func TestSummaryDropsBodyBase64(t *testing.T) {
	f := &Flow{
		ID:             "f-1",
		Method:         "GET",
		URL:            "https://example.com/a.png",
		ReqHeaders:     [][2]string{{"Content-Type", "image/png"}},
		RespHeaders:    [][2]string{{"Content-Type", "image/png"}},
		ReqBody:        "req-text",
		RespBody:       "resp-text",
		ReqBodyBase64:  "cmVxLWJpbg==",
		RespBodyBase64: "cmVzcC1iaW4=",
		ReqBodyRawB64:  "cmF3",
		RespBodyFile:   "f-1.bin",
		RespBodySize:   1234,
		RespBodyKept:   1234,
	}

	s := f.Summary()

	if s.ReqBody != "" || s.RespBody != "" {
		t.Fatalf("Summary 不应带文本正文：req=%q resp=%q", s.ReqBody, s.RespBody)
	}
	if s.ReqBodyBase64 != "" || s.RespBodyBase64 != "" || s.ReqBodyRawB64 != "" {
		t.Fatalf("Summary 不应带任何 base64：req=%q resp=%q raw=%q",
			s.ReqBodyBase64, s.RespBodyBase64, s.ReqBodyRawB64)
	}
	if len(s.ReqHeaders) != 0 || len(s.RespHeaders) != 0 {
		t.Fatalf("Summary 不应带头：req=%d resp=%d", len(s.ReqHeaders), len(s.RespHeaders))
	}

	// 元数据必须保留（前端据此决定「详情走 lite / 走 decoded / 读落盘」）
	if s.ReqContentType != "image/png" {
		t.Fatalf("ReqContentType 应保留，实得 %q", s.ReqContentType)
	}
	if s.RespBodyFile != "f-1.bin" || s.RespBodySize != 1234 || s.RespBodyKept != 1234 {
		t.Fatalf("落盘/体积元数据应保留：file=%q size=%d kept=%d",
			s.RespBodyFile, s.RespBodySize, s.RespBodyKept)
	}

	// Summary 只返回副本，不能改原 Flow（详情/导出还要用它）
	if f.RespBodyBase64 != "cmVzcC1iaW4=" || f.ReqBodyBase64 != "cmVxLWJpbg==" {
		t.Fatalf("原 Flow 的 base64 被改了：%q / %q", f.ReqBodyBase64, f.RespBodyBase64)
	}
}
