package sysops

import (
	"bytes"
	"crypto/sha1"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"strings"
	"time"
)

type networkService struct {
	name     string
	device   string
	disabled bool
}

type darwinProxyState struct {
	kind    string // web / secureweb / socks
	enabled bool
	server  string
	port    string
}

// parseNetworkServiceOrder 解析 `networksetup -listnetworkserviceorder` 输出，
// 识别 `*` 前缀的禁用服务并提取对应的硬件端口设备名。
func parseNetworkServiceOrder(out string) []networkService {
	var list []networkService
	var curName string
	var curDisabled bool
	for _, raw := range strings.Split(out, "\n") {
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
			if curName != "" {
				list = append(list, networkService{
					name:     curName,
					device:   device,
					disabled: curDisabled,
				})
			}
			curName = ""
			curDisabled = false
			continue
		}
		if strings.HasPrefix(line, "(") {
			if i := strings.Index(line, ") "); i >= 0 {
				name := strings.TrimSpace(line[i+2:])
				disabled := false
				if strings.HasPrefix(name, "*") {
					disabled = true
					name = strings.TrimSpace(strings.TrimPrefix(name, "*"))
				}
				curName = name
				curDisabled = disabled
			}
		}
	}
	return list
}

// pickActiveNetworkService 从已启用的网络服务中选出优先服务：
// 默认路由设备 > Wi-Fi/en0 > Ethernet > 首个启用服务。
func pickActiveNetworkService(services []networkService, defaultDev string) string {
	var enabled []networkService
	for _, s := range services {
		if !s.disabled && s.name != "" {
			enabled = append(enabled, s)
		}
	}
	if defaultDev != "" {
		for _, s := range enabled {
			if s.device == defaultDev {
				return s.name
			}
		}
	}
	for _, s := range enabled {
		if s.name == "Wi-Fi" || s.device == "en0" {
			return s.name
		}
	}
	for _, s := range enabled {
		if strings.Contains(s.name, "Ethernet") {
			return s.name
		}
	}
	if len(enabled) > 0 {
		return enabled[0].name
	}
	return ""
}

// formatDarwinProxyServer 将 macOS 三项代理状态格式化为与 ProxyServerValue 对齐的文本：
// web/secureweb 启用返回 host:port；socks 启用返回 "socks=host:port"。
func formatDarwinProxyServer(states []darwinProxyState) string {
	for _, want := range []string{"web", "secureweb"} {
		for _, st := range states {
			if st.kind == want && st.enabled && st.server != "" && st.port != "" {
				return net.JoinHostPort(st.server, st.port)
			}
		}
	}
	for _, st := range states {
		if st.kind == "socks" && st.enabled && st.server != "" && st.port != "" {
			return "socks=" + net.JoinHostPort(st.server, st.port)
		}
	}
	return ""
}

// parseSecurityCertDump 解析 `security find-certificate -a -Z -p` 输出，
// 筛选出 qing 相关根证书并标记过期与当前指纹匹配状态。
func parseSecurityCertDump(out []byte, currentSHA1 string, store string) []InstalledRootCert {
	var certs []InstalledRootCert
	seen := make(map[string]bool)
	curFP := strings.ToUpper(strings.TrimSpace(currentSHA1))
	now := time.Now()

	rest := out
	for len(rest) > 0 {
		blk, next := pem.Decode(rest)
		if blk == nil {
			break
		}
		rest = next
		if blk.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(blk.Bytes)
		if err != nil {
			continue
		}
		if !isQingRootCert(cert) {
			continue
		}
		fp := fmt.Sprintf("%X", sha1.Sum(cert.Raw))
		if seen[fp] {
			continue
		}
		seen[fp] = true

		subj := strings.TrimSpace(cert.Subject.CommonName)
		if subj == "" {
			subj = cert.Subject.String()
		}
		expired := now.After(cert.NotAfter)
		isCurrent := curFP != "" && strings.EqualFold(fp, curFP)
		certs = append(certs, InstalledRootCert{
			Thumbprint: fp,
			Subject:    subj,
			NotBefore:  cert.NotBefore.Local().Format("2006-01-02"),
			NotAfter:   cert.NotAfter.Local().Format("2006-01-02"),
			Store:      store,
			Expired:    expired,
			IsCurrent:  isCurrent,
			Stale:      expired || (curFP != "" && !isCurrent),
		})
	}
	return certs
}

func isQingRootCert(cert *x509.Certificate) bool {
	if cert == nil {
		return false
	}
	if strings.Contains(strings.ToLower(cert.Subject.CommonName), "qing") {
		return true
	}
	for _, org := range cert.Subject.Organization {
		if strings.Contains(strings.ToLower(org), "qing") {
			return true
		}
	}
	return false
}

func isValidSHA1Hex(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func parseSecuritySHA1Set(out []byte) map[string]bool {
	res := make(map[string]bool)
	for _, raw := range bytes.Split(out, []byte{'\n'}) {
		line := strings.TrimSpace(string(raw))
		if strings.HasPrefix(line, "SHA-1 hash:") {
			fp := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(line, "SHA-1 hash:")))
			if isValidSHA1Hex(fp) {
				res[fp] = true
			}
		}
	}
	return res
}
