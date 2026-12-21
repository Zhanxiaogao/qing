//go:build windows

package main

// SSL 代理窗口。
//
// 为什么单独开窗而不是继续塞设置抽屉：SSL 策略是「一套一套的名字 + 规则 + 模式」，
// 本质是一张可增删改排序的表，塞进设置树里既看不见全貌，也做不了右键菜单 / 快捷键。
// 复用 childWin（与网关 / 断点 / 二维码窗口同构），生命周期逻辑一行不用重写：
// 1. 不设 owner —— 才有独立任务栏按钮与 Alt+Tab
// 2. 关掉它不会终止进程（webview 内部窗口引用计数）
// 3. 位置记忆存 %APPDATA%\qing\ssl-window.json
// 4. 创建派发到 UI 线程（webview init 里 runtime.LockOSThread）
//
// 默认逻辑尺寸由 shellapi.Specs 统一维护（常规档），确保三列表格与新建对话框完整展示。

import (
	"qing/core/internal/i18n"
	webview "github.com/webview/webview_go"
)

var sslWin = childWin{posName: "ssl-window", specName: "openSSLWindow"}

// openSSLWindow 打开 SSL 代理窗口；已存在则激活置前。
func openSSLWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL string, dark bool) bool {
	w, h := childDefaultSize("openSSLWindow")
	return sslWin.open(mainWin, mainHwnd, uiURL, "/ssl",
		shellT(i18n.KeyShellTitleSsl), w, h, dark)
}

// closeSSLWindowNow 在主窗口关闭时带走 SSL 窗口（不设 owner 就没人自动带走，进程会退不掉）。
func closeSSLWindowNow() { sslWin.closeNow() }
