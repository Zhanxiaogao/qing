package uisrv

import (
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"sync"

	"qing/core/internal/i18n"
	"qing/core/internal/shellapi"
)

// 「壳能力」桥（mac-parity 工单 #6）：把桌面壳注册的窗口能力暴露给 JS 桥（工单 #5）。
//
// 为什么走 HTTP 而不是 Wails/WebView Bind：mac 壳的窗口是 Wails 开的，但前端代码
// 与 Windows 共用，探测的函数名/语义必须逐字一致。桥脚本（shellapi.BridgeJS）把
// 与 Windows Bind 同名的 window.* 函数实现为本组端点的薄封装，前端一行不改。
//
// 安全模型（spec 复核修正②）：uisrv 对跨站读有 CORS 白名单、对写有 csrfGuard
// （Content-Type: application/json + Origin 同源校验），但**没有任何 token 机制**；
// 而本组端点能开窗/关窗/把窗口顶到前台——恶意网页若能让本组请求落地，就能反复
// 弹窗骚扰、把断点执行器窗口顶到前台。所以 /api/shell/window/* 额外要求随机
// token 头（shellapi.TokenHeader）：启动时生成、只注入桥与本地壳知晓。缺失/错误
// 一律 401（与 403 的取舍：401 语义是「身份凭证无效」，mcpsrv 的 BearerAuth 先例
// 同款；响应体保持 JSON {ok:false,reason:"bad-token"}，不设 WWW-Authenticate，
// 因为这不是标准 Bearer 方案，浏览器也不会弹认证框）。比较用
// subtle.ConstantTimeCompare（防时序侧信道，先例 proxy.go/mcpsrv/auth.go）。
//
// 与 savefile/pickdir 完全同构的注册模式：
// - mac 壳（工单 #8）启动时 SetShellOps + SetShellToken；
// - Windows 壳与无窗口内核（cmd/core）不注册 ⇒ 本组端点恒 501，
// 前端探测不到 window.openXxx 根本不会发请求，零失败面。
//
// 接口契约：
//
// GET /api/shell/caps
// 200 {"ok":true,"shell":true,"ops":["open","close","activate","finishClose"],
// "windows":[{name,path,geomKey,defaultW,defaultH,multiInstance,destroyOnClose}...]}
// —— shellapi.Specs 全表 + Ops 能力位；本端点即日后双端 parity 测试基准。
// 501 {"ok":false,"reason":"no-shell"} 当前运行方式没有壳
// caps **不要求 token**：它不含敏感信息、不泄露 token 本身，是前端/CI 的
// 只读能力表；带 token 反而要求 CI parity 测试先拿 token，纯增负担。
// 非 GET → 405。
//
// POST /api/shell/window/{open,close,activate} {"name":"<Spec.Name>","id":"<实例 id 或空>"}
// 路径与 body 契约以 shellapi.Window{Open,Close,Activate}URL 与 BridgeJS 为准。
// 200 {"ok":true} hook 已受理
// 401 {"ok":false,"reason":"bad-token"} token 缺失/不匹配/未配置
// 400 {"ok":false,"reason":"unknown-window"} name 不在 shellapi.Specs 表中
// 400 {"ok":false,"error":...} body 不是合法 JSON（或超过上限）
// 500 {"ok":false,"reason":"open-failed"|"activate-failed"} hook 拒绝执行
// 501 {"ok":false,"reason":"no-shell"} 未注册 hook
// 非 POST → 405。
// id 仅多实例窗口（rewriteedit/bpedit）有意义，原样透传给 Ops；单实例窗口
// 由 Ops 实现忽略。Ops.Close 语义是「未知窗口静默忽略」（Windows 同款），
// 所以 close 没有 500 分支。
const (
	shellMaxBody          = 8 << 10  // body 是 {name,id} 两个短字符串，8KB 上限纯防滥用
	shellMenuStateMaxBody = 32 << 10 // 原生菜单 UI 状态快照（含 recentFiles）上限 32KB
)

var (
	shellMu           sync.Mutex
	shellOps          shellapi.Ops
	shellDragZoomOps  shellapi.WindowDragZoomOps
	shellMenuStateOps shellapi.MenuStateOps
	shellToken        string
)

// SetShellOps 注册窗口操作实现；传 nil = 取消注册（回到 501 行为）。
// 由 mac 壳（工单 #8）调用；Windows 壳与 cmd/core 永不调用。
func SetShellOps(ops shellapi.Ops) {
	shellMu.Lock()
	shellOps = ops
	shellMu.Unlock()
}

// SetShellDragZoomOps 注册可选的标题栏拖拽与缩放实现（macOS 一体标题栏使用）。
func SetShellDragZoomOps(ops shellapi.WindowDragZoomOps) {
	shellMu.Lock()
	shellDragZoomOps = ops
	shellMu.Unlock()
}

func currentShellDragZoomOps() shellapi.WindowDragZoomOps {
	shellMu.Lock()
	defer shellMu.Unlock()
	return shellDragZoomOps
}

// SetShellMenuStateOps 注册可选的原生菜单 UI 状态接收器；传 nil 回到 501 行为。
func SetShellMenuStateOps(ops shellapi.MenuStateOps) {
	shellMu.Lock()
	shellMenuStateOps = ops
	shellMu.Unlock()
}

func currentShellMenuStateOps() shellapi.MenuStateOps {
	shellMu.Lock()
	defer shellMu.Unlock()
	return shellMenuStateOps
}

// SetShellToken 注册 /api/shell/window/* 的 token；空串 = 未配置。
// token 由壳启动时生成（随机，仅桥与本地壳知晓）注入 shellapi.RenderBridge。
func SetShellToken(token string) {
	shellMu.Lock()
	shellToken = token
	shellMu.Unlock()
}

func currentShellOps() shellapi.Ops {
	shellMu.Lock()
	defer shellMu.Unlock()
	return shellOps
}

func currentShellToken() string {
	shellMu.Lock()
	defer shellMu.Unlock()
	return shellToken
}

// shellTokenOK 校验 /api/shell/window/* 的 token 头。
// 未配置（空）也一律拒绝：「没配 token」绝不能等价于「谁都能进」（mcpsrv
// BearerAuth 同款 fail-closed 语义）。比较用 ConstantTimeCompare 防时序侧信道。
func shellTokenOK(r *http.Request) bool {
	want := currentShellToken()
	if want == "" {
		return false
	}
	got := r.Header.Get(shellapi.TokenHeader)
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// handleShellCaps 见文件头契约。
func (a *Server) handleShellCaps(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreMetaGetOnly)})
		return
	}
	if currentShellOps() == nil {
		// 「能力缺失」不是错误：与 savefile/pickdir 的 501 语义一致。
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "reason": "no-shell"})
		return
	}
	// windows = shellapi.Specs 全表（Windows 实际 Bind 集，parity 测试基准）；
	// 下方 map 构造的 windows 元素 shape 与 shellapi.CapsWindows / paritydump
	// 的比对结构互为镜像（键集即跨端契约，三处同步改）；ops 能力位单一来源
	// shellapi.OpsNames（顺序即契约，uisrv 契约测试逐位按序锁定）。
	windows := make([]map[string]any, 0, len(shellapi.Specs))
	for _, s := range shellapi.Specs {
		windows = append(windows, map[string]any{
			"name":           s.Name,
			"path":           s.Path,
			"geomKey":        s.GeomKey,
			"defaultW":       s.DefaultW,
			"defaultH":       s.DefaultH,
			"multiInstance":  s.MultiInstance,
			"destroyOnClose": s.DestroyOnClose,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"shell":   true,
		"ops":     shellapi.OpsNames(),
		"windows": windows,
	})
}

// shellWindowRequest 是窗口操作的请求体，契约与 shellapi.BridgeJS 的
// JSON.stringify({ name, id }) 逐字对齐。
type shellWindowRequest struct {
	Name string `json:"name"`
	ID   string `json:"id"`
}

// handleShellWindowOpen / Close / Activate 见文件头契约；语义差异只在派发目标。
func (a *Server) handleShellWindowOpen(w http.ResponseWriter, r *http.Request) {
	a.handleShellWindow(w, r, shellOpOpen)
}

func (a *Server) handleShellWindowClose(w http.ResponseWriter, r *http.Request) {
	a.handleShellWindow(w, r, shellOpClose)
}

func (a *Server) handleShellWindowActivate(w http.ResponseWriter, r *http.Request) {
	a.handleShellWindow(w, r, shellOpActivate)
}

func (a *Server) handleShellWindowDrag(w http.ResponseWriter, r *http.Request) {
	a.handleShellDragZoom(w, r, false)
}

func (a *Server) handleShellWindowZoom(w http.ResponseWriter, r *http.Request) {
	a.handleShellDragZoom(w, r, true)
}

func (a *Server) handleShellMenuState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	ops := currentShellMenuStateOps()
	if ops == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "reason": "no-shell"})
		return
	}
	if !shellTokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "reason": "bad-token"})
		return
	}
	var st shellapi.MenuUIState
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, shellMenuStateMaxBody))
	if err := dec.Decode(&st); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrInvalidJsonLimit, "err", err.Error())})
		return
	}
	ops.UpdateMenuUIState(st)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *Server) handleShellDragZoom(w http.ResponseWriter, r *http.Request, isZoom bool) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	ops := currentShellDragZoomOps()
	if ops == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "reason": "no-shell"})
		return
	}
	if !shellTokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "reason": "bad-token"})
		return
	}
	var req shellWindowRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, shellMaxBody))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFlowsInvalidJsonLimit, "err", err)})
		return
	}
	if req.Name != "" {
		if _, ok := shellapi.ByName(req.Name); !ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "reason": "unknown-window"})
			return
		}
	}
	var ok bool
	if isZoom {
		ok = ops.Zoom(req.Name, req.ID)
	} else {
		ok = ops.StartDrag(req.Name, req.ID)
	}
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "reason": "window-not-found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type shellOp int

const (
	shellOpOpen shellOp = iota
	shellOpClose
	shellOpActivate
)

func (a *Server) handleShellWindow(w http.ResponseWriter, r *http.Request, op shellOp) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	ops := currentShellOps()
	if ops == nil {
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "reason": "no-shell"})
		return
	}
	if !shellTokenOK(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "reason": "bad-token"})
		return
	}
	var req shellWindowRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, shellMaxBody))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFlowsInvalidJsonLimit, "err", err)})
		return
	}
	// name 必须命中 shellapi.Specs（Windows 实际 Bind 集为唯一命名空间）：
	// 幽灵探测项（openInterceptWindow）、窗口控制函数等一律 400，绝不透传给壳。
	if _, ok := shellapi.ByName(req.Name); !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "reason": "unknown-window"})
		return
	}
	// id 仅多实例窗口有意义，原样透传（URL 转义/几何 key 折叠是壳侧
	// shellapi.Spec.PathFor / GeomKeyFor 的职责）；单实例窗口由 Ops 忽略。
	switch op {
	case shellOpOpen:
		if !ops.Open(req.Name, req.ID) {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "reason": "open-failed"})
			return
		}
	case shellOpClose:
		// Close 语义是「未知窗口静默忽略」（Windows 同款），没有失败分支。
		ops.Close(req.Name, req.ID)
	case shellOpActivate:
		if !ops.Activate(req.Name, req.ID) {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "reason": "activate-failed"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
