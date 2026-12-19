package ai

// Agent 循环：把「模型 ↔ 工具」来回跑起来，并把过程以事件流的形式吐给上层（UI）。
//
// 一轮 Run 的骨架：
//
// 循环（最多 MaxSteps 次）：
// ① 组请求（原生 protocol 带 tools；文本 protocol 把工具说明塞进 system）
// ② 流式调用，边收边 emit delta
// ③ 没有工具调用 → 收尾（assistant 消息 + done）
// ④ 有工具调用 → 逐个执行（**权限判定在服务端**：只读拒绝 / 授权弹审批 / 完全放行）
// → 结果截断后回填（原生用 tool 角色；文本协议用 user 角色）
//
// 权限与审批的落点故意放在这里（不是前端）：前端只负责画按钮，
// 真正的 allow/deny 由本循环决定，绕过 UI 无效（SPEC §5.1）。

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 事件类型（SSE 的 data.type）。
const (
	EvDelta = "delta"
	// EvReasoning 是「思考过程」的独立通道（与 EvDelta 分开，UI 才能把它渲染成可折叠的思考块）。
	EvReasoning = "reasoning"
	EvToolStart = "tool_start"
	EvToolEnd   = "tool_end"
	EvApproval  = "approval"
	// EvApprovalExpired 是「这张审批已经作废」的通知（超时 / 上下文取消）。
	// 与 EvApproval 对称：EvApproval 让 UI 张卡，本事件让 UI 撤卡 ——
	// 否则 Runner 单方面放弃后，UI 会一直挂着一张点不动的死卡。
	EvApprovalExpired = "approval_expired"
	EvUsage           = "usage"
	EvPlan            = "plan"
	EvCompact         = "compact"
	// EvPhase 通知上层当前等待阶段（如 calling_model / compacting_retry），避免首包到达前出现空白无反馈。
	EvPhase = "phase"
	EvDone  = "done"
	EvError = "error"
)

// Event 是推给前端的一条事件。
type Event struct {
	Type      string `json:"type"`
	Content   string `json:"content,omitempty"`
	Tool      string `json:"tool,omitempty"`
	Args      string `json:"args,omitempty"`
	Result    string `json:"result,omitempty"`
	RequestID string `json:"requestId,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Preview   string `json:"preview,omitempty"`
	Message   string `json:"message,omitempty"`
	Phase     string `json:"phase,omitempty"`
	Step      int    `json:"step,omitempty"`
	Usage     *Usage `json:"usage,omitempty"`
	Error     string `json:"error,omitempty"`
	// Steps / PlanStatus 用于 EvPlan（计划模式）：步骤文本与对应进度（pending/doing/done）。
	Steps      []string `json:"steps,omitempty"`
	PlanStatus []string `json:"planStatus,omitempty"`
	// DurationMs / Meta 用于 EvToolEnd：工具耗时与结构化元信息（退出码 / ±行数…）。
	// ⚠ 耗时**不加 omitempty**：0ms 也要下发（UI 统一显示）。
	DurationMs int64     `json:"durationMs"`
	Meta       *ToolMeta `json:"meta,omitempty"`
	// Failed 表示这次工具**没成功**（执行出错 / 权限拒绝 / 用户未批准 / shell 非零退出码或超时）。
	// 由后端判定 —— 前端不必靠字符串前缀猜，直接据此渲染「错误卡 + 自动展开」。
	Failed bool `json:"failed,omitempty"`
}

// ToolMeta 是工具结果的**结构化元信息**（给 UI 显示，不喂模型）。
type ToolMeta struct {
	ExitCode  *int `json:"exitCode,omitempty"`
	TimedOut  bool `json:"timedOut,omitempty"`
	Cancelled bool `json:"cancelled,omitempty"`
	Added     *int `json:"added,omitempty"`
	Removed   *int `json:"removed,omitempty"`
}

// Runner 是一条对话的执行器（含审批等待与「始终允许」记忆）。一个对话一个 Runner。
type Runner struct {
	Client   *Client
	Registry *Registry
	Profile  Profile
	APIKey   string

	Permission      string
	WorkDir         string
	MaxSteps        int
	ToolOutputLimit int
	// Outputs 是「大输出托管」读写器（nil = 退化为头尾截断）。
	Outputs *OutputStore
	// TokenBudget 是「发给模型的上下文」预算（0 = 用 DefaultTokenBudget）。
	TokenBudget     int
	ApprovalTimeout time.Duration
	Emit            func(Event)

	mu        sync.Mutex
	approvals map[string]*pendingApproval
	always    map[string]bool
	textMode  bool
	apprSeq   int64
	// 上下文过长时的「压缩后重试」状态（每轮最多恢复一次）。
	compactRetries int
	forceBudget    int
}

type pendingApproval struct {
	ch  chan bool
	key string
}

// NewRunner 构造执行器（默认值取自护栏常量，可由调用方覆盖）。
func NewRunner(client *Client, reg *Registry) *Runner {
	return &Runner{
		Client:          client,
		Registry:        reg,
		Permission:      PermApprove,
		MaxSteps:        DefaultMaxSteps,
		ToolOutputLimit: DefaultToolOutputLimit,
		TokenBudget:     DefaultTokenBudget,
		ApprovalTimeout: time.Duration(DefaultApprovalTimeoutSec) * time.Second,
		approvals:       map[string]*pendingApproval{},
		always:          map[string]bool{},
	}
}

// SetPermission 更新权限档（对话进行中也可切）。
func (r *Runner) SetPermission(p string) {
	r.mu.Lock()
	r.Permission = p
	r.mu.Unlock()
}

// Permission_ 读取当前权限档。
func (r *Runner) Permission_() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Permission
}

// ApplyConfig 把一份配置快照**整包**应用到本 runner —— 对话 / 调用进行中也可切。
//
// 为什么要有它：此前这四个字段各有一个 setter、各记各的生效时机，
// 结果 MCP 侧只在 initMCP 里设过一次 ⇒ 用户在设置里改了「权限档 / 工作目录 /
// 工具输出上限 / 审批超时」，都得去点「重置 Token」才生效。
// 实测过最危险的方向：把档位改成 readonly 之后，MCP 写工具**照样执行**
// （回读配置已是 readonly，capture_control 仍然暂停了抓包）。
// 收成一个方法之后：调用方只记一个入口，谁热谁冷不再各记一遍；
// 字段合并与默认值兜底也藏在这里，不会在各个调用侧漂移。
//
// 各参数的零值语义（刻意不对称，见下）：
// - workDir 原样应用（空 = 无工作目录，与 NewRunner 后直接赋值一致）
// - toolOutputLimit <= 0 ⇒ 保持不变（不把上限悄悄放宽/清零）
// - permission 为空或非法 ⇒ **保持不变** —— 权限门绝不能被一次坏输入弄松
// - approvalTimeout <= 0 ⇒ 用默认 DefaultApprovalTimeoutSec
// （与 mcp_bridge.approvalTimeoutOf 的「0 = 默认」一致）
func (r *Runner) ApplyConfig(workDir string, toolOutputLimit int, permission string, approvalTimeout time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.WorkDir = workDir
	if toolOutputLimit > 0 {
		r.ToolOutputLimit = toolOutputLimit
	}
	if permission != "" && validPerm(permission) {
		r.Permission = permission
	}
	if approvalTimeout <= 0 {
		r.ApprovalTimeout = time.Duration(DefaultApprovalTimeoutSec) * time.Second
	} else {
		r.ApprovalTimeout = approvalTimeout
	}
}

// ResolveApproval 由 /api/ai/approve 调用：给某个待批请求答复。
// always=true 且 approved=true 时，把「工具|目标」记进本对话的始终允许表。
func (r *Runner) ResolveApproval(reqID string, approved, always bool) bool {
	r.mu.Lock()
	p := r.approvals[reqID]
	if p != nil && always && approved {
		r.always[p.key] = true
	}
	r.mu.Unlock()
	if p == nil {
		return false
	}
	select {
	case p.ch <- approved:
	default:
	}
	return true
}

// InitialMessages 构造一条新对话的起始消息（system + 会话语境 + 用户首问）。
func InitialMessages(systemPrompt, contextBlock, userText string) []Message {
	msgs := []Message{{Role: RoleSystem, Content: systemPrompt}}
	var first strings.Builder
	if strings.TrimSpace(contextBlock) != "" {
		first.WriteString(contextBlock)
		first.WriteString("\n")
	}
	if strings.TrimSpace(userText) != "" {
		first.WriteString(userText)
	}
	if first.Len() == 0 {
		first.WriteString("（无内容）")
	}
	msgs = append(msgs, Message{Role: RoleUser, Content: first.String()})
	return msgs
}

// Run 执行一轮（可能包含多次工具往返）。返回追加后的完整历史。
func (r *Runner) Run(ctx context.Context, history []Message) ([]Message, error) {
	msgs := append([]Message{}, history...)
	if r.Registry == nil {
		r.Registry = NewRegistry()
	}
	defs := r.Registry.Defs()

	skipCallingPhase := false
	for step := 0; step < r.MaxSteps; step++ {
		useText := r.isTextMode()
		req := ChatRequest{
			Messages:    msgs,
			Temperature: r.Profile.Temperature,
			MaxTokens:   r.Profile.MaxTokens,
			ExtraBody:   r.Profile.ExtraBody,
		}
		// 思考档位：只有「未显式关闭」时才带上（nil = 跟随上游默认）。
		if r.Profile.Reasoning == nil || *r.Profile.Reasoning {
			req.ReasoningEffort = r.Profile.ReasoningEffort
		}
		if useText {
			req.Messages = r.withToolsPrompt(msgs)
		} else {
			req.Tools = defs
		}

		// 上下文预算护栏：只裁「发给模型的」，历史本身不动（见 budget.go）。
		if budget := r.tokenBudget(); budget > 0 {
			if trimmed, st := TrimMessages(req.Messages, budget); st.Trimmed {
				req.Messages = trimmed
				msg := fmt.Sprintf("［已压缩上下文］缩短旧工具结果 %d 条、省略旧消息 %d 条（约 %d tokens 预算）",
					st.Shrunk, st.Dropped, budget)
				r.emit(Event{Type: EvCompact, Message: msg})
			}
		}

		if !skipCallingPhase {
			r.emit(Event{Type: EvPhase, Phase: "calling_model", Step: step + 1})
		}
		skipCallingPhase = false

		res, err := r.Client.StreamChat(ctx, r.Profile, r.APIKey, req, func(d StreamDelta) {
			if d.Content != "" {
				r.emit(Event{Type: EvDelta, Content: d.Content})
			}
			if d.Reasoning != "" {
				// 思考走独立事件：切片的**增量为空**时也要发（保持流式顺序）。
				r.emit(Event{Type: EvReasoning, Content: d.Reasoning})
			}
		})
		if err != nil {
			if budget := r.tokenBudget(); budget > 0 && r.compactRetries < 1 && LooksLikeContextTooLong(err) {
				r.compactRetries++
				r.forceBudget = budget * 6 / 10
				r.emit(Event{Type: EvPhase, Phase: "compacting_retry", Step: step + 1})
				r.emit(Event{Type: EvCompact, Message: "模型报上下文过长，已进一步压缩并重试一次"})
				skipCallingPhase = true
				step-- // 这次不算一步
				continue
			}
			// ② 原生协议失败且疑似「模型不支持工具」→ 自动降级文本协议重试一次。
			if !useText && r.Profile.ToolMode != ToolModeNative && len(defs) > 0 && looksLikeToolUnsupported(err) {
				r.setTextMode(true)
				r.emit(Event{Type: EvDelta, Content: "\n[当前模型不支持原生工具调用，已切换为文本工具协议重试]\n"})
				step-- // 这次不算一步
				continue
			}
			r.emit(Event{Type: EvError, Error: err.Error()})
			return msgs, err
		}

		var calls []ToolCall
		if useText {
			calls = parseTextToolCalls(res.Content)
		} else {
			calls = res.ToolCalls
		}
		if res.Usage != nil {
			r.emit(Event{Type: EvUsage, Usage: res.Usage})
		}

		if len(calls) == 0 {
			msgs = append(msgs, Message{Role: RoleAssistant, Content: res.Content})
			r.emit(Event{Type: EvDone})
			return msgs, nil
		}

		msgs = append(msgs, Message{Role: RoleAssistant, Content: res.Content, ToolCalls: calls})
		for _, tc := range calls {
			out := r.execTool(ctx, tc)
			if ctx.Err() != nil {
				r.emit(Event{Type: EvError, Error: "已停止"})
				return msgs, ctx.Err()
			}
			if useText {
				msgs = append(msgs, Message{Role: RoleUser, Content: "工具 " + tc.Function.Name + " 返回：\n" + out})
			} else {
				msgs = append(msgs, Message{Role: RoleTool, ToolCallID: tc.ID, Name: tc.Function.Name, Content: out})
			}
		}
	}
	r.emit(Event{Type: EvDone, Message: fmt.Sprintf("已达到最大工具步数 %d，停止。", r.MaxSteps)})
	return msgs, nil
}

// execTool 执行单个工具（含权限判定与审批等待）。
func (r *Runner) execTool(ctx context.Context, tc ToolCall) string {
	name := tc.Function.Name
	t, ok := r.Registry.Get(name)
	if !ok {
		res := "错误：未知工具 " + name
		r.emit(Event{Type: EvToolEnd, Tool: name, Result: res, Failed: true})
		return res
	}
	args := json.RawMessage(tc.Function.Arguments)
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	scope := name
	if t.Scope != nil {
		if s := strings.TrimSpace(t.Scope(args)); s != "" {
			scope = s
		}
	}
	key := name + "|" + scope

	// 审批预览（只展示，不喂模型）：文件改动 diff / 命令原文等。
	preview := ""
	if t.Preview != nil {
		preview = ToolResultLimit(t.Preview(args), 8*1024)
	}

	r.emit(Event{Type: EvToolStart, Tool: name, Args: string(args)})

	// 「会改状态」的判定：优先用 MutatingFromArgs（同一工具里有的 action 只读、有的会改）。
	mutating := t.Mutating
	if t.MutatingFromArgs != nil {
		mutating = t.MutatingFromArgs(args)
	}

	if mutating {
		switch r.Permission_() {
		case PermReadOnly:
			res := "已拒绝：当前为只读权限，不能执行 " + name
			r.emit(Event{Type: EvToolEnd, Tool: name, Result: res, Failed: true})
			return res
		case PermApprove:
			if !r.alwaysAllowed(key) && !r.askApproval(ctx, name, scope, key, preview) {
				res := "用户未批准该操作，已跳过。"
				r.emit(Event{Type: EvToolEnd, Tool: name, Result: res, Failed: true})
				return res
			}
		case PermFull:
			// 完全档：越出工作目录的写操作仍要确认（SPEC §5.3）。
			if r.outsideWorkDir(t, args) && !r.alwaysAllowed(key) && !r.askApproval(ctx, name, scope, key, preview) {
				res := "用户未批准越界操作，已跳过。"
				r.emit(Event{Type: EvToolEnd, Tool: name, Result: res, Failed: true})
				return res
			}
		}
	}

	started := time.Now()
	out, err := t.Run(ctx, args)
	elapsed := time.Since(started).Milliseconds()
	if err != nil {
		res := "执行出错：" + err.Error()
		r.emit(Event{Type: EvToolEnd, Tool: name, Result: res, DurationMs: elapsed, Failed: true})
		return res
	}
	res := out
	if r.Outputs != nil {
		// 超限 ⇒ 全文落「托管文件」，模型只看到摘要 + 路径（可再 read_file/search_files 找回）。
		res = r.Outputs.Shorten(name, out, r.ToolOutputLimit)
	} else {
		res = ToolResultLimit(out, r.ToolOutputLimit)
	}
	ev := Event{Type: EvToolEnd, Tool: name, Result: res, DurationMs: elapsed}
	// 元信息从**未截断**的原文里取（截断后可能把 `+12 -3 行` 那截掉）。
	if t.Meta != nil {
		ev.Meta = t.Meta(args, out)
	}
	// shell 非零退出码 / 超时也算「没成功」⇒ UI 会渲染成错误卡并自动展开。
	if ev.Meta != nil && (ev.Meta.TimedOut || (ev.Meta.ExitCode != nil && *ev.Meta.ExitCode != 0)) {
		ev.Failed = true
	}
	r.emit(ev)
	return res
}

// CallTool 以「外部调用方」身份执行一个工具，复用与 execTool 完全相同的
// 权限门、审批、执行与截断逻辑。
//
// 为什么需要它：MCP server 要调工具，但它不是 agent 循环的一部分——没有
// ToolCall、也不该被塞进对话历史。而 execTool 是私有且返回 string（把
// 「拒绝」「出错」都揉进了文本）。这里给一个能区分成败的入口，避免 MCP
// 侧再写一份权限判定（那必然会与这份漂移）。
//
// 与 execTool 的差异只有两点，都是有意为之：
// 1. 返回值多一个 error：拒绝/超时/执行失败都用 error 表达，调用方（MCP）
// 据此把结果标成 IsError，让模型能看见并自我纠正。
// 2. 不写 Outputs 托管文件：那是给内置 agent 的 read_file 用的，外部
// 客户端没有那个工具，给了路径也读不到。仍按 ToolOutputLimit 截断。
//
// 不变的部分（关键）：权限三档、alwaysAllowed 记忆、审批事件、Scope 解析、
// Preview 生成、emit 事件——全部与内置 agent 走同一行代码。
func (r *Runner) CallTool(ctx context.Context, name string, args json.RawMessage) (string, error) {
	t, ok := r.Registry.Get(name)
	if !ok {
		return "", fmt.Errorf("未知工具 %s", name)
	}
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}

	scope := name
	if t.Scope != nil {
		if s := strings.TrimSpace(t.Scope(args)); s != "" {
			scope = s
		}
	}
	key := name + "|" + scope

	preview := ""
	if t.Preview != nil {
		preview = ToolResultLimit(t.Preview(args), 8*1024)
	}

	r.emit(Event{Type: EvToolStart, Tool: name, Args: string(args)})

	mutating := t.Mutating
	if t.MutatingFromArgs != nil {
		mutating = t.MutatingFromArgs(args)
	}

	if mutating {
		switch r.Permission_() {
		case PermReadOnly:
			res := "已拒绝：当前为只读权限，不能执行 " + name
			r.emit(Event{Type: EvToolEnd, Tool: name, Result: res, Failed: true})
			return "", errors.New(res)
		case PermApprove:
			if !r.alwaysAllowed(key) && !r.askApproval(ctx, name, scope, key, preview) {
				res := "用户未批准该操作，已跳过。"
				r.emit(Event{Type: EvToolEnd, Tool: name, Result: res, Failed: true})
				return "", errors.New(res)
			}
		case PermFull:
			if r.outsideWorkDir(t, args) && !r.alwaysAllowed(key) && !r.askApproval(ctx, name, scope, key, preview) {
				res := "用户未批准越界操作，已跳过。"
				r.emit(Event{Type: EvToolEnd, Tool: name, Result: res, Failed: true})
				return "", errors.New(res)
			}
		}
	}

	started := time.Now()
	out, err := t.Run(ctx, args)
	elapsed := time.Since(started).Milliseconds()
	if err != nil {
		res := "执行出错：" + err.Error()
		r.emit(Event{Type: EvToolEnd, Tool: name, Result: res, DurationMs: elapsed, Failed: true})
		return "", err
	}

	res := ToolResultLimit(out, r.ToolOutputLimit)
	ev := Event{Type: EvToolEnd, Tool: name, Result: res, DurationMs: elapsed}
	if t.Meta != nil {
		ev.Meta = t.Meta(args, out)
	}
	if ev.Meta != nil && (ev.Meta.TimedOut || (ev.Meta.ExitCode != nil && *ev.Meta.ExitCode != 0)) {
		ev.Failed = true
	}
	r.emit(ev)
	return res, nil
}

// askApproval 发审批事件并阻塞等待（超时 / ctx 取消 = 不批准）。
func (r *Runner) askApproval(ctx context.Context, tool, scope, key, preview string) bool {
	reqID := fmt.Sprintf("ap_%d", atomic.AddInt64(&r.apprSeq, 1))
	p := &pendingApproval{ch: make(chan bool, 1), key: key}
	r.mu.Lock()
	r.approvals[reqID] = p
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.approvals, reqID)
		r.mu.Unlock()
	}()
	r.emit(Event{Type: EvApproval, RequestID: reqID, Tool: tool, Scope: scope, Preview: preview})

	timeout := r.ApprovalTimeout
	if timeout <= 0 {
		timeout = time.Duration(DefaultApprovalTimeoutSec) * time.Second
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case v := <-p.ch:
		return v
	case <-timer.C:
		r.emit(Event{Type: EvDelta, Content: "\n[审批超时，已自动取消该操作]\n"})
		// 通知 UI 撤卡：仅删除 Runner 本地记录不会清理已渲染的审批卡。
		r.emit(Event{Type: EvApprovalExpired, RequestID: reqID, Tool: tool, Scope: scope})
		return false
	case <-ctx.Done():
		r.emit(Event{Type: EvApprovalExpired, RequestID: reqID, Tool: tool, Scope: scope})
		return false
	}
}

// tokenBudget 返回本轮的上下文预算；「上下文过长」重试过一次后按更紧的 forceBudget 走。
func (r *Runner) tokenBudget() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.forceBudget > 0 {
		return r.forceBudget
	}
	return r.TokenBudget
}

func (r *Runner) alwaysAllowed(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.always[key]
}

// outsideWorkDir 判断工具触及的路径是否越出工作目录。
func (r *Runner) outsideWorkDir(t *Tool, args json.RawMessage) bool {
	if t.Paths == nil || strings.TrimSpace(r.WorkDir) == "" {
		return false
	}
	root := filepath.Clean(r.WorkDir)
	for _, p := range t.Paths(args) {
		if p == "" {
			continue
		}
		abs := p
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(root, abs)
		}
		abs = filepath.Clean(abs)
		rel, err := filepath.Rel(root, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			return true
		}
	}
	return false
}

func (r *Runner) isTextMode() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.textMode
}

func (r *Runner) setTextMode(v bool) {
	r.mu.Lock()
	r.textMode = v
	r.mu.Unlock()
}

func (r *Runner) emit(e Event) {
	if r.Emit != nil {
		r.Emit(e)
	}
}

// withToolsPrompt 在文本协议下，把工具说明作为一条 system 消息插进消息流。
func (r *Runner) withToolsPrompt(msgs []Message) []Message {
	prompt := r.toolsPrompt()
	if len(msgs) == 0 {
		return []Message{{Role: RoleSystem, Content: prompt}}
	}
	out := make([]Message, 0, len(msgs)+1)
	out = append(out, msgs[0])
	out = append(out, Message{Role: RoleSystem, Content: prompt})
	out = append(out, msgs[1:]...)
	return out
}

func (r *Runner) toolsPrompt() string {
	var b strings.Builder
	b.WriteString("工具调用协议（本模型不支持原生 function calling，请严格遵守）：\n")
	b.WriteString("需要调用工具时，**只**输出一个 JSON 代码块，不要额外解释：\n")
	b.WriteString("```json\n{\"tool\":\"<工具名>\",\"arguments\":{...}}\n```\n")
	b.WriteString("一次只调用一个工具；工具结果会以「工具 X 返回：」的形式回给你。\n")
	b.WriteString("可用工具：\n")
	for _, d := range r.Registry.Defs() {
		params, _ := json.Marshal(d.Function.Parameters)
		fmt.Fprintf(&b, "- %s: %s\n  参数: %s\n", d.Function.Name, d.Function.Description, string(params))
	}
	return b.String()
}

// looksLikeToolUnsupported 判断错误是否像「模型不接受 tools 参数」。
func looksLikeToolUnsupported(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	for _, kw := range []string{"tool", "function", "unsupported", "400", "unknown field"} {
		if strings.Contains(s, kw) {
			return true
		}
	}
	return false
}

// parseTextToolCalls 从文本协议输出里解析工具调用。
func parseTextToolCalls(content string) []ToolCall {
	var raws []string
	rest := content
	for {
		i := strings.Index(rest, "```")
		if i < 0 {
			break
		}
		rest = rest[i+3:]
		if j := strings.IndexByte(rest, '\n'); j >= 0 {
			rest = rest[j+1:]
		} else {
			break
		}
		k := strings.Index(rest, "```")
		if k < 0 {
			break
		}
		raws = append(raws, rest[:k])
		rest = rest[k+3:]
	}
	if len(raws) == 0 {
		if s := lastToolObject(content); s != "" {
			raws = append(raws, s)
		}
	}
	var out []ToolCall
	for _, raw := range raws {
		var tc struct {
			Tool      string          `json:"tool"`
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(raw)), &tc) != nil {
			continue
		}
		name := tc.Tool
		if name == "" {
			name = tc.Name
		}
		if name == "" {
			continue
		}
		args := "{}"
		if len(tc.Arguments) > 0 {
			args = string(tc.Arguments)
		}
		out = append(out, ToolCall{
			ID:       fmt.Sprintf("text_%d_%s", len(out), name),
			Type:     "function",
			Function: ToolCallFunction{Name: name, Arguments: args},
		})
	}
	return out
}

// lastToolObject 兜底：在没有代码围栏时，从后往前找一个含 "tool" 的 JSON 对象。
func lastToolObject(content string) string {
	for i := len(content) - 1; i >= 0; i-- {
		if content[i] != '{' {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(content[i:]))
		var m map[string]any
		if err := dec.Decode(&m); err != nil {
			continue
		}
		if _, ok := m["tool"]; ok {
			return content[i : i+int(dec.InputOffset())]
		}
	}
	return ""
}
