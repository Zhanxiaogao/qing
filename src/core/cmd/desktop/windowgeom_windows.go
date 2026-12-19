//go:build windows

package main

// 窗口几何（位置 / 大小 / 最大化状态）记忆。
//
// 需求：主应用启动时直接以「上次的位置与大小」出现，而不是先闪一个默认小窗
// 再跳过去（配合 third_party/webview_go 的 QING_WEBVIEW_DEFER_SHOW 补丁）。
//
// 为什么用 GetWindowPlacement 而不是 GetWindowRect：
// - 最小化时 GetWindowRect 返回 -32000 之类的哨兵坐标；
// - 最大化时返回的是「最大化后的全屏矩形」，拿它当还原尺寸会让下次启动
// 直接铺满屏幕。
//
// GetWindowPlacement 的 rcNormalPosition 始终是「还原态矩形」，showCmd 则告诉你
// 关闭前是最大化、还原还是最小化 —— 正好是要记的东西。

import (
	"os"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"qing/core/internal/shellgeom"

	webview "github.com/webview/webview_go"
)

const swShowMaximized = 3 // SW_SHOWMAXIMIZED

var procGetWindowPlacement = user32.NewProc("GetWindowPlacement")

// windowPlacement 等价于 Win32 WINDOWPLACEMENT（44 字节，全 4 字节对齐）。
type windowPlacement struct {
	length           uint32
	flags            uint32
	showCmd          uint32
	ptMinPosition    winPoint
	ptMaxPosition    winPoint
	rcNormalPosition winRect
}

// winGeom 是持久化的窗口几何。
//
// （mac-parity #4）：五字段 schema 抽为双壳共享的 internal/shellgeom 包
// （同一份字段定义、同一套 key 命名与落盘格式，Windows 壳与 mac 壳的几何文件可互读）。
// 这里用类型别名把既有调用点原样保留 —— 落盘 JSON 键仍是大写 X/Y/W/H/Maximized、
// 两空格 MarshalIndent，磁盘格式零变化。
type winGeom = shellgeom.Geom

// 位置/大小变化后写盘的最小间隔，避免拖动过程中频繁写文件。
const winGeomSaveInterval = 1200 * time.Millisecond

// loadWinGeom 读取记住的窗口几何；文件缺失或数据明显不合法时返回 false。
// 读取/校验（W<400 || H<300 拒绝）逻辑在 shellgeom.Load，行为与旧实现一致。
func loadWinGeom(name string) (winGeom, bool) {
	return shellgeom.Load(name)
}

// saveWinGeom 记住窗口几何（失败静默：不是关键路径）。
// 落盘逻辑（自动建目录 0755、两空格 MarshalIndent、文件 0644）在 shellgeom.Save，
// 字节级复刻旧实现。
func saveWinGeom(name string, g winGeom) {
	shellgeom.Save(name, g)
}

// queryWinGeom 取窗口当前的「还原态几何 + 是否最大化」。
func queryWinGeom(hwnd uintptr) (winGeom, bool) {
	if hwnd == 0 {
		return winGeom{}, false
	}
	wp := windowPlacement{length: uint32(unsafe.Sizeof(windowPlacement{}))}
	ret, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
	if ret == 0 {
		return winGeom{}, false
	}
	r := wp.rcNormalPosition
	w, h := r.Right-r.Left, r.Bottom-r.Top
	if w < 400 || h < 300 {
		return winGeom{}, false
	}
	return winGeom{
		X: r.Left, Y: r.Top, W: w, H: h,
		Maximized: wp.showCmd == swShowMaximized,
	}, true
}

// trackMainWindowGeom 轮询跟踪主窗口几何，有变化就节流落盘；窗口销毁时保存最后一次。
//
// 为什么轮询：窗口关闭走的是系统路径（WM_CLOSE → DestroyWindow），
// Go 侧拿不到回调，窗口一旦销毁就再也读不到它的矩形了。
func trackMainWindowGeom(hwnd uintptr, name string) {
	var last winGeom
	have := false
	var lastSaved time.Time

	for {
		time.Sleep(700 * time.Millisecond)

		if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
			break
		}
		g, ok := queryWinGeom(hwnd)
		if !ok {
			continue
		}
		changed := !have || g != last
		last, have = g, true
		if changed && time.Since(lastSaved) >= winGeomSaveInterval {
			saveWinGeom(name, g)
			lastSaved = time.Now()
		}
	}

	if have {
		saveWinGeom(name, last)
	}
}

// centeredPosOnPrimary 返回「在主显示器工作区居中」的窗口左上角坐标。
func centeredPosOnPrimary(w, h int32) (int32, int32) {
	// hwnd=0 → 返回主显示器
	mon, _, _ := procMonitorFromWindow.Call(0, monitorDefaultToNearest)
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

// ---- 主窗口：几何恢复 + 显示 ----

const mainWinGeomName = "main-window"

var (
	mainWinShownFlag int32
	pendingMaximize  bool
)

// restoreMainWindowGeom 恢复主窗口几何；首次运行用默认尺寸并居中。
//
// 调用时机是「窗口已创建但还没显示」，所以这里只摆放几何 ——
// 最大化推迟到真正显示时再应用（ShowWindow(SW_MAXIMIZE) 会顺带把窗口显示出来，
// 在这里调用就等于提前显示了）。
func restoreMainWindowGeom(w webview.WebView, hwnd uintptr) {
	applyMainWindowGeom(hwnd)
	_ = w // 非 Windows 平台才需要它来 SetSize（见 windowgeom_other.go）
}

// applyMainWindowGeom 只摆几何（不看 webview 实例），供启动画面在窗口显示前复用。
func applyMainWindowGeom(hwnd uintptr) {
	const defW, defH = 1440, 900

	g, ok := loadWinGeom(mainWinGeomName)
	if !ok {
		x, y := centeredPosOnPrimary(defW, defH)
		procMoveWindow.Call(hwnd, uintptr(x), uintptr(y), defW, defH, 1)
		return
	}
	pendingMaximize = g.Maximized
	// 已最大化时**不能**再 MoveWindow：最大化状态下改几何会把窗口挪到「还原矩形」
	// 的位置、而 IsZoomed 仍为真 ⇒ 窗口只占屏幕一角、页面按整屏布局被裁掉
	// 。
	// 启动画面早已摆过一次几何，这里直接跳过即可。
	if isZoomed(hwnd) {
		return
	}
	procMoveWindow.Call(hwnd, uintptr(g.X), uintptr(g.Y),
		uintptr(g.W), uintptr(g.H), 1)
}

// showMainWindow 显示主窗口。**只能在 UI 线程调用**，且只生效一次。
//
// 为什么由 Go 侧负责显示、而不是让 webview 库在内部显示：
// 库的 `embed` 里有一串提前返回（环境创建失败 / 拿到 WM_QUIT /
// controller 为空都会直接 return false）。曾经把「显示窗口」放在那条路径的末尾，
// 结果一旦走到提前返回，**就再没有任何东西会显示窗口** —— 进程活着、窗口永不出现，
// 用户表现为「双击没反应」（实测事故，见 SKILL 第 8 节 #40）。
func showMainWindow(hwnd uintptr) {
	if !atomic.CompareAndSwapInt32(&mainWinShownFlag, 0, 1) {
		return
	}
	if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
		return
	}
	if pendingMaximize {
		procShowWindow.Call(hwnd, swMaximize)
	} else {
		procShowWindow.Call(hwnd, swShow)
	}
	procSetForegroundWindow.Call(hwnd)
}

// ---- 子窗口（设置 / 重写 / AI / 详情 / 断点 / 网关 / 执行器 / 二维码）：几何记忆 + 显示 ----

var procMonitorFromPoint = user32.NewProc("MonitorFromPoint")

// winWorkAreaFor 返回「点 (x,y) 所在显示器」的工作区。
//
// 为什么按坐标问而不是按窗口问：这里要校验的是**刚从磁盘读出来的**几何，
// 此刻窗口还不存在（或还没摆到那个位置），只能从坐标反查显示器。
//
// ⚠ POINT 是 8 字节 by-value 结构，x64 下整体占**一个**参数槽 ⇒ 必须把 X/Y
// 打包进同一个 uintptr。拆成两个参数传会把 y 读成 x 的高位（负数会变成 -1），
// 于是「在哪台显示器」判错。
func winWorkAreaFor(x, y int32) (winRect, bool) {
	pt := uintptr(uint32(x)) | uintptr(uint32(y))<<32
	mon, _, _ := procMonitorFromPoint.Call(pt, monitorDefaultToNearest)
	if mon == 0 {
		// 兜底：hwnd=0 ⇒ 主显示器（不会比「没有工作区」更糟）
		mon, _, _ = procMonitorFromWindow.Call(0, monitorDefaultToNearest)
	}
	if mon == 0 {
		return winRect{}, false
	}
	mi := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ret, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ret == 0 {
		return winRect{}, false
	}
	return mi.rcWork, true
}

// loadChildGeom 读取子窗口几何；读不到（或数据不可用）时返回「默认尺寸、居中于主窗口
// 所在显示器」的几何，并把第二个返回值置 false。
//
// 自愈：旧版本子窗口用 GetWindowRect 轮询保存位置，最大化时存下的是
// 「工作区 + 四周 8px 不可见边框」的超屏矩形（本机实测 -8,-8,1936,1048）。
// 这类几何如果再被 MoveWindow 回去，得到的是「看着铺满屏幕、但不是 WS_MAXIMIZE」
// 的窗口 —— 标题栏按钮状态与观感不符（正是本次要修的缺陷）。
// 因此凡「超出所在显示器工作区」或「整块落在屏幕外」的几何一律当坏数据：
// 换成默认尺寸居中，并立刻重写文件（下次读到的就是干净的）。
func loadChildGeom(name string, defW, defH int32, mainHwnd uintptr) (winGeom, bool) {
	defaultGeom := func() winGeom {
		x, y := centeredPos(mainHwnd, defW, defH)
		return winGeom{X: x, Y: y, W: defW, H: defH}
	}

	g, ok := loadWinGeom(name)
	if !ok || g.W < 300 || g.H < 240 {
		return defaultGeom(), false
	}
	if work, ok := winWorkAreaFor(g.X, g.Y); ok {
		workW, workH := work.Right-work.Left, work.Bottom-work.Top
		offScreen := g.X >= work.Right || g.Y >= work.Bottom ||
			g.X+g.W <= work.Left || g.Y+g.H <= work.Top
		if g.W > workW || g.H > workH || offScreen {
			g = defaultGeom()
			saveWinGeom(name, g)
			return g, false
		}
	}
	return g, true
}

// saveChildGeom 记住子窗口几何（失败静默：不是关键路径）。
func saveChildGeom(name string, g winGeom) {
	saveWinGeom(name, g)
}

// showChildWindowAt 按记住的状态显示子窗口并置前。**只能在 UI 线程调用**。
//
// 最大化必须用 SW_MAXIMIZE，而不是「MoveWindow 到最大化矩形」：
// 后者只改了窗口矩形，IsZoomed 仍是 false ⇒ 前端（每 600ms 查一次
// winIsMaximized）会把标题栏按钮画成「最大化」图标，与窗口观感矛盾。
func showChildWindowAt(hwnd uintptr, name string) {
	if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
		return
	}
	if g, ok := loadWinGeom(name); ok && g.Maximized {
		procShowWindow.Call(hwnd, swMaximize)
	} else {
		procShowWindow.Call(hwnd, swShow)
	}
	procUpdateWindow.Call(hwnd)
	bringToTop(hwnd)
	// 窗口已显形并置前后再对齐覆盖窗，确保首次显示一步就位、无额外 z-order 跳闪。
	ensureOverlays(hwnd)
	layoutOverlays(hwnd)
}

// trackChildGeom 轮询跟踪子窗口几何（还原态矩形 + 最大化状态），
// 有变化且距上次写盘 ≥ interval 时落盘；窗口销毁时保存最后一次。
//
// 为什么轮询：关闭走的是系统路径（WM_CLOSE → DestroyWindow），Go 侧拿不到回调，
// 窗口一旦销毁就再也读不到几何了（与 trackMainWindowGeom 同理）。
// 为什么用 queryWinGeom 而不是 GetWindowRect：后者在最大化时返回「全屏矩形」，
// 存下来就丢了「这是最大化」这个状态（就是本缺陷的成因）。
func trackChildGeom(hwnd uintptr, name string, interval time.Duration) {
	var last winGeom
	have := false
	var lastSaved time.Time

	for {
		time.Sleep(700 * time.Millisecond)

		if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
			break
		}
		g, ok := queryWinGeom(hwnd)
		if !ok {
			continue
		}
		changed := !have || g != last
		last, have = g, true
		if name != "" && changed && time.Since(lastSaved) >= interval {
			saveChildGeom(name, g)
			lastSaved = time.Now()
		}
	}

	if name != "" && have {
		saveChildGeom(name, last)
	}
}

var (
	procSetClassLongPtrW = user32.NewProc("SetClassLongPtrW")
	procCreateSolidBrush = gdi32Ext.NewProc("CreateSolidBrush")
)

// 主题底色画刷只有寥寥几种（浅 / 深），缓存复用。
// SetClassLongPtr 不接管刷子所有权，若每次都新建，跟随系统明暗切换久了会
// 一直漏 GDI 句柄；缓存后总量恒定为「出现过的颜色数」。
var (
	classBrushMu sync.Mutex
	classBrushes = map[uintptr]uintptr{}
)

func classBrush(rgb uintptr) uintptr {
	classBrushMu.Lock()
	defer classBrushMu.Unlock()
	if h, ok := classBrushes[rgb]; ok {
		return h
	}
	h, _, _ := procCreateSolidBrush.Call(rgb)
	if h != 0 {
		classBrushes[rgb] = h
	}
	return h
}

// gclpHbrBackground = GCLP_HBRBACKGROUND(-10)
const gclpHbrBackground = ^uintptr(9)

// setWindowClassBackground 把 "webview" 窗口类的背景刷设成指定颜色（RRGGBB）。
//
// 为什么需要：窗口显示时 WebView2 往往还没画上第一帧，露出来的是客户区**未绘制**
// 的内容 —— 窗口类默认没有背景刷，系统不擦除，看起来就是闪一下黑。
// 给类设一个与页面同色的背景刷后，擦除用的就是主题色，于是：
//
// · 黑闪消失；
// · WebView2 上屏后颜色一致，接缝看不出来。
//
// 注意这是**类**属性：主窗口与设置窗口同属 "webview" 类，共用同一个颜色 ——
// 两个窗口主题本来就一致（都由 Go 侧按当前主题设置），没有问题。
var currentClassBrush uintptr

func setWindowClassBackground(hwnd uintptr, hex string) {
	if hwnd == 0 {
		return
	}
	rgb, ok := colorRefFromHex(hex)
	if !ok {
		return
	}
	hbr := classBrush(uintptr(rgb))
	if hbr == 0 {
		return
	}
	atomic.StoreUintptr(&currentClassBrush, hbr)
	procSetClassLongPtrW.Call(hwnd, gclpHbrBackground, hbr)
}

// currentThemeBgBrush 返回当前主题对应的 GDI 实心画刷，供 WM_ERASEBKGND 擦底使用。
func currentThemeBgBrush() uintptr {
	if hbr := atomic.LoadUintptr(&currentClassBrush); hbr != 0 {
		return hbr
	}
	if rgb, ok := colorRefFromHex(os.Getenv("QING_WEBVIEW_BG")); ok {
		if hbr := classBrush(uintptr(rgb)); hbr != 0 {
			atomic.StoreUintptr(&currentClassBrush, hbr)
			return hbr
		}
	}
	brush, _, _ := procGetStockObject.Call(stockWhiteBrush)
	return brush
}

// colorRefFromHex 把 "RRGGBB" 转成 Win32 COLORREF（0x00BBGGRR —— 字节序是反的）。
func colorRefFromHex(hex string) (uint32, bool) {
	if len(hex) < 6 {
		return 0, false
	}
	v := make([]uint32, 6)
	for i := 0; i < 6; i++ {
		c := hex[i]
		switch {
		case c >= '0' && c <= '9':
			v[i] = uint32(c - '0')
		case c >= 'a' && c <= 'f':
			v[i] = uint32(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v[i] = uint32(c-'A') + 10
		default:
			return 0, false
		}
	}
	r := v[0]*16 + v[1]
	g := v[2]*16 + v[3]
	b := v[4]*16 + v[5]
	return b<<16 | g<<8 | r, true
}
