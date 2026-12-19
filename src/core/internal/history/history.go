package history

import (
	"io"
	"os"
	"path/filepath"
	"qing/core/internal/proxy"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const staleTmpMaxAge = 5 * time.Minute

// Batch 是一个历史批次。flows 里保存的是「摘要 + 请求/响应头」（ 数据同构定板；
// 旧版只存 Summary 不含头），正文仍只存 flow.json / resp.bin / req.bin，点开才读。
// 头条件的搜索在批次索引上本地即时判；正文条件走 /search 端点读盘。
type Batch struct {
	ID            string        `json:"id"`
	AppRunID      string        `json:"appRunId,omitempty"`
	StartedAt     int64         `json:"startedAt"`
	EndedAt       int64         `json:"endedAt"`
	Count         int           `json:"count"`
	Reason        string        `json:"reason,omitempty"`
	Star          bool          `json:"star,omitempty"`
	Name          string        `json:"name,omitempty"`
	LegacySummary bool          `json:"legacySummary,omitempty"`
	Flows         []*proxy.Flow `json:"flows,omitempty"`
}

// SaveInput 是一次保存请求。
type SaveInput struct {
	AppRunID  string
	StartedAt int64
	Reason    string
	Flows     []FlowInput
}

// FlowInput 是单条会话及其需要一并归档的附属数据。
type FlowInput struct {
	Flow     *proxy.Flow
	BodyPath string // 响应体 spool 文件（复制成 resp.bin）
	// ReqBodyPath：请求体 spool 文件。
	ReqBodyPath string
	// WSLogPath：ws 消息日志（复制成 ws.bin；ws.json 里的 FileOff/FileLen 直接沿用偏移）。
	WSLogPath string
	WSJSON    []byte
	SSEJSON   []byte
	TCPJSON   []byte
}

// SaveResult 汇总一次保存的新增/更新数量。
type SaveResult struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
	// Skipped 是「本批次已经存过、这次没重写」的条数。
	Skipped int `json:"skipped"`
	Total   int `json:"total"`
}

// Store 是历史目录的读写器。
type Store struct {
	dir           string
	retentionDays int
	mu            sync.Mutex
	// saveMu / savingBatch 是 的「读窗口」开关：Save 只在 per-flow
	// 逐文件 fsync 写盘阶段开窗，期间读「其它已提交批次」可以走 RLock 不取 s.mu。
	// savingBatch = safeID(appRunID)，空 = 无窗口；两者只由 saveMu 维护。
	// 锁序铁律：读入口先拿 saveMu.RLock 判窗口，不匹配就先 RUnlock 再取 s.mu；
	// Save 持 s.mu 后才拿 saveMu 写锁 —— 两条路径不会同时握两把锁，无环。
	saveMu      sync.RWMutex
	savingBatch string
	// metaMu 单独保护 ListLite 的 metaCache（窗口内 ListLite 不拿 s.mu）。
	metaMu sync.Mutex
	// saveWindowHook 仅供测试（实例字段，避免全局并发污染）：Save 打开读窗口后、
	// 进入 per-flow worker 前调用；生产运行期为 nil。
	saveWindowHook func(batchID string)
	// backfillMu 是头回填的单飞互斥：同一批次并发回填只跑一份。
	// 不复用 s.mu —— 回填要在锁外读盘几十秒（见 BackfillHeaders 注释）。
	backfillMu sync.Mutex
	// dirView 是 dir 的无锁副本：Dir 以前也要总锁，而 Stats 持总锁走整棵
	// 历史树（本机 45,127 个文件 / 14.9s，冷启动 55s）⇒ 启动路径（uisrv.applyBodySpool）
	// 只问一次目录名就被拖住，窗口迟迟不出来。目录只在 New / MoveTo 变，故给读侧留原子值。
	dirView atomic.Value // string
	// 统计缓存：Stats 要 Walk 整棵历史树，见 Stats 里的说明。
	statsCache Stats
	statsAt    time.Time
	// statsRunning / statsDone：同一时刻只让一个调用者走树，其余等它（等待期间不持锁）。
	statsRunning bool
	statsDone    chan struct{}
	// metaCache 是 ListLite 的批次元信息缓存：键 = 批次 id，
	// 底层索引文件指纹没变就直接复用，避免每开一次历史面板都把几十 MB 的 batch.json 重解析一遍。
	metaCache map[string]metaEntry
	// activeBatch 缓存当前正在增量追加的运行批次，避免每 30 秒自动保存反复反序列化整份 batch.json。
	// 仅在持有 s.mu 时访问。
	activeBatch *activeBatchState
	// listCache 缓存最近打开批次的瘦身列表行（最多 2 批），供分块分页接口零解析快速切片。
	listCacheMu sync.Mutex
	listCache   []*listPageCacheEntry
	// indexFileMu 保护单文件批次总清单 batches_index.json 的读写，锁序始终位于 s.mu 之后。
	indexFileMu sync.Mutex
}

// activeBatchState 记录当前活跃批次在内存中的镜像与索引映射，减少自动保存读盘开销。
type activeBatchState struct {
	id    string
	batch *Batch
	index map[string]int
}

// listPageCacheEntry 缓存单个批次去重后的瘦身列表 JSON 行字节，用于分页切片直出。
type listPageCacheEntry struct {
	batchID   string
	sig       string
	meta      Batch
	lines     [][]byte // 按原始追加顺序去重后的瘦身流 JSON 行
	touchedAt time.Time
}

// metaEntry 是 ListLite 的内存缓存项。
type metaEntry struct {
	batchSize  int64
	batchMod   time.Time
	ndjsonSize int64
	ndjsonMod  time.Time
	metaSize   int64
	metaMod    time.Time
	b          *Batch
}

// New 创建 Store；目录按需惰性创建。
func New(dir string) *Store {
	s := &Store{dir: strings.TrimSpace(dir), retentionDays: 3}
	s.dirView.Store(s.dir)
	return s
}

// Dir 返回当前历史根目录（不取总锁：见 dirView 的说明）。
func (s *Store) Dir() string {
	if v, ok := s.dirView.Load().(string); ok {
		return v
	}
	return ""
}

// readLock 为一次「读已提交快照」取锁，返回配对的释放函数（defer 用）。
//
// Save 的 per-flow 写盘窗口内、且 batchID 不是正在保存的批次时：只持 saveMu.RLock，
// 不取 s.mu —— 此时 Save 持 s.mu，目录与其它已提交批次的文件都不会变，而目标批次
// 的索引/正文由 atomicWrite 原子提交，读到的必是完整快照。
// 其余情况：先释放 RLock，再按既有方式取 s.mu（禁止 s.mu→saveMu.RLock 的相反锁序）。
// Windows 大小写不敏感、且目录名尾随点指向同一目录（本机 os.path.samefile 实测），
// 故比较用 safeID + TrimRight(".") + EqualFold。该规范化是保守的：即便在大小写
// 敏感平台把两个本不同的批次误判为同批，代价也只是多等一次 Save，不会绕过窗口。
// NTFS 8.3 短名等其它别名不在覆盖范围内。
func (s *Store) readLock(batchID string) func() {
	s.saveMu.RLock()
	if s.savingBatch != "" && !strings.EqualFold(
		strings.TrimRight(safeID(batchID), "."), strings.TrimRight(s.savingBatch, ".")) {
		return s.saveMu.RUnlock
	}
	s.saveMu.RUnlock()
	s.mu.Lock()
	return s.mu.Unlock
}

// readLockAll 为「不针对单个批次的只读」取锁：List/ListLite 看所有 batch.json
// （窗口内它们仍是已提交版本，Save 关窗后才写索引），以及 Retention/StatsWarm
// 这类短只读（写方 SetRetention/Stats 都持 s.mu，Save 开窗期间被挡 ⇒ 字段不变）。
// 窗口内只持 saveMu.RLock 不取 s.mu；否则走 s.mu。
func (s *Store) readLockAll() func() {
	s.saveMu.RLock()
	if s.savingBatch != "" {
		return s.saveMu.RUnlock
	}
	s.saveMu.RUnlock()
	s.mu.Lock()
	return s.mu.Unlock
}

// SetRetention 设置保留天数；0 = 永远保留。只影响后续清理判断。
func (s *Store) SetRetention(days int) {
	s.mu.Lock()
	s.retentionDays = days
	s.mu.Unlock()
}

// Retention 返回保留天数。
func (s *Store) Retention() int {
	defer s.readLockAll()()
	return s.retentionDays
}

// batchesDir 返回 <dir>/batches。
func (s *Store) batchesDir() string       { return filepath.Join(s.dir, "batches") }
func (s *Store) batchesIndexPath() string { return filepath.Join(s.Dir(), "batches_index.json") }

// batchDir 返回某批次的目录。
func (s *Store) batchDir(batchID string) string {
	return filepath.Join(s.batchesDir(), safeID(batchID))
}

// flowDir 返回某会话的目录。
func (s *Store) flowDir(batchID, flowID string) string {
	return filepath.Join(s.batchDir(batchID), "flows", safeID(flowID))
}

// safeID 把任意标识转成安全的单层文件名。
func safeID(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return "_"
	}
	var b strings.Builder
	for _, r := range v {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		out = "_"
	}
	if len(out) > 160 {
		out = out[:160]
	}
	return out
}

// atomicWrite 写临时文件、刷盘再 rename，确保元信息与索引提交原子落盘。
func atomicWrite(path string, data []byte) error {
	return atomicWriteOpts(path, data, true)
}

// atomicWriteNoSync 写临时文件并 rename 保证单文件原子可见，省略每文件独立 FlushFileBuffers，
// 用于批量落盘 per-flow 文件，由批次索引提交统一刷盘以降低 Windows 磁盘 I/O 与功耗。
func atomicWriteNoSync(path string, data []byte) error {
	return atomicWriteOpts(path, data, false)
}

func atomicWriteOpts(path string, data []byte, doSync bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".hist-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if doSync {
		if err := f.Sync(); err != nil {
			f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// appendBytesSync 以追加模式写入增量日志并刷盘，避免自动保存反复重写整份大索引。
func appendBytesSync(path string, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func copyFile(dst, src string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func nowMillis() int64 { return timeNow().UnixMilli() }

// timeNow 单独抽出来，方便测试替换（当前不替换）。
var timeNow = func() time.Time { return time.Now() }
