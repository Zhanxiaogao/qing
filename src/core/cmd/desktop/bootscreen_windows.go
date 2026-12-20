//go:build windows

package main

// 启动画面：WebView2 就绪之前，直接在**主窗口客户区**自绘占位。
//
// 为什么不再用独立 splash 小窗：用户看到的是「小深色卡片 → 大窗口出现 → 卡片消失」，
// 小窗主题色与主窗对不上，还多一次窗口切换。这里改成把主窗口本身提前显示、
// 客户区先画成页面 bootMask 的同款（主题底色 + 28px 细圆环 + 一行灰字），
// 等页面报出首帧再撤掉，视觉上就是「一打开就是大屏」。
//
// 时序：webview_create → CreateWindowW → **本文件的 installBootScreen**（C 回调）→
// 显示主窗 + 起 33ms 定时器 → embed 同步泵消息（自绘与定时器照常跑）→
// 页面 firstPaint → 主窗收到 wmBootScreenDone → 停止绘制。
//
// 绘制：直接在 titlebarWndProc 里处理 WM_PAINT / WM_ERASEBKGND。
// WebView2 子控件可见后会把客户区盖满，父窗的绘制自然不可见 —— 正好完成交接，
// 不需要额外的层级技巧，也不需要第二个 HWND。

import (
	"qing/core/internal/i18n"
	"math"
	"sync"
	"syscall"
	"unsafe"

	"qing/core/internal/uisrv"
)

const (
	wmBootScreenDone = 0x0400 + 0x74 // WM_APP + 0x74：启动画面收尾（UI 线程）
	timerBootTick    = 0x62          // 动画定时器 ID（与 timerOverlay=991 错开）

	// 与 index.html 的 #bootMask 对齐（DIP）。
	bootRingDIP       = 28.0
	bootRingStrokeDIP = 2.0
	bootGapDIP        = 16.0
	bootTextDIP       = 13.5
	bootSpinMS        = 850
	bootTickMS        = 33

	dibRGBColors  = 0          // DIB_RGB_COLORS
	biRGB         = 0          // BI_RGB
	srcCopyRaster = 0x00CC0020 // SRCCOPY
	wmPaint       = 0x000F     // WM_PAINT
	transparentBk = 1          // SetBkMode(TRANSPARENT)
	fwNormal      = 400
	charsetCN     = 1 // DEFAULT_CHARSET

	dtCenter     = 0x0001
	dtVCenter    = 0x0004
	dtSingleLine = 0x0020
)

var (
	procBeginPaint         = user32.NewProc("BeginPaint")
	procEndPaint           = user32.NewProc("EndPaint")
	procDrawTextW          = user32.NewProc("DrawTextW")
	procUpdateWindow       = user32.NewProc("UpdateWindow")
	procFindWindowExW      = user32.NewProc("FindWindowExW")
	procInvalidateRect     = user32.NewProc("InvalidateRect")
	procSetBkMode          = gdi32Ext.NewProc("SetBkMode")
	procSetTextColor       = gdi32Ext.NewProc("SetTextColor")
	procSelectObject       = gdi32Ext.NewProc("SelectObject")
	procCreateCompatibleDC = gdi32Ext.NewProc("CreateCompatibleDC")
	procDeleteDC           = gdi32Ext.NewProc("DeleteDC")
	procDeleteObject       = gdi32Ext.NewProc("DeleteObject")
	procCreateDIBSection   = gdi32Ext.NewProc("CreateDIBSection")
	procBitBlt             = gdi32Ext.NewProc("BitBlt")
	procCreateFontW        = gdi32Ext.NewProc("CreateFontW")
	procGetTickCount64     = kernel32.NewProc("GetTickCount64")
	procDestroyWindow      = user32.NewProc("DestroyWindow")
	procSetWindowTextW     = user32.NewProc("SetWindowTextW")
)

// paintStruct 等价于 Win32 PAINTSTRUCT。
type paintStruct struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     winRect
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

// bitmapInfoHeader 等价于 Win32 BITMAPINFOHEADER（自底向上 32bpp DIB）。
type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

var (
	bootMu     sync.Mutex
	bootActive bool
	bootHwnd   uintptr // 启动画面所属的**主**窗口（只服务它）
	bootBG     [3]byte
	bootTrack  [3]byte
	bootAccent [3]byte
	bootText   [3]byte
	bootStart  uint64
	bootBrush  uintptr
	bootFont   uintptr
	bootScale  float64

	// 圆环离屏位图（尺寸固定，随窗口 DPI 决定；只建一次）
	bootMemDC uintptr
	bootDIB   uintptr
	bootBits  unsafe.Pointer
	bootSize  int
)

// installBootScreen 在原生窗口刚创建、WebView2 尚未初始化时调用（C 回调，UI 线程）。
func installBootScreen(hwnd uintptr, effectiveTheme string) {
	if hwnd == 0 {
		return
	}
	bg := hexToRGB(webViewBgHex(effectiveTheme))
	track := blendRGB(bg, [3]byte{0x80, 0x80, 0x80}, 0.22)
	accent := [3]byte{0xfc, 0xb3, 0x34} // --accent
	text := [3]byte{0x99, 0x99, 0x99}   // --fg3

	bootMu.Lock()
	if bootHwnd != 0 && bootHwnd != hwnd {
		// 只服务主窗口：C 侧钩子虽是一次性的，这里再兜一层，避免任何未来的
		// 复用路径把子窗口画成「正在启动…」。
		bootMu.Unlock()
		return
	}
	bootHwnd = hwnd
	bootBG, bootTrack, bootAccent, bootText = bg, track, accent, text
	ms, _, _ := procGetTickCount64.Call()
	bootStart = uint64(ms)
	if bootBrush != 0 {
		procDeleteObject.Call(bootBrush)
	}
	bootBrush, _, _ = procCreateSolidBrush.Call(colorRef(bg))
	bootActive = true
	bootMu.Unlock()

	// 先把几何摆好再显示：用户看到的第一帧就是记忆里的位置/大小。
	applyMainWindowGeom(hwnd)
	extendClientArea(hwnd)

	// 启动期窗口已经可见，但 setupWindowControls 要等 webview.New 返回后才跑。
	// 提前登记主窗：否则这 1–3 秒里点 X / Alt+F4 会被当成「子窗口」隐藏，
	// 进程还活着却没有入口再唤回来。
	mainWinHwnd = hwnd
	sw := uintptr(swShow)
	if pendingMaximize {
		sw = swMaximize
	}
	// 窗口刚创建时标题是空的（webview 的 SetTitle 要等 New 返回后才调），
	// 这里提前写一次，免得任务栏 / Alt+Tab 在启动期间显示无名窗口。
	if title, err := syscall.UTF16PtrFromString("qing"); err == nil {
		procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(title)))
	}
	procShowWindow.Call(hwnd, sw)
	procUpdateWindow.Call(hwnd)
	procSetTimer.Call(hwnd, timerBootTick, bootTickMS, 0)

	uisrv.StartupLog("boot", "bootScreen", "native", "maximize", pendingMaximize)
}

// finishBootScreen 请求结束启动画面（可从任意 goroutine 调用）。
// showWebViewWidget 显示主窗口里的 WebView2 子控件（窗口类名 webview_widget）。
//
// 启动期该控件被 QING_WEBVIEW_DEFER_WIDGET=1 压着不显示：主窗口先自绘圆环，
// 等页面首帧（页面自带同款 #bootMask）画上来后再显示控件。两次画面一致，
// 用户看不到「圆环消失 → 只剩底色 → 圆环又出现」的空档。
// 控件没找到就什么也不做：2500ms 兜底同样走这里，找不到也不会把窗口卡成空白
// （主窗口仍会停止自绘，只是露出控件自己的底色）。
func showWebViewWidget(hwnd uintptr) {
	cls, err := syscall.UTF16PtrFromString("webview_widget")
	if err != nil {
		return
	}
	child, _, _ := procFindWindowExW.Call(hwnd, 0, uintptr(unsafe.Pointer(cls)), 0)
	if child == 0 {
		return
	}
	procShowWindow.Call(child, uintptr(swShow))
	procUpdateWindow.Call(child)
}

func finishBootScreen(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	procPostMessageW.Call(hwnd, wmBootScreenDone, 0, 0)
}

// stopBootScreen 在 UI 线程收尾：停定时器、释放缓存、擦掉残影。
func stopBootScreen(hwnd uintptr) {
	procKillTimer.Call(hwnd, timerBootTick)

	bootMu.Lock()
	wasActive := bootActive
	bootActive = false
	bootHwnd = 0
	brush, font := bootBrush, bootFont
	bootBrush, bootFont = 0, 0
	memDC, dib := bootMemDC, bootDIB
	bootMemDC, bootDIB, bootBits, bootSize = 0, 0, nil, 0
	bootMu.Unlock()

	if brush != 0 {
		procDeleteObject.Call(brush)
	}
	if font != 0 {
		procDeleteObject.Call(font)
	}
	// 先删 DC 再删位图：位图被 DC 选中时 DeleteObject 会失败（泄漏）。
	if memDC != 0 {
		procDeleteDC.Call(memDC)
	}
	if dib != 0 {
		procDeleteObject.Call(dib)
	}
	if wasActive {
		procInvalidateRect.Call(hwnd, 0, 1)
	}
}

// paintBootScreen 在客户区画启动画面（调用方已 BeginPaint）。
func paintBootScreen(hwnd, hdc uintptr) {
	bootMu.Lock()
	active := bootActive
	_, track, accent, txt := bootBG, bootTrack, bootAccent, bootText
	brush, font, scale, start := bootBrush, bootFont, bootScale, bootStart
	bootMu.Unlock()
	if !active || brush == 0 {
		return
	}
	if scale <= 0 {
		scale = dpiScale(hwnd)
		bootMu.Lock()
		bootScale = scale
		bootMu.Unlock()
	}

	var rc winRect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	w := int(rc.Right - rc.Left)
	h := int(rc.Bottom - rc.Top)
	if w <= 0 || h <= 0 {
		return
	}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), brush)

	// 布局与 index.html 的 flex 一致：圆环、16px 间距、文案，整体垂直居中。
	ringD := bootRingDIP * scale
	outer := ringD / 2
	inner := outer - bootRingStrokeDIP*scale
	textH := bootTextDIP * scale * 1.45
	total := ringD + bootGapDIP*scale + textH
	top := (float64(h) - total) / 2
	cx := float64(w) / 2
	cy := top + outer

	// 圆环走像素级抗锯齿（与旧退出覆盖窗同一套算法），先画进小 DIB 再整块贴。
	drawRingDIB(hdc, int(math.Round(cx)), int(math.Round(cy)), inner, outer, start, track, accent)

	if font == 0 {
		face, _ := syscall.UTF16PtrFromString("Microsoft YaHei UI")
		fontH := -int32(math.Round(bootTextDIP * scale))
		f, _, _ := procCreateFontW.Call(
			uintptr(uint32(fontH)), 0, 0, 0, fwNormal, 0, 0, 0,
			charsetCN, 0, 0, 0, 0,
			uintptr(unsafe.Pointer(face)))
		if f != 0 {
			bootMu.Lock()
			bootFont = f
			bootMu.Unlock()
			font = f
		}
	}
	var oldFont uintptr
	if font != 0 {
		oldFont, _, _ = procSelectObject.Call(hdc, font)
	}
	procSetBkMode.Call(hdc, transparentBk)
	procSetTextColor.Call(hdc, colorRef(txt))

	span := int32(textH)
	tl := int32(0)
	tt := int32(top + ringD + bootGapDIP*scale)
	label, _ := syscall.UTF16PtrFromString(shellT(i18n.KeyShellBootStarting))
	lr := winRect{Left: tl, Top: tt, Right: int32(w), Bottom: tt + span}
	procDrawTextW.Call(hdc, uintptr(unsafe.Pointer(label)), ^uintptr(0),
		uintptr(unsafe.Pointer(&lr)), dtCenter|dtVCenter|dtSingleLine)
	if oldFont != 0 {
		procSelectObject.Call(hdc, oldFont)
	}
}

// bootScreenOwns 报告 hwnd 是否就是启动画面所属的主窗口。
func bootScreenOwns(hwnd uintptr) bool {
	bootMu.Lock()
	defer bootMu.Unlock()
	return bootHwnd != 0 && hwnd == bootHwnd
}

// bootScreenActive 报告启动画面是否仍在显示。
func bootScreenActive() bool {
	bootMu.Lock()
	defer bootMu.Unlock()
	return bootActive
}

// drawRingDIB 把圆环画进缓存 DIB，再 BitBlt 到目标 DC。
func drawRingDIB(hdc uintptr, cx, cy int, inner, outer float64, start uint64, track, accent [3]byte) {
	size := int(math.Ceil(2*outer)) + 2
	if size < 4 {
		return
	}

	bootMu.Lock()
	if bootSize != size || bootMemDC == 0 {
		if bootMemDC != 0 {
			procDeleteDC.Call(bootMemDC)
		}
		if bootDIB != 0 {
			procDeleteObject.Call(bootDIB)
		}
		bootDIB, bootMemDC, bootBits, bootSize = 0, 0, nil, 0

		memDC, _, _ := procCreateCompatibleDC.Call(hdc)
		if memDC == 0 {
			bootMu.Unlock()
			return
		}
		bmi := bitmapInfoHeader{
			Size:        uint32(unsafe.Sizeof(bitmapInfoHeader{})),
			Width:       int32(size),
			Height:      int32(size), // 正值 = 自底向上
			Planes:      1,
			BitCount:    32,
			Compression: biRGB,
		}
		var bits unsafe.Pointer
		dib, _, _ := procCreateDIBSection.Call(memDC, uintptr(unsafe.Pointer(&bmi)),
			dibRGBColors, uintptr(unsafe.Pointer(&bits)), 0, 0)
		if dib == 0 || bits == nil {
			procDeleteDC.Call(memDC)
			bootMu.Unlock()
			return
		}
		procSelectObject.Call(memDC, dib)
		bootMemDC, bootDIB, bootBits, bootSize = memDC, dib, bits, size
	}
	memDC, bits := bootMemDC, bootBits
	bg := bootBG
	bootMu.Unlock()

	// 用主题底色铺满，再整块不透明贴出（半透明抗锯齿已经和底色混合过）。
	buf := unsafe.Slice((*byte)(bits), size*size*4)
	for i := 0; i < size*size; i++ {
		buf[i*4+0] = bg[2]
		buf[i*4+1] = bg[1]
		buf[i*4+2] = bg[0]
		buf[i*4+3] = 255
	}
	angle := -0.75 * math.Pi
	if progress := float64((startNow()-start)%bootSpinMS) / float64(bootSpinMS); progress > 0 {
		angle += progress * 2 * math.Pi
	}
	drawSpinnerRing(buf, size, size, float64(size)/2, float64(size)/2,
		inner, outer, angle, math.Pi/2, track, accent)

	procBitBlt.Call(hdc, uintptr(cx-size/2), uintptr(cy-size/2),
		uintptr(size), uintptr(size), memDC, 0, 0, srcCopyRaster)
}

func startNow() uint64 {
	v, _, _ := procGetTickCount64.Call()
	return uint64(v)
}

// drawSpinnerRing 在预乘 BGRA（自底向上）缓冲上画抗锯齿圆环：
// 整圈灰色轨道 + 一段橙色弧（sweep 弧度）。
func drawSpinnerRing(buf []byte, w, h int, cx, cy, inner, outer, startRad, sweep float64, track, accent [3]byte) {
	const twoPi = 2 * math.Pi
	r := outer + 1
	x0, x1 := int(cx-r), int(cx+r)+1
	y0, y1 := int(cy-r), int(cy+r)+1
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > w {
		x1 = w
	}
	if y1 > h {
		y1 = h
	}
	for py := y0; py < y1; py++ {
		dy := float64(py) + 0.5 - cy
		row := (h - 1 - py) * w * 4
		for px := x0; px < x1; px++ {
			dx := float64(px) + 0.5 - cx
			d := math.Hypot(dx, dy)
			cov := math.Min(outer-d, d-inner) + 0.5
			if cov <= 0 {
				continue
			}
			if cov > 1 {
				cov = 1
			}
			arc := false
			rel := math.Atan2(dy, dx) - startRad
			for rel < 0 {
				rel += twoPi
			}
			for rel >= twoPi {
				rel -= twoPi
			}
			if rel < sweep {
				arc = true
				if e := math.Min(rel, sweep-rel) * d; e < 1 {
					cov *= e
				}
			}
			c := track
			if arc {
				c = accent
			}
			o := row + px*4
			buf[o+0] = byte(float64(buf[o+0])*(1-cov) + float64(c[2])*cov)
			buf[o+1] = byte(float64(buf[o+1])*(1-cov) + float64(c[1])*cov)
			buf[o+2] = byte(float64(buf[o+2])*(1-cov) + float64(c[0])*cov)
			buf[o+3] = 255
		}
	}
}

// hexToRGB 解析 webViewBgHex 的 "rrggbb"。
func hexToRGB(s string) [3]byte {
	var out [3]byte
	if len(s) != 6 {
		return out
	}
	for i := 0; i < 3; i++ {
		hi := hexDigit(s[i*2])
		lo := hexDigit(s[i*2+1])
		if hi < 0 || lo < 0 {
			return [3]byte{}
		}
		out[i] = byte(hi<<4 | lo)
	}
	return out
}

func hexDigit(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// blendRGB 把 fg 按 alpha 叠到 bg 上（等价 CSS rgba(fg, alpha)）。
func blendRGB(bg, fg [3]byte, alpha float64) [3]byte {
	var out [3]byte
	for i := 0; i < 3; i++ {
		out[i] = byte(float64(bg[i])*(1-alpha) + float64(fg[i])*alpha + 0.5)
	}
	return out
}

func colorRef(c [3]byte) uintptr {
	return uintptr(c[0]) | uintptr(c[1])<<8 | uintptr(c[2])<<16
}

func dpiScale(hwnd uintptr) float64 {
	if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi != 0 {
		return float64(dpi) / 96
	}
	return 1
}
