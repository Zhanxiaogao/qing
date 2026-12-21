package proxy

// 裸 TCP / 裸 UDP 走上游代理。
//
// 背景：HTTP 请求走上游代理一直由 http.Transport 负责（SetUpstreamProxy 设置 Proxy 回调）。
// 但「SOCKS5 CONNECT 隧道」「HTTP CONNECT 降级盲转发」「非 HTTP 的裸 TCP」都绕过了
// Transport，直接 net.Dial —— 配了 Clash / 公司代理时这些流量会直连出去，
// 表现为「能抓但请求不通」。本文件提供统一的 dialTarget，让所有 TCP 出口都走同一套
// 上游规则（H12 的 allow/bypass 域名规则也一并生效）。

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// dialReplyError 包装「上游代理/目标拒绝」的拨号错误，并带上 SOCKS REP 码。
//
// 存在意义：SOCKS 侧为了回正确的失败码才提前拨号；若上游是二级代理，
// 真实语义（上游拒绝 vs 目标拒绝）只有这里知道。socks5.replyForDialError 通过
// DialError 接口把 rep 取回去，避免两端互相 import。
type dialReplyError struct {
	rep byte
	err error
}

func (e *dialReplyError) Error() string        { return e.err.Error() }
func (e *dialReplyError) Unwrap() error        { return e.err }
func (e *dialReplyError) SOCKSReplyCode() byte { return e.rep }

// dialTargetTimeout 是 dialTarget 的固定 10 秒超时包装（与旧 net.DialTimeout 行为一致）。
func (s *Server) dialTargetTimeout(addr string) (net.Conn, error) {
	return s.dialTargetTimeoutForClient(addr, "")
}

// dialTargetTimeoutForClient 在带客户端地址上下文的前提下执行 10 秒超时拨号，
// 用于非 MITM 盲转发与 SOCKS 隧道按设备命中 Hosts 并绕过二级代理。
func (s *Server) dialTargetTimeoutForClient(addr, clientAddr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(withDialClientAddr(context.Background(), clientAddr), 10*time.Second)
	defer cancel()
	return s.dialTarget(ctx, "tcp", addr)
}

// dialTargetTimeoutDirect 绕过二级代理直接拨号已解析的 Hosts 目标地址。
func (s *Server) dialTargetTimeoutDirect(addr string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(withHostsBypassUpstream(context.Background()), 10*time.Second)
	defer cancel()
	return s.dialTarget(ctx, "tcp", addr)
}

// dialTarget 按当前上游代理配置拨号。upstream 为空 / 规则判定直连 / 非 TCP 时走直连；
// 若二级代理不可达且开启了「不可达自动回退直连」，会触发轻量熔断并当次无缝回退直连。
func (s *Server) dialTarget(ctx context.Context, network, addr string) (net.Conn, error) {
	d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 10 * time.Second, Control: s.outboundDialControl(), Resolver: s.outboundResolver()}
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return d.DialContext(ctx, network, addr)
	}
	// 非 MITM 盲转发与 SOCKS 隧道通过 ctx 透传 clientAddr，命中设备 Hosts 时改写目标并强制直连。
	if !hostsBypassUpstreamFrom(ctx) {
		if clientAddr := dialClientAddrFrom(ctx); clientAddr != "" {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				host = addr
				port = ""
			}
			if dial, ok := s.HostsTargetFor(clientAddr, host, port); ok {
				addr = dial
				ctx = withHostsBypassUpstream(ctx)
			}
		}
	}
	u, _ := s.shouldRouteViaUpstream(ctx, addr)
	if u == nil {
		return d.DialContext(ctx, network, addr)
	}
	upTimeout := s.upstreamDialTimeout()
	upCtx, cancel := context.WithTimeout(ctx, upTimeout)
	upDialer := &net.Dialer{Timeout: upTimeout, KeepAlive: 10 * time.Second, Control: s.outboundDialControl(), Resolver: s.outboundResolver()}
	var (
		conn net.Conn
		err  error
	)
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		conn, err = dialViaHTTPProxy(upCtx, upDialer, u, addr)
	case "socks5", "socks5h":
		conn, err = dialViaSOCKS5Proxy(upCtx, upDialer, u, addr, strings.EqualFold(u.Scheme, "socks5h"))
	default:
		cancel()
		return nil, fmt.Errorf("不支持的二级代理协议: %s", u.Scheme)
	}
	cancel()
	if err == nil {
		s.markUpstreamHealthy()
		return conn, nil
	}
	if isUpstreamConnectError(err) {
		s.markUpstreamFailure(err)
		if s.UpstreamFallbackDirect() {
			return d.DialContext(ctx, network, addr)
		}
	}
	return nil, err
}

// bufferedConn 把 bufio.Reader 里可能预读的字节与底层连接拼起来。
// 上游代理握手（CONNECT 的 200 / SOCKS5 的 reply）之后，代理可能已经捎带了
// 目标服务器的首包；不把 bufio 缓冲区交出去会丢字节。
type bufferedConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) { return c.r.Read(p) }

func (c *bufferedConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return fmt.Errorf("底层连接不支持 CloseWrite")
}

// proxyAddrWithDefault 给代理 URL 的主机补默认端口。
func proxyAddrWithDefault(u *url.URL, defPort int) string {
	host := u.Host
	if host == "" {
		host = u.Path
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return net.JoinHostPort(host, strconv.Itoa(defPort))
}

// dialViaHTTPProxy 通过 HTTP/HTTPS 代理建立 CONNECT 隧道。
func dialViaHTTPProxy(ctx context.Context, d *net.Dialer, u *url.URL, target string) (net.Conn, error) {
	defPort := 80
	if strings.EqualFold(u.Scheme, "https") {
		defPort = 443
	}
	conn, err := d.DialContext(ctx, "tcp", proxyAddrWithDefault(u, defPort))
	if err != nil {
		return nil, &upstreamDialError{err: fmt.Errorf("连接上游 HTTP 代理失败: %w", err)}
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	}
	if strings.EqualFold(u.Scheme, "https") {
		host := u.Hostname()
		tc := tls.Client(conn, &tls.Config{ServerName: host})
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, &upstreamDialError{err: fmt.Errorf("上游 HTTPS 代理 TLS 握手失败: %w", err)}
		}
		conn = tc
	}

	var req strings.Builder
	fmt.Fprintf(&req, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n", target, target)
	if u.User != nil {
		pass, _ := u.User.Password()
		token := base64.StdEncoding.EncodeToString([]byte(u.User.Username() + ":" + pass))
		fmt.Fprintf(&req, "Proxy-Authorization: Basic %s\r\n", token)
	}
	req.WriteString("\r\n")
	if _, err := io.WriteString(conn, req.String()); err != nil {
		conn.Close()
		return nil, &upstreamDialError{err: fmt.Errorf("上游 HTTP 代理写 CONNECT 失败: %w", err)}
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		conn.Close()
		return nil, &upstreamDialError{err: fmt.Errorf("上游 HTTP 代理读 CONNECT 应答失败: %w", err)}
	}
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		conn.Close()
		// 407（要认证）/403（策略拒绝）在 SOCKS 语义里都是「规则不允许」。
		return nil, &dialReplyError{rep: 0x02, err: fmt.Errorf("上游 HTTP 代理拒绝 CONNECT: %s", resp.Status)}
	}
	_ = conn.SetDeadline(time.Time{})
	return &bufferedConn{Conn: conn, r: br}, nil
}

// dialViaSOCKS5Proxy 通过 SOCKS5/SOCKS5h 代理建立 CONNECT 隧道。
func dialViaSOCKS5Proxy(ctx context.Context, d *net.Dialer, u *url.URL, target string, remoteDNS bool) (net.Conn, error) {
	conn, err := d.DialContext(ctx, "tcp", proxyAddrWithDefault(u, 1080))
	if err != nil {
		return nil, &upstreamDialError{err: fmt.Errorf("连接上游 SOCKS5 代理失败: %w", err)}
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	}
	fail := func(format string, a ...any) (net.Conn, error) {
		conn.Close()
		return nil, fmt.Errorf(format, a...)
	}
	failRep := func(rep byte, format string, a ...any) (net.Conn, error) {
		conn.Close()
		return nil, &dialReplyError{rep: rep, err: fmt.Errorf(format, a...)}
	}

	hasAuth := u.User != nil
	methods := []byte{0x00}
	if hasAuth {
		methods = append(methods, 0x02)
	}
	greet := append([]byte{0x05, byte(len(methods))}, methods...)
	if _, err := conn.Write(greet); err != nil {
		return fail("上游 SOCKS5 写握手失败: %v", err)
	}
	var sel [2]byte
	if _, err := io.ReadFull(conn, sel[:]); err != nil {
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
		if _, err := conn.Write(buf); err != nil {
			return fail("上游 SOCKS5 写认证失败: %v", err)
		}
		var ar [2]byte
		if _, err := io.ReadFull(conn, ar[:]); err != nil {
			return fail("上游 SOCKS5 读认证失败: %v", err)
		}
		if ar[1] != 0x00 {
			return fail("上游 SOCKS5 认证被拒绝")
		}
	} else if sel[1] != 0x00 {
		return fail("上游 SOCKS5 不支持的认证方式: 0x%02x", sel[1])
	}

	host, portStr, err := net.SplitHostPort(target)
	if err != nil {
		return fail("目标地址无效 %q: %v", target, err)
	}
	port, _ := strconv.Atoi(portStr)
	req := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			req = append(req, 0x01)
			req = append(req, ip4...)
		} else {
			req = append(req, 0x04)
			req = append(req, ip.To16()...)
		}
	} else {
		sendDomain := remoteDNS
		if !sendDomain {
			// socks5：按语义本地解析；解析失败时退回把域名交给代理，
			// 避免「本地 DNS 解析不了、但代理能解析」的目标直接失败。
			if ips, lerr := net.DefaultResolver.LookupIPAddr(ctx, host); lerr == nil && len(ips) > 0 {
				if ip4 := ips[0].IP.To4(); ip4 != nil {
					req = append(req, 0x01)
					req = append(req, ip4...)
				} else {
					req = append(req, 0x04)
					req = append(req, ips[0].IP.To16()...)
				}
			} else {
				sendDomain = true
			}
		}
		if sendDomain {
			if len(host) > 255 {
				return fail("目标域名过长: %d", len(host))
			}
			req = append(req, 0x03, byte(len(host)))
			req = append(req, host...)
		}
	}
	req = binary.BigEndian.AppendUint16(req, uint16(port))
	if _, err := conn.Write(req); err != nil {
		return fail("上游 SOCKS5 写 CONNECT 失败: %v", err)
	}
	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return fail("上游 SOCKS5 读 CONNECT 应答失败: %v", err)
	}
	if hdr[0] != 0x05 {
		return fail("上游 SOCKS5 CONNECT 应答版本不符: 0x%02x", hdr[0])
	}
	if hdr[1] != 0x00 {
		// 把上游 SOCKS5 的原 REP 带出去（0x05 目标拒绝 / 0x02 规则拒绝 / 0x03 网络不可达…），
		// 否则客户端只能看到笼统的 0x01。
		return failRep(hdr[1], "上游 SOCKS5 CONNECT 被拒绝: 0x%02x", hdr[1])
	}
	var skip int
	switch hdr[3] {
	case 0x01:
		skip = 4
	case 0x04:
		skip = 16
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(conn, l[:]); err != nil {
			return fail("上游 SOCKS5 读绑定地址失败: %v", err)
		}
		skip = int(l[0])
	default:
		return fail("上游 SOCKS5 CONNECT 应答地址类型未知: 0x%02x", hdr[3])
	}
	skip += 2 // 绑定端口
	if _, err := io.CopyN(io.Discard, conn, int64(skip)); err != nil {
		return fail("上游 SOCKS5 读绑定地址失败: %v", err)
	}
	_ = conn.SetDeadline(time.Time{})
	return &bufferedConn{Conn: conn, r: bufio.NewReader(conn)}, nil
}
