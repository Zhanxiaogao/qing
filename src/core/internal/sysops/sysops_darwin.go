//go:build darwin

// Package sysops 在 macOS 上的实现。
//
// 设计口径与 Windows 版保持一致：
// - 只改「当前活跃网络服务」的代理，不遍历所有服务；
// - 退出时只还原「自己写进去的那一份」（ownership 判据）；
// - 代理指向本机某端口、但该端口已经没有监听时，才认为是我们残留的配置。
//
// macOS 与 Windows 的模型差异（注释里逐条对齐过）：
// - Windows 是单一 ProxyServer 文本 + ProxyEnable；macOS 是「每个网络服务 ×
// 每种协议（web / secureweb / socks）」各自独立的 Server/Port/Enabled。
// - Windows 的 ProxyOverride `<-loopback>` = 回环也走代理；macOS 用
// networksetup -setproxybypassdomains 表达「哪些不走代理」，因此是相反的写法。
// - WinHTTP / WinINET 是 Windows 专属概念，macOS 上没有对应层，相关函数保留
// 签名（uisrv 共用）但只做系统代理这一层。
package sysops

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ProxyOptions 字段与 Windows 版逐字对齐（uisrv 共用同一份调用）。
type ProxyOptions struct {
	Server   string // 抓包监听地址，例如 "127.0.0.1:9000"
	Socks    bool   // true=SOCKS5；false=HTTP/HTTPS
	Rule     int    // Windows 的 ProxyServer 写法（1/2/3）；macOS 无此概念，仅用于对等返回
	Loopback bool   // true=回环也走代理（等价 Windows 的 <-loopback>）
}

func (o ProxyOptions) buildProxyServer() string {
	if o.Socks {
		return "socks=" + o.Server
	}
	switch o.Rule {
	case 2:
		return "http=http://" + o.Server + ";https=http://" + o.Server
	case 3:
		return "http=" + o.Server + ";https=" + o.Server
	default:
		return o.Server
	}
}

// ProxyServerValue 返回「本次将要写进去的值」的稳定文本，供 uisrv 记录下来，
// 退出时再交给 ClearOwnedSystemProxyExact 做 ownership 比对。
func (o ProxyOptions) ProxyServerValue() string { return o.buildProxyServer() }

// SetSystemProxy 兼容旧调用：Web 代理 + ip:port + 回环不绕过。
func SetSystemProxy(server string) error {
	return SetSystemProxyEx(ProxyOptions{Server: server, Rule: 1, Loopback: true})
}

// SetSystemProxyEx 设置当前活跃网络服务的系统代理。
//
// 切换协议族时会显式关闭另一族（Windows 是单一 ProxyServer 被覆盖，
// macOS 上不关的话 HTTP 仍会走上一轮留下的旧代理）。
func SetSystemProxyEx(opts ProxyOptions) error {
	svc, err := activeService()
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(opts.Server)
	if err != nil {
		return fmt.Errorf("代理地址 %q 不是 host:port 形式: %w", opts.Server, err)
	}
	if opts.Socks {
		if err := setServiceProxy("socks", svc, host, port); err != nil {
			return err
		}
		disableProxyKind("web", svc)
		disableProxyKind("secureweb", svc)
	} else {
		if err := setServiceProxy("web", svc, host, port); err != nil {
			return err
		}
		if err := setServiceProxy("secureweb", svc, host, port); err != nil {
			return err
		}
		disableProxyKind("socks", svc)
	}
	// Loopback=true ⇒ 回环也走代理 ⇒ bypass 列表里不能出现 localhost/127.0.0.1。
	bypass := []string{"*.local", "169.254/16"}
	if !opts.Loopback {
		bypass = append(bypass, "localhost", "127.0.0.1")
	}
	setBypassDomains(svc, bypass)
	proxyInvalidate()
	return nil
}

// ClearSystemProxy 无条件关闭当前活跃服务的三种代理（与 Windows 版一致）。
func ClearSystemProxy() error {
	svc, err := activeService()
	if err != nil {
		return err
	}
	for _, kind := range []string{"web", "secureweb", "socks"} {
		disableProxyKind(kind, svc)
	}
	proxyInvalidate()
	return nil
}

// ResetLocalSystemProxy 只在「代理指向本机且端口已死」时关闭。
func ResetLocalSystemProxy() error {
	if !SystemProxyEnabled() {
		return nil
	}
	_, states, err := proxySnapshot()
	if err != nil {
		return err
	}
	hosts := localHostSet()
	for _, st := range states {
		if !st.enabled {
			continue
		}
		if _, ok := hosts[strings.ToLower(strings.Trim(st.server, "[]"))]; !ok {
			continue
		}
		if !proxyEndpointAlive(net.JoinHostPort(st.server, st.port)) {
			return ClearSystemProxy()
		}
	}
	return nil
}

// ResetOwnedSystemProxy 还原「指向本机指定端口」的残留代理。
func ResetOwnedSystemProxy(port int) error {
	return ResetOwnedSystemProxyFor("", port)
}

// ResetOwnedSystemProxyFor 在端口匹配之外，额外接受 ownedHost（配置里记录的本机 IP）。
func ResetOwnedSystemProxyFor(ownedHost string, port int) error {
	if port <= 0 {
		return ResetLocalSystemProxy()
	}
	if !SystemProxyEnabled() {
		return nil
	}
	svc, states, err := proxySnapshot()
	if err != nil {
		return err
	}
	hosts := localHostSet()
	addOwnedHost(hosts, ownedHost)
	cleared := false
	for _, st := range states {
		if !st.enabled || st.port != strconv.Itoa(port) {
			continue
		}
		if _, ok := hosts[strings.ToLower(strings.Trim(st.server, "[]"))]; !ok {
			continue
		}
		// 端口还活着 ⇒ 可能用户自己在用（或是别的抓包工具），不动。
		if proxyEndpointAlive(net.JoinHostPort(st.server, st.port)) {
			continue
		}
		disableProxyKind(st.kind, svc)
		cleared = true
	}
	if cleared {
		proxyInvalidate()
	}
	return nil
}

// ResetOwnedWinINETProxyFor 语义等同 ResetOwnedSystemProxyFor，额外返回「是否清了」。
func ResetOwnedWinINETProxyFor(ownedHost string, port int) (bool, error) {
	if port <= 0 {
		return false, nil
	}
	if !SystemProxyEnabled() {
		return false, nil
	}
	svc, states, err := proxySnapshot()
	if err != nil {
		return false, err
	}
	hosts := localHostSet()
	addOwnedHost(hosts, ownedHost)
	cleared := false
	for _, st := range states {
		if !st.enabled || st.port != strconv.Itoa(port) {
			continue
		}
		if _, ok := hosts[strings.ToLower(strings.Trim(st.server, "[]"))]; !ok {
			continue
		}
		if proxyEndpointAlive(net.JoinHostPort(st.server, st.port)) {
			continue
		}
		disableProxyKind(st.kind, svc)
		cleared = true
	}
	return cleared, nil
}

// ResetOwnedWinHTTPProxyFor macOS 没有 WinHTTP 这一层，保留签名。
func ResetOwnedWinHTTPProxyFor(string, int) error { return nil }

// ResetOwnedWinHTTPProxyAsync macOS 没有 WinHTTP 这一层，保留签名。
func ResetOwnedWinHTTPProxyAsync(string, int) {}

// SystemProxyServer 返回当前生效的代理地址（host:port）；未开启返回空串。
func SystemProxyServer() string {
	_, states, err := proxySnapshot()
	if err != nil {
		return ""
	}
	// 优先 HTTP，其次 HTTPS，最后 SOCKS —— 与 Windows 读 ProxyServer 时
	// 「http 优先」的直觉一致。
	for _, want := range []string{"web", "secureweb", "socks"} {
		for _, st := range states {
			if st.kind == want && st.enabled && st.server != "" && st.port != "" {
				return net.JoinHostPort(st.server, st.port)
			}
		}
	}
	return ""
}

// SystemProxyEnabled 任一代理协议启用即为 true。
func SystemProxyEnabled() bool {
	_, states, err := proxySnapshot()
	if err != nil {
		return false
	}
	for _, st := range states {
		if st.enabled {
			return true
		}
	}
	return false
}

// SystemProxyPointsTo 当前代理是否指向本机（含 ownedHost 与所有本地地址）的指定端口。
func SystemProxyPointsTo(listenIP string, port int) bool {
	if port <= 0 {
		return false
	}
	_, states, err := proxySnapshot()
	if err != nil {
		return false
	}
	hosts := localHostSet()
	addOwnedHost(hosts, listenIP)
	for _, st := range states {
		if !st.enabled || st.port != strconv.Itoa(port) {
			continue
		}
		if _, ok := hosts[strings.ToLower(strings.Trim(st.server, "[]"))]; ok {
			return true
		}
	}
	return false
}

// ClearOwnedSystemProxyExact 只有在「当前启用的代理全部落在 expected 描述的
// endpoint 集合里」时才清 —— 即确认这份配置就是自己写进去的那一份。
//
// 与 Windows 的字符串精确比较不同：macOS 把 http/https/socks 拆成三条，
// 因此把 expected 解析成 endpoint 集合，要求「每一条启用的都在集合里」，
// 避免 http=x;https=y 这种写法在 mac 上永远匹配不上。
func ClearOwnedSystemProxyExact(expected string) (bool, error) {
	want := proxyEndpoints(expected)
	if len(want) == 0 {
		return false, nil
	}
	_, states, err := proxySnapshot()
	if err != nil {
		return false, err
	}
	enabled := 0
	for _, st := range states {
		if !st.enabled {
			continue
		}
		enabled++
		ep := net.JoinHostPort(st.server, st.port)
		found := false
		for _, w := range want {
			if strings.EqualFold(w, ep) {
				found = true
				break
			}
		}
		if !found {
			return false, nil // 有别人设置的代理项 ⇒ 不动
		}
	}
	if enabled == 0 {
		return false, nil
	}
	if err := ClearSystemProxy(); err != nil {
		return false, err
	}
	return true, nil
}

// ---- 证书：用户级 login keychain（免 sudo，只影响当前用户） ----

// InstallCert 把 CA 装进当前用户的 login keychain 并标记为受信任根。
//
// 注意：macOS 会弹一次钥匙串授权框（密码 / Touch ID），这是系统行为，
// 无法在无人值守场景绕过 —— 所以调用方必须把它做成显式按钮，不能自动执行。
func InstallCert(certPath string) error {
	kc, err := loginKeychain()
	if err != nil {
		return err
	}
	out, err := exec.Command(
		"security", "add-trusted-cert",
		"-r", "trustRoot",
		"-p", "ssl",
		"-k", kc,
		certPath,
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("security add-trusted-cert 失败: %v\n%s", err, strings.TrimSpace(string(out)))
	}
	cn, err := certCommonName(certPath)
	if err == nil && cn != "" {
		if !certInKeychain(cn, kc) {
			return errors.New("命令执行成功，但在 login keychain 中未找到该证书（可能被系统拒绝）")
		}
	}
	return nil
}

// UninstallCert 从当前用户 keychain 移除证书（连带信任设置）。
func UninstallCert(certPath string) error {
	kc, _ := loginKeychain()
	var firstErr error
	if cn, err := certCommonName(certPath); err == nil && cn != "" && kc != "" {
		out, e := exec.Command("security", "delete-certificate", "-c", cn, kc).CombinedOutput()
		if e == nil {
			return nil
		}
		firstErr = fmt.Errorf("security delete-certificate 失败: %v\n%s", e, strings.TrimSpace(string(out)))
	}
	out, e := exec.Command("security", "remove-trusted-cert", certPath).CombinedOutput()
	if e != nil {
		if firstErr != nil {
			return firstErr
		}
		return fmt.Errorf("security remove-trusted-cert 失败: %v\n%s", e, strings.TrimSpace(string(out)))
	}
	return nil
}

// CheckCertInstalled 检测当前用户/系统钥匙串中是否已安装并信任该根 CA 证书。
func CheckCertInstalled(certPath string) CertTrustStatus {
	if _, err := certSHA1(certPath); err != nil {
		return CertTrustStatus{Installed: false, Verified: false, Error: err.Error()}
	}
	cn, err := certCommonName(certPath)
	if err != nil || cn == "" {
		return CertTrustStatus{Installed: false, Verified: false, Error: "无法读取证书主体名称"}
	}
	if kc, err := loginKeychain(); err == nil && kc != "" && certInKeychain(cn, kc) {
		// 进一步验证 SSL 策略是否被设为信任（避免仅导入未信任造成假绿）
		if exec.Command("security", "verify-cert", "-c", certPath, "-p", "ssl").Run() == nil {
			return CertTrustStatus{Installed: true, Verified: true, Store: "keychain"}
		}
	}
	if exec.Command("security", "verify-cert", "-c", certPath, "-p", "ssl").Run() == nil {
		return CertTrustStatus{Installed: true, Verified: true, Store: "keychain"}
	}
	return CertTrustStatus{Installed: false, Verified: true}
}

// ListQingRootCerts 返回 macOS 钥匙串中的 qing 根证书（暂提供基础空列表占位）。
func ListQingRootCerts(string) ([]InstalledRootCert, error) { return nil, nil }

// DeleteRootCerts 删除指定指纹的根证书（macOS 暂返回不支持）。
func DeleteRootCerts([]string) (int, error) {
	return 0, errors.New("macOS 请通过钥匙串访问删除旧证书")
}

// ---- 内部实现 ----

type proxyState struct {
	kind    string // web / secureweb / socks
	enabled bool
	server  string
	port    string
}

// macOS 读一次代理状态要起 4 个子进程（route + networksetup 两次 + 三条 -get*），
// 而 uisrv 的 /api/state 会在同一轮里连续问 SystemProxyEnabled / PointsTo / Server。
// 不加缓存时一次状态刷新能起十几个进程，UI 轮询会把机器拖慢。
//
// 500ms TTL 足够覆盖「同一轮多个读」，又不会让用户手动改完代理后长时间看不到变化；
// 任何写操作都会立刻 invalidate。
const proxyStateTTL = 500 * time.Millisecond

var (
	stateMu   sync.Mutex
	stateAt   time.Time
	stateSvc  string
	stateList []proxyState
)

// proxySnapshot 返回当前活跃服务与三种代理状态（带 500ms 缓存）。
func proxySnapshot() (string, []proxyState, error) {
	stateMu.Lock()
	defer stateMu.Unlock()
	if stateList != nil && time.Since(stateAt) < proxyStateTTL {
		return stateSvc, stateList, nil
	}
	svc, err := activeService()
	if err != nil {
		// 失败不进缓存：下一次立刻重试（可能只是网络服务正在切换）
		return "", nil, err
	}
	list, err := readProxyStates(svc)
	if err != nil {
		return svc, list, err
	}
	stateAt, stateSvc, stateList = time.Now(), svc, list
	return svc, list, nil
}

func proxyInvalidate() {
	stateMu.Lock()
	stateAt = time.Time{}
	stateList = nil
	stateMu.Unlock()
}

// activeService 找到「当前有默认路由」的网络服务名（Wi-Fi / Ethernet / …）。
//
// 不遍历所有服务：macOS 上同时存在 VPN、Thunderbolt Bridge、iPhone USB 等，
// 全都改一遍既慢又会污染用户配置。
func activeService() (string, error) {
	dev := defaultRouteDevice()
	out, err := exec.Command("networksetup", "-listnetworkserviceorder").Output()
	if err != nil {
		return "", fmt.Errorf("networksetup 不可用: %w", err)
	}
	type svc struct{ name, device string }
	var list []svc
	var cur string
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "(Hardware Port:") {
			device := ""
			if i := strings.Index(line, "Device: "); i >= 0 {
				device = strings.TrimRight(line[i+len("Device: "):], ")")
				device = strings.TrimSpace(device)
			}
			if cur != "" {
				list = append(list, svc{name: cur, device: device})
			}
			continue
		}
		if strings.HasPrefix(line, "(") {
			if i := strings.Index(line, ") "); i >= 0 {
				cur = strings.TrimSpace(line[i+2:])
			}
		}
	}
	if dev != "" {
		for _, s := range list {
			if s.device == dev {
				return s.name, nil
			}
		}
	}
	for _, s := range list {
		if s.name == "Wi-Fi" || s.device == "en0" {
			return s.name, nil
		}
	}
	for _, s := range list {
		if strings.Contains(s.name, "Ethernet") {
			return s.name, nil
		}
	}
	if len(list) > 0 {
		return list[0].name, nil
	}
	return "", errors.New("找不到可用的网络服务（networksetup -listnetworkserviceorder 为空）")
}

func defaultRouteDevice() string {
	out, err := exec.Command("route", "-n", "get", "default").Output()
	if err != nil {
		return ""
	}
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "interface:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "interface:"))
		}
	}
	return ""
}

func setServiceProxy(kind, svc, host, port string) error {
	setFlag, stateFlag, err := proxyFlags(kind)
	if err != nil {
		return err
	}
	if out, err := exec.Command("networksetup", setFlag, svc, host, port).CombinedOutput(); err != nil {
		return fmt.Errorf("networksetup %s %s 失败: %v\n%s", setFlag, svc, err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("networksetup", stateFlag, svc, "on").CombinedOutput(); err != nil {
		return fmt.Errorf("networksetup %s %s on 失败: %v\n%s", stateFlag, svc, err, strings.TrimSpace(string(out)))
	}
	return nil
}

func disableProxyKind(kind, svc string) {
	_, stateFlag, err := proxyFlags(kind)
	if err != nil {
		return
	}
	_ = exec.Command("networksetup", stateFlag, svc, "off").Run()
}

func proxyFlags(kind string) (setFlag, stateFlag string, err error) {
	switch kind {
	case "web":
		return "-setwebproxy", "-setwebproxystate", nil
	case "secureweb":
		return "-setsecurewebproxy", "-setsecurewebproxystate", nil
	case "socks":
		return "-setsocksfirewallproxy", "-setsocksfirewallproxystate", nil
	}
	return "", "", fmt.Errorf("未知代理类型 %q", kind)
}

func setBypassDomains(svc string, domains []string) {
	args := append([]string{"-setproxybypassdomains", svc}, domains...)
	_ = exec.Command("networksetup", args...).Run()
}

func readProxyStates(svc string) ([]proxyState, error) {
	kinds := []string{"web", "secureweb", "socks"}
	states := make([]proxyState, 0, len(kinds))
	var firstErr error
	for _, kind := range kinds {
		st, err := readProxyState(kind, svc)
		if err != nil && firstErr == nil {
			firstErr = err
		}
		states = append(states, st)
	}
	if firstErr != nil && len(states) == 0 {
		return nil, firstErr
	}
	return states, nil
}

func readProxyState(kind, svc string) (proxyState, error) {
	st := proxyState{kind: kind}
	var flag string
	switch kind {
	case "web":
		flag = "-getwebproxy"
	case "secureweb":
		flag = "-getsecurewebproxy"
	case "socks":
		flag = "-getsocksfirewallproxy"
	default:
		return st, fmt.Errorf("未知代理类型 %q", kind)
	}
	out, err := exec.Command("networksetup", flag, svc).Output()
	if err != nil {
		return st, err
	}
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "Enabled:"):
			st.enabled = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(line, "Enabled:")), "Yes")
		case strings.HasPrefix(line, "Server:"):
			st.server = strings.TrimSpace(strings.TrimPrefix(line, "Server:"))
		case strings.HasPrefix(line, "Port:"):
			st.port = strings.TrimSpace(strings.TrimPrefix(line, "Port:"))
		}
	}
	return st, nil
}

func loginKeychain() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Library", "Keychains")
	// Ventura 之后是 login.keychain-db；老系统是 login.keychain。存在哪个用哪个。
	for _, name := range []string{"login.keychain-db", "login.keychain"} {
		p := filepath.Join(dir, name)
		if _, statErr := os.Stat(p); statErr == nil {
			return p, nil
		}
	}
	return filepath.Join(dir, "login.keychain-db"), nil
}

func certCommonName(certPath string) (string, error) {
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return "", err
	}
	der := raw
	if block, _ := pem.Decode(raw); block != nil {
		der = block.Bytes
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return "", err
	}
	return cert.Subject.CommonName, nil
}

func certInKeychain(cn, keychain string) bool {
	out, err := exec.Command("security", "find-certificate", "-c", cn, "-a", keychain).Output()
	return err == nil && strings.Contains(string(out), "keychain:")
}
