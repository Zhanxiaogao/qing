package ai

// P2：联网工具（web_fetch / web_search）。
//
// 出站策略与 LLM 调用一致：**直连（Proxy: nil）**，不经 qing 自身代理（SPEC §6.5）。
// 二者都是只读工具（Mutating=false）⇒ 不触发审批。
//
// `web_search` 的搜索源**可配置**（`Config.SearchURL`，模板含 `{q}`）：
// 搜索源的可达性因网络而异（本机实测 DuckDuckGo/Google 超时、Bing/Baidu 可达），
// 写死任何一个都会在某些网络下失效 ⇒ 做成配置 + 内置兜底链：
//
// 配置的模板 → Bing(cn) → DuckDuckGo(html)
//
// 解析也是多套（Bing / DuckDuckGo / 通用锚点兜底），换源不必改代码。

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// DefaultSearchURL 是内置默认搜索地址（模板，含 `{q}`）。
// 选 Bing 而不是 DuckDuckGo：本机实测 Bing 可达而 DDG 超时。
const DefaultSearchURL = "https://cn.bing.com/search?q={q}"

// fallbackSearchURLs 是「配置的地址失败时」依次尝试的内置地址。
func fallbackSearchURLs() []string {
	return []string{
		DefaultSearchURL,
		"https://www.bing.com/search?q={q}",
		"https://html.duckduckgo.com/html/?q={q}",
		"https://lite.duckduckgo.com/lite/?q={q}",
	}
}

// WebTools 返回联网工具集。
// searchURL 空则用内置默认；provider+searchKey 配了就走官方 API（失败再回落抓取链）。
func WebTools(searchURL, provider, searchKey string) []Tool {
	client := &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{Proxy: nil},
	}
	rawSearchURL := strings.TrimSpace(searchURL)
	searchTpl := rawSearchURL
	if searchTpl == "" {
		searchTpl = DefaultSearchURL
	}
	providerID := strings.TrimSpace(provider)
	if providerID != "" && !ValidSearchProvider(providerID) {
		providerID = ""
	}
	return []Tool{
		{
			Name:        "web_fetch",
			Description: "抓取一个 URL 的内容（HTML 会去掉标签变成纯文本）。用于读文档、接口返回等。",
			Parameters: objSchema(map[string]any{
				"url":      strParam("要抓取的完整 URL（http/https）"),
				"maxBytes": numParam("最多读取字节数（可选，默认 262144，上限 1048576）"),
			}, "url"),
			Run: func(ctx context.Context, args json.RawMessage) (string, error) {
				var in struct {
					URL      string `json:"url"`
					MaxBytes int    `json:"maxBytes"`
				}
				if err := json.Unmarshal(args, &in); err != nil {
					return "", err
				}
				raw := strings.TrimSpace(in.URL)
				if raw == "" {
					return "", fmt.Errorf("url 不能为空")
				}
				if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
					return "", fmt.Errorf("只支持 http/https URL")
				}
				limit := in.MaxBytes
				if limit <= 0 {
					limit = 256 * 1024
				}
				if limit > 1<<20 {
					limit = 1 << 20
				}
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
				if err != nil {
					return "", err
				}
				req.Header.Set("User-Agent", browserUA)
				resp, err := client.Do(req)
				if err != nil {
					return "", err
				}
				defer resp.Body.Close()
				body, err := io.ReadAll(io.LimitReader(resp.Body, int64(limit)))
				if err != nil {
					return "", err
				}
				ct := resp.Header.Get("Content-Type")
				text := string(body)
				if strings.Contains(strings.ToLower(ct), "html") {
					text = htmlToText(text)
				} else {
					text = strings.ToValidUTF8(text, "\uFFFD")
				}
				return fmt.Sprintf("HTTP %d · %s · %d 字节\n\n%s", resp.StatusCode, ct, len(body), text), nil
			},
		},
		{
			Name:        "web_search",
			Description: "搜索网页，返回标题 / 链接 / 摘要列表（需要能访问互联网；搜索源可在 设置 → AI 里配置）。",
			Parameters: objSchema(map[string]any{
				"query": strParam("搜索关键词"),
				"limit": numParam("最多返回条数（可选，默认 8）"),
			}, "query"),
			Run: func(ctx context.Context, args json.RawMessage) (string, error) {
				var in struct {
					Query string `json:"query"`
					Limit int    `json:"limit"`
				}
				if err := json.Unmarshal(args, &in); err != nil {
					return "", err
				}
				q := strings.TrimSpace(in.Query)
				if q == "" {
					return "", fmt.Errorf("query 不能为空")
				}
				if in.Limit <= 0 {
					in.Limit = 8
				}
				var lastProviderErr error
				// ① 配了「官方 API 搜索源」（provider + Key）就先走它。
				// 端点可用 searchUrl 覆盖（自建/代理），含 {q} 时按模板展开。
				if providerID != "" && strings.TrimSpace(searchKey) != "" {
					hits, perr := ProviderSearch(ctx, client, providerID, searchKey, q, in.Limit, rawSearchURL)
					if perr == nil && len(hits) > 0 {
						return formatHits(q, hits, providerID), nil
					}
					lastProviderErr = perr
				}
				// ② 回落：网页抓取链（配置的 → Bing(cn) → Bing(www) → DuckDuckGo）。
				templates := append([]string{searchTpl}, fallbackSearchURLs()...)
				seen := map[string]bool{}
				var lastErr error
				for _, tpl := range templates {
					ep := expandSearchURL(tpl, q)
					if ep == "" || seen[ep] {
						continue
					}
					seen[ep] = true
					req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
					if err != nil {
						lastErr = err
						continue
					}
					req.Header.Set("User-Agent", browserUA)
					req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
					resp, err := client.Do(req)
					if err != nil {
						lastErr = err
						continue
					}
					body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
					resp.Body.Close()
					if resp.StatusCode < 200 || resp.StatusCode >= 300 {
						lastErr = fmt.Errorf("%s 返回 %d", hostOf(ep), resp.StatusCode)
						continue
					}
					hits := parseSearchResults(string(body), in.Limit)
					if len(hits) == 0 {
						lastErr = fmt.Errorf("%s 没解析到结果", hostOf(ep))
						continue
					}
					return formatHits(q, hits, hostOf(ep)), nil
				}
				hint := ""
				if lastProviderErr != nil {
					hint = fmt.Sprintf("（官方搜索源 %s 也失败了: %v）", providerID, lastProviderErr)
				}
				return "", fmt.Errorf("搜索失败%s：抓取链各源都不可达或解析为空（最后错误: %v）；可在 设置 → AI 里配搜索源/地址，或改用 web_fetch 抓具体 URL", hint, lastErr)
			},
		},
	}
}

const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

// expandSearchURL 把模板里的 `{q}` 换成 URL 编码后的关键词；没有 `{q}` 就补 `?q=`。
func expandSearchURL(tpl, q string) string {
	tpl = strings.TrimSpace(tpl)
	if tpl == "" {
		return ""
	}
	enc := url.QueryEscape(q)
	if strings.Contains(tpl, "{q}") {
		return strings.ReplaceAll(tpl, "{q}", enc)
	}
	sep := "?"
	if strings.Contains(tpl, "?") {
		sep = "&"
	}
	return tpl + sep + "q=" + enc
}

// formatHits 把命中列表渲染成模型看的文本（抓取链与官方 API 共用同一格式）。
func formatHits(query string, hits []searchHit, source string) string {
	var b strings.Builder
	for i, h := range hits {
		fmt.Fprintf(&b, "%d. %s\n   %s\n", i+1, h.title, h.link)
		if h.snippet != "" {
			fmt.Fprintf(&b, "   %s\n", h.snippet)
		}
	}
	return fmt.Sprintf("「%s」共 %d 条（来源 %s）:\n%s", query, len(hits), source, b.String())
}

func hostOf(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return u.Host
	}
	return raw
}

type searchHit struct{ title, link, snippet string }

var (
	reResultA  = regexp.MustCompile(`(?is)<a[^>]*class="result__a"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	reSnippet  = regexp.MustCompile(`(?is)class="result__snippet"[^>]*>(.*?)</(?:a|td|div)>`)
	reLiteLink = regexp.MustCompile(`(?is)<a[^>]*class="result-link"[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	reTag      = regexp.MustCompile(`(?is)<[^>]+>`)
	// ⚠ Go 的 regexp 是 RE2：**不支持反向引用**（`\1`）⇒ script/style 只能各写一条。
	reScript     = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reStyle      = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reSpaces     = regexp.MustCompile(`[ \t\x{00a0}]+`)
	reBlankLines = regexp.MustCompile(`\n{3,}`)

	// Bing：<li class="b_algo"> 里第一条 <h2><a href="…">标题</a></h2> + 第一个 <p> 摘要
	reBingAnchor  = regexp.MustCompile(`(?is)<h2[^>]*>\s*<a[^>]*href="([^"]+)"[^>]*>(.*?)</a>`)
	reBingSnippet = regexp.MustCompile(`(?is)<p[^>]*>(.*?)</p>`)
	// 通用兜底：任何 http(s) 锚点（换源时至少能拿到链接）
	reAnyAnchor = regexp.MustCompile(`(?is)<a[^>]*href="(https?://[^"]+)"[^>]*>(.*?)</a>`)
	// 通用兜底时要跳过的「搜索引擎自身域名」
	reSearchHostSkip = regexp.MustCompile(`(?i)(bing\.com|baidu\.com|duckduckgo\.com|microsoft\.com|msn\.com)/?$`)
)

// parseSearchResults 依次尝试 Bing / DuckDuckGo / 通用锚点。
func parseSearchResults(html string, limit int) []searchHit {
	if hits := parseBing(html, limit); len(hits) > 0 {
		return hits
	}
	if hits := parseDDG(html, limit); len(hits) > 0 {
		return hits
	}
	return parseAnyAnchors(html, limit)
}

// parseBing 解析 Bing 搜索结果页。
func parseBing(html string, limit int) []searchHit {
	chunks := strings.Split(html, `class="b_algo"`)
	if len(chunks) < 2 {
		return nil
	}
	var hits []searchHit
	for _, ch := range chunks[1:] {
		if len(hits) >= limit {
			break
		}
		// 只在这一条结果的范围里找标题与摘要（切成 ~8KB 免得吃到下一条）
		part := ch
		if len(part) > 8192 {
			part = part[:8192]
		}
		a := reBingAnchor.FindStringSubmatch(part)
		if a == nil {
			continue
		}
		link := strings.TrimSpace(a[1])
		title := strings.TrimSpace(htmlToText(a[2]))
		if link == "" || title == "" || !strings.HasPrefix(link, "http") {
			continue
		}
		hit := searchHit{title: title, link: link}
		if s := reBingSnippet.FindStringSubmatch(part); s != nil {
			hit.snippet = strings.TrimSpace(htmlToText(s[1]))
		}
		hits = append(hits, hit)
	}
	return hits
}

// parseDDG 从 DuckDuckGo 的 HTML 结果页里抽出「标题/链接/摘要」。
func parseDDG(html string, limit int) []searchHit {
	var hits []searchHit
	collect := func(re *regexp.Regexp) {
		for _, m := range re.FindAllStringSubmatch(html, -1) {
			link := unwrapDDG(m[1])
			title := strings.TrimSpace(htmlToText(m[2]))
			if link == "" || title == "" {
				continue
			}
			if strings.HasPrefix(link, "https://duckduckgo.com/") {
				continue
			}
			hits = append(hits, searchHit{title: title, link: link})
		}
	}
	collect(reResultA)
	if len(hits) == 0 {
		collect(reLiteLink)
	}
	for i, s := range reSnippet.FindAllStringSubmatch(html, -1) {
		if i < len(hits) {
			hits[i].snippet = strings.TrimSpace(htmlToText(s[1]))
		}
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

// parseAnyAnchors 是「未知搜索源」的兜底：抓所有 http(s) 锚点当结果。
func parseAnyAnchors(html string, limit int) []searchHit {
	var hits []searchHit
	seen := map[string]bool{}
	skipHost := reSearchHostSkip
	for _, m := range reAnyAnchor.FindAllStringSubmatch(html, -1) {
		if len(hits) >= limit {
			break
		}
		link := strings.TrimSpace(m[1])
		title := strings.TrimSpace(htmlToText(m[2]))
		if len([]rune(title)) < 4 || seen[link] {
			continue
		}
		if skipHost.MatchString(link) {
			continue
		}
		seen[link] = true
		hits = append(hits, searchHit{title: title, link: link})
	}
	return hits
}

// unwrapDDG 解掉 DDG 的跳转包装（//duckduckgo.com/l/?uddg=<encoded>）。
func unwrapDDG(href string) string {
	href = strings.TrimSpace(href)
	if strings.HasPrefix(href, "//") {
		href = "https:" + href
	}
	if i := strings.Index(href, "uddg="); i >= 0 {
		enc := href[i+len("uddg="):]
		if j := strings.IndexByte(enc, '&'); j >= 0 {
			enc = enc[:j]
		}
		if dec, err := url.QueryUnescape(enc); err == nil && dec != "" {
			return dec
		}
	}
	return href
}

// htmlToText 把 HTML 压成纯文本（去脚本/样式、去标签、收空白）。
func htmlToText(s string) string {
	s = reScript.ReplaceAllString(s, " ")
	s = reStyle.ReplaceAllString(s, " ")
	s = reTag.ReplaceAllString(s, " ")
	s = reSpaces.ReplaceAllString(s, " ")
	// 实体统一交给标准库（`&ensp;` / `&#0183;` / `&middot;` … 手写那几个远远不够）。
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimRight(ln, " ")
	}
	s = strings.Join(lines, "\n")
	s = reBlankLines.ReplaceAllString(s, "\n\n")
	return strings.TrimSpace(s)
}
