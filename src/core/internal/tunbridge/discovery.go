package tunbridge

import (
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DiscoveryPort 是 qing 桌面端与移动端局域网自动发现的 UDP 端口。
const DiscoveryPort = 19099

type discoverProbe struct {
	QingDiscover int `json:"qing_discover"`
}

// DiscoveredDesktop 表示发现到的局域网（或宿主机）桌面端 qing 实例。
type DiscoveredDesktop struct {
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	ProxyPort  int      `json:"proxyPort"`
	UIPort     int      `json:"uiPort"`
	Capturing  bool     `json:"capturing"`
	ProxyType  string   `json:"proxyType"`
	Version    int      `json:"version"`
	CASha256   string   `json:"caSha256,omitempty"`
	CAHashFile string   `json:"caHashFile,omitempty"`
	IPs        []string `json:"ips,omitempty"`
}

type discoverReply struct {
	Qing       bool     `json:"qing"`
	Version    int      `json:"version"`
	Name       string   `json:"name"`
	ProxyPort  int      `json:"proxyPort"`
	UIPort     int      `json:"uiPort"`
	Capturing  bool     `json:"capturing"`
	ProxyType  string   `json:"proxyType"`
	CASha256   string   `json:"caSha256,omitempty"`
	CAHashFile string   `json:"caHashFile,omitempty"`
	IPs        []string `json:"ips,omitempty"`
}

// DiscoverDesktops 在局域网发 UDP 广播发现桌面端 qing，并额外探测 10.0.2.2（适配安卓模拟器宿主机）。
func DiscoverDesktops(timeout time.Duration) []DiscoveredDesktop {
	return DiscoverDesktopsWithProtect(timeout, nil)
}

// DiscoverDesktopsWithProtect 在 VPN 运行期间同样可穿透物理局域网网卡执行 UDP 广播发现与宿主机探测。
func DiscoverDesktopsWithProtect(timeout time.Duration, protectLanFD func(fd int) bool) []DiscoveredDesktop {
	if timeout <= 0 {
		timeout = 1200 * time.Millisecond
	}
	var (
		mu      sync.Mutex
		seen    = map[string]struct{}{}
		results []DiscoveredDesktop
	)
	addResult := func(d DiscoveredDesktop) {
		if d.Host == "" || d.ProxyPort <= 0 {
			return
		}
		key := net.JoinHostPort(d.Host, strconv.Itoa(d.ProxyPort))
		mu.Lock()
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			results = append(results, d)
		}
		mu.Unlock()
	}

	var wg sync.WaitGroup

	// 1. 局域网 UDP 广播探测（双轮间隔重发，抵御 Wi-Fi 广播丢包）
	wg.Add(1)
	go func() {
		defer wg.Done()
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
		if err != nil {
			return
		}
		defer conn.Close()
		protectRawUDPConn(conn, protectLanFD)

		probeBytes, _ := json.Marshal(discoverProbe{QingDiscover: 1})
		targets := broadcastTargets()
		sendAll := func() {
			for _, ip := range targets {
				_, _ = conn.WriteToUDP(probeBytes, &net.UDPAddr{IP: ip, Port: DiscoveryPort})
			}
		}
		sendAll()

		stopResend := make(chan struct{})
		defer close(stopResend)
		if timeout >= 500*time.Millisecond {
			go func() {
				timer := time.NewTimer(260 * time.Millisecond)
				defer timer.Stop()
				select {
				case <-timer.C:
					sendAll()
				case <-stopResend:
				}
			}()
		}

		_ = conn.SetReadDeadline(time.Now().Add(timeout))
		buf := make([]byte, 4096)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				break
			}
			var rep discoverReply
			if err := json.Unmarshal(buf[:n], &rep); err != nil || !rep.Qing || rep.ProxyPort <= 0 {
				continue
			}
			host := from.IP.String()
			if rep.Name == "" {
				rep.Name = host
			}
			if rep.ProxyType == "" {
				rep.ProxyType = "http"
			}
			uiPort := rep.UIPort
			if uiPort <= 0 {
				uiPort = 9001
			}
			addResult(DiscoveredDesktop{
				Name:       rep.Name,
				Host:       host,
				ProxyPort:  rep.ProxyPort,
				UIPort:     uiPort,
				Capturing:  rep.Capturing,
				ProxyType:  rep.ProxyType,
				Version:    rep.Version,
				CASha256:   strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(rep.CASha256), ":", "")),
				CAHashFile: strings.TrimSpace(rep.CAHashFile),
				IPs:        rep.IPs,
			})
		}
	}()

	// 2. 模拟器宿主机快速探测（10.0.2.2:9001 / 9000 / 8888）
	wg.Add(1)
	go func() {
		defer wg.Done()
		probeTimeout := 450 * time.Millisecond
		if timeout < probeTimeout {
			probeTimeout = timeout
		}
		dialer := NewProtectedDialer(probeTimeout, nil, protectLanFD, true)
		for _, port := range []int{9001, 9000, 8888} {
			addr := net.JoinHostPort("10.0.2.2", strconv.Itoa(port))
			res, err := PingCollabWithDialer(addr, probeTimeout, dialer)
			if err == nil && res != nil && res.Qing {
				name := res.Name
				if name == "" {
					name = "本机电脑 (10.0.2.2)"
				}
				pPort := res.ProxyPort
				if pPort <= 0 {
					pPort = 9000
				}
				uiPort := res.UIPort
				if uiPort <= 0 {
					uiPort = 9001
				}
				addResult(DiscoveredDesktop{
					Name:       name,
					Host:       "10.0.2.2",
					ProxyPort:  pPort,
					UIPort:     uiPort,
					Capturing:  res.Capturing,
					ProxyType:  "http",
					Version:    res.Version,
					CASha256:   strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(res.CASha256), ":", "")),
					CAHashFile: strings.TrimSpace(res.CAHashFile),
					IPs:        res.IPs,
				})
				break
			}
		}
	}()

	wg.Wait()
	return results
}

func broadcastTargets() []net.IP {
	ips := []net.IP{net.IPv4bcast}
	ifaces, err := net.Interfaces()
	if err != nil {
		return ips
	}
	seen := map[string]struct{}{net.IPv4bcast.String(): {}}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		// 跳过本地 TUN 虚拟接口，避免向虚拟网段发无效广播。
		if strings.HasPrefix(strings.ToLower(iface.Name), "tun") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || len(ipNet.Mask) != 4 {
				continue
			}
			bcast := net.IPv4(
				ip4[0]|^ipNet.Mask[0],
				ip4[1]|^ipNet.Mask[1],
				ip4[2]|^ipNet.Mask[2],
				ip4[3]|^ipNet.Mask[3],
			)
			if _, ok := seen[bcast.String()]; !ok {
				seen[bcast.String()] = struct{}{}
				ips = append(ips, bcast)
			}
		}
	}
	return ips
}
