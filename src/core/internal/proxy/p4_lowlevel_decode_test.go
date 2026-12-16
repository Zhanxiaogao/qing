package proxy

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	"golang.org/x/net/dns/dnsmessage"

	"qing/core/internal/certmgr"
)

func buildTestDNSPackets(t *testing.T) (query, resp []byte) {
	t.Helper()
	qName := dnsmessage.MustNewName("api.example.com.")
	qMsg := dnsmessage.Message{
		Header: dnsmessage.Header{ID: 0x1234, RecursionDesired: true},
		Questions: []dnsmessage.Question{
			{Name: qName, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET},
		},
	}
	var err error
	query, err = qMsg.Pack()
	if err != nil {
		t.Fatal(err)
	}
	rMsg := dnsmessage.Message{
		Header: dnsmessage.Header{
			ID:                 0x1234,
			Response:           true,
			RecursionDesired:   true,
			RecursionAvailable: true,
			RCode:              dnsmessage.RCodeSuccess,
		},
		Questions: qMsg.Questions,
		Answers: []dnsmessage.Resource{
			{
				Header: dnsmessage.ResourceHeader{Name: qName, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 300},
				Body:   &dnsmessage.AResource{A: [4]byte{93, 184, 216, 34}},
			},
			{
				Header: dnsmessage.ResourceHeader{Name: qName, Type: dnsmessage.TypeTXT, Class: dnsmessage.ClassINET, TTL: 60},
				Body:   &dnsmessage.TXTResource{TXT: []string{"v=spf1 -all"}},
			},
		},
	}
	resp, err = rMsg.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return query, resp
}

// TestP4_DNS_UDP_TCP_And_DoH 验证 UDP:53、TCP:53(2B前缀) 与 DoH GET 参数 DNS 解码。
func TestP4_DNS_UDP_TCP_And_DoH(t *testing.T) {
	q, r := buildTestDNSPackets(t)

	// 1) UDP 裸报文
	dec := DecodeFlowDNS(q, r, false)
	if dec.Error != "" || dec.Query == nil || dec.Response == nil {
		t.Fatalf("UDP DNS decode failed: %+v", dec)
	}
	if len(dec.Response.Answers) != 2 || dec.Response.Answers[0].Data != "93.184.216.34" || dec.Response.Answers[0].TTL != 300 {
		t.Fatalf("unexpected DNS answers: %+v", dec.Response.Answers)
	}
	if !strings.Contains(dec.Summary, "api.example.com") || !strings.Contains(dec.Summary, "93.184.216.34") {
		t.Fatalf("unexpected DNS summary: %q", dec.Summary)
	}

	// 2) TCP 2 字节长度前缀
	tcpQ := make([]byte, 2+len(q))
	binary.BigEndian.PutUint16(tcpQ[:2], uint16(len(q)))
	copy(tcpQ[2:], q)
	tcpR := make([]byte, 2+len(r))
	binary.BigEndian.PutUint16(tcpR[:2], uint16(len(r)))
	copy(tcpR[2:], r)
	decTCP := DecodeFlowDNS(tcpQ, tcpR, true)
	if decTCP.Response == nil || len(decTCP.Response.Answers) != 2 {
		t.Fatalf("TCP DNS decode failed: %+v", decTCP)
	}

	// 3) DoH GET ?dns=<base64url>
	dohURL := "https://dns.google/dns-query?dns=" + base64.RawURLEncoding.EncodeToString(q)
	gotQ, ok := ExtractDoHQueryParam(dohURL)
	if !ok || !bytes.Equal(gotQ, q) {
		t.Fatalf("ExtractDoHQueryParam failed: ok=%v", ok)
	}
}

// TestP4_RawTCP_LiveStream_Over64KB_And_Spool 验证原始 TCP 突破 64KB 限制、接入 bodyspool 且实时流可用。
func TestP4_RawTCP_LiveStream_Over64KB_And_Spool(t *testing.T) {
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	s.SetSkipLocalhost(false)
	s.SetBodySpool(t.TempDir(), true, 4, 16) // 启用落盘
	proxyAddr := startProxy(t, s)

	// 启动自定义原始 TCP 回显服务
	echoLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer echoLn.Close()
	go func() {
		for {
			c, aerr := echoLn.Accept()
			if aerr != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	// 通过 HTTP CONNECT 隧道发送 128 KiB 原始非 HTTP 二进制数据
	c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	target := echoLn.Addr().String()
	_, _ = fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("CONNECT failed: err=%v resp=%v", err, resp)
	}

	payload := bytes.Repeat([]byte{0x01, 0x02, 0xAB, 0xCD}, 32*1024) // 128 KiB
	go func() {
		_, _ = c.Write(payload)
		if tc, ok := c.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	echoed, err := io.ReadAll(br)
	if err != nil {
		t.Fatalf("read echoed TCP: %v", err)
	}
	if len(echoed) != len(payload) {
		t.Fatalf("echoed %d bytes, want %d", len(echoed), len(payload))
	}

	// 等待 Flow 收尾
	var f *Flow
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, sm := range s.Flows() {
			if sm.Scheme == "tcp" && !sm.Pending {
				f = s.FlowByID(sm.ID)
				break
			}
		}
		if f != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if f == nil {
		t.Fatalf("expected completed TCP flow")
	}
	if f.ReqBodyKept != int64(len(payload)) || f.RespBodyKept != int64(len(payload)) {
		t.Fatalf("expected 128KiB kept (removed 64KB cap), got req=%d resp=%d", f.ReqBodyKept, f.RespBodyKept)
	}
	if f.ReqBodyFile == "" || f.RespBodyFile == "" {
		t.Fatalf("expected bodyspool files recorded for raw TCP, got req=%q resp=%q", f.ReqBodyFile, f.RespBodyFile)
	}
	chunks, open, total, _, _, _ := f.SnapshotTCP(0)
	if open || total == 0 || len(chunks) == 0 {
		t.Fatalf("expected TCP live chunks recorded, open=%v total=%d chunks=%d", open, total, len(chunks))
	}
}

// TestP4_ProtocolSniff_AllAndCBOR 验证 MQTT / Redis / MySQL / SSH / SMTP / FTP 首包嗅探与 CBOR 解码。
func TestP4_ProtocolSniff_AllAndCBOR(t *testing.T) {
	// 1) MQTT 3.1.1 CONNECT + PUBLISH
	mqttConnect := []byte{
		0x10, 18,
		0x00, 0x04, 'M', 'Q', 'T', 'T',
		0x04,       // v3.1.1
		0x02,       // clean session
		0x00, 0x3C, // keepalive 60
		0x00, 0x06, 'q', 'i', 'n', 'g', '0', '1',
	}
	if p, s := SniffRawProtocol(1883, mqttConnect, nil); p != "MQTT" || !strings.Contains(s, "qing01") {
		t.Fatalf("MQTT sniff mismatch: proto=%q sum=%q", p, s)
	}
	mqttPub := []byte{0x30, 13, 0x00, 0x06, 'a', '/', 'b', '/', 'c', '1', 'h', 'e', 'l', 'l', 'o'}
	if sum := summarizeChunkByProto("MQTT", "up", mqttPub); !strings.Contains(sum, "PUBLISH") || !strings.Contains(sum, "a/b/c1") {
		t.Fatalf("MQTT PUBLISH summary mismatch: %q", sum)
	}

	// 2) Redis RESP2
	redisSet := []byte("*3\r\n$3\r\nSET\r\n$3\r\nkey\r\n$5\r\nvalue\r\n")
	if p, s := SniffRawProtocol(6379, redisSet, nil); p != "Redis" || s != "SET key value" {
		t.Fatalf("Redis sniff mismatch: proto=%q sum=%q", p, s)
	}

	// 3) MySQL 握手初包
	mysqlPkt := append([]byte{30, 0, 0, 0, 0x0a}, []byte("8.0.36-MySQL\x00extra-handshake-bytes-123456")...)
	if p, s := SniffRawProtocol(3306, nil, mysqlPkt); p != "MySQL" || !strings.Contains(s, "8.0.36") {
		t.Fatalf("MySQL sniff mismatch: proto=%q sum=%q", p, s)
	}

	// 4) SSH / SMTP / FTP
	if p, _ := SniffRawProtocol(22, nil, []byte("SSH-2.0-OpenSSH_9.6\r\n")); p != "SSH" {
		t.Fatalf("SSH sniff = %q", p)
	}
	if p, _ := SniffRawProtocol(25, nil, []byte("220 mail.example.com ESMTP Postfix\r\n")); p != "SMTP" {
		t.Fatalf("SMTP sniff = %q", p)
	}
	if p, _ := SniffRawProtocol(21, nil, []byte("220 (vsFTPd 3.0.5)\r\n")); p != "FTP" {
		t.Fatalf("FTP sniff = %q", p)
	}

	// 5) CBOR（包含整数键 map，验证能安全序列化成 JSON）
	rawCBOR, err := cbor.Marshal(map[any]any{
		1:      "hello-cbor",
		"tags": []string{"a", "b"},
		"ok":   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	val, err := DecodeCBOR(rawCBOR)
	if err != nil {
		t.Fatalf("DecodeCBOR failed: %v", err)
	}
	jb, err := json.Marshal(val)
	if err != nil || !strings.Contains(string(jb), "hello-cbor") {
		t.Fatalf("CBOR json marshal failed: err=%v json=%s", err, string(jb))
	}
}
