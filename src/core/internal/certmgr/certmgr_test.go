package certmgr

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeTestCA 造一张指定命名的自签 CA 写入 dir（模拟「某种命名的 CA 已存在」）。
func writeTestCA(t *testing.T, dir, cn, org string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ski, err := subjectKeyID(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{Organization: []string{org}, CommonName: cn},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
		SubjectKeyId:          ski,
		SignatureAlgorithm:    x509.SHA256WithRSA,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePEM(filepath.Join(dir, caPEMName), "CERTIFICATE", der); err != nil {
		t.Fatal(err)
	}
	if err := writePEM(filepath.Join(dir, caKeyName), "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key)); err != nil {
		t.Fatal(err)
	}
}

// —— 用户 定板「证书命名统一为 qing」。

// 已是 qing 命名的 CA 不应被重建（否则每次启动都换 CA，老设备永远失效）。
func TestKeepQingCANameUntouched(t *testing.T) {
	dir := t.TempDir()
	writeTestCA(t, dir, "qing Root CA", "qing")
	before, err := os.ReadFile(filepath.Join(dir, caPEMName))
	if err != nil {
		t.Fatal(err)
	}

	m, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.caCert.Subject.CommonName != "qing Root CA" {
		t.Fatalf("命名不应变化，实际 %q", m.caCert.Subject.CommonName)
	}
	after, _ := os.ReadFile(filepath.Join(dir, caPEMName))
	if string(before) != string(after) {
		t.Fatal("已是 qing 命名的 CA 被重建了 —— 会导致每台机器每次启动都换 CA")
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".legacy-") {
			t.Fatalf("不该产生归档文件，实际有 %s", e.Name())
		}
	}
}

// 首次运行（证书目录里没有 CA）应自动生成一张 qing 命名的 CA 并落盘。
// —— 用户 定板「去掉预置 CA，改为首次运行自动生成」：
// 预置 CA 意味着所有拿到包的人共用同一把 CA 私钥，谁拿到包就能伪造任意站点证书。
func TestGenerateCAOnFirstRun(t *testing.T) {
	dir := t.TempDir()
	// 模拟真实部署：certs 目录里可能残留旧版遗留的配置文件，不应干扰生成
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"port":8888}`), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager（空目录）: %v", err)
	}
	if got := m.caCert.Subject.CommonName; got != "qing Root CA" {
		t.Fatalf("首启生成的 CA 命名应为 qing Root CA，实际 %q", got)
	}
	if org := m.caCert.Subject.Organization; len(org) == 0 || org[0] != "qing" {
		t.Fatalf("首启生成的 CA 组织名应为 qing，实际 %v", org)
	}
	if len(m.caCert.SubjectKeyId) == 0 {
		t.Fatal("首启生成的 CA 必须带 SubjectKeyId（缺失会被 Windows/浏览器判定不可信）")
	}
	if !m.caCert.IsCA {
		t.Fatal("首启生成的证书必须是 CA")
	}
	if m.caCert.NotAfter.Before(time.Now().AddDate(9, 0, 0)) {
		t.Fatalf("CA 有效期应约 10 年，实际至 %s", m.caCert.NotAfter.Format("2006-01-02"))
	}
	// 私钥与证书都必须落盘 —— 否则下次启动又生成一张，已装证书的机器每重启一次就失效一次
	if !fileExists(filepath.Join(dir, caPEMName)) || !fileExists(filepath.Join(dir, caKeyName)) {
		entries, _ := os.ReadDir(dir)
		t.Fatalf("CA 证书与私钥都应落盘，实际目录内容=%v", entries)
	}

	// 二次启动必须复用同一张 CA（序列号不变）
	m2, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m2.caCert.SerialNumber.Cmp(m.caCert.SerialNumber) != 0 {
		t.Fatal("二次启动不应重建 CA —— 否则每次重启都会让已安装的证书失效")
	}
	// 首启路径本就没有旧 CA 可归档，不该产生 .legacy-* 文件
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".legacy-") {
			t.Fatalf("首启生成路径不该产生归档文件，实际有 %s", e.Name())
		}
	}

	// 每台机器各自独立生成（不再共享同一张预置 CA 私钥）
	dir2 := t.TempDir()
	m3, err := NewManager(dir2)
	if err != nil {
		t.Fatal(err)
	}
	if m3.caCert.SerialNumber.Cmp(m.caCert.SerialNumber) == 0 {
		t.Fatal("不同目录应生成各自独立的 CA —— 不应共用同一张预置 CA")
	}
	if string(m3.CAPEMBytes()) == string(m.CAPEMBytes()) {
		t.Fatal("不同目录生成的 CA 证书内容不应相同")
	}
}
