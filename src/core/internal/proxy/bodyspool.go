package proxy

// 大响应正文落盘。
//
// 背景：内存里的正文副本受 maxBodyCapture（512KB）硬限制 —— 下载 4MB 文件时详情里只有前
// 512KB，二进制/媒体类型（zip/pdf/octet-stream/video…）更是**一个字节都不留**，用户看到的是
// 「抓不到」。转发本身一直是完整的，丢的只是「抓包记录里的正文」。
//
// 方案：把「不在内存里完整保留」的响应正文**流式写盘**（与转发同一条读取循环，旁路写文件），
// 内存仍只留前 512KB 供列表/详情快速展示；需要完整内容时走
// GET /api/flow/{id}/body （支持 Range，可另存为 / 十六进制浏览）
//
// 三条硬约束（任何一条不满足都会变成「工具把用户磁盘吃满」）：
// 1. **绝不改变转发字节**：写盘失败、达到上限都只是「没有文件」，转发/回写的字节一字不差；
// ⚠ 写盘是**同步**的（与转发在同一个 goroutine），慢盘/磁盘满会拖慢这一次转发
// —— 这是「完整保存」的固有代价，介意可在设置里关掉落盘；
// 2. **磁盘有界**：单文件上限 + 目录总量上限，超了按最旧淘汰（被淘汰的会话在界面上如实标注）；
// 3. **不留孤儿**：会话被淘汰/删除/清空时同步删文件；启动时清理「一天以前」的孤儿
// （不清理新文件 —— 同机可能还有另一个 qing 实例正在写）。

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// defaultSpoolMaxFile 单条正文最多落盘多少字节（默认 512MB）。超出后停止写并如实标记，
	// 避免一条 4K 视频流把磁盘写穿。
	defaultSpoolMaxFile = 512 << 20
	// defaultSpoolMaxTotal 整个 bodies 目录的字节上限（默认 4GB）。超了按「最久未写入」淘汰。
	defaultSpoolMaxTotal = 4 << 30
	// spoolFileExt 落盘文件扩展名。内容始终是**原始转发字节**（压缩的仍是压缩的），
	// 保证「另存为」得到的文件与客户端拿到的逐字节一致。
	spoolFileExt = ".bin"
	// spoolReqSuffix 是请求体正文文件在登记表里的键后缀。
	// 一条会话可以同时有请求体与响应体两份文件：响应用裸 id，请求用 id+后缀
	// 。
	spoolReqSuffix = "#req"
	// spoolWSSuffix 是 WebSocket 会话消息日志的键后缀（ 去截断：
	// 单条消息超过预览长度就追加进这份日志，正文不再截断）。
	spoolWSSuffix = "#ws"
)

// reqKey 返回请求体正文文件在登记表里的键。
func reqKey(id string) string { return id + spoolReqSuffix }

// wsKey 返回 WebSocket 消息日志在登记表里的键。
func wsKey(id string) string { return id + spoolWSSuffix }

// spoolKeyFlowID 从登记表键还原会话 ID 与侧别（onSpoolEvicted / Remove 需要）。
func spoolKeyFlowID(key string) (id string, suffix string) {
	if strings.HasSuffix(key, spoolReqSuffix) {
		return strings.TrimSuffix(key, spoolReqSuffix), spoolReqSuffix
	}
	if strings.HasSuffix(key, spoolWSSuffix) {
		return strings.TrimSuffix(key, spoolWSSuffix), spoolWSSuffix
	}
	return key, ""
}

// spoolEntry 是一条已落盘正文的登记项。
type spoolEntry struct {
	name string
	size int64
	at   time.Time // 最后一次写入时间（LRU 依据）
}

// bodySpool 管理「按会话 ID 索引的正文文件」。
//
// 并发：mu 保护 entries/total/dir/enabled；**调用方的回调绝不能在持锁时执行**
// （回调要拿代理的 s.mu，而删除会话是「先 s.mu 再 sp.mu」，反向加锁会死锁）。
type bodySpool struct {
	mu       sync.Mutex
	dir      string
	enabled  bool
	maxFile  int64
	maxTotal int64
	total    int64
	entries  map[string]*spoolEntry
	// live 是「还在写」的活文件句柄（ws 消息日志）。删除/清空时必须先关句柄
	// 再删文件 —— Windows 上删打开中的文件会失败。
	live map[string]*liveFile
	// onEvict 在总量淘汰后回调（把被删掉文件的那几条会话标成「原始文件已清理」）。
	// 由 SetBodySpool 注入一次，之后只读。
	onEvict func([]string)
}

// setOnEvict 注入淘汰回调（必须早于任何写入）。
func (sp *bodySpool) setOnEvict(fn func([]string)) {
	if sp == nil {
		return
	}
	sp.mu.Lock()
	sp.onEvict = fn
	sp.mu.Unlock()
}

// evictCallback 取回调（加锁读，避免与注入并发）。
func (sp *bodySpool) evictCallback() func([]string) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	return sp.onEvict
}

func newBodySpool() *bodySpool {
	return &bodySpool{
		entries:  make(map[string]*spoolEntry, 64),
		live:     make(map[string]*liveFile, 4),
		maxFile:  defaultSpoolMaxFile,
		maxTotal: defaultSpoolMaxTotal,
	}
}

// Configure 设置落盘目录与开关。目录变化时会清空旧目录里的文件（那些是上一次运行的孤儿）。
//
// 返回值 = 被删掉的孤儿文件数（仅用于日志/自验）。
func (sp *bodySpool) Configure(dir string, enabled bool, maxFile, maxTotal int64) int {
	if sp == nil {
		return 0
	}
	if maxFile <= 0 {
		maxFile = defaultSpoolMaxFile
	}
	if maxTotal <= 0 {
		maxTotal = defaultSpoolMaxTotal
	}
	sp.mu.Lock()
	dirChanged := filepath.Clean(dir) != filepath.Clean(sp.dir)
	sp.dir = dir
	sp.enabled = enabled && dir != ""
	sp.maxFile = maxFile
	sp.maxTotal = maxTotal
	if dirChanged {
		sp.entries = make(map[string]*spoolEntry, 64)
		sp.total = 0
	}
	sp.mu.Unlock()
	if dirChanged && dir != "" {
		return sp.sweep()
	}
	return 0
}

// spoolSweepAge 启动清理的年龄阈值。
//
// 为什么不是「启动就清空目录」：bodies 目录跟着配置文件走，用户同时开两个 qing（或自验内核
// 用了同一个配置目录）时，清空会把**另一个仍在运行的实例**的文件删掉（复核 G3）。
// 只清「一天以前」的文件：崩溃/强杀留下的孤儿仍会被清，活跃实例的文件绝不会被碰。
const spoolSweepAge = 24 * time.Hour

// sweep 删除目录里**足够旧**且未被登记的 .bin 文件（启动时 entries 为空 ⇒ 清所有陈旧文件）。
func (sp *bodySpool) sweep() int {
	sp.mu.Lock()
	dir := sp.dir
	known := make(map[string]struct{}, len(sp.entries))
	for _, e := range sp.entries {
		known[e.name] = struct{}{}
	}
	sp.mu.Unlock()
	if dir == "" {
		return 0
	}
	rest, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	cutoff := time.Now().Add(-spoolSweepAge)
	n := 0
	for _, de := range rest {
		if de.IsDir() || filepath.Ext(de.Name()) != spoolFileExt {
			continue
		}
		if _, ok := known[de.Name()]; ok {
			continue
		}
		info, err := de.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue // 年轻文件可能属于另一个正在运行的实例，绝不碰
		}
		if err := os.Remove(filepath.Join(dir, de.Name())); err == nil {
			n++
		}
	}
	return n
}

// Enabled 报告当前是否启用（热路径上每条响应读一次）。
func (sp *bodySpool) Enabled() bool {
	if sp == nil {
		return false
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	return sp.enabled
}

// open 为某条会话创建（或截断）正文文件。
//
// 失败只记一次日志并返回 nil —— 落盘是「锦上添花」，不能因为它让转发出问题。
func (sp *bodySpool) open(id string) *spoolWriter {
	sp.mu.Lock()
	dir, enabled, maxFile := sp.dir, sp.enabled, sp.maxFile
	sp.mu.Unlock()
	if !enabled || dir == "" || id == "" {
		return nil
	}
	// 目录可能在运行期被外部删掉，每次写都确保存在（Create 幂等、代价可忽略）。
	// ⚠ MkdirAll 放在锁外：目录 IO 不占 sp.mu（Path/Enabled 会被它阻塞）。
	_ = os.MkdirAll(dir, 0o755)
	// 文件名带 pid + 单调时间戳：多开一个 qing 时彼此的 f-N 会重复，
	// 只按会话 ID 命名会互相覆盖/截断（复核 G3）。扩展名仍是 .bin，sweep 只按它筛。
	name := fmt.Sprintf("%s.%d.%s%s", id, os.Getpid(),
		strconv.FormatInt(time.Now().UnixNano(), 36), spoolFileExt)
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("正文落盘失败（本条不保留原始文件）: %v", err)
		return nil
	}
	return newAsyncSpoolWriter(sp, f, id, name, maxFile)
}

// Has 报告某条会话的落盘文件是否仍登记在案（发布前校验用，见 proxy.publish）。
func (sp *bodySpool) Has(id string) bool {
	if sp == nil || id == "" {
		return false
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	_, ok := sp.entries[id]
	return ok
}

// register 登记写完的文件并做总量淘汰；返回 (是否登记成功, 被淘汰的会话 ID)。
//
// 运行期被关掉落盘时：直接删文件并返回 false —— 否则会留下一个无人管理的孤儿，
// 而 Flow 上仍挂着文件名（点下载 404）。
func (sp *bodySpool) register(id, name string, size int64) (bool, []string) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if !sp.enabled || sp.dir == "" {
		_ = os.Remove(filepath.Join(sp.dir, name))
		return false, nil
	}
	if old, ok := sp.entries[id]; ok {
		sp.total -= old.size
		// 同一条会话被再次落盘时文件名会变（带 pid+时间戳）⇒ 旧文件必须删掉，
		// 否则它脱离登记表、再也无人回收（只能等一天后的启动清扫）。
		if old.name != name {
			_ = os.Remove(filepath.Join(sp.dir, old.name))
		}
	}
	sp.entries[id] = &spoolEntry{name: name, size: size, at: time.Now()}
	sp.total += size
	evicted := sp.evictLocked(id)
	return true, evicted
}

// evictLocked 超预算时按「最久未写入」淘汰，**不淘汰 skipKey**（用户的当前操作优先）。
// 调用方必须持有 sp.mu；返回被淘汰的登记键。
func (sp *bodySpool) evictLocked(skipKey string) []string {
	if sp.total <= sp.maxTotal {
		return nil
	}
	type victim struct {
		id string
		e  *spoolEntry
	}
	var list []victim
	for k, e := range sp.entries {
		if k == skipKey {
			continue
		}
		list = append(list, victim{k, e})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].e.at.Before(list[j].e.at) })
	var evicted []string
	for _, v := range list {
		if sp.total <= sp.maxTotal {
			break
		}
		// 不淘汰「还在写」的活文件（ws 消息日志）：删掉正在追加的文件会让活会话的
		// 全文 404、后续写入也不再计入预算。等它的句柄关闭后再参与淘汰。
		if sp.live[v.id] != nil {
			continue
		}
		if err := os.Remove(filepath.Join(sp.dir, v.e.name)); err != nil {
			continue
		}
		sp.total -= v.e.size
		delete(sp.entries, v.id)
		evicted = append(evicted, v.id)
	}
	return evicted
}

// Remove 删除某条会话的正文文件（会话被淘汰/删除/清空时调用）。
// 响应体 / 请求体 / ws 消息日志是登记表里的三个键，一起删 —— 会话没了，都不该留。
func (sp *bodySpool) Remove(id string) {
	if sp == nil || id == "" {
		return
	}
	sp.removeKey(id)
	sp.removeKey(reqKey(id))
	sp.removeKey(wsKey(id))
}

// removeKey 删除登记表里单个键对应的文件。
func (sp *bodySpool) removeKey(key string) {
	sp.mu.Lock()
	e, ok := sp.entries[key]
	dir := sp.dir
	lf := sp.live[key]
	delete(sp.live, key)
	if ok {
		delete(sp.entries, key)
		sp.total -= e.size
		if sp.total < 0 {
			sp.total = 0
		}
	}
	sp.mu.Unlock()
	// 先关活句柄再删文件（Windows 删打开中的文件会失败）。锁外调用避免与 Append 的
	// 加锁顺序（w.mu → sp.mu）倒挂。
	lf.Close()
	if ok && dir != "" {
		_ = os.Remove(filepath.Join(dir, e.name))
	}
}

// RemoveMany 批量版本（淘汰路径一次可能丢很多条）。
func (sp *bodySpool) RemoveMany(ids []string) {
	for _, id := range ids {
		sp.Remove(id)
	}
}

// Clear 删除全部正文文件（用户清空会话列表 / 关闭抓包）。
func (sp *bodySpool) Clear() {
	if sp == nil {
		return
	}
	sp.mu.Lock()
	dir := sp.dir
	entries := sp.entries
	lives := sp.live
	sp.entries = make(map[string]*spoolEntry, 64)
	sp.live = make(map[string]*liveFile, 4)
	sp.total = 0
	sp.mu.Unlock()
	// 先关活句柄再删文件（Windows 删打开中的文件会失败）。锁外调用避免锁序倒挂。
	for _, lf := range lives {
		lf.Close()
	}
	if dir == "" {
		return
	}
	for _, e := range entries {
		_ = os.Remove(filepath.Join(dir, e.name))
	}
}

// Path 取某条会话的**响应体**正文文件绝对路径（供 /api/flow/{id}/body 下发）。
func (sp *bodySpool) Path(id string) (string, bool) {
	return sp.pathKey(id)
}

// ReqPath 取某条会话的**请求体**正文文件绝对路径（供 /api/flow/{id}/body?side=req 下发）。
func (sp *bodySpool) ReqPath(id string) (string, bool) {
	return sp.pathKey(reqKey(id))
}

func (sp *bodySpool) pathKey(key string) (string, bool) {
	if sp == nil || key == "" {
		return "", false
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	e, ok := sp.entries[key]
	if !ok || sp.dir == "" {
		return "", false
	}
	return filepath.Join(sp.dir, e.name), true
}

// Total 返回当前目录占用字节（自验/诊断用）。
func (sp *bodySpool) Total() int64 {
	if sp == nil {
		return 0
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	return sp.total
}

// Stats 返回落盘登记条数、总字节数和活文件句柄数（只读诊断用）。
func (sp *bodySpool) Stats() (entries int, total int64, live int) {
	if sp == nil {
		return 0, 0, 0
	}
	sp.mu.Lock()
	defer sp.mu.Unlock()
	return len(sp.entries), sp.total, len(sp.live)
}

// spoolAsyncQueueBytes 单条会话异步落盘队列的内存上限（4MB）；
// 队列满时放弃该条剩余落盘并标记失败，绝不阻塞网络转发协程。
const (
	spoolAsyncQueueBytes = 4 << 20
	spoolAsyncBufSize    = 256 * 1024
	spoolAsyncChanCap    = 64
)

var spoolChunkPool = sync.Pool{
	New: func() any {
		b := make([]byte, spoolAsyncBufSize)
		return &b
	},
}

type spoolChunk struct {
	data []byte
	pool *[]byte
}

// spoolWriter 是「边转发边异步落盘」的写入器。
//
// Write 永远返回 (len(p), nil) 且永不阻塞：数据拷贝进池化切片投递给后台 bufio.Writer 协程写盘，
// 队列超限或磁盘写失败时立即置位 failed 放弃本条落盘，避免慢盘拖慢真实网速。
type spoolWriter struct {
	sp      *bodySpool
	f       *os.File
	bw      *bufio.Writer
	id      string
	name    string
	maxFile int64
	written int64
	capped  bool
	closed  bool

	ch     chan spoolChunk
	done   chan struct{}
	queued atomic.Int64
	failed atomic.Bool
}

func newAsyncSpoolWriter(sp *bodySpool, f *os.File, id, name string, maxFile int64) *spoolWriter {
	w := &spoolWriter{
		sp:      sp,
		f:       f,
		bw:      bufio.NewWriterSize(f, spoolAsyncBufSize),
		id:      id,
		name:    name,
		maxFile: maxFile,
		ch:      make(chan spoolChunk, spoolAsyncChanCap),
		done:    make(chan struct{}),
	}
	go w.writerLoop()
	return w
}

func (w *spoolWriter) writerLoop() {
	defer close(w.done)
	for chunk := range w.ch {
		w.queued.Add(-int64(len(chunk.data)))
		if !w.failed.Load() && len(chunk.data) > 0 {
			if _, err := w.bw.Write(chunk.data); err != nil {
				w.failed.Store(true)
			}
		}
		if chunk.pool != nil {
			spoolChunkPool.Put(chunk.pool)
		}
	}
	if !w.failed.Load() {
		if err := w.bw.Flush(); err != nil {
			w.failed.Store(true)
		}
	}
	if err := w.f.Close(); err != nil {
		w.failed.Store(true)
	}
}

func (w *spoolWriter) enqueue(p []byte) {
	if len(p) == 0 || w.failed.Load() {
		return
	}
	if w.queued.Load()+int64(len(p)) > spoolAsyncQueueBytes {
		w.failed.Store(true)
		return
	}
	for len(p) > 0 {
		n := len(p)
		if n > spoolAsyncBufSize {
			n = spoolAsyncBufSize
		}
		bufPtr := spoolChunkPool.Get().(*[]byte)
		dst := (*bufPtr)[:n]
		copy(dst, p[:n])
		chunk := spoolChunk{data: dst, pool: bufPtr}
		select {
		case w.ch <- chunk:
			w.queued.Add(int64(n))
			w.written += int64(n)
		default:
			spoolChunkPool.Put(bufPtr)
			w.failed.Store(true)
			return
		}
		p = p[n:]
	}
}

func (w *spoolWriter) Write(p []byte) (int, error) {
	if w == nil || w.closed || w.f == nil {
		return len(p), nil
	}
	if w.capped || w.failed.Load() || len(p) == 0 {
		return len(p), nil
	}
	if w.maxFile > 0 && w.written+int64(len(p)) > w.maxFile {
		room := w.maxFile - w.written
		if room > 0 {
			w.enqueue(p[:room])
		}
		w.capped = true
		return len(p), nil
	}
	w.enqueue(p)
	return len(p), nil
}

// Close 收尾并登记。返回 (文件名, 字节数, 是否被单文件上限截断, 是否可用)。
//
// ok=false 的情形（写失败 / 队列满放弃 / 零字节 / 登记时已被关掉落盘）必须让调用方把原因写到 Flow 上 ——
// 否则界面对「尝试落盘但失败」会退化成通用文案（复核 G5）。
func (w *spoolWriter) Close() (string, int64, bool, bool) {
	if w == nil || w.closed || w.f == nil {
		return "", 0, false, false
	}
	w.closed = true
	close(w.ch)
	<-w.done
	w.f = nil
	w.bw = nil
	if w.written == 0 || w.failed.Load() {
		w.discard()
		return "", 0, false, false
	}
	ok, evicted := w.sp.register(w.id, w.name, w.written)
	if !ok {
		return "", 0, false, false // register 已经把文件删了（运行期关掉落盘）
	}
	if len(evicted) > 0 {
		if cb := w.sp.evictCallback(); cb != nil {
			// 回调必须在 sp.mu 之外（见 bodySpool 注释）。
			cb(evicted)
		}
	}
	return w.name, w.written, w.capped, true
}

// discard 丢掉写了一半的文件（失败/零字节）。
func (w *spoolWriter) discard() {
	if w.sp == nil {
		return
	}
	w.sp.mu.Lock()
	dir := w.sp.dir
	w.sp.mu.Unlock()
	if dir != "" && w.name != "" {
		_ = os.Remove(filepath.Join(dir, w.name))
	}
}

// ---------------------------------------------------------------------------
// 与 Server 的接线
// ---------------------------------------------------------------------------

// SetBodySpool 配置「大响应正文落盘」。
//
// dir 为空或 enabled=false ⇒ 关闭（行为与历史完全一致）。目录变化时清掉旧目录里的孤儿文件。
func (s *Server) SetBodySpool(dir string, enabled bool, maxFile, maxTotal int64) {
	if s == nil {
		return
	}
	if s.spool == nil {
		s.spool = newBodySpool()
	}
	s.spool.setOnEvict(s.onSpoolEvicted)
	s.spool.Configure(dir, enabled, maxFile, maxTotal)
}

// BodySpoolEnabled 报告落盘是否可用（自验/诊断用）。
func (s *Server) BodySpoolEnabled() bool {
	if s == nil || s.spool == nil {
		return false
	}
	return s.spool.Enabled()
}

// BodySpoolTotal 返回当前落盘占用字节（自验用）。
func (s *Server) BodySpoolTotal() int64 {
	if s == nil || s.spool == nil {
		return 0
	}
	return s.spool.Total()
}

// BodyFilePath 取某条会话的正文文件路径（供 /api/flow/{id}/body）。
func (s *Server) BodyFilePath(id string) (string, bool) {
	if s == nil || s.spool == nil {
		return "", false
	}
	return s.spool.Path(id)
}

// ReqBodyFilePath 取某条会话的**请求体**正文文件路径（供 /api/flow/{id}/body?side=req）。
func (s *Server) ReqBodyFilePath(id string) (string, bool) {
	if s == nil || s.spool == nil {
		return "", false
	}
	return s.spool.ReqPath(id)
}

// MoveBodySpoolTo 把落盘目录搬到新位置。
func (s *Server) MoveBodySpoolTo(dir string) error {
	if s == nil || s.spool == nil {
		return nil
	}
	return s.spool.MoveTo(dir)
}

// MoveTo 把落盘目录搬到新位置。登记表不动 —— 文件名不变，Path/ReqPath 解析跟着
// 新目录走，已登记会话的详情/下载不掉线。
//
// 同卷用 os.Rename（瞬时完成，含未登记的孤儿文件）；跨卷退化为逐文件复制 + 删除源，
// 正被写入的文件（spoolWriter 持有句柄）在 Windows 上搬不动 ⇒ 跳过并留原地，
// 由下一次启动清扫回收，不阻塞用户改设置。
func (sp *bodySpool) MoveTo(dir string) error {
	if sp == nil {
		return nil
	}
	sp.mu.Lock()
	old := sp.dir
	if old == "" {
		// 首次配置（启动路径）：没有旧目录可搬，留给 Configure 落地 ——
		// 这里不能提前把 sp.dir 置上，否则 Configure 的「目录变更清扫」会被跳过。
		sp.mu.Unlock()
		return nil
	}
	sp.dir = dir
	sp.enabled = dir != ""
	sp.mu.Unlock()
	if filepath.Clean(old) == filepath.Clean(dir) {
		return nil
	}
	if _, err := os.Stat(old); err != nil {
		return nil // 旧目录不存在：无需迁移
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	if err := os.Rename(old, dir); err == nil {
		return nil
	}
	// 跨卷：逐文件搬（目录总量最多 4GB，文件数可控）
	des, err := os.ReadDir(old)
	if err != nil {
		return err
	}
	_ = os.MkdirAll(dir, 0o755)
	for _, de := range des {
		if de.IsDir() {
			continue
		}
		src := filepath.Join(old, de.Name())
		dst := filepath.Join(dir, de.Name())
		b, rerr := os.ReadFile(src)
		if rerr != nil {
			continue // 正被写入/已消失 ⇒ 留原地等启动清扫
		}
		if werr := os.WriteFile(dst, b, 0o644); werr != nil {
			return werr
		}
		_ = os.Remove(src)
	}
	return nil
}

// onSpoolEvicted 在「目录超预算、最旧的文件被删掉」之后把对应会话标记出来。
//
// 只改内存里的 Flow，不重新 publish：详情是按 id 现取的（FlowByID），用户打开时看到的就是
// 真实状态；列表摘要里那点残留文案会随下一条该会话的更新刷新，不值得为它多推一次。
// 键可能是裸 id（响应体）或 id+spoolReqSuffix（请求体），按后缀分流标记。
func (s *Server) onSpoolEvicted(ids []string) {
	if s == nil || len(ids) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, key := range ids {
		id, suffix := spoolKeyFlowID(key)
		f := s.flowIdx[id]
		if f == nil {
			continue
		}
		switch suffix {
		case spoolReqSuffix:
			if f.ReqBodyFile != "" {
				f.ReqBodyFile = ""
				f.ReqBodyFileSize = 0
				f.ReqBodyFileCapped = false
				f.ReqBodyOmitted = "spool_evicted"
			}
		case spoolWSSuffix:
			// ws 消息日志被淘汰：消息正文引用失效，界面拉全文会 404（如实报错）。
			// 消息列表本身不受影响（预览文本还在内存里）。
		default:
			if f.RespBodyFile != "" {
				f.RespBodyFile = ""
				f.RespBodyFileSize = 0
				f.RespBodyFileCapped = false
				f.RespBodyOmitted = "spool_evicted"
			}
		}
	}
}

// respSpoolRun 把「边转发边捕获」的内存副本与「边转发边落盘」的完整字节串起来。
//
// 懒启动（lazy）：长度未知（chunked）的响应在读到 maxBodyCapture 之前**不建文件** ——
// 绝大多数接口都是 chunked 且只有几 KB，若每条都落盘再删，等于给所有流量加一次磁盘写。
// 只有在「内存副本已经装不下」那一刻才开文件并补写前缀，既保住完整内容又不添无谓 IO。
type respSpoolRun struct {
	s         *Server
	f         *Flow
	fromStart bool          // 已知是大响应 / 类型不留内存 ⇒ 第一个字节就落盘
	prefix    func() []byte // 取当前内存副本（懒启动时补写已读过的整段）
	need      int64         // 懒启动门槛（= maxBodyCapture）
	w         *spoolWriter
	done      bool
}

// newRespSpoolRun 按响应特征决定是否落盘；不需要时返回 nil（调用方直接 Write 即可）。
//
// 调用方保证：这是「不在内存里完整保留」的响应（长度未知，或超过 maxBodyCapture，
// 或类型命中 shouldCaptureBody 的黑名单），且不是 SSE/ndjson 这类流式类型。
func (s *Server) newRespSpoolRun(f *Flow, ct string, contentLength int64, prefix func() []byte) *respSpoolRun {
	if s == nil || f == nil || s.spool == nil || !s.spool.Enabled() {
		return nil
	}
	if isStreamingContentType(ct) {
		return nil
	}
	keep, _ := shouldCaptureBodyReason(ct, contentLength)
	full := keep && contentLength >= 0 && contentLength <= s.maxBodyCapture
	if full {
		return nil // 内存里已经是完整正文，不需要文件
	}
	return &respSpoolRun{
		s:         s,
		f:         f,
		fromStart: !keep || contentLength > s.maxBodyCapture,
		prefix:    prefix,
		need:      s.maxBodyCapture,
	}
}

// Write 在转发循环里对每个读到的 chunk 调一次（必须在把该 chunk 追加进内存副本之后再调）。
func (r *respSpoolRun) Write(p []byte) {
	if r == nil || r.done {
		return
	}
	if r.w == nil {
		var pre []byte
		if r.prefix != nil {
			pre = r.prefix()
		}
		// 懒启动：长度未知的响应要等内存副本写满才落盘；已知大响应立即开始。
		if !r.fromStart && int64(len(pre)) < r.need {
			return
		}
		r.w = r.s.spool.open(r.f.ID)
		if r.w == nil {
			r.done = true
			r.f.RespBodyOmitted = "spool_failed"
			return
		}
		// 开文件这一刻，已读过的字节都在内存副本里（含本轮）⇒ 先补写前缀，本轮不再重复写。
		// ⚠ 二进制类型不建内存副本（pre 恒为空），那时本轮字节必须照常写下去。
		if len(pre) > 0 {
			_, _ = r.w.Write(pre)
			return
		}
	}
	_, _ = r.w.Write(p)
}

// Close 收尾：把文件名/大小写进 Flow。必须在 publish 之前调用。
func (r *respSpoolRun) Close() {
	if r == nil || r.done {
		return
	}
	r.done = true
	if r.w == nil {
		return
	}
	name, size, capped, ok := r.w.Close()
	if !ok {
		// 落了盘但失败（磁盘满 / 目录不可写 / 运行期关掉落盘）⇒ 如实标注，
		// 别让界面退化成「只是被截断」。
		r.f.RespBodyOmitted = "spool_failed"
		return
	}
	r.f.RespBodyFile = name
	r.f.RespBodyFileSize = size
	r.f.RespBodyFileCapped = capped
}

// ---------------------------------------------------------------------------
// 请求体落盘
// ---------------------------------------------------------------------------

// reqSpool 把请求体的完整转发字节旁路写盘（与响应侧 respSpoolRun 共用同一套
// 目录 / 预算 / 淘汰）。小请求的内存副本本身就是完整的 ⇒ 不建文件；
// 长度已知且超上限 ⇒ 第一个字节就落盘（fromStart）；长度未知 ⇒ 读满内存容量才懒启动。
//
// 与 respSpoolRun 的差异：请求体的内存副本由 bodyCaptureReader **精确**截在
// maxBodyCapture 字节，懒启动补前缀时「当前 chunk 可能只有一部分进过内存副本」——
// 所以这里按已见字节总数（seen）精确切出本轮尾部（tail），不能照抄 respSpoolRun
// 「前缀含本轮」的假设（那会丢掉或重写跨界 chunk 的尾段）。
type reqSpool struct {
	s         *Server
	f         *Flow
	prefix    func() []byte // 取当前内存副本（= bodyCaptureReader.captured，前 min(seen, need) 字节）
	fromStart bool
	need      int64 // 懒启动门槛（= maxBodyCapture，即内存副本容量）
	seen      int64 // 已见过的总字节（含本轮）

	mu     sync.Mutex // Write 与 Close 可能来自 Transport / handler 两侧
	w      *spoolWriter
	done   bool
	name   string
	size   int64
	capped bool
}

func newReqSpool(s *Server, f *Flow, contentLength int64, prefix func() []byte) *reqSpool {
	if s == nil || f == nil || s.spool == nil || !s.spool.Enabled() {
		return nil
	}
	return &reqSpool{
		s:         s,
		f:         f,
		prefix:    prefix,
		fromStart: contentLength > s.maxBodyCapture,
		need:      s.maxBodyCapture,
	}
}

// Write 在 bodyCaptureReader.Read 里对每个读到的 chunk 调一次（捕获副本更新之后）。
func (r *reqSpool) Write(p []byte) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return
	}
	r.seen += int64(len(p))
	if r.w == nil {
		if !r.fromStart && r.seen < r.need {
			return // 本 chunk 仍被内存副本完整覆盖，暂不落盘
		}
		r.w = r.s.spool.open(reqKey(r.f.ID))
		if r.w == nil {
			r.done = true
			r.f.ReqBodyOmitted = "spool_failed"
			return
		}
		if r.fromStart {
			_, _ = r.w.Write(p)
			return
		}
		// 懒启动：先补写内存副本（前 need 字节），再写本轮尾部（超出副本覆盖的部分）。
		if r.prefix != nil {
			if pre := r.prefix(); len(pre) > 0 {
				_, _ = r.w.Write(pre)
			}
		}
		if tail := r.seen - r.need; tail > 0 {
			_, _ = r.w.Write(p[int64(len(p))-tail:])
		}
		return
	}
	_, _ = r.w.Write(p)
}

// Seen 返回已见总字节（recordCaptured 记「请求体真实大小」用）。
func (r *reqSpool) Seen() int64 {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.seen
}

// Close 收尾：登记文件并把结果写进 Flow。幂等 —— Transport 读尽 body（bodyCaptureReader.Close）
// 与 handler 的 recordCaptured 都会调用，谁先谁执行、后到者空转。
func (r *reqSpool) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done {
		return
	}
	r.done = true
	if r.w == nil {
		return
	}
	name, size, capped, ok := r.w.Close()
	if !ok {
		// 落了盘但失败（磁盘满 / 目录不可写 / 运行期关掉落盘）⇒ 如实标注，
		// 别让界面退化成「只是被截断」。
		r.f.ReqBodyOmitted = "spool_failed"
		return
	}
	r.f.ReqBodyFile = name
	r.f.ReqBodyFileSize = size
	r.f.ReqBodyFileCapped = capped
}

// ---------------------------------------------------------------------------
// 活文件：ws 消息日志
// ---------------------------------------------------------------------------

// liveFile 是「边写边登记」的追加式日志文件。
//
// 与 spoolWriter（写完一次性登记）不同：ws 消息日志在会话存活期间就要被界面按需读取
// （打开即登记、大小随写入更新），预算淘汰与删除清账才能看见它。会话删除时随
// Remove(id) 连 wsKey 一起清理；淘汰回调里对 ws 键的处理见 onSpoolEvicted。
type liveFile struct {
	sp      *bodySpool
	f       *os.File
	key     string
	name    string
	maxFile int64
	mu      sync.Mutex
	written int64
	capped  bool
	failed  bool
	closed  bool
}

// openLive 创建活文件并立即登记。失败返回 nil（调用方降级为「只留预览」）。
func (sp *bodySpool) openLive(key string) *liveFile {
	if sp == nil {
		return nil
	}
	sp.mu.Lock()
	dir, enabled, maxFile := sp.dir, sp.enabled, sp.maxFile
	sp.mu.Unlock()
	if !enabled || dir == "" || key == "" {
		return nil
	}
	_ = os.MkdirAll(dir, 0o755)
	name := fmt.Sprintf("%s.%d.%s%s", key, os.Getpid(),
		strconv.FormatInt(time.Now().UnixNano(), 36), spoolFileExt)
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("ws 消息日志创建失败（本条会话正文只留预览）: %v", err)
		return nil
	}
	w := &liveFile{sp: sp, f: f, key: key, name: name, maxFile: maxFile}
	sp.mu.Lock()
	if old, ok := sp.entries[key]; ok {
		sp.total -= old.size
		if old.name != name {
			_ = os.Remove(filepath.Join(dir, old.name))
		}
	}
	sp.entries[key] = &spoolEntry{name: name, size: 0, at: time.Now()}
	if sp.live == nil {
		sp.live = make(map[string]*liveFile, 4)
	}
	if prev := sp.live[key]; prev != nil && prev != w {
		// 同一会话重建日志（罕见）：旧句柄在锁外关，避免与 Append 的锁序倒挂
		defer prev.Close()
	}
	sp.live[key] = w
	sp.mu.Unlock()
	return w
}

// Append 追加一段内容，返回（文件内偏移, 实际写入字节数）。撞单文件上限时截尾并标记。
func (w *liveFile) Append(p []byte) (int64, int) {
	if w == nil {
		return 0, 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.failed || len(p) == 0 {
		return w.written, 0
	}
	off := w.written
	q := p
	if w.maxFile > 0 && w.written+int64(len(q)) > w.maxFile {
		room := w.maxFile - w.written
		if room <= 0 {
			w.capped = true
			return off, 0
		}
		q = p[:room]
		w.capped = true
	}
	n, err := w.f.Write(q)
	if err != nil {
		w.failed = true
		return off, 0
	}
	w.written += int64(n)
	w.sp.mu.Lock()
	if e, ok := w.sp.entries[w.key]; ok && e.name == w.name {
		w.sp.total += int64(n)
		e.size += int64(n)
		e.at = time.Now()
	}
	evicted := w.sp.evictLocked(w.key)
	w.sp.mu.Unlock()
	if len(evicted) > 0 {
		if cb := w.sp.evictCallback(); cb != nil {
			cb(evicted)
		}
	}
	return off, n
}

// Capped 报告是否撞上单文件上限（界面如实标注用）。
func (w *liveFile) Capped() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.capped
}

// Close 关闭写句柄。**登记项保留** —— 会话还在列表里，日志文件仍要能被读取/下载；
// 会话删除时随 Remove(id) 一起清理。
func (w *liveFile) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	if w.f != nil {
		_ = w.f.Close()
		w.f = nil
	}
	// 从「活句柄表」摘掉（锁序 w.mu → sp.mu，与 Append 一致）
	w.sp.mu.Lock()
	if w.sp.live[w.key] == w {
		delete(w.sp.live, w.key)
	}
	w.sp.mu.Unlock()
}

// WSLogFilePath 取某条会话的 ws 消息日志文件路径（供 wsmsg 全文下发 / 历史归档）。
func (s *Server) WSLogFilePath(id string) (string, bool) {
	if s == nil || s.spool == nil {
		return "", false
	}
	return s.spool.pathKey(wsKey(id))
}

// openWSLog 为某条 ws 会话开一份消息日志（供 relayWS 挂到 wsSession 上）。
func (s *Server) openWSLog(id string) *liveFile {
	if s == nil || s.spool == nil {
		return nil
	}
	return s.spool.openLive(wsKey(id))
}
