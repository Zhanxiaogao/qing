package proxy

// filter_test.go —— 过滤表达式回归
//
// 测试分四组：
// A. 语法与错误信息（解析器）
// B. 各谓词语义（~m ~u ~d ~h ~c ~s）
// C. 组合与优先级（! && || 括号）
// D. 接入点：Rule / Breakpoint 的「filter 优先、旧字段回退」行为
//
// 另有一条贯穿全局的不变量测试：**非法表达式一律不命中**（fail closed）。
// 这条不是"顺手加的"，而是本设计最关键的安全属性 —— 见 filter.go 文件头约束 2。

import (
	"strings"
	"testing"
)

// mkFlow 造一条用于匹配的流。
func mkFlow() *Flow {
	return &Flow{
		ID:          "f-1",
		Method:      "POST",
		Scheme:      "https",
		Host:        "api.example.com",
		Path:        "/api/v1/users",
		URL:         "https://api.example.com/api/v1/users?page=2",
		StatusCode:  201,
		StatusText:  "201 Created",
		ReqHeaders:  [][2]string{{"Authorization", "Bearer abc.def"}, {"Content-Type", "application/json; charset=utf-8"}, {"X-Trace", "t-1"}, {"X-Trace", "t-2"}},
		RespHeaders: [][2]string{{"Content-Type", "application/json"}, {"Server", "nginx"}},
	}
}

func mustFilter(t *testing.T, src string) *FlowFilter {
	t.Helper()
	fl, err := ParseFlowFilter(src)
	if err != nil {
		t.Fatalf("解析 %q 失败: %v", src, err)
	}
	if fl == nil {
		t.Fatalf("解析 %q 返回 nil（应为有效过滤器）", src)
	}
	return fl
}

func matchReq(t *testing.T, src string, f *Flow) bool {
	t.Helper()
	return mustFilter(t, src).Match(f, phaseRequest)
}

func matchResp(t *testing.T, src string, f *Flow) bool {
	t.Helper()
	return mustFilter(t, src).Match(f, phaseResponse)
}

// ============================================================================
// A. 语法与错误信息
// ============================================================================

func TestFilter_EmptyIsNil(t *testing.T) {
	for _, src := range []string{"", "   ", "\t\n "} {
		fl, err := ParseFlowFilter(src)
		if err != nil {
			t.Errorf("ParseFlowFilter(%q) 不该报错: %v", src, err)
		}
		if fl != nil {
			t.Errorf("ParseFlowFilter(%q) 应返回 nil（空表达式 = 没有过滤器，调用方须回退旧字段）", src)
		}
	}
}

func TestFilter_ParseErrors(t *testing.T) {
	cases := []struct {
		src     string
		wantSub string
	}{
		{`&`, "不是运算符"},
		{`|`, "不是运算符"},
		{`~`, "~ 后面要跟一个字母"},
		{`~1`, "~ 后面要跟一个字母"},
		{`~m`, "缺少参数"},
		{`~m `, "缺少参数"},
		{`~m GET &&`, "缺少条件"},
		{`&& ~m GET`, "运算符前面缺少条件"},
		{`~u /a/ && ~m`, "缺少参数"},
		{`(~m GET`, "括号没有闭合"},
		{`~m GET)`, "多余的内容"},
		{`(~m GET))`, "多余的内容"},
		{`)`, "多余的右括号"},
		{`!`, "缺少条件"},
		{`~x foo`, "不支持 ~x"},
		{`~u "abc`, "引号没有闭合"},
		{`~u ""`, "空引号"},
		{`~u re:`, "没有正则内容"},
		{`~u re:[`, "正则不合法"},
		{`~s abc`, "状态码"},
		{`~s 99`, "状态码"},
		{`~s 600`, "状态码"},
		{`~s 300-200`, "起点大于终点"},
		{`~s 100-700`, "超出 100~599"},
		{`~h ""`, "空引号"},
		{`~m GET ~u /a/`, "多余的内容"},
		{`hello`, "无法识别的字符"},
	}
	for _, c := range cases {
		_, err := ParseFlowFilter(c.src)
		if err == nil {
			t.Errorf("ParseFlowFilter(%q) 应当报错，但通过了", c.src)
			continue
		}
		if !strings.Contains(err.Error(), c.wantSub) {
			t.Errorf("ParseFlowFilter(%q) 错误信息 = %q，期望包含 %q", c.src, err.Error(), c.wantSub)
		}
	}
}

// 错误信息必须能定位 —— 用户面对的是"表达式写错了"，没有位置信息很难自查。
func TestFilter_ErrorMentionsPosition(t *testing.T) {
	_, err := ParseFlowFilter(`~m GET && ~u re:[`)
	if err == nil {
		t.Fatal("应当报错")
	}
	if !strings.Contains(err.Error(), "位置") {
		t.Errorf("错误信息应包含位置定位，实际: %v", err)
	}
}

// 刻意验证两种「容易被误当通配」的写法：裸写含 ? 与单个 &。
func TestFilter_BareArgKeepsWildcardChars(t *testing.T) {
	f := mkFlow()
	// 裸写（未加引号）的 ? 必须当字面量：URL 里 ? 极常见，若当通配就是事故。
	if !matchReq(t, `~u users?page`, f) {
		t.Error(`裸写 ~u users?page 应当按子串匹配，命中 URL 中的 "users?page"`)
	}
	// 单个 & 在参数里应保留（只有 && 才是运算符）
	f2 := mkFlow()
	f2.URL = "https://api.example.com/api?a=1&b=2"
	if !matchReq(t, `~u a=1&b=2`, f2) {
		t.Error("单个 & 应当作为参数的一部分，不该被当运算符")
	}
	// 参数里的 ! 同理（! 只在记号起始位置才是运算符）
	f3 := mkFlow()
	f3.URL = "https://api.example.com/api/a!b"
	if !matchReq(t, `~u api/a!b`, f3) {
		t.Error("参数中的 ! 应保留，不该被当非运算符")
	}
}

func TestFilter_QuotedArgWithSpacesAndOperators(t *testing.T) {
	f := mkFlow()
	f.URL = `https://api.example.com/search?q=a b&&c`
	if !matchReq(t, `~u "a b&&c"`, f) {
		t.Error(`引号内的空格与 && 应作为字面量`)
	}
	f.RespHeaders = [][2]string{{"Server", `my "quoted" srv`}}
	fl := mustFilter(t, `~h resp:Server:"quoted"`)
	if !fl.Match(f, phaseResponse) {
		t.Error(`引号内的值应可含双引号并正确匹配`)
	}
}

// ============================================================================
// B. 各谓词语义
// ============================================================================

func TestFilter_Method(t *testing.T) {
	f := mkFlow()
	if !matchReq(t, `~m POST`, f) {
		t.Error("~m POST 应命中 POST")
	}
	if !matchReq(t, `~m post`, f) {
		t.Error("方法匹配应大小写不敏感")
	}
	if !matchReq(t, `~m GET,POST`, f) {
		t.Error("逗号列表应命中其中之一")
	}
	if !matchReq(t, `~m GET, POST`, f) {
		t.Error("列表里的空格应被容忍")
	}
	if matchReq(t, `~m GET`, f) {
		t.Error("~m GET 不该命中 POST")
	}
}

func TestFilter_URL(t *testing.T) {
	f := mkFlow()
	if !matchReq(t, `~u /api/v1/`, f) {
		t.Error("子串匹配失败")
	}
	if !matchReq(t, `~u /API/V1/`, f) {
		t.Error("URL 匹配应大小写不敏感")
	}
	if !matchReq(t, `~u "*/api/*/users*"`, f) {
		t.Error("带引号的通配应命中")
	}
	if matchReq(t, `~u "*/other/*"`, f) {
		t.Error("不该命中不匹配的通配")
	}
	// 正则是针对**完整 URL** 求值的：`^` 锚定的是 URL 开头（https://…），不是路径开头。
	// 这条行为很容易被误写，所以正反两面都钉住。
	if !matchReq(t, `~u re:/api/v\d+/users`, f) {
		t.Error("正则应命中（re: 前缀，对完整 URL 求值）")
	}
	if !matchReq(t, `~u re:^https://api\.example\.com/api/`, f) {
		t.Error("正则的 ^ 应锚定完整 URL 的开头")
	}
	if matchReq(t, `~u re:^/api/`, f) {
		t.Error("^/api/ 不该命中：URL 以 https:// 开头，^ 不指向路径（常见误写，行为必须可预期）")
	}
	if matchReq(t, `~u re:^/nope`, f) {
		t.Error("正则不该命中")
	}
	if !matchReq(t, `~u re:/API/V1/`, f) {
		t.Error("re: 也应大小写不敏感（URL 场景）")
	}
}

func TestFilter_Host(t *testing.T) {
	f := mkFlow()
	if !matchReq(t, `~d api.example.com`, f) {
		t.Error("主机子串匹配失败")
	}
	if !matchReq(t, `~d "*.example.com"`, f) {
		t.Error("主机通配匹配失败")
	}
	if matchReq(t, `~d other.com`, f) {
		t.Error("不该命中其它主机")
	}
	// Host 不含端口时，写带端口的条件不应命中（子串语义的直接后果，文档需说明）
	if matchReq(t, `~d api.example.com:8443`, f) {
		t.Error("Host 无端口时，带端口的条件不该命中")
	}
}

func TestFilter_Header(t *testing.T) {
	f := mkFlow()

	if !matchReq(t, `~h Authorization`, f) {
		t.Error("头存在性判断失败")
	}
	if !matchReq(t, `~h authorization`, f) {
		t.Error("头名应大小写不敏感")
	}
	if matchReq(t, `~h X-Absent`, f) {
		t.Error("不存在的头不该命中")
	}
	if !matchReq(t, `~h Authorization:Bearer`, f) {
		t.Error("头值包含匹配失败")
	}
	if matchReq(t, `~h Authorization:Basic`, f) {
		t.Error("头值不含 Basic 时不该命中")
	}

	// 同名多头：任一个命中即可
	if !matchReq(t, `~h X-Trace:t-2`, f) {
		t.Error("同名多值头应逐个尝试，命中其一即可")
	}

	// 阶段默认：请求阶段看请求头；响应阶段看响应头
	if matchResp(t, `~h Authorization`, f) {
		t.Error("响应阶段默认看响应头，请求头里的 Authorization 不该命中")
	}
	if !matchResp(t, `~h Server:nginx`, f) {
		t.Error("响应阶段应能匹配响应头")
	}

	// 显式跨阶段
	if !matchResp(t, `~h req:Authorization:Bearer`, f) {
		t.Error("resp 阶段用 req: 前缀应能匹配请求头")
	}
	if !matchReq(t, `~h resp:Server:nginx`, f) {
		t.Error("req 阶段用 resp: 前缀应能匹配响应头")
	}

	// 头名里有连字符 / 值里带冒号
	f2 := mkFlow()
	f2.RespHeaders = [][2]string{{"Location", "https://x.example.com/next"}}
	if !matchResp(t, `~h resp:Location:https://x.example.com`, f2) {
		t.Error("值里含冒号时应只在第一个冒号处分割")
	}
}

func TestFilter_ContentType(t *testing.T) {
	f := mkFlow()
	// 请求阶段：看请求的 Content-Type
	if !matchReq(t, `~c application/json`, f) {
		t.Error("请求阶段应匹配请求 Content-Type")
	}
	// 响应阶段：优先响应的
	if !matchResp(t, `~c application/json`, f) {
		t.Error("响应阶段应匹配响应 Content-Type")
	}
	f2 := mkFlow()
	f2.RespHeaders = [][2]string{} // 响应无 CT → 回退请求
	if !matchResp(t, `~c application/json`, f2) {
		t.Error("响应无 Content-Type 时应回退到请求的")
	}
	f3 := mkFlow()
	f3.RespHeaders = [][2]string{{"Content-Type", "text/html"}}
	f3.ReqHeaders = [][2]string{{"Content-Type", "application/json"}}
	if matchResp(t, `~c application/json`, f3) {
		t.Error("响应有 Content-Type 时不该回退到请求的（响应优先）")
	}
	if !matchResp(t, `~c text/html`, f3) {
		t.Error("应匹配响应自身的 Content-Type")
	}
}

func TestFilter_Status(t *testing.T) {
	f := mkFlow() // StatusCode 201
	if !matchResp(t, `~s 201`, f) {
		t.Error("精确状态码匹配失败")
	}
	if !matchResp(t, `~s 2xx`, f) {
		t.Error("2xx 通配档匹配失败")
	}
	if !matchResp(t, `~s 200-299`, f) {
		t.Error("区间匹配失败")
	}
	if !matchResp(t, `~s 200,201,204`, f) {
		t.Error("逗号列表匹配失败")
	}
	// 逗号后续行：`~s 200, 201` 与 `~m GET, POST` 都依赖这条唯一的续行规则
	if !matchResp(t, `~s 200, 201, 204`, f) {
		t.Error("逗号后的空格应被容忍（逗号续行）")
	}
	if matchResp(t, `~s 404`, f) {
		t.Error("不该命中 404")
	}
	if matchResp(t, `~s 5xx`, f) {
		t.Error("不该命中 5xx")
	}
	// 请求阶段状态码还不存在 → 一律不命中
	if matchReq(t, `~s 201`, f) {
		t.Error("请求阶段 ~s 不该命中（此时状态码尚未产生）")
	}
}

// ============================================================================
// C. 组合与优先级
// ============================================================================

func TestFilter_Precedence(t *testing.T) {
	f := mkFlow() // POST /api/v1/users?page=2, 有 Authorization
	// ! 优先级高于 &&：`!~m GET && ~u /api/` = (!POST?) && (url)
	if !matchReq(t, `!~m GET && ~u /api/`, f) {
		t.Error("! 应高于 &&")
	}
	// && 高于 ||：这条断言必须选"两种结合方式结果相反"的表达式才有效。
	// `~m POST || ~m POST && ~u /nope/`
	// 正确（&& 先算）：POST || (POST && nope) = true || false = **true**
	// 错误（左结合）： (POST || POST) && nope = true && false = **false**
	if !matchReq(t, `~m POST || ~m POST && ~u /nope/`, f) {
		t.Error("&& 应高于 ||（若按左结合会得到 false）")
	}
	// 加括号后语义反转：=(POST || POST) && nope = false
	if matchReq(t, `(~m POST || ~m POST) && ~u /nope/`, f) {
		t.Error("括号应改变结合方式")
	}
	// 双重否定
	if !matchReq(t, `!!~m POST`, f) {
		t.Error("双重否定应还原")
	}
}

func TestFilter_RealisticCombination(t *testing.T) {
	f := mkFlow()
	expr := `~m POST && (~u /api/ || ~u /gateway/) && ~h Authorization:Bearer && !~u /health`
	if !matchReq(t, expr, f) {
		t.Errorf("真实组合表达式应命中: %s", expr)
	}
	// 逐个破坏其中一个条件，都应变为不命中
	broken := []string{
		`~m GET && (~u /api/ || ~u /gateway/) && ~h Authorization:Bearer && !~u /health`,
		`~m POST && (~u /nope/ || ~u /gateway/) && ~h Authorization:Bearer && !~u /health`,
		`~m POST && (~u /api/ || ~u /gateway/) && ~h Authorization:Basic && !~u /health`,
	}
	f2 := mkFlow()
	f2.URL = "https://api.example.com/api/v1/health"
	broken = append(broken, expr)
	for i, b := range broken {
		target := f
		if i == len(broken)-1 {
			target = f2 // 触发最后的 !~u /health
		}
		if matchReq(t, b, target) {
			t.Errorf("条件被破坏后不该命中: %s", b)
		}
	}
}

// ============================================================================
// D. fail closed：非法表达式一律不命中
// ============================================================================

func TestFilter_InvalidNeverMatches(t *testing.T) {
	invalid := []string{`~x foo`, `~u re:[`, `~m`, `&&`, `(~m GET`, `~s abc`}
	f := mkFlow()
	for _, src := range invalid {
		// 直接 Match 路径：走 matchFlowFilterOrPattern（与产品一致）
		if matchFlowFilterOrPattern(src, "", "", "", nil, f, phaseRequest) {
			t.Errorf("非法表达式 %q 不该命中任何流（fail closed）", src)
		}
		// 缓存路径同样不能命中
		fl, err := CompileFlowFilter(src)
		if err == nil {
			t.Errorf("CompileFlowFilter(%q) 应返回错误", src)
		}
		if fl != nil && fl.Match(f, phaseRequest) {
			t.Errorf("非法表达式 %q 编译出的过滤器不该命中", src)
		}
	}
}

// ============================================================================
// E. 接入点：filter 优先、旧字段回退
// ============================================================================

// 这是本轮的**兼容性守门测试**：老配置（只有 Method/URLPattern）必须逐字节不变地工作。
func TestRuleMatches_LegacyFallbackUnchanged(t *testing.T) {
	f := mkFlow()
	cases := []struct {
		name string
		r    *Rule
		want bool
		why  string
	}{
		{"方法命中", &Rule{Kind: "request", Method: "POST", URLPattern: "/api/"}, true, "方法+子串"},
		{"方法不命中", &Rule{Kind: "request", Method: "GET", URLPattern: "/api/"}, false, "方法不符"},
		{"URL 不命中", &Rule{Kind: "request", URLPattern: "/nope/"}, false, "子串不符"},
		{"空条件命中一切", &Rule{Kind: "request"}, true, "无条件是旧行为：匹配所有"},
		{"通配符", &Rule{Kind: "request", URLPattern: "*/api/*"}, true, "默认启用通配"},
		{"通配符被显式关闭", &Rule{Kind: "request", URLPattern: "*/api/*", WildcardEnabled: boolPtr(false)}, false, "关掉通配后按子串，含 * 故不命中"},
		{"host 类型", &Rule{Kind: "request", MatchType: "host", URLPattern: "api.example.com"}, true, "MatchType=host"},
		{"host 类型不命中", &Rule{Kind: "request", MatchType: "host", URLPattern: "other.com"}, false, "MatchType=host 不符"},
	}
	for _, c := range cases {
		if got := ruleMatches(c.r, f); got != c.want {
			t.Errorf("%s：ruleMatches = %v，want %v（%s）", c.name, got, c.want, c.why)
		}
	}
}

// Filter 非空时必须**完全接管**，旧字段被忽略 —— 否则用户会遇到
// 「我明明把 URL 清空了，规则还是不命中」这类无法解释的行为。
func TestRuleMatches_FilterOverridesLegacyFields(t *testing.T) {
	f := mkFlow()
	// 旧字段故意写成"不命中"的条件，filter 写成"命中"。若实现错误地要求两者都成立，就会 false。
	r := &Rule{
		Kind:       "request",
		Method:     "DELETE",
		URLPattern: "/definitely-not-matching/",
		Filter:     `~m POST && ~u /api/`,
	}
	if !ruleMatches(r, f) {
		t.Error("filter 非空时应完全接管匹配，忽略 Method/URLPattern")
	}
	// 反过来：filter 不命中时，即使旧字段"命中"也必须不命中
	r2 := &Rule{
		Kind:       "request",
		Method:     "POST",
		URLPattern: "/api/",
		Filter:     `~m GET`,
	}
	if ruleMatches(r2, f) {
		t.Error("filter 不命中时不该回退旧字段（否则会变成「两个条件任一满足」的意外语义）")
	}
}

// 响应规则的阶段必须按 Kind 推导，否则 ~s 在响应规则里永远不成立。
func TestRuleMatches_ResponseKindUsesResponsePhase(t *testing.T) {
	f := mkFlow() // StatusCode 201
	respRule := &Rule{Kind: "response", Filter: `~s 2xx`}
	if !ruleMatches(respRule, f) {
		t.Error("响应规则里的 ~s 应按响应阶段求值")
	}
	reqRule := &Rule{Kind: "request", Filter: `~s 2xx`}
	if ruleMatches(reqRule, f) {
		t.Error("请求规则里的 ~s 不该命中（请求阶段无状态码）")
	}
}

// 断点必须与重写规则走同一套判定，否则会出现"同一条条件在重写里命中、在断点里不命中"。
//
// ⚠ 这个测试走的是**真实调用点** s.matchBreakpoint，而不是直接调辅助函数。
// 第一版我曾直接断言 matchFlowFilterOrPattern 的返回值 —— A/B 反证时发现，
// 把 matchBreakpoint 还原成旧实现后那种断言**依然 PASS**，等于什么都没测到。
// 教训：断言的入口必须和产品实际走的入口一致。
func TestBreakpoint_MatchBreakpointUsesFilter(t *testing.T) {
	f := mkFlow()
	s := &Server{}

	// ① filter 成立 + 请求阶段生效 → 命中
	s.bpStore.Store(&BreakpointStore{
		Enabled: true,
		Items: []*Breakpoint{{
			ID: "bp-1", Enabled: true, OnRequest: true,
			Filter: `~m POST && ~h Authorization:Bearer`,
		}},
	})
	if got := s.matchBreakpoint(f, phaseRequest); got == nil {
		t.Error("matchBreakpoint 应命中：请求阶段且 filter 成立")
	} else if got.ID != "bp-1" {
		t.Errorf("应返回 bp-1，实际 %q", got.ID)
	}
	// 响应阶段默认看响应头，Authorization 在请求头 → 不该命中
	if got := s.matchBreakpoint(f, phaseResponse); got != nil {
		t.Error("响应阶段不该命中：条件依赖请求头，而该规则没开响应阶段")
	}

	// ② filter 非空 → 完全接管：旧字段"看起来命中"也不行
	s.bpStore.Store(&BreakpointStore{
		Enabled: true,
		Items: []*Breakpoint{{
			ID: "bp-2", Enabled: true, OnRequest: true,
			Method: "POST", URLPattern: "/api/", // 旧字段会命中
			Filter: `~m GET`, // filter 不命中
		}},
	})
	if got := s.matchBreakpoint(f, phaseRequest); got != nil {
		t.Error("filter 非空时应完全接管判定，filter 不命中就不该命中")
	}

	// ③ 旧配置（无 filter）必须照旧工作 —— 兼容守门
	s.bpStore.Store(&BreakpointStore{
		Enabled: true,
		Items: []*Breakpoint{{
			ID: "bp-3", Enabled: true, OnRequest: true,
			Method: "POST", URLPattern: "/api/",
		}},
	})
	if got := s.matchBreakpoint(f, phaseRequest); got == nil {
		t.Error("无 filter 的旧断点配置必须照旧命中（零迁移成本）")
	}

	// ④ 总开关关闭 → 一律不命中
	s.bpStore.Store(&BreakpointStore{
		Enabled: false,
		Items:   []*Breakpoint{{ID: "bp-4", Enabled: true, OnRequest: true, Filter: `~m POST`}},
	})
	if got := s.matchBreakpoint(f, phaseRequest); got != nil {
		t.Error("断点总开关关闭时不该命中")
	}
}

// 同一条 filter 在「重写规则」与「断点」两条路径上必须得到相同结论。
// 这是"抽成同一套实现"这件事本身的回归保护。
func TestFilter_SameExpressionAgreesAcrossRuleAndBreakpoint(t *testing.T) {
	f := mkFlow()
	s := &Server{}
	exprs := []string{
		`~m POST`,
		`~m GET`,
		`~u /api/`,
		`~u /nope/`,
		`~d api.example.com`,
		`~h Authorization:Bearer`,
		`~m POST && ~u /api/ && !~u /health`,
		`~s 2xx`,
	}
	for _, expr := range exprs {
		r := &Rule{Kind: "request", Filter: expr}
		fromRule := ruleMatches(r, f)

		s.bpStore.Store(&BreakpointStore{
			Enabled: true,
			Items:   []*Breakpoint{{ID: "bp", Enabled: true, OnRequest: true, Filter: expr}},
		})
		fromBreakpoint := s.matchBreakpoint(f, phaseRequest) != nil

		if fromRule != fromBreakpoint {
			t.Errorf("表达式 %q 在两条路径上结论不一致：rule=%v breakpoint=%v", expr, fromRule, fromBreakpoint)
		}
	}
}

// ============================================================================
// F. 缓存与并发
// ============================================================================

func TestFlowFilterCache_ReusesSameExpression(t *testing.T) {
	src := `~m POST && ~u /cache-probe/`
	a, err := CompileFlowFilter(src)
	if err != nil {
		t.Fatalf("编译失败: %v", err)
	}
	b, err := CompileFlowFilter(src)
	if err != nil {
		t.Fatalf("二次编译失败: %v", err)
	}
	if a != b {
		t.Error("同一表达式应命中缓存并返回同一实例")
	}
	// 空串恒为 nil
	if fl, err := CompileFlowFilter("  "); fl != nil || err != nil {
		t.Error("空表达式应返回 (nil, nil)")
	}
}

func TestValidateFlowFilter(t *testing.T) {
	if err := ValidateFlowFilter(`~m POST && ~u /api/`); err != nil {
		t.Errorf("合法表达式不该报错: %v", err)
	}
	if err := ValidateFlowFilter(""); err != nil {
		t.Errorf("空表达式是合法的（表示不启用过滤）: %v", err)
	}
	if err := ValidateFlowFilter(`~m POST &&`); err == nil {
		t.Error("非法表达式应被 ValidateFlowFilter 拒绝")
	}
}

func boolPtr(b bool) *bool { return &b }
