package uisrv

import (
	"qing/core/internal/i18n"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"qing/core/internal/ai"
	"qing/core/internal/mcpsrv"
)

// mcpExposedToolNames 是「暴露给外部 MCP 客户端」的工具白名单。
//
// 为什么用白名单而不是「把 aiRegistry 全量透传」：aiRegistry 里有内置 agent
// 的特权工具（read_file / list_dir / search_files 等 fs 5 个 + write_file +
// edit_file + shell + web_search）和 2 个内部机制（update_plan / spawn_agent）。
// 把它们交给任意 MCP host 等于把本机文件系统与命令执行权外包出去。
// export_har 也不开：它写文件，且路径由远端传参决定，需要额外的越界校验。
//
// 这里只列内部名，实际实现来自 aiRegistry（单一真源，不另写一套）。
// 定板：MCP **不再分只读/写**、也没有审批——客户端调什么就执行什么。
// 这里只保留白名单本身（安全边界仍在：不暴露 fs/shell/web/plan/spawn/export_har）。
// TODO(mcp-tools)：后续按需补齐镜像与脚本规则的 CRUD 工具（覆盖
// capture_mirror_* / capture_script_*），加名字时同步 mcp_bridge_test.go 的期望值。
var mcpReadToolNames = []string{
	"list_flows",
	"get_flow",
	"read_other_flows",
	"get_stats",
	"get_raw",
	// ：设备列表（AI 指定设备前要先知道有哪些设备）
	"list_devices",
	"get_app_config",
}

var mcpWriteToolNames = []string{
	"replay",
	"rewrite_rules_crud",
	"breakpoint_rules_crud",
	"gateway_rules_crud",
	"capture_control",
	// ：AI 独立功能（六个可配置功能 + 设备/调试会话）
	"throttle_rules_crud",
	"mirror_rules_crud",
	"script_rules_crud",
	"ssl_proxying_crud",
	"begin_debug_session",
	"end_debug_session",
}

// mcpExposedToolNames 是白名单全集（只读在前、写在后）。
var mcpExposedToolNames = append(append([]string{}, mcpReadToolNames...), mcpWriteToolNames...)

// mcpState 是 MCP 端点的运行时状态。
type mcpState struct {
	mu     sync.RWMutex
	server *mcpsrv.Server
	// bodyStore 用于 get_flow 的 body 落盘
	bodyStore *mcpsrv.BodyStore
	// lastErr 记录初始化失败原因（MCP 窗口展示）
	lastErr string
	// audit 是最近 MCP 调用的环形台账（只读页面展示，不落盘、不记 body/参数值）。
	audit []mcpCallRecord
}

// mcpAuditLimit 是内存台账条数上限（用户定板：50 条，不落盘）。
const mcpAuditLimit = 50

// mcpCallRecord 是一次 MCP 工具调用的摘要。
// Args 只存**参数键名**（不含值）：够定位「改的是哪条规则」，
// 又不会把 URL/token 之类写进可截图的地方。
type mcpCallRecord struct {
	At       string   `json:"at"`
	Tool     string   `json:"tool"`
	Result   string   `json:"result"` // ok | denied | error
	Duration int64    `json:"durationMs"`
	Args     []string `json:"args,omitempty"`
}

// mcpBodyDir 返回 body 落盘目录（与 ai.json 同级的 mcp-body）。
func mcpBodyDir(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "mcp-body")
}

// mcpApprovalState 是「单卡队列」审批状态。
//
// 单卡的理由：MCP 客户端会并发调工具，堆多张卡会互相遮挡，用户根本分不清
// 哪张对应哪次调用；而 MCP 的写操作本身是低频的，一张一张处理完全够。
type mcpApprovalState struct {
	mu      sync.Mutex
	pending *mcpApprovalRequest
	runner  mcpRunnerRef
}

// mcpSubsState 是审批事件的 SSE 订阅者集合。
type mcpSubsState struct {
	mu sync.Mutex
	ch map[chan mcpApprovalRequest]struct{}
}

// initMCP 构造 MCP server（进程启动时调一次）。
//
// 失败不阻断启动：MCP 是附加能力，配坏了不该让抓包工具起不来。原因写进
// 启动日志与 mcpState.lastErr，设置页会显示「不可用 + 原因」。
func (a *Server) initMCP() {
	if a.configPath == "" {
		StartupLog("mcp", "skip", "no-config-path")
		return
	}

	store, err := mcpsrv.NewBodyStore(mcpBodyDir(a.configPath))
	if err != nil {
		a.setMCPError(err)
		return
	}

	cfg := a.aiStore.Snapshot()

	// MCP 不再走权限档/审批：runner 固定完全档，
	// 也不挂审批事件（Emits 为空 ⇒ 永远不会弹卡）。
	reg := a.aiRegistry(mcpWorkDir(cfg.WorkDir, a.aiWorkDirDefault), ai.Profile{}, "", cfg, func(ai.Event) {})
	runner := ai.NewRunner(a.aiClient, reg)
	runner.ApplyConfig(
		mcpWorkDir(cfg.WorkDir, a.aiWorkDirDefault),
		cfg.ToolOutputLimit,
		ai.PermFull,
		approvalTimeoutOf(cfg.ApprovalTimeoutSec),
	)
	a.mcpApproval.runner.set(runner)

	exposed, err := buildExposedTools(reg)
	if err != nil {
		a.setMCPError(err)
		return
	}

	StartupLog("mcp", "initPhase", "step=before-mcpsrv-new")
	srv, err := mcpsrv.New(mcpsrv.Options{
		Tools:   exposed,
		Invoker: mcpInvoker{a: a, runner: runner},
		Auth:    a.mcpAuthorize,
		Version: mcpServerVersion,
	})
	if err != nil {
		StartupLog("mcp", "initPhase", "step=mcpsrv-new-fail", "err", err.Error())
		a.setMCPError(err)
		return
	}
	StartupLog("mcp", "initPhase", "step=after-mcpsrv-new")

	a.mcp.mu.Lock()
	a.mcp.server = srv
	a.mcp.bodyStore = store
	a.mcp.lastErr = ""
	a.mcp.mu.Unlock()

	StartupLog("mcp", "ready", fmt.Sprintf("tools=%d token=%v", len(exposed), a.aiStore.MCPTokenEnabled()))
}

// mcpServerVersion 是上报给 MCP 客户端的版本号。
const mcpServerVersion = "1.0.0"

// mcpWorkDir 取工作目录（配置为空时用默认值）。
func mcpWorkDir(cfgWorkDir, def string) string {
	if strings.TrimSpace(cfgWorkDir) != "" {
		return cfgWorkDir
	}
	return def
}

func (a *Server) setMCPError(err error) {
	a.mcp.mu.Lock()
	a.mcp.lastErr = err.Error()
	a.mcp.mu.Unlock()
	StartupLog("mcp", "error", err.Error())
}

// buildExposedTools 按白名单从注册表挑工具，转成 mcpsrv 的形态。
// perm == 只读时**只挑只读工具**：写工具根本不注册，客户端 tools/list 里看不到。
func buildExposedTools(reg *ai.Registry) ([]mcpsrv.ExposedTool, error) {
	out := make([]mcpsrv.ExposedTool, 0, len(mcpExposedToolNames))
	for _, name := range mcpExposedToolNames {
		t, ok := reg.Get(name)
		if !ok {
			return nil, fmt.Errorf("白名单里的工具 %q 未在注册表中注册", name)
		}
		out = append(out, mcpsrv.ExposedTool{
			MCPName: mcpsrv.ToolPrefix + name,
			Tool:    t,
		})
	}
	return out, nil
}

// mcpBodyStore 返回当前的 body 落盘器（可能为 nil：MCP 未初始化时）。
//
// 为 nil 时 get_flow 仍可用，只是不落盘、仅内联前 8KB —— 抓包工具的核心
// 能力不该因为「MCP 没开」而消失（内置 AI 也在用这个工具）。
func (a *Server) mcpBodyStore() *mcpsrv.BodyStore {
	a.mcp.mu.RLock()
	defer a.mcp.mu.RUnlock()
	return a.mcp.bodyStore
}

// mcpInvoker 把 ai.Runner.CallTool 适配成 mcpsrv.Invoker，并顺手记一条内存台账。
// 台账只在调用**完成**时写一条，不在热路径上加锁或做解析以外的事。
type mcpInvoker struct {
	a      *Server
	runner *ai.Runner
}

func (v mcpInvoker) Invoke(ctx context.Context, toolName string, args json.RawMessage) (string, error) {
	start := time.Now()
	out, err := v.runner.CallTool(ctx, toolName, args)
	v.a.recordMCPCall(toolName, mcpResultOf(err), time.Since(start).Milliseconds(), args)
	return out, err
}

// mcpResultOf 把 error 归成三档（只用于台账展示，不改变行为）。
func mcpResultOf(err error) string {
	if err == nil {
		return "ok"
	}
	msg := err.Error()
	if strings.Contains(msg, "已拒绝") || strings.Contains(msg, "未批准") {
		return "denied"
	}
	return "error"
}

// recordMCPCall 往环形台账里写一条（不落盘、不记参数值、不记 body）。
func (a *Server) recordMCPCall(tool, result string, dur int64, args json.RawMessage) {
	rec := mcpCallRecord{
		At:       time.Now().Format("15:04:05"),
		Tool:     tool,
		Result:   result,
		Duration: dur,
		Args:     mcpArgKeys(args),
	}
	a.mcp.mu.Lock()
	a.mcp.audit = append(a.mcp.audit, rec)
	if n := len(a.mcp.audit); n > mcpAuditLimit {
		// 只留最近 N 条（一次性拷贝，避免底层数组一直变长）
		a.mcp.audit = append([]mcpCallRecord{}, a.mcp.audit[n-mcpAuditLimit:]...)
	}
	a.mcp.mu.Unlock()
}

// mcpArgKeys 取参数的**键名**（排序后），不取任何值。
func mcpArgKeys(args json.RawMessage) []string {
	if len(args) == 0 {
		return nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(args, &m); err != nil || len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// handleMCP 是 /mcp 的入口。
func (a *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	a.mcp.mu.RLock()
	srv := a.mcp.server
	a.mcp.mu.RUnlock()
	if srv == nil {
		http.Error(w, "mcp not available: "+a.mcplastErr(), http.StatusServiceUnavailable)
		return
	}
	srv.Handler().ServeHTTP(w, r)
}

func (a *Server) mcplastErr() string {
	a.mcp.mu.RLock()
	defer a.mcp.mu.RUnlock()
	return a.mcp.lastErr
}

// mcpStatus 是 GET /api/mcp 的返回（MCP 窗口用它渲染）。
type mcpStatus struct {
	Available bool   `json:"available"`
	Endpoint  string `json:"endpoint"`
	// Clients 是最近 5 分钟内有请求的 MCP 客户端数（悬停文案「X个MCP实例」用它）。
	// ⚠ 不是 session 数：会话只增不减，会把一个客户端算成上百个（见 mcpsrv/activity.go）。
	Clients int `json:"clients"`
	// TokenEnabled 是「访问令牌」开关；关闭 = 端点不校验令牌。
	TokenEnabled bool     `json:"tokenEnabled"`
	TokenCount   int      `json:"tokenCount"`
	Tools        []string `json:"tools"`
	// ToolLabels 是工具名 → 中文名。
	ToolLabels map[string]string `json:"toolLabels,omitempty"`
	// Lan 是独立局域网 MCP 监听器的运行时状态。
	Lan *mcpLanStatus `json:"lan,omitempty"`
	// AIIndependent 是「AI 独立功能」整块状态（勾选 / 设备 / 调试端口 / 会话）。
	AIIndependent *aiIndependentStatus `json:"aiIndependent,omitempty"`
	// Audit 是最近调用台账（最多 50 条，只含参数键名，不含值/body）。
	Audit []mcpCallRecord `json:"audit,omitempty"`
	Error string          `json:"error,omitempty"`
}

func (a *Server) mcpStatusSnapshot() mcpStatus {
	a.mcp.mu.RLock()
	srv := a.mcp.server
	lastErr := a.mcp.lastErr
	audit := append([]mcpCallRecord{}, a.mcp.audit...)
	a.mcp.mu.RUnlock()

	lan := a.MCPLanStatus()
	st := mcpStatus{
		Available:    srv != nil,
		Error:        lastErr,
		Endpoint:     mcpEndpoint(a.APIAddr()),
		TokenEnabled: a.aiStore != nil && a.aiStore.MCPTokenEnabled(),
		TokenCount:   a.mcpTokenCount(),
		Lan:          &lan,
		Audit:        audit,
	}
	if srv != nil {
		st.Clients = srv.ActiveClients(mcpsrv.ActiveClientWindow)
		st.Tools = srv.ToolNames()
	}
	labels := make(map[string]string, len(st.Tools))
	for _, n := range st.Tools {
		name := strings.TrimPrefix(n, mcpsrv.ToolPrefix)
		if cn, ok := mcpToolLabels[name]; ok {
			labels[n] = cn
		}
	}
	st.ToolLabels = labels
	ai := a.aiIndependentSnapshot()
	st.AIIndependent = &ai
	return st
}

// handleMCPConfig 处理 GET /api/mcp（只读状态）。
//
// 起 MCP 没有总开关/权限档，写接口只剩「访问令牌」与「审计清空」，
// 分别挂在 /api/mcp/tokens 与 /api/mcp/audit。
func (a *Server) handleMCPConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, 200, a.mcpStatusSnapshot())
}

// handleMCPTokens 处理访问令牌：
//
// GET → {enabled, tokens:[{id,name,masked,createdAt,lastUsedAt,useCount}]}
// POST → {name} 新建；**明文只在这一刻返回**（之后只给掩码）
// PUT → {enabled} 开关令牌校验
// DELETE → ?id= 删除
func (a *Server) handleMCPTokens(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, map[string]any{
			"enabled": a.aiStore.MCPTokenEnabled(),
			"tokens":  a.aiStore.ListMCPTokens(),
		})
	case http.MethodPost:
		var in struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad json"})
			return
		}
		plain, item, err := a.aiStore.CreateMCPToken(in.Name)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "token": plain, "item": item})
	case http.MethodPut:
		var in struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Enabled == nil {
			writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreErrEnabledRequired)})
			return
		}
		if err := a.aiStore.SetMCPTokenEnabled(*in.Enabled); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "enabled": *in.Enabled})
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if id == "" {
			writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreErrIdRequired)})
			return
		}
		if err := a.aiStore.DeleteMCPToken(id); err != nil {
			writeJSON(w, 404, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleMCPTokenReveal 返回某条令牌的明文（仅「复制」按钮用）。
func (a *Server) handleMCPTokenReveal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreErrIdRequired)})
		return
	}
	plain, err := a.aiStore.RevealMCPToken(id)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"token": plain})
}

// mcpAuthorize 是 /mcp 的鉴权钩子（mcpsrv 在每次请求时调用）。
//
// 令牌开关关闭 ⇒ 不校验（nil error 直接放行）；开启 ⇒ 必须带
// `Authorization: Bearer <token>`，命中任一生效令牌即放行，并记一次访问。
func (a *Server) mcpAuthorize(r *http.Request) error {
	if !a.aiStore.MCPTokenEnabled() {
		return nil
	}
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return fmt.Errorf("缺少 Bearer 令牌")
	}
	id, ok := a.aiStore.VerifyMCPToken(strings.TrimSpace(h[len(prefix):]))
	if !ok {
		return fmt.Errorf("令牌无效")
	}
	a.aiStore.TouchMCPToken(id)
	return nil
}

// handleMCPAudit 处理 GET（读台账）/ DELETE（清空）。台账只在内存。
func (a *Server) handleMCPAudit(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.mcp.mu.RLock()
		audit := append([]mcpCallRecord{}, a.mcp.audit...)
		a.mcp.mu.RUnlock()
		writeJSON(w, 200, map[string]any{"audit": audit})
	case http.MethodDelete:
		a.mcp.mu.Lock()
		a.mcp.audit = nil
		a.mcp.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// mcpEndpoint 把监听地址拼成客户端可直接填的 MCP 端点 URL。
//
// 监听在 0.0.0.0 / 空 host 时，客户端要填的是回环地址（MCP 规范也建议
// 本地服务只暴露 127.0.0.1）。
func mcpEndpoint(apiAddr string) string {
	addr := strings.TrimSpace(apiAddr)
	if addr == "" {
		addr = "127.0.0.1:9001"
	}
	// ":9001" → "127.0.0.1:9001"
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	// "0.0.0.0:9001" → "127.0.0.1:9001"
	if strings.HasPrefix(addr, "0.0.0.0") {
		addr = "127.0.0.1" + strings.TrimPrefix(addr, "0.0.0.0")
	}
	return "http://" + addr + "/mcp"
}

// tokenHint 只暴露首尾各 4 个字符。
func tokenHint(tok string) string {
	if len(tok) < 12 {
		return ""
	}
	return tok[:4] + "…" + tok[len(tok)-4:]
}

// approvalTimeoutOf 把配置里的秒数转成 Duration（0/负走默认）。
func approvalTimeoutOf(sec int) time.Duration {
	if sec <= 0 {
		sec = ai.DefaultApprovalTimeoutSec
	}
	return time.Duration(sec) * time.Second
}

// mcpEmitApproval 把 Runner 的事件转给 UI。
//
// 处理两类：审批请求（弹单卡通知条，SPEC §2 #13/#14）与审批失效（撤卡）。
// 其它事件（工具开始/结束）不推 UI——外部 AI 的工具调用不该混进内置
// AI 的对话流里，否则用户看到的是「我没问过的话」。
//
// 为什么要有 EvApprovalExpired：
// askApproval 超时/被取消后，Runner 那边只删了自己的 r.approvals，
// 这张卡在 UI 的单卡队列里仍挂着 ⇒ 界面一直显示一张已经点不动的审批卡
// （实测：调用已返回「用户未批准该操作，已跳过」，GET /api/mcp/approval
//
// 仍返回 pending={requestId: ap_1}）。这里收到失效事件就撤卡。
func (a *Server) mcpEmitApproval(e ai.Event) {
	switch e.Type {
	case ai.EvApproval:
		a.pushMCPApproval(mcpApprovalRequest{
			RequestID: e.RequestID,
			Tool:      e.Tool,
			Scope:     e.Scope,
			Preview:   e.Preview,
		})
	case ai.EvApprovalExpired:
		// 只清「还是这一张」的卡：可能已经有后到的新卡顶上来了，
		// 那张是活的，不能被这条迟到的失效事件误删。
		a.clearMCPApprovalIf(e.RequestID)
	}
}

// clearMCPApprovalIf 仅当当前待审批卡就是 reqID 时才撤掉它。
func (a *Server) clearMCPApprovalIf(reqID string) {
	a.mcpApproval.mu.Lock()
	if a.mcpApproval.pending != nil && a.mcpApproval.pending.RequestID == reqID {
		a.mcpApproval.pending = nil
	}
	a.mcpApproval.mu.Unlock()
}

// syncMCPRunnerFromConfig 把当前配置快照热应用到 MCP 的 runner。
//
// 为什么需要：MCP 的 runner 只在 initMCP 里配过一次（进程启动 +
// 重置 Token），此后用户在设置里改的「权限档 / 工作目录 / 工具输出上限 /
// 审批超时」都**不会**传到它 —— 表现为「降成只读后，MCP 写工具照样执行」
// （实测确认）。内置 AI 对话侧没这问题（ai.go 每轮都重设），只有 MCP 侧漏了。
//
// 没有 MCP runner 时静默返回：MCP 是附加能力，不该影响设置保存。
func (a *Server) syncMCPRunnerFromConfig() {
	rn := a.mcpApproval.runner.get()
	if rn == nil {
		return
	}
	cfg := a.aiStore.Snapshot()
	rn.ApplyConfig(
		mcpWorkDir(cfg.WorkDir, a.aiWorkDirDefault),
		cfg.ToolOutputLimit,
		ai.PermFull,
		approvalTimeoutOf(cfg.ApprovalTimeoutSec),
	)
}

// mcpApprovalRequest 是一条待用户确认的 MCP 写操作。
type mcpApprovalRequest struct {
	RequestID string `json:"requestId"`
	Tool      string `json:"tool"`
	Scope     string `json:"scope"`
	Preview   string `json:"preview"`
	At        int64  `json:"at"`
}

// mcpRunnerRef 保存当前 runner，供 /api/mcp/approve 回调 ResolveApproval。
//
// 为什么需要：审批结果要回到 Runner 的 pendingApproval 通道，而审批是从
// HTTP（UI 的 click）进来的，跟发起调用的 goroutine 不在一条链上。
type mcpRunnerRef struct {
	mu     sync.RWMutex
	runner *ai.Runner
}

func (r *mcpRunnerRef) set(rn *ai.Runner) {
	r.mu.Lock()
	r.runner = rn
	r.mu.Unlock()
}

func (r *mcpRunnerRef) get() *ai.Runner {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.runner
}

// pushMCPApproval 把审批请求存进单卡队列并推给 UI。
//
// 单卡语义（SPEC §2 #14）：新卡到达时，旧卡对应的请求判为拒绝。
func (a *Server) pushMCPApproval(req mcpApprovalRequest) {
	req.At = time.Now().UnixMilli()

	a.mcpApproval.mu.Lock()
	prev := a.mcpApproval.pending
	a.mcpApproval.pending = &req
	a.mcpApproval.mu.Unlock()

	// 旧卡作废：先拒掉它，避免它一直挂到超时
	if prev != nil && prev.RequestID != req.RequestID {
		if rn := a.mcpApproval.runner.get(); rn != nil {
			rn.ResolveApproval(prev.RequestID, false, false)
		}
	}

	a.broadcastMCPApproval(req)
}

// takeMCPApproval 取出当前待审批（并清空）。
func (a *Server) takeMCPApproval() *mcpApprovalRequest {
	a.mcpApproval.mu.Lock()
	defer a.mcpApproval.mu.Unlock()
	p := a.mcpApproval.pending
	a.mcpApproval.pending = nil
	return p
}

// pendingMCPApproval 只读查看当前待审批。
func (a *Server) pendingMCPApproval() *mcpApprovalRequest {
	a.mcpApproval.mu.Lock()
	defer a.mcpApproval.mu.Unlock()
	return a.mcpApproval.pending
}

// handleMCPApproval 处理 GET（查待审批）/ POST（提交审批结果）。
func (a *Server) handleMCPApproval(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		p := a.pendingMCPApproval()
		if p == nil {
			writeJSON(w, 200, map[string]any{"pending": nil})
			return
		}
		writeJSON(w, 200, map[string]any{"pending": p})
	case http.MethodPost:
		var in struct {
			RequestID string `json:"requestId"`
			Approved  bool   `json:"approved"`
			Always    bool   `json:"always"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad json"})
			return
		}
		rn := a.mcpApproval.runner.get()
		if rn == nil {
			writeJSON(w, 409, map[string]string{"error": a.tReq(r, i18n.KeyCoreErrMcpNoActiveCall)})
			return
		}
		// 先清掉卡（用户已经看到并处理了），再回 ResolveApproval
		cur := a.takeMCPApproval()
		if cur != nil && cur.RequestID != in.RequestID {
			// id 不匹配说明这是个过期卡（比如用户点的是上一张）
			a.restoreMCPApproval(cur)
			writeJSON(w, 409, map[string]string{"error": a.tReq(r, i18n.KeyCoreErrApprovalExpired)})
			return
		}
		ok := rn.ResolveApproval(in.RequestID, in.Approved, in.Always)
		if !ok {
			// 410 Gone 而不是 404：这张卡「曾经存在、现在已经没了」——最常见是
			// 审批已超时作废（见 ai.askApproval 的超时分支，它返回 false 后这张
			// 请求就从 Runner 的表里删了）。404 会被读成「接口/参数写错」，是无意义报错。
			writeJSON(w, http.StatusGone, map[string]string{"error": a.tReq(r, i18n.KeyCoreErrApprovalTimeout)})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) restoreMCPApproval(p *mcpApprovalRequest) {
	a.mcpApproval.mu.Lock()
	if a.mcpApproval.pending == nil {
		a.mcpApproval.pending = p
	}
	a.mcpApproval.mu.Unlock()
}

// broadcastMCPApproval 把一个审批请求推给所有订阅了 MCP 事件流的 UI。
//
// 为什么另开一条 SSE 而不是复用 AI 聊天那条：AI 聊天的事件流是**请求级**的
// （直接写进 /api/ai/chat 那个请求的 ResponseWriter），而 MCP 审批的发起方
// 是外部客户端，根本没有「对应的浏览器请求」可以写。所以这里维护一组
// 长期订阅者（主窗口在加载时订阅一次）。
func (a *Server) broadcastMCPApproval(req mcpApprovalRequest) {
	// 必须在同一把锁内非阻塞发送：与 UnsubscribeMCPApproval 的 close(ch) 串行化，
	// 避免并发退订触发 send on closed channel panic。
	a.mcpSubs.mu.Lock()
	for ch := range a.mcpSubs.ch {
		select {
		case ch <- req:
		default:
			// 订阅者处理不过来就丢这条（审批还有 GET /api/mcp/approval 兜底）
		}
	}
	a.mcpSubs.mu.Unlock()
}

// SubscribeMCPApproval 订阅 MCP 审批事件（UI 用）。返回的 channel 需在用完后
// 调 UnsubscribeMCPApproval 注销，否则会泄漏。
func (a *Server) SubscribeMCPApproval() chan mcpApprovalRequest {
	ch := make(chan mcpApprovalRequest, 4)
	a.mcpSubs.mu.Lock()
	if a.mcpSubs.ch == nil {
		a.mcpSubs.ch = make(map[chan mcpApprovalRequest]struct{})
	}
	a.mcpSubs.ch[ch] = struct{}{}
	a.mcpSubs.mu.Unlock()
	return ch
}

// UnsubscribeMCPApproval 注销订阅。
func (a *Server) UnsubscribeMCPApproval(ch chan mcpApprovalRequest) {
	a.mcpSubs.mu.Lock()
	if _, ok := a.mcpSubs.ch[ch]; ok {
		delete(a.mcpSubs.ch, ch)
		close(ch)
	}
	a.mcpSubs.mu.Unlock()
}

// handleMCPApprovalStream 是 GET /api/mcp/approval/stream（SSE）。
//
// 主窗口用它接收审批卡；断线自动重连，重连后第一次会先补发当前待审批。
func (a *Server) handleMCPApprovalStream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := a.SubscribeMCPApproval()
	defer a.UnsubscribeMCPApproval(ch)

	// 重连补偿：如果现在就有待审批，先补发一次
	if p := a.pendingMCPApproval(); p != nil {
		writeSSE(fl, w, *p)
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case req, ok := <-ch:
			if !ok {
				return
			}
			writeSSE(fl, w, req)
		}
	}
}

func writeSSE(fl http.Flusher, w http.ResponseWriter, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = w.Write([]byte("data: "))
	_, _ = w.Write(data)
	_, _ = w.Write([]byte("\n\n"))
	fl.Flush()
}
