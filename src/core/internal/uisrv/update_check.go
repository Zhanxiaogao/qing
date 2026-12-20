package uisrv

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"qing/core/internal/appver"
	"runtime"
	"strconv"
	"strings"
	"time"

	"qing/core/internal/i18n"
)

const (
	updateCheckTimeout  = 10 * time.Second
	updateCheckMaxBytes = 2 << 20 // 2 MiB 上限，防止异常响应占满内存
)

// updateCheckEndpoint 可在单测中覆写为本地 httptest 服务地址。
var updateCheckEndpoint = appver.LatestReleaseAPIURL()

// detectHostArchFunc 允许单测注入转译运行场景。
var detectHostArchFunc = detectHostArch

// updateAssetInfo 是前端展示用的单个 Release 产物摘要。
type updateAssetInfo struct {
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	DownloadURL string `json:"downloadUrl"`
	Recommended bool   `json:"recommended,omitempty"`
	Kind        string `json:"kind,omitempty"`
	Platform    string `json:"platform,omitempty"`
}

// updateCheckResponse 是 GET /api/update/check 的响应结构。
type updateCheckResponse struct {
	OK                bool              `json:"ok"`
	Error             string            `json:"error,omitempty"`
	RateLimited       bool              `json:"rateLimited,omitempty"`
	CurrentVersion    string            `json:"currentVersion"`
	CurrentIsDev      bool              `json:"currentIsDev"`
	LatestVersion     string            `json:"latestVersion,omitempty"`
	HasUpdate         bool              `json:"hasUpdate"`
	ReleaseName       string            `json:"releaseName,omitempty"`
	PublishedAt       string            `json:"publishedAt,omitempty"`
	Notes             string            `json:"notes,omitempty"`
	HTMLURL           string            `json:"htmlUrl,omitempty"`
	ReleasesURL       string            `json:"releasesUrl"`
	OS                string            `json:"os"`
	Arch              string            `json:"arch"`
	HostArch          string            `json:"hostArch,omitempty"`
	Translated        bool              `json:"translated,omitempty"`
	DeviceLabel       string            `json:"deviceLabel,omitempty"`
	UsedUpstreamProxy bool              `json:"usedUpstreamProxy"`
	Assets            []updateAssetInfo `json:"assets,omitempty"`
}

type githubReleasePayload struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// handleUpdateCheck 查询 GitHub Releases API 获取最新正式版并与当前版本比对。
func (a *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}

	curVer := appver.Current()
	_, curIsDev := appver.HasNewerVersion(curVer, "")
	hostArch, translated := detectHostArchFunc()
	if strings.TrimSpace(hostArch) == "" {
		hostArch = runtime.GOARCH
	}
	resp := updateCheckResponse{
		CurrentVersion: curVer,
		CurrentIsDev:   curIsDev,
		ReleasesURL:    appver.ReleasesURL(),
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		HostArch:       hostArch,
		Translated:     translated,
		DeviceLabel:    formatDeviceLabel(runtime.GOOS, runtime.GOARCH, hostArch, translated),
	}

	cli, usedUpstream := a.newUpdateHTTPClient()
	resp.UsedUpstreamProxy = usedUpstream

	ctx, cancel := context.WithTimeout(r.Context(), updateCheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, updateCheckEndpoint, nil)
	if err != nil {
		resp.Error = a.tReq(r, i18n.KeyCoreUpdBuildReqFail, "err", err)
		writeJSON(w, http.StatusOK, resp)
		return
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "qing/"+curVer)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	httpResp, err := cli.Do(req)
	if err != nil {
		resp.Error = a.tReq(r, i18n.KeyCoreUpdConnectFail, "err", err)
		writeJSON(w, http.StatusOK, resp)
		return
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode == http.StatusForbidden || httpResp.StatusCode == http.StatusTooManyRequests {
		resp.RateLimited = true
		resp.Error = a.tReq(r, i18n.KeyCoreUpdRateLimited)
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if httpResp.StatusCode == http.StatusNotFound {
		resp.Error = a.tReq(r, i18n.KeyCoreUpdNoRelease)
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if httpResp.StatusCode != http.StatusOK {
		resp.Error = a.tReq(r, i18n.KeyCoreUpdBadStatus, "status", httpResp.StatusCode)
		writeJSON(w, http.StatusOK, resp)
		return
	}

	body, err := io.ReadAll(io.LimitReader(httpResp.Body, updateCheckMaxBytes))
	if err != nil {
		resp.Error = a.tReq(r, i18n.KeyCoreUpdReadFail, "err", err)
		writeJSON(w, http.StatusOK, resp)
		return
	}

	var rel githubReleasePayload
	if err := json.Unmarshal(body, &rel); err != nil {
		resp.Error = a.tReq(r, i18n.KeyCoreUpdParseFail, "err", err)
		writeJSON(w, http.StatusOK, resp)
		return
	}
	if rel.Draft || rel.Prerelease || strings.TrimSpace(rel.TagName) == "" {
		resp.Error = a.tReq(r, i18n.KeyCoreUpdNoStable)
		writeJSON(w, http.StatusOK, resp)
		return
	}

	hasUpdate, isDev := appver.HasNewerVersion(curVer, rel.TagName)
	resp.OK = true
	resp.CurrentIsDev = isDev
	resp.LatestVersion = strings.TrimSpace(rel.TagName)
	resp.HasUpdate = hasUpdate
	resp.ReleaseName = strings.TrimSpace(rel.Name)
	if resp.ReleaseName == "" {
		resp.ReleaseName = "qing " + resp.LatestVersion
	}
	resp.PublishedAt = strings.TrimSpace(rel.PublishedAt)
	resp.Notes = strings.TrimSpace(rel.Body)
	resp.HTMLURL = strings.TrimSpace(rel.HTMLURL)
	if resp.HTMLURL == "" {
		resp.HTMLURL = resp.ReleasesURL
	}

	assets := make([]updateAssetInfo, 0, len(rel.Assets))
	for _, item := range rel.Assets {
		name := strings.TrimSpace(item.Name)
		dl := strings.TrimSpace(item.BrowserDownloadURL)
		if name == "" || dl == "" {
			continue
		}
		kind, platform := classifyAsset(name)
		assets = append(assets, updateAssetInfo{
			Name:        name,
			Size:        item.Size,
			DownloadURL: dl,
			Kind:        kind,
			Platform:    platform,
		})
	}
	markRecommendedAssets(assets, runtime.GOOS, runtime.GOARCH, hostArch)
	resp.Assets = assets
	writeJSON(w, http.StatusOK, resp)
}

// newUpdateHTTPClient 构造用于检查更新的 HTTP 客户端：
// 默认直连（显式置空 Proxy，不读取系统/环境变量代理，避免回环到本工具自身监听端口）；
// 仅当用户已启用二级代理且该地址不指向本工具自身端口时，才复用二级代理出网。
func (a *Server) newUpdateHTTPClient() (*http.Client, bool) {
	tr := &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   6 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout: 6 * time.Second,
	}
	usedUpstream := false
	if pu := a.safeUpstreamProxyURL(); pu != nil {
		tr.Proxy = http.ProxyURL(pu)
		usedUpstream = true
	}
	return &http.Client{
		Transport: tr,
		Timeout:   updateCheckTimeout,
	}, usedUpstream
}

// safeUpstreamProxyURL 返回当前已启用且非自身回环的二级代理 URL；不满足条件返回 nil。
func (a *Server) safeUpstreamProxyURL() *url.URL {
	if a == nil {
		return nil
	}
	var raw string
	enabled := false
	if a.srv != nil {
		enabled = a.srv.UpstreamProxyEnabled()
		raw = strings.TrimSpace(a.srv.UpstreamProxy())
	} else {
		a.cfgMu.Lock()
		if a.cfg.UpstreamProxyEnabled != nil {
			enabled = *a.cfg.UpstreamProxyEnabled
		}
		raw = strings.TrimSpace(a.cfg.UpstreamProxy)
		a.cfgMu.Unlock()
	}
	if !enabled || raw == "" || strings.EqualFold(raw, "none") || strings.EqualFold(raw, "direct") {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
	default:
		return nil
	}

	selfAddrs := make([]string, 0, 2)
	a.cfgMu.Lock()
	cfgAddr := listenAddr(a.cfg)
	a.cfgMu.Unlock()
	if cfgAddr != "" {
		selfAddrs = append(selfAddrs, cfgAddr)
	}
	if a.srv != nil {
		if _, liveAddr := a.srv.Status(); liveAddr != "" {
			selfAddrs = append(selfAddrs, liveAddr)
		}
	}
	for _, sa := range selfAddrs {
		if isProxySelfLoop(u, sa) {
			return nil
		}
	}
	return u
}

// isProxySelfLoop 判断代理地址 u 是否指向本工具自身监听端口，防止更新请求回环死锁。
func isProxySelfLoop(u *url.URL, selfAddr string) bool {
	if u == nil || strings.TrimSpace(selfAddr) == "" {
		return false
	}
	selfHost, selfPortStr, err := net.SplitHostPort(strings.TrimSpace(selfAddr))
	if err != nil {
		return false
	}
	selfPort, err := strconv.Atoi(selfPortStr)
	if err != nil || selfPort <= 0 {
		return false
	}

	upHost := u.Hostname()
	upPortStr := u.Port()
	if upPortStr == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			upPortStr = "443"
		case "socks5", "socks5h":
			upPortStr = "1080"
		default:
			upPortStr = "80"
		}
	}
	upPort, err := strconv.Atoi(upPortStr)
	if err != nil || upPort != selfPort {
		return false
	}

	upHost = strings.Trim(strings.ToLower(strings.TrimSpace(upHost)), "[]")
	selfHost = strings.Trim(strings.ToLower(strings.TrimSpace(selfHost)), "[]")
	if upHost == selfHost || upHost == "localhost" || strings.HasSuffix(upHost, ".localhost") ||
		upHost == "127.0.0.1" || upHost == "::1" || upHost == "0.0.0.0" {
		return true
	}
	if ip := net.ParseIP(upHost); ip != nil && ip.IsLoopback() {
		return true
	}
	if selfHost == "" || selfHost == "0.0.0.0" || selfHost == "::" {
		if upIP := net.ParseIP(upHost); upIP != nil {
			if addrs, aerr := net.InterfaceAddrs(); aerr == nil {
				for _, addr := range addrs {
					if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP != nil && ipNet.IP.Equal(upIP) {
						return true
					}
				}
			}
		}
	}
	return false
}

// formatDeviceLabel 生成弹窗展示用的当前设备平台文案。
func formatDeviceLabel(goos, binArch, hostArch string, translated bool) string {
	osName := goos
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "windows":
		osName = "Windows"
	case "darwin":
		osName = "macOS"
	case "linux":
		osName = "Linux"
	case "android":
		osName = "Android"
	}
	arch := strings.TrimSpace(hostArch)
	if arch == "" {
		arch = strings.TrimSpace(binArch)
	}
	if translated && binArch != "" && binArch != arch {
		return i18n.TActive(i18n.KeyCoreUpdRosettaLabel, "os", osName, "arch", arch, "bin", binArch)
	}
	if arch == "" {
		return osName
	}
	return fmt.Sprintf("%s · %s", osName, arch)
}

// classifyAsset 将 Release 附件分类为可安装包（package）、校验文件（checksum）或元数据（meta），
// 并推导所属目标平台。
func classifyAsset(name string) (kind string, platform string) {
	low := strings.ToLower(strings.TrimSpace(name))
	if low == "" {
		return "meta", ""
	}
	if isChecksumAsset(low) {
		return "checksum", ""
	}
	if isMetaAsset(low) {
		return "meta", ""
	}
	if !hasPackageExtension(low) {
		return "meta", ""
	}
	return "package", detectAssetPlatform(low)
}

func isChecksumAsset(low string) bool {
	return strings.Contains(low, "sha256") ||
		strings.Contains(low, "sha512") ||
		strings.Contains(low, "checksum") ||
		strings.HasSuffix(low, ".sha256") ||
		strings.HasSuffix(low, ".sha512") ||
		strings.HasSuffix(low, ".md5")
}

func isMetaAsset(low string) bool {
	if strings.HasSuffix(low, ".txt") ||
		strings.HasSuffix(low, ".md") ||
		strings.HasSuffix(low, ".asc") ||
		strings.HasSuffix(low, ".sig") ||
		strings.HasSuffix(low, ".json") {
		return true
	}
	base := low
	if idx := strings.LastIndexAny(base, "/\\"); idx >= 0 {
		base = base[idx+1:]
	}
	switch base {
	case "license", "copying", "notice", "readme", "third_party_notices":
		return true
	}
	return strings.HasPrefix(base, "license.") || strings.HasPrefix(base, "third_party_notices")
}

func hasPackageExtension(low string) bool {
	for _, ext := range []string{
		".zip", ".exe", ".msi", ".dmg", ".pkg",
		".apk", ".aab", ".tar.gz", ".tgz", ".tar.xz",
		".deb", ".rpm", ".appimage",
	} {
		if strings.HasSuffix(low, ext) {
			return true
		}
	}
	return false
}

// splitAssetTokens 按分隔符切分文件名词元，同时保留 x86_64 等下划线复合词以避免误命中 x86。
func splitAssetTokens(low string) map[string]bool {
	tokens := make(map[string]bool, 12)
	cur := make([]byte, 0, 16)
	flush := func() {
		if len(cur) > 0 {
			tokens[string(cur)] = true
			cur = cur[:0]
		}
	}
	for i := 0; i < len(low); i++ {
		c := low[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
			cur = append(cur, c)
		} else {
			flush()
		}
	}
	flush()
	// 仅对非 x86_64 / arm64_v8a 的下划线片段再拆子词元，防止 x86_64 泄漏出 x86。
	for tok := range tokens {
		if !strings.Contains(tok, "_") || tok == "x86_64" || tok == "arm64_v8a" || tok == "armeabi_v7a" {
			continue
		}
		for _, sub := range strings.Split(tok, "_") {
			if sub != "" {
				tokens[sub] = true
			}
		}
	}
	return tokens
}

func detectAssetPlatform(low string) string {
	toks := splitAssetTokens(low)
	switch {
	case toks["android"] || strings.HasSuffix(low, ".apk") || strings.HasSuffix(low, ".aab"):
		return "android"
	case toks["windows"] || toks["win"] || toks["win64"] || toks["win32"] ||
		strings.HasSuffix(low, ".exe") || strings.HasSuffix(low, ".msi"):
		return "windows"
	case toks["mac"] || toks["macos"] || toks["darwin"] || toks["osx"] ||
		strings.HasSuffix(low, ".dmg") || strings.HasSuffix(low, ".pkg"):
		return "macos"
	case toks["linux"] || strings.HasSuffix(low, ".deb") || strings.HasSuffix(low, ".rpm") || strings.HasSuffix(low, ".appimage"):
		return "linux"
	default:
		return ""
	}
}

func normalizeTargetPlatform(goos string) string {
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "darwin", "mac", "macos":
		return "macos"
	case "windows", "win":
		return "windows"
	case "linux":
		return "linux"
	case "android":
		return "android"
	default:
		return strings.ToLower(strings.TrimSpace(goos))
	}
}

// isRecommendedAsset 按当前操作系统与架构判断是否为推荐下载的发行产物。
func isRecommendedAsset(name, goos, goarch string) bool {
	kind, platform := classifyAsset(name)
	if kind != "package" {
		return false
	}
	wantPlatform := normalizeTargetPlatform(goos)
	if platform == "" || platform != wantPlatform {
		return false
	}

	toks := splitAssetTokens(strings.ToLower(strings.TrimSpace(name)))
	arch := strings.ToLower(strings.TrimSpace(goarch))
	switch arch {
	case "amd64", "x86_64", "x64":
		if toks["amd64"] || toks["x64"] || toks["x86_64"] {
			return true
		}
		if wantPlatform == "windows" && toks["win64"] && !toks["arm64"] && !toks["aarch64"] {
			return true
		}
		if wantPlatform == "macos" && (toks["intel"] || toks["universal"]) {
			return true
		}
		return false
	case "arm64", "aarch64":
		if toks["arm64"] || toks["aarch64"] || toks["arm64_v8a"] {
			return true
		}
		if wantPlatform == "macos" && (toks["apple"] || toks["universal"]) {
			return true
		}
		return false
	case "386", "x86", "i386":
		if toks["386"] || toks["i386"] || toks["i686"] || toks["x86"] {
			return true
		}
		if wantPlatform == "windows" && toks["win32"] {
			return true
		}
		return false
	default:
		return arch != "" && toks[arch]
	}
}

// markRecommendedAssets 优先按宿主真实架构标记推荐包；若宿主架构尚无原生包（如 Windows ARM64），
// 则回退到当前运行二进制架构，避免转译环境下推荐为空。
func markRecommendedAssets(assets []updateAssetInfo, goos, binArch, hostArch string) {
	matched := false
	for i := range assets {
		if isRecommendedAsset(assets[i].Name, goos, hostArch) {
			assets[i].Recommended = true
			matched = true
		}
	}
	if !matched && binArch != "" && binArch != hostArch {
		for i := range assets {
			if isRecommendedAsset(assets[i].Name, goos, binArch) {
				assets[i].Recommended = true
			}
		}
	}
}
