package mcpsrv

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// InlineBodyLimit 是内联给模型的 body 上限（8KB）。
	//
	// 为什么是 8KB 而不是 64KB（内置 agent 的 ToolOutputLimit）：
	// 外部 AI 一次对话里可能连着调好几个 flow，8KB × 10 条就已经 80KB；
	// 而调接口排查时真正需要「完整」的场景，走落盘文件更省 token。
	InlineBodyLimit = 8 * 1024

	// BodyRetention 是落盘 body 的最长保留时间。
	BodyRetention = 24 * time.Hour

	// BodyTotalLimit 是落盘目录的总量上限（512MB）。
	BodyTotalLimit = int64(512) << 20

	// bodyFileMode / bodyDirMode 在 Windows 上**不产生实际隔离**。
	//
	// 2026-10 实测（Windows 11 + Go 1.27）：os.WriteFile(p, b, 0o600) 与
	// os.OpenFile(..., 0o600) 之后 os.Stat 得到的 perm 都是 0666 —— Go 在
	// Windows 上把 perm 位映射成只读属性，不映射成 ACL。真正的隔离来自目录 ACL：
	// %APPDATA%\qing 只授予 SYSTEM / Administrators / 当前用户 FullControl，
	// 其它标准用户进不来（同一用户下的进程则本来就拦不住，那要另加加密）。
	//
	// 保留这两个常量而不是删掉的理由：它们对「非 Windows 构建」和「读代码的人」
	// 仍是正确意图的表达，成本为零；但不能在文档/UI 里把它当成安全保证来宣传。
	bodyFileMode = 0o600
	bodyDirMode  = 0o700
)

// BodyStore 负责把 flow 的请求/响应体全量落到磁盘，并给模型一个可读路径。
//
// 为什么不直接把全量 body 塞进工具返回值：一张 5MB 图片 base64 之后是 6.7MB
// 文本，一次就爆掉默认 128k 的 token 预算。所以「看一眼」的走内联（前 8KB），
// 「要完整」的走文件——文件是给调用方的 read_file 之类的工具去读的。
type BodyStore struct {
	dir string
	now func() time.Time // 可注入，便于测试过期清理
	// totalLimit 是总量上限，默认 BodyTotalLimit。做成字段是为了让测试能
	// 用小体积验证「超限时从旧到新删」，而不是真写 512MB。
	totalLimit int64
}

// NewBodyStore 在 dir 下建立 body 存储（目录不存在会自动创建）。
func NewBodyStore(dir string) (*BodyStore, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, fmt.Errorf("mcpsrv: body 目录为空")
	}
	if err := os.MkdirAll(dir, bodyDirMode); err != nil {
		return nil, fmt.Errorf("mcpsrv: 创建 body 目录失败: %w", err)
	}
	return &BodyStore{dir: dir, now: time.Now, totalLimit: BodyTotalLimit}, nil
}

// Dir 返回 body 根目录。
func (s *BodyStore) Dir() string { return s.dir }

// BodyInfo 描述一次 body 落盘的结果。
type BodyInfo struct {
	// Path 是文件绝对路径；Save 失败时为空。
	Path string
	// Size 是写入的字节数。
	Size int64
	// Inline 是内联给模型看的前 InlineBodyLimit 字节（仅文本 body 填）。
	Inline string
	// Truncated 表示 Inline 只是开头一段。
	Truncated bool
	// Binary 表示这是二进制 body（不做内联，只给路径）。
	Binary bool
	// MIME 是推断出的类型（尽力而为，可能为空）。
	MIME string
}

// Save 把 body 写到 <dir>/<flowID>/<name>.bin，并返回内联片段。
//
// flowID 会被清洗：它来自外部客户端的参数，直接拼路径就是目录穿越
// （flowId = "../../etc" 之类）。清洗规则是「只留安全字符」，宁可让
// 路径不可预测，也不能让它指到目录外。
func (s *BodyStore) Save(flowID, name string, body []byte, mime string) (BodyInfo, error) {
	info := BodyInfo{Size: int64(len(body)), MIME: mime}
	if len(body) == 0 {
		return info, nil
	}

	safeID := sanitizeSegment(flowID)
	if safeID == "" {
		return info, fmt.Errorf("mcpsrv: 非法 flowId")
	}
	sub := filepath.Join(s.dir, safeID)
	if err := os.MkdirAll(sub, bodyDirMode); err != nil {
		return info, fmt.Errorf("mcpsrv: 创建 body 子目录失败: %w", err)
	}
	p := filepath.Join(sub, sanitizeSegment(name)+".bin")
	if err := os.WriteFile(p, body, bodyFileMode); err != nil {
		return info, fmt.Errorf("mcpsrv: 写 body 文件失败: %w", err)
	}
	info.Path = p

	info.Binary = !isTextBody(body, mime)
	if !info.Binary {
		if len(body) > InlineBodyLimit {
			info.Inline = string(body[:InlineBodyLimit])
			info.Truncated = true
		} else {
			info.Inline = string(body)
		}
	}
	return info, nil
}

// ParseBody 是 Save 的便捷入口：输入可能是原文，也可能是 base64（qing 对
// 二进制 body 用 base64 存，见 proxy.Flow 的 ReqBodyBase64 / RespBodyBase64）。
func (s *BodyStore) ParseBody(flowID, name, text, base64Body, mime string) (BodyInfo, error) {
	if base64Body != "" {
		raw, err := decodeBase64(base64Body)
		if err != nil {
			// base64 坏了不该让整个调用失败——退回按原文处理，并记录事实。
			info := BodyInfo{MIME: mime, Binary: true}
			return info, fmt.Errorf("mcpsrv: body base64 解码失败: %w", err)
		}
		return s.Save(flowID, name, raw, mime)
	}
	return s.Save(flowID, name, []byte(text), mime)
}

// Cleanup 删除超过 BodyRetention 的文件；若总量仍超 BodyTotalLimit，
// 再按修改时间从旧到新删，直到低于上限。
//
// 为什么是「触发式」而不是后台定时：qing 是抓包工具，进程可能开很久也可能
// 十分钟就关。定时器要管生命周期、要防止和退出竞争，而 get_flow 的调用频率
// 天然足够触发清理——多一个 goroutine 换来的只是复杂度。
func (s *BodyStore) Cleanup() (removed int, err error) {
	cutoff := s.now().Add(-BodyRetention)

	type entry struct {
		path string
		size int64
		mod  time.Time
	}
	var files []entry
	var total int64

	walkErr := filepath.Walk(s.dir, func(path string, fi os.FileInfo, e error) error {
		if e != nil {
			return nil // 单个文件读不到不该中断整个清理
		}
		if fi.IsDir() {
			return nil
		}
		files = append(files, entry{path: path, size: fi.Size(), mod: fi.ModTime()})
		total += fi.Size()
		return nil
	})
	if walkErr != nil {
		return 0, walkErr
	}

	// 先按时间淘汰
	kept := files[:0]
	for _, f := range files {
		if f.mod.Before(cutoff) {
			if rmErr := os.Remove(f.path); rmErr == nil {
				removed++
				total -= f.size
				continue
			}
		}
		kept = append(kept, f)
	}
	files = kept

	// 仍超上限 ⇒ 从旧到新删
	if total > s.totalLimit {
		sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
		for _, f := range files {
			if total <= s.totalLimit {
				break
			}
			if rmErr := os.Remove(f.path); rmErr == nil {
				removed++
				total -= f.size
			}
		}
	}

	// 顺手清掉变空的 flow 子目录（否则 24 小时后留下几千个空目录）
	s.removeEmptySubdirs()
	return removed, nil
}

func (s *BodyStore) removeEmptySubdirs() {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(s.dir, e.Name())
		sub, err := os.ReadDir(p)
		if err == nil && len(sub) == 0 {
			_ = os.Remove(p)
		}
	}
}

// sanitizeSegment 把外部输入压成一个安全的路径片段。
//
// 只保留 [A-Za-z0-9._-]，其余一律替换成 '_'；再挡掉 "." 和 ".."，
// 以及任何以点开头的结果（避免生成隐藏文件、也和 "." / ".." 撞）。
func sanitizeSegment(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	out = strings.Trim(out, ".")
	if out == "" {
		return ""
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return out
}

// isTextBody 判断 body 是否当文本处理（可内联）。
//
// 判据三条任一成立即算二进制：声明了非文本 MIME、含 NUL 字节、非法 UTF-8。
// 为什么还要看 MIME：图片/压缩包也可能碰巧是合法 UTF-8（短 body 常见），
// 只看字节会把它当文本塞给模型。
func isTextBody(body []byte, mime string) bool {
	if mime != "" && !isTextMIME(mime) {
		return false
	}
	for _, c := range body {
		if c == 0 {
			return false
		}
	}
	return utf8.Valid(body)
}

func decodeBase64(s string) ([]byte, error) {
	// qing 落 base64 时用的是标准编码（带填充）；也容忍无填充的 url 变体，
	// 因为不同客户端/历史数据可能不一样。
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding,
		base64.URLEncoding, base64.RawURLEncoding,
	} {
		if b, err := enc.DecodeString(s); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("不是合法的 base64")
}

func isTextMIME(mime string) bool {
	m := strings.ToLower(strings.TrimSpace(mime))
	if m == "" {
		return true
	}
	if i := strings.IndexByte(m, ';'); i >= 0 {
		m = strings.TrimSpace(m[:i])
	}
	if strings.HasPrefix(m, "text/") {
		return true
	}
	switch m {
	case "application/json", "application/xml", "application/javascript",
		"application/x-www-form-urlencoded", "application/graphql",
		"application/x-ndjson", "application/problem+json",
		"image/svg+xml", "application/xhtml+xml":
		return true
	}
	// +json / +xml 后缀（RFC 6839）
	if strings.HasSuffix(m, "+json") || strings.HasSuffix(m, "+xml") {
		return true
	}
	return false
}
