package uisrv

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
	"qing/core/internal/sysops"
)

func newCertGateServer(t *testing.T, gate bool) (*Server, string) {
	t.Helper()
	// 注入可控的「已验证且未安装」检测桩：保证在无系统根存储接口的 Linux CI 上与 Windows 行为一致。
	origChecker := defaultCertChecker
	defaultCertChecker = func(string) sysops.CertTrustStatus {
		return sysops.CertTrustStatus{Installed: false, Verified: true}
	}
	t.Cleanup(func() { defaultCertChecker = origChecker })

	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	p := proxy.New("127.0.0.1:0", cm)
	s := New(p, cm, Config{
		ProxyType:            "http",
		ListenIP:             "127.0.0.1",
		Port:                 9000,
		AutoDecrypt:          true,
		Theme:                "dark",
		EnforceCertTrustGate: gate,
	})
	return s, dir
}

func TestCertEndpoint_ReturnsMetadataAndTrustStatus(t *testing.T) {
	s, _ := newCertGateServer(t, true)
	s.certChecker = func(string) sysops.CertTrustStatus {
		return sysops.CertTrustStatus{Installed: false, Verified: true}
	}
	s.invalidateCertTrustCache()

	rec := httptest.NewRecorder()
	s.handleCert(rec, httptest.NewRequest(http.MethodGet, "/api/cert?refresh=1", nil))
	if rec.Code != 200 {
		t.Fatalf("GET /api/cert status=%d body=%s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["path"] == "" || body["pem"] == "" {
		t.Fatalf("path/pem 不应为空: %+v", body)
	}
	if body["sha1"] == "" || body["sha256"] == "" || body["subject"] == "" {
		t.Fatalf("CA 元信息缺失: %+v", body)
	}
	if body["verified"] != true || body["installed"] != false {
		t.Fatalf("trust 状态不对: %+v", body)
	}
}

func TestCertGate_FirstStartDefaultsOffWhenCertNotInstalled(t *testing.T) {
	// 临时目录的随机 CA 肯定未装入系统根存储，gate=true 时首次启动应自动关闭 autoDecrypt
	s, _ := newCertGateServer(t, true)
	if s.sslProxyingEnabled() {
		t.Fatalf("首次启动且未装证书时，自动解密应默认关闭")
	}
}

func TestCertGate_BlocksEnableWithoutCertAndAllowsForceOrInstalled(t *testing.T) {
	s, _ := newCertGateServer(t, true)
	installed := false
	s.certChecker = func(string) sysops.CertTrustStatus {
		if installed {
			return sysops.CertTrustStatus{Installed: true, Verified: true, Store: "user"}
		}
		return sysops.CertTrustStatus{Installed: false, Verified: true}
	}
	s.invalidateCertTrustCache()

	// 1) 未装证书直接开启 ⇒ 返回 needCert:true, ok:false, autoDecrypt:false
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/autodecrypt", bytes.NewReader([]byte(`{"enable":true}`)))
	req.Header.Set("Content-Type", "application/json")
	s.handleAutoDecrypt(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var r1 map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &r1); err != nil {
		t.Fatal(err)
	}
	if r1["ok"] != false || r1["needCert"] != true || r1["autoDecrypt"] != false {
		t.Fatalf("未装证书开启应被拦截: %+v", r1)
	}
	if s.sslProxyingEnabled() {
		t.Fatalf("拦截后服务端状态仍应为关闭")
	}

	// 2) 带 force:true 开启 ⇒ 允许开启且 forced:true
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/autodecrypt", bytes.NewReader([]byte(`{"enable":true,"force":true}`)))
	req2.Header.Set("Content-Type", "application/json")
	s.handleAutoDecrypt(rec2, req2)
	var r2 map[string]any
	_ = json.Unmarshal(rec2.Body.Bytes(), &r2)
	if r2["ok"] != true || r2["autoDecrypt"] != true || r2["forced"] != true {
		t.Fatalf("force 开启应成功: %+v", r2)
	}

	// 关闭后模拟证书已安装
	recOff := httptest.NewRecorder()
	reqOff := httptest.NewRequest(http.MethodPost, "/api/autodecrypt", bytes.NewReader([]byte(`{"enable":false}`)))
	reqOff.Header.Set("Content-Type", "application/json")
	s.handleAutoDecrypt(recOff, reqOff)

	installed = true
	s.invalidateCertTrustCache()

	// 3) 证书已安装后不带 force 开启 ⇒ 正常开启
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPost, "/api/autodecrypt", bytes.NewReader([]byte(`{"enable":true}`)))
	req3.Header.Set("Content-Type", "application/json")
	s.handleAutoDecrypt(rec3, req3)
	var r3 map[string]any
	_ = json.Unmarshal(rec3.Body.Bytes(), &r3)
	if r3["ok"] != true || r3["autoDecrypt"] != true || r3["certInstalled"] != true || r3["forced"] != false {
		t.Fatalf("已装证书开启应成功: %+v", r3)
	}
}

func TestCertGate_RespectsExistingSSLProxyingFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QING_CONFIG_DIR", dir)
	cfg := proxy.DefaultSSLProxyingConfig()
	cfg.IsEnabled = true
	raw, _ := json.Marshal(cfg)
	if err := os.WriteFile(filepath.Join(dir, sslProxyingFileName), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := proxy.New("127.0.0.1:0", cm)
	s := New(p, cm, Config{
		ProxyType:            "http",
		ListenIP:             "127.0.0.1",
		Port:                 9000,
		AutoDecrypt:          true,
		Theme:                "dark",
		EnforceCertTrustGate: true,
	})
	if !s.sslProxyingEnabled() {
		t.Fatalf("已有 sslproxying.json 时不应被首次启动逻辑覆盖")
	}
}

func TestCertInstall_SkipsWhenAlreadyInstalledUnlessForced(t *testing.T) {
	s, _ := newCertGateServer(t, true)
	status := sysops.CertTrustStatus{Installed: true, Verified: true, Store: "user"}
	installCalls := 0
	s.certChecker = func(string) sysops.CertTrustStatus { return status }
	s.certInstaller = func(string) error {
		installCalls++
		status.Installed = true
		status.Verified = true
		return nil
	}
	s.invalidateCertTrustCache()

	post := func(body string) (int, map[string]any) {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/cert/install", bytes.NewReader([]byte(body)))
		req.Header.Set("Content-Type", "application/json")
		s.handleCertInstall(rec, req)
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("unmarshal: %v body=%s", err, rec.Body.String())
		}
		return rec.Code, out
	}

	// 1) 已安装且未传 force ⇒ 幂等跳过，不触发底层安装
	code, r1 := post(`{}`)
	if code != 200 || r1["ok"] != true || r1["alreadyInstalled"] != true || installCalls != 0 {
		t.Fatalf("已安装未 force 应直接跳过: code=%d calls=%d body=%+v", code, installCalls, r1)
	}

	// 2) 已安装但显式传 force:true ⇒ 执行重装
	code, r2 := post(`{"force":true}`)
	if code != 200 || r2["ok"] != true || r2["alreadyInstalled"] != false || installCalls != 1 {
		t.Fatalf("force=true 应触发重装: code=%d calls=%d body=%+v", code, installCalls, r2)
	}

	// 3) 未安装且可验证 ⇒ 正常安装
	status = sysops.CertTrustStatus{Installed: false, Verified: true}
	s.invalidateCertTrustCache()
	code, r3 := post(`{}`)
	if code != 200 || r3["ok"] != true || r3["alreadyInstalled"] != false || installCalls != 2 {
		t.Fatalf("未安装应正常触发安装: code=%d calls=%d body=%+v", code, installCalls, r3)
	}

	// 4) 无法验证环境（如 Linux 桩）⇒ 不拦截，正常尝试安装
	status = sysops.CertTrustStatus{Installed: false, Verified: false}
	s.invalidateCertTrustCache()
	code, r4 := post(`{}`)
	if code != 200 || r4["ok"] != true || r4["alreadyInstalled"] != false || installCalls != 3 {
		t.Fatalf("无法验证环境应允许尝试安装: code=%d calls=%d body=%+v", code, installCalls, r4)
	}
}
