package proxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/http2"
)

// SetUpstreamProxy 配置上游代理（FUNC-7）。
//
// 典型场景：公司内网必须经过统一出口代理才能上网，或需要多级代理级联。
// proxyURL 形如 "http://127.0.0.1:8080" / "socks5://10.0.0.1:1080"；空字符串表示直连。
// 设置后立即重建 Transport，无需重启内核。
func (s *Server) SetUpstreamProxy(proxyURL string) error {
	var pu *url.URL
	trimmed := strings.TrimSpace(proxyURL)
	if trimmed != "" && !strings.EqualFold(trimmed, "none") && !strings.EqualFold(trimmed, "direct") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return fmt.Errorf("二级代理地址无效: %w", err)
		}
		if u.Scheme == "" || u.Host == "" {
			return fmt.Errorf("二级代理地址需包含协议与主机，如 http://127.0.0.1:7890")
		}
		switch u.Scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return fmt.Errorf("不支持的二级代理协议: %s", u.Scheme)
		}
		if err := checkUpstreamSelfLoop(u, s.Addr); err != nil {
			return err
		}
		pu = u
	}

	s.mu.Lock()
	s.upstreamStr = trimmed
	// H12 + ：统一走 s.proxyFunc（支持总开关、允许/绕行规则、本地回环绕行、熔断直连、请求级跳过）。
	if pu == nil {
		s.transport.Proxy = nil
	} else {
		s.transport.Proxy = s.proxyFunc()
	}
	// h2 那份 transport 必须同步，否则「客户端走 h2」的请求会绕过上游代理直连出去
	if s.transportH2 != nil {
		s.transportH2.Proxy = s.transport.Proxy
	}
	s.mu.Unlock()

	// 关闭闲置连接并重置健康态，确保新配置立即生效（旧连接可能直连或指向旧代理）
	s.ResetUpstreamHealth()
	s.transport.CloseIdleConnections()
	if s.transportH2 != nil {
		s.transportH2.CloseIdleConnections()
	}
	s.upstreamRaw.Store(trimmed)
	return nil
}

// UpstreamProxy 返回当前上游代理地址（空字符串表示直连）。
func (s *Server) UpstreamProxy() string {
	v, _ := s.upstreamRaw.Load().(string)
	return v
}

// SetUpstreamProxyRules 设置二级代理的「允许/绕行」模式与域名规则（H12）。
//
// mode: "allow"（默认，只有命中的走上游）| "bypass"（命中的绕开上游）
// spec: 域名模式，逗号 / 分号 / 空白分隔；支持 example.com、*.example.com、*api.example.*、10.0.0.0/8
//
// **空 spec = 不限制** ⇒ upstreamWanted 恒真（与既有「一切走上游」行为一致）。
// 非法网段会返回错误（与 SetIgnoreHosts 同款校验），由上层「先校验后落地」把关。
func (s *Server) SetUpstreamProxyRules(mode, spec string) error {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = "allow"
	}
	if m != "allow" && m != "bypass" {
		return fmt.Errorf("二级代理模式只能是 allow（允许）或 bypass（绕行），收到 %q", mode)
	}
	if err := ValidateIgnoreHosts(spec); err != nil {
		return fmt.Errorf("二级代理域名规则无效：%w", err)
	}
	s.upstreamMode.Store(m)
	s.upstreamRules.Store(parseHostPatterns(spec))
	return nil
}

// UpstreamProxyRules 返回当前模式与规则文本（供 UI 回显）。
func (s *Server) UpstreamProxyRules() (mode, spec string) {
	m, _ := s.upstreamMode.Load().(string)
	if m == "" {
		m = "allow"
	}
	pats, _ := s.upstreamRules.Load().([]string)
	return m, strings.Join(pats, ",")
}

// upstreamWanted 判定某个 host（可带端口）是否应**走上游代理**。
// 规则为空 ⇒ true（全部走上游，保持既有行为）；allow ⇒ 命中才走；bypass ⇒ 命中则绕开。
func (s *Server) upstreamWanted(host string) bool {
	pats, _ := s.upstreamRules.Load().([]string)
	if len(pats) == 0 {
		return true
	}
	hit := false
	for _, p := range pats {
		if hostPatternMatch(p, host) {
			hit = true
			break
		}
	}
	mode, _ := s.upstreamMode.Load().(string)
	if mode == "bypass" {
		return !hit
	}
	return hit
}

// SetAutoDecrypt 设置是否对 HTTPS 自动解密（关闭后仅盲转发隧道）。
func (s *Server) SetAutoDecrypt(on bool) { s.autoDecrypt.Store(on) }

// AutoDecrypt 返回当前是否开启自动解密。
func (s *Server) AutoDecrypt() bool { return s.autoDecrypt.Load() }

// newUpstreamTransport 构造一份上游 transport。
//
// forceHTTP2=true 时启用 ALPN 协商：上游支持 h2 就走 h2，不支持会自动回落 h1
// （所以开启它不会让「只有 h1 的上游」失败）。
//
// 这里**不设置 TLSClientConfig** —— 设了会让 ForceAttemptHTTP2 失效。
func (s *Server) newUpstreamTransport(forceHTTP2 bool) *http.Transport {
	tr := &http.Transport{
		Proxy: nil, // 代理自身不再走上游代理，避免环回（SetUpstreamProxy 会显式设置）
		// A10：拨号统一走 s.dialWithMap —— 它只在请求 context 里带了「本地映射目标」时
		// 改写真正连接的地址，URL / Host 头 / SNI / 证书校验名一律不动。
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			c, err := s.dialWithMap(ctx, network, addr)
			if err != nil || c == nil {
				return c, err
			}
			enableTCPNoDelay(c)
			return newH1RespOrderConn(c), nil
		},
		MaxIdleConns:        512,
		MaxIdleConnsPerHost: 64,
		// 放大上游连接读写缓冲（默认仅 4KB），降低高带宽大下载/上传时的系统调用频次。
		ReadBufferSize:  256 * 1024,
		WriteBufferSize: 256 * 1024,
		// 空闲超时收紧至 30s，避免复用已被上游网关/SLB 或本机 TUN 虚拟网卡静默回收的半开连接。
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     forceHTTP2,
		// ：这里就要挂 TLS 采集回调。
		// 为什么不能只靠 SetUpstreamTLS：启动流程在**默认配置**下不会调用它，
		// 于是 TLSClientConfig 一直是 nil、VerifyConnection 永远不触发
		// ⇒ 详情页的「TLS/证书」拿不到真实站点证书（端到端实测就是 serverCert 缺失）。
		// attachTLSCollector 内部会 Clone，且不改任何校验语义。
		TLSClientConfig: attachTLSCollector(nil, s),
	}
	// 设置自定义 DialTLSContext 后，标准库不会自动装配 HTTP/2；
	// 当 forceHTTP2=true 时必须显式挂载 http2.ConfigureTransports，并启用 PING 心跳探活，
	// 及时驱逐因网络抖动或 TUN 切换失效的死连接。
	if forceHTTP2 {
		if h2tr, err := http2.ConfigureTransports(tr); err == nil && h2tr != nil {
			h2tr.ReadIdleTimeout = 15 * time.Second
			h2tr.PingTimeout = 5 * time.Second
		}
	}
	// ：镜像的 SNI 策略需要一个「按请求指定 SNI」的入口，而
	// http.Transport 没有 per-request SNI API —— 只能接管 TLS 拨号。
	//
	// 传 tr 的地址（而不是 TLSClientConfig 的值）是刻意的：SetUpstreamTLS 与测试
	// 都会在 transport 建好之后替换 TLSClientConfig，运行时读才不会把那些改动丢掉。
	tr.DialTLSContext = mirrorDialTLS(&tr, s.dialWithMap, s.clientCertForHost)
	return tr
}

// 关闭后的效果：MITM 的 tls.Config 不再声明 ALPN（回到补齐前的行为），
// 客户端只能走 HTTP/1.1；上游也一律 h1。用于「某个站点在 h2 下表现异常」时快速回退。
func (s *Server) SetHTTP2(on bool) { s.http2Enabled.Store(on) }

// HTTP2Enabled 报告 HTTP/2 支持是否开启。
func (s *Server) HTTP2Enabled() bool { return s.http2Enabled.Load() }

// SetBreakpointTimeoutSec 设置断点挂起超时（秒）。<=0 表示回到默认值（breakpointTimeout）。
//
// A24：原先是硬编码 60s。断点会**真的把请求卡住**，卡多久应由用户决定 ——
// 手工改包可能要几分钟，而快速回归只想挂 5 秒。所以改成可配。
func (s *Server) SetBreakpointTimeoutSec(sec int) {
	if sec <= 0 {
		s.bpTimeoutMs.Store(0)
		return
	}
	s.bpTimeoutMs.Store(int64(sec) * 1000)
}

// BreakpointTimeout 返回当前生效的断点挂起超时（未配置时即默认 60s）。
func (s *Server) BreakpointTimeout() time.Duration {
	if ms := s.bpTimeoutMs.Load(); ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	return breakpointTimeout
}

// transportFor 按「客户端腿的协议」选择上游 transport。
//
// 为什么必须跟随客户端腿：上游协议与客户端一致，才能让抓到的交互等价于真实链路；
// 而当客户端走 h1 时（典型是 ws 升级请求），上游也必须 h1 ——
// 强行把 `Upgrade: websocket` 发到 h2 上游，Transport 会直接报错、ws 抓不到也连不上。
func (s *Server) transportFor(clientProto string) *http.Transport {
	if s.http2Enabled.Load() && strings.HasPrefix(clientProto, "HTTP/2") && s.transportH2 != nil {
		return s.transportH2
	}
	return s.transport
}

// ---------------------------------------------------------------------------
// 代理访问控制
// ---------------------------------------------------------------------------

type proxyAuth struct {
	user string
	pass string
}

const (
	upCertTTL     = 10 * time.Minute
	upCertErrTTL  = time.Minute
	upCertTimeout = 2 * time.Second
	upCertMax     = 2048
)

// needUpstreamCert 判断是否值得为 host 先连上游取真实证书。
// 规则：DNS 主机且至少有 4 个 label（如 demo-bucket.oss-cn-hangzhou.aliyuncs.com）。
// 2~3 级域名靠父域兜底已经覆盖 endpoint；跳过可避免首连延迟和 h2 连接抖动。
func needUpstreamCert(host string) bool {
	h := stripPort(strings.TrimSpace(host))
	if h == "" || net.ParseIP(h) != nil {
		return false
	}
	return strings.Count(h, ".") >= 3
}

// upstreamCertFor 返回上游真实证书（带缓存 + 单飞）。失败返回 nil，调用方退回
// 合成证书 + 父域兜底。缓存键用 SNI（最准），SNI 为空时退回 CONNECT 目标主机。
//
// 为什么要先连上游：部分 SDK 的 HostnameVerifier 校验的是 endpoint 父域，
// 而不是请求 Host；只有拿到上游真实证书（通常带 *.aliyuncs.com 之类的 SAN）
// 才能覆盖这种校验。aliyun-oss-android 2.8.5 就是实例。
func (s *Server) upstreamCertFor(host, sni string) *x509.Certificate {
	key := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(sni), "."))
	if key == "" {
		key = strings.ToLower(stripPort(host))
	}
	if key == "" {
		return nil
	}
	now := time.Now()
	s.upCertMu.Lock()
	if e, ok := s.upCertCache[key]; ok {
		ttl := upCertTTL
		if e.cert == nil {
			ttl = upCertErrTTL
		}
		if now.Sub(e.at) < ttl {
			s.upCertMu.Unlock()
			return e.cert
		}
	}
	if ch, ok := s.upCertInflight[key]; ok {
		// 另一个连接正在取同一主机的证书：等它，避免并发重复握手。
		s.upCertMu.Unlock()
		<-ch
		s.upCertMu.Lock()
		e := s.upCertCache[key]
		s.upCertMu.Unlock()
		return e.cert
	}
	ch := make(chan struct{})
	s.upCertInflight[key] = ch
	s.upCertMu.Unlock()

	var cert *x509.Certificate
	var err error
	if s.upCertFetch != nil {
		cert, err = s.upCertFetch(host, key)
	} else {
		cert, err = s.fetchUpstreamCert(host, key)
	}

	s.upCertMu.Lock()
	if len(s.upCertCache) >= upCertMax {
		// 简单限容：上游证书不是强一致数据，超限整表清空，重取即可。
		s.upCertCache = make(map[string]upCertEntry)
	}
	s.upCertCache[key] = upCertEntry{cert: cert, err: err, at: time.Now()}
	delete(s.upCertInflight, key)
	close(ch)
	s.upCertMu.Unlock()

	if err != nil {
		diagLog("UPSTREAM-CERT", "host=%s sni=%q err=%v", host, key, err)
	}
	return cert
}

// fetchUpstreamCert 直接向上游做一次 TLS 握手，只取证书（不做链校验）。
// 这里不复用 s.transport：transport 可能被上游代理/规则改写，而证书必须来自
// 真实目标。拿不到就返回错误，由调用方走父域兜底。
func (s *Server) fetchUpstreamCert(host, sni string) (*x509.Certificate, error) {
	target := host
	if !strings.Contains(target, ":") {
		target += ":443"
	}
	d := net.Dialer{Timeout: upCertTimeout}
	raw, err := d.Dial("tcp", target)
	if err != nil {
		return nil, err
	}
	serverName := strings.TrimSuffix(strings.TrimSpace(sni), ".")
	if serverName == "" {
		serverName = stripPort(host)
	}
	cfg := &tls.Config{InsecureSkipVerify: true} // 仅取证书，不校验；请求本身仍按用户配置校验
	if net.ParseIP(serverName) == nil {
		cfg.ServerName = serverName
	}
	tc := tls.Client(raw, cfg)
	ctx, cancel := context.WithTimeout(context.Background(), upCertTimeout)
	defer cancel()
	if err := tc.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, err
	}
	defer tc.Close()
	st := tc.ConnectionState()
	if len(st.PeerCertificates) == 0 {
		return nil, errors.New("上游未返回证书")
	}
	return st.PeerCertificates[0], nil
}
