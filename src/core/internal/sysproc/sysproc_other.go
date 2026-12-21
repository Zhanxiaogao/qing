//go:build !windows && !darwin

package sysproc

// 非 Windows 平台一律不可用，返回空值让调用方自然退化。

// InfoByLocalPort 在非 Windows 平台不可用。
func InfoByLocalPort(port int) (string, string) { return "", "" }

// NameByLocalPort 在非 Windows 平台不可用。
func NameByLocalPort(port int) string { return "" }

// InfoByLocalPortProto 在非 Windows/macOS 平台不可用。
func InfoByLocalPortProto(proto, port int) (string, string) { return "", "" }

// NameByLocalPortProto 在非 Windows/macOS 平台不可用。
func NameByLocalPortProto(proto, port int) string { return "" }

// RegisterApp 在非 Windows 平台是空操作。
func RegisterApp(name, exePath string) {}

// AppIconByName 在非 Windows 平台取不到图标。
func AppIconByName(string) []byte { return nil }

// ResolveAppIcon 在非 Windows 平台不做按需补查。
func ResolveAppIcon(string) []byte { return nil }

// AppPath 在非 Windows 平台拿不到进程路径。
func AppPath(string) string { return "" }

// RegisteredAppNames 在非 Windows/macOS 平台返回空切片。
func RegisteredAppNames() []string { return nil }
