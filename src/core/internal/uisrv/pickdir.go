package uisrv

import (
	"encoding/json"
	"net/http"
	"sync"

	"qing/core/internal/i18n"
)

// 「选择文件夹 / 文件」桥。
//
// 为什么需要它：设置里有 5 个路径输入（保存路径、AI 工作目录、上游 CA、客户端证书、
// 客户端私钥）原来只能手打。浏览器内核**拿不到绝对路径** —— webkitdirectory 只给
// webkitRelativePath，showDirectoryPicker 也不暴露真实路径（2012 年起被引擎层封死）；
// WebView2 同样如此。所以「点一下就选目录」只能由桌面壳弹系统对话框。
//
// 与 savefile.go / reveal.go 完全同构：
// - 桌面壳启动时注册实现（有窗口线程、能弹 COM 对话框）；
// - 无窗口内核（cmd/core）与普通浏览器不注册 ⇒ 本接口回 501；
// - 前端据此**不渲染**「选择…」按钮（而不是画一个点下去没反应的按钮）。
//
// 接口契约（前端用）：
//
// POST /api/pickdir {"title":"选择保存路径","initial":"D:\\qing"}
// 200 {"ok":true,"path":"D:\\data"} 用户选好（绝对路径）
// 200 {"ok":true,"canceled":true} 用户取消
// 400 参数不合法
// 501 {"ok":false,"reason":"no-native-dialog"} 当前运行方式没有系统对话框
// 500 对话框失败（错误原文在 error）
//
// POST /api/pickfile {"title":"选择 CA 文件","initial":"...","exts":["pem","crt","cer"]}
// 同上；exts 为空 = 不过滤（所有文件）。
//
// ⚠ 与「另存为」不同：这里**不写盘、不读盘**，只返回用户选的路径；校验与落盘由
// 调用它的设置接口（/api/proxy/config、/api/ai/config）负责，避免出现两套校验。
const pickMaxBody = 8 << 10

// PickRequest 是一次原生选择请求。
//
// DirOnly 只在服务端内部使用（不来自 JSON）：dirOnly=true 的路径走「只选文件夹」的
// 对话框选项，file 走文件对话框并套用 Exts 过滤器。
type PickRequest struct {
	Title   string   `json:"title"`
	Initial string   `json:"initial"` // 初始目录；空 = 由壳决定（一般是上次目录/默认目录）
	Exts    []string `json:"exts"`    // 仅文件选择用；小写、不含点
	DirOnly bool     `json:"-"`
}

// PickHook 由桌面壳实现：弹系统对话框并返回选中的绝对路径。
// canceled=true 表示用户取消（不是错误）。
type PickHook func(PickRequest) (path string, canceled bool, err error)

var (
	pickMu   sync.Mutex
	pickHook PickHook
)

// SetPickHook 注册原生选择实现；传 nil = 取消注册（回到 501 行为）。
func SetPickHook(fn PickHook) {
	pickMu.Lock()
	pickHook = fn
	pickMu.Unlock()
}

func currentPickHook() PickHook {
	pickMu.Lock()
	defer pickMu.Unlock()
	return pickHook
}

// NativeDialogsAvailable 报告当前进程是否具备原生对话框能力。
// 前端用它决定「选择…」按钮是否渲染；也随 /api/health 一起下发。
func NativeDialogsAvailable() bool { return currentPickHook() != nil }

// handlePickDir 见文件头契约（只选文件夹）。
func (a *Server) handlePickDir(w http.ResponseWriter, r *http.Request) {
	a.handlePick(w, r, true)
}

// handlePickFile 见文件头契约（选文件，带扩展名过滤）。
func (a *Server) handlePickFile(w http.ResponseWriter, r *http.Request) {
	a.handlePick(w, r, false)
}

func (a *Server) handlePick(w http.ResponseWriter, r *http.Request, dirOnly bool) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	hook := currentPickHook()
	if hook == nil {
		// 「能力缺失」不是错误：前端看到 501 就不画按钮。
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "reason": "no-native-dialog"})
		return
	}
	var req PickRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, pickMaxBody))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFlowsInvalidJsonLimit, "err", err)})
		return
	}
	req.DirOnly = dirOnly
	// 不做业务校验，只做防滥用上限：标题过长 / 扩展名过多没有意义，
	// 但不限制会让 Windows 侧拼过滤器时分配过多内存。
	if len(req.Title) > 200 {
		req.Title = req.Title[:200]
	}
	if len(req.Exts) > 16 {
		req.Exts = req.Exts[:16]
	}
	path, canceled, err := hook(req)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if canceled || path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "canceled": true})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": path})
}
