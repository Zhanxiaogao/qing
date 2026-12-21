//go:build darwin

package main

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"qing/core/internal/shellapi"
	"qing/core/internal/shellgeom"
	"qing/core/internal/winmgr"
)

// 工单 #8 的可测接缝（Wails 适配层本身按 spec 约定不做自动化测试，走人工清单）：
//
// 1. token 生成——/api/shell/* 的凭据：定长 hex、不含引号/反斜杠（可内嵌 JS 字面量）、
// 多次调用互不相同。
// 2. 桥注入串——含 token、无占位符残留、携带本窗身份；注入集=shellapi.BridgeJS 模板
// 的渲染产物（排除名单由 shellapi 包测试锁定，这里只锁「渲染正确」）。
// 3. ShowRequest → Wails 选项映射（纯函数）——URL 拼接、几何换算、窗口唯一名。
// 4. 主窗启动选项构造（纯函数）——几何记忆恢复 vs 默认 1440×900 居中。

// ————— 接缝 1：token 生成 —————

func TestNewShellToken(t *testing.T) {
	tok, err := newShellToken()
	if err != nil {
		t.Fatalf("newShellToken() 返回错误: %v", err)
	}
	if len(tok) != 32 {
		t.Errorf("token 长度 = %d， want 32（16 字节 hex）", len(tok))
	}
	if _, err := hex.DecodeString(tok); err != nil {
		t.Errorf("token 不是合法 hex（含非 [0-9a-f] 字符）: %q: %v", tok, err)
	}
	// 渲染进 JS 字符串字面量的硬约束：不含引号/反斜杠（hex 字符集天然满足，此处
	// 显式断言以防未来换 base64url 之类实现时回归）。
	if strings.ContainsAny(tok, "'\"\\") {
		t.Errorf("token 含引号或反斜杠，无法安全内嵌 JS 字面量: %q", tok)
	}
	// 唯一性：两次生成互不相同（16 字节随机数碰撞概率可忽略）。
	tok2, err := newShellToken()
	if err != nil {
		t.Fatalf("newShellToken() 第二次返回错误: %v", err)
	}
	if tok == tok2 {
		t.Error("两次生成的 token 相同——随机源未生效")
	}
}

// ————— 接缝 2.5：主题 → 窗口底色映射（工单 #11 批次⑥） —————

// TestThemeBackgroundColour 锁定主题→Wails 窗口底色映射：取值与前端 index.html
// 的 --bg、Windows 壳 webViewBgHex 完全一致（深色 #2b2b2b / 浅色 #ffffff），
// Alpha 恒 255（NSWindow 底色必须不透明，否则首帧透出桌面）。非 light 一律按
// 深色兜底——与 Windows 壳 webViewBgHex 的判定方向一致（unknown ≠ light → dark）。
func TestThemeBackgroundColour(t *testing.T) {
	cases := []struct {
		effective string
		want      application.RGBA
	}{
		{"dark", application.RGBA{Red: 0x2b, Green: 0x2b, Blue: 0x2b, Alpha: 255}},
		{"light", application.RGBA{Red: 0xff, Green: 0xff, Blue: 0xff, Alpha: 255}},
		{"", application.RGBA{Red: 0x2b, Green: 0x2b, Blue: 0x2b, Alpha: 255}},
		{"system", application.RGBA{Red: 0x2b, Green: 0x2b, Blue: 0x2b, Alpha: 255}},
		{"bogus", application.RGBA{Red: 0x2b, Green: 0x2b, Blue: 0x2b, Alpha: 255}},
	}
	for _, tc := range cases {
		got := themeBackgroundColour(tc.effective)
		if got != tc.want {
			t.Errorf("themeBackgroundColour(%q) = %+v, want %+v", tc.effective, got, tc.want)
		}
	}
}

// TestChildWindowOptionsBackgroundColour 子窗建窗选项必须携带当前主题底色：
// Wails 在窗口创建路径上以 options.BackgroundColour 涂 NSWindow 底色
// （webview_window_darwin_purego.go:469 run → setBackgroundColour），不设的话
// 零值 {0,0,0,0} 落成近白首帧——深色主题下「窗口已现、页面未画」的白闪
// （Windows 壳 QING_WEBVIEW_BG 补丁的 mac 等价物，工单 #11 批次⑥）。
func TestChildWindowOptionsBackgroundColour(t *testing.T) {
	req := winmgr.ShowRequest{
		Name: "openSettingsWindow",
		Path: "/settings",
		Geom: shellgeom.Geom{X: 0, Y: 0, W: 800, H: 600},
	}
	spec, ok := shellapi.ByName("openSettingsWindow")
	if !ok {
		t.Fatal("ByName(openSettingsWindow) 未找到")
	}
	opts := childWindowOptions(req, spec, "127.0.0.1:9001", "BRIDGE_JS", "dark")
	if opts.BackgroundColour != (application.RGBA{Red: 0x2b, Green: 0x2b, Blue: 0x2b, Alpha: 255}) {
		t.Errorf("深色主题子窗底色 = %+v, want #2b2b2b", opts.BackgroundColour)
	}
	optsLight := childWindowOptions(req, spec, "127.0.0.1:9001", "BRIDGE_JS", "light")
	if optsLight.BackgroundColour != (application.RGBA{Red: 0xff, Green: 0xff, Blue: 0xff, Alpha: 255}) {
		t.Errorf("浅色主题子窗底色 = %+v, want #ffffff", optsLight.BackgroundColour)
	}
}

// TestMainWindowOptionsBackgroundColour 主窗同理：启动瞬间（页面首帧前）的底色
// 与当前主题一致，启动无白闪（工单 #11 验收：启动时窗口底色与当前主题一致）。
func TestMainWindowOptionsBackgroundColour(t *testing.T) {
	g := shellgeom.Geom{X: 0, Y: 0, W: 1280, H: 800}
	opts := mainWindowOptions("127.0.0.1:9001", "BRIDGE_JS", g, true, "dark")
	if opts.BackgroundColour != (application.RGBA{Red: 0x2b, Green: 0x2b, Blue: 0x2b, Alpha: 255}) {
		t.Errorf("深色主题主窗底色 = %+v, want #2b2b2b", opts.BackgroundColour)
	}
	optsLight := mainWindowOptions("127.0.0.1:9001", "BRIDGE_JS", shellgeom.Geom{}, false, "light")
	if optsLight.BackgroundColour != (application.RGBA{Red: 0xff, Green: 0xff, Blue: 0xff, Alpha: 255}) {
		t.Errorf("浅色主题主窗底色 = %+v, want #ffffff", optsLight.BackgroundColour)
	}
}

// ————— 接缝 2：桥注入串渲染 —————

func TestBridgeForWindow(t *testing.T) {
	tok := "0123456789abcdef0123456789abcdef"
	js := bridgeForWindow(tok, "openSettingsWindow", "")

	if !strings.Contains(js, tok) {
		t.Error("注入串未携带 token（/api/shell/* 请求会被 401 拒绝）")
	}
	for _, ph := range []string{
		shellapi.TokenPlaceholder, shellapi.SelfNamePlaceholder, shellapi.SelfIDPlaceholder,
	} {
		if strings.Contains(js, ph) {
			t.Errorf("注入串残留占位符 %s——前端会拿到字面占位符而非真实值", ph)
		}
	}
	if !strings.Contains(js, "openSettingsWindow") {
		t.Error("注入串未携带本窗身份 SELF_NAME")
	}

	// 多实例身份也要原样渲染（rewriteedit/bpedit 按 id 区分自关闭目标）。
	js2 := bridgeForWindow(tok, "openRewriteEditWindow", "rule-1")
	if !strings.Contains(js2, "rule-1") {
		t.Error("多实例窗口的注入串未携带 SELF_ID")
	}

	// 主窗身份：SELF_NAME/SelfID 均为空串占位（前端不会从主窗调自关闭函数，
	// 桥的 open 函数集与子窗相同）。
	jsMain := bridgeForWindow(tok, "", "")
	if !strings.Contains(jsMain, tok) {
		t.Error("主窗注入串未携带 token")
	}
}

// ————— 接缝 3：ShowRequest → Wails 选项（纯函数） —————

func TestChildWindowOptions(t *testing.T) {
	req := winmgr.ShowRequest{
		Name: "openSettingsWindow",
		Path: "/settings",
		Geom: shellgeom.Geom{X: 120, Y: 80, W: 800, H: 600},
	}
	opts := childWindowOptions(req, shellapi.Spec{Name: "openSettingsWindow"}, "127.0.0.1:9001", "BRIDGE_JS", "dark")

	if opts.URL != "http://127.0.0.1:9001/settings" {
		t.Errorf("URL = %q, want http://127.0.0.1:9001/settings", opts.URL)
	}
	if opts.Width != 800 || opts.Height != 600 {
		t.Errorf("尺寸 = %dx%d, want 800x600", opts.Width, opts.Height)
	}
	if opts.X != 120 || opts.Y != 80 {
		t.Errorf("位置 = (%d,%d), want (120,80)", opts.X, opts.Y)
	}
	// 显式 X/Y 必须配 WindowXY：否则 InitialPosition 零值 = WindowCentered，
	// Wails 会忽略 X/Y 直接居中（几何记忆失效）。
	if opts.InitialPosition != application.WindowXY {
		t.Errorf("InitialPosition = %d, want WindowXY(%d)", opts.InitialPosition, application.WindowXY)
	}
	if opts.JS != "BRIDGE_JS" {
		t.Errorf("JS 桥未随选项注入: %q", opts.JS)
	}
	if opts.Name != "openSettingsWindow" {
		t.Errorf("Name = %q, want openSettingsWindow（单实例窗口名=Spec 名）", opts.Name)
	}
	// Spec 未给标题的窗口回退壳默认标题 "qing"。
	if opts.Title != "qing" {
		t.Errorf("Title = %q, want qing（Spec.Title 空 = 壳默认标题）", opts.Title)
	}
}

func TestChildWindowOptionsMultiInstanceName(t *testing.T) {
	// 多实例窗口的 Wails Name 必须按 id 唯一，否则窗口注册表键冲突。
	req := winmgr.ShowRequest{
		Name: "openRewriteEditWindow",
		ID:   "rule-1",
		Path: "/rewriteedit?id=rule-1",
		Geom: shellgeom.Geom{X: 0, Y: 0, W: 820, H: 760},
	}
	opts := childWindowOptions(req, shellapi.Spec{Name: "openRewriteEditWindow"}, "127.0.0.1:9001", "BRIDGE_JS", "dark")
	if opts.Name != "openRewriteEditWindow#rule-1" {
		t.Errorf("Name = %q, want openRewriteEditWindow#rule-1", opts.Name)
	}
	if opts.URL != "http://127.0.0.1:9001/rewriteedit?id=rule-1" {
		t.Errorf("URL = %q, want 含 ?id= 的多实例路由", opts.URL)
	}
}

// 最小尺寸：按 shellapi 三档真源（主窗 760×540、常规子窗 640×480、极简子窗 440×380）。
func TestChildWindowOptionsMinSize(t *testing.T) {
	reqStd := winmgr.ShowRequest{
		Name: "openSettingsWindow",
		Path: "/settings",
		Geom: shellgeom.Geom{X: 0, Y: 0, W: 800, H: 600},
	}
	optsStd := childWindowOptions(reqStd, shellapi.Spec{Name: "openSettingsWindow"}, "127.0.0.1:9001", "BRIDGE_JS", "dark")
	if optsStd.MinWidth != int(shellapi.MinChildStandardW) || optsStd.MinHeight != int(shellapi.MinChildStandardH) {
		t.Errorf("常规子窗最小尺寸 = %dx%d, want %dx%d", optsStd.MinWidth, optsStd.MinHeight, shellapi.MinChildStandardW, shellapi.MinChildStandardH)
	}

	reqCompact := winmgr.ShowRequest{
		Name: "openQRWindow",
		Path: "/qr",
		Geom: shellgeom.Geom{X: 0, Y: 0, W: 720, H: 560},
	}
	specQR, _ := shellapi.ByName("openQRWindow")
	optsCompact := childWindowOptions(reqCompact, specQR, "127.0.0.1:9001", "BRIDGE_JS", "dark")
	if optsCompact.MinWidth != int(shellapi.MinChildCompactW) || optsCompact.MinHeight != int(shellapi.MinChildCompactH) {
		t.Errorf("极简子窗最小尺寸 = %dx%d, want %dx%d", optsCompact.MinWidth, optsCompact.MinHeight, shellapi.MinChildCompactW, shellapi.MinChildCompactH)
	}

	// 小屏工作区动态 90% 封顶（如 600×500 → 540×450）。
	tinyWork := shellgeom.WorkArea{Left: 0, Top: 25, Right: 600, Bottom: 525}
	optsTiny := childWindowOptionsWithWorkArea(reqStd, shellapi.Spec{Name: "openSettingsWindow"}, "127.0.0.1:9001", "BRIDGE_JS", "dark", tinyWork)
	if optsTiny.MinWidth != 540 || optsTiny.MinHeight != 450 {
		t.Errorf("小屏子窗动态最小尺寸 = %dx%d, want 540x450", optsTiny.MinWidth, optsTiny.MinHeight)
	}
}

func TestMainWindowOptionsMinSize(t *testing.T) {
	g := shellgeom.Geom{X: 0, Y: 0, W: 1280, H: 800}
	opts := mainWindowOptions("127.0.0.1:9001", "BRIDGE_JS", g, true, "dark")
	if opts.MinWidth != int(shellapi.MinMainW) || opts.MinHeight != int(shellapi.MinMainH) {
		t.Errorf("主窗最小尺寸 = %dx%d, want %dx%d", opts.MinWidth, opts.MinHeight, shellapi.MinMainW, shellapi.MinMainH)
	}
	// 无几何记忆的默认分支同样要有主窗最小尺寸。
	opts2 := mainWindowOptions("127.0.0.1:9001", "BRIDGE_JS", shellgeom.Geom{}, false, "dark")
	if opts2.MinWidth != int(shellapi.MinMainW) || opts2.MinHeight != int(shellapi.MinMainH) {
		t.Errorf("主窗默认分支最小尺寸 = %dx%d, want %dx%d", opts2.MinWidth, opts2.MinHeight, shellapi.MinMainW, shellapi.MinMainH)
	}
	// 历史记忆小于主窗最小尺寸时自动抬升至 760×540。
	small := shellgeom.Geom{X: 20, Y: 30, W: 600, H: 400}
	optsSmall := mainWindowOptions("127.0.0.1:9001", "BRIDGE_JS", small, true, "dark")
	if optsSmall.Width != int(shellapi.MinMainW) || optsSmall.Height != int(shellapi.MinMainH) {
		t.Errorf("小记忆主窗尺寸 = %dx%d, want 抬升至 %dx%d", optsSmall.Width, optsSmall.Height, shellapi.MinMainW, shellapi.MinMainH)
	}
	// 小屏工作区（1280×720，可见工作区 1280×660）：无记忆默认 1440×900 封顶到 90% = 1152×594 并居中。
	smallWork := shellgeom.WorkArea{Left: 0, Top: 25, Right: 1280, Bottom: 685}
	optsCap := mainWindowOptionsWithWorkArea("127.0.0.1:9001", "BRIDGE_JS", shellgeom.Geom{}, false, "dark", smallWork)
	if optsCap.Width != 1152 || optsCap.Height != 594 {
		t.Errorf("小屏主窗默认封顶尺寸 = %dx%d, want 1152x594", optsCap.Width, optsCap.Height)
	}
	if optsCap.InitialPosition != application.WindowXY {
		t.Errorf("有工作区居中时 InitialPosition = %d, want WindowXY", optsCap.InitialPosition)
	}
	// 出屏记忆自愈为工作区内居中默认。
	off := shellgeom.Geom{X: 3000, Y: 100, W: 1000, H: 600}
	optsOff := mainWindowOptionsWithWorkArea("127.0.0.1:9001", "BRIDGE_JS", off, true, "dark", smallWork)
	if optsOff.Width != 1152 || optsOff.Height != 594 || optsOff.X < 0 || optsOff.Y < 25 {
		t.Errorf("出屏主窗自愈 = (%d,%d) %dx%d, want 工作区内 1152x594", optsOff.X, optsOff.Y, optsOff.Width, optsOff.Height)
	}
}

// TestChildWindowOptionsMultiInstanceTitle 详情类窗口标题对齐 Windows 壳：
// rewriteeditwindow_windows.go:48 / bpeditwindow_windows.go:47 的空名回退标题
// （动态「编辑：<名>」依赖 Bind 第二参数，桥未转发，见 shellapi.Spec.Title 注释）。
// 多实例并排编辑时窗口菜单/调度中心全显示 "qing" 无法区分窗口，标题必须落库。
func TestChildWindowOptionsMultiInstanceTitle(t *testing.T) {
	cases := []struct {
		name string
		spec shellapi.Spec
		want string
	}{
		{"openRewriteEditWindow", shellapi.Spec{Name: "openRewriteEditWindow", Title: "重写详情 — qing"}, "重写详情 — qing"},
		{"openBreakpointEditWindow", shellapi.Spec{Name: "openBreakpointEditWindow", Title: "断点详情 — qing"}, "断点详情 — qing"},
	}
	for _, tc := range cases {
		req := winmgr.ShowRequest{Name: tc.name, ID: "x1", Path: "/x?id=x1"}
		opts := childWindowOptions(req, tc.spec, "127.0.0.1:9001", "BRIDGE_JS", "dark")
		if opts.Title != tc.want {
			t.Errorf("%s Title = %q, want %q（与 Windows 空名回退标题一致）", tc.name, opts.Title, tc.want)
		}
	}
}

// ————— 接缝 4：主窗启动选项构造（纯函数） —————

func TestMainWindowOptionsWithGeom(t *testing.T) {
	g := shellgeom.Geom{X: 40, Y: 30, W: 1280, H: 800, Maximized: false}
	opts := mainWindowOptions("127.0.0.1:9001", "BRIDGE_JS", g, true, "dark")

	if opts.X != 40 || opts.Y != 30 || opts.Width != 1280 || opts.Height != 800 {
		t.Errorf("几何 = (%d,%d) %dx%d, want (40,30) 1280x800", opts.X, opts.Y, opts.Width, opts.Height)
	}
	if opts.InitialPosition != application.WindowXY {
		t.Error("有几何记忆时 InitialPosition 必须 = WindowXY，否则 X/Y 被 Wails 忽略")
	}
	if opts.StartState != application.WindowStateNormal {
		t.Error("未最大化记忆时不应带 StartState")
	}
	if opts.URL != "http://127.0.0.1:9001/" {
		t.Errorf("URL = %q, want http://127.0.0.1:9001/", opts.URL)
	}
	if opts.JS != "BRIDGE_JS" {
		t.Error("主窗也必须注入桥（主窗开子窗、右键菜单能力探测都依赖它）")
	}
}

func TestMainWindowOptionsDefault(t *testing.T) {
	opts := mainWindowOptions("127.0.0.1:9001", "BRIDGE_JS", shellgeom.Geom{}, false, "dark")

	// 无记忆默认 1440×900 居中（工单 #8 约定；替换原骨架的 1280×800）。
	if opts.Width != 1440 || opts.Height != 900 {
		t.Errorf("默认尺寸 = %dx%d, want 1440x900", opts.Width, opts.Height)
	}
	if opts.InitialPosition != application.WindowCentered {
		t.Error("无几何记忆时应交由 Wails 居中（WindowCentered）")
	}
	if opts.URL != "http://127.0.0.1:9001/" {
		t.Errorf("URL = %q, want http://127.0.0.1:9001/", opts.URL)
	}
}

func TestMainWindowOptionsMaximized(t *testing.T) {
	g := shellgeom.Geom{X: 0, Y: 0, W: 1728, H: 1000, Maximized: true}
	opts := mainWindowOptions("127.0.0.1:9001", "BRIDGE_JS", g, true, "dark")
	if opts.StartState != application.WindowStateMaximised {
		t.Error("Maximized=true 的几何记忆应恢复为最大化启动态")
	}
}

// ————— 接缝 5：子窗关闭策略钩子（onChildWindowClosing） —————
//
// Windows 壳的关窗决策在窗口自身消息处理（WM_CLOSE → wndproc）内同步走完：
// destroyOnClose 类当场 forceCloseChildWindow + resetHandle，不存在「延迟关闭」。
// mac 的等价同步点是 WindowClosing 钩子（先于 Wails 内建关闭监听同步执行），
// 这里锁定两条分支的可观测行为：
//
// - 详情类（rewriteedit/bpedit，DestroyOnClose）：放行默认关闭（不 Cancel），
// 同步撤销适配层登记 + 同步派发 mgr.Close——winmgr 侧活窗登记先于内建销毁
// 拆除，红绿灯关闭后立刻重开同一 id 必然全新开窗，迟到关闭拆不到新窗。
// - 普通类：否决默认关闭（Cancel，窗口保活），异步派发（Hide 会 InvokeSync
// 到主线程，钩子正运行在事件派发中，同步调用会死锁）。
// - intentClose（壳主动 Destroy）：不否决、不派发、不动登记（Destroy 自理）。

// newClosingTestPlatform 构造一个不依赖 Wails app 的适配层（关闭钩子路径不触达
// p.app——retire/早退分支都只动适配层自有登记），并登记一个待关闭的子窗条目。
func newClosingTestPlatform(t *testing.T, name, id string) (*winPlatform, *platWindow) {
	t.Helper()
	p := newWinPlatform(nil, "", "token", shellgeom.Geom{}, false, nil)
	entry := &platWindow{}
	p.mu.Lock()
	p.registry[windowName(name, id)] = entry
	p.childUnhook[windowName(name, id)] = []func(){}
	p.mu.Unlock()
	return p, entry
}

func TestOnChildWindowClosingDestroyRetiresAndDispatchesSync(t *testing.T) {
	const name, id = "openRewriteEditWindow", "r1"
	p, entry := newClosingTestPlatform(t, name, id)
	sink := make(chan string, 1)
	p.setSinks(func(n, i string) { sink <- n + "#" + i }, nil)

	ev := application.NewWindowEvent()
	p.onChildWindowClosing(name, id, true, entry, ev)

	// 放行默认关闭：内建监听将销毁窗口（不 Cancel）。
	if ev.IsCancelled() {
		t.Error("详情类关闭不应否决默认关闭（Cancel 会让窗口永远关不掉）")
	}
	// 适配层登记同步撤销：随后的 mgr.Close → platform.Destroy 走 entry==nil
	// 早退，不触达任何 Wails 调用（同步派发安全的前提）。
	p.mu.Lock()
	_, regOK := p.registry[windowName(name, id)]
	_, hookOK := p.childUnhook[windowName(name, id)]
	p.mu.Unlock()
	if regOK || hookOK {
		t.Error("详情类关闭事件必须同步撤销适配层登记（registry/childUnhook）")
	}
	// mgr.Close 同步派发完成（未进 goroutine）：红绿灯关闭返回时 winmgr 侧
	// 登记已拆除，此刻重开同一 id 必然全新开窗。
	select {
	case got := <-sink:
		if got != name+"#"+id {
			t.Errorf("派发目标 = %q, want %q#%s", got, name, id)
		}
	default:
		t.Error("详情类关闭必须同步派发 mgr.Close（异步派发存在「迟到关闭拆新窗」竞态）")
	}
}

func TestOnChildWindowClosingHideCancelsAndDispatchesAsync(t *testing.T) {
	const name, id = "openSettingsWindow", ""
	p, entry := newClosingTestPlatform(t, name, id)
	sink := make(chan string, 1)
	p.setSinks(func(n, i string) { sink <- n + "#" + i }, nil)

	ev := application.NewWindowEvent()
	p.onChildWindowClosing(name, id, false, entry, ev)

	// 否决默认关闭：窗口保活（winmgr 随后 Hide 进隐藏 LRU）。
	if !ev.IsCancelled() {
		t.Error("普通类关闭必须否决默认关闭（Cancel），否则窗口被内建监听销毁")
	}
	// 登记保留：窗口仍活着，后续 Focus/Hide/几何上报都要找得到它。
	p.mu.Lock()
	_, regOK := p.registry[windowName(name, id)]
	p.mu.Unlock()
	if !regOK {
		t.Error("普通类关闭只隐藏不销毁，适配层登记必须保留")
	}
	// 派发是异步的：钩子返回的瞬间 mgr.Close 尚未执行（Hide 的 InvokeSync 若
	// 同步执行会死锁）；短暂等待后应送达。
	select {
	case <-sink:
		t.Error("普通类关闭不得同步派发（事件线程上同步调 Manager 会死锁）")
	default:
	}
	select {
	case got := <-sink:
		if got != name+"#"+id {
			t.Errorf("异步派发目标 = %q, want %q#%s", got, name, id)
		}
	case <-time.After(time.Second):
		t.Error("普通类关闭的 mgr.Close 派发丢失")
	}
}

func TestOnChildWindowClosingIntentCloseIsNoop(t *testing.T) {
	const name, id = "openBreakpointEditWindow", "b1"
	p, entry := newClosingTestPlatform(t, name, id)
	entry.intentClose = true // 壳主动 Destroy 的在途关闭：Destroy 自理一切
	sink := make(chan string, 1)
	p.setSinks(func(n, i string) { sink <- n + "#" + i }, nil)

	ev := application.NewWindowEvent()
	p.onChildWindowClosing(name, id, true, entry, ev)

	if ev.IsCancelled() {
		t.Error("intentClose 不应否决（Destroy 需要内建监听放行销毁）")
	}
	p.mu.Lock()
	_, regOK := p.registry[windowName(name, id)]
	p.mu.Unlock()
	if !regOK {
		t.Error("intentClose 分支不得动登记（Destroy 负责拆除）")
	}
	select {
	case <-sink:
		t.Error("intentClose 分支不得再派发 mgr.Close（Destroy 已在处理，重复派发会回环）")
	default:
	}
}

// ————— 接缝 6：主窗关闭钩子（onMainWindowClosing，工单 #12） —————
//
// 主窗红绿灯关闭 = 退出链入口：否决默认关闭（Cancel，暂缓销毁）并异步启动退出链
// （flush → 级联 → quit）。两条放行分支：
// - mainExiting（退出链已进入 quitting，app.Quit/cleanup 正在拆主窗）：放行内建
// 默认关闭，否则主窗永远销毁不掉、应用挂在半退出状态；
// - 未接线退出链（防御）：放行旧行为（销毁主窗 → 末窗自动退出 → api.Shutdown）。

func TestOnMainWindowClosingCancelsAndLaunchesExitChain(t *testing.T) {
	p := newWinPlatform(nil, "", "token", shellgeom.Geom{}, false, nil)
	sink := make(chan struct{}, 1)
	p.setMainExitSink(func() { sink <- struct{}{} })

	ev := application.NewWindowEvent()
	p.onMainWindowClosing(ev)

	if !ev.IsCancelled() {
		t.Error("主窗关闭必须否决默认关闭（Cancel），退出链收尾前窗口保活")
	}
	select {
	case <-sink:
	case <-time.After(time.Second):
		t.Error("退出链入口未启动（必须异步派发，事件线程上同步跑链会死锁）")
	}
}

func TestOnMainWindowClosingPassesThroughWhenQuitting(t *testing.T) {
	p := newWinPlatform(nil, "", "token", shellgeom.Geom{}, false, nil)
	sinkCalled := false
	p.setMainExitSink(func() { sinkCalled = true })
	p.markMainExiting() // 退出链 quitting 阶段：app.Quit 的 cleanup 正在拆主窗

	ev := application.NewWindowEvent()
	p.onMainWindowClosing(ev)

	if ev.IsCancelled() {
		t.Error("退出中的主窗关闭不得否决（放行内建销毁，否则应用挂在半退出）")
	}
	if sinkCalled {
		t.Error("退出中不得再启动退出链（单次执行由状态机保证，壳层不再派发）")
	}
}

func TestOnMainWindowClosingPassesThroughWithoutExitChain(t *testing.T) {
	p := newWinPlatform(nil, "", "token", shellgeom.Geom{}, false, nil)

	ev := application.NewWindowEvent()
	p.onMainWindowClosing(ev)

	if ev.IsCancelled() {
		t.Error("未接线退出链时必须放行默认关闭（销毁主窗 → 末窗自动退出的旧行为）")
	}
}

func TestWindowOptionsMacTitleBarAndAppearance(t *testing.T) {
	mainOpts := mainWindowOptions("127.0.0.1:9001", "JS", shellgeom.Geom{}, false, "light")
	if !mainOpts.Mac.TitleBar.AppearsTransparent || !mainOpts.Mac.TitleBar.FullSizeContent {
		t.Errorf("主窗应启用 MacTitleBarHidden 一体标题栏: %+v", mainOpts.Mac.TitleBar)
	}
	if mainOpts.Mac.InvisibleTitleBarHeight != 0 {
		t.Errorf("InvisibleTitleBarHeight 必须为 0 以免吞掉菜单栏点击，got %d", mainOpts.Mac.InvisibleTitleBarHeight)
	}
	if mainOpts.Mac.Appearance != application.NSAppearanceNameAqua {
		t.Errorf("浅色主题 Appearance = %q, want NSAppearanceNameAqua", mainOpts.Mac.Appearance)
	}
	if !mainOpts.DefaultContextMenuDisabled {
		t.Error("应禁用默认浏览器右键菜单")
	}
	spec, _ := shellapi.ByName("openSettingsWindow")
	childOpts := childWindowOptions(winmgr.ShowRequest{Name: spec.Name, Path: spec.Path, Geom: shellgeom.Geom{W: 800, H: 600}}, spec, "127.0.0.1:9001", "JS", "dark")
	if childOpts.Mac.Appearance != application.NSAppearanceNameDarkAqua {
		t.Errorf("深色主题子窗 Appearance = %q, want NSAppearanceNameDarkAqua", childOpts.Mac.Appearance)
	}
	js := macShellBridgeScript("tok-abc", "", "")
	if !strings.Contains(js, "__qingMacShell") || !strings.Contains(js, "mac-shell") {
		t.Error("macShellBridgeScript 应注入 __qingMacShell 与 mac-shell 类")
	}
}
