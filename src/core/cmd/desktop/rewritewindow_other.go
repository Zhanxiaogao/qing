//go:build !windows

package main

import webview "github.com/webview/webview_go"

// openRewriteWindow 在非 Windows 平台暂不支持独立重写窗口，返回 false。
func openRewriteWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	_, _, _, _ = mainWin, mainHwnd, uiURL, dark
	return false
}
