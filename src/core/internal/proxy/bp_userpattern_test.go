package proxy

import "testing"

// 锁定「通配前缀 + 路径」断点规则的匹配语义：
//
// 典型规则：enabled=true、pattern='*/v2/config/app/getConfigs' / method='ANY' / onRequest=true / onResponse=false
//
// 这条测试要回答的是：**这个形态本身能不能命中**。
//
// · 若命中 ⇒ 匹配器没问题，用户的「不生效」只能来自「那条 URL 从未以解密后的明文请求出现」
// （未装根 CA / 应用证书固定 → 盲隧道，或该应用走 QUIC/UDP —— 列表里只会有一条 CONNECT/隧道行，
// 没有 URL 可匹配，"命中弹窗"自然永远不弹）；
// · 若不命中 ⇒ 匹配器对「通配前缀 + 路径」这种形态有 bug，必须修。
func TestBreakpoint_UserWildcardPrefixPattern(t *testing.T) {
	s := &Server{}
	s.bpStore.Store(&BreakpointStore{
		Enabled: true,
		Items: []*Breakpoint{{
			ID: "bp-user", Enabled: true, OnRequest: true, Method: "ANY",
			URLPattern: "*/v2/config/app/getConfigs",
		}},
	})

	f := &Flow{
		ID:     "f-1",
		Method: "POST",
		Scheme: "https",
		Host:   "api.example.com",
		Path:   "/v2/config/app/getConfigs",
		URL:    "https://api.example.com/v2/config/app/getConfigs?ver=2",
	}

	if got := s.matchBreakpoint(f, phaseRequest); got == nil {
		t.Fatalf("「通配前缀 + 路径」的断点规则应当命中请求阶段；URL=%q pattern=%q "+
			"（若不命中，说明匹配器对这种形态有 bug）", f.URL, "*/v2/config/app/getConfigs")
	} else if got.ID != "bp-user" {
		t.Fatalf("应返回 bp-user，实际 %q", got.ID)
	}

	// 阶段语义：该规则只开了请求阶段 ⇒ 响应阶段不该命中（否则会在响应侧也挂起）
	if got := s.matchBreakpoint(f, phaseResponse); got != nil {
		t.Error("只开请求阶段的规则不该在响应阶段命中")
	}

	// ⭐ 用户真实形态：路径相同但**带查询串**也必须命中。
	// 旧实现只按整条 URL 全串通配 ⇒ `?ver=2` 一挂上就永不命中（这就是"能开但不生效"）。
	for _, u := range []string{
		"https://api.example.com/v2/config/app/getConfigs",
		"https://api.example.com/v2/config/app/getConfigs?ver=2",
		"https://api.example.com/v2/config/app/getConfigs?a=1&b=2#frag",
	} {
		ff := &Flow{ID: "f-q", Method: "POST", Scheme: "https", Host: "api.example.com", URL: u}
		if got := s.matchBreakpoint(ff, phaseRequest); got == nil {
			t.Errorf("带查询串/fragment 的真实 URL 应当命中：%q", u)
		}
	}

	// 反向：路径不同的请求不该命中（防止通配符过宽 —— 例如 * 匹配了整个 URL 导致"全命中"）
	other := &Flow{ID: "f-2", Method: "GET", Scheme: "https", Host: "api.example.com",
		Path: "/other/path", URL: "https://api.example.com/other/path"}
	if got := s.matchBreakpoint(other, phaseRequest); got != nil {
		t.Error("不相关路径不该命中：通配符不能宽到全命中")
	}

	// 总开关关闭 ⇒ 一律不命中（这一条曾经是"开关关了还在拦"的来源）
	s.bpStore.Store(&BreakpointStore{
		Enabled: false,
		Items: []*Breakpoint{{
			ID: "bp-user", Enabled: true, OnRequest: true, Method: "ANY",
			URLPattern: "*/v2/config/app/getConfigs",
		}},
	})
	if got := s.matchBreakpoint(f, phaseRequest); got != nil {
		t.Error("总开关关闭时不该命中")
	}
}
