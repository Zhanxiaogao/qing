//go:build windows

// 独立重写规则窗口（与设置窗口同构）：由主窗口页面通过 Bind("openRewriteWindow")
// 调用，加载 /rewrite（页面复用 index.html，按路径切换为「重写窗口模式」）。
//
// 层级：不设 owner，采用系统默认层级（打开时置前，点击其他窗口后可被盖住），
// 与设置窗口行为一致。主窗口关闭时由其窗口过程调 closeRewriteWindowNow 带走。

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
	rewritePosSaveInterval = 1500 * time.Millisecond
)

var (
	rewriteWinMu   sync.Mutex
	rewriteWinView webview.WebView
	rewriteWinHwnd uintptr
)

// rewriteWinName 是几何记忆文件名（%APPDATA%\qing\rewrite-window.json 的 name 部分）。
const rewriteWinName = "rewrite-window"

// loadRewriteWinRect 读取上次记住的窗口位置；读不到时返回「默认尺寸居中」。
func loadRewriteWinRect(mainHwnd uintptr) (winRect, bool) {
	w, h := childDefaultSize("openRewriteWindow")
	minW, minH := childMinSize("openRewriteWindow")
	g, ok := loadChildGeom(rewriteWinName, w, h, minW, minH, mainHwnd)
	return winRect{Left: g.X, Top: g.Y, Right: g.X + g.W, Bottom: g.Y + g.H}, ok
}

// openRewriteWindow 打开（或激活已存在的）重写规则窗口。
// 返回 false 表示当前环境不支持，前端回退为提示。
func openRewriteWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	rewriteWinMu.Lock()
	view, hwnd := rewriteWinView, rewriteWinHwnd
	rewriteWinMu.Unlock()

	if view != nil && hwnd != 0 {
		if mainWin == nil {
			return focusChildWindowAndClearHover(view, hwnd)
		}
		// 本函数跑在 Bind 回调栈上，置前必须 Dispatch 回 UI 线程（见 dispatchChildFocus）。
		dispatchChildFocus(mainWin, createTokRewrite, func() (webview.WebView, uintptr) {
			rewriteWinMu.Lock()
			defer rewriteWinMu.Unlock()
			return rewriteWinView, rewriteWinHwnd
		}, func() { createRewriteWindow(mainHwnd, uiURL, dark) })
		return true
	}
	if mainWin == nil {
		return false
	}
	if !beginWindowCreate(createTokRewrite) {
		return true
	}
	enqueueWindowCreate(mainWin, createTokRewrite, func() {
		createRewriteWindow(mainHwnd, uiURL, dark)
	})
	return true
}

func createRewriteWindow(mainHwnd uintptr, uiURL string, dark bool) {
	tStart := time.Now()
	theme := "light"
	if dark {
		theme = "dark"
	}

	rw, hwnd, fromPool := acquireChildWebView(theme)
	if rw == nil {
		log.Printf("打开重写窗口失败：webview 实例创建失败")
		return
	}
	if hwnd == 0 {
		log.Printf("打开重写窗口失败：窗口句柄无效")
		rw.Destroy()
		return
	}

	minW, minH := childMinSize("openRewriteWindow")
	setWindowMinSize(hwnd, minW, minH)

	// 摆好位置（读不到记忆时 loadRewriteWinRect 已给出「默认尺寸居中」的几何）。
	r, _ := loadRewriteWinRect(mainHwnd)
	procMoveWindow.Call(hwnd, uintptr(r.Left), uintptr(r.Top),
		uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 1)

	rw.SetTitle(shellT(i18n.KeyShellTitleRewrite))

	if ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle); ex != 0 {
		procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex|wsExAppWindow)
	}
	applyWindowIcon(hwnd, selfExePath())
	applyWindowTheme(hwnd, dark)

	rw.Bind("rewriteWinClose", func() {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	})
	// 统一绑定全部子窗打开能力（含重写详情、变量助手、修改助手等）。
	bindAllWindowOpeners(rw, mainWebView, mainHwnd, uiURL, dark)
	// 自绘标题栏
	setupChildWindowControls(rw, hwnd)
	atomic.StoreInt32(&rewriteWinShownFlag, 0)

	rewriteWinMu.Lock()
	rewriteWinView = rw
	rewriteWinHwnd = hwnd
	rewriteWinMu.Unlock()
	registerCloseResetHook(hwnd, func(h uintptr) {
		rewriteWinMu.Lock()
		if rewriteWinHwnd == h {
			rewriteWinView = nil
			rewriteWinHwnd = 0
		}
		rewriteWinMu.Unlock()
	})

	startFallback := bindChildReadyShow(rw, hwnd, "/rewrite", tStart, fromPool, func() {
		showRewriteWindow(hwnd)
	})
	rw.Navigate(uiURL + "/rewrite")
	startFallback()
	go trackRewriteWindow(hwnd)
}

var rewriteWinShownFlag int32

func showRewriteWindow(hwnd uintptr) {
	if !atomic.CompareAndSwapInt32(&rewriteWinShownFlag, 0, 1) {
		return
	}
	// 上次是最大化就真最大化（而不是摆到最大化矩形上），见 showChildWindowAt。
	showChildWindowAt(hwnd, rewriteWinName)
}

func closeRewriteWindowNow() {
	rewriteWinMu.Lock()
	hwnd := rewriteWinHwnd
	rewriteWinMu.Unlock()
	forceCloseChildWindow(hwnd)
}

func trackRewriteWindow(hwnd uintptr) {
	trackChildGeom(hwnd, rewriteWinName, rewritePosSaveInterval)
	takeCloseResetHook(hwnd)

	rewriteWinMu.Lock()
	if rewriteWinHwnd == hwnd {
		rewriteWinView = nil
		rewriteWinHwnd = 0
	}
	rewriteWinMu.Unlock()
}
