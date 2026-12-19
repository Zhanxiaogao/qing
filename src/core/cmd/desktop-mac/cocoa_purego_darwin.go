//go:build darwin && purego

package main

import (
	"errors"
	"sort"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/wailsapp/wails/v3/pkg/application"

	"qing/core/internal/uisrv"
)

// 本文件通过 purego 直接调用 AppKit / WebKit / CoreText / CoreFoundation，
// 在保持 CGO_ENABLED=0 跨芯片编译的前提下补齐：
// 1. 窗口原生 NSAppearance 深浅色跟随（标题栏与系统控件不撕裂）；
// 2. WKUserScript AtDocumentStart 注入（消除后续导航首帧竞态）；
// 3. NSRunningApplication 激活单实例首窗（零 System Events TCC 权限弹窗）；
// 4. CoreText 系统字体族枚举（与 CGO 版同口径，CGO_ENABLED=0 正式包亦可用）。

var (
	macFWOnce      sync.Once
	macFWReady     bool
	cfLib          uintptr
	ctLib          uintptr
	cfReleaseFn    func(uintptr)
	cfArrayCount   func(uintptr) int
	cfArrayAt      func(uintptr, int) uintptr
	cfStrGetCStr   func(uintptr, unsafe.Pointer, int, uint32) bool
	ctCopyFam      func() uintptr
	ctCreateFont   func(uintptr, float64, uintptr) uintptr
	ctCopyDispName func(uintptr) uintptr

	mouseDownRecOnce   sync.Once
	lastMouseDownByWin sync.Map // uintptr(NSWindow) -> objc.ID (retained NSEvent)
)

func initMacFrameworks() bool {
	macFWOnce.Do(func() {
		for _, fw := range []string{
			"/System/Library/Frameworks/Foundation.framework/Foundation",
			"/System/Library/Frameworks/AppKit.framework/AppKit",
			"/System/Library/Frameworks/WebKit.framework/WebKit",
		} {
			if _, err := purego.Dlopen(fw, purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
				return
			}
		}
		var err error
		cfLib, err = purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		ctLib, err = purego.Dlopen("/System/Library/Frameworks/CoreText.framework/CoreText", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&cfReleaseFn, cfLib, "CFRelease")
		purego.RegisterLibFunc(&cfArrayCount, cfLib, "CFArrayGetCount")
		purego.RegisterLibFunc(&cfArrayAt, cfLib, "CFArrayGetValueAtIndex")
		purego.RegisterLibFunc(&cfStrGetCStr, cfLib, "CFStringGetCString")
		purego.RegisterLibFunc(&ctCopyFam, ctLib, "CTFontManagerCopyAvailableFontFamilyNames")
		purego.RegisterLibFunc(&ctCreateFont, ctLib, "CTFontCreateWithName")
		purego.RegisterLibFunc(&ctCopyDispName, ctLib, "CTFontCopyDisplayName")

		macFWReady = true
	})
	return macFWReady
}

func nsStringPurego(s string) objc.ID {
	return objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), s)
}

// setNativeWindowAppearance 在主线程设置 NSWindow.appearance，使原生标题栏随应用主题切换。
func setNativeWindowAppearance(nsWin unsafe.Pointer, effectiveTheme string) {
	if nsWin == nil || !initMacFrameworks() {
		return
	}
	name := "NSAppearanceNameDarkAqua"
	if effectiveTheme == "light" {
		name = "NSAppearanceNameAqua"
	}
	application.InvokeSync(func() {
		win := objc.ID(uintptr(nsWin))
		if win == 0 {
			return
		}
		app := objc.ID(objc.GetClass("NSAppearance")).Send(objc.RegisterName("appearanceNamed:"), nsStringPurego(name))
		if app != 0 {
			win.Send(objc.RegisterName("setAppearance:"), app)
		}
	})
}

// installDocumentStartScript 向窗口内 WKWebView 的 WKUserContentController 注册
// AtDocumentStart 脚本，并禁用触控板左右滑前进后退与双指捏合缩放，保持桌面应用手感。
func installDocumentStartScript(nsWin unsafe.Pointer, source string) {
	if nsWin == nil || !initMacFrameworks() {
		return
	}
	application.InvokeSync(func() {
		ensureMouseDownRecorderMainThread()
		win := objc.ID(uintptr(nsWin))
		if win == 0 {
			return
		}
		contentView := win.Send(objc.RegisterName("contentView"))
		wv := findWKWebView(contentView, 0)
		if wv == 0 {
			return
		}
		wv.Send(objc.RegisterName("setAllowsBackForwardNavigationGestures:"), false)
		wv.Send(objc.RegisterName("setAllowsMagnification:"), false)
		if source == "" {
			return
		}
		cfg := wv.Send(objc.RegisterName("configuration"))
		if cfg == 0 {
			return
		}
		ucc := cfg.Send(objc.RegisterName("userContentController"))
		if ucc == 0 {
			return
		}
		const atDocumentStart = 0
		script := objc.ID(objc.GetClass("WKUserScript")).
			Send(objc.RegisterName("alloc")).
			Send(objc.RegisterName("initWithSource:injectionTime:forMainFrameOnly:"),
				nsStringPurego(source), atDocumentStart, true)
		if script != 0 {
			ucc.Send(objc.RegisterName("addUserScript:"), script)
			script.Send(objc.RegisterName("release"))
		}
	})
}

func findWKWebView(view objc.ID, depth int) objc.ID {
	if view == 0 || depth > 2 {
		return 0
	}
	wvCls := objc.GetClass("WKWebView")
	if wvCls != 0 && objc.Send[bool](view, objc.RegisterName("isKindOfClass:"), wvCls) {
		return view
	}
	subs := view.Send(objc.RegisterName("subviews"))
	if subs == 0 {
		return 0
	}
	cnt := objc.Send[int](subs, objc.RegisterName("count"))
	selAt := objc.RegisterName("objectAtIndex:")
	for i := 0; i < cnt; i++ {
		sub := subs.Send(selAt, uint(i))
		if hit := findWKWebView(sub, depth+1); hit != 0 {
			return hit
		}
	}
	return 0
}

// activateProcessByPID 通过 NSRunningApplication 激活已运行的同应用实例，避免触发 System Events 权限弹窗。
func activateProcessByPID(pid int) bool {
	if pid <= 0 || !initMacFrameworks() {
		return false
	}
	app := objc.ID(objc.GetClass("NSRunningApplication")).
		Send(objc.RegisterName("runningApplicationWithProcessIdentifier:"), int32(pid))
	if app == 0 {
		return false
	}
	const nsApplicationActivateIgnoringOtherApps = uint(1 << 1)
	return objc.Send[bool](app, objc.RegisterName("activateWithOptions:"), nsApplicationActivateIgnoringOtherApps)
}

// ensureMouseDownRecorderMainThread 注册纯记录型 NSEvent local monitor，
// 仅按 NSWindow 指针缓存最近一次 NSLeftMouseDown，绝不拦截或吞掉任何鼠标事件。
func ensureMouseDownRecorderMainThread() {
	mouseDownRecOnce.Do(func() {
		const nsEventMaskLeftMouseDown = uint(1 << 1)
		const nsEventMaskLeftMouseUp = uint(1 << 2)
		selWin := objc.RegisterName("window")
		selRetain := objc.RegisterName("retain")
		selRelease := objc.RegisterName("release")
		selAddMon := objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:")
		nsEventCls := objc.ID(objc.GetClass("NSEvent"))

		downBlock := objc.NewBlock(func(b objc.Block, event objc.ID) objc.ID {
			if event != 0 {
				win := event.Send(selWin)
				if win != 0 {
					event.Send(selRetain)
					if prev, loaded := lastMouseDownByWin.Swap(uintptr(win), event); loaded {
						if prevID, ok := prev.(objc.ID); ok && prevID != 0 {
							prevID.Send(selRelease)
						}
					}
				}
			}
			return event
		})
		nsEventCls.Send(selAddMon, nsEventMaskLeftMouseDown, downBlock)
		downBlock.Release()

		upBlock := objc.NewBlock(func(b objc.Block, event objc.ID) objc.ID {
			if event != 0 {
				win := event.Send(selWin)
				if win != 0 {
					if prev, loaded := lastMouseDownByWin.LoadAndDelete(uintptr(win)); loaded {
						if prevID, ok := prev.(objc.ID); ok && prevID != 0 {
							prevID.Send(selRelease)
						}
					}
				}
			}
			return event
		})
		nsEventCls.Send(selAddMon, nsEventMaskLeftMouseUp, upBlock)
		upBlock.Release()
	})
}

// startNativeWindowDrag 在主线程触发 NSWindow.performWindowDragWithEvent: 实现原生标题栏拖拽。
func startNativeWindowDrag(nsWin unsafe.Pointer) {
	if nsWin == nil || !initMacFrameworks() {
		return
	}
	application.InvokeSync(func() {
		ensureMouseDownRecorderMainThread()
		win := objc.ID(uintptr(nsWin))
		if win == 0 {
			return
		}
		var ev objc.ID
		fromCache := false
		if cached, ok := lastMouseDownByWin.LoadAndDelete(uintptr(win)); ok {
			if cachedID, okID := cached.(objc.ID); okID && cachedID != 0 {
				ev = cachedID
				fromCache = true
			}
		}
		if fromCache {
			defer ev.Send(objc.RegisterName("release"))
		} else {
			ev = objc.ID(objc.GetClass("NSApplication")).
				Send(objc.RegisterName("sharedApplication")).
				Send(objc.RegisterName("currentEvent"))
		}
		// AppKit 要求 performWindowDragWithEvent: 必须接收 NSEventTypeLeftMouseDown (1)。
		const nsEventTypeLeftMouseDown = uint(1)
		if ev != 0 && objc.Send[uint](ev, objc.RegisterName("type")) == nsEventTypeLeftMouseDown {
			win.Send(objc.RegisterName("performWindowDragWithEvent:"), ev)
		}
	})
}

func cfStringToGo(cfStr uintptr) string {
	if cfStr == 0 {
		return ""
	}
	const kCFStringEncodingUTF8 = uint32(0x08000100)
	var buf [512]byte
	if !cfStrGetCStr(cfStr, unsafe.Pointer(&buf[0]), len(buf), kCFStringEncodingUTF8) {
		return ""
	}
	n := 0
	for n < len(buf) && buf[n] != 0 {
		n++
	}
	return string(buf[:n])
}

func init() {
	uisrv.SetFontListHook(newPuregoFontListHook())
}

func newPuregoFontListHook() uisrv.FontListHook {
	return func() ([]uisrv.FontFamily, error) {
		if !initMacFrameworks() || ctCopyFam == nil {
			return nil, errors.New("CoreText 不可用")
		}
		arr := ctCopyFam()
		if arr == 0 {
			return nil, errors.New("CTFontManagerCopyAvailableFontFamilyNames 枚举失败")
		}
		defer cfReleaseFn(arr)

		n := cfArrayCount(arr)
		out := make([]uisrv.FontFamily, 0, n)
		seen := make(map[string]struct{}, n)
		for i := 0; i < n; i++ {
			famRef := cfArrayAt(arr, i)
			fam := cfStringToGo(famRef)
			if fam == "" || fam[0] == '.' {
				continue
			}
			if _, dup := seen[fam]; dup {
				continue
			}
			seen[fam] = struct{}{}
			locName := fam
			if ctCreateFont != nil && ctCopyDispName != nil {
				font := ctCreateFont(famRef, 0, 0)
				if font != 0 {
					locRef := ctCopyDispName(font)
					if locRef != 0 {
						if s := cfStringToGo(locRef); s != "" {
							locName = s
						}
						cfReleaseFn(locRef)
					}
					cfReleaseFn(font)
				}
			}
			out = append(out, uisrv.FontFamily{Family: fam, Name: locName})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Family < out[j].Family })
		return out, nil
	}
}
