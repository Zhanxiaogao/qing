package proxy

// 「修改助手」后端同源解析与试算引擎。
//
// 为 /api/rewrite/modify/inspect 和 /api/rewrite/modify/preview 提供底层实现：
// 1. 解析真实抓包记录（Flow）或用户粘贴的原始报文（HTTP 请求/响应、JSON、Query、Headers）；
// 2. 构建 JSON 字段树（支持数组通配路径提示 data.list[*].field）；
// 3. 100% 复用 rewrite_modes.go 的 applySingleQueryOp / applySingleHeaderOp / applySingleBodyOp
//    逐条试算并统计每条操作是否命中、有无语法错误，输出修改前后的完整快照供前端渲染 Diff。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type ModifySampleInput struct {
	Side    string `json:"side,omitempty"`    // request | response
	Raw     string `json:"raw,omitempty"`     // 用户粘贴的原始文本（当未选 Flow 时使用）
	RawType string `json:"rawType,omitempty"` // auto | http | json | query | headers | text
}

type ModifyKVItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type ModifyJSONNode struct {
	Key       string           `json:"key"`
	Path      string           `json:"path"`
	WildPath  string           `json:"wildPath,omitempty"`
	ValueType string           `json:"valueType"` // string | number | boolean | null | object | array
	RawValue  string           `json:"rawValue"`
	Preview   string           `json:"preview"`
	Children  []ModifyJSONNode `json:"children,omitempty"`
}

type ModifyFormField struct {
	Index    int              `json:"index"`
	Key      string           `json:"key"`
	Value    string           `json:"value"`
	RawValue string           `json:"rawValue,omitempty"`
	IsJSON   bool             `json:"isJSON,omitempty"`
	JSONTree []ModifyJSONNode `json:"jsonTree,omitempty"`
}

type ModifyInspectResult struct {
	OK             bool              `json:"ok"`
	Error          string            `json:"error,omitempty"`
	Side           string            `json:"side"`
	DetectedFormat string            `json:"detectedFormat"`
	Method         string            `json:"method,omitempty"`
	URL            string            `json:"url,omitempty"`
	StatusCode     int               `json:"statusCode,omitempty"`
	RawQuery       string            `json:"rawQuery"`
	Query          []ModifyKVItem    `json:"query"`
	Headers        []ModifyKVItem    `json:"headers"`
	Body           string            `json:"body"`
	BodyIsJSON     bool              `json:"bodyIsJSON"`
	JSONTree       []ModifyJSONNode  `json:"jsonTree,omitempty"`
	BodyIsForm     bool              `json:"bodyIsForm,omitempty"`
	FormFields     []ModifyFormField `json:"formFields,omitempty"`
}

type ModifyOpHit struct {
	Index   int    `json:"index"`
	Scope   string `json:"scope"`
	Action  string `json:"action"`
	Summary string `json:"summary"`
	Enabled bool   `json:"enabled"`
	Changed bool   `json:"changed"`
	Error   string `json:"error,omitempty"`
}

type ModifyPreviewResult struct {
	OK               bool              `json:"ok"`
	Error            string            `json:"error,omitempty"`
	Side             string            `json:"side"`
	BeforeQuery      string            `json:"beforeQuery"`
	AfterQuery       string            `json:"afterQuery"`
	BeforeQItems     []ModifyKVItem    `json:"beforeQItems"`
	AfterQItems      []ModifyKVItem    `json:"afterQItems"`
	BeforeHeaders    []ModifyKVItem    `json:"beforeHeaders"`
	AfterHeaders     []ModifyKVItem    `json:"afterHeaders"`
	BeforeBody       string            `json:"beforeBody"`
	AfterBody        string            `json:"afterBody"`
	BeforeBodyIsForm bool              `json:"beforeBodyIsForm,omitempty"`
	AfterBodyIsForm  bool              `json:"afterBodyIsForm,omitempty"`
	BeforeFormFields []ModifyFormField `json:"beforeFormFields,omitempty"`
	AfterFormFields  []ModifyFormField `json:"afterFormFields,omitempty"`
	OpHits           []ModifyOpHit     `json:"opHits"`
	ChangedCount     int               `json:"changedCount"`
	QueryChanged     bool              `json:"queryChanged"`
	HeaderChanged    bool              `json:"headerChanged"`
	BodyChanged      bool              `json:"bodyChanged"`
}

type parsedModifySample struct {
	side           string
	detectedFormat string
	method         string
	url            string
	statusCode     int
	rawQuery       string
	headers        http.Header
	headerOrder    []string
	body           string
}

func normModifySide(side string) string {
	if strings.EqualFold(strings.TrimSpace(side), "response") {
		return "response"
	}
	return "request"
}

func buildModifySample(flow *Flow, in ModifySampleInput) parsedModifySample {
	side := normModifySide(in.Side)
	s := parsedModifySample{
		side:    side,
		headers: make(http.Header, 8),
	}
	if flow != nil {
		s.detectedFormat = "flow"
		s.method = flow.Method
		s.url = flow.URL
		s.statusCode = flow.StatusCode
		if side == "request" {
			if u, err := url.Parse(requestURLOrPath(flow.URL, flow.Path)); err == nil {
				s.rawQuery = u.RawQuery
			}
			for _, kv := range flow.ReqHeaders {
				if len(kv) == 2 && strings.TrimSpace(kv[0]) != "" {
					s.headers.Add(kv[0], kv[1])
					s.headerOrder = append(s.headerOrder, kv[0])
				}
			}
			s.body = flow.ReqBody
		} else {
			for _, kv := range flow.RespHeaders {
				if len(kv) == 2 && strings.TrimSpace(kv[0]) != "" {
					s.headers.Add(kv[0], kv[1])
					s.headerOrder = append(s.headerOrder, kv[0])
				}
			}
			s.body = flow.RespBody
		}
		return s
	}

	raw := strings.ReplaceAll(in.Raw, "\r\n", "\n")
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		s.detectedFormat = "empty"
		return s
	}

	rt := strings.ToLower(strings.TrimSpace(in.RawType))
	if rt == "" || rt == "auto" {
		rt = detectModifyRawType(trimmed, side)
	}
	s.detectedFormat = rt

	switch rt {
	case "http":
		parseModifyHTTP(&s, raw)
	case "json":
		s.body = trimmed
	case "form":
		s.body = trimmed
	case "query":
		q := trimmed
		if idx := strings.IndexByte(q, '?'); idx >= 0 {
			s.url = q
			q = q[idx+1:]
		}
		s.rawQuery = q
	case "headers":
		for _, line := range strings.Split(raw, "\n") {
			name, val, ok := strings.Cut(line, ":")
			name = strings.TrimSpace(name)
			if !ok || name == "" {
				continue
			}
			s.headers.Add(name, strings.TrimSpace(val))
			s.headerOrder = append(s.headerOrder, name)
		}
	default:
		s.body = raw
	}
	return s
}

func detectModifyRawType(trimmed, side string) string {
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var tmp any
		if json.Unmarshal([]byte(trimmed), &tmp) == nil {
			return "json"
		}
	}
	firstLine, _, hasNL := strings.Cut(trimmed, "\n")
	fl := strings.TrimSpace(firstLine)
	if strings.HasPrefix(fl, "HTTP/") {
		return "http"
	}
	if parts := strings.Fields(fl); len(parts) >= 2 && isHTTPMethodWord(parts[0]) && (strings.HasPrefix(parts[1], "/") || strings.HasPrefix(parts[1], "http://") || strings.HasPrefix(parts[1], "https://")) {
		return "http"
	}
	if side == "request" && !hasNL {
		if strings.HasPrefix(fl, "http://") || strings.HasPrefix(fl, "https://") || strings.HasPrefix(fl, "?") {
			return "query"
		}
		if strings.Contains(fl, "=") && !strings.Contains(fl, ": ") {
			low := strings.ToLower(fl)
			if strings.Contains(low, "=%7b") || strings.Contains(low, "=%5b") ||
				(len(fl) >= 160 && isFormURLEncodedBody(fl, "", false)) {
				return "form"
			}
			return "query"
		}
	}
	// 判断是否全部为 Header: Value 行
	lines := strings.Split(trimmed, "\n")
	hdrCount := 0
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		k, _, ok := strings.Cut(ln, ":")
		if !ok || strings.TrimSpace(k) == "" || strings.ContainsAny(strings.TrimSpace(k), " \t\"'{}") {
			hdrCount = 0
			break
		}
		hdrCount++
	}
	if hdrCount > 0 {
		return "headers"
	}
	return "text"
}

func isHTTPMethodWord(s string) bool {
	switch strings.ToUpper(s) {
	case "GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS":
		return true
	}
	return false
}

func parseModifyHTTP(s *parsedModifySample, raw string) {
	headPart, bodyPart, hasBody := strings.Cut(raw, "\n\n")
	lines := strings.Split(headPart, "\n")
	startIdx := 0
	if len(lines) > 0 {
		fl := strings.TrimSpace(lines[0])
		if strings.HasPrefix(fl, "HTTP/") {
			parts := strings.Fields(fl)
			if len(parts) >= 2 {
				if code, err := strconv.Atoi(parts[1]); err == nil {
					s.statusCode = code
				}
			}
			startIdx = 1
		} else if parts := strings.Fields(fl); len(parts) >= 2 && isHTTPMethodWord(parts[0]) {
			s.method = strings.ToUpper(parts[0])
			s.url = parts[1]
			if u, err := url.Parse(parts[1]); err == nil {
				s.rawQuery = u.RawQuery
			}
			startIdx = 1
		}
	}
	for i := startIdx; i < len(lines); i++ {
		name, val, ok := strings.Cut(lines[i], ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		s.headers.Add(name, strings.TrimSpace(val))
		s.headerOrder = append(s.headerOrder, name)
	}
	if hasBody {
		s.body = bodyPart
	}
}

func splitRawQueryItems(rawQuery string) []ModifyKVItem {
	out := make([]ModifyKVItem, 0, 8)
	if rawQuery == "" {
		return out
	}
	for _, seg := range strings.Split(rawQuery, "&") {
		if seg == "" {
			continue
		}
		k, v, _ := strings.Cut(seg, "=")
		out = append(out, ModifyKVItem{Key: k, Value: v})
	}
	return out
}

func headerToKVItems(h http.Header, order []string) []ModifyKVItem {
	out := make([]ModifyKVItem, 0, len(h))
	seen := make(map[string]bool, len(h))
	for _, rawKey := range order {
		canon := http.CanonicalHeaderKey(rawKey)
		if seen[canon] {
			continue
		}
		vs := h.Values(rawKey)
		if len(vs) == 0 {
			continue
		}
		seen[canon] = true
		for _, v := range vs {
			out = append(out, ModifyKVItem{Key: rawKey, Value: v})
		}
	}
	var rest []string
	for k := range h {
		canon := http.CanonicalHeaderKey(k)
		if !seen[canon] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		for _, v := range h.Values(k) {
			out = append(out, ModifyKVItem{Key: k, Value: v})
		}
	}
	return out
}

func cloneHTTPHeader(h http.Header) http.Header {
	out := make(http.Header, len(h))
	for k, vs := range h {
		cp := make([]string, len(vs))
		copy(cp, vs)
		out[k] = cp
	}
	return out
}

// buildModifyJSONTree 把 JSON 正文解析成可视化字段树，限制最大节点数避免超大报文卡顿。
func buildModifyJSONTree(body string) ([]ModifyJSONNode, bool) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return nil, false
	}
	var root any
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return nil, false
	}
	budget := 400
	nodes := walkModifyJSON(root, "", "", &budget, 0)
	return nodes, true
}

func walkModifyJSON(v any, path, wildPath string, budget *int, depth int) []ModifyJSONNode {
	if *budget <= 0 || depth > 12 {
		return nil
	}
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make([]ModifyJSONNode, 0, len(keys))
		for _, k := range keys {
			if *budget <= 0 {
				break
			}
			*budget--
			childPath := joinJSONKeyPath(path, k)
			childWild := ""
			if wildPath != "" {
				childWild = joinJSONKeyPath(wildPath, k)
			}
			out = append(out, makeJSONNode(k, childPath, childWild, x[k], budget, depth+1))
		}
		return out
	case []any:
		limit := len(x)
		if limit > 30 {
			limit = 30
		}
		out := make([]ModifyJSONNode, 0, limit)
		for i := 0; i < limit; i++ {
			if *budget <= 0 {
				break
			}
			*budget--
			idxKey := fmt.Sprintf("[%d]", i)
			childPath := path + idxKey
			baseWild := wildPath
			if baseWild == "" {
				baseWild = path
			}
			childWild := baseWild + "[*]"
			out = append(out, makeJSONNode(idxKey, childPath, childWild, x[i], budget, depth+1))
		}
		return out
	}
	return nil
}

func joinJSONKeyPath(base, key string) string {
	needBracket := strings.ContainsAny(key, ".[]\"' ")
	if needBracket {
		q, _ := json.Marshal(key)
		return base + "[" + string(q) + "]"
	}
	if base == "" {
		return key
	}
	return base + "." + key
}

func makeJSONNode(key, path, wildPath string, val any, budget *int, depth int) ModifyJSONNode {
	node := ModifyJSONNode{
		Key:      key,
		Path:     path,
		WildPath: wildPath,
	}
	if node.WildPath == node.Path {
		node.WildPath = ""
	}
	switch v := val.(type) {
	case nil:
		node.ValueType = modValNull
		node.RawValue = "null"
		node.Preview = "null"
	case bool:
		node.ValueType = modValBool
		if v {
			node.RawValue = "true"
			node.Preview = "true"
		} else {
			node.RawValue = "false"
			node.Preview = "false"
		}
	case json.Number:
		node.ValueType = modValNumber
		node.RawValue = v.String()
		node.Preview = v.String()
	case float64:
		node.ValueType = modValNumber
		node.RawValue = strconv.FormatFloat(v, 'f', -1, 64)
		node.Preview = node.RawValue
	case string:
		node.ValueType = modValString
		node.RawValue = v
		if len(v) > 80 {
			node.Preview = `"` + v[:80] + `…"`
		} else {
			node.Preview = `"` + v + `"`
		}
	case map[string]any:
		node.ValueType = "object"
		if b, err := json.Marshal(v); err == nil {
			node.RawValue = string(b)
		}
		node.Preview = fmt.Sprintf("{…} (%d 项)", len(v))
		node.Children = walkModifyJSON(v, path, wildPath, budget, depth)
	case []any:
		node.ValueType = "array"
		if b, err := json.Marshal(v); err == nil {
			node.RawValue = string(b)
		}
		node.Preview = fmt.Sprintf("[…] (%d 项)", len(v))
		node.Children = walkModifyJSON(v, path, wildPath, budget, depth)
	default:
		node.ValueType = modValString
		node.RawValue = fmt.Sprintf("%v", v)
		node.Preview = node.RawValue
	}
	return node
}

func isFormURLEncodedBody(body, contentType string, forceForm bool) bool {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" {
		return false
	}
	if forceForm || strings.Contains(strings.ToLower(contentType), "application/x-www-form-urlencoded") {
		segs := parseRawFormSegments(trimmed)
		for _, seg := range segs {
			if seg.hasEq && seg.rawKey != "" {
				return true
			}
		}
		return false
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return false
	}
	if trimmed[0] == '{' || trimmed[0] == '[' || trimmed[0] == '<' {
		return false
	}
	if strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://") || strings.HasPrefix(trimmed, "?") {
		return false
	}
	segs := parseRawFormSegments(trimmed)
	if len(segs) == 0 {
		return false
	}
	hasEncodedJSON := false
	for _, seg := range segs {
		if !seg.hasEq || seg.rawKey == "" || strings.ContainsAny(seg.rawKey, " \t\"'{}<>") {
			return false
		}
		low := strings.ToLower(seg.rawVal)
		if strings.HasPrefix(low, "%7b") || strings.HasPrefix(low, "%5b") {
			hasEncodedJSON = true
		}
	}
	return len(segs) >= 2 || hasEncodedJSON
}

func buildModifyFormFields(body string, withTree bool) []ModifyFormField {
	segs := parseRawFormSegments(strings.TrimSpace(body))
	if len(segs) == 0 {
		return nil
	}
	out := make([]ModifyFormField, 0, len(segs))
	for i, seg := range segs {
		f := ModifyFormField{
			Index:    i,
			Key:      seg.decKey,
			Value:    seg.decVal,
			RawValue: seg.rawVal,
		}
		valTrim := strings.TrimSpace(seg.decVal)
		if len(valTrim) > 0 && (valTrim[0] == '{' || valTrim[0] == '[') {
			if withTree {
				if tree, ok := buildModifyJSONTree(valTrim); ok {
					f.IsJSON = true
					f.JSONTree = tree
				}
			} else if json.Valid([]byte(valTrim)) {
				f.IsJSON = true
			}
		}
		out = append(out, f)
	}
	return out
}

// InspectModifySample 解析抓包记录或原始文本，供「修改助手」左侧浏览与字段拾取使用。
func InspectModifySample(flow *Flow, in ModifySampleInput) ModifyInspectResult {
	s := buildModifySample(flow, in)
	tree, isJSON := buildModifyJSONTree(s.body)
	var isForm bool
	var formFields []ModifyFormField
	if !isJSON && isFormURLEncodedBody(s.body, s.headers.Get("Content-Type"), s.detectedFormat == "form") {
		isForm = true
		formFields = buildModifyFormFields(s.body, true)
	}
	return ModifyInspectResult{
		OK:             true,
		Side:           s.side,
		DetectedFormat: s.detectedFormat,
		Method:         s.method,
		URL:            s.url,
		StatusCode:     s.statusCode,
		RawQuery:       s.rawQuery,
		Query:          splitRawQueryItems(s.rawQuery),
		Headers:        headerToKVItems(s.headers, s.headerOrder),
		Body:           s.body,
		BodyIsJSON:     isJSON,
		JSONTree:       tree,
		BodyIsForm:     isForm,
		FormFields:     formFields,
	}
}

// PreviewModifySample 使用与代理内核 100% 同源的引擎逐条试算 mods，返回修改前后快照与命中明细。
func PreviewModifySample(flow *Flow, in ModifySampleInput, mods []ModifyOp) ModifyPreviewResult {
	s := buildModifySample(flow, in)
	beforeQ := s.rawQuery
	beforeH := cloneHTTPHeader(s.headers)
	beforeBody := s.body

	afterQ := beforeQ
	afterH := cloneHTTPHeader(beforeH)
	afterBody := beforeBody

	hits := make([]ModifyOpHit, 0, len(mods))
	changedCount := 0

	for i, op := range mods {
		h := ModifyOpHit{
			Index:   i,
			Scope:   op.Scope,
			Action:  op.Action,
			Summary: describeModOp(op),
			Enabled: op.on(),
		}
		if !op.on() {
			hits = append(hits, h)
			continue
		}
		switch op.Scope {
		case modScopeQuery:
			if s.side != "request" {
				hits = append(hits, h)
				continue
			}
			nq, err := applySingleQueryOp(afterQ, op)
			if err != nil {
				h.Error = err.Error()
			} else if nq != afterQ {
				afterQ = nq
				h.Changed = true
				changedCount++
			}
		case modScopeHeader:
			chg, err := applySingleHeaderOp(afterH, op)
			if err != nil {
				h.Error = err.Error()
			} else if chg {
				h.Changed = true
				changedCount++
			}
		case modScopeBody:
			nb, err := applySingleBodyOp(afterBody, op)
			if err != nil {
				h.Error = err.Error()
			} else if nb != afterBody {
				afterBody = nb
				h.Changed = true
				changedCount++
			}
		}
		hits = append(hits, h)
	}

	beforeHItems := headerToKVItems(beforeH, s.headerOrder)
	afterHItems := headerToKVItems(afterH, s.headerOrder)
	ct := s.headers.Get("Content-Type")
	forceForm := s.detectedFormat == "form"
	beforeForm := isFormURLEncodedBody(beforeBody, ct, forceForm)
	afterForm := isFormURLEncodedBody(afterBody, ct, forceForm)
	var beforeFormFields, afterFormFields []ModifyFormField
	if beforeForm {
		beforeFormFields = buildModifyFormFields(beforeBody, false)
	}
	if afterForm {
		afterFormFields = buildModifyFormFields(afterBody, false)
	}

	return ModifyPreviewResult{
		OK:               true,
		Side:             s.side,
		BeforeQuery:      beforeQ,
		AfterQuery:       afterQ,
		BeforeQItems:     splitRawQueryItems(beforeQ),
		AfterQItems:      splitRawQueryItems(afterQ),
		BeforeHeaders:    beforeHItems,
		AfterHeaders:     afterHItems,
		BeforeBody:       beforeBody,
		AfterBody:        afterBody,
		BeforeBodyIsForm: beforeForm,
		AfterBodyIsForm:  afterForm,
		BeforeFormFields: beforeFormFields,
		AfterFormFields:  afterFormFields,
		OpHits:           hits,
		ChangedCount:     changedCount,
		QueryChanged:     beforeQ != afterQ,
		HeaderChanged:    !kvSlicesEqual(beforeHItems, afterHItems),
		BodyChanged:      beforeBody != afterBody,
	}
}

func kvSlicesEqual(a, b []ModifyKVItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !strings.EqualFold(a[i].Key, b[i].Key) || a[i].Value != b[i].Value {
			return false
		}
	}
	return true
}
