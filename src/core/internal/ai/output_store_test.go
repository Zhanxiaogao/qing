package ai

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageLinesBasics(t *testing.T) {
	content := "a\nb\nc\n"
	out := pageLines("f.txt", content, 0, 0)
	for _, want := range []string{"     1| a", "     2| b", "     3| c", "共 4 行（到文件末尾）"} {
		if !strings.Contains(out, want) {
			t.Fatalf("缺少 %q：\n%s", want, out)
		}
	}

	// 分页：从第 2 行读 1 行
	out2 := pageLines("f.txt", content, 2, 1)
	if !strings.Contains(out2, "     2| b") || strings.Contains(out2, "     3| c") {
		t.Fatalf("分页不对：\n%s", out2)
	}
	if !strings.Contains(out2, "继续用 offset=3") {
		t.Fatalf("缺少续读提示：\n%s", out2)
	}

	// offset 超范围
	if got := pageLines("f.txt", content, 999, 10); !strings.Contains(got, "超出范围") {
		t.Fatalf("超范围未提示: %q", got)
	}

	// 单行过长要截断
	long := strings.Repeat("x", readLineMaxRunes+500)
	out3 := pageLines("f.txt", long+"\n", 1, 10)
	if !strings.Contains(out3, "本行已截断") {
		t.Fatalf("长行未截断：\n%s", out3[:200])
	}

	// 大文件：单页不超过 readPageLines 行
	var b strings.Builder
	for i := 0; i < readPageLines+500; i++ {
		b.WriteString("line\n")
	}
	out4 := pageLines("big.txt", b.String(), 1, 0)
	if n := strings.Count(out4, "| "); n > readPageLines {
		t.Fatalf("单页行数超限: %d", n)
	}
	if !strings.Contains(out4, "继续用 offset=") {
		t.Fatalf("大文件应提示续读：\n%s", out4[len(out4)-120:])
	}
}

func TestOutputStoreShortenAndPrune(t *testing.T) {
	dir := t.TempDir()
	st := NewOutputStore(dir)

	// 未超限：原样返回，且不产生文件
	small := "hello"
	if got := st.Shorten("read_file", small, 100); got != small {
		t.Fatalf("未超限不应改动: %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("未超限不应落盘: %d 个文件", len(entries))
	}

	// 超限：落盘 + 摘要里带路径，且**完整内容可读回**
	big := strings.Repeat("Z", 5000)
	got := st.Shorten("shell", big, 500)
	if !strings.Contains(got, "完整内容") || !strings.Contains(got, "read_file") {
		t.Fatalf("摘要缺少指引：\n%s", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("应落盘 1 个文件: %v %d", err, len(entries))
	}
	p := filepath.Join(dir, entries[0].Name())
	data, err := os.ReadFile(p)
	if err != nil || string(data) != big {
		t.Fatalf("托管文件内容不完整: %v len=%d", err, len(data))
	}
	if !strings.Contains(entries[0].Name(), "shell") {
		t.Fatalf("文件名应含工具名: %s", entries[0].Name())
	}

	// 滚动清理：超过 outputKeepFiles 个就裁到上限
	for i := 0; i < outputKeepFiles+5; i++ {
		st.Shorten("read_file", strings.Repeat("y", 1000), 10)
	}
	entries, _ = os.ReadDir(dir)
	if len(entries) > outputKeepFiles {
		t.Fatalf("托管目录未裁剪: %d > %d", len(entries), outputKeepFiles)
	}
}

// 托管目录为空 ⇒ 退化为头尾截断，并**明确说明**（不静默丢数据）。
func TestOutputStoreNoDirDegrades(t *testing.T) {
	st := NewOutputStore("")
	got := st.Shorten("shell", strings.Repeat("q", 1000), 100)
	if len(got) >= 1000 {
		t.Fatal("应被截断")
	}
	if !strings.Contains(got, "托管文件写入失败") {
		t.Fatalf("降级原因未说明：\n%s", got)
	}
}
