//go:build !windows

package sysnet

import (
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

func exclusiveListenConfig(v6only bool) net.ListenConfig {
	if !v6only {
		return net.ListenConfig{}
	}
	return net.ListenConfig{
		Control: func(network, _ string, c syscall.RawConn) error {
			if network != "tcp6" && network != "udp6" {
				return nil
			}
			var sockErr error
			if err := c.Control(func(fd uintptr) {
				sockErr = unix.SetsockoptInt(int(fd), unix.IPPROTO_IPV6, unix.IPV6_V6ONLY, 1)
			}); err != nil {
				return err
			}
			return sockErr
		},
	}
}
