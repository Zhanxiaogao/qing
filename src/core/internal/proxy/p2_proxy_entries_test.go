package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"qing/core/internal/certmgr"
)

func newP2TestServer(t *testing.T) (*Server, *certmgr.Manager, string) {
	t.Helper()
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := New("127.0.0.1:0", cm)
	s.SetSkipLocalhost(false)
	s.SetHTTP2(true)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	s.AddSelfAddr(addr)
	mux := newProtoMuxListener(ln, s.socksAcceptorFn(), s.handleHTTPSProxyConn)
	srv := newProxyHTTPServer(http.HandlerFunc(s.handle))
	s.mu.Lock()
	s.ln = mux
	s.srv = srv
	s.running = true
	s.runningAddr = addr
	s.Addr = addr
	s.mu.Unlock()
	go func() { _ = srv.Serve(mux) }()
	t.Cleanup(func() {
		_ = s.Shutdown()
	})
	return s, cm, addr
}

func startH2CUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/grpc")
		w.Header().Set("Trailer", "Grpc-Status, Grpc-Message")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "h2c-upstream-ok:"+r.Proto)
		w.Header().Set("Grpc-Status", "0")
		w.Header().Set("Grpc-Message", "ok")
	})
	ts := httptest.NewUnstartedServer(h2c.NewHandler(h, &http2.Server{}))
	ts.Start()
	t.Cleanup(ts.Close)
	return ts
}

// TestP2_H2C_PriorKnowledge_DirectProxy 验证直连代理端口的明文 HTTP/2（Prior Knowledge）抓包与 trailers 透传。
func TestP2_H2C_PriorKnowledge_DirectProxy(t *testing.T) {
	s, _, proxyAddr := newP2TestServer(t)
	up := startH2CUpstream(t)

	tr := &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, network, _ string, _ *tls.Config) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, proxyAddr)
		},
	}
	req, err := http.NewRequest(http.MethodPost, up.URL+"/pkg.Svc/Call", strings.NewReader("req-payload"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("Te", "trailers")

	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("h2c direct proxy RoundTrip: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != 200 || !strings.Contains(string(body), "h2c-upstream-ok:HTTP/2.0") {
		t.Fatalf("unexpected h2c response: status=%d body=%q", resp.StatusCode, string(body))
	}
	if got := resp.Trailer.Get("Grpc-Status"); got != "0" {
		t.Fatalf("expected Grpc-Status trailer=0, got %q (trailers=%v)", got, resp.Trailer)
	}

	f := waitForFlow(t, s, func(fl *Flow) bool {
		return fl.Path == "/pkg.Svc/Call" && strings.Contains(fl.RespBody, "h2c-upstream-ok")
	})
	if f.Protocol != "HTTP/2" || f.Scheme != "http" || f.ProxyProto != "h2c" {
		t.Fatalf("unexpected flow meta: proto=%q scheme=%q proxyProto=%q", f.Protocol, f.Scheme, f.ProxyProto)
	}
	if !strings.Contains(f.RespBody, "h2c-upstream-ok") {
		t.Fatalf("unexpected captured body: %q", f.RespBody)
	}
}

// TestP2_H2C_InsideConnectTunnel 验证 HTTP CONNECT 隧道内的明文 HTTP/2（h2c / 明文 gRPC）。
func TestP2_H2C_InsideConnectTunnel(t *testing.T) {
	s, _, proxyAddr := newP2TestServer(t)
	up := startH2CUpstream(t)
	upURL, _ := url.Parse(up.URL)

	tr := &http2.Transport{
		AllowHTTP: true,
		DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
			c, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
			if err != nil {
				return nil, err
			}
			_, err = fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", addr, addr)
			if err != nil {
				c.Close()
				return nil, err
			}
			br := bufio.NewReader(c)
			resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
			if err != nil || resp.StatusCode != 200 {
				c.Close()
				return nil, fmt.Errorf("CONNECT failed: %v / %v", err, resp)
			}
			if br.Buffered() > 0 {
				return &bufferedConn{Conn: c, r: br}, nil
			}
			return c, nil
		},
	}

	req, _ := http.NewRequest(http.MethodPost, "http://"+upURL.Host+"/grpc.Test/Ping", strings.NewReader("ping"))
	req.Header.Set("Content-Type", "application/grpc")
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatalf("h2c over CONNECT failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if !strings.Contains(string(body), "h2c-upstream-ok:HTTP/2.0") {
		t.Fatalf("unexpected body: %q", string(body))
	}
	if got := resp.Trailer.Get("Grpc-Status"); got != "0" {
		t.Fatalf("expected Grpc-Status=0, got %q", got)
	}
	f := waitForFlow(t, s, func(fl *Flow) bool {
		return fl.Path == "/grpc.Test/Ping" && fl.Protocol == "HTTP/2"
	})
	if f.Protocol != "HTTP/2" || f.Scheme != "http" {
		t.Fatalf("unexpected flow: proto=%q scheme=%q", f.Protocol, f.Scheme)
	}
}

// TestP2_HTTPS_ForwardProxy_H1 验证客户端通过 TLS 加密正向代理（ALPN=http/1.1）访问普通 HTTP 与 HTTPS CONNECT。
func TestP2_HTTPS_ForwardProxy_H1(t *testing.T) {
	s, cm, proxyAddr := newP2TestServer(t)

	httpUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "via-https-proxy-h1")
	}))
	defer httpUp.Close()

	httpsUp := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "via-https-proxy-connect")
	}))
	defer httpsUp.Close()
	_ = s.SetUpstreamTLS(UpstreamTLSConfig{Insecure: true})

	pool := x509.NewCertPool()
	caPEM, err := os.ReadFile(cm.CAPEMPath())
	if err != nil {
		t.Fatalf("read CA PEM: %v", err)
	}
	pool.AppendCertsFromPEM(caPEM)

	proxyURL, _ := url.Parse("https://" + proxyAddr)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
			TLSClientConfig: &tls.Config{
				RootCAs:    pool,
				NextProtos: []string{"http/1.1"},
			},
			ForceAttemptHTTP2: false,
		},
		Timeout: 5 * time.Second,
	}

	// 1) 普通 HTTP 经 HTTPS 正向代理
	resp1, err := client.Get(httpUp.URL + "/hello")
	if err != nil {
		t.Fatalf("GET http via HTTPS proxy: %v", err)
	}
	b1, _ := io.ReadAll(resp1.Body)
	resp1.Body.Close()
	if string(b1) != "via-https-proxy-h1" {
		t.Fatalf("got %q, want via-https-proxy-h1", string(b1))
	}

	// 2) HTTPS CONNECT 经 HTTPS 正向代理
	resp2, err := client.Get(httpsUp.URL + "/secret")
	if err != nil {
		t.Fatalf("GET https via HTTPS proxy: %v", err)
	}
	b2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if string(b2) != "via-https-proxy-connect" {
		t.Fatalf("got %q, want via-https-proxy-connect", string(b2))
	}

	waitForFlowCount(t, s, 2)
}

// TestP2_HTTP2_ForwardProxy_ConnectAndPlain 验证 HTTP/2 正向代理（ALPN=h2）：
// 1) 直接发 HTTP/2 代理请求；2) RFC 9113 HTTP/2 CONNECT 隧道内跑 HTTPS MITM 解密。
func TestP2_HTTP2_ForwardProxy_ConnectAndPlain(t *testing.T) {
	s, cm, proxyAddr := newP2TestServer(t)

	httpUp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "h2-proxy-direct-ok")
	}))
	defer httpUp.Close()

	httpsUp := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "h2-connect-mitm-ok")
	}))
	defer httpsUp.Close()
	_ = s.SetUpstreamTLS(UpstreamTLSConfig{Insecure: true})

	pool := x509.NewCertPool()
	caPEM, err := os.ReadFile(cm.CAPEMPath())
	if err != nil {
		t.Fatalf("read CA PEM: %v", err)
	}
	pool.AppendCertsFromPEM(caPEM)

	h2ProxyTr := &http2.Transport{
		AllowHTTP: true,
		TLSClientConfig: &tls.Config{
			RootCAs:    pool,
			ServerName: "127.0.0.1",
			NextProtos: []string{"h2"},
		},
		DialTLSContext: func(ctx context.Context, network, _ string, cfg *tls.Config) (net.Conn, error) {
			return tls.Dial(network, proxyAddr, cfg)
		},
	}

	// 1) 直接通过 HTTP/2 正向代理发普通 HTTP 请求
	req1, _ := http.NewRequest(http.MethodGet, httpUp.URL+"/h2direct", nil)
	resp1, err := h2ProxyTr.RoundTrip(req1)
	if err != nil {
		t.Fatalf("H2 proxy direct GET failed: %v", err)
	}
	b1, _ := io.ReadAll(resp1.Body)
	resp1.Body.Close()
	if string(b1) != "h2-proxy-direct-ok" {
		t.Fatalf("got %q, want h2-proxy-direct-ok", string(b1))
	}

	// 2) 通过 HTTP/2 CONNECT 建立隧道，并在隧道内建立 TLS 到 httpsUp（由 qing MITM 解密）
	upURL, _ := url.Parse(httpsUp.URL)
	pr, pw := io.Pipe()
	connReq := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Scheme: "https", Host: upURL.Host},
		Host:   upURL.Host,
		Header: make(http.Header),
		Body:   pr,
	}
	connResp, err := h2ProxyTr.RoundTrip(connReq)
	if err != nil {
		t.Fatalf("H2 CONNECT failed: %v", err)
	}
	if connResp.StatusCode != http.StatusOK {
		t.Fatalf("H2 CONNECT status = %d, want 200", connResp.StatusCode)
	}
	defer connResp.Body.Close()
	defer pw.Close()

	// 把 H2 CONNECT stream 适配为 net.Conn，在其上做内层 HTTPS 请求
	tunnel := &pipeNetConn{r: connResp.Body, w: pw}
	innerTLS := tls.Client(tunnel, &tls.Config{
		RootCAs:    pool,
		ServerName: "127.0.0.1",
		NextProtos: []string{"http/1.1"},
	})
	if err := innerTLS.Handshake(); err != nil {
		t.Fatalf("inner TLS over H2 CONNECT failed: %v", err)
	}
	_, _ = fmt.Fprintf(innerTLS, "GET /inside-h2-connect HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", upURL.Host)
	innerResp, err := http.ReadResponse(bufio.NewReader(innerTLS), nil)
	if err != nil {
		t.Fatalf("read inner HTTP response: %v", err)
	}
	b2, _ := io.ReadAll(innerResp.Body)
	innerResp.Body.Close()
	_ = innerTLS.Close()
	if string(b2) != "h2-connect-mitm-ok" {
		t.Fatalf("inner body = %q, want h2-connect-mitm-ok", string(b2))
	}

	// 验证内层解密流量已落入列表（代理 goroutine 写完响应后异步 publish，短轮询避免时序竞态）
	waitForFlow(t, s, func(f *Flow) bool {
		return f.Path == "/inside-h2-connect" && strings.Contains(f.RespBody, "h2-connect-mitm-ok")
	})
}

func waitForFlow(t *testing.T, s *Server, match func(*Flow) bool) *Flow {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		for _, sm := range s.Flows() {
			if f := s.FlowByID(sm.ID); f != nil && match(f) {
				return f
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for expected flow in s.Flows() (total=%d)", len(s.Flows()))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitForFlowCount(t *testing.T, s *Server, min int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		if got := len(s.Flows()); got >= min {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected >=%d captured flows, got %d", min, len(s.Flows()))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type pipeNetConn struct {
	r io.ReadCloser
	w io.WriteCloser
}

func (p *pipeNetConn) Read(b []byte) (int, error)         { return p.r.Read(b) }
func (p *pipeNetConn) Write(b []byte) (int, error)        { return p.w.Write(b) }
func (p *pipeNetConn) Close() error                       { _ = p.w.Close(); return p.r.Close() }
func (p *pipeNetConn) LocalAddr() net.Addr                { return h2StaticAddr("127.0.0.1:0") }
func (p *pipeNetConn) RemoteAddr() net.Addr               { return h2StaticAddr("127.0.0.1:0") }
func (p *pipeNetConn) SetDeadline(t time.Time) error      { return nil }
func (p *pipeNetConn) SetReadDeadline(t time.Time) error  { return nil }
func (p *pipeNetConn) SetWriteDeadline(t time.Time) error { return nil }
