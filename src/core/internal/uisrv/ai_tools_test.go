package uisrv

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"qing/core/internal/ai"
	"qing/core/internal/proxy"
)

// P2 工具必须挂进注册表，且「会改状态」的标记正确（决定是否受权限档约束）。
func TestAIRegistryHasP2Tools(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	reg := s.aiRegistry(t.TempDir(), ai.Profile{}, "", ai.PublicConfig{MaxSteps: 5, ToolOutputLimit: 1024}, nil)
	want := map[string]bool{
		"read_file": false, "list_dir": false, "search_files": false,
		"write_file": true, "edit_file": true, "shell": true,
		"web_fetch": false, "web_search": false,
		"read_other_flows": false, "get_app_config": false,
		"rewrite_rules_crud": false, "replay": true,
		"breakpoint_rules_crud": false, "gateway_rules_crud": false,
		"throttle_rules_crud": false, "mirror_rules_crud": false,
		"script_rules_crud": false, "ssl_proxying_crud": false,
		"export_har": true, "capture_control": false, "update_plan": false, "spawn_agent": false,
	}
	for name, mutating := range want {
		tl, ok := reg.Get(name)
		if !ok {
			t.Fatalf("注册表缺工具 %s（现有: %v）", name, reg.Names())
		}
		if tl.Mutating != mutating {
			t.Fatalf("%s.Mutating = %v，want %v", name, tl.Mutating, mutating)
		}
	}
	for _, name := range []string{
		"rewrite_rules_crud", "breakpoint_rules_crud", "gateway_rules_crud",
		"throttle_rules_crud", "mirror_rules_crud", "script_rules_crud", "ssl_proxying_crud",
	} {
		tl, _ := reg.Get(name)
		if tl.MutatingFromArgs == nil {
			t.Fatalf("%s 应设置 MutatingFromArgs（list 只读免审批）", name)
		}
		if tl.MutatingFromArgs(json.RawMessage(`{"action":"list"}`)) {
			t.Fatalf("%s list 不应判定为 Mutating", name)
		}
		if !tl.MutatingFromArgs(json.RawMessage(`{"action":"add"}`)) {
			t.Fatalf("%s add 应判定为 Mutating", name)
		}
	}
}

// 网关工具：add → list 命中 → delete → 没了。
func TestAIGatewayToolCRUD(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	tool := s.aiToolGateway()
	ctx := context.Background()

	out, err := tool.Run(ctx, json.RawMessage(`{"action":"add","item":{"name":"t","layer":"l4","action":"block","ruleType":"domain","rules":[{"value":"x.com"}]}}`))
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if !strings.Contains(out, "已新增") {
		t.Fatalf("add 返回: %q", out)
	}
	cfg := s.srv.GatewayConfig()
	if len(cfg.Entries) != 1 {
		t.Fatalf("entries = %d", len(cfg.Entries))
	}
	id := cfg.Entries[0].ID

	list, err := tool.Run(ctx, json.RawMessage(`{"action":"list"}`))
	if err != nil || !strings.Contains(list, id) {
		t.Fatalf("list: %v / %q", err, list)
	}
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"delete","id":"`+id+`"}`)); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if got := len(s.srv.GatewayConfig().Entries); got != 0 {
		t.Fatalf("删除后 entries = %d", got)
	}
	// 总开关
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"setEnabled","enabled":true}`)); err != nil {
		t.Fatalf("setEnabled: %v", err)
	}
	if !s.srv.GatewayConfig().Enabled {
		t.Fatal("总开关未打开")
	}
}

// 断点工具：总开关 + 新增（带合法 filter）→ 非法 filter 必须被拒。
func TestAIBreakpointTool(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	tool := s.aiToolBreakpoints()
	ctx := context.Background()

	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"setEnabled","enabled":true}`)); err != nil {
		t.Fatalf("setEnabled: %v", err)
	}
	if st := s.srv.Breakpoints(); st == nil || !st.Enabled {
		t.Fatal("断点总开关未打开")
	}
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","item":{"name":"a","method":"ANY","urlPattern":"*/api/x","onRequest":true}}`)); err != nil {
		t.Fatalf("add: %v", err)
	}
	if n := len(s.srv.Breakpoints().Items); n != 1 {
		t.Fatalf("items = %d", n)
	}
	// 非法过滤表达式必须被挡在写入之前
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","item":{"name":"bad","filter":"~u (("}}`)); err == nil {
		t.Fatal("非法 filter 应被拒")
	}
	if n := len(s.srv.Breakpoints().Items); n != 1 {
		t.Fatalf("非法规则不应写入，items = %d", n)
	}
}

// 重发工具：找不到 flowId 应报错（真正重发需要会话，这里只验参数校验与预览）。
func TestAIReplayToolValidation(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	tool := s.aiToolReplay()
	if tool.Name != "replay" || !tool.Mutating {
		t.Fatalf("replay 工具元信息不对: %+v", tool)
	}
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"flowId":"nope"}`)); err == nil {
		t.Fatal("未知 flowId 应报错")
	}
	prev := tool.Preview(json.RawMessage(`{"flowId":"f1","url":"https://a/b","headers":{"X-A":"1"}}`))
	if !strings.Contains(prev, "https://a/b") || !strings.Contains(prev, "X-A: 1") {
		t.Fatalf("预览不对: %q", prev)
	}
	_ = proxy.ReplaySpec{}
}
