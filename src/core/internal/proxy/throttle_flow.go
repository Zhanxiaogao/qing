package proxy

// 请求级网速限制。
//
// 连接层（throttle.go 的 throttleConn）只看得见字节流，没有「一个请求」的边界：
// · 按连接层掷丢包，会把标称 10% 放大成 1KB 响应 35%、1MB 响应 100% 的失败；
// · 按连接层付延迟，会被 bufio 的多次小读按倍数放大（实测 100ms 配置下一个
// 200B 响应耗时 600ms）。
// 所以请求层负责三件需要「请求边界」的事：
// · 丢包：每请求掷一次。 定板：不再回 502 —— 502 是「网关/后端挂了」的
// 假信号，会让 App 走错误分支而不是断网分支。「离线（无响应）」预设 = **挂住不响应**，
// 等客户端自己超时；其余（「离线（断开）」/ 部分丢包 / 自定义 100%）= **断开连接**
// （与断点中止同款，不发任何状态码）；
// · 延迟放行（mode=delay）：转发前等 reqDelay、写响应头前等 respDelay，每次都追加；
// · 最小耗时（mode=mindur）：从请求到达到写响应头至少 N 毫秒，不足才补齐。
// 入口只有 4 处（h1 MITM / h2 MITM / 明文 HTTP / 明文隧道），每处两个调用点：
// 请求转发前、响应写回前（最小耗时与响应延迟共用同一个"写回前"位置）。
//
// 刻意没覆盖的边界（与 throttle.go 文件头的记录保持一致）：
// · Map Local 直接回文件：不去上游，不掷丢包、不加延迟放行；
// · WebSocket 101 之后的帧转发；
// · 未解密隧道。

import (
	"context"
	"math/rand"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// throttleDecision 是「这个请求还能不能继续发往上游」的三态结论。
type throttleDecision int

const (
	throttlePass  throttleDecision = iota // 放行
	throttleDrop                          // 部分丢包命中：断开连接，不发任何状态码
	throttleHang                          // 仅「离线（无响应）」预设：挂住不响应，等客户端自己放弃
	throttleAbort                         // 等待期间客户端已断开：直接返回，不用回包
)

// throttleFlowRule 找出该请求命中的规则：AI 独立规则优先，其次用户当前生效规则。
//
// 选择顺序必须与 gate.go 的 dialWithMap **完全一致**，否则连接层的带宽/延迟
// 与请求层的丢包/延迟放行会落在两条不同的规则上（用户看到的会是「混着生效」）。
func (s *Server) throttleFlowRule(f *Flow, host string) *ThrottleProfile {
	if f != nil && aiOriginOK(f) {
		if ai := s.aiThrottleFor(f, host); ai != nil {
			return ai
		}
	}
	p := s.ActiveThrottle()
	if p == nil || !s.throttleRuleMatches(p, f, host) {
		return nil
	}
	return p
}

// throttleDeviceMatched 报告该请求是否来自白名单里的设备。
//
// 两种 id 都认：注册表的当前 id（可能是 mac:<mac>）与「ip:<ip>」兜底 ——
// 新设备刚出现、还没从 ARP 表读到 MAC 时，用户勾中的就是 ip:<ip>，不能被判成不命中。
func (s *Server) throttleDeviceMatched(f *Flow, ids []string) bool {
	if f == nil || len(ids) == 0 {
		return false
	}
	ip := strings.TrimSpace(f.ClientIP)
	if ip == "" {
		return false
	}
	dev := s.DeviceIDOfIP(ip)
	for _, id := range ids {
		if id == "" {
			continue
		}
		if id == dev || id == "ip:"+ip {
			return true
		}
	}
	return false
}

// throttleRuleMatches 是包级 throttleRuleMatches 的「带设备」版本：
// 先按生效的设备范围过滤，再复用同一套 host / path 判定。
//
// 为什么保留包级函数：AI 规则（uisrv/ai_independent.go）与既有测试只关心 host/path，
// 设备范围回答的是另一件事（这条规则对哪台设备生效），两者正交。
func (s *Server) throttleRuleMatches(p *ThrottleProfile, f *Flow, host string) bool {
	if p == nil {
		return false
	}
	if scope, ids := resolveEffectiveDeviceScope(s.ThrottleConfig(), p); scope == ThrottleDeviceSelected {
		if !s.throttleDeviceMatched(f, ids) {
			return false
		}
	}
	return throttleRuleMatches(p, f, host)
}

// throttleRuleMatches 判断一条规则是否命中当前请求。
//
// host 维度与原来完全一致（hostPatternMatch，可带通配与网段）；url 维度再加路径：
// - 路径按**重写规则同一个匹配器**：含 `*` / `?` 时走 wildcardMatch，否则子串命中。
// ⚠ 主语不同：重写比的是**整条 URL**（f.URL），这里只比**路径**（flowRawPath），
// 所以 `/a/*` 这种不带前导 `*` 的写法在限速能命中、在重写不会；
// 大小写敏感（wildcardMatch 与重写里的 strings.Contains 都不做归一，这里也不做）；
// - 只比路径、不含 query，且保留百分号编码（与原请求行一致，见 flowRawPath）；
// - Path 为空 = 整站（等价于选了 url 维度但没填路径，校验层会拒绝）。
func throttleRuleMatches(p *ThrottleProfile, f *Flow, host string) bool {
	if p == nil {
		return false
	}
	switch p.Match {
	case ThrottleMatchPath:
		// 只比路径：主机不参与（任意主机都算），见用户 定板。
		if strings.TrimSpace(p.Path) == "" {
			return false
		}
		return pathPatternMatch(p.Path, flowRawPath(f), p.wildcardOn())
	case ThrottleMatchURL:
		// 旧值：主机 AND 路径（兼容既有数据）。
		if !hostPatternMatch(p.Host, host) {
			return false
		}
		if strings.TrimSpace(p.Path) == "" {
			return true
		}
		return pathPatternMatch(p.Path, flowRawPath(f), p.wildcardOn())
	default: // host / 空（旧数据）
		return hostPatternMatch(p.Host, host)
	}
}

// wildcardOn：路径维度是否按 `*` / `?` 通配（缺省 = 开，与重写规则的默认一致）。
func (p *ThrottleProfile) wildcardOn() bool {
	return p.Wildcard == nil || *p.Wildcard
}

// flowRawPath 取「与原请求行一致」的路径：保留 %XX 编码、去掉 query。
// 重写规则比的是 RequestURI 原文；限速只比路径部分，所以用 EscapedPath，
// 不能直接用 f.Path（那是 url.Parse 之后已解码的路径，%2F 会被拆成 /）。
func flowRawPath(f *Flow) string {
	if f == nil {
		return ""
	}
	if f.URL != "" {
		if u, err := url.Parse(f.URL); err == nil {
			if ep := u.EscapedPath(); ep != "" {
				return ep
			}
		}
	}
	return f.Path
}

// pathPatternMatch 是路径维度的匹配（与重写规则同一个匹配器、大小写敏感）：
// 通配符开启且含 `*` / `?` 时走 wildcardMatch，否则按字面量子串。
func pathPatternMatch(pattern, path string, wildcard bool) bool {
	p := strings.TrimSpace(pattern)
	u := strings.TrimSpace(path)
	if p == "" {
		return true
	}
	if u == "" {
		return false
	}
	if wildcard && strings.ContainsAny(p, "*?") {
		return wildcardMatch(p, u)
	}
	return strings.Contains(u, p)
}

// throttleBeforeRequest 在请求发往上游之前调用：先掷丢包，再等「请求延迟」。
//
// 丢包放在延迟之前：命中丢包的请求不该再白等一段时间，否则「丢了」和「慢了」
// 两种现象混在一起，排查时分不清。
//
// 定板：命中丢包时**不再回 502**，按丢包率分两档：
// - 「离线（无响应）」预设（唯一一档）：throttleHang —— 挂住不发任何字节，等客户端自己超时；
// - 其余（「离线（断开）」预设 / 弱网 10% / 2G 2.5% / 自定义 100% / 部分丢包）：throttleDrop —— 断开连接。
//
// 定板：挂住是**预设专属**语义 —— 自定义填 100% 也归断开，
// 这样「确定性断连」不用靠 99.9% 去碰运气。
// 502 是「网关/后端挂了」的假信号，会让 App 走错误分支；真实断网应当是「没有响应」。
func (s *Server) throttleBeforeRequest(ctx context.Context, f *Flow, host string) throttleDecision {
	p := s.throttleFlowRule(f, host)
	if p == nil {
		return throttlePass
	}
	loss := p.LossRate()
	if p.Mode == ThrottleOffline {
		markThrottleDrop(f, p, true)
		return throttleHang
	}
	if loss > 0 && rand.Float64() < loss {
		markThrottleDrop(f, p, false)
		return throttleDrop
	}
	req, _ := p.ThrottleDelays()
	if d := req.Duration(); d > 0 && !waitThrottleDelay(ctx, d) {
		return throttleAbort
	}
	return throttlePass
}

// markThrottleDrop 把「本次请求被网络限制丢弃」写进 Flow：列表文案 + 详情备注。
//
// 文案按**实际模式**区分（不看丢包率）：挂住只可能是「离线（无响应）」；
// 断开则区分「离线（断开）」与普通丢包。备注里带上规则名，多规则并存时能直接看出是哪一条。
func markThrottleDrop(f *Flow, p *ThrottleProfile, hung bool) {
	if f == nil || p == nil {
		return
	}
	loss := p.LossRate()
	modeText := "丢包"
	switch {
	case p.Mode == ThrottleOffline:
		modeText = "离线"
	case p.Mode == ThrottleOfflineDrop:
		modeText = "离线（断开）"
	case loss >= 1:
		modeText = "丢包 100%"
	case loss > 0:
		modeText = "丢包 " + strconv.FormatFloat(loss*100, 'f', -1, 64) + "%"
	}
	if hung {
		f.Error = "网络限制：" + modeText + "（无响应，客户端已放弃）"
		f.AddNote("网络限制：" + throttleRuleLabel(p) + " · " + modeText + "（无响应）")
		return
	}
	if p.Mode == ThrottleOfflineDrop {
		f.Error = "网络限制：离线（已断开连接）"
	} else {
		f.Error = "网络限制：丢包（已断开连接）"
	}
	f.AddNote("网络限制：" + throttleRuleLabel(p) + " · " + modeText + "（已断开连接）")
}

// throttleRuleLabel 取规则的可读名字，供详情备注定位「是哪一条」。
func throttleRuleLabel(p *ThrottleProfile) string {
	if p == nil {
		return ""
	}
	if n := strings.TrimSpace(p.Name); n != "" {
		return n
	}
	if id := strings.TrimSpace(p.ID); id != "" {
		return id
	}
	return "未命名规则"
}

// throttleBeforeResponse 在响应写回客户端之前调用：等「响应延迟」。
//
// 必须赶在写状态行/响应头之前 —— 一旦写出去，延迟就只能靠慢 body 表达，
// 客户端看到的会是「响应头很快、body 很慢」，与「服务端慢」不是一回事。
func (s *Server) throttleBeforeResponse(ctx context.Context, f *Flow, host string) {
	p := s.throttleFlowRule(f, host)
	if p == nil {
		return
	}
	_, resp := p.ThrottleDelays()
	if d := resp.Duration(); d > 0 {
		waitThrottleDelay(ctx, d)
	}
}

// throttleBeforeResponseDeadline 实现「最小耗时」：从 start（handler 入口 = 请求到达代理）
// 到写响应头至少 target 毫秒，不足才补齐、已超过则不再等。
//
// 与 throttleBeforeResponse 的区别：那个是「每次请求额外追加 N」，这个是「总时长下限」。
// 两者都必须在写状态行之前调用；当前模式互斥（一条规则只有一个 Mode），
// 所以调用顺序不影响结果 —— 但先追加、后补下限的写法能保证「将来若允许叠加」时语义仍是
// 「总时长 ≥ max(下限, 实际 + 追加)」。
//
// 只对「真的拿到了上游响应」的请求生效：上游失败 / 网关拦截 / 断点中止 / 丢包命中
// 都在更早的分支 return，走不到这里 —— 测快失败时不会被硬拖到 target 秒。
func (s *Server) throttleBeforeResponseDeadline(ctx context.Context, f *Flow, host string, start time.Time) {
	p := s.throttleFlowRule(f, host)
	if p == nil || p.Mode != ThrottleMinDur {
		return
	}
	target := p.MinDuration.Duration()
	if target <= 0 {
		return
	}
	if remain := target - time.Since(start); remain > 0 {
		waitThrottleDelay(ctx, remain)
	}
}

// waitThrottleDelay 等待 d，ctx 结束（客户端断开 / 服务关闭）时提前返回 false。
//
// 裸连接路径没有请求 ctx，传进来的会是 context.Background —— 那种情况下
// 客户端断开最多多等 d，随后写回失败会自然退出（不会留下长驻 goroutine）。
func waitThrottleDelay(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return true
	}
	if ctx == nil {
		ctx = context.Background()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
