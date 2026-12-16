package uisrv

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"qing/core/internal/ai"
	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

// aiToolSSLProxying 提供 SSL 代理策略与自动绕行临时表的原生读写操作（内置 AI 与外部 MCP 共享）。
func (a *Server) aiToolSSLProxying() ai.Tool {
	return ai.Tool{
		Name: "ssl_proxying_crud",
		Description: "读取/管理 qing 的 SSL 代理（HTTPS 解密）策略与失败自动绕行临时表。" +
			"action=get|list|add|update|delete|setEnabled|setActive|setAutoBypass|removeAutoBypass|clearAutoBypass。" +
			"内置「全部拦截/全部绕行」策略只读不可修改或删除。修改后立即落盘并热生效。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type": "string",
					"enum": []string{
						"get", "list", "add", "update", "delete",
						"setEnabled", "setActive", "setAutoBypass",
						"removeAutoBypass", "clearAutoBypass",
					},
				},
				"profile":       map[string]any{"type": "object", "description": "SSL 策略对象 {id?, name, mode: include|exclude, rules: [...], silent?}（add/update 时提供）"},
				"id":            map[string]any{"type": "string", "description": "策略 id（update/delete/setActive 时提供）"},
				"index":         map[string]any{"type": "integer", "description": "策略索引（setActive 可选替代 id）"},
				"enabled":       map[string]any{"type": "boolean", "description": "开关值（setEnabled / setAutoBypass 时提供）"},
				"silentPin":     map[string]any{"type": "boolean", "description": "静默断连检测子开关（setAutoBypass 可选，默认 false）"},
				"promoteParent": map[string]any{"type": "boolean", "description": "同父域自动联动子开关（setAutoBypass 可选，默认 false）"},
				"activate":      map[string]any{"type": "boolean", "description": "add 时是否同时设为当前激活策略（可选，默认 false）"},
				"host":          map[string]any{"type": "string", "description": "域名（removeAutoBypass 时提供）"},
				"deviceId":      map[string]any{"type": "string", "description": "设备 id（removeAutoBypass 可选：只移除该设备的临时绕行；不传则移除该域名全部设备条目）"},
			},
			"required": []string{"action"},
		},
		MutatingFromArgs: func(args json.RawMessage) bool {
			var in struct {
				Action string `json:"action"`
			}
			_ = json.Unmarshal(args, &in)
			return in.Action != "get" && in.Action != "list"
		},
		Scope: func(json.RawMessage) string { return "ssl_proxying" },
		Preview: func(args json.RawMessage) string {
			var in struct {
				Action  string          `json:"action"`
				ID      string          `json:"id"`
				Index   *int            `json:"index"`
				Enabled *bool           `json:"enabled"`
				Host    string          `json:"host"`
				Profile json.RawMessage `json:"profile"`
			}
			_ = json.Unmarshal(args, &in)
			switch in.Action {
			case "get", "list":
				return "读取 SSL 代理策略与自动绕行列表（不修改）"
			case "setEnabled":
				if in.Enabled != nil {
					return fmt.Sprintf("HTTPS 解密总开关 -> %v", *in.Enabled)
				}
			case "setAutoBypass":
				if in.Enabled != nil {
					return fmt.Sprintf("自动绕行握手失败域名 -> %v", *in.Enabled)
				}
			case "removeAutoBypass":
				return fmt.Sprintf("从临时绕行表移除 %s", in.Host)
			case "clearAutoBypass":
				return "清空全部临时绕行域名"
			}
			return fmt.Sprintf("SSL 策略 %s id=%s\n%s", in.Action, in.ID, string(in.Profile))
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Action        string          `json:"action"`
				Profile       json.RawMessage `json:"profile"`
				ID            string          `json:"id"`
				Index         *int            `json:"index"`
				Enabled       *bool           `json:"enabled"`
				SilentPin     *bool           `json:"silentPin"`
				PromoteParent *bool           `json:"promoteParent"`
				Activate      bool            `json:"activate"`
				Host          string          `json:"host"`
				DeviceID      string          `json:"deviceId"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}

			switch in.Action {
			case "get", "list":
				a.sslmu.Lock()
				cfg := a.loadSSLProxying().Cfg
				a.sslmu.Unlock()
				items := []proxy.AutoBypassEntry{}
				if a.srv != nil {
					if list := a.srv.AutoBypassList(); list != nil {
						items = list
					}
				}
				activeName, activeID := "", ""
				if act := cfg.Active(); act != nil {
					activeName = act.Name
					activeID = act.ID
				}
				data, _ := json.Marshal(map[string]any{
					"isEnabled":               cfg.IsEnabled,
					"autoBypassOnFail":        cfg.AutoBypassEnabled(),
					"autoBypassSilentPin":     cfg.AutoBypassSilentPinEnabled(),
					"autoBypassPromoteParent": cfg.AutoBypassPromoteParentEnabled(),
					"index":                   cfg.Index,
					"activeId":                activeID,
					"activeName":              activeName,
					"profiles":                cfg.Profiles,
					"autoBypassItems":         items,
				})
				return string(data), nil

			case "setEnabled":
				if in.Enabled == nil {
					return "", fmt.Errorf("setEnabled 需要 enabled")
				}
				a.sslmu.Lock()
				s := a.loadSSLProxying()
				s.Cfg.IsEnabled = *in.Enabled
				a.saveSSLProxyingLocked()
				a.applySSLProxyingLocked()
				a.sslmu.Unlock()
				if a.srv != nil {
					a.srv.SetAutoDecrypt(*in.Enabled)
				}
				a.cfgMu.Lock()
				a.cfg.AutoDecrypt = *in.Enabled
				a.cfgMu.Unlock()
				a.saveConfig()
				a.broadcastConfigChanged("ssl")
				return fmt.Sprintf("HTTPS 解密总开关已设为 %v", *in.Enabled), nil

			case "setAutoBypass":
				if in.Enabled == nil && in.SilentPin == nil && in.PromoteParent == nil {
					return "", fmt.Errorf("setAutoBypass 需要 enabled、silentPin 或 promoteParent")
				}
				a.sslmu.Lock()
				s := a.loadSSLProxying()
				if in.Enabled != nil {
					v := *in.Enabled
					s.Cfg.AutoBypassOnFail = &v
				}
				if in.SilentPin != nil {
					v := *in.SilentPin
					s.Cfg.AutoBypassSilentPin = &v
				}
				if in.PromoteParent != nil {
					v := *in.PromoteParent
					s.Cfg.AutoBypassPromoteParent = &v
				}
				a.saveSSLProxyingLocked()
				a.applySSLProxyingLocked()
				cfg := s.Cfg
				a.sslmu.Unlock()
				a.broadcastConfigChanged("ssl")
				return fmt.Sprintf("自动绕行配置已更新（总开关=%v，静默断连=%v，同父域联动=%v）",
					cfg.AutoBypassEnabled(), cfg.AutoBypassSilentPinEnabled(), cfg.AutoBypassPromoteParentEnabled()), nil

			case "setActive":
				a.sslmu.Lock()
				s := a.loadSSLProxying()
				target := -1
				if id := strings.TrimSpace(in.ID); id != "" {
					for i, p := range s.Cfg.Profiles {
						if p.ID == id {
							target = i
							break
						}
					}
					if target < 0 {
						for i, p := range s.Cfg.Profiles {
							if p.Name == id {
								target = i
								break
							}
						}
					}
					if target < 0 {
						a.sslmu.Unlock()
						return "", fmt.Errorf("未找到 SSL 策略 %s", id)
					}
				} else if in.Index != nil {
					if *in.Index < 0 || *in.Index >= len(s.Cfg.Profiles) {
						a.sslmu.Unlock()
						return "", fmt.Errorf("策略索引越界：%d（共 %d 条）", *in.Index, len(s.Cfg.Profiles))
					}
					target = *in.Index
				} else {
					a.sslmu.Unlock()
					return "", fmt.Errorf("setActive 需要 id 或 index")
				}
				s.Cfg.Index = target
				name := s.Cfg.Profiles[target].Name
				a.saveSSLProxyingLocked()
				a.applySSLProxyingLocked()
				a.sslmu.Unlock()
				a.broadcastConfigChanged("ssl")
				return fmt.Sprintf("已切换当前 SSL 代理策略为 #%d（%s）", target, name), nil

			case "add":
				if len(in.Profile) == 0 {
					return "", fmt.Errorf("add 需要 profile")
				}
				var p proxy.SSLProxyingProfile
				if err := json.Unmarshal(in.Profile, &p); err != nil {
					return "", err
				}
				p.Internal = false
				p.ID = strings.TrimSpace(p.ID)
				if p.ID == "" {
					p.ID = fmt.Sprintf("ai-ssl-%d", time.Now().UnixNano())
				}
				if p.Rules == nil {
					p.Rules = []string{}
				}
				a.sslmu.Lock()
				s := a.loadSSLProxying()
				for _, exist := range s.Cfg.Profiles {
					if exist.ID == p.ID {
						a.sslmu.Unlock()
						return "", fmt.Errorf("SSL 策略 id 已存在：%s", p.ID)
					}
				}
				nextCfg := s.Cfg
				nextCfg.Profiles = append(append([]proxy.SSLProxyingProfile{}, s.Cfg.Profiles...), p)
				if in.Activate {
					nextCfg.Index = len(nextCfg.Profiles) - 1
				}
				if err := nextCfg.Validate(); err != nil {
					a.sslmu.Unlock()
					return "", err
				}
				if bad := internalProfilesChanged(s.Cfg.Profiles, nextCfg.Profiles); bad != "" {
					a.sslmu.Unlock()
					return "", fmt.Errorf("内置策略不可修改：%s", bad)
				}
				s.Cfg = nextCfg
				a.saveSSLProxyingLocked()
				a.applySSLProxyingLocked()
				a.sslmu.Unlock()
				a.broadcastConfigChanged("ssl")
				return "已新增 SSL 策略 " + p.ID, nil

			case "update":
				id := strings.TrimSpace(in.ID)
				if id == "" {
					return "", fmt.Errorf("update 需要 id")
				}
				if len(in.Profile) == 0 {
					return "", fmt.Errorf("update 需要 profile")
				}
				a.sslmu.Lock()
				s := a.loadSSLProxying()
				idx := -1
				for i, p := range s.Cfg.Profiles {
					if p.ID == id {
						idx = i
						break
					}
				}
				if idx < 0 {
					a.sslmu.Unlock()
					return "", fmt.Errorf("未找到 SSL 策略 %s", id)
				}
				if s.Cfg.Profiles[idx].Internal {
					name := s.Cfg.Profiles[idx].Name
					a.sslmu.Unlock()
					return "", fmt.Errorf("内置策略「%s」不可修改", name)
				}
				var updated proxy.SSLProxyingProfile
				if err := mergeJSON(s.Cfg.Profiles[idx], in.Profile, &updated); err != nil {
					a.sslmu.Unlock()
					return "", err
				}
				updated.ID = id
				updated.Internal = false
				if updated.Rules == nil {
					updated.Rules = []string{}
				}
				nextCfg := s.Cfg
				nextCfg.Profiles = append([]proxy.SSLProxyingProfile{}, s.Cfg.Profiles...)
				nextCfg.Profiles[idx] = updated
				if err := nextCfg.Validate(); err != nil {
					a.sslmu.Unlock()
					return "", err
				}
				if bad := internalProfilesChanged(s.Cfg.Profiles, nextCfg.Profiles); bad != "" {
					a.sslmu.Unlock()
					return "", fmt.Errorf("内置策略不可修改：%s", bad)
				}
				s.Cfg = nextCfg
				a.saveSSLProxyingLocked()
				a.applySSLProxyingLocked()
				a.sslmu.Unlock()
				a.broadcastConfigChanged("ssl")
				return "已更新 SSL 策略 " + id, nil

			case "delete":
				id := strings.TrimSpace(in.ID)
				if id == "" {
					return "", fmt.Errorf("delete 需要 id")
				}
				a.sslmu.Lock()
				s := a.loadSSLProxying()
				idx := -1
				for i, p := range s.Cfg.Profiles {
					if p.ID == id {
						idx = i
						break
					}
				}
				if idx < 0 {
					a.sslmu.Unlock()
					return "", fmt.Errorf("未找到 SSL 策略 %s", id)
				}
				if s.Cfg.Profiles[idx].Internal {
					name := s.Cfg.Profiles[idx].Name
					a.sslmu.Unlock()
					return "", fmt.Errorf("内置策略「%s」不可删除", name)
				}
				nextProfiles := make([]proxy.SSLProxyingProfile, 0, len(s.Cfg.Profiles)-1)
				for i, p := range s.Cfg.Profiles {
					if i != idx {
						nextProfiles = append(nextProfiles, p)
					}
				}
				nextIdx := s.Cfg.Index
				switch {
				case nextIdx == idx:
					nextIdx = 0
				case nextIdx > idx:
					nextIdx--
				}
				if nextIdx >= len(nextProfiles) {
					nextIdx = len(nextProfiles) - 1
				}
				nextCfg := s.Cfg
				nextCfg.Profiles = nextProfiles
				nextCfg.Index = nextIdx
				if err := nextCfg.Validate(); err != nil {
					a.sslmu.Unlock()
					return "", err
				}
				if bad := internalProfilesChanged(s.Cfg.Profiles, nextCfg.Profiles); bad != "" {
					a.sslmu.Unlock()
					return "", fmt.Errorf("内置策略不可删除：%s", bad)
				}
				s.Cfg = nextCfg
				a.saveSSLProxyingLocked()
				a.applySSLProxyingLocked()
				a.sslmu.Unlock()
				a.broadcastConfigChanged("ssl")
				return "已删除 SSL 策略 " + id, nil

			case "removeAutoBypass":
				host := normalizeAutoBypassHostInput(in.Host)
				if host == "" {
					return "", fmt.Errorf("removeAutoBypass 需要 host")
				}
				removed := false
				if a.srv != nil {
					if devID := strings.TrimSpace(in.DeviceID); devID != "" {
						removed = a.srv.RemoveAutoBypassDevice(devID, host)
					} else {
						removed = a.srv.RemoveAutoBypassByHost(host) > 0
					}
				}
				a.broadcastConfigChanged("ssl")
				if !removed {
					return fmt.Sprintf("临时绕行表中未找到 %s", host), nil
				}
				return fmt.Sprintf("已从临时绕行表移除 %s", host), nil

			case "clearAutoBypass":
				n := 0
				if a.srv != nil {
					n = a.srv.ClearAutoBypass()
				}
				a.broadcastConfigChanged("ssl")
				return fmt.Sprintf("已清空临时绕行表（共移除 %d 条）", n), nil

			default:
				return "", fmt.Errorf("未知 action: %s", in.Action)
			}
		},
	}
}

// aiToolGetAppConfig 提供只读、严格脱敏的运行态配置查询（严禁暴露 API Key、密码或明文 MCP 令牌）。
func (a *Server) aiToolGetAppConfig() ai.Tool {
	return ai.Tool{
		Name: "get_app_config",
		Description: "只读获取 qing 当前运行态配置（代理端口、系统代理、HTTPS/SSL 策略与自动绕行、CA 证书信任状态、二级代理、各类规则开关与数量、AI 独立模式、MCP 状态与设备列表）。" +
			"已自动脱敏，绝不包含 API Key、密码或明文令牌。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"section": map[string]any{
					"type":        "string",
					"description": "查询分区（默认 all）：all | proxy | ssl | cert | upstream | rules | ai_independent | mcp | devices",
					"enum":        []string{"all", "proxy", "ssl", "cert", "upstream", "rules", "ai_independent", "mcp", "devices"},
				},
			},
		},
		Mutating: false,
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Section string `json:"section"`
			}
			if len(args) > 0 {
				_ = json.Unmarshal(args, &in)
			}
			sec := strings.ToLower(strings.TrimSpace(in.Section))
			if sec == "" {
				sec = "all"
			}
			out, err := a.buildAppConfigSection(sec)
			if err != nil {
				return "", err
			}
			data, err := json.Marshal(out)
			if err != nil {
				return "", err
			}
			return string(data), nil
		},
	}
}

func (a *Server) buildAppConfigSection(section string) (map[string]any, error) {
	builders := map[string]func() any{
		"proxy":          a.appConfigProxy,
		"ssl":            a.appConfigSSL,
		"cert":           a.appConfigCert,
		"upstream":       a.appConfigUpstream,
		"rules":          a.appConfigRules,
		"ai_independent": a.appConfigAIIndependent,
		"mcp":            a.appConfigMCP,
		"devices":        a.appConfigDevices,
	}
	if section == "all" {
		res := make(map[string]any, len(builders))
		for k, fn := range builders {
			res[k] = fn()
		}
		return res, nil
	}
	fn, ok := builders[section]
	if !ok {
		return nil, fmt.Errorf("未知 section %q（可选：all | proxy | ssl | cert | upstream | rules | ai_independent | mcp | devices）", section)
	}
	return map[string]any{section: fn()}, nil
}

func (a *Server) appConfigProxy() any {
	a.cfgMu.Lock()
	cfg := a.cfg
	a.cfgMu.Unlock()
	running, liveAddr := false, ""
	if a.srv != nil {
		running, liveAddr = a.srv.Status()
	}
	capturing := cfg.Capturing || running
	return map[string]any{
		"proxyType":            cfg.ProxyType,
		"listenIP":             cfg.ListenIP,
		"port":                 cfg.Port,
		"listenAddr":           listenAddr(cfg),
		"liveAddr":             liveAddr,
		"capturing":            capturing,
		"systemProxy":          cfg.SystemProxy,
		"systemProxyActual":    sysProxyActualOf(cfg),
		"autoDebug":            cfg.AutoDebug,
		"incognito":            cfg.Incognito,
		"h2Enabled":            cfg.H2Enabled,
		"allowLegacyTls":       cfg.AllowLegacyTLS,
		"stickyCookie":         cfg.StickyCookie,
		"stickyAuth":           cfg.StickyAuth,
		"stickyHosts":          cfg.StickyHosts,
		"breakpointTimeoutSec": cfg.BreakpointTimeoutSec,
		"proxyAuthEnabled":     strings.TrimSpace(cfg.ProxyAuthUser) != "",
		"apiAddr":              a.APIAddr(),
	}
}

func (a *Server) appConfigSSL() any {
	a.sslmu.Lock()
	cfg := a.loadSSLProxying().Cfg
	a.sslmu.Unlock()
	activeName, activeID, activeMode := "", "", ""
	if act := cfg.Active(); act != nil {
		activeName = act.Name
		activeID = act.ID
		activeMode = string(act.Mode)
	}
	items := []proxy.AutoBypassEntry{}
	if a.srv != nil {
		if list := a.srv.AutoBypassList(); list != nil {
			items = list
		}
	}
	hosts := make([]string, 0, len(items))
	for _, it := range items {
		hosts = append(hosts, it.Host)
	}
	return map[string]any{
		"isEnabled":               cfg.IsEnabled,
		"autoBypassOnFail":        cfg.AutoBypassEnabled(),
		"autoBypassSilentPin":     cfg.AutoBypassSilentPinEnabled(),
		"autoBypassPromoteParent": cfg.AutoBypassPromoteParentEnabled(),
		"index":                   cfg.Index,
		"activeProfile": map[string]any{
			"id":   activeID,
			"name": activeName,
			"mode": activeMode,
		},
		"profiles":        cfg.Profiles,
		"autoBypassCount": len(items),
		"autoBypassHosts": hosts,
		"autoBypassItems": items,
	}
}

func (a *Server) appConfigCert() any {
	path := ""
	if a.srv != nil {
		path = a.srv.CACertPath()
	}
	var info certmgr.CAInfo
	if a.certMgr != nil {
		info = a.certMgr.CAInfo()
		if path == "" {
			path = a.certMgr.CAPEMPath()
		}
	}
	st := a.certTrustStatus(false)
	return map[string]any{
		"path":        path,
		"source":      info.Source,
		"desktopName": info.DesktopName,
		"subject":     info.Subject,
		"notAfter":    info.NotAfter,
		"expired":     info.Expired,
		"installed":   st.Installed,
		"verified":    st.Verified,
		"store":       st.Store,
		"error":       st.Error,
	}
}

func (a *Server) appConfigUpstream() any {
	a.cfgMu.Lock()
	cfg := a.cfg
	a.cfgMu.Unlock()
	activeName := ""
	for _, p := range cfg.UpstreamProxyPresets {
		if p.ID == cfg.UpstreamProxyActiveID {
			activeName = p.Name
			break
		}
	}
	return map[string]any{
		"enabled":          cfgUpstreamEnabled(cfg),
		"proxy":            redactProxyURL(cfg.UpstreamProxy),
		"mode":             cfg.UpstreamProxyMode,
		"rules":            cfg.UpstreamProxyRules,
		"fallbackDirect":   cfgUpstreamFallbackDirect(cfg),
		"bypassLocal":      cfgUpstreamBypassLocal(cfg),
		"activePresetId":   cfg.UpstreamProxyActiveID,
		"activePresetName": activeName,
		"presetCount":      len(cfg.UpstreamProxyPresets),
	}
}

func (a *Server) appConfigRules() any {
	if a.srv == nil {
		return map[string]any{}
	}
	rwCfg := a.srv.RewriteConfig()
	rwRules := a.srv.Rules()
	rwEnabledN := 0
	for _, r := range rwRules {
		if r != nil && r.Enabled {
			rwEnabledN++
		}
	}

	bp := a.srv.Breakpoints()
	bpOn, bpN, bpEnabledN := false, 0, 0
	if bp != nil {
		bpOn = bp.Enabled
		bpN = len(bp.Items)
		for _, it := range bp.Items {
			if it != nil && it.Enabled {
				bpEnabledN++
			}
		}
	}

	gw := a.srv.GatewayConfig()
	gwOn, gwN, gwEnabledN := false, 0, 0
	if gw != nil {
		gwOn = gw.Enabled
		gwN = len(gw.Entries)
		for _, it := range gw.Entries {
			if it.Enabled {
				gwEnabledN++
			}
		}
	}

	th := a.srv.ThrottleConfig()
	thOn, thN, thIdx, thActive := false, 0, -1, ""
	if th != nil {
		thOn = th.Enabled
		thN = len(th.Profiles)
		thIdx = th.Index
		if thIdx >= 0 && thIdx < len(th.Profiles) {
			thActive = th.Profiles[thIdx].Name
		}
	}

	extCfg := a.srv.ExtConfig()
	mirOn := extCfg != nil && extCfg.MirrorEnabled
	scrOn := extCfg != nil && extCfg.ScriptEnabled
	mirN, mirEn, scrN, scrEn := 0, 0, 0, 0
	for _, r := range a.srv.ExtRules() {
		if r == nil {
			continue
		}
		switch r.Kind {
		case proxy.ExtKindMirror:
			mirN++
			if r.Enabled {
				mirEn++
			}
		case proxy.ExtKindScript:
			scrN++
			if r.Enabled {
				scrEn++
			}
		}
	}

	return map[string]any{
		"rewrite": map[string]any{
			"enabled":      rwCfg != nil && rwCfg.Enabled,
			"count":        len(rwRules),
			"enabledCount": rwEnabledN,
		},
		"breakpoint": map[string]any{
			"enabled":      bpOn,
			"count":        bpN,
			"enabledCount": bpEnabledN,
			"pendingCount": len(a.srv.Pendings()),
		},
		"gateway": map[string]any{
			"enabled":      gwOn,
			"count":        gwN,
			"enabledCount": gwEnabledN,
		},
		"throttle": map[string]any{
			"enabled":     thOn,
			"count":       thN,
			"activeIndex": thIdx,
			"activeName":  thActive,
		},
		"mirror": map[string]any{
			"enabled":      mirOn,
			"count":        mirN,
			"enabledCount": mirEn,
		},
		"script": map[string]any{
			"enabled":      scrOn,
			"count":        scrN,
			"enabledCount": scrEn,
		},
	}
}

func (a *Server) appConfigAIIndependent() any {
	if a.srv == nil {
		return map[string]any{}
	}
	snap := a.aiIndependentSnapshot()
	checked := make([]string, 0, len(snap.Features))
	for _, f := range snap.Features {
		if f.Checked {
			checked = append(checked, f.Key)
		}
	}
	sessions := snap.Sessions
	if sessions == nil {
		sessions = []*proxy.AISession{}
	}
	return map[string]any{
		"enabled":         snap.Enabled,
		"checkedFeatures": checked,
		"features":        snap.Features,
		"aiProxyEnabled":  snap.AIProxy != "",
		"aiProxyAddr":     snap.AIProxy,
		"sessions":        sessions,
		"changes":         snap.Changes,
	}
}

func (a *Server) appConfigMCP() any {
	a.mcp.mu.RLock()
	srv := a.mcp.server
	a.mcp.mu.RUnlock()
	clients := 0
	if srv != nil {
		clients = srv.ActiveClients(5 * time.Minute)
	}
	tokenEnabled := false
	tokenCount := 0
	if a.aiStore != nil {
		tokenEnabled = a.aiStore.MCPTokenEnabled()
		tokenCount = len(a.aiStore.ListMCPTokens())
	}
	return map[string]any{
		"available":    srv != nil,
		"endpoint":     mcpEndpoint(a.APIAddr()),
		"clients":      clients,
		"tokenEnabled": tokenEnabled,
		"tokenCount":   tokenCount,
	}
}

func (a *Server) appConfigDevices() any {
	if a.srv == nil {
		return map[string]any{"count": 0, "items": []aiDeviceView{}}
	}
	devs := a.aiIndependentSnapshot().Devices
	if devs == nil {
		devs = []aiDeviceView{}
	}
	return map[string]any{
		"count": len(devs),
		"items": devs,
	}
}

// redactProxyURL 对代理地址里的 user:pass@ 密码段进行掩码，防止向模型泄漏认证口令。
func redactProxyURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	addedScheme := false
	parseTarget := s
	if !strings.Contains(parseTarget, "://") {
		parseTarget = "http://" + parseTarget
		addedScheme = true
	}
	u, err := url.Parse(parseTarget)
	if err != nil || u.User == nil {
		return s
	}
	if _, hasPass := u.User.Password(); !hasPass {
		return s
	}
	u.User = url.UserPassword(u.User.Username(), "***")
	out := u.String()
	// url.URL.String 会把 *** 转义成 %2A%2A%2A，这里还原为可读的 ***。
	out = strings.Replace(out, ":%2A%2A%2A@", ":***@", 1)
	if addedScheme {
		out = strings.TrimPrefix(out, "http://")
	}
	return out
}
