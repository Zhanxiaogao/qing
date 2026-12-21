//go:build windows

package main

import (
	"fmt"
	"log"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"qing/core/internal/i18n"
	"qing/core/internal/uisrv"
)

const mbIconError = 0x00000010

// showFatalError 在无控制台的 windowsgui 模式下弹窗告知启动致命错误并退出进程。
func showFatalError(msg string, err error) {
	text := fmt.Sprintf("%s：%v", msg, err)
	uisrv.StartupLog("boot-fatal", "msg", msg, "err", err.Error())
	log.Print(text)
	t, terr := syscall.UTF16PtrFromString(text)
	c, cerr := syscall.UTF16PtrFromString(shellT(i18n.KeyShellErrFatalTitle))
	if terr == nil && cerr == nil {
		procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)),
			mbIconError|mbSetForeground)
		runtime.KeepAlive(t)
		runtime.KeepAlive(c)
	}
	os.Exit(1)
}
