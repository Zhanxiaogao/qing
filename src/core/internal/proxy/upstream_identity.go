package proxy

// IP 目标的上游身份修正。
//
// ============================ 要解决什么 ============================
//
// CONNECT / :authority 的目标是 **IP 字面量**时（典型：SocksDroid / tun2socks 在手机本地
// 解析 DNS，没有 fake-ip，见 socksdroid README），Go 的 http.Transport 会拿 URL 的
// hostname 当「上游 SNI + 证书校验名」。于是 qing 对上游说「我是 203.0.113.10」，
// 真实站点证书里没有 IP SAN ⇒
//
// tls: failed to verify certificate: x509: cannot validate certificate for
// 203.0.113.10 because it doesn't contain any IP SANs
//
// ⇒ 客户端收到 502。实测：
//
// SOCKS5 传域名 → 200 ；SOCKS5 传 IP → 502 ；HTTP CONNECT 传 IP → 502
// 同一 IP 不带 SNI → 000 ；同一 IP 带域名 SNI → 401（TLS 成功）
//
// 也就是说：**服务器本身不要求 SNI**，502 完全是 qing 拿 IP 去校验证书造成的。
// 标准 MITM 语义：CONNECT 目标地址仅决定上游连接终点，
// 目标服务身份以 TLS ClientHello 的 SNI 为准。
//
// ============================ 两条路 ============================
//
// 1. 有 SNI（嗅探已解析出真域名）
// → URL 的 authority 改用域名（SNI 与证书校验名都正确），
// 拨号仍回原 IP（withMapTarget 只改「连到哪」）。
// ⚠ 必须同时改 URL：http.Transport 的连接池 key 就是 URL 的 host:port。
// 若保持 URL 为 IP 只塞 SNI，同一 IP 上的多个域名会复用同一条按第一个域名
// 握手的连接 ⇒ 证书串味。
//
// 2. 无 SNI（客户端连 IP 且没发 SNI，手里没有任何域名可用）
// → 只能连 IP。该请求降级为「跳过域名校验，但**仍校验证书链**」，
// 并在会话里标注，不让界面撒谎。
//
// 作用域严格限定在「host 是 IP 字面量」的请求；域名目标一律走原逻辑，逐字节不变。

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"strconv"
	"strings"
)

// upstreamInsecureCtxKey 标记「本次请求的上游 TLS 跳过域名校验（仍校验链）」。
// 用 context 传递而不是改全局配置：作用域必须只有这一条请求。
type upstreamInsecureCtxKey struct{}

// withUpstreamInsecure 把「本请求降级校验」塞进请求 context。
func withUpstreamInsecure(ctx context.Context) context.Context {
	return context.WithValue(ctx, upstreamInsecureCtxKey{}, true)
}

// upstreamInsecureFrom 取出本请求是否要降级校验。
func upstreamInsecureFrom(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(upstreamInsecureCtxKey{}).(bool)
	return v
}

// upstreamIdentity 决定「这次转发用哪个身份握上游」。
//
// host 是 CONNECT / :authority 的目标（可能带端口）；sni 是 ClientHello 解析出的域名（可能为空）。
//
// 返回：
//
// urlHost —— 写进 f.URL 的 authority（决定上游 SNI 与证书校验名）
// dialTarget —— 非空时把拨号改到这个地址（保持连原 IP）；空串表示不用改
// insecure —— 该请求是否降级为「跳过域名校验」
//
// 只有 host 是 IP 字面量时才会产生后两项；域名目标原样返回、零改动。
func upstreamIdentity(host, sni string) (urlHost, dialTarget string, insecure bool) {
	urlHost = hostForURL(host)
	h := stripPort(strings.TrimSpace(host))
	if net.ParseIP(h) == nil {
		// 本来就是域名：SNI 与校验名都由 URL 决定，一切照旧。
		return urlHost, "", false
	}

	s := strings.TrimSuffix(strings.TrimSpace(sni), ".")
	if s != "" && net.ParseIP(s) == nil && !strings.EqualFold(s, h) {
		// 有真域名可用：URL 换域名，拨号仍回原 IP。
		port := 443
		if _, p, err := net.SplitHostPort(host); err == nil {
			if v, cerr := strconv.Atoi(p); cerr == nil && v > 0 {
				port = v
			}
		}
		if port == 443 {
			urlHost = s
		} else {
			urlHost = net.JoinHostPort(s, strconv.Itoa(port))
		}
		return urlHost, net.JoinHostPort(h, strconv.Itoa(port)), false
	}

	// 连 IP 又没有域名可用：只能降级校验（否则必然 502）。
	return urlHost, "", true
}

// verifyChainOnly 只校验证书链，不校验域名。
//
// 为什么不是「完全不校验」：降级的目标是「不要求证书里有这个 IP 的 SAN」，
// 而不是「任何自签证书都放行」。链仍然要能追到受信根（系统根或用户配的 RootCAs）。
func verifyChainOnly(cs tls.ConnectionState, roots *x509.CertPool) error {
	if len(cs.PeerCertificates) == 0 {
		return errors.New("上游未提供证书")
	}
	if roots == nil {
		if p, err := x509.SystemCertPool(); err == nil {
			roots = p
		}
	}
	inter := x509.NewCertPool()
	for _, c := range cs.PeerCertificates[1:] {
		inter.AddCert(c)
	}
	// 不填 DNSName ⇒ 跳过主机名校验，只验链。
	_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: inter,
	})
	return err
}

// chooseDialTarget 决定「本次请求最终用哪个拨号目标」。
//
// 优先级：**用户显式配置的地址映射 > IP 目标的自动修正**。
// 两者写的是同一个 mapTargetCtxKey（后写覆盖先写），所以必须在这里二选一，
// 否则「把某个 IP 段映射到本地服务」会被自动修正静默覆盖。
//
// 抽成独立函数是为了可被单测直接钉住 —— 这段逻辑埋在 handleMITMRequest /
// handleH2Request 里时无法在不搭完整网络链路的情况下验证，容易变成假绿。
func chooseDialTarget(mapDialHit, ipDialTarget string) (dial string, userWins bool) {
	if ipDialTarget == "" {
		return "", false
	}
	if mapDialHit != "" {
		return "", true // 用户映射优先，让路
	}
	return ipDialTarget, false
}

// applyUpstreamIdentity 按 upstreamIdentity 的结果改写 f.URL，并返回要挂到
// 出站请求 context 上的「拨号目标 / 降级标记」。
//
// origURLHost 是「进入本函数时 f.URL 应有的 authority」（= 原始 CONNECT 目标，
// 由调用方在 ApplyMirror/脚本之前算好传进来）。
//
// ⚠ 为什么必须传它、而不能自己推断：
// 本函数在 ApplyMirror / ApplyScriptRequest **之后**执行，那两者都可能把 f.URL 改成
// 另一个 **IP 字面量**。此时「URL host 是 IP」这个判据仍然成立，但语义已经完全变了 ——
// 若照旧按 CONNECT 的 SNI 去改写 authority，脚本/镜像指定的目标会被静默丢弃。
// 因此判据必须是「f.URL 与原始目标一致 ⇒ 没人改过它」，而不是「它是不是 IP」。
//
// f 为 nil 时安全返回空值（调用方不必先判空）。
func applyUpstreamIdentity(f *Flow, host, sni, origURLHost string) (dialTarget string, insecure bool) {
	urlHost, dialTarget, insecure := upstreamIdentity(host, sni)
	if f == nil {
		return dialTarget, insecure
	}
	if urlHost == "" || f.URL == "" {
		return dialTarget, insecure
	}
	u, err := ParseURL(f.URL)
	if err != nil {
		return dialTarget, insecure
	}
	// 只认「URL 没被任何人改过」这一种情形；改过就完全放手（含降级标记一起清掉，
	// 否则会对一个已经指向别处的请求降级校验，属于安全面扩大）。
	if !strings.EqualFold(u.Host, origURLHost) {
		return "", false
	}
	u.Host = urlHost
	f.URL = u.String()
	if insecure {
		f.Notes = append(f.Notes, "IP 目标且客户端未发送 SNI：已跳过上游证书域名校验（证书链仍校验）")
	}
	return dialTarget, insecure
}
