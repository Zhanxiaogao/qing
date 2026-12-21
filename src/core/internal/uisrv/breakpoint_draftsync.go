package uisrv

// 新增：断点草稿同步端点。
//
// 背景（用户报的两个问题之一）：
//
// 断点执行窗里改过的内容，只有点【执行】时才会经 applyRequestEdits/applyResponseEdits
// 写回 flow；而超时分支（proxy/breakpoint.go 的 awaitResponseBreakpoint 超时 case）
// 是**直接 return true 原样放行**，于是用户改的东西就丢了 —— 用户明确要求
// 「不要丢了更改后的内容」。
//
// 做法：前端每次输入防抖 400ms 后调本端点，**只写调试视图字段**
// （flow 上的 body/header 副本 + 一个「草稿已改、未生效」标记），
// **绝不**改动已经放行给客户端的响应，也不动真实的客户端流量。
//
// 端点：
//
// POST /api/breakpoints/draft-sync?id=bp-... body = BreakpointAction（带 draftOnly=true）

import (
	"encoding/json"
	"io"
	"net/http"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// handleBreakpointDraftSync 只把草稿写回调试视图，供主窗口列表查看/复制。
//
// ⚠ 幂等：同一条 pending 反复同步只是覆盖同一份副本，不会产生副作用。
// ⚠ 找不到 pending（已超时/已处置）时返回 200 + gone:true —— 前端据此停止同步，
// 而不是当错误处理（超时是正常路径，不是故障）。
func (a *Server) handleBreakpointDraftSync(w http.ResponseWriter, r *http.Request) {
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

	if !a.srv.SyncPendingDraft(id, &act) {
		// 已不在挂起列表里（超时自动放行 / 已处置）：不报错，安静告知
		writeJSON(w, 200, map[string]interface{}{
			"status": "gone",
			"reason": a.tReq(r, i18n.KeyCoreBpPendingGone),
		})
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}
