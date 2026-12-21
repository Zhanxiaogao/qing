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
	"syscall"
	"time"
	"unsafe"

	"qing/core/internal/shellapi"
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
// 同时登记主窗最小逻辑尺寸（760×540 DIP），首次无记忆按显示器 DPI 换算并以
// 工作区 90% 封顶后居中；有历史记忆时按最小尺寸保底抬升并补齐出屏/超屏自愈。
func applyMainWindowGeom(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	setWindowMinSize(hwnd, shellapi.MinMainW, shellapi.MinMainH)

	mainMon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	mainWork, mainDPI := monitorWorkAreaAndDPI(mainMon, hwnd)
	defaultGeom := func() winGeom {
		g, _, _ := shellgeom.ResolveWindowGeom(
			winGeom{}, false,
			shellapi.DefaultMainW, shellapi.DefaultMainH,
			shellapi.MinMainW, shellapi.MinMainH,
			mainDPI, mainWork,
		)
		return g
	}

	saved, ok := loadWinGeom(mainWinGeomName)
	if !ok || !saved.Valid() {
		g := defaultGeom()
		pendingMaximize = false
		if isZoomed(hwnd) {
			return
		}
		procMoveWindow.Call(hwnd, uintptr(g.X), uintptr(g.Y), uintptr(g.W), uintptr(g.H), 1)
		return
	}

	pt := uintptr(uint32(saved.X)) | uintptr(uint32(saved.Y))<<32
	savedMon, _, _ := procMonitorFromPoint.Call(pt, monitorDefaultToNearest)
	savedWork, savedDPI := monitorWorkAreaAndDPI(savedMon, hwnd)
	g, usedSaved, persist := shellgeom.ResolveWindowGeom(
		saved, true,
		shellapi.DefaultMainW, shellapi.DefaultMainH,
		shellapi.MinMainW, shellapi.MinMainH,
		savedDPI, savedWork,
	)
	if !usedSaved {
		g = defaultGeom()
		saveWinGeom(mainWinGeomName, g)
	} else if persist {
		saveWinGeom(mainWinGeomName, g)
	}

	pendingMaximize = g.Maximized
	// 已最大化时**不能**再 MoveWindow：最大化状态下改几何会把窗口挪到「还原矩形」
	// 的位置、而 IsZoomed 仍为真 ⇒ 窗口只占屏幕一角、页面按整屏布局被裁掉。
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

var (
	procMonitorFromPoint = user32.NewProc("MonitorFromPoint")
	shcore               = syscall.NewLazyDLL("shcore.dll")
	procGetDpiForMonitor = shcore.NewProc("GetDpiForMonitor")
)

const mdtEffectiveDPI = 0 // MDT_EFFECTIVE_DPI

// childDefaultSize 从双端共享的 shellapi.Specs 读取子窗口默认逻辑宽高（DIP）。
func childDefaultSize(specName string) (int32, int32) {
	return shellapi.DefaultSize(specName)
}

// childMinSize 从双端共享的 shellapi.Specs 读取子窗口最小逻辑宽高（DIP）。
func childMinSize(specName string) (int32, int32) {
	return shellapi.MinSize(specName)
}

// effectiveWindowMinSize 按窗口当前所在显示器的 DPI 与工作区实时计算物理最小追踪尺寸。
func effectiveWindowMinSize(hwnd uintptr) (int32, int32, bool) {
	minW, minH, ok := winMinSizes.get(hwnd)
	if !ok {
		return 0, 0, false
	}
	mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	work, dpi := monitorWorkAreaAndDPI(mon, hwnd)
	effW, effH := shellgeom.EffectiveMinSize(minW, minH, dpi, work)
	return effW, effH, true
}

// ensureWindowWithinMinAndWorkArea 对非最大化/非最小化窗口执行运行期温和自愈：
// DPI 变化、显示器热插拔、跨屏拖拽松手、隐藏缓存子窗唤醒时，确保窗口不小于当前屏
// 有效最小尺寸且不超出/丢失于工作区之外。最大化状态原样保留。
func ensureWindowWithinMinAndWorkArea(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
		return
	}
	minW, minH, ok := winMinSizes.get(hwnd)
	if !ok {
		return
	}
	if isZoomed(hwnd) {
		return
	}
	if icon, _, _ := procIsIconic.Call(hwnd); icon != 0 {
		return
	}
	var rc winRect
	if ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ret == 0 {
		return
	}
	w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
	if w <= 0 || h <= 0 {
		return
	}
	mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	work, dpi := monitorWorkAreaAndDPI(mon, hwnd)
	cur := winGeom{X: rc.Left, Y: rc.Top, W: w, H: h}
	adj, changed := shellgeom.ClampRuntimeGeom(cur, minW, minH, dpi, work)
	if !changed {
		return
	}
	procSetWindowPos.Call(hwnd, 0, uintptr(adj.X), uintptr(adj.Y), uintptr(adj.W), uintptr(adj.H),
		swpNoZOrder|swpNoActivate)
}

// monitorDPI 返回指定显示器的有效 DPI；查询失败时回退窗口 DPI 或标准 96 DPI。
func monitorDPI(mon uintptr, fallbackHwnd uintptr) uint32 {
	if mon != 0 && procGetDpiForMonitor.Find() == nil {
		var dpiX, dpiY uint32
		if hr, _, _ := procGetDpiForMonitor.Call(
			mon, mdtEffectiveDPI,
			uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)),
		); hr == 0 && dpiX > 0 {
			return dpiX
		}
	}
	if fallbackHwnd != 0 {
		if dpi, _, _ := procGetDpiForWindow.Call(fallbackHwnd); dpi > 0 {
			return uint32(dpi)
		}
	}
	return 96
}

// monitorWorkAreaAndDPI 返回指定显示器的工作区矩形与有效 DPI。
func monitorWorkAreaAndDPI(mon uintptr, fallbackHwnd uintptr) (shellgeom.WorkArea, uint32) {
	if mon == 0 {
		mon, _, _ = procMonitorFromWindow.Call(fallbackHwnd, monitorDefaultToNearest)
	}
	if mon == 0 {
		mon, _, _ = procMonitorFromWindow.Call(0, monitorDefaultToNearest)
	}
	var work shellgeom.WorkArea
	if mon != 0 {
		mi := monitorInfo{cbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
		if ret, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ret != 0 {
			work = shellgeom.WorkArea{
				Left:   mi.rcWork.Left,
				Top:    mi.rcWork.Top,
				Right:  mi.rcWork.Right,
				Bottom: mi.rcWork.Bottom,
			}
		}
	}
	return work, monitorDPI(mon, fallbackHwnd)
}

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

// loadChildGeom 读取子窗口几何；defW/defH 与 minW/minH 均为 96 DPI 基准逻辑尺寸（DIP）。
// - 无历史记忆或数据损坏时，按主窗口所在显示器的 DPI 换算并以工作区 90% 封顶后居中；
// - 历史几何超屏或出屏时，自愈为主窗口所在显示器的默认居中几何并回写磁盘；
// - 历史几何有效但宽高任一小于所在屏有效最小尺寸时，保底抬升、将坐标夹回工作区内并回写磁盘；
// - 历史几何介于有效最小尺寸与工作区之间（含用户主动缩小到最小与默认之间）时原样保留。
func loadChildGeom(name string, defW, defH, minW, minH int32, mainHwnd uintptr) (winGeom, bool) {
	mainMon, _, _ := procMonitorFromWindow.Call(mainHwnd, monitorDefaultToNearest)
	mainWork, mainDPI := monitorWorkAreaAndDPI(mainMon, mainHwnd)
	defaultGeom := func() winGeom {
		g, _, _ := shellgeom.ResolveWindowGeom(winGeom{}, false, defW, defH, minW, minH, mainDPI, mainWork)
		return g
	}

	saved, ok := loadWinGeom(name)
	if !ok || !saved.Valid() {
		return defaultGeom(), false
	}

	pt := uintptr(uint32(saved.X)) | uintptr(uint32(saved.Y))<<32
	savedMon, _, _ := procMonitorFromPoint.Call(pt, monitorDefaultToNearest)
	savedWork, savedDPI := monitorWorkAreaAndDPI(savedMon, mainHwnd)
	g, usedSaved, persist := shellgeom.ResolveWindowGeom(saved, true, defW, defH, minW, minH, savedDPI, savedWork)
	if !usedSaved {
		g = defaultGeom()
		saveWinGeom(name, g)
		return g, false
	}
	if persist {
		saveWinGeom(name, g)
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
