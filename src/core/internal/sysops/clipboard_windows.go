//go:build windows

// Package sysops 的剪贴板写入（Windows 原生实现）。
//
// 为什么要走 Win32 而不是复用浏览器的 navigator.clipboard.write：
// WebView2 / Chromium 写图片到剪贴板时只注册 PNG 自有格式 —— 微信能读，
// 但**资源管理器 / 画图**需要 CF_DIB，于是用户实测「复制后在桌面粘贴无反应」。
// 这里同时写 CF_DIB（标准位图）与 CF_HDROP（一份临时 PNG 文件），两边都认。
//
// 全程纯 syscall（不引入 CGO），所以 cmd/core（CGO_ENABLED=0 的内核）也能编译。
package sysops

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"qing/core/internal/i18n"
)

var (
	clipUser32   = syscall.NewLazyDLL("user32.dll")
	clipKernel32 = syscall.NewLazyDLL("kernel32.dll")

	procOpenClipboard    = clipUser32.NewProc("OpenClipboard")
	procEmptyClipboard   = clipUser32.NewProc("EmptyClipboard")
	procSetClipboardData = clipUser32.NewProc("SetClipboardData")
	procCloseClipboard   = clipUser32.NewProc("CloseClipboard")

	procGlobalAlloc  = clipKernel32.NewProc("GlobalAlloc")
	procGlobalLock   = clipKernel32.NewProc("GlobalLock")
	procGlobalUnlock = clipKernel32.NewProc("GlobalUnlock")
	procGlobalFree   = clipKernel32.NewProc("GlobalFree")
	// RtlMoveMemory 就是 kernel32 的 memmove：用它把 Go 切片拷进 HGLOBAL，
	// 避免在 Go 侧做「uintptr → unsafe.Pointer」反转（go vet 的 unsafeptr 检查会拦）。
	procRtlMoveMemory = clipKernel32.NewProc("RtlMoveMemory")
)

const (
	cfDIB         = 8
	cfUnicodeText = 13
	cfHDROP       = 15
	gmemMoveable  = 0x0002
	dibHeaderSz   = 40
)

// SetClipboardImagePNG 把 PNG 字节写进系统剪贴板（同时提供 CF_DIB 与 CF_HDROP）。
//
// CF_DIB → 桌面 / 画图 / Office 等「粘贴为位图」的场景；
// CF_HDROP → 资源管理器 / 桌面「粘贴为文件」的场景（指向 %TEMP%\qing-clipboard\qing-clip.png）。
// 只要其中一种写成功即视为成功（两种都失败才返回错误）。
func SetClipboardImagePNG(pngBytes []byte) error {
	if len(pngBytes) == 0 {
		return errors.New(i18n.TActive(i18n.KeyCoreClipImgEmpty))
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return errors.New(i18n.TActive(i18n.KeyCoreClipNotPng))
	}
	dib, err := encodeDIB(img)
	if err != nil {
		return err
	}
	hdrop := buildHDrop(pngBytes) // 失败不阻断：CF_DIB 已覆盖多数场景

	if err := openClipboard(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()

	wrote := false
	if h := allocGlobal(dib); h != 0 {
		if r, _, _ := procSetClipboardData.Call(cfDIB, h); r != 0 {
			wrote = true
		} else {
			procGlobalFree.Call(h) // 所有权未转移，必须自己释放，否则泄漏 HGLOBAL
		}
	}
	if len(hdrop) > 0 {
		if h := allocGlobal(hdrop); h != 0 {
			if r, _, _ := procSetClipboardData.Call(cfHDROP, h); r != 0 {
				wrote = true
			} else {
				procGlobalFree.Call(h)
			}
		}
	}
	if !wrote {
		return errors.New(i18n.TActive(i18n.KeyCoreClipWriteBusy))
	}
	return nil
}

// SetClipboardText 把 UTF-8 文本以 CF_UNICODETEXT 写入 Windows 系统剪贴板。
func SetClipboardText(text string) error {
	u := utf16.Encode([]rune(text))
	u = append(u, 0)
	buf := make([]byte, len(u)*2)
	for i, c := range u {
		binary.LittleEndian.PutUint16(buf[i*2:], c)
	}

	if err := openClipboard(); err != nil {
		return err
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()

	h := allocGlobal(buf)
	if h == 0 {
		return errors.New(i18n.TActive(i18n.KeyCoreClipWriteBusy))
	}
	if r, _, _ := procSetClipboardData.Call(cfUnicodeText, h); r == 0 {
		procGlobalFree.Call(h)
		return errors.New(i18n.TActive(i18n.KeyCoreClipWriteBusy))
	}
	return nil
}

// openClipboard 打开剪贴板。别的程序（截图工具、输入法）可能短暂持有它，
// 所以带重试 —— 直接失败会让用户看到「偶发复制不了」。
func openClipboard() error {
	for i := 0; i < 20; i++ {
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			return nil
		}
		time.Sleep(15 * time.Millisecond)
	}
	return errors.New(i18n.TActive(i18n.KeyCoreClipOpenBusy))
}

// encodeDIB 把任意 image.Image 编码成 CF_DIB 需要的「BITMAPINFOHEADER + 32bpp 像素」。
// 像素自底向上、每像素 BGRA，行按 4 字节对齐（32bpp 天然对齐）。
func encodeDIB(src image.Image) ([]byte, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w > 20000 || h > 20000 {
		return nil, errors.New(i18n.TActive(i18n.KeyCoreClipBadSize))
	}
	// 统一转 NRGBA（内存序 R,G,B,A），与 DIB 的 BGRA 只差通道顺序，取像素最省事
	rgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Src)

	stride := w * 4
	out := make([]byte, dibHeaderSz+stride*h)
	binary.LittleEndian.PutUint32(out[0:], dibHeaderSz)       // biSize
	binary.LittleEndian.PutUint32(out[4:], uint32(w))         // biWidth
	binary.LittleEndian.PutUint32(out[8:], uint32(h))         // biHeight（正数 = 自底向上）
	binary.LittleEndian.PutUint16(out[12:], 1)                // biPlanes
	binary.LittleEndian.PutUint16(out[14:], 32)               // biBitCount
	binary.LittleEndian.PutUint32(out[20:], uint32(stride*h)) // biSizeImage
	for y := 0; y < h; y++ {
		srcRow := rgba.Pix[(h-1-y)*rgba.Stride:] // DIB 自底向上，第 0 行对应图片最后一行
		dstRow := out[dibHeaderSz+y*stride:]
		for x := 0; x < w; x++ {
			s := srcRow[x*4:]
			d := dstRow[x*4:]
			d[0] = s[2] // B
			d[1] = s[1] // G
			d[2] = s[0] // R
			d[3] = s[3] // A
		}
	}
	return out, nil
}

// buildHDrop 构造 CF_HDROP（DROPFILES + 宽字符路径 + 双 NUL）。
// 会先把 PNG 落到 %TEMP%\qing-clipboard\qing-clip.png（同名覆盖，不累积垃圾）。
func buildHDrop(pngBytes []byte) []byte {
	dir := filepath.Join(os.TempDir(), "qing-clipboard")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	fp := filepath.Join(dir, "qing-clip.png")
	if err := os.WriteFile(fp, pngBytes, 0o644); err != nil {
		return nil
	}
	u := utf16.Encode([]rune(fp))
	u = append(u, 0)
	buf := make([]byte, 20+len(u)*2)
	binary.LittleEndian.PutUint32(buf[0:], 20) // pFiles：文件列表相对本结构的偏移
	binary.LittleEndian.PutUint32(buf[16:], 1) // fWide = 1（宽字符路径）
	for i, c := range u {
		binary.LittleEndian.PutUint16(buf[20+i*2:], c)
	}
	return buf
}

// allocGlobal 在全局堆上分配一块并拷入数据，返回 HGLOBAL（失败返回 0）。
// SetClipboardData 成功后所有权转移给系统，调用方不要再释放。
func allocGlobal(b []byte) uintptr {
	if len(b) == 0 {
		return 0
	}
	h, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(len(b)))
	if h == 0 {
		return 0
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return 0
	}
	// 用系统 memmove 拷贝：不把 uintptr 反转为 unsafe.Pointer（go vet unsafeptr 会拦）
	procRtlMoveMemory.Call(p, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	procGlobalUnlock.Call(h)
	return h
}
