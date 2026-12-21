//go:build windows

package main

// 重写动态替换「变量助手」独立桌面窗口（/dynassist）。
//
// 复用 bpwindows_windows.go 的 childWin：支持自由拖拽缩放、几何记忆、单实例激活置前、
// 自绘标题栏与随主窗关闭；与重写详情窗通过同源 BroadcastChannel + localStorage 实时双向联动。

import (
	"qing/core/internal/i18n"
	"net/url"

	webview "github.com/webview/webview_go"
)

var dynAssistWin = childWin{posName: "dynassist-window", specName: "openDynamicAssistWindow"}

func openDynamicAssistWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL, sid, title string, dark bool) bool {
	path := "/dynassist"
	if sid != "" {
		path = "/dynassist?sid=" + url.QueryEscape(sid)
	}
	if title == "" {
		title = shellT(i18n.KeyShellTitleDynAssist)
	}
	w, h := childDefaultSize("openDynamicAssistWindow")
	return dynAssistWin.open(mainWin, mainHwnd, uiURL, path, title, w, h, dark)
}

func closeDynamicAssistWindowNow() {
	dynAssistWin.closeNow()
}
