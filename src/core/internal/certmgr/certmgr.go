// Package certmgr 负责 MITM 代理所需的证书管理：
// 1. 生成并持久化一个自签名的根 CA（用户需手动信任它）
// 2. 按访问的域名动态签发叶子证书（内存缓存，避免重复生成）
//
// 这是 HTTPS 中间人抓包的核心：代理用根 CA 为每个目标域名
// 即时签发一张证书，从而让客户端认为自己在和真实服务器通信。
package certmgr

import (
	"container/list"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Manager 持有根 CA（或协同签发的二级子 CA）并缓存已签发的叶子证书。
//
// 两种签发形态：
//   - 独立根 CA 模式（默认/桌面端/手机自主模式）：caCert == rootCert，chain = [caCert.Raw]；
//   - 协同二级子 CA 模式（手机配对桌面端后）：caCert = 桌面根 CA 签发的专属子 CA，
//     rootCert = 桌面根 CA，chain = [subCA.Raw, rootCA.Raw]；
//     此时对外导出的根证书（CAPEMBytes/CADERBytes/CAPEMPath）始终指向桌面根 CA，
//     手机只需安装这一张根证书即可同时覆盖协同抓包与后续本地单体抓包。
type Manager struct {
	dir         string
	caCert      *x509.Certificate // 当前用于签发叶子证书的 CA（独立根 CA 或协同二级子 CA）
	caKey       *rsa.PrivateKey
	rootCert    *x509.Certificate // 信任锚根 CA（独立模式 == caCert；协同子 CA 模式 == 桌面根 CA）
	caPEMPath   string            // 独立根 CA PEM 路径
	rootPEMPath string            // 当前对外生效的根 CA PEM 路径
	source      string            // "standalone" | "collab"
	desktopName string            // 协同来源桌面端名称（仅 source=="collab" 时非空）
	caChainDER  [][]byte          // 附带在叶子证书后的中间/根链 DER

	// 完整性修复 #7：改用「全互斥锁 + LRU 上限」取代裸 RWMutex + 无界 map。
	// 原写法「RLock 查 → 放锁 → 签发 → Lock 写」是检查后使用（TOCTOU）竞态：
	// 同一域名并发请求会各自签一张 2048 位 RSA 证书（白烧 CPU，且后写覆盖先写）；
	// 且 map 没有上限，长时间跑会持续吃内存。
	mu       sync.Mutex
	cache    map[string]*leafEntry
	lru      *list.List
	maxCache int
}

type leafEntry struct {
	host string
	cert *tls.Certificate
	elem *list.Element
}

// ---- 证书文件名 ----
const (
	caPEMName        = "qing-ca.pem"
	caKeyName        = "qing-ca.key"
	collabRootName   = "qing-collab-root.pem"
	collabSubCAName  = "qing-collab-subca.pem"
	collabSubKeyName = "qing-collab-subca.key"
	collabMetaName   = "qing-collab-meta.json"
)

type collabCAMeta struct {
	DesktopName string `json:"desktopName"`
	PairedAt    int64  `json:"pairedAt"`
}

// SubCABundle 是桌面端为配对手机签发的专属二级子 CA 载荷。
type SubCABundle struct {
	RootPEM      []byte
	SubCertPEM   []byte
	SubKeyPEM    []byte
	RootSHA256   string
	RootUpgraded bool
}

// NewManager 加载或创建根 CA。dir 用于持久化 CA 文件。
// 若目录中存在有效且未过期的协同二级子 CA，会自动启用协同共享信任链。
func NewManager(dir string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建证书目录失败: %w", err)
	}
	m := &Manager{
		dir:         dir,
		cache:       make(map[string]*leafEntry),
		lru:         list.New(),
		maxCache:    256,
		caPEMPath:   filepath.Join(dir, caPEMName),
		rootPEMPath: filepath.Join(dir, caPEMName),
		source:      "standalone",
	}
	keyPath := filepath.Join(dir, caKeyName)

	// 优先检测是否已有有效的协同二级子 CA（手机端配对桌面端后后续本地抓包复用同一根信任链）
	if m.tryLoadCollabSubCA() {
		return m, nil
	}

	if fileExists(m.caPEMPath) && fileExists(keyPath) {
		if err := m.loadCA(m.caPEMPath, keyPath); err != nil {
			return nil, err
		}
		// 旧版本生成的 CA 缺少 SubjectKeyId 或已过期 ⇒ 自动重新生成。
		if len(m.caCert.SubjectKeyId) == 0 || time.Now().After(m.caCert.NotAfter) {
			if err := m.generateCA(m.caPEMPath, keyPath); err != nil {
				return nil, err
			}
		}
		m.setStandaloneRootLocked()
		return m, nil
	}
	if err := m.generateCA(m.caPEMPath, keyPath); err != nil {
		return nil, err
	}
	m.setStandaloneRootLocked()
	return m, nil
}

func (m *Manager) setStandaloneRootLocked() {
	m.rootCert = m.caCert
	m.rootPEMPath = m.caPEMPath
	m.source = "standalone"
	m.desktopName = ""
	if m.caCert != nil {
		m.caChainDER = [][]byte{m.caCert.Raw}
	} else {
		m.caChainDER = nil
	}
}

func (m *Manager) tryLoadCollabSubCA() bool {
	rootPath := filepath.Join(m.dir, collabRootName)
	subCertPath := filepath.Join(m.dir, collabSubCAName)
	subKeyPath := filepath.Join(m.dir, collabSubKeyName)
	if !fileExists(rootPath) || !fileExists(subCertPath) || !fileExists(subKeyPath) {
		return false
	}
	rootCert, err := parseCertPEMFile(rootPath)
	if err != nil || time.Now().After(rootCert.NotAfter) {
		return false
	}
	subCert, err := parseCertPEMFile(subCertPath)
	if err != nil || time.Now().After(subCert.NotAfter) {
		return false
	}
	subKey, err := parseRSAKeyPEMFile(subKeyPath)
	if err != nil {
		return false
	}
	var meta collabCAMeta
	if raw, err := os.ReadFile(filepath.Join(m.dir, collabMetaName)); err == nil {
		_ = json.Unmarshal(raw, &meta)
	}
	m.caCert = subCert
	m.caKey = subKey
	m.rootCert = rootCert
	m.rootPEMPath = rootPath
	m.source = "collab"
	m.desktopName = meta.DesktopName
	m.caChainDER = [][]byte{subCert.Raw, rootCert.Raw}
	return true
}

func parseCertPEMFile(path string) (*x509.Certificate, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(raw)
	if blk == nil {
		return nil, fmt.Errorf("PEM 解析失败: %s", path)
	}
	return x509.ParseCertificate(blk.Bytes)
}

func parseRSAKeyPEMFile(path string) (*rsa.PrivateKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	blk, _ := pem.Decode(raw)
	if blk == nil {
		return nil, fmt.Errorf("私钥 PEM 解析失败: %s", path)
	}
	return x509.ParsePKCS1PrivateKey(blk.Bytes)
}

// ActiveSource 返回当前证书来源（"standalone" | "collab"）及协同桌面名称。
func (m *Manager) ActiveSource() (string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.source == "" {
		return "standalone", ""
	}
	return m.source, m.desktopName
}

// CAPEMPath 返回当前对外生效的根 CA 证书 PEM 文件路径（供用户安装信任）。
func (m *Manager) CAPEMPath() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rootPEMPath != "" {
		return m.rootPEMPath
	}
	return m.caPEMPath
}

// CAPEMBytes 返回当前根 CA 证书的 PEM 字节（用于导出给 iOS/安卓安装，仅公钥证书）。
func (m *Manager) CAPEMBytes() []byte {
	m.mu.Lock()
	path := m.rootPEMPath
	if path == "" {
		path = m.caPEMPath
	}
	root := m.rootCert
	if root == nil {
		root = m.caCert
	}
	m.mu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		if root != nil {
			return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: root.Raw})
		}
		return nil
	}
	return data
}

// CADERBytes 返回当前根 CA 证书的 DER 字节（.crt，iOS 安装更友好）。
func (m *Manager) CADERBytes() []byte {
	m.mu.Lock()
	root := m.rootCert
	if root == nil {
		root = m.caCert
	}
	m.mu.Unlock()

	if root != nil {
		return root.Raw
	}
	// 回退：从 PEM 解码
	if b, _ := pem.Decode(m.CAPEMBytes()); b != nil {
		return b.Bytes
	}
	return nil
}

// CAInfo 是根 CA 的结构化摘要信息（用于界面展示与指纹核对）。
type CAInfo struct {
	Subject     string `json:"subject"`
	SHA1        string `json:"sha1"`
	SHA256      string `json:"sha256"`
	NotBefore   string `json:"notBefore"`
	NotAfter    string `json:"notAfter"`
	Expired     bool   `json:"expired"`
	Source      string `json:"source"`
	DesktopName string `json:"desktopName,omitempty"`
}

// CAInfo 返回当前根 CA 的元信息与指纹。
func (m *Manager) CAInfo() CAInfo {
	m.mu.Lock()
	cert := m.rootCert
	if cert == nil {
		cert = m.caCert
	}
	src := m.source
	desk := m.desktopName
	m.mu.Unlock()
	if cert == nil {
		if der := m.CADERBytes(); len(der) > 0 {
			cert, _ = x509.ParseCertificate(der)
		}
	}
	if cert == nil {
		return CAInfo{Source: src, DesktopName: desk}
	}
	s1 := sha1.Sum(cert.Raw)
	s256 := sha256.Sum256(cert.Raw)
	subj := strings.TrimSpace(cert.Subject.CommonName)
	if subj == "" {
		subj = cert.Subject.String()
	}
	if src == "" {
		src = "standalone"
	}
	return CAInfo{
		Subject:     subj,
		SHA1:        fmt.Sprintf("%X", s1),
		SHA256:      fmt.Sprintf("%X", s256),
		NotBefore:   cert.NotBefore.Local().Format("2006-01-02"),
		NotAfter:    cert.NotAfter.Local().Format("2006-01-02"),
		Expired:     time.Now().After(cert.NotAfter),
		Source:      src,
		DesktopName: desk,
	}
}

func (m *Manager) clearLeafCacheLocked() {
	m.cache = make(map[string]*leafEntry)
	m.lru.Init()
}

// RegenerateCA 强制重新生成一张全新的独立根 CA（用于桌面端重装/重置或手动换证），
// 同时清空叶子证书缓存。
func (m *Manager) RegenerateCA() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.generateCA(m.caPEMPath, filepath.Join(m.dir, caKeyName)); err != nil {
		return err
	}
	m.setStandaloneRootLocked()
	m.clearLeafCacheLocked()
	return nil
}

// IssueSubCA 由桌面端根 CA 为指定移动设备签发一张专属二级子 CA（MaxPathLen=0，只能签叶子）。
// 若当前桌面端根 CA 是早期版本生成的 MaxPathLenZero=true（无法签二级 CA），会自动平滑升级为
// 支持一级子 CA（MaxPathLen=1）的新根 CA，并通过 RootUpgraded=true 告知调用方。
func (m *Manager) IssueSubCA(deviceID, deviceName string) (*SubCABundle, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.caCert == nil || m.caKey == nil {
		return nil, fmt.Errorf("根 CA 尚未初始化")
	}

	rootUpgraded := false
	// 老版本根 CA 带 MaxPathLenZero=true 会导致 Conscrypt/BoringSSL 拒绝二级子 CA，自动升级
	if (m.caCert.MaxPathLen == 0 && m.caCert.MaxPathLenZero) || time.Now().After(m.caCert.NotAfter) {
		if err := m.generateCA(m.caPEMPath, filepath.Join(m.dir, caKeyName)); err != nil {
			return nil, fmt.Errorf("升级根 CA 以支持二级子 CA 失败: %w", err)
		}
		m.setStandaloneRootLocked()
		m.clearLeafCacheLocked()
		rootUpgraded = true
	}

	subKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("生成二级子 CA 私钥失败: %w", err)
	}
	serial, err := randSerial()
	if err != nil {
		return nil, err
	}
	ski, err := subjectKeyID(&subKey.PublicKey)
	if err != nil {
		return nil, err
	}

	devTag := strings.TrimSpace(deviceID)
	if devTag == "" {
		devTag = randomTagHex(6)
	}
	cn := "qing Mobile Sub CA"
	if dn := strings.TrimSpace(deviceName); dn != "" {
		if len(dn) > 40 {
			dn = dn[:40]
		}
		cn = "qing Mobile Sub CA (" + dn + ")"
	}

	notAfter := time.Now().AddDate(5, 0, 0)
	if !m.caCert.NotAfter.IsZero() && notAfter.After(m.caCert.NotAfter) {
		notAfter = m.caCert.NotAfter.Add(-time.Hour)
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			Organization:       []string{"qing"},
			OrganizationalUnit: []string{"mobile-subca-" + devTag},
			CommonName:         cn,
		},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
		SubjectKeyId:          ski,
		AuthorityKeyId:        m.caCert.SubjectKeyId,
		SignatureAlgorithm:    x509.SHA256WithRSA,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, m.caCert, &subKey.PublicKey, m.caKey)
	if err != nil {
		return nil, fmt.Errorf("签发二级子 CA 失败: %w", err)
	}

	rootPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: m.caCert.Raw})
	subCertPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	subKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(subKey)})
	sum := sha256.Sum256(m.caCert.Raw)

	return &SubCABundle{
		RootPEM:      rootPEM,
		SubCertPEM:   subCertPEM,
		SubKeyPEM:    subKeyPEM,
		RootSHA256:   fmt.Sprintf("%X", sum),
		RootUpgraded: rootUpgraded,
	}, nil
}

// InstallSubCA 在移动端落盘并热切换至桌面端签发的专属二级子 CA：
// 后续手机本地单体抓包会用该子 CA 签发叶子并附带完整链 [leaf, subCA, rootCA]，
// 从而与协同模式共享同一张已安装的桌面根 CA 证书。
func (m *Manager) InstallSubCA(rootPEM, subCertPEM, subKeyPEM []byte, desktopName string) error {
	rb, _ := pem.Decode(rootPEM)
	if rb == nil {
		return fmt.Errorf("无效的桌面根 CA PEM")
	}
	rootCert, err := x509.ParseCertificate(rb.Bytes)
	if err != nil {
		return fmt.Errorf("解析桌面根 CA 失败: %w", err)
	}
	sb, _ := pem.Decode(subCertPEM)
	if sb == nil {
		return fmt.Errorf("无效的二级子 CA PEM")
	}
	subCert, err := x509.ParseCertificate(sb.Bytes)
	if err != nil {
		return fmt.Errorf("解析二级子 CA 失败: %w", err)
	}
	kb, _ := pem.Decode(subKeyPEM)
	if kb == nil {
		return fmt.Errorf("无效的二级子 CA 私钥 PEM")
	}
	subKey, err := x509.ParsePKCS1PrivateKey(kb.Bytes)
	if err != nil {
		return fmt.Errorf("解析二级子 CA 私钥失败: %w", err)
	}
	// 校验子 CA 确由该桌面根 CA 签发
	if err := subCert.CheckSignatureFrom(rootCert); err != nil {
		return fmt.Errorf("二级子 CA 签名校验失败: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	rootPath := filepath.Join(m.dir, collabRootName)
	subCertPath := filepath.Join(m.dir, collabSubCAName)
	subKeyPath := filepath.Join(m.dir, collabSubKeyName)

	if err := writePEM(rootPath, "CERTIFICATE", rootCert.Raw); err != nil {
		return err
	}
	if err := writePEM(subCertPath, "CERTIFICATE", subCert.Raw); err != nil {
		return err
	}
	if err := writePEM(subKeyPath, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(subKey)); err != nil {
		return err
	}
	metaBytes, _ := json.Marshal(collabCAMeta{
		DesktopName: strings.TrimSpace(desktopName),
		PairedAt:    time.Now().Unix(),
	})
	_ = os.WriteFile(filepath.Join(m.dir, collabMetaName), metaBytes, 0o644)

	m.caCert = subCert
	m.caKey = subKey
	m.rootCert = rootCert
	m.rootPEMPath = rootPath
	m.source = "collab"
	m.desktopName = strings.TrimSpace(desktopName)
	m.caChainDER = [][]byte{subCert.Raw, rootCert.Raw}
	m.clearLeafCacheLocked()
	return nil
}

// ClearSubCA 解除协同共享子 CA 并切回本机自主独立根 CA；
// 当 regenerateStandalone=true 或本机尚未生成过独立 CA 时，会生成一张全新的独立根 CA。
func (m *Manager) ClearSubCA(regenerateStandalone bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, name := range []string{collabRootName, collabSubCAName, collabSubKeyName, collabMetaName} {
		_ = os.Remove(filepath.Join(m.dir, name))
	}
	keyPath := filepath.Join(m.dir, caKeyName)
	if regenerateStandalone || !fileExists(m.caPEMPath) || !fileExists(keyPath) {
		if err := m.generateCA(m.caPEMPath, keyPath); err != nil {
			return err
		}
	} else {
		if err := m.loadCA(m.caPEMPath, keyPath); err != nil || len(m.caCert.SubjectKeyId) == 0 || time.Now().After(m.caCert.NotAfter) {
			if err := m.generateCA(m.caPEMPath, keyPath); err != nil {
				return err
			}
		}
	}
	m.setStandaloneRootLocked()
	m.clearLeafCacheLocked()
	return nil
}

func randomTagHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// generateCA 生成一张自签名、有效期 10 年的根 CA。
//
// 关键点（决定 Windows/Chrome 是否信任）：
// - 必须带 SubjectKeyId（SKI）：现代浏览器与 Windows 证书链校验要求根证书有 SKI，
// 缺失会被判定为「不可信」。
// - KeyUsage 必须含 CertSign（签发子证书）与 CRLSign。
// - BasicConstraints 必须 IsCA=true。
// - 签名算法用 SHA-256。
func (m *Manager) generateCA(certPath, keyPath string) error {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("生成 CA 私钥失败: %w", err)
	}

	serial, err := randSerial()
	if err != nil {
		return err
	}

	ski, err := subjectKeyID(&key.PublicKey)
	if err != nil {
		return err
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			Organization:       []string{"qing"},
			OrganizationalUnit: []string{"qing-" + randomTagHex(6)}, // 每次全新安装/不同设备独立 Subject，避免跨机或重装复用冲突
			CommonName:         "qing Root CA",
		},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1, // 允许为协同配对的移动设备签发 1 级专属中间子 CA
		MaxPathLenZero:        false,
		SubjectKeyId:          ski,
		SignatureAlgorithm:    x509.SHA256WithRSA,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return fmt.Errorf("签发自签名 CA 失败: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return fmt.Errorf("解析 CA 证书失败: %w", err)
	}
	m.caCert, m.caKey = cert, key

	if err := writePEM(certPath, "CERTIFICATE", der); err != nil {
		return err
	}
	return writePEM(keyPath, "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key))
}

// loadCA 从磁盘读取已有 CA。
func (m *Manager) loadCA(certPath, keyPath string) error {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return fmt.Errorf("读取 CA 证书失败: %w", err)
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return fmt.Errorf("读取 CA 私钥失败: %w", err)
	}

	cb, _ := pem.Decode(certPEM)
	if cb == nil {
		return fmt.Errorf("CA 证书 PEM 解析失败")
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return fmt.Errorf("CA 证书解析失败: %w", err)
	}

	kb, _ := pem.Decode(keyPEM)
	if kb == nil {
		return fmt.Errorf("CA 私钥 PEM 解析失败")
	}
	key, err := x509.ParsePKCS1PrivateKey(kb.Bytes)
	if err != nil {
		return fmt.Errorf("CA 私钥解析失败: %w", err)
	}

	m.caCert, m.caKey = cert, key
	return nil
}

// LeafCert 为指定域名返回一张（可能来自缓存的）叶子证书。
func (m *Manager) LeafCert(host string) (*tls.Certificate, error) {
	return m.leafCert(host, nil)
}

// LeafCertWithUpstream 优先复用上游真实证书的 Subject/SAN 再签叶子证书。
//
// 为什么需要它：部分 SDK（如 aliyun-oss-android）的 HostnameVerifier 校验的不是
// 请求 Host，而是配置的 endpoint 父域（例：请求 demo-bucket.oss-cn-hangzhou.aliyuncs.com，
// 实际校验 oss-cn-hangzhou.aliyuncs.com）。只写精确 Host 的合成证书会被判
// “Hostname not verified”；上游真实证书通常带 *.aliyuncs.com 这类 SAN，直接复制
// 即可兼容。拿不到上游证书（upstream == nil）时仍走合成证书 + 父域兜底。
func (m *Manager) LeafCertWithUpstream(host string, upstream *x509.Certificate) (*tls.Certificate, error) {
	host = stripPort(host)
	if upstream == nil {
		return m.leafCert(host, nil)
	}
	key := host + "\x00up\x00" + upstream.SerialNumber.String()
	return m.leafCertWithKey(key, host, upstream)
}

func (m *Manager) leafCert(host string, upstream *x509.Certificate) (*tls.Certificate, error) {
	host = stripPort(host)
	key := host
	if upstream != nil {
		key = host + "\x00up\x00" + upstream.SerialNumber.String()
	}
	return m.leafCertWithKey(key, host, upstream)
}

func (m *Manager) leafCertWithKey(key, host string, upstream *x509.Certificate) (*tls.Certificate, error) {
	// 完整性修复 #7：先做一次快速命中（锁内），再串行签发。
	m.mu.Lock()
	if e, ok := m.cache[key]; ok {
		m.lru.MoveToFront(e.elem)
		m.mu.Unlock()
		return e.cert, nil
	}
	m.mu.Unlock()

	// 串行签发：同一域名并发到达时，第二个请求会在拿到锁后复检缓存命中，
	// 不会重复签出一张同域名的证书。
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.cache[key]; ok {
		m.lru.MoveToFront(e.elem)
		return e.cert, nil
	}
	cert, err := m.signLeaf(host, upstream)
	if err != nil {
		return nil, err
	}
	e := &leafEntry{host: key, cert: cert}
	e.elem = m.lru.PushFront(e)
	m.cache[key] = e
	// LRU 淘汰：证书是纯内存缓存，上限之外的旧域名直接丢，重来再签。
	for m.lru.Len() > m.maxCache {
		old := m.lru.Back()
		if old == nil {
			break
		}
		delete(m.cache, old.Value.(*leafEntry).host)
		m.lru.Remove(old)
	}
	return cert, nil
}

// signLeaf 用根 CA 为单个域名签发一张有效期约 1 年的叶子证书。
//
// 关键点（决定浏览器是否判定「证书可信」）：
// - AuthorityKeyId 必须指向 CA 的 SubjectKeyId，否则证书链无法构建（浏览器报 NET::ERR_CERT_AUTHORITY_INVALID）。
// - SubjectKeyId 叶子证书也应携带，满足 RFC 5280。
// - ExtKeyUsage 仅 ServerAuth，且不能包含 ClientAuth 之外的用途，避免用途冲突被拒。
// - NotBefore 回退 24 小时，规避客户端与服务器时钟偏差导致的「证书尚未生效」。
// - 有效期不得超过 CA 的 NotAfter。
//
// upstream 非 nil 时复制其 Organization / CommonName / DNSNames / IPAddresses，
// 并额外补充精确 Host 与父域（含通配），覆盖「SDK 校验 endpoint 父域」的场景。
func (m *Manager) signLeaf(host string, upstream *x509.Certificate) (*tls.Certificate, error) {
	if host == "" {
		return nil, fmt.Errorf("签发叶子证书失败: host 为空")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("生成叶子私钥失败: %w", err)
	}
	serial, err := randSerial()
	if err != nil {
		return nil, err
	}
	ski, err := subjectKeyID(&key.PublicKey)
	if err != nil {
		return nil, err
	}

	// 有效期：1 年，但不晚于 CA 的到期时间
	notAfter := time.Now().AddDate(1, 0, 0)
	if !m.caCert.NotAfter.IsZero() && notAfter.After(m.caCert.NotAfter) {
		notAfter = m.caCert.NotAfter.Add(-time.Hour)
	}

	org := []string{"qing"}
	if upstream != nil && len(upstream.Subject.Organization) > 0 {
		org = append([]string(nil), upstream.Subject.Organization...)
	}

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			Organization: org,
			CommonName:   host,
		},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  false,
		SubjectKeyId:          ski,
		AuthorityKeyId:        m.caCert.SubjectKeyId, // 关键：链接到 CA 的 SKI
		SignatureAlgorithm:    x509.SHA256WithRSA,
	}
	tmpl.DNSNames = leafDNSNames(host, upstream)
	tmpl.IPAddresses = leafIPAddresses(host, upstream)

	der, err := x509.CreateCertificate(rand.Reader, tmpl, m.caCert, &key.PublicKey, m.caKey)
	if err != nil {
		return nil, fmt.Errorf("签发叶子证书失败: %w", err)
	}
	chain := make([][]byte, 0, 1+len(m.caChainDER))
	chain = append(chain, der)
	if len(m.caChainDER) > 0 {
		chain = append(chain, m.caChainDER...)
	} else {
		chain = append(chain, m.caCert.Raw)
	}
	return &tls.Certificate{
		Certificate: chain, // 附带完整 CA 链（独立模式 [leaf, root]；协同子 CA 模式 [leaf, subCA, root]）
		PrivateKey:  key,
	}, nil
}

// leafDNSNames 生成叶子证书的 DNS SAN：
// 1. 精确 Host（请求 Host 必须始终可见）；
// 2. 各级父域 + 对应通配（兜底：覆盖 SDK 校验 endpoint 父域）；
// 3. 上游真实证书的 CN / DNSNames（有则复制）。
//
// IP 主机不写 DNSNames（由 leafIPAddresses 处理）。
func leafDNSNames(host string, upstream *x509.Certificate) []string {
	if net.ParseIP(host) != nil {
		return nil
	}
	out := make([]string, 0, 8)
	seen := make(map[string]bool, 8)
	add := func(name string) {
		name = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(name, ".")))
		if name == "" || strings.ContainsAny(name, " \t\r\n") || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	}

	add(host)
	// 父域 + 通配：demo-bucket.oss-cn-hangzhou.aliyuncs.com
	// -> oss-cn-hangzhou.aliyuncs.com / *.oss-cn-hangzhou.aliyuncs.com
	// -> aliyuncs.com / *.aliyuncs.com
	labels := strings.Split(host, ".")
	for i := 1; i < len(labels)-1; i++ {
		suffix := strings.Join(labels[i:], ".")
		add(suffix)
		add("*." + suffix)
	}
	if upstream != nil {
		if cn := strings.TrimSuffix(upstream.Subject.CommonName, "."); cn != "" && net.ParseIP(cn) == nil {
			add(cn)
		}
		for _, n := range upstream.DNSNames {
			add(n)
		}
	}
	if len(out) > 128 {
		out = out[:128]
	}
	return out
}

// leafIPAddresses 生成叶子证书的 IP SAN：精确 IP + 上游证书自带的 IP。
func leafIPAddresses(host string, upstream *x509.Certificate) []net.IP {
	out := make([]net.IP, 0, 2)
	seen := make(map[string]bool, 2)
	add := func(ip net.IP) {
		if ip == nil {
			return
		}
		k := ip.String()
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, ip)
	}
	if ip := net.ParseIP(host); ip != nil {
		add(ip)
	}
	if upstream != nil {
		for _, ip := range upstream.IPAddresses {
			add(ip)
		}
	}
	return out
}

// subjectKeyID 依据公钥生成 SHA-1 指纹作为 SKI（与 OpenSSL/Windows 的惯例一致）。
func subjectKeyID(pub *rsa.PublicKey) ([]byte, error) {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, fmt.Errorf("编码公钥失败: %w", err)
	}
	sum := sha1.Sum(der)
	return sum[:], nil
}

// ---- 工具函数 ----

func randSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	return rand.Int(rand.Reader, limit)
}

func stripPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}

// writePEM 原子写出 PEM：同目录临时文件 → fsync → rename。
//
// 完整性修复 #7：原实现直接 os.Create 目标文件再往里写，写坏/写一半被中断
// 会留下一个**残缺的根 CA 文件**（下次启动加载失败 → 重新生成新 CA → 所有已
// 信任旧 CA 的设备全部报证书错误）。同时私钥必须收紧到 0600：默认 0644 在
// 多用户机器上等于把 MITM 根 CA 私钥交给同机其他账户。
func writePEM(path, blockType string, der []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".cert-*.tmp")
	if err != nil {
		return fmt.Errorf("创建 %s 失败: %w", path, err)
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	perm := os.FileMode(0o644)
	if filepath.Ext(path) == ".key" {
		perm = 0o600
	}
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if err := pem.Encode(f, &pem.Block{Type: blockType, Bytes: der}); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	// Windows 上 Rename 后权限跟随临时文件，需再显式设一次兜底。
	return os.Chmod(path, perm)
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
