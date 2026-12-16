package winmgr

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestPackagePurity 工单 #7 硬约束的 import 约束断言：winmgr 是纯 Go 策略核心，
// 三条不变式对包目录下**全部** .go 文件（含测试文件）成立——
//
// 1. 不 import Wails（AC 原文：包不 import Wails，可加 import 约束断言）；
// 平台动作只经 Platform 接口由 #8 适配层实现。
// 2. 无平台后缀文件名（_windows/_darwin/…）：纯包不做平台分文件。
// 3. 无构建约束（//go:build / // +build）：纯包三端同构编译，无条件编译。
//
// 注意：本测试自身的断言模式字符串（如 "go:build"、"wails"）是字符串字面量，
// 不是 import 声明也不是注释，经 AST 判断不会误伤自身。
func TestPackagePurity(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件路径")
	}
	dir := filepath.Dir(thisFile)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取包目录失败: %v", err)
	}
	// goosSuffixes 覆盖常见 GOOS 分文件后缀（纯 Go 包一律禁止）。
	goosSuffixes := []string{
		"_windows", "_darwin", "_linux", "_js", "_android", "_ios",
		"_freebsd", "_openbsd", "_netbsd", "_unix", "_plan9", "_solaris", "_aix",
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		base := strings.TrimSuffix(name, ".go")
		for _, suf := range goosSuffixes {
			if strings.HasSuffix(base, suf) {
				t.Errorf("%s 带平台后缀文件名（纯 Go 包禁止平台分文件）", name)
			}
		}
		src, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("读取 %s 失败: %v", name, err)
		}
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("解析 %s 失败: %v", name, err)
		}
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if strings.Contains(strings.ToLower(path), "wails") {
				t.Errorf("%s import 了 %q（winmgr 禁止 import Wails——工单 #7 硬约束）", name, path)
			}
		}
		for _, cg := range f.Comments {
			for _, c := range cg.List {
				text := strings.TrimSpace(c.Text)
				if strings.HasPrefix(text, "//go:build") || strings.HasPrefix(text, "// +build") {
					t.Errorf("%s 含构建约束 %q（纯包三端同构，禁止条件编译）", name, text)
				}
			}
		}
	}
}
