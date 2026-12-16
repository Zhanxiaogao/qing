package proxy

// 见 SPEC/ref §3
//
//
// 解帧 → 按「消息」聚合 → (websocket_message 钩子：可改 content / drop) → Fragmentizer 分片 → 重编码发出
//
// 而 qing 此前是「读一帧 → 把原始帧字节原样写出去」。原样转发**永远改不了消息**
// （连掩码键都被一并透传，帧头对我们不可写），所以这里补齐三块底座：
//
// 1. 帧编码（wsEncodeFrame）—— 掩码方向由角色决定，这是 RFC 6455 的硬约束；
// 3. permessage-deflate 解压（wsInflate）—— 不处理它，压缩帧一旦重编码就必然解错。
//
// 贯穿全文件的安全底线：**任何一步失败都退回「转发原始帧字节」**，也就是本轮之前的行为。
// 抓包工具绝不能因为自己的解析问题把用户的连接弄断。

import (
	"bytes"
	"compress/flate"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"sync/atomic"
)

const (
	// 见 SPEC/ref §3
	// （注释里写的是「比 4KB 略小，给帧头留位置」）。正文长度变了以后就按它重切。
	wsFragmentSize = 4000

	// wsMaxInflate 单条消息解压后的上限。压缩比可以做到几千倍（全 0 载荷），
	// 不设上限等于给了一个本机内存放大器，所以必须封顶。
	wsMaxInflate = 32 << 20
)

var wsMaskSeed uint64 = 0x243F6A8885A308D3

// wsMaskKey 取 4 字节掩码键。RFC 6455 §5.3 要求掩码键来自强随机源。
//
// 熵源不可用时退化为计数器派生：掩码键的密码学强度在本场景（本机 MITM）不是安全边界，
// 「保证能发出一个合法帧」比「键足够随机」重要得多 —— 这里绝不能 panic。
func wsMaskKey(b []byte) {
	if _, err := rand.Read(b); err == nil {
		return
	}
	seed := atomic.AddUint64(&wsMaskSeed, 0x9E3779B97F4A7C15)
	for i := range b {
		b[i] = byte(seed >> (8 * uint(i%8)))
	}
}

// wsEncodeFrame 把一帧编码进 out（RFC 6455 §5.2）。
//
// masked **必须**按角色决定：客户端→服务端必须加掩码，服务端→客户端必须不加。
// 搞反了对端会立刻以协议错误断开 —— 这是本文件最容易被写错的一处。
//
// rsv1 只用于 permessage-deflate（置位 = 该消息载荷是压缩过的）。
// 我们自己发出的载荷一律是明文，所以调用方基本都传 false。
func wsEncodeFrame(out *bytes.Buffer, opcode int, fin, rsv1 bool, payload []byte, masked bool) {
	var hdr [14]byte
	b0 := byte(opcode) & 0x0F
	if fin {
		b0 |= 0x80
	}
	if rsv1 {
		b0 |= 0x40
	}
	hdr[0] = b0

	n := 2
	switch {
	case len(payload) < 126:
		hdr[1] = byte(len(payload))
	case len(payload) <= 0xFFFF:
		hdr[1] = 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(len(payload)))
		n = 4
	default:
		hdr[1] = 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(len(payload)))
		n = 10
	}
	if masked {
		hdr[1] |= 0x80
	}
	out.Write(hdr[:n])

	if !masked {
		out.Write(payload)
		return
	}
	var key [4]byte
	wsMaskKey(key[:])
	out.Write(key[:])
	start := out.Len()
	out.Write(payload)
	b := out.Bytes()[start:]
	for i := range b {
		b[i] ^= key[i%4]
	}
}

// wsFrameLen 按同样的规则算出「编码这一帧会占多少字节」，用于预算控制。
func wsFrameLen(payloadLen int, masked bool) int {
	n := 2
	switch {
	case payloadLen < 126:
	case payloadLen <= 0xFFFF:
		n = 4
	default:
		n = 10
	}
	if masked {
		n += 4
	}
	return n + payloadLen
}

// ---------------------------------------------------------------------------
// ---------------------------------------------------------------------------

// wsFragmentizer 决定「一条消息要切成几帧」。
//
// 见 SPEC/ref §3
// 中间人可以合并/拆分帧。实践上有两类服务器会出问题：一类拒收超大载荷、
// 一类拒收 CONTINUATION 帧，所以：
//
// 正文长度**没变**（含"我们完全没碰它"）→ 沿用原来的分片尺寸，最大程度保持原样；
// 正文长度**变了** → 按 wsFragmentSize 重切，避免再造出一片巨帧。
type wsFragmentizer struct {
	lens   []int // 原始各片长度（nil 表示没有原始分片信息，例如注入的消息）
	isText bool
}

// emit 把 content 按策略编码进 buf。opcode 传首帧的 opcode（后续片自动用 CONTINUATION）。
func (fr *wsFragmentizer) emit(buf *bytes.Buffer, opcode int, content []byte, masked bool) {
	lens := fr.lens
	if len(lens) == 0 || sumInt(lens) != len(content) {
		lens = chunkLens(len(content), wsFragmentSize)
	}
	off := 0
	for i, n := range lens {
		if off+n > len(content) { // 防御：分片表与正文对不上时退回单片
			lens = chunkLens(len(content), wsFragmentSize)
			off = 0
			i = 0
		}
		op := opcode
		if i > 0 {
			op = wsOpContinuation
		}
		wsEncodeFrame(buf, op, i == len(lens)-1, false, content[off:off+n], masked)
		off += n
	}
}

func sumInt(xs []int) int {
	t := 0
	for _, x := range xs {
		t += x
	}
	return t
}

// chunkLens 把 n 字节按 size 切分。n 为 0 时返回 {0}
// —— 空消息仍然要发一个 fin=true 的空帧，否则对端会一直等这条消息的结束片。
func chunkLens(n, size int) []int {
	if n <= size {
		return []int{n}
	}
	out := make([]int, 0, n/size+1)
	for n > size {
		out = append(out, size)
		n -= size
	}
	return append(out, n)
}

// ---------------------------------------------------------------------------
// permessage-deflate（RFC 7692）
// ---------------------------------------------------------------------------

// wsDeflateParams 是 101 响应里协商出来的压缩扩展参数。
//
// 只解析我们**真的会用**的部分：两个 no_context_takeover 标志。
// 窗口位（*_max_window_bits）我们不做限制 —— 见 wsDeflate 的说明。
type wsDeflateParams struct {
	Enabled bool
	// NoCtxFromServer：上游（服务端）每条消息重置压缩窗口 → 我们可以**逐条独立解压**。
	NoCtxFromServer bool
	// NoCtxFromClient：客户端每条消息重置压缩窗口 → 同理。
	NoCtxFromClient bool
}

// parseWSDeflate 解析 `Sec-WebSocket-Extensions` 响应头。
//
// （它**不会**剥掉这个头，我核对过 proxy/layers/http/__init__.py，那里根本没有出现
// Sec-WebSocket-Extensions 字样）。我们沿用同样的口径。
func parseWSDeflate(header string) wsDeflateParams {
	var p wsDeflateParams
	if header == "" {
		return p
	}
	for _, ext := range strings.Split(header, ",") {
		parts := strings.Split(ext, ";")
		if !strings.EqualFold(strings.TrimSpace(parts[0]), "permessage-deflate") {
			continue
		}
		p.Enabled = true
		for _, kv := range parts[1:] {
			name := strings.TrimSpace(kv)
			if i := strings.IndexByte(name, '='); i >= 0 {
				name = strings.TrimSpace(name[:i])
			}
			switch {
			case strings.EqualFold(name, "server_no_context_takeover"):
				p.NoCtxFromServer = true
			case strings.EqualFold(name, "client_no_context_takeover"):
				p.NoCtxFromClient = true
			}
		}
	}
	return p
}

// wsInflate 解压一条 permessage-deflate 消息的载荷（无上下文延续）。
func wsInflate(payload []byte) ([]byte, error) {
	return wsInflateWithDict(payload, nil)
}

// wsInflateWithDict 使用可选 LZ77 滑动窗口字典解压一条 permessage-deflate 载荷。
//
// 关键细节：发送方把 deflate 流末尾的 sync flush 标记 `00 00 FF FF` 剥掉了
// （RFC 7692 §7.2.2），所以解压前必须补回来。补回来之后，流会结束在一个块边界
// 而不是 BFINAL 处，flate 因此会报 io.ErrUnexpectedEOF —— 那是预期行为，
// 只要拿到数据就算成功。
func wsInflateWithDict(payload, dict []byte) ([]byte, error) {
	if len(payload) == 0 {
		return nil, nil
	}
	src := make([]byte, 0, len(payload)+4)
	src = append(src, payload...)
	src = append(src, 0x00, 0x00, 0xff, 0xff)

	var fr io.ReadCloser
	if len(dict) > 0 {
		fr = flate.NewReaderDict(bytes.NewReader(src), dict)
	} else {
		fr = flate.NewReader(bytes.NewReader(src))
	}
	defer fr.Close()
	out, err := io.ReadAll(io.LimitReader(fr, wsMaxInflate))
	if len(out) > 0 && (err == nil || errors.Is(err, io.ErrUnexpectedEOF)) {
		return out, nil
	}
	if err == nil || errors.Is(err, io.ErrUnexpectedEOF) {
		return out, nil
	}
	return nil, err
}

// wsInflateWindowSize 是 RFC 1951 / RFC 7692 最大 LZ77 滑动窗口（32 KiB）。
const wsInflateWindowSize = 32 * 1024

// wsInflateContext 维护单个方向的 permessage-deflate 解压状态。
//
//   - noContextTakeover == true：每条消息独立解压（不保留滑窗）；
//   - noContextTakeover == false：保留最近 32 KiB 明文作为下一条消息的 LZ77 字典，
//     从而完整解开启用 context takeover 的连续压缩消息流。
type wsInflateContext struct {
	noContextTakeover bool
	dict              []byte
}

func (c *wsInflateContext) inflate(payload []byte) ([]byte, error) {
	if c == nil || c.noContextTakeover {
		return wsInflateWithDict(payload, nil)
	}
	out, err := wsInflateWithDict(payload, c.dict)
	if err != nil {
		return nil, err
	}
	// 更新 32 KiB LZ77 滑动窗口字典
	if len(out) >= wsInflateWindowSize {
		c.dict = append(c.dict[:0], out[len(out)-wsInflateWindowSize:]...)
	} else if len(out) > 0 {
		total := len(c.dict) + len(out)
		if total > wsInflateWindowSize {
			drop := total - wsInflateWindowSize
			copy(c.dict, c.dict[drop:])
			c.dict = c.dict[:len(c.dict)-drop]
		}
		c.dict = append(c.dict, out...)
	}
	return out, nil
}

// wsDeflate 压缩一条消息（permessage-deflate 载荷）。
//
// 不使用 context takeover。RFC 7692 允许这么做 —— 该参数是"可以"而非"必须"，
// 而解压方本来就必须按协商结果维护窗口，所以对方能正确解开。
//
// 这样做的收益：发送侧完全不需要维护跨消息状态，也就不可能在长连接上累积错位。
func wsDeflate(payload []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := flate.NewWriter(&buf, flate.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(payload); err != nil {
		return nil, err
	}
	if err := zw.Flush(); err != nil {
		return nil, err
	}
	// **不能 Close**：Close 会写 BFINAL=1 的收尾块，而 permessage-deflate
	// 要求以 sync flush 结尾（发送方把那 4 字节剥掉、接收方补回来）。
	out := buf.Bytes()
	if len(out) < 4 {
		return nil, errors.New("deflate 输出过短")
	}
	return out[:len(out)-4], nil
}
