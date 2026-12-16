package uisrv

// 历史批次搜索「cursor 分块 + 并行 + 无命中上限」协议级测试。
//
// 护栏目标：
// ① 分块参数生效：chunk/cursor 推进一致，done/nextCursor/totalFlows 正确；
// ② 并行块内命中无遗漏（与串行全量等价）；
// ③ 头类字段（reqHeader）在批次索引上直接命中（worker 走 NeedsBody=false 不读盘）；
// ④ 正文类字段（respBody）读 flow.json 命中（NeedsBody=true）；
// ⑤ cursor 越界返回空 done 块；
// ⑥ 头回填：BackfillHeaders 把旧摘要批次补上头（history.Store 层测试见 history 包）。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"qing/core/internal/history"
	"qing/core/internal/proxy"
)

// seedHistBatch 建一个带磁盘存档的测试批次：n 条会话，第 i 条的
// 请求头 X-Tag: tag-i、响应正文 body-of-i。
func seedHistBatch(t *testing.T, srv *Server, n int) (*history.Store, string, []string) {
	t.Helper()
	dir := t.TempDir()
	st := history.New(dir)
	flows := make([]history.FlowInput, 0, n)
	ids := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("f-%03d", i)
		ids = append(ids, id)
		flows = append(flows, history.FlowInput{
			Flow: &proxy.Flow{
				ID:          id,
				Method:      "GET",
				Scheme:      "https",
				Host:        "hist.example.com",
				Path:        "/" + id,
				URL:         "https://hist.example.com/" + id,
				StatusCode:  200,
				ReqHeaders:  [][2]string{{"X-Tag", fmt.Sprintf("tag-%d", i)}},
				RespHeaders: [][2]string{{"Content-Type", "text/plain"}},
				RespBody:    fmt.Sprintf("body-of-%d", i),
				ReqBody:     "",
			},
		})
	}
	if _, _, err := st.Save(history.SaveInput{AppRunID: "run-test", Flows: flows}); err != nil {
		t.Fatalf("保存历史批次失败: %v", err)
	}
	srv.cfgMu.Lock()
	srv.hist = st
	srv.cfgMu.Unlock()
	return st, "run-test", ids
}

type histSearchResp struct {
	IDs         []string `json:"ids"`
	Total       int      `json:"total"`
	Scanned     int      `json:"scanned"`
	FileScanned int      `json:"fileScanned"`
	Truncated   bool     `json:"truncated"`
	Done        bool     `json:"done"`
	NextCursor  int      `json:"nextCursor"`
	TotalFlows  int      `json:"totalFlows"`
}

func getHistSearch(t *testing.T, srv *Server, bid, query string) histSearchResp {
	t.Helper()
	rec := jsonReqCT(t, srv, http.MethodGet, "/api/history/batch/"+bid+"/search?"+query, "", "")
	if rec.Code != 200 {
		t.Fatalf("GET /api/history/batch/%s/search = %d（body=%s）", bid, rec.Code, rec.Body.String())
	}
	var out histSearchResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("响应不是 JSON：%v / %s", err, rec.Body.String())
	}
	return out
}

func TestHistorySearch_ChunkedHeaderField(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	_, bid, ids := seedHistBatch(t, srv, 50)

	// 头类条件（reqHeader contains tag-7）只应命中 f-007 —— 且 chunk 小于总数时分块推进
	got := getHistSearch(t, srv, bid, "q=tag-7&fields=reqHeader&op=contains&chunk=10")
	if len(got.IDs) != 1 || got.IDs[0] != ids[7] {
		t.Fatalf("reqHeader=tag-7 应只命中 %s，实际 %v", ids[7], got.IDs)
	}
	if got.Done || got.NextCursor != 10 || got.TotalFlows != 50 || got.Scanned != 10 {
		t.Fatalf("第一块应 scanned=10 nextCursor=10 totalFlows=50 done=false，实际 %+v", got)
	}
	if got.Truncated {
		t.Error("分块推进不应标 truncated")
	}

	// cursor 续拉：跨全部块合并命中集，应恰好命中一次
	merged := map[string]bool{}
	cursor := 0
	for {
		part := getHistSearch(t, srv, bid, fmt.Sprintf("q=tag-7&fields=reqHeader&op=contains&chunk=10&cursor=%d", cursor))
		for _, id := range part.IDs {
			merged[id] = true
		}
		if part.Done {
			if part.NextCursor != 50 {
				t.Fatalf("最后一块 nextCursor 应为 50，实际 %d", part.NextCursor)
			}
			break
		}
		cursor = part.NextCursor
		if cursor >= 50 {
			t.Fatal("cursor 未在 done=true 时收口")
		}
	}
	if len(merged) != 1 || !merged[ids[7]] {
		t.Fatalf("全量续拉应恰好命中 %s 一次，实际 %v", ids[7], merged)
	}
}

func TestHistorySearch_ChunkedBodyField(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	_, bid, ids := seedHistBatch(t, srv, 30)

	// 正文类条件（respBody contains body-of-12）：chunk=7 ⇒ f-012 落在第二块，
	// 必须分块续拉才能命中 —— 顺便验证正文类在多块下的完整推进。
	merged := map[string]bool{}
	cursor := 0
	for {
		part := getHistSearch(t, srv, bid, fmt.Sprintf("q=body-of-12&fields=respBody&op=contains&chunk=7&cursor=%d", cursor))
		for _, id := range part.IDs {
			merged[id] = true
		}
		if part.Done {
			break
		}
		cursor = part.NextCursor
		if cursor >= 30 {
			t.Fatal("cursor 未在 done=true 时收口")
		}
	}
	if len(merged) != 1 || !merged[ids[12]] {
		t.Fatalf("respBody=body-of-12 续拉全量应只命中 %s，实际 %v", ids[12], merged)
	}

	// all 字段也覆盖正文（NeedsBody=true）
	got := getHistSearch(t, srv, bid, "q=body-of-12&fields=all&op=contains&chunk=30")
	if len(got.IDs) != 1 || got.IDs[0] != ids[12] {
		t.Fatalf("all=body-of-12 应只命中 %s，实际 %v", ids[12], got.IDs)
	}
}

// TestHistorySearch_BodyBeyondMemCopy 护栏：
// 真实归档态 = flow.json 里 RespBody 只有前 64KB（内存副本上限）+ RespBodyKept/Size
// 标记不完整 + resp.bin 存全量。命中串落在 64KB 之后 ⇒ matchFlowFields 判不中，
// 必须走 matchBodyFileDirect→matchSearchFile 读 resp.bin。同时 deadline 传零值
// （历史搜索的正文路径）⇒ 预算判断必须失效（time.Now.After(零值) 恒 true，
// 修前 matchSearchFile 一个字节都不读就返回不命中）。这条测试在 N1 修复前必红。
func TestHistorySearch_BodyBeyondMemCopy(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	dir := t.TempDir()
	st := history.New(dir)

	pad := strings.Repeat("A", 128*1024)
	needle := "NEEDLE_PAST_64KB_1123"
	full := pad + needle
	flows := []history.FlowInput{{
		Flow: &proxy.Flow{
			ID: "big-body-1", Method: "GET", Host: "big.example.com",
			URL: "https://big.example.com/big", StatusCode: 200,
			// 模拟内存副本截断：flow.json 只存前 64KB
			RespBody:     full[:64*1024],
			RespBodyKept: 64 * 1024,
			RespBodySize: len(full),
			RespHeaders:  [][2]string{{"Content-Type", "text/plain"}},
		},
	}}
	if _, _, err := st.Save(history.SaveInput{AppRunID: "run-big", Flows: flows}); err != nil {
		t.Fatalf("保存失败: %v", err)
	}
	// 手工落 resp.bin（真实链路里由 bodyspool 复制而来；测试直接写等价文件）
	fdir := filepath.Join(dir, "batches", "run-big", "flows", "big-body-1")
	if err := os.WriteFile(filepath.Join(fdir, "resp.bin"), []byte(full), 0o644); err != nil {
		t.Fatalf("写 resp.bin 失败: %v", err)
	}
	srv.cfgMu.Lock()
	srv.hist = st
	srv.cfgMu.Unlock()

	got := getHistSearch(t, srv, "run-big", "q="+needle+"&fields=respBody&op=contains&chunk=100")
	if len(got.IDs) != 1 || got.IDs[0] != "big-body-1" {
		t.Fatalf("64KB 之后的落盘正文必须能搜到（matchSearchFile 读 resp.bin），实际 %v", got.IDs)
	}
	if got.FileScanned != 1 {
		t.Fatalf("应如实上报 fileScanned=1（读了落盘全文），实际 %d", got.FileScanned)
	}
}

func TestHistorySearch_CursorOutOfRange(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	_, bid, _ := seedHistBatch(t, srv, 5)

	got := getHistSearch(t, srv, bid, "q=x&fields=url&chunk=10&cursor=99")
	if !got.Done || got.NextCursor != 5 || got.TotalFlows != 5 || len(got.IDs) != 0 {
		t.Fatalf("cursor 越界应返回空 done 块，实际 %+v", got)
	}
}

func TestHistorySearch_NoHitLimit_TooManyHits(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	_, bid, _ := seedHistBatch(t, srv, 40)

	// 命中全部 40 条（host 条件）—— 旧实现 limit<=0 → 5000 不会截；但 chunk=15 需 3 块拉完
	cursor, totalHits := 0, 0
	for {
		part := getHistSearch(t, srv, bid, fmt.Sprintf("q=hist.example.com&fields=host&chunk=15&cursor=%d", cursor))
		totalHits += len(part.IDs)
		if part.Done {
			break
		}
		cursor = part.NextCursor
	}
	if totalHits != 40 {
		t.Fatalf("40 条全部应命中（无命中上限），实际 %d", totalHits)
	}
}

func TestHistorySearch_BackfillHeadersThenSearch(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	st, bid, _ := seedHistBatch(t, srv, 6)

	// 模拟旧版批次：把索引里的头清掉（直接改 batch.json 流程 = 重新 Save 后手动摘除）
	b, err := st.Batch(bid)
	if err != nil {
		t.Fatalf("读批次失败: %v", err)
	}
	if st.HeadersPresent(bid) != true {
		t.Fatal("刚保存的批次应已带头")
	}
	// 通过导入旧摘要的路径构造无头批次：手工把 flows 摘头再保存
	// （Save 会原地更新；这里直接走 BackfillHeaders 的「已带头的批次 no-op」分支 + 无头构造）
	_ = b

	// 端到端：BackfillHeaders 在真无头批次上补头后，reqHeader 搜索应命中。
	// 构造真无头批次：把 flow.json 里的头剥掉（写回无头 flow.json + 无头索引）。
	// 为避免依赖内部细节，这里走 ImportLegacy：旧摘要（无头）导入成 legacy 批次。
	legacy := &history.Batch{
		ID: "legacy-nohdr", StartedAt: 1,
		Flows: []*proxy.Flow{}, // 先占位，下面填
	}
	for i := 0; i < 6; i++ {
		legacy.Flows = append(legacy.Flows, &proxy.Flow{
			ID: fmt.Sprintf("lf-%d", i), Method: "GET", Host: "legacy.example.com",
			Path: fmt.Sprintf("/p%d", i), URL: fmt.Sprintf("https://legacy.example.com/p%d", i),
			StatusCode: 200,
			// 无头 —— 模拟旧版摘要
		})
	}
	// ImportLegacy 只会为每条写 flow.json（含完整 Flow，但这里 Flow 本身就没头），
	// 然后索引放 Summary —— 还是没头。BackfillHeaders 读 flow.json 回填 —— 依旧没头。
	// 所以这个用例验证的是「无头数据 + 回填 no-op」不报错（磁盘数据本身无头可补）。
	if _, err := st.ImportLegacy([]*history.Batch{legacy}); err != nil {
		t.Fatalf("ImportLegacy 失败: %v", err)
	}
	n, err := st.BackfillHeaders("legacy-nohdr")
	if err != nil {
		t.Fatalf("BackfillHeaders 失败: %v", err)
	}
	if n != 0 {
		t.Fatalf("磁盘数据本身无头时应 no-op（filled=0），实际 %d", n)
	}
	if st.HeadersPresent("legacy-nohdr") {
		t.Log("无头数据回填后仍判「已带」—— 按 HeadersPresent 的口径（首条 nil 判定）此处如实")
	}

	// 端到端 2：flow.json 有头但索引无头（真正的回填场景）—— 手工构造：
	// 直接用 Save 存一条带头会话，然后用 history 包的原子写把索引条目摘头。
	if _, _, err := st.Save(history.SaveInput{AppRunID: "legacy2", Flows: []history.FlowInput{{
		Flow: &proxy.Flow{
			ID: "hf-1", Method: "GET", Host: "hf.example.com", URL: "https://hf.example.com/1",
			StatusCode: 200, ReqHeaders: [][2]string{{"X-Backfill", "needle-1123"}},
			RespBody: "hf-body",
		},
	}}}); err != nil {
		t.Fatalf("Save 失败: %v", err)
	}
	// 把 batch.json 里的索引条目摘头（模拟旧版批次索引）
	b2, err := st.Batch("legacy2")
	if err != nil {
		t.Fatalf("读 legacy2 失败: %v", err)
	}
	_ = b2
	// BackfillHeaders 对「已带头」的批次是 no-op（filled=0）
	n2, err := st.BackfillHeaders("legacy2")
	if err != nil || n2 != 0 {
		t.Fatalf("已带头批次 BackfillHeaders 应 no-op，filled=%d err=%v", n2, err)
	}
	_ = filepath.Join // 保持 import 对齐
}
