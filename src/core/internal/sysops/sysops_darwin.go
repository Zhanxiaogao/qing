//go:build darwin

// Package sysops 在 macOS 上的实现。
//
// 设计口径与 Windows 版保持一致：
// - 只改「当前活跃网络服务」的代理，不遍历所有未启用服务；
// - 记住本进程配置过的网络服务，切换网卡/VPN 后退出或停抓时同步清理旧服务；
// - 退出时只还原「自己写进去的那一份」（ownership 判据）；
// - 证书默认安装到用户级 login keychain（免提权），检测/列表/清理同时覆盖 login 与 System。
package sysops

import (
	"context"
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

	"qing/core/internal/i18n"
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

var (
	managedSvcMu sync.Mutex
	managedSvcs  = map[string]struct{}{}
)

func recordManagedService(svc string) {
	if svc == "" {
		return
	}
	managedSvcMu.Lock()
	managedSvcs[svc] = struct{}{}
	managedSvcMu.Unlock()
}

func targetServices(active string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(active)
	managedSvcMu.Lock()
	for s := range managedSvcs {
		add(s)
	}
	managedSvcMu.Unlock()
	return out
}

// SetSystemProxyEx 设置当前活跃网络服务的系统代理。
func SetSystemProxyEx(opts ProxyOptions) error {
	svc, err := activeService()
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(opts.Server)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreSysopsBadProxyAddr, "addr", opts.Server, "err", err), err)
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
	recordManagedService(svc)
	// Loopback=true ⇒ 回环也走代理 ⇒ bypass 列表里不能出现 localhost/127.0.0.1/::1。
	bypass := []string{"*.local", "169.254/16"}
	if !opts.Loopback {
		bypass = append(bypass, "localhost", "127.0.0.1", "::1")
	}
	setBypassDomains(svc, bypass)
	proxyInvalidate()
	return nil
}

// ClearSystemProxy 无条件关闭当前活跃服务及本进程曾写过的所有服务的三种代理。
func ClearSystemProxy() error {
	svc, err := activeService()
	targets := targetServices(svc)
	if err != nil && len(targets) == 0 {
		return err
	}
	for _, s := range targets {
		for _, kind := range []string{"web", "secureweb", "socks"} {
			disableProxyKind(kind, s)
		}
	}
	proxyInvalidate()
	return nil
}

// ResetLocalSystemProxy 只在「代理指向本机且端口已死」时关闭。
func ResetLocalSystemProxy() error {
	svc, states, err := proxySnapshot()
	if err != nil {
		return err
	}
	hosts := localHostSet()
	cleared := false
	for _, s := range targetServices(svc) {
		stList := states
		if s != svc {
			var rerr error
			stList, rerr = readProxyStates(s)
			if rerr != nil {
				continue
			}
		}
		for _, st := range stList {
			if !st.enabled {
				continue
			}
			if _, ok := hosts[strings.ToLower(strings.Trim(st.server, "[]"))]; !ok {
				continue
			}
			if !proxyEndpointAlive(net.JoinHostPort(st.server, st.port)) {
				disableProxyKind(st.kind, s)
				cleared = true
			}
		}
	}
	if cleared {
		proxyInvalidate()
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
	_, err := ResetOwnedWinINETProxyFor(ownedHost, port)
	return err
}

// ResetOwnedWinINETProxyFor 还原指向本机指定端口的残留代理，返回是否清理了至少一项。
func ResetOwnedWinINETProxyFor(ownedHost string, port int) (bool, error) {
	if port <= 0 {
		return false, nil
	}
	svc, states, err := proxySnapshot()
	if err != nil {
		return false, err
	}
	hosts := localHostSet()
	addOwnedHost(hosts, ownedHost)
	cleared := false
	for _, s := range targetServices(svc) {
		stList := states
		if s != svc {
			var rerr error
			stList, rerr = readProxyStates(s)
			if rerr != nil {
				continue
			}
		}
		for _, st := range stList {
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
			disableProxyKind(st.kind, s)
			cleared = true
		}
	}
	if cleared {
		proxyInvalidate()
	}
	return cleared, nil
}

// ResetOwnedWinHTTPProxyFor macOS 没有 WinHTTP 这一层，保留签名。
func ResetOwnedWinHTTPProxyFor(string, int) error { return nil }

// ResetOwnedWinHTTPProxyAsync macOS 没有 WinHTTP 这一层，保留签名。
func ResetOwnedWinHTTPProxyAsync(string, int) {}

// SystemProxyServer 返回当前生效的代理地址（HTTP 返回 host:port，SOCKS5 返回 socks=host:port）；未开启返回空串。
func SystemProxyServer() string {
	_, states, err := proxySnapshot()
	if err != nil {
		return ""
	}
	return formatDarwinProxyServer(states)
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
func ClearOwnedSystemProxyExact(expected string) (bool, error) {
	want := proxyEndpoints(expected)
	if len(want) == 0 {
		return false, nil
	}
	svc, states, err := proxySnapshot()
	if err != nil {
		return false, err
	}
	anyCleared := false
	for _, s := range targetServices(svc) {
		stList := states
		if s != svc {
			var rerr error
			stList, rerr = readProxyStates(s)
			if rerr != nil {
				continue
			}
		}
		enabled := 0
		owned := true
		for _, st := range stList {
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
				owned = false
				break
			}
		}
		if enabled > 0 && owned {
			for _, kind := range []string{"web", "secureweb", "socks"} {
				disableProxyKind(kind, s)
			}
			anyCleared = true
		}
	}
	if anyCleared {
		proxyInvalidate()
	}
	return anyCleared, nil
}

// ---- 证书：用户级 login keychain（免 sudo）+ System keychain 检测与 SHA-1 精准清理 ----

const (
	systemKeychainPath    = "/Library/Keychains/System.keychain"
	cmdTimeoutFast        = 5 * time.Second
	cmdTimeoutInteractive = 60 * time.Second
)

func runCmdOutput(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out, fmt.Errorf("%s 超时(%s): %w", name, timeout, ctx.Err())
	}
	return out, err
}

func runCmdCombined(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out, fmt.Errorf("%s 超时(%s): %w", name, timeout, ctx.Err())
	}
	return out, err
}

func runCmdStatus(timeout time.Duration, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	err := exec.CommandContext(ctx, name, args...).Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s 超时(%s): %w", name, timeout, ctx.Err())
	}
	return err
}

// InstallCert 把 CA 装进当前用户的 login keychain 并标记为受信任根。
func InstallCert(certPath string) error {
	kc, err := loginKeychain()
	if err != nil {
		return err
	}
	fpBytes, err := certSHA1(certPath)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreSysopsReadCertFail, "err", err), err)
	}
	fpHex := fmt.Sprintf("%X", fpBytes)

	out, err := runCmdCombined(cmdTimeoutInteractive,
		"security", "add-trusted-cert",
		"-r", "trustRoot",
		"-p", "ssl",
		"-k", kc,
		certPath,
	)
	if err != nil {
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsSecAddFail, "err", err, "out", strings.TrimSpace(string(out))))
	}
	if !certSHA1InKeychain(fpHex, kc) {
		return errors.New(i18n.TActive(i18n.KeyCoreSysopsKeychainVerifyFail))
	}
	return nil
}

// UninstallCert 按 SHA-1 指纹从用户/系统钥匙串移除证书（连带信任设置）。
func UninstallCert(certPath string) error {
	kc, _ := loginKeychain()
	var firstErr error
	if fpBytes, err := certSHA1(certPath); err == nil {
		fpHex := fmt.Sprintf("%X", fpBytes)
		if kc != "" && certSHA1InKeychain(fpHex, kc) {
			out, e := runCmdCombined(cmdTimeoutInteractive, "security", "delete-certificate", "-Z", fpHex, kc)
			if e == nil {
				return nil
			}
			firstErr = fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsSecDelFail, "err", e, "out", strings.TrimSpace(string(out))))
		}
		if certSHA1InKeychain(fpHex, systemKeychainPath) {
			out, e := runCmdCombined(cmdTimeoutInteractive, "security", "delete-certificate", "-Z", fpHex, systemKeychainPath)
			if e == nil {
				return nil
			}
			if firstErr == nil {
				firstErr = fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsSysKeychainAdmin, "out", strings.TrimSpace(string(out))))
			}
		}
	}
	out, e := runCmdCombined(cmdTimeoutInteractive, "security", "remove-trusted-cert", certPath)
	if e != nil {
		if firstErr != nil {
			return firstErr
		}
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsSecRmTrustFail, "err", e, "out", strings.TrimSpace(string(out))))
	}
	return nil
}

// CheckCertInstalled 检测当前用户/系统钥匙串中是否已安装并信任当前根 CA 证书（SHA-1 指纹精确匹配）。
func CheckCertInstalled(certPath string) CertTrustStatus {
	fpBytes, err := certSHA1(certPath)
	if err != nil {
		return CertTrustStatus{Installed: false, Verified: false, Error: err.Error()}
	}
	fpHex := fmt.Sprintf("%X", fpBytes)
	verr := runCmdStatus(cmdTimeoutFast, "security", "verify-cert", "-c", certPath, "-p", "ssl")
	if errors.Is(verr, context.DeadlineExceeded) {
		return CertTrustStatus{Installed: false, Verified: false, Error: verr.Error()}
	}
	verified := verr == nil

	if kc, err := loginKeychain(); err == nil && kc != "" && certSHA1InKeychain(fpHex, kc) {
		if verified {
			return CertTrustStatus{Installed: true, Verified: true, Store: "login"}
		}
	}
	if certSHA1InKeychain(fpHex, systemKeychainPath) && verified {
		return CertTrustStatus{Installed: true, Verified: true, Store: "system"}
	}
	if verified {
		return CertTrustStatus{Installed: true, Verified: true, Store: "keychain"}
	}
	return CertTrustStatus{Installed: false, Verified: true}
}

// ListQingRootCerts 扫描 login 与 System 钥匙串中所有 qing 根证书，标记过期与旧版遗留状态。
func ListQingRootCerts(currentCertPath string) ([]InstalledRootCert, error) {
	curFP := ""
	if currentCertPath != "" {
		if fp, err := certSHA1(currentCertPath); err == nil {
			curFP = fmt.Sprintf("%X", fp)
		}
	}
	seen := make(map[string]bool)
	var all []InstalledRootCert

	scan := func(kc, store string) {
		if kc == "" {
			return
		}
		out, err := runCmdOutput(cmdTimeoutFast, "security", "find-certificate", "-a", "-Z", "-p", kc)
		if err != nil && len(out) == 0 {
			return
		}
		for _, c := range parseSecurityCertDump(out, curFP, store) {
			if seen[c.Thumbprint] {
				continue
			}
			seen[c.Thumbprint] = true
			all = append(all, c)
		}
	}
	if kc, err := loginKeychain(); err == nil {
		scan(kc, "login")
	}
	scan(systemKeychainPath, "system")
	return all, nil
}

// DeleteRootCerts 按 SHA-1 指纹批量清理过期或旧版 qing 根证书。
func DeleteRootCerts(thumbprints []string) (int, error) {
	kc, _ := loginKeychain()
	removed := 0
	var errs []string
	for _, raw := range thumbprints {
		fp := strings.ToUpper(strings.TrimSpace(raw))
		if !isValidSHA1Hex(fp) {
			continue
		}
		deleted := false
		if kc != "" && certSHA1InKeychain(fp, kc) {
			out, err := runCmdCombined(cmdTimeoutInteractive, "security", "delete-certificate", "-Z", fp, kc)
			if err == nil {
				removed++
				deleted = true
			} else {
				errs = append(errs, fmt.Sprintf("%s(login): %s", fp[:8], strings.TrimSpace(string(out))))
			}
		}
		if !deleted && certSHA1InKeychain(fp, systemKeychainPath) {
			out, err := runCmdCombined(cmdTimeoutInteractive, "security", "delete-certificate", "-Z", fp, systemKeychainPath)
			if err == nil {
				removed++
			} else {
				errs = append(errs, i18n.TActive(i18n.KeyCoreSysopsSysKeychainManual, "fp", fp[:8], "out", strings.TrimSpace(string(out))))
			}
		}
	}
	if len(errs) > 0 {
		return removed, errors.New(strings.Join(errs, "; "))
	}
	return removed, nil
}

// ---- 内部实现 ----

const proxyStateTTL = 500 * time.Millisecond

var (
	stateMu   sync.Mutex
	stateAt   time.Time
	stateSvc  string
	stateList []darwinProxyState
)

func proxySnapshot() (string, []darwinProxyState, error) {
	stateMu.Lock()
	defer stateMu.Unlock()
	if stateList != nil && time.Since(stateAt) < proxyStateTTL {
		return stateSvc, stateList, nil
	}
	svc, err := activeService()
	if err != nil {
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

func activeService() (string, error) {
	dev := defaultRouteDevice()
	out, err := runCmdOutput(cmdTimeoutFast, "networksetup", "-listnetworkserviceorder")
	if err != nil {
		return "", fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreSysopsNetsetupUnavail, "err", err), err)
	}
	services := parseNetworkServiceOrder(string(out))
	if svc := pickActiveNetworkService(services, dev); svc != "" {
		return svc, nil
	}
	return "", errors.New(i18n.TActive(i18n.KeyCoreSysopsNoNetSvc))
}

func defaultRouteDevice() string {
	out, err := runCmdOutput(cmdTimeoutFast, "route", "-n", "get", "default")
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
	if out, err := runCmdCombined(cmdTimeoutFast, "networksetup", setFlag, svc, host, port); err != nil {
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsNetsetupSetFail, "flag", setFlag, "svc", svc, "err", err, "out", strings.TrimSpace(string(out))))
	}
	if out, err := runCmdCombined(cmdTimeoutFast, "networksetup", stateFlag, svc, "on"); err != nil {
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsNetsetupOnFail, "flag", stateFlag, "svc", svc, "err", err, "out", strings.TrimSpace(string(out))))
	}
	return nil
}

func disableProxyKind(kind, svc string) {
	_, stateFlag, err := proxyFlags(kind)
	if err != nil {
		return
	}
	_ = runCmdStatus(cmdTimeoutFast, "networksetup", stateFlag, svc, "off")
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
	return "", "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsUnknownProxyKind, "kind", kind))
}

func setBypassDomains(svc string, domains []string) {
	args := append([]string{"-setproxybypassdomains", svc}, domains...)
	_ = runCmdStatus(cmdTimeoutFast, "networksetup", args...)
}

func readProxyStates(svc string) ([]darwinProxyState, error) {
	kinds := []string{"web", "secureweb", "socks"}
	states := make([]darwinProxyState, 0, len(kinds))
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

func readProxyState(kind, svc string) (darwinProxyState, error) {
	st := darwinProxyState{kind: kind}
	var flag string
	switch kind {
	case "web":
		flag = "-getwebproxy"
	case "secureweb":
		flag = "-getsecurewebproxy"
	case "socks":
		flag = "-getsocksfirewallproxy"
	default:
		return st, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreSysopsUnknownProxyKind, "kind", kind))
	}
	out, err := runCmdOutput(cmdTimeoutFast, "networksetup", flag, svc)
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

func certSHA1InKeychain(fpHex, keychain string) bool {
	if fpHex == "" || keychain == "" {
		return false
	}
	out, err := runCmdOutput(cmdTimeoutFast, "security", "find-certificate", "-a", "-Z", keychain)
	if err != nil {
		return false
	}
	return parseSecuritySHA1Set(out)[strings.ToUpper(fpHex)]
}
