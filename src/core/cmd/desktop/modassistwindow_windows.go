//go:build windows

package main

// 重写局部修改「修改助手」独立桌面窗口（/modassist）。
//
// 复用 bpwindows_windows.go 的 childWin：支持自由拖拽缩放、几何记忆、单实例激活置前、
// 自绘标题栏与随主窗关闭；与重写详情窗通过同源 BroadcastChannel + localStorage 实时双向联动。

import (
	"qing/core/internal/i18n"
	"net/url"

	webview "github.com/webview/webview_go"
)

var modAssistWin = childWin{posName: "modassist-window", specName: "openModifyAssistWindow"}

func openModifyAssistWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL, sid, title string, dark bool) bool {
	path := "/modassist"
	if sid != "" {
		path = "/modassist?sid=" + url.QueryEscape(sid)
	}
	if title == "" {
		title = shellT(i18n.KeyShellTitleModAssist)
	}
	w, h := childDefaultSize("openModifyAssistWindow")
	return modAssistWin.open(mainWin, mainHwnd, uiURL, path, title, w, h, dark)
}

func closeModifyAssistWindowNow() {
	modAssistWin.closeNow()
}
