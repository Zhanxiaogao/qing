//go:build windows

package main

import (
	"sync"
	"syscall"
	"unsafe"
)

// 透明覆盖窗口状态，同样**按顶层窗口索引**。
//
// WebView2 真正接收鼠标的 Chrome_RenderWidgetHostHWND 属于 msedgewebview2.exe
// 独立进程，跨进程无法子类化；因此在宿主进程内创建自己的 WS_POPUP 覆盖窗口
// （owner=顶层窗口、WS_EX_LAYERED|WS_EX_NOACTIVATE，alpha=1 肉眼不可见但保留命中），
// 由它们接管标题栏/边缘的命中测试。
//
// 每个顶层窗口独立维护四条边和按需显示的最大化按钮代理。
type overlaySet struct {
	top        uintptr // 该套覆盖窗所属的顶层窗口
	snap       snapButton
	edges      [4]uintptr // 0左 1右 2上 3下
	edgeRects  [4]winRect // 上次落位的屏幕坐标矩形，未变化时跳过重复移动
	edgeShown  [4]bool    // 各覆盖窗当前是否处于可见态
	inSizeMove bool       // 是否处于系统拖拽/缩放模态循环
	ticks      int        // 定时维护次数
}

var (
	overlays        = map[uintptr]*overlaySet{}
	overlaysLock    sync.Mutex
	overlayHInst    uintptr // 当前模块实例（全局共用）
	snapCb          uintptr
	edgeCb          uintptr // 边缘缩放覆盖窗口过程
	classRegistered bool    // 两个窗口类是否已注册（只需注册一次）
)

// ============================================================
// 透明覆盖窗口：标题栏中间空白区 + 四边缩放热区
// ============================================================

// ovSet 取（必要时创建）某个顶层窗口的那一套覆盖窗口状态。
func ovSet(top uintptr) *overlaySet {
	overlaysLock.Lock()
	defer overlaysLock.Unlock()
	s := overlays[top]
	if s == nil {
		s = &overlaySet{top: top}
		overlays[top] = s
	}
	return s
}

// peekOvSet 只读地取一套覆盖窗口状态，没有则返回 nil（不创建）。
func peekOvSet(top uintptr) *overlaySet {
	overlaysLock.Lock()
	defer overlaysLock.Unlock()
	return overlays[top]
}

// inSizeMove 报告该窗口当前是否处于系统拖拽/缩放模态循环。
func inSizeMove(top uintptr) bool {
	if s := peekOvSet(top); s != nil {
		return s.inSizeMove
	}
	return false
}

// setInSizeMove 设置该窗口的模态循环标记。
func setInSizeMove(top uintptr, v bool) {
	if s := peekOvSet(top); s != nil {
		s.inSizeMove = v
	}
}

// forgetOverlays 窗口销毁时清掉它的表项，避免 hwnd 复用导致状态串味。
func forgetOverlays(top uintptr) {
	overlaysLock.Lock()
	delete(overlays, top)
	overlaysLock.Unlock()

	wndSubclassLock.Lock()
	delete(wndSubclassed, top)
	delete(wndOrigWndProc, top)
	wndSubclassLock.Unlock()

	clearWindowMinSize(top)
}

// registerOverlayClasses 注册两个透明覆盖窗口类（各自窗口过程不同）。
// 不加 CS_HREDRAW/CS_VREDRAW：尺寸变化时整窗擦除重绘会产生可感知的合成黑帧。
func registerOverlayClasses() bool {
	if classRegistered {
		return true
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)
	cursor, _, _ := procLoadCursorW.Call(0, uintptr(idcArrow))
	overlayHInst = hInst

	register := func(name string, cb uintptr) bool {
		cn, err := syscall.UTF16PtrFromString(name)
		if err != nil {
			return false
		}
		wc := wndClassExW{
			CbSize:    uint32(unsafe.Sizeof(wndClassExW{})),
			Style:     csDblClks,
			WndProc:   cb,
			Instance:  hInst,
			Cursor:    cursor,
			ClassName: cn,
		}
		atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if atom == 0 {
			return false
		}
		return true
	}

	if !register("RcSnapButton", snapCb) {
		return false
	}
	if !register("RcEdgeOverlay", edgeCb) {
		return false
	}
	classRegistered = true
	return true
}

// createOverlay 创建一个近乎全透明的覆盖窗口。
//
// 实现要点（实测得到的系统行为）：
// - WS_CHILD 创建时直接带 WS_EX_LAYERED 会被系统静默拒绝；
// 即便用"桌面为父创建 + SetParent 挂回"绕过，最大化时 DWM 也会把
// 跨桌面挂载的分层子窗口以近不透明方式合成，出现黑色遮挡条。
// - 因此改用 WS_POPUP|WS_EX_LAYERED|WS_EX_NOACTIVATE 的所属窗口
// （owner=主窗口）：创建即成功，分层 alpha 始终正常合成；
// 所属窗口自动随 owner 置顶/最小化/还原/销毁，且不会抢夺焦点。
// - 回退「给覆盖窗追加 WS_EX_TOOLWINDOW」：那一版实测**关闭子窗口后
// 整组 WebView2 进程退出**（主窗口变空壳、qing.exe 仍在）。A/B 证据：上一版
// 归档 exe 同样操作不出现；回退后恢复正常。原因未定论（工具窗口样式改变了
// 外壳对 owned popup 的处置），**不要再随手加回来**，见坑 #396。
// - 代价是 popup 使用屏幕坐标，布局时用 ClientToScreen 转换，
// 并在 WM_MOVE/WM_SIZE 时重新摆放。
//
// alpha 取 1 而非 0：alpha=0 的分层窗口会被系统做命中穿透（hit-through），
// 至少 alpha=1（1/255，肉眼不可见）才能保留鼠标命中能力。
func createOverlay(className string, top uintptr, cid uintptr) uintptr {
	cn, err := syscall.UTF16PtrFromString(className)
	if err != nil {
		return 0
	}
	// 注意：WS_POPUP 会把 hMenu 参数当成真实菜单句柄，传子窗口 ID 会创建失败，
	// 因此这里菜单句柄必须为 0。
	h, _, _ := procCreateWindowExW.Call(
		wsExLayered|wsExNoActivate, uintptr(unsafe.Pointer(cn)), 0, wsPopup,
		0, 0, 1, 1,
		top, 0, overlayHInst, 0)
	if h == 0 {
		return 0
	}
	// 记录「这个覆盖窗属于哪个顶层窗口」—— 覆盖窗过程靠它找回 owner。
	// 覆盖窗口过程是最底层消息处理，必须 O(1) 且无锁，所以存在窗口自身而不是查 map。
	procSetWindowLongPtrW.Call(h, gwlpUserData, top)
	procSetLayeredAttrs.Call(h, 0, 1, lwaAlpha)
	// 禁止 DWM 为透明覆盖窗绘制非客户区阴影或播显隐过渡动画，避免叠加在 owner 边缘引起阴影闪烁。
	ncrp := int32(dwmNcrpDisabled)
	procDwmSetWindowAttr.Call(h, uintptr(dwmwaNCRenderingPolicy), uintptr(unsafe.Pointer(&ncrp)), unsafe.Sizeof(ncrp))
	noTrans := int32(1)
	procDwmSetWindowAttr.Call(h, uintptr(dwmwaTransitionsForceDisabled), uintptr(unsafe.Pointer(&noTrans)), unsafe.Sizeof(noTrans))
	return h
}

// clientToScreen 把主窗口客户区坐标转换为屏幕坐标（popup 覆盖窗口使用）。
func clientToScreen(top uintptr, x, y int32) (int32, int32) {
	p := winPoint{X: x, Y: y}
	procClientToScreen.Call(top, uintptr(unsafe.Pointer(&p)))
	return p.X, p.Y
}

// ensureOverlays 创建四边缩放热区。
func ensureOverlays(top uintptr) {
	if !registerOverlayClasses() {
		return
	}
	s := ovSet(top)
	ids := [4]uintptr{4102, 4103, 4104, 4105}
	for i := range s.edges {
		if s.edges[i] == 0 {
			s.edges[i] = createOverlay("RcEdgeOverlay", top, ids[i])
		}
	}
}

// hideOverlays 隐藏**某一顶层窗口**的全部覆盖窗口（进入系统移动/缩放模态循环或顶层窗隐藏时使用）。
func hideOverlays(top uintptr) {
	s := peekOvSet(top)
	if s == nil {
		return
	}
	stopSnap(top)
	for i, e := range s.edges {
		if e != 0 && s.edgeShown[i] {
			procShowWindow.Call(e, swHide)
			s.edgeShown[i] = false
		}
	}
}

// layoutOverlays 按该窗口当前客户区尺寸与 DPI 重新摆放它的覆盖窗口，
// 并保证它们 z-order 位于 WebView2 子窗口之上。
func layoutOverlays(top uintptr) {
	s := peekOvSet(top)
	if s == nil {
		return
	}
	// 顶层窗口不可见或最小化时一律收起覆盖窗，避免隐藏期抢先弹出或落在 -32000（坑 #397）。
	if vis, _, _ := procIsWindowVisible.Call(top); vis == 0 {
		hideOverlays(top)
		return
	}
	if icon, _, _ := procIsIconic.Call(top); icon != 0 {
		hideOverlays(top)
		return
	}
	var rc winRect
	procGetClientRect.Call(top, uintptr(unsafe.Pointer(&rc)))
	w, h := rc.Right, rc.Bottom
	if w <= 0 || h <= 0 {
		return
	}

	dpi := int32(96)
	if d, _, _ := procGetDpiForWindow.Call(top); d != 0 {
		dpi = int32(d)
	}
	sc := func(v int32) int32 { return v * dpi / 96 }

	border := sc(resizeBorderDIP)

	// 四条边：上下通宽（角区域由 hitTestResize 判为角 hit 值），左右通高。
	geoms := [4]winPoint{
		{0, 0}, {w - border, 0}, {0, 0}, {0, h - border},
	}
	sizes := [4]winPoint{
		{border, h}, {border, h}, {w, border}, {w, border},
	}
	zoomed := isZoomed(top)
	shownChanged := false
	for i := 0; i < 4; i++ {
		e := s.edges[i]
		if e == 0 {
			continue
		}
		if zoomed {
			if s.edgeShown[i] {
				procShowWindow.Call(e, swHide)
				s.edgeShown[i] = false
			}
		} else {
			g, sz := geoms[i], sizes[i]
			gx, gy := clientToScreen(top, g.X, g.Y)
			rect := winRect{Left: gx, Top: gy, Right: gx + sz.X, Bottom: gy + sz.Y}
			if !s.edgeShown[i] || s.edgeRects[i] != rect {
				flags := uintptr(swpNoZOrder | swpNoActivate | swpNoOwnerZOrder | swpNoRedraw)
				if !s.edgeShown[i] {
					flags |= swpShowWindow
					shownChanged = true
				}
				procSetWindowPos.Call(e, 0,
					uintptr(gx), uintptr(gy),
					uintptr(sz.X), uintptr(sz.Y), flags)
				s.edgeRects[i] = rect
				s.edgeShown[i] = true
			}
		}
	}
	if zoomed {
		return
	}
	if shownChanged {
		refreshOverlayAlpha(top)
	}
	raiseOverlaysFor(top)
}

// refreshOverlayAlpha 兜底重设**某一窗口**所有覆盖窗口的分层 alpha=1。
// SetParent 及部分系统状态变化会把分层 alpha 重置为 255（表现为黑条遮挡），
// 在每次布局维护时刷新一次可保证覆盖窗口始终近乎全透明。
func refreshOverlayAlpha(top uintptr) {
	s := peekOvSet(top)
	if s == nil {
		return
	}
	for _, e := range s.edges {
		if e != 0 {
			procSetLayeredAttrs.Call(e, 0, 1, lwaAlpha)
		}
	}
}

// bringToTop 把顶层窗口抬到 z 序最顶，并尽量把它激活。
//
// 不能只用 SetForegroundWindow：它受 Windows 前台锁（foreground lock）限制，
// 调用进程不是前台进程时会被静默忽略、z 序纹丝不动 —— 实测「再次点击设置」
// 时设置窗仍被主窗口盖住就是这个原因。
// SetWindowPos(HWND_TOP, SWP_NOACTIVATE) 不受前台锁限制，能稳定改 z 序；
// 随后再补一次 SetForegroundWindow 取键盘焦点（失败也只丢焦点，不影响层级）。
func bringToTop(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if alive, _, _ := procIsWindow.Call(hwnd); alive == 0 {
		return
	}
	procSetWindowPos.Call(hwnd, hwndTop, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoActivate)
	procSetForegroundWindow.Call(hwnd)
}

// raiseOverlaysFor 把**某一窗口**的覆盖窗（四边缩放热区）摆到该窗口**正上方**。
//
// 修正（关键）：SetWindowPos 的 hWndInsertAfter 语义是「把目标窗放到
// 该窗口**之后**（也就是 z 序更低、更靠下）」。旧实现传 top 想表达"贴在 owner 上面"，
// 实际却把覆盖窗压到了 owner **下面** —— 于是被 WebView2 的渲染子窗（永远画在父窗之上）
// 盖住，边缘热区根本收不到鼠标，主窗/子窗都既没有缩放光标也拖不动。
//
// ⇒ 正确做法：传「当前紧挨在 top 上方（更靠前）的那个窗口」（GW_HWNDPREV），
// 目标窗就会落到 top 的正上方，仍压在 WebView2 子窗之上，热区恢复命中。
//
// 同时保留 的目标（多窗口不抢层级 / 不闪）：本函数只移动覆盖窗本身，
// 绝不移动 owner、也不把 owner 整组抬到顶；SWP_NOOWNERZORDER 保证 owner 的 z 序一位不动。
// isOwnEdge 判断 h 是否属于当前窗口的四条缩放覆盖窗。
func isOwnEdge(edges [4]uintptr, h uintptr) bool {
	if h == 0 {
		return false
	}
	for _, e := range edges {
		if e == h {
			return true
		}
	}
	return false
}

// overlaysDirectlyAbove 检查所有已显示的边缘覆盖窗是否已经紧贴在 top 正上方。
// 命中快路径时零次 SetWindowPos，避免周期性无意义洗牌触发 DWM 合成层重算与阴影闪烁。
func overlaysDirectlyAbove(top uintptr, s *overlaySet) bool {
	want := 0
	for i, e := range s.edges {
		if e != 0 && s.edgeShown[i] {
			want++
		}
	}
	if want == 0 {
		return true
	}
	cur := top
	matched := 0
	for step := 0; step < want; step++ {
		prev, _, _ := procGetWindow.Call(cur, gwHwndPrev)
		if !isOwnEdge(s.edges, prev) {
			return false
		}
		matched++
		cur = prev
	}
	return matched == want
}

func raiseOverlaysFor(top uintptr) {
	if top == 0 {
		return
	}
	s := peekOvSet(top)
	if s == nil || overlaysDirectlyAbove(top, s) {
		return
	}
	// 找到 top 上方第一个非自身边缘覆盖窗的外部锚点，将所有可见边一次性按顺序
	// 排在锚点之后（即紧贴 top 正上方），不触碰 owner 自身 z 序。
	anchor, _, _ := procGetWindow.Call(top, gwHwndPrev)
	for guard := 0; anchor != 0 && isOwnEdge(s.edges, anchor) && guard < 8; guard++ {
		anchor, _, _ = procGetWindow.Call(anchor, gwHwndPrev)
	}
	insertAfter := anchor
	for i, e := range s.edges {
		if e == 0 || !s.edgeShown[i] {
			continue
		}
		if insertAfter == e {
			continue
		}
		procSetWindowPos.Call(e, insertAfter, 0, 0, 0, 0,
			swpNoMove|swpNoSize|swpNoActivate|swpNoOwnerZOrder|swpNoRedraw)
		insertAfter = e
	}
}

// overlayOwner 取覆盖窗口所属的顶层窗口。
// 用 GWLP_USERDATA 存，而不是查全局 map —— 覆盖窗口过程是最底层的消息处理，
// 必须 O(1) 且无锁，且窗口销毁后仍要能安全返回 0。
func overlayOwner(hwnd uintptr) uintptr {
	v, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlpUserData)
	return v
}

// edgeOverlayProc 四边缩放覆盖窗口过程。
func edgeOverlayProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	top := overlayOwner(hwnd)
	switch msg {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		// 必须走 BeginPaint/EndPaint 清除系统内部绘制标志（RDW_INTERNALPAINT）；
		// 仅调 ValidateRect 在 WS_EX_LAYERED 分层覆盖窗上可能无法清除该标志，导致 WM_PAINT 无限重投。
		var ps paintStruct
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		} else {
			procValidateRect.Call(hwnd, 0)
		}
		return 0
	case wmMouseActivate:
		// 覆盖窗绝不参与激活（坑 #397）。
		return maNoActivate
	case wmClose:
		// 外部优雅退出（如 taskkill /IM qing.exe 不带 /F）按 z 序枚举顶层窗时，
		// 覆盖窗紧贴在 owner 正上方会先收到 WM_CLOSE；转发给所属顶层窗，避免
		// DefWindowProc 静默销毁覆盖窗而漏关主窗口。
		if top != 0 {
			procPostMessageW.Call(top, wmClose, 0, 0)
		}
		return 0
	case wmSetCursor:
		// 覆盖窗的类光标是箭头，且窗口没有可缩放边框样式 ⇒ 系统不会自己换光标。
		// 这里按鼠标位置显式设成对应的缩放光标。
		if top != 0 && applyResizeCursor(top) {
			return 1
		}
	case wmNCHitTest:
		// 复用顶层窗口几何判定：角优先，其次边。
		if top != 0 {
			if hit := hitTestResize(top, lParam); hit != 0 {
				return hit
			}
		}
		return ^uintptr(0) // HTTRANSPARENT：非边缘区域（理论不会到达）
	case wmNCLButtonDown:
		if top != 0 {
			if hit := hitTestResize(top, lParam); hit != 0 {
				procReleaseCapture.Call()
				procSendMessage.Call(top, wmNCLButtonDown, hit, 0)
				return 0
			}
		}
	case 0x0201: // WM_LBUTTONDOWN 兜底
		if top != 0 {
			if hit := hitTestResize(top, lParam); hit != 0 {
				procReleaseCapture.Call()
				procSendMessage.Call(top, wmNCLButtonDown, hit, lParam)
				return 0
			}
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

// 覆盖窗口维护全部在 UI 线程进行：
// 自定义消息 wmOverlayInit 触发首次创建；SetTimer 每 300ms 复查一次，
// 持续约 10 秒（等 WebView2 的 Chrome_WidgetWin_0 创建并抢占 z-order 后反复置顶）。
const (
	wmOverlayInit = 0x0400 + 1 // WM_APP + 1
	wmTimer       = 0x0113
	timerOverlay  = 991
)

// maintainTick 在 UI 线程对**某一窗口**执行一次"创建 + 布局 + 置顶"。
func maintainTick(top uintptr, fromTimer bool) {
	if inSizeMove(top) {
		return
	}
	// 无论是否由定时器触发，窗口不可见或已最小化时绝不创建/显示覆盖窗，
	// 防止子窗延迟显示期抢先冒出边缘覆盖窗引发阴影闪烁或最小化交接异常（坑 #397）。
	if vis, _, _ := procIsWindowVisible.Call(top); vis == 0 {
		return
	}
	if icon, _, _ := procIsIconic.Call(top); icon != 0 {
		return
	}
	ensureOverlays(top)
	layoutOverlays(top)
	if !fromTimer {
		return
	}
	if s := peekOvSet(top); s != nil {
		s.ticks++
		if s.ticks >= 34 {
			procKillTimer.Call(top, timerOverlay)
		}
	}
}
