package proxy

// 断点「大正文 / 图片」后端行为。
// 这里钉住三件事：
// 1. pending JSON 不再携带大正文/二进制（只给元数据），否则 600ms 轮询会一直搬 MB 级文本；
// 2. 换图/换文件写进来的字节能正确重组回整包，且长度头同步；
// 3. 断点改的请求头真的进了 req.Header（以前只写 f.ReqHeaders，出站时被 r.Header 覆盖）。

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func bodyTestServer(t *testing.T, reqRaw []byte, reqCT string) (*Server, *PendingBreakpoint, *Flow) {
	t.Helper()
	s := &Server{}
	f := &Flow{ID: "f1", Method: "POST", URL: "http://example.test/u", Host: "example.test",
		ReqHeaders: [][2]string{{"Content-Type", reqCT}}}
	pb := newPendingBodies(reqRaw, "", reqCT, nil, "", "")
	p := newPendingFromFlow(f, phaseRequest, &Breakpoint{ID: "b1", Name: "r1"}, pb)
	s.addPending(p, pb)
	return s, p, f
}

func TestPendingBody_InlineOnlyForSmallText(t *testing.T) {
	small := []byte(`{"a":1}`)
	s, p, _ := bodyTestServer(t, small, "application/json")
	defer s.removePending(p.ID, "resume")
	if !p.ReqBodyInline || p.ReqBody != string(small) {
		t.Fatalf("小 JSON 应内联: inline=%v body=%q", p.ReqBodyInline, p.ReqBody)
	}
	if p.ReqBodyKind != "json" {
		t.Fatalf("kind 应为 json，实际 %q", p.ReqBodyKind)
	}

	big := bytes.Repeat([]byte("x"), breakpointInlineBodyMax+1)
	s2, p2, _ := bodyTestServer(t, big, "text/plain")
	defer s2.removePending(p2.ID, "resume")
	if p2.ReqBodyInline || p2.ReqBody != "" {
		t.Fatalf("超 64KB 不应内联: inline=%v len=%d", p2.ReqBodyInline, len(p2.ReqBody))
	}
	if p2.ReqBodySize != int64(len(big)) {
		t.Fatalf("大小元数据不对: %d", p2.ReqBodySize)
	}
}

func TestPendingBody_BinaryIsNotInlined(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 13, 'I', 'H', 'D', 'R'}
	s, p, _ := bodyTestServer(t, png, "application/octet-stream")
	defer s.removePending(p.ID, "resume")
	if p.ReqBodyKind != "image" {
		t.Fatalf("魔数应识别为 image，实际 %q", p.ReqBodyKind)
	}
	if p.ReqBodyInline || strings.Contains(p.ReqBody, "\\x89") {
		t.Fatalf("图片不得以转义文本进入 pending: %q", p.ReqBody)
	}
	// 整份 pending JSON 里不该出现转义正文
	blob, _ := json.Marshal(p)
	if bytes.Contains(blob, []byte("\\x89")) || len(blob) > 4096 {
		t.Fatalf("pending JSON 仍带二进制正文（len=%d）", len(blob))
	}
}

func TestPendingBody_MultipartPartsSummary(t *testing.T) {
	raw, ct := sampleMultipart()
	s, p, _ := bodyTestServer(t, raw, ct)
	defer s.removePending(p.ID, "resume")
	if p.ReqBodyKind != "multipart" {
		t.Fatalf("kind=%q", p.ReqBodyKind)
	}
	if len(p.ReqParts) != 4 {
		t.Fatalf("want 4 parts, got %d", len(p.ReqParts))
	}
	if !p.ReqParts[1].IsImage || p.ReqParts[1].Filename != "a.png" {
		t.Fatalf("图片段摘要不对: %+v", p.ReqParts[1])
	}
	if p.ReqParts[2].IsImage {
		t.Fatalf("PDF 段不应判为图片")
	}
	if p.ReqBodyInline {
		t.Fatalf("multipart 不应内联")
	}
}

func TestApplyRequestEdits_ReplacedPartBytesAndLength(t *testing.T) {
	raw, ct := sampleMultipart()
	s, p, f := bodyTestServer(t, raw, ct)
	defer s.removePending(p.ID, "resume")

	newImg := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'N', 'E', 'W'}
	if _, err := s.SetPendingBody(p.ID, bpSideReq, 1, newImg, "b.png", "image/png"); err != nil {
		t.Fatalf("set: %v", err)
	}
	body := append([]byte(nil), raw...)
	req := httptest.NewRequest("POST", "http://example.test/u", bytes.NewReader(body))
	req.Header.Set("Content-Type", ct)

	s.applyRequestEdits(p.ID, f, req, &body, &BreakpointAction{Action: "resume"})

	m, err := ParseRawMultipart(body, ct)
	if err != nil {
		t.Fatalf("重组后应仍是合法 multipart: %v", err)
	}
	if !bytes.Equal(m.Parts[1].Body, newImg) {
		t.Fatalf("图片段未被替换")
	}
	if !bytes.Equal(m.Parts[0].Body, []byte("hello 你好")) {
		t.Fatalf("文本段被误改: %q", m.Parts[0].Body)
	}
	if got := req.Header.Get("Content-Length"); got != strconv.Itoa(len(body)) {
		t.Fatalf("Content-Length 未同步: %q vs %d", got, len(body))
	}
	if req.ContentLength != int64(len(body)) {
		t.Fatalf("req.ContentLength 未同步: %d vs %d", req.ContentLength, len(body))
	}
}

func TestApplyRequestEdits_HeaderReachesRequest(t *testing.T) {
	s := &Server{}
	f := &Flow{ID: "f1", Method: "GET", URL: "http://example.test/u", Host: "example.test",
		ReqHeaders: [][2]string{{"User-Agent", "old"}}}
	body := []byte(nil)
	req := httptest.NewRequest("GET", "http://example.test/u", nil)
	req.Header.Set("User-Agent", "old")

	s.applyRequestEdits("", f, req, &body, &BreakpointAction{
		Action:     "resume",
		ReqHeaders: [][2]string{{"User-Agent", "qing-test"}, {"X-Extra", "1"}},
	})
	if got := req.Header.Get("User-Agent"); got != "qing-test" {
		t.Fatalf("断点改的头没进 req.Header（出站就是旧值）: %q", got)
	}
	if got := req.Header.Get("X-Extra"); got != "1" {
		t.Fatalf("新增头丢失: %q", got)
	}
}

func TestApplyRequestEdits_TextEditStripsContentEncoding(t *testing.T) {
	s := &Server{}
	f := &Flow{ID: "f1", Method: "POST", URL: "http://example.test/u", Host: "example.test",
		ReqHeaders: [][2]string{{"Content-Type", "application/json"}, {"Content-Encoding", "gzip"}}}
	body := []byte{0x1f, 0x8b, 0x08} // 假 gzip
	req := httptest.NewRequest("POST", "http://example.test/u", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	txt := `{"a":2}`

	s.applyRequestEdits("", f, req, &body, &BreakpointAction{Action: "resume", ReqBody: &txt})
	if string(body) != txt {
		t.Fatalf("文本编辑未生效: %q", body)
	}
	if enc := req.Header.Get("Content-Encoding"); enc != "" {
		t.Fatalf("文本是解码后的内容，必须去掉 Content-Encoding，实际 %q", enc)
	}
}

func TestBuildEditedBody_BoundaryConflictSwitchesBoundary(t *testing.T) {
	raw, ct := sampleMultipart()
	s, p, _ := bodyTestServer(t, raw, ct)
	defer s.removePending(p.ID, "resume")
	m, _ := ParseRawMultipart(raw, ct)
	evil := []byte("x\r\n--" + m.Boundary + "\r\ny")
	if _, err := s.SetPendingBody(p.ID, bpSideReq, 0, evil, "e.txt", "text/plain"); err != nil {
		t.Fatalf("set: %v", err)
	}
	out, newCT, changed, err := s.buildEditedBody(p.ID, bpSideReq, raw)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if newCT == "" || !strings.Contains(newCT, "boundary=") {
		t.Fatalf("应同步新的 Content-Type boundary: %q", newCT)
	}
	m2, err := ParseRawMultipart(out, newCT)
	if err != nil {
		t.Fatalf("换 boundary 后应可解析: %v", err)
	}
	if !bytes.Equal(m2.Parts[0].Body, evil) {
		t.Fatalf("替换内容没落进去")
	}
	if !bytes.Equal(m2.Parts[1].Body, m.Parts[1].Body) {
		t.Fatalf("其它段被误改")
	}
}

func TestClearPendingBody_RestoresOriginal(t *testing.T) {
	raw, ct := sampleMultipart()
	s, p, _ := bodyTestServer(t, raw, ct)
	defer s.removePending(p.ID, "resume")
	if _, err := s.SetPendingBody(p.ID, bpSideReq, 1, []byte("zzz"), "z.png", "image/png"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := s.ClearPendingBody(p.ID, bpSideReq, 1); err != nil {
		t.Fatalf("clear: %v", err)
	}
	out, _, changed, err := s.buildEditedBody(p.ID, bpSideReq, raw)
	if err != nil || changed || !bytes.Equal(out, raw) {
		t.Fatalf("撤销后应回到原字节: changed=%v err=%v", changed, err)
	}
}

// 「继续（原样放行）」不得应用替换 —— 否则用户点了「继续」却发现图片还是被换了。
func TestApplyRequestEdits_NoEditsSkipsReplacement(t *testing.T) {
	raw, ct := sampleMultipart()
	s, p, f := bodyTestServer(t, raw, ct)
	defer s.removePending(p.ID, "resume")
	newImg := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'N'}
	if _, err := s.SetPendingBody(p.ID, bpSideReq, 1, newImg, "b.png", "image/png"); err != nil {
		t.Fatalf("set: %v", err)
	}

	body := append([]byte(nil), raw...)
	req := httptest.NewRequest("POST", "http://example.test/u", bytes.NewReader(body))
	s.applyRequestEdits(p.ID, f, req, &body, &BreakpointAction{Action: "resume", NoEdits: true})
	if !bytes.Equal(body, raw) {
		t.Fatalf("NoEdits 时正文必须保持原样（「继续」不等于「应用修改」）")
	}

	body2 := append([]byte(nil), raw...)
	req2 := httptest.NewRequest("POST", "http://example.test/u", bytes.NewReader(body2))
	s.applyRequestEdits(p.ID, f, req2, &body2, &BreakpointAction{Action: "resume"})
	if bytes.Equal(body2, raw) {
		t.Fatalf("未设 NoEdits 时应应用替换")
	}
}

func TestPendingBodyText_TruncatesBinary(t *testing.T) {
	png := bytes.Repeat([]byte{0x89, 0x50, 0x4e, 0x47, 0x00, 0xff}, 40000) // 200KB
	s, p, _ := bodyTestServer(t, png, "image/png")
	defer s.removePending(p.ID, "resume")
	txt, trunc, err := s.PendingBodyText(p.ID, bpSideReq, -1, 1024)
	if err != nil {
		t.Fatalf("text: %v", err)
	}
	if !trunc {
		t.Fatalf("应标记截断")
	}
	if len(txt) == 0 || len(txt) > 8*1024 {
		t.Fatalf("转义文本长度异常: %d", len(txt))
	}
	if !strings.Contains(txt, `\x89PNG`) {
		t.Fatalf("应转义成可读形式: %q", txt[:16])
	}
}
