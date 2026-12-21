package tun

// Windows Wintun TUN 透明抓包配置、局部补丁合并、状态、进程过滤与内嵌 wintun.dll 释放校验。

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// ErrElevationCancelled 表示用户在 UAC 弹窗中点击了取消。
var ErrElevationCancelled = errors.New("elevation cancelled")

// DefaultBypassCIDRs 返回默认豁免直连的私网与链路本地网段，避免接管局域网访问与本机互联。
func DefaultBypassCIDRs() []string {
	return []string{
		"10.0.0.0/8",
		"172.16.0.0/12",
		"192.168.0.0/16",
		"169.254.0.0/16",
		"fc00::/7",
		"fe80::/10",
	}
}

// Config 描述桌面端 TUN 透明抓包配置。
type Config struct {
	Enabled          bool     `json:"enabled"`
	InterfaceName    string   `json:"interfaceName"`
	IPv4             string   `json:"ipv4"`
	PrefixLen        int      `json:"prefixLen"`
	IPv6Enabled      bool     `json:"ipv6Enabled"`
	IPv6             string   `json:"ipv6"`
	IPv6PrefixLen    int      `json:"ipv6PrefixLen"`
	MTU              uint32   `json:"mtu"`
	DNSUpstream      string   `json:"dnsUpstream"`
	IncludeProcesses []string `json:"includeProcesses,omitempty"` // 非空时仅抓取名单内进程
	ExcludeProcesses []string `json:"excludeProcesses,omitempty"` // 豁免进程（始终隐式豁免 qing.exe）
	BypassCIDRs      []string `json:"bypassCidrs,omitempty"`      // 命中后跳过 MITM 直连物理出口
}

// ConfigPatch 用于 POST /api/tun/config 的字段级局部更新，避免保存部分表单项时静默重置其它字段。
type ConfigPatch struct {
	Enabled          *bool     `json:"enabled,omitempty"`
	InterfaceName    *string   `json:"interfaceName,omitempty"`
	IPv4             *string   `json:"ipv4,omitempty"`
	PrefixLen        *int      `json:"prefixLen,omitempty"`
	IPv6Enabled      *bool     `json:"ipv6Enabled,omitempty"`
	IPv6             *string   `json:"ipv6,omitempty"`
	IPv6PrefixLen    *int      `json:"ipv6PrefixLen,omitempty"`
	MTU              *uint32   `json:"mtu,omitempty"`
	DNSUpstream      *string   `json:"dnsUpstream,omitempty"`
	IncludeProcesses *[]string `json:"includeProcesses,omitempty"`
	ExcludeProcesses *[]string `json:"excludeProcesses,omitempty"`
	BypassCIDRs      *[]string `json:"bypassCidrs,omitempty"`
}

// DefaultConfig 返回安全的默认 TUN 配置（IPv4 使用 RFC 2544 基准段 198.18.0.0/16，IPv6 使用 ULA 段）。
func DefaultConfig() Config {
	return Config{
		Enabled:       false,
		InterfaceName: "QingTUN",
		IPv4:          "198.18.0.1",
		PrefixLen:     16,
		IPv6Enabled:   true,
		IPv6:          "fd18:7169:6e67::1",
		IPv6PrefixLen: 64,
		MTU:           1500,
		DNSUpstream:   "",
		BypassCIDRs:   DefaultBypassCIDRs(),
	}
}

// ApplyPatch 将局部补丁合并到当前配置并归一化，未提供的字段保持原值。
func (c Config) ApplyPatch(p ConfigPatch) Config {
	out := c.normalized()
	if p.Enabled != nil {
		out.Enabled = *p.Enabled
	}
	if p.InterfaceName != nil {
		out.InterfaceName = *p.InterfaceName
	}
	if p.IPv4 != nil {
		out.IPv4 = *p.IPv4
	}
	if p.PrefixLen != nil {
		out.PrefixLen = *p.PrefixLen
	}
	if p.IPv6Enabled != nil {
		out.IPv6Enabled = *p.IPv6Enabled
	}
	if p.IPv6 != nil {
		out.IPv6 = *p.IPv6
	}
	if p.IPv6PrefixLen != nil {
		out.IPv6PrefixLen = *p.IPv6PrefixLen
	}
	if p.MTU != nil {
		out.MTU = *p.MTU
	}
	if p.DNSUpstream != nil {
		out.DNSUpstream = strings.TrimSpace(*p.DNSUpstream)
	}
	if p.IncludeProcesses != nil {
		out.IncludeProcesses = cleanList(*p.IncludeProcesses)
	}
	if p.ExcludeProcesses != nil {
		out.ExcludeProcesses = cleanList(*p.ExcludeProcesses)
	}
	if p.BypassCIDRs != nil {
		out.BypassCIDRs = cleanCIDRList(*p.BypassCIDRs)
	}
	return out.normalizedPreserveExplicit()
}

// normalized 用于全量构造/加载时的归一化；当 BypassCIDRs 为 nil（旧配置未含该字段）时补默认私网豁免。
func (c Config) normalized() Config {
	out := c.normalizedPreserveExplicit()
	if c.BypassCIDRs == nil {
		out.BypassCIDRs = DefaultBypassCIDRs()
	}
	return out
}

func (c Config) normalizedPreserveExplicit() Config {
	d := DefaultConfig()
	if strings.TrimSpace(c.InterfaceName) != "" {
		d.InterfaceName = strings.TrimSpace(c.InterfaceName)
	}
	if ip := net.ParseIP(strings.TrimSpace(c.IPv4)); ip != nil && ip.To4() != nil {
		d.IPv4 = ip.To4().String()
	}
	if c.PrefixLen >= 8 && c.PrefixLen <= 30 {
		d.PrefixLen = c.PrefixLen
	}
	d.IPv6Enabled = c.IPv6Enabled
	if ip := net.ParseIP(strings.TrimSpace(c.IPv6)); ip != nil && ip.To4() == nil {
		d.IPv6 = ip.String()
	}
	if c.IPv6PrefixLen >= 16 && c.IPv6PrefixLen <= 126 {
		d.IPv6PrefixLen = c.IPv6PrefixLen
	}
	if c.MTU >= 1280 && c.MTU <= 9000 {
		d.MTU = c.MTU
	}
	d.DNSUpstream = strings.TrimSpace(c.DNSUpstream)
	d.Enabled = c.Enabled
	d.IncludeProcesses = cleanList(c.IncludeProcesses)
	d.ExcludeProcesses = cleanList(c.ExcludeProcesses)
	if c.BypassCIDRs != nil {
		d.BypassCIDRs = cleanCIDRList(c.BypassCIDRs)
	} else {
		d.BypassCIDRs = nil
	}
	return d
}

// Status 是返回给 UI 与诊断接口的只读运行状态。
type Status struct {
	Supported         bool   `json:"supported"`
	Running           bool   `json:"running"`
	Admin             bool   `json:"admin"`
	HelperActive      bool   `json:"helperActive"`
	ElevationMode     string `json:"elevationMode,omitempty"` // "direct" | "helper" | "uac_on_demand"
	WintunFound       bool   `json:"wintunFound"`
	WintunEmbedded    bool   `json:"wintunEmbedded"`
	WintunPath        string `json:"wintunPath,omitempty"`
	InterfaceName     string `json:"interfaceName"`
	OutboundIface     string `json:"outboundIface,omitempty"`
	OutboundIndex     uint32 `json:"outboundIndex,omitempty"`
	OutboundIPv6Index uint32 `json:"outboundIpv6Index,omitempty"`
	ActiveConns       int64  `json:"activeConns"`
	TotalConns        int64  `json:"totalConns"`
	StaleRoutes       bool   `json:"staleRoutes"`
	RouteWarning      string `json:"routeWarning,omitempty"`
	Error             string `json:"error,omitempty"`
}

// ShouldBypassProcess 判断某个发起进程是否应跳过 TUN 抓包（直连放行）。
// 始终豁免 qing 自身进程，防止自环。
func (c Config) ShouldBypassProcess(proc string) bool {
	p := strings.ToLower(strings.TrimSpace(proc))
	if p == "" {
		// 查不到进程名时：若配置了白名单则默认放行，否则抓取
		return len(c.IncludeProcesses) > 0
	}
	base := strings.TrimSuffix(filepath.Base(p), ".exe")
	if base == "qing" || base == "qing-core" || base == "qing-tun-helper" {
		return true
	}
	for _, ex := range c.ExcludeProcesses {
		eb := strings.TrimSuffix(strings.ToLower(filepath.Base(ex)), ".exe")
		if eb != "" && (base == eb || strings.EqualFold(p, ex)) {
			return true
		}
	}
	if len(c.IncludeProcesses) > 0 {
		for _, inc := range c.IncludeProcesses {
			ib := strings.TrimSuffix(strings.ToLower(filepath.Base(inc)), ".exe")
			if ib != "" && (base == ib || strings.EqualFold(p, inc)) {
				return false
			}
		}
		return true
	}
	return false
}

// HasEmbeddedWintun 返回当前二进制是否已内嵌对应架构的官方签名 wintun.dll。
func HasEmbeddedWintun() bool {
	return len(embeddedWintunDLL) > 0 && embeddedWintunSHA256 != ""
}

// embeddedWintunExtractPath 返回内嵌 wintun.dll 的标准释放目标路径：
// %LOCALAPPDATA%\qing\wintun\<version>\<arch>\wintun.dll。
func embeddedWintunExtractPath() (string, error) {
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		if d, err := os.UserCacheDir(); err == nil && d != "" {
			base = d
		} else {
			base = os.TempDir()
		}
	}
	arch := embeddedWintunArch
	if arch == "" {
		arch = "amd64"
	}
	return filepath.Join(base, "qing", "wintun", embeddedWintunVersion, arch, "wintun.dll"), nil
}

// VerifyFileSHA256 校验指定文件的 SHA-256 摘要是否与预期十六进制串一致。
func VerifyFileSHA256(path, expectedHex string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, strings.TrimSpace(expectedHex)) {
		return fmt.Errorf("wintun.dll SHA-256 mismatch: got=%s want=%s", got, expectedHex)
	}
	return nil
}

// EnsureWintunDLL 返回可用于加载的 wintun.dll 绝对路径，并在启用内嵌时执行释放与 SHA-256 完整性校验。
// 优先级：1) 环境变量 QING_WINTUN_DLL；2) 内嵌官方签名版释放并校验；3) 可执行文件同级与工作目录兜底。
func EnsureWintunDLL() (string, bool, error) {
	if env := strings.TrimSpace(os.Getenv("QING_WINTUN_DLL")); env != "" {
		if st, err := os.Stat(env); err == nil && !st.IsDir() {
			return env, true, nil
		}
	}
	if HasEmbeddedWintun() {
		sum := sha256.Sum256(embeddedWintunDLL)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), embeddedWintunSHA256) {
			return "", false, errors.New("embedded wintun.dll integrity check failed")
		}
		dst, err := embeddedWintunExtractPath()
		if err != nil {
			return "", false, err
		}
		if err := VerifyFileSHA256(dst, embeddedWintunSHA256); err == nil {
			return dst, true, nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", false, err
		}
		tmp := fmt.Sprintf("%s.tmp.%d", dst, os.Getpid())
		if err := os.WriteFile(tmp, embeddedWintunDLL, 0o644); err != nil {
			return "", false, err
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Remove(tmp)
			// 并发或已加载占用场景下，若目标文件此刻已完整匹配预期哈希，直接复用。
			if verr := VerifyFileSHA256(dst, embeddedWintunSHA256); verr == nil {
				return dst, true, nil
			}
			return "", false, err
		}
		if err := VerifyFileSHA256(dst, embeddedWintunSHA256); err != nil {
			return "", false, err
		}
		return dst, true, nil
	}
	if p, ok := findExternalWintunDLL(); ok {
		return p, true, nil
	}
	return "", false, nil
}

// FindWintunDLL 只读探测 wintun.dll 就绪态（不触发无谓写入）。
func FindWintunDLL() (string, bool) {
	if env := strings.TrimSpace(os.Getenv("QING_WINTUN_DLL")); env != "" {
		if st, err := os.Stat(env); err == nil && !st.IsDir() {
			return env, true
		}
	}
	if HasEmbeddedWintun() {
		if dst, err := embeddedWintunExtractPath(); err == nil {
			return dst, true
		}
		return "embedded", true
	}
	return findExternalWintunDLL()
}

func findExternalWintunDLL() (string, bool) {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "wintun.dll"),
			filepath.Join(dir, "drivers", "wintun.dll"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates,
			filepath.Join(wd, "wintun.dll"),
			filepath.Join(wd, "本体", "wintun.dll"),
		)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, true
		}
	}
	return "", false
}

func cleanList(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		k := strings.ToLower(s)
		if !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	return out
}

func cleanCIDRList(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if strings.Contains(s, "/") {
			if _, ipNet, err := net.ParseCIDR(s); err == nil && ipNet != nil {
				s = ipNet.String()
			} else {
				continue
			}
		} else if ip := net.ParseIP(strings.Trim(s, "[]")); ip != nil {
			if ip.To4() != nil {
				s = ip.To4().String() + "/32"
			} else {
				s = ip.String() + "/128"
			}
		} else {
			continue
		}
		k := strings.ToLower(s)
		if !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	return out
}
