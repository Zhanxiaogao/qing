//go:build !windows

package main

import webview "github.com/webview/webview_go"

// bindAllWindowOpeners 在非 Windows 平台为空桩，与 winbinds_windows.go 保持同签名。
func bindAllWindowOpeners(v, mainWin webview.WebView, mainHwnd uintptr, uiURL string, fallbackDark bool) {
	_, _, _, _, _ = v, mainWin, mainHwnd, uiURL, fallbackDark
}
