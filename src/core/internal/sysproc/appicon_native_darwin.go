//go:build darwin && purego

package sysproc

import (
	"runtime"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	appKitOnce   sync.Once
	appKitOK     bool
	nativeIconMu sync.Mutex
)

func ensureAppKitLoaded() bool {
	appKitOnce.Do(func() {
		if _, err := purego.Dlopen("/System/Library/Frameworks/Foundation.framework/Foundation", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return
		}
		if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
			return
		}
		appKitOK = true
	})
	return appKitOK
}

type nsSize struct {
	_      structs.HostLayout
	Width  float64
	Height float64
}

// nsWorkspaceIconPNG 通过 AppKit NSWorkspace.iconForFile: 提取系统原生图标并编码为 PNG，
// 覆盖使用 Assets.car 而不带传统 .icns 的现代 macOS 应用。
//
// 线程安全硬约束：
// 1. 优先经桌面壳注册的主线程执行器派发至 AppKit 主线程，避免 macOS 14/15 后台线程触碰 AppKit 触发断言或死锁；
// 2. 无论在主线程还是回退线程执行，均在锁定同一 OS 线程（runtime.LockOSThread）的闭包内压入并 drain NSAutoreleasePool，
//    杜绝 Go goroutine 切线程后跨线程 drain AutoreleasePool 导致 SIGABRT/SIGSEGV 闪退。
func nsWorkspaceIconPNG(path string) []byte {
	if path == "" || !ensureAppKitLoaded() {
		return nil
	}
	var out []byte
	run := func() {
		nativeIconMu.Lock()
		defer nativeIconMu.Unlock()
		out = extractNSWorkspaceIconPNGOnLockedThread(path)
	}
	if runner := currentNativeIconRunner(); runner != nil {
		runner(run)
		return out
	}
	run()
	return out
}

func extractNSWorkspaceIconPNGOnLockedThread(path string) []byte {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(objc.RegisterName("new"))
	if pool == 0 {
		return nil
	}
	defer pool.Send(objc.RegisterName("drain"))

	ws := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	if ws == 0 {
		return nil
	}
	nsPath := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), path)
	if nsPath == 0 {
		return nil
	}
	img := ws.Send(objc.RegisterName("iconForFile:"), nsPath)
	if img == 0 {
		return nil
	}
	img.Send(objc.RegisterName("setSize:"), nsSize{Width: 64, Height: 64})
	tiff := img.Send(objc.RegisterName("TIFFRepresentation"))
	if tiff == 0 {
		return nil
	}
	rep := objc.ID(objc.GetClass("NSBitmapImageRep")).Send(objc.RegisterName("imageRepWithData:"), tiff)
	if rep == 0 {
		return nil
	}
	const nsBitmapImageFileTypePNG = uint(4)
	emptyDict := objc.ID(objc.GetClass("NSDictionary")).Send(objc.RegisterName("dictionary"))
	pngData := rep.Send(objc.RegisterName("representationUsingType:properties:"), nsBitmapImageFileTypePNG, emptyDict)
	if pngData == 0 {
		return nil
	}
	length := objc.Send[uint](pngData, objc.RegisterName("length"))
	if length == 0 || length > 4<<20 {
		return nil
	}
	bytesPtr := objc.Send[unsafe.Pointer](pngData, objc.RegisterName("bytes"))
	if bytesPtr == nil {
		return nil
	}
	out := make([]byte, int(length))
	copy(out, unsafe.Slice((*byte)(bytesPtr), int(length)))
	return out
}
