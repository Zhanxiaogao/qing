//go:build !windows

package main

// 工具类窗口的非 Windows 回退。
// 与 extwindows_other.go 同口径：这些平台暂不支持独立子窗口，一律返回 false，
// 前端会提示「需要在桌面端打开」，不做静默失败。

import "github.com/webview/webview_go"

func openTerminalWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openCodecWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openDevToolsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openIPQueryWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openCurlOptWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openReverseProxyWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openUpstreamWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openShortcutsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openGrpcWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openProtobufWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func closeToolWindowsNow() {}
