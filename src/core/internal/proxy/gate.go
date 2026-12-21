package proxy

// 见 SPEC/ref §6
//
// 本文件集中三块**只影响「流量去哪、要不要拦、要不要记」**的策略，与 TLS 策略
// （policy.go）分开：policy.go 管的是「连接怎么建」，这里管的是「请求要不要过 / 发去哪」。
//
// 见 SPEC/ref §6
// —— 命中 block 直接拒；allow 非空时只放行命中项。
// 价值：抓移动端时一眼看出「哪个域名在偷偷上报」，直接掐掉，不必改 hosts / 抓包客户端配置；
// 以及把抓包范围**收敛**到关心的域名，避免列表被无关流量淹没。
//
// 见 SPEC/ref §6
// —— 把某个域名映射到**本地文件**（前端本地联调：不发版改一行 JS）
// 或**另一个地址**（把线上域名指到本地/内网服务）。
// 价值：不用改 hosts（改 hosts 会影响整机、且和抓包工具抢流量），
// 而且**只在抓包期间生效**、关掉即恢复。
//
// 见 SPEC/ref §6
// —— 超过阈值的 body 不保留内容（仍完整转发、仍记录大小）。
// 见 SPEC/ref §6

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// A13：拦截 / 放行名单
// ---------------------------------------------------------------------------

// hostGate 是两张名单的只读快照（原子替换，读路径无锁）。
type hostGate struct {
	block []string
	allow []string
}

// ValidateHostAccess 只校验不落地（供「先校验后应用」用）。
// 语法与「跳过解密」完全一致（复用 parseHostPatterns / hostPatternMatch）：
// 精确域名、*.example.com（含裸域）、CIDR 网段、含 *? 的通配。
func ValidateHostAccess(blockSpec, allowSpec string) error {
	for _, spec := range [2]string{blockSpec, allowSpec} {
		for _, p := range parseHostPatterns(spec) {
			if strings.Contains(p, "/") {
				if _, _, err := net.ParseCIDR(p); err != nil {
					return fmt.Errorf("无效的网段：%s", p)
				}
			}
		}
	}
	return nil
}

// SetHostAccess 应用两张名单。两个参数都为空 = 关闭闸门（保持历史行为）。
func (s *Server) SetHostAccess(blockSpec, allowSpec string) error {
	if err := ValidateHostAccess(blockSpec, allowSpec); err != nil {
		return err
	}
	s.hostGate.Store(&hostGate{
		block: parseHostPatterns(blockSpec),
		allow: parseHostPatterns(allowSpec),
	})
	// R1：老名单**不再作为独立机制长期存在** —— 这里立刻把它们迁进网关条目
	// （幂等；迁移后网关才是唯一真源，设置页里那两张名单退化成"一次性导入口子"）。
	if n, done := s.MigrateLegacyHostAccess(blockSpec, allowSpec); done {
		log.Printf("已把拦截/放行名单迁移进网关：新增 %d 条 L4 条目", n)
	}
	return nil
}

// HostAccessLists 返回两张名单的文本形式（供界面回显）。
func (s *Server) HostAccessLists() (block, allow string) {
	g, _ := s.hostGate.Load().(*hostGate)
	if g == nil {
		return "", ""
	}
	return strings.Join(g.block, ","), strings.Join(g.allow, ",")
}

// ShouldBlockHost 判断某个 host（可带端口）是否应当被拒绝，并给出原因。
//
// 判定顺序：**先看 block，再看 allow** —— 这样「allow 里放行了一整段、再单独 block 一个域名」
// 能表达出来（block 优先级更高）。allow 非空时，未命中 allow 的一律拒绝。
func (s *Server) ShouldBlockHost(host string) (bool, string) {
	blocked, why, _ := s.ShouldBlockHostExForClient(host, "", "")
	return blocked, why
}

// ShouldBlockHostForClient 同 ShouldBlockHost，但携带发起进程名与手机包名以支持按应用绕行优先。
func (s *Server) ShouldBlockHostForClient(host, appName, appPkg string) (bool, string) {
	blocked, why, _ := s.ShouldBlockHostExForClient(host, appName, appPkg)
	return blocked, why
}

// ShouldBlockHostEx 同 ShouldBlockHost，但额外报告「命中的是拦截名单，还是放行名单未命中」。
//
// 为什么要把这个区别带出来：网关拦截现在要**留痕**（否则「拦截器 = 网关」这条搜索条件
// 永远搜不出东西），但两种策略的留痕代价完全不同 ——
// - block（拦截名单）是用户**点名**要拦的，量少且正是用户想看的 → 一律留痕；
// - allow（放行名单）未命中会拦掉**绝大多数**域名，若 CONNECT 那一跳也留痕，
// 列表会被隧道级记录淹没（浏览器打开一个页面就是几十条 CONNECT）→ CONNECT 层
// 只对 block 命中留痕。请求层（明文 HTTP / 解密后）不受此限，因为那里才有真实域名可看。
func (s *Server) ShouldBlockHostEx(host string) (blocked bool, why string, explicit bool) {
	return s.ShouldBlockHostExForClient(host, "", "")
}

// ShouldBlockHostExForClient 同 ShouldBlockHostEx，并把发起进程名/手机包名带入网关 L4 绕行优先判定。
func (s *Server) ShouldBlockHostExForClient(host, appName, appPkg string) (blocked bool, why string, explicit bool) {
	// 见 SPEC/ref §12
	//
	// ① 网关的「绕行」判定优先。官方优先级是
	// 「仅允许 > 绕行 > 屏蔽 > 挂起」（见 gwPriority），也就是**绕行 > 屏蔽**。
	// 这一条同时覆盖两个官方语义：
	// · 「仅允许」未命中 → 折算成绕行（见 gwDecide 里引的官方文档：
	// 非匹配的流量将执行绕行策略，不是屏蔽）
	// · 「绕行」与「屏蔽」同时命中 → 走绕行
	// 此前这里不看 gwDecide、只按名单自己判，于是：屏蔽与绕行同时命中时屏蔽抢先；
	// 「仅允许」未命中被当成「不在放行名单内」直接拒绝（等于防火墙默认拒绝）。
	// 两个语义都与官方文档相反，且 gateway_test.go 早就锁住了正确期望。
	if d := s.GatewayL4DecisionForClient(host, appName, appPkg); d.Bypass {
		return false, "", false
	}

	// ② 名单判定：**屏蔽优先于仅允许**（保持既有行为，本次不动）。
	// 老的拦截/放行名单已被 MigrateLegacyHostAccess 搬进网关（gateway.go 注释：
	// 迁移后老名单不再单独生效、判定统一走网关），这里做合并读取 ——
	// 合并而不是替换，是为了让「迁移尚未发生」（老机器刚升级、还没进过设置页）
	// 时行为不倒退。
	gwBlock, gwAllow := s.gatewayL4HostPatterns()
	g, _ := s.hostGate.Load().(*hostGate)
	block, allow := gwBlock, gwAllow
	if g != nil {
		block = append(append([]string{}, block...), g.block...)
		allow = append(append([]string{}, allow...), g.allow...)
	}
	if len(block) == 0 && len(allow) == 0 {
		return false, "", false
	}
	for _, p := range block {
		if hostPatternMatch(p, host) {
			return true, "命中网关屏蔽（L4）：" + p, true
		}
	}
	if len(allow) > 0 {
		for _, p := range allow {
			if hostPatternMatch(p, host) {
				return false, "", false
			}
		}
		// 走到这里说明「allow 非空但没命中」——正常情况下 ① 已经按绕行放行了，
		// 这条兜底只对「迁移尚未发生、只有老名单」的机器生效。
		return true, "不在网关仅允许（L4）名单内", false
	}
	return false, "", false
}

// HostAccessEnabled 报告闸门是否处于开启状态（供界面提示）。
func (s *Server) HostAccessEnabled() bool {
	gwBlock, gwAllow := s.gatewayL4HostPatterns()
	g, _ := s.hostGate.Load().(*hostGate)
	n := len(gwBlock) + len(gwAllow)
	if g != nil {
		n += len(g.block) + len(g.allow)
	}
	return n > 0
}

// ---------------------------------------------------------------------------
// A13 × 列表可见性：被拦下的请求也要入库
// ---------------------------------------------------------------------------
//
// 而「拦截器 = 网关」这条结构化搜索条件要有数据可匹配，就必须把拦截动作留痕 ——
// 否则用户勾了「网关」永远搜不出东西，正是本轮要消灭的「条件不生效」。
//
// 留痕不等于原样转发：被拦会话 StatusCode=403、Error 写明原因、没有响应体，
// 列表里一眼能看出「这条是被自己拦的」，而不是「抓不到」。

// gateBlock 描述一条被网关拦下的请求（用于入库）。
type gateBlock struct {
	Method     string
	Scheme     string
	Host       string
	Path       string
	URL        string
	ClientAddr string
	Package    string // 客户端自报的 Android 包名（可参与应用网关规则匹配与展示）
	LocalApp   string // 入口预解析的本机进程名
	Protocol   string
	ProxyProto string
	Reason     string
}

// publishGateBlock 记录一条「被网关拦下」的会话并上屏，返回该会话。
func (s *Server) publishGateBlock(g gateBlock) *Flow {
	now := time.Now()
	f := &Flow{
		ID:         s.nextID(),
		Method:     g.Method,
		Scheme:     g.Scheme,
		Host:       g.Host,
		Path:       g.Path,
		URL:        g.URL,
		StatusCode: http.StatusForbidden,
		StatusText: http.StatusText(http.StatusForbidden),
		Time:       now,
		Protocol:   g.Protocol,
		ProxyProto: g.ProxyProto,
		Source:     "qing",
		// 用 Error 而不是 Notes：Notes 的语义是「转发完好、只是记录/改写打了折扣」，
		// 而被拦是**没有转发**，属于失败 —— 用 Error 界面上才是红点，详情里也有原因。
		Error:      "被拦截：" + g.Reason,
		ReqStartMs: now.UnixMilli(),
		ReqEndMs:   now.UnixMilli(), // 被拦即终止，没有响应阶段
	}
	f.Interceptors = []string{"gate"}
	// ：把「命中哪一类网关行为」写进会话，详情「总览」显示用。
	// L4 只有屏蔽 / 仅允许两种可能（「仅允许」未命中也走这条，见 ShouldBlockHostEx）。
	f.GatewayAction = "屏蔽（L4）"
	if strings.Contains(g.Reason, "仅允许") {
		f.GatewayAction = "仅允许（L4）"
	}
	if g.ClientAddr != "" {
		f.setClientWithLocalApp(g.ClientAddr, g.Package, g.LocalApp)
		f.ConnID = s.connIDFor(g.ClientAddr)
	}
	s.publish(f)
	return f
}

// ---------------------------------------------------------------------------
// A10：本地映射
// ---------------------------------------------------------------------------

// MapLocalRule 是一条映射规则。
type MapLocalRule struct {
	Pattern string `json:"pattern"` // 域名模式（语法同 hostPatternMatch）
	Target  string `json:"target"`  // 目标：文件路径，或 host:port / http(s)://host:port
	IsFile  bool   `json:"isFile"`  // true=映射到本地文件；false=映射到另一个地址
}

// ParseMapLocal 解析映射规则文本。每行一条，形如：
//
// example.com = 127.0.0.1:8080
// *.cdn.example.com -> C:\proj\dist
// api.example.com = http://10.0.0.5:9000
// static.example.com/app.js = D:/proj/dist/app.js
//
// 分隔符支持 `=`、`->`、`=>`，也支持「模式 + 空白 + 目标」。
// 模式与目标都允许带路径：模式里的路径前缀按「URL 路径前缀」匹配（更精确）。
func ParseMapLocal(spec string) ([]MapLocalRule, error) {
	var out []MapLocalRule
	for _, raw := range strings.Split(spec, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		pat, tgt := splitMapLine(line)
		if pat == "" || tgt == "" {
			return nil, fmt.Errorf("无法解析的映射规则：%s（应形如 example.com = 127.0.0.1:8080）", line)
		}
		if err := validateMapPattern(pat); err != nil {
			return nil, err
		}
		r := MapLocalRule{Pattern: strings.ToLower(pat), Target: tgt}
		r.IsFile = looksLikeFilePath(tgt)
		if !r.IsFile {
			h, p, err := normalizeDialTarget(tgt)
			if err != nil {
				return nil, fmt.Errorf("无效的目标地址「%s」：%v", tgt, err)
			}
			// 端口留空时保持原样（不写 "host:"）—— 由 mapDialTarget 依原 scheme 补。
			r.Target = h
			if p != "" {
				r.Target = net.JoinHostPort(h, p)
			}
		}
		out = append(out, r)
	}
	return out, nil
}

// ValidateMapLocal 只校验不落地。
func ValidateMapLocal(spec string) error {
	_, err := ParseMapLocal(spec)
	return err
}

// SetMapLocal 应用映射规则；空串 = 关闭映射。
//
// 必须清掉空闲连接：http.Transport 会按「URL 的 host」复用连接，
// 上一次未映射时建的连接会被复用 → 新加的映射**静默不生效**。
func (s *Server) SetMapLocal(spec string) error {
	rules, err := ParseMapLocal(spec)
	if err != nil {
		return err
	}
	s.mapLocal.Store(rules)
	s.closeIdleUpstreams()
	return nil
}

// MapLocalSpec 返回规则文本（供界面回显，每行一条）。
func (s *Server) MapLocalSpec() string {
	rules, _ := s.mapLocal.Load().([]MapLocalRule)
	lines := make([]string, 0, len(rules))
	for _, r := range rules {
		lines = append(lines, r.Pattern+" = "+r.Target)
	}
	return strings.Join(lines, "\n")
}

// MapLocalRules 返回只读规则快照。
func (s *Server) MapLocalRules() []MapLocalRule {
	rules, _ := s.mapLocal.Load().([]MapLocalRule)
	out := make([]MapLocalRule, len(rules))
	copy(out, rules)
	return out
}

// MapTargetFor 查找某个「host + URL 路径」命中的映射规则。
// 返回的 target 是规范化后的目标（文件用绝对路径，地址用 host:port）。
func (s *Server) MapTargetFor(host, urlPath string) (MapLocalRule, bool) {
	rules, _ := s.mapLocal.Load().([]MapLocalRule)
	if len(rules) == 0 {
		return MapLocalRule{}, false
	}
	h := hostOnlyLower(host)
	for _, r := range rules {
		pat := r.Pattern
		patHost, patPath := pat, ""
		if i := strings.Index(pat, "/"); i >= 0 && !looksLikeCIDR(pat) {
			patHost, patPath = pat[:i], pat[i:]
		}
		if !hostPatternMatch(patHost, h) {
			continue
		}
		// 路径前缀：模式带路径时必须前缀匹配（大小写敏感，路径本来就区分大小写）
		if patPath != "" && !strings.HasPrefix(urlPath, patPath) {
			continue
		}
		return r, true
	}
	return MapLocalRule{}, false
}

// splitMapLine 把一行拆成「模式 + 目标」。
func splitMapLine(line string) (string, string) {
	for _, sep := range []string{"->", "=>"} {
		if i := strings.Index(line, sep); i > 0 {
			return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+len(sep):])
		}
	}
	// 单个 = 作为分隔符（但不要误伤 http://x?a=b 里的 =）
	if i := strings.Index(line, "="); i > 0 {
		return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])
	}
	// 退到空白分隔
	if i := strings.IndexAny(line, " \t"); i > 0 {
		return strings.TrimSpace(line[:i]), strings.TrimSpace(line[i+1:])
	}
	return "", ""
}

// looksLikeCIDR 判断模式里的 / 是网段而不是路径前缀。
func looksLikeCIDR(pat string) bool {
	if !strings.Contains(pat, "/") {
		return false
	}
	_, _, err := net.ParseCIDR(pat)
	return err == nil
}

// validateMapPattern 校验模式部分（网段必须合法；域名不能为空；不能残留分隔符）。
func validateMapPattern(pat string) error {
	// 分隔符残留 = 用户写成了「= 127.0.0.1:8080」（漏了域名）。域名里本来就不含这些字符，
	// 所以直接拒掉；注意**不能**把 ? 算进来 —— 它是合法的通配符。
	if strings.ContainsAny(pat, "=><") {
		return fmt.Errorf("映射规则缺少域名或含非法字符：%s", pat)
	}
	if strings.Contains(pat, "/") && looksLikeCIDR(pat) {
		return nil // 合法网段
	}
	hostPart := pat
	if i := strings.Index(pat, "/"); i >= 0 {
		hostPart = pat[:i]
	}
	hostPart = strings.Trim(hostPart, "[]")
	if hostPart == "" {
		return fmt.Errorf("映射规则缺少域名：%s", pat)
	}
	return nil
}

// looksLikeFilePath 判断映射目标是不是本地文件（而不是 host:port）。
//
// ⚠ 判定顺序有讲究：**先认 Windows 盘符路径**。`D:/proj/dist` 会被
// net.SplitHostPort 解析成 host="D" + port="/proj/dist"（err 还是 nil），
// 若先做 host:port 判定就会把它当成「地址」，然后在端口校验时炸掉 ——
// 实测踩过，报错是「无效端口：\Users\...\inject.js」这种看着莫名其妙的串。
func looksLikeFilePath(tgt string) bool {
	low := strings.ToLower(tgt)
	if strings.HasPrefix(low, "file://") {
		return true
	}
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		return false
	}
	if isWindowsDrivePath(tgt) {
		return true
	}
	// 以分隔符开头 = 绝对路径（Unix 路径 / Windows UNC）
	if strings.HasPrefix(tgt, "/") || strings.HasPrefix(tgt, "\\") {
		return true
	}
	if h, p, err := net.SplitHostPort(tgt); err == nil {
		if _, ok := parsePortNum(p); ok && h != "" {
			return false // 明确的「主机 + 纯数字端口」→ 地址
		}
		return true // 冒号后面不是数字（如 D:/x）→ 当文件
	}
	if strings.ContainsAny(tgt, "/\\") {
		return true // 相对路径，如 dist/index.html
	}
	// 纯主机名 / 纯 IP：按地址处理，端口由 mapDialTarget 依原 scheme 补
	return false
}

// isWindowsDrivePath 判断是否是 Windows 盘符路径（C:\x 或 C:/x）。
func isWindowsDrivePath(s string) bool {
	if len(s) < 3 {
		return false
	}
	c := s[0]
	if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
		return false
	}
	return s[1] == ':' && (s[2] == '\\' || s[2] == '/')
}

// normalizeDialTarget 把目标地址规范化成 host + port（port 可为空 = 由 scheme 补）。
func normalizeDialTarget(tgt string) (string, string, error) {
	t := strings.TrimSpace(tgt)
	if i := strings.Index(t, "://"); i >= 0 {
		t = t[i+3:]
	}
	// 去掉可能带的路径（http://127.0.0.1:8080/base → 127.0.0.1:8080）
	if i := strings.IndexAny(t, "/?#"); i >= 0 {
		t = t[:i]
	}
	if t == "" {
		return "", "", fmt.Errorf("目标为空")
	}
	if h, p, err := net.SplitHostPort(t); err == nil {
		if h == "" {
			return "", "", fmt.Errorf("缺少主机名")
		}
		// 端口只认纯数字：不用 net.LookupPort —— 它会接受 "0"，也会把
		// 端口位置上的任意字符串按服务名去查，判定反而更松。
		n, ok := parsePortNum(p)
		if !ok || n <= 0 || n > 65535 {
			return "", "", fmt.Errorf("无效端口：%s", p)
		}
		return h, p, nil
	}
	// 只给了主机名：没有端口，交给调用方按原 scheme 补
	return t, "", nil
}

func parsePortNum(s string) (int, bool) {
	n := 0
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
		n = n*10 + int(s[i]-'0')
	}
	return n, true
}

// mapFileTarget 返回映射到文件时的本地路径（去掉 file:// 前缀，转成当前系统的路径写法）。
func mapFileTarget(tgt string) string {
	p := tgt
	if strings.HasPrefix(strings.ToLower(p), "file://") {
		p = p[len("file://"):]
		// Windows: file:///C:/x → /C:/x → 去掉开头的 /
		if len(p) >= 3 && p[0] == '/' && p[2] == ':' {
			p = p[1:]
		}
	}
	return p
}

// ReadMapFile 读取映射到本地文件的内容；返回内容与 MIME 类型。
func ReadMapFile(rule MapLocalRule) ([]byte, string, error) {
	p := mapFileTarget(rule.Target)
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, "", fmt.Errorf("读取映射文件失败：%v", err)
	}
	return b, mimeForFile(p), nil
}

// mimeForFile 按扩展名推断 MIME（HTTP 响应头要它，浏览器才会按类型处理）。
func mimeForFile(p string) string {
	low := strings.ToLower(p)
	switch {
	case strings.HasSuffix(low, ".html"), strings.HasSuffix(low, ".htm"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(low, ".js"), strings.HasSuffix(low, ".mjs"):
		return "application/javascript; charset=utf-8"
	case strings.HasSuffix(low, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(low, ".json"):
		return "application/json; charset=utf-8"
	case strings.HasSuffix(low, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(low, ".png"):
		return "image/png"
	case strings.HasSuffix(low, ".jpg"), strings.HasSuffix(low, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(low, ".gif"):
		return "image/gif"
	case strings.HasSuffix(low, ".webp"):
		return "image/webp"
	case strings.HasSuffix(low, ".ico"):
		return "image/x-icon"
	case strings.HasSuffix(low, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(low, ".woff"):
		return "font/woff"
	case strings.HasSuffix(low, ".ttf"):
		return "font/ttf"
	case strings.HasSuffix(low, ".txt"), strings.HasSuffix(low, ".log"):
		return "text/plain; charset=utf-8"
	case strings.HasSuffix(low, ".xml"):
		return "application/xml; charset=utf-8"
	case strings.HasSuffix(low, ".wasm"):
		return "application/wasm"
	case strings.HasSuffix(low, ".map"):
		return "application/json; charset=utf-8"
	}
	// 兜底：bin 会让浏览器下载，不如按文本给（本地联调里多是小文本）
	return "text/plain; charset=utf-8"
}

// ---------------------------------------------------------------------------
// 拨号层：把映射目标带到真正建连的那一刻
// ---------------------------------------------------------------------------
//
// 为什么不直接改 outReq.URL.Host：那样 TLS 的 SNI 与证书校验名会跟着变成映射目标，
// 本地服务多半没有对应证书 → 校验失败，或者 SNI 发错导致上游回错站点。
// 走 DialContext 覆盖则**只改「拨到哪」**，URL / Host 头 / SNI / 证书校验名全部保持原样 ——
// 这正是「把线上域名指到本地服务」该有的语义。
//
// 目标通过**请求 context** 传递：http.Transport 建连时用的 ctx 就是请求的 ctx
// （Transport.roundTrip → getConn → dialConn → DialContext 一路派生），
// 所以 WithValue 能一路带到拨号点，不需要为每条规则建一份 transport。

type mapTargetCtxKey struct{}

// dialWithMap 是两份上游 transport 共用的 DialContext。
func (s *Server) dialWithMap(ctx context.Context, network, addr string) (net.Conn, error) {
	// ：若本次拨号目标是「二级代理本身」，使用短超时（默认 2s）且不做 mapTarget 改写，
	// 失败时标记 attempt.dialFailed 以便 roundTrip 精准触发回退直连（不误判目标站故障）。
	att := upstreamAttemptFrom(ctx)
	dialingUpstream := false
	if att != nil {
		_, pAddr, _, _, _ := att.snapshot()
		if pAddr != "" && strings.EqualFold(addr, pAddr) {
			dialingUpstream = true
		}
	}
	timeout := 15 * time.Second
	if dialingUpstream {
		timeout = s.upstreamDialTimeout()
	}
	d := &net.Dialer{Timeout: timeout, KeepAlive: 10 * time.Second, Control: s.outboundDialControl(), Resolver: s.outboundResolver()}
	// 域名匹配要用**原始目标域名**（映射只改「拨到哪」，不该改「限谁的速」）。
	origHost := addr
	if h, _, err := net.SplitHostPort(addr); err == nil && h != "" {
		origHost = h
	}
	if !dialingUpstream {
		if t, _ := ctx.Value(mapTargetCtxKey{}).(string); t != "" {
			addr = t
		}
	}
	c, err := d.DialContext(ctx, network, addr)
	if err != nil {
		if dialingUpstream && att != nil {
			att.markDialFailed(err)
			return nil, &upstreamDialError{err: err}
		}
		return nil, err
	}
	// 需求5：网速限制（未启用 / 不匹配 → 原样返回）。
	// ：AI 独立限速按设备分流 —— 同一时刻与用户正在用的限速**并存**，
	// 只对绑定的 AI 来源请求生效（用户定板）。
	f, _ := ctx.Value(dialFlowKey{}).(*Flow)
	if f != nil && aiOriginOK(f) {
		if ai := s.aiThrottleFor(f, origHost); ai != nil {
			return s.wrapThrottleProfile(c, origHost, ai), nil
		}
	}
	// 设备范围在命中判定里一起过滤（规则可限定「只对某几台设备生效」）。
	return s.wrapThrottleForFlow(c, origHost, f), nil
}

// withMapTarget 把映射目标塞进请求 context。
func withMapTarget(ctx context.Context, target string) context.Context {
	return context.WithValue(ctx, mapTargetCtxKey{}, target)
}

// mapDialTarget 由命中的规则算出真正要拨的地址（目标只给主机名时按原 scheme 补端口）。
func mapDialTarget(rule MapLocalRule, scheme string) string {
	tgt := rule.Target
	if tgt == "" {
		return ""
	}
	if h, p, err := net.SplitHostPort(tgt); err == nil && h != "" && p != "" {
		return tgt
	}
	port := "80"
	if scheme == "https" {
		port = "443"
	}
	return net.JoinHostPort(tgt, port)
}

// closeIdleUpstreams 关掉上游各 transport 的空闲连接（策略/网络变更后必须做）。
func (s *Server) closeIdleUpstreams() {
	if s.transport != nil {
		s.transport.CloseIdleConnections()
	}
	if s.transportH2 != nil {
		s.transportH2.CloseIdleConnections()
	}
	if s.transportH2C != nil {
		s.transportH2C.CloseIdleConnections()
	}
	// 「指定设备」限速用的专用 transport 也一起失效（设备白名单可能已改）。
	s.closeThrottleIsolatedTransports()
}

// ---------------------------------------------------------------------------
// 本地文件映射的响应构造
// ---------------------------------------------------------------------------

// serveMapLocal 直接把本地文件内容作为响应写回（支持 HTTP/1.1 与 MITM 两条明文路径）。
//
// ⚠ 必须显式给出 framing（Content-Length）—— 见传输层约定：任何「自己手写响应」的路径
// 都要自己定长度，否则客户端只能读到连接关闭为止。
func (s *Server) serveMapLocal(rule MapLocalRule, method string) (status int, headers map[string]string, body []byte, err error) {
	content, mime, rerr := ReadMapFile(rule)
	if rerr != nil {
		return http.StatusNotFound, nil, []byte(rerr.Error()), rerr
	}
	h := map[string]string{
		"Content-Type":   mime,
		"Content-Length": fmt.Sprint(len(content)),
		// 便于用户确认「这条是我自己映射的」，而不是真从服务器来的
		"X-Qing-Map-Local": rule.Target,
	}
	// HEAD 不回正文（但长度照给）
	if strings.EqualFold(method, http.MethodHead) {
		return http.StatusOK, h, nil, nil
	}
	return http.StatusOK, h, content, nil
}

// respondMapLocal 把本地文件作为响应写回（http.ResponseWriter 路径：明文 HTTP / h2）。
func (s *Server) respondMapLocal(f *Flow, w http.ResponseWriter, rule MapLocalRule, method string, start time.Time) {
	code, hdrs, body, rerr := s.serveMapLocal(rule, method)
	for k, v := range hdrs {
		w.Header().Set(k, v)
	}
	if rerr != nil {
		f.Error = rerr.Error()
	}
	f.StatusCode = code
	f.StatusText = http.StatusText(code)
	f.RespHeaders = headersToSlice(w.Header())
	f.RespContentType = hdrs["Content-Type"]
	f.RespBody = string(body)
	f.RespSize = len(body)
	f.RespBodySize = len(body)
	f.RespBodyKept = int64(len(body))
	f.RespTruncated = false
	f.Pending = false
	f.markInterceptor("mapLocal", "", rule.Pattern, HitDirResponse)
	f.RespEndMs = time.Now().UnixMilli()
	f.DurationMs = time.Since(start).Milliseconds()
	w.WriteHeader(code)
	if len(body) > 0 {
		_, _ = w.Write(body)
	}
	s.publish(f)
}

// respondMapLocalConn 把本地文件作为响应写回（已 Hijack 的 net.Conn 路径：隧道内明文 / MITM）。
//
// ⚠ 这里手写响应行与响应头，所以必须自己给全 framing（Content-Length 由 serveMapLocal 提供）。
// 头顺序固定，便于测试断言。
func (s *Server) respondMapLocalConn(f *Flow, conn net.Conn, rule MapLocalRule, method string, start time.Time) {
	code, hdrs, body, rerr := s.serveMapLocal(rule, method)
	var sb strings.Builder
	fmt.Fprintf(&sb, "HTTP/1.1 %d %s\r\n", code, http.StatusText(code))
	for _, k := range []string{"Content-Type", "Content-Length", "X-Qing-Map-Local"} {
		if v, ok := hdrs[k]; ok {
			sb.WriteString(k + ": " + v + "\r\n")
		}
	}
	sb.WriteString("\r\n")

	if rerr != nil {
		f.Error = rerr.Error()
	}
	f.StatusCode = code
	f.StatusText = http.StatusText(code)
	hs := make(http.Header, len(hdrs))
	for k, v := range hdrs {
		hs.Set(k, v)
	}
	f.RespHeaders = headersToSlice(hs)
	f.RespContentType = hdrs["Content-Type"]
	f.RespBody = string(body)
	f.RespSize = len(body)
	f.RespBodySize = len(body)
	f.RespBodyKept = int64(len(body))
	f.RespTruncated = false
	f.Pending = false
	f.markInterceptor("mapLocal", "", rule.Pattern, HitDirResponse)
	f.RespEndMs = time.Now().UnixMilli()
	f.DurationMs = time.Since(start).Milliseconds()

	_, _ = conn.Write([]byte(sb.String()))
	if len(body) > 0 {
		_, _ = conn.Write(body)
	}
	s.publish(f)
}
