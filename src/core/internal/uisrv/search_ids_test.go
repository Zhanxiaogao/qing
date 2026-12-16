package uisrv

// /api/flows/search 的 ids= 参数（增量补搜）协议级测试 。
//
// 背景：前端的服务端搜索把命中结果存成**快照**（state.srvFind.ids），
// 新流量的 id 永远不在快照里 ⇒ 永不上屏（用户报「筛选状态下流量列表
// 不会自动刷新，要切换搜索条件才刷新」）。
// 修复：搜索端点支持 ids=（只判指定 id），前端拿新流量增量补判。
//
// 覆盖点：
// ① ids= 只判指定 id（其余即使命中也不返回）
// ② 不带 ids= ⇒ 老路径不变（全量命中）
// ③ ids= 里含未知 id ⇒ 忽略，不报错

import (
	"testing"
)

func TestFlowSearchHandler_IDsRestrict(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "api.example.com:443", "cdn.example.com:443")

	// 全量（老路径）：fields=host q=api 命中第一条
	all := getSearch(t, srv, "q=api&fields=host")
	if !containsID(all.IDs, ids[0]) {
		t.Fatalf("q=api fields=host 应命中 %q，实际 %v", ids[0], all.IDs)
	}

	// ids= 限定到第二条（它不匹配 api）⇒ 应为空
	only2 := getSearch(t, srv, "q=api&fields=host&ids="+ids[1])
	if len(only2.IDs) != 0 {
		t.Fatalf("ids=%s（不匹配）应返回空，实际 %v", ids[1], only2.IDs)
	}

	// ids= 限定到第一条 ⇒ 命中
	only1 := getSearch(t, srv, "q=api&fields=host&ids="+ids[0])
	if len(only1.IDs) != 1 || only1.IDs[0] != ids[0] {
		t.Fatalf("ids=%s 应只命中它自己，实际 %v", ids[0], only1.IDs)
	}
}

// ids= 里含未知 id ⇒ 忽略，不报错；有效 id 仍正常命中。
func TestFlowSearchHandler_IDsUnknownIgnored(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "api.example.com:443", "cdn.example.com:443")

	got := getSearch(t, srv, "q=api&fields=host&ids=NOPE_XYZ,"+ids[0])
	if len(got.IDs) != 1 || got.IDs[0] != ids[0] {
		t.Fatalf("含未知 id 时应只命中 %q，实际 %v", ids[0], got.IDs)
	}

	// 全是未知 id ⇒ 空结果，不报错
	none := getSearch(t, srv, "q=api&fields=host&ids=NOPE1,NOPE2")
	if len(none.IDs) != 0 {
		t.Fatalf("全是未知 id 时应为空，实际 %v", none.IDs)
	}
}

// 多个 id 一起传（逗号分隔）⇒ 只在这些 id 里判。
func TestFlowSearchHandler_IDsMultiple(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	ids := seedTunnelFlows(t, srv, "api.example.com:443", "cdn.example.com:443")

	got := getSearch(t, srv, "q=CONNECT&fields=method&op=eq&ids="+ids[0]+","+ids[1])
	if len(got.IDs) != 2 {
		t.Fatalf("两个 id 都应命中，实际 %v", got.IDs)
	}
	// 只给一个 ⇒ 命中 1 条
	got2 := getSearch(t, srv, "q=CONNECT&fields=method&op=eq&ids="+ids[0])
	if len(got2.IDs) != 1 {
		t.Fatalf("只给一个 id 应命中 1 条，实际 %v", got2.IDs)
	}
}
