package proxy

// 隧道主流程。
//
// 背景：MITM / 明文解析 / 降级盲转发的逻辑原先内联在 handleConnect 里，
// 只有 HTTP 代理的 CONNECT 能用。SOCKS5/4 只能自己做「Dial + 双向 io.Copy」，
// 于是「SOCKS5 抓不到明文」成了硬伤。
//
// 本文件把「隧道建立之后」的整条流水线抽出来：
//
// 本地地址 → 盲转发（不记录）
// 网关绕行 → 盲转发（不留痕）
// 关闭自动解密/跳过域名 → 盲转发（记录隧道行）
// peek 首包：
// TLS ClientHello → 动态签发证书 → TLS 握手 → h2 / h1 请求循环
// 明文 HTTP → 解析请求 → 与 HTTP 代理同一条处理链
// 其它/空 → 裸 TCP 透传（记录 TCP 会话 + 前 64KB Hex）
//
// HTTP 代理与 SOCKS4/5 共用它，避免两边行为漂移。

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TunnelDecision 是「隧道建立前」的策略判定结果。
// Block 时调用方必须回协议自己的拒绝码（HTTP 403 / SOCKS5 0x02 / SOCKS4 0x5B）。
type TunnelDecision struct {
	Block    bool
	Bypass   bool
	Gateway  bool // true = 网关 L4 屏蔽；false = A13 拦截名单
	Reason   string
	LocalApp string // 预解析的本机发起进程名（复用到 ServeTunnel，避免重复查表）
}

// tunnelOpt 把「这条隧道来自哪种代理协议」带进后续的 Flow 构造。
// 用可选参数（而非改所有既有签名）是为了不破坏 proxy 包内十几处测试调用。
type tunnelOpt struct {
	proxyProto string
	port       int
	// pre 是「隧道建立前就已经拨好的目标连接」。
	// 只有需要直连目标的分支（盲转发 / 裸 TCP）会用它；MITM 与明文解析用不上，
	// 由 ServeTunnel 负责关闭，避免泄漏。
	pre net.Conn
	// banner 是并发嗅探时**已经从上游读走**的字节（服务端先说话）。
	// 凡是复用 pre 这条连接的分支，都必须先把它写给客户端，否则客户端永远等不到问候语。
	banner []byte
	// sni 是客户端 ClientHello 里解析出的 SNI（可能为空）。
	//
	// ：为什么要一路带下去 —— CONNECT 目标常常是 IP 字面量
	// （SocksDroid/tun2socks 在手机本地解析 DNS，没有 fake-ip，见 socksdroid README），
	// 而 Go 的 Transport 用 URL 的 hostname 当上游 SNI 与证书校验名。
	// 拿 IP 去校验真实站点证书必然失败（x509: ... doesn't contain any IP SANs ⇒ 502），
	// 但真实域名其实就在这条 SNI 里。所以嗅探出的 SNI 必须传到转发层，不能只用来签叶子证书。
	sni string
	// bypassStatus 非空时覆盖盲转发会话的默认状态文案（如「未解密（自动绕行）」），不标红错误。
	bypassStatus string
	// pkg 是外层 CONNECT 上报的远端应用包名（X-Qing-App-Package，绑定整条隧道）。
	pkg string
	// localApp 是入口处为本机连接预解析的进程名，避免握手失败/超时/断连后端口已从 TCP 表消失而丢失应用名。
	localApp string
	// clientAddr 是客户端远端地址（ip:port），供非 MITM 隧道与盲转发按设备匹配 Hosts。
	clientAddr string
	// onFirstReq 在 H2 隧道收到首条请求时立刻触发，用于即时写入成功解密免疫。
	onFirstReq func()
}

// dialBranch 返回本分支要用的上游连接：优先复用预建连接，否则现拨。
//
// 复用是「先拨号」这笔开销的对价：SOCKS 为了能回正确的失败码必须先连上游，
// 拨出来的这条连接如果只用来探活就浪费了一次握手，所以盲转发 / 裸 TCP 直接接着用。
func (s *Server) dialBranch(opt tunnelOpt, target string) (net.Conn, error) {
	if opt.pre != nil {
		return opt.pre, nil
	}
	return s.dialTargetTimeoutForClient(target, opt.clientAddr)
}

func (o tunnelOpt) proto(def string) string {
	p := strings.TrimSpace(o.proxyProto)
	// 「socks4/socks5」是真实代理协议，原样展示；
	// HTTP 代理的 CONNECT 隧道内部仍是 https/http，按各路径的默认值走。
	if strings.HasPrefix(p, "socks") {
		return p
	}
	return def
}

func (o tunnelOpt) portOr(def int) int {
	if o.port > 0 {
		return o.port
	}
	return def
}

// targetHostPort 把 host / port 归一化成 "host:port"（host 已带端口时原样返回）。
func targetHostPort(host string, port int) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	if port <= 0 {
		port = 443
	}
	return net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
}

// looksLikeHTTP 判断 peek 到的首包是否像一个 HTTP/1.x 请求行。
//
// peekClientHello 只读 5 字节，所以这里只匹配「5 字节内能确定」的方法前缀。
// 匹配不上的（SSH/MySQL/Redis/自研二进制）一律走裸 TCP 透传 ——
// 绝不能再像旧实现那样把它们塞进 http.ReadRequest / tls.Handshake 里等死。
func looksLikeHTTP(pre []byte) bool {
	if len(pre) < 3 {
		return false
	}
	s := string(pre)
	for _, m := range []string{"GET ", "POST ", "HEAD ", "PUT ", "DELE", "OPTI", "TRAC", "PATCH", "CONN"} {
		if strings.HasPrefix(s, m) {
			return true
		}
	}
	return false
}

// TunnelPreflight 在「隧道建立成功应答」之前做 A13 拦截名单 + 网关 L4 判定。
//
// 为什么必须在成功应答之前：HTTP 是先 200 再 403 会让客户端把 403 当成隧道内数据；
// SOCKS 同理（先回 0x00 再断开，客户端只会看到连接被重置）。
func (s *Server) TunnelPreflight(host, clientAddr, pkg, proxyProto string) TunnelDecision {
	return s.TunnelPreflightWithLocalApp(host, clientAddr, pkg, "", proxyProto)
}

// TunnelPreflightWithLocalApp 在 TunnelPreflight 基础上允许调用方直接传入已解析的本机进程名
// （Windows 透明 TUN 场景下 clientConn 是 gVisor 虚拟连接，无法通过 clientAddr 反查 TCP 表）。
func (s *Server) TunnelPreflightWithLocalApp(host, clientAddr, pkg, localApp, proxyProto string) TunnelDecision {
	if s.shouldBypassLocal(host, 443) {
		return TunnelDecision{}
	}
	if localApp == "" && pkg == "" && clientAddr != "" {
		localApp = resolveLocalApp(clientAddr)
	}
	protocol := "HTTP/1.1"
	if strings.HasPrefix(proxyProto, "socks") {
		protocol = "SOCKS5"
		if strings.EqualFold(proxyProto, "socks4") || strings.EqualFold(proxyProto, "socks4a") {
			protocol = "SOCKS4"
		}
	}
	if blocked, why, explicit := s.ShouldBlockHostExForClient(host, localApp, pkg); blocked {
		diagLog("GATE-BLOCK", "connect host=%s reason=%s proto=%s", host, why, proxyProto)
		if explicit {
			s.publishGateBlock(gateBlock{
				Method:     http.MethodConnect,
				Host:       host,
				URL:        host,
				ClientAddr: clientAddr,
				Package:    pkg,
				LocalApp:   localApp,
				Protocol:   protocol,
				ProxyProto: proxyProto,
				Reason:     why,
			})
		}
		return TunnelDecision{Block: true, Reason: why, LocalApp: localApp}
	}
	gw := s.GatewayL4DecisionForClient(host, localApp, pkg)
	if gw.Block {
		diagLog("GATEWAY-L4", "block host=%s app=%q pkg=%q entry=%q proto=%s", host, localApp, pkg, gw.EntryName, proxyProto)
		reason := "网关屏蔽（L4）" // i18n-ignore: internal gateway block reason
		if gw.EntryName != "" {
			reason = "网关屏蔽（L4）：" + gw.EntryName // i18n-ignore: internal gateway block reason
		}
		if gw.ShowInList {
			s.publishGateBlock(gateBlock{
				Method:     http.MethodConnect,
				Host:       host,
				URL:        host,
				ClientAddr: clientAddr,
				Package:    pkg,
				LocalApp:   localApp,
				Protocol:   protocol,
				ProxyProto: proxyProto,
				Reason:     reason,
			})
		}
		return TunnelDecision{Block: true, Reason: reason, Gateway: true, LocalApp: localApp}
	}
	if gw.Bypass {
		return TunnelDecision{Bypass: true, LocalApp: localApp}
	}
	return TunnelDecision{LocalApp: localApp}
}

// SOCKSPreflight 是 socks5.TunnelHandler 的实现：SOCKS 侧在建连前调用。
func (s *Server) SOCKSPreflight(host, clientAddr, proxyProto string) (block, bypass bool, reason string) {
	d := s.TunnelPreflight(host, clientAddr, "", proxyProto)
	return d.Block, d.Bypass, d.Reason
}

// ServeSOCKSTunnel 是 socks5.TunnelHandler 的实现：SOCKS 已回成功应答后接管连接。
//
// pre 是 SOCKS 侧「先拨号」那条已经连上的目标连接。
func (s *Server) ServeSOCKSTunnel(conn net.Conn, pre net.Conn, host string, port int, proxyProto string, bypass bool) {
	s.ServeTunnel(conn, host, port, "", proxyProto, bypass, pre)
}

// DialSOCKSTarget 是 socks5.TunnelHandler 的实现：回成功应答之前拨号目标。
//
// 走 dialTargetTimeoutForClient 而不是裸 net.Dial：设备 Hosts、二级代理（HTTP CONNECT / SOCKS5）与
// 「允许/绕行」规则对 SOCKS 侧同样要生效，否则配了上游代理或设备 Hosts 时 SOCKS 流量会偏离策略。
func (s *Server) DialSOCKSTarget(host string, port int, clientAddr string) (net.Conn, error) {
	return s.dialTargetTimeoutForClient(targetHostPort(host, port), clientAddr)
}

// ServeTunnel 接管一条已经建立成功的隧道（HTTP CONNECT 已回 200 / SOCKS 已回成功）。
//
// host 可带端口；port 用于 host 不带端口时补默认端口，并写进 Flow.ServerPort。
// preConn 可选：SOCKS 侧「先拨号」时把已连上的目标连接传进来（HTTP CONNECT 不传）。
func (s *Server) ServeTunnel(clientConn net.Conn, host string, port int, pkg, proxyProto string, bypass bool, preConn ...net.Conn) {
	s.serveTunnelWithLocalApp(clientConn, host, port, pkg, proxyProto, bypass, "", preConn...)
}

// ServeTunnelWithLocalApp 供桌面端透明 TUN 桥接传入已反查的本机进程名，
// 避免与移动端应用包名（pkg）混用而破坏桌面端图标展示与按应用网关规则。
func (s *Server) ServeTunnelWithLocalApp(clientConn net.Conn, host string, port int, pkg, localApp, proxyProto string, bypass bool, preConn ...net.Conn) {
	s.serveTunnelWithLocalApp(clientConn, host, port, pkg, proxyProto, bypass, localApp, preConn...)
}

func (s *Server) serveTunnelWithLocalApp(clientConn net.Conn, host string, port int, pkg, proxyProto string, bypass bool, localApp string, preConn ...net.Conn) {
	target := targetHostPort(host, port)
	var pre net.Conn
	if len(preConn) > 0 {
		pre = preConn[0]
	}
	if target == "" {
		if pre != nil {
			_ = pre.Close()
		}
		return
	}
	clientAddr := remoteAddrString(clientConn)
	if pkg == "" && localApp == "" {
		localApp = resolveLocalApp(clientAddr)
	}
	opt := tunnelOpt{proxyProto: proxyProto, port: port, pre: pre, pkg: pkg, localApp: localApp, clientAddr: clientAddr}

	// 预建连接的归属：用到它的分支由那个分支关闭；没有分支用它时在这里兜底关闭。
	// 少了这个兜底，MITM / 明文解析路径（用不上预建连接）会漏一条 fd。
	preTaken := false
	defer func() {
		if pre != nil && !preTaken {
			_ = pre.Close()
		}
	}()

	// 网关 · L4 绕行：不尝试 MITM、不解密、不进列表，直接盲转发。
	if bypass {
		diagLog("BRANCH-1a", "gateway-l4-bypass->blindTunnel host=%s action=%s", target, proxyProto)
		preTaken = true
		s.blindTunnelSilent(clientConn, target, "", opt)
		return
	}

	// 自身端口（或开启跳过本机回环时）：HTTP 代理直接盲转发，不解密、不记录（避免自环与 UI 污染）。
	// SOCKS 侧仅豁免自身端口（用户可能抓本机开发服务，且界面自身不走 SOCKS）。
	if (s.shouldBypassLocal(target, opt.portOr(443)) && !strings.HasPrefix(proxyProto, "socks")) ||
		s.isSelfLocalTarget(target, opt.portOr(443)) {
		diagLog("BRANCH-1", "local-host->blindTunnel host=%s proto=%s", target, proxyProto)
		preTaken = true
		s.blindTunnel(clientConn, target, "", opt)
		return
	}

	// 若关闭了自动解密，直接盲转发（只保证连通，不解析内容）
	if !s.autoDecrypt.Load() {
		diagLog("BRANCH-2", "autoDecrypt-off->blindTunnel host=%s proto=%s", target, proxyProto)
		preTaken = true
		s.blindTunnel(clientConn, target, "", opt)
		return
	}

	// A2：命中「跳过解密」列表的域名根本不尝试 MITM。
	if !s.ShouldDecrypt(target) {
		diagLog("BRANCH-2a", "ignore-hosts->blindTunnel host=%s proto=%s", target, proxyProto)
		preTaken = true
		s.blindTunnel(clientConn, target, "", opt)
		return
	}

	// 自动绕行快路径：CONNECT 目标本身是非 IP 域名且已命中临时绕行表时，
	// 直接盲转发跳过首包嗅探，避免额外等待 ClientHello 带来的首包延迟。
	// 查询按「设备 + 域名」：同一域名在不同客户端上的证书记忆互不影响。
	targetHost := stripPort(target)
	// 只有开了自动绕行才解析设备：解析会登记设备并触发 ARP 探测，关掉功能时不该有这层副作用。
	abDevID := ""
	if s.AutoBypassEnabled() {
		abDevID = s.autoBypassDeviceID(clientIPOfAddr(remoteAddrString(clientConn)))
	}
	if targetHost != "" && net.ParseIP(targetHost) == nil && s.AutoBypassEnabled() && !s.IsExplicitlyIncludedHost(targetHost) {
		if entry, ok := s.IsAutoBypassedDevice(abDevID, targetHost); ok {
			diagLog("BRANCH-2c-pre", "auto-bypass(target)->blindTunnel host=%s matched=%q bypassCount=%d proto=%s",
				target, entry.Host, entry.BypassCount, proxyProto)
			preTaken = true
			o := opt
			o.bypassStatus = "未解密（自动绕行）"
			s.blindTunnel(clientConn, target, "", o)
			return
		}
	}

	// 嗅探：TLS / 明文 HTTP / 服务端先说话 / 其它。
	// 有预建连接时多盯一个信号（上游 banner），banner-first 协议不再白等 peekTimeout。
	var (
		clientPre []byte
		sni       string
		banner    []byte
	)
	if pre != nil {
		clientPre, sni, banner = sniffTunnel(clientConn, pre, target)
	} else {
		clientPre, sni = peekClientHello(clientConn, target)
	}
	diagLog("PEEK", "host=%s sni=%q preLen=%d bannerLen=%d proto=%s", target, sni, len(clientPre), len(banner), proxyProto)

	// A2：按 SNI 再判一次。已读字节必须原样回放给上游。
	// banner（客户端先说话时也可能已经读到上游字节）同样要带走 —— 这条分支会复用 pre。
	if sni != "" && !s.ShouldDecrypt(sni) {
		diagLog("BRANCH-2b", "ignore-hosts(sni)->blindTunnel host=%s sni=%q", target, sni)
		preTaken = true
		o := opt
		o.banner = banner
		s.blindTunnelWithPrefix(clientConn, target, sni, clientPre, "", false, o)
		return
	}

	// 自动绕行：历史已被客户端拒认或连续握手失败的域名直接盲转发直通，避免三方客户端反复重试失败。
	checkHost := sni
	if checkHost == "" {
		checkHost = stripPort(target)
	}
	if len(clientPre) > 0 && clientPre[0] == 0x16 && s.AutoBypassEnabled() && !s.IsExplicitlyIncludedHost(checkHost) {
		if entry, ok := s.IsAutoBypassedDevice(abDevID, checkHost); ok {
			diagLog("BRANCH-2c", "auto-bypass->blindTunnelWithPrefix host=%s sni=%q bypassCount=%d",
				target, sni, entry.BypassCount)
			preTaken = true
			o := opt
			o.banner = banner
			o.bypassStatus = "未解密（自动绕行）"
			s.blindTunnelWithPrefix(clientConn, target, sni, clientPre, "", false, o)
			return
		}
	}

	// 服务端先说话（banner 已读到）/ 空首包 / 非 TLS 非 HTTP：裸 TCP。
	// 空首包是旧实现会继续 tls.Handshake 双方互等的场景；banner 是这次新加的早退信号。
	// 客户端说了话就按它的首字节分流；只有客户端沉默时 banner 才是决定性信号。
	// （客户端先说话 + 上游也吐了字节：banner 属于即将被丢弃/复用的预建连接 ——
	// MITM/明文分支直接丢，裸 TCP 分支会补发。）
	if len(clientPre) == 0 || (clientPre[0] != 0x16 && !looksLikeHTTP(clientPre) && !looksLikeH2C(clientPre)) {
		diagLog("RAW-TCP", "host=%s firstByte=%v preLen=%d bannerLen=%d -> rawTunnel",
			target, firstByteOf(clientPre), len(clientPre), len(banner))
		preTaken = true
		s.rawTunnelWithPrefix(clientConn, target, clientPre, banner, pkg, opt)
		return
	}

	// 走到这里说明要用 MITM / 明文解析：预建连接帮不上忙（上游由 transport 另建）。
	// 立刻关掉，既避免后面的降级盲转发误用它，也早一点释放 fd。
	opt.pre = nil
	// ：把嗅探到的 SNI 带进转发层（见 tunnelOpt.sni 的说明）。
	opt.sni = sni
	if pre != nil {
		_ = pre.Close()
		pre = nil
	}

	// 隧道内是明文 HTTP/2（h2c Prior Knowledge，如明文 gRPC over CONNECT/SOCKS）。
	if looksLikeH2C(clientPre) {
		diagLog("H2C-TUNNEL", "host=%s -> serveH2CTunnel", target)
		s.serveH2CTunnel(clientConn, target, clientPre, pkg, opt)
		return
	}

	// 隧道内是明文 HTTP（典型：Clash Meta 的 HTTP outbound 转发 ws）。
	if clientPre[0] != 0x16 {
		diagLog("PLAIN-TUNNEL", "host=%s firstByte=0x%02x ->handlePlainTunnel", target, clientPre[0])
		s.handlePlainTunnel(clientConn, target, clientPre, pkg, opt)
		return
	}

	s.prefixedMITM(clientConn, target, clientPre, sni, pkg, opt)
}

func firstByteOf(b []byte) string {
	if len(b) == 0 {
		return "-"
	}
	return fmt.Sprintf("0x%02x", b[0])
}

// sniffTunnel 在「目标连接已经建好」时判定这条隧道的类型。
//
// 与 peekClientHello 的区别：**两端并发**盯着 —— 客户端首包 vs 上游 banner。
//
// 为什么必须并发（而不是「先等客户端 N 毫秒，再问上游」）：
// - banner-first 的协议（MySQL / SMTP / SSH / FTP control，含 vsftpd 反解、sshd UseDNS
// 这类几十毫秒~1.9s 才发问候的实现）客户端在收到 banner 前一个字节都不发；
// - 慢首包的客户端（手机/弱网）又要等到自己的 ClientHello 才该继续；
// - 串行窗口方案只能照顾一头，另一头必然多等一个超时。并发后谁先有数据谁决定分支。
//
// 取消方式：给对方设一个「已经过期」的读 deadline，再等它的 goroutine 交回**已读字节**。
// 已读字节必须带出去：客户端已读的要回放给上游，上游已读的要先写给客户端。
func sniffTunnel(clientConn, upstream net.Conn, target string) (clientPre []byte, sni string, banner []byte) {
	budget := time.Now().Add(peekTimeout)

	// deadline 由这里统一掌管（见 peekClientHelloUntil 的说明）：
	// 两个 goroutine 都只管读，取消 = 把对应连接的死线设成过去。
	_ = clientConn.SetReadDeadline(budget)
	_ = upstream.SetReadDeadline(budget)

	type peekRes struct {
		pre []byte
		sni string
	}
	clientCh := make(chan peekRes, 1)
	go func() {
		cp, s := peekClientHelloUntil(clientConn, target)
		clientCh <- peekRes{pre: cp, sni: s}
	}()
	bannerCh := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 2048)
		n, _ := upstream.Read(buf)
		if n > 0 {
			bannerCh <- buf[:n]
			return
		}
		bannerCh <- nil
	}()

	// 取消 = 让对方的阻塞读立刻超时返回（它一定会把已读字节交回来）。
	cancelClient := func() { _ = clientConn.SetReadDeadline(time.Now().Add(-time.Second)) }
	cancelBanner := func() { _ = upstream.SetReadDeadline(time.Now().Add(-time.Second)) }

	defer func() {
		_ = clientConn.SetReadDeadline(time.Time{})
		_ = upstream.SetReadDeadline(time.Time{})
	}()

	select {
	case r := <-clientCh:
		// 客户端先说话：通常都走 TLS/明文分支，预建连接会被丢弃；
		// 但若最终走裸 TCP，banner 探测已读到的字节必须补发给客户端。
		cancelBanner()
		b := <-bannerCh
		return r.pre, r.sni, b
	case b := <-bannerCh:
		// 上游先说话（或双方沉默到 budget，b 为 nil）：收掉客户端探测。
		cancelClient()
		r := <-clientCh
		return r.pre, r.sni, b
	}
}

// prefixedMITM 在一条 TLS 隧道上做中间人解密。
func (s *Server) prefixedMITM(clientConn net.Conn, target string, pre []byte, sni, pkg string, opt tunnelOpt) {
	enableTCPNoDelay(clientConn)
	prefixed := &prefixConn{Conn: clientConn, prefix: pre, record: true}

	// 方案 C：先取上游真实证书（带缓存），复制其 Subject/SAN 再签。
	leafHost := sni
	if leafHost == "" {
		leafHost = stripPort(target)
	}
	var upstream *x509.Certificate
	if needUpstreamCert(leafHost) {
		upstream = s.upstreamCertFor(target, leafHost)
	}
	leaf, err := s.certMgr.LeafCertWithUpstream(leafHost, upstream)
	if err != nil {
		reason := "MITM 失败：签发叶子证书失败（" + err.Error() + "）"
		diagLog("BRANCH-3", "leaffail->blindTunnel host=%s sni=%q err=%v", target, sni, err)
		s.blindTunnelWithPrefix(clientConn, target, sni, pre, reason, false, opt)
		return
	}
	tlsCfg := &tls.Config{Certificates: []tls.Certificate{*leaf}}
	if s.allowLegacyTLS.Load() {
		tlsCfg.MinVersion = tls.VersionTLS10
	}
	if s.http2Enabled.Load() {
		tlsCfg.NextProtos = []string{"h2", "http/1.1"}
	}
	tlsClient := tls.Server(prefixed, tlsCfg)

	// ：握手必须有上限。客户端发了 0x16 但后续字节卡住时，
	// 旧实现会永久占住 goroutine/fd。
	_ = tlsClient.SetDeadline(time.Now().Add(10 * time.Second))
	herr := tlsClient.Handshake()
	_ = tlsClient.SetDeadline(time.Time{})
	handshakeAt := time.Now()
	clientAddr := ""
	if ra := clientConn.RemoteAddr(); ra != nil {
		clientAddr = ra.String()
	}
	// 自动绕行按「设备 + 域名」记忆：先解析一次，握手失败与成功两条路径共用。
	// 仅在功能开启时解析，避免关掉自动绕行后仍产生设备登记副作用。
	abClientIP := clientIPOfAddr(clientAddr)
	abDevID := ""
	if s.AutoBypassEnabled() {
		abDevID = s.autoBypassDeviceID(abClientIP)
	}
	if herr != nil {
		// 服务端已发出 ServerHello 与伪造证书，再向真实上游回放已读字节无法恢复已破坏的 TLS 状态机。
		// 明确证书告警第 1 次即入表；其余握手失败只有排除超时/主动关闭后才计一次「静默断连」，
		// 短窗内累计到阈值才入表 —— 单次弱网抖动绝不把域名长期盲转发。
		certReject := isCertRejectionErr(herr)
		added := false
		strike := false
		if s.AutoBypassEnabled() {
			switch {
			case certReject:
				added = s.RecordTLSFailureForClient(abDevID, abClientIP, leafHost, herr, true)
			case s.AutoBypassSilentPinEnabled() && isSilentHandshakeStrikeErr(herr):
				strike = true
				added = s.RecordTLSFailureForClient(abDevID, abClientIP, leafHost, herr, false)
			}
		}
		var reason string
		switch {
		case certReject && added:
			reason = "TLS 证书被客户端拒认，已加入临时绕行（后续重试将直通）"
		case certReject:
			reason = "TLS 证书被客户端拒认"
		case strike && added:
			reason = "TLS 握手反复被客户端中断，已加入临时绕行（疑似证书固定，后续重试将直通）"
		default:
			reason = "TLS 握手失败：" + herr.Error()
		}
		if shouldLogTLSHandshakeFail(abClientIP, leafHost) {
			diagLog("BRANCH-4", "handshake-fail->close host=%s sni=%q leaf=%q dev=%q certReject=%v strike=%v autoBypassAdded=%v err=%v",
				target, sni, leafHost, abDevID, certReject, strike, added, herr)
		}
		s.openFailFlowOpt(clientAddr, target, sni, reason, opt)
		_ = clientConn.Close()
		return
	}
	defer tlsClient.Close()
	// 握手已成功 ⇒ 不会再回放，立刻停止记录 extras（否则整条连接的上传字节永久驻留）。
	prefixed.stopRecording()

	diagLog("MITM-OK", "host=%s sni=%q proto=%s", target, sni, opt.proxyProto)
	if s.clientTLS != nil {
		if ra := clientConn.RemoteAddr(); ra != nil {
			s.clientTLS.store(ra.String(), tlsInfoFromClientConn(tlsClient))
		}
	}
	if ra := tlsClient.RemoteAddr(); ra != nil {
		clientAddr = ra.String()
	}
	if proto := tlsClient.ConnectionState().NegotiatedProtocol; proto == "h2" {
		errConn := &readErrConn{Conn: tlsClient}
		h2Opt := opt
		h2Opt.onFirstReq = func() {
			devID := abDevID
			if devID == "" && s.AutoBypassEnabled() {
				devID = s.autoBypassDeviceID(abClientIP)
			}
			s.RecordMITMSuccess(devID, leafHost)
		}
		if s.serveH2Tunnel(errConn, target, pkg, h2Opt) {
			s.RecordMITMSuccess(abDevID, leafHost)
		} else {
			hasAppData := errConn.BytesRead() > 0
			if hasAppData {
				// 收到过解密后的应用层字节（如 H2 Preface / SETTINGS）说明客户端已信任证书。
				s.RecordMITMSuccess(abDevID, leafHost)
			}
			reason := s.recordNoRequestAutoBypass(abDevID, clientIPOfAddr(clientAddr), leafHost, errConn.FirstReadErr(), true,
				time.Since(handshakeAt) < autoBypassQuickCloseWindow, hasAppData)
			s.publishNoRequestTunnelOpt(clientAddr, target, sni, reason, opt)
		}
		return
	}

	handled := false
	var firstReadErr error
	errConn := &readErrConn{Conn: tlsClient}
	pr := &prependReader{r: errConn}
	reader := bufio.NewReader(pr)
	for {
		_ = tlsClient.SetReadDeadline(time.Now().Add(h2IdleTimeout))
		req, reqOrder, err := readHTTP1RequestOrdered(reader, pr)
		if err != nil {
			if !handled {
				firstReadErr = err
			}
			break
		}
		_ = tlsClient.SetReadDeadline(time.Time{})
		if !handled {
			// 首条请求解析成功 ⇒ 证书被信任：本次运行全程免疫静默断连。
			s.RecordMITMSuccess(abDevID, leafHost)
		}
		handled = true
		if len(reqOrder) > 0 {
			req = req.WithContext(withReqHeaderOrder(req.Context(), reqOrder))
		}
		s.handleMITMRequest(tlsClient, req, target, reader, pkg, opt)
		if req.Close || strings.EqualFold(req.Header.Get("Connection"), "close") {
			break
		}
	}
	if !handled {
		hasAppData := errConn.BytesRead() > 0
		if hasAppData {
			s.RecordMITMSuccess(abDevID, leafHost)
		}
		reason := s.recordNoRequestAutoBypass(abDevID, clientIPOfAddr(clientAddr), leafHost, firstReadErr, false,
			time.Since(handshakeAt) < autoBypassQuickCloseWindow, hasAppData)
		s.publishNoRequestTunnelOpt(clientAddr, target, sni, reason, opt)
	}
}

// recordNoRequestAutoBypass 处理 TLS 建连成功但客户端未发任何 HTTP 请求的断连场景。
// 明确证书告警第 1 次即入表；其余断连只有「显式开启静默断连检测 + 握手后 500ms 内 + 0 应用层字节即断」
// 才计一次静默断连（需 3 个独立波次才入表）。
func (s *Server) recordNoRequestAutoBypass(devID, clientIP, leafHost string, readErr error, isH2, quickClose, hasAppData bool) string {
	protoLabel := "HTTP"
	if isH2 {
		protoLabel = "HTTP/2"
	}
	certReject := isTLS13NoReqCertReject(readErr)
	added := false
	strike := false
	if s.AutoBypassEnabled() {
		switch {
		case certReject:
			added = s.RecordTLSFailureForClient(devID, clientIP, leafHost, readErr, true)
		case s.AutoBypassSilentPinEnabled() && quickClose && !hasAppData && isSilentCloseErr(readErr):
			strike = true
			added = s.RecordTLSFailureForClient(devID, clientIP, leafHost, readErr, false)
		}
	}
	if added && certReject {
		return fmt.Sprintf("TLS 建连成功，但客户端未发送 %s 请求（证书被拒认，已加入临时绕行，后续重试将直通）", protoLabel)
	}
	if added && strike {
		return fmt.Sprintf("TLS 建连成功，但客户端未发送 %s 请求（连续中断，已加入临时绕行，后续重试将直通）", protoLabel)
	}
	return fmt.Sprintf("TLS 建连成功，但客户端未发送 %s 请求（连接已断开，未自动绕行）", protoLabel)
}

// ---- 裸 TCP 透传 + 实时消息流 + bodyspool 无上限落盘（Phase 4 F2/F3）----

type captureWriter struct {
	w     io.Writer
	buf   bytes.Buffer
	limit int
}

func (c *captureWriter) Write(p []byte) (int, error) {
	if c.limit > 0 && c.buf.Len() < c.limit {
		remain := c.limit - c.buf.Len()
		if remain > len(p) {
			remain = len(p)
		}
		c.buf.Write(p[:remain])
	}
	if c.w == nil {
		return len(p), nil
	}
	return c.w.Write(p)
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// tcpStreamTap 在转发字节时旁路写入 tcpSession（实时消息流 + 首包协议嗅探）与可选 bodyspool。
type tcpStreamTap struct {
	srv *Server
	f   *Flow
	dir string
	sp  *spoolWriter
}

func (t *tcpStreamTap) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if t.sp != nil {
		_, _ = t.sp.Write(p)
	}
	if t.f != nil && t.f.TCP != nil {
		if protoName, summary, detected := t.f.TCP.Append(t.dir, p); detected {
			t.srv.mu.Lock()
			t.f.Protocol = protoName
			t.f.AppProto = protoName
			if summary != "" {
				t.f.StatusText = summary
			}
			t.srv.mu.Unlock()
			t.srv.publish(t.f)
		}
	}
	return len(p), nil
}

// rawTunnelWithPrefix 透传非 HTTP 的 TCP，并记录实时 TCP 消息流（支持 bodyspool 完整落盘与首包协议嗅探）。
//
// prefix 是已从客户端读走的字节（需回放给上游）；banner 是已从上游读走的字节
// （服务端先说话时读到，需先写给客户端）。两者都可能为空。
func (s *Server) rawTunnelWithPrefix(clientConn net.Conn, target string, prefix, banner []byte, pkg string, opt tunnelOpt) {
	if opt.clientAddr == "" {
		opt.clientAddr = remoteAddrString(clientConn)
	}
	upstream, err := s.dialBranch(opt, target)
	if err != nil {
		clientAddr := ""
		if ra := clientConn.RemoteAddr(); ra != nil {
			clientAddr = ra.String()
		}
		s.openFailFlowOpt(clientAddr, target, "", "上游拨号失败："+err.Error(), opt)
		NoteUncaptured("UPSTREAM-DIAL-FAIL", "host=%s err=%v proto=%s", target, err, opt.proxyProto)
		return
	}
	defer upstream.Close()

	clientAddr := ""
	if ra := clientConn.RemoteAddr(); ra != nil {
		clientAddr = ra.String()
	}
	hostOnly, portStr, _ := net.SplitHostPort(target)
	port := opt.portOr(443)
	if v, cerr := strconv.Atoi(portStr); cerr == nil && v > 0 {
		port = v
	}
	start := time.Now()
	tcpSess := newTCPSession(port)
	f := &Flow{
		ID:         s.nextID(),
		Method:     http.MethodConnect,
		Scheme:     "tcp",
		Host:       hostOnly,
		Path:       "/",
		URL:        "tcp://" + target,
		StatusText: "原始 TCP",
		Time:       start,
		Protocol:   "TCP",
		ClientAddr: clientAddr,
		ProxyProto: opt.proxyProto,
		Source:     "qing",
		Tunnel:     true,
		ServerPort: port,
		StreamID:   1,
		ConnID:     s.connIDFor(clientAddr),
		ReqStartMs: start.UnixMilli(),
		TCP:        tcpSess,
	}
	f.setClientWithLocalApp(clientAddr, pkg, opt.localApp)
	s.publishStarted(f)

	var reqSpool, respSpool *spoolWriter
	if s.spool != nil {
		reqSpool = s.spool.open(reqKey(f.ID))
		respSpool = s.spool.open(f.ID)
	}

	upTap := &tcpStreamTap{srv: s, f: f, dir: "up", sp: reqSpool}
	downTap := &tcpStreamTap{srv: s, f: f, dir: "down", sp: respSpool}

	if len(prefix) > 0 {
		if _, werr := upstream.Write(prefix); werr != nil {
			tcpSess.Close()
			if reqSpool != nil {
				_, _, _, _ = reqSpool.Close()
			}
			if respSpool != nil {
				_, _, _, _ = respSpool.Close()
			}
			f.Error = werr.Error()
			f.Pending = false
			s.publish(f)
			return
		}
	}

	memCap := int(s.maxBodyCapture)
	if memCap <= 0 {
		memCap = rawTCPMemPreviewLimit
	}
	upCap := &captureWriter{limit: memCap}
	downCap := &captureWriter{limit: memCap}
	upCount := &countingWriter{w: io.MultiWriter(upstream, upCap, upTap)}
	downCount := &countingWriter{w: io.MultiWriter(clientConn, downCap, downTap)}
	if len(prefix) > 0 {
		upCount.n += int64(len(prefix))
		_, _ = upCap.Write(prefix)
		_, _ = upTap.Write(prefix)
	}
	// 服务端先说话：banner 已经从上游读走，必须先写给客户端，否则客户端永远等不到问候、
	// 而我们这边的 io.Copy 也不会再收到同样的字节（它们已经在内存里了）。
	if len(banner) > 0 {
		if _, werr := downCount.Write(banner); werr != nil {
			tcpSess.Close()
			if reqSpool != nil {
				_, _, _, _ = reqSpool.Close()
			}
			if respSpool != nil {
				_, _, _, _ = respSpool.Close()
			}
			f.Error = werr.Error()
			f.Pending = false
			s.publish(f)
			return
		}
	}

	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = upstream.Close()
			_ = clientConn.Close()
		})
	}
	var wg sync.WaitGroup
	wg.Add(2)
	upDone := make(chan struct{})
	go func() {
		defer wg.Done()
		defer close(upDone)
		_, _ = io.Copy(upCount, clientConn)
		if !halfCloseWrite(upstream) {
			closeBoth()
		}
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(downCount, upstream)
		if !halfCloseWrite(clientConn) {
			closeBoth()
		}
		<-upDone
		closeBoth()
	}()
	wg.Wait()
	tcpSess.Close()

	s.mu.Lock()
	if reqSpool != nil {
		if name, sz, capped, ok := reqSpool.Close(); ok {
			f.ReqBodyFile = name
			f.ReqBodyFileSize = sz
			f.ReqBodyFileCapped = capped
		}
	}
	if respSpool != nil {
		if name, sz, capped, ok := respSpool.Close(); ok {
			f.RespBodyFile = name
			f.RespBodyFileSize = sz
			f.RespBodyFileCapped = capped
		}
	}
	f.TCPChunkCount = tcpSess.Total()
	f.ReqSize = int(upCount.n)
	f.RespSize = int(downCount.n)
	f.ReqBodySize = int(upCount.n)
	f.RespBodySize = int(downCount.n)
	f.TotalSize = int(upCount.n + downCount.n)
	if upCap.buf.Len() > 0 {
		f.ReqBodyBase64 = base64.StdEncoding.EncodeToString(upCap.buf.Bytes())
		f.ReqBodyKept = int64(upCap.buf.Len())
		f.ReqTruncated = upCount.n > int64(upCap.buf.Len())
		f.ReqContentType = "application/octet-stream"
	}
	if downCap.buf.Len() > 0 {
		f.RespBodyBase64 = base64.StdEncoding.EncodeToString(downCap.buf.Bytes())
		f.RespBodyKept = int64(downCap.buf.Len())
		f.RespTruncated = downCount.n > int64(downCap.buf.Len())
		f.RespContentType = "application/octet-stream"
	}
	f.DurationMs = time.Since(start).Milliseconds()
	f.RespEndMs = time.Now().UnixMilli()
	f.Pending = false
	s.mu.Unlock()
	s.publish(f)
}

const (
	tlsFailLogWindow   = 10 * time.Second
	tlsFailLogMaxEntry = 256
)

var (
	tlsFailLogMu    sync.Mutex
	tlsFailLogLast  = map[string]time.Time{}
	tlsFailLogNowFn = time.Now
)

// shouldLogTLSHandshakeFail 对同一客户端与域名的连续握手失败日志做短窗节流，
// 避免客户端高频重试时每分钟刷出上千条重复诊断日志。
func shouldLogTLSHandshakeFail(clientIP, host string) bool {
	key := clientIP + "|" + strings.ToLower(strings.TrimSpace(host))
	now := tlsFailLogNowFn()
	tlsFailLogMu.Lock()
	defer tlsFailLogMu.Unlock()
	if prev, ok := tlsFailLogLast[key]; ok && now.Sub(prev) < tlsFailLogWindow {
		return false
	}
	if len(tlsFailLogLast) >= tlsFailLogMaxEntry {
		for k, ts := range tlsFailLogLast {
			if now.Sub(ts) >= tlsFailLogWindow {
				delete(tlsFailLogLast, k)
			}
		}
		if len(tlsFailLogLast) >= tlsFailLogMaxEntry {
			clear(tlsFailLogLast)
		}
	}
	tlsFailLogLast[key] = now
	return true
}
