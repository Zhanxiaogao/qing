package uisrv

// 模块 2（全量后端接口审计）的接口契约回归测试。
//
// 覆盖三件被实锤的事：
//  1. 无 body 的写请求（DELETE / POST）浏览器不会补 Content-Type: application/json，
//     内核 csrfGuard 直接 415 —— 前端漏一个头，整条功能就是死的；
//  2. /api/mcp 是只读端点（POST/PUT 一律 405），写接口在 /api/mcp/tokens；
//  3. CORS 必须按「请求自身的 Host」认同源，否则管理端口不是 9001 时界面读不到数据。

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 临时绕行的 DELETE 没有 body：带 application/json 才允许通过 csrfGuard。
func TestCSRF_AutoBypassDeleteNeedsJSONContentType(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	for _, path := range []string{
		"/api/sslproxying/autobypass?host=a.example.com&match=1",
		"/api/sslproxying/autobypass?host=a.example.com",
		"/api/sslproxying/autobypass?all=1",
	} {
		if got := csrfProbe(srv, http.MethodDelete, path, "", ""); got != http.StatusUnsupportedMediaType {
			t.Errorf("DELETE %s 不带 Content-Type 时状态码 = %d，期望 415", path, got)
		}
		if got := csrfProbe(srv, http.MethodDelete, path, "application/json", ""); got == http.StatusUnsupportedMediaType || got == http.StatusForbidden {
			t.Errorf("DELETE %s 带 JSON 头被误拒：status=%d", path, got)
		}
	}
}

// TUN 启停是 POST + 空 body：不带头会被 415，方法不对必须 405。
// 这里只打不会真的建网卡的分支（config/405/415），避免测试机被改路由。
func TestCSRF_TUNWriteContract(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	for _, p := range []string{"/api/tun/start", "/api/tun/stop", "/api/tun/config", "/api/tun/recover"} {
		if got := csrfProbe(srv, http.MethodPost, p, "", ""); got != http.StatusUnsupportedMediaType {
			t.Errorf("POST %s 不带 Content-Type 时状态码 = %d，期望 415", p, got)
		}
	}
	// start / stop / recover 只接受 POST；config 是 POST 写 + GET 读的双方法端点。
	for _, p := range []string{"/api/tun/start", "/api/tun/stop", "/api/tun/recover"} {
		if got := csrfProbe(srv, http.MethodGet, p, "", ""); got != http.StatusMethodNotAllowed {
			t.Errorf("GET %s 状态码 = %d，期望 405（写接口不接受 GET）", p, got)
		}
	}
	if got := csrfProbe(srv, http.MethodGet, "/api/tun/config", "", ""); got != http.StatusOK {
		t.Errorf("GET /api/tun/config 状态码 = %d，期望 200（读当前配置）", got)
	}

	// 带 JSON 头的正常写请求必须走到 handler，且响应必须是 JSON
	// （前端此前直接 r.json()，非 JSON 响应会抛 SyntaxError）。
	req := httptest.NewRequest(http.MethodPost, "/api/tun/config", strings.NewReader(`{"includeProcesses":[]}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/tun/config 带 JSON 时状态码 = %d，期望 200（body=%s）", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("TUN 配置响应不是 JSON: %v（body=%s）", err, rec.Body.String())
	}
	if ok, _ := out["ok"].(bool); !ok {
		t.Fatalf("TUN 配置响应缺少 ok=true: %s", rec.Body.String())
	}

	// 验证局部补丁合并不会把其他已修改字段静默重置为默认值
	req1 := httptest.NewRequest(http.MethodPost, "/api/tun/config", strings.NewReader(`{"dnsUpstream":"1.1.1.1:53","ipv6Enabled":false}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.RemoteAddr = "127.0.0.1:12345"
	rec1 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("POST /api/tun/config 设置 DNS 失败: %d", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/tun/config", strings.NewReader(`{"excludeProcesses":["wechat.exe"]}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.RemoteAddr = "127.0.0.1:12345"
	rec2 := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("POST /api/tun/config 更新过滤列表失败: %d", rec2.Code)
	}
	var out2 struct {
		OK     bool `json:"ok"`
		Config struct {
			DNSUpstream      string   `json:"dnsUpstream"`
			IPv6Enabled      bool     `json:"ipv6Enabled"`
			ExcludeProcesses []string `json:"excludeProcesses"`
		} `json:"config"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &out2); err != nil {
		t.Fatal(err)
	}
	if out2.Config.DNSUpstream != "1.1.1.1:53" || out2.Config.IPv6Enabled {
		t.Fatalf("局部更新进程过滤时意外覆盖了其他配置: %+v", out2.Config)
	}
}

// /api/mcp 只读：写接口在 /api/mcp/tokens。前端旧的 POST/PUT /api/mcp 已删除，
// 这里钉住后端契约，防止有人为「兼容旧调用」重新开出写分支。
func TestMCPConfigReadOnlyContract(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	req := httptest.NewRequest(http.MethodGet, "/api/mcp", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/mcp 状态码 = %d，期望 200（body=%s）", rec.Code, rec.Body.String())
	}
	var st map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("GET /api/mcp 响应不是 JSON: %v", err)
	}
	if _, ok := st["available"]; !ok {
		t.Errorf("GET /api/mcp 响应缺少 available 字段: %s", rec.Body.String())
	}

	for _, m := range []string{http.MethodPost, http.MethodPut} {
		if got := csrfProbe(srv, m, "/api/mcp", "application/json", ""); got != http.StatusMethodNotAllowed {
			t.Errorf("%s /api/mcp 状态码 = %d，期望 405（只读端点）", m, got)
		}
	}
}

// /api/import/tab/{id}/flow/{fid}/meta 的路由分发与元数据写回。
func TestImportTabFlowMetaRoute(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	harText := `{"log":{"version":"1.2","entries":[{"startedDateTime":"2026-01-01T00:00:00Z",
		"request":{"method":"GET","url":"http://example.com/a","httpVersion":"HTTP/1.1","headers":[],
		"queryString":[],"cookies":[],"headersSize":-1,"bodySize":0},
		"response":{"status":200,"statusText":"OK","httpVersion":"HTTP/1.1","headers":[],
		"cookies":[],"content":{"size":5,"mimeType":"text/plain","text":"hello"},"redirectURL":"",
		"headersSize":-1,"bodySize":5},"cache":{},"timings":{"send":0,"wait":1,"receive":1}}]}}`
	tab, err := srv.importTabs.OpenMemory(harText, "m.har", "har")
	if err != nil {
		t.Fatalf("OpenMemory: %v", err)
	}
	if len(tab.Flows) != 1 {
		t.Fatalf("测试前置：标签内会话数 = %d，期望 1", len(tab.Flows))
	}
	fid := tab.Flows[0].ID
	path := "/api/import/tab/" + tab.ID + "/flow/" + fid + "/meta"

	// 写元数据：必须 200 且真的落到内存标签上
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"remark":"备注","highlight":"red","read":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST %s 状态码 = %d，期望 200（body=%s）", path, rec.Code, rec.Body.String())
	}
	var out struct {
		OK   bool `json:"ok"`
		Flow struct {
			Remark    string `json:"remark"`
			Highlight string `json:"highlight"`
			Read      bool   `json:"read"`
		} `json:"flow"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应解析失败: %v（body=%s）", err, rec.Body.String())
	}
	if !out.OK || out.Flow.Remark != "备注" || out.Flow.Highlight != "red" || !out.Flow.Read {
		t.Fatalf("元数据未写回：%+v", out)
	}
	if got := srv.importTabs.Flow(tab.ID, fid); got == nil || got.Remark != "备注" {
		t.Fatalf("内存标签未更新：%+v", got)
	}

	// 方法白名单：GET 此路由必须 405
	if got := csrfProbe(srv, http.MethodGet, path, "", ""); got != http.StatusMethodNotAllowed {
		t.Errorf("GET %s 状态码 = %d，期望 405", path, got)
	}
	// 未知子路径必须 404（不能静默落到别的处理器）
	if got := csrfProbe(srv, http.MethodPost, "/api/import/tab/"+tab.ID+"/flow/"+fid+"/nope", "application/json", ""); got != http.StatusNotFound {
		t.Errorf("未知子路径状态码 = %d，期望 404", got)
	}
}

// 管理端口不是 9001 时（cmd/core -api 可配）：同源 + 回环字面量的
// 预检与写请求都必须带上 CORS 头，否则界面自己的读写会被浏览器拦掉。
func TestCORS_CustomUIPortSelfOrigin(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	const origin = "http://127.0.0.1:19291"
	const host = "127.0.0.1:19291"

	pre := httptest.NewRequest(http.MethodOptions, "/api/capturing", nil)
	pre.Host = host
	pre.RemoteAddr = "127.0.0.1:12345"
	pre.Header.Set("Origin", origin)
	preRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(preRec, pre)
	if preRec.Code != http.StatusNoContent {
		t.Fatalf("自定义端口预检状态码 = %d，期望 204", preRec.Code)
	}
	if got := preRec.Header().Get("Access-Control-Allow-Origin"); got != origin {
		t.Errorf("自定义端口预检 ACAO = %q，期望回显 %q", got, origin)
	}

	post := httptest.NewRequest(http.MethodPost, "/api/capturing", strings.NewReader(`{"on":false}`))
	post.Host = host
	post.RemoteAddr = "127.0.0.1:12345"
	post.Header.Set("Origin", origin)
	post.Header.Set("Content-Type", "application/json")
	postRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(postRec, post)
	if postRec.Code == http.StatusForbidden || postRec.Code == http.StatusUnsupportedMediaType {
		t.Fatalf("自定义端口同源写请求被误拒：status=%d", postRec.Code)
	}
	if got := postRec.Header().Get("Access-Control-Allow-Origin"); got != origin {
		t.Errorf("自定义端口同源写响应 ACAO = %q，期望 %q", got, origin)
	}

	// 反向：本机其它端口来源 + 默认端口 Host ⇒ 不给 CORS 头
	other := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	other.Host = "127.0.0.1:9001"
	other.Header.Set("Origin", origin)
	otherRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(otherRec, other)
	if got := otherRec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("跨端口来源不应拿到 ACAO，实际 %q", got)
	}
}

// 前端写调用静态守卫：
//   - 已修的 4 处必须走统一请求层（coreFetch/coreRequestJson 自动补头）；
//   - 统一层与健康探测必须定义在共享层 core_icons_state.js（各子窗都加载它）；
//   - settings_rewrite_win.js 里指向 /api/mcp 的废弃 MCP 区块必须保持删除状态。
func TestFrontendWriteCallsUseUnifiedLayer(t *testing.T) {
	baseDir := "."
	if _, err := os.Stat(filepath.Join(baseDir, "index.html")); err != nil {
		baseDir = filepath.Join("internal", "uisrv")
	}
	read := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(baseDir, rel))
		if err != nil {
			t.Fatalf("读 %s 失败: %v", rel, err)
		}
		return string(b)
	}

	shared := read(filepath.Join("web", "js", "core_icons_state.js"))
	for _, sig := range []string{"function coreFetch(", "async function coreRequestJson(", "function ensureCoreOnline("} {
		if !strings.Contains(shared, sig) {
			t.Errorf("共享请求层缺少 %s（子窗会退回裸 fetch，漏 Content-Type 即 415）", sig)
		}
	}

	// 子窗公共入口必须在早退之前探测在线状态（可乐观置在线后异步校验），否则子窗 state.coreOnline 恒 false。
	initSrc := read(filepath.Join("web", "js", "rules_gateway_qr.js"))
	probeAt := strings.Index(initSrc, "ensureCoreOnline();")
	firstEarlyReturn := strings.Index(initSrc, "if(SETTINGS_WIN){ await initSettingsWindow(); return; }")
	if probeAt < 0 || firstEarlyReturn < 0 || probeAt > firstEarlyReturn {
		t.Errorf("子窗在线探测位置不对：probeAt=%d firstEarlyReturn=%d", probeAt, firstEarlyReturn)
	}

	checks := []struct{ name, file, anchor string }{
		{"详情页移除临时绕行", "detail.js", "coreRequestJson(CORE + '/api/sslproxying/autobypass?host='"},
		{"SSL 移除临时绕行", filepath.Join("web", "js", "ssl_proxy_win.js"), "coreFetch(CORE + '/api/sslproxying/autobypass?host=' + encodeURIComponent(host)"},
		{"SSL 清空临时绕行", filepath.Join("web", "js", "ssl_proxy_win.js"), "coreFetch(CORE + '/api/sslproxying/autobypass?all=1'"},
		{"TUN 启停", filepath.Join("web", "js", "settings_drawer_keys.js"), "await coreRequestJson(running ? '/api/tun/stop' : '/api/tun/start'"},
	}
	for _, c := range checks {
		src := read(c.file)
		i := strings.Index(src, c.anchor)
		if i < 0 {
			t.Errorf("%s：找不到锚点 %q（代码变了请同步更新本测试）", c.name, c.anchor)
			continue
		}
		end := strings.IndexByte(src[i:], '\n')
		if end < 0 {
			end = len(src) - i
		}
		line := src[i : i+end]
		if !strings.Contains(line, "coreFetch(") && !strings.Contains(line, "coreRequestJson(") && !strings.Contains(line, "Content-Type") {
			t.Errorf("%s：写调用既没走统一请求层也没带 Content-Type（必然 415）：%s", c.name, line)
		}
	}

	dead := read(filepath.Join("web", "js", "settings_rewrite_win.js"))
	for _, banned := range []string{"mcpSetEnabled", "mcpResetToken", "bindMcpZone", "'/api/mcp'"} {
		if strings.Contains(dead, banned) {
			t.Errorf("settings_rewrite_win.js 仍含已废弃的 MCP 调用 %q（后端 /api/mcp 只读，POST/PUT 必然 405）", banned)
		}
	}
}

// GET /api/devices 必须自动把当前抓包列表里已有的客户端 IP 同步出来，
// 避免首次打开「目标设备」选择器时已有流量设备不显示。
func TestDevicesGetAutoSyncsFromFlows(t *testing.T) {
	srv := newTestServerWithProxy(t)
	srv.srv.SetCapturing(true)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("分配临时端口失败: %v", err)
	}
	proxyAddr := ln.Addr().String()
	_ = ln.Close()
	if err := srv.srv.StartBackground(proxyAddr); err != nil {
		t.Fatalf("启动测试代理失败: %v", err)
	}
	defer srv.srv.Stop()

	pu, _ := url.Parse("http://" + proxyAddr)
	cli := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}}
	resp, err := cli.Get(upstream.URL + "/ping")
	if err != nil {
		t.Fatalf("代理请求失败: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("代理请求状态码=%d", resp.StatusCode)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/devices", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/devices status=%d: %s", rec.Code, rec.Body.String())
	}
	var devs []struct {
		ID string `json:"id"`
		IP string `json:"ip"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &devs); err != nil {
		t.Fatalf("解析 /api/devices 失败: %v", err)
	}
	found := false
	for _, d := range devs {
		if d.IP == "127.0.0.1" || d.ID == "ip:127.0.0.1" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("GET /api/devices 未自动同步已有 flow 设备 127.0.0.1，实际=%+v", devs)
	}
}

// 锁定重写编辑独立窗的关闭契约：
// macOS 壳不注入 winFinishClose / winClose，只注入 childWinClose（及 rewriteWinClose 别名）；
// doCloseRewriteEdit 必须按序探测并在独立窗模式下避免无条件回退 closeRulesEditor() 导致白屏。
func TestRewriteEditCloseSupportsMacChildWinClose(t *testing.T) {
	baseDir := "."
	if _, err := os.Stat(filepath.Join(baseDir, "index.html")); err != nil {
		baseDir = filepath.Join("internal", "uisrv")
	}
	b, err := os.ReadFile(filepath.Join(baseDir, "web", "js", "settings_rewrite_win.js"))
	if err != nil {
		t.Fatalf("读 settings_rewrite_win.js 失败: %v", err)
	}
	src := string(b)

	start := strings.Index(src, "function doCloseRewriteEdit()")
	if start < 0 {
		t.Fatal("settings_rewrite_win.js 缺少 function doCloseRewriteEdit()")
	}
	rest := src[start:]
	end := strings.Index(rest, "function reConfirm(")
	if end < 0 {
		end = strings.Index(rest, "\n}\n")
		if end >= 0 {
			end += 2
		} else {
			end = len(rest)
		}
	}
	body := rest[:end]

	idxFinish := strings.Index(body, "window.winFinishClose")
	idxWinClose := strings.Index(body, "window.winClose")
	idxChildClose := strings.Index(body, "window.childWinClose")
	if idxFinish < 0 || idxWinClose < 0 || idxChildClose < 0 {
		t.Fatalf("doCloseRewriteEdit 缺少必要关闭探测（finish=%d winClose=%d childWinClose=%d）：\n%s",
			idxFinish, idxWinClose, idxChildClose, body)
	}
	if !(idxFinish < idxWinClose && idxWinClose < idxChildClose) {
		t.Fatalf("doCloseRewriteEdit 探测顺序应为 winFinishClose < winClose < childWinClose（实际 %d, %d, %d）：\n%s",
			idxFinish, idxWinClose, idxChildClose, body)
	}

	if strings.Contains(body, "closeRulesEditor()") && !strings.Contains(body, "if(!REWRITE_EDIT_WIN)") {
		t.Fatalf("doCloseRewriteEdit 在独立窗模式下不得无条件调用 closeRulesEditor()（会把 /rewriteedit 隐藏成空白窗）：\n%s", body)
	}
}
