package socks5

// 握手读超时与「转发前解除超时」的回归测试。
//
// 两个方向都要守住：
// - 加了超时：连上却不发字节的客户端必须被踢掉（否则每个连接永久占一个 goroutine）。
// - 但**只在握手阶段**生效：请求读完必须解除，不然长连接隧道（下载/上传可能几分钟）
// 会在超时点被无声掐断 —— 后者是这次改动最容易引入的新缺陷，所以专门有一条测试。

import (
	"io"
	"net"
	"testing"
	"time"

	"qing/core/internal/testutil"
)

// startEchoServer 起一个把收到的字节原样回写的靶子。
func startEchoServer(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("echo 监听失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	return ln
}

// startSOCKS 起一个 SOCKS 服务端（直接驱动 handleConn，避免依赖具体监听入口）。
func startSOCKS(t *testing.T, s *Server) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("SOCKS 监听失败: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.handleConn(c)
		}
	}()
	return ln
}

// 连上但不发任何字节的客户端，必须在握手超时后被服务端关闭。
//
// 反证方式：断言「关闭发生得很快」（< 1.5s）。旧实现没有 deadline，
// 服务端永不关闭，本用例会一直卡到测试自己设的 3s 读超时才返回 —— 断言即失败。
func TestHandshakeTimeoutClosesSilentClient(t *testing.T) {
	s := New("127.0.0.1:0", nil, nil)
	s.hsTimeout = 150 * time.Millisecond
	ln := startSOCKS(t, s)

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
		t.Fatalf("静默客户端在 %v 后才断开（上限 %v）—— 说明握手阶段没有读超时（期望 ~150ms）", elapsed, limit)
	}
	t.Logf("静默客户端在 %v 后被断开（handshakeTimeout=%v）", elapsed, s.handshakeTimeout())
}

// 握手完成后必须**解除**读超时：否则一条「静默一会儿再发数据」的长连接会被掐断。
//
// 手法：把握手超时压到 200ms，握手成功后故意空等 600ms（> 3 倍超时），
// 再发数据穿过隧道。能收到回显即证明转发阶段没有残留 deadline。
func TestHandshakeDeadlineClearedBeforeRelay(t *testing.T) {
	echo := startEchoServer(t)
	echoAddr := echo.Addr().(*net.TCPAddr)

	s := New("127.0.0.1:0", nil, nil)
	s.hsTimeout = 200 * time.Millisecond
	ln := startSOCKS(t, s)

	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial 失败: %v", err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))

	// 1) 问候：VER=5, NMETHODS=1, METHOD=no-auth
	if _, err := c.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		t.Fatalf("写问候失败: %v", err)
	}
	greet := make([]byte, 2)
	if _, err := io.ReadFull(c, greet); err != nil {
		t.Fatalf("读问候应答失败: %v", err)
	}
	if greet[0] != 0x05 || greet[1] != 0x00 {
		t.Fatalf("问候应答 = %v，want 05 00", greet)
	}

	// 2) CONNECT 到回显靶子
	req := []byte{0x05, 0x01, 0x00, 0x01}
	req = append(req, echoAddr.IP.To4()...)
	req = append(req, byte(echoAddr.Port>>8), byte(echoAddr.Port&0xff))
	if _, err := c.Write(req); err != nil {
		t.Fatalf("写 CONNECT 失败: %v", err)
	}
	reply := make([]byte, 10)
	if _, err := io.ReadFull(c, reply); err != nil {
		t.Fatalf("读 CONNECT 应答失败: %v", err)
	}
	if reply[1] != 0x00 {
		t.Fatalf("CONNECT 被拒，应答码 = 0x%02x", reply[1])
	}

	// 3) 关键一步：空等远超握手超时的时间，再发数据。
	time.Sleep(600 * time.Millisecond)

	if _, err := c.Write([]byte("ping")); err != nil {
		t.Fatalf("空等后写数据失败（隧道已被超时掐断？）: %v", err)
	}
	got := make([]byte, 4)
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("空等后读回显失败（转发阶段残留了读超时？）: %v", err)
	}
	if string(got) != "ping" {
		t.Fatalf("回显 = %q，want \"ping\"", got)
	}
}
