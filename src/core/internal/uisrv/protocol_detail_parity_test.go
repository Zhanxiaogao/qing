package uisrv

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
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	"qing/core/internal/certmgr"
	"qing/core/internal/history"
	"qing/core/internal/proxy"
	"qing/core/internal/testutil"
)

func freeTestPort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("freeTestPort: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func newTestUISrvWithHistory(t *testing.T) (*Server, *proxy.Server, *history.Store) {
	t.Helper()
	dir := t.TempDir()
	cm, err := certmgr.NewManager(dir + "/certs")
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	srv := proxy.New(freeTestPort(t), cm)
	srv.SetCapturing(true)
	hist := history.New(dir + "/history")
	ui := New(srv, cm, Config{
		ProxyType:   "http",
		ListenIP:    "127.0.0.1",
		Port:        0,
		AutoDecrypt: true,
		Capturing:   true,
	})
	ui.hist = hist
	return ui, srv, hist
}

func TestProtocolDetail_SOCKSAndTCPAndUDP(t *testing.T) {
	ui, srv, _ := newTestUISrvWithHistory(t)
	go func() { _ = srv.Start() }()
	defer srv.Shutdown()
	proxyAddr := srv.Addr
	// 等待代理端口就绪
	for i := 0; i < 40; i++ {
		if tc, err := net.DialTimeout("tcp", proxyAddr, 100*time.Millisecond); err == nil {
			_ = tc.Close()
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	// 上游 HTTP 服务
	upHTTP := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/socks-json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"via":"socks","ok":true}`))
		case "/msgpack-octet":
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte{0x81, 0xa1, 'k', 0x01})
		default:
			w.WriteHeader(200)
		}
	}))
	defer upHTTP.Close()
	upAddr := strings.TrimPrefix(upHTTP.URL, "http://")
	upHost, upPortStr, _ := net.SplitHostPort(upAddr)
	var upPort int
	_, _ = fmt.Sscanf(upPortStr, "%d", &upPort)

	// 1) SOCKS5 明文 HTTP
	c5, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	_, _ = c5.Write([]byte{0x05, 0x01, 0x00})
	var g [2]byte
	_, _ = io.ReadFull(c5, g[:])
	ip4 := net.ParseIP(upHost).To4()
	_, _ = c5.Write([]byte{0x05, 0x01, 0x00, 0x01, ip4[0], ip4[1], ip4[2], ip4[3], byte(upPort >> 8), byte(upPort)})
	var rep [10]byte
	_, _ = io.ReadFull(c5, rep[:])
	_, _ = fmt.Fprintf(c5, "GET /socks-json HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", upAddr)
	_, _ = io.ReadAll(c5)
	_ = c5.Close()

	// 2) SOCKS4 明文 HTTP
	c4, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial proxy socks4: %v", err)
	}
	_, _ = c4.Write([]byte{0x04, 0x01, byte(upPort >> 8), byte(upPort), ip4[0], ip4[1], ip4[2], ip4[3], 0x00})
	var rep4 [8]byte
	_, _ = io.ReadFull(c4, rep4[:])
	_, _ = fmt.Fprintf(c4, "GET /socks-json HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", upAddr)
	_, _ = io.ReadAll(c4)
	_ = c4.Close()

	// 3) 小型 application/octet-stream MsgPack 经 HTTP 代理
	cM, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err == nil {
		_, _ = fmt.Fprintf(cM, "GET %s/msgpack-octet HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", upHTTP.URL, upAddr)
		_, _ = io.ReadAll(cM)
		_ = cM.Close()
	}

	// 4) 原始 TCP 隧道（CONNECT）
	tcpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	defer tcpLn.Close()
	go func() {
		conn, err := tcpLn.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 64)
		_, _ = conn.Read(buf)
		_, _ = conn.Write([]byte("+PONG\r\n"))
	}()
	ctcp, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial proxy tcp: %v", err)
	}
	_, _ = fmt.Fprintf(ctcp, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", tcpLn.Addr().String(), tcpLn.Addr().String())
	br := bufio.NewReader(ctcp)
	for {
		line, _ := br.ReadString('\n')
		if line == "\r\n" || line == "\n" || line == "" {
			break
		}
	}
	_, _ = ctcp.Write([]byte("PING\r\n"))
	_, _ = br.ReadString('\n')
	_ = ctcp.Close()

	// 5) SOCKS5 UDP（含 DNS 查询）
	udpSrv, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	defer udpSrv.Close()
	go func() {
		buf := make([]byte, 2048)
		n, addr, err := udpSrv.ReadFromUDP(buf)
		if err != nil || n == 0 {
			return
		}
		_, _ = udpSrv.WriteToUDP([]byte("UDP-RESP-OK"), addr)
	}()
	uPort := udpSrv.LocalAddr().(*net.UDPAddr).Port
	uctrl, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial socks5 udp: %v", err)
	}
	_, _ = uctrl.Write([]byte{0x05, 0x01, 0x00})
	_, _ = io.ReadFull(uctrl, g[:])
	_, _ = uctrl.Write([]byte{0x05, 0x03, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	_, _ = io.ReadFull(uctrl, rep[:])
	bndPort := int(binary.BigEndian.Uint16(rep[8:10]))
	uc, err := net.DialUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0}, &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: bndPort})
	if err != nil {
		t.Fatalf("dial udp relay: %v", err)
	}
	pkt := []byte{0, 0, 0, 1, 127, 0, 0, 1, byte(uPort >> 8), byte(uPort)}
	pkt = append(pkt, []byte("UDP-REQ-PAYLOAD")...)
	_, _ = uc.Write(pkt)
	_ = uc.SetReadDeadline(time.Now().Add(testutil.RelaxUpper(2 * time.Second)))
	rb := make([]byte, 1024)
	_, _ = uc.Read(rb)
	_ = uc.Close()
	_ = uctrl.Close()

	time.Sleep(testutil.RelaxUpper(150 * time.Millisecond))

	flows := srv.Flows()
	var socks5Flow, socks4Flow, tcpFlow, udpFlow, octetFlow *proxy.Flow
	for _, sum := range flows {
		f := srv.FlowByID(sum.ID)
		if f == nil {
			continue
		}
		switch {
		case f.Path == "/socks-json" && f.ProxyProto == "socks5":
			socks5Flow = f
		case f.Path == "/socks-json" && f.ProxyProto == "socks4":
			socks4Flow = f
		case f.Protocol == "TCP":
			tcpFlow = f
		case f.Protocol == "UDP":
			udpFlow = f
		case f.Path == "/msgpack-octet":
			octetFlow = f
		}
	}
	if socks5Flow == nil || !strings.Contains(socks5Flow.RespBody, `"via":"socks"`) {
		t.Fatalf("SOCKS5 HTTP RespBody 缺失: %+v", socks5Flow)
	}
	if socks4Flow == nil || !strings.Contains(socks4Flow.RespBody, `"via":"socks"`) {
		t.Fatalf("SOCKS4 HTTP RespBody 缺失: %+v", socks4Flow)
	}
	if tcpFlow == nil || tcpFlow.TCPChunkCount == 0 {
		t.Fatalf("TCP 隧道未记录分块: %+v", tcpFlow)
	}
	if udpFlow == nil {
		t.Fatalf("UDP 会话未记录")
	}
	if !strings.Contains(udpFlow.ReqBodyFile, "#req") || strings.Contains(udpFlow.RespBodyFile, "#req") {
		t.Fatalf("UDP 请求/响应落盘文件 Key 仍写反: req=%s resp=%s", udpFlow.ReqBodyFile, udpFlow.RespBodyFile)
	}
	reqDec, _ := base64.StdEncoding.DecodeString(udpFlow.ReqBodyBase64)
	respDec, _ := base64.StdEncoding.DecodeString(udpFlow.RespBodyBase64)
	if string(reqDec) != "UDP-REQ-PAYLOAD" || string(respDec) != "UDP-RESP-OK" {
		t.Fatalf("UDP Base64 内容不匹配: req=%q resp=%q", string(reqDec), string(respDec))
	}
	if octetFlow == nil || octetFlow.RespBodyOmitted != "binary_type" {
		t.Fatalf("octet-stream 响应应标记 binary_type: %+v", octetFlow)
	}

	// 验证 /api/flow/{id}/tcp 可达
	reqTCP := httptest.NewRequest("GET", "/api/flow/"+tcpFlow.ID+"/tcp?after=0", nil)
	reqTCP.RemoteAddr = "127.0.0.1:12345"
	rr := httptest.NewRecorder()
	ui.Handler().ServeHTTP(rr, reqTCP)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"chunks"`) {
		t.Fatalf("/api/flow/{id}/tcp 异常: code=%d body=%s", rr.Code, rr.Body.String())
	}
}

func TestHistoryDetail_AllProtocols(t *testing.T) {
	ui, _, hist := newTestUISrvWithHistory(t)

	cborRaw, _ := cbor.Marshal(map[string]any{"ok": true, "n": 7})
	// DoH query for "a.b"
	dohQuery := []byte{0x12, 0x34, 0x01, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 1, 'a', 1, 'b', 0, 0, 1, 0, 1}
	dohResp := append(append([]byte(nil), dohQuery...), 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 30, 0, 4, 1, 2, 3, 4)
	dohResp[2] = 0x81
	dohResp[7] = 1
	protoRaw := []byte{0x0a, 0x02, 'h', 'i'}

	sseJSON, _ := json.Marshal(map[string]any{
		"events":  []proxy.SSEEvent{{Seq: 0, Event: "msg", Data: "hello"}},
		"open":    false,
		"total":   1,
		"dropped": 0,
	})
	tcpJSON, _ := json.Marshal(map[string]any{
		"chunks":   []proxy.TCPChunk{{Seq: 0, Dir: "up", Size: 4, Text: "PING"}},
		"open":     false,
		"total":    1,
		"dropped":  0,
		"appProto": "RESP",
	})

	bid := "hist-all-proto"
	_, _, err := hist.Save(history.SaveInput{
		AppRunID:  bid,
		StartedAt: time.Now().UnixMilli(),
		Reason:    "test",
		Flows: []history.FlowInput{
			{
				Flow: &proxy.Flow{
					ID: "f-sse", Method: "GET", Scheme: "http", Host: "a.test", Path: "/sse",
					StatusCode: 200, IsSSE: true, SSECount: 1, RespContentType: "text/event-stream",
					RespBody: "event: msg\ndata: hello\n\n",
				},
				SSEJSON: sseJSON,
			},
			{
				Flow: &proxy.Flow{
					ID: "f-tcp", Method: "CONNECT", Scheme: "tcp", Host: "a.test", Path: "/",
					Protocol: "TCP", Tunnel: true, TCPChunkCount: 1, AppProto: "RESP",
				},
				TCPJSON: tcpJSON,
			},
			{
				Flow: &proxy.Flow{
					ID: "f-dns", Method: "GET", Scheme: "https", Host: "a.test", Path: "/dns-query",
					URL:             "https://a.test/dns-query?dns=" + base64.RawURLEncoding.EncodeToString(dohQuery),
					StatusCode:      200,
					RespContentType: "application/dns-message",
					RespBodyBase64:  base64.StdEncoding.EncodeToString(dohResp),
				},
			},
			{
				Flow: &proxy.Flow{
					ID: "f-cbor", Method: "POST", Scheme: "http", Host: "a.test", Path: "/cbor",
					StatusCode:      200,
					RespContentType: "application/cbor",
					RespBodyBase64:  base64.StdEncoding.EncodeToString(cborRaw),
				},
			},
			{
				Flow: &proxy.Flow{
					ID: "f-proto", Method: "POST", Scheme: "https", Host: "a.test", Path: "/pb",
					StatusCode:      200,
					RespContentType: "application/x-protobuf",
					RespBodyBase64:  base64.StdEncoding.EncodeToString(protoRaw),
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("hist.Save: %v", err)
	}

	h := ui.Handler()
	checks := []struct {
		path string
		want string
	}{
		{"/api/history/batch/" + bid + "/flow/f-sse/sse", `"hello"`},
		{"/api/history/batch/" + bid + "/flow/f-tcp/tcp", `"PING"`},
		{"/api/history/batch/" + bid + "/flow/f-dns/dns", `"1.2.3.4"`},
		{"/api/history/batch/" + bid + "/flow/f-cbor/cbor?side=resp", `"ok":true`},
	}
	for _, tc := range checks {
		req := httptest.NewRequest("GET", tc.path, nil)
		req.RemoteAddr = "127.0.0.1:12345"
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != 200 || !strings.Contains(rr.Body.String(), tc.want) {
			t.Fatalf("GET %s -> code=%d body=%s", tc.path, rr.Code, rr.Body.String())
		}
	}

	// /api/proto/decode with batchId
	body, _ := json.Marshal(map[string]any{"flowId": "f-proto", "batchId": bid, "side": "resp"})
	req := httptest.NewRequest("POST", "/api/proto/decode", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 200 || !strings.Contains(rr.Body.String(), `"ok":true`) {
		t.Fatalf("POST /api/proto/decode history -> code=%d body=%s", rr.Code, rr.Body.String())
	}
}
