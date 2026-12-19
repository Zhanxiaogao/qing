package sysproc

import (
	"path/filepath"
	"strconv"
	"strings"
)

// parseLsofTCPPorts 解析 `lsof -nP -iTCP -Fpn` 的机器可读输出，返回「本地源端口 → PID」映射。
//
// 之所以只取本地端端口（`->` 左侧）且优先保留已建立/活跃连接（非纯监听端口）：
// 客户端发起抓包请求时本地端口为随机源端口，而同一进程若同时监听其他端口，
// 优先保留带 `->` 的出站连接条目可避免被无关监听端口干扰。
func parseLsofTCPPorts(out []byte) map[int]int {
	ports := make(map[int]int)
	established := make(map[int]bool)
	curPID := 0
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			pid, err := strconv.Atoi(strings.TrimSpace(line[1:]))
			if err == nil && pid > 0 {
				curPID = pid
			} else {
				curPID = 0
			}
		case 'n':
			if curPID <= 0 {
				continue
			}
			addrPart := strings.TrimSpace(line[1:])
			isConn := false
			if idx := strings.Index(addrPart, "->"); idx >= 0 {
				addrPart = addrPart[:idx]
				isConn = true
			}
			port := extractAddrPort(addrPart)
			if port <= 0 || port > 65535 {
				continue
			}
			if _, exists := ports[port]; !exists || (isConn && !established[port]) {
				ports[port] = curPID
				if isConn {
					established[port] = true
				}
			}
		}
	}
	return ports
}

func extractAddrPort(addr string) int {
	addr = strings.TrimSpace(addr)
	if addr == "" || addr == "*:*" {
		return 0
	}
	colon := strings.LastIndexByte(addr, ':')
	if colon < 0 || colon+1 >= len(addr) {
		return 0
	}
	p, err := strconv.Atoi(strings.TrimSpace(addr[colon+1:]))
	if err != nil {
		return 0
	}
	return p
}

// macDisplayNameFromPath 从可执行路径推导展示名：若位于 `.app/Contents/...` 内，
// 提取最外层主 `.app` bundle 名（如 Chrome Helper 归并到 Google Chrome），
// 否则返回可执行文件基础名。
func macDisplayNameFromPath(exePath string) string {
	p := strings.TrimSpace(exePath)
	if p == "" {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(p), "/")
	for i := 0; i < len(parts); i++ {
		seg := parts[i]
		if strings.EqualFold(seg, ".app") {
			continue
		}
		if len(seg) > 4 && strings.EqualFold(seg[len(seg)-4:], ".app") {
			// 确认是 .app/Contents/... 结构，或路径末端就是 .app
			if i+1 < len(parts) && strings.EqualFold(parts[i+1], "Contents") {
				return seg[:len(seg)-4]
			}
		}
	}
	return filepath.Base(p)
}
