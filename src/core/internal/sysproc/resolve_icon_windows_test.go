//go:build windows

package sysproc

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func resetProcIconStateForTest(t *testing.T) {
	t.Helper()
	origRun := findProcRunningFunc
	origReg := findProcRegistryFunc
	origEnv := findProcEnvFunc
	origExt := extractIconPNGFunc

	appMu.Lock()
	origPaths := appPaths
	origCache := iconCache
	origTried := iconTried
	origResolve := resolveTried
	appPaths = map[string]string{}
	iconCache = map[string][]byte{}
	iconTried = map[string]bool{}
	resolveTried = map[string]bool{}
	appMu.Unlock()

	t.Cleanup(func() {
		findProcRunningFunc = origRun
		findProcRegistryFunc = origReg
		findProcEnvFunc = origEnv
		extractIconPNGFunc = origExt
		appMu.Lock()
		appPaths = origPaths
		iconCache = origCache
		iconTried = origTried
		resolveTried = origResolve
		appMu.Unlock()
	})
}

func TestIsSafeProcName(t *testing.T) {
	for _, ok := range []string{"chrome.exe", "WeChat.exe", "node", "app-1_2.exe"} {
		if !isSafeProcName(ok) {
			t.Fatalf("isSafeProcName(%q) = false，期望 true", ok)
		}
	}
	for _, bad := range []string{"", ".", "..", "../a.exe", `C:\Windows\notepad.exe`, `a/b.exe`, `a\b.exe`, "a*b.exe", "a?b.exe"} {
		if isSafeProcName(bad) {
			t.Fatalf("isSafeProcName(%q) = true，期望 false", bad)
		}
	}
}

func TestNormalizeRegExePath(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`"C:\Program Files\App\app.exe" --flag`, `C:\Program Files\App\app.exe`},
		{`"C:\App\app.exe"`, `C:\App\app.exe`},
		{`  C:\App\app.exe  `, `C:\App\app.exe`},
		{``, ``},
	}
	for _, tc := range cases {
		if got := normalizeRegExePath(tc.in); got != tc.want {
			t.Fatalf("normalizeRegExePath(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

func TestResolveAppIcon_FallbackOrderAndNegativeCache(t *testing.T) {
	resetProcIconStateForTest(t)

	fakePNG := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 1, 2, 3}
	var order []string
	findProcRunningFunc = func(name string) string {
		order = append(order, "running:"+name)
		return ""
	}
	findProcRegistryFunc = func(name string) string {
		order = append(order, "registry:"+name)
		if strings.EqualFold(name, "regapp.exe") {
			return `C:\Fake\regapp.exe`
		}
		return ""
	}
	findProcEnvFunc = func(name string) string {
		order = append(order, "env:"+name)
		return ""
	}
	extractCalls := 0
	extractIconPNGFunc = func(filePath string) ([]byte, error) {
		extractCalls++
		if filePath == `C:\Fake\regapp.exe` || filePath == `C:\Fake\new.exe` {
			return fakePNG, nil
		}
		return nil, os.ErrNotExist
	}

	// 1) 注册表命中：按 running -> registry 顺序定位并缓存，不继续查 env
	got := ResolveAppIcon("RegApp.exe")
	if !bytes.Equal(got, fakePNG) {
		t.Fatalf("ResolveAppIcon(RegApp.exe) 未返回期望 PNG")
	}
	if len(order) != 2 || order[0] != "running:RegApp.exe" || order[1] != "registry:RegApp.exe" {
		t.Fatalf("探测顺序 = %v，期望 [running registry]", order)
	}
	if AppPath("regapp.exe") != `C:\Fake\regapp.exe` {
		t.Fatalf("命中后应顺带登记 AppPath，实际 = %q", AppPath("regapp.exe"))
	}

	// 2) 再次请求直接命中内存缓存，不再触发 finder 或抽取
	order = nil
	got2 := ResolveAppIcon("regapp.exe")
	if !bytes.Equal(got2, fakePNG) || len(order) != 0 || extractCalls != 1 {
		t.Fatalf("二次查询应命中内存缓存：len(order)=%d extractCalls=%d", len(order), extractCalls)
	}

	// 3) 全部未命中 → 记负缓存，二次不再反复探测
	order = nil
	if got := ResolveAppIcon("missing.exe"); got != nil {
		t.Fatalf("不存在进程应返回 nil")
	}
	if len(order) != 3 {
		t.Fatalf("首次未命中应依次探测 3 层，实际 %v", order)
	}
	order = nil
	if got := ResolveAppIcon("missing.exe"); got != nil {
		t.Fatalf("负缓存命中应返回 nil")
	}
	if len(order) != 0 {
		t.Fatalf("负缓存生效后不应重复探测，实际 %v", order)
	}

	// 4) RegisterApp 首次登记真实路径后，必须清除负缓存
	RegisterApp("missing.exe", `C:\Fake\new.exe`)
	appMu.RLock()
	stillNegative := resolveTried["missing.exe"]
	appMu.RUnlock()
	if stillNegative {
		t.Fatalf("RegisterApp 首次登记后应清除 resolveTried 负缓存")
	}

	// 5) 同一路径重复登记不得清除 iconTried 负缓存（防每条流量导致无图标进程反复重试）
	appMu.Lock()
	iconTried["missing.exe"] = true
	appMu.Unlock()
	RegisterApp("missing.exe", `C:\Fake\new.exe`)
	appMu.RLock()
	keptTried := iconTried["missing.exe"]
	appMu.RUnlock()
	if !keptTried {
		t.Fatalf("相同 exePath 重复 RegisterApp 不应清除 iconTried 负缓存")
	}

	// 6) 路径变化时才清除 iconTried 与旧 iconCache
	RegisterApp("missing.exe", `C:\Fake\v2.exe`)
	appMu.RLock()
	clearedAfterChange := !iconTried["missing.exe"]
	appMu.RUnlock()
	if !clearedAfterChange {
		t.Fatalf("exePath 变化后应清除 iconTried 负缓存")
	}
}

func TestFindRunningProcessPath_CurrentProcess(t *testing.T) {
	exe, err := os.Executable()
	if err != nil || exe == "" {
		t.Skip("无法获取当前可执行文件路径")
	}
	base := filepath.Base(exe)
	got := findRunningProcessPath(base)
	if got == "" {
		t.Fatalf("findRunningProcessPath(%q) 未找到当前正在运行的测试进程", base)
	}
	if !strings.EqualFold(filepath.Base(got), base) {
		t.Fatalf("findRunningProcessPath(%q) 返回不匹配路径：%q", base, got)
	}
}
