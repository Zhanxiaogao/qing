//go:build !windows

package main

import "qing/core/internal/uisrv"

// 非 Windows 平台没有 GDI 字体枚举封装（macOS 壳是独立进程 cmd/desktop-mac，
// 走自己的 CoreText 实现，不经本包）：不注册钩子 ⇒ /api/fonts 回 501，
// 前端回退内置精选字体列表。本文件只为让本包在非 Windows 上可编译（CI 用）。
func newFontListHook() uisrv.FontListHook { return nil }
