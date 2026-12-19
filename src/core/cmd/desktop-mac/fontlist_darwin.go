//go:build darwin && cgo

package main

// macOS 壳的「界面字体」枚举实现。
//
// 为什么走 CoreText 而不是扫字体目录：应用注册的字体（含用户态临时字体）不在
// /System/Library/Fonts 等目录里；CTFontManagerCopyAvailableFontFamilyNames
// 返回的就是渲染引擎实际可用的族表，与 WKWebView 能渲染的字体一致。
//
// 与 shellhooks_darwin.go 的对话框 hook 同一分工：uisrv 只定契约（fonts.go），
// 平台实现在壳侧注册，cmd/core 永不注册 ⇒ /api/fonts 在内核/浏览器模式回 501。
// 契约测试在 uisrv/fonts_test.go（假钩子）；真实枚举只能在真机验收。
//
// ⚠ Go/C 边界刻意走「char* + int」平面协议（qingEnumFontFamilies 一次吐完），
// 而不是在 Go 侧逐个调 CoreText：CoreText 的 CFArrayRef / CFStringRef /
// CTFontRef 都是不透明 `const struct … *`，cgo 把它们生成为 uintptr 别名
// （不可与 nil 比较、不可直接转指针，实测 go tool cgo：
// `type _Ctype_CFArrayRef uintptr`），逐 API 调用要么到处做 unsafe 回转、
// 要么被 vet -unsafeptr 拦下。把枚举循环整个放进下面的 C 段，边界只剩
// 「缓冲指针 + 容量 + 行数」，两边的类型系统都不用建模对方。
//
// 本地化显示名：CTFontCopyLocalizedName(kCTFontDisplayNameAttribute) 按系统当前
// 语言返回（中文系统下 PingFang SC → 苹方-简）；取不到时与族名重复，前端对
// 「name == family」与「name 缺省」都按回退口径处理。排序口径：Go 侧按族名做
// 确定性排序（输出稳定可测）；最终展示顺序由前端 localeCompare 按本地化名排。
//
// 线程/生命周期：纯读取枚举，无对话框那套 STA/取消语义；缓冲 Go 侧分配、
// 本次调用内释放，C 侧不持有任何跨调用状态。

/*
#cgo LDFLAGS: -framework CoreText -framework CoreFoundation
#include <CoreText/CoreText.h>
#include <CoreFoundation/CoreFoundation.h>
#include <string.h>

// cfToUtf8 把 CFStringRef 拷成 UTF-8（截断到 cap-1 并保证 NUL 结尾），返回长度。
// 快路径用内部指针（ASCII/UTF-8 表示时非 NULL），慢路径走 CFStringGetCString。
static int cfToUtf8(CFStringRef s, char *dst, int cap) {
	if (!dst || cap <= 0) return 0;
	dst[0] = 0;
	if (!s) return 0;
	const char *fast = CFStringGetCStringPtr(s, kCFStringEncodingUTF8);
	if (fast) {
		size_t l = strlen(fast);
		if ((int)l >= cap) l = (size_t)(cap - 1);
		memcpy(dst, fast, l);
		dst[l] = 0;
		return (int)l;
	}
	if (CFStringGetCString(s, dst, cap, kCFStringEncodingUTF8)) return (int)strlen(dst);
	return 0;
}

// qingEnumFontFamilies 枚举可用字体族写进 out（UTF-8，每行一条 "family\tname\n"），
// name 为本地化显示名（取不到时与 family 重复）；返回写入条数，系统枚举失败返回 -1。
// "." 开头是系统隐藏字体（.AppleSystemUIFont / .PingFang SC 等），跳过不暴露；
// 缓冲不足以放下一整行时停止（丢弃残余半行），保证 out 永远是完整行序列。
int qingEnumFontFamilies(char *out, int cap) {
	CFArrayRef arr = CTFontManagerCopyAvailableFontFamilyNames();
	if (!arr) return -1;
	CFIndex n = CFArrayGetCount(arr);
	int count = 0, used = 0;
	for (CFIndex i = 0; i < n; i++) {
		CFStringRef fam = (CFStringRef)CFArrayGetValueAtIndex(arr, i);
		char fbuf[512], nbuf[512];
		if (!cfToUtf8(fam, fbuf, (int)sizeof fbuf)) continue;
		if (fbuf[0] == '.') continue;
		nbuf[0] = 0;
		CTFontRef font = CTFontCreateWithName(fam, 0, NULL);
		if (font) {
			// actualLanguageRange 传 NULL：不关心语言范围（CoreText 允许）。
			CFStringRef loc = CTFontCopyLocalizedName(font, kCTFontDisplayNameAttribute, NULL);
			if (loc) {
				cfToUtf8(loc, nbuf, (int)sizeof nbuf);
				CFRelease(loc);
			}
			CFRelease(font);
		}
		if (!nbuf[0]) cfToUtf8(fam, nbuf, (int)sizeof nbuf);
		int flen = (int)strlen(fbuf), nlen = (int)strlen(nbuf);
		int need = flen + 1 + nlen + 1;
		if (used + need > cap - 1) break;
		memcpy(out + used, fbuf, (size_t)flen); used += flen;
		out[used++] = '\t';
		memcpy(out + used, nbuf, (size_t)nlen); used += nlen;
		out[used++] = '\n';
		count++;
	}
	CFRelease(arr);
	out[used] = 0;
	return count;
}
*/
import "C"

import (
	"errors"
	"sort"
	"strings"

	"qing/core/internal/uisrv"
)

// fontEnumBufCap 单次枚举的平面缓冲容量（4MB）：约容 4000 条「族名\t本地化名」
// 全宽行。真机实测 macOS 全量族表 ~800 条 × 平均 <150B，正常用不到 200KB；
// 超限行为见 C 段注释（丢尾不截半行），count 照实返回。
const fontEnumBufCap = 4 << 20

// 本文件含 cgo：scripts/build-macos.sh 的 CGO_ENABLED=0（跨芯片）构建会把整个
// 文件剔除出编译，因此 main.go 不能直接引用本文件符号（会 undefined）。
// 注册走 init 自注册：cgo 构建下随包初始化注册；纯 go 构建下不注册 ⇒
// /api/fonts 回 501 ⇒ 前端回退内置精选字体列表（与内核/浏览器模式同一降级契约）。
func init() { uisrv.SetFontListHook(newFontListHook()) }

// newFontListHook 返回 macOS 的系统字体族枚举实现。
func newFontListHook() uisrv.FontListHook {
	return func() ([]uisrv.FontFamily, error) {
		buf := C.malloc(C.size_t(fontEnumBufCap))
		if buf == nil {
			return nil, errors.New("字体枚举缓冲区分配失败")
		}
		defer C.free(buf)
		n := int(C.qingEnumFontFamilies((*C.char)(buf), C.int(fontEnumBufCap)))
		if n < 0 {
			return nil, errors.New("CTFontManagerCopyAvailableFontFamilyNames 枚举失败")
		}
		out := make([]uisrv.FontFamily, 0, n)
		seen := make(map[string]struct{}, n)
		for _, line := range strings.Split(C.GoString((*C.char)(buf)), "\n") {
			line = strings.TrimRight(line, "\r")
			if line == "" {
				continue
			}
			family, name, hasTab := strings.Cut(line, "\t")
			if !hasTab || family == "" {
				continue
			}
			if _, dup := seen[family]; dup {
				continue // CoreText 理论上不重复；保底防同一族两条
			}
			seen[family] = struct{}{}
			out = append(out, uisrv.FontFamily{Family: family, Name: name})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Family < out[j].Family })
		return out, nil
	}
}
