package uisrv

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"qing/core/internal/ai"
	"qing/core/internal/proxy"
)

// MCP 白名单必须与实际注册表一致，且**绝不包含**内置 agent 的特权工具。
//
// 这条测试守的是一个安全边界：mcpExposedToolNames 决定了外部 AI 能做什么。
// 一旦有人往里加 shell / write_file，外部 MCP 客户端就拿到了本机命令执行权。
// 白名单本身是硬编码的，所以这里也硬编码期望值 —— 改白名单必须同时改测试，
// 强制经过一次人的确认。
func TestMCPExposedToolNames(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	reg := s.aiRegistry(t.TempDir(), ai.Profile{}, "", ai.PublicConfig{MaxSteps: 5}, nil)

	// 白名单必须全部存在，且正好是这 18 个
	want := []string{
		"begin_debug_session",
		"breakpoint_rules_crud",
		"capture_control",
		"end_debug_session",
		"gateway_rules_crud",
		"get_app_config",
		"get_flow",
		"get_raw",
		"get_stats",
		"list_devices",
		"list_flows",
		"mirror_rules_crud",
		"read_other_flows",
		"replay",
		"rewrite_rules_crud",
		"script_rules_crud",
		"ssl_proxying_crud",
		"throttle_rules_crud",
	}
	got := append([]string(nil), mcpExposedToolNames...)
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("白名单 = %v\nwant %v", got, want)
	}

	for _, name := range mcpExposedToolNames {
		if _, ok := reg.Get(name); !ok {
			t.Fatalf("白名单里的 %q 未在注册表中（现有: %v）", name, reg.Names())
		}
	}

	// 负面清单：这些绝不能出现在白名单里
	forbidden := []string{
		"shell", "read_file", "list_dir", "search_files",
		"write_file", "edit_file", "web_fetch", "web_search",
		"update_plan", "spawn_agent", "export_har",
	}
	for _, bad := range forbidden {
		for _, name := range mcpExposedToolNames {
			if name == bad {
				t.Fatalf("特权/内部工具 %q 绝不能暴露给外部 MCP 客户端", bad)
			}
		}
	}
}

// buildExposedTools 产出带前缀的名字，且每个都有合法 schema。
// 起 MCP 不再分权限档 ⇒ 恒为白名单全集。
func TestBuildExposedTools(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	reg := s.aiRegistry(t.TempDir(), ai.Profile{}, "", ai.PublicConfig{MaxSteps: 5}, nil)

	exposed, err := buildExposedTools(reg)
	if err != nil {
		t.Fatalf("buildExposedTools: %v", err)
	}
	if len(exposed) != len(mcpExposedToolNames) {
		t.Fatalf("产出 %d 个，want %d", len(exposed), len(mcpExposedToolNames))
	}
	for _, e := range exposed {
		if !strings.HasPrefix(e.MCPName, "qing_") {
			t.Fatalf("%q 缺 qing_ 前缀", e.MCPName)
		}
		if e.Tool == nil {
			t.Fatalf("%q 的 Tool 为 nil", e.MCPName)
		}
		if e.Tool.Parameters == nil {
			t.Fatalf("%q 没有 Parameters", e.MCPName)
		}
		if typ, _ := e.Tool.Parameters["type"].(string); typ != "object" {
			t.Fatalf("%q 的 Parameters.type = %q，want object", e.MCPName, typ)
		}
	}
}

// mcpEndpoint 的地址拼接（真实端口的边界情况）。
func TestMCPEndpoint(t *testing.T) {
	cases := []struct{ in, want string }{
		{"127.0.0.1:9001", "http://127.0.0.1:9001/mcp"},
		{"127.0.0.1:19101", "http://127.0.0.1:19101/mcp"},
		{":9001", "http://127.0.0.1:9001/mcp"},
		{"0.0.0.0:9001", "http://127.0.0.1:9001/mcp"},
		{"", "http://127.0.0.1:9001/mcp"},
	}
	for _, c := range cases {
		if got := mcpEndpoint(c.in); got != c.want {
			t.Fatalf("mcpEndpoint(%q) = %q，want %q", c.in, got, c.want)
		}
	}
}

// tokenHint 不能泄漏完整 token。
func TestTokenHint(t *testing.T) {
	if got := tokenHint(""); got != "" {
		t.Fatalf("空 token 的 hint = %q，want 空", got)
	}
	short := "abc"
	if got := tokenHint(short); got != "" {
		t.Fatalf("过短 token 不该给 hint，实际 %q", got)
	}
	tok := "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789abcdefg"
	hint := tokenHint(tok)
	if strings.Contains(hint, tok) || len(hint) >= len(tok) {
		t.Fatalf("hint 泄漏了完整 token：%q", hint)
	}
	if !strings.HasPrefix(hint, "ABCD") || !strings.HasSuffix(hint, "defg") {
		t.Fatalf("hint 应为首4…尾4，实际 %q", hint)
	}
}

// approvalTimeoutOf 的默认值兜底。
func TestApprovalTimeoutOf(t *testing.T) {
	if got := approvalTimeoutOf(0); got.Seconds() != float64(ai.DefaultApprovalTimeoutSec) {
		t.Fatalf("0 应回落到默认 %d 秒，实际 %v", ai.DefaultApprovalTimeoutSec, got)
	}
	if got := approvalTimeoutOf(-5); got.Seconds() != float64(ai.DefaultApprovalTimeoutSec) {
		t.Fatalf("负数应回落到默认，实际 %v", got)
	}
	if got := approvalTimeoutOf(30); got.Seconds() != 30 {
		t.Fatalf("30 应原样，实际 %v", got)
	}
}

// 内存台账：上限 50、只留最近、参数只记键名。
func TestMCPAuditRing(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	args := json.RawMessage(`{"flowId":"f1","action":"replay","url":"https://secret.example/x?token=abc"}`)
	for i := 0; i < mcpAuditLimit+7; i++ {
		s.recordMCPCall("replay", "ok", int64(i), args)
	}
	s.mcp.mu.RLock()
	got := append([]mcpCallRecord{}, s.mcp.audit...)
	s.mcp.mu.RUnlock()
	if len(got) != mcpAuditLimit {
		t.Fatalf("台账条数 = %d，want %d", len(got), mcpAuditLimit)
	}
	if got[len(got)-1].Duration != int64(mcpAuditLimit+6) {
		t.Fatalf("留下的应是最新一条，实际 duration=%d", got[len(got)-1].Duration)
	}
	if strings.Join(got[0].Args, ",") != "action,flowId,url" {
		t.Fatalf("参数键名 = %v，want 排序后的 action,flowId,url", got[0].Args)
	}
	for _, k := range got[0].Args {
		if strings.Contains(k, "secret") || strings.Contains(k, "=") {
			t.Fatalf("台账里混进了参数值：%q", k)
		}
	}
	s.mcp.mu.Lock()
	s.mcp.audit = nil
	s.mcp.mu.Unlock()
	if len(s.mcp.audit) != 0 {
		t.Fatal("清空后台账应为空")
	}
}

// get_stats / get_raw 的渲染（纯函数层，不依赖抓包）。
func TestStatsAndRawRendering(t *testing.T) {
	flows := []*proxy.Flow{
		{Method: "GET", URL: "https://api.a.com/v1/x", Host: "api.a.com", StatusCode: 200, DurationMs: 10, ReqSize: 100, RespSize: 1000},
		{Method: "POST", URL: "https://api.a.com/v1/y", Host: "api.a.com", StatusCode: 500, DurationMs: 300, ReqSize: 200, RespSize: 2000},
		{Method: "GET", URL: "https://b.com/z", Host: "b.com", StatusCode: 404, DurationMs: 20, ReqSize: 50, RespSize: 60},
	}
	out := renderFlowStats(flows, "", 10)
	for _, want := range []string{"共 3 条会话", "2xx 1", "4xx 1", "5xx 1", "api.a.com", "p50", "p95"} {
		if !strings.Contains(out, want) {
			t.Fatalf("统计输出缺 %q：\n%s", want, out)
		}
	}
	if got := renderFlowStats(flows, "POST", 10); !strings.Contains(got, "共 1 条会话") {
		t.Fatalf("query 过滤失效：\n%s", got)
	}

	f := &proxy.Flow{Method: "POST", URL: "https://api.a.com/bin",
		ReqHeaders:    [][2]string{{"Content-Type", "application/octet-stream"}},
		ReqBodyBase64: "AAECAwQ=", ReqSize: 5}
	text := renderRawView(f, "req", "body", "text", 100)
	if !strings.Contains(text, "## 正文") {
		t.Fatalf("raw text 缺正文段：\n%s", text)
	}
	hexed := renderRawView(f, "req", "body", "hex", 100)
	if !strings.Contains(hexed, "00000000") || !strings.Contains(hexed, "00 01 02 03 04") {
		t.Fatalf("hex 视图不对：\n%s", hexed)
	}
	if got := renderRawView(f, "req", "headers", "text", 100); !strings.Contains(got, "Content-Type") {
		t.Fatalf("headers 视图缺头：\n%s", got)
	}
}

func strPtr(s string) *string { return &s }
