package proxy

// memfootprint_test.go —— 量化「maxFlows 上限内会话的长期内存足迹」与「maxFlows=0（不限）」的风险。
//
// 背景：bodySizeLimit 默认 = 0（不裁剪，proxy.go:537），
// 单条 body 捕获上限 maxBodyCapture = 512KB（resp + req 各一），另有 base64 原始字节（≈4/3）。
// 本测试**只做算术 + unsafe.Sizeof**，不依赖真实流量，确定性输出，供评估引用。
//
// 运行：go test ./internal/proxy/ -run TestFlowMemoryFootprint -v

import (
	"strings"
	"testing"
	"unsafe"
)

func fpStr(s string) int64 { return int64(len(s)) }

func fpHeaders(h [][2]string) int64 {
	// 每个元素是 [2]string（32B 头）+ 两个串的字节
	n := int64(len(h)) * int64(unsafe.Sizeof([2]string{}))
	var s int64
	for _, kv := range h {
		s += int64(len(kv[0]) + len(kv[1]))
	}
	return n + s
}

// flowBytes 估算一条会话**长期驻留**的字节数（结构体 + 各 string/slice 的底层数据）。
func flowBytes(f *Flow) int64 {
	n := int64(unsafe.Sizeof(*f))
	n += fpStr(f.ID) + fpStr(f.Method) + fpStr(f.Scheme) + fpStr(f.Host) + fpStr(f.Path) + fpStr(f.URL)
	n += fpStr(f.StatusText) + fpStr(f.ReqBody) + fpStr(f.ReqBodyRawB64) + fpStr(f.ReqBodyBase64)
	n += fpStr(f.RespBody) + fpStr(f.RespBodyBase64) + fpStr(f.Protocol) + fpStr(f.ClientAddr)
	n += fpStr(f.Error) + fpStr(f.RespContentType) + fpStr(f.ServerIP) + fpStr(f.ClientIP)
	n += fpHeaders(f.ReqHeaders) + fpHeaders(f.RespHeaders) + fpHeaders(f.ReqTrailers) + fpHeaders(f.RespTrailers)
	n += int64(len(f.EarlyHints)) * int64(unsafe.Sizeof(EarlyHint{}))
	for _, s := range f.Notes {
		n += int64(len(s))
	}
	return n
}

func mkTypical() *Flow {
	hdr := func(n int) [][2]string {
		out := make([][2]string, 0, n)
		names := []string{"Host", "User-Agent", "Accept", "Accept-Encoding", "Accept-Language",
			"Connection", "Content-Type", "Referer", "Origin", "Cookie", "Authorization", "X-Request-Id"}
		for i := 0; i < n; i++ {
			out = append(out, [2]string{names[i%len(names)], strings.Repeat("v", 24)})
		}
		return out
	}
	return &Flow{
		ID: "12345", Method: "POST", Scheme: "https", Host: "api.example.com",
		Path: "/v1/orders?page=3", URL: "https://api.example.com/v1/orders?page=3",
		StatusCode: 200, StatusText: "OK",
		ReqHeaders: hdr(12), RespHeaders: hdr(10),
		ReqBody: strings.Repeat("a", 512), RespBody: strings.Repeat("j", 8*1024),
		Protocol: "HTTP/1.1", ClientAddr: "127.0.0.1:53001", ServerIP: "93.184.216.34",
		ClientIP: "127.0.0.1", RespContentType: "application/json; charset=utf-8",
		ReqSize: 1024, RespSize: 8 * 1024, DurationMs: 137,
	}
}

func mkWorstCase() *Flow {
	big := func(kb int) string { return strings.Repeat("x", kb*1024) }
	b64 := func(kb int) string { return strings.Repeat("A", kb*1024*4/3) } // base64 ≈ 4/3
	f := mkTypical()
	// 体在 maxBodyCapture=512KB 以内 ⇒ bodySizeLimit=0 时**不会被 trimBodies 清掉**
	f.ReqBody = big(512)
	f.ReqBodyRawB64 = b64(512) // 二进制/压缩请求体才会填
	f.RespBody = big(512)
	f.RespBodyBase64 = b64(512) // 图片响应才会填
	return f
}

func TestFlowMemoryFootprint(t *testing.T) {
	sz := unsafe.Sizeof(Flow{})
	t.Logf("unsafe.Sizeof(Flow) = %d B（仅结构体，不含 string/slice 的底层数据）", sz)

	cases := []struct {
		name string
		f    *Flow
	}{
		{"典型（12+10 头、512B 请求体、8KB JSON 响应）", mkTypical()},
		{"坏但合法（512KB 请求体 + 512KB 响应体，无 base64）", func() *Flow {
			f := mkTypical()
			f.ReqBody = strings.Repeat("x", 512*1024)
			f.RespBody = strings.Repeat("x", 512*1024)
			return f
		}()},
		{"最坏（req 512KB+rawB64、resp 512KB+base64）", mkWorstCase()},
	}

	const mfLimited = 50000 // defaultMaxFlows
	for _, c := range cases {
		b := flowBytes(c.f)
		t.Logf("%-52s = %8d B/条  → 5万条 ≈ %6.0f MB  |  maxFlows=0(不限) 无界",
			c.name, b, float64(b)*mfLimited/1024/1024)
	}

	// 显式断言：评估表的两个数量级必须成立（防止以后常量漂移而评估表失真）
	typ := flowBytes(mkTypical())
	worst := flowBytes(mkWorstCase())
	if typ < 8*1024 || typ > 64*1024 {
		t.Errorf("典型单条足迹 %d B 超出预期量级(8~64KB) —— 请更新评估表", typ)
	}
	if worst < 1024*1024 {
		t.Errorf("最坏单条足迹 %d B 低于 1MB —— 请更新评估表", worst)
	}
	t.Logf("折算：典型 5万条 ≈ %.0f MB；最坏 5万条 ≈ %.1f GB",
		float64(typ)*mfLimited/1024/1024, float64(worst)*mfLimited/1024/1024/1024)
}
