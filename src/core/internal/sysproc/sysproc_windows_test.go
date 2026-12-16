//go:build windows

package sysproc

import (
	"net"
	"testing"
	"time"
)

// 覆盖 T13 的整表快照缓存：能查到自己的监听端口、TTL 内复用同一份快照、
// 端口关掉后快照过期即不再报告。
func TestInfoByLocalPort_SnapshotCache(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	name, path := InfoByLocalPort(port)
	if name == "" || path == "" {
		ln.Close()
		t.Fatalf("InfoByLocalPort(%d) = %q/%q，want 本进程（监听中的端口必须能查到）", port, name, path)
	}

	// 同一个 TTL 窗口里必须返回同样结果（走缓存，不重新枚举）
	name2, path2 := InfoByLocalPort(port)
	if name2 != name || path2 != path {
		ln.Close()
		t.Fatalf("TTL 内两次结果不一致：%q/%q vs %q/%q", name, path, name2, path2)
	}

	ln.Close()
	time.Sleep(tcpSnapshotTTL + 300*time.Millisecond)
	if n, _ := InfoByLocalPort(port); n != "" {
		t.Fatalf("端口已关闭且快照过期，仍报告进程 %q", n)
	}
}

func TestInfoByLocalPort_RejectsInvalidPort(t *testing.T) {
	for _, p := range []int{0, -1, 65536} {
		if n, path := InfoByLocalPort(p); n != "" || path != "" {
			t.Fatalf("InfoByLocalPort(%d) = %q/%q，want 空", p, n, path)
		}
	}
}
