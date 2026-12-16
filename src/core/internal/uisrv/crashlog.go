// crashlog.go —— Go 运行时崩溃黑匣子（runtime/debug.SetCrashOutput）。
//
// 背景：桌面端以 -H windowsgui 编译，stderr 被系统丢弃；若发生未捕获 panic 或
// runtime fatal error，进程会静默终止，无从定位堆栈。启动时通过 SetCrashOutput
// 把崩溃输出重定向到 logs/crash.log（不阻塞、永不 panic）。
package uisrv

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
)

const crashLogRotateBytes int64 = 1 << 20 // 1 MiB

func crashLogPath() string {
	if p := strings.TrimSpace(os.Getenv("QING_CRASH_LOG")); p != "" {
		return p
	}
	if td := strings.TrimSpace(os.Getenv("QING_CONFIG_DIR")); td != "" {
		return filepath.Join(td, "logs", "crash.log")
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "qing", "logs", "crash.log")
	}
	return filepath.Join(os.TempDir(), "qing-crash.log")
}

// InitCrashLog 启用 Go 崩溃堆栈落盘，返回最终使用的日志文件路径（失败返回空串）。
func InitCrashLog() string {
	defer func() { _ = recover() }()
	p := crashLogPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		StartupLog("crash-guard", "ok", false, "err", err.Error())
		return ""
	}
	if st, err := os.Stat(p); err == nil && st.Size() > 0 {
		StartupLog("crash-prev", "size", st.Size(), "mtime", st.ModTime().Format("2006-01-02T15:04:05"))
		if st.Size() > crashLogRotateBytes {
			bak := p + ".1"
			_ = os.Remove(bak)
			_ = os.Rename(p, bak)
		}
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		StartupLog("crash-guard", "ok", false, "err", err.Error())
		return ""
	}
	defer f.Close() // SetCrashOutput 内部会复制文件描述符，这里可立即关闭原句柄
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		StartupLog("crash-guard", "ok", false, "err", err.Error())
		return ""
	}
	StartupLog("crash-guard", "ok", true)
	return p
}
