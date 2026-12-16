package proxy

import (
	"crypto/tls"
	"sync"
	"time"
)

// clientTLSCache 缓存「客户端腿（浏览器 ⇄ qing）的 TLS 细节」，按连接远端地址索引。
//
// 为什么需要连接级缓存（而不是把 ConnectionState 直接传下去）：
//
// MITM 握手在 handleConnect 里完成（proxy.go 的 tls.Server 分支），
// 而 Flow 对象是在 handleMITMRequest 里才创建的 —— 两者之间只传了 net.Conn。
// 加这层缓存可以**不改 handleMITMRequest 的签名**：它内部按 conn.RemoteAddr 取。
//
// 与 upstreamTLSCache 的区别（两者不能混用）：
// - clientTLSCache：键=客户端地址，值=**客户端腿**协商结果（含 mTLS 客户端证书）
// - upstreamTLSCache：键=host，值=**真实站点**证书
// Flow.TLS 优先用上游（真实站点），上游缺失时回退到客户端腿。
type clientTLSCache struct {
	mu   sync.Mutex
	m    map[string]*clientTLSEntry
	last time.Time
}

type clientTLSEntry struct {
	info *TLSInfo
	at   time.Time
}

const (
	clientTLSTTL     = 30 * time.Second // 一条连接通常活不了这么久，短 TTL 就够
	clientTLSSweepAt = 10 * time.Second
)

func newClientTLSCache() *clientTLSCache {
	return &clientTLSCache{m: make(map[string]*clientTLSEntry, 32)}
}

// store 记录一次客户端腿握手结果。remoteAddr 为空时忽略。
func (c *clientTLSCache) store(remoteAddr string, info *TLSInfo) {
	if c == nil || remoteAddr == "" || info == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[remoteAddr] = &clientTLSEntry{info: info, at: time.Now()}
	if time.Since(c.last) > clientTLSSweepAt {
		c.last = time.Now()
		now := time.Now()
		for k, v := range c.m {
			if now.Sub(v.at) > clientTLSTTL {
				delete(c.m, k)
			}
		}
	}
}

// take 取某连接地址的客户端腿 TLS 细节（深拷贝；未命中/过期返回 nil）。
func (c *clientTLSCache) take(remoteAddr string) *TLSInfo {
	if c == nil || remoteAddr == "" {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[remoteAddr]
	if !ok {
		return nil
	}
	if time.Since(e.at) > clientTLSTTL {
		delete(c.m, remoteAddr)
		return nil
	}
	return cloneTLSInfo(e.info)
}

// tlsInfoFromClientConn 从一条「已握手的 tls.Server 连接」取 TLS 细节。
//
// 用于 handleConnect 里 tlsClient.Handshake 成功之后。
// conn 必须是 *tls.Conn（否则返回 nil，调用方无需特判）。
func tlsInfoFromClientConn(conn interface{}) *TLSInfo {
	tc, ok := conn.(*tls.Conn)
	if !ok || tc == nil {
		return nil
	}
	cs := tc.ConnectionState()
	if !cs.HandshakeComplete {
		return nil
	}
	ti := &TLSInfo{
		Version:       tlsVersionName(cs.Version),
		VersionID:     cs.Version,
		CipherSuite:   tls.CipherSuiteName(cs.CipherSuite),
		CipherSuiteID: cs.CipherSuite,
		ServerName:    cs.ServerName,
		ALPN:          cs.NegotiatedProtocol,
	}
	// 客户端腿：PeerCertificates 是**客户端**提供的证书链（mTLS 时非空）
	if len(cs.PeerCertificates) > 0 {
		ti.ClientCert = certInfoOf(cs.PeerCertificates[0])
	}
	return ti
}
