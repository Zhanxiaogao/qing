package shellapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// windowsBindSet 是 Windows 壳（core/cmd/desktop/main.go:322-411）的实际 Bind 名单，
// 逐字提取，作为本包 WindowSpec 表的完整性基准（工单 #5：以 Windows 实际 Bind 集为准）。
// 注意：前端探测的 openInterceptWindow 从未被任何壳 Bind（幽灵探测项），不在此表中。
var windowsBindSet = []string{
	"openSettingsWindow",
	"openRewriteWindow",
	"openRewriteEditWindow",
	"openDynamicAssistWindow",
	"openModifyAssistWindow",
	"openBreakpointEditWindow",
	"openDetailWindow",
	"openGatewayWindow",
	"openBreakpointWindow",
	"openBreakpointExecWindow",
	"openBreakpointRespWindow",
	"openMirrorWindow",
	"openScriptWindow",
	"openScriptEditWindow",
	"openScriptTplWindow",
	"openMcpWindow",
	"openThrottleWindow",
	"openHostsWindow",
	"openQRWindow",
	"openSSLWindow",
	"openAIWindow",
	// 工具类窗口：与 cmd/desktop/toolwindows_windows.go 一一对应。
	"openTerminalWindow",
	"openCodecWindow",
	"openDevToolsWindow",
	"openIPQueryWindow",
	"openCurlOptWindow",
	"openReverseProxyWindow",
	"openUpstreamWindow",
	"openShortcutsWindow",
	"openGrpcWindow",
	"openProtobufWindow",
}

// windowsBridgeAliases 是 JS 桥在 18 个开窗函数之外还须注入的名字：
// 2 个断点执行器置前函数 + 5 个子窗自关闭函数（与 Windows Bind 同名）。
var windowsBridgeAliases = []string{
	"activateBreakpointExec",
	"activateBreakpointResp",
	"childWinClose",
	"settingsWinClose",
	"rewriteWinClose",
	"detailWinClose",
	"aiWinClose",
}

// excludedNames 是严禁注入的名字：窗口控制四函数 + 退出握手回调 + 最大化查询
// （探测不到 → 前端自动用系统标题栏；finish-close 语义归退出链工单）+ 幽灵探测项。
var excludedNames = []string{
	"winMinimize",
	"winToggleMaximize",
	"winClose",
	"winStartDrag",
	"winFinishClose",
	"winIsMaximized",
	"openInterceptWindow",
}

// windowsSpecBaseline 是独立于 Specs 表本身的契约基准
// （路径、几何 key、双档统一默认逻辑宽高 DIP、多实例、关闭即销毁）：
// 紧凑档 720×560 仅含 openQRWindow、openCurlOptWindow；其余 27 个子窗口均为常规档 1160×760。
var windowsSpecBaseline = map[string]Spec{
	"openSettingsWindow":       {Path: "/settings", GeomKey: "settings-window", DefaultW: 1160, DefaultH: 760},
	"openRewriteWindow":        {Path: "/rewrite", GeomKey: "rewrite-window", DefaultW: 1160, DefaultH: 760},
	"openRewriteEditWindow":    {Path: "/rewriteedit", GeomKey: "rewriteedit-<id>", DefaultW: 1160, DefaultH: 760, MultiInstance: true, DestroyOnClose: true},
	"openDynamicAssistWindow":  {Path: "/dynassist", GeomKey: "dynassist-window", DefaultW: 1160, DefaultH: 760},
	"openModifyAssistWindow":   {Path: "/modassist", GeomKey: "modassist-window", DefaultW: 1160, DefaultH: 760},
	"openBreakpointEditWindow": {Path: "/bpedit", GeomKey: "bpedit-<id>", DefaultW: 1160, DefaultH: 760, MultiInstance: true, DestroyOnClose: true},
	"openDetailWindow":         {Path: "/detail", GeomKey: "detail-window", DefaultW: 1160, DefaultH: 760},
	"openGatewayWindow":        {Path: "/gateway", GeomKey: "gateway-window", DefaultW: 1160, DefaultH: 760},
	"openBreakpointWindow":     {Path: "/breakpoint", GeomKey: "breakpoint-window", DefaultW: 1160, DefaultH: 760},
	"openBreakpointExecWindow": {Path: "/bpexec", GeomKey: "bpexec-window", DefaultW: 1160, DefaultH: 760},
	"openBreakpointRespWindow": {Path: "/bpresp", GeomKey: "bpresp-window", DefaultW: 1160, DefaultH: 760},
	"openMirrorWindow":         {Path: "/mirror", GeomKey: "mirror-window", DefaultW: 1160, DefaultH: 760},
	"openScriptWindow":         {Path: "/script", GeomKey: "script-window", DefaultW: 1160, DefaultH: 760},
	"openScriptEditWindow":     {Path: "/scriptedit", GeomKey: "script-edit-window", DefaultW: 1160, DefaultH: 760},
	"openScriptTplWindow":      {Path: "/scripttpl", GeomKey: "script-tpl-window", DefaultW: 1160, DefaultH: 760},
	"openMcpWindow":            {Path: "/mcpwin", GeomKey: "mcp-window", DefaultW: 1160, DefaultH: 760},
	"openThrottleWindow":       {Path: "/throttlewin", GeomKey: "throttle-window", DefaultW: 1160, DefaultH: 760},
	"openHostsWindow":          {Path: "/hostswin", GeomKey: "hosts-window", DefaultW: 1160, DefaultH: 760},
	"openQRWindow":             {Path: "/qr", GeomKey: "qr-window", DefaultW: 720, DefaultH: 560},
	"openSSLWindow":            {Path: "/ssl", GeomKey: "ssl-window", DefaultW: 1160, DefaultH: 760},
	"openAIWindow":             {Path: "/ai", GeomKey: "ai-window", DefaultW: 1160, DefaultH: 760},
	// 工具类窗口：与 cmd/desktop/toolwindows_windows.go 一一对应。
	"openTerminalWindow":     {Path: "/terminal", GeomKey: "terminal-window", DefaultW: 1160, DefaultH: 760},
	"openCodecWindow":        {Path: "/codec", GeomKey: "codec-window", DefaultW: 1160, DefaultH: 760},
	"openDevToolsWindow":     {Path: "/devtools", GeomKey: "devtools-window", DefaultW: 1160, DefaultH: 760},
	"openIPQueryWindow":      {Path: "/ipquery", GeomKey: "ipquery-window", DefaultW: 1160, DefaultH: 760},
	"openCurlOptWindow":      {Path: "/curlopt", GeomKey: "curlopt-window", DefaultW: 720, DefaultH: 560},
	"openReverseProxyWindow": {Path: "/reverseproxy", GeomKey: "reverseproxy-window", DefaultW: 1160, DefaultH: 760},
	"openUpstreamWindow":     {Path: "/upstream", GeomKey: "upstream-window", DefaultW: 1160, DefaultH: 760},
	"openShortcutsWindow":    {Path: "/shortcuts", GeomKey: "shortcuts-window", DefaultW: 1160, DefaultH: 760},
	"openGrpcWindow":         {Path: "/grpc", GeomKey: "grpc-window", DefaultW: 1160, DefaultH: 760},
	"openProtobufWindow":     {Path: "/protobuf", GeomKey: "protobuf-window", DefaultW: 1160, DefaultH: 760},
}

// TestSpecsMatchWindowsBindSet 锁定「表恰好覆盖 Windows 实际 Bind 集」：
// 数量、双向集合相等（既不缺项，也没有幽灵探测项等多余项）。
func TestSpecsMatchWindowsBindSet(t *testing.T) {
	if len(Specs) != len(windowsBindSet) {
		t.Fatalf("Specs 数量 = %d，Windows Bind 集 = %d", len(Specs), len(windowsBindSet))
	}
	got := make(map[string]bool, len(Specs))
	for _, s := range Specs {
		if got[s.Name] {
			t.Errorf("Specs 中名字重复：%s", s.Name)
		}
		got[s.Name] = true
	}
	for _, want := range windowsBindSet {
		if !got[want] {
			t.Errorf("Windows Bind 了但 Specs 缺失：%s", want)
		}
	}
	for name := range got {
		known := false
		for _, want := range windowsBindSet {
			if want == name {
				known = true
				break
			}
		}
		if !known {
			t.Errorf("Specs 含 Windows 未 Bind 的名字（幽灵项？）：%s", name)
		}
	}
}

// TestSpecFieldsMatchWindowsSource 逐窗比对 path / geomKey / 默认尺寸 /
// 多实例 / 关闭即销毁，全部以 windowsSpecBaseline 字面量为准。
func TestSpecFieldsMatchWindowsSource(t *testing.T) {
	if len(windowsSpecBaseline) != len(windowsBindSet) {
		t.Fatalf("基准表自身数量错误：%d != %d", len(windowsSpecBaseline), len(windowsBindSet))
	}
	for name, want := range windowsSpecBaseline {
		s, ok := ByName(name)
		if !ok {
			t.Fatalf("ByName(%q) 未找到", name)
		}
		if s.Path != want.Path {
			t.Errorf("%s Path = %q，want %q", name, s.Path, want.Path)
		}
		if s.GeomKey != want.GeomKey {
			t.Errorf("%s GeomKey = %q，want %q", name, s.GeomKey, want.GeomKey)
		}
		if s.DefaultW != want.DefaultW || s.DefaultH != want.DefaultH {
			t.Errorf("%s 默认尺寸 = %d×%d，want %d×%d", name, s.DefaultW, s.DefaultH, want.DefaultW, want.DefaultH)
		}
		wantMinW, wantMinH := MinChildStandardW, MinChildStandardH
		if want.DefaultW == DefaultChildCompactW && want.DefaultH == DefaultChildCompactH {
			wantMinW, wantMinH = MinChildCompactW, MinChildCompactH
		}
		if s.MinW != wantMinW || s.MinH != wantMinH {
			t.Errorf("%s MinW×MinH = %d×%d，want %d×%d", name, s.MinW, s.MinH, wantMinW, wantMinH)
		}
		if gotMinW, gotMinH := MinSize(name); gotMinW != wantMinW || gotMinH != wantMinH {
			t.Errorf("MinSize(%q) = %d×%d，want %d×%d", name, gotMinW, gotMinH, wantMinW, wantMinH)
		}
		if s.MultiInstance != want.MultiInstance {
			t.Errorf("%s MultiInstance = %v，want %v", name, s.MultiInstance, want.MultiInstance)
		}
		if s.DestroyOnClose != want.DestroyOnClose {
			t.Errorf("%s DestroyOnClose = %v，want %v", name, s.DestroyOnClose, want.DestroyOnClose)
		}
	}
	if MinMainW != 760 || MinMainH != 540 {
		t.Errorf("主窗最小尺寸 = %d×%d，want 760×540", MinMainW, MinMainH)
	}
	if w, h := MinSize("unknownWindow"); w != MinChildStandardW || h != MinChildStandardH {
		t.Errorf("未知窗口 MinSize = %d×%d，want 常规档 %d×%d", w, h, MinChildStandardW, MinChildStandardH)
	}
	// 部分构造 Spec（未填 MinW/MinH）按 Name 查表回退。
	if w, h := (Spec{Name: "openQRWindow"}).MinSize(); w != MinChildCompactW || h != MinChildCompactH {
		t.Errorf("部分构造 openQRWindow Spec.MinSize = %d×%d，want %d×%d", w, h, MinChildCompactW, MinChildCompactH)
	}
}

// windowsTitleBaseline 是从 Windows 壳各窗口 SetTitle 调用处逐字提取的标题基准
// （shellapi.Spec.Title 契约：取 Windows 壳 SetTitle 的字面量；mac 系统标题栏 /
// 窗口菜单 / Mission Control 显示它，Windows 侧显示在任务栏与 Alt+Tab）。
// 出处：
//
// settingswindow_windows.go:133 设置 — qing
// rewritewindow_windows.go:85 重写规则 — qing
// rewriteeditwindow_windows.go:44 重写详情 — qing（空名回退标题；动态「编辑：<名>」
// 走 Bind 第二参数，桥未转发，见 Spec.Title 注释）
// bpeditwindow_windows.go 断点详情 — qing（同上，空名回退）
// detailwindow_windows.go:89 会话详情 — qing
// bpwindows_windows.go:239 断点列表 — qing
// bpwindows_windows.go:247 断点执行器 · 请求 — qing
// bpwindows_windows.go:254 断点执行器 · 响应 — qing
// bpwindows_windows.go:277 网关列表 — qing
// bpwindows_windows.go:309 二维码 — qing
// extwindows_windows.go:69/74/81/87 镜像 / 脚本列表 / 脚本编辑器 / 脚本模板 — qing
// extwindows_windows.go:62/56 MCP 服务器 / 网络限制列表 — qing
// sslwindow_windows.go:31 SSL代理 — qing
// aiwindow_windows.go:90 AI 助手 — qing
var windowsTitleBaseline = map[string]string{
	"openSettingsWindow":       "设置 — qing",
	"openRewriteWindow":        "重写规则 — qing",
	"openRewriteEditWindow":    "重写详情 — qing",
	"openDynamicAssistWindow":  "变量助手 — qing",
	"openModifyAssistWindow":   "修改助手 — qing",
	"openBreakpointEditWindow": "断点详情 — qing",
	"openDetailWindow":         "会话详情 — qing",
	"openGatewayWindow":        "网关列表 — qing",
	"openBreakpointWindow":     "断点列表 — qing",
	"openBreakpointExecWindow": "断点执行器 · 请求 — qing",
	"openBreakpointRespWindow": "断点执行器 · 响应 — qing",
	"openMirrorWindow":         "镜像 — qing",
	"openScriptWindow":         "脚本列表 — qing",
	"openScriptEditWindow":     "脚本编辑器 — qing",
	"openScriptTplWindow":      "脚本模板 — qing",
	"openMcpWindow":            "MCP 服务器 — qing",
	"openThrottleWindow":       "网络限制列表 — qing",
	"openHostsWindow":          "Hosts 管理 — qing",
	"openQRWindow":             "二维码 — qing",
	"openSSLWindow":            "SSL代理 — qing",
	"openAIWindow":             "AI 助手 — qing",
	// 工具类窗口：与 cmd/desktop/toolwindows_windows.go 的 SetTitle 一致。
	"openTerminalWindow":     "代理终端 — qing",
	"openCodecWindow":        "工具箱",
	"openDevToolsWindow":     "开发小工具 — qing",
	"openIPQueryWindow":      "IP 查询 — qing",
	"openCurlOptWindow":      "cURL 选项 — qing",
	"openReverseProxyWindow": "反向代理 — qing",
	"openUpstreamWindow":     "二级代理 — qing",
	"openShortcutsWindow":    "快捷键 — qing",
	"openGrpcWindow":         "gRPC 客户端 — qing",
	"openProtobufWindow":     "Protobuf 工具 — qing",
}

// TestSpecTitlesMatchWindowsSource 逐窗比对标题与 Windows 壳 SetTitle 字面量
// （工单 #11 批次④补缺收尾：mac 系统标题栏可见标题文本，不与 Windows 任务栏/
// Alt+Tab 同字面量会造成可感知差异；多实例动态段注释见 Spec.Title）。
func TestSpecTitlesMatchWindowsSource(t *testing.T) {
	if len(windowsTitleBaseline) != len(windowsBindSet) {
		t.Fatalf("标题基准表数量错误：%d != %d", len(windowsTitleBaseline), len(windowsBindSet))
	}
	for name, want := range windowsTitleBaseline {
		s, ok := ByName(name)
		if !ok {
			t.Fatalf("ByName(%q) 未找到", name)
		}
		if s.Title != want {
			t.Errorf("%s Title = %q，want %q（Windows 壳 SetTitle 字面量）", name, s.Title, want)
		}
	}
}

// TestMultiInstanceAndDestroyOnCloseExactlyEditors 锁定多实例策略：恰为
// rewriteedit/bpedit 两类按 id 多实例，且 destroyOnClose 与之同步。
func TestMultiInstanceAndDestroyOnCloseExactlyEditors(t *testing.T) {
	var multi, destroy []string
	for _, s := range Specs {
		if s.MultiInstance {
			multi = append(multi, s.Name)
		}
		if s.DestroyOnClose {
			destroy = append(destroy, s.Name)
		}
	}
	want := []string{"openRewriteEditWindow", "openBreakpointEditWindow"}
	if len(multi) != len(want) || multi[0] != want[0] || multi[1] != want[1] {
		t.Errorf("MultiInstance 集合 = %v，want %v", multi, want)
	}
	if len(destroy) != len(want) || destroy[0] != want[0] || destroy[1] != want[1] {
		t.Errorf("DestroyOnClose 集合 = %v，want %v", destroy, want)
	}
	for _, s := range Specs {
		if s.MultiInstance != s.DestroyOnClose {
			t.Errorf("%s MultiInstance(%v) 与 DestroyOnClose(%v) 不同步", s.Name, s.MultiInstance, s.DestroyOnClose)
		}
	}
}

// TestGeomKeysUnique 锁定几何 key 唯一（多实例窗口的原始 key 含 <id> 占位符，同样唯一）。
func TestGeomKeysUnique(t *testing.T) {
	seen := make(map[string]string)
	for _, s := range Specs {
		if prev, dup := seen[s.GeomKey]; dup {
			t.Errorf("GeomKey %q 重复：%s 与 %s", s.GeomKey, prev, s.Name)
		}
		seen[s.GeomKey] = s.Name
	}
}

// TestDefaultSizesPositive 锁定默认尺寸齐全。
func TestDefaultSizesPositive(t *testing.T) {
	for _, s := range Specs {
		if s.DefaultW <= 0 || s.DefaultH <= 0 {
			t.Errorf("%s 默认尺寸非法：%d×%d", s.Name, s.DefaultW, s.DefaultH)
		}
	}
}

// TestSpecsUnifiedDefaultSizeTiers 锁定双档统一默认尺寸：
// 紧凑档（720×560）仅含 openQRWindow、openCurlOptWindow；其余全部为常规档（1160×760）。
func TestSpecsUnifiedDefaultSizeTiers(t *testing.T) {
	compact := map[string]bool{
		"openQRWindow":      true,
		"openCurlOptWindow": true,
	}
	for _, s := range Specs {
		wantW, wantH := DefaultChildStandardW, DefaultChildStandardH
		if compact[s.Name] {
			wantW, wantH = DefaultChildCompactW, DefaultChildCompactH
		}
		if s.DefaultW != wantW || s.DefaultH != wantH {
			t.Errorf("%s 默认尺寸 = %d×%d，want %d×%d", s.Name, s.DefaultW, s.DefaultH, wantW, wantH)
		}
		gotW, gotH := DefaultSize(s.Name)
		if gotW != wantW || gotH != wantH {
			t.Errorf("DefaultSize(%q) = %d×%d，want %d×%d", s.Name, gotW, gotH, wantW, wantH)
		}
	}
	if w, h := DefaultSize("openUnknownWindow"); w != DefaultChildStandardW || h != DefaultChildStandardH {
		t.Errorf("DefaultSize(unknown) = %d×%d，want 常规档回退 %d×%d", w, h, DefaultChildStandardW, DefaultChildStandardH)
	}
}

// TestLookupHelpers 锁定按 name / 按 path 两种查表方式。
func TestLookupHelpers(t *testing.T) {
	if s, ok := ByName("openQRWindow"); !ok || s.Path != "/qr" {
		t.Errorf("ByName(openQRWindow) = %v, %v", s, ok)
	}
	if _, ok := ByName("openInterceptWindow"); ok {
		t.Error("ByName(openInterceptWindow) 不应命中（幽灵探测项）")
	}
	if s, ok := ByPath("/ssl"); !ok || s.Name != "openSSLWindow" {
		t.Errorf("ByPath(/ssl) = %v, %v", s, ok)
	}
	if s, ok := ByPath("/rewriteedit"); !ok || s.Name != "openRewriteEditWindow" {
		t.Errorf("ByPath(/rewriteedit) = %v, %v（多实例窗口按基路径可查）", s, ok)
	}
	if _, ok := ByPath("/intercept"); ok {
		t.Error("ByPath(/intercept) 不应命中（路由已删除）")
	}
}

// TestMultiInstanceKeyAndPathConventions 锁定多实例的 key / 路由约定，
// 与 Windows 壳 rewriteeditwindow_windows.go:44-63、bpeditwindow_windows.go:36-59 逐字对齐：
// 空 id = 新建意图 → key 折叠为 __new__、路由无 query；非空 id → ?id=<QueryEscape>。
func TestMultiInstanceKeyAndPathConventions(t *testing.T) {
	re, ok := ByName("openRewriteEditWindow")
	if !ok {
		t.Fatal("ByName(openRewriteEditWindow) 未找到")
	}
	if got := re.GeomKeyFor("r1"); got != "rewriteedit-r1" {
		t.Errorf("rewriteedit GeomKeyFor(r1) = %q", got)
	}
	if got := re.GeomKeyFor(""); got != "rewriteedit-__new__" {
		t.Errorf("rewriteedit GeomKeyFor(\"\") = %q，want __new__ 折叠", got)
	}
	if got := re.PathFor("r1"); got != "/rewriteedit?id=r1" {
		t.Errorf("rewriteedit PathFor(r1) = %q", got)
	}
	if got := re.PathFor("a b"); got != "/rewriteedit?id=a+b" {
		t.Errorf("rewriteedit PathFor(a b) = %q，want QueryEscape", got)
	}
	if got := re.PathFor(""); got != "/rewriteedit" {
		t.Errorf("rewriteedit PathFor(\"\") = %q，want 基路径", got)
	}
	bp, ok := ByName("openBreakpointEditWindow")
	if !ok {
		t.Fatal("ByName(openBreakpointEditWindow) 未找到")
	}
	if got := bp.GeomKeyFor("bp7"); got != "bpedit-bp7" {
		t.Errorf("bpedit GeomKeyFor(bp7) = %q", got)
	}
	if got := bp.GeomKeyFor(""); got != "bpedit-__new__" {
		t.Errorf("bpedit GeomKeyFor(\"\") = %q", got)
	}
	if got := bp.PathFor("bp7"); got != "/bpedit?id=bp7" {
		t.Errorf("bpedit PathFor(bp7) = %q", got)
	}
	// 单实例窗口忽略 id：key / 路由原样返回。
	st, ok := ByName("openSettingsWindow")
	if !ok {
		t.Fatal("ByName(openSettingsWindow) 未找到")
	}
	if got := st.GeomKeyFor("x"); got != "settings-window" {
		t.Errorf("单实例 GeomKeyFor(x) = %q，want 原样", got)
	}
	if got := st.PathFor("x"); got != "/settings" {
		t.Errorf("单实例 PathFor(x) = %q，want 原样", got)
	}
}

// TestBridgeJSDefinesAllInjectableNames 锁定桥注入集：18 个开窗函数
// + 2 个置前 + 5 个子窗自关闭，全部以 window.<名字> = 形式定义、与 Windows Bind 同名。
func TestBridgeJSDefinesAllInjectableNames(t *testing.T) {
	for _, name := range append(append([]string{}, windowsBindSet...), windowsBridgeAliases...) {
		if !strings.Contains(BridgeJS, "window."+name+" =") {
			t.Errorf("BridgeJS 未定义 window.%s", name)
		}
	}
}

// TestBridgeJSExcludes 锁定排除集：窗口控制四函数、退出握手回调、最大化查询、
// 幽灵探测项一律不得出现在桥源码里（探测不到 → 前端走系统标题栏 / 回退路径）。
func TestBridgeJSExcludes(t *testing.T) {
	for _, name := range excludedNames {
		if strings.Contains(BridgeJS, name) {
			t.Errorf("BridgeJS 含被排除的名字：%s", name)
		}
	}
}

// TestBridgeJSGeneratedFromSpecs 锁定「开窗赋值段由 Specs 表驱动」：每个 Spec
// 按其 MultiInstance 形态逐字出现在桥源码里——单实例 window.<名> = openFixed(<名>)、
// 多实例 window.<名> = function (id)，post 第一实参恒为 OPEN_URL、第二实参为
// Spec 名字面量、id 空则折叠为空串。
// 这是工单 #9 缺陷（post 第一实参误写字面量）的根源防线：Specs 加行桥自动跟上，
// 且多实例形态由生成器保证，不存在可漂移的手写副本。
func TestBridgeJSGeneratedFromSpecs(t *testing.T) {
	for _, s := range Specs {
		var want string
		if s.MultiInstance {
			want = "window." + s.Name + " = function (id) { return post(OPEN_URL, '" + s.Name + "', id || ''); };"
		} else {
			want = "window." + s.Name + " = openFixed('" + s.Name + "');"
		}
		if !strings.Contains(BridgeJS, want) {
			t.Errorf("BridgeJS 缺少 Specs 驱动的赋值行（MultiInstance=%v）：\n%s", s.MultiInstance, want)
		}
	}
}

// TestBridgeJSPostTargetsAreEndpoints 锁定 post 调用的第一实参恒为端点 URL 常量
// （mac-parity 工单 #9 Spike/冒烟发现的真实缺陷）：多实例开窗函数曾把字面量
// 'open' 当 post 的 URL 实参传（正确形态是 post(OPEN_URL, '<Spec.Name>', id)），
// 请求落到不存在的相对路径 open → 404，而 post 吞掉一切响应照常 return true——
// 前端 typeof 探测到函数、调用也拿到 true，窗口却永远开不出来（bpedit /
// rewriteedit 全灭、单例窗口全好，且桥不消费响应，日志毫无痕迹，极难排查）。
// 本测试锁定三件事：post( 后不得跟字符串字面量；三个端点常量都出现在 post(
// 调用里；多实例两个开窗函数逐字为 post(OPEN_URL, '<Spec.Name>', …) 形态。
func TestBridgeJSPostTargetsAreEndpoints(t *testing.T) {
	if i := strings.Index(BridgeJS, "post('"); i >= 0 {
		end := i + 60
		if end > len(BridgeJS) {
			end = len(BridgeJS)
		}
		t.Errorf("BridgeJS 出现 post('<字面量>')——post 的第一实参必须是端点 URL 常量（OPEN_URL/ACTIVATE_URL/CLOSE_URL）：\n…%s…", BridgeJS[i:end])
	}
	for _, frag := range []string{"post(OPEN_URL", "post(ACTIVATE_URL", "post(CLOSE_URL"} {
		if !strings.Contains(BridgeJS, frag) {
			t.Errorf("BridgeJS 缺少 %s… 调用形态", frag)
		}
	}
	for _, name := range []string{"openRewriteEditWindow", "openBreakpointEditWindow"} {
		frag := "post(OPEN_URL, '" + name + "'"
		if !strings.Contains(BridgeJS, frag) {
			t.Errorf("多实例开窗函数 %s 未按 post(OPEN_URL, '%s', id) 形态发请求（多实例窗口将开不出来）", name, name)
		}
	}
}

// TestBridgeJSShape 锁定桥的关键形态：token 占位符、本窗身份占位符、
// 同步 return true / 内部 catch 返回 false、JSON body {name,id}、端点与 token 头常量一致。
func TestBridgeJSShape(t *testing.T) {
	for _, frag := range []string{
		TokenPlaceholder,
		SelfNamePlaceholder,
		SelfIDPlaceholder,
		"return true",
		"return false",
		"catch",
		"JSON.stringify",
		TokenHeader,
		WindowOpenURL,
		WindowCloseURL,
		WindowActivateURL,
	} {
		if !strings.Contains(BridgeJS, frag) {
			t.Errorf("BridgeJS 缺少关键片段：%q", frag)
		}
	}
}

// TestRenderBridgeFillsPlaceholders 锁定填充 helper：三占位符全部替换、无残留。
func TestRenderBridgeFillsPlaceholders(t *testing.T) {
	out := RenderBridge("tok-123", "openSettingsWindow", "")
	for _, frag := range []string{"tok-123", "openSettingsWindow"} {
		if !strings.Contains(out, frag) {
			t.Errorf("RenderBridge 结果缺少 %q", frag)
		}
	}
	if strings.Contains(out, "__QING_SHELL_") {
		t.Error("RenderBridge 结果残留占位符")
	}
	out2 := RenderBridge("t", "openRewriteEditWindow", "r9")
	if !strings.Contains(out2, "r9") {
		t.Error("RenderBridge 未填充多实例 id")
	}
}

// TestCapsWindowsProjection 锁定 caps 投影：数量与顺序 = Specs 表序；json
// 键集恰为 caps 契约的 7 个字段（uisrv caps 响应与 paritydump 比对结构的
// shape 镜像基准，键集变化必须三处同步——见 projection.go 文件头）。
func TestCapsWindowsProjection(t *testing.T) {
	caps := CapsWindows()
	if len(caps) != len(Specs) {
		t.Fatalf("CapsWindows 数量 = %d，Specs = %d", len(caps), len(Specs))
	}
	for i, c := range caps {
		if c.Name != Specs[i].Name || c.Path != Specs[i].Path || c.GeomKey != Specs[i].GeomKey {
			t.Errorf("CapsWindows[%d] 与 Specs[%d] 漂移：%q vs %q", i, i, c.Name, Specs[i].Name)
		}
		if c.DefaultW != Specs[i].DefaultW || c.DefaultH != Specs[i].DefaultH ||
			c.MultiInstance != Specs[i].MultiInstance || c.DestroyOnClose != Specs[i].DestroyOnClose {
			t.Errorf("CapsWindows[%s] 字段与 Specs 漂移", c.Name)
		}
	}
	// json 键集锁定：恰为 7 个契约键（无 title——刻意不进 caps，见 projection.go）。
	raw, err := json.Marshal(caps[0])
	if err != nil {
		t.Fatalf("投影序列化失败：%v", err)
	}
	var keys map[string]any
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatalf("投影 JSON 解析失败：%v", err)
	}
	wantKeys := []string{"name", "path", "geomKey", "defaultW", "defaultH", "multiInstance", "destroyOnClose"}
	if len(keys) != len(wantKeys) {
		t.Errorf("caps 投影键数 = %d，want %d：%v", len(keys), len(wantKeys), keys)
	}
	for _, k := range wantKeys {
		if _, ok := keys[k]; !ok {
			t.Errorf("caps 投影缺契约键 %q", k)
		}
	}
}

// TestOpsNames 锁定 Ops 能力位单一源：顺序即 caps 响应 ops 字段的契约顺序
// （uisrv 契约测试逐位按序锁定），paritydump wantOps 由此构造。
func TestOpsNames(t *testing.T) {
	got := OpsNames()
	want := []string{"open", "close", "activate", "finishClose"}
	if len(got) != len(want) {
		t.Fatalf("OpsNames = %v，want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("OpsNames[%d] = %q，want %q（顺序即契约，不得重排）", i, got[i], want[i])
		}
	}
}

// TestOpsSignature 用一个全函数适配器锁死 Ops 接口形态（#7 winmgr 与 #8 mac 壳实现它）。
type recordOps struct {
	opens, activates map[string]string
	closed           []string
	finished         bool
}

func (r *recordOps) Open(name, id string) bool {
	if r.opens == nil {
		r.opens = map[string]string{}
	}
	r.opens[name] = id
	return true
}

func (r *recordOps) Close(name, id string) {
	r.closed = append(r.closed, name+"/"+id)
}

func (r *recordOps) Activate(name, id string) bool {
	if r.activates == nil {
		r.activates = map[string]string{}
	}
	r.activates[name] = id
	return true
}

func (r *recordOps) FinishClose() {
	r.finished = true
}

func TestOpsSignature(t *testing.T) {
	var ops Ops = &recordOps{}
	if !ops.Open("openSettingsWindow", "") {
		t.Error("Open 应返回 bool")
	}
	ops.Close("openSettingsWindow", "")
	if !ops.Activate("openBreakpointExecWindow", "") {
		t.Error("Activate 应返回 bool")
	}
	ops.FinishClose()
}

func TestSpecsLocalizedTitle(t *testing.T) {
	for _, s := range Specs {
		if s.TitleKey == "" {
			t.Errorf("%s 缺少 TitleKey", s.Name)
			continue
		}
		zh := s.LocalizedTitle("zh-CN")
		if zh != s.Title {
			t.Errorf("%s zh-CN title = %q, want %q", s.Name, zh, s.Title)
		}
		for _, loc := range []string{"zh-TW", "en", "ja", "ko"} {
			got := s.LocalizedTitle(loc)
			if got == "" || got == s.TitleKey {
				t.Errorf("%s %s title 无效: %q", s.Name, loc, got)
			}
		}
		if en := s.LocalizedTitle("en"); en == s.Title {
			t.Errorf("%s en title 未翻译: %q", s.Name, en)
		}
	}
}
