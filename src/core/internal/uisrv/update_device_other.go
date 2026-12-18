//go:build !windows && !darwin

package uisrv

import "runtime"

// detectHostArch 在非 Windows/macOS 平台默认沿用当前二进制编译架构。
func detectHostArch() (hostArch string, translated bool) {
	return runtime.GOARCH, false
}
