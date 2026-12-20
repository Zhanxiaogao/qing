package uisrv

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// MenuRuleItem 描述原生菜单规则子项的轻量快照。
type MenuRuleItem struct {
	ID      string // "rule:<id>" or "idx:<index>"
	Name    string
	Folder  string
	Enabled bool
}

// MenuRuleEngineSnapshot 描述单个规则引擎的原生菜单快照。
type MenuRuleEngineSnapshot struct {
	Kind       string   // mirror|gateway|rewrite|breakpoint|script|reverseproxy|throttle|hosts
	Enabled    bool
	HasFolders bool     // true for mirror, script, rewrite, breakpoint
	Folders    []string
	Items      []MenuRuleItem
}

// MenuUpstreamPreset 描述二级代理菜单中的一条预设项。
type MenuUpstreamPreset struct {
	ID     string
	Name   string
	URL    string
	Active bool
}

// MenuUpstreamSnapshot 描述二级代理菜单的轻量状态快照。
type MenuUpstreamSnapshot struct {
	Enabled bool
	Status  string // disabled|ok|degraded|failed
	Presets []MenuUpstreamPreset
}

// MenuKernelSnapshot 描述 macOS 原生菜单所需的全部内核内存态快照（零 I/O）。
type MenuKernelSnapshot struct {
	Capturing        bool
	Incognito        bool
	AutoDebug        bool
	ProxyType        string // "http" | "socks5"
	SysProxyRule     int    // 1 | 2 | 3 (default 1)
	SysProxyLoopback bool   // default true per New() initialization / explicit config semantics
	SystemProxyCfg   bool
	Engines          map[string]MenuRuleEngineSnapshot
	Upstream         MenuUpstreamSnapshot
}

// menuRuleDisplayName 按与 menubar_upstream.js:825 一致的顺序回退规则展示名：
// Name -> Host -> URLPattern -> Pattern -> URL -> "规则<idx+1>"。
func menuRuleDisplayName(idx int, candidates ...string) string {
	for _, c := range candidates {
		if s := strings.TrimSpace(c); s != "" {
			return s
		}
	}
	return ""
}

func menuRuleID(id string, idx int) string {
	if id != "" {
		return "rule:" + id
	}
	return fmt.Sprintf("idx:%d", idx)
}

func copyStrings(src []string) []string {
	out := make([]string, len(src))
	copy(out, src)
	return out
}

// MenuKernelSnapshot 返回纯内存读取的菜单快照（零磁盘/子进程 I/O，可在菜单展开前安全读取）。
func (a *Server) MenuKernelSnapshot() MenuKernelSnapshot {
	cfg := a.CurrentConfig()

	proxyType := strings.ToLower(strings.TrimSpace(cfg.ProxyType))
	if proxyType != "socks5" {
		proxyType = "http"
	}
	sysProxyRule := cfg.SysProxyRule
	if sysProxyRule < 1 || sysProxyRule > 3 {
		sysProxyRule = 1
	}

	snap := MenuKernelSnapshot{
		Capturing:        cfg.Capturing,
		Incognito:        cfg.Incognito,
		AutoDebug:        cfg.AutoDebug,
		ProxyType:        proxyType,
		SysProxyRule:     sysProxyRule,
		SysProxyLoopback: cfg.SysProxyLoopback,
		SystemProxyCfg:   cfg.SystemProxy,
		Engines:          a.menuRuleEnginesSnapshot(),
		Upstream:         a.menuUpstreamSnapshot(cfg),
	}
	return snap
}

func (a *Server) menuRuleEnginesSnapshot() map[string]MenuRuleEngineSnapshot {
	engines := map[string]MenuRuleEngineSnapshot{
		"mirror":       {Kind: "mirror", HasFolders: true, Folders: []string{}, Items: []MenuRuleItem{}},
		"gateway":      {Kind: "gateway", HasFolders: false, Folders: []string{}, Items: []MenuRuleItem{}},
		"rewrite":      {Kind: "rewrite", HasFolders: true, Folders: []string{}, Items: []MenuRuleItem{}},
		"breakpoint":   {Kind: "breakpoint", HasFolders: true, Folders: []string{}, Items: []MenuRuleItem{}},
		"script":       {Kind: "script", HasFolders: true, Folders: []string{}, Items: []MenuRuleItem{}},
		"reverseproxy": {Kind: "reverseproxy", HasFolders: false, Folders: []string{}, Items: []MenuRuleItem{}},
		"throttle":     {Kind: "throttle", HasFolders: false, Folders: []string{}, Items: []MenuRuleItem{}},
		"hosts":        {Kind: "hosts", HasFolders: false, Folders: []string{}, Items: []MenuRuleItem{}},
	}
	if a.srv == nil {
		return engines
	}

	// mirror & script (shared ExtConfig / ExtRules)
	extCfg := a.srv.ExtConfig()
	extRules := a.srv.ExtRules()
	mirrorEng := engines["mirror"]
	mirrorEng.Enabled = extCfg.MirrorEnabled
	mirrorEng.Folders = copyStrings(extCfg.MirrorFolders)
	scriptEng := engines["script"]
	scriptEng.Enabled = extCfg.ScriptEnabled
	scriptEng.Folders = copyStrings(extCfg.ScriptFolders)
	mirrorIdx, scriptIdx := 0, 0
	for _, r := range extRules {
		if r == nil {
			continue
		}
		switch r.Kind {
		case proxy.ExtKindMirror:
			mirrorEng.Items = append(mirrorEng.Items, MenuRuleItem{
				ID:      menuRuleID(r.ID, mirrorIdx),
				Name:    menuRuleDisplayName(mirrorIdx, r.Name, "", "", "", r.URL),
				Folder:  r.Folder,
				Enabled: r.Enabled,
			})
			mirrorIdx++
		case proxy.ExtKindScript:
			scriptEng.Items = append(scriptEng.Items, MenuRuleItem{
				ID:      menuRuleID(r.ID, scriptIdx),
				Name:    menuRuleDisplayName(scriptIdx, r.Name, "", "", "", r.URL),
				Folder:  r.Folder,
				Enabled: r.Enabled,
			})
			scriptIdx++
		}
	}
	engines["mirror"] = mirrorEng
	engines["script"] = scriptEng

	// rewrite
	rwCfg := a.srv.RewriteConfig()
	rwRules := a.srv.Rules()
	rwEng := engines["rewrite"]
	rwEng.Enabled = rwCfg.Enabled
	rwEng.Folders = copyStrings(rwCfg.Folders)
	rwEng.Items = make([]MenuRuleItem, 0, len(rwRules))
	for i, r := range rwRules {
		if r == nil {
			continue
		}
		rwEng.Items = append(rwEng.Items, MenuRuleItem{
			ID:      menuRuleID(r.ID, i),
			Name:    menuRuleDisplayName(i, r.Name, "", r.URLPattern, "", ""),
			Folder:  r.Folder,
			Enabled: r.Enabled,
		})
	}
	engines["rewrite"] = rwEng

	// breakpoint
	bpStore := a.srv.Breakpoints()
	bpEng := engines["breakpoint"]
	bpEng.Enabled = bpStore.Enabled
	bpEng.Folders = copyStrings(bpStore.Folders)
	bpEng.Items = make([]MenuRuleItem, 0, len(bpStore.Items))
	for i, b := range bpStore.Items {
		if b == nil {
			continue
		}
		bpEng.Items = append(bpEng.Items, MenuRuleItem{
			ID:      menuRuleID(b.ID, i),
			Name:    menuRuleDisplayName(i, b.Name, "", b.URLPattern, "", ""),
			Folder:  b.Folder,
			Enabled: b.Enabled,
		})
	}
	engines["breakpoint"] = bpEng

	// gateway (HasFolders: false to match frontend folderKinds)
	gwCfg := a.srv.GatewayConfig()
	gwEng := engines["gateway"]
	gwEng.Enabled = gwCfg.Enabled
	gwEng.Items = make([]MenuRuleItem, 0, len(gwCfg.Entries))
	for i, g := range gwCfg.Entries {
		gwEng.Items = append(gwEng.Items, MenuRuleItem{
			ID:      menuRuleID(g.ID, i),
			Name:    menuRuleDisplayName(i, g.Name, "", "", "", ""),
			Folder:  g.Folder,
			Enabled: g.Enabled,
		})
	}
	engines["gateway"] = gwEng

	// reverseproxy
	rpCfg := a.srv.ReverseProxyConfig()
	rpEng := engines["reverseproxy"]
	rpEng.Enabled = rpCfg.Enabled
	rpEng.Items = make([]MenuRuleItem, 0, len(rpCfg.Rules))
	for i, r := range rpCfg.Rules {
		rpEng.Items = append(rpEng.Items, MenuRuleItem{
			ID:      menuRuleID(r.ID, i),
			Name:    menuRuleDisplayName(i, r.Name, "", "", "", ""),
			Enabled: r.Enabled,
		})
	}
	engines["reverseproxy"] = rpEng

	// throttle: ID is always "idx:<i>", Enabled is active index match
	thCfg := a.srv.ThrottleConfig()
	thEng := engines["throttle"]
	thEng.Enabled = thCfg.Enabled
	thEng.Items = make([]MenuRuleItem, 0, len(thCfg.Profiles))
	for i, p := range thCfg.Profiles {
		thEng.Items = append(thEng.Items, MenuRuleItem{
			ID:      fmt.Sprintf("idx:%d", i),
			Name:    menuRuleDisplayName(i, p.Name, p.Host, "", "", ""),
			Enabled: i == thCfg.Index,
		})
	}
	engines["throttle"] = thEng

	// hosts
	hostsCfg := a.srv.HostsConfig()
	hostsEng := engines["hosts"]
	hostsEng.Enabled = hostsCfg.Enabled
	hostsEng.Items = make([]MenuRuleItem, 0, len(hostsCfg.Profiles))
	for i, p := range hostsCfg.Profiles {
		hostsEng.Items = append(hostsEng.Items, MenuRuleItem{
			ID:      menuRuleID(p.ID, i),
			Name:    menuRuleDisplayName(i, p.Name, "", "", "", ""),
			Enabled: p.Enabled,
		})
	}
	engines["hosts"] = hostsEng

	return engines
}

func (a *Server) menuUpstreamSnapshot(cfg Config) MenuUpstreamSnapshot {
	var (
		enabled   bool
		status    string
		activeURL string
	)
	if a.srv != nil {
		st := a.srv.UpstreamStatus()
		enabled = st.Enabled
		status = st.State
		activeURL = strings.TrimSpace(st.URL)
	} else {
		enabled = cfgUpstreamEnabled(cfg) && strings.TrimSpace(cfg.UpstreamProxy) != ""
		activeURL = strings.TrimSpace(cfg.UpstreamProxy)
	}
	if status == "" {
		if enabled {
			status = proxy.UpstreamStateOK
		} else {
			status = proxy.UpstreamStateDisabled
		}
	}

	activeID := strings.TrimSpace(cfg.UpstreamProxyActiveID)
	presets := make([]MenuUpstreamPreset, 0, len(cfg.UpstreamProxyPresets))
	for i, p := range cfg.UpstreamProxyPresets {
		u := strings.TrimSpace(p.URL)
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = u
		}
		if name == "" {
			name = ""
		}
		active := false
		if enabled {
			if activeID != "" {
				active = p.ID == activeID
			} else if activeURL != "" {
				active = u == activeURL
			}
		}
		presets = append(presets, MenuUpstreamPreset{
			ID:     p.ID,
			Name:   name,
			URL:    u,
			Active: active,
		})
	}
	if len(presets) == 0 {
		if legacyURL := strings.TrimSpace(cfg.UpstreamProxy); legacyURL != "" {
			active := false
			if enabled {
				if activeID != "" {
					active = activeID == "legacy"
				} else if activeURL != "" {
					active = legacyURL == activeURL
				}
			}
			presets = append(presets, MenuUpstreamPreset{
				ID:     "legacy",
				Name:   legacyURL,
				URL:    legacyURL,
				Active: active,
			})
		}
	}

	return MenuUpstreamSnapshot{
		Enabled: enabled,
		Status:  status,
		Presets: presets,
	}
}

// SystemProxyActual 查询系统代理实际是否指向本程序监听地址（会执行系统调用/子进程，仅限后台线程调用）。
func (a *Server) SystemProxyActual() bool {
	return sysProxyActualOf(a.CurrentConfig())
}

// DocsFolderStatus 检查随附文档目录是否可用（会访问磁盘，仅限后台线程调用）。
func (a *Server) DocsFolderStatus() (available bool, reason string) {
	executable, err := os.Executable()
	if err != nil {
		return false, i18n.T(a.EffectiveLocale(), i18n.KeyCoreDocsErrExeDir)
	}
	return a.docsFolderStatusAt(executable)
}

func (a *Server) docsFolderStatusAt(executable string) (available bool, reason string) {
	if currentRevealHook() == nil {
		return false, i18n.T(a.EffectiveLocale(), i18n.KeyCoreDocsErrNoReveal)
	}
	if docsFolderForExecutable(executable) == "" {
		return false, i18n.T(a.EffectiveLocale(), i18n.KeyCoreDocsErrNotFound)
	}
	return true, ""
}

// SubscribeConfigDomain 订阅配置/规则变更域名事件。
// 事件非阻塞转发至带缓冲通道；返回的 unsubscribe 函数幂等且会等待转发 goroutine 退出。
func (a *Server) SubscribeConfigDomain() (<-chan string, func()) {
	raw := a.subscribeConfigChanged()
	out := make(chan string, 16)
	done := make(chan struct{})
	stopped := make(chan struct{})
	var once sync.Once
	go func() {
		defer close(stopped)
		defer close(out)
		for {
			select {
			case ev, ok := <-raw:
				if !ok {
					return
				}
				select {
				case out <- ev.Domain:
				default:
					// 慢消费者丢弃本条，避免阻塞广播路径。
				}
			case <-done:
				return
			}
		}
	}()
	unsub := func() {
		once.Do(func() {
			close(done)
			a.unsubscribeConfigChanged(raw)
			<-stopped
		})
	}
	return out, unsub
}
