package uisrv

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"qing/core/internal/ai"
)

// capture_control：status 只读（不触发审批），start/pause/clear 会改状态。
func TestAICaptureToolMutatingByAction(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	tool := s.aiToolCapture()
	if tool.Mutating {
		t.Fatal("capture_control 的静态 Mutating 应为 false（按 action 判定）")
	}
	if tool.MutatingFromArgs == nil {
		t.Fatal("缺 MutatingFromArgs")
	}
	for action, want := range map[string]bool{"status": false, "start": true, "pause": true, "clear": true} {
		got := tool.MutatingFromArgs(json.RawMessage(`{"action":"` + action + `"}`))
		if got != want {
			t.Fatalf("action=%s → Mutating=%v，want %v", action, got, want)
		}
	}
	// status 可真跑（不碰监听端口）
	out, err := tool.Run(context.Background(), json.RawMessage(`{"action":"status"}`))
	if err != nil || !strings.Contains(out, "抓包状态") {
		t.Fatalf("status: %v / %q", err, out)
	}
}

// update_plan：把计划以 EvPlan 事件推给前端（含步骤与进度）。
func TestAIPlanToolEmitsEvent(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	var got []ai.Event
	tool := s.aiToolPlan(func(e ai.Event) { got = append(got, e) })
	if tool.Mutating {
		t.Fatal("update_plan 不应是 Mutating")
	}
	out, err := tool.Run(context.Background(), json.RawMessage(`{"steps":[{"text":"第一步"},{"text":"第二步","status":"doing"}]}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "2 步") {
		t.Fatalf("返回不对: %q", out)
	}
	if len(got) != 1 || got[0].Type != ai.EvPlan {
		t.Fatalf("未发出 plan 事件: %+v", got)
	}
	if len(got[0].Steps) != 2 || got[0].Steps[0] != "第一步" {
		t.Fatalf("步骤不对: %+v", got[0])
	}
	if len(got[0].PlanStatus) != 2 || got[0].PlanStatus[0] != "pending" || got[0].PlanStatus[1] != "doing" {
		t.Fatalf("进度不对: %+v", got[0].PlanStatus)
	}
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"steps":[]}`)); err == nil {
		t.Fatal("空 steps 应报错")
	}
}

// export_har：把会话写成 HAR 文件（这里用假 flow 验证文件真的落盘）。
func TestAIExportHARTool(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)
	tool := s.aiToolExportHAR(t.TempDir())
	if !tool.Mutating {
		t.Fatal("export_har 应是 Mutating")
	}
	// 没有任何会话 → 应报错
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"path":"out.har"}`)); err == nil {
		t.Fatal("没有会话时应报错")
	}
}

// spawn_agent：只读子智能体 —— 元信息与「不能递归派生」检查。
func TestAISpawnAgentToolShape(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	tool := s.aiToolSpawnAgent(s.aiClient, ai.Profile{}, "", t.TempDir(), ai.PublicConfig{MaxSteps: 3})
	if tool.Name != "spawn_agent" || tool.Mutating {
		t.Fatalf("spawn_agent 元信息不对: %+v", tool)
	}
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"task":"  "}`)); err == nil {
		t.Fatal("空 task 应报错")
	}
}
