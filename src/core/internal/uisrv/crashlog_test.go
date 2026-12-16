package uisrv

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

func TestInitCrashLog_PathAndRotate(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "logs", "crash.log")
	startupLog := filepath.Join(dir, "startup.log")
	t.Setenv("QING_CRASH_LOG", logPath)
	t.Setenv("QING_STARTUP_LOG", startupLog)

	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	// 写入超过 1 MiB 的旧日志，验证轮转与 crash-prev 打点
	big := make([]byte, crashLogRotateBytes+128)
	for i := range big {
		big[i] = 'x'
	}
	if err := os.WriteFile(logPath, big, 0o644); err != nil {
		t.Fatal(err)
	}

	got := InitCrashLog()
	if got != logPath {
		t.Fatalf("InitCrashLog() = %q, want %q", got, logPath)
	}
	// 释放 Go runtime 持有的崩溃输出句柄，避免 Windows 上 TempDir 清理报文件被占用
	t.Cleanup(func() { _ = debug.SetCrashOutput(nil, debug.CrashOptions{}) })

	if _, err := os.Stat(logPath + ".1"); err != nil {
		t.Fatalf("超过 1MiB 的旧 crash.log 应轮转到 .1: %v", err)
	}
	rawStartup, err := os.ReadFile(startupLog)
	if err != nil {
		t.Fatal(err)
	}
	s := string(rawStartup)
	if !strings.Contains(s, "crash-prev") || !strings.Contains(s, "crash-guard ok=true") {
		t.Fatalf("startup.log 缺少预期记录: %s", s)
	}
}

func TestInitCrashLog_SubprocessPanicDump(t *testing.T) {
	if os.Getenv("QING_CRASH_SUBPROC") == "1" {
		if p := InitCrashLog(); p == "" {
			os.Exit(9)
		}
		panic("boom-crash-test")
	}

	dir := t.TempDir()
	logPath := filepath.Join(dir, "logs", "crash.log")
	startupLog := filepath.Join(dir, "startup.log")

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestInitCrashLog_SubprocessPanicDump$")
	cmd.Env = append(os.Environ(),
		"QING_CRASH_SUBPROC=1",
		"QING_CRASH_LOG="+logPath,
		"QING_STARTUP_LOG="+startupLog,
	)
	_ = cmd.Run()

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("子进程崩溃后未生成 crash.log: %v", err)
	}
	txt := string(data)
	if !strings.Contains(txt, "boom-crash-test") || !strings.Contains(txt, "TestInitCrashLog_SubprocessPanicDump") {
		t.Fatalf("crash.log 内容缺少预期 panic 堆栈:\n%s", txt)
	}
}
