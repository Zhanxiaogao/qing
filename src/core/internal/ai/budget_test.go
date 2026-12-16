package ai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEstimateTokens(t *testing.T) {
	if EstimateTokens("") != 0 {
		t.Fatal("空串应为 0")
	}
	// ASCII 约 4 字符/token
	ascii := EstimateTokens(strings.Repeat("a", 4000))
	if ascii < 800 || ascii > 1400 {
		t.Fatalf("ASCII 估算偏离太远: %d", ascii)
	}
	// CJK 约 1.5 字符/token ⇒ 同样字符数应明显更高
	cjk := EstimateTokens(strings.Repeat("中", 4000))
	if cjk <= ascii {
		t.Fatalf("CJK 应比 ASCII 更贵: cjk=%d ascii=%d", cjk, ascii)
	}
}

// 预算充足时不该动任何消息。
func TestTrimMessagesNoopWithinBudget(t *testing.T) {
	msgs := []Message{{Role: RoleSystem, Content: "s"}, {Role: RoleUser, Content: "hi"}}
	out, st := TrimMessages(msgs, 100000)
	if st.Trimmed || len(out) != 2 {
		t.Fatalf("不应裁剪: %+v %+v", st, out)
	}
}

// 第一步：旧工具结果被缩短，且**最近的消息不动**。
func TestTrimShrinksOldToolResults(t *testing.T) {
	big := strings.Repeat("x", 40000)
	msgs := []Message{
		{Role: RoleSystem, Content: "sys"},
		{Role: RoleUser, Content: "q1"},
		{Role: RoleAssistant, Content: "", ToolCalls: []ToolCall{{ID: "1", Function: ToolCallFunction{Name: "read_file", Arguments: "{}"}}}},
		{Role: RoleTool, ToolCallID: "1", Name: "read_file", Content: big},
		{Role: RoleAssistant, Content: "a1"},
		// 最近 6 条（保底不裁剪）
		{Role: RoleUser, Content: "q2"},
		{Role: RoleAssistant, Content: "a2"},
		{Role: RoleUser, Content: "q3"},
		{Role: RoleAssistant, Content: "a3"},
		{Role: RoleUser, Content: "q4"},
		{Role: RoleAssistant, Content: "a4"},
	}
	out, st := TrimMessages(msgs, 3000)
	if !st.Trimmed || st.Shrunk == 0 {
		t.Fatalf("应缩短旧工具结果: %+v", st)
	}
	if !strings.Contains(out[3].Content, trimShrinkMarker) {
		t.Fatalf("旧工具结果未被标记: %q", out[3].Content[:80])
	}
	if len(out) != len(msgs) {
		t.Fatalf("这一步不该丢消息: %d vs %d", len(out), len(msgs))
	}
	// 最近的对话必须原样保留
	if out[len(out)-1].Content != "a4" || out[len(out)-2].Content != "q4" {
		t.Fatalf("最近消息被动了: %+v", out[len(out)-2:])
	}
}

// 第二步：仍超预算 ⇒ 从最旧丢「整组」，且不留孤儿 tool 消息。
func TestTrimDropsOldGroupsWithoutOrphanTools(t *testing.T) {
	big := strings.Repeat("y", 60000)
	var msgs []Message
	msgs = append(msgs, Message{Role: RoleSystem, Content: "sys"})
	for i := 0; i < 6; i++ {
		id := string(rune('a' + i))
		msgs = append(msgs,
			Message{Role: RoleUser, Content: "ask-" + id},
			Message{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: id, Function: ToolCallFunction{Name: "read_file"}}}},
			Message{Role: RoleTool, ToolCallID: id, Content: big},
		)
	}
	out, st := TrimMessages(msgs, 4000)
	if !st.Trimmed || st.Dropped == 0 {
		t.Fatalf("应发生丢弃: %+v", st)
	}
	if out[0].Role != RoleSystem || out[0].Content != "sys" {
		t.Fatal("system 必须保留在首位")
	}
	// 不含孤儿 tool 消息：每条 tool 之前必须能找到带该 id 的 assistant
	seen := map[string]bool{}
	for _, m := range out {
		if m.Role == RoleAssistant {
			for _, tc := range m.ToolCalls {
				seen[tc.ID] = true
			}
		}
		if m.Role == RoleTool && !seen[m.ToolCallID] {
			t.Fatalf("出现孤儿 tool 消息 %q ⇒ provider 会报 tool_call_id 不匹配", m.ToolCallID)
		}
	}
	if msgs[0].Content != "sys" {
		t.Fatal("入参被就地修改了（必须返回新切片）")
	}
}

func TestGroupMessagesKeepsToolPairs(t *testing.T) {
	msgs := []Message{
		{Role: RoleUser, Content: "u"},
		{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: "1"}}},
		{Role: RoleTool, ToolCallID: "1"},
		{Role: RoleTool, ToolCallID: "1"},
		{Role: RoleAssistant, Content: "done"},
	}
	gs := groupMessages(msgs)
	if len(gs) != 3 || len(gs[1]) != 3 {
		t.Fatalf("分组不对: %d 组，第二组 %d 条", len(gs), len(gs[1]))
	}
}

func TestLooksLikeContextTooLong(t *testing.T) {
	cases := map[string]bool{
		"模型接口返回 400: This model's maximum context length is 128000 tokens": true,
		"prompt is too long":            true,
		"模型接口返回 413: request too large": true,
		"模型接口返回 401: bad key":           false,
		"network timeout":               false,
	}
	for msg, want := range cases {
		if got := LooksLikeContextTooLong(errString(msg)); got != want {
			t.Fatalf("%q → %v，want %v", msg, got, want)
		}
	}
	if LooksLikeContextTooLong(nil) {
		t.Fatal("nil 不该命中")
	}
}

type errString string

func (e errString) Error() string { return string(e) }

var _ = json.Marshal
