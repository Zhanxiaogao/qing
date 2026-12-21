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

import (
	"github.com/webview/webview_go"

	"qing/core/internal/i18n"
)

var (
	// terminalWin 是「代理终端」窗口。
	terminalWin = childWin{posName: "terminal-window", specName: "openTerminalWindow"}
	// codecWin 是「编解码」窗口（7 个菜单二级共用，按入口预置算法）。
	codecWin = childWin{posName: "codec-window", specName: "openCodecWindow"}
	// devToolsWin 是「开发小工具」窗口（时间戳 / UUID / 正则）。
	devToolsWin = childWin{posName: "devtools-window", specName: "openDevToolsWindow"}
	// ipQueryWin 是「IP 查询」窗口。
	ipQueryWin = childWin{posName: "ipquery-window", specName: "openIPQueryWindow"}
	// curlOptWin 是「cURL 选项」窗口。
	curlOptWin = childWin{posName: "curlopt-window", specName: "openCurlOptWindow"}
	// reverseProxyWin 是「反向代理」规则列表窗口。
	reverseProxyWin = childWin{posName: "reverseproxy-window", specName: "openReverseProxyWindow"}
	// upstreamWin 是「二级代理」规则列表窗口。
	upstreamWin = childWin{posName: "upstream-window", specName: "openUpstreamWindow"}
	// shortcutsWin 是「快捷键」独立列表窗口。
	shortcutsWin = childWin{posName: "shortcuts-window", specName: "openShortcutsWindow"}
	// grpcWin 是「gRPC 客户端」独立调试窗口。
	grpcWin = childWin{posName: "grpc-window", specName: "openGrpcWindow"}
	// protobufWin 是「Protobuf 工具」独立窗口。
	protobufWin = childWin{posName: "protobuf-window", specName: "openProtobufWindow"}
)

func openTerminalWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openTerminalWindow")
	return terminalWin.open(mainWin, mainHwnd, uiURL, "/terminal",
		shellT(i18n.KeyShellTitleTerminal), w, h, dark)
}

func openCodecWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openCodecWindow")
	return codecWin.open(mainWin, mainHwnd, uiURL, "/codec",
		shellT(i18n.KeyShellTitleCodec), w, h, dark)
}

func openDevToolsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openDevToolsWindow")
	return devToolsWin.open(mainWin, mainHwnd, uiURL, "/devtools",
		shellT(i18n.KeyShellTitleDevtools), w, h, dark)
}

func openIPQueryWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openIPQueryWindow")
	return ipQueryWin.open(mainWin, mainHwnd, uiURL, "/ipquery",
		shellT(i18n.KeyShellTitleIpquery), w, h, dark)
}

func openCurlOptWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openCurlOptWindow")
	return curlOptWin.open(mainWin, mainHwnd, uiURL, "/curlopt",
		shellT(i18n.KeyShellTitleCurlopt), w, h, dark)
}

func openReverseProxyWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openReverseProxyWindow")
	return reverseProxyWin.open(mainWin, mainHwnd, uiURL, "/reverseproxy",
		shellT(i18n.KeyShellTitleReverseproxy), w, h, dark)
}

func openUpstreamWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openUpstreamWindow")
	return upstreamWin.open(mainWin, mainHwnd, uiURL, "/upstream",
		shellT(i18n.KeyShellTitleUpstream), w, h, dark)
}

func openShortcutsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openShortcutsWindow")
	return shortcutsWin.open(mainWin, mainHwnd, uiURL, "/shortcuts",
		shellT(i18n.KeyShellTitleShortcuts), w, h, dark)
}

func openGrpcWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openGrpcWindow")
	return grpcWin.open(mainWin, mainHwnd, uiURL, "/grpc",
		shellT(i18n.KeyShellTitleGrpc), w, h, dark)
}

func openProtobufWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openProtobufWindow")
	return protobufWin.open(mainWin, mainHwnd, uiURL, "/protobuf",
		shellT(i18n.KeyShellTitleProtobuf), w, h, dark)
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
	grpcWin.closeNow()
	protobufWin.closeNow()
}
