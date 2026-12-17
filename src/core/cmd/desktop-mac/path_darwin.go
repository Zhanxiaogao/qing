//go:build darwin

package main

// 启动期进程 PATH 补齐（macOS GUI 壳）。
//
// 从 Finder / Dock / Spotlight 启动 .app 时，launchd 只传入最小环境
// PATH=/usr/bin:/bin:/usr/sbin:/sbin，不含 Homebrew、Android SDK 与
// /etc/paths.d 中的目录。这里在 main 启动最早期把常见工具目录追加到进程
// PATH 末尾，确保后续 adb、python3/node、AI Shell 等外部命令可被找到，
// 同时保持原有 PATH 优先级（不覆盖系统工具）。

import (
	"os"
	"path/filepath"
	"strings"
)

var macBaselineSystemDirs = []string{
	"/usr/bin",
	"/bin",
	"/usr/sbin",
	"/sbin",
}

var macCommonToolDirs = []string{
	"/opt/homebrew/bin",
	"/opt/homebrew/sbin",
	"/usr/local/bin",
	"/usr/local/sbin",
}

// ensureMacPATH 读取当前环境与 /etc/paths.d，将缺失的常见工具目录追加到进程 PATH。
func ensureMacPATH() {
	cur := os.Getenv("PATH")
	home, _ := os.UserHomeDir()
	next := buildMacPATH(
		cur,
		home,
		os.Getenv("ANDROID_HOME"),
		os.Getenv("ANDROID_SDK_ROOT"),
		readPathsD("/etc/paths.d"),
	)
	if next != "" && next != cur {
		_ = os.Setenv("PATH", next)
	}
}

// buildMacPATH 保留原有 PATH 顺序并按顺序追加兜底目录（纯函数，便于单测）。
func buildMacPATH(currentPath, home, androidHome, androidSDKRoot string, pathsDEntries []string) string {
	seen := make(map[string]struct{})
	var out []string

	add := func(raw string) {
		s := strings.TrimSpace(raw)
		if s == "" {
			return
		}
		clean := filepath.Clean(s)
		if _, ok := seen[clean]; ok {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}

	for _, entry := range strings.Split(currentPath, string(os.PathListSeparator)) {
		add(entry)
	}
	for _, dir := range macBaselineSystemDirs {
		add(dir)
	}
	for _, dir := range macCommonToolDirs {
		add(dir)
	}
	if ah := strings.TrimSpace(androidHome); ah != "" {
		add(filepath.Join(ah, "platform-tools"))
	}
	if asr := strings.TrimSpace(androidSDKRoot); asr != "" {
		add(filepath.Join(asr, "platform-tools"))
	}
	if h := strings.TrimSpace(home); h != "" {
		add(filepath.Join(h, "Library", "Android", "sdk", "platform-tools"))
		add(filepath.Join(h, ".local", "bin"))
	}
	for _, entry := range pathsDEntries {
		add(entry)
	}

	return strings.Join(out, string(os.PathListSeparator))
}

// readPathsD 按文件名排序读取 /etc/paths.d 下的路径条目；目录不存在或读取失败时静默返回 nil。
func readPathsD(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") || !filepath.IsAbs(line) {
				continue
			}
			dirs = append(dirs, line)
		}
	}
	return dirs
}
