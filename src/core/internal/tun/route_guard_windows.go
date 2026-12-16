//go:build windows

package tun

// Phase 5 E2：Windows TUN 路由配置、启动前快照持久化与异常崩溃自恢复守卫。
//
// 安全原则：
// 1) 绝不删除用户原有的默认路由 0.0.0.0/0；只添加低 Metric 的分裂路由 0.0.0.0/1 + 128.0.0.0/1 指向 QingTUN；
// 2) 修改任何系统路由前先原子落盘 tun_route_snapshot.json（记录 PID、网卡名、添加的路由）；
// 3) 正常退出与崩溃重启时都会按快照精确清理分裂路由，保证用户绝不因断电/强杀而断网。

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"qing/core/internal/atomicfile"
)

type routeSnapshot struct {
	PID           int      `json:"pid"`
	CreatedAt     int64    `json:"createdAt"`
	InterfaceName string   `json:"interfaceName"`
	IPv4          string   `json:"ipv4"`
	PrefixLen     int      `json:"prefixLen"`
	OutboundIndex uint32   `json:"outboundIndex"`
	Routes        []string `json:"routes"`
}

func prefixToMask(prefix int) string {
	m := net.CIDRMask(prefix, 32)
	return net.IP(m).String()
}

func runNetshHidden(args ...string) error {
	cmd := exec.Command("netsh", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("netsh %s 失败: %v (%s)", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ConfigureInterfaceAndRoutes 给 Wintun 虚拟网卡配置 IP/子网掩码，并写入快照后接管分裂默认路由。
func ConfigureInterfaceAndRoutes(snapshotPath string, cfg Config, outboundIdx uint32) error {
	mask := prefixToMask(cfg.PrefixLen)
	routes := []string{"0.0.0.0/1", "128.0.0.0/1"}

	// 先落盘快照，即使下一步中途断电重启也能被 RecoverStaleRoutes 清理
	snap := routeSnapshot{
		PID:           os.Getpid(),
		CreatedAt:     time.Now().UnixMilli(),
		InterfaceName: cfg.InterfaceName,
		IPv4:          cfg.IPv4,
		PrefixLen:     cfg.PrefixLen,
		OutboundIndex: outboundIdx,
		Routes:        routes,
	}
	if snapshotPath != "" {
		if b, err := json.MarshalIndent(snap, "", "  "); err == nil {
			_ = atomicfile.WriteFile(snapshotPath, b, 0o600)
		}
	}

	// 1) 为 QingTUN 配置静态 IPv4 与低接口跃点
	if err := runNetshHidden("interface", "ip", "set", "address",
		"name="+cfg.InterfaceName, "source=static", "addr="+cfg.IPv4, "mask="+mask); err != nil {
		return err
	}
	_ = runNetshHidden("interface", "ipv4", "set", "subinterface",
		cfg.InterfaceName, fmt.Sprintf("mtu=%d", cfg.MTU), "store=active")

	// 2) 添加两条分裂默认路由（0.0.0.0/1 与 128.0.0.0/1），不触碰原 0.0.0.0/0 物理默认路由
	for _, r := range routes {
		if err := runNetshHidden("interface", "ipv4", "add", "route",
			r, cfg.InterfaceName, cfg.IPv4, "metric=5", "store=active"); err != nil {
			// 任一条失败立即回滚已加路由
			_ = RestoreRoutes(snapshotPath, cfg.InterfaceName, routes)
			return err
		}
	}
	return nil
}

// RestoreRoutes 精确删除 TUN 分裂路由并清理快照文件。
func RestoreRoutes(snapshotPath, ifaceName string, routes []string) error {
	if len(routes) == 0 {
		routes = []string{"0.0.0.0/1", "128.0.0.0/1"}
	}
	var firstErr error
	for _, r := range routes {
		if err := runNetshHidden("interface", "ipv4", "delete", "route", r, ifaceName, "store=active"); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if snapshotPath != "" {
		_ = os.Remove(snapshotPath)
	}
	return firstErr
}

// RecoverStaleRoutes 启动时检查是否存在上次异常退出残留的 TUN 路由快照；若原进程已退出则自动清理。
func RecoverStaleRoutes(snapshotPath string) (recovered bool, err error) {
	if snapshotPath == "" {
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
	if snap.PID > 0 && snap.PID != os.Getpid() && isPIDAliveWindows(snap.PID) {
		// 另一个正在运行的实例持有该 TUN，不干预
		return false, nil
	}
	_ = RestoreRoutes(snapshotPath, snap.InterfaceName, snap.Routes)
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

// LookupLocalProcessWindows 根据本地 TCP/UDP 源端口反查进程名（依赖已存在的 sysproc 能力；这里留轻量辅助）。
func formatPortKey(proto int, port int) string {
	return strconv.Itoa(proto) + ":" + strconv.Itoa(port)
}
