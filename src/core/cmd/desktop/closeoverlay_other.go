//go:build !windows

package main

// closeElapsedMS 非 Windows 平台没有 Win32 WM_CLOSE 推迟打点，恒返回 -1。
func closeElapsedMS() int64 { return -1 }
