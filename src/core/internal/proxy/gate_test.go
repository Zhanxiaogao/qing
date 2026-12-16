package proxy

import (
	"bufio"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ===========================================================================
// A13：拦截 / 放行名单
// ===========================================================================

func TestGate_ShouldBlockHost(t *testing.T) {
	cases := []struct {
		name         string
		block, allow string
		host         string
		wantBlocked  bool
	}{
		{"两张名单都空 → 全放行", "", "", "ads.example.com", false},
		{"命中网关屏蔽（L4）", "ads.example.com", "", "ads.example.com", true},
		{"拦截名单带端口也要命中", "ads.example.com", "", "ads.example.com:443", true},
		{"通配拦截子域", "*.ads.example.com", "", "t.ads.example.com", true},
		{"通配连带裸域", "*.ads.example.com", "", "ads.example.com", true},
		{"不相关的域名不受影响", "ads.example.com", "", "api.example.com", false},
		{"网段拦截", "10.0.0.0/8", "", "10.1.2.3", true},
		{"网段外的 IP 不受影响", "10.0.0.0/8", "", "192.168.1.1", false},
		{"allow 非空：命中即放行", "", "*.example.com", "api.example.com", false},
		// 改：「仅允许」未命中由「拒绝」改为**绕行**（不拦）。
		// 依据是官方文档「非匹配的流量将执行绕行策略，不是屏蔽」，与
		// gateway_test.go:TestGateway_AllowOnlyFallsBackToBypassNotBlock 一致。
		// ⚠ 行为变更：老「放行名单」会被 MigrateLegacyHostAccess 迁成网关「仅允许」条目
		// （gateway.go:526），所以这条变更同样作用到老名单用户 ——
		// 从「放过名单内、拒绝其它」变成「放过名单内、其它也放行（只是不记录）」。
		{"allow 非空：未命中 → 绕行（不拦）", "", "*.example.com", "ads.other.com", false},
		{"block 优先于 allow", "evil.example.com", "*.example.com", "evil.example.com", true},
		{"allow 非空时裸域也算命中", "", "*.example.com", "example.com", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newTestServer(512 * 1024)
			if err := s.SetHostAccess(c.block, c.allow); err != nil {
				t.Fatalf("SetHostAccess: %v", err)
			}
			got, why := s.ShouldBlockHost(c.host)
			if got != c.wantBlocked {
				t.Fatalf("ShouldBlockHost(%q) = %v（%s），期望 %v", c.host, got, why, c.wantBlocked)
			}
			if got && why == "" {
				t.Error("拦下了却没给原因 —— 界面无法告诉用户为什么")
			}
		})
	}
}

// 非法网段必须报错（而不是静默失效 —— 用户会以为拦住了，其实没有）。
func TestGate_RejectsInvalidCIDR(t *testing.T) {
	s := newTestServer(512 * 1024)
	if err := s.SetHostAccess("10.0.0.0/33", ""); err == nil {
		t.Fatal("非法网段应报错")
	}
	if err := s.SetHostAccess("", "1.2.3.4/99"); err == nil {
		t.Fatal("allow 里的非法网段也应报错")
	}
	// 报错后状态不能被污染
	if b, a := s.HostAccessLists(); b != "" || a != "" {
		t.Fatalf("失败的设置污染了状态：block=%q allow=%q", b, a)
	}
}

// 「拦」必须是真的不发 —— 断言上游一次都没收到。
func TestGate_BlockedPlainHTTPNeverReachesUpstream(t *testing.T) {
	var hit int32
	s, up := newPlainUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hit, 1)
		_, _ = io.WriteString(w, "from-upstream")
	})
	_ = up
	if err := s.SetHostAccess("ads.example.com", ""); err != nil {
		t.Fatal(err)
	}
	addr := startProxy(t, s)
	c := plainProxyClient(t, addr)

	resp, err := c.Get("http://ads.example.com/track.gif")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status=%d，期望 403（body=%q）", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "网关屏蔽（L4）") {
		t.Errorf("403 正文应说明原因，实际 %q", body)
	}
	if n := atomic.LoadInt32(&hit); n != 0 {
		t.Fatalf("被拦的请求竟然到了上游 %d 次 —— 拦截必须发生在转发之前", n)
	}
	// 未被拦的域名照常通行
	resp2, err := c.Get("http://api.example.com/ok")
	if err != nil {
		t.Fatalf("未被拦的请求失败: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("未被拦的请求 status=%d，期望 200", resp2.StatusCode)
	}
}

// CONNECT 被拦：必须回 403，且**不能先回 200**。
func TestGate_BlockedConnectGetsForbiddenBeforeEstablished(t *testing.T) {
	s := newTestServer(512 * 1024)
	// ：改用**屏蔽**规则触发。
	// 此前用的是「allow 非空 + 未命中即拒」，但那个语义已按官方文档改成「绕行」
	// （非匹配的流量将执行绕行策略，不是屏蔽）—— allow-miss 现在会放行、不再 403。
	// 本用例真正要守的性质是「**拦截时**不得先回 200 Connection Established」，
	// 换成屏蔽规则同样能守，且不依赖已变更的 allow-miss 语义。
	if err := s.SetHostAccess("blocked.example.com", ""); err != nil {
		t.Fatal(err)
	}
	addr := startProxy(t, s)

	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("连接代理失败: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("CONNECT blocked.example.com:443 HTTP/1.1\r\n" +
		"Host: blocked.example.com:443\r\n\r\n")); err != nil {
		t.Fatalf("写 CONNECT 失败: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	raw, _ := io.ReadAll(conn)
	first := firstLine(string(raw))
	if !strings.Contains(first, "403") {
		t.Fatalf("第一行 = %q，期望 403 Forbidden", first)
	}
	if strings.Contains(string(raw), "200 Connection Established") {
		t.Fatal("拦截时不应先回 200 Connection Established —— 客户端会把 403 当成隧道内的数据")
	}
	if !strings.Contains(string(raw), "命中") {
		t.Errorf("响应应带上原因，实际：\n%s", raw)
	}
}

// 放行名单命中时要能正常建隧道（否则就成了「全拦」）。
func TestGate_AllowedConnectEstablishesTunnel(t *testing.T) {
	s := newTestServer(512 * 1024)
	if err := s.SetHostAccess("", "*.allowed.com"); err != nil {
		t.Fatal(err)
	}
	_ = s.SetIgnoreHosts("allowed.example.com") // 让它盲转发，测试不需要真上游
	addr := startProxy(t, s)

	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("连接代理失败: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("CONNECT ok.allowed.com:443 HTTP/1.1\r\n" +
		"Host: ok.allowed.com:443\r\n\r\n")); err != nil {
		t.Fatalf("写 CONNECT 失败: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	br := bufio.NewReader(conn)
	line, err := br.ReadString('\n')
	if err != nil {
		t.Fatalf("读响应失败: %v", err)
	}
	if !strings.Contains(line, "200") {
		t.Fatalf("白名单内应放行建隧道，实际第一行 %q", line)
	}
}

// 本地/自身地址不受拦截名单影响（界面自己的请求不能被误伤）。
func TestGate_LocalHostsBypassGate(t *testing.T) {
	s := newTestServer(512 * 1024)
	if err := s.SetHostAccess("*", ""); err != nil { // 全拦
		t.Fatal(err)
	}
	for _, h := range []string{"127.0.0.1:9001", "localhost:9000"} {
		if blocked, _ := s.ShouldBlockHost(h); !blocked {
			t.Fatalf("ShouldBlockHost(%q) 应为 true（策略层不看豁免）", h)
		}
	}
	// 豁免发生在调用点：handleConnect 里用 !isLocalHost(host) 把本地挡在判定之外。
	if !isLocalHost("127.0.0.1:9001") || !isLocalHost("localhost:9000") {
		t.Fatal("isLocalHost 应识别本机字面量 —— 它是豁免的依据")
	}
}

// ===========================================================================
// A10：本地映射 —— 规则解析
// ===========================================================================

func TestGate_ParseMapLocal(t *testing.T) {
	spec := strings.Join([]string{
		"# 注释行应被忽略",
		"api.example.com = 127.0.0.1:8080",
		"*.cdn.example.com -> D:/proj/dist",
		"static.example.com => http://10.0.0.5:9000",
		"plain.example.com  192.168.1.9:80",
		"noport.example.com = 127.0.0.1",
	}, "\n")
	rules, err := ParseMapLocal(spec)
	if err != nil {
		t.Fatalf("ParseMapLocal: %v", err)
	}
	if len(rules) != 5 {
		t.Fatalf("解析出 %d 条，期望 5 条（注释要被忽略）", len(rules))
	}
	if rules[0].Pattern != "api.example.com" || rules[0].Target != "127.0.0.1:8080" || rules[0].IsFile {
		t.Errorf("第 1 条不符：%+v", rules[0])
	}
	if !rules[1].IsFile {
		t.Errorf("D:/proj/dist 应判定为文件：%+v", rules[1])
	}
	if rules[2].IsFile || rules[2].Target != "10.0.0.5:9000" {
		t.Errorf("http:// 目标应判定为地址并归一化：%+v", rules[2])
	}
	if rules[3].IsFile || rules[3].Target != "192.168.1.9:80" {
		t.Errorf("空白分隔的 host:port 未解析正确：%+v", rules[3])
	}
	// 只给 IP/主机名 = 地址（端口留给 mapDialTarget 按原 scheme 补）；
	// 想映射到本地文件请写路径形态（含 / 或以盘符开头）。
	if rules[4].IsFile || rules[4].Target != "127.0.0.1" {
		t.Errorf("只给主机的目标应按地址处理：%+v", rules[4])
	}
}

func TestGate_ParseMapLocalErrors(t *testing.T) {
	for _, bad := range []string{
		"= 127.0.0.1:8080",      // 缺模式
		"api.example.com =",     // 缺目标
		"api.example.com = x:0", // 端口 0 非法
		"api.example.com = x:99999",
	} {
		if _, err := ParseMapLocal(bad); err == nil {
			t.Errorf("「%s」应报错，却通过了", bad)
		}
	}
	if err := ValidateMapLocal("ok.com = 127.0.0.1:8080"); err != nil {
		t.Errorf("合法规则被拒：%v", err)
	}
}

func TestGate_MapTargetForMatchesPathPrefix(t *testing.T) {
	s := newTestServer(512 * 1024)
	if err := s.SetMapLocal("example.com/app.js = D:/dist/app.js"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.MapTargetFor("example.com", "/app.js"); !ok {
		t.Error("路径前缀命中失败")
	}
	if _, ok := s.MapTargetFor("example.com", "/other.css"); ok {
		t.Error("路径不匹配却命中了 —— 会误映射到别的资源")
	}
	// 同域名下的其它路径不受影响
	if err := s.SetMapLocal("example.com = 127.0.0.1:8080"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.MapTargetFor("example.com", "/anything"); !ok {
		t.Error("不带路径的模式应命中任意路径")
	}
	if _, ok := s.MapTargetFor("other.com", "/anything"); ok {
		t.Error("别的域名不该命中")
	}
}

// ===========================================================================
// A10：本地映射 —— 端到端
// ===========================================================================

// 文件映射：MITM 路径命中后直接回本地文件，**根本不该发往上游**。
func TestGate_MapLocalFileServedOverMITM(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "inject.js")
	content := "// injected by map_local\nconsole.log('hi');\n"
	if err := os.WriteFile(fp, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	var upHit int32
	s, cm, addr := newH2Proxy(t)
	up := upServer(t, false, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&upHit, 1)
		_, _ = io.WriteString(w, "real-upstream")
	})
	useUpstream(t, s, up)
	if err := s.SetMapLocal("static.example.com = " + fp); err != nil {
		t.Fatalf("SetMapLocal: %v", err)
	}

	c := proxyClientVia(t, addr, cm, false)
	resp, err := c.Get("https://static.example.com/inject.js")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		t.Fatalf("status=%d，期望 200", resp.StatusCode)
	}
	if string(body) != content {
		t.Fatalf("正文不是本地文件内容：%q", body)
	}
	if got := resp.Header.Get("X-Qing-Map-Local"); got == "" {
		t.Error("缺少 X-Qing-Map-Local 标记 —— 用户无法区分「映射的」与「真从服务器来的」")
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("Content-Type = %q，期望按扩展名推断出 javascript", ct)
	}
	if n := atomic.LoadInt32(&upHit); n != 0 {
		t.Fatalf("文件映射不该访问上游，却访问了 %d 次", n)
	}
}

// 地址映射：只改「拨到哪」，URL / Host / SNI 必须保持原样。
func TestGate_MapLocalAddressKeepsHostAndSNI(t *testing.T) {
	var seen Seens
	up := upServer(t, true, func(w http.ResponseWriter, r *http.Request) {
		seen.Note(r)
		_, _ = io.WriteString(w, "local-target")
	})

	s, cm, addr := newH2Proxy(t)
	// 故意不用 useUpstream：它会把 DialContext 换掉，那样就绕过了被测的 dialWithMap。
	// 这里只把「信任上游自签证书」配上，拨号仍走被测实现。
	s.transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	s.transportH2.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	if err := s.SetMapLocal("mapped.example.com = " + up.Listener.Addr().String()); err != nil {
		t.Fatalf("SetMapLocal: %v", err)
	}

	c := proxyClientVia(t, addr, cm, false)
	resp, err := c.Get("https://mapped.example.com/hello?x=1")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "local-target" {
		t.Fatalf("正文 = %q，期望 local-target（映射没生效，请求可能真的出网了）", body)
	}

	host, sni, path := seen.Get()
	if host != "mapped.example.com" {
		t.Errorf("上游收到的 Host = %q，期望 mapped.example.com —— 映射不该改 Host 头", host)
	}
	if sni != "mapped.example.com" {
		t.Errorf("上游收到的 SNI = %q，期望 mapped.example.com —— 映射只该改「拨到哪」", sni)
	}
	if path != "/hello" {
		t.Errorf("上游收到的 path = %q，期望 /hello", path)
	}
}

// 关闭映射后必须恢复直连（否则用户以为关了、流量还在被劫持）。
func TestGate_MapLocalClearedRestoresDirect(t *testing.T) {
	dir := t.TempDir()
	fp := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(fp, []byte("mapped"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, cm, addr := newH2Proxy(t)
	up := upServer(t, false, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "real")
	})
	useUpstream(t, s, up)

	if err := s.SetMapLocal("static.example.com = " + fp); err != nil {
		t.Fatal(err)
	}
	c := proxyClientVia(t, addr, cm, false)
	r1, err := c.Get("https://static.example.com/a.txt")
	if err != nil {
		t.Fatalf("请求失败: %v", err)
	}
	b1, _ := io.ReadAll(r1.Body)
	r1.Body.Close()
	if string(b1) != "mapped" {
		t.Fatalf("映射未生效：%q", b1)
	}

	if err := s.SetMapLocal(""); err != nil {
		t.Fatal(err)
	}
	r2, err := c.Get("https://static.example.com/a.txt")
	if err != nil {
		t.Fatalf("清空映射后请求失败: %v", err)
	}
	b2, _ := io.ReadAll(r2.Body)
	r2.Body.Close()
	if string(b2) != "real" {
		t.Fatalf("清空映射后应回到直连上游，实际 %q", b2)
	}
}

// ===========================================================================
// 测试辅助
// ===========================================================================

// plainProxyClient 是走明文 HTTP 代理的客户端（不涉及 MITM 证书）。
func plainProxyClient(t *testing.T, proxyAddr string) *http.Client {
	t.Helper()
	pu, err := url.Parse("http://" + proxyAddr)
	if err != nil {
		t.Fatalf("解析代理地址: %v", err)
	}
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(pu)},
	}
}

// Seens 记录上游看到的 Host / SNI / path。
//
// 上游 handler 跑在服务端 goroutine、断言跑在测试 goroutine，中间只隔着网络 ——
// -race 看不见这种同步，所以必须真的加锁，否则会被判成数据竞争。
type Seens struct {
	mu   sync.Mutex
	note [3]string
}

func (s *Seens) Note(r *http.Request) {
	sni := ""
	if r.TLS != nil {
		sni = r.TLS.ServerName
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.note = [3]string{r.Host, sni, r.URL.Path}
}

func (s *Seens) Get() (host, sni, path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.note[0], s.note[1], s.note[2]
}

func firstLine(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		return s[:i]
	}
	return s
}
