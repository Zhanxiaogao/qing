//go:build windows

package main

// 断点相关的两个独立窗口：
//
// 断点列表窗口（/breakpoint）—— 管理断点规则（名称 / 匹配条件 / 请求 / 响应）
// 断点执行器窗口（/bpexec） —— 处置被拦下的请求/响应（查看、修改、放行）
//
// 与设置 / 重写窗口同构，复用同一套做法（理由见 settingswindow_windows.go 的详细注释）：
//
// 1. 不设 owner —— 否则按 Windows 规则不占独立任务栏按钮，Alt+Tab 里也看不到
// 2. 关掉子窗口不会终止进程 —— 由 webview.h 内部的窗口引用计数保证
// 3. 位置记忆存 %APPDATA%\qing\<名字>-window.json
// 4. 创建必须派发到 UI 线程 —— webview 包 init 里做了 runtime.LockOSThread
//
// 两个窗口共用一个 childWin 结构：它们的生命周期逻辑完全一样，抄两遍只会
// 让以后修 bug 时漏改一处。

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"qing/core/internal/i18n"
	"qing/core/internal/shellapi"

	webview "github.com/webview/webview_go"
)

const (
	childPosSaveInterval = 1500 * time.Millisecond
)

// childWin 是一个子窗口的最小状态。
type childWin struct {
	mu       sync.Mutex
	view     webview.WebView
	hwnd     uintptr
	shown    int32
	posName  string // 位置记忆文件名（不含 .json），实例化时固定
	specName string // shellapi.Specs 名（用于查最小逻辑尺寸）

	// destroyOnClose：关闭时**不缓存**（直接销毁，下次重开重新加载页面）。
	// 新增：/bpedit 的「新建」意图窗必须单次使用 —— 隐藏复用会让页面
	// 仍停在上一条的 state（state.bpDlgId / bpEditCurrentId），第二次「新建」会
	// 覆盖已有断点，且「文件夹右键新建」的归属夹 / URL 预填交接键也没人消费。
	destroyOnClose bool
	cascadeOffset  int32 // 并发新窗错位偏移像素（0 表示不偏移）
	skipPosSave    bool  // true 时仅读取 posName 作初始几何，不回写磁盘
	closed         int32 // track() 确认销毁后置 1，供多实例表安全回收
}

func (c *childWin) minSize(defW, defH int32) (int32, int32) {
	if c.specName != "" {
		return childMinSize(c.specName)
	}
	if defW > 0 && defH > 0 && defW <= shellapi.DefaultChildCompactW && defH <= shellapi.DefaultChildCompactH {
		return shellapi.MinChildCompactW, shellapi.MinChildCompactH
	}
	return shellapi.MinChildStandardW, shellapi.MinChildStandardH
}

// loadChildWinRect 读取某个子窗口上次记住的位置；读不到时返回「默认尺寸居中」。
//
// 几何的读盘 / 自愈 / 最大化状态一律由 loadChildGeom 负责（见 windowgeom_windows.go）。
func loadChildWinRect(name string, defW, defH, minW, minH int32, mainHwnd uintptr) (winRect, bool) {
	g, ok := loadChildGeom(name, defW, defH, minW, minH, mainHwnd)
	return winRect{Left: g.X, Top: g.Y, Right: g.X + g.W, Bottom: g.Y + g.H}, ok
}

func (c *childWin) handle() (webview.WebView, uintptr) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.view, c.hwnd
}

// resetHandle 在「关闭即销毁」的路径上同步清状态（不等 track 的 700ms 轮询）：
// hwnd 被系统复用给别的窗口时，轮询会误判窗口还活着（复核 R4-B）。
func (c *childWin) resetHandle(hwnd uintptr) {
	c.mu.Lock()
	if c.hwnd == hwnd {
		c.view, c.hwnd = nil, 0
		atomic.StoreInt32(&c.shown, 0)
	}
	c.mu.Unlock()
}

// open 打开（已存在则激活并置前）。返回 false 表示当前环境不支持。
func (c *childWin) open(mainWin webview.WebView, mainHwnd uintptr, uiURL, path, title string, w, h int32, dark bool) bool {
	view, hwnd := c.handle()
	if view != nil && hwnd != 0 {
		if mainWin == nil {
			return focusChildWindowAndClearHover(view, hwnd)
		}
		// ⚠ 本函数通常跑在 WebView2 的 WebMessageReceived 回调栈上（页面脚本调
		// window.openXxxWindow）。在这里同步 ShowWindow/置前/布局覆盖窗会在 COM
		// 回调里重入窗口管理，偶发直接把消息泵卡死 ⇒ 一律 Dispatch 回 UI 线程。
		dispatchChildFocus(mainWin, c, c.handle, func() {
			c.create(mainHwnd, uiURL, path, title, w, h, dark)
		})
		return true
	}
	if mainWin == nil {
		return false
	}
	if !beginWindowCreate(c) {
		return true
	}
	enqueueWindowCreate(mainWin, c, func() {
		c.create(mainHwnd, uiURL, path, title, w, h, dark)
	})
	return true
}

func (c *childWin) create(mainHwnd uintptr, uiURL, path, title string, w, h int32, dark bool) {
	c.createWithMode(mainHwnd, uiURL, path, title, w, h, dark, false)
}

func (c *childWin) createWithMode(mainHwnd uintptr, uiURL, path, title string, w, h int32, dark bool, hiddenPrewarm bool) {
	tStart := time.Now()
	theme := "light"
	if dark {
		theme = "dark"
	}

	var (
		v        webview.WebView
		hwnd     uintptr
		fromPool bool
	)
	if hiddenPrewarm {
		setWebViewBackground(theme)
		v = webview.New(false)
		if v != nil {
			hwnd = uintptr(v.Window())
		}
		if hwnd != 0 {
			setWindowClassBackground(hwnd, webViewBgHex(theme))
		}
	} else {
		v, hwnd, fromPool = acquireChildWebView(theme)
	}
	if v == nil {
		log.Printf("打开窗口 %s 失败：webview 实例创建失败", title)
		return
	}
	if hwnd == 0 {
		log.Printf("打开窗口 %s 失败：窗口句柄无效", title)
		v.Destroy()
		return
	}

	// 所有受管子窗都登记同步清句柄回调；关闭即销毁时立即清掉 c.view/c.hwnd，不等 700ms 轮询。
	registerCloseResetHook(hwnd, c.resetHandle)

	// 编辑详情窗（/bpedit、/rewriteedit）启用原生 WM_CLOSE 脏确认握手。
	if c.destroyOnClose {
		markChildCloseConfirmHwnd(hwnd)
	}

	// 断点执行器按当前断点规则状态决定是否进入预热保活白名单。
	if hiddenPrewarm || isBreakpointPrewarmTarget(c) {
		markPrewarmKeepAliveHwnd(hwnd)
	}

	minW, minH := c.minSize(w, h)
	setWindowMinSize(hwnd, minW, minH)

	// 摆好位置（读不到记忆时 loadChildWinRect 已给出「默认尺寸居中」的几何）。
	r, _ := loadChildWinRect(c.posName, w, h, minW, minH, mainHwnd)
	if c.cascadeOffset != 0 {
		winW, winH := r.Right-r.Left, r.Bottom-r.Top
		r.Left += c.cascadeOffset
		r.Top += c.cascadeOffset
		if work, ok := winWorkAreaFor(r.Left, r.Top); ok {
			if r.Left+winW > work.Right {
				r.Left = work.Right - winW
			}
			if r.Top+winH > work.Bottom {
				r.Top = work.Bottom - winH
			}
			if r.Left < work.Left {
				r.Left = work.Left
			}
			if r.Top < work.Top {
				r.Top = work.Top
			}
		}
		r.Right = r.Left + winW
		r.Bottom = r.Top + winH
	}
	procMoveWindow.Call(hwnd, uintptr(r.Left), uintptr(r.Top),
		uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 1)

	v.SetTitle(title)

	// 无 owner 的独立窗口要显式加 WS_EX_APPWINDOW 才会出现在任务栏
	if ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle); ex != 0 {
		procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex|wsExAppWindow)
	}
	applyWindowIcon(hwnd, selfExePath())
	applyWindowTheme(hwnd, dark)

	// 页面用 window.<field>WinClose 请求关闭（自定义标题栏上的 ✕）
	v.Bind("childWinClose", func() {
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	})
	// 自绘标题栏：去掉系统标题栏 + 注入窗口控制函数。
	setupChildWindowControls(v, hwnd)
	// 统一绑定全部子窗打开能力，保证任意 childWin 派生窗均可打开其他独立子窗。
	bindAllWindowOpeners(v, mainWebView, mainHwnd, uiURL, dark)

	if hiddenPrewarm {
		v.Bind("bpPrewarmReady", func() {
			if mainWebView == nil {
				return
			}
			mainWebView.Dispatch(func() {
				if !isPrewarmKeepAliveHwnd(hwnd) {
					return
				}
				if vis, _, _ := procIsWindowVisible.Call(hwnd); vis != 0 {
					return
				}
				postNotifyWinVisible(hwnd, false)
				scheduleSuspendHiddenWebView(hwnd)
			})
		})
	}

	c.mu.Lock()
	c.view, c.hwnd = v, hwnd
	c.mu.Unlock()
	atomic.StoreInt32(&c.shown, 0)

	var startFallback func()
	if !hiddenPrewarm {
		startFallback = bindChildReadyShow(v, hwnd, path, tStart, fromPool, func() {
			c.show()
		})
	}

	v.Navigate(uiURL + path)
	if hiddenPrewarm {
		// 后台预热窗保持隐藏，不显示、不抢焦点；加载完成后由 bpPrewarmReady 触发挂起，
		// 同时设 4s 兜底定时器确保即使前端异常也能进入低内存挂起态。
		time.AfterFunc(4*time.Second, func() { scheduleSuspendHiddenWebView(hwnd) })
	} else if startFallback != nil {
		startFallback()
	} else {
		c.show()
	}
	go c.track()
}

// prewarm 在后台以隐藏态创建预热窗口（不显示、不抢焦点、不阻断前台操作）。
func (c *childWin) prewarm(mainWin webview.WebView, mainHwnd uintptr, uiURL, path, title string, w, h int32) {
	if mainWin == nil {
		return
	}
	if v, h := c.handle(); v != nil && h != 0 {
		if alive, _, _ := procIsWindow.Call(h); alive != 0 {
			markPrewarmKeepAliveHwnd(h)
			return
		}
	}
	if !beginWindowCreate(c) {
		return
	}
	enqueueWindowCreate(mainWin, c, func() {
		// 排队期间可能已被用户主动打开，或断点开关已被关闭。
		if !isBreakpointPrewarmTarget(c) {
			return
		}
		if v, h := c.handle(); v != nil && h != 0 {
			if alive, _, _ := procIsWindow.Call(h); alive != 0 {
				markPrewarmKeepAliveHwnd(h)
				return
			}
		}
		c.createWithMode(mainHwnd, uiURL, path, title, w, h, currentDarkTheme(true), true)
	})
}

func (c *childWin) show() {
	if !atomic.CompareAndSwapInt32(&c.shown, 0, 1) {
		return
	}
	_, hwnd := c.handle()
	if hwnd == 0 {
		return
	}
	// 上次是最大化就真最大化（而不是摆到最大化矩形上），见 showChildWindowAt。
	showChildWindowAt(hwnd, c.posName)
}

// bringToFront 在窗口已存在时把它带到最前（有请求被拦下时执行器要自动冒出来）。
// 返回 false 表示窗口还没创建 —— 调用方可决定是否顺手创建。
//
// 本函数同样跑在 Bind 回调栈上：IsWindow 这类只读查询可以同步做，真正的
// ShowWindow/置前/覆盖窗布局必须 Dispatch 回 UI 线程（理由见 open）。
func (c *childWin) bringToFront() bool {
	view, hwnd := c.handle()
	if view == nil || hwnd == 0 {
		return false
	}
	if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
		return false
	}
	if mainWebView == nil {
		return focusChildWindowAndClearHover(view, hwnd)
	}
	mainWebView.Dispatch(func() {
		if v, h := c.handle(); v != nil && h != 0 {
			focusChildWindowAndClearHover(v, h)
		}
	})
	return true
}

func (c *childWin) closeNow() {
	_, hwnd := c.handle()
	forceCloseChildWindow(hwnd)
}

func (c *childWin) track() {
	_, hwnd0 := c.handle()
	if hwnd0 != 0 {
		saveName := c.posName
		if c.skipPosSave {
			saveName = ""
		}
		trackChildGeom(hwnd0, saveName, childPosSaveInterval)
	}
	// 窗口真销毁时清理关闭确认与预热保活标记（hwnd 可能被系统复用）。
	unmarkPrewarmKeepAliveHwnd(hwnd0)
	unmarkChildCloseConfirmHwnd(hwnd0)
	takeCloseResetHook(hwnd0)

	c.mu.Lock()
	// （多实例）：只有「还是当初跟踪的那个窗口」才清状态。
	// 旧实现无条件清空 —— 窗口被 LRU 淘汰真销毁后 700ms 内重开，旧 goroutine
	// 醒来会把新窗口的 view/hwnd 清成 nil，下一次点编辑又开一个新窗（重复窗）。
	if c.hwnd == hwnd0 {
		c.view, c.hwnd = nil, 0
		atomic.StoreInt32(&c.shown, 0)
		atomic.StoreInt32(&c.closed, 1)
	}
	c.mu.Unlock()
}

// ---------- 两个窗口实例 ----------

var (
	bpListWin = childWin{posName: "breakpoint-window", specName: "openBreakpointWindow"}
	bpExecWin = childWin{posName: "bpexec-window", specName: "openBreakpointExecWindow"}
	// bpRespWin 是「断点执行器·响应窗」。
	//
	// 为什么要单独一个窗口：原先 /bpexec 把**请求断点**与**响应断点**混在同一条 tab 里，
	// 两者的可编辑字段完全不同（请求改方法/URL/头/体；响应改状态码/头/体），
	// 混在一起既容易误操作，页签标题也会在两者间反复跳变
	// 。
	// 现在：/bpexec 只管 phase=request，/bpresp 只管 phase=response，各带自己的左侧列表。
	bpRespWin = childWin{posName: "bpresp-window", specName: "openBreakpointRespWindow"}

	bpPrewarmWantReq     int32
	bpPrewarmWantResp    int32
	bpStartupPrewarmOnce sync.Once
)

func isBreakpointPrewarmTarget(c *childWin) bool {
	if c == &bpExecWin {
		return atomic.LoadInt32(&bpPrewarmWantReq) != 0
	}
	if c == &bpRespWin {
		return atomic.LoadInt32(&bpPrewarmWantResp) != 0
	}
	return false
}

// scheduleStartupBreakpointPrewarm 在主窗口首帧完成后延迟 1.5s 触发一次空闲预热，
// 避免与主窗口冷启动抢占 UI 线程。
func scheduleStartupBreakpointPrewarm(mainWin webview.WebView, mainHwnd uintptr, uiURL string, wantReq, wantResp bool) {
	bpStartupPrewarmOnce.Do(func() {
		if wantReq {
			atomic.StoreInt32(&bpPrewarmWantReq, 1)
		}
		if wantResp {
			atomic.StoreInt32(&bpPrewarmWantResp, 1)
		}
		if !wantReq && !wantResp {
			return
		}
		time.AfterFunc(1500*time.Millisecond, func() {
			// 延迟期间用户可能已修改断点开关，按最新配置同步。
			if uiServerRef != nil {
				wantReq, wantResp = uiServerRef.BreakpointPrewarmNeeds()
			}
			syncBreakpointPrewarm(mainWin, mainHwnd, uiURL, wantReq, wantResp)
		})
	})
}

// syncBreakpointPrewarm 按「断点总开关 + 各阶段启用规则」精准预热或释放断点执行器窗口：
//   - 需要某阶段：后台隐藏预热（双窗同时需要时错开 300ms 串行创建，避免 UI 线程卡顿）；
//   - 不再需要某阶段：撤销保活标记；若该窗口当前处于隐藏态则立刻异步销毁释放内存，
//     若正显示在屏幕上则等用户关闭时自然销毁。
func syncBreakpointPrewarm(mainWin webview.WebView, mainHwnd uintptr, uiURL string, wantReq, wantResp bool) {
	if mainWin == nil {
		return
	}
	if wantReq {
		atomic.StoreInt32(&bpPrewarmWantReq, 1)
	} else {
		atomic.StoreInt32(&bpPrewarmWantReq, 0)
	}
	if wantResp {
		atomic.StoreInt32(&bpPrewarmWantResp, 1)
	} else {
		atomic.StoreInt32(&bpPrewarmWantResp, 0)
	}

	releaseIfHidden := func(win *childWin) {
		_, h := win.handle()
		if h == 0 {
			return
		}
		unmarkPrewarmKeepAliveHwnd(h)
		mainWin.Dispatch(func() {
			_, cur := win.handle()
			if cur == 0 || cur != h {
				return
			}
			if alive, _, _ := procIsWindow.Call(cur); alive == 0 {
				return
			}
			if vis, _, _ := procIsWindowVisible.Call(cur); vis == 0 {
				win.resetHandle(cur)
				forceCloseChildWindow(cur)
			}
		})
	}

	execW, execH := childDefaultSize("openBreakpointExecWindow")
	respW, respH := childDefaultSize("openBreakpointRespWindow")

	if wantReq {
		bpExecWin.prewarm(mainWin, mainHwnd, uiURL, "/bpexec", shellT(i18n.KeyShellTitleBpExec), execW, execH)
	} else {
		releaseIfHidden(&bpExecWin)
	}

	if wantResp {
		if wantReq {
			time.AfterFunc(300*time.Millisecond, func() {
				if atomic.LoadInt32(&bpPrewarmWantResp) != 0 {
					bpRespWin.prewarm(mainWin, mainHwnd, uiURL, "/bpresp", shellT(i18n.KeyShellTitleBpResp), respW, respH)
				}
			})
		} else {
			bpRespWin.prewarm(mainWin, mainHwnd, uiURL, "/bpresp", shellT(i18n.KeyShellTitleBpResp), respW, respH)
		}
	} else {
		releaseIfHidden(&bpRespWin)
	}
}

// openBreakpointWindow 打开断点列表窗口（管理规则）。
func openBreakpointWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openBreakpointWindow")
	return bpListWin.open(mainWin, mainHwnd, uiURL, "/breakpoint",
		shellT(i18n.KeyShellTitleBreakpoint), w, h, dark)
}

// openBreakpointExecWindow 打开断点执行器·请求窗（处置被拦下的**请求**）。
//
// ⚠ ：标题与响应窗区分开（响应去 openBreakpointRespWindow）。
func openBreakpointExecWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openBreakpointExecWindow")
	return bpExecWin.open(mainWin, mainHwnd, uiURL, "/bpexec",
		shellT(i18n.KeyShellTitleBpExec), w, h, dark)
}

// openBreakpointRespWindow 打开断点执行器·响应窗（处置被拦下的**响应**）。
// 已存在则激活置前；位置记忆存 %APPDATA%\qing\bpresp-window.json。
func openBreakpointRespWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openBreakpointRespWindow")
	return bpRespWin.open(mainWin, mainHwnd, uiURL, "/bpresp",
		shellT(i18n.KeyShellTitleBpResp), w, h, dark)
}

// closeBreakpointWindowsNow 在主窗口关闭时带走两个断点窗口
// （不设 owner 就没人自动带走它们，必须手动关，否则进程退不掉）。
func closeBreakpointWindowsNow() {
	bpListWin.closeNow()
	bpExecWin.closeNow()
	bpRespWin.closeNow() // 响应窗同样不设 owner，必须手动带走（否则进程退不掉）
}

// ---------- 网关列表窗口----------
//
// 见 SPEC/ref §9
// 复用同一个 childWin：生命周期逻辑完全一样，抄一遍只会让以后修 bug 时漏改一处。
var gwListWin = childWin{posName: "gateway-window", specName: "openGatewayWindow"}

// openGatewayWindow 打开网关列表窗口（管理流量控制规则）。
func openGatewayWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openGatewayWindow")
	return gwListWin.open(mainWin, mainHwnd, uiURL, "/gateway",
		shellT(i18n.KeyShellTitleGateway), w, h, dark)
}

// closeGatewayWindowNow 在主窗口关闭时带走网关窗口（与断点窗口同理：不设 owner 就得手动关）。
func closeGatewayWindowNow() { gwListWin.closeNow() }

// activateBreakpointExec 把**请求**执行器窗口带到最前（有请求被拦下时调用）。
// 窗口还没创建时返回 false，由调用方决定是否顺带创建。
func activateBreakpointExec() bool {
	return bpExecWin.bringToFront()
}

// activateBreakpointResp 把**响应**执行器窗口带到最前（有响应被拦下时调用）。
// 窗口还没创建时返回 false，由调用方（main.go 的绑定）顺带创建 —— 与请求窗策略一致。
// 晚修复：原先此处「只置前、不创建」，正是「响应命中不弹窗」的回归点。
func activateBreakpointResp() bool {
	return bpRespWin.bringToFront()
}

// ---------- 二维码窗口----------
//
// 独立的二维码子窗口，默认逻辑尺寸由 shellapi.Specs 统一维护（紧凑档），
// 位置记忆复用 childWin（存 %APPDATA%\qing\qr-window.json）。
var qrWin = childWin{posName: "qr-window", specName: "openQRWindow"}

// openQRWindow 打开二维码窗口；已存在则激活置前（内容靠 localStorage 信号 + storage 事件同步）。
func openQRWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openQRWindow")
	return qrWin.open(mainWin, mainHwnd, uiURL, "/qr", shellT(i18n.KeyShellTitleQr), w, h, dark)
}

// closeQRWindowNow 在主窗口关闭时带走二维码窗口（不设 owner 就得手动关，理由同断点/网关窗口）。
func closeQRWindowNow() { qrWin.closeNow() }
