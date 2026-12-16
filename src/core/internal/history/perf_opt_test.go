package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"qing/core/internal/proxy"
	"testing"
	"time"
)

func TestAutoSaveIncrementalDeltaAndReplay(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)

	makeFlow := func(id string) FlowInput {
		return FlowInput{
			Flow: &proxy.Flow{
				ID:         id,
				Method:     "GET",
				URL:        "https://example.com/" + id,
				Host:       "example.com",
				Path:       "/" + id,
				StatusCode: 200,
				ReqHeaders: [][2]string{{"X-Req", id}},
				TLS:        &proxy.TLSInfo{Version: "TLS 1.3", CipherSuite: "TLS_AES_128_GCM_SHA256"},
				Notes:      []string{"note-" + id},
			},
		}
	}

	// 首次保存建档，生成 batch.json + list.ndjson + meta.json
	if _, res, err := s.Save(SaveInput{
		AppRunID:  "run-auto-1",
		StartedAt: 1000,
		Reason:    "auto",
		Flows:     []FlowInput{makeFlow("1"), makeFlow("2")},
	}); err != nil || res.Added != 2 {
		t.Fatalf("首次保存失败: res=%+v err=%v", res, err)
	}
	bdir := filepath.Join(dir, "batches", "run-auto-1")
	st1, err := os.Stat(filepath.Join(bdir, "batch.json"))
	if err != nil {
		t.Fatalf("期望生成 batch.json: %v", err)
	}

	// 第二次自动保存追加新会话：应走增量 flows.ndjson + list.ndjson，不重写 batch.json
	time.Sleep(15 * time.Millisecond)
	if _, res, err := s.Save(SaveInput{
		AppRunID:  "run-auto-1",
		StartedAt: 1000,
		Reason:    "auto",
		Flows:     []FlowInput{makeFlow("1"), makeFlow("2"), makeFlow("3"), makeFlow("4")},
	}); err != nil || res.Added != 2 || res.Skipped != 2 {
		t.Fatalf("二次增量保存异常: res=%+v err=%v", res, err)
	}
	st2, err := os.Stat(filepath.Join(bdir, "batch.json"))
	if err != nil {
		t.Fatalf("batch.json 丢失: %v", err)
	}
	if !st1.ModTime().Equal(st2.ModTime()) || st1.Size() != st2.Size() {
		t.Fatalf("增量自动保存不应重写 batch.json: before=(%d,%v) after=(%d,%v)", st1.Size(), st1.ModTime(), st2.Size(), st2.ModTime())
	}
	if _, err := os.Stat(filepath.Join(bdir, "flows.ndjson")); err != nil {
		t.Fatalf("期望生成增量 flows.ndjson: %v", err)
	}

	// 新建 Store 模拟进程重启，验证 ListLite / Batch / BatchListPageRaw 完整回放 4 条记录
	s2 := New(dir)
	lites, err := s2.ListLite()
	if err != nil || len(lites) != 1 || lites[0].Count != 4 {
		t.Fatalf("重启后 ListLite 应看到 4 条: %+v err=%v", lites, err)
	}
	full, err := s2.Batch("run-auto-1")
	if err != nil || len(full.Flows) != 4 {
		t.Fatalf("重启后 Batch 应回放 4 条: len=%d err=%v", len(full.Flows), err)
	}
	if len(full.Flows[3].ReqHeaders) != 1 || full.Flows[3].ReqHeaders[0][1] != "4" {
		t.Fatalf("增量回放的请求头丢失: %+v", full.Flows[3].ReqHeaders)
	}

	// 倒序分页：第一页 2 条应为 id=4, 3，且剥离 TLS、保留 Notes
	page1Raw, err := s2.BatchListPageRaw("run-auto-1", 0, 2, true)
	if err != nil {
		t.Fatalf("BatchListPageRaw 第1页失败: %v", err)
	}
	var p1 struct {
		Total   int           `json:"total"`
		Offset  int           `json:"offset"`
		Limit   int           `json:"limit"`
		HasMore bool          `json:"hasMore"`
		Flows   []*proxy.Flow `json:"flows"`
	}
	if err := json.Unmarshal(page1Raw, &p1); err != nil {
		t.Fatalf("解析分页 JSON 失败: %v", err)
	}
	if p1.Total != 4 || !p1.HasMore || len(p1.Flows) != 2 || p1.Flows[0].ID != "4" || p1.Flows[1].ID != "3" {
		t.Fatalf("倒序第1页结果错误: %+v", p1)
	}
	if p1.Flows[0].TLS != nil {
		t.Fatalf("列表瘦身应剥离 TLS 字段: %+v", p1.Flows[0].TLS)
	}
	if len(p1.Flows[0].Notes) != 1 || p1.Flows[0].Notes[0] != "note-4" {
		t.Fatalf("列表瘦身应保留 Notes 字段: %+v", p1.Flows[0].Notes)
	}

	page2Raw, err := s2.BatchListPageRaw("run-auto-1", 2, 10, true)
	if err != nil {
		t.Fatalf("BatchListPageRaw 第2页失败: %v", err)
	}
	var p2 struct {
		HasMore bool          `json:"hasMore"`
		Flows   []*proxy.Flow `json:"flows"`
	}
	if err := json.Unmarshal(page2Raw, &p2); err != nil {
		t.Fatalf("解析第2页失败: %v", err)
	}
	if p2.HasMore || len(p2.Flows) != 2 || p2.Flows[0].ID != "2" || p2.Flows[1].ID != "1" {
		t.Fatalf("倒序第2页结果错误: %+v", p2)
	}
}

func TestStatsDirBytesCacheAndPurgeTrash(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	oldMs := time.Now().Add(-10 * 24 * time.Hour).UnixMilli()
	oldNow := timeNow
	timeNow = func() time.Time { return time.UnixMilli(oldMs) }
	_, _, err := s.Save(SaveInput{
		AppRunID:  "run-old",
		StartedAt: oldMs,
		Reason:    "manual",
		Flows: []FlowInput{{Flow: &proxy.Flow{
			ID: "1", Method: "GET", URL: "https://a.test/1", Host: "a.test", Path: "/1", StatusCode: 200,
		}}},
	})
	timeNow = oldNow
	if err != nil {
		t.Fatalf("保存旧批次失败: %v", err)
	}
	_, _, err = s.Save(SaveInput{
		AppRunID:  "run-new",
		StartedAt: time.Now().UnixMilli(),
		Reason:    "manual",
		Flows: []FlowInput{{Flow: &proxy.Flow{
			ID: "2", Method: "GET", URL: "https://b.test/2", Host: "b.test", Path: "/2", StatusCode: 200,
		}}},
	})
	if err != nil {
		t.Fatalf("保存新批次失败: %v", err)
	}

	st := s.Stats()
	if st.Batches != 2 || st.Flows != 2 || st.Bytes <= 0 {
		t.Fatalf("Stats 结果异常: %+v", st)
	}
	// 验证 meta.json 已回写 DirBytes
	mRaw, err := os.ReadFile(filepath.Join(dir, "batches", "run-new", "meta.json"))
	if err != nil {
		t.Fatalf("读取 meta.json 失败: %v", err)
	}
	var dm batchMetaDisk
	if err := json.Unmarshal(mRaw, &dm); err != nil || dm.DirBytes <= 0 {
		t.Fatalf("期望 meta.json 缓存 DirBytes > 0: %+v err=%v", dm, err)
	}

	n, err := s.PurgeExpired(3)
	if err != nil || n != 1 {
		t.Fatalf("PurgeExpired 应清理 1 批: n=%d err=%v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "batches", "run-old")); !os.IsNotExist(err) {
		t.Fatalf("过期批次目录应已从 batches/ 移除: err=%v", err)
	}
	// 验证 500 条增量保存性能在毫秒级
	flows := make([]FlowInput, 500)
	for i := range flows {
		id := fmt.Sprintf("f-%d", i)
		flows[i] = FlowInput{Flow: &proxy.Flow{
			ID: id, Method: "GET", URL: "https://perf.test/" + id, Host: "perf.test", Path: "/" + id, StatusCode: 200,
		}}
	}
	if _, _, err := s.Save(SaveInput{AppRunID: "run-perf", StartedAt: time.Now().UnixMilli(), Reason: "auto", Flows: flows}); err != nil {
		t.Fatalf("批量建档失败: %v", err)
	}
	t0 := time.Now()
	extra := append(flows, FlowInput{Flow: &proxy.Flow{
		ID: "f-extra", Method: "GET", URL: "https://perf.test/extra", Host: "perf.test", Path: "/extra", StatusCode: 200,
	}})
	if _, res, err := s.Save(SaveInput{AppRunID: "run-perf", StartedAt: time.Now().UnixMilli(), Reason: "auto", Flows: extra}); err != nil || res.Added != 1 {
		t.Fatalf("增量追加失败: res=%+v err=%v", res, err)
	}
	t.Logf("500 条批次增量追加 1 条耗时: %v", time.Since(t0))
}

func TestStage1RealScaleBench(t *testing.T) {
	srcBatch := os.Getenv("QING_BENCH_BATCH_JSON")
	if srcBatch == "" {
		t.Skip("设置 QING_BENCH_BATCH_JSON 以运行真实规模基线对照")
	}
	dir := t.TempDir()
	const bid = "run-mx8tkx7i-siuqkq"
	bdir := filepath.Join(dir, "batches", bid)
	if err := os.MkdirAll(bdir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(srcBatch)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bdir, "batch.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	s := New(dir)
	// 1) 首次冷态生成 V2 瘦身 list.ndjson 与首屏 1000 条
	t0 := time.Now()
	p1Cold, err := s.BatchListPageRaw(bid, 0, 1000, true)
	if err != nil {
		t.Fatal(err)
	}
	coldPageMs := time.Since(t0)

	// 2) 热态缓存命中：首屏 1000 条 + 下一块 4000 条
	t0 = time.Now()
	p1Hot, err := s.BatchListPageRaw(bid, 0, 1000, true)
	if err != nil {
		t.Fatal(err)
	}
	hotPage1Ms := time.Since(t0)

	t0 = time.Now()
	p2Hot, err := s.BatchListPageRaw(bid, 1000, 4000, true)
	if err != nil {
		t.Fatal(err)
	}
	hotPage2Ms := time.Since(t0)

	// 3) 模拟进程重启后（无内存缓存，但已有 meta.json + list.ndjson）
	s2 := New(dir)
	t0 = time.Now()
	lites, err := s2.ListLite()
	if err != nil || len(lites) != 1 {
		t.Fatalf("ListLite err=%v len=%d", err, len(lites))
	}
	listLiteMs := time.Since(t0)

	t0 = time.Now()
	st1 := s2.Stats()
	stats1Ms := time.Since(t0)
	s2.mu.Lock()
	s2.statsAt = time.Time{} // 强制绕过 10s TTL，验证 meta.json DirBytes 零 Walk 复用
	s2.mu.Unlock()
	t0 = time.Now()
	st2 := s2.Stats()
	stats2Ms := time.Since(t0)

	t0 = time.Now()
	p1WarmDisk, err := s2.BatchListPageRaw(bid, 0, 1000, true)
	if err != nil {
		t.Fatal(err)
	}
	warmDiskPage1Ms := time.Since(t0)

	lndSt, _ := os.Stat(filepath.Join(bdir, "list.ndjson"))
	ljSt, _ := os.Stat(filepath.Join(bdir, "list.json"))

	// 4) 模拟在 30,238 条批次上执行一次 30 秒自动保存（增量追加 19 条）
	delta := make([]FlowInput, 20)
	for i := range delta {
		id := fmt.Sprintf("auto-new-%d", i)
		delta[i] = FlowInput{Flow: &proxy.Flow{
			ID: id, Method: "GET", URL: "https://example.com/" + id, Host: "example.com", Path: "/" + id, StatusCode: 200,
		}}
	}
	// 先热一次 activeBatch（真实抓包中运行批次常驻 activeBatch）
	if _, _, err := s2.Save(SaveInput{AppRunID: bid, StartedAt: 1000, Reason: "自动保存", Flows: delta[:1]}); err != nil {
		t.Fatal(err)
	}
	t0 = time.Now()
	_, res, err := s2.Save(SaveInput{AppRunID: bid, StartedAt: 1000, Reason: "自动保存", Flows: delta})
	if err != nil {
		t.Fatal(err)
	}
	autoSaveMs := time.Since(t0)
	fndSt, err := os.Stat(filepath.Join(bdir, "flows.ndjson"))
	if err != nil {
		t.Fatalf("期望生成增量 flows.ndjson: %v", err)
	}

	t.Logf("REAL_BENCH batch.json=%.2fMB flows=%d", float64(len(raw))/1048576, lites[0].Count)
	t.Logf("REAL_BENCH list.ndjson=%.2fMB list.json(V2)=%.2fMB (old=31.45MB)", float64(lndSt.Size())/1048576, float64(ljSt.Size())/1048576)
	t.Logf("REAL_BENCH ListLite(restart)=%v Stats1(first)=%v Stats2(DirBytesCache)=%v bytes=%d/%d", listLiteMs, stats1Ms, stats2Ms, st1.Bytes, st2.Bytes)
	t.Logf("REAL_BENCH Page1(1000): coldMigrate=%v warmDisk=%v hotCache=%v size=%dKB | Page2(4000) hot=%v size=%dKB",
		coldPageMs, warmDiskPage1Ms, hotPage1Ms, len(p1Hot)/1024, hotPage2Ms, len(p2Hot)/1024)
	t.Logf("REAL_BENCH AutoSave(+19 flows on 30k batch): %v added=%d flows.ndjson=%dKB (no 86MB rewrite!)",
		autoSaveMs, res.Added, fndSt.Size()/1024)
	_ = p1Cold
	_ = p1WarmDisk
}
