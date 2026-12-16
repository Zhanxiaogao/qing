package ai

// 内置的**只读**文件工具（P1）。
//
// 只读工具永不触发审批（权限三档里只读档也允许读任意路径 —— SPEC §5.3）。
// 写类工具（write_file/edit_file/shell）是 P2，届时按同样的注册方式加入，
// 靠 Tool.Mutating=true + Paths 参与越界判定。

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// FsTools 返回内置文件工具集。workDir 仅用于把相对路径解析成绝对路径（默认工作目录）。
func FsTools(workDir string) []Tool {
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
			Name:        "read_file",
			Description: "读取本地文本文件（带行号）。可传 offset(起始行,从1算) + limit(行数) 分页读取大文件；不传则返回整文件（单页上限 2000 行 / 50KB，超出会提示行号区间）。",
			Parameters: objSchema(map[string]any{
				"path":   strParam("文件路径（绝对或相对工作目录）"),
				"offset": numParam("起始行号（从 1 算；可选，默认 1）"),
				"limit":  numParam("最多返回多少行（可选，默认 2000）"),
			}, "path"),
			Run: func(ctx context.Context, args json.RawMessage) (string, error) {
				var in struct {
					Path   string `json:"path"`
					Offset int    `json:"offset"`
					Limit  int    `json:"limit"`
				}
				if err := json.Unmarshal(args, &in); err != nil {
					return "", fmt.Errorf("参数解析失败: %w", err)
				}
				p := resolve(in.Path)
				f, err := os.Open(p)
				if err != nil {
					return "", err
				}
				defer f.Close()
				// 分页要按行切，所以整读（上限 16MB，防误读巨型文件）。
				data, err := io.ReadAll(io.LimitReader(f, 16<<20))
				if err != nil {
					return "", err
				}
				if !utf8.Valid(data) {
					return fmt.Sprintf("（文件 %s 不是有效 UTF-8 文本）\n%s", p, string(data)), nil
				}
				return pageLines(filepath.ToSlash(p), string(data), in.Offset, in.Limit), nil
			},
			Scope: func(args json.RawMessage) string { return scopePath(args, resolve) },
		},
		{
			Name:        "list_dir",
			Description: "列出目录下的条目（名称 / 是否目录 / 大小）。参数 path 可选，默认工作目录。",
			Parameters: objSchema(map[string]any{
				"path": strParam("目录路径（可选）"),
			}),
			Run: func(ctx context.Context, args json.RawMessage) (string, error) {
				var in struct {
					Path string `json:"path"`
				}
				if trimmed := strings.TrimSpace(string(args)); trimmed != "" && trimmed != "null" {
					if err := json.Unmarshal(args, &in); err != nil {
						return "", fmt.Errorf("invalid list_dir arguments: %w", err)
					}
				}
				p := resolve(in.Path)
				entries, err := os.ReadDir(p)
				if err != nil {
					return "", err
				}
				sort.Slice(entries, func(i, j int) bool {
					if entries[i].IsDir() != entries[j].IsDir() {
						return entries[i].IsDir()
					}
					return entries[i].Name() < entries[j].Name()
				})
				var b strings.Builder
				fmt.Fprintf(&b, "%s\n", filepath.ToSlash(p))
				for _, e := range entries {
					if e.IsDir() {
						fmt.Fprintf(&b, "  [dir]  %s/\n", e.Name())
						continue
					}
					info, ierr := e.Info()
					if ierr != nil {
						fmt.Fprintf(&b, "  %s\n", e.Name())
						continue
					}
					fmt.Fprintf(&b, "  %8d  %s\n", info.Size(), e.Name())
				}
				return b.String(), nil
			},
		},
		{
			Name:        "search_files",
			Description: "在工作目录（或指定目录）下按内容关键字或文件名搜索文件。参数 query 为关键字，path 可选。",
			Parameters: objSchema(map[string]any{
				"query":    strParam("搜索关键字（按文件内容匹配，大小写不敏感）"),
				"path":     strParam("起始目录（可选，默认工作目录）"),
				"nameOnly": boolParam("只按文件名匹配（可选）"),
				"maxHits":  numParam("最多返回条数（可选，默认 100）"),
			}, "query"),
			Run: func(ctx context.Context, args json.RawMessage) (string, error) {
				var in struct {
					Query    string `json:"query"`
					Path     string `json:"path"`
					NameOnly bool   `json:"nameOnly"`
					MaxHits  int    `json:"maxHits"`
				}
				if err := json.Unmarshal(args, &in); err != nil {
					return "", err
				}
				if strings.TrimSpace(in.Query) == "" {
					return "", fmt.Errorf("query 不能为空")
				}
				if in.MaxHits <= 0 {
					in.MaxHits = 100
				}
				root := resolve(in.Path)
				needle := strings.ToLower(in.Query)
				var b strings.Builder
				hits := 0
				walkErr := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
					if err != nil {
						return nil // 单个条目读不到就跳过，不中断整次搜索
					}
					if hits >= in.MaxHits {
						return filepath.SkipAll
					}
					if ctx.Err() != nil {
						return ctx.Err()
					}
					base := strings.ToLower(d.Name())
					if d.IsDir() {
						if base == ".git" || base == "node_modules" || base == "vendor" {
							return filepath.SkipDir
						}
						return nil
					}
					if in.NameOnly {
						if strings.Contains(base, needle) {
							fmt.Fprintf(&b, "%s\n", filepath.ToSlash(path))
							hits++
						}
						return nil
					}
					if info, ierr := d.Info(); ierr == nil && info.Size() > 2*1024*1024 {
						return nil // 跳过超大文件
					}
					f, oerr := os.Open(path)
					if oerr != nil {
						return nil
					}
					defer f.Close()
					sc := bufio.NewScanner(f)
					sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
					lineNo := 0
					for sc.Scan() {
						lineNo++
						if strings.Contains(strings.ToLower(sc.Text()), needle) {
							fmt.Fprintf(&b, "%s:%d: %s\n", filepath.ToSlash(path), lineNo, strings.TrimSpace(sc.Text()))
							hits++
							break // 每个文件只报第一处
						}
						if hits >= in.MaxHits {
							break
						}
					}
					return nil
				})
				if walkErr != nil && walkErr != filepath.SkipAll {
					return "", walkErr
				}
				if hits == 0 {
					return "（无匹配）", nil
				}
				fmt.Fprintf(&b, "\n共 %d 处匹配\n", hits)
				return b.String(), nil
			},
		},
	}
}

// 见 SPEC/ref §1
const (
	readPageLines    = 2000
	readPageBytes    = 50 * 1024
	readLineMaxRunes = 2000
)

// pageLines 按行号渲染 + 分页（带行号，超大文件也不会一次塞爆上下文）。
func pageLines(displayPath, content string, offset, limit int) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	total := len(lines)
	if offset <= 0 {
		offset = 1
	}
	if limit <= 0 || limit > readPageLines {
		limit = readPageLines
	}
	if offset > total {
		return fmt.Sprintf("（%s 共 %d 行，offset=%d 超出范围）", displayPath, total, offset)
	}
	start := offset - 1
	var b strings.Builder
	used := 0
	end := start
	for end < total && (end-start) < limit {
		ln := lines[end]
		if utf8.RuneCountInString(ln) > readLineMaxRunes {
			ln = string([]rune(ln)[:readLineMaxRunes]) + " …(本行已截断)"
		}
		added := len(ln) + 12
		if used+added > readPageBytes && end > start {
			break
		}
		used += added
		fmt.Fprintf(&b, "%6d| %s\n", end+1, ln)
		end++
	}
	if end < total {
		fmt.Fprintf(&b, "\n[已显示第 %d–%d 行，共 %d 行；继续用 offset=%d limit=%d 读取]",
			offset, end, total, end+1, readPageLines)
	} else {
		fmt.Fprintf(&b, "\n[已显示第 %d–%d 行，共 %d 行（到文件末尾）]", offset, end, total)
	}
	return b.String()
}

func scopePath(args json.RawMessage, resolve func(string) string) string {
	var in struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(args, &in)
	return filepath.ToSlash(resolve(in.Path))
}

func objSchema(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func strParam(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func numParam(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func boolParam(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
