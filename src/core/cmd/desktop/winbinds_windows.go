//go:build windows

package main

import (
	webview "github.com/webview/webview_go"
)

// bindAllWindowOpeners 将桌面壳支持的全部独立窗口打开与断点激活函数统一绑定到目标 WebView。
// 主窗与所有子窗共用这一份注册表，避免子窗间互跳（如设置窗打开 SSL/快捷键、详情窗打开 SSL）
// 因漏绑宿主函数而误报「当前环境不支持 / 仅支持桌面版」。
// 主题与主窗实例均在调用期实时读取，防止长寿子窗捕获建窗时的旧主题。
func bindAllWindowOpeners(v, mainWin webview.WebView, mainHwnd uintptr, uiURL string, fallbackDark bool) {
	if v == nil {
		return
	}
	resolveMain := func() webview.WebView {
		if mainWin != nil {
			return mainWin
		}
		return mainWebView
	}
	darkNow := func() bool {
		return currentDarkTheme(fallbackDark)
	}

	v.Bind("openSettingsWindow", func() bool {
		return openSettingsWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openRewriteWindow", func() bool {
		return openRewriteWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openRewriteEditWindow", func(ruleID, ruleName string) bool {
		return openRewriteEditWindow(resolveMain(), mainHwnd, uiURL, ruleID, ruleName, darkNow())
	})
	v.Bind("openDynamicAssistWindow", func(sid, title string) bool {
		return openDynamicAssistWindow(resolveMain(), mainHwnd, uiURL, sid, title, darkNow())
	})
	v.Bind("openModifyAssistWindow", func(sid, title string) bool {
		return openModifyAssistWindow(resolveMain(), mainHwnd, uiURL, sid, title, darkNow())
	})
	v.Bind("openBreakpointEditWindow", func(bpID, bpName string) bool {
		return openBreakpointEditWindow(resolveMain(), mainHwnd, uiURL, bpID, bpName, darkNow())
	})
	v.Bind("openDetailWindow", func() bool {
		return openDetailWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openGatewayWindow", func() bool {
		return openGatewayWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openBreakpointWindow", func() bool {
		return openBreakpointWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openBreakpointExecWindow", func() bool {
		return openBreakpointExecWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openBreakpointRespWindow", func() bool {
		return openBreakpointRespWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openMirrorWindow", func() bool {
		return openMirrorWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openScriptWindow", func() bool {
		return openScriptWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openScriptEditWindow", func() bool {
		return openScriptEditWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openScriptTplWindow", func() bool {
		return openScriptTplWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openMcpWindow", func() bool {
		return openMcpWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openThrottleWindow", func() bool {
		return openThrottleWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openHostsWindow", func() bool {
		return openHostsWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openQRWindow", func() bool {
		return openQRWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openSSLWindow", func() bool {
		return openSSLWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openAIWindow", func() bool {
		return openAIWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openTerminalWindow", func() bool {
		return openTerminalWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openCodecWindow", func() bool {
		return openCodecWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openDevToolsWindow", func() bool {
		return openDevToolsWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openIPQueryWindow", func() bool {
		return openIPQueryWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openCurlOptWindow", func() bool {
		return openCurlOptWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openReverseProxyWindow", func() bool {
		return openReverseProxyWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openUpstreamWindow", func() bool {
		return openUpstreamWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openShortcutsWindow", func() bool {
		return openShortcutsWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openGrpcWindow", func() bool {
		return openGrpcWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("openProtobufWindow", func() bool {
		return openProtobufWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("activateBreakpointExec", func() bool {
		if activateBreakpointExec() {
			return true
		}
		return openBreakpointExecWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
	v.Bind("activateBreakpointResp", func() bool {
		if activateBreakpointResp() {
			return true
		}
		return openBreakpointRespWindow(resolveMain(), mainHwnd, uiURL, darkNow())
	})
}
