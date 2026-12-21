//go:build darwin

// Command desktop-mac 是 qing 在 macOS 上的桌面壳。
//
// 与 cmd/desktop（Windows / WebView2）的关系：
// - 共用 internal/ 下的同一套 MITM 内核与 uisrv（HTTP + SSE）；
// - 窗口层换成 Wails v3（WKWebView + Cocoa），系统标题栏、多窗口；
// - 不使用 Wails 的 Go 绑定：前端只通过 http://127.0.0.1:9001 通信，
// 壳能力的单一定义源是 internal/shellapi（18 类窗口 WindowSpec 表 + Ops
// 接口 + 注入各窗口的 JS 桥源码），经 uisrv 的 hook 与 /api/shell/* 端点
// 暴露。Wails 官方明确远程 origin 调不到 Go 绑定，这是刻意设计。
//
// 构建（本机 Windows 也可交叉编译，purego 模式无 CGO；-tags http2legacy 恒带）：
//
// GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 \
// go build -tags "http2legacy purego" -o qing-mac-arm64 ./cmd/desktop-mac
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
	"qing/core/internal/sysproc"
	"qing/core/internal/uisrv"
	"qing/core/internal/winmgr"
)

func main() {
	addr := flag.String("addr", ":9000", "MITM 代理监听地址")
	apiAddr := flag.String("api", ":9001", "UI/API 监听地址")
	flag.Parse()

	ensureMacPATH()

	if execPath, err := os.Executable(); err == nil && isBareBinary(execPath) {
		home, _ := os.UserHomeDir()
		log.Print(bareBinaryNotice(home))
	}

	release, ok := acquireSingleInstance()
	if !ok {
		log.Println("qing 已有一个实例在运行（用菜单栏或 Dock 切回去）")
		return
	}
	defer release()

	uisrv.InitCrashLog()
	uisrv.ApplyDefaultMemLimit()

	certDir, err := defaultCertDir()
	if err != nil {
		log.Fatalf("定位数据目录失败: %v", err)
	}
	cm, err := certmgr.NewManager(certDir)
	if err != nil {
		log.Fatalf("初始化证书管理器失败: %v", err)
	}

	srv := proxy.New(*addr, cm)
	srv.StartHostsWatch("", 0)
	loadStartupConfigs(srv)

	ip, port := parseAddr(*addr)
	api := uisrv.New(srv, cm, uisrv.Config{
		ProxyType:            "http",
		ListenIP:             ip,
		Port:                 port,
		AutoDecrypt:          true,
		Theme:                "dark",
		Capturing:            false,
		AutoDebug:            false,
		EnforceCertTrustGate: true,
	})
	srv.SetDirectHandler(api.CertPortalHandler())
	api.RecoverStaleSystemProxy()
	api.ApplyInitialListen()
	uisrv.SetBootHook(func(_ string, marks map[string]float64) {
		if _, ok := marks["firstPaint"]; ok {
			uisrv.StartupLog("boot", "platform", "darwin", "firstPaint", true)
		}
	})

	api.StartAIScheduler()
	// 同步强绑定管理端口（强制 IPv4 独占 + 尽力 IPv6 V6ONLY）并校验回环 instanceId；
	// 彻底消除 :9001 双栈分裂、占位黑屏与 ListenAndServe 覆盖 APIAddr / 重复启动 LAN 发现的问题。
	bind, err := api.StartUIServer(*apiAddr, true)
	if err != nil {
		log.Fatalf("启动管理 API 服务失败: %v", err)
	}
	localAPI := bind.LocalAddr

	token, err := newShellToken()
	if err != nil {
		log.Fatalf("生成壳 token 失败: %v", err)
	}
	uisrv.SetShellToken(token)

	var chain *exitChain

	app := application.New(application.Options{
		Name: "qing",
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		ShouldQuit:                  func() bool { return chain.shouldQuit() },
		DisableDefaultSignalHandler: true,
		OnShutdown: func() {
			sysproc.SetNativeIconMainThreadRunner(nil)
			uisrv.StartupLog("close", "ev", "app-shutdown")
			api.Shutdown()
		},
	})

	startupMainGeom, startupMainGeomOK := loadMainGeom()
	platform := newWinPlatform(app, localAPI, token, startupMainGeom, startupMainGeomOK,
		api.EffectiveThemeOrDefault)
	mgr := winmgr.New(winmgr.Config{
		Platform:    platform,
		MainGeom:    platform.mainGeometry,
		WorkArea:    platform.workAreaForPoint,
		HiddenLimit: 1,
	})
	platform.setSinks(mgr.Close, mgr.Remember)
	platform.setLocaleProvider(api.EffectiveLocale)
	uisrv.SetShellOps(mgr)
	uisrv.SetShellDragZoomOps(platform)
	menuStore := newMacMenuStateStore()
	uisrv.SetShellMenuStateOps(menuStore)

	uisrv.SetSaveFileHook(newSaveFileHook(app, platform.activeWindow, api.EffectiveLocale))
	uisrv.SetOpenFileHook(newOpenFileHook(app, platform.activeWindow, api.EffectiveLocale))
	uisrv.SetPickHook(newPickHook(app, platform.activeWindow, api.EffectiveLocale))
	uisrv.SetRevealHook(newRevealHook())

	app.Menu.SetApplicationMenu(buildMacAppMenu(app, api.EffectiveLocale(), func() {
		mgr.Open("openSettingsWindow", "")
	}))
	api.SetOnLocaleChange(func(effective string) {
		if !refreshNativeMacMenu(effective) {
			app.Menu.SetApplicationMenu(buildMacAppMenu(app, effective, func() {
				mgr.Open("openSettingsWindow", "")
			}))
		}
		platform.applyLocale(effective)
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationDidFinishLaunching, func(_ *application.ApplicationEvent) {
		sysproc.SetNativeIconMainThreadRunner(application.InvokeSync)
		go platform.syncMainWindowOnLaunch()
		installNativeMacMenu(api, mgr, platform, menuStore)
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationDidChangeScreenParameters, func(_ *application.ApplicationEvent) {
		go platform.syncAllWindowsConstraints()
	})
	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(_ *application.ApplicationEvent) {
		go platform.reopenMainWindow()
	})

	// 退出链（工单 #12，与 Windows 壳退出链 notes §6 等价）：主窗红绿灯关闭与
	// SIGINT/SIGTERM 都从 chain.Begin 进入同一条单次执行链——
	//
	// WindowClosing 拦截（winplatform.onMainWindowClosing，对应 Windows 首次
	// WM_CLOSE 拦截）→ 服务端权威落盘 FlushHistoryNow（20s 兜底；mac 上前端
	// 握手不可靠——ExecJS 走 runtime-ready 闸门，#8 考证结论——spec 定板的
	// 降级路径在此升格为主路径）→ mgr.FinishClose（级联销毁全部子窗，
	// 对应 Windows winFinishClose 放行后的 force-close 分支）→ app.Quit →
	// terminate 的 cleanup 内 OnShutdown 跑 api.Shutdown（停抓包 + 还原系统
	// 代理，复用既有链；darwin 上 Run 不返回，见 Options.OnShutdown 注释）。
	//
	// 应用级终止（Cmd+Q 等，工单 #39）是第三条入口，经 Options.ShouldQuit 进同一个
	// 状态机但只做落盘这一步：拆窗与退出交给 AppKit 的 terminate。
	//
	// quit seam 经 exitQuitAdapter 包装：先 markMainExiting 再 app.Quit（cleanup
	// 拆主窗时关闭事件放行内建销毁，app.Quit 经应用级终止闸门时阶段已是 quitting
	// 也会放行）；若在启动头几毫秒 Wails 尚未就绪导致 app.Quit 空操作返回（#40），
	// 兜底打 quit-fallback 点、补跑 api.Shutdown 并 os.Exit(0)。
	logClose := func(name string, kv ...any) {
		uisrv.StartupLog("close", append([]any{"ev", name}, kv...)...)
	}
	chain = newExitChain(
		exitFlushAdapter(api),
		mgr.FinishClose,
		exitQuitAdapter(platform.markMainExiting, app.Quit, api.Shutdown, os.Exit, logClose),
		logClose,
	)
	platform.setMainExitSink(func() { chain.Begin() })

	// 主窗：几何恢复（无记忆 1440×900 居中）+ 注入 JS 桥（主窗身份空串）。
	// 子窗由 winmgr.Open → platform.Show 按需创建（settings/rewrite 等 18 类）。
	platform.createMainWindow()

	// 主题订阅（工单 #11 批次⑥，对齐 Windows 壳 cmd/desktop/main.go:475-488 的
	// SubscribeTheme 先例）：界面/系统主题一变即收到实际生效值，对所有存活窗口
	// 重涂 Wails 窗口底色。建窗路径的底色走 platform.currentTheme（直读
	// uisrv 配置，通知无需先于建窗到达）；本循环只管运行期重涂。系统深浅色的
	// 实时性由前端既有 3s 校准轮询覆盖（spec 定板），壳不额外实现。
	themeCh := api.SubscribeTheme()
	defer api.UnsubscribeTheme(themeCh)
	go func() {
		for effective := range themeCh {
			platform.applyThemeBackground(effective)
			uisrv.InvalidateSystemTheme()
		}
	}()

	// 配置域变更订阅：proxy / sysproxy / network 变动时异步刷新系统代理真实状态缓存。
	cfgDomCh, unsubCfgDom := api.SubscribeConfigDomain()
	defer unsubCfgDom()
	go func() {
		for dom := range cfgDomCh {
			switch dom {
			case "proxy", "sysproxy", "network":
				menuStore.SetSysProxyActual(api.SystemProxyActual())
			}
		}
	}()

	// Ctrl+C / kill 也走同一条退出路径（与 Windows 版一致）：进退出链先落盘
	// （20s 兜底）再退出，不再直接 app.Quit——保证最近一次抓包记录不丢失。
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		chain.Begin()
	}()

	if err := app.Run(); err != nil {
		log.Printf("窗口事件循环退出: %v", err)
	}
	// 注意：darwin 上 app.Run 实际不会返回（AppKit terminate 直接 exit 进程，
	// 见 Options.OnShutdown 注释），api.Shutdown 因此注册在 OnShutdown 里而不是
	// 这里 —— 这一行在 darwin 上只是形式对齐（真回到这里说明退出走了异常路径，
	// Shutdown 幂等，再跑一次无害）。
	api.Shutdown()
}

// loadStartupConfigs 载入内核的持久化配置。顺序与 Windows 壳
// cmd/desktop/main.go:129-148 对齐：LoadRules 之后紧跟 LoadBreakpoints（断点
// 配置含「启用断点」总开关与各条规则， 起 Windows 侧即在此装载），
// LoadRewriteConfig 必须在 LoadRules 之后（它内部重建规则快照，依赖已装载的
// s.rules）。desktop-mac 此前漏调 LoadBreakpoints（mac-parity KNOWN-ISSUES #3，
// 三个壳里只有 Windows cmd/desktop 调），断点相关窗口在 mac 上会拿到空配置——
// 工单 #9 补上。
//
// 装载顺序不变式的三处互为引用（改动任一处必须同步核对另外两处）：
// 本注释与函数体（mac 壳原件）、cmd/desktop/main.go:129-131（Windows 壳原件）、
// docs/code-wiki/06-桌面壳与系统集成.md §5（无窗口内核同款不变式的文档锚）。
// 不抽共享 helper：Windows 壳零变化标准否决（cmd/desktop 不改一字）。
func loadStartupConfigs(srv *proxy.Server) {
	// FUNC-10：载入上次保存的重写规则。
	srv.LoadRules()
	// ：载入断点配置（含「启用断点」总开关与各条规则）。
	srv.LoadBreakpoints()
	// 网关：独立配置文件（gateway.json）、默认**关闭**。
	srv.LoadGatewayConfig()
	// 网速限制：独立配置文件 throttle.json、默认关闭。
	srv.LoadThrottleConfig()
	// 反向代理：独立配置文件 reverse_proxy.json、默认关闭。
	srv.LoadReverseProxyConfig()
	// ：载入重写总开关与文件夹分组（必须在 LoadRules 之后）。
	srv.LoadRewriteConfig()
	// ：载入扩展拦截器（镜像 / 脚本）的配置与规则。
	srv.LoadExtRules()
	srv.LoadExtConfig()
	// ：AI 独立配置 / 改动台账 / 设备注册表（MCP「AI 独立功能」）。
	srv.LoadAIConfig()
	srv.LoadAIChanges()
	srv.LoadDevices()
	srv.InitAutoHL()
}

// acquireSingleInstance 用文件锁实现单实例。
//
// 与 Windows 的 CreateMutexW 语义一致：第二个实例先聚焦已运行的首实例
// （System Events by unix id，见 singleinstance_darwin.go），然后直接退出，
// 不去动第一个实例的端口与系统代理。
func acquireSingleInstance() (func(), bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return func() {}, true
	}
	dir := filepath.Join(home, "Library", "Application Support", "qing")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return func() {}, true
	}
	lockPath := filepath.Join(dir, "qing.lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		// 锁文件不可用时宁可放行也不阻塞启动
		return func() {}, true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		// 第二实例：把首实例拉到前台再退出（聚焦失败不影响退出语义）
		_ = f.Close()
		focusFirstInstance(lockPath)
		return func() {}, false
	}
	if err := writeLockPID(f, os.Getpid()); err != nil {
		log.Printf("写入锁文件 PID 失败（不影响单实例语义）: %v", err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, true
}

// defaultCertDir macOS 的数据目录遵循 Apple 规范：
// ~/Library/Application Support/qing/certs（证书与运行配置同根）。
func defaultCertDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Library", "Application Support", "qing", "certs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// parseAddr 与 cmd/core 保持一致：":9000" 视为回环，只有显式 0.0.0.0 才对外。
func parseAddr(addr string) (string, int) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return "127.0.0.1", 9000
	}
	if host == "" {
		host = "127.0.0.1"
	}
	var port int
	fmt.Sscanf(portStr, "%d", &port)
	if port == 0 {
		port = 9000
	}
	return host, port
}

// localAPIAddr 把服务端监听地址（如 ":9001" / "0.0.0.0:9001"）归一化为本机回环地址，供窗口加载。
func localAPIAddr(listenAddr string) string {
	host, portStr, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return "127.0.0.1:9001"
	}
	switch host {
	case "", "0.0.0.0", "::", "::0", "*":
		host = "127.0.0.1"
	}
	if portStr == "" {
		portStr = "9001"
	}
	return net.JoinHostPort(host, portStr)
}

func waitPort(addr string, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
