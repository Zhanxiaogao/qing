package ai

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// newCallToolRunner 造一个只有测试工具的 Runner。
func newCallToolRunner(mutating bool) (*Runner, *bool) {
	ran := false
	reg := NewRegistry()
	reg.Add(Tool{
		Name:        "replay",
		Description: "测试用写工具",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
		Mutating:    mutating,
		Run: func(context.Context, json.RawMessage) (string, error) {
			ran = true
			return "重放成功", nil
		},
	})
	return NewRunner(nil, reg), &ran
}

// SPEC §8.1 U4：只读档下写工具被拒绝，且**不执行** Run。
func TestCallTool_ReadOnlyDeniesMutating(t *testing.T) {
	r, ran := newCallToolRunner(true)
	r.SetPermission(PermReadOnly)

	out, err := r.CallTool(context.Background(), "replay", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("只读档下写工具应返回错误")
	}
	if out != "" {
		t.Fatalf("被拒绝时不该有输出，实际 %q", out)
	}
	if *ran {
		t.Fatal("被拒绝的工具**绝不能**真的执行")
	}
	if !strings.Contains(err.Error(), "只读权限") {
		t.Fatalf("错误信息应说明是只读权限，实际 %q", err.Error())
	}
}

// 只读工具在只读档下正常执行。
func TestCallTool_ReadOnlyAllowsReadOnlyTool(t *testing.T) {
	r, ran := newCallToolRunner(false)
	r.SetPermission(PermReadOnly)

	out, err := r.CallTool(context.Background(), "replay", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("只读工具在只读档下应放行: %v", err)
	}
	if !*ran {
		t.Fatal("应真的执行了")
	}
	if out != "重放成功" {
		t.Fatalf("输出 = %q，want 重放成功", out)
	}
}

// SPEC §8.1 U5：授权档下写工具触发审批，超时 = 拒绝。
func TestCallTool_ApproveTimesOut(t *testing.T) {
	r, ran := newCallToolRunner(true)
	r.SetPermission(PermApprove)
	r.ApprovalTimeout = 100 * time.Millisecond

	var gotApproval bool
	r.Emit = func(e Event) {
		if e.Type == EvApproval {
			gotApproval = true
		}
	}

	_, err := r.CallTool(context.Background(), "replay", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("审批超时应返回错误")
	}
	if !gotApproval {
		t.Fatal("应发出审批事件（否则 UI 永远看不到这张卡）")
	}
	if *ran {
		t.Fatal("审批未通过时绝不能执行")
	}
}

// SPEC §8.1 U5：授权档下批准后执行。
func TestCallTool_ApproveThenRun(t *testing.T) {
	r, ran := newCallToolRunner(true)
	r.SetPermission(PermApprove)
	r.ApprovalTimeout = 2 * time.Second

	var reqID string
	r.Emit = func(e Event) {
		if e.Type == EvApproval {
			reqID = e.RequestID
			// 模拟用户在 UI 上点「允许」
			go func() {
				time.Sleep(20 * time.Millisecond)
				r.ResolveApproval(reqID, true, false)
			}()
		}
	}

	out, err := r.CallTool(context.Background(), "replay", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("批准后应成功: %v", err)
	}
	if !*ran {
		t.Fatal("批准后应真的执行了")
	}
	if out != "重放成功" {
		t.Fatalf("输出 = %q，want 重放成功", out)
	}
}

// 完全档：写工具直接执行，不弹审批。
func TestCallTool_FullRunsWithoutApproval(t *testing.T) {
	r, ran := newCallToolRunner(true)
	r.SetPermission(PermFull)

	approvalAsked := false
	r.Emit = func(e Event) {
		if e.Type == EvApproval {
			approvalAsked = true
		}
	}

	_, err := r.CallTool(context.Background(), "replay", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("完全档应直接执行: %v", err)
	}
	if approvalAsked {
		t.Fatal("完全档不该弹审批（除了越界写）")
	}
	if !*ran {
		t.Fatal("应真的执行了")
	}
}

// MutatingFromArgs 生效：同一工具里 status 只读、pause 会改。
func TestCallTool_MutatingFromArgs(t *testing.T) {
	ran := false
	reg := NewRegistry()
	reg.Add(Tool{
		Name:        "capture_control",
		Description: "抓包开关",
		Parameters:  map[string]any{"type": "object"},
		Mutating:    true,
		MutatingFromArgs: func(args json.RawMessage) bool {
			var in struct {
				Action string `json:"action"`
			}
			_ = json.Unmarshal(args, &in)
			return in.Action != "status"
		},
		Run: func(context.Context, json.RawMessage) (string, error) {
			ran = true
			return "ok", nil
		},
	})
	r := NewRunner(nil, reg)
	r.SetPermission(PermReadOnly)

	// status 是只读 action ⇒ 只读档下也能跑
	if _, err := r.CallTool(context.Background(), "capture_control", json.RawMessage(`{"action":"status"}`)); err != nil {
		t.Fatalf("status 在只读档下应放行: %v", err)
	}
	if !ran {
		t.Fatal("status 应真的执行了")
	}

	// pause 是写 action ⇒ 只读档拒绝
	ran = false
	if _, err := r.CallTool(context.Background(), "capture_control", json.RawMessage(`{"action":"pause"}`)); err == nil {
		t.Fatal("pause 在只读档下应被拒")
	}
	if ran {
		t.Fatal("被拒的 pause 绝不能执行")
	}
}

// 未知工具要报错而不是静默成功。
func TestCallTool_UnknownTool(t *testing.T) {
	r, _ := newCallToolRunner(false)
	_, err := r.CallTool(context.Background(), "nope", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("未知工具应报错")
	}
	if !strings.Contains(err.Error(), "未知工具") {
		t.Fatalf("错误信息 = %q", err.Error())
	}
}

// 工具自身返回 error 时，要原样传出（MCP 据此标 IsError）。
func TestCallTool_ToolErrorPropagates(t *testing.T) {
	reg := NewRegistry()
	reg.Add(Tool{
		Name:        "boom",
		Description: "总是失败",
		Parameters:  map[string]any{"type": "object"},
		Run: func(context.Context, json.RawMessage) (string, error) {
			return "", errTest("底层炸了")
		},
	})
	r := NewRunner(nil, reg)
	r.SetPermission(PermFull)

	_, err := r.CallTool(context.Background(), "boom", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("工具自身报错应传出")
	}
	if !strings.Contains(err.Error(), "底层炸了") {
		t.Fatalf("错误信息 = %q", err.Error())
	}
}

// 空 args 要当成 {}（不是空字节）。
func TestCallTool_EmptyArgsBecomesEmptyObject(t *testing.T) {
	var gotArgs string
	reg := NewRegistry()
	reg.Add(Tool{
		Name:        "probe",
		Description: "看参数",
		Parameters:  map[string]any{"type": "object"},
		Run: func(_ context.Context, args json.RawMessage) (string, error) {
			gotArgs = string(args)
			return "ok", nil
		},
	})
	r := NewRunner(nil, reg)
	r.SetPermission(PermFull)

	if _, err := r.CallTool(context.Background(), "probe", nil); err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if gotArgs != "{}" {
		t.Fatalf("空 args 应变成 {}，实际 %q", gotArgs)
	}
}

// 输出超限要截断（与内置 agent 同口径）。
func TestCallTool_OutputTruncated(t *testing.T) {
	reg := NewRegistry()
	reg.Add(Tool{
		Name:        "big",
		Description: "返回大文本",
		Parameters:  map[string]any{"type": "object"},
		Run: func(context.Context, json.RawMessage) (string, error) {
			return strings.Repeat("x", 10000), nil
		},
	})
	r := NewRunner(nil, reg)
	r.SetPermission(PermFull)
	r.ToolOutputLimit = 100

	out, err := r.CallTool(context.Background(), "big", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if len(out) >= 10000 {
		t.Fatalf("输出应被截断，实际长度 %d", len(out))
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }
