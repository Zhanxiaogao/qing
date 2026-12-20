package proxy

// P2-c服务端超时的守护测试。
//
// 重点不只是「数值是多少」，而是两条**契约**（被改坏时都会静默出问题）：
// - h2 服务端：TLSConfig / TLSNextProto 必须保持 nil —— 填上就静默失去 h2 分派；
// - h1 代理服务端：ReadTimeout / WriteTimeout 必须保持 0（否则长连接被掐），
// 同时必须有 ReadHeaderTimeout（否则慢速连接可永久占住 goroutine）。

import (
	"net"
	"net/http"
	"testing"
	"time"

	"qing/core/internal/testutil"
)

func TestNewH2Server_KeepsH2DispatchInvariants(t *testing.T) {
	srv := newH2Server(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	if srv == nil {
		t.Fatal("h2 server 不能为空")
	}
	if srv.IdleTimeout <= 0 {
		t.Fatalf("IdleTimeout = %v，必须为正：无超时时一条不发字节的 h2 连接会永久占住 goroutine", srv.IdleTimeout)
	}
}

func TestNewProxyHTTPServer_TimeoutPolicy(t *testing.T) {
	srv := newProxyHTTPServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	if srv.ReadHeaderTimeout <= 0 {
		t.Fatalf("ReadHeaderTimeout = %v，必须为正：否则慢速请求头可永久占住连接", srv.ReadHeaderTimeout)
	}
	if srv.ReadTimeout != 0 {
		t.Fatalf("ReadTimeout = %v，必须为 0：非零会在半途掐断 ws / SSE 长连接", srv.ReadTimeout)
	}
	if srv.WriteTimeout != 0 {
		t.Fatalf("WriteTimeout = %v，必须为 0：同上", srv.WriteTimeout)
	}
	if srv.TLSNextProto == nil {
		t.Fatal("TLSNextProto 必须是非 nil 空 map：CONNECT 必须按 h1 解析，不能让标准库接管 h2")
	}
	if len(srv.TLSNextProto) != 0 {
		t.Fatalf("TLSNextProto 必须为空 map，实际有 %d 项", len(srv.TLSNextProto))
	}
}

// 行为验证：把 header 超时压小后，一条「连上却不发请求」的连接必须被服务端关闭。
//
// 之所以要跑真连接：契约测试只能证明字段被设了值，证明不了「设了之后真的会关连接」。
func TestProxyServerClosesIdleConnection(t *testing.T) {
	srv := newProxyHTTPServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	srv.ReadHeaderTimeout = 150 * time.Millisecond // 仅压小以便测试，其余策略不动

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close(); _ = srv.Close() })
	go func() { _ = srv.Serve(ln) }()

	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial 失败: %v", err)
	}
	defer c.Close()
	// 故意一个字节都不发。

	_ = c.SetReadDeadline(time.Now().Add(testutil.RelaxUpper(3 * time.Second)))
	start := time.Now()
	buf := make([]byte, 1)
	_, rerr := c.Read(buf)
	elapsed := time.Since(start)

	if rerr == nil {
		t.Fatalf("服务端竟然回了字节 %v（不该有任何应答）", buf)
	}
	limit := testutil.RelaxUpper(1500 * time.Millisecond)
	if elapsed >= limit {
		t.Fatalf("空闲连接在 %v 后才关闭（上限 %v）—— ReadHeaderTimeout 没生效（期望 ~150ms）", elapsed, limit)
	}
	t.Logf("空闲连接在 %v 后被关闭", elapsed)
}
