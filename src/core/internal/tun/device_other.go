//go:build !windows

package tun

import (
	"errors"
	"net"
	"syscall"

	"qing/core/internal/i18n"
)

// OutboundInfo 描述探测到的物理默认出口网卡与系统 DNS 配置。
type OutboundInfo struct {
	IPv4Name  string
	IPv4Index uint32
	IPv4GW    string
	IPv6Name  string
	IPv6Index uint32
	DNS       []string
}

func IsAdmin() bool { return false }

func DiscoverOutboundDetails() (OutboundInfo, error) {
	return OutboundInfo{}, errors.New(i18n.TActive(i18n.KeyCoreTunWindowsOnly))
}

func DiscoverDefaultOutbound() (string, uint32, string, error) {
	return "", 0, "", errors.New(i18n.TActive(i18n.KeyCoreTunWindowsOnly))
}

func MakeOutboundControl(uint32, uint32) func(network, address string, c syscall.RawConn) error {
	return nil
}

func NewOutboundResolver([]string, func(network, address string, c syscall.RawConn) error) *net.Resolver {
	return nil
}

type WintunDevice struct{}

func OpenWintunDevice(string) (*WintunDevice, error) {
	return nil, errors.New(i18n.TActive(i18n.KeyCoreTunWindowsOnly))
}

func (d *WintunDevice) LUID() uint64              { return 0 }
func (d *WintunDevice) Read([]byte) (int, error)  { return 0, errors.New("unsupported") }
func (d *WintunDevice) Write([]byte) (int, error) { return 0, errors.New("unsupported") }
func (d *WintunDevice) Close() error              { return nil }

func DetectSplitRouteConflict(uint64) string { return "" }
func ConfigureInterfaceAndRoutes(string, uint64, Config, uint32) error {
	return errors.New("unsupported")
}
func RestoreRoutes(string, string, []string) error               { return nil }
func RestoreRoutesByLUID(string, uint64, string, []string) error { return nil }
func HasStaleRoutes(string) bool                                 { return false }
func RecoverStaleRoutes(string) (bool, error)                    { return false, nil }
