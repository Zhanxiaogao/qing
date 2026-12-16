//go:build windows

package sysops

// 新增：P1-2 / P2-1 / P2-2 相关判据的回归测试。
//
// ⚠ 本文件**刻意不写真实注册表**：SetSystemProxyEx / ClearSystemProxy /
// ClearOwnedSystemProxyExact 的"真的匹配上了"那一支会改本机 Internet Settings，
// 一旦在测试里跑，开发机与 CI 机的网络设置都会被改掉（而且失败时不一定回得来）。
// 所以这一层只测**判定逻辑**（纯函数）与**不会产生副作用的分支**：
// - 期望值为空 → 绝不认领（不碰注册表）
// - 期望值与实际值不同 → 绝不认领（不碰注册表）
// "真的相同 → 清理" 这一支由 proxyValueMatches 的用例保证判据正确，
// 副作用部分属于集成层面，靠人工自验（见 SKILL.md 的自验清单）。

import (
	"strings"
	"testing"
)

func TestProxyServerValue(t *testing.T) {
	cases := []struct {
		name string
		opts ProxyOptions
		want string
	}{
		{"规则1裸地址", ProxyOptions{Server: "127.0.0.1:9000", Rule: 1}, "127.0.0.1:9000"},
		{"规则0视同规则1", ProxyOptions{Server: "127.0.0.1:9000", Rule: 0}, "127.0.0.1:9000"},
		{"规则2带scheme拆分", ProxyOptions{Server: "127.0.0.1:9000", Rule: 2},
			"http=http://127.0.0.1:9000;https=http://127.0.0.1:9000"},
		{"规则3无scheme拆分", ProxyOptions{Server: "10.0.0.5:9000", Rule: 3},
			"http=10.0.0.5:9000;https=10.0.0.5:9000"},
		{"socks写法", ProxyOptions{Server: "127.0.0.1:9000", Socks: true}, "socks=127.0.0.1:9000"},
		// Socks 优先于 Rule：即便同时给了 Rule=2 也必须是 socks= 写法，
		// 否则会写出一条"看起来像 HTTP 拆分、实际是 socks 端口"的错配置。
		{"socks优先于规则", ProxyOptions{Server: "127.0.0.1:9000", Socks: true, Rule: 2},
			"socks=127.0.0.1:9000"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.opts.ProxyServerValue(); got != c.want {
				t.Errorf("ProxyServerValue() = %q, want %q", got, c.want)
			}
		})
	}
}

// proxyValueMatches 是「谁写的谁认领」的判据核心：注册表值是否就是本程序写进去的那一串。
//
// 关键用例是 "同端口不同主机"：两者都指向本机同一个端口，靠端口探测完全分不出来，
// 只有精确值比对才能区分 —— 这正是 P2-2 里"端口被无关程序占用导致残留清不掉"的解药。
func TestProxyValueMatches(t *testing.T) {
	cases := []struct {
		name string
		cur  string
		exp  string
		want bool
	}{
		{"完全相同", "127.0.0.1:9000", "127.0.0.1:9000", true},
		{"首尾空白被忽略", "  127.0.0.1:9000 ", "127.0.0.1:9000", true},
		{"大小写被忽略", "SOCKS=127.0.0.1:9000", "socks=127.0.0.1:9000", true},

		{"期望值为空", "127.0.0.1:9000", "", false},
		{"期望值仅空白", "127.0.0.1:9000", "   ", false},
		{"注册表为空", "", "127.0.0.1:9000", false},

		// ★ 核心：同端口、不同主机。端口探测分不出来，值比对能。
		{"同端口不同主机", "127.0.0.1:9000", "10.0.0.5:9000", false},
		{"同主机不同端口", "127.0.0.1:9000", "127.0.0.1:7890", false},
		{"人家是clash", "127.0.0.1:7890", "127.0.0.1:9000", false},
		{"多协议拆分逐字比对", "http=http://127.0.0.1:9000;https=http://127.0.0.1:9000",
			"http=127.0.0.1:9000;https=127.0.0.1:9000", false},
		{"前缀相同但不等", "127.0.0.1:90001", "127.0.0.1:9000", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := proxyValueMatches(c.cur, c.exp); got != c.want {
				t.Errorf("proxyValueMatches(%q, %q) = %v, want %v", c.cur, c.exp, got, c.want)
			}
		})
	}
}

// ClearOwnedSystemProxyExact 的**无副作用分支**：不该认领时必须老实说"不是我写的"，
// 并且一个字节都不动注册表。
//
// ⚠ 环境事实：本仓库的自动化环境里 `reg.exe` 被程序黑名单拦下（实测报
// "Access is denied"），因此这里读注册表**一定失败**。这不是缺陷 —— 正好用来钉住
// 一条重要的降级性质：**读不到注册表时绝不能"顺手清理"**。
// 在真实用户机上 reg.exe 可用，读取成功并返回真实值；那时判据由
// TestProxyValueMatches 保证正确。
func TestClearOwnedSystemProxyExact_NoOpWhenNotOurs(t *testing.T) {
	if ok, _ := ClearOwnedSystemProxyExact(""); ok {
		t.Fatal("空期望值绝不能触发清理")
	}
	if ok, _ := ClearOwnedSystemProxyExact("   "); ok {
		t.Fatal("空白期望值绝不能触发清理")
	}

	// 与注册表当前值不一致的期望值 → 必须不清理。
	// 构造一个"绝不可能是本机当前值"的期望值：取当前值再加一段不会出现的后缀。
	cur := SystemProxyServer()
	fake := cur + "?qing-selftest-not-a-real-proxy"
	if cur == "" {
		fake = "qing-selftest-not-a-real-proxy:1"
	}
	ok, err := ClearOwnedSystemProxyExact(fake)
	if ok {
		t.Fatalf("与注册表不一致的期望值绝不该清理（err=%v）", err)
	}
	// 读注册表失败时也必须返回 false —— 这才是"宁可不清理，也不误清"的底线
	if err != nil && !strings.Contains(err.Error(), "denied") && !strings.Contains(err.Error(), "reg.exe") {
		t.Logf("提示：读注册表返回了非预期错误（仍按 false 处理）：%v", err)
	}
}

// SystemProxyServer 是只读接口：不能 panic，且返回值不应带换行/首尾空白
// （它是"记录值"的比对基准，带空白会导致明明同一个值却比不相等）。
func TestSystemProxyServer_ReadOnlyShape(t *testing.T) {
	cur := SystemProxyServer()
	if strings.ContainsAny(cur, "\r\n") {
		t.Errorf("SystemProxyServer() 返回值含换行，会破坏精细比对：%q", cur)
	}
	if cur != strings.TrimSpace(cur) {
		t.Errorf("SystemProxyServer() 返回值未去首尾空白：%q", cur)
	}
}
