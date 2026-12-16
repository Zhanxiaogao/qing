//go:build !android && !linux

package tunbridge

import (
	"net"
	"time"
)

// NewProtectedDialer 在非 Linux/Android 平台返回启用 KeepAlive 的标准拨号器。
func NewProtectedDialer(
	timeout time.Duration,
	_ func(fd int) bool,
	_ func(fd int) bool,
	_ bool,
) *net.Dialer {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 15 * time.Second,
	}
}

func newProtectedDialer(timeout time.Duration, _ func(fd int) bool, _ func(fd int) bool) *net.Dialer {
	return NewProtectedDialer(timeout, nil, nil, false)
}

func protectRawUDPConn(_ *net.UDPConn, _ func(fd int) bool) {}
