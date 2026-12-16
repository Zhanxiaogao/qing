package uisrv

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"qing/core/internal/ai"
)

// 任务表走 /api/ai/config 的 tasks 键（局部更新），并能读回。
func TestAIConfigTasksRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)

	body := `{"tasks":[{"id":"t1","name":"每日体检","prompt":"看一下有没有异常会话","dailyAt":"09:00","enabled":true,"everyMinutes":0}]}`
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewReader([]byte(body))))
	if rec.Code != 200 {
		t.Fatalf("POST 状态码 = %d: %s", rec.Code, rec.Body.String())
	}
	var got struct {
		Config ai.PublicConfig `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析: %v", err)
	}
	if len(got.Config.Tasks) != 1 || got.Config.Tasks[0].Name != "每日体检" || got.Config.Tasks[0].DailyAt != "09:00" {
		t.Fatalf("任务未落: %+v", got.Config.Tasks)
	}

	// 非法排期必须被拒
	bad := `{"tasks":[{"id":"t2","name":"x","prompt":"p"}]}`
	rec2 := httptest.NewRecorder()
	s.handleAIConfig(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewReader([]byte(bad))))
	if rec2.Code == 200 {
		t.Fatal("无排期任务应被拒")
	}
}

func TestAITaskRunEndpoint(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())

	// 未知 id → 404
	rec := httptest.NewRecorder()
	s.handleAITaskRun(rec, httptest.NewRequest(http.MethodPost, "/api/ai/tasks/run", bytes.NewReader([]byte(`{"id":"nope"}`))))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("未知任务应 404，得到 %d", rec.Code)
	}

	// 存在但没配模型 → 200 + status=error（不 500，界面好显示）
	body := `{"tasks":[{"id":"t1","name":"n","prompt":"p","everyMinutes":5,"enabled":true}]}`
	rec2 := httptest.NewRecorder()
	s.handleAIConfig(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/config", bytes.NewReader([]byte(body))))
	if rec2.Code != 200 {
		t.Fatalf("建任务失败: %d %s", rec2.Code, rec2.Body.String())
	}
	rec3 := httptest.NewRecorder()
	s.handleAITaskRun(rec3, httptest.NewRequest(http.MethodPost, "/api/ai/tasks/run", bytes.NewReader([]byte(`{"id":"t1"}`))))
	if rec3.Code != 200 || !bytes.Contains(rec3.Body.Bytes(), []byte(`"status":"error"`)) {
		t.Fatalf("未配模型时应 200+error，得到 %d %s", rec3.Code, rec3.Body.String())
	}
	// 且要落下「失败」状态
	if task, ok := s.aiStore.TaskByID("t1"); !ok || task.LastStatus != "error" {
		t.Fatalf("失败状态未落: %+v", task)
	}
}

// 调度器只该起一次（幂等）。
func TestStartAISchedulerIdempotent(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	s.StartAIScheduler()
	s.StartAIScheduler()
	if !s.aiSchedStarted {
		t.Fatal("调度器未标记启动")
	}
}
