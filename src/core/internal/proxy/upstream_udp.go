package proxy

// 上游 SOCKS5 的 UDP 中继。
//
// 背景：用户选择「二级代理」后，TCP 已经走 dialTarget；但 UDP 此前一律直连，
// 在「必须经 Clash/公司代理才能出网」的机器上表现为 UDP 目标不通。
// 这里给每条 UDP 会话建立到上游的 SOCKS5 UDP ASSOCIATE，数据报按 RFC 1928 封装。

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"time"
)

type upstreamUDP struct {
	ctrl      net.Conn
	sock      *net.UDPConn
	relay     *net.UDPAddr
	host      string
	port      int
	remoteDNS bool
}

func (u *upstreamUDP) Close() {
	if u == nil {
		return
	}
	if u.ctrl != nil {
		_ = u.ctrl.Close()
	}
	if u.sock != nil {
		_ = u.sock.Close()
	}
}

func (u *upstreamUDP) send(payload []byte) error {
	pkt := makeSOCKS5UDPDatagram(u.host, u.port, payload)
	_, err := u.sock.WriteToUDP(pkt, u.relay)
	return err
}

// recv 阻塞读一个上游回包，返回去头后的载荷。
func (u *upstreamUDP) recv(buf []byte) (int, error) {
	for {
		n, addr, err := u.sock.ReadFromUDP(buf)
		if err != nil {
			return 0, err
		}
		// 只接受上游 relay IP 发回的报文；端口不做硬校验（部分上游/NAT 会用
		// 非 BND.PORT 的源端口回包，硬校验会让 UDP 全静默不通）。
		// 本机 relay 的 socket 只绑回环；远端 relay 的 socket 绑通配，但来源 IP 必须匹配。
		if addr == nil || !addr.IP.Equal(u.relay.IP) {
			continue
		}
		_, _, payload, ok := parseSOCKS5UDPDatagram(buf[:n])
		if !ok {
			continue
		}
		copy(buf, payload)
		return len(payload), nil
	}
}

// openUpstreamUDP 建立到上游 SOCKS5 的 UDP 关联。
// 返回 nil, nil 表示「上游不是 SOCKS5，按直连处理」。
func openUpstreamUDP(ctx context.Context, rawURL, host string, port int) (*upstreamUDP, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "socks5" && scheme != "socks5h" {
		return nil, nil
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	ctrl, err := d.DialContext(ctx, "tcp", proxyAddrWithDefault(u, 1080))
	if err != nil {
		return nil, fmt.Errorf("连接上游 SOCKS5 失败: %w", err)
	}
	// 握手阶段必须有 deadline：上游接受 TCP 却不回包时，同步调用方会永久停摆。
	_ = ctrl.SetDeadline(time.Now().Add(10 * time.Second))
	fail := func(format string, a ...any) (*upstreamUDP, error) {
		_ = ctrl.Close()
		return nil, fmt.Errorf(format, a...)
	}
	hasAuth := u.User != nil
	methods := []byte{0x00}
	if hasAuth {
		methods = append(methods, 0x02)
	}
	if _, err := ctrl.Write(append([]byte{0x05, byte(len(methods))}, methods...)); err != nil {
		return fail("上游 SOCKS5 写握手失败: %v", err)
	}
	var sel [2]byte
	if _, err := io.ReadFull(ctrl, sel[:]); err != nil {
		return fail("上游 SOCKS5 读握手失败: %v", err)
	}
	if sel[0] != 0x05 {
		return fail("上游 SOCKS5 版本不符: 0x%02x", sel[0])
	}
	if sel[1] == 0x02 {
		if u.User == nil {
			return fail("上游要求用户名/口令认证，但代理地址没有配置凭据")
		}
		user := u.User.Username()
		pass, _ := u.User.Password()
		buf := []byte{0x01, byte(len(user))}
		buf = append(buf, user...)
		buf = append(buf, byte(len(pass)))
		buf = append(buf, pass...)
		if _, err := ctrl.Write(buf); err != nil {
			return fail("上游 SOCKS5 写认证失败: %v", err)
		}
		var ar [2]byte
		if _, err := io.ReadFull(ctrl, ar[:]); err != nil || ar[1] != 0x00 {
			return fail("上游 SOCKS5 认证被拒绝")
		}
	} else if sel[1] != 0x00 {
		return fail("上游 SOCKS5 不支持的认证方式: 0x%02x", sel[1])
	}
	// UDP ASSOCIATE: 05 03 00 01 0.0.0.0:0
	if _, err := ctrl.Write([]byte{0x05, 0x03, 0x00, 0x01, 0, 0, 0, 0, 0, 0}); err != nil {
		return fail("上游 SOCKS5 写 UDP ASSOCIATE 失败: %v", err)
	}
	var hdr [4]byte
	if _, err := io.ReadFull(ctrl, hdr[:]); err != nil {
		return fail("上游 SOCKS5 读 UDP ASSOCIATE 应答失败: %v", err)
	}
	if hdr[1] != 0x00 {
		return fail("上游 SOCKS5 拒绝 UDP ASSOCIATE: 0x%02x", hdr[1])
	}
	var ip net.IP
	switch hdr[3] {
	case 0x01:
		b := make([]byte, 4)
		if _, err := io.ReadFull(ctrl, b); err != nil {
			return fail("上游 SOCKS5 读中继地址失败: %v", err)
		}
		ip = net.IP(b)
	case 0x04:
		b := make([]byte, 16)
		if _, err := io.ReadFull(ctrl, b); err != nil {
			return fail("上游 SOCKS5 读中继地址失败: %v", err)
		}
		ip = net.IP(b)
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(ctrl, l[:]); err != nil {
			return fail("上游 SOCKS5 读中继地址失败: %v", err)
		}
		b := make([]byte, int(l[0]))
		if _, err := io.ReadFull(ctrl, b); err != nil {
			return fail("上游 SOCKS5 读中继地址失败: %v", err)
		}
		ip = net.ParseIP(string(b))
	default:
		return fail("上游 SOCKS5 中继地址类型未知: 0x%02x", hdr[3])
	}
	var pb [2]byte
	if _, err := io.ReadFull(ctrl, pb[:]); err != nil {
		return fail("上游 SOCKS5 读中继端口失败: %v", err)
	}
	relayPort := binary.BigEndian.Uint16(pb[:])
	relayIP := ip
	if relayIP == nil || relayIP.IsUnspecified() {
		// 上游常回 0.0.0.0（表示「用代理自己的地址」）；域名上游也要解析。
		if ra, rerr := net.ResolveUDPAddr("udp", proxyAddrWithDefault(u, 1080)); rerr == nil {
			relayIP = ra.IP
		}
	}
	if relayIP == nil {
		return fail("上游 SOCKS5 返回的中继地址无效")
	}
	network := "udp4"
	bindIP := net.IPv4(127, 0, 0, 1)
	if relayIP.To4() == nil {
		network = "udp6"
		bindIP = net.IPv6loopback
	}
	// 上游 relay 在远端（如 socks5://10.0.0.5:1080）时，回环源地址不可路由；
	// 这时必须绑通配地址。安全性由 recv 的来源 IP 校验兜底；本机 relay 仍只绑回环。
	if !relayIP.IsLoopback() {
		if network == "udp6" {
			bindIP = net.IPv6unspecified
		} else {
			bindIP = net.IPv4zero
		}
	}
	sock, err := net.ListenUDP(network, &net.UDPAddr{IP: bindIP, Port: 0})
	if err != nil {
		return fail("创建上游 UDP socket 失败: %v", err)
	}
	_ = ctrl.SetDeadline(time.Time{})
	// socks5h vs socks5 的差别就在「谁来解析域名」：
	// - socks5h：域名原样塞进 UDP 报文（ATYP=0x03），由上游解析；
	// - socks5 ：本地解析成 IP 再发；本地解析不出来时退回把域名交给上游
	// （与 TCP 侧 dialViaSOCKS5Proxy 的兜底一致，避免「本地 DNS 挂了就全不通」）。
	remoteDNS := scheme == "socks5h"
	dnsHost := host
	if !remoteDNS {
		if net.ParseIP(host) == nil {
			if ips, lerr := net.DefaultResolver.LookupIPAddr(ctx, host); lerr == nil && len(ips) > 0 {
				dnsHost = ips[0].IP.String()
			}
		}
	}
	return &upstreamUDP{
		ctrl:      ctrl,
		sock:      sock,
		relay:     &net.UDPAddr{IP: relayIP, Port: int(relayPort)},
		host:      dnsHost,
		port:      port,
		remoteDNS: remoteDNS,
	}, nil
}

// upstreamSOCKSUrl 返回「若上游是 SOCKS5 则给出 URL」，否则空串。
func (s *Server) upstreamSOCKSUrl() string {
	raw := strings.TrimSpace(s.UpstreamProxy())
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h":
		return raw
	}
	return ""
}
