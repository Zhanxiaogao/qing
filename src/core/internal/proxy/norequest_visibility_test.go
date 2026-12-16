package proxy

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"qing/core/internal/certmgr"
)

// dialTunnel 通过代理发一条 CONNECT，读到 200 后返回裸连接。
// 只读 200 响应头、不预读后续 TLS 字节，避免把 ClientHello 抢走。
func dialTunnel(t *testing.T, proxyAddr, target string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", proxyAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("连接代理失败: %v", err)
	}
	req := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	if _, err := conn.Write([]byte(req)); err != nil {
		_ = conn.Close()
		t.Fatalf("写 CONNECT 失败: %v", err)
	}
	head := make([]byte, 0, 128)
	one := make([]byte, 1)
	for len(head) < 4096 {
		n, err := conn.Read(one)
		if n > 0 {
			head = append(head, one[0])
		}
		if err != nil {
			_ = conn.Close()
			t.Fatalf("读 CONNECT 响应失败: %v（已读 %q）", err, string(head))
		}
		if bytes.HasSuffix(head, []byte("\r\n\r\n")) {
			break
		}
	}
	if !strings.Contains(string(head), " 200 ") {
		_ = conn.Close()
		t.Fatalf("CONNECT 未返回 200: %q", string(head))
	}
	return conn
}

func waitTunnelFlow(t *testing.T, ch <-chan *Flow, pred func(*Flow) bool) *Flow {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case f := <-ch:
			if f == nil || f.Pending {
				continue
			}
			if f.Tunnel && f.Method == http.MethodConnect && pred(f) {
				return f
			}
		case <-deadline:
			t.Fatal("3 秒内没有收到预期的 CONNECT 隧道行")
			return nil
		}
	}
}

// TestNoRequestTunnelIsVisible 守住「TLS 建连成功但一个 HTTP 请求都没发」的可见性：
// 这正是 aliyun-oss-android 校验证书失败后立刻 close 的形态，以前列表里完全没有行。
func TestNoRequestTunnelIsVisible(t *testing.T) {
	cases := []struct {
		name   string
		protos []string
	}{
		{name: "h1", protos: []string{"http/1.1"}},
		{name: "h2", protos: []string{"h2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cm, err := certmgr.NewManager(t.TempDir())
			if err != nil {
				t.Fatalf("certmgr.NewManager: %v", err)
			}
			s := New("127.0.0.1:0", cm)
			// 不连真实上游：直接走父域兜底，避免测试依赖外网。
			s.upCertFetch = func(host, sni string) (*x509.Certificate, error) {
				return nil, errors.New("test: skip upstream cert")
			}
			ch := s.Subscribe()
			defer s.Unsubscribe(ch)
			addr := startProxy(t, s)

			conn := dialTunnel(t, addr, "example.com:443")
			tlsConn := tls.Client(conn, &tls.Config{
				InsecureSkipVerify: true,
				ServerName:         "example.com",
				NextProtos:         tc.protos,
			})
			if err := tlsConn.Handshake(); err != nil {
				_ = conn.Close()
				t.Fatalf("客户端 TLS 握手失败: %v", err)
			}
			// 握手成功后什么都不发，直接关闭 —— 模拟 SDK 证书校验失败后的行为。
			_ = tlsConn.Close()

			f := waitTunnelFlow(t, ch, func(f *Flow) bool {
				return strings.Contains(f.Error, "未发送 HTTP")
			})
			if f.Host != "example.com" {
				t.Errorf("隧道行 Host = %q，want example.com", f.Host)
			}
			if f.StatusCode != 0 {
				t.Errorf("隧道行 StatusCode 应为 0，实际 %d", f.StatusCode)
			}
		})
	}
}

// TestUpstreamDialFailIsVisible 守住「上游拨号失败也要出一行」。
// 用 localhost:1 让拨号立刻失败，避免等 10 秒超时。
func TestUpstreamDialFailIsVisible(t *testing.T) {
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := New("127.0.0.1:0", cm)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)
	addr := startProxy(t, s)

	conn := dialTunnel(t, addr, "localhost:1")
	_ = conn.Close()

	f := waitTunnelFlow(t, ch, func(f *Flow) bool {
		return strings.Contains(f.Error, "上游拨号失败")
	})
	if f.Host != "localhost" {
		t.Errorf("隧道行 Host = %q，want localhost", f.Host)
	}
}

// TestFetchUpstreamCert 用本地 TLS 服务验证「直连上游取证书」这一步。
func TestFetchUpstreamCert(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer up.Close()

	s := New("127.0.0.1:0", nil)
	cert, err := s.fetchUpstreamCert(up.Listener.Addr().String(), "")
	if err != nil {
		t.Fatalf("fetchUpstreamCert: %v", err)
	}
	if cert == nil {
		t.Fatal("fetchUpstreamCert 返回 nil 证书")
	}
	if len(cert.DNSNames)+len(cert.IPAddresses) == 0 {
		t.Errorf("上游证书应至少有一个 SAN，实际 DNS=%v IP=%v", cert.DNSNames, cert.IPAddresses)
	}
}

// TestUpstreamCertCache 验证同一 SNI 只取一次证书（单飞 + 缓存）。
func TestUpstreamCertCache(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer up.Close()

	s := New("127.0.0.1:0", nil)
	var calls atomic.Int32
	s.upCertFetch = func(host, sni string) (*x509.Certificate, error) {
		calls.Add(1)
		return up.Certificate(), nil
	}
	if c := s.upstreamCertFor("example.com:443", "example.com"); c == nil {
		t.Fatal("第一次取证书返回 nil")
	}
	if c := s.upstreamCertFor("example.com:443", "example.com"); c == nil {
		t.Fatal("第二次取证书返回 nil")
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("同一 SNI 应只请求一次，实际 %d 次", got)
	}
	if c := s.upstreamCertFor("other.example.com:443", "other.example.com"); c == nil {
		t.Fatal("不同 SNI 取证书返回 nil")
	}
	if got := calls.Load(); got != 2 {
		t.Errorf("不同 SNI 应再请求一次，实际 %d 次", got)
	}
}
