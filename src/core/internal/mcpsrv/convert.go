// Package mcpsrv 把 qing 已有的工具能力（internal/ai 的 Registry）暴露为
// Model Context Protocol（MCP）server，供 Cursor / Claude Code / VS Code 等
// 外部 AI 客户端调用。
//
// 数据转换设计边界：
// - 只做 Streamable HTTP 传输。
// 不做 stdio：qing 是单实例 + 端口写死，起第二个内核做子进程必然冲突。
// - 工具定义直接复用 ai.Tool（Parameters 本身就是合法 JSON Schema），
// 不另写一套，避免双真源漂移。
// - 暴露哪些工具由调用方（uisrv）显式列白名单，本包不做「全量透传」——
// 内置 agent 的 fs/shell 特权工具绝不能泄漏给外部客户端。
// - 鉴权：Bearer token（DPAPI 加密落盘由调用方负责），端点默认关闭。
package mcpsrv

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"qing/core/internal/ai"
)

// ToolPrefix 是暴露给外部客户端的工具名前缀。
//
// 为什么要加：MCP 客户端通常同时挂多个 server，`replay`、`list` 这类通用名
// 极易与别的 server 撞名（撞了客户端的表现是丢工具或标歧义）；加前缀还能
// 让人一眼看出这是哪个 server 提供的。
const ToolPrefix = "qing_"

// ExposedTool 是一个「对外暴露」的工具：底层 ai.Tool + 它的 MCP 名字。
type ExposedTool struct {
	// MCPName 是对外名字（含 ToolPrefix），例如 qing_replay。
	MCPName string
	// Tool 是底层实现，直接来自 ai.Registry。
	Tool *ai.Tool
}

// ToMCPTool 把 ai.Tool 映射成 SDK 的 mcp.Tool。
//
// 能这么薄的原因（2026-10 实测确认）：SDK 的 Server.AddTool 有**非泛型**版本，
// mcp.Tool.InputSchema 是 any，可以直接吃 map[string]any——也就是
// ai.Tool.Parameters 原样塞进去就是合法 JSON Schema，不需要泛型反射，
// 也不需要把 JSON Schema 翻译成 Go struct。
func ToMCPTool(mcpName string, t *ai.Tool) *mcp.Tool {
	ro := !isMutating(t, nil)
	out := &mcp.Tool{
		Name:        mcpName,
		Title:       t.Name,
		Description: t.Description,
		InputSchema: t.Parameters,
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint: ro,
			// 这些工具都是「可撤销 / 可恢复」的：规则能删、抓包能再开、
			// 重放不改本机状态。所以 DestructiveHint=false 是准确描述，
			// 而默认值 true 会让客户端弹出「这个工具可能破坏数据」的吓人警告。
			DestructiveHint: boolPtr(false),
			// 看一眼就够、不会因为重复调用产生额外效果的有两类：
			// 只读工具，以及 crud 的 list（但 list 是 action 参数，无法静态判定）。
			// 保守取 false（默认语义：重复调用可能有额外效果），
			// 只对确定只读的工具给 true。
			IdempotentHint: ro,
			// 全部工具都在本进程内操作抓包数据，不访问「开放世界」。
			OpenWorldHint: boolPtr(false),
		},
	}
	return out
}

// isMutating 判定一次调用是否会改状态。
//
// 与 ai.Runner.execTool / CallTool 的判定口径保持一致：优先 MutatingFromArgs
// （同一工具里有的 action 只读、有的会改），没有再退回 Mutating。
//
// args == nil 表示「没有具体调用上下文」（只做静态标注，如 MCP 的
// ToolAnnotations）。这种情况下只要工具声明了 MutatingFromArgs，就必须按
// **可能改状态**处理——因为在 tools/list 里把它标成只读，会让客户端跳过
// 自己的确认流程（实测踩过：capture_control 的 Mutating 是 false、改状态
// 由 MutatingFromArgs 表达，按 Mutating 判就会误标只读）。
func isMutating(t *ai.Tool, args json.RawMessage) bool {
	if t == nil {
		return false
	}
	if args == nil {
		return t.Mutating || t.MutatingFromArgs != nil
	}
	if t.MutatingFromArgs != nil {
		return t.MutatingFromArgs(args)
	}
	return t.Mutating
}

// CallResultOf 把工具返回的纯文本包成 MCP 的 CallToolResult。
//
// 为什么不用 StructuredContent：qing 的工具一律返回「给人看的文本」
// （内置 agent 就是这么消费的），套一层结构化反而要双重维护。
// 错误也走 Content + IsError（SDK 文档明确要求：工具自身的错误要能被
// 模型看见并自我纠正，不能用协议级 error 响应）。
func CallResultOf(text string, err error) *mcp.CallToolResult {
	if err != nil {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: "执行出错：" + err.Error()}},
			IsError: true,
		}
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
}

// ToolNames 返回按名字排序的工具名（SDK 的 tools/list 本身也按名字字典序
// 返回——2026-10 实测确认，不是注册顺序）。断言和日志都用它，保证顺序稳定。
func ToolNames(tools []ExposedTool) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.MCPName)
	}
	sort.Strings(out)
	return out
}

// ValidateTools 检查要暴露的工具集合是否合法。
//
// 这些检查都对应真实会出事的点：
// - 名字必须带前缀：否则撞名（见 ToolPrefix 注释）。
// - 名字不能重复：SDK 的 AddTool 同名会静默覆盖，最后一个赢，很难查。
// - Parameters 必须是 object 类型的 JSON Schema：SDK 不校验（非泛型入口
// 原样透传），客户端拿到非法 schema 会直接拒绝加载整套工具。
func ValidateTools(tools []ExposedTool) error {
	if len(tools) == 0 {
		return fmt.Errorf("mcpsrv: 没有要暴露的工具")
	}
	seen := make(map[string]bool, len(tools))
	for _, t := range tools {
		if t.Tool == nil {
			return fmt.Errorf("mcpsrv: 工具 %q 的 Tool 为 nil", t.MCPName)
		}
		if len(t.MCPName) <= len(ToolPrefix) || t.MCPName[:len(ToolPrefix)] != ToolPrefix {
			return fmt.Errorf("mcpsrv: 工具名 %q 必须以 %q 开头", t.MCPName, ToolPrefix)
		}
		if seen[t.MCPName] {
			return fmt.Errorf("mcpsrv: 工具名 %q 重复", t.MCPName)
		}
		seen[t.MCPName] = true
		if err := validateSchema(t.MCPName, t.Tool.Parameters); err != nil {
			return err
		}
	}
	return nil
}

func validateSchema(name string, schema map[string]any) error {
	if schema == nil {
		return fmt.Errorf("mcpsrv: 工具 %q 没有 Parameters（客户端会拒绝加载整个 tools/list）", name)
	}
	typ, _ := schema["type"].(string)
	if typ != "object" {
		return fmt.Errorf("mcpsrv: 工具 %q 的 Parameters.type 必须是 object，实际 %q", name, typ)
	}
	return nil
}

func boolPtr(b bool) *bool { return &b }
