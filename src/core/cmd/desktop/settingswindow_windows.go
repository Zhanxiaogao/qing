//go:build windows

package main

// 独立设置窗口（需求：设置功能改为独立窗口，不影响主页面）。
//
// 为什么这样做是安全的（都基于 webview_go / webview.h 的既有能力，未改第三方库）：
//
// 1. 第二个 webview 实例就是第二个顶层窗口。webview.h 内部维护「窗口引用计数」：
// on_window_destroyed 只在计数归零时才 terminate。所以关掉设置窗口
// 不会终止主窗口，也不会提前结束消息循环。
//
// 2. run_impl 的消息循环是线程级的（GetMessageW(&msg, nullptr, 0, 0)，
// 不限定 hwnd），主窗口那一次 Run 就能服务两个窗口。
// 设置窗口**不能**再调 Run（会阻塞在第二个循环里）。
//
// 3. 窗口必须在 UI 线程创建：webview 包 init 里做了 runtime.LockOSThread。
// 因此统一用 mainWin.Dispatch(...) 派发到 UI 线程执行创建。
//
// 4. **不设 owner**（不调用 SetWindowLongPtr(GWLP_HWNDPARENT)）。
//
// 早期实现把主窗口设为 owner：好处是主窗口销毁时系统会自动带走设置窗口。
// 但代价是 —— owned window 按 Windows 规则**不占独立任务栏按钮**，
// 任务栏悬停预览与 Alt+Tab 里都看不到它（实测反馈），不像一个独立窗口。
//
// 现在改为：不设 owner，由主窗口的窗口过程在收到 WM_CLOSE 时主动关闭设置窗口
// （见 nativewindow_windows.go 的 wmClose 分支 → closeSettingsWindowNow）。
// 这样任务栏/Alt+Tab 都有独立的设置窗口，引用计数也仍能归零、进程正常退出。
//
// 5. 位置：首次居中于主窗口所在显示器的工作区；用户拖动过之后记住位置，
// 存在 %APPDATA%\qing\settings-window.json。

import (
	"qing/core/internal/i18n"
	"log"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	webview "github.com/webview/webview_go"
)

const (
	// 设置窗口的整体尺寸（含系统标题栏与边框），对齐左右分栏视觉比例。
	settingsWinW = 880
	settingsWinH = 640

	// 位置写盘的最小间隔，避免拖动过程中频繁写文件
	settingsPosSaveInterval = 1500 * time.Millisecond

	// gwlExStyle = GWL_EXSTYLE(-20)
	gwlExStyle = ^uintptr(19)
	// WS_EX_APPWINDOW：强制窗口出现在任务栏，让无 owner 的独立窗口
	// 在任务栏 / Alt+Tab 中有独立条目。
	wsExAppWindow = 0x00040000
)

var (
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procIsIconic            = user32.NewProc("IsIconic")
)

var (
	settingsWinMu   sync.Mutex
	settingsWinView webview.WebView // 持有引用，避免被 GC 回收
	settingsWinHwnd uintptr
)

// settingsWinName 是几何记忆文件名（%APPDATA%\qing\settings-window.json 的 name 部分）。
const settingsWinName = "settings-window"

// loadSettingsWinRect 读取上次记住的窗口位置；读不到时返回「默认尺寸居中」。
//
// 几何的读盘 / 自愈 / 最大化状态一律由 loadChildGeom 负责（见 windowgeom_windows.go）。
func loadSettingsWinRect(mainHwnd uintptr) (winRect, bool) {
	g, ok := loadChildGeom(settingsWinName, settingsWinW, settingsWinH, mainHwnd)
	return winRect{Left: g.X, Top: g.Y, Right: g.X + g.W, Bottom: g.Y + g.H}, ok
}

// openSettingsWindow 打开（或激活已存在的）独立设置窗口。
//
// 由主窗口页面通过 Bind("openSettingsWindow") 调用，返回值告诉前端
// 是否支持独立窗口（false 时前端回退到页面内的设置抽屉）。
// dark 为当前应用主题（用于让设置窗口的标题栏配色与主窗口一致）。
func openSettingsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	settingsWinMu.Lock()
	view, hwnd := settingsWinView, settingsWinHwnd
	settingsWinMu.Unlock()

	// 已经开着（或已隐藏缓存）→ 恢复并置前
	if view != nil && hwnd != 0 {
		if mainWin == nil {
			return focusChildWindowAndClearHover(view, hwnd)
		}
		// 本函数跑在 Bind 回调栈上，置前必须 Dispatch 回 UI 线程（见 dispatchChildFocus）。
		dispatchChildFocus(mainWin, createTokSettings, func() (webview.WebView, uintptr) {
			settingsWinMu.Lock()
			defer settingsWinMu.Unlock()
			return settingsWinView, settingsWinHwnd
		}, func() { createSettingsWindow(mainHwnd, uiURL, dark) })
		return true
	}

	// 创建必须在 UI 线程（见文件头第 3 条）
	if mainWin == nil {
		return false
	}
	if !beginWindowCreate(createTokSettings) {
		return true
	}
	enqueueWindowCreate(mainWin, createTokSettings, func() {
		createSettingsWindow(mainHwnd, uiURL, dark)
	})
	return true
}

// createSettingsWindow 真正创建窗口。**只能在 UI 线程调用**。
func createSettingsWindow(mainHwnd uintptr, uiURL string, dark bool) {
	tStart := time.Now()
	// 让设置窗口的首屏底色也跟随主题（必须在 webview.New 之前设置）。
	// 主题是打开窗口时现取的，因为用户可能刚在设置里切过主题。
	theme := "light"
	if dark {
		theme = "dark"
	}

	sw, hwnd, fromPool := acquireChildWebView(theme)
	if sw == nil {
		log.Printf("打开设置窗口失败：webview 实例创建失败")
		return
	}
	if hwnd == 0 {
		log.Printf("打开设置窗口失败：窗口句柄无效")
		sw.Destroy()
		return
	}

	// 摆好位置。此时窗口还是隐藏的 —— webview 创建窗口时不会自动显示
	// （进程开着 QING_WEBVIEW_DEFER_SHOW，见 main.go 与 third_party 的补丁），
	// 所以这里 MoveWindow 不会被用户看到，也就没有「先闪小窗再跳走」。
	placeSettingsWindow(hwnd, mainHwnd)

	sw.SetTitle(shellT(i18n.KeyShellTitleSettings))

	// 不设 owner：窗口采用系统默认层级 —— 打开时置前，用户点击主窗口/其他窗口后，
	// 被点击的窗口浮到上层（需求：层级与普通窗口一致，不永远压在主窗口之上）。
	// 任务栏/Alt+Tab 独立条目由 WS_EX_APPWINDOW 保证；
	// 主窗口关闭时由其窗口过程主动调 closeSettingsWindowNow 带走本窗口。
	// WS_EX_APPWINDOW：让窗口出现在任务栏 / Alt+Tab
	if ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle); ex != 0 {
		procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex|wsExAppWindow)
	}

	// 窗口图标：与主窗口一致地从 exe 资源取。
	// 不做这一步，标题栏左上角与任务栏会显示系统默认图标（实测反馈）。
	applyWindowIcon(hwnd, selfExePath())
	// 标题栏配色跟随应用主题，避免深色应用里突兀地出现一条浅色标题栏
	applyWindowTheme(hwnd, dark)

	// 供设置页面调用的关闭入口（走正常 WM_CLOSE，让引用计数正确递减）
	sw.Bind("settingsWinClose", func() {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	})
	// 统一绑定全部子窗打开能力，使设置页内打开 SSL/快捷键等入口与主窗一致。
	bindAllWindowOpeners(sw, mainWebView, mainHwnd, uiURL, dark)
	// 自绘标题栏
	setupChildWindowControls(sw, hwnd)
	atomic.StoreInt32(&settingsWinShownFlag, 0) // 新窗口，重置"只显示一次"开关

	settingsWinMu.Lock()
	settingsWinView = sw
	settingsWinHwnd = hwnd
	settingsWinMu.Unlock()
	registerCloseResetHook(hwnd, func(h uintptr) {
		settingsWinMu.Lock()
		if settingsWinHwnd == h {
			settingsWinView = nil
			settingsWinHwnd = 0
		}
		settingsWinMu.Unlock()
	})

	startFallback := bindChildReadyShow(sw, hwnd, "/settings", tStart, fromPool, func() {
		showSettingsWindow(hwnd)
	})
	// /settings 由 uisrv 复用 index.html，页面按路径切到「设置窗口模式」
	sw.Navigate(uiURL + "/settings")
	startFallback()

	go trackSettingsWindow(hwnd)
}

// placeSettingsWindow 摆放窗口：优先用记住的位置，否则居中于主窗口所在显示器的工作区。
func placeSettingsWindow(hwnd, mainHwnd uintptr) {
	r, _ := loadSettingsWinRect(mainHwnd)
	procMoveWindow.Call(hwnd, uintptr(r.Left), uintptr(r.Top),
		uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 1)
}

// centeredPos 计算「居中于主窗口所在显示器工作区」的左上角坐标。
// 拿不到主窗口/显示器信息时退化为 (0,0)，由系统决定（不会更糟）。
func centeredPos(mainHwnd uintptr, w, h int32) (int32, int32) {
	mon, _, _ := procMonitorFromWindow.Call(mainHwnd, monitorDefaultToNearest)
	if mon == 0 {
		return 0, 0
	}
	mi := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	ret, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	if ret == 0 {
		return 0, 0
	}
	work := mi.rcWork
	x := work.Left + (work.Right-work.Left-w)/2
	y := work.Top + (work.Bottom-work.Top-h)/2
	if x < work.Left {
		x = work.Left
	}
	if y < work.Top {
		y = work.Top
	}
	return x, y
}

// settingsWinShownFlag 保证「显示窗口」只执行一次。
var settingsWinShownFlag int32

// showSettingsWindow 显示设置窗口并置前。**只能在 UI 线程调用**。
func showSettingsWindow(hwnd uintptr) {
	if !atomic.CompareAndSwapInt32(&settingsWinShownFlag, 0, 1) {
		return
	}
	// 上次是最大化就真最大化（而不是摆到最大化矩形上），见 showChildWindowAt。
	showChildWindowAt(hwnd, settingsWinName)
}

// closeSettingsWindowNow 关闭设置窗口（若正开着）。**只能在 UI 线程调用**。
//
// 用途：主窗口的窗口过程收到 WM_CLOSE 时先调它，把设置窗口一起带走。
//
// 为什么需要：设置窗口**没有 owner**（为了在任务栏/Alt+Tab 里有独立条目），
// 所以系统不会在主窗口销毁时自动关掉它。而 webview 的窗口引用计数
// 只有两个窗口都销毁才归零 —— 若留着设置窗口，w.Run 不会返回，进程残留。
//
// 用 forceCloseChildWindow（内部 DestroyWindow）而不是 PostMessage(WM_CLOSE)：
// 起子窗口的 WM_CLOSE 被「关闭=隐藏」拦截，这里必须走强制销毁路径，
// 让 webview 的 wndproc 收到 WM_DESTROY、on_window_destroyed 正常递减引用计数。
func closeSettingsWindowNow() {
	settingsWinMu.Lock()
	hwnd := settingsWinHwnd
	settingsWinMu.Unlock()

	forceCloseChildWindow(hwnd)
}

// trackSettingsWindow 跟踪窗口位置（含最大化状态），并在窗口消失时把最后位置写盘。
//
// 为什么要轮询：webview 的关闭是「用户点 X → DestroyWindow」，
// Go 侧拿不到关闭回调（窗口销毁后窗口几何已不可读），
// 所以交给 trackChildGeom 轮询（它用 GetWindowPlacement，不是 GetWindowRect）。
func trackSettingsWindow(hwnd uintptr) {
	trackChildGeom(hwnd, settingsWinName, settingsPosSaveInterval)
	takeCloseResetHook(hwnd)

	settingsWinMu.Lock()
	if settingsWinHwnd == hwnd {
		settingsWinView = nil
		settingsWinHwnd = 0
	}
	settingsWinMu.Unlock()
}
