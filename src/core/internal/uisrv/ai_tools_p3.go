package uisrv

// P3 工具：导出 HAR · 抓包控制 · 计划模式 · 子智能体。
//
// 与前两批的差别：
// - `export_har` / `capture_control` 动的是 qing 自身状态（文件 / 抓包开关），属 Mutating；
// - `update_plan` 不改任何状态，只是把一份**计划**推给前端展示（计划模式的可视化入口）；
// - `spawn_agent` 起一个**受限的子对话**（只读工具、不可再派生），把结论交回主智能体。

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"qing/core/internal/ai"
)

// aiToolExportHAR 把选中（或全部）会话导出成 HAR 文件。
func (a *Server) aiToolExportHAR(workDir string) ai.Tool {
	resolve := func(p string) string {
		p = strings.TrimSpace(p)
		if p == "" {
			return filepath.Join(workDir, "export.har")
		}
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		return filepath.Join(workDir, p)
	}
	return ai.Tool{
		Name:        "export_har",
		Description: "把会话导出为 HAR 文件。ids 为空则导出当前列表全部会话。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": "写出的文件路径（相对工作目录或绝对）"},
				"ids":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "要导出的会话 id（可选）"},
			},
			"required": []string{"path"},
		},
		Mutating: true,
		Scope:    func(args json.RawMessage) string { return scopeOfPath(args, resolve) },
		Paths:    func(args json.RawMessage) []string { return []string{scopeOfPath(args, resolve)} },
		Preview: func(args json.RawMessage) string {
			var in struct {
				Path string   `json:"path"`
				IDs  []string `json:"ids"`
			}
			_ = json.Unmarshal(args, &in)
			n := len(in.IDs)
			scope := "全部会话"
			if n > 0 {
				scope = fmt.Sprintf("%d 条选中会话", n)
			}
			return fmt.Sprintf("导出 %s 为 HAR → %s", scope, filepath.ToSlash(resolve(in.Path)))
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Path string   `json:"path"`
				IDs  []string `json:"ids"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			flows := a.srv.Flows()
			if len(in.IDs) > 0 {
				flows = a.resolveFlows(in.IDs)
			}
			if len(flows) == 0 {
				return "", fmt.Errorf("没有可导出的会话")
			}
			har := flowsToHAR(flows)
			data, err := json.MarshalIndent(har, "", "  ")
			if err != nil {
				return "", err
			}
			p := resolve(in.Path)
			if dir := filepath.Dir(p); dir != "" {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return "", err
				}
			}
			if err := atomicWriteFile(p, data, 0o644); err != nil {
				return "", err
			}
			return fmt.Sprintf("已导出 %d 条会话到 %s（%d 字节）", len(flows), filepath.ToSlash(p), len(data)), nil
		},
	}
}

func scopeOfPath(args json.RawMessage, resolve func(string) string) string {
	var in struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(args, &in)
	return filepath.ToSlash(resolve(in.Path))
}

// aiToolCapture 抓包开关 / 清空列表 / 查询状态。
func (a *Server) aiToolCapture() ai.Tool {
	return ai.Tool{
		Name:        "capture_control",
		Description: "控制抓包：action=status 查询 / start 开始 / pause 暂停 / clear 清空会话列表。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{"type": "string", "enum": []string{"status", "start", "pause", "clear"}},
			},
			"required": []string{"action"},
		},
		Scope: func(args json.RawMessage) string {
			var in struct {
				Action string `json:"action"`
			}
			_ = json.Unmarshal(args, &in)
			return "capture:" + in.Action
		},
		// 只有真正改状态的动作才需要审批（status 是只读）。
		MutatingFromArgs: func(args json.RawMessage) bool {
			var in struct {
				Action string `json:"action"`
			}
			_ = json.Unmarshal(args, &in)
			return in.Action != "status"
		},
		Preview: func(args json.RawMessage) string {
			var in struct {
				Action string `json:"action"`
			}
			_ = json.Unmarshal(args, &in)
			switch in.Action {
			case "start":
				return "开始抓包（会占用监听端口）"
			case "pause":
				return "暂停抓包（释放端口）"
			case "clear":
				return "清空当前会话列表（不可撤销）"
			default:
				return "查询抓包状态"
			}
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Action string `json:"action"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			switch in.Action {
			case "status":
				if ctrl := a.captureController(); ctrl != nil {
					if msg, err := ctrl("status"); err == nil && msg != "" {
						return fmt.Sprintf("%s（会话数 %d）", msg, len(a.srv.Flows())), nil
					}
				}
				a.cfgMu.Lock()
				on := a.cfg.Capturing
				a.cfgMu.Unlock()
				if !on {
					if running, _ := a.srv.Status(); running {
						on = true
					}
				}
				return fmt.Sprintf("抓包状态: %s（会话数 %d）", map[bool]string{true: "进行中", false: "已暂停"}[on], len(a.srv.Flows())), nil
			case "start", "pause":
				if ctrl := a.captureController(); ctrl != nil {
					return ctrl(in.Action)
				}
				enable := in.Action == "start"
				a.cfgMu.Lock()
				a.cfg.Capturing = enable
				a.capturingExplicit = true
				a.cfgMu.Unlock()
				addr, err := a.applyListenEx(enable, true)
				if err != nil {
					a.cfgMu.Lock()
					a.cfg.Capturing = false
					a.cfg.SystemProxy = false
					a.cfgMu.Unlock()
					return "", err
				}
				a.saveConfig()
				return fmt.Sprintf("抓包已%s（监听 %s）", map[bool]string{true: "开始", false: "暂停"}[enable], addr), nil
			case "clear":
				n := len(a.srv.Flows())
				a.srv.Clear()
				return fmt.Sprintf("已清空 %d 条会话", n), nil
			default:
				return "", fmt.Errorf("未知 action: %s", in.Action)
			}
		},
	}
}

// aiToolPlan 计划模式：把一份分步计划推给前端（只展示，不改任何状态）。
func (a *Server) aiToolPlan(emit func(ai.Event)) ai.Tool {
	return ai.Tool{
		Name:        "update_plan",
		Description: "提交/更新你的分步计划（计划模式）。用户会看到一份清单；执行中可用 status 标记每步进度。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"steps": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"text":   map[string]any{"type": "string", "description": "这一步要做什么"},
							"status": map[string]any{"type": "string", "enum": []string{"pending", "doing", "done"}, "description": "进度（可选）"},
						},
						"required": []string{"text"},
					},
				},
			},
			"required": []string{"steps"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Steps []struct {
					Text   string `json:"text"`
					Status string `json:"status"`
				} `json:"steps"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if len(in.Steps) == 0 {
				return "", fmt.Errorf("steps 不能为空")
			}
			steps := make([]string, 0, len(in.Steps))
			statuses := make([]string, 0, len(in.Steps))
			for _, s := range in.Steps {
				steps = append(steps, s.Text)
				st := s.Status
				if st == "" {
					st = "pending"
				}
				statuses = append(statuses, st)
			}
			if emit != nil {
				emit(ai.Event{Type: ai.EvPlan, Steps: steps, PlanStatus: statuses})
			}
			return fmt.Sprintf("已更新计划（%d 步）", len(steps)), nil
		},
	}
}

// aiToolSpawnAgent 派生一个**只读、不可再派生**的子智能体，把结论交回主智能体。
func (a *Server) aiToolSpawnAgent(client *ai.Client, prof ai.Profile, key, workDir string, cfg ai.PublicConfig) ai.Tool {
	return ai.Tool{
		Name:        "spawn_agent",
		Description: "派发一个子任务给独立的子智能体（只读工具、不能改文件/执行命令）。用于并行做独立的调研/分析，返回它的结论。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"task":    map[string]any{"type": "string", "description": "要交给子智能体完成的任务（自包含、目标明确）"},
				"context": map[string]any{"type": "string", "description": "补充上下文（可选）"},
			},
			"required": []string{"task"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Task    string `json:"task"`
				Context string `json:"context"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if strings.TrimSpace(in.Task) == "" {
				return "", fmt.Errorf("task 不能为空")
			}
			// 子智能体：**只读工具** + 不能再派生（子表里没有 spawn_agent）。
			sub := ai.NewRegistry()
			for _, t := range ai.FsTools(workDir) {
				sub.Add(t)
			}
			searchKey, _ := a.aiStore.ResolveSearchKey()
			for _, t := range ai.WebTools(cfg.SearchURL, cfg.SearchProvider, searchKey) {
				sub.Add(t)
			}
			sub.Add(a.aiToolReadOtherFlows())

			runner := ai.NewRunner(client, sub)
			runner.Profile = prof
			runner.APIKey = key
			runner.WorkDir = workDir
			runner.Permission = ai.PermReadOnly // 子智能体一律只读
			steps := cfg.MaxSteps
			if steps > 15 {
				steps = 15
			}
			runner.MaxSteps = steps
			runner.ToolOutputLimit = cfg.ToolOutputLimit
			runner.TokenBudget = cfg.TokenBudget
			runner.Outputs = a.aiOutputs

			sys := a.buildAISystemPrompt() + "\n\n你是被主智能体派发的**子任务执行者**：只完成交给你的这一件事，" +
				"结论要具体、简短（≤300 字），不要反问、不要提出后续计划。"
			msgs := ai.InitialMessages(sys, "", in.Task)
			if strings.TrimSpace(in.Context) != "" {
				msgs = ai.InitialMessages(sys, "补充上下文：\n"+in.Context+"\n", in.Task)
			}
			out, err := runner.Run(ctx, msgs)
			if err != nil {
				return "", err
			}
			answer := ""
			for _, m := range out {
				if m.Role == ai.RoleAssistant && len(m.ToolCalls) == 0 && strings.TrimSpace(m.Content) != "" {
					answer = m.Content
				}
			}
			if answer == "" {
				return "（子智能体没有给出结论）", nil
			}
			return "子智能体结论：\n" + answer, nil
		},
	}
}
