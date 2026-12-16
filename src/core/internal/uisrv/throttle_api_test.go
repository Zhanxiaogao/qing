package uisrv

import (
	"testing"

	"qing/core/internal/proxy"
)

// 网速限制的接口级校验：PUT 与导入共用同一套口径。
//
// 锁的是「会静默不生效」的两类配置 —— 空域名（ActiveThrottle 直接返回 nil）、
// 延迟放行两阶段都为 0（等于什么都没配）。这两类若不拦，用户看到的是
// 「明明开着却没效果」，只能怀疑工具坏了。
func TestValidateThrottleProfiles(t *testing.T) {
	cases := []struct {
		name     string
		profiles []proxy.ThrottleProfile
		wantIdx  int
		wantBad  bool
	}{
		{
			name:     "空列表合法",
			profiles: nil,
			wantIdx:  -1,
		},
		{
			name:     "正常域名合法",
			profiles: []proxy.ThrottleProfile{{Host: "*.example.com", Mode: proxy.ThrottleBad}},
			wantIdx:  -1,
		},
		{
			name:     "空域名拒绝",
			profiles: []proxy.ThrottleProfile{{Host: "   ", Mode: proxy.ThrottleBad}},
			wantIdx:  0,
			wantBad:  true,
		},
		{
			name: "第二条空域名要报出下标",
			profiles: []proxy.ThrottleProfile{
				{Host: "a.com", Mode: proxy.ThrottleBad},
				{Host: "", Mode: proxy.ThrottleCustom},
			},
			wantIdx: 1,
			wantBad: true,
		},
		{
			name: "延迟放行两阶段为0拒绝",
			profiles: []proxy.ThrottleProfile{{
				Host: "a.com", Mode: proxy.ThrottleDelay,
				ReqDelay: proxy.DelayRange{MinMs: 0, MaxMs: 0}, RespDelay: proxy.DelayRange{MinMs: 0, MaxMs: 0},
			}},
			wantIdx: 0,
			wantBad: true,
		},
		{
			name: "延迟放行只填请求阶段合法",
			profiles: []proxy.ThrottleProfile{{
				Host: "a.com", Mode: proxy.ThrottleDelay,
				ReqDelay: proxy.DelayRange{MinMs: 500, MaxMs: 500},
			}},
			wantIdx: -1,
		},
		{
			name: "最小耗时两值为0拒绝",
			profiles: []proxy.ThrottleProfile{{
				Host: "a.com", Mode: proxy.ThrottleMinDur,
				MinDuration: proxy.DelayRange{MinMs: 0, MaxMs: 0},
			}},
			wantIdx: 0,
			wantBad: true,
		},
		{
			name: "最小耗时填了下限合法",
			profiles: []proxy.ThrottleProfile{{
				Host: "a.com", Mode: proxy.ThrottleMinDur,
				MinDuration: proxy.DelayRange{MinMs: 1000, MaxMs: 3000},
			}},
			wantIdx: -1,
		},
		{
			name: "域名+路径缺路径拒绝",
			profiles: []proxy.ThrottleProfile{{
				Host: "a.com", Mode: proxy.ThrottleDelay, Match: proxy.ThrottleMatchURL,
				RespDelay: proxy.DelayRange{MinMs: 1000, MaxMs: 1000},
			}},
			wantIdx: 0,
			wantBad: true,
		},
		{
			name: "域名+路径只允许延迟类模式",
			profiles: []proxy.ThrottleProfile{{
				Host: "a.com", Mode: proxy.ThrottleBad, Match: proxy.ThrottleMatchURL, Path: "/api/*",
			}},
			wantIdx: 0,
			wantBad: true,
		},
		{
			name: "域名+路径 + 延迟放行合法",
			profiles: []proxy.ThrottleProfile{{
				Host: "a.com", Mode: proxy.ThrottleDelay, Match: proxy.ThrottleMatchURL, Path: "/api/*",
				RespDelay: proxy.DelayRange{MinMs: 1000, MaxMs: 1000},
			}},
			wantIdx: -1,
		},
		{
			// ：路径维度主机不参与，空域名也必须合法（否则「任意主机」用不了）
			name: "路径维度空域名合法",
			profiles: []proxy.ThrottleProfile{{
				Host: "", Mode: proxy.ThrottleDelay, Match: proxy.ThrottleMatchPath, Path: "/api/*",
				RespDelay: proxy.DelayRange{MinMs: 1000, MaxMs: 1000},
			}},
			wantIdx: -1,
		},
		{
			name: "路径维度缺路径拒绝",
			profiles: []proxy.ThrottleProfile{{
				Host: "", Mode: proxy.ThrottleDelay, Match: proxy.ThrottleMatchPath,
				RespDelay: proxy.DelayRange{MinMs: 1000, MaxMs: 1000},
			}},
			wantIdx: 0,
			wantBad: true,
		},
		{
			name: "路径维度只允许延迟类模式",
			profiles: []proxy.ThrottleProfile{{
				Host: "", Mode: proxy.Throttle3G, Match: proxy.ThrottleMatchPath, Path: "/api/*",
			}},
			wantIdx: 0,
			wantBad: true,
		},
		{
			name: "预设模式不受延迟字段约束",
			profiles: []proxy.ThrottleProfile{{
				Host: "a.com", Mode: proxy.Throttle3G,
			}},
			wantIdx: -1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			idx, msg := validateThrottleProfiles(c.profiles)
			if c.wantBad {
				if msg == "" {
					t.Fatalf("应判为不合法，实际通过")
				}
				if idx != c.wantIdx {
					t.Fatalf("不合法的下标应为 %d，实际 %d（msg=%s）", c.wantIdx, idx, msg)
				}
				return
			}
			if msg != "" {
				t.Fatalf("应判为合法，实际拒绝：第 %d 条 %s", idx, msg)
			}
		})
	}
}
