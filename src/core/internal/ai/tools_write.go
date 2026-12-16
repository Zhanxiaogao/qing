package ai

// P2：会改本地文件的工具（write_file / edit_file）。
//
// 与只读工具（tools_fs.go）的关键区别：
// · Mutating=true ⇒ 只读档直接拒绝、授权档弹审批卡；
// · Paths 返回目标路径 ⇒ 越出工作目录时即使「完全档」也要确认（SPEC §5.3）；
// · Preview 返回一段**紧凑 diff**，随审批事件推给前端做预览（用户点允许前能看见改什么）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

const blockedDataDirErr = "禁止直接修改 qing 运行时数据目录中的配置或规则文件（直接改磁盘不会热更新内存态）；请改用原生工具（如 rewrite_rules_crud / breakpoint_rules_crud / gateway_rules_crud / throttle_rules_crud / mirror_rules_crud / script_rules_crud / ssl_proxying_crud / get_app_config）。"

// WriteTools 返回写文件工具集。workDir 仅用于相对路径解析。
func WriteTools(workDir string) []Tool {
	return WriteToolsWithGuard(workDir, nil)
}

// WriteToolsWithGuard 返回带数据目录写入拦截的写文件工具集。
// blockedDirs 中的目录及其任意子路径会被 write_file / edit_file 硬拦截，
// 防止绕过原生 CRUD 工具直接改磁盘配置导致内存态不同步。
func WriteToolsWithGuard(workDir string, blockedDirs []string) []Tool {
	resolve := func(p string) string {
		p = strings.TrimSpace(p)
		if p == "" {
			return workDir
		}
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		if workDir == "" {
			return filepath.Clean(p)
		}
		return filepath.Join(workDir, p)
	}
	return []Tool{
		{
			Name:        "write_file",
			Description: "写入（新建或整体覆盖）一个本地文本文件。会先读旧内容以生成 diff 供用户审批。",
			Parameters: objSchema(map[string]any{
				"path":    strParam("文件路径（绝对或相对工作目录）"),
				"content": strParam("要写入的完整内容"),
			}, "path", "content"),
			Mutating: true,
			Scope:    func(a json.RawMessage) string { return scopePath(a, resolve) },
			Paths:    func(a json.RawMessage) []string { return []string{scopePath(a, resolve)} },
			Preview: func(a json.RawMessage) string {
				var in struct {
					Path    string `json:"path"`
					Content string `json:"content"`
				}
				_ = json.Unmarshal(a, &in)
				p := resolve(in.Path)
				if strings.TrimSpace(in.Path) != "" && isBlockedDataPath(p, blockedDirs) {
					return fmt.Sprintf("%s\n%s", filepath.ToSlash(p), blockedDataDirErr)
				}
				oldText, existed := readTextIfExists(p)
				head := fmt.Sprintf("%s（%s）\n", filepath.ToSlash(p), map[bool]string{true: "覆盖", false: "新建"}[existed])
				return head + compactDiff(oldText, in.Content, 200)
			},
			Run: func(ctx context.Context, args json.RawMessage) (string, error) {
				var in struct {
					Path    string `json:"path"`
					Content string `json:"content"`
				}
				if err := json.Unmarshal(args, &in); err != nil {
					return "", err
				}
				if strings.TrimSpace(in.Path) == "" {
					return "", fmt.Errorf("path 不能为空")
				}
				p := resolve(in.Path)
				if isBlockedDataPath(p, blockedDirs) {
					return "", errors.New(blockedDataDirErr)
				}
				if dir := filepath.Dir(p); dir != "" {
					if err := os.MkdirAll(dir, 0o755); err != nil {
						return "", err
					}
				}
				// ⚠ 必须先读旧内容（写完再读就等于跟自己比，±行数恒为 0）。
				oldText, _ := readTextIfExists(p)
				if err := writeFileAtomic(p, []byte(in.Content), 0o644); err != nil {
					return "", err
				}
				added, removed := lineDelta(oldText, in.Content)
				return fmt.Sprintf("已写入 %s（%d 字节，+%d -%d 行）", filepath.ToSlash(p), len(in.Content), added, removed), nil
			},
			Meta: func(_ json.RawMessage, result string) *ToolMeta { return parseLineDelta(result) },
		},
		{
			Name:        "edit_file",
			Description: "在文件里做精确文本替换（默认要求 oldText 唯一，replaceAll=true 时全部替换）。",
			Parameters: objSchema(map[string]any{
				"path":       strParam("文件路径"),
				"oldText":    strParam("要被替换的原文（必须逐字符精确匹配）"),
				"newText":    strParam("替换成的新文本（可为空表示删除）"),
				"replaceAll": boolParam("是否替换全部出现（默认 false=必须唯一）"),
			}, "path", "oldText"),
			Mutating: true,
			Scope:    func(a json.RawMessage) string { return scopePath(a, resolve) },
			Paths:    func(a json.RawMessage) []string { return []string{scopePath(a, resolve)} },
			Preview: func(a json.RawMessage) string {
				var in struct {
					Path       string `json:"path"`
					OldText    string `json:"oldText"`
					NewText    string `json:"newText"`
					ReplaceAll bool   `json:"replaceAll"`
				}
				_ = json.Unmarshal(a, &in)
				p := resolve(in.Path)
				if strings.TrimSpace(in.Path) != "" && isBlockedDataPath(p, blockedDirs) {
					return fmt.Sprintf("%s\n%s", filepath.ToSlash(p), blockedDataDirErr)
				}
				oldText, existed := readTextIfExists(p)
				if !existed {
					return filepath.ToSlash(p) + "（文件不存在）"
				}
				next, n := applyEdit(oldText, in.OldText, in.NewText, in.ReplaceAll)
				return fmt.Sprintf("%s（命中 %d 处）\n", filepath.ToSlash(p), n) + compactDiff(oldText, next, 200)
			},
			Run: func(ctx context.Context, args json.RawMessage) (string, error) {
				var in struct {
					Path       string `json:"path"`
					OldText    string `json:"oldText"`
					NewText    string `json:"newText"`
					ReplaceAll bool   `json:"replaceAll"`
				}
				if err := json.Unmarshal(args, &in); err != nil {
					return "", err
				}
				if strings.TrimSpace(in.Path) == "" {
					return "", fmt.Errorf("path 不能为空")
				}
				p := resolve(in.Path)
				if isBlockedDataPath(p, blockedDirs) {
					return "", errors.New(blockedDataDirErr)
				}
				if in.OldText == "" {
					return "", fmt.Errorf("oldText 不能为空")
				}
				oldText, existed := readTextIfExists(p)
				if !existed {
					return "", fmt.Errorf("文件不存在: %s", filepath.ToSlash(p))
				}
				n := strings.Count(oldText, in.OldText)
				if n == 0 {
					return "", fmt.Errorf("未在文件中找到 oldText（逐字符精确匹配）")
				}
				if n > 1 && !in.ReplaceAll {
					return "", fmt.Errorf("oldText 命中 %d 处，不唯一；请给更长的上下文或设 replaceAll=true", n)
				}
				next, _ := applyEdit(oldText, in.OldText, in.NewText, in.ReplaceAll)
				if err := writeFileAtomic(p, []byte(next), 0o644); err != nil {
					return "", err
				}
				added, removed := lineDelta(oldText, next)
				return fmt.Sprintf("已修改 %s（%d 处，+%d -%d 行）", filepath.ToSlash(p), n, added, removed), nil
			},
			Meta: func(_ json.RawMessage, result string) *ToolMeta { return parseLineDelta(result) },
		},
	}
}

func readTextIfExists(p string) (string, bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// isBlockedDataPath 判断目标路径是否落在任一禁止直接写入的运行时数据目录内。
// 对存在路径或其最近存在父目录解析符号链接与短路径，防止通过 symlink / 8.3 短名绕过。
func isBlockedDataPath(target string, blockedDirs []string) bool {
	if len(blockedDirs) == 0 || strings.TrimSpace(target) == "" {
		return false
	}
	normTarget := normalizeGuardPath(canonicalPathForGuard(target))
	if normTarget == "" {
		return false
	}
	sep := string(os.PathSeparator)
	for _, dir := range blockedDirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		normDir := normalizeGuardPath(canonicalPathForGuard(dir))
		if normDir == "" {
			continue
		}
		if normTarget == normDir {
			return true
		}
		prefix := normDir
		if !strings.HasSuffix(prefix, sep) {
			prefix += sep
		}
		if strings.HasPrefix(normTarget, prefix) {
			return true
		}
	}
	return false
}

// canonicalPathForGuard 将路径转为绝对路径，并沿最近存在的父目录解析符号链接与 Windows 短路径。
func canonicalPathForGuard(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	} else {
		p = filepath.Clean(p)
	}
	cur := p
	var tail []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			if len(tail) == 0 {
				return filepath.Clean(resolved)
			}
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, resolved)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Clean(filepath.Join(parts...))
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(p)
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func normalizeGuardPath(p string) string {
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

func applyEdit(src, oldText, newText string, all bool) (string, int) {
	n := strings.Count(src, oldText)
	if n == 0 {
		return src, 0
	}
	if all {
		return strings.ReplaceAll(src, oldText, newText), n
	}
	return strings.Replace(src, oldText, newText, 1), 1
}

// lineDelta 用「去公共前后缀」的同一套口径算出 ±行数（与 compactDiff 一致）。
func lineDelta(oldText, newText string) (added, removed int) {
	if oldText == newText {
		return 0, 0
	}
	oldLines := strings.Split(oldText, "\n")
	newLines := strings.Split(newText, "\n")
	pre := 0
	for pre < len(oldLines) && pre < len(newLines) && oldLines[pre] == newLines[pre] {
		pre++
	}
	suf := 0
	for suf < len(oldLines)-pre && suf < len(newLines)-pre &&
		oldLines[len(oldLines)-1-suf] == newLines[len(newLines)-1-suf] {
		suf++
	}
	return len(newLines) - pre - suf, len(oldLines) - pre - suf
}

var reLineDelta = regexp.MustCompile(`\+(\d+) -(\d+) 行`)

// parseLineDelta 从结果文本里解析 `+A -R 行`（给 UI 显示，纯函数）。
func parseLineDelta(result string) *ToolMeta {
	m := reLineDelta.FindStringSubmatch(result)
	if m == nil {
		return nil
	}
	a, err1 := strconv.Atoi(m[1])
	r, err2 := strconv.Atoi(m[2])
	if err1 != nil || err2 != nil {
		return nil
	}
	return &ToolMeta{Added: &a, Removed: &r}
}

// compactDiff 生成「人类可读」的紧凑 diff：去掉公共前后缀后，
// 只列被删/被加的那段（各限 maxLines），供审批卡预览。
func compactDiff(oldText, newText string, maxLines int) string {
	if oldText == newText {
		return "（内容无变化）"
	}
	oldLines := strings.Split(oldText, "\n")
	newLines := strings.Split(newText, "\n")

	// 公共前缀
	pre := 0
	for pre < len(oldLines) && pre < len(newLines) && oldLines[pre] == newLines[pre] {
		pre++
	}
	// 公共后缀
	suf := 0
	for suf < len(oldLines)-pre && suf < len(newLines)-pre &&
		oldLines[len(oldLines)-1-suf] == newLines[len(newLines)-1-suf] {
		suf++
	}
	removed := oldLines[pre : len(oldLines)-suf]
	added := newLines[pre : len(newLines)-suf]

	var b strings.Builder
	fmt.Fprintf(&b, "@@ 第 %d 行起：- %d 行 / + %d 行 @@\n", pre+1, len(removed), len(added))
	writeCapped := func(prefix string, lines []string) {
		for i, ln := range lines {
			if i >= maxLines {
				fmt.Fprintf(&b, "%s…（还有 %d 行未显示）\n", prefix, len(lines)-i)
				return
			}
			fmt.Fprintf(&b, "%s%s\n", prefix, ln)
		}
	}
	writeCapped("-", removed)
	writeCapped("+", added)
	return b.String()
}
