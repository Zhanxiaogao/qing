//go:build !windows

package main

// singleInstanceAlreadyRunning 在非 Windows 平台恒返回 false。
func singleInstanceAlreadyRunning() bool { return false }

// singleInstanceTaken 在非 Windows 平台不做限制（桌面壳只在 Windows 上使用，
// 这里的实现只为让包在其它平台仍可编译/静态检查）。
func singleInstanceTaken() bool { return false }

// notifyAlreadyRunning 在非 Windows 平台无用户可见行为。
func notifyAlreadyRunning() {}
