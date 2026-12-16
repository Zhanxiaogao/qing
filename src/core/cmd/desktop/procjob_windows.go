//go:build windows

package main

import (
	"fmt"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const appJobLimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK

var (
	appJobOnce   sync.Once
	appJobHandle windows.Handle
	appJobErr    error
)

// createKillOnCloseJob 创建一个匿名 Win32 Job Object，并配置：
//   - JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE：最后一个句柄关闭时（含进程崩溃/任务管理器强杀），
//     内核立即终止作业内全部子进程（包括 WebView2 全家桶及未退出的脚本/工具子进程）。
//   - JOB_OBJECT_LIMIT_BREAKAWAY_OK：允许外部独立进程（如 reveal_windows 调起的 explorer.exe）
//     通过 CREATE_BREAKAWAY_FROM_JOB 显式脱离，避免关掉 qing 时误杀用户打开的窗口。
func createKillOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("CreateJobObject: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = appJobLimitFlags
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return 0, fmt.Errorf("SetInformationJobObject: %w", err)
	}
	return job, nil
}

// installProcessJobGuard 在启动早期（webview.New 之前）把当前 qing 进程绑定到 Job Object。
//
// 生命周期约定：
//   - 句柄常驻进程整个生命周期，**绝不在正常退出流程中主动 CloseHandle**，
//     避免在 api.Shutdown() 清理系统代理前提前终止自身；
//   - 正常退出、崩溃或被 taskkill /F / 任务管理器强杀后，OS 内核自动回收最后一个句柄并
//     连带销毁整个 WebView2 进程树，保证零残留。
func installProcessJobGuard() error {
	appJobOnce.Do(func() {
		job, err := createKillOnCloseJob()
		if err != nil {
			appJobErr = err
			return
		}
		if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
			_ = windows.CloseHandle(job)
			appJobErr = fmt.Errorf("AssignProcessToJobObject: %w", err)
			return
		}
		appJobHandle = job
	})
	return appJobErr
}

// startDetachedCommand 启动希望独立于 qing 生命周期的外部程序（如 explorer.exe）。
// 优先带 CREATE_BREAKAWAY_FROM_JOB 脱离当前 Job；若上层宿主 Job（如受限沙箱/IDE 终端）
// 禁止脱离导致启动失败，则自动回退为普通 HideWindow 启动。
func startDetachedCommand(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB,
	}
	if err := c.Start(); err == nil {
		return nil
	}
	fallback := exec.Command(name, args...)
	fallback.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return fallback.Start()
}
