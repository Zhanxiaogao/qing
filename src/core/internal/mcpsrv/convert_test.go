package mcpsrv

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"qing/core/internal/ai"
)

// 造一个形状与真实工具一致的 ai.Tool（Parameters 是标准 JSON Schema）。
func testTool(name string, mutating bool) ai.Tool {
	return ai.Tool{
		Name:        name,
		Description: "测试工具 " + name,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"flowId": map[string]any{"type": "string"},
			},
		},
		Mutating: mutating,
		Run: func(context.Context, json.RawMessage) (string, error) {
			return "ok", nil
		},
	}
}

// SPEC §8.1 U1：工具名带 qing_ 前缀，ReadOnlyHint 与 Mutating 相反。
func TestToMCPTool_SpecU1PrefixAndReadOnly(t *testing.T) {
	ro := testTool("list_flows", false)
	mt := testTool("replay", true)

	roTool := ToMCPTool(ToolPrefix+"list_flows", &ro)
	mtTool := ToMCPTool(ToolPrefix+"replay", &mt)

	if roTool.Name != "qing_list_flows" {
		t.Fatalf("名字 = %q，want qing_list_flows", roTool.Name)
	}
	if roTool.Annotations == nil || !roTool.Annotations.ReadOnlyHint {
		t.Fatal("只读工具的 ReadOnlyHint 应为 true")
	}
	if mtTool.Annotations == nil || mtTool.Annotations.ReadOnlyHint {
		t.Fatal("写工具的 ReadOnlyHint 应为 false")
	}
	// schema 必须原样透传（不翻译成 Go struct）
	if roTool.InputSchema == nil {
		t.Fatal("InputSchema 不能为 nil")
	}
	m, ok := roTool.InputSchema.(map[string]any)
	if !ok {
		t.Fatalf("InputSchema 类型 = %T，want map[string]any", roTool.InputSchema)
	}
	if m["type"] != "object" {
		t.Fatalf("InputSchema.type = %v，want object", m["type"])
	}
}

// MutatingFromArgs 优先于 Mutating：capture_control 的 status 只读、pause 会改。
func TestIsMutating_PrefersFromArgs(t *testing.T) {
	var captured []json.RawMessage
	tl := ai.Tool{
		Name:     "capture_control",
		Mutating: true,
		MutatingFromArgs: func(args json.RawMessage) bool {
			captured = append(captured, args)
			var in struct {
				Action string `json:"action"`
			}
			_ = json.Unmarshal(args, &in)
			return in.Action != "status"
		},
	}
	if !isMutating(&tl, json.RawMessage(`{"action":"pause"}`)) {
		t.Fatal("pause 应判为 mutating")
	}
	if isMutating(&tl, json.RawMessage(`{"action":"status"}`)) {
		t.Fatal("status 不应判为 mutating")
	}
	// 无 args 上下文（静态标注）⇒ 保守按「可能改状态」处理。
	// 这是实测踩过的坑：capture_control 的 Mutating=false、改状态由
	// MutatingFromArgs 表达，按 Mutating 判会把它误标成只读。
	if !isMutating(&tl, nil) {
		t.Fatal("args=nil 时应保守判为 mutating=true")
	}
}

// 静态标注：声明了 MutatingFromArgs 的工具必须标成写（即便 Mutating=false）。
func TestToMCPTool_MutatingFromArgsToolIsNotReadOnly(t *testing.T) {
	tl := ai.Tool{
		Name:     "capture_control",
		Mutating: false, // 真实情况就是这样
		MutatingFromArgs: func(json.RawMessage) bool {
			return true
		},
		Parameters: map[string]any{"type": "object"},
	}
	out := ToMCPTool("qing_capture_control", &tl)
	if out.Annotations.ReadOnlyHint {
		t.Fatal("有 MutatingFromArgs 的工具不能标 readOnly（会让客户端跳过确认）")
	}
}

// SPEC §8.1 U1 的守卫：ValidateTools 必须挡住会静默出错的配置。
func TestValidateTools_RejectsBadConfig(t *testing.T) {
	good := func() []ExposedTool {
		a, b := testTool("list_flows", false), testTool("replay", true)
		return []ExposedTool{
			{MCPName: "qing_list_flows", Tool: &a},
			{MCPName: "qing_replay", Tool: &b},
		}
	}

	cases := []struct {
		name  string
		tools func() []ExposedTool
		want  string
	}{
		{
			name:  "空集合",
			tools: func() []ExposedTool { return nil },
			want:  "没有要暴露的工具",
		},
		{
			name: "缺前缀",
			tools: func() []ExposedTool {
				a := testTool("x", false)
				return []ExposedTool{{MCPName: "list_flows", Tool: &a}}
			},
			want: "必须以",
		},
		{
			name: "重名（SDK 会静默覆盖）",
			tools: func() []ExposedTool {
				a := testTool("a", false)
				b := testTool("b", false)
				return []ExposedTool{
					{MCPName: "qing_x", Tool: &a},
					{MCPName: "qing_x", Tool: &b},
				}
			},
			want: "重复",
		},
		{
			name: "Parameters 为 nil（客户端会拒绝整个 list）",
			tools: func() []ExposedTool {
				a := testTool("a", false)
				a.Parameters = nil
				return []ExposedTool{{MCPName: "qing_a", Tool: &a}}
			},
			want: "没有 Parameters",
		},
		{
			name: "schema type 不是 object",
			tools: func() []ExposedTool {
				a := testTool("a", false)
				a.Parameters = map[string]any{"type": "string"}
				return []ExposedTool{{MCPName: "qing_a", Tool: &a}}
			},
			want: "必须是 object",
		},
		{
			name: "Tool 为 nil",
			tools: func() []ExposedTool {
				return []ExposedTool{{MCPName: "qing_a", Tool: nil}}
			},
			want: "为 nil",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateTools(c.tools())
			if err == nil {
				t.Fatalf("应报错（%s），实际通过", c.want)
			}
			if !contains(err.Error(), c.want) {
				t.Fatalf("错误信息 = %q，应包含 %q", err.Error(), c.want)
			}
		})
	}

	if err := ValidateTools(good()); err != nil {
		t.Fatalf("合法配置不该报错：%v", err)
	}
}

// ToolNames 必须稳定有序（SDK 的 tools/list 也是字典序）。
func TestToolNames_Sorted(t *testing.T) {
	a, b, c := testTool("b", false), testTool("a", false), testTool("c", true)
	got := ToolNames([]ExposedTool{
		{MCPName: "qing_list_flows", Tool: &a},
		{MCPName: "qing_get_flow", Tool: &b},
		{MCPName: "qing_replay", Tool: &c},
	})
	want := []string{"qing_get_flow", "qing_list_flows", "qing_replay"}
	if len(got) != len(want) {
		t.Fatalf("长度 = %d，want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 个 = %q，want %q（应字典序）", i, got[i], want[i])
		}
	}
}

// CallResultOf：工具错误必须走 Content+IsError，不能用协议级错误。
func TestCallResultOf(t *testing.T) {
	ok := CallResultOf("hello", nil)
	if ok.IsError {
		t.Fatal("正常结果 IsError 应为 false")
	}
	if len(ok.Content) != 1 {
		t.Fatalf("Content 长度 = %d，want 1", len(ok.Content))
	}

	bad := CallResultOf("", errString("boom"))
	if !bad.IsError {
		t.Fatal("错误结果 IsError 应为 true")
	}
	if !contains(textOfResult(bad), "boom") {
		t.Fatalf("错误内容应含原因，实际 %q", textOfResult(bad))
	}
}

// textOfResult 从 CallToolResult 里取纯文本（测试用）。
func textOfResult(r *mcp.CallToolResult) string {
	var out []byte
	for _, c := range r.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			out = append(out, tc.Text...)
		}
	}
	return string(out)
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

type errString string

func (e errString) Error() string { return string(e) }
