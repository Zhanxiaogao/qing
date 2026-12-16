//go:build !windows

package main

import (
	webview "github.com/webview/webview_go"
)

// 断点相关的独立窗口在非 Windows 平台为桩实现：
// 返回 false 表示当前环境不支持，前端会回退为页内提示（与重写/设置窗口一致）。
// 真要做 macOS 版时，这里替换为对应的 Cocoa 实现即可，调用方无需改动。

func openBreakpointWindow(webview.WebView, uintptr, string, bool) bool     { return false }
func openBreakpointExecWindow(webview.WebView, uintptr, string, bool) bool { return false }

// 断点执行器·响应窗：非 Windows 平台同样是桩。
func openBreakpointRespWindow(webview.WebView, uintptr, string, bool) bool { return false }

// 网关列表窗口：非 Windows 平台同样是桩。
func openGatewayWindow(webview.WebView, uintptr, string, bool) bool                 { return false }
func closeGatewayWindowNow()                                                        {}
func closeBreakpointWindowsNow()                                                    {}
func activateBreakpointExec() bool                                                  { return false }
func activateBreakpointResp() bool                                                  { return false }
func scheduleStartupBreakpointPrewarm(webview.WebView, uintptr, string, bool, bool) {}
func syncBreakpointPrewarm(webview.WebView, uintptr, string, bool, bool)            {}

// 二维码窗口：非 Windows 平台同样是桩。
func openQRWindow(webview.WebView, uintptr, string, bool) bool { return false }
func closeQRWindowNow()                                        {}

// SSL 代理窗口：非 Windows 平台同样是桩。
func openSSLWindow(webview.WebView, uintptr, string, bool) bool { return false }
func closeSSLWindowNow()                                        {}

// 重写详情窗口：非 Windows 平台同样是桩。
func openRewriteEditWindow(webview.WebView, uintptr, string, string, string, bool) bool { return false }
func closeRewriteEditWindowsNow()                                                       {}

// 动态替换「变量助手」窗口：非 Windows 平台同样是桩。
func openDynamicAssistWindow(webview.WebView, uintptr, string, string, string, bool) bool {
	return false
}
func closeDynamicAssistWindowNow() {}

// 局部修改「修改助手」窗口：非 Windows 平台同样是桩。
func openModifyAssistWindow(webview.WebView, uintptr, string, string, string, bool) bool {
	return false
}
func closeModifyAssistWindowNow() {}

// 断点详情窗口：非 Windows 平台同样是桩。
func openBreakpointEditWindow(webview.WebView, uintptr, string, string, string, bool) bool {
	return false
}
func closeBpEditWindowsNow() {}
