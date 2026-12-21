//go:build windows

// Package sysproc：由「客户端本地 TCP 端口」反查发起进程，并抽取该进程的原始图标。
//
// 全程走 win32 纯 syscall（不引入 CGO），所以 cmd/core（CGO_ENABLED=0 的无窗口内核）
// 也能正常编译；内核里识别不到进程属预期，返回值一律为空。
package sysproc

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	iphlapi                   = syscall.NewLazyDLL("iphlpapi.dll")
	getExtendedTcpTable       = iphlapi.NewProc("GetExtendedTcpTable")
	getExtendedUdpTable       = iphlapi.NewProc("GetExtendedUdpTable")
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	openProcess               = kernel32.NewProc("OpenProcess")
	queryFullProcessImageName = kernel32.NewProc("QueryFullProcessImageNameW")
	closeHandle               = kernel32.NewProc("CloseHandle")
	expandEnvironmentStrings  = kernel32.NewProc("ExpandEnvironmentStringsW")

	shell32       = syscall.NewLazyDLL("shell32.dll")
	shGetFileInfo = shell32.NewProc("SHGetFileInfoW")
	extractIconEx = shell32.NewProc("ExtractIconExW")

	gdi32        = syscall.NewLazyDLL("gdi32.dll")
	getDIBits    = gdi32.NewProc("GetDIBits")
	getObjectW   = gdi32.NewProc("GetObjectW")
	deleteObject = gdi32.NewProc("DeleteObject")

	user32      = syscall.NewLazyDLL("user32.dll")
	getIconInfo = user32.NewProc("GetIconInfo")
	destroyIcon = user32.NewProc("DestroyIcon")
	getDC       = user32.NewProc("GetDC")
	releaseDC   = user32.NewProc("ReleaseDC")
)

const (
	tcpTableOwnerPidAll            = 5
	udpTableOwnerPid               = 1
	processQueryLimitedInformation = 0x1000
	afInet                         = 2
	afInet6                        = 23
	tcpStateEstab                  = 5

	shgfiIcon      = 0x00000100
	shgfiLargeIcon = 0x00000000

	dibRGBColors = 0
)

type tcpRowOwnerPID struct {
	state      uint32
	localAddr  uint32
	localPort  [4]byte
	remoteAddr uint32
	remotePort [4]byte
	pid        uint32
}

type tcp6RowOwnerPID struct {
	localAddr     [16]byte
	localScopeID  uint32
	localPort     [4]byte
	remoteAddr    [16]byte
	remoteScopeID uint32
	remotePort    [4]byte
	state         uint32
	pid           uint32
}

type udpRowOwnerPID struct {
	localAddr uint32
	localPort [4]byte
	pid       uint32
}

type udp6RowOwnerPID struct {
	localAddr    [16]byte
	localScopeID uint32
	localPort    [4]byte
	pid          uint32
}

type shFileInfo struct {
	hIcon         uintptr
	iIcon         int32
	dwAttributes  uint32
	szDisplayName [260]uint16
	szTypeName    [80]uint16
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

type gdiBitmap struct {
	bmType       int32
	bmWidth      int32
	bmHeight     int32
	bmWidthBytes int32
	bmPlanes     uint16
	bmBitsPixel  uint16
	bmBits       uintptr
}

type bitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

// 1bpp 掩码要 2 个调色板项；给 256 项既够用也对齐无虞
type bitmapInfoFull struct {
	bmiHeader bitmapInfoHeader
	bmiColors [256]uint32
}

// ---- 端口 → 进程 ----
//
// （T13）：每抓到一个会话都要问「这个本地端口是谁」，而底层是
// getExtendedTcpTable 两次（先问大小再整表拷贝）+ 线性扫 + OpenProcess 取路径，
// 一开始没有任何缓存 —— 每个会话一次全表枚举，高并发时直接拖住抓包主流程。
// 一条连接的存活时间远大于 2s，用 2s 的整表快照把「每会话一次」摊平成「每 2s 一次」，
// 判错窗口只有 2s（端口被别的进程抢用），对本用途无影响。

const tcpSnapshotTTL = 2 * time.Second

type tcpSnapshot struct {
	at    time.Time
	ports map[int]uint32 // 本地端口 → 占用进程 PID

	mu    sync.Mutex
	paths map[uint32]string // PID → 可执行文件完整路径（同一快照内只查一次）
}

// 未命中记录跨快照保留：重建后仍查不到就记一笔，短 TTL 内不再为同一端口重建
// （并发突发时各自的 miss 也不会互相顶掉）。
const tcpMissTTL = 2 * time.Second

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
	// 顺带清理过期项，避免长期运行后无界增长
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

// tcpSnapshotNow 返回 TTL 内的快照；过期就重建（并发时只重建一次）。
func tcpSnapshotNow() *tcpSnapshot {
	if s := currentSnapshot(); s != nil && time.Since(s.at) < tcpSnapshotTTL {
		return s
	}
	tcpBuildMu.Lock()
	defer tcpBuildMu.Unlock()
	// 等锁期间别的协程可能已经刷新过
	if s := currentSnapshot(); s != nil && time.Since(s.at) < tcpSnapshotTTL {
		return s
	}
	return buildAndStoreSnapshot()
}

// rebuildTCPSnapshot 立即重新枚举整表（串行化，避免并发风暴）。
func rebuildTCPSnapshot() *tcpSnapshot {
	tcpBuildMu.Lock()
	defer tcpBuildMu.Unlock()
	return buildAndStoreSnapshot()
}

// buildAndStoreSnapshot 调用方必须持有 tcpBuildMu。
func buildAndStoreSnapshot() *tcpSnapshot {
	s := buildTCPSnapshot()
	if s == nil {
		return currentSnapshot()
	}
	storeSnapshot(s)
	return s
}

func buildTCPSnapshot() *tcpSnapshot {
	s := &tcpSnapshot{
		at:    time.Now(),
		ports: make(map[int]uint32),
		paths: make(map[uint32]string),
	}
	estab := make(map[int]bool)
	record := func(port int, state, pid uint32) {
		if port <= 0 {
			return
		}
		_, exists := s.ports[port]
		if !exists || (state == tcpStateEstab && !estab[port]) {
			s.ports[port] = pid
			estab[port] = state == tcpStateEstab
		}
	}

	ok4 := appendTCPTable(afInet, func(buf []byte, n uint32) {
		rowSize := int(unsafe.Sizeof(tcpRowOwnerPID{}))
		for i := 0; i < int(n); i++ {
			off := 4 + i*rowSize
			if off+rowSize > len(buf) {
				break
			}
			row := (*tcpRowOwnerPID)(unsafe.Pointer(&buf[off]))
			// dwLocalPort 是网络序的 16 位端口，按小端存进 DWORD
			p := int(row.localPort[0])<<8 | int(row.localPort[1])
			record(p, row.state, row.pid)
		}
	})
	ok6 := appendTCPTable(afInet6, func(buf []byte, n uint32) {
		rowSize := int(unsafe.Sizeof(tcp6RowOwnerPID{}))
		for i := 0; i < int(n); i++ {
			off := 4 + i*rowSize
			if off+rowSize > len(buf) {
				break
			}
			row := (*tcp6RowOwnerPID)(unsafe.Pointer(&buf[off]))
			p := int(row.localPort[0])<<8 | int(row.localPort[1])
			record(p, row.state, row.pid)
		}
	})
	if !ok4 && !ok6 {
		return nil
	}
	return s
}

func appendTCPTable(family uintptr, parse func(buf []byte, n uint32)) bool {
	var size uint32
	r, _, _ := getExtendedTcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, family, tcpTableOwnerPidAll, 0)
	if r != 122 || size == 0 { // ERROR_INSUFFICIENT_BUFFER
		return false
	}
	buf := make([]byte, size)
	r, _, _ = getExtendedTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, family, tcpTableOwnerPidAll, 0)
	if r != 0 || len(buf) < 4 {
		return false
	}
	n := *(*uint32)(unsafe.Pointer(&buf[0]))
	parse(buf, n)
	return true
}

func (s *tcpSnapshot) pathFor(pid uint32) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.paths[pid]; ok {
		return p
	}
	p := processPath(pid)
	s.paths[pid] = p
	return p
}

// missed / markMissed 改为跨快照的 tcpMissed / tcpMarkMiss（见上）。

// InfoByLocalPort 返回占用指定本地 TCP 端口的进程名与可执行文件完整路径。
// 只读探测；任一环节拿不到就返回空串，不报错。
//
// 命中走 2s 快照（HTTP/2 多路复用下同一条连接会有大量会话共用同一本地端口，
// 这是缓存的主要收益）；未命中说明可能是刚建立的连接，**立即重建一次**再查，
// 重建后仍查不到就记一笔负缓存（2s），避免同一个未知端口反复触发整表枚举。
//
// 注意：远端设备（手机 / 另一台电脑）的端口记的是**对端**端口，本机表里永远没有 ——
// 调用点（proxy.setClient）已按「客户端是否本机」短路，不依赖这里的负缓存兜底。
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
		return baseName(path), path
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
	return baseName(path), path
}

// NameByLocalPort 只取进程名（保留旧签名）。
func NameByLocalPort(port int) string {
	n, _ := InfoByLocalPort(port)
	return n
}

// ---- UDP 端口 → 进程（供 Windows TUN QUIC/UDP 归属与进程过滤使用） ----

const udpSnapshotTTL = 2 * time.Second
const udpMissTTL = 2 * time.Second

var (
	udpBuildMu sync.Mutex
	udpSnapMu  sync.RWMutex
	udpSnap    *tcpSnapshot

	udpMissMu    sync.Mutex
	udpMissPorts = map[int]time.Time{}
)

func udpMissed(port int) bool {
	udpMissMu.Lock()
	defer udpMissMu.Unlock()
	at, ok := udpMissPorts[port]
	if !ok {
		return false
	}
	if time.Since(at) > udpMissTTL {
		delete(udpMissPorts, port)
		return false
	}
	return true
}

func udpMarkMiss(port int) {
	udpMissMu.Lock()
	defer udpMissMu.Unlock()
	if len(udpMissPorts) > 4096 {
		for p, at := range udpMissPorts {
			if time.Since(at) > udpMissTTL {
				delete(udpMissPorts, p)
			}
		}
	}
	udpMissPorts[port] = time.Now()
}

func currentUDPSnapshot() *tcpSnapshot {
	udpSnapMu.RLock()
	s := udpSnap
	udpSnapMu.RUnlock()
	return s
}

func storeUDPSnapshot(s *tcpSnapshot) {
	if s == nil {
		return
	}
	udpSnapMu.Lock()
	udpSnap = s
	udpSnapMu.Unlock()
}

func udpSnapshotNow() *tcpSnapshot {
	if s := currentUDPSnapshot(); s != nil && time.Since(s.at) < udpSnapshotTTL {
		return s
	}
	udpBuildMu.Lock()
	defer udpBuildMu.Unlock()
	if s := currentUDPSnapshot(); s != nil && time.Since(s.at) < udpSnapshotTTL {
		return s
	}
	return buildAndStoreUDPSnapshot()
}

func rebuildUDPSnapshot() *tcpSnapshot {
	udpBuildMu.Lock()
	defer udpBuildMu.Unlock()
	return buildAndStoreUDPSnapshot()
}

func buildAndStoreUDPSnapshot() *tcpSnapshot {
	s := buildUDPSnapshot()
	if s == nil {
		return currentUDPSnapshot()
	}
	storeUDPSnapshot(s)
	return s
}

func buildUDPSnapshot() *tcpSnapshot {
	s := &tcpSnapshot{
		at:    time.Now(),
		ports: make(map[int]uint32),
		paths: make(map[uint32]string),
	}
	record := func(port int, pid uint32) {
		if port <= 0 || pid == 0 {
			return
		}
		if _, exists := s.ports[port]; !exists {
			s.ports[port] = pid
		}
	}
	ok4 := appendUDPTable(afInet, func(buf []byte, n uint32) {
		rowSize := int(unsafe.Sizeof(udpRowOwnerPID{}))
		for i := 0; i < int(n); i++ {
			off := 4 + i*rowSize
			if off+rowSize > len(buf) {
				break
			}
			row := (*udpRowOwnerPID)(unsafe.Pointer(&buf[off]))
			p := int(row.localPort[0])<<8 | int(row.localPort[1])
			record(p, row.pid)
		}
	})
	ok6 := appendUDPTable(afInet6, func(buf []byte, n uint32) {
		rowSize := int(unsafe.Sizeof(udp6RowOwnerPID{}))
		for i := 0; i < int(n); i++ {
			off := 4 + i*rowSize
			if off+rowSize > len(buf) {
				break
			}
			row := (*udp6RowOwnerPID)(unsafe.Pointer(&buf[off]))
			p := int(row.localPort[0])<<8 | int(row.localPort[1])
			record(p, row.pid)
		}
	})
	if !ok4 && !ok6 {
		return nil
	}
	return s
}

func appendUDPTable(family uintptr, parse func(buf []byte, n uint32)) bool {
	var size uint32
	r, _, _ := getExtendedUdpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, family, udpTableOwnerPid, 0)
	if r != 122 || size == 0 {
		return false
	}
	buf := make([]byte, size)
	r, _, _ = getExtendedUdpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, family, udpTableOwnerPid, 0)
	if r != 0 || len(buf) < 4 {
		return false
	}
	n := *(*uint32)(unsafe.Pointer(&buf[0]))
	parse(buf, n)
	return true
}

// InfoByLocalUDPPort 返回占用指定本地 UDP 端口的进程名与可执行文件完整路径。
func InfoByLocalUDPPort(port int) (name string, exePath string) {
	if port <= 0 || port > 65535 {
		return "", ""
	}
	s := udpSnapshotNow()
	if s == nil {
		return "", ""
	}
	if pid, ok := s.ports[port]; ok {
		path := s.pathFor(pid)
		return baseName(path), path
	}
	if udpMissed(port) {
		return "", ""
	}
	s = rebuildUDPSnapshot()
	if s == nil {
		return "", ""
	}
	pid, ok := s.ports[port]
	if !ok {
		udpMarkMiss(port)
		return "", ""
	}
	path := s.pathFor(pid)
	return baseName(path), path
}

// InfoByLocalPortProto 按传输协议（6=TCP, 17=UDP）反查本地端口归属进程名与完整路径。
func InfoByLocalPortProto(proto, port int) (name string, exePath string) {
	if proto == 17 {
		return InfoByLocalUDPPort(port)
	}
	return InfoByLocalPort(port)
}

// NameByLocalPortProto 按传输协议（6=TCP, 17=UDP）反查本地端口归属进程名，并登记可执行路径供图标提取。
func NameByLocalPortProto(proto, port int) string {
	n, p := InfoByLocalPortProto(proto, port)
	if n != "" && p != "" {
		RegisterApp(n, p)
	}
	return n
}

func processPath(pid uint32) string {
	h, _, _ := openProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer closeHandle.Call(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	r, _, _ := queryFullProcessImageName.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 || n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

func baseName(path string) string {
	if path == "" {
		return ""
	}
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '\\' || path[i] == '/' {
			return path[i+1:]
		}
	}
	return path
}

// ---- 进程名 → 原始图标（PNG） ----
//
// 路径**不下发前端**：识别进程时把 名称→路径 登记在这里，前端只按名称请求图标。
// 既避免把本机绝对路径写进会话数据/历史/localStorage，也杜绝了任意文件读取。

var (
	appMu        sync.RWMutex
	appPaths     = map[string]string{}
	appNames     = map[string]string{}
	iconCache    = map[string][]byte{}
	iconTried    = map[string]bool{} // 失败也记一笔，免得每次渲染都重试 SHGetFileInfo
	resolveTried = map[string]bool{} // 按需补查负缓存，防已卸载/不存在的历史进程反复探测
)

// RegisterApp 登记「进程名 → 可执行文件路径」，供 AppIconByName 取图标。
func RegisterApp(name, exePath string) {
	name = strings.TrimSpace(name)
	exePath = strings.TrimSpace(exePath)
	if name == "" || exePath == "" {
		return
	}
	key := strings.ToLower(name)
	appMu.Lock()
	appNames[key] = name
	prev := appPaths[key]
	// 仅在首次登记或可执行路径发生变化时才刷新记录与负缓存，避免每条本机流量重复登记同路径时把无图标进程的负缓存清掉。
	if prev == "" || !strings.EqualFold(prev, exePath) {
		appPaths[key] = exePath
		delete(iconTried, key)
		delete(resolveTried, key)
		if prev != "" {
			delete(iconCache, key)
		}
	}
	appMu.Unlock()
}

// RegisteredAppNames 返回所有已登记的本机进程名列表（已排序、保留原始大小写）。
func RegisteredAppNames() []string {
	appMu.RLock()
	out := make([]string, 0, len(appPaths))
	for k := range appPaths {
		if orig := appNames[k]; orig != "" {
			out = append(out, orig)
		} else if k != "" {
			out = append(out, k)
		}
	}
	appMu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i]) < strings.ToLower(out[j])
	})
	return out
}

// AppPath 返回已登记的「进程名 → 可执行文件绝对路径」；未登记返回空串。
//
// 为什么现在允许下发路径：
// 以前刻意不把路径给前端，是为了避免把本机绝对路径写进会话数据/历史/localStorage。
// 现在只给**已登记**的名字（路径来自 InfoByLocalPort 的进程反查），
// 前端拿不到「按任意路径读文件」的能力 —— 仍然不接受路径入参、不读文件。
func AppPath(name string) string {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return ""
	}
	appMu.RLock()
	defer appMu.RUnlock()
	return appPaths[key]
}

// AppIconByName 返回该进程图标的 PNG 字节；识别不到则返回 nil。
func AppIconByName(name string) []byte {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return nil
	}
	appMu.RLock()
	if data, ok := iconCache[key]; ok {
		appMu.RUnlock()
		return data
	}
	if iconTried[key] {
		appMu.RUnlock()
		return nil
	}
	exePath := appPaths[key]
	appMu.RUnlock()
	if exePath == "" {
		return nil
	}

	data, err := IconPNG(exePath)
	appMu.Lock()
	var res []byte
	if err == nil && len(data) > 0 {
		iconCache[key] = data
		res = data
	} else {
		iconTried[key] = true
		res = iconCache[key]
	}
	appMu.Unlock()
	return res
}

// procPathFinders 按顺序执行按需补查，单测可替换。
var (
	findProcRunningFunc  = findRunningProcessPath
	findProcRegistryFunc = findAppPathInRegistry
	findProcEnvFunc      = findAppPathInEnv
	extractIconPNGFunc   = IconPNG
)

// isSafeProcName 校验按需补查的进程名：只接受纯文件名，拒绝路径分隔符与通配符。
func isSafeProcName(name string) bool {
	if name == "" || len(name) > 260 || name == "." || name == ".." {
		return false
	}
	if strings.Contains(name, "..") {
		return false
	}
	for i := 0; i < len(name); i++ {
		switch name[i] {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', 0:
			return false
		}
	}
	return true
}

// ResolveAppIcon 在未登记 appPaths 且磁盘缓存未命中时，按需补查本机进程的可执行文件并抽取图标：
// 1) 当前运行中进程；2) Windows 注册表 App Paths（HKCU/HKLM）；3) 系统 PATH / System32。
// 命中后写回内存缓存（及 appPaths）；未命中记负缓存，直到 RegisterApp 再次登记该进程。
func ResolveAppIcon(name string) []byte {
	clean := strings.TrimSpace(name)
	if !isSafeProcName(clean) {
		return nil
	}
	key := strings.ToLower(clean)

	appMu.RLock()
	if data, ok := iconCache[key]; ok {
		appMu.RUnlock()
		return data
	}
	if resolveTried[key] {
		appMu.RUnlock()
		return nil
	}
	appMu.RUnlock()

	exePath := resolveExePathByName(clean)
	if exePath == "" {
		appMu.Lock()
		resolveTried[key] = true
		appMu.Unlock()
		return nil
	}

	data, err := extractIconPNGFunc(exePath)
	appMu.Lock()
	if err == nil && len(data) > 0 {
		iconCache[key] = data
		if appPaths[key] == "" {
			appPaths[key] = exePath
		}
		delete(iconTried, key)
		delete(resolveTried, key)
		appMu.Unlock()
		return data
	}
	resolveTried[key] = true
	appMu.Unlock()
	return nil
}

func resolveExePathByName(name string) string {
	for _, fn := range []func(string) string{
		findProcRunningFunc,
		findProcRegistryFunc,
		findProcEnvFunc,
	} {
		if fn == nil {
			continue
		}
		if p := fn(name); p != "" {
			return p
		}
	}
	return ""
}

func candidateProcNames(name string) []string {
	if strings.HasSuffix(strings.ToLower(name), ".exe") {
		return []string{name}
	}
	return []string{name, name + ".exe"}
}

func isRegularExistingFile(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// findRunningProcessPath 枚举当前运行中进程，忽略大小写匹配文件名并返回可执行文件绝对路径。
func findRunningProcessPath(name string) string {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil || snap == syscall.InvalidHandle {
		return ""
	}
	defer syscall.CloseHandle(snap)

	cands := candidateProcNames(name)
	var pe syscall.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := syscall.Process32First(snap, &pe); err != nil {
		return ""
	}
	for {
		exeName := syscall.UTF16ToString(pe.ExeFile[:])
		matched := false
		for _, c := range cands {
			if strings.EqualFold(exeName, c) {
				matched = true
				break
			}
		}
		if matched && pe.ProcessID != 0 {
			if p := processPath(pe.ProcessID); isRegularExistingFile(p) {
				return p
			}
		}
		if err := syscall.Process32Next(snap, &pe); err != nil {
			break
		}
	}
	return ""
}

// findAppPathInRegistry 查 HKCU / HKLM 下的 Windows App Paths 注册表项。
func findAppPathInRegistry(name string) string {
	roots := []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE}
	cands := candidateProcNames(name)
	for _, root := range roots {
		for _, cand := range cands {
			subKey := `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\` + cand
			if raw := regQueryDefaultString(root, subKey); raw != "" {
				if p := normalizeRegExePath(raw); isRegularExistingFile(p) {
					return p
				}
			}
		}
	}
	return ""
}

func regQueryDefaultString(root syscall.Handle, subKey string) string {
	sk, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return ""
	}
	var h syscall.Handle
	if err := syscall.RegOpenKeyEx(root, sk, 0, syscall.KEY_READ, &h); err != nil {
		return ""
	}
	defer syscall.RegCloseKey(h)

	var valType uint32
	var n uint32
	if err := syscall.RegQueryValueEx(h, nil, nil, &valType, nil, &n); err != nil || n == 0 || n > 65536 {
		return ""
	}
	if valType != syscall.REG_SZ && valType != syscall.REG_EXPAND_SZ {
		return ""
	}
	buf := make([]uint16, (n+1)/2)
	if err := syscall.RegQueryValueEx(h, nil, nil, &valType, (*byte)(unsafe.Pointer(&buf[0])), &n); err != nil {
		return ""
	}
	val := syscall.UTF16ToString(buf)
	if valType == syscall.REG_EXPAND_SZ || strings.Contains(val, "%") {
		val = expandEnvWindows(val)
	}
	return strings.TrimSpace(val)
}

func expandEnvWindows(s string) string {
	src, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		return s
	}
	r, _, _ := expandEnvironmentStrings.Call(uintptr(unsafe.Pointer(src)), 0, 0)
	if r == 0 || r > 32768 {
		return s
	}
	buf := make([]uint16, r)
	r2, _, _ := expandEnvironmentStrings.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(&buf[0])), r)
	if r2 == 0 || r2 > r {
		return s
	}
	return syscall.UTF16ToString(buf[:r2])
}

func normalizeRegExePath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		if end := strings.Index(s[1:], `"`); end >= 0 {
			s = s[1 : 1+end]
		} else {
			s = strings.Trim(s, `"`)
		}
	}
	return strings.TrimSpace(s)
}

// findAppPathInEnv 查系统 PATH 及 System32 等目录。
func findAppPathInEnv(name string) string {
	for _, cand := range candidateProcNames(name) {
		p, err := exec.LookPath(cand)
		if err != nil || p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			if abs, aerr := filepath.Abs(p); aerr == nil {
				p = abs
			}
		}
		if isRegularExistingFile(p) {
			return p
		}
	}
	return ""
}

// IconPNG 抽取某个可执行文件的原始图标并编码成 PNG。
func IconPNG(filePath string) ([]byte, error) {
	hIcon, err := iconHandle(filePath)
	if err != nil {
		return nil, err
	}
	defer destroyIcon.Call(hIcon)
	return hiconToPNG(hIcon)
}

func iconHandle(filePath string) (uintptr, error) {
	p, err := syscall.UTF16PtrFromString(filePath)
	if err != nil {
		return 0, err
	}
	var sfi shFileInfo
	r, _, _ := shGetFileInfo.Call(
		uintptr(unsafe.Pointer(p)), 0,
		uintptr(unsafe.Pointer(&sfi)), unsafe.Sizeof(sfi),
		shgfiIcon|shgfiLargeIcon)
	if r != 0 && sfi.hIcon != 0 {
		return sfi.hIcon, nil
	}
	// 兜底：直接抽第一个图标资源
	var hIcon uintptr
	n, _, _ := extractIconEx.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&hIcon)), 0, 1)
	if n == 0 || hIcon == 0 {
		return 0, errors.New("无法取得图标句柄")
	}
	return hIcon, nil
}

func hiconToPNG(hIcon uintptr) ([]byte, error) {
	var ii iconInfo
	if r, _, _ := getIconInfo.Call(hIcon, uintptr(unsafe.Pointer(&ii))); r == 0 {
		return nil, errors.New("GetIconInfo 失败")
	}
	if ii.hbmMask != 0 {
		defer deleteObject.Call(ii.hbmMask)
	}
	if ii.hbmColor != 0 {
		defer deleteObject.Call(ii.hbmColor)
	}
	hbm := ii.hbmColor
	if hbm == 0 {
		hbm = ii.hbmMask
	}
	if hbm == 0 {
		return nil, errors.New("图标没有位图")
	}

	var bm gdiBitmap
	if r, _, _ := getObjectW.Call(hbm, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		return nil, errors.New("GetObject 失败")
	}
	w, h := int(bm.bmWidth), int(bm.bmHeight)
	if w <= 0 || h <= 0 || w > 512 || h > 512 {
		return nil, errors.New("图标尺寸异常")
	}

	hdc, _, _ := getDC.Call(0)
	if hdc == 0 {
		return nil, errors.New("GetDC 失败")
	}
	defer releaseDC.Call(0, hdc)

	// 颜色位图 → 32bpp 自顶向下 BGRA
	var bi bitmapInfoFull
	bi.bmiHeader.biSize = uint32(unsafe.Sizeof(bitmapInfoHeader{}))
	bi.bmiHeader.biWidth = int32(w)
	bi.bmiHeader.biHeight = -int32(h) // 负高度 = 自顶向下，省一次翻转
	bi.bmiHeader.biPlanes = 1
	bi.bmiHeader.biBitCount = 32
	bi.bmiHeader.biCompression = 0
	pixels := make([]byte, w*h*4)
	if r, _, _ := getDIBits.Call(hdc, hbm, 0, uintptr(h),
		uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&bi)), dibRGBColors); r == 0 {
		return nil, errors.New("GetDIBits 失败")
	}

	// 老图标没有 alpha（全 0），形状在 1bpp 掩码里
	if !hasAlpha(pixels) {
		applyMaskAlpha(hdc, ii.hbmMask, pixels, w, h)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			o := img.PixOffset(x, y)
			img.Pix[o+0] = pixels[i+2] // DIB 里是 BGRA，转到 NRGBA 要换 R/B
			img.Pix[o+1] = pixels[i+1]
			img.Pix[o+2] = pixels[i+0]
			img.Pix[o+3] = pixels[i+3]
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func hasAlpha(pixels []byte) bool {
	for i := 3; i < len(pixels); i += 4 {
		if pixels[i] != 0 {
			return true
		}
	}
	return false
}

// applyMaskAlpha 用 AND 掩码补 alpha：掩码位 0（不透明）→ 255，位 1（透明）→ 0。
func applyMaskAlpha(hdc, hbmMask uintptr, pixels []byte, w, h int) {
	opaque := func() {
		for i := 3; i < len(pixels); i += 4 {
			pixels[i] = 255
		}
	}
	if hbmMask == 0 {
		opaque()
		return
	}
	var mi bitmapInfoFull
	mi.bmiHeader.biSize = uint32(unsafe.Sizeof(bitmapInfoHeader{}))
	mi.bmiHeader.biWidth = int32(w)
	mi.bmiHeader.biHeight = -int32(h)
	mi.bmiHeader.biPlanes = 1
	mi.bmiHeader.biBitCount = 1
	mi.bmiHeader.biCompression = 0
	stride := ((w + 31) / 32) * 4
	mask := make([]byte, stride*h)
	if r, _, _ := getDIBits.Call(hdc, hbmMask, 0, uintptr(h),
		uintptr(unsafe.Pointer(&mask[0])), uintptr(unsafe.Pointer(&mi)), dibRGBColors); r == 0 {
		opaque()
		return
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			bit := (mask[y*stride+(x>>3)] >> uint(7-(x&7))) & 1
			a := byte(255)
			if bit == 1 {
				a = 0
			}
			pixels[(y*w+x)*4+3] = a
		}
	}
}
