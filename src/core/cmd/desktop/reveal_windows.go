//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"

	"qing/core/internal/i18n"
	"qing/core/internal/uisrv"
)

// newRevealHook 返回「在资源管理器中定位」实现。
//
// 为什么用 explorer /select，而不是 ShellExecute：
// - /select 能直接选中文件（ShellExecute 只能打开目录，用户还得自己找）；
// - explorer 没有窗口线程要求，不需要 runtime.LockOSThread（与另存为对话框不同）。
//
// ⚠ explorer 的退出码不可靠：成功时也可能返回 1，所以**不看 ExitCode**，
// 只要进程起来了就算成功（这与 Windows 上的通行做法一致）。
func newRevealHook() uisrv.RevealHook {
	return func(path string) error {
		if path == "" {
			return errors.New(shellT(i18n.KeyShellErrPathEmpty))
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			abs = path
		}
		if _, statErr := os.Stat(abs); statErr != nil {
			// 文件已被移动/删除：退回「打开所在目录」，比直接报错有用
			dir := filepath.Dir(abs)
			if st2, e2 := os.Stat(dir); e2 != nil || !st2.IsDir() {
				return errors.New(shellT(i18n.KeyShellErrFileAndDirMissing))
			}
			return startDetachedCommand("explorer.exe", dir)
		}
		// 传进来的是目录⇒ 直接打开它，
		// 而不是 /select 选中它（那只会打开父目录并把这一项高亮）。
		if st, err := os.Stat(abs); err == nil && st.IsDir() {
			return startDetachedCommand("explorer.exe", abs)
		}
		return startDetachedCommand("explorer.exe", "/select,"+abs)
	}
}
