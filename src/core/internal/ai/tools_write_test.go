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

func findWriteTool(t *testing.T, tools []Tool, name string) Tool {
	t.Helper()
	for _, tl := range tools {
		if tl.Name == name {
			return tl
		}
	}
	t.Fatalf("工具 %q 未注册", name)
	return Tool{}
}

func mustMarshalArgs(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	return b
}

func TestWriteToolsWithGuardBlocksDataDir(t *testing.T) {
	root := t.TempDir()
	workDir := filepath.Join(root, "workspace")
	dataDir := filepath.Join(root, "AppData", "Roaming", "qing")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workDir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "certs"), 0o755); err != nil {
		t.Fatalf("mkdir dataDir: %v", err)
	}
	existingCfg := filepath.Join(dataDir, "rewrite.json")
	if err := os.WriteFile(existingCfg, []byte(`{"enabled":true}`), 0o644); err != nil {
		t.Fatalf("seed rewrite.json: %v", err)
	}

	tools := WriteToolsWithGuard(workDir, []string{dataDir})
	wf := findWriteTool(t, tools, "write_file")
	ef := findWriteTool(t, tools, "edit_file")

	cases := []struct {
		name string
		path string
	}{
		{name: "数据目录已有文件", path: existingCfg},
		{name: "数据目录子目录文件", path: filepath.Join(dataDir, "certs", "config.json")},
		{name: "数据目录不存在的新子目录文件", path: filepath.Join(dataDir, "newsub", "deep", "rules.json")},
		{name: "相对路径跳出工作区进入数据目录", path: filepath.Join("..", "AppData", "Roaming", "qing", "rewrite.json")},
		{name: "数据目录自身", path: dataDir},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, struct {
			name string
			path string
		}{
			name: "Windows 大小写变体",
			path: strings.ToUpper(filepath.Join(dataDir, "SSLProxying.json")),
		})
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wArgs := mustMarshalArgs(t, map[string]any{"path": tc.path, "content": "hacked"})
			if _, err := wf.Run(context.Background(), wArgs); err == nil || !strings.Contains(err.Error(), "禁止直接修改 qing 运行时数据目录") {
				t.Fatalf("write_file.Run 应拦截 %q，实得 err=%v", tc.path, err)
			}
			if prev := wf.Preview(wArgs); !strings.Contains(prev, "禁止直接修改 qing 运行时数据目录") {
				t.Fatalf("write_file.Preview 应提示拦截 %q，实得 %q", tc.path, prev)
			}

			eArgs := mustMarshalArgs(t, map[string]any{"path": tc.path, "oldText": "true", "newText": "false"})
			if _, err := ef.Run(context.Background(), eArgs); err == nil || !strings.Contains(err.Error(), "禁止直接修改 qing 运行时数据目录") {
				t.Fatalf("edit_file.Run 应拦截 %q，实得 err=%v", tc.path, err)
			}
			if prev := ef.Preview(eArgs); !strings.Contains(prev, "禁止直接修改 qing 运行时数据目录") {
				t.Fatalf("edit_file.Preview 应提示拦截 %q，实得 %q", tc.path, prev)
			}
		})
	}

	// 验证拦截后未修改已有文件，也未创建不存在的子目录。
	raw, err := os.ReadFile(existingCfg)
	if err != nil || string(raw) != `{"enabled":true}` {
		t.Fatalf("被拦截文件不应被修改: %q %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "newsub")); !os.IsNotExist(err) {
		t.Fatalf("被拦截路径不应创建父目录: err=%v", err)
	}
}

func TestWriteToolsWithGuardBlocksSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	workDir := filepath.Join(root, "workspace")
	dataDir := filepath.Join(root, "qing-data")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workDir: %v", err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir dataDir: %v", err)
	}
	linkPath := filepath.Join(workDir, "data-link")
	if err := os.Symlink(dataDir, linkPath); err != nil {
		t.Skipf("当前环境不支持创建符号链接: %v", err)
	}

	tools := WriteToolsWithGuard(workDir, []string{dataDir})
	wf := findWriteTool(t, tools, "write_file")
	args := mustMarshalArgs(t, map[string]any{
		"path":    filepath.Join("data-link", "sub", "rewrite.json"),
		"content": "{}",
	})
	if _, err := wf.Run(context.Background(), args); err == nil || !strings.Contains(err.Error(), "禁止直接修改 qing 运行时数据目录") {
		t.Fatalf("通过符号链接写入数据目录应被拦截，实得 err=%v", err)
	}
}

func TestWriteToolsWithGuardAllowsWorkspaceAndSibling(t *testing.T) {
	root := t.TempDir()
	workDir := filepath.Join(root, "workspace")
	dataDir := filepath.Join(root, "qing")
	siblingDir := filepath.Join(root, "qing-fixtures")
	for _, d := range []string{workDir, dataDir, siblingDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}

	// 空字符串项应被忽略，不得误把当前工作目录当成拦截目录。
	tools := WriteToolsWithGuard(workDir, []string{"", "   ", dataDir})
	wf := findWriteTool(t, tools, "write_file")
	ef := findWriteTool(t, tools, "edit_file")

	// 工作区内同名 rewrite.json 正常放行。
	if _, err := wf.Run(context.Background(), mustMarshalArgs(t, map[string]any{
		"path":    "rewrite.json",
		"content": "v1\n",
	})); err != nil {
		t.Fatalf("工作区写文件应放行: %v", err)
	}
	if _, err := ef.Run(context.Background(), mustMarshalArgs(t, map[string]any{
		"path":    "rewrite.json",
		"oldText": "v1",
		"newText": "v2",
	})); err != nil {
		t.Fatalf("工作区编辑文件应放行: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(workDir, "rewrite.json"))
	if err != nil || string(got) != "v2\n" {
		t.Fatalf("工作区文件内容不对: %q %v", got, err)
	}

	// 同前缀兄弟目录（qing-fixtures）不得被误拦截。
	siblingFile := filepath.Join(siblingDir, "rewrite.json")
	if _, err := wf.Run(context.Background(), mustMarshalArgs(t, map[string]any{
		"path":    siblingFile,
		"content": "fixture\n",
	})); err != nil {
		t.Fatalf("同前缀兄弟目录不应被误拦: %v", err)
	}
}
