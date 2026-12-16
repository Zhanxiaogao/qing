//go:build windows

package proxy

// ARP 表 → MAC（Windows）。
//
// 只在「新客户端第一次出现」时异步调用一次，且整表缓存 5 秒；
// 不进入请求热路径，也不做主动探测（SendARP 会发包，没必要）。

import (
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	arpCacheMu sync.Mutex
	arpCacheAt time.Time
	arpCache   map[string]string
)

func lookupMAC(ip string) string {
	arpCacheMu.Lock()
	if time.Since(arpCacheAt) > 5*time.Second || arpCache == nil {
		arpCache = readARPTable()
		arpCacheAt = time.Now()
	}
	m := arpCache[ip]
	arpCacheMu.Unlock()
	return m
}

func readARPTable() map[string]string {
	out := map[string]string{}
	cmd := exec.Command("arp", "-a")
	// 桌面壳是 windowsgui：不设 HideWindow 会闪一个黑框
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	data, err := cmd.Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(strings.TrimSpace(line))
		if len(f) < 2 {
			continue
		}
		if !looksLikeIPv4(f[0]) {
			continue
		}
		if mac := normalizeMAC(f[1]); mac != "" {
			out[f[0]] = mac
		}
	}
	return out
}
