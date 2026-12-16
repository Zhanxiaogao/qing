package proxy

// RFC 8441 桥接测试。
//
// 真实浏览器→qing 的 h2 扩展 CONNECT 由 Go 1.27 的 h2 服务端负责；
// 这里单独验证「接住之后」的桥接：客户端腿已经是 h2 stream（用假的
// ResponseWriter 模拟 200 + 全双工），上游腿是标准 h1 WebSocket 升级。

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"

	"qing/core/internal/certmgr"
)

type fakeH2Writer struct {
	h    http.Header
	code int
	buf  bytes.Buffer
}

func (w *fakeH2Writer) Header() http.Header {
	if w.h == nil {
		w.h = make(http.Header)
	}
	return w.h
}
func (w *fakeH2Writer) WriteHeader(code int) { w.code = code }
func (w *fakeH2Writer) Write(p []byte) (int, error) {
	return w.buf.Write(p)
}
func (w *fakeH2Writer) Flush()                  {}
func (w *fakeH2Writer) EnableFullDuplex() error { return nil }

// maskedClientFrame 构造一个带掩码的客户端文本帧。
func maskedClientFrame(payload []byte) []byte {
	mask := []byte{0x11, 0x22, 0x33, 0x44}
	out := []byte{0x81, 0x80 | byte(len(payload))}
	out = append(out, mask...)
	for i, b := range payload {
		out = append(out, b^mask[i%4])
	}
	return out
}

// unmaskedServerFrame 构造一个服务端文本帧。
func unmaskedServerFrame(payload []byte) []byte {
	out := []byte{0x81, byte(len(payload))}
	return append(out, payload...)
}

func TestH2WebSocketBridge(t *testing.T) {
	// 上游：标准 h1 WebSocket 升级，收到一帧后回一帧。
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
				_, _ = c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\n" +
					"Upgrade: websocket\r\nConnection: Upgrade\r\n" +
					"Sec-WebSocket-Accept: test\r\n\r\n"))
				fr, _, err := wsReadFrameRaw(br)
				if err != nil {
					return
				}
				_, _ = c.Write(unmaskedServerFrame(fr.Payload))
				time.Sleep(50 * time.Millisecond)
			}(c)
		}
	}()

	s := newTestServer(512 * 1024)
	r := httptest.NewRequest(http.MethodConnect, "http://"+ln.Addr().String()+"/ws", nil)
	r.Method = http.MethodConnect
	r.Host = ln.Addr().String()
	r.URL.Scheme = "http"
	r.Header.Set(":protocol", "websocket")
	r.Header.Set("Sec-WebSocket-Version", "13")
	pr, pw := io.Pipe()
	r.Body = pr
	r.ContentLength = -1
	go func() {
		_, _ = pw.Write(maskedClientFrame([]byte("ping")))
		time.Sleep(500 * time.Millisecond)
		_ = pw.Close()
	}()

	w := &fakeH2Writer{}
	s.handleH2WebSocket(w, r, ln.Addr().String(), "", "127.0.0.1:1", tunnelOpt{proxyProto: "socks5", port: 80})

	if w.code != http.StatusOK {
		t.Fatalf("状态码=%d，期望 200（RFC 8441）", w.code)
	}
	if !bytes.Contains(w.buf.Bytes(), []byte("ping")) {
		t.Fatalf("客户端没有收到回显帧: %q", w.buf.Bytes())
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool {
		return f.ProxyProto == "socks5" && f.IsWebSocket && f.Protocol == "HTTP/2"
	})
	if f.StatusCode != 101 {
		t.Fatalf("Flow 状态码=%d（应与 h1 WS 一致记 101）", f.StatusCode)
	}
}

// TestH2WebSocketTransportE2E 是真正的 h2 传输层端到端：
// x/net/http2 客户端（已被 h2xconnect.go 打开扩展 CONNECT）→ TLS/h2 → qing →
// 上游 h1 WebSocket。用来证明 SETTINGS 0x8、handler、桥接三段真的串起来了。
func TestH2WebSocketTransportE2E(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hj, ok := w.(http.Hijacker)
		if !ok {
			return
		}
		c, brw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		_ = brw.Flush()
		fr, _, err := wsReadFrameRaw(brw.Reader)
		if err != nil {
			return
		}
		_, _ = c.Write(unmaskedServerFrame(fr.Payload))
		time.Sleep(100 * time.Millisecond)
	}))
	defer up.Close()
	upHost := strings.TrimPrefix(up.URL, "https://")

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := cm.LeafCert("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{*leaf}, NextProtos: []string{"h2"}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	s := newTestServer(512 * 1024)
	s.transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	done := make(chan struct{})
	serverConnCh := make(chan net.Conn, 1)
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		serverConnCh <- c
		defer c.Close()
		tc := c.(*tls.Conn)
		if err := tc.Handshake(); err != nil {
			return
		}
		s.serveH2Tunnel(tc, upHost, "")
	}()

	tr := &http2.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2"}}}
	defer tr.CloseIdleConnections()
	pr, pw := io.Pipe()
	req, _ := http.NewRequest(http.MethodConnect, "https://"+ln.Addr().String()+"/ws", pr)
	req.Host = upHost
	req.URL.Scheme = "https"
	req.Header.Set(":protocol", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("h2 extended CONNECT 失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("状态码=%d", resp.StatusCode)
	}
	go func() {
		_, _ = pw.Write(maskedClientFrame([]byte("ping")))
		time.Sleep(500 * time.Millisecond)
		_ = pw.Close()
	}()
	got := make([]byte, 64)
	type readResult struct {
		n   int
		err error
	}
	ch := make(chan readResult, 1)
	go func() {
		n, err := resp.Body.Read(got)
		ch <- readResult{n, err}
	}()
	var n int
	select {
	case r := <-ch:
		n = r.n
	case <-time.After(3 * time.Second):
		t.Fatal("等待 h2 回显帧超时")
	}
	if !bytes.Contains(got[:n], []byte("ping")) {
		t.Fatalf("没有收到回显帧: %q", got[:n])
	}
	_ = resp.Body.Close()
	tr.CloseIdleConnections()
	select {
	case c := <-serverConnCh:
		_ = c.Close()
	default:
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Log("h2 服务端连接未在 3s 内退出（测试结束强制关闭）")
	}
}

// ：h2 WS 握手必须与 h1 走同一条策略链（这里验「请求头重写」）。
func TestH2WebSocket_AppliesRequestRules(t *testing.T) {
	gotHeader := make(chan string, 1)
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
				gotHeader <- req.Header.Get("X-From-Qing")
				_, _ = c.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n"))
				time.Sleep(50 * time.Millisecond)
			}(c)
		}
	}()

	s := newTestServer(512 * 1024)
	s.SetRules([]*Rule{{
		Enabled:    true,
		Kind:       "request",
		Target:     "header",
		URLPattern: "",
		HeaderName: "X-From-Qing",
		Value:      "1",
		Op:         "set",
	}})
	r := httptest.NewRequest(http.MethodConnect, "http://"+ln.Addr().String()+"/ws", nil)
	r.Method = http.MethodConnect
	r.Host = ln.Addr().String()
	// h2 扩展 CONNECT 的真实形状：:path 进 URL.Path，:authority 进 Host。
	// httptest 对 CONNECT 的 authority-form 解析结果是 Path="//host/path"，必须显式覆盖。
	r.URL = &url.URL{Scheme: "http", Host: ln.Addr().String(), Path: "/ws"}
	r.RequestURI = ""
	r.Header.Set(":protocol", "websocket")
	r.Header.Set("Sec-WebSocket-Version", "13")
	pr, pw := io.Pipe()
	r.Body = pr
	r.ContentLength = -1
	go func() { _ = pw.Close() }()

	w := &fakeH2Writer{}
	s.handleH2WebSocket(w, r, "h2ws.test", "", "127.0.0.1:1", tunnelOpt{proxyProto: "https", port: 80})
	if w.code != http.StatusOK {
		t.Fatalf("状态码=%d", w.code)
	}
	select {
	case v := <-gotHeader:
		if v != "1" {
			t.Fatalf("上游收到的 X-From-Qing=%q，重写规则没生效", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("上游没有收到握手请求")
	}
}

// ：h2 扩展 CONNECT 上文件映射不能回 2xx（RFC 8441：2xx = 隧道已建立，
// 客户端会把文件正文当 WS 帧解析）。正确行为是明确拒绝并留痕。
func TestH2WebSocket_MapLocalFileRejected(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "app.js")
	if err := os.WriteFile(fp, []byte("mapped-body"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(512 * 1024)
	if err := s.SetMapLocal("h2ws.test/ws = " + fp); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodConnect, "http://h2ws.test/ws", nil)
	r.Method = http.MethodConnect
	r.Host = "h2ws.test"
	r.URL = &url.URL{Scheme: "https", Host: "h2ws.test", Path: "/ws"}
	r.RequestURI = ""
	r.Header.Set(":protocol", "websocket")
	r.Header.Set("Sec-WebSocket-Version", "13")
	pr, pw := io.Pipe()
	r.Body = pr
	r.ContentLength = -1
	go func() { _ = pw.Close() }()

	w := &fakeH2Writer{}
	s.handleH2WebSocket(w, r, "h2ws.test", "", "127.0.0.1:1", tunnelOpt{proxyProto: "https", port: 443})
	if w.code != http.StatusNotFound {
		t.Fatalf("h2 WS 文件映射应回 404，实际 %d（body=%q）", w.code, w.buf.String())
	}
	if got := w.Header().Get("X-Qing-Map-Local"); got != "websocket-unsupported" {
		t.Fatalf("缺少 X-Qing-Map-Local 标记，实际 %q", got)
	}
	if strings.Contains(w.buf.String(), "mapped-body") {
		t.Fatal("文件正文不应被写进 CONNECT 流（会被当成 WS 帧）")
	}
}

// h2 WS 的断点必须真的能中止握手（否则「对齐 h1 策略链」只对了一半）。
func TestH2WebSocket_BreakpointAbort(t *testing.T) {
	s := newTestServer(512 * 1024)
	s.SetBreakpoints(&BreakpointStore{
		Enabled: true,
		Items: []*Breakpoint{{
			ID: "bp-ws", Enabled: true, OnRequest: true, Method: "ANY",
			URLPattern: "",
		}},
	})

	r := httptest.NewRequest(http.MethodConnect, "http://h2ws.test/ws", nil)
	r.Method = http.MethodConnect
	r.Host = "h2ws.test"
	r.URL = &url.URL{Scheme: "https", Host: "h2ws.test", Path: "/ws"}
	r.RequestURI = ""
	r.Header.Set(":protocol", "websocket")
	r.Header.Set("Sec-WebSocket-Version", "13")
	pr, pw := io.Pipe()
	r.Body = pr
	r.ContentLength = -1
	go func() { _ = pw.Close() }()

	w := &fakeH2Writer{}
	done := make(chan struct{})
	// ：中止改为 panic(http.ErrAbortHandler)（模拟网络中断）。
	// 生产环境由 net/http 服务器 recover 并断流；这里直接调 handler，
	// 必须自己 recover，否则 panic 会掀掉整个测试进程。
	var recovered any
	go func() {
		defer close(done)
		defer func() { recovered = recover() }()
		s.handleH2WebSocket(w, r, "h2ws.test", "", "127.0.0.1:1", tunnelOpt{proxyProto: "https", port: 443})
	}()

	// 等挂起项出现，然后中止。
	deadline := time.Now().Add(3 * time.Second)
	var pid string
	for time.Now().Before(deadline) {
		if ps := s.Pendings(); len(ps) > 0 {
			pid = ps[0].ID
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pid == "" {
		t.Fatal("h2 WS 握手没有进入断点（断点没接上策略链）")
	}
	if !s.ResolvePending(pid, &BreakpointAction{Action: "abort"}) {
		t.Fatal("ResolvePending 失败")
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("中止后 handler 没有返回")
	}
	// 中止语义为「模拟网络中断」（直接关闭连接）——
	// 不再回 502，而是 panic(http.ErrAbortHandler) 让标准库断开/重置该流。
	// 判据：handler 以 ErrAbortHandler 退出、且**没有写出任何状态码**。
	if recovered != http.ErrAbortHandler {
		t.Fatalf("中止应以 http.ErrAbortHandler 退出（模拟网络中断），实际 recover=%v", recovered)
	}
	if w.code != 0 {
		t.Fatalf("断点中止不应回任何状态码（模拟网络中断），实际写了 %d", w.code)
	}
	f := waitFlowMatch(t, s, func(f *Flow) bool { return strings.Contains(f.Error, "断点中止") })
	if !strings.Contains(f.Error, "断点中止") {
		t.Fatalf("会话没有记录断点中止：%q", f.Error)
	}
	// 状态码必须留空 —— 服务端没回任何东西，前端据此显示灰色「—」
	if f.StatusCode != 0 {
		t.Fatalf("断点中止后会话不应带状态码，实际 %d", f.StatusCode)
	}
}
