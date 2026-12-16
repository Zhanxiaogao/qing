package proxy

// HTTP/2 端到端测试。
//
// 为什么必须端到端：h2 的正确性藏在三处容易自欺的地方 ——
// ① TLS 里的 ALPN 有没有真的协商成 h2（不声明 ALPN 时客户端会「静默回落」，
// 测试看起来全绿，其实压根没走 h2）；
// ② 帧层交给标准库后，我们那次「一次性 listener + Serve」的接法对不对
// （接错的表现是客户端协商到 h2 后被当 h1 解析，报 malformed HTTP request）；
// ③ 上游腿有没有跟着客户端腿走（h1 客户端腿必须留 h1，否则 ws 升级会失败）。
// 所以这里的客户端是**真的**经代理走 CONNECT + TLS + h2 的 http.Client，
// 断言 `resp.Proto == "HTTP/2.0"` 与上游侧看到的协议，而不是只看函数返回值。

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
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

	"qing/core/internal/certmgr"
)

// upServer 起一个上游。
//
// enableHTTP2 决定它是否把 h2 放进 ALPN。**同时保留 http/1.1** —— 这是关键：
// httptest 的 EnableHTTP2=true 会把 NextProtos 设成只有 "h2"，那样服务端会直接拒绝
// http/1.1 客户端（no_application_protocol 握手失败），测出来的就成了「上游不支持 h1」，
// 而不是我们想验的「客户端腿是 h1 时上游回落 h1」。真实世界里支持 h2 的服务端
// 基本都同时支持 http/1.1。
func upServer(t *testing.T, enableHTTP2 bool, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	up := httptest.NewUnstartedServer(h)
	if enableHTTP2 {
		up.TLS = &tls.Config{NextProtos: []string{"h2", "http/1.1"}}
	}
	up.EnableHTTP2 = enableHTTP2
	up.StartTLS()
	t.Cleanup(up.Close)
	return up
}

// newH2Proxy 起一个带**真实 certmgr** 的代理（客户端需要信任 MITM 证书才能完成握手）。
func newH2Proxy(t *testing.T) (*Server, *certmgr.Manager, string) {
	t.Helper()
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := New("127.0.0.1:0", cm)
	s.maxBodyCapture = 512 * 1024
	return s, cm, startProxy(t, s)
}

// useUpstream 把代理的**两份**上游 transport 都指向 up，并信任它的测试证书。
// 两份分别对应「客户端腿 h1 / h2」两种上游策略（见 transportFor）。
//
// ⚠ 这里**不用** `up.Client.Transport.Clone`。`Transport.Clone` 会先把源 transport 的
// h2 配置「定型」（`Clone` 内部会 `onceSetNextProtoDefaults`，把 "h2" 追加进
// TLSClientConfig.NextProtos 并填好 TLSNextProto），克隆体于是仍会对上游说 h2 ——
// 表现为「明明把 ForceAttemptHTTP2 设成 false，上游却回了 h2 帧」，
// 拿到的是 `malformed HTTP response "\x00\x00$\x00..."`（就是 h2 的 SETTINGS 帧）。
// 自己造 transport 反而更清楚：ALPN 说什么、拨到哪里，全在眼前。
func useUpstream(t *testing.T, s *Server, up *httptest.Server) {
	t.Helper()
	addr := up.Listener.Addr().String()
	pool := x509.NewCertPool()
	pool.AddCert(up.Certificate())

	mk := func(forceH2 bool) *http.Transport {
		return &http.Transport{
			ForceAttemptHTTP2: forceH2, // 显式设置：即使同时给了 DialContext / TLSClientConfig 也生效
			TLSClientConfig:   &tls.Config{RootCAs: pool},
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, addr)
			},
		}
	}
	s.transport = mk(false)  // 客户端腿 h1 → 上游锁死 h1
	s.transportH2 = mk(true) // 客户端腿 h2 → 允许上游协商 h2
}

// proxyClientVia 经代理连接的客户端；wantH2 决定它是否与 MITM 协商 h2。
//
// 注意：客户端要真的协商到 h2，必须**同时**满足「自己的 TLSConfig 里没有 NextProtos
// 与 h2 冲突」+「ForceAttemptHTTP2=true」。用 EnableHTTP2=false 的 httptest 上游
// 只能证明上游不支持 h2，与客户端腿无关。
func proxyClientVia(t *testing.T, proxyAddr string, cm *certmgr.Manager, wantH2 bool) *http.Client {
	t.Helper()
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(cm.CAPEMBytes()) {
		t.Fatal("无法把 MITM 根证书加入信任池")
	}
	pu, err := url.Parse("http://" + proxyAddr)
	if err != nil {
		t.Fatalf("解析代理地址: %v", err)
	}
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			Proxy:               http.ProxyURL(pu),
			ForceAttemptHTTP2:   wantH2,
			TLSClientConfig:     &tls.Config{RootCAs: pool},
			DisableCompression:  true,
			MaxIdleConnsPerHost: 8,
		},
	}
}

// seenReq 并发安全地记录「上游实际看到了什么」。
//
// 上游 handler 跑在服务端 goroutine、断言跑在测试 goroutine，两者之间只隔着网络 ——
// 竞态检测器看不见这种同步，直接读写共享变量会被 -race 判成数据竞争。统一走这把锁。
type seenReq struct {
	mu    sync.Mutex
	proto string
	host  string
	path  string
	body  []byte
	clen  int64
	hdr   http.Header
}

func (r *seenReq) note(req *http.Request, body []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.proto, r.host, r.path, r.body, r.clen = req.Proto, req.Host, req.URL.Path, body, req.ContentLength
	r.hdr = req.Header.Clone()
}

func (r *seenReq) get() (proto, host, path string, body []byte, clen int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.proto, r.host, r.path, r.body, r.clen
}

// header 取上游实际收到的某个请求头（并发安全）。
func (r *seenReq) header(name string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.hdr == nil {
		return ""
	}
	return r.hdr.Get(name)
}

// ---------- 1. 基本通路：客户端腿与上游腿都是 h2 ----------

func TestH2_EndToEndBasic(t *testing.T) {
	var seen seenReq
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		seen.note(r, nil)
		w.Header().Set("X-Upstream-Proto", r.Proto)
		_, _ = io.WriteString(w, "hello-from-upstream")
	})

	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	c := proxyClientVia(t, addr, cm, true)
	resp, err := c.Get("https://example.com/hello")
	if err != nil {
		t.Fatalf("经代理请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.Proto != "HTTP/2.0" {
		t.Fatalf("客户端腿协议 = %s，期望 HTTP/2.0（ALPN 没协商成 h2 —— 整条 h2 路径没被走到）", resp.Proto)
	}
	if string(body) != "hello-from-upstream" {
		t.Fatalf("正文 = %q", body)
	}
	gotProto, gotHost, gotPath, _, _ := seen.get()
	if gotProto != "HTTP/2.0" {
		t.Errorf("上游腿协议 = %q，期望 HTTP/2.0（上游应跟随客户端腿走 h2）", gotProto)
	}
	if gotHost != "example.com" {
		t.Errorf("上游收到的 Host = %q，期望 example.com", gotHost)
	}
	if gotPath != "/hello" {
		t.Errorf("上游收到的 path = %q", gotPath)
	}
	if v := resp.Header.Get("X-Upstream-Proto"); v != "HTTP/2.0" {
		t.Errorf("上游响应头 X-Upstream-Proto = %q", v)
	}

	flow := waitFlow(t, ch)
	if flow.Protocol != "HTTP/2" {
		t.Errorf("Flow.Protocol = %q，期望 HTTP/2（界面上要能看到真实协议）", flow.Protocol)
	}
	if flow.ProxyProto != "https" {
		t.Errorf("Flow.ProxyProto = %q", flow.ProxyProto)
	}
	if flow.URL != "https://example.com/hello" {
		t.Errorf("Flow.URL = %q", flow.URL)
	}
	if flow.Host != "example.com" {
		t.Errorf("Flow.Host = %q", flow.Host)
	}
	if flow.StatusCode != 200 {
		t.Errorf("Flow.StatusCode = %d", flow.StatusCode)
	}
}

// ---------- 2. 上游只支持 h1：客户端腿仍 h2，上游自动回落 ----------

func TestH2_ClientH2WithH1OnlyUpstream(t *testing.T) {
	var seen seenReq
	up := upServer(t, false, func(w http.ResponseWriter, r *http.Request) {
		seen.note(r, nil)
		_, _ = io.WriteString(w, "ok")
	})

	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)

	c := proxyClientVia(t, addr, cm, true)
	resp, err := c.Get("https://example.com/x")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(resp.Body)

	if resp.Proto != "HTTP/2.0" {
		t.Fatalf("客户端腿协议 = %s，期望 HTTP/2.0", resp.Proto)
	}
	if proto, _, _, _, _ := seen.get(); proto != "HTTP/1.1" {
		t.Fatalf("上游腿协议 = %q，期望回落到 HTTP/1.1（上游不支持 h2 时必须自动降级，不能报错）", proto)
	}
}

// ---------- 3. h1 客户端腿必须留 h1（即使上游支持 h2）----------

// 这条守着「不把 h1 语义的请求塞进 h2」：ws 升级（Upgrade/101）在 h2 里根本不存在，
// 一旦上错腿，ws 会既抓不到也连不上。
func TestH1_ClientLegStaysH1EvenIfUpstreamSupportsH2(t *testing.T) {
	var seen seenReq
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		seen.note(r, nil)
		_, _ = io.WriteString(w, "ok")
	})

	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	c := proxyClientVia(t, addr, cm, false) // 客户端不愿协商 h2
	resp, err := c.Get("https://example.com/x")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.Proto != "HTTP/1.1" {
		t.Fatalf("客户端腿协议 = %s，期望 HTTP/1.1", resp.Proto)
	}
	if proto, _, _, _, _ := seen.get(); proto != "HTTP/1.1" {
		t.Fatalf("上游腿协议 = %q，期望 HTTP/1.1（客户端腿是 h1 时上游必须也留 h1）；客户端拿到 status=%d body=%q；代理侧错误=%q",
			proto, resp.StatusCode, body, waitFlow(t, ch).Error)
	}
}

// ---------- 4. 关闭 HTTP/2：不声明 ALPN，客户端静默回落到 h1 ----------

func TestH2_DisabledFallsBackToHTTP1(t *testing.T) {
	var seen seenReq
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		seen.note(r, nil)
		_, _ = io.WriteString(w, "ok")
	})

	s, cm, addr := newH2Proxy(t)
	s.SetHTTP2(false)
	useUpstream(t, s, up)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	c := proxyClientVia(t, addr, cm, true) // 客户端仍然愿意协商 h2
	resp, err := c.Get("https://example.com/x")
	if err != nil {
		t.Fatalf("关闭 h2 后请求失败（不应影响可用性）: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.Proto != "HTTP/1.1" {
		t.Fatalf("关闭 h2 后客户端腿协议 = %s，期望 HTTP/1.1", resp.Proto)
	}
	if proto, _, _, _, _ := seen.get(); proto != "HTTP/1.1" {
		t.Fatalf("关闭 h2 后上游腿协议 = %q，期望 HTTP/1.1；客户端拿到 status=%d body=%q；代理侧错误=%q",
			proto, resp.StatusCode, body, waitFlow(t, ch).Error)
	}
	if s.HTTP2Enabled() {
		t.Fatal("SetHTTP2(false) 未生效：HTTP2Enabled 仍为 true")
	}
}

// ---------- 5. 多路复用：多条流共用一条连接 ----------

func TestH2_MultiplexedOnOneConnection(t *testing.T) {
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})
	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	c := proxyClientVia(t, addr, cm, true)

	const n = 8
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			resp, err := c.Get(fmt.Sprintf("https://example.com/mux/%d", i))
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			b, _ := io.ReadAll(resp.Body)
			if string(b) != "ok" {
				errs <- fmt.Errorf("流 %d 正文 = %q", i, b)
				return
			}
			if resp.Proto != "HTTP/2.0" {
				errs <- fmt.Errorf("流 %d 协议 = %s", i, resp.Proto)
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}

	connIDs := map[int]int{}
	streamIDs := map[int]bool{}
	for i := 0; i < n; i++ {
		var f *Flow
		for {
			f = waitFlow(t, ch)
			// ：新增「TLS 建连后无请求」隧道行（可见性兜底）。
			// 空闲/预连接不是本用例要测的 h2 请求，StreamID/ConnID 对它没有意义，跳过。
			if !f.Tunnel {
				break
			}
		}
		connIDs[f.ConnID]++
		if streamIDs[f.StreamID] {
			t.Fatalf("StreamID 重复: %d（h2 的流 ID 应当是互不相同的奇数）", f.StreamID)
		}
		streamIDs[f.StreamID] = true
		if f.StreamID%2 == 0 {
			t.Errorf("h2 客户端发起的 StreamID 应为奇数，实际 %d", f.StreamID)
		}
	}
	if len(connIDs) != 1 {
		t.Fatalf("期望 %d 条流共用 1 条连接（多路复用），实际 %d 条: %v", n, len(connIDs), connIDs)
	}
}

// ---------- 6. 未知长度的上传（h2 用 DATA 帧、无 content-length）----------

// 这条同时守着「边转发边捕获」在 h2 路径上不丢数据：
// 长度未知时走 bodyCaptureReader 旁听分支，转发的是读到的字节本身。
func TestH2_UnknownLengthUploadIsForwardedFully(t *testing.T) {
	payload := bytes.Repeat([]byte("upload-chunk-"), 4096) // ≈ 53KB

	var seen seenReq
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		seen.note(r, b)
		w.WriteHeader(http.StatusNoContent)
	})

	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	c := proxyClientVia(t, addr, cm, true)
	req, err := http.NewRequest(http.MethodPost, "https://example.com/upload",
		io.NopCloser(bytes.NewReader(payload)))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = -1 // 长度未知 → h2 侧用 DATA 帧
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("上传失败: %v", err)
	}
	resp.Body.Close()

	_, _, _, got, gotLen := seen.get()
	if !bytes.Equal(got, payload) {
		t.Fatalf("上游收到 %d 字节，期望 %d（h2 路径的未知长度上传被截断了）", len(got), len(payload))
	}
	if gotLen != -1 {
		t.Errorf("上游看到的 ContentLength = %d，期望 -1（长度未知就该是未知，不该退化成 0）", gotLen)
	}

	flow := waitFlow(t, ch)
	if flow.ReqBodySize != len(payload) && flow.ReqTruncated {
		t.Errorf("Flow 请求体统计异常: size=%d truncated=%v", flow.ReqBodySize, flow.ReqTruncated)
	}
	if int(flow.ReqSize) == 0 && int(flow.ReqHeadersSize) == 0 {
		t.Error("Flow 没有记录到请求体大小")
	}
}

// ---------- 7. 流式响应必须即时送达（不能被缓冲）----------

func TestH2_StreamingIsFlushedIncrementally(t *testing.T) {
	release := make(chan struct{})
	var once sync.Once
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		fl, _ := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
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
	t.Cleanup(func() { once.Do(func() { close(release) }) })

	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)

	c := proxyClientVia(t, addr, cm, true)
	resp, err := c.Get("https://example.com/sse")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.Proto != "HTTP/2.0" {
		t.Fatalf("协议 = %s，期望 HTTP/2.0", resp.Proto)
	}

	want := "data: first\n\n"
	gotFirst := make(chan string, 1)
	go func() {
		buf := make([]byte, len(want))
		if _, rerr := io.ReadFull(resp.Body, buf); rerr != nil {
			gotFirst <- ""
			return
		}
		gotFirst <- string(buf)
	}()

	select {
	case f := <-gotFirst:
		if f != want {
			t.Fatalf("第一段 = %q，期望 %q", f, want)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("3 秒内没收到第一段 —— h2 路径的流式响应被缓冲了（应逐段 Flush）")
	}

	once.Do(func() { close(release) })
	rest, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(rest), "second") {
		t.Fatalf("第二段缺失: %q", rest)
	}
}

// ---------- 8. 大文件下载完整性 ----------

func TestH2_LargeDownloadIntegrity(t *testing.T) {
	payload := bigBody(3 << 20) // 3MB
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	})

	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)

	c := proxyClientVia(t, addr, cm, true)
	resp, err := c.Get("https://example.com/big.bin")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("读取下载内容失败: %v", err)
	}
	if len(body) != len(payload) {
		t.Fatalf("收到 %d 字节，期望 %d", len(body), len(payload))
	}
	if !bytes.Equal(body, payload) {
		t.Fatal("下载内容不一致")
	}
}

// ---------- 9. 状态码与响应头透传 ----------

func TestH2_StatusAndHeadersPassThrough(t *testing.T) {
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Custom", "custom-value")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, `{"code":418}`)
	})

	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	c := proxyClientVia(t, addr, cm, true)
	resp, err := c.Get("https://example.com/teapot")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusTeapot {
		t.Errorf("状态码 = %d，期望 418", resp.StatusCode)
	}
	if resp.Header.Get("X-Custom") != "custom-value" {
		t.Errorf("自定义响应头丢失: %q", resp.Header.Get("X-Custom"))
	}
	if !strings.Contains(string(body), "418") {
		t.Errorf("正文 = %q", body)
	}
	// h2 不允许把逐跳头回给客户端
	if te := resp.Header.Get("Transfer-Encoding"); te != "" {
		t.Errorf("h2 响应不应带 Transfer-Encoding，实际 %q", te)
	}
	if cn := resp.Header.Get("Connection"); cn != "" {
		t.Errorf("h2 响应不应带 Connection，实际 %q", cn)
	}

	flow := waitFlow(t, ch)
	if flow.StatusCode != http.StatusTeapot {
		t.Errorf("Flow.StatusCode = %d，期望 418", flow.StatusCode)
	}
}
