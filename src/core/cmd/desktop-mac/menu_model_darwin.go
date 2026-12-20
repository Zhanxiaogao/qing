//go:build darwin

package main

import (
	"fmt"
	"sync"

	"qing/core/internal/i18n"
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
	labelKey   string
	slot       macMenuSlot
	toggleKey  string
	toggleMods uint
}

var macRuleEngines = []macRuleEngineMeta{
	{kind: "mirror", labelKey: i18n.KeyShellMenuRuleMirror, slot: slotRuleMirror, toggleKey: "m", toggleMods: macModShift | macModCommand},
	{kind: "gateway", labelKey: i18n.KeyShellMenuRuleGateway, slot: slotRuleGateway, toggleKey: "g", toggleMods: macModShift | macModCommand},
	{kind: "rewrite", labelKey: i18n.KeyShellMenuRuleRewrite, slot: slotRuleRewrite, toggleKey: "k", toggleMods: macModShift | macModCommand},
	{kind: "breakpoint", labelKey: i18n.KeyShellMenuRuleBreakpoint, slot: slotRuleBreakpoint, toggleKey: "b", toggleMods: macModShift | macModCommand},
	{kind: "script", labelKey: i18n.KeyShellMenuRuleScript, slot: slotRuleScript, toggleKey: "p", toggleMods: macModShift | macModOption | macModCommand},
	{kind: "reverseproxy", labelKey: i18n.KeyShellMenuRuleReverseproxy, slot: slotRuleReverseProxy},
	{kind: "throttle", labelKey: i18n.KeyShellMenuRuleThrottle, slot: slotRuleThrottle, toggleKey: "j", toggleMods: macModShift | macModCommand},
	{kind: "hosts", labelKey: i18n.KeyShellMenuRuleHosts, slot: slotRuleHosts},
}

func ruleMetaBySlot(slot macMenuSlot) (macRuleEngineMeta, bool) {
	for _, m := range macRuleEngines {
		if m.slot == slot {
			return m, true
		}
	}
	return macRuleEngineMeta{}, false
}

// ---------- 编解码二级菜单（与 menubar_upstream.js CODEC_SUB 逐项对齐）----------

type codecEntry struct {
	id       string
	title    string
	titleKey string
}

type codecGroup struct {
	op       string
	title    string
	titleKey string
	items    []codecEntry
}

func (e codecEntry) label(locale string) string {
	if e.titleKey != "" {
		return i18n.T(locale, e.titleKey)
	}
	return e.title
}

func (g codecGroup) label(locale string) string {
	if g.titleKey != "" {
		return i18n.T(locale, g.titleKey)
	}
	return g.title
}

var macCodecGroups = []codecGroup{
	{
		op: "decode", titleKey: i18n.KeyShellMenuToolsDecode,
		items: []codecEntry{
			{id: "base64", title: "Base64"}, {id: "url", title: "URL"}, {id: "hex", title: "Hex"},
			{id: "html", titleKey: i18n.KeyShellMenuCodecHtmlEntity}, {id: "unicode", titleKey: i18n.KeyShellMenuCodecUnicodeEsc},
			{id: "jwt", title: "JWT"}, {id: "qrcode", titleKey: i18n.KeyShellMenuCodecQrcode},
		},
	},
	{
		op: "encode", titleKey: i18n.KeyShellMenuToolsEncode,
		items: []codecEntry{
			{id: "base64", title: "Base64"}, {id: "url", title: "URL"}, {id: "hex", title: "Hex"},
			{id: "html", titleKey: i18n.KeyShellMenuCodecHtmlEntity}, {id: "unicode", titleKey: i18n.KeyShellMenuCodecUnicodeEsc},
		},
	},
	{
		op: "hash", title: "Hash",
		items: []codecEntry{
			{id: "md5", title: "MD5"}, {id: "sha1", title: "SHA-1"}, {id: "sha224", title: "SHA-224"},
			{id: "sha256", title: "SHA-256"}, {id: "sha384", title: "SHA-384"}, {id: "sha512", title: "SHA-512"},
			{id: "sha512_224", title: "SHA-512/224"}, {id: "sha512_256", title: "SHA-512/256"},
		},
	},
	{
		op: "hmac", title: "HMAC",
		items: []codecEntry{
			{id: "md5", title: "MD5"}, {id: "sha1", title: "SHA-1"}, {id: "sha224", title: "SHA-224"},
			{id: "sha256", title: "SHA-256"}, {id: "sha384", title: "SHA-384"}, {id: "sha512", title: "SHA-512"},
			{id: "sha512_224", title: "SHA-512/224"}, {id: "sha512_256", title: "SHA-512/256"},
		},
	},
	{
		op: "encrypt", titleKey: i18n.KeyShellMenuToolsEncrypt,
		items: []codecEntry{{id: "aes", title: "AES"}, {id: "des", title: "DES"}, {id: "3des", title: "3DES"}},
	},
	{
		op: "decrypt", titleKey: i18n.KeyShellMenuToolsDecrypt,
		items: []codecEntry{{id: "aes", title: "AES"}, {id: "des", title: "DES"}, {id: "3des", title: "3DES"}},
	},
	{
		op: "view", titleKey: i18n.KeyShellMenuToolsView,
		items: []codecEntry{
			{id: "json_fmt", titleKey: i18n.KeyShellMenuCodecJsonFmt}, {id: "json_esc", titleKey: i18n.KeyShellMenuCodecJsonEsc},
			{id: "json_unesc", titleKey: i18n.KeyShellMenuCodecJsonUnesc}, {id: "xml_fmt", titleKey: i18n.KeyShellMenuCodecXmlFmt},
			{id: "url_params", titleKey: i18n.KeyShellMenuCodecUrlParams}, {id: "ts", titleKey: i18n.KeyShellMenuCodecTimestamp},
		},
	},
}

// ---------- 10 个顶层菜单构建 ----------

// buildTopLevelMacMenuModel 生成完整的 10 个 Apple HIG 顶部本地化菜单模型。
func buildTopLevelMacMenuModel(locale string, st macMenuStateView, kernel uisrv.MenuKernelSnapshot, childFocused bool) []macMenuItemModel {
	return []macMenuItemModel{
		{Title: "qing", Enabled: true, SubmenuSlot: slotApp, Submenu: buildAppMenuItems(locale)},
		{Title: i18n.T(locale, i18n.KeyShellMenuFile), Enabled: true, SubmenuSlot: slotFile, Submenu: buildFileMenuItems(locale, st, childFocused)},
		{Title: i18n.T(locale, i18n.KeyShellMenuEdit), Enabled: true, SubmenuSlot: slotEdit, SubmenuAutoEnable: true, Submenu: buildEditMenuItems(locale)},
		{Title: i18n.T(locale, i18n.KeyShellMenuView), Enabled: true, SubmenuSlot: slotView, Submenu: buildViewMenuItems(locale, st)},
		{Title: i18n.T(locale, i18n.KeyShellMenuTools), Enabled: true, SubmenuSlot: slotTools, Submenu: buildToolsMenuItems(locale)},
		{Title: i18n.T(locale, i18n.KeyShellMenuDebug), Enabled: true, SubmenuSlot: slotDebug, Submenu: buildDebugMenuItems(locale, st, kernel)},
		{Title: i18n.T(locale, i18n.KeyShellMenuProxy), Enabled: true, SubmenuSlot: slotProxy, Submenu: buildProxyMenuItems(locale, st, kernel)},
		{Title: i18n.T(locale, i18n.KeyShellMenuCert), Enabled: true, SubmenuSlot: slotCert, Submenu: buildCertMenuItems(locale)},
		{Title: i18n.T(locale, i18n.KeyShellMenuWindow), Enabled: true, SubmenuSlot: slotWindow, SubmenuAutoEnable: true, SubmenuRole: macMenuRoleWindows, Submenu: buildWindowMenuItems(locale)},
		{Title: i18n.T(locale, i18n.KeyShellMenuHelp), Enabled: true, SubmenuSlot: slotHelp, SubmenuRole: macMenuRoleHelp, Submenu: buildHelpMenuItems(locale, st)},
	}
}

func buildAppMenuItems(locale string) []macMenuItemModel {
	return []macMenuItemModel{
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuAppAbout), "", 0, "help.about", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuAppCheckUpdate), "", 0, "help.checkUpdate", "", true),
		menuSep(),
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuSettings), ",", macModCommand, "openSettingsWindow"),
		menuSep(),
		{Title: i18n.T(locale, i18n.KeyShellMenuAppServices), Enabled: true, SubmenuRole: macMenuRoleServices},
		menuSep(),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuAppHide), "h", macModCommand, "hide:", true),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuAppHideOthers), "h", macModOption|macModCommand, "hideOtherApplications:", true),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuAppShowAll), "", 0, "unhideAllApplications:", true),
		menuSep(),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuAppQuit), "q", macModCommand, "terminate:", true),
	}
}

func buildFileMenuItems(locale string, st macMenuStateView, childFocused bool) []macMenuItemModel {
	closeTitle := i18n.T(locale, i18n.KeyShellMenuFileCloseTab)
	if childFocused {
		closeTitle = i18n.T(locale, i18n.KeyShellMenuFileCloseWindow)
	}
	return []macMenuItemModel{
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuFileNewHttp), "t", macModCommand, "file.newHttp", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuFileNewRaw), "", 0, "file.newRaw", "", true),
		menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuFileNewWs), "", 0, i18n.T(locale, i18n.KeyShellMenuFileNewWsWhy)),
		menuSep(),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuFileOpen), "o", macModCommand, "file.open", "", true),
		{Title: i18n.T(locale, i18n.KeyShellMenuFileOpenRecent), Enabled: true, SubmenuSlot: slotRecentFiles, Submenu: buildRecentFilesMenuItems(locale, st.UI.RecentFiles)},
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuFileOpenClip), "o", macModShift|macModCommand, "file.openClipboard", "", true),
		menuSep(),
		{
			Title:         closeTitle,
			Enabled:       true,
			KeyEquivalent: "w",
			Modifiers:     macModCommand,
			Action:        macMenuAction{Kind: "close_active_or_tab"},
		},
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuFileCloseAllTabs), "w", macModShift|macModCommand, "file.closeAllTabs", "", true),
	}
}

func buildRecentFilesMenuItems(locale string, files []shellapi.RecentFileItem) []macMenuItemModel {
	if len(files) == 0 {
		return []macMenuItemModel{
			menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuRecentEmpty), "", 0, ""),
			menuJSItem(i18n.T(locale, i18n.KeyShellMenuRecentClear), "", 0, "file.openRecent", "__clear", false),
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
			out = append(out, menuDisabledItem(title, "", 0, i18n.T(locale, i18n.KeyShellMenuRecentNoPathWhy)))
		}
	}
	out = append(out, menuSep())
	out = append(out, menuJSItem(i18n.T(locale, i18n.KeyShellMenuRecentClear), "", 0, "file.openRecent", "__clear", false))
	return out
}

func buildEditMenuItems(locale string) []macMenuItemModel {
	return []macMenuItemModel{
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuEditUndo), "z", macModCommand, "undo:", false),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuEditRedo), "z", macModShift|macModCommand, "redo:", false),
		menuSep(),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuEditCut), "x", macModCommand, "cut:", false),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuEditCopy), "c", macModCommand, "copy:", false),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuEditPaste), "v", macModCommand, "paste:", false),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuEditDelete), "", 0, "delete:", false),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuEditSelectAll), "a", macModCommand, "selectAll:", false),
	}
}

func buildViewMenuItems(locale string, st macMenuStateView) []macMenuItemModel {
	sidebarTitle := i18n.T(locale, i18n.KeyShellMenuViewSidebarOpen)
	if st.UI.SidebarOpen {
		sidebarTitle = i18n.T(locale, i18n.KeyShellMenuViewSidebarClose)
	}
	layoutTitle := i18n.T(locale, i18n.KeyShellMenuViewLayoutVertical)
	if st.UI.Layout == "vertical" {
		layoutTitle = i18n.T(locale, i18n.KeyShellMenuViewLayoutHorizontal)
	}
	zenItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuViewZen), macFKey(11), 0, "view.toggleZen", "", true)
	zenItem.Checked = st.UI.Zen

	return []macMenuItemModel{
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuViewWorkbench), macFKey(1), 0, "view.workbench", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuViewCollections), macFKey(2), 0, "view.collections", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuViewEnvs), macFKey(3), 0, "view.envs", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuViewHistory), macFKey(4), 0, "view.history", "", true),
		menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuViewDevices), "", 0, i18n.T(locale, i18n.KeyShellMenuViewDevicesWhy)),
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuViewToolbox), macFKey(6), 0, "openCodecWindow"),
		menuSep(),
		menuJSItem(sidebarTitle, "[", macModShift|macModCommand, "view.toggleSidebar", "", true),
		menuJSItem(layoutTitle, "]", macModShift|macModCommand, "view.toggleLayout", "", true),
		zenItem,
		menuSep(),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuViewQuickbar), "", 0, "view.quickbar", "", true),
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuViewShortcuts), "", 0, "openShortcutsWindow"),
		menuSep(),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuViewZoomIn), "=", macModCommand, "view.zoomIn", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuViewZoomOut), "-", macModCommand, "view.zoomOut", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuViewZoomReset), "0", macModCommand, "view.zoomReset", "", true),
	}
}

func buildToolsMenuItems(locale string) []macMenuItemModel {
	items := []macMenuItemModel{
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuToolsCmdPalette), "p", macModShift|macModCommand, "tools.palette", "", true),
		menuSep(),
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuToolsTerminal), "", 0, "openTerminalWindow"),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuToolsScriptEnv), "", 0, "tools.scriptEnv", "", true),
		menuWinItem("MCP", "", 0, "openMcpWindow"),
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuToolsCurlOpt), "", 0, "openCurlOptWindow"),
		menuSep(),
		menuDisabledItem("gRPC", "", 0, i18n.T(locale, i18n.KeyShellMenuToolsGrpcWhy)),
		menuDisabledItem("Protobuf", "", 0, i18n.T(locale, i18n.KeyShellMenuToolsProtoWhy)),
		menuSep(),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuToolsToken), "", 0, "tools.accessToken", "", true),
		menuSep(),
	}
	for _, grp := range macCodecGroups {
		sub := make([]macMenuItemModel, 0, len(grp.items))
		for _, ent := range grp.items {
			sub = append(sub, menuJSItem(ent.label(locale), "", 0, "tools.codec", grp.op+":"+ent.id, false))
		}
		items = append(items, macMenuItemModel{
			Title:   grp.label(locale),
			Enabled: true,
			Submenu: sub,
		})
	}
	items = append(items,
		menuSep(),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuToolsTs), "", 0, "tools.devtools", "ts", false),
		menuJSItem("UUID", "", 0, "tools.devtools", "uuid", false),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuToolsRegex), "", 0, "tools.devtools", "regex", false),
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuToolsQr), "", 0, "openQRWindow"),
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuToolsIpquery), "", 0, "openIPQueryWindow"),
	)
	return items
}

func buildDebugMenuItems(locale string, st macMenuStateView, kernel uisrv.MenuKernelSnapshot) []macMenuItemModel {
	runItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuDebugRun), "g", macModCommand, "debug.run", "", false)
	runItem.Checked = kernel.Capturing

	turboItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuDebugTurbo), macFKey(9), 0, "debug.turbo", "", false)
	turboItem.Checked = st.UI.Turbo

	incognitoItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuDebugIncognito), macFKey(10), 0, "debug.incognito", "", false)
	incognitoItem.Checked = kernel.Incognito

	engineSub := func(kind string) macMenuItemModel {
		for _, meta := range macRuleEngines {
			if meta.kind != kind {
				continue
			}
			eng := kernel.Engines[kind]
			return macMenuItemModel{
				Title:       i18n.T(locale, meta.labelKey),
				Enabled:     true,
				GreenDot:    eng.Enabled,
				SubmenuSlot: meta.slot,
				Submenu:     buildRuleSubmenuItems(locale, meta, eng),
			}
		}
		return macMenuItemModel{}
	}

	acSub := []macMenuItemModel{
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuDebugAcOpen), "", 0, "debug.accessControl", "__goto", false),
		menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuDebugAcEnable), "", 0, i18n.T(locale, i18n.KeyShellMenuDebugAcEnableWhy)),
	}

	syncItem := menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuDebugDeviceSync), "", 0, i18n.T(locale, i18n.KeyShellMenuDebugDeviceSyncWhy))
	syncItem.Checked = true
	discItem := menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuDebugDeviceDisc), "", 0, i18n.T(locale, i18n.KeyShellMenuDebugDeviceDiscWhy))
	discItem.Checked = true
	deviceSub := []macMenuItemModel{
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuDebugDeviceQr), "", 0, "debug.device", "__qr", true),
		syncItem,
		discItem,
	}

	return []macMenuItemModel{
		runItem,
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuDebugSsl), "p", macModOption|macModCommand, "openSSLWindow"),
		menuSep(),
		engineSub("mirror"),
		engineSub("gateway"),
		engineSub("rewrite"),
		engineSub("breakpoint"),
		engineSub("script"),
		menuSep(),
		engineSub("reverseproxy"),
		{Title: i18n.T(locale, i18n.KeyShellMenuDebugAccessControl), Enabled: true, Submenu: acSub},
		engineSub("throttle"),
		engineSub("hosts"),
		menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuDebugReportServer), "", 0, i18n.T(locale, i18n.KeyShellMenuDebugReportServerWhy)),
		menuSep(),
		{Title: i18n.T(locale, i18n.KeyShellMenuDebugDevice), Enabled: true, Submenu: deviceSub},
		menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuDebugDnsCache), "", 0, i18n.T(locale, i18n.KeyShellMenuDebugDnsCacheWhy)),
		turboItem,
		incognitoItem,
	}
}

func ruleItemDisplayTitle(locale string, rl uisrv.MenuRuleItem, idx int) string {
	if rl.Name != "" {
		return rl.Name
	}
	return i18n.T(locale, i18n.KeyShellMenuRuleItemN, "n", idx+1)
}

func buildRuleSubmenuItems(locale string, meta macRuleEngineMeta, eng uisrv.MenuRuleEngineSnapshot) []macMenuItemModel {
	toggleTitle := i18n.T(locale, i18n.KeyShellMenuRuleEnable)
	if eng.Enabled {
		toggleTitle = i18n.T(locale, i18n.KeyShellMenuRuleDisable)
	}
	locked := !eng.Enabled
	label := i18n.T(locale, meta.labelKey)
	lockedTip := i18n.T(locale, i18n.KeyShellMenuRuleMasterOff, "label", label)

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
				item := menuJSItem(ruleItemDisplayTitle(locale, rl, ri), "", 0, "debug.rule", meta.kind+"|"+rl.ID, false)
				item.Checked = rl.Enabled
				if locked {
					item.Enabled = false
					item.ToolTip = lockedTip
				}
				children = append(children, item)
				ri++
			}
			if len(children) == 0 {
				children = []macMenuItemModel{menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuRuleFolderEmpty), "", 0, "")}
			}
			row := macMenuItemModel{
				Title:   i18n.T(locale, i18n.KeyShellMenuRuleItemNName, "n", n, "name", f),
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
			item := menuJSItem(i18n.T(locale, i18n.KeyShellMenuRuleItemNName, "n", n, "name", ruleItemDisplayTitle(locale, rl, i)), "", 0, "debug.rule", meta.kind+"|"+rl.ID, false)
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
			item := menuJSItem(i18n.T(locale, i18n.KeyShellMenuRuleItemNName, "n", n, "name", ruleItemDisplayTitle(locale, rl, i)), "", 0, "debug.rule", meta.kind+"|"+rl.ID, false)
			item.Checked = rl.Enabled
			if locked {
				item.Enabled = false
				item.ToolTip = lockedTip
			}
			out = append(out, item)
		}
	}
	if n == 0 {
		out = append(out, menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuRuleEmpty), "", 0, ""))
	}

	out = append(out,
		menuSep(),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuRuleAdd), "", 0, "debug.rule", meta.kind+"|__add", false),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuRuleManage), "", 0, "debug.rule", meta.kind+"|__manage", false),
	)
	return out
}

func buildProxyMenuItems(locale string, st macMenuStateView, kernel uisrv.MenuKernelSnapshot) []macMenuItemModel {
	sysProxyItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuProxySystem), macFKey(12), 0, "proxy.sysProxy", "", false)
	sysProxyItem.Checked = st.effectiveSysProxyOn(kernel.SystemProxyCfg)

	autoDebugItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuProxyAutoEnable), "", 0, "proxy.autoDebug", "", false)
	autoDebugItem.Checked = kernel.AutoDebug

	webItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuProxyWeb), "", 0, "proxy.type", "http", false)
	webItem.Checked = kernel.ProxyType != "socks5"

	socksItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuProxySocks), "", 0, "proxy.type", "socks5", false)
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

	loopItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuProxyLoopback), "", 0, "proxy.loopback", "", false)
	loopItem.Checked = kernel.SysProxyLoopback

	return []macMenuItemModel{
		sysProxyItem,
		autoDebugItem,
		menuSep(),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuProxyEditPort), "", 0, "proxy.editPort", "", true),
		menuSep(),
		webItem,
		socksItem,
		menuSep(),
		{Title: i18n.T(locale, i18n.KeyShellMenuProxyRules), Enabled: true, Submenu: []macMenuItemModel{r1, r2, r3}},
		loopItem,
		menuSep(),
		{Title: i18n.T(locale, i18n.KeyShellMenuProxyUpstream), Enabled: true, SubmenuSlot: slotUpstream, Submenu: buildUpstreamMenuItems(locale, kernel.Upstream)},
	}
}

func buildUpstreamMenuItems(locale string, up uisrv.MenuUpstreamSnapshot) []macMenuItemModel {
	noneItem := menuJSItem(i18n.T(locale, i18n.KeyShellMenuProxyUpstreamNone), "", 0, "proxy.upstream", "__none", false)
	noneItem.Checked = !up.Enabled
	out := []macMenuItemModel{noneItem}

	for i, p := range up.Presets {
		title := p.Name
		if title == "" {
			title = p.URL
		}
		if title == "" {
			title = i18n.T(locale, i18n.KeyShellMenuRuleItemN, "n", i+1)
		}
		it := menuJSItem(title, "", 0, "proxy.upstream", "__preset:"+p.ID, false)
		it.Checked = up.Enabled && p.Active
		out = append(out, it)
	}
	if up.Status == "degraded" || up.Status == "failed" {
		out = append(out, menuJSItem(i18n.T(locale, i18n.KeyShellMenuProxyUpstreamRetry), "", 0, "proxy.upstream", "__retry", false))
	}
	out = append(out,
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuRuleAdd), "", 0, "proxy.upstream", "__add", false),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuRuleManage), "", 0, "proxy.upstream", "__manage", false),
	)
	return out
}

func buildCertMenuItems(locale string) []macMenuItemModel {
	exportSub := []macMenuItemModel{
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertExpMobileconfig), "", 0, "cert.export", "mobileconfig", false),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertExpCrt), "", 0, "cert.export", "crt", false),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertExpPem), "", 0, "cert.export", "pem", false),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertExpZero), "", 0, "cert.export", "zero", false),
		menuSep(),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertExpP12), "", 0, "cert.export", "p12", false),
	}
	return []macMenuItemModel{
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertManage), "", 0, "cert.manage", "", true),
		menuSep(),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertInstallLocal), "", 0, "cert.installLocal", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertInstallAndroid), "", 0, "cert.installAndroid", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertInstallIos), "", 0, "cert.installIOS", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertInstallFirefox), "", 0, "cert.installFirefox", "", true),
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuCertInstallJava), "", 0, "cert.installJavaVM", "", true),
		menuSep(),
		{Title: i18n.T(locale, i18n.KeyShellMenuCertExport), Enabled: true, Submenu: exportSub},
		menuSep(),
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuCertSsl), "", 0, "openSSLWindow"),
	}
}

func buildWindowMenuItems(locale string) []macMenuItemModel {
	return []macMenuItemModel{
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuWindowMinimize), "m", macModCommand, "performMiniaturize:", false),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuWindowZoom), "", 0, "performZoom:", false),
		menuSep(),
		menuResponderItem(i18n.T(locale, i18n.KeyShellMenuWindowBringAllFront), "", 0, "arrangeInFront:", false),
	}
}

func buildHelpMenuItems(locale string, st macMenuStateView) []macMenuItemModel {
	var docsItem macMenuItemModel
	if st.DocsAvailable {
		docsItem = menuJSItem(i18n.T(locale, i18n.KeyShellMenuHelpDocs), "", 0, "help.docs", "", true)
	} else {
		reason := st.DocsReason
		if reason == "" {
			reason = i18n.T(locale, i18n.KeyShellMenuHelpDocsChecking)
		}
		docsItem = menuDisabledItem(i18n.T(locale, i18n.KeyShellMenuHelpDocs), "", 0, reason)
	}
	return []macMenuItemModel{
		menuWinItem(i18n.T(locale, i18n.KeyShellMenuHelpShortcuts), "", 0, "openShortcutsWindow"),
		docsItem,
		menuJSItem(i18n.T(locale, i18n.KeyShellMenuHelpFeedback), "", 0, "help.feedback", "", false),
	}
}

// buildSlotMenuItems 按动态槽位构建子菜单项列表（menuNeedsUpdate: 复用）。
func buildSlotMenuItems(locale string, slot macMenuSlot, st macMenuStateView, kernel uisrv.MenuKernelSnapshot, childFocused bool) []macMenuItemModel {
	switch slot {
	case slotApp:
		return buildAppMenuItems(locale)
	case slotFile:
		return buildFileMenuItems(locale, st, childFocused)
	case slotRecentFiles:
		return buildRecentFilesMenuItems(locale, st.UI.RecentFiles)
	case slotEdit:
		return buildEditMenuItems(locale)
	case slotView:
		return buildViewMenuItems(locale, st)
	case slotTools:
		return buildToolsMenuItems(locale)
	case slotDebug:
		return buildDebugMenuItems(locale, st, kernel)
	case slotProxy:
		return buildProxyMenuItems(locale, st, kernel)
	case slotUpstream:
		return buildUpstreamMenuItems(locale, kernel.Upstream)
	case slotCert:
		return buildCertMenuItems(locale)
	case slotWindow:
		return buildWindowMenuItems(locale)
	case slotHelp:
		return buildHelpMenuItems(locale, st)
	default:
		if meta, ok := ruleMetaBySlot(slot); ok {
			return buildRuleSubmenuItems(locale, meta, kernel.Engines[meta.kind])
		}
		return nil
	}
}
