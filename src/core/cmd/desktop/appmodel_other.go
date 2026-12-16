//go:build !windows

package main

// tryRelaunchAsPackagedApp 在非 Windows 平台为空实现。
func tryRelaunchAsPackagedApp() bool { return false }
