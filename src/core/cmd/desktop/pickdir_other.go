//go:build !windows

package main

import "qing/core/internal/uisrv"

// 非 Windows 平台没有本机文件对话框封装：不注册钩子 ⇒ /api/pickdir、/api/pickfile 回 501，
// 前端据此不渲染「选择…」按钮，路径仍可手输。
func newPickHook() uisrv.PickHook { return nil }
