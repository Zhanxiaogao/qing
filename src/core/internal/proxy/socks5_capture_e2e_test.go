package proxy

// SOCKS4/5 全链路端到端测试。
//
// 这些用例刻意走**真实的** SOCKS 握手 + 单端口协议复用 + 隧道主流程，
// 而不是直接调 handleMITMRequest：
// - 证明 0x05/0x04 首字节会被 mux 正确分流；
// - 证明 SOCKS CONNECT 之后确实复用了 HTTP 代理的 MITM / 明文 / 裸 TCP 流水线；
// - 证明 UDP ASSOCIATE 中继、DNS、QUIC 阻断与字节记录都真的生效。

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"qing/core/internal/certmgr"
	"qing/core/internal/socks5"
	"qing/core/internal/testutil"
)

func newSOCKSTestProxy(t *testing.T) (*Server, string) {
	t.Helper()
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr: %v", err)
	}
	s := New("127.0.0.1:0", cm)
	s.maxBodyCapture = 512 * 1024
	// 测试上游自签证书：不校验。
	if s.transport != nil {
		s.transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	if s.transportH2 != nil {
		s.transportH2.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	sk := socks5.New("", cm, s)
	sk.SetTunnelHandler(s)
	s.SetSOCKSAcceptor(sk.ServeConn)
	if err := s.StartBackground("127.0.0.1:0"); err != nil {
		t.Fatalf("StartBackground: %v", err)
	}
	t.Cleanup(s.Stop)
	s.mu.RLock()
	addr := s.ln.Addr().String()
	s.mu.RUnlock()
	return s, addr
}

func socks5Connect(t *testing.T, proxyAddr, target string) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial socks: %v", err)
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		t.Fatalf("greet: %v", err)
	}
	var sel [2]byte
	if _, err := io.ReadFull(c, sel[:]); err != nil || sel[1] != 0x00 {
		t.Fatalf("greet reply=%v err=%v", sel, err)
	}
	host, portStr, err := net.SplitHostPort(target)
	if err != nil {
		t.Fatalf("target: %v", err)
	}
	var port int
	fmt.Sscanf(portStr, "%d", &port)
	req := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			req = append(req, 0x01)
			req = append(req, ip4...)
		} else {
			req = append(req, 0x04)
			req = append(req, ip.To16()...)
		}
	} else {
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	var pb [2]byte
	binary.BigEndian.PutUint16(pb[:], uint16(port))
	req = append(req, pb[:]...)
	if _, err := c.Write(req); err != nil {
		t.Fatalf("connect req: %v", err)
	}
	var rep [4]byte
	if _, err := io.ReadFull(c, rep[:]); err != nil {
		t.Fatalf("connect reply: %v", err)
	}
	if rep[1] != 0x00 {
		t.Fatalf("SOCKS5 CONNECT 被拒绝: 0x%02x", rep[1])
	}
	skip := 0
	switch rep[3] {
	case 0x01:
		skip = 4
	case 0x04:
		skip = 16
	case 0x03:
		var l [1]byte
		_, _ = io.ReadFull(c, l[:])
		skip = int(l[0])
	}
	skip += 2
	_, _ = io.CopyN(io.Discard, c, int64(skip))
	_ = c.SetDeadline(time.Time{})
	return c
}

func socks4aConnect(t *testing.T, proxyAddr, host string, port int) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial socks4: %v", err)
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	req := []byte{0x04, 0x01, byte(port >> 8), byte(port), 0, 0, 0, 1}
	req = append(req, 0) // USERID 空
	req = append(req, host...)
	req = append(req, 0)
	if _, err := c.Write(req); err != nil {
		t.Fatalf("socks4 req: %v", err)
	}
	var rep [8]byte
	if _, err := io.ReadFull(c, rep[:]); err != nil {
		t.Fatalf("socks4 reply: %v", err)
	}
	if rep[1] != 0x5a {
		t.Fatalf("SOCKS4 被拒绝: 0x%02x", rep[1])
	}
	_ = c.SetDeadline(time.Time{})
	return c
}

func waitFlowMatch(t *testing.T, s *Server, match func(*Flow) bool) *Flow {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		for _, f := range s.Flows() {
			if match(f) {
				if full := s.FlowByID(f.ID); full != nil {
					return full
				}
				return f
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	for _, f := range s.Flows() {
		t.Logf("flow: id=%s proto=%q proxy=%q method=%s url=%q status=%d err=%q", f.ID, f.Protocol, f.ProxyProto, f.Method, f.URL, f.StatusCode, f.Error)
	}
	t.Fatalf("没有等到匹配的会话")
	return nil
}

func decodeB64(s string) string {
	b, _ := base64.StdEncoding.DecodeString(s)
	return string(b)
}

func TestSinglePortMux_HTTPProxy(t *testing.T) {
	testutil.RequireWildcardBind(t)
	lan := localNonLoopbackIP()
	if lan == "" {
		t.Skip("没有非回环网卡，无法验证 HTTP 代理路径（本地目标会被 isLocalHost 豁免）")
	}
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("mux-http"))
	}))
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	up.Listener = ln
	up.Start()
	defer up.Close()
	s, addr := newSOCKSTestProxy(t)

	target := "http://" + net.JoinHostPort(lan, strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)) + "/mux"
	pu := &url.URL{Scheme: "http", Host: addr}
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
	resp, err := client.Get(target)
	if err != nil {
		t.Fatalf("HTTP through single port: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "mux-http" {
		t.Fatalf("body=%q", body)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.ProxyProto == "http" && strings.Contains(f.URL, "/mux")
	})
	if f.StatusCode != 200 {
		t.Fatalf("状态码=%d", f.StatusCode)
	}
}

func localNonLoopbackIP() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok {
				if ip4 := n.IP.To4(); ip4 != nil && !ip4.IsLoopback() {
					return ip4.String()
				}
			}
		}
	}
	return ""
}

func TestSOCKS5_MITM_HTTP2(t *testing.T) {
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello-h2"))
	}))
	up.EnableHTTP2 = true
	up.StartTLS()
	defer up.Close()
	s, proxyAddr := newSOCKSTestProxy(t)

	tr := &http.Transport{
		ForceAttemptHTTP2: true,
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2", "http/1.1"}},
		DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c := socks5Connect(t, proxyAddr, addr)
			tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2", "http/1.1"}, ServerName: "127.0.0.1"})
			if err := tc.Handshake(); err != nil {
				return nil, err
			}
			return tc, nil
		},
	}
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
	resp, err := client.Get(up.URL + "/h2socks")
	if err != nil {
		t.Fatalf("SOCKS→h2: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "hello-h2" || resp.Proto != "HTTP/2.0" {
		t.Fatalf("proto=%q body=%q", resp.Proto, body)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.ProxyProto == "socks5" && f.Protocol == "HTTP/2" && strings.Contains(f.URL, "/h2socks")
	})
	if f.StatusCode != 200 {
		t.Fatalf("状态码=%d", f.StatusCode)
	}
}

func TestSOCKS5_MITM_HTTP(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello-http"))
	}))
	defer up.Close()
	s, addr := newSOCKSTestProxy(t)

	c := socks5Connect(t, addr, strings.TrimPrefix(up.URL, "http://"))
	defer c.Close()
	_, _ = io.WriteString(c, "GET /x HTTP/1.1\r\nHost: example.test\r\nConnection: close\r\n\r\n")
	raw, _ := io.ReadAll(c)
	if !strings.Contains(string(raw), "hello-http") {
		t.Fatalf("响应不含 upstream body: %q", raw)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.ProxyProto == "socks5" && f.Method == "GET" && strings.Contains(f.URL, "/x")
	})
	if f.StatusCode != 200 {
		t.Fatalf("状态码=%d", f.StatusCode)
	}
}

func TestSOCKS5_MITM_HTTPS(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello-https"))
	}))
	defer up.Close()
	s, addr := newSOCKSTestProxy(t)

	c := socks5Connect(t, addr, strings.TrimPrefix(up.URL, "https://"))
	defer c.Close()
	pool := x509.NewCertPool()
	tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true, ServerName: "127.0.0.1", RootCAs: pool})
	if err := tc.Handshake(); err != nil {
		t.Fatalf("TLS handshake: %v", err)
	}
	_, _ = io.WriteString(tc, "GET /secure HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n")
	raw, _ := io.ReadAll(tc)
	if !strings.Contains(string(raw), "hello-https") {
		t.Fatalf("响应不含 upstream body: %q", raw)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.ProxyProto == "socks5" && f.Scheme == "https" && strings.Contains(f.URL, "/secure")
	})
	if f.StatusCode != 200 {
		t.Fatalf("状态码=%d", f.StatusCode)
	}
}

func TestSOCKS4a_MITM_HTTPS(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello-socks4"))
	}))
	defer up.Close()
	s, addr := newSOCKSTestProxy(t)

	host, portStr, _ := net.SplitHostPort(strings.TrimPrefix(up.URL, "https://"))
	var port int
	fmt.Sscanf(portStr, "%d", &port)
	c := socks4aConnect(t, addr, host, port)
	defer c.Close()
	tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true, ServerName: host})
	if err := tc.Handshake(); err != nil {
		t.Fatalf("TLS handshake: %v", err)
	}
	_, _ = io.WriteString(tc, "GET /s4 HTTP/1.1\r\nHost: "+host+"\r\nConnection: close\r\n\r\n")
	raw, _ := io.ReadAll(tc)
	if !strings.Contains(string(raw), "hello-socks4") {
		t.Fatalf("响应不含 upstream body: %q", raw)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.ProxyProto == "socks4" && strings.Contains(f.URL, "/s4")
	})
	if f.StatusCode != 200 {
		t.Fatalf("状态码=%d", f.StatusCode)
	}
}

func TestSOCKS5_RawTCP_ServerSpeaksFirst(t *testing.T) {
	old := peekTimeout
	peekTimeout = 200 * time.Millisecond
	defer func() { peekTimeout = old }()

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
				_, _ = c.Write([]byte("HELLO\n"))
				buf := make([]byte, 4)
				if _, err := io.ReadFull(c, buf); err == nil {
					_, _ = c.Write(buf)
				}
			}(c)
		}
	}()

	s, addr := newSOCKSTestProxy(t)
	c := socks5Connect(t, addr, ln.Addr().String())
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(4 * time.Second))
	hello := make([]byte, 6)
	if _, err := io.ReadFull(c, hello); err != nil || string(hello) != "HELLO\n" {
		t.Fatalf("server-first greeting=%q err=%v", hello, err)
	}
	_, _ = c.Write([]byte("PING"))
	echo := make([]byte, 4)
	if _, err := io.ReadFull(c, echo); err != nil || string(echo) != "PING" {
		t.Fatalf("echo=%q err=%v", echo, err)
	}
	_ = c.Close()
	f := waitFlowMatch(t, s, func(f *Flow) bool { return f.Protocol == "TCP" && !f.Pending })
	if decodeB64(f.ReqBodyBase64) != "PING" {
		t.Errorf("TCP 请求载荷=%q", decodeB64(f.ReqBodyBase64))
	}
	if decodeB64(f.RespBodyBase64) != "HELLO\nPING" {
		t.Errorf("TCP 响应载荷=%q", decodeB64(f.RespBodyBase64))
	}
}

func TestSOCKS5_UDP_Associate_EchoAndDNS(t *testing.T) {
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

	s, proxyAddr := newSOCKSTestProxy(t)
	ctrl, relayAddr, sock := socks5UDPAssociate(t, proxyAddr)
	defer ctrl.Close()
	defer sock.Close()

	payload := []byte("udp-hello")
	pkt := makeSOCKS5UDPDatagram("127.0.0.1", echo.LocalAddr().(*net.UDPAddr).Port, payload)
	if _, err := sock.WriteToUDP(pkt, relayAddr); err != nil {
		t.Fatalf("write udp: %v", err)
	}
	buf := make([]byte, 2048)
	_ = sock.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, _, err := sock.ReadFromUDP(buf)
	if err != nil {
		t.Fatalf("read udp reply: %v", err)
	}
	_, _, got, ok := parseSOCKS5UDPDatagram(buf[:n])
	if !ok || string(got) != string(payload) {
		t.Fatalf("UDP 回包=%q ok=%v", got, ok)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool { return f.Protocol == "UDP" && f.ServerPort != 53 && f.ReqSize > 0 })
	if f.ReqSize < len(payload) {
		t.Errorf("UDP 请求字节=%d", f.ReqSize)
	}
}

func TestSOCKS5_QUIC_Blocked(t *testing.T) {
	// 一个真实的 UDP 目标：如果 QUIC 没被拦，它会收到数据报。
	dst, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	dstPort := dst.LocalAddr().(*net.UDPAddr).Port

	s, proxyAddr := newSOCKSTestProxy(t)
	ctrl, relayAddr, sock := socks5UDPAssociate(t, proxyAddr)
	defer ctrl.Close()
	defer sock.Close()

	// 构造一个 QUIC v1 长包头：0xC0 + version(1) + DCID len 8 + DCID 8 + SCID len 8 + SCID 8 + payload
	pkt := []byte{0xc0, 0, 0, 0, 1, 8}
	pkt = append(pkt, bytes.Repeat([]byte{0xaa}, 8)...)
	pkt = append(pkt, 8)
	pkt = append(pkt, bytes.Repeat([]byte{0xbb}, 8)...)
	pkt = append(pkt, 0xde, 0xad, 0xbe, 0xef)
	if !isQUICPacket(pkt) {
		t.Fatal("测试用的 QUIC 包未被识别")
	}
	udp := makeSOCKS5UDPDatagram("127.0.0.1", dstPort, pkt)
	_, _ = sock.WriteToUDP(udp, relayAddr)

	_ = dst.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
	buf := make([]byte, 2048)
	if n, _, rerr := dst.ReadFromUDP(buf); rerr == nil {
		t.Fatalf("QUIC 包被转发了 %d 字节（应丢弃）", n)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool { return f.Protocol == "QUIC" })
	if !strings.Contains(f.StatusText, "QUIC") {
		t.Errorf("QUIC 会话状态=%q", f.StatusText)
	}
	if f.ReqSize <= 0 {
		t.Errorf("QUIC 会话应记录被丢弃的字节，实际 reqSize=%d", f.ReqSize)
	}
}

func TestSOCKS5_UDP_DNSFlow(t *testing.T) {
	dns, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 53})
	if err != nil {
		t.Skipf("本机 53 端口不可用，跳过 DNS 集成用例: %v", err)
	}
	defer dns.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := dns.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = dns.WriteToUDP(buf[:n], addr)
		}
	}()

	s, proxyAddr := newSOCKSTestProxy(t)
	ctrl, relayAddr, sock := socks5UDPAssociate(t, proxyAddr)
	defer ctrl.Close()
	defer sock.Close()

	q := []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0}
	for _, label := range []string{"example", "com"} {
		q = append(q, byte(len(label)))
		q = append(q, label...)
	}
	q = append(q, 0, 0, 1, 0, 1)
	if _, err := sock.WriteToUDP(makeSOCKS5UDPDatagram("127.0.0.1", 53, q), relayAddr); err != nil {
		t.Fatal(err)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.Scheme == "dns" && strings.Contains(f.URL, "example.com")
	})
	if f.ServerPort != 53 {
		t.Errorf("DNS 会话端口=%d", f.ServerPort)
	}
}

func TestParseDNSName(t *testing.T) {
	// 一个最小的 DNS 查询：example.com A
	q := []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0}
	for _, label := range []string{"example", "com"} {
		q = append(q, byte(len(label)))
		q = append(q, label...)
	}
	q = append(q, 0, 0, 1, 0, 1)
	if got := parseDNSName(q); got != "example.com" {
		t.Fatalf("parseDNSName=%q", got)
	}
}

func TestQUICDetector(t *testing.T) {
	v1 := []byte{0xc0, 0, 0, 0, 1, 8}
	v1 = append(v1, bytes.Repeat([]byte{1}, 8)...)
	v1 = append(v1, 8)
	v1 = append(v1, bytes.Repeat([]byte{2}, 8)...)
	if !isQUICPacket(v1) {
		t.Error("v1 未识别")
	}
	v2 := append([]byte{}, v1...)
	v2[4] = 0xcf
	v2[3] = 0x43
	v2[2] = 0x33
	v2[1] = 0x6b
	if !isQUICPacket(v2) {
		t.Error("v2 未识别")
	}
	if isQUICPacket([]byte{0x00, 0, 0, 0, 1, 8, 8}) {
		t.Error("短包头被误判")
	}
	if isQUICPacket([]byte{0xc0, 0, 0, 0, 2, 8, 8}) {
		t.Error("未知版本被误判")
	}
}

func socks5UDPAssociate(t *testing.T, proxyAddr string) (net.Conn, *net.UDPAddr, *net.UDPConn) {
	t.Helper()
	c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial socks: %v", err)
	}
	_, _ = c.Write([]byte{0x05, 0x01, 0x00})
	var sel [2]byte
	_, _ = io.ReadFull(c, sel[:])
	_, _ = c.Write([]byte{0x05, 0x03, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	var hdr [4]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil || hdr[1] != 0x00 {
		t.Fatalf("UDP ASSOCIATE 被拒绝: %v 0x%02x", err, hdr[1])
	}
	var ip net.IP
	switch hdr[3] {
	case 0x01:
		b := make([]byte, 4)
		_, _ = io.ReadFull(c, b)
		ip = net.IP(b)
	case 0x04:
		b := make([]byte, 16)
		_, _ = io.ReadFull(c, b)
		ip = net.IP(b)
	case 0x03:
		var l [1]byte
		_, _ = io.ReadFull(c, l[:])
		b := make([]byte, int(l[0]))
		_, _ = io.ReadFull(c, b)
		if parsed := net.ParseIP(string(b)); parsed != nil {
			ip = parsed
		}
	}
	var pb [2]byte
	_, _ = io.ReadFull(c, pb[:])
	port := binary.BigEndian.Uint16(pb[:])
	if ip == nil || ip.IsUnspecified() {
		ip = net.IPv4(127, 0, 0, 1)
	}
	relayAddr := &net.UDPAddr{IP: ip, Port: int(port)}
	sock, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("client udp socket: %v", err)
	}
	return c, relayAddr, sock
}

// ---------- 先拨号----------

// 目标拒绝时必须回真正的 REP 码（0x05），而不是「先 0x00 再被 reset」。
func TestSOCKS5_DialFailureReturnsReplyCode(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // 端口已关闭 ⇒ 连接会被拒绝

	_, proxyAddr := newSOCKSTestProxy(t)
	c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	_, _ = c.Write([]byte{0x05, 0x01, 0x00})
	var sel [2]byte
	_, _ = io.ReadFull(c, sel[:])
	host, portStr, _ := net.SplitHostPort(addr)
	var port int
	fmt.Sscanf(portStr, "%d", &port)
	req := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil {
		req = append(req, 0x01)
		req = append(req, ip.To4()...)
	} else {
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	var pb [2]byte
	binary.BigEndian.PutUint16(pb[:], uint16(port))
	req = append(req, pb[:]...)
	_, _ = c.Write(req)
	var rep [4]byte
	if _, err := io.ReadFull(c, rep[:]); err != nil {
		t.Fatalf("读应答失败: %v", err)
	}
	if rep[1] != 0x05 {
		t.Fatalf("目标拒绝时应回 0x05(connection refused)，实际 0x%02x", rep[1])
	}
}

// banner-first 的协议不能白等 peekTimeout（默认 2s）。这里不缩短 peekTimeout，
// 直接量「从 CONNECT 到收到 banner」的耗时。
func TestSOCKS5_BannerFirst_NoLongWait(t *testing.T) {
	oldPeek := peekTimeout
	peekTimeout = testutil.RelaxUpper(oldPeek)
	defer func() { peekTimeout = oldPeek }()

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
				_, _ = c.Write([]byte("BANNER\n"))
				_, _ = io.Copy(io.Discard, c)
			}(c)
		}
	}()

	_, proxyAddr := newSOCKSTestProxy(t)
	start := time.Now()
	c := socks5Connect(t, proxyAddr, ln.Addr().String())
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(testutil.RelaxUpper(3 * time.Second)))
	buf := make([]byte, 7)
	if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "BANNER\n" {
		t.Fatalf("banner=%q err=%v", buf, err)
	}
	elapsed := time.Since(start)
	limit := testutil.RelaxUpper(time.Second)
	if elapsed > limit {
		t.Fatalf("banner-first 等了 %v（上限 %v，应远小于 peekTimeout=%v）", elapsed, limit, peekTimeout)
	}
}

// 先拨号的那条连接必须被盲转发/裸 TCP 分支复用：目标侧只应看到 1 次 accept。
func TestSOCKS5_PreDialConnectionIsReused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var accepts int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			atomic.AddInt32(&accepts, 1)
			go func(c net.Conn) {
				defer c.Close()
				_, _ = c.Write([]byte("HELLO\n"))
				_, _ = io.Copy(io.Discard, c)
			}(c)
		}
	}()

	_, proxyAddr := newSOCKSTestProxy(t)
	c := socks5Connect(t, proxyAddr, ln.Addr().String())
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 6)
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("读 banner 失败: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	if n := atomic.LoadInt32(&accepts); n != 1 {
		t.Fatalf("目标侧 accept 次数=%d，期望 1（预建连接必须复用，不能拨两次）", n)
	}
}

// 慢首包客户端仍然要能 MITM，且不能被 banner 探测拖慢。
func TestSOCKS5_SlowClientStillMITM(t *testing.T) {
	oldPeek := peekTimeout
	peekTimeout = testutil.RelaxUpper(oldPeek)
	defer func() { peekTimeout = oldPeek }()

	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("slow-ok"))
	}))
	defer up.Close()
	s, proxyAddr := newSOCKSTestProxy(t)

	c := socks5Connect(t, proxyAddr, strings.TrimPrefix(up.URL, "https://"))
	defer c.Close()

	// 首字节故意晚到（400ms）：TLS 客户端在慢设备/弱网下可能这样。
	// 本轮嗅探已改成两端并发，慢首包不再被 banner 探测拖慢；这条用例守的是「别退化成串行」。
	time.Sleep(400 * time.Millisecond)

	start := time.Now()
	tc := tls.Client(c, &tls.Config{InsecureSkipVerify: true, ServerName: "127.0.0.1"})
	if err := tc.Handshake(); err != nil {
		t.Fatalf("TLS 握手失败: %v", err)
	}
	_, _ = io.WriteString(tc, "GET /slow HTTP/1.1\r\nHost: 127.0.0.1\r\nConnection: close\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(tc), &http.Request{Method: http.MethodGet})
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("状态码=%d", resp.StatusCode)
	}
	limit := testutil.RelaxUpper(1500 * time.Millisecond)
	if elapsed := time.Since(start); elapsed > limit {
		t.Fatalf("慢首包路径耗时 %v（上限 %v，不应被 banner 探测拖慢）", elapsed, limit)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.ProxyProto == "socks5" && strings.Contains(f.URL, "/slow") && !f.Pending
	})
	if f.StatusCode != 200 {
		t.Fatalf("会话状态码=%d", f.StatusCode)
	}
}

// 慢 banner（服务端 accept 后几百毫秒才发问候）不能被客户端探测拖到 2s。
func TestSOCKS5_SlowBannerStillFast(t *testing.T) {
	oldPeek := peekTimeout
	peekTimeout = testutil.RelaxUpper(oldPeek)
	defer func() { peekTimeout = oldPeek }()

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
				time.Sleep(400 * time.Millisecond) // 模拟 vsftpd 反解 / sshd UseDNS
				_, _ = c.Write([]byte("LATE\n"))
				_, _ = io.Copy(io.Discard, c)
			}(c)
		}
	}()

	_, proxyAddr := newSOCKSTestProxy(t)
	start := time.Now()
	c := socks5Connect(t, proxyAddr, ln.Addr().String())
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(testutil.RelaxUpper(3 * time.Second)))
	buf := make([]byte, 5)
	if _, err := io.ReadFull(c, buf); err != nil || string(buf) != "LATE\n" {
		t.Fatalf("banner=%q err=%v", buf, err)
	}
	limit := testutil.RelaxSlack(400*time.Millisecond, 800*time.Millisecond)
	if elapsed := time.Since(start); elapsed > limit {
		t.Fatalf("慢 banner 等了 %v（上限 %v，两端并发读应约 400ms）", elapsed, limit)
	}
}

// 客户端先说话、服务端也吐了 banner：两边的字节都不能丢（裸 TCP 分支要补发 banner）。
func TestSOCKS5_BothSpeakFirst_NoByteLoss(t *testing.T) {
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
				_, _ = c.Write([]byte("SRV\n"))
				_, _ = io.Copy(c, c)
			}(c)
		}
	}()

	_, proxyAddr := newSOCKSTestProxy(t)
	c := socks5Connect(t, proxyAddr, ln.Addr().String())
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(4 * time.Second))

	// 立刻说话（与服务端 banner 竞争），首字节不是 TLS/HTTP ⇒ 裸 TCP。
	if _, err := c.Write([]byte("CLI\n")); err != nil {
		t.Fatal(err)
	}
	want := "SRV\nCLI\n"
	buf := make([]byte, len(want))
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("读失败（banner 或回显被丢）: %v", err)
	}
	if string(buf) != want {
		t.Fatalf("收到 %q，期望 %q（banner 必须先到，回显随后）", buf, want)
	}
}
