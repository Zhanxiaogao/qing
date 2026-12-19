package sysops

// 跨平台判据：
// Windows 的 ProxyServer 是文本（"socks=host:port" / "http=...;https=..."），
// macOS 的 networksetup 是分协议的 host/port 对，但「当前代理是否指向本机某端口」
// 的判定逻辑完全一致，因此放在公共文件里，两平台共用一套语义。

import (
	"crypto/sha1"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// CertTrustStatus 描述本机受信任根存储中根 CA 证书的安装与信任状态。
type CertTrustStatus struct {
	Installed bool   `json:"installed"`
	Verified  bool   `json:"verified"`
	Store     string `json:"store,omitempty"` // "machine" | "user" | "keychain" | ""
	Error     string `json:"error,omitempty"`
}

// InstalledRootCert 描述系统受信任根存储中发现的 qing 相关根证书（用于自动识别过期与重装遗留旧证书）。
type InstalledRootCert struct {
	Thumbprint string `json:"thumbprint"`
	Subject    string `json:"subject"`
	NotBefore  string `json:"notBefore"`
	NotAfter   string `json:"notAfter"`
	Store      string `json:"store"` // "machine" | "user" | "keychain"
	Expired    bool   `json:"expired"`
	IsCurrent  bool   `json:"isCurrent"`
	Stale      bool   `json:"stale"` // 已过期或指纹与当前生效 CA 不一致
}

// certSHA1 读取 PEM 或 DER 格式证书文件并计算其 SHA-1 指纹（20 字节）。
func certSHA1(certPath string) ([20]byte, error) {
	var zero [20]byte
	raw, err := os.ReadFile(certPath)
	if err != nil {
		return zero, err
	}
	der := raw
	if block, _ := pem.Decode(raw); block != nil {
		der = block.Bytes
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return zero, err
	}
	if len(cert.Raw) == 0 {
		return zero, errors.New("empty certificate")
	}
	return sha1.Sum(cert.Raw), nil
}

// proxyValueMatches 判断注册表当前值是不是「我们写进去的那一串」。
//
// 抽成纯函数是为了能被测试覆盖：真正的判据（忽略大小写与首尾空白后是否完全相等）
// 必须在单测里钉死，而 ClearOwnedSystemProxyExact 那一层会真的去动注册表，
// 不适合在测试里反复跑（详见本文件测试的说明）。
func proxyValueMatches(cur, expected string) bool {
	want := strings.TrimSpace(expected)
	if want == "" {
		return false // 没有期望值 → 永不算"是我们写的"，绝不给误清留口子
	}
	return strings.EqualFold(strings.TrimSpace(cur), want)
}

// addOwnedHost 把「配置里记录的监听 IP」并入本机主机集合。
// 通配监听（空 / 0.0.0.0 / ::）不额外添加 —— localHostSet 已覆盖这几种写法。
func addOwnedHost(hosts map[string]struct{}, host string) {
	h := strings.ToLower(strings.TrimSpace(host))
	h = strings.Trim(h, "[]")
	if h == "" || h == "0.0.0.0" || h == "::" {
		return
	}
	hosts[h] = struct{}{}
}

// localHostSet 返回本机主机名集合：回环、全网卡监听地址、全部网卡 IP。
func localHostSet() map[string]struct{} {
	m := map[string]struct{}{
		"127.0.0.1": {}, "localhost": {}, "::1": {}, "[::1]": {},
		// 0.0.0.0 / :: 全网卡监听时，ProxyServer 可能直接写成 0.0.0.0:port；
		// 对本机客户端而言等价于连本机，清理时按本机处理。
		"0.0.0.0": {}, "::": {}, "[::]": {},
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			if v4 := ipnet.IP.To4(); v4 != nil {
				m[strings.ToLower(v4.String())] = struct{}{}
			} else {
				m[strings.ToLower(ipnet.IP.String())] = struct{}{}
			}
		}
	}
	return m
}

// ProxyEndpoints 导出 proxyEndpoints 供跨包比较代理 endpoint 集合。
func ProxyEndpoints(server string) []string {
	return proxyEndpoints(server)
}

// proxyEndpoints 解析 WinINET ProxyServer 中出现的全部 host:port，兼容：
// - "10.0.0.88:8888"
// - "socks=10.0.0.88:8888"
// - "http=http://10.0.0.88:8888;https=http://10.0.0.88:8888"
func proxyEndpoints(server string) []string {
	var eps []string
	for _, seg := range strings.FieldsFunc(server, func(r rune) bool {
		return r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n'
	}) {
		s := strings.TrimSpace(seg)
		if s == "" {
			continue
		}
		// 去掉 "http=" / "https=" / "socks=" 等协议前缀
		if i := strings.Index(s, "="); i >= 0 {
			s = strings.TrimSpace(s[i+1:])
		}
		for _, scheme := range []string{"https://", "http://", "socks5://", "socks://"} {
			s = strings.TrimPrefix(s, scheme)
		}
		if s != "" {
			eps = append(eps, s)
		}
	}
	return eps
}

// proxyOnLocalHost 判断代理串是否指向本机；port>0 时任一端口匹配即成立。
func proxyOnLocalHost(server string, port int) bool {
	return proxyOnLocalHostWith(server, port, localHostSet())
}

// proxyOnLocalHostWith 注入主机集合，便于单元测试。
func proxyOnLocalHostWith(server string, port int, hosts map[string]struct{}) bool {
	wantPort := ""
	if port > 0 {
		wantPort = strconv.Itoa(port)
	}
	for _, ep := range proxyEndpoints(server) {
		host, p, err := net.SplitHostPort(ep)
		if err != nil {
			host, p = ep, "" // 无端口（极少见）
		}
		if wantPort != "" && p != wantPort {
			continue
		}
		host = strings.ToLower(strings.Trim(host, "[]"))
		if _, ok := hosts[host]; ok {
			return true
		}
	}
	return false
}

// proxyEndpointAlive 探测某 host:port 上是否有活跃 TCP 监听（代理服务是否存活）。
// 无论 ProxyServer 写成回环、0.0.0.0 还是本机网卡 IP，监听 0.0.0.0 的代理
// 都能从回环拨通，因此始终先探 127.0.0.1:port，必要时再探原写法中的网卡地址。
func proxyEndpointAlive(ep string) bool {
	host, port, err := net.SplitHostPort(ep)
	if err != nil || port == "" {
		return false
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	candidates := []string{net.JoinHostPort("127.0.0.1", port)}
	switch host {
	case "", "127.0.0.1", "localhost", "::1", "0.0.0.0", "::":
		// 回环/通配写法：只探回环
	default:
		candidates = append(candidates, net.JoinHostPort(host, port))
	}
	for _, addr := range candidates {
		conn, dialErr := net.DialTimeout("tcp", addr, 500*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			return true
		}
	}
	return false
}

// anyProxyEndpointAlive 任一端点存活，即视为代理服务正在工作（非残留）。
func anyProxyEndpointAlive(eps []string) bool {
	for _, ep := range eps {
		if proxyEndpointAlive(ep) {
			return true
		}
	}
	return false
}
