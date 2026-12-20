package uisrv

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sync"

	"qing/core/internal/i18n"
)

// 「另存为」桥。
//
// 为什么放在 uisrv 而不是直接弹系统对话框：
//
// · 同一个 index.html 既跑在桌面壳（cmd/desktop，有窗口线程）里，也跑在无窗口内核
// （cmd/core）+ 浏览器里；后者根本没有系统对话框可用。
// · 所以这里只定一个**钩子**：桌面壳启动时注册实现，内核模式不注册 ⇒ 本接口回 501，
// 前端据此提示「仅桌面版支持导出」。
//
// 接口契约（前端用）：
//
// POST /api/savefile {"name":"a.har","dir":"上次目录","b64":"<base64>"}
// 200 {"ok":true,"path":"C:\\...\\a.har","dir":"C:\\..."} 保存成功（dir 供前端记住）
// 200 {"ok":true,"canceled":true} 用户点了取消
// 400 参数/内容不合法
// 501 当前运行方式没有系统对话框
// 500 写盘失败
const saveFileMaxBody = 512 << 20 // 512MB（base64 前），够放下超大 HAR；超过直接 413

// SaveFileRequest 是一次「另存为」请求。Data 由 handler 从 B64 解码后填入，
// 钩子实现读它写盘；前端不必知道 Data 字段（json:"-"）。
type SaveFileRequest struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
	B64  string `json:"b64"`
	Data []byte `json:"-"`
}

// SaveFileHook 由桌面壳实现：弹系统「另存为」并写盘。
// 返回：savedPath（成功时的完整路径）、dir（本次选的目录，供前端记住）、
// canceled（用户取消）、err（写盘/对话框失败）。
type SaveFileHook func(SaveFileRequest) (savedPath string, dir string, canceled bool, err error)

var (
	saveFileMu   sync.Mutex
	saveFileHook SaveFileHook
)

// SetSaveFileHook 注册「另存为」实现；传 nil = 取消注册（回到 501 行为）。
func SetSaveFileHook(fn SaveFileHook) {
	saveFileMu.Lock()
	saveFileHook = fn
	saveFileMu.Unlock()
}

func currentSaveFileHook() SaveFileHook {
	saveFileMu.Lock()
	defer saveFileMu.Unlock()
	return saveFileHook
}

// handleSaveFile 见文件头的接口契约。
func (a *Server) handleSaveFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	hook := currentSaveFileHook()
	if hook == nil {
		// ⚠ 这是「能力缺失」不是错误：前端看到 501 就回退浏览器下载。
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "reason": "no-native-dialog"})
		return
	}
	var req SaveFileRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, saveFileMaxBody))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFlowsInvalidJsonLimit, "err", err)})
		return
	}
	if req.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFileMissingName)})
		return
	}
	data, err := base64.StdEncoding.DecodeString(req.B64)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFileBadB64)})
		return
	}
	req.Data = data
	path, dir, canceled, err := hook(req)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if canceled {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "canceled": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": path, "dir": dir})
}
