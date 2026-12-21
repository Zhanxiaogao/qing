//go:build windows

// 独立「AI 助手」窗口（与详情/设置窗口同构）：由主窗口页面的
// 「AI 操作…」入口触发（Bind("openAIWindow")），加载 /ai
// （页面复用 index.html，按路径切换为「AI 窗口模式」）。
//
// 层级：不设 owner，采用系统默认层级（打开时置前，点击其他窗口后可被盖住），
// 与设置/重写/详情窗口行为一致。主窗口关闭时由其窗口过程调 closeAIWindowNow 带走。
//
// 单实例：已打开则激活置顶；再次触发不会新开第二个窗口（SPEC R2-Q2）。
// 内容同步：主窗口把选中的会话（id + 方法 + URL + 状态）写入 localStorage
// （qing.ai.flowIds），本窗口通过 storage 事件跟随更新，无需额外 IPC。

package main

import (
	"qing/core/internal/i18n"
	"log"
	"sync"
	"sync/atomic"
	"time"

	webview "github.com/webview/webview_go"
)

const (
	aiPosSaveInterval = 1500 * time.Millisecond
)

var (
	aiWinMu   sync.Mutex
	aiWinView webview.WebView
	aiWinHwnd uintptr
)

// aiWinName 是几何记忆文件名（%APPDATA%\qing\ai-window.json 的 name 部分）。
const aiWinName = "ai-window"

// loadAIWinRect 读取上次记住的窗口位置；读不到时返回「默认尺寸居中」。
func loadAIWinRect(mainHwnd uintptr) (winRect, bool) {
	w, h := childDefaultSize("openAIWindow")
	minW, minH := childMinSize("openAIWindow")
	g, ok := loadChildGeom(aiWinName, w, h, minW, minH, mainHwnd)
	return winRect{Left: g.X, Top: g.Y, Right: g.X + g.W, Bottom: g.Y + g.H}, ok
}

// openAIWindow 打开（或激活已存在的）AI 助手窗口。
// 返回 false 表示当前环境不支持，前端回退为提示。
func openAIWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	aiWinMu.Lock()
	view, hwnd := aiWinView, aiWinHwnd
	aiWinMu.Unlock()

	if view != nil && hwnd != 0 {
		if mainWin == nil {
			return focusChildWindowAndClearHover(view, hwnd)
		}
		// 本函数跑在 Bind 回调栈上，置前必须 Dispatch 回 UI 线程（见 dispatchChildFocus）。
		dispatchChildFocus(mainWin, createTokAI, func() (webview.WebView, uintptr) {
			aiWinMu.Lock()
			defer aiWinMu.Unlock()
			return aiWinView, aiWinHwnd
		}, func() { createAIWindow(mainHwnd, uiURL, dark) })
		return true
	}
	if mainWin == nil {
		return false
	}
	if !beginWindowCreate(createTokAI) {
		return true
	}
	enqueueWindowCreate(mainWin, createTokAI, func() {
		createAIWindow(mainHwnd, uiURL, dark)
	})
	return true
}

func createAIWindow(mainHwnd uintptr, uiURL string, dark bool) {
	tStart := time.Now()
	theme := "light"
	if dark {
		theme = "dark"
	}

	dw, hwnd, fromPool := acquireChildWebView(theme)
	if dw == nil {
		log.Printf("打开 AI 窗口失败：webview 实例创建失败")
		return
	}
	if hwnd == 0 {
		log.Printf("打开 AI 窗口失败：窗口句柄无效")
		dw.Destroy()
		return
	}

	minW, minH := childMinSize("openAIWindow")
	setWindowMinSize(hwnd, minW, minH)

	// 摆好位置（读不到记忆时 loadAIWinRect 已给出「默认尺寸居中」的几何）。
	r, _ := loadAIWinRect(mainHwnd)
	procMoveWindow.Call(hwnd, uintptr(r.Left), uintptr(r.Top),
		uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 1)

	dw.SetTitle(shellT(i18n.KeyShellTitleAi))

	if ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle); ex != 0 {
		procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex|wsExAppWindow)
	}
	applyWindowIcon(hwnd, selfExePath())
	applyWindowTheme(hwnd, dark)

	dw.Bind("aiWinClose", func() {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	})
	// 统一绑定全部子窗打开能力，避免 AI 窗口跳转设置或其他子窗时缺宿主函数。
	bindAllWindowOpeners(dw, mainWebView, mainHwnd, uiURL, dark)
	// 自绘标题栏：去掉系统标题栏，把窗口控制函数注入页面。
	// 必须在 Navigate 之前，保证首屏脚本执行时 winMinimize 等已存在。
	setupChildWindowControls(dw, hwnd)
	atomic.StoreInt32(&aiWinShownFlag, 0)

	aiWinMu.Lock()
	aiWinView = dw
	aiWinHwnd = hwnd
	aiWinMu.Unlock()
	registerCloseResetHook(hwnd, func(h uintptr) {
		aiWinMu.Lock()
		if aiWinHwnd == h {
			aiWinView = nil
			aiWinHwnd = 0
		}
		aiWinMu.Unlock()
	})

	startFallback := bindChildReadyShow(dw, hwnd, "/ai", tStart, fromPool, func() {
		showAIWindow(hwnd)
	})
	dw.Navigate(uiURL + "/ai")
	startFallback()
	go trackAIWindow(hwnd)
}

var aiWinShownFlag int32

func showAIWindow(hwnd uintptr) {
	if !atomic.CompareAndSwapInt32(&aiWinShownFlag, 0, 1) {
		return
	}
	// 上次是最大化就真最大化（而不是摆到最大化矩形上），见 showChildWindowAt。
	showChildWindowAt(hwnd, aiWinName)
}

func closeAIWindowNow() {
	aiWinMu.Lock()
	hwnd := aiWinHwnd
	aiWinMu.Unlock()
	forceCloseChildWindow(hwnd)
}

func trackAIWindow(hwnd uintptr) {
	trackChildGeom(hwnd, aiWinName, aiPosSaveInterval)
	takeCloseResetHook(hwnd)

	aiWinMu.Lock()
	if aiWinHwnd == hwnd {
		aiWinView = nil
		aiWinHwnd = 0
	}
	aiWinMu.Unlock()
}
