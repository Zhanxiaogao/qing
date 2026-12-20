//go:build windows

package main

import (
	"qing/core/internal/i18n"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"qing/core/internal/uisrv"
)

// 「选择文件夹 / 文件」的系统对话框实现。
//
// 为什么手搓 COM 而不是引第三方库：本项目要求零外部依赖、离线可构建。
// 用 IFileOpenDialog + FOS_PICKFOLDERS —— 微软官方对 Vista+ 的推荐实现
// （SHBrowseForFolderW 是 XP 风格、默认不能新建文件夹，官方已标注不推荐）。
// CoCreateInstance / SetOptions 失败时回退 SHBrowseForFolderW，保证老环境也能选。
//
// ⚠ 与 savefile_windows.go 一样，这个对话框**无法在无头自验里验证**（需要真实窗口线程）。
// 可验证的部分在 uisrv/pickdir_test.go（接口契约，用假钩子）。vtable 索引用常量并在
// 注释里标出名字：写错会在真机上表现为「点了没弹窗」，而不是编译错误。
//
// 线程：COM 文件对话框要求 STA，必须 LockOSThread 并在同一线程初始化 / 反初始化。

var (
	procSHCreateItemFromParsingName = shell32.NewProc("SHCreateItemFromParsingName")
	procSHBrowseForFolderW          = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW        = shell32.NewProc("SHGetPathFromIDListW")
	procCoInitializeEx              = ole32.NewProc("CoInitializeEx")
	procCoUninitialize              = ole32.NewProc("CoUninitialize")
	procCoCreateInstance            = ole32.NewProc("CoCreateInstance")
)

// CLSID_FileOpenDialog = {DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7}
var clsidFileOpenDialog = syscall.GUID{
	Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE,
	Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7},
}

// IID_IFileOpenDialog = {D57C7288-D4AD-4768-BE02-9D969532D960}
var iidIFileOpenDialog = syscall.GUID{
	Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768,
	Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60},
}

// IID_IShellItem = {43826D1E-E718-42EE-BC55-A1E261C37BFE}
var iidIShellItem = syscall.GUID{
	Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE,
	Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE},
}

// iFileDialogVtbl 是 IFileOpenDialog 的完整 vtable 布局（**只用来算下标**，不参与调用）。
// 顺序来自 mingw 头 shobjidl.h 的 IFileDialogVtbl：IUnknown → IModalWindow → IFileDialog。
// 下标一律由 Offsetof 算出 —— 谁调了字段顺序，常量会跟着变，不会出现「数字只改了半截」。
// ⚠ 复核实测：这里最初把 SetTitle 写成 16、GetResult 写成 19（真实是 17 / 20），
// 真机上表现为「设标题时把标题缓冲当输出指针写、取结果时调成 SetFileNameLabel 回 500」。
type iFileDialogVtbl struct {
	QueryInterface, AddRef, Release                                           uintptr
	Show                                                                      uintptr
	SetFileTypes, SetFileTypeIndex, GetFileTypeIndex, Advise, Unadvise        uintptr
	SetOptions, GetOptions, SetDefaultFolder, SetFolder, GetFolder            uintptr
	GetCurrentSelection, SetFileName, GetFileName, SetTitle, SetOkButtonLabel uintptr
	SetFileNameLabel, GetResult, AddPlace, SetDefaultExtension                uintptr
	Close, SetClientGuid, ClearClientData, SetFilter                          uintptr
}

// iShellItemVtbl 同理：IUnknown(0-2) → BindToHandler(3) → GetParent(4) → GetDisplayName(5) → …
type iShellItemVtbl struct {
	QueryInterface, AddRef, Release uintptr
	BindToHandler, GetParent        uintptr
	GetDisplayName                  uintptr
	GetAttributes, Compare          uintptr
}

const (
	vtRelease         = uintptr(unsafe.Offsetof(iFileDialogVtbl{}.Release)) / 8
	vtShow            = uintptr(unsafe.Offsetof(iFileDialogVtbl{}.Show)) / 8
	vtSetFileTypes    = uintptr(unsafe.Offsetof(iFileDialogVtbl{}.SetFileTypes)) / 8
	vtSetOptions      = uintptr(unsafe.Offsetof(iFileDialogVtbl{}.SetOptions)) / 8
	vtGetOptions      = uintptr(unsafe.Offsetof(iFileDialogVtbl{}.GetOptions)) / 8
	vtSetFolder       = uintptr(unsafe.Offsetof(iFileDialogVtbl{}.SetFolder)) / 8
	vtSetTitle        = uintptr(unsafe.Offsetof(iFileDialogVtbl{}.SetTitle)) / 8
	vtGetResult       = uintptr(unsafe.Offsetof(iFileDialogVtbl{}.GetResult)) / 8
	vtItemRelease     = uintptr(unsafe.Offsetof(iShellItemVtbl{}.Release)) / 8
	vtItemDisplayName = uintptr(unsafe.Offsetof(iShellItemVtbl{}.GetDisplayName)) / 8
)

const (
	fosOverwritePrompt  = 0x00000002
	fosNoChangeDir      = 0x00000008
	fosPickFolders      = 0x00000020
	fosForceFileSystem  = 0x00000040
	fosPathMustExist    = 0x00000800
	fosFileMustExist    = 0x00001000
	sigdnFileSystemPath = 0x80058000
	coinitApartment     = 0x2 | 0x4 // COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE
	clsctxAll           = 0x17
	rpcChangedMode      = 0x80010106
	errorCancelled      = 0x800704C7
)

// comCall 按 vtable 下标调用一个 COM 方法（this 永远是第一个参数）。
func comCall(this unsafe.Pointer, index uintptr, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(this)
	fn := *(*uintptr)(unsafe.Add(vtbl, index*unsafe.Sizeof(uintptr(0))))
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(this))
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

// hresultFailed 判断 HRESULT 是否为失败码（最高位为 1）。
func hresultFailed(hr uintptr) bool { return int32(uint32(hr)) < 0 }

// comdlgFilterSpec 与 COMDLG_FILTERSPEC 逐字段对应。
type comdlgFilterSpec struct {
	Name *uint16
	Spec *uint16
}

// pickDialog 弹一次原生选择对话框。dirOnly=true 时只选文件夹。
func pickDialog(req uisrv.PickRequest) (path string, canceled bool, err error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coinitApartment)
	if hr == rpcChangedMode {
		// 线程已是 MTA：文件对话框要求 STA，换了也没法在同一线程重建。
		// 这不是用户能处理的错误，直接报清楚（真机上几乎不会发生：Go 线程默认未初始化 COM）。
		return "", false, errors.New(shellT(i18n.KeyShellErrComMta))
	}
	if hresultFailed(hr) {
		return "", false, fmt.Errorf("%s", shellT(i18n.KeyShellErrComInitFail, "hr", fmt.Sprintf("0x%X", hr)))
	}
	defer procCoUninitialize.Call()

	var dlg unsafe.Pointer
	hr, _, _ = procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, clsctxAll,
		uintptr(unsafe.Pointer(&iidIFileOpenDialog)), uintptr(unsafe.Pointer(&dlg)))
	if hresultFailed(hr) || dlg == nil {
		// 极老系统 / COM 被禁用：退回老式树形框。
		return browseForFolder(req)
	}
	defer comCall(dlg, vtRelease)

	// 选项：基于系统默认值改，别整体覆盖（否则会丢掉对话框自身的默认行为）。
	var opts uint32
	if h := comCall(dlg, vtGetOptions, uintptr(unsafe.Pointer(&opts))); hresultFailed(h) {
		opts = 0
	}
	opts |= fosNoChangeDir | fosForceFileSystem | fosPathMustExist
	if req.DirOnly {
		opts |= fosPickFolders
		opts &^= fosFileMustExist
	} else {
		opts |= fosFileMustExist
		opts &^= fosPickFolders
	}
	if hr = comCall(dlg, vtSetOptions, uintptr(opts)); hresultFailed(hr) {
		return browseForFolder(req)
	}

	// 标题
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = shellT(i18n.KeyShellDialogPickFolder)
		if !req.DirOnly {
			title = shellT(i18n.KeyShellDialogPickFile)
		}
	}
	if tp, e := syscall.UTF16PtrFromString(title); e == nil {
		comCall(dlg, vtSetTitle, uintptr(unsafe.Pointer(tp)))
		runtime.KeepAlive(tp)
	}

	// 初始目录（不存在就忽略，让系统用自己的默认位置）
	if init := strings.TrimSpace(req.Initial); init != "" {
		if ip, e := syscall.UTF16PtrFromString(init); e == nil {
			var item unsafe.Pointer
			hr, _, _ = procSHCreateItemFromParsingName.Call(
				uintptr(unsafe.Pointer(ip)), 0,
				uintptr(unsafe.Pointer(&iidIShellItem)), uintptr(unsafe.Pointer(&item)))
			if !hresultFailed(hr) && item != nil {
				comCall(dlg, vtSetFolder, uintptr(item))
				comCall(item, vtItemRelease)
			}
			runtime.KeepAlive(ip)
		}
	}

	// 文件过滤器（仅文件模式；空 = 不过滤，系统给「所有文件」）
	if !req.DirOnly && len(req.Exts) > 0 {
		specs, keep := buildFilterSpecs(req.Exts)
		if len(specs) > 0 {
			comCall(dlg, vtSetFileTypes, uintptr(len(specs)), uintptr(unsafe.Pointer(&specs[0])))
			runtime.KeepAlive(specs)
			runtime.KeepAlive(keep)
		}
	}

	owner, _, _ := procGetForegroundWindow.Call() // 没窗口时返回 0：对话框仍然能弹
	hr = comCall(dlg, vtShow, owner)
	if hr == errorCancelled {
		return "", true, nil
	}
	if hresultFailed(hr) {
		return "", false, fmt.Errorf("%s", shellT(i18n.KeyShellErrDlgHrFail, "hr", fmt.Sprintf("0x%X", hr)))
	}

	var item unsafe.Pointer
	hr = comCall(dlg, vtGetResult, uintptr(unsafe.Pointer(&item)))
	if hresultFailed(hr) || item == nil {
		return "", false, fmt.Errorf("%s", shellT(i18n.KeyShellErrDlgNoResult, "hr", fmt.Sprintf("0x%X", hr)))
	}
	defer comCall(item, vtItemRelease)

	var raw unsafe.Pointer
	hr = comCall(item, vtItemDisplayName, sigdnFileSystemPath, uintptr(unsafe.Pointer(&raw)))
	if hresultFailed(hr) || raw == nil {
		return "", false, fmt.Errorf("%s", shellT(i18n.KeyShellErrDlgNoPath, "hr", fmt.Sprintf("0x%X", hr)))
	}
	defer procCoTaskMemFree.Call(uintptr(raw))
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(raw), 32768)), false, nil
}

// buildFilterSpecs 把 ["pem","crt"] 变成两条 COMDLG_FILTERSPEC：
// 「PEM 文件 (*.pem;*.crt)」+「所有文件 (*.*)」。keep 持有 UTF-16 指针，防 GC 提前回收。
func buildFilterSpecs(exts []string) ([]comdlgFilterSpec, []*uint16) {
	var keep []*uint16
	var globs []string
	seen := map[string]bool{}
	for _, e := range exts {
		e = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(e)), ".")
		if e == "" || seen[e] {
			continue
		}
		seen[e] = true
		globs = append(globs, "*."+e)
	}
	if len(globs) == 0 {
		return nil, nil
	}
	label := shellT(i18n.KeyShellDialogFilterExt, "exts", strings.ToUpper(strings.Join(seen2slice(seen), " / ")), "globs", strings.Join(globs, ";"))
	np, e1 := syscall.UTF16PtrFromString(label)
	sp, e2 := syscall.UTF16PtrFromString(strings.Join(globs, ";"))
	ap, e3 := syscall.UTF16PtrFromString(shellT(i18n.KeyShellDialogFilterAll))
	bp, e4 := syscall.UTF16PtrFromString("*.*")
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
		return nil, nil
	}
	keep = []*uint16{np, sp, ap, bp}
	return []comdlgFilterSpec{{Name: np, Spec: sp}, {Name: ap, Spec: bp}}, keep
}

// seen2slice 把扩展名集合稳定成切片（排序只为输出可复现）。
func seen2slice(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ { // 插入排序，避免为 3 个元素引 sort
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// ---- 老式回退：SHBrowseForFolderW ----

// browseInfoW 与 Win32 BROWSEINFOW 逐字段对应（x64 下 Sizeof == 64）。
type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	_              uint32 // 对齐
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
	_              uint32 // 对齐
}

const (
	bifReturnOnlyFSDirs = 0x0001
	bifNewDialogStyle   = 0x0040
	bifUseNewUI         = bifReturnOnlyFSDirs | bifNewDialogStyle | 0x0010 // BIF_EDITBOX
)

// browseForFolder 是 IFileOpenDialog 不可用时的回退实现；文件选择在回退路径下不支持
// （老式对话框没有文件模式），直接报错让用户手输。
func browseForFolder(req uisrv.PickRequest) (string, bool, error) {
	if !req.DirOnly {
		return "", false, errors.New(shellT(i18n.KeyShellDialogErrUnavailable))
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = shellT(i18n.KeyShellDialogPickFolder)
	}
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	display := make([]uint16, syscall.MAX_PATH)
	owner, _, _ := procGetForegroundWindow.Call()

	bi := browseInfoW{
		hwndOwner:      owner,
		pszDisplayName: &display[0],
		lpszTitle:      titlePtr,
		ulFlags:        bifUseNewUI,
	}
	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	runtime.KeepAlive(titlePtr)
	runtime.KeepAlive(display)
	if pidl == 0 {
		return "", true, nil // 取消
	}
	defer procCoTaskMemFree.Call(pidl)

	buf := make([]uint16, syscall.MAX_PATH*8)
	ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	if ok == 0 {
		return "", false, errors.New(shellT(i18n.KeyShellDialogErrNoFolderPath))
	}
	return syscall.UTF16ToString(buf), false, nil
}

// newPickHook 是 uisrv 的「选择文件夹 / 文件」实现。
func newPickHook() uisrv.PickHook {
	return func(req uisrv.PickRequest) (string, bool, error) {
		return pickDialog(req)
	}
}
