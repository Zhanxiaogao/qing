package ai

import (
	"testing"
	"time"
)

func TestMergeTasksValidation(t *testing.T) {
	old := []AITask{{ID: "t1", Name: "n", Prompt: "p", Enabled: true, DailyAt: "09:00",
		LastRun: "2026-10-12T09:00:00+08:00", LastStatus: "ok"}}

	// 自动分配 id + 保留未回传的运行时状态
	out, err := mergeTasks(old, []AITask{{Name: "新", Prompt: "p2", Enabled: true, EveryMinutes: 30}})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if len(out) != 1 || out[0].ID == "" {
		t.Fatalf("应自动分配 id: %+v", out)
	}
	// 原任务：界面不回传 LastRun/Status 时要沿用旧值
	out2, err := mergeTasks(old, []AITask{{ID: "t1", Name: "n2", Prompt: "p", Enabled: true, DailyAt: "09:00"}})
	if err != nil {
		t.Fatalf("merge2: %v", err)
	}
	if out2[0].LastRun != "2026-10-12T09:00:00+08:00" || out2[0].LastStatus != "ok" {
		t.Fatalf("运行时状态未保留: %+v", out2[0])
	}

	// 非法输入
	cases := []struct {
		name string
		in   []AITask
	}{
		{"空 prompt", []AITask{{Prompt: "  ", EveryMinutes: 5}}},
		{"无排期", []AITask{{Prompt: "p"}}},
		{"dailyAt 格式错", []AITask{{Prompt: "p", DailyAt: "9点"}}},
		{"dailyAt 越界", []AITask{{Prompt: "p", DailyAt: "25:00"}}},
		{"权限档非法", []AITask{{Prompt: "p", EveryMinutes: 5, Permission: "whatever"}}},
		{"id 重复", []AITask{{ID: "x", Prompt: "p", EveryMinutes: 5}, {ID: "x", Prompt: "p", EveryMinutes: 5}}},
	}
	for _, c := range cases {
		if _, err := mergeTasks(nil, c.in); err == nil {
			t.Fatalf("%s 应被拒", c.name)
		}
	}
}

func TestTaskDue(t *testing.T) {
	day := func(h, m int) time.Time { return time.Date(2026, 10, 12, h, m, 0, 0, time.Local) }

	daily := AITask{Enabled: true, Prompt: "p", DailyAt: "09:00"}
	if !TaskDue(daily, time.Time{}, day(9, 0)) {
		t.Fatal("到点且当天没跑过 → 应触发")
	}
	if TaskDue(daily, day(9, 0), day(9, 0)) {
		t.Fatal("当天已跑过 → 不再触发")
	}
	if TaskDue(daily, time.Time{}, day(9, 1)) {
		t.Fatal("不在那一分钟 → 不触发")
	}
	if TaskDue(AITask{Enabled: false, Prompt: "p", DailyAt: "09:00"}, time.Time{}, day(9, 0)) {
		t.Fatal("停用任务不触发")
	}

	every := AITask{Enabled: true, Prompt: "p", EveryMinutes: 30}
	if !TaskDue(every, time.Time{}, day(9, 0)) {
		t.Fatal("从没跑过 → 应触发")
	}
	if TaskDue(every, day(9, 0), day(9, 20)) {
		t.Fatal("间隔未到 → 不触发")
	}
	if !TaskDue(every, day(9, 0), day(9, 30)) {
		t.Fatal("间隔已到 → 应触发")
	}
}

func TestMarkTaskRun(t *testing.T) {
	dir := t.TempDir()
	s := NewStoreInDir(dir)
	tasks := []AITask{{ID: "t1", Name: "n", Prompt: "p", Enabled: true, EveryMinutes: 5}}
	if _, err := s.Update(UpdateInput{Tasks: &tasks}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	at := time.Date(2026, 10, 12, 10, 0, 0, 0, time.Local)
	if err := s.MarkTaskRun("t1", "ok", "", at); err != nil {
		t.Fatalf("MarkTaskRun: %v", err)
	}
	got, ok := NewStoreInDir(dir).TaskByID("t1")
	if !ok || got.LastStatus != "ok" || got.LastRun == "" {
		t.Fatalf("状态未落盘: %+v", got)
	}
	if err := s.MarkTaskRun("nope", "ok", "", at); err == nil {
		t.Fatal("未知任务应报错")
	}
}
