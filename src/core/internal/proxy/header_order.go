package proxy

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/net/http2/hpack"
)

const (
	maxCapturedHeaderBytes = 512 * 1024
	maxH2HeaderBlockBytes  = 512 * 1024
	maxQueuedHeaderOrders  = 256
)

type reqHeaderOrderCtxKey struct{}

// withReqHeaderOrder 将解析到的请求头原始顺序存入上下文，避免修改各转发函数签名。
func withReqHeaderOrder(ctx context.Context, order []string) context.Context {
	if len(order) == 0 {
		return ctx
	}
	return context.WithValue(ctx, reqHeaderOrderCtxKey{}, order)
}

func reqHeaderOrderFrom(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	if v, ok := ctx.Value(reqHeaderOrderCtxKey{}).([]string); ok {
		return v
	}
	return nil
}

// headerOrderFromSlice 从已有的有序键值对切片中提取键名顺序，供重写或断点修改后保留原序。
func headerOrderFromSlice(pairs [][2]string) []string {
	if len(pairs) == 0 {
		return nil
	}
	out := make([]string, len(pairs))
	for i, p := range pairs {
		out[i] = p[0]
	}
	return out
}

// headersToSliceOrdered 按 rawOrder 还原 http.Header 的原始出现顺序。
// 同键多值（如多条 Set-Cookie）按队列顺序逐条消费；未出现在 rawOrder 中的新增头按键名字母序追加在末尾。
func headersToSliceOrdered(h http.Header, rawOrder []string) [][2]string {
	if len(h) == 0 {
		return nil
	}
	if len(rawOrder) == 0 {
		return headersToSlice(h)
	}
	rem := make(map[string][]string, len(h))
	total := 0
	for k, vs := range h {
		cp := make([]string, len(vs))
		copy(cp, vs)
		rem[http.CanonicalHeaderKey(k)] = cp
		total += len(vs)
	}
	out := make([][2]string, 0, total)
	for _, rk := range rawOrder {
		ck := http.CanonicalHeaderKey(rk)
		vs := rem[ck]
		if len(vs) == 0 {
			continue
		}
		out = append(out, [2]string{ck, vs[0]})
		if len(vs) == 1 {
			delete(rem, ck)
		} else {
			rem[ck] = vs[1:]
		}
	}
	if len(rem) > 0 {
		extra := make([]string, 0, len(rem))
		for k := range rem {
			extra = append(extra, k)
		}
		sort.Strings(extra)
		for _, k := range extra {
			for _, v := range rem[k] {
				out = append(out, [2]string{k, v})
			}
		}
	}
	return out
}

// prependReader 允许在解析请求头后把已读头字节与 bufio 预读字节无损回填给 http.ReadRequest。
type prependReader struct {
	buf []byte
	r   io.Reader
}

func (p *prependReader) prepend(chunks ...[]byte) {
	total := len(p.buf)
	for _, c := range chunks {
		total += len(c)
	}
	next := make([]byte, 0, total)
	for _, c := range chunks {
		next = append(next, c...)
	}
	if len(p.buf) > 0 {
		next = append(next, p.buf...)
	}
	p.buf = next
}

func (p *prependReader) Read(dst []byte) (int, error) {
	if len(p.buf) > 0 {
		n := copy(dst, p.buf)
		p.buf = p.buf[n:]
		return n, nil
	}
	return p.r.Read(dst)
}

// readHTTP1RequestOrdered 先逐行收集 HTTP/1.x 请求头真实顺序，再回填字节交由标准库完整解析。
func readHTTP1RequestOrdered(br *bufio.Reader, pr *prependReader) (*http.Request, []string, error) {
	var rawBuf bytes.Buffer
	var order []string
	lineIdx := 0
	for {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 {
			rawBuf.Write(line)
			if lineIdx > 0 {
				trimmed := strings.TrimRight(string(line), "\r\n")
				if trimmed == "" {
					break
				}
				// 跳过 obs-fold 续行，只记录独立头字段的键名。
				if trimmed[0] != ' ' && trimmed[0] != '\t' {
					if colon := strings.IndexByte(trimmed, ':'); colon > 0 {
						order = append(order, strings.TrimSpace(trimmed[:colon]))
					}
				}
			}
			lineIdx++
		}
		if rawBuf.Len() > maxCapturedHeaderBytes {
			order = nil
			break
		}
		if err != nil {
			if rawBuf.Len() == 0 && br.Buffered() == 0 {
				return nil, nil, err
			}
			break
		}
	}
	n := br.Buffered()
	var rem []byte
	if n > 0 {
		if peeked, err := br.Peek(n); err == nil {
			rem = append([]byte(nil), peeked...)
		}
		_, _ = br.Discard(n)
	}
	pr.prepend(rawBuf.Bytes(), rem)
	br.Reset(pr)
	req, err := http.ReadRequest(br)
	if err != nil {
		return nil, nil, err
	}
	return req, order, nil
}

// http1ReqOrderConn 旁路嗅探明文 HTTP 代理连接上的请求头顺序。
// 遇到 CONNECT 隧道请求或超限畸形头时立即停用解析，后续字节零开销透传。
type http1ReqOrderConn struct {
	net.Conn
	mu        sync.Mutex
	disabled  bool
	inHeaders bool
	sawReqLn  bool
	lineBuf   []byte
	curOrder  []string
	pending   [][]string
}

func newHTTP1ReqOrderConn(c net.Conn) *http1ReqOrderConn {
	return &http1ReqOrderConn{
		Conn:      c,
		inHeaders: true,
	}
}

func (c *http1ReqOrderConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.feedRead(p[:n])
	}
	return n, err
}

func (c *http1ReqOrderConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if n > 0 {
		// 服务端开始写出响应意味着当前请求头块已结束，准备接收下一条 keep-alive 请求。
		c.mu.Lock()
		if !c.disabled && !c.inHeaders {
			c.inHeaders = true
			c.sawReqLn = false
			c.lineBuf = c.lineBuf[:0]
			c.curOrder = nil
		}
		c.mu.Unlock()
	}
	return n, err
}

func (c *http1ReqOrderConn) feedRead(data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disabled || !c.inHeaders {
		return
	}
	for _, b := range data {
		c.lineBuf = append(c.lineBuf, b)
		if len(c.lineBuf) > 32*1024 {
			c.disabled = true
			c.lineBuf = nil
			c.curOrder = nil
			return
		}
		if b != '\n' {
			continue
		}
		line := strings.TrimRight(string(c.lineBuf), "\r\n")
		c.lineBuf = c.lineBuf[:0]
		if !c.sawReqLn {
			if line == "" {
				continue
			}
			// CONNECT / PRI（h2c 序言）之后不再属于明文 HTTP/1.1 请求序列。
			upperLine := strings.ToUpper(line)
			if strings.HasPrefix(upperLine, "CONNECT ") || strings.HasPrefix(upperLine, "PRI ") {
				c.disabled = true
				c.curOrder = nil
				return
			}
			c.sawReqLn = true
			c.curOrder = nil
			continue
		}
		if line == "" {
			if len(c.pending) < maxQueuedHeaderOrders {
				cp := make([]string, len(c.curOrder))
				copy(cp, c.curOrder)
				c.pending = append(c.pending, cp)
			}
			c.inHeaders = false
			c.sawReqLn = false
			c.curOrder = nil
			return
		}
		if line[0] != ' ' && line[0] != '\t' {
			if colon := strings.IndexByte(line, ':'); colon > 0 {
				c.curOrder = append(c.curOrder, strings.TrimSpace(line[:colon]))
			}
		}
	}
}

func (c *http1ReqOrderConn) takeOrder() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.pending) == 0 {
		return nil
	}
	out := c.pending[0]
	c.pending = c.pending[1:]
	return out
}

func (c *http1ReqOrderConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return io.ErrClosedPipe
}

type http1ReqConnCtxKey struct{}

func takeConnReqHeaderOrder(ctx context.Context) []string {
	if ctx == nil {
		return nil
	}
	if oc, ok := ctx.Value(http1ReqConnCtxKey{}).(*http1ReqOrderConn); ok && oc != nil {
		return oc.takeOrder()
	}
	return nil
}

// h1RespOrderConn 旁路记录 HTTP/1.x 上游连接返回的响应头顺序。
// 每次 Write 发起新请求时重置状态，Read 遇到非 101 的 1xx 临时响应头则跳过并继续等待最终响应头；
// 解析完 101 Switching Protocols 响应头后置 upgraded=true，后续升级后的双向流（如 WebSocket 帧）零锁直通。
type h1RespOrderConn struct {
	net.Conn
	mu        sync.Mutex
	inHeaders atomic.Bool
	upgraded  atomic.Bool
	sawStatus bool
	saw101    bool
	skip1xx   bool
	lineBuf   []byte
	curOrder  []string
	lastOrder []string
}

func newH1RespOrderConn(c net.Conn) *h1RespOrderConn {
	return &h1RespOrderConn{Conn: c}
}

func (c *h1RespOrderConn) Write(p []byte) (int, error) {
	if len(p) > 0 && !c.upgraded.Load() {
		c.mu.Lock()
		if !c.upgraded.Load() {
			c.inHeaders.Store(true)
			c.sawStatus = false
			c.saw101 = false
			c.skip1xx = false
			c.lineBuf = c.lineBuf[:0]
			c.curOrder = nil
			c.lastOrder = nil
		}
		c.mu.Unlock()
	}
	return c.Conn.Write(p)
}

func (c *h1RespOrderConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 && !c.upgraded.Load() && c.inHeaders.Load() {
		c.feedResp(p[:n])
	}
	return n, err
}

func (c *h1RespOrderConn) feedResp(data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.upgraded.Load() || !c.inHeaders.Load() {
		return
	}
	for _, b := range data {
		c.lineBuf = append(c.lineBuf, b)
		if len(c.lineBuf) > 32*1024 {
			c.inHeaders.Store(false)
			c.lineBuf = nil
			c.curOrder = nil
			return
		}
		if b != '\n' {
			continue
		}
		line := strings.TrimRight(string(c.lineBuf), "\r\n")
		c.lineBuf = c.lineBuf[:0]
		if !c.sawStatus {
			if !strings.HasPrefix(line, "HTTP/") {
				c.inHeaders.Store(false)
				return
			}
			c.sawStatus = true
			c.saw101 = isHTTP101StatusLine(line)
			c.skip1xx = !c.saw101 && isHTTP1xxStatusLine(line)
			c.curOrder = nil
			continue
		}
		if line == "" {
			if c.skip1xx {
				// 100/103 等临时响应后紧跟着真正的最终响应，重置状态继续解析。
				c.sawStatus = false
				c.saw101 = false
				c.skip1xx = false
				c.curOrder = nil
				continue
			}
			cp := make([]string, len(c.curOrder))
			copy(cp, c.curOrder)
			c.lastOrder = cp
			c.inHeaders.Store(false)
			c.sawStatus = false
			if c.saw101 {
				c.upgraded.Store(true)
				c.saw101 = false
			}
			c.curOrder = nil
			return
		}
		if !c.skip1xx && line[0] != ' ' && line[0] != '\t' {
			if colon := strings.IndexByte(line, ':'); colon > 0 {
				c.curOrder = append(c.curOrder, strings.TrimSpace(line[:colon]))
			}
		}
	}
}

func isHTTP101StatusLine(line string) bool {
	sp := strings.IndexByte(line, ' ')
	if sp < 0 || sp+1 >= len(line) {
		return false
	}
	rest := strings.TrimLeft(line[sp+1:], " ")
	if len(rest) < 3 || rest[:3] != "101" {
		return false
	}
	return len(rest) == 3 || rest[3] == ' ' || rest[3] == '\t'
}

func isHTTP1xxStatusLine(line string) bool {
	sp := strings.IndexByte(line, ' ')
	if sp < 0 || sp+2 >= len(line) {
		return false
	}
	rest := strings.TrimLeft(line[sp+1:], " ")
	return len(rest) >= 3 && rest[0] == '1' && rest[1] >= '0' && rest[1] <= '9' && rest[2] >= '0' && rest[2] <= '9'
}

func (c *h1RespOrderConn) takeRespHeaderOrder() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.lastOrder
	c.lastOrder = nil
	return out
}

func (c *h1RespOrderConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return io.ErrClosedPipe
}

// withRespOrderTrace 通过 httptrace 捕获本次上游请求实际使用的连接，在 RoundTrip 返回后取回原始响应头顺序。
func withRespOrderTrace(ctx context.Context) (context.Context, func() []string) {
	var mu sync.Mutex
	var rc *h1RespOrderConn
	trace := &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			if c, ok := info.Conn.(*h1RespOrderConn); ok {
				mu.Lock()
				rc = c
				mu.Unlock()
			}
		},
	}
	ctx = httptrace.WithClientTrace(ctx, trace)
	return ctx, func() []string {
		mu.Lock()
		c := rc
		mu.Unlock()
		if c == nil {
			return nil
		}
		return c.takeRespHeaderOrder()
	}
}

// h2ReqOrderEntry 记录单个 HTTP/2 请求解码后的伪头路由与普通头出现顺序。
type h2ReqOrderEntry struct {
	method string
	path   string
	order  []string
}

type h2StreamBlock struct {
	buf       bytes.Buffer
	endStream bool
}

// h2ReqOrderConn 旁路解码客户端发来的 HTTP/2 HEADERS/CONTINUATION 帧以保留真实头序。
// 任何帧格式或 HPACK 状态异常都只停用旁路解析，绝不干扰底层连接数据流。
// 对 DATA 等非头帧使用 skipBytes 零拷贝跳过，避免大文件上传时重复拷贝与堆分配。
type h2ReqOrderConn struct {
	net.Conn
	mu          sync.Mutex
	disabled    atomic.Bool
	prefaceLeft int
	skipBytes   int
	hdrBuf      [9]byte
	hdrLen      int
	curType     byte
	curFlags    byte
	curStream   uint32
	curNeed     int
	payloadBuf  []byte
	dec         *hpack.Decoder
	streams     map[uint32]*h2StreamBlock
	queue       []h2ReqOrderEntry
}

const h2ClientPrefaceLen = 24

func newH2ReqOrderConn(c net.Conn) *h2ReqOrderConn {
	return &h2ReqOrderConn{
		Conn:        c,
		prefaceLeft: h2ClientPrefaceLen,
		dec:         hpack.NewDecoder(4096, nil),
		streams:     make(map[uint32]*h2StreamBlock),
	}
}

func (c *h2ReqOrderConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 && !c.disabled.Load() {
		c.feedH2(p[:n])
	}
	return n, err
}

func (c *h2ReqOrderConn) feedH2(data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disabled.Load() {
		return
	}
	if c.prefaceLeft > 0 {
		if len(data) <= c.prefaceLeft {
			c.prefaceLeft -= len(data)
			return
		}
		data = data[c.prefaceLeft:]
		c.prefaceLeft = 0
	}
	const (
		frameHeaders      = 0x01
		frameSettings     = 0x04
		frameContinuation = 0x09
	)
	for len(data) > 0 {
		if c.skipBytes > 0 {
			if len(data) <= c.skipBytes {
				c.skipBytes -= len(data)
				return
			}
			data = data[c.skipBytes:]
			c.skipBytes = 0
			continue
		}
		if c.curNeed > 0 {
			take := len(data)
			if take > c.curNeed {
				take = c.curNeed
			}
			c.payloadBuf = append(c.payloadBuf, data[:take]...)
			data = data[take:]
			c.curNeed -= take
			if c.curNeed == 0 {
				c.handleFrameLocked(c.curType, c.curFlags, c.curStream, c.payloadBuf)
				c.payloadBuf = c.payloadBuf[:0]
				if c.disabled.Load() {
					return
				}
			}
			continue
		}
		need := 9 - c.hdrLen
		take := len(data)
		if take > need {
			take = need
		}
		copy(c.hdrBuf[c.hdrLen:], data[:take])
		c.hdrLen += take
		data = data[take:]
		if c.hdrLen < 9 {
			return
		}
		c.hdrLen = 0
		length := int(c.hdrBuf[0])<<16 | int(c.hdrBuf[1])<<8 | int(c.hdrBuf[2])
		ftype := c.hdrBuf[3]
		flags := c.hdrBuf[4]
		streamID := (uint32(c.hdrBuf[5])&0x7f)<<24 | uint32(c.hdrBuf[6])<<16 | uint32(c.hdrBuf[7])<<8 | uint32(c.hdrBuf[8])
		if ftype != frameHeaders && ftype != frameSettings && ftype != frameContinuation {
			// 非头帧（如 DATA / WINDOW_UPDATE / PING）直接跳过，零拷贝、零分配。
			c.skipBytes = length
			continue
		}
		if length > maxH2HeaderBlockBytes {
			c.disableLocked()
			return
		}
		if length == 0 {
			c.handleFrameLocked(ftype, flags, streamID, nil)
			if c.disabled.Load() {
				return
			}
			continue
		}
		c.curType = ftype
		c.curFlags = flags
		c.curStream = streamID
		c.curNeed = length
		if cap(c.payloadBuf) < length {
			c.payloadBuf = make([]byte, 0, length)
		} else {
			c.payloadBuf = c.payloadBuf[:0]
		}
	}
}

func (c *h2ReqOrderConn) disableLocked() {
	c.disabled.Store(true)
	c.payloadBuf = nil
	c.streams = nil
}

func (c *h2ReqOrderConn) handleFrameLocked(ftype, flags byte, streamID uint32, payload []byte) {
	const (
		frameHeaders      = 0x01
		frameSettings     = 0x04
		frameContinuation = 0x09
		flagEndHeaders    = 0x04
		flagPadded        = 0x08
		flagPriority      = 0x20
	)
	switch ftype {
	case frameSettings:
		if flags&0x01 != 0 || len(payload)%6 != 0 {
			return
		}
		for i := 0; i+6 <= len(payload); i += 6 {
			id := uint16(payload[i])<<8 | uint16(payload[i+1])
			val := uint32(payload[i+2])<<24 | uint32(payload[i+3])<<16 | uint32(payload[i+4])<<8 | uint32(payload[i+5])
			if id == 0x01 {
				c.dec.SetAllowedMaxDynamicTableSize(val)
			}
		}
	case frameHeaders:
		if streamID == 0 {
			return
		}
		frag := payload
		if flags&flagPadded != 0 {
			if len(frag) < 1 {
				c.disableLocked()
				return
			}
			padLen := int(frag[0])
			frag = frag[1:]
			if padLen > len(frag) {
				c.disableLocked()
				return
			}
			frag = frag[:len(frag)-padLen]
		}
		if flags&flagPriority != 0 {
			if len(frag) < 5 {
				c.disableLocked()
				return
			}
			frag = frag[5:]
		}
		sb := &h2StreamBlock{}
		sb.buf.Write(frag)
		if flags&flagEndHeaders != 0 {
			c.decodeBlockLocked(sb.buf.Bytes())
			return
		}
		c.streams[streamID] = sb
	case frameContinuation:
		sb := c.streams[streamID]
		if sb == nil {
			return
		}
		if sb.buf.Len()+len(payload) > maxH2HeaderBlockBytes {
			c.disableLocked()
			return
		}
		sb.buf.Write(payload)
		if flags&flagEndHeaders != 0 {
			delete(c.streams, streamID)
			c.decodeBlockLocked(sb.buf.Bytes())
		}
	}
}

func (c *h2ReqOrderConn) decodeBlockLocked(block []byte) {
	var method, path string
	var order []string
	c.dec.SetEmitFunc(func(hf hpack.HeaderField) {
		if strings.HasPrefix(hf.Name, ":") {
			switch hf.Name {
			case ":method":
				method = hf.Value
			case ":path":
				path = hf.Value
			}
			return
		}
		order = append(order, hf.Name)
	})
	if _, err := c.dec.Write(block); err != nil {
		c.disableLocked()
		return
	}
	if err := c.dec.Close(); err != nil {
		c.disableLocked()
		return
	}
	if len(order) == 0 {
		return
	}
	if len(c.queue) >= maxQueuedHeaderOrders {
		c.queue = c.queue[1:]
	}
	c.queue = append(c.queue, h2ReqOrderEntry{
		method: method,
		path:   path,
		order:  order,
	})
}

func (c *h2ReqOrderConn) takeOrder(method, reqURI string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, item := range c.queue {
		if item.method == method && item.path == reqURI {
			out := item.order
			c.queue = append(c.queue[:i], c.queue[i+1:]...)
			return out
		}
	}
	// 部分扩展 CONNECT 或空 :path 场景退化为仅按方法匹配最早一条。
	for i, item := range c.queue {
		if item.method == method {
			out := item.order
			c.queue = append(c.queue[:i], c.queue[i+1:]...)
			return out
		}
	}
	return nil
}

func (c *h2ReqOrderConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return io.ErrClosedPipe
}
