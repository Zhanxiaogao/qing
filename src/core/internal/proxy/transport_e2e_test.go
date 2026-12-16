package proxy

// 传输通道完整性诊断测试。
//
// 背景：用户报「下载过程中下载通道会被中断」。这类缺陷的共同特征是
// **静默**：客户端拿到 200 与半截数据，不报错、不崩，只有大文件才能暴露。
// 因此这里全部用「原始字节级」断言，而不是只看函数返回值：
//
// - handleMITMRequest / handlePlainTunnelRequest 都被直接用真实 TCP 连接对驱动，
// 收集客户端侧收到的**全部原始字节**，再用 http.ReadResponse 重新解析 ——
// 只有这样才能验证 framing（Content-Length / chunked / 终止块）是不是对的。
// - blindTunnel 用「客户端半关闭后服务器才发数据」来复现下载被腰斩。

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// pairConns 建立一对真实 TCP 连接。
// 不用 net.Pipe：它是同步无缓冲的，代理侧一次 Write 会一直阻塞到测试侧读走，
// 遇到「先写头再写体」的实现会直接把测试卡死，测不出真实行为。
func pairConns(t *testing.T) (proxySide, clientSide net.Conn) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	accepted := make(chan net.Conn, 1)
	go func() {
		c, aerr := ln.Accept()
		if aerr == nil {
			accepted <- c
		}
	}()
	clientSide, err = net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	proxySide = <-accepted
	_ = ln.Close()
	t.Cleanup(func() {
		_ = proxySide.Close()
		_ = clientSide.Close()
	})
	return proxySide, clientSide
}

type rawResult struct {
	raw      []byte
	body     []byte
	resp     *http.Response
	protoErr error // ReadResponse / 读体失败
}

// runRaw 调用 fn（内部把响应写到 proxySide），收集客户端侧收到的原始字节并解析。
func runRaw(t *testing.T, req *http.Request, fn func(proxySide net.Conn)) rawResult {
	t.Helper()
	proxySide, clientSide := pairConns(t)
	_ = clientSide.SetReadDeadline(time.Now().Add(20 * time.Second))

	done := make(chan struct{})
	go func() {
		defer close(done)
		fn(proxySide)
		_ = proxySide.Close()
	}()

	raw, _ := io.ReadAll(clientSide)
	<-done

	res := rawResult{raw: raw}
	resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(raw)), req)
	if err != nil {
		res.protoErr = fmt.Errorf("解析响应失败（framing 可能坏了）: %w", err)
		return res
	}
	res.resp = resp
	body, berr := io.ReadAll(resp.Body)
	if berr != nil {
		res.protoErr = fmt.Errorf("读响应体失败: %w", berr)
	}
	res.body = body
	return res
}

// bigBody 生成指定大小的可校验正文。
func bigBody(n int) []byte {
	pat := []byte("0123456789abcdef")
	out := make([]byte, n)
	for i := range out {
		out[i] = pat[i%len(pat)]
	}
	return out
}

// newUpstream 起一个**真实 TLS 上游**并把代理的 transport 指向它。
//
// 必须用 TLS：handleMITMRequest 固定按 `https://<host><uri>` 构造上游 URL，
// 若上游是明文 httptest.Server，Transport 会先做 TLS 握手 → 握手失败 →
// 代理回 502「Bad Gateway」（正好 11 字节），测试看起来像「下载被截断」，
// 实际是测试环境不匹配。用 httptest.NewTLSServer + up.Client.Transport
// （其 RootCAs 已信任该测试证书）才是与生产一致的通路。
func newUpstream(t *testing.T, h http.HandlerFunc) (*Server, *httptest.Server) {
	t.Helper()
	up := httptest.NewTLSServer(h)
	t.Cleanup(up.Close)
	s := newTestServer(512 * 1024)
	tr, ok := up.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatal("httptest TLS 客户端的 Transport 不是 *http.Transport")
	}
	s.transport = tr
	return s, up
}

// newPlainUpstream 起一个**明文**上游（给隧道内明文路径用）。
//
// httptest 的客户端 transport 只会重写两类地址：
// - 明文 server → addr == "example.com:80"
// - TLS server → addr == "example.com:443"
//
// 用错类型会**真的连到公网 example.com**（症状：响应头里出现 cloudflare / Age 之类），
// 测试看起来在跑，其实完全没走被测代码。
func newPlainUpstream(t *testing.T, h http.HandlerFunc) (*Server, *httptest.Server) {
	t.Helper()
	up := httptest.NewServer(h)
	t.Cleanup(up.Close)
	s := newTestServer(512 * 1024)
	tr, ok := up.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatal("httptest 客户端的 Transport 不是 *http.Transport")
	}
	s.transport = tr
	return s, up
}

// mustFramed 校验 HTTP/1.1 响应头必须带明确的 framing 头。
//
// 这是 RFC 7230 §3.3.3 的要求：HTTP/1.1 响应若既无 Content-Length 也无
// Transfer-Encoding: chunked，客户端只能「读到连接关闭为止」——而代理要保持
// 连接复用、不会主动关连接，于是客户端**永远等不到下载结束**，表现为下载卡死/中断。
func mustFramed(t *testing.T, raw []byte) {
	t.Helper()
	head := raw
	if i := bytes.Index(raw, []byte("\r\n\r\n")); i >= 0 {
		head = raw[:i]
	}
	hasCL := bytes.Contains(bytes.ToLower(head), []byte("content-length:"))
	hasTE := bytes.Contains(bytes.ToLower(head), []byte("transfer-encoding: chunked"))
	if !hasCL && !hasTE {
		t.Fatalf("响应既无 Content-Length 也无 chunked，客户端无法判定正文边界。\n响应头:\n%s",
			string(head))
	}
}

// ---------- 1. 已知长度的大文件下载（走 handleMITMRequest） ----------

func TestTransport_MITM_LargeContentLengthDownload(t *testing.T) {
	payload := bigBody(3 << 20) // 3MB
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	})

	req := httptest.NewRequest(http.MethodGet, "http://example.com/big.bin", nil)
	res := runRaw(t, req, func(c net.Conn) {
		s.handleMITMRequest(c, req, "example.com:443", nil, "")
	})

	if res.protoErr != nil {
		t.Fatalf("%v（原始字节 %d）", res.protoErr, len(res.raw))
	}
	mustFramed(t, res.raw)
	if len(res.body) != len(payload) {
		t.Fatalf("收到 %d 字节，期望 %d", len(res.body), len(payload))
	}
	if !bytes.Equal(res.body, payload) {
		t.Fatal("正文内容不一致")
	}
}

// ---------- 2. 未知长度（chunked）的大文件下载 ----------

func TestTransport_MITM_ChunkedDownload(t *testing.T) {
	payload := bigBody(2 << 20)
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		// 不设 Content-Length + 多次 Flush → Go 服务端用 chunked 发送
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

	req := httptest.NewRequest(http.MethodGet, "http://example.com/stream.bin", nil)
	res := runRaw(t, req, func(c net.Conn) {
		s.handleMITMRequest(c, req, "example.com:443", nil, "")
	})

	if res.protoErr != nil {
		t.Fatalf("%v（原始字节 %d）", res.protoErr, len(res.raw))
	}
	mustFramed(t, res.raw)
	if len(res.body) != len(payload) {
		t.Fatalf("收到 %d 字节，期望 %d", len(res.body), len(payload))
	}
	if !bytes.Equal(res.body, payload) {
		t.Fatal("正文内容不一致")
	}
}

// ---------- 3. HEAD 请求 ----------

func TestTransport_MITM_HeadRequestNoBody(t *testing.T) {
	payload := bigBody(1024)
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write(payload)
		}
	})

	req := httptest.NewRequest(http.MethodHead, "http://example.com/big.bin", nil)
	res := runRaw(t, req, func(c net.Conn) {
		s.handleMITMRequest(c, req, "example.com:443", nil, "")
	})
	if res.protoErr != nil {
		t.Fatalf("%v", res.protoErr)
	}
	if len(res.body) != 0 {
		t.Fatalf("HEAD 响应不应带正文，实际 %d 字节", len(res.body))
	}
}

// ---------- 4. 隧道内明文请求（Clash Meta 场景）的 framing ----------

func TestTransport_PlainTunnel_ChunkedResponseFraming(t *testing.T) {
	payload := bigBody(512 * 1024)
	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		fl, _ := w.(http.Flusher)
		for i := 0; i < len(payload); i += 32 * 1024 {
			end := i + 32*1024
			if end > len(payload) {
				end = len(payload)
			}
			_, _ = w.Write(payload[i:end])
			if fl != nil {
				fl.Flush()
			}
		}
	})

	req := httptest.NewRequest(http.MethodGet, "http://example.com/dl.bin", nil)
	res := runRaw(t, req, func(c net.Conn) {
		s.handlePlainTunnelRequest(c, req, "example.com:80", nil, "")
	})

	if res.protoErr != nil {
		t.Fatalf("%v（原始字节 %d）", res.protoErr, len(res.raw))
	}
	mustFramed(t, res.raw)
	if len(res.body) != len(payload) {
		t.Fatalf("收到 %d 字节，期望 %d", len(res.body), len(payload))
	}
}

// ---------- 5. 客户端半关闭后继续下载（盲转发隧道） ----------

func TestTransport_BlindTunnel_ClientHalfCloseKeepsDownload(t *testing.T) {
	const payloadSize = 512 * 1024
	payload := bigBody(payloadSize)

	// 1) 「真实服务器」：收完请求（读到 EOF）之后再发大文件
	server, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer server.Close()

	serverDone := make(chan error, 1)
	go func() {
		conn, aerr := server.Accept()
		if aerr != nil {
			serverDone <- aerr
			return
		}
		defer conn.Close()
		// 读到 EOF（客户端半关闭）—— 之后仍要能继续写
		if _, cerr := io.Copy(io.Discard, conn); cerr != nil {
			serverDone <- cerr
			return
		}
		if _, werr := conn.Write(payload); werr != nil {
			serverDone <- werr
			return
		}
		serverDone <- nil
	}()

	// 2) 客户端 ↔ 代理 的一对真实连接。
	// ⚠ 这里绝不能让客户端直连上游：那样测试客户端与代理会**同时读同一个 socket**，
	// 互相抢走对方的字节（第一次写这版测试就踩了：512KB 里 224KB 被代理读走）。
	proxySide, clientSide := pairConns(t)

	// 3) 代理把「客户端连接」跟上游打通
	s := newTestServer(512 * 1024)
	proxyDone := make(chan struct{})
	go func() {
		defer close(proxyDone)
		s.blindTunnelWithPrefix(proxySide, server.Addr().String(), "", []byte("REQ"), "", false)
	}()

	tcpClient, ok := clientSide.(*net.TCPConn)
	if !ok {
		t.Fatal("需要 *net.TCPConn 才能做半关闭")
	}
	// 4) 客户端：发请求 → 半关闭写端（表示「我不再发了」）→ 安心等下载
	if _, err := tcpClient.Write([]byte("GET /big HTTP/1.1\r\nHost: x\r\n\r\n")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := tcpClient.CloseWrite(); err != nil {
		t.Fatalf("CloseWrite: %v", err)
	}

	_ = clientSide.SetReadDeadline(time.Now().Add(15 * time.Second))
	got, rerr := io.ReadAll(clientSide)
	if rerr != nil {
		t.Fatalf("读取下载内容失败（通道被中断）: %v；已收到 %d/%d 字节",
			rerr, len(got), payloadSize)
	}
	if len(got) != payloadSize {
		t.Fatalf("收到 %d 字节，期望 %d（下载被腰斩）", len(got), payloadSize)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("下载内容不一致")
	}
	select {
	case serr := <-serverDone:
		if serr != nil {
			t.Errorf("上游侧出错: %v", serr)
		}
	case <-time.After(5 * time.Second):
		t.Error("上游侧未在 5s 内结束")
	}
	select {
	case <-proxyDone:
	case <-time.After(5 * time.Second):
		t.Log("代理侧 blindTunnelWithPrefix 未在 5s 内返回（长连接语义下属正常）")
	}
}

// ---------- 6. 流式（SSE 形态）响应必须即时送达，不能被整段缓冲 ----------

func TestTransport_MITM_StreamingIsNotBuffered(t *testing.T) {
	release := make(chan struct{})
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		_, _ = io.WriteString(w, "data: first\n\n")
		if fl != nil {
			fl.Flush()
		}
		<-release // 等测试确认「第一段已经到了」再发第二段
		_, _ = io.WriteString(w, "data: second\n\n")
		if fl != nil {
			fl.Flush()
		}
	})

	proxySide, clientSide := pairConns(t)
	done := make(chan struct{})
	req := httptest.NewRequest(http.MethodGet, "http://example.com/sse", nil)
	go func() {
		defer close(done)
		s.handleMITMRequest(proxySide, req, "example.com:443", nil, "")
		_ = proxySide.Close()
	}()

	_ = clientSide.SetReadDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(clientSide)
	resp, err := http.ReadResponse(br, req)
	if err != nil {
		t.Fatalf("读响应头失败: %v", err)
	}
	// 必须走 resp.Body（已解 chunked 帧的正文），不能直接读 br —— 那读到的是
	// 原始分帧字节（"d\r\ndata: ..."），会误判成内容异常。
	want := "data: first\n\n"
	first := make([]byte, len(want))
	if _, err := io.ReadFull(resp.Body, first); err != nil {
		close(release)
		t.Fatalf("第一段流式数据没有及时到达（被缓冲/被中断）: %v", err)
	}
	if string(first) != want {
		close(release)
		t.Fatalf("第一段内容异常: %q，期望 %q", string(first), want)
	}
	close(release)
	rest, _ := io.ReadAll(resp.Body)
	_ = done
	if !strings.Contains(string(rest), "second") {
		t.Fatalf("第二段缺失: %q", string(rest))
	}
}
