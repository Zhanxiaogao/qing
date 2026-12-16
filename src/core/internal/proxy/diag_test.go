package proxy

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// 诊断日志必须默认关闭：不设 QING_DIAG_LOG 时不产生任何文件、不改变任何行为。
func TestDiagDisabledByDefault(t *testing.T) {
	diagResetForTest()
	// 必须归还文件句柄，否则 Windows 下 TempDir 清理会因文件被占用而 FAIL
	defer diagResetForTest()
	t.Setenv("QING_DIAG_LOG", "")

	diagLog("CONNECT", "host=%s", "example.com:443")

	if got := diagPath(); got != "" {
		t.Fatalf("未开启诊断时 diagPath 应为空，得到 %q", got)
	}
	// 未开启时不该创建任何文件
	entries, err := os.ReadDir(t.TempDir())
	if err != nil {
		t.Fatalf("读临时目录失败: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("未开启诊断时不应产生文件，得到 %d 个", len(entries))
	}
}

// 开启后必须按「时间戳 TAG 正文」格式落盘，且自动创建父目录。
func TestDiagWritesLineWhenEnabled(t *testing.T) {
	diagResetForTest()
	defer diagResetForTest()
	dir := filepath.Join(t.TempDir(), "diag", "sub")
	logPath := filepath.Join(dir, "connect.log")
	t.Setenv("QING_DIAG_LOG", logPath)

	diagLog("BRANCH-3", "leaffail->return host=%s sni=%q err=%v",
		"oss.example.com:443", "oss.example.com", os.ErrInvalid)

	if got := diagPath(); got != logPath {
		t.Fatalf("diagPath 应为 %q，得到 %q", logPath, got)
	}
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读日志失败（父目录应已自动创建）: %v", err)
	}
	line := string(raw)

	if !strings.Contains(line, "BRANCH-3") {
		t.Errorf("日志缺少 TAG: %q", line)
	}
	if !strings.Contains(line, "leaffail->return") || !strings.Contains(line, "oss.example.com:443") {
		t.Errorf("日志缺少正文: %q", line)
	}
	if !strings.Contains(line, os.ErrInvalid.Error()) {
		t.Errorf("日志缺少 err: %q", line)
	}
	// 形如 2006-01-02T15:04:05.000 BRANCH-3 ...
	if len(line) < 20 || line[4] != '-' || line[7] != '-' || line[10] != 'T' {
		t.Errorf("首行缺少 ISO 时间戳前缀: %q", line)
	}
}

// 多次调用必须是追加而非覆盖，且并发写不能 panic / 交错截断。
func TestDiagAppendsAndIsConcurrencySafe(t *testing.T) {
	diagResetForTest()
	defer diagResetForTest()
	logPath := filepath.Join(t.TempDir(), "connect.log")
	t.Setenv("QING_DIAG_LOG", logPath)

	const n = 50
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			diagLog("CONNECT", "host=oss.example.com:%d", 443+i)
		}(i)
	}
	wg.Wait()

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读日志失败: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) != n {
		t.Fatalf("应有 %d 行，得到 %d 行", n, len(lines))
	}
	for i, ln := range lines {
		// 每行必须完整：TAG + 正文都在同一物理行
		if !strings.HasPrefix(ln, "20") || !strings.Contains(ln, "CONNECT host=oss.example.com:") {
			t.Fatalf("第 %d 行被写坏: %q", i, ln)
		}
	}
}

// dirOf 支持正反斜杠，且裸文件名返回空串（不 mkdir 当前目录）。
func TestDirOf(t *testing.T) {
	cases := map[string]string{
		`C:\Temp\qing-verify\diag\connect.log`: `C:\Temp\qing-verify\diag`,
		"/tmp/qing/diag/connect.log":           "/tmp/qing/diag",
		"connect.log":                          "",
	}
	for in, want := range cases {
		if got := dirOf(in); got != want {
			t.Errorf("dirOf(%q) = %q, want %q", in, got, want)
		}
	}
}
