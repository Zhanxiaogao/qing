//go:build darwin

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// 裸二进制判定：可执行路径不在 .app bundle 内（scripts/build-macos.sh 打包后是
// Qing.app/Contents/MacOS/<bin>；go run / 直接跑 dist 产物都是裸二进制）。
func TestIsBareBinary(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/Applications/Qing.app/Contents/MacOS/qing", false},
		{"/Applications/qing.app/Contents/MacOS/qing", false},            // 小写 .app 同样识别
		{"/Users/x/Foo.app/Contents/MacOS/Foo Helper (Renderer)", false}, // helper 进程也算 bundle 内
		{"dist/qing.app/Contents/MacOS/qing", false},                     // 相对路径里带 bundle 也可识别
		{"/tmp/qing/dist/qing", true},
		{"qing", true},
		{"", true},
		{"/Users/x/Downloads/Foo.app.backup/Contents/MacOS/Foo", true}, // ".app.backup" 不是 bundle
	}
	for _, c := range cases {
		if got := isBareBinary(c.path); got != c.want {
			t.Errorf("isBareBinary(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

// 提示文案必须给出数据目录的具体位置（AC：裸二进制运行有数据目录提示）。
func TestBareBinaryNotice(t *testing.T) {
	home := string(filepath.Separator) + "Users" + string(filepath.Separator) + "tester"
	notice := bareBinaryNotice(home)
	if notice == "" {
		t.Fatal("提示文案不应为空")
	}
	wantDir := filepath.Join(home, "Library", "Application Support", "qing")
	if !strings.Contains(notice, wantDir) {
		t.Errorf("提示应包含数据目录 %q: %s", wantDir, notice)
	}
	if !strings.Contains(notice, "裸二进制") {
		t.Errorf("提示应说明裸二进制状态: %s", notice)
	}
	// home 探测失败时也要有可读文案（不阻断运行）。
	if notice2 := bareBinaryNotice(""); notice2 == "" {
		t.Error("home 为空时提示文案不应为空")
	}
}
