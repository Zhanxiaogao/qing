//go:build !windows

package main

import webview "github.com/webview/webview_go"

// 非 Windows 平台没有 QING_WEBVIEW_DEFER_SHOW 补丁（那是 Win32 后端的改动），
// 窗口由运行时直接显示；几何记忆也暂不实现，保持既有的默认尺寸行为，
// 保证跨平台可编译且行为不退化。
const mainWinGeomName = "main-window"

func restoreMainWindowGeom(w webview.WebView, hwnd uintptr) {
	_ = hwnd
	w.SetSize(1440, 900, webview.HintNone)
}

// showMainWindow 在非 Windows 平台是空实现：那些平台没有 QING_WEBVIEW_DEFER_SHOW
// 补丁（Win32 后端专属），窗口由运行时直接显示，不需要我们手动 Show。
func showMainWindow(hwnd uintptr) {}

func trackMainWindowGeom(hwnd uintptr, name string) {}

// setWindowClassBackground 仅 Win32 窗口类需要设置背景刷，非 Windows 平台空实现。
func setWindowClassBackground(hwnd uintptr, hex string) {}
