// janklog.go —— 卡顿诊断日志。
//
// 目标：偶发卡顿事后可查，且日志本身**绝不拖慢应用**。
// 卡顿诊断日志设计要点：
//
// · JSONL（一行一个对象），落在 %APPDATA%\qing\logs\jank.jsonl
// · 轻量档 2MB×3、详细档 10MB×3，写满滚动删最旧
// · 异步单协程 + 队列 4096 + 每 250ms / 64 条批量 append
// · 队列满或全局限流（20 行/秒）时丢弃并计数，下次写入前补一行 dropped
// · 同签名（ev+act）10 秒内合并为一行，带 n 与 worst
// · 永不 panic、永不阻塞请求：任何失败静默
//
// 与另外两套日志的分工（别混）：
// - startup.log：启动分段 + 流量降级审计（TAG=perf），200 行自限长
// - 界面日志（A19）：CONNECT/MITM 诊断，500 条纯内存，不落盘
package uisrv

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"runtime/metrics"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"qing/core/internal/i18n"
)

const (
	jankLevelLight  = "light"
	jankLevelDetail = "detail"

	jankMaxBytesLight  int64 = 2 << 20  // 2 MB
	jankMaxBytesDetail int64 = 10 << 20 // 10 MB
	jankKeepFiles            = 3        // .jsonl + .1 + .2

	jankQueueCap    = 4096
	jankFlushCount  = 64
	jankFlushPeriod = 250 * time.Millisecond

	jankRatePerSec   = 20
	jankMergeWin     = 10 * time.Second
	jankMaxLineBytes = 8 << 10 // 单行上限，防一条异常把文件撑爆
)

var (
	jankStart  = time.Now()
	jankOnce   sync.Once
	jankCh     chan []byte
	jankLevelV atomic.Value // string
	jankFileMu sync.Mutex

	jankDroppedQueue atomic.Int64
	jankDroppedRate  atomic.Int64

	jankAggMu sync.Mutex
	jankAgg   = map[string]*jankAggEntry{}

	jankRateMu  sync.Mutex
	jankRateWin time.Time
	jankRateN   int
)

func init() { jankLevelV.Store(jankLevelLight) }

// jankPath 返回当前日志文件路径。
// 优先级：QING_JANK_LOG > QING_CONFIG_DIR（隔离实例/单测）> %APPDATA%\qing\logs > 临时目录。
func jankPath() string {
	if p := strings.TrimSpace(os.Getenv("QING_JANK_LOG")); p != "" {
		return p
	}
	if td := strings.TrimSpace(os.Getenv("QING_CONFIG_DIR")); td != "" {
		return filepath.Join(td, "logs", "jank.jsonl")
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "qing", "logs", "jank.jsonl")
	}
	return filepath.Join(os.TempDir(), "qing-jank.jsonl")
}

// JankLevelName 返回当前档位（light / detail）。
func JankLevelName() string {
	s, _ := jankLevelV.Load().(string)
	if s == "" {
		return jankLevelLight
	}
	return s
}

// SetJankLevel 切换档位。非法值一律按轻量档处理。
// 由详细档切回轻量档时把占用裁回轻量档预算（保留最新）。
func SetJankLevel(level string) {
	lv := strings.ToLower(strings.TrimSpace(level))
	if lv != jankLevelDetail {
		lv = jankLevelLight
	}
	prev := JankLevelName()
	jankLevelV.Store(lv)
	if prev == jankLevelDetail && lv == jankLevelLight {
		jankTrimTo(jankMaxBytesLight * jankKeepFiles)
	}
}

func jankMaxBytes() int64 {
	if jankMaxBytesOverride > 0 {
		return jankMaxBytesOverride
	}
	if JankLevelName() == jankLevelDetail {
		return jankMaxBytesDetail
	}
	return jankMaxBytesLight
}

// jankMaxBytesOverride 仅供单测把上限调小（0 = 用真实档位预算）。
var jankMaxBytesOverride int64

// JankEvent 记录一条后端事件（ev 为空则忽略）。
func JankEvent(ev string, kv map[string]any) {
	if strings.TrimSpace(ev) == "" {
		return
	}
	m := make(map[string]any, len(kv)+4)
	for k, v := range kv {
		m[k] = v
	}
	m["ev"] = ev
	jankEmit(m)
}

// JankProbeEnabled 报告是否允许前端挂载验收探针（QING_JANK_PROBE=1）。
// 正式版不设该变量 ⇒ 探针函数根本不存在。
func JankProbeEnabled() bool { return strings.TrimSpace(os.Getenv("QING_JANK_PROBE")) == "1" }

// jankUIVersion 返回内嵌 index.html 的 sha256 前 16 位，
// 用来回答「这份日志是哪一版前端产生的」。外部 UI（ui\index.html）优先时，这里仍是**构建内嵌**那份 ——
// 它代表二进制版本；磁盘那份的差异由启动一致性告警负责。
var (
	jankVerOnce sync.Once
	jankVer     string
)

func jankUIVersion() string {
	jankVerOnce.Do(func() {
		if b, err := uiFS.ReadFile("index.html"); err == nil {
			sum := sha256.Sum256(b)
			jankVer = hex.EncodeToString(sum[:8])
		}
	})
	return jankVer
}

// ---------------- 入口：去重 → 限流 → 入队 ----------------

type jankAggEntry struct {
	base  map[string]any
	n     int
	worst float64
	at    time.Time
}

func jankTS() string { return time.Now().Format("2006-01-02T15:04:05.000") }

// jankEmit 补齐公共头、做同签名合并与限流，然后入队。
func jankEmit(m map[string]any) {
	defer func() { _ = recover() }() // 打点绝不允许把业务带崩

	if _, ok := m["ts"]; !ok {
		m["ts"] = jankTS()
	}
	if _, ok := m["pid"]; !ok {
		m["pid"] = os.Getpid()
	}
	if _, ok := m["up"]; !ok {
		m["up"] = time.Since(jankStart).Milliseconds()
	}

	sig := jankSig(m)
	now := time.Now()

	var merged map[string]any
	jankAggMu.Lock()
	if a, ok := jankAgg[sig]; ok {
		if now.Sub(a.at) < jankMergeWin {
			a.n++
			if d := jankNum(m["d"]); d > a.worst {
				a.worst = d
			}
			// 快照与面包屑取最新一份，合并行才反映「最后一次卡顿」的现场
			if v, ok2 := m["ctx"]; ok2 {
				a.base["ctx"] = v
			}
			if v, ok2 := m["crumb"]; ok2 {
				a.base["crumb"] = v
			}
			jankAggMu.Unlock()
			return
		}
		merged = jankMergedLocked(a)
		delete(jankAgg, sig)
	}
	baseCopy := make(map[string]any, len(m))
	for k, v := range m {
		baseCopy[k] = v
	}
	jankAgg[sig] = &jankAggEntry{base: baseCopy, n: 1, worst: jankNum(m["d"]), at: now}
	jankAggMu.Unlock()

	if merged != nil {
		jankEnqueue(merged)
	}
	jankEnqueue(m)
}

func jankSig(m map[string]any) string {
	if s, ok := m["sig"].(string); ok && s != "" {
		return s
	}
	ev, _ := m["ev"].(string)
	if act, ok := m["act"].(string); ok && act != "" {
		return ev + "|" + act
	}
	return ev
}

// jankMergedLocked 生成合并行（调用方持锁）。
func jankMergedLocked(a *jankAggEntry) map[string]any {
	out := make(map[string]any, len(a.base)+2)
	for k, v := range a.base {
		out[k] = v
	}
	out["n"] = a.n
	out["merged"] = true
	if a.worst > 0 {
		out["worst"] = int64(a.worst)
	}
	return out
}

func jankNum(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	case json.Number:
		if f, err := n.Float64(); err == nil {
			return f
		}
	}
	return 0
}

// jankTakeAgg 把超过合并窗口的聚合行取出来（由写协程调用）。
func jankTakeAgg(now time.Time) [][]byte {
	var expired []map[string]any
	jankAggMu.Lock()
	for sig, a := range jankAgg {
		if now.Sub(a.at) < jankMergeWin {
			continue
		}
		expired = append(expired, jankMergedLocked(a))
		delete(jankAgg, sig)
	}
	jankAggMu.Unlock()
	if len(expired) == 0 {
		return nil
	}
	out := make([][]byte, 0, len(expired))
	for _, m := range expired {
		if line := jankMarshal(m); line != nil {
			out = append(out, line)
		}
	}
	return out
}

func jankAllow(now time.Time) bool {
	jankRateMu.Lock()
	defer jankRateMu.Unlock()
	if now.Sub(jankRateWin) >= time.Second {
		jankRateWin = now
		jankRateN = 0
	}
	if jankRateN >= jankRatePerSec {
		jankDroppedRate.Add(1)
		return false
	}
	jankRateN++
	return true
}

func jankEnqueue(m map[string]any) {
	if !jankAllow(time.Now()) {
		return
	}
	line := jankMarshal(m)
	if line == nil {
		jankDroppedQueue.Add(1) // 超长行直接丢，不留半截 JSON
		return
	}
	jankInit()
	select {
	case jankCh <- line:
	default:
		jankDroppedQueue.Add(1)
	}
}

func jankMarshal(m map[string]any) []byte {
	b, err := json.Marshal(m)
	if err != nil || len(b) == 0 {
		return nil
	}
	if len(b) > jankMaxLineBytes {
		// 超长行（异常堆栈 / UA 之类）直接丢弃：截断会切出非法 JSON，
		// 而「一行必须是合法对象」是这份日志能被脚本解析的前提。
		return nil
	}
	return b
}

// ---------------- 写协程 ----------------

func jankInit() {
	jankOnce.Do(func() {
		jankCh = make(chan []byte, jankQueueCap)
		_ = os.MkdirAll(filepath.Dir(jankPath()), 0o755)
		go jankLoop()
	})
}

func jankLoop() {
	t := time.NewTicker(jankFlushPeriod)
	defer t.Stop()
	buf := make([][]byte, 0, jankFlushCount)

	flush := func(extra ...[]byte) {
		if len(extra) > 0 {
			buf = append(buf, extra...)
		}
		if n := jankDroppedQueue.Swap(0); n > 0 {
			buf = append(buf, jankDropLine("queue", n))
		}
		if n := jankDroppedRate.Swap(0); n > 0 {
			buf = append(buf, jankDropLine("rate", n))
		}
		if len(buf) == 0 {
			return
		}
		jankWrite(buf)
		buf = buf[:0]
	}

	for {
		select {
		case line := <-jankCh:
			buf = append(buf, line)
			if len(buf) >= jankFlushCount {
				flush()
			}
		case now := <-t.C:
			flush(jankTakeAgg(now)...)
		}
	}
}

func jankDropLine(why string, n int64) []byte {
	return []byte(fmt.Sprintf(`{"ts":%q,"pid":%d,"ev":"dropped","why":%q,"n":%d}`,
		jankTS(), os.Getpid(), why, n))
}

func jankWrite(lines [][]byte) {
	defer func() { _ = recover() }()
	path := jankPath()

	jankFileMu.Lock()
	defer jankFileMu.Unlock()

	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if st, err := os.Stat(path); err == nil && st.Size() >= jankMaxBytes() {
		jankRotateLocked(path)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	var b bytes.Buffer
	for _, l := range lines {
		b.Write(l)
		b.WriteByte('\n')
	}
	_, _ = f.Write(b.Bytes())
}

// jankRotateLocked 删最旧、依次后移一档（调用方持 jankFileMu）。
func jankRotateLocked(path string) {
	_ = os.Remove(path + ".2")
	_ = os.Rename(path+".1", path+".2")
	_ = os.Rename(path, path+".1")
}

// jankTrimTo 把总占用压到 limit 以内（保留最新）。
// 顺序：删 .2 → 仍超则删 .1 → 仍超则把当前文件截到最新 2MB。
func jankTrimTo(limit int64) {
	defer func() { _ = recover() }()
	path := jankPath()

	jankFileMu.Lock()
	defer jankFileMu.Unlock()

	_ = os.Remove(path + ".2")
	var total int64
	for _, p := range []string{path, path + ".1"} {
		if st, err := os.Stat(p); err == nil {
			total += st.Size()
		}
	}
	if total > limit {
		_ = os.Remove(path + ".1")
	}
	st, err := os.Stat(path)
	if err != nil || st.Size() <= jankMaxBytesLight {
		return
	}
	jankTailTrimLocked(path, jankMaxBytesLight)
}

// jankTailTrimLocked 只保留文件末尾 keep 字节，并跳过被切断的半行。
func jankTailTrimLocked(path string, keep int64) {
	st, err := os.Stat(path)
	if err != nil || st.Size() <= keep {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		return
	}
	if _, err := f.Seek(st.Size()-keep, io.SeekStart); err != nil {
		_ = f.Close()
		return
	}
	tail, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		return
	}
	if i := bytes.IndexByte(tail, '\n'); i >= 0 && i < len(tail)-1 {
		tail = tail[i+1:]
	}
	_ = atomicWriteFile(path, tail, 0o644)
}

// jankTimed 给「重负载管理接口」加一道耗时计量：≥1s 才记一行 slow。
//
// 为什么只包 /api/flows 与 /api/flow/{id}：这两个是唯一会把**整张表 / 整个正文**
// 序列化进响应的接口，也是「界面卡一下」最常见的后端来源。
// 代理转发耗时（上游 RTT）刻意不记 —— 那是网络慢，不是 qing 卡。
func jankTimed(op string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		t0 := time.Now()
		h(w, r)
		if d := time.Since(t0); d >= time.Second {
			JankEvent("slow", map[string]any{"op": op, "ms": d.Milliseconds(), "sig": "slow-" + op})
		}
	}
}

// ---------------- 后端采样：GC 停顿 / goroutine 数 ----------------

var jankSampleOnce sync.Once

// JankStart 启动后台采样（幂等）。由 routes 调用一次。
func JankStart() {
	jankInit()
	jankSampleOnce.Do(func() {
		go jankSampleLoop()
	})
}

func jankSampleLoop() {
	sample := []metrics.Sample{{Name: "/gc/pauses:seconds"}}
	var prev []uint64
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for range t.C {
		if n := runtime.NumGoroutine(); n >= 2000 {
			JankEvent("goroutine", map[string]any{"n": n})
		}
		prev = jankGCScan(sample, prev)
	}
}

// jankGCScan 用「两次采样的桶计数差」估算最近 5 秒内的 GC 停顿。
// runtime/metrics 的 /gc/pauses 是**累计直方图**，不能直接读单次值；
// 只对差值 > 0 且桶上界 ≥20ms 的桶报一条（上界作为保守估计）。
func jankGCScan(sample []metrics.Sample, prev []uint64) []uint64 {
	defer func() { _ = recover() }()
	metrics.Read(sample)
	h := sample[0].Value.Float64Histogram()
	if h == nil || len(h.Counts) == 0 {
		return prev
	}
	if prev != nil && len(prev) == len(h.Counts) {
		for i := range h.Counts {
			d := h.Counts[i] - prev[i]
			if d == 0 || i+1 >= len(h.Buckets) {
				continue
			}
			hi := h.Buckets[i+1]
			if hi < 0.02 || math.IsInf(hi, 1) {
				continue
			}
			JankEvent("gc", map[string]any{"ms": int64(hi * 1000), "n": int64(d)})
		}
	}
	return append(prev[:0], h.Counts...)
}

// ---------------- 状态 / 清空 ----------------

// JankStatus 是设置页要显示的只读信息。
type JankStatus struct {
	Path      string `json:"path"`
	Dir       string `json:"dir"`
	Bytes     int64  `json:"bytes"`
	Limit     int64  `json:"limit"`
	Files     int    `json:"files"`
	Level     string `json:"level"`
	Probe     bool   `json:"probe"`
	Ver       string `json:"ver"`
	UpdatedMs int64  `json:"updatedMs"`
}

// JankStatusNow 统计当前日志家族的实际占用。
func JankStatusNow() JankStatus {
	path := jankPath()
	limit := jankMaxBytes() * jankKeepFiles

	jankFileMu.Lock()
	defer jankFileMu.Unlock()

	st := JankStatus{Path: path, Dir: filepath.Dir(path), Limit: limit, Level: JankLevelName(), Probe: JankProbeEnabled(), Ver: jankUIVersion()}
	var newest int64
	for _, p := range []string{path, path + ".1", path + ".2"} {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		st.Files++
		st.Bytes += fi.Size()
		if fi.ModTime().UnixMilli() > newest {
			newest = fi.ModTime().UnixMilli()
		}
	}
	st.UpdatedMs = newest
	return st
}

// JankClear 清空整个日志家族，并留一行 cleared 记录清除前的总量。
// 返回清除前的字节数、文件数与行数。
func JankClear() (int64, int, int) {
	path := jankPath()
	jankFileMu.Lock()
	defer jankFileMu.Unlock()

	var totalBytes int64
	var files, lines int
	for _, p := range []string{path, path + ".1", path + ".2"} {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		files++
		totalBytes += fi.Size()
		if f, err := os.Open(p); err == nil {
			buf := make([]byte, 256<<10)
			for {
				n, err := f.Read(buf)
				if n > 0 {
					lines += bytes.Count(buf[:n], []byte{'\n'})
				}
				if err != nil {
					break
				}
			}
			_ = f.Close()
		}
	}

	_ = os.Remove(path + ".2")
	_ = os.Remove(path + ".1")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644); err == nil {
		line := fmt.Sprintf(`{"ts":%q,"pid":%d,"ev":"cleared","by":"user","bytes":%d,"files":%d,"lines":%d}`,
			jankTS(), os.Getpid(), totalBytes, files, lines)
		_, _ = f.WriteString(line + "\n")
		_ = f.Close()
	}
	return totalBytes, files, lines
}

// ---------------- HTTP 接口 ----------------

// handleJank 接收前端事件（POST JSON）。
//
// 契约：
//
// POST /api/jank {"ev":"loaf","d":312,"sig":"renderFlowRow",...}
// 200 {"ok":true}
// 400 请求体不是合法 JSON / 缺 ev
func (a *Server) handleJank(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false})
		return
	}
	var m map[string]any
	dec := json.NewDecoder(io.LimitReader(r.Body, 32<<10))
	if err := dec.Decode(&m); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyErrInvalidJson)})
		return
	}
	ev, _ := m["ev"].(string)
	if strings.TrimSpace(ev) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrMissingEv)})
		return
	}
	// 隐私红线：不接受请求内容类字段（正文/头/完整 URL 已在采集侧就不采集，
	// 这里再兜一道，防止以后有人顺手把 body 塞进来）。
	for _, k := range []string{"body", "reqBody", "respBody", "headers", "url", "cookie", "token"} {
		delete(m, k)
	}
	// pid / up 一律由服务端决定：同一进程内所有窗口的时间轴才可比。
	// 前端自己的页面运行时长放 wup（只出现在 session 行）。
	delete(m, "pid")
	delete(m, "up")
	jankEmit(m)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleJankStatus 返回设置页要显示的只读信息（含探针开关，前端据此决定挂不挂探针）。
func (a *Server) handleJankStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false})
		return
	}
	st := JankStatusNow()
	// 界面指纹：对实际生效的 dist 清单求值——磁盘热重载换了产物，
	// 这里跟着变，排障时能分辨卡顿日志对应哪一版新前端。无产物（空清单）时
	// 保持旧语义：内嵌 index.html 的指纹。
	if fp := a.distFingerprint(); fp != "" {
		st.Ver = fp
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "path": st.Path, "dir": st.Dir, "bytes": st.Bytes, "limit": st.Limit,
		"files": st.Files, "level": st.Level, "probe": st.Probe, "ver": st.Ver, "updatedMs": st.UpdatedMs,
	})
}

// handleJankClear 清空日志并留一行 cleared（记录清除前的总量）。
func (a *Server) handleJankClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false})
		return
	}
	bytesBefore, files, lines := JankClear()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "bytes": bytesBefore, "files": files, "lines": lines,
	})
}

// handleJankTail 返回当前日志文件末尾 n 行（只读，n 上限 200）。
//
// 为什么需要：UI 回归的断言跑在**页面上下文**里，没有 fs，只能通过接口确认
// 「刚才那次主线程卡死真的被记录下来了」。只读、只回尾部、单行截断，与 A19 的
// /api/logs 同一信任边界（都是本机管理接口）。
func (a *Server) handleJankTail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false})
		return
	}
	n := 50
	if v := r.URL.Query().Get("n"); v != "" {
		if k, err := strconv.Atoi(v); err == nil {
			n = k
		}
	}
	if n < 1 {
		n = 1
	}
	if n > 200 {
		n = 200
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "lines": jankTail(n)})
}

func jankTail(n int) []string {
	path := jankPath()

	jankFileMu.Lock()
	defer jankFileMu.Unlock()

	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	s := strings.TrimRight(string(b), "\n")
	if s == "" {
		return nil
	}
	all := strings.Split(s, "\n")
	if len(all) > n {
		all = all[len(all)-n:]
	}
	out := make([]string, 0, len(all))
	for _, l := range all {
		if len(l) > 4096 {
			l = l[:4096]
		}
		out = append(out, l)
	}
	return out
}
