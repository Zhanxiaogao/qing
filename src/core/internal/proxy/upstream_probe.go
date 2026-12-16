package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// UpstreamTestResult 是二级代理连通性测试的结果。
type UpstreamTestResult struct {
	OK        bool   `json:"ok"`
	URL       string `json:"url"`
	Scheme    string `json:"scheme,omitempty"`
	Addr      string `json:"addr,omitempty"`
	LatencyMs int64  `json:"latencyMs"`
	Message   string `json:"message,omitempty"`
	Error     string `json:"error,omitempty"`
}

// DetectedProxy 是本机常见代理端口探测的候选结果。
type DetectedProxy struct {
	Name      string `json:"name"`
	Scheme    string `json:"scheme"`
	URL       string `json:"url"`
	Port      int    `json:"port"`
	LatencyMs int64  `json:"latencyMs"`
}

// TestUpstreamProxy 测试指定二级代理是否可达、协议是否匹配、认证是否通过（不依赖外网连通性）。
func TestUpstreamProxy(ctx context.Context, rawURL, selfAddr string) UpstreamTestResult {
	trimmed := strings.TrimSpace(rawURL)
	out := UpstreamTestResult{URL: trimmed}
	if trimmed == "" {
		out.Error = "二级代理地址不能为空"
		return out
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		out.Error = "二级代理地址无效，需包含协议与主机，如 http://127.0.0.1:7890"
		return out
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https", "socks5", "socks5h":
	default:
		out.Error = fmt.Sprintf("不支持的二级代理协议：%s", u.Scheme)
		return out
	}
	if err := checkUpstreamSelfLoop(u, selfAddr); err != nil {
		out.Error = err.Error()
		return out
	}

	defPort := 80
	switch scheme {
	case "https":
		defPort = 443
	case "socks5", "socks5h":
		defPort = 1080
	}
	addr := proxyAddrWithDefault(u, defPort)
	out.Scheme = scheme
	out.Addr = addr

	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
	}

	start := time.Now()
	d := &net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		out.LatencyMs = time.Since(start).Milliseconds()
		out.Error = fmt.Sprintf("无法连接到二级代理 %s：%v", addr, err)
		return out
	}
	defer conn.Close()

	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	}

	switch scheme {
	case "socks5", "socks5h":
		if err := probeSOCKS5Handshake(conn, u); err != nil {
			out.LatencyMs = time.Since(start).Milliseconds()
			out.Error = err.Error()
			return out
		}
		out.OK = true
		out.LatencyMs = time.Since(start).Milliseconds()
		out.Message = fmt.Sprintf("SOCKS5 代理可用（%dms）", out.LatencyMs)
		return out

	case "https":
		tc := tls.Client(conn, &tls.Config{ServerName: u.Hostname(), InsecureSkipVerify: true})
		if err := tc.HandshakeContext(ctx); err != nil {
			out.LatencyMs = time.Since(start).Milliseconds()
			out.Error = fmt.Sprintf("HTTPS 代理 TLS 握手失败：%v", err)
			return out
		}
		conn = tc
		fallthrough

	case "http":
		if err := probeHTTPProxyHandshake(conn, u); err != nil {
			out.LatencyMs = time.Since(start).Milliseconds()
			out.Error = err.Error()
			return out
		}
		out.OK = true
		out.LatencyMs = time.Since(start).Milliseconds()
		out.Message = fmt.Sprintf("%s 代理可用（%dms）", strings.ToUpper(scheme), out.LatencyMs)
		return out
	}

	out.OK = true
	out.LatencyMs = time.Since(start).Milliseconds()
	return out
}

func probeSOCKS5Handshake(conn net.Conn, u *url.URL) error {
	methods := []byte{0x00}
	if u.User != nil {
		methods = append(methods, 0x02)
	}
	greet := append([]byte{0x05, byte(len(methods))}, methods...)
	if _, err := conn.Write(greet); err != nil {
		return fmt.Errorf("SOCKS5 握手写入失败：%v", err)
	}
	var sel [2]byte
	if _, err := io.ReadFull(conn, sel[:]); err != nil {
		return fmt.Errorf("SOCKS5 握手读取失败（端口可能不是 SOCKS5 服务）：%v", err)
	}
	if sel[0] != 0x05 {
		return fmt.Errorf("端口响应非 SOCKS5 协议（首字节 0x%02x）", sel[0])
	}
	switch sel[1] {
	case 0x00:
		return nil
	case 0x02:
		if u.User == nil {
			return fmt.Errorf("SOCKS5 代理要求用户名/口令认证")
		}
		user := u.User.Username()
		pass, _ := u.User.Password()
		buf := make([]byte, 0, 3+len(user)+len(pass))
		buf = append(buf, 0x01, byte(len(user)))
		buf = append(buf, user...)
		buf = append(buf, byte(len(pass)))
		buf = append(buf, pass...)
		if _, err := conn.Write(buf); err != nil {
			return fmt.Errorf("SOCKS5 认证发送失败：%v", err)
		}
		var ar [2]byte
		if _, err := io.ReadFull(conn, ar[:]); err != nil {
			return fmt.Errorf("SOCKS5 认证应答读取失败：%v", err)
		}
		if ar[1] != 0x00 {
			return fmt.Errorf("SOCKS5 代理用户名或口令被拒绝")
		}
		return nil
	case 0xff:
		return fmt.Errorf("SOCKS5 代理拒绝当前认证方式（可能需要用户名/口令）")
	default:
		return fmt.Errorf("SOCKS5 代理返回不支持的认证方式：0x%02x", sel[1])
	}
}

func probeHTTPProxyHandshake(conn net.Conn, u *url.URL) error {
	// 发送一条不依赖外网的轻量代理探测请求：绝大多数 HTTP 代理（Clash/v2rayN/Privoxy/Squid 等）
	// 收到非法目标或本地回环 CONNECT/OPTIONS 后都会立即返回合法 HTTP 状态行（407/400/403/502/200 等）。
	// 只要收到合法 HTTP 响应且不是 407 鉴权拒绝，即可确认该端口确实是 HTTP 代理且认证通过。
	var sb strings.Builder
	sb.WriteString("CONNECT invalid.qing.probe:1 HTTP/1.1\r\nHost: invalid.qing.probe:1\r\n")
	if u.User != nil {
		pass, _ := u.User.Password()
		token := base64.StdEncoding.EncodeToString([]byte(u.User.Username() + ":" + pass))
		fmt.Fprintf(&sb, "Proxy-Authorization: Basic %s\r\n", token)
	}
	sb.WriteString("Connection: close\r\n\r\n")
	if _, err := io.WriteString(conn, sb.String()); err != nil {
		return fmt.Errorf("HTTP 代理探测写入失败：%v", err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodConnect})
	if err != nil {
		// 部分极简代理对 CONNECT invalid 直接关连接，但 TCP 已连通；保守给出明确提示
		return fmt.Errorf("端口已连通但未返回合法 HTTP 代理响应（可能是 SOCKS5 或非代理服务）：%v", err)
	}
	if resp.Body != nil {
		_ = resp.Body.Close()
	}
	if resp.StatusCode == http.StatusProxyAuthRequired {
		return fmt.Errorf("HTTP 代理认证失败（407 Proxy Authentication Required），请检查用户名与口令")
	}
	return nil
}

type localProxyCandidate struct {
	port          int
	name          string
	preferScheme  string // "http" | "socks5"
	allowFallback bool   // true 时混合端口可同时支持 http/socks5
}

var commonLocalProxyCandidates = []localProxyCandidate{
	{port: 7890, name: "Clash / Mihomo", preferScheme: "http", allowFallback: true},
	{port: 7897, name: "Clash Verge / Mihomo", preferScheme: "http", allowFallback: true},
	{port: 7891, name: "Clash SOCKS5", preferScheme: "socks5", allowFallback: false},
	{port: 10809, name: "v2rayN HTTP", preferScheme: "http", allowFallback: true},
	{port: 10808, name: "v2rayN SOCKS5", preferScheme: "socks5", allowFallback: true},
	{port: 1081, name: "Shadowsocks HTTP", preferScheme: "http", allowFallback: true},
	{port: 1080, name: "SOCKS5 / Shadowsocks", preferScheme: "socks5", allowFallback: true},
	{port: 20171, name: "v2rayA HTTP", preferScheme: "http", allowFallback: true},
	{port: 20170, name: "v2rayA SOCKS5", preferScheme: "socks5", allowFallback: true},
	{port: 8888, name: "本机 HTTP 代理 (8888)", preferScheme: "http", allowFallback: false},
	{port: 8889, name: "本机 SOCKS5 代理 (8889)", preferScheme: "socks5", allowFallback: true},
	{port: 9000, name: "本机 HTTP 代理 (9000)", preferScheme: "http", allowFallback: true},
}

// DetectLocalProxies 并发快速扫描常见本机代理端口（跳过 qing 自身监听端口），返回可用的候选列表。
func DetectLocalProxies(ctx context.Context, selfAddr string) []DetectedProxy {
	selfPort := 0
	if _, ps, err := net.SplitHostPort(strings.TrimSpace(selfAddr)); err == nil {
		selfPort, _ = strconv.Atoi(ps)
	}

	probeCtx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()

	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		list []DetectedProxy
	)
	for _, cand := range commonLocalProxyCandidates {
		if cand.port == selfPort {
			continue
		}
		wg.Add(1)
		go func(c localProxyCandidate) {
			defer wg.Done()
			addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(c.port))
			start := time.Now()
			d := &net.Dialer{Timeout: 350 * time.Millisecond}
			conn, err := d.DialContext(probeCtx, "tcp", addr)
			if err != nil {
				return
			}
			_ = conn.Close()

			// 进一步识别协议，避免把本机普通 HTTP 业务端口误判成代理，或把纯 SOCKS5 标成 HTTP。
			scheme := detectSchemeOnLocalPort(probeCtx, addr, c.preferScheme, c.allowFallback)
			if scheme == "" {
				return
			}
			item := DetectedProxy{
				Name:      c.name,
				Scheme:    scheme,
				URL:       fmt.Sprintf("%s://%s", scheme, addr),
				Port:      c.port,
				LatencyMs: time.Since(start).Milliseconds(),
			}
			mu.Lock()
			list = append(list, item)
			mu.Unlock()
		}(cand)
	}
	wg.Wait()

	sort.Slice(list, func(i, j int) bool {
		return list[i].Port < list[j].Port
	})
	return list
}

func detectSchemeOnLocalPort(ctx context.Context, addr, prefer string, allowFallback bool) string {
	tryOrder := []string{prefer}
	if allowFallback {
		if prefer == "http" {
			tryOrder = append(tryOrder, "socks5")
		} else {
			tryOrder = append(tryOrder, "http")
		}
	}
	for _, sc := range tryOrder {
		u := &url.URL{Scheme: sc, Host: addr}
		d := &net.Dialer{Timeout: 300 * time.Millisecond}
		c, err := d.DialContext(ctx, "tcp", addr)
		if err != nil {
			continue
		}
		_ = c.SetDeadline(time.Now().Add(350 * time.Millisecond))
		var perr error
		if sc == "socks5" {
			perr = probeSOCKS5Handshake(c, u)
		} else {
			perr = probeHTTPProxyHandshake(c, u)
		}
		_ = c.Close()
		// 即使返回 407（需要认证），也说明它确实是一个 HTTP 代理服务，值得作为候选展示
		if perr == nil || strings.Contains(perr.Error(), "407") || strings.Contains(perr.Error(), "要求用户名") {
			return sc
		}
	}
	return ""
}
