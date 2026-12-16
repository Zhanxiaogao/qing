package uisrv

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"qing/core/internal/ai"
	"qing/core/internal/proxy"
)

func TestRewriteRulesCRUD_Upgraded(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)
	tool := s.aiToolRewriteRules()
	ctx := context.Background()

	// 权限判定：list 免审批，写操作需要审批。
	if tool.Mutating {
		t.Fatal("rewrite_rules_crud 静态 Mutating 应为 false（按 action 判定）")
	}
	if tool.MutatingFromArgs == nil {
		t.Fatal("rewrite_rules_crud 缺少 MutatingFromArgs")
	}
	if tool.MutatingFromArgs(json.RawMessage(`{"action":"list"}`)) {
		t.Fatal("list 不应判定为 Mutating")
	}
	for _, act := range []string{"add", "update", "delete", "setEnabled"} {
		if !tool.MutatingFromArgs(json.RawMessage(`{"action":"` + act + `"}`)) {
			t.Fatalf("%s 应判定为 Mutating", act)
		}
	}

	// 授权档调用 list 不应触发审批事件。
	reg := s.aiRegistry(t.TempDir(), ai.Profile{}, "", ai.PublicConfig{MaxSteps: 3}, nil)
	rn := ai.NewRunner(s.aiClient, reg)
	rn.SetPermission(ai.PermApprove)
	approvalAsked := false
	rn.Emit = func(e ai.Event) {
		if e.Type == ai.EvApproval {
			approvalAsked = true
		}
	}
	listOut, err := rn.CallTool(ctx, "rewrite_rules_crud", json.RawMessage(`{"action":"list"}`))
	if err != nil {
		t.Fatalf("授权档调用 list 失败: %v", err)
	}
	if approvalAsked {
		t.Fatal("list 在授权档不应弹审批")
	}
	var listObj struct {
		Enabled bool          `json:"enabled"`
		Folders []string      `json:"folders"`
		Rules   []*proxy.Rule `json:"rules"`
	}
	if err := json.Unmarshal([]byte(listOut), &listObj); err != nil {
		t.Fatalf("list 返回非结构化 JSON: %v (%s)", err, listOut)
	}
	if listObj.Folders == nil || listObj.Rules == nil {
		t.Fatalf("list 应返回非 nil folders/rules: %s", listOut)
	}

	sub := s.subscribeConfigChanged()
	defer s.unsubscribeConfigChanged(sub)

	// add：缺省 enabled=true、通配符自动开 wildcardEnabled、replaceResponse 自动补 *On=true。
	_, err = tool.Run(ctx, json.RawMessage(`{
		"action":"add",
		"rule":{
			"id":"rw-1",
			"name":"mock接口",
			"type":"replaceResponse",
			"urlPattern":"*api.example.com/v1/*",
			"statusValue":"201",
			"bodyValue":"{\"ok\":true}"
		}
	}`))
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	ev := waitConfigEvent(t, sub)
	if ev.Domain != "rewrite" {
		t.Fatalf("add 广播域 = %q, want rewrite", ev.Domain)
	}
	rules := s.srv.Rules()
	if len(rules) != 1 {
		t.Fatalf("规则数 = %d, want 1", len(rules))
	}
	r := rules[0]
	if !r.Enabled {
		t.Fatal("add 缺省 enabled 应自动补 true")
	}
	if r.WildcardEnabled == nil || !*r.WildcardEnabled {
		t.Fatal("含通配符 urlPattern 应自动开启 wildcardEnabled")
	}
	if r.StatusOn == nil || !*r.StatusOn || r.BodyOn == nil || !*r.BodyOn {
		t.Fatalf("replaceResponse 传了 statusValue/bodyValue 应自动补 StatusOn/BodyOn: %+v", r)
	}
	if r.HeadersOn != nil && *r.HeadersOn {
		t.Fatal("未传 headersValue 时 HeadersOn 不应为 true")
	}

	// update：局部合并，只改 name 不应清零 bodyValue/statusValue/enabled。
	_, err = tool.Run(ctx, json.RawMessage(`{"action":"update","id":"rw-1","rule":{"name":"新名字"}}`))
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	got := s.srv.Rules()[0]
	if got.Name != "新名字" || !got.Enabled || got.BodyValue != `{"ok":true}` || got.StatusValue != "201" {
		t.Fatalf("update 未保留原字段: %+v", got)
	}

	// setEnabled：即时切换重写总开关并广播。
	_, err = tool.Run(ctx, json.RawMessage(`{"action":"setEnabled","enabled":false}`))
	if err != nil {
		t.Fatalf("setEnabled: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	if s.srv.RewriteConfig().Enabled {
		t.Fatal("setEnabled(false) 未生效")
	}

	// delete：删除并广播。
	_, err = tool.Run(ctx, json.RawMessage(`{"action":"delete","id":"rw-1"}`))
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	if len(s.srv.Rules()) != 0 {
		t.Fatalf("删除后规则数 = %d", len(s.srv.Rules()))
	}
}

func TestRuleCRUD_PartialMergeAndDefaults(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	ctx := context.Background()
	sub := s.subscribeConfigChanged()
	defer s.unsubscribeConfigChanged(sub)

	// Breakpoint: add 缺省 enabled=true + update 局部合并
	bp := s.aiToolBreakpoints()
	if _, err := bp.Run(ctx, json.RawMessage(`{"action":"add","item":{"id":"bp-1","name":"b1","urlPattern":"*/api","onRequest":true}}`)); err != nil {
		t.Fatalf("bp add: %v", err)
	}
	if ev := waitConfigEvent(t, sub); ev.Domain != "breakpoint" {
		t.Fatalf("bp broadcast = %q", ev.Domain)
	}
	if !s.srv.Breakpoints().Items[0].Enabled {
		t.Fatal("breakpoint add 缺省 enabled 应为 true")
	}
	if _, err := bp.Run(ctx, json.RawMessage(`{"action":"update","id":"bp-1","item":{"name":"b2"}}`)); err != nil {
		t.Fatalf("bp update: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	bpIt := s.srv.Breakpoints().Items[0]
	if bpIt.Name != "b2" || !bpIt.Enabled || !bpIt.OnRequest || bpIt.URLPattern != "*/api" {
		t.Fatalf("breakpoint 局部更新丢失字段: %+v", bpIt)
	}

	// Throttle: update 局部合并
	th := s.aiToolThrottle()
	if _, err := th.Run(ctx, json.RawMessage(`{"action":"add","item":{"id":"th-1","name":"弱网","host":"api.example.com","mode":"3g"}}`)); err != nil {
		t.Fatalf("th add: %v", err)
	}
	if ev := waitConfigEvent(t, sub); ev.Domain != "throttle" {
		t.Fatalf("th broadcast = %q", ev.Domain)
	}
	if _, err := th.Run(ctx, json.RawMessage(`{"action":"update","id":"th-1","item":{"name":"弱网改名"}}`)); err != nil {
		t.Fatalf("th update: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	thIt := s.srv.ThrottleConfig().Profiles[0]
	if thIt.Name != "弱网改名" || thIt.Host != "api.example.com" || thIt.Mode != "3g" {
		t.Fatalf("throttle 局部更新丢失字段: %+v", thIt)
	}

	// Mirror: add 缺省 enabled=true + update 局部合并
	mir := s.aiToolExtRule(proxy.AIFeatureMirror)
	if _, err := mir.Run(ctx, json.RawMessage(`{"action":"add","item":{"id":"m-1","name":"m1","url":"https://a.com/*","target":"http://127.0.0.1:8080"}}`)); err != nil {
		t.Fatalf("mirror add: %v", err)
	}
	if ev := waitConfigEvent(t, sub); ev.Domain != "mirror" {
		t.Fatalf("mirror broadcast = %q", ev.Domain)
	}
	if !s.srv.ExtRules()[0].Enabled {
		t.Fatal("mirror add 缺省 enabled 应为 true")
	}
	if _, err := mir.Run(ctx, json.RawMessage(`{"action":"update","id":"m-1","item":{"name":"m2"}}`)); err != nil {
		t.Fatalf("mirror update: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	mIt := s.srv.ExtRules()[0]
	if mIt.Name != "m2" || !mIt.Enabled || mIt.Target != "http://127.0.0.1:8080" {
		t.Fatalf("mirror 局部更新丢失字段: %+v", mIt)
	}
}

func TestSSLProxyingCRUD_ToolAndBuiltinProtection(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	tool := s.aiToolSSLProxying()
	ctx := context.Background()

	if tool.Mutating {
		t.Fatal("ssl_proxying_crud 静态 Mutating 应为 false")
	}
	if tool.MutatingFromArgs(json.RawMessage(`{"action":"get"}`)) || tool.MutatingFromArgs(json.RawMessage(`{"action":"list"}`)) {
		t.Fatal("get/list 不应判定为 Mutating")
	}
	if !tool.MutatingFromArgs(json.RawMessage(`{"action":"add"}`)) {
		t.Fatal("add 应判定为 Mutating")
	}

	// 内置「全部拦截/全部绕行」严禁修改或删除。
	for _, builtInID := range []string{proxy.SSLInternalIncludeAllID, proxy.SSLInternalExcludeAllID} {
		if _, err := tool.Run(ctx, json.RawMessage(`{"action":"update","id":"`+builtInID+`","profile":{"name":"篡改"}}`)); err == nil {
			t.Fatalf("内置策略 %s 不应允许 update", builtInID)
		}
		if _, err := tool.Run(ctx, json.RawMessage(`{"action":"delete","id":"`+builtInID+`"}`)); err == nil {
			t.Fatalf("内置策略 %s 不应允许 delete", builtInID)
		}
	}

	sub := s.subscribeConfigChanged()
	defer s.unsubscribeConfigChanged(sub)

	// 新增自定义策略 -> 局部更新 -> 切换激活 -> 开关自动绕行 -> 操作临时表 -> 删除
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","profile":{"id":"custom-1","name":"排除苹果","mode":"exclude","rules":["*.apple.com"]}}`)); err != nil {
		t.Fatalf("add: %v", err)
	}
	if ev := waitConfigEvent(t, sub); ev.Domain != "ssl" {
		t.Fatalf("broadcast = %q", ev.Domain)
	}

	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"update","id":"custom-1","profile":{"name":"排除苹果域名"}}`)); err != nil {
		t.Fatalf("update: %v", err)
	}
	_ = waitConfigEvent(t, sub)

	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"setActive","id":"custom-1"}`)); err != nil {
		t.Fatalf("setActive: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	if s.srv.ShouldDecrypt("store.apple.com") {
		t.Fatal("激活 custom-1 后 store.apple.com 应绕行")
	}

	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"setAutoBypass","enabled":false}`)); err != nil {
		t.Fatalf("setAutoBypass: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	if s.srv.AutoBypassEnabled() {
		t.Fatal("setAutoBypass(false) 未生效")
	}

	// 重新开启后（含子开关校验）记录临时绕行并移除/清空
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"setAutoBypass","enabled":true,"silentPin":true}`)); err != nil {
		t.Fatalf("setAutoBypass(true, silentPin=true): %v", err)
	}
	_ = waitConfigEvent(t, sub)
	if !s.srv.AutoBypassEnabled() || !s.srv.AutoBypassSilentPinEnabled() {
		t.Fatal("setAutoBypass(enabled=true, silentPin=true) 未生效")
	}
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"setAutoBypass","silentPin":false}`)); err != nil {
		t.Fatalf("setAutoBypass(silentPin=false): %v", err)
	}
	_ = waitConfigEvent(t, sub)
	if !s.srv.AutoBypassEnabled() || s.srv.AutoBypassSilentPinEnabled() {
		t.Fatal("仅关闭 silentPin 不应影响总开关")
	}
	// 两个不同父域，避免触发同父域 *.parent 联动，专注验证精确移除语义。
	s.srv.RecordTLSFailure("pin1.example.com", errors.New("remote error: tls: bad certificate"), true)
	s.srv.RecordTLSFailure("pin2.example.net", errors.New("remote error: tls: unknown ca"), true)

	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"removeAutoBypass","host":"pin1.example.com"}`)); err != nil {
		t.Fatalf("removeAutoBypass: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	if len(s.srv.AutoBypassList()) != 1 {
		t.Fatalf("移除后临时绕行数 = %d, want 1", len(s.srv.AutoBypassList()))
	}
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"clearAutoBypass"}`)); err != nil {
		t.Fatalf("clearAutoBypass: %v", err)
	}
	_ = waitConfigEvent(t, sub)
	if len(s.srv.AutoBypassList()) != 0 {
		t.Fatalf("清空后临时绕行数 = %d, want 0", len(s.srv.AutoBypassList()))
	}

	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"delete","id":"custom-1"}`)); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_ = waitConfigEvent(t, sub)
}

func TestGetAppConfig_RedactionAndSections(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)

	// 写入多类敏感信息：AI API Key、MCP 明文令牌、代理密码、上游代理密码、证书密码。
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config",
		strings.NewReader(`{"profiles":[{"id":"p1","name":"t","baseUrl":"https://x/v1","model":"m","apiKey":"sk-super-secret-ai-key"}],"activeProfile":"p1"}`)))
	if rec.Code != 200 {
		t.Fatalf("配置 AI 失败: %d %s", rec.Code, rec.Body.String())
	}
	mcpPlain, _, err := s.aiStore.CreateMCPToken("test-tok")
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}
	s.cfgMu.Lock()
	s.cfg.ProxyAuthUser = "admin"
	s.cfg.ProxyAuthPass = "proxy-pass-999"
	s.cfg.ClientCertPassword = "p12-password-888"
	s.cfg.UpstreamProxy = "http://alice:upstream-pass-777@127.0.0.1:8888"
	on := true
	s.cfg.UpstreamProxyEnabled = &on
	s.cfgMu.Unlock()

	tool := s.aiToolGetAppConfig()
	if tool.Mutating {
		t.Fatal("get_app_config 必须是只读工具")
	}

	out, err := tool.Run(context.Background(), json.RawMessage(`{"section":"all"}`))
	if err != nil {
		t.Fatalf("get_app_config(all): %v", err)
	}
	for _, secret := range []string{"sk-super-secret-ai-key", mcpPlain, "proxy-pass-999", "p12-password-888", "upstream-pass-777"} {
		if secret != "" && strings.Contains(out, secret) {
			t.Fatalf("get_app_config 泄漏了敏感信息 %q：\n%s", secret, out)
		}
	}
	if !strings.Contains(out, "alice:***@127.0.0.1:8888") {
		t.Fatalf("upstreamProxy 未按预期掩码：\n%s", out)
	}

	// 单分区查询与非法分区报错。
	for _, sec := range []string{"proxy", "ssl", "cert", "upstream", "rules", "ai_independent", "mcp", "devices"} {
		part, err := tool.Run(context.Background(), json.RawMessage(`{"section":"`+sec+`"}`))
		if err != nil || !strings.Contains(part, `"`+sec+`"`) {
			t.Fatalf("section=%s 失败: %v / %s", sec, err, part)
		}
	}
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"section":"invalid"}`)); err == nil {
		t.Fatal("非法 section 应报错")
	}
}

func TestAIRegistry_WriteGuardBlocksConfigDir(t *testing.T) {
	cfgDir := t.TempDir()
	workDir := t.TempDir()
	s := newAIServerIn(t, cfgDir)
	reg := s.aiRegistry(workDir, ai.Profile{}, "", ai.PublicConfig{MaxSteps: 3}, nil)

	wf, ok := reg.Get("write_file")
	if !ok {
		t.Fatal("注册表缺少 write_file")
	}
	// 试图写运行时数据目录（%APPDATA%\qing\ 对应 cfgDir）必须拦截。
	blockedPath := filepath.Join(cfgDir, "rules.json")
	args, _ := json.Marshal(map[string]any{"path": blockedPath, "content": "[]"})
	if _, err := wf.Run(context.Background(), args); err == nil || !strings.Contains(err.Error(), "禁止直接修改") {
		t.Fatalf("写运行时数据目录应被拦截，得到 err=%v", err)
	}

	// 写用户工作区目录应放行。
	okPath := filepath.Join(workDir, "rewrite.json")
	args2, _ := json.Marshal(map[string]any{"path": okPath, "content": `{"ok":true}`})
	if _, err := wf.Run(context.Background(), args2); err != nil {
		t.Fatalf("写工作区源码目录应放行，得到 err=%v", err)
	}
	if raw, err := os.ReadFile(okPath); err != nil || string(raw) != `{"ok":true}` {
		t.Fatalf("工作区文件未正确写入: err=%v raw=%q", err, string(raw))
	}
}

func TestConfigStreamSSE_BroadcastsOnHTTPWrite(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	ts := httptest.NewServer(http.HandlerFunc(s.handleConfigStream))
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("连接 /api/config/stream 失败: %v", err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}

	sc := bufio.NewScanner(resp.Body)
	// 先读初始注释帧 `: connected`，确认订阅已就绪再发广播。
	if !sc.Scan() || !strings.HasPrefix(sc.Text(), ":") {
		t.Fatalf("未收到初始注释帧: %q (err=%v)", sc.Text(), sc.Err())
	}

	rec := httptest.NewRecorder()
	s.handleRewriteConfig(rec, httptest.NewRequest(http.MethodPut, "/api/rewrite/config", strings.NewReader(`{"enabled":false}`)))
	if rec.Code != 200 {
		t.Fatalf("PUT /api/rewrite/config = %d", rec.Code)
	}

	var got configChangeEvent
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data: ") {
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &got); err != nil {
				t.Fatalf("解析 SSE 事件失败: %v (%s)", err, line)
			}
			break
		}
	}
	if got.Type != "config_changed" || got.Domain != "rewrite" || got.Rev <= 0 {
		t.Fatalf("SSE 事件不对: %+v", got)
	}
}

func waitConfigEvent(t *testing.T, ch <-chan configChangeEvent) configChangeEvent {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(time.Second):
		t.Fatal("等待 config_changed 事件超时")
		return configChangeEvent{}
	}
}

func TestFlowsStreamMultiplexesConfigChanged(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/flows/stream?batch=1", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("连接 /api/flows/stream 失败: %v", err)
	}
	defer resp.Body.Close()

	sc := bufio.NewScanner(resp.Body)
	if !sc.Scan() || !strings.HasPrefix(sc.Text(), ":") {
		t.Fatalf("未收到初始注释帧: %q (err=%v)", sc.Text(), sc.Err())
	}

	s.broadcastConfigChanged("ssl")

	var gotEvent string
	var gotData string
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "event: ") {
			gotEvent = strings.TrimPrefix(line, "event: ")
			continue
		}
		if strings.HasPrefix(line, "data: ") && gotEvent == "config_changed" {
			gotData = strings.TrimPrefix(line, "data: ")
			break
		}
	}
	if gotEvent != "config_changed" || gotData == "" {
		t.Fatalf("未从 /api/flows/stream 收到 config_changed 事件: event=%q data=%q err=%v", gotEvent, gotData, sc.Err())
	}
	var ev configChangeEvent
	if err := json.Unmarshal([]byte(gotData), &ev); err != nil {
		t.Fatalf("解析 config_changed JSON 失败: %v (%s)", err, gotData)
	}
	if ev.Type != "config_changed" || ev.Domain != "ssl" || ev.Rev <= 0 {
		t.Fatalf("config_changed 事件内容异常: %+v", ev)
	}
}
