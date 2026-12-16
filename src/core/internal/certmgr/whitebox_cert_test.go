package certmgr

// 白盒补测：certmgr 语句覆盖补齐。
//
// 安全红线：全部使用 t.TempDir 临时目录，绝不触碰系统/用户证书库、%APPDATA%、注册表。
// 仅通过直接调用包内未导出函数与 on-disk 文件构造边界，不安装/导入/删除任何真实证书。

import (
	"container/list"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---- 共享 CA（避免每个用例重复做昂贵的 2048 位 RSA 生成）----

var (
	sharedCAOnce sync.Once
	sharedCACert *x509.Certificate
	sharedCAKey  *rsa.PrivateKey
)

func sharedCA(t *testing.T) (*x509.Certificate, *rsa.PrivateKey) {
	t.Helper()
	sharedCAOnce.Do(func() {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		ski, err := subjectKeyID(&key.PublicKey)
		if err != nil {
			panic(err)
		}
		tmpl := &x509.Certificate{
			SerialNumber:          big.NewInt(time.Now().UnixNano()),
			Subject:               pkix.Name{Organization: []string{"qing"}, CommonName: "qing Root CA"},
			NotBefore:             time.Now().Add(-time.Hour),
			NotAfter:              time.Now().AddDate(10, 0, 0),
			KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
			BasicConstraintsValid: true,
			IsCA:                  true,
			SubjectKeyId:          ski,
			SignatureAlgorithm:    x509.SHA256WithRSA,
		}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
		if err != nil {
			panic(err)
		}
		sharedCACert, err = x509.ParseCertificate(der)
		if err != nil {
			panic(err)
		}
		sharedCAKey = key
	})
	return sharedCACert, sharedCAKey
}

// newMemManager 构造一个只走内存（不落盘）的 Manager，用于 LeafCert/signLeaf 用例。
func newMemManager(t *testing.T) *Manager {
	t.Helper()
	c, k := sharedCA(t)
	return &Manager{
		caCert:   c,
		caKey:    k,
		cache:    make(map[string]*leafEntry),
		lru:      list.New(),
		maxCache: 256,
	}
}

// ---- CAPEMPath / CAPEMBytes / CADERBytes 三态（文件可读 / 回退内存 / 全空）----
func TestCAPathAndBytes(t *testing.T) {
	dir := t.TempDir()
	m, err := NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if got := m.CAPEMPath(); got != filepath.Join(dir, caPEMName) {
		t.Fatalf("CAPEMPath=%q，期望 %q", got, filepath.Join(dir, caPEMName))
	}

	// 文件可读路径
	pb := m.CAPEMBytes()
	if blk, _ := pem.Decode(pb); blk == nil || blk.Type != "CERTIFICATE" {
		t.Fatal("CAPEMBytes 应为可解析的 CERTIFICATE PEM")
	}
	der := m.CADERBytes()
	if len(der) == 0 || string(der) != string(m.caCert.Raw) {
		t.Fatal("CADERBytes 应等于 caCert.Raw")
	}

	// 回退路径 A：文件不可读 + 内存证书可用 → 重新编码
	m2 := &Manager{caPEMPath: filepath.Join(dir, "no-such.pem"), caCert: m.caCert}
	if blk, _ := pem.Decode(m2.CAPEMBytes()); blk == nil || string(blk.Bytes) != string(m.caCert.Raw) {
		t.Fatal("CAPEMBytes 回退应重新编码内存中的 CA")
	}

	// 回退路径 B：文件不可读 + 无内存证书 → nil
	m3 := &Manager{caPEMPath: filepath.Join(dir, "nope.pem")}
	if m3.CAPEMBytes() != nil {
		t.Fatal("无内存证书且文件不可读时 CAPEMBytes 应返回 nil")
	}

	// CADERBytes 回退：caCert 为 nil → 从 PEM 解码
	m4 := &Manager{caPEMPath: filepath.Join(dir, caPEMName)}
	if string(m4.CADERBytes()) != string(m.caCert.Raw) {
		t.Fatal("CADERBytes 应能从 PEM 回退解码")
	}

	// CADERBytes 全空 → nil
	if (&Manager{}).CADERBytes() != nil {
		t.Fatal("caCert 与 PEM 均不可用时 CADERBytes 应返回 nil")
	}
}

// ---- loadCA 六条错误分支 + 正常加载 ----
func TestLoadCAErrors(t *testing.T) {
	dir := t.TempDir()
	m := &Manager{}
	garbage := filepath.Join(dir, "garbage.pem")
	if err := os.WriteFile(garbage, []byte("this is not pem"), 0o600); err != nil {
		t.Fatal(err)
	}

	// ① 证书文件不存在
	if err := m.loadCA(filepath.Join(dir, "no.pem"), filepath.Join(dir, "no.key")); err == nil || !strings.Contains(err.Error(), "读取 CA 证书失败") {
		t.Fatalf("期望「读取 CA 证书失败」，得到 %v", err)
	}
	// ② 证书非 PEM
	if err := m.loadCA(garbage, garbage); err == nil || !strings.Contains(err.Error(), "PEM 解析失败") {
		t.Fatalf("期望证书 PEM 解析失败，得到 %v", err)
	}
	// ③ 证书 PEM 合法但 DER 非法
	badDER := filepath.Join(dir, "badder.pem")
	if err := os.WriteFile(badDER, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("nope")}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.loadCA(badDER, badDER); err == nil || !strings.Contains(err.Error(), "证书解析失败") {
		t.Fatalf("期望证书解析失败，得到 %v", err)
	}

	// 合法 CA 落盘供后续分支使用
	cdir := t.TempDir()
	writeTestCA(t, cdir, "qing Root CA", "qing")
	certPath := filepath.Join(cdir, caPEMName)
	keyPath := filepath.Join(cdir, caKeyName)

	// ④ 私钥文件不存在
	if err := m.loadCA(certPath, filepath.Join(dir, "no.key")); err == nil || !strings.Contains(err.Error(), "读取 CA 私钥失败") {
		t.Fatalf("期望「读取 CA 私钥失败」，得到 %v", err)
	}
	// ⑤ 私钥非 PEM
	if err := m.loadCA(certPath, garbage); err == nil || !strings.Contains(err.Error(), "私钥 PEM 解析失败") {
		t.Fatalf("期望私钥 PEM 解析失败，得到 %v", err)
	}
	// ⑥ 私钥 PEM 合法但 PKCS1 非法
	badKey := filepath.Join(dir, "bad.key")
	if err := os.WriteFile(badKey, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: []byte("nope")}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := m.loadCA(certPath, badKey); err == nil || !strings.Contains(err.Error(), "私钥解析失败") {
		t.Fatalf("期望私钥解析失败，得到 %v", err)
	}

	// 正常加载
	if err := m.loadCA(certPath, keyPath); err != nil {
		t.Fatalf("正常加载应成功: %v", err)
	}
	if m.caCert == nil || m.caKey == nil {
		t.Fatal("加载后 caCert/caKey 都不应为 nil")
	}
}

// ---- NewManager 错误分支（建目录失败 / 已有 CA 非法）----
func TestNewManagerErrors(t *testing.T) {
	// ① dir 是一个已存在的普通文件 → MkdirAll 失败
	base := t.TempDir()
	fileAsDir := filepath.Join(base, "afile")
	if err := os.WriteFile(fileAsDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewManager(fileAsDir); err == nil || !strings.Contains(err.Error(), "创建证书目录失败") {
		t.Fatalf("期望「创建证书目录失败」，得到 %v", err)
	}

	// ② CA 文件存在但内容非法 → loadCA 失败并向上返回
	d2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(d2, caPEMName), []byte("bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d2, caKeyName), []byte("bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewManager(d2); err == nil {
		t.Fatal("CA 文件非法时 NewManager 应报错")
	}
}

// ---- NewManager：CA 证书目标路径为目录 → 首次生成时写盘失败 ----
func TestNewManagerGenerateCAError(t *testing.T) {
	dir := t.TempDir()
	// 在 CA 证书目标路径放一个目录：fileExists 判为非文件 → 跳过加载，
	// 进入首次生成；generateCA 写盘时 Rename 到该目录失败 → NewManager 返回错误。
	if err := os.Mkdir(filepath.Join(dir, caPEMName), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := NewManager(dir); err == nil {
		t.Fatal("CA 证书目标路径为目录时 NewManager 应报错（写盘失败）")
	}
}

// ---- generateCA 的两个 writePEM 失败分支 ----
func TestGenerateCAWriteErrors(t *testing.T) {
	dir := t.TempDir()
	m := &Manager{}

	// 证书父目录不存在 → 证书写盘失败
	if err := m.generateCA(filepath.Join(dir, "missing", "ca.pem"), filepath.Join(dir, "ca.key")); err == nil {
		t.Fatal("证书目标目录不存在时 generateCA 应报错")
	}
	// 私钥父目录不存在 → 私钥写盘失败（证书已先成功落盘）
	if err := m.generateCA(filepath.Join(dir, "ca2.pem"), filepath.Join(dir, "missing2", "ca.key")); err == nil {
		t.Fatal("私钥目标目录不存在时 generateCA 应报错")
	}
}

// ---- LeafCert：签发内容 / 缓存命中 / stripPort / IP 分支 ----
func TestLeafCertCacheAndVariants(t *testing.T) {
	m := newMemManager(t)

	c1, err := m.LeafCert("example.com")
	if err != nil {
		t.Fatalf("LeafCert: %v", err)
	}
	if c1 == nil || len(c1.Certificate) != 2 {
		t.Fatalf("叶子证书应含 leaf+CA 两段，实际 %d", len(c1.Certificate))
	}
	leaf, err := x509.ParseCertificate(c1.Certificate[0])
	if err != nil {
		t.Fatalf("解析叶子证书: %v", err)
	}
	if leaf.Subject.CommonName != "example.com" {
		t.Fatalf("叶子 CN 应为 example.com，实际 %q", leaf.Subject.CommonName)
	}
	if len(leaf.DNSNames) != 1 || leaf.DNSNames[0] != "example.com" {
		t.Fatalf("叶子 DNSNames=%v，期望 [example.com]", leaf.DNSNames)
	}
	if len(leaf.SubjectKeyId) == 0 || string(leaf.AuthorityKeyId) != string(m.caCert.SubjectKeyId) {
		t.Fatal("叶子必须带 SKI，且 AKI 指向 CA 的 SKI（否则链无法构建）")
	}

	// 缓存命中：同域名返回同一对象（区分「命中缓存」与「重新签发」）
	if c2, _ := m.LeafCert("example.com"); c2 != c1 {
		t.Fatal("同域名应命中缓存返回同一证书对象")
	}
	// stripPort：带端口 host 归一到同一缓存键
	if c3, _ := m.LeafCert("example.com:443"); c3 != c1 {
		t.Fatal("带端口 host 应 stripPort 后命中同一缓存")
	}

	// IP 分支：写入 IPAddresses 而非 DNSNames
	cip, err := m.LeafCert("127.0.0.1")
	if err != nil {
		t.Fatalf("LeafCert(IP): %v", err)
	}
	lip, err := x509.ParseCertificate(cip.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(lip.IPAddresses) != 1 || !lip.IPAddresses[0].Equal(net.ParseIP("127.0.0.1")) {
		t.Fatalf("IP host 应写入 IPAddresses，实际 %v", lip.IPAddresses)
	}
	if len(lip.DNSNames) != 0 {
		t.Fatalf("IP host 不应写 DNSNames，实际 %v", lip.DNSNames)
	}
}

// ---- LeafCert：LRU 淘汰 + 最近访问保护 ----
func TestLeafCertLRUEviction(t *testing.T) {
	m := newMemManager(t)
	m.maxCache = 2

	if _, err := m.LeafCert("a.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.LeafCert("b.test"); err != nil {
		t.Fatal(err)
	}
	// 再访问 a → a 成为最近使用
	if _, err := m.LeafCert("a.test"); err != nil {
		t.Fatal(err)
	}
	// 插入 c → 应淘汰最久未用的 b
	if _, err := m.LeafCert("c.test"); err != nil {
		t.Fatal(err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.cache) != 2 {
		t.Fatalf("缓存上限 2，实际 %d", len(m.cache))
	}
	if _, ok := m.cache["b.test"]; ok {
		t.Fatal("b.test 应被淘汰（最久未用）")
	}
	if _, ok := m.cache["a.test"]; !ok {
		t.Fatal("a.test 应保留（刚被访问）")
	}
	if _, ok := m.cache["c.test"]; !ok {
		t.Fatal("c.test 应存在")
	}
}

// ---- LeafCert：非正常上限（maxCache<0）触发 old==nil 的防御性 break ----
func TestLeafCertCacheLimitNonPositive(t *testing.T) {
	m := newMemManager(t)
	m.maxCache = -1 // 非正常上限：淘汰循环应命中 old==nil 分支而不 panic
	if _, err := m.LeafCert("neg.test"); err != nil {
		t.Fatalf("LeafCert: %v", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.cache) != 0 || m.lru.Len() != 0 {
		t.Fatalf("maxCache=-1 时缓存与 LRU 都应为空，实际 cache=%d lru=%d", len(m.cache), m.lru.Len())
	}
}

// ---- signLeaf：叶子有效期不得超过 CA（clamp 分支）----
func TestSignLeafClampsNotAfterToCA(t *testing.T) {
	// 造一张 30 天后到期的 CA
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ski, err := subjectKeyID(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	caNotAfter := time.Now().AddDate(0, 0, 30)
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{Organization: []string{"qing"}, CommonName: "qing Root CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              caNotAfter,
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
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{caCert: ca, caKey: key, cache: make(map[string]*leafEntry), lru: list.New(), maxCache: 256}

	c, err := m.LeafCert("clamp.test")
	if err != nil {
		t.Fatalf("LeafCert: %v", err)
	}
	leaf, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if leaf.NotAfter.After(ca.NotAfter) {
		t.Fatalf("叶子有效期不得晚于 CA：leaf=%s ca=%s", leaf.NotAfter, ca.NotAfter)
	}
	if !leaf.NotAfter.Before(time.Now().AddDate(0, 6, 0)) {
		t.Fatalf("叶子到期应被 clamp 到 CA 前，实际 %s", leaf.NotAfter)
	}
}

// ---- signLeaf/LeafCert：同域名并发只签一张（串行签发 + 缓存复检）----
func TestLeafCertConcurrentSameHost(t *testing.T) {
	m := newMemManager(t)
	const n = 16
	var wg sync.WaitGroup
	results := make([]*tls.Certificate, n)
	errs := make([]error, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = m.LeafCert("conc.test")
		}(i)
	}
	close(start)
	wg.Wait()

	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("并发签发失败[%d]: %v", i, errs[i])
		}
		if results[i] != results[0] {
			t.Fatalf("并发同域名应返回同一证书对象[%d]（防止重复签发）", i)
		}
	}
}

// ---- LeafCert：signLeaf 失败应带上下文向上传播，且不污染缓存 ----
func TestLeafCertSignErrorPropagates(t *testing.T) {
	c, _ := sharedCA(t)
	// 用一把「与 CA 证书不匹配」的私钥（有效但不同）：
	// x509.CreateCertificate 会因 provided PrivateKey doesn't match parent's PublicKey 返回错误，
	// 该错误须经 signLeaf 传播到 LeafCert（不得吞掉），且失败不得写缓存。
	// 位数用 2048 而不是 512：go1.24 起 crypto/rsa 拒绝小于 1024 位的密钥
	// （"512-bit keys are insecure"），本仓 2026-10 从 go1.21 升到 go1.25 后
	// 512 会直接让这行 Fatal。这里只需要「另一把有效私钥」，位数无关测试意图。
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{
		caCert:   c,
		caKey:    other,
		cache:    make(map[string]*leafEntry),
		lru:      list.New(),
		maxCache: 256,
	}
	cert, err := m.LeafCert("err.test")
	if err == nil {
		t.Fatal("CA 私钥与证书不匹配时 LeafCert 应返回错误")
	}
	if cert != nil {
		t.Fatal("签发失败时不应返回证书")
	}
	if !strings.Contains(err.Error(), "签发叶子证书失败") {
		t.Fatalf("错误应带上下文「签发叶子证书失败」，实际 %v", err)
	}
	m.mu.Lock()
	n := len(m.cache)
	m.mu.Unlock()
	if n != 0 {
		t.Fatalf("签发失败不应写入缓存，实际 %d 条", n)
	}
}

// ---- writePEM：临时文件创建失败 / rename 到目录失败 / .key 分支 ----
func TestWritePEMErrors(t *testing.T) {
	dir := t.TempDir()

	// ① 父目录不存在 → CreateTemp 失败
	if err := writePEM(filepath.Join(dir, "nosub", "x.pem"), "CERTIFICATE", []byte("d")); err == nil {
		t.Fatal("父目录不存在时 writePEM 应报错")
	}

	// ② 目标路径是一个已存在的目录 → Rename 失败
	target := filepath.Join(dir, "a-directory")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writePEM(target, "CERTIFICATE", []byte("d")); err == nil {
		t.Fatal("目标为目录时 Rename 应失败")
	}

	// ③ .key 分支 + 正常写出内容可解析
	kp := filepath.Join(dir, "k.key")
	if err := writePEM(kp, "RSA PRIVATE KEY", []byte("payload")); err != nil {
		t.Fatalf("writePEM(.key): %v", err)
	}
	data, err := os.ReadFile(kp)
	if err != nil {
		t.Fatal(err)
	}
	if blk, _ := pem.Decode(data); blk == nil || blk.Type != "RSA PRIVATE KEY" || string(blk.Bytes) != "payload" {
		t.Fatalf(".key 内容应为可解析的 RSA PRIVATE KEY PEM，实际 %q", data)
	}
}
