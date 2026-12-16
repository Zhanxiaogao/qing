package proxy

import (
	"crypto/sha1"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"strings"
)

// TLSInfo 记录一条 HTTPS 会话协商出的 TLS 细节。
//
// 汇总握手协议、加密套件与证书链信息，供会话详情「TLS/证书」区块展示。
// qing 本来在握手时**知道**这些值（tls.ConnectionState 里全有），但一个字段都不存，
// 于是详情页没有 TLS 区块，排查「为什么抓不到 / 证书对不对 / mTLS 发没发」时只能靠猜。
//
// 两条腿来源不同（语义差异很重要）：
// - 客户端腿（浏览器 ⇄ qing）：我们是 tls.Server。ConnectionState.PeerCertificates
// 是**客户端**提供的证书（mTLS 时非空）；ServerName 是客户端发来的 SNI。
// - 服务端腿（qing ⇄ 真实服务器）：上游走 http.Transport，拿不到 ConnectionState，
// 故在 TLSClientConfig.VerifyConnection 回调里采集（见 policy.go）。
// 该回调返回 nil ⇒ **不改变任何校验行为**，只是顺手记一笔。
// 这里 PeerCertificates 才是**真实站点**的证书链。
//
// 字段全部 omitempty。明文 HTTP 会话不产生 TLSInfo（nil），前端据此隐藏该区块。
type TLSInfo struct {
	Version   string `json:"version,omitempty"`   // "TLS 1.3"
	VersionID uint16 `json:"versionId,omitempty"` // 0x0304

	CipherSuite   string `json:"cipherSuite,omitempty"` // TLS_AES_128_GCM_SHA256
	CipherSuiteID uint16 `json:"cipherSuiteId,omitempty"`

	ServerName  string   `json:"serverName,omitempty"` // SNI
	ALPN        string   `json:"alpn,omitempty"`       // h2 / http/1.1
	ALPNOffered []string `json:"alpnOffered,omitempty"`

	// ServerCert 是**真实站点**的证书（取自服务端腿）。客户端腿拿到的是 qing 自签的叶子证书，
	// 那个对用户没意义，故不放进 ServerCert。
	ServerCert *CertInfo `json:"serverCert,omitempty"`
	// ClientCert 是客户端在 mTLS 里发出的证书（没有就是 nil）。
	ClientCert *CertInfo `json:"clientCert,omitempty"`

	// ChainLen 是服务端证书链长度（含叶证书）
	ChainLen int `json:"chainLen,omitempty"`
	// HandshakeError 非空表示这条连接的 TLS 握手失败（诊断「抓不到包」用）
	HandshakeError string `json:"handshakeError,omitempty"`
	// CertWarning 非空表示上游证书未通过系统根/主机名校验但已被放行（自签/过期/内网测试环境）
	CertWarning string `json:"certWarning,omitempty"`
}

// CertInfo 是证书的可读摘要。**不下发 PEM**（体积大且无必要）。
type CertInfo struct {
	Subject            string   `json:"subject,omitempty"`
	Issuer             string   `json:"issuer,omitempty"`
	CommonName         string   `json:"commonName,omitempty"`
	Organization       string   `json:"organization,omitempty"`
	OrganizationalUnit string   `json:"organizationalUnit,omitempty"`
	Country            string   `json:"country,omitempty"`
	StateOrProvince    string   `json:"stateOrProvince,omitempty"`
	Locality           string   `json:"locality,omitempty"`
	IssuerCommonName   string   `json:"issuerCommonName,omitempty"`
	SerialNumber       string   `json:"serialNumber,omitempty"`
	NotBefore          string   `json:"notBefore,omitempty"` // RFC3339
	NotAfter           string   `json:"notAfter,omitempty"`
	FingerprintSHA1    string   `json:"fingerprintSha1,omitempty"`
	FingerprintSHA256  string   `json:"fingerprintSha256,omitempty"`
	DNSNames           []string `json:"dnsNames,omitempty"`
	IsCA               bool     `json:"isCa,omitempty"`
}

// tlsVersionName 把 tls.VersionXxx 常量转成可读名。
// 未识别的版本返回 "0x%04X"（便于排查新版本）。
func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS10:
		return "TLS 1.0"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS13:
		return "TLS 1.3"
	}
	return fmt.Sprintf("0x%04X", v)
}

// certInfoOf 把 x509 证书摘要成 CertInfo。c 为 nil 时返回 nil。
func certInfoOf(c *x509.Certificate) *CertInfo {
	if c == nil {
		return nil
	}
	s1 := sha1.Sum(c.Raw)
	s256 := sha256.Sum256(c.Raw)
	ci := &CertInfo{
		Subject:            c.Subject.String(),
		Issuer:             c.Issuer.String(),
		CommonName:         c.Subject.CommonName,
		IssuerCommonName:   c.Issuer.CommonName,
		Country:            firstOf(c.Subject.Country),
		Organization:       firstOf(c.Subject.Organization),
		OrganizationalUnit: firstOf(c.Subject.OrganizationalUnit),
		StateOrProvince:    firstOf(c.Subject.Province),
		Locality:           firstOf(c.Subject.Locality),
		SerialNumber:       c.SerialNumber.Text(16),
		NotBefore:          c.NotBefore.UTC().Format("2006-01-02T15:04:05Z"),
		NotAfter:           c.NotAfter.UTC().Format("2006-01-02T15:04:05Z"),
		FingerprintSHA1:    strings.ToUpper(hex.EncodeToString(s1[:])),
		FingerprintSHA256:  strings.ToUpper(hex.EncodeToString(s256[:])),
		DNSNames:           c.DNSNames,
		IsCA:               c.IsCA,
	}
	return ci
}

// firstOf 取切片首元素（空切片返回 ""）。x509 的 Name 字段都是 []string。
func firstOf(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

// tlsInfoFromUpstream 从「服务端腿」的 ConnectionState 构造 TLSInfo。
//
// 这里是唯一能拿到**真实站点证书**的地方：
// cs.PeerCertificates[0] 就是目标服务器出示的叶证书。
//
// 由 policy.go 的 VerifyConnection 回调调用，回调返回 nil ⇒ 不改变校验结果。
func tlsInfoFromUpstream(cs tls.ConnectionState) *TLSInfo {
	ti := &TLSInfo{
		Version:       tlsVersionName(cs.Version),
		VersionID:     cs.Version,
		CipherSuite:   tls.CipherSuiteName(cs.CipherSuite),
		CipherSuiteID: cs.CipherSuite,
		ServerName:    cs.ServerName,
		ALPN:          cs.NegotiatedProtocol,
		ChainLen:      len(cs.PeerCertificates),
	}
	if len(cs.PeerCertificates) > 0 {
		ti.ServerCert = certInfoOf(cs.PeerCertificates[0])
	}
	if len(cs.VerifiedChains) > 0 {
		ti.ChainLen = len(cs.VerifiedChains[0])
	}
	return ti
}
