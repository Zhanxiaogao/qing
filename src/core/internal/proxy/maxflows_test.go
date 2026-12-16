package proxy

// maxFlows（会话保留上限）回归测试。
//
// 语义定板：
// - maxFlows > 0 = 上限（超限按块丢最旧）
// - maxFlows == 0 = 不限制（永不淘汰）
// - 负数一律归一为 0（=不限制）
// - 构造默认 = defaultMaxFlows（50000）
//
// 覆盖三件事：
// ① 有上限时超限丢最旧，且 flowIdx 索引随淘汰同步删除；
// ② 0（不限）时插入远超旧上限（5000）的条数仍全部保留；
// ③ SetMaxFlows 运行期即时生效（含负数归一、以及从「不限」收紧到有限）。

import (
	"fmt"
	"testing"
)

// mkFlowID 造一条只带 ID 的会话：publish 的淘汰逻辑只认 ID 与切片长度，
// Summary/trimBodies/stickyRemember 对最小 Flow 都安全。
func mkFlowID(id string) *Flow { return &Flow{ID: id} }

func TestMaxFlows_EvictsOldestWhenLimited(t *testing.T) {
	s := newTestServer(512 * 1024)
	const max = 10
	s.SetMaxFlows(max)

	const total = 30
	for i := 0; i < total; i++ {
		s.publish(mkFlowID(fmt.Sprintf("f-%02d", i)))
	}

	s.mu.RLock()
	n := len(s.flows)
	idxN := len(s.flowIdx)
	_, newestIn := s.flowIdx[fmt.Sprintf("f-%02d", total-1)]
	_, oldestIn := s.flowIdx["f-00"]
	// 索引与切片必须一一对应：flows 里每个 ID 在 flowIdx 里指向同一个指针。
	consistent := true
	for _, f := range s.flows {
		if s.flowIdx[f.ID] != f {
			consistent = false
			break
		}
	}
	s.mu.RUnlock()

	if n > max || n == 0 {
		t.Fatalf("上限 %d 下保留 %d 条，want (0,%d]", max, n, max)
	}
	if !newestIn {
		t.Error("最新一条应保留，却被淘汰了")
	}
	if oldestIn {
		t.Error("最旧一条应被淘汰，却仍在 flowIdx 里")
	}
	if idxN != n {
		t.Errorf("flowIdx 条数 %d != flows 条数 %d —— 索引未随淘汰同步删除", idxN, n)
	}
	if !consistent {
		t.Error("flows 中存在 flowIdx 未登记（或指向别的 Flow）的会话")
	}
}

func TestMaxFlows_ZeroMeansUnlimited(t *testing.T) {
	s := newTestServer(512 * 1024)
	s.SetMaxFlows(0) // 显式不限

	const total = 15000 // 3 × 旧上限 5000
	for i := 0; i < total; i++ {
		s.publish(mkFlowID(fmt.Sprintf("u-%d", i)))
	}

	s.mu.RLock()
	n := len(s.flows)
	_, firstIn := s.flowIdx["u-0"]
	s.mu.RUnlock()

	if n != total {
		t.Fatalf("maxFlows=0（不限）时应保留 %d 条，实际 %d 条 —— 仍在淘汰", total, n)
	}
	if !firstIn {
		t.Error("maxFlows=0 时最旧一条被淘汰了，说明未按「不限」处理")
	}
}

func TestMaxFlows_RuntimeChangeAndNegative(t *testing.T) {
	s := newTestServer(512 * 1024)

	// ① 构造默认值 = defaultMaxFlows（50000）
	if got := s.MaxFlows(); got != defaultMaxFlows {
		t.Fatalf("构造默认 maxFlows = %d，want %d", got, defaultMaxFlows)
	}

	// ② 负数归一为 0（=不限）
	s.SetMaxFlows(-7)
	if got := s.MaxFlows(); got != 0 {
		t.Fatalf("SetMaxFlows(-7) 后 = %d，want 0（负数归一为不限）", got)
	}

	// ③ 不限：插 100 条不淘汰
	for i := 0; i < 100; i++ {
		s.publish(mkFlowID(fmt.Sprintf("r-%d", i)))
	}
	s.mu.RLock()
	nBefore := len(s.flows)
	s.mu.RUnlock()
	if nBefore != 100 {
		t.Fatalf("不限时插 100 条应保留 100，实际 %d", nBefore)
	}

	// ④ 运行期收紧到 10：再插一条即触发淘汰，切片立刻降到上限内
	s.SetMaxFlows(10)
	s.publish(mkFlowID("r-after"))
	s.mu.RLock()
	nAfter := len(s.flows)
	s.mu.RUnlock()
	if nAfter > 10 || nAfter == 0 {
		t.Fatalf("运行期收紧到 10 后保留 %d 条，want (0,10] —— SetMaxFlows 未即时生效", nAfter)
	}
}
