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
// Windows 壳与 macOS 壳共同消费本包的 Specs 作为子窗口默认尺寸等契约的单一真源
// （能力矩阵文档生成同样直接读 Specs）。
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
	// DefaultW / DefaultH 是默认逻辑宽高（DIP，100% 缩放基准；双端共享单一真源，
	// Windows 壳建窗时按目标显示器 DPI 换算并以工作区 90% 封顶）。
	DefaultW int32
	DefaultH int32
	// MinW / MinH 是最小逻辑宽高（DIP，100% 缩放基准；双端共享单一真源，可选覆写，
	// 0 时经 Spec.MinSize 按档位回退：极简档 440×380，常规档 640×480）。
	MinW int32
	MinH int32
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

const (
	// DefaultMainW / DefaultMainH 是主窗口的默认逻辑尺寸（DIP，100% 缩放基准）。
	DefaultMainW int32 = 1440
	DefaultMainH int32 = 900

	// MinMainW / MinMainH 是主窗口的最小逻辑尺寸（DIP，100% 缩放基准；兼顾 1080p@125% 半屏 768 DIP 贴靠）。
	MinMainW int32 = 760
	MinMainH int32 = 540

	// DefaultChildStandardW / DefaultChildStandardH 是常规子窗口的统一默认逻辑尺寸（DIP，100% 缩放基准）。
	DefaultChildStandardW int32 = 1160
	DefaultChildStandardH int32 = 760

	// MinChildStandardW / MinChildStandardH 是常规子窗口的统一最小逻辑尺寸（DIP，100% 缩放基准）。
	MinChildStandardW int32 = 640
	MinChildStandardH int32 = 480

	// DefaultChildCompactW / DefaultChildCompactH 是极简子窗口（二维码、cURL 选项）的统一默认逻辑尺寸（DIP）。
	DefaultChildCompactW int32 = 720
	DefaultChildCompactH int32 = 560

	// MinChildCompactW / MinChildCompactH 是极简子窗口（二维码、cURL 选项）的统一最小逻辑尺寸（DIP）。
	MinChildCompactW int32 = 440
	MinChildCompactH int32 = 380
)

// Specs 是全部独立子窗口的契约表，顺序与 Windows 壳 Bind 顺序一致。
// 默认逻辑尺寸与最小逻辑尺寸统一收敛为两档子窗（配合主窗共三档）：
// 极简窗（二维码 / cURL 选项）默认 720×560、最小 440×380；
// 其余 27 个常规窗默认 1160×760、最小 640×480。
var Specs = []Spec{
	{Name: "openSettingsWindow", Path: "/settings", GeomKey: "settings-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "设置 — qing", TitleKey: i18n.KeyShellTitleSettings},
	{Name: "openRewriteWindow", Path: "/rewrite", GeomKey: "rewrite-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "重写规则 — qing", TitleKey: i18n.KeyShellTitleRewrite},
	{Name: "openRewriteEditWindow", Path: "/rewriteedit", GeomKey: "rewriteedit-<id>", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "重写详情 — qing", TitleKey: i18n.KeyShellTitleRewriteEdit, MultiInstance: true, DestroyOnClose: true},
	{Name: "openDynamicAssistWindow", Path: "/dynassist", GeomKey: "dynassist-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "变量助手 — qing", TitleKey: i18n.KeyShellTitleDynAssist},
	{Name: "openModifyAssistWindow", Path: "/modassist", GeomKey: "modassist-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "修改助手 — qing", TitleKey: i18n.KeyShellTitleModAssist},
	{Name: "openBreakpointEditWindow", Path: "/bpedit", GeomKey: "bpedit-<id>", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "断点详情 — qing", TitleKey: i18n.KeyShellTitleBpEdit, MultiInstance: true, DestroyOnClose: true},
	{Name: "openDetailWindow", Path: "/detail", GeomKey: "detail-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "会话详情 — qing", TitleKey: i18n.KeyShellTitleDetail},
	{Name: "openGatewayWindow", Path: "/gateway", GeomKey: "gateway-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "网关列表 — qing", TitleKey: i18n.KeyShellTitleGateway},
	{Name: "openBreakpointWindow", Path: "/breakpoint", GeomKey: "breakpoint-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "断点列表 — qing", TitleKey: i18n.KeyShellTitleBreakpoint},
	{Name: "openBreakpointExecWindow", Path: "/bpexec", GeomKey: "bpexec-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "断点执行器 · 请求 — qing", TitleKey: i18n.KeyShellTitleBpExec},
	{Name: "openBreakpointRespWindow", Path: "/bpresp", GeomKey: "bpresp-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "断点执行器 · 响应 — qing", TitleKey: i18n.KeyShellTitleBpResp},
	{Name: "openMirrorWindow", Path: "/mirror", GeomKey: "mirror-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "镜像 — qing", TitleKey: i18n.KeyShellTitleMirror},
	{Name: "openScriptWindow", Path: "/script", GeomKey: "script-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "脚本列表 — qing", TitleKey: i18n.KeyShellTitleScript},
	{Name: "openScriptEditWindow", Path: "/scriptedit", GeomKey: "script-edit-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "脚本编辑器 — qing", TitleKey: i18n.KeyShellTitleScriptEdit},
	{Name: "openScriptTplWindow", Path: "/scripttpl", GeomKey: "script-tpl-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "脚本模板 — qing", TitleKey: i18n.KeyShellTitleScriptTpl},
	{Name: "openMcpWindow", Path: "/mcpwin", GeomKey: "mcp-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "MCP 服务器 — qing", TitleKey: i18n.KeyShellTitleMcp},
	{Name: "openThrottleWindow", Path: "/throttlewin", GeomKey: "throttle-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "网络限制列表 — qing", TitleKey: i18n.KeyShellTitleThrottle},
	{Name: "openHostsWindow", Path: "/hostswin", GeomKey: "hosts-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "Hosts 管理 — qing", TitleKey: i18n.KeyShellTitleHosts},
	{Name: "openQRWindow", Path: "/qr", GeomKey: "qr-window", DefaultW: DefaultChildCompactW, DefaultH: DefaultChildCompactH, MinW: MinChildCompactW, MinH: MinChildCompactH, Title: "二维码 — qing", TitleKey: i18n.KeyShellTitleQr},
	{Name: "openSSLWindow", Path: "/ssl", GeomKey: "ssl-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "SSL代理 — qing", TitleKey: i18n.KeyShellTitleSsl},
	{Name: "openAIWindow", Path: "/ai", GeomKey: "ai-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "AI 助手 — qing", TitleKey: i18n.KeyShellTitleAi},
	// 工具类窗口：与 cmd/desktop/toolwindows_windows.go 一一对应。
	// 顺序也必须与 main.go 的 Bind 顺序一致（本表注释见文件头）。
	{Name: "openTerminalWindow", Path: "/terminal", GeomKey: "terminal-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "代理终端 — qing", TitleKey: i18n.KeyShellTitleTerminal},
	{Name: "openCodecWindow", Path: "/codec", GeomKey: "codec-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "工具箱", TitleKey: i18n.KeyShellTitleCodec},
	{Name: "openDevToolsWindow", Path: "/devtools", GeomKey: "devtools-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "开发小工具 — qing", TitleKey: i18n.KeyShellTitleDevtools},
	{Name: "openIPQueryWindow", Path: "/ipquery", GeomKey: "ipquery-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "IP 查询 — qing", TitleKey: i18n.KeyShellTitleIpquery},
	{Name: "openCurlOptWindow", Path: "/curlopt", GeomKey: "curlopt-window", DefaultW: DefaultChildCompactW, DefaultH: DefaultChildCompactH, MinW: MinChildCompactW, MinH: MinChildCompactH, Title: "cURL 选项 — qing", TitleKey: i18n.KeyShellTitleCurlopt},
	{Name: "openReverseProxyWindow", Path: "/reverseproxy", GeomKey: "reverseproxy-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "反向代理 — qing", TitleKey: i18n.KeyShellTitleReverseproxy},
	{Name: "openUpstreamWindow", Path: "/upstream", GeomKey: "upstream-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "二级代理 — qing", TitleKey: i18n.KeyShellTitleUpstream},
	{Name: "openShortcutsWindow", Path: "/shortcuts", GeomKey: "shortcuts-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "快捷键 — qing", TitleKey: i18n.KeyShellTitleShortcuts},
	{Name: "openGrpcWindow", Path: "/grpc", GeomKey: "grpc-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "gRPC 客户端 — qing", TitleKey: i18n.KeyShellTitleGrpc},         // i18n-ignore: fallback title
	{Name: "openProtobufWindow", Path: "/protobuf", GeomKey: "protobuf-window", DefaultW: DefaultChildStandardW, DefaultH: DefaultChildStandardH, MinW: MinChildStandardW, MinH: MinChildStandardH, Title: "Protobuf 工具 — qing", TitleKey: i18n.KeyShellTitleProtobuf}, // i18n-ignore: fallback title
}

// DefaultSize 返回指定子窗口的默认逻辑宽高（DIP）。未知窗口名回退到常规档默认尺寸。
func DefaultSize(name string) (int32, int32) {
	if s, ok := ByName(name); ok {
		return s.DefaultW, s.DefaultH
	}
	return DefaultChildStandardW, DefaultChildStandardH
}

// MinSize 返回该 Spec 的最小逻辑宽高（DIP）。未显式填写 MinW/MinH 时按 Name 查表，
// 查不到则按默认尺寸档位回退（极简档 440×380，其余常规档 640×480）。
func (s Spec) MinSize() (int32, int32) {
	if s.MinW > 0 && s.MinH > 0 {
		return s.MinW, s.MinH
	}
	if s.Name != "" {
		if found, ok := ByName(s.Name); ok && found.MinW > 0 && found.MinH > 0 {
			return found.MinW, found.MinH
		}
	}
	if s.DefaultW > 0 && s.DefaultH > 0 && s.DefaultW <= DefaultChildCompactW && s.DefaultH <= DefaultChildCompactH {
		return MinChildCompactW, MinChildCompactH
	}
	return MinChildStandardW, MinChildStandardH
}

// MinSize 返回指定子窗口的最小逻辑宽高（DIP）。未知窗口名回退到常规档最小尺寸。
func MinSize(name string) (int32, int32) {
	if s, ok := ByName(name); ok {
		return s.MinSize()
	}
	return MinChildStandardW, MinChildStandardH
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
