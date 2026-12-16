package proxy

import (
	"bytes"
	"strings"
	"testing"
)

// 构造一份「像真机上传」的 multipart：开场 preamble + 文本字段 + PNG + 省略 Content-Type 的文件段。
func sampleMultipart() (raw []byte, ct string) {
	const b = "----testBoundary123"
	var buf bytes.Buffer
	buf.WriteString("preamble line\r\n")
	buf.WriteString("--" + b + "\r\n")
	buf.WriteString("Content-Disposition: form-data; name=\"title\"\r\n")
	buf.WriteString("Content-Type: text/plain; charset=utf-8\r\n\r\n")
	buf.WriteString("hello 你好\r\n")
	buf.WriteString("--" + b + "\r\n")
	buf.WriteString("Content-Disposition: form-data; name=\"avatar\"; filename=\"a.png\"\r\n")
	buf.WriteString("Content-Type: image/png\r\n\r\n")
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x01, 0xff, 0xfe})
	buf.WriteString("\r\n")
	buf.WriteString("--" + b + "\r\n")
	buf.WriteString("Content-Disposition: form-data; name=\"doc\"; filename=\"d.pdf\"\r\n\r\n")
	buf.WriteString("%PDF-1.4 fake\r\n")
	buf.WriteString("--" + b + "\r\n")
	buf.WriteString("Content-Disposition: form-data; name=\"empty\"\r\n\r\n")
	buf.WriteString("\r\n")
	buf.WriteString("--" + b + "--\r\n")
	buf.WriteString("epilogue\r\n")
	return buf.Bytes(), "multipart/form-data; boundary=" + b
}

func TestRawMultipart_RebuildIdentity(t *testing.T) {
	raw, ct := sampleMultipart()
	m, err := ParseRawMultipart(raw, ct)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(m.Parts) != 4 {
		t.Fatalf("want 4 parts, got %d", len(m.Parts))
	}
	if m.Parts[1].Name != "avatar" || m.Parts[1].Filename != "a.png" || m.Parts[1].ContentType != "image/png" {
		t.Fatalf("part1 meta wrong: %+v", m.Parts[1])
	}
	if m.Parts[2].ContentType == "" {
		t.Fatalf("part2 content-type should be guessed from filename")
	}
	if len(m.Parts[3].Body) != 0 {
		t.Fatalf("part3 should be empty, got %d bytes", len(m.Parts[3].Body))
	}
	out, err := m.Rebuild(nil)
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if !bytes.Equal(out, raw) {
		t.Fatalf("rebuild(nil) must be byte-identical\n got %q\nwant %q", out, raw)
	}
}

func TestRawMultipart_ReplaceOnlyTarget(t *testing.T) {
	raw, ct := sampleMultipart()
	m, err := ParseRawMultipart(raw, ct)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	newImg := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 'X', 'Y'}
	out, err := m.Rebuild(map[int][]byte{1: newImg})
	if err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	m2, err := ParseRawMultipart(out, ct)
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if !bytes.Equal(m2.Parts[1].Body, newImg) {
		t.Fatalf("part1 body not replaced")
	}
	// 其余段必须逐字节一致
	for _, i := range []int{0, 2, 3} {
		if !bytes.Equal(m2.Parts[i].Body, m.Parts[i].Body) {
			t.Fatalf("part%d body changed unexpectedly", i)
		}
		if !bytes.Equal(m2.Parts[i].HeaderRaw, m.Parts[i].HeaderRaw) {
			t.Fatalf("part%d header changed unexpectedly", i)
		}
	}
	// 结构字节（boundary / preamble / epilogue）不得变化
	if !bytes.HasPrefix(out, []byte("preamble line\r\n--"+m.Boundary)) {
		t.Fatalf("preamble/boundary changed")
	}
	if !bytes.HasSuffix(out, []byte("--"+m.Boundary+"--\r\nepilogue\r\n")) {
		t.Fatalf("closing/epilogue changed")
	}
}

func TestRawMultipart_BoundaryConflict(t *testing.T) {
	raw, ct := sampleMultipart()
	m, _ := ParseRawMultipart(raw, ct)
	bad := []byte("xx\r\n--" + m.Boundary + "\r\nyy")
	if !HasBoundaryConflict(bad, m.Boundary) {
		t.Fatalf("conflict detector missed")
	}
	if _, err := m.Rebuild(map[int][]byte{0: bad}); err != ErrBoundaryConflict {
		t.Fatalf("want ErrBoundaryConflict, got %v", err)
	}
	out, err := m.RebuildWithBoundary("----newBoundary999", map[int][]byte{0: bad})
	if err != nil {
		t.Fatalf("rebuild with new boundary: %v", err)
	}
	m2, err := ParseRawMultipart(out, "multipart/form-data; boundary=----newBoundary999")
	if err != nil {
		t.Fatalf("reparse after reboundary: %v", err)
	}
	if !bytes.Equal(m2.Parts[0].Body, bad) {
		t.Fatalf("replacement not applied under new boundary")
	}
	if !bytes.Equal(m2.Parts[1].Body, m.Parts[1].Body) {
		t.Fatalf("other part changed after reboundary")
	}
}

func TestRawMultipart_NoCRLFFinalPart(t *testing.T) {
	// 部分实现最后一段结束边界不带 CRLF：重组必须保留这个细节
	const b = "B"
	raw := []byte("--B\r\nContent-Disposition: form-data; name=\"a\"\r\n\r\n1\r\n--B--")
	m, err := ParseRawMultipart(raw, "multipart/form-data; boundary=B")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	out, _ := m.Rebuild(nil)
	if !bytes.Equal(out, raw) {
		t.Fatalf("no-CRLF tail not preserved: %q", out)
	}
	out2, _ := m.Rebuild(map[int][]byte{0: []byte("22")})
	if !strings.HasSuffix(string(out2), "22\r\n--B--") {
		t.Fatalf("replace broke tail: %q", out2)
	}
}

func TestRawMultipart_NotMultipart(t *testing.T) {
	if _, err := ParseRawMultipart([]byte("whatever"), "application/json"); err == nil {
		t.Fatalf("should reject non-multipart")
	}
	if _, err := ParseRawMultipart([]byte("whatever"), "multipart/form-data"); err == nil {
		t.Fatalf("should reject missing boundary")
	}
}
