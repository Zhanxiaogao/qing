//go:build darwin

package main

import (
	"strings"
	"sync"
	"testing"
	"unicode"

	"qing/core/internal/shellapi"
	"qing/core/internal/uisrv"
)

func findTopMenu(t *testing.T, menus []macMenuItemModel, title string) macMenuItemModel {
	t.Helper()
	for _, m := range menus {
		if m.Title == title {
			return m
		}
	}
	t.Fatalf("top-level menu %q not found", title)
	return macMenuItemModel{}
}

func findMenuItem(t *testing.T, items []macMenuItemModel, title string) macMenuItemModel {
	t.Helper()
	for _, it := range items {
		if it.Title == title {
			return it
		}
	}
	t.Fatalf("menu item %q not found", title)
	return macMenuItemModel{}
}

func hasMenuItem(items []macMenuItemModel, title string) bool {
	for _, it := range items {
		if it.Title == title {
			return true
		}
	}
	return false
}

func walkMenuItems(items []macMenuItemModel, fn func(path string, it macMenuItemModel), prefix string) {
	for _, it := range items {
		if it.Separator {
			continue
		}
		p := it.Title
		if prefix != "" {
			p = prefix + " > " + it.Title
		}
		fn(p, it)
		if len(it.Submenu) > 0 {
			walkMenuItems(it.Submenu, fn, p)
		}
	}
}

func TestTopLevelMenusOrderAndHIGDedup(t *testing.T) {
	st := newMacMenuStateStore().Snapshot()
	menus := buildTopLevelMacMenuModel("zh-CN", st, uisrv.MenuKernelSnapshot{}, false)

	want := []string{"qing", "文件", "编辑", "视图", "工具", "调试", "代理", "证书", "窗口", "帮助"}
	if len(menus) != len(want) {
		t.Fatalf("top menu count = %d, want %d", len(menus), len(want))
	}
	for i, w := range want {
		if menus[i].Title != w {
			t.Errorf("menu[%d] = %q, want %q", i, menus[i].Title, w)
		}
	}

	appMenu := findTopMenu(t, menus, "qing")
	if !hasMenuItem(appMenu.Submenu, "关于 qing") || !hasMenuItem(appMenu.Submenu, "检查更新…") || !hasMenuItem(appMenu.Submenu, "退出 qing") {
		t.Errorf("app menu missing HIG items")
	}
	svc := findMenuItem(t, appMenu.Submenu, "服务")
	if svc.SubmenuRole != macMenuRoleServices {
		t.Errorf("服务 SubmenuRole = %v, want macMenuRoleServices", svc.SubmenuRole)
	}

	fileMenu := findTopMenu(t, menus, "文件")
	if hasMenuItem(fileMenu.Submenu, "退出 qing") {
		t.Errorf("HIG violation: 文件 menu must not contain 退出 qing")
	}

	helpMenu := findTopMenu(t, menus, "帮助")
	if hasMenuItem(helpMenu.Submenu, "关于 qing") || hasMenuItem(helpMenu.Submenu, "检查更新…") {
		t.Errorf("HIG violation: 帮助 menu must not duplicate 关于 qing / 检查更新…")
	}
	if helpMenu.SubmenuRole != macMenuRoleHelp {
		t.Errorf("帮助 SubmenuRole = %v, want macMenuRoleHelp", helpMenu.SubmenuRole)
	}

	editMenu := findTopMenu(t, menus, "编辑")
	if !editMenu.SubmenuAutoEnable {
		t.Errorf("编辑 menu must enable autoenablesItems")
	}
	winMenu := findTopMenu(t, menus, "窗口")
	if !winMenu.SubmenuAutoEnable || winMenu.SubmenuRole != macMenuRoleWindows {
		t.Errorf("窗口 menu must enable autoenablesItems and set macMenuRoleWindows")
	}
}

func TestDynamicLabelsAndSmartCmdW(t *testing.T) {
	store := newMacMenuStateStore()
	store.UpdateMenuUIState(shellapi.MenuUIState{
		SidebarOpen: false,
		Layout:      "horizontal",
		Zen:         false,
		Turbo:       true,
	})
	st := store.Snapshot()
	kernel := uisrv.MenuKernelSnapshot{Capturing: true, Incognito: true}

	// Main window focused
	menusMain := buildTopLevelMacMenuModel("zh-CN", st, kernel, false)
	fileMain := findTopMenu(t, menusMain, "文件")
	closeMain := findMenuItem(t, fileMain.Submenu, "关闭标签页")
	if closeMain.Action.Kind != "close_active_or_tab" || closeMain.KeyEquivalent != "w" || closeMain.Modifiers != macModCommand {
		t.Errorf("smart Cmd+W (main) unexpected: %+v", closeMain)
	}

	// Child window focused
	menusChild := buildTopLevelMacMenuModel("zh-CN", st, kernel, true)
	fileChild := findTopMenu(t, menusChild, "文件")
	closeChild := findMenuItem(t, fileChild.Submenu, "关闭窗口")
	if closeChild.Action.Kind != "close_active_or_tab" || closeChild.KeyEquivalent != "w" || closeChild.Modifiers != macModCommand {
		t.Errorf("smart Cmd+W (child) unexpected: %+v", closeChild)
	}

	view := findTopMenu(t, menusMain, "视图")
	if !hasMenuItem(view.Submenu, "展开侧边栏") || !hasMenuItem(view.Submenu, "垂直布局") {
		t.Errorf("view labels mismatch when sidebar closed & layout horizontal")
	}
	if dev := findMenuItem(t, view.Submenu, "设备"); dev.Enabled || dev.KeyEquivalent != "" {
		t.Errorf("视图->设备 should be disabled without accelerator, got %+v", dev)
	}

	debug := findTopMenu(t, menusMain, "调试")
	if !findMenuItem(t, debug.Submenu, "运行").Checked {
		t.Errorf("运行 should be checked when Capturing=true")
	}
	if !findMenuItem(t, debug.Submenu, "极速模式").Checked {
		t.Errorf("极速模式 should be checked when Turbo=true")
	}
	if !findMenuItem(t, debug.Submenu, "无痕模式").Checked {
		t.Errorf("无痕模式 should be checked when Incognito=true")
	}

	// Flip sidebar & layout & zen
	store.UpdateMenuUIState(shellapi.MenuUIState{
		SidebarOpen: true,
		Layout:      "vertical",
		Zen:         true,
	})
	view2 := findTopMenu(t, buildTopLevelMacMenuModel("zh-CN", store.Snapshot(), kernel, false), "视图")
	if !hasMenuItem(view2.Submenu, "收起侧边栏") || !hasMenuItem(view2.Submenu, "水平布局") {
		t.Errorf("view labels mismatch when sidebar open & layout vertical")
	}
	if !findMenuItem(t, view2.Submenu, "禅模式").Checked {
		t.Errorf("禅模式 should be checked when Zen=true")
	}
}

func TestAllEightRuleEnginesTreesAndLockedTooltips(t *testing.T) {
	kernel := uisrv.MenuKernelSnapshot{
		Engines: map[string]uisrv.MenuRuleEngineSnapshot{
			"mirror": {
				Kind:       "mirror",
				Enabled:    true,
				HasFolders: true,
				Folders:    []string{"API", "EmptyDir"},
				Items: []uisrv.MenuRuleItem{
					{ID: "rule:m1", Name: "Mirror One", Folder: "API", Enabled: true},
					{ID: "rule:m2", Name: "", Folder: "", Enabled: false},
				},
			},
			"gateway": {
				Kind:       "gateway",
				Enabled:    false,
				HasFolders: false,
				Items: []uisrv.MenuRuleItem{
					{ID: "rule:g1", Name: "GW Rule", Enabled: true},
				},
			},
			"rewrite": {
				Kind:       "rewrite",
				Enabled:    false,
				HasFolders: true,
				Folders:    []string{"RewriteDir"},
				Items: []uisrv.MenuRuleItem{
					{ID: "rule:r1", Name: "RW Rule", Folder: "RewriteDir", Enabled: true},
				},
			},
			"breakpoint": {
				Kind:       "breakpoint",
				Enabled:    true,
				HasFolders: true,
				Folders:    []string{},
				Items:      nil,
			},
			"script": {
				Kind:       "script",
				Enabled:    true,
				HasFolders: true,
				Folders:    []string{"Scripts"},
				Items: []uisrv.MenuRuleItem{
					{ID: "rule:s1", Name: "Hook", Folder: "Scripts", Enabled: true},
				},
			},
			"reverseproxy": {
				Kind:       "reverseproxy",
				Enabled:    false,
				HasFolders: false,
			},
			"throttle": {
				Kind:       "throttle",
				Enabled:    true,
				HasFolders: false,
				Items: []uisrv.MenuRuleItem{
					{ID: "idx:0", Name: "3G", Enabled: false},
					{ID: "idx:1", Name: "4G", Enabled: true},
				},
			},
			"hosts": {
				Kind:       "hosts",
				Enabled:    false,
				HasFolders: false,
				Items: []uisrv.MenuRuleItem{
					{ID: "rule:h1", Name: "Dev", Enabled: true},
				},
			},
		},
	}

	debug := findTopMenu(t, buildTopLevelMacMenuModel("zh-CN", newMacMenuStateStore().Snapshot(), kernel, false), "调试")

	// Mirror enabled with folder, empty folder, and root fallback name
	mirror := findMenuItem(t, debug.Submenu, "镜像")
	if !mirror.GreenDot {
		t.Errorf("镜像 should have GreenDot when enabled")
	}
	togM := findMenuItem(t, mirror.Submenu, "禁用")
	if togM.Action.ID != "debug.rule" || togM.Action.Arg != "mirror|__toggle" {
		t.Errorf("镜像 toggle action unexpected: %+v", togM.Action)
	}
	if togM.KeyEquivalent != "m" || togM.Modifiers != (macModShift|macModCommand) {
		t.Errorf("镜像 toggle shortcut unexpected: key=%q mods=%#x", togM.KeyEquivalent, togM.Modifiers)
	}
	apiFolder := findMenuItem(t, mirror.Submenu, "规则1: API")
	if !apiFolder.Enabled {
		t.Errorf("镜像 folder should be enabled when engine is enabled")
	}
	m1 := findMenuItem(t, apiFolder.Submenu, "Mirror One")
	if !m1.Checked || m1.Action.Arg != "mirror|rule:m1" {
		t.Errorf("mirror nested rule unexpected: %+v", m1)
	}
	emptyDir := findMenuItem(t, mirror.Submenu, "规则2: EmptyDir")
	emptyRow := findMenuItem(t, emptyDir.Submenu, "（该文件夹为空）")
	if emptyRow.Enabled {
		t.Errorf("empty folder placeholder must be disabled")
	}
	// Root rule has empty name -> fallback "规则2" (index 1)
	rootRule := findMenuItem(t, mirror.Submenu, "规则3: 规则2")
	if rootRule.Checked || rootRule.Action.Arg != "mirror|rule:m2" {
		t.Errorf("mirror root fallback rule unexpected: %+v", rootRule)
	}

	// Rewrite disabled with locked folder & locked child rule
	rewrite := findMenuItem(t, debug.Submenu, "重写")
	if rewrite.GreenDot {
		t.Errorf("重写 should not have GreenDot when disabled")
	}
	wantTip := "重写总开关已禁用，请先启用"
	rwFolder := findMenuItem(t, rewrite.Submenu, "规则1: RewriteDir")
	if rwFolder.Enabled || rwFolder.ToolTip != wantTip {
		t.Errorf("locked folder = enabled:%v tip:%q, want false / %q", rwFolder.Enabled, rwFolder.ToolTip, wantTip)
	}
	rwChild := findMenuItem(t, rwFolder.Submenu, "RW Rule")
	if rwChild.Enabled || rwChild.ToolTip != wantTip {
		t.Errorf("locked child = enabled:%v tip:%q, want false / %q", rwChild.Enabled, rwChild.ToolTip, wantTip)
	}

	// Breakpoint empty rules placeholder
	bp := findMenuItem(t, debug.Submenu, "断点")
	if !hasMenuItem(bp.Submenu, "（暂无规则）") {
		t.Errorf("breakpoint with no rules should show （暂无规则）")
	}

	// Gateway disabled non-folder locked rule
	gw := findMenuItem(t, debug.Submenu, "网关")
	gwRule := findMenuItem(t, gw.Submenu, "规则1: GW Rule")
	if gwRule.Enabled || gwRule.ToolTip != "网关总开关已禁用，请先启用" {
		t.Errorf("locked gateway rule unexpected: %+v", gwRule)
	}

	// Script toggle accelerator Shift+Option+Cmd+P
	sc := findMenuItem(t, debug.Submenu, "脚本")
	togS := findMenuItem(t, sc.Submenu, "禁用")
	if togS.KeyEquivalent != "p" || togS.Modifiers != (macModShift|macModOption|macModCommand) {
		t.Errorf("脚本 toggle shortcut unexpected: key=%q mods=%#x", togS.KeyEquivalent, togS.Modifiers)
	}

	// Throttle active profile check
	th := findMenuItem(t, debug.Submenu, "网络限制")
	if findMenuItem(t, th.Submenu, "规则1: 3G").Checked {
		t.Errorf("throttle idx 0 should not be checked")
	}
	if !findMenuItem(t, th.Submenu, "规则2: 4G").Checked {
		t.Errorf("throttle idx 1 should be checked")
	}
}

func TestNoPureOptionLetterAccelerators(t *testing.T) {
	store := newMacMenuStateStore()
	store.UpdateMenuUIState(shellapi.MenuUIState{
		RecentFiles: []shellapi.RecentFileItem{{Path: "/tmp/a.har", Name: "a.har", Abs: true}},
	})
	kernel := uisrv.MenuKernelSnapshot{
		Engines: map[string]uisrv.MenuRuleEngineSnapshot{
			"mirror":       {Kind: "mirror", Enabled: true, HasFolders: true, Folders: []string{"F"}, Items: []uisrv.MenuRuleItem{{ID: "rule:1", Name: "R", Folder: "F", Enabled: true}}},
			"gateway":      {Kind: "gateway", Enabled: true},
			"rewrite":      {Kind: "rewrite", Enabled: true, HasFolders: true},
			"breakpoint":   {Kind: "breakpoint", Enabled: true, HasFolders: true},
			"script":       {Kind: "script", Enabled: true, HasFolders: true},
			"reverseproxy": {Kind: "reverseproxy", Enabled: true},
			"throttle":     {Kind: "throttle", Enabled: true},
			"hosts":        {Kind: "hosts", Enabled: true},
		},
		Upstream: uisrv.MenuUpstreamSnapshot{
			Enabled: true,
			Status:  "degraded",
			Presets: []uisrv.MenuUpstreamPreset{{ID: "p1", Name: "Corp", URL: "http://127.0.0.1:8888", Active: true}},
		},
	}

	menus := buildTopLevelMacMenuModel("zh-CN", store.Snapshot(), kernel, false)
	walkMenuItems(menus, func(path string, it macMenuItemModel) {
		if it.KeyEquivalent == "" {
			return
		}
		rs := []rune(it.KeyEquivalent)
		if len(rs) == 1 && unicode.IsLetter(rs[0]) && it.Modifiers == macModOption {
			t.Errorf("forbidden pure Option+letter accelerator at %s: key=%q", path, it.KeyEquivalent)
		}
		if len(rs) == 1 && rs[0] >= 0xF704 && rs[0] <= 0xF70F && it.Modifiers != 0 {
			t.Errorf("F-key accelerator should have modifier mask 0 at %s: key=%#x mods=%#x", path, rs[0], it.Modifiers)
		}
	}, "")

	// Specifically verify 代理终端 has no Option+T
	tools := findTopMenu(t, menus, "工具")
	term := findMenuItem(t, tools.Submenu, "代理终端")
	if term.KeyEquivalent != "" || term.Modifiers != 0 {
		t.Errorf("工具->代理终端 must not have an accelerator, got key=%q mods=%#x", term.KeyEquivalent, term.Modifiers)
	}
}

func TestUpstreamRecentFilesAndDocs(t *testing.T) {
	// Upstream ok vs degraded
	upOk := buildUpstreamMenuItems("zh-CN", uisrv.MenuUpstreamSnapshot{
		Enabled: true,
		Status:  "ok",
		Presets: []uisrv.MenuUpstreamPreset{{ID: "p1", Name: "P1", URL: "http://127.0.0.1:8888", Active: true}},
	})
	if hasMenuItem(upOk, "立即重连检测") {
		t.Errorf("ok upstream must not show 立即重连检测")
	}
	if !findMenuItem(t, upOk, "P1").Checked {
		t.Errorf("active preset should be checked")
	}
	if findMenuItem(t, upOk, "不使用").Checked {
		t.Errorf("不使用 should be unchecked when enabled")
	}

	upDeg := buildUpstreamMenuItems("zh-CN", uisrv.MenuUpstreamSnapshot{
		Enabled: true,
		Status:  "degraded",
	})
	retry := findMenuItem(t, upDeg, "立即重连检测")
	if retry.Action.ID != "proxy.upstream" || retry.Action.Arg != "__retry" {
		t.Errorf("degraded retry action unexpected: %+v", retry.Action)
	}

	// Recent files empty
	rfEmpty := buildRecentFilesMenuItems("zh-CN", nil)
	if findMenuItem(t, rfEmpty, "（暂无记录）").Enabled {
		t.Errorf("empty placeholder must be disabled")
	}
	if findMenuItem(t, rfEmpty, "清除").Action.Arg != "__clear" {
		t.Errorf("clear action unexpected")
	}

	// Recent files non-abs + abs
	rf := buildRecentFilesMenuItems("zh-CN", []shellapi.RecentFileItem{
		{Path: "/Users/test/a.har", Name: "a.har", Abs: true},
		{Path: "b.har", Name: "b.har", Abs: false},
	})
	a := findMenuItem(t, rf, "a.har")
	if !a.Enabled || a.Action.ID != "file.openRecent" || a.Action.Arg != "f0" {
		t.Errorf("abs recent file unexpected: %+v", a)
	}
	b := findMenuItem(t, rf, "b.har")
	if b.Enabled || b.ToolTip != "这条记录没有可用的文件路径；请使用「打开文件」重新选择" {
		t.Errorf("non-abs recent file unexpected: %+v", b)
	}

	// Docs disabled / enabled
	store := newMacMenuStateStore()
	helpDisabled := buildHelpMenuItems("zh-CN", store.Snapshot())
	docD := findMenuItem(t, helpDisabled, "文档")
	if docD.Enabled || docD.ToolTip != "正在检查文档目录" {
		t.Errorf("default docs item unexpected: %+v", docD)
	}
	store.SetDocsStatus(false, "未找到 docs 目录")
	docD2 := findMenuItem(t, buildHelpMenuItems("zh-CN", store.Snapshot()), "文档")
	if docD2.Enabled || docD2.ToolTip != "未找到 docs 目录" {
		t.Errorf("disabled docs item unexpected: %+v", docD2)
	}
	store.SetDocsStatus(true, "")
	docE := findMenuItem(t, buildHelpMenuItems("zh-CN", store.Snapshot()), "文档")
	if !docE.Enabled || docE.Action.ID != "help.docs" || !docE.Action.RevealMain {
		t.Errorf("enabled docs item unexpected: %+v", docE)
	}
}

func TestCodecGroupsAndBridgeScript(t *testing.T) {
	if len(macCodecGroups) != 7 {
		t.Fatalf("codec groups count = %d, want 7", len(macCodecGroups))
	}
	tools := findTopMenu(t, buildTopLevelMacMenuModel("zh-CN", newMacMenuStateStore().Snapshot(), uisrv.MenuKernelSnapshot{}, false), "工具")
	hashMenu := findMenuItem(t, tools.Submenu, "Hash")
	sha256 := findMenuItem(t, hashMenu.Submenu, "SHA-256")
	if sha256.Action.ID != "tools.codec" || sha256.Action.Arg != "hash:sha256" {
		t.Errorf("hash sha256 action unexpected: %+v", sha256.Action)
	}

	js := macShellBridgeScript("tok123", "", "")
	if !strings.Contains(js, "syncMenuState:") || !strings.Contains(js, shellapi.MenuStateURL) || !strings.Contains(js, shellapi.TokenHeader) {
		t.Errorf("macShellBridgeScript missing syncMenuState wiring")
	}
}

func TestMacMenuStateStoreConcurrent(t *testing.T) {
	store := newMacMenuStateStore()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				on := (id+j)%2 == 0
				store.UpdateMenuUIState(shellapi.MenuUIState{
					SidebarOpen: on,
					Layout:      "vertical",
					Zen:         on,
					Turbo:       !on,
					SysProxyOn:  &on,
					RecentFiles: []shellapi.RecentFileItem{{Path: "/tmp/x.har", Name: "x.har", Abs: true}},
				})
				store.SetSysProxyActual(on)
				store.SetDocsStatus(on, "reason")
			}
		}(i)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				snap := store.Snapshot()
				_ = snap.effectiveSysProxyOn(false)
			}
		}()
	}
	wg.Wait()
}

func TestNativeMenuMultiLocaleAndV120Parity(t *testing.T) {
	st := newMacMenuStateStore().Snapshot()
	kernel := uisrv.MenuKernelSnapshot{}
	zh := buildTopLevelMacMenuModel("zh-CN", st, kernel, false)
	en := buildTopLevelMacMenuModel("en", st, kernel, false)

	if zh[1].Title != "文件" {
		t.Fatalf("zh-CN file menu title = %q, want 文件", zh[1].Title)
	}
	if en[1].Title == zh[1].Title || en[1].Title == "" {
		t.Fatalf("en file menu title = %q, expected localized English distinct from %q", en[1].Title, zh[1].Title)
	}

	// Verify v1.2.0 mobileconfig export exists under Cert > Export
	certMenu := findTopMenu(t, zh, "证书")
	exportMenu := findMenuItem(t, certMenu.Submenu, "导出CA证书")
	hasMobileConfig := false
	for _, it := range exportMenu.Submenu {
		if it.Action.ID == "cert.export" && it.Action.Arg == "mobileconfig" {
			hasMobileConfig = true
			break
		}
	}
	if !hasMobileConfig {
		t.Errorf("expected cert.export mobileconfig item in Cert > Export submenu")
	}

	// Verify v1.2.0 Quick Bar is enabled (view.quickbar)
	viewMenu := findTopMenu(t, zh, "视图")
	foundQB := false
	for _, it := range viewMenu.Submenu {
		if it.Action.ID == "view.quickbar" && it.Enabled {
			foundQB = true
			break
		}
	}
	if !foundQB {
		t.Errorf("expected enabled view.quickbar item in View menu")
	}
}
