package proxy

// R3：重写的另外四种行为 —— 重定向 / 替换请求 / 修改请求 / 修改响应。
//
// 见 SPEC/ref §14
// 见 SPEC/ref §14
// 关键几条（本文档内所有实现都必须守住）：
//
// ① 优先级 **重定向 > 替换 > 修改**；三者同时命中时按此顺序执行。
// ② **一个请求最多触发一条重定向规则**；替换/修改可触发**多条**，**按规则列表顺序依次执行**。
// ③ **替换与修改规则匹配的是「重定向之后」的新 URL**，不是原始请求 URL。
// ④ 重定向是**请求转发（Map Remote）**，与 HTTP 3xx 无关。
// ⑤ `Content-Length` **无论是否预设都会自动重算** —— 所以任何地方都不要去写它。
// ⑥ 修改类**不支持**改 method / path（请求）、**不支持**改状态码（响应）。
//
// 为什么把纯逻辑单独放一个文件：这四条行为全是「输入报文 → 输出报文」的纯变换，
// 真正的风险在边界（目录匹配、正则、`$1` 分组、查询串增删、Content-Length 重算），
// 而这些都能不依赖网络与套接字地测出来。编排（挑规则、定顺序、打标记）很薄，
// 放在同一文件底部，便于和 proxy.go 的调用点一起读。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// 行为类型标识。Type 为空 = 旧版单目标规则（历史配置，语义不变）。
const (
	typeRedirect       = "redirect"       // 重定向（Map Remote）
	typeReplaceRequest = "replaceRequest" // 替换请求（method/path + headers + body）
	typeModifyRequest  = "modifyRequest"  // 修改请求（正则级增删改）
	typeModifyResponse = "modifyResponse" // 修改响应（正则级增删改；不能改状态码）
)

// 修改操作的部位（Query / Header / Body）。
const (
	modScopeQuery  = "query"
	modScopeHeader = "header"
	modScopeBody   = "body"
)

// 修改操作的动作种类：
// - Query / Header：set（设置：存在即覆盖，不存在即新增）/ replace（局部替换）/ remove（删除）
// - Body：jsonSet（JSON 字段设置）/ jsonRemove（JSON 字段删除）/ textReplace（文本/正则替换）
const (
	modActSet            = "set"
	modActReplace        = "replace"
	modActRemove         = "remove"
	modActJSONSet        = "jsonSet"
	modActJSONRemove     = "jsonRemove"
	modActTextReplace    = "textReplace"
	modActFormSet        = "formSet"
	modActFormReplace    = "formReplace"
	modActFormRemove     = "formRemove"
	modActFormJSONSet    = "formJsonSet"
	modActFormJSONRemove = "formJsonRemove"
)

// jsonSet 支持的目标值类型。
const (
	modValString = "string"
	modValNumber = "number"
	modValBool   = "boolean"
	modValNull   = "null"
	modValJSON   = "json"
)

// 替换体（body）的类型（文档 §18.1：empty / text / local file；
// 增加 dynamic = 动态响应模板，从本次请求取值渲染 JSON）。
// 沿用既有的 Rule.BodyType 字段（前端一直在用 bodyType 这个键），不另立字段 ——
// 同一个概念两个字段，迟早出现"前端写 A、后端读 B"的静默失配。
const (
	bodyTypeText    = "text"
	bodyTypeEmpty   = "empty"
	bodyTypeFile    = "file"
	bodyTypeDynamic = "dynamic"
)

// ModifyOp 是一条「修改请求 / 修改响应」操作。
// 按 Scope 分部位，按列表顺序执行。
type ModifyOp struct {
	Scope         string `json:"scope"`                   // query | header | body
	Action        string `json:"action"`                  // set | replace | remove | jsonSet | jsonRemove | textReplace | formSet | formReplace | formRemove | formJsonSet | formJsonRemove
	Field         string `json:"field,omitempty"`         // 表单内嵌 JSON 动作的外层表单字段名（如 data、devDetail）
	Key           string `json:"key,omitempty"`           // 参数名 / 头部名 / 表单字段名 / JSON 路径（如 data.list[*].status）
	Value         string `json:"value,omitempty"`         // set 目标值 / remove 可选条件值 / jsonSet 值文本
	ValueType     string `json:"valueType,omitempty"`     // jsonSet 值类型：string | number | boolean | null | json
	CreateMissing *bool  `json:"createMissing,omitempty"` // jsonSet 开关：父对象存在时不存在该字段是否自动新增（缺省 true）
	Pattern       string `json:"pattern,omitempty"`       // replace / textReplace 匹配串
	Replace       string `json:"replace,omitempty"`       // replace / textReplace 替换串（正则模式下支持 $1 / ${1} / $0）
	Regex         bool   `json:"regex,omitempty"`         // 启用正则表达式（.*）
	CaseSensitive bool   `json:"caseSensitive,omitempty"` // 启用大小写匹配（Aa）
	Enabled       *bool  `json:"enabled,omitempty"`       // 缺省视为启用
}

func (m ModifyOp) on() bool              { return m.Enabled == nil || *m.Enabled }
func (m ModifyOp) createMissingOn() bool { return m.CreateMissing == nil || *m.CreateMissing }

// ---- 重定向 ----

// redirectTarget 按文档的规则算出重定向后的 URL 字符串。
//
// 文档（§18.1）给的两条：
// - 目标以 `/*` 结尾 = **Directory Match**：把原地址的子目录接在目标路径后面。
// 例：原 `https://hello.com/foo/bar/ok?abc=123`，目标 `https://world.com/new/*`
// ⇒ `https://world.com/new/foo/bar/ok?abc=123`
// - `Exclude URL` 是可选排除项：**原地址**命中它就不重定向（返回 ok=false）。
//
// 不以 `/*` 结尾时按"整条替换"处理（用目标自身的 path/query）—— 这与 Directory Match
// 的说明互为补充：文档只把子目录拼接挂在 `/*` 这一种写法上。
func redirectTarget(orig *url.URL, target, exclude string) (string, bool) {
	if orig == nil || strings.TrimSpace(target) == "" {
		return "", false
	}
	if strings.TrimSpace(exclude) != "" && wildcardMatch(exclude, orig.String()) {
		return "", false
	}
	t := strings.TrimSpace(target)
	dirMatch := strings.HasSuffix(t, "/*")
	if dirMatch {
		t = strings.TrimSuffix(t, "/*")
	}
	tu, err := url.Parse(t)
	if err != nil || tu.Scheme == "" || tu.Host == "" {
		return "", false // 目标不合法：宁可不动，也不要拼出一个坏 URL 发出去
	}
	if !dirMatch {
		return tu.String(), true
	}
	// Directory Match：目标路径前缀 + 原路径 + 原查询。
	// 同时维护解码后的 Path 与合法的编码提示 RawPath，避免把已转义串写进 Path 导致二次转义。
	prefixDec := strings.TrimSuffix(tu.Path, "/")
	origDec := orig.Path
	if origDec == "" {
		origDec = "/"
	} else if !strings.HasPrefix(origDec, "/") {
		origDec = "/" + origDec
	}
	prefixEsc := strings.TrimSuffix(tu.EscapedPath(), "/")
	origEsc := orig.EscapedPath()
	if origEsc == "" {
		origEsc = "/"
	} else if !strings.HasPrefix(origEsc, "/") {
		origEsc = "/" + origEsc
	}
	out := *tu
	out.Path = prefixDec + origDec
	out.RawPath = prefixEsc + origEsc
	out.RawQuery = orig.RawQuery // 查询串跟着原请求走
	out.Fragment = ""
	return out.String(), true
}

// 通配匹配直接用 proxy.go 里已有的 wildcardMatch（迭代回溯实现，比编译正则便宜）。

// ---- 修改类：查询串 / 头 / 正文 ----

// applyModifyQuery 在**原始查询串**上按序执行 query 类修改操作（保持其它参数顺序与原样编码不变）。
func applyModifyQuery(rawQuery string, ops []ModifyOp) string {
	q := rawQuery
	for _, op := range ops {
		if !op.on() || op.Scope != modScopeQuery {
			continue
		}
		q, _ = applySingleQueryOp(q, op)
	}
	return q
}

func applySingleQueryOp(rawQuery string, op ModifyOp) (string, error) {
	switch op.Action {
	case modActSet:
		key := strings.TrimSpace(op.Key)
		if key == "" {
			return rawQuery, nil
		}
		if rawQuery == "" {
			return key + "=" + op.Value, nil
		}
		segs := strings.Split(rawQuery, "&")
		out := make([]string, 0, len(segs)+1)
		replaced := false
		for _, seg := range segs {
			if seg == "" {
				continue
			}
			k, _, _ := strings.Cut(seg, "=")
			if k == key {
				if !replaced {
					out = append(out, key+"="+op.Value)
					replaced = true
				}
				continue
			}
			out = append(out, seg)
		}
		if !replaced {
			out = append(out, key+"="+op.Value)
		}
		return strings.Join(out, "&"), nil

	case modActReplace:
		if op.Pattern == "" {
			return rawQuery, nil
		}
		key := strings.TrimSpace(op.Key)
		if key == "" {
			return replaceTextErr(rawQuery, op)
		}
		if rawQuery == "" {
			return rawQuery, nil
		}
		segs := strings.Split(rawQuery, "&")
		out := make([]string, 0, len(segs))
		for _, seg := range segs {
			if seg == "" {
				continue
			}
			k, v, hasEq := strings.Cut(seg, "=")
			if k == key {
				nv, err := replaceTextErr(v, op)
				if err != nil {
					return rawQuery, err
				}
				if hasEq || nv != "" {
					out = append(out, k+"="+nv)
				} else {
					out = append(out, k)
				}
				continue
			}
			out = append(out, seg)
		}
		return strings.Join(out, "&"), nil

	case modActRemove:
		key := strings.TrimSpace(op.Key)
		if key == "" || rawQuery == "" {
			return rawQuery, nil
		}
		kept := make([]string, 0, 8)
		for _, seg := range strings.Split(rawQuery, "&") {
			if seg == "" {
				continue
			}
			k, v, _ := strings.Cut(seg, "=")
			if k == key && (op.Value == "" || v == op.Value) {
				continue
			}
			kept = append(kept, seg)
		}
		return strings.Join(kept, "&"), nil
	}
	return rawQuery, nil
}

// applyModifyHeaders 在头表上按序执行 header 类修改操作。
// Header 名称按 HTTP 规范不区分大小写匹配；Content-Length 始终跳过（由代理自动重算）。
func applyModifyHeaders(h http.Header, ops []ModifyOp) {
	if h == nil {
		return
	}
	for _, op := range ops {
		if !op.on() || op.Scope != modScopeHeader {
			continue
		}
		_, _ = applySingleHeaderOp(h, op)
	}
}

func applySingleHeaderOp(h http.Header, op ModifyOp) (bool, error) {
	if h == nil {
		return false, nil
	}
	name := strings.TrimSpace(op.Key)
	if name == "" || strings.EqualFold(name, "Content-Length") {
		return false, nil
	}
	switch op.Action {
	case modActSet:
		prev := h.Values(name)
		if len(prev) == 1 && prev[0] == op.Value {
			return false, nil
		}
		h.Set(name, op.Value)
		return true, nil

	case modActReplace:
		if op.Pattern == "" {
			return false, nil
		}
		vs := h.Values(name)
		if len(vs) == 0 {
			return false, nil
		}
		next := make([]string, len(vs))
		changed := false
		for i, cur := range vs {
			nv, err := replaceTextErr(cur, op)
			if err != nil {
				return false, err
			}
			next[i] = nv
			if nv != cur {
				changed = true
			}
		}
		if changed {
			h.Del(name)
			for _, v := range next {
				h.Add(name, v)
			}
		}
		return changed, nil

	case modActRemove:
		vs := h.Values(name)
		if len(vs) == 0 {
			return false, nil
		}
		if op.Value == "" {
			h.Del(name)
			return true, nil
		}
		kept := make([]string, 0, len(vs))
		removed := false
		for _, cur := range vs {
			if cur == op.Value {
				removed = true
				continue
			}
			kept = append(kept, cur)
		}
		if !removed {
			return false, nil
		}
		h.Del(name)
		for _, v := range kept {
			h.Add(name, v)
		}
		return true, nil
	}
	return false, nil
}

// applyModifyBody 在正文字符串上按序执行 body 类修改操作（JSON 字段修改与文本/正则替换混排）。
func applyModifyBody(body string, ops []ModifyOp) string {
	out := body
	for _, op := range ops {
		if !op.on() || op.Scope != modScopeBody {
			continue
		}
		out, _ = applySingleBodyOp(out, op)
	}
	return out
}

func applySingleBodyOp(body string, op ModifyOp) (string, error) {
	switch op.Action {
	case modActJSONSet:
		return applyJSONSetOp(body, op)
	case modActJSONRemove:
		return applyJSONRemoveOp(body, op)
	case modActTextReplace:
		return replaceTextErr(body, op)
	case modActFormSet:
		return applyFormSetOp(body, op)
	case modActFormReplace:
		return applyFormReplaceOp(body, op)
	case modActFormRemove:
		return applyFormRemoveOp(body, op)
	case modActFormJSONSet:
		return applyFormJSONSetOp(body, op)
	case modActFormJSONRemove:
		return applyFormJSONRemoveOp(body, op)
	}
	return body, nil
}

// ---- x-www-form-urlencoded 原生表单修改（保留未改动字段原字节与原编码风格） ----

type rawFormSeg struct {
	rawKey  string
	rawVal  string
	hasEq   bool
	decKey  string
	decVal  string
	usePlus bool
}

func decodeFormLoose(s string) string {
	if s == "" {
		return ""
	}
	if dec, err := url.QueryUnescape(s); err == nil {
		return dec
	}
	if dec, err := url.PathUnescape(strings.ReplaceAll(s, "+", "%20")); err == nil {
		return dec
	}
	return s
}

func detectFormUsePlus(rawVal string) bool {
	return strings.Contains(rawVal, "+") && !strings.Contains(strings.ToLower(rawVal), "%20")
}

func encodeFormValue(val string, usePlus bool) string {
	enc := url.QueryEscape(val)
	if !usePlus {
		return strings.ReplaceAll(enc, "+", "%20")
	}
	return enc
}

func parseRawFormSegments(body string) []rawFormSeg {
	if body == "" {
		return nil
	}
	parts := strings.Split(body, "&")
	out := make([]rawFormSeg, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		rk, rv, hasEq := strings.Cut(part, "=")
		out = append(out, rawFormSeg{
			rawKey:  rk,
			rawVal:  rv,
			hasEq:   hasEq,
			decKey:  decodeFormLoose(rk),
			decVal:  decodeFormLoose(rv),
			usePlus: detectFormUsePlus(rv),
		})
	}
	return out
}

func joinRawFormSegments(segs []rawFormSeg) string {
	if len(segs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(segs))
	for _, seg := range segs {
		if seg.hasEq {
			parts = append(parts, seg.rawKey+"="+seg.rawVal)
		} else {
			parts = append(parts, seg.rawKey)
		}
	}
	return strings.Join(parts, "&")
}

func applyFormSetOp(body string, op ModifyOp) (string, error) {
	key := strings.TrimSpace(op.Key)
	if key == "" {
		return body, nil
	}
	segs := parseRawFormSegments(body)
	if len(segs) == 0 {
		if strings.TrimSpace(body) != "" {
			return body, nil
		}
		return encodeFormValue(key, false) + "=" + encodeFormValue(op.Value, false), nil
	}
	out := make([]rawFormSeg, 0, len(segs)+1)
	replaced := false
	for _, seg := range segs {
		if seg.decKey == key {
			if !replaced {
				seg.rawVal = encodeFormValue(op.Value, seg.usePlus)
				seg.hasEq = true
				out = append(out, seg)
				replaced = true
			}
			continue
		}
		out = append(out, seg)
	}
	if !replaced {
		out = append(out, rawFormSeg{
			rawKey: encodeFormValue(key, false),
			rawVal: encodeFormValue(op.Value, false),
			hasEq:  true,
		})
	}
	return joinRawFormSegments(out), nil
}

func applyFormReplaceOp(body string, op ModifyOp) (string, error) {
	if op.Pattern == "" || body == "" {
		return body, nil
	}
	segs := parseRawFormSegments(body)
	if len(segs) == 0 {
		return body, nil
	}
	key := strings.TrimSpace(op.Key)
	changed := false
	for i := range segs {
		if key != "" && segs[i].decKey != key {
			continue
		}
		nv, err := replaceTextErr(segs[i].decVal, op)
		if err != nil {
			return body, err
		}
		if nv != segs[i].decVal {
			segs[i].decVal = nv
			segs[i].rawVal = encodeFormValue(nv, segs[i].usePlus)
			segs[i].hasEq = true
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	return joinRawFormSegments(segs), nil
}

func applyFormRemoveOp(body string, op ModifyOp) (string, error) {
	key := strings.TrimSpace(op.Key)
	if key == "" || body == "" {
		return body, nil
	}
	segs := parseRawFormSegments(body)
	if len(segs) == 0 {
		return body, nil
	}
	kept := make([]rawFormSeg, 0, len(segs))
	changed := false
	for _, seg := range segs {
		if seg.decKey == key && (op.Value == "" || seg.decVal == op.Value) {
			changed = true
			continue
		}
		kept = append(kept, seg)
	}
	if !changed {
		return body, nil
	}
	return joinRawFormSegments(kept), nil
}

func applyFormJSONSetOp(body string, op ModifyOp) (string, error) {
	field := strings.TrimSpace(op.Field)
	if field == "" {
		return body, fmt.Errorf("表单字段名为空")
	}
	segs := parseRawFormSegments(body)
	if len(segs) == 0 {
		return body, nil
	}
	changed := false
	for i := range segs {
		if segs[i].decKey != field {
			continue
		}
		nextJSON, err := applyJSONSetOp(segs[i].decVal, op)
		if err != nil {
			return body, err
		}
		if nextJSON != segs[i].decVal {
			segs[i].decVal = nextJSON
			segs[i].rawVal = encodeFormValue(nextJSON, segs[i].usePlus)
			segs[i].hasEq = true
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	return joinRawFormSegments(segs), nil
}

func applyFormJSONRemoveOp(body string, op ModifyOp) (string, error) {
	field := strings.TrimSpace(op.Field)
	if field == "" {
		return body, fmt.Errorf("表单字段名为空")
	}
	segs := parseRawFormSegments(body)
	if len(segs) == 0 {
		return body, nil
	}
	changed := false
	for i := range segs {
		if segs[i].decKey != field {
			continue
		}
		nextJSON, err := applyJSONRemoveOp(segs[i].decVal, op)
		if err != nil {
			return body, err
		}
		if nextJSON != segs[i].decVal {
			segs[i].decVal = nextJSON
			segs[i].rawVal = encodeFormValue(nextJSON, segs[i].usePlus)
			segs[i].hasEq = true
			changed = true
		}
	}
	if !changed {
		return body, nil
	}
	return joinRawFormSegments(segs), nil
}

// ---- JSON 字段路径解析与修改（支持 data.user.isVip / data.list[0].price / data.list[*].status） ----

type jsonPathStep struct {
	key      string
	isIndex  bool
	index    int
	wildcard bool
}

func parseJSONModPath(raw string) ([]jsonPathStep, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return nil, fmt.Errorf("JSON 路径为空")
	}
	if strings.HasPrefix(p, "$.") {
		p = p[2:]
	} else if p == "$" {
		return nil, fmt.Errorf("不能直接指向根节点 $")
	} else if strings.HasPrefix(p, "$[") {
		p = p[1:]
	}
	var steps []jsonPathStep
	i := 0
	n := len(p)
	for i < n {
		if p[i] == '.' {
			i++
			continue
		}
		if p[i] == '[' {
			closeIdx := strings.IndexByte(p[i+1:], ']')
			if closeIdx < 0 {
				return nil, fmt.Errorf("JSON 路径缺少 ]：%s", raw)
			}
			inner := strings.TrimSpace(p[i+1 : i+1+closeIdx])
			i = i + 1 + closeIdx + 1
			if inner == "*" {
				steps = append(steps, jsonPathStep{isIndex: true, wildcard: true})
			} else if len(inner) >= 2 && ((inner[0] == '"' && inner[len(inner)-1] == '"') || (inner[0] == '\'' && inner[len(inner)-1] == '\'')) {
				steps = append(steps, jsonPathStep{key: inner[1 : len(inner)-1]})
			} else {
				idx, err := strconv.Atoi(inner)
				if err != nil || idx < 0 {
					return nil, fmt.Errorf("非法数组下标 [%s]", inner)
				}
				steps = append(steps, jsonPathStep{isIndex: true, index: idx})
			}
			continue
		}
		start := i
		for i < n && p[i] != '.' && p[i] != '[' {
			i++
		}
		seg := strings.TrimSpace(p[start:i])
		if seg != "" {
			steps = append(steps, jsonPathStep{key: seg})
		}
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("JSON 路径为空")
	}
	return steps, nil
}

func parseJSONTypedValue(valStr, valType string) (any, error) {
	switch strings.ToLower(strings.TrimSpace(valType)) {
	case "", modValString:
		return valStr, nil
	case modValNull:
		return nil, nil
	case modValBool:
		switch strings.ToLower(strings.TrimSpace(valStr)) {
		case "true", "1":
			return true, nil
		case "false", "0":
			return false, nil
		default:
			return nil, fmt.Errorf("布尔值必须是 true 或 false")
		}
	case modValNumber:
		s := strings.TrimSpace(valStr)
		if s == "" {
			return nil, fmt.Errorf("数字值不能为空")
		}
		if iv, err := strconv.ParseInt(s, 10, 64); err == nil {
			return iv, nil
		}
		fv, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return nil, fmt.Errorf("不是合法数字：%s", valStr)
		}
		return fv, nil
	case modValJSON:
		s := strings.TrimSpace(valStr)
		if s == "" {
			return nil, fmt.Errorf("JSON 值不能为空")
		}
		var v any
		dec := json.NewDecoder(strings.NewReader(s))
		dec.UseNumber()
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("不是合法 JSON：%v", err)
		}
		return v, nil
	default:
		return valStr, nil
	}
}

func marshalJSONPreserveStyle(root any, origBody string) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if strings.Contains(origBody, "\n") {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(root); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

func applyJSONSetOp(body string, op ModifyOp) (string, error) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return body, nil
	}
	steps, err := parseJSONModPath(op.Key)
	if err != nil {
		return body, err
	}
	targetVal, err := parseJSONTypedValue(op.Value, op.ValueType)
	if err != nil {
		return body, err
	}
	var root any
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return body, nil // 正文非合法 JSON：静默跳过
	}
	if !jsonSetRecursive(root, steps, targetVal, op.createMissingOn()) {
		return body, nil
	}
	out, err := marshalJSONPreserveStyle(root, body)
	if err != nil {
		return body, err
	}
	return out, nil
}

func jsonSetRecursive(cur any, steps []jsonPathStep, val any, createMissing bool) bool {
	if len(steps) == 0 || cur == nil {
		return false
	}
	st := steps[0]
	last := len(steps) == 1
	if !st.isIndex {
		m, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		if last {
			_, exists := m[st.key]
			if !exists && !createMissing {
				return false
			}
			m[st.key] = val
			return true
		}
		child, exists := m[st.key]
		if !exists {
			return false // 中间父节点缺失：安全跳过
		}
		return jsonSetRecursive(child, steps[1:], val, createMissing)
	}
	arr, ok := cur.([]any)
	if !ok {
		return false
	}
	if st.wildcard {
		changed := false
		for i := range arr {
			if last {
				arr[i] = val
				changed = true
			} else if jsonSetRecursive(arr[i], steps[1:], val, createMissing) {
				changed = true
			}
		}
		return changed
	}
	if st.index < 0 || st.index >= len(arr) {
		return false
	}
	if last {
		arr[st.index] = val
		return true
	}
	return jsonSetRecursive(arr[st.index], steps[1:], val, createMissing)
}

func applyJSONRemoveOp(body string, op ModifyOp) (string, error) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return body, nil
	}
	steps, err := parseJSONModPath(op.Key)
	if err != nil {
		return body, err
	}
	var root any
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return body, nil
	}
	nextRoot, changed := jsonRemoveRecursive(root, steps)
	if !changed {
		return body, nil
	}
	out, err := marshalJSONPreserveStyle(nextRoot, body)
	if err != nil {
		return body, err
	}
	return out, nil
}

func jsonRemoveRecursive(cur any, steps []jsonPathStep) (any, bool) {
	if len(steps) == 0 || cur == nil {
		return cur, false
	}
	st := steps[0]
	last := len(steps) == 1
	if !st.isIndex {
		m, ok := cur.(map[string]any)
		if !ok {
			return cur, false
		}
		if last {
			if _, exists := m[st.key]; !exists {
				return cur, false
			}
			delete(m, st.key)
			return m, true
		}
		child, exists := m[st.key]
		if !exists {
			return cur, false
		}
		nextChild, changed := jsonRemoveRecursive(child, steps[1:])
		if changed {
			m[st.key] = nextChild
		}
		return m, changed
	}
	arr, ok := cur.([]any)
	if !ok {
		return cur, false
	}
	if st.wildcard {
		if last {
			if len(arr) == 0 {
				return arr, false
			}
			return []any{}, true
		}
		changed := false
		for i := range arr {
			nextItem, c := jsonRemoveRecursive(arr[i], steps[1:])
			if c {
				arr[i] = nextItem
				changed = true
			}
		}
		return arr, changed
	}
	if st.index < 0 || st.index >= len(arr) {
		return cur, false
	}
	if last {
		nextArr := append(arr[:st.index:st.index], arr[st.index+1:]...)
		return nextArr, true
	}
	nextItem, changed := jsonRemoveRecursive(arr[st.index], steps[1:])
	if changed {
		arr[st.index] = nextItem
	}
	return arr, changed
}

// replaceText 是「字面替换 / 正则替换」的唯一入口。
// 正则编译失败时原样返回（不半改）。
func replaceText(s string, op ModifyOp) string {
	out, _ := replaceTextErr(s, op)
	return out
}

func replaceTextErr(s string, op ModifyOp) (string, error) {
	if op.Pattern == "" {
		return s, nil
	}
	if !op.Regex {
		if op.CaseSensitive {
			return strings.ReplaceAll(s, op.Pattern, op.Replace), nil
		}
		pat := "(?i)" + regexp.QuoteMeta(op.Pattern)
		re, err := regexp.Compile(pat)
		if err != nil {
			return s, err
		}
		return re.ReplaceAllLiteralString(s, op.Replace), nil
	}
	pat := op.Pattern
	if !op.CaseSensitive {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return s, err
	}
	return re.ReplaceAllString(s, op.Replace), nil
}

// ---- 替换请求：请求行 / 头 / 体 ----

// syncFlowURLFromReq 把 req.URL 上被替换/修改后的 Path、RawPath、RawQuery 同步回 f.Path 和 f.URL。
// 兼容 req.URL 为 origin-form（Scheme/Host 为空）的场景，避免丢弃原 f.URL 中的协议与主机。
func syncFlowURLFromReq(f *Flow, req *http.Request) {
	if f == nil || req == nil || req.URL == nil {
		return
	}
	f.Path = req.URL.RequestURI()
	if req.URL.Scheme != "" && req.URL.Host != "" {
		f.URL = req.URL.String()
		return
	}
	if fu, err := url.Parse(f.URL); err == nil && fu.Scheme != "" && fu.Host != "" {
		fu.Path = req.URL.Path
		fu.RawPath = req.URL.RawPath
		fu.RawQuery = req.URL.RawQuery
		f.URL = fu.String()
		return
	}
	if f.Scheme != "" && f.Host != "" {
		f.URL = f.Scheme + "://" + f.Host + req.URL.RequestURI()
	}
}

// resolveOutboundHost 统一计算最终出站请求的 Host 头（:authority）：
// 1. 若重定向规则锁定了 Host 策略且目标主机未被断点/脚本二次改向，严格遵守该策略（PreserveHost 生效）；
// 2. 否则优先保留客户端声明的 reqHost，但当断点/脚本把目标主机改向到不同主机时对齐新目标主机。
func resolveOutboundHost(f *Flow, outReq *http.Request, reqHost, origHost string) string {
	targetHost := ""
	if outReq != nil && outReq.URL != nil {
		targetHost = strings.TrimSpace(outReq.URL.Host)
	}
	if f != nil && f.rewriteHostLocked {
		if f.rewriteTargetHost == "" || strings.EqualFold(targetHost, f.rewriteTargetHost) {
			if h := strings.TrimSpace(f.rewriteHostOverride); h != "" {
				return h
			}
		}
	}
	h := strings.TrimSpace(reqHost)
	if h == "" {
		h = strings.TrimSpace(origHost)
	}
	origTrim := strings.TrimSpace(origHost)
	if targetHost != "" && origTrim != "" && !strings.EqualFold(targetHost, origTrim) {
		// 目标主机被断点/脚本改向（非重定向 PreserveHost）：若 reqHost 仍指向旧主机则切到新主机
		if h == "" || strings.EqualFold(h, origTrim) || strings.EqualFold(stripPort(h), stripPort(origTrim)) {
			return targetHost
		}
	}
	if h != "" {
		return h
	}
	return targetHost
}

// applyReplaceLine 改请求行（method + path）。文档：替换请求支持 method 与 path。
// 空串表示该项不替换（与"替换响应"里三部分各自独立的口径一致）。
func applyReplaceLine(f *Flow, req *http.Request, method, path string) {
	if req == nil {
		return
	}
	if m := strings.TrimSpace(method); m != "" && !strings.EqualFold(m, req.Method) {
		req.Method = strings.ToUpper(m)
		f.Method = req.Method
	}
	if p := strings.TrimSpace(path); p != "" {
		if u, err := url.Parse(p); err == nil {
			if u.RawQuery != "" || strings.Contains(p, "?") {
				req.URL.RawQuery = u.RawQuery
			}
			if u.Path != "" {
				req.URL.Path = u.Path
				req.URL.RawPath = u.RawPath
			}
		}
		syncFlowURLFromReq(f, req)
	}
}

// ---- 编排：阶段顺序与优先级 ----

// rewriteRequestPhase 执行请求侧的三个阶段：**重定向 → 替换 → 修改**。
//
// 顺序依据文档 §18.1 的优先级；且**替换与修改要匹配重定向之后的新 URL**，
// 所以重定向必须先改掉 `f.URL/Host`，后面两阶段再各自重新做一次规则匹配。
// 返回值是命中并**实际执行**的规则数（用于让调用方知道"要不要重算 Content-Length"）。
func (s *Server) rewriteRequestPhase(f *Flow, req *http.Request, body *[]byte) int {
	// ：用户规则 + AI 独立规则合并成一趟，**用户在前、AI 在后**
	// （AI 规则后跑、可覆盖用户结果；总开关关闭时 aiRewriteRules 返回空）。
	return s.rewriteRequestPhaseRules(s.rulesForFlow(f), f, req, body)
}

func (s *Server) rewriteRequestPhaseRules(rules []*Rule, f *Flow, req *http.Request, body *[]byte) int {
	hits := 0

	// 阶段一：重定向。文档：一个请求最多一条 ⇒ 取列表顺序里第一条命中的。
	for _, r := range rules {
		if !isRedirectRule(r) || !ruleMatches(r, f) {
			continue
		}
		u, err := url.Parse(f.URL)
		if err != nil || u == nil {
			break
		}
		target, ok := redirectTarget(u, r.RedirectTo, r.RedirectExclude)
		if !ok {
			break
		}
		nu, err := url.Parse(target)
		if err != nil {
			break
		}
		origHostForHeader := strings.TrimSpace(req.Host)
		if origHostForHeader == "" {
			origHostForHeader = strings.TrimSpace(f.Host)
		}
		f.Scheme = nu.Scheme
		f.Host = nu.Host
		f.Path = nu.RequestURI()
		f.URL = nu.String()
		f.rewriteTargetHost = nu.Host
		f.rewriteHostLocked = true
		if !r.PreserveHost {
			req.Host = nu.Host // 默认改写 Host；勾了 Preserve host 才保留原值
			f.rewriteHostOverride = nu.Host
		} else {
			if origHostForHeader != "" {
				req.Host = origHostForHeader
			}
			f.rewriteHostOverride = origHostForHeader
		}
		req.URL = nu
		f.markInterceptor("rewrite", r.ID, interceptorNameFallback(r.Name, r.Filter, r.URLPattern), HitDirRequest)
		hits++
		break
	}

	// 阶段二：替换请求。文档：可多条，按列表顺序执行。
	for _, r := range rules {
		if !r.Enabled || r.Kind != "request" || r.Type != typeReplaceRequest || !ruleMatches(r, f) {
			continue
		}
		applyReplaceLine(f, req, r.ReqMethod, r.ReqPath)
		if rulePartOn(r.HeadersOn, r.HeadersValue) {
			replaceAllHeaders(req.Header, r.HeadersValue)
		}
		if rulePartOn(r.BodyOn, r.BodyValue) && body != nil {
			switch normBodyType(r.BodyType) {
			case bodyTypeEmpty:
				*body = nil
				f.ReqBody = ""
			case bodyTypeFile:
				// 本地文件型：读取真实文件字节（带 mtime 缓存与大小上限）；缺失或超限时跳过替换并记备注，
				// 绝不把文件路径文本作为请求正文发出。
				raw, err := readRewriteBodyFile(r.BodyValue)
				if err != nil {
					f.AddNote("文件替换请求体未应用：" + err.Error())
				} else {
					*body = raw
					f.ReqBody = string(raw)
				}
			case bodyTypeDynamic:
				// ：请求体模板，变量取的是**本次请求的原始上下文**（f 在应用前）。
				// 渲染失败不替换原请求体，只记备注。
				out, err := renderDynamicResponse(r.BodyValue, f)
				if err != nil {
					f.AddNote("动态请求未应用：" + err.Error())
				} else {
					*body = []byte(out)
					f.ReqBody = out
				}
			default:
				*body = []byte(r.BodyValue)
				f.ReqBody = r.BodyValue
			}
		}
		f.markInterceptor("rewrite", r.ID, interceptorNameFallback(r.Name, r.Filter, r.URLPattern), HitDirRequest)
		hits++
	}

	// 阶段三：修改请求。
	for _, r := range rules {
		if !r.Enabled || r.Kind != "request" || r.Type != typeModifyRequest || !ruleMatches(r, f) {
			continue
		}
		if len(r.Mods) == 0 {
			continue
		}
		qOn := modScopeOn(r.QueryOn, r.Mods, modScopeQuery)
		hOn := modScopeOn(r.HeadersOn, r.Mods, modScopeHeader)
		bOn := modScopeOn(r.BodyOn, r.Mods, modScopeBody)
		if !qOn && !hOn && !bOn {
			continue
		}
		if qOn {
			if q := applyModifyQuery(req.URL.RawQuery, r.Mods); q != req.URL.RawQuery {
				req.URL.RawQuery = q
				syncFlowURLFromReq(f, req)
			}
		}
		if hOn {
			applyModifyHeaders(req.Header, r.Mods)
		}
		if bOn && body != nil {
			if nb := applyModifyBody(string(*body), r.Mods); nb != string(*body) {
				*body = []byte(nb)
				f.ReqBody = nb
			}
		}
		f.markInterceptor("rewrite", r.ID, interceptorNameFallback(r.Name, r.Filter, r.URLPattern), HitDirRequest)
		hits++
	}
	return hits
}

// modScopeOn 判断修改类规则的某个部位（query / header / body）是否启用。
// flag 非 nil 时以显式开关为准；为 nil 时兼容旧数据：只要该部位存在至少一条启用中的操作即视为启用。
func modScopeOn(flag *bool, mods []ModifyOp, scope string) bool {
	if flag != nil {
		return *flag
	}
	for _, m := range mods {
		if (m.Enabled == nil || *m.Enabled) && m.Scope == scope {
			return true
		}
	}
	return false
}

// rewriteResponsePhase 执行响应侧的「修改响应」（替换响应仍走原有实现）。
func (s *Server) rewriteResponsePhase(f *Flow, resp *http.Response, body *[]byte) int {
	return s.rewriteResponsePhaseRules(s.rulesForFlow(f), f, resp, body)
}

func (s *Server) rewriteResponsePhaseRules(rules []*Rule, f *Flow, resp *http.Response, body *[]byte) int {
	hits := 0
	for _, r := range rules {
		if !r.Enabled || r.Kind != "response" || r.Type != typeModifyResponse || !ruleMatches(r, f) {
			continue
		}
		if len(r.Mods) == 0 {
			continue
		}
		hOn := modScopeOn(r.HeadersOn, r.Mods, modScopeHeader)
		bOn := modScopeOn(r.BodyOn, r.Mods, modScopeBody)
		if !hOn && !bOn {
			continue
		}
		if hOn && resp != nil {
			applyModifyHeaders(resp.Header, r.Mods)
			f.RespHeaders = headersToSlice(resp.Header)
		}
		if bOn && body != nil {
			if nb := applyModifyBody(string(*body), r.Mods); nb != string(*body) {
				*body = []byte(nb)
				f.RespBody = nb
			}
		}
		f.markInterceptor("rewrite", r.ID, interceptorNameFallback(r.Name, r.Filter, r.URLPattern), HitDirResponse)
		hits++
	}
	return hits
}

func isRedirectRule(r *Rule) bool {
	return r != nil && r.Enabled && r.Kind == "request" && r.Type == typeRedirect && strings.TrimSpace(r.RedirectTo) != ""
}

// replaceAllHeaders 把头表**整体替换**为预设内容（与替换响应的头处理同一语义）。
func replaceAllHeaders(h http.Header, spec string) {
	if h == nil {
		return
	}
	nh := make(http.Header, 8)
	for _, line := range strings.Split(spec, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, val, ok := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		if strings.EqualFold(name, "Content-Length") {
			continue // 自动重算，见文档 §18.1
		}
		nh.Add(name, strings.TrimSpace(val))
	}
	for k := range h {
		delete(h, k)
	}
	for k, vs := range nh {
		for _, v := range vs {
			h.Add(k, v)
		}
	}
}

// normBodyType 归一化替换体类型。历史值 `none` 与文档里的 `empty` 同义（都是"把正文清空"），
// 空值按 `text` 处理（老配置没这个字段，语义是"用 BodyValue 这段文本"）。
func normBodyType(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case bodyTypeEmpty, "none":
		return bodyTypeEmpty
	case bodyTypeFile:
		return bodyTypeFile
	case bodyTypeDynamic:
		// 只有「替换响应」的响应体会用到；请求侧若误存该值，按文本兜底（见 applyReplaceRequest）。
		return bodyTypeDynamic
	default:
		return bodyTypeText
	}
}

// hasBodyOp 报告一组修改操作里有没有"改正文"的（用于决定要不要整读正文）。
func hasBodyOp(mods []ModifyOp) bool {
	for _, m := range mods {
		if m.on() && m.Scope == modScopeBody {
			return true
		}
	}
	return false
}

// describeModOp 把一条修改操作渲染成一行简明摘要，供规则列表与日志复用。
func describeModOp(op ModifyOp) string {
	switch op.Scope {
	case modScopeQuery:
		switch op.Action {
		case modActSet:
			return fmt.Sprintf("设置参数 %s=%s", op.Key, op.Value)
		case modActReplace:
			if op.Key != "" {
				return fmt.Sprintf("替换参数 %s: %s -> %s", op.Key, op.Pattern, op.Replace)
			}
			return fmt.Sprintf("替换参数 %s -> %s", op.Pattern, op.Replace)
		case modActRemove:
			if op.Value != "" {
				return fmt.Sprintf("删除参数 %s=%s", op.Key, op.Value)
			}
			return fmt.Sprintf("删除参数 %s", op.Key)
		}
	case modScopeHeader:
		switch op.Action {
		case modActSet:
			return fmt.Sprintf("设置头部 %s: %s", op.Key, op.Value)
		case modActReplace:
			return fmt.Sprintf("替换头部 %s: %s -> %s", op.Key, op.Pattern, op.Replace)
		case modActRemove:
			if op.Value != "" {
				return fmt.Sprintf("删除头部 %s: %s", op.Key, op.Value)
			}
			return fmt.Sprintf("删除头部 %s", op.Key)
		}
	case modScopeBody:
		switch op.Action {
		case modActJSONSet:
			return fmt.Sprintf("JSON %s = %s", op.Key, op.Value)
		case modActJSONRemove:
			return fmt.Sprintf("删除 JSON %s", op.Key)
		case modActTextReplace:
			return fmt.Sprintf("替换正文 %s -> %s", op.Pattern, op.Replace)
		case modActFormSet:
			return fmt.Sprintf("表单字段 %s=%s", op.Key, op.Value)
		case modActFormReplace:
			if op.Key != "" {
				return fmt.Sprintf("替换表单 %s: %s -> %s", op.Key, op.Pattern, op.Replace)
			}
			return fmt.Sprintf("替换表单 %s -> %s", op.Pattern, op.Replace)
		case modActFormRemove:
			if op.Value != "" {
				return fmt.Sprintf("删除表单 %s=%s", op.Key, op.Value)
			}
			return fmt.Sprintf("删除表单 %s", op.Key)
		case modActFormJSONSet:
			return fmt.Sprintf("表单[%s] JSON %s = %s", op.Field, op.Key, op.Value)
		case modActFormJSONRemove:
			return fmt.Sprintf("删除表单[%s] JSON %s", op.Field, op.Key)
		}
	}
	return fmt.Sprintf("%s/%s", op.Scope, op.Action)
}
