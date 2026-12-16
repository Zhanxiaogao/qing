package proxy

// 动态替换「变量助手」同源解析与试算引擎。
//
// 职责：
// 1. 将用户粘贴的原始请求（完整 HTTP 报文 / JSON / Form / Multipart / Query / Header / 局部 data JSON）
//    或真实抓包 Flow 构造成标准 Flow，直接交给运行态的 newReqContext / renderExpr / renderDynamicResponse；
// 2. 构建可点击的字段解析树（data / json / form / query / headers / meta），每个叶节点都附带运行态精确渲染结果；
// 3. 按用户输入的「想替换的值 / 字段名」反查全部匹配变量并按精准度排序；
// 4. 试算单个 {{req.xxx}} 表达式以及完整正文模板，确保前端生成结果与代理运行态 100% 一致。

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// DynamicSampleInput 描述前端传入的原始请求样本。
type DynamicSampleInput struct {
	Raw         string      `json:"raw,omitempty"`         // 粘贴的原始请求内容
	Scope       string      `json:"scope,omitempty"`       // auto | json | data | form | query | headers
	Method      string      `json:"method,omitempty"`      // 可选覆盖
	URL         string      `json:"url,omitempty"`         // 可选覆盖
	Headers     [][2]string `json:"headers,omitempty"`     // 可选覆盖
	ContentType string      `json:"contentType,omitempty"` // 可选覆盖
}

// DynamicVarNode 是解析树中的一个字段节点。
type DynamicVarNode struct {
	Key          string            `json:"key"`
	Path         string            `json:"path"`
	Expr         string            `json:"expr"`
	ListExpr     string            `json:"listExpr,omitempty"`
	Scope        string            `json:"scope"`
	ValueType    string            `json:"valueType"`
	Preview      string            `json:"preview"`
	RawValue     string            `json:"rawValue,omitempty"`
	Rendered     string            `json:"rendered,omitempty"`
	RenderedList string            `json:"renderedList,omitempty"`
	Selectable   bool              `json:"selectable"`
	Children     []*DynamicVarNode `json:"children,omitempty"`
}

// DynamicVarGroup 表示一个作用域分组（如 data解包 / JSON正文 / 表单 / Query / 请求头 / 元信息）。
type DynamicVarGroup struct {
	Scope string            `json:"scope"`
	Label string            `json:"label"`
	Nodes []*DynamicVarNode `json:"nodes"`
}

// DynamicMatchItem 是按目标值/字段名反查命中的一条候选变量。
type DynamicMatchItem struct {
	Key          string `json:"key"`
	Path         string `json:"path"`
	Expr         string `json:"expr"`
	ListExpr     string `json:"listExpr"`
	Scope        string `json:"scope"`
	ValueType    string `json:"valueType"`
	MatchKind    string `json:"matchKind"` // exact_value | list_item | contains_value | exact_key | contains_key
	Preview      string `json:"preview"`
	RawValue     string `json:"rawValue"`
	Rendered     string `json:"rendered"`
	RenderedList string `json:"renderedList"`
	Score        int    `json:"score"`
}

// DynamicInspectResult 是变量助手解析与试算的完整输出。
type DynamicInspectResult struct {
	OK              bool               `json:"ok"`
	DetectedFormat  string             `json:"detectedFormat"`
	ScopeUsed       string             `json:"scopeUsed"`
	SampleSummary   string             `json:"sampleSummary,omitempty"`
	SampleRaw       string             `json:"sampleRaw,omitempty"`
	Groups          []DynamicVarGroup  `json:"groups"`
	Matches         []DynamicMatchItem `json:"matches"`
	TotalVars       int                `json:"totalVars"`
	Truncated       bool               `json:"truncated,omitempty"`
	ExprPreview     string             `json:"exprPreview,omitempty"`
	ExprError       string             `json:"exprError,omitempty"`
	TemplatePreview string             `json:"templatePreview,omitempty"`
	TemplateError   string             `json:"templateError,omitempty"`
}

var httpReqLineRe = regexp.MustCompile(`^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+(\S+)(?:\s+HTTP/\d(?:\.\d)?)?$`)
var headerLineRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*\s*:\s*.*$`)

// MatchFlowForRule 复用重写规则的匹配口径判断某条抓包是否命中规则 URL/方法。
func MatchFlowForRule(method, urlPattern string, wildcardEnabled bool, f *Flow) bool {
	if f == nil {
		return false
	}
	w := wildcardEnabled
	return patternMatches(method, urlPattern, "any", &w, f)
}

// BuildDynamicSampleFlow 将粘贴文本解析成标准 Flow，并返回识别到的格式标签。
func BuildDynamicSampleFlow(in DynamicSampleInput) (*Flow, string, string) {
	scope := strings.ToLower(strings.TrimSpace(in.Scope))
	if scope == "" {
		scope = "auto"
	}
	raw := strings.TrimSpace(in.Raw)
	f := &Flow{
		Method: strings.TrimSpace(in.Method),
		URL:    strings.TrimSpace(in.URL),
	}
	if len(in.Headers) > 0 {
		f.ReqHeaders = append(f.ReqHeaders, in.Headers...)
	}
	if ct := strings.TrimSpace(in.ContentType); ct != "" {
		setFlowHeaderIfAbsent(f, "Content-Type", ct)
	}
	if raw == "" {
		return f, "empty", scope
	}

	switch scope {
	case "json":
		setFlowHeader(f, "Content-Type", "application/json")
		f.ReqBody = raw
		return f, "json", scope
	case "data":
		// 显式指定 data 解包域：通过标准 form 的 data 字段喂给 newReqContext，
		// 保证 c.data 解析与运行态 100% 同源。
		setFlowHeader(f, "Content-Type", "application/x-www-form-urlencoded")
		f.ReqBody = "data=" + url.QueryEscape(raw)
		return f, "data", scope
	case "form":
		if bd := detectMultipartBoundary(raw); bd != "" {
			setFlowHeader(f, "Content-Type", "multipart/form-data; boundary="+bd)
			f.ReqBody = raw
			return f, "multipart", scope
		}
		setFlowHeader(f, "Content-Type", "application/x-www-form-urlencoded")
		f.ReqBody = strings.TrimPrefix(raw, "?")
		return f, "form", scope
	case "query":
		applyQueryToFlow(f, raw)
		return f, "query", scope
	case "headers":
		parseHeaderLinesIntoFlow(f, raw)
		return f, "headers", scope
	}

	// scope == "auto" 自动探测格式
	if parsed, ok := tryParseRawHTTPRequest(raw); ok {
		mergeSampleOverrides(parsed, in)
		return parsed, "http", "auto"
	}
	if isSingleLineURL(raw) {
		f.URL = raw
		if u, err := url.Parse(raw); err == nil {
			f.Path = u.RequestURI()
		}
		if f.Method == "" {
			f.Method = "GET"
		}
		return f, "query", "auto"
	}
	if (strings.HasPrefix(raw, "{") || strings.HasPrefix(raw, "[")) && json.Valid([]byte(raw)) {
		setFlowHeaderIfAbsent(f, "Content-Type", "application/json")
		f.ReqBody = raw
		return f, "json", "auto"
	}
	if bd := detectMultipartBoundary(raw); bd != "" {
		setFlowHeader(f, "Content-Type", "multipart/form-data; boundary="+bd)
		f.ReqBody = raw
		return f, "multipart", "auto"
	}
	if strings.HasPrefix(raw, "?") {
		applyQueryToFlow(f, raw)
		return f, "query", "auto"
	}
	if looksLikeHeaderBlock(raw) {
		parseHeaderLinesIntoFlow(f, raw)
		return f, "headers", "auto"
	}
	if looksLikeFormURLEncoded(raw) {
		setFlowHeaderIfAbsent(f, "Content-Type", "application/x-www-form-urlencoded")
		f.ReqBody = raw
		return f, "form", "auto"
	}
	f.ReqBody = raw
	return f, "text", "auto"
}

// InspectDynamicSample 对给定 Flow（或原始输入）构建变量树、执行目标值反查并试算表达式/模板。
func InspectDynamicSample(flow *Flow, in DynamicSampleInput, target, expr, template string) DynamicInspectResult {
	detected := "flow"
	scopeUsed := strings.ToLower(strings.TrimSpace(in.Scope))
	if scopeUsed == "" {
		scopeUsed = "auto"
	}
	f := flow
	if f == nil {
		f, detected, scopeUsed = BuildDynamicSampleFlow(in)
	} else if scopeUsed != "auto" && strings.TrimSpace(in.Raw) != "" {
		f, detected, scopeUsed = BuildDynamicSampleFlow(in)
	}

	ctx := newReqContext(f)
	res := DynamicInspectResult{
		OK:             true,
		DetectedFormat: detected,
		ScopeUsed:      scopeUsed,
		SampleSummary:  buildSampleSummary(f, detected),
		Groups:         []DynamicVarGroup{},
		Matches:        []DynamicMatchItem{},
	}
	if flow != nil && strings.TrimSpace(in.Raw) == "" {
		res.SampleRaw = formatFlowRawPreview(flow)
	}

	const maxNodes = 600
	const maxDepth = 16
	b := &varTreeBuilder{
		ctx:        ctx,
		maxNodes:   maxNodes,
		maxDepth:   maxDepth,
		rawHeaders: map[string]string{},
	}
	for _, h := range f.ReqHeaders {
		if len(h) == 2 {
			k := strings.TrimSpace(h[0])
			if k != "" {
				lk := strings.ToLower(k)
				if _, ok := b.rawHeaders[lk]; !ok {
					b.rawHeaders[lk] = k
				}
			}
		}
	}

	includeScope := func(s string) bool {
		if scopeUsed == "auto" {
			return true
		}
		if scopeUsed == s {
			return true
		}
		// form / json 模式附带其自动解包出的 data 域，便于直接取 req.data.*
		if (scopeUsed == "form" || scopeUsed == "json") && s == "data" {
			return true
		}
		return false
	}

	if includeScope("data") && ctx.data != nil {
		if nodes := b.buildRoot("data", "req.data", ctx.data); len(nodes) > 0 {
			res.Groups = append(res.Groups, DynamicVarGroup{Scope: "data", Label: "data 解包 (req.data)", Nodes: nodes})
		}
	}
	if includeScope("json") && ctx.json != nil {
		if nodes := b.buildRoot("json", "req.json", ctx.json); len(nodes) > 0 {
			res.Groups = append(res.Groups, DynamicVarGroup{Scope: "json", Label: "JSON 正文 (req.json)", Nodes: nodes})
		}
	}
	if includeScope("form") && len(ctx.form) > 0 {
		if nodes := b.buildRoot("form", "req.form", ctx.form); len(nodes) > 0 {
			res.Groups = append(res.Groups, DynamicVarGroup{Scope: "form", Label: "表单字段 (req.form)", Nodes: nodes})
		}
	}
	if includeScope("query") && len(ctx.query) > 0 {
		if nodes := b.buildRoot("query", "req.query", ctx.query); len(nodes) > 0 {
			res.Groups = append(res.Groups, DynamicVarGroup{Scope: "query", Label: "URL 参数 (req.query)", Nodes: nodes})
		}
	}
	if includeScope("headers") && len(ctx.headers) > 0 {
		if nodes := b.buildHeaders(ctx.headers); len(nodes) > 0 {
			res.Groups = append(res.Groups, DynamicVarGroup{Scope: "headers", Label: "请求头 (req.headers)", Nodes: nodes})
		}
	}
	if scopeUsed == "auto" {
		if nodes := b.buildMeta(ctx); len(nodes) > 0 {
			res.Groups = append(res.Groups, DynamicVarGroup{Scope: "meta", Label: "请求元信息", Nodes: nodes})
		}
	}

	res.TotalVars = b.count
	res.Truncated = b.truncated

	if tq := strings.TrimSpace(target); tq != "" {
		res.Matches = findDynamicMatches(b.flat, tq)
	}

	if ex := strings.TrimSpace(expr); ex != "" {
		rawExpr := ex
		if m := dynamicPlaceholder.FindStringSubmatch(ex); len(m) == 2 {
			rawExpr = m[1]
		}
		if out, err := ctx.renderExpr(rawExpr); err != nil {
			res.ExprError = err.Error()
		} else {
			res.ExprPreview = out
		}
	}

	if tpl := strings.TrimSpace(template); tpl != "" {
		if out, err := renderDynamicResponse(tpl, f); err != nil {
			res.TemplateError = err.Error()
		} else {
			res.TemplatePreview = out
		}
	}

	return res
}

type varTreeBuilder struct {
	ctx        *reqContext
	maxNodes   int
	maxDepth   int
	count      int
	truncated  bool
	flat       []*DynamicVarNode
	rawHeaders map[string]string
}

func (b *varTreeBuilder) buildRoot(scope, basePath string, v any) []*DynamicVarNode {
	switch vv := v.(type) {
	case map[string]any:
		return b.buildMapChildren(scope, basePath, vv, 0)
	case []any:
		return b.buildSliceChildren(scope, basePath, vv, 0)
	default:
		n := b.makeNode(scope, basePath, basePath, v, 0)
		if n == nil {
			return nil
		}
		return []*DynamicVarNode{n}
	}
}

func (b *varTreeBuilder) buildMapChildren(scope, parentPath string, m map[string]any, depth int) []*DynamicVarNode {
	if depth >= b.maxDepth || len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]*DynamicVarNode, 0, len(keys))
	for _, k := range keys {
		if b.count >= b.maxNodes {
			b.truncated = true
			break
		}
		path := parentPath + "." + k
		if n := b.makeNode(scope, k, path, m[k], depth+1); n != nil {
			out = append(out, n)
		}
	}
	return out
}

func (b *varTreeBuilder) buildSliceChildren(scope, parentPath string, arr []any, depth int) []*DynamicVarNode {
	if depth >= b.maxDepth || len(arr) == 0 {
		return nil
	}
	out := make([]*DynamicVarNode, 0, len(arr))
	for i, item := range arr {
		if b.count >= b.maxNodes {
			b.truncated = true
			break
		}
		key := fmt.Sprintf("[%d]", i)
		path := parentPath + key
		if n := b.makeNode(scope, key, path, item, depth+1); n != nil {
			out = append(out, n)
		}
	}
	return out
}

func (b *varTreeBuilder) buildHeaders(hdrs map[string]any) []*DynamicVarNode {
	keys := make([]string, 0, len(hdrs))
	for k := range hdrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]*DynamicVarNode, 0, len(keys))
	for _, k := range keys {
		if b.count >= b.maxNodes {
			b.truncated = true
			break
		}
		disp := k
		if orig, ok := b.rawHeaders[k]; ok && orig != "" {
			disp = orig
		}
		path := "req.headers." + disp
		if n := b.makeNode("headers", disp, path, hdrs[k], 1); n != nil {
			out = append(out, n)
		}
	}
	return out
}

func (b *varTreeBuilder) buildMeta(ctx *reqContext) []*DynamicVarNode {
	var out []*DynamicVarNode
	add := func(key, path, val string) {
		if strings.TrimSpace(val) == "" || b.count >= b.maxNodes {
			return
		}
		if n := b.makeNode("meta", key, path, val, 1); n != nil {
			out = append(out, n)
		}
	}
	add("method", "req.method", ctx.method)
	add("path", "req.path", ctx.path)
	add("url", "req.url", ctx.url)
	if len(ctx.body) > 0 && len(ctx.body) <= 2048 {
		add("body", "req.body", ctx.body)
	}
	return out
}

func (b *varTreeBuilder) makeNode(scope, key, path string, val any, depth int) *DynamicVarNode {
	b.count++
	vtype, rawVal, preview := describeDynamicValue(val)
	node := &DynamicVarNode{
		Key:       key,
		Path:      path,
		Expr:      "{{" + path + "}}",
		ListExpr:  "{{" + path + " | list}}",
		Scope:     scope,
		ValueType: vtype,
		Preview:   preview,
		RawValue:  rawVal,
	}

	// 同源校验：只有能通过 ctx.renderExpr 实际求值的路径才标记为可选变量
	if rendered, err := b.ctx.renderExpr(path); err == nil {
		node.Selectable = true
		node.Rendered = truncateStr(rendered, 240)
		if rl, err2 := b.ctx.renderExpr(path + " | list"); err2 == nil {
			node.RenderedList = truncateStr(rl, 240)
		}
	}

	if node.Selectable {
		b.flat = append(b.flat, node)
	}

	switch vv := val.(type) {
	case map[string]any:
		node.Children = b.buildMapChildren(scope, path, vv, depth)
	case []any:
		node.Children = b.buildSliceChildren(scope, path, vv, depth)
	case []string:
		arr := make([]any, len(vv))
		for i, s := range vv {
			arr[i] = s
		}
		node.Children = b.buildSliceChildren(scope, path, arr, depth)
	}
	return node
}

func describeDynamicValue(v any) (vtype, rawVal, preview string) {
	switch vv := v.(type) {
	case nil:
		return "null", "null", "null"
	case string:
		return "string", vv, truncateStr(vv, 120)
	case bool:
		s := strconv.FormatBool(vv)
		return "boolean", s, s
	case float64:
		s := strconv.FormatFloat(vv, 'f', -1, 64)
		return "number", s, s
	case int:
		s := strconv.Itoa(vv)
		return "number", s, s
	case []any:
		j, _ := marshalJSON(vv)
		return "array", j, fmt.Sprintf("[%d 项] %s", len(vv), truncateStr(j, 96))
	case []string:
		j, _ := marshalJSON(vv)
		return "array", j, fmt.Sprintf("[%d 项] %s", len(vv), truncateStr(j, 96))
	case map[string]any:
		j, _ := marshalJSON(vv)
		return "object", j, fmt.Sprintf("{%d 键} %s", len(vv), truncateStr(j, 96))
	default:
		s := fmt.Sprint(vv)
		return "string", s, truncateStr(s, 120)
	}
}

func scopePriority(scope string) int {
	switch scope {
	case "data":
		return 60
	case "json":
		return 50
	case "form":
		return 40
	case "query":
		return 30
	case "headers":
		return 20
	default:
		return 10
	}
}

func findDynamicMatches(nodes []*DynamicVarNode, target string) []DynamicMatchItem {
	q := strings.TrimSpace(target)
	if q == "" {
		return nil
	}
	// 如果用户直接复制了带双引号的 JSON 值（例如 `"YT123"`），也尝试去引号匹配
	unquoted := q
	if len(q) >= 2 && ((q[0] == '"' && q[len(q)-1] == '"') || (q[0] == '\'' && q[len(q)-1] == '\'')) {
		unquoted = q[1 : len(q)-1]
	}
	qLower := strings.ToLower(q)
	uqLower := strings.ToLower(unquoted)

	out := make([]DynamicMatchItem, 0, 16)
	seen := map[string]bool{}
	for _, n := range nodes {
		if !n.Selectable || seen[n.Path] {
			continue
		}
		matchKind := ""
		score := 0
		raw := n.RawValue
		rawLower := strings.ToLower(raw)
		keyLower := strings.ToLower(n.Key)
		pathLower := strings.ToLower(n.Path)

		switch {
		case raw == q || (unquoted != "" && raw == unquoted):
			matchKind = "exact_value"
			score = 100
		case n.ValueType == "string" && strings.ContainsAny(raw, ",，") && containsCSVToken(raw, unquoted):
			matchKind = "list_item"
			score = 92
		case n.ValueType != "object" && n.ValueType != "array" && strings.EqualFold(raw, unquoted) && unquoted != "":
			matchKind = "exact_value"
			score = 96
		case keyLower == uqLower || keyLower == qLower:
			matchKind = "exact_key"
			score = 84
		case n.ValueType != "object" && n.ValueType != "array" && (strings.Contains(rawLower, uqLower) || strings.Contains(rawLower, qLower)):
			matchKind = "contains_value"
			score = 74
		case strings.Contains(keyLower, uqLower) || strings.Contains(pathLower, uqLower):
			matchKind = "contains_key"
			score = 62
		case (n.ValueType == "array" || n.ValueType == "object") && strings.Contains(rawLower, uqLower):
			matchKind = "contains_value"
			score = 52
		}

		if score == 0 {
			continue
		}
		// 标量叶节点优先于容器节点；同分按作用域优先级与路径简短度加分
		if n.ValueType != "object" && n.ValueType != "array" {
			score += 6
		}
		seen[n.Path] = true
		out = append(out, DynamicMatchItem{
			Key:          n.Key,
			Path:         n.Path,
			Expr:         n.Expr,
			ListExpr:     n.ListExpr,
			Scope:        n.Scope,
			ValueType:    n.ValueType,
			MatchKind:    matchKind,
			Preview:      n.Preview,
			RawValue:     n.RawValue,
			Rendered:     n.Rendered,
			RenderedList: n.RenderedList,
			Score:        score,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		pi, pj := scopePriority(out[i].Scope), scopePriority(out[j].Scope)
		if pi != pj {
			return pi > pj
		}
		if len(out[i].Path) != len(out[j].Path) {
			return len(out[i].Path) < len(out[j].Path)
		}
		return out[i].Path < out[j].Path
	})

	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

func containsCSVToken(csv, needle string) bool {
	if needle == "" {
		return false
	}
	for _, tok := range splitListString(csv) {
		if s, ok := tok.(string); ok && s == needle {
			return true
		}
	}
	return false
}

func tryParseRawHTTPRequest(raw string) (*Flow, bool) {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	if len(lines) == 0 {
		return nil, false
	}
	first := strings.TrimSpace(lines[0])
	m := httpReqLineRe.FindStringSubmatch(first)
	if len(m) < 3 {
		return nil, false
	}
	f := &Flow{
		Method: m[1],
		Path:   m[2],
	}
	bodyIdx := len(lines)
	host := ""
	for i := 1; i < len(lines); i++ {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			bodyIdx = i + 1
			break
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:colon])
		v := strings.TrimSpace(line[colon+1:])
		if k == "" {
			continue
		}
		f.ReqHeaders = append(f.ReqHeaders, [2]string{k, v})
		if strings.EqualFold(k, "Host") {
			host = v
		}
	}
	if strings.HasPrefix(f.Path, "http://") || strings.HasPrefix(f.Path, "https://") {
		f.URL = f.Path
	} else if host != "" {
		f.URL = "https://" + host + f.Path
	} else {
		f.URL = f.Path
	}
	if bodyIdx < len(lines) {
		f.ReqBody = strings.Join(lines[bodyIdx:], "\n")
	}
	return f, true
}

func mergeSampleOverrides(f *Flow, in DynamicSampleInput) {
	if m := strings.TrimSpace(in.Method); m != "" {
		f.Method = m
	}
	if u := strings.TrimSpace(in.URL); u != "" {
		f.URL = u
	}
	if ct := strings.TrimSpace(in.ContentType); ct != "" {
		setFlowHeaderIfAbsent(f, "Content-Type", ct)
	}
	for _, h := range in.Headers {
		if len(h) == 2 && strings.TrimSpace(h[0]) != "" {
			setFlowHeaderIfAbsent(f, h[0], h[1])
		}
	}
}

func isSingleLineURL(raw string) bool {
	if strings.ContainsAny(raw, "\r\n") {
		return false
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return true
	}
	return strings.HasPrefix(raw, "/") && strings.Contains(raw, "?")
}

func applyQueryToFlow(f *Flow, raw string) {
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		f.URL = raw
		if u, err := url.Parse(raw); err == nil {
			f.Path = u.RequestURI()
		}
		return
	}
	if idx := strings.IndexByte(raw, '?'); idx >= 0 {
		q := strings.TrimSpace(raw[idx+1:])
		p := strings.TrimSpace(raw[:idx])
		if p == "" {
			p = "/"
		}
		f.Path = p + "?" + q
		f.URL = "https://sample.local" + f.Path
		return
	}
	f.Path = "/?" + strings.TrimSpace(raw)
	f.URL = "https://sample.local" + f.Path
}

func detectMultipartBoundary(raw string) string {
	if !strings.Contains(raw, "Content-Disposition:") {
		return ""
	}
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	first := strings.SplitN(norm, "\n", 2)[0]
	first = strings.TrimSpace(first)
	if strings.HasPrefix(first, "--") && len(first) > 4 {
		return strings.TrimPrefix(first, "--")
	}
	return ""
}

func looksLikeHeaderBlock(raw string) bool {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(norm, "\n")
	valid := 0
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if !headerLineRe.MatchString(l) {
			return false
		}
		valid++
	}
	return valid > 0
}

func looksLikeFormURLEncoded(raw string) bool {
	if strings.ContainsAny(raw, "\r\n") {
		return false
	}
	if !strings.Contains(raw, "=") {
		return false
	}
	vals, err := url.ParseQuery(raw)
	return err == nil && len(vals) > 0
}

func parseHeaderLinesIntoFlow(f *Flow, raw string) {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	for _, line := range strings.Split(norm, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:colon])
		v := strings.TrimSpace(line[colon+1:])
		if k != "" {
			f.ReqHeaders = append(f.ReqHeaders, [2]string{k, v})
		}
	}
}

func setFlowHeader(f *Flow, name, val string) {
	for i := range f.ReqHeaders {
		if strings.EqualFold(f.ReqHeaders[i][0], name) {
			f.ReqHeaders[i][1] = val
			return
		}
	}
	f.ReqHeaders = append(f.ReqHeaders, [2]string{name, val})
}

func setFlowHeaderIfAbsent(f *Flow, name, val string) {
	for i := range f.ReqHeaders {
		if strings.EqualFold(f.ReqHeaders[i][0], name) {
			return
		}
	}
	f.ReqHeaders = append(f.ReqHeaders, [2]string{name, val})
}

func buildSampleSummary(f *Flow, detected string) string {
	if f == nil {
		return ""
	}
	parts := []string{}
	if f.Method != "" {
		parts = append(parts, f.Method)
	}
	if f.URL != "" {
		parts = append(parts, truncateStr(f.URL, 90))
	} else if f.Path != "" {
		parts = append(parts, truncateStr(f.Path, 90))
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	switch detected {
	case "json":
		return "JSON 请求正文"
	case "data":
		return "data 字段 JSON"
	case "form":
		return "表单请求 (x-www-form-urlencoded)"
	case "multipart":
		return "表单请求 (multipart/form-data)"
	case "query":
		return "URL 查询参数"
	case "headers":
		return "HTTP 请求头"
	case "http":
		return "完整 HTTP 请求报文"
	default:
		return "原始文本"
	}
}

func truncateStr(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func formatFlowRawPreview(f *Flow) string {
	if f == nil {
		return ""
	}
	var sb strings.Builder
	method := f.Method
	if method == "" {
		method = "GET"
	}
	target := f.Path
	if target == "" {
		target = f.URL
	}
	if target == "" {
		target = "/"
	}
	sb.WriteString(method)
	sb.WriteByte(' ')
	sb.WriteString(target)
	sb.WriteString(" HTTP/1.1\n")
	for _, h := range f.ReqHeaders {
		if len(h) == 2 && strings.TrimSpace(h[0]) != "" {
			sb.WriteString(h[0])
			sb.WriteString(": ")
			sb.WriteString(h[1])
			sb.WriteByte('\n')
		}
	}
	if strings.TrimSpace(f.ReqBody) != "" {
		sb.WriteByte('\n')
		sb.WriteString(truncateStr(f.ReqBody, 16000))
	}
	return sb.String()
}
