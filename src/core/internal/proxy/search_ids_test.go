package proxy

// 搜索的「按 id 收窄」单测。
//
// 背景：
// 前端的服务端搜索把命中结果存成**快照**（state.srvFind.ids），
// 新流量的 id 永远不在快照里 ⇒ 永不上屏（用户报「筛选状态下流量列表
// 不会自动刷新，要切换搜索条件才刷新」）。
// 修复：内核搜索支持 IDs 限定（只判指定 id），前端拿新流量增量补判。
//
// 覆盖点：
// ① IDs 非空 ⇒ 只返回这些 id 里的命中（其余即使命中也不返回）
// ② IDs 非空 ⇒ Scanned 只计目标 id（不被全库扫描量污染）
// ③ IDs 为 nil/空 ⇒ **老路径逐字不变**（全量扫描，命中集合同改动前一致）
// ④ IDs 里有不存在的 id ⇒ 忽略，不报错
// ⑤ Negate（不包含）语义在收窄下依然正确

import (
	"strings"
	"testing"
)

// 造 3 条会话，body/host 各不相同，便于按条件命中。
func seedSearchIDs(t *testing.T) (*Server, []string) {
	t.Helper()
	s := New("127.0.0.1:0", nil)
	ids := []string{"F-hit", "F-hit2", "F-miss"}
	pubSearchFlow(s, &Flow{ID: ids[0], Method: "GET", Host: "a.example", URL: "http://a.example/x", RespBody: "needle"})
	pubSearchFlow(s, &Flow{ID: ids[1], Method: "GET", Host: "b.example", URL: "http://b.example/y", RespBody: "needle too"})
	pubSearchFlow(s, &Flow{ID: ids[2], Method: "GET", Host: "c.example", URL: "http://c.example/z", RespBody: "nothing"})
	return s, ids
}

// ① 只返回目标 id 里的命中
func TestSearchFlows_IDsRestrict(t *testing.T) {
	s, ids := seedSearchIDs(t)
	got := searchIDs(s, SearchQuery{Q: "needle", Fields: []string{"respBody"}, IDs: []string{ids[0]}})
	if len(got) != 1 || got[0] != ids[0] {
		t.Fatalf("IDs 收窄结果 = %v，期望 [%s]", got, ids[0])
	}
	// 换个目标 id，结果应随之变化
	got2 := searchIDs(s, SearchQuery{Q: "needle", Fields: []string{"respBody"}, IDs: []string{ids[1]}})
	if len(got2) != 1 || got2[0] != ids[1] {
		t.Fatalf("IDs 收窄（第二个）结果 = %v，期望 [%s]", got2, ids[1])
	}
}

// ② Scanned 只计目标 id（不被全库扫描量污染）
func TestSearchFlows_IDsScannedOnlyTarget(t *testing.T) {
	s, ids := seedSearchIDs(t)
	res := s.SearchFlows(SearchQuery{Q: "needle", Fields: []string{"respBody"}, IDs: []string{ids[0]}})
	if res.Scanned != 1 {
		t.Errorf("Scanned = %d，期望 1（只计目标 id）", res.Scanned)
	}
}

// ③ 老路径（IDs 为空）行为不变
func TestSearchFlows_IDsEmptyMeansAll(t *testing.T) {
	s, ids := seedSearchIDs(t)
	all := searchIDs(s, SearchQuery{Q: "needle", Fields: []string{"respBody"}})
	if len(all) != 2 {
		t.Fatalf("全量命中 = %v，期望 2 条", all)
	}
	if !hasID(all, ids[0]) || !hasID(all, ids[1]) {
		t.Fatalf("全量命中应含 %s 与 %s，实际 %v", ids[0], ids[1], all)
	}
	// 显式空切片（不是 nil）也必须等价于全量
	empty := searchIDs(s, SearchQuery{Q: "needle", Fields: []string{"respBody"}, IDs: []string{}})
	if len(empty) != len(all) {
		t.Errorf("IDs=[] 结果 %d 条，IDs=nil 结果 %d 条，必须一致", len(empty), len(all))
	}
}

// ④ 不存在的 id 被忽略，不报错
func TestSearchFlows_IDsUnknownIgnored(t *testing.T) {
	s, ids := seedSearchIDs(t)
	got := searchIDs(s, SearchQuery{Q: "needle", Fields: []string{"respBody"}, IDs: []string{"NOPE", ids[0]}})
	if len(got) != 1 || got[0] != ids[0] {
		t.Fatalf("含未知 id 时结果 = %v，期望 [%s]", got, ids[0])
	}
	// 全是未知 id ⇒ 空结果，不报错
	none := searchIDs(s, SearchQuery{Q: "needle", Fields: []string{"respBody"}, IDs: []string{"NOPE1", "NOPE2"}})
	if len(none) != 0 {
		t.Fatalf("全是未知 id 时应为空，实际 %v", none)
	}
}

// ⑤ Negate（不包含）在收窄下依然正确：
//
// 限定 ids[2]（不含 needle）⇒ negate 命中；限定 ids[0]（含 needle）⇒ negate 不命中。
func TestSearchFlows_IDsWithNegate(t *testing.T) {
	s, ids := seedSearchIDs(t)
	got := searchIDs(s, SearchQuery{Q: "needle", Fields: []string{"respBody"}, Negate: true, IDs: []string{ids[2]}})
	if len(got) != 1 || got[0] != ids[2] {
		t.Fatalf("negate+收窄 = %v，期望 [%s]", got, ids[2])
	}
	got2 := searchIDs(s, SearchQuery{Q: "needle", Fields: []string{"respBody"}, Negate: true, IDs: []string{ids[0]}})
	if len(got2) != 0 {
		t.Fatalf("negate+收窄（含 needle 的 id）应为空，实际 %v", got2)
	}
}

// ⑥ perf #4：增量补搜时，**非候选**会话不得做重活。
//
// 性能基准结论：单独检索小 id 耗时约 2ms，若混入无关的
// 32MiB 正文后 152–163ms（连未知 id 查询也慢）。根因是 idSet 判定落在正文落盘匹配
// 之后 ⇒ 无关大正文被「建小写缓存 + 读落盘全文」白做一遍。
//
// 这里不用计时（不稳定），改用两个确定性可观测指标钉住「没做重活」：
//
// · searchCache 不含非候选 id ⇒ 没对它 ToLower / 写缓存；
// · FileScanned 不因非候选文件命中而增加 ⇒ 没读它的落盘全文。
//
// 同时钉住目标命中、未知 id 的结果语义。
func TestSearchFlows_IDsSkipNonCandidateHeavyWork(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	s.SetBodySpool(t.TempDir(), true, 0, 0)

	// 目标会话：小正文，直接命中 needle。
	pubSearchFlow(s, &Flow{ID: "perf-target", Method: "GET", Host: "a.example", URL: "http://a.example/x", RespBody: "needle"})

	// 非候选会话：正文落盘，内存只留前 64KB，needle 只在文件末尾。
	const mem = 64 * 1024
	large := strings.Repeat("x", 128*1024) + "needle"
	w := s.spool.open("perf-other")
	if w == nil {
		t.Fatal("spool 未启用，无法构造落盘正文")
	}
	if _, err := w.Write([]byte(large)); err != nil {
		t.Fatal(err)
	}
	name, size, _, ok := w.Close()
	if !ok {
		t.Fatal("落盘登记失败")
	}
	pubSearchFlow(s, &Flow{
		ID: "perf-other", Method: "GET", Host: "b.example", URL: "http://b.example/y",
		RespBody:     strings.Repeat("x", mem),
		RespBodySize: int(size),
		RespBodyKept: mem,
		RespBodyFile: name,
	})

	res := s.SearchFlows(SearchQuery{Q: "needle", Fields: []string{"respBody"}, IDs: []string{"perf-target"}})
	// 目标命中 + Scanned 只计目标（既有语义保留）。
	if len(res.IDs) != 1 || res.IDs[0] != "perf-target" {
		t.Fatalf("目标命中 = %v，期望 [perf-target]", res.IDs)
	}
	if res.Scanned != 1 {
		t.Errorf("Scanned = %d，期望 1（只计目标）", res.Scanned)
	}
	// 非候选的落盘文件不该被读（否则 FileScanned 会因末尾 needle 命中而增加）。
	if res.FileScanned != 0 {
		t.Errorf("FileScanned = %d，期望 0：非候选 perf-other 的落盘全文被读了", res.FileScanned)
	}
	// 非候选不该进 searchCache；目标应进（证明 useCache 分支确实在跑，断言非空转）。
	if _, ok := s.searchCache["perf-other"]; ok {
		t.Error("非候选 perf-other 被写进 searchCache：仍对非候选建了缓存")
	}
	if _, ok := s.searchCache["perf-target"]; !ok {
		t.Error("目标 perf-target 应被缓存（useCache 分支未生效，本用例会假绿）")
	}
}

// ⑦ perf #4：未知 id 查询不得因「扫到已知会话」做重活。
func TestSearchFlows_IDsUnknownNoHeavyWork(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	pubSearchFlow(s, &Flow{ID: "perf-known", Method: "GET", Host: "a.example", URL: "http://a.example/x", RespBody: "needle"})

	res := s.SearchFlows(SearchQuery{Q: "needle", Fields: []string{"respBody"}, IDs: []string{"NOPE"}})
	if len(res.IDs) != 0 || res.Scanned != 0 {
		t.Fatalf("未知 id 结果 = %v / Scanned=%d，期望空 / 0", res.IDs, res.Scanned)
	}
	if _, ok := s.searchCache["perf-known"]; ok {
		t.Error("未知 id 查询时 perf-known（非候选）被写进 searchCache")
	}
}
