package proxy

// WS 消息去截断的回归断言。
//
// 三条核心不变式：
// ① 单条消息正文不再截断 —— 超过预览（wsPreviewMax）的部分完整落进消息日志，
// 日志里的字节与发送的逐字节一致；
// ② 超大帧（> wsMemFrameMax）不再「解析下线」—— 流式转发、后续消息照常记录；
// ③ 流式转发的字节与输入逐字节一致（转发不受落盘影响）。

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"net"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"
)

// wsTestServer 建一个带落盘的代理实例 + 挂了日志的 ws 会话。
func wsTestServer(t *testing.T) (*Server, *wsSession) {
	t.Helper()
	s := newTestServer(512 * 1024)
	s.SetBodySpool(t.TempDir(), true, 0, 0)
	sess := s.newWSSessionFor("f-ws")
	t.Cleanup(sess.closeLog) // Windows 上不关句柄 TempDir 清理会失败
	return s, sess
}

// readWSLog 读回消息日志全量字节。
func readWSLog(t *testing.T, s *Server) []byte {
	t.Helper()
	path, ok := s.WSLogFilePath("f-ws")
	if !ok {
		t.Fatal("没有 ws 消息日志文件")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 ws 消息日志失败: %v", err)
	}
	return b
}

// wsUnmaskedFrame 造一个不带掩码的单帧（服务端→客户端方向）。
func wsUnmaskedFrame(opcode byte, payload []byte) []byte {
	var b bytes.Buffer
	b.WriteByte(0x80 | opcode) // FIN + opcode
	switch {
	case len(payload) < 126:
		b.WriteByte(byte(len(payload)))
	case len(payload) <= 0xFFFF:
		b.WriteByte(126)
		_ = binary.Write(&b, binary.BigEndian, uint16(len(payload)))
	default:
		b.WriteByte(127)
		_ = binary.Write(&b, binary.BigEndian, uint64(len(payload)))
	}
	b.Write(payload)
	return b.Bytes()
}

// TestWSPump_MessageBodySpillsToLogNoTruncation ①：100KB 消息（< wsMsgMemMax，走常规
// 聚合）→ 内存只留预览，完整正文落日志且逐字节一致，Trunc 如实。
func TestWSPump_MessageBodySpillsToLogNoTruncation(t *testing.T) {
	s, sess := wsTestServer(t)
	payload := bytes.Repeat([]byte("0123456789"), 10000) // 100KB

	var out bytes.Buffer
	relay := &wsRelay{sess: sess, dir: "down", dst: &wsSink{w: &out}}
	src := wsUnmaskedFrame(wsOpText, payload)
	done := make(chan struct{})
	go func() {
		defer close(done)
		relay.run(bytes.NewReader(src))
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ws 中继没有返回")
	}

	if !bytes.Equal(out.Bytes(), src) {
		t.Fatalf("转发字节被改动：%d vs %d", out.Len(), len(src))
	}
	msgs, _, total, _ := sess.snapshot(0)
	if total != 1 || len(msgs) != 1 {
		t.Fatalf("应记录 1 条消息，实际 %d", total)
	}
	m := msgs[0]
	if !m.Trunc {
		t.Fatal("100KB > 预览 8KB，Text 只是预览，应标 Trunc")
	}
	if len(m.Text) != wsPreviewMax {
		t.Fatalf("预览长度 = %d，want %d", len(m.Text), wsPreviewMax)
	}
	if m.FileLen != int64(len(payload)) {
		t.Fatalf("日志引用长度 = %d，want %d", m.FileLen, len(payload))
	}
	log := readWSLog(t, s)
	got := log[m.FileOff : m.FileOff+m.FileLen]
	if !bytes.Equal(got, payload) {
		t.Fatal("日志里的正文与发送的不逐字节一致")
	}
	if m.Size != len(payload) {
		t.Fatalf("Size = %d，want %d", m.Size, len(payload))
	}
}

// TestWSPump_LargeFrameStreamsAndKeepsParsing ②③：4MB+ 的超大帧走流式 ——
// 帧字节原样转发、正文完整落日志，**后续消息照常记录**（旧行为是整个会话解析下线）。
func TestWSPump_LargeFrameStreamsAndKeepsParsing(t *testing.T) {
	s, sess := wsTestServer(t)
	big := bytes.Repeat([]byte("ABCD"), (wsMemFrameMax/4)+1024) // > wsMemFrameMax
	small := []byte("after-big-frame")

	var src bytes.Buffer
	src.Write(wsUnmaskedFrame(wsOpBinary, big))
	src.Write(wsUnmaskedFrame(wsOpText, small))

	var out bytes.Buffer
	relay := &wsRelay{sess: sess, dir: "down", dst: &wsSink{w: &out}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		relay.run(bytes.NewReader(src.Bytes()))
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("ws 中继没有返回")
	}

	if !bytes.Equal(out.Bytes(), src.Bytes()) {
		t.Fatalf("流式转发字节被改动：%d vs %d", out.Len(), src.Len())
	}
	msgs, _, total, _ := sess.snapshot(0)
	if total != 2 {
		t.Fatalf("大帧之后应继续记录消息（共 2 条），实际 %d —— 旧的「解析下线」不应再出现", total)
	}
	m := msgs[0]
	if m.FileLen != int64(len(big)) {
		t.Fatalf("大消息日志引用长度 = %d，want %d", m.FileLen, len(big))
	}
	if m.Editable {
		t.Fatal("流式消息不驻留内存，应如实标不可编辑")
	}
	log := readWSLog(t, s)
	if !bytes.Equal(log[m.FileOff:m.FileOff+m.FileLen], big) {
		t.Fatal("大消息日志内容与发送的不逐字节一致（尾段切割有误）")
	}
	if msgs[1].Text != string(small) {
		t.Fatalf("后续小消息应完整记录，实际 %q", msgs[1].Text)
	}
}

// TestWSPump_LargeFrameTruncatedStillForwardsAllBytes：声明超长但流被截断时，
// 已读到的字节一个都不能丢（「抓不到也不能把连接弄断/把字节吃掉」）。
func TestWSPump_LargeFrameTruncatedStillForwardsAllBytes(t *testing.T) {
	_, sess := wsTestServer(t)
	var stream bytes.Buffer
	stream.Write([]byte{0x82, 0x7F})                                     // FIN + binary, 8 字节扩展长度
	stream.Write([]byte{0x00, 0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x01}) // 33,554,433
	stream.Write([]byte("payload-after-bigframe"))                       // 声明 33MB 实发 22 字节

	var out bytes.Buffer
	relay := &wsRelay{sess: sess, dir: "down", dst: &wsSink{w: &out}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		relay.run(bytes.NewReader(stream.Bytes()))
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("ws 中继没有返回")
	}
	// 头字节 + 已读到的部分负载，全部要转发出去
	if !bytes.Contains(out.Bytes(), []byte("payload-after-bigframe")) {
		t.Fatalf("截断帧已读到的字节没有被转发。实际 %d 字节: %q", out.Len(), out.Bytes())
	}
	if out.Len() != 2+8+len("payload-after-bigframe") {
		t.Fatalf("转发字节数 = %d，want %d（头 10 + 负载 22，一个都不能少）",
			out.Len(), 10+len("payload-after-bigframe"))
	}
}

// TestWSBodyFields_NoLogFallsBackToPreview：日志不可用时退化为「只留预览 + 如实标 Trunc」，
// 绝不假装全文在。
func TestWSBodyFields_NoLogFallsBackToPreview(t *testing.T) {
	full := bytes.Repeat([]byte("z"), wsPreviewMax+100)
	txt, trunc, off, n := wsBodyFields(full, nil)
	if !trunc || off != 0 || n != 0 {
		t.Fatalf("无日志时应只留预览并标截断：trunc=%v off=%d n=%d", trunc, off, n)
	}
	if len(txt) != wsPreviewMax {
		t.Fatalf("预览长度 = %d，want %d", len(txt), wsPreviewMax)
	}
	// 小正文不受影响
	txt2, trunc2, _, _ := wsBodyFields([]byte("hi"), nil)
	if trunc2 || txt2 != "hi" {
		t.Fatalf("小正文应完整保留：q=%q trunc=%v", txt2, trunc2)
	}
}

// wsMaskedFrame 造一个带掩码的单帧（客户端→服务端方向）。
func wsMaskedFrame(first byte, payload []byte, mask [4]byte) []byte {
	var b bytes.Buffer
	b.WriteByte(first)
	switch {
	case len(payload) < 126:
		b.WriteByte(0x80 | byte(len(payload)))
	case len(payload) <= 0xFFFF:
		b.WriteByte(0x80 | 126)
		_ = binary.Write(&b, binary.BigEndian, uint16(len(payload)))
	default:
		b.WriteByte(0x80 | 127)
		_ = binary.Write(&b, binary.BigEndian, uint64(len(payload)))
	}
	b.Write(mask[:])
	body := make([]byte, len(payload))
	for i := range payload {
		body[i] = payload[i] ^ mask[i%4]
	}
	b.Write(body)
	return b.Bytes()
}

// TestWSPump_StreamFrameMaskOffsetPerFrame 钉住复核抓到的真 bug：
// up 方向（掩码）分片消息 = 先一个**长度非 4 倍数**的小帧、再一个 >wsMemFrameMax 的流式帧。
// 掩码必须按**帧内偏移**从 0 解；曾误用消息累计偏移（st.total）⇒ 分片场景解出乱码。
func TestWSPump_StreamFrameMaskOffsetPerFrame(t *testing.T) {
	s, sess := wsTestServer(t)
	mask1 := [4]byte{0x11, 0x22, 0x33, 0x44}
	mask2 := [4]byte{0xaa, 0xbb, 0xcc, 0xdd}
	first := []byte("ABC") // 3 字节：非 4 的倍数 ⇒ 旧实现下第二帧掩码相位必错
	big := bytes.Repeat([]byte("BCD"), (wsMemFrameMax/3)+700)

	var src bytes.Buffer
	src.Write(wsMaskedFrame(0x02, first, mask1)) // opcode=binary, FIN=0
	src.Write(wsMaskedFrame(0x80, big, mask2))   // opcode=continuation, FIN=1

	var out bytes.Buffer
	relay := &wsRelay{sess: sess, dir: "up", maskOut: true, dst: &wsSink{w: &out}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		relay.run(bytes.NewReader(src.Bytes()))
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("ws 中继没有返回")
	}

	if !bytes.Equal(out.Bytes(), src.Bytes()) {
		t.Fatal("掩码帧的转发字节被改动（写出口必须收到原始掩码字节）")
	}
	msgs, _, total, _ := sess.snapshot(0)
	if total != 1 {
		t.Fatalf("应记录 1 条合并消息，实际 %d", total)
	}
	m := msgs[0]
	want := append(append([]byte{}, first...), big...)
	if m.FileLen != int64(len(want)) {
		t.Fatalf("日志引用长度 = %d，want %d", m.FileLen, len(want))
	}
	log := readWSLog(t, s)
	got := log[m.FileOff : m.FileOff+m.FileLen]
	if !bytes.Equal(got, want) {
		t.Fatalf("分片消息日志内容与原文不一致（掩码相位错）：got %d 字节，前 8 字节 %q / want 前 8 字节 %q",
			len(got), got[:8], want[:8])
	}
}

func TestRelayWSFlowByIDNoRace(t *testing.T) {
	s, sess := wsTestServer(t)
	c1, c2 := net.Pipe()
	s1, s2 := net.Pipe()
	t.Cleanup(func() {
		_ = c1.Close()
		_ = c2.Close()
		_ = s1.Close()
		_ = s2.Close()
	})
	f := &Flow{ID: "f-ws-race", Method: "GET", URL: "ws://example.com/ws", WS: sess}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				if got := s.FlowByID(f.ID); got != nil {
					_ = got.Pending
					_ = got.ReqSize
					_ = got.RespSize
					_ = len(got.Notes)
				}
			}
		}
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		s.relayWS(c2, bufio.NewReader(c2), s2, f, sess, time.Now(), "Switching Protocols", "", http.Header{}, true)
	}()

	_, _ = c1.Write(wsMaskedFrame(0x81, []byte("hello"), [4]byte{1, 2, 3, 4}))
	buf := make([]byte, 64)
	_, _ = s1.Read(buf)
	_ = c1.Close()
	_ = s1.Close()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("relayWS 未及时返回")
	}
	close(stop)
	wg.Wait()
}
