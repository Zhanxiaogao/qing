package uisrv

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"qing/core/internal/shellapi"
)

// 这些用例只测 /api/shell/* 的 HTTP 契约（不弹真窗口）：照 pickdir_test.go 先例，
// bare &Server{} + httptest 直调 handler。覆盖：无 hook(501) / token 缺失与错误(401) /
// open/close/activate 语义（name/id 透传） / 未知名(400) / 方法不对(405) / caps 内容。
// 真窗口在 mac 壳（工单 #7/#8）与 Windows 壳（零注册，恒 501）。

// fakeShellOps 记录调用参数的假 Ops 实现（工单 #7 winmgr 的替身）。
type fakeShellOps struct {
	openCalls, closeCalls, activateCalls, finishCalls int
	openName, openID                                  string
	closeName, closeID                                string
	actName, actID                                    string
	openOK, activateOK                                bool // 默认 false：模拟环境拒绝
}

func (f *fakeShellOps) Open(name, id string) bool {
	f.openCalls++
	f.openName, f.openID = name, id
	return f.openOK
}

func (f *fakeShellOps) Close(name, id string) {
	f.closeCalls++
	f.closeName, f.closeID = name, id
}

func (f *fakeShellOps) Activate(name, id string) bool {
	f.activateCalls++
	f.actName, f.actID = name, id
	return f.activateOK
}

func (f *fakeShellOps) FinishClose() { f.finishCalls++ }

// postShellWindow 构造带 token 头的窗口操作请求并直调 handler。
func postShellWindow(t *testing.T, op string, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("编码请求失败: %v", err)
		}
	}
	req := httptest.NewRequest(http.MethodPost, shellapi.WindowBaseURL+"/"+op, &buf)
	if token != "" {
		req.Header.Set(shellapi.TokenHeader, token)
	}
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s := &Server{}
	switch op {
	case "open":
		s.handleShellWindowOpen(rec, req)
	case "close":
		s.handleShellWindowClose(rec, req)
	case "activate":
		s.handleShellWindowActivate(rec, req)
	default:
		t.Fatalf("未知操作 %q", op)
	}
	return rec
}

// getShellCaps 直调 caps handler。
func getShellCaps(t *testing.T, method string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/shell/caps", nil)
	rec := httptest.NewRecorder()
	(&Server{}).handleShellCaps(rec, req)
	return rec
}

func TestShell_TokenRequiredForWindowOps(t *testing.T) {
	defer SetShellOps(nil)
	defer SetShellToken("")
	ops := &fakeShellOps{openOK: true}
	SetShellOps(ops)
	SetShellToken("tok-abc123")

	// 缺失头 → 401，hook 不得被调用。
	rec := postShellWindow(t, "open", "", map[string]any{"name": "openSettingsWindow", "id": ""})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("缺 token 应 401，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec)["reason"]; got != "bad-token" {
		t.Fatalf("缺 token reason 应为 bad-token，实际 %v", got)
	}
	if ops.openCalls != 0 {
		t.Fatalf("缺 token 时 hook 不应被调用，实际 %d 次", ops.openCalls)
	}

	// 错误 token → 401（与缺失同响应：不区分「没带」与「带错」，少一种状态，
	// 也不给攻击者「确认头名存在」的额外信号）。
	rec = postShellWindow(t, "open", "wrong-token", map[string]any{"name": "openSettingsWindow", "id": ""})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("错 token 应 401，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if ops.openCalls != 0 {
		t.Fatalf("错 token 时 hook 不应被调用，实际 %d 次", ops.openCalls)
	}

	// 正确 token → 过了这道门（派发语义在下一切片详测）。
	rec = postShellWindow(t, "open", "tok-abc123", map[string]any{"name": "openSettingsWindow", "id": ""})
	if rec.Code == http.StatusUnauthorized {
		t.Fatalf("正确 token 不应被拒，实际 %d（%s）", rec.Code, rec.Body.String())
	}

	// token 未配置（空）+ hook 已注册 → 一律 401：「没配 token」绝不能等价于
	// 「谁都能进」（mcpsrv BearerAuth 同款 fail-closed 语义）。
	SetShellToken("")
	rec = postShellWindow(t, "open", "tok-abc123", map[string]any{"name": "openSettingsWindow", "id": ""})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token 未配置应 fail-closed 401，实际 %d（%s）", rec.Code, rec.Body.String())
	}
}

func TestShell_CapsNeedsNoToken(t *testing.T) {
	defer SetShellOps(nil)
	defer SetShellToken("")
	SetShellOps(&fakeShellOps{})
	SetShellToken("tok-secret-value")
	// caps 是只读能力表（无敏感信息、parity/CI 基准），不要求 token；
	// 但也绝不能把 token 本身回出去。
	rec := getShellCaps(t, http.MethodGet)
	if rec.Code != http.StatusOK {
		t.Fatalf("caps 不应要求 token，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("tok-secret-value")) {
		t.Fatalf("caps 响应泄露了 token：%s", rec.Body.String())
	}
}

func TestShell_OpenCloseActivateDispatch(t *testing.T) {
	defer SetShellOps(nil)
	defer SetShellToken("")
	ops := &fakeShellOps{openOK: true, activateOK: true}
	SetShellOps(ops)
	SetShellToken("tok-abc123")

	// open：name/id 原样透传（多实例 id 原样，不做任何转义——转义是
	// shellapi.Spec.PathFor 的职责，归壳侧）。
	rec := postShellWindow(t, "open", "tok-abc123",
		map[string]any{"name": "openRewriteEditWindow", "id": "a b&c=x"})
	if rec.Code != http.StatusOK {
		t.Fatalf("open 成功应 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if m := decodeBody(t, rec); m["ok"] != true {
		t.Fatalf("open 响应应 ok:true：%v", m)
	}
	if ops.openCalls != 1 || ops.openName != "openRewriteEditWindow" || ops.openID != "a b&c=x" {
		t.Fatalf("open 参数没透传：calls=%d name=%q id=%q", ops.openCalls, ops.openName, ops.openID)
	}

	// close：单实例窗口 id 为空也透传（Ops 实现负责忽略）。
	rec = postShellWindow(t, "close", "tok-abc123",
		map[string]any{"name": "openDetailWindow", "id": ""})
	if rec.Code != http.StatusOK {
		t.Fatalf("close 应 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if ops.closeCalls != 1 || ops.closeName != "openDetailWindow" || ops.closeID != "" {
		t.Fatalf("close 参数没透传：calls=%d name=%q id=%q", ops.closeCalls, ops.closeName, ops.closeID)
	}

	// activate：置前语义同 open（置前失败就开窗是 Ops 实现的事）。
	rec = postShellWindow(t, "activate", "tok-abc123",
		map[string]any{"name": "openBreakpointExecWindow", "id": ""})
	if rec.Code != http.StatusOK {
		t.Fatalf("activate 应 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if ops.activateCalls != 1 || ops.actName != "openBreakpointExecWindow" {
		t.Fatalf("activate 参数没透传：calls=%d name=%q id=%q", ops.activateCalls, ops.actName, ops.actID)
	}
}

func TestShell_OpsRefusalIs500(t *testing.T) {
	defer SetShellOps(nil)
	defer SetShellToken("")
	SetShellOps(&fakeShellOps{}) // openOK / activateOK 均 false：环境拒绝
	SetShellToken("tok-abc123")

	rec := postShellWindow(t, "open", "tok-abc123", map[string]any{"name": "openSettingsWindow"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("open 被拒应 500，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec)["reason"]; got != "open-failed" {
		t.Fatalf("open 拒绝 reason 应为 open-failed，实际 %v", got)
	}

	rec = postShellWindow(t, "activate", "tok-abc123", map[string]any{"name": "openBreakpointWindow"})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("activate 被拒应 500，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec)["reason"]; got != "activate-failed" {
		t.Fatalf("activate 拒绝 reason 应为 activate-failed，实际 %v", got)
	}

	// close 无返回值（未知窗口静默忽略，Windows 同款语义），没有拒绝分支。
	rec = postShellWindow(t, "close", "tok-abc123", map[string]any{"name": "openAIWindow"})
	if rec.Code != http.StatusOK {
		t.Fatalf("close 无拒绝分支，应恒 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
}

func TestShell_UnknownWindowNameIs400(t *testing.T) {
	defer SetShellOps(nil)
	defer SetShellToken("")
	ops := &fakeShellOps{openOK: true, activateOK: true}
	SetShellOps(ops)
	SetShellToken("tok-abc123")

	for _, body := range []map[string]any{
		{"name": "openInterceptWindow"}, // 幽灵探测项：Windows 从未 Bind，不在 Specs 表
		{"name": "winMinimize"},         // 窗口控制函数不在 Specs 表（桥也不注入）
		{"name": ""},
		{}, // 缺 name 字段
	} {
		rec := postShellWindow(t, "open", "tok-abc123", body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("未知名 %v 应 400，实际 %d（%s）", body, rec.Code, rec.Body.String())
		}
		if got := decodeBody(t, rec)["reason"]; got != "unknown-window" {
			t.Fatalf("未知名 reason 应为 unknown-window，实际 %v", got)
		}
	}
	if ops.openCalls != 0 {
		t.Fatalf("未知名不应触达 hook，实际 %d 次", ops.openCalls)
	}
}

func TestShell_BadBodyAndMethod(t *testing.T) {
	defer SetShellOps(nil)
	defer SetShellToken("")
	SetShellOps(&fakeShellOps{openOK: true})
	SetShellToken("tok-abc123")

	req := httptest.NewRequest(http.MethodPost, shellapi.WindowOpenURL, bytes.NewBufferString("{not json"))
	req.Header.Set(shellapi.TokenHeader, "tok-abc123")
	rec := httptest.NewRecorder()
	(&Server{}).handleShellWindowOpen(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if decodeBody(t, rec)["ok"] != false {
		t.Fatalf("400 响应应 ok:false：%s", rec.Body.String())
	}

	// 非 POST → 405（三个窗口端点同款）。
	for _, h := range []func(http.ResponseWriter, *http.Request){
		(&Server{}).handleShellWindowOpen,
		(&Server{}).handleShellWindowClose,
		(&Server{}).handleShellWindowActivate,
	} {
		req := httptest.NewRequest(http.MethodGet, shellapi.WindowOpenURL, nil)
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("GET 应 405，实际 %d", rec.Code)
		}
	}
}

func TestShell_CapsContent(t *testing.T) {
	defer SetShellOps(nil)
	defer SetShellToken("")
	SetShellOps(&fakeShellOps{})
	SetShellToken("tok-secret-value")

	rec := getShellCaps(t, http.MethodGet)
	if rec.Code != http.StatusOK {
		t.Fatalf("caps 应 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	m := decodeBody(t, rec)
	if m["ok"] != true || m["shell"] != true {
		t.Fatalf("caps 应含 ok:true/shell:true：%v", m)
	}
	ops, ok := m["ops"].([]any)
	if !ok || len(ops) != 4 {
		t.Fatalf("caps ops 能力位应为 4 项：%v", m["ops"])
	}
	for i, want := range []string{"open", "close", "activate", "finishClose"} {
		if got := ops[i].(string); got != want {
			t.Fatalf("caps ops[%d] = %q，want %q", i, got, want)
		}
	}
	windows, ok := m["windows"].([]any)
	if !ok || len(windows) != len(shellapi.Specs) {
		t.Fatalf("caps windows 应为 Specs 全表 %d 项，实际 %v", len(shellapi.Specs), m["windows"])
	}
	// 每项字段与 shellapi.Specs（契约基准表）派生一致；抽查字面量锁形状。
	byName := map[string]map[string]any{}
	for _, it := range windows {
		w := it.(map[string]any)
		byName[w["name"].(string)] = w
	}
	for _, spec := range shellapi.Specs {
		w, ok := byName[spec.Name]
		if !ok {
			t.Fatalf("caps windows 缺 %s", spec.Name)
		}
		if w["path"] != spec.Path || w["geomKey"] != spec.GeomKey {
			t.Fatalf("%s path/geomKey 派生不一致：%v", spec.Name, w)
		}
		if w["multiInstance"] != spec.MultiInstance || w["destroyOnClose"] != spec.DestroyOnClose {
			t.Fatalf("%s multiInstance/destroyOnClose 派生不一致：%v", spec.Name, w)
		}
	}
	re := byName["openRewriteEditWindow"]
	if re["path"] != "/rewriteedit" || re["multiInstance"] != true || re["destroyOnClose"] != true {
		t.Fatalf("openRewriteEditWindow 字面量不符（多实例基准项）：%v", re)
	}
	st := byName["openSettingsWindow"]
	if st["path"] != "/settings" || st["multiInstance"] != false || st["destroyOnClose"] != false {
		t.Fatalf("openSettingsWindow 字面量不符（单实例基准项）：%v", st)
	}

	// 非 GET → 405。
	req := httptest.NewRequest(http.MethodPost, "/api/shell/caps", nil)
	rec = httptest.NewRecorder()
	(&Server{}).handleShellCaps(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("caps POST 应 405，实际 %d", rec.Code)
	}
}

// TestShell_RoutesWired 验证 routes 真把 /api/shell/* 接上了（端到端走
// lanGuard → cors → csrfGuard → mux 全链路，防「注册了 handler 但路径写错」）。
// routes 会拉起 jank 后台采样，用 QING_JANK_LOG 指到临时目录收容副作用。
func TestShell_RoutesWired(t *testing.T) {
	t.Setenv("QING_JANK_LOG", filepath.Join(t.TempDir(), "jank.jsonl"))
	a := &Server{mux: http.NewServeMux()}
	a.routes()
	h := a.Handler()

	loopback := func(r *http.Request) { r.RemoteAddr = "127.0.0.1:40000" }

	// caps GET 经全链路：路由已接（未注册 ops → 501 no-shell，而非 404）。
	req := httptest.NewRequest(http.MethodGet, "/api/shell/caps", nil)
	loopback(req)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("经全链路 caps 应 501（404 = 路由没接上），实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec)["reason"]; got != "no-shell" {
		t.Fatalf("经全链路 caps reason 应为 no-shell，实际 %v", got)
	}

	// 三个窗口端点 + 菜单状态端点同样已接：POST（带 csrfGuard 要求的 application/json）→ 501。
	for _, u := range []string{shellapi.WindowOpenURL, shellapi.WindowCloseURL, shellapi.WindowActivateURL, shellapi.MenuStateURL} {
		req := httptest.NewRequest(http.MethodPost, u, bytes.NewBufferString(`{"name":"openSettingsWindow"}`))
		loopback(req)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotImplemented {
			t.Fatalf("经全链路 %s 应 501（404 = 路由没接上），实际 %d（%s）", u, rec.Code, rec.Body.String())
		}
	}

	// token 是**叠加**在 csrfGuard 之上的第二层，不是替代：缺 application/json
	// 的写请求仍被中间件 415 拦下（桥 POST 本就带该 Content-Type，不冲突）。
	req = httptest.NewRequest(http.MethodPost, shellapi.WindowOpenURL, bytes.NewBufferString(`{"name":"openSettingsWindow"}`))
	loopback(req)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("缺 application/json 应被 csrfGuard 415 拦下，实际 %d（%s）", rec.Code, rec.Body.String())
	}

	// 注册后端到端：正确 token + 正确 Content-Type → 200 ok:true。
	defer SetShellOps(nil)
	defer SetShellToken("")
	SetShellOps(&fakeShellOps{openOK: true})
	SetShellToken("tok-e2e")
	req = httptest.NewRequest(http.MethodPost, shellapi.WindowOpenURL, bytes.NewBufferString(`{"name":"openSettingsWindow","id":""}`))
	loopback(req)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(shellapi.TokenHeader, "tok-e2e")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("端到端 open 应 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if decodeBody(t, rec)["ok"] != true {
		t.Fatalf("端到端 open 响应应 ok:true：%s", rec.Body.String())
	}
}

func TestShell_NoOpsReturns501(t *testing.T) {
	SetShellOps(nil)
	SetShellToken("")

	if rec := getShellCaps(t, http.MethodGet); rec.Code != http.StatusNotImplemented {
		t.Fatalf("caps 无 hook 应 501，实际 %d（%s）", rec.Code, rec.Body.String())
	} else if got := decodeBody(t, rec)["reason"]; got != "no-shell" {
		t.Fatalf("caps reason 应为 no-shell，实际 %v", got)
	}
	for _, op := range []string{"open", "close", "activate"} {
		rec := postShellWindow(t, op, "", map[string]any{"name": "openSettingsWindow", "id": ""})
		if rec.Code != http.StatusNotImplemented {
			t.Fatalf("%s 无 hook 应 501，实际 %d（%s）", op, rec.Code, rec.Body.String())
		}
		if got := decodeBody(t, rec)["reason"]; got != "no-shell" {
			t.Fatalf("%s reason 应为 no-shell，实际 %v", op, got)
		}
	}
}

type fakeShellDragZoomOps struct {
	dragCalls, zoomCalls int
	lastName, lastID     string
	ok                   bool
}

func (f *fakeShellDragZoomOps) StartDrag(name, id string) bool {
	f.dragCalls++
	f.lastName, f.lastID = name, id
	return f.ok
}

func (f *fakeShellDragZoomOps) Zoom(name, id string) bool {
	f.zoomCalls++
	f.lastName, f.lastID = name, id
	return f.ok
}

func postShellDragZoom(t *testing.T, url, method, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString(body)
	req := httptest.NewRequest(method, url, &buf)
	if token != "" {
		req.Header.Set(shellapi.TokenHeader, token)
	}
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s := &Server{}
	if url == shellapi.WindowZoomURL {
		s.handleShellWindowZoom(rec, req)
	} else {
		s.handleShellWindowDrag(rec, req)
	}
	return rec
}

func TestShell_WindowDragZoom(t *testing.T) {
	defer SetShellDragZoomOps(nil)
	defer SetShellToken("")

	// 未注册 → 501
	SetShellDragZoomOps(nil)
	SetShellToken("tok-dz")
	rec := postShellDragZoom(t, shellapi.WindowDragURL, http.MethodPost, "tok-dz", `{"name":"","id":""}`)
	if rec.Code != http.StatusNotImplemented || decodeBody(t, rec)["reason"] != "no-shell" {
		t.Fatalf("drag 未注册应 501 no-shell，实际 %d (%s)", rec.Code, rec.Body.String())
	}

	ops := &fakeShellDragZoomOps{ok: true}
	SetShellDragZoomOps(ops)

	// 非 POST → 405
	if rec := postShellDragZoom(t, shellapi.WindowDragURL, http.MethodGet, "tok-dz", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET drag 应 405，实际 %d", rec.Code)
	}

	// token 缺失 / 错误 / 空配置 → 401 且不触发 ops
	for _, tok := range []string{"", "wrong"} {
		rec := postShellDragZoom(t, shellapi.WindowZoomURL, http.MethodPost, tok, `{"name":"","id":""}`)
		if rec.Code != http.StatusUnauthorized || decodeBody(t, rec)["reason"] != "bad-token" {
			t.Fatalf("token=%q 应 401 bad-token，实际 %d (%s)", tok, rec.Code, rec.Body.String())
		}
	}
	SetShellToken("")
	if rec := postShellDragZoom(t, shellapi.WindowDragURL, http.MethodPost, "tok-dz", `{"name":"","id":""}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("空 token 配置应 fail-closed 401，实际 %d", rec.Code)
	}
	if ops.dragCalls != 0 || ops.zoomCalls != 0 {
		t.Fatalf("鉴权失败不应调用 ops: drag=%d zoom=%d", ops.dragCalls, ops.zoomCalls)
	}

	SetShellToken("tok-dz")
	// 非法 JSON → 400
	if rec := postShellDragZoom(t, shellapi.WindowDragURL, http.MethodPost, "tok-dz", `{bad`); rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d", rec.Code)
	}
	// 未知子窗 → 400 unknown-window
	rec = postShellDragZoom(t, shellapi.WindowDragURL, http.MethodPost, "tok-dz", `{"name":"noSuchWin","id":""}`)
	if rec.Code != http.StatusBadRequest || decodeBody(t, rec)["reason"] != "unknown-window" {
		t.Fatalf("未知子窗应 400 unknown-window，实际 %d (%s)", rec.Code, rec.Body.String())
	}

	// 主窗（空 name）→ 放行并触发 StartDrag / Zoom
	rec = postShellDragZoom(t, shellapi.WindowDragURL, http.MethodPost, "tok-dz", `{"name":"","id":""}`)
	if rec.Code != http.StatusOK || ops.dragCalls != 1 || ops.lastName != "" {
		t.Fatalf("主窗 drag 应 200 且调用 StartDrag(\"\",\"\")，实际 code=%d calls=%d name=%q", rec.Code, ops.dragCalls, ops.lastName)
	}
	rec = postShellDragZoom(t, shellapi.WindowZoomURL, http.MethodPost, "tok-dz", `{"name":"","id":""}`)
	if rec.Code != http.StatusOK || ops.zoomCalls != 1 || ops.lastName != "" {
		t.Fatalf("主窗 zoom 应 200 且调用 Zoom(\"\",\"\")，实际 code=%d calls=%d name=%q", rec.Code, ops.zoomCalls, ops.lastName)
	}

	// 已知子窗（含多实例 id）→ 原样透传
	rec = postShellDragZoom(t, shellapi.WindowDragURL, http.MethodPost, "tok-dz", `{"name":"openRewriteEditWindow","id":"r1"}`)
	if rec.Code != http.StatusOK || ops.lastName != "openRewriteEditWindow" || ops.lastID != "r1" {
		t.Fatalf("子窗 drag 应透传 name/id，实际 code=%d name=%q id=%q", rec.Code, ops.lastName, ops.lastID)
	}

	// Ops 返回 false → 500 window-not-found
	ops.ok = false
	rec = postShellDragZoom(t, shellapi.WindowZoomURL, http.MethodPost, "tok-dz", `{"name":"openSettingsWindow","id":""}`)
	if rec.Code != http.StatusInternalServerError || decodeBody(t, rec)["reason"] != "window-not-found" {
		t.Fatalf("Ops 返回 false 应 500 window-not-found，实际 %d (%s)", rec.Code, rec.Body.String())
	}
}

type fakeShellMenuStateOps struct {
	calls int
	last  shellapi.MenuUIState
}

func (f *fakeShellMenuStateOps) UpdateMenuUIState(st shellapi.MenuUIState) {
	f.calls++
	f.last = st
}

func postShellMenuState(t *testing.T, method, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, shellapi.MenuStateURL, bytes.NewBufferString(body))
	if token != "" {
		req.Header.Set(shellapi.TokenHeader, token)
	}
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	(&Server{}).handleShellMenuState(rec, req)
	return rec
}

func TestShell_MenuStateEndpoint(t *testing.T) {
	defer SetShellMenuStateOps(nil)
	defer SetShellToken("")

	// 非 POST → 405
	SetShellMenuStateOps(nil)
	SetShellToken("tok-menu")
	if rec := postShellMenuState(t, http.MethodGet, "tok-menu", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET menu/state 应 405，实际 %d", rec.Code)
	}

	// 未注册 → 501 no-shell
	rec := postShellMenuState(t, http.MethodPost, "tok-menu", `{"sidebarOpen":true}`)
	if rec.Code != http.StatusNotImplemented || decodeBody(t, rec)["reason"] != "no-shell" {
		t.Fatalf("未注册应 501 no-shell，实际 %d (%s)", rec.Code, rec.Body.String())
	}

	ops := &fakeShellMenuStateOps{}
	SetShellMenuStateOps(ops)

	// token 缺失 / 错误 / 未配置 → 401 bad-token，不触达 ops
	for _, tok := range []string{"", "wrong-tok"} {
		rec := postShellMenuState(t, http.MethodPost, tok, `{"sidebarOpen":true}`)
		if rec.Code != http.StatusUnauthorized || decodeBody(t, rec)["reason"] != "bad-token" {
			t.Fatalf("token=%q 应 401 bad-token，实际 %d (%s)", tok, rec.Code, rec.Body.String())
		}
	}
	SetShellToken("")
	if rec := postShellMenuState(t, http.MethodPost, "tok-menu", `{"sidebarOpen":true}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("空 token 配置应 fail-closed 401，实际 %d", rec.Code)
	}
	if ops.calls != 0 {
		t.Fatalf("鉴权失败不应调用 ops，实际 %d", ops.calls)
	}

	SetShellToken("tok-menu")

	// 非法 JSON → 400
	if rec := postShellMenuState(t, http.MethodPost, "tok-menu", `{invalid`); rec.Code != http.StatusBadRequest {
		t.Fatalf("非法 JSON 应 400，实际 %d (%s)", rec.Code, rec.Body.String())
	}
	// 空 body → 400
	if rec := postShellMenuState(t, http.MethodPost, "tok-menu", ``); rec.Code != http.StatusBadRequest {
		t.Fatalf("空 body 应 400，实际 %d (%s)", rec.Code, rec.Body.String())
	}
	// 超过 32KB → 400
	oversized := `{"layout":"` + string(bytes.Repeat([]byte("a"), (32<<10)+64)) + `"}`
	if rec := postShellMenuState(t, http.MethodPost, "tok-menu", oversized); rec.Code != http.StatusBadRequest {
		t.Fatalf("超 32KB 应 400，实际 %d", rec.Code)
	}
	if ops.calls != 0 {
		t.Fatalf("400 错误不应调用 ops，实际 %d", ops.calls)
	}

	// 合法 payload → 200 ok:true 且完整传递字段
	valid := `{"sidebarOpen":true,"layout":"vertical","zen":true,"turbo":true,"sysProxyOn":false,"recentFiles":[{"path":"/tmp/a.har","name":"a.har","abs":true}]}`
	rec = postShellMenuState(t, http.MethodPost, "tok-menu", valid)
	if rec.Code != http.StatusOK || decodeBody(t, rec)["ok"] != true {
		t.Fatalf("合法 payload 应 200 ok:true，实际 %d (%s)", rec.Code, rec.Body.String())
	}
	if ops.calls != 1 {
		t.Fatalf("应调用 1 次 ops，实际 %d", ops.calls)
	}
	got := ops.last
	if !got.SidebarOpen || got.Layout != "vertical" || !got.Zen || !got.Turbo {
		t.Fatalf("状态字段不一致: %+v", got)
	}
	if got.SysProxyOn == nil || *got.SysProxyOn != false {
		t.Fatalf("SysProxyOn 应为 false 指针: %v", got.SysProxyOn)
	}
	if len(got.RecentFiles) != 1 || got.RecentFiles[0].Path != "/tmp/a.har" || got.RecentFiles[0].Name != "a.har" || !got.RecentFiles[0].Abs {
		t.Fatalf("RecentFiles 不一致: %+v", got.RecentFiles)
	}
}
