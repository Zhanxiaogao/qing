package proxy

// 见 SPEC/ref §6
//
// 要解决什么问题
// --------------
// 浏览器与大部分 App 自己就维护 Cookie 和 Authorization，代理不必插手。但有两类客户端
// 完全不管会话状态：
//
// ① 脚本 / curl / 联调工具：每条请求都从零开始。登录接口拿到的 Set-Cookie 没人存，
// 下一条业务接口自然是未登录 —— 于是「先手动登录、再从响应里抠 Cookie、再手动贴到
// 下一条请求」成了固定动作，采集一轮要重复几十次。
// ② qing 自己的「重发」：重发的是「当初抓到的那条请求」，而当初那条可能压根没带
// Cookie（由浏览器补的），重发出去当然 401。
//
// sticky 就是让 qing 临时当一次「会话容器」：
//
// stickycookie：记住各域名收到的 Set-Cookie；之后凡是发往该域名的请求，
// 若它自己没带同名 Cookie，就由 qing 补上。
// stickyauth ：记住各域名最近一次用过的 Authorization；之后发往该域名的请求
// 若没有 Authorization，就用记住的那条。
//
// 与「客户端自己带的」的优先级：**客户端的永远优先**。sticky 只做「补空缺」，
// 绝不覆盖客户端已有的同名 Cookie / Authorization —— 否则你在浏览器里刚换的登录态
// 会被记忆里的旧态顶掉，属于最坏的一种「帮忙」。
//
// 为什么默认关闭、且**只存内存**
// ----------------------------
// - 它会**改变发往服务端的请求**（多出 Cookie / Authorization 头），与
// anticache / anticomp 同理，必须由用户显式开启。
// 也只存在内存里。因此这里刻意**不落盘**（不写 sticky.json），进程退出即清空；
// 界面另外提供「清空粘性数据」按钮，随时可手动抹掉。
//
// 挂钩点（越小越好）
// ------------------
// 请求侧：`sanitizeAntiHeaders` 之后的那一步，共 5 条转发路径各一行
// （明文 HTTP / CONNECT 隧道 h1 / MITM h1 / h2 / 重发）。
// 刻意**不含** 本机直连透传（不记录、不干预）与镜像转发（镜像语义是
// 「真的发出去的那一份的副本」，多带头就破坏了语义）。
// 响应侧：`publish` 一处 —— 所有路径最终都经过它（与 A16 的 trimBodies 同一理由），
// 从 f.RespHeaders 里捞 Set-Cookie、从 f.ReqHeaders 里捞 Authorization。

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxStickyCookies 是 Cookie 罐的容量上限。
// 抓包工具会看到大量域名的 Cookie，无上限的话长时间挂着会让内存只增不减。
const maxStickyCookies = 2000

// stickyCookieRec 是罐子里的一条 Cookie（已按 RFC 6265 归一）。
type stickyCookieRec struct {
	Domain   string // 归属域名（小写，不含端口）
	Path     string // 作用路径（永远非空）
	Name     string
	Value    string
	Secure   bool
	HostOnly bool  // true = 只对 Domain 完全相等的请求生效（Set-Cookie 未给 Domain 时的默认）
	Expires  int64 // unix 秒；0 = 会话 Cookie（进程内一直有效）
}

// stickyJar 是粘性数据的内存容器。零值不可用（auth map 需要初始化），
// 一律通过 Server 的方法访问。
type stickyJar struct {
	mu      sync.Mutex
	cookies []stickyCookieRec
	auth    map[string]string // 域名（小写不含端口）-> Authorization 原文
}

// ---------------------------------------------------------------------------
// 开关与配置（界面可改，读路径全是原子读，不加锁）
// ---------------------------------------------------------------------------

// SetStickyCookie 打开/关闭 stickycookie。
func (s *Server) SetStickyCookie(on bool) { s.stickyCookie.Store(on) }

// StickyCookie 报告 stickycookie 是否开启。
func (s *Server) StickyCookie() bool { return s.stickyCookie.Load() }

// SetStickyAuth 打开/关闭 stickyauth。
func (s *Server) SetStickyAuth(on bool) { s.stickyAuth.Store(on) }

// StickyAuth 报告 stickyauth 是否开启。
func (s *Server) StickyAuth() bool { return s.stickyAuth.Load() }

// SetStickyHosts 设置生效的域名范围（逗号/分号/空白分隔，语法同「跳过解密域名」）。
// 空串 = 对所有域名生效（默认）。解析规则与 hostPatternMatch 完全一致，可直接复用。
func (s *Server) SetStickyHosts(spec string) { s.stickyHosts.Store(parseHostPatterns(spec)) }

// StickyHosts 返回生效域名的文本形式（供界面回显）。
func (s *Server) StickyHosts() string {
	pats, _ := s.stickyHosts.Load().([]string)
	return strings.Join(pats, ",")
}

// stickyEnabled 报告是否有任一粘性功能开启（热路径的快速短路）。
func (s *Server) stickyEnabled() bool { return s.stickyCookie.Load() || s.stickyAuth.Load() }

// stickyHostMatch 判断 host 是否在生效范围内。
func (s *Server) stickyHostMatch(host string) bool {
	pats, _ := s.stickyHosts.Load().([]string)
	if len(pats) == 0 {
		return true // 未填 = 全部生效
	}
	for _, p := range pats {
		if hostPatternMatch(p, host) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// 请求侧：把记住的 Cookie / Authorization 补进即将发往上游的请求
// ---------------------------------------------------------------------------

// stickyApplyToRequest 就地为发往上游的请求补齐粘性头。
//
// 调用时机：必须在「逐跳头剥离 / anticache·anticomp 清理」**之后**。
// 理由：那两步会重写 Header 映射，先注入就可能被它们顺手抹掉；而 Cookie /
// Authorization 都不是逐跳头，放在后面注入最省心。
func (s *Server) stickyApplyToRequest(req *http.Request) {
	if req == nil || !s.stickyEnabled() {
		return // 快速短路：两个开关都关时，热路径只多一次原子读
	}
	host := hostOnlyLower(req.Host)
	if host == "" {
		host = hostOnlyLower(req.URL.Host)
	}
	if host == "" || !s.stickyHostMatch(host) {
		return
	}
	path := req.URL.Path
	if path == "" {
		path = "/"
	}

	s.stickyJar.mu.Lock()
	defer s.stickyJar.mu.Unlock()

	if s.stickyCookie.Load() {
		s.stickyInjectCookiesLocked(req, host, path, strings.EqualFold(req.URL.Scheme, "https"))
	}
	if s.stickyAuth.Load() {
		// 客户端自己带了 Authorization 就绝不覆盖（可能刚换过 token）
		if req.Header.Get("Authorization") == "" {
			if v, ok := s.stickyJar.auth[host]; ok && v != "" {
				req.Header.Set("Authorization", v)
			}
		}
	}
}

// stickyInjectCookiesLocked 在持有 jar 锁的前提下把命中作用域的 Cookie 合并进 Cookie 头。
// secure 表示本次请求走的是 https（只有 https 请求才允许带上 Secure Cookie，RFC 6265 §5.4）
func (s *Server) stickyInjectCookiesLocked(req *http.Request, host, path string, secure bool) {
	if len(s.stickyJar.cookies) == 0 {
		return
	}
	existing := req.Header.Get("Cookie")
	have := map[string]bool{}
	if existing != "" {
		// 客户端已带的先登记名字：sticky 只补空缺，同名一律让位给客户端
		probe := &http.Request{Header: http.Header{"Cookie": []string{existing}}}
		for _, ck := range probe.Cookies() {
			have[ck.Name] = true
		}
	}

	now := time.Now().Unix()
	// 顺手做一次惰性过期清理：只扫一遍，代价与注入同级，不必单开定时器
	kept := s.stickyJar.cookies[:0]
	add := make([]string, 0, 8)
	for i := range s.stickyJar.cookies {
		rec := s.stickyJar.cookies[i]
		if rec.Expires != 0 && rec.Expires <= now {
			continue // 过期，丢弃
		}
		kept = append(kept, rec)
		if rec.Secure && !secure {
			continue // Secure Cookie 不得走明文 http
		}
		if !cookieDomainMatch(host, rec) || !cookiePathMatch(path, rec.Path) {
			continue
		}
		if have[rec.Name] {
			continue // 客户端带了同名 → 以客户端为准
		}
		have[rec.Name] = true
		add = append(add, rec.Name+"="+rec.Value)
	}
	// 截断到 len(kept) 才能丢弃尾部残留（append 复用底层数组）
	s.stickyJar.cookies = kept

	if len(add) == 0 {
		return
	}
	if existing == "" {
		req.Header.Set("Cookie", strings.Join(add, "; "))
		return
	}
	req.Header.Set("Cookie", existing+"; "+strings.Join(add, "; "))
}

// ---------------------------------------------------------------------------
// 响应侧：从已完成的会话里学 Cookie / Authorization
// ---------------------------------------------------------------------------

// stickyRemember 从一条完成的会话里学习会话状态。
//
// 调用点只有 publish 一处 —— 所有转发路径最终都经过它（与 A16 trimBodies 同理）。
// 代价：两个开关都关时只是一次原子读。
func (s *Server) stickyRemember(f *Flow) {
	if f == nil || !s.stickyEnabled() {
		return
	}
	host := hostOnlyLower(f.Host)
	if host == "" || !s.stickyHostMatch(host) {
		return
	}

	s.stickyJar.mu.Lock()
	defer s.stickyJar.mu.Unlock()

	// stickyauth：记住这条请求用过的 Authorization（哪怕它来自客户端）
	if s.stickyAuth.Load() {
		if v := stickyFirstHeader(f.ReqHeaders, "Authorization"); v != "" {
			if s.stickyJar.auth == nil {
				s.stickyJar.auth = make(map[string]string, 8)
			}
			s.stickyJar.auth[host] = v
		}
	}

	if !s.stickyCookie.Load() || len(f.RespHeaders) == 0 {
		return
	}
	// 把 [][2]string 还原成 http.Header，交给标准库解析 Set-Cookie ——
	// 自己抠字符串很容易在 `Expires=Wed, 21 Oct 2015 07:28:00 GMT` 的逗号上翻车。
	h := make(http.Header, len(f.RespHeaders))
	for _, kv := range f.RespHeaders {
		if len(kv) == 2 {
			h.Add(kv[0], kv[1])
		}
	}
	setCookies := (&http.Response{Header: h}).Cookies()
	if len(setCookies) == 0 {
		return
	}
	reqPath := f.Path
	if reqPath == "" {
		reqPath = "/"
	}
	// rawSetCookie 与 setCookies 一一对应（readSetCookies 按 header 切片顺序遍历）。
	// 只为一件事：Go 把「没写 Max-Age」与「写了 Max-Age=0」都解析成 cookie.MaxAge==0，
	// 而后者按 RFC 6265 §5.2.2 是「立即失效」。只能回头扫一遍原文才能区分。
	rawSetCookie := h.Values("Set-Cookie")
	for i, ck := range setCookies {
		if i < len(rawSetCookie) && stickyExplicitMaxAgeNonPositive(rawSetCookie[i]) {
			ck.MaxAge = -1
		}
		s.stickyStoreCookieLocked(host, reqPath, ck)
	}
}

// stickyExplicitMaxAgeNonPositive 判断这条 Set-Cookie 原文里是否显式写了「Max-Age<=0」。
// 只看 Max-Age 属性本身，不关心它在值里长什么样（可能是 "0" 或带引号的 "0"）。
func stickyExplicitMaxAgeNonPositive(setCookie string) bool {
	for _, part := range strings.Split(setCookie, ";") {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) != 2 {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(kv[0]), "max-age") {
			continue
		}
		n, err := strconv.Atoi(strings.Trim(strings.TrimSpace(kv[1]), `"`))
		return err == nil && n <= 0
	}
	return false
}

// stickyStoreCookieLocked 把一条 Set-Cookie 归一后写进罐子（覆盖同 domain+path+name）。
func (s *Server) stickyStoreCookieLocked(reqHost, reqPath string, ck *http.Cookie) {
	if ck == nil || ck.Name == "" {
		return
	}
	rec := stickyCookieRec{
		Name:   ck.Name,
		Value:  ck.Value,
		Secure: ck.Secure,
	}
	if dom := strings.ToLower(strings.TrimSpace(ck.Domain)); dom != "" {
		rec.Domain = strings.TrimPrefix(dom, ".")
		rec.HostOnly = false
	} else {
		// 未给 Domain → 只对完全相等的域名生效（RFC 6265 §5.2.3）
		rec.Domain = reqHost
		rec.HostOnly = true
	}
	rec.Path = ck.Path
	if rec.Path == "" {
		rec.Path = stickyDefaultPath(reqPath)
	}

	// 删除语义：Max-Age<0 或 Expires 已过 → 把它从罐子里摘掉
	del := false
	now := time.Now()
	if ck.MaxAge < 0 {
		del = true
	} else if ck.MaxAge > 0 {
		rec.Expires = now.Add(time.Duration(ck.MaxAge) * time.Second).Unix()
	} else if !ck.Expires.IsZero() {
		if ck.Expires.Before(now) {
			del = true
		} else {
			rec.Expires = ck.Expires.Unix()
		}
	}

	for i := range s.stickyJar.cookies {
		c := &s.stickyJar.cookies[i]
		if c.Name != rec.Name || c.Domain != rec.Domain || c.Path != rec.Path {
			continue
		}
		if del {
			s.stickyJar.cookies = append(s.stickyJar.cookies[:i], s.stickyJar.cookies[i+1:]...)
		} else {
			*c = rec // 原地更新，保持原有次序
		}
		return
	}
	if del {
		return
	}
	if len(s.stickyJar.cookies) >= maxStickyCookies {
		// 淘汰最旧的一条（FIFO）
		copy(s.stickyJar.cookies, s.stickyJar.cookies[1:])
		s.stickyJar.cookies = s.stickyJar.cookies[:len(s.stickyJar.cookies)-1]
	}
	s.stickyJar.cookies = append(s.stickyJar.cookies, rec)
}

// ---------------------------------------------------------------------------
// 维护接口（供界面显示与清空）
// ---------------------------------------------------------------------------

// StickyStats 返回当前记忆量（Cookie 条数、带授权的域名数）。
func (s *Server) StickyStats() (cookies, auths int) {
	s.stickyJar.mu.Lock()
	defer s.stickyJar.mu.Unlock()
	return len(s.stickyJar.cookies), len(s.stickyJar.auth)
}

// ClearSticky 清空全部粘性数据（Cookie 与授权）。
// 不做确认 —— 数据只在内存里、丢了自然重新学，但界面上仍会提示一次。
func (s *Server) ClearSticky() {
	s.stickyJar.mu.Lock()
	defer s.stickyJar.mu.Unlock()
	s.stickyJar.cookies = nil
	s.stickyJar.auth = nil
}

// ---------------------------------------------------------------------------
// RFC 6265 的匹配规则（§5.1.3 域名匹配 / §5.1.4 路径匹配）
// ---------------------------------------------------------------------------

// cookieDomainMatch 判断请求域名是否落在 Cookie 的归属域内。
func cookieDomainMatch(host string, rec stickyCookieRec) bool {
	d := rec.Domain
	if d == "" {
		return false
	}
	if rec.HostOnly || host == d {
		return host == d
	}
	// 子域匹配：host 必须以 "." + domain 结尾；IP 地址**不做**子域匹配
	// （RFC 6265 §5.1.3 明确排除 IP，否则 "1.2.3.4" 会被 "2.3.4" 这种域匹配上）
	if net.ParseIP(host) != nil || net.ParseIP(d) != nil {
		return false
	}
	return strings.HasSuffix(host, "."+d)
}

// cookiePathMatch 判断请求路径是否落在 Cookie 的作用路径内。
func cookiePathMatch(reqPath, cookiePath string) bool {
	if cookiePath == "" || cookiePath == "/" {
		return true
	}
	if reqPath == cookiePath {
		return true
	}
	if !strings.HasPrefix(reqPath, cookiePath) {
		return false
	}
	// 前缀匹配还不够：/foo 不该匹配 /foobar
	return strings.HasSuffix(cookiePath, "/") || reqPath[len(cookiePath)] == '/'
}

// stickyDefaultPath 按 RFC 6265 §5.1.4 求默认作用路径（Set-Cookie 未给 Path 时）。
func stickyDefaultPath(reqPath string) string {
	if reqPath == "" || reqPath[0] != '/' {
		return "/"
	}
	if i := strings.LastIndex(reqPath, "/"); i > 0 {
		return reqPath[:i]
	}
	return "/"
}

// stickyFirstHeader 从 [][2]string 里取某个头的第一个值（大小写不敏感）。
func stickyFirstHeader(pairs [][2]string, name string) string {
	for _, kv := range pairs {
		if len(kv) != 2 {
			continue
		}
		if strings.EqualFold(kv[0], name) {
			return kv[1]
		}
	}
	return ""
}
