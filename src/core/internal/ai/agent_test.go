package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// seqServer 按调用次序返回预置的 SSE 帧；超出则重复最后一组。
// 同时把每次请求体记录下来，供断言检查（例如文本协议下不应带 tools）。
type seqServer struct {
	*httptest.Server
	mu       sync.Mutex
	bodies   []map[string]any
	statuses []int
}

func newSeqServer(t *testing.T, responses []string, statuses []int) *seqServer {
	t.Helper()
	s := &seqServer{}
	idx := 0
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		s.mu.Lock()
		s.bodies = append(s.bodies, m)
		i := idx
		if i >= len(responses) {
			i = len(responses) - 1
		}
		st := 200
		if i < len(statuses) && statuses[i] != 0 {
			st = statuses[i]
		}
		idx++
		s.mu.Unlock()

		if st != 200 {
			w.WriteHeader(st)
			_, _ = io.WriteString(w, `{"error":{"message":"tools unsupported"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, responses[i])
	}))
	return s
}

func (s *seqServer) request(i int) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i < len(s.bodies) {
		return s.bodies[i]
	}
	return nil
}

func sseText(txt string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": txt}}}})
	return "data: " + string(b) + "\n\ndata: [DONE]\n\n"
}

func sseToolCall(id, name, args string) string {
	frame := map[string]any{"choices": []any{map[string]any{"delta": map[string]any{
		"tool_calls": []any{map[string]any{"index": 0, "id": id, "function": map[string]any{"name": name, "arguments": args}}},
	}, "finish_reason": "tool_calls"}}}
	b, _ := json.Marshal(frame)
	return "data: " + string(b) + "\n\ndata: [DONE]\n\n"
}

// collector 线程安全地收集事件。
type collector struct {
	mu     sync.Mutex
	events []Event
}

func (c *collector) add(e Event) {
	c.mu.Lock()
	c.events = append(c.events, e)
	c.mu.Unlock()
}

func (c *collector) types() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.events))
	for _, e := range c.events {
		out = append(out, e.Type)
	}
	return out
}

func (c *collector) first(t string) (Event, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.events {
		if e.Type == t {
			return e, true
		}
	}
	return Event{}, false
}

// 纯文本回答：无工具调用，一次收尾。
func TestAgentPlainAnswer(t *testing.T) {
	srv := newSeqServer(t, []string{sseText("你好")}, nil)
	defer srv.Close()
	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), NewRegistry())
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.Emit = col.add

	hist := InitialMessages("sys", "ctx", "问")
	out, err := r.Run(context.Background(), hist)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(out) != 3 || out[2].Role != RoleAssistant || out[2].Content != "你好" {
		t.Fatalf("历史不对: %+v", out)
	}
	if _, ok := col.first(EvDone); !ok {
		t.Fatalf("缺少 done 事件: %v", col.types())
	}
}

// 只读档：Mutating 工具必须被拒，且工具函数绝不被调用。
func TestAgentReadOnlyDeniesMutatingTool(t *testing.T) {
	srv := newSeqServer(t, []string{
		sseToolCall("c1", "danger", `{}`),
		sseText("完成"),
	}, nil)
	defer srv.Close()

	ran := false
	reg := NewRegistry()
	reg.Add(Tool{Name: "danger", Description: "d", Mutating: true, Run: func(context.Context, json.RawMessage) (string, error) {
		ran = true
		return "should not run", nil
	}})

	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), reg)
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.Permission = PermReadOnly
	r.Emit = col.add

	out, err := r.Run(context.Background(), InitialMessages("s", "", "q"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if ran {
		t.Fatal("只读档下工具不应被执行")
	}
	// 第二条 tool 消息应说明被拒。
	if len(out) < 4 {
		t.Fatalf("历史过短: %+v", out)
	}
	toolMsg := out[3]
	if toolMsg.Role != RoleTool || !strings.Contains(toolMsg.Content, "只读") {
		t.Fatalf("拒绝说明缺失: %+v", toolMsg)
	}
	if _, ok := col.first(EvApproval); ok {
		t.Fatal("只读档不应弹审批")
	}
}

// 授权档：Mutating 工具先弹审批；批准后执行。
func TestAgentApproveFlow(t *testing.T) {
	srv := newSeqServer(t, []string{
		sseToolCall("c1", "danger", `{"x":1}`),
		sseText("完成"),
	}, nil)
	defer srv.Close()

	reg := NewRegistry()
	reg.Add(Tool{Name: "danger", Description: "d", Mutating: true, Run: func(context.Context, json.RawMessage) (string, error) {
		return "已执行", nil
	}})

	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), reg)
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.Permission = PermApprove
	r.ApprovalTimeout = 5 * time.Second
	r.Emit = col.add

	go func() {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if e, ok := col.first(EvApproval); ok {
				r.ResolveApproval(e.RequestID, true, false)
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()

	out, err := r.Run(context.Background(), InitialMessages("s", "", "q"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(out) < 4 || !strings.Contains(out[3].Content, "已执行") {
		t.Fatalf("工具结果未回填: %+v", out)
	}
}

// 授权档 + 拒绝：结果里注明被跳过。
func TestAgentApproveRejected(t *testing.T) {
	srv := newSeqServer(t, []string{sseToolCall("c1", "danger", `{}`), sseText("ok")}, nil)
	defer srv.Close()
	reg := NewRegistry()
	reg.Add(Tool{Name: "danger", Mutating: true, Run: func(context.Context, json.RawMessage) (string, error) { return "ran", nil }})
	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), reg)
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.Permission = PermApprove
	r.Emit = col.add
	go func() {
		for i := 0; i < 600; i++ {
			if e, ok := col.first(EvApproval); ok {
				r.ResolveApproval(e.RequestID, false, false)
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	out, _ := r.Run(context.Background(), InitialMessages("s", "", "q"))
	if len(out) < 4 || !strings.Contains(out[3].Content, "未批准") {
		t.Fatalf("拒绝未生效: %+v", out)
	}
}

// 「始终允许」：同工具同目标第二次不再弹审批。
func TestAgentAlwaysAllow(t *testing.T) {
	srv := newSeqServer(t, []string{
		sseToolCall("c1", "danger", `{"p":"a"}`),
		sseToolCall("c2", "danger", `{"p":"a"}`),
		sseText("done"),
	}, nil)
	defer srv.Close()
	reg := NewRegistry()
	reg.Add(Tool{
		Name: "danger", Mutating: true,
		Run:   func(context.Context, json.RawMessage) (string, error) { return "ran", nil },
		Scope: func(json.RawMessage) string { return "a" },
	})
	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), reg)
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.Permission = PermApprove
	r.Emit = col.add
	go func() {
		for i := 0; i < 600; i++ {
			if e, ok := col.first(EvApproval); ok {
				r.ResolveApproval(e.RequestID, true, true) // 始终允许
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	out, err := r.Run(context.Background(), InitialMessages("s", "", "q"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// 只应弹一次审批。
	n := 0
	for _, ty := range col.types() {
		if ty == EvApproval {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("审批次数 = %d，应为 1", n)
	}
	if len(out) < 5 {
		t.Fatalf("历史过短: %+v", out)
	}
}

// 完全档 + 越界写 → 仍要确认（Windows / macOS / Linux 三端均验证真实跨目录越界）。
func TestAgentFullModeOutsideWorkDirStillAsks(t *testing.T) {
	workDir := t.TempDir()
	outsidePath := filepath.Join(t.TempDir(), "x.txt")
	argsJSON, err := json.Marshal(map[string]string{"path": outsidePath})
	if err != nil {
		t.Fatal(err)
	}
	srv := newSeqServer(t, []string{sseToolCall("c1", "w", string(argsJSON)), sseText("ok")}, nil)
	defer srv.Close()
	reg := NewRegistry()
	reg.Add(Tool{
		Name: "w", Mutating: true,
		Run:   func(context.Context, json.RawMessage) (string, error) { return "wrote", nil },
		Paths: func(json.RawMessage) []string { return []string{outsidePath} },
	})
	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), reg)
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.Permission = PermFull
	r.WorkDir = workDir
	r.ApprovalTimeout = 200 * time.Millisecond
	r.Emit = col.add

	out, err := r.Run(context.Background(), InitialMessages("s", "", "q"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, ok := col.first(EvApproval); !ok {
		t.Fatal("越界写应弹审批")
	}
	if len(out) < 4 || !strings.Contains(out[3].Content, "未批准") {
		t.Fatalf("超时未批准应跳过: %+v", out[3])
	}
}

// 完全档 + 工作目录内 → 直接执行。
func TestAgentFullModeInsideWorkDirRuns(t *testing.T) {
	srv := newSeqServer(t, []string{sseToolCall("c1", "w", `{"path":"a.txt"}`), sseText("ok")}, nil)
	defer srv.Close()
	reg := NewRegistry()
	reg.Add(Tool{
		Name: "w", Mutating: true,
		Run:   func(context.Context, json.RawMessage) (string, error) { return "wrote", nil },
		Paths: func(json.RawMessage) []string { return []string{"a.txt"} },
	})
	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), reg)
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.Permission = PermFull
	r.WorkDir = t.TempDir()
	r.Emit = col.add
	out, _ := r.Run(context.Background(), InitialMessages("s", "", "q"))
	if _, ok := col.first(EvApproval); ok {
		t.Fatal("工作目录内不应弹审批")
	}
	if !strings.Contains(out[3].Content, "wrote") {
		t.Fatalf("应执行: %+v", out[3])
	}
}

// 原生协议失败 → 自动降级文本协议（第二次请求不带 tools）。
func TestAgentTextFallback(t *testing.T) {
	textCall := "```json\n{\"tool\":\"read_file\",\"arguments\":{\"path\":\"x\"}}\n```"
	srv := newSeqServer(t, []string{
		sseText("unused"), // 第一次返回 400（见 statuses）
		sseText(textCall), // 降级后：模型以文本协议请求工具
		sseText("最终回答"),   // 工具结果回填后收尾
	}, []int{400, 200, 200})
	defer srv.Close()

	reg := NewRegistry()
	reg.Add(Tool{Name: "read_file", Description: "read", Run: func(context.Context, json.RawMessage) (string, error) {
		return "file-content", nil
	}})
	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), reg)
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.ToolOutputLimit = 4096
	r.Emit = col.add

	out, err := r.Run(context.Background(), InitialMessages("s", "", "q"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if r.request3HasToolsLockedCheck(srv) {
		t.Fatal("降级后请求仍带 tools")
	}
	// 最后一条应是最终回答。
	if got := out[len(out)-1]; got.Role != RoleAssistant || !strings.Contains(got.Content, "最终回答") {
		t.Fatalf("收尾不对: %+v", got)
	}
	// 中间必须有工具结果（以 user 角色回填）。
	found := false
	for _, m := range out {
		if m.Role == RoleUser && strings.Contains(m.Content, "file-content") {
			found = true
		}
	}
	if !found {
		t.Fatalf("文本协议下工具结果未回填: %+v", out)
	}
}

// 小助手：检查第 2 次请求（降级后）不含 tools 字段。
func (r *Runner) request3HasToolsLockedCheck(s *seqServer) bool {
	// 第 0 次是原生（带 tools）；第 1 次是降级后的文本请求。
	req := s.request(1)
	if req == nil {
		return false
	}
	_, has := req["tools"]
	return has
}

func TestToolResultLimit(t *testing.T) {
	long := strings.Repeat("x", 1000)
	got := ToolResultLimit(long, 100)
	if len(got) >= len(long) {
		t.Fatalf("应被截断: %d", len(got))
	}
	if !strings.Contains(got, "已省略") {
		t.Fatalf("缺少标记: %q", got)
	}
	if ToolResultLimit("short", 100) != "short" {
		t.Fatal("短输出不应被改")
	}
}

func TestParseTextToolCalls(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"```json\n{\"tool\":\"a\",\"arguments\":{\"x\":1}}\n```", []string{"a"}},
		{"noise ```json\n{\"name\":\"b\",\"arguments\":{}}\n``` tail", []string{"b"}},
		{"{\"tool\":\"c\",\"arguments\":{\"y\":2}}", []string{"c"}},
		{"没有工具调用", nil},
	}
	for _, c := range cases {
		got := parseTextToolCalls(c.in)
		if len(got) != len(c.want) {
			t.Fatalf("输入 %q → %d 个调用，want %d", c.in, len(got), len(c.want))
		}
		for i := range got {
			if got[i].Function.Name != c.want[i] {
				t.Fatalf("工具名 %q != %q", got[i].Function.Name, c.want[i])
			}
		}
	}
}

func TestAgentEmitsCallingAndCompactingPhase(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n := calls
		calls++
		mu.Unlock()
		switch n {
		case 0:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":{"message":"maximum context length exceeded"}}`)
		case 1:
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, sseToolCall("c1", "noop", `{}`))
		default:
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, sseText("完成"))
		}
	}))
	defer srv.Close()

	reg := NewRegistry()
	reg.Add(Tool{Name: "noop", Description: "noop", Run: func(context.Context, json.RawMessage) (string, error) {
		return "ok", nil
	}})

	col := &collector{}
	r := NewRunner(NewClientWith(srv.Client()), reg)
	r.Profile = Profile{BaseURL: srv.URL, Model: "m"}
	r.TokenBudget = 1000
	r.Emit = col.add

	if _, err := r.Run(context.Background(), InitialMessages("sys", "", "q")); err != nil {
		t.Fatalf("Run: %v", err)
	}

	col.mu.Lock()
	defer col.mu.Unlock()
	var phases []string
	for _, ev := range col.events {
		if ev.Type == EvPhase {
			phases = append(phases, ev.Phase)
		}
	}
	want := []string{"calling_model", "compacting_retry", "calling_model"}
	if len(phases) != len(want) {
		t.Fatalf("phase 序列数量不符: got=%v want=%v (all=%v)", phases, want, col.events)
	}
	for i := range want {
		if phases[i] != want[i] {
			t.Fatalf("phase[%d] = %q, want %q (all=%v)", i, phases[i], want[i], phases)
		}
	}
}
