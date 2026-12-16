package main

import (
	"time"
	"unsafe"
)

const (
	wmCaptionMenu  = 0x8000 + 0x75
	wmCaptionDrag  = 0x8000 + 0x76
	timerSnap      = 993
	htMaxButton    = 9
	wmNCMouseMove  = 0x00a0
	wmNCMouseLeave = 0x02a2
	wmNCLButtonUp  = 0x00a2
	scRestore      = 0xf120
	scMove         = 0xf010
	scSize         = 0xf000
	scMaximize     = 0xf030
	scClose        = 0xf060
)

var (
	procGetCursorPos    = user32.NewProc("GetCursorPos")
	procWindowFromPoint = user32.NewProc("WindowFromPoint")
	procIsChild         = user32.NewProc("IsChild")
	procKeyState        = user32.NewProc("GetAsyncKeyState")
	procGetSystemMenu   = user32.NewProc("GetSystemMenu")
	procEnableMenuItem  = user32.NewProc("EnableMenuItem")
	procTrackPopupMenu  = user32.NewProc("TrackPopupMenu")
	procSetCapture      = user32.NewProc("SetCapture")
	procGetCapture      = user32.NewProc("GetCapture")
)

func messagePoint(lp uintptr) winPoint    { return winPoint{int32(int16(lp)), int32(int16(lp >> 16))} }
func packMessagePoint(p winPoint) uintptr { return uintptr(uint16(p.X)) | uintptr(uint16(p.Y))<<16 }

func leftButtonDown() bool {
	state, _, _ := procKeyState.Call(1)
	return state&0x8000 != 0
}

func captionCommandEnabled(cmd uintptr, zoomed bool) bool {
	switch cmd {
	case scRestore:
		return zoomed
	case scMove, scSize, scMaximize:
		return !zoomed
	default:
		return true
	}
}

func showCaptionMenu(top uintptr, at winPoint) {
	menu, _, _ := procGetSystemMenu.Call(top, 0)
	if menu == 0 {
		return
	}
	zoomed := isZoomed(top)
	for _, cmd := range []uintptr{scRestore, scMove, scSize, scMaximize} {
		flags := uintptr(0)
		if !captionCommandEnabled(cmd, zoomed) {
			flags = 1
		} // MF_GRAYED | MF_BYCOMMAND
		procEnableMenuItem.Call(menu, cmd, flags)
	}
	x, y := clientToScreen(top, at.X, at.Y)
	cmd, _, _ := procTrackPopupMenu.Call(menu, 0x0102, uintptr(x), uintptr(y), 0, top, 0) // TPM_RETURNCMD | TPM_RIGHTBUTTON
	if cmd == scClose {
		// Dispatch the existing button so unsaved editors can ask before closing.
		if v := windowView(top); v != nil {
			if isMainWinHwnd(top) {
				v.Eval(`document.getElementById('winClose')?.click()`)
			} else {
				v.Eval(`document.getElementById('ctbClose')?.click()`)
			}
		}
	} else if cmd != 0 {
		procPostMessageW.Call(top, wmSysCommand, cmd, packMessagePoint(winPoint{x, y}))
	}
}

type snapButton struct {
	hwnd             uintptr
	rect             winRect // client pixels reported by the visible WebView button
	armed            time.Time
	visible, pressed bool
}

func snapRect(button, client winRect, topBorder int32) winRect {
	return winRect{max(button.Left, client.Left), max(button.Top, client.Top+topBorder), min(button.Right, client.Right), min(button.Bottom, client.Bottom)}
}

func (s *snapButton) containsScreen(top uintptr, p winPoint) bool {
	if ok, _, _ := procScreenToClient.Call(top, uintptr(unsafe.Pointer(&p))); ok == 0 {
		return false
	}
	r := s.rect
	return p.X >= r.Left && p.X < r.Right && p.Y >= r.Top && p.Y < r.Bottom
}

func armSnap(top uintptr, button winRect) {
	s := peekOvSet(top)
	if s == nil || s.inSizeMove || s.snap.visible {
		return
	}
	var client winRect
	procGetClientRect.Call(top, uintptr(unsafe.Pointer(&client)))
	var border int32
	if !isZoomed(top) {
		dpi, _, _ := procGetDpiForWindow.Call(top)
		if dpi == 0 {
			dpi = 96
		}
		border = resizeBorderDIP * int32(dpi) / 96
	}
	r := snapRect(button, client, border)
	if r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	s.snap.rect, s.snap.armed = r, time.Now()
	procSetTimer.Call(top, timerSnap, 50, 0)
}

func stopSnap(top uintptr) {
	s := peekOvSet(top)
	if s == nil || s.snap.armed.IsZero() {
		return
	}
	procKillTimer.Call(top, timerSnap)
	wasVisible := s.snap.visible
	s.snap.armed = time.Time{}
	s.snap.visible, s.snap.pressed = false, false
	if wasVisible {
		if captured, _, _ := procGetCapture.Call(); captured == s.snap.hwnd {
			procReleaseCapture.Call()
		}
		procShowWindow.Call(s.snap.hwnd, swHide)
		procPostMessageW.Call(top, wmNCMouseLeave, 0, 0)
		if w := windowView(top); w != nil {
			w.Eval(`window.setCaptionSnapHover?.(false)`)
		}
	}
}

func pollSnap(top uintptr) {
	s := peekOvSet(top)
	if s == nil || s.snap.armed.IsZero() {
		return
	}
	b := &s.snap
	var p winPoint
	ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	if ok == 0 || !b.containsScreen(top, p) {
		stopSnap(top)
		return
	}
	// POINT is passed by value (two LONGs) on Windows x64. Ignore other windows covering ours.
	under, _, _ := procWindowFromPoint.Call(uintptr(uint64(uint32(p.X)) | uint64(uint32(p.Y))<<32))
	if under != top && (b.hwnd == 0 || under != b.hwnd) {
		if child, _, _ := procIsChild.Call(top, under); child == 0 {
			stopSnap(top)
			return
		}
	}
	if b.visible || time.Since(b.armed) < 150*time.Millisecond || leftButtonDown() {
		return
	}
	if b.hwnd == 0 {
		b.hwnd = createOverlay("RcSnapButton", top, 0)
		if b.hwnd == 0 {
			stopSnap(top)
			return
		}
	}
	r := b.rect
	x, y := clientToScreen(top, r.Left, r.Top)
	const swpShowWindow = 0x0040
	shown, _, _ := procSetWindowPos.Call(b.hwnd, top, uintptr(x), uintptr(y), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoActivate|swpNoOwnerZOrder|swpShowWindow)
	if shown == 0 {
		stopSnap(top)
		return
	}
	b.visible = true
	if w := windowView(top); w != nil {
		w.Eval(`window.setCaptionSnapHover?.(true)`)
	}
	procPostMessageW.Call(top, wmNCMouseMove, htMaxButton, packMessagePoint(p))
}

func snapButtonProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	top := overlayOwner(hwnd)
	switch msg {
	case wmMouseActivate:
		return maNoActivate
	case wmClose:
		// 外部优雅退出（如 taskkill /IM qing.exe 不带 /F）若命中贴靠按钮覆盖窗，
		// 将 WM_CLOSE 转发给所属顶层窗，避免静默销毁覆盖窗而漏关主窗口。
		if top != 0 {
			procPostMessageW.Call(top, wmClose, 0, 0)
		}
		return 0
	case wmNCHitTest:
		return htMaxButton
	case wmNCMouseMove, 0x02a0: // WM_NCMOUSEHOVER
		if top != 0 {
			procSendMessage.Call(top, uintptr(msg), htMaxButton, lp)
		}
		return 0
	case wmNCLButtonDown, 0x00a3: // WM_NCLBUTTONDBLCLK is the second press
		if s := peekOvSet(top); s != nil && s.snap.visible {
			s.snap.pressed = true
			procSetForegroundWindow.Call(top)
			procSetCapture.Call(hwnd)
		}
		return 0
	case 0x0215: // WM_CAPTURECHANGED
		if s := peekOvSet(top); s != nil {
			s.snap.pressed = false
		}
		return 0
	case wmNCLButtonUp, 0x0202: // With capture, WM_LBUTTONUP uses client coordinates.
		if s := peekOvSet(top); s != nil {
			p := messagePoint(lp)
			if msg == 0x0202 {
				p.X, p.Y = clientToScreen(hwnd, p.X, p.Y)
			}
			clicked := s.snap.pressed && s.snap.containsScreen(top, p)
			s.snap.pressed = false
			if captured, _, _ := procGetCapture.Call(); captured == hwnd {
				procReleaseCapture.Call()
			}
			if clicked {
				nativeToggleMaximize(top)
			}
		}
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}
