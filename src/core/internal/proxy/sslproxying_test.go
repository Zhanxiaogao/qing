package proxy

import (
	"encoding/json"
	"testing"
)

// ① 默认配置：两个内置 profile + 选中「全部拦截」+ 开
func TestSSLProxying_Default(t *testing.T) {
	c := DefaultSSLProxyingConfig()
	if err := c.Validate(); err != nil {
		t.Fatalf("默认配置应合法: %v", err)
	}
	if len(c.Profiles) != 2 {
		t.Fatalf("应有 2 个内置 profile，实际 %d", len(c.Profiles))
	}
	if c.Index != 0 {
		t.Errorf("默认应选中第 0 个（全部拦截），实际 %d", c.Index)
	}
	if !c.IsEnabled {
		t.Error("默认应开启（保持历史 autoDecrypt=true 行为）")
	}
	if c.Profiles[0].ID != SSLInternalIncludeAllID {
		t.Errorf("第 0 个应是 include-all，实际 %q", c.Profiles[0].ID)
	}
	if c.Profiles[1].ID != SSLInternalExcludeAllID {
		t.Errorf("第 1 个应是 exclude-all，实际 %q", c.Profiles[1].ID)
	}
	for _, p := range c.Profiles {
		if !p.Internal {
			t.Errorf("%q 应标记 Internal", p.ID)
		}
		if len(p.Rules) != 1 || p.Rules[0] != "*" {
			t.Errorf("%q 的 rules 应为 [\"*\"]，实际 %v", p.ID, p.Rules)
		}
	}
	// 默认（全部拦截）下任意域名都解密
	for _, h := range []string{"a.com", "b.com:443", "192.168.1.1"} {
		if !c.Decide(h) {
			t.Errorf("默认应解密 %q", h)
		}
	}
}

// ② 全部绕行：任何域名都不解密
func TestSSLProxying_BypassAll(t *testing.T) {
	c := DefaultSSLProxyingConfig()
	c.Index = 1 // 全部绕行
	for _, h := range []string{"a.com", "b.com:443"} {
		if c.Decide(h) {
			t.Errorf("「全部绕行」下不应解密 %q", h)
		}
	}
}

// ③ 总开关关闭 ⇒ 全部绕行（优先级高于 profile）
func TestSSLProxying_DisabledOverridesProfile(t *testing.T) {
	c := DefaultSSLProxyingConfig()
	c.IsEnabled = false
	if c.Decide("a.com") {
		t.Error("总开关关闭时不应解密任何域名")
	}
}

// ④ include 模式：只解密命中的
func TestSSLProxying_IncludeMode(t *testing.T) {
	c := SSLProxyingConfig{
		Profiles: []SSLProxyingProfile{{
			ID: "p1", Name: "只解密 a.com", Mode: SSLModeInclude,
			Rules: []string{"*.a.com", "exact.b.com"},
		}},
		Index: 0, IsEnabled: true,
	}
	cases := []struct {
		host string
		want bool
	}{
		{"x.a.com", true},
		{"x.a.com:443", true},
		{"exact.b.com", true},
		{"other.b.com", false},
		{"c.org", false},
	}
	for _, tc := range cases {
		if got := c.Decide(tc.host); got != tc.want {
			t.Errorf("include 模式 %q: want decrypt=%v, got %v", tc.host, tc.want, got)
		}
	}
}

// ⑤ exclude 模式：只绕行命中的（= 旧 ignoreHosts 语义）
func TestSSLProxying_ExcludeMode(t *testing.T) {
	c := SSLProxyingConfig{
		Profiles: []SSLProxyingProfile{{
			ID: "p1", Name: "绕行 pinned", Mode: SSLModeExclude,
			Rules: []string{"*.pinned.com", "internal.local"},
		}},
		Index: 0, IsEnabled: true,
	}
	cases := []struct {
		host string
		want bool
	}{
		{"api.pinned.com", false}, // 命中 ⇒ 绕行
		{"internal.local", false},
		{"normal.com", true},
	}
	for _, tc := range cases {
		if got := c.Decide(tc.host); got != tc.want {
			t.Errorf("exclude 模式 %q: want decrypt=%v, got %v", tc.host, tc.want, got)
		}
	}
}

// ⑥ 空 rules：include 全绕行 / exclude 全解密
func TestSSLProxying_EmptyRules(t *testing.T) {
	inc := SSLProxyingConfig{
		Profiles:  []SSLProxyingProfile{{ID: "p", Mode: SSLModeInclude, Rules: nil}},
		Index:     0,
		IsEnabled: true,
	}
	if inc.Decide("a.com") {
		t.Error("include + 空 rules 应全部绕行")
	}
	exc := SSLProxyingConfig{
		Profiles:  []SSLProxyingProfile{{ID: "p", Mode: SSLModeExclude, Rules: nil}},
		Index:     0,
		IsEnabled: true,
	}
	if !exc.Decide("a.com") {
		t.Error("exclude + 空 rules 应全部解密")
	}
}

// ⑦ index 越界 / -1：无生效 profile ⇒ 全部解密（保守）
func TestSSLProxying_NoActiveProfile(t *testing.T) {
	for _, idx := range []int{-1, 5, 99} {
		c := SSLProxyingConfig{
			Profiles:  []SSLProxyingProfile{{ID: "p", Mode: SSLModeInclude, Rules: []string{"x.com"}}},
			Index:     idx,
			IsEnabled: true,
		}
		if !c.Decide("any.com") {
			t.Errorf("index=%d 时无生效 profile，应全部解密", idx)
		}
		if c.Silent() {
			t.Errorf("index=%d 时不应报 silent", idx)
		}
	}
}

// ⑧ silent 跟 profile 走
func TestSSLProxying_SilentFollowsProfile(t *testing.T) {
	c := DefaultSSLProxyingConfig()
	if c.Silent() {
		t.Error("默认 profile 的 silent 应为 false")
	}
	c.Profiles[0].Silent = true
	if !c.Silent() {
		t.Error("设为 true 后应报告 silent")
	}
	c.Index = 1 // 切到另一个 profile（silent=false）
	if c.Silent() {
		t.Error("切到未开 silent 的 profile 后应为 false")
	}
}

// ⑨ Validate：各种非法输入都要拒
func TestSSLProxying_ValidateRejects(t *testing.T) {
	bad := []struct {
		name string
		c    SSLProxyingConfig
	}{
		{"空 profiles", SSLProxyingConfig{Profiles: nil}},
		{"index 越界", SSLProxyingConfig{
			Profiles: []SSLProxyingProfile{{ID: "a", Mode: SSLModeInclude}}, Index: 3}},
		{"缺 id", SSLProxyingConfig{
			Profiles: []SSLProxyingProfile{{ID: "", Mode: SSLModeInclude}}, Index: 0}},
		{"id 重复", SSLProxyingConfig{
			Profiles: []SSLProxyingProfile{
				{ID: "x", Mode: SSLModeInclude}, {ID: "x", Mode: SSLModeExclude}},
			Index: 0}},
		{"mode 非法", SSLProxyingConfig{
			Profiles: []SSLProxyingProfile{{ID: "a", Mode: "bogus"}}, Index: 0}},
	}
	for _, tc := range bad {
		if err := tc.c.Validate(); err == nil {
			t.Errorf("%s: 应被拒绝", tc.name)
		}
	}
	// index = -1 是合法的（表示未选）
	ok := SSLProxyingConfig{
		Profiles: []SSLProxyingProfile{{ID: "a", Mode: SSLModeInclude}}, Index: -1}
	if err := ok.Validate(); err != nil {
		t.Errorf("index=-1 应合法: %v", err)
	}
}

// ⑩ 验证 JSON 序列化字段名与枚举格式保持稳定
func TestSSLProxying_JSONShape(t *testing.T) {
	c := DefaultSSLProxyingConfig()
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`"profiles"`, `"index"`, `"isEnabled"`,
		`"rules"`, `"mode"`, `"silent"`, `"include"`, `"exclude"`} {
		if !contains(s, want) {
			t.Errorf("JSON 缺少 %s\n实际: %s", want, s)
		}
	}
	// 反序列化回来必须等价
	var back SSLProxyingConfig
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if err := back.Validate(); err != nil {
		t.Errorf("往返后应合法: %v", err)
	}
	if back.Profiles[0].Mode != SSLModeInclude {
		t.Errorf("mode 往返丢失：%q", back.Profiles[0].Mode)
	}
	if !back.IsEnabled || back.Index != 0 {
		t.Error("isEnabled/index 往返丢失")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
