package tunbridge

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/metacubex/gvisor/pkg/buffer"
	"github.com/metacubex/gvisor/pkg/tcpip"
	"github.com/metacubex/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/metacubex/gvisor/pkg/tcpip/header"
	"github.com/metacubex/gvisor/pkg/tcpip/link/channel"
	"github.com/metacubex/gvisor/pkg/tcpip/network/ipv4"
	"github.com/metacubex/gvisor/pkg/tcpip/network/ipv6"
	"github.com/metacubex/gvisor/pkg/tcpip/stack"
	"github.com/metacubex/gvisor/pkg/tcpip/transport/icmp"
	"github.com/metacubex/gvisor/pkg/tcpip/transport/tcp"
	"github.com/metacubex/gvisor/pkg/tcpip/transport/udp"
	"github.com/metacubex/gvisor/pkg/waiter"

	"qing/core/internal/proxy"
)

const (
	ModeStandalone    = "standalone"
	ModeCollaborative = "collaborative"
	defaultNICID      = tcpip.NICID(1)
)

// Config 描述 TUN 桥接引擎的运行配置。
type Config struct {
	MTU         uint32
	Mode        string // "standalone" | "collaborative"
	ProxyServer *proxy.Server
	CollabAddr  string
	BlockQUIC   bool
	DNSUpstream string
	// DNSUpstreams 允许按优先级指定多个上游 DNS（如系统物理网卡 DNS + 用户自定义 DNS + 兜底公共 DNS）。
	DNSUpstreams []string

	// ResolvePackage 反查连接归属的进程/应用包名（proto: 6=TCP, 17=UDP）。
	ResolvePackage func(proto int, srcIP string, srcPort int, dstIP string, dstPort int) string
	// BypassProcess 返回 true 时跳过 MITM 抓包直接放行（用于进程白/黑名单与桌面自环豁免）。
	BypassProcess func(proc string) bool
	// ProtectFD 保护出站 socket fd 不回流进 VPN（由 Android VpnService.protect 提供）。
	ProtectFD func(fd int) bool
	// ProtectLanFD 保护并优先将局域网出站 socket 绑定到活跃 Wi-Fi/有线物理网卡，避免双网走错蜂窝链路。
	ProtectLanFD func(fd int) bool
	// DialControl 平台级出站 socket 控制钩子（Windows 下通过 IP_UNICAST_IF 绑物理出口网卡防环）。
	DialControl func(network, address string, c syscall.RawConn) error
	// OutboundResolver 可选的纯 Go DNS 解析器，避免 Windows TUN 开启时系统解析器回流 TUN。
	OutboundResolver *net.Resolver
	// BypassCIDRs 命中后跳过 MITM 与策略拦截，直接经物理出口透明转发（常用于局域网/私网直连）。
	BypassCIDRs []string
	// UseLocalApp 为 true 时把 ResolvePackage 的返回值作为桌面端本机进程名（localApp）而非移动端包名（pkg）传入内核。
	UseLocalApp bool
}

// Stats 是 TUN 桥接层的轻量实时计数与协同转发诊断摘要。
type Stats struct {
	ActiveConns          int64  `json:"activeConns"`
	TotalConns           int64  `json:"totalConns"`
	CollabTotalFailures  int64  `json:"collabFailures"`
	CollabConsecFailures int64  `json:"collabConsecFailures"`
	CollabLastError      string `json:"collabLastError,omitempty"`
}

// Bridge 管理一个 gVisor 用户态网络栈，将 Android TUN 流量桥接到本地 MITM 内核或桌面端协同代理。
type Bridge struct {
	cfg          Config
	dnsCache     *DNSCache
	dialer       *net.Dialer
	collabDialer *net.Dialer

	modeMu       sync.RWMutex
	mode         string
	collabAddr   string
	collabHost   string
	collabPort   int
	collabCtrlPt int

	dnsMu        sync.RWMutex
	dnsUpstreams []string
	bypassNets   []*net.IPNet

	st     *stack.Stack
	ep     *channel.Endpoint
	rw     io.ReadWriteCloser
	cancel context.CancelFunc
	wg     sync.WaitGroup
	closed atomic.Bool

	activeConns          atomic.Int64
	totalConns           atomic.Int64
	collabTotalFailures  atomic.Int64
	collabConsecFailures atomic.Int64
	collabErrMu          sync.RWMutex
	collabLastError      string
}

func normalizeDNSList(primary string, extras []string) []string {
	var raw []string
	for _, s := range strings.Split(primary, ",") {
		raw = append(raw, s)
	}
	for _, item := range extras {
		for _, s := range strings.Split(item, ",") {
			raw = append(raw, s)
		}
	}
	raw = append(raw, "223.5.5.5:53", "119.29.29.29:53")

	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, s := range raw {
		ep := normalizeDNSEndpoint(s)
		if ep == "" {
			continue
		}
		if _, dup := seen[ep]; dup {
			continue
		}
		seen[ep] = struct{}{}
		out = append(out, ep)
	}
	return out
}

func normalizeDNSEndpoint(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	host := s
	port := "53"
	if h, p, err := net.SplitHostPort(s); err == nil {
		host = h
		if p != "" {
			port = p
		}
	} else {
		host = strings.Trim(s, "[]")
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}
	// 排除回环与本机 TUN 虚拟网卡地址段（Android 10.215.0.0/24、Windows 198.18.0.0/16 及 fd18:7169:6e67::/64），防止 DNS 转发回环。
	if ip.IsLoopback() || isReservedTUNIP(ip) {
		return ""
	}
	return net.JoinHostPort(ip.String(), port)
}

var (
	tunAndroidNet = mustParseCIDR("10.215.0.0/24")
	tunWinIPv4Net = mustParseCIDR("198.18.0.0/16")
	tunWinIPv6Net = mustParseCIDR("fd18:7169:6e67::/64")
)

func mustParseCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

func isReservedTUNIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return tunAndroidNet.Contains(ip) || tunWinIPv4Net.Contains(ip) || tunWinIPv6Net.Contains(ip)
}

func compileBypassCIDRs(cidrs []string) []*net.IPNet {
	if len(cidrs) == 0 {
		return nil
	}
	out := make([]*net.IPNet, 0, len(cidrs))
	for _, raw := range cidrs {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if !strings.Contains(s, "/") {
			ip := net.ParseIP(strings.Trim(s, "[]"))
			if ip == nil {
				continue
			}
			if ip.To4() != nil {
				s = ip.String() + "/32"
			} else {
				s = ip.String() + "/128"
			}
		}
		if _, n, err := net.ParseCIDR(s); err == nil && n != nil {
			out = append(out, n)
		}
	}
	return out
}

func (b *Bridge) shouldBypassIP(dstIP string) bool {
	if len(b.bypassNets) == 0 {
		return false
	}
	ip := net.ParseIP(strings.Trim(strings.TrimSpace(dstIP), "[]"))
	if ip == nil {
		return false
	}
	for _, n := range b.bypassNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func parseCollabTargetParts(addr string) (host string, proxyPort int, ctrlPort int) {
	norm := normalizeHostPort(addr)
	if norm == "" {
		return "", 0, 9001
	}
	h, p, err := net.SplitHostPort(norm)
	if err != nil {
		return strings.Trim(norm, "[]"), 0, 9001
	}
	pn, _ := strconv.Atoi(p)
	return strings.Trim(h, "[]"), pn, 9001
}

// New 创建并启动一个基于给定 TUN ReadWriteCloser 的桥接实例。
func New(rw io.ReadWriteCloser, cfg Config) (*Bridge, error) {
	if rw == nil {
		return nil, fmt.Errorf("tun rw is nil")
	}
	if cfg.MTU == 0 {
		cfg.MTU = 1500
	}
	if cfg.Mode != ModeCollaborative {
		cfg.Mode = ModeStandalone
	}

	dialer := newProtectedDialer(10*time.Second, cfg.ProtectFD, cfg.ProtectLanFD)
	collabDialer := NewProtectedDialer(6*time.Second, cfg.ProtectFD, cfg.ProtectLanFD, true)
	if cfg.DialControl != nil {
		dialer.Control = cfg.DialControl
		collabDialer.Control = cfg.DialControl
	}
	if cfg.OutboundResolver != nil {
		dialer.Resolver = cfg.OutboundResolver
		collabDialer.Resolver = cfg.OutboundResolver
	}
	normCollab := normalizeHostPort(cfg.CollabAddr)
	cHost, cPort, cCtrl := parseCollabTargetParts(normCollab)
	b := &Bridge{
		cfg:          cfg,
		dnsCache:     NewDNSCache(),
		dialer:       dialer,
		collabDialer: collabDialer,
		mode:         cfg.Mode,
		collabAddr:   normCollab,
		collabHost:   cHost,
		collabPort:   cPort,
		collabCtrlPt: cCtrl,
		dnsUpstreams: normalizeDNSList(cfg.DNSUpstream, cfg.DNSUpstreams),
		bypassNets:   compileBypassCIDRs(cfg.BypassCIDRs),
		rw:           rw,
	}

	if err := b.initStack(); err != nil {
		_ = rw.Close()
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	b.cancel = cancel

	b.wg.Add(2)
	go b.pumpInbound(ctx)
	go b.pumpOutbound(ctx)
	return b, nil
}

// SetMode 运行期热切换模式（单体 / 协同）或桌面端目标地址，无需重建 VPN。
func (b *Bridge) SetMode(mode, collabAddr string) {
	if mode != ModeCollaborative {
		mode = ModeStandalone
	}
	norm := normalizeHostPort(collabAddr)
	cHost, cPort, cCtrl := parseCollabTargetParts(norm)
	b.modeMu.Lock()
	b.mode = mode
	b.collabAddr = norm
	b.collabHost = cHost
	b.collabPort = cPort
	b.collabCtrlPt = cCtrl
	b.modeMu.Unlock()
	b.resetCollabError()
}

// SetDNSServers 运行期热更新上游 DNS 列表（物理网络切换时立即生效，无需重建 TUN）。
func (b *Bridge) SetDNSServers(servers []string) {
	list := normalizeDNSList("", servers)
	if len(list) == 0 {
		return
	}
	b.dnsMu.Lock()
	b.dnsUpstreams = list
	b.dnsMu.Unlock()
}

// NotifyNetworkChanged 在底层物理网络变化后热刷 DNS 并清零瞬态协同失败计数。
func (b *Bridge) NotifyNetworkChanged(dnsServers []string) {
	if len(dnsServers) > 0 {
		b.SetDNSServers(dnsServers)
	}
	b.resetCollabError()
}

func (b *Bridge) currentDNSUpstreams() []string {
	b.dnsMu.RLock()
	out := b.dnsUpstreams
	b.dnsMu.RUnlock()
	return out
}

// Mode 返回当前模式和协同目标地址。
func (b *Bridge) Mode() (string, string) {
	b.modeMu.RLock()
	defer b.modeMu.RUnlock()
	return b.mode, b.collabAddr
}

func (b *Bridge) isCollabSelfTarget(dstIP string, dstPort int) bool {
	b.modeMu.RLock()
	mode := b.mode
	host := b.collabHost
	pPort := b.collabPort
	cPort := b.collabCtrlPt
	b.modeMu.RUnlock()

	if mode != ModeCollaborative || host == "" {
		return false
	}
	if !strings.EqualFold(strings.Trim(dstIP, "[]"), host) {
		return false
	}
	return (pPort > 0 && dstPort == pPort) || (cPort > 0 && dstPort == cPort)
}

func (b *Bridge) resetCollabError() {
	b.collabConsecFailures.Store(0)
	b.collabErrMu.Lock()
	b.collabLastError = ""
	b.collabErrMu.Unlock()
}

func (b *Bridge) recordCollabError(err error) {
	if err == nil {
		return
	}
	b.collabTotalFailures.Add(1)
	b.collabConsecFailures.Add(1)
	b.collabErrMu.Lock()
	b.collabLastError = err.Error()
	b.collabErrMu.Unlock()
}

// Stats 返回当前活跃与累计连接数及协同转发健康状态。
func (b *Bridge) Stats() Stats {
	b.collabErrMu.RLock()
	lastErr := b.collabLastError
	b.collabErrMu.RUnlock()
	return Stats{
		ActiveConns:          b.activeConns.Load(),
		TotalConns:           b.totalConns.Load(),
		CollabTotalFailures:  b.collabTotalFailures.Load(),
		CollabConsecFailures: b.collabConsecFailures.Load(),
		CollabLastError:      lastErr,
	}
}

// Close 停止网络栈并释放 TUN 读写句柄。
func (b *Bridge) Close() error {
	if !b.closed.CompareAndSwap(false, true) {
		return nil
	}
	if b.cancel != nil {
		b.cancel()
	}
	if b.ep != nil {
		b.ep.Close()
	}
	var err error
	if b.rw != nil {
		err = b.rw.Close()
	}
	if b.st != nil {
		b.st.Close()
	}
	b.wg.Wait()
	return err
}

func (b *Bridge) initStack() error {
	s := stack.New(stack.Options{
		NetworkProtocols: []stack.NetworkProtocolFactory{
			ipv4.NewProtocol,
			ipv6.NewProtocol,
		},
		TransportProtocols: []stack.TransportProtocolFactory{
			tcp.NewProtocol,
			udp.NewProtocol,
			icmp.NewProtocol4,
			icmp.NewProtocol6,
		},
	})

	// 移动端网络栈调优：开启 SACK 与接收缓冲自动调节，并收敛单连接上下限，
	// 兼顾高吞吐与低内存占用，避免并发突发时触发系统内存回收杀掉 VPN 进程。
	ttl := tcpip.DefaultTTLOption(64)
	_ = s.SetNetworkProtocolOption(ipv4.ProtocolNumber, &ttl)
	_ = s.SetNetworkProtocolOption(ipv6.ProtocolNumber, &ttl)

	sack := tcpip.TCPSACKEnabled(true)
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &sack)
	delay := tcpip.TCPDelayEnabled(false)
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &delay)
	moderate := tcpip.TCPModerateReceiveBufferOption(true)
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &moderate)
	rcvBuf := tcpip.TCPReceiveBufferSizeRangeOption{
		Min:     4 * 1024,
		Default: 256 * 1024,
		Max:     2 * 1024 * 1024,
	}
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &rcvBuf)
	sndBuf := tcpip.TCPSendBufferSizeRangeOption{
		Min:     4 * 1024,
		Default: 256 * 1024,
		Max:     2 * 1024 * 1024,
	}
	_ = s.SetTransportProtocolOption(tcp.ProtocolNumber, &sndBuf)

	ep := channel.New(2048, b.cfg.MTU, "")
	if err := s.CreateNIC(defaultNICID, ep); err != nil {
		s.Close()
		return fmt.Errorf("CreateNIC: %s", err)
	}
	if err := s.SetPromiscuousMode(defaultNICID, true); err != nil {
		s.Close()
		return fmt.Errorf("SetPromiscuousMode: %s", err)
	}
	if err := s.SetSpoofing(defaultNICID, true); err != nil {
		s.Close()
		return fmt.Errorf("SetSpoofing: %s", err)
	}

	s.SetRouteTable([]tcpip.Route{
		{Destination: header.IPv4EmptySubnet, NIC: defaultNICID},
		{Destination: header.IPv6EmptySubnet, NIC: defaultNICID},
	})

	tcpFwd := tcp.NewForwarder(s, 0, 4096, b.handleTCPForward)
	s.SetTransportProtocolHandler(tcp.ProtocolNumber, tcpFwd.HandlePacket)

	udpFwd := udp.NewForwarder(s, b.handleUDPForward)
	s.SetTransportProtocolHandler(udp.ProtocolNumber, udpFwd.HandlePacket)

	b.st = s
	b.ep = ep
	return nil
}

func (b *Bridge) pumpInbound(ctx context.Context) {
	defer b.wg.Done()
	buf := make([]byte, int(b.cfg.MTU)+128)
	for {
		if ctx.Err() != nil {
			return
		}
		n, err := b.rw.Read(buf)
		if err != nil {
			if !b.closed.Load() {
				log.Printf("[tunbridge] tun read stopped: %v", err)
			}
			return
		}
		if n < 20 {
			continue
		}
		var proto tcpip.NetworkProtocolNumber
		switch buf[0] >> 4 {
		case 4:
			proto = ipv4.ProtocolNumber
		case 6:
			proto = ipv6.ProtocolNumber
		default:
			continue
		}
		pktCopy := make([]byte, n)
		copy(pktCopy, buf[:n])
		pb := stack.NewPacketBuffer(stack.PacketBufferOptions{
			Payload: buffer.MakeWithData(pktCopy),
		})
		b.ep.InjectInbound(proto, pb)
		pb.DecRef()
	}
}

func (b *Bridge) pumpOutbound(ctx context.Context) {
	defer b.wg.Done()
	for {
		pkt := b.ep.ReadContext(ctx)
		if pkt == nil {
			return
		}
		view := pkt.ToView()
		pkt.DecRef()
		if view == nil {
			continue
		}
		raw := view.AsSlice()
		if len(raw) > 0 {
			if _, err := b.rw.Write(raw); err != nil && b.closed.Load() {
				view.Release()
				return
			}
		}
		view.Release()
	}
}

// handleTCPForward 立即将新连接投递到独立 goroutine，避免同步 JNI/Binder 包名查询阻塞 pumpInbound 主循环。
// 由于在异步 goroutine 内才调用 r.Complete(false) 回发 SYN-ACK，客户端出站 socket 仍停留在内核 SYN_SENT
// 存活态，可兼顾短连接包名准确反查与协议栈零阻塞。
func (b *Bridge) handleTCPForward(r *tcp.ForwarderRequest) {
	go b.acceptTCPForward(r)
}

func (b *Bridge) acceptTCPForward(r *tcp.ForwarderRequest) {
	id := r.ID()
	// 在 gVisor 视角：Remote 是 TUN 侧发起连接的 App，Local 是连接目标服务器。
	srcIP := id.RemoteAddress.String()
	srcPort := int(id.RemotePort)
	dstIP := id.LocalAddress.String()
	dstPort := int(id.LocalPort)

	var pkg string
	if dstPort != 53 && dstPort != 853 && b.cfg.ResolvePackage != nil {
		pkg = b.cfg.ResolvePackage(6, srcIP, srcPort, dstIP, dstPort)
	}

	var wq waiter.Queue
	ep, tcpErr := r.CreateEndpoint(&wq)
	if tcpErr != nil {
		r.Complete(true)
		return
	}
	// 在 gVisor 端启用 TCP KeepAlive，及时清理对端异常消失的僵尸连接。
	ep.SocketOptions().SetKeepAlive(true)
	idle := tcpip.KeepaliveIdleOption(30 * time.Second)
	_ = ep.SetSockOpt(&idle)
	interval := tcpip.KeepaliveIntervalOption(15 * time.Second)
	_ = ep.SetSockOpt(&interval)
	_ = ep.SetSockOptInt(tcpip.KeepaliveCountOption, 3)

	r.Complete(false)

	conn := gonet.NewTCPConn(&wq, ep)
	b.activeConns.Add(1)
	b.totalConns.Add(1)
	defer func() {
		_ = conn.Close()
		b.activeConns.Add(-1)
	}()

	// TCP DNS (53) 与系统加密 DNS / DoT (853) 直通放行，避免系统解析器证书校验失败断网。
	if dstPort == 53 || dstPort == 853 {
		b.directTCP(conn, net.JoinHostPort(dstIP, strconv.Itoa(dstPort)))
		return
	}

	// 发往协同桌面端自身代理或控制端口的流量（如手机浏览器下载桌面端证书）必须直通，防止代理自环死锁。
	if b.isCollabSelfTarget(dstIP, dstPort) {
		b.directTCP(conn, net.JoinHostPort(dstIP, strconv.Itoa(dstPort)))
		return
	}

	rawTarget := net.JoinHostPort(dstIP, strconv.Itoa(dstPort))
	// 命中 BypassCIDRs（如私网/局域网段）或进程豁免名单时直接按原始目标 IP 透传，避免不必要首包等待与重复 DNS 解析。
	if b.shouldBypassIP(dstIP) || (b.cfg.BypassProcess != nil && b.cfg.BypassProcess(pkg)) {
		b.directTCP(conn, rawTarget)
		return
	}

	targetHost, replayConn := peekConnectionMeta(conn, dstIP, dstPort, b.dnsCache.Lookup)
	mode, collabAddr := b.Mode()

	if mode == ModeCollaborative && collabAddr != "" {
		if err := forwardViaCollabWithHook(replayConn, collabAddr, targetHost, pkg, b.collabDialer, b.resetCollabError); err != nil {
			// 仅传输层连不上桌面端时计入协同断流计数；桌面端正常返回的 403/502 不算断流。
			if isCollabTransportError(err) {
				b.recordCollabError(err)
			}
		}
		return
	}

	if b.cfg.ProxyServer != nil {
		proxyPkg := pkg
		localApp := ""
		if b.cfg.UseLocalApp {
			proxyPkg = ""
			localApp = pkg
		}
		dec := b.cfg.ProxyServer.TunnelPreflightWithLocalApp(targetHost, "", proxyPkg, localApp, "tun")
		if dec.Block {
			return
		}
		b.cfg.ProxyServer.ServeTunnelWithLocalApp(replayConn, targetHost, dstPort, proxyPkg, localApp, "tun", dec.Bypass)
		return
	}

	// 兜底直连（无 ProxyServer 且非协同模式时保证不断网）
	b.directTCP(replayConn, rawTarget)
}

func (b *Bridge) directTCP(clientConn net.Conn, targetHost string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	up, err := b.dialer.DialContext(ctx, "tcp", targetHost)
	cancel()
	if err != nil {
		return
	}
	defer up.Close()
	tuneTCPConn(up)
	relayBidirectional(clientConn, up, up)
}

func (b *Bridge) handleUDPForward(r *udp.ForwarderRequest) bool {
	id := r.ID()
	srcIP := id.RemoteAddress.String()
	srcPort := int(id.RemotePort)
	dstIP := id.LocalAddress.String()
	dstPort := int(id.LocalPort)
	mode, _ := b.Mode()

	// QUIC/HTTP3 (UDP 443) 策略处理：
	// - 若命中 BypassCIDRs 或进程豁免名单，直接跳过阻断/MITM，走下方普通 UDP 透传；
	// - 协同模式下禁止误入手机本机单体 H3 MITM，开启屏蔽时直接丢弃促使客户端回落 TCP 经桌面端抓取；
	// - 单体模式下按 ProxyServer.QUICMode 决定解密、屏蔽或透传。
	if dstPort == 443 && !b.shouldBypassIP(dstIP) {
		var proc string
		if b.cfg.ResolvePackage != nil {
			proc = b.cfg.ResolvePackage(17, srcIP, srcPort, dstIP, dstPort)
		}
		bypassProc := b.cfg.BypassProcess != nil && b.cfg.BypassProcess(proc)
		if !bypassProc {
			if mode != ModeCollaborative && b.cfg.ProxyServer != nil && b.cfg.ProxyServer.QUICMode() == proxy.QUICModeMITM {
				var wq waiter.Queue
				ep, err := r.CreateEndpoint(&wq)
				if err != nil {
					return false
				}
				clientConn := gonet.NewUDPConn(&wq, ep)
				targetHost := dstIP
				if host := b.dnsCache.Lookup(dstIP); host != "" {
					targetHost = host
				}
				proxyPkg := proc
				localApp := ""
				if b.cfg.UseLocalApp {
					proxyPkg = ""
					localApp = proc
				}
				go func() {
					defer clientConn.Close()
					b.cfg.ProxyServer.ServeHTTP3ConnWithLocalApp(clientConn, targetHost, dstPort, proxyPkg, localApp, "tun-h3")
				}()
				return true
			}
			if b.cfg.BlockQUIC || (mode != ModeCollaborative && b.cfg.ProxyServer != nil && b.cfg.ProxyServer.QUICMode() == proxy.QUICModeBlock) {
				return true
			}
		}
	}

	var wq waiter.Queue
	ep, err := r.CreateEndpoint(&wq)
	if err != nil {
		return false
	}
	clientConn := gonet.NewUDPConn(&wq, ep)

	if dstPort == 53 {
		go b.handleDNSForward(clientConn, net.JoinHostPort(dstIP, "53"))
		return true
	}

	target := net.JoinHostPort(dstIP, strconv.Itoa(dstPort))
	go func() {
		defer clientConn.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		upConn, err := b.dialer.DialContext(ctx, "udp", target)
		cancel()
		if err != nil {
			return
		}
		defer upConn.Close()

		const idle = 30 * time.Second
		done := make(chan struct{})
		go func() {
			defer close(done)
			buf := make([]byte, 4096)
			for {
				_ = upConn.SetReadDeadline(time.Now().Add(idle))
				n, err := upConn.Read(buf)
				if err != nil {
					return
				}
				if _, err := clientConn.Write(buf[:n]); err != nil {
					return
				}
			}
		}()

		buf := make([]byte, 4096)
		for {
			_ = clientConn.SetReadDeadline(time.Now().Add(idle))
			n, err := clientConn.Read(buf)
			if err != nil {
				break
			}
			if _, err := upConn.Write(buf[:n]); err != nil {
				break
			}
		}
		_ = upConn.Close()
		<-done
	}()

	return true
}

// handleDNSForward 按物理网络 DNS -> 用户配置 DNS -> 公共兜底 DNS 的优先级顺序转发 UDP 53 查询，
// 当首选上游超时或被企业内网屏蔽时无缝切至下一上游，避免切网或内网环境下的 DNS 全断。
func (b *Bridge) handleDNSForward(clientConn net.Conn, origTarget string) {
	defer clientConn.Close()
	upstreams := b.currentDNSUpstreams()
	if len(upstreams) == 0 {
		upstreams = []string{origTarget}
	}

	buf := make([]byte, 4096)
	for {
		_ = clientConn.SetReadDeadline(time.Now().Add(6 * time.Second))
		n, err := clientConn.Read(buf)
		if err != nil {
			return
		}
		query := buf[:n]
		resp, ok := b.exchangeDNS(query, upstreams)
		if !ok {
			continue
		}
		b.dnsCache.ObserveDNSResponse(resp)
		if _, err := clientConn.Write(resp); err != nil {
			return
		}
	}
}

func (b *Bridge) exchangeDNS(query []byte, upstreams []string) ([]byte, bool) {
	limit := len(upstreams)
	if limit > 3 {
		limit = 3
	}
	respBuf := make([]byte, 4096)
	for i := 0; i < limit; i++ {
		target := upstreams[i]
		perTry := 1500 * time.Millisecond
		if i > 0 {
			perTry = 2000 * time.Millisecond
		}
		ctx, cancel := context.WithTimeout(context.Background(), perTry)
		upConn, err := b.dialer.DialContext(ctx, "udp", target)
		cancel()
		if err != nil {
			continue
		}
		_ = upConn.SetDeadline(time.Now().Add(perTry))
		if _, err := upConn.Write(query); err != nil {
			_ = upConn.Close()
			continue
		}
		n, err := upConn.Read(respBuf)
		_ = upConn.Close()
		if err == nil && n >= 12 {
			out := make([]byte, n)
			copy(out, respBuf[:n])
			return out, true
		}
	}
	return nil, false
}
