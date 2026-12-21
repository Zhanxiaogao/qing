//go:build windows

package main

import (
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	webview "github.com/webview/webview_go"
)

const (
	wmDestroy       = 0x0002 // WM_DESTROY
	wmClose         = 0x0010 // WM_CLOSE
	wmEraseBkgnd    = 0x0014 // WM_ERASEBKGND
	wmGetMinMaxInfo = 0x0024 // WM_GETMINMAXINFO
	wmDisplayChange = 0x007E // WM_DISPLAYCHANGE
	wmNCCalcSize    = 0x0083 // WM_NCCALCSIZE
	wmNCHitTest     = 0x0084 // WM_NCHITTEST
	wmSize          = 0x0005 // WM_SIZE
	wmActivate      = 0x0006 // WM_ACTIVATE
	wmMove          = 0x0003 // WM_MOVE
	wmNCActivate    = 0x0086 // WM_NCACTIVATE
	wmDpiChanged    = 0x02E0 // WM_DPICHANGED
	wmEnterSizeMove = 0x0231 // WM_ENTERSIZEMOVE
	wmExitSizeMove  = 0x0232 // WM_EXITSIZEMOVE
	wmNCLButtonDown = 0x00A1 // WM_NCLBUTTONDOWN
	wmMouseActivate = 0x0021 // WM_MOUSEACTIVATE
	wmSysCommand    = 0x0112 // WM_SYSCOMMAND
	wmSetCursor     = 0x0020 // WM_SETCURSOR
	wmShowWindow    = 0x0018 // WM_SHOWWINDOW
	wmSettingChange = 0x001A // WM_SETTINGCHANGE

	// WM_USER + 0x77：请在 UI 线程触发编辑子窗的关闭前脏确认钩子
	wmChildCloseConfirm = 0x0400 + 0x77
	// WM_USER + 0x78：请在本线程（UI 线程）执行 postWindowEval 排队的脚本。
	// 取值排查（本进程已占用的自定义消息）：0x0400+0x01 wmOverlayInit、
	// 0x0400+0x72 wmCloseOverlay、0x0400+0x73 wmCloseFlush、0x0400+0x74
	// wmBootScreenDone、0x0400+0x77 wmChildCloseConfirm、0x8000+0x75/+0x76
	// wmCaptionMenu/wmCaptionDrag。0x78 未被任何一处使用。
	wmEvalPending = 0x0400 + 0x78

	htCaption     = 2  // HTCAPTION
	htLeft        = 10 // HTLEFT
	htRight       = 11 // HTRIGHT
	htTop         = 12 // HTTOP
	htTopLeft     = 13 // HTTOPLEFT
	htTopRight    = 14 // HTTOPRIGHT
	htBottom      = 15 // HTBOTTOM
	htBottomLeft  = 16 // HTBOTTOMLEFT
	htBottomRight = 17 // HTBOTTOMRIGHT

	swMaximize       = 3 // SW_MAXIMIZE
	swMinimize       = 6 // SW_MINIMIZE
	swRestore        = 9 // SW_RESTORE
	swHide           = 0 // SW_HIDE
	swShow           = 5 // SW_SHOW
	swShowNoActivate = 4 // SW_SHOWNOACTIVATE
	// SW_SHOW 会把覆盖窗激活成 owner 的 lastActivePopup —— 坑 #397。

	scMinimize    = 0xF020 // SC_MINIMIZE
	sizeRestored  = 0      // WM_SIZE 的 wParam：窗口还原
	sizeMinimized = 1      // WM_SIZE 的 wParam：窗口被最小化
	sizeMaximized = 2      // WM_SIZE 的 wParam：窗口最大化

	maNoActivate = 3 // MA_NOACTIVATE（WM_MOUSEACTIVATE 返回值）

	// 窗口样式 / 扩展样式
	wsPopup        = 0x80000000 // WS_POPUP
	wsExLayered    = 0x00080000 // WS_EX_LAYERED
	wsExNoActivate = 0x08000000 // WS_EX_NOACTIVATE
	lwaAlpha       = 0x00000002 // LWA_ALPHA
	// 覆盖窗口仅保留 CS_DBLCLKS；不使用 CS_HREDRAW/CS_VREDRAW，
	// 避免尺寸变化时整窗擦除带来的合成黑帧。
	csDblClks         = 0x00000008 // CS_DBLCLKS
	idcArrow          = 32512      // IDC_ARROW
	hwndTop   uintptr = 0          // HWND_TOP

	// 缩放光标（LoadCursorW 的库存资源 ID）：边缘命中后显式设置。
	// 为什么要显式设：WM_NCCALCSIZE 把非客户区吃光后，系统不再替窗口画缩放光标；
	// 边缘鼠标又落在透明覆盖窗上（类光标是箭头）⇒ 不设就永远是箭头。
	idcSizeWE   = 32644 // IDC_SIZEWE 左右
	idcSizeNS   = 32645 // IDC_SIZENS 上下
	idcSizeNWSE = 32642 // IDC_SIZENWSE 左上-右下
	idcSizeNESW = 32643 // IDC_SIZENESW 右上-左下

	// WHITE_BRUSH：GetStockObject 的库存白色画刷，主窗口擦底用
	stockWhiteBrush = 0

	// GWLP_WNDPROC = -4（64 位下用 SetWindowLongPtrW）
	gwlpWndProc = ^uintptr(3)

	// GWLP_USERDATA = -21：覆盖窗口用它记「自己属于哪个顶层窗口」。
	// 必须是 -21 而不是 -4/-16（-21 是 Win32 的 GWLP_USERDATA 真值）。
	gwlpUserData = ^uintptr(20)

	// GetWindow 的 GW_HWNDPREV：取 z 序里紧挨在某窗口「上面（更靠前）」的那一个。
	gwHwndPrev = 3

	// MONITOR_DEFAULTTONEAREST：即使窗口跨显示器也返回一个有效显示器句柄
	monitorDefaultToNearest = 0x00000002

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoRedraw     = 0x0008
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040

	dwmwaNCRenderingPolicy        = 2 // DWMWA_NCRENDERING_POLICY
	dwmwaTransitionsForceDisabled = 3 // DWMWA_TRANSITIONS_FORCEDISABLED
	dwmNcrpDisabled               = 1 // DWMNCRP_DISABLED

	// SWP_NOOWNERZORDER：改 owned 窗口 z 序时不连带挪动 owner（0x0200，与 SWP_NOREPOSITION 同值）
	swpNoOwnerZOrder = 0x0200

	// 逻辑像素下的边缘缩放热区宽度（运行时按窗口 DPI 缩放）
	resizeBorderDIP = 8
)

// winPoint 等价于 Win32 POINT。
type winPoint struct{ X, Y int32 }

// minMaxInfo 等价于 Win32 MINMAXINFO（5 个 POINT，40 字节无填充）。
type minMaxInfo struct {
	ptReserved     winPoint
	ptMaxSize      winPoint
	ptMaxPosition  winPoint
	ptMinTrackSize winPoint
	ptMaxTrackSize winPoint
}

var (
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtrW = user32.NewProc("GetWindowLongPtrW")
	procCallWindowProcW   = user32.NewProc("CallWindowProcW")
	procShowWindow        = user32.NewProc("ShowWindow")
	procIsZoomed          = user32.NewProc("IsZoomed")
	procPostMessageW      = user32.NewProc("PostMessageW")
	procSetTimer          = user32.NewProc("SetTimer")
	procKillTimer         = user32.NewProc("KillTimer")
	procReleaseCapture    = user32.NewProc("ReleaseCapture")
	procMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW   = user32.NewProc("GetMonitorInfoW")
	procGetWindowRect     = user32.NewProc("GetWindowRect")
	procGetWindow         = user32.NewProc("GetWindow")
	procGetDpiForWindow   = user32.NewProc("GetDpiForWindow")
	procScreenToClient    = user32.NewProc("ScreenToClient")
	procGetClientRect     = user32.NewProc("GetClientRect")
	procMoveWindow        = user32.NewProc("MoveWindow")
	procIsWindow          = user32.NewProc("IsWindow")
	procIsWindowVisible   = user32.NewProc("IsWindowVisible")
	procRegisterClassExW  = user32.NewProc("RegisterClassExW")
	procCreateWindowExW   = user32.NewProc("CreateWindowExW")
	procDefWindowProcW    = user32.NewProc("DefWindowProcW")
	procSetLayeredAttrs   = user32.NewProc("SetLayeredWindowAttributes")
	procLoadCursorW       = user32.NewProc("LoadCursorW")
	procSetCursor         = user32.NewProc("SetCursor")
	procGetModuleHandleW  = kernel32.NewProc("GetModuleHandleW")
	procClientToScreen    = user32.NewProc("ClientToScreen")
	procFillRect          = user32.NewProc("FillRect")
	procValidateRect      = user32.NewProc("ValidateRect")

	gdi32Ext           = syscall.NewLazyDLL("gdi32.dll")
	procGetStockObject = gdi32Ext.NewProc("GetStockObject")

	dwmapiExt                 = syscall.NewLazyDLL("dwmapi.dll")
	procDwmExtendFrameIntoCli = dwmapiExt.NewProc("DwmExtendFrameIntoClientArea")
)

// 取前台窗口 / 窗口所属进程的 Win32 入口（原生对话框取 owner、单实例唤回都用）。
var (
	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetCurrentProcessId      = kernel32.NewProc("GetCurrentProcessId")
	procGetCurrentThreadId       = kernel32.NewProc("GetCurrentThreadId")
)

var uiThreadID uint32

// winRect 等价于 Win32 RECT。
type winRect struct{ Left, Top, Right, Bottom int32 }

// monitorInfo 等价于 Win32 MONITORINFO（只需 rcWork，用不到 MONITORINFOEXW）。
type monitorInfo struct {
	cbSize    uint32
	rcMonitor winRect
	rcWork    winRect
	dwFlags   uint32
}

// dwmMargins 等价于 dwmapi.h 的 MARGINS。
type dwmMargins struct{ Left, Right, Top, Bottom int32 }

// wndClassExW 等价于 Win32 WNDCLASSEXW（用于注册透明覆盖窗口类）。
type wndClassExW struct {
	CbSize     uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

// 子类化状态（一个桌面进程只有一个主窗口，用包级变量保存即可）。
// 子类化状态：**按窗口索引**。
//
// 改造（多窗口）：原先 subclassed/origWndProc 是单值，只能服务一个窗口。
// 主窗口用它做自绘标题栏时没问题，但子窗口（设置/断点/网关/AI/详情/重写/拦截器/二维码）
// 也要自绘时，第二个窗口会被 `if subclassed { return }` 直接挡掉，
// 且 origWndProc 会被后者覆盖 ⇒ 前者的消息转发全部错乱（实测）。
// 故改为 map[hwnd]，每个窗口各存各的原始窗口过程。
var (
	wndSubclassed   = map[uintptr]bool{}
	wndOrigWndProc  = map[uintptr]uintptr{}
	wndSubclassLock sync.Mutex
	// titlebarCb 是 titlebarWndProc 的 Windows 回调槽位，全进程只申请一次。
	titlebarCb uintptr

	// 诊断计数：统计 titlebarWndProc 各类消息的派发频次，定位消息泵异常空转源。
	wndMsgTotal       atomic.Uint64
	wndMsgPaint       atomic.Uint64
	wndMsgErase       atomic.Uint64
	wndMsgTimer       atomic.Uint64
	wndMsgNCHitTest   atomic.Uint64
	wndMsgSetCursor   atomic.Uint64
	wndMsgSize        atomic.Uint64
	wndMsgMove        atomic.Uint64
	wndMsgEvalPending atomic.Uint64
	wndMsgLast        atomic.Uint32
)

// isZoomed 包装 IsZoomed：窗口当前是否处于最大化状态。
func isZoomed(hwnd uintptr) bool {
	r, _, _ := procIsZoomed.Call(hwnd)
	return r != 0
}

// titlebarWndProc 替代 webview 原窗口过程：
// 仅拦截 WM_NCCALCSIZE / WM_NCHITTEST，其他消息一律透传给原窗口过程。
//
// 多窗口：本过程被所有自绘窗口共用，故一切「属于哪个窗口」的状态都按 hwnd 查表。
func titlebarWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	wndMsgTotal.Add(1)
	wndMsgLast.Store(msg)
	switch msg {
	case wmPaint:
		wndMsgPaint.Add(1)
	case wmEraseBkgnd:
		wndMsgErase.Add(1)
	case 0x0113: // wmTimer
		wndMsgTimer.Add(1)
	case wmNCHitTest:
		wndMsgNCHitTest.Add(1)
	case wmSetCursor:
		wndMsgSetCursor.Add(1)
	case wmSize:
		wndMsgSize.Add(1)
	case wmMove:
		wndMsgMove.Add(1)
	case wmEvalPending:
		wndMsgEvalPending.Add(1)
	}
	// origProc 取该窗口自己的原始过程；取不到就直接返回 0（避免转发到别的窗口）。
	origProc := func() uintptr {
		wndSubclassLock.Lock()
		p := wndOrigWndProc[hwnd]
		wndSubclassLock.Unlock()
		return p
	}
	pass := func() uintptr {
		r, _, _ := procCallWindowProcW.Call(origProc(), hwnd, uintptr(msg), wParam, lParam)
		return r
	}

	switch msg {
	case wmGetMinMaxInfo:
		// 先透传让系统/原过程填充 ptMaxSize/ptMaxPosition，再按当前显示器 DPI 与工作区
		// 动态覆盖 ptMinTrackSize，避免 webview.SetSize(HintMin) 不感知 DPI 的缺陷。
		r := pass()
		if lParam != 0 {
			if effW, effH, ok := effectiveWindowMinSize(hwnd); ok {
				var mmi minMaxInfo
				procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&mmi)), lParam, unsafe.Sizeof(mmi))
				mmi.ptMinTrackSize.X = effW
				mmi.ptMinTrackSize.Y = effH
				procRtlMoveMemory.Call(lParam, uintptr(unsafe.Pointer(&mmi)), unsafe.Sizeof(mmi))
				return 0
			}
		}
		return r

	case wmNCCalcSize:
		if wParam != 1 {
			break
		}
		// lParam 指向原生 NCCALCSIZE_PARAMS，首字段 rgrc[0] 为建议客户区矩形。
		// 通过 RtlMoveMemory 读写原生内存，避免 uintptr 直接转 unsafe.Pointer。
		if isZoomed(hwnd) {
			// 最大化时系统矩形会超出工作区（含不可见缩放边框），按工作区裁正防裁切。
			mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
			if mon != 0 {
				var mi monitorInfo
				mi.cbSize = uint32(unsafe.Sizeof(mi))
				if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
					rc := mi.rcWork
					procRtlMoveMemory.Call(lParam, uintptr(unsafe.Pointer(&rc)), unsafe.Sizeof(rc))
				}
			}
		}
		// 返回 0：整个窗口矩形都作为客户区，系统不再绘制标题栏。
		return 0

	case wmNCHitTest:
		// 最大化时不出缩放热区（与原生窗口行为一致）。
		if !isZoomed(hwnd) {
			if hit := hitTestResize(hwnd, lParam); hit != 0 {
				return hit
			}
		}
		if s := peekOvSet(hwnd); s != nil && s.snap.visible && s.snap.containsScreen(hwnd, messagePoint(lParam)) {
			return htMaxButton
		}

	case wmSetCursor:
		// 缩放光标：本过程只负责"鼠标正好压在顶层窗口自己身上"的情况
		// （覆盖窗缺失时的兜底）；正常情况由 edgeOverlayProc 接管。
		// 正在系统缩放/移动模态循环时不要插手 —— 那时光标由系统控制。
		if !inSizeMove(hwnd) && applyResizeCursor(hwnd) {
			return 1
		}

	case wmNCActivate:
		// 无边框自绘窗已吃光非客户区，传 lParam = -1 给原过程可阻止系统重绘经典
		// 非客户区边框（杜绝失焦/聚焦瞬间边缘阴影闪一下），同时保持原生激活态与阴影过渡。
		if icon, _, _ := procIsIconic.Call(hwnd); icon == 0 {
			r, _, _ := procCallWindowProcW.Call(origProc(), hwnd, uintptr(msg), wParam, ^uintptr(0))
			return r
		}

	case wmActivate:
		r := pass()
		// 窗口重新获得焦点且未最小化时确认覆盖窗仍在正上方，防止切焦后被渲染子窗压住热区；
		// raiseOverlaysFor 具备快路径，已在正上方时零 Win32 调用，不会引起阴影重算。
		if (wParam&0xffff) != 0 && (wParam>>16) == 0 && !inSizeMove(hwnd) {
			if vis, _, _ := procIsWindowVisible.Call(hwnd); vis != 0 {
				raiseOverlaysFor(hwnd)
			}
		}
		return r

	case wmShowWindow:
		// 窗口从隐藏恢复时补一次覆盖窗维护并复位前端可见态；隐藏时立即收起覆盖窗避免残留。
		// 用消息投递而不是就地执行：避免在 WM_SHOWWINDOW 里重入创建/显示 popup。
		if wParam != 0 {
			procPostMessageW.Call(hwnd, wmOverlayInit, 0, 0)
			postNotifyWinVisible(hwnd, true)
		} else {
			hideOverlays(hwnd)
		}
		return pass()

	case wmCaptionMenu:
		showCaptionMenu(hwnd, winPoint{int32(wParam), int32(lParam)})
		return 0
	case wmCaptionDrag:
		if leftButtonDown() {
			nativeStartDrag(hwnd)
		}
		return 0

	case wmClose:
		// ⚠ 只有**主窗口**关闭时才级联关闭子窗口。
		// 本过程被所有自绘窗口共用，若不判 hwnd，关掉「设置」窗口会把全部窗口全关了
		// （多窗口改造时最容易踩的坑）。
		// 主窗口没有 owner 的子窗口不会随它销毁（为了任务栏独立条目，见
		// settingswindow_windows.go 文件头），而 webview 的窗口引用计数要全部销毁才归零
		// ⇒ 留着会导致 w.Run 不返回、进程残留。
		if isMainWinHwnd(hwnd) {
			// ：主窗口关闭前先让前端落盘历史记录（WebView2 关闭窗口
			// 不执行 beforeunload，见 MicrosoftEdge/WebView2Feedback#4872）。
			// 首次 WM_CLOSE 只发起「保存 + 回电」，等 JS 调 winFinishClose 或超时兜底
			// 再真正关闭；重复 WM_CLOSE 在保存中一律忽略。
			if mainCloseShouldDefer(hwnd) {
				return 0
			}
			closeTrace("wm-close-real")
			closeSettingsWindowNow()
			closeRewriteWindowNow()
			closeDetailWindowNow()
			closeBreakpointWindowsNow()
			closeGatewayWindowNow()
			closeMirrorScriptWindowsNow()
			closeQRWindowNow()
			closeAIWindowNow()
			closeSSLWindowNow()
			closeToolWindowsNow() // ：六个工具窗口
			closeRewriteEditWindowsNow()
			closeDynamicAssistWindowNow()
			closeModifyAssistWindowNow()
			closeBpEditWindowsNow()
			closeChildShellPoolNow()
			return pass()
		}
		// 独立编辑子窗（重写详情/断点详情等）走 Alt+F4 / 系统菜单 / 任务栏关闭时，
		// 先交由前端脏确认钩子询问是否放弃未保存修改，前端确认放行后再真正销毁。
		if childCloseShouldDefer(hwnd) {
			return 0
		}
		// ：子窗口「关闭 = 隐藏」。重开走 ShowWindow，不再重建 WebView2、
		// 不再重新解析 1.2MB 页面（实测重开 <50ms，原来每次 0.6s）。
		// 真正销毁由 closeXxxWindowNow / LRU 淘汰走 forceCloseChildWindow。
		if hideChildWindow(hwnd) {
			return 0
		}
		return pass()

	case wmSize:
		stopSnap(hwnd)
		r := pass()
		// 最小化：收起覆盖窗，并通知前端进入后台休眠态，停止无意义的定时刷新与渲染。
		// 这里用 post* 版本：同步 Eval 会在 WM_SIZE 栈上重入 WebView2 的消息泵。
		if wParam == sizeMinimized {
			hideOverlays(hwnd)
			postNotifyWinVisible(hwnd, false)
			if !isMainWinHwnd(hwnd) {
				scheduleSuspendMinimizedChild(hwnd)
			}
			return r
		}
		if !isMainWinHwnd(hwnd) {
			resumeChildWebView(hwnd)
		}
		postNotifyWinVisible(hwnd, true)
		if wParam == sizeMaximized {
			postNotifyWinMaxState(hwnd, true)
		} else if wParam == sizeRestored {
			postNotifyWinMaxState(hwnd, false)
		}
		// 拖拽/缩放模态循环中的持续 WM_SIZE 不重定位覆盖窗口（循环期间它们已隐藏，
		// 避免分层 popup 逐帧合成产生黑帧），退出时由 WM_EXITSIZEMOVE 统一布局。
		if !inSizeMove(hwnd) {
			layoutOverlays(hwnd)
		}
		return r

	case wmSysCommand:
		// 任务栏右键「最小化」/ Win+↓ 等走 SC_MINIMIZE，不经过 nativeMinimize，
		// 同样要在系统交接激活之前收起覆盖窗（坑 #397）。
		if wParam&0xFFF0 == scMinimize {
			hideOverlays(hwnd)
		}

	case wmMove:
		// popup 覆盖窗口用屏幕坐标，窗口整体移动（尺寸不变、无 WM_SIZE）时也要跟随。
		r := pass()
		if !inSizeMove(hwnd) {
			layoutOverlays(hwnd)
		}
		return r

	case wmSettingChange:
		// 系统外观切换时由主窗异步刷新 Go 侧缓存并在 system 模式下广播，避免阻塞 WndProc。
		if isMainWinHwnd(hwnd) && isImmersiveColorSetParam(lParam) {
			go func() {
				if uiServerRef != nil {
					uiServerRef.NotifySystemThemeChanged()
				}
			}()
		}

	case wmDpiChanged:
		stopSnap(hwnd)
		r := pass()
		layoutOverlays(hwnd)
		if inSizeMove(hwnd) {
			winMinSizes.markPendingAdjust(hwnd)
		} else {
			ensureWindowWithinMinAndWorkArea(hwnd)
		}
		return r

	case wmDisplayChange:
		r := pass()
		if inSizeMove(hwnd) {
			winMinSizes.markPendingAdjust(hwnd)
		} else {
			ensureWindowWithinMinAndWorkArea(hwnd)
		}
		return r

	case wmEnterSizeMove:
		// 进入系统原生的移动/缩放模态循环：先隐藏所有覆盖窗口。
		// hit-test 在鼠标按下的那一刻已经完成，隐藏不影响正在进行的拖拽/缩放，
		// 同时彻底杜绝循环期间分层窗口逐帧移动/合成出现的黑块闪烁。
		r := pass()
		setInSizeMove(hwnd, true)
		hideOverlays(hwnd)
		return r

	case wmExitSizeMove:
		// 退出模态循环：恢复标记；若拖拽期间触发过 DPI/屏幕变化，此时再温和抬升并夹回工作区，
		// 最后按最终几何重新摆放覆盖窗口。
		r := pass()
		setInSizeMove(hwnd, false)
		if winMinSizes.takePendingAdjust(hwnd) {
			ensureWindowWithinMinAndWorkArea(hwnd)
		}
		layoutOverlays(hwnd)
		return r

	case wmDestroy:
		// 先透传给原过程（确保 webview 的 on_window_destroyed 正常递减引用计数），
		// 再清理最小尺寸登记避免 HWND 复用串味。
		r := pass()
		clearWindowMinSize(hwnd)
		return r

	case wmEraseBkgnd:
		// 启动画面整片自绘（紧随其后的 WM_PAINT 会填满），跳过擦底以免闪一下。
		if bootScreenActive() {
			return 1
		}
		// WebView2 首帧/resize 覆盖客户区之前可能露出窗口底，按当前主题底色擦底，避免双主题互闪。
		var erc winRect
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&erc)))
		brush := currentThemeBgBrush()
		procFillRect.Call(wParam, uintptr(unsafe.Pointer(&erc)), brush)
		return 1

	case wmOverlayInit:
		maintainTick(hwnd, false)
		return 0

	case wmEvalPending:
		// 消费 postWindowEval 排队的脚本：只能在 UI 线程执行，且不能在投递方的
		// 栈上执行（投递方可能是 WndProc 或 Bind 回调，见 postWindowEval）。
		queue := evalPendingQ.drain(hwnd)
		if len(queue) == 0 {
			return 0
		}
		if w := windowView(hwnd); w != nil {
			for _, js := range queue {
				w.Eval(js)
			}
		}
		return 0

	case wmCloseFlush:
		// 退出前的页面落盘脚本：**必须在本线程（UI 线程）执行 Eval**，
		// webview 的 eval_impl 不 dispatch（见 mainCloseShouldDefer 的说明）。
		if isMainWinHwnd(hwnd) {
			if w := windowView(hwnd); w != nil {
				closeTrace("flush-eval")
				w.Eval(`(function(){
  try {
    if (window.__qingFlushHistory) { Promise.resolve(window.__qingFlushHistory()).catch(function(){}); return; }
  } catch (e) {}
  if (window.winFinishClose) window.winFinishClose();
})()`)
			}
		}
		return 0

	case wmChildCloseConfirm:
		// 与 wmCloseFlush 同理：必须在 UI 线程调用 Eval；若页面未注册关闭确认钩子则直接放行。
		if !isMainWinHwnd(hwnd) {
			if w := windowView(hwnd); w != nil {
				w.Eval(`(function(){
  try {
    if (typeof window.__qingBeforeChildClose === 'function') {
      Promise.resolve(window.__qingBeforeChildClose()).catch(function(){});
      return;
    }
  } catch (e) {}
  if (window.winFinishClose) window.winFinishClose();
})()`)
			} else {
				nativeFinishClose(hwnd)
			}
		}
		return 0

	case wmCloseOverlay:
		// 关闭提示改在**页面内**显示（与启动画面同款 #bootMask），不再起独立覆盖窗：
		// 页面遮罩天然跟随主题、跟随窗口尺寸，也不会盖出「卡片浮在窗口中间」的割裂感。
		// 关闭慢时 page/JS 可能已经卡住 —— 这里只是同步 Eval（不阻塞），
		// 真正的「必须出现」由 300ms 延迟 + 页面自身的样式保证。
		if isMainWinHwnd(hwnd) {
			if w := windowView(hwnd); w != nil {
				closeTrace("exit-mask")
				w.Eval(`(function(){
  var m = document.getElementById('bootMask');
  if (!m) return;
  var t = document.getElementById('bootText');
  if (t) t.textContent = (window.QI18N && window.QI18N.t) ? window.QI18N.t('boot.exiting') : 'Exiting…';
  m.style.display = 'flex';
  m.style.opacity = '1';
  m.classList.remove('hide');
  m.style.pointerEvents = 'auto';
})()`)
			}
		}
		return 0

	case wmBootScreenDone:
		// 只认启动画面所属窗口发来的收尾，别让任意子窗口把主窗画面停掉。
		if bootScreenOwns(hwnd) {
			// 先让 WebView2 子控件显示，再停掉主窗口自绘 —— 顺序反了会露一帧空白。
			// 控件背景透明（QING_WEBVIEW_BG_ALPHA=0），页面画出首帧前仍然是原生画面。
			showWebViewWidget(hwnd)
			stopBootScreen(hwnd)
		}
		return 0

	case wmPaint:
		if bootScreenActive() {
			var ps paintStruct
			hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			paintBootScreen(hwnd, hdc)
			procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
			return 0
		}

	case wmTimer:
		if wParam == timerSnap {
			pollSnap(hwnd)
			return 0
		}
		if wParam == timerOverlay {
			maintainTick(hwnd, true)
			return 0
		}
		if wParam == timerBootTick {
			if bootScreenActive() {
				procInvalidateRect.Call(hwnd, 0, 0)
			}
			return 0
		}
	}
	return pass()
}

// hitTestResize 判断鼠标是否落在窗口四周的缩放热区，返回对应的 HT* 值；
// 不在热区则返回 0，交由默认处理（即 HTCLIENT）。
func hitTestResize(hwnd uintptr, lParam uintptr) uintptr {
	// lParam 的低/高字是鼠标的屏幕坐标，需按有符号 16 位解析（多显示器可能为负）。
	x := int32(int16(uint16(lParam & 0xffff)))
	y := int32(int16(uint16((lParam >> 16) & 0xffff)))
	return hitTestResizeAt(hwnd, x, y)
}

// hitTestResizeAt 是 hitTestResize 的「屏幕坐标」版本：WM_SETCURSOR 的 lParam
// 不携带坐标（低字是命中码），只能自己取鼠标位置后走这一条。
func hitTestResizeAt(hwnd uintptr, x, y int32) uintptr {
	var rc winRect
	if ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ret == 0 {
		return 0
	}

	// 热区宽度按窗口所在显示器 DPI 缩放（GetDpiForWindow 失败时按 96 处理）。
	bw := int32(resizeBorderDIP)
	if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi != 0 {
		bw = resizeBorderDIP * int32(dpi) / 96
	}

	onLeft := x >= rc.Left && x <= rc.Left+bw
	onRight := x <= rc.Right && x >= rc.Right-bw
	onTop := y >= rc.Top && y <= rc.Top+bw
	onBottom := y <= rc.Bottom && y >= rc.Bottom-bw

	// 角优先于边，角落区域返回对角缩放标识。
	switch {
	case onTop && onLeft:
		return htTopLeft
	case onTop && onRight:
		return htTopRight
	case onBottom && onLeft:
		return htBottomLeft
	case onBottom && onRight:
		return htBottomRight
	case onLeft:
		return htLeft
	case onRight:
		return htRight
	case onTop:
		return htTop
	case onBottom:
		return htBottom
	}
	return 0
}

// resizeCursorFor 把缩放命中码映射到系统光标；非缩放命中返回 0。
func resizeCursorFor(ht uintptr) uintptr {
	switch ht {
	case htLeft, htRight:
		return idcSizeWE
	case htTop, htBottom:
		return idcSizeNS
	case htTopLeft, htBottomRight:
		return idcSizeNWSE
	case htTopRight, htBottomLeft:
		return idcSizeNESW
	}
	return 0
}

// applyResizeCursor 按当前鼠标屏幕位置给窗口设置缩放光标。
// 返回 true 表示光标已由本函数接管（调用方应在 WM_SETCURSOR 里返回 1）。
//
// 为什么必须显式设：窗口用 WM_NCCALCSIZE 把非客户区吃光后，系统不再替它画
// 缩放光标；而边缘那 8px 又是透明覆盖窗（类光标 = 箭头）。两边都不做这件事，
// 用户看到的就是「边缘永远没有双箭头」。
func applyResizeCursor(hwnd uintptr) bool {
	var p winPoint
	if ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p))); ok == 0 {
		return false
	}
	idc := resizeCursorFor(hitTestResizeAt(hwnd, p.X, p.Y))
	if idc == 0 {
		return false
	}
	// 必须先用 LoadCursorW 把库存资源 ID 换成 HCURSOR 句柄再 SetCursor。
	// 直接 SetCursor(32644) 传的是整数（资源 ID），不是句柄，光标不生效。
	hcur, _, _ := procLoadCursorW.Call(0, idc)
	if hcur == 0 {
		return false
	}
	procSetCursor.Call(hcur)
	return true
}

// extendClientArea 安装窗口子类，移除系统标题栏并保留阴影/缩放/Aero Snap。
// 多窗口：每个窗口各存自己的原始窗口过程，互不覆盖。
func extendClientArea(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	wndSubclassLock.Lock()
	already := wndSubclassed[hwnd]
	wndSubclassLock.Unlock()
	if already {
		return
	}

	prev, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlpWndProc)
	if prev == 0 {
		return
	}
	// 全局只创建一个 wndproc 回调（syscall.NewCallback 每次都分配一个 Windows
	// 回调槽位，且不会释放；9 个窗口各建一次就是纯泄漏）。共用同一个回调本来就是
	// 多窗口版的设计前提：所有「属于哪个窗口」的状态都按 hwnd 查表。
	if titlebarCb == 0 {
		titlebarCb = syscall.NewCallback(titlebarWndProc)
	}
	ret, _, _ := procSetWindowLongPtrW.Call(hwnd, gwlpWndProc, titlebarCb)
	if ret == 0 {
		return // 设置失败则保持原样，避免窗口无过程
	}

	wndSubclassLock.Lock()
	wndOrigWndProc[hwnd] = prev
	wndSubclassed[hwnd] = true
	wndSubclassLock.Unlock()

	// 覆盖窗口的窗口过程回调（只需创建一次，供注册窗口类使用）。
	if snapCb == 0 {
		snapCb = syscall.NewCallback(snapButtonProc)
	}
	if edgeCb == 0 {
		edgeCb = syscall.NewCallback(edgeOverlayProc)
	}
	// 仅在窗口已可见时立即挂载覆盖窗；延迟显示的子窗等真正 ShowWindow 时由
	// WM_SHOWWINDOW 触发，避免隐藏期抢先弹出 4 条 popup 引发首帧阴影闪烁。
	if vis, _, _ := procIsWindowVisible.Call(hwnd); vis != 0 {
		procPostMessageW.Call(hwnd, wmOverlayInit, 0, 0)
	}
	procSetTimer.Call(hwnd, timerOverlay, 300, 0)

	// 向下扩展 1px 框架：保留 DWM 窗口阴影与最大化/贴靠动画。
	m := dwmMargins{Bottom: 1}
	procDwmExtendFrameIntoCli.Call(hwnd, uintptr(unsafe.Pointer(&m)))

	// 通知框架立即按新的非客户区策略重算并重绘。
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
}

// ---------- 离开消息栈的 Eval 投递 ----------

// evalPendingQ 按 hwnd 存放待执行脚本（状态机本体见 windowqueue.go）。
var evalPendingQ = newEvalQueue()

// postWindowEval 把脚本挂到目标窗口名下，并投递 wmEvalPending 让它在 UI 线程的
// 消息循环里执行。
//
// 为什么不能直接 Eval：本函数的调用点都在 WndProc（WM_SIZE / WM_CLOSE）或
// WebMessageReceived 回调栈上，那里同步调 Eval 会在 WebView2 正在派发消息时
// 重入 COM，脚本可能不执行，关闭时还会与消息泵互等卡死。
// 同一条消息包住整批脚本，避免一次 resize 连发几十条 PostMessage。
func postWindowEval(hwnd uintptr, js string) {
	if hwnd == 0 || js == "" {
		return
	}
	evalPendingQ.push(hwnd, js)
	procPostMessageW.Call(hwnd, wmEvalPending, 0, 0)
}

// ---- 供前端调用的窗口操作（通过 webview.Bind 暴露为页面全局 JS 函数）----

func nativeMinimize(hwnd uintptr) {
	// 先收起覆盖窗再 SW_MINIMIZE（坑 #397）：SW_MINIMIZE 把激活交给 Z 序里
	// 下一个顶层窗口，覆盖窗接住后就成为 lastActivePopup，Alt+Tab 再也切不回来。
	hideOverlays(hwnd)
	procShowWindow.Call(hwnd, swMinimize)
}

func nativeToggleMaximize(hwnd uintptr) {
	if isZoomed(hwnd) {
		procShowWindow.Call(hwnd, swRestore)
	} else {
		procShowWindow.Call(hwnd, swMaximize)
	}
}

func nativeIsMaximized(hwnd uintptr) bool {
	return isZoomed(hwnd)
}

// nativeClose 走标准 WM_CLOSE 关闭流程，webview 窗口过程会正常销毁窗口、结束 Run。
func nativeClose(hwnd uintptr) {
	procPostMessageW.Call(hwnd, wmClose, 0, 0)
}

// ---------- 主窗口关闭前落盘历史 ----------
//
// 背景：WebView2 关闭窗口时**不执行** beforeunload / unload（MicrosoftEdge/
// WebView2Feedback#4872 已确认）。历史记录必须在窗口销毁前显式保存，否则
// 「退出应用时保存历史」永远少最后一批。
//
// 流程：
// 1. WM_CLOSE 首次到达 → mainCloseShouldDefer 返回 true，拦下关闭；
// 2. 调页面 window.__qingFlushHistory（async，保存完自己调 winFinishClose）；
// 3. winFinishClose → nativeFinishClose → 标记完成 + 再 PostMessage(WM_CLOSE)；
// 4. 第二次 WM_CLOSE 看到主状态已完成 → 放行，正常销毁窗口；
// 5. 20 秒兜底：JS 报错/老页面没有该函数时也要能退出（绝不卡住用户）。
var (
	mainCloseMu      sync.Mutex
	mainCloseWaiting bool // 已发起保存、正在等回电
	mainCloseDone    bool // 回电/兜底已触发，下一次 WM_CLOSE 放行
)

func mainCloseShouldDefer(hwnd uintptr) bool {
	mainCloseMu.Lock()
	if mainCloseDone {
		mainCloseDone = false
		mainCloseWaiting = false
		mainCloseMu.Unlock()
		return false // 放行：真正关闭
	}
	if mainCloseWaiting {
		mainCloseMu.Unlock()
		return true // 保存中，忽略重复关闭
	}
	w := windowView(hwnd)
	if w == nil {
		mainCloseMu.Unlock()
		return false
	}
	mainCloseWaiting = true
	mainCloseMu.Unlock()

	closeTraceBegin(hwnd)
	scheduleCloseOverlay(hwnd)

	// 页面没定义 __qingFlushHistory（旧版 UI / 非主界面）时立刻回电，别白等兜底超时。
	//
	// ⚠ ：必须回到 UI 线程再 Eval —— third_party/webview 的 eval_impl 是
	// `m_webview->ExecuteScript(...)` **直接在当前线程调用**（webview.h:3427-3430，没有
	// dispatch_impl 那层 PostMessageW）。在 goroutine 里调 = 跨线程调 COM，错误被 handler
	// 吞掉、脚本永不执行 ⇒ 每次关闭都白等满 20 秒兜底（实测 TAG=close 只有 fallback-20s，
	// 前端 js-start / 后端 be-save-recv 一行都没有）。
	procPostMessageW.Call(hwnd, wmCloseFlush, 0, 0)
	closeTrace("flush-post")
	go func() {
		// 落盘可能要把整批会话的响应正文复制到历史目录；给足 20 秒，避免「保存没完窗口先关」。
		time.Sleep(20 * time.Second)
		mainCloseMu.Lock()
		if mainCloseDone {
			mainCloseMu.Unlock()
			return
		}
		mainCloseDone = true
		mainCloseWaiting = false
		mainCloseMu.Unlock()
		closeTrace("fallback-20s")
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}()
	return true
}

// mainCloseStillWaiting 供关闭覆盖窗的延迟显示判断：等回电期间才需要提示。
func mainCloseStillWaiting() bool {
	mainCloseMu.Lock()
	defer mainCloseMu.Unlock()
	return mainCloseWaiting && !mainCloseDone
}

// childCloseConfirm 记录「哪些子窗关前要脏确认、哪些已放行、哪些正在等回电」。
// 状态机本体见 windowqueue.go（不依赖 CGO，可单测）。
var childCloseConfirm = newCloseConfirmState()

// childCloseConfirmTimeout 是脏确认的兜底超时：页面卡死或没注册钩子时，
// 用户点关闭必须还能关掉（否则只能杀进程）。
const childCloseConfirmTimeout = 5 * time.Second

// markChildCloseConfirmHwnd 登记该子窗口在收到原生 WM_CLOSE 时需先经前端脏确认。
func markChildCloseConfirmHwnd(hwnd uintptr) {
	childCloseConfirm.mark(hwnd)
}

// unmarkChildCloseConfirmHwnd 在子窗口销毁后清理登记，避免系统复用 hwnd 时误拦截。
func unmarkChildCloseConfirmHwnd(hwnd uintptr) {
	childCloseConfirm.unmark(hwnd)
}

func childCloseShouldDefer(hwnd uintptr) bool {
	if hwnd == 0 || isMainWinHwnd(hwnd) {
		return false
	}
	wait, post := childCloseConfirm.begin(hwnd)
	if !wait {
		return false // 不需要确认，或前端已确认放行（防死循环）
	}
	if !post {
		return true // 已投递、正在等回电：重复关闭不再弹第二个确认框
	}
	if windowView(hwnd) == nil {
		// 没有可询问的页面：撤销等待态，走正常关闭。
		childCloseConfirm.cancelWait(hwnd)
		return false
	}
	procPostMessageW.Call(hwnd, wmChildCloseConfirm, 0, 0)
	// 页面可能已经卡死，永远不回调 winFinishClose；到点强制放行。
	time.AfterFunc(childCloseConfirmTimeout, func() { childCloseConfirmExpire(hwnd) })
	return true
}

// childCloseConfirmExpire 处理脏确认超时：仅当该窗口仍处于等待态且仍然存活时放行。
// 窗口已被销毁或 hwnd 被系统复用时状态机里已没有等待态，不会误放行。
func childCloseConfirmExpire(hwnd uintptr) {
	if !childCloseConfirm.timeout(hwnd) {
		return
	}
	if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
		return
	}
	nativeFinishClose(hwnd)
}

// nativeFinishClose 由页面在历史落盘完成后（主窗）或脏确认放行后（编辑子窗）调用。
func nativeFinishClose(hwnd uintptr) {
	if !isMainWinHwnd(hwnd) {
		if hwnd == 0 {
			return
		}
		childCloseConfirm.approve(hwnd)
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
		return
	}
	mainCloseMu.Lock()
	if !mainCloseWaiting || mainCloseDone {
		mainCloseMu.Unlock()
		return
	}
	mainCloseDone = true
	mainCloseWaiting = false
	mainCloseMu.Unlock()
	closeTrace("js-finish")
	procPostMessageW.Call(hwnd, wmClose, 0, 0)
}

// nativeStartDrag 进入系统原生标题栏拖拽循环（自带 Aero Snap 贴靠预览）。
// 经典做法：先释放鼠标捕获，再同步发送 WM_NCLBUTTONDOWN/HTCAPTION。
func nativeStartDrag(hwnd uintptr) {
	procReleaseCapture.Call()
	var p winPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	procSendMessage.Call(hwnd, wmNCLButtonDown, htCaption, packMessagePoint(p))
}

func isImmersiveColorSetParam(lParam uintptr) bool {
	if lParam == 0 {
		return false
	}
	const want = "ImmersiveColorSet"
	base := unsafe.Pointer(lParam)
	for i := 0; i < len(want); i++ {
		if *(*uint16)(unsafe.Add(base, uintptr(i)*2)) != uint16(want[i]) {
			return false
		}
	}
	return *(*uint16)(unsafe.Add(base, uintptr(len(want))*2)) == 0
}

// setupWindowControls 移除系统标题栏，并把窗口控制函数绑定给前端页面。
// 必须在 w.Navigate 之前调用，保证绑定的 JS 函数在页面首屏脚本执行前注入。
//
// isMain=true 时把该窗口登记为「主窗口」—— 只有它能在 WM_CLOSE 时级联关掉子窗口。
// 子窗口（设置/断点/网关/AI/详情/重写/拦截器/二维码）传 false。
func setupWindowControls(w webview.WebView, hwnd uintptr) {
	if tid, _, _ := procGetCurrentThreadId.Call(); tid != 0 {
		atomic.StoreUint32(&uiThreadID, uint32(tid))
	}
	if hwnd != 0 {
		mainWinHwnd = hwnd
	}
	setupWindowControlsCommon(w, hwnd)
}

// setupChildWindowControls 给子窗口装自绘标题栏（不登记为主窗口）。
func setupChildWindowControls(w webview.WebView, hwnd uintptr) {
	setupWindowControlsCommon(w, hwnd)
}

func setupWindowControlsCommon(w webview.WebView, hwnd uintptr) {
	registerWindowView(hwnd, w)
	extendClientArea(hwnd)
	w.Bind("winMinimize", func() { nativeMinimize(hwnd) })
	w.Bind("winToggleMaximize", func() { nativeToggleMaximize(hwnd) })
	w.Bind("winClose", func() { nativeClose(hwnd) })
	// 前端历史记录落盘完成后回电：主窗口走这里才真正销毁（见 mainCloseShouldDefer）。
	w.Bind("winFinishClose", func() { nativeFinishClose(hwnd) })
	w.Bind("winClosePromptShown", func() { childCloseConfirm.markPrompting(hwnd) })
	w.Bind("winCancelClose", func() { childCloseConfirm.cancelWait(hwnd) })
	w.Bind("winIsMaximized", func() bool { return nativeIsMaximized(hwnd) })
	w.Bind("winStartDrag", func() { procPostMessageW.Call(hwnd, wmCaptionDrag, 0, 0) })
	w.Bind("winShowSystemMenu", func(x, y int32) { procPostMessageW.Call(hwnd, wmCaptionMenu, uintptr(x), uintptr(y)) })
	w.Bind("winArmSnap", func(l, t, r, b int32) { armSnap(hwnd, winRect{l, t, r, b}) })
}
