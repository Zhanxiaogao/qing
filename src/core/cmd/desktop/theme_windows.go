//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// Windows DWM 属性：让窗口标题栏/边框使用深色（immersive dark）。
// 参考 dwmapi.h：
// DWMWA_USE_IMMERSIVE_DARK_MODE = 20（Win10 20H1+）
// 旧版本为 19，故两者都尝试。
const (
	dwmwaUseImmersiveDarkMode       = 20
	dwmwaUseImmersiveDarkModeLegacy = 19
)

// WM_SETICON：设置窗口标题栏/任务栏图标。
// ICON_SMALL = 0（标题栏左上角小图标）
// ICON_BIG = 1（Alt+Tab / 任务栏大图标）
const (
	wmSetIcon = 0x0080
	iconSmall = 0
	iconBig   = 1
	imageIcon = 1 // IMAGE_ICON
	lrDefault = 0x00000000
	lrShared  = 0x00008000
)

var (
	dwmapi               = syscall.NewLazyDLL("dwmapi.dll")
	procDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")

	user32           = syscall.NewLazyDLL("user32.dll")
	procSendMessage  = user32.NewProc("SendMessageW")
	procGetMetrics   = user32.NewProc("GetSystemMetrics")
	procLoadImage    = user32.NewProc("LoadImageW")
	procSetWindowPos = user32.NewProc("SetWindowPos")

	kernel32            = syscall.NewLazyDLL("kernel32.dll")
	procGetModuleHandle = kernel32.NewProc("GetModuleHandleW")
)

// SM_CXICON / SM_CYICON：系统大图标尺寸；SM_CXSMICON / SM_CYSMICON：小图标尺寸。
const (
	smCXIcon   = 11
	smCYIcon   = 12
	smCXSmIcon = 49
	smCYSmIcon = 50
)

// applyWindowTheme 依据主题设置窗口边框/标题栏配色。
// dark=true → 深色边框
// dark=false → 浅色边框
func applyWindowTheme(hwnd uintptr, dark bool) {
	if hwnd == 0 {
		return
	}
	var v int32
	if dark {
		v = 1
	}
	// 依次尝试新旧属性号，任一成功即可
	procDwmSetWindowAttr.Call(
		hwnd,
		uintptr(dwmwaUseImmersiveDarkMode),
		uintptr(unsafe.Pointer(&v)),
		unsafe.Sizeof(v),
	)
	procDwmSetWindowAttr.Call(
		hwnd,
		uintptr(dwmwaUseImmersiveDarkModeLegacy),
		uintptr(unsafe.Pointer(&v)),
		unsafe.Sizeof(v),
	)
}

// applyWindowIcon 把窗口标题栏/任务栏图标设置为 exe 自身的图标资源。
//
// 需求②：窗口左上角图标需与应用图标保持一致。
// 背景：webview_go 在创建窗口时把类图标硬编码为系统默认的 IDI_APPLICATION，
// 因此即使 exe 通过 .rc/.syso 内嵌了自定义图标，标题栏仍显示 Windows 通用图标。
// 这里在窗口创建后主动发送 WM_SETICON，从当前 exe 加载资源 ID=1 的图标
// （即 app.rc 中 `1 ICON "icon.ico"` 写入的那份），从而让两处图形完全一致。
//
// 传入的 exePath 既可为空（默认取当前进程模块），也可为 exe 绝对路径。
// 返回是否至少成功设置了小图标。
func applyWindowIcon(hwnd uintptr, exePath string) bool {
	if hwnd == 0 {
		return false
	}
	// 目标模块：优先用 exe 路径（Windows 绿色版可能是被复制到别处运行），
	// 为空则退化为当前进程模块句柄。
	var hInst uintptr
	if exePath != "" {
		p, err := syscall.UTF16PtrFromString(exePath)
		if err == nil {
			hInst, _, _ = procGetModuleHandle.Call(uintptr(unsafe.Pointer(p)))
		}
	}
	if hInst == 0 {
		hInst, _, _ = procGetModuleHandle.Call(0)
	}
	if hInst == 0 {
		return false
	}

	// 资源 ID = 1（app.rc 中定义的主图标）。MAKEINTRESOURCE(1) 即低 16 位为 1 的指针。
	const appIconResID = 1

	// 大图标：Alt+Tab、任务栏
	cxBig, _, _ := procGetMetrics.Call(smCXIcon)
	cyBig, _, _ := procGetMetrics.Call(smCYIcon)
	hBig, _, _ := procLoadImage.Call(
		hInst,
		appIconResID,
		imageIcon,
		cxBig, cyBig,
		lrShared,
	)
	if hBig != 0 {
		procSendMessage.Call(hwnd, wmSetIcon, iconBig, hBig)
	}

	// 小图标：标题栏左上角
	cxSm, _, _ := procGetMetrics.Call(smCXSmIcon)
	cySm, _, _ := procGetMetrics.Call(smCYSmIcon)
	hSm, _, _ := procLoadImage.Call(
		hInst,
		appIconResID,
		imageIcon,
		cxSm, cySm,
		lrShared,
	)
	if hSm != 0 {
		procSendMessage.Call(hwnd, wmSetIcon, iconSmall, hSm)
	}

	// 让窗口重绘标题栏
	const swpNoSize = 0x0001
	const swpNoMove = 0x0002
	const swpNoZOrder = 0x0004
	const swpNoActivate = 0x0010
	const swpFrameChanged = 0x0020
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0,
		swpNoSize|swpNoMove|swpNoZOrder|swpNoActivate|swpFrameChanged)

	return hSm != 0 || hBig != 0
}

// syncAllWindowsTheme 同步主窗与全部已登记存活子窗的原生标题栏/边框，
// 并通知当前可见窗口向内核复核主题（隔离 Win32 原语，避免跨平台入口直引）。
func syncAllWindowsTheme(mainHwnd uintptr, dark bool) {
	applyWindowTheme(mainHwnd, dark)
	for _, wh := range listWindowHwnds() {
		if alive, _, _ := procIsWindow.Call(wh); alive == 0 {
			continue
		}
		if wh != mainHwnd {
			applyWindowTheme(wh, dark)
		}
		if vis, _, _ := procIsWindowVisible.Call(wh); vis != 0 {
			postWindowEval(wh, "typeof syncThemeFromKernel==='function'&&syncThemeFromKernel()")
		}
	}
}
