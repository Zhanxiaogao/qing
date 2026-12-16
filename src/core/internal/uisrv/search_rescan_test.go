package uisrv

// 增量补搜的**端到端**验证。
//
// 背景：
// 前端的服务端搜索把命中结果存成**快照**（state.srvFind.ids）。
// 新流量的 id 永远不在快照里 ⇒ 永不上屏（用户报「筛选状态下流量列表
// 不会自动刷新，要切换搜索条件才刷新」）。
// 修复：内核搜索支持 ids=（只判指定 id），前端拿新流量增量补判。
//
// 本测试验证**内核侧的真实行为**（不是 mock）：
// 往内核库里放一条会话 ⇒ 用 ids= 精确查它 ⇒ 应当命中；
// 同一个 id 不在 ids= 里 ⇒ 查不到（证明收窄真的生效，不是"全量都返回"）。
//
// 为什么放 uisrv 包（而不是只放 proxy 包）：
// 前端补搜打的是 /api/flows/search?id=... ⇒ 协议层必须能透传 ids。
// 只测 proxy 层会漏掉「HTTP 参数没接上」这一类问题。

import (
	"net/http"
	"testing"
)

func TestFlowSearchHandler_IDsFindsSeededFlow(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	// 造一条带 body 的真实会话（走重放链路 ⇒ 真的进了内核库）
	f := seedBodyFlow(t, srv, "RESCAN_REQ_MARK", "RESCAN_RESP_MARK")
	if f == nil || f.ID == "" {
		t.Fatal("没造出会话")
	}

	// ① ids= 精确命中（前端补搜的形态）
	got := getSearch(t, srv, "q=rescan_resp_mark&fields=respBody&ids="+f.ID)
	if !containsID(got.IDs, f.ID) {
		t.Fatalf("ids=%s 应命中该会话，实际 %v", f.ID, got.IDs)
	}
	if got.Scanned != 1 {
		t.Errorf("Scanned = %d，期望 1（只扫这一个 id）", got.Scanned)
	}

	// ② 收窄真的生效：换成别的 id 就查不到（不是"全量都返回"）
	other := getSearch(t, srv, "q=rescan_resp_mark&fields=respBody&ids=SOME_OTHER_ID")
	if containsID(other.IDs, f.ID) {
		t.Errorf("ids=SOME_OTHER_ID 不应返回 %s，实际 %v", f.ID, other.IDs)
	}
	if len(other.IDs) != 0 {
		t.Errorf("ids=SOME_OTHER_ID 应为空，实际 %v", other.IDs)
	}
}

// 多条会话时，ids= 能挑出其中一条（增量补搜常一次要判多个新流量）。
func TestFlowSearchHandler_IDsPicksSubset(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	f1 := seedBodyFlow(t, srv, "SUB_REQ_A", "SUB_RESP_MARK_A")
	f2 := seedBodyFlow(t, srv, "SUB_REQ_B", "SUB_RESP_MARK_B")
	if f1 == nil || f2 == nil {
		t.Fatal("没造出会话")
	}

	// 只判 f1
	got := getSearch(t, srv, "q=sub_resp_mark&fields=respBody&ids="+f1.ID)
	if len(got.IDs) != 1 || got.IDs[0] != f1.ID {
		t.Fatalf("ids=%s 应只命中它，实际 %v", f1.ID, got.IDs)
	}

	// 两个都判 ⇒ 两个都命中
	got2 := getSearch(t, srv, "q=sub_resp_mark&fields=respBody&ids="+f1.ID+","+f2.ID)
	if len(got2.IDs) != 2 {
		t.Fatalf("两个 id 都应命中，实际 %v", got2.IDs)
	}

	// 不带 ids ⇒ 全量（老路径不变）
	got3 := getSearch(t, srv, "q=sub_resp_mark&fields=respBody")
	if len(got3.IDs) != 2 {
		t.Fatalf("全量应命中 2 条，实际 %v", got3.IDs)
	}
}

// rows=1 时按 ids= 命中也应回摘要（「只看命中」模式要靠它）。
func TestFlowSearchHandler_IDsWithRows(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	f := seedBodyFlow(t, srv, "ROW_REQ_MARK", "ROW_RESP_MARK")
	if f == nil {
		t.Fatal("没造出会话")
	}

	rec := jsonReqCT(t, srv, http.MethodGet,
		"/api/flows/search?q=row_resp_mark&fields=respBody&rows=1&ids="+f.ID, "", "")
	if rec.Code != 200 {
		t.Fatalf("= %d，body=%s", rec.Code, rec.Body.String())
	}
	got := getSearch(t, srv, "q=row_resp_mark&fields=respBody&rows=1&ids="+f.ID)
	if len(got.Rows) != 1 {
		t.Fatalf("rows=1 且 ids 收窄时，应回 1 条摘要，实际 %d", len(got.Rows))
	}
	if got.Rows[0].ID != f.ID {
		t.Errorf("回的摘要 id = %s，期望 %s", got.Rows[0].ID, f.ID)
	}
}
