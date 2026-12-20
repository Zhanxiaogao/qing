// Package shellapi 是 Windows 壳与 mac 壳共同遵循的「壳能力契约」单一定义源
// （mac-parity 工单 #5）。
//
// 三块内容：
//
// - WindowSpec 表（Specs）：18 类窗口（以 Windows 壳 cmd/desktop/main.go:322-411
// 的实际 Bind 集为准），每项含前端路由 path、几何记忆 key（shellgeom 约定的
// 同名 key）、默认宽高、多实例策略。前端探测但 Windows 从未 Bind 的
// openInterceptWindow 是幽灵项，**刻意不在表中**（注入会让右键菜单多出菜单项）。
// - Ops 接口：开窗 / 关窗 / 置前 / 退出握手回调的统一操作面，语义逐条对齐
// Windows 壳既有行为；由 mac 侧 winmgr（工单 #7）实现、壳层（工单 #8）注册，
// 经 uisrv 的 /api/shell/window/* 端点（工单 #6）暴露给 JS 桥。
// - JS 桥源码（BridgeJS / RenderBridge）：注入每个窗口的固定脚本，把与
// Windows Bind 同名的 window.* 函数实现为 /api/shell/window/* 的薄封装。
//
// Windows 壳**不** import 本包（零变化原则）；本包只约束 mac 侧与文档生成
// （能力矩阵直接读 Specs）。
//
// 本包纯 Go、无平台后缀、无条件编译，三端均可编译；几何 key / 落盘目录约定
// 直接沿用 internal/shellgeom。
package shellapi

import (
	"net/url"
	"strings"

	"qing/core/internal/i18n"
)

// Spec 描述一类窗口的完整契约。
type Spec struct {
	// Name 是 Windows 壳的 Bind 名（如 openSettingsWindow），两壳统一以此命名窗口。
	Name string
	// Path 是前端路由（如 /settings）。多实例窗口为不带 query 的基路径，
	// 实际路由用 PathFor(id) 构造。
	Path string
	// GeomKey 是几何记忆 key（shellgeom.FilePath 的入参）。多实例窗口含
	// "<id>" 占位符，实际 key 用 GeomKeyFor(id) 构造。
	GeomKey string
	// DefaultW / DefaultH 是默认宽高（逐字取自 Windows 壳各 create/open 调用处的
	// 常量；无几何记忆时按此尺寸居中于主窗开窗）。
	DefaultW int32
	DefaultH int32
	// Title 是窗口标题（系统标题栏 / 窗口菜单 / Mission Control 显示用），
	// 取 Windows 壳 SetTitle 的字面量；空串 = 壳用默认标题 "qing"。
	// Windows 壳的详情窗在规则/断点名非空时拼「编辑：<名>」动态标题，但该名走
	// Bind 第二参数、JS 桥刻意不转发（bridge.go 定板：如需对齐由壳侧另行处理），
	// mac 侧先用 Windows 的空名回退标题；动态标题待桥转发第二参数后再补。
	Title string
	// TitleKey 是对应 shell.title.* 的 i18n 常量，供壳层按生效语言渲染子窗标题。
	TitleKey string
	// MultiInstance 表示按 id 多实例开窗（rewriteedit / bpedit 两类），
	// 其余窗口都是单实例（已存在则置前）。
	MultiInstance bool
	// DestroyOnClose 表示关闭即销毁、下次重开重新加载页面；
	// 其余窗口关闭走隐藏 LRU 缓存。
	DestroyOnClose bool
}

// idPlaceholder 是多实例 GeomKey 里的实例 id 占位符。
const idPlaceholder = "<id>"

// newIntentKey 是多实例窗口「新建意图」（空 id）折叠进几何 key 的既有约定值：
// 新建意图窗同一时刻只开一个，几何也按这一个 key 记忆。值与 Windows 壳
// rewriteeditwindow_windows.go / bpeditwindow_windows.go 里的 "__new__" 字面量
// 逐字一致（原名 newID 易误读为「实例 id 的新建值」，更名澄清它只是 key 折叠
// 的哨兵，不是任何窗口的 id）。
const newIntentKey = "__new__"

// Specs 是 18 类窗口的契约表，顺序与 Windows 壳 main.go:322-411 的 Bind 顺序一致。
// Title 全表落库（工单 #11 批次④补缺收尾）：取 Windows 壳各 SetTitle 的字面量
// （出处见 shellapi_test.go windowsTitleBaseline 注释）；多实例两类为 Windows
// 空名回退标题，动态「编辑：<名>」段待桥转发 Bind 第二参数后再补。
var Specs = []Spec{
	{Name: "openSettingsWindow", Path: "/settings", GeomKey: "settings-window", DefaultW: 800, DefaultH: 600, Title: "设置 — qing", TitleKey: i18n.KeyShellTitleSettings},
	{Name: "openRewriteWindow", Path: "/rewrite", GeomKey: "rewrite-window", DefaultW: 980, DefaultH: 680, Title: "重写规则 — qing", TitleKey: i18n.KeyShellTitleRewrite},
	{Name: "openRewriteEditWindow", Path: "/rewriteedit", GeomKey: "rewriteedit-<id>", DefaultW: 820, DefaultH: 760, Title: "重写详情 — qing", TitleKey: i18n.KeyShellTitleRewriteEdit, MultiInstance: true, DestroyOnClose: true},
	{Name: "openDynamicAssistWindow", Path: "/dynassist", GeomKey: "dynassist-window", DefaultW: 960, DefaultH: 680, Title: "变量助手 — qing", TitleKey: i18n.KeyShellTitleDynAssist},
	{Name: "openModifyAssistWindow", Path: "/modassist", GeomKey: "modassist-window", DefaultW: 1040, DefaultH: 700, Title: "修改助手 — qing", TitleKey: i18n.KeyShellTitleModAssist},
	{Name: "openBreakpointEditWindow", Path: "/bpedit", GeomKey: "bpedit-<id>", DefaultW: 720, DefaultH: 560, Title: "断点详情 — qing", TitleKey: i18n.KeyShellTitleBpEdit, MultiInstance: true, DestroyOnClose: true},
	{Name: "openDetailWindow", Path: "/detail", GeomKey: "detail-window", DefaultW: 1040, DefaultH: 720, Title: "会话详情 — qing", TitleKey: i18n.KeyShellTitleDetail},
	{Name: "openGatewayWindow", Path: "/gateway", GeomKey: "gateway-window", DefaultW: 980, DefaultH: 680, Title: "网关列表 — qing", TitleKey: i18n.KeyShellTitleGateway},
	{Name: "openBreakpointWindow", Path: "/breakpoint", GeomKey: "breakpoint-window", DefaultW: 980, DefaultH: 680, Title: "断点列表 — qing", TitleKey: i18n.KeyShellTitleBreakpoint},
	{Name: "openBreakpointExecWindow", Path: "/bpexec", GeomKey: "bpexec-window", DefaultW: 1020, DefaultH: 700, Title: "断点执行器 · 请求 — qing", TitleKey: i18n.KeyShellTitleBpExec},
	{Name: "openBreakpointRespWindow", Path: "/bpresp", GeomKey: "bpresp-window", DefaultW: 1020, DefaultH: 700, Title: "断点执行器 · 响应 — qing", TitleKey: i18n.KeyShellTitleBpResp},
	{Name: "openMirrorWindow", Path: "/mirror", GeomKey: "mirror-window", DefaultW: 1040, DefaultH: 700, Title: "镜像 — qing", TitleKey: i18n.KeyShellTitleMirror},
	{Name: "openScriptWindow", Path: "/script", GeomKey: "script-window", DefaultW: 1105, DefaultH: 620, Title: "脚本列表 — qing", TitleKey: i18n.KeyShellTitleScript},
	{Name: "openScriptEditWindow", Path: "/scriptedit", GeomKey: "script-edit-window", DefaultW: 1060, DefaultH: 700, Title: "脚本编辑器 — qing", TitleKey: i18n.KeyShellTitleScriptEdit},
	{Name: "openScriptTplWindow", Path: "/scripttpl", GeomKey: "script-tpl-window", DefaultW: 900, DefaultH: 580, Title: "脚本模板 — qing", TitleKey: i18n.KeyShellTitleScriptTpl},
	{Name: "openMcpWindow", Path: "/mcpwin", GeomKey: "mcp-window", DefaultW: 820, DefaultH: 640, Title: "MCP 服务器 — qing", TitleKey: i18n.KeyShellTitleMcp},
	{Name: "openThrottleWindow", Path: "/throttlewin", GeomKey: "throttle-window", DefaultW: 1020, DefaultH: 620, Title: "网络限制列表 — qing", TitleKey: i18n.KeyShellTitleThrottle},
	{Name: "openHostsWindow", Path: "/hostswin", GeomKey: "hosts-window", DefaultW: 1020, DefaultH: 620, Title: "Hosts 管理 — qing", TitleKey: i18n.KeyShellTitleHosts},
	{Name: "openQRWindow", Path: "/qr", GeomKey: "qr-window", DefaultW: 600, DefaultH: 500, Title: "二维码 — qing", TitleKey: i18n.KeyShellTitleQr},
	{Name: "openSSLWindow", Path: "/ssl", GeomKey: "ssl-window", DefaultW: 1144, DefaultH: 740, Title: "SSL代理 — qing", TitleKey: i18n.KeyShellTitleSsl},
	{Name: "openAIWindow", Path: "/ai", GeomKey: "ai-window", DefaultW: 1080, DefaultH: 760, Title: "AI 助手 — qing", TitleKey: i18n.KeyShellTitleAi},
	// 工具类窗口：与 cmd/desktop/toolwindows_windows.go 一一对应。
	// 顺序也必须与 main.go 的 Bind 顺序一致（本表注释见文件头）。
	{Name: "openTerminalWindow", Path: "/terminal", GeomKey: "terminal-window", DefaultW: 900, DefaultH: 620, Title: "代理终端 — qing", TitleKey: i18n.KeyShellTitleTerminal},
	{Name: "openCodecWindow", Path: "/codec", GeomKey: "codec-window", DefaultW: 980, DefaultH: 700, Title: "工具箱", TitleKey: i18n.KeyShellTitleCodec},
	{Name: "openDevToolsWindow", Path: "/devtools", GeomKey: "devtools-window", DefaultW: 820, DefaultH: 620, Title: "开发小工具 — qing", TitleKey: i18n.KeyShellTitleDevtools},
	{Name: "openIPQueryWindow", Path: "/ipquery", GeomKey: "ipquery-window", DefaultW: 720, DefaultH: 560, Title: "IP 查询 — qing", TitleKey: i18n.KeyShellTitleIpquery},
	{Name: "openCurlOptWindow", Path: "/curlopt", GeomKey: "curlopt-window", DefaultW: 560, DefaultH: 420, Title: "cURL 选项 — qing", TitleKey: i18n.KeyShellTitleCurlopt},
	{Name: "openReverseProxyWindow", Path: "/reverseproxy", GeomKey: "reverseproxy-window", DefaultW: 1020, DefaultH: 640, Title: "反向代理 — qing", TitleKey: i18n.KeyShellTitleReverseproxy},
	{Name: "openUpstreamWindow", Path: "/upstream", GeomKey: "upstream-window", DefaultW: 980, DefaultH: 640, Title: "二级代理 — qing", TitleKey: i18n.KeyShellTitleUpstream},
	{Name: "openShortcutsWindow", Path: "/shortcuts", GeomKey: "shortcuts-window", DefaultW: 860, DefaultH: 600, Title: "快捷键 — qing", TitleKey: i18n.KeyShellTitleShortcuts},
}

// LocalizedTitle 返回指定语言下的窗口标题；无 TitleKey 时回退 Title，再空则回退 "qing"。
func (s Spec) LocalizedTitle(locale string) string {
	if s.TitleKey != "" {
		if t := i18n.T(locale, s.TitleKey); t != "" && t != s.TitleKey {
			return t
		}
	}
	if s.Title != "" {
		return s.Title
	}
	return "qing"
}

// ByName 按 Bind 名查表（未知名返回 ok=false）。
func ByName(name string) (Spec, bool) {
	for _, s := range Specs {
		if s.Name == name {
			return s, true
		}
	}
	return Spec{}, false
}

// ByPath 按基路由查表（未知名返回 ok=false；多实例窗口用基路径即可命中）。
func ByPath(path string) (Spec, bool) {
	for _, s := range Specs {
		if s.Path == path {
			return s, true
		}
	}
	return Spec{}, false
}

// GeomKeyFor 返回该窗口实际使用的几何 key：单实例窗口原样返回 GeomKey；
// 多实例窗口把 "<id>" 占位符替换为实例 id，空 id 按 Windows 既有约定折叠为
// "__new__"（新建意图窗同一时刻只开一个，几何也按 __new__ 记忆）。
func (s Spec) GeomKeyFor(id string) string {
	if !s.MultiInstance {
		return s.GeomKey
	}
	key := id
	if key == "" {
		key = newIntentKey
	}
	return strings.Replace(s.GeomKey, idPlaceholder, key, 1)
}

// PathFor 返回该窗口实际加载的前端路由：单实例窗口（或空 id 的新建意图）原样
// 返回 Path；多实例窗口拼 "?id=<QueryEscape(id)>"，与 Windows 壳构造
// /rewriteedit?id=… / /bpedit?id=… 的方式逐字一致。
func (s Spec) PathFor(id string) string {
	if !s.MultiInstance || id == "" {
		return s.Path
	}
	return s.Path + "?id=" + url.QueryEscape(id)
}

// Ops 是「窗口操作」契约的实现接口（语义逐条对齐 Windows 壳既有行为；
// mac 侧由 winmgr（工单 #7）实现、壳层（工单 #8）注册进 uisrv）。
//
// 所有操作的 name 参数都是 Spec.Name（即 Windows Bind 名）；id 仅多实例窗口
// 有意义，其余窗口传 ""。
type Ops interface {
	// Open 打开 Spec 名为 name 的窗口；已存在则置前聚焦（Windows childWin.open
	// 语义），不存在才创建。返回 false 表示未知窗口或当前环境不支持。
	Open(name, id string) bool
	// Close 按 Spec 的关闭策略关闭窗口：默认隐藏进 LRU 缓存，DestroyOnClose
	// 类直接销毁。未知窗口静默忽略。
	Close(name, id string)
	// Activate 把窗口置前；不存在时顺带创建（Windows activateBreakpointExec /
	// activateBreakpointResp Bind 的语义：置前失败就开窗，断点是阻断式功能，
	// 不主动顶出来用户不知道有请求卡着）。返回值语义同 Open。
	Activate(name, id string) bool
	// FinishClose 是主窗关闭握手完成回调（等价 Windows 壳的 winFinishClose：
	// 前端历史库落盘完成后由页面回调，第二次 WM_CLOSE 放行退出）。
	// 退出链由工单 #12 消费；该语义**不注入** JS 桥。
	FinishClose()
}

// OpsNames 是 Ops 接口的全部能力位名，按 caps 响应 ops 字段的契约顺序排列
// （uisrv 的 caps 契约测试逐位按序锁定）。caps 的生产端（uisrv handleShellCaps）
// 与比对基准（paritydump 的 wantOps）都从这里取值——单一源，杜绝两处手写漂移。
// FinishClose 只归退出链消费、不经 HTTP 端点暴露，但属壳能力，列在表里。
func OpsNames() []string {
	return []string{"open", "close", "activate", "finishClose"}
}

// WindowDragURL / WindowZoomURL 是 macOS 原生一体标题栏的拖拽与双击缩放端点。
const (
	WindowDragURL = WindowBaseURL + "/drag"
	WindowZoomURL = WindowBaseURL + "/zoom"
)

// WindowDragZoomOps 是可选的标题栏拖拽与缩放接口，独立于 Ops 以保持既有契约与测试不变。
type WindowDragZoomOps interface {
	StartDrag(name, id string) bool
	Zoom(name, id string) bool
}

// MenuStateURL 是 macOS 原生菜单栏的轻量前端 UI 状态上报端点。
const MenuStateURL = "/api/shell/menu/state"

// RecentFileItem 描述主窗 localStorage 中的一条最近打开文件记录。
type RecentFileItem struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Abs  bool   `json:"abs"`
}

// MenuUIState 描述仅存在于主窗前端、需要同步给原生菜单栏的 UI 状态快照。
type MenuUIState struct {
	SidebarOpen bool             `json:"sidebarOpen"`
	Layout      string           `json:"layout"` // "horizontal" | "vertical"
	Zen         bool             `json:"zen"`
	Turbo       bool             `json:"turbo"`
	SysProxyOn  *bool            `json:"sysProxyOn,omitempty"`
	RecentFiles []RecentFileItem `json:"recentFiles"`
}

// MenuStateOps 是可选的原生菜单 UI 状态接收接口，独立于 Ops 以保持既有契约不变。
type MenuStateOps interface {
	UpdateMenuUIState(st MenuUIState)
}
