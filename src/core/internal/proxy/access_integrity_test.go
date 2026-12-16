package proxy

// 访问控制与 Host 头完整性回归测试。
//
// 覆盖：
// - B1：MITM 路径必须保留客户端发来的 Host（含非默认端口），
// 并修正「客户端真实 Host 被 CONNECT 目标覆盖」的问题。
// - B3：代理端口的来源白名单（默认不限制；配了白名单后回环仍放行）。

import (
	"encoding/base64"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ---------- B1：MITM 路径的 Host 头 ----------

// 客户端在隧道内发来的 Host 必须原样保留（带上真实端口）。
// 修复前：hostOnly 会去掉端口并无条件覆盖，上游只会看到 "api.example.com"。
func TestIntegrity_MITMKeepsClientHostHeader(t *testing.T) {
	gotHost := make(chan string, 1)
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		gotHost <- r.Host
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// 上游 URL 必须是 example.com:443 —— newUpstream 的 transport 只会把该地址
	// 重写到测试服务器；写成别的域名会真的连到公网（测试看似通过，其实没走被测代码）。
	req := httptest.NewRequest(http.MethodGet, "https://example.com/x", nil)
	// 客户端在解密后的 TLS 里实际发的 Host（非默认端口 8443，正是被丢弃的那个端口）
	req.Host = "api.example.com:8443"

	_ = runRaw(t, req, func(c net.Conn) {
		s.handleMITMRequest(c, req, "example.com:443", nil, "")
	})

	select {
	case got := <-gotHost:
		if got != "api.example.com:8443" {
			t.Fatalf("上游收到的 Host = %q，期望 %q —— 客户端的 Host（含端口）被改写了",
				got, "api.example.com:8443")
		}
	default:
		t.Fatal("上游没有收到请求")
	}
}

// 客户端没发 Host（HTTP/1.0）时才回落到 CONNECT 权威，且默认端口 443 要被省略。
func TestIntegrity_MITMFallsBackToConnectAuthority(t *testing.T) {
	gotHost := make(chan string, 1)
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		gotHost <- r.Host
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "https://example.com/x", nil)
	req.Host = "" // 模拟没有 Host 头
	req.Header.Del("Host")

	_ = runRaw(t, req, func(c net.Conn) {
		s.handleMITMRequest(c, req, "example.com:443", nil, "")
	})

	select {
	case got := <-gotHost:
		if got != "example.com" {
			t.Fatalf("上游收到的 Host = %q，期望 %q（默认端口应被省略）", got, "example.com")
		}
	default:
		t.Fatal("上游没有收到请求")
	}
}

// ---------- B1（同一语义的另一条路径）：隧道内明文请求 ----------

// CONNECT 隧道内的明文（origin-form）请求同样必须保留客户端 Host。
// 此前 outReq.Host 没被设置，Go 会回落到 CONNECT 权威，客户端的 Host 被丢弃。
func TestIntegrity_PlainTunnelKeepsClientHostHeader(t *testing.T) {
	gotHost := make(chan string, 1)
	s, _ := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		gotHost <- r.Host
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// 相对目标 → origin-form（隧道内的常态）。CONNECT 目标是 example.com:80，
	// 必须用这个地址，newPlainUpstream 的 transport 只会把 example.com:80 重写到本地测试服务。
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.Host = "api.example.com:8080"

	_ = runRaw(t, req, func(c net.Conn) {
		s.handlePlainTunnelRequest(c, req, "example.com:80", nil, "")
	})

	select {
	case got := <-gotHost:
		if got != "api.example.com:8080" {
			t.Fatalf("上游收到的 Host = %q，期望 %q（隧道内明文路径丢失了客户端 Host）",
				got, "api.example.com:8080")
		}
	default:
		t.Fatal("上游没有收到请求")
	}
}

// ---------- B3：来源白名单 ----------

func TestIntegrity_ParseAllowClients(t *testing.T) {
	rules, err := parseAllowRules("192.168.1.0/24, 10.0.0.5; 127.0.0.1\nfe80::1")
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	// 逗号 / 分号 / 换行 / 空格都应被当作分隔符
	if len(rules) != 4 {
		t.Fatalf("解析出 %d 条，期望 4 条", len(rules))
	}
	// 单个 IP 会被补成 /32：只含它自己（不是整段）
	if !rules[1].match("10.0.0.5") {
		t.Error("单个 IP 10.0.0.5 未被补成 /32（应包含自身）")
	}
	if rules[1].match("10.0.0.6") {
		t.Error("单个 IP 10.0.0.5 被错当成整段（不该包含 10.0.0.6）")
	}
	if ones, _ := rules[1].net.Mask.Size(); ones != 32 {
		t.Errorf("单个 IPv4 的掩码长度 = %d，期望 32", ones)
	}

	if _, err := parseAllowRules("192.168.1.0/24, not-an-ip"); err == nil {
		t.Fatal("非法条目应当报错（否则用户填错会静默失效，白名单形同虚设）")
	}

	// 见 SPEC/ref §6
	wr, werr := parseAllowRules("192.168.1.*, 10.?.?.?, 2001:db8:*")
	if werr != nil {
		t.Fatalf("通配解析失败: %v", werr)
	}
	if len(wr) != 3 {
		t.Fatalf("通配解析出 %d 条，期望 3 条", len(wr))
	}
	if !wr[0].match("192.168.1.77") || wr[0].match("192.168.2.77") {
		t.Error("192.168.1.* 应只匹配该网段")
	}
	if !wr[1].match("10.1.2.3") || wr[1].match("10.1.2.34") {
		t.Error("10.?.?.? 应只匹配「四段各一位」")
	}
	if !wr[2].match("2001:db8::1") {
		t.Error("2001:db8:* 应匹配该前缀的 IPv6")
	}
	// 通配里混入非 IP 字符必须报错（防「填了域名却静默失效」）
	if _, err := parseAllowRules("evil.example.com*"); err == nil {
		t.Error("含非法字符的通配应当报错")
	}
}

func TestIntegrity_ClientAllowed(t *testing.T) {
	s := newTestServer(512 * 1024)

	// 默认（空白名单）= 不限制来源，保持历史行为
	for _, addr := range []string{"127.0.0.1:1", "10.1.2.3:5", "192.168.1.9:5"} {
		if !s.clientAllowed(addr) {
			t.Fatalf("默认不应限制来源，但 %s 被拒", addr)
		}
	}

	if err := s.SetProxyAllowClients("192.168.1.0/24"); err != nil {
		t.Fatalf("设置白名单失败: %v", err)
	}
	if s.clientAllowed("10.1.2.3:5") {
		t.Error("不在白名单内的 10.1.2.3 应当被拒")
	}
	if !s.clientAllowed("192.168.1.9:5") {
		t.Error("白名单内的 192.168.1.9 应当放行")
	}
	if !s.clientAllowed("127.0.0.1:5") {
		t.Error("回环地址必须永远放行（本机自用不能被自己的白名单锁死）")
	}

	// 清空 = 恢复不限制
	if err := s.SetProxyAllowClients(""); err != nil {
		t.Fatalf("清空白名单失败: %v", err)
	}
	if !s.clientAllowed("10.1.2.3:5") {
		t.Error("清空白名单后应恢复为不限制来源")
	}

	// H4：通配规则（192.168.1.* 命中）
	if err := s.SetProxyAllowClients("192.168.1.*"); err != nil {
		t.Fatalf("设置通配失败: %v", err)
	}
	if !s.clientAllowed("192.168.1.77:5") {
		t.Error("通配 192.168.1.* 应放行 192.168.1.77")
	}
	if s.clientAllowed("192.168.2.77:5") {
		t.Error("通配 192.168.1.* 不应放行 192.168.2.77")
	}

	// H4：**禁止模式** —— 命中的拒绝，其余放行；回环仍永远放行
	if err := s.SetProxyAccessMode("deny"); err != nil {
		t.Fatalf("设置禁止模式失败: %v", err)
	}
	if s.clientAllowed("192.168.1.77:5") {
		t.Error("禁止模式：命中的 192.168.1.77 应被拒")
	}
	if !s.clientAllowed("10.9.9.9:5") {
		t.Error("禁止模式：未命中的 10.9.9.9 应放行")
	}
	if !s.clientAllowed("127.0.0.1:5") {
		t.Error("回环地址在任何模式下都必须放行")
	}
	if err := s.SetProxyAccessMode("nope"); err == nil {
		t.Error("非法模式应当报错（由上层先校验后落地）")
	}
	if s.ProxyAccessMode() != "deny" {
		t.Errorf("非法模式不应改动现值，得到 %q", s.ProxyAccessMode())
	}
}

// ---------- A4：代理认证 ----------

func TestIntegrity_ProxyBasicAuthParser(t *testing.T) {
	enc := base64.StdEncoding.EncodeToString([]byte("alice:s3cr3t"))
	u, p, ok := proxyBasicAuth("Basic " + enc)
	if !ok || u != "alice" || p != "s3cr3t" {
		t.Fatalf("解析结果 = (%q,%q,%v)，期望 (alice,s3cr3t,true)", u, p, ok)
	}
	if _, _, ok := proxyBasicAuth("Bearer abc"); ok {
		t.Error("非 Basic 方案不应被接受")
	}
	if _, _, ok := proxyBasicAuth("Basic " + base64.StdEncoding.EncodeToString([]byte("nocolon"))); ok {
		t.Error("缺少冒号的凭据不应被接受")
	}
}

func TestIntegrity_ProxyAuthGate(t *testing.T) {
	s := newTestServer(512 * 1024)
	s.SetProxyAuth("alice", "s3cr3t")

	// 不带凭据 → 407 + Proxy-Authenticate
	req := httptest.NewRequest(http.MethodConnect, "http://example.com:443", nil)
	req.Method = http.MethodConnect
	req.Host = "example.com:443"
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	s.handle(rec, req)
	if rec.Code != http.StatusProxyAuthRequired {
		t.Fatalf("无凭据时状态码 = %d，期望 407", rec.Code)
	}
	if rec.Header().Get("Proxy-Authenticate") == "" {
		t.Error("407 必须带 Proxy-Authenticate，否则客户端不知道要认证")
	}

	// 错凭据 → 仍然 407
	req2 := httptest.NewRequest(http.MethodConnect, "http://example.com:443", nil)
	req2.Method = http.MethodConnect
	req2.Host = "example.com:443"
	req2.RemoteAddr = "127.0.0.1:1234"
	req2.Header.Set("Proxy-Authorization",
		"Basic "+base64.StdEncoding.EncodeToString([]byte("alice:wrong")))
	rec2 := httptest.NewRecorder()
	s.handle(rec2, req2)
	if rec2.Code != http.StatusProxyAuthRequired {
		t.Fatalf("错误口令时状态码 = %d，期望 407", rec2.Code)
	}

	// 正确凭据 → 放行（ResponseRecorder 不支持 Hijack，因此 handleConnect 会以
	// 500「不支持 Hijack」结束；关键是它**不再是 407**，说明已经过了认证闸门）
	req3 := httptest.NewRequest(http.MethodConnect, "http://example.com:443", nil)
	req3.Method = http.MethodConnect
	req3.Host = "example.com:443"
	req3.RemoteAddr = "127.0.0.1:1234"
	req3.Header.Set("Proxy-Authorization",
		"Basic "+base64.StdEncoding.EncodeToString([]byte("alice:s3cr3t")))
	rec3 := httptest.NewRecorder()
	s.handle(rec3, req3)
	if rec3.Code == http.StatusProxyAuthRequired {
		t.Fatal("凭据正确却被拒（407）")
	}
}

// 白名单与认证都配上时：来源不在白名单 → 403（先于认证判定），且不回 407。
func TestIntegrity_AllowListRejectsBeforeAuth(t *testing.T) {
	s := newTestServer(512 * 1024)
	s.SetProxyAuth("alice", "s3cr3t")
	if err := s.SetProxyAllowClients("192.168.1.0/24"); err != nil {
		t.Fatalf("设置白名单失败: %v", err)
	}

	req := httptest.NewRequest(http.MethodConnect, "http://example.com:443", nil)
	req.Method = http.MethodConnect
	req.Host = "example.com:443"
	req.RemoteAddr = "10.9.9.9:5555"
	rec := httptest.NewRecorder()
	s.handle(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("白名单外来源状态码 = %d，期望 403", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "not allowed") {
		t.Errorf("响应体 = %q，期望提示来源被拒", rec.Body.String())
	}
}
