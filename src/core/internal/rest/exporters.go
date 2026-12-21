package rest

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"qing/core/internal/i18n"
)

// CurlExportOptions 控制 cURL 生成选项。
type CurlExportOptions struct {
	Multiline   bool   `json:"multiline"`
	LongFlags   bool   `json:"longFlags"`
	Shell       string `json:"shell"` // bash|cmd|powershell
	SingleQuote bool   `json:"singleQuote"`
	WithProxy   bool   `json:"withProxy"`
	ResolveEnv  bool   `json:"resolveEnv"`
}

// ExportCurl 将 APIItem 导出为可执行 cURL 命令。
func ExportCurl(item APIItem, opt CurlExportOptions, vars map[string]string, proxyPort int) string {
	rv := func(s string) string {
		if opt.ResolveEnv {
			return ResolveVars(s, vars, proxyPort)
		}
		return s
	}
	q := func(s string) string {
		switch strings.ToLower(opt.Shell) {
		case "cmd":
			return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
		case "powershell":
			return `'` + strings.ReplaceAll(s, `'`, `''`) + `'`
		default:
			if opt.SingleQuote || !strings.Contains(s, "'") {
				return `'` + strings.ReplaceAll(s, `'`, `'\''`) + `'`
			}
			return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
		}
	}
	flag := func(short, long string) string {
		if opt.LongFlags {
			return long
		}
		return short
	}

	method := strings.ToUpper(nonEmpty(rv(item.Method), "GET"))
	base := rv(item.URL.Base)
	var query []KVItem
	for _, it := range item.URL.Query {
		if !it.Disabled && it.Key != "" {
			query = append(query, KVItem{Key: rv(it.Key), Value: rv(it.Value)})
		}
	}
	fullURL := base
	if u, err := url.Parse(base); err == nil {
		fullURL = assembleURL(u, query, rv(item.URL.Fragment), item.Settings.OmitEqualSign)
	}

	var parts []string
	parts = append(parts, "curl", flag("-X", "--request")+" "+method, q(fullURL))

	for _, h := range item.Headers {
		if h.Disabled || h.Internal || strings.TrimSpace(h.Key) == "" {
			continue
		}
		parts = append(parts, flag("-H", "--header")+" "+q(rv(h.Key)+": "+rv(h.Value)))
	}

	switch item.Body.Mode {
	case "text", "json", "xml", "raw":
		if item.Body.Text != "" {
			parts = append(parts, flag("-d", "--data-raw")+" "+q(rv(item.Body.Text)))
		}
	case "urlencode":
		vals := url.Values{}
		for _, kv := range item.Body.Urlencodes {
			if !kv.Disabled && kv.Key != "" {
				vals.Add(rv(kv.Key), rv(kv.Value))
			}
		}
		if enc := vals.Encode(); enc != "" {
			parts = append(parts, flag("-d", "--data-urlencode")+" "+q(enc))
		}
	case "multipart":
		for _, p := range item.Body.Multiparts {
			if p.Disabled || p.Name == "" {
				continue
			}
			if p.Type == 2 {
				parts = append(parts, flag("-F", "--form")+" "+q(rv(p.Name)+"=@"+nonEmpty(p.Payload, p.FileName)))
			} else {
				parts = append(parts, flag("-F", "--form")+" "+q(rv(p.Name)+"="+rv(p.Payload)))
			}
		}
	case "binary":
		if item.Body.Path != "" {
			parts = append(parts, "--data-binary "+q("@"+item.Body.Path))
		}
	}

	if opt.WithProxy && item.Settings.Proxy.Type == "custom" && item.Settings.Proxy.Value != "" {
		parts = append(parts, flag("-x", "--proxy")+" "+q(item.Settings.Proxy.Value))
	}

	if !opt.Multiline {
		return strings.Join(parts, " ")
	}
	cont := " \\"
	switch strings.ToLower(opt.Shell) {
	case "cmd":
		cont = " ^"
	case "powershell":
		cont = " `"
	}
	return strings.Join(parts, cont+"\n  ")
}

// ExportCollectionJSON 导出为 qing 原生 JSON 或 Postman Collection v2.1 JSON。
func ExportCollectionJSON(format string, cols []*CollectionNode) (string, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "postman":
		if len(cols) == 0 {
			return "{}", nil
		}
		c := cols[0]
		out := map[string]interface{}{
			"info": map[string]interface{}{
				"_postman_id": c.ID,
				"name":        c.Name,
				"description": c.Documentation.Content,
				"schema":      "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
			},
			"item": toPostmanItems(c.Items),
		}
		b, err := json.MarshalIndent(out, "", "  ")
		return string(b), err
	default:
		b, err := json.MarshalIndent(cols, "", "  ")
		return string(b), err
	}
}

// CountCollectionWSNodes 统计集合树中 WebSocket 节点的数量（用于 Postman 导出跳过提示）。
func CountCollectionWSNodes(cols []*CollectionNode) int {
	n := 0
	var walk func(nodes []*CollectionNode)
	walk = func(nodes []*CollectionNode) {
		for _, node := range nodes {
			if node == nil {
				continue
			}
			if node.Type == "ws" {
				n++
				continue
			}
			if len(node.Items) > 0 {
				walk(node.Items)
			}
		}
	}
	walk(cols)
	return n
}

func toPostmanItems(nodes []*CollectionNode) []interface{} {
	var out []interface{}
	for _, n := range nodes {
		if n == nil || n.Type == "ws" {
			continue
		}
		if n.Type == "api" && n.API != nil {
			hdrs := make([]map[string]interface{}, 0)
			for _, h := range n.API.Headers {
				if h.Internal {
					continue
				}
				hdrs = append(hdrs, map[string]interface{}{
					"key":      h.Key,
					"value":    h.Value,
					"disabled": h.Disabled,
				})
			}
			qList := make([]map[string]interface{}, 0)
			for _, q := range n.API.URL.Query {
				qList = append(qList, map[string]interface{}{
					"key":      q.Key,
					"value":    q.Value,
					"disabled": q.Disabled,
				})
			}
			req := map[string]interface{}{
				"method": n.API.Method,
				"header": hdrs,
				"url": map[string]interface{}{
					"raw":   buildDisplayURL(n.API.URL),
					"query": qList,
				},
			}
			if n.API.Body.Mode != "" && n.API.Body.Mode != "none" {
				req["body"] = map[string]interface{}{
					"mode": "raw",
					"raw":  n.API.Body.Text,
				}
			}
			out = append(out, map[string]interface{}{
				"name":    n.Name,
				"request": req,
			})
		} else {
			out = append(out, map[string]interface{}{
				"name": n.Name,
				"item": toPostmanItems(n.Items),
			})
		}
	}
	return out
}

// ExportCollectionMarkdown 生成集合接口文档 Markdown（按当前生效语言）。
func ExportCollectionMarkdown(c *CollectionNode) string {
	return ExportCollectionMarkdownLocale(c, i18n.ActiveLocale())
}

// ExportCollectionMarkdownLocale 按指定语言生成集合接口文档 Markdown。
func ExportCollectionMarkdownLocale(c *CollectionNode, locale string) string {
	if c == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("# " + c.Name + "\n\n")
	if c.Documentation.Content != "" {
		sb.WriteString(c.Documentation.Content + "\n\n")
	}
	var walk func(nodes []*CollectionNode, level int)
	walk = func(nodes []*CollectionNode, level int) {
		for _, n := range nodes {
			if n.Type == "ws" && n.WS != nil {
				sb.WriteString(fmt.Sprintf("%s %s `WS %s`\n\n", strings.Repeat("#", level), n.Name, buildDisplayURL(n.WS.URL)))
				if len(n.WS.Subprotocols) > 0 {
					sb.WriteString(i18n.T(locale, i18n.KeyCoreRestWsMdSubproto) + strings.Join(n.WS.Subprotocols, ", ") + "\n\n")
				}
				if len(n.WS.URL.Query) > 0 {
					sb.WriteString(i18n.T(locale, i18n.KeyCoreRestMdQueryHdr))
					for _, q := range n.WS.URL.Query {
						sb.WriteString(fmt.Sprintf("| %s | %s | %s |\n", q.Key, q.Value, q.Desc))
					}
					sb.WriteString("\n")
				}
				if len(n.WS.Headers) > 0 {
					sb.WriteString(i18n.T(locale, i18n.KeyCoreRestMdHeadersHdr))
					for _, h := range n.WS.Headers {
						if !h.Internal {
							sb.WriteString(fmt.Sprintf("| %s | %s |\n", h.Key, h.Value))
						}
					}
					sb.WriteString("\n")
				}
				if len(n.WS.Presets) > 0 {
					sb.WriteString(i18n.T(locale, i18n.KeyCoreRestWsMdPresets))
					for _, p := range n.WS.Presets {
						sb.WriteString(fmt.Sprintf("- **%s** (`%s`): `%s`\n", p.Name, p.Mode, strings.ReplaceAll(p.Payload, "\n", " ")))
					}
					sb.WriteString("\n")
				}
			} else if n.Type == "api" && n.API != nil {
				sb.WriteString(fmt.Sprintf("%s %s `%s`\n\n", strings.Repeat("#", level), n.Name, n.API.Method+" "+buildDisplayURL(n.API.URL)))
				if n.API.Documentation.Content != "" {
					sb.WriteString(n.API.Documentation.Content + "\n\n")
				}
				if len(n.API.URL.Query) > 0 {
					sb.WriteString(i18n.T(locale, i18n.KeyCoreRestMdQueryHdr))
					for _, q := range n.API.URL.Query {
						sb.WriteString(fmt.Sprintf("| %s | %s | %s |\n", q.Key, q.Value, q.Desc))
					}
					sb.WriteString("\n")
				}
				if len(n.API.Headers) > 0 {
					sb.WriteString(i18n.T(locale, i18n.KeyCoreRestMdHeadersHdr))
					for _, h := range n.API.Headers {
						if !h.Internal {
							sb.WriteString(fmt.Sprintf("| %s | %s |\n", h.Key, h.Value))
						}
					}
					sb.WriteString("\n")
				}
				if n.API.Body.Text != "" {
					sb.WriteString(i18n.T(locale, i18n.KeyCoreRestMdBodyHdr, "mode", n.API.Body.Mode) + "\n\n```\n" + n.API.Body.Text + "\n```\n\n")
				}
			} else {
				sb.WriteString(fmt.Sprintf("%s %s\n\n", strings.Repeat("#", level), n.Name))
				walk(n.Items, level+1)
			}
		}
	}
	walk(c.Items, 2)
	return sb.String()
}
