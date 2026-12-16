//go:build !windows

package main

import "github.com/webview/webview_go"

// 镜像 / 脚本窗口 —— 从「拦截器」拆出。
// 非 Windows 平台暂不支持独立子窗口，一律返回 false，由前端回退。

func openMirrorWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openScriptWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openScriptEditWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

func openScriptTplWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

// openMcpWindow 非 Windows 平台同样回退到页面内。
func openMcpWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

// openThrottleWindow 非 Windows 平台回退到页面内。
func openThrottleWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

// openHostsWindow 非 Windows 平台回退到页面内。
func openHostsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return false
}

// closeMirrorScriptWindowsNow 非 Windows 平台无子窗口可关。
func closeMirrorScriptWindowsNow() {}
