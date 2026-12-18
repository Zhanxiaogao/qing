package proxy

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// wsFrame 一帧的解析结果。
type wsFrame struct {
	Raw     []byte // 原始帧字节（含头与掩码，转发用这份）
	Opcode  int
	Payload []byte // 解掩码后的正文（展示用）
	Fin     bool
	// Rsv1 加：permessage-deflate 用它对首个分片标注「这条消息是压缩的」。
	// 不解析它就没法判断载荷该不该先解压 —— 压缩帧直接重编码出去必然解错。
	Rsv1 bool
	// Stream/StreamLen/MaskKey：超大帧的**流式形态**——
	// payload 不整读进内存，Raw 只含头+扩展长度+掩码字节；调用方用
	// streamFramePayload 分块读取（边转发边采集）。
	Stream    bool
	StreamLen int64
	MaskKey   []byte
}

// wsReadFrameRaw 读一帧：返回原始帧字节（转发用）+ 解析结果（正文已解掩码）。
//
// T7：第二个返回值 consumed 是**本次已经从流里读走的字节** —— 即使解析失败也要返回。
// 调用方必须把这些字节原样转发出去，否则它们就永久丢了、后续流必然错位。
// 这是「抓不到也不能把连接弄断」这条原则的落地方式。
func wsReadFrameRaw(r io.Reader) (frame *wsFrame, consumed []byte, err error) {
	var got []byte
	fail := func(e error) (*wsFrame, []byte, error) { return nil, got, e }

	hdr := make([]byte, 2)
	if _, e := io.ReadFull(r, hdr); e != nil {
		return fail(e)
	}
	got = append(got, hdr...)
	fin := hdr[0]&0x80 != 0
	opcode := int(hdr[0] & 0x0F)
	masked := hdr[1]&0x80 != 0
	length := int64(hdr[1] & 0x7F)
	extLen := 0
	switch length {
	case 126:
		extLen = 2
	case 127:
		extLen = 8
	}
	var ext []byte
	if extLen > 0 {
		ext = make([]byte, extLen)
		if _, e := io.ReadFull(r, ext); e != nil {
			return fail(e)
		}
		got = append(got, ext...)
		if extLen == 2 {
			length = int64(binary.BigEndian.Uint16(ext))
		} else {
			length = int64(binary.BigEndian.Uint64(ext))
		}
	}
	var maskKey []byte
	if masked {
		maskKey = make([]byte, 4)
		if _, e := io.ReadFull(r, maskKey); e != nil {
			return fail(e)
		}
		got = append(got, maskKey...)
	}
	if length > wsMemFrameMax {
		// 超大帧：**不整读** payload —— 交回头字节（含掩码），
		// 由调用方走流式分支（边读边转发、正文旁路进消息日志）。
		// 旧行为是「解析下线」（此后整个会话不再记录消息），比截断更糟，已取消。
		return &wsFrame{
			Raw: got, Opcode: opcode, Fin: fin, Rsv1: hdr[0]&0x40 != 0,
			Stream: true, StreamLen: length, MaskKey: maskKey,
		}, got, nil
	}
	payload := make([]byte, length)
	if n, e := io.ReadFull(r, payload); e != nil {
		got = append(got, payload[:n]...) // 已读到的部分同样要交回
		return fail(e)
	}
	// 组装原始帧（转发用）：头 + 扩展长度 + 掩码 + **未解掩码**的正文
	raw := make([]byte, 0, 2+extLen+len(maskKey)+len(payload))
	raw = append(raw, hdr...)
	raw = append(raw, ext...)
	raw = append(raw, maskKey...)
	raw = append(raw, payload...)
	// 解掩码副本（展示用）
	if masked {
		for i := range payload {
			payload[i] ^= maskKey[i%4]
		}
	}
	return &wsFrame{Raw: raw, Opcode: opcode, Payload: payload, Fin: fin, Rsv1: hdr[0]&0x40 != 0}, nil, nil
}

// wsMessageKind opcode → 展示分类
func wsMessageKind(op int) string {
	switch op {
	case wsOpText:
		return "text"
	case wsOpBinary:
		return "binary"
	case wsOpPing:
		return "ping"
	case wsOpPong:
		return "pong"
	case wsOpClose:
		return "close"
	default:
		return "fragment"
	}
}

// wsRelay 单方向中继。
//
// 与旧版 wsPump 的根本区别：旧版是「读一帧 → 原样写一帧」，**永远改不了消息**
// 先把分片聚合成「消息」，只有在消息这一层才有「挂起 / 改写 / 丢弃」可言，
//
// 两条贯穿始终的底线：
// 1. **未介入的流量零改动**：没被挂起、也没被改的消息，转发的是收到时的原始帧字节，
// 不做任何重编码（连 permessage-deflate 的压缩帧也不解开）。对抓包工具来说，
// 让"只是路过"的流量在字节层面完全一致，比省一点实现复杂度重要得多。
// 2. **解析/解压出问题就退回原样转发**（沿用 T7）：绝不因为自己的解析问题把用户的连接弄断。
type wsRelay struct {
	sess    *wsSession
	dir     string // "up"（客户端→服务器）| "down"
	maskOut bool   // 写往对端是否加掩码：up 方向**必须**加（RFC 6455 §5.1）
	dst     *wsSink
	bytes   func(int64)

	// zipped 本方向协商了 permessage-deflate（接收侧需要尝试解压）。
	zipped bool
	// ctxTakeover 本方向启用了上下文延续（未协商 *_no_context_takeover）。
	// 为 true 时通过 inflCtx 滑窗字典完整解压展示，但禁止改写/丢弃压缩消息，
	// 避免破坏原发送方与接收方之间的 LZ77 上下文同步。
	ctxTakeover bool
	inflCtx     *wsInflateContext
	// opaque 本方向试过解压但失败 → 之后一律原样转发，不再尝试。
	opaque bool
}

func (r *wsRelay) count(n int) {
	if r.bytes != nil && n > 0 {
		r.bytes(int64(n))
	}
}

func (r *wsRelay) writeRaw(b []byte) error {
	if r.dst == nil {
		return nil
	}
	if _, err := r.dst.Write(b); err != nil {
		return err
	}
	r.count(len(b))
	return nil
}

func (r *wsRelay) writeRawFrames(frames [][]byte) error {
	for _, f := range frames {
		if err := r.writeRaw(f); err != nil {
			return err
		}
	}
	return nil
}

// send 把一个已经编码好的字节块直接写出去（挂起放行 / 界面注入共用）。
func (r *wsRelay) send(buf []byte) error { return r.writeRaw(buf) }

func (r *wsRelay) run(src io.Reader) {
	var (
		content   []byte
		rawFrames [][]byte
		lens      []int
		msgOp     = wsOpText
		msgRsv1   bool
		// streamed：本消息已进入流式模式（帧超大 / 聚合超阈值）——
		// 帧边读边转发、正文旁路进消息日志；挂起/改写不再适用（如实标不可编辑）。
		streamed bool
		st       wsStreamState
	)
	reset := func() {
		content = content[:0]
		rawFrames = rawFrames[:0]
		lens = lens[:0]
		msgOp = wsOpText
		msgRsv1 = false
		streamed = false
		st = wsStreamState{}
	}
	abort := func() {
		if r.sess != nil {
			r.sess.setOpen(false)
		}
	}

	for {
		fr, consumed, err := wsReadFrameRaw(src)
		if err != nil {
			// T7：解析不了（超大帧 / 帧格式异常 / 对端根本不是 ws）时**绝不能掐断连接**。
			// 抓包工具的第一原则是「抓不到也不能把人家网断了」：把已经读走的字节
			// 原样补发，然后退化为纯字节透传，连接继续可用。
			// 原实现直接 return → 下游 clientW 不再有人写、调用方随即关闭连接，
			// 表现为「ws 用着用着突然掉线」（大二进制帧场景尤其容易命中）。
			if len(consumed) > 0 && r.dst != nil {
				if _, werr := r.dst.Write(consumed); werr != nil {
					abort()
					return
				}
				r.count(len(consumed))
			}
			if r.dst != nil {
				_, _ = io.Copy(r.dst, src)
			}
			if r.sess != nil {
				r.sess.setOpen(false)
				// B6：留下「为什么不再记录消息」的痕迹。只 setOpen(false) 的话，
				// 界面上表现为「消息突然不涨了」，无法区分「连接断了」与「只是不再记录」。
				//
				// ⚠️ （A17）顺带修掉一个既有瑕疵：**对端正常关闭时读到的也是 io.EOF**，
				// 原实现把它和「帧格式坏了」一起记成"解析已停止"，于是**每条正常结束的 ws
				// 会话都会挂一条本不该有的黄条提示**。干净结束不算降级，这里按 EOF 区分开。
				if !errors.Is(err, io.EOF) {
					r.sess.noteParseStopped()
				}
			}
			return
		}

		// 直接原样转发（只打一条日志）。我们照做 —— 控制帧没有"正文"可改，
		if fr.Opcode >= wsOpClose {
			if err := r.writeRaw(fr.Raw); err != nil {
				abort()
				return
			}
			if r.sess != nil {
				r.sess.add(wsMessage{
					Dir: r.dir, Kind: wsMessageKind(fr.Opcode), Opcode: fr.Opcode,
					Size: len(fr.Payload), Ts: time.Now().UnixMilli(),
				}, fr.Payload)
			}
			continue
		}

		// 数据帧：按「消息」聚合（RFC 6455 §5.4：分片的语义只在合并之后）
		if fr.Opcode != wsOpContinuation {
			content = content[:0]
			rawFrames = rawFrames[:0]
			lens = lens[:0]
			msgOp = fr.Opcode
			msgRsv1 = fr.Rsv1
			streamed = false
			st = wsStreamState{}
		}

		// —— 流式分支——
		// 触发条件：本帧超大（payload 不整读），或本消息聚合已超阈值。
		// 行为：已攒的 rawFrames 先冲出去（保持字节顺序），随后帧边读边转发、
		// 正文旁路进消息日志；挂起/改写对该消息不再适用（消息如实标不可编辑）。
		if fr.Stream || streamed {
			if !streamed {
				if err := r.writeRawFrames(rawFrames); err != nil {
					abort()
					return
				}
				rawFrames = rawFrames[:0]
				streamed = true
				// 把已聚合的小帧正文先落进日志（预览取前 wsPreviewMax 字节）
				st.capture(r.sess, content)
			}
			if fr.Stream {
				if err := r.streamFramePayload(fr, src, &st); err != nil {
					// 读/转发中途失败：连接按原样收摊（同 run 头部错误路径的原则）
					abort()
					return
				}
			} else {
				// 消息已切流式但本帧是小帧（已在内存里）：照常转发 + 采集
				if err := r.writeRaw(fr.Raw); err != nil {
					abort()
					return
				}
				st.capture(r.sess, fr.Payload)
			}
			if !fr.Fin {
				continue
			}
			// ———— 流式消息收尾：记录（正文在日志里）————
			if r.sess != nil {
				seq := r.sess.add(wsMessage{
					Dir: r.dir, Kind: wsMessageKind(msgOp), Opcode: msgOp,
					Size: int(st.total), Ts: time.Now().UnixMilli(),
					// 流式消息不整读载荷 ⇒ 压缩体不再尝试解压（与「解不开」同语义，
					// 标 Opaque；原始压缩字节完整保留在日志里）
					Opaque: msgRsv1, Editable: false, Streamed: true,
				}, nil)
				// 用日志引用覆盖 add 的预览判定（正文已在流式过程中落盘）
				r.sess.setStreamedBody(seq, st)
			}
			reset()
			continue
		}
		if fr.Opcode == wsOpContinuation {
			content = append(content, fr.Payload...)
		} else {
			content = append(content[:0], fr.Payload...)
		}
		rawFrames = append(rawFrames, fr.Raw)
		lens = append(lens, len(fr.Payload))
		// 聚合超阈值且消息还没结束 ⇒ 切流式（已聚合部分落盘、rawFrames 冲出）；
		// 恰在本帧 FIN 的不切 —— 内存里已有完整消息，走下面的常规收尾。
		if !fr.Fin && int64(len(content)) > wsMsgMemMax {
			streamed = true
			if err := r.writeRawFrames(rawFrames); err != nil {
				abort()
				return
			}
			rawFrames = rawFrames[:0]
			st.capture(r.sess, content)
		}
		if !fr.Fin {
			continue
		}

		// ———— 一条完整消息 ————
		plain := content
		canEdit := true
		zippedOK := false
		opaqueMsg := false
		if msgRsv1 {
			switch {
			case !r.zipped:
				// 置了 RSV1 但握手根本没协商压缩扩展 —— 协议异常。
				// 我们不解释它，原样转发（绝不猜一个可能错的解压结果出来）。
				canEdit = false
				opaqueMsg = true
			case r.opaque:
				canEdit = false
				opaqueMsg = true
			default:
				if r.inflCtx == nil {
					r.inflCtx = &wsInflateContext{noContextTakeover: !r.ctxTakeover}
				}
				out, derr := r.inflCtx.inflate(content)
				if derr == nil {
					plain = out
					zippedOK = true
					// 上下文延续（context takeover）模式下可完整解压展示，但禁止改写/丢弃，
					// 防止破坏后续消息共享的 LZ77 窗口导致对端解帧断连。
					if r.ctxTakeover {
						canEdit = false
					}
				} else {
					// 解不开：本方向之后一律原样转发，并把原因如实带到界面上。
					r.opaque = true
					canEdit = false
					opaqueMsg = true
					if r.sess != nil {
						r.sess.markOpaque(r.dir)
					}
				}
			}
		}

		seq := -1
		if r.sess != nil {
			// 正文形态：解得开记明文（plain），解不开记原始压缩字节（content）；
			// 超过预览长度的部分完整进消息日志（add → fillBodyLocked），不再截断
			// —— 去截断（原 keepWSText 只留前 1MiB）。
			body := plain
			size := len(plain)
			if opaqueMsg {
				// 解不开时正文保留**原始压缩字节**，长度也必须按压缩字节算，
				// 否则界面上的"大小"与正文对不上，反而更像 bug。
				body = content
				size = len(content)
			}
			seq = r.sess.add(wsMessage{
				Dir: r.dir, Kind: wsMessageKind(msgOp), Opcode: msgOp,
				Size: size, Ts: time.Now().UnixMilli(),
				Zipped: zippedOK, Opaque: opaqueMsg, Editable: canEdit,
			}, body)
		}

		var act wsHoldAction
		if canEdit && r.sess != nil && r.sess.wantHold(r.dir, plain) {
			h := &wsHeld{
				Seq: seq,
				Dir: r.dir, Opcode: msgOp, Kind: wsMessageKind(msgOp),
				Size: len(plain), Content: plain,
				lens: append([]int(nil), lens...), rawFrames: rawFrames,
				secret: make(chan wsHoldAction, 1),
			}
			r.sess.registerHold(h)
			r.sess.markHeld(seq, true)
			holdTimer := time.NewTimer(r.sess.holdTimeoutOf())
			select {
			case act = <-h.secret:
			case <-holdTimer.C:
				// 超时自动放行，避免单帧挂起永久阻塞整条长连接。
			}
			if !holdTimer.Stop() {
				select {
				case <-holdTimer.C:
				default:
				}
			}
			r.sess.unregisterHold(h.ID)
			r.sess.markHeld(seq, false)
		}

		switch {
		case act.Drop:
			// 否则用户会以为工具把消息吞了。
			if r.sess != nil {
				r.sess.markDropped(seq)
			}
		case act.Modify:
			op := msgOp
			if act.Opcode == wsOpText || act.Opcode == wsOpBinary {
				op = act.Opcode
			}
			var buf bytes.Buffer
			(&wsFragmentizer{}).emit(&buf, op, act.Content, r.maskOut)
			if err := r.send(buf.Bytes()); err != nil {
				abort()
				return
			}
			if r.sess != nil {
				r.sess.updateMessageBody(seq, op, act.Content)
			}
		default:
			// 放行且**未改动**（含超时）：原样转发收到的帧字节。
			// 刻意不重新编码 —— 见类型注释里的"未介入的流量零改动"。
			if err := r.writeRawFrames(rawFrames); err != nil {
				abort()
				return
			}
		}
		reset()
	}
}

// wsPreview 返回正文的预览文本（前 wsPreviewMax 字节）。完整正文走消息日志按需拉取。
func wsPreview(b []byte) string {
	if len(b) > wsPreviewMax {
		return string(b[:wsPreviewMax])
	}
	return string(b)
}

// wsStreamState 流式消息的采集状态：预览留内存、正文整体进消息日志（liveFile）。
type wsStreamState struct {
	preview []byte
	logOff  int64 // 日志起始偏移（logLen>0 时有效）
	logLen  int64 // 已落进日志的字节数
	total   int64 // 采集到的总字节数
}

// capture 采集一段正文：预览只留前 wsPreviewMax 字节，正文整体追加进消息日志。
func (st *wsStreamState) capture(s *wsSession, p []byte) {
	if st == nil || len(p) == 0 {
		return
	}
	st.total += int64(len(p))
	if len(st.preview) < wsPreviewMax {
		room := wsPreviewMax - len(st.preview)
		if room > len(p) {
			room = len(p)
		}
		st.preview = append(st.preview, p[:room]...)
	}
	var log *liveFile
	if s != nil {
		s.mu.Lock()
		log = s.log
		s.mu.Unlock()
	}
	off, n := log.Append(p)
	if n > 0 && st.logLen == 0 {
		st.logOff = off
	}
	st.logLen += int64(n)
}

// setStreamedBody 流式消息收尾：把日志引用与预览写进记录（add 之后调用）。
func (s *wsSession) setStreamedBody(seq int, st wsStreamState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.findLocked(seq)
	if m == nil {
		return
	}
	m.Text = string(st.preview)
	if (m.Kind == "binary" || m.Opaque) && len(st.preview) > 0 {
		m.RawB64 = base64.StdEncoding.EncodeToString(st.preview)
	} else {
		m.RawB64 = ""
	}
	m.Trunc = st.total > int64(len(st.preview))
	if st.logLen > 0 {
		m.FileOff, m.FileLen = st.logOff, st.logLen
	}
}

// streamFramePayload 流式处理一个超大帧：payload 不整读 —— 分块读出，
// ① 原样转发（先回头字节，再逐块转发掩码字节，逐字节不动）② 解掩码后旁路采集
// （预览 + 消息日志）。掩码按**帧内偏移**续位（RFC 6455：mask key 每帧独立、从 0 起算；
// 用消息级偏移会在分片场景解出乱码 —— 复核抓到的真 bug）。
func (r *wsRelay) streamFramePayload(fr *wsFrame, src io.Reader, st *wsStreamState) error {
	if err := r.writeRaw(fr.Raw); err != nil {
		return err
	}
	remain := fr.StreamLen
	var frameOff int64
	buf := make([]byte, 256*1024)
	for remain > 0 {
		n := len(buf)
		if int64(n) > remain {
			n = int(remain)
		}
		nn, err := io.ReadFull(src, buf[:n])
		if nn > 0 {
			chunk := buf[:nn]
			// 先转发原始（掩码）字节，再就地解掩码用于采集 —— Write 拷走的是
			// 当前字节内容，就地改写 buf 不影响已转发出去的字节。
			if werr := r.writeRaw(chunk); werr != nil {
				return werr
			}
			if fr.MaskKey != nil {
				for i := range chunk {
					chunk[i] ^= fr.MaskKey[(frameOff+int64(i))&3]
				}
			}
			frameOff += int64(nn)
			st.capture(r.sess, chunk)
			remain -= int64(nn)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// wsAcceptKey 计算 Sec-WebSocket-Accept（RFC 6455 §4.2.2）。
// 服务器响应里一般有；取不到时自算兜底 —— 客户端会校验这个值，缺了握手就失败。
func wsAcceptKey(key string) string {
	h := sha1.New()
	h.Write([]byte(key))
	h.Write([]byte("258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// wsAutoFlush 给 *bufio.ReadWriter 包一层「写后即 Flush」。
// **这是本次修复的关键坑**：明文路径 Hijack 返回的客户端写端是 bufio.ReadWriter，
// 直接 Write 只进缓冲区 —— 101 头和所有下行帧都会憋住发不出去（实测症状：
// 服务器已回 101，客户端却永远收不到握手响应）。MITM 路径的写端是裸
// net.Conn 不受影响；这个包装对两者都安全。
type wsAutoFlush struct{ bw *bufio.ReadWriter }

func (a *wsAutoFlush) Write(p []byte) (int, error) {
	n, err := a.bw.Write(p)
	if ferr := a.bw.Flush(); err == nil && ferr != nil {
		err = ferr
	}
	return n, err
}

// relayWS 完成 101 升级后的双向中继 + 消息记录。
//
// clientW/clientR：客户端侧的写/读端。读端要传 **bufio.Reader** ——
// MITM 路径上 bufio 可能已把 ws 帧预读进缓冲区，直接用底层 conn 会丢帧。
// serverRW：Go Transport 对 101 响应提供的双向通道（resp.Body 断言而来）。
// extraHeaders：上游 101 的响应头，除本函数自行书写的几个之外**必须全部透传**（见下）。
//
// 顺序：先把 101 响应手写回客户端（Connection/Upgrade 是 Go 的受管头，
// resp.Header 里拿不全，这里按协议显式补齐），再标记会话上屏，然后双向泵。
// 下行结束（服务器侧关闭）后关掉 serverRW 以解除上行阻塞，等上行最多 2 秒收尾。
func (s *Server) relayWS(clientW io.Writer, clientR io.Reader, serverRW io.ReadWriter,
	f *Flow, sess *wsSession, start time.Time, statusText, accept string, extraHeaders http.Header, h2Mode ...bool) {

	isH2 := len(h2Mode) > 0 && h2Mode[0]
	// 0) 客户端写端若是 bufio（Hijack 路径），包自动 Flush（见 wsAutoFlush 说明）
	if bw, ok := clientW.(*bufio.ReadWriter); ok {
		clientW = &wsAutoFlush{bw}
	}

	// 1) 手写 101 响应回客户端（RFC 8441 的 h2 扩展 CONNECT 由调用方已经回过 200，跳过）
	//
	// 见 SPEC/ref §3
	// 原先只写了 Upgrade / Connection / Sec-WebSocket-Accept 三个，其余全丢，其中两个是致命的：
	// - `Sec-WebSocket-Extensions`：上游若协商了 permessage-deflate，客户端收不到这个头
	// 就**不会**启用压缩扩展，而服务器会按压缩发帧 → 客户端按明文解帧 →
	// 帧解析错乱、ws 立即断开（这是「wss 用一会儿就掉」的常见真因）；
	// - `Sec-WebSocket-Protocol`：要求子协议的客户端（如 chat / graphql-ws）
	// 拿不到回执会主动关闭连接。
	// 另外 Set-Cookie 这类业务头也不能丢。
	if !isH2 {
		var head bytes.Buffer
		if statusText == "" {
			statusText = "Switching Protocols"
		}
		fmt.Fprintf(&head, "HTTP/1.1 101 %s\r\n", statusText)
		head.WriteString("Upgrade: websocket\r\n")
		head.WriteString("Connection: Upgrade\r\n")
		if accept != "" {
			fmt.Fprintf(&head, "Sec-WebSocket-Accept: %s\r\n", accept)
		}
		for k, vs := range extraHeaders {
			if strings.EqualFold(k, "Upgrade") || strings.EqualFold(k, "Connection") ||
				strings.EqualFold(k, "Sec-WebSocket-Accept") || strings.EqualFold(k, "Content-Length") ||
				strings.EqualFold(k, "Transfer-Encoding") {
				continue // 已由上面自行书写 / 101 不允许带正文 framing
			}
			for _, v := range vs {
				fmt.Fprintf(&head, "%s: %s\r\n", k, v)
			}
		}
		head.WriteString("\r\n")
		if _, err := clientW.Write(head.Bytes()); err != nil {
			f.Error = err.Error()
			f.RespEndMs = time.Now().UnixMilli()
			f.DurationMs = time.Since(start).Milliseconds()
			f.Pending = false
			f.WSClosed = true
			if c, ok := serverRW.(io.Closer); ok {
				_ = c.Close()
			}
			if sess != nil {
				sess.setOpen(false)
				sess.closeLog()
			}
			s.publish(cloneFlow(f))
			return
		}
	}

	// 2) 标记 + 上屏（101 状态先出现在列表里，消息随后增量拉取）
	f.IsWebSocket = true
	if f.RespStartMs == 0 {
		f.RespStartMs = time.Now().UnixMilli()
	}
	if len(f.RespHeaders) == 0 && extraHeaders != nil {
		f.RespHeaders = headersToSlice(extraHeaders)
	}
	if isH2 {
		// 线上状态是 200（RFC 8441 §5.1），但会话列表按 **101** 记：
		// 与 h1 的 WS 会话一致，用户按状态码 101 / 方法 GET 过滤两边都能命中。
		f.StatusCode = 101
		f.StatusText = "Switching Protocols (RFC 8441)"
		f.Protocol = "HTTP/2"
	} else {
		f.StatusCode = 101
		f.StatusText = statusText
		f.Protocol = "HTTP/1.1"
	}
	if f.RespHeadersSize == 0 && len(f.RespHeaders) > 0 {
		stLine := "HTTP/1.1 101 " + statusText
		if isH2 {
			stLine = "HTTP/2 200 OK"
		}
		f.RespHeadersSize = headersByteSize(f.RespHeaders, stLine)
	}
	// 传深拷贝进索引：后续收尾仍会在本函数内修改 f 的字节数/Pending/Notes，
	// 若直接把 f 指针交出去，并发 FlowByID（如定时保存）会与本函数产生数据竞争。
	s.publish(cloneFlow(f))

	// 3) 双向中继（字节数用原子计数，两侧并发累加）
	//
	// （A17）：写出口统一包一层 wsSink —— 除了这两个方向的中继，
	// 界面的「主动发送」也会往同一方向写，而 Hijack 路径上的客户端写端是
	// *bufio.ReadWriter（非并发安全），两边同时写会把帧字节交错成坏帧。
	toServer := &wsSink{w: serverRW}
	toClient := &wsSink{w: clientW}

	var upBytes, downBytes int64
	up := &wsRelay{sess: sess, dir: "up", maskOut: true, dst: toServer,
		bytes: func(n int64) { atomic.AddInt64(&upBytes, n) }}
	down := &wsRelay{sess: sess, dir: "down", maskOut: false, dst: toClient,
		bytes: func(n int64) { atomic.AddInt64(&downBytes, n) }}

	// 见 SPEC/ref §3
	// 见 proxy/layers/websocket.py 的 `flow.response.headers.get("Sec-WebSocket-Extensions")`）。
	// 没协商 / 解析不出 → 两条腿都只做原样转发，与旧行为完全一致。
	if sess != nil {
		dp := parseWSDeflate(extraHeaders.Get("Sec-WebSocket-Extensions"))
		sess.setDeflate(dp)
		sess.setSinks(toServer, toClient)
		up.zipped, down.zipped = dp.Enabled, dp.Enabled
		up.ctxTakeover = dp.Enabled && !dp.NoCtxFromClient
		down.ctxTakeover = dp.Enabled && !dp.NoCtxFromServer
		if dp.Enabled {
			up.inflCtx = &wsInflateContext{noContextTakeover: dp.NoCtxFromClient}
			down.inflCtx = &wsInflateContext{noContextTakeover: dp.NoCtxFromServer}
		}
	}

	upDone := make(chan struct{})
	go func() {
		defer close(upDone)
		up.run(clientR)
	}()
	// 上行结束（客户端断开/出错）→ **立即**关 serverRW 解除下行阻塞。
	// 否则下行中继要一直等服务器主动断（fasthttp 这类服务器会长时间挂着不关），
	// relayWS 收尾迟迟不执行 → 列表字节数/时长一直是 0。
	go func() {
		<-upDone
		if c, ok := serverRW.(io.Closer); ok {
			c.Close()
		}
	}()
	down.run(serverRW)

	// 4) 下行结束：关掉 serverRW 解除上行阻塞（粗暴但可靠；close 握手帧已尽力记录）
	if c, ok := serverRW.(io.Closer); ok {
		c.Close()
	}
	upWait := time.NewTimer(2 * time.Second)
	defer upWait.Stop()
	select {
	case <-upDone:
	case <-upWait.C:
	}

	// 5) 收尾：字节/时长回填，再 publish 一次刷新列表行
	ub, db := atomic.LoadInt64(&upBytes), atomic.LoadInt64(&downBytes)
	f.ReqSize = int(ub)
	f.RespSize = int(db)
	f.ReqBodySize = int(ub)
	f.RespBodySize = int(db)
	f.TotalSize = int(ub + db)
	f.RespEndMs = time.Now().UnixMilli()
	f.DurationMs = time.Since(start).Milliseconds()
	f.Pending = false
	f.WSClosed = true
	// 会话结束：关掉消息日志写句柄。登记项保留，全文仍可按需读取；
	// 不关的话 Windows 上删会话连文件都删不掉（打开中的文件）。
	if sess != nil {
		sess.closeLog()
	}
	// B6：两个泵都已结束，此处单线程读降级标记，安全地写进 Flow.Notes（界面据此提示）。
	if sess != nil && sess.parseStopped() {
		f.noteWSParseStopped()
	}
	s.publish(cloneFlow(f))
}
