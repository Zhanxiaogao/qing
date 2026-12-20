package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"qing/core/internal/proxy"
	"strings"
	"sync"
	"time"
)

// Stats 汇总磁盘占用。
type Stats struct {
	Dir       string `json:"dir"`
	Batches   int    `json:"batches"`
	Flows     int    `json:"flows"`
	Bytes     int64  `json:"bytes"`
	Retention int    `json:"retentionDays"`
}

// Stats 返回历史目录统计。
// 锁内只通过 listLiteLocked 读取批次元信息（毫秒级，避免反序列化几百 MB batch.json），
// 锁外按批次优先复用 meta.json 中已缓存的目录字节数，仅对新增或变更批次走树统计。
func (s *Store) Stats() Stats {
	s.mu.Lock()
	// 磁盘占用仅用于界面展示，10 秒内的旧值直接短路复用。
	if !s.statsAt.IsZero() && time.Since(s.statsAt) < statsCacheTTL {
		st := s.statsCache
		s.mu.Unlock()
		return st
	}
	if s.statsRunning {
		done := s.statsDone
		s.mu.Unlock()
		<-done
		s.mu.Lock()
		st := s.statsCache
		s.mu.Unlock()
		return st
	}
	s.statsRunning = true
	done := make(chan struct{})
	s.statsDone = done
	dir, retention := s.dir, s.retentionDays
	list, _ := s.listLiteLocked()
	s.mu.Unlock()

	st := Stats{Dir: dir, Retention: retention}
	st.Batches = len(list)
	for _, b := range list {
		st.Flows += b.Count
	}
	defer func() {
		s.mu.Lock()
		if s.dir == dir {
			s.statsCache = st
			s.statsAt = time.Now()
		}
		s.statsRunning = false
		s.statsDone = nil
		close(done)
		s.mu.Unlock()
	}()
	for _, b := range list {
		bdir := filepath.Join(dir, "batches", safeID(b.ID))
		bSz, bMod, _, ndSz, ndMod, mSz, _ := batchIndexSig(bdir)
		cachedBytes := int64(0)
		var dm batchMetaDisk
		metaValid := false
		if mSz > 0 {
			if mdata, err := os.ReadFile(filepath.Join(bdir, "meta.json")); err == nil && json.Unmarshal(mdata, &dm) == nil {
				if dm.BatchSize == bSz && dm.BatchModUnixNano == bMod.UnixNano() &&
					dm.FlowsNdjsonSize == ndSz && dm.FlowsNdjsonModUnixNano == ndMod.UnixNano() {
					metaValid = true
					cachedBytes = dm.DirBytes
				}
			}
		}
		if cachedBytes > 0 {
			st.Bytes += cachedBytes
			continue
		}
		var dirSum int64
		_ = filepath.Walk(bdir, func(_ string, info os.FileInfo, err error) error {
			if err == nil && info != nil && info.Mode().IsRegular() {
				dirSum += info.Size()
			}
			return nil
		})
		st.Bytes += dirSum
		// 回写 DirBytes 供下次零 Walk 复用；短暂持锁二次校验指纹，避免覆盖并发写入的新 meta.json。
		if dirSum > 0 && metaValid {
			s.mu.Lock()
			if s.dir == dir {
				bSz2, bMod2, _, ndSz2, ndMod2, _, _ := batchIndexSig(bdir)
				if bSz2 == bSz && bMod2.Equal(bMod) && ndSz2 == ndSz && ndMod2.Equal(ndMod) {
					dm.DirBytes = dirSum
					s.writeMetaDiskFull(b.ID, dm)
					mSz2, mMod2, _ := statOptional(filepath.Join(bdir, "meta.json"))
					s.putMetaCache(b.ID, b, bSz2, bMod2, ndSz2, ndMod2, mSz2, mMod2)
				}
			}
			s.mu.Unlock()
		}
	}
	return st
}

// StatsWarm 立刻返回已有统计（过期则返回上一次结果），并在后台跑一次刷新 —— 绝不阻塞调用方。
// 给「打开历史面板」这类不该为磁盘统计白等的接口用。
func (s *Store) StatsWarm() Stats {
	defer s.readLockAll()()
	st, cached, running := s.statsCache, !s.statsAt.IsZero(), s.statsRunning
	if !cached {
		// 直接读 retentionDays：这里不能再调 s.Retention —— 已经持着
		// saveMu.RLock，写者（Save 关窗）等待时读锁不可重入，会死锁。
		st = Stats{Dir: s.Dir(), Retention: s.retentionDays}
	}
	// 已经有走树者在跑就不再起新的（它会刷新缓存），免得高频调用堆一堆等待的 goroutine。
	if !running {
		go s.Stats()
	}
	return st
}

// statsCacheTTL 是 Stats 结果的复用时长。
const statsCacheTTL = 10 * time.Second

// MoveTo 把历史目录整体复制到新目录后切换（旧目录保留，不自动删除）。
func (s *Store) MoveTo(newDir string) error {
	newDir = strings.TrimSpace(newDir)
	if newDir == "" {
		return errors.New("history dir empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if samePath(s.dir, newDir) {
		return nil
	}
	if s.dir != "" {
		// 防止把历史目录搬进它自己的子目录：copyTree 遍历 src 时会把正在创建的
		// 目标目录也当成源内容，形成无限递归 / 越搬越深（例如 history -> history\new）。
		srcAbs, _ := filepath.Abs(s.dir)
		dstAbs, _ := filepath.Abs(newDir)
		if rel, err := filepath.Rel(srcAbs, dstAbs); err == nil && rel != "." &&
			rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return errors.New("history dir cannot be inside current history dir")
		}
		if _, statErr := os.Stat(s.dir); statErr == nil {
			if err := copyTree(s.dir, newDir); err != nil {
				return err
			}
		} else if !os.IsNotExist(statErr) {
			return statErr
		}
	}
	// 先确认新目录可用再切换，避免切换后 MkdirAll 失败留下不可用的 s.dir。
	if err := os.MkdirAll(filepath.Join(newDir, "batches"), 0o755); err != nil {
		return err
	}
	s.dir = newDir
	s.dirView.Store(newDir)
	// 目录变了 ⇒ 旧统计与元信息缓存立即作废：Stats 的走树在锁外，可能带着旧目录的结果回来写缓存
	// （复核 G5：改「保存路径」后最多 ~10s 会读到旧目录的 dir/bytes）；meta 缓存同理。
	s.statsCache = Stats{}
	s.statsAt = time.Time{}
	// 与窗口内无锁的 ListLite 并发安全：它只持 metaMu，不持 s.mu。
	s.metaMu.Lock()
	s.metaCache = nil
	s.metaMu.Unlock()
	return nil
}

// SwitchTo 仅切换历史目录指针而不读取或搬迁旧目录，用于旧目录权限被撤回时安全回退。
func (s *Store) SwitchTo(newDir string) error {
	newDir = strings.TrimSpace(newDir)
	if newDir == "" {
		return errors.New("history dir empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if samePath(s.dir, newDir) {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(newDir, "batches"), 0o755); err != nil {
		return err
	}
	s.dir = newDir
	s.dirView.Store(newDir)
	s.statsCache = Stats{}
	s.statsAt = time.Time{}
	s.metaMu.Lock()
	s.metaCache = nil
	s.metaMu.Unlock()
	return nil
}

func samePath(a, b string) bool {
	aa, _ := filepath.Abs(a)
	bb, _ := filepath.Abs(b)
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		return copyFile(target, path)
	})
}

// ImportLegacy 导入旧版（IndexedDB）批次；已存在的批次 id 直接跳过。
func (s *Store) ImportLegacy(batches []*Batch) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	imported := 0
	var added []*Batch
	for _, b := range batches {
		if b == nil {
			continue
		}
		id := safeID(b.ID)
		if id == "_" {
			id = safeID(fmt.Sprintf("legacy-%d", b.StartedAt))
		}
		if _, err := os.Stat(filepath.Join(s.batchDir(id), "batch.json")); err == nil {
			continue
		}
		nb := &Batch{
			ID: id, AppRunID: b.AppRunID, StartedAt: b.StartedAt, EndedAt: b.EndedAt,
			Reason: b.Reason, Star: b.Star, Name: b.Name, LegacySummary: true,
		}
		if nb.Reason == "" {
			nb.Reason = "升级前的历史记录"
		}
		for _, f := range b.Flows {
			if f == nil || f.ID == "" {
				continue
			}
			fdir := s.flowDir(id, f.ID)
			if err := os.MkdirAll(fdir, 0o755); err != nil {
				return imported, err
			}
			stored := *f
			stored.RespBodyFile = ""
			data, err := json.MarshalIndent(&stored, "", "  ")
			if err != nil {
				return imported, err
			}
			if err := atomicWrite(filepath.Join(fdir, "flow.json"), data); err != nil {
				return imported, err
			}
			sum := f.ArchiveSummary()
			nb.Flows = append(nb.Flows, sum)
		}
		// 空批次不落盘（复核 P2-4：首轮补丁误删了这个守卫，会留下 count=0 的 batch.json）
		if len(nb.Flows) == 0 {
			continue
		}
		if err := s.saveBatchLocked(nb); err != nil {
			s.upsertBatchesIndex(added...)
			return imported, err
		}
		added = append(added, nb)
		imported++
	}
	s.upsertBatchesIndex(added...)
	return imported, nil
}

// HeadersPresent 判断批次索引是否「全部条目已带头」。
// 复核 N5：判据从「首条有头」改「存在无头条目 ⇒ false」——混合索引（部分有头）不能
// 被当作已迁移完成，否则无头条目的头类查询静默漏命中。空批次视为「无需迁移」。
func (s *Store) HeadersPresent(batchID string) bool {
	defer s.readLock(batchID)()
	b, err := s.loadBatchLocked(batchID)
	if err != nil {
		return true // 读不到就别反复尝试迁移
	}
	for _, f := range b.Flows {
		if f == nil {
			continue
		}
		if f.ReqHeaders == nil && f.RespHeaders == nil {
			return false // 存在无头条目 = 未完成迁移
		}
	}
	return true
}

// BackfillHeaders 把旧批次索引（只有摘要、不含头）回填成「摘要+头」：
// 并行读每条的 flow.json 取头，原子写回 batch.json。已带头的批次直接返回 (0, nil)。
// 触发时机 = 首次打开该批次。
//
// 并发语义（复核升级，对齐 Stats 的锁外走树模式）：
//
// ① 锁内只做「加载索引 + 判 need + 快照 (idx, flowID) 清单」，**不持锁读盘** ——
// 总锁覆盖几十秒冷盘读会把 Batch/Flow/Save 全部卡死（搜索/自动保存都要这把锁）；
// ② 锁外 8 worker 并行读 flow.json（只读单文件，不碰 Store 状态）；
// ③ 重新取锁 loadBatchLocked 拿**最新**索引（回填窗口内并发的 Save/UpdateFlowMeta
// 不被覆盖），只把仍是 nil 的条目填上，saveBatchLocked；
// ④ backfillMu 单飞：同一批次并发回填只跑一份（不可复用总锁做互斥）。
//
// 最坏情况 = 回填期间搜索读到未回填索引 ⇒ 搜索端点已有 indexHasHeaders=false ⇒
// 退化读 flow.json 的兜底，结果仍正确。
func (s *Store) BackfillHeaders(batchID string) (int, error) {
	// ④ 同批次单飞（不同批次并行无妨，各自写各自的 batch.json）
	s.backfillMu.Lock()
	defer s.backfillMu.Unlock()

	// ① 锁内快照：加载索引 + 收集待回填清单
	s.mu.Lock()
	b, err := s.loadBatchLocked(batchID)
	if err != nil {
		s.mu.Unlock()
		return 0, err
	}
	type bfTodo struct {
		idx    int
		flowID string
	}
	var todo []bfTodo
	for i, f := range b.Flows {
		if f != nil && f.ID != "" && f.ReqHeaders == nil && f.RespHeaders == nil {
			todo = append(todo, bfTodo{idx: i, flowID: f.ID})
		}
	}
	s.mu.Unlock()
	if len(todo) == 0 {
		return 0, nil
	}

	// ② 锁外并行读盘（flowDir 只依赖 s.dir —— 目录仅在 New/MoveTo 变，读路径安全）
	const workers = 8
	type bfJob struct {
		pos    int // todo 里的下标
		idx    int // b.Flows 里的下标
		flowID string
	}
	type bfResult struct {
		pos      int
		idx      int
		flowID   string
		headers  [][2]string
		rheaders [][2]string
	}
	jobs := make(chan bfJob)
	results := make([]*bfResult, len(todo))
	var mu sync.Mutex
	var firstErr error
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			for j := range jobs {
				data, err := os.ReadFile(filepath.Join(s.flowDir(batchID, j.flowID), "flow.json"))
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					continue
				}
				var full proxy.Flow
				if err := json.Unmarshal(data, &full); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					continue
				}
				mu.Lock()
				results[j.pos] = &bfResult{pos: j.pos, idx: j.idx, flowID: j.flowID,
					headers: full.ReqHeaders, rheaders: full.RespHeaders}
				mu.Unlock()
			}
		}()
	}
	for i, j := range todo {
		jobs <- bfJob{pos: i, idx: j.idx, flowID: j.flowID}
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return 0, firstErr
	}

	// ③ 重新取锁：拿最新索引合并（避免覆盖回填窗口内的并发 Save/UpdateFlowMeta）
	s.mu.Lock()
	defer s.mu.Unlock()
	b2, err := s.loadBatchLocked(batchID)
	if err != nil {
		return 0, err
	}
	filled := 0
	for _, r := range results {
		if r == nil || r.idx >= len(b2.Flows) {
			continue
		}
		cur := b2.Flows[r.idx]
		if cur == nil || cur.ID != r.flowID {
			continue // 索引在窗口内被改过（增删/重排）：跳过该条，宁可少填不可错位
		}
		// 只在真的取回了头才计数/赋值：磁盘数据也无头时（degenerate）不做无意义重写，
		// 避免每次打开批次都空转一轮读盘。仍无头的条目保持 nil，不拦其它条目。
		if (r.headers != nil || r.rheaders != nil) && cur.ReqHeaders == nil && cur.RespHeaders == nil {
			cur.ReqHeaders = r.headers
			cur.RespHeaders = r.rheaders
			filled++
		}
	}
	if filled == 0 {
		return 0, nil
	}
	if err := s.saveBatchLocked(b2); err != nil {
		return 0, err
	}
	return filled, nil
}

// PurgeExpired 删除超过保留天数的非星标批次；days<=0 表示不清理。
// 锁内仅走 listLiteLocked 筛选过期批次，并原子重命名移入 .trash 后立刻释锁，
// 真正耗时的目录递归删除放到锁外后台执行，避免大目录删除长期堵死全局锁。
func (s *Store) PurgeExpired(days int) (int, error) {
	if days <= 0 {
		return 0, nil
	}
	cutoff := nowMillis() - int64(days)*24*60*60*1000
	var trashPaths []string
	var n int
	var retErr error

	s.mu.Lock()
	list, err := s.listLiteLocked()
	if err != nil {
		s.mu.Unlock()
		return 0, err
	}
	var removedIDs []string
	trashRoot := filepath.Join(s.dir, ".trash")
	for _, b := range list {
		if b.Star {
			continue
		}
		last := b.EndedAt
		if last == 0 {
			last = b.StartedAt
		}
		if last > 0 && last < cutoff {
			src := s.batchDir(b.ID)
			s.dropActiveBatchLocked(b.ID)
			s.invalidateMetaCache(b.ID)
			s.invalidateListCache(b.ID)
			dst := filepath.Join(trashRoot, fmt.Sprintf("%s-%d", safeID(b.ID), time.Now().UnixNano()))
			if mkErr := os.MkdirAll(trashRoot, 0o755); mkErr == nil && os.Rename(src, dst) == nil {
				trashPaths = append(trashPaths, dst)
			} else if rmErr := os.RemoveAll(src); rmErr != nil {
				retErr = rmErr
				break
			}
			removedIDs = append(removedIDs, b.ID)
			n++
		}
	}
	if n > 0 {
		s.statsAt = time.Time{}
		s.removeBatchesIndex(removedIDs...)
	}
	s.mu.Unlock()

	if len(trashPaths) > 0 {
		go func(paths []string) {
			for _, p := range paths {
				_ = os.RemoveAll(p)
			}
		}(trashPaths)
	}
	return n, retErr
}

func cleanDirStaleTmp(dir string, maxAge time.Duration) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	now := time.Now()
	removed := 0
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasPrefix(name, ".hist-") || !strings.HasSuffix(name, ".tmp") {
			continue
		}
		info, err := ent.Info()
		if err != nil {
			continue
		}
		if maxAge > 0 && now.Sub(info.ModTime()) <= maxAge {
			continue
		}
		if os.Remove(filepath.Join(dir, name)) == nil {
			removed++
		}
	}
	return removed
}

// CleanStaleTmp 清理历史批次顶层目录下残留的过期 .hist-*.tmp 临时文件（不递归 flows 子树，保证启动轻量）。
func (s *Store) CleanStaleTmp(maxAge time.Duration) int {
	dir := s.Dir()
	if dir == "" {
		return 0
	}
	bdir := filepath.Join(dir, "batches")
	removed := cleanDirStaleTmp(bdir, maxAge)
	entries, err := os.ReadDir(bdir)
	if err != nil {
		return removed
	}
	s.saveMu.RLock()
	active := s.savingBatch
	s.saveMu.RUnlock()
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		if active != "" && strings.EqualFold(strings.TrimRight(ent.Name(), "."), strings.TrimRight(active, ".")) {
			continue
		}
		removed += cleanDirStaleTmp(filepath.Join(bdir, ent.Name()), maxAge)
	}
	// 顺手清理上次异常退出遗留的异步回收目录 .trash。
	trashRoot := filepath.Join(dir, ".trash")
	if tEntries, err := os.ReadDir(trashRoot); err == nil {
		for _, te := range tEntries {
			_ = os.RemoveAll(filepath.Join(trashRoot, te.Name()))
		}
	}
	return removed
}
