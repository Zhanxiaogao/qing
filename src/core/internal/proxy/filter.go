package proxy

//
// 背景：在此之前，断点与重写规则只能表达「方法 + 单个 URL 模式」（见 proxy.go 的
// patternMatches）。像「只拦 POST 到 /api/ 且带 Authorization 头」「只改 JSON 响应」
// 这类条件**根本表达不出来**，用户只能把 URL 写得很宽，命中了再人工筛。
//
//
// ~m GET 方法（逗号列表，大小写不敏感；`~m GET, POST` 也接受）
// ~u /api/users URL 子串匹配
// ~u "*/api/v?/*" URL 通配匹配（**带引号**且含 * / ? 才启用通配）
// ~u re:/api/v\d+/users URL 正则匹配（re: 前缀）
// ~d api.example.com Host 匹配（同上三种写法）
// ~h Authorization 该阶段的头存在
// ~h Authorization:Bearer 头值包含 Bearer
// ~h req:X-Qing-App 强制看请求头（resp: 同理看响应头）
// ~c application/json Content-Type 匹配
// ~s 200 状态码（仅响应阶段有意义；支持 200 / 2xx / 200-299 / 逗号列表）
//
// ⚠ `~u` 是对**完整 URL** 求值的（含 `https://host` 前缀），所以正则里的 `^`
// 锚定的是 URL 开头而不是路径开头：想匹配路径请写 `re:/api/`，不要写 `re:^/api/`。
// 只有 `~d` 是对纯主机名求值。
//
// 组合：`&&`（且）、`||`（或）、`!`（非）、`( )`（括号）。
// 优先级：`!` > `&&` > `||`，与常见语言一致。
//
// 例：
//
// ~m POST && (~u /api/ || ~u /gateway/) && ~h Authorization:Bearer && !~u /health
//
// ============================================================================
// ★ 三条设计约束（改这个文件之前先读，否则很容易做出危险的实现）
// ============================================================================
//
// 1. 【只读请求行 / 头 / 状态行 / 响应头，**刻意不提供读正文的谓词**】
// 原因不是"懒得做"，而是正文谓词会把「要不要整读正文」的判定一起拖进来：
// 现在的门控是在读正文**之前**、按规则是否命中来决定要不要整读的
// （proxy.go 的 wantRespBody / needRespBody）。
// 一旦规则自身依赖正文，就必须"先整读再判定"，等于把流式转发全部推翻 ——
// 大文件上传/下载的转发行为会整体改变。真要做，属于另一个量级的改动。
//
// 2. 【解析失败一律「不命中」（fail closed），绝不「命中一切」】
// 断点规则若因表达式写错而命中所有请求，会把全部请求挂起 60 秒 —— 灾难性故障；
// 拦截名单若命中一切，等于断网。所以宁可"规则不生效"，也不能误伤。
// 另外管理接口会在保存前调用 ValidateFlowFilter 直接拒绝非法表达式（见 uisrv）。
//
// 3. 【空表达式 != 无条件命中】
// 表达式为空串时，调用方**必须**回退到旧字段（Method + URLPattern + MatchType）。
// 这里用「nil 指针」表达"没有过滤器"，而不是用"空表达式匹配一切"，
// 就是为了让回退这件事在类型上无法被忽略。

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// ============================================================================
// 匹配器：一个模式参数的三种语义
// ============================================================================

type strMatcherKind int

const (
	matchSubstr   strMatcherKind = iota // 子串（默认）
	matchWildcard                       // 通配（* / ?）
	matchRegex                          // 正则（re: 前缀）
)

// strMatcher 是 `~u` / `~d` / `~c` / `~h` 的值匹配器。
//
// 为什么不用统一的正则：规则数量可能不少，而绝大多数写法（子串、通配）用正则表达
// 既要编译又要跑引擎，还容易被用户误写出的 `.`/`+` 变成意外宽泛的匹配。
// 只有显式写 `re:` 时才走正则，其余走更便宜也更可预测的路径。
type strMatcher struct {
	kind strMatcherKind
	sub  string         // matchSubstr
	pat  string         // matchWildcard
	re   *regexp.Regexp // matchRegex
	ci   bool           // 是否大小写不敏感
}

// parseStrMatcher 解析一个模式参数。
//
// - 以 `re:` 开头 → 正则
// - quoted 为真且含 * 或 ? → 通配
// - 其余 → 子串
//
// quoted 只在"整体被引号包裹"时为真。这样做的取舍是：用户想匹配字面量 `*`
// 就必须写 `re:\*`，换取的是"写 URL 时不必到处提防 `?` 被当通配"（URL 里 `?`
// 极常见，若默认通配，`~u /api?x=1` 会变成一条意外的通配规则）。
func parseStrMatcher(arg string, quoted, ci bool) (strMatcher, error) {
	m := strMatcher{ci: ci}
	if strings.HasPrefix(arg, "re:") {
		expr := arg[len("re:"):]
		if expr == "" {
			return m, fmt.Errorf("re: 后面没有正则内容")
		}
		if ci {
			expr = "(?i)" + expr
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return m, fmt.Errorf("正则不合法：%v", err)
		}
		m.kind, m.re = matchRegex, re
		return m, nil
	}
	if quoted && strings.ContainsAny(arg, "*?") {
		m.kind, m.pat = matchWildcard, arg
		return m, nil
	}
	m.kind, m.sub = matchSubstr, arg
	return m, nil
}

func (m strMatcher) match(s string) bool {
	switch m.kind {
	case matchRegex:
		return m.re.MatchString(s)
	case matchWildcard:
		pat := m.pat
		if m.ci {
			// 注意：wildcardMatch 是**逐字节**匹配，这里的 ToLower 只对 ASCII 有意义。
			// URL / Host / Content-Type 都是 ASCII 为主（非 ASCII 会先被百分号编码或
			// 由 HTTP 规范约束为 token），因此这个近似是安全的。
			s, pat = strings.ToLower(s), strings.ToLower(pat)
		}
		return wildcardMatch(pat, s)
	default:
		if m.ci {
			return strings.Contains(strings.ToLower(s), strings.ToLower(m.sub))
		}
		return strings.Contains(s, m.sub)
	}
}

// ============================================================================
// 记号化
// ============================================================================

type filterTokKind int

const (
	tokAnd filterTokKind = iota
	tokOr
	tokNot
	tokLParen
	tokRParen
	tokPredicate
)

type filterToken struct {
	kind   filterTokKind
	letter byte   // tokPredicate：~m 的 'm'
	arg    string // tokPredicate：参数（已去引号）
	quoted bool   // tokPredicate：参数是否被引号包裹
	pos    int    // 出错定位（字节下标）
}

func isFilterSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func isFilterLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isFilterBareWordStart 判断该字符能否作为「裸参数」的开头。
//
// 排除 `~`（新谓词）、`!` `(` `)` `&` `|`（运算符）与空白，
// 让逗号续行不会把 `~m GET, && ~u /x/` 吞成 `GET,&&`。
func isFilterBareWordStart(c byte) bool {
	if isFilterSpace(c) {
		return false
	}
	switch c {
	case '~', '!', '(', ')', '&', '|':
		return false
	}
	return true
}

// tokenizeFilter 把表达式切成记号。
//
// 运算符识别规则（写文档与提示语时必须与这里保持一致）：
// - `(` `)` `!` 只在**记号起始位置**才被当运算符；
// - `&&` / `||` 出现在任意位置都算运算符；
// - 谓词参数（裸写、无引号）在遇到空白、括号、`&&`、`||` 时结束。
//
// 因此：参数里若含这些字符，必须用引号包起来。这一条会写进界面提示。
func tokenizeFilter(src string) ([]filterToken, error) {
	var out []filterToken
	n := len(src)
	for i := 0; i < n; {
		c := src[i]
		if isFilterSpace(c) {
			i++
			continue
		}
		switch c {
		case '(':
			out = append(out, filterToken{kind: tokLParen, pos: i})
			i++
			continue
		case ')':
			out = append(out, filterToken{kind: tokRParen, pos: i})
			i++
			continue
		case '!':
			out = append(out, filterToken{kind: tokNot, pos: i})
			i++
			continue
		case '&', '|':
			if i+1 < n && src[i+1] == c {
				k := tokAnd
				if c == '|' {
					k = tokOr
				}
				out = append(out, filterToken{kind: k, pos: i})
				i += 2
				continue
			}
			op := "&&"
			if c == '|' {
				op = "||"
			}
			return nil, fmt.Errorf("位置 %d：单个 %q 不是运算符，写成 %s", i, string(c), op)
		case '~':
			if i+1 >= n || !isFilterLetter(src[i+1]) {
				return nil, fmt.Errorf("位置 %d：~ 后面要跟一个字母（~m 方法 / ~u URL / ~d 主机 / ~h 头 / ~c 内容类型 / ~s 状态码）", i)
			}
			letter := src[i+1]
			start := i
			i += 2
			for i < n && isFilterSpace(src[i]) {
				i++
			}
			if i >= n {
				return nil, fmt.Errorf("位置 %d：~%c 缺少参数", start, letter)
			}
			if q := src[i]; q == '"' || q == '\'' {
				j := i + 1
				var sb strings.Builder
				closed := false
				for j < n {
					if src[j] == '\\' && j+1 < n && (src[j+1] == q || src[j+1] == '\\') {
						sb.WriteByte(src[j+1])
						j += 2
						continue
					}
					if src[j] == q {
						closed = true
						j++
						break
					}
					sb.WriteByte(src[j])
					j++
				}
				if !closed {
					return nil, fmt.Errorf("位置 %d：%c 引号没有闭合", i, q)
				}
				if sb.Len() == 0 {
					return nil, fmt.Errorf("位置 %d：~%c 的参数是空引号", start, letter)
				}
				out = append(out, filterToken{kind: tokPredicate, letter: letter, arg: sb.String(), quoted: true, pos: start})
				i = j
				continue
			}
			j := i
			for j < n {
				ch := src[j]
				if isFilterSpace(ch) || ch == '(' || ch == ')' {
					break
				}
				if (ch == '&' || ch == '|') && j+1 < n && src[j+1] == ch {
					break
				}
				j++
			}
			if j == i {
				return nil, fmt.Errorf("位置 %d：~%c 的参数为空", start, letter)
			}
			// 逗号续行 —— 「参数在空白处结束」这条规则的**唯一例外**。
			//
			// 为什么需要：`~m GET, POST`、`~s 200, 201` 这种列表写法非常自然，
			// 但按基本规则，裸参数会在空格处断掉，于是 `POST` 变成"无法识别的字符"。
			// 允许续行的判定故意收得很窄：**参数必须以逗号结尾**，且下一段必须是
			// 普通词（不是 ~ 新谓词、不是 && / || / ! / 括号）。
			// 这样 `~m GET, && ~u /x/` 不会被误吞成 `GET,&&`。
			arg := src[i:j]
			for strings.HasSuffix(arg, ",") {
				k := j
				for k < n && isFilterSpace(src[k]) {
					k++
				}
				if k >= n || !isFilterBareWordStart(src[k]) {
					break
				}
				w := k
				for w < n {
					ch := src[w]
					if isFilterSpace(ch) || ch == '(' || ch == ')' {
						break
					}
					if (ch == '&' || ch == '|') && w+1 < n && src[w+1] == ch {
						break
					}
					w++
				}
				arg += src[k:w]
				j = w
			}
			out = append(out, filterToken{kind: tokPredicate, letter: letter, arg: arg, pos: start})
			i = j
			continue
		}
		return nil, fmt.Errorf("位置 %d：无法识别的字符 %q（谓词要以 ~ 开头；参数含空格或 && || ( ) ! 时要用引号包起来）", i, string(c))
	}
	return out, nil
}

// ============================================================================
// 语法树
// ============================================================================

type filterNode interface {
	match(c *filterCtx) bool
}

// filterCtx 是求值上下文：一条流 + 当前阶段。
// 阶段是必需的，因为 `~h` / `~c` / `~s` 的含义与阶段绑定（见各自注释）。
type filterCtx struct {
	f     *Flow
	phase string
}

// headersFor 取指定范围的头。scope 为空时按阶段取「本阶段的头」。
func (c *filterCtx) headersFor(scope string) [][2]string {
	switch scope {
	case "req":
		return c.f.ReqHeaders
	case "resp":
		return c.f.RespHeaders
	}
	if c.phase == phaseResponse {
		return c.f.RespHeaders
	}
	return c.f.ReqHeaders
}

type filterAnd struct{ items []filterNode }

func (n filterAnd) match(c *filterCtx) bool {
	for _, it := range n.items {
		if !it.match(c) {
			return false
		}
	}
	return true
}

type filterOr struct{ items []filterNode }

func (n filterOr) match(c *filterCtx) bool {
	for _, it := range n.items {
		if it.match(c) {
			return true
		}
	}
	return false
}

type filterNot struct{ x filterNode }

func (n filterNot) match(c *filterCtx) bool { return !n.x.match(c) }

// filterMethod 匹配请求方法（逗号列表，大小写不敏感）。
type filterMethod struct{ methods []string }

func (n filterMethod) match(c *filterCtx) bool {
	for _, m := range n.methods {
		if strings.EqualFold(m, c.f.Method) {
			return true
		}
	}
	return false
}

// filterURL 匹配完整 URL（含 scheme / host / path / query）。
type filterURL struct{ m strMatcher }

func (n filterURL) match(c *filterCtx) bool { return n.m.match(c.f.URL) }

// filterHost 匹配 Host（不含端口与否都能命中，因为用的是子串/通配语义）。
type filterHost struct{ m strMatcher }

func (n filterHost) match(c *filterCtx) bool { return n.m.match(c.f.Host) }

// filterHeader 匹配某个头：存在性 或 「值包含」。
//
// scope 语义：""按阶段取本阶段的头；"req" 强制请求头；"resp" 强制响应头。
// 为什么要能跨阶段：响应规则常常需要按**请求头**判断（例如"只改带
// Authorization 的请求所对应的响应"），而响应阶段默认看到的只有响应头。
type filterHeader struct {
	scope  string
	name   string
	hasVal bool
	val    strMatcher
}

func (n filterHeader) match(c *filterCtx) bool {
	for _, kv := range c.headersFor(n.scope) {
		if !strings.EqualFold(kv[0], n.name) {
			continue
		}
		if !n.hasVal {
			return true
		}
		if n.val.match(kv[1]) {
			return true
		}
	}
	return false
}

type filterContentType struct{ m strMatcher }

// filterContentType 匹配 Content-Type。
//
// 阶段语义：请求阶段看请求的 Content-Type；响应阶段**优先**看响应的，
// 响应没有时才回退看请求的（很多响应不带 Content-Type，此时按请求判断更符合直觉）。
func (n filterContentType) match(c *filterCtx) bool {
	ct := ""
	if c.phase == phaseResponse {
		ct = headerValue(c.f.RespHeaders, "Content-Type")
	}
	if ct == "" {
		ct = headerValue(c.f.ReqHeaders, "Content-Type")
	}
	return n.m.match(ct)
}

// filterStatus 匹配响应状态码。请求阶段一律不命中（此时状态码还不存在）。
type filterStatus struct{ specs []statusSpec }

type statusSpec struct{ lo, hi int }

func (n filterStatus) match(c *filterCtx) bool {
	if c.phase != phaseResponse {
		return false
	}
	code := c.f.StatusCode
	for _, sp := range n.specs {
		if code >= sp.lo && code <= sp.hi {
			return true
		}
	}
	return false
}

// ============================================================================
// 解析
// ============================================================================

type filterParser struct {
	toks []filterToken
	i    int
}

func (p *filterParser) peek() (filterToken, bool) {
	if p.i >= len(p.toks) {
		return filterToken{}, false
	}
	return p.toks[p.i], true
}

func (p *filterParser) take() (filterToken, bool) {
	t, ok := p.peek()
	if ok {
		p.i++
	}
	return t, ok
}

// parseOr 处理最低优先级：`a || b || c`
func (p *filterParser) parseOr() (filterNode, error) {
	first, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	if t, ok := p.peek(); !ok || t.kind != tokOr {
		return first, nil
	}
	items := []filterNode{first}
	for {
		if t, ok := p.peek(); !ok || t.kind != tokOr {
			break
		}
		p.take()
		next, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		items = append(items, next)
	}
	return filterOr{items: items}, nil
}

// parseAnd 处理 `a && b && c`
func (p *filterParser) parseAnd() (filterNode, error) {
	first, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	if t, ok := p.peek(); !ok || t.kind != tokAnd {
		return first, nil
	}
	items := []filterNode{first}
	for {
		if t, ok := p.peek(); !ok || t.kind != tokAnd {
			break
		}
		p.take()
		next, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		items = append(items, next)
	}
	return filterAnd{items: items}, nil
}

// parseUnary 处理 `!x`（可叠加）
func (p *filterParser) parseUnary() (filterNode, error) {
	if t, ok := p.peek(); ok && t.kind == tokNot {
		p.take()
		inner, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		return filterNot{x: inner}, nil
	}
	return p.parsePrimary()
}

func (p *filterParser) parsePrimary() (filterNode, error) {
	t, ok := p.take()
	if !ok {
		// 走到这里说明记号已经用完，没有位置可报（缺的是"下一个条件"本身）。
		// 实践中最常见的成因是多写了一个尾部运算符（`~m GET &&`），所以直接把它写进提示 ——
		// 实测错误信息里带"可能是某某写法"，用户自己就能改对，不用去翻文档。
		return nil, fmt.Errorf("表达式不完整：缺少条件（是否多写了一个 && 或 || ？）")
	}
	switch t.kind {
	case tokLParen:
		inner, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		closing, ok := p.take()
		if !ok || closing.kind != tokRParen {
			return nil, fmt.Errorf("位置 %d：括号没有闭合", t.pos)
		}
		return inner, nil
	case tokRParen:
		return nil, fmt.Errorf("位置 %d：多余的右括号", t.pos)
	case tokAnd, tokOr:
		return nil, fmt.Errorf("位置 %d：运算符前面缺少条件", t.pos)
	case tokPredicate:
		n, err := buildPredicate(t)
		if err != nil {
			// 统一在这里补位置前缀：谓词内部各分支的报错信息不需要各自关心定位，
			// 但用户看到「正则不合法」却不知道写在哪一段，就很难自查。
			return nil, fmt.Errorf("位置 %d：%v", t.pos, err)
		}
		return n, nil
	}
	return nil, fmt.Errorf("位置 %d：无法解析的记号", t.pos)
}

func buildPredicate(t filterToken) (filterNode, error) {
	letter := t.letter
	if letter >= 'A' && letter <= 'Z' {
		letter += 'a' - 'A' // 允许 ~M / ~U 这种大写写法
	}
	arg := t.arg
	switch letter {
	case 'm':
		var methods []string
		for _, part := range strings.Split(arg, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			methods = append(methods, part)
		}
		if len(methods) == 0 {
			return nil, fmt.Errorf("~m 的方法列表是空的")
		}
		return filterMethod{methods: methods}, nil

	case 'u':
		m, err := parseStrMatcher(arg, t.quoted, true)
		if err != nil {
			return nil, fmt.Errorf("~u %s：%v", arg, err)
		}
		return filterURL{m: m}, nil

	case 'd':
		m, err := parseStrMatcher(arg, t.quoted, true)
		if err != nil {
			return nil, fmt.Errorf("~d %s：%v", arg, err)
		}
		return filterHost{m: m}, nil

	case 'c':
		m, err := parseStrMatcher(arg, t.quoted, true)
		if err != nil {
			return nil, fmt.Errorf("~c %s：%v", arg, err)
		}
		return filterContentType{m: m}, nil

	case 'h':
		scope := ""
		rest := arg
		lower := strings.ToLower(arg)
		switch {
		case strings.HasPrefix(lower, "req:"):
			scope, rest = "req", arg[len("req:"):]
		case strings.HasPrefix(lower, "resp:"):
			scope, rest = "resp", arg[len("resp:"):]
		}
		if strings.TrimSpace(rest) == "" {
			return nil, fmt.Errorf("~h 没有指定头名（写成 ~h X-Auth 或 ~h X-Auth:值）")
		}
		name := rest
		hasVal := false
		var vm strMatcher
		if k := strings.IndexByte(rest, ':'); k >= 0 {
			name = strings.TrimSpace(rest[:k])
			val := rest[k+1:]
			if name == "" {
				return nil, fmt.Errorf("~h 的头名为空")
			}
			hasVal = true
			m, err := parseStrMatcher(val, t.quoted, false)
			if err != nil {
				return nil, fmt.Errorf("~h %s：%v", arg, err)
			}
			vm = m
		}
		return filterHeader{scope: scope, name: name, hasVal: hasVal, val: vm}, nil

	case 's':
		specs, err := parseStatusSpecs(arg)
		if err != nil {
			return nil, err
		}
		return filterStatus{specs: specs}, nil

	default:
		// 这里**不要**自带"位置 %d："前缀 —— parsePrimary 是唯一的调用方，
		// 它已经统一补了位置。两边都加会输出「位置 0：位置 0：不支持 ~x」这种复读机
		// （实测被界面自验抓出来的）。
		return nil, fmt.Errorf("不支持 ~%c（可用 ~m ~u ~d ~h ~c ~s）", t.letter)
	}
}

// parseStatusSpecs 解析状态码参数：`200` / `2xx` / `200-299` / `200,204`。
func parseStatusSpecs(arg string) ([]statusSpec, error) {
	var out []statusSpec
	for _, part := range strings.Split(arg, ",") {
		p := strings.TrimSpace(part)
		if p == "" {
			continue
		}
		low := strings.ToLower(p)
		// 通配档：2xx
		if len(low) == 3 && low[0] >= '1' && low[0] <= '5' && low[1] == 'x' && low[2] == 'x' {
			d := int(low[0]-'0') * 100
			out = append(out, statusSpec{d, d + 99})
			continue
		}
		// 区间：200-299
		if k := strings.IndexByte(p, '-'); k > 0 {
			a, err1 := strconv.Atoi(strings.TrimSpace(p[:k]))
			b, err2 := strconv.Atoi(strings.TrimSpace(p[k+1:]))
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("~s %q：区间要写成 200-299", p)
			}
			if a > b {
				return nil, fmt.Errorf("~s %q：区间起点大于终点", p)
			}
			if a < 100 || b > 599 {
				return nil, fmt.Errorf("~s %q：超出 100~599", p)
			}
			out = append(out, statusSpec{a, b})
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 100 || n > 599 {
			return nil, fmt.Errorf("~s %q：状态码要写成 200 / 2xx / 200-299（100~599）", p)
		}
		out = append(out, statusSpec{n, n})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("~s 的状态码列表是空的")
	}
	return out, nil
}

// ============================================================================
// 对外接口
// ============================================================================

// FlowFilter 是一条已编译的过滤表达式。
//
// 取这个名字（而不是 Filter）是为了让调用点一眼看出它作用于「一条流」，
// 也避免与将来可能出现的其它 Filter 概念撞名。
type FlowFilter struct {
	src  string
	root filterNode
}

// String 返回原始表达式文本（供日志与界面回显）。
func (fl *FlowFilter) String() string {
	if fl == nil {
		return ""
	}
	return fl.src
}

// Match 判断该表达式是否命中给定的流与阶段。
//
// 注意：fl 为 nil 或表达式为空时返回 false。调用方**不要**据此认为"不命中就是没配过滤"，
// 而应当先判空再回退到旧字段 —— 见 matchFlowFilterOrPattern。
func (fl *FlowFilter) Match(f *Flow, phase string) bool {
	if fl == nil || fl.root == nil || f == nil {
		return false
	}
	return fl.root.match(&filterCtx{f: f, phase: phase})
}

// ParseFlowFilter 解析表达式；空串返回 (nil, nil)。
//
// 之所以"空串返回 nil 而不是空节点"：让"没有过滤器"在类型上就是 nil，
// 调用方漏判会直接 panic（开发期立刻发现），而不是静默地"匹配一切"（线上事故）。
func ParseFlowFilter(src string) (*FlowFilter, error) {
	if strings.TrimSpace(src) == "" {
		return nil, nil
	}
	toks, err := tokenizeFilter(src)
	if err != nil {
		return nil, err
	}
	if len(toks) == 0 {
		return nil, nil
	}
	p := &filterParser{toks: toks}
	root, err := p.parseOr()
	if err != nil {
		return nil, err
	}
	if p.i < len(p.toks) {
		return nil, fmt.Errorf("位置 %d：表达式后面有多余的内容（是否漏了 && 或 ||？）", p.toks[p.i].pos)
	}
	return &FlowFilter{src: src, root: root}, nil
}

// 编译缓存 —— 规则在每条流上都要判定，逐次解析会白白浪费。
//
// 为什么要缓存"失败"的结果：表达式不变时错误也不变，反复解析同一个错表达式
// 只在刷日志，没有价值。
var (
	flowFilterCacheMu sync.RWMutex
	flowFilterCache   = map[string]flowFilterCacheEntry{}
)

type flowFilterCacheEntry struct {
	fl  *FlowFilter
	err error
}

// flowFilterCacheLimit 是缓存条目上限。规则总量本就有限（几十条量级），
// 走满说明调用方在拼表达式（每个请求一个新串），此时整体清空比精细淘汰更划算。
const flowFilterCacheLimit = 512

// CompileFlowFilter 解析并缓存表达式；空串返回 (nil, nil)。
func CompileFlowFilter(src string) (*FlowFilter, error) {
	if strings.TrimSpace(src) == "" {
		return nil, nil
	}
	flowFilterCacheMu.RLock()
	e, ok := flowFilterCache[src]
	flowFilterCacheMu.RUnlock()
	if ok {
		return e.fl, e.err
	}
	fl, err := ParseFlowFilter(src)
	flowFilterCacheMu.Lock()
	if len(flowFilterCache) >= flowFilterCacheLimit {
		flowFilterCache = map[string]flowFilterCacheEntry{}
	}
	flowFilterCache[src] = flowFilterCacheEntry{fl: fl, err: err}
	flowFilterCacheMu.Unlock()
	return fl, err
}

// ValidateFlowFilter 只做校验，返回用户可读的错误。
// 供管理接口在**保存前**拒绝非法表达式 —— 别让用户存进去才发现规则永不生效。
func ValidateFlowFilter(src string) error {
	_, err := CompileFlowFilter(src)
	return err
}

// matchFlowFilterOrPattern 是断点与重写规则共用的命中判定入口。
//
// 有过滤表达式就用它；否则回退到旧字段（Method + URLPattern + MatchType），
// 保证历史配置行为**逐字节不变**。这个回退是刻意的兼容设计，不要删。
func matchFlowFilterOrPattern(filter, method, pattern, matchType string, wildcardEnabled *bool, f *Flow, phase string) bool {
	if strings.TrimSpace(filter) != "" {
		// 表达式非法 → 不命中（fail closed，理由见文件头约束 2）。
		// 正常路径下非法表达式在保存时就被挡掉了，这里只是最后一道保险。
		fl, err := CompileFlowFilter(filter)
		if err != nil || fl == nil {
			return false
		}
		return fl.Match(f, phase)
	}
	return patternMatches(method, pattern, matchType, wildcardEnabled, f)
}

// phaseOfRuleKind 把重写规则的 Kind 映射成阶段常量。
// 响应规则的谓词必须在响应阶段求值（否则 `~s` / 响应头条件永远不成立）。
func phaseOfRuleKind(kind string) string {
	if kind == "response" {
		return phaseResponse
	}
	return phaseRequest
}
