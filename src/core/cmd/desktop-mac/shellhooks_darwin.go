//go:build darwin

package main

// macOS 壳的原生能力注入点。
//
// uisrv 的设计是「平台壳负责注册」：
// - POST /api/savefile → SaveFileHook（系统保存对话框 + 落盘）
// - POST /api/reveal → RevealHook（在 Finder 中定位）
// - POST /api/pickdir → PickHook（原生选择文件夹）
// - POST /api/pickfile → PickHook（原生选择文件，带扩展名过滤）
// 未注册时这些端点都返回 501，前端据此不渲染对应按钮。Windows 壳在 cmd/desktop
// 里注册，macOS 壳在这里注册，所以两边行为一致。
//
// 为什么用 osascript 而不是 Wails 的 dialog API：
// - uisrv 的 hook 是同步的（HTTP handler 里直接调用），Wails 的对话框是异步事件模型，
// 在 HTTP handler 里等它需要额外的一轮 channel 编排；
// - osascript 的 choose file name / choose folder / choose file 都是系统原生对话框，
// 行为与用户在 Finder 里看到的一致。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"qing/core/internal/uisrv"
)

// newSaveFileHook 返回 macOS 的保存文件实现。
//
// 取消语义：osascript 在用户点「取消」时退出码非 0（AppleScript error -128）。
// 这里把「非 0 且输出为空」统一当作取消，避免把用户取消报成红色错误 toast。
func newSaveFileHook() uisrv.SaveFileHook {
	return func(req uisrv.SaveFileRequest) (savedPath string, dir string, canceled bool, err error) {
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = "qing-export"
		}
		parts := []string{
			fmt.Sprintf(`with prompt "保存文件"`),
			fmt.Sprintf(`default name %s`, appleScriptString(name)),
		}
		if d := strings.TrimSpace(req.Dir); d != "" {
			if st, statErr := os.Stat(d); statErr == nil && st.IsDir() {
				parts = append(parts, fmt.Sprintf(`default location (POSIX file %s)`, appleScriptString(d)))
			}
		}
		script := "POSIX path of (choose file name " + strings.Join(parts, " ") + ")"
		out, runErr := exec.Command("osascript", "-e", script).Output()
		if runErr != nil {
			return "", "", true, nil
		}
		target := strings.TrimSpace(string(out))
		if target == "" {
			return "", "", true, nil
		}
		if err := os.WriteFile(target, req.Data, 0o644); err != nil {
			return "", "", false, fmt.Errorf("写入 %s 失败: %w", target, err)
		}
		return target, filepath.Dir(target), false, nil
	}
}

// newPickHook 返回 macOS 的原生选择实现（pickdir / pickfile 共用）。
//
// 取消语义与 savefile hook 一致：osascript 在用户点「取消」时退出码非 0
// （AppleScript error -128），统一当作 canceled 返回，不报红错。
// Initial 非法（不存在 / 不是目录）时静默丢弃，由系统记住上次目录。
func newPickHook() uisrv.PickHook {
	return func(req uisrv.PickRequest) (path string, canceled bool, err error) {
		title := strings.TrimSpace(req.Title)
		if title == "" {
			if req.DirOnly {
				title = "选择文件夹"
			} else {
				title = "选择文件"
			}
		}
		dir := ""
		if d := strings.TrimSpace(req.Initial); d != "" {
			if st, statErr := os.Stat(d); statErr == nil && st.IsDir() {
				dir = d
			}
		}
		script := buildPickScript(req.DirOnly, title, dir, req.Exts)
		out, runErr := exec.Command("osascript", "-e", script).Output()
		if runErr != nil {
			return "", true, nil
		}
		path = strings.TrimSpace(string(out))
		if path == "" {
			return "", true, nil
		}
		return path, false, nil
	}
}

// buildPickScript 构造 osascript 的选择命令（纯函数，见 pickdialog_darwin_test.go）。
//
// dirOnly=true → POSIX path of (choose folder with prompt "…" [default location (POSIX file "…")])
// dirOnly=false → POSIX path of (choose file with prompt "…" [of type {"ext", …}] [default location …])
//
// 扩展名过滤走 AppleScript 的 of type：现代 macOS 直接接受文件扩展名（如 "pem"），
// 与前端 pickfile 的 exts 契约（小写、不含点）一一对应。
func buildPickScript(dirOnly bool, title string, defaultDir string, exts []string) string {
	verb := "choose file"
	if dirOnly {
		verb = "choose folder"
	}
	parts := []string{fmt.Sprintf(`with prompt %s`, appleScriptString(title))}
	if !dirOnly {
		if quoted := appleScriptStringList(normalizePickExts(exts)); quoted != "" {
			parts = append(parts, fmt.Sprintf(`of type {%s}`, quoted))
		}
	}
	if defaultDir != "" {
		parts = append(parts, fmt.Sprintf(`default location (POSIX file %s)`, appleScriptString(defaultDir)))
	}
	return fmt.Sprintf("POSIX path of (%s %s)", verb, strings.Join(parts, " "))
}

// normalizePickExts 防御性归一扩展名：去空白 / 去点 / 小写 / 去空项 / 去重（保序）。
func normalizePickExts(exts []string) []string {
	seen := make(map[string]struct{}, len(exts))
	out := make([]string, 0, len(exts))
	for _, e := range exts {
		e = strings.ToLower(strings.TrimSpace(e))
		e = strings.TrimPrefix(e, ".")
		if e == "" {
			continue
		}
		if _, dup := seen[e]; dup {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	return out
}

// appleScriptStringList 把扩展名列表包成 AppleScript 数组字面量（如 `"pem", "crt"`）。
func appleScriptStringList(exts []string) string {
	quoted := make([]string, 0, len(exts))
	for _, e := range exts {
		quoted = append(quoted, appleScriptString(e))
	}
	return strings.Join(quoted, ", ")
}

// newRevealHook 在 Finder 中定位文件（等价 Windows 的 explorer /select）。
//
// 多选语义（工单 #13）：uisrv 的 reveal 契约是**单路径**——revealRequest 只有
// 一个 path 字段，前端三处调用（保存文件 toast、路径输入「打开」按钮、jank 面板）
// 各自都只发一个字符串，不存在多选形态，与 Windows 壳的 explorer /select,<path>
// 逐次单发一致。open -R 恰好接受一个路径参数（多路径会整体报错），语义天然
// 无歧义；若未来前端要「一次高亮多项」，需先扩 uisrv 契约再对齐两端实现。
func newRevealHook() uisrv.RevealHook {
	return func(path string) error {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("路径为空")
		}
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("文件不存在: %w", err)
		}
		if out, err := exec.Command("open", "-R", path).CombinedOutput(); err != nil {
			return fmt.Errorf("open -R 失败: %v\n%s", err, strings.TrimSpace(string(out)))
		}
		return nil
	}
}

// appleScriptString 把字符串包成 AppleScript 字面量（转义反斜杠与双引号）。
func appleScriptString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
