package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"qing/core/internal/proxy"
	"sort"
	"strconv"
	"time"
)

const (
	listCacheLimit = 2
	// ndjsonScannerMax 放大行扫描上限，避免单条超长 URL/Notes 摘要被 bufio.Scanner 默认 64KB 截断。
	ndjsonScannerMax    = 8 * 1024 * 1024
	batchesIndexVersion = 1
)

type batchIndexEntry struct {
	ID            string `json:"id"`
	AppRunID      string `json:"appRunId,omitempty"`
	StartedAt     int64  `json:"startedAt"`
	EndedAt       int64  `json:"endedAt,omitempty"`
	Count         int    `json:"count"`
	Reason        string `json:"reason,omitempty"`
	Star          bool   `json:"star,omitempty"`
	Name          string `json:"name,omitempty"`
	LegacySummary bool   `json:"legacySummary,omitempty"`
}

type batchesIndexDisk struct {
	Version int               `json:"version"`
	Batches []batchIndexEntry `json:"batches"`
}

func batchToIndexEntry(b *Batch) batchIndexEntry {
	cnt := b.Count
	if cnt == 0 && len(b.Flows) > 0 {
		cnt = len(b.Flows)
	}
	return batchIndexEntry{
		ID:            b.ID,
		AppRunID:      b.AppRunID,
		StartedAt:     b.StartedAt,
		EndedAt:       b.EndedAt,
		Count:         cnt,
		Reason:        b.Reason,
		Star:          b.Star,
		Name:          b.Name,
		LegacySummary: b.LegacySummary,
	}
}

func indexEntryToBatch(e batchIndexEntry) *Batch {
	return &Batch{
		ID:            e.ID,
		AppRunID:      e.AppRunID,
		StartedAt:     e.StartedAt,
		EndedAt:       e.EndedAt,
		Count:         e.Count,
		Reason:        e.Reason,
		Star:          e.Star,
		Name:          e.Name,
		LegacySummary: e.LegacySummary,
	}
}

func sortBatchesDesc(list []*Batch) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].StartedAt == list[j].StartedAt {
			return list[i].ID > list[j].ID
		}
		return list[i].StartedAt > list[j].StartedAt
	})
}

func (s *Store) readBatchesIndexLocked() ([]*Batch, bool) {
	p := s.batchesIndexPath()
	if p == "" {
		return nil, false
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var disk batchesIndexDisk
	if err := json.Unmarshal(raw, &disk); err != nil || disk.Version != batchesIndexVersion {
		return nil, false
	}
	out := make([]*Batch, 0, len(disk.Batches))
	for _, e := range disk.Batches {
		if e.ID == "" {
			continue
		}
		out = append(out, indexEntryToBatch(e))
	}
	sortBatchesDesc(out)
	return out, true
}

func (s *Store) writeBatchesIndexLocked(list []*Batch) {
	p := s.batchesIndexPath()
	if p == "" {
		return
	}
	cp := make([]*Batch, 0, len(list))
	for _, b := range list {
		if b != nil && b.ID != "" {
			cp = append(cp, b)
		}
	}
	sortBatchesDesc(cp)
	entries := make([]batchIndexEntry, 0, len(cp))
	for _, b := range cp {
		entries = append(entries, batchToIndexEntry(b))
	}
	raw, err := json.Marshal(batchesIndexDisk{Version: batchesIndexVersion, Batches: entries})
	if err != nil {
		return
	}
	_ = atomicWriteNoSync(p, raw)
}

func (s *Store) readBatchesIndex() ([]*Batch, bool) {
	s.indexFileMu.Lock()
	defer s.indexFileMu.Unlock()
	return s.readBatchesIndexLocked()
}

func (s *Store) writeBatchesIndex(list []*Batch) {
	s.indexFileMu.Lock()
	defer s.indexFileMu.Unlock()
	s.writeBatchesIndexLocked(list)
}

// upsertBatchesIndex 仅在总清单已存在时增量更新，避免冷库未建完整索引前写出残缺清单。
func (s *Store) upsertBatchesIndex(batches ...*Batch) {
	if len(batches) == 0 {
		return
	}
	s.indexFileMu.Lock()
	defer s.indexFileMu.Unlock()
	cur, ok := s.readBatchesIndexLocked()
	if !ok {
		return
	}
	byID := make(map[string]int, len(cur))
	for i, b := range cur {
		byID[b.ID] = i
	}
	for _, b := range batches {
		if b == nil || b.ID == "" {
			continue
		}
		entry := indexEntryToBatch(batchToIndexEntry(b))
		if idx, exists := byID[b.ID]; exists {
			cur[idx] = entry
		} else {
			byID[b.ID] = len(cur)
			cur = append(cur, entry)
		}
	}
	s.writeBatchesIndexLocked(cur)
}

func (s *Store) removeBatchesIndex(ids ...string) {
	if len(ids) == 0 {
		return
	}
	s.indexFileMu.Lock()
	defer s.indexFileMu.Unlock()
	cur, ok := s.readBatchesIndexLocked()
	if !ok {
		return
	}
	drop := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			drop[id] = struct{}{}
		}
	}
	kept := cur[:0]
	for _, b := range cur {
		if _, gone := drop[b.ID]; !gone {
			kept = append(kept, b)
		}
	}
	s.writeBatchesIndexLocked(kept)
}

func (s *Store) clearBatchesIndex(keepStar bool) {
	s.indexFileMu.Lock()
	defer s.indexFileMu.Unlock()
	if !keepStar {
		s.writeBatchesIndexLocked(nil)
		return
	}
	cur, ok := s.readBatchesIndexLocked()
	if !ok {
		return
	}
	kept := cur[:0]
	for _, b := range cur {
		if b.Star {
			kept = append(kept, b)
		}
	}
	s.writeBatchesIndexLocked(kept)
}

func statOptional(path string) (int64, time.Time, bool) {
	st, err := os.Stat(path)
	if err != nil {
		return 0, time.Time{}, false
	}
	return st.Size(), st.ModTime(), true
}

func batchIndexSig(dir string) (bSz int64, bMod time.Time, bOk bool, nSz int64, nMod time.Time, mSz int64, mMod time.Time) {
	bSz, bMod, bOk = statOptional(filepath.Join(dir, "batch.json"))
	nSz, nMod, _ = statOptional(filepath.Join(dir, "flows.ndjson"))
	mSz, mMod, _ = statOptional(filepath.Join(dir, "meta.json"))
	return
}

func (s *Store) invalidateListCache(batchID string) {
	s.listCacheMu.Lock()
	for i, e := range s.listCache {
		if e.batchID == batchID {
			s.listCache = append(s.listCache[:i], s.listCache[i+1:]...)
			break
		}
	}
	s.listCacheMu.Unlock()
}

func (s *Store) invalidateMetaCache(batchID string) {
	s.metaMu.Lock()
	delete(s.metaCache, batchID)
	s.metaMu.Unlock()
}

func (s *Store) dropActiveBatchLocked(batchID string) {
	if s.activeBatch != nil && (batchID == "" || s.activeBatch.id == batchID) {
		s.activeBatch = nil
	}
}

// replayFlowsNDJSON 把增量追加的 flows.ndjson 合并到批次的 Flows 切片中（同 ID 覆盖最新）。
func replayFlowsNDJSON(path string, b *Batch) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	idx := make(map[string]int, len(b.Flows))
	for i, fl := range b.Flows {
		if fl != nil && fl.ID != "" {
			idx[fl.ID] = i
		}
	}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), ndjsonScannerMax)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var fl proxy.Flow
		if err := json.Unmarshal(line, &fl); err != nil || fl.ID == "" {
			continue
		}
		cp := fl
		if j, ok := idx[cp.ID]; ok {
			b.Flows[j] = &cp
		} else {
			idx[cp.ID] = len(b.Flows)
			b.Flows = append(b.Flows, &cp)
		}
	}
	return sc.Err()
}

func (s *Store) loadBatchLocked(batchID string) (*Batch, error) {
	dir := s.batchDir(batchID)
	p := filepath.Join(dir, "batch.json")
	var b Batch
	hasBase := false
	if data, err := os.ReadFile(p); err == nil {
		if err := json.Unmarshal(data, &b); err != nil {
			return nil, err
		}
		hasBase = true
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	ndPath := filepath.Join(dir, "flows.ndjson")
	hasND := false
	if st, err := os.Stat(ndPath); err == nil && st.Size() > 0 {
		hasND = true
	}
	if !hasBase && !hasND {
		return nil, os.ErrNotExist
	}
	if hasND {
		if err := replayFlowsNDJSON(ndPath, &b); err != nil {
			return nil, err
		}
	}
	if mdata, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
		var dm batchMetaDisk
		if json.Unmarshal(mdata, &dm) == nil {
			if !hasBase {
				b.ID = dm.ID
				b.AppRunID = dm.AppRunID
				b.StartedAt = dm.StartedAt
				b.EndedAt = dm.EndedAt
				b.Reason = dm.Reason
				b.Star = dm.Star
				b.Name = dm.Name
				b.LegacySummary = dm.LegacySummary
			} else {
				if dm.EndedAt > b.EndedAt {
					b.EndedAt = dm.EndedAt
				}
				if dm.MetaOverride {
					b.Name = dm.Name
					b.Star = dm.Star
				}
			}
		}
	}
	if b.ID == "" {
		b.ID = batchID
	}
	b.Count = len(b.Flows)
	return &b, nil
}

type batchMetaDisk struct {
	ID                     string `json:"id"`
	AppRunID               string `json:"appRunId,omitempty"`
	StartedAt              int64  `json:"startedAt"`
	EndedAt                int64  `json:"endedAt"`
	Count                  int    `json:"count"`
	Reason                 string `json:"reason,omitempty"`
	Star                   bool   `json:"star,omitempty"`
	Name                   string `json:"name,omitempty"`
	LegacySummary          bool   `json:"legacySummary,omitempty"`
	BatchSize              int64  `json:"batchSize"`
	BatchModUnixNano       int64  `json:"batchModUnixNano"`
	FlowsNdjsonSize        int64  `json:"flowsNdjsonSize,omitempty"`
	FlowsNdjsonModUnixNano int64  `json:"flowsNdjsonModUnixNano,omitempty"`
	ListReady              bool   `json:"listReady,omitempty"`
	ListNdjsonReady        bool   `json:"listNdjsonReady,omitempty"`
	ListV2                 bool   `json:"listV2,omitempty"`
	DirBytes               int64  `json:"dirBytes,omitempty"`
	MetaOverride           bool   `json:"metaOverride,omitempty"`
}

// stripFlowForList 剥离列表与本地筛选不使用的详情重字段，减小 list.json / list.ndjson 体积与解析开销。
// 注意保留 InterceptorHits 与 Notes（列表行图标与标记依赖它们）。
func stripFlowForList(f *proxy.Flow) *proxy.Flow {
	if f == nil {
		return nil
	}
	cp := *f
	cp.ReqHeaders = nil
	cp.RespHeaders = nil
	cp.ReqTrailers = nil
	cp.RespTrailers = nil
	cp.EarlyHints = nil
	cp.TLS = nil
	cp.ReqBody = ""
	cp.ReqBodyRawB64 = ""
	cp.ReqBodyBase64 = ""
	cp.RespBody = ""
	cp.RespBodyBase64 = ""
	return &cp
}

func buildListJSON(b *Batch) ([]byte, error) {
	lite := Batch{
		ID:            b.ID,
		AppRunID:      b.AppRunID,
		StartedAt:     b.StartedAt,
		EndedAt:       b.EndedAt,
		Count:         b.Count,
		Reason:        b.Reason,
		Star:          b.Star,
		Name:          b.Name,
		LegacySummary: b.LegacySummary,
		Flows:         make([]*proxy.Flow, len(b.Flows)),
	}
	for i, f := range b.Flows {
		lite.Flows[i] = stripFlowForList(f)
	}
	return json.Marshal(&lite)
}

func buildListNDJSON(b *Batch) ([]byte, error) {
	var buf bytes.Buffer
	buf.Grow(len(b.Flows) * 640)
	for _, f := range b.Flows {
		if f == nil {
			continue
		}
		line, err := json.Marshal(stripFlowForList(f))
		if err != nil {
			return nil, err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

func (s *Store) writeMetaDiskFull(batchID string, dm batchMetaDisk) {
	if dm.ID == "" {
		dm.ID = batchID
	}
	if data, err := json.Marshal(&dm); err == nil {
		_ = atomicWrite(filepath.Join(s.batchDir(batchID), "meta.json"), data)
	}
}

func (s *Store) writeMetaDisk(batchID string, b *Batch, batchSize int64, batchMod time.Time, listReady bool) {
	dir := s.batchDir(batchID)
	ndSz, ndMod, _ := statOptional(filepath.Join(dir, "flows.ndjson"))
	_, _, hasListND := statOptional(filepath.Join(dir, "list.ndjson"))
	dm := batchMetaDisk{
		ID:                     b.ID,
		AppRunID:               b.AppRunID,
		StartedAt:              b.StartedAt,
		EndedAt:                b.EndedAt,
		Count:                  b.Count,
		Reason:                 b.Reason,
		Star:                   b.Star,
		Name:                   b.Name,
		LegacySummary:          b.LegacySummary,
		BatchSize:              batchSize,
		BatchModUnixNano:       batchMod.UnixNano(),
		FlowsNdjsonSize:        ndSz,
		FlowsNdjsonModUnixNano: ndMod.UnixNano(),
		ListReady:              listReady,
		ListNdjsonReady:        hasListND,
		ListV2:                 listReady || hasListND,
	}
	s.writeMetaDiskFull(batchID, dm)
}

func (s *Store) writeSidecarIndexes(b *Batch) {
	if b == nil || b.ID == "" {
		return
	}
	dir := s.batchDir(b.ID)
	batchPath := filepath.Join(dir, "batch.json")
	st, err := os.Stat(batchPath)
	if err != nil {
		return
	}
	listReady := false
	if listData, err := buildListJSON(b); err == nil {
		if atomicWrite(filepath.Join(dir, "list.json"), listData) == nil {
			listReady = true
		}
	}
	listNDReady := false
	if ndData, err := buildListNDJSON(b); err == nil {
		if atomicWrite(filepath.Join(dir, "list.ndjson"), ndData) == nil {
			listNDReady = true
		}
	}
	ndSz, ndMod, _ := statOptional(filepath.Join(dir, "flows.ndjson"))
	dm := batchMetaDisk{
		ID:                     b.ID,
		AppRunID:               b.AppRunID,
		StartedAt:              b.StartedAt,
		EndedAt:                b.EndedAt,
		Count:                  b.Count,
		Reason:                 b.Reason,
		Star:                   b.Star,
		Name:                   b.Name,
		LegacySummary:          b.LegacySummary,
		BatchSize:              st.Size(),
		BatchModUnixNano:       st.ModTime().UnixNano(),
		FlowsNdjsonSize:        ndSz,
		FlowsNdjsonModUnixNano: ndMod.UnixNano(),
		ListReady:              listReady,
		ListNdjsonReady:        listNDReady,
		ListV2:                 listReady || listNDReady,
	}
	s.writeMetaDiskFull(b.ID, dm)
	mSz, mMod, _ := statOptional(filepath.Join(dir, "meta.json"))
	s.putMetaCache(b.ID, b, st.Size(), st.ModTime(), ndSz, ndMod, mSz, mMod)
	s.invalidateListCache(b.ID)
}

func (s *Store) putMetaCache(batchID string, b *Batch, bSz int64, bMod time.Time, ndSz int64, ndMod time.Time, mSz int64, mMod time.Time) {
	metaCopy := &Batch{
		ID:            b.ID,
		AppRunID:      b.AppRunID,
		StartedAt:     b.StartedAt,
		EndedAt:       b.EndedAt,
		Count:         b.Count,
		Reason:        b.Reason,
		Star:          b.Star,
		Name:          b.Name,
		LegacySummary: b.LegacySummary,
	}
	s.metaMu.Lock()
	if s.metaCache == nil {
		s.metaCache = make(map[string]metaEntry, 8)
	}
	s.metaCache[batchID] = metaEntry{
		batchSize: bSz, batchMod: bMod,
		ndjsonSize: ndSz, ndjsonMod: ndMod,
		metaSize: mSz, metaMod: mMod,
		b: metaCopy,
	}
	s.metaMu.Unlock()
}

// List 返回所有批次（按开始时间倒序）。
func (s *Store) List() ([]*Batch, error) {
	defer s.readLockAll()()
	return s.listLocked()
}

func (s *Store) listLocked() ([]*Batch, error) {
	entries, err := os.ReadDir(s.batchesDir())
	if err != nil {
		if os.IsNotExist(err) {
			return []*Batch{}, nil
		}
		return nil, err
	}
	out := make([]*Batch, 0, len(entries))
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		b, err := s.loadBatchLocked(ent.Name())
		if err != nil {
			continue // 坏目录不影响其它批次
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAt == out[j].StartedAt {
			return out[i].ID > out[j].ID
		}
		return out[i].StartedAt > out[j].StartedAt
	})
	return out, nil
}

// ListLite 返回批次元信息（不含会话明细），供「历史列表」、统计与过期清理复用。
func (s *Store) ListLite() ([]*Batch, error) {
	defer s.readLockAll()()
	return s.listLiteLocked()
}

func (s *Store) listLiteLocked() ([]*Batch, error) {
	if cached, ok := s.readBatchesIndex(); ok {
		return cached, nil
	}
	entries, err := os.ReadDir(s.batchesDir())
	if err != nil {
		if os.IsNotExist(err) {
			return []*Batch{}, nil
		}
		return nil, err
	}
	out := make([]*Batch, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		b, err := s.loadBatchMetaLocked(ent.Name())
		if err != nil {
			continue // 坏目录不影响其它批次
		}
		seen[ent.Name()] = struct{}{}
		out = append(out, b)
	}
	// 清掉已被删除批次的缓存项（只增不减会一直占着内存）。
	s.metaMu.Lock()
	for k := range s.metaCache {
		if _, ok := seen[k]; !ok {
			delete(s.metaCache, k)
		}
	}
	s.metaMu.Unlock()
	sortBatchesDesc(out)
	s.writeBatchesIndex(out)
	return out, nil
}

// loadBatchMetaLocked 优先读内存 metaCache 与磁盘 meta.json（几百字节）；
// 仅在缺失或底层索引指纹变更时回退解析，避免重启后首次打开历史把几百 MB 全读一遍。
func (s *Store) loadBatchMetaLocked(batchID string) (*Batch, error) {
	dir := s.batchDir(batchID)
	bSz, bMod, bOk, ndSz, ndMod, mSz, mMod := batchIndexSig(dir)
	if !bOk && ndSz == 0 {
		return nil, os.ErrNotExist
	}
	s.metaMu.Lock()
	if s.metaCache == nil {
		s.metaCache = make(map[string]metaEntry, 8)
	}
	if e, ok := s.metaCache[batchID]; ok &&
		e.batchSize == bSz && e.batchMod.Equal(bMod) &&
		e.ndjsonSize == ndSz && e.ndjsonMod.Equal(ndMod) &&
		e.metaSize == mSz && e.metaMod.Equal(mMod) {
		b := e.b
		s.metaMu.Unlock()
		return b, nil
	}
	s.metaMu.Unlock()

	if mSz > 0 {
		if mdata, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
			var dm batchMetaDisk
			if json.Unmarshal(mdata, &dm) == nil &&
				dm.BatchSize == bSz &&
				dm.BatchModUnixNano == bMod.UnixNano() &&
				dm.FlowsNdjsonSize == ndSz &&
				dm.FlowsNdjsonModUnixNano == ndMod.UnixNano() {
				b := &Batch{
					ID: dm.ID, AppRunID: dm.AppRunID, StartedAt: dm.StartedAt, EndedAt: dm.EndedAt,
					Count: dm.Count, Reason: dm.Reason, Star: dm.Star, Name: dm.Name, LegacySummary: dm.LegacySummary,
				}
				if b.ID == "" {
					b.ID = batchID
				}
				s.putMetaCache(batchID, b, bSz, bMod, ndSz, ndMod, mSz, mMod)
				return b, nil
			}
		}
	}

	if ndSz > 0 {
		// 存在增量日志但 meta.json 缺失或过期：回放加载一次并回写 meta.json 恢复一致性。
		b, err := s.loadBatchLocked(batchID)
		if err != nil {
			return nil, err
		}
		s.writeMetaDisk(batchID, b, bSz, bMod, false)
		mSz2, mMod2, _ := statOptional(filepath.Join(dir, "meta.json"))
		s.putMetaCache(batchID, b, bSz, bMod, ndSz, ndMod, mSz2, mMod2)
		return &Batch{
			ID: b.ID, AppRunID: b.AppRunID, StartedAt: b.StartedAt, EndedAt: b.EndedAt,
			Count: b.Count, Reason: b.Reason, Star: b.Star, Name: b.Name, LegacySummary: b.LegacySummary,
		}, nil
	}

	data, err := os.ReadFile(filepath.Join(dir, "batch.json"))
	if err != nil {
		return nil, err
	}
	var m struct {
		ID            string          `json:"id"`
		AppRunID      string          `json:"appRunId"`
		StartedAt     int64           `json:"startedAt"`
		EndedAt       int64           `json:"endedAt"`
		Count         int             `json:"count"`
		Reason        string          `json:"reason"`
		Star          bool            `json:"star"`
		Name          string          `json:"name"`
		LegacySummary bool            `json:"legacySummary"`
		Flows         json.RawMessage `json:"flows"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	b := &Batch{
		ID: m.ID, AppRunID: m.AppRunID, StartedAt: m.StartedAt, EndedAt: m.EndedAt,
		Count: m.Count, Reason: m.Reason, Star: m.Star, Name: m.Name, LegacySummary: m.LegacySummary,
	}
	if b.ID == "" {
		b.ID = batchID
	}
	s.writeMetaDisk(batchID, b, bSz, bMod, false)
	mSz2, mMod2, _ := statOptional(filepath.Join(dir, "meta.json"))
	s.putMetaCache(batchID, b, bSz, bMod, ndSz, ndMod, mSz2, mMod2)
	return b, nil
}

// Batch 读取单个批次。
func (s *Store) Batch(batchID string) (*Batch, error) {
	defer s.readLock(batchID)()
	return s.loadBatchLocked(batchID)
}

// extractFlowIDRaw 快速提取单行 JSON 顶层的 "id" 字符串值，避免对数万行逐条触发反射 json.Unmarshal。
// 遇到含转义字符或非常规布局时自动回退标准 json.Unmarshal 保证 100% 语义等价。
var idKeyPrefix = []byte(`{"id":"`)

func extractFlowIDRaw(line []byte) string {
	if bytes.HasPrefix(line, idKeyPrefix) {
		rest := line[len(idKeyPrefix):]
		for i := 0; i < len(rest); i++ {
			c := rest[i]
			if c == '"' {
				return string(rest[:i])
			}
			if c == '\\' {
				break
			}
		}
	}
	var head struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(line, &head) == nil {
		return head.ID
	}
	return ""
}

func parseListNDJSONLines(path string) ([][]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	lines := make([][]byte, 0, 256)
	pos := make(map[string]int, 256)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), ndjsonScannerMax)
	for sc.Scan() {
		raw := bytes.TrimSpace(sc.Bytes())
		if len(raw) == 0 {
			continue
		}
		cp := make([]byte, len(raw))
		copy(cp, raw)
		id := extractFlowIDRaw(cp)
		if id != "" {
			if j, ok := pos[id]; ok {
				lines[j] = cp
				continue
			}
			pos[id] = len(lines)
		}
		lines = append(lines, cp)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func (s *Store) loadListPageEntryLocked(batchID string) (*listPageCacheEntry, error) {
	dir := s.batchDir(batchID)
	bSz, bMod, bOk, ndSz, ndMod, mSz, mMod := batchIndexSig(dir)
	if !bOk && ndSz == 0 {
		return nil, os.ErrNotExist
	}
	lndSz, lndMod, lndOk := statOptional(filepath.Join(dir, "list.ndjson"))
	sig := fmt.Sprintf("%d:%d|%d:%d|%d:%d|%d:%d",
		bSz, bMod.UnixNano(), ndSz, ndMod.UnixNano(), mSz, mMod.UnixNano(), lndSz, lndMod.UnixNano())

	s.listCacheMu.Lock()
	for _, e := range s.listCache {
		if e.batchID == batchID && e.sig == sig {
			e.touchedAt = timeNow()
			s.listCacheMu.Unlock()
			return e, nil
		}
	}
	s.listCacheMu.Unlock()

	// 检查 list.ndjson 是否与当前索引版本同步（ListV2 + 指纹一致）。
	var dm batchMetaDisk
	metaValid := false
	if mSz > 0 {
		if mdata, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil && json.Unmarshal(mdata, &dm) == nil {
			metaValid = dm.BatchSize == bSz && dm.BatchModUnixNano == bMod.UnixNano() &&
				dm.FlowsNdjsonSize == ndSz && dm.FlowsNdjsonModUnixNano == ndMod.UnixNano()
		}
	}

	var meta Batch
	var lines [][]byte
	if metaValid && dm.ListNdjsonReady && dm.ListV2 && lndOk {
		parsed, err := parseListNDJSONLines(filepath.Join(dir, "list.ndjson"))
		if err == nil {
			lines = parsed
			meta = Batch{
				ID: dm.ID, AppRunID: dm.AppRunID, StartedAt: dm.StartedAt, EndedAt: dm.EndedAt,
				Count: len(lines), Reason: dm.Reason, Star: dm.Star, Name: dm.Name, LegacySummary: dm.LegacySummary,
			}
			if meta.ID == "" {
				meta.ID = batchID
			}
		}
	}

	if lines == nil {
		// 首次访问存量旧批次（缺 list.ndjson 或未升级 V2）：读批次构造瘦身 list.ndjson 并落盘缓存。
		b, err := s.loadBatchLocked(batchID)
		if err != nil {
			return nil, err
		}
		lines = make([][]byte, 0, len(b.Flows))
		var ndBuf bytes.Buffer
		ndBuf.Grow(len(b.Flows) * 640)
		for _, fl := range b.Flows {
			if fl == nil {
				continue
			}
			raw, err := json.Marshal(stripFlowForList(fl))
			if err != nil {
				return nil, err
			}
			lines = append(lines, raw)
			ndBuf.Write(raw)
			ndBuf.WriteByte('\n')
		}
		meta = Batch{
			ID: b.ID, AppRunID: b.AppRunID, StartedAt: b.StartedAt, EndedAt: b.EndedAt,
			Count: len(lines), Reason: b.Reason, Star: b.Star, Name: b.Name, LegacySummary: b.LegacySummary,
		}
		listNDReady := atomicWrite(filepath.Join(dir, "list.ndjson"), ndBuf.Bytes()) == nil
		listReady := dm.ListReady && dm.ListV2
		if !listReady {
			if rawList, err := assembleBatchListJSON(meta, lines, 0, len(lines), false, false); err == nil {
				if atomicWrite(filepath.Join(dir, "list.json"), rawList) == nil {
					listReady = true
				}
			}
		}
		newDM := batchMetaDisk{
			ID: meta.ID, AppRunID: meta.AppRunID, StartedAt: meta.StartedAt, EndedAt: meta.EndedAt,
			Count: meta.Count, Reason: meta.Reason, Star: meta.Star, Name: meta.Name, LegacySummary: meta.LegacySummary,
			BatchSize: bSz, BatchModUnixNano: bMod.UnixNano(),
			FlowsNdjsonSize: ndSz, FlowsNdjsonModUnixNano: ndMod.UnixNano(),
			ListReady: listReady, ListNdjsonReady: listNDReady, ListV2: true,
			DirBytes: dm.DirBytes, MetaOverride: dm.MetaOverride,
		}
		s.writeMetaDiskFull(batchID, newDM)
		mSz2, mMod2, _ := statOptional(filepath.Join(dir, "meta.json"))
		lndSz2, lndMod2, _ := statOptional(filepath.Join(dir, "list.ndjson"))
		s.putMetaCache(batchID, &meta, bSz, bMod, ndSz, ndMod, mSz2, mMod2)
		sig = fmt.Sprintf("%d:%d|%d:%d|%d:%d|%d:%d",
			bSz, bMod.UnixNano(), ndSz, ndMod.UnixNano(), mSz2, mMod2.UnixNano(), lndSz2, lndMod2.UnixNano())
	}

	entry := &listPageCacheEntry{
		batchID:   batchID,
		sig:       sig,
		meta:      meta,
		lines:     lines,
		touchedAt: timeNow(),
	}
	s.listCacheMu.Lock()
	replaced := false
	for i, e := range s.listCache {
		if e.batchID == batchID {
			s.listCache[i] = entry
			replaced = true
			break
		}
	}
	if !replaced {
		if len(s.listCache) >= listCacheLimit {
			// 淘汰最久未访问的一批，控制缓存内存上限。
			oldest := 0
			for i := 1; i < len(s.listCache); i++ {
				if s.listCache[i].touchedAt.Before(s.listCache[oldest].touchedAt) {
					oldest = i
				}
			}
			s.listCache = append(s.listCache[:oldest], s.listCache[oldest+1:]...)
		}
		s.listCache = append(s.listCache, entry)
	}
	s.listCacheMu.Unlock()
	return entry, nil
}

// assembleBatchListJSON 直接用已编码的单行 JSON 切片拼接批次响应，避免二次 Unmarshal/Marshal。
func assembleBatchListJSON(meta Batch, lines [][]byte, offset, limit int, desc bool, includePaging bool) ([]byte, error) {
	total := len(lines)
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	hasMore := end < total

	var buf bytes.Buffer
	est := 256
	for i := offset; i < end; i++ {
		idx := i
		if desc {
			idx = total - 1 - i
		}
		est += len(lines[idx]) + 1
	}
	buf.Grow(est)
	buf.WriteString(`{"id":`)
	idB, _ := json.Marshal(meta.ID)
	buf.Write(idB)
	if meta.AppRunID != "" {
		buf.WriteString(`,"appRunId":`)
		v, _ := json.Marshal(meta.AppRunID)
		buf.Write(v)
	}
	buf.WriteString(`,"startedAt":`)
	buf.WriteString(strconv.FormatInt(meta.StartedAt, 10))
	buf.WriteString(`,"endedAt":`)
	buf.WriteString(strconv.FormatInt(meta.EndedAt, 10))
	buf.WriteString(`,"count":`)
	buf.WriteString(strconv.Itoa(total))
	if meta.Reason != "" {
		buf.WriteString(`,"reason":`)
		v, _ := json.Marshal(meta.Reason)
		buf.Write(v)
	}
	if meta.Star {
		buf.WriteString(`,"star":true`)
	}
	if meta.Name != "" {
		buf.WriteString(`,"name":`)
		v, _ := json.Marshal(meta.Name)
		buf.Write(v)
	}
	if meta.LegacySummary {
		buf.WriteString(`,"legacySummary":true`)
	}
	if includePaging {
		buf.WriteString(`,"total":`)
		buf.WriteString(strconv.Itoa(total))
		buf.WriteString(`,"offset":`)
		buf.WriteString(strconv.Itoa(offset))
		buf.WriteString(`,"limit":`)
		buf.WriteString(strconv.Itoa(end - offset))
		if hasMore {
			buf.WriteString(`,"hasMore":true`)
		} else {
			buf.WriteString(`,"hasMore":false`)
		}
	}
	buf.WriteString(`,"flows":[`)
	for i := offset; i < end; i++ {
		if i > offset {
			buf.WriteByte(',')
		}
		idx := i
		if desc {
			idx = total - 1 - i
		}
		buf.Write(lines[idx])
	}
	buf.WriteString(`]}`)
	return buf.Bytes(), nil
}

// BatchListPageRaw 返回批次的瘦身会话列表切片（用于前端首屏秒开 + 后台分块补齐）。
func (s *Store) BatchListPageRaw(batchID string, offset, limit int, desc bool) ([]byte, error) {
	defer s.readLock(batchID)()
	entry, err := s.loadListPageEntryLocked(batchID)
	if err != nil {
		return nil, err
	}
	return assembleBatchListJSON(entry.meta, entry.lines, offset, limit, desc, true)
}

// BatchLiteRaw 返回剥离了重字段的完整轻量批次 JSON 字节。
// 命中有效 V2 list.json 时直接返回；否则经由瘦身索引生成并落盘复用。
func (s *Store) BatchLiteRaw(batchID string) ([]byte, error) {
	defer s.readLock(batchID)()
	dir := s.batchDir(batchID)
	bSz, bMod, bOk, ndSz, ndMod, mSz, _ := batchIndexSig(dir)
	if !bOk && ndSz == 0 {
		return nil, os.ErrNotExist
	}
	if mSz > 0 {
		if mdata, err := os.ReadFile(filepath.Join(dir, "meta.json")); err == nil {
			var dm batchMetaDisk
			if json.Unmarshal(mdata, &dm) == nil &&
				dm.ListReady && dm.ListV2 &&
				dm.BatchSize == bSz &&
				dm.BatchModUnixNano == bMod.UnixNano() &&
				dm.FlowsNdjsonSize == ndSz &&
				dm.FlowsNdjsonModUnixNano == ndMod.UnixNano() {
				if raw, err := os.ReadFile(filepath.Join(dir, "list.json")); err == nil && len(raw) > 0 {
					return raw, nil
				}
			}
		}
	}
	entry, err := s.loadListPageEntryLocked(batchID)
	if err != nil {
		return nil, err
	}
	raw, err := assembleBatchListJSON(entry.meta, entry.lines, 0, len(entry.lines), false, false)
	if err != nil {
		return nil, err
	}
	listPath := filepath.Join(dir, "list.json")
	if _, statErr := os.Stat(listPath); os.IsNotExist(statErr) {
		if atomicWrite(listPath, raw) == nil {
			bSz2, bMod2, _, ndSz2, ndMod2, _, _ := batchIndexSig(dir)
			_, _, hasListND := statOptional(filepath.Join(dir, "list.ndjson"))
			var dm batchMetaDisk
			if mdata, rerr := os.ReadFile(filepath.Join(dir, "meta.json")); rerr == nil {
				_ = json.Unmarshal(mdata, &dm)
			}
			dm.ID = entry.meta.ID
			dm.AppRunID = entry.meta.AppRunID
			dm.StartedAt = entry.meta.StartedAt
			dm.EndedAt = entry.meta.EndedAt
			dm.Count = entry.meta.Count
			dm.Reason = entry.meta.Reason
			dm.Star = entry.meta.Star
			dm.Name = entry.meta.Name
			dm.LegacySummary = entry.meta.LegacySummary
			dm.BatchSize = bSz2
			dm.BatchModUnixNano = bMod2.UnixNano()
			dm.FlowsNdjsonSize = ndSz2
			dm.FlowsNdjsonModUnixNano = ndMod2.UnixNano()
			dm.ListReady = true
			dm.ListNdjsonReady = hasListND
			dm.ListV2 = true
			s.writeMetaDiskFull(batchID, dm)
		}
	}
	return raw, nil
}

// Flow 读取某批次里的完整会话；若存在 resp.bin，则把 RespBodyFile 指向它。
func (s *Store) Flow(batchID, flowID string) (*proxy.Flow, error) {
	defer s.readLock(batchID)()
	return s.flowLocked(batchID, flowID)
}

func (s *Store) flowLocked(batchID, flowID string) (*proxy.Flow, error) {
	fdir := s.flowDir(batchID, flowID)
	data, err := os.ReadFile(filepath.Join(fdir, "flow.json"))
	if err != nil {
		return nil, err
	}
	var f proxy.Flow
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	bodyPath := filepath.Join(fdir, "resp.bin")
	if st, err := os.Stat(bodyPath); err == nil {
		f.RespBodyFile = bodyPath
		f.RespBodyFileSize = st.Size()
	}
	// 请求体归档：把 req.bin 指回去，界面的全文/图片预览用它。
	reqPath := filepath.Join(fdir, "req.bin")
	if st, err := os.Stat(reqPath); err == nil {
		f.ReqBodyFile = reqPath
		f.ReqBodyFileSize = st.Size()
	}
	return &f, nil
}

// FlowNoLock 读某批次里的完整会话，但**不持总锁**。
//
// 为什么：批次搜索的 worker 对每条会话调 Flow，而 Flow 持 s.mu —— 8 worker 全挤在
// 总锁上并发度退化为 1，1500 条冷盘单块 ≈20s（远超预算），条目被 sem 兜底静默丢弃。
// 读路径只需要目录名（s.dir 仅在 New/MoveTo 变，dirView 原子值读安全），flow.json 是
// 一次 Rename 原子写的（atomicWrite），读到半截文件的窗口不存在。
// 回填窗口内的并发 Save 会重写 flow.json：rename 前读到旧内容 = 旧头（可接受，搜索
// 语义以「打开时的快照」为准）；rename 是原子的 ⇒ 不会读到损坏 JSON。
func (s *Store) FlowNoLock(batchID, flowID string) (*proxy.Flow, error) {
	dir := s.Dir()
	if dir == "" {
		return nil, errors.New("history dir empty")
	}
	fdir := filepath.Join(dir, "batches", safeID(batchID), "flows", safeID(flowID))
	data, err := os.ReadFile(filepath.Join(fdir, "flow.json"))
	if err != nil {
		return nil, err
	}
	var f proxy.Flow
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	bodyPath := filepath.Join(fdir, "resp.bin")
	if st, err := os.Stat(bodyPath); err == nil {
		f.RespBodyFile = bodyPath
		f.RespBodyFileSize = st.Size()
	}
	reqPath := filepath.Join(fdir, "req.bin")
	if st, err := os.Stat(reqPath); err == nil {
		f.ReqBodyFile = reqPath
		f.ReqBodyFileSize = st.Size()
	}
	return &f, nil
}

// BodyPath 返回某会话归档的响应正文字节路径。
func (s *Store) BodyPath(batchID, flowID string) (string, bool) {
	defer s.readLock(batchID)()
	p := filepath.Join(s.flowDir(batchID, flowID), "resp.bin")
	if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
		return p, true
	}
	return "", false
}

// ReqBodyPath 返回某会话归档的**请求体**字节路径。
func (s *Store) ReqBodyPath(batchID, flowID string) (string, bool) {
	defer s.readLock(batchID)()
	p := filepath.Join(s.flowDir(batchID, flowID), "req.bin")
	if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
		return p, true
	}
	return "", false
}

// WSLogPath 返回某会话归档的 ws 消息日志路径（ws.json 的 FileOff/FileLen 指向它）。
func (s *Store) WSLogPath(batchID, flowID string) (string, bool) {
	defer s.readLock(batchID)()
	p := filepath.Join(s.flowDir(batchID, flowID), "ws.bin")
	if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
		return p, true
	}
	return "", false
}

// WS 返回某会话归档的 ws.json 原文。
func (s *Store) WS(batchID, flowID string) ([]byte, error) {
	defer s.readLock(batchID)()
	return os.ReadFile(filepath.Join(s.flowDir(batchID, flowID), "ws.json"))
}

// SSE 返回某会话归档的 sse.json 原文。
func (s *Store) SSE(batchID, flowID string) ([]byte, error) {
	defer s.readLock(batchID)()
	return os.ReadFile(filepath.Join(s.flowDir(batchID, flowID), "sse.json"))
}

// TCP 返回某会话归档的 tcp.json 原文。
func (s *Store) TCP(batchID, flowID string) ([]byte, error) {
	defer s.readLock(batchID)()
	return os.ReadFile(filepath.Join(s.flowDir(batchID, flowID), "tcp.json"))
}

// DeleteBatch 删除一个批次目录。
func (s *Store) DeleteBatch(batchID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dropActiveBatchLocked(batchID)
	s.invalidateMetaCache(batchID)
	s.invalidateListCache(batchID)
	s.statsAt = time.Time{}
	if err := os.RemoveAll(s.batchDir(batchID)); err != nil {
		return err
	}
	s.removeBatchesIndex(batchID)
	return nil
}
