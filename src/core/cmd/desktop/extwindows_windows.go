//go:build windows

package main

// 镜像 / 脚本窗口 —— 从「拦截器」拆出。
//
// /mirror —— 镜像规则列表
// /script —— 脚本规则列表
//
// 将「镜像」与「脚本」拆分为两个独立窗口，与顶栏独立入口保持一一对应，
// 旧的 /intercept 路由已删除（见 uisrv.go 的 handleUI 白名单）。
//
// 为什么复用 bpwindows_windows.go 的 childWin 而不是再写一套窗口壳：
// 子窗口的生命周期逻辑（位置记忆、单实例、置顶、跟随主窗口关闭）完全一样，
// 差别只有「加载哪个路径 / 标题 / 尺寸」。childWin 是本包内的类型，
// 直接复用即可 —— 抄第二份只会让日后改一处漏一处（bpwindows 的文件头就写着这条）。

import (
	"github.com/webview/webview_go"

	"qing/core/internal/i18n"
)

const (
	mirrorWinW     = 1040
	mirrorWinH     = 700
	scriptWinW     = 1105
	scriptWinH     = 620
	scriptEditWinW = 1060
	scriptEditWinH = 700
	scriptTplWinW  = 900
	scriptTplWinH  = 580
	// MCP 服务器窗口：内容是一页配置（Stdio/HTTP 两个页签），不需要很宽。
	mcpWinW = 820
	mcpWinH = 640
	// 网速限制列表窗口：包含三列表格与底部操作区。
	throttleWinW = 1020
	throttleWinH = 620
	// Hosts 管理窗口：分组表格 + 详情配置，与网速限制窗口同量级。
	hostsWinW = 1020
	hostsWinH = 620
)

var (
	// mirrorWin 是「镜像」窗口。
	mirrorWin = childWin{posName: "mirror-window"}
	// scriptWin 是「脚本列表」窗口。
	scriptWin = childWin{posName: "script-window"}
	// scriptEditWin 是「脚本编辑器」窗口。
	scriptEditWin = childWin{posName: "script-edit-window"}
	// scriptTplWin 是「脚本模板」窗口。
	scriptTplWin = childWin{posName: "script-tpl-window"}
	// mcpWin 是「MCP 服务器」配置窗口。
	mcpWin = childWin{posName: "mcp-window"}
	// throttleWin 是「网络限制列表」窗口。
	throttleWin = childWin{posName: "throttle-window"}
	// hostsWin 是「Hosts 管理」窗口。
	hostsWin = childWin{posName: "hosts-window"}
)

// openThrottleWindow 打开（或激活已存在的）网络限制列表窗口。
func openThrottleWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return throttleWin.open(mainWin, mainHwnd, uiURL, "/throttlewin",
		shellT(i18n.KeyShellTitleThrottle), throttleWinW, throttleWinH, dark)
}

// openHostsWindow 打开（或激活已存在的）Hosts 管理窗口。
func openHostsWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return hostsWin.open(mainWin, mainHwnd, uiURL, "/hostswin",
		shellT(i18n.KeyShellTitleHosts), hostsWinW, hostsWinH, dark)
}

// openMcpWindow 打开（或激活已存在的）MCP 配置窗口。
func openMcpWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return mcpWin.open(mainWin, mainHwnd, uiURL, "/mcpwin",
		shellT(i18n.KeyShellTitleMcp), mcpWinW, mcpWinH, dark)
}

// openMirrorWindow 打开（或激活已存在的）镜像窗口。
// 返回 false 时表示当前环境不支持独立子窗口，由前端回退。
func openMirrorWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return mirrorWin.open(mainWin, mainHwnd, uiURL, "/mirror",
		shellT(i18n.KeyShellTitleMirror), mirrorWinW, mirrorWinH, dark)
}

// openScriptWindow 打开（或激活已存在的）脚本窗口。
func openScriptWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return scriptWin.open(mainWin, mainHwnd, uiURL, "/script",
		shellT(i18n.KeyShellTitleScript), scriptWinW, scriptWinH, dark)
}

// openScriptEditWindow 打开脚本编辑器窗口。
func openScriptEditWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return scriptEditWin.open(mainWin, mainHwnd, uiURL, "/scriptedit",
		shellT(i18n.KeyShellTitleScriptEdit), scriptEditWinW, scriptEditWinH, dark)
}

// openScriptTplWindow 打开脚本模板窗口。
func openScriptTplWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	return scriptTplWin.open(mainWin, mainHwnd, uiURL, "/scripttpl",
		shellT(i18n.KeyShellTitleScriptTpl), scriptTplWinW, scriptTplWinH, dark)
}

// closeMirrorScriptWindowsNow 在主窗口关闭时带走这四个窗口。
// 子窗口不设 owner，没人自动带走它，进程就退不掉。
func closeMirrorScriptWindowsNow() {
	mirrorWin.closeNow()
	scriptWin.closeNow()
	scriptEditWin.closeNow()
	scriptTplWin.closeNow()
	mcpWin.closeNow()
	throttleWin.closeNow()
	hostsWin.closeNow()
}
