package proxy

import (
	"testing"
	"time"
)

// A24：断点挂起超时由硬编码常量改为可配。
//
// 这条单测钉住三件事：
// 1. 零值（未配置）必须回到默认 breakpointTimeout —— 否则「没动过设置」的行为会悄悄改变；
// 2. 正数按秒生效；
// 3. 0 / 负数一律视为「回到默认」（前端留空即发 0，不该变成「立即超时」）。
//
// 为什么值得单独测：breakpointTimeout 的四个引用点全部在**真实请求路径**上，
// 一旦读成 0，断点会瞬间自动放行 —— 界面上看起来像「断点根本没生效」，
// 极难从现象反推。而这里用零值 Server 就能精确验，不需要起代理。
func TestBreakpointTimeout_DefaultAndOverride(t *testing.T) {
	s := &Server{}

	if got := s.BreakpointTimeout(); got != breakpointTimeout {
		t.Fatalf("零值应回到默认 %v，实际 %v", breakpointTimeout, got)
	}

	s.SetBreakpointTimeoutSec(5)
	if got := s.BreakpointTimeout(); got != 5*time.Second {
		t.Fatalf("SetBreakpointTimeoutSec(5) 应得 5s，实际 %v", got)
	}

	s.SetBreakpointTimeoutSec(600)
	if got := s.BreakpointTimeout(); got != 600*time.Second {
		t.Fatalf("SetBreakpointTimeoutSec(600) 应得 600s，实际 %v", got)
	}

	// 0 = 回到默认（前端「留空」走这条）
	s.SetBreakpointTimeoutSec(0)
	if got := s.BreakpointTimeout(); got != breakpointTimeout {
		t.Fatalf("0 应回到默认 %v，实际 %v", breakpointTimeout, got)
	}

	// 负数同样回到默认，绝不能变成「立即超时」
	s.SetBreakpointTimeoutSec(-1)
	if got := s.BreakpointTimeout(); got != breakpointTimeout {
		t.Fatalf("负数应回到默认 %v，实际 %v（不得为 0）", breakpointTimeout, got)
	}
}
