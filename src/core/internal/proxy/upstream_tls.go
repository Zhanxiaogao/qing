package proxy

import (
	"crypto/tls"
	"crypto/x509"
	"sync"
	"time"
)

// upstreamTLSCache 缓存「上游（真实服务器）的 TLS 细节」，键是 SNI/host。
//
// 为什么用缓存而不是直接挂到请求上：
//
// tls.Config.VerifyConnection 的签名是 func(tls.ConnectionState) error，
// **拿不到请求的 context**（这点与 DialContext 不同，后者能从 ctx 取值）。
// 所以无法把结果精确投递给某一条请求。
//
// 折中方案（够用且零侵入）：
//
// 验证回调里按 cs.ServerName 把 ConnectionState 存进带过期的 map；
// 请求完成后按 host 取一次（见 takeUpstreamTLS）。
//
// 语义边界（必须写清，否则会被误用）：
// - 同一个 host 的并发请求共享同一次 TLS 握手结果（keep-alive 下本来也只握手一次）
// - 连接复用时不会再触发 VerifyConnection，但缓存里仍有该 host 的上一次结果 ⇒ 正确
// - 条目带 10 分钟过期，避免长期占用内存；过期后下一条新连接会重新采集
type upstreamTLSCache struct {
	mu   sync.Mutex
	m    map[string]*tlsEntry
	last time.Time
}

type tlsEntry struct {
	info *TLSInfo
	at   time.Time
}

const (
	upstreamTLSTTL     = 10 * time.Minute
	upstreamTLSSweepAt = 2 * time.Minute // 两次清扫的最小间隔
)

var globalUpstreamTLS = &upstreamTLSCache{m: make(map[string]*tlsEntry, 64)}

// store 记录一次上游握手结果。
func (c *upstreamTLSCache) store(host string, info *TLSInfo) {
	if host == "" || info == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[host] = &tlsEntry{info: info, at: time.Now()}
	// 顺带清扫过期条目（按最小间隔节流，避免每次握手都全表扫）
	if time.Since(c.last) > upstreamTLSSweepAt {
		c.last = time.Now()
		now := time.Now()
		for k, v := range c.m {
			if now.Sub(v.at) > upstreamTLSTTL {
				delete(c.m, k)
			}
		}
	}
}

// take 取某 host 的上游 TLS 细节（**不改动缓存**，可多次取）。
//
// 过期条目按未命中处理（返回 nil），避免把十年前的握手结果挂到新会话上。
func (c *upstreamTLSCache) take(host string) *TLSInfo {
	if host == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[host]
	if !ok {
		return nil
	}
	if time.Since(e.at) > upstreamTLSTTL {
		delete(c.m, host)
		return nil
	}
	// 返回深拷贝：调用方可能挂到 Flow 上并被后续改写，不能共享内部对象
	return cloneTLSInfo(e.info)
}

// attachTLSCollector 在 cfg 上挂 TLS 采集回调（返回可直接用的 *tls.Config）。
//
// ⚠ 两个必须成立的性质：
// 1. **不改变校验行为**：我们的回调永远返回 nil，原 cfg 的校验语义（InsecureSkipVerify /
// RootCAs / 客户端证书）全部保留；若调用方原本就有 VerifyConnection，会**串联调用**它。
// 2. **默认路径也生效**：cfg 为 nil 时新建一个空配置（等价于默认校验），再挂回调。
//
// 后者是关键 —— buildUpstreamTLSConfig 在「全默认」时返回 nil，
// 若只在非 nil 分支挂回调，绝大多数用户永远看不到 TLS 详情。
func attachTLSCollector(cfg *tls.Config, s *Server) *tls.Config {
	if cfg == nil {
		cfg = &tls.Config{}
	} else {
		cfg = cfg.Clone() // 不改调用方持有的原对象
	}
	orig := cfg.VerifyConnection
	insecure := cfg.InsecureSkipVerify
	roots := cfg.RootCAs
	cfg.VerifyConnection = func(cs tls.ConnectionState) error {
		// 先跑调用方自己的校验（若有），失败就原样返回 —— 绝不吞掉错误
		if orig != nil {
			if err := orig(cs); err != nil {
				return err
			}
		}
		// 采集（失败不影响握手；当启用 InsecureSkipVerify 放行时顺带做一次非阻断校验，
		// 将自签/过期/域名不匹配原因记入 CertWarning 供详情页提示）
		if info := tlsInfoFromUpstream(cs); info != nil {
			if insecure && len(cs.VerifiedChains) == 0 && len(cs.PeerCertificates) > 0 {
				if warn := diagnoseUpstreamCertWarning(cs, roots); warn != "" {
					info.CertWarning = warn
				}
			}
			globalUpstreamTLS.store(cs.ServerName, info)
		}
		return nil
	}
	return cfg
}

// diagnoseUpstreamCertWarning 在放行上游证书时做一次非阻断校验，仅用于给详情页提供风险提示。
func diagnoseUpstreamCertWarning(cs tls.ConnectionState, roots *x509.CertPool) string {
	if len(cs.PeerCertificates) == 0 {
		return ""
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
	_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{
		DNSName:       cs.ServerName,
		Roots:         roots,
		Intermediates: inter,
	})
	if err == nil {
		return ""
	}
	return err.Error()
}

// recordUpstreamTLSFromState 按显式 key（优先 cs.ServerName，IP 目标回落至拨号主机）记录上游证书与告警。
func recordUpstreamTLSFromState(key string, cs tls.ConnectionState, cfg *tls.Config) {
	if key == "" {
		key = cs.ServerName
	}
	if key == "" {
		return
	}
	info := tlsInfoFromUpstream(cs)
	if info == nil {
		return
	}
	if cfg != nil && cfg.InsecureSkipVerify && len(cs.VerifiedChains) == 0 && len(cs.PeerCertificates) > 0 {
		if warn := diagnoseUpstreamCertWarning(cs, cfg.RootCAs); warn != "" {
			info.CertWarning = warn
		}
	}
	globalUpstreamTLS.store(key, info)
}

// applyUpstreamTLSInfo 将上游真实站点 TLS 信息回填到 Flow，并在放行不受信任证书时附加轻提示。
func applyUpstreamTLSInfo(f *Flow, hostOnly string) {
	if f == nil || hostOnly == "" {
		return
	}
	if f.TLS == nil || f.TLS.ServerCert == nil {
		if up := takeUpstreamTLS(hostOnly); up != nil {
			if f.TLS == nil {
				f.TLS = up
			} else {
				f.TLS.ServerCert = up.ServerCert
				if up.ChainLen > 0 {
					f.TLS.ChainLen = up.ChainLen
				}
				if f.TLS.ServerName == "" {
					f.TLS.ServerName = up.ServerName
				}
				if f.TLS.ALPN == "" {
					f.TLS.ALPN = up.ALPN
				}
				if f.TLS.CertWarning == "" {
					f.TLS.CertWarning = up.CertWarning
				}
			}
		}
	}
	if f.TLS != nil && f.TLS.CertWarning != "" {
		appendFlowNote(f, "上游证书不受信任（已放行）："+f.TLS.CertWarning)
	}
}

// takeUpstreamTLS 供转发路径在请求结束后取该 host 的上游 TLS 细节。
//
// 挂在 Flow.TLS 上时，优先用上游结果（真实站点证书）；
// 上游拿不到（例如连接复用且缓存已过期）时返回 nil，由调用方回退到客户端腿信息。
func takeUpstreamTLS(host string) *TLSInfo {
	return globalUpstreamTLS.take(host)
}
