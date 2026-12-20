package uisrv

import (
	"encoding/json"
	"net/http"
	"sync"

	"qing/core/internal/i18n"
)

// 「在资源管理器中定位」桥。
//
// 与 savefile.go 同一套思路：桌面壳注册实现（有窗口/能起 explorer），无窗口内核
// （cmd/core）与浏览器模式不注册 ⇒ 本接口回 501，前端只提示一句失败，不影响其它功能。
//
// 接口契约（前端用）：
//
// POST /api/reveal {"path":"C:\\...\\a.har"}
// 200 {"ok":true}
// 400 缺少 path
// 501 当前运行方式没有资源管理器（仅桌面版）
// 500 打开失败
const revealMaxBody = 8 << 10

// RevealHook 由桌面壳实现：在系统文件管理器里打开 path 所在目录并选中它。
type RevealHook func(path string) error

var (
	revealMu   sync.Mutex
	revealHook RevealHook
)

// SetRevealHook 注册「定位」实现；传 nil = 取消注册（回到 501 行为）。
func SetRevealHook(fn RevealHook) {
	revealMu.Lock()
	revealHook = fn
	revealMu.Unlock()
}

func currentRevealHook() RevealHook {
	revealMu.Lock()
	defer revealMu.Unlock()
	return revealHook
}

type revealRequest struct {
	Path string `json:"path"`
}

// handleReveal 见文件头的接口契约。
func (a *Server) handleReveal(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	hook := currentRevealHook()
	if hook == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "reason": "no-native-shell"})
		return
	}
	var req revealRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, revealMaxBody))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFlowsInvalidJsonErr, "err", err)})
		return
	}
	if req.Path == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFileMissingPath)})
		return
	}
	if err := hook(req.Path); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
