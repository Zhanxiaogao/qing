package proxy

// 「能抓/能用」缺口回归。
//
// 这些分支此前没有覆盖，而它们正好是「抓到了但请求不通 / 该抓却没抓」的高发区：
// - 明文隧道里首包不是合法 HTTP → 必须回放已读字节降级为裸 TCP，不能直接断连；
// - HTTP CONNECT 与后续字节同包到达（http.Server 预读）→ 预读字节必须回放；
// - UDP 客户端在 ASSOCIATE 里填占位端口 → 学到真实端口后仍要通；第二个来源必须被丢；
// - QUIC 被阻断后，同 host 的 TCP 回落必须走 MITM 抓得到（这就是阻断的目的）；
// - SOCKS 入口下的 WebSocket / SSE 必须与 HTTP 代理一致。

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// httpConnect 走 HTTP CONNECT 建隧道，返回隧道连接（已把头读完）。
func httpConnect(t *testing.T, proxyAddr, target string) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target); err != nil {
		t.Fatalf("write CONNECT: %v", err)
	}
	br := bufio.NewReader(c)
	line, err := br.ReadString('\n')
	if err != nil {
		t.Fatalf("read CONNECT reply: %v", err)
	}
	if !strings.Contains(line, " 200 ") {
		t.Fatalf("CONNECT 未成功: %q", line)
	}
	for {
		l, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("read CONNECT headers: %v", err)
		}
		if l == "\r\n" || l == "\n" {
			break
		}
	}
	_ = c.SetDeadline(time.Time{})
	return &bufferedConn{Conn: c, r: br}
}

// rawEchoServer 原样回显收到的所有字节。
func rawEchoServer(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(c)
		}
	}()
	return ln
}

// 首包像 HTTP 但实际解析失败（坏头）→ 必须回放已读字节走裸 TCP，而不是直接断连。
func TestPlainTunnel_NonHTTPFallsBackToRawTCP(t *testing.T) {
	ln := rawEchoServer(t)
	_, proxyAddr := newSOCKSTestProxy(t)

	c := httpConnect(t, proxyAddr, ln.Addr().String())
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))

	payload := []byte("GET /x HTTP/1.1\r\nBad Header Without Colon\r\n\r\nBODY")
	if _, err := c.Write(payload); err != nil {
		t.Fatalf("write: %v", err)
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("降级后没有拿到回显（说明连接被断开）: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("回显不一致:\n got=%q\nwant=%q", got, payload)
	}
}

// CONNECT 与后续字节同包到达：http.Server 会预读，必须原样回放给隧道。
func TestConnect_PreReadBytesReplayed(t *testing.T) {
	ln := rawEchoServer(t)
	_, proxyAddr := newSOCKSTestProxy(t)

	c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))

	payload := []byte("HELLO-PREREAD")
	// 一次写：CONNECT 头 + 业务字节，模拟客户端把两者塞在同一个包/同一段。
	req := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", ln.Addr(), ln.Addr())
	if _, err := c.Write(append([]byte(req), payload...)); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(c)
	for {
		l, err := br.ReadString('\n')
		if err != nil {
			t.Fatalf("读 CONNECT 应答失败: %v", err)
		}
		if l == "\r\n" || l == "\n" {
			break
		}
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(br, got); err != nil {
		t.Fatalf("预读字节丢了: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("回显不一致: got=%q want=%q", got, payload)
	}
}

// socks5UDPAssociateWithPort 允许在 ASSOCIATE 里声明一个「占位端口」（真实客户端会这么做）。
func socks5UDPAssociateWithPort(t *testing.T, proxyAddr string, declaredPort uint16) (net.Conn, *net.UDPAddr) {
	t.Helper()
	c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = c.Write([]byte{0x05, 0x01, 0x00})
	var sel [2]byte
	_, _ = io.ReadFull(c, sel[:])
	req := []byte{0x05, 0x03, 0x00, 0x01, 0, 0, 0, 0, byte(declaredPort >> 8), byte(declaredPort)}
	if _, err := c.Write(req); err != nil {
		t.Fatal(err)
	}
	var hdr [4]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil || hdr[1] != 0x00 {
		t.Fatalf("UDP ASSOCIATE 被拒绝: %v 0x%02x", err, hdr[1])
	}
	b := make([]byte, 4)
	_, _ = io.ReadFull(c, b)
	ip := net.IP(b)
	var pb [2]byte
	_, _ = io.ReadFull(c, pb[:])
	return c, &net.UDPAddr{IP: ip, Port: int(binary.BigEndian.Uint16(pb[:]))}
}

// ASSOCIATE 声明了错误的占位端口时，必须学到真实端口仍然互通；第二个来源必须被丢弃。
func TestSOCKS5_UDP_LearnsRealPortAndRejectsOthers(t *testing.T) {
	echo, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer echo.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := echo.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = echo.WriteToUDP(buf[:n], addr)
		}
	}()

	_, proxyAddr := newSOCKSTestProxy(t)
	// 声明一个肯定不对的端口：客户端实际会用另一个 socket 发包。
	ctrl, relay := socks5UDPAssociateWithPort(t, proxyAddr, 1)
	defer ctrl.Close()
	port := echo.LocalAddr().(*net.UDPAddr).Port

	first, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if _, err := first.WriteToUDP(makeSOCKS5UDPDatagram("127.0.0.1", port, []byte("first")), relay); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 2048)
	_ = first.SetReadDeadline(time.Now().Add(3 * time.Second))
	rn, _, err := first.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("占位端口不匹配时应学到真实端口继续转发，实际读不到回包: %v", err)
	}
	if _, _, payload, _ := parseSOCKS5UDPDatagram(buf[:rn]); string(payload) != "first" {
		t.Fatalf("回包=%q", payload)
	}

	// 第二个来源（不同端口）不得被接受。
	second, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := second.WriteToUDP(makeSOCKS5UDPDatagram("127.0.0.1", port, []byte("intruder")), relay); err != nil {
		t.Fatal(err)
	}
	_ = second.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	if n, _, err := second.ReadFromUDP(buf); err == nil {
		t.Fatalf("第二个来源收到了回包（%d 字节），应被丢弃", n)
	}
}

// QUIC 被阻断后，同 host 的 TCP 回落必须能被 MITM 完整抓到。
func TestSOCKS5_QUICBlockedThenTCPFallbackCaptured(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "fallback-ok")
	}))
	defer up.Close()
	s, proxyAddr := newSOCKSTestProxy(t)

	ctrl, relay, sock := socks5UDPAssociate(t, proxyAddr)
	defer ctrl.Close()
	defer sock.Close()

	quic := []byte{0xc0, 0, 0, 0, 1, 8}
	quic = append(quic, bytes.Repeat([]byte{0xaa}, 8)...)
	quic = append(quic, 8)
	quic = append(quic, bytes.Repeat([]byte{0xbb}, 8)...)
	quic = append(quic, 0xde, 0xad)
	port := up.Listener.Addr().(*net.TCPAddr).Port
	_, _ = sock.WriteToUDP(makeSOCKS5UDPDatagram("127.0.0.1", port, quic), relay)

	// 客户端按 QUIC 被丢后的正常行为：回落 TCP（同一个 host/port）。
	c := socks5Connect(t, proxyAddr, up.Listener.Addr().String())
	defer c.Close()
	tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true, ServerName: "127.0.0.1"})
	if err := tc.Handshake(); err != nil {
		t.Fatalf("回落 TCP 的 TLS 握手失败: %v", err)
	}
	_, _ = io.WriteString(tc, "GET /fallback HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(tc), &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatalf("回落请求失败: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("回落状态码=%d", resp.StatusCode)
	}

	f := waitFlowMatch(t, s, func(f *Flow) bool { return f.Protocol == "QUIC" })
	_ = f
	mf := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.ProxyProto == "socks5" && strings.Contains(f.URL, "/fallback") && f.StatusCode == 200
	})
	if !strings.Contains(mf.URL, "127.0.0.1") {
		t.Fatalf("回落会话 URL=%q", mf.URL)
	}
}

// SOCKS 入口下的 WebSocket 升级：101 + 帧回显 + IsWebSocket 会话。
func TestSOCKS5_WebSocketThroughSOCKSTunnel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				_ = req
				_, _ = c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n"))
				fr, _, err := wsReadFrameRaw(br)
				if err == nil {
					_, _ = c.Write(unmaskedServerFrame(fr.Payload))
				}
				time.Sleep(100 * time.Millisecond)
			}(c)
		}
	}()

	s, proxyAddr := newSOCKSTestProxy(t)
	c := socks5Connect(t, proxyAddr, ln.Addr().String())
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = c.Write([]byte("GET /ws HTTP/1.1\r\nHost: " + ln.Addr().String() + "\r\n" +
		"Upgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\n" +
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n"))
	br := bufio.NewReader(c)
	line, err := br.ReadString('\n')
	if err != nil || !strings.Contains(line, "101") {
		t.Fatalf("WS 升级失败: %q err=%v", line, err)
	}
	for {
		l, err := br.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if l == "\r\n" || l == "\n" {
			break
		}
	}
	if _, err := c.Write(maskedClientFrame([]byte("ws-socks"))); err != nil {
		t.Fatal(err)
	}
	fr, _, err := wsReadFrameRaw(br)
	if err != nil || string(fr.Payload) != "ws-socks" {
		var got string
		if fr != nil {
			got = string(fr.Payload)
		}
		t.Fatalf("WS 回显=%q err=%v", got, err)
	}
	flow := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.IsWebSocket && f.ProxyProto == "socks5" && strings.Contains(f.URL, "/ws")
	})
	if flow.StatusCode != 101 {
		t.Fatalf("WS 会话状态码=%d（应与 h1 一致为 101）", flow.StatusCode)
	}
	// 帧必须真的进了 wsSession：只验「有行」会漏掉「帧解析没接上」。
	msgs, _, _, _ := flow.SnapshotWS(0)
	found := false
	for _, m := range msgs {
		if m.Dir == "up" && m.Text == "ws-socks" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("WS 消息没有进会话（msgs=%+v）", msgs)
	}
}

// SOCKS 入口下的 SSE：必须边写边到，不能等响应结束。
func TestSOCKS5_SSEThroughSOCKSTunnel(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				if _, err := http.ReadRequest(br); err != nil {
					return
				}
				_, _ = c.Write([]byte("HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nTransfer-Encoding: chunked\r\n\r\n"))
				for _, m := range []string{"data: one\n\n", "data: two\n\n"} {
					_, _ = fmt.Fprintf(c, "%x\r\n%s\r\n", len(m), m)
				}
				time.Sleep(150 * time.Millisecond)
				_, _ = c.Write([]byte("0\r\n\r\n"))
			}(c)
		}
	}()

	s, proxyAddr := newSOCKSTestProxy(t)
	c := socks5Connect(t, proxyAddr, ln.Addr().String())
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = c.Write([]byte("GET /events HTTP/1.1\r\nHost: " + ln.Addr().String() + "\r\nAccept: text/event-stream\r\n\r\n"))
	br := bufio.NewReader(c)
	// 先读到第一个事件再检查耗时：SSE 的语义就是「不结束也能收到」。
	buf := make([]byte, 0, 256)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if bytes.Contains(buf, []byte("data: one")) && bytes.Contains(buf, []byte("data: two")) {
			// 流式到达只是前提；还必须真的进列表，否则「SOCKS 侧 SSE 能抓」就是空话。
			f := waitFlowMatch(t, s, func(f *Flow) bool {
				return f.ProxyProto == "socks5" && strings.Contains(f.URL, "/events") && !f.Pending && f.StatusCode == 200
			})
			if f.StatusCode != 200 {
				t.Fatalf("SSE 会话状态码=%d", f.StatusCode)
			}
			if !strings.Contains(strings.ToLower(f.RespContentType), "text/event-stream") {
				t.Fatalf("SSE 会话 Content-Type=%q", f.RespContentType)
			}
			if f.RespSize <= 0 {
				t.Fatalf("SSE 会话响应字节=%d", f.RespSize)
			}
			return
		}
		b, err := br.ReadByte()
		if err != nil {
			t.Fatalf("SSE 读失败（%q）: %v", buf, err)
		}
		buf = append(buf, b)
	}
	t.Fatalf("SSE 没有按流式到达: %q", buf)
}
