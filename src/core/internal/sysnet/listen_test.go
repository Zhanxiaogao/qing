package sysnet

import (
	"fmt"
	"io"
	"net"
	"runtime"
	"testing"
	"time"

	"qing/core/internal/testutil"
)

// 回归测试：IPv4 0.0.0.0:P 已被占位时，ListenTCP(":P") 必须直接报错，
// 绝不允许在 Windows / macOS 上静默滑落到 [::]:P 导致双栈分裂。
func TestListenTCP_WildcardRejectsOccupiedIPv4(t *testing.T) {
	testutil.RequireWildcardBind(t)
	squatter, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("起占位 IPv4 监听失败: %v", err)
	}
	defer squatter.Close()

	port := squatter.Addr().(*net.TCPAddr).Port
	ln, err := ListenTCP(fmt.Sprintf(":%d", port))
	if err == nil {
		_ = ln.Close()
		t.Fatalf("IPv4 0.0.0.0:%d 已被占用，ListenTCP(\":%d\") 却成功返回 %v（发生双栈分裂！）", port, port, ln.Addr())
	}
}

// Windows 回归测试：SO_EXCLUSIVEADDRUSE 必须拦住「某进程已占 127.0.0.1:P，另一个进程企图绑 0.0.0.0:P / :P」。
func TestListenTCP_WindowsExclusiveRejectsLoopbackSquatter(t *testing.T) {
	testutil.RequireWildcardBind(t)
	if runtime.GOOS != "windows" {
		t.Skip("SO_EXCLUSIVEADDRUSE 独占校验仅在 Windows 上由内核强制执行")
	}
	squatter, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("起占位 127.0.0.1 监听失败: %v", err)
	}
	defer squatter.Close()

	port := squatter.Addr().(*net.TCPAddr).Port
	if ln, err := ListenTCP(fmt.Sprintf(":%d", port)); err == nil {
		_ = ln.Close()
		t.Fatalf("127.0.0.1:%d 已被占用，ListenTCP(\":%d\") 却绑定成功", port, port)
	}
	if ln, err := ListenTCP(fmt.Sprintf("0.0.0.0:%d", port)); err == nil {
		_ = ln.Close()
		t.Fatalf("127.0.0.1:%d 已被占用，ListenTCP(\"0.0.0.0:%d\") 却绑定成功", port, port)
	}
}

// 正常空闲端口：ListenTCP(":0") 必须能正常接收入站 IPv4 回环连接并优雅关闭释放端口。
func TestListenTCP_WildcardAcceptsAndClosesCleanly(t *testing.T) {
	testutil.RequireWildcardBind(t)
	ln, err := ListenTCP(":0")
	if err != nil {
		t.Fatalf("ListenTCP(\":0\") 失败: %v", err)
	}
	ta, ok := ln.Addr().(*net.TCPAddr)
	if !ok || ta.Port <= 0 {
		_ = ln.Close()
		t.Fatalf("期望有效 TCPAddr 端口，实际 %v", ln.Addr())
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		c, aerr := ln.Accept()
		if aerr != nil {
			return
		}
		_, _ = c.Write([]byte("pong"))
		_ = c.Close()
	}()

	conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", ta.Port), 2*time.Second)
	if err != nil {
		_ = ln.Close()
		t.Fatalf("IPv4 回环拨号失败: %v", err)
	}
	b, _ := io.ReadAll(conn)
	_ = conn.Close()
	if string(b) != "pong" {
		_ = ln.Close()
		t.Fatalf("回环读到 %q，期望 pong", string(b))
	}
	<-done

	if err := ln.Close(); err != nil {
		t.Fatalf("Close 失败: %v", err)
	}
}

// 回环回归测试（本地 Windows 不弹防火墙）：ListenTCP("127.0.0.1:0") 正常收发并拒绝重复占位。
func TestListenTCP_LoopbackAcceptsAndRejectsOccupied(t *testing.T) {
	ln, err := ListenTCP("127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenTCP(127.0.0.1:0) 失败: %v", err)
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port
	if dup, derr := ListenTCP(fmt.Sprintf("127.0.0.1:%d", port)); derr == nil {
		_ = dup.Close()
		t.Fatalf("127.0.0.1:%d 已被占用，重复 ListenTCP 却成功", port)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		c, aerr := ln.Accept()
		if aerr != nil {
			return
		}
		_, _ = c.Write([]byte("pong"))
		_ = c.Close()
	}()

	conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		t.Fatalf("回环拨号失败: %v", err)
	}
	b, _ := io.ReadAll(conn)
	_ = conn.Close()
	if string(b) != "pong" {
		t.Fatalf("回环读到 %q，期望 pong", string(b))
	}
	<-done
}
