package uisrv

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
	"qing/core/internal/sysnet"
	"qing/core/internal/sysops"
	"strconv"
	"strings"
)

// ---- 网络 ----

func (a *Server) handleNetwork(w http.ResponseWriter, r *http.Request) {
	a.cfgMu.Lock()
	cfg := a.cfg
	a.cfgMu.Unlock()
	resp := map[string]any{
		"ips":    sysnet.ListLocalIPs(),
		"config": cfg,
		// 设置面板打开时也要拿到真实状态，否则「自动启用」生效后开关仍显示关闭。
		"systemProxyActual": sysProxyActualOf(cfg),
		// P2-1：系统代理是否已被其他程序改写（详见 sysProxyDriftOf）
		"systemProxyDrift": sysProxyDriftOf(cfg),
	}
	// 仅对本机回环来源下发协同配对令牌，供桌面端生成带授权码的配对二维码。
	if isLoopbackRemote(r.RemoteAddr) {
		resp["pairToken"] = a.collabPairToken()
	}
	writeJSON(w, 200, resp)
}

// handleSystemProxy 开关系统代理。
func (a *Server) handleSystemProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Enable bool `json:"enable"`
	}
	json.NewDecoder(r.Body).Decode(&in)

	// 抓包未开启时不允许打开系统代理（否则会让整机断网）
	a.cfgMu.Lock()
	capturing := a.cfg.Capturing
	proxyType := a.cfg.ProxyType
	cfg0 := a.cfg
	a.cfgMu.Unlock()
	if in.Enable && !capturing {
		writeJSON(w, 400, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreProxyApiCaptureFirst)})
		return
	}
	// P2-3：不能只信 cfg.Capturing —— 那是**配置态**，不代表监听还活着。
	// 监听可能已经死了（accept 循环退出、句柄被外部关掉、绑的地址随网卡消失），
	// 此时打开系统代理就是把整机流量指向一个死端口，而界面上两个开关都显示"开"。
	if in.Enable {
		running, liveAddr := a.srv.Status()
		if !systemProxyReadyForEnable(running, liveAddr, listenAddr(cfg0)) {
			writeJSON(w, 400, map[string]any{
				"ok":    false,
				"error": a.tReq(r, i18n.KeyCoreProxyApiListenNotRunning),
			})
			return
		}
	}

	// ：开启代理认证时，Windows 的 SOCKS4 系统代理无法携带认证 ⇒ 整机断网。
	// 用户定板：自动切回 Web，并在响应里告知前端。
	autoSwitchedWeb := false
	if in.Enable {
		if t := effectiveSystemProxyType(Config{ProxyType: proxyType}, a.proxyAuthConfigured()); t != proxyType {
			proxyType = t
			autoSwitchedWeb = true
			a.cfgMu.Lock()
			a.cfg.ProxyType = t
			a.cfgMu.Unlock()
		}
	}

	a.cfgMu.Lock()
	prevSysProxy := a.cfg.SystemProxy // 关闭前是否由本程序持有系统代理
	a.cfg.SystemProxy = in.Enable
	cfg := a.cfg
	cfg.ProxyType = proxyType
	a.cfgMu.Unlock()
	addr := listenAddr(cfg)

	if in.Enable {
		if err := a.setSysProxyAndRecord(cfg, addr); err != nil {
			a.cfgMu.Lock()
			a.cfg.SystemProxy = prevSysProxy // 失败回滚，避免「配置说开着、注册表实际没开」
			a.cfgMu.Unlock()
			writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
	} else {
		// 只有「本程序此前确实持有」或「注册表里就是我们上次写的那一串」时才去关，
		// 避免误清用户自己的代理（Clash / 公司代理）。
		a.clearOwnedSystemProxy(func() bool {
			return prevSysProxy && proxyOwnedByUs(cfg) && sysops.ClearSystemProxy() == nil
		})
	}
	a.saveConfig()
	writeJSON(w, 200, map[string]any{
		"ok": true, "enable": in.Enable, "listen": addr,
		"autoSwitchedWeb": autoSwitchedWeb,
	})
}

// handleCapturing 查询/设置「抓包总开关」。
// 关闭时停止全部监听（彻底释放端口），开启时按当前配置重新监听。
func (a *Server) handleCapturing(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.cfgMu.Lock()
		on := a.cfg.Capturing
		a.cfgMu.Unlock()
		if !on {
			// 兼容：内部运行状态为准
			if running, _ := a.srv.Status(); running {
				on = true
			}
		}
		writeJSON(w, 200, map[string]any{"capturing": on})
	case http.MethodPost:
		var in struct {
			Enable bool `json:"enable"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		a.cfgMu.Lock()
		a.cfg.Capturing = in.Enable
		a.capturingExplicit = true
		// 注意：这里**不要**提前把 SystemProxy 置为 false。
		// applyListenEx 需要读到「关闭抓包之前本程序是否开着系统代理」这个真实状态，
		// 才能判断该不该清注册表、以及「暂停 → 继续」时要不要恢复。
		// 清理动作与状态回写都在 applyListenEx 内完成，随后由本函数 saveConfig 落盘。
		// （此前在这里提前置 false，导致 applyListenEx 里的 sysProxyWasOn 永远记录不到，
		// 「暂停后继续」不会恢复系统代理 —— 一并修正。）
		a.cfgMu.Unlock()
		addr, err := a.applyListenEx(in.Enable, true) // 抓包开关路径：开启时恢复此前的系统代理
		if err != nil {
			// 监听启动失败：回滚配置开关态，保持与真实状态一致，避免前端以为抓包中
			a.cfgMu.Lock()
			a.cfg.Capturing = false
			a.cfg.SystemProxy = false
			a.cfgMu.Unlock()
			writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		a.saveConfig()
		writeJSON(w, 200, map[string]any{"ok": true, "capturing": in.Enable, "listen": addr})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) handleProxyConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.cfgMu.Lock()
		cfg := a.cfg
		a.cfgMu.Unlock()
		// 配置值是“本程序自认为持有”，systemProxyActual 才是 Windows 当前真实状态。
		// 使用匿名嵌入保持旧接口的所有字段仍在顶层，避免其它调用方失兼容。
		// effectiveStoragePath：保存路径为空时**实际用哪个目录**。
		// 前端把它显示在输入框下方 —— 否则「留空 = 默认」用户永远不知道默认是哪。
		// ⚠ 不放进 Config：Config 是要落盘的，这个字段每次读都会变（跟进程相关）。
		writeJSON(w, 200, struct {
			Config
			SystemProxyActual    bool                 `json:"systemProxyActual"`
			SystemProxyDrift     bool                 `json:"systemProxyDrift"`
			EffectiveStoragePath string               `json:"effectiveStoragePath"`
			UpstreamStatus       proxy.UpstreamStatus `json:"upstreamStatus"`
		}{Config: cfg, SystemProxyActual: sysProxyActualOf(cfg), SystemProxyDrift: sysProxyDriftOf(cfg),
			EffectiveStoragePath: a.effectiveStorageRoot(cfg), UpstreamStatus: a.srv.UpstreamStatus()})
	case http.MethodPost:
		// 用"原始 map + 结构体"双读：结构体拿类型化字段，map 判断某字段是否真的出现过，
		// 从而正确区分"请求里没带这个字段"与"显式传了 false/零值"。
		// 这一点对 AutoDebug / SystemProxy / AutoDecrypt 这类布尔开关尤其重要。
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "read body failed", http.StatusBadRequest)
			return
		}
		var in Config
		if err := json.Unmarshal(raw, &in); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		var present map[string]json.RawMessage
		_ = json.Unmarshal(raw, &present)
		has := func(k string) bool { _, ok := present[k]; return ok }
		var extraOpts struct {
			RemoveOldStorage bool `json:"removeOldStorage"`
			SkipMigration    bool `json:"skipMigration"`
		}
		_ = json.Unmarshal(raw, &extraOpts)

		a.cfgMu.Lock()
		// prev 是改配置前的快照：改配置会重启监听，一旦重启失败必须退回它（P0④）。
		prev := a.cfg
		// 缺省字段沿用当前值
		if !has("proxyType") || in.ProxyType == "" {
			in.ProxyType = a.cfg.ProxyType
		}
		if !has("listenIP") || in.ListenIP == "" {
			in.ListenIP = a.cfg.ListenIP
		}
		if !has("port") || in.Port == 0 {
			in.Port = a.cfg.Port
		}
		if !has("theme") || in.Theme == "" {
			in.Theme = a.cfg.Theme
		}
		// 布尔开关：只有请求里真的带了该字段才覆盖，否则沿用当前值
		if !has("systemProxy") {
			in.SystemProxy = a.cfg.SystemProxy
		}
		if !has("autoDecrypt") {
			in.AutoDecrypt = a.cfg.AutoDecrypt
		}
		if !has("autoDebug") {
			in.AutoDebug = a.cfg.AutoDebug
		}
		if !has("incognito") {
			in.Incognito = a.cfg.Incognito
		}
		if !has("upstreamProxy") {
			in.UpstreamProxy = a.cfg.UpstreamProxy
		}
		if !has("upstreamProxyMode") {
			in.UpstreamProxyMode = a.cfg.UpstreamProxyMode
		}
		if !has("upstreamProxyRules") {
			in.UpstreamProxyRules = a.cfg.UpstreamProxyRules
		}
		if !has("upstreamProxyEnabled") {
			if has("upstreamProxy") {
				// 向后兼容：只传 upstreamProxy 不传开关时，非空=开启、空串=关闭
				in.UpstreamProxyEnabled = upstreamBoolPtr(strings.TrimSpace(in.UpstreamProxy) != "")
			} else {
				in.UpstreamProxyEnabled = a.cfg.UpstreamProxyEnabled
			}
		}
		if !has("upstreamFallbackDirect") {
			in.UpstreamFallbackDirect = a.cfg.UpstreamFallbackDirect
		}
		if !has("upstreamBypassLocal") {
			in.UpstreamBypassLocal = a.cfg.UpstreamBypassLocal
		}
		if !has("upstreamProxyPresets") {
			in.UpstreamProxyPresets = a.cfg.UpstreamProxyPresets
		}
		if !has("upstreamProxyActiveId") {
			in.UpstreamProxyActiveID = a.cfg.UpstreamProxyActiveID
		}
		// 抓包策略（A2/A3/A6/A11）：字符串「有值才覆盖」由 has 判断；
		// bool 的零值就是 false，也必须用 has 判断，否则「只改别处」会把它们冲掉。
		if !has("ignoreHosts") {
			in.IgnoreHosts = a.cfg.IgnoreHosts
		}
		if !has("sslInsecure") {
			in.SSLInsecure = a.cfg.SSLInsecure
			in.SSLInsecureUserSet = a.cfg.SSLInsecureUserSet
		} else {
			in.SSLInsecureUserSet = true
		}
		if !has("upstreamCaFile") {
			in.UpstreamCAFile = a.cfg.UpstreamCAFile
		}
		if !has("clientCertFile") {
			in.ClientCertFile = a.cfg.ClientCertFile
		}
		if !has("clientKeyFile") {
			in.ClientKeyFile = a.cfg.ClientKeyFile
		}
		if !has("clientCertPassword") {
			in.ClientCertPassword = a.cfg.ClientCertPassword
		}
		if !has("hostClientCerts") {
			in.HostClientCerts = a.cfg.HostClientCerts
		}
		if !has("allowLegacyTls") {
			in.AllowLegacyTLS = a.cfg.AllowLegacyTLS
		}
		if !has("skipLocalhost") {
			in.SkipLocalhost = a.cfg.SkipLocalhost
		}
		if !has("stripAltSvc") {
			in.StripAltSvc = a.cfg.StripAltSvc
		}
		if !has("quicMode") || in.QUICMode == "" {
			in.QUICMode = a.cfg.QUICMode
		}
		if !has("anticache") {
			in.AntiCache = a.cfg.AntiCache
		}
		if !has("anticomp") {
			in.AntiComp = a.cfg.AntiComp
		}
		// HTTP/2 开关（bool，零值是 false，必须用 has 判断是否显式给过）
		if !has("h2Enabled") {
			in.H2Enabled = a.cfg.H2Enabled
		}
		// A24：断点超时（int，0 是合法值＝用默认，所以必须用 has 判存在性）
		if !has("breakpointTimeoutSec") {
			in.BreakpointTimeoutSec = a.cfg.BreakpointTimeoutSec
		}
		// A19：界面日志开关（bool，零值是 false，必须用 has 判断是否显式给过）
		if !has("uiLogs") {
			in.UILogs = a.cfg.UILogs
		}
		// 卡顿诊断日志档位（字符串，未出现则沿用当前值）
		if !has("jankLevel") {
			in.JankLevel = a.cfg.JankLevel
		}
		// A12：会话粘性（bool 同样必须用 has 判断；hosts 是字符串，未出现则沿用）
		if !has("stickyCookie") {
			in.StickyCookie = a.cfg.StickyCookie
		}
		if !has("stickyAuth") {
			in.StickyAuth = a.cfg.StickyAuth
		}
		if !has("stickyHosts") {
			in.StickyHosts = a.cfg.StickyHosts
		}
		// ：代理认证 / 来源白名单（字符串字段；未出现则沿用当前值）
		if !has("proxyAuthUser") {
			in.ProxyAuthUser = a.cfg.ProxyAuthUser
		}
		if !has("proxyAuthPass") {
			in.ProxyAuthPass = a.cfg.ProxyAuthPass
		}
		if !has("proxyAllowClients") {
			in.ProxyAllowClients = a.cfg.ProxyAllowClients
		}
		if !has("proxyAccessMode") {
			in.ProxyAccessMode = a.cfg.ProxyAccessMode
		}
		// 转发策略（A13/A10）：字符串「有值才覆盖」。
		if !has("blockHosts") {
			in.BlockHosts = a.cfg.BlockHosts
		}
		if !has("allowHosts") {
			in.AllowHosts = a.cfg.AllowHosts
		}
		if !has("mapLocal") {
			in.MapLocal = a.cfg.MapLocal
		}
		if !has("flowBytesBudget") {
			in.FlowBytesBudget = a.cfg.FlowBytesBudget
		}
		// 保存路径：空串是合法值（= 默认目录），必须用 has 判断是否显式给过，
		// 否则「只改别处」的 POST 会把自定义路径冲回默认。
		if !has("storagePath") {
			in.StoragePath = a.cfg.StoragePath
		}
		// 正文落盘上限：缺省时沿用当前值（落盘本身恒开，开关已删）。
		if !has("bodySpoolMaxFileMB") {
			in.BodySpoolMaxFileMB = a.cfg.BodySpoolMaxFileMB
		}
		if !has("bodySpoolMaxTotalMB") {
			in.BodySpoolMaxTotalMB = a.cfg.BodySpoolMaxTotalMB
		}
		// maxFlows 的 0 是合法值（=不限制），同样必须用 has 判断是否显式给过，
		// 否则「只改别处」会把当前值冲成 0。
		if !has("maxFlows") {
			in.MaxFlows = a.cfg.MaxFlows
		}
		// historyRetentionDays 的 0 也是合法值（= 永远保留），与 maxFlows 同款：
		// 不带这个字段的请求（比如系统代理菜单只发 sysProxyAuto）必须沿用当前值，
		// 否则「点一下菜单」就把保留天数冲成 0。
		if !has("historyRetentionDays") {
			in.HistoryRetentionDays = a.cfg.HistoryRetentionDays
		} else if in.HistoryRetentionDays < 0 {
			in.HistoryRetentionDays = 0
		}
		// 布局相关：缺省时沿用当前值（saveLayoutToServer 只发布局字段）
		if !has("layout") || in.Layout == "" {
			in.Layout = a.cfg.Layout
		}
		if !has("detSplit") || in.DetSplit == 0 {
			in.DetSplit = a.cfg.DetSplit
		}
		if !has("splitHorizontal") || in.SplitHorizontal == 0 {
			in.SplitHorizontal = a.cfg.SplitHorizontal
		}
		if !has("splitVertical") || in.SplitVertical == 0 {
			in.SplitVertical = a.cfg.SplitVertical
		}
		// j版系统代理菜单字段：布尔/整型仅在请求显式带过时覆盖
		if !has("sysProxyAuto") {
			in.SysProxyAuto = a.cfg.SysProxyAuto
		}
		// SysProxyWritten 是**内部记账**，一律沿用当前值，**不接受客户端写入**。
		// 两个理由：
		// ① 它是"这个系统代理是不是本程序写的"的判据，能被外部设定就等于把
		// "清掉机器上任意代理（比如用户的 Clash）"的能力交了出去；
		// ② 请求体里本来就不带它，若让零值覆盖，"改个主题"就会把记录清空，
		// 崩溃残留从此无人认领（P2-2 直接失效）。
		in.SysProxyWritten = a.cfg.SysProxyWritten
		// CollabToken 由后端生成并持久化，不接受外部设置接口覆盖或清空。
		in.CollabToken = a.cfg.CollabToken
		if !has("sysProxyRule") || in.SysProxyRule < 1 || in.SysProxyRule > 3 {
			in.SysProxyRule = a.cfg.SysProxyRule
		}
		if !has("sysProxyLoopback") {
			in.SysProxyLoopback = a.cfg.SysProxyLoopback
		}
		// j版详情浮窗尺寸：仅接受 20-80 的合法百分比
		if !has("detailW") || in.DetailW < 20 || in.DetailW > 80 {
			in.DetailW = a.cfg.DetailW
		}
		if !has("detailH") || in.DetailH < 20 || in.DetailH > 80 {
			in.DetailH = a.cfg.DetailH
		}
		// 上游代理：空字符串是合法值（表示直连），因此不能用「零值沿用」策略，
		// 而是由 SetUpstreamProxy 直接生效（前端每次都会完整提交该字段）。
		// 抓包开关不由本接口控制，保留当前值，避免被请求体的零值冲掉。
		//
		// 抓包开关不由本接口控制，保留当前值，避免被请求体的零值冲掉。
		//
		// ：
		// 只要用户**表达过任何意图**（capturingExplicit 或 autoDebugExplicit 任一为真），
		// 就一律沿用内存里的当前值 —— 绝不在这里翻转它。
		//
		// 为什么不能翻转（踩过的两个坑）：
		// · 无条件 `in.Capturing = true`（原始实现）：用户 autoDebug=false 时，
		// 拖一下分隔条（saveLayoutToServer 发的最小请求）就会把抓包翻成开，
		// 下游还会真的去写注册表系统代理。
		// · 写成 `else if a.autoDebugExplicit && !in.AutoDebug { in.Capturing = false }`：
		// 会造出「配置说暂停、监听仍在跑」的分裂态 —— 因为 handleProxyConfig
		// 只在 in.Capturing==true 时才调 applyListen，把它改成 false 并不会停监听。
		//
		// 所以正确做法是**无条件沿用当前值** —— 连 else 分支都不要。
		//
		// ：原来保留了一个
		// `else { in.Capturing = true }`（给极老配置兜「启动即抓包」），
		// 但那是一条**真实的翻转路径**：极老配置 + 启动监听失败（ApplyInitialListen 把
		// cfg.Capturing 回滚成 false 并落盘，但两个 *Explicit 仍是 false）时，
		// 拖分隔条会走 else ⇒ 翻成 true。虽然随后 applyListen 多半因端口仍被占而 500 回滚，
		// 但「端口恰好被释放」就会真开抓包 —— 与 R10-2 同一类 bug 的窄尾巴。
		//
		// 而且 else 分支在正常情况下是 no-op：New 已保证「极老配置启动时
		// cfg.Capturing=true」，所以这个 else 唯一的作用就是那条翻转路径。
		in.Capturing = a.cfg.Capturing
		// 负数 maxFlows 一律归一为 0（=不限制），与 SetMaxFlows 内部口径一致：
		// 避免出现「行为正确（不限制）但 GET 回显 -5」的读回不一致（D-MF-2）。
		if in.MaxFlows < 0 {
			in.MaxFlows = 0
		}
		a.cfg = in
		a.cfgMu.Unlock()

		addr := listenAddr(in)

		// FUNC-7 + H12 + ：二级代理的规则、地址、开关、回退直连与本地绕行 —— 先校验后落地 + 整条回滚。
		if err := a.applyUpstreamConfig(in); err != nil {
			a.cfgMu.Lock()
			a.cfg = prev
			a.cfgMu.Unlock()
			_ = a.applyUpstreamConfig(prev)
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		// 抓包策略：先校验后落地；失败则整条配置回滚（不落盘），并回 400 带上具体原因
		if perr := a.applyPolicy(in); perr != nil {
			a.cfgMu.Lock()
			a.cfg = prev
			a.cfgMu.Unlock()
			_ = a.applyPolicy(prev) // 状态也要退回原值（applyPolicy 内部是先校验后落地，这里安全）
			writeJSON(w, 400, map[string]any{"ok": false, "error": perr.Error()})
			return
		}
		// HTTP/2：设置即时生效（ALPN 是每次 CONNECT 时读取的，不需要重启监听）
		a.srv.SetHTTP2(in.H2Enabled)
		// A24：断点超时。与 applyPolicy 一样「先校验后落地」——非法值整条回滚，
		// 不静默夹紧：用户以为改了、实际没改，比直接报错更难查。
		if in.BreakpointTimeoutSec != 0 && (in.BreakpointTimeoutSec < 5 || in.BreakpointTimeoutSec > 600) {
			a.cfgMu.Lock()
			a.cfg = prev
			a.cfgMu.Unlock()
			writeJSON(w, 400, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreProxyApiBpTimeoutRange)})
			return
		}
		a.srv.SetBreakpointTimeoutSec(in.BreakpointTimeoutSec)
		// A19：界面日志开关。开启时补一条「已开启」——否则用户点完开关面板还是空的，
		// 会以为没生效（诊断日志只在有 CONNECT 流量时才出）。
		proxy.SetUILogs(in.UILogs)
		if in.UILogs {
			proxy.LogEvent("UILOGS", "界面日志已开启：只保留最近若干条，关窗口即消失（不落盘）")
		}
		// 卡顿诊断日志档位：即时生效；detail → light 时顺带裁回预算。
		SetJankLevel(in.JankLevel)
		// A12：会话粘性。三个字段都是即时生效（转发路径上只有原子读，不需要重启监听）。
		// 域范围是自由文本，语法与「跳过解密域名」完全一致，非法项在解析时被忽略而非报错 ——
		// 与 SetIgnoreHosts 的严格校验不同：粘性多写一个无效域名只会让它不生效，
		// 不会带来安全后果，没必要因此把整条配置打回。
		a.srv.SetStickyCookie(in.StickyCookie)
		a.srv.SetStickyAuth(in.StickyAuth)
		a.srv.SetStickyHosts(in.StickyHosts)
		// H4：来源控制模式 —— **先校验后落地 + 整条回滚**（只写原子值，故放在白名单之前）。
		if err := a.srv.SetProxyAccessMode(in.ProxyAccessMode); err != nil {
			a.cfgMu.Lock()
			a.cfg = prev
			a.cfgMu.Unlock()
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		// A4/B3：应用代理认证与来源白名单。
		// 白名单是自由文本，解析失败必须整条回滚 —— 否则会出现「界面显示已生效、实际没生效」。
		if err := a.srv.SetProxyAllowClients(in.ProxyAllowClients); err != nil {
			a.cfgMu.Lock()
			a.cfg = prev
			a.cfgMu.Unlock()
			_ = a.srv.SetProxyAllowClients(prev.ProxyAllowClients)
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		a.srv.SetProxyAuth(in.ProxyAuthUser, in.ProxyAuthPass)
		a.applySocksPolicy()

		// 保存路径搬迁：**放在全部校验之后**。
		// 本函数在这之前会因断点超时 / 来源模式 / 白名单非法整条回滚；如果先把
		// bodies/history 搬走再回滚，config.json 仍指旧目录 ⇒ 下次启动数据「消失」。
		removedOldStorage := false
		removeOldWarn := ""
		if has("storagePath") && strings.TrimSpace(in.StoragePath) != strings.TrimSpace(prev.StoragePath) {
			var merr error
			if extraOpts.SkipMigration {
				merr = a.applyStorageSwitchOnly(prev, in)
			} else {
				removedOldStorage, removeOldWarn, merr = a.applyStorageMigration(prev, in, extraOpts.RemoveOldStorage)
			}
			if merr != nil {
				a.cfgMu.Lock()
				a.cfg = prev
				a.cfgMu.Unlock()
				writeJSON(w, 400, map[string]any{"ok": false, "error": merr.Error()})
				return
			}
		} else {
			a.applyBodySpool(in)
		}

		// 若"抓包开关"处于关闭状态，改配置时不自动启动监听，保持暂停。
		// 已在目标地址正常监听时（如拖分隔条保存布局、切主题等），不重复 Stop/Start 以免打断在途连接或触发重绑竞态。
		liveRunning, liveAddr := a.srv.Status()
		needListenRestart := in.Capturing && (!liveRunning || liveAddr != addr)
		if needListenRestart {
			if _, lerr := a.applyListen(true); lerr != nil {
				// 新地址绑定失败时旧监听已在 applyListen 内关闭：若原本在另一地址监听则先尝试回滚恢复；
				// 若最终无任何监听运行，必须同步把 Capturing 置为 false，避免界面显示抓包中而实际端口已停、系统代理已清。
				prevAddr := listenAddr(prev)
				restoredPrev := false
				if liveRunning && prevAddr != "" && prevAddr != addr {
					if a.srv.StartBackground(prevAddr) == nil {
						restoredPrev = true
					}
				}
				cleared := false
				if !restoredPrev {
					cleared = a.clearOwnedSystemProxy(func() bool {
						return proxyOwnedByUs(prev, in) && sysops.ClearSystemProxy() == nil
					})
				}
				_ = a.applyUpstreamConfig(prev) // 上游代理也退回原值
				// 监听启动失败 ⇒ 整条配置回滚：刚搬走的 bodies/history 也要搬回旧目录，
				// 否则文件在新目录、config.json 指旧目录。
				a.applyBodySpool(prev)
				a.cfgMu.Lock()
				a.cfg = prev
				if !restoredPrev {
					a.cfg.Capturing = false
				}
				// prev 里可能还写着 SystemProxy=true / 旧记录值，但代理刚刚已被清掉；
				// 不同步回去就又变成「配置说持有、注册表其实没有」。
				if cleared {
					a.cfg.SystemProxy = false
					a.cfg.SysProxyWritten = ""
				}
				a.cfgMu.Unlock()
				a.saveConfig()
				writeJSON(w, 500, map[string]any{
					"ok":    false,
					"error": a.tReq(r, i18n.KeyCoreProxyApiListenRolledBack, "err", lerr.Error()),
				})
				return
			}
		}

		// 若开着系统代理且监听/代理相关字段有变化，按当前代理类型/规则/回环选项同步更新指向。
		// 仅保存布局、主题等无关配置时不重复写注册表和广播系统代理刷新。
		sysProxyFieldsChanged := needListenRestart ||
			has("systemProxy") || has("proxyType") || has("listenIP") || has("port") ||
			has("sysProxyRule") || has("sysProxyLoopback") || has("proxyAuthUser") || has("proxyAuthPass")
		if in.SystemProxy && in.Capturing && sysProxyFieldsChanged {
			if t := effectiveSystemProxyType(in, a.proxyAuthConfigured()); t != in.ProxyType {
				in.ProxyType = t
				a.cfgMu.Lock()
				a.cfg.ProxyType = t
				a.cfgMu.Unlock()
			}
			// 起统一走这里：写代理的同时记下写的是什么（P2-1/P2-2 的基准）。
			if err := a.setSysProxyAndRecord(in, addr); err != nil {
				log.Printf("同步系统代理指向失败: %v", err)
			}
		} else if has("systemProxy") && in.SystemProxy && !in.Capturing {
			// 用户在暂停态显式请求打开系统代理：此刻没有任何监听，指过去就是死端口。
			// 因此不设代理，并把配置回写为「未持有」，保持与真实状态一致。
			//
			// 注意必须带 has("systemProxy") 判断：只改 autoDebug 之类的局部更新
			// （请求里没有 systemProxy 字段）不得改动这个开关，也不得触发任何清理动作。
			a.clearOwnedSystemProxy(func() bool {
				return proxyOwnedByUs(prev, in) && sysops.ClearSystemProxy() == nil
			})
			a.cfgMu.Lock()
			a.cfg.SystemProxy = false
			in.SystemProxy = false
			a.cfgMu.Unlock()
		}
		a.srv.SetIncognito(in.Incognito)
		a.saveConfig() // 持久化，重启后自动恢复
		resp := map[string]any{
			"ok":                   true,
			"config":               in,
			"listen":               addr,
			"effectiveStoragePath": a.effectiveStorageRoot(in),
			"upstreamStatus":       a.srv.UpstreamStatus(),
		}
		if has("storagePath") && strings.TrimSpace(in.StoragePath) != strings.TrimSpace(prev.StoragePath) {
			resp["removedOldStorage"] = removedOldStorage
			if removeOldWarn != "" {
				resp["removeOldWarn"] = removeOldWarn
			}
		}
		writeJSON(w, 200, resp)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleAutoDecrypt 查询/设置「自动解密 HTTPS」开关。
// 开启：对所有 HTTPS 做中间人解密；关闭：仅盲转发（不影响上网，但不解析内容）。
//
// （定板 Q3）：语义合并成**单一真源** = `sslproxying.isEnabled`。
// 原先这里改的是内核的 autoDecrypt 位 + config.json.autoDecrypt，而设置页 / SSL 窗口
// 显示的是另一个开关（sslproxying.isEnabled），于是两个入口各说各话：
// 图标显示开着、策略其实是「全部绕行」。现在两边读写同一份配置。
// - GET 回 sslproxying.isEnabled
// - POST 改 sslproxying.isEnabled 并落盘/下发内核
//
// config.json 的 autoDecrypt 只留作兼容镜像（旧版本回滚时还能看懂开关状态）。
func (a *Server) handleAutoDecrypt(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		refresh := r.URL.Query().Get("refresh") == "1"
		st := a.certTrustStatus(refresh)
		writeJSON(w, 200, map[string]any{
			"autoDecrypt":   a.sslProxyingEnabled(),
			"certInstalled": st.Installed,
			"certVerified":  st.Verified,
			"certStore":     st.Store,
			"certTrustGate": a.certTrustGate,
		})
	case http.MethodPost:
		var in struct {
			Enable bool `json:"enable"`
			Force  bool `json:"force"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		var st sysops.CertTrustStatus
		if in.Enable && !in.Force && a.certTrustGate {
			st = a.certTrustStatus(true)
			if st.Verified && !st.Installed {
				writeJSON(w, 200, map[string]any{
					"ok":            false,
					"needCert":      true,
					"autoDecrypt":   false,
					"certInstalled": false,
					"certVerified":  true,
					"certStore":     st.Store,
					"error":         a.tReq(r, i18n.KeyCoreProxyApiCaRequiredDecrypt),
				})
				return
			}
		} else {
			st = a.certTrustStatus(in.Enable)
		}
		a.setSSLProxyingEnabled(in.Enable)
		a.srv.SetAutoDecrypt(in.Enable)
		a.cfgMu.Lock()
		a.cfg.AutoDecrypt = in.Enable
		a.cfgMu.Unlock()
		a.saveConfig()
		a.broadcastConfigChanged("ssl")
		writeJSON(w, 200, map[string]any{
			"ok":            true,
			"autoDecrypt":   in.Enable,
			"certInstalled": st.Installed,
			"certVerified":  st.Verified,
			"certStore":     st.Store,
			"forced":        in.Enable && in.Force && st.Verified && !st.Installed,
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// sslProxyingEnabled 读「SSL 解密总开关」的唯一真源。
func (a *Server) sslProxyingEnabled() bool {
	a.sslmu.Lock()
	defer a.sslmu.Unlock()
	return a.loadSSLProxying().Cfg.IsEnabled
}

// setSSLProxyingEnabled 写「SSL 解密总开关」，并落盘 + 下发内核。
func (a *Server) setSSLProxyingEnabled(enable bool) {
	a.sslmu.Lock()
	defer a.sslmu.Unlock()
	s := a.loadSSLProxying()
	s.Cfg.IsEnabled = enable
	a.saveSSLProxyingLocked()
	a.applySSLProxyingLocked()
}

func (a *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		rules := a.srv.Rules()
		// 防御：nil slice 会被序列化成 JSON null，前端对其做 .length 会抛异常。
		// 统一返回空数组，保证前端拿到的一定是数组。
		if rules == nil {
			rules = []*proxy.Rule{}
		}
		writeJSON(w, 200, rules)
	case http.MethodPut:
		var rules []*proxy.Rule
		if err := json.NewDecoder(r.Body).Decode(&rules); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		// 保存前校验过滤表达式：非法表达式在运行期是 fail closed（一律不命中），
		// 用户只会看到"规则配了却不生效"，所以必须挡在写盘之前（见 filter.go）。
		if err := validateRuleFilters(rules); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := a.srv.SetRulesE(rules); err != nil {
			http.Error(w, a.tReq(r, i18n.KeyCoreProxyApiSaveRulesFail, "err", err), http.StatusInternalServerError)
			return
		}
		a.broadcastConfigChanged("rewrite")
		writeJSON(w, 200, map[string]string{"status": "ok"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleLogs 是 A19「界面日志」的数据出口。
//
// GET /api/logs?after=<seq>&limit=<n> → {enabled,lastSeq,entries:[...]}
// DELETE /api/logs → 清空环形缓冲
//
// 为什么用「seq 增量」而不是每次全量：诊断日志会随每条 CONNECT 产生，
// 面板 1s 轮询一次，全量拉 500 行纯属浪费；after=lastSeq 只取新增的几行。
func (a *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		after, _ := strconv.ParseInt(q.Get("after"), 10, 64)
		limit := 0
		if v := q.Get("limit"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				limit = n
			}
		}
		entries, last := proxy.UILogs(after, limit)
		writeJSON(w, 200, map[string]any{
			"enabled": proxy.UILogsEnabled(),
			"lastSeq": last,
			"entries": entries,
		})
	case http.MethodDelete:
		proxy.ClearUILogs()
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleSticky 是 A12「会话粘性」的维护出口。
//
// GET /api/sticky → {cookie,auth,hosts,cookies,auths}
// DELETE /api/sticky → 清空记忆体（Cookie 与授权）
//
// 为什么需要一个「清空」入口：粘性数据里装的是**会话令牌与账号口令**，
// 且刻意只存内存不落盘。用户随时应当能一键抹掉，而不必重启工具
// （重启会连同抓包现场一起丢，代价太大）。
func (a *Server) handleSticky(w http.ResponseWriter, r *http.Request) {
	srv := a.srv
	switch r.Method {
	case http.MethodGet:
		cookies, auths := srv.StickyStats()
		writeJSON(w, 200, map[string]any{
			"cookie":  srv.StickyCookie(),
			"auth":    srv.StickyAuth(),
			"hosts":   srv.StickyHosts(),
			"cookies": cookies, // 已记住的 Cookie 条数
			"auths":   auths,   // 已记住授权的域名数
		})
	case http.MethodDelete:
		srv.ClearSticky()
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
