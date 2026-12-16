package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFsToolsReadListSearch(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hello world\nsecond line"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "b.txt"), []byte("HELLO again"), 0o644); err != nil {
		t.Fatal(err)
	}

	tools := map[string]Tool{}
	for _, tl := range FsTools(dir) {
		tools[tl.Name] = tl
	}
	if len(tools) != 3 {
		t.Fatalf("应有 3 个文件工具，得到 %d", len(tools))
	}

	// read_file
	out, err := tools["read_file"].Run(context.Background(), json.RawMessage(`{"path":"a.txt"}`))
	if err != nil || !strings.Contains(out, "hello world") {
		t.Fatalf("read_file: %q %v", out, err)
	}

	// read_file 绝对路径
	out, err = tools["read_file"].Run(context.Background(), json.RawMessage(`{"path":`+jsonString(filepath.Join(dir, "a.txt"))+`}`))
	if err != nil || !strings.Contains(out, "second line") {
		t.Fatalf("read_file abs: %q %v", out, err)
	}

	// list_dir
	out, err = tools["list_dir"].Run(context.Background(), json.RawMessage(`{}`))
	if err != nil || !strings.Contains(out, "a.txt") || !strings.Contains(out, "[dir]  sub") {
		t.Fatalf("list_dir: %q %v", out, err)
	}

	// search_files（大小写不敏感）
	out, err = tools["search_files"].Run(context.Background(), json.RawMessage(`{"query":"hello"}`))
	if err != nil || !strings.Contains(out, "a.txt") || !strings.Contains(out, "b.txt") {
		t.Fatalf("search_files: %q %v", out, err)
	}

	// 未命中
	out, err = tools["search_files"].Run(context.Background(), json.RawMessage(`{"query":"zzz-nope"}`))
	if err != nil || !strings.Contains(out, "无匹配") {
		t.Fatalf("search_files miss: %q %v", out, err)
	}

	// 空 query 应报错
	if _, err := tools["search_files"].Run(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("空 query 应报错")
	}

	// 只读工具不得标记为 Mutating
	for _, tl := range FsTools(dir) {
		if tl.Mutating {
			t.Fatalf("%s 不应是 Mutating", tl.Name)
		}
	}
}

func TestFormatSessionsTruncationAndOrder(t *testing.T) {
	body := strings.Repeat("A", 300)
	v := SessionView{
		Method: "POST", URL: "https://api.example.com/login", StatusCode: 200, StatusText: "OK",
		Protocol: "h2", ReqSize: 1234, RespSize: 5678, DurationMs: 42, StartTime: "12:00:00",
		ReqHeaders:  []HeaderKV{{Name: "Host", Value: "api.example.com"}, {Name: "X-Custom", Value: "z"}},
		RespHeaders: []HeaderKV{{Name: "Content-Type", Value: "application/json"}},
		ReqBody:     body,
	}
	out := FormatSessions([]SessionView{v}, 100)
	if !strings.Contains(out, "POST https://api.example.com/login") {
		t.Fatalf("方法/URL 缺失: %s", out)
	}
	if !strings.Contains(out, "200 OK") || !strings.Contains(out, "h2") {
		t.Fatalf("状态/协议缺失: %s", out)
	}
	if !strings.Contains(out, "Host: api.example.com") {
		t.Fatalf("关键头缺失: %s", out)
	}
	if !strings.Contains(out, truncMark) {
		t.Fatalf("应标注截断: %s", out)
	}
	if strings.Count(out, "A") > 200 {
		t.Fatalf("正文未被截断")
	}
	// 不截断时原文完整。
	out2 := FormatSessions([]SessionView{v}, 0)
	if !strings.Contains(out2, body) {
		t.Fatal("limit=0 时不应截断")
	}
}

// TestRunnerAlwaysAllowedKeyByScope 「始终允许」的键含目标，换目标要重新问。
func TestRunnerAlwaysAllowedKeyByScope(t *testing.T) {
	r := NewRunner(nil, NewRegistry())
	r.always["danger|a"] = true
	if !r.alwaysAllowed("danger|a") {
		t.Fatal("同工具同目标应记住")
	}
	if r.alwaysAllowed("danger|b") {
		t.Fatal("不同目标不应被记住")
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
