package proxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCaptureReliability_ForwardReaderSetsGetBody(t *testing.T) {
	// 空体请求应返回 http.NoBody，保证 http.NewRequest 保留可重放能力
	rbEmpty := &reqBodyCapture{full: nil}
	reqEmpty, err := http.NewRequest(http.MethodGet, "https://example.com/ping", rbEmpty.forwardReader(nil))
	if err != nil {
		t.Fatalf("NewRequest(empty): %v", err)
	}
	if reqEmpty.Body != http.NoBody || reqEmpty.ContentLength != 0 {
		t.Fatalf("空请求体应为 http.NoBody 且 ContentLength=0，实际 %T / %d", reqEmpty.Body, reqEmpty.ContentLength)
	}

	// 非空 POST 整读体应返回 *bytes.Reader，使标准库自动生成 GetBody 且可多次重放
	payload := []byte("k=v&token=123")
	rbPost := &reqBodyCapture{full: payload}
	reqPost, err := http.NewRequest(http.MethodPost, "https://example.com//g_account_core/v2/KdyNewWduser/generateKey", rbPost.forwardReader(payload))
	if err != nil {
		t.Fatalf("NewRequest(post): %v", err)
	}
	if reqPost.ContentLength != int64(len(payload)) {
		t.Fatalf("ContentLength=%d，期望 %d", reqPost.ContentLength, len(payload))
	}
	if reqPost.GetBody == nil {
		t.Fatal("POST 整读请求体的 GetBody 不应为 nil")
	}
	first, _ := io.ReadAll(reqPost.Body)
	rc2, err := reqPost.GetBody()
	if err != nil {
		t.Fatalf("GetBody 失败: %v", err)
	}
	second, _ := io.ReadAll(rc2)
	if !bytes.Equal(first, payload) || !bytes.Equal(second, payload) {
		t.Fatalf("重放内容不一致: first=%q second=%q", first, second)
	}
}

func TestCaptureReliability_UpstreamH2NegotiatedThroughMirrorDialTLS(t *testing.T) {
	var seenProtoMajor atomic.Int32
	up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenProtoMajor.Store(int32(r.ProtoMajor))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("h2-ok"))
	}))
	up.EnableHTTP2 = true
	up.StartTLS()
	defer up.Close()

	s := New("127.0.0.1:0", nil)
	if err := s.SetUpstreamTLS(UpstreamTLSConfig{Insecure: true}); err != nil {
		t.Fatalf("SetUpstreamTLS: %v", err)
	}

	req, err := http.NewRequest(http.MethodGet, up.URL+"/h2check", http.NoBody)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := s.roundTrip(s.transportH2, req, nil)
	if err != nil {
		t.Fatalf("roundTrip(transportH2) 失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "h2-ok" {
		t.Fatalf("响应体=%q，期望 h2-ok", body)
	}
	if got := seenProtoMajor.Load(); got != 2 {
		t.Fatalf("上游实际协商协议 ProtoMajor=%d，期望 2（HTTP/2）", got)
	}
}

func TestCaptureReliability_StaleReusedConnReadOnlyRetriesAndPOSTDoesNot(t *testing.T) {
	// 构造一个模拟 SLB/NAT/TUN 行为的上游：
	// 复用连接上收到第 2 条请求写入后即刻断开（结果未知）；
	// 按保守只读安全边界：非幂等 POST 绝不透明重放，只读 GET 自动重建新连接重试 1 次。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	var connCount atomic.Int32
	done := make(chan struct{})
	defer close(done)

	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			idx := connCount.Add(1)
			go func(conn net.Conn, id int32) {
				defer conn.Close()
				br := bufio.NewReader(conn)
				req, rerr := http.ReadRequest(br)
				if rerr != nil {
					return
				}
				_, _ = io.Copy(io.Discard, req.Body)
				_ = req.Body.Close()
				if req.URL.Path == "/warmup" {
					_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: keep-alive\r\n\r\nok")
					// 等待客户端复用该连接并写入下一条请求后直接断链（模拟结果未知的瞬断）
					_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
					var one [1]byte
					_, _ = br.Read(one[:])
					return
				}
				respBody := "retried:" + req.URL.Path
				_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: "+
					strconvItoa(len(respBody))+"\r\nConnection: close\r\n\r\n"+respBody)
			}(c, idx)
		}
	}()

	s := New("127.0.0.1:0", nil)
	baseURL := "http://" + ln.Addr().String()

	// 1) 预热后发送 POST：已写入且结果未知，绝不可透明重试
	req1, _ := http.NewRequest(http.MethodGet, baseURL+"/warmup", http.NoBody)
	resp1, err := s.roundTrip(s.transport, req1, nil)
	if err != nil {
		t.Fatalf("warmup 请求失败: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp1.Body)
	_ = resp1.Body.Close()

	payload := "user=1&action=generateKey"
	rb := &reqBodyCapture{full: []byte(payload)}
	req2, err := http.NewRequest(http.MethodPost, baseURL+"//g_account_core/v2/KdyNewWduser/generateKey", rb.forwardReader([]byte(payload)))
	if err != nil {
		t.Fatalf("NewRequest(post): %v", err)
	}
	postFlow := &Flow{}
	resp2, err := s.roundTrip(s.transport, req2, postFlow)
	if resp2 != nil {
		_ = resp2.Body.Close()
	}
	if err == nil {
		t.Fatalf("已写出且结果未知的 POST 绝不应自动重试成功")
	}
	if connCount.Load() != 1 {
		t.Fatalf("POST 遭遇陈旧连接瞬断后不应发起第 2 条连接重试，实际 connCount=%d", connCount.Load())
	}

	// 2) 重新预热后发送只读 GET：允许自动重建连接重试 1 次并记录备注
	req3, _ := http.NewRequest(http.MethodGet, baseURL+"/warmup", http.NoBody)
	resp3, err := s.roundTrip(s.transport, req3, nil)
	if err != nil {
		t.Fatalf("warmup2 请求失败: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp3.Body)
	_ = resp3.Body.Close()

	req4, _ := http.NewRequest(http.MethodGet, baseURL+"/safe-read", http.NoBody)
	getFlow := &Flow{}
	resp4, err := s.roundTrip(s.transport, req4, getFlow)
	if err != nil {
		t.Fatalf("复用陈旧连接 GET 应自动重试成功，但返回错误: %v", err)
	}
	defer resp4.Body.Close()
	gotBody, _ := io.ReadAll(resp4.Body)
	if string(gotBody) != "retried:/safe-read" {
		t.Fatalf("响应体=%q，期望 %q", string(gotBody), "retried:/safe-read")
	}
	if connCount.Load() < 3 {
		t.Fatalf("期望至少建立 3 条 TCP 连接（含 GET 重建重试），实际 %d", connCount.Load())
	}
}

func strconvItoa(n int) string {
	return string(bytes.TrimSpace([]byte(http.StatusText(0)))) + func() string {
		var buf [20]byte
		i := len(buf)
		if n == 0 {
			return "0"
		}
		for n > 0 {
			i--
			buf[i] = byte('0' + n%10)
			n /= 10
		}
		return string(buf[i:])
	}()
}

type fakeTimeoutErr struct{}

func (fakeTimeoutErr) Error() string   { return "i/o timeout" }
func (fakeTimeoutErr) Timeout() bool   { return true }
func (fakeTimeoutErr) Temporary() bool { return true }

func TestCaptureReliability_NoRetryOnTimeoutOrNonReused(t *testing.T) {
	if shouldRetryStaleReusedConn(false, false, io.EOF) {
		t.Fatal("非复用连接不应触发陈旧连接重试")
	}
	if shouldRetryStaleReusedConn(true, true, io.EOF) {
		t.Fatal("已收到响应首字节后不应重试")
	}
	if shouldRetryStaleReusedConn(true, false, context.DeadlineExceeded) {
		t.Fatal("DeadlineExceeded 超时绝不能重试")
	}
	if shouldRetryStaleReusedConn(true, false, context.Canceled) {
		t.Fatal("Canceled 绝不能重试")
	}
	if shouldRetryStaleReusedConn(true, false, fakeTimeoutErr{}) {
		t.Fatal("net.Error 超时绝不能重试")
	}
	if shouldRetryStaleReusedConn(true, false, errors.New("read tcp 198.18.0.1:10533->203.0.113.10:443: wsarecv: A connection attempt failed because the connected party did not properly respond")) {
		t.Fatal("Windows 21s wsarecv 超时绝不能盲目重试非幂等请求")
	}
	if !shouldRetryStaleReusedConn(true, false, io.EOF) {
		t.Fatal("复用旧连接 0 字节响应即刻 EOF 应当允许重试")
	}
	if !shouldRetryStaleReusedConn(true, false, errors.New("wsarecv: An existing connection was forcibly closed by the remote host")) {
		t.Fatal("复用旧连接 0 字节响应即刻被对端强制关闭(10054)应当允许重试")
	}
}

func TestCaptureReliability_InsecureUpstreamRecordsCertWarning(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("self-signed-ok"))
	}))
	defer up.Close()

	s, cm, addr := newH2Proxy(t)
	if err := s.SetUpstreamTLS(UpstreamTLSConfig{Insecure: true}); err != nil {
		t.Fatalf("SetUpstreamTLS: %v", err)
	}

	c := proxyClientVia(t, addr, cm, false)
	resp, err := c.Get(up.URL + "/cert-warn-test")
	if err != nil {
		t.Fatalf("放行自签上游请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "self-signed-ok" {
		t.Fatalf("status=%d body=%q，期望 200/self-signed-ok", resp.StatusCode, string(body))
	}

	var matched *Flow
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, f := range s.Flows() {
			if strings.Contains(f.Path, "/cert-warn-test") && !f.Pending {
				matched = s.FlowByID(f.ID)
				break
			}
		}
		if matched != nil && !matched.Pending {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if matched == nil {
		t.Fatal("未找到已完成发布的 Flow")
	}
	if matched.TLS == nil || matched.TLS.CertWarning == "" {
		t.Fatalf("放行自签证书时应在 Flow.TLS.CertWarning 记录告警，实际 TLS=%+v", matched.TLS)
	}
	if !strings.Contains(strings.Join(matched.Notes, "\n"), "上游证书不受信任（已放行）") {
		t.Fatalf("Flow.Notes 应含证书放行提示，实际 %v", matched.Notes)
	}
}

func TestCaptureReliability_UpstreamTruncatedChunkedResponseNotFakedAsComplete(t *testing.T) {
	// 启动一个发送了 chunked 响应头和第一块数据后直接硬关闭连接（无 0\r\n\r\n）的上游
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				br := bufio.NewReader(conn)
				req, rerr := http.ReadRequest(br)
				if rerr != nil {
					return
				}
				_, _ = io.Copy(io.Discard, req.Body)
				_ = req.Body.Close()
				// 写出合法 chunked 头 + 第一块 "part1"，随后直接断开不写 0\r\n\r\n
				_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\nContent-Type: text/plain\r\n\r\n5\r\npart1\r\n")
			}(c)
		}
	}()

	s, _, addr := newH2Proxy(t)
	pu, _ := url.Parse("http://" + addr)
	cli := &http.Client{
		Transport: &http.Transport{
			Proxy:           http.ProxyURL(pu),
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
		Timeout: 5 * time.Second,
	}
	resp, err := cli.Get("http://" + ln.Addr().String() + "/truncated")
	if err != nil {
		// 若客户端直接在握手/读头阶段就收到错误也可以接受，说明没伪装成成功
		return
	}
	defer resp.Body.Close()
	_, readErr := io.ReadAll(resp.Body)
	if readErr == nil {
		t.Fatal("上游未发终止块即断开时，代理绝不能伪造完整响应让客户端无错读完")
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for _, f := range s.Flows() {
			if strings.Contains(f.Path, "/truncated") && f.Error != "" {
				return
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("上游响应中途截断后，Flow.Error 应记录底层读错原因")
}

func TestCaptureReliability_NetInterfacesFingerprint(t *testing.T) {
	fp1 := netInterfacesFingerprint()
	fp2 := netInterfacesFingerprint()
	if fp1 != fp2 {
		t.Fatalf("稳定网络下指纹应一致: %q vs %q", fp1, fp2)
	}
}
