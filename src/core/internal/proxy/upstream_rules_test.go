package proxy

import "testing"

// H12：二级代理的「允许 / 绕行」模式 + 域名规则（通配符）。
//
// 为什么单测扛这块：规则决定「某个 host 走不走上游」，属**转发路径**上的判定，
// 用 httptest 端到端测要真起上游代理，收益低；这里直接钉判定函数 + 校验/回显。
func TestUpstreamWantedModes(t *testing.T) {
	s := New("127.0.0.1:0", nil)

	// ① 无规则（默认）⇒ 一律走上游 —— 必须与「既有行为」完全一致（零行为变化）
	if !s.upstreamWanted("anything.example") {
		t.Fatal("无规则时应全部走上游（既有行为）")
	}
	if m, spec := s.UpstreamProxyRules(); m != "allow" || spec != "" {
		t.Fatalf("缺省应为 (allow, 空)，得到 (%q,%q)", m, spec)
	}

	// ② allow：只有命中的走上游
	if err := s.SetUpstreamProxyRules("allow", "*.corp.com, 10.0.0.0/8"); err != nil {
		t.Fatalf("SetUpstreamProxyRules: %v", err)
	}
	for _, c := range []struct {
		host string
		want bool
	}{
		{"a.corp.com", true},
		{"corp.com", true},     // *.corp.com 也匹配 apex
		{"10.1.2.3:443", true}, // 网段（带端口）
		{"evil.com", false},
		{"192.168.1.1", false},
	} {
		if got := s.upstreamWanted(c.host); got != c.want {
			t.Errorf("allow: upstreamWanted(%q)=%v，期望 %v", c.host, got, c.want)
		}
	}

	// ③ bypass：命中则**绕开**上游，其余照走
	if err := s.SetUpstreamProxyRules("bypass", "*.corp.com"); err != nil {
		t.Fatalf("SetUpstreamProxyRules: %v", err)
	}
	if s.upstreamWanted("a.corp.com") {
		t.Error("bypass: 命中的应绕开上游")
	}
	if !s.upstreamWanted("other.com") {
		t.Error("bypass: 未命中的应走上游")
	}

	// ④ 非法输入必须报错（上层据此「先校验后落地 + 整条回滚」），且**不得改动现值**
	if err := s.SetUpstreamProxyRules("nope", ""); err == nil {
		t.Error("非法模式应报错")
	}
	if err := s.SetUpstreamProxyRules("allow", "10.0.0.0/33"); err == nil {
		t.Error("非法网段应报错")
	}
	if m, spec := s.UpstreamProxyRules(); m != "bypass" || spec != "*.corp.com" {
		t.Fatalf("非法输入后现值被改动：(%q,%q)", m, spec)
	}

	// ⑤ 空模式 ⇒ 缺省 allow；空规则 ⇒ 清空（回到「全部走上游」）
	if err := s.SetUpstreamProxyRules("", ""); err != nil {
		t.Fatalf("空模式/空规则应当允许: %v", err)
	}
	if m, spec := s.UpstreamProxyRules(); m != "allow" || spec != "" {
		t.Fatalf("清空后应为 (allow, 空)，得到 (%q,%q)", m, spec)
	}
	if !s.upstreamWanted("whatever.example") {
		t.Fatal("清空规则后应回到「全部走上游」")
	}
}
