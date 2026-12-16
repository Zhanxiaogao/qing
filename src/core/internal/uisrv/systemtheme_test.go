package uisrv

import "testing"

// ResolveThemeMode 是黑底修复的核心：theme=system 必须跟随 Windows 应用外观，
// 不能像修复前那样一律当 dark（浅色系统上窗口类背景刷 / WebView2 首屏会涂成近黑色）。
func TestResolveThemeMode(t *testing.T) {
	cases := []struct{ mode, want string }{
		{"light", "light"},
		{"dark", "dark"},
		{"", "dark"},        // 缺省：保持历史行为
		{"garbage", "dark"}, // 非法值：保持历史行为
	}
	for _, c := range cases {
		if got := ResolveThemeMode(c.mode); got != c.want {
			t.Errorf("ResolveThemeMode(%q) = %q, want %q", c.mode, got, c.want)
		}
	}
	wantSystem := "dark"
	if SystemPrefersLight() {
		wantSystem = "light"
	}
	if got := ResolveThemeMode("system"); got != wantSystem {
		t.Errorf("ResolveThemeMode(\"system\") = %q, want %q (SystemPrefersLight=%v)",
			got, wantSystem, SystemPrefersLight())
	}
}

// EffectiveThemeOrDefault 在启动态（EffectiveTheme 尚未由前端回写）必须走同一条解析，
// 否则桌面端给子窗口传 dark 标志、窗口底色也会跟着错。
func TestEffectiveThemeOrDefault_ResolvesSystem(t *testing.T) {
	srv := newTestServerWithProxy(t)
	srv.cfgMu.Lock()
	srv.cfg.Theme = "system"
	srv.cfg.EffectiveTheme = ""
	srv.cfgMu.Unlock()

	want := "dark"
	if SystemPrefersLight() {
		want = "light"
	}
	if got := srv.EffectiveThemeOrDefault(); got != want {
		t.Errorf("EffectiveThemeOrDefault() = %q, want %q", got, want)
	}

	// 前端回写过实际值时以它为准（系统主题可能已经被前端换算过）。
	srv.cfgMu.Lock()
	// 只有非 system 模式才采用前端回写的 EffectiveTheme（system 每次都重新解析），
	// 这里显式设 dark 才能验证「显式值优先」这条路。
	srv.cfg.Theme = "dark"
	srv.cfg.EffectiveTheme = "light"
	srv.cfgMu.Unlock()
	if got := srv.EffectiveThemeOrDefault(); got != "light" {
		t.Errorf("EffectiveThemeOrDefault() with explicit effective = %q, want light", got)
	}
}
