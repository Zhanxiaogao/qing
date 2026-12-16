package proxy

// multipart 字节级切段 / 无损重组。
//
// 为什么不用 mime/multipart 的 Reader+Writer 做「解析→重写」：
// - Reader 会规范化头名（foo-bar → Foo-Bar），原大小写与顺序丢失；
// - Writer 输出时按 key 排序头；
// - Part.Read 会剥掉 part 与 boundary 之间的 CRLF；
// - NextPart 对 Content-Transfer-Encoding: quoted-printable 透明解码。
// 也就是说「解析→重写」得到的是**语义等价、字节不等价**的报文，而断点只该改用户
// 点选的那一段，其余部分必须逐字节原样透传（否则可能触发服务端校验/签名失败）。
//
// 因此这里只在原始字节上记录每段的 [bodyStart, bodyEnd) 与各 boundary 出现位置，
// 重组时按位置拼接：未替换的段直接从原字节切片，替换的段只写新正文。

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"mime"
	"net/textproto"
	"path"
	"strings"
	"time"
)

// ErrBoundaryConflict 表示新正文里出现了 boundary 分隔串：直接拼会破坏报文结构。
// 调用方应换一个 boundary 并同步改 Content-Type。
var ErrBoundaryConflict = errors.New("replacement contains multipart boundary")

// RawPart 是 multipart 报文中的一个分段。
// Body 是 raw 的子切片（不额外拷贝）；重建时用它判断「原样」与「替换」。
type RawPart struct {
	Index       int
	HeaderRaw   []byte // 不含结尾空行
	Body        []byte
	Name        string
	Filename    string
	ContentType string

	bodyStart int
	bodyEnd   int
}

// RawMultipart 保存一份可无损重组的 multipart 报文。
type RawMultipart struct {
	raw      []byte
	Boundary string
	Parts    []*RawPart

	// delims 是每个 "--boundary" 分隔串的起始下标；数量 = len(Parts)+1（最后一个是闭合分隔）。
	delims []int
}

// ParseRawMultipart 解析 multipart 报文结构；失败时返回错误，调用方按「不可结构化展示」处理。
func ParseRawMultipart(raw []byte, contentType string) (*RawMultipart, error) {
	mt, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(strings.ToLower(mt), "multipart/") {
		return nil, fmt.Errorf("not multipart: %s", mt)
	}
	boundary := params["boundary"]
	if boundary == "" {
		return nil, errors.New("missing multipart boundary")
	}
	dash := []byte("--" + boundary)
	first := bytes.Index(raw, dash)
	if first < 0 {
		return nil, errors.New("boundary not found")
	}
	// 首个分隔符允许有 preamble，但必须以 CRLF 结尾（否则说明匹配到正文里的偶然字节）
	if first > 0 && !bytes.HasSuffix(raw[:first], []byte("\r\n")) {
		return nil, errors.New("bad preamble before first boundary")
	}

	m := &RawMultipart{raw: raw, Boundary: boundary}
	crlfDash := append([]byte("\r\n"), dash...)
	p := first
	for {
		m.delims = append(m.delims, p)
		after := p + len(dash)
		if bytes.HasPrefix(raw[after:], []byte("--")) {
			break // 闭合分隔：--boundary--
		}
		i := after
		for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t') {
			i++ // 允许 transport padding
		}
		if !bytes.HasPrefix(raw[i:], []byte("\r\n")) {
			return nil, errors.New("bad boundary line")
		}
		i += 2
		he := bytes.Index(raw[i:], []byte("\r\n\r\n"))
		if he < 0 {
			return nil, errors.New("unterminated part header")
		}
		headerRaw := raw[i : i+he]
		bodyStart := i + he + 4
		next := bytes.Index(raw[bodyStart:], crlfDash)
		if next < 0 {
			return nil, errors.New("unterminated part body")
		}
		bodyEnd := bodyStart + next
		part := &RawPart{
			Index:     len(m.Parts),
			HeaderRaw: headerRaw,
			Body:      raw[bodyStart:bodyEnd],
			bodyStart: bodyStart,
			bodyEnd:   bodyEnd,
		}
		parseRawPartHeaders(part)
		m.Parts = append(m.Parts, part)
		p = bodyStart + next + 2 // 跳过 CRLF，指向下一个 "--boundary"
	}
	if len(m.delims) != len(m.Parts)+1 {
		return nil, errors.New("malformed multipart (boundary count mismatch)")
	}
	return m, nil
}

// parseRawPartHeaders 尽力解析段头；解析失败也不阻断（头原样保留，只是没有展示字段）。
func parseRawPartHeaders(p *RawPart) {
	// textproto 需要一个完整头块（以空行结尾）才能读到 EOF
	blk := make([]byte, 0, len(p.HeaderRaw)+4)
	blk = append(blk, p.HeaderRaw...)
	blk = append(blk, '\r', '\n', '\r', '\n')
	h, err := textproto.NewReader(bufio.NewReader(bytes.NewReader(blk))).ReadMIMEHeader()
	if err == nil {
		p.ContentType = strings.TrimSpace(h.Get("Content-Type"))
		if cd := h.Get("Content-Disposition"); cd != "" {
			if _, params, e := mime.ParseMediaType(cd); e == nil {
				p.Name = params["name"]
				p.Filename = params["filename"]
			}
		}
	}
	if p.ContentType == "" {
		// RFC 7578：未声明 Content-Type 的段按 text/plain 处理。
		// 但上传的文件常省略它，按扩展名猜一下更贴近用户预期。
		if ext := strings.ToLower(path.Ext(p.Filename)); ext != "" {
			if v := mime.TypeByExtension(ext); v != "" {
				p.ContentType = v
			}
		}
		if p.ContentType == "" {
			p.ContentType = "text/plain"
		}
	}
}

// Rebuild 按 replace（part 下标 → 新正文）重组报文；replace 为 nil 时逐字节等于原始报文。
func (m *RawMultipart) Rebuild(replace map[int][]byte) ([]byte, error) {
	return m.rebuild(m.Boundary, replace)
}

// RebuildWithBoundary 换一个 boundary 重组（新正文里含旧 boundary 时用）。
func (m *RawMultipart) RebuildWithBoundary(boundary string, replace map[int][]byte) ([]byte, error) {
	if boundary == "" || len(boundary) > 70 {
		return nil, errors.New("invalid boundary")
	}
	return m.rebuild(boundary, replace)
}

func (m *RawMultipart) rebuild(boundary string, replace map[int][]byte) ([]byte, error) {
	oldDash := "--" + m.Boundary
	newDash := "--" + boundary
	var buf bytes.Buffer
	buf.Grow(len(m.raw) + 64)
	prev := 0
	for i, s := range m.delims {
		buf.Write(m.raw[prev:s])
		buf.WriteString(newDash)
		prev = s + len(oldDash)
		if i >= len(m.Parts) {
			continue // 闭合分隔之后是 epilogue
		}
		p := m.Parts[i]
		buf.Write(m.raw[prev:p.bodyStart])
		if nb, ok := replace[p.Index]; ok {
			if bytes.Contains(nb, []byte("\r\n--"+boundary)) {
				return nil, ErrBoundaryConflict
			}
			buf.Write(nb)
		} else {
			buf.Write(m.raw[p.bodyStart:p.bodyEnd])
		}
		prev = p.bodyEnd
	}
	buf.Write(m.raw[prev:])
	return buf.Bytes(), nil
}

// HasBoundaryConflict 判断给定字节里是否含有指定 boundary 的分隔串。
func HasBoundaryConflict(b []byte, boundary string) bool {
	return bytes.Contains(b, []byte("\r\n--"+boundary))
}

// NextBoundary 生成一个不与现有内容冲突的 boundary。
// 只用 boundary 允许的字符集（RFC 2046：字母数字与 '+_,-./:=? 及空格，这里避开空格）。
func NextBoundary(seed int) string {
	return fmt.Sprintf("----qingFormBoundary%dx%d", seed, time.Now().UnixNano())
}
