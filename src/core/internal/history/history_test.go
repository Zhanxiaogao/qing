package history

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"qing/core/internal/proxy"
)

// ：MoveTo 不能被指向自己的子目录，否则 copyTree 会把正在创建的目标
// 当成源内容继续遍历（无限递归 / 越搬越深）。这里锁定该边界。
func TestMoveToRejectsSubdirectory(t *testing.T) {
	src := t.TempDir()
	s := New(src)
	if err := os.MkdirAll(s.batchesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(src, "marker.txt")
	if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveTo(filepath.Join(src, "nested")); err == nil {
		t.Fatal("MoveTo should reject a directory inside the current history dir")
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("source marker disappeared after rejected move: %v", err)
	}
	if _, err := os.Stat(filepath.Join(src, "nested")); !os.IsNotExist(err) {
		t.Fatalf("nested target should not be created, stat err=%v", err)
	}
}

// 正常换目录：复制旧内容 + 切换 s.dir，旧目录保留。
func TestMoveToCopiesAndSwitches(t *testing.T) {
	src := t.TempDir()
	dst := filepath.Join(t.TempDir(), "new-history")
	s := New(src)
	if err := os.MkdirAll(s.batchesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "marker.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveTo(dst); err != nil {
		t.Fatal(err)
	}
	if got := s.Dir(); got != dst {
		t.Fatalf("Dir()=%q want %q", got, dst)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "marker.txt")); err != nil || string(b) != "keep" {
		t.Fatalf("copied marker = %q, err=%v", string(b), err)
	}
	if _, err := os.Stat(filepath.Join(src, "marker.txt")); err != nil {
		t.Fatalf("old dir should be kept: %v", err)
	}
}

// （启动卡 55s 的回归护栏）：Dir 必须不取总锁。
// 以前它和 Stats 共用 s.mu，而 Stats 持锁走整棵历史树（本机 45,127 个文件 / 14.9s，
// 冷启动 55.1s）⇒ 启动路径（uisrv.applyBodySpool）只问一次目录名就被拖住，窗口出不来。
// 这里在主协程握住 s.mu，Dir 仍须立刻返回。
func TestDirDoesNotWaitForStoreLock(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	s.mu.Lock()
	defer s.mu.Unlock()

	got := make(chan string, 1)
	go func() { got <- s.Dir() }()
	select {
	case v := <-got:
		if v != dir {
			t.Fatalf("Dir()=%q want %q", v, dir)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Dir() 被总锁挡住：启动路径会被历史统计拖死")
	}
}

// （历史列表懒加载）：ListLite 只回元信息、不带 flows；batch.json 变了要失效缓存。
func TestListLiteOmitsFlowsAndRefreshesCache(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	b := &Batch{ID: "run-a", StartedAt: 1000, EndedAt: 2000, Reason: "t", Flows: []*proxy.Flow{{ID: "f1"}, {ID: "f2"}}}
	s.mu.Lock()
	err := s.saveBatchLocked(b)
	s.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}

	list, err := s.ListLite()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("ListLite 返回 %d 个批次，期望 1", len(list))
	}
	if list[0].ID != "run-a" || list[0].Count != 2 {
		t.Fatalf("元信息不对: id=%q count=%d", list[0].ID, list[0].Count)
	}
	if list[0].Flows != nil {
		t.Fatalf("ListLite 不应带 flows，实际 %d 条", len(list[0].Flows))
	}

	// 改名（batch.json 被重写）⇒ 缓存必须失效，列表要看到新名字。
	if _, err := s.Rename("run-a", "改过的名字-更长一些"); err != nil {
		t.Fatal(err)
	}
	list2, err := s.ListLite()
	if err != nil {
		t.Fatal(err)
	}
	if len(list2) != 1 || list2[0].Name != "改过的名字-更长一些" {
		t.Fatalf("缓存没失效: %+v", list2)
	}
}

// 读窗口回归：真实 Save 路径走到 per-flow 写盘阶段时，读「其它已提交
// 批次」必须立即返回；读正在保存的批次（含 Windows 大小写别名）与其它用户写
// 必须等 s.mu；关窗后等待者全部放行且读到完整快照。用 saveWindowHook 确定性
// 卡住 Save，全程 channel 同步，无 I/O sleep。
func TestSaveReadWindow(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	// 预置已提交批次 a
	if _, _, err := s.Save(SaveInput{AppRunID: "a", StartedAt: 1000,
		Flows: []FlowInput{{Flow: &proxy.Flow{ID: "a1"}}}}); err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	s.saveWindowHook = func(batchID string) {
		close(entered)
		<-release
	}
	defer func() { unblock(); s.saveWindowHook = nil }()

	saveDone := make(chan error, 1)
	go func() {
		_, _, err := s.Save(SaveInput{AppRunID: "b", StartedAt: 2000,
			Flows: []FlowInput{{Flow: &proxy.Flow{ID: "b1"}}}})
		saveDone <- err
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("Save 未进入读窗口")
	}

	// (1) 不同批次读：窗口内立即返回完整快照
	type bres struct {
		b   *Batch
		err error
	}
	other := make(chan bres, 1)
	go func() { b, e := s.Batch("a"); other <- bres{b, e} }()
	select {
	case r := <-other:
		if r.err != nil || r.b == nil || r.b.ID != "a" || r.b.Count != 1 {
			t.Errorf("Batch(a)=%+v err=%v", r.b, r.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("读窗口内 Batch(a) 被挡住")
	}

	// (1b) 详情 / 列表在窗口内同样可读（batch.json 仍是已提交版本）
	flowDone := make(chan struct{})
	go func() { _, _ = s.Flow("a", "a1"); close(flowDone) }()
	select {
	case <-flowDone:
	case <-time.After(2 * time.Second):
		t.Fatal("读窗口内 Flow(a,a1) 被挡住")
	}
	listDone := make(chan struct{})
	go func() { _, _ = s.ListLite(); close(listDone) }()
	select {
	case <-listDone:
	case <-time.After(2 * time.Second):
		t.Fatal("读窗口内 ListLite 被挡住")
	}

	// (1c) 历史面板入口 GET /api/history/batches 的短只读也必须走同一窗口
	statsDone := make(chan struct{})
	go func() { _ = s.StatsWarm(); close(statsDone) }()
	select {
	case <-statsDone:
	case <-time.After(2 * time.Second):
		t.Fatal("读窗口内 StatsWarm 被挡住")
	}
	retDone := make(chan struct{})
	go func() { _ = s.Retention(); close(retDone) }()
	select {
	case <-retDone:
	case <-time.After(2 * time.Second):
		t.Fatal("读窗口内 Retention 被挡住")
	}

	// (1d) 写方 SetRetention 仍必须等 s.mu
	setDone := make(chan struct{})
	go func() { s.SetRetention(7); close(setDone) }()
	select {
	case <-setDone:
		t.Fatal("SetRetention 未被挡住")
	case <-time.After(80 * time.Millisecond):
	}

	// (2) 同批次目标：必须等 s.mu（短超时证明被挡）
	sameDone := make(chan struct{})
	go func() { _, _ = s.Batch("b"); close(sameDone) }()
	select {
	case <-sameDone:
		t.Fatal("同批次 Batch(b) 未被挡住")
	case <-time.After(80 * time.Millisecond):
	}

	// (2b) 大小写别名（Windows 同一目录）也必须视为同批，被挡住
	caseDone := make(chan struct{})
	go func() { _, _ = s.Batch("B"); close(caseDone) }()
	select {
	case <-caseDone:
		t.Fatal("同批次别名 Batch(B) 未被挡住")
	case <-time.After(80 * time.Millisecond):
	}

	// (2c) Windows 尾随点别名（os.path.samefile('b','b.') == True）也须视为同批
	dotDone := make(chan struct{})
	go func() { _, _ = s.Batch("b."); close(dotDone) }()
	select {
	case <-dotDone:
		t.Fatal("尾随点别名 Batch(b.) 未被挡住")
	case <-time.After(80 * time.Millisecond):
	}

	// (3) 其它用户写：仍必须等 s.mu
	writeDone := make(chan struct{})
	go func() { _, _ = s.Rename("a", "renamed"); close(writeDone) }()
	select {
	case <-writeDone:
		t.Fatal("其它用户写 Rename 未被挡住")
	case <-time.After(80 * time.Millisecond):
	}

	// 放行 Save
	unblock()
	select {
	case err := <-saveDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Save 未完成")
	}

	// (4) 关窗后等待者全部放行
	select {
	case <-sameDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Save 后同批读仍被挡")
	}
	select {
	case <-caseDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Save 后别名读仍被挡")
	}
	select {
	case <-dotDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Save 后尾随点别名读仍被挡")
	}
	select {
	case <-writeDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Save 后用户写仍被挡")
	}
	select {
	case <-setDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Save 后 SetRetention 仍被挡")
	}

	// (5) 快照完整、改名生效
	b, err := s.Batch("b")
	if err != nil {
		t.Fatal(err)
	}
	if b.Count != 1 || len(b.Flows) != 1 || b.Flows[0].ID != "b1" {
		t.Fatalf("Save 后快照不完整: count=%d flows=%+v", b.Count, b.Flows)
	}
	// 同批别名在 NTFS 上指向同一目录 ⇒ 解除后应读到同一份完整快照；
	// 大小写敏感平台 Batch("b.") 返回 not exist，跳过该断言。
	if bd, e := s.Batch("b."); e == nil {
		if bd.Count != 1 || len(bd.Flows) != 1 || bd.Flows[0].ID != "b1" {
			t.Errorf("Batch(b.) 与 b 内容不一致: %+v", bd)
		}
	}
	ba, err := s.Batch("a")
	if err != nil || ba.Name != "renamed" {
		t.Fatalf("Rename 未生效: %+v err=%v", ba, err)
	}

	// 收口 StatsWarm 启动的后台刷新协程，避免测试返回后继续向临时目录写 meta.json 导致 TempDir 清理报 directory not empty。
	_ = s.Stats()
}

// 真实并发（无 hook）：多个读者读已提交批次 a，同时另一个 goroutine 反复保存
// 批次 b。配合 -race 覆盖 saveMu/s.mu/metaMu 三条锁路径，channel 统一起跑。
func TestConcurrentReadsAndSave(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if _, _, err := s.Save(SaveInput{AppRunID: "a", StartedAt: 1000,
		Flows: []FlowInput{{Flow: &proxy.Flow{ID: "a1"}}}}); err != nil {
		t.Fatal(err)
	}

	const readers = 8
	var wg sync.WaitGroup
	start := make(chan struct{})
	errCh := make(chan error, readers+1)
	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < 20; j++ {
				if _, err := s.Batch("a"); err != nil {
					errCh <- err
					return
				}
				if _, err := s.Flow("a", "a1"); err != nil {
					errCh <- err
					return
				}
				if _, err := s.ListLite(); err != nil {
					errCh <- err
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for j := 0; j < 8; j++ {
			in := SaveInput{AppRunID: "b", StartedAt: 2000,
				Flows: []FlowInput{{Flow: &proxy.Flow{ID: fmt.Sprintf("b%d", j)}}}}
			if _, _, err := s.Save(in); err != nil {
				errCh <- err
				return
			}
		}
	}()
	close(start)
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("并发操作返回错误: %v", err)
	}
}

func TestSidecarMetaAndListLite(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	f := &proxy.Flow{
		ID:              "f1",
		Method:          "GET",
		Host:            "example.com",
		URL:             "https://example.com/api",
		StatusCode:      200,
		RespContentType: "application/json",
		ReqHeaders:      [][2]string{{"User-Agent", "test"}, {"Cookie", "a=1"}},
		RespHeaders:     [][2]string{{"Content-Type", "application/json"}, {"X-Big", "value"}},
		ReqBody:         "req-body",
		RespBody:        "resp-body",
	}
	if _, _, err := s.Save(SaveInput{
		AppRunID:  "run-1",
		StartedAt: 123456,
		Reason:    "manual",
		Flows:     []FlowInput{{Flow: f}},
	}); err != nil {
		t.Fatal(err)
	}

	bdir := filepath.Join(dir, "batches", "run-1")
	metaPath := filepath.Join(bdir, "meta.json")
	listPath := filepath.Join(bdir, "list.json")
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("期望生成 meta.json: %v", err)
	}
	if _, err := os.Stat(listPath); err != nil {
		t.Fatalf("期望生成 list.json: %v", err)
	}

	// 验证 BatchLiteRaw 剥离了全量请求/响应头和正文，同时保留列表摘要字段
	raw, err := s.BatchLiteRaw("run-1")
	if err != nil {
		t.Fatal(err)
	}
	var lite Batch
	if err := json.Unmarshal(raw, &lite); err != nil {
		t.Fatal(err)
	}
	if lite.Count != 1 || len(lite.Flows) != 1 {
		t.Fatalf("lite 数量不对: count=%d len=%d", lite.Count, len(lite.Flows))
	}
	lf := lite.Flows[0]
	if lf.URL != f.URL || lf.RespContentType != f.RespContentType || lf.Host != f.Host {
		t.Fatalf("lite 丢了列表核心摘要: %+v", lf)
	}
	if len(lf.ReqHeaders) != 0 || len(lf.RespHeaders) != 0 || lf.ReqBody != "" || lf.RespBody != "" {
		t.Fatalf("lite 未剥离头或正文: reqH=%v respH=%v", lf.ReqHeaders, lf.RespHeaders)
	}

	// Rename / Star 后 sidecar 同步更新
	if _, err := s.Rename("run-1", "新名称"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Star("run-1", true); err != nil {
		t.Fatal(err)
	}
	s2 := New(dir)
	lites, err := s2.ListLite()
	if err != nil || len(lites) != 1 {
		t.Fatalf("重启后 ListLite 失败: %v len=%d", err, len(lites))
	}
	if lites[0].Name != "新名称" || !lites[0].Star || lites[0].Count != 1 {
		t.Fatalf("meta.json 未同步 Rename/Star: %+v", lites[0])
	}

	// 模拟存量旧批次（删掉 meta.json、list.json 与批次总清单），验证首次读取自动补写
	_ = os.Remove(metaPath)
	_ = os.Remove(listPath)
	_ = os.Remove(s2.batchesIndexPath())
	s3 := New(dir)
	lites3, err := s3.ListLite()
	if err != nil || len(lites3) != 1 || lites3[0].Name != "新名称" {
		t.Fatalf("存量回退 ListLite 失败: %v %+v", err, lites3)
	}
	if _, err := os.Stat(metaPath); err != nil {
		t.Fatalf("存量 ListLite 应补写 meta.json: %v", err)
	}
	raw3, err := s3.BatchLiteRaw("run-1")
	if err != nil || len(raw3) == 0 {
		t.Fatalf("存量 BatchLiteRaw 失败: %v", err)
	}
	if _, err := os.Stat(listPath); err != nil {
		t.Fatalf("存量 BatchLiteRaw 应补写 list.json: %v", err)
	}
}

func TestCleanStaleTmp(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if _, _, err := s.Save(SaveInput{
		AppRunID:  "run-tmp",
		StartedAt: 1000,
		Flows:     []FlowInput{{Flow: &proxy.Flow{ID: "f-1", Method: "GET", URL: "http://example.com"}}},
	}); err != nil {
		t.Fatal(err)
	}
	bdir := s.batchDir("run-tmp")
	staleTmp := filepath.Join(bdir, ".hist-111.tmp")
	freshTmp := filepath.Join(bdir, ".hist-222.tmp")
	unrelated := filepath.Join(bdir, "other.tmp")
	for _, p := range []string{staleTmp, freshTmp, unrelated} {
		if err := os.WriteFile(p, []byte("tmp"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(staleTmp, old, old); err != nil {
		t.Fatal(err)
	}

	got := s.CleanStaleTmp(5 * time.Minute)
	if got != 1 {
		t.Fatalf("期望清理 1 个过期 tmp，实际 %d", got)
	}
	if _, err := os.Stat(staleTmp); !os.IsNotExist(err) {
		t.Fatalf("过期 tmp 应被删除: %v", err)
	}
	if _, err := os.Stat(freshTmp); err != nil {
		t.Fatalf("新鲜 tmp 不应被误删: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("非 .hist-*.tmp 不应被误删: %v", err)
	}
	if _, err := os.Stat(filepath.Join(bdir, "batch.json")); err != nil {
		t.Fatalf("batch.json 不应受影响: %v", err)
	}
}

// TestBatchMetaJSONOmitsNilFlows 防止元信息接口序列化出 "flows":null，
// 避免前端合并元信息时误把已加载的历史明细覆盖为 null。
func TestBatchMetaJSONOmitsNilFlows(t *testing.T) {
	dir := t.TempDir()
	s := New(dir)
	if _, _, err := s.Save(SaveInput{
		AppRunID:  "run-meta-omit",
		StartedAt: 1000,
		Flows:     []FlowInput{{Flow: &proxy.Flow{ID: "f-1", Method: "GET", URL: "http://example.com"}}},
	}); err != nil {
		t.Fatal(err)
	}

	lites, err := s.ListLite()
	if err != nil || len(lites) != 1 {
		t.Fatalf("ListLite 失败: err=%v len=%d", err, len(lites))
	}
	rawMeta, err := json.Marshal(lites[0])
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(rawMeta, &obj); err != nil {
		t.Fatal(err)
	}
	if _, hasFlows := obj["flows"]; hasFlows {
		t.Fatalf("ListLite 元信息 JSON 不应包含 flows 键，实际: %s", string(rawMeta))
	}

	full, err := s.Batch("run-meta-omit")
	if err != nil {
		t.Fatal(err)
	}
	rawFull, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	var fullObj map[string]any
	if err := json.Unmarshal(rawFull, &fullObj); err != nil {
		t.Fatal(err)
	}
	if _, hasFlows := fullObj["flows"]; !hasFlows {
		t.Fatalf("完整批次 JSON 应包含 flows 键，实际: %s", string(rawFull))
	}
}
