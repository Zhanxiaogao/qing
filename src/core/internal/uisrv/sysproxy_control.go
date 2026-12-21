package uisrv

import (
	"log"
	"net"
	"qing/core/internal/sysops"
	"runtime"
	"strings"
	"time"
)

// sysProxyActualOf 返回系统代理的「真实状态」：注册表已开启、且确实指向本程序的监听地址。
//
// 为什么不能直接用 cfg.SystemProxy：它只表示「本程序自认为持有」。
// 「自动启用」在开启抓包时是**先写注册表再回写配置**，两者之间有一段时间窗；
// 更关键的是前端只在初始化时拉过一次配置 —— 用户点「调试」后界面不会自己刷新，
// 于是注册表已生效、开关却还是关闭态。UI 一律以本函数的返回值呈现。
func sysProxyActualOf(cfg Config) bool {
	// ：Socks 系统代理已支持（Windows 上实际为 SOCKS4）。
	return cfg.Capturing &&
		sysops.SystemProxyEnabled() && sysops.SystemProxyPointsTo(cfg.ListenIP, cfg.Port)
}

// sysProxyDriftOf 报告「本程序以为持有系统代理，但注册表里的值已经不是我们写的那一串」
// —— 即系统代理被其他程序改写（P2-1）。
//
// 为什么需要单独一个判据：sysProxyActualOf 只回答「现在指不指向本机监听端口」，
// 无法区分两种完全不同的情形：
// - 我们设的代理被关了（用户手动关 / 崩了）→ actual=false，配置该同步为"未持有"；
// - 代理仍在、但已被别的工具接管（Clash 抢写、企业策略下发）→ actual 也可能是 false，
// 可用户看到的现象是"开关是开的、流量却走了别的代理"，甚至两条代理链互相打架。
func sysProxyDriftOf(cfg Config) bool {
	return sysProxyDrift(sysops.SystemProxyServer(), cfg)
}

// sysProxyDrift 是 sysProxyDriftOf 的纯函数内核（便于单测；不读注册表）。
//
// 判据只与记录值比较，**不做地址猜测**，因此不会把"我们自己写的另一个端口"误判成改写。
// 记录值为空（老配置 / 尚未写过）时一律返回 false —— 没有基准就不下结论，宁可不提示。
// cur 为空（注册表项读不到）同样返回 false：那是"被关掉"而不是"被改写"，交给 actual 表达。
func sysProxyDrift(cur string, cfg Config) bool {
	return sysProxyDriftForOS(cur, cfg, runtime.GOOS)
}

func sysProxyDriftForOS(cur string, cfg Config, goos string) bool {
	if !cfg.SystemProxy || cfg.SysProxyWritten == "" || cur == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(cur), strings.TrimSpace(cfg.SysProxyWritten)) {
		return false
	}
	if goos == "darwin" {
		return !darwinProxyEquivalent(cur, cfg.SysProxyWritten)
	}
	return true
}

// darwinProxyEquivalent 在 macOS 下比较两个代理描述是否语义等价：
// macOS 无 Windows 的 Rule 2/3 字符串写法（如 http=ip:port;https=ip:port），
// 读回统一为 host:port 或 socks=host:port，需按「协议族 + endpoint」比对避免误报漂移。
func darwinProxyEquivalent(cur, written string) bool {
	curTrim := strings.TrimSpace(cur)
	wTrim := strings.TrimSpace(written)
	curSocks := strings.HasPrefix(strings.ToLower(curTrim), "socks=")
	wSocks := strings.HasPrefix(strings.ToLower(wTrim), "socks=")
	if curSocks != wSocks {
		return false
	}
	curEPs := sysops.ProxyEndpoints(curTrim)
	wEPs := sysops.ProxyEndpoints(wTrim)
	if len(curEPs) == 0 || len(wEPs) == 0 {
		return false
	}
	wSet := make(map[string]bool, len(wEPs))
	for _, ep := range wEPs {
		wSet[strings.ToLower(ep)] = true
	}
	for _, ep := range curEPs {
		if !wSet[strings.ToLower(ep)] {
			return false
		}
	}
	return true
}

// ---- 代理配置（类型 / 端口 / 网卡 / 系统代理）----

// applyListen 按当前配置启动或停止对应的代理监听。
//
// enable=true → 按 proxyType 启动 HTTP 或 SOCKS5 监听
// enable=false → 停止全部监听，彻底释放端口（抓包开关关闭时使用）
//
// 重要：关闭抓包时必须同时清掉"系统代理"。
// 否则 Windows 全局代理仍指向已停掉的端口，浏览器/WebView2 连自身管理界面（UI 端口）
// 的请求都会被系统代理拦截并转发到死端口，表现为"内核未连接"——这正是之前的 bug。
//
// 注意：本函数只在"抓包开关"路径负责恢复系统代理（由 restoreSysProxy 参数控制），
// 改端口/网卡等场景不应意外重开系统代理。
func (a *Server) applyListen(enable bool) (string, error) {
	return a.applyListenEx(enable, false)
}

// applyListenEx 是 applyListen 的扩展版本，restoreSysProxy 控制是否在开启时恢复系统代理。
func (a *Server) applyListenEx(enable bool, restoreSysProxy bool) (string, error) {
	a.listenMu.Lock()
	defer a.listenMu.Unlock()
	a.cfgMu.Lock()
	cfg := a.cfg
	a.cfgMu.Unlock()
	addr := listenAddr(cfg)

	if !enable {
		a.srv.Stop()    // 停 HTTP，释放端口
		a.socks.Close() // 停 SOCKS5
		// 关闭抓包时必须清掉「本程序设置的」系统代理，否则 Windows 全局代理仍指向
		// 已停掉的端口 → 浏览器/其他程序全部断网，界面自身也会断连。
		//
		// 缺陷修复：
		// 原逻辑只判断 cfg.SystemProxy==true 才清，且 SystemProxyPointsTo 内部又要求
		// WinINET 开启。结果是两层漏洞：
		// · cfg.SystemProxy 与真实状态不同步时（配置没落盘 / 状态没跟上）→ 漏清；
		// · WinHTTP 层（netsh winhttp set proxy 是无条件设置的）单独残留时 → 漏清。
		// 而「暂停抓包」与「退出程序」本应同一套清理逻辑。这里统一改调
		// ResetOwnedSystemProxyFor：它同时覆盖 WinINET + WinHTTP 两层，且**只在
		// 代理确实指向本机监听端口、且端口已死**时才清 —— 既能清掉本程序的残留，
		// 又绝不会误清用户自己的 Clash / 公司代理（那些端口仍在存活，会跳过）。
		a.sysProxyWasOn.Store(cfg.SystemProxy) // 记住「此前是否由本程序持有」，重新开启抓包时按需恢复
		// 两级清理：先按「记录值精确匹配」认领（P2-2），对不上再退回按地址猜测。
		// 注意这里**不再**自己把 cfg.SystemProxy 置 false —— 由 clearOwnedSystemProxy
		// 在确实清理后统一回写，避免"没清掉却记成未持有"（那会让下次启动的残留无人认领）。
		a.clearOwnedSystemProxy(func() bool {
			return clearByAddrHeuristic(func() {
				// ：暂停路径只同步清 WinINET（毫秒级）；WinHTTP 交后台，
				// 否则 `netsh winhttp show proxy` 冷启动最坏能把暂停拖到 1s+。
				_, _ = sysops.ResetOwnedWinINETProxyFor(cfg.ListenIP, cfg.Port)
				sysops.ResetOwnedWinHTTPProxyAsync(cfg.ListenIP, cfg.Port)
			})
		})
		return addr, nil
	}
	// ：单端口协议复用 —— 不再按 proxyType 二选一。
	// Http/SOCKS4/4a/5 都由同一个监听按首字节自动识别；proxyType 只决定
	// 「系统代理写 Web 还是 Socks」（见 proxyOptions）。
	a.srv.Stop()    // 先关旧监听，避免重复绑定同地址（幂等）
	a.socks.Close() // 独立 SOCKS 监听已废弃；保留调用以清掉旧实例
	if err := a.srv.StartBackground(addr); err != nil {
		return addr, err
	}
	// 抓包开关路径恢复系统代理：此前手动开过（暂停→继续），或勾选了「自动启用」。
	// 此时新监听已确认在接收连接，重设系统代理不会指向死端口。
	// ：Socks 系统代理已放开（Windows 只实现 SOCKS4，界面会提示限制）。
	if restoreSysProxy && (a.sysProxyWasOn.Load() || cfg.SysProxyAuto) {
		// 开启代理认证时 SOCKS4 无法携带认证，写 socks= 会整机断网 ⇒ 自动退回 Web。
		if t := effectiveSystemProxyType(cfg, a.proxyAuthConfigured()); t != cfg.ProxyType {
			cfg.ProxyType = t
			a.cfgMu.Lock()
			a.cfg.ProxyType = t
			a.cfgMu.Unlock()
		}
		if err := a.setSysProxyAndRecord(cfg, addr); err != nil {
			log.Printf("设置系统代理失败: %v", err)
		} else {
			a.sysProxyWasOn.Store(false)
			a.saveConfig()
		}
	}
	return addr, nil
}

// ApplyInitialListen 供桌面入口在启动时调用：按配置中的抓包开关决定是否开始监听。
//
// 配置里的 Capturing 在 New 中已按「自动调试」开关推导：
// - autoDebug=true（或老配置无该字段）→ 启动即抓包；
// - autoDebug=false（新默认）→ 启动后不监听任何端口，界面为暂停态，
// 需用户手动点「调试」（走 POST /api/capturing）。
//
// 暂停启动时特意不调用 applyListen(false)：那会连带动系统代理，
// 而首次启动没有需要释放的监听，不应清掉用户机器上原有的系统代理设置。
// 命令行入口（core/main.go）仍按自身需要无条件 Start，不调用本方法。
func (a *Server) ApplyInitialListen() string {
	cfg := a.CurrentConfig()
	addr := listenAddr(cfg)
	if cfg.Capturing {
		// restoreSysProxy=true：勾了「自动启用」就该在启动时把系统代理指向刚起来的监听端口。
		// 原先这里传 false ⇒ 菜单里的「自动启用」只在本次进程内切换抓包时有效，
		// 重启后虽然标志位还在 config.json 里，系统代理却始终不生效。
		// 安全性：只有 allow（cfg.SysProxyAuto 或此前由本程序持有）才写代理，且写之前监听已就绪。
		if _, err := a.applyListenEx(true, true); err != nil {
			// 缺陷修复（P0②）：启动监听失败（端口被占用 / 网卡地址不存在等）时，
			// 必须把配置里的抓包开关回滚为 false 并落盘。
			// 否则界面会显示「抓包中」而实际没有任何监听 —— 用户此时若再打开系统代理，
			// 代理就会指向一个死端口，整机断网。（对比 handleCapturing 已有回滚，此处原先漏了。）
			log.Printf("启动监听失败，已回滚抓包开关: %v", err)
			a.cfgMu.Lock()
			a.cfg.Capturing = false
			a.cfg.SystemProxy = false // 无监听时不可能持有有效的系统代理，一并清掉记录
			a.cfgMu.Unlock()
			a.saveConfig()
		}
	}
	return addr
}

// Shutdown 供桌面入口在窗口关闭（w.Run 返回）后调用：
// 停止抓包监听，并清理「本程序残留」的系统代理。
//
// 必要性（jfix2）：抓包监听可绑定局域网网卡，注册表 ProxyServer 形如
// "10.x.x.x:8888" / "socks=10.x.x.x:8888"，若退出时不清掉，
// ProxyEnable=1 会把整机流量导向一个已经不存在的端口 → 全网断网。
func (a *Server) Shutdown() {
	cfg := a.CurrentConfig()
	if a.wsClient != nil {
		a.wsClient.CloseAll()
	}
	if a.grpcMgr != nil {
		a.grpcMgr.CloseAll()
	}
	// Phase 5 E2：退出时第一时间停止 TUN、恢复系统路由并关闭提权 Helper 子进程，避免残留分裂路由导致断网。
	if a.tunCtrl != nil {
		a.tunCtrl.Close()
	}
	// 与 applyListenEx(false) 一致：先停端口，再清代理，避免残留死端口
	a.srv.Stop()
	// ：a.srv.Stop 只停**主代理监听**，不碰反向代理
	// （见 proxy.go Stop 的注释：暂停抓包不能关反代）。而进程退出时反代监听必须关 ——
	// 虽然 OS 会回收 socket，但「靠 OS 兜」会让退出链看起来修了实际没执行，
	// 也漏掉 StopHostsWatch / spool.Clear。这里补上 proxy 层的完整收尾。
	_ = a.srv.Shutdown()
	a.socks.Close()
	a.StopLANDiscovery()
	a.closeUIServer()
	// jfix6：一并传入配置里的 listenIP —— 该 IP 可能已不是本机网卡地址，
	// 只按「当前网卡 IP」匹配会认不出本程序的残留代理（详见 sysops 里的说明）。
	// 起优先按「记录值精确匹配」认领，地址猜测退为兜底（P2-2）。
	a.clearOwnedSystemProxy(func() bool {
		return clearByAddrHeuristic(func() {
			_ = sysops.ResetOwnedSystemProxyFor(cfg.ListenIP, cfg.Port)
		})
	})
	// 兜底：无论上面清没清成功，都不能让配置继续声称持有不存在的系统代理。
	// 否则下次启动前端按配置把开关显示成「已开启」，而系统代理实际是关的：
	// 用户以为在抓包，流量根本没走代理。
	a.cfgMu.Lock()
	a.cfg.SystemProxy = false
	a.cfgMu.Unlock()
	a.saveConfig()
}

// RecoverStaleSystemProxy 供桌面入口在**启动最早**阶段调用，处理上一次崩溃留下的
// 系统代理残留（进程被强杀时来不及执行 Shutdown）。
//
// 为什么必须有这一步：残留的形态是 ProxyEnable=1 且指向本程序端口，而此刻没有任何
// 监听 → WebView2 启动后界面首屏请求也被导去死端口 → 表现为「一启动就白屏/报错」。
//
// 与旧实现（直接调 sysops.ResetOwnedSystemProxyFor）的区别：
// 优先用「上次写进去的原文」精确认领。旧实现只会在"那个端口上没人监听"时才清，
// 一旦端口被无关程序占用（用户自己的另一件工具、上次没退干净的进程），残留就
// 永远清不掉（P2-2）。精确匹配不看端口存活，因此不受影响；
// 对不上时（老配置没有记录值）仍然退回旧判据，行为不倒退。
//
// 启动提速：WinHTTP 那一段 `netsh winhttp show proxy` 冷调用实测约 1.2s，
// 且本程序**从不写 WinHTTP**（只 reset），所以它只是防御性清理。同步段只保留毫秒级的
// WinINET 检查，WinHTTP 丢到后台 —— 主窗口不必再等这一两秒。
func (a *Server) RecoverStaleSystemProxy() {
	cfg := a.CurrentConfig()
	cleared := a.clearOwnedSystemProxy(func() bool {
		return clearByAddrHeuristic(func() {
			_, _ = sysops.ResetOwnedWinINETProxyFor(cfg.ListenIP, cfg.Port)
		})
	})
	if cleared {
		return // ClearSystemProxy 已顺带重置 WinHTTP，后台那段是幂等空跑，省掉
	}
	go func() {
		t0 := time.Now()
		err := sysops.ResetOwnedWinHTTPProxyFor(cfg.ListenIP, cfg.Port)
		StartupLog("winhttp-recover", "ms", time.Since(t0).Milliseconds(), "err", err != nil)
	}()
}

// listenAddr 根据配置拼出监听地址，如 "192.168.1.5:9000"。
func listenAddr(c Config) string {
	return c.ListenIP + ":" + itoa(c.Port)
}

// proxyOwnedByUs 报告当前系统代理是否指向「本程序的监听地址」。
//
// 存在意义：关闭/切换系统代理时必须先判断它是不是本程序设的。
// 机器上的系统代理可能是用户自己的（Clash / 公司代理），
// 无条件调用 sysops.ClearSystemProxy 会把它连同 WinHTTP 一起重置掉（误清）。
//
// 传入多个配置是为了覆盖「重启监听」这类过渡态：改端口/网卡时，
// 注册表里可能仍写着旧地址、也可能已写成新地址，两个都算「本程序的」。
// 判断只读注册表，不产生副作用。
func proxyOwnedByUs(cfgs ...Config) bool {
	for _, c := range cfgs {
		if sysops.SystemProxyPointsTo(c.ListenIP, c.Port) {
			return true
		}
	}
	return false
}

// proxyOptions 按当前配置组装写系统代理所需的选项（j版右键菜单）。
func proxyOptions(addr string, c Config) sysops.ProxyOptions {
	rule := c.SysProxyRule
	if rule < 1 || rule > 3 {
		rule = 1
	}
	return sysops.ProxyOptions{
		Server:   systemProxyAddr(addr),
		Socks:    c.ProxyType == "socks5",
		Rule:     rule,
		Loopback: c.SysProxyLoopback,
	}
}

// systemProxyAddr 把「监听地址」转换成「该写进系统代理的地址」（P1-1）。
//
// 为什么必须转换：抓包监听常被绑成 0.0.0.0（或留空、`::`）以便手机等外部设备接入。
// 但系统代理是给**本机**程序用的，把 0.0.0.0 原样写进
// HKCU\...\Internet Settings\ProxyServer 之后，各程序会去连 "0.0.0.0" 这个
// 未定义的目标地址 —— 行为因程序而异（多数直接连接失败），用户看到的就是
// 「一开系统代理就断网」，而检查注册表又"看起来很正常"。
// 本机访问本机自己的监听，回环地址永远是对的。
//
// 注意：只归一化**通配**写法；绑定了具体网卡 IP（如 10.0.0.88）时原样保留，
// 因为那种配置下用户往往还指望用同一份值去配别的机器。
// 解析不出来时原样返回 —— 宁可退回旧行为，也不在这里编造一个地址。
func systemProxyAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	switch strings.ToLower(strings.Trim(host, "[]")) {
	case "", "0.0.0.0", "::", "::0", "*":
		return net.JoinHostPort("127.0.0.1", port)
	}
	return addr
}

// ---- 系统代理的「写记录」与「认领式清理」----
//
// 设计要点只有一句：**谁写的谁认领**。
// 在此之前，本程序判断"这个系统代理是不是我设的"全靠两条启发式 ——
// 「指向本机地址」+「指向我的端口」+「那个端口上没人监听」。前两条会漏（IP 换网卡就认不出，
// jfix6 修过一次），第三条会误判（端口被无关程序占用 → 以为代理还活着 → 残留永远清不掉）。
// 现在多一层硬证据：把自己写进注册表的那一串原样记下来（Config.SysProxyWritten），
// 清理时先拿它做精确比对。启发式只作为"记录值对不上"时的兜底保留。

// setSystemProxyEx 是 sysops.SetSystemProxyEx 的可替换入口（单测注入，避免动注册表）。
var setSystemProxyEx = sysops.SetSystemProxyEx

// setSysProxyAndRecord 写入系统代理，并**同步记下写进去的是什么**。
//
// 所有写系统代理的路径都必须走这里。少记一处，那一处写出来的代理在后续清理时
// 就只能退化到启发式判断，成为"认不出自己的残留"。
func (a *Server) setSysProxyAndRecord(cfg Config, addr string) error {
	opts := proxyOptions(addr, cfg)
	if err := setSystemProxyEx(opts); err != nil {
		return err
	}
	a.cfgMu.Lock()
	a.cfg.SystemProxy = true
	a.cfg.SysProxyWritten = opts.ProxyServerValue()
	a.cfgMu.Unlock()
	return nil
}

// clearOwnedSystemProxy 清掉属于本程序的系统代理。
//
// 两级判据，按可靠性排序：
//
// ① 精确匹配：注册表当前值 == 本程序记录的 SysProxyWritten（谁写的谁认领）
// ② fallback：调用方自带的老判据（按地址/端口猜 + 端口存活探测）
//
// ① 优先的原因见 sysops.ClearOwnedSystemProxyExact 的注释：② 在端口被无关程序
// 占用时会把残留误判成"代理还活着"而永远清不掉（P2-2）。
// ② 仍然保留，用于覆盖"没有记录值的老配置"与"记录值被覆盖"的过渡态。
//
// fallback 是一个返回「是否真的清了」的函数，由调用方按各自场景给出。
// 返回是否真的清理过；清理成功时把配置同步为「未持有」。
func (a *Server) clearOwnedSystemProxy(fallback func() bool) bool {
	a.cfgMu.Lock()
	written := a.cfg.SysProxyWritten
	a.cfgMu.Unlock()

	cleared := false
	if written != "" {
		if ok, err := sysops.ClearOwnedSystemProxyExact(written); err == nil && ok {
			cleared = true
		}
	}
	if !cleared && fallback != nil {
		cleared = fallback()
	}
	if cleared {
		a.cfgMu.Lock()
		a.cfg.SystemProxy = false
		a.cfg.SysProxyWritten = ""
		a.cfgMu.Unlock()
	}
	return cleared
}

// clearByAddrHeuristic 是本包历史上那套"按地址 + 端口存活"的清理方式，作为兜底。
// 用「调用前后的 ProxyEnable 变化」判断它到底清没清（ResetOwnedSystemProxyFor
// 只在匹配且端口已死时才动手，成功与否无法从返回值区分）。
func clearByAddrHeuristic(fn func()) bool {
	before := sysops.SystemProxyEnabled()
	fn()
	return before && !sysops.SystemProxyEnabled()
}

// systemProxyReadyForEnable 报告「此刻把系统代理指向本程序监听」是否安全（P2-3）。
//
// 只看**真实运行状态**，绝不信 cfg.Capturing —— 那是配置态。
// 监听可能已经不在了（accept 循环退出、句柄被外部关掉、绑定的网卡地址随换网络消失），
// 而配置里仍写着"抓包中"；此刻把系统代理指过去，就是给整机流量挖一个死端口。
// 还要求监听地址与配置一致：改端口/网卡时 applyListen 是"先停旧再绑新"，
// 中间存在"监听在旧地址、配置已是新地址"的过渡态，此时写系统代理会指向错误的端口。
//
// 抽成纯函数是为了能在单测里穷举（并让 A/B 反证不必真的去写注册表）。
func systemProxyReadyForEnable(liveRunning bool, liveAddr, wantAddr string) bool {
	return liveRunning && liveAddr == wantAddr
}
