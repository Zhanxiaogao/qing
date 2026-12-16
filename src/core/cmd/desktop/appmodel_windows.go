//go:build windows

package main

import (
	"os"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	appModelActivatedArg = "--appmodel"
	appModelDisableEnv   = "QING_NO_APPMODEL"
	appModelAppID        = "qing"
)

var (
	modKernel32AppModel               = windows.NewLazySystemDLL("kernel32.dll")
	procGetCurrentPackageFamilyName   = modKernel32AppModel.NewProc("GetCurrentPackageFamilyName")
	modOle32AppModel                  = windows.NewLazySystemDLL("ole32.dll")
	procCoInitializeExAppModel        = modOle32AppModel.NewProc("CoInitializeEx")
	procCoUninitializeAppModel        = modOle32AppModel.NewProc("CoUninitialize")
	procCoCreateInstanceAppModel      = modOle32AppModel.NewProc("CoCreateInstance")
	clsidApplicationActivationManager = windows.GUID{
		Data1: 0x45ba127d,
		Data2: 0x10a8,
		Data3: 0x46ea,
		Data4: [8]byte{0x8a, 0xb7, 0x56, 0xea, 0x90, 0x78, 0x94, 0x3c},
	}
	iidIApplicationActivationManager = windows.GUID{
		Data1: 0x2e941141,
		Data2: 0x7f97,
		Data3: 0x4756,
		Data4: [8]byte{0xba, 0x1d, 0x9d, 0xec, 0xde, 0x89, 0x4a, 0x3d},
	}
)

type iApplicationActivationManager struct {
	vtbl *iApplicationActivationManagerVtbl
}

type iApplicationActivationManagerVtbl struct {
	QueryInterface      uintptr
	AddRef              uintptr
	Release             uintptr
	ActivateApplication uintptr
	ActivateForFile     uintptr
	ActivateForProtocol uintptr
}

// currentPackageFamilyName 返回当前进程的 MSIX/Sparse Package Family Name；
// 若未注册稀疏包或运行在非注册目录（如备份目录），返回空字符串。
func currentPackageFamilyName() string {
	if err := procGetCurrentPackageFamilyName.Find(); err != nil {
		return ""
	}
	var length uint32
	rc, _, _ := procGetCurrentPackageFamilyName.Call(
		uintptr(unsafe.Pointer(&length)),
		0,
	)
	const errInsufficientBuffer = 122
	if rc != errInsufficientBuffer || length == 0 {
		return ""
	}
	buf := make([]uint16, length)
	rc, _, _ = procGetCurrentPackageFamilyName.Call(
		uintptr(unsafe.Pointer(&length)),
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if rc != 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func hasCustomQingEnv(environ []string) bool {
	for _, kv := range environ {
		idx := strings.IndexByte(kv, '=')
		if idx <= 0 {
			continue
		}
		key := strings.ToUpper(kv[:idx])
		val := strings.TrimSpace(kv[idx+1:])
		if strings.HasPrefix(key, "QING_") && val != "" {
			return true
		}
	}
	return false
}

func isProcessElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// tryRelaunchAsPackagedApp 在「已注册 Sparse Package 且本次为直接双击启动」时，
// 通过 IApplicationActivationManager::ActivateApplication 以完整 AppModel 身份重新激活自身。
//
// 为什么需要接力：
//   - Windows 11 Build 26200 下，直接双击带 <msix> 清单的 exe 时，仅主进程获得包身份，
//     其派生的 msedgewebview2.exe 子进程不继承包身份，任务管理器仍分成两组；
//   - 经 AppModel 激活启动后，主进程与全部 WebView2 子进程共享同一个 Package Family Name，
//     任务管理器会将全部 8 个进程统一收纳到 qing 主程序分组下。
//
// 安全兜底（以下任一情况直接跳过，零副作用）：
//   - 未注册稀疏包的普通绿色版电脑：GetCurrentPackageFamilyName 返回空；
//   - 已由 AppModel 激活（带 --appmodel）或传入了任意自定义命令行参数；
//   - 调用方设置了任意 QING_* 环境变量（如 diag-start.cmd 的 QING_DIAG_LOG、QING_NO_APPMODEL=1），
//     避免经 Explorer 接力后丢失父进程自定义环境变量；
//   - 以管理员权限运行（右键“以管理员身份运行”），避免经 Explorer 接力后被降权；
//   - 任何 COM 调用失败 → 返回 false，照常按普通绿色版启动。
func tryRelaunchAsPackagedApp() bool {
	if len(os.Args) > 1 {
		return false
	}
	if hasCustomQingEnv(os.Environ()) {
		return false
	}
	if isProcessElevated() {
		return false
	}
	pfn := currentPackageFamilyName()
	if pfn == "" {
		return false
	}

	const coinitApartmentThreaded = 0x2
	hrInit, _, _ := procCoInitializeExAppModel.Call(0, coinitApartmentThreaded)
	// S_OK (0) 或 S_FALSE (1) 表示需要配对 CoUninitialize；RPC_E_CHANGED_MODE 则不反初始化。
	needUninit := hrInit == 0 || hrInit == 1
	if needUninit {
		defer procCoUninitializeAppModel.Call()
	}

	const clsctxLocalServer = 0x4
	var mgr *iApplicationActivationManager
	hr, _, _ := procCoCreateInstanceAppModel.Call(
		uintptr(unsafe.Pointer(&clsidApplicationActivationManager)),
		0,
		clsctxLocalServer,
		uintptr(unsafe.Pointer(&iidIApplicationActivationManager)),
		uintptr(unsafe.Pointer(&mgr)),
	)
	if int32(hr) < 0 || mgr == nil {
		return false
	}
	defer syscall.SyscallN(mgr.vtbl.Release, uintptr(unsafe.Pointer(mgr)))

	aumid, err := windows.UTF16PtrFromString(pfn + "!" + appModelAppID)
	if err != nil {
		return false
	}
	argPtr, err := windows.UTF16PtrFromString(appModelActivatedArg)
	if err != nil {
		return false
	}
	var pid uint32
	hr, _, _ = syscall.SyscallN(
		mgr.vtbl.ActivateApplication,
		uintptr(unsafe.Pointer(mgr)),
		uintptr(unsafe.Pointer(aumid)),
		uintptr(unsafe.Pointer(argPtr)),
		0, // AO_NONE
		uintptr(unsafe.Pointer(&pid)),
	)
	return int32(hr) >= 0 && pid != 0
}
