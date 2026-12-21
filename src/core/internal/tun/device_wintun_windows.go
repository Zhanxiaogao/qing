//go:build windows

package tun

// Windows Wintun 虚拟网卡驱动加载（含内嵌 SHA-256 校验）、物理默认出口与系统 DNS 采集、
// 双栈 IP_UNICAST_IF / IPV6_UNICAST_IF 防环与纯 Go 出站 DNS 解析器。

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wintun"

	"qing/core/internal/i18n"
)

var (
	modIPHLPAPI      = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetBestRoute = modIPHLPAPI.NewProc("GetBestRoute")

	modWS2_32      = windows.NewLazySystemDLL("ws2_32.dll")
	procSetsockopt = modWS2_32.NewProc("setsockopt")
)

const (
	ipprotoIP     = 0
	ipprotoIPv6   = 41
	ipUnicastIf   = 31       // Windows IP_UNICAST_IF（要求大端网络字节序 htonl(ifaceIndex)）
	ipv6UnicastIf = 31       // Windows IPV6_UNICAST_IF（要求主机字节序 DWORD）
	wintunRingCap = 0x400000 // 4 MiB 环形缓冲区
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

// IsAdmin 检查当前进程是否具备 Windows 管理员（BUILTIN\Administrators）权限。
func IsAdmin() bool {
	var sid *windows.SID
	err := windows.AllocateAndInitializeSid(
		&windows.SECURITY_NT_AUTHORITY,
		2,
		windows.SECURITY_BUILTIN_DOMAIN_RID,
		windows.DOMAIN_ALIAS_RID_ADMINS,
		0, 0, 0, 0, 0, 0,
		&sid,
	)
	if err != nil {
		return false
	}
	defer windows.FreeSid(sid)
	member, err := windows.Token(0).IsMember(sid)
	return err == nil && member
}

// mibIPForwardRow 对应 Windows IP Helper API 的 MIB_IPFORWARDROW（兜底兼容 GetBestRoute）。
type mibIPForwardRow struct {
	ForwardDest      uint32
	ForwardMask      uint32
	ForwardPolicy    uint32
	ForwardNextHop   uint32
	ForwardIfIndex   uint32
	ForwardType      uint32
	ForwardProto     uint32
	ForwardAge       uint32
	ForwardNextHopAS uint32
	ForwardMetric1   uint32
	ForwardMetric2   uint32
	ForwardMetric3   uint32
	ForwardMetric4   uint32
	ForwardMetric5   uint32
}

var virtualAdapterKeywords = []string{
	"wintun", "qingtun", "wireguard", "tap-windows", "openvpn",
	"tailscale", "zerotier", "clash", "sing-box", "mihomo",
	"v2ray", "nekoray", "utun", "loopback",
}

func isVirtualOrTunnelAdapter(ifType uint32, friendlyName, description string) bool {
	if ifType == windows.IF_TYPE_SOFTWARE_LOOPBACK || ifType == windows.IF_TYPE_TUNNEL {
		return true
	}
	low := strings.ToLower(friendlyName + " " + description)
	for _, kw := range virtualAdapterKeywords {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

// DiscoverOutboundDetails 枚举活动物理网卡，返回最佳 IPv4/IPv6 出口索引、名称与系统 DNS 服务器列表，
// 自动排除回环、QingTUN 与常见第三方 TUN/VPN 虚拟网卡，防止套娃回环。
func DiscoverOutboundDetails() (OutboundInfo, error) {
	var info OutboundInfo
	flags := uint32(windows.GAA_FLAG_INCLUDE_PREFIX | windows.GAA_FLAG_INCLUDE_GATEWAYS)
	size := uint32(16 * 1024)
	var buf []byte
	for i := 0; i < 4; i++ {
		buf = make([]byte, size)
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])), &size)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			return discoverOutboundFallback()
		}
	}
	if len(buf) == 0 {
		return discoverOutboundFallback()
	}

	type cand4 struct {
		idx    uint32
		name   string
		gw     string
		metric uint32
		phys   bool
		hasGW  bool
	}
	type cand6 struct {
		idx    uint32
		name   string
		metric uint32
		phys   bool
		hasGW  bool
	}
	var c4s []cand4
	var c6s []cand6
	dnsSeen := map[string]bool{}

	for aa := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])); aa != nil; aa = aa.Next {
		if aa.OperStatus != windows.IfOperStatusUp {
			continue
		}
		fname := windows.UTF16PtrToString(aa.FriendlyName)
		desc := windows.UTF16PtrToString(aa.Description)
		if isVirtualOrTunnelAdapter(aa.IfType, fname, desc) {
			continue
		}
		isPhys := aa.IfType == windows.IF_TYPE_ETHERNET_CSMACD || aa.IfType == windows.IF_TYPE_IEEE80211
		var gw4 string
		hasGW4 := false
		hasGW6 := false
		for gw := aa.FirstGatewayAddress; gw != nil; gw = gw.Next {
			ip := sockaddrToIP(gw.Address.Sockaddr)
			if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
				continue
			}
			if ip4 := ip.To4(); ip4 != nil {
				hasGW4 = true
				if gw4 == "" {
					gw4 = ip4.String()
				}
			} else {
				hasGW6 = true
			}
		}

		if aa.IfIndex != 0 && (hasGW4 || isPhys) {
			c4s = append(c4s, cand4{
				idx:    aa.IfIndex,
				name:   fname,
				gw:     gw4,
				metric: aa.Ipv4Metric,
				phys:   isPhys,
				hasGW:  hasGW4,
			})
		}
		if aa.Ipv6IfIndex != 0 && (hasGW6 || isPhys) {
			c6s = append(c6s, cand6{
				idx:    aa.Ipv6IfIndex,
				name:   fname,
				metric: aa.Ipv6Metric,
				phys:   isPhys,
				hasGW:  hasGW6,
			})
		}

		// 仅采集带默认网关的活动物理网卡的系统 DNS，避免无效虚拟网卡 DNS 污染
		if hasGW4 || hasGW6 {
			for dns := aa.FirstDnsServerAddress; dns != nil; dns = dns.Next {
				ip := sockaddrToIP(dns.Address.Sockaddr)
				if ip == nil || ip.IsLoopback() || ip.IsUnspecified() || isReservedTUNGatewayIP(ip) {
					continue
				}
				// 跳过 Windows 未配置 IPv6 DNS 时的 FEC0:: 站点本地默认占位地址
				if ip.To4() == nil && strings.HasPrefix(strings.ToLower(ip.String()), "fec0:") {
					continue
				}
				ep := net.JoinHostPort(ip.String(), "53")
				if !dnsSeen[ep] {
					dnsSeen[ep] = true
					info.DNS = append(info.DNS, ep)
				}
			}
		}
	}

	sort.Slice(c4s, func(i, j int) bool {
		if c4s[i].hasGW != c4s[j].hasGW {
			return c4s[i].hasGW
		}
		if c4s[i].phys != c4s[j].phys {
			return c4s[i].phys
		}
		return c4s[i].metric < c4s[j].metric
	})
	if len(c4s) > 0 {
		info.IPv4Index = c4s[0].idx
		info.IPv4Name = c4s[0].name
		info.IPv4GW = c4s[0].gw
	}

	sort.Slice(c6s, func(i, j int) bool {
		if c6s[i].hasGW != c6s[j].hasGW {
			return c6s[i].hasGW
		}
		if c6s[i].phys != c6s[j].phys {
			return c6s[i].phys
		}
		return c6s[i].metric < c6s[j].metric
	})
	if len(c6s) > 0 {
		info.IPv6Index = c6s[0].idx
		info.IPv6Name = c6s[0].name
	}

	if info.IPv4Index == 0 {
		fb, err := discoverOutboundFallback()
		if err != nil {
			return info, err
		}
		info.IPv4Index = fb.IPv4Index
		info.IPv4Name = fb.IPv4Name
		info.IPv4GW = fb.IPv4GW
		if info.IPv6Index == 0 {
			info.IPv6Index = fb.IPv4Index
			info.IPv6Name = fb.IPv4Name
		}
	}
	return info, nil
}

func isReservedTUNGatewayIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 10.215.0.0/24 (Android) or 198.18.0.0/16 (Windows TUN)
		return (ip4[0] == 10 && ip4[1] == 215 && ip4[2] == 0) ||
			(ip4[0] == 198 && ip4[1] == 18)
	}
	ip16 := ip.To16()
	return ip16 != nil && ip16[0] == 0xfd && ip16[1] == 0x18 &&
		ip16[2] == 0x71 && ip16[3] == 0x69 && ip16[4] == 0x6e && ip16[5] == 0x67
}

func sockaddrToIP(sa *syscall.RawSockaddrAny) net.IP {
	if sa == nil {
		return nil
	}
	switch sa.Addr.Family {
	case syscall.AF_INET:
		raw := (*syscall.RawSockaddrInet4)(unsafe.Pointer(sa))
		return net.IPv4(raw.Addr[0], raw.Addr[1], raw.Addr[2], raw.Addr[3])
	case syscall.AF_INET6:
		raw := (*syscall.RawSockaddrInet6)(unsafe.Pointer(sa))
		ip := make(net.IP, net.IPv6len)
		copy(ip, raw.Addr[:])
		return ip
	default:
		return nil
	}
}

func discoverOutboundFallback() (OutboundInfo, error) {
	dst := uint32(0x01010101)
	var row mibIPForwardRow
	r1, _, _ := procGetBestRoute.Call(uintptr(dst), 0, uintptr(unsafe.Pointer(&row)))
	if r1 != 0 {
		return OutboundInfo{}, fmt.Errorf("GetBestRoute 失败: code=%d", r1)
	}
	var gwIP [4]byte
	binary.LittleEndian.PutUint32(gwIP[:], row.ForwardNextHop)
	name := ""
	if iface, ierr := net.InterfaceByIndex(int(row.ForwardIfIndex)); ierr == nil && iface != nil {
		name = iface.Name
	}
	return OutboundInfo{
		IPv4Name:  name,
		IPv4Index: row.ForwardIfIndex,
		IPv4GW:    net.IP(gwIP[:]).String(),
		IPv6Index: row.ForwardIfIndex,
		IPv6Name:  name,
	}, nil
}

// DiscoverDefaultOutbound 查找访问公网的真实物理默认出口网卡索引与名称（保留兼容签名）。
func DiscoverDefaultOutbound() (ifaceName string, ifaceIndex uint32, gateway string, err error) {
	info, err := DiscoverOutboundDetails()
	if err != nil {
		return "", 0, "", err
	}
	return info.IPv4Name, info.IPv4Index, info.IPv4GW, nil
}

// MakeOutboundControl 构造 net.Dialer.Control / net.ListenConfig.Control 钩子，
// 通过 IP_UNICAST_IF（大端序）与 IPV6_UNICAST_IF（主机序）将所有出站 IPv4/IPv6 socket 强制绑定到真实物理出口网卡，彻底防止 TUN 回环。
func MakeOutboundControl(v4Idx, v6Idx uint32) func(network, address string, c syscall.RawConn) error {
	if v4Idx == 0 && v6Idx == 0 {
		return nil
	}
	if v6Idx == 0 {
		v6Idx = v4Idx
	}
	// Windows IP_UNICAST_IF 要求大端网络字节序，IPV6_UNICAST_IF 要求主机字节序。
	var bigEndianV4 [4]byte
	binary.BigEndian.PutUint32(bigEndianV4[:], v4Idx)
	hostEndianV6 := v6Idx

	return func(network, address string, c syscall.RawConn) error {
		if host, _, err := net.SplitHostPort(address); err == nil {
			if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil && ip.IsLoopback() {
				return nil
			}
		}
		isV6 := strings.HasSuffix(network, "6")
		if !isV6 {
			if host, _, err := net.SplitHostPort(address); err == nil {
				if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil && ip.To4() == nil {
					isV6 = true
				}
			}
		}
		var sockErr error
		ctlErr := c.Control(func(fd uintptr) {
			if isV6 {
				if hostEndianV6 == 0 {
					return
				}
				r1, _, errno := procSetsockopt.Call(
					fd,
					uintptr(ipprotoIPv6),
					uintptr(ipv6UnicastIf),
					uintptr(unsafe.Pointer(&hostEndianV6)),
					uintptr(unsafe.Sizeof(hostEndianV6)),
				)
				if r1 != 0 {
					sockErr = errno
				}
				return
			}
			if v4Idx == 0 {
				return
			}
			r1, _, errno := procSetsockopt.Call(
				fd,
				uintptr(ipprotoIP),
				uintptr(ipUnicastIf),
				uintptr(unsafe.Pointer(&bigEndianV4[0])),
				uintptr(len(bigEndianV4)),
			)
			if r1 != 0 {
				sockErr = errno
			}
		})
		if ctlErr != nil {
			return ctlErr
		}
		return sockErr
	}
}

// NewOutboundResolver 构造强制经由物理出口网卡发起 UDP/TCP DNS 查询的纯 Go 解析器，
// 防止 Go 在 Windows 上回退到系统 GetAddrInfoW 导致 qing 自身请求回流进 TUN。
func NewOutboundResolver(dnsServers []string, ctl func(network, address string, c syscall.RawConn) error) *net.Resolver {
	var targets []string
	seen := map[string]bool{}
	add := func(raw string) {
		s := strings.TrimSpace(raw)
		if s == "" {
			return
		}
		if _, _, err := net.SplitHostPort(s); err != nil {
			s = net.JoinHostPort(strings.Trim(s, "[]"), "53")
		}
		if !seen[s] {
			seen[s] = true
			targets = append(targets, s)
		}
	}
	for _, s := range dnsServers {
		add(s)
	}
	add("223.5.5.5:53")
	add("119.29.29.29:53")

	var rr atomic.Uint32
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			idx := int(rr.Add(1)-1) % len(targets)
			target := targets[idx]
			d := &net.Dialer{
				Timeout: 2500 * time.Millisecond,
				Control: ctl,
			}
			return d.DialContext(ctx, network, target)
		},
	}
}

// WintunDevice 封装一个运行中的 Windows Wintun 虚拟网卡会话，实现 io.ReadWriteCloser。
type WintunDevice struct {
	adapter *wintun.Adapter
	session wintun.Session
	luid    uint64
	readEvt windows.Handle
	closed  atomic.Bool
	closeMu sync.Mutex
}

// OpenWintunDevice 校验并释放内嵌 wintun.dll，加载驱动并创建名为 name 的虚拟网卡会话。
func OpenWintunDevice(name string) (*WintunDevice, error) {
	if !IsAdmin() {
		return nil, errors.New(i18n.TActive(i18n.KeyCoreTunAdminRequired))
	}
	dllPath, ok, err := EnsureWintunDLL()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreTunWintunMissing), err)
	}
	if !ok {
		return nil, errors.New(i18n.TActive(i18n.KeyCoreTunWintunMissing))
	}
	// 把已校验 DLL 所在目录加入 DLL 搜索路径，确保 golang.zx2c4.com/wintun 精准加载它
	_ = windows.SetDllDirectory(filepath.Dir(dllPath))

	adapter, err := wintun.CreateAdapter(name, "QingTUN", nil)
	if err != nil {
		return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreTunAdapterCreateFail, "name", name, "err", err))
	}
	session, err := adapter.StartSession(wintunRingCap)
	if err != nil {
		_ = adapter.Close()
		return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreTunSessionStartFail, "err", err))
	}
	return &WintunDevice{
		adapter: adapter,
		session: session,
		luid:    adapter.LUID(),
		readEvt: session.ReadWaitEvent(),
	}, nil
}

func (d *WintunDevice) LUID() uint64 { return d.luid }

func (d *WintunDevice) Read(p []byte) (int, error) {
	for {
		if d.closed.Load() {
			return 0, io.EOF
		}
		pkt, err := d.session.ReceivePacket()
		if err == nil {
			n := copy(p, pkt)
			d.session.ReleaseReceivePacket(pkt)
			return n, nil
		}
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			_, _ = windows.WaitForSingleObject(d.readEvt, 200)
			continue
		}
		return 0, err
	}
}

func (d *WintunDevice) Write(p []byte) (int, error) {
	if d.closed.Load() {
		return 0, io.ErrClosedPipe
	}
	buf, err := d.session.AllocateSendPacket(len(p))
	if err != nil {
		return 0, err
	}
	copy(buf, p)
	d.session.SendPacket(buf)
	return len(p), nil
}

func (d *WintunDevice) Close() error {
	if !d.closed.CompareAndSwap(false, true) {
		return nil
	}
	d.closeMu.Lock()
	defer d.closeMu.Unlock()
	d.session.End()
	if d.adapter != nil {
		return d.adapter.Close()
	}
	return nil
}
