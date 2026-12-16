package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWriteFileToolAndPreview(t *testing.T) {
	dir := t.TempDir()
	var wf Tool
	for _, tl := range WriteTools(dir) {
		if tl.Name == "write_file" {
			wf = tl
		}
	}
	if wf.Name == "" {
		t.Fatal("write_file 未注册")
	}
	if !wf.Mutating {
		t.Fatal("write_file 必须是 Mutating")
	}

	// 新建
	out, err := wf.Run(context.Background(), json.RawMessage(`{"path":"a/b.txt","content":"hello\n"}`))
	if err != nil {
		t.Fatalf("write_file: %v", err)
	}
	if !strings.Contains(out, "已写入") {
		t.Fatalf("返回不对: %q", out)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "a", "b.txt"))
	if string(got) != "hello\n" {
		t.Fatalf("内容不对: %q", got)
	}

	// 覆盖 + 预览应含新增行与删除行
	prev := wf.Preview(json.RawMessage(`{"path":"a/b.txt","content":"hello\nworld\n"}`))
	if !strings.Contains(prev, "+world") {
		t.Fatalf("预览缺少新增行: %q", prev)
	}
	if !strings.Contains(prev, "覆盖") {
		t.Fatalf("预览缺少新建/覆盖标注: %q", prev)
	}

	// Paths 用于越界判定
	paths := wf.Paths(json.RawMessage(`{"path":"a/b.txt"}`))
	if len(paths) != 1 || !strings.HasSuffix(paths[0], "a/b.txt") {
		t.Fatalf("Paths 不对: %v", paths)
	}
}

func TestEditFileUniquenessAndReplaceAll(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.txt")
	_ = os.WriteFile(p, []byte("aaa\nbbb\naaa\n"), 0o644)

	var ef Tool
	for _, tl := range WriteTools(dir) {
		if tl.Name == "edit_file" {
			ef = tl
		}
	}
	// 不唯一且未 replaceAll → 报错
	if _, err := ef.Run(context.Background(), json.RawMessage(`{"path":"x.txt","oldText":"aaa","newText":"z"}`)); err == nil {
		t.Fatal("不唯一时应报错")
	}
	// replaceAll → 全替换
	if _, err := ef.Run(context.Background(), json.RawMessage(`{"path":"x.txt","oldText":"aaa","newText":"z","replaceAll":true}`)); err != nil {
		t.Fatalf("replaceAll: %v", err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "z\nbbb\nz\n" {
		t.Fatalf("内容不对: %q", got)
	}
	// 找不到 oldText → 报错
	if _, err := ef.Run(context.Background(), json.RawMessage(`{"path":"x.txt","oldText":"nope","newText":"z"}`)); err == nil {
		t.Fatal("找不到 oldText 应报错")
	}
}

func TestCompactDiff(t *testing.T) {
	d := compactDiff("a\nb\nc\n", "a\nX\nc\n", 10)
	if !strings.Contains(d, "-b") || !strings.Contains(d, "+X") {
		t.Fatalf("diff 不对:\n%s", d)
	}
	if !strings.Contains(d, "第 2 行起") {
		t.Fatalf("缺少位置信息:\n%s", d)
	}
	if got := compactDiff("same", "same", 10); !strings.Contains(got, "无变化") {
		t.Fatalf("相同内容应报无变化: %q", got)
	}
}

func TestShellTool(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("仅 Windows")
	}
	dir := t.TempDir()
	sh := ShellTools(dir)[0]
	if !sh.Mutating {
		t.Fatal("shell 必须是 Mutating")
	}
	out, err := sh.Run(context.Background(), json.RawMessage(`{"command":"echo hi-ai"}`))
	if err != nil {
		t.Fatalf("shell: %v", err)
	}
	if !strings.Contains(out, "退出码 0") || !strings.Contains(out, "hi-ai") {
		t.Fatalf("输出不对: %q", out)
	}
	// 非零退出码也要把输出拿回来
	out2, err := sh.Run(context.Background(), json.RawMessage(`{"command":"exit /b 3"}`))
	if err != nil {
		t.Fatalf("shell2: %v", err)
	}
	if !strings.Contains(out2, "退出码 3") {
		t.Fatalf("退出码未透出: %q", out2)
	}
	// Preview 应显示命令原文
	if p := sh.Preview(json.RawMessage(`{"command":"dir"}`)); !strings.Contains(p, "$ dir") {
		t.Fatalf("预览不对: %q", p)
	}
}

func TestWebHelpers(t *testing.T) {
	if got := unwrapDDG("//duckduckgo.com/l/?uddg=https%3A%2F%2Fa.com%2Fx&rut=1"); got != "https://a.com/x" {
		t.Fatalf("unwrapDDG = %q", got)
	}
	if got := unwrapDDG("https://b.com/y"); got != "https://b.com/y" {
		t.Fatalf("unwrapDDG#2 = %q", got)
	}
	html := `<div><a rel="nofollow" class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fa.com%2Fx">A <b>Title</b></a>
	<a class="result__snippet">Snippet <em>here</em></a>
	<a rel="nofollow" class="result__a" href="https://b.com/y">B Title</a>
	<a class="result__snippet">Snippet two</a></div>`
	hits := parseDDG(html, 10)
	if len(hits) != 2 {
		t.Fatalf("解析到 %d 条: %+v", len(hits), hits)
	}
	if hits[0].link != "https://a.com/x" || hits[0].title != "A Title" {
		t.Fatalf("第 1 条不对: %+v", hits[0])
	}
	if !strings.Contains(hits[0].snippet, "Snippet here") {
		t.Fatalf("摘要不对: %+v", hits[0])
	}
	// 限额生效
	if len(parseDDG(html, 1)) != 1 {
		t.Fatal("limit 未生效")
	}
	txt := htmlToText("<html><head><style>x{}</style></head><body><script>bad()</script><p>Hi&amp;bye</p></body></html>")
	if strings.Contains(txt, "bad()") || strings.Contains(txt, "x{}") {
		t.Fatalf("脚本/样式未剔除: %q", txt)
	}
	if !strings.Contains(txt, "Hi&bye") {
		t.Fatalf("实体未还原: %q", txt)
	}
}

func TestP2ToolsRegistered(t *testing.T) {
	reg := NewRegistry()
	for _, tl := range WriteTools("") {
		reg.Add(tl)
	}
	for _, tl := range ShellTools("") {
		reg.Add(tl)
	}
	for _, tl := range WebTools("", "", "") {
		reg.Add(tl)
	}
	for _, n := range []string{"write_file", "edit_file", "shell", "web_fetch", "web_search"} {
		tl, ok := reg.Get(n)
		if !ok {
			t.Fatalf("缺工具 %s", n)
		}
		wantMutating := n == "write_file" || n == "edit_file" || n == "shell"
		if tl.Mutating != wantMutating {
			t.Fatalf("%s Mutating = %v，want %v", n, tl.Mutating, wantMutating)
		}
	}
}
