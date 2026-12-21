//go:build windows

// 独立会话详情窗口（与设置/重写窗口同构）：由主窗口页面的详情右键菜单
// 「新窗口打开」触发（Bind("openDetailWindow")），加载 /detail
// （页面复用 index.html，按路径切换为「详情窗口模式」）。
//
// 层级：不设 owner，采用系统默认层级（打开时置前，点击其他窗口后可被盖住），
// 与设置/重写窗口行为一致。主窗口关闭时由其窗口过程调 closeDetailWindowNow 带走。
//
// 内容同步：主窗口把当前选中的会话 id 写入 localStorage（qing.detail.flowId），
// 本窗口通过 storage 事件跟随切换，无需额外 IPC。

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
	detailPosSaveInterval = 1500 * time.Millisecond
)

var (
	detailWinMu   sync.Mutex
	detailWinView webview.WebView
	detailWinHwnd uintptr
)

// detailWinName 是几何记忆文件名（%APPDATA%\qing\detail-window.json 的 name 部分）。
const detailWinName = "detail-window"

// loadDetailWinRect 读取上次记住的窗口位置；读不到时返回「默认尺寸居中」。
func loadDetailWinRect(mainHwnd uintptr) (winRect, bool) {
	w, h := childDefaultSize("openDetailWindow")
	minW, minH := childMinSize("openDetailWindow")
	g, ok := loadChildGeom(detailWinName, w, h, minW, minH, mainHwnd)
	return winRect{Left: g.X, Top: g.Y, Right: g.X + g.W, Bottom: g.Y + g.H}, ok
}

// openDetailWindow 打开（或激活已存在的）会话详情窗口。
// 返回 false 表示当前环境不支持，前端回退为提示。
func openDetailWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	detailWinMu.Lock()
	view, hwnd := detailWinView, detailWinHwnd
	detailWinMu.Unlock()

	if view != nil && hwnd != 0 {
		if mainWin == nil {
			return focusChildWindowAndClearHover(view, hwnd)
		}
		// 本函数跑在 Bind 回调栈上，置前必须 Dispatch 回 UI 线程（见 dispatchChildFocus）。
		dispatchChildFocus(mainWin, createTokDetail, func() (webview.WebView, uintptr) {
			detailWinMu.Lock()
			defer detailWinMu.Unlock()
			return detailWinView, detailWinHwnd
		}, func() { createDetailWindow(mainHwnd, uiURL, dark) })
		return true
	}
	if mainWin == nil {
		return false
	}
	if !beginWindowCreate(createTokDetail) {
		return true
	}
	enqueueWindowCreate(mainWin, createTokDetail, func() {
		createDetailWindow(mainHwnd, uiURL, dark)
	})
	return true
}

func createDetailWindow(mainHwnd uintptr, uiURL string, dark bool) {
	tStart := time.Now()
	theme := "light"
	if dark {
		theme = "dark"
	}

	dw, hwnd, fromPool := acquireChildWebView(theme)
	if dw == nil {
		log.Printf("打开详情窗口失败：webview 实例创建失败")
		return
	}
	if hwnd == 0 {
		log.Printf("打开详情窗口失败：窗口句柄无效")
		dw.Destroy()
		return
	}

	minW, minH := childMinSize("openDetailWindow")
	setWindowMinSize(hwnd, minW, minH)

	// 摆好位置（读不到记忆时 loadDetailWinRect 已给出「默认尺寸居中」的几何）。
	r, _ := loadDetailWinRect(mainHwnd)
	procMoveWindow.Call(hwnd, uintptr(r.Left), uintptr(r.Top),
		uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 1)

	dw.SetTitle(shellT(i18n.KeyShellTitleDetail))

	if ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle); ex != 0 {
		procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex|wsExAppWindow)
	}
	applyWindowIcon(hwnd, selfExePath())
	applyWindowTheme(hwnd, dark)

	dw.Bind("detailWinClose", func() {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	})
	// 统一绑定全部子窗打开能力（含 SSL/重写/断点/AI/二维码等入口）。
	bindAllWindowOpeners(dw, mainWebView, mainHwnd, uiURL, dark)
	// 自绘标题栏
	setupChildWindowControls(dw, hwnd)
	atomic.StoreInt32(&detailWinShownFlag, 0)

	detailWinMu.Lock()
	detailWinView = dw
	detailWinHwnd = hwnd
	detailWinMu.Unlock()
	registerCloseResetHook(hwnd, func(h uintptr) {
		detailWinMu.Lock()
		if detailWinHwnd == h {
			detailWinView = nil
			detailWinHwnd = 0
		}
		detailWinMu.Unlock()
	})

	startFallback := bindChildReadyShow(dw, hwnd, "/detail", tStart, fromPool, func() {
		showDetailWindow(hwnd)
	})
	dw.Navigate(uiURL + "/detail")
	startFallback()
	go trackDetailWindow(hwnd)
}

var detailWinShownFlag int32

func showDetailWindow(hwnd uintptr) {
	if !atomic.CompareAndSwapInt32(&detailWinShownFlag, 0, 1) {
		return
	}
	// 上次是最大化就真最大化（而不是摆到最大化矩形上），见 showChildWindowAt。
	showChildWindowAt(hwnd, detailWinName)
}

func closeDetailWindowNow() {
	detailWinMu.Lock()
	hwnd := detailWinHwnd
	detailWinMu.Unlock()
	forceCloseChildWindow(hwnd)
}

func trackDetailWindow(hwnd uintptr) {
	trackChildGeom(hwnd, detailWinName, detailPosSaveInterval)
	takeCloseResetHook(hwnd)

	detailWinMu.Lock()
	if detailWinHwnd == hwnd {
		detailWinView = nil
		detailWinHwnd = 0
	}
	detailWinMu.Unlock()
}
