//go:build windows

package main

import (
	"qing/core/internal/i18n"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"qing/core/internal/uisrv"
)

// 「另存为」的系统对话框实现。
//
// 为什么手搓 OPENFILENAMEW 而不是引第三方库：本项目要求零外部依赖、离线可构建，
// 而 comdlg32!GetSaveFileNameW 就够用（选目录 + 覆盖确认 + 扩展名都由系统处理）。
//
// ⚠ 这个对话框**无法在无头自验里验证**（需要真实窗口线程）。可验证的部分在
// uisrv/savefile_test.go（接口契约，用假钩子）。若本文件里的结构体布局写错，
// savefile_win_layout_test.go 的 Sizeof 断言会先炸，不必等真机才发现。
//
// 线程：GetSaveFileNameW 自带模态消息循环，可从任意线程调用；仍 LockOSThread
// 以防 Go 调度器在调用期间把 goroutine 迁走（导致 hwnd 归属错乱）。

var (
	comdlg32             = syscall.NewLazyDLL("comdlg32.dll")
	procGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")
	// 注意：user32 与 procGetForegroundWindow 由 theme_windows.go / nativewindow_windows.go
	// 已经在 package main 里声明过，这里**不要重复声明**（会 redeclared 编译错误）。
	shell32              = syscall.NewLazyDLL("shell32.dll")
	procSHGetKnownFolder = shell32.NewProc("SHGetKnownFolderPath")
	ole32                = syscall.NewLazyDLL("ole32.dll")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
)

// openFileNameW 与 Win32 OPENFILENAMEW 逐字段对应（x64 下 Sizeof 必须 == 152）。
// Go 会按字段类型自动补齐对齐空隙，所以这里不手写 padding —— 手写反而容易补错。
type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	flagsEx           uint32
}

const (
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnExplorer        = 0x00080000
)

// folderIDDownloads = {374DE290-123F-4565-9164-39C4925E467B}
var folderIDDownloads = syscall.GUID{
	Data1: 0x374DE290, Data2: 0x123F, Data3: 0x4565,
	Data4: [8]byte{0x91, 0x64, 0x39, 0xC4, 0x92, 0x5E, 0x46, 0x7B},
}

// downloadsDir 取系统「下载」文件夹；取不到再退 %USERPROFILE%\Downloads、%USERPROFILE%。
func downloadsDir() string {
	var p *uint16
	hr, _, _ := procSHGetKnownFolder.Call(
		uintptr(unsafe.Pointer(&folderIDDownloads)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if hr == 0 && p != nil {
		defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
		s := syscall.UTF16ToString(unsafe.Slice(p, 32768))
		if s != "" {
			return s
		}
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return ""
	}
	dl := filepath.Join(home, "Downloads")
	if st, err := os.Stat(dl); err == nil && st.IsDir() {
		return dl
	}
	return home
}

// appendUTF16 把 s 按 UTF-16 追加到 dst（处理代理对），**不**追加结尾 NUL。
// 为什么不用 syscall.UTF16FromString：它遇到字符串里的 \x00 会直接返回 EINVAL，
// 而 OPENFILENAME 的过滤器本来就是「\0 分隔 + 双 \0 结尾」—— 用它必炸。
func appendUTF16(dst []uint16, s string) []uint16 {
	for _, r := range s {
		if r <= 0xFFFF {
			dst = append(dst, uint16(r))
		} else {
			r -= 0x10000
			dst = append(dst, 0xD800+uint16(r>>10), 0xDC00+uint16(r&0x3FF))
		}
	}
	return dst
}

// saveDialog 弹「另存为」，返回用户选的完整路径；canceled=true 表示取消。
func saveDialog(initialDir, name string) (path string, canceled bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if initialDir == "" {
		initialDir = downloadsDir()
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")

	// 过滤器：按扩展名给一条 + 所有文件兜底（每段 \0 分隔，最后双 \0）
	pattern := "*." + ext
	label := shellT(i18n.KeyShellDialogFilterSingleExt, "ext", ext)
	if ext == "" {
		pattern, label = "*.*", shellT(i18n.KeyShellDialogFilterAll)
	}
	var filterU []uint16
	for _, part := range []string{label, pattern, shellT(i18n.KeyShellDialogFilterAll), "*.*"} {
		filterU = appendUTF16(filterU, part)
		filterU = append(filterU, 0)
	}
	filterU = append(filterU, 0) // 双 \0 结尾

	titleU, _ := syscall.UTF16PtrFromString(shellT(i18n.KeyShellDialogSaveFile))
	dirU, _ := syscall.UTF16PtrFromString(initialDir)
	defExtU, _ := syscall.UTF16PtrFromString(ext)

	buf := make([]uint16, syscall.MAX_PATH*8)
	start := appendUTF16(nil, name)
	copy(buf, start)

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
		lpstrDefExt:     defExtU,
		flags:           ofnOverwritePrompt | ofnPathMustExist | ofnNoChangeDir | ofnExplorer,
	}
	ret, _, _ := procGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if ret == 0 {
		// 0 = 取消 **或** 出错；COMMDlgExtendedError!=0 才是真错误。
		// 为了让前端体验一致，这里一律当「取消」处理（真写盘失败另有路径）。
		return "", true, nil
	}
	return syscall.UTF16ToString(buf), false, nil
}

// newSaveFileHook 是 uisrv 的「另存为」实现：弹对话框 → 写盘 → 回报路径与目录。
func newSaveFileHook() uisrv.SaveFileHook {
	return func(req uisrv.SaveFileRequest) (string, string, bool, error) {
		path, canceled, err := saveDialog(req.Dir, filepath.Base(req.Name))
		if err != nil {
			return "", "", false, err
		}
		if canceled || path == "" {
			return "", "", true, nil
		}
		if err := os.WriteFile(path, req.Data, 0o644); err != nil {
			return "", "", false, err
		}
		return path, filepath.Dir(path), false, nil
	}
}

// 编译期断言：openFileNameW 必须与 Win32 OPENFILENAMEW 在 x64 下的尺寸一致（152 字节）。
// 写错一个字段类型就会在这里编不过，而不是等到真机上「点了没反应」。
// 原理：[1]struct{}{} 用常量索引，索引非 0 即为越界 → 编译错误。
const _ofnSizeCheck = unsafe.Sizeof(openFileNameW{}) - 152

var _ = [1]struct{}{}[_ofnSizeCheck]
