//go:build windows

// Package sysops 提供 Windows 平台特定的系统操作：
// - 将根 CA 证书安装到「受信任的根证书颁发机构」
// - 开启/关闭系统代理（WinINET 注册表 + WinHTTP）
//
// 这些操作需要管理员权限（会触发 UAC 提示）。
package sysops

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"

	"qing/core/internal/i18n"
)

// WinINET 选项常量：直接改注册表后必须广播，否则已运行的浏览器/WebView2/
// 其他 WinINET 应用会继续使用缓存的旧代理（表现为注册表已关闭代理但仍全网断网）。
const (
	internetOptionSettingsChanged = 39
	internetOptionRefresh         = 37
)

var (
	modWinInet             = syscall.NewLazyDLL("wininet.dll")
	procInternetSetOptionW = modWinInet.NewProc("InternetSetOptionW")

	modCrypt32                     = syscall.NewLazyDLL("crypt32.dll")
	procCertOpenStore              = modCrypt32.NewProc("CertOpenStore")
	procCertFindCertificateInStore = modCrypt32.NewProc("CertFindCertificateInStore")
	procCertFreeCertificateContext = modCrypt32.NewProc("CertFreeCertificateContext")
	procCertCloseStore             = modCrypt32.NewProc("CertCloseStore")
)

// notifyProxyChanged 通知系统代理设置已变化，强制所有 WinINET 客户端立即重读。
// 必须在写完 ProxyEnable/ProxyServer/ProxyOverride 注册表键之后调用。
func notifyProxyChanged() {
	// hInternet=0 表示全局设置；dwBufferLength=0、lpBuffer=NULL。
	procInternetSetOptionW.Call(0, internetOptionSettingsChanged, 0, 0)
	procInternetSetOptionW.Call(0, internetOptionRefresh, 0, 0)
}

// ---- 系统代理读写----
//
// 为什么不再用 reg.exe：每次 `reg add/query` 都是一次进程创建（本机实测 13–26ms），
// 开关系统代理要连着写 3~4 个值 + netsh，累加就是几百 ms 到 1s+ ——
// 界面点下去像"没反应"。注册表 API 是微秒级，且不需要子进程。
const inetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// winhttpMu 串行化 netsh winhttp 调用：它们都在后台 goroutine 里跑，
// 「暂停→重置」和「开启→设置」挨得很近时，并行执行可能反序（reset 落在 set 之后）。
var winhttpMu sync.Mutex

func openInetSettings(write bool) (registry.Key, error) {
	access := uint32(registry.QUERY_VALUE)
	if write {
		access |= registry.SET_VALUE
	}
	return registry.OpenKey(registry.CURRENT_USER, inetSettingsKey, access)
}

func regReadDWORD(name string) (uint32, error) {
	k, err := openInetSettings(false)
	if err != nil {
		return 0, err
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return uint32(v), err
}

func regReadString(name string) (string, error) {
	k, err := openInetSettings(false)
	if err != nil {
		return "", err
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	return v, err
}

func regWriteDWORD(name string, v uint32) error {
	k, err := openInetSettings(true)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(name, v)
}

func regWriteString(name, v string) error {
	k, err := openInetSettings(true)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetStringValue(name, v)
}

// regCmdSet 是注册表 API 不可用时的兜底（历史实现，保留以免老机器行为倒退）。
func regCmdSet(name, val, typ string) error {
	cmd := exec.Command("reg", "add",
		`HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		"/v", name, "/t", typ, "/d", val, "/f")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

// InstallCert 将指定路径的证书安装到「受信任的根证书颁发机构」。
//
// 策略（按可信范围由大到小）：
// 1. 优先装到「本机 Root 存储」（certutil -addstore Root）：全机器生效，
// Chrome/Edge、系统服务、其他账户都能信任。需要管理员权限。
// 2. 若当前非管理员，则回退到「当前用户 Root 存储」（-user Root）：至少本用户可用，
// 无需提权，浏览器（用户态）也能识别。
//
// 校验说明（重要）：
//
// 旧版本用 certutil -verifystore <hash> 做二次校验，但中文 Windows 的 certutil
// 输出是 GBK 编码，Go 按 UTF-8 读取时指纹解析不稳定；且 -verifystore 在部分系统上
// 匹配行为不一致，导致「明明装上了却报未在证书库中找到」的误报。
// 现改为用 PowerShell 读取证书库与文件指纹（纯 ASCII，无编码问题）做精确比对。
// 若 PowerShell 不可用导致校验无法执行，则以 certutil 命令成功为准，绝不误报失败。
func InstallCert(certPath string) error {
	// 优先尝试本机存储（需管理员；非管理员会失败并回退）
	if err := runCertutil("-addstore", "-f", "Root", certPath); err == nil {
		// 命令成功 → 校验；校验无法执行时按成功处理，避免误报
		if !certInstalledPS(certPath, false) {
			// 校验明确判定"未找到"时，仍尝试用户存储兜底，避免本机存储静默写入失败
			// （例如策略允许命令返回 0 但实际被拦截）
		} else {
			return nil
		}
	}
	// 回退：当前用户存储
	if err := runCertutil("-addstore", "-f", "-user", "Root", certPath); err != nil {
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsCertInstallFail, "err", err))
	}
	if !certInstalledPS(certPath, true) {
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsCertVerifyFail))
	}
	return nil
}

// psSingleQuote 把一段文本安全地嵌进 PowerShell 的**单引号字符串字面量**。
//
// PowerShell 单引号串里唯一需要转义的字符就是单引号本身：把它翻倍写成两个单引号。
//
// P2-d：此前 `certFingerprintPS` 直接把证书路径 `%s` 塞进单引号串，
// 路径里只要出现一个 `'`（例如 `C:\Users\O'Brien\AppData\...`）就会**提前结束字面量**：
// 轻则脚本语法错、校验恒失败（表现为「证书明明装上了却报未找到」），
// 重则把后面的内容当代码执行（注入）。证书路径来自用户目录，含 `'` 完全可能。
func psSingleQuote(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// certFingerprintPSScript 生成「读取证书文件 SHA-1 指纹」的 PowerShell 脚本。
func certFingerprintPSScript(certPath string) string {
	return fmt.Sprintf(
		`(New-Object System.Security.Cryptography.X509Certificates.X509Certificate2('%s')).Thumbprint`,
		psSingleQuote(certPath),
	)
}

// certInstalledPSScript 生成「在指定 Root 存储里比对指纹」的 PowerShell 脚本。
//
// fp 与 store 都是**程序内生成的常量形态**（前者已被过滤成 0-9A-F，后者是三选一的固定串），
// 正常不可能含单引号；仍统一过一遍 psSingleQuote —— 让「凡嵌入单引号串的文本都要转义」
// 成为这条代码路径上无例外的规矩，避免以后有人把 store 换成动态值又忘了转义。
func certInstalledPSScript(fp, store string) string {
	return fmt.Sprintf(
		`$fp='%s'; if (Get-ChildItem '%s' -ErrorAction SilentlyContinue | Where-Object { $_.Thumbprint -eq $fp }) { 'FOUND' } else { 'MISSING' }`,
		psSingleQuote(fp), psSingleQuote(store),
	)
}

// certInstalledPS 用 PowerShell 判断证书是否已进入指定 Root 存储。
//
// 采用「文件指纹 ↔ 存储指纹」精确比对：
// - 文件侧：X509Certificate2.Thumbprint（SHA-1，纯大写十六进制 ASCII）
// - 存储侧：Get-ChildItem Cert:\<store>\Root 逐项比对 Thumbprint
//
// 返回值语义：
// - true ：已确认存在
// - false ：PowerShell 可执行且明确判定"不存在"
// - 校验无法执行（PowerShell 缺失/被禁用）时返回 true，交由 certutil 结果决定，
// 避免因环境问题造成"装上了却报失败"的误报。
func certInstalledPS(certPath string, user bool) bool {
	fp, err := certFingerprintPS(certPath)
	if err != nil || fp == "" {
		return true // 拿不到指纹 → 不做判定，信任 certutil
	}
	store := "Cert:\\LocalMachine\\Root"
	if user {
		store = "Cert:\\CurrentUser\\Root"
	}
	out, err := runPowerShell(certInstalledPSScript(fp, store))
	if err != nil {
		return true // 校验执行失败 → 不做判定
	}
	s := strings.ToUpper(strings.TrimSpace(string(out)))
	if strings.Contains(s, "FOUND") && !strings.Contains(s, "MISSING") {
		return true
	}
	if strings.Contains(s, "MISSING") {
		return false
	}
	return true // 输出无法识别 → 不做判定
}

// certFingerprintPS 用 PowerShell 读取证书文件的 SHA-1 指纹（大写十六进制）。
func certFingerprintPS(certPath string) (string, error) {
	out, err := runPowerShell(certFingerprintPSScript(certPath))
	if err != nil {
		return "", err
	}
	fp := strings.ToUpper(strings.TrimSpace(string(out)))
	// 仅保留十六进制字符（去除可能的 BOM/换行）
	var b strings.Builder
	for _, c := range fp {
		if (c >= '0' && c <= '9') || (c >= 'A' && c <= 'F') {
			b.WriteRune(c)
		}
	}
	return b.String(), nil
}

// runPowerShell 执行一段 PowerShell 脚本并返回标准输出。
// 使用 -NoProfile 避免用户配置干扰，-ExecutionPolicy Bypass 避免脚本执行策略拦截。
func runPowerShell(script string) ([]byte, error) {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive",
		"-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Output()
}

// runCertutil 执行 certutil 并返回错误（含输出，便于排查）。
func runCertutil(args ...string) error {
	cmd := exec.Command("certutil", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsCertutilFail, "args", args, "err", err, "out", string(out)))
	}
	return nil
}

// certInstalled 通过比对证书指纹确认是否已进入目标存储（certutil 版本，保留作兜底）。
// 注意：certutil 在中文 Windows 下输出为 GBK，解析不稳定，主校验请使用 certInstalledPS。
func certInstalled(certPath string, user bool) bool {
	// 先取文件指纹
	hc := exec.Command("certutil", "-hashfile", certPath, "SHA1")
	hc.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	hout, err := hc.Output()
	if err != nil {
		return true // 拿不到指纹就不做二次校验，信任 addstore 的结果
	}
	hash := firstHexToken(string(hout))
	if hash == "" {
		return true
	}
	// 在目标存储中查找
	args := []string{"-verifystore"}
	if user {
		args = append(args, "-user")
	}
	args = append(args, "Root", hash)
	vc := exec.Command("certutil", args...)
	vc.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := vc.Run(); err != nil {
		return false
	}
	return true
}

// firstHexToken 从 certutil 输出中提取第一段纯十六进制字符串（SHA1 指纹）。
func firstHexToken(s string) string {
	for _, line := range splitLines(s) {
		t := trimSpace(line)
		if len(t) >= 40 && isHex(t) {
			return t[:40]
		}
	}
	return ""
}

func splitLines(s string) []string {
	var out []string
	cur := ""
	for _, r := range s {
		if r == '\n' {
			out = append(out, cur)
			cur = ""
			continue
		}
		if r != '\r' {
			cur += string(r)
		}
	}
	out = append(out, cur)
	return out
}

func trimSpace(s string) string {
	i, j := 0, len(s)
	for i < j && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	for j > i && (s[j-1] == ' ' || s[j-1] == '\t') {
		j--
	}
	return s[i:j]
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return len(s) > 0
}

// UninstallCert 从当前用户的受信任根存储中移除证书。
func UninstallCert(certPath string) error {
	cmd := exec.Command("certutil", "-delstore", "-user", "Root", certPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsCertutilUninstallFail, "err", err, "out", string(out)))
	}
	return nil
}

// CheckCertInstalled 通过 Win32 CryptoAPI (crypt32.dll) 检测根 CA 是否已安装到本机或当前用户 Root 存储。
// 相比启动 PowerShell/certutil，直接调用系统 API 耗时 <1ms、无弹窗、不受中文控制台编码影响。
func CheckCertInstalled(certPath string) CertTrustStatus {
	fp, err := certSHA1(certPath)
	if err != nil {
		return CertTrustStatus{Installed: false, Verified: false, Error: err.Error()}
	}
	const (
		certStoreProvSystemW        = 10
		certStoreOpenExistingFlag   = 0x00004000
		certStoreReadOnlyFlag       = 0x00008000
		certSystemStoreCurrentUser  = 0x00010000
		certSystemStoreLocalMachine = 0x00020000
		x509AsnEncoding             = 0x00000001
		pkcs7AsnEncoding            = 0x00010000
		certFindSha1Hash            = 0x00010000
	)
	type cryptHashBlob struct {
		cbData uint32
		pbData *byte
	}
	rootName, err := syscall.UTF16PtrFromString("ROOT")
	if err != nil {
		return CertTrustStatus{Installed: false, Verified: false, Error: err.Error()}
	}
	blob := cryptHashBlob{
		cbData: uint32(len(fp)),
		pbData: &fp[0],
	}
	stores := []struct {
		name string
		flag uintptr
	}{
		{name: "machine", flag: certSystemStoreLocalMachine},
		{name: "user", flag: certSystemStoreCurrentUser},
	}
	opened := 0
	var lastErr error
	for _, st := range stores {
		flags := uintptr(certStoreOpenExistingFlag|certStoreReadOnlyFlag) | st.flag
		hStore, _, openErr := procCertOpenStore.Call(
			certStoreProvSystemW,
			0,
			0,
			flags,
			uintptr(unsafe.Pointer(rootName)),
		)
		if hStore == 0 {
			lastErr = openErr
			continue
		}
		opened++
		ctx, _, _ := procCertFindCertificateInStore.Call(
			hStore,
			x509AsnEncoding|pkcs7AsnEncoding,
			0,
			certFindSha1Hash,
			uintptr(unsafe.Pointer(&blob)),
			0,
		)
		if ctx != 0 {
			procCertFreeCertificateContext.Call(ctx)
			procCertCloseStore.Call(hStore, 0)
			return CertTrustStatus{Installed: true, Verified: true, Store: st.name}
		}
		procCertCloseStore.Call(hStore, 0)
	}
	if opened == 0 {
		msg := i18n.TActive(i18n.KeyCoreSysopsOpenStoreFail)
		if lastErr != nil {
			msg = lastErr.Error()
		}
		return CertTrustStatus{Installed: false, Verified: false, Error: msg}
	}
	return CertTrustStatus{Installed: false, Verified: true}
}

// ProxyOptions 是写入系统代理时的选项（j版：系统代理右键菜单）。
type ProxyOptions struct {
	Server string // 抓包监听地址，形如 "127.0.0.1:9000"
	Socks  bool   // true=Socks 代理（ProxyServer=socks=...）；false=Web(http) 代理
	Rule   int    // Web 代理规则：1=ip:port（默认）；2=http=http://ip:port;https=http://ip:port；3=http=ip:port;https=ip:port
	// Loopback 对应菜单「配置回环」勾选态：
	// true（默认勾选）→ ProxyOverride 写 <-loopback>，连 127.0.0.1/localhost 流量也走代理（抓本机服务必需）；
	// false → 写 <local>，本机地址绕过代理。
	Loopback bool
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

// ProxyServerValue 返回「按当前选项将要写进注册表 ProxyServer 的原文」。
//
// 导出它的唯一用途：管理端需要**记住自己写过什么**（见 uisrv 的 Config.SysProxyWritten）。
// 「注册表里的值 == 我们上次写进去的那一串」是比端口探测硬得多的归属证据 ——
// 既能检测出系统代理被别的程序改写（P2-1），也能在端口被无关程序占用时
// 仍认出自己的残留并清掉（P2-2）。详见 ClearOwnedSystemProxyExact。
func (o ProxyOptions) ProxyServerValue() string { return o.buildProxyServer() }

// SetSystemProxy 开启系统代理（兼容旧调用：等价 Web 代理 + ip:port 规则 + 配置回环）。
func SetSystemProxy(server string) error {
	return SetSystemProxyEx(ProxyOptions{Server: server, Rule: 1, Loopback: true})
}

// SetSystemProxyEx 开启系统代理。
//
// ：WinINET 改为**直写注册表**（golang.org/x/sys/windows/registry），
// 不再一次起 4 个 reg.exe 子进程 —— 本机实测一次 reg.exe 13–26ms，
// 叠加 netsh 后开关要几百 ms 到 1s+，界面看起来"点了没反应"。
// 写失败时退回原来的 reg.exe 路径（极少数注册表 ACL 异常的老机器）。
//
// WinHTTP 只影响系统服务（且 netsh 需要管理员），一律放后台，绝不挡开关；
// 用 winhttpMu 串行化，保证「先关后开」的调用顺序不会被异步执行颠倒。
func SetSystemProxyEx(opts ProxyOptions) error {
	// 先写地址再开开关：反过来的话，ProxyServer 写失败会留下「开关=1 + 旧地址」的坏状态。
	server := opts.buildProxyServer()
	if err := regWriteString("ProxyServer", server); err != nil {
		if e2 := regCmdSet("ProxyServer", server, "REG_SZ"); e2 != nil {
			return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreSysopsProxySetFail, "err", err), err)
		}
	}
	if err := regWriteDWORD("ProxyEnable", 1); err != nil {
		if e2 := regCmdSet("ProxyEnable", "1", "REG_DWORD"); e2 != nil {
			return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreSysopsProxyOnFail, "err", err), err)
		}
	}
	// 配置回环：勾选 <-loopback>（回环也走代理）；不勾选 <local>（绕过本机）
	bypass := "<local>"
	if opts.Loopback {
		bypass = "<-loopback>"
	}
	_ = regWriteString("ProxyOverride", bypass)
	// 广播代理变更：让已运行的浏览器/WebView2/各应用立即放弃缓存的旧代理
	notifyProxyChanged()
	// WinHTTP 仅支持单一 host:port；Socks 与按协议拆分规则不适用。
	go setWinHTTPProxy(opts)
	return nil
}

// setWinHTTPProxy 是开关路径上的 WinHTTP 那一层（异步、失败静默）。
func setWinHTTPProxy(opts ProxyOptions) {
	winhttpMu.Lock()
	defer winhttpMu.Unlock()
	var wh *exec.Cmd
	if !opts.Socks && opts.Rule != 2 && opts.Rule != 3 {
		wh = exec.Command("netsh", "winhttp", "set", "proxy", opts.Server)
	} else {
		// P1-2：当前写法 WinHTTP 表达不出来（socks= / 按协议拆分）。
		// 必须**主动重置**：上一次用规则 1 设进去的值会一直留着，端口一变就会让
		// 走 WinHTTP 的程序（系统更新等）连死端口。
		wh = exec.Command("netsh", "winhttp", "reset", "proxy")
	}
	wh.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = wh.Run()
}

// ClearSystemProxy 关闭系统代理。
func ClearSystemProxy() error {
	if err := regWriteDWORD("ProxyEnable", 0); err != nil {
		if e2 := regCmdSet("ProxyEnable", "0", "REG_DWORD"); e2 != nil {
			return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreSysopsProxyOffFail, "err", err), err)
		}
	}
	// WinHTTP 层异步清理（需管理员；失败静默，与旧实现一致）
	go func() {
		winhttpMu.Lock()
		defer winhttpMu.Unlock()
		wh := exec.Command("netsh", "winhttp", "reset", "proxy")
		wh.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = wh.Run()
	}()
	// 广播代理变更：不通知的话，已运行的应用仍按缓存里的死端口代理发流量 → 全网断网
	notifyProxyChanged()
	return nil
}

// ResetLocalSystemProxy 仅当系统代理指向本机（回环或本机任意网卡 IP，
// 即各类抓包软件设置的本地代理）时才关闭它，避免误清用户正常的公司/VPN 代理。
//
// 用途：程序启动（含崩溃后重启兜底）与无端口信息的清理场景。
// j版起抓包监听可绑定局域网网卡，ProxyServer 可能是 "10.x.x.x:8888"、
// "socks=10.x.x.x:8888" 或按协议拆分的多段写法，识别逻辑见 proxyOnLocalHost。
func ResetLocalSystemProxy() error {
	// 1) WinINET 代理开启且指向本机 → 关闭（ClearSystemProxy 会同时重置 WinHTTP）
	if SystemProxyEnabled() {
		if server, err := queryProxyServer(); err == nil && proxyOnLocalHost(server, 0) {
			// 不是崩溃残留，绝不能清理——否则会把用户正在用的网络掐断。
			if !anyProxyEndpointAlive(proxyEndpoints(server)) {
				return ClearSystemProxy()
			}
		}
	}
	// 2) WinHTTP 可能被单独设置：指向本机且端口已死时同样重置
	cmd := exec.Command("netsh", "winhttp", "show", "proxy")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.Output(); err == nil && proxyOnLocalHost(string(out), 0) &&
		!anyProxyEndpointAlive(proxyEndpoints(string(out))) {
		wh := exec.Command("netsh", "winhttp", "reset", "proxy")
		wh.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = wh.Run()
	}
	return nil
}

// ResetOwnedSystemProxy 仅当系统代理指向「本机指定端口」（本程序抓包端口）时才清理。
// 用于正常退出：既能覆盖局域网 IP / socks= / 多协议拆分等各种写法，
// 见 SPEC/ref §11
// port<=0 时退化为 ResetLocalSystemProxy 的宽松策略。
func ResetOwnedSystemProxy(port int) error {
	return ResetOwnedSystemProxyFor("", port)
}

// ResetOwnedSystemProxyFor 在 ResetOwnedSystemProxy 的基础上，额外把 ownedHost
// （**配置里记录的监听 IP**）也当作「本程序自己的地址」参与匹配。
//
// 为什么必须加这一条（实测缺陷）：
// 原实现只用「当前网卡 IP 集合」判断代理是否指向本机。而本程序允许把监听网卡设成
// 某个局域网 IP（如 192.168.1.100）。一旦该 IP 当前不再是本机网卡地址（换网络、拔网线、
// 虚拟网卡未启用），残留的系统代理就**认不出来、也就清不掉**。
// 后果：系统代理继续指向那个死端口；而界面自己跑在 http://127.0.0.1:9001，
// 勾选「配置回环」时 ProxyOverride 是 `<-loopback>`（回环也走代理），于是界面首屏请求
// 也被导去死端口 → WebView2 直接显示 Chromium 报错页，表现为「一启动就白屏/报错」。
// 传入配置里的 listenIP 就能覆盖这种情况。
//
// 防误清：仍然要求「该端口已无任何监听」才清（见 anyProxyEndpointAlive），
// 所以同端口正在工作的其他代理软件不会被误伤。
func ResetOwnedSystemProxyFor(ownedHost string, port int) error {
	if port <= 0 {
		return ResetLocalSystemProxy()
	}
	cleared, err := ResetOwnedWinINETProxyFor(ownedHost, port)
	if err != nil {
		return err
	}
	if cleared {
		return nil
	}
	winhttpMu.Lock()
	defer winhttpMu.Unlock()
	return ResetOwnedWinHTTPProxyFor(ownedHost, port)
}

// ResetOwnedWinINETProxyFor 只检查/清理 WinINET（注册表）里指向本机该端口的残留。
//
// 从 ResetOwnedSystemProxyFor 拆出来：WinHTTP 那段的
// `netsh winhttp show proxy` 冷调用实测约 1.2s，启动时不能卡在它上面。
// 调用方可以先同步跑这一段（只读注册表，毫秒级），再把 WinHTTP 段丢后台。
//
// 返回 cleared=true 表示 WinINET 侧确实清过（ClearSystemProxy 会顺带重置 WinHTTP，
// 调用方此时不必再跑 WinHTTP 段）。
func ResetOwnedWinINETProxyFor(ownedHost string, port int) (cleared bool, err error) {
	if port <= 0 {
		return false, nil
	}
	hosts := localHostSet()
	addOwnedHost(hosts, ownedHost)

	if SystemProxyEnabled() {
		if server, e := queryProxyServer(); e == nil &&
			proxyOnLocalHostWith(server, port, hosts) {
			// jfix5：仅当端口已无监听（确属本程序崩溃残留）才清理；
			if !anyProxyEndpointAlive(proxyEndpoints(server)) {
				if e := ClearSystemProxy(); e == nil {
					cleared = true
				}
			}
		}
	}
	return cleared, nil
}

// ResetOwnedWinHTTPProxyFor 只检查/清理 WinHTTP 里指向本机该端口的残留。
//
// ⚠ 会起一个 `netsh` 子进程（冷调用可达 1.2s），启动路径上只允许异步调用。
func ResetOwnedWinHTTPProxyFor(ownedHost string, port int) error {
	if port <= 0 {
		return ResetLocalSystemProxy()
	}
	hosts := localHostSet()
	addOwnedHost(hosts, ownedHost)

	// WinHTTP 若仍指向本机该死端口也要重置（ClearSystemProxy 已顺带处理则这里是幂等空跑）
	cmd := exec.Command("netsh", "winhttp", "show", "proxy")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.Output(); err == nil &&
		proxyOnLocalHostWith(string(out), port, hosts) &&
		!anyProxyEndpointAlive(proxyEndpoints(string(out))) {
		wh := exec.Command("netsh", "winhttp", "reset", "proxy")
		wh.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = wh.Run()
	}
	return nil
}

// SystemProxyServer 返回当前 WinINET 里 ProxyServer 的原文（形如
// "socks=10.0.0.88:8888"）；读取失败或未设置时返回空串。只读，无副作用。
func SystemProxyServer() string {
	s, err := queryProxyServer()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

// ClearOwnedSystemProxyExact 是「谁写的谁认领」式的清理：仅当注册表当前值
// 与 expected 完全一致（忽略大小写与首尾空白）时才清空系统代理（WinINET + WinHTTP），
// 返回 (是否真的清了, 错误)。
//
// 为什么不能只靠 anyProxyEndpointAlive 那个「端口上有人监听就不动」的判据（P2-2）：
// 一旦端口被**无关程序**占用（用户自己的另一件工具、上一个没退干净的进程），
// 本程序崩溃留下的残留就会被误判成「代理还活着」，于是永远清不掉 ——
// 注册表 ProxyEnable=1 指向一个实际不是你代理的端口，整机流量跑偏。
//
// 而「注册表里的值 == 本程序上一次写进去的那一串」是比端口探测硬得多的证据：
// 别的程序不可能碰巧写成同一个字符串（连「端口相同、主机不同」都能区分开）。
// 因此这条路径**刻意不看端口存活**：值是我们写的，就该由我们来清。
// 反过来它也绝不会误清用户自己的 Clash / 公司代理 —— 那些值不可能等于我们记录的值。
//
// 依赖前提：单实例保护（A20）保证同一时刻只有一个本程序在持有系统代理，
// 否则「新实例启动清掉旧实例的代理」会变成常态。cmd/core（无窗口内核）不写系统代理，
// 不受影响。
func ClearOwnedSystemProxyExact(expected string) (bool, error) {
	if strings.TrimSpace(expected) == "" {
		return false, nil
	}
	cur, err := queryProxyServer()
	if err != nil {
		return false, err
	}
	if !proxyValueMatches(cur, expected) {
		return false, nil
	}
	if err := ClearSystemProxy(); err != nil {
		return false, err
	}
	return true, nil
}

// SystemProxyPointsTo 报告当前系统代理（WinINET）是否指向给定的本程序监听地址。
//
// 用途：界面「暂停抓包」时据此判断该不该关闭系统代理 —— 只关属于本程序的，
// 绝不能碰用户自己的代理（Clash / 公司代理）。原实现在暂停时无条件调用
// ClearSystemProxy，会连带 `netsh winhttp reset proxy` 把用户的代理也重置掉。
//
// 只读，无任何副作用；注册表读取失败时返回 false（宁可不清理，也不误清）。
func SystemProxyPointsTo(listenIP string, port int) bool {
	if port <= 0 || !SystemProxyEnabled() {
		return false
	}
	server, err := queryProxyServer()
	if err != nil {
		return false
	}
	hosts := localHostSet()
	addOwnedHost(hosts, listenIP)
	return proxyOnLocalHostWith(server, port, hosts)
}

// queryProxyServer 读取 WinINET 的 ProxyServer 值（形如 "127.0.0.1:9000"）。
//
// ：优先直读注册表（微秒级）；读不到再退回老的 reg.exe 路径。
func queryProxyServer() (string, error) {
	if v, err := regReadString("ProxyServer"); err == nil {
		return strings.TrimSpace(v), nil
	}
	cmd := exec.Command("reg", "query",
		`HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		"/v", "ProxyServer")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	// 输出形如：" ProxyServer REG_SZ 127.0.0.1:9000"
	for _, line := range splitLines(string(out)) {
		if contains(line, "REG_SZ") {
			parts := strings.SplitN(line, "REG_SZ", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1]), nil
			}
		}
	}
	return "", nil
}

// SystemProxyEnabled 查询当前系统代理是否开启。
//
// ：同上 —— 直读注册表，失败才退回 reg.exe。
func SystemProxyEnabled() bool {
	if v, err := regReadDWORD("ProxyEnable"); err == nil {
		return v == 1
	}
	cmd := exec.Command("reg", "query",
		`HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		"/v", "ProxyEnable")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return contains(string(out), "0x1")
}

// ResetOwnedWinHTTPProxyAsync 把 WinHTTP 残留清理丢到后台。
//
// 暂停 / 退出路径上不该等它：`netsh winhttp show proxy` 冷启动可达 1.2s。
// 只清理「值指向本程序端口、且端口已死」的残留，失败静默（与 ResetOwnedSystemProxyFor 同口径）。
func ResetOwnedWinHTTPProxyAsync(ownedHost string, port int) {
	go func() {
		winhttpMu.Lock()
		defer winhttpMu.Unlock()
		_ = ResetOwnedWinHTTPProxyFor(ownedHost, port)
	}()
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// ListQingRootCerts 枚举 Windows「本机/当前用户」受信任根证书存储中的所有 qing Root CA，
// 并结合当前生效 CA 指纹自动标记「已过期」和「重装/换机遗留的旧指纹」证书（Stale=true）。
func ListQingRootCerts(currentCertPath string) ([]InstalledRootCert, error) {
	currentFP := ""
	if strings.TrimSpace(currentCertPath) != "" {
		if sha, err := certSHA1(currentCertPath); err == nil {
			currentFP = strings.ToUpper(fmt.Sprintf("%x", sha))
		}
	}
	script := `
$out = @()
foreach ($pair in @(@('machine','Cert:\LocalMachine\Root'), @('user','Cert:\CurrentUser\Root'))) {
  $st = $pair[0]; $p = $pair[1]
  Get-ChildItem $p -ErrorAction SilentlyContinue | Where-Object {
    $_.Subject -like '*qing Root CA*' -or $_.Subject -like '*Qing Root CA*'
  } | ForEach-Object {
    $out += [PSCustomObject]@{
      thumbprint = ($_.Thumbprint -replace '[^0-9A-Fa-f]','').ToUpper()
      subject    = $_.Subject
      notBefore  = $_.NotBefore.ToString('yyyy-MM-dd')
      notAfter   = $_.NotAfter.ToString('yyyy-MM-dd')
      notAfterMs = [int64]([DateTimeOffset]$_.NotAfter).ToUnixTimeMilliseconds()
      store      = $st
    }
  }
}
if ($out.Count -eq 0) { '[]' } else { $out | ConvertTo-Json -Compress }
`
	raw, err := runPowerShell(script)
	if err != nil {
		return nil, err
	}
	txt := strings.TrimSpace(string(raw))
	if txt == "" || txt == "[]" {
		return []InstalledRootCert{}, nil
	}
	type psCertRow struct {
		Thumbprint string `json:"thumbprint"`
		Subject    string `json:"subject"`
		NotBefore  string `json:"notBefore"`
		NotAfter   string `json:"notAfter"`
		NotAfterMs int64  `json:"notAfterMs"`
		Store      string `json:"store"`
	}
	var rows []psCertRow
	if strings.HasPrefix(txt, "{") {
		var single psCertRow
		if err := json.Unmarshal([]byte(txt), &single); err == nil && single.Thumbprint != "" {
			rows = append(rows, single)
		}
	} else {
		_ = json.Unmarshal([]byte(txt), &rows)
	}

	nowMs := time.Now().UnixMilli()
	res := make([]InstalledRootCert, 0, len(rows))
	for _, r := range rows {
		fp := strings.ToUpper(strings.TrimSpace(r.Thumbprint))
		if fp == "" {
			continue
		}
		expired := r.NotAfterMs > 0 && nowMs > r.NotAfterMs
		isCur := currentFP != "" && strings.EqualFold(fp, currentFP)
		res = append(res, InstalledRootCert{
			Thumbprint: fp,
			Subject:    r.Subject,
			NotBefore:  r.NotBefore,
			NotAfter:   r.NotAfter,
			Store:      r.Store,
			Expired:    expired,
			IsCurrent:  isCur,
			Stale:      expired || !isCur,
		})
	}
	return res, nil
}

// DeleteRootCerts 从 Windows 受信任根存储中删除指定 SHA-1 指纹的旧/过期证书。
func DeleteRootCerts(thumbprints []string) (int, error) {
	removed := 0
	var errs []string
	for _, raw := range thumbprints {
		fp := strings.ToUpper(strings.TrimSpace(raw))
		if len(fp) != 40 || !isHex(fp) {
			continue
		}
		deletedOne := false
		// 先清当前用户存储，再尝试本机存储（若无管理员权限则不阻断用户存储清理）
		if err := runCertutil("-delstore", "-user", "Root", fp); err == nil {
			deletedOne = true
		}
		if err := runCertutil("-delstore", "Root", fp); err == nil {
			deletedOne = true
		} else if !deletedOne {
			errs = append(errs, err.Error())
		}
		if deletedOne {
			removed++
		}
	}
	if removed == 0 && len(errs) > 0 {
		return 0, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return removed, nil
}
