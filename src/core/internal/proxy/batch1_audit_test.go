package proxy

import (
	"bufio"
	"bytes"
	"context"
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

func TestC01_StaleReusedConnDoesNotRetryPOSTAfterWrite(t *testing.T) {
	var postHits atomic.Int32
	var getHits atomic.Int32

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
			go func(conn net.Conn) {
				defer conn.Close()
				br := bufio.NewReader(conn)
				for {
					req, err := http.ReadRequest(br)
					if err != nil {
						return
					}
					_, _ = io.Copy(io.Discard, req.Body)
					_ = req.Body.Close()
					switch {
					case req.URL.Path == "/warmup":
						_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: keep-alive\r\n\r\nok")
					case req.Method == http.MethodPost && req.URL.Path == "/submit":
						postHits.Add(1)
						// 服务端已接收并执行 POST，但未返回任何响应字节即断链
						return
					case req.Method == http.MethodGet && req.URL.Path == "/readonly":
						n := getHits.Add(1)
						if n == 1 {
							return
						}
						_, _ = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nConnection: close\r\n\r\nretok")
						return
					}
				}
			}(c)
		}
	}()

	srv := New("127.0.0.1:0", nil)
	tr := &http.Transport{
		MaxIdleConnsPerHost: 4,
		DisableKeepAlives:   false,
	}
	defer tr.CloseIdleConnections()

	baseURL := "http://" + ln.Addr().String()

	// 1) 预热一条可复用的 keep-alive 连接，然后发送 POST：服务端计数后断链，绝不可重试
	warmReq, _ := http.NewRequest(http.MethodGet, baseURL+"/warmup", nil)
	warmResp, err := srv.roundTrip(tr, warmReq, nil)
	if err != nil {
		t.Fatalf("warmup failed: %v", err)
	}
	_, _ = io.Copy(io.Discard, warmResp.Body)
	_ = warmResp.Body.Close()

	postBody := []byte("order=1")
	postReq, _ := http.NewRequest(http.MethodPost, baseURL+"/submit", bytes.NewReader(postBody))
	postReq.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(postBody)), nil
	}
	resp, err := srv.roundTrip(tr, postReq, nil)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err == nil {
		t.Fatalf("expected POST error on server drop, got nil")
	}
	if got := postHits.Load(); got != 1 {
		t.Fatalf("POST must not be retried after write; server received %d times", got)
	}

	// 2) 预热一条 keep-alive 连接，再发 GET：只读安全方法允许自动重建连接重试 1 次
	warmReq2, _ := http.NewRequest(http.MethodGet, baseURL+"/warmup", nil)
	warmResp2, err := srv.roundTrip(tr, warmReq2, nil)
	if err != nil {
		t.Fatalf("warmup2 failed: %v", err)
	}
	_, _ = io.Copy(io.Discard, warmResp2.Body)
	_ = warmResp2.Body.Close()

	getReq, _ := http.NewRequest(http.MethodGet, baseURL+"/readonly", nil)
	getResp, err := srv.roundTrip(tr, getReq, nil)
	if err != nil {
		t.Fatalf("GET on stale reused conn should retry and succeed, got err: %v", err)
	}
	body, _ := io.ReadAll(getResp.Body)
	_ = getResp.Body.Close()
	if string(body) != "retok" || getHits.Load() != 2 {
		t.Fatalf("expected retok with 2 attempts, got body=%q hits=%d", string(body), getHits.Load())
	}
}

func TestC01_H3AndH2CFallbackSafetyBoundary(t *testing.T) {
	ctx := context.Background()
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()

	// H3：拨号/握手阶段失败 → 任意方法可降级；连接建立后结果未知 → 仅只读方法可降级
	if !canFallbackFromH3(ctx, http.MethodPost, true, errors.New("quic handshake failed")) {
		t.Fatal("H3 dial failure should allow POST fallback")
	}
	if canFallbackFromH3(ctx, http.MethodPost, false, io.EOF) {
		t.Fatal("H3 post-connect EOF must not fallback POST")
	}
	if !canFallbackFromH3(ctx, http.MethodGet, false, io.EOF) {
		t.Fatal("H3 post-connect EOF should allow GET fallback")
	}
	if canFallbackFromH3(canceledCtx, http.MethodGet, true, context.Canceled) {
		t.Fatal("H3 must never fallback when context is canceled")
	}

	// h2c：未拨通或协议序言拒绝 → 任意方法可降级；其它断链 → 仅只读方法可降级
	if !canFallbackFromH2C(ctx, http.MethodPost, false, errors.New("http2: frame too large")) {
		t.Fatal("h2c protocol rejection should allow POST fallback")
	}
	if canFallbackFromH2C(ctx, http.MethodPost, false, io.EOF) {
		t.Fatal("h2c post-connect EOF must not fallback POST")
	}
	if canFallbackFromH2C(ctx, http.MethodPut, false, io.EOF) {
		t.Fatal("h2c post-connect EOF must not fallback PUT")
	}
	if !canFallbackFromH2C(ctx, http.MethodHead, false, io.EOF) {
		t.Fatal("h2c post-connect EOF should allow HEAD fallback")
	}
}

func TestC02_ReplaceRequestPathUpdatesOutboundRequestURI(t *testing.T) {
	var gotURI atomic.Value
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURI.Store(r.RequestURI)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer target.Close()

	srv := New("127.0.0.1:0", nil)
	setRulesInMemory(srv, []*Rule{{
		ID:         "r-replace-path",
		Enabled:    true,
		Kind:       "request",
		Type:       typeReplaceRequest,
		URLPattern: "*/old",
		ReqPath:    "/new",
	}})
	proxySrv := httptest.NewServer(http.HandlerFunc(srv.handlePlainHTTP))
	defer proxySrv.Close()

	pu, _ := url.Parse(proxySrv.URL)
	client := &http.Client{
		Transport: &http.Transport{Proxy: http.ProxyURL(pu)},
		Timeout:   5 * time.Second,
	}
	resp, err := client.Get(target.URL + "/old")
	if err != nil {
		t.Fatalf("proxy GET failed: %v", err)
	}
	_ = resp.Body.Close()

	if got, _ := gotURI.Load().(string); got != "/new" {
		t.Fatalf("expected target RequestURI=/new, got %q", got)
	}
}

func TestC03_RedirectPreserveHostAcrossHTTPAndOutboundHelper(t *testing.T) {
	var gotHost atomic.Value
	targetB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost.Store(r.Host)
		w.WriteHeader(http.StatusOK)
	}))
	defer targetB.Close()
	tbURL, _ := url.Parse(targetB.URL)

	for _, preserve := range []bool{false, true} {
		srv := New("127.0.0.1:0", nil)
		setRulesInMemory(srv, []*Rule{{
			ID:           "r-redir",
			Enabled:      true,
			Kind:         "request",
			Type:         typeRedirect,
			URLPattern:   "*origin-a.test*",
			RedirectTo:   targetB.URL + "/*",
			PreserveHost: preserve,
		}})
		proxySrv := httptest.NewServer(http.HandlerFunc(srv.handlePlainHTTP))
		pu, _ := url.Parse(proxySrv.URL)
		client := &http.Client{
			Transport: &http.Transport{Proxy: http.ProxyURL(pu)},
			Timeout:   5 * time.Second,
		}
		gotHost.Store("")
		resp, err := client.Get("http://origin-a.test/api/v1")
		proxySrv.Close()
		if err != nil {
			t.Fatalf("preserve=%v proxy GET failed: %v", preserve, err)
		}
		_ = resp.Body.Close()

		want := tbURL.Host
		if preserve {
			want = "origin-a.test"
		}
		if got, _ := gotHost.Load().(string); got != want {
			t.Fatalf("preserve=%v expected outbound Host=%q, got %q", preserve, want, got)
		}

		// 同步验证 H2/H3 路径共用的 resolveOutboundHost
		f := &Flow{Scheme: "https", Host: "origin-a.test", Path: "/api/v1", URL: "https://origin-a.test/api/v1"}
		req, _ := http.NewRequest(http.MethodGet, "https://origin-a.test/api/v1", nil)
		req.Host = "origin-a.test"
		body := []byte(nil)
		srv.rewriteRequestPhase(f, req, &body)
		outReq, _ := http.NewRequest(req.Method, f.URL, nil)
		h := resolveOutboundHost(f, outReq, req.Host, "origin-a.test")
		if h != want {
			t.Fatalf("preserve=%v resolveOutboundHost=%q, want %q", preserve, h, want)
		}
	}
}

func TestC04_PlainHTTPPreservesEncodedPath(t *testing.T) {
	var gotURIs []string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURIs = append(gotURIs, r.RequestURI)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	srv := New("127.0.0.1:0", nil)
	proxySrv := httptest.NewServer(http.HandlerFunc(srv.handlePlainHTTP))
	defer proxySrv.Close()

	tu, _ := url.Parse(target.URL)
	pURL, _ := url.Parse(proxySrv.URL)

	cases := []string{
		"/files/a%2Fb?k=1",
		"/search/a%3Fb%23c",
	}
	for _, rawPath := range cases {
		conn, err := net.DialTimeout("tcp", pURL.Host, 3*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		rawReq := "GET http://" + tu.Host + rawPath + " HTTP/1.1\r\nHost: " + tu.Host + "\r\nConnection: close\r\n\r\n"
		if _, err := io.WriteString(conn, rawReq); err != nil {
			_ = conn.Close()
			t.Fatal(err)
		}
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			_ = conn.Close()
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		_ = conn.Close()
	}

	if len(gotURIs) != len(cases) {
		t.Fatalf("expected %d requests, got %d", len(cases), len(gotURIs))
	}
	for i, want := range cases {
		if gotURIs[i] != want {
			t.Fatalf("case %d: target got RequestURI=%q, want %q", i, gotURIs[i], want)
		}
	}
}

func TestC05_DirectoryRedirectNoDoubleEscape(t *testing.T) {
	orig, err := url.Parse("https://hello.com/a%20b/x%2Fy?foo=1%202")
	if err != nil {
		t.Fatal(err)
	}
	got, ok := redirectTarget(orig, "https://world.com/new/*", "")
	if !ok {
		t.Fatal("expected redirect ok")
	}
	want := "https://world.com/new/a%20b/x%2Fy?foo=1%202"
	if got != want {
		t.Fatalf("redirectTarget=%q, want %q", got, want)
	}
	if strings.Contains(got, "%25") {
		t.Fatalf("unexpected double escaping in %q", got)
	}
}
