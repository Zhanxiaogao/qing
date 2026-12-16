package proxy

// A12：会话粘性（stickycookie / stickyauth）的单元测试。
//
// 钉住最容易出错的几件事 —— 它们任何一条错了都表现为「悄悄多发了一个头」，
// 在没有断言的情况下几乎不可能被发现：
//
// 1. 默认两个开关**全关**，关闭时一个头都不许加（正式版行为零改变）；
// 2. 只「补空缺」：客户端自己带的同名 Cookie / Authorization 永远优先；
// 3. 域名匹配分 hostOnly / 域匹配两档，且 **IP 不做子域匹配**；
// 4. 路径匹配的边界（/foo 不得命中 /foobar）；
// 5. 域范围过滤（StickyHosts 非空时只对命中的域名生效）；
// 6. 过期与删除（Max-Age<0 / Expires 已过 / 显式 Max-Age=0）；
// 7. Secure Cookie 不得走明文 http；
// 8. 罐子有上限，不能无界增长。

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// newStickyServer 造一个两个粘性开关都打开的 Server（测试用，不启动监听）。
func newStickyServer() *Server {
	s := New("127.0.0.1:0", nil)
	s.SetStickyCookie(true)
	s.SetStickyAuth(true)
	return s
}

// stickyReq 造一个发往 url 的请求（Host 留空，走 URL.Host 兜底 —— 与真实路径一致）。
func stickyReq(t *testing.T, method, rawurl string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, rawurl, nil)
	if err != nil {
		t.Fatalf("构造请求失败: %v", err)
	}
	return req
}

// stickyLearn 让 Server 从一条「假会话」里学一次会话状态。
func stickyLearn(s *Server, host, path string, reqH, respH [][2]string) {
	s.stickyRemember(&Flow{Host: host, Path: path, ReqHeaders: reqH, RespHeaders: respH})
}

// ---------------------------------------------------------------------------

func TestStickyDefaultOff(t *testing.T) {
	s := New("127.0.0.1:0", nil) // 刻意不开开关
	if s.StickyCookie() || s.StickyAuth() {
		t.Fatal("stickycookie / stickyauth 默认必须是关闭的")
	}
	// 即便罐子里有数据（理论上不会），关闭状态下也不许注入
	stickyLearn(s, "a.example.com", "/", nil, [][2]string{{"Set-Cookie", "sid=1"}})
	req := stickyReq(t, "GET", "https://a.example.com/x")
	s.stickyApplyToRequest(req)
	if got := req.Header.Get("Cookie"); got != "" {
		t.Fatalf("关闭状态下不该注入 Cookie，实际 %q", got)
	}
	if c, a := s.StickyStats(); c != 0 || a != 0 {
		t.Fatalf("关闭状态下不该学习任何数据，实际 cookie=%d auth=%d", c, a)
	}
}

func TestStickyCookieRememberAndInject(t *testing.T) {
	s := newStickyServer()
	// 登录响应：一个带 Domain 的（域匹配，覆盖子域），一个不带 Domain 的（hostOnly）
	stickyLearn(s, "api.example.com", "/login",
		[][2]string{{"Authorization", "Bearer TOK"}},
		[][2]string{
			{"Content-Type", "application/json"},
			{"Set-Cookie", "sid=abc; Path=/; Domain=.example.com; HttpOnly"},
			{"Set-Cookie", "theme=dark; Path=/"},
		})

	if c, a := s.StickyStats(); c != 2 || a != 1 {
		t.Fatalf("期望学到 2 条 Cookie / 1 条授权，实际 cookie=%d auth=%d", c, a)
	}

	// 同一域名 → 两条都该补上，Authorization 也该补上
	req := stickyReq(t, "GET", "https://api.example.com/v1/list")
	s.stickyApplyToRequest(req)
	if got := req.Header.Get("Cookie"); !strings.Contains(got, "sid=abc") || !strings.Contains(got, "theme=dark") {
		t.Fatalf("同域名应补上 sid 与 theme，实际 %q", got)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer TOK" {
		t.Fatalf("同域名应补上 Authorization，实际 %q", got)
	}

	// 子域名 → hostOnly 的 theme 不该跟过去，域匹配的 sid 应该跟过去
	req2 := stickyReq(t, "GET", "https://cdn.example.com/a.js")
	s.stickyApplyToRequest(req2)
	got2 := req2.Header.Get("Cookie")
	if !strings.Contains(got2, "sid=abc") {
		t.Fatalf("子域名应命中 Domain=.example.com 的 sid，实际 %q", got2)
	}
	if strings.Contains(got2, "theme=") {
		t.Fatalf("hostOnly 的 theme 不该发往子域名，实际 %q", got2)
	}
	// Authorization 按「域名」精确作用，子域名不共享
	if got := req2.Header.Get("Authorization"); got != "" {
		t.Fatalf("子域名不该拿到 Authorization，实际 %q", got)
	}

	// 无关域名 → 一个都不发
	req3 := stickyReq(t, "GET", "https://other.test/x")
	s.stickyApplyToRequest(req3)
	if got := req3.Header.Get("Cookie"); got != "" {
		t.Fatalf("无关域名不该注入 Cookie，实际 %q", got)
	}
}

func TestStickyClientValueWins(t *testing.T) {
	s := newStickyServer()
	stickyLearn(s, "a.example.com", "/", nil, [][2]string{
		{"Set-Cookie", "sid=old; Path=/"},
		{"Set-Cookie", "keep=1; Path=/"},
	})
	// 客户端自己带了 sid（刚在别处登录过）→ 必须保留客户端的，只补 keep
	req := stickyReq(t, "GET", "https://a.example.com/x")
	req.Header.Set("Cookie", "sid=NEW")
	s.stickyApplyToRequest(req)
	got := req.Header.Get("Cookie")
	if !strings.HasPrefix(got, "sid=NEW") {
		t.Fatalf("客户端自带的 Cookie 必须原样在前，实际 %q", got)
	}
	if strings.Contains(got, "sid=old") {
		t.Fatalf("不该用记忆里的旧值覆盖客户端，实际 %q", got)
	}
	if !strings.Contains(got, "keep=1") {
		t.Fatalf("应补上空缺的 keep，实际 %q", got)
	}

	// Authorization 同理
	stickyLearn(s, "b.example.com", "/", [][2]string{{"Authorization", "Bearer OLD"}}, nil)
	req2 := stickyReq(t, "GET", "https://b.example.com/x")
	req2.Header.Set("Authorization", "Bearer NEW")
	s.stickyApplyToRequest(req2)
	if got := req2.Header.Get("Authorization"); got != "Bearer NEW" {
		t.Fatalf("客户端自带的 Authorization 必须优先，实际 %q", got)
	}
}

func TestStickyPathMatchBoundary(t *testing.T) {
	cases := []struct {
		reqPath, cookiePath string
		want                bool
	}{
		{"/a/b", "/", true},
		{"/a/b", "", true},
		{"/a/b", "/a", true},
		{"/a/b", "/a/", true},
		{"/ab/c", "/a", false}, // 前缀相同但边界不是 '/' —— 经典漏洞点
		{"/ab", "/a", false},
		{"/a", "/a/b", false},
		{"/api/v1", "/api", true},
	}
	for _, c := range cases {
		if got := cookiePathMatch(c.reqPath, c.cookiePath); got != c.want {
			t.Errorf("cookiePathMatch(%q, %q) = %v，期望 %v", c.reqPath, c.cookiePath, got, c.want)
		}
	}
}

func TestStickyDomainMatchNoIPSubstring(t *testing.T) {
	ip := stickyCookieRec{Domain: "2.3.4.5", HostOnly: false}
	if cookieDomainMatch("1.2.3.4.5", ip) {
		t.Fatal("IP 之间不许做子域匹配 —— 否则 2.3.4.5 会被 1.2.3.4.5 之类命中")
	}
	host := stickyCookieRec{Domain: "example.com", HostOnly: true}
	if cookieDomainMatch("sub.example.com", host) {
		t.Fatal("hostOnly 的 Cookie 只对完全相等的域名生效")
	}
	dom := stickyCookieRec{Domain: "example.com", HostOnly: false}
	if !cookieDomainMatch("sub.example.com", dom) {
		t.Fatal("域匹配应覆盖子域名")
	}
	if cookieDomainMatch("notexample.com", dom) {
		t.Fatal("notexample.com 不该被 example.com 匹配（后缀必须带点）")
	}
	if !cookieDomainMatch("example.com", dom) {
		t.Fatal("域匹配也应命中权威域名本身")
	}
}

func TestStickyDefaultPathRFC6265(t *testing.T) {
	cases := map[string]string{
		"/a/b/c": "/a/b",
		"/a/b/":  "/a/b",
		"/a":     "/",
		"/":      "/",
		"":       "/",
		"abc":    "/",
	}
	for in, want := range cases {
		if got := stickyDefaultPath(in); got != want {
			t.Errorf("stickyDefaultPath(%q) = %q，期望 %q", in, got, want)
		}
	}
}

func TestStickySecureOnlyOverHTTPS(t *testing.T) {
	s := newStickyServer()
	stickyLearn(s, "s.example.com", "/", nil, [][2]string{
		{"Set-Cookie", "sec=1; Path=/; Secure"},
		{"Set-Cookie", "plain=1; Path=/"},
	})
	// http：Secure 的不许发
	req := stickyReq(t, "GET", "http://s.example.com/x")
	s.stickyApplyToRequest(req)
	got := req.Header.Get("Cookie")
	if strings.Contains(got, "sec=1") {
		t.Fatalf("Secure Cookie 不得走明文 http，实际 %q", got)
	}
	if !strings.Contains(got, "plain=1") {
		t.Fatalf("非 Secure 的应照常发送，实际 %q", got)
	}
	// https：两条都发
	req2 := stickyReq(t, "GET", "https://s.example.com/x")
	s.stickyApplyToRequest(req2)
	got2 := req2.Header.Get("Cookie")
	if !strings.Contains(got2, "sec=1") || !strings.Contains(got2, "plain=1") {
		t.Fatalf("https 下两条都该发，实际 %q", got2)
	}
}

func TestStickyExpiryAndDeletion(t *testing.T) {
	s := newStickyServer()
	// 1) 已过期（Expires 在过去）不该被记住
	past := time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat)
	stickyLearn(s, "e.example.com", "/", nil, [][2]string{
		{"Set-Cookie", "dead=1; Path=/; Expires=" + past},
	})
	if c, _ := s.StickyStats(); c != 0 {
		t.Fatalf("已过期的 Cookie 不该进罐子，实际 %d 条", c)
	}

	// 2) 正常写入后再被 Max-Age 删除
	stickyLearn(s, "e.example.com", "/", nil, [][2]string{{"Set-Cookie", "sid=1; Path=/"}})
	if c, _ := s.StickyStats(); c != 1 {
		t.Fatalf("期望 1 条，实际 %d", c)
	}
	stickyLearn(s, "e.example.com", "/", nil, [][2]string{{"Set-Cookie", "sid=; Path=/; Max-Age=0"}})
	if c, _ := s.StickyStats(); c != 0 {
		t.Fatalf("显式 Max-Age=0 应当删除该 Cookie，实际剩 %d 条", c)
	}
	req := stickyReq(t, "GET", "https://e.example.com/x")
	s.stickyApplyToRequest(req)
	if got := req.Header.Get("Cookie"); got != "" {
		t.Fatalf("删除后不该再注入，实际 %q", got)
	}

	// 3) 过期条目在注入时被惰性清掉
	s.stickyJar.mu.Lock()
	s.stickyJar.cookies = append(s.stickyJar.cookies, stickyCookieRec{
		Domain: "e.example.com", Path: "/", Name: "gone", Value: "1",
		Expires: time.Now().Add(-time.Minute).Unix(),
	})
	s.stickyJar.mu.Unlock()
	req2 := stickyReq(t, "GET", "https://e.example.com/x")
	s.stickyApplyToRequest(req2)
	if got := req2.Header.Get("Cookie"); got != "" {
		t.Fatalf("过期条目不该被发出，实际 %q", got)
	}
	if c, _ := s.StickyStats(); c != 0 {
		t.Fatalf("过期条目应被惰性清理，实际剩 %d 条", c)
	}
}

func TestStickyHostFilter(t *testing.T) {
	s := newStickyServer()
	s.SetStickyHosts("*.example.com, 10.0.0.0/8")
	if got := s.StickyHosts(); got != "*.example.com,10.0.0.0/8" {
		t.Fatalf("回显格式不对：%q", got)
	}
	stickyLearn(s, "a.example.com", "/", nil, [][2]string{{"Set-Cookie", "sid=1; Path=/"}})
	stickyLearn(s, "other.test", "/", nil, [][2]string{{"Set-Cookie", "sid=2; Path=/"}})
	// 只有命中的域名被学习
	if c, _ := s.StickyStats(); c != 1 {
		t.Fatalf("只有命中域范围的域名才该被学习，实际 %d 条", c)
	}
	// 命中域名的请求才注入
	r1 := stickyReq(t, "GET", "https://a.example.com/x")
	s.stickyApplyToRequest(r1)
	if r1.Header.Get("Cookie") == "" {
		t.Fatal("命中域范围应注入")
	}
	r2 := stickyReq(t, "GET", "https://other.test/x")
	s.stickyApplyToRequest(r2)
	if r2.Header.Get("Cookie") != "" {
		t.Fatalf("未命中域范围不该注入，实际 %q", r2.Header.Get("Cookie"))
	}
	// 清空范围 → 恢复「全部生效」
	s.SetStickyHosts("")
	if !s.stickyHostMatch("anything.test") {
		t.Fatal("域范围为空时应对所有域名生效")
	}
}

func TestStickyCapacityBounded(t *testing.T) {
	s := newStickyServer()
	s.stickyJar.mu.Lock()
	for i := 0; i < maxStickyCookies+50; i++ {
		s.stickyStoreCookieLocked("c.example.com", "/", &http.Cookie{
			Name: "k" + strconv.Itoa(i), Value: "v", Path: "/",
		})
	}
	n := len(s.stickyJar.cookies)
	s.stickyJar.mu.Unlock()
	if n != maxStickyCookies {
		t.Fatalf("罐子必须有上限 %d，实际 %d", maxStickyCookies, n)
	}
	// FIFO：最旧的 k0 应被淘汰，最新的还在
	req := stickyReq(t, "GET", "https://c.example.com/x")
	s.stickyApplyToRequest(req)
	got := req.Header.Get("Cookie")
	if strings.Contains(got, "k0=v") {
		t.Fatal("超上限时应淘汰最旧的一条")
	}
	if !strings.Contains(got, "k"+strconv.Itoa(maxStickyCookies+49)+"=v") {
		t.Fatal("最新写入的必须还在")
	}
}

func TestStickyClear(t *testing.T) {
	s := newStickyServer()
	stickyLearn(s, "a.example.com", "/login",
		[][2]string{{"Authorization", "Bearer T"}},
		[][2]string{{"Set-Cookie", "sid=1; Path=/"}})
	if c, a := s.StickyStats(); c != 1 || a != 1 {
		t.Fatalf("准备数据失败：cookie=%d auth=%d", c, a)
	}
	s.ClearSticky()
	if c, a := s.StickyStats(); c != 0 || a != 0 {
		t.Fatalf("清空后应为空，实际 cookie=%d auth=%d", c, a)
	}
	// 清空后仍能重新学（不改变开关状态）
	if !s.StickyCookie() || !s.StickyAuth() {
		t.Fatal("清空数据不该顺手把开关关掉")
	}
	stickyLearn(s, "a.example.com", "/", nil, [][2]string{{"Set-Cookie", "sid=2; Path=/"}})
	if c, _ := s.StickyStats(); c != 1 {
		t.Fatalf("清空后应能重新学习，实际 %d 条", c)
	}
}

// TestStickyAppliedOnReplayE2E 是唯一一条「真的走完整转发路径」的粘性验证：
// 从重发路径（replay.go 里的 stickyApplyToRequest 调用点）出发，打到真实 httptest 上游，
// 直接看**上游收到的头**里到底有没有补上 Cookie / Authorization —— 不是看内部字段。
//
// 为什么只测重发这一条：明文 HTTP / MITM 两条转发路径在测试环境里上游必然是
// 127.0.0.1，而 isLocalHost 会把它判成「本机流量」走直连透传（不记录、不参与粘性），
// 凑不出靶子。其余四个调用点由同一个函数承担，另用「调用点静态核对」保证没漏挂。
func TestStickyAppliedOnReplayE2E(t *testing.T) {
	var gotCookie, gotAuth string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCookie = r.Header.Get("Cookie")
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(200)
	}))
	defer up.Close()

	s := newStickyServer()
	stickyLearn(s, "127.0.0.1", "/",
		[][2]string{{"Authorization", "Bearer E2E"}},
		[][2]string{{"Set-Cookie", "sid=e2e; Path=/"}})

	if _, err := s.Replay(ReplaySpec{Method: "GET", URL: up.URL + "/x"}); err != nil {
		t.Fatalf("重发失败: %v", err)
	}
	if !strings.Contains(gotCookie, "sid=e2e") {
		t.Fatalf("重发路径应补上 Cookie，上游实际收到 %q", gotCookie)
	}
	if gotAuth != "Bearer E2E" {
		t.Fatalf("重发路径应补上 Authorization，上游实际 %q", gotAuth)
	}

	// 关掉开关后，同一条路径不该再补任何头（默认关闭时的行为必须逐字节一致）
	s.SetStickyCookie(false)
	s.SetStickyAuth(false)
	gotCookie, gotAuth = "", ""
	if _, err := s.Replay(ReplaySpec{Method: "GET", URL: up.URL + "/y"}); err != nil {
		t.Fatalf("重发失败: %v", err)
	}
	if gotCookie != "" || gotAuth != "" {
		t.Fatalf("关闭后不该再补头，上游实际 cookie=%q auth=%q", gotCookie, gotAuth)
	}
}

// TestStickyMultipleSetCookieInOneHeader 钉住「一条响应多个 Set-Cookie」不漏。
func TestStickyMultipleSetCookieInOneHeader(t *testing.T) {
	s := newStickyServer()
	stickyLearn(s, "m.example.com", "/", nil, [][2]string{
		{"Set-Cookie", "a=1; Path=/"},
		{"Set-Cookie", "b=2; Path=/x"},
		{"Set-Cookie", "c=3; Path=/; Expires=Wed, 21 Oct 2099 07:28:00 GMT"},
	})
	if c, _ := s.StickyStats(); c != 3 {
		t.Fatalf("三条都该记住（含带逗号日期的 Expires），实际 %d", c)
	}
	req := stickyReq(t, "GET", "https://m.example.com/")
	s.stickyApplyToRequest(req)
	got := req.Header.Get("Cookie")
	if !strings.Contains(got, "a=1") || !strings.Contains(got, "c=3") {
		t.Fatalf("Path=/ 的两条都该发，实际 %q", got)
	}
	if strings.Contains(got, "b=2") {
		t.Fatalf("Path=/x 的不该命中 /，实际 %q", got)
	}
	req2 := stickyReq(t, "GET", "https://m.example.com/x/y")
	s.stickyApplyToRequest(req2)
	if !strings.Contains(req2.Header.Get("Cookie"), "b=2") {
		t.Fatalf("/x/y 应命中 Path=/x，实际 %q", req2.Header.Get("Cookie"))
	}
}
