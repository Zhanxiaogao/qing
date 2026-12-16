//go:build darwin

package ai

// macOS 的 shell 工具：/bin/sh -c。
//
// 与 Windows 版同语义：默认 60s 超时、上限 600s、合并 stdout/stderr、
// 返回退出码与耗时；输出头格式必须保持一致，parseShellMeta 依赖它
// （见 tools_shell_common.go）。

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// ShellTools 返回命令执行工具。workDir 是默认工作目录。
func ShellTools(workDir string) []Tool {
	run := func(ctx context.Context, args json.RawMessage) (string, error) {
		var in struct {
			Command    string `json:"command"`
			Cwd        string `json:"cwd"`
			TimeoutSec int    `json:"timeoutSec"`
		}
		if err := json.Unmarshal(args, &in); err != nil {
			return "", err
		}
		if strings.TrimSpace(in.Command) == "" {
			return "", fmt.Errorf("command 不能为空")
		}
		to := in.TimeoutSec
		if to <= 0 {
			to = 60
		}
		if to > 600 {
			to = 600
		}
		cctx, cancel := context.WithTimeout(ctx, time.Duration(to)*time.Second)
		defer cancel()

		dir := strings.TrimSpace(in.Cwd)
		if dir == "" {
			dir = workDir
		}
		cmd := exec.CommandContext(cctx, "/bin/sh", "-c", in.Command)
		if dir != "" {
			cmd.Dir = dir
		}
		var buf bytes.Buffer
		cmd.Stdout = &buf
		cmd.Stderr = &buf
		start := time.Now()
		err := cmd.Run()
		elapsed := time.Since(start).Milliseconds()

		code := 0
		note := ""
		switch {
		case err == nil:
		case errors.Is(cctx.Err(), context.DeadlineExceeded):
			note = fmt.Sprintf("（已超时 %ds 被终止）", to)
			code = -1
		default:
			var ee *exec.ExitError
			if errors.As(err, &ee) {
				code = ee.ExitCode()
			} else {
				return "", err
			}
		}
		out := strings.ToValidUTF8(buf.String(), "\uFFFD")
		head := fmt.Sprintf("退出码 %d · 耗时 %dms%s", code, elapsed, note)
		if strings.TrimSpace(out) == "" {
			return head + "\n（无输出）", nil
		}
		return head + "\n" + out, nil
	}

	return []Tool{{
		Name:        "shell",
		Description: "在本机执行一条命令（macOS /bin/sh），返回退出码、耗时与合并后的 stdout/stderr。",
		Parameters: objSchema(map[string]any{
			"command":    strParam("要执行的命令"),
			"cwd":        strParam("工作目录（可选，默认工作目录）"),
			"timeoutSec": numParam("超时秒数（可选，默认 60，最大 600）"),
		}, "command"),
		Mutating: true,
		Scope: func(a json.RawMessage) string {
			var in struct {
				Command string `json:"command"`
			}
			_ = json.Unmarshal(a, &in)
			f := strings.Fields(strings.TrimSpace(in.Command))
			if len(f) == 0 {
				return "shell"
			}
			return f[0]
		},
		Preview: func(a json.RawMessage) string {
			var in struct {
				Command string `json:"command"`
				Cwd     string `json:"cwd"`
			}
			_ = json.Unmarshal(a, &in)
			s := "$ " + in.Command
			if strings.TrimSpace(in.Cwd) != "" {
				return "工作目录: " + in.Cwd + "\n" + s
			}
			return s
		},
		Run:  run,
		Meta: func(_ json.RawMessage, result string) *ToolMeta { return parseShellMeta(result) },
	}}
}
