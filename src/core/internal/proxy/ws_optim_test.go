package proxy

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"qing/core/internal/certmgr"
)

func TestH1RespOrderConn_101UpgradeOrderAndPassThrough(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	oc := newH1RespOrderConn(c1)

	errCh := make(chan error, 1)
	go func() {
		br := bufio.NewReader(c2)
		if _, err := http.ReadRequest(br); err != nil {
			errCh <- err
			return
		}
		_, err := c2.Write([]byte(
			"HTTP/1.1 101 Switching Protocols\r\n" +
				"X-Zeta: 1\r\n" +
				"Upgrade: websocket\r\n" +
				"Connection: Upgrade\r\n" +
				"X-Alpha: 2\r\n" +
				"Sec-WebSocket-Accept: test\r\n\r\n",
		))
		if err != nil {
			errCh <- err
			return
		}
		buf := make([]byte, 4)
		if _, err := io.ReadFull(br, buf); err != nil {
			errCh <- err
			return
		}
		_, err = c2.Write([]byte("HTTP/1.1 200 FakeFrame\r\nX-Noise: bad\r\n\r\n"))
		errCh <- err
	}()

	if _, err := oc.Write([]byte("GET /ws HTTP/1.1\r\nHost: example.com\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")); err != nil {
		t.Fatalf("写升级请求失败: %v", err)
	}
	br := bufio.NewReader(oc)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatalf("读 101 响应失败: %v", err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("状态码=%d，期望 101", resp.StatusCode)
	}
	if !oc.upgraded.Load() {
		t.Fatal("解析完 101 响应头后应置 upgraded=true")
	}

	gotOrder := oc.takeRespHeaderOrder()
	wantOrder := []string{"X-Zeta", "Upgrade", "Connection", "X-Alpha", "Sec-WebSocket-Accept"}
	if len(gotOrder) != len(wantOrder) {
		t.Fatalf("101 响应头顺序长度=%d (%v)，期望 %v", len(gotOrder), gotOrder, wantOrder)
	}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Fatalf("第 %d 个响应头=%q，期望 %q（全量=%v）", i, gotOrder[i], wantOrder[i], gotOrder)
		}
	}

	// 升级后再次 Write / Read（哪怕载荷恰好长得像 HTTP 响应）也不得重进响应头扫描
	if _, err := oc.Write([]byte("PING")); err != nil {
		t.Fatalf("升级后写数据失败: %v", err)
	}
	frame := make([]byte, len("HTTP/1.1 200 FakeFrame\r\nX-Noise: bad\r\n\r\n"))
	if _, err := io.ReadFull(br, frame); err != nil {
		t.Fatalf("升级后读数据失败: %v", err)
	}
	if after := oc.takeRespHeaderOrder(); len(after) != 0 {
		t.Fatalf("升级后不应再解析响应头，得到 %v", after)
	}
	if err := <-errCh; err != nil {
		t.Fatalf("对端协程错误: %v", err)
	}
}

func TestWSSession_SnapshotCursorAfterEviction(t *testing.T) {
	sess := newWSSession()
	totalPush := wsMaxMessages + 50
	for i := 0; i < totalPush; i++ {
		sess.add(wsMessage{
			Dir:    "down",
			Kind:   "text",
			Opcode: wsOpText,
			Size:   3,
			Ts:     int64(i + 1),
		}, []byte("msg"))
	}

	all, open, total, dropped := sess.snapshot(0)
	if !open {
		t.Fatal("会话应处于 open")
	}
	if total != totalPush || dropped != 50 || len(all) != wsMaxMessages {
		t.Fatalf("total=%d dropped=%d len=%d，期望 %d / 50 / %d", total, dropped, len(all), totalPush, wsMaxMessages)
	}
	if all[0].Seq != 50 || all[len(all)-1].Seq != totalPush-1 {
		t.Fatalf("窗口首尾 Seq=%d..%d，期望 50..%d", all[0].Seq, all[len(all)-1].Seq, totalPush-1)
	}

	// 超过 wsMaxMessages 之后按累计 Seq 游标仍可增量拉取
	inc, _, total2, _ := sess.snapshot(wsMaxMessages + 45)
	if total2 != totalPush {
		t.Fatalf("total2=%d，期望 %d", total2, totalPush)
	}
	if len(inc) != 5 {
		t.Fatalf("增量条数=%d，期望 5", len(inc))
	}
	for i, m := range inc {
		wantSeq := wsMaxMessages + 45 + i
		if m.Seq != wantSeq {
			t.Fatalf("inc[%d].Seq=%d，期望 %d", i, m.Seq, wantSeq)
		}
	}

	// 游标追平后应返回 0 条
	empty, _, _, _ := sess.snapshot(totalPush)
	if len(empty) != 0 {
		t.Fatalf("追平后应返回 0 条，实际 %d", len(empty))
	}
}

func TestWSSession_BinaryRawB64AndClosePayload(t *testing.T) {
	sess := newWSSession()
	rawBin := []byte{0x00, 0xff, 0xfe, 0x89, 'P', 'N', 'G', 0x0d, 0x0a}
	seqBin := sess.add(wsMessage{
		Dir:      "down",
		Kind:     "binary",
		Opcode:   wsOpBinary,
		Size:     len(rawBin),
		Editable: true,
	}, rawBin)

	closePayload := make([]byte, 2+len("policy violation"))
	binary.BigEndian.PutUint16(closePayload[:2], 1008)
	copy(closePayload[2:], "policy violation")
	sess.add(wsMessage{
		Dir:    "down",
		Kind:   "close",
		Opcode: wsOpClose,
		Size:   len(closePayload),
	}, closePayload)

	msgs, _, _, _ := sess.snapshot(0)
	if len(msgs) != 2 {
		t.Fatalf("消息数=%d，期望 2", len(msgs))
	}
	dec, err := base64.StdEncoding.DecodeString(msgs[0].RawB64)
	if err != nil || !bytes.Equal(dec, rawBin) {
		t.Fatalf("二进制 RawB64 还原不一致: err=%v got=%x want=%x", err, dec, rawBin)
	}
	if msgs[1].CloseCode != 1008 || msgs[1].CloseReason != "policy violation" {
		t.Fatalf("Close 解析错误: code=%d reason=%q", msgs[1].CloseCode, msgs[1].CloseReason)
	}

	// 改写消息为文本后 RawB64 应清空；改回二进制后应重新生成无损 RawB64
	sess.updateMessageBody(seqBin, wsOpText, []byte("hello"))
	msgs, _, _, _ = sess.snapshot(0)
	if msgs[0].Kind != "text" || msgs[0].RawB64 != "" || msgs[0].Text != "hello" {
		t.Fatalf("改写为文本后字段异常: %+v", msgs[0])
	}
	newBin := []byte{0xde, 0xad, 0xbe, 0xef}
	sess.updateMessageBody(seqBin, wsOpBinary, newBin)
	msgs, _, _, _ = sess.snapshot(0)
	if msgs[0].Kind != "binary" || msgs[0].RawB64 != base64.StdEncoding.EncodeToString(newBin) {
		t.Fatalf("改写为二进制后 RawB64 异常: %+v", msgs[0])
	}
}

func startMockWSUpstream(t *testing.T, useTLS bool) (string, func()) {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "no hijack", http.StatusInternalServerError)
			return
		}
		c, brw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		accept := wsAcceptKey(r.Header.Get("Sec-WebSocket-Key"))
		_, _ = brw.WriteString(
			"HTTP/1.1 101 Switching Protocols\r\n" +
				"X-WS-First: alpha\r\n" +
				"Upgrade: websocket\r\n" +
				"Connection: Upgrade\r\n" +
				"Sec-WebSocket-Accept: " + accept + "\r\n" +
				"Sec-WebSocket-Protocol: chat.v1\r\n" +
				"X-WS-Last: omega\r\n\r\n",
		)
		_ = brw.Flush()
		fr, _, err := wsReadFrameRaw(brw.Reader)
		if err == nil {
			_, _ = c.Write(unmaskedServerFrame(fr.Payload))
		}
		time.Sleep(60 * time.Millisecond)
	})
	var srv *httptest.Server
	if useTLS {
		srv = httptest.NewTLSServer(mux)
	} else {
		srv = httptest.NewServer(mux)
	}
	addr := strings.TrimPrefix(strings.TrimPrefix(srv.URL, "https://"), "http://")
	return addr, srv.Close
}

func assertHasHeader(t *testing.T, headers [][2]string, key, want string) {
	t.Helper()
	for _, kv := range headers {
		if strings.EqualFold(kv[0], key) && kv[1] == want {
			return
		}
	}
	t.Fatalf("缺少响应头 %s=%q，实际 headers=%v", key, want, headers)
}

func TestWSUpgrade_HTTP1PlainPopulatesHeadersAndSurvivesSharedPool(t *testing.T) {
	upAddr, stopUp := startMockWSUpstream(t, false)
	defer stopUp()

	s := newTestServer(512 * 1024)
	pLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	pSrv := newProxyHTTPServer(http.HandlerFunc(s.handle))
	go func() { _ = pSrv.Serve(pLn) }()
	defer pSrv.Close()

	// 先走一次普通 HTTP 请求预热 s.transport 连接池，验证共享 transport 随后升级 WS 不受影响
	conn0, err := net.DialTimeout("tcp", pLn.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = conn0.Write([]byte("GET http://" + upAddr + "/ping HTTP/1.1\r\nHost: " + upAddr + "\r\nConnection: close\r\n\r\n"))
	_, _ = io.ReadAll(conn0)
	_ = conn0.Close()

	conn, err := net.DialTimeout("tcp", pLn.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	_, err = conn.Write([]byte(
		"GET http://" + upAddr + "/ws HTTP/1.1\r\n" +
			"Host: " + upAddr + "\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Version: 13\r\n" +
			"Sec-WebSocket-Protocol: chat.v1\r\n" +
			"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n",
	))
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("明文 WS 升级失败: resp=%v err=%v", resp, err)
	}
	if resp.Header.Get("Sec-WebSocket-Protocol") != "chat.v1" {
		t.Fatalf("Sec-WebSocket-Protocol 未透传: %v", resp.Header)
	}
	if _, err := conn.Write(maskedClientFrame([]byte("plain-ok"))); err != nil {
		t.Fatal(err)
	}
	fr, _, err := wsReadFrameRaw(br)
	if err != nil || string(fr.Payload) != "plain-ok" {
		t.Fatalf("回显帧异常: fr=%v err=%v", fr, err)
	}

	flow := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.IsWebSocket && strings.Contains(f.URL, "/ws")
	})
	if flow.RespStartMs == 0 || flow.RespHeadersSize == 0 {
		t.Fatalf("101 字段未回填: RespStartMs=%d RespHeadersSize=%d", flow.RespStartMs, flow.RespHeadersSize)
	}
	assertHasHeader(t, flow.RespHeaders, "X-WS-First", "alpha")
	assertHasHeader(t, flow.RespHeaders, "Sec-WebSocket-Protocol", "chat.v1")
	assertHasHeader(t, flow.RespHeaders, "X-WS-Last", "omega")
}

func TestWSUpgrade_MITMPopulatesHeadersAndRespStart(t *testing.T) {
	upAddr, stopUp := startMockWSUpstream(t, true)
	defer stopUp()

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	s.transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	s.SetHTTP2(false)

	pLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	pSrv := newProxyHTTPServer(http.HandlerFunc(s.handle))
	go func() { _ = pSrv.Serve(pLn) }()
	defer pSrv.Close()

	rawConn, err := net.DialTimeout("tcp", pLn.Addr().String(), 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer rawConn.Close()
	_ = rawConn.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = rawConn.Write([]byte("CONNECT " + upAddr + " HTTP/1.1\r\nHost: " + upAddr + "\r\n\r\n"))
	pbr := bufio.NewReader(rawConn)
	line, err := pbr.ReadString('\n')
	if err != nil || !strings.Contains(line, "200") {
		t.Fatalf("CONNECT 失败: %q err=%v", line, err)
	}
	for {
		l, err := pbr.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if l == "\r\n" || l == "\n" {
			break
		}
	}

	tlsConn := tls.Client(rawConn, &tls.Config{InsecureSkipVerify: true, ServerName: "127.0.0.1", NextProtos: []string{"http/1.1"}})
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("MITM TLS 握手失败: %v", err)
	}
	defer tlsConn.Close()
	_, err = tlsConn.Write([]byte(
		"GET /ws HTTP/1.1\r\n" +
			"Host: " + upAddr + "\r\n" +
			"Upgrade: websocket\r\n" +
			"Connection: Upgrade\r\n" +
			"Sec-WebSocket-Version: 13\r\n" +
			"Sec-WebSocket-Protocol: chat.v1\r\n" +
			"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n",
	))
	if err != nil {
		t.Fatal(err)
	}
	tbr := bufio.NewReader(tlsConn)
	resp, err := http.ReadResponse(tbr, &http.Request{Method: http.MethodGet})
	if err != nil || resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("MITM WSS 升级失败: resp=%v err=%v", resp, err)
	}
	if _, err := tlsConn.Write(maskedClientFrame([]byte("mitm-ok"))); err != nil {
		t.Fatal(err)
	}
	fr, _, err := wsReadFrameRaw(tbr)
	if err != nil || string(fr.Payload) != "mitm-ok" {
		t.Fatalf("MITM 回显帧异常: fr=%v err=%v", fr, err)
	}

	flow := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.IsWebSocket && f.Scheme == "https" && strings.Contains(f.URL, "/ws")
	})
	if flow.RespStartMs == 0 || flow.RespHeadersSize == 0 {
		t.Fatalf("MITM 101 字段未回填: RespStartMs=%d RespHeadersSize=%d", flow.RespStartMs, flow.RespHeadersSize)
	}
	assertHasHeader(t, flow.RespHeaders, "X-WS-First", "alpha")
	assertHasHeader(t, flow.RespHeaders, "Sec-WebSocket-Protocol", "chat.v1")
}

type fakeRemoteAddrConn struct {
	net.Conn
	addr net.Addr
}

func (c *fakeRemoteAddrConn) RemoteAddr() net.Addr { return c.addr }

func TestApplyConnServerIP_FiltersLoopback(t *testing.T) {
	fLocal := &Flow{}
	applyConnServerIP(fLocal, &fakeRemoteAddrConn{addr: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 443}})
	if fLocal.ServerIP != "" {
		t.Fatalf("回环地址不应回填为 ServerIP，得到 %q", fLocal.ServerIP)
	}

	fPub := &Flow{}
	applyConnServerIP(fPub, &fakeRemoteAddrConn{addr: &net.TCPAddr{IP: net.ParseIP("93.184.216.34"), Port: 443}})
	if fPub.ServerIP != "93.184.216.34" {
		t.Fatalf("公网地址应回填为 ServerIP，得到 %q", fPub.ServerIP)
	}
}
