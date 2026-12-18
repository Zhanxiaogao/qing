package uisrv

// 服务端权威历史落盘 FlushHistoryNow（mac-parity 工单 #12）的闸门测试。
//
// 与前端 doSave（POST /api/history/save，ids 由前端收集）的分工：
// 前端握手在 mac 上不可依赖（ExecJS 走 runtime-ready 闸门，工单 #8 考证结论），
// 退出链的第一落盘责任人改为 Go 服务端 —— 本组测试锁定该职责的外部行为：
// - 内核里全部非 pending 会话一次性落盘（不依赖前端传 ids）；
// - 没有流量时不产生批次；
// - 尽量并入前端 30s 自动保存已开的批次（一次应用运行 = 一个批次）。
//
// 会话播种走 seedTunnelFlows（proxy 唯一对外「入库并上屏」入口，与线上同源）。

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"qing/core/internal/history"
	"qing/core/internal/proxy"
)

// ensureHistDir 保证被测 Server 的历史目录可用（newTestServerWithProxy 的
// QING_CONFIG_DIR 已指向临时目录，正常路径下目录非空；此 helper 只是防御）。
func ensureHistDir(t *testing.T, srv *Server) {
	t.Helper()
	if srv.hist != nil && srv.hist.Dir() != "" {
		return
	}
	d := filepath.Join(t.TempDir(), "history")
	if srv.hist == nil {
		srv.hist = history.New(d)
	} else if err := srv.hist.MoveTo(d); err != nil {
		t.Fatalf("历史目录不可用且 MoveTo 失败: %v", err)
	}
}

// batchIDsInStore 读回当前全部批次的 id → 条数 映射（经公开 List 接口）。
func batchIDsInStore(t *testing.T, srv *Server) map[string]int {
	t.Helper()
	list, err := srv.hist.List()
	if err != nil {
		t.Fatalf("hist.List(): %v", err)
	}
	out := make(map[string]int, len(list))
	for _, b := range list {
		out[b.ID] = len(b.Flows)
	}
	return out
}

func TestFlushHistoryNowSavesAllKernelFlows(t *testing.T) {
	srv := newTestServerWithProxy(t)
	ensureHistDir(t, srv)
	ids := seedTunnelFlows(t, srv, "alpha.example.com:443", "beta.example.com:443")

	res, err := srv.FlushHistoryNow("退出链服务端落盘")
	if err != nil {
		t.Fatalf("FlushHistoryNow() 返回错误: %v", err)
	}
	if res == nil {
		t.Fatal("FlushHistoryNow() 返回 nil 结果（内核里有 2 条会话应产生批次）")
	}
	if res.Added != 2 {
		t.Errorf("res.Added = %d, want 2", res.Added)
	}

	// 一次运行 = 一个批次：落盘后恰好一个批次，包含全部会话。
	if batches := batchIDsInStore(t, srv); len(batches) != 1 {
		t.Fatalf("落盘后批次数 = %d, want 1（%v）", len(batches), batches)
	}
	list, err := srv.hist.List()
	if err != nil {
		t.Fatalf("hist.List(): %v", err)
	}
	got := map[string]bool{}
	for _, f := range list[0].Flows {
		got[f.ID] = true
	}
	for _, id := range ids {
		if !got[id] {
			t.Errorf("批次缺会话 %q（有 %v）", id, got)
		}
	}
}

func TestFlushHistoryNowNoFlowsProducesNoBatch(t *testing.T) {
	srv := newTestServerWithProxy(t)
	ensureHistDir(t, srv)

	res, err := srv.FlushHistoryNow("退出链服务端落盘")
	if err != nil {
		t.Fatalf("无流量时 FlushHistoryNow() 不应报错: %v", err)
	}
	if res != nil {
		t.Errorf("无流量时结果 = %+v, want nil（没有真实流量不产生批次，2026-09-18 口径）", res)
	}
	if n := len(batchIDsInStore(t, srv)); n != 0 {
		t.Errorf("无流量落盘后批次数 = %d, want 0", n)
	}
}

// postHistorySave 复刻前端 doSave 的 POST /api/history/save 请求（application/json
// 经 csrfGuard/lanGuard 放行路径与 flowmeta 测试同款）。
func postHistorySave(t *testing.T, srv *Server, appRunID string, startedAt int64, reason string, ids []string) *history.SaveResult {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"appRunId":  appRunID,
		"startedAt": startedAt,
		"reason":    reason,
		"ids":       ids,
	})
	if err != nil {
		t.Fatalf("构造 save 请求体: %v", err)
	}
	rec := jsonReqCT(t, srv, http.MethodPost, "/api/history/save", string(body), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/history/save = %d（body=%s）", rec.Code, rec.Body.String())
	}
	var out struct {
		Batch   *history.Batch `json:"batch"`
		Added   int            `json:"added"`
		Updated int            `json:"updated"`
		Skipped int            `json:"skipped"`
		Total   int            `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("save 响应不是 JSON：%v / %s", err, rec.Body.String())
	}
	if out.Batch == nil {
		t.Fatalf("save 响应缺 batch（body=%s）", rec.Body.String())
	}
	return &history.SaveResult{Added: out.Added, Updated: out.Updated, Skipped: out.Skipped, Total: out.Total}
}

func TestFlushHistoryNowMergesIntoFrontendBatch(t *testing.T) {
	srv := newTestServerWithProxy(t)
	ensureHistDir(t, srv)
	ids := seedTunnelFlows(t, srv, "alpha.example.com:443", "beta.example.com:443")

	// 前端 30s 自动保存先落了第一条（前端自己收集的 ids）。
	postHistorySave(t, srv, "run-frontend-x", 1700000000000, "自动保存", ids[:1])
	if batches := batchIDsInStore(t, srv); len(batches) != 1 {
		t.Fatalf("前端保存后批次数 = %d, want 1", len(batches))
	}

	// 退出链 flush 必须并入**同一个批次**（一次应用运行 = 一个批次），不另开新批。
	res, err := srv.FlushHistoryNow("退出链服务端落盘")
	if err != nil {
		t.Fatalf("FlushHistoryNow() 返回错误: %v", err)
	}
	if res == nil || res.Added != 1 {
		t.Errorf("flush 结果 = %+v, want Added=1（只补前端没存过的那条）", res)
	}
	if batches := batchIDsInStore(t, srv); len(batches) != 1 {
		t.Errorf("flush 后批次数 = %d, want 1（不得另开新批次：%v）", len(batches), batches)
	}
	list, _ := srv.hist.List()
	b := list[0]
	if b.ID != "run-frontend-x" {
		t.Errorf("批次 id = %q, want run-frontend-x（并入前端已开的批次）", b.ID)
	}
	if len(b.Flows) != 2 {
		t.Errorf("批次会话数 = %d, want 2", len(b.Flows))
	}
}

// TestFlushHistoryNowSkipsPendingFlows 锁定「进行中的会话不入档」口径（与前端
// doSave 的 !f.pending 过滤一致）：filter 是纯函数，直接表驱动。
func TestFlushHistoryNowSkipsPendingFlows(t *testing.T) {
	sums := []*proxy.Flow{
		{ID: "done-1", URL: "socks5://a:443"},
		{ID: "wip-1", URL: "socks5://b:443", Pending: true},
		{ID: "", URL: "socks5://c:443"},
		nil,
		{ID: "done-2", URL: "socks5://d:443", Pending: false},
	}
	got := flushableFlowIDs(sums)
	if strings.Join(got, ",") != "done-1,done-2" {
		t.Errorf("flushableFlowIDs() = %v, want [done-1 done-2]（pending/空 id/nil 剔除）", got)
	}
}

func TestFlushHistoryNowIdempotentOnSecondCall(t *testing.T) {
	srv := newTestServerWithProxy(t)
	ensureHistDir(t, srv)
	ids := seedTunnelFlows(t, srv, "alpha.example.com:443", "beta.example.com:443")

	if res, err := srv.FlushHistoryNow("第一次"); err != nil || res == nil || res.Added != 2 {
		t.Fatalf("第一次 flush = %+v, err=%v, want Added=2", res, err)
	}
	// 幂等：同一批会话再 flush 一次，全部命中「已存过」跳过，不重复入库。
	res2, err := srv.FlushHistoryNow("第二次")
	if err != nil {
		t.Fatalf("第二次 flush 报错: %v", err)
	}
	if res2 == nil || res2.Added != 0 || res2.Skipped != 2 {
		t.Errorf("第二次 flush = %+v, want Added=0 Skipped=2（flow.ID 去重）", res2)
	}
	if n := len(batchIDsInStore(t, srv)); n != 1 {
		t.Errorf("两次 flush 后批次数 = %d, want 1", n)
	}
	list, _ := srv.hist.List()
	if len(list[0].Flows) != 2 {
		t.Errorf("重复 flush 不应增加会话：=%d, want 2", len(list[0].Flows))
	}
	got := map[string]bool{}
	for _, f := range list[0].Flows {
		got[f.ID] = true
	}
	for _, id := range ids {
		if !got[id] {
			t.Errorf("重复 flush 后批次缺会话 %q", id)
		}
	}
}

// TestHistorySaveMetaOmitsFlowsField 锁定 POST /api/history/save 返回的批次元信息不包含
// "flows":null，防止 30s 自动保存回包覆盖前端已加载的批次明细。
func TestHistorySaveMetaOmitsFlowsField(t *testing.T) {
	srv := newTestServerWithProxy(t)
	ensureHistDir(t, srv)
	ids := seedTunnelFlows(t, srv, "gamma.example.com:443")

	body, err := json.Marshal(map[string]any{
		"appRunId":  "run-save-meta-omit",
		"startedAt": 1700000001000,
		"reason":    "自动保存",
		"ids":       ids,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := jsonReqCT(t, srv, http.MethodPost, "/api/history/save", string(body), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/history/save = %d (%s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		Batch map[string]any `json:"batch"`
		Added int            `json:"added"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("解析响应失败: %v (%s)", err, rec.Body.String())
	}
	if resp.Added != 1 || resp.Batch == nil {
		t.Fatalf("响应异常: %+v", resp)
	}
	if _, hasFlows := resp.Batch["flows"]; hasFlows {
		t.Fatalf("save 返回的批次元信息不应含 flows 字段: %s", rec.Body.String())
	}
}
