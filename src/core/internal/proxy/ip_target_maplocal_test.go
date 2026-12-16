package proxy

// IP 目标修正 与 用户地址映射 的优先级回归。
//
// 背景：`withMapTarget` 写的是同一个 context key，后写覆盖先写。
// 本修复会给「IP 目标」自动挂一个「拨号回原 IP」的目标；若用户已经配了
// 该 IP（或所在 CIDR）的地址映射，两者就冲突 —— 用户显式配置必须优先，
// 否则「把某个 IP 段映射到本地服务」会静默失效。
//
// ============================ 为什么用单元测试而不是端到端 ============================
//
// 一开始写的是「SOCKS5 连 IP + SNI 填域名 + 配 mapLocal」的端到端用例，
// 实测发现它**抓不到回归**：把守卫删掉改回无条件写入，测试仍然全绿。
// 原因是那条链路要同时满足「产生 ipDialTarget」「mapLocal 命中」「两者都写 context」
// 才暴露冲突，任何一环在测试环境里不成立（例如 h2 协商、不可路由 IP 的超时）
// 都会让用例退化成「测了个寂寞」。
//
// 所以改为直接把决策抽成 `chooseDialTarget` 并单测它 —— 这是唯一能稳定钉住
// 优先级的地方。端到端只保留一条冒烟（不依赖具体冲突路径）。

import "testing"

// TestChooseDialTarget_UserMapWins 钉住复核Gap 2 的核心：
// 用户配了地址映射时，自动的 ipDialTarget 必须让路。
func TestChooseDialTarget_UserMapWins(t *testing.T) {
	dial, userWins := chooseDialTarget("127.0.0.1:9000", "203.0.113.77:443")
	if dial != "" {
		t.Errorf("用户映射命中时不应再写自动拨号目标，实际 %q", dial)
	}
	if !userWins {
		t.Error("应报告「用户映射优先」，以便调用方记日志")
	}
}

// TestChooseDialTarget_AutoWhenNoMap 反向保护：
// 没有用户映射时，自动修正必须照常生效（别为了修 Gap 2 把功能改没了）。
func TestChooseDialTarget_AutoWhenNoMap(t *testing.T) {
	dial, userWins := chooseDialTarget("", "203.0.113.77:443")
	if dial != "203.0.113.77:443" {
		t.Errorf("无用户映射时应使用自动拨号目标，实际 %q", dial)
	}
	if userWins {
		t.Error("没有用户映射时不该报 userWins")
	}
}

// TestChooseDialTarget_Neither 域名目标（ipDialTarget 为空）：两边都不写。
func TestChooseDialTarget_Neither(t *testing.T) {
	dial, userWins := chooseDialTarget("", "")
	if dial != "" || userWins {
		t.Errorf("域名目标不应产生任何拨号改写（dial=%q userWins=%v）", dial, userWins)
	}
}

// TestChooseDialTarget_MapOnly 只有用户映射（IP 目标无 SNI 时不产生 ipDialTarget）：
// 此时 dial 也应为空 —— 映射已由调用方自己写入 context，本函数不该重复写。
func TestChooseDialTarget_MapOnly(t *testing.T) {
	dial, userWins := chooseDialTarget("127.0.0.1:9000", "")
	if dial != "" {
		t.Errorf("ipDialTarget 为空时不应产生拨号改写，实际 %q", dial)
	}
	if userWins {
		t.Error("ipDialTarget 为空时不算「用户映射赢了冲突」")
	}
}
