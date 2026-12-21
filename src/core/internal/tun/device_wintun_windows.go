//go:build windows

package tun

// Windows Wintun 虚拟网卡驱动加载、管理员权限校验、物理默认出口发现与 IP_UNICAST_IF 防环绑定。

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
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
	ipUnicastIf   = 31       // Windows IP_UNICAST_IF（要求大端网络字节序 htonl(ifaceIndex)）
	wintunRingCap = 0x400000 // 4 MiB 环形缓冲区
)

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

// mibIPForwardRow 对应 Windows IP Helper API 的 MIB_IPFORWARDROW（仅用于 GetBestRoute）。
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

// DiscoverDefaultOutbound 查找访问公网（1.1.1.1）的真实物理默认出口网卡索引与名称。
func DiscoverDefaultOutbound() (ifaceName string, ifaceIndex uint32, gateway string, err error) {
	// 1.1.1.1 in network byte order (DWORD)
	dst := uint32(0x01010101)
	var row mibIPForwardRow
	r1, _, _ := procGetBestRoute.Call(uintptr(dst), 0, uintptr(unsafe.Pointer(&row)))
	if r1 != 0 {
		return "", 0, "", fmt.Errorf("GetBestRoute 失败: code=%d", r1)
	}
	ifaceIndex = row.ForwardIfIndex
	var gwIP [4]byte
	binary.LittleEndian.PutUint32(gwIP[:], row.ForwardNextHop)
	gateway = net.IP(gwIP[:]).String()

	if iface, ierr := net.InterfaceByIndex(int(ifaceIndex)); ierr == nil && iface != nil {
		ifaceName = iface.Name
	}
	return ifaceName, ifaceIndex, gateway, nil
}

// MakeOutboundControl 构造 net.Dialer.Control / net.ListenConfig.Control 钩子，
// 通过 IP_UNICAST_IF 将所有出站 IPv4 TCP/UDP socket 强制绑定到真实物理出口网卡，彻底防止 TUN 回环。
func MakeOutboundControl(ifaceIndex uint32) func(network, address string, c syscall.RawConn) error {
	if ifaceIndex == 0 {
		return nil
	}
	// Windows IP_UNICAST_IF 规范要求传入大端序（network byte order）32 位接口索引。
	var bigEndianIdx [4]byte
	binary.BigEndian.PutUint32(bigEndianIdx[:], ifaceIndex)

	return func(network, address string, c syscall.RawConn) error {
		// 本地回环地址不绑物理出口，避免连本机服务失败
		if host, _, err := net.SplitHostPort(address); err == nil {
			if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
				return nil
			}
		}
		if network == "tcp6" || network == "udp6" {
			return nil
		}
		var sockErr error
		ctlErr := c.Control(func(fd uintptr) {
			r1, _, errno := procSetsockopt.Call(
				fd,
				uintptr(ipprotoIP),
				uintptr(ipUnicastIf),
				uintptr(unsafe.Pointer(&bigEndianIdx[0])),
				uintptr(len(bigEndianIdx)),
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

// WintunDevice 封装一个运行中的 Windows Wintun 虚拟网卡会话，实现 io.ReadWriteCloser。
type WintunDevice struct {
	adapter *wintun.Adapter
	session wintun.Session
	luid    uint64
	readEvt windows.Handle
	closed  atomic.Bool
	closeMu sync.Mutex
}

// OpenWintunDevice 加载 wintun.dll 并创建名为 name 的虚拟网卡会话。
func OpenWintunDevice(name string) (*WintunDevice, error) {
	if !IsAdmin() {
		return nil, errors.New(i18n.TActive(i18n.KeyCoreTunAdminRequired))
	}
	dllPath, ok := FindWintunDLL()
	if !ok {
		return nil, errors.New(i18n.TActive(i18n.KeyCoreTunWintunMissing))
	}
	// 把 DLL 所在目录加入 DLL 搜索路径，确保 golang.zx2c4.com/wintun 精准加载它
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
