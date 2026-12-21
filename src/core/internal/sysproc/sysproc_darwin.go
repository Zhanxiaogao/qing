//go:build darwin

package sysproc

import (
	"context"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// macOS 端口 → 进程归属采用与 Windows 对齐的 2s 整表 TCP 快照 + 未命中立即重建 +
// 2s 负缓存策略，避免 HTTP/2 多路复用下反复拉起 lsof/ps 拖慢抓包主链路。

const (
	tcpSnapshotTTL = 2 * time.Second
	tcpMissTTL     = 2 * time.Second
	lsofTimeout    = 2 * time.Second
)

type tcpSnapshot struct {
	at    time.Time
	ports map[int]int

	mu    sync.Mutex
	paths map[int]string
}

var (
	tcpBuildMu sync.Mutex
	tcpSnapMu  sync.RWMutex
	tcpSnap    *tcpSnapshot

	tcpMissMu    sync.Mutex
	tcpMissPorts = map[int]time.Time{}
)

func tcpMissed(port int) bool {
	tcpMissMu.Lock()
	defer tcpMissMu.Unlock()
	at, ok := tcpMissPorts[port]
	if !ok {
		return false
	}
	if time.Since(at) > tcpMissTTL {
		delete(tcpMissPorts, port)
		return false
	}
	return true
}

func tcpMarkMiss(port int) {
	tcpMissMu.Lock()
	defer tcpMissMu.Unlock()
	if len(tcpMissPorts) > 4096 {
		for p, at := range tcpMissPorts {
			if time.Since(at) > tcpMissTTL {
				delete(tcpMissPorts, p)
			}
		}
	}
	tcpMissPorts[port] = time.Now()
}

func currentSnapshot() *tcpSnapshot {
	tcpSnapMu.RLock()
	s := tcpSnap
	tcpSnapMu.RUnlock()
	return s
}

func storeSnapshot(s *tcpSnapshot) {
	if s == nil {
		return
	}
	tcpSnapMu.Lock()
	tcpSnap = s
	tcpSnapMu.Unlock()
}

func tcpSnapshotNow() *tcpSnapshot {
	if s := currentSnapshot(); s != nil && time.Since(s.at) < tcpSnapshotTTL {
		return s
	}
	tcpBuildMu.Lock()
	defer tcpBuildMu.Unlock()
	if s := currentSnapshot(); s != nil && time.Since(s.at) < tcpSnapshotTTL {
		return s
	}
	return buildAndStoreSnapshot()
}

func rebuildTCPSnapshot() *tcpSnapshot {
	tcpBuildMu.Lock()
	defer tcpBuildMu.Unlock()
	return buildAndStoreSnapshot()
}

func buildAndStoreSnapshot() *tcpSnapshot {
	s := buildTCPSnapshot()
	if s == nil {
		return currentSnapshot()
	}
	storeSnapshot(s)
	return s
}

func buildTCPSnapshot() *tcpSnapshot {
	ctx, cancel := context.WithTimeout(context.Background(), lsofTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-Fpn").Output()
	if err != nil && len(out) == 0 {
		return nil
	}
	return &tcpSnapshot{
		at:    time.Now(),
		ports: parseLsofTCPPorts(out),
		paths: make(map[int]string),
	}
}

func (s *tcpSnapshot) pathFor(pid int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.paths[pid]; ok {
		return p
	}
	ctx, cancel := context.WithTimeout(context.Background(), lsofTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
	p := ""
	if err == nil {
		p = strings.TrimSpace(string(out))
	}
	s.paths[pid] = p
	return p
}

// InfoByLocalPort 返回占用该本地 TCP 端口的进程名与可执行文件路径。
// 查不到返回空串（与 Windows 版一致，调用方按「未知」处理）。
func InfoByLocalPort(port int) (name string, exePath string) {
	if port <= 0 || port > 65535 {
		return "", ""
	}
	s := tcpSnapshotNow()
	if s == nil {
		return "", ""
	}
	if pid, ok := s.ports[port]; ok {
		path := s.pathFor(pid)
		return macDisplayNameFromPath(path), path
	}
	if tcpMissed(port) {
		return "", ""
	}
	s = rebuildTCPSnapshot()
	if s == nil {
		return "", ""
	}
	pid, ok := s.ports[port]
	if !ok {
		tcpMarkMiss(port)
		return "", ""
	}
	path := s.pathFor(pid)
	return macDisplayNameFromPath(path), path
}

// NameByLocalPort 只取进程名（列表里显示用）。
func NameByLocalPort(port int) string {
	name, _ := InfoByLocalPort(port)
	return name
}

// InfoByLocalPortProto 按传输协议反查本地端口归属（macOS 当前支持 TCP，UDP 返回空）。
func InfoByLocalPortProto(proto, port int) (string, string) {
	if proto == 17 {
		return "", ""
	}
	return InfoByLocalPort(port)
}

// NameByLocalPortProto 按传输协议反查本地端口归属进程名。
func NameByLocalPortProto(proto, port int) string {
	n, p := InfoByLocalPortProto(proto, port)
	if n != "" && p != "" {
		RegisterApp(n, p)
	}
	return n
}

var (
	appMu sync.RWMutex
	apps  = map[string]string{}
)

// RegisterApp 登记「应用名 → 可执行文件路径」，供前端「打开文件位置」使用。
func RegisterApp(name, exePath string) {
	if name == "" || exePath == "" {
		return
	}
	appMu.Lock()
	apps[name] = exePath
	appMu.Unlock()
}

// AppPath 返回已登记的路径；未登记返回空串（不暴露未登记的任意路径）。
func AppPath(name string) string {
	appMu.RLock()
	defer appMu.RUnlock()
	return apps[name]
}

// RegisteredAppNames 返回所有已登记的本机应用名列表（已排序）。
func RegisteredAppNames() []string {
	appMu.RLock()
	out := make([]string, 0, len(apps))
	for k := range apps {
		if k != "" {
			out = append(out, k)
		}
	}
	appMu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}
