//go:build !windows

package main

// installProcessJobGuard 在非 Windows 平台为空实现，仅保证跨平台编译通过。
func installProcessJobGuard() error { return nil }
