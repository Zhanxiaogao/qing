package proxy

// WebSocket 消息级中继的测试。
//
// 这组测试的重点不是"新功能能用"，而是**证明老功能没被改坏** ——
// 本轮把 ws 的转发内核从「原样转发」换成了「解帧 → 聚合 → 可挂起 → 重编码」，
// 而 ws 是本来就能用的功能，一旦改动出错就是"用着用着掉线"这种最难查的故障。
//
// 因此这里刻意用**独立实现**的 rawFrame 造输入帧（不复用 wsEncodeFrame），
// 否则编解码互相掩盖错误就成了自证。

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

// rawFrame 独立实现的帧编码器（仅测试用）。故意不复用 wsEncodeFrame ——
// 编码与解码必须由两套代码互相验证，不然"自己解自己"永远是对的。
func rawFrame(opcode int, fin, rsv1 bool, payload []byte, masked bool) []byte {
	b0 := byte(opcode) & 0x0F
	if fin {
		b0 |= 0x80
	}
	if rsv1 {
		b0 |= 0x40
	}
	out := []byte{b0}
	n := len(payload)
	var lb byte
	switch {
	case n < 126:
		lb = byte(n)
	case n <= 0xFFFF:
		lb = 126
	default:
		lb = 127
	}
	if masked {
		lb |= 0x80
	}
	out = append(out, lb)
	switch lb & 0x7F {
	case 126:
		out = binary.BigEndian.AppendUint16(out, uint16(n))
	case 127:
		out = binary.BigEndian.AppendUint64(out, uint64(n))
	}
	if !masked {
		return append(out, payload...)
	}
	key := []byte{0x11, 0x22, 0x33, 0x44}
	out = append(out, key...)
	start := len(out)
	out = append(out, payload...)
	for i := range out[start:] {
		out[start+i] ^= key[i%4]
	}
	return out
}

func cat(parts ...[]byte) []byte {
	var b []byte
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

// ---------- 1. 帧编码：掩码方向与会话长度编码 ----------

func TestWS_EncodeMaskDirection(t *testing.T) {
	// RFC 6455 §5.1：客户端→服务端**必须**加掩码；服务端→客户端**必须**不加。
	// 搞反了对端会立刻以协议错误断开，是本文件最容易写错的一处。
	var buf bytes.Buffer
	wsEncodeFrame(&buf, wsOpText, true, false, []byte("hi"), true)
	if buf.Bytes()[1]&0x80 == 0 {
		t.Fatal("写往服务端的帧没有加掩码")
	}
	buf.Reset()
	wsEncodeFrame(&buf, wsOpText, true, false, []byte("hi"), false)
	if buf.Bytes()[1]&0x80 != 0 {
		t.Fatal("写往客户端的帧不该加掩码")
	}
}

func TestWS_EncodeLengthBoundaries(t *testing.T) {
	// 126 / 127 / 65535 / 65536 是 RFC 6455 长度编码的三个边界。
	// 同时校验 wsFrameLen 的预算与真实编码字节数一致（掩码未变长度时会用它）。
	for _, n := range []int{0, 1, 125, 126, 127, 65535, 65536, 70000} {
		payload := bytes.Repeat([]byte{'x'}, n)
		for _, masked := range []bool{false, true} {
			var buf bytes.Buffer
			wsEncodeFrame(&buf, wsOpBinary, true, false, payload, masked)
			if buf.Len() != wsFrameLen(n, masked) {
				t.Fatalf("n=%d masked=%v 实编 %d 字节，wsFrameLen 预期 %d",
					n, masked, buf.Len(), wsFrameLen(n, masked))
			}
			fr, _, err := wsReadFrameRaw(bytes.NewReader(buf.Bytes()))
			if err != nil {
				t.Fatalf("n=%d masked=%v 解析失败：%v", n, masked, err)
			}
			if !bytes.Equal(fr.Payload, payload) || fr.Opcode != wsOpBinary || !fr.Fin {
				t.Fatalf("n=%d masked=%v 编解码往返不一致", n, masked)
			}
		}
	}
}

func decodeFrameLens(t *testing.T, raw []byte) (lens []int, payloads [][]byte) {
	t.Helper()
	r := bytes.NewReader(raw)
	for r.Len() > 0 {
		fr, _, err := wsReadFrameRaw(r)
		if err != nil {
			t.Fatalf("解析帧失败：%v", err)
		}
		lens = append(lens, len(fr.Payload))
		payloads = append(payloads, fr.Payload)
	}
	return
}

func TestWS_FragmentizerKeepsOriginalChunking(t *testing.T) {
	// 见 SPEC/ref §3
	var buf bytes.Buffer
	(&wsFragmentizer{lens: []int{3, 4}}).emit(&buf, wsOpText, []byte("1234567"), false)
	lens, ps := decodeFrameLens(t, buf.Bytes())
	if len(lens) != 2 || lens[0] != 3 || lens[1] != 4 {
		t.Fatalf("分片尺寸没沿用原始值，得到 %v", lens)
	}
	if string(ps[0]) != "123" || string(ps[1]) != "4567" {
		t.Fatalf("分片内容不对：%q / %q", ps[0], ps[1])
	}
	// 第二片必须是 CONTINUATION，且带 fin
	r := bytes.NewReader(buf.Bytes())
	fr1, _, _ := wsReadFrameRaw(r)
	fr2, _, _ := wsReadFrameRaw(r)
	if fr1.Opcode != wsOpText || fr1.Fin {
		t.Fatalf("首片应为 text 且 fin=false，得到 opcode=%d fin=%v", fr1.Opcode, fr1.Fin)
	}
	if fr2.Opcode != wsOpContinuation || !fr2.Fin {
		t.Fatalf("末片应为 continuation 且 fin=true，得到 opcode=%d fin=%v", fr2.Opcode, fr2.Fin)
	}
}

func TestWS_FragmentizerRechunksWhenLengthChanged(t *testing.T) {
	// 长度变了 → 按 wsFragmentSize(4000) 重切
	var buf bytes.Buffer
	(&wsFragmentizer{lens: []int{3, 4}}).emit(&buf, wsOpBinary, bytes.Repeat([]byte{'a'}, 9000), false)
	lens, _ := decodeFrameLens(t, buf.Bytes())
	want := []int{4000, 4000, 1000}
	if len(lens) != 3 || lens[0] != want[0] || lens[1] != want[1] || lens[2] != want[2] {
		t.Fatalf("重切结果 %v，期望 %v", lens, want)
	}
}

func TestWS_FragmentizerEmptyMessageStillSendsFrame(t *testing.T) {
	// 空消息也必须发一个 fin=true 的帧，否则对端会一直等这条消息的结束片。
	var buf bytes.Buffer
	(&wsFragmentizer{}).emit(&buf, wsOpText, nil, false)
	lens, _ := decodeFrameLens(t, buf.Bytes())
	if len(lens) != 1 || lens[0] != 0 {
		t.Fatalf("空消息应产出 1 个空帧，得到 %v", lens)
	}
}

// ---------- 3. permessage-deflate ----------

func TestWS_DeflateRoundTrip(t *testing.T) {
	for _, s := range []string{"", "hello", "中文正文", strings.Repeat("abc", 5000)} {
		z, err := wsDeflate([]byte(s))
		if err != nil {
			t.Fatalf("压缩 %q 失败：%v", s, err)
		}
		got, err := wsInflate(z)
		if err != nil {
			t.Fatalf("解压 %q 失败：%v", s, err)
		}
		if string(got) != s {
			t.Fatalf("往返不一致：%q → %q", s, string(got))
		}
	}
}

func TestWS_ParseDeflate(t *testing.T) {
	p := parseWSDeflate("permessage-deflate; server_no_context_takeover; client_no_context_takeover")
	if !p.Enabled || !p.NoCtxFromServer || !p.NoCtxFromClient {
		t.Fatalf("解析 no_context_takeover 失败：%+v", p)
	}
	p = parseWSDeflate("permessage-deflate; client_max_window_bits")
	if !p.Enabled || p.NoCtxFromServer || p.NoCtxFromClient {
		t.Fatalf("没有 no_context_takeover 时不该置位：%+v", p)
	}
	if parseWSDeflate("").Enabled {
		t.Fatal("空头不该判定为启用压缩")
	}
	if parseWSDeflate("x-webkit-deflate-frame").Enabled {
		t.Fatal("只认 permessage-deflate，其它扩展必须忽略")
	}
}

// ---------- 4. 中继：未介入的流量必须字节级零改动（本轮最重要的不变量） ----------

func TestWS_UntouchedTrafficIsByteIdentical(t *testing.T) {
	in := cat(
		rawFrame(wsOpText, true, false, []byte("hello"), true),      // 客户端 text（带掩码）
		rawFrame(wsOpBinary, false, false, []byte{1, 2, 3}, true),   // 分片首片
		rawFrame(wsOpContinuation, true, false, []byte{4, 5}, true), // 分片末片
		rawFrame(wsOpPing, true, false, []byte("p"), true),          // 控制帧
		rawFrame(wsOpText, true, false, []byte("世界"), true),
	)
	var out bytes.Buffer
	sess := newWSSession()
	(&wsRelay{sess: sess, dir: "up", maskOut: true, dst: &wsSink{w: &out}}).
		run(bytes.NewReader(in))

	if !bytes.Equal(out.Bytes(), in) {
		t.Fatalf("未介入的流量被改动了 —— 这会让'只是路过'的连接行为发生变化\n in(%d)=%v\nout(%d)=%v",
			len(in), in, out.Len(), out.Bytes())
	}
	msgs, _, _, _ := sess.snapshot(0)
	if len(msgs) != 4 { // text + 分片合并成 1 条 binary + ping + text = 4
		t.Fatalf("消息条数应为 4（分片要合并），得到 %d", len(msgs))
	}
	if msgs[1].Kind != "binary" || msgs[1].Size != 5 {
		t.Fatalf("分片未正确合并：kind=%s size=%d", msgs[1].Kind, msgs[1].Size)
	}
}

// ---------- 5. 挂起：改写 / 丢弃 ----------

func waitHoldID(t *testing.T, sess *wsSession) int {
	t.Helper()
	for i := 0; i < 300; i++ {
		sess.mu.Lock()
		for id := range sess.holds {
			sess.mu.Unlock()
			return id
		}
		sess.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等了 1.5s 也没出现挂起项")
	return 0
}

func setTestHold(sess *wsSession, up, down bool) {
	sess.mu.Lock()
	sess.holdOn, sess.holdUp, sess.holdDown = true, up, down
	sess.holdTimeout = 3 * time.Second
	sess.mu.Unlock()
}

func TestWS_HoldModifyRewriteInFlight(t *testing.T) {
	in := rawFrame(wsOpText, true, false, []byte("before"), true)
	var out bytes.Buffer
	sink := &wsSink{w: &out}
	sess := newWSSession()
	setTestHold(sess, true, false)

	done := make(chan struct{})
	go func() {
		defer close(done)
		(&wsRelay{sess: sess, dir: "up", maskOut: true, dst: sink}).run(bytes.NewReader(in))
	}()

	id := waitHoldID(t, sess)
	if !sess.resolveHold(id, wsHoldAction{Modify: true, Content: []byte("after-rewritten"), Opcode: wsOpText}) {
		t.Fatal("投递改写动作失败")
	}
	<-done

	fr, _, err := wsReadFrameRaw(bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatalf("改写后的帧解析失败：%v（说明重编码写坏了）", err)
	}
	if string(fr.Payload) != "after-rewritten" {
		t.Fatalf("对端收到的正文是 %q，期望 after-rewritten", fr.Payload)
	}
	if out.Bytes()[1]&0x80 == 0 {
		t.Fatal("改写后往服务端发，帧必须仍然带掩码")
	}
	msgs, _, _, _ := sess.snapshot(0)
	if len(msgs) != 1 || msgs[0].Text != "after-rewritten" {
		t.Fatalf("记录里的正文没跟着更新：%+v", msgs)
	}
}

func TestWS_HoldDropDoesNotForward(t *testing.T) {
	in := rawFrame(wsOpText, true, false, []byte("drop-me"), true)
	var out bytes.Buffer
	sess := newWSSession()
	setTestHold(sess, true, false)

	done := make(chan struct{})
	go func() {
		defer close(done)
		(&wsRelay{sess: sess, dir: "up", maskOut: true, dst: &wsSink{w: &out}}).run(bytes.NewReader(in))
	}()
	id := waitHoldID(t, sess)
	sess.resolveHold(id, wsHoldAction{Drop: true})
	<-done

	if out.Len() != 0 {
		t.Fatalf("被丢弃的消息不该转发出去，实际写了 %d 字节", out.Len())
	}
	msgs, _, _, _ := sess.snapshot(0)
	if len(msgs) != 1 || !msgs[0].Dropped {
		t.Fatalf("被丢弃的消息必须留下 dropped 标记，得到 %+v", msgs)
	}
}

func TestWS_HoldAllowKeepsBytesIntact(t *testing.T) {
	// 放行且未改动 → 原样转发（不能因为走了一趟挂起就重新编码）
	in := rawFrame(wsOpText, true, false, []byte("pass"), true)
	var out bytes.Buffer
	sess := newWSSession()
	setTestHold(sess, true, false)

	done := make(chan struct{})
	go func() {
		defer close(done)
		(&wsRelay{sess: sess, dir: "up", maskOut: true, dst: &wsSink{w: &out}}).run(bytes.NewReader(in))
	}()
	id := waitHoldID(t, sess)
	sess.resolveHold(id, wsHoldAction{})
	<-done

	if !bytes.Equal(out.Bytes(), in) {
		t.Fatalf("放行未改动时字节必须一致\n in=%v\nout=%v", in, out.Bytes())
	}
}

// ---------- 6. 主动发送（= WebSocketMessageInjected） ----------

func TestWS_SendInjected(t *testing.T) {
	var up, down bytes.Buffer
	sess := newWSSession()
	sess.setSinks(&wsSink{w: &up}, &wsSink{w: &down})
	f := &Flow{WS: sess}

	if _, err := f.SendWS(WSSendCmd{Dir: "up", Kind: "text", Text: "to-server"}); err != nil {
		t.Fatalf("往服务端发送失败：%v", err)
	}
	if _, err := f.SendWS(WSSendCmd{Dir: "down", Kind: "text", Text: "to-client"}); err != nil {
		t.Fatalf("往客户端发送失败：%v", err)
	}

	if up.Len() == 0 || up.Bytes()[1]&0x80 == 0 {
		t.Fatal("发往服务端的注入帧必须加掩码（冒充客户端）")
	}
	if down.Len() == 0 || down.Bytes()[1]&0x80 != 0 {
		t.Fatal("发往客户端的注入帧必须不加掩码（冒充服务端）")
	}
	fr, _, err := wsReadFrameRaw(bytes.NewReader(up.Bytes()))
	if err != nil || string(fr.Payload) != "to-server" {
		t.Fatalf("注入帧解回来不对：err=%v payload=%q", err, fr.Payload)
	}
	msgs, _, _, _ := sess.snapshot(0)
	if len(msgs) != 2 || !msgs[0].Injected || !msgs[1].Injected {
		t.Fatalf("注入的消息必须带 injected 标记：%+v", msgs)
	}
	// 方向非法 / 连接已关闭时要明确报错，而不是静默丢弃
	if _, err := f.SendWS(WSSendCmd{Dir: "sideways", Kind: "text", Text: "x"}); err == nil {
		t.Fatal("非法方向应当报错")
	}
	sess.setOpen(false)
	if _, err := f.SendWS(WSSendCmd{Dir: "up", Kind: "text", Text: "x"}); err == nil {
		t.Fatal("连接已关闭时应当报错")
	}
}

// ---------- 7. permessage-deflate：能解就上明文，解不开就原样转发 ----------

func TestWS_DeflateDecodedButForwardedRaw(t *testing.T) {
	body := strings.Repeat("压缩正文", 50)
	z, err := wsDeflate([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	in := rawFrame(wsOpText, true, true, z, true) // RSV1=1：压缩消息
	var out bytes.Buffer
	sess := newWSSession()
	(&wsRelay{sess: sess, dir: "up", maskOut: true, dst: &wsSink{w: &out}, zipped: true}).
		run(bytes.NewReader(in))

	msgs, _, _, _ := sess.snapshot(0)
	if len(msgs) != 1 || msgs[0].Text != body {
		t.Fatalf("压缩消息没有被解出明文（界面会显示乱码）")
	}
	if !msgs[0].Zipped || !msgs[0].Editable {
		t.Fatalf("压缩消息应标记 zipped 且可编辑：%+v", msgs[0])
	}
	// 未介入 → 仍然原样转发压缩帧（不解开重编码，省流量也保字节一致）
	if !bytes.Equal(out.Bytes(), in) {
		t.Fatal("未介入的压缩消息被重编码了")
	}
}

func TestWS_UndecodableDeflateFallsBackToRaw(t *testing.T) {
	// 载荷不是合法的 deflate 流（模拟"压缩窗口跨消息延续、无法独立解压"）。
	in := rawFrame(wsOpText, true, true, []byte{0x07, 0x00, 0x00, 0x00, 0x00}, true)
	var out bytes.Buffer
	sess := newWSSession()
	(&wsRelay{sess: sess, dir: "up", maskOut: true, dst: &wsSink{w: &out}, zipped: true}).
		run(bytes.NewReader(in))

	if !bytes.Equal(out.Bytes(), in) {
		t.Fatal("解不开时必须原样转发（绝不能猜一个可能错的解压结果出来）")
	}
	msgs, _, _, _ := sess.snapshot(0)
	if len(msgs) != 1 || !msgs[0].Opaque || msgs[0].Editable {
		t.Fatalf("解不开的压缩消息必须标 opaque 且不可编辑：%+v", msgs[0])
	}
	sess.mu.Lock()
	op := sess.opaqueUp
	sess.mu.Unlock()
	if !op {
		t.Fatal("该方向应被标记为 opaque，之后不再尝试解压")
	}
}

// ---------- 8. 正常关闭不应留下「解析已停止」提示 ----------

func TestWS_CleanEOFDoesNotReportParseStopped(t *testing.T) {
	// 既有瑕疵：对端正常关闭时读到的也是 io.EOF，原实现把它和「帧格式坏了」
	// 一起记成"解析已停止"，于是**每条正常结束的 ws 会话都会挂一条黄条**。
	in := rawFrame(wsOpClose, true, false, []byte{0x03, 0xe8}, true)
	sess := newWSSession()
	(&wsRelay{sess: sess, dir: "up", maskOut: true, dst: &wsSink{w: &bytes.Buffer{}}}).
		run(bytes.NewReader(in))

	if sess.parseStopped() {
		t.Fatal("干净 EOF 不该被记成「帧解析已停止」")
	}
	if sess.open {
		t.Fatal("读端结束后会话应标记为已关闭")
	}
}
