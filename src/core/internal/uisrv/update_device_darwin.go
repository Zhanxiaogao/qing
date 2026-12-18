//go:build darwin

package uisrv

import (
	"runtime"
	"syscall"
)

// detectHostArch 探测 macOS 宿主真实架构，识别 Apple Silicon 下的 Rosetta 2 转译。
func detectHostArch() (hostArch string, translated bool) {
	if runtime.GOARCH == "amd64" {
		if v, err := syscall.SysctlUint32("sysctl.proc_translated"); err == nil && v == 1 {
			return "arm64", true
		}
	}
	return runtime.GOARCH, false
}
