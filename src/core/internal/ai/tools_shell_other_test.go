//go:build !windows && !darwin

package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// TestShellTool_OtherPlatformStubContract 锁定 Linux 等平台的 shell 工具桩契约：
// 仍注册为 Mutating 工具供元信息对齐，执行时明确返回不支持错误。
func TestShellTool_OtherPlatformStubContract(t *testing.T) {
	tools := ShellTools(t.TempDir())
	if len(tools) != 1 {
		t.Fatalf("ShellTools 应返回 1 个工具定义，实得 %d", len(tools))
	}
	sh := tools[0]
	if sh.Name != "shell" {
		t.Fatalf("工具名应为 shell，实得 %q", sh.Name)
	}
	if !sh.Mutating {
		t.Fatal("shell 工具即使在桩实现上也必须标记为 Mutating")
	}
	out, err := sh.Run(context.Background(), json.RawMessage(`{"command":"echo hi"}`))
	if err == nil || !strings.Contains(err.Error(), "不支持") {
		t.Fatalf("Linux 桩执行 shell 应返回不支持错误，实得 out=%q err=%v", out, err)
	}
}
