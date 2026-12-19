//go:build windows

package sysnet

import (
	"net"
	"syscall"

	"golang.org/x/sys/windows"
)

// Winsock2: #define SO_EXCLUSIVEADDRUSE ((int)(~SO_REUSEADDR)) == ~0x0004 == -5
const soExclusiveAddrUse = -5

func exclusiveListenConfig(v6only bool) net.ListenConfig {
	return net.ListenConfig{
		Control: func(network, _ string, c syscall.RawConn) error {
			var sockErr error
			if err := c.Control(func(fd uintptr) {
				// 强制开启独占地址复用保护，防止与已绑定 127.0.0.1:P / 0.0.0.0:P 的进程静默共存或被劫持。
				if err := windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, soExclusiveAddrUse, 1); err != nil {
					sockErr = err
					return
				}
				if v6only && (network == "tcp6" || network == "udp6") {
					if err := windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IPV6, windows.IPV6_V6ONLY, 1); err != nil {
						sockErr = err
						return
					}
				}
			}); err != nil {
				return err
			}
			return sockErr
		},
	}
}
