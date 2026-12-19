//go:build windows

package main

// 通用子窗挂起空壳池 + 「业务首帧就绪再显示（350ms 兜底）」统一调度。
//
// 设计目标：
// 1. 跳过每次打开子窗口时 CreateCoreWebView2Controller 的 120~250ms 固定开销：
//    主窗首帧完成后在空闲期后台预建 1 个隐藏 about:blank 空壳，进入 SetVisible(false)+TrySuspend()
//    低内存挂起态（约 +15~35 MB）。任意子窗打开时直接接管该空壳、动态注入 Bind 与几何后 Navigate，
//    随后后台空闲再静默补 1 个空壳。
// 2. 彻底消除子窗口打开时的纯底色空白期：
//    Navigate 后不再立刻 ShowWindow，而是等前端 hideBootMask() 触发 window.childWinReady() 时
//    立即显示（正常 ~100~200ms 一步出完整界面），同时挂 350ms 超时兜底防止接口慢时无响应。
// 3. 进程退出零残留：
//    主窗 WM_CLOSE 级联调用 closeChildShellPoolNow()，销毁池中未领用的隐藏空壳，
//    确保 webview 引用计数归零。

import (
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	webview "github.com/webview/webview_go"

	"qing/core/internal/uisrv"
)

const (
	childShellRefillDelay   = 800 * time.Millisecond
	childShellSuspendDelay  = 250 * time.Millisecond
	childWinShowFallbackMS  = 350 * time.Millisecond
	childShellPoolDisableEn = "QING_CHILD_POOL"
)

type pooledChildShell struct {
	view  webview.WebView
	hwnd  uintptr
	theme string
}

var (
	childPoolMu        sync.Mutex
	childPoolIdle      *pooledChildShell
	childPoolClosing   int32
	childPoolWarmTok   = new(byte)
	childPoolRefillMu  sync.Mutex
	childPoolRefillTmr *time.Timer
)

// childPoolEnabled 默认开启；显式 QING_CHILD_POOL=0/false/off 可关闭用于排障对比。
func childPoolEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(childShellPoolDisableEn))) {
	case "0", "false", "off", "no", "disable", "disabled":
		return false
	}
	return true
}

// scheduleChildShellWarmup 预约在空闲延迟后于 UI 线程预建 1 个通用隐藏空壳。
func scheduleChildShellWarmup(mainWin webview.WebView, delay time.Duration) {
	if !childPoolEnabled() || mainWin == nil || atomic.LoadInt32(&childPoolClosing) != 0 {
		return
	}
	childPoolMu.Lock()
	hasIdle := childPoolIdle != nil
	childPoolMu.Unlock()
	if hasIdle {
		return
	}
	childPoolRefillMu.Lock()
	if childPoolRefillTmr != nil {
		childPoolRefillTmr.Stop()
	}
	childPoolRefillTmr = time.AfterFunc(delay, func() {
		if atomic.LoadInt32(&childPoolClosing) != 0 || mainWin == nil {
			return
		}
		childPoolMu.Lock()
		already := childPoolIdle != nil
		childPoolMu.Unlock()
		if already {
			return
		}
		if !beginWindowCreate(childPoolWarmTok) {
			return
		}
		enqueueWindowCreate(mainWin, childPoolWarmTok, func() {
			createPooledChildShellOnUI(mainWin)
		})
	})
	childPoolRefillMu.Unlock()
}

// createPooledChildShellOnUI 在 UI 线程创建一个隐藏 about:blank 通用空壳并挂起降内存。
func createPooledChildShellOnUI(mainWin webview.WebView) {
	if !childPoolEnabled() || atomic.LoadInt32(&childPoolClosing) != 0 {
		return
	}
	childPoolMu.Lock()
	if childPoolIdle != nil {
		childPoolMu.Unlock()
		return
	}
	childPoolMu.Unlock()

	theme := "dark"
	if !currentDarkTheme(true) {
		theme = "light"
	}
	setWebViewBackground(theme)

	v := webview.New(false)
	if v == nil {
		return
	}
	hwnd := uintptr(v.Window())
	if hwnd == 0 {
		v.Destroy()
		return
	}
	// 保持隐藏（QING_WEBVIEW_DEFER_SHOW=1），先导航空白页完成渲染器冷初始化。
	setWindowClassBackground(hwnd, webViewBgHex(theme))
	v.Navigate("about:blank")

	shell := &pooledChildShell{view: v, hwnd: hwnd, theme: theme}
	childPoolMu.Lock()
	if atomic.LoadInt32(&childPoolClosing) != 0 || childPoolIdle != nil {
		childPoolMu.Unlock()
		procDestroyWindow.Call(hwnd)
		v.Destroy()
		return
	}
	childPoolIdle = shell
	childPoolMu.Unlock()

	uisrv.StartupLog("child-pool", "ev", "warmed")

	// 短暂延迟后挂起该空白渲染器，将常驻内存压低到 ~15~35 MB。
	time.AfterFunc(childShellSuspendDelay, func() {
		if mainWin == nil || atomic.LoadInt32(&childPoolClosing) != 0 {
			return
		}
		mainWin.Dispatch(func() {
			childPoolMu.Lock()
			stillIdle := childPoolIdle == shell
			childPoolMu.Unlock()
			if !stillIdle {
				return
			}
			if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
				return
			}
			if vis, _, _ := procIsWindowVisible.Call(hwnd); vis != 0 {
				return
			}
			v.SetVisible(false)
			v.TrySuspend()
		})
	})
}

// acquireChildWebView 优先从通用空壳池认领一个已就绪的 WebView2 窗口（跳过建 Controller 耗时）；
// 池空或壳失效时无缝回落到 webview.New(false)，并在后台预约补充下一个空壳。
// **必须在 UI 线程调用**。
func acquireChildWebView(theme string) (webview.WebView, uintptr, bool) {
	setWebViewBackground(theme)

	if childPoolEnabled() && atomic.LoadInt32(&childPoolClosing) == 0 {
		childPoolMu.Lock()
		shell := childPoolIdle
		childPoolIdle = nil
		childPoolMu.Unlock()

		if shell != nil && shell.view != nil && shell.hwnd != 0 {
			if alive, _, _ := procIsWindow.Call(shell.hwnd); alive != 0 {
				// 预热空壳的 WebView2 默认底色在创建时已固定；主题不一致时丢弃重建，避免新子窗首帧错色闪烁。
				if shell.theme == "" || shell.theme == theme {
					shell.view.Resume()
					shell.view.SetVisible(true)
					setWindowClassBackground(shell.hwnd, webViewBgHex(theme))
					// 后台空闲时再补 1 个通用空壳，不抢占当前子窗加载。
					scheduleChildShellWarmup(mainWebView, childShellRefillDelay)
					return shell.view, shell.hwnd, true
				}
				procDestroyWindow.Call(shell.hwnd)
				shell.view.Destroy()
			} else {
				// 句柄已失效，清理后回落新建
				shell.view.Destroy()
			}
		}
	}

	v := webview.New(false)
	if v == nil {
		return nil, 0, false
	}
	hwnd := uintptr(v.Window())
	if hwnd == 0 {
		v.Destroy()
		return nil, 0, false
	}
	setWindowClassBackground(hwnd, webViewBgHex(theme))
	scheduleChildShellWarmup(mainWebView, childShellRefillDelay)
	return v, hwnd, false
}

// invalidateChildPoolTheme 在主题切换后丢弃底色过期的隐藏空壳，并在空闲期按新主题补充。
func invalidateChildPoolTheme(theme string) {
	if atomic.LoadInt32(&childPoolClosing) != 0 || mainWebView == nil {
		return
	}
	childPoolMu.Lock()
	shell := childPoolIdle
	if shell == nil || shell.theme == theme {
		childPoolMu.Unlock()
		return
	}
	childPoolIdle = nil
	childPoolMu.Unlock()

	mainWebView.Dispatch(func() {
		if shell.hwnd != 0 {
			if alive, _, _ := procIsWindow.Call(shell.hwnd); alive != 0 {
				procDestroyWindow.Call(shell.hwnd)
			}
		}
		if shell.view != nil {
			shell.view.Destroy()
		}
		scheduleChildShellWarmup(mainWebView, childShellRefillDelay)
	})
}

// closeChildShellPoolNow 在主窗口关闭时销毁池内隐藏空壳，防止 webview 引用计数未归零导致进程残留。
func closeChildShellPoolNow() {
	atomic.StoreInt32(&childPoolClosing, 1)
	childPoolRefillMu.Lock()
	if childPoolRefillTmr != nil {
		childPoolRefillTmr.Stop()
		childPoolRefillTmr = nil
	}
	childPoolRefillMu.Unlock()

	childPoolMu.Lock()
	shell := childPoolIdle
	childPoolIdle = nil
	childPoolMu.Unlock()

	if shell == nil {
		return
	}
	if shell.hwnd != 0 {
		if alive, _, _ := procIsWindow.Call(shell.hwnd); alive != 0 {
			procDestroyWindow.Call(shell.hwnd)
		}
	}
	if shell.view != nil {
		shell.view.Destroy()
	}
}

// bindChildReadyShow 为新创建的子窗口绑定「业务首帧就绪再显示（350ms 兜底）」：
// - 必须在 v.Navigate(...) 之前调用，返回 startFallback 供 Navigate 之后立即触发兜底定时器；
// - 前端 hideBootMask() 触发 window.childWinReady() 时立刻在 UI 线程显示窗口；
// - 若页面或接口偏慢，350ms 到期自动显示窗口（此时页面 #bootMask 已就位）。
func bindChildReadyShow(v webview.WebView, hwnd uintptr, route string, tStart time.Time, fromPool bool, showFn func()) (startFallback func()) {
	var once sync.Once
	reveal := func(by string) {
		once.Do(func() {
			doShow := func() {
				if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
					return
				}
				showFn()
				uisrv.StartupLog("child-open",
					"route", route,
					"ms", time.Since(tStart).Milliseconds(),
					"pool", fromPool,
					"by", by)
			}
			if mainWebView != nil {
				mainWebView.Dispatch(doShow)
			} else {
				doShow()
			}
		})
	}
	v.Bind("childWinReady", func() {
		reveal("ready")
	})
	return func() {
		time.AfterFunc(childWinShowFallbackMS, func() {
			reveal("timeout")
		})
	}
}
