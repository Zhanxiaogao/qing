//go:build darwin

package uisrv

import (
	"os/exec"
	"strings"
	"sync"
	"time"
)

// macOS 的浅色/深色由全局偏好 AppleInterfaceStyle 表达：
// - 深色模式：key 存在且值为 "Dark"
// - 浅色模式：key 不存在（defaults read 返回非 0）
//
// 与 Windows 版保持同样的 2s 缓存：前端切换主题/新开窗口时会连续问多次。
const systemThemeTTL = 2 * time.Second

var (
	systemThemeMu   sync.Mutex
	systemThemeAt   time.Time
	systemThemeLite bool
)

// SystemPrefersLight 返回系统当前是否浅色。读取失败按深色处理（与 Windows 一致）。
func SystemPrefersLight() bool {
	systemThemeMu.Lock()
	defer systemThemeMu.Unlock()
	if !systemThemeAt.IsZero() && time.Since(systemThemeAt) < systemThemeTTL {
		return systemThemeLite
	}
	light := false
	out, err := exec.Command("defaults", "read", "-g", "AppleInterfaceStyle").Output()
	if err != nil {
		// key 不存在 = 浅色模式（这是 macOS 的默认行为，不是错误）
		light = true
	} else {
		light = !strings.Contains(strings.ToLower(string(out)), "dark")
	}
	systemThemeAt = time.Now()
	systemThemeLite = light
	return light
}

// InvalidateSystemTheme 清掉缓存（前端收到系统外观变化通知时调用）。
func InvalidateSystemTheme() {
	systemThemeMu.Lock()
	systemThemeAt = time.Time{}
	systemThemeMu.Unlock()
}

// ResolveThemeMode 与 Windows 版逐字同语义：
// light → light；system → 跟随系统；其余（含空串）→ dark。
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
