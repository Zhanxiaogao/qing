//go:build windows

package uisrv

import (
	"os"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	imageFileMachineI386  = 0x014c
	imageFileMachineAMD64 = 0x8664
	imageFileMachineARM64 = 0xaa64
)

// detectHostArch 探测 Windows 宿主真实架构，识别 WoW64 / ARM64 仿真转译场景。
func detectHostArch() (hostArch string, translated bool) {
	if arch, ok := detectWindowsNativeMachine(); ok {
		return arch, arch != runtime.GOARCH
	}
	for _, key := range []string{"PROCESSOR_ARCHITEW6432", "PROCESSOR_ARCHITECTURE"} {
		if arch := normalizeWinEnvArch(os.Getenv(key)); arch != "" {
			return arch, arch != runtime.GOARCH
		}
	}
	return runtime.GOARCH, false
}

func detectWindowsNativeMachine() (string, bool) {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	proc := k32.NewProc("IsWow64Process2")
	if err := proc.Find(); err != nil {
		return "", false
	}
	handle, err := syscall.GetCurrentProcess()
	if err != nil {
		return "", false
	}
	var processMachine uint16
	var nativeMachine uint16
	r1, _, _ := proc.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&processMachine)),
		uintptr(unsafe.Pointer(&nativeMachine)),
	)
	if r1 == 0 {
		return "", false
	}
	switch nativeMachine {
	case imageFileMachineAMD64:
		return "amd64", true
	case imageFileMachineARM64:
		return "arm64", true
	case imageFileMachineI386:
		return "386", true
	default:
		return "", false
	}
}

func normalizeWinEnvArch(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "AMD64", "X64", "X86_64":
		return "amd64"
	case "ARM64", "AARCH64":
		return "arm64"
	case "X86", "I386", "386":
		return "386"
	default:
		return ""
	}
}
