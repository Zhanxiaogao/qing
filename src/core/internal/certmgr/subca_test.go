package certmgr

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"math/big"
	"path/filepath"
	"testing"
	"time"
)

func TestIssueAndInstallSubCAChainVerify(t *testing.T) {
	deskDir := t.TempDir()
	mobDir := t.TempDir()

	desk, err := NewManager(deskDir)
	if err != nil {
		t.Fatalf("desktop NewManager: %v", err)
	}
	mob, err := NewManager(mobDir)
	if err != nil {
		t.Fatalf("mobile NewManager: %v", err)
	}

	// 初始自主模式：手机和电脑的根 CA 必须不同（且 SubjectHash 不同）
	deskSum := md5.Sum(desk.caCert.RawSubject)
	mobSum := md5.Sum(mob.caCert.RawSubject)
	if binary.LittleEndian.Uint32(deskSum[:4]) == binary.LittleEndian.Uint32(mobSum[:4]) {
		t.Fatalf("桌面端与手机自主模式根 CA 的 Subject Hash 不应相同")
	}

	// 桌面端为手机签发专属二级子 CA
	bundle, err := desk.IssueSubCA("pixel-test-01", "Pixel 9")
	if err != nil {
		t.Fatalf("IssueSubCA: %v", err)
	}
	if bundle.RootUpgraded {
		t.Fatalf("新建根 CA 已支持 MaxPathLen=1，不应触发升级")
	}

	// 手机端安装二级子 CA
	if err := mob.InstallSubCA(bundle.RootPEM, bundle.SubCertPEM, bundle.SubKeyPEM, "MyPC"); err != nil {
		t.Fatalf("InstallSubCA: %v", err)
	}
	if src, name := mob.ActiveSource(); src != "collab" || name != "MyPC" {
		t.Fatalf("ActiveSource got (%q, %q), want (collab, MyPC)", src, name)
	}

	// 手机本地签发叶子证书：只信任桌面根 CA，必须能通过完整 TLS 链校验
	leaf, err := mob.LeafCert("api.example.com")
	if err != nil {
		t.Fatalf("LeafCert: %v", err)
	}
	if len(leaf.Certificate) < 2 {
		t.Fatalf("子 CA 模式叶子证书应携带中间证书链，实际 len=%d", len(leaf.Certificate))
	}
	leafCert, err := x509.ParseCertificate(leaf.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	inters := x509.NewCertPool()
	for _, der := range leaf.Certificate[1:] {
		c, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		inters.AddCert(c)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(desk.CAPEMBytes()) {
		t.Fatal("append desktop root PEM failed")
	}
	if _, err := leafCert.Verify(x509.VerifyOptions{
		DNSName:       "api.example.com",
		Roots:         roots,
		Intermediates: inters,
	}); err != nil {
		t.Fatalf("使用桌面根 CA 校验手机二级子 CA 签发的叶子证书失败: %v", err)
	}

	// 重启手机内核应自动恢复协同二级子 CA
	mobReload, err := NewManager(mobDir)
	if err != nil {
		t.Fatalf("reload mobile NewManager: %v", err)
	}
	if src, _ := mobReload.ActiveSource(); src != "collab" {
		t.Fatalf("重启后应保持 collab 来源，实际 %q", src)
	}

	// 解绑并重新生成自主独立 CA
	if err := mobReload.ClearSubCA(true); err != nil {
		t.Fatalf("ClearSubCA: %v", err)
	}
	if src, _ := mobReload.ActiveSource(); src != "standalone" {
		t.Fatalf("ClearSubCA 后应切回 standalone，实际 %q", src)
	}
	if mobReload.CAInfo().SHA256 == desk.CAInfo().SHA256 {
		t.Fatalf("切回自主模式后不应继续使用桌面端根 CA 指纹")
	}
}

func TestLegacyMaxPathLenZeroAutoUpgradesOnIssueSubCA(t *testing.T) {
	dir := t.TempDir()
	writeTestCA(t, dir, "qing Root CA", "qing")
	m, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	oldFP := m.CAInfo().SHA256
	bundle, err := m.IssueSubCA("dev1", "TestPhone")
	if err != nil {
		t.Fatalf("IssueSubCA on legacy CA failed: %v", err)
	}
	if !bundle.RootUpgraded {
		t.Fatalf("老版 MaxPathLenZero CA 签发子 CA 时应自动升级 RootUpgraded=true")
	}
	if m.CAInfo().SHA256 == oldFP {
		t.Fatalf("升级后应产生新的根 CA 指纹")
	}
}

func TestExpiredCAAutoRegenerated(t *testing.T) {
	dir := t.TempDir()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ski, _ := subjectKeyID(&key.PublicKey)
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(999),
		Subject:               pkix.Name{Organization: []string{"qing"}, CommonName: "qing Root CA"},
		NotBefore:             time.Now().AddDate(-2, 0, 0),
		NotAfter:              time.Now().Add(-time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		SubjectKeyId:          ski,
		SignatureAlgorithm:    x509.SHA256WithRSA,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	_ = writePEM(filepath.Join(dir, caPEMName), "CERTIFICATE", der)
	_ = writePEM(filepath.Join(dir, caKeyName), "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key))

	m, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.CAInfo().Expired {
		t.Fatalf("过期 CA 应在启动时自动重新生成有效证书")
	}
}
