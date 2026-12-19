package certmgr

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"testing"
	"time"
)

// upstreamCertForTest 造一张「上游真实证书」：只用于验证 SAN 复制逻辑，
// 不需要能被系统信任。
func upstreamCertForTest(t *testing.T, cn string, org []string, dns []string, ips []net.IP) *x509.Certificate {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("生成测试私钥失败: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(20261105),
		Subject:               pkix.Name{CommonName: cn, Organization: org},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		DNSNames:              dns,
		IPAddresses:           ips,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("生成测试证书失败: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("解析测试证书失败: %v", err)
	}
	return cert
}

// TestLeafCert_ParentSANFallback 锁住「拿不到上游证书」时的父域兜底：
// aliyun-oss-android 校验的是 endpoint 父域，而不是请求 Host。
func TestLeafCert_ParentSANFallback(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	leaf, err := m.LeafCert("demo-bucket.oss-cn-hangzhou.aliyuncs.com")
	if err != nil {
		t.Fatalf("LeafCert: %v", err)
	}
	cert, err := x509.ParseCertificate(leaf.Certificate[0])
	if err != nil {
		t.Fatalf("解析叶子证书: %v", err)
	}

	for _, host := range []string{
		"demo-bucket.oss-cn-hangzhou.aliyuncs.com", // 精确主机
		"oss-cn-hangzhou.aliyuncs.com",             // 直接父域（OSS SDK 校验的就是它）
		"other.oss-cn-hangzhou.aliyuncs.com",       // 父域通配
		"aliyuncs.com",                             // 再上一级
	} {
		if err := cert.VerifyHostname(host); err != nil {
			t.Errorf("VerifyHostname(%q) 应通过，实际 %v；DNSNames=%v", host, err, cert.DNSNames)
		}
	}
	if err := cert.VerifyHostname("example.com"); err == nil {
		t.Error("无关域名 example.com 不应通过")
	}
}

// TestLeafCert_UpstreamSANs 锁住「复制上游真实证书 SAN」的核心行为：
// 上游证书的 CN/SAN（含 *.aliyuncs.com）必须出现在 qing 签出的叶子里。
func TestLeafCert_UpstreamSANs(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	up := upstreamCertForTest(t,
		"cn-hangzhou.oss.aliyuncs.com",
		[]string{"Alibaba (China) Technology Co., Ltd."},
		[]string{
			"*.oss-cn-hangzhou.aliyuncs.com",
			"*.aliyuncs.com",
			"cn-hangzhou.oss.aliyuncs.com",
		},
		nil,
	)
	leaf, err := m.LeafCertWithUpstream("demo-bucket.oss-cn-hangzhou.aliyuncs.com", up)
	if err != nil {
		t.Fatalf("LeafCertWithUpstream: %v", err)
	}
	cert, err := x509.ParseCertificate(leaf.Certificate[0])
	if err != nil {
		t.Fatalf("解析叶子证书: %v", err)
	}

	for _, host := range []string{
		"demo-bucket.oss-cn-hangzhou.aliyuncs.com", // 请求 Host
		"oss-cn-hangzhou.aliyuncs.com",             // endpoint 父域
		"cn-hangzhou.oss.aliyuncs.com",             // 上游 CN
		"anything.aliyuncs.com",                    // 上游通配
	} {
		if err := cert.VerifyHostname(host); err != nil {
			t.Errorf("VerifyHostname(%q) 应通过，实际 %v；DNSNames=%v", host, err, cert.DNSNames)
		}
	}
	if cert.Subject.CommonName != "demo-bucket.oss-cn-hangzhou.aliyuncs.com" {
		t.Errorf("叶子 CN 应保持请求 Host，实际 %q", cert.Subject.CommonName)
	}
	if len(cert.Subject.Organization) == 0 || cert.Subject.Organization[0] != "Alibaba (China) Technology Co., Ltd." {
		t.Errorf("叶子 O 应复制上游，实际 %v", cert.Subject.Organization)
	}
}

// TestLeafCert_IPUnchanged 守住 IP 主机：只写 IPAddresses，不写 DNSNames。
func TestLeafCert_IPUnchanged(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	leaf, err := m.LeafCert("1.2.3.4")
	if err != nil {
		t.Fatalf("LeafCert: %v", err)
	}
	cert, err := x509.ParseCertificate(leaf.Certificate[0])
	if err != nil {
		t.Fatalf("解析叶子证书: %v", err)
	}
	if len(cert.DNSNames) != 0 {
		t.Errorf("IP 主机不应写 DNSNames，实际 %v", cert.DNSNames)
	}
	if len(cert.IPAddresses) != 1 || cert.IPAddresses[0].String() != "1.2.3.4" {
		t.Errorf("IPAddresses 应为 [1.2.3.4]，实际 %v", cert.IPAddresses)
	}
}
