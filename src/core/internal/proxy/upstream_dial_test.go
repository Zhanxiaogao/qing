package proxy

// 上游代理拨号测试。
//
// 修复目标：SOCKS 隧道 / 裸 TCP 以前直接 net.Dial，完全绕过 SetUpstreamProxy。
// 配了 Clash / 公司代理时这些流量会直连出去，表现为「能抓但请求不通」。
// 这里用真实的 HTTP CONNECT / SOCKS5 上游，验证 dialTarget 真的走了上游。

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"qing/core/internal/socks5"
)

func echoServer(t *testing.T) (net.Listener, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(c)
		}
	}()
	return ln, ln.Addr().String()
}

func TestDialTarget_ViaHTTPConnectProxy(t *testing.T) {
	echoLn, target := echoServer(t)
	_ = echoLn

	gotTarget := make(chan string, 1)
	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer proxyLn.Close()
	go func() {
		c, err := proxyLn.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		br := bufio.NewReader(c)
		req, err := http.ReadRequest(br)
		if err != nil {
			return
		}
		gotTarget <- req.Host
		_, _ = c.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
		_, _ = io.Copy(c, br)
	}()

	s := newTestServer(512 * 1024)
	if err := s.SetUpstreamProxy("http://" + proxyLn.Addr().String()); err != nil {
		t.Fatal(err)
	}
	conn, err := s.dialTargetTimeout(target)
	if err != nil {
		t.Fatalf("dialTarget: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("echo=%q err=%v", buf, err)
	}
	select {
	case got := <-gotTarget:
		if got != target {
			t.Fatalf("上游收到的 CONNECT 目标=%q，期望 %q", got, target)
		}
	default:
		t.Fatal("HTTP CONNECT 上游没有收到请求")
	}
}

func TestDialTarget_ViaSOCKS5Proxy(t *testing.T) {
	_, target := echoServer(t)

	// 取一个空闲端口给测试 SOCKS5 上游（Server 没有暴露实际监听地址）。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	socksAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	socksSrv := socks5.New(socksAddr, nil, nil)
	if err := socksSrv.StartBackground(socksAddr); err != nil {
		t.Fatalf("start socks upstream: %v", err)
	}
	defer socksSrv.Close()

	s := newTestServer(512 * 1024)
	if err := s.SetUpstreamProxy("socks5://" + socksAddr); err != nil {
		t.Fatal(err)
	}
	conn, err := s.dialTargetTimeout(target)
	if err != nil {
		t.Fatalf("dialTarget: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "ping" {
		t.Fatalf("echo=%q err=%v", buf, err)
	}
}
