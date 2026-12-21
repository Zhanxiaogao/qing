package uisrv

// 断点 API。
//
// 端点：
//
// GET /api/breakpoints 取断点配置（{enabled, folders, items}）
// PUT /api/breakpoints 保存断点配置（整体覆盖，与 /api/rules 同风格）
// GET /api/breakpoints/pending 取当前挂起的请求/响应 + 最近处置记录
// POST /api/breakpoints/resolve 处置一条挂起项（放行 / 中止，可带编辑内容）
//
// 挂起列表为什么用**轮询**而不是 SSE：
// 断点场景下用户必须亲手点「执行」，对推送延迟本就不敏感（多等半秒无感）；
// 轮询实现简单，也不会像订阅通道那样在窗口关掉时留下没释放的监听。

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

var (
	bpPrewarmHookMu sync.RWMutex
	bpPrewarmHook   func(wantReq, wantResp bool)
)

// SetBreakpointPrewarmHook 注册断点配置变更时的预热同步回调（供桌面壳按需预热/释放断点执行器窗口）。
func SetBreakpointPrewarmHook(fn func(wantReq, wantResp bool)) {
	bpPrewarmHookMu.Lock()
	bpPrewarmHook = fn
	bpPrewarmHookMu.Unlock()
}

// BreakpointPrewarmNeeds 返回当前配置下是否需要预热请求断点窗（/bpexec）与响应断点窗（/bpresp）。
// 仅当断点总开关开启且存在至少一条对应阶段的启用规则时返回 true。
func (a *Server) BreakpointPrewarmNeeds() (wantReq, wantResp bool) {
	if a == nil || a.srv == nil {
		return false, false
	}
	st := a.srv.Breakpoints()
	if st == nil || !st.Enabled {
		return false, false
	}
	for _, it := range st.Items {
		if it == nil || !it.Enabled {
			continue
		}
		if it.OnRequest {
			wantReq = true
		}
		if it.OnResponse {
			wantResp = true
		}
		if wantReq && wantResp {
			break
		}
	}
	return wantReq, wantResp
}

func (a *Server) notifyBreakpointPrewarmHook() {
	bpPrewarmHookMu.RLock()
	fn := bpPrewarmHook
	bpPrewarmHookMu.RUnlock()
	if fn == nil {
		return
	}
	wantReq, wantResp := a.BreakpointPrewarmNeeds()
	go fn(wantReq, wantResp)
}

// breakpointBodyLimit 是断点相关请求体的读取上限。
// 用户可能往执行器里粘贴很大的 body，给到 8MB 足够；同时防止异常请求打爆内存。
const breakpointBodyLimit = 8 << 20

// handleBreakpoints 读/写整套断点配置。
func (a *Server) handleBreakpoints(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		st := a.srv.Breakpoints()
		if st == nil {
			st = &proxy.BreakpointStore{}
		}
		// 防御：nil slice 会被序列化成 JSON null，前端对 null 做 .length 会抛异常。
		// 统一补齐成空数组，保证前端拿到的一定是数组。
		if st.Items == nil {
			st.Items = []*proxy.Breakpoint{}
		}
		if st.Folders == nil {
			st.Folders = []string{}
		}
		writeJSON(w, 200, st)
	case http.MethodPut:
		body, err := io.ReadAll(io.LimitReader(r.Body, breakpointBodyLimit))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
			return
		}
		st, err := proxy.ParseBreakpointStore(body)
		if err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		// 与 /api/rules 同一道闸：非法过滤表达式一律拒绝写入（见 filter.go）。
		if err := validateBreakpointFilters(st.Items); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := a.srv.SetBreakpointsE(st); err != nil {
			http.Error(w, a.tReq(r, i18n.KeyCoreBpSaveFail, "err", err.Error()), http.StatusInternalServerError)
			return
		}
		a.broadcastConfigChanged("breakpoint")
		writeJSON(w, 200, map[string]string{"status": "ok"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleBreakpointsPending 返回当前挂起项 + 最近的处置记录。
// 「断点执行器」窗口轮询这个接口（约 800ms 一次）刷新待处理列表；
// 主界面也用它决定是否显示「暂停」标记。
func (a *Server) handleBreakpointsPending(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	pending := a.srv.Pendings()
	if pending == nil {
		pending = []*proxy.PendingBreakpoint{}
	}
	res := a.srv.Resolutions()
	if res == nil {
		res = []*proxy.BreakpointResolution{}
	}
	st := a.srv.Breakpoints()
	enabled := st != nil && st.Enabled
	// lite=1：主界面只要「有没有 / 几条 / 各自阶段」（决定角标与弹哪个执行器窗口）。
	// ：以前主界面也拿整份 pending（含正文），为了一个角标每 1200ms 白搬几 MB。
	if r.URL.Query().Get("lite") == "1" {
		type liteItem struct {
			ID    string `json:"id"`
			Phase string `json:"phase"`
		}
		out := make([]liteItem, 0, len(pending))
		for _, p := range pending {
			out = append(out, liteItem{ID: p.ID, Phase: p.Phase})
		}
		writeJSON(w, 200, map[string]interface{}{
			"enabled": enabled,
			"count":   len(pending),
			"pending": out,
		})
		return
	}
	writeJSON(w, 200, map[string]interface{}{
		"enabled":     enabled,
		"pending":     pending,
		"resolutions": res,
	})
}

// handleBreakpointExtend 延长一条挂起项的超时（每次 +60s，单条累计上限 5 分钟）。
//
// 与 resolve 分开是刻意的：延长不是处置结果，不能改状态机；
// 它只把 DeadlineMs 往后推，并唤醒等待方重置定时器。
func (a *Server) handleBreakpointExtend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	deadline, capped, ok := a.srv.ExtendPending(id)
	if !ok {
		writeJSON(w, 409, map[string]string{
			"status":  "gone",
			"message": a.tReq(r, i18n.KeyCoreBpGone),
		})
		return
	}
	writeJSON(w, 200, map[string]interface{}{
		"status":     "ok",
		"deadlineMs": deadline,
		"capped":     capped,
	})
}

// handleBreakpointResolve 处置一条挂起项（放行或中止）。
//
// 挂起项 id 走 query（`?id=bp-...`），编辑内容走 body。
func (a *Server) handleBreakpointResolve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	var act proxy.BreakpointAction
	if err := json.NewDecoder(io.LimitReader(r.Body, breakpointBodyLimit)).Decode(&act); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}
	if act.Action == "" {
		act.Action = "resume"
	}
	if !a.srv.ResolvePending(id, &act) {
		// 已不存在（多半是刚好到点自动放行了）。明确回 409 而不是静默成功 ——
		// 否则用户会以为自己的修改生效了，实际请求早已按原样发出。
		writeJSON(w, 409, map[string]string{
			"status":  "gone",
			"message": a.tReq(r, i18n.KeyCoreBpGone),
		})
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}
