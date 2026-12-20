package uisrv

import (
	"bytes"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCertDownloadMobileConfig(t *testing.T) {
	s := newTestServerWithProxy(t)

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/cert/download?format=mobileconfig", nil)
		s.handleCertDownload(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", method, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/x-apple-aspen-config" {
			t.Fatalf("%s Content-Type = %q, want application/x-apple-aspen-config", method, ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="qing-ca.mobileconfig"`) {
			t.Fatalf("%s Content-Disposition = %q", method, cd)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("%s Cache-Control = %q, want no-store", method, cc)
		}
		if method == http.MethodGet {
			body := rec.Body.String()
			if !strings.Contains(body, "com.apple.security.root") {
				t.Fatal("missing com.apple.security.root payload")
			}
			if strings.Contains(body, "PRIVATE KEY") {
				t.Fatal("mobileconfig must not contain private key")
			}
			start := strings.Index(body, "<data>")
			end := strings.Index(body, "</data>")
			if start < 0 || end <= start {
				t.Fatal("missing <data> section in mobileconfig")
			}
			b64 := strings.Map(func(r rune) rune {
				if r == '\n' || r == '\r' || r == '\t' || r == ' ' {
					return -1
				}
				return r
			}, body[start+len("<data>"):end])
			der, err := base64.StdEncoding.DecodeString(b64)
			if err != nil {
				t.Fatalf("decode base64 DER: %v", err)
			}
			if !bytes.Equal(der, s.certMgr.CADERBytes()) {
				t.Fatal("mobileconfig DER does not match server CA")
			}
		}
	}
}

func TestCertPortalHandler_MobileConfigAllowedAndRestricted(t *testing.T) {
	s := newTestServerWithProxy(t)
	h := s.CertPortalHandler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/cert/download?format=mobileconfig", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("portal mobileconfig status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/x-apple-aspen-config" {
		t.Fatalf("portal mobileconfig Content-Type = %q", ct)
	}

	deny := httptest.NewRecorder()
	h.ServeHTTP(deny, httptest.NewRequest(http.MethodGet, "/api/flows", nil))
	if deny.Code != http.StatusForbidden {
		t.Fatalf("portal /api/flows status = %d, want 403", deny.Code)
	}
}

func TestHandleMobileCert_InjectsFingerprintAndLinks(t *testing.T) {
	s := newTestServerWithProxy(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.10:9000/cert", nil)
	req.Header.Set("Accept-Language", "zh-CN")
	s.handleMobileCert(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("handleMobileCert status = %d, want 200", rec.Code)
	}
	html := rec.Body.String()
	info := s.certMgr.CAInfo()
	if len(info.SHA256) < 12 {
		t.Fatalf("unexpected CA SHA256: %q", info.SHA256)
	}
	for _, want := range []string{
		"/api/cert/download?format=mobileconfig",
		"/api/cert/download?format=crt",
		strings.ToUpper(info.SHA256[:12]),
		strings.ToUpper(info.SHA256),
		"未验证",
		"VPN与设备管理",
		"描述文件与设备管理",
		"限制 IP 地址追踪",
		"GODEBUG=tlsmlkem=0",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("mobile_cert.html missing %q", want)
		}
	}
	for _, leftover := range []string{
		"__PROXY_HOST__",
		"__PROXY_PORT__",
		"__PROXY_TYPE__",
		"__CA_SHA256_SHORT__",
		"__CA_SHA256__",
		"__I18N_",
		"__LANG__",
	} {
		if strings.Contains(html, leftover) {
			t.Fatalf("mobile_cert.html has unreplaced placeholder %q", leftover)
		}
	}
}

func TestHandleMobileCert_MultiLocale(t *testing.T) {
	s := newTestServerWithProxy(t)
	cases := []struct {
		url        string
		acceptLang string
		wantLang   string
		wantText   string
	}{
		{"http://192.168.1.10:9000/cert", "en-US,en;q=0.9", `lang="en"`, "Certificate Setup"},
		{"http://192.168.1.10:9000/cert?lang=ja", "en", `lang="ja"`, "ルート証明書インストール"},
		{"http://192.168.1.10:9000/cert?lang=ko", "zh-CN", `lang="ko"`, "루트 인증서 설치"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.url, nil)
		if tc.acceptLang != "" {
			req.Header.Set("Accept-Language", tc.acceptLang)
		}
		s.handleMobileCert(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.url, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, tc.wantLang) {
			t.Errorf("%s missing %q", tc.url, tc.wantLang)
		}
		if !strings.Contains(body, tc.wantText) {
			t.Errorf("%s missing %q", tc.url, tc.wantText)
		}
		if strings.Contains(body, "__I18N_") {
			t.Errorf("%s contains unreplaced __I18N_ placeholder", tc.url)
		}
	}
}
