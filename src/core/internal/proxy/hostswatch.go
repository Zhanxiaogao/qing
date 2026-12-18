package proxy

// hosts 变化 ⇒ 作废上游闲置连接。
//
// 解决什么问题
// ------------
// 用户报：「手机连 qing 抓包，电脑切换环境后手机和电脑都没有被正确指向新的 hosts」。
//
// 根因（红灯见 upstream_staleconn_test.go）：
// http.Transport 的连接池按 **URL 的 host:port** 作 key，**不按实际拨到哪**。
// 于是同一域名换了地址（改 hosts / 改地址映射 / 切环境）之后，
// `queueForIdleConn` 仍会取到上一次那条 TCP 连接 ⇒ 请求打到旧目标，
// **压根不重新解析 DNS**。
//
// 这个坑项目里早有记载 —— proxy.go 的 SetUpstreamProxy 里就写着
// 「关闭闲置连接，确保新配置立即生效（旧连接可能直连到了目标）」，
// 但那处只在**改上游代理**时触发；改 hosts 时 qing 不知道，所以没清。
//
// 为什么用「定时看 mtime」而不是挂在请求入口
// ------------------------------------------
// 上游 RoundTrip 分散在 6 处（proxy.go ×4 / h2.go / replay.go），
// 其中 h2.go 那条是 MITM 内层请求、**不经过 handle** ⇒
// 挂在请求入口会漏掉 HTTPS 解密流量（恰恰是最常见的一条）。
// 起一个 goroutine 统一清闲置连接，一个挂钩就覆盖全部 6 条路径。
//
// 开销：每 interval 一次 os.Stat（微秒级，无网络、无端口、不改任何系统状态）。
// 默认 2 秒一次，纯粹 stat 一个文件；没变化就什么都不做。
//
// ⚠ 只读监视，**绝不修改 hosts 文件**；也不碰 DNS 缓存 / 系统代理 / 注册表。
//
// 边界（已知，不是缺陷）
// --------------------
// ① 只覆盖「改 hosts」这种切环境方式。换 DNS 服务器 / 换网卡 / 切 VPN 不覆盖。
// ② 只清**空闲**连接。正在被使用的连接会活到它自己空闲为止
// （正在飞的请求照旧发到旧目标，这是 TCP 的必然，无法避免）。
// ③ 清完之后 qing 会重新解析 —— 若 Windows DNS Client 缓存也存了 hosts
// 的解析结果，重新解析可能仍拿到旧 IP。**这一层未验证**
// （验证要动系统 DNS，用户明确禁止）。若清了连接仍指向旧的，问题在这一层。

import (
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// hostsWatchDefaultInterval 是默认的检查间隔。
// 取 2 秒：切环境是低频手工动作，2 秒内的延迟人感知不到；
// 再快只是白做 stat，再慢会让「切完立刻抓」时心里没底。
const hostsWatchDefaultInterval = 2 * time.Second

// defaultHostsPath 返回系统 hosts 文件路径（Windows）。
// 用 %SystemRoot% 而不是写死 C:\Windows —— 系统盘未必是 C。
// 找不到就返回空串（调用方当作「不监视」处理）。
func defaultHostsPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = os.Getenv("windir")
	}
	if root == "" {
		return ""
	}
	return filepath.Join(root, "System32", "drivers", "etc", "hosts")
}

// hostsWatch 是一次监视的运行时状态。
type hostsWatch struct {
	path     string
	interval time.Duration
	stop     chan struct{}
	once     sync.Once
}

// StartHostsWatch 启动「hosts 文件 mtime 变化 ⇒ 清上游闲置连接」的监视。
//
// path 传空串 = 用系统 hosts（defaultHostsPath）；interval 传 0 = 用默认 2 秒。
// 幂等：重复调用不会起第二个 goroutine（先停旧的再起新的）。
// 只读监视，不改任何系统状态；Server.Shutdown 会自动停掉它。
func (s *Server) StartHostsWatch(path string, interval time.Duration) {
	if path == "" {
		path = defaultHostsPath()
	}
	if path == "" {
		return // 找不到 hosts 路径 ⇒ 不监视（不影响其它功能）
	}
	if interval <= 0 {
		interval = hostsWatchDefaultInterval
	}

	s.hostsWatchMu.Lock()
	if s.hostsWatch != nil {
		old := s.hostsWatch
		s.hostsWatch = nil
		s.hostsWatchMu.Unlock()
		old.stopOnce()
	} else {
		s.hostsWatchMu.Unlock()
	}

	w := &hostsWatch{path: path, interval: interval, stop: make(chan struct{})}

	// 起始基线：先记一次当前 mtime 与本机网络接口指纹，之后才把「变化」当作触发条件。
	// 否则第一次 tick 就会误判成「刚变过」而白清一次。
	var last int64
	if st, err := os.Stat(path); err == nil {
		last = st.ModTime().UnixNano()
	}
	lastNet := netInterfacesFingerprint()

	s.hostsWatchMu.Lock()
	s.hostsWatch = w
	s.hostsWatchMu.Unlock()

	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		netTick := 0
		for {
			select {
			case <-w.stop:
				return
			case <-t.C:
				cleared := false
				if st, err := os.Stat(path); err == nil {
					mt := st.ModTime().UnixNano()
					if last != 0 && mt != last {
						s.closeIdleUpstreams()
						cleared = true
						log.Printf("hosts 文件已变化（%s）⇒ 已作废上游闲置连接，"+
							"后续请求会重新解析到新地址", path)
					}
					last = mt
				}
				// 监测网卡 / TUN 虚拟网卡启停或 IP 切换：VPN/TUN 重建后连接池里绑定旧出口的
				// 空闲连接会变成黑洞（发送后等待 TCP 重传约 21s 超时），需立即作废清池。
				// GetAdaptersAddresses 开销较高，按每 5 个 tick（默认 10s）检查一次即可覆盖切网场景。
				netTick++
				if netTick >= 5 {
					netTick = 0
					if curNet := netInterfacesFingerprint(); curNet != "" && lastNet != "" && curNet != lastNet {
						if !cleared {
							s.closeIdleUpstreams()
						}
						log.Printf("检测到本机网络接口/IP 变化 ⇒ 已作废上游闲置连接，避免复用失效出口")
						lastNet = curNet
					} else if curNet != "" && lastNet == "" {
						lastNet = curNet
					}
				}
			}
		}
	}()
	log.Printf("hosts 与网络接口监视已启动：%s（每 %s 查一次）", path, interval)
}

// netInterfacesFingerprint 生成本机活跃网卡与非环回 IP 的有序指纹。
// 纯只读查询，用于感知 Wi-Fi 切换或 TUN/VPN 虚拟网卡启停重建。
func netInterfacesFingerprint() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	items := make([]string, 0, len(ifaces)*2)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			items = append(items, iface.Name+"="+a.String())
		}
	}
	sort.Strings(items)
	return strings.Join(items, "|")
}

// StopHostsWatch 停止 hosts 监视。幂等，可在任何时机调用（含从未启动过）。
func (s *Server) StopHostsWatch() {
	s.hostsWatchMu.Lock()
	w := s.hostsWatch
	s.hostsWatch = nil
	s.hostsWatchMu.Unlock()
	if w != nil {
		w.stopOnce()
	}
}

// stopOnce 关闭 stop 通道，保证只关一次（重复 Stop 不会 panic）。
func (w *hostsWatch) stopOnce() {
	w.once.Do(func() {
		if w.stop != nil {
			close(w.stop)
		}
	})
}
