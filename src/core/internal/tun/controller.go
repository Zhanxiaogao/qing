package tun

// Controller 统一管理 Windows Wintun TUN（进程内管理员直连 或 按需 UAC 提权 Helper 子进程）
// 与 tunbridge gVisor 协议栈的生命周期。

import (
	"errors"
	"io"
	"net"
	"runtime"
	"sync"
	"syscall"
	"time"

	"qing/core/internal/proxy"
	"qing/core/internal/sysproc"
	"qing/core/internal/tunbridge"
)

// Controller 协调 Wintun 驱动、提权 Helper IPC、系统路由快照与 gVisor 用户态协议栈。
type Controller struct {
	opMu         sync.Mutex // 串行化 Start / StartWithDevice / Stop / Recover 完整生命周期，不阻塞 Status/Config 读取
	mu           sync.Mutex
	srv          *proxy.Server
	snapshotPath string
	cfg          Config

	running           bool
	bridge            *tunbridge.Bridge
	dev               io.ReadWriteCloser
	helper            *helperClient
	outboundIface     string
	outboundIndex     uint32
	outboundIPv6Index uint32
	managedRoutes     bool
	viaHelper         bool
	routeWarning      string
	lastErr           string
}

// NewController 创建 TUN 控制器并在启动时自动检测/清理上次崩溃遗留的路由快照。
func NewController(srv *proxy.Server, snapshotPath string) *Controller {
	_, _ = RecoverStaleRoutes(snapshotPath)
	return &Controller{
		srv:          srv,
		snapshotPath: snapshotPath,
		cfg:          DefaultConfig(),
	}
}

// Config 返回当前 TUN 配置副本。
func (c *Controller) Config() Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

// SetConfig 更新 TUN 配置（已运行时会在下次重启生效，进程过滤立即生效）。
func (c *Controller) SetConfig(cfg Config) Config {
	c.mu.Lock()
	c.cfg = cfg.normalized()
	out := c.cfg
	c.mu.Unlock()
	return out
}

// PatchConfig 按字段级局部补丁合并更新 TUN 配置，避免部分表单保存时重置其他配置。
func (c *Controller) PatchConfig(patch ConfigPatch) Config {
	c.mu.Lock()
	c.cfg = c.cfg.ApplyPatch(patch)
	out := c.cfg
	c.mu.Unlock()
	return out
}

// Status 返回当前 TUN 状态（含权限模式、内嵌 wintun.dll 校验状态、物理出口、残留路由探测与连接统计）。
func (c *Controller) Status() Status {
	c.mu.Lock()
	cfg := c.cfg
	running := c.running
	br := c.bridge
	h := c.helper
	outIface := c.outboundIface
	outIdx := c.outboundIndex
	outV6Idx := c.outboundIPv6Index
	routeWarn := c.routeWarning
	lastErr := c.lastErr
	c.mu.Unlock()

	admin := IsAdmin()
	helperAlive := h != nil && h.isAlive()
	elevMode := "uac_on_demand"
	if admin {
		elevMode = "direct"
	} else if helperAlive {
		elevMode = "helper"
	}

	dllPath, dllOK := FindWintunDLL()
	st := Status{
		Supported:         runtime.GOOS == "windows",
		Running:           running,
		Admin:             admin,
		HelperActive:      helperAlive,
		ElevationMode:     elevMode,
		WintunFound:       dllOK,
		WintunEmbedded:    HasEmbeddedWintun(),
		WintunPath:        dllPath,
		InterfaceName:     cfg.InterfaceName,
		OutboundIface:     outIface,
		OutboundIndex:     outIdx,
		OutboundIPv6Index: outV6Idx,
		StaleRoutes:       !running && HasStaleRoutes(c.snapshotPath),
		RouteWarning:      routeWarn,
		Error:             lastErr,
	}
	if br != nil {
		bs := br.Stats()
		st.ActiveConns = bs.ActiveConns
		st.TotalConns = bs.TotalConns
	}
	return st
}

// Start 开启 Windows TUN 透明抓包：
// - 若当前已是管理员权限，直接进程内打开 Wintun 并配置双栈路由；
// - 若为普通用户权限，自动拉起/复用受保护的 UAC 提权 Helper 子进程，主窗口维持普通权限不重启。
func (c *Controller) Start() error {
	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return nil
	}
	cfg := c.cfg.normalized()
	c.cfg = cfg
	c.lastErr = ""
	c.routeWarning = ""
	c.mu.Unlock()

	ob, err := DiscoverOutboundDetails()
	if err != nil {
		c.setErr(err.Error())
		return err
	}

	ctl := MakeOutboundControl(ob.IPv4Index, ob.IPv6Index)
	dnsServers := mergeOutboundDNS(cfg.DNSUpstream, ob.DNS)
	res := NewOutboundResolver(dnsServers, ctl)

	if IsAdmin() {
		dev, oerr := OpenWintunDevice(cfg.InterfaceName)
		if oerr != nil {
			c.setErr(oerr.Error())
			return oerr
		}
		luid := dev.LUID()
		if cerr := ConfigureInterfaceAndRoutes(c.snapshotPath, luid, cfg, ob.IPv4Index); cerr != nil {
			_ = dev.Close()
			c.setErr(cerr.Error())
			return cerr
		}
		warn := DetectSplitRouteConflict(luid)
		if berr := c.startBridgeLocked(dev, cfg, ob, dnsServers, true, false, warn, ctl, res); berr != nil {
			_ = RestoreRoutesByLUID(c.snapshotPath, luid, cfg.InterfaceName, nil)
			_ = dev.Close()
			c.setErr(berr.Error())
			return berr
		}
		return nil
	}

	// 非管理员模式：复用或按需 UAC 拉起提权 Helper 子进程
	h, herr := c.ensureHelperLocked()
	if herr != nil {
		if !errors.Is(herr, ErrElevationCancelled) {
			c.setErr(herr.Error())
		}
		return herr
	}

	resp, serr := h.call(helperRequest{
		Cmd:               "start",
		Config:            cfg,
		SnapshotPath:      c.snapshotPath,
		OutboundIndex:     ob.IPv4Index,
		OutboundIPv6Index: ob.IPv6Index,
	}, 20*time.Second)
	if serr != nil {
		// 若复用的 Helper 意外失效，自动重建一次
		c.dropHelperLocked()
		h, herr = c.ensureHelperLocked()
		if herr != nil {
			if !errors.Is(herr, ErrElevationCancelled) {
				c.setErr(herr.Error())
			}
			return herr
		}
		resp, serr = h.call(helperRequest{
			Cmd:               "start",
			Config:            cfg,
			SnapshotPath:      c.snapshotPath,
			OutboundIndex:     ob.IPv4Index,
			OutboundIPv6Index: ob.IPv6Index,
		}, 20*time.Second)
		if serr != nil {
			c.setErr(serr.Error())
			return serr
		}
	}

	warn := DetectSplitRouteConflict(resp.LUID)
	pktDev := newPipePacketDevice(h.dataFile, func() error {
		_, err := h.call(helperRequest{
			Cmd:           "stop",
			SnapshotPath:  c.snapshotPath,
			InterfaceName: cfg.InterfaceName,
		}, 10*time.Second)
		return err
	})

	if berr := c.startBridgeLocked(pktDev, cfg, ob, dnsServers, false, true, warn, ctl, res); berr != nil {
		_ = pktDev.Close()
		c.setErr(berr.Error())
		return berr
	}
	return nil
}

func (c *Controller) ensureHelperLocked() (*helperClient, error) {
	c.mu.Lock()
	h := c.helper
	c.mu.Unlock()

	if h != nil && h.isAlive() {
		if _, err := h.call(helperRequest{Cmd: "ping"}, 2*time.Second); err == nil {
			return h, nil
		}
	}
	if h != nil {
		h.close()
	}
	nh, err := launchElevatedHelper()
	if err != nil {
		c.mu.Lock()
		c.helper = nil
		c.mu.Unlock()
		return nil, err
	}
	c.mu.Lock()
	c.helper = nh
	c.mu.Unlock()
	return nh, nil
}

func (c *Controller) dropHelperLocked() {
	c.mu.Lock()
	h := c.helper
	c.helper = nil
	c.mu.Unlock()
	if h != nil {
		h.close()
	}
}

// RecoverStaleRoutesNow 供 UI 在检测到普通权限启动遗留的残留路由时触发一次按需 UAC 清理。
func (c *Controller) RecoverStaleRoutesNow() (bool, error) {
	c.opMu.Lock()
	defer c.opMu.Unlock()

	if !HasStaleRoutes(c.snapshotPath) {
		return false, nil
	}
	if IsAdmin() {
		return RecoverStaleRoutes(c.snapshotPath)
	}
	h, err := c.ensureHelperLocked()
	if err != nil {
		return false, err
	}
	resp, err := h.call(helperRequest{
		Cmd:          "recover",
		SnapshotPath: c.snapshotPath,
	}, 15*time.Second)
	if err != nil {
		return false, err
	}
	return resp.Recovered, nil
}

// StartWithDevice 允许测试或外部调用方注入自定义 io.ReadWriteCloser（如内存虚拟包设备）来运行完整 TUN 协议栈，
// 不修改宿主机路由且不依赖 wintun.dll 或管理员权限。
func (c *Controller) StartWithDevice(dev io.ReadWriteCloser, cfg Config) error {
	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	cfg = cfg.normalized()
	ob := OutboundInfo{IPv4Name: "virtual"}
	dnsServers := mergeOutboundDNS(cfg.DNSUpstream, nil)
	return c.startBridgeLocked(dev, cfg, ob, dnsServers, false, false, "", nil, nil)
}

func mergeOutboundDNS(custom string, systemDNS []string) []string {
	var out []string
	if custom != "" {
		out = append(out, custom)
	}
	out = append(out, systemDNS...)
	return out
}

func (c *Controller) startBridgeLocked(
	dev io.ReadWriteCloser,
	cfg Config,
	ob OutboundInfo,
	dnsServers []string,
	managedRoutes bool,
	viaHelper bool,
	routeWarning string,
	ctl func(network, address string, sc syscall.RawConn) error,
	res *net.Resolver,
) error {
	if c.srv != nil {
		if ctl != nil {
			c.srv.SetOutboundDialControl(ctl)
		}
		if res != nil {
			c.srv.SetOutboundResolver(res)
		}
	}

	bCfg := tunbridge.Config{
		MTU:              cfg.MTU,
		Mode:             tunbridge.ModeStandalone,
		ProxyServer:      c.srv,
		BlockQUIC:        c.srv != nil && c.srv.QUICMode() == proxy.QUICModeBlock,
		DNSUpstream:      cfg.DNSUpstream,
		DNSUpstreams:     dnsServers,
		DialControl:      ctl,
		OutboundResolver: res,
		BypassCIDRs:      cfg.BypassCIDRs,
		UseLocalApp:      runtime.GOOS == "windows",
		ResolvePackage: func(proto int, _ string, srcPort int, _ string, _ int) string {
			if srcPort <= 0 {
				return ""
			}
			// 按传输协议（6=TCP, 17=UDP）反查本机发起进程名并登记图标路径
			return sysproc.NameByLocalPortProto(proto, srcPort)
		},
		BypassProcess: func(proc string) bool {
			return c.Config().ShouldBypassProcess(proc)
		},
	}

	br, err := tunbridge.New(dev, bCfg)
	if err != nil {
		if c.srv != nil {
			c.srv.SetOutboundDialControl(nil)
			c.srv.SetOutboundResolver(nil)
		}
		return err
	}

	c.mu.Lock()
	c.cfg = cfg
	c.dev = dev
	c.bridge = br
	c.outboundIface = ob.IPv4Name
	c.outboundIndex = ob.IPv4Index
	c.outboundIPv6Index = ob.IPv6Index
	c.managedRoutes = managedRoutes
	c.viaHelper = viaHelper
	c.routeWarning = routeWarning
	c.running = true
	c.lastErr = ""
	c.mu.Unlock()
	return nil
}

// Stop 安全停止 TUN 协议栈、解除出站绑卡钩子、恢复系统路由并关闭 Wintun 适配器（保留空闲 Helper 以供本会话免 UAC 再次开启）。
func (c *Controller) Stop() error {
	c.opMu.Lock()
	defer c.opMu.Unlock()

	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return nil
	}
	br := c.bridge
	dev := c.dev
	managed := c.managedRoutes
	viaHelper := c.viaHelper
	ifaceName := c.cfg.InterfaceName
	c.bridge = nil
	c.dev = nil
	c.running = false
	c.managedRoutes = false
	c.viaHelper = false
	c.routeWarning = ""
	c.mu.Unlock()

	if c.srv != nil {
		c.srv.SetOutboundDialControl(nil)
		c.srv.SetOutboundResolver(nil)
	}
	var firstErr error
	if managed && !viaHelper {
		if err := RestoreRoutesByLUID(c.snapshotPath, 0, ifaceName, nil); err != nil {
			firstErr = err
		}
	}
	if br != nil {
		if err := br.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	} else if dev != nil {
		if err := dev.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Close 在主程序退出时停止 TUN 并优雅终止空闲的提权 Helper 子进程。
func (c *Controller) Close() {
	_ = c.Stop()
	c.opMu.Lock()
	defer c.opMu.Unlock()
	c.dropHelperLocked()
}

func (c *Controller) setErr(msg string) {
	c.mu.Lock()
	c.lastErr = msg
	c.mu.Unlock()
}
