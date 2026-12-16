//go:build !windows

package main

// 启动画面只有 Windows 原生壳实现（见 bootscreen_windows.go）；
// 其他平台沿用页面自带的 #bootMask。
func installBootScreen(hwnd uintptr, effectiveTheme string) {}

func finishBootScreen(hwnd uintptr) {}
