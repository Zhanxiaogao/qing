//go:build !windows

package main

// applyWindowTheme 在非 Windows 平台为空实现（窗口主题仅 Windows 需要）。
func applyWindowTheme(hwnd uintptr, dark bool) {}

// syncAllWindowsTheme 在非 Windows 平台为空实现。
func syncAllWindowsTheme(mainHwnd uintptr, dark bool) {}

// applyWindowIcon 在非 Windows 平台为空实现（窗口图标仅 Windows 需要）。
func applyWindowIcon(hwnd uintptr, exePath string) bool { return false }
