package history

import (
	"bytes"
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

const largeBatchMetaFastBytes = 1024 * 1024 // 超过 1MB 的批次改名/星标走轻量 meta.json 覆写，避免重写几十 MB

func (s *Store) saveBatchLocked(b *Batch) error {
	b.Count = len(b.Flows)
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	dir := s.batchDir(b.ID)
	if err := atomicWrite(filepath.Join(dir, "batch.json"), data); err != nil {
		return err
	}
	// 全量 batch.json 已包含所有会话，移除已归并的增量日志，避免下次重复回放。
	_ = os.Remove(filepath.Join(dir, "flows.ndjson"))
	s.writeSidecarIndexes(b)
	s.statsAt = time.Time{}
	return nil
}

func isAutoSaveReason(reason string) bool {
	r := strings.TrimSpace(reason)
	return strings.EqualFold(r, "auto") || r == "自动保存"
}

// commitAutoDeltaLocked 供自动保存（reason=="auto"/"自动保存"）走增量追加提交：
// 只把本轮新增/变更会话追加写入 flows.ndjson + list.ndjson，并刷新几百字节 meta.json，
// 彻底避免每 30 秒整包重写几十 MB 的 batch.json 与 list.json。
func (s *Store) commitAutoDeltaLocked(b *Batch, delta []*proxy.Flow) error {
	dir := s.batchDir(b.ID)
	if len(delta) > 0 {
		var fBuf, lBuf bytes.Buffer
		fBuf.Grow(len(delta) * 1024)
		lBuf.Grow(len(delta) * 512)
		for _, fl := range delta {
			if fl == nil {
				continue
			}
			fb, err := json.Marshal(fl)
			if err != nil {
				return err
			}
			fBuf.Write(fb)
			fBuf.WriteByte('\n')

			lb, err := json.Marshal(stripFlowForList(fl))
			if err != nil {
				return err
			}
			lBuf.Write(lb)
			lBuf.WriteByte('\n')
		}
		if err := appendBytesSync(filepath.Join(dir, "flows.ndjson"), fBuf.Bytes()); err != nil {
			return err
		}
		if err := appendBytesSync(filepath.Join(dir, "list.ndjson"), lBuf.Bytes()); err != nil {
			return err
		}
	}
	bSz, bMod, _, ndSz, ndMod, _, _ := batchIndexSig(dir)
	_, _, hasListND := statOptional(filepath.Join(dir, "list.ndjson"))
	dm := batchMetaDisk{
		ID:                     b.ID,
		AppRunID:               b.AppRunID,
		StartedAt:              b.StartedAt,
		EndedAt:                b.EndedAt,
		Count:                  len(b.Flows),
		Reason:                 b.Reason,
		Star:                   b.Star,
		Name:                   b.Name,
		LegacySummary:          b.LegacySummary,
		BatchSize:              bSz,
		BatchModUnixNano:       bMod.UnixNano(),
		FlowsNdjsonSize:        ndSz,
		FlowsNdjsonModUnixNano: ndMod.UnixNano(),
		ListReady:              false, // 已有增量变更，旧 list.json 不再直接命中
		ListNdjsonReady:        hasListND,
		ListV2:                 hasListND,
	}
	s.writeMetaDiskFull(b.ID, dm)
	mSz, mMod, _ := statOptional(filepath.Join(dir, "meta.json"))
	b.Count = len(b.Flows)
	s.putMetaCache(b.ID, b, bSz, bMod, ndSz, ndMod, mSz, mMod)
	s.invalidateListCache(b.ID)
	s.statsAt = time.Time{}
	return nil
}

// Save 合并保存一次运行中的会话。已有批次按 flow.ID 原地更新，只补新增。
func (s *Store) Save(in SaveInput) (*Batch, SaveResult, error) {
	var res SaveResult
	appRunID := safeID(in.AppRunID)
	if appRunID == "_" || appRunID == "" {
		appRunID = "run-unknown"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dir == "" {
		return nil, res, errors.New("history dir empty")
	}
	dir := s.batchDir(appRunID)
	cleanDirStaleTmp(dir, staleTmpMaxAge)

	var b *Batch
	var index map[string]int
	_, _, hasBaseBatch := statOptional(filepath.Join(dir, "batch.json"))
	_, _, hasListND := statOptional(filepath.Join(dir, "list.ndjson"))

	// 命中内存热缓存且磁盘目录存在时，直接复用避免每 30 秒反复反序列化整份大 batch.json。
	if s.activeBatch != nil && s.activeBatch.id == appRunID && (hasBaseBatch || hasListND) {
		b = s.activeBatch.batch
		index = s.activeBatch.index
	} else {
		loaded, err := s.loadBatchLocked(appRunID)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, res, err
			}
			loaded = &Batch{ID: appRunID, AppRunID: in.AppRunID, StartedAt: in.StartedAt}
		}
		b = loaded
		if b.Flows == nil {
			b.Flows = make([]*proxy.Flow, 0, len(in.Flows))
		}
		index = make(map[string]int, len(b.Flows))
		for i, f := range b.Flows {
			if f != nil {
				index[f.ID] = i
			}
		}
		s.activeBatch = &activeBatchState{id: appRunID, batch: b, index: index}
	}

	if b.StartedAt == 0 {
		b.StartedAt = in.StartedAt
	}
	if b.StartedAt == 0 {
		b.StartedAt = nowMillis()
	}
	if in.Reason != "" {
		b.Reason = in.Reason
	}
	if end := nowMillis(); end > b.EndedAt {
		b.EndedAt = end
	}

	// 并行写盘：8 个 worker 并行写 per-flow 文件，批次索引仍在主协程按输入顺序更新。
	const saveWorkers = 8
	sums := make([]*proxy.Flow, len(in.Flows))
	valid := make([]bool, len(in.Flows))
	todo := make([]int, 0, len(in.Flows))
	for i, fi := range in.Flows {
		if fi.Flow == nil || strings.TrimSpace(fi.Flow.ID) == "" {
			continue
		}
		if j, ok := index[fi.Flow.ID]; ok {
			fdir := s.flowDir(b.ID, fi.Flow.ID)
			if st, err := os.Stat(filepath.Join(fdir, "flow.json")); err == nil && st.Size() > 0 {
				if !fi.Flow.IsWebSocket {
					res.Skipped++
					continue
				}
				// WebSocket 属于可变长连接：仅当已落盘终态（WSClosed=true）且消息快照与日志体积均未变化时才跳过，
				// 活跃中或刚关闭收尾的 WS 允许刷新 flow.json / ws.json / ws.bin 与批次索引。
				prev := b.Flows[j]
				wsUnchanged := prev != nil && prev.WSClosed && fi.Flow.WSClosed &&
					prev.TotalSize == fi.Flow.TotalSize && prev.DurationMs == fi.Flow.DurationMs
				if wsUnchanged && len(fi.WSJSON) > 0 {
					if wst, werr := os.Stat(filepath.Join(fdir, "ws.json")); werr != nil || wst.Size() != int64(len(fi.WSJSON)) {
						wsUnchanged = false
					}
				}
				if wsUnchanged && strings.TrimSpace(fi.WSLogPath) != "" {
					srcSt, sErr := os.Stat(fi.WSLogPath)
					dstSt, dErr := os.Stat(filepath.Join(fdir, "ws.bin"))
					if sErr == nil && (dErr != nil || srcSt.Size() != dstSt.Size()) {
						wsUnchanged = false
					}
				}
				if wsUnchanged {
					res.Skipped++
					continue
				}
			}
		}
		todo = append(todo, i)
	}
	workers := saveWorkers
	if n := len(todo); n < workers {
		workers = n
	}
	windowOpen := false
	closeWindow := func() {
		if !windowOpen {
			return
		}
		s.saveMu.Lock()
		s.savingBatch = ""
		s.saveMu.Unlock()
		windowOpen = false
	}
	defer closeWindow()
	if len(todo) > 0 {
		s.saveMu.Lock()
		s.savingBatch = appRunID
		s.saveMu.Unlock()
		windowOpen = true
		if s.saveWindowHook != nil {
			s.saveWindowHook(appRunID)
		}
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			defer func() {
				if rec := recover(); rec != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("history save worker panic: %v", rec)
					}
					errMu.Unlock()
				}
			}()
			for i := range jobs {
				fi := in.Flows[i]
				if fi.Flow == nil || strings.TrimSpace(fi.Flow.ID) == "" {
					continue
				}
				sum, err := s.writeFlowFiles(b.ID, fi)
				if err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
					continue
				}
				sums[i] = sum
				valid[i] = true
			}
		}()
	}
	for _, i := range todo {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if firstErr != nil {
		return nil, res, firstErr
	}
	delta := make([]*proxy.Flow, 0, len(todo))
	for i := range in.Flows {
		if !valid[i] {
			continue
		}
		sum := sums[i]
		if j, ok := index[sum.ID]; ok {
			b.Flows[j] = sum
			res.Updated++
		} else {
			index[sum.ID] = len(b.Flows)
			b.Flows = append(b.Flows, sum)
			res.Added++
		}
		delta = append(delta, sum)
	}
	res.Total = len(b.Flows)
	b.Count = res.Total
	closeWindow() // 索引提交前关窗：此后所有读都走 s.mu，必见完整新快照

	// 定时自动保存且本批已有基础索引时走增量追加，不再整包重写几十 MB batch.json / list.json。
	if isAutoSaveReason(in.Reason) && hasBaseBatch && hasListND {
		if err := s.commitAutoDeltaLocked(b, delta); err != nil {
			return nil, res, err
		}
		s.upsertBatchesIndex(b)
		return b, res, nil
	}
	if err := s.saveBatchLocked(b); err != nil {
		return nil, res, err
	}
	s.upsertBatchesIndex(b)
	return b, res, nil
}

// writeFlowFiles 把一条会话连同附属数据写进批次目录，返回放进批次索引的摘要。
func (s *Store) writeFlowFiles(batchID string, fi FlowInput) (*proxy.Flow, error) {
	f := fi.Flow
	fdir := s.flowDir(batchID, f.ID)
	if err := os.MkdirAll(fdir, 0o755); err != nil {
		return nil, err
	}
	// 存完整 Flow；RespBodyFile/ReqBodyFile 是抓包时的临时 spool 路径，不能带进历史
	// （正文另存为 resp.bin / req.bin，读取时由 flowLocked 重新指回来）。
	stored := *f
	stored.RespBodyFile = ""
	stored.ReqBodyFile = ""
	// 紧凑 JSON 落盘：内部存档文件无需缩进，减少批量自动保存时的临时缓冲分配与 GC 停顿。
	data, err := json.Marshal(&stored)
	if err != nil {
		return nil, err
	}
	if err := atomicWriteNoSync(filepath.Join(fdir, "flow.json"), data); err != nil {
		return nil, err
	}
	if strings.TrimSpace(fi.BodyPath) != "" {
		if _, statErr := os.Stat(fi.BodyPath); statErr == nil {
			if err := copyFile(filepath.Join(fdir, "resp.bin"), fi.BodyPath); err != nil {
				return nil, err
			}
		}
	}
	// 请求体完整归档：与响应同一套「复制整份 spool 文件」。
	if strings.TrimSpace(fi.ReqBodyPath) != "" {
		if _, statErr := os.Stat(fi.ReqBodyPath); statErr == nil {
			if err := copyFile(filepath.Join(fdir, "req.bin"), fi.ReqBodyPath); err != nil {
				return nil, err
			}
		}
	}
	// ws 消息日志整份归档：ws.json 里的 FileOff/FileLen 是日志内偏移，复制后仍然有效。
	if strings.TrimSpace(fi.WSLogPath) != "" {
		if _, statErr := os.Stat(fi.WSLogPath); statErr == nil {
			if err := copyFile(filepath.Join(fdir, "ws.bin"), fi.WSLogPath); err != nil {
				return nil, err
			}
		}
	}
	if len(fi.WSJSON) > 0 {
		if err := atomicWriteNoSync(filepath.Join(fdir, "ws.json"), fi.WSJSON); err != nil {
			return nil, err
		}
	}
	if len(fi.SSEJSON) > 0 {
		if err := atomicWriteNoSync(filepath.Join(fdir, "sse.json"), fi.SSEJSON); err != nil {
			return nil, err
		}
	}
	if len(fi.TCPJSON) > 0 {
		if err := atomicWriteNoSync(filepath.Join(fdir, "tcp.json"), fi.TCPJSON); err != nil {
			return nil, err
		}
	}
	// 批次索引里放「摘要+头」，正文不进索引；旧 spool 路径不能带进索引。
	sum := f.ArchiveSummary()
	return sum, nil
}

// DeleteFlow 删除批次内的一条会话；批次变空时整批删除。
func (s *Store) DeleteFlow(batchID, flowID string) (*Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropActiveBatchLocked(batchID)
	b, err := s.loadBatchLocked(batchID)
	if err != nil {
		return nil, err
	}
	kept := b.Flows[:0]
	found := false
	for _, f := range b.Flows {
		if f != nil && f.ID == flowID {
			found = true
			continue
		}
		kept = append(kept, f)
	}
	if !found {
		return b, nil
	}
	b.Flows = kept
	if err := os.RemoveAll(s.flowDir(batchID, flowID)); err != nil {
		return nil, err
	}
	if len(b.Flows) == 0 {
		s.invalidateMetaCache(batchID)
		s.invalidateListCache(batchID)
		s.statsAt = time.Time{}
		if err := os.RemoveAll(s.batchDir(batchID)); err != nil {
			return nil, err
		}
		s.removeBatchesIndex(batchID)
		return b, nil
	}
	if err := s.saveBatchLocked(b); err != nil {
		return nil, err
	}
	s.upsertBatchesIndex(b)
	return b, nil
}

// UpdateFlowMeta 更新某条会话的备注/高亮/已阅，并同步批次摘要。
func (s *Store) UpdateFlowMeta(batchID, flowID string, patch map[string]any) (*proxy.Flow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropActiveBatchLocked(batchID)
	b, err := s.loadBatchLocked(batchID)
	if err != nil {
		return nil, err
	}
	f, err := s.flowLocked(batchID, flowID)
	if err != nil {
		return nil, err
	}
	if v, ok := patch["highlight"].(string); ok {
		f.Highlight = v
	}
	if v, ok := patch["remark"].(string); ok {
		f.Remark = v
	}
	if v, ok := patch["read"].(bool); ok {
		f.Read = v
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := atomicWrite(filepath.Join(s.flowDir(batchID, flowID), "flow.json"), data); err != nil {
		return nil, err
	}
	for i, sf := range b.Flows {
		if sf != nil && sf.ID == flowID {
			sf.Highlight = f.Highlight
			sf.Remark = f.Remark
			sf.Read = f.Read
			b.Flows[i] = sf
		}
	}
	if err := s.saveBatchLocked(b); err != nil {
		return nil, err
	}
	return f, nil
}

// Clear 清空历史；keepStar=true 时保留星标批次。
func (s *Store) Clear(keepStar bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.listLiteLocked()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, b := range list {
		if keepStar && b.Star {
			continue
		}
		s.dropActiveBatchLocked(b.ID)
		s.invalidateMetaCache(b.ID)
		s.invalidateListCache(b.ID)
		if err := os.RemoveAll(s.batchDir(b.ID)); err != nil {
			return n, err
		}
		n++
	}
	s.statsAt = time.Time{}
	s.clearBatchesIndex(keepStar)
	return n, nil
}

// updateBatchHeaderFastLocked 在大文件批次改名/星标时优先走轻量 meta.json 覆写，
// 避免改一个星标就重新读写 80MB+ batch.json 与 list.json。
func (s *Store) updateBatchHeaderFastLocked(batchID string, mutate func(b *Batch)) (*Batch, error) {
	dir := s.batchDir(batchID)
	bSz, bMod, bOk, ndSz, ndMod, mSz, _ := batchIndexSig(dir)
	if !bOk && ndSz == 0 {
		return nil, os.ErrNotExist
	}
	if bSz >= largeBatchMetaFastBytes {
		meta, err := s.loadBatchMetaLocked(batchID)
		if err != nil {
			return nil, err
		}
		cp := *meta
		mutate(&cp)
		var dm batchMetaDisk
		if mSz > 0 {
			if raw, rerr := os.ReadFile(filepath.Join(dir, "meta.json")); rerr == nil {
				_ = json.Unmarshal(raw, &dm)
			}
		}
		dm.ID = cp.ID
		dm.AppRunID = cp.AppRunID
		dm.StartedAt = cp.StartedAt
		dm.EndedAt = cp.EndedAt
		dm.Count = cp.Count
		dm.Reason = cp.Reason
		dm.Star = cp.Star
		dm.Name = cp.Name
		dm.LegacySummary = cp.LegacySummary
		dm.BatchSize = bSz
		dm.BatchModUnixNano = bMod.UnixNano()
		dm.FlowsNdjsonSize = ndSz
		dm.FlowsNdjsonModUnixNano = ndMod.UnixNano()
		dm.MetaOverride = true
		s.writeMetaDiskFull(batchID, dm)
		mSz2, mMod2, _ := statOptional(filepath.Join(dir, "meta.json"))
		s.putMetaCache(batchID, &cp, bSz, bMod, ndSz, ndMod, mSz2, mMod2)
		if s.activeBatch != nil && s.activeBatch.id == batchID {
			mutate(s.activeBatch.batch)
		}
		s.invalidateListCache(batchID)
		return &cp, nil
	}
	s.dropActiveBatchLocked(batchID)
	b, err := s.loadBatchLocked(batchID)
	if err != nil {
		return nil, err
	}
	mutate(b)
	if err := s.saveBatchLocked(b); err != nil {
		return nil, err
	}
	return b, nil
}

// Rename 修改批次显示名。
func (s *Store) Rename(batchID, name string) (*Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	trimmed := strings.TrimSpace(name)
	b, err := s.updateBatchHeaderFastLocked(batchID, func(b *Batch) {
		b.Name = trimmed
	})
	if err == nil && b != nil {
		s.upsertBatchesIndex(b)
	}
	return b, err
}

// Star 修改星标状态。
func (s *Store) Star(batchID string, star bool) (*Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.updateBatchHeaderFastLocked(batchID, func(b *Batch) {
		b.Star = star
	})
	if err == nil && b != nil {
		s.upsertBatchesIndex(b)
	}
	return b, err
}
