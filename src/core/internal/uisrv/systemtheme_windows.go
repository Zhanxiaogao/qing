//go:build windows

package uisrv

import (
	"sync"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Windows「应用」外观开关的位置（设置 → 个性化 → 颜色 → 选择默认应用模式）。
const (
	personalizeKey  = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
	appsUseLightVal = "AppsUseLightTheme"
	systemThemeTTL  = 2 * time.Second
)

var (
	systemThemeMu   sync.Mutex
	systemThemeAt   time.Time
	systemThemeLite bool
)

// SystemPrefersLight 报告 Windows 的应用外观是否为浅色。
//
// 为什么需要它：theme=system 时前端按 prefers-color-scheme 渲染（WebView2 会跟随系统），
// 但 Go 侧原先只认 cfg.Theme=="light"，把 system 一律当深色 ⇒ 窗口类背景刷 / WebView2
// 首屏底色都涂成 #16181d，系统是浅色时就「进新窗口先一片黑」（实测根因）。
//
// 读失败（键不存在 / 权限）时按深色处理，与修复前的行为一致，不会引入新的闪白。
// 结果缓存 2s：子窗口逐个创建时会被调用多次，避免每次都开注册表。
func SystemPrefersLight() bool {
	systemThemeMu.Lock()
	defer systemThemeMu.Unlock()
	if !systemThemeAt.IsZero() && time.Since(systemThemeAt) < systemThemeTTL {
		return systemThemeLite
	}
	light := false
	if k, err := registry.OpenKey(registry.CURRENT_USER, personalizeKey, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetIntegerValue(appsUseLightVal); err == nil {
			light = v != 0
		}
		k.Close()
	}
	systemThemeAt = time.Now()
	systemThemeLite = light
	return light
}

// InvalidateSystemTheme 丢弃系统主题缓存。
// 前端/用户改主题时（themeCh 收到消息）调一次：否则 2s 缓存窗口内新开的子窗口
// 可能仍按旧底色涂首帧。下一次 SystemPrefersLight 会重新读注册表。
func InvalidateSystemTheme() {
	systemThemeMu.Lock()
	systemThemeAt = time.Time{}
	systemThemeMu.Unlock()
}

// ResolveThemeMode 把「用户选择的模式」（dark|light|system|空）解析成实际生效的明暗值。
func ResolveThemeMode(mode string) string {
	switch mode {
	case "light":
		return "light"
	case "system":
		if SystemPrefersLight() {
			return "light"
		}
		return "dark"
	}
	return "dark"
}
