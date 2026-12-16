package proxy

import "testing"

// （需求2）：拦截器命中明细的语义测试。
//
// 这组测试锁的是**三件容易在后续改动里被悄悄破坏**的事：
// ① markInterceptor 必须**同时**维护老字段 Interceptors 与新字段 InterceptorHits
// —— 只维护一个会造出「列表图标亮着但详情页签是空的」这种自相矛盾的界面；
// ② 计数的归并键是 (Kind, ID, Name) **三元组**，不是 (Kind, ID)
// —— mapLocal / gate 没有 id，用二元组会把互不相干的映射规则合并成一条；
// ③ cloneFlow 必须深拷贝 InterceptorHits
// —— 浅拷贝会让后续 append 踩到已下发给前端的快照（与 Notes / Interceptors 同族）。

func TestMarkInterceptor_BothFields(t *testing.T) {
	f := &Flow{}
	f.markInterceptor("rewrite", "r-1", "替换响应-测试", HitDirRequest)

	if len(f.Interceptors) != 1 || f.Interceptors[0] != "rewrite" {
		t.Fatalf("老字段 Interceptors 应被同步打上 rewrite，实际 %v", f.Interceptors)
	}
	if len(f.InterceptorHits) != 1 {
		t.Fatalf("明细应恰好 1 条，实际 %v", f.InterceptorHits)
	}
	h := f.InterceptorHits[0]
	if h.Kind != "rewrite" || h.ID != "r-1" || h.Name != "替换响应-测试" || h.Count != 1 {
		t.Fatalf("明细字段不符：%+v", h)
	}
}

func TestMarkInterceptor_OldFieldStaysDeduped(t *testing.T) {
	f := &Flow{}
	f.markInterceptor("rewrite", "r-1", "甲", HitDirRequest)
	f.markInterceptor("rewrite", "r-2", "乙", HitDirRequest)

	// 老字段是**类别集合**：两条不同规则仍只留一个 "rewrite"
	if len(f.Interceptors) != 1 {
		t.Fatalf("Interceptors 应保持去重（1 个类别），实际 %v", f.Interceptors)
	}
	// 新字段是**明细**：两条规则各占一行
	if len(f.InterceptorHits) != 2 {
		t.Fatalf("明细应有 2 条不同规则，实际 %v", f.InterceptorHits)
	}
}

func TestAddInterceptorHit_SameRuleCounts(t *testing.T) {
	f := &Flow{}
	// 同一规则在请求侧 + 响应侧各命中一次
	f.markInterceptor("rewrite", "r-1", "替换响应-测试", HitDirRequest)
	f.markInterceptor("rewrite", "r-1", "替换响应-测试", HitDirResponse)

	if len(f.InterceptorHits) != 1 {
		t.Fatalf("同一规则应只占 1 行，实际 %v", f.InterceptorHits)
	}
	if got := f.InterceptorHits[0].Count; got != 2 {
		t.Fatalf("次数应为 2，实际 %d", got)
	}
}

// 这条是三元组键的**存在理由**：mapLocal 没有 id，只能靠 Pattern 区分。
// 若哪天有人把归并键简化成 (Kind, ID)，这里会立刻红。
func TestAddInterceptorHit_IDlessRulesSeparatedByName(t *testing.T) {
	f := &Flow{}
	f.markInterceptor("mapLocal", "", "example.com", HitDirRequest)
	f.markInterceptor("mapLocal", "", "*.cdn.example.com", HitDirRequest)
	f.markInterceptor("mapLocal", "", "example.com", HitDirRequest) // 再命中第一条

	if len(f.InterceptorHits) != 2 {
		t.Fatalf("两条不同的无 id 规则必须各占一行，实际 %v", f.InterceptorHits)
	}
	byName := map[string]int{}
	for _, h := range f.InterceptorHits {
		byName[h.Name] = h.Count
	}
	if byName["example.com"] != 2 || byName["*.cdn.example.com"] != 1 {
		t.Fatalf("次数分配不对：%v", byName)
	}
}

func TestAddInterceptorHit_GateMergesIntoOne(t *testing.T) {
	f := &Flow{}
	f.markInterceptor("gate", "", "", HitDirRequest)
	f.markInterceptor("gate", "", "", HitDirRequest)

	if len(f.InterceptorHits) != 1 || f.InterceptorHits[0].Count != 2 {
		t.Fatalf("网关无规则对象，应合并成 1 条计 2 次，实际 %v", f.InterceptorHits)
	}
	if f.InterceptorHits[0].Name != "" {
		t.Fatalf("网关不应有名字（中文兜底标签由前端按 Kind 给），实际 %q", f.InterceptorHits[0].Name)
	}
}

func TestCloneFlow_DeepCopiesInterceptorHits(t *testing.T) {
	orig := &Flow{ID: "f-1"}
	orig.markInterceptor("rewrite", "r-1", "甲", HitDirRequest)

	c := cloneFlow(orig)
	c.markInterceptor("rewrite", "r-2", "乙", HitDirRequest)

	if len(orig.InterceptorHits) != 1 {
		t.Fatalf("cloneFlow 未深拷贝 InterceptorHits，原会话被追加成 %+v", orig.InterceptorHits)
	}
	if len(c.InterceptorHits) != 2 {
		t.Fatalf("副本应能独立追加，实际 %+v", c.InterceptorHits)
	}
	// 顺手确认共享底层数组不会互相改次数
	c.addInterceptorHit("rewrite", "r-1", "甲", HitDirRequest)
	if orig.InterceptorHits[0].Count != 1 {
		t.Fatalf("改动副本却影响到了原会话次数：%+v", orig.InterceptorHits)
	}
}

func TestInterceptorHit_DirectionCounts(t *testing.T) {
	f := &Flow{}
	// 同一规则：请求侧 1 次 + 响应侧 2 次
	f.markInterceptor("rewrite", "r-1", "甲", HitDirRequest)
	f.markInterceptor("rewrite", "r-1", "甲", HitDirResponse)
	f.markInterceptor("rewrite", "r-1", "甲", HitDirResponse)

	if len(f.InterceptorHits) != 1 {
		t.Fatalf("同一规则应只占 1 行，实际 %+v", f.InterceptorHits)
	}
	h := f.InterceptorHits[0]
	if h.Count != 3 || h.ReqCount != 1 || h.RespCount != 2 {
		t.Fatalf("方向计数不符：%+v（期望 Count=3 Req=1 Resp=2）", h)
	}

	// 只命中请求侧的规则：响应侧必须为 0（详情页签按方向显示就靠这个）
	f.markInterceptor("breakpoint", "b-1", "乙", HitDirRequest)
	b := f.InterceptorHits[1]
	if b.ReqCount != 1 || b.RespCount != 0 || b.Count != 1 {
		t.Fatalf("仅请求侧命中应 Req=1 Resp=0 Count=1，实际 %+v", b)
	}
}

func TestInterceptorNameFallback(t *testing.T) {
	cases := []struct{ name, filter, pattern, want string }{
		{"规则甲", "host=example.com", "example.com", "规则甲"}, // 有名字优先用名字
		{"  ", "host=example.com", "example.com", "host=example.com"},
		{"", "", "example.com", "example.com"},
		{"", "", "", ""},
	}
	for _, c := range cases {
		if got := interceptorNameFallback(c.name, c.filter, c.pattern); got != c.want {
			t.Errorf("interceptorNameFallback(%q,%q,%q) = %q，期望 %q",
				c.name, c.filter, c.pattern, got, c.want)
		}
	}
}
