// Package winmgr 是 mac 壳的窗口管理策略核心（mac-parity 工单 #7）：承载全部
// 窗口管理「决策」的纯 Go 包——开窗决策（先查几何记忆→无记忆默认尺寸居中于
// 主窗）、多实例按 id 隔离、关闭策略（普通子窗隐藏 + LRU 回收；rewriteedit /
// bpedit 详情类关闭即销毁，与 Windows 定板一致）、activate 置前
// （含断点执行器拉起的 create-if-missing 语义）、主窗退出级联关闭。
//
// 本包**不 import Wails**（硬约束，AC 明确要求，purity_test.go 有 import 约束
// 断言）：平台动作（真正创建/显示/隐藏/销毁 Wails 窗口）经 Platform 接口由
// 工单 #8 的薄适配层实现；几何存取经 GeomStore 接口，默认实现即 internal/
// shellgeom 的文件落盘（darwin 落 ~/Library/Application Support/qing/）。
// 窗口契约（18 类窗口的 path / 几何 key / 默认尺寸 / 多实例 / 关闭即销毁
// 分类）单一定义源为 internal/shellapi 的 Specs 表，本包是 shellapi.Ops 的
// 策略决策层实现，可直接注册进 uisrv（工单 #6/#8）。
package winmgr

import (
	"sort"
	"sync"

	"qing/core/internal/shellapi"
	"qing/core/internal/shellgeom"
)

// Platform 是 winmgr 的平台动作 seam：winmgr 只决定「要不要开新窗 / 置前 /
// 隐藏 / 销毁、几何从哪来」，本接口的方法对应 Windows 壳的既有平台动作，
// 由工单 #8 的 Wails 适配层实现。接口内**不含任何 Wails 类型**。
//
// 实现约定：不得在本接口方法内同步回调 Manager（Wails 窗口事件回调须异步
// 派发），否则会与 Manager 内部锁形成死锁。
type Platform interface {
	// Show 创建并显示一个此前不存在的新窗口（对应 Windows 壳 childWin.create）。
	// req 携带决策产物：窗口身份（name/id）、要加载的前端路由 path（含多实例
	// ?id= query）、开窗几何 geom。返回 false 表示创建失败（winmgr 不登记该窗、
	// Open 返回 false，前端按「壳不支持」走回退）。
	Show(req ShowRequest) bool
	// Hide 隐藏已存在窗口（对应 Windows 壳 hideChildWindow 的 SW_HIDE 段）。
	Hide(name, id string)
	// Destroy 销毁窗口（对应 Windows 壳 forceCloseChildWindow：注销 → Destroy
	// → 清 overlay；该顺序在 Windows 侧是承重的，适配层须保持）。
	Destroy(name, id string)
	// Focus 把已存在窗口置前聚焦；隐藏窗先恢复显示（对应 Windows 壳
	// focusChildWindow 的 SW_SHOW/SW_RESTORE + bringToTop）。返回 false 表示
	// 平台层已无此窗（winmgr 按 Windows IsWindow 失败语义拆除登记并重建）。
	Focus(name, id string) bool
}

// ShowRequest 是 Platform.Show 的决策产物载荷：创建新窗口所需的全部信息。
type ShowRequest struct {
	// Name 是 Spec.Name（Windows Bind 名，如 openSettingsWindow）。
	Name string
	// ID 是多实例实例 id（单实例窗口恒为空）。
	ID string
	// Path 是要加载的前端路由（shellapi.Spec.PathFor 产物，如 /rewriteedit?id=r1）。
	Path string
	// Geom 是开窗几何（决策产物：几何记忆，或默认尺寸居中于主窗）。
	Geom shellgeom.Geom
}

// GeomStore 是几何记忆的存取 seam（默认实现走 shellgeom 文件落盘，测试注入
// 内存替身）。key 约定由 shellapi.Spec.GeomKeyFor 给出，两端一致。
type GeomStore interface {
	Load(key string) (shellgeom.Geom, bool)
	Save(key string, g shellgeom.Geom)
}

// fileGeomStore 是 GeomStore 的默认实现：直接走 shellgeom 包级函数。
type fileGeomStore struct{}

func (fileGeomStore) Load(key string) (shellgeom.Geom, bool) { return shellgeom.Load(key) }

func (fileGeomStore) Save(key string, g shellgeom.Geom) { shellgeom.Save(key, g) }

// Config 是 Manager 的依赖注入面。零值 Config 不可用（Platform 必填）。
type Config struct {
	// Platform 必填：平台动作实现（工单 #8 适配层）。
	Platform Platform
	// Geom 几何存取实现；nil 时用 shellgeom 文件落盘。
	Geom GeomStore
	// MainGeom 主窗几何提供者，是无记忆开窗「居中于主窗」的计算基准；
	// nil 或返回 false 时视为主窗几何未知（新窗落在原点，见 defaultGeom）。
	MainGeom func() (shellgeom.Geom, bool)
	// WorkArea 显示器可用工作区提供者（逻辑点坐标）：pointValid=true 时返回包含
	// (x,y) 的显示器工作区（不在任何屏幕内则回退主屏工作区）；pointValid=false 时
	// 返回主窗所在屏（或主屏）工作区。nil 或返回 false 时退化为无工作区边界约束。
	WorkArea func(x, y int32, pointValid bool) (shellgeom.WorkArea, bool)
	// HiddenLimit 是隐藏 LRU 缓存容量，与 Windows 壳 childHiddenLimit 同义
	// 。
	// 0 或负值取默认 1。
	HiddenLimit int
}

// Manager 是窗口管理策略核心，实现 shellapi.Ops（工单 #8 注册进 uisrv）。
type Manager struct {
	mu          sync.Mutex
	platform    Platform
	geom        GeomStore
	mainGeom    func() (shellgeom.Geom, bool)
	workArea    func(x, y int32, pointValid bool) (shellgeom.WorkArea, bool)
	hiddenLimit int
	// windows 是活窗登记表：多实例窗口按 id 隔离（key.ID 即实例 id），
	// 单实例窗口 key.ID 恒为空。
	windows map[winKey]*windowState
	// lru 是隐藏窗 LRU 队列：队首最旧（下一个被淘汰销毁），队尾最近隐藏，
	// 与 Windows 壳 hiddenChildren 语义一致。
	lru []winKey
}

// winKey 是活窗登记的复合键。多实例（rewriteedit/bpedit）按 id 隔离，
// 与 Windows 壳 rewriteEditWins/bpEditWins map[string]*childWin 一致。
type winKey struct {
	name string
	id   string
}

// windowState 是一个活窗的策略状态。
type windowState struct {
	hidden bool // 已隐藏进 LRU 缓存
}

// New 构造策略核心。Platform 为 nil 视为编程错误，直接 panic。
func New(cfg Config) *Manager {
	if cfg.Platform == nil {
		panic("winmgr.New: Platform 为 nil（须由壳适配层提供平台动作实现）")
	}
	geom := cfg.Geom
	if geom == nil {
		geom = fileGeomStore{}
	}
	limit := cfg.HiddenLimit
	if limit <= 0 {
		limit = 1 // 与 Windows 壳 childHiddenLimit = 1 一致
	}
	mainGeom := cfg.MainGeom
	if mainGeom == nil {
		mainGeom = func() (shellgeom.Geom, bool) { return shellgeom.Geom{}, false }
	}
	workArea := cfg.WorkArea
	if workArea == nil {
		workArea = func(int32, int32, bool) (shellgeom.WorkArea, bool) { return shellgeom.WorkArea{}, false }
	}
	return &Manager{
		platform:    cfg.Platform,
		geom:        geom,
		mainGeom:    mainGeom,
		workArea:    workArea,
		hiddenLimit: limit,
		windows:     map[winKey]*windowState{},
	}
}

// normID 归一窗口实例 id：单实例窗口忽略 id（Windows 壳单例 Bind 无 id 概念），
// 多实例窗口原样保留（空 id 即「新建意图」，GeomKeyFor/PathFor 内部折叠为
// __new__，与 Windows 壳 rewriteeditwindow_windows.go:63 逐字一致）。
func normID(spec shellapi.Spec, id string) string {
	if !spec.MultiInstance {
		return ""
	}
	return id
}

// Open 打开 Spec 名为 name 的窗口（id 仅多实例窗口有意义）：已存在则置前聚焦
// （Windows childWin.open 语义），不存在才创建并登记。返回 false 表示未知
// 窗口名或平台创建失败。
func (m *Manager) Open(name, id string) bool {
	spec, ok := shellapi.ByName(name)
	if !ok {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := winKey{name: name, id: normID(spec, id)}
	if _, alive := m.windows[key]; alive {
		return m.focusLocked(key, spec)
	}
	return m.createLocked(spec, key)
}

// createLocked 是「新建并登记」决策：先查几何记忆，无记忆则按 Spec 默认尺寸
// （受目标屏工作区 90% 封顶与最小尺寸保底）居中于主窗；有记忆时按目标屏工作区
// 执行出屏/超屏自愈与最小尺寸（MinW×MinH）保底抬升，介于最小与默认之间的用户
// 自定义尺寸原样保留；平台 Show 成功才登记（失败不产生半开状态）。
func (m *Manager) createLocked(spec shellapi.Spec, key winKey) bool {
	minW, minH := spec.MinSize()
	geomKey := spec.GeomKeyFor(key.id)
	mainWork, _ := m.workArea(0, 0, false)

	var g shellgeom.Geom
	saved, ok := m.geom.Load(geomKey)
	if !ok || !saved.Valid() {
		g = m.defaultGeomLocked(spec, mainWork)
	} else {
		savedWork, hasSavedWork := m.workArea(saved.X, saved.Y, true)
		if !hasSavedWork {
			savedWork = mainWork
		}
		resolved, usedSaved, persist := shellgeom.ResolveWindowGeom(
			saved, true, spec.DefaultW, spec.DefaultH, minW, minH, 96, savedWork,
		)
		if !usedSaved {
			g = m.defaultGeomLocked(spec, mainWork)
			m.geom.Save(geomKey, g)
		} else {
			g = resolved
			if persist {
				m.geom.Save(geomKey, g)
			}
		}
	}
	req := ShowRequest{Name: spec.Name, ID: key.id, Path: spec.PathFor(key.id), Geom: g}
	if !m.platform.Show(req) {
		return false
	}
	m.windows[key] = &windowState{}
	return true
}

// defaultGeomLocked 计算无记忆时的默认开窗几何：按工作区 90% 封顶与最小尺寸保底
// 计算目标尺寸，优先居中于主窗（并夹回工作区），主窗几何未知时居中于工作区或落原点。
func (m *Manager) defaultGeomLocked(spec shellapi.Spec, work shellgeom.WorkArea) shellgeom.Geom {
	minW, minH := spec.MinSize()
	targetW, targetH := shellgeom.TargetWindowSize(spec.DefaultW, spec.DefaultH, minW, minH, 96, work)
	g := shellgeom.Geom{W: targetW, H: targetH}
	main, ok := m.mainGeom()
	if ok && main.W > 0 && main.H > 0 {
		g.X = main.X + (main.W-g.W)/2
		g.Y = main.Y + (main.H-g.H)/2
		if work.Valid() {
			g.X, g.Y = shellgeom.ClampPositionToWorkArea(g.X, g.Y, g.W, g.H, work)
		}
		return g
	}
	if work.Valid() {
		g.X, g.Y = shellgeom.CenterInWorkArea(g.W, g.H, work)
	}
	return g
}

// focusLocked 是「已登记窗 → 置前」决策。平台层已无此窗（去同步）时按
// Windows IsWindow 失败语义拆除登记并走全新创建。
func (m *Manager) focusLocked(key winKey, spec shellapi.Spec) bool {
	if m.platform.Focus(key.name, key.id) {
		m.unhideLocked(key)
		return true
	}
	delete(m.windows, key)
	return m.createLocked(spec, key)
}

// unhideLocked 把窗口从隐藏 LRU 摘除（若有）。
func (m *Manager) unhideLocked(key winKey) {
	for i, k := range m.lru {
		if k == key {
			m.lru = append(m.lru[:i], m.lru[i+1:]...)
			break
		}
	}
	if st := m.windows[key]; st != nil {
		st.hidden = false
	}
}

// Activate 把窗口置前；不存在时顺带创建（Windows activateBreakpointExec /
// activateBreakpointResp Bind 的复合语义——置前失败就开窗，main.go:416/426，
// 断点是阻断式功能，不主动顶出来用户不知道有请求卡着）。行为与 Open 一致
// （Open 本身就是「已存在→置前，否则创建」），保留独立方法是为了让 JS 桥的
// 置前别名（activateBreakpointExec/Resp）经 shellapi 的 activate 端点有明确
// 落点。返回值语义同 Open。
func (m *Manager) Activate(name, id string) bool {
	return m.Open(name, id)
}

// Close 按 Spec 的关闭策略关闭窗口（id 仅多实例窗口有意义）：详情类
// 直接销毁并拆除登记；
// 普通类隐藏进 LRU 缓存（队尾 = 最近隐藏）。未知窗口名或未开窗静默忽略。
func (m *Manager) Close(name, id string) {
	spec, ok := shellapi.ByName(name)
	if !ok {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := winKey{name: name, id: normID(spec, id)}
	st, alive := m.windows[key]
	if !alive {
		return // 未开窗静默忽略（Windows hideChildWindow 只对活窗生效）
	}
	if spec.DestroyOnClose {
		m.platform.Destroy(key.name, key.id)
		delete(m.windows, key)
		return
	}
	if st.hidden {
		return // 已在缓存中，重复 Close 无动作
	}
	m.platform.Hide(key.name, key.id)
	st.hidden = true
	m.lru = append(m.lru, key)
	// 超容量淘汰队首（最早隐藏者）：Windows hideChildWindow :707-753 的
	// hiddenChildren LRU 语义，超出 childHiddenLimit 即 forceCloseChildWindow。
	if len(m.lru) > m.hiddenLimit {
		evict := m.lru[0]
		m.lru = m.lru[1:]
		m.platform.Destroy(evict.name, evict.id)
		delete(m.windows, evict)
	}
}

// 编译期锁定：winmgr 是 shellapi.Ops 的实现（工单 #8 直接注册进 uisrv）。
var _ shellapi.Ops = (*Manager)(nil)

// cascadeOrder 是主窗退出级联的关闭顺序，出处为 Windows 壳主窗 WM_CLOSE 放行
// 分支 nativewindow_windows.go:295-323 的 closeXxxWindowNow 调用序
// （notes/10-windows-shell.md §5 记录）：settings → rewrite → detail →
// breakpoint → bpexec → bpresp → gateway → mirror → script → scriptedit →
// scripttpl → mcpwin → throttlewin → qr → ai → ssl → rewriteedit → bpedit。
// 注意与 shellapi.Specs 的 Bind 顺序不同：详情类（rewriteedit/bpedit）在级联
// 中殿后。多实例窗口销毁顺序 Windows 侧本为 map 遍历（不确定序），本包取
// 实例 id 升序以保证确定性。
var cascadeOrder = []string{
	"openSettingsWindow",
	"openRewriteWindow",
	"openDynamicAssistWindow",
	"openModifyAssistWindow",
	"openDetailWindow",
	"openBreakpointWindow",
	"openBreakpointExecWindow",
	"openBreakpointRespWindow",
	"openGatewayWindow",
	"openMirrorWindow",
	"openScriptWindow",
	"openScriptEditWindow",
	"openScriptTplWindow",
	"openMcpWindow",
	"openThrottleWindow",
	"openHostsWindow",
	"openQRWindow",
	"openAIWindow",
	"openSSLWindow",
	"openTerminalWindow",
	"openCodecWindow",
	"openDevToolsWindow",
	"openIPQueryWindow",
	"openCurlOptWindow",
	"openReverseProxyWindow",
	"openUpstreamWindow",
	"openShortcutsWindow",
	"openRewriteEditWindow",
	"openBreakpointEditWindow",
}

// Remember 上报一个窗口的最新观测几何到几何记忆（工单 #8 适配层在窗口移动/
// 缩放时周期性调用，对应 Windows 壳 trackChildGeom 的落盘节奏）。key 按
// shellapi.Spec.GeomKeyFor 契约推导（多实例含 id 折叠）；明显损坏的几何
// （Valid=false，阈值与 Windows 壳 loadWinGeom 一致）与未知窗口名静默忽略。
func (m *Manager) Remember(name, id string, g shellgeom.Geom) {
	spec, ok := shellapi.ByName(name)
	if !ok || !g.Valid() {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.geom.Save(spec.GeomKeyFor(normID(spec, id)), g)
}

// Ref 标识一个窗口实例（Name=Spec.Name，ID=多实例实例 id；单实例 ID 为空）。
type Ref struct {
	Name string
	ID   string
}

// IsOpen 报告窗口当前是否为活窗（可见或隐藏进缓存都算，工单 #8 / 测试用）。
func (m *Manager) IsOpen(name, id string) bool {
	_, ok := m.lookup(name, id)
	return ok
}

// CloseAll 级联关闭全部活窗（含隐藏缓存中的窗），顺序与 Windows 壳主窗
// WM_CLOSE 放行分支一致（见 cascadeOrder 出处注释）。级联一律销毁——与
// Windows force-close 语义一致（退出时缓存没有意义）。无活窗时为空操作（幂等）。
func (m *Manager) CloseAll() {
	m.mu.Lock()
	// 先按级联序收集待销毁目标（多实例 id 升序，确定性），再逐个执行平台动作。
	var targets []winKey
	for _, name := range cascadeOrder {
		ids := make([]string, 0, 2)
		for key := range m.windows {
			if key.name == name {
				ids = append(ids, key.id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			targets = append(targets, winKey{name: name, id: id})
		}
	}
	for _, key := range targets {
		m.platform.Destroy(key.name, key.id)
		delete(m.windows, key)
	}
	// 兜底销毁任何未列入 cascadeOrder 的残余活窗，保证退出时无泄漏窗口。
	if len(m.windows) > 0 {
		var rest []winKey
		for key := range m.windows {
			rest = append(rest, key)
		}
		sort.Slice(rest, func(i, j int) bool {
			if rest[i].name != rest[j].name {
				return rest[i].name < rest[j].name
			}
			return rest[i].id < rest[j].id
		})
		for _, key := range rest {
			m.platform.Destroy(key.name, key.id)
			delete(m.windows, key)
		}
	}
	m.lru = nil
	m.mu.Unlock()
}

// FinishClose 是主窗关闭握手完成回调（shellapi.Ops；前端历史库落盘完成后由
// 退出链调用，工单 #12 消费）。对应 Windows 壳 winFinishClose 放行后的第二次
// WM_CLOSE 分支：触发全部子窗的级联 force-close（nativewindow_windows.go:
// 295-323），此后退出链自行销毁主窗并 Shutdown。幂等。
func (m *Manager) FinishClose() {
	m.CloseAll()
}

// IsHidden 报告窗口当前是否处于隐藏 LRU 缓存中（工单 #8 / 测试用）。
func (m *Manager) IsHidden(name, id string) bool {
	spec, ok := shellapi.ByName(name)
	if !ok {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.windows[winKey{name: name, id: normID(spec, id)}]
	return ok && st.hidden
}

// HiddenOrder 返回隐藏 LRU 队列的快照：队首最旧（下一个被淘汰销毁）、
// 队尾最近隐藏，与 Windows 壳 hiddenChildren 语义一致（工单 #8 / 测试用）。
func (m *Manager) HiddenOrder() []Ref {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Ref, 0, len(m.lru))
	for _, k := range m.lru {
		out = append(out, Ref{Name: k.name, ID: k.id})
	}
	return out
}

// lookup 归一 name/id 后查活窗登记表（未知窗口名返回 ok=false）。
func (m *Manager) lookup(name, id string) (*windowState, bool) {
	spec, ok := shellapi.ByName(name)
	if !ok {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.windows[winKey{name: name, id: normID(spec, id)}]
	return st, ok
}
