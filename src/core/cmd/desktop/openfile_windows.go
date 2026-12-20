//go:build windows

package main

import (
	"qing/core/internal/i18n"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"qing/core/internal/uisrv"
)

// 原生「打开文件」的系统对话框实现。
//
// 与 savefile_windows.go 同一套手搓 OPENFILENAMEW 的做法（零外部依赖），
// 复用那里的 comdlg32 / openFileNameW / appendUTF16 / procGetForegroundWindow，
// 这里只补「打开」专用的过程指针与标志位，避免同包重复声明。
//
// ⚠ 这个对话框无法在无头自验里验证（需要真实窗口线程）。能离线验证的部分是
// parseOpenFileBuffer：多选返回值是「目录\0文件名\0…\0\0」而不是一条路径，
// 解析错了会拼出半个路径，所以单独抽成纯函数由单测覆盖。

var procGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")

const (
	ofnAllowMultiSelect = 0x00000200
	ofnFileMustExist    = 0x00001000
)

// openDialog 弹「打开」，返回用户选中的完整路径列表；canceled=true 表示取消。
func openDialog(initialDir, title string) (paths []string, canceled bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if initialDir == "" {
		initialDir = downloadsDir()
	}
	if title == "" {
		title = shellT(i18n.KeyShellDialogOpenFile)
	}

	// 过滤器：本工具自己的导出格式 + 所有文件兜底（每段 \0 分隔，最后双 \0）。
	var filterU []uint16
	for _, part := range []string{
		shellT(i18n.KeyShellDialogFilterCapture), "*.har;*.flow;*.json",
		shellT(i18n.KeyShellDialogFilterAll), "*.*",
	} {
		filterU = appendUTF16(filterU, part)
		filterU = append(filterU, 0)
	}
	filterU = append(filterU, 0)

	titleU, _ := syscall.UTF16PtrFromString(title)
	dirU, _ := syscall.UTF16PtrFromString(initialDir)

	// 多选时缓冲里装的是整批文件名的拼接，单个文件名上限 MAX_PATH 不够用；
	// 这里按对话框允许的上限一次性给足，避免选得多时被系统截断。
	buf := make([]uint16, 32768)

	owner, _, _ := procGetForegroundWindow.Call() // 没窗口时返回 0：对话框仍然能弹
	ofn := openFileNameW{
		lStructSize:     uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:       owner,
		lpstrFilter:     &filterU[0],
		nFilterIndex:    1,
		lpstrFile:       &buf[0],
		nMaxFile:        uint32(len(buf)),
		lpstrInitialDir: dirU,
		lpstrTitle:      titleU,
		flags: ofnExplorer | ofnFileMustExist | ofnPathMustExist |
			ofnNoChangeDir | ofnAllowMultiSelect,
	}
	ret, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		// 0 = 取消或出错；与「另存为」一致，一律当取消处理（不会静默丢文件）。
		return nil, true, nil
	}
	return parseOpenFileBuffer(buf), false, nil
}

// parseOpenFileBuffer 按 OPENFILENAMEW 的两种返回格式解析：
// - 单选：整条就是完整路径，后面紧跟 \0（勾了多选标志也只选一个时仍是这样）；
// - 多选：「目录\0文件名\0文件名\0\0」，路径要自己拼回目录。
//
// 判据是「第一个 \0 后面是不是还是 \0」—— 只有单选才可能这样。缓冲是新建的
// 全零数组，读到的第一个空段一定是结束标记，不会把残留内容当文件名。
func parseOpenFileBuffer(buf []uint16) []string {
	firstNul := -1
	for i, c := range buf {
		if c == 0 {
			firstNul = i
			break
		}
	}
	if firstNul <= 0 {
		return nil // 空缓冲：用户没选到东西
	}
	head := syscall.UTF16ToString(buf[:firstNul])
	if firstNul+1 < len(buf) && buf[firstNul+1] == 0 {
		return []string{head}
	}

	paths := make([]string, 0, 8)
	for i := firstNul + 1; i < len(buf); {
		j := i
		for j < len(buf) && buf[j] != 0 {
			j++
		}
		if j == i {
			break // 空段 = 多选结束的第二个 \0
		}
		paths = append(paths, filepath.Join(head, syscall.UTF16ToString(buf[i:j])))
		i = j + 1
	}
	if len(paths) == 0 {
		// 目录后面一个文件名都没有（理论上不会发生），退回目录本身免得前端拿空列表。
		return []string{head}
	}
	return paths
}

// newOpenFileHook 是 uisrv 的「打开」实现：弹对话框 → 回报路径与所在目录。
// dir 用第一个文件所在目录，前端据此记住「上次打开的位置」。
func newOpenFileHook() uisrv.OpenFileHook {
	return func(req uisrv.OpenFileRequest) ([]string, string, bool, error) {
		paths, canceled, err := openDialog(req.Dir, req.Title)
		if err != nil {
			return nil, "", false, err
		}
		if canceled || len(paths) == 0 {
			return nil, "", true, nil
		}
		return paths, filepath.Dir(paths[0]), false, nil
	}
}
