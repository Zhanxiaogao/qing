//go:build !windows && !darwin

// Package sysops 在非 Windows、非 macOS 平台上的桩实现。
// 这些功能仅 Windows 需要；其他平台返回"不支持"，保证跨平台可编译。
package sysops

import (
	"qing/core/internal/i18n"
)

type unsupportedOSError struct{}

func (unsupportedOSError) Error() string {
	return i18n.TActive(i18n.KeyCoreSysopsWinOnly)
}

var errUnsupported error = unsupportedOSError{}

// ProxyOptions 与 Windows 版签名保持一致（非 Windows 无实际作用）。
type ProxyOptions struct {
	Server   string
	Socks    bool
	Rule     int
	Loopback bool
}

func InstallCert(string) error   { return errUnsupported }
func UninstallCert(string) error { return errUnsupported }
func CheckCertInstalled(string) CertTrustStatus {
	return CertTrustStatus{Installed: false, Verified: false, Error: errUnsupported.Error()}
}
func ListQingRootCerts(string) ([]InstalledRootCert, error) { return nil, nil }
func DeleteRootCerts([]string) (int, error)                 { return 0, errUnsupported }
func SetSystemProxy(string) error                           { return errUnsupported }
func SetSystemProxyEx(ProxyOptions) error                   { return errUnsupported }
func ClearSystemProxy() error                               { return errUnsupported }
func ResetLocalSystemProxy() error                          { return errUnsupported }
func ResetOwnedSystemProxy(int) error                       { return errUnsupported }

// ResetOwnedSystemProxyFor 与 Windows 版签名一致（非 Windows 无实际作用）。
func ResetOwnedSystemProxyFor(string, int) error { return errUnsupported }

// ResetOwnedWinINETProxyFor / ResetOwnedWinHTTPProxyFor 与 Windows 版签名一致
// 。
func ResetOwnedWinINETProxyFor(string, int) (bool, error) { return false, nil }
func ResetOwnedWinHTTPProxyFor(string, int) error         { return errUnsupported }
func ResetOwnedWinHTTPProxyAsync(string, int)             {}
func SystemProxyPointsTo(string, int) bool                { return false }
func SystemProxyEnabled() bool                            { return false }

// ---- （P1-2 / P2-1 / P2-2）新增，与 Windows 版签名一致 ----

// ProxyServerValue 与 Windows 版的 ProxyOptions 同名方法（非 Windows 无实际作用）。
func (o ProxyOptions) ProxyServerValue() string { return o.Server }

// SystemProxyServer 与 Windows 版签名一致（非 Windows 读不到，返回空串）。
func SystemProxyServer() string { return "" }

// ClearOwnedSystemProxyExact 与 Windows 版签名一致（非 Windows 无实际作用）。
func ClearOwnedSystemProxyExact(string) (bool, error) { return false, nil }
