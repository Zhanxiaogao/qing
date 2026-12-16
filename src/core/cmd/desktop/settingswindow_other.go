//go:build !windows

package main

import webview "github.com/webview/webview_go"

// openSettingsWindow 在非 Windows 平台暂不支持独立设置窗口。
//
// 返回 false，前端据此回退到页面内的设置抽屉 —— 这样跨平台可编译，
// 且行为不会变成「点了设置什么都不发生」。
func openSettingsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	_, _, _, _ = mainWin, mainHwnd, uiURL, dark
	return false
}
