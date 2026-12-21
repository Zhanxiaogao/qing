//go:build !windows

package uisrv

// 非 Windows 平台：没有「黑窗」问题，保持空实现。

import (
	"fmt"
	"os/exec"
	"runtime"

	"qing/core/internal/i18n"
)

func init() {
	applyHideWindow = func(cmd *exec.Cmd) {}
	openExternalURL = func(rawURL string) error {
		bin := "xdg-open"
		if runtime.GOOS == "darwin" {
			bin = "open"
		}
		cmd := exec.Command(bin, rawURL)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreErrOpenBrowserFail, "err", err))
		}
		go func() { _ = cmd.Wait() }()
		return nil
	}
}
