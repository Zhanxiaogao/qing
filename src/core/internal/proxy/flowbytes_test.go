package proxy

// flowbytes_test.go —— 「会话字节预算」护栏回归。
//
// 语义定板：
// - flowBytesBudget > 0 = 启用（按「估算长期驻留字节」淘汰最旧，至少保留 1 条）
// - flowBytesBudget == 0 = 关闭（默认）⇒ 行为与历史**完全一致**，只受 maxFlows 条数上限约束
// - 与 maxFlows 一致：设置时**只写值、不立即淘汰**，下一次 publish 才裁到预算内
// - 负数归零（=关闭）
//
// 覆盖：① flowMemBytes 单调性；② 默认关闭时全保留；③ 启用时按字节淘汰最旧 + flowIdx 同步；
// ④ 运行期开关切换（关→开重算总量；开→关清总量且不再淘汰）。

import (
	"fmt"
	"strings"
	"testing"
)

func mkBudgetFlow(id string, bodyBytes int) *Flow {
	return &Flow{
		ID:          id,
		Method:      "GET",
		Scheme:      "http",
		Host:        "t",
		Path:        "/" + id,
		URL:         "http://t/" + id,
		StatusCode:  200,
		ReqHeaders:  [][2]string{{"Host", "t"}},
		RespHeaders: [][2]string{{"Content-Type", "text/plain"}},
		RespBody:    strings.Repeat("x", bodyBytes),
	}
}

func TestFlowMemBytes_Monotonic(t *testing.T) {
	small := flowMemBytes(mkBudgetFlow("a", 10))
	big := flowMemBytes(mkBudgetFlow("b", 10*1024))
	if !(big > small) {
		t.Fatalf("flowMemBytes 未随正文增大：small=%d big=%d", small, big)
	}
	if got := flowMemBytes(nil); got != 0 {
		t.Fatalf("flowMemBytes(nil) = %d，want 0", got)
	}
}

func TestFlowBytesBudget_DefaultOffKeepsAll(t *testing.T) {
	s := newTestServer(512 * 1024)
	if got := s.FlowBytesBudget(); got != 0 {
		t.Fatalf("默认 FlowBytesBudget = %d，want 0（关闭）", got)
	}
	const total = 20
	for i := 0; i < total; i++ {
		s.publish(mkBudgetFlow(fmt.Sprintf("b-%02d", i), 64*1024))
	}
	s.mu.RLock()
	n, tot := len(s.flows), s.flowBytes
	s.mu.RUnlock()
	if n != total {
		t.Fatalf("关闭字节预算时应保留全部 %d 条，实际 %d 条", total, n)
	}
	if tot != 0 {
		t.Fatalf("关闭时不应维护总量，实际 flowBytes=%d", tot)
	}
}

func TestFlowBytesBudget_EvictsOldestByBytes(t *testing.T) {
	s := newTestServer(512 * 1024)
	one := flowMemBytes(mkBudgetFlow("probe", 64*1024))
	budget := one*3 + one/2 // 约 3 条
	s.SetFlowBytesBudget(budget)
	const total = 20
	for i := 0; i < total; i++ {
		s.publish(mkBudgetFlow(fmt.Sprintf("c-%02d", i), 64*1024))
	}
	s.mu.RLock()
	n, tot, idxN := len(s.flows), s.flowBytes, len(s.flowIdx)
	newest := ""
	if n > 0 {
		newest = s.flows[n-1].ID
	}
	var oldestKept = ""
	if n > 0 {
		oldestKept = s.flows[0].ID
	}
	s.mu.RUnlock()
	if tot > budget {
		t.Fatalf("淘汰后总量 %d 仍超预算 %d", tot, budget)
	}
	if newest != fmt.Sprintf("c-%02d", total-1) {
		t.Fatalf("最新一条应保留，实际最后一条 = %q", newest)
	}
	if n >= total || n == 0 {
		t.Fatalf("应发生淘汰且至少留 1 条，实际保留 %d 条", n)
	}
	if idxN != n {
		t.Fatalf("flowIdx 条数 %d != flows 条数 %d —— 索引未随淘汰同步删除", idxN, n)
	}
	if oldestKept == "c-00" {
		t.Fatalf("最旧一条 c-00 未被淘汰（保留下来的最旧 = %q）", oldestKept)
	}
}

func TestFlowBytesBudget_RuntimeToggle(t *testing.T) {
	s := newTestServer(512 * 1024)
	for i := 0; i < 5; i++ {
		s.publish(mkBudgetFlow(fmt.Sprintf("d-%02d", i), 32*1024))
	}
	one := flowMemBytes(mkBudgetFlow("probe", 32*1024))
	// 关 → 开：只写值 + 重算总量（与 maxFlows 一致：不立即淘汰）
	s.SetFlowBytesBudget(one * 2)
	s.mu.RLock()
	n1, t1 := len(s.flows), s.flowBytes
	s.mu.RUnlock()
	if n1 != 5 {
		t.Fatalf("SetFlowBytesBudget 不应立即淘汰：期望仍 5 条，实际 %d", n1)
	}
	if t1 < one*4 {
		t.Fatalf("启用时应重算总量：期望 ≈5 条，实际 flowBytes=%d（one=%d）", t1, one)
	}
	// 下一次 publish 才裁到预算内
	s.publish(mkBudgetFlow("d-99", 32*1024))
	s.mu.RLock()
	n2, t2 := len(s.flows), s.flowBytes
	s.mu.RUnlock()
	if t2 > one*2 || n2 >= 6 {
		t.Fatalf("启用后应在 publish 时裁到预算内：n=%d tot=%d (budget=%d)", n2, t2, one*2)
	}
	// 开 → 关：总量归零且不再淘汰
	s.SetFlowBytesBudget(0)
	s.mu.RLock()
	z := s.flowBytes
	s.mu.RUnlock()
	if z != 0 {
		t.Fatalf("关闭后 flowBytes 应归零，实际 %d", z)
	}
	before := n2
	for i := 0; i < 10; i++ {
		s.publish(mkBudgetFlow(fmt.Sprintf("e-%02d", i), 64*1024))
	}
	s.mu.RLock()
	n3 := len(s.flows)
	s.mu.RUnlock()
	if n3 != before+10 {
		t.Fatalf("关闭后不应再按字节淘汰：期望 %d 条，实际 %d", before+10, n3)
	}
}
