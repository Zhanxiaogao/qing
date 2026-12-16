//go:build windows

package main

import (
	"errors"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"qing/core/internal/uisrv"
)

// Windows 壳的界面字体枚举实现：通过 GDI EnumFontFamiliesExW 获取本机可用字体族。
// GDI 的 lfFaceName 已按系统语言本地化，无需引入额外的 COM/DirectWrite 绑定；
// 回调期间使用互斥锁保护包级收集器并通过 RtlMoveMemory 读取原生 LOGFONTW，
// 避免经 lParam 往返 Go 指针触发 GC / checkptr 违规。

var (
	procEnumFontFamiliesExW = gdi32Ext.NewProc("EnumFontFamiliesExW")
	procGetDC               = user32.NewProc("GetDC")
	procReleaseDC           = user32.NewProc("ReleaseDC")
	procRtlMoveMemory       = kernel32.NewProc("RtlMoveMemory")

	fontEnumMu          sync.Mutex
	activeFontCollector *fontCollector
)

// fontEnumProc 是 FONTENUMPROCW 的 Go 回调实现，返回 1 表示继续枚举。
// EnumFontFamiliesExW 在调用线程同步触发此回调，由 fontEnumMu 串行化访问 activeFontCollector。
func fontEnumProc(lpelfe, _lpntme, _fontType, _lParam uintptr) uintptr {
	c := activeFontCollector
	if lpelfe == 0 || c == nil {
		return 1
	}
	var lf logFontW
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&lf)), lpelfe, unsafe.Sizeof(lf))
	family := syscall.UTF16ToString(lf.FaceName[:])
	// "@" 前缀为竖排字体变体，CSS font-family 不可选，直接过滤。
	if family == "" || strings.HasPrefix(family, "@") {
		return 1
	}
	if _, dup := c.seen[family]; dup {
		return 1
	}
	c.seen[family] = struct{}{}
	c.out = append(c.out, uisrv.FontFamily{Family: family})
	return 1
}

var fontEnumCallback = syscall.NewCallback(fontEnumProc)

// logFontW 与 wingdi.h 的 tagLOGFONTW 逐字段对齐（x64 下固定 92 字节，无填充洞）。
type logFontW struct {
	Height, Width, Escapement, Orientation, Weight int32
	Italic, Underline, StrikeOut                   byte
	CharSet, OutPrecision, ClipPrecision           byte
	Quality, PitchAndFamily                        byte
	FaceName                                       [32]uint16
}

type fontCollector struct {
	seen map[string]struct{}
	out  []uisrv.FontFamily
}

const defaultCharset = 1 // DEFAULT_CHARSET

// newFontListHook 返回 Windows 平台的系统字体族枚举钩子。
func newFontListHook() uisrv.FontListHook {
	return func() ([]uisrv.FontFamily, error) {
		hdc, _, _ := procGetDC.Call(0)
		if hdc == 0 {
			return nil, errors.New("GetDC(0) failed")
		}
		defer procReleaseDC.Call(0, hdc)

		c := &fontCollector{seen: make(map[string]struct{}, 128)}
		lf := logFontW{CharSet: defaultCharset}

		fontEnumMu.Lock()
		activeFontCollector = c
		_, _, _ = procEnumFontFamiliesExW.Call(
			hdc, uintptr(unsafe.Pointer(&lf)), fontEnumCallback, 0, 0)
		activeFontCollector = nil
		fontEnumMu.Unlock()

		runtime.KeepAlive(lf)

		out := c.out
		sort.Slice(out, func(i, j int) bool { return out[i].Family < out[j].Family })
		return out, nil
	}
}
