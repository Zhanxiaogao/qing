//go:build !windows

package main

import "qing/core/internal/uisrv"

// 非 Windows 平台没有资源管理器：不注册钩子 ⇒ /api/reveal 回 501，
// 前端只提示一句失败，其它功能不受影响。
func newRevealHook() uisrv.RevealHook { return nil }
