package tun

// Controller 统一管理 Windows Wintun TUN（或测试注入的内存 PacketDevice）与 tunbridge gVisor 协议栈的生命周期。

import (
	"io"
	"runtime"
	"sync"
	"syscall"

	"qing/core/internal/proxy"
	"qing/core/internal/sysproc"
	"qing/core/internal/tunbridge"
)

// Controller 协调 Wintun 驱动、系统路由快照与 gVisor 用户态协议栈。
type Controller struct {
	opMu         sync.Mutex // 串行化 Start / StartWithDevice / Stop 完整生命周期，不阻塞 Status/Config 读取
	mu           sync.Mutex
	srv          *proxy.Server
	snapshotPath string
	cfg          Config

	running       bool
	bridge        *tunbridge.Bridge
	dev           io.ReadWriteCloser
	outboundIface string
	outboundIndex uint32
	managedRoutes bool
	lastErr       string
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

// Status 返回当前 TUN 状态（含管理员权限、wintun.dll 检测结果、连接统计）。
func (c *Controller) Status() Status {
	c.mu.Lock()
	cfg := c.cfg
	running := c.running
	br := c.bridge
	outIface := c.outboundIface
	outIdx := c.outboundIndex
	lastErr := c.lastErr
	c.mu.Unlock()

	dllPath, dllOK := FindWintunDLL()
	st := Status{
		Supported:     runtime.GOOS == "windows",
		Running:       running,
		Admin:         IsAdmin(),
		WintunFound:   dllOK,
		WintunPath:    dllPath,
		InterfaceName: cfg.InterfaceName,
		OutboundIface: outIface,
		OutboundIndex: outIdx,
		Error:         lastErr,
	}
	if br != nil {
		bs := br.Stats()
		st.ActiveConns = bs.ActiveConns
		st.TotalConns = bs.TotalConns
	}
	return st
}

// Start 在 Windows 上创建 Wintun 虚拟网卡、配置分裂路由与 IP_UNICAST_IF 出站防环并启动 gVisor 协议栈。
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
	c.mu.Unlock()

	outIface, outIdx, _, err := DiscoverDefaultOutbound()
	if err != nil {
		c.setErr(err.Error())
		return err
	}
	dev, err := OpenWintunDevice(cfg.InterfaceName)
	if err != nil {
		c.setErr(err.Error())
		return err
	}

	if err := ConfigureInterfaceAndRoutes(c.snapshotPath, cfg, outIdx); err != nil {
		_ = dev.Close()
		c.setErr(err.Error())
		return err
	}

	ctl := MakeOutboundControl(outIdx)
	if err := c.startBridgeLocked(dev, cfg, outIface, outIdx, true, ctl); err != nil {
		_ = RestoreRoutes(c.snapshotPath, cfg.InterfaceName, nil)
		_ = dev.Close()
		c.setErr(err.Error())
		return err
	}
	return nil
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
	return c.startBridgeLocked(dev, cfg, "virtual", 0, false, nil)
}

func (c *Controller) startBridgeLocked(
	dev io.ReadWriteCloser,
	cfg Config,
	outIface string,
	outIdx uint32,
	managedRoutes bool,
	ctl func(network, address string, sc syscall.RawConn) error,
) error {
	if c.srv != nil && ctl != nil {
		c.srv.SetOutboundDialControl(ctl)
	}

	bCfg := tunbridge.Config{
		MTU:         cfg.MTU,
		Mode:        tunbridge.ModeStandalone,
		ProxyServer: c.srv,
		BlockQUIC:   c.srv != nil && c.srv.QUICMode() == proxy.QUICModeBlock,
		DNSUpstream: cfg.DNSUpstream,
		DialControl: ctl,
		ResolvePackage: func(proto int, _ string, srcPort int, _ string, _ int) string {
			if srcPort <= 0 {
				return ""
			}
			// 通过 sysproc 按本机源端口反查发起进程名
			return sysproc.NameByLocalPort(srcPort)
		},
		BypassProcess: func(proc string) bool {
			return c.Config().ShouldBypassProcess(proc)
		},
	}

	br, err := tunbridge.New(dev, bCfg)
	if err != nil {
		if c.srv != nil && ctl != nil {
			c.srv.SetOutboundDialControl(nil)
		}
		return err
	}

	c.mu.Lock()
	c.cfg = cfg
	c.dev = dev
	c.bridge = br
	c.outboundIface = outIface
	c.outboundIndex = outIdx
	c.managedRoutes = managedRoutes
	c.running = true
	c.lastErr = ""
	c.mu.Unlock()
	return nil
}

// Stop 安全停止 TUN 协议栈、解除出站绑卡钩子、恢复系统路由并关闭 Wintun 适配器。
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
	ifaceName := c.cfg.InterfaceName
	c.bridge = nil
	c.dev = nil
	c.running = false
	c.managedRoutes = false
	c.mu.Unlock()

	if c.srv != nil {
		c.srv.SetOutboundDialControl(nil)
	}
	var firstErr error
	if managed {
		if err := RestoreRoutes(c.snapshotPath, ifaceName, nil); err != nil {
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

func (c *Controller) setErr(msg string) {
	c.mu.Lock()
	c.lastErr = msg
	c.mu.Unlock()
}
