package ai

// shell 工具的输出解析（Windows cmd.exe 与 macOS /bin/sh 共用同一头部格式：
// 「退出码 N · 耗时 Nms」）， 从 tools_shell_windows.go 搬出。

import (
	"regexp"
	"strconv"
	"strings"
)

var reShellExit = regexp.MustCompile(`退出码 (-?\d+)`)

// parseShellMeta 解析 shell 结果头里的退出码与超时标记（纯函数，可单测）。
func parseShellMeta(result string) *ToolMeta {
	m := &ToolMeta{}
	if mm := reShellExit.FindStringSubmatch(result); mm != nil {
		if code, err := strconv.Atoi(mm[1]); err == nil {
			m.ExitCode = &code
		}
	}
	if strings.Contains(result, "已超时") {
		m.TimedOut = true
	}
	if m.ExitCode == nil && !m.TimedOut {
		return nil
	}
	return m
}
