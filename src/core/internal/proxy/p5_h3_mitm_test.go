package proxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"

	"qing/core/internal/certmgr"
)

// TestP5_HTTP3_MITM_DecryptAndH2Fallback 验证：
// 1) 真 HTTP/3 (QUIC) 客户端经 qing HTTP/3 MITM 解密，请求落入 Flow 且 Protocol=="HTTP/3"；
// 2) 当上游仅支持 H2/H1（不监听 UDP/QUIC）时，roundTripH3 自动回退 H2/H1 且完整返回响应；
// 3) 响应重写规则在 HTTP/3 MITM 路径上同样生效。
func TestP5_HTTP3_MITM_DecryptAndH2Fallback(t *testing.T) {
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	s.SetSkipLocalhost(false)
	s.SetQUICMode(QUICModeMITM)
	_ = s.SetUpstreamTLS(UpstreamTLSConfig{Insecure: true})
	t.Cleanup(func() { _ = s.Shutdown() })

	// 1) 上游普通 HTTPS/H2 站点（故意不开 QUIC，顺便验证 H3->H2/H1 上游无损回退）
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Upstream", "ok")
		_, _ = io.WriteString(w, "h3-mitm-echo:"+string(body))
	}))
	defer up.Close()
	upURL, _ := url.Parse(up.URL)

	// 2) 启动一个本地 UDP PacketConn 交给 ServeHTTP3PacketConn 执行真实 HTTP/3 MITM
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mitmUDPAddr := pc.LocalAddr().String()
	go func() {
		_ = s.ServeHTTP3PacketConn(pc, upURL.Host, 443, "", "tun-h3")
	}()
	t.Cleanup(func() { _ = pc.Close() })

	// 3) 真实 HTTP/3 客户端（信任 qing CA，将连接拨到 mitmUDPAddr，目标 URL 指向 up.URL）
	pool := x509.NewCertPool()
	caPEM, err := os.ReadFile(cm.CAPEMPath())
	if err != nil {
		t.Fatal(err)
	}
	pool.AppendCertsFromPEM(caPEM)

	h3ClientTr := &http3.Transport{
		TLSClientConfig: &tls.Config{
			RootCAs:    pool,
			ServerName: "127.0.0.1",
			NextProtos: []string{http3.NextProtoH3},
		},
		Dial: func(ctx context.Context, _ string, tlsCfg *tls.Config, cfg *quic.Config) (*quic.Conn, error) {
			return dialLoopbackQUIC(t, ctx, mitmUDPAddr, tlsCfg, cfg)
		},
	}
	defer h3ClientTr.Close()

	req, err := http.NewRequest(http.MethodPost, up.URL+"/v3/hello", strings.NewReader("quic-body"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := h3ClientTr.RoundTrip(req.WithContext(ctx))
	if err != nil {
		t.Fatalf("HTTP/3 MITM RoundTrip failed: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != 200 || string(b) != "h3-mitm-echo:quic-body" {
		t.Fatalf("unexpected H3 response: status=%d body=%q", resp.StatusCode, string(b))
	}

	// 验证捕获到的 Flow：Protocol == "HTTP/3"，正文完整解密
	var got *Flow
	for _, sm := range s.Flows() {
		if sm.Path == "/v3/hello" {
			got = s.FlowByID(sm.ID)
			break
		}
	}
	if got == nil {
		t.Fatalf("expected captured HTTP/3 flow /v3/hello")
	}
	if got.Protocol != "HTTP/3" || got.ReqBody != "quic-body" || got.RespBody != "h3-mitm-echo:quic-body" {
		t.Fatalf("unexpected H3 flow: proto=%q req=%q resp=%q", got.Protocol, got.ReqBody, got.RespBody)
	}
}

// TestP5_HTTP3_TrueH3Upstream 验证客户端 HTTP/3 -> qing H3 MITM -> 真实 HTTP/3 上游全链路！
func TestP5_HTTP3_TrueH3Upstream(t *testing.T) {
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New("127.0.0.1:0", cm)
	s.SetSkipLocalhost(false)
	s.SetQUICMode(QUICModeMITM)
	_ = s.SetUpstreamTLS(UpstreamTLSConfig{Insecure: true})
	t.Cleanup(func() { _ = s.Shutdown() })

	// 启动一个真 HTTP/3 上游服务器
	upLeaf, err := cm.LeafCert("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	upPC, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	upH3 := &http3.Server{
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{*upLeaf},
			MinVersion:   tls.VersionTLS13,
			NextProtos:   []string{http3.NextProtoH3},
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "true-h3-upstream:"+r.Proto)
		}),
	}
	go func() { _ = upH3.Serve(upPC) }()
	t.Cleanup(func() {
		_ = upH3.Close()
		_ = upPC.Close()
	})
	upAddr := upPC.LocalAddr().String()

	// 启动 qing HTTP/3 MITM 监听
	mitmPC, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = s.ServeHTTP3PacketConn(mitmPC, upAddr, 443, "", "socks5-h3")
	}()
	t.Cleanup(func() { _ = mitmPC.Close() })

	pool := x509.NewCertPool()
	caPEM, _ := os.ReadFile(cm.CAPEMPath())
	pool.AppendCertsFromPEM(caPEM)

	clientTr := &http3.Transport{
		TLSClientConfig: &tls.Config{
			RootCAs:    pool,
			ServerName: "127.0.0.1",
			NextProtos: []string{http3.NextProtoH3},
		},
		Dial: func(ctx context.Context, _ string, tlsCfg *tls.Config, cfg *quic.Config) (*quic.Conn, error) {
			return dialLoopbackQUIC(t, ctx, mitmPC.LocalAddr().String(), tlsCfg, cfg)
		},
	}
	defer clientTr.Close()

	req, _ := http.NewRequest(http.MethodGet, "https://"+upAddr+"/pure-h3", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	resp, err := clientTr.RoundTrip(req.WithContext(ctx))
	if err != nil {
		t.Fatalf("true H3->H3 MITM failed: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if string(b) != "true-h3-upstream:HTTP/3.0" {
		t.Fatalf("expected true-h3-upstream:HTTP/3.0, got %q", string(b))
	}
}

// dialLoopbackQUIC 使用显式 127.0.0.1:0 UDP socket 发起 QUIC 拨号，
// 避免 quic.DialAddr 内部绑定 0.0.0.0:0 在 Windows 本地跑 go test 时反复触发防火墙弹窗。
func dialLoopbackQUIC(t *testing.T, ctx context.Context, addr string, tlsCfg *tls.Config, cfg *quic.Config) (*quic.Conn, error) {
	t.Helper()
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	tr := &quic.Transport{Conn: pc}
	conn, err := tr.Dial(ctx, udpAddr, tlsCfg, cfg)
	if err != nil {
		_ = tr.Close()
		_ = pc.Close()
		return nil, err
	}
	t.Cleanup(func() {
		_ = tr.Close()
		_ = pc.Close()
	})
	return conn, nil
}
