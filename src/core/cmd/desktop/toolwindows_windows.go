//go:build windows

package main

// 内置六个工具类独立窗口入口：
//
// /terminal 代理终端（curl 子集执行）
// /codec 编解码（7 个菜单二级共用的通用窗口）
// /devtools 开发小工具（时间戳 / UUID / 正则 三个页签）
// /ipquery IP 查询（本机网卡 + DNS 解析）
// /curlopt cURL 生成选项
// /reverseproxy 反向代理规则列表
//
// 为什么全部复用 bpwindows_windows.go 的 childWin：
// 位置记忆、单实例置前、跟随主窗关闭这套生命周期完全一样，
// 差别只有「加载哪个路径 / 标题 / 尺寸」。抄第二份只会日后改一处漏一处。
//
//
// 标题栏：childWin.create 内部已经调
// setupChildWindowControls → 去掉系统标题栏 + 注入 winMinimize/winToggleMaximize/
// winClose/winStartDrag 等 Bind，前端由 #childTitleBar + childTitleBarInit 接管。
// 所以这六个窗口**天生就是自绘标题栏**，不需要在这里另做一套；
// 本轮只是把它们的 body class 加进 CHILD_TITLES 与 #childTitleBar 的显示白名单。

import "github.com/webview/webview_go"

const (
	terminalWinW = 900
	terminalWinH = 620

	codecWinW = 980
	codecWinH = 700

	devToolsWinW = 820
	devToolsWinH = 620

	ipQueryWinW = 720
	ipQueryWinH = 560

	curlOptWinW = 560
	curlOptWinH = 420

	reverseProxyWinW = 1020
	reverseProxyWinH = 640

	upstreamWinW = 980
	upstreamWinH = 640

	shortcutsWinW = 720
	shortcutsWinH = 540
)

var (
	// terminalWin 是「代理终端」窗口。
	terminalWin = childWin{posName: "terminal-window"}
	// codecWin 是「编解码」窗口（7 个菜单二级共用，按入口预置算法）。
	codecWin = childWin{posName: "codec-window"}
	// devToolsWin 是「开发小工具」窗口（时间戳 / UUID / 正则）。
	devToolsWin = childWin{posName: "devtools-window"}
	// ipQueryWin 是「IP 查询」窗口。
	ipQueryWin = childWin{posName: "ipquery-window"}
	// curlOptWin 是「cURL 选项」窗口。
	curlOptWin = childWin{posName: "curlopt-window"}
	// reverseProxyWin 是「反向代理」规则列表窗口。
	reverseProxyWin = childWin{posName: "reverseproxy-window"}
	// upstreamWin 是「二级代理」规则列表窗口。
	upstreamWin = childWin{posName: "upstream-window"}
	// shortcutsWin 是「快捷键」独立列表窗口。
	shortcutsWin = childWin{posName: "shortcuts-window"}
)

func openTerminalWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return terminalWin.open(mainWin, mainHwnd, uiURL, "/terminal",
		"代理终端 — qing", terminalWinW, terminalWinH, dark)
}

func openCodecWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return codecWin.open(mainWin, mainHwnd, uiURL, "/codec",
		"编解码 — qing", codecWinW, codecWinH, dark)
}

func openDevToolsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return devToolsWin.open(mainWin, mainHwnd, uiURL, "/devtools",
		"开发小工具 — qing", devToolsWinW, devToolsWinH, dark)
}

func openIPQueryWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return ipQueryWin.open(mainWin, mainHwnd, uiURL, "/ipquery",
		"IP 查询 — qing", ipQueryWinW, ipQueryWinH, dark)
}

func openCurlOptWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return curlOptWin.open(mainWin, mainHwnd, uiURL, "/curlopt",
		"cURL 选项 — qing", curlOptWinW, curlOptWinH, dark)
}

func openReverseProxyWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return reverseProxyWin.open(mainWin, mainHwnd, uiURL, "/reverseproxy",
		"反向代理 — qing", reverseProxyWinW, reverseProxyWinH, dark)
}

func openUpstreamWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return upstreamWin.open(mainWin, mainHwnd, uiURL, "/upstream",
		"二级代理 — qing", upstreamWinW, upstreamWinH, dark)
}

func openShortcutsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return shortcutsWin.open(mainWin, mainHwnd, uiURL, "/shortcuts",
		"快捷键 — qing", shortcutsWinW, shortcutsWinH, dark)
}

// closeToolWindowsNow 在主窗口关闭时带走这些子窗口。
// 子窗口不设 owner，没人自动带走它，进程就退不掉。
func closeToolWindowsNow() {
	terminalWin.closeNow()
	codecWin.closeNow()
	devToolsWin.closeNow()
	ipQueryWin.closeNow()
	curlOptWin.closeNow()
	reverseProxyWin.closeNow()
	upstreamWin.closeNow()
	shortcutsWin.closeNow()
}
