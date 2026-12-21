package winmgr

import (
	"fmt"
	"testing"

	"qing/core/internal/shellapi"
	"qing/core/internal/shellgeom"
)

// ————— 测试替身：全部行为断言走 Platform 动作序列与几何存取两个 seam —————

// platCall 是一次平台动作的记录（kind 区分 show/hide/destroy/focus）。
type platCall struct {
	kind string // "show" / "hide" / "destroy" / "focus"
	name string
	id   string
	path string
	geom shellgeom.Geom
}

// fakePlatform 是 Platform 的测试替身：按序记录 winmgr 发出的全部平台动作，
// 是决策行为唯一的观察口（不 mock 内部结构，只看决策输出）。
type fakePlatform struct {
	calls     []platCall
	failShow  bool            // Show 一律返回 false（模拟平台创建失败）
	focusFail map[string]bool // key 为 "name/id"，命中的 Focus 返回 false
}

func (f *fakePlatform) Show(req ShowRequest) bool {
	f.calls = append(f.calls, platCall{kind: "show", name: req.Name, id: req.ID, path: req.Path, geom: req.Geom})
	return !f.failShow
}

func (f *fakePlatform) Hide(name, id string) {
	f.calls = append(f.calls, platCall{kind: "hide", name: name, id: id})
}

func (f *fakePlatform) Destroy(name, id string) {
	f.calls = append(f.calls, platCall{kind: "destroy", name: name, id: id})
}

func (f *fakePlatform) Focus(name, id string) bool {
	f.calls = append(f.calls, platCall{kind: "focus", name: name, id: id})
	return !f.focusFail[name+"/"+id]
}

// actionsOf 返回某一类动作的记录序列。
func (f *fakePlatform) actionsOf(kind string) []platCall {
	var out []platCall
	for _, c := range f.calls {
		if c.kind == kind {
			out = append(out, c)
		}
	}
	return out
}

// targetsOf 返回某一类动作的 "name/id" 目标序列（级联顺序断言用）。
func (f *fakePlatform) targetsOf(kind string) []string {
	var out []string
	for _, c := range f.actionsOf(kind) {
		out = append(out, c.name+"/"+c.id)
	}
	return out
}

// kindsOf 返回动作种类序列（如 ["show","focus","show"]，混合序列断言用）。
func kindsOf(calls []platCall) []string {
	out := make([]string, 0, len(calls))
	for _, c := range calls {
		out = append(out, c.kind)
	}
	return out
}

// fakeGeom 是几何存取的测试替身（内存 map，不落盘）。
type fakeGeom struct {
	data map[string]shellgeom.Geom
}

func (f *fakeGeom) Load(key string) (shellgeom.Geom, bool) {
	g, ok := f.data[key]
	return g, ok
}

func (f *fakeGeom) Save(key string, g shellgeom.Geom) {
	if f.data == nil {
		f.data = map[string]shellgeom.Geom{}
	}
	f.data[key] = g
}

// newTestManager 构造被测 Manager：主窗几何固定可给（W=0 视为未知）。
func newTestManager(p Platform, gs GeomStore, main shellgeom.Geom) *Manager {
	return New(Config{
		Platform: p,
		Geom:     gs,
		MainGeom: func() (shellgeom.Geom, bool) { return main, main.W > 0 },
	})
}

// ————— 决策行为测试 —————

// TestHiddenLRUEvictionLimit1 默认容量 1（与 Windows 壳 childHiddenLimit=1 一致）：
// 第二个窗隐藏时队首（最早隐藏）被淘汰销毁，最近隐藏的留在队尾。
func TestHiddenLRUEvictionLimit1(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	mgr.Open("openSettingsWindow", "")
	mgr.Open("openRewriteWindow", "")
	mgr.Close("openSettingsWindow", "") // LRU: [settings]
	mgr.Close("openRewriteWindow", "")  // LRU: [settings, rewrite] → 淘汰 settings

	if got := p.targetsOf("destroy"); len(got) != 1 || got[0] != "openSettingsWindow/" {
		t.Errorf("淘汰销毁序列 = %v，want [openSettingsWindow/]（队首最早隐藏者）", got)
	}
	wantOrder := []Ref{{Name: "openRewriteWindow"}}
	if diff := orderDiff(mgr.HiddenOrder(), wantOrder); diff != "" {
		t.Errorf("HiddenOrder = %v，want %v（%s）", mgr.HiddenOrder(), wantOrder, diff)
	}
	if mgr.IsOpen("openSettingsWindow", "") {
		t.Error("被淘汰的 settings 窗应已销毁（IsOpen=false）")
	}
	if !mgr.IsOpen("openRewriteWindow", "") {
		t.Error("最近隐藏的 rewrite 窗应仍在缓存（IsOpen=true）")
	}
}

// TestHiddenLRUEvictionLimit2 容量 2：第三次隐藏才触发淘汰，仍淘汰队首。
func TestHiddenLRUEvictionLimit2(t *testing.T) {
	p := &fakePlatform{}
	mgr := New(Config{
		Platform:    p,
		Geom:        &fakeGeom{},
		MainGeom:    func() (shellgeom.Geom, bool) { return shellgeom.Geom{W: 1440, H: 900}, true },
		HiddenLimit: 2,
	})

	mgr.Open("openSettingsWindow", "")
	mgr.Open("openRewriteWindow", "")
	mgr.Open("openDetailWindow", "")
	mgr.Close("openSettingsWindow", "") // LRU: [settings]
	mgr.Close("openRewriteWindow", "")  // LRU: [settings, rewrite]
	mgr.Close("openDetailWindow", "")   // LRU: [settings, rewrite, detail] → 淘汰 settings

	if got := p.targetsOf("destroy"); len(got) != 1 || got[0] != "openSettingsWindow/" {
		t.Errorf("淘汰销毁序列 = %v，want [openSettingsWindow/]", got)
	}
	wantOrder := []Ref{{Name: "openRewriteWindow"}, {Name: "openDetailWindow"}}
	if diff := orderDiff(mgr.HiddenOrder(), wantOrder); diff != "" {
		t.Errorf("HiddenOrder = %v，want %v（%s）", mgr.HiddenOrder(), wantOrder, diff)
	}
}

// TestHiddenLRURehideRecency 隐藏窗被重新打开（置前）后离开队列；再次隐藏按
// 最近原则排在队尾——淘汰顺序始终跟随最近隐藏时间。
func TestHiddenLRURehideRecency(t *testing.T) {
	p := &fakePlatform{}
	mgr := New(Config{
		Platform:    p,
		Geom:        &fakeGeom{},
		MainGeom:    func() (shellgeom.Geom, bool) { return shellgeom.Geom{W: 1440, H: 900}, true },
		HiddenLimit: 2,
	})

	mgr.Open("openSettingsWindow", "")
	mgr.Open("openRewriteWindow", "")
	mgr.Close("openSettingsWindow", "") // LRU: [settings]
	mgr.Close("openRewriteWindow", "")  // LRU: [settings, rewrite]
	mgr.Open("openSettingsWindow", "")  // settings 置前出队 → LRU: [rewrite]
	mgr.Close("openSettingsWindow", "") // LRU: [rewrite, settings]
	mgr.Open("openGatewayWindow", "")
	mgr.Close("openGatewayWindow", "") // LRU: [rewrite, settings, gateway] → 淘汰 rewrite

	if got := p.targetsOf("destroy"); len(got) != 1 || got[0] != "openRewriteWindow/" {
		t.Errorf("淘汰销毁序列 = %v，want [openRewriteWindow/]（重新隐藏后 settings 已是次新）", got)
	}
	wantOrder := []Ref{{Name: "openSettingsWindow"}, {Name: "openGatewayWindow"}}
	if diff := orderDiff(mgr.HiddenOrder(), wantOrder); diff != "" {
		t.Errorf("HiddenOrder = %v，want %v（%s）", mgr.HiddenOrder(), wantOrder, diff)
	}
}

// TestReopenFromHiddenRefocusesAndClearsLRU 隐藏窗重开 = 置前（不重建），且离开
// 隐藏缓存（IsHidden=false、队列为空）。
func TestReopenFromHiddenRefocusesAndClearsLRU(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	mgr.Open("openSettingsWindow", "")
	mgr.Close("openSettingsWindow", "")
	if !mgr.IsHidden("openSettingsWindow", "") {
		t.Fatal("Close 后窗口应处于隐藏缓存")
	}
	if !mgr.Open("openSettingsWindow", "") {
		t.Fatal("重开应成功")
	}
	if got := len(p.actionsOf("show")); got != 1 {
		t.Errorf("show 动作次数 = %d，want 1（隐藏缓存重开走置前）", got)
	}
	if got := len(p.actionsOf("focus")); got != 1 {
		t.Errorf("focus 动作次数 = %d，want 1", got)
	}
	if mgr.IsHidden("openSettingsWindow", "") {
		t.Error("重开后不应仍在隐藏缓存")
	}
	if len(mgr.HiddenOrder()) != 0 {
		t.Errorf("HiddenOrder = %v，want 空", mgr.HiddenOrder())
	}
	if !mgr.IsOpen("openSettingsWindow", "") {
		t.Error("重开后 IsOpen 应为 true")
	}
}

// TestMultiInstanceIsolationByID 多实例窗口按 id 隔离（Windows rewriteEditWins /
// bpEditWins map[string]*childWin 语义）：两个 id 并存互不串，路由带各自的
// ?id= query；关一个不影响另一个。
func TestMultiInstanceIsolationByID(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openRewriteEditWindow", "r1") || !mgr.Open("openRewriteEditWindow", "r2") {
		t.Fatal("两个实例的 Open 都应成功")
	}
	shows := p.actionsOf("show")
	if len(shows) != 2 {
		t.Fatalf("show 动作次数 = %d，want 2（两个独立实例）", len(shows))
	}
	wantPaths := map[string]bool{"/rewriteedit?id=r1": false, "/rewriteedit?id=r2": false}
	for _, c := range shows {
		if _, seen := wantPaths[c.path]; !seen {
			t.Errorf("show 路由 = %q，不在期望集合 {/rewriteedit?id=r1, /rewriteedit?id=r2}", c.path)
		}
		wantPaths[c.path] = true
	}
	for path, seen := range wantPaths {
		if !seen {
			t.Errorf("缺 show 路由 %q", path)
		}
	}
	if !mgr.IsOpen("openRewriteEditWindow", "r1") || !mgr.IsOpen("openRewriteEditWindow", "r2") {
		t.Error("两个实例都应登记")
	}
	// 关 r1（destroyOnClose）只销毁 r1。
	mgr.Close("openRewriteEditWindow", "r1")
	destroys := p.actionsOf("destroy")
	if len(destroys) != 1 || destroys[0].id != "r1" {
		t.Errorf("destroy 序列 = %v，want 仅 r1", p.targetsOf("destroy"))
	}
	if mgr.IsOpen("openRewriteEditWindow", "r1") {
		t.Error("r1 销毁后 IsOpen 应为 false")
	}
	if !mgr.IsOpen("openRewriteEditWindow", "r2") {
		t.Error("r2 不应受 r1 关闭影响")
	}
}

// TestMultiInstanceSameIDOpensActivates 同 id 再 Open → 置前而非新窗（Windows
// childWin.open 语义在多实例 map 上同样成立）。
func TestMultiInstanceSameIDOpensActivates(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openBreakpointEditWindow", "bp7") || !mgr.Open("openBreakpointEditWindow", "bp7") {
		t.Fatal("两次 Open 都应成功")
	}
	if got := len(p.actionsOf("show")); got != 1 {
		t.Errorf("show 动作次数 = %d，want 1（同 id 复用同一实例）", got)
	}
	if got := len(p.actionsOf("focus")); got != 1 {
		t.Errorf("focus 动作次数 = %d，want 1", got)
	}
}

// TestMultiInstanceEmptyIDIsNewIntent 空 id = 「新建意图」：路由无 query，两次
// 空 id Open 归一为同一个窗（Windows key "__new__" 折叠约定）。
func TestMultiInstanceEmptyIDIsNewIntent(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openRewriteEditWindow", "") || !mgr.Open("openRewriteEditWindow", "") {
		t.Fatal("两次 Open 都应成功")
	}
	shows := p.actionsOf("show")
	if len(shows) != 1 {
		t.Fatalf("show 动作次数 = %d，want 1（空 id 归一为同一新建意图窗）", len(shows))
	}
	if shows[0].path != "/rewriteedit" {
		t.Errorf("新建意图路由 = %q，want /rewriteedit（无 query）", shows[0].path)
	}
}

// TestActivateCreatesWhenMissing activate 对未开窗 = create-if-missing（Windows
// activateBreakpointExec/Resp Bind 语义：置前失败就开窗——断点是阻断式功能，
// 不主动顶出来用户不知道有请求卡着；main.go:416/426）。
func TestActivateCreatesWhenMissing(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Activate("openBreakpointExecWindow", "") {
		t.Fatal("Activate 未开窗应成功（顺带创建）")
	}
	if got := len(p.actionsOf("show")); got != 1 {
		t.Errorf("show 动作次数 = %d，want 1（未开 → 创建）", got)
	}
	if got := len(p.actionsOf("focus")); got != 0 {
		t.Errorf("focus 动作次数 = %d，want 0", got)
	}
	if !mgr.IsOpen("openBreakpointExecWindow", "") {
		t.Error("Activate 后 IsOpen 应为 true")
	}
}

// TestActivateFocusesWhenOpen activate 对已开窗 = 置前（不重建）；对隐藏缓存中
// 的窗同样置前恢复显示。
func TestActivateFocusesWhenOpen(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	mgr.Open("openBreakpointExecWindow", "")
	mgr.Activate("openBreakpointExecWindow", "")
	if got := len(p.actionsOf("show")); got != 1 {
		t.Errorf("show 动作次数 = %d，want 1（已开 → 只置前）", got)
	}
	if got := len(p.actionsOf("focus")); got != 1 {
		t.Errorf("focus 动作次数 = %d，want 1", got)
	}
	// 隐藏进缓存后再 Activate：恢复显示。
	mgr.Close("openBreakpointExecWindow", "")
	if !mgr.IsHidden("openBreakpointExecWindow", "") {
		t.Fatal("Close 后应进隐藏缓存")
	}
	if !mgr.Activate("openBreakpointExecWindow", "") {
		t.Fatal("Activate 隐藏窗应成功")
	}
	if got := len(p.actionsOf("show")); got != 1 {
		t.Errorf("show 动作次数 = %d，want 1（缓存恢复走置前不重建）", got)
	}
	if mgr.IsHidden("openBreakpointExecWindow", "") {
		t.Error("Activate 后不应仍处于隐藏缓存")
	}
}

// TestActivateUnknownNameReturnsFalse activate 未知窗口名返回 false。
func TestActivateUnknownNameReturnsFalse(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if mgr.Activate("openInterceptWindow", "") {
		t.Error("幽灵探测项 Activate 应返回 false")
	}
	if len(p.calls) != 0 {
		t.Errorf("未知窗口不应产生平台动作，实际 %v", p.calls)
	}
}

// TestCloseAllCascadeOrder 级联关闭顺序精确断言。出处：Windows 壳主窗 WM_CLOSE
// 放行分支 nativewindow_windows.go:295-323 依次调用 closeSettingsWindowNow →
// closeRewriteWindowNow → closeDetailWindowNow → closeBreakpointWindowsNow
// （bpList+bpExec+bpResp）→ closeGatewayWindowNow → closeMirrorScriptWindowsNow
// （mirror+script+scriptedit+scripttpl+mcp+throttle）→ closeQRWindowNow →
// closeAIWindowNow → closeSSLWindowNow → closeRewriteEditWindowsNow →
// closeBpEditWindowsNow（notes/10-windows-shell.md §5）；与 shellapi.Specs 的
// Bind 顺序不同（详情类在级联中殿后）。
// 级联一律销毁（含隐藏缓存中的窗），与 Windows force-close 语义一致。
func TestCloseAllCascadeOrder(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	// 乱序开齐全部窗口（多实例含两个 rewriteedit id、一个空 id bpedit + 一个
	// 具名 bpedit），并把 settings 提前关进隐藏缓存，验证级联不看状态按序销毁。
	for _, s := range []struct {
		name, id string
	}{
		{"openBreakpointEditWindow", "bp1"},
		{"openRewriteEditWindow", "r2"},
		{"openSSLWindow", ""},
		{"openAIWindow", ""},
		{"openQRWindow", ""},
		{"openHostsWindow", ""},
		{"openThrottleWindow", ""},
		{"openMcpWindow", ""},
		{"openScriptTplWindow", ""},
		{"openScriptEditWindow", ""},
		{"openScriptWindow", ""},
		{"openMirrorWindow", ""},
		{"openGatewayWindow", ""},
		{"openBreakpointRespWindow", ""},
		{"openBreakpointExecWindow", ""},
		{"openBreakpointWindow", ""},
		{"openDetailWindow", ""},
		{"openRewriteWindow", ""},
		{"openRewriteEditWindow", "r1"},
		{"openSettingsWindow", ""},
		{"openBreakpointEditWindow", ""},
	} {
		if !mgr.Open(s.name, s.id) {
			t.Fatalf("Open(%s,%s) 应成功", s.name, s.id)
		}
	}
	mgr.Close("openSettingsWindow", "") // settings 进隐藏缓存
	mgr.CloseAll()

	want := []string{
		"openSettingsWindow/",
		"openRewriteWindow/",
		"openDetailWindow/",
		"openBreakpointWindow/",
		"openBreakpointExecWindow/",
		"openBreakpointRespWindow/",
		"openGatewayWindow/",
		"openMirrorWindow/",
		"openScriptWindow/",
		"openScriptEditWindow/",
		"openScriptTplWindow/",
		"openMcpWindow/",
		"openThrottleWindow/",
		"openHostsWindow/",
		"openQRWindow/",
		"openAIWindow/",
		"openSSLWindow/",
		"openRewriteEditWindow/r1",
		"openRewriteEditWindow/r2",
		"openBreakpointEditWindow/",
		"openBreakpointEditWindow/bp1",
	}
	got := p.targetsOf("destroy")
	if len(got) != len(want) {
		t.Fatalf("destroy 序列长度 = %d，want %d\n got=%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("destroy 序列第 %d 项 = %q，want %q（完整 got=%v）", i, got[i], want[i], got)
		}
	}
	if len(mgr.HiddenOrder()) != 0 {
		t.Errorf("级联后隐藏队列应清空，实际 %v", mgr.HiddenOrder())
	}
	for _, spec := range shellapi.Specs {
		if mgr.IsOpen(spec.Name, "") {
			t.Errorf("级联后 %s 不应仍是活窗", spec.Name)
		}
	}
}

// TestCloseAllOnlyTouchesOpenWindows 级联只销毁已开窗：未开窗不产生平台动作。
func TestCloseAllOnlyTouchesOpenWindows(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	mgr.Open("openSSLWindow", "")
	mgr.Open("openRewriteEditWindow", "r1")
	mgr.CloseAll()
	got := p.targetsOf("destroy")
	if len(got) != 2 || got[0] != "openSSLWindow/" || got[1] != "openRewriteEditWindow/r1" {
		t.Errorf("destroy 序列 = %v，want [openSSLWindow/ openRewriteEditWindow/r1]（按级联序）", got)
	}
	// 幂等：再次 CloseAll 无任何动作。
	mgr.CloseAll()
	if len(p.targetsOf("destroy")) != 2 {
		t.Errorf("重复 CloseAll 应为空操作，destroy 序列 = %v", p.targetsOf("destroy"))
	}
}

// TestFinishCloseTriggersCascade FinishClose（主窗关闭握手完成回调，等价 Windows
// 壳 winFinishClose 放行后的第二次 WM_CLOSE 分支）触发同一级联；同样幂等。
func TestFinishCloseTriggersCascade(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	mgr.Open("openSettingsWindow", "")
	mgr.Open("openRewriteWindow", "")
	mgr.FinishClose()
	got := p.targetsOf("destroy")
	if len(got) != 2 || got[0] != "openSettingsWindow/" || got[1] != "openRewriteWindow/" {
		t.Errorf("FinishClose 后 destroy 序列 = %v，want [openSettingsWindow/ openRewriteWindow/]（级联序）", got)
	}
	mgr.FinishClose()
	if len(p.targetsOf("destroy")) != 2 {
		t.Errorf("重复 FinishClose 应为空操作，destroy 序列 = %v", p.targetsOf("destroy"))
	}
}

// TestRememberSavesUnderGeomKey 几何记忆写侧：适配层观测到窗口几何变化时上报，
// winmgr 按契约 key 落存（单实例原样 key、多实例按 id 折叠、空 id = __new__）。
func TestRememberSavesUnderGeomKey(t *testing.T) {
	gs := &fakeGeom{}
	mgr := newTestManager(&fakePlatform{}, gs, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	mgr.Remember("openSettingsWindow", "", shellgeom.Geom{X: 1, Y: 2, W: 800, H: 600})
	if _, ok := gs.Load("settings-window"); !ok {
		t.Error("单实例几何应存到 settings-window")
	}
	mgr.Remember("openRewriteEditWindow", "r1", shellgeom.Geom{X: 3, Y: 4, W: 820, H: 760})
	if _, ok := gs.Load("rewriteedit-r1"); !ok {
		t.Error("多实例几何应存到 rewriteedit-r1")
	}
	mgr.Remember("openBreakpointEditWindow", "", shellgeom.Geom{X: 5, Y: 6, W: 720, H: 560})
	if _, ok := gs.Load("bpedit-__new__"); !ok {
		t.Error("空 id 多实例几何应折叠存到 bpedit-__new__")
	}
}

// TestRememberRejectsInvalidGeometry 明显损坏的几何（W<400 || H<300，与 Windows
// 壳 loadWinGeom/queryWinGeom 阈值一致）不写入记忆。
func TestRememberRejectsInvalidGeometry(t *testing.T) {
	gs := &fakeGeom{}
	mgr := newTestManager(&fakePlatform{}, gs, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	mgr.Remember("openSettingsWindow", "", shellgeom.Geom{X: 1, Y: 2, W: 0, H: 0})
	if _, ok := gs.Load("settings-window"); ok {
		t.Error("损坏几何不应写入记忆")
	}
}

// TestRememberUnknownNameIgnored 未知窗口名的几何上报静默忽略（不落存）。
func TestRememberUnknownNameIgnored(t *testing.T) {
	gs := &fakeGeom{}
	mgr := newTestManager(&fakePlatform{}, gs, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	mgr.Remember("openInterceptWindow", "", shellgeom.Geom{X: 1, Y: 2, W: 800, H: 600})
	if len(gs.data) != 0 {
		t.Errorf("未知窗口名不应落存，实际 %v", gs.data)
	}
}

// TestOpenDefaultsToOriginWhenMainGeomUnknown 主窗几何未知时默认尺寸落在原点
// （适配层的 MainGeom 应总能给出可用值；此处锁定回退行为本身）。
func TestOpenDefaultsToOriginWhenMainGeomUnknown(t *testing.T) {
	p := &fakePlatform{}
	mgr := New(Config{
		Platform: p,
		Geom:     &fakeGeom{},
		MainGeom: func() (shellgeom.Geom, bool) { return shellgeom.Geom{}, false },
	})

	if !mgr.Open("openQRWindow", "") {
		t.Fatal("Open 应成功")
	}
	want := shellgeom.Geom{X: 0, Y: 0, W: shellapi.DefaultChildCompactW, H: shellapi.DefaultChildCompactH}
	if got := p.actionsOf("show")[0].geom; got != want {
		t.Errorf("主窗几何未知时开窗几何 = %+v，want 原点默认 %+v", got, want)
	}
}

// TestOpenReturnsFalseWhenPlatformShowFails 平台 Show 失败 → Open 返回 false、
// 不登记（无半开状态），与 Windows 壳 bool 返回语义一致。
func TestOpenReturnsFalseWhenPlatformShowFails(t *testing.T) {
	p := &fakePlatform{failShow: true}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if mgr.Open("openSettingsWindow", "") {
		t.Error("平台创建失败时 Open 应返回 false")
	}
	if mgr.IsOpen("openSettingsWindow", "") {
		t.Error("创建失败不应登记活窗")
	}
}

// TestCloseSilentlyIgnoresMissing 关闭未知窗口名或未开窗静默忽略（Windows 壳
// hideChildWindow/forceClose 只对活窗生效）。
func TestCloseSilentlyIgnoresMissing(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	mgr.Close("openSettingsWindow", "")     // 未开窗
	mgr.Close("openInterceptWindow", "")    // 未知窗口名
	mgr.Close("openRewriteEditWindow", "9") // 未开的多实例 id
	if len(p.calls) != 0 {
		t.Errorf("关闭未开窗不应产生平台动作，实际 %v", p.calls)
	}
}

// TestFocusDesyncRecreates 平台层报告已登记窗不存在（Focus 失败）时，按 Windows
// IsWindow 失败语义拆除登记并重建（走全新 create 决策）。
func TestFocusDesyncRecreates(t *testing.T) {
	p := &fakePlatform{focusFail: map[string]bool{"openSettingsWindow/": true}}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openSettingsWindow", "") {
		t.Fatal("首次 Open 应成功")
	}
	if !mgr.Open("openSettingsWindow", "") {
		t.Fatal("去同步后的 Open 应重建成功")
	}
	seq := kindsOf(p.calls)
	if len(seq) != 3 || seq[0] != "show" || seq[1] != "focus" || seq[2] != "show" {
		t.Errorf("动作序列 = %v，want [show focus show]（focus 失败 → 重建）", seq)
	}
	if !mgr.IsOpen("openSettingsWindow", "") {
		t.Error("重建后应重新登记")
	}
}

// orderDiff 返回两个 Ref 序列的最小差异描述（一致返回空串）。
func orderDiff(got, want []Ref) string {
	if len(got) != len(want) {
		return fmt.Sprintf("长度 %d != %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			return fmt.Sprintf("第 %d 项 %v != %v", i, got[i], want[i])
		}
	}
	return ""
}

// TestCloseDestroyOnCloseDestroys 详情类
// 关闭即销毁：Close → 平台 Destroy、拆除登记；重开同 id 是全新窗口（再次
// show，不是 focus）。
func TestCloseDestroyOnCloseDestroys(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openRewriteEditWindow", "r1") {
		t.Fatal("Open(rewriteedit r1) 应成功")
	}
	mgr.Close("openRewriteEditWindow", "r1")
	if got := len(p.actionsOf("destroy")); got != 1 {
		t.Fatalf("destroy 动作次数 = %d，want 1（详情类关闭即销毁）", got)
	}
	if got := len(p.actionsOf("hide")); got != 0 {
		t.Errorf("hide 动作次数 = %d，want 0（详情类不进隐藏缓存）", got)
	}
	if mgr.IsOpen("openRewriteEditWindow", "r1") {
		t.Error("销毁后 IsOpen 应为 false")
	}
	// 重开同 id：全新状态（重新加载页面），走 show 而非 focus。
	if !mgr.Open("openRewriteEditWindow", "r1") {
		t.Fatal("重开 rewriteedit r1 应成功")
	}
	if got := len(p.actionsOf("show")); got != 2 {
		t.Errorf("重开后 show 动作次数 = %d，want 2（重开即全新窗口）", got)
	}
	if got := len(p.actionsOf("focus")); got != 0 {
		t.Errorf("重开后 focus 动作次数 = %d，want 0", got)
	}
}

// TestClosePolicyClassificationOverAllSpecs 表驱动锁定全部 18 类窗口的关闭
// 策略分类：DestroyOnClose 类（恰为 rewriteedit/bpedit，与 shellapi.Specs 一致、
// 与 Windows 定板一致）Close 走 Destroy；其余 16 类 Close 走 Hide。
func TestClosePolicyClassificationOverAllSpecs(t *testing.T) {
	for _, spec := range shellapi.Specs {
		p := &fakePlatform{}
		mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})
		if !mgr.Open(spec.Name, "") {
			t.Fatalf("%s Open 应成功", spec.Name)
		}
		mgr.Close(spec.Name, "")
		wantDestroy, wantHide := 0, 0
		if spec.DestroyOnClose {
			wantDestroy = 1
		} else {
			wantHide = 1
		}
		if got := len(p.actionsOf("destroy")); got != wantDestroy {
			t.Errorf("%s Close 后 destroy 动作次数 = %d，want %d", spec.Name, got, wantDestroy)
		}
		if got := len(p.actionsOf("hide")); got != wantHide {
			t.Errorf("%s Close 后 hide 动作次数 = %d，want %d", spec.Name, got, wantHide)
		}
	}
}

// TestOpenWithMemoryUsesSavedGeometry 开窗决策：有几何记忆且不小于新默认值时原样使用
// （含位置保留，不做居中改写）。
func TestOpenWithMemoryUsesSavedGeometry(t *testing.T) {
	p := &fakePlatform{}
	gs := &fakeGeom{data: map[string]shellgeom.Geom{
		"settings-window": {X: 11, Y: 22, W: 1280, H: 820},
	}}
	mgr := newTestManager(p, gs, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openSettingsWindow", "") {
		t.Fatal("Open(openSettingsWindow) 应成功")
	}
	shows := p.actionsOf("show")
	if len(shows) != 1 {
		t.Fatalf("应恰好一次 show 动作，实际 %d 次", len(shows))
	}
	want := shellgeom.Geom{X: 11, Y: 22, W: 1280, H: 820}
	if shows[0].geom != want {
		t.Errorf("有记忆开窗几何 = %+v，want 记忆值 %+v", shows[0].geom, want)
	}
}

// TestOpenWithMemoryBetweenMinAndDefaultPreservesSaved 用户把子窗缩到「最小与默认之间」
// 并关闭后，重开原样保留该尺寸（不强行抬回默认尺寸，不触发无意义回写）。
func TestOpenWithMemoryBetweenMinAndDefaultPreservesSaved(t *testing.T) {
	p := &fakePlatform{}
	gs := &fakeGeom{data: map[string]shellgeom.Geom{
		"settings-window": {X: 11, Y: 22, W: 900, H: 600},
		"qr-window":       {X: 30, Y: 40, W: 520, H: 460},
	}}
	mgr := newTestManager(p, gs, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openSettingsWindow", "") || !mgr.Open("openQRWindow", "") {
		t.Fatal("Open 应成功")
	}
	shows := p.actionsOf("show")
	if len(shows) != 2 {
		t.Fatalf("应有 2 次 show 动作，实际 %d 次", len(shows))
	}
	if shows[0].geom != (shellgeom.Geom{X: 11, Y: 22, W: 900, H: 600}) {
		t.Errorf("settings 区间尺寸应原样保留，got %+v", shows[0].geom)
	}
	if shows[1].geom != (shellgeom.Geom{X: 30, Y: 40, W: 520, H: 460}) {
		t.Errorf("qr 区间尺寸应原样保留，got %+v", shows[1].geom)
	}
}

// TestOpenWithSmallMemoryLiftsToMinAndPersists 旧几何记忆宽或高小于最小尺寸（MinW×MinH）时，
// 保底抬升至最小尺寸（保留更大边、坐标与 Maximized 标记）并回写记忆存储。
func TestOpenWithSmallMemoryLiftsToMinAndPersists(t *testing.T) {
	p := &fakePlatform{}
	gs := &fakeGeom{data: map[string]shellgeom.Geom{
		"settings-window": {X: 11, Y: 22, W: 500, H: 400},
		"qr-window":       {X: 30, Y: 40, W: 410, H: 420},
		"ssl-window":      {X: 5, Y: 6, W: 600, H: 450, Maximized: true},
	}}
	mgr := newTestManager(p, gs, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openSettingsWindow", "") {
		t.Fatal("Open(openSettingsWindow) 应成功")
	}
	if !mgr.Open("openQRWindow", "") {
		t.Fatal("Open(openQRWindow) 应成功")
	}
	if !mgr.Open("openSSLWindow", "") {
		t.Fatal("Open(openSSLWindow) 应成功")
	}

	shows := p.actionsOf("show")
	if len(shows) != 3 {
		t.Fatalf("应有 3 次 show 动作，实际 %d 次", len(shows))
	}
	wantSettings := shellgeom.Geom{X: 11, Y: 22, W: shellapi.MinChildStandardW, H: shellapi.MinChildStandardH}
	if shows[0].geom != wantSettings {
		t.Errorf("settings 抬升几何 = %+v，want %+v", shows[0].geom, wantSettings)
	}
	if saved, _ := gs.Load("settings-window"); saved != wantSettings {
		t.Errorf("settings 回写记忆 = %+v，want %+v", saved, wantSettings)
	}

	wantQR := shellgeom.Geom{X: 30, Y: 40, W: shellapi.MinChildCompactW, H: 420}
	if shows[1].geom != wantQR {
		t.Errorf("qr 单边抬升几何 = %+v，want %+v", shows[1].geom, wantQR)
	}
	if saved, _ := gs.Load("qr-window"); saved != wantQR {
		t.Errorf("qr 回写记忆 = %+v，want %+v", saved, wantQR)
	}

	wantSSL := shellgeom.Geom{X: 5, Y: 6, W: shellapi.MinChildStandardW, H: shellapi.MinChildStandardH, Maximized: true}
	if shows[2].geom != wantSSL {
		t.Errorf("ssl 抬升且保留 Maximized = %+v，want %+v", shows[2].geom, wantSSL)
	}
	if saved, _ := gs.Load("ssl-window"); saved != wantSSL {
		t.Errorf("ssl 回写记忆 = %+v，want %+v", saved, wantSSL)
	}
}

// TestOpenWithWorkAreaHealsOffscreenAndCapsSmallScreen 提供工作区时，出屏记忆自愈为主屏居中，
// 小屏默认尺寸按工作区 90% 封顶。
func TestOpenWithWorkAreaHealsOffscreenAndCapsSmallScreen(t *testing.T) {
	p := &fakePlatform{}
	work := shellgeom.WorkArea{Left: 0, Top: 25, Right: 1280, Bottom: 720} // 1280x695
	gs := &fakeGeom{data: map[string]shellgeom.Geom{
		"settings-window": {X: 3000, Y: 100, W: 900, H: 600}, // 已拔副屏出屏
	}}
	mgr := New(Config{
		Platform: p,
		Geom:     gs,
		MainGeom: func() (shellgeom.Geom, bool) { return shellgeom.Geom{X: 60, Y: 40, W: 1152, H: 625}, true },
		WorkArea: func(int32, int32, bool) (shellgeom.WorkArea, bool) { return work, true },
	})
	if !mgr.Open("openSettingsWindow", "") {
		t.Fatal("Open 应成功")
	}
	got := p.actionsOf("show")[0].geom
	// 1280x695 的 90% 上限为 1152x625：1160x760 封顶到 1152x625。
	if got.W != 1152 || got.H != 625 {
		t.Fatalf("小屏自愈尺寸 = %dx%d，want 1152x625", got.W, got.H)
	}
	if got.X < work.Left || got.Y < work.Top || got.X+got.W > work.Right || got.Y+got.H > work.Bottom {
		t.Fatalf("自愈坐标越出工作区: got=%+v work=%+v", got, work)
	}
	if saved, _ := gs.Load("settings-window"); saved != got {
		t.Errorf("出屏自愈应回写记忆: saved=%+v want=%+v", saved, got)
	}
}

// TestOpenWithMaximizedMemoryPassesThrough 记忆里带 Maximized=true 时原样透传
// 给平台层（winmgr 不消化该标记，最大化动作归适配层）。
func TestOpenWithMaximizedMemoryPassesThrough(t *testing.T) {
	p := &fakePlatform{}
	gs := &fakeGeom{data: map[string]shellgeom.Geom{
		"ssl-window": {X: 5, Y: 6, W: 1200, H: 800, Maximized: true},
	}}
	mgr := newTestManager(p, gs, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openSSLWindow", "") {
		t.Fatal("Open(openSSLWindow) 应成功")
	}
	shows := p.actionsOf("show")
	if len(shows) != 1 {
		t.Fatalf("应恰好一次 show 动作，实际 %d 次", len(shows))
	}
	want := shellgeom.Geom{X: 5, Y: 6, W: 1200, H: 800, Maximized: true}
	if shows[0].geom != want {
		t.Errorf("Maximized 记忆 = %+v，want 原样透传 %+v", shows[0].geom, want)
	}
}

// TestOpenExistingWindowFocusesInsteadOfReshow 已开窗再 Open → 置前聚焦
// （Windows childWin.open :81-95 语义），不重复创建。
func TestOpenExistingWindowFocusesInsteadOfReshow(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openSettingsWindow", "") || !mgr.Open("openSettingsWindow", "") {
		t.Fatal("两次 Open 都应成功")
	}
	if got := len(p.actionsOf("show")); got != 1 {
		t.Errorf("show 动作次数 = %d，want 1（已开窗只置前不重建）", got)
	}
	if got := len(p.actionsOf("focus")); got != 1 {
		t.Errorf("focus 动作次数 = %d，want 1", got)
	}
	if !mgr.IsOpen("openSettingsWindow", "") {
		t.Error("窗口应保持登记")
	}
}

// TestOpenSingleInstanceIgnoresID 单实例窗口忽略 id 参数（Windows 单例 Bind 无
// id 概念）：带任意 id 的 Open 命中同一个窗，不产生第二个实例。
func TestOpenSingleInstanceIgnoresID(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if !mgr.Open("openDetailWindow", "") || !mgr.Open("openDetailWindow", "junk-id") {
		t.Fatal("两次 Open 都应成功")
	}
	if got := len(p.actionsOf("show")); got != 1 {
		t.Errorf("show 动作次数 = %d，want 1（单实例 id 应被归一）", got)
	}
	if got := len(p.actionsOf("focus")); got != 1 {
		t.Errorf("focus 动作次数 = %d，want 1（第二次 Open 应命中同一窗并置前）", got)
	}
}

// TestOpenUnknownNameReturnsFalse 开未知窗口名返回 false（Windows 壳 bool 返回值
// 语义：不支持/不认识 → 前端走回退），且不产生任何平台动作。
func TestOpenUnknownNameReturnsFalse(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 0, Y: 0, W: 1440, H: 900})

	if mgr.Open("openInterceptWindow", "") {
		t.Error("幽灵探测项 openInterceptWindow 不在 Specs 表，Open 应返回 false")
	}
	if len(p.calls) != 0 {
		t.Errorf("未知窗口不应产生平台动作，实际 %v", p.calls)
	}
}

// TestOpenWithoutMemoryDefaultsCenteredOnMainWindow 开窗决策：无几何记忆时按
// Spec 默认尺寸居中于主窗（shellapi.Spec 注释契约、工单 #7 AC 第 1 条）。
// 期望值独立手算：X = 100+(1440-1160)/2 = 240，Y = 50+(900-760)/2 = 120。
func TestOpenWithoutMemoryDefaultsCenteredOnMainWindow(t *testing.T) {
	p := &fakePlatform{}
	mgr := newTestManager(p, &fakeGeom{}, shellgeom.Geom{X: 100, Y: 50, W: 1440, H: 900})

	if !mgr.Open("openSettingsWindow", "") {
		t.Fatal("Open(openSettingsWindow) 应成功")
	}
	shows := p.actionsOf("show")
	if len(shows) != 1 {
		t.Fatalf("应恰好一次 show 动作，实际 %d 次", len(shows))
	}
	c := shows[0]
	want := shellgeom.Geom{X: 240, Y: 120, W: 1160, H: 760}
	if c.geom != want {
		t.Errorf("无记忆开窗几何 = %+v，want 居中于主窗的 %+v", c.geom, want)
	}
	if c.path != "/settings" {
		t.Errorf("show 路由 = %q，want /settings", c.path)
	}
	if c.id != "" {
		t.Errorf("单实例窗口 show id = %q，want 空", c.id)
	}
	if !mgr.IsOpen("openSettingsWindow", "") {
		t.Error("开窗后 IsOpen 应为 true")
	}
}

func TestCloseAllCoversAllSpecs(t *testing.T) {
	plat := &fakePlatform{}
	m := New(Config{Platform: plat, Geom: &fakeGeom{}})
	for _, s := range shellapi.Specs {
		id := ""
		if s.MultiInstance {
			id = "inst-1"
		}
		if !m.Open(s.Name, id) {
			t.Fatalf("Open(%s) failed", s.Name)
		}
	}
	m.CloseAll()
	for _, s := range shellapi.Specs {
		id := ""
		if s.MultiInstance {
			id = "inst-1"
		}
		if m.IsOpen(s.Name, id) {
			t.Errorf("window %s/%s still open after CloseAll", s.Name, id)
		}
	}
	destroyed := plat.actionsOf("destroy")
	if len(destroyed) != len(shellapi.Specs) {
		t.Fatalf("destroyed count = %d, want %d", len(destroyed), len(shellapi.Specs))
	}
}
