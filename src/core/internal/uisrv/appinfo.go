package uisrv

// 本文件实现「qing ⇄ CMFA 手机应用信息同步」的 qing 端。
//
// 背景：手机用 Clash Meta（CMFA）做系统代理、把出口指到本机的 qing 时，工作台的
// 「应用程序」分组以前只能显示「未知应用」—— 手机 app 的连接其源端口在**手机**上，
// 本机 TCP 表无法反查远端手机进程名。
// CMFA 侧新增开关「将 APP 信息同步上传（仅适用于 qing 抓包工具）」后，用两条通道补上：
//
// 带内：每条 CONNECT 追加 X-Qing-App-Package 头（见 proxy 包的 sanitizeAppPackage）
// 带外：开关打开时一次性推送「包名 → 应用名 + 128×128 图标」全量表（本文件）
//
// 两个端点都挂在**代理监听端口**（CertPortalHandler）而不是 UI 端口 9001：
// CMFA 只知道它配置里的上游代理 server:port，靠 GET /qing/ping 握手自动识别，用户零配置。
//
// 安全边界（务必保持）：
// - 该端点**只写不读**，响应里不返回任何已有数据，不会成为抓包数据的读取口；
// - 只接受本机 / 私有网段来源；
// - 只按 pkg 做内存 map 的键，**不拼接任何文件路径**，从根上杜绝目录穿越；
// - 请求体与单图标都有硬上限。

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"qing/core/internal/i18n"
	"qing/core/internal/sysnet"
	"qing/core/internal/sysproc"
)

const (
	// appInfoAPIVersion 是带外通道的协议版本（与 CMFA 约定，见接口规格）。
	appInfoAPIVersion = 1
	// maxAppInfoBody 是 /qing/appinfo 请求体的硬上限。全量应用表 + 图标 base64
	// 通常是几百 KB，8 MB 足够宽裕，同时挡住恶意超大 body。
	maxAppInfoBody = 8 << 20
	// maxAppIconBytes 是**单个**图标解码后的上限，超出只丢图标、保留应用名。
	maxAppIconBytes = 512 << 10
	// maxAppInfoEntries 是一次推送里应用条数的上限（防御性）。
	maxAppInfoEntries = 5000
	// maxAppLabelBytes 是应用名的长度上限（只用于展示）。
	maxAppLabelBytes = 200
	// pingPerSecond 是 GET /qing/ping 每来源 IP 的稳态恢复速率，pingBurst 允许并发探测短时突发不误报 429。
	pingPerSecond = 5
	pingBurst     = 12
)

type pingTokenBucket struct {
	tokens float64
	lastNs int64
}

var (
	lanIPsMu    sync.RWMutex
	lanIPsCache []string
	lanIPsAt    time.Time
)

func currentLANIPv4Strings() []string {
	now := time.Now()
	lanIPsMu.RLock()
	if now.Sub(lanIPsAt) < 5*time.Second && lanIPsCache != nil {
		out := make([]string, len(lanIPsCache))
		copy(out, lanIPsCache)
		lanIPsMu.RUnlock()
		return out
	}
	lanIPsMu.RUnlock()

	locals := sysnet.ListLocalIPs()
	out := make([]string, 0, len(locals))
	seen := make(map[string]struct{}, len(locals))
	for _, it := range locals {
		if it.IsLoopback || it.IP == "" {
			continue
		}
		if _, dup := seen[it.IP]; dup {
			continue
		}
		seen[it.IP] = struct{}{}
		out = append(out, it.IP)
	}
	lanIPsMu.Lock()
	lanIPsCache = out
	lanIPsAt = now
	lanIPsMu.Unlock()
	res := make([]string, len(out))
	copy(res, out)
	return res
}

// appMeta 是一条手机应用信息：显示名 + 原始 PNG 图标字节。
// 启动时会从 %APPDATA%\qing\app-icons\mobile\meta.json 恢复历史应用名（图标按需读盘），
// 收到 CMFA 新推送时实时更新内存并原子落盘。
type appMeta struct {
	label   string
	iconPNG []byte
}

// serverInstanceID 返回当前桌面端进程的非机密随机实例标识。
// 手机端据此判断桌面端是否重启，重启后自动失效本地已同步集合并重查缺失图标。
func (a *Server) serverInstanceID() string {
	a.collabMu.Lock()
	defer a.collabMu.Unlock()
	if a.instanceID == "" {
		b := make([]byte, 8)
		if _, err := rand.Read(b); err == nil {
			a.instanceID = hex.EncodeToString(b)
		} else {
			a.instanceID = fmt.Sprintf("inst-%d", time.Now().UnixNano())
		}
	}
	return a.instanceID
}

// initAppIconCache 初始化 %APPDATA%\qing\app-icons\ 持久缓存并预加载历史手机应用名。
func (a *Server) initAppIconCache() {
	if a.configPath == "" {
		return
	}
	dir := filepath.Join(filepath.Dir(a.configPath), "app-icons")
	a.appIconCache = newAppIconCache(dir)
	a.loadPersistedAppMeta()
}

// loadPersistedAppMeta 把磁盘上的「包名 → 应用名」表恢复进内存（不计入 appMetaPushed，
// 以保持 /qing/ping 的重启自愈重推语义）。图标 PNG 按需在 appIconByPackage 懒读。
func (a *Server) loadPersistedAppMeta() {
	if a.appIconCache == nil {
		return
	}
	apps := a.appIconCache.LoadMobileMeta()
	if len(apps) == 0 {
		return
	}
	a.appMetaMu.Lock()
	if a.appMetaCache == nil {
		a.appMetaCache = make(map[string]appMeta, len(apps))
	}
	for pkg, label := range apps {
		if _, exists := a.appMetaCache[pkg]; !exists {
			a.appMetaCache[pkg] = appMeta{label: label}
		}
	}
	a.appMetaMu.Unlock()
}

// appInfoPush 是 POST /qing/appinfo 的请求体。
type appInfoPush struct {
	Version     int          `json:"version"`
	Device      string       `json:"device"`
	GeneratedAt int64        `json:"generatedAt"`
	Apps        []appInfoRow `json:"apps"`
}

// appInfoRow 是一条应用记录。pkg 是主键。
type appInfoRow struct {
	Pkg   string `json:"pkg"`
	Label string `json:"label"`
	Icon  string `json:"icon"` // base64 的 128×128 PNG，**不含** data: 前缀
}

// validAppPackage 校验 Android 包名（与代理侧 sanitizeAppPackage 同一套字符集）。
// 包名只用作内存 map 的键，绝不拼接文件路径，但仍严格校验以防脏数据。
func validAppPackage(s string) bool {
	if s == "" || len(s) > 255 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_':
		default:
			return false
		}
	}
	return true
}

var (
	localSubnetsMu    sync.RWMutex
	localSubnetsCache []*net.IPNet
	localSubnetsAt    time.Time
)

func currentLocalInterfaceSubnets() []*net.IPNet {
	now := time.Now()
	localSubnetsMu.RLock()
	if now.Sub(localSubnetsAt) < 5*time.Second && localSubnetsCache != nil {
		out := localSubnetsCache
		localSubnetsMu.RUnlock()
		return out
	}
	localSubnetsMu.RUnlock()

	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	subnets := make([]*net.IPNet, 0, len(addrs))
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() {
			continue
		}
		ones, _ := ipNet.Mask.Size()
		if ones <= 0 {
			continue
		}
		subnets = append(subnets, ipNet)
	}
	localSubnetsMu.Lock()
	localSubnetsCache = subnets
	localSubnetsAt = now
	localSubnetsMu.Unlock()
	return subnets
}

func ipInSubnets(ip net.IP, subnets []*net.IPNet) bool {
	for _, n := range subnets {
		if n != nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

// isPrivateSource 判断请求来源是否为本机、私有网段、CGNAT（100.64.0.0/10）或本机直连网卡所在子网。
// 覆盖企业内网/校园网/组网工具常见的非 RFC1918 局域网地址，同时继续拦截公网来源。
func isPrivateSource(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || isCGNATIP(ip) {
		return true
	}
	return ipInSubnets(ip, currentLocalInterfaceSubnets())
}

// clientIPOf 从 RemoteAddr 里取出 IP 字面量（去掉端口与 IPv6 方括号）。
func clientIPOf(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return strings.Trim(host, "[]")
}

// ---- GET /qing/ping ----

// handleQingPing 是 CMFA 用来识别「这个代理是不是 qing」的握手端点。
// 返回 2xx + {"qing":true,...} 即认定为 qing（详见接口规格 §2.3）。
// 用户因此无需手填任何地址 —— 探测目标就是他自己配的上游代理 server:port。
func (a *Server) handleQingPing(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.pingAllowed(clientIPOf(r)) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"qing":true,"error":"rate limited"}`)
		return
	}
	// apps 是**本轮实时推送**收到的不重复包名数（不含启动时从磁盘恢复的历史缓存）。
	// CMFA 据此判断 qing 是否重启过从而自愈重推 —— 见 CMFA 侧 qing.go probe。
	a.appMetaMu.RLock()
	apps := len(a.appMetaPushed)
	a.appMetaMu.RUnlock()

	hostName, _ := os.Hostname()
	if strings.TrimSpace(hostName) == "" {
		hostName = "qing Desktop"
	}
	a.cfgMu.Lock()
	proxyPort := a.cfg.Port
	proxyType := a.cfg.ProxyType
	capturing := a.cfg.Capturing
	a.cfgMu.Unlock()
	if !capturing && a.srv != nil {
		if running, _ := a.srv.Status(); running {
			capturing = true
		}
	}
	caSha256 := ""
	caHashFile := ""
	if a.certMgr != nil {
		caSha256 = a.certMgr.CAInfo().SHA256
		if der := a.certMgr.CADERBytes(); len(der) > 0 {
			if h, err := subjectHashOld(der); err == nil {
				caHashFile = fmt.Sprintf("%08x.0", h)
			}
		}
	}

	resp := map[string]any{
		"qing":       true,
		"version":    appInfoAPIVersion,
		"api":        "appinfo/1",
		"apps":       apps,
		"instanceId": a.serverInstanceID(),
		"name":       hostName,
		"proxyPort":  proxyPort,
		"proxyType":  proxyType,
		"uiPort":     a.uiPortNumber(),
		"capturing":  capturing,
		"caSha256":   caSha256,
		"caHashFile": caHashFile,
		"ips":        currentLANIPv4Strings(),
	}
	// 安全边界：GET /qing/ping 仅提供局域网服务发现元数据，绝不下发 pairToken。
	// 配对令牌仅通过本机回环接口 /api/network 展示在桌面端二维码/UI 中，由用户显式扫码或抄录授权。
	writeJSON(w, http.StatusOK, resp)
}

// pingAllowed 采用按来源 IP 的令牌桶限流：容忍双端口回退探测与前台/后台并发探活，
// 同时继续拦截持续高频探针刷屏。
func (a *Server) pingAllowed(ip string) bool {
	if ip == "" {
		ip = "?"
	}
	now := time.Now().UnixNano()
	const staleWindow = int64(30 * time.Second)

	a.pingMu.Lock()
	defer a.pingMu.Unlock()
	if a.pingBuckets == nil {
		a.pingBuckets = make(map[string]*pingTokenBucket)
	}
	if len(a.pingBuckets) > 1024 {
		for k, b := range a.pingBuckets {
			if now-b.lastNs > staleWindow {
				delete(a.pingBuckets, k)
			}
		}
	}
	b, ok := a.pingBuckets[ip]
	if !ok {
		a.pingBuckets[ip] = &pingTokenBucket{
			tokens: float64(pingBurst - 1),
			lastNs: now,
		}
		return true
	}
	elapsedSec := float64(now-b.lastNs) / float64(time.Second)
	if elapsedSec > 0 {
		b.tokens += elapsedSec * float64(pingPerSecond)
		if b.tokens > float64(pingBurst) {
			b.tokens = float64(pingBurst)
		}
		b.lastNs = now
	}
	if b.tokens < 1.0 {
		return false
	}
	b.tokens -= 1.0
	return true
}

// ---- POST /qing/appinfo ----

// handleQingAppInfo 接收 CMFA 推送的**全量**应用信息表，做 upsert（合并覆盖）后只存内存。
//
// 语义要点（与接口规格一致）：
// - 同一 pkg 以最新一次为准，覆盖旧的 label / icon；
// - **不删除**本次未出现的 pkg —— 可能只是这次没枚举到，删了会让历史会话丢图标；
// - 非法行（包名不合法）静默跳过，不影响其余行；
// - 图标解不开或超限时只丢图标、保留应用名。
func (a *Server) handleQingAppInfo(w http.ResponseWriter, r *http.Request) {
	if !isPrivateSource(r.RemoteAddr) {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreLanPrivateOnly)})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxAppInfoBody))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreLanBodyTooBig)})
		return
	}
	var push appInfoPush
	if err := json.Unmarshal(body, &push); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreLanJsonParseFail)})
		return
	}
	if push.Version != appInfoAPIVersion {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreLanProtoUnsupported)})
		return
	}
	if len(push.Apps) > maxAppInfoEntries {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreLanAppsLimit)})
		return
	}

	applied, icons := 0, 0
	type iconToSave struct {
		pkg string
		png []byte
	}
	var saveIcons []iconToSave
	var metaSnapshot map[string]string

	a.appMetaMu.Lock()
	if a.appMetaCache == nil {
		a.appMetaCache = make(map[string]appMeta)
	}
	if a.appMetaPushed == nil {
		a.appMetaPushed = make(map[string]struct{})
	}
	for _, row := range push.Apps {
		pkg := strings.TrimSpace(row.Pkg)
		if !validAppPackage(pkg) {
			continue
		}
		label := strings.TrimSpace(row.Label)
		if len(label) > maxAppLabelBytes {
			label = label[:maxAppLabelBytes]
		}
		var png []byte
		hasNewIcon := false
		if icon := strings.TrimSpace(row.Icon); icon != "" {
			if dec, err := base64.StdEncoding.DecodeString(icon); err == nil && len(dec) > 0 && len(dec) <= maxAppIconBytes {
				png = dec
				hasNewIcon = true
			}
		}
		// 防「无图标的行覆盖掉旧图标」：某行这次没带图标（png 为空），
		// 保留缓存里已有的图标，而不是用空值把它抹掉。带新图标才替换。
		// （协议 §2.4 说「以最新为准覆盖」，但「最新那行缺图标」不该等于「清空图标」，
		// 否则某次不带图标的推送会把整库图标洗白。）
		if len(png) == 0 {
			if prev, ok := a.appMetaCache[pkg]; ok && len(prev.iconPNG) > 0 {
				png = prev.iconPNG
			}
		}
		a.appMetaCache[pkg] = appMeta{label: label, iconPNG: png}
		a.appMetaPushed[pkg] = struct{}{}
		applied++
		if len(png) > 0 {
			icons++
		}
		if hasNewIcon && len(png) > 0 {
			saveIcons = append(saveIcons, iconToSave{pkg: pkg, png: png})
		}
	}
	total := len(a.appMetaCache)
	if applied > 0 && a.appIconCache != nil {
		metaSnapshot = make(map[string]string, len(a.appMetaCache))
		for pkg, m := range a.appMetaCache {
			metaSnapshot[pkg] = m.label
		}
	}
	a.appMetaMu.Unlock()

	if a.appIconCache != nil {
		for _, it := range saveIcons {
			a.appIconCache.PutMobile(it.pkg, it.png)
		}
		if metaSnapshot != nil {
			a.appIconCache.SaveMobileMeta(metaSnapshot)
		}
	}

	var rev int64
	if applied > 0 {
		rev = a.appMetaRev.Add(1)
		a.broadcastAppMetaRev(rev)
	} else {
		rev = a.appMetaRev.Load()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "count": total, "applied": applied, "icons": icons, "rev": rev,
	})
}

// handleQingAppInfoMissing 接收手机端上报的已安装/活跃包名列表，返回桌面端当前缺失
// 应用名或图标的包名子集，供手机端仅按需增量推送，彻底避免重复全量传图耗电。
func (a *Server) handleQingAppInfoMissing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !isPrivateSource(r.RemoteAddr) {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreLanPrivateOnly)})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 512<<10))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreLanBodyTooBig)})
		return
	}
	var req struct {
		Pkgs []string `json:"pkgs"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreLanJsonParseFail)})
		return
	}
	if len(req.Pkgs) > maxAppInfoEntries {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreLanPkgsLimit)})
		return
	}

	missing := make([]string, 0)
	seen := make(map[string]struct{}, len(req.Pkgs))
	a.appMetaMu.RLock()
	for _, raw := range req.Pkgs {
		pkg := strings.TrimSpace(raw)
		if !validAppPackage(pkg) {
			continue
		}
		if _, dup := seen[pkg]; dup {
			continue
		}
		seen[pkg] = struct{}{}
		m, ok := a.appMetaCache[pkg]
		hasLabel := ok && strings.TrimSpace(m.label) != ""
		hasIcon := (ok && len(m.iconPNG) > 0) || (a.appIconCache != nil && a.appIconCache.HasMobile(pkg))
		if !hasLabel || !hasIcon {
			missing = append(missing, pkg)
		}
	}
	a.appMetaMu.RUnlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"missing":    missing,
		"rev":        a.appMetaRev.Load(),
		"instanceId": a.serverInstanceID(),
	})
}

func (a *Server) subscribeAppMeta() chan int64 {
	ch := make(chan int64, 4)
	a.appMetaSubsMu.Lock()
	if a.appMetaSubs == nil {
		a.appMetaSubs = make(map[chan int64]struct{})
	}
	a.appMetaSubs[ch] = struct{}{}
	a.appMetaSubsMu.Unlock()
	return ch
}

func (a *Server) unsubscribeAppMeta(ch chan int64) {
	a.appMetaSubsMu.Lock()
	if a.appMetaSubs != nil {
		if _, ok := a.appMetaSubs[ch]; ok {
			delete(a.appMetaSubs, ch)
			close(ch)
		}
	}
	a.appMetaSubsMu.Unlock()
}

// broadcastAppMetaRev 必须在同一把锁内向所有订阅通道非阻塞发送（防止与 unsubscribe 竞态触发 send on closed channel）。
func (a *Server) broadcastAppMetaRev(rev int64) {
	a.appMetaSubsMu.Lock()
	for ch := range a.appMetaSubs {
		select {
		case ch <- rev:
		default:
		}
	}
	a.appMetaSubsMu.Unlock()
}

// ---- GET /api/appmeta（UI 端口，供前端查应用名）----

// handleAppMeta 返回「包名 → 应用名」表，供前端把工作台「应用程序」分组里的包名
// 显示成真实应用名。**不含图标**（图标走 /api/appicon?pkg= 懒加载，避免一次下发几百 KB）。
//
// 为什么不把应用名直接塞进 Flow：qing 重启后缓存为空，前端每次渲染都重新查一次，
// 这样等 CMFA 重推到达后，**已经抓到的会话也能立刻显示应用名**，不必等新流量。
func (a *Server) handleAppMeta(w http.ResponseWriter, r *http.Request) {
	a.appMetaMu.RLock()
	apps := make(map[string]string, len(a.appMetaCache))
	icons := make([]string, 0, len(a.appMetaCache))
	for pkg, m := range a.appMetaCache {
		if m.label != "" {
			apps[pkg] = m.label
		}
		if len(m.iconPNG) > 0 || (a.appIconCache != nil && a.appIconCache.HasMobile(pkg)) {
			icons = append(icons, pkg)
		}
	}
	a.appMetaMu.RUnlock()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(apps),
		"apps":  apps,
		"icons": icons,
		"rev":   a.appMetaRev.Load(),
	})
}

type knownAppItem struct {
	Value   string `json:"value"`
	Label   string `json:"label"`
	Kind    string `json:"kind"` // "local" | "mobile"
	InFlows bool   `json:"inFlows,omitempty"`
}

func localAppDisplayLabel(name string) string {
	n := strings.TrimSpace(name)
	if len(n) > 4 && strings.EqualFold(n[len(n)-4:], ".exe") {
		return n[:len(n)-4]
	}
	return n
}

func hasRealMobileAppLabel(pkg, label string) bool {
	lbl := strings.TrimSpace(label)
	return lbl != "" && !strings.EqualFold(lbl, strings.TrimSpace(pkg))
}

func (a *Server) hasDesktopAppIcon(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if a.appIconCache != nil && a.appIconCache.HasDesktop(name) {
		return true
	}
	if data := sysproc.AppIconByName(name); len(data) > 0 {
		if a.appIconCache != nil {
			a.appIconCache.PutDesktop(name, data)
		}
		return true
	}
	if data := sysproc.ResolveAppIcon(name); len(data) > 0 {
		if a.appIconCache != nil {
			a.appIconCache.PutDesktop(name, data)
		}
		return true
	}
	return false
}

// handleApps 返回聚合后的已知应用列表（本机已登记/活跃进程 + 手机 CMFA 已同步/活跃应用），
// 仅保留已有完整图标且（手机端）具有真实应用名的条目，供网关「应用程序」下拉速选使用。
func (a *Server) handleApps(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	localMap := map[string]*knownAppItem{}
	mobileMap := map[string]*knownAppItem{}

	addLocal := func(name string, inFlows bool) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToLower(name)
		if it, ok := localMap[key]; ok {
			if inFlows {
				it.InFlows = true
			}
			return
		}
		if !a.hasDesktopAppIcon(name) {
			return
		}
		localMap[key] = &knownAppItem{
			Value:   name,
			Label:   localAppDisplayLabel(name),
			Kind:    "local",
			InFlows: inFlows,
		}
	}

	for _, name := range sysproc.RegisteredAppNames() {
		addLocal(name, false)
	}

	a.appMetaMu.RLock()
	for pkg, m := range a.appMetaCache {
		pkg = strings.TrimSpace(pkg)
		if pkg == "" || !hasRealMobileAppLabel(pkg, m.label) {
			continue
		}
		if len(m.iconPNG) == 0 && (a.appIconCache == nil || !a.appIconCache.HasMobile(pkg)) {
			continue
		}
		mobileMap[pkg] = &knownAppItem{
			Value: pkg,
			Label: strings.TrimSpace(m.label),
			Kind:  "mobile",
		}
	}
	a.appMetaMu.RUnlock()

	if a.srv != nil {
		for _, f := range a.srv.Flows() {
			if f == nil {
				continue
			}
			if pkg := strings.TrimSpace(f.AppPackage); pkg != "" {
				if it, ok := mobileMap[pkg]; ok {
					it.InFlows = true
				}
			} else if name := strings.TrimSpace(f.AppName); name != "" {
				addLocal(name, true)
			}
		}
	}

	out := make([]knownAppItem, 0, len(localMap)+len(mobileMap))
	for _, it := range localMap {
		out = append(out, *it)
	}
	for _, it := range mobileMap {
		out = append(out, *it)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].InFlows != out[j].InFlows {
			return out[i].InFlows
		}
		li, lj := strings.ToLower(out[i].Label), strings.ToLower(out[j].Label)
		if li != lj {
			return li < lj
		}
		return strings.ToLower(out[i].Value) < strings.ToLower(out[j].Value)
	})

	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"count": len(out),
		"apps":  out,
	})
}

// appIconByPackage 取出某个包名的图标 PNG（内存优先，未命中回落磁盘持久缓存；都无则返回 nil）。
func (a *Server) appIconByPackage(pkg string) []byte {
	pkg = strings.TrimSpace(pkg)
	if !validAppPackage(pkg) {
		return nil
	}
	a.appMetaMu.RLock()
	if m, ok := a.appMetaCache[pkg]; ok && len(m.iconPNG) > 0 {
		a.appMetaMu.RUnlock()
		return m.iconPNG
	}
	a.appMetaMu.RUnlock()

	if a.appIconCache == nil {
		return nil
	}
	data := a.appIconCache.GetMobile(pkg)
	if len(data) == 0 {
		return nil
	}
	// 回填内存缓存（不覆盖已有 label）
	a.appMetaMu.Lock()
	if a.appMetaCache == nil {
		a.appMetaCache = make(map[string]appMeta)
	}
	m := a.appMetaCache[pkg]
	if len(m.iconPNG) == 0 {
		m.iconPNG = data
		a.appMetaCache[pkg] = m
	} else {
		data = m.iconPNG
	}
	a.appMetaMu.Unlock()
	return data
}
