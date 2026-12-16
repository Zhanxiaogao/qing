package proxy

import "testing"

// 见 SPEC/ref §12
//
// 这组测试锁住三件事：
// ① 网关 L4 的「屏蔽」条目真的会经既有闸门（proxy.go 里那 5 处 ShouldBlockHost 调用点）生效；
// 见 SPEC/ref §12
// ③ 老名单迁移是**幂等**的，且迁移后由网关统一表达。

func TestGatewayL4BlockEnforcedThroughHostGate(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{gwEntry("屏蔽广告", GWLayerL4, GWBlock, GWRuleDomain, "*ads.example.com*")},
	})
	blocked, why, explicit := s.ShouldBlockHostEx("ads.example.com:443")
	if !blocked || !explicit {
		t.Fatalf("网关 L4 屏蔽条目应经闸门拦截且计入留痕，实际 blocked=%v explicit=%v why=%q", blocked, explicit, why)
	}
	if ok, _ := s.ShouldBlockHost("normal.example.com:443"); ok {
		t.Fatal("未命中屏蔽条目的域名不该被拦")
	}
}

func TestGatewayL4AllowOnlyEnforced(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{gwEntry("仅允许内网", GWLayerL4, GWAllow, GWRuleDomain, "*internal.example.com*")},
	})
	if ok, _ := s.ShouldBlockHost("api.internal.example.com:443"); ok {
		t.Fatal("命中「仅允许」的域名必须放行")
	}
	// 改：网关「仅允许」未命中 ⇒ **绕行**，不是拒绝。
	//
	// 此前这里断言的是「应被拒绝」，依据写的是「外部工具 文档：仅允许 = 只放行命中项」；
	// 但同一份代码里 gateway.go 与 gateway_test.go 引的是另一份官方文档：
	// 「非匹配的流量将执行绕行策略，**不是屏蔽**」，并注明「写成屏蔽会让用户直接断网」。
	// 两处语义冲突（连测试都是分裂的），实测也确实表现为「未命中就被 403 拦下」。
	// 已按官方文档统一为「绕行」—— 未命中的流量可访问、只是不记录。
	//
	// ⚠ 老「放行名单」（SetHostAccess / hostGate）**仍是白名单语义**，见
	// flowmeta_test.go:TestShouldBlockHostEx_ExplicitSemantics；两者刻意并存：
	// 老名单经 MigrateLegacyHostAccess 迁进网关后才获得网关语义。
	blocked, _, explicit := s.ShouldBlockHostEx("www.google.com:443")
	if blocked {
		t.Fatal("「仅允许」未命中应走绕行（可访问、不记录），不是拒绝 —— 官方文档：非匹配的流量将执行绕行策略")
	}
	if explicit {
		t.Fatal("未命中「仅允许」不是「点名拦截」，不该计入拦截图痕（否则每条 CONNECT 都会刷屏）")
	}
}

func TestGatewayL4BypassDoesNotAffectHostGate(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{gwEntry("绕行", GWLayerL4, GWBypass, GWRuleDomain, "*github.com*")},
	})
	// 绕行走的是 handleConnect 里的盲转发分支，不该被闸门拦下
	if ok, _ := s.ShouldBlockHost("api.github.com:443"); ok {
		t.Fatal("绕行条目不该在闸门层拦截（否则会变成屏蔽）")
	}
}

func TestMigrateLegacyHostAccessIsIdempotent(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	if err := s.SetHostAccess("ads.example.com, *.tracker.com", "*.internal.example.com"); err != nil {
		t.Fatalf("应用老名单失败: %v", err)
	}
	c := s.GatewayConfig()
	var blockN, allowN int
	for _, e := range c.Entries {
		if e.Layer == GWLayerL4 && e.Action == GWBlock {
			blockN += len(e.Rules)
		}
		if e.Layer == GWLayerL4 && e.Action == GWAllow {
			allowN += len(e.Rules)
		}
	}
	if blockN != 2 || allowN != 1 {
		t.Fatalf("迁移应产生 屏蔽2条 + 仅允许1条，实际 %d/%d", blockN, allowN)
	}
	if !c.Migrated || !c.Enabled {
		t.Fatalf("迁移后应置 Migrated 且总开关打开（否则用户以为名单失效），实际 %+v", c.Migrated)
	}
	// 再应用一次（模拟用户重新进设置页点保存）：不得重复搬
	if err := s.SetHostAccess("ads.example.com, *.tracker.com", "*.internal.example.com"); err != nil {
		t.Fatal(err)
	}
	c2 := s.GatewayConfig()
	n2 := 0
	for _, e := range c2.Entries {
		if e.Layer == GWLayerL4 {
			n2 += len(e.Rules)
		}
	}
	if n2 != 3 {
		t.Fatalf("迁移必须幂等，实际 L4 规则数 = %d（应仍为 3）", n2)
	}
}

func TestMigrateSkippedWhenNothingToMigrate(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	if n, done := s.MigrateLegacyHostAccess("", "  "); n != 0 || done {
		t.Fatalf("空名单不该产生迁移，实际 n=%d done=%v", n, done)
	}
}

// R1 收尾：迁移之后，设置页里那两个输入框必须**继续写回**网关条目。
// 否则迁移只做一次 ⇒ 用户改名单静默无效（这是 R1 引入的真缺陷，本测试防它回归）。
func TestLegacyListsWriteBackAfterMigration(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	if err := s.SetHostAccess("a.com", "b.com"); err != nil {
		t.Fatal(err)
	}
	// 改成新的两份名单：条目应被**更新**而不是追加重建
	if err := s.SetHostAccess("c.com,d.com", "e.com"); err != nil {
		t.Fatal(err)
	}
	c := s.GatewayConfig()
	entries := 0
	var blockRules, allowRules int
	for _, e := range c.Entries {
		if e.MigratedFrom == "block" {
			entries++
			blockRules = len(e.Rules)
		}
		if e.MigratedFrom == "allow" {
			entries++
			allowRules = len(e.Rules)
		}
	}
	if entries != 2 {
		t.Fatalf("迁移条目应仍是 2 条（更新而非重建），实际 %d", entries)
	}
	if blockRules != 2 || allowRules != 1 {
		t.Fatalf("名单应被写回：期望 屏蔽2/仅允许1，实际 %d/%d", blockRules, allowRules)
	}
	if ok, _ := s.ShouldBlockHost("c.com:443"); !ok {
		t.Fatal("写回后的新拦截项应立刻生效")
	}
	// ⚠ 不能直接断言 a.com 不被拒：此时「仅允许」非空，未命中者一律被拒是**正确语义**。
	// 要断言的是「a.com 不再作为**点名拦截**命中」（explicit 才是"命中屏蔽条目"的标志）。
	if ok, why, explicit := s.ShouldBlockHostEx("a.com:443"); ok && explicit {
		t.Fatalf("被替换掉的旧拦截项不该再作为点名拦截命中，实际 why=%q", why)
	}
	// 清空名单 → 迁移条目应被移除
	if err := s.SetHostAccess("", ""); err != nil {
		t.Fatal(err)
	}
	for _, e := range s.GatewayConfig().Entries {
		if e.MigratedFrom != "" {
			t.Fatalf("名单清空后迁移条目应移除，实际仍在：%+v", e.Name)
		}
	}
}
