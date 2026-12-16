//go:build darwin

package proxy

// macOS 的 ARP 表读取。
//
// 与 Windows 版同样的策略：只在「新客户端第一次出现」时读一次，缓存 5 秒，
// 不做主动探测（ARP 扫描会打扰网络）。
//
// arp -an 的输出形如：
//
// ? (192.168.1.5) at 3c:22:fb:1:2:3 on en0 ifscope [ethernet]
// ? (192.168.1.9) at (incomplete) on en0 ifscope [ethernet]

import (
	"os/exec"
	"strings"
	"sync"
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
	data, err := exec.Command("arp", "-an").Output()
	if err != nil {
		return out
	}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		open := strings.Index(line, "(")
		closeIdx := strings.Index(line, ")")
		if open < 0 || closeIdx <= open {
			continue
		}
		ip := line[open+1 : closeIdx]
		if !looksLikeIPv4(ip) {
			continue
		}
		rest := line[closeIdx+1:]
		atIdx := strings.Index(rest, " at ")
		if atIdx < 0 {
			continue
		}
		fields := strings.Fields(rest[atIdx+4:])
		if len(fields) == 0 {
			continue
		}
		// (incomplete) 会被 normalizeMAC 判空，天然过滤
		if mac := normalizeMAC(fields[0]); mac != "" {
			out[ip] = mac
		}
	}
	return out
}
