package uisrv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"qing/core/internal/appver"
	"qing/core/internal/i18n"
	"qing/core/internal/sysops"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	updateCheckPerSourceTimeout = 4 * time.Second
	updateCheckTotalTimeout     = 18 * time.Second
	updateCheckMaxBytes         = 2 << 20 // 2 MiB 上限，防止异常响应占满内存

	updateSourceAuto   = "auto"
	updateSourceCN     = "cn"
	updateSourceGitHub = "github"
	updateSourceCustom = "custom"

	updateProxyDirect   = "direct"
	updateProxyUpstream = "upstream"
	updateProxySystem   = "system"
)

// updateCheckEndpoint 可在单测中覆写为本地 httptest 服务地址（非默认值时走单端点兼容模式）。
var updateCheckEndpoint = appver.LatestReleaseAPIURL()

// detectHostArchFunc 允许单测注入转译运行场景。
var detectHostArchFunc = detectHostArch

// systemProxySnapshotFunc 读取操作系统级代理配置，允许单测注入以隔离本机注册表状态。
var systemProxySnapshotFunc = func() (bool, string) {
	return sysops.SystemProxyEnabled(), sysops.SystemProxyServer()
}

// updateMetaSource 描述单条可探测的更新元数据源。
type updateMetaSource struct {
	ID         string // jsdelivr_fastly | jsdelivr_cdn | cnb | pages | github_raw | github_api | custom
	URL        string
	IsGitHubAP bool
}

// updateMetaSourcesOverride 允许单测替换整组多源探测清单。
var updateMetaSourcesOverride func(mode, customMirror, proxyMode string) []updateMetaSource

// updateAssetInfo 是前端展示用的单个 Release 产物摘要。
type updateAssetInfo struct {
	Name        string   `json:"name"`
	Size        int64    `json:"size"`
	SHA256      string   `json:"sha256,omitempty"`
	DownloadURL string   `json:"downloadUrl"`
	GitHubURL   string   `json:"githubUrl,omitempty"`
	CNURLs      []string `json:"cnUrls,omitempty"`
	BrowserURL  string   `json:"browserUrl,omitempty"`
	Recommended bool     `json:"recommended,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	Platform    string   `json:"platform,omitempty"`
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
	CNReleasesURL     string            `json:"cnReleasesUrl,omitempty"`
	OS                string            `json:"os"`
	Arch              string            `json:"arch"`
	HostArch          string            `json:"hostArch,omitempty"`
	Translated        bool              `json:"translated,omitempty"`
	DeviceLabel       string            `json:"deviceLabel,omitempty"`
	UsedUpstreamProxy bool              `json:"usedUpstreamProxy"`
	ProxyMode         string            `json:"proxyMode,omitempty"`
	SourceMode        string            `json:"sourceMode"`
	CustomMirror      string            `json:"customMirror,omitempty"`
	HitSource         string            `json:"hitSource,omitempty"`
	Mirrors           []string          `json:"mirrors,omitempty"`
	NativeReveal      bool              `json:"nativeReveal"`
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

type staticManifestPayload struct {
	SchemaVersion int      `json:"schemaVersion"`
	Tag           string   `json:"tag"`
	Name          string   `json:"name"`
	PublishedAt   string   `json:"publishedAt"`
	Notes         string   `json:"notes"`
	HTMLURL       string   `json:"htmlUrl"`
	ReleasesURL   string   `json:"releasesUrl"`
	CNReleasesURL string   `json:"cnReleasesUrl"`
	Mirrors       []string `json:"mirrors"`
	Assets        []struct {
		Name      string   `json:"name"`
		Size      int64    `json:"size"`
		SHA256    string   `json:"sha256"`
		GitHubURL string   `json:"githubUrl"`
		CNURLs    []string `json:"cnUrls"`
	} `json:"assets"`
}

type parsedReleaseData struct {
	Tag           string
	Name          string
	PublishedAt   string
	Notes         string
	HTMLURL       string
	ReleasesURL   string
	CNReleasesURL string
	Mirrors       []string
	Assets        []updateAssetInfo
}

type updateConfigPayload struct {
	OK           bool   `json:"ok"`
	Error        string `json:"error,omitempty"`
	Source       string `json:"source"`
	CustomMirror string `json:"customMirror"`
}

func normalizeUpdateSourceMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", updateSourceAuto:
		return updateSourceAuto
	case updateSourceCN:
		return updateSourceCN
	case updateSourceGitHub:
		return updateSourceGitHub
	case updateSourceCustom:
		return updateSourceCustom
	default:
		return ""
	}
}

// isSafePublicHTTPSURL 校验外部镜像或下载前缀必须为公网 HTTPS 地址，防止配置回环/内网地址引发 SSRF。
func isSafePublicHTTPSURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Hostname() == "" {
		return false
	}
	if u.User != nil {
		return false
	}
	host := strings.ToLower(strings.Trim(u.Hostname(), "[]"))
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return false
		}
	}
	return true
}

// normalizeCustomMirrorPrefix 规范化并校验自定义反代前缀（必须为安全公网 HTTPS 且统一以 / 结尾）。
func normalizeCustomMirrorPrefix(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if !strings.HasSuffix(s, "/") {
		s += "/"
	}
	if !isSafePublicHTTPSURL(s) {
		return "", errors.New("invalid custom mirror prefix")
	}
	return s, nil
}

func (a *Server) updateSourceConfig() (mode, customMirror string) {
	mode = updateSourceAuto
	if a == nil {
		return mode, ""
	}
	a.cfgMu.Lock()
	rawMode := a.cfg.UpdateSource
	rawMirror := a.cfg.UpdateCustomMirror
	a.cfgMu.Unlock()
	if m := normalizeUpdateSourceMode(rawMode); m != "" {
		mode = m
	}
	if norm, err := normalizeCustomMirrorPrefix(rawMirror); err == nil {
		customMirror = norm
	}
	return mode, customMirror
}

// handleUpdateConfig 读写并持久化检查更新/下载线路偏好（auto | cn | github | custom）。
func (a *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		mode, mirror := a.updateSourceConfig()
		writeJSON(w, http.StatusOK, updateConfigPayload{
			OK:           true,
			Source:       mode,
			CustomMirror: mirror,
		})
	case http.MethodPost:
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "application/json") {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]any{"ok": false, "error": "content-type must be application/json"})
			return
		}
		var req struct {
			Source       string `json:"source"`
			CustomMirror string `json:"customMirror"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreFlowsInvalidJsonErr, "err", err)})
			return
		}
		mode := normalizeUpdateSourceMode(req.Source)
		if mode == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreUpdBadSource)})
			return
		}
		normMirror, err := normalizeCustomMirrorPrefix(req.CustomMirror)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreUpdBadCustomMirror)})
			return
		}
		if mode == updateSourceCustom && normMirror == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreUpdBadCustomMirror)})
			return
		}
		if normMirror != "" {
			if u, perr := url.Parse(normMirror); perr == nil && a.isSelfProxyURL(u) {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreUpdBadCustomMirror)})
				return
			}
		}
		a.cfgMu.Lock()
		a.cfg.UpdateSource = mode
		a.cfg.UpdateCustomMirror = normMirror
		a.cfgMu.Unlock()
		a.saveConfig()
		writeJSON(w, http.StatusOK, updateConfigPayload{
			OK:           true,
			Source:       mode,
			CustomMirror: normMirror,
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
	}
}

// buildUpdateMetaSources 按当前代理状态与线路偏好构造顺序探测源列表。
func buildUpdateMetaSources(mode, customMirror, proxyMode string) []updateMetaSource {
	if updateMetaSourcesOverride != nil {
		return updateMetaSourcesOverride(mode, customMirror, proxyMode)
	}
	// 兼容既有单测：当 updateCheckEndpoint 被覆写为本地 mock 地址时仅请求该端点。
	if updateCheckEndpoint != appver.LatestReleaseAPIURL() {
		return []updateMetaSource{
			{ID: "github_api", URL: updateCheckEndpoint, IsGitHubAP: true},
		}
	}

	fastly := updateMetaSource{ID: "jsdelivr_fastly", URL: appver.FastlyJsDelivrManifestURL()}
	cdn := updateMetaSource{ID: "jsdelivr_cdn", URL: appver.CDNJsDelivrManifestURL()}
	cnb := updateMetaSource{ID: "cnb", URL: appver.CNBManifestURL()}
	pages := updateMetaSource{ID: "pages", URL: appver.PagesManifestURL()}
	ghRaw := updateMetaSource{ID: "github_raw", URL: appver.GitHubRawManifestURL()}
	ghAPI := updateMetaSource{ID: "github_api", URL: appver.LatestReleaseAPIURL(), IsGitHubAP: true}

	switch mode {
	case updateSourceGitHub:
		return []updateMetaSource{ghRaw, ghAPI}
	case updateSourceCN:
		return []updateMetaSource{fastly, cdn, cnb, pages, ghRaw, ghAPI}
	case updateSourceCustom:
		var list []updateMetaSource
		if norm, err := normalizeCustomMirrorPrefix(customMirror); err == nil && norm != "" {
			list = append(list, updateMetaSource{
				ID:  "custom",
				URL: norm + appver.GitHubRawManifestURL(),
			})
		}
		list = append(list, fastly, cdn, cnb, pages, ghRaw, ghAPI)
		return list
	default: // auto
		if proxyMode == updateProxyUpstream || proxyMode == updateProxySystem {
			return []updateMetaSource{ghRaw, ghAPI, fastly, cdn, cnb, pages}
		}
		return []updateMetaSource{fastly, cdn, cnb, pages, ghRaw, ghAPI}
	}
}

// handleUpdateCheck 按代理感知 + 多源短超时顺序探测获取最新正式版并与当前版本比对。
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

	sourceMode, customMirror := a.updateSourceConfig()
	if qSrc := strings.TrimSpace(r.URL.Query().Get("source")); qSrc != "" {
		if m := normalizeUpdateSourceMode(qSrc); m != "" {
			sourceMode = m
		}
	}
	if qMirror := strings.TrimSpace(r.URL.Query().Get("customMirror")); qMirror != "" {
		if norm, err := normalizeCustomMirrorPrefix(qMirror); err == nil {
			customMirror = norm
		}
	}

	cli, proxyMode := a.newUpdateHTTPClient(updateCheckPerSourceTimeout)
	resp := updateCheckResponse{
		CurrentVersion:    curVer,
		CurrentIsDev:      curIsDev,
		ReleasesURL:       appver.ReleasesURL(),
		OS:                runtime.GOOS,
		Arch:              runtime.GOARCH,
		HostArch:          hostArch,
		Translated:        translated,
		DeviceLabel:       formatDeviceLabel(runtime.GOOS, runtime.GOARCH, hostArch, translated),
		UsedUpstreamProxy: proxyMode == updateProxyUpstream,
		ProxyMode:         proxyMode,
		SourceMode:        sourceMode,
		CustomMirror:      customMirror,
		NativeReveal:      currentRevealHook() != nil,
	}

	sources := buildUpdateMetaSources(sourceMode, customMirror, proxyMode)
	totalCtx, totalCancel := context.WithTimeout(r.Context(), updateCheckTotalTimeout)
	defer totalCancel()

	var (
		parsed      *parsedReleaseData
		hitSource   string
		lastErrMsg  string
		rateLimited bool
	)

	for _, src := range sources {
		if totalCtx.Err() != nil {
			break
		}
		p, rl, errMsg := a.fetchUpdateSource(totalCtx, r, cli, src, curVer)
		if p != nil {
			parsed = p
			hitSource = src.ID
			break
		}
		if rl {
			rateLimited = true
		}
		if errMsg != "" {
			lastErrMsg = errMsg
		}
	}

	if parsed == nil {
		resp.RateLimited = rateLimited
		if len(sources) == 1 && lastErrMsg != "" {
			resp.Error = lastErrMsg
		} else if rateLimited {
			resp.Error = a.tReq(r, i18n.KeyCoreUpdRateLimited)
		} else if lastErrMsg != "" {
			resp.Error = a.tReq(r, i18n.KeyCoreUpdAllSourcesFail, "err", lastErrMsg)
		} else {
			resp.Error = a.tReq(r, i18n.KeyCoreUpdNoRelease)
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	mirrors := sanitizeMirrors(parsed.Mirrors)
	if len(mirrors) == 0 {
		mirrors = appver.DefaultMirrors()
	}

	hasUpdate, isDev := appver.HasNewerVersion(curVer, parsed.Tag)
	resp.OK = true
	resp.CurrentIsDev = isDev
	resp.LatestVersion = parsed.Tag
	resp.HasUpdate = hasUpdate
	resp.ReleaseName = parsed.Name
	if resp.ReleaseName == "" {
		resp.ReleaseName = "qing " + resp.LatestVersion
	}
	resp.PublishedAt = parsed.PublishedAt
	resp.Notes = parsed.Notes
	resp.HTMLURL = parsed.HTMLURL
	if resp.HTMLURL == "" {
		resp.HTMLURL = resp.ReleasesURL
	}
	if parsed.ReleasesURL != "" {
		resp.ReleasesURL = parsed.ReleasesURL
	}
	resp.CNReleasesURL = parsed.CNReleasesURL
	resp.HitSource = hitSource
	resp.Mirrors = mirrors

	for i := range parsed.Assets {
		parsed.Assets[i].BrowserURL = pickBrowserDownloadURL(parsed.Assets[i], sourceMode, customMirror, mirrors, proxyMode)
	}
	markRecommendedAssets(parsed.Assets, runtime.GOOS, runtime.GOARCH, hostArch)
	resp.Assets = parsed.Assets

	a.updState.storeSnapshot(resp)
	writeJSON(w, http.StatusOK, resp)
}

func (a *Server) fetchUpdateSource(
	parentCtx context.Context,
	r *http.Request,
	cli *http.Client,
	src updateMetaSource,
	curVer string,
) (parsed *parsedReleaseData, rateLimited bool, errMsg string) {
	ctx, cancel := context.WithTimeout(parentCtx, updateCheckPerSourceTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return nil, false, a.tReq(r, i18n.KeyCoreUpdBuildReqFail, "err", err)
	}
	req.Header.Set("User-Agent", "qing/"+curVer)
	if src.IsGitHubAP {
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	} else {
		req.Header.Set("Accept", "application/json")
	}

	httpResp, err := cli.Do(req)
	if err != nil {
		return nil, false, a.tReq(r, i18n.KeyCoreUpdConnectFail, "err", err)
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode == http.StatusForbidden || httpResp.StatusCode == http.StatusTooManyRequests {
		return nil, true, a.tReq(r, i18n.KeyCoreUpdRateLimited)
	}
	if httpResp.StatusCode == http.StatusNotFound {
		return nil, false, a.tReq(r, i18n.KeyCoreUpdNoRelease)
	}
	if httpResp.StatusCode != http.StatusOK {
		return nil, false, a.tReq(r, i18n.KeyCoreUpdBadStatus, "status", httpResp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(httpResp.Body, updateCheckMaxBytes))
	if err != nil {
		return nil, false, a.tReq(r, i18n.KeyCoreUpdReadFail, "err", err)
	}

	p, perr := parseReleaseResponseBody(body)
	if perr != nil {
		if errors.Is(perr, errNoStableRelease) {
			return nil, false, a.tReq(r, i18n.KeyCoreUpdNoStable)
		}
		return nil, false, a.tReq(r, i18n.KeyCoreUpdParseFail, "err", perr)
	}
	return p, false, ""
}

var errNoStableRelease = errors.New("no stable release")

func parseReleaseResponseBody(body []byte) (*parsedReleaseData, error) {
	// 优先识别静态清单 latest.json（带 schemaVersion 与 tag 字段）。
	var manifest staticManifestPayload
	if err := json.Unmarshal(body, &manifest); err == nil && manifest.SchemaVersion >= 1 && strings.TrimSpace(manifest.Tag) != "" {
		tag := strings.TrimSpace(manifest.Tag)
		if sv, ok := appver.ParseSemver(tag); !ok || sv.Prerelease != "" {
			return nil, errNoStableRelease
		}
		assets := make([]updateAssetInfo, 0, len(manifest.Assets))
		for _, item := range manifest.Assets {
			name := strings.TrimSpace(item.Name)
			ghURL := strings.TrimSpace(item.GitHubURL)
			if name == "" || ghURL == "" {
				continue
			}
			kind, platform := classifyAsset(name)
			var cnURLs []string
			for _, u := range item.CNURLs {
				u = strings.TrimSpace(u)
				if u != "" {
					cnURLs = append(cnURLs, u)
				}
			}
			assets = append(assets, updateAssetInfo{
				Name:        name,
				Size:        item.Size,
				SHA256:      normalizeSHA256(item.SHA256),
				DownloadURL: ghURL,
				GitHubURL:   ghURL,
				CNURLs:      cnURLs,
				Kind:        kind,
				Platform:    platform,
			})
		}
		return &parsedReleaseData{
			Tag:           tag,
			Name:          strings.TrimSpace(manifest.Name),
			PublishedAt:   strings.TrimSpace(manifest.PublishedAt),
			Notes:         strings.TrimSpace(manifest.Notes),
			HTMLURL:       strings.TrimSpace(manifest.HTMLURL),
			ReleasesURL:   strings.TrimSpace(manifest.ReleasesURL),
			CNReleasesURL: strings.TrimSpace(manifest.CNReleasesURL),
			Mirrors:       manifest.Mirrors,
			Assets:        assets,
		}, nil
	}

	var rel githubReleasePayload
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, err
	}
	if rel.Draft || rel.Prerelease || strings.TrimSpace(rel.TagName) == "" {
		return nil, errNoStableRelease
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
			GitHubURL:   dl,
			Kind:        kind,
			Platform:    platform,
		})
	}
	return &parsedReleaseData{
		Tag:         strings.TrimSpace(rel.TagName),
		Name:        strings.TrimSpace(rel.Name),
		PublishedAt: strings.TrimSpace(rel.PublishedAt),
		Notes:       strings.TrimSpace(rel.Body),
		HTMLURL:     strings.TrimSpace(rel.HTMLURL),
		Assets:      assets,
	}, nil
}

func normalizeSHA256(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) != 64 {
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return ""
		}
	}
	return s
}

func sanitizeMirrors(raw []string) []string {
	var out []string
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		norm, err := normalizeCustomMirrorPrefix(item)
		if err != nil || norm == "" {
			continue
		}
		if _, ok := seen[norm]; ok {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out
}

func pickBrowserDownloadURL(asset updateAssetInfo, sourceMode, customMirror string, mirrors []string, proxyMode string) string {
	gh := strings.TrimSpace(asset.GitHubURL)
	if gh == "" {
		gh = strings.TrimSpace(asset.DownloadURL)
	}
	switch sourceMode {
	case updateSourceGitHub:
		return gh
	case updateSourceCustom:
		if customMirror != "" && gh != "" {
			return customMirror + gh
		}
	case updateSourceCN:
		if len(asset.CNURLs) > 0 {
			return asset.CNURLs[0]
		}
		if len(mirrors) > 0 && gh != "" {
			return mirrors[0] + gh
		}
	default: // auto
		if proxyMode == updateProxyUpstream || proxyMode == updateProxySystem {
			return gh
		}
		if len(asset.CNURLs) > 0 {
			return asset.CNURLs[0]
		}
		if len(mirrors) > 0 && gh != "" {
			return mirrors[0] + gh
		}
	}
	return gh
}

// newUpdateHTTPClient 构造用于检查更新和下载安装包的 HTTP 客户端：
// 出网优先级：qing 二级代理 → 非自身回环的系统代理 → 直连。
// 显式拦截指向本工具自身监听端口的代理，避免回环死锁。
func (a *Server) newUpdateHTTPClient(clientTimeout time.Duration) (*http.Client, string) {
	tr := &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{
			Timeout:   4 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout: 4 * time.Second,
	}
	proxyMode := updateProxyDirect
	if pu := a.safeUpstreamProxyURL(); pu != nil {
		tr.Proxy = http.ProxyURL(pu)
		proxyMode = updateProxyUpstream
	} else if sp := a.safeSystemProxyURL(); sp != nil {
		tr.Proxy = http.ProxyURL(sp)
		proxyMode = updateProxySystem
	}
	return &http.Client{
		Transport: tr,
		Timeout:   clientTimeout,
	}, proxyMode
}

func (a *Server) selfListenAddrs() []string {
	if a == nil {
		return nil
	}
	selfAddrs := make([]string, 0, 4)
	a.cfgMu.Lock()
	cfgAddr := listenAddr(a.cfg)
	written := strings.TrimSpace(a.cfg.SysProxyWritten)
	a.cfgMu.Unlock()
	if cfgAddr != "" {
		selfAddrs = append(selfAddrs, cfgAddr)
	}
	if a.srv != nil {
		if _, liveAddr := a.srv.Status(); liveAddr != "" {
			selfAddrs = append(selfAddrs, liveAddr)
		}
	}
	a.apiAddrMu.Lock()
	apiAddr := strings.TrimSpace(a.apiAddr)
	a.apiAddrMu.Unlock()
	if apiAddr != "" {
		selfAddrs = append(selfAddrs, apiAddr)
	}
	if written != "" {
		selfAddrs = append(selfAddrs, sysops.ProxyEndpoints(written)...)
	}
	return selfAddrs
}

func (a *Server) isSelfProxyURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	for _, sa := range a.selfListenAddrs() {
		if isProxySelfLoop(u, sa) {
			return true
		}
	}
	return false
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
	u, err := parseProxyURLCandidate(raw)
	if err != nil || u == nil {
		return nil
	}
	if a.isSelfProxyURL(u) {
		return nil
	}
	return u
}

// safeSystemProxyURL 读取操作系统代理或环境变量代理，并在确认非本工具自身端口后返回。
func (a *Server) safeSystemProxyURL() *url.URL {
	if enabled, raw := systemProxySnapshotFunc(); enabled && strings.TrimSpace(raw) != "" {
		if u := parseSystemProxyServerURL(raw); u != nil && !a.isSelfProxyURL(u) {
			return u
		}
	}
	for _, envKey := range []string{"HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy", "HTTP_PROXY", "http_proxy"} {
		val := strings.TrimSpace(os.Getenv(envKey))
		if val == "" {
			continue
		}
		if u, err := parseProxyURLCandidate(val); err == nil && u != nil && !a.isSelfProxyURL(u) {
			return u
		}
	}
	return nil
}

func parseProxyURLCandidate(raw string) (*url.URL, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("empty proxy")
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return nil, errors.New("invalid proxy url")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return u, nil
	default:
		return nil, errors.New("unsupported proxy scheme")
	}
}

// parseSystemProxyServerURL 解析 Windows WinINET / macOS 系统代理文本为标准代理 URL。
// 优先匹配 https=，其次 http=、socks=，以及纯 host:port 形式。
func parseSystemProxyServerURL(raw string) *url.URL {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil
	}
	if !strings.Contains(s, "=") {
		u, _ := parseProxyURLCandidate(s)
		return u
	}
	byProto := make(map[string]string, 3)
	for _, seg := range strings.Split(s, ";") {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		parts := strings.SplitN(seg, "=", 2)
		if len(parts) != 2 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(parts[0]))
		v := strings.TrimSpace(parts[1])
		if k != "" && v != "" {
			byProto[k] = v
		}
	}
	for _, key := range []string{"https", "http", "socks", "socks5"} {
		val, ok := byProto[key]
		if !ok {
			continue
		}
		if !strings.Contains(val, "://") {
			if key == "socks" || key == "socks5" {
				val = "socks5://" + val
			} else {
				val = "http://" + val
			}
		}
		if u, err := parseProxyURLCandidate(val); err == nil && u != nil {
			return u
		}
	}
	return nil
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
