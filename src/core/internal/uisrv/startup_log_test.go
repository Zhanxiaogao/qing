package uisrv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// startupLogPath 的优先级：QING_STARTUP_LOG > QING_CONFIG_DIR > %APPDATA% > 临时目录。
//
// 为什么 QING_CONFIG_DIR 必须排在 %APPDATA% 之前：
// 隔离实例 / 单测都用 QING_CONFIG_DIR 指到临时目录，但此前 startupLogPath 只认
// QING_STARTUP_LOG，于是打点会写进**真实**的 %APPDATA%\qing\startup.log ——
// 污染用户的启动日志，也让「这次启动是哪个实例」的排查失去依据。
// 真实用户不设 QING_CONFIG_DIR ⇒ 行为零变化（本测试一并守住）。
func TestStartupLogPath_HonorsConfigDir(t *testing.T) {
	t.Setenv("QING_STARTUP_LOG", "")
	t.Setenv("APPDATA", `C:\不存在的盘符\用户配置`)
	t.Setenv("QING_CONFIG_DIR", `D:\tmp\qing-probe-cfg`)

	got := startupLogPath()
	want := filepath.Join(`D:\tmp\qing-probe-cfg`, "startup.log")
	if got != want {
		t.Fatalf("QING_CONFIG_DIR 应决定日志落点，实得 %q，期望 %q", got, want)
	}
	if strings.Contains(got, "用户配置") {
		t.Fatal("不该回落到 %APPDATA% —— 那会污染真实启动日志")
	}
}

// QING_STARTUP_LOG 优先级最高：显式指定时不该被 QING_CONFIG_DIR 覆盖。
func TestStartupLogPath_ExplicitEnvWins(t *testing.T) {
	t.Setenv("QING_STARTUP_LOG", `D:\explicit\my.log`)
	t.Setenv("QING_CONFIG_DIR", `D:\tmp\别的目录`)
	t.Setenv("APPDATA", `C:\whatever`)

	if got := startupLogPath(); got != `D:\explicit\my.log` {
		t.Fatalf("QING_STARTUP_LOG 应优先，实得 %q", got)
	}
}

// 两者都没设时才回落 %APPDATA%\qing\startup.log —— 守住真实用户的行为零变化。
func TestStartupLogPath_FallsBackToAppData(t *testing.T) {
	t.Setenv("QING_STARTUP_LOG", "")
	t.Setenv("QING_CONFIG_DIR", "")
	t.Setenv("APPDATA", `C:\Users\某人\AppData\Roaming`)

	got := startupLogPath()
	want := filepath.Join(`C:\Users\某人\AppData\Roaming`, "qing", "startup.log")
	if got != want {
		t.Fatalf("实得 %q，期望 %q", got, want)
	}
}

// APPDATA 也拿不到时退回临时目录，保证仍有落点、绝不 panic。
func TestStartupLogPath_TempFallback(t *testing.T) {
	t.Setenv("QING_STARTUP_LOG", "")
	t.Setenv("QING_CONFIG_DIR", "")
	t.Setenv("APPDATA", "")

	got := startupLogPath()
	if got == "" {
		t.Fatal("必须始终给出一个落点")
	}
	if !strings.HasPrefix(got, os.TempDir()) {
		t.Fatalf("应退回临时目录，实得 %q", got)
	}
}
