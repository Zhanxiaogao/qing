package uisrv

// AI 独立模式下的工具权限单测：
// 勾选后 AI 只能管自己的规则，碰用户规则必须被拒绝。

import (
	"context"
	"encoding/json"
	"testing"

	"qing/core/internal/proxy"
)

func TestAIRewriteToolIndependentMode(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	s.srv.SetAIEnabled(true)
	s.srv.SetAIFeature(proxy.AIFeatureRewrite, true)
	s.srv.SetRules([]*proxy.Rule{{ID: "user-1", Enabled: true, Kind: "request",
		Target: "header", HeaderName: "X-U", Value: "v", Op: "set"}})

	tool := s.aiToolRewriteRules()
	ctx := context.Background()

	// 不带 device 的 add → 拒绝
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","rule":{"name":"x","urlPattern":"*"}}`)); err == nil {
		t.Fatal("独立模式下 add 不带 device 应被拒绝")
	}
	// 删用户规则 → 拒绝
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"delete","id":"user-1"}`)); err == nil {
		t.Fatal("独立模式下删除用户规则应被拒绝")
	}
	if len(s.srv.Rules()) != 1 {
		t.Fatal("用户规则不应被删除")
	}

	// 带 device 的 add → 进 AI 独立配置，不动用户规则
	dev := s.srv.DeviceIDOfIP("192.0.2.9")
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","device":"192.0.2.9","rule":{"name":"ai-x","urlPattern":"*"}}`)); err != nil {
		t.Fatalf("带 device 的 add 应成功: %v", err)
	}
	if len(s.srv.Rules()) != 1 {
		t.Fatal("独立模式的 add 不应写进用户规则")
	}
	if n := s.srv.AIRuleCounts()[proxy.AIFeatureRewrite]; n != 1 {
		t.Fatalf("AI 独立规则条数 = %d，want 1", n)
	}
	if got, ok := s.srv.AIFindRule(proxy.AIFeatureRewrite, s.srv.AIConfig().Rewrite[0].ID); !ok || got != dev {
		t.Fatalf("AI 规则应绑定设备 %q，got %q ok=%v", dev, got, ok)
	}

	// 不存在的设备 → 拒绝并提示
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","device":"10.9.9.9","rule":{"name":"y"}}`)); err == nil {
		t.Fatal("不存在的设备应被拒绝")
	}
}

// 非独立模式（全局路径）下，AI 新增网关条目也必须补 enabled/layer/ruleType 默认值，
// 否则「提示已新增」但规则永不生效。
func TestGatewayToolDefaultsEnabled(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	tool := s.aiToolGateway()
	ctx := context.Background()
	// 故意不写 enabled / layer / ruleType / wildcard，规则 URL 带通配符
	item := `{"name":"g1","action":"block","rules":[{"url":"*.example.com"}]}`
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","item":`+item+`}`)); err != nil {
		t.Fatalf("add 网关规则失败: %v", err)
	}
	cfg := s.srv.GatewayConfig()
	if len(cfg.Entries) != 1 {
		t.Fatalf("网关条目 = %d，want 1", len(cfg.Entries))
	}
	e := cfg.Entries[0]
	if !e.Enabled {
		t.Fatal("AI 没写 enabled 时应默认启用")
	}
	if e.Layer != "l7" || e.RuleType != "domain" {
		t.Fatalf("默认值未补齐: layer=%q ruleType=%q", e.Layer, e.RuleType)
	}
	if len(e.Rules) != 1 || !e.Rules[0].Enabled || !e.Rules[0].Wildcard {
		t.Fatalf("规则级默认值未补齐: %+v", e.Rules)
	}

	// 部分更新（只改 name）不能把 enabled / rules 清零
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"update","id":"`+e.ID+`","item":{"name":"g1-renamed"}}`)); err != nil {
		t.Fatalf("update 失败: %v", err)
	}
	cfg = s.srv.GatewayConfig()
	e = cfg.Entries[0]
	if e.Name != "g1-renamed" || !e.Enabled || len(e.Rules) != 1 || e.Layer != "l7" {
		t.Fatalf("部分更新丢了字段: %+v", e)
	}

	// 显式 enabled:false 必须保留
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"update","id":"`+e.ID+`","item":{"enabled":false}}`)); err != nil {
		t.Fatalf("update enabled=false 失败: %v", err)
	}
	cfg = s.srv.GatewayConfig()
	if cfg.Entries[0].Enabled {
		t.Fatal("显式 enabled:false 不应被默认值覆盖")
	}
}

// 独立模式（网关已勾选）下的网关工具：必须带 device、默认值补齐、部分更新合并、action 校验。
func TestGatewayToolIndependentMerge(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	s.srv.SetAIEnabled(true)
	s.srv.SetAIFeature(proxy.AIFeatureGateway, true)
	s.srv.DeviceIDOfIP("192.0.2.9")
	tool := s.aiToolGateway()
	ctx := context.Background()

	// 不带 device → 拒绝
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","item":{"name":"g","action":"block","rules":[{"url":"*.x.com"}]}}`)); err == nil {
		t.Fatal("独立模式下 add 不带 device 应被拒绝")
	}
	// 带 device → 写进 AI 独立配置，且默认值补齐
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","device":"192.0.2.9","item":{"name":"g","action":"block","rules":[{"url":"*.x.com"}]}}`)); err != nil {
		t.Fatalf("add 失败: %v", err)
	}
	cfg := s.srv.AIConfig()
	if len(cfg.Gateway) != 1 {
		t.Fatalf("AI 网关条目 = %d，want 1", len(cfg.Gateway))
	}
	e := cfg.Gateway[0].Rule
	if !e.Enabled || e.Layer != "l7" || len(e.Rules) != 1 || !e.Rules[0].Enabled || !e.Rules[0].Wildcard {
		t.Fatalf("默认值未补齐: %+v rules=%+v", e, e.Rules)
	}
	id := cfg.Gateway[0].ID

	// 部分更新（只改 name）不能丢 enabled/rules/layer
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"update","id":"`+id+`","item":{"name":"g2"}}`)); err != nil {
		t.Fatalf("update 失败: %v", err)
	}
	e = s.srv.AIConfig().Gateway[0].Rule
	if e.Name != "g2" || !e.Enabled || e.Layer != "l7" || len(e.Rules) != 1 {
		t.Fatalf("部分更新丢了字段: %+v rules=%+v", e, e.Rules)
	}

	// 非法 action → 拒绝
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","device":"192.0.2.9","item":{"name":"bad","action":"nope","rules":[{"url":"*"}]}}`)); err == nil {
		t.Fatal("非法 action 应被拒绝")
	}
	// app 规则类型：非空接受，全空拒绝，非法 ruleType 拒绝
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","device":"192.0.2.9","item":{"name":"bypass-app","action":"bypass","ruleType":"app","rules":[{"url":"chrome.exe"}]}}`)); err != nil {
		t.Fatalf("有效 app 网关规则应被接受: %v", err)
	}
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","device":"192.0.2.9","item":{"name":"empty-app","action":"bypass","ruleType":"app","rules":[{"url":"  "}]}}`)); err == nil {
		t.Fatal("空匹配项的 app 网关规则应被拒绝")
	}
	if _, err := tool.Run(ctx, json.RawMessage(`{"action":"add","device":"192.0.2.9","item":{"name":"bad-rt","action":"bypass","ruleType":"unknown","rules":[{"url":"a"}]}}`)); err == nil {
		t.Fatal("非法 ruleType 应被拒绝")
	}
}
