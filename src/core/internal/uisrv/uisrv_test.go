package uisrv

import (
	"bytes"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qing/core/internal/appver"
	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
	"qing/core/internal/sysnet"
)

// newTestServerWithProxy builds a Server backed by a real proxy.Server
// + certmgr pointed at a temp dir. The proxy is NOT listening; we just
// need the Server object to satisfy the handleProxyConfig call path
// (which invokes srv.SetUpstreamProxy).
func newTestServerWithProxy(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	// j版：配置默认写入 %APPDATA%\qing，测试必须重定向到临时目录
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	p := proxy.New("127.0.0.1:0", cm)
	return New(p, cm, Config{
		ProxyType: "http",
		ListenIP:  "127.0.0.1",
		Port:      9000,
		Theme:     "dark",
		AutoDebug: false,
		// Don't actually start the proxy listener in tests
	})
}

// With configPath empty, New skips loadConfig/saveConfig — no disk state.
// Capturing ends up = true because autoDebugExplicit is false (老配置默认).
// We force it off so tests are deterministic:
func forceCapturingOff(t *testing.T, s *Server) {
	t.Helper()
	s.cfgMu.Lock()
	s.cfg.Capturing = false
	s.capturingExplicit = true
	s.cfgMu.Unlock()
}

func TestProxyConfig_PartialUpdate_PreservesBooleanSwitches(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	srv.cfgMu.Lock()
	srv.cfg.SystemProxy = true
	srv.cfg.AutoDecrypt = true
	srv.cfg.AutoDebug = false
	srv.cfg.UpstreamProxy = "http://old:8080"
	srv.cfgMu.Unlock()

	// POST only autoDebug — other booleans must survive
	body := `{"autoDebug": true}`
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	// i版：lanGuard 仅回环放行；httptest.NewRequest 默认伪造公网来源 192.0.2.1
	req.RemoteAddr = "127.0.0.1:1234"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d, body=%s", rec.Code, rec.Body.String())
	}

	var out struct {
		OK     bool   `json:"ok"`
		Config Config `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !out.Config.SystemProxy {
		t.Errorf("systemProxy should remain true after autoDebug-only POST, got %v", out.Config.SystemProxy)
	}
	if !out.Config.AutoDecrypt {
		t.Errorf("autoDecrypt should remain true after autoDebug-only POST, got %v", out.Config.AutoDecrypt)
	}
	if !out.Config.AutoDebug {
		t.Errorf("autoDebug should be true (was set in request), got %v", out.Config.AutoDebug)
	}
	if out.Config.UpstreamProxy != "http://old:8080" {
		t.Errorf("upstreamProxy should remain unchanged, got %q", out.Config.UpstreamProxy)
	}
}

func TestProxyConfig_ExplicitFalseOverrides(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	srv.cfgMu.Lock()
	srv.cfg.SystemProxy = true
	srv.cfg.AutoDebug = true
	srv.cfgMu.Unlock()

	// Explicitly set systemProxy to false → must override previous true
	body := `{"systemProxy": false}`
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	// i版：lanGuard 仅回环放行；httptest.NewRequest 默认伪造公网来源 192.0.2.1
	req.RemoteAddr = "127.0.0.1:1234"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d, body=%s", rec.Code, rec.Body.String())
	}

	var out struct {
		Config Config `json:"config"`
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	if out.Config.SystemProxy {
		t.Errorf("explicit false should override previous true, got %v", out.Config.SystemProxy)
	}
	if !out.Config.AutoDebug {
		t.Errorf("autoDebug (absent from request) should remain true, got %v", out.Config.AutoDebug)
	}
}

func TestProxyConfig_GetReturnsConfig(t *testing.T) {
	srv := newTestServerWithProxy(t)
	srv.cfgMu.Lock()
	srv.cfg.Theme = "system"
	srv.cfg.AutoDebug = true
	srv.cfgMu.Unlock()

	req := httptest.NewRequest(http.MethodGet, "/api/proxy/config", nil)
	rec := httptest.NewRecorder()
	// i版：lanGuard 仅回环放行；httptest.NewRequest 默认伪造公网来源 192.0.2.1
	req.RemoteAddr = "127.0.0.1:1234"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d", rec.Code)
	}
	var got Config
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Theme != "system" {
		t.Errorf("theme mismatch: %q", got.Theme)
	}
	if !got.AutoDebug {
		t.Errorf("autoDebug mismatch: %v", got.AutoDebug)
	}
}

func TestProxyConfig_RejectsBadJSON(t *testing.T) {
	srv := newTestServerWithProxy(t)
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader("{not-json"))
	// ：写接口现在必须声明 application/json（csrfGuard），否则会在中间件层被 415 挡下，
	// 测不到「body 非法 → 400」这条路径。
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	// i版：lanGuard 仅回环放行；httptest.NewRequest 默认伪造公网来源 192.0.2.1
	req.RemoteAddr = "127.0.0.1:1234"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rec.Code)
	}
}

func TestProxyConfig_MethodNotAllowed(t *testing.T) {
	srv := newTestServerWithProxy(t)
	req := httptest.NewRequest(http.MethodPut, "/api/proxy/config", nil)
	// 同上：先过 csrfGuard 的 Content-Type 校验，才能测到 handler 自己的 405
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	// i版：lanGuard 仅回环放行；httptest.NewRequest 默认伪造公网来源 192.0.2.1
	req.RemoteAddr = "127.0.0.1:1234"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("expected 405, got %d", rec.Code)
	}
}

func TestHealthEndpoint(t *testing.T) {
	srv := newTestServerWithProxy(t)
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	rec := httptest.NewRecorder()
	// i版：lanGuard 仅回环放行；httptest.NewRequest 默认伪造公网来源 192.0.2.1
	req.RemoteAddr = "127.0.0.1:1234"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d", rec.Code)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"status":"ok"`)) {
		t.Errorf("unexpected body: %s", rec.Body.String())
	}
	var out struct {
		Status      string `json:"status"`
		Version     string `json:"version"`
		RepoURL     string `json:"repoUrl"`
		ReleasesURL string `json:"releasesUrl"`
		IssuesURL   string `json:"issuesUrl"`
		DeviceLabel string `json:"deviceLabel"`
		GoVersion   string `json:"goVersion"`
		License     string `json:"license"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode health json: %v", err)
	}
	if out.Version != appver.Current() {
		t.Errorf("version = %q, want %q", out.Version, appver.Current())
	}
	if out.RepoURL != appver.RepoURL() {
		t.Errorf("repoUrl = %q, want %q", out.RepoURL, appver.RepoURL())
	}
	if out.ReleasesURL != appver.ReleasesURL() {
		t.Errorf("releasesUrl = %q, want %q", out.ReleasesURL, appver.ReleasesURL())
	}
	if out.IssuesURL != appver.IssuesNewURL() {
		t.Errorf("issuesUrl = %q, want %q", out.IssuesURL, appver.IssuesNewURL())
	}
	if strings.TrimSpace(out.DeviceLabel) == "" {
		t.Errorf("deviceLabel should not be empty")
	}
	if strings.TrimSpace(out.GoVersion) == "" {
		t.Errorf("goVersion should not be empty")
	}
	if out.License != appver.License {
		t.Errorf("license = %q, want %q", out.License, appver.License)
	}
}

func TestNetworkEndpoint(t *testing.T) {
	srv := newTestServerWithProxy(t)
	req := httptest.NewRequest(http.MethodGet, "/api/network", nil)
	rec := httptest.NewRecorder()
	// i版：lanGuard 仅回环放行；httptest.NewRequest 默认伪造公网来源 192.0.2.1
	req.RemoteAddr = "127.0.0.1:1234"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d", rec.Code)
	}
	var out struct {
		IPs    []sysnet.LocalIP `json:"ips"`
		Config Config           `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(out.IPs) == 0 {
		t.Errorf("expected at least one local IP, got none")
	}
}

func TestTheme_GetDefaults(t *testing.T) {
	srv := newTestServerWithProxy(t)
	req := httptest.NewRequest(http.MethodGet, "/api/theme", nil)
	rec := httptest.NewRecorder()
	// i版：lanGuard 仅回环放行；httptest.NewRequest 默认伪造公网来源 192.0.2.1
	req.RemoteAddr = "127.0.0.1:1234"
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d", rec.Code)
	}
	var out struct {
		Theme string `json:"theme"`
		Mode  string `json:"mode"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Mode != "dark" {
		t.Errorf("mode should default to 'dark', got %q", out.Mode)
	}
	if out.Theme != "dark" {
		t.Errorf("theme should default to 'dark', got %q", out.Theme)
	}
}

// ---- j版：证书页 Host 一致性校验 ----

func TestCertHostAllowed(t *testing.T) {
	cases := []struct {
		name     string
		listenIP string
		reqHost  string
		want     bool
	}{
		{"全网卡放行任意", "0.0.0.0", "192.168.1.100:9001", true},
		{"空监听放行", "", "192.168.1.100:9001", true},
		{"回环监听拒绝局域网", "127.0.0.1", "192.168.1.100:9001", false},
		{"主机匹配", "192.168.1.100", "192.168.1.100:9001", true},
		{"主机不匹配", "192.168.1.100", "192.168.1.20:9001", false},
		{"大小写不敏感", "192.168.1.100", "192.168.1.100:9001", true},
	}
	for _, c := range cases {
		if got := certHostAllowed(c.listenIP, c.reqHost); got != c.want {
			t.Errorf("%s: certHostAllowed(%q,%q)=%v want %v", c.name, c.listenIP, c.reqHost, got, c.want)
		}
	}
}

// TestLanGuard_CertHostCheck 走完整 Handler 链路验证局域网来源的 403/200。
func TestLanGuard_CertHostCheck(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	srv.cfgMu.Lock()
	srv.cfg.ListenIP = "192.168.1.100"
	srv.cfg.Port = 8888
	srv.cfgMu.Unlock()

	call := func(host string) int {
		req := httptest.NewRequest(http.MethodGet, "/cert", nil)
		req.RemoteAddr = "10.10.0.55:40023" // 模拟手机（局域网来源）
		if host != "" {
			req.Host = host
		}
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec.Code
	}
	if code := call("192.168.1.100:9001"); code != 200 {
		t.Errorf("Host 与监听一致应放行, got %d", code)
	}
	if code := call("192.168.1.20:9001"); code != 403 {
		t.Errorf("Host 与监听不一致应 403, got %d", code)
	}

	// 回环监听时手机访问一律拒绝（服务端拦截）
	srv.cfgMu.Lock()
	srv.cfg.ListenIP = "127.0.0.1"
	srv.cfgMu.Unlock()
	if code := call("192.168.1.100:9001"); code != 403 {
		t.Errorf("回环监听时局域网访问应 403, got %d", code)
	}
}

// TestProxyConfig_SysProxyMenuFields 验证 j版系统代理菜单字段与详情尺寸的持久化合并。
func TestProxyConfig_SysProxyMenuFields(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	body := `{"sysProxyAuto":true,"sysProxyRule":2,"sysProxyLoopback":false,"detailW":42,"detailH":35}`
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Config Config `json:"config"`
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	if !out.Config.SysProxyAuto || out.Config.SysProxyRule != 2 || out.Config.SysProxyLoopback {
		t.Errorf("菜单字段未生效: %+v", out.Config)
	}
	if out.Config.DetailW != 42 || out.Config.DetailH != 35 {
		t.Errorf("详情尺寸未生效: detailW=%v detailH=%v", out.Config.DetailW, out.Config.DetailH)
	}

	// 非法 rule/尺寸必须被忽略，沿用当前值
	body2 := `{"sysProxyRule":9,"detailW":5}`
	req2 := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(body2))
	req2.Header.Set("Content-Type", "application/json")
	req2.RemoteAddr = "127.0.0.1:1234"
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	json.Unmarshal(rec2.Body.Bytes(), &out)
	if out.Config.SysProxyRule != 2 {
		t.Errorf("非法 sysProxyRule 应被忽略, got %v", out.Config.SysProxyRule)
	}
	if out.Config.DetailW != 42 {
		t.Errorf("非法 detailW 应被忽略, got %v", out.Config.DetailW)
	}

	// jfix 防回归：布尔菜单字段显式 false 必须出现在 JSON 中（不能被 omitempty 省略），
	// 否则前端把 false 读成 undefined，无法把「配置回环」从关切回开。
	getReq := httptest.NewRequest(http.MethodGet, "/api/proxy/config", nil)
	getReq.RemoteAddr = "127.0.0.1:1234"
	getRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(getRec, getReq)
	raw := getRec.Body.String()
	if !strings.Contains(raw, `"sysProxyLoopback":false`) {
		t.Errorf("GET 配置应显式包含 sysProxyLoopback:false, body=%s", raw)
	}
	if !strings.Contains(raw, `"sysProxyAuto":true`) {
		t.Errorf("GET 配置应显式包含 sysProxyAuto:true, body=%s", raw)
	}
}

// 见 SPEC/ref §13
// 所以正确的 subjectHashOld 喂它必须得到 7536d200。
//
// 的 bug 就出在这里：原实现画蛇添足地对 Subject DER 做了
// 「RDN 的 SET→SEQUENCE、ATV 的 SEQUENCE→SET」重编码（canonicalDN），
// 对这张官方 CA 会算出 8b55956c、对本程序自己的 CA 会算出错误名字
// （用户实拿到 78efbf8d.0，正确值 72981d00）→ 安卓按文件名索引，证书等于没装。
// 本测试锁死算法，谁再加回那种改写就会立刻失败。
const legacyCASubjectDERHex = "308194310b300906035504061302434e3111300f06035504080c085368616e676861693111300f06035504070c085368616e6768616931153013060355040a0c0c52657161626c652c204c4c433148301b060355040b0c1468747470733a2f2f72657161626c652e636f6d2f302906035504030c2252657161626c6520434120284a756c20372c20323032362c20424530363941334629"

func TestSubjectHashOld_MatchesOfficialValue(t *testing.T) {
	raw, err := hex.DecodeString(legacyCASubjectDERHex)
	if err != nil {
		t.Fatal(err)
	}
	if got := subjectHashOfName(raw); got != 0x7536d200 {
		t.Fatalf("subjectHashOld 对 外部工具 官方 CA 应得 7536d200（其官方文件名），实际 %08x —— 算法被改坏了？", got)
	}
}

// 端到端：/api/cert/system 的文件名必须 = md5(本机 CA 的 Subject DER) 前 4 字节小端，
// 且内容为 PEM（安卓系统证书目录只认 PEM）。文件名错 = 系统不认这张 CA。
func TestCertSystemEndpoint_FilenameAndPEM(t *testing.T) {
	s := newTestServerWithProxy(t)

	rec := httptest.NewRecorder()
	s.handleCertSystem(rec, httptest.NewRequest(http.MethodGet, "/api/cert/system", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码应为 200，实际 %d", rec.Code)
	}

	body := rec.Body.String()
	if !strings.HasPrefix(body, "-----BEGIN CERTIFICATE-----") {
		head := body
		if len(head) > 40 {
			head = head[:40]
		}
		t.Fatalf("系统证书内容必须是 PEM，实际开头：%q", head)
	}

	cert, err := x509.ParseCertificate(s.certMgr.CADERBytes())
	if err != nil {
		t.Fatalf("解析本机 CA 失败: %v", err)
	}
	want := fmt.Sprintf("%08x.0", subjectHashOfName(cert.RawSubject))
	cd := rec.Header().Get("Content-Disposition")
	if !strings.Contains(cd, want) {
		t.Fatalf("文件名应为 %s（md5(RawSubject) 小端），实际 Content-Disposition=%q", want, cd)
	}
}
