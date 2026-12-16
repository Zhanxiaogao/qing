package ai

// 大输出「托管文件」。
//
// 问题：工具输出超过上限时，原来的做法是**头尾截断**⇒ 超出部分**永久丢失**。
// 模型既看不到全文，也没法再找回；而它往往正需要中间那段。
//
// · 超限 ⇒ 把**完整输出**写进托管目录（`%APPDATA%\qing\ai-output\`）；
// · 交给模型的只有**摘要 + 文件路径**，并明确告诉它可以 `read_file`（分页）/`search_files` 找回；
// · 目录做**滚动清理**（保留最近 `outputKeepFiles` 个 / 总量上限），不会无限增长。
//
// ⚠ 它写的是「我们自己的缓存目录」，不是用户的文件 ⇒ 不参与工作目录越界判定，
// 也不该触发审批。

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	outputKeepFiles = 200               // 最多保留多少个托管文件
	outputMaxBytes  = 100 * 1024 * 1024 // 托管目录总量上限
)

// OutputStore 是托管目录的读写器。Dir 为空时退化为「不落盘、只截断」。
type OutputStore struct {
	Dir string
	mu  sync.Mutex
}

// NewOutputStore 构造。
func NewOutputStore(dir string) *OutputStore { return &OutputStore{Dir: dir} }

// Shorten 在输出超限时落盘，返回交给模型的文本。
// 未超限时原样返回（不产生任何文件）。
func (s *OutputStore) Shorten(toolName, full string, limit int) string {
	if limit <= 0 {
		limit = DefaultToolOutputLimit
	}
	if len(full) <= limit {
		return full
	}
	path, err := s.save(toolName, full)
	head := limit * 3 / 4
	if head > len(full) {
		head = len(full)
	}
	if err != nil || path == "" {
		// 落盘失败也要给出**确定**的降级（头尾截断），并说明原因。
		return ToolResultLimit(full, limit) +
			"\n[输出过长，且托管文件写入失败：" + errStringOf(err) + "]"
	}
	return full[:head] +
		fmt.Sprintf("\n…[输出过长已截断：**完整内容（%d 字节）已保存到** %s\n"+
			"  想看全文：read_file(path=%q, offset=N, limit=M)（带行号、可分页）\n"+
			"  想找特定内容：search_files(query=\"关键字\", path=%q)]…",
			len(full), filepath.ToSlash(path), filepath.ToSlash(path), filepath.ToSlash(path))
}

func errStringOf(err error) string {
	if err == nil {
		return "unknown"
	}
	return err.Error()
}

func (s *OutputStore) save(toolName, content string) (string, error) {
	if s.Dir == "" {
		return "", fmt.Errorf("未配置托管目录")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%s.txt", time.Now().Format("20060102-150405.000"), sanitizeName(toolName))
	p := filepath.Join(s.Dir, name)
	if err := writeFileAtomic(p, []byte(content), 0o644); err != nil {
		return "", err
	}
	s.pruneLocked()
	return p, nil
}

// pruneLocked 滚动清理：先按个数裁，再按总量裁（都从最旧删）。
func (s *OutputStore) pruneLocked() {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return
	}
	type fi struct {
		name string
		size int64
		mod  time.Time
	}
	var files []fi
	var total int64
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, ierr := e.Info()
		if ierr != nil {
			continue
		}
		files = append(files, fi{e.Name(), info.Size(), info.ModTime()})
		total += info.Size()
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) }) // 新→旧
	// 从**最旧**那头删，直到「个数」与「总量」都在限内（任一超限都要继续删）。
	count := len(files)
	for i := len(files) - 1; i >= 0; i-- {
		if count <= outputKeepFiles && total <= outputMaxBytes {
			break
		}
		if err := os.Remove(filepath.Join(s.Dir, files[i].name)); err == nil {
			total -= files[i].size
			count--
		}
	}
}

func sanitizeName(s string) string {
	if s == "" {
		return "tool"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := b.String()
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}
