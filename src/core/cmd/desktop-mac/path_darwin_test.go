//go:build darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBuildMacPATH_FinderMinimalPATH(t *testing.T) {
	got := buildMacPATH(
		"/usr/bin:/bin:/usr/sbin:/sbin",
		"/Users/tester",
		"",
		"",
		[]string{"/Library/Apple/usr/bin", "/opt/homebrew/bin"},
	)
	parts := strings.Split(got, string(os.PathListSeparator))

	wantPrefix := []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}
	if len(parts) < len(wantPrefix) || !reflect.DeepEqual(parts[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("系统目录必须保留在最前: got=%v, wantPrefix=%v", parts, wantPrefix)
	}

	wantTail := []string{
		"/opt/homebrew/bin",
		"/opt/homebrew/sbin",
		"/usr/local/bin",
		"/usr/local/sbin",
		"/Users/tester/Library/Android/sdk/platform-tools",
		"/Users/tester/.local/bin",
		"/Library/Apple/usr/bin",
	}
	if !reflect.DeepEqual(parts[len(wantPrefix):], wantTail) {
		t.Fatalf("补齐顺序不符: got=%v, want=%v", parts[len(wantPrefix):], wantTail)
	}

	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		if _, dup := seen[p]; dup {
			t.Fatalf("存在重复目录 %q: %v", p, parts)
		}
		seen[p] = struct{}{}
	}
}

func TestBuildMacPATH_PreservesTerminalOrderAndDedupes(t *testing.T) {
	got := buildMacPATH(
		"/opt/homebrew/bin/::/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin:",
		"/Users/tester",
		"",
		"",
		nil,
	)
	parts := strings.Split(got, string(os.PathListSeparator))

	if len(parts) == 0 || parts[0] != "/opt/homebrew/bin" {
		t.Fatalf("终端原有顺序应保持在首位: got=%v", parts)
	}
	count := 0
	for _, p := range parts {
		if p == "" {
			t.Fatalf("不应包含空段: got=%v", parts)
		}
		if p == "/opt/homebrew/bin" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("/opt/homebrew/bin 应去重只出现一次: count=%d, parts=%v", count, parts)
	}
}

func TestBuildMacPATH_EmptyCurrentPATH(t *testing.T) {
	got := buildMacPATH("", "/Users/tester", "", "", nil)
	parts := strings.Split(got, string(os.PathListSeparator))

	wantPrefix := []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin", "/opt/homebrew/bin"}
	if len(parts) < len(wantPrefix) || !reflect.DeepEqual(parts[:len(wantPrefix)], wantPrefix) {
		t.Fatalf("空 PATH 时系统基线目录必须排在 Homebrew 之前: got=%v", parts)
	}
}

func TestBuildMacPATH_AndroidEnvVarsAndEmptyHome(t *testing.T) {
	got := buildMacPATH(
		"/usr/bin:/bin:/usr/sbin:/sbin",
		"",
		"/custom/android-home",
		"/custom/android-sdk-root",
		nil,
	)
	parts := strings.Split(got, string(os.PathListSeparator))

	has := func(target string) bool {
		for _, p := range parts {
			if p == target {
				return true
			}
		}
		return false
	}
	if !has("/custom/android-home/platform-tools") {
		t.Errorf("缺少 ANDROID_HOME/platform-tools: %v", parts)
	}
	if !has("/custom/android-sdk-root/platform-tools") {
		t.Errorf("缺少 ANDROID_SDK_ROOT/platform-tools: %v", parts)
	}
	for _, p := range parts {
		if !filepath.IsAbs(p) {
			t.Errorf("home 为空时不应出现相对路径 %q: %v", p, parts)
		}
	}
}

func TestBuildMacPATH_Idempotent(t *testing.T) {
	first := buildMacPATH(
		"/usr/bin:/bin:/usr/sbin:/sbin",
		"/Users/tester",
		"/custom/sdk",
		"",
		[]string{"/Library/Apple/usr/bin"},
	)
	second := buildMacPATH(
		first,
		"/Users/tester",
		"/custom/sdk",
		"",
		[]string{"/Library/Apple/usr/bin"},
	)
	if first != second {
		t.Fatalf("buildMacPATH 应幂等:\nfirst : %s\nsecond: %s", first, second)
	}
}

func TestReadPathsD(t *testing.T) {
	if got := readPathsD(filepath.Join(t.TempDir(), "missing")); len(got) != 0 {
		t.Fatalf("不存在目录应返回空切片: got=%v", got)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "20-second"), []byte("/opt/second/bin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	firstContent := "# comment\n\n  /opt/first/bin  \nrel/bin\n/opt/first/sbin\n"
	if err := os.WriteFile(filepath.Join(dir, "10-first"), []byte(firstContent), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "30-subdir"), 0o700); err != nil {
		t.Fatal(err)
	}

	got := readPathsD(dir)
	want := []string{"/opt/first/bin", "/opt/first/sbin", "/opt/second/bin"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("readPathsD = %v, want %v", got, want)
	}
}

func TestEnsureMacPATH_ExecLookPath(t *testing.T) {
	fakeSDK := t.TempDir()
	platformTools := filepath.Join(fakeSDK, "platform-tools")
	if err := os.MkdirAll(platformTools, 0o755); err != nil {
		t.Fatal(err)
	}
	const fakeBinName = "qing-fake-adb-tool"
	fakeBinPath := filepath.Join(platformTools, fakeBinName)
	if err := os.WriteFile(fakeBinPath, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
	t.Setenv("ANDROID_HOME", fakeSDK)
	t.Setenv("ANDROID_SDK_ROOT", "")

	if _, err := exec.LookPath(fakeBinName); err == nil {
		t.Fatalf("补齐前最小 PATH 不应找到 %s", fakeBinName)
	}

	ensureMacPATH()

	resolved, err := exec.LookPath(fakeBinName)
	if err != nil {
		t.Fatalf("ensureMacPATH 后应能找到 %s: %v", fakeBinName, err)
	}
	if resolved != fakeBinPath {
		t.Fatalf("LookPath(%q) = %q, want %q", fakeBinName, resolved, fakeBinPath)
	}

	shPath, err := exec.LookPath("sh")
	if err != nil || shPath != "/bin/sh" {
		t.Fatalf("系统工具 sh 解析被破坏: path=%q, err=%v", shPath, err)
	}

	updatedPath := os.Getenv("PATH")
	if !strings.HasPrefix(updatedPath, "/usr/bin:/bin:/usr/sbin:/sbin:") {
		t.Fatalf("原系统 PATH 应保留在最前: %s", updatedPath)
	}
	if !strings.Contains(updatedPath, "/opt/homebrew/bin") {
		t.Fatalf("补齐后 PATH 应包含 /opt/homebrew/bin: %s", updatedPath)
	}
}
