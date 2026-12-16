package proxy

// 断点的「大正文 / 图片」支撑。
//
// 背景：pending 以前只带一份**转义文本**（二进制 → `\xNN`，体积 4×），
// 600ms 轮询反复整份下发；而用户点「执行」时前端又把这段文本原样回传，
// 后端 `[]byte(文本)` 直译 ⇒ 图片变成 `\x89PNG...` 字面量发给上游。
//
// 现在的分工：
// - pending JSON 只带**元数据**（大小 / 类型 / kind / multipart 段摘要）；
// 只有「可打印且 ≤64KB」的文本才内联，其余走按需取字节的端点；
// - 原始字节留在内存里（Server.pendBodies），前端换图/换文件写进来的也正是这份；
// - 回灌时按「原始字节 + 替换表」重组，未替换的部分逐字节透传。

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"
)

const (
	// BreakpointCaptureLimit 是「命中体断点」时允许整读的上限（64MB）。
	// 与 /api/flow/{id}/body/decoded 的上限保持一致，覆盖手机原图与绝大多数上传。
	BreakpointCaptureLimit int64 = 64 << 20

	// breakpointPendingBytesCap 是所有挂起项原始字节的总和上限，防止同时挂起多条大请求撑爆内存。
	breakpointPendingBytesCap int64 = 256 << 20

	// breakpointInlineBodyMax 是 pending JSON 里内联正文的上限：超过就只给元数据。
	breakpointInlineBodyMax = 64 << 10
)

const (
	bpSideReq  = "req"
	bpSideResp = "resp"
)

var (
	ErrPendingGone   = errors.New("pending not found")
	ErrBodyPartRange = errors.New("part index out of range")
	ErrNoSuchPart    = errors.New("not a multipart body")
)

// BpPart 是 multipart 某一段的展示摘要（不含正文）。
type BpPart struct {
	Index        int    `json:"index"`
	Name         string `json:"name,omitempty"`
	Filename     string `json:"filename,omitempty"`
	ContentType  string `json:"contentType,omitempty"`
	Size         int64  `json:"size"`               // 当前生效大小（被替换后是新字节数）
	OrigSize     int64  `json:"origSize,omitempty"` // 原始大小（撤销后回到它）
	IsImage      bool   `json:"isImage,omitempty"`
	IsText       bool   `json:"isText,omitempty"`
	Replaced     bool   `json:"replaced,omitempty"`
	ReplacedSize int64  `json:"replacedSize,omitempty"`
	ReplacedName string `json:"replacedName,omitempty"`
}

type bodyReplacement struct {
	data        []byte
	filename    string
	contentType string
}

// pendingBodies 是一条挂起项背后的字节存储（不进 JSON）。
type pendingBodies struct {
	mu sync.Mutex // 保护下面两张替换表（HTTP 端点与等待中的转发 goroutine 会并发访问）

	reqRaw, respRaw []byte // 传输态原始字节
	reqDec, respDec []byte // 按 Content-Encoding 解码后的字节（展示 / 编辑用）
	reqEnc, respEnc string
	reqCT, respCT   string
	reqMP, respMP   *RawMultipart

	// 替换表：key = part 下标；-1 表示「整包替换」（非 multipart 的图片/文件）
	reqRepl, respRepl map[int]*bodyReplacement

	bytes int64 // 估算占用（raw + dec），仅用于总量护栏
}

// newPendingBodies 解码两侧正文并预解析 multipart 结构。
func newPendingBodies(reqRaw []byte, reqEnc, reqCT string, respRaw []byte, respEnc, respCT string) *pendingBodies {
	pb := &pendingBodies{
		reqRaw: reqRaw, respRaw: respRaw,
		reqEnc: reqEnc, respEnc: respEnc,
		reqCT: reqCT, respCT: respCT,
		reqRepl:  map[int]*bodyReplacement{},
		respRepl: map[int]*bodyReplacement{},
	}
	pb.reqDec = decodeForBreakpoint(reqRaw, reqEnc)
	pb.respDec = decodeForBreakpoint(respRaw, respEnc)
	if mp, err := ParseRawMultipart(pb.reqDec, reqCT); err == nil {
		pb.reqMP = mp
	}
	if mp, err := ParseRawMultipart(pb.respDec, respCT); err == nil {
		pb.respMP = mp
	}
	pb.bytes = int64(len(pb.reqRaw) + len(pb.reqDec) + len(pb.respRaw) + len(pb.respDec))
	return pb
}

func decodeForBreakpoint(raw []byte, enc string) []byte {
	if len(raw) == 0 {
		return nil
	}
	if b, err := DecodeBodyBytes(raw, enc, BreakpointCaptureLimit); err == nil {
		return b
	}
	return raw
}

// classifyBreakpointBody 判定正文种类：none|text|json|form|multipart|image|binary。
// 判定以**字节**为准（与 classifyBody 的口径一致），Content-Type 只作辅助 ——
// 服务端把图片声明成 application/octet-stream 的情况很常见。
func classifyBreakpointBody(b []byte, ct string) (kind, imgCT string) {
	if len(b) == 0 {
		return "none", ""
	}
	if isImageContentType(ct) {
		return "image", ct
	}
	if m := sniffImageMime(b); m != "" {
		return "image", m
	}
	lower := strings.ToLower(ct)
	if strings.Contains(lower, "multipart/") {
		return "multipart", ""
	}
	if !bodyLooksText(b) {
		return "binary", ""
	}
	trimmed := strings.TrimLeft(string(b), " \t\r\n")
	if (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) &&
		(strings.Contains(lower, "json") || looksLikeJSON(b)) {
		return "json", ""
	}
	if strings.Contains(lower, "x-www-form-urlencoded") {
		return "form", ""
	}
	return "text", ""
}

func bodyLooksText(b []byte) bool {
	if len(b) == 0 {
		return true
	}
	if !utf8.Valid(b) {
		return false
	}
	ctrl := 0
	for _, c := range b {
		// 允许 \t \n \v \f \r 之外的控制字符需要计数
		if c < 0x09 || (c > 0x0d && c < 0x20) || c == 0x7f {
			ctrl++
		}
	}
	return ctrl*20 <= len(b) // ≤5% 控制字符仍视为文本
}

func looksLikeJSON(b []byte) bool {
	s := strings.TrimSpace(string(b))
	if len(s) < 2 {
		return false
	}
	if !((s[0] == '{' && s[len(s)-1] == '}') || (s[0] == '[' && s[len(s)-1] == ']')) {
		return false
	}
	return true
}

// sniffImageMime 按魔数识别常见图片格式（浏览器能直接解码的那几种）。
func sniffImageMime(b []byte) string {
	switch {
	case len(b) >= 8 && b[0] == 0x89 && b[1] == 'P' && b[2] == 'N' && b[3] == 'G':
		return "image/png"
	case len(b) >= 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff:
		return "image/jpeg"
	case len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a"):
		return "image/gif"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	case len(b) >= 2 && b[0] == 'B' && b[1] == 'M':
		return "image/bmp"
	case len(b) >= 4 && b[0] == 0 && b[1] == 0 && b[2] == 1 && b[3] == 0:
		return "image/x-icon"
	}
	return ""
}

func effectivePartCT(p *RawPart) string {
	if p == nil {
		return ""
	}
	if p.ContentType != "" {
		return p.ContentType
	}
	return "application/octet-stream"
}

// fillPendingBodyMeta 把「大小 / 类型 / kind / 段摘要 / 是否内联」写进 pending。
//
// inlineBody 只对可打印的小文本为真：这样小 JSON 依旧「点开即见」，
// 而图片 / 二进制 / 大正文一律不占 pending JSON 的体积。
func fillPendingBodyMeta(p *PendingBreakpoint, side string, pb *pendingBodies) {
	if p == nil || pb == nil {
		return
	}
	var dec []byte
	var ct string
	var mp *RawMultipart
	var repl map[int]*bodyReplacement
	if side == bpSideReq {
		dec, ct, mp, repl = pb.reqDec, pb.reqCT, pb.reqMP, pb.reqRepl
	} else {
		dec, ct, mp, repl = pb.respDec, pb.respCT, pb.respMP, pb.respRepl
	}
	kind, imgCT := classifyBreakpointBody(dec, ct)
	if imgCT != "" && ct == "" {
		ct = imgCT
	}

	inline := ""
	inlineOK := (kind == "text" || kind == "json" || kind == "form") && len(dec) <= breakpointInlineBodyMax
	if inlineOK {
		inline = printable(dec)
	}

	var parts []BpPart
	for _, rp := range partsOf(mp) {
		bp := BpPart{
			Index:       rp.Index,
			Name:        rp.Name,
			Filename:    rp.Filename,
			ContentType: effectivePartCT(rp),
			Size:        int64(len(rp.Body)),
			OrigSize:    int64(len(rp.Body)),
			IsImage:     isImageContentType(rp.ContentType) || sniffImageMime(rp.Body) != "",
			IsText:      bodyLooksText(rp.Body) && !isImageContentType(rp.ContentType),
		}
		if r, ok := repl[rp.Index]; ok {
			bp.Replaced = true
			bp.ReplacedSize = int64(len(r.data))
			bp.ReplacedName = r.filename
			bp.Size = int64(len(r.data))
			if !bp.IsImage {
				bp.IsImage = isImageContentType(r.contentType) || sniffImageMime(r.data) != ""
			}
		}
		parts = append(parts, bp)
	}

	if side == bpSideReq {
		p.ReqBodySize = int64(len(dec))
		p.ReqContentType = ct
		p.ReqBodyKind = kind
		p.ReqBodyInline = inlineOK
		p.ReqParts = parts
		p.ReqBody = inline
		p.ReqHasReplacement = len(repl) > 0
		if kind == "json" {
			p.ReqBodyType = "json"
		} else if kind == "form" {
			p.ReqBodyType = "form"
		} else if kind == "text" {
			p.ReqBodyType = "text"
		} else {
			p.ReqBodyType = "text"
		}
		return
	}
	p.RespBodySize = int64(len(dec))
	p.RespContentType = ct
	p.RespBodyKind = kind
	p.RespBodyInline = inlineOK
	p.RespParts = parts
	p.RespBody = inline
	p.RespHasReplacement = len(repl) > 0
	switch kind {
	case "json":
		p.RespBodyType = "json"
	case "binary":
		p.RespBodyType = "text"
	default:
		p.RespBodyType = kind
	}
}

func partsOf(mp *RawMultipart) []*RawPart {
	if mp == nil {
		return nil
	}
	return mp.Parts
}

// refreshPendingBodyState 只重算「哪几段被替换 / 整包是否被替换」这类**会变**的字段。
//
// 为什么不直接重跑 fillPendingBodyMeta：那要重新解析 multipart，
// 而 Pendings 每 600ms 被调用一次 —— 5MB 的表单会被反复扫，白白吃 CPU。
func refreshPendingBodyState(p *PendingBreakpoint, side string, pb *pendingBodies) {
	if p == nil || pb == nil {
		return
	}
	pb.mu.Lock()
	defer pb.mu.Unlock()
	_, _, _, repl := pb.sideLocked(side)
	if side == bpSideReq {
		p.ReqHasReplacement = len(repl) > 0
		p.ReqParts = markReplaced(p.ReqParts, repl)
		return
	}
	p.RespHasReplacement = len(repl) > 0
	p.RespParts = markReplaced(p.RespParts, repl)
}

func markReplaced(parts []BpPart, repl map[int]*bodyReplacement) []BpPart {
	if len(parts) == 0 {
		return parts
	}
	out := make([]BpPart, len(parts))
	copy(out, parts)
	for i := range out {
		if r, ok := repl[out[i].Index]; ok {
			out[i].Replaced = true
			out[i].ReplacedSize = int64(len(r.data))
			out[i].ReplacedName = r.filename
			out[i].Size = int64(len(r.data))
		} else {
			out[i].Replaced = false
			out[i].ReplacedSize = 0
			out[i].ReplacedName = ""
			if out[i].OrigSize > 0 {
				out[i].Size = out[i].OrigSize
			}
		}
	}
	return out
}

// pendingBodiesFor 取某条挂起项的字节存储；不存在返回 nil。
// 返回的 *pendingBodies 内部字段由它自己的 mu 保护，调用方必须走下面的方法。
func (s *Server) pendingBodiesFor(id string) *pendingBodies {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	return s.pendBodies[id]
}

// pendingBytesTotal 汇总所有挂起项的估算字节（256MB 护栏用）。
func (s *Server) pendingBytesTotal() int64 {
	s.pendMu.Lock()
	defer s.pendMu.Unlock()
	var n int64
	for _, pb := range s.pendBodies {
		n += pb.bytes
	}
	return n
}

// ---------- 字节读取 / 替换 ----------

// PendingBodyBytes 返回该待办某一段（part=-1 为整包）的**当前**字节与 Content-Type。
// 有替换时返回替换后的内容 —— 用户看到的永远是自己刚换上的那张图。
func (s *Server) PendingBodyBytes(id, side string, part int) ([]byte, string, error) {
	pb := s.pendingBodiesFor(id)
	if pb == nil {
		return nil, "", ErrPendingGone
	}
	pb.mu.Lock()
	defer pb.mu.Unlock()
	dec, ct, mp, repl := pb.sideLocked(side)
	if part < 0 {
		if r, ok := repl[-1]; ok {
			return r.data, firstNonEmpty(r.contentType, ct), nil
		}
		return dec, ct, nil
	}
	if mp == nil {
		return nil, "", ErrNoSuchPart
	}
	if part >= len(mp.Parts) {
		return nil, "", ErrBodyPartRange
	}
	if r, ok := repl[part]; ok {
		return r.data, firstNonEmpty(r.contentType, effectivePartCT(mp.Parts[part])), nil
	}
	return mp.Parts[part].Body, effectivePartCT(mp.Parts[part]), nil
}

// SetPendingBody 登记一段（part=-1 为整包）的替换字节。
func (s *Server) SetPendingBody(id, side string, part int, data []byte, filename, ct string) (BpPart, error) {
	pb := s.pendingBodiesFor(id)
	if pb == nil {
		return BpPart{}, ErrPendingGone
	}
	if len(data) > int(BreakpointCaptureLimit) {
		return BpPart{}, fmt.Errorf("替换内容超过上限 %d 字节", BreakpointCaptureLimit)
	}
	pb.mu.Lock()
	defer pb.mu.Unlock()
	_, _, mp, repl := pb.sideLocked(side)
	if part >= 0 {
		if mp == nil {
			return BpPart{}, ErrNoSuchPart
		}
		if part >= len(mp.Parts) {
			return BpPart{}, ErrBodyPartRange
		}
	}
	if ct == "" {
		ct = sniffImageMime(data)
	}
	repl[part] = &bodyReplacement{data: data, filename: filename, contentType: ct}

	// 返回替换后的摘要（前端据此更新 badges，不必等下一轮轮询）
	out := BpPart{Index: part, Size: int64(len(data)), Replaced: true, ReplacedSize: int64(len(data)), ReplacedName: filename, ContentType: ct}
	if part >= 0 && part < len(mp.Parts) {
		rp := mp.Parts[part]
		out.Name, out.Filename = rp.Name, rp.Filename
		if out.ContentType == "" {
			out.ContentType = effectivePartCT(rp)
		}
		out.IsImage = isImageContentType(out.ContentType) || sniffImageMime(data) != ""
		out.IsText = bodyLooksText(data) && !out.IsImage
	} else {
		out.IsImage = isImageContentType(ct) || sniffImageMime(data) != ""
	}
	return out, nil
}

// ClearPendingBody 撤销一段（part=-1 为整包）的替换。
func (s *Server) ClearPendingBody(id, side string, part int) error {
	pb := s.pendingBodiesFor(id)
	if pb == nil {
		return ErrPendingGone
	}
	pb.mu.Lock()
	defer pb.mu.Unlock()
	_, _, _, repl := pb.sideLocked(side)
	delete(repl, part)
	return nil
}

func (pb *pendingBodies) sideLocked(side string) (dec []byte, ct string, mp *RawMultipart, repl map[int]*bodyReplacement) {
	if side == bpSideResp {
		return pb.respDec, pb.respCT, pb.respMP, pb.respRepl
	}
	return pb.reqDec, pb.reqCT, pb.reqMP, pb.reqRepl
}

// buildEditedBody 把替换表应用到正文上，返回最终字节与（可能变化的）Content-Type。
// changed=false 表示没有任何替换，调用方应保持原字节不动。
func (s *Server) buildEditedBody(id, side string, original []byte) (out []byte, newCT string, changed bool, err error) {
	pb := s.pendingBodiesFor(id)
	if pb == nil {
		return original, "", false, nil
	}
	pb.mu.Lock()
	defer pb.mu.Unlock()
	dec, ct, mp, repl := pb.sideLocked(side)
	if len(repl) == 0 {
		return original, "", false, nil
	}
	if r, ok := repl[-1]; ok && len(repl) == 1 {
		return r.data, firstNonEmpty(r.contentType, ct), true, nil
	}
	if mp == nil {
		// 只有部分替换但结构不可解析：退回整包替换（若有）或原样
		if r, ok := repl[-1]; ok {
			return r.data, firstNonEmpty(r.contentType, ct), true, nil
		}
		return original, "", false, nil
	}
	// 先把带 part 下标的替换收成 RawMultipart 需要的 map
	partRepl := make(map[int][]byte, len(repl))
	for k, v := range repl {
		if k >= 0 {
			partRepl[k] = v.data
		}
	}
	if len(partRepl) == 0 {
		return dec, ct, true, nil
	}
	if r, ok := repl[-1]; ok {
		// 整包替换优先于分段替换
		return r.data, firstNonEmpty(r.contentType, ct), true, nil
	}
	rebuilt, err := mp.Rebuild(partRepl)
	if err == nil {
		return rebuilt, ct, true, nil
	}
	if !errors.Is(err, ErrBoundaryConflict) {
		return original, "", false, err
	}
	// 新内容里含 boundary：换一个 boundary 并同步 Content-Type 里的参数
	nb := NextBoundary(len(mp.Parts))
	fixed, err2 := mp.RebuildWithBoundary(nb, partRepl)
	if err2 != nil {
		return original, "", false, err2
	}
	return fixed, replaceBoundaryParam(ct, nb), true, nil
}

// replaceBoundaryParam 只改 Content-Type 的 boundary 参数，其余（charset 等）原样保留。
func replaceBoundaryParam(ct, boundary string) string {
	if strings.TrimSpace(ct) == "" {
		return "multipart/form-data; boundary=" + boundary
	}
	parts := strings.Split(ct, ";")
	var b strings.Builder
	b.WriteString(strings.TrimSpace(parts[0]))
	wrote := false
	for _, p := range parts[1:] {
		t := strings.TrimSpace(p)
		if t == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(t), "boundary=") {
			if wrote {
				continue
			}
			b.WriteString("; boundary=" + boundary)
			wrote = true
			continue
		}
		b.WriteString("; " + t)
	}
	if !wrote {
		b.WriteString("; boundary=" + boundary)
	}
	return b.String()
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// PendingBodyText 返回「可展示文本」（二进制会被转义成 \xNN），最多前 limit 字节。
// 二进制正文的原文视图只用于「看一眼长什么样」，不做全文转义 ——
// 512KB 图片转义后就是 2MB 字符，正是当初把执行器拖死的原因。
func (s *Server) PendingBodyText(id, side string, part int, limit int) (string, bool, error) {
	data, _, err := s.PendingBodyBytes(id, side, part)
	if err != nil {
		return "", false, err
	}
	trunc := false
	if limit > 0 && len(data) > limit {
		data = data[:limit]
		trunc = true
	}
	// printable 对「部分非 UTF-8」的混合二进制会原样返回（isValidUTF8 的既有语义），
	// 原文视图必须转义，否则控制字符会直接进 DOM。
	if !utf8.Valid(data) || !bodyLooksText(data) {
		return escapeBinary(data), trunc, nil
	}
	return string(data), trunc, nil
}
