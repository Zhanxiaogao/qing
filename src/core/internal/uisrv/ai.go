package uisrv

import (
	"qing/core/internal/i18n"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"qing/core/internal/ai"
	"strings"
	"sync"
	"time"
)

// aiContextBodyLimit 是喂给模型的单条正文上限（SPEC §4.1：默认 64KB）。
const aiContextBodyLimit = 64 * 1024

// aiConv 是一条对话的服务端状态。
// runMu 串行化同一对话的执行轮次，防止插队（先 stop 再立刻发起新 chat）时并发读写 messages。
type aiConv struct {
	mu         sync.Mutex
	runMu      sync.Mutex
	running    bool
	turnSeq    int64
	messages   []ai.Message
	runner     *ai.Runner
	cancel     context.CancelFunc
	flowIDs    []string
	lastCtxKey string
}

// aiFlowRef 是前端选中的一条会话及其来源批次。
// Batch 为空 = 实时列表；file:... = 文件标签；fav:/fav = 我的收藏；其它 = 历史批次。
type aiFlowRef struct {
	ID    string `json:"id"`
	Batch string `json:"batch,omitempty"`
}

// initAI 在 New 里调用：把 AI 配置/客户端/对话表挂到 Server 上。
func (a *Server) initAI() {
	if a.configPath != "" {
		a.aiStore = ai.NewStoreInDir(filepath.Dir(a.configPath))
	}
	a.aiClient = ai.NewClient()
	a.aiConvs = map[string]*aiConv{}
	a.aiWorkDirDefault = defaultAIWorkDir()
	if a.configPath != "" {
		a.aiOutputs = ai.NewOutputStore(filepath.Join(filepath.Dir(a.configPath), "ai-output"))
	}
}

// defaultAIWorkDir 是「用户没设工作目录」时的回退根目录（**不落盘**，只在运行时生效）。
//
// 取值顺序（存在即用）：exe 旁的 `..\qing` → `..\..\qing` → 当前目录下的 `qing` → exe 目录。
// 前两条服务于「本仓库里跑本体/内核」这一主用途（便于 AI 读写本项目源码）；
// 交付到别处时自然落到「exe 所在目录」，也是合理的默认。
func defaultAIWorkDir() string {
	tryDirs := make([]string, 0, 6)
	if exe, err := os.Executable(); err == nil && exe != "" {
		d := filepath.Dir(exe)
		tryDirs = append(tryDirs,
			filepath.Join(d, "..", "qing"),
			filepath.Join(d, "..", "..", "qing"),
		)
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		tryDirs = append(tryDirs, filepath.Join(wd, "qing"))
	}
	for _, c := range tryDirs {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			return filepath.Clean(c)
		}
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	if exe, err := os.Executable(); err == nil && exe != "" {
		return filepath.Dir(exe)
	}
	return ""
}

// aiWorkDir 返回实际使用的工作目录：设置里填了就用它，否则用运行时回退。
func (a *Server) aiWorkDir(cfg ai.PublicConfig) string {
	if strings.TrimSpace(cfg.WorkDir) != "" {
		return strings.TrimSpace(cfg.WorkDir)
	}
	return a.aiWorkDirDefault
}

// ---- 配置 ----

func (a *Server) aiConfigPayload() map[string]any {
	snap := a.aiStore.Snapshot()
	return map[string]any{
		"config":    snap,
		"presets":   ai.Presets(),
		"templates": ai.DefaultTaskTemplates(),
		// effectiveWorkDir 是「实际会用哪个目录」——设置里没填时由后端给出回退值，
		// 前端把它当占位提示显示（避免用户以为「空 = 没有工作目录」）。
		"effectiveWorkDir": a.aiWorkDir(snap),
		// effectiveSearchUrl 同理：web_search 实际打哪个地址（空 = 内置默认）。
		"effectiveSearchUrl": a.aiSearchURL(snap),
		// 可选的官方搜索源（供设置页渲染下拉）。
		"searchProviders": func() []map[string]string {
			names := ai.SearchProviderNames()
			out := make([]map[string]string, 0, len(names))
			for _, id := range ai.SearchProviderIDs() {
				out = append(out, map[string]string{"id": id, "name": names[id]})
			}
			return out
		}(),
	}
}

// aiSearchURL 返回实际使用的搜索地址模板（空 = 内置默认）。
func (a *Server) aiSearchURL(cfg ai.PublicConfig) string {
	if s := strings.TrimSpace(cfg.SearchURL); s != "" {
		return s
	}
	return ai.DefaultSearchURL
}

func (a *Server) handleAIConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, a.aiConfigPayload())

	case http.MethodPut, http.MethodPost:
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
			return
		}
		in, err := ai.DecodeUpdate(raw)
		if err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		if _, err := a.aiStore.Update(in); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// 热同步：改完就生效，不必让用户去点「重置 Token」。
		// （此前缺这一行，导致 MCP 侧一直按进程启动时的旧档位执行 ——
		// 最危险的方向是「降成只读后写工具照样能跑」。）
		a.syncMCPRunnerFromConfig()
		writeJSON(w, 200, a.aiConfigPayload())

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) handleAIPing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ProfileID string `json:"profileId"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_ = json.Unmarshal(raw, &in)
	prof, ok := a.aiStore.GetProfile(in.ProfileID)
	if !ok {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrAiProfileNotFound), http.StatusBadRequest)
		return
	}
	key, err := a.aiStore.ResolveKey(in.ProfileID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := a.aiClient.PingProfile(r.Context(), prof, key); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, 200, map[string]any{"status": "ok"})
}

// handleAIModels 拉取上游的模型清单与能力元数据（「是否支持思考 / 档位」以上游为准）。
//
// 两种用法：
//
// GET /api/ai/models?profileId=X 用已存的 profile（Key 走 DPAPI 解密）
// POST /api/ai/models {baseUrl,apiKey,headers,profileId?}
// 用**编辑器里现填的**参数（新增 profile 还没保存时也能「从上游获取」）；
// apiKey 为空且给了 profileId ⇒ 回退用已存的 Key（用户没重新输 Key 的常见情形）。
func (a *Server) handleAIModels(w http.ResponseWriter, r *http.Request) {
	var (
		prof ai.Profile
		key  string
	)
	switch r.Method {
	case http.MethodGet:
		id := strings.TrimSpace(r.URL.Query().Get("profileId"))
		if id == "" {
			id = a.aiStore.Snapshot().ActiveID
		}
		p, ok := a.aiStore.GetProfile(id)
		if !ok {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrAiProfileNotFound), http.StatusBadRequest)
			return
		}
		prof = p
		key, _ = a.aiStore.ResolveKey(id)

	case http.MethodPost:
		var in struct {
			ProfileID string            `json:"profileId"`
			BaseURL   string            `json:"baseUrl"`
			APIKey    string            `json:"apiKey"`
			Headers   map[string]string `json:"headers"`
		}
		raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err := json.Unmarshal(raw, &in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		var stored ai.Profile
		if in.ProfileID != "" {
			if p, ok := a.aiStore.GetProfile(in.ProfileID); ok {
				stored = p
			}
		}
		prof = stored
		prof.BaseURL = strings.TrimSpace(in.BaseURL)
		if prof.BaseURL == "" {
			prof.BaseURL = stored.BaseURL
		}
		key = in.APIKey
		if key == "" && in.ProfileID != "" {
			key, _ = a.aiStore.ResolveKey(in.ProfileID)
		}
		if len(in.Headers) > 0 {
			prof.Headers = in.Headers
		}

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if strings.TrimSpace(prof.BaseURL) == "" {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrAiBaseUrlEmpty), http.StatusBadRequest)
		return
	}
	models, err := a.aiClient.ListModels(r.Context(), prof, key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, 200, map[string]any{"status": "ok", "models": models})
}

// ---- 对话（SSE）----
func (a *Server) handleAIChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 32<<20)) // 放宽到 32MB：要装 base64 图片（单轮 ≤4 张 × ≤5MB）
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var in struct {
		ConversationID string   `json:"conversationId"`
		FlowIDs        []string `json:"flowIds"`
		Message        string   `json:"message"`
		Permission     string   `json:"permission"`
		ProfileID      string   `json:"profileId"`
		// Model 是本轮指定的模型（AI 窗口的模型浮层）。空 = 用 profile 的默认模型；
		// 非空只覆盖**这一次请求**，不回写 profile（与 reasoningEffort 同口径）。
		Model string `json:"model"`
		// ReasoningEffort 是**本轮**的思考档位覆盖（AI 窗口底部的档位下拉）。
		//
		// 为什么单独加：profile 里的 `reasoningEffort` 是「持久默认值」，而档位在设置页
		// 「默认不预选」（跟随上游）。实测 Workbuddy 这类网关**不带** reasoning_effort 时
		// 会把本该独立的 reasoning 字段**并进正文 content** ⇒ UI 思考框空白、答案里却带推理。
		// 所以运行时需要一个能按轮覆盖、且**不污染 profile** 的入口。
		// 空 = 不覆盖（用 profile 的值）。
		ReasoningEffort string `json:"reasoningEffort"`
		// Images 是随本轮发送的图片（多模态）。服务端会再做一次兜底校验。
		Images []ai.ImageRef `json:"images"`
		// Flows 是前端**内联**带过来的会话正文（原样是 proxy.Flow 的 JSON）。
		//
		// 为什么需要它：会话可能只存在于「历史批次」里 —— 批次是**纯前端**概念
		// （IndexedDB），后端实时列表里根本没有 ⇒ 只靠 flowIds 查不到正文。
		// 有了它，实时会话与历史批次就走同一条路（前端能拿到什么就送什么）。
		Flows json.RawMessage `json:"flows"`
		// FlowRefs 是选中会话的权威定位（id + 来源批次）。
		// Flows 只是摘要，正文/头可能缺失；有 FlowRefs 时后端按来源回源取完整件。
		FlowRefs []aiFlowRef `json:"flowRefs"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(in.Message) == "" && len(in.Images) == 0 {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrAiMsgEmpty), http.StatusBadRequest)
		return
	}
	if err := ai.ValidateImages(in.Images); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	cfg := a.aiStore.Snapshot()
	if in.ConversationID == "" {
		in.ConversationID = fmt.Sprintf("conv-%d", time.Now().UnixNano())
	}
	profID := in.ProfileID
	if profID == "" {
		profID = cfg.ActiveID
	}
	prof, ok := a.aiStore.GetProfile(profID)
	if !ok || prof.BaseURL == "" {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrAiNoProfile), http.StatusBadRequest)
		return
	}
	// 本轮模型覆盖：只改这次请求用的副本，不回写 profile。
	if m := strings.TrimSpace(in.Model); m != "" {
		prof.Model = m
	}
	if prof.Model == "" {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrAiNoModel), http.StatusBadRequest)
		return
	}
	// 本轮档位覆盖：只改这一次请求用的副本，**不回写 profile**（profile 的
	// reasoningEffort 语义是「持久默认值」，被每轮 UI 覆写会让设置页显示失真）。
	effort := strings.TrimSpace(in.ReasoningEffort)
	if effort != "" {
		prof.ReasoningEffort = effort
	}
	key, _ := a.aiStore.ResolveKey(profID)

	permission := in.Permission
	if permission == "" {
		permission = cfg.DefaultPermission
	}
	workDir := a.aiWorkDir(cfg)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// 在争用 runMu 前就先建立 SSE 响应头并下发 meta，确保插队等待上一轮收尾时前端立刻有流式反馈。
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	send := func(e ai.Event) {
		data, _ := json.Marshal(e)
		_, _ = w.Write([]byte("data: "))
		_, _ = w.Write(data)
		_, _ = w.Write([]byte("\n\n"))
		fl.Flush()
	}
	send(ai.Event{Type: "meta", Message: in.ConversationID})

	conv := a.aiConvFor(in.ConversationID)
	if !conv.runMu.TryLock() {
		send(ai.Event{Type: ai.EvPhase, Phase: "waiting_prev"})
		locked := make(chan struct{})
		go func() {
			conv.runMu.Lock()
			close(locked)
		}()
		select {
		case <-locked:
		case <-ctx.Done():
			go func() {
				<-locked
				conv.runMu.Unlock()
			}()
			return
		}
	}
	defer conv.runMu.Unlock()
	if ctx.Err() != nil {
		return
	}

	send(ai.Event{Type: ai.EvPhase, Phase: "assembling_context"})

	// 组装上下文（只有选中集合变化或首轮时才重算，避免每轮重复塞大段正文）。
	// FlowRefs 是权威定位：按来源回源取完整件，前端内联的摘要只作为补充/兜底。
	ctxBlock := a.aiBuildContext(in.FlowIDs, aiContextBodyLimit)
	if len(in.FlowRefs) > 0 {
		if b := a.aiBuildContextFromRefs(in.FlowRefs, in.Flows, aiContextBodyLimit); b != "" {
			ctxBlock = b
		}
	} else if len(in.Flows) > 0 {
		if b := a.aiBuildContextFromRaw(in.Flows, aiContextBodyLimit); b != "" {
			ctxBlock = b
		}
	}
	activeSources := aiActiveSources(in.FlowRefs)

	conv.mu.Lock()
	conv.running = true
	conv.turnSeq++
	myTurn := conv.turnSeq
	reg := a.aiRegistry(workDir, prof, key, cfg, send, activeSources)
	if conv.runner == nil {
		conv.runner = ai.NewRunner(a.aiClient, reg)
	}
	conv.runner.Client = a.aiClient
	conv.runner.Registry = reg
	conv.runner.Profile = prof
	conv.runner.APIKey = key
	conv.runner.WorkDir = workDir
	conv.runner.MaxSteps = cfg.MaxSteps
	conv.runner.ToolOutputLimit = cfg.ToolOutputLimit
	conv.runner.TokenBudget = cfg.TokenBudget
	conv.runner.Outputs = a.aiOutputs
	conv.runner.ApprovalTimeout = time.Duration(cfg.ApprovalTimeoutSec) * time.Second
	conv.runner.SetPermission(permission)
	conv.runner.Emit = send
	conv.cancel = cancel

	ctxKey := strings.Join(in.FlowIDs, ",")
	if len(in.FlowRefs) > 0 {
		parts := make([]string, 0, len(in.FlowRefs))
		for _, ref := range in.FlowRefs {
			parts = append(parts, ref.Batch+":"+ref.ID)
		}
		ctxKey = strings.Join(parts, ",")
	}
	sysPrompt := a.buildAISystemPrompt()
	switch {
	case len(conv.messages) == 0:
		conv.messages = ai.InitialMessages(sysPrompt, ctxBlock, in.Message)
	case ctxKey != conv.lastCtxKey && ctxBlock != "":
		if conv.messages[0].Role == ai.RoleSystem {
			conv.messages[0].Content = sysPrompt
		}
		// 上下文变了：保留历史，插入一条「上下文已更新」的说明 + 新上下文。
		conv.messages = append(conv.messages,
			ai.Message{Role: ai.RoleUser, Content: fmt.Sprintf("（我重新选择了 %d 条会话，以下是最新上下文）\n%s\n%s", len(in.FlowIDs), ctxBlock, in.Message)})
	default:
		if conv.messages[0].Role == ai.RoleSystem {
			conv.messages[0].Content = sysPrompt
		}
		conv.messages = append(conv.messages, ai.Message{Role: ai.RoleUser, Content: in.Message})
	}
	// 图片挂到本轮的 user 消息上（三个分支的末条都是 user）。
	if len(in.Images) > 0 && len(conv.messages) > 0 {
		conv.messages[len(conv.messages)-1].Images = in.Images
	}
	conv.flowIDs = in.FlowIDs
	conv.lastCtxKey = ctxKey
	runner := conv.runner
	history := append([]ai.Message{}, conv.messages...)
	conv.mu.Unlock()
	if ctx.Err() != nil {
		return
	}

	out, runErr := runner.Run(ctx, history)

	conv.mu.Lock()
	// 存回会话历史前把图片 base64 清掉（只留 `[图片]` 占位）：避免内存长期压着几 MB，
	// 也正好符合「图片只发该轮」的口径。
	conv.messages = ai.StripImages(out)
	if conv.turnSeq == myTurn {
		conv.running = false
		conv.cancel = nil
	}
	conv.mu.Unlock()

	// 对话历史（P2）：开关开着才落盘；只记本轮新增的部分。
	if cfg.HistoryEnabled && len(out) > len(history) {
		answer, tools := aiHistoryFromMessages(out[len(history):])
		a.appendAIHistory(aiHistoryRecord{
			TS:             time.Now().Format(time.RFC3339),
			ConversationID: in.ConversationID,
			FlowIDs:        in.FlowIDs,
			Question:       in.Message,
			Answer:         answer,
			Tools:          tools,
			Images:         a.saveHistoryImages(in.Images),
		})
	}

	if runErr != nil {
		send(ai.Event{Type: ai.EvError, Error: runErr.Error()})
	}
	send(ai.Event{Type: "end"})
	_ = fl
}

func (a *Server) aiConvFor(id string) *aiConv {
	a.aiMu.Lock()
	defer a.aiMu.Unlock()
	c := a.aiConvs[id]
	if c == nil {
		c = &aiConv{}
		a.aiConvs[id] = c
	}
	return c
}

// handleAIProfileModels 追加 / 删除某个接入点的可选模型清单。
//
// POST /api/ai/profile/models {profileId, add:[], remove:[]}
//
// 为什么要专用端点：/api/ai/config 的 profiles 是整表覆盖，AI 窗口与设置窗
// 同时改会互相覆盖；这里由 Store 在锁内做读改写。
func (a *Server) handleAIProfileModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ProfileID string   `json:"profileId"`
		Add       []string `json:"add"`
		Remove    []string `json:"remove"`
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}
	id := strings.TrimSpace(in.ProfileID)
	if id == "" {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrAiProfileIdEmpty), http.StatusBadRequest)
		return
	}
	cfg, err := a.aiStore.UpdateProfileModels(id, in.Add, in.Remove)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, 200, map[string]any{"status": "ok", "config": cfg})
}

func (a *Server) handleAIApprove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ConversationID string `json:"conversationId"`
		RequestID      string `json:"requestId"`
		Approved       bool   `json:"approved"`
		Always         bool   `json:"always"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err := json.Unmarshal(raw, &in); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}
	a.aiMu.Lock()
	conv := a.aiConvs[in.ConversationID]
	a.aiMu.Unlock()
	var rn *ai.Runner
	if conv != nil {
		conv.mu.Lock()
		rn = conv.runner
		conv.mu.Unlock()
	}
	if rn == nil {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrAiChatNotFound), http.StatusNotFound)
		return
	}
	if !rn.ResolveApproval(in.RequestID, in.Approved, in.Always) {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrAiApprovalNotFound), http.StatusNotFound)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (a *Server) handleAIStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ConversationID string `json:"conversationId"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_ = json.Unmarshal(raw, &in)
	a.aiMu.Lock()
	conv := a.aiConvs[in.ConversationID]
	a.aiMu.Unlock()
	if conv != nil {
		conv.mu.Lock()
		cancelFn := conv.cancel
		conv.mu.Unlock()
		if cancelFn != nil {
			cancelFn()
		}
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (a *Server) handleAIReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		ConversationID string `json:"conversationId"`
	}
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	_ = json.Unmarshal(raw, &in)
	a.aiMu.Lock()
	delete(a.aiConvs, in.ConversationID)
	a.aiMu.Unlock()
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// buildAISystemPrompt 以内置权威提示词为基底，实时拼接当前运行配置快照。
// 每次对话与多轮续聊都动态生成，确保用户中途切换开关或增删规则后 AI 立即感知。
func (a *Server) buildAISystemPrompt() string {
	var b strings.Builder
	b.WriteString(ai.DefaultSystemPrompt)
	b.WriteString("\n\n【当前 qing 运行配置快照】\n")

	a.cfgMu.Lock()
	cfg := a.cfg
	a.cfgMu.Unlock()

	onOff := func(v bool) string {
		if v {
			return "开"
		}
		return "关"
	}

	capturing := cfg.Capturing
	if !capturing && a.srv != nil {
		if running, _ := a.srv.Status(); running {
			capturing = true
		}
	}
	fmt.Fprintf(&b, "- 代理监听：%s %s｜抓包=%s｜系统代理=%s｜管理 API=%s\n",
		cfg.ProxyType, listenAddr(cfg), onOff(capturing), onOff(cfg.SystemProxy), a.APIAddr())

	a.sslmu.Lock()
	sslCfg := a.loadSSLProxying().Cfg
	a.sslmu.Unlock()
	sslProfileName := "无"
	sslProfileMode := ""
	if act := sslCfg.Active(); act != nil {
		sslProfileName = act.Name
		sslProfileMode = string(act.Mode)
	}
	autoBypassCount := 0
	if a.srv != nil {
		autoBypassCount = len(a.srv.AutoBypassList())
	}
	fmt.Fprintf(&b, "- HTTPS/SSL：解密=%s｜策略=%s(%s)｜失败自动绕行=%s（静默断连=%s，同父域联动=%s，临时绕行 %d 条）\n",
		onOff(sslCfg.IsEnabled), sslProfileName, sslProfileMode, onOff(sslCfg.AutoBypassEnabled()),
		onOff(sslCfg.AutoBypassSilentPinEnabled()), onOff(sslCfg.AutoBypassPromoteParentEnabled()), autoBypassCount)

	upOn := cfgUpstreamEnabled(cfg)
	if upOn {
		fmt.Fprintf(&b, "- 二级代理：开（%s，mode=%s）\n", redactProxyURL(cfg.UpstreamProxy), cfg.UpstreamProxyMode)
	} else {
		b.WriteString("- 二级代理：关\n")
	}

	if a.srv != nil {
		rwCfg := a.srv.RewriteConfig()
		rwOn := rwCfg != nil && rwCfg.Enabled
		rwN := len(a.srv.Rules())

		bp := a.srv.Breakpoints()
		bpOn := bp != nil && bp.Enabled
		bpN := 0
		if bp != nil {
			bpN = len(bp.Items)
		}

		gw := a.srv.GatewayConfig()
		gwOn := gw != nil && gw.Enabled
		gwN := 0
		if gw != nil {
			gwN = len(gw.Entries)
		}

		th := a.srv.ThrottleConfig()
		thOn := th != nil && th.Enabled
		thN := 0
		if th != nil {
			thN = len(th.Profiles)
		}

		extCfg := a.srv.ExtConfig()
		mirOn := extCfg != nil && extCfg.MirrorEnabled
		scrOn := extCfg != nil && extCfg.ScriptEnabled
		mirN, scrN := 0, 0
		for _, r := range a.srv.ExtRules() {
			if r == nil {
				continue
			}
			if r.Kind == "script" {
				scrN++
			} else if r.Kind == "mirror" {
				mirN++
			}
		}
		fmt.Fprintf(&b, "- 规则状态：重写(%s,%d条) / 断点(%s,%d条) / 网关(%s,%d条) / 限速(%s,%d条) / 镜像(%s,%d条) / 脚本(%s,%d条)\n",
			onOff(rwOn), rwN, onOff(bpOn), bpN, onOff(gwOn), gwN, onOff(thOn), thN, onOff(mirOn), mirN, onOff(scrOn), scrN)

		indep := a.aiIndependentSnapshot()
		checked := make([]string, 0, len(indep.Features))
		for _, f := range indep.Features {
			if f.Checked {
				checked = append(checked, f.Key)
			}
		}
		checkedText := "无"
		if len(checked) > 0 {
			checkedText = strings.Join(checked, ",")
		}
		aiProxyText := "未开启"
		if indep.AIProxy != "" {
			aiProxyText = indep.AIProxy
		}
		fmt.Fprintf(&b, "- AI 独立模式：总开关=%s｜已勾选=%s｜AI 调试端口=%s\n",
			onOff(indep.Enabled), checkedText, aiProxyText)
	}

	return b.String()
}
