package tun

// Phase 5 E1/E2：Windows Wintun TUN 透明抓包配置、状态、进程过滤与 DLL 发现。

import (
	"os"
	"path/filepath"
	"strings"
)

// Config 描述桌面端 TUN 透明抓包配置。
type Config struct {
	Enabled          bool     `json:"enabled"`
	InterfaceName    string   `json:"interfaceName"`
	IPv4             string   `json:"ipv4"`
	PrefixLen        int      `json:"prefixLen"`
	MTU              uint32   `json:"mtu"`
	DNSUpstream      string   `json:"dnsUpstream"`
	IncludeProcesses []string `json:"includeProcesses,omitempty"` // 非空时仅抓取名单内进程
	ExcludeProcesses []string `json:"excludeProcesses,omitempty"` // 豁免进程（始终隐式豁免 qing.exe）
	BypassCIDRs      []string `json:"bypassCidrs,omitempty"`
}

// DefaultConfig 返回安全的默认 TUN 配置（使用 RFC 2544 基准测试网段 198.18.0.0/16，不与常见局域网冲突）。
func DefaultConfig() Config {
	return Config{
		Enabled:       false,
		InterfaceName: "QingTUN",
		IPv4:          "198.18.0.1",
		PrefixLen:     16,
		MTU:           1500,
		DNSUpstream:   "223.5.5.5:53",
	}
}

func (c Config) normalized() Config {
	d := DefaultConfig()
	if strings.TrimSpace(c.InterfaceName) != "" {
		d.InterfaceName = strings.TrimSpace(c.InterfaceName)
	}
	if strings.TrimSpace(c.IPv4) != "" {
		d.IPv4 = strings.TrimSpace(c.IPv4)
	}
	if c.PrefixLen >= 8 && c.PrefixLen <= 30 {
		d.PrefixLen = c.PrefixLen
	}
	if c.MTU >= 1280 && c.MTU <= 9000 {
		d.MTU = c.MTU
	}
	if strings.TrimSpace(c.DNSUpstream) != "" {
		d.DNSUpstream = strings.TrimSpace(c.DNSUpstream)
	}
	d.Enabled = c.Enabled
	d.IncludeProcesses = cleanList(c.IncludeProcesses)
	d.ExcludeProcesses = cleanList(c.ExcludeProcesses)
	d.BypassCIDRs = cleanList(c.BypassCIDRs)
	return d
}

// Status 是返回给 UI 与诊断接口的只读运行状态。
type Status struct {
	Supported     bool   `json:"supported"`
	Running       bool   `json:"running"`
	Admin         bool   `json:"admin"`
	WintunFound   bool   `json:"wintunFound"`
	WintunPath    string `json:"wintunPath,omitempty"`
	InterfaceName string `json:"interfaceName"`
	OutboundIface string `json:"outboundIface,omitempty"`
	OutboundIndex uint32 `json:"outboundIndex,omitempty"`
	ActiveConns   int64  `json:"activeConns"`
	TotalConns    int64  `json:"totalConns"`
	Error         string `json:"error,omitempty"`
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
	if base == "qing" || base == "qing-core" {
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

// FindWintunDLL 查找官方签名 wintun.dll：
// 1) 环境变量 QING_WINTUN_DLL；
// 2) 当前可执行文件同级目录；
// 3) 当前工作目录及 `本体/` 子目录。
func FindWintunDLL() (string, bool) {
	if env := strings.TrimSpace(os.Getenv("QING_WINTUN_DLL")); env != "" {
		if st, err := os.Stat(env); err == nil && !st.IsDir() {
			return env, true
		}
	}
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
	var out []string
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
