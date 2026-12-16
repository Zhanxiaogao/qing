//go:build !windows

package main

import webview "github.com/webview/webview_go"

// openDetailWindow 在非 Windows 平台暂不支持独立详情窗口，返回 false。
func openDetailWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	_, _, _, _ = mainWin, mainHwnd, uiURL, dark
	return false
}

// closeDetailWindowNow 在非 Windows 平台无独立窗口可关。
func closeDetailWindowNow() {}
