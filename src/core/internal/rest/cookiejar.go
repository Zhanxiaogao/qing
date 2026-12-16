package rest

import (
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MatchCookies 按 RFC 6265 规则筛选当前 URL 可携带的 Cookie。
func MatchCookies(entries []CookieEntry, rawURL string, now time.Time) []CookieEntry {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return nil
	}
	reqPath := u.Path
	if reqPath == "" {
		reqPath = "/"
	}
	isHTTPS := strings.EqualFold(u.Scheme, "https")
	nowSec := now.Unix()

	var matched []CookieEntry
	for _, c := range entries {
		if c.Name == "" {
			continue
		}
		if c.Expires > 0 && c.Expires <= nowSec {
			continue
		}
		if c.Secure && !isHTTPS {
			continue
		}
		cDomain := strings.ToLower(strings.TrimSpace(c.Domain))
		if c.HostOnly {
			if host != strings.TrimPrefix(cDomain, ".") {
				continue
			}
		} else if !domainMatch(host, cDomain) {
			continue
		}
		cPath := c.Path
		if cPath == "" {
			cPath = "/"
		}
		if !pathMatch(reqPath, cPath) {
			continue
		}
		matched = append(matched, c)
	}
	return matched
}

// MergeCookiesFromSetCookie 解析响应 Set-Cookie 头并合并更新 Cookie 列表。
func MergeCookiesFromSetCookie(existing []CookieEntry, rawURL string, setCookies []string, now time.Time) []CookieEntry {
	if len(setCookies) == 0 {
		return existing
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return existing
	}
	reqHost := strings.ToLower(u.Hostname())
	if reqHost == "" {
		return existing
	}
	hdr := http.Header{}
	for _, sc := range setCookies {
		if strings.TrimSpace(sc) != "" {
			hdr.Add("Set-Cookie", sc)
		}
	}
	parsed := (&http.Response{Header: hdr}).Cookies()
	if len(parsed) == 0 {
		return existing
	}

	out := append([]CookieEntry(nil), existing...)
	defPath := defaultCookiePath(u.Path)
	for _, c := range parsed {
		if c.Name == "" {
			continue
		}
		rawDomain := strings.TrimSpace(c.Domain)
		hostOnly := rawDomain == ""
		domain := strings.ToLower(strings.TrimPrefix(rawDomain, "."))
		if hostOnly {
			domain = reqHost
		} else if !domainMatch(reqHost, "."+domain) && domain != reqHost {
			continue
		}
		path := c.Path
		if path == "" || !strings.HasPrefix(path, "/") {
			path = defPath
		}
		var expires int64
		expired := c.MaxAge < 0
		if c.MaxAge > 0 {
			expires = now.Add(time.Duration(c.MaxAge) * time.Second).Unix()
		} else if !c.Expires.IsZero() {
			expires = c.Expires.Unix()
			if expires <= now.Unix() {
				expired = true
			}
		}

		idx := -1
		for i, item := range out {
			if strings.EqualFold(item.Domain, domain) && item.HostOnly == hostOnly && item.Path == path && item.Name == c.Name {
				idx = i
				break
			}
		}
		if expired {
			if idx >= 0 {
				out = append(out[:idx], out[idx+1:]...)
			}
			continue
		}
		entry := CookieEntry{
			ID:       newUUIDv4(),
			Name:     c.Name,
			Value:    c.Value,
			Domain:   domain,
			HostOnly: hostOnly,
			Path:     path,
			Expires:  expires,
			Secure:   c.Secure,
			HTTPOnly: c.HttpOnly,
		}
		if idx >= 0 {
			entry.ID = out[idx].ID
			out[idx] = entry
		} else {
			out = append(out, entry)
		}
	}
	return out
}

// ParseBulkCookies 支持 "name:value" 换行格式与 "a=1; b=2" 分号格式的批量导入。
func ParseBulkCookies(text, defaultDomain string) []CookieEntry {
	domain := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(defaultDomain), "."))
	if domain == "" {
		domain = "localhost"
	}
	var out []CookieEntry
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "cookie:") {
			line = strings.TrimSpace(line[len("cookie:"):])
			for _, part := range strings.Split(line, ";") {
				part = strings.TrimSpace(part)
				if eq := strings.IndexByte(part, '='); eq > 0 {
					out = append(out, CookieEntry{
						ID:     newUUIDv4(),
						Name:   strings.TrimSpace(part[:eq]),
						Value:  strings.TrimSpace(part[eq+1:]),
						Domain: domain,
						Path:   "/",
					})
				}
			}
			continue
		}
		if idx := strings.IndexByte(line, ':'); idx > 0 {
			out = append(out, CookieEntry{
				ID:     newUUIDv4(),
				Name:   strings.TrimSpace(line[:idx]),
				Value:  strings.TrimSpace(line[idx+1:]),
				Domain: domain,
				Path:   "/",
			})
			continue
		}
		if eq := strings.IndexByte(line, '='); eq > 0 {
			out = append(out, CookieEntry{
				ID:     newUUIDv4(),
				Name:   strings.TrimSpace(line[:eq]),
				Value:  strings.TrimSpace(line[eq+1:]),
				Domain: domain,
				Path:   "/",
			})
		}
	}
	return out
}

// defaultCookiePath 按 RFC 6265 §5.1.4 从请求路径计算默认 Cookie Path。
func defaultCookiePath(reqPath string) string {
	if reqPath == "" || !strings.HasPrefix(reqPath, "/") {
		return "/"
	}
	idx := strings.LastIndexByte(reqPath, '/')
	if idx <= 0 {
		return "/"
	}
	return reqPath[:idx]
}

func domainMatch(host, domain string) bool {
	if domain == "" {
		return false
	}
	if strings.HasPrefix(domain, ".") {
		trimmed := domain[1:]
		return host == trimmed || strings.HasSuffix(host, domain)
	}
	return host == domain || strings.HasSuffix(host, "."+domain)
}

func pathMatch(reqPath, cookiePath string) bool {
	if cookiePath == "/" {
		return true
	}
	if reqPath == cookiePath {
		return true
	}
	if strings.HasPrefix(reqPath, cookiePath) {
		if strings.HasSuffix(cookiePath, "/") || reqPath[len(cookiePath)] == '/' {
			return true
		}
	}
	return false
}
