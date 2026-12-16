//go:build !windows

package main

import (
	webview "github.com/webview/webview_go"
)

// setupWindowControls 在非 Windows 平台为空实现。
// 自绘标题栏的窗口子类化是 Windows 专有机制（WM_NCCALCSIZE / WM_NCHITTEST 等）。
func setupWindowControls(w webview.WebView, hwnd uintptr) {}

// setupChildWindowControls 同上，子窗口侧的空实现。
func setupChildWindowControls(w webview.WebView, hwnd uintptr) {}

// desktopMemStats 在非 Windows 平台返回 nil。
func desktopMemStats() map[string]any { return nil }
