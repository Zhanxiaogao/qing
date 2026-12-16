package uisrv

// /api/flows 大快照 gzip 协商的确定性回归。
//
// 钉住三件事：
// 1. clientAcceptsGzip 严格按 RFC 9110 §12.5.3 解析 Accept-Encoding：
// 显式 gzip 优先通配符、q=0 拒绝、大小写不敏感、重复 header 取最大 q；
// 2. 只有「大快照 + 客户端接受 gzip」才压缩，且带 Content-Encoding / Vary；
// 3. 压缩前后 JSON 字节逐字相等（字段、顺序、ID、筛选结果都不变）。

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qing/core/internal/proxy"
)

func TestClientAcceptsGzip(t *testing.T) {
	cases := []struct {
		name   string
		values []string // nil = 不设置该头
		want   bool
	}{
		{"无协商头", nil, false},
		{"空值", []string{""}, false},
		{"gzip", []string{"gzip"}, true},
		{"大写 GZIP", []string{"GZIP"}, true},
		{"混合大小写 GZip", []string{"GZip"}, true},
		{"浏览器典型值", []string{"gzip, deflate, br"}, true},
		{"gzip;q=0", []string{"gzip;q=0"}, false},
		{"gzip;q=0.000", []string{"gzip;q=0.000"}, false},
		{"gzip;q=0.5", []string{"gzip;q=0.5"}, true},
		{"gzip;q=1", []string{"gzip;q=1"}, true},
		{"带空格的参数", []string{"gzip ; q=0.5"}, true},
		{"只 identity", []string{"identity"}, false},
		{"identity 偏好 + gzip;q=0", []string{"identity, gzip;q=0"}, false},
		{"显式 identity 权重大于 gzip", []string{"identity;q=1, gzip;q=0.5"}, false},
		{"显式 identity 权重小于 gzip", []string{"identity;q=0.5, gzip;q=1"}, true},
		{"显式 identity 与 gzip 等权", []string{"identity, gzip"}, true},
		{"显式 identity 权重大于通配符", []string{"identity;q=1, *;q=0.5"}, false},
		{"identity;q=0 不阻断 gzip", []string{"identity;q=0, gzip;q=0.5"}, true},
		{"重复 identity header 取最大权重", []string{"identity;q=1", "identity;q=0.5, gzip;q=0.8"}, false},
		{"只 deflate", []string{"deflate"}, false},
		{"通配符", []string{"*"}, true},
		{"通配符 q=0", []string{"*;q=0"}, false},
		{"显式 gzip;q=0 优先于通配符", []string{"gzip;q=0, *"}, false},
		{"显式 gzip;q=0.5 优先于通配符", []string{"*, gzip;q=0.5"}, true},
		{"重复 header 任一接受", []string{"gzip;q=0", "gzip;q=1"}, true},
		{"重复 header 全部拒绝", []string{"gzip;q=0", "GZIP;q=0"}, false},
		{"重复 header 大小写混合", []string{"identity", "GZip"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/flows", nil)
			for _, v := range c.values {
				req.Header.Add("Accept-Encoding", v)
			}
			if got := clientAcceptsGzip(req); got != c.want {
				t.Fatalf("Accept-Encoding=%v: clientAcceptsGzip=%v，期望 %v", c.values, got, c.want)
			}
		})
	}
}

func makeFlows(n int) []*proxy.Flow {
	out := make([]*proxy.Flow, n)
	for i := range out {
		out[i] = &proxy.Flow{
			ID:         fmt.Sprintf("flow-%06d", i),
			Method:     "GET",
			Scheme:     "https",
			Host:       "example.com",
			Path:       fmt.Sprintf("/p/%d", i),
			URL:        fmt.Sprintf("https://example.com/p/%d", i),
			StatusCode: 200,
			ReqSize:    i,
			RespSize:   i * 2,
		}
	}
	return out
}

func decodeGzip(t *testing.T, b []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	defer zr.Close()
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("gzip ReadAll: %v", err)
	}
	return out
}

// 压缩响应与非压缩响应必须逐字节一致，且响应头正确。
func TestWriteFlowsJSON_GzipNegotiation(t *testing.T) {
	flows := makeFlows(flowsGzipMinItems)

	// 参考基线：未压缩路径的字节（writeJSON 语义，带尾随 \n）。
	baseRec := httptest.NewRecorder()
	baseReq := httptest.NewRequest(http.MethodGet, "/api/flows", nil)
	writeFlowsJSON(baseRec, baseReq, flows)
	if baseRec.Code != http.StatusOK {
		t.Fatalf("基线 status=%d", baseRec.Code)
	}
	plain := baseRec.Body.Bytes()
	if got := baseRec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("基线 Content-Type=%q，期望 application/json", got)
	}
	if got := baseRec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("基线不应有 Content-Encoding，实际 %q", got)
	}
	var ref []proxy.Flow
	if err := json.Unmarshal(plain, &ref); err != nil {
		t.Fatalf("基线 JSON 非法: %v", err)
	}
	if len(ref) != len(flows) || ref[0].ID != flows[0].ID || ref[len(ref)-1].ID != flows[len(flows)-1].ID {
		t.Fatalf("基线全量字段/顺序不符: len=%d first=%s last=%s", len(ref), ref[0].ID, ref[len(ref)-1].ID)
	}

	// gzip 协商：大快照 + gzip ⇒ 压缩，解压后与基线逐字相等。
	req := httptest.NewRequest(http.MethodGet, "/api/flows", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	writeFlowsJSON(rec, req, flows)
	if rec.Code != http.StatusOK {
		t.Fatalf("gzip status=%d", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding=%q，期望 gzip", got)
	}
	if got := rec.Header().Get("Vary"); got != "Accept-Encoding" {
		t.Fatalf("Vary=%q，期望 Accept-Encoding", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("gzip Content-Type=%q，期望 application/json", got)
	}
	if rec.Body.Len() >= len(plain) {
		t.Fatalf("gzip 未减小体积: gzip=%d plain=%d", rec.Body.Len(), len(plain))
	}
	if got := decodeGzip(t, rec.Body.Bytes()); !bytes.Equal(got, plain) {
		t.Fatalf("gzip 解压后与未压缩 JSON 不一致（len %d vs %d）", len(got), len(plain))
	}

	// 拒绝 gzip 的三种情形必须原样输出、且无 Content-Encoding。
	for _, c := range []struct {
		name   string
		values []string
	}{
		{"identity", []string{"identity"}},
		{"gzip;q=0", []string{"gzip;q=0"}},
		{"无协商头", nil},
	} {
		t.Run("不压缩_"+c.name, func(t *testing.T) {
			q := httptest.NewRequest(http.MethodGet, "/api/flows", nil)
			for _, v := range c.values {
				q.Header.Add("Accept-Encoding", v)
			}
			r := httptest.NewRecorder()
			writeFlowsJSON(r, q, flows)
			if got := r.Header().Get("Content-Encoding"); got != "" {
				t.Fatalf("Content-Encoding=%q，期望空", got)
			}
			// 大快照的 identity 变体同样必须声明 Vary。
			if got := r.Header().Get("Vary"); got != "Accept-Encoding" {
				t.Fatalf("大快照 identity 变体 Vary=%q，期望 Accept-Encoding", got)
			}
			if !bytes.Equal(r.Body.Bytes(), plain) {
				t.Fatalf("未压缩路径字节与基线不一致")
			}
		})
	}
}

// cors 中间件可能已设 Vary: Origin，压缩路径只应 Add 不能 Set。
func TestWriteFlowsJSON_PreservesExistingVary(t *testing.T) {
	flows := makeFlows(flowsGzipMinItems)
	req := httptest.NewRequest(http.MethodGet, "/api/flows", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	rec.Header().Set("Vary", "Origin") // 模拟 cors 中间件先行设置
	writeFlowsJSON(rec, req, flows)
	vary := strings.Join(rec.Header().Values("Vary"), ",")
	if !strings.Contains(vary, "Origin") || !strings.Contains(vary, "Accept-Encoding") {
		t.Fatalf("Vary 应同时保留 Origin 与 Accept-Encoding，实际 %q", vary)
	}
}

// 小快照即使协商 gzip 也不压缩（压缩收益抵不过 CPU 开销）。
func TestWriteFlowsJSON_SmallSnapshotNotCompressed(t *testing.T) {
	flows := makeFlows(flowsGzipMinItems - 1)
	req := httptest.NewRequest(http.MethodGet, "/api/flows", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	writeFlowsJSON(rec, req, flows)
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("小快照不应压缩，Content-Encoding=%q", got)
	}
}
