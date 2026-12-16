//go:build windows

package sysproc

import (
	"bytes"
	"net"
	"os"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// 真实系统 exe 兜底选择；找不到由调用方决定 skip 还是 fail。
func wbRealExe(t *testing.T) string {
	t.Helper()
	for _, p := range []string{
		`C:\Windows\System32\notepad.exe`,
		`C:\Windows\explorer.exe`,
		`C:\Windows\System32\cmd.exe`,
		`C:\Windows\System32\mspaint.exe`,
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Skip("系统里找不到可用于抽取图标的 exe")
	return ""
}

// ---- 端口 → 进程 ----

// InfoByLocalPort / NameByLocalPort：越界守卫 + 自建监听端口命中自己。
func TestWBInfoByLocalPort(t *testing.T) {
	// 边界 / 错误：非法端口一律返回空，且不得 panic
	for _, port := range []int{-1, 0, 65536, 1 << 20} {
		if n, p := InfoByLocalPort(port); n != "" || p != "" {
			t.Fatalf("InfoByLocalPort(%d) 期望空，实际 (%q,%q)", port, n, p)
		}
		if got := NameByLocalPort(port); got != "" {
			t.Fatalf("NameByLocalPort(%d) 期望空，实际 %q", port, got)
		}
	}

	// 真实命中：自己开一个纯本地监听端口，反查到的必须是本测试进程
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("开启本地监听失败: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	name, exePath := InfoByLocalPort(port)
	if name == "" || exePath == "" {
		t.Fatalf("监听端口 %d 应能反查到本进程，实际 (%q,%q)", port, name, exePath)
	}
	if !strings.EqualFold(baseName(exePath), name) {
		t.Fatalf("name 与 exePath 末段不一致: name=%q baseName=%q", name, baseName(exePath))
	}
	if !strings.Contains(strings.ToLower(exePath), ".test.") {
		t.Fatalf("命中的应是测试进程 exe，实际 %q", exePath)
	}
	if got := NameByLocalPort(port); got != name {
		t.Fatalf("NameByLocalPort(%d)=%q，与 InfoByLocalPort 不一致 (%q)", port, got, name)
	}

	// 关掉监听后该端口不再有主（只读查询，不涉及任何进程操作）。
	// T13 起 InfoByLocalPort 读 2s 整表快照 ⇒ 刚释放的端口在快照过期前仍可能命中，
	// 这是缓存语义的一部分（会话的查询发生在连接存活期间，stale 只会落在已关闭的端口上，
	// 而临时端口不会在 2s 内被复用）—— 断言仍然成立，只是要等快照过期。
	_ = ln.Close()
	time.Sleep(tcpSnapshotTTL + 200*time.Millisecond)
	if n, p := InfoByLocalPort(port); n != "" || p != "" {
		t.Fatalf("端口 %d 已释放且快照过期，期望查不到，实际 (%q,%q)", port, n, p)
	}
}

// processPath：非法 pid 返回空；查自己进程能拿到映像路径。
func TestWBProcessPath(t *testing.T) {
	for _, pid := range []uint32{0, ^uint32(0)} {
		if got := processPath(pid); got != "" {
			t.Fatalf("processPath(%d) 期望空，实际 %q", pid, got)
		}
	}
	got := processPath(uint32(os.Getpid()))
	if got == "" {
		t.Fatal("processPath(自己) 不应为空")
	}
	if !strings.HasSuffix(strings.ToLower(got), ".exe") {
		t.Fatalf("自己进程映像路径异常: %q", got)
	}
}

// baseName：含/不含分隔符、尾分隔符、空串。
func TestWBBaseName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{`C:\a\b\c.exe`, "c.exe"},
		{`C:\a/b\c.exe`, "c.exe"},
		{"a/b/c", "c"},
		{"c.exe", "c.exe"},
		{`C:\dir\`, ""},
		{`C:\`, ""},
		{`\`, ""},
	}
	for _, c := range cases {
		if got := baseName(c.in); got != c.want {
			t.Fatalf("baseName(%q)=%q，期望 %q", c.in, got, c.want)
		}
	}
}

// ---- 进程名 → 图标 ----

// AppIconByName：未登记、空名、失败进入 iconTried 后不再重试、成功命中缓存。
func TestWBAppIconByName(t *testing.T) {
	if got := AppIconByName(""); got != nil {
		t.Fatalf("空名期望 nil，实际 %d 字节", len(got))
	}
	if got := AppIconByName("  "); got != nil {
		t.Fatalf("空白名期望 nil，实际 %d 字节", len(got))
	}
	if got := AppIconByName("绝对未登记-9f3a2b.exe"); got != nil {
		t.Fatalf("未登记名期望 nil，实际 %d 字节", len(got))
	}

	// 登记一个不存在的路径 → 抽取失败 → 进 iconTried；第二次直接走缓存判定仍为 nil
	RegisterApp("badproc-9f3a2b.exe", `C:\绝对不存在\no-such-9f3a.exe`)
	if got := AppIconByName("badproc-9f3a2b.exe"); got != nil {
		t.Fatalf("坏路径首次期望 nil，实际 %d 字节", len(got))
	}
	appMu.RLock()
	tried := iconTried["badproc-9f3a2b.exe"]
	appMu.RUnlock()
	if !tried {
		t.Fatal("抽取失败后应登记 iconTried")
	}
	if got := AppIconByName("badproc-9f3a2b.exe"); got != nil {
		t.Fatalf("坏路径二次期望 nil，实际 %d 字节", len(got))
	}

	// 空参数登记为 no-op（不得清掉已存在映射）
	exe := wbRealExe(t)
	const name = "自验白盒进程-9f3a2b.exe"
	RegisterApp(name, exe)
	RegisterApp("", exe)
	RegisterApp(name, "   ")
	first := AppIconByName(name)
	if len(first) == 0 {
		t.Fatalf("登记 %s 后取不到图标", exe)
	}
	if second := AppIconByName(name); !bytes.Equal(first, second) {
		t.Fatal("二次取值不一致（缓存未命中）")
	}
}

// IconPNG / iconHandle：路径非法与句柄非法时的错误分支。
func TestWBIconErrors(t *testing.T) {
	if data, err := IconPNG(`C:\绝对不存在\no-such-9f3a.exe`); err == nil || data != nil {
		t.Fatalf("不存在文件期望报错且 nil，实际 data=%d err=%v", len(data), err)
	}
	if _, err := iconHandle(`C:\绝对不存在\no-such-9f3a.exe`); err == nil {
		t.Fatal("iconHandle 对不存在文件应报错")
	}
	// 含 NUL 的路径：UTF16PtrFromString 必须报错
	if _, err := iconHandle("bad\x00path.exe"); err == nil {
		t.Fatal("iconHandle 对含 NUL 路径应报错")
	}
	// 非法图标句柄 → GetIconInfo 失败
	if data, err := hiconToPNG(0); err == nil || data != nil {
		t.Fatalf("hiconToPNG(0) 期望报错且 nil，实际 data=%d err=%v", len(data), err)
	}
}

// hasAlpha：空、全零、含非零 alpha 三种取向。
func TestWBHasAlpha(t *testing.T) {
	cases := []struct {
		name   string
		pixels []byte
		want   bool
	}{
		{"empty", []byte{}, false},
		{"all-zero-alpha", []byte{1, 2, 3, 0, 4, 5, 6, 0}, false},
		{"one-opaque", []byte{0, 0, 0, 1}, true},
		{"last-opaque", []byte{0, 0, 0, 0, 9, 9, 9, 255}, true},
	}
	for _, c := range cases {
		if got := hasAlpha(c.pixels); got != c.want {
			t.Fatalf("hasAlpha(%s)=%v，期望 %v", c.name, got, c.want)
		}
	}
}

// applyMaskAlpha：hbmMask==0 整体置为不透明；有真实掩码时走 getDIBits 逐像素解码。
func TestWBApplyMaskAlpha(t *testing.T) {
	// 分支一：无掩码 → 全部 alpha 置 255
	pix := make([]byte, 3*2*4) // 3x2
	applyMaskAlpha(0, 0, pix, 3, 2)
	for i := 3; i < len(pix); i += 4 {
		if pix[i] != 255 {
			t.Fatalf("无掩码时 alpha[%d]=%d，期望 255", i, pix[i])
		}
	}

	// 分支二：用真实图标的掩码走完整 getDIBits 解码路径
	exe := wbRealExe(t)
	hIcon, err := iconHandle(exe)
	if err != nil {
		t.Fatalf("iconHandle(%s) 失败: %v", exe, err)
	}
	defer destroyIcon.Call(hIcon)

	var ii iconInfo
	if r, _, _ := getIconInfo.Call(hIcon, uintptr(unsafe.Pointer(&ii))); r == 0 {
		t.Fatal("GetIconInfo 失败")
	}
	if ii.hbmColor != 0 {
		defer deleteObject.Call(ii.hbmColor)
	}
	if ii.hbmMask == 0 {
		t.Skip("该图标无掩码位图，无法覆盖 getDIBits 掩码分支")
	}
	defer deleteObject.Call(ii.hbmMask)

	var bm gdiBitmap
	if r, _, _ := getObjectW.Call(ii.hbmMask, unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		t.Fatal("GetObject(掩码位图) 失败")
	}
	w, h := int(bm.bmWidth), int(bm.bmHeight)
	if w <= 0 || h <= 0 {
		t.Fatalf("掩码尺寸异常 %dx%d", w, h)
	}
	hdc, _, _ := getDC.Call(0)
	if hdc == 0 {
		t.Fatal("GetDC 失败")
	}
	defer releaseDC.Call(0, hdc)

	pix2 := make([]byte, w*h*4)
	applyMaskAlpha(hdc, ii.hbmMask, pix2, w, h)
	for i := 3; i < len(pix2); i += 4 {
		if a := pix2[i]; a != 0 && a != 255 {
			t.Fatalf("掩码解码后 alpha[%d]=%d，应为 0 或 255", i, a)
		}
	}
}

// AppPath：工作台「复制目录」需要「已登记的进程名 → exe 绝对路径」。
// 口径：大小写不敏感、名字两端空白忽略；未登记/空名一律空串（前端据此隐藏该项）。
func TestAppPathRegistered(t *testing.T) {
	RegisterApp("QingWhiteboxTest.exe", `D:\some dir\QingWhiteboxTest.exe`)
	cases := []struct{ in, want string }{
		{"QingWhiteboxTest.exe", `D:\some dir\QingWhiteboxTest.exe`},
		{"qingwhiteboxtest.EXE", `D:\some dir\QingWhiteboxTest.exe`},
		{"  QingWhiteboxTest.exe  ", `D:\some dir\QingWhiteboxTest.exe`},
		{"", ""},
		{"not-registered.exe", ""},
	}
	for _, c := range cases {
		if got := AppPath(c.in); got != c.want {
			t.Fatalf("AppPath(%q)=%q，期望 %q", c.in, got, c.want)
		}
	}
}
