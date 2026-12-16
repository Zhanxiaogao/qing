//go:build windows

package main

import (
	"os/exec"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestCreateKillOnCloseJobTerminatesChildOnClose(t *testing.T) {
	job, err := createKillOnCloseJob()
	if err != nil {
		t.Fatalf("createKillOnCloseJob failed: %v", err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = windows.CloseHandle(job)
		}
	}()

	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	var retLen uint32
	if err := windows.QueryInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
		&retLen,
	); err != nil {
		t.Fatalf("QueryInformationJobObject failed: %v", err)
	}
	got := info.BasicLimitInformation.LimitFlags
	if got&appJobLimitFlags != appJobLimitFlags {
		t.Fatalf("LimitFlags = 0x%x, want bits 0x%x", got, appJobLimitFlags)
	}

	// 启动一个会持续存活约 30s 的子进程，挂入该测试 Job（不绑定测试进程本身）。
	cmd := exec.Command("ping.exe", "-n", "30", "127.0.0.1")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child ping failed: %v", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}()

	procHandle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false,
		uint32(cmd.Process.Pid),
	)
	if err != nil {
		t.Fatalf("OpenProcess failed: %v", err)
	}
	defer windows.CloseHandle(procHandle)

	if err := windows.AssignProcessToJobObject(job, procHandle); err != nil {
		t.Fatalf("AssignProcessToJobObject failed: %v", err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	// 关闭最后一个 Job 句柄：内核应立即连带终止子进程。
	if err := windows.CloseHandle(job); err != nil {
		t.Fatalf("CloseHandle(job) failed: %v", err)
	}
	closed = true

	select {
	case <-waitCh:
		// 子进程已被内核级连带终止
	case <-time.After(3 * time.Second):
		t.Fatal("child process did not terminate after closing KILL_ON_JOB_CLOSE handle")
	}
}

func TestStartDetachedCommand(t *testing.T) {
	if err := startDetachedCommand("cmd.exe", "/c", "exit", "0"); err != nil {
		t.Fatalf("startDetachedCommand failed: %v", err)
	}
}
