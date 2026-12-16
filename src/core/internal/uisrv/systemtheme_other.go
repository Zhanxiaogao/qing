//go:build !windows && !darwin

package uisrv

// SystemPrefersLight 在非 Windows 平台上没有系统外观可读，一律按深色处理。
func SystemPrefersLight() bool { return false }

// InvalidateSystemTheme 在非 Windows 平台上无缓存可丢，空实现。
func InvalidateSystemTheme() {}

// ResolveThemeMode 把「用户选择的模式」（dark|light|system|空）解析成实际生效的明暗值。
func ResolveThemeMode(mode string) string {
	if mode == "light" {
		return "light"
	}
	return "dark"
}
