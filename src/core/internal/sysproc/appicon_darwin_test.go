//go:build darwin

package sysproc

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 仓库产物 assets/icon.icns（make_icns.py 生成，实测块结构：info/ic08/ic10/ic13，
// ic08、ic10、ic13 都是 PNG 块，最大为 ic10）。fixture 是独立于实现的真值来源。
func loadFixtureICNS(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "icon.icns"))
	if err != nil {
		t.Fatalf("读 fixture: %v", err)
	}
	return data
}

// parseICNS 返回的必须是合法 PNG（消费端 /api/appicon 按 image/png 下发）。
func TestParseICNS_FixtureYieldsPNG(t *testing.T) {
	out, err := parseICNS(loadFixtureICNS(t))
	if err != nil {
		t.Fatalf("parseICNS(fixture): %v", err)
	}
	if !bytes.HasPrefix(out, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("输出不是 PNG: % x", out[:4])
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("image/png 解不开 parseICNS 输出: %v", err)
	}
	b := img.Bounds()
	// fixture 里最大的块是 ic10（512×512@2x），至少要有 256×256。
	if b.Dx() < 256 || b.Dy() < 256 {
		t.Fatalf("选中的 PNG 尺寸过小: %dx%d", b.Dx(), b.Dy())
	}
}

func TestParseICNS_Malformed(t *testing.T) {
	if _, err := parseICNS([]byte("nope")); err == nil {
		t.Fatal("非法 magic 应报错")
	}
	if _, err := parseICNS(nil); err == nil {
		t.Fatal("空输入应报错")
	}
	// 头部声称的总长度超出实际数据。
	trunc := append([]byte("icns"), 0, 0, 1, 0)
	trunc = append(trunc, "ic09"...)
	trunc = append(trunc, 0, 0, 0, 16)
	trunc = append(trunc, 1, 2, 3, 4, 5, 6, 7, 8)
	if _, err := parseICNS(trunc); err == nil {
		t.Fatal("块长度越界应报错")
	}
	// 结构合法但没有任何可解的 PNG 块。
	noPNG := buildICNS(t, [][2][]byte{{[]byte("info"), []byte("junk-not-png")}})
	if _, err := parseICNS(noPNG); err == nil {
		t.Fatal("无 PNG 块应报错")
	}
}

// 从大到小选块：两个不同尺寸的 PNG 块并存时必须选中大的那个。
func TestParseICNS_LargestChunkWins(t *testing.T) {
	small := pngBytes(t, 1, 1)
	big := pngBytes(t, 7, 9)
	data := buildICNS(t, [][2][]byte{
		{[]byte("icp4"), small}, // 16×16 槽位，实际内容 1×1
		{[]byte("ic09"), big},   // 512 槽位，实际内容 7×9
		{[]byte("icp4"), small}, // 重复类型也不干扰
	})
	out, err := parseICNS(data)
	if err != nil {
		t.Fatalf("parseICNS: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("输出不是 PNG: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 7 || b.Dy() != 9 {
		t.Fatalf("应选中最大的 7×9 块，实际 %dx%d", b.Dx(), b.Dy())
	}
}

// ————— 测试辅助 —————

// pngBytes 生成一张纯色 PNG（image/png 标准编码器产物）。
func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 0x80, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

// buildICNS 按真实 icns 布局拼一个最小文件：magic + 总长 + 若干 (type, payload) 块
// （块长含 8 字节块头，与标准一致）。
func buildICNS(t *testing.T, chunks [][2][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString("icns")
	buf.Write([]byte{0, 0, 0, 0}) // 总长占位
	for _, c := range chunks {
		buf.Write(c[0])
		binary.Write(&buf, binary.BigEndian, uint32(8+len(c[1])))
		buf.Write(c[1])
	}
	data := buf.Bytes()
	binary.BigEndian.PutUint32(data[4:8], uint32(len(data)))
	return data
}

// XML Info.plist：CFBundleIconFile / CFBundleExecutable 都能取到；
// 嵌套 dict / 其他键不干扰。
func TestParseInfoPlistXML(t *testing.T) {
	const doc = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleExecutable</key>
	<string>qing-helper</string>
	<key>CFBundleIconFile</key>
	<string>AppIcon</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>LSMinimumSystemVersion</key>
	<string>11.0</string>
</dict>
</plist>
`
	icon, exec := parseInfoPlist([]byte(doc))
	if icon != "AppIcon" || exec != "qing-helper" {
		t.Fatalf("icon=%q exec=%q，期望 AppIcon/qing-helper", icon, exec)
	}

	// 只有一部分键也能解析；嵌套 dict 值要被正确跳过。
	const partial = `<?xml version="1.0"?><plist version="1.0"><dict>
<key>CFBundleIconFile</key><string>OnlyIcon</string>
<key>Nested</key><dict><key>CFBundleIconFile</key><string>ShouldNotLeak</string></dict>
</dict></plist>`
	icon, exec = parseInfoPlist([]byte(partial))
	if icon != "OnlyIcon" || exec != "" {
		t.Fatalf("partial: icon=%q exec=%q", icon, exec)
	}

	// 完全没有相关键 → 空串。
	const other = `<?xml version="1.0"?><plist version="1.0"><dict><key>Other</key><string>x</string></dict></plist>`
	if icon, exec = parseInfoPlist([]byte(other)); icon != "" || exec != "" {
		t.Fatalf("无关 plist 应返回空，icon=%q exec=%q", icon, exec)
	}

	// 非 plist 内容 → 空串（不 panic）。
	if icon, _ = parseInfoPlist([]byte("这不是一个 plist")); icon != "" {
		t.Fatalf("垃圾输入应返回空 icon，实际 %q", icon)
	}
}

// 二进制 Info.plist（Xcode/GarageBand 等大厂 App 是 bplist00）：最小手工拼一个
// 顶层 dict {CFBundleIconFile: AppIcon, CFBundleExecutable: FooBar}，
// 逐字节构造独立于实现的解析器真值。
func TestParseInfoPlistBinary(t *testing.T) {
	data := buildBplist00(t,
		[2]string{"CFBundleIconFile", "AppIcon"},
		[2]string{"CFBundleExecutable", "FooBar"},
	)
	icon, exec := parseInfoPlist(data)
	if icon != "AppIcon" || exec != "FooBar" {
		t.Fatalf("icon=%q exec=%q，期望 AppIcon/FooBar", icon, exec)
	}
}

// buildBplist00 手工拼最小二进制 plist：对象表 = 顶层 dict + N 个 key + N 个 value。
// 布局与 CFBinaryPlist 一致：dict 的 keyref 块在前、valref 块在后；dict 占对象 0，
// 字符串从对象 1 起。格式：8 字节 magic + 对象区 + 偏移表 + 32 字节 trailer。
func buildBplist00(t *testing.T, kv ...[2]string) []byte {
	t.Helper()
	var strs [][]byte
	for _, pair := range kv {
		strs = append(strs, asciiObj(pair[0]), asciiObj(pair[1]))
	}
	dict := []byte{byte(0xD0 + len(kv))}
	for i := range kv {
		dict = append(dict, byte(1+2*i)) // key ref（keys 块）
	}
	for i := range kv {
		dict = append(dict, byte(2+2*i)) // value ref（values 块）
	}
	objs := append([][]byte{dict}, strs...)

	var body bytes.Buffer
	body.WriteString("bplist00")
	offsets := make([]uint32, len(objs))
	for i, o := range objs {
		offsets[i] = uint32(body.Len())
		body.Write(o)
	}
	tableStart := body.Len()
	for _, off := range offsets {
		body.WriteByte(byte(off))
	}
	// trailer 布局与 CFBinaryPlistTrailer 一致（32 字节）。
	trailer := make([]byte, 32)
	trailer[6] = 1                                                 // offsetIntSize
	trailer[7] = 1                                                 // objectRefSize
	binary.BigEndian.PutUint64(trailer[8:16], uint64(len(objs)))   // 对象数
	binary.BigEndian.PutUint64(trailer[16:24], 0)                  // 顶层对象 = dict
	binary.BigEndian.PutUint64(trailer[24:32], uint64(tableStart)) // 偏移表起点
	body.Write(trailer)
	return body.Bytes()
}

// asciiObj 编码一个 ASCII 字符串对象：长度 ≤ 14 直接 0x5+长度；≥ 15 按真实格式
// 走 0x5F + 1 字节整数对象（0x10 + 长度值）。
func asciiObj(s string) []byte {
	if len(s) < 15 {
		return append([]byte{byte(0x50 + len(s))}, s...)
	}
	if len(s) > 255 {
		panic("test helper 仅支持 255 字节内的字符串")
	}
	return append([]byte{0x5F, 0x10, byte(len(s))}, s...)
}

// ————— AppIconByName 端到端（登记 → bundle 发现 → plist → icns → PNG 缓存） —————

func fakeBundle(t *testing.T, withPlist bool) string {
	t.Helper()
	root := t.TempDir()
	bundle := filepath.Join(root, "Fake.app")
	mk := func(rel string) string {
		p := filepath.Join(bundle, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		return p
	}
	exe := mk("Contents/MacOS/Fake")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("写 exe: %v", err)
	}
	if withPlist {
		plist := `<?xml version="1.0"?><plist version="1.0"><dict>
<key>CFBundleIconFile</key><string>AppIcon</string>
<key>CFBundleExecutable</key><string>Fake</string>
</dict></plist>`
		if err := os.WriteFile(mk("Contents/Info.plist"), []byte(plist), 0o644); err != nil {
			t.Fatalf("写 Info.plist: %v", err)
		}
	}
	if err := os.WriteFile(mk("Contents/Resources/AppIcon.icns"), loadFixtureICNS(t), 0o644); err != nil {
		t.Fatalf("写 icns: %v", err)
	}
	return exe
}

func TestAppIconByName_RegisteredBundle(t *testing.T) {
	exe := fakeBundle(t, true)
	RegisterApp("Fake", exe)
	defer func() { RegisterApp("Fake", "") }() // no-op：RegisterApp 忽略空路径

	icon := AppIconByName("Fake")
	if len(icon) == 0 {
		t.Fatal("登记了合法 bundle 却取不到图标")
	}
	if !bytes.HasPrefix(icon, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("图标不是 PNG: % x", icon[:4])
	}
	if img, err := png.Decode(bytes.NewReader(icon)); err != nil || img.Bounds().Dx() < 256 {
		t.Fatalf("图标应可解码且 ≥256 宽: %v", err)
	}
	// 第二次走缓存，字节一致。
	again := AppIconByName("Fake")
	if !bytes.Equal(icon, again) {
		t.Fatal("二次取值应命中缓存且字节一致")
	}
}

func TestAppIconByName_Degradations(t *testing.T) {
	t.Run("空名与未登记名", func(t *testing.T) {
		if got := AppIconByName(""); got != nil {
			t.Fatalf("空名期望 nil，实际 %d 字节", len(got))
		}
		if got := AppIconByName("  "); got != nil {
			t.Fatalf("空白名期望 nil，实际 %d 字节", len(got))
		}
		if got := AppIconByName("绝对不存在的进程-3f8a2c"); got != nil {
			t.Fatalf("未登记名期望 nil，实际 %d 字节", len(got))
		}
	})

	t.Run("bundle 缺 Info.plist", func(t *testing.T) {
		exe := fakeBundle(t, false)
		RegisterApp("NoPlist", exe)
		if got := AppIconByName("NoPlist"); got != nil {
			t.Fatalf("缺 Info.plist 期望 nil（前端降级首字母），实际 %d 字节", len(got))
		}
		// 失败被记住：第二次直接走负缓存，仍为 nil。
		if got := AppIconByName("NoPlist"); got != nil {
			t.Fatal("失败后应进负缓存不再重试")
		}
	})

	t.Run("可执行文件不在 .app 内", func(t *testing.T) {
		dir := t.TempDir()
		exe := filepath.Join(dir, "plain-tool")
		if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		RegisterApp("plain-tool", exe)
		if got := AppIconByName("plain-tool"); got != nil {
			t.Fatalf("非 .app 路径期望 nil，实际 %d 字节", len(got))
		}
	})

	t.Run("坏 icns 内容", func(t *testing.T) {
		root := t.TempDir()
		bundle := filepath.Join(root, "Bad.app")
		exe := filepath.Join(bundle, "Contents", "MacOS", "Bad")
		resDir := filepath.Join(bundle, "Contents", "Resources")
		if err := os.MkdirAll(filepath.Dir(exe), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(resDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"),
			[]byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIconFile</key><string>AppIcon</string></dict></plist>`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bundle, "Contents", "Resources", "AppIcon.icns"), []byte("garbage"), 0o644); err != nil {
			t.Fatal(err)
		}
		RegisterApp("Bad", exe)
		if got := AppIconByName("Bad"); got != nil {
			t.Fatalf("坏 icns 期望 nil，实际 %d 字节", len(got))
		}
	})
}

// realAppsForPlistTest 抽样本机常见 App 的 Info.plist：Safari（XML）+ Xcode（二进制）
// 两代格式都在野，解析器对真实磁盘数据必须成立。没装的 App 由调用方跳过。
func realAppsForPlistTest() []struct{ plist string } {
	home, _ := os.UserHomeDir()
	plists := []string{
		"/System/Library/CoreServices/Finder.app/Contents/Info.plist",
		"/Applications/Safari.app/Contents/Info.plist",
		"/Applications/Xcode.app/Contents/Info.plist",
		filepath.Join(home, "Applications", "Safari.app", "Contents", "Info.plist"),
	}
	out := make([]struct{ plist string }, 0, len(plists))
	seen := map[string]bool{}
	for _, p := range plists {
		if !seen[p] {
			seen[p] = true
			out = append(out, struct{ plist string }{p})
		}
	}
	return out
}

// plist 解析器对真实磁盘上的系统 App 也要成立（二进制/XML 两种格式都在野）。
func TestParseInfoPlist_RealApps(t *testing.T) {
	for _, app := range realAppsForPlistTest() {
		data, err := os.ReadFile(app.plist)
		if err != nil {
			continue // 该机器上没装，跳过
		}
		icon, exec := parseInfoPlist(data)
		if strings.TrimSpace(icon) == "" && strings.TrimSpace(exec) == "" {
			t.Errorf("%s: plist 解析结果全空", app.plist)
		}
	}
}
