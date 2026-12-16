package proxy

// AI 独立配置 / 设备注册表 / 来源判定的单测。

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func newAITestServer(t *testing.T) *Server {
	t.Helper()
	s := New("127.0.0.1:0", nil)
	dir := t.TempDir()
	s.SetAIPathForTest(filepath.Join(dir, "ai_rules.json"))
	s.SetDevicesPathForTest(filepath.Join(dir, "devices.json"))
	s.LoadAIConfig()
	return s
}

// 设备注册表：IP 起步、别名可解析、不存在的引用返回空。
func TestDeviceRegistry_IPAndAlias(t *testing.T) {
	s := newAITestServer(t)
	id := s.DeviceIDOfIP("192.0.2.9")
	if id == "" {
		t.Fatal("DeviceIDOfIP 应登记设备")
	}
	if !s.RenameDevice(id, "小王的手机") {
		t.Fatal("RenameDevice 失败")
	}
	if got := s.ResolveDeviceRef("小王的手机"); got != id {
		t.Fatalf("按别名解析 = %q，want %q", got, id)
	}
	if got := s.ResolveDeviceRef("192.0.2.9"); got != id {
		t.Fatalf("按 IP 解析 = %q，want %q", got, id)
	}
	if got := s.ResolveDeviceRef("不存在"); got != "" {
		t.Fatalf("不存在的设备应返回空，got %q", got)
	}
	if d := s.DeviceByID(id); d == nil || d.IP != "192.0.2.9" {
		t.Fatalf("DeviceByID = %+v", d)
	}
}

// AI 规则只作用于 AI 来源；用户流量一条都不碰。
func TestAIRewriteOnlyAppliesToAIOrigin(t *testing.T) {
	s := newAITestServer(t)
	s.SetAIEnabled(true)
	s.SetAIFeature(AIFeatureRewrite, true)
	dev := s.DeviceIDOfIP("192.0.2.9")
	s.AddAIRule(AIFeatureRewrite, dev, &Rule{
		ID: "ai-rw-1", Enabled: true, Kind: "request",
		Target: "header", HeaderName: "X-AI", Value: "1", Op: "set",
	})

	mk := func(origin string) (*Flow, *http.Request) {
		f := &Flow{ID: "f-" + origin, Method: "GET", Scheme: "http", Host: "a.test",
			Path: "/", URL: "http://a.test/", ClientIP: "192.0.2.9", Origin: origin}
		req, _ := http.NewRequest("GET", "http://a.test/", nil)
		return f, req
	}

	// 用户流量：不命中
	fu, ru := mk("")
	body := []byte{}
	s.applyRequestRules(fu, ru, &body)
	if got := ru.Header.Get("X-AI"); got != "" {
		t.Fatalf("用户流量不应被 AI 规则改写，got X-AI=%q", got)
	}

	// AI 来源：命中
	fa, ra := mk(AIOriginLocal)
	body2 := []byte{}
	s.applyRequestRules(fa, ra, &body2)
	if got := ra.Header.Get("X-AI"); got != "1" {
		t.Fatalf("AI 来源应被改写，got %q", got)
	}
	if !fa.AIRuleHit {
		t.Fatal("命中后应打 AIRuleHit 标记")
	}
}

// 主开关关闭 / 用户总开关关闭时，AI 规则都不生效。
func TestAIRewriteRespectsSwitches(t *testing.T) {
	s := newAITestServer(t)
	dev := s.DeviceIDOfIP("192.0.2.9")
	s.SetAIFeature(AIFeatureRewrite, true)
	s.AddAIRule(AIFeatureRewrite, dev, &Rule{
		ID: "ai-rw-2", Enabled: true, Kind: "request",
		Target: "header", HeaderName: "X-AI", Value: "1", Op: "set",
	})
	mk := func() (*Flow, *http.Request) {
		f := &Flow{ID: "f", Method: "GET", Scheme: "http", Host: "a.test",
			Path: "/", URL: "http://a.test/", ClientIP: "192.0.2.9", Origin: AIOriginLocal}
		req, _ := http.NewRequest("GET", "http://a.test/", nil)
		return f, req
	}

	// 主开关关
	f1, r1 := mk()
	b1 := []byte{}
	s.applyRequestRules(f1, r1, &b1)
	if r1.Header.Get("X-AI") != "" {
		t.Fatal("主开关关闭时 AI 规则不应生效")
	}

	// 主开关开、但用户「启用重写」关
	s.SetAIEnabled(true)
	s.SetRewriteConfig(&RewriteConfig{Enabled: false})
	f2, r2 := mk()
	b2 := []byte{}
	s.applyRequestRules(f2, r2, &b2)
	if r2.Header.Get("X-AI") != "" {
		t.Fatal("用户重写总开关关闭时 AI 规则不应生效")
	}
}

// 设备不匹配时 AI 规则不生效。
func TestAIRewriteDeviceScope(t *testing.T) {
	s := newAITestServer(t)
	s.SetAIEnabled(true)
	s.SetAIFeature(AIFeatureRewrite, true)
	devA := s.DeviceIDOfIP("192.0.2.9")
	s.AddAIRule(AIFeatureRewrite, devA, &Rule{
		ID: "ai-rw-3", Enabled: true, Kind: "request",
		Target: "header", HeaderName: "X-AI", Value: "1", Op: "set",
	})
	f := &Flow{ID: "f", Method: "GET", Scheme: "http", Host: "a.test",
		Path: "/", URL: "http://a.test/", ClientIP: "192.0.2.10", Origin: AIOriginLocal}
	req, _ := http.NewRequest("GET", "http://a.test/", nil)
	body := []byte{}
	s.applyRequestRules(f, req, &body)
	if req.Header.Get("X-AI") != "" {
		t.Fatal("绑定 A 设备的规则不应作用于 B 设备")
	}
}

// 台账还原：AI 改过的用户规则能恢复成原样。
func TestAIChangeRevertUpdate(t *testing.T) {
	s := newAITestServer(t)
	orig := &Rule{ID: "r1", Enabled: true, Kind: "request", Target: "header",
		HeaderName: "X-A", Value: "old", Op: "set"}
	s.SetRules([]*Rule{orig})
	before := *orig
	changed := *orig
	changed.Value = "new"
	s.SetRules([]*Rule{&changed})
	s.RecordAIChange(AIFeatureRewrite, "r1", "update", &before)

	if err := s.RevertAIChange(AIFeatureRewrite, "r1"); err != nil {
		t.Fatalf("还原失败: %v", err)
	}
	rules := s.Rules()
	if len(rules) != 1 || rules[0].Value != "old" {
		t.Fatalf("还原后 = %+v，want value=old", rules)
	}
	if len(s.AIChanges()) != 0 {
		t.Fatal("还原后台账应清掉这条")
	}
}

// 台账还原：AI 删掉的用户规则能加回来。
func TestAIChangeRevertDelete(t *testing.T) {
	s := newAITestServer(t)
	orig := &Rule{ID: "r2", Enabled: true, Kind: "request", Target: "header",
		HeaderName: "X-B", Value: "v", Op: "set"}
	s.SetRules(nil)
	s.RecordAIChange(AIFeatureRewrite, "r2", "delete", orig)
	if err := s.RevertAIChange(AIFeatureRewrite, "r2"); err != nil {
		t.Fatalf("还原失败: %v", err)
	}
	rules := s.Rules()
	if len(rules) != 1 || rules[0].ID != "r2" {
		t.Fatalf("还原后 = %+v，want r2 回来", rules)
	}
}

// 限速：AI 限速只作用于 AI 来源。
func TestAIThrottleOnlyAIOrigin(t *testing.T) {
	s := newAITestServer(t)
	s.SetAIEnabled(true)
	s.SetAIFeature(AIFeatureThrottle, true)
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: -1})
	dev := s.DeviceIDOfIP("192.0.2.9")
	s.AddAIRule(AIFeatureThrottle, dev, &ThrottleProfile{ID: "ai-th-1", Host: "*", Mode: "3g"})

	ai := &Flow{ClientIP: "192.0.2.9", Origin: AIOriginLocal}
	if p := s.aiThrottleFor(ai, "any.test"); p == nil || p.ID != "ai-th-1" {
		t.Fatalf("AI 来源应命中 AI 限速，got %+v", p)
	}
	user := &Flow{ClientIP: "192.0.2.9"}
	if p := s.aiThrottleFor(user, "any.test"); p != nil {
		t.Fatalf("用户流量不应命中 AI 限速，got %+v", p)
	}
}

// AI 脚本规则必须尊重用户「启用脚本」总开关与规则自身 enabled。
func TestAIExtRulesRespectSwitches(t *testing.T) {
	s := newAITestServer(t)
	s.SetAIEnabled(true)
	s.SetAIFeature(AIFeatureScript, true)
	dev := s.DeviceIDOfIP("192.0.2.9")
	s.AddAIRule(AIFeatureScript, dev, &ExtRule{ID: "ai-sc-1", Kind: ExtKindScript, Enabled: true, URL: "*"})
	s.AddAIRule(AIFeatureScript, dev, &ExtRule{ID: "ai-sc-2", Kind: ExtKindScript, Enabled: false, URL: "*"})
	f := &Flow{ClientIP: "192.0.2.9", Origin: AIOriginLocal, URL: "http://a.test/", Method: "GET"}

	s.SetExtConfig(&ExtConfig{ScriptEnabled: true})
	if n := len(s.aiExtRules(ExtKindScript, f)); n != 1 {
		t.Fatalf("启用脚本时只应命中 enabled 的那条，got %d", n)
	}
	s.SetExtConfig(&ExtConfig{ScriptEnabled: false})
	if n := len(s.aiExtRules(ExtKindScript, f)); n != 0 {
		t.Fatalf("用户关闭「启用脚本」后 AI 规则不应生效，got %d", n)
	}
	s.SetExtConfig(&ExtConfig{ScriptEnabled: true, MirrorEnabled: false})
	if n := len(s.aiExtRules(ExtKindMirror, f)); n != 0 {
		t.Fatalf("未开镜像总开关时不应命中，got %d", n)
	}
}

// 台账：AI 新增后又改，还原语义仍是「删掉它」；新增后又删，台账一起清。
func TestAIChangeAddThenUpdateKeepsAdd(t *testing.T) {
	s := newAITestServer(t)
	s.RecordAIChange(AIFeatureRewrite, "r9", "add", nil)
	s.RecordAIChange(AIFeatureRewrite, "r9", "update", &Rule{ID: "r9", Value: "v2"})
	ch := s.AIChanges()
	if len(ch) != 1 || ch[0].Kind != "add" {
		t.Fatalf("add→update 后应保持 add，got %+v", ch)
	}
	s.RecordAIChange(AIFeatureRewrite, "r9", "delete", nil)
	if len(s.AIChanges()) != 0 {
		t.Fatalf("add→delete 后台账应清空，got %+v", s.AIChanges())
	}
}

// 重放来源：只有 AI 发起（ByAI）才标 ai-local，用户重放保持用户来源。
func TestReplayOriginByAI(t *testing.T) {
	s := newAITestServer(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = io.WriteString(w, "ok")
	}))
	defer up.Close()

	f, err := s.Replay(ReplaySpec{Method: "GET", URL: up.URL + "/ai", ByAI: true})
	if err != nil {
		t.Fatalf("AI 重放失败: %v", err)
	}
	if f.Origin != AIOriginLocal {
		t.Fatalf("AI 重放来源 = %q，want %q", f.Origin, AIOriginLocal)
	}

	f2, err := s.Replay(ReplaySpec{Method: "GET", URL: up.URL + "/user"})
	if err != nil {
		t.Fatalf("用户重放失败: %v", err)
	}
	if f2.Origin != "" {
		t.Fatalf("用户重放不应标 AI 来源，got %q", f2.Origin)
	}
}

// 设备管理「刷新」：把当前会话列表里的客户端 IP 登记进注册表；固定状态可持久化。
func TestSyncDevicesFromFlowsAndPin(t *testing.T) {
	s := newAITestServer(t)
	s.mu.Lock()
	s.flows = []*Flow{
		{ID: "f1", ClientIP: "192.0.2.9"},
		{ID: "f2", ClientIP: "192.0.2.9"},
		{ID: "f3", ClientIP: "192.0.2.10"},
	}
	s.mu.Unlock()

	ids, added := s.SyncDevicesFromFlows()
	if len(ids) != 2 || added != 2 {
		t.Fatalf("应登记 2 台设备，got %d (%v)", len(ids), ids)
	}
	if s.DeviceIDByIP("192.0.2.9") == "" || s.DeviceIDByIP("192.0.2.10") == "" {
		t.Fatal("SyncDevicesFromFlows 后应能在注册表按 IP 查到")
	}
	if _, added2 := s.SyncDevicesFromFlows(); added2 != 0 {
		t.Fatalf("二次刷新不应再算新登记，got %d", added2)
	}
	id := s.DeviceIDByIP("192.0.2.9")
	if !s.SetDevicePinned(id, true) {
		t.Fatal("SetDevicePinned 失败")
	}
	if d := s.DeviceByID(id); d == nil || !d.Pinned {
		t.Fatalf("固定状态未生效: %+v", d)
	}
	if !s.SetDevicePinned(id, false) {
		t.Fatal("取消固定失败")
	}
	if d := s.DeviceByID(id); d == nil || d.Pinned {
		t.Fatalf("取消固定未生效: %+v", d)
	}
}
