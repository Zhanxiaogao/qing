package tunbridge

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
)

func buildFakeClientHello(sni string) []byte {
	// server_name extension
	nameBytes := []byte(sni)
	var sniExt bytes.Buffer
	listLen := 1 + 2 + len(nameBytes)
	_ = binary.Write(&sniExt, binary.BigEndian, uint16(listLen))
	sniExt.WriteByte(0x00) // host_name
	_ = binary.Write(&sniExt, binary.BigEndian, uint16(len(nameBytes)))
	sniExt.Write(nameBytes)

	var exts bytes.Buffer
	_ = binary.Write(&exts, binary.BigEndian, uint16(0x0000))
	_ = binary.Write(&exts, binary.BigEndian, uint16(sniExt.Len()))
	exts.Write(sniExt.Bytes())

	var body bytes.Buffer
	body.Write([]byte{0x03, 0x03})             // TLS 1.2
	body.Write(make([]byte, 32))               // random
	body.WriteByte(0x00)                       // session_id len
	body.Write([]byte{0x00, 0x02, 0x13, 0x01}) // cipher suites
	body.Write([]byte{0x01, 0x00})             // compression
	_ = binary.Write(&body, binary.BigEndian, uint16(exts.Len()))
	body.Write(exts.Bytes())

	var hs bytes.Buffer
	hs.WriteByte(0x01) // ClientHello
	l := body.Len()
	hs.Write([]byte{byte(l >> 16), byte(l >> 8), byte(l)})
	hs.Write(body.Bytes())

	var rec bytes.Buffer
	rec.Write([]byte{0x16, 0x03, 0x01})
	_ = binary.Write(&rec, binary.BigEndian, uint16(hs.Len()))
	rec.Write(hs.Bytes())
	return rec.Bytes()
}

func TestExtractTLSClientHelloSNI(t *testing.T) {
	hello := buildFakeClientHello("api.qing-test.example.com")
	got := extractTLSClientHelloSNI(hello)
	if got != "api.qing-test.example.com" {
		t.Fatalf("expected SNI api.qing-test.example.com, got %q", got)
	}
}

func TestExtractHTTPHost(t *testing.T) {
	req := []byte("GET /v1/ping HTTP/1.1\r\nHost: demo.example.org:8080\r\nUser-Agent: test\r\n\r\n")
	got := extractHTTPHost(req)
	if got != "demo.example.org:8080" {
		t.Fatalf("expected Host demo.example.org:8080, got %q", got)
	}
}

func TestDNSCacheObserveResponse(t *testing.T) {
	// 构造一条最小 DNS A 记录响应: example.com -> 93.184.216.34
	var pkt bytes.Buffer
	pkt.Write([]byte{0x12, 0x34}) // ID
	pkt.Write([]byte{0x81, 0x80}) // Flags: QR=1
	pkt.Write([]byte{0x00, 0x01}) // QDCOUNT=1
	pkt.Write([]byte{0x00, 0x01}) // ANCOUNT=1
	pkt.Write([]byte{0x00, 0x00, 0x00, 0x00})
	// Question: example.com
	pkt.Write([]byte{7})
	pkt.WriteString("example")
	pkt.Write([]byte{3})
	pkt.WriteString("com")
	pkt.WriteByte(0)
	pkt.Write([]byte{0x00, 0x01, 0x00, 0x01}) // QTYPE=A, QCLASS=IN
	// Answer: pointer to offset 12 (0xc0, 0x0c)
	pkt.Write([]byte{0xc0, 0x0c})
	pkt.Write([]byte{0x00, 0x01, 0x00, 0x01}) // TYPE=A, CLASS=IN
	pkt.Write([]byte{0x00, 0x00, 0x00, 0x3c}) // TTL=60
	pkt.Write([]byte{0x00, 0x04})             // RDLENGTH=4
	pkt.Write([]byte{93, 184, 216, 34})

	cache := NewDNSCache()
	cache.ObserveDNSResponse(pkt.Bytes())
	if got := cache.Lookup("93.184.216.34"); got != "example.com" {
		t.Fatalf("expected example.com, got %q", got)
	}
}

func TestForwardViaCollabSendsAppPackageHeader(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	gotHeader := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		var hdrs strings.Builder
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				return
			}
			hdrs.WriteString(line)
			if line == "\r\n" {
				break
			}
		}
		gotHeader <- hdrs.String()
		_, _ = io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n")
		// 回显测试数据
		buf := make([]byte, 16)
		n, _ := br.Read(buf)
		_, _ = conn.Write(buf[:n])
	}()

	c1, c2 := net.Pipe()
	defer c1.Close()

	done := make(chan error, 1)
	go func() {
		defer c2.Close()
		done <- forwardViaCollab(c2, ln.Addr().String(), "api.example.com:443", "com.demo.app", nil)
	}()

	if _, err := c1.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	resp := make([]byte, 4)
	if _, err := io.ReadFull(c1, resp); err != nil {
		t.Fatal(err)
	}
	if string(resp) != "ping" {
		t.Fatalf("expected ping echo, got %q", string(resp))
	}
	_ = c1.Close()

	h := <-gotHeader
	if !strings.Contains(h, "CONNECT api.example.com:443 HTTP/1.1") {
		t.Fatalf("missing CONNECT line: %q", h)
	}
	if !strings.Contains(h, "X-Qing-App-Package: com.demo.app") {
		t.Fatalf("missing X-Qing-App-Package header: %q", h)
	}
	if err := <-done; err != nil {
		t.Fatalf("forwardViaCollab error: %v", err)
	}
}

type closeWriteTrackerConn struct {
	net.Conn
	closedWrite bool
}

func (c *closeWriteTrackerConn) CloseWrite() error {
	c.closedWrite = true
	return nil
}

func TestPrefixConnForwardsCloseWriteAndFragmentedSNI(t *testing.T) {
	hello := buildFakeClientHello("split.sni.example.com")
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	// 分两段发送 TLS ClientHello，验证 peekConnectionMeta 能补读并提取完整 SNI。
	go func() {
		_, _ = c1.Write(hello[:12])
		_, _ = c1.Write(hello[12:])
	}()

	tracker := &closeWriteTrackerConn{Conn: c2}
	target, replay := peekConnectionMeta(tracker, "1.2.3.4", 443, nil)
	if target != "split.sni.example.com:443" {
		t.Fatalf("expected split.sni.example.com:443, got %q", target)
	}
	cw, ok := replay.(interface{ CloseWrite() error })
	if !ok {
		t.Fatalf("replay conn must implement CloseWrite")
	}
	if err := cw.CloseWrite(); err != nil || !tracker.closedWrite {
		t.Fatalf("CloseWrite not forwarded to underlying conn: err=%v flag=%v", err, tracker.closedWrite)
	}
	// 验证重放的字节与原始 ClientHello 完全一致
	got := make([]byte, len(hello))
	if _, err := io.ReadFull(replay, got); err != nil {
		t.Fatalf("replay read error: %v", err)
	}
	if !bytes.Equal(got, hello) {
		t.Fatalf("replayed ClientHello mismatch")
	}
}

func TestForwardViaCollabHTTP403IsNotTransportError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		br := bufio.NewReader(conn)
		for {
			line, err := br.ReadString('\n')
			if err != nil || line == "\r\n" {
				break
			}
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
	}()

	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	connectedCalled := false
	err = forwardViaCollabWithHook(c2, ln.Addr().String(), "blocked.example.com:443", "com.demo.app", nil, func() {
		connectedCalled = true
	})
	if err == nil {
		t.Fatalf("expected 403 rejection error")
	}
	if !connectedCalled {
		t.Fatalf("expected onConnected callback when desktop proxy replied with valid HTTP status")
	}
	if isCollabTransportError(err) {
		t.Fatalf("HTTP 403 from desktop gateway must not be classified as CollabTransportError: %v", err)
	}
}

func TestNormalizeDNSListAndCollabSelfBypass(t *testing.T) {
	list := normalizeDNSList("127.0.0.1,10.215.0.1,192.168.1.1", []string{"192.168.1.1", "8.8.8.8:53"})
	if len(list) < 3 {
		t.Fatalf("unexpected dns list: %v", list)
	}
	if list[0] != "192.168.1.1:53" || list[1] != "8.8.8.8:53" {
		t.Fatalf("dns ordering/filtering wrong: %v", list)
	}
	for _, ep := range list {
		if strings.HasPrefix(ep, "127.") || strings.HasPrefix(ep, "10.215.0.") {
			t.Fatalf("loopback or tun gateway leaked into DNS upstreams: %v", list)
		}
	}

	b := &Bridge{
		mode:         ModeCollaborative,
		collabAddr:   "192.168.1.10:9000",
		collabHost:   "192.168.1.10",
		collabPort:   9000,
		collabCtrlPt: 9001,
	}
	if !b.isCollabSelfTarget("192.168.1.10", 9000) {
		t.Fatalf("desktop proxy port must be exempted from collab loop")
	}
	if !b.isCollabSelfTarget("192.168.1.10", 9001) {
		t.Fatalf("desktop control port must be exempted from collab loop")
	}
	if b.isCollabSelfTarget("192.168.1.10", 8080) {
		t.Fatalf("other local dev service port on desktop must still be captured")
	}
}

func TestWindowsTUNLoopPreventionAndBypassCIDRs(t *testing.T) {
	list := normalizeDNSList("198.18.0.1,fd18:7169:6e67::1,223.5.5.5", nil)
	for _, ep := range list {
		if strings.HasPrefix(ep, "198.18.") || strings.Contains(ep, "fd18:7169:6e67") {
			t.Fatalf("Windows TUN gateway IP leaked into DNS upstreams: %v", list)
		}
	}

	b := &Bridge{
		bypassNets: compileBypassCIDRs([]string{"10.0.0.0/8", "192.168.0.0/16", "fe80::/10"}),
	}
	if !b.shouldBypassIP("192.168.31.100") {
		t.Fatalf("expected private LAN IPv4 to match BypassCIDRs")
	}
	if !b.shouldBypassIP("fe80::1") {
		t.Fatalf("expected link-local IPv6 to match BypassCIDRs")
	}
	if b.shouldBypassIP("1.1.1.1") {
		t.Fatalf("expected public IPv4 NOT to match BypassCIDRs")
	}
}
