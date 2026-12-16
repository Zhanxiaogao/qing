package ai

// 工具注册表。
//
// 每个工具自描述：名字 / 说明 / JSON Schema / 是否「会改状态」（Mutating）。
// 【会改状态】是本工程权限三档的判据来源：只读档遇到 Mutating 工具直接拒绝，
// 授权档遇到 Mutating 工具先弹审批卡。只读工具永远放行。
//
// 为什么工具实现放在注册表回调里、而不是一堆 if-else：
// 新增工具 = 注册一条，权限/审批/截断/事件广播这些公共逻辑在 agent 循环里只写一遍。

import (
	"context"
	"encoding/json"
	"sort"
)

// Tool 是一个可被模型调用的工具。
type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any
	// Mutating 为真表示这个工具会改变外部状态（写文件 / 执行命令 / 改 qing 配置）。
	Mutating bool
	// MutatingFromArgs 用于「同一个工具里有的 action 会改状态、有的不会」的情形
	// （如 capture_control：status 只读、start/clear 改状态）。给了它就按它的返回值判定。
	MutatingFromArgs func(args json.RawMessage) bool
	// Run 执行工具。返回的字符串会作为工具结果喂回模型（会被 ToolOutputLimit 截断）。
	Run func(ctx context.Context, args json.RawMessage) (string, error)
	// Scope 返回「始终允许」的匹配键（默认用工具名）。它应当包含本次调用的目标
	// （例如文件路径 / 命令首词），这样「始终允许」只对同一工具 + 同一目标生效。
	Scope func(args json.RawMessage) string
	// Paths 返回本此调用触及的本地路径（用于「越界写」判定，见 agent 的权限决策）。
	Paths func(args json.RawMessage) []string
	// Preview 返回一段给**用户审批时看的预览**（如文件改动的紧凑 diff / 命令原文）。
	// 它只用于展示，不喂给模型（模型看到的是 Run 的返回值）。
	Preview func(args json.RawMessage) string
	// Meta 从（**未截断的**）结果文本里提取结构化元信息（退出码 / ±行数…），给 UI 显示。
	// ⚠ 约定：返回文本里要含**稳定的机器可读片段**（如 `退出码 0`、`+12 -3 行`），
	// 本函数只做解析 ⇒ 纯函数、可单测。
	Meta func(args json.RawMessage, result string) *ToolMeta
}

// Registry 是工具集合。
type Registry struct {
	tools map[string]*Tool
}

// NewRegistry 构造空注册表。
func NewRegistry() *Registry { return &Registry{tools: map[string]*Tool{}} }

// Add 注册一个工具（同名覆盖）。
func (r *Registry) Add(t Tool) {
	if r.tools == nil {
		r.tools = map[string]*Tool{}
	}
	cp := t
	r.tools[t.Name] = &cp
}

// Get 取工具。
func (r *Registry) Get(name string) (*Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// Len 是工具数。
func (r *Registry) Len() int { return len(r.tools) }

// Names 返回排序后的工具名（供日志 / 断言用，顺序稳定）。
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.tools))
	for n := range r.tools {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Defs 返回给模型的工具声明（顺序稳定）。
func (r *Registry) Defs() []ToolDef {
	names := r.Names()
	out := make([]ToolDef, 0, len(names))
	for _, n := range names {
		t := r.tools[n]
		params := t.Parameters
		if params == nil {
			params = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		out = append(out, ToolDef{
			Type: "function",
			Function: ToolSchema{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  params,
			},
		})
	}
	return out
}

// ToolResultLimit 截断工具输出（保留头尾，中间标注省略了多少字节）。
func ToolResultLimit(s string, limit int) string {
	if limit <= 0 || len(s) <= limit {
		return s
	}
	head := limit * 3 / 4
	tail := limit - head
	return s[:head] +
		"\n…[输出过长，已省略 " + itoa(len(s)-limit) + " 字节]…\n" +
		s[len(s)-tail:]
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
