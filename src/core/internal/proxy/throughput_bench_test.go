package proxy

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"golang.org/x/net/http2/hpack"
	"qing/core/internal/certmgr"
)

type countFlusher struct {
	n int
}

func (c *countFlusher) Flush() { c.n++ }

func TestAdaptiveFlusher(t *testing.T) {
	t.Run("streaming_immediate", func(t *testing.T) {
		cf := &countFlusher{}
		af := newAdaptiveFlusher(cf, "text/event-stream; charset=utf-8", -1)
		af.AfterWrite(10)
		af.AfterWrite(10)
		af.AfterWrite(10)
		if cf.n != 3 {
			t.Fatalf("SSE 应逐块 Flush，实际=%d", cf.n)
		}
	})

	t.Run("grpc_immediate", func(t *testing.T) {
		cf := &countFlusher{}
		af := newAdaptiveFlusher(cf, "application/grpc+proto", -1)
		af.AfterWrite(32)
		af.AfterWrite(32)
		if cf.n != 2 {
			t.Fatalf("gRPC 应逐块 Flush，实际=%d", cf.n)
		}
	})

	t.Run("known_length_no_forced_flush", func(t *testing.T) {
		cf := &countFlusher{}
		af := newAdaptiveFlusher(cf, "application/octet-stream", 16<<20)
		for i := 0; i < 64; i++ {
			af.AfterWrite(256 * 1024)
		}
		if cf.n != 0 {
			t.Fatalf("已知长度大响应不应主动 Flush，实际=%d", cf.n)
		}
	})

	t.Run("unknown_length_throttled", func(t *testing.T) {
		cf := &countFlusher{}
		af := newAdaptiveFlusher(cf, "application/octet-stream", -1)
		// 首块立即 Flush 保证 TTFB
		af.AfterWrite(1024)
		if cf.n != 1 {
			t.Fatalf("未知长度首块应立即 Flush，实际=%d", cf.n)
		}
		// 紧接着小块不触发 Flush
		for i := 0; i < 10; i++ {
			af.AfterWrite(1024)
		}
		if cf.n != 1 {
			t.Fatalf("短窗口内小块不应频繁 Flush，实际=%d", cf.n)
		}
		// 累计达到 256KB 后触发一次 Flush
		af.AfterWrite(adaptiveFlushBytes)
		if cf.n != 2 {
			t.Fatalf("达到字节阈值应触发 Flush，实际=%d", cf.n)
		}
	})
}

func TestChunkedWriterMergedOutput(t *testing.T) {
	var dst bytes.Buffer
	cw := newChunkedWriter(&dst)
	if n, err := cw.Write([]byte("hello")); err != nil || n != 5 {
		t.Fatalf("Write hello: n=%d err=%v", n, err)
	}
	if n, err := cw.Write([]byte(" world!")); err != nil || n != 7 {
		t.Fatalf("Write world: n=%d err=%v", n, err)
	}
	if err := cw.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	want := "5\r\nhello\r\n7\r\n world!\r\n0\r\n\r\n"
	if dst.String() != want {
		t.Fatalf("chunked 输出不符:\ngot:  %q\nwant: %q", dst.String(), want)
	}
}

func makeH2Frame(ftype, flags byte, streamID uint32, payload []byte) []byte {
	n := len(payload)
	out := make([]byte, 9+n)
	out[0] = byte(n >> 16)
	out[1] = byte(n >> 8)
	out[2] = byte(n)
	out[3] = ftype
	out[4] = flags
	out[5] = byte(streamID >> 24)
	out[6] = byte(streamID >> 16)
	out[7] = byte(streamID >> 8)
	out[8] = byte(streamID)
	copy(out[9:], payload)
	return out
}

func TestH2ReqOrderConnSkipsDataZeroCopy(t *testing.T) {
	c := newH2ReqOrderConn(nil)
	var hb bytes.Buffer
	enc := hpack.NewEncoder(&hb)
	_ = enc.WriteField(hpack.HeaderField{Name: ":method", Value: "POST"})
	_ = enc.WriteField(hpack.HeaderField{Name: ":path", Value: "/upload"})
	_ = enc.WriteField(hpack.HeaderField{Name: "x-zeta", Value: "1"})
	_ = enc.WriteField(hpack.HeaderField{Name: "x-alpha", Value: "2"})
	hdrFrame := makeH2Frame(0x01, 0x04, 1, hb.Bytes()) // HEADERS + END_HEADERS

	// 构造超大 DATA 帧（600KB > maxH2HeaderBlockBytes=512KB），确认直接跳过且不触发 disableLocked。
	bigData := make([]byte, 600*1024)
	dataFrame := makeH2Frame(0x00, 0x01, 1, bigData)

	var hb2 bytes.Buffer
	enc2 := hpack.NewEncoder(&hb2)
	_ = enc2.WriteField(hpack.HeaderField{Name: ":method", Value: "GET"})
	_ = enc2.WriteField(hpack.HeaderField{Name: ":path", Value: "/after"})
	_ = enc2.WriteField(hpack.HeaderField{Name: "x-second", Value: "ok"})
	_ = enc2.WriteField(hpack.HeaderField{Name: "x-first", Value: "ok"})
	hdrFrame2 := makeH2Frame(0x01, 0x04, 3, hb2.Bytes())

	var wire bytes.Buffer
	wire.WriteString("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")
	wire.Write(hdrFrame)
	wire.Write(dataFrame)
	wire.Write(hdrFrame2)

	// 分成非对齐小块喂入，覆盖跨帧边界与跨 DATA 跳过边界。
	raw := wire.Bytes()
	for off := 0; off < len(raw); off += 4096 {
		end := off + 4096
		if end > len(raw) {
			end = len(raw)
		}
		c.feedH2(raw[off:end])
	}
	if c.disabled.Load() {
		t.Fatal("超大 DATA 帧不应导致 h2ReqOrderConn 被禁用")
	}
	got1 := c.takeOrder("POST", "/upload")
	if len(got1) != 2 || got1[0] != "x-zeta" || got1[1] != "x-alpha" {
		t.Fatalf("第 1 条头序错误: %v", got1)
	}
	got2 := c.takeOrder("GET", "/after")
	if len(got2) != 2 || got2[0] != "x-second" || got2[1] != "x-first" {
		t.Fatalf("跳过大 DATA 帧后第 2 条头序错误: %v", got2)
	}
}

func TestAsyncSpoolWriterBasicAndIntegrity(t *testing.T) {
	dir := t.TempDir()
	sp := newBodySpool()
	sp.Configure(dir, true, 16<<20, 64<<20)

	w := sp.open("f-async-1")
	if w == nil {
		t.Fatal("open 返回 nil")
	}
	chunk := bytes.Repeat([]byte("A"), 128*1024)
	const loops = 16
	for i := 0; i < loops; i++ {
		if n, err := w.Write(chunk); err != nil || n != len(chunk) {
			t.Fatalf("Write %d: n=%d err=%v", i, n, err)
		}
	}
	name, sz, capped, ok := w.Close()
	if !ok || capped || name == "" {
		t.Fatalf("Close 异常: name=%q sz=%d capped=%v ok=%v", name, sz, capped, ok)
	}
	wantSz := int64(len(chunk) * loops)
	if sz != wantSz {
		t.Fatalf("落盘字节不符: got=%d want=%d", sz, wantSz)
	}
	p, exists := sp.Path("f-async-1")
	if !exists {
		t.Fatal("登记表未找到 f-async-1")
	}
	st, err := os.Stat(p)
	if err != nil || st.Size() != wantSz {
		t.Fatalf("文件大小不符: err=%v size=%d", err, st.Size())
	}
}

func startBenchProxy(b *testing.B, up *httptest.Server, wantH2 bool) (*Server, *http.Client) {
	b.Helper()
	cm, err := certmgr.NewManager(b.TempDir())
	if err != nil {
		b.Fatalf("certmgr.NewManager: %v", err)
	}
	s := New("127.0.0.1:0", cm)
	s.SetHTTP2(wantH2)
	s.SetBodySpool(b.TempDir(), true, 64<<20, 256<<20)

	addr := up.Listener.Addr().String()
	pool := x509.NewCertPool()
	pool.AddCert(up.Certificate())
	mkTr := func(forceH2 bool) *http.Transport {
		return &http.Transport{
			ForceAttemptHTTP2:   forceH2,
			TLSClientConfig:     &tls.Config{RootCAs: pool},
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 32,
			ReadBufferSize:      256 * 1024,
			WriteBufferSize:     256 * 1024,
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				c, err := (&net.Dialer{}).DialContext(ctx, network, addr)
				if err == nil && c != nil {
					enableTCPNoDelay(c)
				}
				return c, err
			},
		}
	}
	s.transport = mkTr(false)
	s.transportH2 = mkTr(true)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.Fatalf("listen: %v", err)
	}
	srv := newProxyHTTPServer(http.HandlerFunc(s.handle))
	go func() { _ = srv.Serve(ln) }()
	b.Cleanup(func() {
		_ = ln.Close()
		_ = srv.Close()
	})

	caPool := x509.NewCertPool()
	caPool.AppendCertsFromPEM(cm.CAPEMBytes())
	pu, _ := url.Parse("http://" + ln.Addr().String())
	client := &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			Proxy:               http.ProxyURL(pu),
			ForceAttemptHTTP2:   wantH2,
			TLSClientConfig:     &tls.Config{RootCAs: caPool},
			DisableCompression:  true,
			MaxIdleConnsPerHost: 8,
			ReadBufferSize:      256 * 1024,
			WriteBufferSize:     256 * 1024,
		},
	}
	return s, client
}

func BenchmarkMITMH1Download(b *testing.B) {
	const size = 16 << 20
	payload := bytes.Repeat([]byte("Q"), size)
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", "16777216")
		_, _ = w.Write(payload)
	}))
	defer up.Close()

	_, client := startBenchProxy(b, up, false)
	b.SetBytes(size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp, err := client.Get("https://example.com/file.bin")
		if err != nil {
			b.Fatalf("GET: %v", err)
		}
		n, err := io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if err != nil || n != size {
			b.Fatalf("read body: n=%d err=%v", n, err)
		}
	}
}

func BenchmarkMITMH2Download(b *testing.B) {
	const size = 16 << 20
	payload := bytes.Repeat([]byte("H"), size)
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", "16777216")
		_, _ = w.Write(payload)
	}))
	up.TLS = &tls.Config{NextProtos: []string{"h2", "http/1.1"}}
	up.EnableHTTP2 = true
	up.StartTLS()
	defer up.Close()

	_, client := startBenchProxy(b, up, true)
	b.SetBytes(size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resp, err := client.Get("https://example.com/file.bin")
		if err != nil {
			b.Fatalf("GET: %v", err)
		}
		n, err := io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if err != nil || n != size {
			b.Fatalf("read body: n=%d err=%v", n, err)
		}
	}
}

func BenchmarkMITMH2Upload(b *testing.B) {
	const size = 8 << 20
	payload := bytes.Repeat([]byte("U"), size)
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	up.TLS = &tls.Config{NextProtos: []string{"h2", "http/1.1"}}
	up.EnableHTTP2 = true
	up.StartTLS()
	defer up.Close()

	_, client := startBenchProxy(b, up, true)
	b.SetBytes(size)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		req, _ := http.NewRequest(http.MethodPost, "https://example.com/upload", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/octet-stream")
		resp, err := client.Do(req)
		if err != nil {
			b.Fatalf("POST: %v", err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
}

func BenchmarkH2ReqOrderConnDataSkip(b *testing.B) {
	const frameLen = 16 * 1024
	const frames = 1024 // 16MB
	frame := makeH2Frame(0x00, 0x00, 1, make([]byte, frameLen))
	b.SetBytes(frameLen * frames)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := newH2ReqOrderConn(nil)
		c.feedH2([]byte("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"))
		for j := 0; j < frames; j++ {
			c.feedH2(frame)
		}
	}
}

func BenchmarkAsyncSpoolWrite(b *testing.B) {
	const chunkSize = 256 * 1024
	const chunks = 64 // 16MB
	chunk := bytes.Repeat([]byte("S"), chunkSize)
	dir := b.TempDir()
	sp := newBodySpool()
	sp.Configure(dir, true, 64<<20, 256<<20)

	b.SetBytes(chunkSize * chunks)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := sp.open("bench-spool")
		for j := 0; j < chunks; j++ {
			_, _ = w.Write(chunk)
		}
		_, _, _, _ = w.Close()
	}
}
