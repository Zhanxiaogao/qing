//go:build darwin && purego

package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"

	"qing/core/internal/uisrv"
	"qing/core/internal/winmgr"
)

const macMenuTagStride = 10000

type macNSSize struct {
	Width  float64
	Height float64
}

var (
	macMenuCtrlOnce   sync.Once
	macMenuCtrlErr    error
	macMenuCtrlClass  objc.Class
	globalMacMenuCtrl *macMenuController

	macMenuSelOnce      sync.Once
	selAlloc            objc.SEL
	selInit             objc.SEL
	selInitWithTitle    objc.SEL
	selNew              objc.SEL
	selRelease          objc.SEL
	selRetain           objc.SEL
	selAddItem          objc.SEL
	selRemoveAllItems   objc.SEL
	selSeparatorItem    objc.SEL
	selSetTitle         objc.SEL
	selSetSubmenu       objc.SEL
	selSetDelegate      objc.SEL
	selSetAutoenables   objc.SEL
	selSetEnabled       objc.SEL
	selSetState         objc.SEL
	selSetToolTip       objc.SEL
	selSetKeyEquiv      objc.SEL
	selSetKeyEquivMask  objc.SEL
	selSetAction        objc.SEL
	selSetTarget        objc.SEL
	selSetTag           objc.SEL
	selTag              objc.SEL
	selSetOnStateImage  objc.SEL
	selSetSize          objc.SEL
	selDataWithBytesLen objc.SEL
	selInitWithData     objc.SEL
	selSetMainMenu      objc.SEL
	selSetServicesMenu  objc.SEL
	selSetWindowsMenu   objc.SEL
	selSetHelpMenu      objc.SEL
	selKeyWindow        objc.SEL
	selTerminate        objc.SEL
	selMenuNeedsUpdate  objc.SEL
	selOnQingMenuAction objc.SEL

	greenDotOnce sync.Once
	greenDotImg  objc.ID
)

func initMacMenuSelectors() {
	macMenuSelOnce.Do(func() {
		selAlloc = objc.RegisterName("alloc")
		selInit = objc.RegisterName("init")
		selInitWithTitle = objc.RegisterName("initWithTitle:")
		selNew = objc.RegisterName("new")
		selRelease = objc.RegisterName("release")
		selRetain = objc.RegisterName("retain")
		selAddItem = objc.RegisterName("addItem:")
		selRemoveAllItems = objc.RegisterName("removeAllItems")
		selSeparatorItem = objc.RegisterName("separatorItem")
		selSetTitle = objc.RegisterName("setTitle:")
		selSetSubmenu = objc.RegisterName("setSubmenu:")
		selSetDelegate = objc.RegisterName("setDelegate:")
		selSetAutoenables = objc.RegisterName("setAutoenablesItems:")
		selSetEnabled = objc.RegisterName("setEnabled:")
		selSetState = objc.RegisterName("setState:")
		selSetToolTip = objc.RegisterName("setToolTip:")
		selSetKeyEquiv = objc.RegisterName("setKeyEquivalent:")
		selSetKeyEquivMask = objc.RegisterName("setKeyEquivalentModifierMask:")
		selSetAction = objc.RegisterName("setAction:")
		selSetTarget = objc.RegisterName("setTarget:")
		selSetTag = objc.RegisterName("setTag:")
		selTag = objc.RegisterName("tag")
		selSetOnStateImage = objc.RegisterName("setOnStateImage:")
		selSetSize = objc.RegisterName("setSize:")
		selDataWithBytesLen = objc.RegisterName("dataWithBytes:length:")
		selInitWithData = objc.RegisterName("initWithData:")
		selSetMainMenu = objc.RegisterName("setMainMenu:")
		selSetServicesMenu = objc.RegisterName("setServicesMenu:")
		selSetWindowsMenu = objc.RegisterName("setWindowsMenu:")
		selSetHelpMenu = objc.RegisterName("setHelpMenu:")
		selKeyWindow = objc.RegisterName("keyWindow")
		selTerminate = objc.RegisterName("terminate:")
		selMenuNeedsUpdate = objc.RegisterName("menuNeedsUpdate:")
		selOnQingMenuAction = objc.RegisterName("onQingMenuAction:")
	})
}

func nsAppPurego() objc.ID {
	return objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
}

// greenDotNSImage 返回单例 10x10pt（内含 7pt 抗锯齿系统绿圆点 #30D158）的 retained NSImage。
func greenDotNSImage() objc.ID {
	greenDotOnce.Do(func() {
		const size = 20 // 2x Retina -> 10x10pt
		const center = 9.5
		const radius = 6.8 // ~6.8pt 直径
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		base := color.NRGBA{R: 0x30, G: 0xd1, B: 0x58, A: 0xff}
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				dx := float64(x) - center
				dy := float64(y) - center
				dist := math.Sqrt(dx*dx + dy*dy)
				alpha := math.Max(0, math.Min(1, radius+0.5-dist))
				if alpha <= 0 {
					continue
				}
				c := base
				c.A = uint8(math.Round(alpha * 255))
				img.SetNRGBA(x, y, c)
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return
		}
		raw := buf.Bytes()
		if len(raw) == 0 {
			return
		}
		data := objc.ID(objc.GetClass("NSData")).Send(selDataWithBytesLen, unsafe.Pointer(&raw[0]), uint(len(raw)))
		if data == 0 {
			return
		}
		nsImg := objc.ID(objc.GetClass("NSImage")).Send(selAlloc).Send(selInitWithData, data)
		if nsImg == 0 {
			return
		}
		nsImg.Send(selSetSize, macNSSize{Width: 10, Height: 10})
		greenDotImg = nsImg
	})
	return greenDotImg
}

type macMenuController struct {
	api      *uisrv.Server
	mgr      *winmgr.Manager
	platform *winPlatform
	store    *macMenuStateStore

	delegate objc.ID

	mu          sync.Mutex
	menuToSlot  map[objc.ID]macMenuSlot
	slotToMenu    map[macMenuSlot]objc.ID
	slotToTopItem map[macMenuSlot]objc.ID
	slotActions   map[macMenuSlot][]macMenuAction

	sysProxyRefreshing atomic.Bool
	docsRefreshing     atomic.Bool
}

func registerMacMenuControllerClass() (objc.Class, error) {
	macMenuCtrlOnce.Do(func() {
		initMacMenuSelectors()
		super := objc.GetClass("NSObject")
		if super == 0 {
			macMenuCtrlErr = errNoNSObject()
			return
		}
		cls, err := objc.RegisterClass(
			"QingMacMenuController",
			super,
			nil,
			nil,
			[]objc.MethodDef{
				{Cmd: selMenuNeedsUpdate, Fn: qingMenuNeedsUpdateIMP},
				{Cmd: selOnQingMenuAction, Fn: qingMenuActionIMP},
			},
		)
		if err != nil {
			macMenuCtrlErr = err
			return
		}
		macMenuCtrlClass = cls
	})
	return macMenuCtrlClass, macMenuCtrlErr
}

func errNoNSObject() error {
	return &simpleError{msg: "NSObject class unavailable"}
}

type simpleError struct{ msg string }

func (e *simpleError) Error() string { return e.msg }

func qingMenuNeedsUpdateIMP(self objc.ID, cmd objc.SEL, menu objc.ID) {
	c := globalMacMenuCtrl
	if c == nil || menu == 0 {
		return
	}
	c.handleMenuNeedsUpdate(menu)
}

func qingMenuActionIMP(self objc.ID, cmd objc.SEL, sender objc.ID) {
	c := globalMacMenuCtrl
	if c == nil || sender == 0 {
		return
	}
	tag := objc.Send[int](sender, selTag)
	if tag < 0 {
		return
	}
	slot := macMenuSlot(tag / macMenuTagStride)
	idx := tag % macMenuTagStride
	c.mu.Lock()
	list := c.slotActions[slot]
	var act macMenuAction
	var ok bool
	if idx >= 0 && idx < len(list) {
		act = list[idx]
		ok = true
	}
	c.mu.Unlock()
	if !ok || act.Kind == "" {
		return
	}
	go c.dispatch(act)
}

// installNativeMacMenu 在 ApplicationDidFinishLaunching 内安装原生 AppKit 顶部菜单栏，
// 避免被 Wails application.go:788 的启动期默认菜单覆盖。
func installNativeMacMenu(api *uisrv.Server, mgr *winmgr.Manager, platform *winPlatform, store *macMenuStateStore) {
	if !initMacFrameworks() {
		return
	}
	cls, err := registerMacMenuControllerClass()
	if err != nil || cls == 0 {
		return
	}
	if store == nil {
		store = newMacMenuStateStore()
	}
	c := &macMenuController{
		api:         api,
		mgr:         mgr,
		platform:    platform,
		store:       store,
		menuToSlot:  make(map[objc.ID]macMenuSlot),
		slotToMenu:    make(map[macMenuSlot]objc.ID),
		slotToTopItem: make(map[macMenuSlot]objc.ID),
		slotActions:   make(map[macMenuSlot][]macMenuAction),
	}
	globalMacMenuCtrl = c

	if objc.Send[bool](objc.ID(objc.GetClass("NSThread")), objc.RegisterName("isMainThread")) {
		c.installMainMenu()
	} else {
		application.InvokeSync(c.installMainMenu)
	}
	c.refreshSysProxyAsync()
	c.refreshDocsStatusAsync()
}

func (c *macMenuController) effectiveLocale() string {
	if c.api != nil {
		return c.api.EffectiveLocale()
	}
	return ""
}

// refreshNativeMacMenu 在语言切换时原地刷新原生菜单栏标题与子菜单，返回是否已接管原生菜单。
func refreshNativeMacMenu(locale string) bool {
	c := globalMacMenuCtrl
	if c == nil {
		return false
	}
	application.InvokeAsync(func() {
		c.refreshLocaleMainThread(locale)
	})
	return true
}

func (c *macMenuController) refreshLocaleMainThread(locale string) {
	st := c.store.Snapshot()
	var kernel uisrv.MenuKernelSnapshot
	if c.api != nil {
		kernel = c.api.MenuKernelSnapshot()
	}
	childFocused := c.childWindowFocusedMainThread()
	topItems := buildTopLevelMacMenuModel(locale, st, kernel, childFocused)
	for _, top := range topItems {
		c.mu.Lock()
		topItem := c.slotToTopItem[top.SubmenuSlot]
		subMenu := c.slotToMenu[top.SubmenuSlot]
		c.mu.Unlock()
		if topItem != 0 {
			topItem.Send(selSetTitle, nsStringPurego(top.Title))
		}
		if subMenu != 0 {
			subMenu.Send(selSetTitle, nsStringPurego(top.Title))
			c.detachSlots(descendantSlotsOf(top.SubmenuSlot))
			subMenu.Send(selRemoveAllItems)
			c.populateSlot(subMenu, top.SubmenuSlot, top.Submenu)
		}
	}
}

func (c *macMenuController) installMainMenu() {
	initMacMenuSelectors()
	app := nsAppPurego()
	if app == 0 {
		return
	}
	c.delegate = objc.ID(macMenuCtrlClass).Send(selNew)

	mainMenu := objc.ID(objc.GetClass("NSMenu")).Send(selAlloc).Send(selInit)
	if mainMenu == 0 {
		return
	}

	st := c.store.Snapshot()
	var kernel uisrv.MenuKernelSnapshot
	if c.api != nil {
		kernel = c.api.MenuKernelSnapshot()
	}
	topItems := buildTopLevelMacMenuModel(c.effectiveLocale(), st, kernel, false)

	for _, top := range topItems {
		subMenu := c.newNSMenu(top.Title, top.SubmenuAutoEnable, top.SubmenuSlot)
		c.populateSlot(subMenu, top.SubmenuSlot, top.Submenu)

		topItem := objc.ID(objc.GetClass("NSMenuItem")).Send(selNew)
		if topItem == 0 {
			subMenu.Send(selRelease)
			continue
		}
		topItem.Send(selSetTitle, nsStringPurego(top.Title))
		c.mu.Lock()
		c.slotToTopItem[top.SubmenuSlot] = topItem
		c.slotToMenu[top.SubmenuSlot] = subMenu
		c.mu.Unlock()
		mainMenu.Send(selAddItem, topItem)
		topItem.Send(selSetSubmenu, subMenu)

		switch top.SubmenuRole {
		case macMenuRoleServices:
			app.Send(selSetServicesMenu, subMenu)
		case macMenuRoleWindows:
			app.Send(selSetWindowsMenu, subMenu)
		case macMenuRoleHelp:
			app.Send(selSetHelpMenu, subMenu)
		}

		subMenu.Send(selRelease)
		topItem.Send(selRelease)
	}

	app.Send(selSetMainMenu, mainMenu)
	mainMenu.Send(selRelease)
}

func isDynamicSlot(slot macMenuSlot) bool {
	switch slot {
	case slotFile, slotRecentFiles, slotView, slotDebug,
		slotRuleMirror, slotRuleGateway, slotRuleRewrite, slotRuleBreakpoint,
		slotRuleScript, slotRuleReverseProxy, slotRuleThrottle, slotRuleHosts,
		slotProxy, slotUpstream, slotHelp:
		return true
	default:
		return false
	}
}

func (c *macMenuController) newNSMenu(title string, autoEnable bool, slot macMenuSlot) objc.ID {
	m := objc.ID(objc.GetClass("NSMenu")).Send(selAlloc).Send(selInitWithTitle, nsStringPurego(title))
	if m == 0 {
		return 0
	}
	m.Send(selSetAutoenables, autoEnable)
	if isDynamicSlot(slot) && c.delegate != 0 {
		m.Send(selSetDelegate, c.delegate)
		c.registerSlotMenu(slot, m)
	}
	return m
}

func descendantSlotsOf(slot macMenuSlot) []macMenuSlot {
	switch slot {
	case slotFile:
		return []macMenuSlot{slotRecentFiles}
	case slotDebug:
		return []macMenuSlot{
			slotRuleMirror, slotRuleGateway, slotRuleRewrite, slotRuleBreakpoint,
			slotRuleScript, slotRuleReverseProxy, slotRuleThrottle, slotRuleHosts,
		}
	case slotProxy:
		return []macMenuSlot{slotUpstream}
	default:
		return nil
	}
}

func (c *macMenuController) detachSlots(slots []macMenuSlot) {
	if len(slots) == 0 {
		return
	}
	c.mu.Lock()
	var oldMenus []objc.ID
	for _, s := range slots {
		if old := c.slotToMenu[s]; old != 0 {
			delete(c.menuToSlot, old)
			delete(c.slotToMenu, s)
			oldMenus = append(oldMenus, old)
		}
	}
	c.mu.Unlock()
	// 在父菜单 removeAllItems 之前解除 delegate，避免释放后仍对野指针发消息。
	for _, m := range oldMenus {
		m.Send(selSetDelegate, objc.ID(0))
	}
}

func (c *macMenuController) registerSlotMenu(slot macMenuSlot, m objc.ID) {
	c.mu.Lock()
	if old := c.slotToMenu[slot]; old != 0 && old != m {
		delete(c.menuToSlot, old)
	}
	c.slotToMenu[slot] = m
	c.menuToSlot[m] = slot
	c.mu.Unlock()
}

func (c *macMenuController) handleMenuNeedsUpdate(menu objc.ID) {
	c.mu.Lock()
	slot := c.menuToSlot[menu]
	c.mu.Unlock()
	if slot == slotNone {
		return
	}

	// 零阻塞：先读内存快照；代理/帮助菜单额外异步刷新系统状态供下次打开使用。
	st := c.store.Snapshot()
	var kernel uisrv.MenuKernelSnapshot
	if c.api != nil {
		kernel = c.api.MenuKernelSnapshot()
	}
	childFocused := false
	switch slot {
	case slotFile:
		childFocused = c.childWindowFocusedMainThread()
	case slotProxy:
		c.refreshSysProxyAsync()
	case slotHelp:
		c.refreshDocsStatusAsync()
	}

	items := buildSlotMenuItems(c.effectiveLocale(), slot, st, kernel, childFocused)
	c.detachSlots(descendantSlotsOf(slot))
	menu.Send(selRemoveAllItems)
	c.populateSlot(menu, slot, items)
}

func (c *macMenuController) populateSlot(nsMenu objc.ID, slot macMenuSlot, items []macMenuItemModel) {
	if nsMenu == 0 {
		return
	}
	actions := make([]macMenuAction, 0, len(items))
	c.appendItems(nsMenu, slot, &actions, items)
	c.mu.Lock()
	c.slotActions[slot] = actions
	c.mu.Unlock()
}

func (c *macMenuController) appendItems(parent objc.ID, ownerSlot macMenuSlot, actions *[]macMenuAction, items []macMenuItemModel) {
	nsApp := nsAppPurego()
	nsMenuItemCls := objc.ID(objc.GetClass("NSMenuItem"))
	dot := greenDotNSImage()

	for _, it := range items {
		if it.Separator {
			sep := nsMenuItemCls.Send(selSeparatorItem)
			if sep != 0 {
				parent.Send(selAddItem, sep)
			}
			continue
		}

		nsItem := nsMenuItemCls.Send(selNew)
		if nsItem == 0 {
			continue
		}
		nsItem.Send(selSetTitle, nsStringPurego(it.Title))
		nsItem.Send(selSetEnabled, it.Enabled)
		if it.GreenDot && dot != 0 {
			nsItem.Send(selSetOnStateImage, dot)
			nsItem.Send(selSetState, int(1)) // NSControlStateValueOn
		} else if it.Checked {
			nsItem.Send(selSetState, int(1)) // NSControlStateValueOn
		} else {
			nsItem.Send(selSetState, int(0)) // NSControlStateValueOff
		}
		if it.ToolTip != "" {
			nsItem.Send(selSetToolTip, nsStringPurego(it.ToolTip))
		}
		if it.KeyEquivalent != "" {
			nsItem.Send(selSetKeyEquiv, nsStringPurego(it.KeyEquivalent))
			nsItem.Send(selSetKeyEquivMask, it.Modifiers)
		}

		hasSubmenu := len(it.Submenu) > 0 || it.SubmenuSlot != slotNone || it.SubmenuRole != macMenuRoleNone
		if hasSubmenu {
			subMenu := c.newNSMenu(it.Title, it.SubmenuAutoEnable, it.SubmenuSlot)
			if subMenu != 0 {
				if it.SubmenuSlot != slotNone {
					c.populateSlot(subMenu, it.SubmenuSlot, it.Submenu)
				} else if len(it.Submenu) > 0 {
					c.appendItems(subMenu, ownerSlot, actions, it.Submenu)
				}
				if it.SubmenuRole == macMenuRoleServices {
					nsApp.Send(selSetServicesMenu, subMenu)
				} else if it.SubmenuRole == macMenuRoleWindows {
					nsApp.Send(selSetWindowsMenu, subMenu)
				} else if it.SubmenuRole == macMenuRoleHelp {
					nsApp.Send(selSetHelpMenu, subMenu)
				}
				parent.Send(selAddItem, nsItem)
				nsItem.Send(selSetSubmenu, subMenu)
				subMenu.Send(selRelease)
				nsItem.Send(selRelease)
				continue
			}
		}

		if it.Selector != "" {
			nsItem.Send(selSetAction, objc.RegisterName(it.Selector))
			if it.TargetApp {
				nsItem.Send(selSetTarget, nsApp)
			} else {
				nsItem.Send(selSetTarget, objc.ID(0))
			}
		} else if it.Action.Kind != "" && it.Enabled && c.delegate != 0 {
			localIdx := len(*actions)
			*actions = append(*actions, it.Action)
			nsItem.Send(selSetTag, int(ownerSlot)*macMenuTagStride+localIdx)
			nsItem.Send(selSetAction, selOnQingMenuAction)
			nsItem.Send(selSetTarget, c.delegate)
		}

		parent.Send(selAddItem, nsItem)
		nsItem.Send(selRelease)
	}
}

func (c *macMenuController) childWindowFocusedMainThread() bool {
	if c.platform == nil || c.platform.app == nil {
		return false
	}
	keyWin := nsAppPurego().Send(selKeyWindow)
	if keyWin == 0 {
		return false
	}
	c.platform.mu.Lock()
	candidates := make([]*application.WebviewWindow, 0, len(c.platform.registry))
	for _, entry := range c.platform.registry {
		if entry != nil && entry.w != nil {
			candidates = append(candidates, entry.w)
		}
	}
	c.platform.mu.Unlock()
	for _, w := range candidates {
		if _, alive := c.platform.app.Window.GetByID(w.ID()); !alive {
			continue
		}
		if uintptr(w.NativeWindow()) == uintptr(keyWin) {
			return true
		}
	}
	return false
}

func (c *macMenuController) refreshSysProxyAsync() {
	if c.api == nil || !c.sysProxyRefreshing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer c.sysProxyRefreshing.Store(false)
		c.store.SetSysProxyActual(c.api.SystemProxyActual())
	}()
}

func (c *macMenuController) refreshDocsStatusAsync() {
	if c.api == nil || !c.docsRefreshing.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer c.docsRefreshing.Store(false)
		avail, reason := c.api.DocsFolderStatus()
		c.store.SetDocsStatus(avail, reason)
	}()
}

func (c *macMenuController) dispatch(act macMenuAction) {
	switch act.Kind {
	case "open_window":
		if c.mgr != nil && act.ID != "" {
			c.mgr.Open(act.ID, "")
		}
	case "close_active_or_tab":
		if c.platform != nil && c.platform.closeFocusedChildWindow() {
			return
		}
		c.evalMenuActionJS("file.closeTab", "")
	case "quit":
		application.InvokeAsync(func() {
			nsAppPurego().Send(selTerminate, objc.ID(0))
		})
	case "js":
		if act.RevealMain && c.platform != nil {
			c.platform.reopenMainWindow()
		}
		c.evalMenuActionJS(act.ID, act.Arg)
	}
}

func (c *macMenuController) evalMenuActionJS(id, arg string) {
	if c.platform == nil || id == "" {
		return
	}
	idJSON, err := json.Marshal(id)
	if err != nil {
		return
	}
	argJSON, err := json.Marshal(arg)
	if err != nil {
		return
	}
	js := "window.__qingRunNativeMenuAction && window.__qingRunNativeMenuAction(" + string(idJSON) + "," + string(argJSON) + ");"
	c.platform.evalMainJS(js)
}
