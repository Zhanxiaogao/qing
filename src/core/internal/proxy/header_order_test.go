package proxy

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2/hpack"
)

func TestHeadersToSliceOrdered(t *testing.T) {
	h := http.Header{
		"Z-First":    {"1"},
		"A-Second":   {"2"},
		"Set-Cookie": {"c1=v1", "c2=v2"},
		"M-Added":    {"extra"},
	}
	order := []string{"z-first", "set-cookie", "a-second", "set-cookie", "deleted-hdr"}
	got := headersToSliceOrdered(h, order)
	want := [][2]string{
		{"Z-First", "1"},
		{"Set-Cookie", "c1=v1"},
		{"A-Second", "2"},
		{"Set-Cookie", "c2=v2"},
		{"M-Added", "extra"},
	}
	if len(got) != len(want) {
		t.Fatalf("len=%d, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("idx %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	// 空 order 回落到字母序
	fallback := headersToSliceOrdered(http.Header{"Z-B": {"1"}, "A-A": {"2"}}, nil)
	if len(fallback) != 2 || fallback[0][0] != "A-A" || fallback[1][0] != "Z-B" {
		t.Fatalf("fallback unexpected: %+v", fallback)
	}
}

func TestReadHTTP1RequestOrderedKeepAlive(t *testing.T) {
	raw := "" +
		"POST /one HTTP/1.1\r\n" +
		"Host: example.com\r\n" +
		"Z-Custom: 1\r\n" +
		"A-Custom: 2\r\n" +
		"Content-Length: 5\r\n" +
		"\r\n" +
		"hello" +
		"GET /two HTTP/1.1\r\n" +
		"X-Second: s\r\n" +
		"Host: example.com\r\n" +
		"\r\n"

	pr := &prependReader{r: strings.NewReader(raw)}
	br := bufio.NewReader(pr)

	req1, order1, err := readHTTP1RequestOrdered(br, pr)
	if err != nil {
		t.Fatalf("req1 err: %v", err)
	}
	b1, _ := io.ReadAll(req1.Body)
	if string(b1) != "hello" {
		t.Fatalf("req1 body=%q, want hello", string(b1))
	}
	want1 := []string{"Host", "Z-Custom", "A-Custom", "Content-Length"}
	if strings.Join(order1, ",") != strings.Join(want1, ",") {
		t.Fatalf("order1=%v, want %v", order1, want1)
	}

	req2, order2, err := readHTTP1RequestOrdered(br, pr)
	if err != nil {
		t.Fatalf("req2 err: %v", err)
	}
	if req2.URL.Path != "/two" {
		t.Fatalf("req2 path=%q", req2.URL.Path)
	}
	want2 := []string{"X-Second", "Host"}
	if strings.Join(order2, ",") != strings.Join(want2, ",") {
		t.Fatalf("order2=%v, want %v", order2, want2)
	}
}

func TestH1RespOrderConn1xxAndKeepAlive(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	rc := newH1RespOrderConn(c1)
	go func() {
		buf := make([]byte, 256)
		_, _ = c2.Read(buf)
		_, _ = c2.Write([]byte("HTTP/1.1 100 Continue\r\nX-Temp: 1\r\n\r\nHTTP/1.1 200 OK\r\nZ-Resp: z\r\nA-Resp: a\r\nContent-Length: 2\r\n\r\nok"))
		_, _ = c2.Read(buf)
		_, _ = c2.Write([]byte("HTTP/1.1 200 OK\r\nM-Second: m\r\nContent-Length: 2\r\n\r\nh2"))
	}()

	_, _ = rc.Write([]byte("GET /1 HTTP/1.1\r\nHost: t\r\n\r\n"))
	br := bufio.NewReader(rc)
	resp100, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatalf("resp100 err: %v", err)
	}
	resp100.Body.Close()
	if resp100.StatusCode != 100 {
		t.Fatalf("expected 100, got %d", resp100.StatusCode)
	}
	resp1, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatalf("resp1 err: %v", err)
	}
	_, _ = io.ReadAll(resp1.Body)
	resp1.Body.Close()
	got1 := rc.takeRespHeaderOrder()
	if strings.Join(got1, ",") != "Z-Resp,A-Resp,Content-Length" {
		t.Fatalf("got1=%v", got1)
	}

	_, _ = rc.Write([]byte("GET /2 HTTP/1.1\r\nHost: t\r\n\r\n"))
	resp2, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatalf("resp2 err: %v", err)
	}
	_, _ = io.ReadAll(resp2.Body)
	resp2.Body.Close()
	got2 := rc.takeRespHeaderOrder()
	if strings.Join(got2, ",") != "M-Second,Content-Length" {
		t.Fatalf("got2=%v", got2)
	}
}

func TestH2ReqOrderConnDecodeAndMalformedFallback(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	oc := newH2ReqOrderConn(c1)
	var hb bytes.Buffer
	enc := hpack.NewEncoder(&hb)
	for _, kv := range [][2]string{
		{":method", "GET"},
		{":path", "/api/test"},
		{"z-hdr", "1"},
		{"a-hdr", "2"},
		{"m-hdr", "3"},
	} {
		_ = enc.WriteField(hpack.HeaderField{Name: kv[0], Value: kv[1]})
	}
	block := hb.Bytes()
	var frame bytes.Buffer
	frame.WriteString("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")
	// 9-byte HEADERS frame header: len, type=1, flags=END_HEADERS(4), stream=1
	frame.Write([]byte{byte(len(block) >> 16), byte(len(block) >> 8), byte(len(block)), 0x01, 0x04, 0, 0, 0, 1})
	frame.Write(block)
	// 畸形帧紧随其后：PADDED 但长度为 0，应触发静默停用但不影响底层字节读出
	frame.Write([]byte{0, 0, 0, 0x01, 0x08, 0, 0, 0, 3})

	go func() {
		_, _ = c2.Write(frame.Bytes())
		_ = c2.Close()
	}()

	gotBytes, err := io.ReadAll(oc)
	if err != nil {
		t.Fatalf("readAll err: %v", err)
	}
	if !bytes.Equal(gotBytes, frame.Bytes()) {
		t.Fatalf("underlying stream altered")
	}
	order := oc.takeOrder("GET", "/api/test")
	if strings.Join(order, ",") != "z-hdr,a-hdr,m-hdr" {
		t.Fatalf("h2 order=%v", order)
	}
}

func TestProxyPreservesHTTP1HeaderOrderEndToEnd(t *testing.T) {
	// 上游原始 TCP 服务，精确按非字母序返回响应头
	upLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer upLn.Close()
	go func() {
		for {
			c, err := upLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				br := bufio.NewReader(conn)
				req, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				_, _ = io.ReadAll(req.Body)
				_, _ = conn.Write([]byte(
					"HTTP/1.1 200 OK\r\n" +
						"X-Zebra: z\r\n" +
						"X-Alpha: a\r\n" +
						"X-Mid: m\r\n" +
						"Content-Length: 2\r\n" +
						"\r\nok",
				))
			}(c)
		}
	}()

	s := New("127.0.0.1:0", nil)
	// 用非本地域名 + MapLocal 地址映射，避免触发 handlePlainHTTP 的 isLocalHost 透传分支
	s.SetMapLocal("order-test.example.com* -> " + upLn.Addr().String())
	prxLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer prxLn.Close()
	mux := newProtoMuxListener(prxLn, s.socksAcceptorFn())
	srv := newProxyHTTPServer(http.HandlerFunc(s.handle))
	go func() { _ = srv.Serve(mux) }()
	defer srv.Close()

	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	proxyConn, err := net.Dial("tcp", prxLn.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer proxyConn.Close()
	u, _ := url.Parse("http://order-test.example.com/check")
	rawReq := "GET " + u.String() + " HTTP/1.1\r\n" +
		"Host: order-test.example.com\r\n" +
		"Z-Test: 1\r\n" +
		"A-Test: 2\r\n" +
		"M-Test: 3\r\n" +
		"Connection: close\r\n\r\n"
	if _, err := proxyConn.Write([]byte(rawReq)); err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(proxyConn)

	var done *Flow
	deadline := time.After(3 * time.Second)
	for done == nil {
		select {
		case f := <-ch:
			if f != nil && !f.Pending && f.StatusCode == 200 {
				done = f
			}
		case <-deadline:
			t.Fatal("timeout waiting for completed flow")
		}
	}

	full := s.FlowByID(done.ID)
	if full == nil {
		t.Fatalf("FlowByID(%q) missing", done.ID)
	}

	reqKeys := make([]string, 0, len(full.ReqHeaders))
	for _, kv := range full.ReqHeaders {
		if strings.HasSuffix(kv[0], "-Test") {
			reqKeys = append(reqKeys, kv[0])
		}
	}
	if strings.Join(reqKeys, ",") != "Z-Test,A-Test,M-Test" {
		t.Fatalf("ReqHeaders order lost: %v (all=%+v)", reqKeys, full.ReqHeaders)
	}

	respKeys := make([]string, 0, len(full.RespHeaders))
	for _, kv := range full.RespHeaders {
		if strings.HasPrefix(kv[0], "X-") {
			respKeys = append(respKeys, kv[0])
		}
	}
	if strings.Join(respKeys, ",") != "X-Zebra,X-Alpha,X-Mid" {
		t.Fatalf("RespHeaders order lost: %v (all=%+v)", respKeys, full.RespHeaders)
	}
}
