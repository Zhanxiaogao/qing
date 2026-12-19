//go:build darwin

package sysproc

// macOS 的 .app 图标提取链路（工单 #13，补齐 sysproc 最后一个 darwin stub）：
//
// 登记的可执行路径 → 向上找 .app bundle → Contents/Info.plist（CFBundleIconFile）
// → Contents/Resources/<icon>.icns → 纯 Go 解析（icns = magic + 逐 chunk type/len，
// 现代 icns 的图像块本身就是 PNG）→ 解码后重编码 PNG 返回。
//
// 全程纯 Go、零子进程：图标抽取发生在每个会话渲染时（消费端 /api/appicon?name=…），
// 不能像进程反查那样起 lsof/ps。取不到（CLI 工具不在 .app 内、Info.plist 缺失、
// 图标是 asset catalog 等）一律返回 nil —— 消费端按 404 处理、前端隐藏 <img> 显示
// 首字母，这条降级路径是文档化行为，不是失败。
//
// 二进制 plist：大厂 App（Xcode/GarageBand/Tunnelblick 等）的 Info.plist 是
// bplist00 格式，这里带一个只够读顶层 dict 的最小解析器；XML 格式走 encoding/xml。

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf16"
)

// ————— 对外入口 —————

var (
	iconMu    sync.Mutex
	iconCache = map[string][]byte{}
	iconTried = map[string]bool{} // 失败也记一笔：列表页反复渲染不能反复读盘

	nativeIconRunnerMu sync.RWMutex
	nativeIconRunner   func(func())
)

// SetNativeIconMainThreadRunner 注册将原生 AppKit 图标提取派发到主线程的执行器（由 mac 壳在事件循环就绪后注入、退出前清零）。
func SetNativeIconMainThreadRunner(fn func(func())) {
	nativeIconRunnerMu.Lock()
	nativeIconRunner = fn
	nativeIconRunnerMu.Unlock()
}

func currentNativeIconRunner() func(func()) {
	nativeIconRunnerMu.RLock()
	fn := nativeIconRunner
	nativeIconRunnerMu.RUnlock()
	return fn
}

// AppIconByName 返回该应用图标的 PNG 字节；识别不到则返回 nil。
// name 必须是 RegisterApp 登记过的进程名（与 Windows 版同一契约）。
func AppIconByName(name string) []byte {
	key := strings.TrimSpace(name)
	if key == "" {
		return nil
	}
	appMu.RLock()
	exePath := apps[key]
	appMu.RUnlock()
	if exePath == "" {
		return nil
	}

	iconMu.Lock()
	if data, ok := iconCache[key]; ok {
		iconMu.Unlock()
		return data
	}
	if iconTried[key] {
		iconMu.Unlock()
		return nil
	}
	iconMu.Unlock()

	data, err := appIconPNG(exePath)
	iconMu.Lock()
	if err == nil && len(data) > 0 {
		iconCache[key] = data
	} else {
		iconTried[key] = true
	}
	iconMu.Unlock()
	return data
}

// ResolveAppIcon 在未登记运行路径时，按常见安装目录兜底解析 .app 图标。
func ResolveAppIcon(name string) []byte {
	key := strings.TrimSpace(name)
	if key == "" {
		return nil
	}
	if data := AppIconByName(key); len(data) > 0 {
		return data
	}
	home, _ := os.UserHomeDir()
	appName := key
	if !strings.HasSuffix(strings.ToLower(appName), ".app") {
		appName += ".app"
	}
	cands := []string{
		filepath.Join("/Applications", appName),
		filepath.Join("/System/Applications", appName),
		filepath.Join("/System/Applications/Utilities", appName),
	}
	if home != "" {
		cands = append(cands, filepath.Join(home, "Applications", appName))
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			if data, err := appIconPNG(c); err == nil && len(data) > 0 {
				return data
			}
		}
	}
	return nil
}

// appIconPNG 从 .app bundle 提取图标的完整链路。优先纯 Go 解析 .icns；
// 现代应用仅使用 Assets.car 时回退 NSWorkspace 原生图标提取。
func appIconPNG(exePath string) ([]byte, error) {
	bundle := appBundleRoot(exePath)
	if bundle == "" {
		if data := nsWorkspaceIconPNG(exePath); len(data) > 0 {
			return data, nil
		}
		return nil, fmt.Errorf("路径不在 .app bundle 内: %s", exePath)
	}
	if raw, err := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist")); err == nil {
		iconFile, execName := parseInfoPlist(raw)
		if icnsPath := findIconFile(bundle, iconFile, execName); icnsPath != "" {
			if data, err := os.ReadFile(icnsPath); err == nil {
				if pngBytes, err := parseICNS(data); err == nil && len(pngBytes) > 0 {
					return pngBytes, nil
				}
			}
		}
	}
	if data := nsWorkspaceIconPNG(bundle); len(data) > 0 {
		return data, nil
	}
	return nil, errors.New("无法从 bundle 提取图标")
}

// appBundleRoot 从可执行路径向上找 .app bundle 根（最后一个以 .app 结尾的路径段，
// 大小写不敏感）。不在 bundle 内返回空串。
func appBundleRoot(exePath string) string {
	parts := strings.Split(exePath, "/")
	for i := len(parts) - 1; i > 0; i-- {
		if strings.EqualFold(parts[i], ".app") {
			continue // 防御：目录恰好叫 ".app" 不是 bundle
		}
		if strings.HasSuffix(strings.ToLower(parts[i]), ".app") {
			return strings.Join(parts[:i+1], "/")
		}
	}
	return ""
}

// findIconFile 按 macOS 惯例解析图标文件路径。CFBundleIconFile 通常不带扩展名
// （"AppIcon" → Resources/AppIcon.icns）；缺失时依次回退 CFBundleExecutable 与
// bundle 名（多数 App 的 icns 与可执行文件同名）。候选都不存在返回空串。
func findIconFile(bundle, iconFile, execName string) string {
	res := filepath.Join(bundle, "Contents", "Resources")
	var cands []string
	if iconFile != "" {
		if filepath.Ext(iconFile) == "" {
			cands = append(cands, filepath.Join(res, iconFile+".icns"))
		}
		cands = append(cands, filepath.Join(res, iconFile))
	}
	if execName != "" && execName != iconFile {
		cands = append(cands, filepath.Join(res, execName+".icns"))
	}
	base := strings.TrimSuffix(filepath.Base(bundle), ".app")
	if base != "" && base != iconFile && base != execName {
		cands = append(cands, filepath.Join(res, base+".icns"))
	}
	for _, c := range cands {
		if st, err := os.Stat(c); err == nil && !st.IsDir() && st.Size() > 0 {
			return c
		}
	}
	return ""
}

// ————— Info.plist 解析 —————

// parseInfoPlist 取出图标定位所需的两个键。按格式分派：bplist00 → 二进制解析器；
// 其余含 "<plist" 的按 XML 解析；两者都不是返回空串（调用方按「没有图标」处理）。
func parseInfoPlist(data []byte) (iconFile, execName string) {
	switch {
	case bytes.HasPrefix(data, []byte("bplist00")):
		return parseInfoPlistBinary(data)
	case bytes.Contains(data, []byte("<plist")):
		return parseInfoPlistXML(data)
	}
	return "", ""
}

// parseInfoPlistXML 解析 XML plist 的顶层 dict，只提取 CFBundleIconFile /
// CFBundleExecutable 两个 string 值；嵌套 dict/array 值整棵跳过。
func parseInfoPlistXML(data []byte) (iconFile, execName string) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var (
		inTop   bool   // 已进入 plist 的顶层 dict
		pendKey string // 已读到、正在等待取值的 key
		grab    bool   // 正在收集 <string> 文本
		target  *string
		text    bytes.Buffer
		skip    int // 嵌套 dict/array 的跳过深度
	)
	for {
		tok, err := dec.Token()
		if err != nil {
			return iconFile, execName // EOF / 格式错误：返回已收集到的结果
		}
		switch e := tok.(type) {
		case xml.StartElement:
			switch {
			case skip > 0:
				skip++
			case grab:
				skip++ // 防御：<string> 内不允许嵌套元素
			case !inTop:
				if e.Name.Local == "dict" {
					inTop = true
				}
			case e.Name.Local == "dict" || e.Name.Local == "array":
				// 顶层 dict 的直接子元素只会是 key/值；dict/array 出现即值，
				// 整棵跳过（真实 App 大量 dict/array 值，如 CFBundleDocumentTypes）。
				skip = 1
				pendKey = ""
			case e.Name.Local == "key":
				k, ok := readPlistKeyText(dec)
				if !ok {
					return iconFile, execName
				}
				pendKey = k
			case pendKey == "CFBundleIconFile" || pendKey == "CFBundleExecutable":
				switch e.Name.Local {
				case "string":
					grab = true
					if pendKey == "CFBundleIconFile" {
						target = &iconFile
					} else {
						target = &execName
					}
				default: // integer / real / date / data / true / false …
					pendKey = ""
				}
			default:
				pendKey = "" // 顶层 dict 里其他键的值元素，不关心
			}
		case xml.CharData:
			if grab {
				text.Write(e)
			}
		case xml.EndElement:
			// skip 里的元素计数与 StartElement 一一对应（含 <true/> 这类
			// 自闭合元素的成对 Start/End token），任何元素都要回减。
			if skip > 0 {
				skip--
				continue
			}
			switch e.Name.Local {
			case "string":
				if grab {
					*target = text.String()
					text.Reset()
					grab = false
					target = nil
					pendKey = ""
				}
			case "dict", "array":
				if inTop && pendKey == "" {
					return iconFile, execName // 顶层 dict 结束
				}
			case "plist":
				return iconFile, execName
			}
		}
	}
}

// readPlistKeyText 读完 <key>…</key> 的文本（消费掉中间 CharData 与结束标记）。
func readPlistKeyText(dec *xml.Decoder) (string, bool) {
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		switch e := tok.(type) {
		case xml.CharData:
			b.Write(e)
		case xml.EndElement:
			if e.Name.Local == "key" {
				return b.String(), true
			}
			return "", false
		}
	}
}

// parseInfoPlistBinary 解析 bplist00 顶层 dict（最小实现：只认 dict、ASCII/UTF-16
// 字符串与整数长度前缀，够读 CFBundleIconFile/CFBundleExecutable 即可）。结构超出
// 支持范围或越界一律返回空串 —— 调用方按「没有图标」降级。
func parseInfoPlistBinary(data []byte) (iconFile, execName string) {
	if len(data) < 9+32 {
		return "", ""
	}
	// trailer 32 字节（CFBinaryPlistTrailer）：[0:6] unused+sortVersion、
	// [6] offsetIntSize、[7] objectRefSize、[8:16] numObjects、[16:24] topObject、
	// [24:32] offsetTableOffset。
	trailer := data[len(data)-32:]
	offsetIntSize := int(trailer[6])
	objectRefSize := int(trailer[7])
	if offsetIntSize < 1 || offsetIntSize > 8 || objectRefSize < 1 || objectRefSize > 8 {
		return "", ""
	}
	numObjects := int(beUint(trailer[8:16]))
	topObject := int(beUint(trailer[16:24]))
	tableOffset := int(beUint(trailer[24:32]))
	if numObjects <= 0 || topObject >= numObjects || tableOffset < 8 {
		return "", ""
	}
	tableEnd := tableOffset + numObjects*offsetIntSize
	if tableEnd > len(data)-32 {
		return "", ""
	}
	objectOffset := func(ref int) int {
		if ref < 0 || ref >= numObjects {
			return -1
		}
		off := int(beUint(data[tableOffset+ref*offsetIntSize : tableOffset+(ref+1)*offsetIntSize]))
		if off < 8 || off >= tableOffset {
			return -1
		}
		return off
	}
	// parseString 只解析字符串对象（ASCII 0x5x / UTF-16BE 0x6x）。
	parseString := func(ref int) (string, bool) {
		off := objectOffset(ref)
		if off < 0 || off >= len(data) {
			return "", false
		}
		marker := data[off]
		length := int(marker & 0x0F)
		cur := off + 1
		if length == 0x0F { // 长度溢出：后跟一个整数对象
			n, next, ok := parseBplistInt(data, cur)
			if !ok {
				return "", false
			}
			length, cur = n, next
		}
		switch marker >> 4 {
		case 0x5: // ASCII
			if cur+length > tableOffset {
				return "", false
			}
			return string(data[cur : cur+length]), true
		case 0x6: // UTF-16BE，length 是字符数
			if cur+length*2 > tableOffset {
				return "", false
			}
			units := make([]uint16, length)
			for i := range units {
				units[i] = binary.BigEndian.Uint16(data[cur+i*2:])
			}
			return string(utf16.Decode(units)), true
		}
		return "", false
	}
	// 顶层对象必须是 dict（0xDx）。
	off := objectOffset(topObject)
	if off < 0 || data[off]>>4 != 0xD {
		return "", ""
	}
	count := int(data[off] & 0x0F)
	cur := off + 1
	if count == 0x0F {
		n, next, ok := parseBplistInt(data, cur)
		if !ok {
			return "", ""
		}
		count, cur = n, next
	}
	for i := 0; i < count; i++ {
		keyRefOff := cur + i*objectRefSize
		valRefOff := cur + (count+i)*objectRefSize
		if valRefOff+objectRefSize > tableOffset {
			break
		}
		keyRef := int(beUint(data[keyRefOff : keyRefOff+objectRefSize]))
		valRef := int(beUint(data[valRefOff : valRefOff+objectRefSize]))
		k, ok := parseString(keyRef)
		if !ok {
			continue
		}
		if k != "CFBundleIconFile" && k != "CFBundleExecutable" {
			continue
		}
		v, ok := parseString(valRef)
		if !ok {
			continue
		}
		if k == "CFBundleIconFile" {
			iconFile = v
		} else {
			execName = v
		}
	}
	return iconFile, execName
}

// parseBplistInt 解析一个 bplist 整数对象（0x1 高半字节，低半字节 n 表示 2^n 字节
// 大端），返回 (值, 对象结束位置, 是否成功)。
func parseBplistInt(data []byte, off int) (int, int, bool) {
	if off >= len(data) || data[off]>>4 != 0x1 {
		return 0, off, false
	}
	size := 1 << (data[off] & 0x0F)
	if size > 8 || off+1+size > len(data) {
		return 0, off, false
	}
	return int(beUint(data[off+1 : off+1+size])), off + 1 + size, true
}

// beUint 把一段大端字节读成 uint64（越界短读按 0 处理由调用方先行校验）。
func beUint(b []byte) uint64 {
	var v uint64
	for _, c := range b {
		v = v<<8 | uint64(c)
	}
	return v
}

// ————— icns 解析 —————

// parseICNS 从 icns 文件数据里抽出最大的 PNG 块并重编码为标准 PNG。
//
// icns 布局：8 字节文件头（magic "icns" + 4 字节总长）+ 逐个元素（4 字节类型 +
// 4 字节元素长（含这 8 字节头）+ 载荷）。现代 icns 的 ic08/ic09/ic10… 元素载荷
// 就是 PNG；老式 is32/il32 与 ic07(JP2) 不是 PNG，用 image/png 的 DecodeConfig
// 探测失败即跳过。「最大」按解码出的像素面积算，不依赖类型表。
func parseICNS(data []byte) ([]byte, error) {
	if len(data) < 8 || string(data[:4]) != "icns" {
		return nil, errors.New("不是 icns 文件（magic 不符）")
	}
	best := []byte{}
	bestArea := 0
	off := 8
	for off+8 <= len(data) {
		size := int(binary.BigEndian.Uint32(data[off+4 : off+8]))
		if size < 8 || off+size > len(data) {
			return nil, fmt.Errorf("icns 元素长度越界（off=%d size=%d）", off, size)
		}
		payload := data[off+8 : off+size]
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(payload)); err == nil {
			if area := cfg.Width * cfg.Height; area > bestArea {
				bestArea, best = area, payload
			}
		}
		off += size
	}
	if len(best) == 0 {
		return nil, errors.New("icns 里没有可解码的 PNG 块")
	}
	img, err := png.Decode(bytes.NewReader(best))
	if err != nil {
		return nil, fmt.Errorf("PNG 块解码失败: %w", err)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, fmt.Errorf("PNG 重编码失败: %w", err)
	}
	return out.Bytes(), nil
}
