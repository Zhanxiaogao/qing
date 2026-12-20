package uisrv

import (
	"encoding/json"
	"net/http"
	"sync"

	"qing/core/internal/i18n"
)

// 原生「打开文件」桥。
//
// 与 savefile.go / pickdir.go 同构：桌面壳注册实现（有窗口线程、能弹系统对话框），
// 无窗口内核与普通浏览器不注册 ⇒ 本接口回 501，前端据此不渲染入口。
//
// 接口契约（前端用）：
//
// POST /api/openfile {"dir":"上次目录","title":"打开会话文件"}
// 200 {"ok":true,"paths":["C:\\a.har"],"dir":"C:\\"} 用户选好（可多选）
// 200 {"ok":true,"canceled":true} 用户取消
// 501 {"ok":false,"reason":"no-native-dialog"} 当前运行方式没有系统对话框
// 500 对话框失败（错误原文在 error）
const openFileMaxBody = 8 << 10

// OpenFileRequest 是一次原生打开请求。
type OpenFileRequest struct {
	Dir   string `json:"dir"`
	Title string `json:"title"`
}

// OpenFileHook 由桌面壳实现：弹系统「打开」对话框并返回选中路径。
// dir 是本次选择的目录，供前端记住；canceled=true 表示用户取消（不是错误）。
type OpenFileHook func(OpenFileRequest) (paths []string, dir string, canceled bool, err error)

var (
	openFileMu   sync.Mutex
	openFileHook OpenFileHook
)

// SetOpenFileHook 注册原生打开实现；传 nil = 取消注册（回到 501 行为）。
func SetOpenFileHook(fn OpenFileHook) {
	openFileMu.Lock()
	openFileHook = fn
	openFileMu.Unlock()
}

func currentOpenFileHook() OpenFileHook {
	openFileMu.Lock()
	defer openFileMu.Unlock()
	return openFileHook
}

// handleOpenFile 见文件头契约。
func (a *Server) handleOpenFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	hook := currentOpenFileHook()
	if hook == nil {
		// 「能力缺失」不是错误：前端看到 501 就不画入口。
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "reason": "no-native-dialog"})
		return
	}
	var req OpenFileRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, openFileMaxBody))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFlowsInvalidJsonLimit, "err", err)})
		return
	}
	paths, dir, canceled, err := hook(req)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if canceled {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "canceled": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "paths": paths, "dir": dir})
}
