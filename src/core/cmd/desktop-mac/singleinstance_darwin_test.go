//go:build darwin

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 单实例聚焦的可测接缝：锁文件 PID 写/读 round-trip 与聚焦脚本串构造。
// 不弹真聚焦（System Events set frontmost 会抢用户焦点），真实 osascript
// 调用的失败路径全部降级为日志，不影响「第二实例退出」语义。

func TestLockPIDRoundTrip(t *testing.T) {
	// 首实例：O_CREATE|O_RDWR 打开 + 写 PID
	path := filepath.Join(t.TempDir(), "qing.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatalf("打开锁文件失败: %v", err)
	}
	if err := writeLockPID(f, 12345); err != nil {
		t.Fatalf("writeLockPID: %v", err)
	}
	_ = f.Close()

	// 第二实例：只读重新打开（flock 是建议锁，不影响读），读出首实例 PID
	f2, err := os.Open(path)
	if err != nil {
		t.Fatalf("只读打开锁文件失败: %v", err)
	}
	defer func() { _ = f2.Close() }()
	if got := readLockPID(f2); got != 12345 {
		t.Fatalf("readLockPID = %d, want 12345", got)
	}
}

func TestWriteLockPID_OverwritesStaleContent(t *testing.T) {
	// 上一轮运行残留的旧 PID 必须被覆盖，否则第二实例会聚焦一个已死进程号。
	path := filepath.Join(t.TempDir(), "qing.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatalf("打开锁文件失败: %v", err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString("111"); err != nil {
		t.Fatalf("预置旧内容失败: %v", err)
	}
	if err := writeLockPID(f, 222); err != nil {
		t.Fatalf("writeLockPID: %v", err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatalf("Seek: %v", err)
	}
	if got := readLockPID(f); got != 222 {
		t.Fatalf("旧内容应被覆盖, got %d, want 222", got)
	}
}

func TestReadLockPID_BadInputReturnsZero(t *testing.T) {
	// 空文件 / 手工改坏 / 越界数字 → 0 = 不聚焦（fail-open，与单实例语义一致）。
	for _, in := range []string{"", "   ", "abc", "0", "-5", "99999999999999999999"} {
		if got := readLockPID(strings.NewReader(in)); got != 0 {
			t.Fatalf("readLockPID(%q) = %d, want 0", in, got)
		}
	}
}

func TestFocusScript_UsesSystemEventsByUnixID(t *testing.T) {
	// 必须走 System Events 的 unix id 定位：`open -a` / 按 app id activate
	// 对裸二进制首实例无效（工单 #2 的坑），所以这里对脚本串做精确断言。
	want := `tell application "System Events" to set frontmost of (first process whose unix id is 4242) to true`
	if got := focusScript(4242); got != want {
		t.Fatalf("focusScript =\n%s\nwant\n%s", got, want)
	}
}
