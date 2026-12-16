//go:build !windows

package main

import "qing/core/internal/uisrv"

// 非 Windows 平台没有 comdlg32：不注册钩子 ⇒ /api/savefile 回 501，
// 前端自动回退到浏览器原生下载（行为与改动前一致）。
func newSaveFileHook() uisrv.SaveFileHook { return nil }
