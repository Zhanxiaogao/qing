//go:build windows

package tun

// Windows TUN 路由与接口配置（纯 Win32 IP Helper API 按 LUID 操作，零 netsh 依赖）、
// 启动前快照持久化、防误删守卫与异常崩溃自恢复。

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"qing/core/internal/atomicfile"
	"qing/core/internal/i18n"
)

var (
	procInitializeUnicastIpAddressEntry = modIPHLPAPI.NewProc("InitializeUnicastIpAddressEntry")
	procCreateUnicastIpAddressEntry     = modIPHLPAPI.NewProc("CreateUnicastIpAddressEntry")
	procInitializeIpInterfaceEntry      = modIPHLPAPI.NewProc("InitializeIpInterfaceEntry")
	procGetIpInterfaceEntry             = modIPHLPAPI.NewProc("GetIpInterfaceEntry")
	procSetIpInterfaceEntry             = modIPHLPAPI.NewProc("SetIpInterfaceEntry")
	procInitializeIpForwardEntry        = modIPHLPAPI.NewProc("InitializeIpForwardEntry")
	procCreateIpForwardEntry2           = modIPHLPAPI.NewProc("CreateIpForwardEntry2")
	procDeleteIpForwardEntry2           = modIPHLPAPI.NewProc("DeleteIpForwardEntry2")
	procGetIpForwardTable2              = modIPHLPAPI.NewProc("GetIpForwardTable2")
	procFreeMibTable                    = modIPHLPAPI.NewProc("FreeMibTable")
)

const (
	errObjectAlreadyExists = 5010 // ERROR_OBJECT_ALREADY_EXISTS
	errNotFound            = 1168 // ERROR_NOT_FOUND
	errElementNotFound     = 1168

	ipPrefixOriginManual = 1
	ipSuffixOriginManual = 1
	ipDadStatePreferred  = 4
	mibIPProtoNetMgmt    = 3
)

type routeSnapshot struct {
	PID           int      `json:"pid"`
	CreatedAt     int64    `json:"createdAt"`
	InterfaceName string   `json:"interfaceName"`
	InterfaceLUID uint64   `json:"interfaceLuid,omitempty"`
	IPv4          string   `json:"ipv4"`
	PrefixLen     int      `json:"prefixLen"`
	IPv6          string   `json:"ipv6,omitempty"`
	IPv6PrefixLen int      `json:"ipv6PrefixLen,omitempty"`
	OutboundIndex uint32   `json:"outboundIndex"`
	Routes        []string `json:"routes"`
}

// Win32 IP Helper ABI 精确布局（64 位 Windows 验证通过）
type rawSockaddrInet [28]byte

type rawIPAddressPrefix struct {
	Prefix       rawSockaddrInet
	PrefixLength uint8
	_            [3]byte
}

type mibUnicastIPAddressRow [80]byte
type mibIPForwardRow2 [104]byte
type mibIPInterfaceRow [168]byte

func encodeSockaddrInet(ip net.IP) (rawSockaddrInet, uint16, error) {
	var sa rawSockaddrInet
	if ip == nil {
		return sa, 0, errors.New("nil IP")
	}
	if ip4 := ip.To4(); ip4 != nil {
		binary.LittleEndian.PutUint16(sa[0:2], windows.AF_INET)
		copy(sa[4:8], ip4)
		return sa, windows.AF_INET, nil
	}
	ip16 := ip.To16()
	if ip16 == nil {
		return sa, 0, fmt.Errorf("invalid IP: %v", ip)
	}
	binary.LittleEndian.PutUint16(sa[0:2], windows.AF_INET6)
	copy(sa[8:24], ip16)
	return sa, windows.AF_INET6, nil
}

func decodeSockaddrInet(sa rawSockaddrInet) net.IP {
	fam := binary.LittleEndian.Uint16(sa[0:2])
	switch fam {
	case windows.AF_INET:
		return net.IPv4(sa[4], sa[5], sa[6], sa[7])
	case windows.AF_INET6:
		ip := make(net.IP, net.IPv6len)
		copy(ip, sa[8:24])
		return ip
	default:
		return nil
	}
}

func encodeIPPrefix(cidr string) (rawIPAddressPrefix, uint16, error) {
	var pfx rawIPAddressPrefix
	_, ipNet, err := net.ParseCIDR(strings.TrimSpace(cidr))
	if err != nil {
		return pfx, 0, err
	}
	ones, _ := ipNet.Mask.Size()
	sa, fam, err := encodeSockaddrInet(ipNet.IP)
	if err != nil {
		return pfx, 0, err
	}
	pfx.Prefix = sa
	pfx.PrefixLength = uint8(ones)
	return pfx, fam, nil
}

func decodeIPPrefix(pfx rawIPAddressPrefix) string {
	ip := decodeSockaddrInet(pfx.Prefix)
	if ip == nil {
		return ""
	}
	return fmt.Sprintf("%s/%d", ip.String(), pfx.PrefixLength)
}

func addUnicastIPByLUID(luid uint64, ipStr string, prefixLen int) error {
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	sa, _, err := encodeSockaddrInet(ip)
	if err != nil {
		return err
	}
	var row mibUnicastIPAddressRow
	_, _, _ = procInitializeUnicastIpAddressEntry.Call(uintptr(unsafe.Pointer(&row[0])))
	copy(row[0:28], sa[:])
	binary.LittleEndian.PutUint64(row[32:40], luid)
	binary.LittleEndian.PutUint32(row[44:48], ipPrefixOriginManual)
	binary.LittleEndian.PutUint32(row[48:52], ipSuffixOriginManual)
	binary.LittleEndian.PutUint32(row[52:56], 0xffffffff)
	binary.LittleEndian.PutUint32(row[56:60], 0xffffffff)
	row[60] = uint8(prefixLen)
	binary.LittleEndian.PutUint32(row[64:68], ipDadStatePreferred)

	r1, _, _ := procCreateUnicastIpAddressEntry.Call(uintptr(unsafe.Pointer(&row[0])))
	if r1 != 0 && r1 != errObjectAlreadyExists {
		return fmt.Errorf("CreateUnicastIpAddressEntry(%s/%d) failed: code=%d", ipStr, prefixLen, r1)
	}
	return nil
}

func configureIPInterfaceByLUID(luid uint64, family uint16, metric uint32, mtu uint32) error {
	var row mibIPInterfaceRow
	_, _, _ = procInitializeIpInterfaceEntry.Call(uintptr(unsafe.Pointer(&row[0])))
	binary.LittleEndian.PutUint16(row[0:2], family)
	binary.LittleEndian.PutUint64(row[8:16], luid)
	r1, _, _ := procGetIpInterfaceEntry.Call(uintptr(unsafe.Pointer(&row[0])))
	if r1 != 0 {
		return fmt.Errorf("GetIpInterfaceEntry(family=%d) failed: code=%d", family, r1)
	}
	row[44] = 0 // UseAutomaticMetric = FALSE
	if family == windows.AF_INET {
		// Windows API 要求 IPv4 调用 SetIpInterfaceEntry 前 SitePrefixLength 必须置 0
		binary.LittleEndian.PutUint32(row[144:148], 0)
	}
	binary.LittleEndian.PutUint32(row[148:152], metric)
	if mtu >= 1280 && mtu <= 9000 {
		binary.LittleEndian.PutUint32(row[152:156], mtu)
	}
	row[166] = 0 // DisableDefaultRoutes = FALSE
	r2, _, _ := procSetIpInterfaceEntry.Call(uintptr(unsafe.Pointer(&row[0])))
	if r2 != 0 {
		return fmt.Errorf("SetIpInterfaceEntry(family=%d) failed: code=%d", family, r2)
	}
	return nil
}

func addSplitRouteByLUID(luid uint64, dstCIDR string, metric uint32) error {
	pfx, fam, err := encodeIPPrefix(dstCIDR)
	if err != nil {
		return err
	}
	var nhIP net.IP
	if fam == windows.AF_INET {
		nhIP = net.IPv4zero
	} else {
		nhIP = net.IPv6zero
	}
	nhSA, _, err := encodeSockaddrInet(nhIP)
	if err != nil {
		return err
	}
	var row mibIPForwardRow2
	_, _, _ = procInitializeIpForwardEntry.Call(uintptr(unsafe.Pointer(&row[0])))
	binary.LittleEndian.PutUint64(row[0:8], luid)
	// DestinationPrefix offset=12 (32 bytes)
	copy(row[12:40], pfx.Prefix[:])
	row[40] = pfx.PrefixLength
	// NextHop offset=44 (28 bytes)
	copy(row[44:72], nhSA[:])
	binary.LittleEndian.PutUint32(row[76:80], 0xffffffff)
	binary.LittleEndian.PutUint32(row[80:84], 0xffffffff)
	binary.LittleEndian.PutUint32(row[84:88], metric)
	binary.LittleEndian.PutUint32(row[88:92], mibIPProtoNetMgmt)

	r1, _, _ := procCreateIpForwardEntry2.Call(uintptr(unsafe.Pointer(&row[0])))
	if r1 != 0 && r1 != errObjectAlreadyExists {
		return fmt.Errorf("CreateIpForwardEntry2(%s) failed: code=%d", dstCIDR, r1)
	}
	return nil
}

func deleteRouteByLUIDOrPrefix(luid uint64, dstCIDR string) error {
	pfx, fam, err := encodeIPPrefix(dstCIDR)
	if err != nil {
		return err
	}
	var nhIP net.IP
	if fam == windows.AF_INET {
		nhIP = net.IPv4zero
	} else {
		nhIP = net.IPv6zero
	}
	nhSA, _, _ := encodeSockaddrInet(nhIP)

	var deletedAny bool
	var lastErr error
	// 1) 若已知 LUID，先尝试直接按 LUID + 0.0.0.0/:: NextHop 精确删除
	if luid != 0 {
		var row mibIPForwardRow2
		_, _, _ = procInitializeIpForwardEntry.Call(uintptr(unsafe.Pointer(&row[0])))
		binary.LittleEndian.PutUint64(row[0:8], luid)
		copy(row[12:40], pfx.Prefix[:])
		row[40] = pfx.PrefixLength
		copy(row[44:72], nhSA[:])
		r1, _, _ := procDeleteIpForwardEntry2.Call(uintptr(unsafe.Pointer(&row[0])))
		if r1 == 0 || r1 == errNotFound {
			deletedAny = true
		} else {
			lastErr = fmt.Errorf("DeleteIpForwardEntry2(%s) failed: code=%d", dstCIDR, r1)
		}
	}

	// 2) 扫路由表匹配相同 LUID（或 LUID 未知时匹配对应前缀）的所有残留项一并清除
	rows, err := listIPForwardRows(fam)
	if err != nil {
		if deletedAny {
			return nil
		}
		return err
	}
	for i := range rows {
		rowLUID := binary.LittleEndian.Uint64(rows[i][0:8])
		var rowPfx rawIPAddressPrefix
		copy(rowPfx.Prefix[:], rows[i][12:40])
		rowPfx.PrefixLength = rows[i][40]
		if !strings.EqualFold(decodeIPPrefix(rowPfx), dstCIDR) {
			continue
		}
		if luid != 0 && rowLUID != luid {
			continue
		}
		r1, _, _ := procDeleteIpForwardEntry2.Call(uintptr(unsafe.Pointer(&rows[i][0])))
		if r1 != 0 && r1 != errNotFound {
			lastErr = fmt.Errorf("DeleteIpForwardEntry2(%s, luid=%d) failed: code=%d", dstCIDR, rowLUID, r1)
		}
	}
	return lastErr
}

func listIPForwardRows(family uint16) ([]mibIPForwardRow2, error) {
	var tablePtr uintptr
	r1, _, _ := procGetIpForwardTable2.Call(uintptr(family), uintptr(unsafe.Pointer(&tablePtr)))
	if r1 != 0 {
		return nil, fmt.Errorf("GetIpForwardTable2(family=%d) failed: code=%d", family, r1)
	}
	if tablePtr == 0 {
		return nil, nil
	}
	defer procFreeMibTable.Call(tablePtr)

	numEntries := *(*uint32)(unsafe.Pointer(tablePtr))
	if numEntries == 0 || numEntries > 65535 {
		return nil, nil
	}
	out := make([]mibIPForwardRow2, numEntries)
	base := tablePtr + 8
	const stride = unsafe.Sizeof(mibIPForwardRow2{})
	for i := uint32(0); i < numEntries; i++ {
		src := unsafe.Slice((*byte)(unsafe.Pointer(base+uintptr(i)*stride)), stride)
		copy(out[i][:], src)
	}
	return out, nil
}

// DetectSplitRouteConflict 只读检查系统当前是否已有非 QingTUN 的分裂默认路由（如 Clash/WireGuard 等），
// 返回友好提示文案而不阻断启动。
func DetectSplitRouteConflict(ownLUID uint64) string {
	rows, err := listIPForwardRows(windows.AF_INET)
	if err != nil {
		return ""
	}
	for i := range rows {
		rowLUID := binary.LittleEndian.Uint64(rows[i][0:8])
		if ownLUID != 0 && rowLUID == ownLUID {
			continue
		}
		var rowPfx rawIPAddressPrefix
		copy(rowPfx.Prefix[:], rows[i][12:40])
		rowPfx.PrefixLength = rows[i][40]
		cidr := decodeIPPrefix(rowPfx)
		if cidr == "0.0.0.0/1" || cidr == "128.0.0.0/1" {
			return i18n.TActive(i18n.KeyCoreTunRouteConflict)
		}
	}
	return ""
}

func managedRoutesForConfig(cfg Config) []string {
	routes := []string{"0.0.0.0/1", "128.0.0.0/1"}
	if cfg.IPv6Enabled {
		routes = append(routes, "::/1", "8000::/1")
	}
	return routes
}

// ConfigureInterfaceAndRoutes 按 Wintun 适配器 LUID 配置双栈 IP 与分裂默认路由，落盘快照并支持失败自动回滚。
func ConfigureInterfaceAndRoutes(snapshotPath string, luid uint64, cfg Config, outboundIdx uint32) error {
	if luid == 0 {
		return errors.New("invalid Wintun adapter LUID=0")
	}
	routes := managedRoutesForConfig(cfg)

	snap := routeSnapshot{
		PID:           os.Getpid(),
		CreatedAt:     time.Now().UnixMilli(),
		InterfaceName: cfg.InterfaceName,
		InterfaceLUID: luid,
		IPv4:          cfg.IPv4,
		PrefixLen:     cfg.PrefixLen,
		IPv6:          cfg.IPv6,
		IPv6PrefixLen: cfg.IPv6PrefixLen,
		OutboundIndex: outboundIdx,
		Routes:        routes,
	}
	if snapshotPath != "" {
		if b, err := json.MarshalIndent(snap, "", "  "); err == nil {
			_ = atomicfile.WriteFile(snapshotPath, b, 0o600)
		}
	}

	// 1) 配置 IPv4 单播地址、低接口跃点与 MTU
	if err := addUnicastIPByLUID(luid, cfg.IPv4, cfg.PrefixLen); err != nil {
		return err
	}
	_ = configureIPInterfaceByLUID(luid, windows.AF_INET, 5, cfg.MTU)

	// 2) 若启用 IPv6 双栈接管，配置 ULA IPv6 地址与接口跃点
	if cfg.IPv6Enabled {
		if err := addUnicastIPByLUID(luid, cfg.IPv6, cfg.IPv6PrefixLen); err != nil {
			return err
		}
		_ = configureIPInterfaceByLUID(luid, windows.AF_INET6, 5, cfg.MTU)
	}

	// 3) 添加分裂默认路由（绝不删除用户原有的 0.0.0.0/0 与 ::/0）
	for _, r := range routes {
		if err := addSplitRouteByLUID(luid, r, 5); err != nil {
			_ = RestoreRoutesByLUID(snapshotPath, luid, cfg.InterfaceName, routes)
			return err
		}
	}
	return nil
}

// RestoreRoutes 兼容旧签名清理分裂路由。
func RestoreRoutes(snapshotPath, ifaceName string, routes []string) error {
	return RestoreRoutesByLUID(snapshotPath, 0, ifaceName, routes)
}

// RestoreRoutesByLUID 精确删除 TUN 分裂路由；仅在确认所有受管路由均已成功删除或不存在时才移除快照文件，
// 防止普通权限下删路由失败却误删快照导致永久失去自恢复线索。
func RestoreRoutesByLUID(snapshotPath string, luid uint64, ifaceName string, routes []string) error {
	if luid == 0 && snapshotPath != "" {
		if b, err := os.ReadFile(snapshotPath); err == nil {
			var snap routeSnapshot
			if json.Unmarshal(b, &snap) == nil {
				if snap.InterfaceLUID != 0 {
					luid = snap.InterfaceLUID
				}
				if len(routes) == 0 && len(snap.Routes) > 0 {
					routes = snap.Routes
				}
			}
		}
	}
	if len(routes) == 0 {
		routes = []string{"0.0.0.0/1", "128.0.0.0/1", "::/1", "8000::/1"}
	}
	var firstErr error
	for _, r := range routes {
		if err := deleteRouteByLUIDOrPrefix(luid, r); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if snapshotPath != "" && firstErr == nil {
		_ = os.Remove(snapshotPath)
	}
	return firstErr
}

// HasStaleRoutes 只读检查是否存在由已退出进程遗留且当前路由表中仍未清理的分裂路由快照。
// 若快照对应的进程已退出且路由表里已无对应残留路由，则顺手静默清理过期快照并返回 false。
func HasStaleRoutes(snapshotPath string) bool {
	if snapshotPath == "" {
		return false
	}
	b, rerr := os.ReadFile(snapshotPath)
	if rerr != nil {
		return false
	}
	var snap routeSnapshot
	if err := json.Unmarshal(b, &snap); err != nil {
		_ = os.Remove(snapshotPath)
		return false
	}
	if snap.PID > 0 && snap.PID != os.Getpid() && isPIDAliveWindows(snap.PID) {
		return false
	}
	if !snapshotRoutesStillPresent(snap) {
		_ = os.Remove(snapshotPath)
		return false
	}
	return true
}

func snapshotRoutesStillPresent(snap routeSnapshot) bool {
	routes := snap.Routes
	if len(routes) == 0 {
		routes = []string{"0.0.0.0/1", "128.0.0.0/1"}
	}
	want := map[string]bool{}
	for _, r := range routes {
		want[strings.ToLower(strings.TrimSpace(r))] = true
	}
	for _, fam := range []uint16{windows.AF_INET, windows.AF_INET6} {
		rows, err := listIPForwardRows(fam)
		if err != nil {
			continue
		}
		for i := range rows {
			rowLUID := binary.LittleEndian.Uint64(rows[i][0:8])
			if snap.InterfaceLUID != 0 && rowLUID != snap.InterfaceLUID {
				continue
			}
			var rowPfx rawIPAddressPrefix
			copy(rowPfx.Prefix[:], rows[i][12:40])
			rowPfx.PrefixLength = rows[i][40]
			cidr := strings.ToLower(decodeIPPrefix(rowPfx))
			if want[cidr] {
				return true
			}
		}
	}
	return false
}

// RecoverStaleRoutes 启动时检查是否存在上次异常退出残留的 TUN 路由快照：
// - 若路由已失效则静默清理快照返回 (false, nil)；
// - 若确认仍残留：当前为管理员则立即按 LUID 精确恢复；非管理员则保留快照并返回错误交由 UI 引导一键提权恢复。
func RecoverStaleRoutes(snapshotPath string) (recovered bool, err error) {
	if !HasStaleRoutes(snapshotPath) {
		return false, nil
	}
	b, rerr := os.ReadFile(snapshotPath)
	if rerr != nil {
		return false, nil
	}
	var snap routeSnapshot
	if err := json.Unmarshal(b, &snap); err != nil {
		_ = os.Remove(snapshotPath)
		return false, nil
	}
	if !IsAdmin() {
		return false, errors.New("stale TUN routes require elevation to recover")
	}
	if err := RestoreRoutesByLUID(snapshotPath, snap.InterfaceLUID, snap.InterfaceName, snap.Routes); err != nil {
		return false, err
	}
	return true, nil
}

func isPIDAliveWindows(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}
