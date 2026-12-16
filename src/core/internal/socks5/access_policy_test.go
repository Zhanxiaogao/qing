package socks5

// SOCKS5 访问控制回归测试。
//
// 覆盖：
// - 来源白名单：被拒的连接必须立刻断开，一个字节都不解析；
// - RFC 1929 用户名/口令认证：正确凭据放行、错误凭据拒绝、未提供该方式时回 0xFF。

import (
	"io"
	"net"
	"testing"
	"time"
)

// startTestServer 在回环上起一个 SOCKS5 服务并返回其地址。
// 端口先由系统分配再交给 StartAt（StartAt 只接受具体地址，不接受 :0）。
func startTestServer(t *testing.T, p *AccessPolicy) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	s := New(addr, nil, nil)
	s.SetAccessPolicy(p)
	go func() { _ = s.StartAt(addr) }()
	t.Cleanup(func() { _ = s.Close() })

	// 等监听就绪（最多 2s）
	deadline := time.Now().Add(2 * time.Second)
	for {
		c, derr := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if derr == nil {
			_ = c.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("SOCKS5 服务未就绪: %v", derr)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return addr
}

func dialAndGreet(t *testing.T, addr string, methods ...byte) (net.Conn, [2]byte) {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))

	g := append([]byte{0x05, byte(len(methods))}, methods...)
	if _, err := c.Write(g); err != nil {
		t.Fatalf("write greeting: %v", err)
	}
	var resp [2]byte
	if _, err := io.ReadFull(c, resp[:]); err != nil {
		t.Fatalf("read greeting reply: %v", err)
	}
	return c, resp
}

func userPass(user, pass string) []byte {
	out := []byte{0x01, byte(len(user))}
	out = append(out, []byte(user)...)
	out = append(out, byte(len(pass)))
	return append(out, []byte(pass)...)
}

func authPolicy(user, pass string) *AccessPolicy {
	return &AccessPolicy{Credentials: func() (string, string) { return user, pass }}
}

// 配置了账号：客户端提供「用户名/口令」方式并给出正确凭据 → 0x05 0x02 + 0x01 0x00
func TestAccessPolicy_UserPassAccepted(t *testing.T) {
	addr := startTestServer(t, authPolicy("alice", "s3cr3t"))
	c, resp := dialAndGreet(t, addr, methodUserPass)
	if resp != [2]byte{0x05, methodUserPass} {
		t.Fatalf("握手应答 = %v，期望 [5 2]（要求用户名/口令）", resp)
	}
	if _, err := c.Write(userPass("alice", "s3cr3t")); err != nil {
		t.Fatalf("write creds: %v", err)
	}
	var ar [2]byte
	if _, err := io.ReadFull(c, ar[:]); err != nil {
		t.Fatalf("read auth reply: %v", err)
	}
	if ar != [2]byte{0x01, 0x00} {
		t.Fatalf("认证应答 = %v，期望 [1 0]（成功）", ar)
	}
}

// 口令错误 → 0x01 0x01，连接随即断开
func TestAccessPolicy_UserPassRejected(t *testing.T) {
	addr := startTestServer(t, authPolicy("alice", "s3cr3t"))
	c, _ := dialAndGreet(t, addr, methodUserPass)
	if _, err := c.Write(userPass("alice", "wrong")); err != nil {
		t.Fatalf("write creds: %v", err)
	}
	var ar [2]byte
	if _, err := io.ReadFull(c, ar[:]); err != nil {
		t.Fatalf("read auth reply: %v", err)
	}
	if ar != [2]byte{0x01, 0x01} {
		t.Fatalf("认证应答 = %v，期望 [1 1]（失败）", ar)
	}
}

// 要求认证但客户端只提供 NO AUTH → 必须回 0xFF（无可用认证方式），而不是放行
func TestAccessPolicy_NoAcceptableMethod(t *testing.T) {
	addr := startTestServer(t, authPolicy("alice", "s3cr3t"))
	_, resp := dialAndGreet(t, addr, methodNoAuth)
	if resp != [2]byte{0x05, 0xFF} {
		t.Fatalf("握手应答 = %v，期望 [5 255]（无可用认证方式）", resp)
	}
}

// 未配置账号 → 沿用 NO AUTH，保持历史行为
func TestAccessPolicy_NoAuthWhenUnconfigured(t *testing.T) {
	addr := startTestServer(t, &AccessPolicy{})
	_, resp := dialAndGreet(t, addr, methodNoAuth)
	if resp != [2]byte{0x05, methodNoAuth} {
		t.Fatalf("握手应答 = %v，期望 [5 0]（NO AUTH）", resp)
	}
}

// 来源白名单为 nil 时不受任何限制（默认行为）
func TestAccessPolicy_AllowClientNilMeansUnrestricted(t *testing.T) {
	addr := startTestServer(t, &AccessPolicy{})
	_, resp := dialAndGreet(t, addr, methodNoAuth)
	if resp[0] != 0x05 || resp[1] == 0xFF {
		t.Fatalf("未配置限制时不应被拒：应答 = %v", resp)
	}
}

// 被白名单拒绝的来源：连接立刻关闭，连版本字节都不该被解析
func TestAccessPolicy_DeniedClientClosedImmediately(t *testing.T) {
	addr := startTestServer(t, &AccessPolicy{
		AllowClient: func(string) bool { return false },
	})
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	// 发一个合法 SOCKS5 问候；被拒的连接不应有任何应答
	_, _ = c.Write([]byte{0x05, 0x01, 0x00})
	buf := make([]byte, 2)
	n, rerr := c.Read(buf)
	if rerr == nil && n > 0 {
		t.Fatalf("被拒来源仍收到 %d 字节应答: %v", n, buf[:n])
	}
}

// ：SOCKS4 没有认证字段，开代理认证时必须拒绝（否则认证形同虚设）。
func TestSOCKS4_RejectedWhenAuthConfigured(t *testing.T) {
	addr := startTestServer(t, authPolicy("u", "p"))
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	req := []byte{0x04, 0x01, 0x00, 0x50, 0, 0, 0, 1, 0}
	req = append(req, "example.com"...)
	req = append(req, 0)
	if _, err := c.Write(req); err != nil {
		t.Fatalf("write: %v", err)
	}
	var rep [8]byte
	if _, err := io.ReadFull(c, rep[:]); err != nil {
		t.Fatalf("read reply: %v", err)
	}
	if rep[1] != 0x5b {
		t.Fatalf("开认证时 SOCKS4 应回 0x5B，实际 0x%02x", rep[1])
	}
}
