package ai

// 官方 API 搜索源：Tavily / Brave / Exa。
//
// 为什么要有这条腿：网页抓取（Bing/DuckDuckGo HTML）**能用但不稳、也拿不到干净摘要**；
// 两者并存：配了 provider + Key 就走 API，否则回落到抓取链。
//
// ⚠ 本机没有这三家的 Key ⇒ 适配器**没有对真实端点跑过**；但请求形状/解析有 fixture 单测
// （用 httptest 假端点 + 同形状的响应体）覆盖。首次真用时若形状有变，改这里一处即可。

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// searchProviderDef 描述一家搜索 API。
type searchProviderDef struct {
	ID     string
	Name   string
	URL    string // 默认端点（可用配置里的 SearchURL 覆盖，便于自建/测试）
	KeyEnv string
	Run    func(ctx context.Context, c *http.Client, endpoint, key, query string, limit int) ([]searchHit, error)
}

var searchProviders = []searchProviderDef{
	{ID: "tavily", Name: "Tavily", URL: "https://api.tavily.com/search", KeyEnv: "TAVILY_API_KEY", Run: searchTavily},
	{ID: "brave", Name: "Brave Search", URL: "https://api.search.brave.com/res/v1/web/search", KeyEnv: "BRAVE_API_KEY", Run: searchBrave},
	{ID: "exa", Name: "Exa", URL: "https://api.exa.ai/search", KeyEnv: "EXA_API_KEY", Run: searchExa},
}

// SearchProviderIDs 返回支持的搜索源 ID（给界面/校验用）。
func SearchProviderIDs() []string {
	out := make([]string, 0, len(searchProviders))
	for _, p := range searchProviders {
		out = append(out, p.ID)
	}
	return out
}

// SearchProviderNames 返回 ID→显示名。
func SearchProviderNames() map[string]string {
	out := make(map[string]string, len(searchProviders))
	for _, p := range searchProviders {
		out[p.ID] = p.Name
	}
	return out
}

// ValidSearchProvider 判断 ID 是否受支持。
func ValidSearchProvider(id string) bool {
	for _, p := range searchProviders {
		if p.ID == id {
			return true
		}
	}
	return false
}

func findProvider(id string) (searchProviderDef, bool) {
	for _, p := range searchProviders {
		if p.ID == id {
			return p, true
		}
	}
	return searchProviderDef{}, false
}

// ProviderSearch 用指定 provider 搜一次。endpointOverride 非空则改打它（自建/测试）。
func ProviderSearch(ctx context.Context, client *http.Client, providerID, key, query string, limit int, endpointOverride string) ([]searchHit, error) {
	def, ok := findProvider(providerID)
	if !ok {
		return nil, fmt.Errorf("不支持的搜索源 %q（可选 %v）", providerID, SearchProviderIDs())
	}
	if strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("%s 需要 API Key", def.Name)
	}
	ep := strings.TrimSpace(endpointOverride)
	if ep == "" {
		ep = def.URL
	}
	// 模板里给了 {q} 就直接替换（自建端点常见）。
	if strings.Contains(ep, "{q}") {
		ep = strings.ReplaceAll(ep, "{q}", urlQueryEscape(query))
	}
	return def.Run(ctx, client, ep, key, query, limit)
}

func urlQueryEscape(s string) string {
	// 只在这里用一次，避免多引一个包到本文件顶部。
	return strings.ReplaceAll(strings.ReplaceAll(s, " ", "+"), "&", "%26")
}

// ---- Tavily：POST JSON，key 在 body ----

func searchTavily(ctx context.Context, c *http.Client, ep, key, query string, limit int) ([]searchHit, error) {
	body := map[string]any{"query": query, "max_results": limit, "api_key": key}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &RateLimitedError{Provider: "tavily", RetryAfter: retryAfter(resp)}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("tavily 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(data))[:minInt(200, len(data))])
	}
	var out struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("tavily 响应解析失败: %w", err)
	}
	hits := make([]searchHit, 0, len(out.Results))
	for _, r := range out.Results {
		hits = append(hits, searchHit{title: r.Title, link: r.URL, snippet: r.Content})
	}
	return capHits(hits, limit), nil
}

// ---- Brave：GET + X-Subscription-Token 头 ----

func searchBrave(ctx context.Context, c *http.Client, ep, key, query string, limit int) ([]searchHit, error) {
	u := ep
	if !strings.Contains(u, "?") {
		u += "?q=" + urlQueryEscape(query) + fmt.Sprintf("&count=%d", limit)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", key)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &RateLimitedError{Provider: "brave", RetryAfter: retryAfter(resp)}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("brave 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(data))[:minInt(200, len(data))])
	}
	var out struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("brave 响应解析失败: %w", err)
	}
	hits := make([]searchHit, 0, len(out.Web.Results))
	for _, r := range out.Web.Results {
		hits = append(hits, searchHit{title: r.Title, link: r.URL, snippet: r.Description})
	}
	return capHits(hits, limit), nil
}

// ---- Exa：POST JSON + x-api-key 头 ----

func searchExa(ctx context.Context, c *http.Client, ep, key, query string, limit int) ([]searchHit, error) {
	body := map[string]any{"query": query, "numResults": limit}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, strings.NewReader(string(raw)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", key)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, &RateLimitedError{Provider: "exa", RetryAfter: retryAfter(resp)}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("exa 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(data))[:minInt(200, len(data))])
	}
	var out struct {
		Results []struct {
			Title string `json:"title"`
			URL   string `json:"url"`
			Text  string `json:"text"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("exa 响应解析失败: %w", err)
	}
	hits := make([]searchHit, 0, len(out.Results))
	for _, r := range out.Results {
		hits = append(hits, searchHit{title: r.Title, link: r.URL, snippet: r.Text})
	}
	return capHits(hits, limit), nil
}

type RateLimitedError struct {
	Provider   string
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string {
	return fmt.Sprintf("%s 被限流（Retry-After %s）", e.Provider, e.RetryAfter)
}

// 见 SPEC/ref §1
func retryAfter(resp *http.Response) time.Duration {
	v := strings.TrimSpace(resp.Header.Get("Retry-After"))
	if v == "" {
		return 60 * time.Second
	}
	var secs int
	if _, err := fmt.Sscanf(v, "%d", &secs); err != nil || secs <= 0 {
		return 60 * time.Second
	}
	return time.Duration(secs) * time.Second
}

func capHits(hits []searchHit, limit int) []searchHit {
	if limit > 0 && len(hits) > limit {
		return hits[:limit]
	}
	return hits
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
