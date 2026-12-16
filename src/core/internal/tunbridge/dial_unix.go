//go:build android || linux

package tunbridge

import (
	"net"
	"strings"
	"syscall"
	"time"
)

const defaultOutboundKeepAlive = 15 * time.Second

// isLanTargetAddress 判断拨号目标是否位于局域网/私网地址段（含 RFC1918、CGNAT、链路本地与 ULA）。
func isLanTargetAddress(address string) bool {
	host := strings.TrimSpace(address)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 100.64.0.0/10（CGNAT / 企业内网组网常见网段）
		return ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127
	}
	return false
}

// NewProtectedDialer 构造带短间隔 KeepAlive 与防回环 socket 保护的拨号器。
// 当 preferLan 为 true 或目标为局域网私网 IP 时，优先调用 protectLanFD（绑定物理 Wi-Fi/有线网卡并 protect），
// 确保手机双网（Wi-Fi + 蜂窝）并发下访问桌面端不会误走蜂窝链路。
func NewProtectedDialer(
	timeout time.Duration,
	protectFD func(fd int) bool,
	protectLanFD func(fd int) bool,
	preferLan bool,
) *net.Dialer {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	d := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: defaultOutboundKeepAlive,
	}
	if protectFD == nil && protectLanFD == nil {
		return d
	}
	d.Control = func(network, address string, c syscall.RawConn) error {
		useLan := protectLanFD != nil && (preferLan || isLanTargetAddress(address))
		_ = c.Control(func(fd uintptr) {
			if useLan {
				if protectLanFD(int(fd)) {
					return
				}
			}
			if protectFD != nil {
				protectFD(int(fd))
			} else if protectLanFD != nil {
				protectLanFD(int(fd))
			}
		})
		return nil
	}
	return d
}

func newProtectedDialer(timeout time.Duration, protectFD func(fd int) bool, protectLanFD func(fd int) bool) *net.Dialer {
	return NewProtectedDialer(timeout, protectFD, protectLanFD, false)
}

func protectRawUDPConn(conn *net.UDPConn, protectLanFD func(fd int) bool) {
	if conn == nil || protectLanFD == nil {
		return
	}
	raw, err := conn.SyscallConn()
	if err != nil {
		return
	}
	_ = raw.Control(func(fd uintptr) {
		protectLanFD(int(fd))
	})
}
