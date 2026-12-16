package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// 思考与正文必须**分流**（早先版本把 reasoning_content 当正文 ⇒ 混在同一个气泡里）。
func TestStreamChatSeparatesReasoning(t *testing.T) {
	srv := newSeqServer(t, []string{
		"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"想\"}}]}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"啊\"}}]}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"content\":\"答\"}}]}\n\n" +
			"data: [DONE]\n\n",
	}, nil)
	defer srv.Close()

	var sawReasoning, sawContent, sawBoth bool
	c := NewClientWith(srv.Client())
	res, err := c.StreamChat(context.Background(), Profile{BaseURL: srv.URL, Model: "m"}, "",
		ChatRequest{Messages: []Message{{Role: RoleUser, Content: "q"}}},
		func(d StreamDelta) {
			if d.Reasoning != "" && d.Content == "" {
				sawReasoning = true
			}
			if d.Content != "" && d.Reasoning == "" {
				sawContent = true
			}
			if d.Content != "" && d.Reasoning != "" {
				sawBoth = true
			}
		})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	if res.Reasoning != "想啊" {
		t.Fatalf("Reasoning = %q", res.Reasoning)
	}
	if res.Content != "答" {
		t.Fatalf("Content = %q（思考不该混进来）", res.Content)
	}
	if !sawReasoning || !sawContent || sawBoth {
		t.Fatalf("增量分流不对: reasoning=%v content=%v both=%v", sawReasoning, sawContent, sawBoth)
	}
}

// agent 层：思考走独立事件 `reasoning`，正文仍走 `delta`。
func TestAgentEmitsReasoningEvent(t *testing.T) {
	srv := newSeqServer(t, []string{
		"data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"thinking...\"}}]}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"content\":\"answer\"}}]}\n\n" +
			"data: [DONE]\n\n",
	}, nil)
	defer srv.Close()

	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), NewRegistry())
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.Emit = col.add
	out, err := r.Run(context.Background(), InitialMessages("s", "", "q"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if ev, ok := col.first(EvReasoning); !ok || !strings.Contains(ev.Content, "thinking") {
		t.Fatalf("缺少 reasoning 事件: %+v", col.types())
	}
	if last := out[len(out)-1]; last.Content != "answer" {
		t.Fatalf("正文被污染: %q", last.Content)
	}
}

func TestParseShellMetaAndLineDelta(t *testing.T) {
	m := parseShellMeta("退出码 3 · 耗时 12ms\nboom")
	if m == nil || m.ExitCode == nil || *m.ExitCode != 3 || m.TimedOut {
		t.Fatalf("shell meta 不对: %+v", m)
	}
	m2 := parseShellMeta("退出码 -1 · 耗时 60000ms（已超时 60s 被中止）\n")
	if m2 == nil || !m2.TimedOut || *m2.ExitCode != -1 {
		t.Fatalf("超时 meta 不对: %+v", m2)
	}
	if parseShellMeta("（无输出）") != nil {
		t.Fatal("无退出码时不该给 meta")
	}

	if lm := parseLineDelta("已修改 a.txt（2 处，+7 -3 行）"); lm == nil || *lm.Added != 7 || *lm.Removed != 3 {
		t.Fatalf("行数 meta 不对: %+v", lm)
	}
	if parseLineDelta("已写入 a.txt（5 字节，+0 -0 行）") == nil {
		t.Fatal("0/0 也要给 meta")
	}
	if parseLineDelta("无关文本") != nil {
		t.Fatal("无关文本不该给 meta")
	}

	// lineDelta 本身（与 compactDiff 同口径）
	a, r := lineDelta("x\ny\nz\n", "x\nY\nz\n")
	if a != 1 || r != 1 {
		t.Fatalf("lineDelta = +%d -%d", a, r)
	}
	if a2, r2 := lineDelta("same", "same"); a2 != 0 || r2 != 0 {
		t.Fatalf("无变化应为 0/0，得到 +%d -%d", a2, r2)
	}
}

// 工具事件要带**耗时**与**元信息**。
func TestToolEndCarriesDurationAndMeta(t *testing.T) {
	srv := newSeqServer(t, []string{
		sseToolCall("c1", "shell", `{"command":"exit /b 3"}`),
		sseText("done"),
	}, nil)
	defer srv.Close()

	reg := NewRegistry()
	reg.Add(Tool{
		Name: "shell", Description: "d",
		Run: func(context.Context, json.RawMessage) (string, error) {
			return "退出码 3 · 耗时 1ms\nboom", nil
		},
		Meta: func(_ json.RawMessage, result string) *ToolMeta { return parseShellMeta(result) },
	})
	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), reg)
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.Permission = PermFull
	r.Emit = col.add
	if _, err := r.Run(context.Background(), InitialMessages("s", "", "q")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	ev, ok := col.first(EvToolEnd)
	if !ok {
		t.Fatalf("缺 tool_end: %v", col.types())
	}
	if ev.Meta == nil || ev.Meta.ExitCode == nil || *ev.Meta.ExitCode != 3 {
		t.Fatalf("tool_end 缺 meta: %+v", ev)
	}
	// 耗时字段存在（≥0 且已序列化到 JSON）
	b, _ := json.Marshal(ev)
	if !strings.Contains(string(b), "durationMs") {
		t.Fatalf("tool_end 未带耗时: %s", b)
	}
}

// `failed` 由后端判定：只读拒绝 / 非零退出码 / 执行出错 ⇒ true；成功 ⇒ false。
func TestToolEndMarksFailed(t *testing.T) {
	run := func(perm string, tool Tool, frames []string) Event {
		srv := newSeqServer(t, frames, nil)
		defer srv.Close()
		reg := NewRegistry()
		reg.Add(tool)
		col := &collector{}
		r := NewRunner(NewClientWith(srv.Client()), reg)
		r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
		r.Permission = perm
		r.Emit = col.add
		_, _ = r.Run(context.Background(), InitialMessages("s", "", "q"))
		ev, _ := col.first(EvToolEnd)
		return ev
	}

	okTool := Tool{Name: "w", Mutating: true, Run: func(context.Context, json.RawMessage) (string, error) {
		return "已写入（3 字节，+1 -0 行）", nil
	}, Meta: func(_ json.RawMessage, r string) *ToolMeta { return parseLineDelta(r) }}
	if ev := run(PermReadOnly, okTool, []string{sseToolCall("c1", "w", `{}`), sseText("ok")}); !ev.Failed {
		t.Fatalf("只读拒绝应 Failed: %+v", ev)
	}
	if ev := run(PermFull, okTool, []string{sseToolCall("c1", "w", `{}`), sseText("ok")}); ev.Failed {
		t.Fatalf("成功不该 Failed: %+v", ev)
	}
	shTool := Tool{Name: "shell", Mutating: true, Run: func(context.Context, json.RawMessage) (string, error) {
		return "退出码 3 · 耗时 1ms\nboom", nil
	}, Meta: func(_ json.RawMessage, r string) *ToolMeta { return parseShellMeta(r) }}
	if ev := run(PermFull, shTool, []string{sseToolCall("c1", "shell", `{"command":"exit /b 3"}`), sseText("ok")}); !ev.Failed {
		t.Fatalf("非零退出码应 Failed: %+v", ev)
	}
	errTool := Tool{Name: "w", Mutating: true, Run: func(context.Context, json.RawMessage) (string, error) {
		return "", errString("boom")
	}}
	if ev := run(PermFull, errTool, []string{sseToolCall("c1", "w", `{}`), sseText("ok")}); !ev.Failed {
		t.Fatalf("执行出错应 Failed: %+v", ev)
	}
}
