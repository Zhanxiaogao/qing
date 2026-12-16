//go:build darwin

package sysproc

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// macOS 版只实现「本地端口 → 进程」这一条主链路（会话列表里的客户端列要用），
// 与 Windows 一样带 2s 缓存：HTTP/2 多路复用下同一端口会被连续问多次。
//
// 图标提取（AppIconByName）在 appicon_darwin.go：Info.plist → .icns → PNG 的
// 纯 Go 链路；取不到时返回 nil，前端按「显示首字母」降级。

const infoTTL = 2 * time.Second

type portInfo struct {
	name string
	path string
	at   time.Time
}

var (
	infoMu sync.Mutex
	info   = map[int]portInfo{}
)

// InfoByLocalPort 返回占用该本地端口的进程名与可执行文件路径。
// 查不到返回空串（与 Windows 版一致，调用方按「未知」处理）。
func InfoByLocalPort(port int) (name string, exePath string) {
	if port <= 0 {
		return "", ""
	}
	infoMu.Lock()
	defer infoMu.Unlock()
	if cached, ok := info[port]; ok && time.Since(cached.at) < infoTTL {
		return cached.name, cached.path
	}
	path := pathByPort(port)
	name = ""
	if path != "" {
		name = filepath.Base(path)
	}
	// 只保留最近 256 个端口，避免长跑后 map 无界增长
	if len(info) > 256 {
		info = map[int]portInfo{}
	}
	info[port] = portInfo{name: name, path: path, at: time.Now()}
	return name, path
}

// NameByLocalPort 只取进程名（列表里显示用）。
func NameByLocalPort(port int) string {
	name, _ := InfoByLocalPort(port)
	return name
}

func pathByPort(port int) string {
	// -Fpc 输出机器可读格式：p<pid> / c<command>
	out, err := exec.Command("lsof", "-nP", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-Fpc").Output()
	if err != nil {
		return ""
	}
	pid := ""
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "p") {
			pid = strings.TrimSpace(line[1:])
			break
		}
	}
	if pid == "" {
		return ""
	}
	out2, err := exec.Command("ps", "-p", pid, "-o", "comm=").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out2))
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
