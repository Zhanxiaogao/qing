package proxy

// 动态响应模板。
//
// 场景：重写规则（替换请求 / 替换响应）的正文类型选「动态请求 / 动态响应」后，
// BodyValue 是一段 JSON 模板，其中的 {{req.xxx}} 占位符在改写生效前从**本次请求**
// 取值填入（请求侧取的是改写前的原始请求）。
//
// 设计边界：
// - 用在「替换请求」和「替换响应」的正文类型里（动态请求 / 动态响应）；
// - 模板必须是合法 JSON（渲染后也用 json.Valid 复核）；
// - 变量取不到 / 解析失败 / 渲染后不是 JSON ⇒ 不替换正文，原样放行 + 记备注；
// - 变量语法：{{req.data.order_no}}、{{req.data.order_no | list}}；
// `| list` 把标量包成 JSON 数组、数组原样，保证单号一个或多个都是 ["ORD..."]。
//
// 支持的请求上下文见 reqContext.lookup；解析口径与抓包工具的「接口摘要」一致：
// form / multipart / JSON 都能取到 data，multipart 的 data 会自动做 JSON 解析。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// dynamicPlaceholder 匹配 {{ ... }}；不允许嵌套花括号，避免把 JSON 对象吞进去。
var dynamicPlaceholder = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// renderDynamicResponse 渲染响应体模板。返回的字符串保证是合法 JSON。
func renderDynamicResponse(template string, f *Flow) (string, error) {
	if strings.TrimSpace(template) == "" {
		return "", fmt.Errorf("模板为空")
	}
	ctx := newReqContext(f)
	var renderErr error
	out := dynamicPlaceholder.ReplaceAllStringFunc(template, func(m string) string {
		if renderErr != nil {
			return m
		}
		expr := dynamicPlaceholder.FindStringSubmatch(m)[1]
		v, err := ctx.renderExpr(expr)
		if err != nil {
			renderErr = err
			return m
		}
		return v
	})
	if renderErr != nil {
		return "", renderErr
	}
	if !json.Valid([]byte(out)) {
		return "", fmt.Errorf("渲染结果不是合法 JSON")
	}
	return out, nil
}

// reqContext 是一次请求的可引用上下文。map 一律用 map[string]any，
// 这样路径解析只认两种容器（map / 数组），规则简单、行为可预期。
type reqContext struct {
	method  string
	url     string
	path    string
	body    string
	query   map[string]any
	headers map[string]any
	json    any
	form    map[string]any
	data    any
}

func newReqContext(f *Flow) *reqContext {
	if f == nil {
		return &reqContext{}
	}
	c := &reqContext{
		method:  f.Method,
		url:     f.URL,
		path:    f.Path,
		body:    f.ReqBody,
		query:   map[string]any{},
		headers: map[string]any{},
		form:    map[string]any{},
	}

	for _, h := range f.ReqHeaders {
		if len(h) != 2 {
			continue
		}
		name := strings.ToLower(strings.TrimSpace(h[0]))
		if name == "" {
			continue
		}
		if _, exists := c.headers[name]; !exists {
			c.headers[name] = h[1]
		}
	}

	if u, err := url.Parse(requestURLOrPath(f.URL, f.Path)); err == nil {
		c.path = u.Path // path 永远不带 query；query 走 req.query.*
		for k, vs := range u.Query() {
			if len(vs) == 1 {
				c.query[k] = vs[0]
			} else if len(vs) > 1 {
				c.query[k] = vs
			}
		}
	}

	ct := ""
	if v, ok := c.headers["content-type"].(string); ok {
		ct = v
	}
	mediaType, params, _ := mime.ParseMediaType(ct)
	mediaType = strings.ToLower(mediaType)
	if mediaType == "" {
		// 个别客户端不带 Content-Type：按正文形态兜底。
		t := strings.TrimSpace(c.body)
		if strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[") {
			mediaType = "application/json"
		}
	}

	switch mediaType {
	case "application/json", "text/json":
		c.json = parseMaybeJSON(c.body)
	case "application/x-www-form-urlencoded":
		if vals, err := url.ParseQuery(c.body); err == nil {
			for k, vs := range vals {
				if len(vs) == 1 {
					c.form[k] = vs[0]
				} else if len(vs) > 1 {
					c.form[k] = vs
				}
			}
		}
	case "multipart/form-data":
		if bd := params["boundary"]; bd != "" {
			c.form = parseMultipartFields(c.body, bd)
		}
	}

	// data：form/multipart 取字段 data；JSON 取根对象的 data；再做一次 JSON 解析。
	if v, ok := c.form["data"]; ok {
		if s, isStr := v.(string); isStr {
			c.data = parseMaybeJSON(s)
		} else {
			c.data = v
		}
	} else if root, ok := c.json.(map[string]any); ok {
		if v, exists := root["data"]; exists {
			if s, isStr := v.(string); isStr {
				c.data = parseMaybeJSON(s)
			} else {
				c.data = v
			}
		}
	}
	return c
}

func requestURLOrPath(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

// parseMaybeJSON：能解析成 JSON 就返回解析后的值，否则原样返回字符串。
func parseMaybeJSON(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var v any
	if json.Unmarshal([]byte(s), &v) == nil {
		return v
	}
	return s
}

// parseMultipartFields 只收文本字段（有 filename 的文件字段跳过，避免把图片读进内存）。
func parseMultipartFields(body, boundary string) map[string]any {
	out := map[string]any{}
	mr := multipart.NewReader(strings.NewReader(body), boundary)
	for {
		part, err := mr.NextPart()
		if err == io.EOF || err != nil {
			break
		}
		if part.FileName() != "" {
			_ = part.Close()
			continue
		}
		name := part.FormName()
		if name == "" {
			_ = part.Close()
			continue
		}
		const maxField = 1 << 20 // 单字段最多 1MB，够放 data / token 这类文本
		b, _ := io.ReadAll(io.LimitReader(part, maxField))
		_ = part.Close()
		if _, exists := out[name]; !exists {
			out[name] = string(b)
		}
	}
	return out
}

func (c *reqContext) renderExpr(expr string) (string, error) {
	path := strings.TrimSpace(expr)
	helper := ""
	if i := strings.Index(path, "|"); i >= 0 {
		helper = strings.TrimSpace(path[i+1:])
		path = strings.TrimSpace(path[:i])
	}
	if helper != "" && helper != "list" {
		return "", fmt.Errorf("不支持的修饰符 %q（只支持 | list）", helper)
	}
	v, err := c.lookup(path)
	if err != nil {
		return "", err
	}
	if helper == "list" {
		switch vv := v.(type) {
		case []any, []string:
			// 已经是数组，原样输出
		case string:
			// 真实接口里多单号常用「逗号分隔字符串」（如 order_nos="A,B,C"）。
			// | list 对字符串统一按逗号拆开：单值 → 单元素数组，多值 → 多元素数组。
			v = splitListString(vv)
		default:
			v = []any{v}
		}
	}
	if s, ok := v.(string); ok && helper == "" {
		// 字符串默认按「放在 JSON 引号内」处理：转义但不加外层引号。
		b, err := marshalJSON(s)
		if err != nil {
			return "", err
		}
		return strings.TrimSuffix(strings.TrimPrefix(b, `"`), `"`), nil
	}
	return marshalJSON(v)
}

func (c *reqContext) lookup(expr string) (any, error) {
	if !strings.HasPrefix(expr, "req.") {
		return nil, fmt.Errorf("变量必须以 req. 开头：%s", expr)
	}
	rest := strings.TrimPrefix(expr, "req.")
	switch rest {
	case "method":
		return c.method, nil
	case "url":
		return c.url, nil
	case "path":
		return c.path, nil
	case "body":
		return c.body, nil
	case "json":
		return c.json, nil
	case "data":
		return c.data, nil
	}
	switch {
	case strings.HasPrefix(rest, "query."):
		return lookupPath(c.query, strings.TrimPrefix(rest, "query."), expr)
	case strings.HasPrefix(rest, "headers."):
		name := strings.ToLower(strings.TrimPrefix(rest, "headers."))
		v, ok := c.headers[name]
		if !ok {
			return nil, fmt.Errorf("变量 %s 不存在（请求头 %s 未提供）", expr, name)
		}
		return v, nil
	case strings.HasPrefix(rest, "form."):
		return lookupPath(c.form, strings.TrimPrefix(rest, "form."), expr)
	case strings.HasPrefix(rest, "json."):
		return lookupPath(c.json, strings.TrimPrefix(rest, "json."), expr)
	case strings.HasPrefix(rest, "data."):
		return lookupPath(c.data, strings.TrimPrefix(rest, "data."), expr)
	}
	return nil, fmt.Errorf("不支持的变量：%s", expr)
}

// splitPath 把 a.b[0].c 拆成 [a b [0] c]。
func splitPath(p string) ([]string, error) {
	var out []string
	var cur strings.Builder
	lastIndex := false
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case '.':
			if cur.Len() == 0 {
				// `list[0].x`：索引后面允许跟点；连续两个点仍然报错。
				if lastIndex {
					lastIndex = false
					continue
				}
				return nil, fmt.Errorf("路径有空段：%s", p)
			}
			out = append(out, cur.String())
			cur.Reset()
			lastIndex = false
		case '[':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			j := strings.IndexByte(p[i:], ']')
			if j < 0 {
				return nil, fmt.Errorf("路径括号未闭合：%s", p)
			}
			idx := strings.TrimSpace(p[i+1 : i+j])
			if idx == "" {
				return nil, fmt.Errorf("路径索引为空：%s", p)
			}
			out = append(out, "["+idx+"]")
			i += j
			lastIndex = true
		case ']':
			return nil, fmt.Errorf("路径括号不匹配：%s", p)
		default:
			if lastIndex {
				return nil, fmt.Errorf("数组索引后缺少 .：%s", p)
			}
			cur.WriteByte(p[i])
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("路径为空")
	}
	return out, nil
}

func lookupPath(root any, path, expr string) (any, error) {
	segs, err := splitPath(path)
	if err != nil {
		return nil, err
	}
	cur := root
	for _, seg := range segs {
		if cur == nil {
			return nil, fmt.Errorf("变量 %s 不存在（上级字段为空）", expr)
		}
		if strings.HasPrefix(seg, "[") {
			idx, err := strconv.Atoi(seg[1 : len(seg)-1])
			if err != nil || idx < 0 {
				return nil, fmt.Errorf("变量 %s 的数组下标非法", expr)
			}
			switch arr := cur.(type) {
			case []any:
				if idx >= len(arr) {
					return nil, fmt.Errorf("变量 %s 的数组下标越界", expr)
				}
				cur = arr[idx]
			case []string:
				if idx >= len(arr) {
					return nil, fmt.Errorf("变量 %s 的数组下标越界", expr)
				}
				cur = arr[idx]
			default:
				return nil, fmt.Errorf("变量 %s 不是数组，不能用 [%d]", expr, idx)
			}
			continue
		}
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("变量 %s 不存在（%s 不是对象）", expr, seg)
		}
		v, ok := m[seg]
		if !ok {
			return nil, fmt.Errorf("变量 %s 不存在（缺少字段 %s）", expr, seg)
		}
		cur = v
	}
	return cur, nil
}

// splitListString 把「逗号分隔的字符串」拆成数组（英文/中文逗号都认，空项丢弃）。
// 单值不含逗号时返回单元素数组；空串返回空数组。
func splitListString(s string) []any {
	s = strings.TrimSpace(s)
	if s == "" {
		return []any{}
	}
	if !strings.ContainsAny(s, ",，") {
		return []any{s}
	}
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '，' })
	out := make([]any, 0, len(fields))
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func marshalJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", fmt.Errorf("序列化失败：%v", err)
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}
