//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// ── 单实例保护（A20）────────────────────────────────────────────────────────
//
// 为什么必须做：本程序的抓包端口(9000)与管理端口(9001)都是**写死**的，第二个实例
// 抢不到端口却不会退出 —— 它的 waitReady 会被第一个实例的 UI 应答（端口就绪），
// 于是照常走完启动流程，开出一扇指向**同一个后端**的第二窗口。
//
// 真正的损害发生在「第二个实例被关掉」时：它的 api.Shutdown 会执行
// 「清理指向本程序端口的系统代理」，把第一个实例设好的系统代理一并清掉 ——
// 用户看到的是「关掉莫名其妙多出来的那个窗口，抓包就断了」。
// 启动路径上的 sysops.ResetOwnedSystemProxyFor 有同类副作用。
//
// 所以判定必须放在 main 的**第一步**：早于证书管理器、抓包内核、
// 以及任何系统代理动作。
//
// 用命名互斥体（而不是锁文件）的原因：进程无论正常退出还是崩溃，句柄都会被
// 内核自动关闭、名字随之释放 —— 不会像锁文件那样留下「假死锁」把用户挡在门外。
//
// 命名空间：不带 "Global\" 前缀 = 会话内唯一。普通用户没有
// SeCreateGlobalPrivilege，"Global\" 名字会创建失败；而「同一个用户重复双击」
// 正是本功能要挡的场景，会话内唯一已经够用（跨用户/跨会话重复启动仍可能发生，
// 属已知边界）。

const (
	// errorAlreadyExists = ERROR_ALREADY_EXISTS（CreateMutexW 的 LastError）
	errorAlreadyExists = 183
	// mbIconInformation / mbSetForeground（MessageBoxW 的 uType 位）
	mbIconInformation = 0x00000040
	mbSetForeground   = 0x00010000
	// singleInstanceMutexName 默认互斥体名（不按 exe 路径生成）：端口写死，
	// 两份不同目录的 qing 也必然互相抢端口，所以它们本就该互斥。
	singleInstanceMutexName = "qing-mitm-single-instance-v1"
	// mainWindowTitle 必须与 main.go 里 w.SetTitle("qing") 一致。
	// FindWindowW 是**精确**匹配，其余窗口标题都是「设置 — qing」「会话详情 — qing」
	// 这种带前缀的形式，所以不会误命中。
	mainWindowTitle = "qing"
)

var (
	procCreateMutexW = kernel32.NewProc("CreateMutexW")
	procOpenMutexW   = kernel32.NewProc("OpenMutexW")
	procFindWindowW  = user32.NewProc("FindWindowW")
	procMessageBoxW  = user32.NewProc("MessageBoxW")

	// singleInstanceMutex 持有互斥体句柄直到进程结束。
	//
	// 必须有包级引用：句柄一旦被关闭，名字就释放了、保护随之失效。
	singleInstanceMutex syscall.Handle
)

// activeMutexName 是实际参与判定的名字，默认取上面的常量。
//
// 提成变量只为单测：测试会把名字换成带 pid 的唯一串，否则「本机真的开着 qing」
// 会让用例把「别人占用了默认名」误判成自己的逻辑出错。
var activeMutexName = singleInstanceMutexName

// singleInstanceAlreadyRunning 只读探测是否已有运行中的实例（不创建、不占位）。
// 用于在 AppModel 接力之前快速拦截重复双击，避免多跑一次 COM 激活。
func singleInstanceAlreadyRunning() bool {
	name, err := syscall.UTF16PtrFromString(activeMutexName)
	if err != nil {
		return false
	}
	const mutexSynchronize = 0x00100000
	h, _, _ := procOpenMutexW.Call(mutexSynchronize, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if h == 0 {
		return false
	}
	_ = syscall.CloseHandle(syscall.Handle(h))
	return true
}

// singleInstanceTaken 判定「是否已有另一个实例在跑」。
//
// 只做判定，**不产生任何用户可见副作用**（不弹框、不改 z 序）—— 这样它才能
// 被单测反复调用；用户可见的动作都在 notifyAlreadyRunning 里。
//
// 返回 true 表示已有实例（调用方应退出）；false 表示本进程取得了唯一身份。
//
// 失败策略是「宁可多开，也不能打不开」：互斥体创建失败（极端权限/资源问题）时
// 返回 false 让程序照常启动 —— 单实例是加固，不该变成新的启动失败点。
func singleInstanceTaken() bool {
	name, err := syscall.UTF16PtrFromString(activeMutexName)
	if err != nil {
		return false
	}
	h, _, lastErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if h == 0 {
		return false
	}
	// 已经存在同名互斥体时 CreateMutexW **仍然返回有效句柄**（我们只是多持一份引用），
	// 靠 LastError == ERROR_ALREADY_EXISTS 区分。
	if errno, ok := lastErr.(syscall.Errno); ok && errno == errorAlreadyExists {
		// 立刻释放自己这份引用，别影响正在运行的实例。
		_ = syscall.CloseHandle(syscall.Handle(h))
		return true
	}
	singleInstanceMutex = syscall.Handle(h)
	return false
}

// notifyAlreadyRunning 告知用户「已经有一个实例在跑了」。
//
// 优先把既有主窗口带到前台：窗口自己跳出来就是最清楚的反馈（Chrome 就是这么做的），
// 此时不再弹框，免得在人家窗口上盖一层毫无信息量的提示。
// 只有在**找不到**那个窗口时才弹说明框 —— 否则用户看到的是「双击了，什么都没发生」。
func notifyAlreadyRunning() {
	if focusRunningMainWindow() {
		return
	}
	messageBoxAlreadyRunning()
}

// focusRunningMainWindow 把已在运行的实例主窗口带到前台；成功返回 true。
func focusRunningMainWindow() bool {
	title, err := syscall.UTF16PtrFromString(mainWindowTitle)
	if err != nil {
		return false
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	runtime.KeepAlive(title)
	if hwnd == 0 {
		return false
	}
	// 防御：确认该窗口不属于本进程。本进程此刻还没创建任何窗口，
	// 万一撞上别的进程的同名窗口，也不该当自己人激活。
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	runtime.KeepAlive(&pid)
	self, _, _ := procGetCurrentProcessId.Call()
	if pid == 0 || uintptr(pid) == self {
		return false
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	}
	// 直接复用主窗口工具栏那套「提 z 序 + 取焦点」逻辑：
	// 只用 SetForegroundWindow 会受前台锁静默忽略（见 nativewindow_windows.go 的说明）。
	bringToTop(hwnd)
	return true
}

// messageBoxAlreadyRunning 在找不到既有窗口时弹出说明框。
func messageBoxAlreadyRunning() {
	const text = "qing 已经在运行，请切换到已经打开的窗口。\r\n" +
		"\r\n" +
		"本程序的抓包端口与管理端口都是固定的，同时只允许一个实例：\r\n" +
		"第二个实例退出时会清理系统代理，会把你正在用的那个实例的抓包一起弄断。"
	const caption = "qing"

	t, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	c, err := syscall.UTF16PtrFromString(caption)
	if err != nil {
		return
	}
	// hwnd=0：不挂在任何窗口上（此刻还没有窗口），MB_SETFOREGROUND 保证它不被埋掉。
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)),
		mbIconInformation|mbSetForeground)
	runtime.KeepAlive(t)
	runtime.KeepAlive(c)
}
