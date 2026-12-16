//go:build windows

package uisrv

// Windows 平台：执行外部命令（keytool）时不弹黑窗。

import (
	"fmt"
	"os/exec"
	"syscall"
)

func init() {
	applyHideWindow = func(cmd *exec.Cmd) {
		if cmd == nil {
			return
		}
		// CREATE_NO_WINDOW = 0x08000000
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	}
	openExternalURL = func(rawURL string) error {
		cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", rawURL)
		applyHideWindow(cmd)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("无法打开浏览器：%w", err)
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
}
