//go:build !windows

package tun

import (
	"errors"
	"syscall"
)

func IsAdmin() bool { return false }

func DiscoverDefaultOutbound() (string, uint32, string, error) {
	return "", 0, "", errors.New("Windows Wintun TUN 仅在 Windows 平台可用")
}

func MakeOutboundControl(uint32) func(network, address string, c syscall.RawConn) error { return nil }

type WintunDevice struct{}

func OpenWintunDevice(string) (*WintunDevice, error) {
	return nil, errors.New("Windows Wintun TUN 仅在 Windows 平台可用")
}

func (d *WintunDevice) Read([]byte) (int, error)  { return 0, errors.New("unsupported") }
func (d *WintunDevice) Write([]byte) (int, error) { return 0, errors.New("unsupported") }
func (d *WintunDevice) Close() error              { return nil }

func ConfigureInterfaceAndRoutes(string, Config, uint32) error { return errors.New("unsupported") }
func RestoreRoutes(string, string, []string) error             { return nil }
func RecoverStaleRoutes(string) (bool, error)                  { return false, nil }
