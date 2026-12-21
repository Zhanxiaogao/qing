//go:build darwin

package main

// winplatform_darwin.go 是 winmgr（工单 #7 策略核心）的 Wails v3 薄适配层
// （mac-parity 工单 #8）：把 winmgr 的平台动作决策落到 Wails 窗口上，并承接
// 三件窗口层事实——
//
// 1. 桥注入：每个窗口（含主窗）创建时把 shellapi.RenderBridge 产物填进
// WebviewWindowOptions.JS。Wails 在窗口创建时自带一条
// OnWindowEvent(Mac.WebViewDidFinishNavigation) 监听（cgo 与 purego 后端
// 同构，webview_window_darwin.go:1755 / webview_window_darwin_purego.go:504），
// 页面导航完成后经 WKWebView evaluateJavaScript 执行该 JS、且每次导航都会
// 重放——注入时机由 Wails 保证，壳侧不需要自管轮询。注意不能用公开的
// ExecJS：它以「Wails runtime ready」消息为闸门，本壳前端是远程 origin
// （uisrv），该消息不可靠。
// 2. 关闭策略：窗口级 RegisterHook(events.Common.WindowClosing)。Wails v3.1
// 的 HandleWindowEvent 先同步跑 hook、event.Cancel 即终止后续派发——
// 否决后内建默认关闭监听（销毁+移除）不执行，窗口保活；隐藏类子窗取消
// 默认关闭后异步走 mgr.Close → Hide + LRU。darwin 用户点红绿灯关闭时，
// ObjC windowShouldClose 对隐藏窗口本就短路（windowIsHidden，v3.1.0 源码
// webview_window_darwin.m:488），与 Hide-LRU 语义天然对齐。
// 3. 几何上报：窗口 WindowDidMove/WindowDidResize 事件驱动 + 700ms 防抖
// （Windows 壳为 700ms 轮询 + 1200/1500ms 节流，本壳取事件驱动等价节奏），
// 子窗经 mgr.Remember 落 shellapi.Spec.GeomKeyFor 契约 key，主窗直接落
// main-window key。
//
// 死锁约束（winmgr.Platform 接口约定）：Platform 方法与窗口事件回调内**不得
// 同步回调 Manager**——mgr.Close 派发一律 go 出去，几何上报走防抖定时器线程。
//
// 主窗与子窗分轨：主窗不是 shellapi.Spec（不进子窗注册表、不经 winmgr），
// 几何自行 Load/Save（key=main-window，与 Windows 壳同名同 schema）；主窗关闭
// 即进入退出链（工单 #12：WindowClosing 否决默认关闭 → exitchain_darwin.go 的
// 状态机——服务端权威落盘（20s 兜底）→ winmgr.FinishClose 级联 → app.Quit，
// terminate 的 cleanup 内跑 api.Shutdown，见 main.go Options.OnShutdown 注释）。

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"qing/core/internal/i18n"
	"qing/core/internal/shellapi"
	"qing/core/internal/shellgeom"
	"qing/core/internal/winmgr"
)

// geomSaveDebounce 是几何落盘的防抖间隔：与 Windows 壳 trackChildGeom 的
// 700ms 轮询节奏同量级（拖拽/缩放停止后 700ms 落一次盘）。
const geomSaveDebounce = 700 * time.Millisecond

// mainWindowGeomKey 是主窗几何记忆 key（与 Windows 壳 mainWinGeomName 一致，
// 两端同 schema 同命名，未来配置迁移可直读）。
const mainWindowGeomKey = "main-window"

// defaultMainW / defaultMainH 是主窗默认尺寸（无几何记忆时居中开，与 shellapi 同源）。
const (
	defaultMainW = int(shellapi.DefaultMainW)
	defaultMainH = int(shellapi.DefaultMainH)
)

// screenToWorkArea 把 Wails Screen 的可见工作区转为 shellgeom.WorkArea（逻辑点）。
func screenToWorkArea(s *application.Screen) (shellgeom.WorkArea, bool) {
	if s == nil {
		return shellgeom.WorkArea{}, false
	}
	r := s.WorkArea
	if r.Width <= 0 || r.Height <= 0 {
		r = s.Bounds
	}
	if r.Width <= 0 || r.Height <= 0 {
		return shellgeom.WorkArea{}, false
	}
	return shellgeom.WorkArea{
		Left:   int32(r.X),
		Top:    int32(r.Y),
		Right:  int32(r.X + r.Width),
		Bottom: int32(r.Y + r.Height),
	}, true
}

// ————— 可测纯函数 —————

// themeBackgroundColour 把实际生效主题（"dark"/"light"，uisrv EffectiveTheme
// 契约）映射为 Wails 窗口底色。取值与前端 index.html 的 --bg、Windows 壳
// webViewBgHex（cmd/desktop/main.go:520-525）逐字一致：深色 #2b2b2b /
// 浅色 #ffffff。非 "light" 一律深色兜底——与 Windows 壳判定方向一致
// （unknown ≠ light → dark），Alpha 恒 255（NSWindow 底色必须不透明）。
//
// 用途（工单 #11 批次⑥）：建窗前按当前主题涂 NSWindow 底色（Wails 在窗口
// 创建路径上消费 WebviewWindowOptions.BackgroundColour，purego 后端
// webview_window_darwin_purego.go:469），消除「窗口已现、页面未画首帧」的
// 白闪——等价于 Windows 壳的 QING_WEBVIEW_BG / setWindowClassBackground；
// 主题变更时对所有存活窗口运行期重涂（SetBackgroundColour）。
func themeBackgroundColour(effective string) application.RGBA {
	if effective == "light" {
		return application.RGBA{Red: 0xff, Green: 0xff, Blue: 0xff, Alpha: 255}
	}
	return application.RGBA{Red: 0x2b, Green: 0x2b, Blue: 0x2b, Alpha: 255}
}

// newShellToken 生成 /api/shell/* 的校验 token：16 字节 crypto/rand 编码为
// 32 位小写 hex。hex 字符集天然不含引号/反斜杠，可直接内嵌 shellapi.RenderBridge
// 的 JS 字符串字面量（工单 #6：token 只注入桥与本地壳知晓）。
func newShellToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// bridgeForWindow 生成本窗要注入的桥脚本：RenderBridge 填 token 与本窗身份。
// 主窗 selfName/selfID 传空串（主窗不是 Spec，桥的自关闭函数在主窗无意义，
// uisrv 对空名按 unknown-window 拒绝，静默无害）。
func bridgeForWindow(token, selfName, selfID string) string {
	return shellapi.RenderBridge(token, selfName, selfID)
}

// windowName 返回窗口在 Wails 注册表中的唯一名：单实例窗口用 Spec 名，
// 多实例窗口（rewriteedit/bpedit）追加 "#<id>"，与 winmgr 的 winKey 命名空间对齐。
func windowName(name, id string) string {
	if id == "" {
		return name
	}
	return name + "#" + id
}

// themeMacAppearance 把生效主题映射为 macOS 原生 NSWindow 外观，使系统标题栏与深浅色同步。
func themeMacAppearance(effective string) application.MacAppearanceType {
	if effective == "light" {
		return application.NSAppearanceNameAqua
	}
	return application.NSAppearanceNameDarkAqua
}

// macShellBridgeScript 生成注入 mac 窗口的幂等脚本：包含 shellapi 桥、html.mac-shell 标记
// 以及一体标题栏所需的 __qingMacShell 拖拽/缩放入口。
func macShellBridgeScript(token, selfName, selfID string) string {
	base := bridgeForWindow(token, selfName, selfID)
	extra := `(function () {
  'use strict';
  try {
    if (document.documentElement) document.documentElement.classList.add('mac-shell');
  } catch (e) {}
  if (window.__qingBridgeToken === '` + token + `') return;
  window.__qingBridgeToken = '` + token + `';
  function postDZ(url) {
    try {
      var xhr = new XMLHttpRequest();
      xhr.open('POST', url, true);
      xhr.setRequestHeader('Content-Type', 'application/json');
      xhr.setRequestHeader('` + shellapi.TokenHeader + `', '` + token + `');
      xhr.send(JSON.stringify({ name: '` + selfName + `', id: '` + selfID + `' }));
      return true;
    } catch (e) {
      return false;
    }
  }
  window.__qingMacShell = {
    drag: function () { return postDZ('` + shellapi.WindowDragURL + `'); },
    zoom: function () { return postDZ('` + shellapi.WindowZoomURL + `'); },
    syncMenuState: function (payload) {
      try {
        var xhr = new XMLHttpRequest();
        xhr.open('POST', '` + shellapi.MenuStateURL + `', true);
        xhr.setRequestHeader('Content-Type', 'application/json');
        xhr.setRequestHeader('` + shellapi.TokenHeader + `', '` + token + `');
        xhr.send(JSON.stringify(payload || {}));
        return true;
      } catch (e) {
        return false;
      }
    }
  };
})();`
	return base + "\n" + extra
}

// childWindowOptions 把 winmgr 的开窗决策产物映射为 Wails 子窗选项（无工作区约束版本，单测与回退共用）。
func childWindowOptions(req winmgr.ShowRequest, spec shellapi.Spec, apiAddr, bridgeJS, effectiveTheme string, locale ...string) application.WebviewWindowOptions {
	return childWindowOptionsWithWorkArea(req, spec, apiAddr, bridgeJS, effectiveTheme, shellgeom.WorkArea{}, locale...)
}

// childWindowOptionsWithWorkArea 把 winmgr 的开窗决策产物映射为 Wails 子窗选项（纯函数）。
// 采用 MacTitleBarHidden（透明一体标题栏 + 原生红绿灯，InvisibleTitleBarHeight 必须为 0
// 以免 Wails 原生拖拽监视器吞掉菜单按钮点击），最小尺寸按目标屏工作区动态计算。
func childWindowOptionsWithWorkArea(req winmgr.ShowRequest, spec shellapi.Spec, apiAddr, bridgeJS, effectiveTheme string, work shellgeom.WorkArea, locale ...string) application.WebviewWindowOptions {
	loc := ""
	if len(locale) > 0 {
		loc = locale[0]
	}
	title := spec.LocalizedTitle(loc)
	minW, minH := spec.MinSize()
	effMinW, effMinH := shellgeom.EffectiveMinSize(minW, minH, 96, work)
	return application.WebviewWindowOptions{
		Name:                       windowName(req.Name, req.ID),
		Title:                      title,
		Width:                      int(req.Geom.W),
		Height:                     int(req.Geom.H),
		X:                          int(req.Geom.X),
		Y:                          int(req.Geom.Y),
		MinWidth:                   int(effMinW),
		MinHeight:                  int(effMinH),
		InitialPosition:            application.WindowXY,
		URL:                        "http://" + apiAddr + req.Path,
		JS:                         bridgeJS,
		BackgroundColour:           themeBackgroundColour(effectiveTheme),
		DefaultContextMenuDisabled: true,
		Mac: application.MacWindow{
			TitleBar:   application.MacTitleBarHidden,
			Appearance: themeMacAppearance(effectiveTheme),
			WebviewPreferences: application.MacWebviewPreferences{
				ApplicationNameForUserAgent: "qing",
			},
		},
	}
}

// mainWindowOptions 构造主窗启动选项（无工作区约束版本，单测与启动前阶段共用）。
func mainWindowOptions(apiAddr, bridgeJS string, geom shellgeom.Geom, hasGeom bool, effectiveTheme string) application.WebviewWindowOptions {
	return mainWindowOptionsWithWorkArea(apiAddr, bridgeJS, geom, hasGeom, effectiveTheme, shellgeom.WorkArea{})
}

// mainWindowOptionsWithWorkArea 构造主窗启动选项（纯函数）：
// 按目标屏工作区统一执行最小尺寸封顶、默认尺寸 90% 封顶与历史几何自愈。
func mainWindowOptionsWithWorkArea(apiAddr, bridgeJS string, geom shellgeom.Geom, hasGeom bool, effectiveTheme string, work shellgeom.WorkArea) application.WebviewWindowOptions {
	effMinW, effMinH := shellgeom.EffectiveMinSize(shellapi.MinMainW, shellapi.MinMainH, 96, work)
	resolved, usedSaved, _ := shellgeom.ResolveWindowGeom(
		geom, hasGeom,
		shellapi.DefaultMainW, shellapi.DefaultMainH,
		shellapi.MinMainW, shellapi.MinMainH,
		96, work,
	)
	opts := application.WebviewWindowOptions{
		Name:                       mainWindowGeomKey,
		Title:                      "qing",
		URL:                        "http://" + apiAddr + "/",
		JS:                         bridgeJS,
		Width:                      int(resolved.W),
		Height:                     int(resolved.H),
		MinWidth:                   int(effMinW),
		MinHeight:                  int(effMinH),
		BackgroundColour:           themeBackgroundColour(effectiveTheme),
		DefaultContextMenuDisabled: true,
		Mac: application.MacWindow{
			TitleBar:   application.MacTitleBarHidden,
			Appearance: themeMacAppearance(effectiveTheme),
			WebviewPreferences: application.MacWebviewPreferences{
				ApplicationNameForUserAgent: "qing",
			},
		},
	}
	if usedSaved {
		opts.X = int(resolved.X)
		opts.Y = int(resolved.Y)
		opts.InitialPosition = application.WindowXY
		if resolved.Maximized {
			opts.StartState = application.WindowStateMaximised
		}
		return opts
	}
	if work.Valid() {
		opts.X = int(resolved.X)
		opts.Y = int(resolved.Y)
		opts.InitialPosition = application.WindowXY
		return opts
	}
	opts.InitialPosition = application.WindowCentered
	return opts
}

// loadMainGeom 读主窗几何记忆（shellgeom main-window key）。失败返回 ok=false，
// 调用方走默认居中。
func loadMainGeom() (shellgeom.Geom, bool) {
	return shellgeom.Load(mainWindowGeomKey)
}

// ————— Wails 适配层 —————

// platWindow 是子窗注册表里的一条活窗记录。
type platWindow struct {
	w *application.WebviewWindow
	// intentClose 标记「壳正主动销毁此窗」（platform.Destroy 置位）：WindowClosing
	// 钩子放行默认关闭、也不再派发 mgr.Close，防止 mgr.Close → Destroy →
	// w.Close → WindowClosing → 再派发 的回环。
	intentClose bool
}

// winPlatform 实现 winmgr.Platform（编译期断言见文件尾）。持有一个子窗注册表
// （name/id → Wails 窗口）、主窗专用句柄，并承载几何防抖上报与主窗几何提供者。
type winPlatform struct {
	app     *application.App
	apiAddr string
	token   string

	// themeFn 是当前实际生效主题的提供者（返回 "dark"/"light"，uisrv
	// EffectiveThemeOrDefault 的进程内直读——与 GET /api/theme 同源同语义，
	// 建窗前取值即可，无需 HTTP 往返；工单 #11 批次⑥）。nil 时按 "dark"。
	// 用提供者而非缓存值：uisrv 在 cfgMu 内先写配置再 notifyTheme，建窗路径
	// 直读配置天然拿到最新值，不存在「通知未处理完就开新窗」的错色竞态。
	themeFn func() string

	// localeFn 返回当前生效语言，用于动态本地化子窗标题；nil 时回退系统语言。
	localeFn func() string

	// closeSink 是 mgr.Close（关闭策略决策落点）：WindowClosing 钩子里异步
	// 派发。rememberSink 是 mgr.Remember（子窗几何上报落点）。两者在 main
	// 构造 Manager 后经 setSinks 回填；窗口事件最早发生在 app.Run 之后，
	// 回填必然先行。
	closeSink    func(name, id string)
	rememberSink func(name, id string, g shellgeom.Geom)

	// mainExitSink 是退出链入口（exitChain.Begin，工单 #12）：主窗红绿灯关闭
	// 钩子里异步调用。mainExiting 标记退出链已进入 quitting（app.Quit 的
	// cleanup 正在拆主窗）：此刻主窗的关闭事件必须放行内建销毁，否则主窗永远
	// 销毁不掉、应用挂在半退出状态。两者在 main 构造退出链后经
	// setMainExitSink 回填；窗口事件最早发生在 app.Run 之后，回填必然先行。
	mainExitSink func()
	mainExiting  bool

	mu       sync.Mutex
	registry map[string]*platWindow
	// childUnhook 是子窗事件钩子的撤销函数表（key=windowName）。
	childUnhook map[string][]func()
	// geomTimers 是子窗几何防抖定时器表（key=windowName；fire 后自删）。
	geomTimers map[string]*time.Timer
	// mainGeomTimer 是主窗几何防抖定时器。
	mainGeomTimer *time.Timer

	// mainWin 是主窗句柄（createMainWindow 填充；主窗不进子窗注册表）。
	mainWin *application.WebviewWindow
	// mainWinUnhook 是主窗几何事件钩子的撤销函数。
	mainWinUnhook []func()
	// startupMainGeom 是启动时读盘的主窗几何（主窗 impl 未就绪时，
	// MainGeom 提供者的回退值）。
	startupMainGeom   shellgeom.Geom
	startupMainGeomOK bool
}

// 编译期锁定：winPlatform 是 winmgr.Platform 的实现。
var _ winmgr.Platform = (*winPlatform)(nil)

// newWinPlatform 构造适配层。startupMainGeom/OK 为启动时读到的主窗几何记忆
// （读不到传零值 false）；themeFn 为当前生效主题提供者（可 nil，nil 按 "dark"）。
func newWinPlatform(app *application.App, apiAddr, token string, startupMainGeom shellgeom.Geom, startupMainGeomOK bool, themeFn func() string) *winPlatform {
	return &winPlatform{
		app:               app,
		apiAddr:           apiAddr,
		token:             token,
		themeFn:           themeFn,
		registry:          map[string]*platWindow{},
		childUnhook:       map[string][]func(){},
		geomTimers:        map[string]*time.Timer{},
		startupMainGeom:   startupMainGeom,
		startupMainGeomOK: startupMainGeomOK,
	}
}

// currentTheme 返回当前实际生效主题；提供者未接（nil）按 "dark"（uisrv 出厂默认）。
func (p *winPlatform) currentTheme() string {
	if p.themeFn == nil {
		return "dark"
	}
	return p.themeFn()
}

// currentLocale 返回当前生效语言；未注入时回退系统语言。
func (p *winPlatform) currentLocale() string {
	if p.localeFn != nil {
		if loc := p.localeFn(); loc != "" {
			return loc
		}
	}
	return i18n.EffectiveSystemLocale()
}

// setLocaleProvider 注册语言提供者（main 在 uisrv 就绪后调用）。
func (p *winPlatform) setLocaleProvider(fn func() string) {
	p.localeFn = fn
}

// applyLocale 动态更新全部已打开子窗的原生标题。主窗标题恒为 "qing"，绝不修改。
func (p *winPlatform) applyLocale(effective string) {
	p.mu.Lock()
	type target struct {
		w    *application.WebviewWindow
		name string
	}
	targets := make([]target, 0, len(p.registry))
	for k, entry := range p.registry {
		name := k
		if idx := strings.IndexByte(k, '#'); idx >= 0 {
			name = k[:idx]
		}
		targets = append(targets, target{w: entry.w, name: name})
	}
	p.mu.Unlock()
	for _, t := range targets {
		if _, alive := p.app.Window.GetByID(t.w.ID()); !alive {
			continue
		}
		if spec, ok := shellapi.ByName(t.name); ok {
			t.w.SetTitle(spec.LocalizedTitle(effective))
		}
	}
}

// setSinks 回填 Manager 的 Close / Remember 落点（main 在 winmgr.New 之后、
// app.Run 之前调用）。
func (p *winPlatform) setSinks(closeSink func(name, id string), rememberSink func(name, id string, g shellgeom.Geom)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closeSink = closeSink
	p.rememberSink = rememberSink
}

// setMainExitSink 回填退出链入口（exitChain.Begin；main 在构造退出链后、
// app.Run 之前调用）。nil = 未接线（主窗关闭走旧行为）。
func (p *winPlatform) setMainExitSink(fn func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mainExitSink = fn
}

// markMainExiting 标记退出链进入 quitting 阶段：此后主窗的关闭事件放行内建
// 销毁（退出链的 quit seam 在 app.Quit 之前调用本方法）。
func (p *winPlatform) markMainExiting() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mainExiting = true
}

// onMainWindowClosing 是主窗的 WindowClosing 钩子（createMainWindow 注册）：
// 用户红绿灯关闭主窗 = 退出链入口。否决默认关闭（窗口保活，对应 Windows 壳
// mainCloseShouldDefer 拦截首次 WM_CLOSE），异步启动退出链（落盘握手 → 级联
// → quit；异步原因与子窗钩子相同——钩子运行在事件派发线程，同步触达会与
// InvokeSync 死锁）。两条放行分支见 winplatform_darwin_test.go 接缝 6 说明。
func (p *winPlatform) onMainWindowClosing(ev *application.WindowEvent) {
	p.mu.Lock()
	exiting := p.mainExiting
	sink := p.mainExitSink
	p.mu.Unlock()
	if exiting || sink == nil {
		return // 放行内建默认关闭（退出中拆窗 / 未接线走旧行为）
	}
	ev.Cancel()
	go sink()
}

// lookup 取子窗注册表条目；同时校验 Wails 窗口管理器里窗口仍存活——默认关闭
// 路径（未否决的 WindowClosing）会先于 mgr.Close 派发把窗口从 Wails 拆除，
// 此期间的 Focus/Hide 必须按「平台层已无此窗」处理（winmgr 按 Windows
// IsWindow 失败语义重建）。
func (p *winPlatform) lookup(name, id string) (*platWindow, bool) {
	p.mu.Lock()
	entry := p.registry[windowName(name, id)]
	p.mu.Unlock()
	if entry == nil {
		return nil, false
	}
	if _, ok := p.app.Window.GetByID(entry.w.ID()); !ok {
		return nil, false
	}
	return entry, true
}

// registerChild 把子窗登记进注册表并挂事件钩子（WindowClosing 关闭策略 +
// WindowDidMove/DidResize 几何上报 + 切屏/屏幕参数变更最小尺寸动态同步）。
func (p *winPlatform) registerChild(name, id string, w *application.WebviewWindow, destroyOnClose bool) {
	entry := &platWindow{w: w}
	key := windowName(name, id)
	minW, minH := shellapi.MinSize(name)
	var unhook []func()

	unhook = append(unhook,
		w.RegisterHook(events.Common.WindowClosing, func(ev *application.WindowEvent) {
			p.onChildWindowClosing(name, id, destroyOnClose, entry, ev)
		}),
		w.RegisterHook(events.Common.WindowDidMove, func(*application.WindowEvent) {
			p.scheduleChildGeomSave(key, name, id)
		}),
		w.RegisterHook(events.Common.WindowDidResize, func(*application.WindowEvent) {
			p.scheduleChildGeomSave(key, name, id)
		}),
		w.RegisterHook(events.Mac.WindowDidChangeScreen, func(*application.WindowEvent) {
			go p.syncWindowConstraints(w, minW, minH, false)
		}),
		w.RegisterHook(events.Mac.WindowDidChangeScreenParameters, func(*application.WindowEvent) {
			go p.syncWindowConstraints(w, minW, minH, false)
		}),
	)

	p.mu.Lock()
	p.registry[key] = entry
	p.childUnhook[key] = unhook
	p.mu.Unlock()
}

// workAreaForPoint 返回指定逻辑点所在显示器的可用工作区（供 winmgr 与建窗路径复用）。
// pointValid=true 时优先匹配包含 (x,y) 的显示器，不命中则回退主屏（使出屏坐标被识别并自愈）；
// pointValid=false 时优先取主窗所在屏，其次取主屏。ScreenManager 尚未初始化时返回 ok=false。
func (p *winPlatform) workAreaForPoint(x, y int32, pointValid bool) (shellgeom.WorkArea, bool) {
	if p.app == nil || p.app.Screen == nil {
		return shellgeom.WorkArea{}, false
	}
	screens := p.app.Screen.GetAll()
	if len(screens) == 0 {
		return shellgeom.WorkArea{}, false
	}
	if pointValid {
		pt := application.Point{X: int(x), Y: int(y)}
		for _, sc := range screens {
			if sc != nil && sc.Bounds.Contains(pt) {
				return screenToWorkArea(sc)
			}
		}
		return screenToWorkArea(p.app.Screen.GetPrimary())
	}
	p.mu.Lock()
	mw := p.mainWin
	p.mu.Unlock()
	if mw != nil {
		if _, alive := p.app.Window.GetByID(mw.ID()); alive {
			if sc, err := mw.GetScreen(); err == nil && sc != nil {
				return screenToWorkArea(sc)
			}
		}
	}
	return screenToWorkArea(p.app.Screen.GetPrimary())
}

// Show 实现 winmgr.Platform：按决策产物创建 Wails 子窗（URL=uisrv 路由、几何=
// 决策几何、注入桥、底色=当前主题、最小尺寸=按目标屏工作区动态计算），登记注册表。
// 失败（未知窗口名）返回 false，winmgr 不登记。
func (p *winPlatform) Show(req winmgr.ShowRequest) bool {
	spec, ok := shellapi.ByName(req.Name)
	if !ok {
		return false
	}
	work, okWork := p.workAreaForPoint(req.Geom.X, req.Geom.Y, true)
	if !okWork {
		work, _ = p.workAreaForPoint(0, 0, false)
	}
	js := macShellBridgeScript(p.token, req.Name, req.ID)
	w := p.app.Window.NewWithOptions(childWindowOptionsWithWorkArea(req, spec, p.apiAddr, js, p.currentTheme(), work, p.currentLocale()))
	if w == nil {
		return false
	}
	var cancelOnce func()
	cancelOnce = w.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, func(_ *application.WindowEvent) {
		cancelOnce()
		go installDocumentStartScript(p.liveNativeWindowResolver(w), js)
	})
	p.registerChild(req.Name, req.ID, w, spec.DestroyOnClose)
	return true
}

// Hide 实现 winmgr.Platform：隐藏窗口（options.Hidden 置位 + impl.hide）。
// darwin 上隐藏窗口的用户关闭事件本就被 ObjC 层短路（windowIsHidden），与
// winmgr 的隐藏 LRU 缓存语义对齐。窗口已不在（默认关闭先行拆除）则静默忽略。
func (p *winPlatform) Hide(name, id string) {
	if entry, ok := p.lookup(name, id); ok {
		entry.w.Hide()
	}
}

// Destroy 实现 winmgr.Platform：销毁窗口。先撤钩子（我们的 WindowClosing 钩子
// 不再介入），再置位 intentClose（防御撤销与在途派发的竞态），然后走 w.Close
// ——未否决的事件放行内建默认关闭监听（markAsDestroyed + impl.close + 从 Wails
// 管理器移除）。对已不存在的窗口是幂等空操作（winmgr 的 LRU 淘汰 / 级联关闭 /
// 退出链都会调到）。entry==nil 还涵盖「关闭钩子已同步 retire 本实例」的情形
// （onChildWindowClosing 详情类分支）：此时用户红绿灯关闭的内建销毁在途，本方法
// 必须在触达任何 Wails 调用之前早退——这是钩子同步派发 mgr.Close 的安全前提，
// 两处注释互为契约。
func (p *winPlatform) Destroy(name, id string) {
	key := windowName(name, id)
	p.mu.Lock()
	entry := p.registry[key]
	hooks := p.childUnhook[key]
	delete(p.registry, key)
	delete(p.childUnhook, key)
	p.mu.Unlock()

	if entry == nil {
		return
	}
	for _, un := range hooks {
		un()
	}
	if entry.w != nil {
		clearWindowMouseDown(entry.w.NativeWindow())
	}
	entry.intentClose = true
	entry.w.Close()
}

// Focus 实现 winmgr.Platform：已存在窗口置前聚焦；隐藏窗先复检目标屏有效最小尺寸
// 与防出屏夹回，再恢复显示（Wails impl.show = makeKeyAndOrderFront，显隐+聚焦一体）。
// 平台层已无此窗返回 false，winmgr 按 Windows IsWindow 失败语义拆除登记并重建。
func (p *winPlatform) Focus(name, id string) bool {
	entry, ok := p.lookup(name, id)
	if !ok {
		return false
	}
	if !entry.w.IsVisible() {
		minW, minH := shellapi.MinSize(name)
		p.syncWindowConstraints(entry.w, minW, minH, true)
		entry.w.Show()
	}
	entry.w.Focus()
	return true
}

// syncWindowConstraints 按窗口当前所在屏幕的工作区动态刷新系统最小尺寸约束，
// 并在非最大化/非最小化态下执行温和抬升与防出屏夹回。
// 死锁约束：内部调用 Wails InvokeSync API，禁止在 Wails 事件回调线程上同步调用。
func (p *winPlatform) syncWindowConstraints(w *application.WebviewWindow, minW, minH int32, includeHidden bool) {
	if p.app == nil || w == nil {
		return
	}
	if _, alive := p.app.Window.GetByID(w.ID()); !alive {
		return
	}
	if !includeHidden && !w.IsVisible() {
		return
	}
	var sc *application.Screen
	if s, err := w.GetScreen(); err == nil && s != nil {
		sc = s
	} else if p.app.Screen != nil {
		sc = p.app.Screen.GetPrimary()
	}
	work, _ := screenToWorkArea(sc)
	effMinW, effMinH := shellgeom.EffectiveMinSize(minW, minH, 96, work)
	w.SetMinSize(int(effMinW), int(effMinH))

	if w.IsMaximised() || w.IsMinimised() {
		return
	}
	cur, ok := windowGeom(w)
	if !ok {
		return
	}
	adj, changed := shellgeom.ClampRuntimeGeom(cur, minW, minH, 96, work)
	if !changed {
		return
	}
	if adj.W != cur.W || adj.H != cur.H {
		w.SetSize(int(adj.W), int(adj.H))
	}
	if adj.X != cur.X || adj.Y != cur.Y {
		w.SetPosition(int(adj.X), int(adj.Y))
	}
}

// syncAllWindowsConstraints 在系统显示器参数变化（热插拔/改缩放/旋转）后异步刷新
// 主窗及所有存活可见子窗的最小尺寸约束与防出屏自愈。
func (p *winPlatform) syncAllWindowsConstraints() {
	if p.app == nil {
		return
	}
	type target struct {
		w    *application.WebviewWindow
		minW int32
		minH int32
	}
	p.mu.Lock()
	targets := make([]target, 0, len(p.registry)+1)
	if p.mainWin != nil {
		targets = append(targets, target{w: p.mainWin, minW: shellapi.MinMainW, minH: shellapi.MinMainH})
	}
	for k, entry := range p.registry {
		if entry == nil || entry.w == nil {
			continue
		}
		name := k
		if idx := strings.IndexByte(k, '#'); idx >= 0 {
			name = k[:idx]
		}
		mw, mh := shellapi.MinSize(name)
		targets = append(targets, target{w: entry.w, minW: mw, minH: mh})
	}
	p.mu.Unlock()

	for _, t := range targets {
		p.syncWindowConstraints(t.w, t.minW, t.minH, false)
	}
}

// syncMainWindowOnLaunch 在 ApplicationDidFinishLaunching（Wails ScreenManager 已完成
// 真实显示器枚举）后异步对主窗补做一次基于真实屏幕工作区的自愈与最小尺寸同步。
func (p *winPlatform) syncMainWindowOnLaunch() {
	if p.app == nil {
		return
	}
	p.mu.Lock()
	w := p.mainWin
	saved := p.startupMainGeom
	hasSaved := p.startupMainGeomOK
	p.mu.Unlock()
	if w == nil {
		return
	}
	if _, alive := p.app.Window.GetByID(w.ID()); !alive {
		return
	}

	primaryWork, hasPrimary := p.workAreaForPoint(0, 0, false)
	if !hasPrimary {
		p.syncWindowConstraints(w, shellapi.MinMainW, shellapi.MinMainH, false)
		return
	}

	if hasSaved && saved.Valid() {
		savedWork, okWork := p.workAreaForPoint(saved.X, saved.Y, true)
		if !okWork {
			savedWork = primaryWork
		}
		resolved, usedSaved, persist := shellgeom.ResolveWindowGeom(
			saved, true,
			shellapi.DefaultMainW, shellapi.DefaultMainH,
			shellapi.MinMainW, shellapi.MinMainH,
			96, savedWork,
		)
		targetWork := savedWork
		if !usedSaved {
			resolved, _, _ = shellgeom.ResolveWindowGeom(
				shellgeom.Geom{}, false,
				shellapi.DefaultMainW, shellapi.DefaultMainH,
				shellapi.MinMainW, shellapi.MinMainH,
				96, primaryWork,
			)
			targetWork = primaryWork
			persist = true
		}
		effMinW, effMinH := shellgeom.EffectiveMinSize(shellapi.MinMainW, shellapi.MinMainH, 96, targetWork)
		w.SetMinSize(int(effMinW), int(effMinH))
		if persist {
			shellgeom.Save(mainWindowGeomKey, resolved)
			if !w.IsMaximised() && !w.IsMinimised() {
				w.SetSize(int(resolved.W), int(resolved.H))
				w.SetPosition(int(resolved.X), int(resolved.Y))
			}
		}
		return
	}

	// 首次无记忆启动：按主屏工作区 90% 封顶并更新有效最小尺寸。
	effMinW, effMinH := shellgeom.EffectiveMinSize(shellapi.MinMainW, shellapi.MinMainH, 96, primaryWork)
	w.SetMinSize(int(effMinW), int(effMinH))
	if w.IsMaximised() || w.IsMinimised() {
		return
	}
	resolved, _, _ := shellgeom.ResolveWindowGeom(
		shellgeom.Geom{}, false,
		shellapi.DefaultMainW, shellapi.DefaultMainH,
		shellapi.MinMainW, shellapi.MinMainH,
		96, primaryWork,
	)
	if cur, ok := windowGeom(w); ok && (cur.W != resolved.W || cur.H != resolved.H) {
		w.SetSize(int(resolved.W), int(resolved.H))
		w.SetPosition(int(resolved.X), int(resolved.Y))
	}
}

// onChildWindowClosing 是子窗的 WindowClosing 钩子：普通子窗否决默认关闭
// （窗口保活）后**异步**派发 mgr.Close——Hide 会 InvokeSync 到主线程，而钩子
// 正运行在事件派发线程上，同步调用会死锁（winmgr 死锁约束）。详情类
// （rewriteedit/bpedit，DestroyOnClose）放行默认关闭（内建监听随后销毁窗口），
// 并同步收尾：先撤销本实例的适配层登记，再同步派发 mgr.Close。
//
// 为什么详情类要同步：Windows 壳的关窗决策在窗口自身消息处理内同步走完
// （WM_CLOSE → hideChildWindow 判 destroyOnClose → forceCloseChildWindow +
// resetHandle，见 nativewindow_windows.go:707-723），不存在「延迟关闭」；mac
// 的唯一同步点是本钩子。若详情类也 go 出去，用户在派发执行前重开同一 id 会
// 构造出全新实例，迟到的 mgr.Close 将销毁新窗（旧关拆新窗）。同步派发安全的
// 前提：retireChild 已撤销适配层登记，mgr.Close → platform.Destroy 走
// entry==nil 早退（见 Destroy），全程不触达 Wails 调用与 InvokeSync；mgr 剩余
// 动作只是互斥锁内的纯内存表操作。若接线改变（closeSink 不再是 mgr.Close、或
// Destroy 恢复触窗），此处必须退回异步派发。
func (p *winPlatform) onChildWindowClosing(name, id string, destroyOnClose bool, entry *platWindow, ev *application.WindowEvent) {
	p.mu.Lock()
	intent := entry.intentClose
	closeSink := p.closeSink
	p.mu.Unlock()
	if intent {
		return
	}

	if !destroyOnClose {
		// 否决默认关闭：hook 同步于内建关闭监听之前，Cancel 终止后续派发，
		// 窗口保活（winmgr 随后 Hide 进 LRU，或按需重建）。
		ev.Cancel()
		if closeSink != nil {
			go closeSink(name, id)
		}
		return
	}

	// 详情类：放行默认关闭 + 同步收尾（登记撤销 → mgr.Close 同步执行，
	// winmgr 侧活窗登记先于内建销毁拆除，与 Windows 同步关窗语义对齐）。
	if entry.w != nil {
		clearWindowMouseDown(entry.w.NativeWindow())
	}
	p.retireChild(name, id, entry)
	if closeSink != nil {
		closeSink(name, id)
	}
}

// retireChild 撤销一个子窗实例的适配层登记（registry + childUnhook）。仅在
// 登记条目仍是本实例时才删（防御：重开竞态下登记已换代时不得误删新实例的
// 记录）。钩子函数本体不在此处撤销——窗口随内建监听即刻销毁，残留钩子只会
// 落到 lookup 早退分支，无害；且撤销自身回调属重入操作，不值得冒险。
func (p *winPlatform) retireChild(name, id string, entry *platWindow) {
	key := windowName(name, id)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.registry[key] == entry {
		delete(p.registry, key)
		delete(p.childUnhook, key)
	}
}

// scheduleChildGeomSave 把一次子窗移动/缩放折叠为 700ms 防抖后的单次几何读取
// 上报（连续拖动只落最后一次）。fire 在独立定时器线程，不在 Wails 事件线程，
// 满足「不同步回调 Manager」约束。
func (p *winPlatform) scheduleChildGeomSave(key, name, id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t := p.geomTimers[key]; t != nil {
		t.Reset(geomSaveDebounce)
		return
	}
	p.geomTimers[key] = time.AfterFunc(geomSaveDebounce, func() {
		p.mu.Lock()
		delete(p.geomTimers, key)
		p.mu.Unlock()
		p.reportChildGeom(name, id)
	})
}

// reportChildGeom 读取子窗当前几何并上报 mgr.Remember（按 shellapi.Spec.GeomKeyFor
// 契约 key 落盘；明显损坏的几何由 winmgr 拒收）。
func (p *winPlatform) reportChildGeom(name, id string) {
	entry, ok := p.lookup(name, id)
	if !ok {
		return
	}
	g, ok := windowGeom(entry.w)
	if !ok {
		return
	}
	p.mu.Lock()
	remember := p.rememberSink
	p.mu.Unlock()
	if remember != nil {
		remember(name, id, g)
	}
}

// windowGeom 读取 Wails 窗口的当前几何。impl 未就绪/已销毁时 Size/Position
// 恒为 0，返回 ok=false。
func windowGeom(w *application.WebviewWindow) (shellgeom.Geom, bool) {
	width, height := w.Size()
	if width <= 0 || height <= 0 {
		return shellgeom.Geom{}, false
	}
	x, y := w.Position()
	return shellgeom.Geom{
		X:         int32(x),
		Y:         int32(y),
		W:         int32(width),
		H:         int32(height),
		Maximized: w.IsMaximised(),
	}, true
}

// createMainWindow 创建主窗：几何记忆恢复（main-window key）+ 默认 1440×900
// 居中 + 注入桥（主窗身份空串）+ 底色=当前主题（建窗前取，工单 #11 批次⑥）。
// 挂主窗几何上报钩子（主窗几何走独立 track，直接落 main-window key，不经
// winmgr——主窗不是 Spec）。
func (p *winPlatform) createMainWindow() *application.WebviewWindow {
	g, ok := loadMainGeom()
	js := macShellBridgeScript(p.token, "", "")
	w := p.app.Window.NewWithOptions(mainWindowOptions(p.apiAddr, js, g, ok, p.currentTheme()))
	var cancelOnce func()
	cancelOnce = w.OnWindowEvent(events.Mac.WebViewDidFinishNavigation, func(_ *application.WindowEvent) {
		cancelOnce()
		go installDocumentStartScript(p.liveNativeWindowResolver(w), js)
	})

	unhook := []func(){
		w.RegisterHook(events.Common.WindowClosing, func(ev *application.WindowEvent) {
			p.onMainWindowClosing(ev)
		}),
		w.RegisterHook(events.Common.WindowDidMove, func(*application.WindowEvent) {
			p.scheduleMainGeomSave()
		}),
		w.RegisterHook(events.Common.WindowDidResize, func(*application.WindowEvent) {
			p.scheduleMainGeomSave()
		}),
		w.RegisterHook(events.Mac.WindowDidChangeScreen, func(*application.WindowEvent) {
			go p.syncWindowConstraints(w, shellapi.MinMainW, shellapi.MinMainH, false)
		}),
		w.RegisterHook(events.Mac.WindowDidChangeScreenParameters, func(*application.WindowEvent) {
			go p.syncWindowConstraints(w, shellapi.MinMainW, shellapi.MinMainH, false)
		}),
	}

	p.mu.Lock()
	p.mainWin = w
	p.mainWinUnhook = unhook
	p.mu.Unlock()
	return w
}

// scheduleMainGeomSave 主窗几何防抖（同子窗节奏）。
func (p *winPlatform) scheduleMainGeomSave() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mainGeomTimer != nil {
		p.mainGeomTimer.Reset(geomSaveDebounce)
		return
	}
	p.mainGeomTimer = time.AfterFunc(geomSaveDebounce, func() {
		p.mu.Lock()
		p.mainGeomTimer = nil
		p.mu.Unlock()
		p.saveMainGeom()
	})
}

// saveMainGeom 把主窗当前几何落 main-window key。
func (p *winPlatform) saveMainGeom() {
	p.mu.Lock()
	w := p.mainWin
	p.mu.Unlock()
	if w == nil {
		return
	}
	if g, ok := windowGeom(w); ok {
		shellgeom.Save(mainWindowGeomKey, g)
	}
}

// mainGeometry 是 winmgr.Config.MainGeom 的提供者：「居中于主窗」的计算基准。
// 活主窗实时几何优先；主窗未就绪（impl 未起，Size 恒 0×0）回退启动时读盘值；
// 都没有返回 false（winmgr 按主窗未知落原点——实际不可能发生：子窗只能从
// 主窗 UI 开出）。
func (p *winPlatform) mainGeometry() (shellgeom.Geom, bool) {
	p.mu.Lock()
	w := p.mainWin
	p.mu.Unlock()
	if w != nil {
		if _, alive := p.app.Window.GetByID(w.ID()); alive {
			if g, ok := windowGeom(w); ok {
				return g, true
			}
		}
	}
	return p.startupMainGeom, p.startupMainGeomOK
}

// applyThemeBackground 把主题变更落到底色：对主窗与全部存活子窗（含隐藏 LRU
// 缓存中的窗）SetBackgroundColour 重涂 NSWindow 底色（Wails 运行时 API，
// InvokeSync 派发主线程执行；工单 #11 批次⑥）。
//
// 为什么全部重涂而 Windows 壳只刷主窗窗口类背景：Windows 子窗底色走
// QING_WEBVIEW_BG 环境变量，只影响「下一次 webview.New」的窗口；mac 的
// NSWindow 底色是窗口级运行期属性，对已画好页面的窗口重涂无副作用（页面
// 内容覆盖其上），对隐藏缓存窗则保证唤回重绘瞬间底色不陈旧。色值来源见
// themeBackgroundColour。
//
// 死锁约束：本方法只能在独立 goroutine 调用（main.go 的 SubscribeTheme 消费
// 循环），不得在窗口事件回调/winmgr.Platform 方法内同步调用——SetBackgroundColour
// 内部 InvokeSync 到主线程，事件线程上同步等主线程会死锁（与 winmgr.Platform
// 接口约定同一根因）。
func (p *winPlatform) applyThemeBackground(effective string) {
	colour := themeBackgroundColour(effective)

	p.mu.Lock()
	targets := make([]*application.WebviewWindow, 0, len(p.registry)+1)
	if p.mainWin != nil {
		targets = append(targets, p.mainWin)
	}
	for _, entry := range p.registry {
		targets = append(targets, entry.w)
	}
	p.mu.Unlock()

	for _, w := range targets {
		// 窗口已被内建关闭路径拆除（默认关闭先行于 mgr.Close 派发）时跳过：
		// GetByID 不命中 = 平台层已无此窗，重涂无意义。
		if _, alive := p.app.Window.GetByID(w.ID()); !alive {
			continue
		}
		w.SetBackgroundColour(colour)
		setNativeWindowAppearance(p.liveNativeWindowResolver(w), effective)
	}
}

// liveNativeWindowResolver 返回一个在主线程上延迟解析存活 NSWindow* 的闭包：
// 先校验窗口仍在 Wails 注册表存活再取 NativeWindow()，彻底消除异步派发期间窗口销毁导致的 UAF。
func (p *winPlatform) liveNativeWindowResolver(w *application.WebviewWindow) func() unsafe.Pointer {
	if w == nil {
		return nil
	}
	wid := w.ID()
	return func() unsafe.Pointer {
		if _, alive := p.app.Window.GetByID(wid); !alive {
			return nil
		}
		return w.NativeWindow()
	}
}

// StartDrag 实现 shellapi.WindowDragZoomOps，供一体标题栏触发原生窗口拖拽。
func (p *winPlatform) StartDrag(name, id string) bool {
	w := p.windowByTarget(name, id)
	if w == nil {
		return false
	}
	go startNativeWindowDrag(p.liveNativeWindowResolver(w))
	return true
}

// Zoom 实现 shellapi.WindowDragZoomOps，供一体标题栏双击触发原生缩放/还原。
func (p *winPlatform) Zoom(name, id string) bool {
	w := p.windowByTarget(name, id)
	if w == nil {
		return false
	}
	go w.Zoom()
	return true
}

func (p *winPlatform) windowByTarget(name, id string) *application.WebviewWindow {
	if name == "" {
		p.mu.Lock()
		w := p.mainWin
		p.mu.Unlock()
		if w != nil {
			if _, alive := p.app.Window.GetByID(w.ID()); alive {
				return w
			}
		}
		return nil
	}
	if entry, ok := p.lookup(name, id); ok {
		return entry.w
	}
	return nil
}

// activeWindow 返回当前聚焦窗口（供原生面板 Sheet 附着），回退主窗口。
func (p *winPlatform) activeWindow() *application.WebviewWindow {
	p.mu.Lock()
	candidates := make([]*application.WebviewWindow, 0, len(p.registry))
	for _, entry := range p.registry {
		if entry.w != nil {
			candidates = append(candidates, entry.w)
		}
	}
	mainWin := p.mainWin
	p.mu.Unlock()
	for _, w := range candidates {
		if w.IsFocused() {
			return w
		}
	}
	return mainWin
}

// focusedChildWindow 返回当前处于聚焦状态的子窗口（若无则返回 nil, false）。
func (p *winPlatform) focusedChildWindow() (*application.WebviewWindow, bool) {
	p.mu.Lock()
	candidates := make([]*application.WebviewWindow, 0, len(p.registry))
	for _, entry := range p.registry {
		if entry != nil && entry.w != nil {
			candidates = append(candidates, entry.w)
		}
	}
	p.mu.Unlock()
	if p.app == nil {
		return nil, false
	}
	for _, w := range candidates {
		if _, alive := p.app.Window.GetByID(w.ID()); !alive {
			continue
		}
		if w.IsFocused() {
			return w, true
		}
	}
	return nil, false
}

// closeFocusedChildWindow 异步关闭当前聚焦的子窗口，避免在锁内或事件线程阻塞。
// 无聚焦子窗时返回 false。
func (p *winPlatform) closeFocusedChildWindow() bool {
	w, ok := p.focusedChildWindow()
	if !ok {
		return false
	}
	go w.Close()
	return true
}

// evalMainJS 在主窗 WKWebView 中异步执行 JS（走 purego evaluateJavaScript，绕过 ExecJS 闸门）。
func (p *winPlatform) evalMainJS(js string) {
	p.mu.Lock()
	w := p.mainWin
	p.mu.Unlock()
	if w == nil || p.app == nil {
		return
	}
	evalMainWindowJS(p.liveNativeWindowResolver(w), js)
}

// reopenMainWindow 响应 Dock 图标点击事件，还原最小化或被遮挡的主窗口。
func (p *winPlatform) reopenMainWindow() {
	p.mu.Lock()
	w := p.mainWin
	p.mu.Unlock()
	if w == nil {
		return
	}
	if _, alive := p.app.Window.GetByID(w.ID()); !alive {
		return
	}
	if w.IsMinimised() {
		w.UnMinimise()
	}
	if !w.IsVisible() {
		w.Show()
	}
	w.Focus()
}
