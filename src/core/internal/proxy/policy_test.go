package proxy

// 抓包策略回归测试。
//
// 覆盖：
// - A2 跳过解密的域名（匹配语义 + 「命中后真的不握手」的端到端证据）
// - A3 上游 TLS 校验开关 / 额外信任 CA（自签名上游能不能通）
// - A6 mTLS 客户端证书（服务端要求客户端证书时能不能通）
// - A11 anticache / anticomp（发往上游的请求头实际被改成了什么）

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// ---------- A2：模式匹配语义 ----------

func TestPolicy_HostPatternMatch(t *testing.T) {
	cases := []struct {
		pattern string
		host    string
		want    bool
	}{
		{"example.com", "example.com", true},
		{"example.com", "example.com:8443", true},
		{"example.com", "www.example.com", false}, // 精确匹配不含子域
		{"EXAMPLE.com", "Example.COM", true},      // 大小写不敏感
		{"*.example.com", "example.com", true},    // 通配也匹配裸域
		{"*.example.com", "api.example.com", true},
		{"*.example.com", "a.b.example.com", true},
		{"*.example.com", "notexample.com", false},
		{"*.example.com", "example.com.evil.net", false}, // 不能只判后缀
		{"10.0.0.0/8", "10.1.2.3", true},
		{"10.0.0.0/8", "10.1.2.3:443", true},
		{"10.0.0.0/8", "11.1.2.3", false},
		{"192.168.1.5", "192.168.1.5", true},
		{"*pinned*", "api.pinned.example", true},
		{"[::1]", "::1", true},
		{"", "example.com", false},
	}
	for _, c := range cases {
		if got := hostPatternMatch(c.pattern, c.host); got != c.want {
			t.Errorf("hostPatternMatch(%q, %q) = %v，期望 %v", c.pattern, c.host, got, c.want)
		}
	}
}

func TestPolicy_SetIgnoreHosts(t *testing.T) {
	s := newTestServer(512 * 1024)

	if !s.ShouldDecrypt("anything.com") {
		t.Fatal("默认应当全部解密")
	}

	if err := s.SetIgnoreHosts("*.pinned.com,\nexample.com;10.0.0.0/8"); err != nil {
		t.Fatalf("设置失败: %v", err)
	}
	if s.ShouldDecrypt("api.pinned.com") {
		t.Error("*.pinned.com 应当命中（不再解密）")
	}
	if s.ShouldDecrypt("example.com:443") {
		t.Error("example.com 应当命中（端口要能忽略）")
	}
	if s.ShouldDecrypt("10.9.8.7") {
		t.Error("10.0.0.0/8 应当命中")
	}
	if !s.ShouldDecrypt("other.com") {
		t.Error("未命中的域名应当照常解密")
	}

	// 非法网段必须报错，不能静默失效
	if err := s.SetIgnoreHosts("10.0.0.0/33"); err == nil {
		t.Error("非法 CIDR 应当报错")
	}
	if err := ValidateIgnoreHosts("192.168.1.1/99"); err == nil {
		t.Error("ValidateIgnoreHosts 应当报错")
	}
	if err := ValidateIgnoreHosts("*.ok.com"); err != nil {
		t.Errorf("合法模式不应报错: %v", err)
	}

	// 清空恢复
	if err := s.SetIgnoreHosts(""); err != nil {
		t.Fatalf("清空失败: %v", err)
	}
	if !s.ShouldDecrypt("api.pinned.com") {
		t.Error("清空后应当恢复全部解密")
	}
}

// ---------- A3 / A6：上游 TLS 配置校验 ----------

func TestPolicy_ValidateUpstreamTLS(t *testing.T) {
	dir := t.TempDir()
	badCA := filepath.Join(dir, "bad.pem")
	if err := os.WriteFile(badCA, []byte("-----BEGIN CERTIFICATE-----\nnot-base64\n-----END CERTIFICATE-----\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	junkCA := filepath.Join(dir, "junk.txt")
	if err := os.WriteFile(junkCA, []byte("这不是 PEM"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := ValidateUpstreamTLS(UpstreamTLSConfig{}); err != nil {
		t.Errorf("全默认配置不应报错: %v", err)
	}
	if err := ValidateUpstreamTLS(UpstreamTLSConfig{ExtraCAFile: filepath.Join(dir, "nope.pem")}); err == nil {
		t.Error("CA 文件不存在应当报错")
	}
	if err := ValidateUpstreamTLS(UpstreamTLSConfig{ExtraCAFile: junkCA}); err == nil {
		t.Error("CA 文件里没有证书应当报错")
	}
	if err := ValidateUpstreamTLS(UpstreamTLSConfig{ClientCertFile: junkCA}); err == nil {
		t.Error("只填客户端证书（缺私钥）应当报错")
	}
	if err := ValidateUpstreamTLS(UpstreamTLSConfig{ClientKeyFile: junkCA}); err == nil {
		t.Error("只填私钥（缺证书）应当报错")
	}
	if err := ValidateUpstreamTLS(UpstreamTLSConfig{Insecure: true}); err != nil {
		t.Errorf("只开 insecure 不应报错: %v", err)
	}
}

// ---------- A11：发往上游的请求头 ----------

func TestPolicy_AntiHeadersOnTheWire(t *testing.T) {
	var seen seenReq
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		seen.note(r, nil)
		_, _ = io.WriteString(w, "ok")
	})
	s, cm, addr := newH2Proxy(t)
	useUpstream(t, s, up)

	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	do := func(tag string) (string, string, string) {
		c := proxyClientVia(t, addr, cm, true)
		req, err := http.NewRequest(http.MethodGet, "https://example.com/hdr", nil)
		if err != nil {
			t.Fatal(err)
		}
		// 客户端自己主动带条件请求头（模拟浏览器缓存协商）
		req.Header.Set("If-None-Match", `"v1"`)
		req.Header.Set("If-Modified-Since", "Wed, 21 Oct 2015 07:28:00 GMT")
		resp, err := c.Do(req)
		if err != nil {
			t.Fatalf("[%s] 请求失败: %v", tag, err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		info := fmt.Sprintf("status=%d body=%q 上游错误=%q", resp.StatusCode, body, waitFlow(t, ch).Error)
		return seen.header("If-None-Match"), seen.header("Accept-Encoding"), info
	}

	// 默认关闭：请求头原样透传（Accept-Encoding 由 Go 客户端自己加 gzip）
	inm, ae, info1 := do("off")
	if inm == "" {
		t.Errorf("anticache 关闭时 If-None-Match 应当透传（%s）", info1)
	}
	if ae == "" {
		t.Errorf("anticomp 关闭时上游应看到压缩协商（%s）", info1)
	}

	// 打开：条件头被摘掉、压缩协商被改为 identity
	s.SetAntiCache(true)
	s.SetAntiComp(true)
	inm, ae, info2 := do("on")
	if inm != "" {
		t.Errorf("anticache 开启后 If-None-Match 仍被转发: %q（%s）", inm, info2)
	}
	if ae != "identity" {
		t.Errorf("anticomp 开启后 Accept-Encoding = %q，期望 identity（%s）", ae, info2)
	}
	if got := seen.header("If-Modified-Since"); got != "" {
		t.Errorf("anticache 开启后 If-Modified-Since 仍被转发: %q（%s）", got, info2)
	}
}

// ---------- A2：命中后「真的不握手」的端到端证据 ----------

// 判据很好用：MITM 成功时客户端会拿到一个**完整的 HTTP 响应**（502，因为 .invalid 不可解析）；
// 命中跳过解密时代理根本不握手，客户端只能拿到 TLS 层错误（EOF / reset）。
// .invalid 是 RFC 2606 保留域名，永不解析 —— 测试不依赖外网。
func TestPolicy_IgnoreHostsSkipsMITM(t *testing.T) {
	s, cm, addr := newH2Proxy(t)

	// 基线：未配置跳过解密 → 走 MITM → 客户端拿到 HTTP 502
	c1 := proxyClientVia(t, addr, cm, false)
	resp, err := c1.Get("https://pinned.invalid/x")
	if err != nil {
		t.Fatalf("基线（应走 MITM）请求失败: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("基线状态码 = %d，期望 502（上游不可达）", resp.StatusCode)
	}

	// 配置跳过解密 → 直接盲转发 → 客户端 TLS 都握不上
	if err := s.SetIgnoreHosts("pinned.invalid"); err != nil {
		t.Fatalf("SetIgnoreHosts: %v", err)
	}
	c2 := proxyClientVia(t, addr, cm, false)
	if _, err := c2.Get("https://pinned.invalid/x"); err == nil {
		t.Fatal("命中跳过解密后客户端仍拿到完整 HTTP 响应 —— 说明仍然做了 MITM")
	}
}

// ---------- A3：自签名上游（默认 502 → 开关打开后通） ----------

func TestPolicy_UpstreamInsecureAllowsSelfSigned(t *testing.T) {
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})
	s, cm, addr := newH2Proxy(t)
	// 故意**不**信任测试上游：transport 用系统根证书
	useUpstreamUntrusted(t, s, up)

	c := proxyClientVia(t, addr, cm, true)
	resp, err := c.Get("https://example.com/x")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("自签名上游在校验开启时状态码 = %d，期望 502", resp.StatusCode)
	}

	// 打开 ssl_insecure
	if err := s.SetUpstreamTLS(UpstreamTLSConfig{Insecure: true}); err != nil {
		t.Fatalf("SetUpstreamTLS: %v", err)
	}
	c2 := proxyClientVia(t, addr, cm, true)
	resp2, err := c2.Get("https://example.com/x")
	if err != nil {
		t.Fatalf("开启 insecure 后请求失败: %v", err)
	}
	defer resp2.Body.Close()
	body, _ := io.ReadAll(resp2.Body)
	if resp2.StatusCode != 200 || string(body) != "ok" {
		t.Fatalf("开启 insecure 后 status=%d body=%q，期望 200/ok", resp2.StatusCode, body)
	}
}

// ---------- A3：额外信任一个 CA 文件 ----------

func TestPolicy_ExtraCAFileTrustsSelfSigned(t *testing.T) {
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	})
	s, cm, addr := newH2Proxy(t)
	useUpstreamUntrusted(t, s, up) // 先不信任

	// 把测试上游的证书写成 PEM 文件当作「额外信任的 CA」
	caFile := filepath.Join(t.TempDir(), "upstream-ca.pem")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: up.Certificate().Raw,
	}), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUpstreamTLS(UpstreamTLSConfig{ExtraCAFile: caFile}); err != nil {
		t.Fatalf("SetUpstreamTLS: %v", err)
	}

	c := proxyClientVia(t, addr, cm, true)
	resp, err := c.Get("https://example.com/x")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("额外信任 CA 后 status=%d，期望 200", resp.StatusCode)
	}
}

// ---------- A6：mTLS 客户端证书 ----------

// 两条腿都验（h1 / h2）：上游要求客户端证书时，未配置 → 502；配置后 → 200 且服务端能看到证书。
func TestPolicy_ClientCertEnablesMTLS(t *testing.T) {
	for _, useH2 := range []bool{false, true} {
		name := "h1"
		if useH2 {
			name = "h2"
		}
		t.Run(name, func(t *testing.T) {
			up := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				cn := ""
				if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
					cn = r.TLS.PeerCertificates[0].Subject.CommonName
				}
				_, _ = io.WriteString(w, "cn="+cn)
			}))
			up.TLS = &tls.Config{
				NextProtos: []string{"h2", "http/1.1"},
				// 只要求「带了客户端证书」，不做链校验 —— 本测试验的是我们的转发行为，
				// 不是 TLS 的 CA 语义。
				ClientAuth: tls.RequireAnyClientCert,
			}
			up.EnableHTTP2 = true
			up.StartTLS()
			t.Cleanup(up.Close)

			s, cm, addr := newH2Proxy(t)
			useUpstream(t, s, up) // 信任上游服务端证书
			ch := s.Subscribe()
			defer s.Unsubscribe(ch)

			// 未配置客户端证书 → 上游要求 mTLS → 502
			c := proxyClientVia(t, addr, cm, useH2)
			resp, err := c.Get("https://example.com/mtls")
			if err != nil {
				t.Fatalf("请求失败: %v", err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusBadGateway {
				t.Fatalf("未配客户端证书时 status=%d，期望 502（服务端要求 mTLS）", resp.StatusCode)
			}

			// 生成一张**用途正确**的客户端证书（ExtKeyUsage=ClientAuth）。
			// ⚠ 不能拿 httptest 的服务端证书来充当：它只有 ServerAuth 用途，
			// Go 的客户端在 getClientCertificate 里会因 ExtKeyUsage 不匹配而**直接不发证书**，
			// 服务端于是回 "certificate required" —— 那是测试素材的问题，不是实现的问题。
			certFile, keyFile := makeClientCertPEM(t)
			// ⚠ 必须连 CA 一起给：SetUpstreamTLS 是**整体替换** transport 的 TLS 配置，
			// 只给客户端证书的话 RootCAs 会退回系统根 —— 测试里这个自签名上游就没人信了。
			// （真实场景同样如此：mTLS 的内网上游一般也要配对应 CA。）
			caFile := filepath.Join(t.TempDir(), "upstream-ca.pem")
			if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{
				Type: "CERTIFICATE", Bytes: up.Certificate().Raw,
			}), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := s.SetUpstreamTLS(UpstreamTLSConfig{
				ExtraCAFile:    caFile,
				ClientCertFile: certFile,
				ClientKeyFile:  keyFile,
			}); err != nil {
				t.Fatalf("SetUpstreamTLS: %v", err)
			}
			// 直接断言「配置真的挂到了 transport 上」——否则测出来的是别的环节
			if tlsc := s.transport.TLSClientConfig; tlsc == nil || len(tlsc.Certificates) == 0 {
				nilp := tlsc == nil
				cnt := 0
				if tlsc != nil {
					cnt = len(tlsc.Certificates)
				}
				t.Fatalf("s.transport.TLSClientConfig 未带上客户端证书（nil=%v, certs=%d）", nilp, cnt)
			}
			if tlsc := s.transportH2.TLSClientConfig; tlsc == nil || len(tlsc.Certificates) == 0 {
				nilp := tlsc == nil
				cnt := 0
				if tlsc != nil {
					cnt = len(tlsc.Certificates)
				}
				t.Fatalf("s.transportH2.TLSClientConfig 未带上客户端证书（nil=%v, certs=%d）", nilp, cnt)
			}

			c2 := proxyClientVia(t, addr, cm, useH2)
			resp2, err := c2.Get("https://example.com/mtls")
			if err != nil {
				t.Fatalf("配置客户端证书后请求失败: %v", err)
			}
			defer resp2.Body.Close()
			body, _ := io.ReadAll(resp2.Body)
			if resp2.StatusCode != 200 {
				t.Fatalf("配置客户端证书后 status=%d，期望 200（代理侧错误=%q）",
					resp2.StatusCode, waitFlow(t, ch).Error)
			}
			if string(body) != "cn="+clientCertCN {
				t.Fatalf("服务端看到的客户端证书 CN = %q，期望 %q", body, "cn="+clientCertCN)
			}
		})
	}
}

// ---------------------------------------------------------------------------

// useUpstreamUntrusted 与 useUpstream 相同，但**不**信任上游的测试证书
// （用系统根证书），用于验证 ssl_insecure / 额外 CA 这两条路径。
func useUpstreamUntrusted(t *testing.T, s *Server, up *httptest.Server) {
	t.Helper()
	addr := up.Listener.Addr().String()
	mk := func(forceH2 bool) *http.Transport {
		tr := &http.Transport{
			ForceAttemptHTTP2: forceH2,
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, addr)
			},
		}
		return tr
	}
	s.transport = mk(false)
	s.transportH2 = mk(true)
}

// makeClientCertPEM 生成一张用于 mTLS 测试的客户端证书/私钥（PEM 文件）。
//
// 关键点：ExtKeyUsage 必须是 ClientAuth —— Go 的 tls 客户端在挑选客户端证书时会调
// CertificateRequestInfo.SupportsCertificate 校验用途，用途不符就**一个证书都不发**，
// 表现为服务端报 "tls: certificate required"。用服务端证书顶替会踩这个坑。
func makeClientCertPEM(t *testing.T) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("生成私钥失败: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: clientCertCN},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("签发客户端证书失败: %v", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("序列化私钥失败: %v", err)
	}
	dir := t.TempDir()
	certFile = filepath.Join(dir, "client.pem")
	keyFile = filepath.Join(dir, "client.key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := tls.LoadX509KeyPair(certFile, keyFile); err != nil {
		t.Fatalf("写出的证书对无法加载: %v", err)
	}
	return
}

// clientCertCN 是测试用客户端证书的 CN，服务端用它断言「证书真的送到了」。
const clientCertCN = "qing-mtls-test-client"
