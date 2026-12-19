//go:build windows

package sysops

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func hostsOf(ns ...string) map[string]struct{} {
	m := map[string]struct{}{}
	for _, n := range ns {
		m[n] = struct{}{}
	}
	return m
}

func TestProxyEndpoints(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"192.168.1.100:8888", []string{"192.168.1.100:8888"}},
		{"socks=192.168.1.100:8888", []string{"192.168.1.100:8888"}},
		{"http=http://192.168.1.100:8888;https=http://192.168.1.100:8888",
			[]string{"192.168.1.100:8888", "192.168.1.100:8888"}},
		{"http=192.168.1.100:8888;https=192.168.1.100:8888",
			[]string{"192.168.1.100:8888", "192.168.1.100:8888"}},
		{"socks5://127.0.0.1:1080", []string{"127.0.0.1:1080"}},
	}
	for _, c := range cases {
		got := proxyEndpoints(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("proxyEndpoints(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestProxyOnLocalHostWith(t *testing.T) {
	lan := hostsOf("127.0.0.1", "localhost", "::1", "192.168.1.100", "0.0.0.0")
	cases := []struct {
		name   string
		server string
		port   int
		want   bool
	}{
		{"回环任意端口", "127.0.0.1:7890", 0, true},
		{"回环端口匹配", "127.0.0.1:8888", 8888, true},
		{"回环端口不匹配", "127.0.0.1:7890", 8888, false},     // Clash 等他人代理：退出时不得误清
		{"局域网IP裸地址", "192.168.1.100:8888", 8888, true}, // jfix2 核心：旧逻辑漏判导致断网
		{"局域网IP任意端口", "192.168.1.100:9999", 0, true},
		{"socks前缀", "socks=192.168.1.100:8888", 8888, true},
		{"多协议拆分", "http=http://192.168.1.100:8888;https=http://192.168.1.100:8888", 8888, true},
		{"无scheme多协议", "http=192.168.1.100:8888;https=192.168.1.100:8888", 8888, true},
		{"全网卡0.0.0.0", "0.0.0.0:8888", 8888, true},
		{"远端公司代理", "proxy.corp.example.com:8080", 0, false},
		{"远端IP", "203.0.113.5:8888", 8888, false},
		{"空串", "", 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := proxyOnLocalHostWith(c.server, c.port, lan); got != c.want {
				t.Errorf("proxyOnLocalHostWith(%q, %d) = %v, want %v", c.server, c.port, got, c.want)
			}
		})
	}
}

func TestProxyEndpointAlive(t *testing.T) {
	// 无效/无端口写法
	if proxyEndpointAlive("not-an-endpoint") {
		t.Error("无端口字符串应判为不可达")
	}
	// 大概率无人监听的端口
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	addr := ln.Addr().String()
	if !proxyEndpointAlive(addr) {
		t.Errorf("监听中的 %s 应判存活", addr)
	}
	// 监听 127.0.0.1，以网卡 IP 写法探测也应通过回环拨活
	if !proxyEndpointAlive("192.168.1.100" + addr[strings.LastIndex(addr, ":"):]) {
		t.Error("回环监听应能通过 127.0.0.1 拨活")
	}
	if !anyProxyEndpointAlive([]string{"127.0.0.1:1", addr}) {
		t.Error("任一端点存活即应返回 true")
	}
	_ = ln.Close()
	if proxyEndpointAlive(addr) {
		t.Errorf("关闭后的 %s 应判不可达", addr)
	}
}

// addOwnedHost 把「配置里记录的监听 IP」并入本机主机集合。
func TestAddOwnedHost(t *testing.T) {
	cases := []struct {
		name    string
		host    string
		wantAdd bool
		wantKey string
	}{
		{"普通局域网IP", "192.168.1.100", true, "192.168.1.100"},
		{"带空白与大小写", "  192.168.1.100  ", true, "192.168.1.100"},
		{"IPv6带方括号", "[::1]", true, "::1"},
		{"空串不添加", "", false, ""},
		{"全网卡0.0.0.0不添加", "0.0.0.0", false, ""},
		{"全网卡::不添加", "::", false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hosts := hostsOf("127.0.0.1")
			addOwnedHost(hosts, c.host)
			_, ok := hosts[c.wantKey]
			if c.wantAdd && !ok {
				t.Errorf("addOwnedHost(%q) 应加入 %q，实际集合=%v", c.host, c.wantKey, hosts)
			}
			if !c.wantAdd && c.host != "" && ok {
				t.Errorf("addOwnedHost(%q) 不应加入任何键", c.host)
			}
		})
	}
}

// 核心回归（jfix6）：配置里的监听 IP 已经不再是本机网卡地址时，
// 也要能认出「这是我自己的残留代理」。
//
// 场景：配置 listenIP=192.168.1.100，但该 IP 当前已不在本机网卡上（换网络/断连）。
// 旧实现只按当前网卡 IP 匹配 → 认不出 → 残留代理清不掉 → 界面首屏被导去死端口。
func TestResetOwnedSystemProxyFor_RecognizesConfiguredHostNotOnAnyNIC(t *testing.T) {
	// 构造一个「只在配置里、不在本机网卡上」的 IP：
	// 取一个当前确定不属于本机的地址（TEST-NET-1，RFC 5737 保留给文档用）。
	cfgHost := "192.0.2.77"
	if _, onNIC := localHostSet()[cfgHost]; onNIC {
		t.Skipf("%s 竟然在本机网卡上，跳过该用例", cfgHost)
	}

	// 不传配置 IP：认不出（复现旧行为）
	hostsOld := localHostSet()
	if proxyOnLocalHostWith(cfgHost+":8888", 8888, hostsOld) {
		t.Errorf("未传入配置 IP 时不该匹配 %s（说明用例前提不成立）", cfgHost)
	}

	// 传入配置 IP：应认得出来
	hostsNew := localHostSet()
	addOwnedHost(hostsNew, cfgHost)
	if !proxyOnLocalHostWith(cfgHost+":8888", 8888, hostsNew) {
		t.Errorf("传入配置 IP 后应匹配 %s:8888", cfgHost)
	}

	// 各种代理写法都要认得（socks= / 多协议拆分）
	for _, s := range []string{
		"socks=" + cfgHost + ":8888",
		"http=http://" + cfgHost + ":8888;https=http://" + cfgHost + ":8888",
		"http=" + cfgHost + ":8888;https=" + cfgHost + ":8888",
	} {
		if !proxyOnLocalHostWith(s, 8888, hostsNew) {
			t.Errorf("配置 IP 写法 %q 应被识别为本程序代理", s)
		}
	}

	// 端口不匹配时仍然不认（避免误清同机其他端口的代理软件）
	if proxyOnLocalHostWith(cfgHost+":7890", 8888, hostsNew) {
		t.Errorf("端口不匹配时不应匹配 %s:7890", cfgHost)
	}

	// 别家远端代理永远不认
	if proxyOnLocalHostWith("proxy.corp.example.com:8080", 8888, hostsNew) {
		t.Error("远端代理不应被识别为本程序代理")
	}
}

// 防误清回归：配置 IP 已不存活时，同端口若真有别的代理在监听，就不能清。
// 这里用真实监听端口模拟「同端口有活着的服务」，验证 anyProxyEndpointAlive 会拦住。
func TestOwnedProxy_NotClearedWhenPortStillAlive(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	server := "127.0.0.1:" + strconv.Itoa(port)

	if !anyProxyEndpointAlive(proxyEndpoints(server)) {
		t.Fatal("端口仍在监听时应判存活，否则会误清用户正在用的代理")
	}
	if len(proxyEndpoints(server)) != 1 {
		t.Fatalf("应解析出 1 个端点，实际 %v", proxyEndpoints(server))
	}
}

// P2-d：证书路径嵌入 PowerShell 单引号串前必须转义。
//
// 反例正是本测试要挡住的：`C:\Users\O'Brien\...` 直接拼进 `'...'` 会提前结束字面量。
func TestPSSingleQuote(t *testing.T) {
	cases := []struct{ in, want string }{
		{``, ``},
		{`C:\Users\testuser\AppData\Roaming\qing\ca.pem`, `C:\Users\testuser\AppData\Roaming\qing\ca.pem`},
		{`C:\Users\O'Brien\ca.pem`, `C:\Users\O''Brien\ca.pem`},
		{`a'b'c`, `a''b''c`},
		{`''`, `''''`},
	}
	for _, c := range cases {
		if got := psSingleQuote(c.in); got != c.want {
			t.Errorf("psSingleQuote(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// 脚本层面的守护：无论路径多刁钻，生成的脚本都必须（①②）成立，
// 且必须与「未转义版」不同（③）—— ③ 是反证，证明转义真的生效而不是恒等函数。
func TestCertScripts_EscapeApplied(t *testing.T) {
	nasty := []string{
		`C:\Users\O'Brien\AppData\Roaming\qing\ca.pem`,
		`C:\a'b'c'\d.pem`,
		`'; Remove-Item C:\ -Recurse -Force; '`,
	}
	for _, p := range nasty {
		fp := certFingerprintPSScript(p)
		// ① 必须包含已转义的路径
		if !strings.Contains(fp, psSingleQuote(p)) {
			t.Errorf("指纹脚本未包含已转义路径 %q: %s", psSingleQuote(p), fp)
		}
		// ② 单引号总数必须是偶数（字面量闭合；奇数 = 提前结束 / 可注入）
		if n := strings.Count(fp, "'"); n%2 != 0 {
			t.Errorf("指纹脚本单引号数 %d 为奇数（字面量未闭合）: %s", n, fp)
		}
		// ③ 反证：未转义版必须与产物不同（路径含单引号时，加倍必然改变字符串）
		broken := fmt.Sprintf(
			`(New-Object System.Security.Cryptography.X509Certificates.X509Certificate2('%s')).Thumbprint`, p)
		if broken == fp {
			t.Errorf("转义未生效：产物与未转义版完全相同，路径 %q", p)
		}
	}
	inst := certInstalledPSScript("AABB", `Cert:\LocalMachine\Root`)
	if n := strings.Count(inst, "'"); n%2 != 0 {
		t.Errorf("比对脚本单引号数 %d 为奇数: %s", n, inst)
	}
	if !strings.Contains(inst, `'Cert:\LocalMachine\Root'`) {
		t.Errorf("比对脚本丢失存储名: %s", inst)
	}
}

func TestCheckCertInstalled_Windows(t *testing.T) {
	// 1) 不存在的路径 ⇒ Verified=false, Installed=false
	stMissing := CheckCertInstalled(filepath.Join(t.TempDir(), "nonexistent.pem"))
	if stMissing.Verified || stMissing.Installed {
		t.Fatalf("不存在的证书应返回 Verified=false, Installed=false，实际 %+v", stMissing)
	}
	// 2) 随机生成的未安装自签证书 ⇒ Verified=true, Installed=false
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(99887766),
		Subject:      pkix.Name{CommonName: "qing-test-uninstalled-ca"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IsCA:         true,
		KeyUsage:     x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	pemPath := filepath.Join(t.TempDir(), "uninstalled.pem")
	if err := os.WriteFile(pemPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	st := CheckCertInstalled(pemPath)
	if !st.Verified || st.Installed {
		t.Fatalf("未安装证书应返回 Verified=true, Installed=false，实际 %+v", st)
	}
}
