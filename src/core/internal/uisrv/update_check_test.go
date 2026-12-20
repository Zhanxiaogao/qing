package uisrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"qing/core/internal/appver"
	"qing/core/internal/i18n"
	"testing"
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
