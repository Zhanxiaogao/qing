package uisrv

// CSRF 加固与代理访问控制配置的回归测试。
//
// 背景（原报告 B2）：/api/* 的写接口此前不校验 Content-Type、也没有 token，
// 浏览器的「简单请求」不触发 CORS 预检，因此本机任意网页都能静默改写本程序状态
// （关抓包开关、切主题、改系统代理）。CORS 只约束「读响应」，管不了请求被处理。

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func csrfProbe(srv *Server, method, path, contentType, origin string) int {
	var body io.Reader
	if method == http.MethodPost || method == http.MethodPut {
		body = strings.NewReader("{}")
	}
	req := httptest.NewRequest(method, path, body)
	req.RemoteAddr = "127.0.0.1:12345" // 回环来源：过 lanGuard，直达 csrfGuard
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec.Code
}

// 浏览器「简单请求」能用的三种 Content-Type 全部必须被拒。
func TestCSRF_SimpleRequestContentTypesRejected(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	for _, ct := range []string{
		"text/plain",
		"text/plain;charset=UTF-8",
		"application/x-www-form-urlencoded",
		"multipart/form-data; boundary=xxx",
		"", // 完全不声明
	} {
		if got := csrfProbe(srv, http.MethodPost, "/api/capturing", ct, ""); got != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Type=%q 时状态码 = %d，期望 415（简单请求必须被挡）", ct, got)
		}
	}
}

// 跨源 Origin 的写请求必须被拒（CORS 只挡读响应，挡不住请求被处理）。
func TestCSRF_CrossOriginWriteRejected(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	for _, origin := range []string{
		"http://evil.example.com",
		"http://localhost:3000", // 本机但非本程序 UI 端口
		"https://127.0.0.1:9001",
		"null",
	} {
		if got := csrfProbe(srv, http.MethodPost, "/api/capturing",
			"application/json", origin); got != http.StatusForbidden {
			t.Errorf("Origin=%q 时状态码 = %d，期望 403", origin, got)
		}
	}
}

// 本程序 UI 自己的写请求必须照常放行（否则整个界面都点不动了）。
func TestCSRF_LocalUIWriteAllowed(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	got := csrfProbe(srv, http.MethodPost, "/api/capturing",
		"application/json; charset=utf-8", "http://127.0.0.1:9001")
	if got == http.StatusUnsupportedMediaType || got == http.StatusForbidden {
		t.Fatalf("本机 UI 的写请求被误拒：status=%d", got)
	}

	// 不带 Origin（curl 等本机工具）也应放行 —— 加固针对浏览器，不是针对本机 CLI
	if got := csrfProbe(srv, http.MethodPost, "/api/capturing", "application/json", ""); got >= 400 {
		t.Fatalf("本机 CLI 写请求被误拒：status=%d", got)
	}
}

// 读请求不受影响（不能把整个界面读挂了）。
func TestCSRF_ReadsUnaffected(t *testing.T) {
	srv := newTestServerWithProxy(t)
	for _, p := range []string{"/api/health", "/api/proxy/config", "/api/cert"} {
		if got := csrfProbe(srv, http.MethodGet, p, "", "http://evil.example.com"); got != http.StatusOK {
			// /api/cert 可能因证书未生成返回别的 2xx/5xx，这里只要求「不是被 csrf 挡」
			if got == http.StatusUnsupportedMediaType || got == http.StatusForbidden {
				t.Errorf("GET %s 被 csrfGuard 误挡：status=%d", p, got)
			}
		}
	}
}

// OPTIONS 预检仍由 cors 直接应答（204），不进 csrfGuard。
func TestCSRF_OptionsPreflightUnaffected(t *testing.T) {
	srv := newTestServerWithProxy(t)
	req := httptest.NewRequest(http.MethodOptions, "/api/capturing", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Origin", "http://127.0.0.1:9001")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("预检状态码 = %d，期望 204", rec.Code)
	}
}

// 手机端设备推送通道（/qing/*）不完全豁免，但必须不被 Content-Type 校验挡住。
func TestCSRF_QingDeviceChannelExemptFromJSONRequirement(t *testing.T) {
	srv := newTestServerWithProxy(t)
	got := csrfProbe(srv, http.MethodPost, "/qing/appinfo", "application/octet-stream", "")
	if got == http.StatusUnsupportedMediaType {
		t.Fatalf("/qing/* 是设备推送通道，不应要求 application/json（status=%d）", got)
	}
}

// csrfProbeHost 与 csrfProbe 相同，但可显式指定 Host（用于同源判定相关用例）。
func csrfProbeHost(srv *Server, method, path, contentType, origin, host string) int {
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Host = host
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec.Code
}

// 管理端口不是 9001 时（cmd/core -api 可配），界面自己的写请求必须仍然放行 ——
// 否则用户一改端口，整个界面就点不动了。
func TestCSRF_CustomUIPortSelfWriteAllowed(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	got := csrfProbeHost(srv, http.MethodPost, "/api/capturing", "application/json",
		"http://127.0.0.1:19291", "127.0.0.1:19291")
	if got == http.StatusForbidden || got == http.StatusUnsupportedMediaType {
		t.Fatalf("自定义管理端口下本机 UI 写请求被误拒：status=%d", got)
	}
}

// DNS rebinding 形态：页面来自 evil.com（解析后指向 127.0.0.1），
// 此时 Origin 与 Host 都是 evil.com —— 主机部分不是回环字面量，必须拒。
func TestCSRF_DNSRebindingOriginRejected(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	got := csrfProbeHost(srv, http.MethodPost, "/api/capturing", "application/json",
		"http://evil.com:9001", "evil.com:9001")
	if got != http.StatusForbidden {
		t.Fatalf("rebinding 形态写请求状态码 = %d，期望 403", got)
	}
}

// 本机其它端口上的页面（例如 127.0.0.1:3000 的开发服务器）不能写：
// Origin 与请求的 Host 不同源。
func TestCSRF_OtherLocalPortRejected(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	got := csrfProbeHost(srv, http.MethodPost, "/api/capturing", "application/json",
		"http://127.0.0.1:3000", "127.0.0.1:9001")
	if got != http.StatusForbidden {
		t.Fatalf("本机其它端口页面写请求状态码 = %d，期望 403", got)
	}
}

// 代理访问控制配置：非法白名单必须 400 且整条回滚，不能出现「界面显示已生效、实际没生效」。
func TestProxyConfig_InvalidAllowClientsRejectedAndRolledBack(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	srv.cfgMu.Lock()
	srv.cfg.ProxyAllowClients = "192.168.1.0/24"
	srv.cfgMu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config",
		strings.NewReader(`{"proxyAllowClients":"192.168.1.0/24, not-an-ip"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法白名单状态码 = %d，期望 400（body=%s）", rec.Code, rec.Body.String())
	}
	srv.cfgMu.Lock()
	got := srv.cfg.ProxyAllowClients
	srv.cfgMu.Unlock()
	if got != "192.168.1.0/24" {
		t.Fatalf("非法输入后配置未回滚：ProxyAllowClients = %q", got)
	}
	if srv.srv.ProxyAllowClients() != "192.168.1.0/24" {
		t.Fatalf("非法输入后代理侧生效值未回滚：%q", srv.srv.ProxyAllowClients())
	}
}

// 合法配置要能落库并被代理侧接受。
func TestProxyConfig_ProxyAuthAndAllowClientsApplied(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	body := `{"proxyAuthUser":"alice","proxyAuthPass":"s3cr3t","proxyAllowClients":"10.0.0.0/8,192.168.1.5"}`
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("状态码 = %d，期望 200（body=%s）", rec.Code, rec.Body.String())
	}

	var out struct {
		Config Config `json:"config"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if out.Config.ProxyAuthUser != "alice" {
		t.Errorf("proxyAuthUser = %q，期望 alice", out.Config.ProxyAuthUser)
	}
	if !srv.srv.ProxyAuthEnabled() {
		t.Error("代理侧未启用认证（配置未生效）")
	}
	if !strings.Contains(srv.srv.ProxyAllowClients(), "10.0.0.0/8") {
		t.Errorf("代理侧白名单 = %q，期望含 10.0.0.0/8", srv.srv.ProxyAllowClients())
	}
}

// AI 独立功能 / 设备管理新增的写接口同样必须受 CSRF 保护：
// 简单请求（无 application/json）一律 415，声明 JSON 后不得被 415/403 误挡。
func TestCSRF_AIAndDeviceWriteEndpoints(t *testing.T) {
	srv := newTestServerWithProxy(t)
	cases := []struct{ method, path string }{
		{http.MethodPost, "/api/devices/sync"},
		{http.MethodPut, "/api/devices"},
		{http.MethodPost, "/api/mcp/ai-independent"},
		{http.MethodPost, "/api/mcp/ai-proxy"},
		{http.MethodPost, "/api/mcp/ai-sessions"},
		{http.MethodDelete, "/api/mcp/ai-sessions?id=x"},
		{http.MethodDelete, "/api/mcp/ai-independent/rules"},
		{http.MethodPost, "/api/mcp/ai-independent/revert"},
	}
	for _, c := range cases {
		if got := csrfProbe(srv, c.method, c.path, "text/plain", ""); got != http.StatusUnsupportedMediaType {
			t.Errorf("%s %s 简单请求状态码 = %d，期望 415", c.method, c.path, got)
		}
		if got := csrfProbe(srv, c.method, c.path, "application/json", ""); got == http.StatusUnsupportedMediaType || got == http.StatusForbidden {
			t.Errorf("%s %s 合法 JSON 写请求被误拒：status=%d", c.method, c.path, got)
		}
	}
}

// 前端「无 body 的写调用」最容易漏 Content-Type（浏览器不会自动带），后端 csrfGuard 只看头。
// 这里对 index.html 及全部 web/js/*.js 模块做定点静态扫描，守住已修复的写调用路径。
func TestIndexHTMLWriteCallsCarryJSONHeader(t *testing.T) {
	baseDir := "."
	if _, err := os.Stat(filepath.Join(baseDir, "index.html")); err != nil {
		// 若测试二进制以模块根目录为 CWD 启动，兜底定位到 internal/uisrv。
		baseDir = filepath.Join("internal", "uisrv")
	}
	var sb strings.Builder
	b, err := os.ReadFile(filepath.Join(baseDir, "index.html"))
	if err != nil {
		t.Fatalf("读 index.html 失败: %v", err)
	}
	sb.Write(b)
	sb.WriteByte('\n')
	if entries, err := os.ReadDir(filepath.Join(baseDir, "web", "js")); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".js") {
				continue
			}
			jb, err := os.ReadFile(filepath.Join(baseDir, "web", "js", e.Name()))
			if err != nil {
				t.Fatalf("读 web/js/%s 失败: %v", e.Name(), err)
			}
			sb.Write(jb)
			sb.WriteByte('\n')
		}
	}
	src := sb.String()
	checks := []struct{ name, anchor string }{
		{"断点替换体还原", "bpBodyURL(p.id, side, one), {method:'DELETE'"},
		{"清空卡顿日志", "fetch(P + '/api/jank/clear', { method:'POST'"},
		{"设备刷新", "fetch(CORE + '/api/devices/sync', { method:'POST'"},
		{"结束调试会话", "fetch(CORE + '/api/mcp/ai-sessions?id=' + encodeURIComponent(id), {method:'DELETE'"},
		{"清空 AI 配置", "fetch(CORE + '/api/mcp/ai-independent/rules', {method:'DELETE'"},
		{"删除单条 AI 规则", "+ '&id=' + encodeURIComponent(id), {method:'DELETE'"},
	}
	for _, c := range checks {
		i := strings.Index(src, c.anchor)
		if i < 0 {
			t.Fatalf("%s：找不到锚点（代码可能改了，请同步更新本测试）", c.name)
		}
		end := strings.IndexByte(src[i:], '\n')
		if end < 0 {
			end = len(src) - i
		}
		line := src[i : i+end]
		if !strings.Contains(line, "'Content-Type'") || !strings.Contains(line, "'application/json'") {
			t.Errorf("%s：写调用未带 Content-Type: application/json（会 415）：%s", c.name, line)
		}
	}
}
