package uisrv

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"qing/core/internal/appver"
	"qing/core/internal/i18n"
	"qing/core/internal/testutil"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHandleUpdateCheck_NewVersionAndAssets(t *testing.T) {
	origEndpoint := updateCheckEndpoint
	origVer := appver.Version
	t.Cleanup(func() {
		updateCheckEndpoint = origEndpoint
		appver.Version = origVer
	})

	scheme := "https://"
	host := "example.invalid"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") == "" || r.Header.Get("User-Agent") == "" {
			t.Errorf("missing expected headers: Accept=%q UA=%q", r.Header.Get("Accept"), r.Header.Get("User-Agent"))
		}
		payload := map[string]any{
			"tag_name":     "v2.0.0",
			"name":         "qing v2.0.0",
			"body":         "### Highlights\n- New features",
			"html_url":     scheme + host + "/releases/tag/v2.0.0",
			"published_at": "2026-12-18T00:00:00Z",
			"draft":        false,
			"prerelease":   false,
			"assets": []map[string]any{
				{"name": "qing-v2.0.0-windows-amd64.zip", "size": 123456, "browser_download_url": scheme + host + "/win.zip"},
				{"name": "qing-v2.0.0-mac-arm64.zip", "size": 234567, "browser_download_url": scheme + host + "/mac.zip"},
				{"name": "SHA256SUMS.txt", "size": 512, "browser_download_url": scheme + host + "/sha.txt"},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer ts.Close()

	updateCheckEndpoint = ts.URL
	appver.Version = "v1.8.0"

	srv := &Server{}
	rec := httptest.NewRecorder()
	srv.handleUpdateCheck(rec, httptest.NewRequest(http.MethodGet, "/api/update/check", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var got updateCheckResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !got.OK || !got.HasUpdate || got.CurrentIsDev {
		t.Fatalf("unexpected flags: %+v", got)
	}
	if got.CurrentVersion != "v1.8.0" || got.LatestVersion != "v2.0.0" {
		t.Fatalf("versions = (%q, %q)", got.CurrentVersion, got.LatestVersion)
	}
	if got.DeviceLabel == "" || got.HostArch == "" {
		t.Fatalf("expected device metadata to be populated: %+v", got)
	}
	if len(got.Assets) != 3 {
		t.Fatalf("assets len = %d, want 3", len(got.Assets))
	}
	if got.Assets[0].Kind != "package" || got.Assets[0].Platform != "windows" {
		t.Fatalf("unexpected win asset classification: %+v", got.Assets[0])
	}
	if got.Assets[2].Kind != "checksum" {
		t.Fatalf("unexpected checksum classification: %+v", got.Assets[2])
	}
}

func TestHandleUpdateCheck_DevBuildAndRateLimit(t *testing.T) {
	origEndpoint := updateCheckEndpoint
	origVer := appver.Version
	t.Cleanup(func() {
		updateCheckEndpoint = origEndpoint
		appver.Version = origVer
	})

	t.Run("rate limited", func(t *testing.T) {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		}))
		defer ts.Close()

		updateCheckEndpoint = ts.URL
		appver.Version = "dev"

		srv := &Server{}
		rec := httptest.NewRecorder()
		srv.handleUpdateCheck(rec, httptest.NewRequest(http.MethodGet, "/api/update/check", nil))

		var got updateCheckResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if got.OK || !got.RateLimited || !got.CurrentIsDev || got.ReleasesURL == "" {
			t.Fatalf("unexpected rate-limit response: %+v", got)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		srv := &Server{}
		rec := httptest.NewRecorder()
		srv.handleUpdateCheck(rec, httptest.NewRequest(http.MethodPost, "/api/update/check", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
	})
}

func TestIsProxySelfLoop(t *testing.T) {
	u1 := &url.URL{Scheme: "http", Host: "127.0.0.1:9000"}
	if !isProxySelfLoop(u1, "127.0.0.1:9000") {
		t.Fatal("expected loopback self-port to be detected")
	}
	u2 := &url.URL{Scheme: "http", Host: "localhost:9000"}
	if !isProxySelfLoop(u2, "0.0.0.0:9000") {
		t.Fatal("expected localhost matching wildcard self-port to be detected")
	}
	u3 := &url.URL{Scheme: "http", Host: "127.0.0.1:7890"}
	if isProxySelfLoop(u3, "127.0.0.1:9000") {
		t.Fatal("different port should not be flagged as self-loop")
	}
}

func TestIsRecommendedAsset(t *testing.T) {
	if !isRecommendedAsset("qing-v1.8.0-windows-amd64.zip", "windows", "amd64") {
		t.Fatal("windows amd64 zip should be recommended")
	}
	if !isRecommendedAsset("qing-v1.0.0-win64.exe", "windows", "amd64") {
		t.Fatal("win64 exe should be recommended on windows/amd64")
	}
	if isRecommendedAsset("SHA256SUMS.txt", "windows", "amd64") {
		t.Fatal("SHA256SUMS.txt should not be recommended")
	}
	if isRecommendedAsset("LICENSE", "windows", "amd64") {
		t.Fatal("LICENSE should not be recommended")
	}
	if isRecommendedAsset("THIRD_PARTY_NOTICES.md", "windows", "amd64") {
		t.Fatal("THIRD_PARTY_NOTICES.md should not be recommended")
	}
	if isRecommendedAsset("qing-v1.0.0-windows-x86_64.zip", "windows", "386") {
		t.Fatal("x86_64 asset should not match 386")
	}
	if isRecommendedAsset("qing-v1.0.0-android-x86_64.apk", "windows", "amd64") {
		t.Fatal("android apk should not match windows")
	}
	if !isRecommendedAsset("qing-1.0.0-mac-arm64.zip", "darwin", "arm64") {
		t.Fatal("mac arm64 zip should be recommended")
	}
	if !isRecommendedAsset("qing-v1.0.0-mac-universal.dmg", "darwin", "arm64") {
		t.Fatal("mac universal dmg should be recommended on arm64")
	}
	if isRecommendedAsset("qing-1.0.0-mac-amd64.zip", "darwin", "arm64") {
		t.Fatal("mac amd64 zip should not be recommended on arm64")
	}
}

func TestClassifyAssetAndTranslatedFallback(t *testing.T) {
	cases := []struct {
		name     string
		wantKind string
		wantPlat string
	}{
		{"qing-v1.0.0-windows-amd64.zip", "package", "windows"},
		{"qing-1.0.0-mac-arm64.zip", "package", "macos"},
		{"qing-v1.0.0-android-arm64-v8a.apk", "package", "android"},
		{"SHA256SUMS.txt", "checksum", ""},
		{"LICENSE", "meta", ""},
		{"THIRD_PARTY_NOTICES.md", "meta", ""},
	}
	for _, tc := range cases {
		kind, plat := classifyAsset(tc.name)
		if kind != tc.wantKind || plat != tc.wantPlat {
			t.Errorf("classifyAsset(%q) = (%q, %q), want (%q, %q)", tc.name, kind, plat, tc.wantKind, tc.wantPlat)
		}
	}

	// Rosetta 2：macOS amd64 二进制运行在 arm64 宿主上，存在 arm64 包时应推荐 arm64。
	macAssets := []updateAssetInfo{
		{Name: "qing-1.0.0-mac-amd64.zip", Kind: "package", Platform: "macos"},
		{Name: "qing-1.0.0-mac-arm64.zip", Kind: "package", Platform: "macos"},
	}
	markRecommendedAssets(macAssets, "darwin", "amd64", "arm64")
	if macAssets[0].Recommended || !macAssets[1].Recommended {
		t.Fatalf("rosetta should prefer arm64 asset: %+v", macAssets)
	}

	// Windows ARM64 宿主运行 amd64 二进制，但发行版仅含 amd64 包时应回退推荐 amd64。
	winAssets := []updateAssetInfo{
		{Name: "qing-v1.0.0-windows-amd64.zip", Kind: "package", Platform: "windows"},
		{Name: "qing-1.0.0-mac-arm64.zip", Kind: "package", Platform: "macos"},
	}
	markRecommendedAssets(winAssets, "windows", "amd64", "arm64")
	if !winAssets[0].Recommended || winAssets[1].Recommended {
		t.Fatalf("windows arm64 without native pkg should fallback to amd64: %+v", winAssets)
	}

	wantTranslated := i18n.TActive(i18n.KeyCoreUpdRosettaLabel, "os", "macOS", "arch", "arm64", "bin", "amd64")
	if lbl := formatDeviceLabel("darwin", "amd64", "arm64", true); lbl != wantTranslated {
		t.Fatalf("unexpected translated label: %q (want %q)", lbl, wantTranslated)
	}
	if lbl := formatDeviceLabel("windows", "amd64", "amd64", false); lbl != "Windows · amd64" {
		t.Fatalf("unexpected native label: %q", lbl)
	}
}

func TestHandleUpdateCheck_ManifestFallbackAndProxyAwareness(t *testing.T) {
	origOverride := updateMetaSourcesOverride
	origSysProxy := systemProxySnapshotFunc
	origVer := appver.Version
	t.Cleanup(func() {
		updateMetaSourcesOverride = origOverride
		systemProxySnapshotFunc = origSysProxy
		appver.Version = origVer
	})

	appver.Version = "v1.1.0"
	systemProxySnapshotFunc = func() (bool, string) { return false, "" }

	var badHits atomic.Int32
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		badHits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer badSrv.Close()

	wantSHA := strings.Repeat("a", 64)
	goodSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]any{
			"schemaVersion": 1,
			"tag":           "v1.3.0",
			"name":          "qing v1.3.0",
			"publishedAt":   "2026-12-21T00:00:00Z",
			"notes":         "## 更新\n- 支持国内加速",
			"htmlUrl":       "https://github.com/qover12/qing/releases/tag/v1.3.0",
			"releasesUrl":   "https://github.com/qover12/qing/releases",
			"cnReleasesUrl": "https://example.com/cn/releases/tag/v1.3.0",
			"mirrors":       []string{"https://mirror-a.example.com/", "http://insecure.example.com/", "https://127.0.0.1/"},
			"assets": []map[string]any{
				{
					"name":      "qing-v1.3.0-windows-amd64.zip",
					"size":      1024,
					"sha256":    wantSHA,
					"githubUrl": "https://github.com/qover12/qing/releases/download/v1.3.0/qing-v1.3.0-windows-amd64.zip",
					"cnUrls":    []string{"https://example.com/cn/qing-v1.3.0-windows-amd64.zip"},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	}))
	defer goodSrv.Close()

	updateMetaSourcesOverride = func(mode, customMirror, proxyMode string) []updateMetaSource {
		return []updateMetaSource{
			{ID: "jsdelivr_fastly", URL: badSrv.URL},
			{ID: "cnb", URL: goodSrv.URL},
		}
	}

	srv := &Server{}
	rec := httptest.NewRecorder()
	srv.handleUpdateCheck(rec, httptest.NewRequest(http.MethodGet, "/api/update/check", nil))

	var got updateCheckResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !got.OK || !got.HasUpdate || got.LatestVersion != "v1.3.0" {
		t.Fatalf("unexpected resp: %+v", got)
	}
	if badHits.Load() != 1 {
		t.Fatalf("expected primary source to be tried once, got %d", badHits.Load())
	}
	if got.HitSource != "cnb" || got.ProxyMode != updateProxyDirect {
		t.Fatalf("hitSource=%q proxyMode=%q, want cnb/direct", got.HitSource, got.ProxyMode)
	}
	if len(got.Mirrors) != 1 || got.Mirrors[0] != "https://mirror-a.example.com/" {
		t.Fatalf("insecure/loopback mirrors should be filtered out, got %+v", got.Mirrors)
	}
	if len(got.Assets) != 1 || got.Assets[0].SHA256 != wantSHA || got.Assets[0].BrowserURL != "https://example.com/cn/qing-v1.3.0-windows-amd64.zip" {
		t.Fatalf("unexpected asset: %+v", got.Assets)
	}

	// 验证代理感知顺序：无代理优先国内源，有代理优先 GitHub 源。
	updateMetaSourcesOverride = nil
	directOrder := buildUpdateMetaSources(updateSourceAuto, "", updateProxyDirect)
	if len(directOrder) == 0 || directOrder[0].ID != "jsdelivr_fastly" {
		t.Fatalf("direct auto should prefer jsdelivr_fastly, got %+v", directOrder)
	}
	proxyOrder := buildUpdateMetaSources(updateSourceAuto, "", updateProxySystem)
	if len(proxyOrder) == 0 || proxyOrder[0].ID != "github_raw" {
		t.Fatalf("proxy auto should prefer github_raw, got %+v", proxyOrder)
	}
}

func TestSafeSystemProxyURL_SelfLoopBlocked(t *testing.T) {
	origSysProxy := systemProxySnapshotFunc
	t.Cleanup(func() { systemProxySnapshotFunc = origSysProxy })

	srv := &Server{
		cfg: Config{
			ListenIP:        "127.0.0.1",
			Port:            9000,
			SysProxyWritten: "127.0.0.1:9000",
		},
	}

	// 指向自身端口 9000 的系统代理必须拦截，防回环死锁。
	systemProxySnapshotFunc = func() (bool, string) {
		return true, "http=127.0.0.1:9000;https=127.0.0.1:9000"
	}
	if u := srv.safeSystemProxyURL(); u != nil {
		t.Fatalf("self-loop system proxy must be rejected, got %v", u)
	}

	// 指向外部代理端口 7890 时应安全复用。
	systemProxySnapshotFunc = func() (bool, string) {
		return true, "http=127.0.0.1:7890;https=127.0.0.1:7890"
	}
	u := srv.safeSystemProxyURL()
	if u == nil || u.Host != "127.0.0.1:7890" {
		t.Fatalf("expected external system proxy 127.0.0.1:7890, got %v", u)
	}
}

func TestHandleUpdateConfig_Validation(t *testing.T) {
	srv := &Server{}

	badCases := []struct {
		name string
		body string
	}{
		{"bad source", `{"source":"unknown"}`},
		{"http custom", `{"source":"custom","customMirror":"http://mirror.example.com/"}`},
		{"localhost custom", `{"source":"custom","customMirror":"https://localhost:8443/"}`},
		{"private ip custom", `{"source":"custom","customMirror":"https://192.168.1.5/"}`},
		{"empty custom", `{"source":"custom","customMirror":""}`},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/update/config", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			srv.handleUpdateConfig(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d, want 400, body=%s", rec.Code, rec.Body.String())
			}
		})
	}

	okReq := httptest.NewRequest(http.MethodPost, "/api/update/config", strings.NewReader(`{"source":"custom","customMirror":"https://proxy.example.com"}`))
	okReq.Header.Set("Content-Type", "application/json")
	okRec := httptest.NewRecorder()
	srv.handleUpdateConfig(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200, body=%s", okRec.Code, okRec.Body.String())
	}
	var cfg updateConfigPayload
	if err := json.Unmarshal(okRec.Body.Bytes(), &cfg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !cfg.OK || cfg.Source != updateSourceCustom || cfg.CustomMirror != "https://proxy.example.com/" {
		t.Fatalf("unexpected saved config: %+v", cfg)
	}
}

func TestUpdateDownload_FailoverVerifyAndReuse(t *testing.T) {
	origDirFn := updateDownloadsDirFunc
	origAllowLocal := updateAllowInsecureLocalURLForTest
	origSysProxy := systemProxySnapshotFunc
	t.Cleanup(func() {
		updateDownloadsDirFunc = origDirFn
		updateAllowInsecureLocalURLForTest = origAllowLocal
		systemProxySnapshotFunc = origSysProxy
	})

	systemProxySnapshotFunc = func() (bool, string) { return false, "" }
	updateAllowInsecureLocalURLForTest = true
	dlDir := t.TempDir()
	updateDownloadsDirFunc = func() (string, error) { return dlDir, nil }

	goodBody := []byte("verified-qing-release-binary-content")
	sum := sha256.Sum256(goodBody)
	goodSHA := hex.EncodeToString(sum[:])

	var badHits, goodHits atomic.Int32
	tamperedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		badHits.Add(1)
		_, _ = w.Write([]byte("tampered-corrupted-bytes"))
	}))
	defer tamperedSrv.Close()

	goodSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		goodHits.Add(1)
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(goodBody)
	}))
	defer goodSrv.Close()

	srv := &Server{}
	srv.updState.storeSnapshot(updateCheckResponse{
		OK:            true,
		LatestVersion: "v1.3.0",
		Assets: []updateAssetInfo{
			{
				Name:        "qing-v1.3.0-windows-amd64.zip",
				Size:        int64(len(goodBody)),
				SHA256:      goodSHA,
				DownloadURL: goodSrv.URL + "/good.zip",
				GitHubURL:   goodSrv.URL + "/good.zip",
				CNURLs:      []string{tamperedSrv.URL + "/bad.zip"},
				Kind:        "package",
				Platform:    "windows",
			},
			{
				Name:        "qing-v1.3.0-no-sha.zip",
				Size:        128,
				DownloadURL: goodSrv.URL + "/nosha.zip",
				GitHubURL:   goodSrv.URL + "/nosha.zip",
				Kind:        "package",
				Platform:    "windows",
			},
		},
	})

	// 1. 缺少 SHA256 必须拦截并返回 missingSha=true。
	reqNoSha := httptest.NewRequest(http.MethodPost, "/api/update/download/start", strings.NewReader(`{"name":"qing-v1.3.0-no-sha.zip"}`))
	reqNoSha.Header.Set("Content-Type", "application/json")
	recNoSha := httptest.NewRecorder()
	srv.handleUpdateDownloadStart(recNoSha, reqNoSha)
	var stNoSha updateDownloadStatus
	if err := json.Unmarshal(recNoSha.Body.Bytes(), &stNoSha); err != nil {
		t.Fatalf("unmarshal no-sha: %v", err)
	}
	if stNoSha.OK || !stNoSha.MissingSHA || stNoSha.OfficialURL == "" {
		t.Fatalf("missing SHA256 should block mirror download: %+v", stNoSha)
	}

	// 2. 首源篡改 → 自动删 .part 并切 GitHub 原链下载校验成功。
	reqStart := httptest.NewRequest(http.MethodPost, "/api/update/download/start", strings.NewReader(`{"name":"qing-v1.3.0-windows-amd64.zip","source":"cn"}`))
	reqStart.Header.Set("Content-Type", "application/json")
	recStart := httptest.NewRecorder()
	srv.handleUpdateDownloadStart(recStart, reqStart)
	if recStart.Code != http.StatusOK {
		t.Fatalf("start status=%d body=%s", recStart.Code, recStart.Body.String())
	}

	deadline := time.Now().Add(5 * time.Second)
	var finalSt updateDownloadStatus
	for time.Now().Before(deadline) {
		recSt := httptest.NewRecorder()
		srv.handleUpdateDownloadStatus(recSt, httptest.NewRequest(http.MethodGet, "/api/update/download/status", nil))
		_ = json.Unmarshal(recSt.Body.Bytes(), &finalSt)
		if finalSt.State == "done" || finalSt.State == "error" || finalSt.State == "cancelled" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalSt.State != "done" || !finalSt.Verified || finalSt.Reused {
		t.Fatalf("expected verified done status, got %+v", finalSt)
	}
	if badHits.Load() != 1 || goodHits.Load() != 1 {
		t.Fatalf("expected failover from tampered(%d) to good(%d)", badHits.Load(), goodHits.Load())
	}
	gotBytes, err := os.ReadFile(filepath.Join(dlDir, "qing-v1.3.0-windows-amd64.zip"))
	if err != nil || !bytes.Equal(gotBytes, goodBody) {
		t.Fatalf("downloaded file mismatch: err=%v len=%d", err, len(gotBytes))
	}
	if _, err := os.Stat(filepath.Join(dlDir, "qing-v1.3.0-windows-amd64.zip.part")); !os.IsNotExist(err) {
		t.Fatalf(".part file should not remain after promotion")
	}

	// 3. 再次点击下载同包：目标目录已存在校验通过的文件，应直接秒复用且不发请求。
	reqReuse := httptest.NewRequest(http.MethodPost, "/api/update/download/start", strings.NewReader(`{"name":"qing-v1.3.0-windows-amd64.zip","source":"cn"}`))
	reqReuse.Header.Set("Content-Type", "application/json")
	recReuse := httptest.NewRecorder()
	srv.handleUpdateDownloadStart(recReuse, reqReuse)
	var stReuse updateDownloadStatus
	if err := json.Unmarshal(recReuse.Body.Bytes(), &stReuse); err != nil {
		t.Fatalf("unmarshal reuse: %v", err)
	}
	if !stReuse.OK || stReuse.State != "done" || !stReuse.Reused || !stReuse.Verified {
		t.Fatalf("expected instant reuse, got %+v", stReuse)
	}
	if goodHits.Load() != 1 {
		t.Fatalf("reuse should not trigger network request, goodHits=%d", goodHits.Load())
	}
}

func TestUpdateDownload_HeaderTimeoutFailoverToNextSource(t *testing.T) {
	origDirFn := updateDownloadsDirFunc
	origAllowLocal := updateAllowInsecureLocalURLForTest
	origSysProxy := systemProxySnapshotFunc
	origHeaderTimeout := updateDownloadHeaderTimeout
	t.Cleanup(func() {
		updateDownloadsDirFunc = origDirFn
		updateAllowInsecureLocalURLForTest = origAllowLocal
		systemProxySnapshotFunc = origSysProxy
		updateDownloadHeaderTimeout = origHeaderTimeout
	})

	systemProxySnapshotFunc = func() (bool, string) { return false, "" }
	updateAllowInsecureLocalURLForTest = true
	updateDownloadHeaderTimeout = 120 * time.Millisecond
	dlDir := t.TempDir()
	updateDownloadsDirFunc = func() (string, error) { return dlDir, nil }

	goodBody := []byte("verified-qing-release-after-header-timeout")
	sum := sha256.Sum256(goodBody)
	goodSHA := hex.EncodeToString(sum[:])

	var hangHits, goodHits atomic.Int32
	unblockHang := make(chan struct{})
	defer close(unblockHang)

	hangSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hangHits.Add(1)
		select {
		case <-r.Context().Done():
		case <-unblockHang:
		}
	}))
	defer hangSrv.Close()

	goodSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		goodHits.Add(1)
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(goodBody)
	}))
	defer goodSrv.Close()

	srv := &Server{}
	srv.updState.storeSnapshot(updateCheckResponse{
		OK:            true,
		LatestVersion: "v1.3.0",
		Assets: []updateAssetInfo{
			{
				Name:        "qing-v1.3.0-mac-arm64.zip",
				Size:        int64(len(goodBody)),
				SHA256:      goodSHA,
				DownloadURL: goodSrv.URL + "/good.zip",
				GitHubURL:   goodSrv.URL + "/good.zip",
				CNURLs:      []string{hangSrv.URL + "/hang.zip"},
				Kind:        "package",
				Platform:    "macos",
			},
		},
	})

	reqStart := httptest.NewRequest(http.MethodPost, "/api/update/download/start", strings.NewReader(`{"name":"qing-v1.3.0-mac-arm64.zip","source":"cn"}`))
	reqStart.Header.Set("Content-Type", "application/json")
	recStart := httptest.NewRecorder()
	srv.handleUpdateDownloadStart(recStart, reqStart)
	if recStart.Code != http.StatusOK {
		t.Fatalf("start status=%d body=%s", recStart.Code, recStart.Body.String())
	}

	deadline := time.Now().Add(testutil.RelaxUpper(4 * time.Second))
	var finalSt updateDownloadStatus
	for time.Now().Before(deadline) {
		recSt := httptest.NewRecorder()
		srv.handleUpdateDownloadStatus(recSt, httptest.NewRequest(http.MethodGet, "/api/update/download/status", nil))
		_ = json.Unmarshal(recSt.Body.Bytes(), &finalSt)
		if finalSt.State == "done" || finalSt.State == "error" || finalSt.State == "cancelled" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalSt.State != "done" || !finalSt.Verified {
		t.Fatalf("expected failover to second source and done, got %+v", finalSt)
	}
	if hangHits.Load() != 1 || goodHits.Load() != 1 {
		t.Fatalf("expected failover from hanging(%d) to good(%d)", hangHits.Load(), goodHits.Load())
	}
}
