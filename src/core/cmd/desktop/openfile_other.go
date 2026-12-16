//go:build !windows

package main

import "qing/core/internal/uisrv"

// 非 Windows 平台没有 comdlg32：不注册钩子 ⇒ /api/openfile 回 501，
// 前端据此不渲染原生打开入口（与 savefile 的处理一致）。
func newOpenFileHook() uisrv.OpenFileHook { return nil }
