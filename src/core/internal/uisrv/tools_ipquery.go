package uisrv

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"qing/core/internal/i18n"
)

// ---------------- IP 查询与外部打开 ----------------

type ipDetailInfo struct {
	Input     string   `json:"input"`
	IP        string   `json:"ip,omitempty"`
	Version   string   `json:"version,omitempty"`
	Scope     string   `json:"scope,omitempty"`
	IsPrivate bool     `json:"isPrivate"`
	PTR       []string `json:"ptr,omitempty"`
	Resolved  []string `json:"resolved,omitempty"`
	Country   string   `json:"country,omitempty"`
	Region    string   `json:"region,omitempty"`
	City      string   `json:"city,omitempty"`
	ISP       string   `json:"isp,omitempty"`
	Org       string   `json:"org,omitempty"`
	ASN       string   `json:"asn,omitempty"`
	Location  string   `json:"location,omitempty"`
	GeoSource string   `json:"geoSource,omitempty"`
	GeoError  string   `json:"geoError,omitempty"`
	Cached    bool     `json:"cached,omitempty"`
}

type ipGeoResult struct {
	Country string
	Region  string
	City    string
	ISP     string
	Org     string
	ASN     string
	Source  string
}

type ipGeoCacheEntry struct {
	res       ipGeoResult
	expiresAt time.Time
}

const (
	ipGeoCacheTTL = 30 * time.Minute
	ipGeoCacheMax = 512
)

var (
	ipGeoMu     sync.Mutex
	ipGeoCache  = make(map[string]ipGeoCacheEntry)
	ipGeoClient = &http.Client{
		Timeout:   4 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyFromEnvironment},
	}
	// ipGeoFetcher 允许测试注入离线 stub，默认走 ip-api.com 主源 + ipwho.is 备源。
	ipGeoFetcher = fetchIPGeoOnline
)

func cleanIPQueryInput(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(s); err == nil && h != "" {
		s = h
	}
	return strings.Trim(s, "[]")
}

func classifyIPScope(ip net.IP) (version, scope string, isPrivate bool) {
	if ip == nil {
		return "", "", false
	}
	if ip.To4() != nil {
		version = "IPv4"
	} else {
		version = "IPv6"
	}
	switch {
	case ip.IsUnspecified():
		return version, i18n.TActive(i18n.KeyCoreIpScopeUnspec), true
	case ip.IsLoopback():
		return version, i18n.TActive(i18n.KeyCoreIpScopeLoopback), true
	case ip.IsLinkLocalUnicast(), ip.IsLinkLocalMulticast():
		return version, i18n.TActive(i18n.KeyCoreIpScopeLinklocal), true
	case ip.IsMulticast():
		return version, i18n.TActive(i18n.KeyCoreIpScopeMulticast), true
	case ip.IsPrivate() || isCGNATIP(ip):
		return version, i18n.TActive(i18n.KeyCoreIpScopePrivate), true
	default:
		return version, i18n.TActive(i18n.KeyCoreIpScopePublic), false
	}
}

func isCGNATIP(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	// 100.64.0.0/10（RFC 6598 运营商级 NAT）
	return v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127
}

func lookupPTR(ctx context.Context, ipStr string) []string {
	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(c, ipStr)
	if err != nil || len(names) == 0 {
		return nil
	}
	out := make([]string, 0, len(names))
	seen := make(map[string]struct{}, len(names))
	for _, n := range names {
		n = strings.TrimSuffix(strings.TrimSpace(n), ".")
		if n == "" {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
		if len(out) >= 5 {
			break
		}
	}
	return out
}

func formatIPLocation(country, region, city string) string {
	parts := make([]string, 0, 3)
	for _, s := range []string{country, region, city} {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if len(parts) > 0 && parts[len(parts)-1] == s {
			continue
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " · ")
}

func lookupIPGeoCached(ctx context.Context, ipStr string, noCache bool) (ipGeoResult, bool, error) {
	now := time.Now()
	if !noCache {
		ipGeoMu.Lock()
		if ent, ok := ipGeoCache[ipStr]; ok {
			if now.Before(ent.expiresAt) {
				ipGeoMu.Unlock()
				return ent.res, true, nil
			}
			delete(ipGeoCache, ipStr)
		}
		ipGeoMu.Unlock()
	}

	res, err := ipGeoFetcher(ctx, ipStr)
	if err != nil {
		return ipGeoResult{}, false, err
	}

	ipGeoMu.Lock()
	if len(ipGeoCache) >= ipGeoCacheMax {
		for k, v := range ipGeoCache {
			if now.After(v.expiresAt) || len(ipGeoCache) >= ipGeoCacheMax {
				delete(ipGeoCache, k)
				if len(ipGeoCache) < ipGeoCacheMax {
					break
				}
			}
		}
	}
	ipGeoCache[ipStr] = ipGeoCacheEntry{res: res, expiresAt: now.Add(ipGeoCacheTTL)}
	ipGeoMu.Unlock()
	return res, false, nil
}

func fetchIPGeoOnline(ctx context.Context, ipStr string) (ipGeoResult, error) {
	c, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	var errs []string
	if res, err := fetchIPAPI(c, ipStr); err == nil {
		return res, nil
	} else {
		errs = append(errs, "ip-api: "+err.Error())
	}
	if res, err := fetchIPWhoIs(c, ipStr); err == nil {
		return res, nil
	} else {
		errs = append(errs, "ipwho.is: "+err.Error())
	}
	return ipGeoResult{}, fmt.Errorf("%s", strings.Join(errs, "; "))
}

func fetchIPAPI(ctx context.Context, ipStr string) (ipGeoResult, error) {
	u := "http://ip-api.com/json/" + url.PathEscape(ipStr) + "?lang=zh-CN&fields=status,message,country,regionName,city,isp,org,as"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ipGeoResult{}, err
	}
	resp, err := ipGeoClient.Do(req)
	if err != nil {
		return ipGeoResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ipGeoResult{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Status     string `json:"status"`
		Message    string `json:"message"`
		Country    string `json:"country"`
		RegionName string `json:"regionName"`
		City       string `json:"city"`
		ISP        string `json:"isp"`
		Org        string `json:"org"`
		AS         string `json:"as"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&payload); err != nil {
		return ipGeoResult{}, err
	}
	if payload.Status != "success" {
		if payload.Message == "" {
			payload.Message = "query failed"
		}
		return ipGeoResult{}, fmt.Errorf("%s", payload.Message)
	}
	return ipGeoResult{
		Country: payload.Country,
		Region:  payload.RegionName,
		City:    payload.City,
		ISP:     payload.ISP,
		Org:     payload.Org,
		ASN:     payload.AS,
		Source:  "ip-api.com",
	}, nil
}

func fetchIPWhoIs(ctx context.Context, ipStr string) (ipGeoResult, error) {
	u := "https://ipwho.is/" + url.PathEscape(ipStr)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ipGeoResult{}, err
	}
	resp, err := ipGeoClient.Do(req)
	if err != nil {
		return ipGeoResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ipGeoResult{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Success    bool   `json:"success"`
		Message    string `json:"message"`
		Country    string `json:"country"`
		Region     string `json:"region"`
		City       string `json:"city"`
		Connection struct {
			ASN int    `json:"asn"`
			Org string `json:"org"`
			ISP string `json:"isp"`
		} `json:"connection"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&payload); err != nil {
		return ipGeoResult{}, err
	}
	if !payload.Success {
		if payload.Message == "" {
			payload.Message = "query failed"
		}
		return ipGeoResult{}, fmt.Errorf("%s", payload.Message)
	}
	asn := ""
	if payload.Connection.ASN > 0 {
		asn = "AS" + strconv.Itoa(payload.Connection.ASN)
		if payload.Connection.Org != "" {
			asn += " " + payload.Connection.Org
		}
	}
	return ipGeoResult{
		Country: payload.Country,
		Region:  payload.Region,
		City:    payload.City,
		ISP:     payload.Connection.ISP,
		Org:     payload.Connection.Org,
		ASN:     asn,
		Source:  "ipwho.is",
	}, nil
}

// handleIPQuery 返回本机网卡信息 + 目标 IP/域名的本地解析与归属地查询结果。
//
// GET /api/ipquery → 只列本机网卡
// GET /api/ipquery?q=8.8.8.8 → 解析并查询归属地（带缓存，失败自动降级本地）
// GET /api/ipquery?q=8.8.8.8&brief=1 → 跳过本机网卡枚举（详情页轻量浮窗用）
func (a *Server) handleIPQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	type ifaceInfo struct {
		Name  string   `json:"name"`
		Flags []string `json:"flags"`
		Addrs []string `json:"addrs"`
	}
	resp := map[string]any{"ok": true}
	if r.URL.Query().Get("brief") != "1" {
		var ifaces []ifaceInfo
		if sysIfaces, err := net.Interfaces(); err == nil {
			for _, it := range sysIfaces {
				addrs, aerr := it.Addrs()
				if aerr != nil {
					continue
				}
				var list []string
				for _, ad := range addrs {
					list = append(list, ad.String())
				}
				var flags []string
				if it.Flags&net.FlagUp != 0 {
					flags = append(flags, "up")
				}
				if it.Flags&net.FlagLoopback != 0 {
					flags = append(flags, "loopback")
				}
				ifaces = append(ifaces, ifaceInfo{Name: it.Name, Flags: flags, Addrs: list})
			}
		}
		resp["interfaces"] = ifaces
	}

	if q := cleanIPQueryInput(r.URL.Query().Get("q")); q != "" {
		info := ipDetailInfo{Input: q}
		var resolved []string
		var lerr error
		targetIP := net.ParseIP(q)
		if targetIP != nil {
			resolved = []string{targetIP.String()}
			info.IP = targetIP.String()
		} else {
			ips, err := net.LookupIP(q)
			lerr = err
			for _, ip := range ips {
				resolved = append(resolved, ip.String())
			}
			if len(ips) > 0 {
				targetIP = ips[0]
				info.IP = targetIP.String()
			}
		}
		info.Resolved = resolved

		if targetIP != nil {
			info.Version, info.Scope, info.IsPrivate = classifyIPScope(targetIP)
			info.PTR = lookupPTR(r.Context(), targetIP.String())
			if !info.IsPrivate {
				noCache := r.URL.Query().Get("nocache") == "1"
				geo, cached, gerr := lookupIPGeoCached(r.Context(), targetIP.String(), noCache)
				if gerr == nil {
					info.Country = geo.Country
					info.Region = geo.Region
					info.City = geo.City
					info.ISP = geo.ISP
					info.Org = geo.Org
					info.ASN = geo.ASN
					info.Location = formatIPLocation(geo.Country, geo.Region, geo.City)
					info.GeoSource = geo.Source
					info.Cached = cached
				} else {
					info.GeoSource = "local"
					info.GeoError = gerr.Error()
				}
			} else {
				info.GeoSource = "local"
			}
		}

		resp["query"] = q
		resp["resolved"] = resolved
		resp["info"] = info
		if lerr != nil {
			resp["lookupError"] = lerr.Error()
		}
		if info.GeoSource == "local" && !info.IsPrivate && info.GeoError != "" {
			resp["note"] = a.tReq(r, i18n.KeyCoreIpNoteFallback)
		} else if info.IsPrivate {
			resp["note"] = a.tReq(r, i18n.KeyCoreIpNotePrivate)
		} else if info.Location != "" {
			resp["note"] = a.tReq(r, i18n.KeyCoreIpNoteSource, "src", info.GeoSource)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}
