//go:build windows

package main

import (
	"sync"
	"sync/atomic"
	"time"

	webview "github.com/webview/webview_go"
)

// isMainWinHwnd 报告 hwnd 是否为「主窗口」。
// 主窗口是唯一「关闭时要级联关掉所有子窗口」的那个（见 titlebarWndProc 的 wmClose）。
var mainWinHwnd uintptr

func isMainWinHwnd(hwnd uintptr) bool {
	return hwnd != 0 && hwnd == mainWinHwnd
}

// ---------- 子窗口生命周期：常规窗关闭即销毁 + 预热白名单隐藏挂起复用 ----------
//
// 常规子窗口不再保留「关闭=隐藏」LRU 缓存：点击关闭后立即隐藏、同步清句柄、
// 异步真正销毁 WebView2 实例，避免后台常驻 ~100MB/窗。
// 仅被标记为「预热保活」的高实时性子窗（当前为按断点规则阶段精准预热的 /bpexec、/bpresp）
// 在关闭时走「隐藏 + put_IsVisible(FALSE) + TrySuspend」复用，下次命中 <50ms 弹出。

var (
	prewarmKeepAliveMu    sync.Mutex
	prewarmKeepAliveHwnds = map[uintptr]bool{}
)

func markPrewarmKeepAliveHwnd(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	prewarmKeepAliveMu.Lock()
	prewarmKeepAliveHwnds[hwnd] = true
	prewarmKeepAliveMu.Unlock()
}

func unmarkPrewarmKeepAliveHwnd(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	prewarmKeepAliveMu.Lock()
	delete(prewarmKeepAliveHwnds, hwnd)
	prewarmKeepAliveMu.Unlock()
}

func isPrewarmKeepAliveHwnd(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	prewarmKeepAliveMu.Lock()
	defer prewarmKeepAliveMu.Unlock()
	return prewarmKeepAliveHwnds[hwnd]
}

// closeResetHooks：hwnd → 同步清句柄回调（覆盖所有 childWin 与 settings/rewrite/detail/ai 独立窗）。
// 销毁路径上立即清空宿主侧 view/hwnd 引用，不等 700ms 轮询，彻底杜绝 HWND 复用误判（复核 R4-B）。
var (
	closeResetMu    sync.Mutex
	closeResetHooks = map[uintptr]func(uintptr){}
)

func registerCloseResetHook(hwnd uintptr, fn func(uintptr)) {
	if hwnd == 0 || fn == nil {
		return
	}
	closeResetMu.Lock()
	closeResetHooks[hwnd] = fn
	closeResetMu.Unlock()
}

func takeCloseResetHook(hwnd uintptr) func(uintptr) {
	if hwnd == 0 {
		return nil
	}
	closeResetMu.Lock()
	fn := closeResetHooks[hwnd]
	delete(closeResetHooks, hwnd)
	closeResetMu.Unlock()
	return fn
}

func runCloseResetHook(hwnd uintptr) {
	if fn := takeCloseResetHook(hwnd); fn != nil {
		fn(hwnd)
	}
}

// scheduleSuspendHiddenWebView 在预热窗口进入隐藏态后，延后一小段时间（让前端
// __qingOnWinVis(false) 先完成 DOM/缓存清理），再在 UI 线程执行 SetVisible(false)+TrySuspend，
// 压低隐藏态 WebView2 渲染进程内存并停止后台 CPU 消耗。
func scheduleSuspendHiddenWebView(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	time.AfterFunc(150*time.Millisecond, func() {
		if mainWebView == nil {
			return
		}
		mainWebView.Dispatch(func() {
			if !isPrewarmKeepAliveHwnd(hwnd) {
				return
			}
			if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
				return
			}
			if vis, _, _ := procIsWindowVisible.Call(hwnd); vis != 0 {
				return
			}
			if v := windowView(hwnd); v != nil {
				v.SetVisible(false)
				v.TrySuspend()
			}
		})
	})
}

// scheduleSuspendMinimizedChild 在独立子窗最小化后延迟挂起其 WebView2 实例，
// 降低后台渲染进程内存与 CPU 占用；窗口仍保持存在，还原时即时唤醒。
func scheduleSuspendMinimizedChild(hwnd uintptr) {
	if hwnd == 0 || isMainWinHwnd(hwnd) {
		return
	}
	time.AfterFunc(300*time.Millisecond, func() {
		if mainWebView == nil {
			return
		}
		mainWebView.Dispatch(func() {
			if isMainWinHwnd(hwnd) {
				return
			}
			if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
				return
			}
			if icon, _, _ := procIsIconic.Call(hwnd); icon == 0 {
				return
			}
			if v := windowView(hwnd); v != nil {
				v.SetVisible(false)
				v.TrySuspend()
			}
		})
	})
}

// resumeChildWebView 在子窗从最小化还原或恢复显示时唤醒挂起的 WebView2。
func resumeChildWebView(hwnd uintptr) {
	if hwnd == 0 || isMainWinHwnd(hwnd) {
		return
	}
	if v := windowView(hwnd); v != nil {
		v.Resume()
		v.SetVisible(true)
	}
}

// windowViews 记录 hwnd → WebView，供「隐藏前先给页面挂 stale-hover」使用。
// 主窗口也登记，留给以后「关闭收进托盘再唤回」复用。
var (
	windowViewMu sync.Mutex
	windowViews  = map[uintptr]webview.WebView{}
)

func registerWindowView(hwnd uintptr, w webview.WebView) {
	if hwnd == 0 || w == nil {
		return
	}
	windowViewMu.Lock()
	windowViews[hwnd] = w
	windowViewMu.Unlock()
}

func windowView(hwnd uintptr) webview.WebView {
	windowViewMu.Lock()
	defer windowViewMu.Unlock()
	return windowViews[hwnd]
}

func unregisterWindowView(hwnd uintptr) {
	windowViewMu.Lock()
	delete(windowViews, hwnd)
	windowViewMu.Unlock()
}

func takeWindowView(hwnd uintptr) webview.WebView {
	windowViewMu.Lock()
	v := windowViews[hwnd]
	delete(windowViews, hwnd)
	windowViewMu.Unlock()
	return v
}

// listWindowHwnds 返回当前所有已登记存活窗口的句柄快照（用于主题变更批量同步）。
func listWindowHwnds() []uintptr {
	windowViewMu.Lock()
	out := make([]uintptr, 0, len(windowViews))
	for h := range windowViews {
		out = append(out, h)
	}
	windowViewMu.Unlock()
	return out
}

func destroyChildWebView(v webview.WebView) {
	if v == nil {
		return
	}
	tid, _, _ := procGetCurrentThreadId.Call()
	mainTID := atomic.LoadUint32(&uiThreadID)
	if mainTID == 0 || uint32(tid) == mainTID {
		v.Destroy()
		return
	}
	if mainWebView != nil {
		mainWebView.Dispatch(func() { v.Destroy() })
	}
}

// desktopMemStats 返回桌面壳当前窗口/句柄/WebView 绑定诊断统计（只读）。
func desktopMemStats() map[string]any {
	windowViewMu.Lock()
	activeViews := len(windowViews)
	windowViewMu.Unlock()

	prewarmKeepAliveMu.Lock()
	prewarmN := len(prewarmKeepAliveHwnds)
	prewarmKeepAliveMu.Unlock()

	overlaysLock.Lock()
	overlaysN := len(overlays)
	overlaysLock.Unlock()

	wndSubclassLock.Lock()
	subclassedN := len(wndSubclassed)
	wndSubclassLock.Unlock()

	return map[string]any{
		"activeViews":      activeViews,
		"hiddenChildren":   prewarmN,
		"prewarmKeepAlive": prewarmN,
		"overlays":         overlaysN,
		"subclassed":       subclassedN,
		"webviewBindings":  webview.BindingCount(),
		"wndMsgs": map[string]any{
			"total":       wndMsgTotal.Load(),
			"paint":       wndMsgPaint.Load(),
			"erase":       wndMsgErase.Load(),
			"timer":       wndMsgTimer.Load(),
			"ncHitTest":   wndMsgNCHitTest.Load(),
			"setCursor":   wndMsgSetCursor.Load(),
			"size":        wndMsgSize.Load(),
			"move":        wndMsgMove.Load(),
			"evalPending": wndMsgEvalPending.Load(),
			"lastMsg":     wndMsgLast.Load(),
		},
	}
}

// hideChildWindow 拦截子窗口的 WM_CLOSE：
// - 预热白名单窗口：隐藏 + 通知前端休眠清缓存 + 延后 SetVisible(false)/TrySuspend；
// - 其余所有子窗口：立即隐藏 + 同步清句柄 + 异步真销毁，彻底释放内存。
// 返回 false 表示这不是受管子窗口，调用方应走默认处理。
func hideChildWindow(hwnd uintptr) bool {
	if hwnd == 0 || isMainWinHwnd(hwnd) {
		return false
	}
	wndSubclassLock.Lock()
	child := wndSubclassed[hwnd]
	wndSubclassLock.Unlock()
	if !child {
		return false
	}
	// 预热保活白名单（断点执行器）：关闭 = 隐藏 + 挂起降内存，供下次命中秒弹。
	if isPrewarmKeepAliveHwnd(hwnd) {
		if v := windowView(hwnd); v != nil {
			postClearStaleHover(hwnd)
			postNotifyWinVisible(hwnd, false)
		}
		procShowWindow.Call(hwnd, swHide)
		hideOverlays(hwnd)
		scheduleSuspendHiddenWebView(hwnd)
		return true
	}
	// ⚠ 本函数运行在 WM_CLOSE 的 WndProc 栈里：同步 DestroyWindow + v.Destroy()
	// 会在 WebView2 正在派发本条消息时重入它的 COM 收尾，与当前消息泵互等 ⇒ 关窗卡死。
	// 因此本栈内只做「藏起来 + 同步清句柄」，真正销毁一律异步派发。
	procShowWindow.Call(hwnd, swHide)
	hideOverlays(hwnd)
	unmarkChildCloseConfirmHwnd(hwnd)
	runCloseResetHook(hwnd)
	deferForceCloseChildWindow(hwnd)
	return true
}

// deferForceCloseChildWindow 把真正的销毁推迟到 UI 线程的下一次消息循环。
//
// 为什么必须异步：调用点都在 WndProc（WM_CLOSE）栈上，同步销毁 WebView2 会
// 重入它的消息泵（见 hideChildWindow 的说明）。Dispatch 保证销毁发生在
// 消息循环里，而不是某条消息的处理栈中间。
func deferForceCloseChildWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if mainWebView == nil {
		// 主窗还没建好（极端早期路径）：只能就地销毁，否则窗口永久残留。
		forceCloseChildWindow(hwnd)
		return
	}
	mainWebView.Dispatch(func() { forceCloseChildWindow(hwnd) })
}

// forceCloseChildWindow 真正销毁一个子窗口（主窗口退出 / LRU 淘汰）。
// 直接 DestroyWindow，避免再走 WM_CLOSE 被「隐藏」逻辑拦下。
//
// 幂等：同一 hwnd 可能被「关闭即销毁」与 LRU 淘汰同时命中，第二次进入时
// 视图已被 takeWindowView 取走、窗口也已销毁 —— 此时 hwnd 值可能已被系统
// 复用给别的窗口，绝不能再对它 DestroyWindow。
func forceCloseChildWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	v := takeWindowView(hwnd)
	unmarkPrewarmKeepAliveHwnd(hwnd)
	unmarkChildCloseConfirmHwnd(hwnd)
	runCloseResetHook(hwnd)
	// 窗口已不在（重复调用 / 已被系统回收）：只补清理，不再发销毁消息。
	if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
		evalPendingQ.drop(hwnd)
		if v != nil && !isMainWinHwnd(hwnd) {
			destroyChildWebView(v)
		}
		return
	}
	// ⚠ 顺序不能反：
	// DestroyWindow 会同步发 WM_DESTROY，webview 只在它的窗口过程里
	// on_window_destroyed 递减窗口引用计数、归零才 PostQuitMessage。
	// 本进程的窗口过程是全窗口子类化，未拦截的消息靠 pass 用
	// wndOrigWndProc[hwnd] 透传；若先 forgetOverlays 把这张表项删掉，
	// WM_DESTROY 落到子类过程时 origProc 已是 0 ⇒ 传不到 webview ⇒
	// 计数永不归零 ⇒ 主窗关闭后 w.Run 不返回、进程残留（代理/API 还在跑）。
	// 所以：先销毁（期间保留原窗口过程），销毁后再清覆盖窗套件与子类化登记。
	procDestroyWindow.Call(hwnd)
	// 清掉这张 hwnd 的覆盖窗套件与子类化登记：HWND 值会被系统复用，
	// 留着旧表项会让新窗口拿到「已销毁的覆盖窗句柄」（标题栏/边线画不出来）。
	forgetOverlays(hwnd)
	// 窗口没了，排队等执行的脚本永远不会有人消费。
	evalPendingQ.drop(hwnd)
	// 释放子窗口对应的 C++ win32_edge_engine / ICoreWebView2Controller / CGO bindings。
	// 主窗口由 main.go 的 defer w.Destroy 负责，这里跳过以免双销毁。
	if v != nil && !isMainWinHwnd(hwnd) {
		destroyChildWebView(v)
	}
}

// focusChildWindow 把已存在（可能被隐藏/最小化）的子窗口恢复并置前。
// 返回 false 表示窗口已经不存在，调用方应走「新建」。
func focusChildWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
		return false
	}
	if vis, _, _ := procIsWindowVisible.Call(hwnd); vis == 0 {
		// 隐藏缓存唤醒前复检当前屏工作区与有效最小尺寸（防拔副屏后丢失或违例），
		// 最大化窗口会被 ensureWindowWithinMinAndWorkArea 自动跳过。
		ensureWindowWithinMinAndWorkArea(hwnd)
		procShowWindow.Call(hwnd, swShow)
	}
	if icon, _, _ := procIsIconic.Call(hwnd); icon != 0 {
		procShowWindow.Call(hwnd, swRestore)
		ensureWindowWithinMinAndWorkArea(hwnd)
	}
	// 先置前再落位覆盖窗，避免刚抬起的覆盖窗立刻被 bringToTop 压回底层引发 z-order 互踩。
	bringToTop(hwnd)
	layoutOverlays(hwnd)
	return true
}

// clearStaleHover 让页面挂上 stale-hover 抑制类（见 index.html 的同名钩子）。
// 窗口从隐藏恢复时 CSS :hover 可能是上一次的陈旧状态，先压掉，
// 等用户真正移动鼠标（或 1.5s 兜底）再恢复。
func clearStaleHover(w webview.WebView) {
	if w != nil {
		w.Eval("window.__qingStaleHover && window.__qingStaleHover()")
	}
}

// notifyWinVisibleView 通知页面窗口可见态变化（最小化/隐藏缓存置 false，恢复显示置 true），
// 让前端及时暂停或恢复非必要定时刷新，降低后台驻留功耗。
func notifyWinVisibleView(w webview.WebView, visible bool) {
	if w == nil {
		return
	}
	if visible {
		w.Eval("window.__qingOnWinVis && window.__qingOnWinVis(true)")
	} else {
		w.Eval("window.__qingOnWinVis && window.__qingOnWinVis(false)")
	}
}

// postNotifyWinVisible 通知页面窗口可见态变化（最小化/隐藏缓存置 false，恢复显示置 true），
// 让前端及时暂停或恢复非必要定时刷新，降低后台驻留功耗。
//
// 为什么用投递而不是直接 Eval：调用点都在 WndProc 栈上（WM_SIZE / WM_CLOSE），
// 在那里同步 Eval 会重入 WebView2 的消息泵。
func postNotifyWinVisible(hwnd uintptr, visible bool) {
	if visible {
		postWindowEval(hwnd, "window.__qingOnWinVis && window.__qingOnWinVis(true)")
		return
	}
	postWindowEval(hwnd, "window.__qingOnWinVis && window.__qingOnWinVis(false)")
}

// postNotifyWinMaxState 由 Win32 WM_SIZE 主动推送最大化状态，取代前端 600ms 轮询。
// 同样必须离开 WndProc 栈再 Eval。
func postNotifyWinMaxState(hwnd uintptr, maximized bool) {
	if maximized {
		postWindowEval(hwnd, "window.__qingOnMaxState && window.__qingOnMaxState(true)")
		return
	}
	postWindowEval(hwnd, "window.__qingOnMaxState && window.__qingOnMaxState(false)")
}

// postClearStaleHover 让页面挂上 stale-hover 抑制类（见 index.html 的同名钩子）。
func postClearStaleHover(hwnd uintptr) {
	postWindowEval(hwnd, "window.__qingStaleHover && window.__qingStaleHover()")
}

// focusChildWindowAndClearHover 在窗口原本不可见（=从预热隐藏态恢复）时，
// 先恢复 WebView2 挂起态与可见性、同步当前主题，再显示并唤醒页面；本来就可见的窗口不打扰。
func focusChildWindowAndClearHover(w webview.WebView, hwnd uintptr) bool {
	vis, _, _ := procIsWindowVisible.Call(hwnd)
	if vis == 0 {
		if w != nil {
			w.Resume()
			w.SetVisible(true)
		}
		dark := currentDarkTheme(true)
		theme := "light"
		if dark {
			theme = "dark"
		}
		applyWindowTheme(hwnd, dark)
		setWindowClassBackground(hwnd, webViewBgHex(theme))
		// 先挂抑制类再显示，避免首帧闪红色（隐藏前通常已挂过，这里是兜底）。
		clearStaleHover(w)
	}
	ok := focusChildWindow(hwnd)
	if ok && vis == 0 {
		notifyWinVisibleView(w, true)
	}
	return ok
}
