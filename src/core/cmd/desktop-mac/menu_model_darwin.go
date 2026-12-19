//go:build darwin

package main

import (
	"fmt"
	"sync"

	"qing/core/internal/shellapi"
	"qing/core/internal/uisrv"
)

// AppKit 修饰键位掩码与功能键 Unicode 码点（NSEventModifierFlag* / NSF*FunctionKey）。
const (
	macModShift   = uint(1 << 17)
	macModControl = uint(1 << 18)
	macModOption  = uint(1 << 19)
	macModCommand = uint(1 << 20)
)

func macFKey(n int) string {
	return string(rune(0xF704 + n - 1))
}

// macMenuSlot 标识动态重建的 NSMenu 槽位（menuNeedsUpdate: 按指针查表，仅重建被打开的菜单）。
type macMenuSlot int

const (
	slotNone macMenuSlot = iota
	slotApp
	slotFile
	slotRecentFiles
	slotEdit
	slotView
	slotTools
	slotDebug
	slotRuleMirror
	slotRuleGateway
	slotRuleRewrite
	slotRuleBreakpoint
	slotRuleScript
	slotRuleReverseProxy
	slotRuleThrottle
	slotRuleHosts
	slotProxy
	slotUpstream
	slotCert
	slotWindow
	slotHelp
)

// macMenuRole 标识需交给 NSApp 托管的系统菜单角色。
type macMenuRole int

const (
	macMenuRoleNone macMenuRole = iota
	macMenuRoleServices
	macMenuRoleWindows
	macMenuRoleHelp
)

// macMenuAction 描述一次自定义菜单项点击的派发语义。
type macMenuAction struct {
	Kind       string // "js" | "open_window" | "close_active_or_tab" | "quit"
	ID         string
	Arg        string
	RevealMain bool
}

// macMenuItemModel 是平台无关（纯 Go 可测）的 NSMenuItem 声明模型。
type macMenuItemModel struct {
	Title             string
	Separator         bool
	Enabled           bool
	Checked           bool
	GreenDot          bool
	ToolTip           string
	KeyEquivalent     string
	Modifiers         uint
	Selector          string
	TargetApp         bool
	Action            macMenuAction
	Submenu           []macMenuItemModel
	SubmenuSlot       macMenuSlot
	SubmenuAutoEnable bool
	SubmenuRole       macMenuRole
}

// macMenuStateView 是 macMenuStateStore 的只读快照。
type macMenuStateView struct {
	UI                  shellapi.MenuUIState
	SysProxyActual      bool
	SysProxyActualKnown bool
	DocsAvailable       bool
	DocsReason          string
}

// macMenuStateStore 线程安全地缓存前端上报的 UI 状态与异步探测的系统状态，
// 实现 shellapi.MenuStateOps；menuNeedsUpdate: 只读此内存快照，零阻塞 I/O。
type macMenuStateStore struct {
	mu                  sync.RWMutex
	ui                  shellapi.MenuUIState
	sysProxyActual      bool
	sysProxyActualKnown bool
	docsAvailable       bool
	docsReason          string
}

var _ shellapi.MenuStateOps = (*macMenuStateStore)(nil)

func newMacMenuStateStore() *macMenuStateStore {
	return &macMenuStateStore{
		ui: shellapi.MenuUIState{
			Layout: "horizontal",
		},
		docsReason: "正在检查文档目录",
	}
}

func (s *macMenuStateStore) UpdateMenuUIState(st shellapi.MenuUIState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := st
	if st.SysProxyOn != nil {
		v := *st.SysProxyOn
		copied.SysProxyOn = &v
	}
	if len(st.RecentFiles) > 0 {
		copied.RecentFiles = make([]shellapi.RecentFileItem, len(st.RecentFiles))
		copy(copied.RecentFiles, st.RecentFiles)
	} else {
		copied.RecentFiles = nil
	}
	s.ui = copied
}

func (s *macMenuStateStore) SetSysProxyActual(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sysProxyActual = on
	s.sysProxyActualKnown = true
}

func (s *macMenuStateStore) SetDocsStatus(available bool, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.docsAvailable = available
	s.docsReason = reason
}

func (s *macMenuStateStore) Snapshot() macMenuStateView {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ui := s.ui
	if s.ui.SysProxyOn != nil {
		v := *s.ui.SysProxyOn
		ui.SysProxyOn = &v
	}
	if len(s.ui.RecentFiles) > 0 {
		ui.RecentFiles = make([]shellapi.RecentFileItem, len(s.ui.RecentFiles))
		copy(ui.RecentFiles, s.ui.RecentFiles)
	}
	return macMenuStateView{
		UI:                  ui,
		SysProxyActual:      s.sysProxyActual,
		SysProxyActualKnown: s.sysProxyActualKnown,
		DocsAvailable:       s.docsAvailable,
		DocsReason:          s.docsReason,
	}
}

func (v macMenuStateView) effectiveSysProxyOn(cfgFallback bool) bool {
	if v.SysProxyActualKnown {
		return v.SysProxyActual
	}
	if v.UI.SysProxyOn != nil {
		return *v.UI.SysProxyOn
	}
	return cfgFallback
}

// ---------- 辅助构造函数 ----------

func menuSep() macMenuItemModel {
	return macMenuItemModel{Separator: true}
}

func menuJSItem(title, key string, mods uint, id, arg string, revealMain bool) macMenuItemModel {
	return macMenuItemModel{
		Title:         title,
		Enabled:       true,
		KeyEquivalent: key,
		Modifiers:     mods,
		Action:        macMenuAction{Kind: "js", ID: id, Arg: arg, RevealMain: revealMain},
	}
}

func menuWinItem(title, key string, mods uint, winName string) macMenuItemModel {
	return macMenuItemModel{
		Title:         title,
		Enabled:       true,
		KeyEquivalent: key,
		Modifiers:     mods,
		Action:        macMenuAction{Kind: "open_window", ID: winName},
	}
}

func menuDisabledItem(title, key string, mods uint, tooltip string) macMenuItemModel {
	return macMenuItemModel{
		Title:         title,
		Enabled:       false,
		ToolTip:       tooltip,
		KeyEquivalent: key,
		Modifiers:     mods,
	}
}

func menuResponderItem(title, key string, mods uint, selector string, targetApp bool) macMenuItemModel {
	return macMenuItemModel{
		Title:         title,
		Enabled:       true,
		KeyEquivalent: key,
		Modifiers:     mods,
		Selector:      selector,
		TargetApp:     targetApp,
	}
}

// ---------- 规则引擎元信息 ----------

type macRuleEngineMeta struct {
	kind       string
	label      string
	slot       macMenuSlot
	toggleKey  string
	toggleMods uint
}

var macRuleEngines = []macRuleEngineMeta{
	{kind: "mirror", label: "镜像", slot: slotRuleMirror, toggleKey: "m", toggleMods: macModShift | macModCommand},
	{kind: "gateway", label: "网关", slot: slotRuleGateway, toggleKey: "g", toggleMods: macModShift | macModCommand},
	{kind: "rewrite", label: "重写", slot: slotRuleRewrite, toggleKey: "k", toggleMods: macModShift | macModCommand},
	{kind: "breakpoint", label: "断点", slot: slotRuleBreakpoint, toggleKey: "b", toggleMods: macModShift | macModCommand},
	{kind: "script", label: "脚本", slot: slotRuleScript, toggleKey: "p", toggleMods: macModShift | macModOption | macModCommand},
	{kind: "reverseproxy", label: "反向代理", slot: slotRuleReverseProxy},
	{kind: "throttle", label: "网络限制", slot: slotRuleThrottle, toggleKey: "j", toggleMods: macModShift | macModCommand},
	{kind: "hosts", label: "Hosts 管理", slot: slotRuleHosts},
}

func ruleMetaBySlot(slot macMenuSlot) (macRuleEngineMeta, bool) {
	for _, m := range macRuleEngines {
		if m.slot == slot {
			return m, true
		}
	}
	return macRuleEngineMeta{}, false
}

// ---------- 编解码二级菜单（与 menubar_upstream.js:9-39 CODEC_SUB 逐项对齐）----------

type codecEntry struct {
	id    string
	title string
}

type codecGroup struct {
	op    string
	title string
	items []codecEntry
}

var macCodecGroups = []codecGroup{
	{
		op: "decode", title: "解码",
		items: []codecEntry{
			{"base64", "Base64"}, {"url", "URL"}, {"hex", "Hex"},
			{"html", "HTML 实体"}, {"unicode", "Unicode 转义"},
			{"jwt", "JWT"}, {"qrcode", "二维码内容"},
		},
	},
	{
		op: "encode", title: "编码",
		items: []codecEntry{
			{"base64", "Base64"}, {"url", "URL"}, {"hex", "Hex"},
			{"html", "HTML 实体"}, {"unicode", "Unicode 转义"},
		},
	},
	{
		op: "hash", title: "Hash",
		items: []codecEntry{
			{"md5", "MD5"}, {"sha1", "SHA-1"}, {"sha224", "SHA-224"},
			{"sha256", "SHA-256"}, {"sha384", "SHA-384"}, {"sha512", "SHA-512"},
			{"sha512_224", "SHA-512/224"}, {"sha512_256", "SHA-512/256"},
		},
	},
	{
		op: "hmac", title: "HMAC",
		items: []codecEntry{
			{"md5", "MD5"}, {"sha1", "SHA-1"}, {"sha224", "SHA-224"},
			{"sha256", "SHA-256"}, {"sha384", "SHA-384"}, {"sha512", "SHA-512"},
			{"sha512_224", "SHA-512/224"}, {"sha512_256", "SHA-512/256"},
		},
	},
	{
		op: "encrypt", title: "加密",
		items: []codecEntry{{"aes", "AES"}, {"des", "DES"}, {"3des", "3DES"}},
	},
	{
		op: "decrypt", title: "解密",
		items: []codecEntry{{"aes", "AES"}, {"des", "DES"}, {"3des", "3DES"}},
	},
	{
		op: "view", title: "视图",
		items: []codecEntry{
			{"json_fmt", "JSON 格式化"}, {"json_esc", "JSON 转义"},
			{"json_unesc", "JSON 反转义"}, {"xml_fmt", "XML 格式化"},
			{"url_params", "URL 参数视图"}, {"ts", "时间戳转换"},
		},
	},
}

// ---------- 10 个顶层菜单构建 ----------

// buildTopLevelMacMenuModel 生成完整的 10 个 Apple HIG 顶部中文菜单模型。
func buildTopLevelMacMenuModel(st macMenuStateView, kernel uisrv.MenuKernelSnapshot, childFocused bool) []macMenuItemModel {
	return []macMenuItemModel{
		{Title: "qing", Enabled: true, SubmenuSlot: slotApp, Submenu: buildAppMenuItems()},
		{Title: "文件", Enabled: true, SubmenuSlot: slotFile, Submenu: buildFileMenuItems(st, childFocused)},
		{Title: "编辑", Enabled: true, SubmenuSlot: slotEdit, SubmenuAutoEnable: true, Submenu: buildEditMenuItems()},
		{Title: "视图", Enabled: true, SubmenuSlot: slotView, Submenu: buildViewMenuItems(st)},
		{Title: "工具", Enabled: true, SubmenuSlot: slotTools, Submenu: buildToolsMenuItems()},
		{Title: "调试", Enabled: true, SubmenuSlot: slotDebug, Submenu: buildDebugMenuItems(st, kernel)},
		{Title: "代理", Enabled: true, SubmenuSlot: slotProxy, Submenu: buildProxyMenuItems(st, kernel)},
		{Title: "证书", Enabled: true, SubmenuSlot: slotCert, Submenu: buildCertMenuItems()},
		{Title: "窗口", Enabled: true, SubmenuSlot: slotWindow, SubmenuAutoEnable: true, SubmenuRole: macMenuRoleWindows, Submenu: buildWindowMenuItems()},
		{Title: "帮助", Enabled: true, SubmenuSlot: slotHelp, SubmenuRole: macMenuRoleHelp, Submenu: buildHelpMenuItems(st)},
	}
}

func buildAppMenuItems() []macMenuItemModel {
	return []macMenuItemModel{
		menuJSItem("关于 qing", "", 0, "help.about", "", true),
		menuJSItem("检查更新…", "", 0, "help.checkUpdate", "", true),
		menuSep(),
		menuWinItem("设置…", ",", macModCommand, "openSettingsWindow"),
		menuSep(),
		{Title: "服务", Enabled: true, SubmenuRole: macMenuRoleServices},
		menuSep(),
		menuResponderItem("隐藏 qing", "h", macModCommand, "hide:", true),
		menuResponderItem("隐藏其他", "h", macModOption|macModCommand, "hideOtherApplications:", true),
		menuResponderItem("显示全部", "", 0, "unhideAllApplications:", true),
		menuSep(),
		menuResponderItem("退出 qing", "q", macModCommand, "terminate:", true),
	}
}

func buildFileMenuItems(st macMenuStateView, childFocused bool) []macMenuItemModel {
	closeTitle := "关闭标签页"
	if childFocused {
		closeTitle = "关闭窗口"
	}
	return []macMenuItemModel{
		menuJSItem("新建HTTP", "t", macModCommand, "file.newHttp", "", true),
		menuJSItem("新建HTTP报文", "", 0, "file.newRaw", "", true),
		menuDisabledItem("新建WebSocket", "", 0, "当前请求编辑器只支持发送 HTTP/HTTPS，尚不支持新建 WebSocket 连接"),
		menuSep(),
		menuJSItem("打开文件", "o", macModCommand, "file.open", "", true),
		{Title: "打开最近", Enabled: true, SubmenuSlot: slotRecentFiles, Submenu: buildRecentFilesMenuItems(st.UI.RecentFiles)},
		menuJSItem("从剪贴板打开", "o", macModShift|macModCommand, "file.openClipboard", "", true),
		menuSep(),
		{
			Title:         closeTitle,
			Enabled:       true,
			KeyEquivalent: "w",
			Modifiers:     macModCommand,
			Action:        macMenuAction{Kind: "close_active_or_tab"},
		},
		menuJSItem("关闭全部Tab", "w", macModShift|macModCommand, "file.closeAllTabs", "", true),
	}
}

func buildRecentFilesMenuItems(files []shellapi.RecentFileItem) []macMenuItemModel {
	if len(files) == 0 {
		return []macMenuItemModel{
			menuDisabledItem("（暂无记录）", "", 0, ""),
			menuJSItem("清除", "", 0, "file.openRecent", "__clear", false),
		}
	}
	out := make([]macMenuItemModel, 0, len(files)+2)
	for i, f := range files {
		title := f.Name
		if title == "" {
			title = f.Path
		}
		if f.Abs {
			out = append(out, menuJSItem(title, "", 0, "file.openRecent", fmt.Sprintf("f%d", i), true))
		} else {
			out = append(out, menuDisabledItem(title, "", 0, "这条记录没有可用的文件路径；请使用「打开文件」重新选择"))
		}
	}
	out = append(out, menuSep())
	out = append(out, menuJSItem("清除", "", 0, "file.openRecent", "__clear", false))
	return out
}

func buildEditMenuItems() []macMenuItemModel {
	return []macMenuItemModel{
		menuResponderItem("撤销", "z", macModCommand, "undo:", false),
		menuResponderItem("重做", "z", macModShift|macModCommand, "redo:", false),
		menuSep(),
		menuResponderItem("剪切", "x", macModCommand, "cut:", false),
		menuResponderItem("拷贝", "c", macModCommand, "copy:", false),
		menuResponderItem("粘贴", "v", macModCommand, "paste:", false),
		menuResponderItem("删除", "", 0, "delete:", false),
		menuResponderItem("全选", "a", macModCommand, "selectAll:", false),
	}
}

func buildViewMenuItems(st macMenuStateView) []macMenuItemModel {
	sidebarTitle := "展开侧边栏"
	if st.UI.SidebarOpen {
		sidebarTitle = "收起侧边栏"
	}
	layoutTitle := "垂直布局"
	if st.UI.Layout == "vertical" {
		layoutTitle = "水平布局"
	}
	zenItem := menuJSItem("禅模式", macFKey(11), 0, "view.toggleZen", "", true)
	zenItem.Checked = st.UI.Zen

	return []macMenuItemModel{
		menuJSItem("工作台", macFKey(1), 0, "view.workbench", "", true),
		menuJSItem("集合", macFKey(2), 0, "view.collections", "", true),
		menuJSItem("环境变量", macFKey(3), 0, "view.envs", "", true),
		menuJSItem("历史", macFKey(4), 0, "view.history", "", true),
		menuDisabledItem("设备", "", 0, "当前版本只有只读设备列表，没有独立设备面板"),
		menuWinItem("工具箱", macFKey(6), 0, "openCodecWindow"),
		menuSep(),
		menuJSItem(sidebarTitle, "[", macModShift|macModCommand, "view.toggleSidebar", "", true),
		menuJSItem(layoutTitle, "]", macModShift|macModCommand, "view.toggleLayout", "", true),
		zenItem,
		menuSep(),
		menuDisabledItem("自定义快捷栏", "", 0, "当前版本没有自定义快捷栏（工具条图标自定义），暂不支持"),
		menuWinItem("自定义快捷键", "", 0, "openShortcutsWindow"),
		menuSep(),
		menuJSItem("放大", "=", macModCommand, "view.zoomIn", "", true),
		menuJSItem("缩小", "-", macModCommand, "view.zoomOut", "", true),
		menuJSItem("重置缩放", "0", macModCommand, "view.zoomReset", "", true),
	}
}

func buildToolsMenuItems() []macMenuItemModel {
	items := []macMenuItemModel{
		menuJSItem("命令面板", "p", macModShift|macModCommand, "tools.palette", "", true),
		menuSep(),
		menuWinItem("代理终端", "", 0, "openTerminalWindow"),
		menuJSItem("脚本环境", "", 0, "tools.scriptEnv", "", true),
		menuWinItem("MCP", "", 0, "openMcpWindow"),
		menuWinItem("cURL选项", "", 0, "openCurlOptWindow"),
		menuSep(),
		menuDisabledItem("gRPC", "", 0, "当前版本没有 gRPC 协议栈（HTTP/2 帧级解析），暂不支持"),
		menuDisabledItem("Protobuf", "", 0, "当前版本没有 .proto 编译与解码面板，暂不支持"),
		menuSep(),
		menuJSItem("访问令牌", "", 0, "tools.accessToken", "", true),
		menuSep(),
	}
	for _, grp := range macCodecGroups {
		sub := make([]macMenuItemModel, 0, len(grp.items))
		for _, ent := range grp.items {
			sub = append(sub, menuJSItem(ent.title, "", 0, "tools.codec", grp.op+":"+ent.id, false))
		}
		items = append(items, macMenuItemModel{
			Title:   grp.title,
			Enabled: true,
			Submenu: sub,
		})
	}
	items = append(items,
		menuSep(),
		menuJSItem("时间戳", "", 0, "tools.devtools", "ts", false),
		menuJSItem("UUID", "", 0, "tools.devtools", "uuid", false),
		menuJSItem("正则表达式", "", 0, "tools.devtools", "regex", false),
		menuWinItem("二维码", "", 0, "openQRWindow"),
		menuWinItem("IP查询", "", 0, "openIPQueryWindow"),
	)
	return items
}

func buildDebugMenuItems(st macMenuStateView, kernel uisrv.MenuKernelSnapshot) []macMenuItemModel {
	runItem := menuJSItem("运行", "g", macModCommand, "debug.run", "", false)
	runItem.Checked = kernel.Capturing

	turboItem := menuJSItem("极速模式", macFKey(9), 0, "debug.turbo", "", false)
	turboItem.Checked = st.UI.Turbo

	incognitoItem := menuJSItem("无痕模式", macFKey(10), 0, "debug.incognito", "", false)
	incognitoItem.Checked = kernel.Incognito

	engineSub := func(kind string) macMenuItemModel {
		for _, meta := range macRuleEngines {
			if meta.kind != kind {
				continue
			}
			eng := kernel.Engines[kind]
			return macMenuItemModel{
				Title:       meta.label,
				Enabled:     true,
				GreenDot:    eng.Enabled,
				SubmenuSlot: meta.slot,
				Submenu:     buildRuleSubmenuItems(meta, eng),
			}
		}
		return macMenuItemModel{}
	}

	acSub := []macMenuItemModel{
		menuJSItem("打开设置（代理认证与来源限制）", "", 0, "debug.accessControl", "__goto", false),
		menuDisabledItem("启用代理认证与来源限制", "", 0, "请打开设置分别配置代理认证和来源限制；此处没有统一开关"),
	}

	syncItem := menuDisabledItem("协同控制", "", 0, "当前版本没有设备协同控制开关")
	syncItem.Checked = true
	discItem := menuDisabledItem("设备发现", "", 0, "当前版本没有设备发现开关")
	discItem.Checked = true
	deviceSub := []macMenuItemModel{
		menuJSItem("设备二维码", "", 0, "debug.device", "__qr", true),
		syncItem,
		discItem,
	}

	return []macMenuItemModel{
		runItem,
		menuWinItem("SSL代理", "p", macModOption|macModCommand, "openSSLWindow"),
		menuSep(),
		engineSub("mirror"),
		engineSub("gateway"),
		engineSub("rewrite"),
		engineSub("breakpoint"),
		engineSub("script"),
		menuSep(),
		engineSub("reverseproxy"),
		{Title: "访问控制", Enabled: true, Submenu: acSub},
		engineSub("throttle"),
		engineSub("hosts"),
		menuDisabledItem("报告服务器", "", 0, "报告服务器当前版本未实现（需把 HAR 主动 POST 到用户自建服务）"),
		menuSep(),
		{Title: "设备", Enabled: true, Submenu: deviceSub},
		menuDisabledItem("DNS缓存", "", 0, "qing 的 DNS 解析走系统解析器、无独立缓存层，此开关收益接近零"),
		turboItem,
		incognitoItem,
	}
}

func ruleItemDisplayTitle(rl uisrv.MenuRuleItem, idx int) string {
	if rl.Name != "" {
		return rl.Name
	}
	return fmt.Sprintf("规则%d", idx+1)
}

func buildRuleSubmenuItems(meta macRuleEngineMeta, eng uisrv.MenuRuleEngineSnapshot) []macMenuItemModel {
	toggleTitle := "启用"
	if eng.Enabled {
		toggleTitle = "禁用"
	}
	locked := !eng.Enabled
	lockedTip := meta.label + "总开关已禁用，请先启用"

	out := []macMenuItemModel{
		menuJSItem(toggleTitle, meta.toggleKey, meta.toggleMods, "debug.rule", meta.kind+"|__toggle", false),
		menuSep(),
	}

	n := 0
	if eng.HasFolders {
		folderSet := make(map[string]struct{}, len(eng.Folders))
		for _, f := range eng.Folders {
			folderSet[f] = struct{}{}
		}
		for _, f := range eng.Folders {
			n++
			var children []macMenuItemModel
			ri := 0
			for _, rl := range eng.Items {
				if rl.Folder != f {
					continue
				}
				item := menuJSItem(ruleItemDisplayTitle(rl, ri), "", 0, "debug.rule", meta.kind+"|"+rl.ID, false)
				item.Checked = rl.Enabled
				if locked {
					item.Enabled = false
					item.ToolTip = lockedTip
				}
				children = append(children, item)
				ri++
			}
			if len(children) == 0 {
				children = []macMenuItemModel{menuDisabledItem("（该文件夹为空）", "", 0, "")}
			}
			row := macMenuItemModel{
				Title:   fmt.Sprintf("规则%d: %s", n, f),
				Enabled: !locked,
				Submenu: children,
			}
			if locked {
				row.ToolTip = lockedTip
			}
			out = append(out, row)
		}
		for i, rl := range eng.Items {
			if rl.Folder != "" {
				if _, inFolder := folderSet[rl.Folder]; inFolder {
					continue
				}
			}
			n++
			item := menuJSItem(fmt.Sprintf("规则%d: %s", n, ruleItemDisplayTitle(rl, i)), "", 0, "debug.rule", meta.kind+"|"+rl.ID, false)
			item.Checked = rl.Enabled
			if locked {
				item.Enabled = false
				item.ToolTip = lockedTip
			}
			out = append(out, item)
		}
	} else {
		for i, rl := range eng.Items {
			n++
			item := menuJSItem(fmt.Sprintf("规则%d: %s", n, ruleItemDisplayTitle(rl, i)), "", 0, "debug.rule", meta.kind+"|"+rl.ID, false)
			item.Checked = rl.Enabled
			if locked {
				item.Enabled = false
				item.ToolTip = lockedTip
			}
			out = append(out, item)
		}
	}
	if n == 0 {
		out = append(out, menuDisabledItem("（暂无规则）", "", 0, ""))
	}

	out = append(out,
		menuSep(),
		menuJSItem("添加规则", "", 0, "debug.rule", meta.kind+"|__add", false),
		menuJSItem("管理规则", "", 0, "debug.rule", meta.kind+"|__manage", false),
	)
	return out
}

func buildProxyMenuItems(st macMenuStateView, kernel uisrv.MenuKernelSnapshot) []macMenuItemModel {
	sysProxyItem := menuJSItem("系统代理", macFKey(12), 0, "proxy.sysProxy", "", false)
	sysProxyItem.Checked = st.effectiveSysProxyOn(kernel.SystemProxyCfg)

	autoDebugItem := menuJSItem("自动启用", "", 0, "proxy.autoDebug", "", false)
	autoDebugItem.Checked = kernel.AutoDebug

	webItem := menuJSItem("Web代理", "", 0, "proxy.type", "http", false)
	webItem.Checked = kernel.ProxyType != "socks5"

	socksItem := menuJSItem("Socks代理", "", 0, "proxy.type", "socks5", false)
	socksItem.Checked = kernel.ProxyType == "socks5"

	ruleNum := kernel.SysProxyRule
	if ruleNum < 1 || ruleNum > 3 {
		ruleNum = 1
	}
	r1 := menuJSItem("ip:port", "", 0, "proxy.rule", "r1", false)
	r1.Checked = ruleNum == 1
	r2 := menuJSItem("http=http://ip:port;https=http://ip:port", "", 0, "proxy.rule", "r2", false)
	r2.Checked = ruleNum == 2
	r3 := menuJSItem("http=ip:port;https=ip:port", "", 0, "proxy.rule", "r3", false)
	r3.Checked = ruleNum == 3

	loopItem := menuJSItem("配置回环", "", 0, "proxy.loopback", "", false)
	loopItem.Checked = kernel.SysProxyLoopback

	return []macMenuItemModel{
		sysProxyItem,
		autoDebugItem,
		menuSep(),
		menuJSItem("修改端口号", "", 0, "proxy.editPort", "", true),
		menuSep(),
		webItem,
		socksItem,
		menuSep(),
		{Title: "代理规则", Enabled: true, Submenu: []macMenuItemModel{r1, r2, r3}},
		loopItem,
		menuSep(),
		{Title: "二级代理", Enabled: true, SubmenuSlot: slotUpstream, Submenu: buildUpstreamMenuItems(kernel.Upstream)},
	}
}

func buildUpstreamMenuItems(up uisrv.MenuUpstreamSnapshot) []macMenuItemModel {
	noneItem := menuJSItem("不使用", "", 0, "proxy.upstream", "__none", false)
	noneItem.Checked = !up.Enabled
	out := []macMenuItemModel{noneItem}

	for i, p := range up.Presets {
		title := p.Name
		if title == "" {
			title = p.URL
		}
		if title == "" {
			title = fmt.Sprintf("规则%d", i+1)
		}
		it := menuJSItem(title, "", 0, "proxy.upstream", "__preset:"+p.ID, false)
		it.Checked = up.Enabled && p.Active
		out = append(out, it)
	}
	if up.Status == "degraded" || up.Status == "failed" {
		out = append(out, menuJSItem("立即重连检测", "", 0, "proxy.upstream", "__retry", false))
	}
	out = append(out,
		menuJSItem("添加规则", "", 0, "proxy.upstream", "__add", false),
		menuJSItem("管理规则", "", 0, "proxy.upstream", "__manage", false),
	)
	return out
}

func buildCertMenuItems() []macMenuItemModel {
	exportSub := []macMenuItemModel{
		menuJSItem("导出CA公钥证书(.crt)", "", 0, "cert.export", "crt", false),
		menuJSItem("导出CA公钥证书(.pem)", "", 0, "cert.export", "pem", false),
		menuJSItem("导出CA公钥证书(.0)", "", 0, "cert.export", "zero", false),
		menuSep(),
		menuJSItem("导出CA证书(.p12)", "", 0, "cert.export", "p12", false),
	}
	return []macMenuItemModel{
		menuJSItem("管理CA证书", "", 0, "cert.manage", "", true),
		menuSep(),
		menuJSItem("安装CA证书到本机", "", 0, "cert.installLocal", "", true),
		menuJSItem("安装CA证书到Android设备", "", 0, "cert.installAndroid", "", true),
		menuJSItem("安装CA证书到iOS设备", "", 0, "cert.installIOS", "", true),
		menuJSItem("安装CA证书到Firefox浏览器", "", 0, "cert.installFirefox", "", true),
		menuJSItem("安装CA证书到Java VM", "", 0, "cert.installJavaVM", "", true),
		menuSep(),
		{Title: "导出CA证书", Enabled: true, Submenu: exportSub},
		menuSep(),
		menuWinItem("SSL证书", "", 0, "openSSLWindow"),
	}
}

func buildWindowMenuItems() []macMenuItemModel {
	return []macMenuItemModel{
		menuResponderItem("最小化", "m", macModCommand, "performMiniaturize:", false),
		menuResponderItem("缩放", "", 0, "performZoom:", false),
		menuSep(),
		menuResponderItem("前置全部窗口", "", 0, "arrangeInFront:", false),
	}
}

func buildHelpMenuItems(st macMenuStateView) []macMenuItemModel {
	var docsItem macMenuItemModel
	if st.DocsAvailable {
		docsItem = menuJSItem("文档", "", 0, "help.docs", "", true)
	} else {
		reason := st.DocsReason
		if reason == "" {
			reason = "正在检查文档目录"
		}
		docsItem = menuDisabledItem("文档", "", 0, reason)
	}
	return []macMenuItemModel{
		menuWinItem("快捷键", "", 0, "openShortcutsWindow"),
		docsItem,
		menuJSItem("问题反馈", "", 0, "help.feedback", "", false),
	}
}

// buildSlotMenuItems 按动态槽位构建子菜单项列表（menuNeedsUpdate: 复用）。
func buildSlotMenuItems(slot macMenuSlot, st macMenuStateView, kernel uisrv.MenuKernelSnapshot, childFocused bool) []macMenuItemModel {
	switch slot {
	case slotFile:
		return buildFileMenuItems(st, childFocused)
	case slotRecentFiles:
		return buildRecentFilesMenuItems(st.UI.RecentFiles)
	case slotView:
		return buildViewMenuItems(st)
	case slotDebug:
		return buildDebugMenuItems(st, kernel)
	case slotProxy:
		return buildProxyMenuItems(st, kernel)
	case slotUpstream:
		return buildUpstreamMenuItems(kernel.Upstream)
	case slotHelp:
		return buildHelpMenuItems(st)
	default:
		if meta, ok := ruleMetaBySlot(slot); ok {
			return buildRuleSubmenuItems(meta, kernel.Engines[meta.kind])
		}
		return nil
	}
}
