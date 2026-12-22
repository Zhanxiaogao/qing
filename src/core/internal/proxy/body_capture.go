package proxy

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

// ---- chunked 解码兜底 ----

// dechunkReader 解析 HTTP/1.1 chunked 传输编码，用于兜底处理
// 「HTTP/1.0 响应却带 Transfer-Encoding: chunked」这类非法组合
// （Go 的 Transport 在这种情况下不会自动解帧）。
//
// 仅支持标准分块；遇到语法错误时把剩余字节按原样返回，避免丢数据。
type dechunkReader struct {
	src         io.ReadCloser
	closer      io.Closer
	br          *bufio.Reader
	rem         int64 // 当前块剩余未读字节
	done        bool
	passthrough bool
	sawChunk    bool
	pending     []byte
	err         error
}

func newDechunkReader(src io.ReadCloser) *dechunkReader {
	return &dechunkReader{src: src, closer: src, br: bufio.NewReader(src)}
}

// Close 关闭底层响应体（满足 io.ReadCloser，便于直接替换 resp.Body）。
func (d *dechunkReader) Close() error {
	if d.closer != nil {
		return d.closer.Close()
	}
	return nil
}

func (d *dechunkReader) readPassthrough(p []byte) (int, error) {
	if len(d.pending) > 0 {
		n := copy(p, d.pending)
		d.pending = d.pending[n:]
		return n, nil
	}
	if d.err != nil {
		err := d.err
		d.err = nil
		if errors.Is(err, io.EOF) {
			d.done = true
		}
		return 0, err
	}
	n, err := d.br.Read(p)
	if errors.Is(err, io.EOF) {
		d.done = true
	}
	return n, err
}

func (d *dechunkReader) Read(p []byte) (int, error) {
	if d.done {
		return 0, io.EOF
	}
	if d.passthrough {
		return d.readPassthrough(p)
	}
	for d.rem == 0 {
		if d.err != nil {
			if !d.sawChunk && len(d.pending) > 0 {
				d.passthrough = true
				return d.readPassthrough(p)
			}
			return 0, d.err
		}
		// 读取块长度行
		rawLine, err := d.br.ReadString('\n')
		if err != nil {
			if len(rawLine) == 0 {
				if !d.sawChunk && len(d.pending) > 0 {
					d.passthrough = true
					d.err = err
					return d.readPassthrough(p)
				}
				d.done = true
				return 0, err
			}
			d.err = err
		}
		line := strings.TrimRight(rawLine, "\r\n")
		// 去掉可能的 chunk 扩展（;xxx）
		if i := strings.IndexByte(line, ';'); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			if !d.sawChunk {
				d.pending = append(d.pending, rawLine...)
			}
			continue
		}
		n, perr := strconv.ParseInt(line, 16, 64)
		if perr != nil || n < 0 {
			// 语法异常：不再尝试解析，保留原始未截断字节并切换原样透传
			d.passthrough = true
			d.pending = append(d.pending, rawLine...)
			return d.readPassthrough(p)
		}
		d.pending = nil
		d.sawChunk = true
		if n == 0 {
			// 结束块：吃掉结尾 CRLF
			_, _ = d.br.ReadString('\n')
			d.done = true
			return 0, io.EOF
		}
		d.rem = n
	}

	if int64(len(p)) > d.rem {
		p = p[:d.rem]
	}
	n, err := d.br.Read(p)
	d.rem -= int64(n)
	if d.rem == 0 {
		// 吃掉块尾 CRLF
		_, _ = d.br.ReadString('\n')
	}
	if err != nil && d.rem > 0 {
		d.err = err
	}
	return n, err
}

// readBodyCapped 读取 Body 但最多读取 max 字节（用于捕获展示），
// 返回读取到的字节与是否被截断。注意：调用方仍需转发剩余部分。
//
// ⚠ 只可用于「已经确定要把 body 整读」的场景。若调用方还要把 body 转发给上游，
// 必须改用 prepareReqBody / bodyCaptureReader（见完整性修复 #2 的说明）。
func readBodyCapped(r io.Reader, max int64) ([]byte, bool) {
	lr := io.LimitReader(r, max+1)
	data, _ := io.ReadAll(lr)
	if int64(len(data)) > max {
		return data[:max], true
	}
	return data, false
}

// bodyCaptureReader 边转发边捕获：字节原样交给上游，同时只留前 max 字节做展示副本。
//
// 完整性修复 #2：此前是先 readBodyCapped 再按**截断结果**构造转发体，请求体超过
// maxBodyCapture（512KB）时发给真实服务器的就是被截断的字节 —— 大文件上传损坏、
// POST 表单缺字段，而且客户端毫无察觉（Content-Length 也是按截断后的长度写的）。
// 这里把「转发」与「捕获」彻底拆开：转发永远拿原始完整字节，捕获只是旁听。
type bodyCaptureReader struct {
	r         io.Reader
	max       int64
	captured  []byte
	truncated bool
	// seen 是已转发的总字节数（ ：ReqBodySize 记真实大小要用它，
	// 不能拿 len(captured) 顶 —— 后者只到 max）。
	seen int64
	// spool 是请求体完整落盘。nil = 落盘不可用/不需要，
	// 所有方法 nil 安全。每个读到的 chunk 原样旁路写盘，内存副本照旧只留前 max 字节。
	spool *reqSpool
	// done 由 Close 置位。Transport 写完请求体（含尾部字段）之后才会关 body，
	// 所以它同时是「trailers 已经填进 req.Trailer」的信号 —— 见 reqTrailers。
	done atomic.Bool
}

// Close 关闭底层 body。
//
// ⚠ 这里**必须**把 Close 转发给底层 `req.Body`（`http.ReadRequest` 建出来的 `*http.body`），
// 不能图省事写成 `return nil`。原因：收到请求后若因上游拨号失败等原因**提前返回**，
// 请求体一个字节都还没被读走，此刻唯一的排空动作就是底层 body 的 Close ——
// 标准库的 `http.body.Close` 会把剩余 body 读到 EOF（它自己调 `io.Copy(io.Discard, …)`）。
// 少了这一步，隧道里会残留上一个请求的 body，而隧道读循环紧接着用同一个 bufio.Reader
// 读下一个请求 → 读到残余字节 → 解析失败 → 隧道被关，客户端只得重连。
// 这条链路是隐式契约（Transport 失败时会调用本 Close），已被
// `TestKeepAlive_EarlyFailureLeavesNoStaleBody` 用「CONNECT 次数必须为 1」钉住：
// 去掉转发后该断言立刻变成 2（实测）。
func (r *bodyCaptureReader) Close() error {
	r.done.Store(true)
	// 请求体落盘收尾（幂等）：Transport 读尽 body 时文件就该封口登记，
	// 否则「转发中途失败」的请求会留下一个永不登记的半截文件。
	r.spool.Close()
	if closer, ok := r.r.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}

func (r *bodyCaptureReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		r.seen += int64(n)
		remaining := r.max - int64(len(r.captured))
		if remaining > 0 {
			if int64(n) <= remaining {
				r.captured = append(r.captured, p[:n]...)
			} else {
				r.captured = append(r.captured, p[:remaining]...)
				r.truncated = true
			}
		} else {
			r.truncated = true
		}
		// 完整字节旁路落盘（必须在捕获副本更新之后：懒启动要拿 captured 当前缀）。
		r.spool.Write(p[:n])
	}
	return n, err
}

// reqBodyCapture 一条请求的 body「转发 + 捕获」状态（完整性修复 #2）。
//
// 两条通路：
// - 长度已知且不超上限 → 整读进 full，重写规则与请求断点都能在完整体上工作；
// - 其余（长度未知 / 超上限） → 挂 cap 旁听原始流，转发走完整字节；
// 该分支不参与重写与断点编辑（宁可少改，也不许把请求改坏）。
type reqBodyCapture struct {
	full []byte
	cap  *bodyCaptureReader
}

// prepareReqBody 读取请求体，并给出应当转发给上游的 body 读端。
//
// limit 是本次允许整读的上限：普通抓包用 maxBodyCapture（512KB），
// 而「命中请求断点」时用 BreakpointCaptureLimit（64MB）—— 否则用户根本改不了大正文。
//
// （去截断）：旁听分支的 bodyCaptureReader 会把完整转发字节旁路落盘（reqSpool），
// 所以 f 必须传进来 —— 落盘文件登记在 reqKey(f.ID) 下，与响应体同一套预算/淘汰。
func (s *Server) prepareReqBody(f *Flow, r *http.Request, limit int64) (*reqBodyCapture, io.ReadCloser, error) {
	if limit <= 0 {
		limit = s.maxBodyCapture
	}
	if r.ContentLength >= 0 && r.ContentLength <= limit {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, nil, err
		}
		_ = r.Body.Close()
		return &reqBodyCapture{full: b}, io.NopCloser(bytes.NewReader(b)), nil
	}
	// 命中断点的分块请求（长度未知）：先整读到上限再决定。
	// 不这么做的话，chunked 上传永远进不了断点编辑器（用户只会看到空正文）。
	if limit > s.maxBodyCapture && r.ContentLength < 0 {
		b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
		if err != nil {
			return nil, nil, err
		}
		if int64(len(b)) <= limit {
			_ = r.Body.Close()
			return &reqBodyCapture{full: b}, io.NopCloser(bytes.NewReader(b)), nil
		}
		// 超过上限：把已读的部分接回原流，退回「边转发边捕获」
		c := &bodyCaptureReader{r: io.MultiReader(bytes.NewReader(b), r.Body), max: s.maxBodyCapture}
		c.spool = newReqSpool(s, f, r.ContentLength, func() []byte { return c.captured })
		return &reqBodyCapture{cap: c}, c, nil
	}
	c := &bodyCaptureReader{r: r.Body, max: s.maxBodyCapture}
	c.spool = newReqSpool(s, f, r.ContentLength, func() []byte { return c.captured })
	return &reqBodyCapture{cap: c}, c, nil
}

// reqCaptureLimit 返回本次请求体整读上限：命中请求断点时放宽到 64MB。
func (s *Server) reqCaptureLimit(f *Flow) int64 {
	if s.hasBreakpointRule(f, phaseRequest) {
		return BreakpointCaptureLimit
	}
	return s.maxBodyCapture
}

// respCaptureLimit 返回本次响应体整读上限：命中响应断点时放宽到 64MB。
func (s *Server) respCaptureLimit(f *Flow) int64 {
	if s.hasBreakpointRule(f, phaseResponse) {
		return BreakpointCaptureLimit
	}
	return s.maxBodyCapture
}

// forwardReader 返回当前应转发的 body 读端。
// 整读分支下 reqBody 可能已被重写规则 / 断点改写，因此必须在使用前现取。
// 返回 *bytes.Reader / http.NoBody（而非 io.NopCloser 包装）是为了让 http.NewRequest
// 自动生成 GetBody 与精确 ContentLength，使上游连接复用遇到陈旧连接瞬断时能够安全重放。
func (rb *reqBodyCapture) forwardReader(reqBody []byte) io.Reader {
	if rb.cap != nil {
		return rb.cap
	}
	if len(reqBody) == 0 {
		return http.NoBody
	}
	return bytes.NewReader(reqBody)
}

// drain 尽力排空**尚未被读走**的客户端请求体，避免它残留在隧道读循环的 bufio.Reader 里
// 污染下一条请求（表现为「同一隧道里的第二个请求解析错乱」）。
//
// 为什么只有流式分支需要它：整读分支（rb.cap == nil）在 prepareReqBody 里已把 body 读尽并
// `r.Body.Close`；而流式分支（长度未知 / 超捕获上限）是把 `r.Body` 包进 bodyCaptureReader
// 交给 Transport 边转发边读 —— 一旦在转发**之前**就 return（请求断点被中止、构造出站请求失败），
// 一个字节都没读走，残留在缓冲区里。
//
// 排空动作是底层 `*http.body.Close`（标准库会把剩余 body 读到 EOF），与
// bodyCaptureReader.Close 的隐式契约同源（见其注释）。
//
// ⚠ 必须在**回写错误响应之前**调用：客户端一读到 502 就可能停止发送，
// 此后再排空会一直阻塞到读超时。排空失败无所谓，不改变错误响应的语义。
func (rb *reqBodyCapture) drain() {
	if rb != nil && rb.cap != nil {
		_ = rb.cap.Close()
	}
}

// needsRawBody 判断「展示文本无法承载原始字节」，需要在 Flow 里额外留一份原始字节。
//
// 两种情形，缺一不可：
// 1. **文本被转换过** —— 典型是 Content-Encoding: gzip，decodeContent 给的是解压后的内容，
// 与原始字节不同。重放必须用原始字节，否则会「解压后再配上原来的压缩头」发给上游。
// 2. **原始字节不是合法 UTF-8** —— 界面拿到的 Flow 要经过 JSON 序列化，Go 的
// encoding/json 会把非法字节替换成 U+FFFD，**原始字节就此丢失**。
// 注意第 2 条不能靠「比较文本与原始字节」得出：Go 的 string 能原样装下任意字节，
// 所以 `[]byte(text) == raw` 对一段非法 UTF-8 也是成立的 —— 但过完 JSON 就不一样了。
func needsRawBody(text string, raw []byte) bool {
	return !bytes.Equal([]byte(text), raw) || !utf8.Valid(raw)
}

// setReqBody 写入请求体的展示文本，并在「展示文本无法无损还原原始字节」时额外保留原始字节。
//
// 为什么必须额外留一份：重放（A7）要逐字节还原当初发出去的体，而 decodeContent 是**有损**的
// ——二进制会被转义成 `\xNN`、压缩会被解压（却仍带着原来的 Content-Encoding 头）。
// 判据见 needsRawBody，纯文本请求体（绝大多数）零额外开销。
func setReqBody(f *Flow, raw []byte, contentEncoding string) {
	text := decodeContent(raw, contentEncoding)
	f.ReqBody = text
	if len(raw) == 0 || !needsRawBody(text, raw) {
		return
	}
	// multipart 的原始字节历史上就存在 ReqBodyBase64（界面 multipart 预览在用），
	// 已有就不重复存 —— 重放侧会先读 ReqBodyRawB64、再回落到 ReqBodyBase64。
	if f.ReqBodyBase64 != "" {
		return
	}
	f.ReqBodyRawB64 = base64.StdEncoding.EncodeToString(raw)
}

// ApplyRawBodies 把**原始字节**按抓包路径的同一套规则写进 Flow 的展示字段。
//
// 供 HAR / .flow 导入复用：导入回来的会话必须与抓回来的长得一样 ——
// 展示文本走 decodeContent，二进制/压缩体额外保留原始字节（重放要用），
// 图片响应补 RespBodyBase64（界面图片预览依赖它，RespBody 走 JSON 会被 U+FFFD 破坏）。
func (f *Flow) ApplyRawBodies(reqRaw, respRaw []byte, reqEnc, respEnc string) {
	if reqRaw != nil {
		setReqBody(f, reqRaw, reqEnc)
		f.ReqBodySize = len(reqRaw)
		f.ReqBodyKept = int64(len(reqRaw))
		f.ReqSize = len(reqRaw)
	}
	if respRaw != nil {
		text := decodeContent(respRaw, respEnc)
		f.RespBody = text
		f.RespBodySize = len(respRaw)
		f.RespBodyKept = int64(len(respRaw))
		f.RespSize = len(respRaw)
		// 两种情况都要留 base64（判据见 needsRawBody）：
		// ① 文本被转换过（压缩体）—— 不留就再也拿不回原始字节；
		// ② 原始字节非法 UTF-8 —— 过一遍 JSON 就被替换成 U+FFFD，界面看不到原样。
		// 图片响应另按类型判断（界面预览就是靠它），且必须先解密（同 captureImageBody）。
		if isImageContentType(f.RespContentType) {
			if b, err := DecodeBodyBytes(respRaw, respEnc, 64*1024*1024); err == nil {
				f.RespBodyBase64 = base64.StdEncoding.EncodeToString(b)
			} else {
				f.RespBodyBase64 = base64.StdEncoding.EncodeToString(respRaw)
			}
		} else if needsRawBody(text, respRaw) {
			f.RespBodyBase64 = base64.StdEncoding.EncodeToString(respRaw)
		}
	}
}

// recordFull 把整读结果写入 Flow（仅整读分支调用）。
// 整读分支的内存副本就是完整正文（≤ 整读上限）⇒ 不落盘、不标截断。
func (rb *reqBodyCapture) recordFull(f *Flow, r *http.Request) {
	if strings.Contains(strings.ToLower(r.Header.Get("Content-Type")), "multipart/") {
		f.ReqBodyBase64 = base64.StdEncoding.EncodeToString(rb.full)
	}
	setReqBody(f, rb.full, r.Header.Get("Content-Encoding"))
	f.ReqTruncated = false
	f.ReqSize = len(rb.full)
	f.ReqBodySize = len(rb.full)
	f.ReqBodyKept = int64(len(rb.full))
}

// recordCaptured 把旁听结果写入 Flow（必须在 RoundTrip 之后调用，那时字节才收全）。
//
// 语义修正：ReqBodySize = 请求体**真实总字节数**（bodyCaptureReader.seen），
// 留在内存副本里的前缀字节数改记 ReqBodyKept —— 与响应侧 RespBodySize/RespBodyKept 对齐。
// （旧行为把 ReqBodySize 记成捕获副本大小，截断时界面的「完整大小」无从得知。）
func (rb *reqBodyCapture) recordCaptured(f *Flow, r *http.Request) {
	rb.cap.spool.Close() // 幂等：Transport 侧可能已封口（见 reqSpool.Close）
	setReqBody(f, rb.cap.captured, r.Header.Get("Content-Encoding"))
	f.ReqTruncated = rb.cap.truncated
	f.ReqBodyKept = int64(len(rb.cap.captured))
	total := rb.cap.seen
	if total <= 0 {
		total = int64(len(rb.cap.captured))
	}
	f.ReqSize = int(total)
	f.ReqBodySize = int(total)
}

// 时序是这里唯一的难点：trailers 的值是 body 读到 EOF 时才填进 req.Trailer 的。
// - 整读分支（rb.cap == nil）：body 已在**本 goroutine** 读完，直接读安全；
// - 旁听分支（rb.cap != nil）：body 是 **Transport 的 writeLoop goroutine** 在读，
// 我们这边直接读同一张 map 就是跨 goroutine 读 —— `-race` 会判数据竞争。
// 只能等 body 被 Transport 关掉（bodyCaptureReader.Close，发生在写 trailers 之后）
// 再用原子标志确认；拿不到就如实留空，绝不猜。
func (rb *reqBodyCapture) recordReqTrailers(f *Flow, r *http.Request) {
	if rb.cap != nil && !rb.cap.done.Load() {
		return
	}
	f.ReqTrailers = headersToSlice(realTrailers(r.Trailer))
}

// decodeContent 尝试按 Content-Encoding 解压响应体，返回可直接展示的文本。
//
// 为什么需要：大多数站点对 JSON/HTML 启用 gzip/br 压缩，代理捕获到的是压缩后的
// 二进制字节，直接当字符串展示就是乱码。这里做解压后再转文本（仅供展示，转发仍用原始字节）。
func decodeContent(raw []byte, contentEncoding string) string {
	if len(raw) == 0 {
		return ""
	}
	if b, err := DecodeBodyBytes(raw, contentEncoding, 8*1024*1024); err == nil {
		return printable(b)
	}
	// 未声明压缩或解压失败：原样返回，但做可打印性兜底
	return printable(raw)
}

// ErrNoContentEncoding 表示响应没有声明 Content-Encoding（无需解码，不是错误态）。
// ErrBodyTooLarge 表示解压后超过调用方给的上限（防压缩炸弹）。
var (
	ErrNoContentEncoding = errors.New("no content-encoding")
	ErrBodyTooLarge      = errors.New("decoded body too large")
)

// contentEncodingOf 把可能多次出现的 Content-Encoding 头合并为逗号分隔串（RFC 9110 §8.4）。
func contentEncodingOf(h http.Header) string {
	if h == nil {
		return ""
	}
	vals := h.Values("Content-Encoding")
	if len(vals) == 0 {
		return ""
	}
	if len(vals) == 1 {
		return vals[0]
	}
	return strings.Join(vals, ", ")
}

// maxEncodingLayers 限制单条报文允许叠加的 Content-Encoding 层数，防止恶意头构造无限解码。
const maxEncodingLayers = 8

// DecodeBodyBytes 按 Content-Encoding 解压正文，返回**解码后的原始字节**。
//
// 支持：gzip (x-gzip)、deflate (zlib / 裸 deflate)、br (Brotli)、zstd (x-zstd)，
// 以及逗号分隔的多层叠加编码（按 RFC 9110 §8.4 逆序逐层解开，每层均受 limit 限流防压缩炸弹）。
//
// 与 decodeContent 的分工：decodeContent 只服务「展示文本」（最后还要 printable），
// 而图片预览 / 剪贴板 / 解码下载需要的是真正的字节 —— 把压缩块当图片交给浏览器，
// 结果就是破图与复制失败。
func DecodeBodyBytes(raw []byte, contentEncoding string, limit int64) ([]byte, error) {
	if len(raw) == 0 {
		return nil, ErrNoContentEncoding
	}
	if limit <= 0 {
		limit = 8 * 1024 * 1024
	}
	parts := strings.Split(strings.ToLower(contentEncoding), ",")
	var layers []string
	for _, p := range parts {
		tok := strings.TrimSpace(p)
		if tok == "" || tok == "identity" {
			continue
		}
		layers = append(layers, tok)
	}
	if len(layers) == 0 {
		return nil, ErrNoContentEncoding
	}
	if len(layers) > maxEncodingLayers {
		return nil, fmt.Errorf("too many content-encoding layers: %d", len(layers))
	}

	cur := raw
	decodedAny := false
	// RFC 9110 §8.4：编码按「施加顺序」排列，解码必须按逆序从最外层向内逐层剥离。
	for i := len(layers) - 1; i >= 0; i-- {
		next, ok, err := decodeSingleEncoding(cur, layers[i], limit)
		if err != nil {
			return nil, err
		}
		if ok {
			cur = next
			decodedAny = true
		}
	}
	if !decodedAny {
		return nil, ErrNoContentEncoding
	}
	return cur, nil
}

func decodeSingleEncoding(raw []byte, tok string, limit int64) ([]byte, bool, error) {
	read := func(r io.Reader) ([]byte, error) {
		b, err := io.ReadAll(io.LimitReader(r, limit+1))
		if err != nil {
			return nil, err
		}
		if int64(len(b)) > limit {
			return nil, ErrBodyTooLarge
		}
		return b, nil
	}
	switch tok {
	case "gzip", "x-gzip":
		r, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, true, err
		}
		defer r.Close()
		b, err := read(r)
		return b, true, err
	case "deflate":
		// deflate 有两种：zlib 包装 与 裸 deflate；若第一次已命中上限 ErrBodyTooLarge，不再二次解压
		b, err := read(flate.NewReader(bytes.NewReader(raw)))
		if err == nil {
			return b, true, nil
		}
		if errors.Is(err, ErrBodyTooLarge) {
			return nil, true, err
		}
		stripped := stripZlibHeader(raw)
		if len(stripped) == len(raw) {
			return nil, true, err
		}
		b, err = read(flate.NewReader(bytes.NewReader(stripped)))
		return b, true, err
	case "br", "brotli":
		b, err := read(brotli.NewReader(bytes.NewReader(raw)))
		return b, true, err
	case "zstd", "x-zstd":
		// Zstandard (RFC 8878)：Chrome 123+/Firefox/现代 CDN 默认启用。
		// WithDecoderConcurrency(1) 避免每次解压额外拉起 worker goroutine。
		maxMem := uint64(limit)
		if maxMem < 1<<20 {
			maxMem = 1 << 20
		}
		zr, err := zstd.NewReader(bytes.NewReader(raw),
			zstd.WithDecoderConcurrency(1),
			zstd.WithDecoderMaxMemory(maxMem),
		)
		if err != nil {
			return nil, true, err
		}
		defer zr.Close()
		b, err := read(zr)
		return b, true, err
	default:
		return raw, false, nil
	}
}

// stripZlibHeader 校验并去掉 zlib 2 字节头（RFC 1950：CM=8 且 (CMF<<8|FLG)%31==0）。
func stripZlibHeader(b []byte) []byte {
	if len(b) > 2 && b[0]&0x0f == 8 && ((int(b[0])<<8|int(b[1]))%31 == 0) {
		return b[2:]
	}
	return b
}

// printable 把字节转为可展示字符串：合法 UTF-8 直接用；否则用可见替代，避免乱码方块。
func printable(b []byte) string {
	s := string(b)
	if isValidUTF8(b) {
		// 正常 UTF-8（中文等）直接返回
		return s
	}
	// 非文本内容：安全转义控制字符，保留可读部分
	return escapeBinary(b)
}

func isValidUTF8(b []byte) bool {
	return utf8.Valid(b)
}

// escapeBinary 将二进制字节转义成可读形式（\xNN），避免渲染出乱码方块。
func escapeBinary(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		if c == '\n' || c == '\r' || c == '\t' || (c >= 0x20 && c < 0x7f) {
			sb.WriteByte(c)
		} else {
			fmt.Fprintf(&sb, "\\x%02x", c)
		}
	}
	return sb.String()
}

// shouldCaptureBody 判断是否值得捕获 Body（避免把视频/图片/压缩包读进内存）。
func shouldCaptureBody(contentType string, contentLength int64) bool {
	ok, _ := shouldCaptureBodyReason(contentType, contentLength)
	return ok
}

// shouldCaptureBodyReason 是 shouldCaptureBody 的「带原因」版本。
//
// 界面需要如实告诉用户「这条为什么没有正文」，而不是给一片空白：原因分两类 ——
// - "too_large" ：超过体积门槛（正文根本不是「类型」问题）
// - "binary_type" ：类型属于二进制/媒体（图片除外，图片要能预览）
//
// 空串 = 捕获。把判据放在一处，避免「判断」与「解释」两套逻辑各自漂移。
func shouldCaptureBodyReason(contentType string, contentLength int64) (bool, string) {
	// 明显过大的直接跳过
	if contentLength > 8*1024*1024 {
		return false, "too_large"
	}
	ct := strings.ToLower(contentType)
	// 二进制/媒体类型不捕获正文（仅记录头部与大小）。
	// image/ 例外 —— 图片要能在详情里直接预览，而它通常只有几十 KB；
	// 真正的大图会被上面的 8MB 门槛先挡掉。
	for _, skip := range []string{
		"video/", "audio/", "font/",
		"application/zip", "application/gzip", "application/octet-stream",
		"application/x-msdownload", "application/pdf",
	} {
		if strings.Contains(ct, skip) {
			return false, "binary_type"
		}
	}
	return true, ""
}

// isImageContentType 按 Content-Type 判断响应是不是图片。
func isImageContentType(ct string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(ct)), "image/")
}

// isBinaryAPIContentType 判断「移动端 API 常用的二进制格式」。
//
// 这些格式的**展示文本**（decodeContent → printable → escapeBinary）是一串 \xNN，
// 前端「解码」视图必须拿到**原始字节**才能真正解出结构，所以按类型额外留 base64 ——
// 与图片预览是同一条理由。命中面刻意收窄：只认明确声明了这类 Content-Type 的响应，
// 不打「看起来像二进制」的猜测（那会把一堆普通响应也塞进 base64，白占内存）。
func isBinaryAPIContentType(ct string) bool {
	c := strings.ToLower(strings.TrimSpace(ct))
	if c == "" {
		return false
	}
	return strings.Contains(c, "protobuf") ||
		strings.Contains(c, "msgpack") ||
		strings.Contains(c, "grpc") ||
		strings.Contains(c, "cbor") ||
		strings.Contains(c, "dns-message")
}

// captureImageBody 给图片响应体额外准备 base64 通道。
// 后端不解析图片内容，能不能显示交给前端（拿不到尺寸就只显示格式与大小）。
//
// ⚠ 图片必须**先按 Content-Encoding 解密再存**：抓到的字节是传输态，
// 图片被 br/gzip 压缩时直接交给 <img> 必然破图，复制剪贴板也会因「不是合法 PNG」失败。
// 只对图片做这一步；protobuf/msgpack 的 base64 语义保持不变（Hex/解码视图依赖传输态）。
func (f *Flow) captureImageBody(ct, contentEncoding string, raw []byte) {
	// A18：除图片外，protobuf / msgpack 这类移动端二进制格式也要留原始字节。
	// 本函数被 9 条响应路径共同调用（h2 / 整读 / 旁听 / 重放…），所以改这一处即全覆盖。
	if len(raw) == 0 {
		return
	}
	img := isImageContentType(ct)
	if !img && !isBinaryAPIContentType(ct) {
		return
	}
	if img {
		if b, err := DecodeBodyBytes(raw, contentEncoding, 64*1024*1024); err == nil {
			raw = b
		}
	}
	f.RespBodyBase64 = base64.StdEncoding.EncodeToString(raw)
}

// OnTunnelOpen 实现 socks5.FlowSink：隧道建立成功时立即创建会话并上屏。
// 返回会话 ID，供关闭时更新。
func (s *Server) OnTunnelOpen(clientAddr, target string) string {
	host, _, _ := net.SplitHostPort(target)
	if host == "" {
		host = target
	}
	f := &Flow{
		ID:         s.nextID(),
		Method:     "CONNECT",
		Scheme:     "socks5",
		Host:       host,
		Path:       "/",
		URL:        "socks5://" + target,
		StatusCode: 200,
		StatusText: "Tunnel Established",
		Time:       time.Now(),
		Protocol:   "SOCKS5",
		ClientAddr: clientAddr,
		ProxyProto: "socks5",
		Source:     "qing",
		Tunnel:     true,
		StreamID:   1,
		ConnID:     s.connIDFor(clientAddr),
	}
	f.setClient(clientAddr, "") // SOCKS5 隧道不承载包名（v1 范围外，见接口规格 §5）
	s.publish(f)
	return f.ID
}
