//go:build !windows && !darwin

package ai

import (
	"context"
	"encoding/json"
	"fmt"
)

// ShellTools 在非 Windows 平台不提供命令执行（本工程只发布 Windows 版）。
func ShellTools(workDir string) []Tool {
	_ = workDir
	return []Tool{{
		Name:        "shell",
		Description: "在本地执行一条命令（当前平台不支持）。",
		Parameters:  objSchema(map[string]any{"command": strParam("要执行的命令")}, "command"),
		Mutating:    true,
		Run: func(context.Context, json.RawMessage) (string, error) {
			return "", fmt.Errorf("当前平台不支持 shell")
		},
	}}
}
