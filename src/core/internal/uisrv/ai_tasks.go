package uisrv

// AI 定时任务（P3）：到点自动跑一条保存好的 prompt，结果写进对话历史。
//
// 端点：
//
// POST /api/ai/tasks/run {id} 立即跑一次（界面上的「立即运行」；同步返回结论）
//
// 任务的增删改**复用 `/api/ai/config` 的 `tasks` 键**（局部更新，契约与其它字段一致）——
// 不另开一套 CRUD 端点，前端与既有 AI 设置共用一条保存路径。
//
// 排期模型见 `ai.AITask`（DailyAt "HH:MM" 或 EveryMinutes）。调度器每 30s 扫一次。
//
// ⚠ 无人值守的权限取舍：任务没写 permission 时按 **只读** 跑。
// 「授权档」需要人点审批卡，而定时任务是无人值守的 ⇒ 那会一直等到审批超时再跳过。
// 想让它改东西，就在任务里显式写 approve/full（并了解风险）。

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"qing/core/internal/ai"
	"qing/core/internal/i18n"
)

const (
	aiSchedTick     = 30 * time.Second
	aiTaskRunTimout = 5 * time.Minute
)

// aiTaskMu / aiTaskRunning：同一任务不并发跑（手动「立即运行」与调度器可能撞上）。
var (
	aiTaskMu      sync.Mutex
	aiTaskRunning = map[string]bool{}
)

// aiRunPrompt 跑一轮「无界面」的对话（定时任务 / 立即运行都用它）。
// emit 可为 nil（无人值守时不推 SSE）。
func (a *Server) aiRunPrompt(ctx context.Context, prompt, profileID, model, permission string, emit func(ai.Event)) (string, int, error) {
	cfg := a.aiStore.Snapshot()
	id := profileID
	if id == "" {
		id = cfg.ActiveID
	}
	prof, ok := a.aiStore.GetProfile(id)
	if !ok || prof.BaseURL == "" {
		return "", 0, fmt.Errorf("没有可用的模型 profile")
	}
	// 任务指定模型（空 = 接入点默认）；只改这一轮的副本。
	if m := strings.TrimSpace(model); m != "" {
		prof.Model = m
	}
	if prof.Model == "" {
		return "", 0, fmt.Errorf("没有可用的模型（请在任务里选一个，或到设置 → AI 里添加）")
	}
	key, _ := a.aiStore.ResolveKey(id)
	if permission == "" {
		permission = ai.PermReadOnly
	}
	workDir := a.aiWorkDir(cfg)

	reg := a.aiRegistry(workDir, prof, key, cfg, emit)
	runner := ai.NewRunner(a.aiClient, reg)
	runner.Profile = prof
	runner.APIKey = key
	runner.WorkDir = workDir
	runner.MaxSteps = cfg.MaxSteps
	runner.ToolOutputLimit = cfg.ToolOutputLimit
	runner.TokenBudget = cfg.TokenBudget
	runner.Outputs = a.aiOutputs
	runner.ApprovalTimeout = time.Duration(cfg.ApprovalTimeoutSec) * time.Second
	runner.SetPermission(permission)
	runner.Emit = emit

	msgs := ai.InitialMessages(a.buildAISystemPrompt(), "", prompt)
	out, err := runner.Run(ctx, msgs)
	if err != nil {
		return "", 0, err
	}
	answer, tools := aiHistoryFromMessages(out)
	return answer, tools, nil
}

// runAITask 执行一条任务并落状态 + 历史。
func (a *Server) runAITask(task ai.AITask, trigger string) {
	aiTaskMu.Lock()
	if aiTaskRunning[task.ID] {
		aiTaskMu.Unlock()
		return
	}
	aiTaskRunning[task.ID] = true
	aiTaskMu.Unlock()
	defer func() {
		aiTaskMu.Lock()
		delete(aiTaskRunning, task.ID)
		aiTaskMu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), aiTaskRunTimout)
	defer cancel()

	answer, tools, err := a.aiRunPrompt(ctx, task.Prompt, task.ProfileID, task.Model, task.Permission, nil)
	now := time.Now()
	status, errMsg := "ok", ""
	if err != nil {
		status, errMsg = "error", err.Error()
		answer = "（执行失败：" + err.Error() + "）"
	}
	_ = a.aiStore.MarkTaskRun(task.ID, status, errMsg, now)

	// 结果进对话历史（用户可在 AI 窗口的「历史」里回看）。
	a.appendAIHistory(aiHistoryRecord{
		TS:             now.Format(time.RFC3339),
		ConversationID: "task:" + task.ID,
		Question:       fmt.Sprintf("[定时任务 %s｜%s] %s", task.Name, trigger, task.Prompt),
		Answer:         answer,
		Tools:          tools,
	})
}

// handleAITaskRun 立即跑一次任务（同步返回结论，便于界面即时反馈）。
func (a *Server) handleAITaskRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err := json.Unmarshal(raw, &in); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}
	task, ok := a.aiStore.TaskByID(strings.TrimSpace(in.ID))
	if !ok {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrTaskNotFound), http.StatusNotFound)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), aiTaskRunTimout)
	defer cancel()
	answer, tools, err := a.aiRunPrompt(ctx, task.Prompt, task.ProfileID, task.Model, task.Permission, nil)
	now := time.Now()
	if err != nil {
		_ = a.aiStore.MarkTaskRun(task.ID, "error", err.Error(), now)
		writeJSON(w, 200, map[string]any{"status": "error", "message": err.Error()})
		return
	}
	_ = a.aiStore.MarkTaskRun(task.ID, "ok", "", now)
	a.appendAIHistory(aiHistoryRecord{
		TS:             now.Format(time.RFC3339),
		ConversationID: "task:" + task.ID,
		Question:       fmt.Sprintf("[定时任务 %s｜手动] %s", task.Name, task.Prompt),
		Answer:         answer,
		Tools:          tools,
	})
	writeJSON(w, 200, map[string]any{"status": "ok", "answer": answer, "tools": tools})
}

// StartAIScheduler 启动定时任务调度器（每 30s 扫一次）。**幂等**，
// 由两个入口（cmd/core、cmd/desktop）在开始服务前调用；
// 不放在 New 里是为了不让单测凭空多出一堆常驻 goroutine。
func (a *Server) StartAIScheduler() {
	a.aiMu.Lock()
	if a.aiSchedStarted {
		a.aiMu.Unlock()
		return
	}
	a.aiSchedStarted = true
	a.aiMu.Unlock()
	go a.aiSchedulerLoop()
}

// aiSchedulerLoop 每 30s 扫一遍任务表。
func (a *Server) aiSchedulerLoop() {
	t := time.NewTicker(aiSchedTick)
	defer t.Stop()
	for range t.C {
		now := time.Now()
		snap := a.aiStore.Snapshot()
		for _, task := range snap.Tasks {
			if !task.Enabled {
				continue
			}
			var last time.Time
			if task.LastRun != "" {
				if parsed, err := time.Parse(time.RFC3339, task.LastRun); err == nil {
					last = parsed
				}
			}
			if !ai.TaskDue(task, last, now) {
				continue
			}
			go a.runAITask(task, "定时")
		}
	}
}
