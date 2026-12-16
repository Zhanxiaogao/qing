package proxy

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"
)

// ① 非 TLS 连接不产生 TLSInfo（防假填充）
func TestTLSInfoFromClientConn_NilForNonTLS(t *testing.T) {
	if ti := tlsInfoFromClientConn(struct{}{}); ti != nil {
		t.Fatalf("非 tls.Conn 应返回 nil，实际 %+v", ti)
	}
	if ti := tlsInfoFromClientConn(nil); ti != nil {
		t.Fatalf("nil 应返回 nil，实际 %+v", ti)
	}
}

// ② 真实握手下，客户端腿能采到 版本/套件/ALPN
func TestTLSInfoFromClientConn_RealHandshake(t *testing.T) {
	cert := mustSelfSigned(t)
	srvCfg := &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{"h2", "http/1.1"}}
	cliCfg := &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2"}}

	ln, err := tls.Listen("tcp", "127.0.0.1:0", srvCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	done := make(chan *TLSInfo, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			done <- nil
			return
		}
		defer c.Close()
		tc := c.(*tls.Conn)
		if err := tc.Handshake(); err != nil {
			done <- nil
			return
		}
		done <- tlsInfoFromClientConn(tc)
	}()

	cc, err := tls.Dial("tcp", ln.Addr().String(), cliCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()

	select {
	case ti := <-done:
		if ti == nil {
			t.Fatal("握手成功但 TLSInfo 为 nil")
		}
		if ti.VersionID == 0 {
			t.Error("VersionID 为空")
		}
		if ti.CipherSuiteID == 0 {
			t.Error("CipherSuiteID 为空")
		}
		if ti.Version == "" {
			t.Error("Version 可读名为空")
		}
		if ti.ALPN != "h2" {
			t.Errorf("ALPN 应协商到 h2，实际 %q", ti.ALPN)
		}
		t.Logf("采集: version=%s cipher=%s alpn=%s", ti.Version, ti.CipherSuite, ti.ALPN)
	case <-time.After(5 * time.Second):
		t.Fatal("握手超时")
	}
}

// ③ attachTLSCollector 不能改变校验行为
func TestAttachTLSCollector_PreservesVerifyBehavior(t *testing.T) {
	s := New("127.0.0.1:0", nil)

	cfg := attachTLSCollector(nil, s)
	if cfg == nil {
		t.Fatal("nil 配置应返回可用 cfg")
	}
	if cfg.VerifyConnection == nil {
		t.Fatal("应挂上 VerifyConnection")
	}
	if cfg.InsecureSkipVerify {
		t.Error("默认不应跳过校验")
	}

	in := &tls.Config{InsecureSkipVerify: true}
	out := attachTLSCollector(in, s)
	if !out.InsecureSkipVerify {
		t.Error("InsecureSkipVerify 被改掉了")
	}
	if in.VerifyConnection != nil {
		t.Error("原 cfg 被就地修改了（应 Clone）")
	}

	called := false
	in2 := &tls.Config{VerifyConnection: func(tls.ConnectionState) error {
		called = true
		return nil
	}}
	out2 := attachTLSCollector(in2, s)
	_ = out2.VerifyConnection(tls.ConnectionState{})
	if !called {
		t.Error("原有的 VerifyConnection 没有被串联调用")
	}
}

// ④ 上游缓存：往返 / 过期 / 深拷贝
func TestUpstreamTLSCache_RoundTripAndClone(t *testing.T) {
	c := &upstreamTLSCache{m: make(map[string]*tlsEntry, 4)}
	c.store("a.example.com", &TLSInfo{
		Version: "TLS 1.3", VersionID: tls.VersionTLS13, ServerName: "a.example.com",
		ServerCert: &CertInfo{CommonName: "a.example.com", DNSNames: []string{"a.example.com"}},
	})

	got := c.take("a.example.com")
	if got == nil {
		t.Fatal("应命中")
	}
	if got.ServerCert == nil || got.ServerCert.CommonName != "a.example.com" {
		t.Fatalf("证书内容不对: %+v", got.ServerCert)
	}

	got.ServerCert.CommonName = "MUTATED"
	got.ServerCert.DNSNames[0] = "MUTATED"
	again := c.take("a.example.com")
	if again.ServerCert.CommonName != "a.example.com" {
		t.Error("缓存被外部修改污染（应深拷贝）")
	}
	if again.ServerCert.DNSNames[0] != "a.example.com" {
		t.Error("DNSNames 未深拷贝")
	}

	c.mu.Lock()
	c.m["a.example.com"].at = time.Now().Add(-2 * upstreamTLSTTL)
	c.mu.Unlock()
	if c.take("a.example.com") != nil {
		t.Error("过期条目应未命中")
	}
	if c.take("") != nil {
		t.Error("空 host 应返回 nil")
	}
}

// ⑤ cloneTLSInfo 深拷贝
func TestCloneTLSInfo_Deep(t *testing.T) {
	src := &TLSInfo{
		ALPNOffered: []string{"h2", "http/1.1"},
		ServerCert:  &CertInfo{CommonName: "srv", DNSNames: []string{"srv"}},
		ClientCert:  &CertInfo{CommonName: "cli", DNSNames: []string{"cli"}},
	}
	c := cloneTLSInfo(src)
	if c == src {
		t.Fatal("应返回新对象")
	}
	c.ALPNOffered[0] = "X"
	c.ServerCert.CommonName = "X"
	c.ClientCert.CommonName = "X"
	if src.ALPNOffered[0] != "h2" || src.ServerCert.CommonName != "srv" || src.ClientCert.CommonName != "cli" {
		t.Error("存在共享底层数据（深拷贝不彻底）")
	}
	if cloneTLSInfo(nil) != nil {
		t.Error("nil 应返回 nil")
	}
}

// ⑥ 客户端腿缓存往返
func TestClientTLSCache_RoundTrip(t *testing.T) {
	c := newClientTLSCache()
	c.store("1.2.3.4:5678", &TLSInfo{Version: "TLS 1.2", ClientCert: &CertInfo{CommonName: "cli"}})
	got := c.take("1.2.3.4:5678")
	if got == nil || got.Version != "TLS 1.2" {
		t.Fatalf("应命中，实际 %+v", got)
	}
	if got.ClientCert == nil || got.ClientCert.CommonName != "cli" {
		t.Error("客户端证书丢失")
	}
	if c.take("9.9.9.9:1") != nil {
		t.Error("未命中应返回 nil")
	}
	// nil receiver 安全
	var nilC *clientTLSCache
	if nilC.take("x") != nil {
		t.Error("nil receiver 应返回 nil")
	}
	nilC.store("x", &TLSInfo{})
}

// ⑦ 证书摘要字段齐全
func TestCertInfoOf_FillsFields(t *testing.T) {
	cert := mustSelfSigned(t)
	if cert.Leaf == nil {
		t.Fatal("测试证书没有 Leaf")
	}
	ci := certInfoOf(cert.Leaf)
	if ci == nil {
		t.Fatal("certInfoOf 返回 nil")
	}
	for k, v := range map[string]string{
		"CommonName": ci.CommonName, "SerialNumber": ci.SerialNumber,
		"FingerprintSHA1": ci.FingerprintSHA1, "FingerprintSHA256": ci.FingerprintSHA256,
		"NotBefore": ci.NotBefore, "NotAfter": ci.NotAfter,
		"IssuerCommonName": ci.IssuerCommonName,
	} {
		if v == "" {
			t.Errorf("%s 为空", k)
		}
	}
	if len(ci.FingerprintSHA256) != 64 {
		t.Errorf("SHA256 指纹长度应为 64，实际 %d", len(ci.FingerprintSHA256))
	}
	if len(ci.FingerprintSHA1) != 40 {
		t.Errorf("SHA1 指纹长度应为 40，实际 %d", len(ci.FingerprintSHA1))
	}
	if certInfoOf(nil) != nil {
		t.Error("nil 证书应返回 nil")
	}
	t.Logf("CN=%s issuer=%s notAfter=%s", ci.CommonName, ci.IssuerCommonName, ci.NotAfter)
}

// ---- 辅助：造一张自签证书（带 Leaf）----

func mustSelfSigned(t *testing.T) tls.Certificate {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(20261021),
		Subject: pkix.Name{
			CommonName:   "qing-test.example.com",
			Organization: []string{"qing"},
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"qing-test.example.com"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	cert.Leaf = leaf
	return cert
}
