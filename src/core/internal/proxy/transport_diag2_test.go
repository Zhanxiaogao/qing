package proxy

// 传输通道诊断：明文代理路径 / 上传 / 并发 / WebSocket。

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// startProxy 把 s.handle 挂到一个真实 http.Server 上，返回可用的代理地址。
// 只有走真实 server 才能验证「ResponseWriter 的缓冲/Flush 行为」——
// ResponseRecorder 不会分块、也不会 flush，测不出流式问题。
func startProxy(t *testing.T, s *Server) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(s.handle)}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().String()
}

func proxyClient(t *testing.T, proxyAddr string) *http.Client {
	t.Helper()
	pu := &url.URL{Scheme: "http", Host: proxyAddr}
	return &http.Client{
		// 收紧到 8s：流式/缓冲类缺陷要快速暴露，不要白等 30 秒
		Timeout: 8 * time.Second,
		Transport: &http.Transport{
			Proxy:               http.ProxyURL(pu),
			DisableCompression:  true,
			MaxIdleConnsPerHost: 32,
		},
	}
}

// ---------- 7. 明文代理路径：大文件下载 ----------

func TestTransport_PlainHTTP_LargeDownload(t *testing.T) {
	payload := bigBody(3 << 20)
	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		_, _ = w.Write(payload)
	})
	addr := startProxy(t, s)

	resp, err := proxyClient(t, addr).Get("http://example.com/big.bin")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	got, rerr := io.ReadAll(resp.Body)
	if rerr != nil {
		t.Fatalf("读下载内容失败（通道被中断）: %v；已收到 %d/%d", rerr, len(got), len(payload))
	}
	if len(got) != len(payload) {
		t.Fatalf("收到 %d 字节，期望 %d", len(got), len(payload))
	}
}

// ---------- 8. 明文代理路径：chunked（未知长度）下载 ----------

func TestTransport_PlainHTTP_ChunkedDownload(t *testing.T) {
	payload := bigBody(2 << 20)
	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		fl, _ := w.(http.Flusher)
		for i := 0; i < len(payload); i += 64 * 1024 {
			end := i + 64*1024
			if end > len(payload) {
				end = len(payload)
			}
			_, _ = w.Write(payload[i:end])
			if fl != nil {
				fl.Flush()
			}
		}
	})
	addr := startProxy(t, s)

	resp, err := proxyClient(t, addr).Get("http://example.com/stream.bin")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	got, rerr := io.ReadAll(resp.Body)
	if rerr != nil {
		t.Fatalf("读下载内容失败: %v；已收到 %d/%d", rerr, len(got), len(payload))
	}
	if len(got) != len(payload) {
		t.Fatalf("收到 %d 字节，期望 %d", len(got), len(payload))
	}
}

// ---------- 9. 明文代理路径：流式必须即时送达（Flush）----------

func TestTransport_PlainHTTP_StreamingFlushesIncrementally(t *testing.T) {
	release := make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(release) })

	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: first\n\n")
		if fl != nil {
			fl.Flush()
		}
		<-release
		_, _ = io.WriteString(w, "data: second\n\n")
		if fl != nil {
			fl.Flush()
		}
	})
	addr := startProxy(t, s)

	resp, err := proxyClient(t, addr).Get("http://example.com/sse")
	if err != nil {
		once.Do(func() { close(release) })
		t.Fatalf("上游已 Flush 第一段，代理却在 8 秒内连响应头都没送到客户端: %v\n"+
			"→ 明文路径缺 Flush，响应被 ResponseWriter 缓冲在 4KB 里", err)
	}
	defer resp.Body.Close()

	want := "data: first\n\n"
	buf := make([]byte, len(want))
	ch := make(chan error, 1)
	go func() {
		_, rerr := io.ReadFull(resp.Body, buf)
		ch <- rerr
	}()
	select {
	case rerr := <-ch:
		if rerr != nil {
			t.Fatalf("第一段流式数据没读到: %v", rerr)
		}
		if string(buf) != want {
			t.Fatalf("第一段内容异常: %q，期望 %q", string(buf), want)
		}
	case <-time.After(3 * time.Second):
		once.Do(func() { close(release) })
		t.Fatal("响应头到了但第一段数据 3 秒内没到 —— 明文路径缺 Flush")
	}
	once.Do(func() { close(release) })
	rest, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(rest), "second") {
		t.Fatalf("第二段缺失: %q", string(rest))
	}
}

// ---------- 10. 并发下载：互不干扰、全部完整 ----------

func TestTransport_ConcurrentDownloadsAllComplete(t *testing.T) {
	const n = 12
	const size = 1 << 20
	payload := bigBody(size)

	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		_, _ = w.Write(payload)
	})
	addr := startProxy(t, s)
	client := proxyClient(t, addr)

	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, err := client.Get(fmt.Sprintf("http://example.com/f%d.bin", i))
			if err != nil {
				errs[i] = err
				return
			}
			defer resp.Body.Close()
			got, rerr := io.ReadAll(resp.Body)
			if rerr != nil {
				errs[i] = fmt.Errorf("读体失败: %w（收到 %d/%d）", rerr, len(got), size)
				return
			}
			if len(got) != size {
				errs[i] = fmt.Errorf("收到 %d 字节，期望 %d", len(got), size)
				return
			}
			if !bytes.Equal(got, payload) {
				errs[i] = fmt.Errorf("正文不一致")
			}
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil {
			t.Fatalf("并发下载 #%d 失败: %v", i, e)
		}
	}
}

// ---------- 11. 上传：Expect: 100-continue 必须被代理应答 ----------
//
// 模拟「先发头、等 100 Continue 再发体」的客户端（curl 对大 body 默认如此）。
// 若代理不回应 100，客户端会一直等 → 上传卡死。
func TestTransport_MITM_RespondsToExpectContinue(t *testing.T) {
	const bodyLen = 64 * 1024
	body := bigBody(bodyLen)

	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	})

	proxySide, clientSide := pairConns(t)
	defer clientSide.Close()

	head := fmt.Sprintf("POST /up HTTP/1.1\r\nHost: example.com\r\n"+
		"Content-Type: application/octet-stream\r\nContent-Length: %d\r\n"+
		"Expect: 100-continue\r\n\r\n", bodyLen)
	if _, err := clientSide.Write([]byte(head)); err != nil {
		t.Fatalf("write head: %v", err)
	}

	// 方向很关键：请求头由「客户端侧」写出 → 到达「代理侧」。
	// 所以 req 的头从内存读起，**体必须接在代理侧 socket 上**（客户端等 100 才发体）。
	req, err := http.ReadRequest(bufio.NewReader(io.MultiReader(
		bytes.NewReader([]byte(head)), proxySide)))
	if err != nil {
		t.Fatalf("ReadRequest: %v", err)
	}

	got100 := make(chan bool, 1)
	go func() {
		_ = clientSide.SetReadDeadline(time.Now().Add(4 * time.Second))
		pb := make([]byte, 4096)
		n, rerr := clientSide.Read(pb)
		if rerr != nil {
			got100 <- false
			return
		}
		ok := strings.Contains(string(pb[:n]), "100")
		got100 <- ok
		if ok {
			_, _ = clientSide.Write(body)
		}
	}()

	proxyDone := make(chan struct{})
	go func() {
		defer close(proxyDone)
		// br 传 nil：本用例不涉及 ws 升级
		s.handleMITMRequest(proxySide, req, "example.com:443", nil, "")
	}()

	select {
	case ok := <-got100:
		if !ok {
			t.Fatal("代理未回 100 Continue —— 客户端会一直等，上传卡死")
		}
	case <-time.After(6 * time.Second):
		t.Fatal("代理 6 秒内既没回 100 Continue 也没读完请求体 —— 上传通道卡死")
	}
	select {
	case <-proxyDone:
	case <-time.After(8 * time.Second):
		t.Fatal("handleMITMRequest 未返回（上传未完成）")
	}
}

// ---------- 12. 上传：Expect 头不应透传给上游 ----------

func TestTransport_MITM_DoesNotForwardExpectHeaderUpstream(t *testing.T) {
	seenExpect := make(chan string, 1)
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		// 不读 body：上游若不主动发 100，Transport 会白等 ExpectContinueTimeout(1s)
		seenExpect <- r.Header.Get("Expect")
		w.WriteHeader(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "http://example.com/up", strings.NewReader("hello"))
	req.Header.Set("Expect", "100-continue")
	req.Header.Set("Content-Type", "text/plain")

	res := runRaw(t, req, func(c net.Conn) {
		s.handleMITMRequest(c, req, "example.com:443", nil, "")
	})
	if res.protoErr != nil {
		t.Fatalf("%v", res.protoErr)
	}
	select {
	case got := <-seenExpect:
		if got != "" {
			t.Fatalf("Expect 头被透传到上游（%q）—— 会让上传多等一个 ExpectContinueTimeout", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("上游没收到请求")
	}
}

// ---------- 13. 上传：本地直连透传必须带正确的 Content-Length ----------

func TestTransport_PassthroughKeepsContentLength(t *testing.T) {
	const bodyLen = 32 * 1024
	body := bigBody(bodyLen)

	var gotCL int64
	var gotTE []string
	var gotBody int
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCL = r.ContentLength
		gotTE = r.TransferEncoding
		b, _ := io.ReadAll(r.Body)
		gotBody = len(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer up.Close()

	s := newTestServer(512 * 1024)
	stubUpstream(s, up)

	req := httptest.NewRequest(http.MethodPost, "http://example.com/up", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/octet-stream")
	rec := httptest.NewRecorder()
	s.passthroughHTTP(rec, req)

	if gotBody != bodyLen {
		t.Fatalf("上游收到 %d 字节，期望 %d", gotBody, bodyLen)
	}
	if len(gotTE) != 0 {
		t.Fatalf("上游收到分块传输（TransferEncoding=%v）—— Content-Length 丢了，部分服务端会拒绝", gotTE)
	}
	if gotCL != int64(bodyLen) {
		t.Fatalf("上游看到的 ContentLength=%d，期望 %d", gotCL, bodyLen)
	}
}

// ---------- 14. WebSocket：超大帧不得把中继打断 ----------
//
// （去截断）：原 TestTransport_WSPump_LargeFrameDoesNotBreakRelay 已被
// wsmsg_full_test.go 的三条更严断言取代（逐字节一致 + 后续消息照常记录 + 截断帧零丢字节），
// 此处不再重复。

// ---------- 15. T8：逐跳头必须剥离，但 ws 升级所需的 Connection/Upgrade 要留住 ----------

func TestTransport_HopByHopHeaderHandling(t *testing.T) {
	// 普通请求：Connection / Upgrade / Keep-Alive / TE / Trailer / Proxy-* 全部剥掉，
	// Connection 里列出的自定义头也要一并剥掉（RFC 7230 §6.1）。
	h := http.Header{}
	h.Set("Connection", "keep-alive, X-Custom-Hop")
	h.Set("Keep-Alive", "timeout=5")
	h.Set("Te", "trailers")
	h.Set("Trailer", "X-T")
	h.Set("Proxy-Connection", "keep-alive")
	h.Set("Proxy-Authorization", "Basic xxx")
	h.Set("Upgrade", "h2c")
	h.Set("X-Custom-Hop", "should-be-removed")
	h.Set("Authorization", "Bearer keep-me")
	sanitizeRequestHeaders(h, false)

	for _, k := range []string{"Connection", "Keep-Alive", "Te", "Trailer",
		"Proxy-Connection", "Proxy-Authorization", "Upgrade", "X-Custom-Hop"} {
		if v := h.Get(k); v != "" {
			t.Errorf("逐跳头 %s 未被剥离（值为 %q）—— 会被原样转发给上游", k, v)
		}
	}
	if h.Get("Authorization") != "Bearer keep-me" {
		t.Error("端到端头 Authorization 被误删")
	}

	// ws 升级请求：Connection / Upgrade 必须保留，否则握手废掉
	w := http.Header{}
	w.Set("Connection", "Upgrade")
	w.Set("Upgrade", "websocket")
	w.Set("Keep-Alive", "timeout=5")
	sanitizeRequestHeaders(w, true)
	if w.Get("Upgrade") != "websocket" || w.Get("Connection") != "Upgrade" {
		t.Errorf("ws 升级所需的 Connection/Upgrade 被误删：Upgrade=%q Connection=%q",
			w.Get("Upgrade"), w.Get("Connection"))
	}
	if w.Get("Keep-Alive") != "" {
		t.Error("ws 升级请求里的 Keep-Alive 也应当剥掉")
	}

	// 响应侧：Transfer-Encoding / Connection / Keep-Alive 都要剥掉
	r := http.Header{}
	r.Set("Transfer-Encoding", "chunked")
	r.Set("Connection", "close")
	r.Set("Keep-Alive", "timeout=5")
	r.Set("Content-Type", "text/plain")
	stripResponseHopByHop(r)
	for _, k := range []string{"Transfer-Encoding", "Connection", "Keep-Alive"} {
		if r.Get(k) != "" {
			t.Errorf("响应逐跳头 %s 未被剥离", k)
		}
	}
	if r.Get("Content-Type") != "text/plain" {
		t.Error("响应端到端头 Content-Type 被误删")
	}
}

// ---------- 16. T6：101 响应必须透传上游的其余头 ----------

// fakeReadWriter 给 relayWS 伪造「服务器侧双向通道」：写进 buffer，读永远 EOF。
type fakeReadWriter struct{ buf bytes.Buffer }

func (f *fakeReadWriter) Write(p []byte) (int, error) { return f.buf.Write(p) }
func (f *fakeReadWriter) Read([]byte) (int, error)    { return 0, io.EOF }
func (f *fakeReadWriter) Close() error                { return nil }

func TestTransport_RelayWSPassesThroughUpstream101Headers(t *testing.T) {
	var clientOut bytes.Buffer
	srv := &fakeReadWriter{}
	upstreamHeaders := http.Header{}
	upstreamHeaders.Set("Sec-WebSocket-Protocol", "graphql-ws")
	upstreamHeaders.Set("Sec-WebSocket-Extensions", "permessage-deflate")
	upstreamHeaders.Set("Set-Cookie", "sess=abc; Path=/")

	s := newTestServer(512 * 1024)
	s.relayWS(&clientOut, bytes.NewReader(nil), srv, &Flow{ID: "f-ws"}, newWSSession(),
		time.Now(), "Switching Protocols", "acc-key", upstreamHeaders)

	head := clientOut.String()
	// HTTP 头名大小写不敏感（Go 会把 Sec-WebSocket-Protocol 规范化成 Sec-Websocket-Protocol），
	// 断言必须按小写比对，否则会把「正确的透传」误判成失败。
	lower := strings.ToLower(head)
	for _, want := range []string{
		"sec-websocket-protocol: graphql-ws",
		"sec-websocket-extensions: permessage-deflate",
		"set-cookie: sess=abc; path=/",
		"upgrade: websocket",
		"connection: upgrade",
		"sec-websocket-accept: acc-key",
	} {
		if !strings.Contains(lower, want) {
			t.Errorf("101 响应缺少 %q\n实际响应头:\n%s", want, head)
		}
	}
	// 101 不允许带正文 framing
	if strings.Contains(lower, "content-length") || strings.Contains(lower, "transfer-encoding") {
		t.Errorf("101 响应不应带正文 framing 头:\n%s", head)
	}
	// 且不能出现重复的 Upgrade / Connection
	if strings.Count(lower, "upgrade: websocket") != 1 {
		t.Errorf("Upgrade 头重复:\n%s", head)
	}
	if strings.Count(lower, "connection: upgrade") != 1 {
		t.Errorf("Connection 头重复:\n%s", head)
	}
}
