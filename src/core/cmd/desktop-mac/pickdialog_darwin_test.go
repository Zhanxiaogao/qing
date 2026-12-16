//go:build darwin

package main

import (
	"reflect"
	"strings"
	"testing"
)

// 这些用例只测 **osascript 脚本构造**（纯函数，不弹真对话框）：
// 真对话框的取消语义与 savefile hook 完全同链路（osascript 非 0 退出 = 取消），
// 钩子注册与 501 契约由 internal/uisrv/pickdir_test.go 覆盖。
// 这里覆盖：choose folder / choose file 动词、prompt、default location、多扩展名归一。

func TestBuildPickScript_FolderUsesChooseFolder(t *testing.T) {
	script := buildPickScript(true, "选择保存路径", "", nil)
	if !strings.Contains(script, "POSIX path of (choose folder") {
		t.Fatalf("选目录应使用 choose folder 动词: %s", script)
	}
	if !strings.Contains(script, `with prompt "选择保存路径"`) {
		t.Fatalf("应带 prompt: %s", script)
	}
	if strings.Contains(script, "of type") {
		t.Fatalf("选目录不应带扩展名过滤: %s", script)
	}
}

func TestBuildPickScript_FileUsesChooseFileWithExts(t *testing.T) {
	script := buildPickScript(false, "选择 CA 文件", "", []string{"pem", "crt", "cer"})
	if !strings.Contains(script, "POSIX path of (choose file") {
		t.Fatalf("选文件应使用 choose file 动词: %s", script)
	}
	if !strings.Contains(script, `of type {"pem", "crt", "cer"}`) {
		t.Fatalf("应把扩展名映射为 of type 列表: %s", script)
	}
	if strings.Contains(script, "default location") {
		t.Fatalf("无初始目录时不应带 default location: %s", script)
	}
}

func TestBuildPickScript_FileWithoutExtsOmitsTypeFilter(t *testing.T) {
	script := buildPickScript(false, "选择文件", "", nil)
	if strings.Contains(script, "of type") {
		t.Fatalf("扩展名为空 = 不过滤（所有文件）: %s", script)
	}
}

func TestBuildPickScript_DefaultLocationWhenDirGiven(t *testing.T) {
	script := buildPickScript(true, "选择目录", "/tmp/qing-certs", nil)
	if !strings.Contains(script, `default location (POSIX file "/tmp/qing-certs")`) {
		t.Fatalf("初始目录应映射为 default location (POSIX file …): %s", script)
	}
}

func TestBuildPickScript_TitleEscaped(t *testing.T) {
	script := buildPickScript(true, `选"择"目\录`, "", nil)
	if !strings.Contains(script, `with prompt "选\"择\"目\\录"`) {
		t.Fatalf("标题中的引号与反斜杠应被转义: %s", script)
	}
}

func TestNormalizePickExts(t *testing.T) {
	// uisrv 契约：小写、不含点；这里做防御性归一（去点、去空白、去重、保序）。
	got := normalizePickExts([]string{".PEM", " crt ", "", "crt", ".Cer"})
	want := []string{"pem", "crt", "cer"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizePickExts = %v, want %v", got, want)
	}
}

func TestNormalizePickExts_EmptyStaysEmpty(t *testing.T) {
	if got := normalizePickExts(nil); len(got) != 0 {
		t.Fatalf("nil 输入应返回空列表, got %v", got)
	}
}
