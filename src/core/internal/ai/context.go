package ai

// 会话上下文构造（SPEC §4）。
//
// 把选中的抓包会话压成*精简但可读*的文本块喂给模型：
// - 元信息（方法 / URL / 状态 / 协议 / 大小 / 耗时 / 时间）一条不落；
// - 关键头（Host / UA / Content-Type / Cookie 等）逐个列出；
// - 正文按 bodyLimit 截断，超出明确标注，用户想看全文走「展开」再单独注入。
//
// 这里刻意**不**做字段级裁剪的智能选择 —— 先用「固定形状 + 截断」把 token 成本钉死，
// 需要更省的时候再在设置里调 bodyLimit / 少选几条会话。

import (
	"fmt"
	"strings"
)

// HeaderKV 是有序的一个请求/响应头。
type HeaderKV struct {
	Name  string
	Value string
}

// SessionView 是喂给模型的单条会话视图（由 uisrv 从 proxy.Flow 映射而来，
// 这样 internal/ai 不必依赖 internal/proxy）。
type SessionView struct {
	ID          string
	Method      string
	URL         string
	StatusCode  int
	StatusText  string
	Protocol    string
	ReqSize     int
	RespSize    int
	DurationMs  int64
	StartTime   string
	ReqHeaders  []HeaderKV
	RespHeaders []HeaderKV
	ReqBody     string
	RespBody    string
	Note        string
	Err         string
}

// 正文截断标记的固定文案（断言会核对它）。
const truncMark = "[已截断]"

// 关键头的优先展示顺序（其余按原顺序补在后面，最多再补 8 个）。
var keyHeaderOrder = []string{
	"host", "user-agent", "content-type", "content-length",
	"cookie", "authorization", "accept", "origin", "referer",
	"set-cookie", "cache-control", "location",
}

// FormatSession 把一条会话格式化成文本块。bodyLimit<=0 表示不截断正文。
func FormatSession(v SessionView, bodyLimit int) string {
	var b strings.Builder
	title := strings.TrimSpace(v.Method + " " + v.URL)
	fmt.Fprintf(&b, "### %s\n", title)
	status := strings.TrimSpace(fmt.Sprintf("%d %s", v.StatusCode, v.StatusText))
	fmt.Fprintf(&b, "- 状态: %s", status)
	if v.Protocol != "" {
		fmt.Fprintf(&b, " · 协议: %s", v.Protocol)
	}
	fmt.Fprintf(&b, " · 大小: %s / %s", humanBytes(v.ReqSize), humanBytes(v.RespSize))
	if v.DurationMs > 0 {
		fmt.Fprintf(&b, " · 耗时: %dms", v.DurationMs)
	}
	if v.StartTime != "" {
		fmt.Fprintf(&b, " · 时间: %s", v.StartTime)
	}
	fmt.Fprintf(&b, "\n")

	if v.Err != "" {
		fmt.Fprintf(&b, "- 错误: %s\n", v.Err)
	}
	if v.Note != "" {
		fmt.Fprintf(&b, "- 备注: %s\n", v.Note)
	}
	writeHeaders(&b, "请求头", v.ReqHeaders)
	if s := truncBody(v.ReqBody, bodyLimit); s != "" {
		fmt.Fprintf(&b, "请求体:\n```\n%s\n```\n", s)
	}
	writeHeaders(&b, "响应头", v.RespHeaders)
	if s := truncBody(v.RespBody, bodyLimit); s != "" {
		fmt.Fprintf(&b, "响应体:\n```\n%s\n```\n", s)
	}
	return b.String()
}

// FormatSessions 把多条会话合成一个上下文块。
func FormatSessions(views []SessionView, bodyLimit int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "我选中了 %d 条会话（供你分析）：\n\n", len(views))
	for i, v := range views {
		fmt.Fprintf(&b, "【会话 %d/%d】\n", i+1, len(views))
		b.WriteString(FormatSession(v, bodyLimit))
		b.WriteString("\n")
	}
	return b.String()
}

func writeHeaders(b *strings.Builder, label string, hs []HeaderKV) {
	if len(hs) == 0 {
		return
	}
	order := make([]HeaderKV, 0, len(hs))
	seen := map[int]bool{}
	for _, want := range keyHeaderOrder {
		for i, h := range hs {
			if seen[i] {
				continue
			}
			if strings.EqualFold(h.Name, want) {
				order = append(order, h)
				seen[i] = true
			}
		}
	}
	extra := 0
	for i, h := range hs {
		if seen[i] {
			continue
		}
		if extra >= 8 {
			break
		}
		order = append(order, h)
		extra++
	}
	parts := make([]string, 0, len(order))
	for _, h := range order {
		parts = append(parts, h.Name+": "+oneLine(h.Value))
	}
	fmt.Fprintf(b, "- %s: %s\n", label, strings.Join(parts, " | "))
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}

func truncBody(s string, limit int) string {
	if s == "" {
		return ""
	}
	if limit > 0 && len(s) > limit {
		return s[:limit] + "\n" + truncMark + fmt.Sprintf("（原 %d 字节，仅显示前 %d）", len(s), limit)
	}
	return s
}

func humanBytes(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%dB", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1fKB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1fMB", float64(n)/(1024*1024))
	}
}
