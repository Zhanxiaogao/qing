// Command desktop 是 Windows 绿色版入口。
//
// 编译后为单个 exe：双击即启动抓包内核，并在原生窗口中打开界面
// （Windows 上使用系统自带的 WebView2 渲染，无需浏览器、无需外部依赖）。
//
// 交叉编译（在 Linux 上产出 Windows exe）：
//
// GOOS=windows GOARCH=amd64 CGO_ENABLED=1 \
// CC=x86_64-w64-mingw32-gcc CXX=x86_64-w64-mingw32-g++ \
// go build -ldflags "-H windowsgui -s -w" -o qing.exe ./cmd/desktop
//
// 说明：-H windowsgui 让程序成为无控制台的 GUI 程序（不弹黑框）。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	webview "github.com/webview/webview_go"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
	"qing/core/internal/uisrv"
	"qing/core/internal/webprofile"
)

const (
	proxyAddr = ":9000"
	// UI/管理 API 监听地址。i 版起绑定所有网卡（":9001"），
	// 供手机通过局域网打开「证书二维码」页面（/cert）下载根 CA；
	// 非本机来源由 uisrv 的局域网白名单中间件限制，只能访问证书页与证书下载。
	uiListenAddr = ":9001"
	// 窗口/健康检查始终走本机回环地址。
	uiLocalURL = "http://127.0.0.1:9001"
)

// mainWebView 是主窗口的 WebView 实例。
// 子窗口（脚本列表 / 编辑器 / 模板）里也要打开同族子窗口 —— webview 的创建必须调度到
// 主窗实例所在的 UI 线程，所以统一从这里取（见 bpwindows_windows.go 的 childWin.create）。
var mainWebView webview.WebView

// uiServerRef 是后端 Server 的全局引用，供「运行期才需要读配置」的窗口回调使用
// （例如子窗口之间互开时现取当前主题）。在 main 里、任何窗口 Bind 之前赋值。
var uiServerRef *uisrv.Server

// currentDarkTheme 返回当前生效主题是否为深色。
// fallback 用于 Server 还没就绪的极端早期路径，保持调用方原来的判断结果。
func currentDarkTheme(fallback bool) bool {
	if uiServerRef == nil {
		return fallback
	}
	return uiServerRef.EffectiveThemeOrDefault() != "light"
}

func main() {
	// --prewarm：仅用于让本地安全软件完成对新构建二进制的一次性扫描预热。
	// 部分安全软件对首次运行的二进制会在进程创建前同步扫描阻塞数秒，
	// 构建发布后空跑一次该参数即可避免首次正式启动时的冷启动延迟。
	// 必须放在最前面：不写启动日志、不进单实例、不建窗口、不碰系统代理。
	if len(os.Args) > 1 && os.Args[1] == "--prewarm" {
		return
	}
	// 重复双击快速探活：如果已有实例运行，直接把旧主窗带到前台并退出，
	// 避免再走一遍 AppModel COM 激活接力。
	if singleInstanceAlreadyRunning() {
		notifyAlreadyRunning()
		return
	}
	// AppModel 激活接力：本机已注册 Sparse Package 且直接双击本体 exe 时，
	// 通过 IApplicationActivationManager 以包身份重新激活自身并立刻退出，
	// 让 WebView2 全家桶全部继承包身份并在任务管理器中收纳进 qing 主分组。
	// 未注册的普通绿色版机器会直接跳过，零副作用。
	if tryRelaunchAsPackagedApp() {
		return
	}
	t0 := time.Now()
	uisrv.StartupLog("boot-start")
	// A20 单实例保护：必须是**第一条**语句 —— 早于证书管理器、抓包内核、
	// 以及任何系统代理动作。理由见 singleinstance_windows.go 的详细说明：
	// 第二个实例自己起不来却会照常走完启动流程，并在退出时把第一个实例设好的
	// 系统代理清掉（用户表现为「关掉多出来的窗口，抓包就断了」）。
	if singleInstanceTaken() {
		notifyAlreadyRunning()
		return
	}
	// 单实例检查通过后再接管崩溃输出，避免重复实例抢写或误报 crash-prev。
	uisrv.InitCrashLog()
	uisrv.ApplyDefaultMemLimit()
	// 进程树护栏：将当前进程纳入带 KILL_ON_JOB_CLOSE 的 Win32 Job Object，
	// 确保 qing 崩溃或被任务管理器强杀时，WebView2 全家桶及残留子进程全部随内核自动清理。
	// 必须在 webview.New 与后台 goroutine 之前完成；失败仅记日志、不阻断启动。
	if err := installProcessJobGuard(); err != nil {
		uisrv.StartupLog("job-object", "ok", false, "err", err.Error())
	} else {
		uisrv.StartupLog("job-object", "ok", true)
	}

	// 让 webview 创建的窗口**不要自动显示**，改由我们摆好几何、页面内容就绪后
	// 再显示（见 third_party/webview_go/libs/webview/include/webview.h 的
	// QING_WEBVIEW_DEFER_SHOW 补丁）。必须在任何 webview.New 之前设置。
	//
	// 不这么做的话：webview 创建窗口时先设 640×480 并 ShowWindow+UpdateWindow
	// （同步画一帧），用户会看到「先闪一个小窗，再跳到目标大小/位置」。
	_ = os.Setenv("QING_WEBVIEW_DEFER_SHOW", "1")

	// 同理，WebView2 子控件也先别显示：主窗口先自绘启动画面，等页面首帧
	// （页面自带同款 #bootMask）画上来再显示控件 —— 交接处两帧画面一致，
	// 不会出现「圆环消失几十毫秒」的空档（见 bootscreen_windows.go）。
	// 只对主窗口生效：New 返回后立刻改回 0，子窗口照旧由库自动显示。
	_ = os.Setenv("QING_WEBVIEW_DEFER_WIDGET", "1")

	// 证书目录：绿色软件放在 exe 同级的 certs 目录
	certDir := certsDir()

	// ============ 后端初始化（后台 goroutine）============
	// 把「证书管理器 → MITM 内核 → 配置装载 → UI 服务 → 残留代理清理/初始监听 →
	// 端口就绪」整段搬进后台 goroutine，与主线程随后的 webview.New(false) 重叠 ——
	// webview.New 内部同步泵消息直到 WebView2 就绪（冷启动可达 10s+），
	// 这段等待正是被重叠的对象。改造前是「后端全部跑完才 webview.New」的串行结构。
	//
	// 约定：goroutine 内**绝不** fatal/os.Exit（会在子 goroutine 里退出，且可能持有锁）；
	// 所有错误经 buffered channel 回传，由主线程汇合后统一 fatal。
	// 各阶段时刻在 goroutine 内取 time.Since(t0)，随结果一起回传供启动日志使用。
	type backendResult struct {
		api        *uisrv.Server
		err        error
		tCert      int64
		tProxyNew  int64
		tLoads     int64
		tUisrvNew  int64
		tRecover   int64
		tListen    int64
		tUIServer  int64
		tWaitReady int64
		tDone      int64 // 后端 goroutine 全部完成时刻（相对 t0，ms）
	}
	ch := make(chan backendResult, 1)
	go func() {
		var r backendResult

		// 1) 启动证书管理器
		cm, err := certmgr.NewManager(certDir)
		if err != nil {
			r.err = fmt.Errorf("初始化证书失败: %w", err)
			ch <- r
			return
		}
		r.tCert = time.Since(t0).Milliseconds()

		// 2) 启动 MITM 抓包内核
		srv := proxy.New(proxyAddr, cm)
		r.tProxyNew = time.Since(t0).Milliseconds()
		// ：监视 hosts 文件变化 ⇒ 清上游闲置连接（否则改 hosts 后仍打到旧地址）。
		// 见 internal/proxy/hostswatch.go。只读监视，不改任何系统状态。
		srv.StartHostsWatch("", 0)
		// FUNC-10：载入上次保存的重写规则
		srv.LoadRules()
		// ：载入断点配置（含「启用断点」总开关与各条规则）
		srv.LoadBreakpoints()
		// 网关：与断点同款 —— 独立配置文件（gateway.json）、
		// 默认**关闭**（新功能，老机器上没这个文件，默认开会突然改变用户流量行为）。
		srv.LoadGatewayConfig()
		// 网速限制：与网关同款 —— 独立配置文件 throttle.json、
		// 默认关闭（老机器没这个文件，默认开会突然拖慢用户流量）。
		srv.LoadThrottleConfig()
		// 反向代理：独立配置文件 reverse_proxy.json、默认关闭。
		srv.LoadReverseProxyConfig()
		// ：载入重写总开关与文件夹分组。
		// 必须放在 LoadRules 之后：它内部会重建规则快照（总开关关时要清空），
		// 而重建依赖 s.rules 已装载。
		srv.LoadRewriteConfig()
		// ：载入扩展拦截器（镜像 / 脚本）的配置与规则。
		srv.LoadExtRules()
		srv.LoadExtConfig()
		// ：AI 独立配置 / 改动台账 / 设备注册表（MCP「AI 独立功能」）。
		srv.LoadAIConfig()
		srv.LoadAIChanges()
		srv.LoadDevices()
		// 自动高亮规则：把磁盘上的配置读进原子快照（见 internal/proxy/autohl.go）。
		srv.InitAutoHL()
		r.tLoads = time.Since(t0).Milliseconds()

		// 3) 启动内嵌 UI + 管理 API（同一端口，UI 与 API 同源）
		api := uisrv.New(srv, cm, uisrv.Config{
			ProxyType:   "http",
			ListenIP:    "127.0.0.1",
			Port:        9000,
			AutoDecrypt: true,   // 默认开启自动解密
			Theme:       "dark", // 默认深色（可在设置中改为浅色/跟随系统）
			// 需求3：是否启动即抓包由「自动调试」决定（默认关闭）。
			// 这里的 Capturing 只是"无配置文件时"的初值，New 会按 autoDebug 覆盖。
			Capturing:            false,
			AutoDebug:            false,
			EnforceCertTrustGate: true,
		})
		r.tUisrvNew = time.Since(t0).Milliseconds()
		// 「另存为」桥：桌面壳有窗口线程 ⇒ 注册系统对话框实现；
		// 无窗口内核（cmd/core）不注册 ⇒ /api/savefile 回 501（前端提示「仅桌面版支持导出」）。
		uisrv.SetSaveFileHook(newSaveFileHook())
		// 「打开文件」桥：导入会话文件时用系统对话框（可多选），同 savefile 同构。
		uisrv.SetOpenFileHook(newOpenFileHook())
		// 「在资源管理器中定位」桥：导出成功后 toast 的「打开文件夹」。
		uisrv.SetRevealHook(newRevealHook())
		// 「选择文件夹 / 文件」桥：设置里的路径输入点一下就选。
		// 与上面两个同构：桌面壳注册实现，无窗口内核不注册 ⇒ 501 ⇒ 前端不画按钮。
		uisrv.SetPickHook(newPickHook())
		// 「界面字体」枚举桥：设置里可选本机系统字体（GDI 枚举，
		// 见 fontlist_windows.go）。同构：内核/浏览器模式不注册 ⇒ 501 ⇒ 前端回退精选列表。
		uisrv.SetFontListHook(newFontListHook())
		// 代理端口直连入口：手机访问 http://<抓包IP>:<抓包端口>/ 直接回证书安装页
		srv.SetDirectHandler(api.CertPortalHandler())
		// 0) 启动兜底（jfix4/jfix6）：仅清理「指向上次抓包端口」的残留系统代理——
		// 这通常是进程崩溃来不及执行 Shutdown 留下的（ProxyEnable=1 但端口已死，
		// WebView2 启动后会整体断网）。必须按持久化端口精确匹配：FlClash 等常驻
		// 代理也指向本机（如 127.0.0.1:7890），宽松清理会把它误清导致用户断网。
		//
		// jfix6：额外传入配置里的 listenIP。原实现只认「当前网卡 IP」，
		// 配置的监听 IP（如 192.168.1.100）一旦不再是本机网卡地址，残留代理就认不出来、
		// 清不掉，于是界面首屏被导去死端口 → 一启动就白屏/报错。
		//
		// （P2-2）改为走 api.RecoverStaleSystemProxy：优先用「上次写进注册表的原文」
		// 精确认领。旧路径只在"那个端口上没人监听"时才清，端口一旦被无关程序占用，
		// 残留就永远清不掉。精确匹配不看端口存活，且对不上时仍退回旧判据，行为不倒退。
		// （清理逻辑整体收敛到 uisrv 内，本文件不再直接依赖 sysops。）
		//
		// 提速（本轮）：该步骤移出关键路径 —— 它是冷启动第二耗时项（实测约 1.9s），
		// 现在与 webview.New 的 WebView2 就绪等待重叠，不再串行拖慢首屏。
		api.RecoverStaleSystemProxy()
		r.tRecover = time.Since(t0).Milliseconds()
		// 启动是否抓包由配置中的「自动调试」开关决定（默认关闭 → 不监听端口，
		// 界面进入暂停态，用户手动点「调试」后才由 POST /api/capturing 拉起监听）。
		api.ApplyInitialListen()
		api.StartAIScheduler() // AI 定时任务调度器（幂等）
		r.tListen = time.Since(t0).Milliseconds()
		srv.AddSelfAddr(uiListenAddr)
		api.SetAPIAddr(strings.TrimPrefix(uiLocalURL, "http://"))
		api.StartLANDiscovery()
		uiServer := &http.Server{
			Addr:              uiListenAddr,
			Handler:           api.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
		go func() {
			if err := uiServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				log.Printf("UI 服务启动失败: %v", err)
			}
		}()
		r.tUIServer = time.Since(t0).Milliseconds()

		// 等待 UI 端口就绪
		waitReady(uiLocalURL + "/api/health")
		r.tWaitReady = time.Since(t0).Milliseconds()

		r.api = api
		r.tDone = time.Since(t0).Milliseconds()
		ch <- r
	}()

	// ============ 主线程：WebView2 环境准备 ============
	// 以下三件事配置 WebView2 的运行环境 / 用户数据目录，**必须在 webview.New 之前**、
	// 且必须在主线程完成（环境变量要被 webview.New 同步泵消息阶段创建的浏览器进程继承）。
	// 4a) 让 WebView2 完全不走系统代理（详见 disableWebViewProxy 的说明）。
	disableWebViewProxy()
	// 4a-2) 让 WebView2 的首屏底色跟随当前主题。
	// 不这么做的话，深色主题下窗口显示那一瞬间会「黑 → 白 → 深色内容」闪一下
	// （见 third_party 的 QING_WEBVIEW_BG 补丁）。同样必须在 New 之前设置。
	//
	// 注意：此刻后端 goroutine 才刚起步、api 尚未构建，因此这里用 initialEffectiveTheme
	// 直接读配置，语义与 api.EffectiveThemeOrDefault 的启动态一致（见该函数注释）。
	bootTheme := initialEffectiveTheme(certDir)
	setWebViewBackground(bootTheme)
	// 主窗 WebView2 背景先透明：控件刚显示、页面还没画出第一帧时，
	// 让下面自绘的启动画面继续可见，避免露一帧空白。
	_ = os.Setenv("QING_WEBVIEW_BG_ALPHA", "0")
	// 4a-3) 启动画面：不再起独立 splash 小窗，改成「主窗口提前显示 + 客户区自绘」。
	// 回调在 webview_create 内部、原生窗口刚创建时执行（此时 WebView2 还没初始化，
	// 但 embed 会同步泵消息，所以自绘与定时器都正常）。先摆几何再显示，
	// 用户看到的第一帧就是记忆里的大窗口；画面与页面 #bootMask 同款。
	webview.SetWindowCreatedHandler(func(hwnd uintptr) {
		installBootScreen(hwnd, bootTheme)
	})
	tSplash := time.Since(t0).Milliseconds()
	// 4b) 创建窗口前先「认领」旧的 WebView2 用户数据目录：
	// webview 按 exe 文件名生成该目录（%APPDATA%\<exe名>），改名后新目录是空的，
	// 用户的历史批次/列宽/布局等 localStorage 会读不到（文件其实还在旧目录里）。
	adoptWebViewProfile()

	// 4c) 打开原生窗口（WebView2）—— 与上面的后端 goroutine **并发**执行。
	// webview.New 内部同步泵消息直到 WebView2 就绪；这段时间后端初始化在并行跑。
	w := webview.New(false)
	mainWebView = w
	// 主窗之后才创建的子窗口照旧不透明。
	_ = os.Setenv("QING_WEBVIEW_BG_ALPHA", "255")
	// 主窗口的子控件已按上面的开关延后显示；后续窗口照旧自动显示。
	_ = os.Setenv("QING_WEBVIEW_DEFER_WIDGET", "0")
	tWebviewNew := time.Since(t0).Milliseconds()
	// 4c-1) 上报「关闭 WebView2 自动填充」的结果（见 third_party/webview_go 的
	// disable_autofill 补丁）。壳层是无控制台的 windowsgui，log.Printf 会被丢弃，
	// 所以走 startup.log 这个已有出口 —— 否则真机上无从判断该设置到底生效没有。
	// bit0=常规自动填充已关（消除 Edge「保存的信息」下拉），bit1=密码回填已关。
	// state=-1 表示非 Windows 后端或窗口未创建；0 表示老运行时取不到接口。
	afState := webview.AutofillState()
	uisrv.StartupLog("webview2-autofill",
		"state", afState, "general", afState&1 != 0, "password", afState&2 != 0)
	// ：抹掉浏览器痕迹的回读结果（见 third_party/webview_go 的
	// strip_browser_traces / recheck_browser_traces 补丁）。
	// ⚠ 这里记的是**导航前**的值；官方文档说这类设置在 NavigationStarting 之后
	// 要到下次顶层导航才生效 ⇒ 真值看 firstPaint 钩子里那次（phase=post-nav）。
	btPre := webview.BrowserTracesState()
	uisrv.StartupLog("webview2-traces", "phase", "pre-nav", "state", btPre,
		"ctxMenuOff", btPre&1 != 0, "errPageOff", btPre&2 != 0,
		"accelOff", btPre&4 != 0, "zoomOff", btPre&8 != 0,
		"pinchOff", btPre&16 != 0, "swipeOff", btPre&32 != 0)
	defer w.Destroy()
	hwnd := uintptr(w.Window())

	// ============ 汇合后端 ============
	// webview.New 返回后等待后端 goroutine 结束；错误统一在主线程 fatal（先销毁窗口）。
	be := <-ch
	tJoin := time.Since(t0).Milliseconds()
	if be.err != nil {
		w.Destroy()
		fatal("启动后端失败", be.err)
	}
	api := be.api
	uiServerRef = api
	uisrv.RegisterMemStatsProvider("desktop", desktopMemStats)
	uisrv.SetBreakpointPrewarmHook(func(wantReq, wantResp bool) {
		syncBreakpointPrewarm(w, hwnd, uiLocalURL, wantReq, wantResp)
	})

	// 启动画面生命周期：**保留到「页面画出第一帧」再撤**（而不是窗口一显示就撤）。
	// 前端在首帧 rAF 时 POST 一个 firstPaint 标记，这里收到即撤；另设兜底定时器，
	// 页面万一不报（JS 出错等）也不会把「正在启动…」留在屏幕上。
	uisrv.SetBootHook(func(_ string, marks map[string]float64) {
		if _, ok := marks["firstPaint"]; ok {
			// ：主窗口显示后也压一次可能残留的 :hover。
			// 现在只在启动首帧用；以后做「关闭后收进托盘、再唤回」时，
			// 唤回路径复用同一个 window.__qingStaleHover 即可。
			//
			// ⚠ 本回调由 uisrv 的 HTTP handler goroutine 触发，不是 UI 线程：
			// Eval 必须在 UI 线程执行（webview 的 eval_impl 不 dispatch），
			// 否则跨线程调 COM 会被吞掉、脚本永不执行。
			w.Dispatch(func() {
				w.Eval("window.__qingStaleHover && window.__qingStaleHover()")
			})
			// ：导航完成后复核浏览器痕迹设置（官方文档：这类设置
			// 要到下次顶层导航才生效 ⇒ 此刻回读的才是**真值**）。
			bt := webview.BrowserTracesState()
			uisrv.StartupLog("webview2-traces", "phase", "post-nav", "state", bt,
				"ctxMenuOff", bt&1 != 0, "errPageOff", bt&2 != 0,
				"accelOff", bt&4 != 0, "zoomOff", bt&8 != 0,
				"pinchOff", bt&16 != 0, "swipeOff", bt&32 != 0)
			// 主窗首帧完成后错峰后台预热 1 个通用子窗挂起空壳（+15~35MB）与断点执行器窗口。
			scheduleChildShellWarmup(w, 1200*time.Millisecond)
			wantReq, wantResp := api.BreakpointPrewarmNeeds()
			scheduleStartupBreakpointPrewarm(w, hwnd, uiLocalURL, wantReq, wantResp)
		}
		if _, ok := marks["bootMaskHidden"]; ok {
			uisrv.StartupLog("boot", "splashClosedBy", "bootMaskHidden")
			finishBootScreen(hwnd)
		}
	})
	time.AfterFunc(2500*time.Millisecond, func() { finishBootScreen(hwnd) })

	w.SetTitle("qing")

	// 恢复上次的窗口几何（位置 / 大小 / 最大化状态）。
	// 此刻窗口还是隐藏的（QING_WEBVIEW_DEFER_SHOW），所以这里只摆几何；
	// 最大化要留到真正显示时再应用 —— ShowWindow(SW_MAXIMIZE) 会顺带显示窗口。
	restoreMainWindowGeom(w, hwnd)
	// 窗口类背景刷 = 当前主题色：消除「窗口已显示、WebView2 还没画上第一帧」时的黑闪
	setWindowClassBackground(hwnd, webViewBgHex(api.EffectiveThemeOrDefault()))

	// 自定义标题栏：移除系统标题栏，标题栏改由页面绘制
	// （左侧菜单 + 居中标题 + 右侧最小化/最大化/关闭按钮）。
	// 必须在 Navigate 之前完成 Bind，页面首屏脚本执行时才能拿到原生函数。
	setupWindowControls(w, hwnd)

	// 统一绑定全部独立窗口打开与断点激活函数（必须在 Navigate 之前 Bind）。
	// 详见 winbinds_windows.go，与各子窗口共用同一套绑定集合。
	bindAllWindowOpeners(w, w, hwnd, uiLocalURL, api.EffectiveThemeOrDefault() != "light")
	tBinds := time.Since(t0).Milliseconds()

	// 关于窗口显示时机：早期实现是「等页面就绪回调后再显示」，但 WebView2 冷启动
	// 加上页面初始化要几百毫秒，用户双击后会觉得「点了没反应」。
	// 现在改为 Navigate 之后立即显示 —— 页面自带启动遮罩（#bootMask，纯 CSS），
	// 所以用户看到的是「窗口立刻出现 + 居中加载动画」，内容就绪后遮罩淡出。

	w.Navigate(uiLocalURL + "/")
	tNav := time.Since(t0).Milliseconds()

	// 立即显示窗口 —— 由 Go 侧负责，**不依赖 webview 库内部的任何路径**。
	//
	// 曾经把「显示窗口」放在库的 embed 里，而那个函数有一串提前返回，
	// 一旦中途 return 就再没有东西显示窗口（进程活着、窗口永不出现，
	// 用户表现为「双击没反应」—— 实测事故）。这类"必须发生"的动作不能挂在
	// 可能被跳过的分支上。
	//
	// showMainWindow 只负责把主窗带到前台；窗口本身在 WebView2 就绪前就由
	// installBootScreen 显示，并在客户区自绘启动画面（主题底色 + 圆环 + 文案）。
	// 页面首帧（firstPaint）到达后由 finishBootScreen 撤掉自绘；此时 WebView2
	// 子控件已盖满客户区，交接无空隙、无白闪。
	showMainWindow(hwnd)
	tShow := time.Since(t0).Milliseconds()

	// 启动分段计时汇总：写一行 boot，便于定位「启动慢在哪」。
	// 提速（本轮）后的关键指标：total ≈ max(backendDone, webviewNew) + 尾段（binds/nav/show），
	// 而不是 backendDone 与 webviewNew 相加。两者接近即说明后端初始化与 WebView2 创建真的重叠了。
	uisrv.StartupLog("boot",
		"total", time.Since(t0).Milliseconds(),
		"backendDone", be.tDone, "webviewNew", tWebviewNew, "join", tJoin,
		"binds", tBinds, "nav", tNav, "show", tShow,
		"bootScreen", tSplash,
		"cert", be.tCert, "proxyNew", be.tProxyNew, "loads", be.tLoads,
		"uisrvNew", be.tUisrvNew, "recoverProxy", be.tRecover, "listen", be.tListen,
		"uiServer", be.tUIServer, "waitReady", be.tWaitReady)

	// 5) 窗口边框跟随主题。
	// PERF-8 优化：原实现每 800ms 轮询一次配置，既浪费 CPU 又有最多 0.8s 延迟。
	// 改为订阅主题变化事件：界面或系统主题一变，立刻收到通知并更新窗口边框。
	applyWindowTheme(hwnd, api.EffectiveThemeOrDefault() != "light")
	// 需求②：把窗口标题栏/任务栏图标设为 exe 自带的图标资源，
	// 避免 webview 默认使用 Windows 通用图标，做到与应用图标完全一致。
	applyWindowIcon(hwnd, selfExePath())
	themeCh := api.SubscribeTheme()
	defer api.UnsubscribeTheme(themeCh)
	go func() {
		for effective := range themeCh {
			dark := effective != "light"
			// 主题改变后新开的子窗口要拿到新底色：QING_WEBVIEW_BG 在每次
			// webview.New → embed 时读取，只改一次会一直沿用启动时的值。
			setWebViewBackground(effective)
			setWindowClassBackground(hwnd, webViewBgHex(effective))
			// 丢掉系统明暗的 2s 缓存：否则紧随其后的新子窗口可能按旧值取底色。
			uisrv.InvalidateSystemTheme()
			// 同步主窗与全部已登记存活子窗的原生标题栏/边框，并通知可见窗口复核内核主题。
			applyWindowTheme(hwnd, dark)
			for _, wh := range listWindowHwnds() {
				if alive, _, _ := procIsWindow.Call(wh); alive == 0 {
					continue
				}
				if wh != hwnd {
					applyWindowTheme(wh, dark)
				}
				if vis, _, _ := procIsWindowVisible.Call(wh); vis != 0 {
					postWindowEval(wh, "typeof syncThemeFromKernel==='function'&&syncThemeFromKernel()")
				}
			}
			invalidateChildPoolTheme(effective)
		}
	}()

	// 支持 Ctrl+C 退出（仅调试时有效）
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() { <-sig; w.Terminate() }()

	// 跟踪窗口几何：位置/大小/最大化状态一变就落盘，供下次启动恢复
	go trackMainWindowGeom(hwnd, mainWinGeomName)

	w.Run() // 阻塞直到窗口关闭
	uisrv.StartupLog("close", "ev", "run-return", "dt", closeElapsedMS())

	// 正常退出：停止抓包监听，并仅清理「指向本程序抓包端口」的系统代理
	// （jfix2：兼容局域网 IP / socks= / 多协议写法；不误伤同机其他代理软件）。
	// 若进程崩溃来不及执行，下次启动时 ResetOwnedSystemProxy 会按本端口兜底清掉残留。
	api.Shutdown()
	uisrv.StartupLog("close", "ev", "shutdown-done", "dt", closeElapsedMS())
}

// selfExePath 返回当前可执行文件的绝对路径。
// 用于让窗口从 exe 自身加载图标资源，保证绿色版被复制/改名后依然取到正确图标。
func selfExePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// webViewBgHex 返回主题对应的页面底色，取值与 index.html 的 --bg 保持一致
// （深色 #2b2b2b / 浅色 #ffffff）。
func webViewBgHex(effectiveTheme string) string {
	if effectiveTheme == "light" {
		return "ffffff"
	}
	return "2b2b2b"
}

// setWebViewBackground 让 WebView2 的首屏底色跟随主题（**必须在创建窗口前调用**）。
//
// 目的：窗口采用「页面内容就绪后才显示」的策略，但显示的那一瞬间 WebView2 仍可能
// 还没把首帧推上屏。底色若与页面不一致（尤其在深色主题下默认是白的），用户就会
// 看到「黑 → 白 → 深色内容」的闪烁。对齐底色后，即使抢跑也看不出接缝。
func setWebViewBackground(effectiveTheme string) {
	_ = os.Setenv("QING_WEBVIEW_BG", webViewBgHex(effectiveTheme))
}

// initialEffectiveTheme 在「后端（uisrv.New）尚未构建」时，从配置文件里探出启动瞬间
// 实际生效的明暗主题，供创建 WebView2 之前设置首屏底色（QING_WEBVIEW_BG）。
//
// 为什么需要它：提速（本轮）后 webview.New 与后端初始化并发执行，调用
// setWebViewBackground 时 api 还不存在，拿不到 api.EffectiveThemeOrDefault。
// 本函数直接读配置，语义与该方法的**启动态**一致：启动时 cfg.EffectiveTheme 尚未被
// 前端回写（loadConfig 也不恢复它），故等价于「cfg.Theme == "light" → light，否则 dark」。
//
// 候选路径与 uisrv.chooseConfigPath 的取值顺序一致（QING_CONFIG_DIR > 全局
// 都没有则返回出厂默认 dark。
func initialEffectiveTheme(certDir string) string {
	for _, p := range initialConfigCandidates(certDir) {
		data, err := os.ReadFile(p)
		if err != nil {
			continue // 该候选不存在 → 试下一个（对应 chooseConfigPath 的迁移回退）
		}
		var probe struct {
			Theme string `json:"theme"`
		}
		if json.Unmarshal(data, &probe) != nil {
			return "dark" // 文件存在但损坏 → 内核 loadConfig 静默保留默认（dark）
		}
		if probe.Theme == "light" {
			return "light"
		}
		// theme=system：必须读 Windows 的应用外观，否则浅色系统上首屏仍是近黑（黑底根因）。
		return uisrv.ResolveThemeMode(probe.Theme)
	}
	return "dark" // 无任何配置文件（首次运行）→ 深色默认
}

// initialConfigCandidates 返回读取主题时的配置文件候选路径（按优先级）。
// 顺序与 internal/uisrv 的 chooseConfigPath 保持一致，避免与内核实际读取的位置漂移。
func initialConfigCandidates(certDir string) []string {
	if td := strings.TrimSpace(os.Getenv("QING_CONFIG_DIR")); td != "" {
		return []string{filepath.Join(td, "config.json")}
	}
	var out []string
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		out = append(out,
			filepath.Join(dir, "qing", "config.json"),
		)
	}
	if certDir != "" {
		out = append(out, filepath.Join(certDir, "config.json"))
	}
	return out
}

// certsDir 返回 exe 同级的 certs 目录，保证绿色软件可随包携带。
func certsDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "./certs"
	}
	dir := dir(exe)
	return dir + string(os.PathSeparator) + "certs"
}

func dir(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[:i]
		}
	}
	return "."
}

// localHTTPClient 用于访问本机管理 API —— 显式禁用代理。
//
// Go 的默认 Transport 会读 HTTP_PROXY / HTTPS_PROXY 等环境变量，一旦环境里存在
// 一个不可用的代理，连 127.0.0.1 的请求也会被导过去而失败。本程序只访问本机回环，
// 永远不需要代理，所以这里写死 Proxy=nil。
var localHTTPClient = &http.Client{
	Timeout:   3 * time.Second,
	Transport: &http.Transport{Proxy: nil},
}

func waitReady(url string) {
	// 轮询粒度 15ms（原 60ms）：减少「UI 就绪」被四舍五入掉的空等；
	// 迭代数相应放大到 200，保持总超时 ≈ 3s（语义不变）。
	for i := 0; i < 200; i++ {
		resp, err := localHTTPClient.Get(url)
		if err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
}

// disableWebViewProxy 让 WebView2（也就是界面自身）彻底不走系统代理。
//
// 为什么必须这么做（实测故障链）：
// 1. 程序勾选「配置回环」时把 ProxyOverride 写成 `<-loopback>`，含义是
// **连 127.0.0.1 的流量也走代理**（为了能抓本机服务，是刻意设计）。
// 2. 可界面自己就住在 http://127.0.0.1:9001，同样属于回环流量。
// 3. 于是只要系统代理还指向一个**不可用的地址**（抓包未开启、监听没起来、
// 或者机器上别家代理挂了），界面的首屏请求就会被导去死端口 →
// WebView2 直接渲染出 Chromium 的报错页，表现为「一启动就白屏/报错」。
//
// 给浏览器进程加 --no-proxy-server 后，界面与系统代理彻底解耦：无论代理在不在、
// 通不通，界面永远直连本机 9001 —— 效果等同于原生应用。
//
// 注意：只影响 WebView2 这一个浏览器进程；本程序作为抓包代理对**其他程序**的
// 代理能力完全不受影响。已存在同名环境变量时只追加，不覆盖（保留用户自己的
// 调试参数，例如 --remote-debugging-port）。
func disableWebViewProxy() {
	const key = "WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS"
	flags := []string{
		"--no-proxy-server",
		"--no-first-run",
		"--disable-background-networking",
		"--disable-sync",
		"--disable-extensions",
		"--disable-component-update",
	}

	cur := strings.TrimSpace(os.Getenv(key))
	for _, flag := range flags {
		if strings.Contains(cur, flag) {
			continue
		}
		if cur == "" {
			cur = flag
		} else {
			cur += " " + flag
		}
	}
	_ = os.Setenv(key, cur)
}

func fatal(msg string, err error) {
	log.Fatalf("%s: %v", msg, err)
	_ = fmt.Sprint() // 保持 fmt 引用
}

// adoptWebViewProfile 在创建 WebView2 窗口之前，认领旧的用户数据目录。
//
// 为什么需要：webview 按 exe 文件名生成用户数据目录（%APPDATA%\<exe名>），
// 界面的 localStorage（历史批次、列宽、布局、快捷键、主题、代码配色）
// 全存在那里。改一次 exe 名就等于换一个空目录，用户数据会「看起来全丢了」。
//
// 失败只记日志、不影响启动：最坏情况退化为全新目录（等同首次运行）。
func adoptWebViewProfile() {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return // 非 Windows，无此机制
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	plan, err := webprofile.Ensure(appData, filepath.Base(exe))
	if err != nil {
		log.Printf("认领旧 WebView2 用户数据目录失败: %v", err)
		return
	}
	switch plan.Action {
	case "adopt":
		src := filepath.Base(plan.Source.Dir)
		reason := "最后使用 " + plan.Source.ModTime.Format("2006-01-02 15:04")
		if plan.Source.HasHistory {
			reason = "含历史批次，" + reason
		}
		log.Printf("已认领旧浏览器数据目录: %s -> %s（%s）",
			src, filepath.Base(plan.CurrentDir), reason)
	case "first-run":
		log.Printf("未发现可认领的旧浏览器数据目录，按首次运行处理")
	}
}
