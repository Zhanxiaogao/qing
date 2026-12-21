package uisrv

import (
	"qing/core/internal/i18n"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"qing/core/internal/history"
	"qing/core/internal/proxy"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 历史批次搜索的分块参数。
const (
	// histSearchChunk 每次请求扫描的会话条数。23209 条 ≈ 16 块；
	// 每块返回即在前端增量上屏，全程不清空。
	histSearchChunk = 1500
	// histSearchWorkers 块内并行读 flow.json 的 worker 数。
	// 实测（本机，冷盘 13.5ms/条）：4/8/16 worker ≈108/100/103µs·条，8 以上无收益。
	histSearchWorkers = 8
	// histSearchChunkBudgetMs 块内时间预算兜底（保留参数兼容，正常块远快于此）。
	histSearchChunkBudgetMs = 800
)

// initHistory 根据当前配置创建历史库；目录 = <保存路径>\history。
//
// 一次性迁移：旧「历史目录」独立设置（config.json 的 historyDir）不再保留 —— 首次启动时
// 把旧目录搬进 <保存路径>\history（hist.MoveTo，同卷 rename 瞬时），搬成功后清掉旧字段。
func (a *Server) initHistory() {
	_, dir := a.storageRoots(a.cfg)
	legacy := strings.TrimSpace(a.cfg.HistoryDir)
	if legacy != "" && !filepath.IsAbs(legacy) && a.configPath != "" {
		legacy = filepath.Join(filepath.Dir(a.configPath), legacy)
	}
	if dir == "" {
		dir = legacy
	}
	if legacy != "" && dir != "" && filepath.Clean(legacy) != filepath.Clean(dir) {
		a.hist = history.New(legacy)
		if err := a.hist.MoveTo(dir); err != nil {
			log.Printf("历史目录并入保存路径失败（继续用旧目录）: %v", err)
			dir = legacy
		} else {
			// MoveTo 是**复制**（旧目录保留）：必须把 cfg.HistoryDir 清空并立刻落盘，
			// 否则每次启动都会把旧目录整份重拷一遍。
			a.cfg.HistoryDir = ""
			a.saveConfig()
		}
	}
	if a.hist == nil {
		a.hist = history.New(dir)
	}
	if dir != legacy {
		// 迁移完成（或本无旧目录）⇒ 旧字段作废，保存配置时不再携带它。
		a.cfg.HistoryDir = ""
	}
	a.hist.SetRetention(a.cfg.HistoryRetentionDays)
	// （启动卡 55s）：过期清理与磁盘统计预热都**不再在启动时跑**。
	// 它们都要碰整棵历史树（本机 45,127 个文件），其中预热的 Stats 还会持总锁把
	// 启动路径的 Dir 一起拖住（实测 boot phase=policy 55,129ms，窗口迟迟不出来）。
	// 现在统一挪到「首次打开历史」时做一次，见 historyWarm。
	if h := a.hist; h != nil && h.Dir() != "" {
		go h.CleanStaleTmp(5 * time.Minute)
	}
}

// historyWarm 把「启动时不必做」的两件历史重活挪到首次打开历史时做一次：
// - 过期清理：读全部批次清单，命中过期批次还要整目录 rmtree；
// - 磁盘统计预热：Stats 要 Walk 整棵历史树（本机 45,127 个文件 / 14.9s）。
//
// 后台跑、不阻塞本次响应：先让「打开历史」的列表发出去，再清理/预热。
func (a *Server) historyWarm() {
	a.histWarmOnce.Do(func() {
		h := a.hist
		if h == nil || h.Dir() == "" {
			return
		}
		go func() {
			time.Sleep(200 * time.Millisecond)
			days := h.Retention()
			StartupLog("history", "purge", "step=start", "days", days)
			n, err := h.PurgeExpired(days)
			if err != nil {
				StartupLog("history", "purge", "step=done", "days", days, "batches", n, "err", err.Error())
			} else {
				StartupLog("history", "purge", "step=done", "days", days, "batches", n)
			}
			h.Stats()
		}()
	})
}

// historyUnavailable 统一处理「历史库没准备好」。
func (a *Server) historyUnavailable(w http.ResponseWriter) bool {
	if a.hist == nil || a.hist.Dir() == "" {
		a.writeAPIError(w, nil, http.StatusServiceUnavailable, "HISTORY_DIR_UNAVAILABLE", i18n.KeyCoreErrHistoryDirUnavailable)
		return true
	}
	return false
}

// handleHistory 是 /api/history 与 /api/history/ 的总入口。
func (a *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	if a.historyUnavailable(w) {
		return
	}
	// 首次打开历史：后台补做启动时已挪走的过期清理 + 统计预热。
	// ⚠ 只在「读历史」的入口触发，不要在 save/delete 这类写入口触发 ——
	// 过期清理要拿总锁，写在退出保存路径上会把关窗拖慢。
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/history"), "/")
	if rest == "" {
		a.historyWarm()
		writeJSON(w, http.StatusOK, map[string]any{
			"config": map[string]any{
				"dir":           a.hist.Dir(),
				"retentionDays": a.hist.Retention(),
			},
			"stats": a.hist.StatsWarm(),
		})
		return
	}
	seg := strings.Split(rest, "/")
	switch seg[0] {
	case "batches":
		a.handleHistoryBatches(w, r)
	case "batch":
		a.handleHistoryBatch(w, r, seg[1:])
	case "save":
		a.handleHistorySave(w, r)
	case "import-legacy":
		a.handleHistoryImportLegacy(w, r)
	case "clear":
		a.handleHistoryClear(w, r)
	case "stats":
		writeJSON(w, http.StatusOK, a.hist.Stats())
	case "purge":
		a.handleHistoryPurge(w, r)
	case "config":
		a.handleHistoryConfig(w, r)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

// handleHistoryBatches 列出批次 + 统计 + 配置，前端一次请求就能渲染历史面板。
func (a *Server) handleHistoryBatches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	a.historyWarm() // 首次打开历史时补做清理/预热
	// 列表只回元信息：会话明细等用户点开批次时走 GET /api/history/batch/{id}。
	list, err := a.hist.ListLite()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batches": list,
		"stats":   a.hist.StatsWarm(),
		"config": map[string]any{
			"dir":           a.hist.Dir(),
			"retentionDays": a.hist.Retention(),
		},
	})
}

// handleHistoryBatch 处理 /batch/{bid}/... 下的读、改名、星标、删除。
func (a *Server) handleHistoryBatch(w http.ResponseWriter, r *http.Request, seg []string) {
	if len(seg) == 0 || strings.TrimSpace(seg[0]) == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "missing batch id"})
		return
	}
	bid := seg[0]
	if len(seg) == 1 {
		switch r.Method {
		case http.MethodGet:
			if r.URL.Query().Get("lite") == "1" {
				q := r.URL.Query()
				if q.Has("offset") || q.Has("limit") {
					offset, _ := strconv.Atoi(q.Get("offset"))
					limit, _ := strconv.Atoi(q.Get("limit"))
					if limit <= 0 {
						limit = 1000
					}
					desc := strings.EqualFold(q.Get("order"), "desc")
					raw, err := a.hist.BatchListPageRaw(bid, offset, limit, desc)
					if err != nil {
						writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
						return
					}
					w.Header().Set("Content-Type", "application/json; charset=utf-8")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write(raw)
					return
				}
				raw, err := a.hist.BatchLiteRaw(bid)
				if err != nil {
					writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
					return
				}
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(raw)
				return
			}
			b, err := a.hist.Batch(bid)
			if err != nil {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
				return
			}
			writeJSON(w, http.StatusOK, b)
		case http.MethodDelete:
			if err := a.hist.DeleteBatch(bid); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		}
		return
	}
	switch seg[1] {
	case "flow":
		a.handleHistoryFlow(w, r, bid, seg[2:])
	case "search":
		a.handleHistorySearch(w, r, bid)
	case "backfill-headers":
		a.handleHistoryBackfillHeaders(w, r, bid)
	case "rename":
		a.handleHistoryRename(w, r, bid)
	case "star":
		a.handleHistoryStar(w, r, bid)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

// handleHistoryBackfillHeaders 处理 POST /api/history/batch/{bid}/backfill-headers。
// 旧批次索引只有摘要（无头）：首次打开批次时前端触发一次，把 flow.json 里的头回填进
// batch.json（幂等：已带头 no-op 秒回）。回填后头类搜索在索引上本地即时判。
func (a *Server) handleHistoryBackfillHeaders(w http.ResponseWriter, r *http.Request, bid string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	n, err := a.hist.BackfillHeaders(bid)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "filled": n})
}

// handleHistorySearch 处理 GET /api/history/batch/{bid}/search —— 在**历史批次**里全量搜索。
//
// 为什么需要：
//
// 批次 tab 的数据源是批次索引里的摘要（正文被清空），前端的本地过滤对正文恒不命中；
// 而服务端搜索 /api/flows/search 只扫实时库（s.flows）。⇒ 历史批次里的正文搜索是**完全空白**的。
//
// 重写（用户定板：分块并行磁盘扫描 + 去 1500ms 总预算 + 去 5000 命中上限）：
//
// 旧实现一次请求扫全量，1500ms 预算在大批次上只够扫到最旧几百条就 truncated（23209 条
// 实测只扫 554 条），返回「空集 + truncated」，前端把列表整个清空 —— 即「刚搜有结果、
// 几秒后变空」的根因。
// 现在改 **cursor 分块**：每次请求扫一块（chunk 条，方向新→旧，对齐实时路径），返回
// 该块的命中 + nextCursor；前端带着 cursor 续拉直到 done。并行 worker 读 flow.json
// （冷盘 13.5ms/条 → 8 worker 实测 ≈100µs/条）。头类条件（批次索引已含头，
// 数据同构）在 worker 里直接判摘要，正文类才读 flow.json。
// 预算语义变化：budget 参数从「单次总预算」改为「**块内预算**」（到点就收块尾，cursor
// 照常推进）；不再设命中数上限 —— 列表是虚拟渲染，2 万+命中无压力（用户定板）。
func (a *Server) handleHistorySearch(w http.ResponseWriter, r *http.Request, bid string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	q := r.URL.Query()
	sq := proxy.SearchQuery{
		Q:             q.Get("q"),
		Fields:        splitSearchFields(q.Get("fields")),
		Op:            q.Get("op"),
		CaseSensitive: parseBoolParam(q.Get("cs")),
		Deep:          parseBoolParam(q.Get("deep")),
		Negate:        parseBoolParam(q.Get("negate")),
		Limit:         parseIntParam(q.Get("limit")),
		BudgetMs:      parseIntParam(q.Get("budget")),
	}
	b, err := a.hist.Batch(bid)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	// 分块参数：cursor = 下一条要扫的下标（0 起）；chunk 每块条数（<=0 → 默认 1500）。
	// budget = 块内时间预算（<=0 → 默认 800ms，到点就收块尾，cursor 推进，不算 truncated）。
	cursor := parseIntParam(q.Get("cursor"))
	if cursor < 0 {
		cursor = 0
	}
	chunk := parseIntParam(q.Get("chunk"))
	if chunk <= 0 {
		chunk = histSearchChunk
	}
	budget := time.Duration(histSearchChunkBudgetMs) * time.Millisecond
	if sq.BudgetMs > 0 {
		budget = time.Duration(sq.BudgetMs) * time.Millisecond
	}
	if cursor >= len(b.Flows) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ids": []string{}, "total": 0, "scanned": 0, "fileScanned": 0,
			"truncated": false, "done": true, "nextCursor": len(b.Flows), "totalFlows": len(b.Flows),
		})
		return
	}
	end := cursor + chunk
	if end > len(b.Flows) {
		end = len(b.Flows)
	}
	// 块内预算（budget 参数）：只约束**不涉及正文**的查询的兜底（正常远快于此）。
	// 正文类查询必须传零值 deadline：FlowSearchMatcher.Match 会把
	// deadline 传进 matchSearchFile 的逐块读盘循环，到点直接 return false —— 保留 800ms
	// 会在冷盘首块静默丢掉约 2/3 的正文命中且 truncated 恒 false（用户原始投诉复现）。
	// 正文块的时长由 chunk(1500) + worker(8) 控制（冷盘 ≈2.5s/块，前端异步续拉可接受）。
	matcher := proxy.NewFlowSearchMatcher(sq)
	deadline := time.Time{}
	if !matcher.NeedsBody() {
		deadline = time.Now().Add(budget)
	}

	// 索引头可用性：索引里**存在无头条目**时，头类查询
	// 不能只判摘要（无头条目恒不命中，静默漏）——退化成逐条读 flow.json 判（复核 N5：
	// 旧判据「任一条目有头」对混合索引会漏；改「存在无头 ⇒ 需读盘」，宁可慢不可漏）。
	// 回填后台跑完后此开关自动变 false，恢复快路径。
	indexHasHeaders := true
	for _, sum := range b.Flows {
		if sum != nil && sum.ID != "" && sum.ReqHeaders == nil && sum.RespHeaders == nil {
			indexHasHeaders = false
			break
		}
	}
	// 「这条查询在摘要上判不全」= 涉及正文（索引永远无正文）或涉及头但索引还没头。
	needFullPerFlow := matcher.NeedsBody() || (!indexHasHeaders && matcher.NeedsHeaders())

	// 块内并行：8 worker。
	// 正文类查询 deadline 为零值 ⇒ Match 内部预算判断永不触发（见上方注释，复核 P0）；
	// 非正文类查询仍有块内预算兜底。
	type hitJob struct {
		sum  *proxy.Flow
		hit  bool
		used bool
	}
	n := end - cursor
	hits := make([]*hitJob, n)
	// worker pool（复核 N2）：固定 histSearchWorkers 个 worker 从 channel 领任务，
	// **每个条目必被处理一次**——不再用 goroutine-per-item + sem 超时兜底（超时会静默
	// 丢尾部条目且 truncated 恒 false，冷盘 13.5ms/条时 2s 只够 8×2/0.0135≈1185 条，
	// 1500 条的块必丢 ~20%）。单块墙钟 = n×单条耗时/8，由 chunk 上限控制。
	var wgJobs sync.WaitGroup
	jobs := make(chan int)
	for w := 0; w < histSearchWorkers; w++ {
		wgJobs.Add(1)
		go func() {
			defer wgJobs.Done()
			for i := range jobs {
				sum := b.Flows[cursor+i]
				if sum == nil || sum.ID == "" {
					continue
				}
				// 摘要可判（头/URL/状态码等短字段且索引已带头）就不读盘；涉及正文
				// 或索引还没头（迁移窗口）⇒ 读 flow.json 全量判。
				// FlowNoLock（复核 N2）：不持 s.mu 总锁读盘 —— 8 worker 走 Flow 会把
				// 并发度退化成 1（总锁串行），且与回填/保存互相卡。
				f := sum
				if needFullPerFlow {
					if full, err := a.hist.FlowNoLock(bid, sum.ID); err == nil {
						f = full
					}
				}
				hit, used := matcher.Match(f, deadline)
				if sq.Negate {
					hit = !hit
				}
				hits[i] = &hitJob{sum: sum, hit: hit, used: used}
			}
		}()
	}
	for i := 0; i < n; i++ {
		jobs <- i
	}
	close(jobs)
	wgJobs.Wait()
	// hits 的写入全部发生在 wgJobs.Wait 返回之前（happens-before），主协程读安全。

	ids := make([]string, 0, 64)
	scanned, fileScanned := 0, 0
	for i := 0; i < n; i++ {
		h := hits[i]
		if h == nil {
			continue
		}
		scanned++
		if h.used {
			fileScanned++
		}
		if h.hit {
			ids = append(ids, h.sum.ID)
		}
	}
	// 块尾收口：deadline 只对非正文查询是真实预算（到点 Match 内部已自行放弃对应行），
	// 正文类查询（零值 deadline）本块必定完整跑完 —— cursor 推进到块尾，无静默丢命中。
	done := end >= len(b.Flows)
	writeJSON(w, http.StatusOK, map[string]any{
		"ids": ids, "total": len(ids), "scanned": scanned,
		"fileScanned": fileScanned, "truncated": false,
		"done": done, "nextCursor": end, "totalFlows": len(b.Flows),
	})
}

// handleHistoryFlow 处理 /batch/{bid}/flow/{fid}[/body|/body/decoded|/ws]。
func (a *Server) handleHistoryFlow(w http.ResponseWriter, r *http.Request, bid string, seg []string) {
	if len(seg) == 0 || strings.TrimSpace(seg[0]) == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "missing flow id"})
		return
	}
	fid := seg[0]
	if len(seg) == 1 {
		if r.Method == http.MethodDelete {
			b, err := a.hist.DeleteFlow(bid, fid)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "batch": b})
			return
		}
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		f, err := a.hist.Flow(bid, fid)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
			return
		}
		// ?lite=1 与实时详情同口径：按 64KB 门槛独立剥离两侧大正文，正文走 body/decoded。
		if strings.TrimSpace(r.URL.Query().Get("lite")) == "1" {
			writeJSON(w, http.StatusOK, liteFlowDetail(f))
			return
		}
		writeJSON(w, http.StatusOK, f)
		return
	}
	switch seg[1] {
	case "body":
		if len(seg) >= 3 && seg[2] == "decoded" {
			a.handleHistoryBodyDecoded(w, r, bid, fid)
			return
		}
		a.handleHistoryBody(w, r, bid, fid)
	case "wsmsg":
		a.handleHistoryWSMsg(w, r, bid, fid)
	case "ws":
		a.handleHistoryWS(w, r, bid, fid)
	case "sse":
		a.handleHistorySSE(w, r, bid, fid)
	case "tcp":
		a.handleHistoryTCP(w, r, bid, fid)
	case "dns":
		a.handleHistoryDNS(w, r, bid, fid)
	case "cbor":
		a.handleHistoryCBOR(w, r, bid, fid)
	case "meta":
		a.handleHistoryFlowMeta(w, r, bid, fid)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	}
}

// handleHistoryFlowMeta 更新历史会话的备注/高亮/已阅（历史批次里的编辑要真的落盘）。
func (a *Server) handleHistoryFlowMeta(w http.ResponseWriter, r *http.Request, bid, fid string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var patch map[string]any
	if !decodeJSONBody(w, r, 1<<20, &patch) {
		return
	}
	f, err := a.hist.UpdateFlowMeta(bid, fid, patch)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "flow": f})
}

// handleHistoryBody 下发归档正文的原始字节（传输态，压缩的仍是压缩的）。
// `?side=req` 时下发归档的**请求体**。
func (a *Server) handleHistoryBody(w http.ResponseWriter, r *http.Request, bid, fid string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	f, err := a.hist.Flow(bid, fid)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("side")), "req") {
		path, ok := a.hist.ReqBodyPath(bid, fid)
		if !ok {
			a.writeAPIError(w, r, http.StatusNotFound, "HISTORY_NO_REQ_BODY", i18n.KeyCoreErrHistoryNoReqBody)
			return
		}
		if ct := headerValue(f.ReqHeaders, "Content-Type"); ct != "" {
			w.Header().Set("X-Qing-Body-Type", ct)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fid+".req.bin"))
		http.ServeFile(w, r, path)
		return
	}
	path, ok := a.hist.BodyPath(bid, fid)
	if !ok {
		a.writeAPIError(w, r, http.StatusNotFound, "HISTORY_NO_BODY", i18n.KeyCoreErrHistoryNoBody)
		return
	}
	if ct := strings.TrimSpace(f.RespContentType); ct != "" {
		w.Header().Set("X-Qing-Body-Type", ct)
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", fid+".bin"))
	http.ServeFile(w, r, path)
}

// handleHistoryBodyDecoded 下发解码后的正文（响应默认；?side=req 为请求体）。
// 请求体优先读归档的 req.bin，没有则回落内存副本（旧批次/小请求）。
func (a *Server) handleHistoryBodyDecoded(w http.ResponseWriter, r *http.Request, bid, fid string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	f, err := a.hist.Flow(bid, fid)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("side")), "req") {
		if path, ok := a.hist.ReqBodyPath(bid, fid); ok {
			enc := headerValue(f.ReqHeaders, "Content-Encoding")
			body, status, msg := decodeSpooledBody(path, enc)
			if status != http.StatusOK {
				writeJSON(w, status, map[string]string{"error": msg})
				return
			}
			ct := strings.TrimSpace(headerValue(f.ReqHeaders, "Content-Type"))
			if ct == "" {
				ct = "application/octet-stream"
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Qing-Body-Captured", strconv.FormatInt(f.ReqBodyFileSize, 10))
			_, _ = w.Write(body)
			return
		}
		// 没有归档的请求体文件 ⇒ 内存副本（f.ReqBody / ReqBodyBase64 / ReqBodyRawB64）
		serveReqBodyFromMemory(w, f)
		return
	}
	path, ok := a.hist.BodyPath(bid, fid)
	if !ok {
		// 没有归档文件但内存副本有正文（旧批次/小响应/导入数据）⇒ 直接下发内存副本。
		if f.RespBody != "" || f.RespBodyBase64 != "" || f.RespBodySize == 0 {
			serveRespBodyFromMemory(w, f)
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]string{
			"code": "HISTORY_NO_RESP_BODY", "error": a.tReq(r, i18n.KeyCoreErrHistoryNoRespBody),
			"reason": "no_body_file",
		})
		return
	}
	body, status, msg := decodeSpooledBody(path, headerValue(f.RespHeaders, "Content-Encoding"))
	if status != http.StatusOK {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	ct := strings.TrimSpace(f.RespContentType)
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

// handleHistoryWS 返回归档的 WS 快照。
func (a *Server) handleHistoryWS(w http.ResponseWriter, r *http.Request, bid, fid string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	raw, err := a.hist.WS(bid, fid)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "code": "HISTORY_NO_WS_SNAPSHOT", "error": a.tReq(r, i18n.KeyCoreErrHistoryNoWsSnap), "reason": "no_ws_snapshot"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(raw)
}

func (a *Server) readHistoryFlowRawBytes(bid string, f *proxy.Flow, side string) []byte {
	const maxHistDecodeBytes = 8 * 1024 * 1024
	if f == nil {
		return nil
	}
	if side == "req" {
		if f.ReqBodyFile != "" {
			if b, err := readFilePrefix(f.ReqBodyFile, maxHistDecodeBytes); err == nil && len(b) > 0 {
				return b
			}
		} else if p, ok := a.hist.ReqBodyPath(bid, f.ID); ok {
			if b, err := readFilePrefix(p, maxHistDecodeBytes); err == nil && len(b) > 0 {
				return b
			}
		}
		for _, b64 := range []string{f.ReqBodyRawB64, f.ReqBodyBase64} {
			if b64 != "" {
				if b, err := base64.StdEncoding.DecodeString(b64); err == nil {
					return b
				}
			}
		}
		return []byte(f.ReqBody)
	}
	if f.RespBodyFile != "" {
		if b, err := readFilePrefix(f.RespBodyFile, maxHistDecodeBytes); err == nil && len(b) > 0 {
			return b
		}
	} else if p, ok := a.hist.BodyPath(bid, f.ID); ok {
		if b, err := readFilePrefix(p, maxHistDecodeBytes); err == nil && len(b) > 0 {
			return b
		}
	}
	if f.RespBodyBase64 != "" {
		if b, err := base64.StdEncoding.DecodeString(f.RespBodyBase64); err == nil {
			return b
		}
	}
	return []byte(f.RespBody)
}

func (a *Server) handleHistorySSE(w http.ResponseWriter, r *http.Request, bid, fid string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if raw, err := a.hist.SSE(bid, fid); err == nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(raw)
		return
	}
	f, err := a.hist.Flow(bid, fid)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	// 兼容未落盘 sse.json 的旧批次：从归档正文回落返回空或已捕获事件。
	events := proxy.ParseSSEBody(string(a.readHistoryFlowRawBytes(bid, f, "resp")))
	if events == nil {
		events = []proxy.SSEEvent{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events":  events,
		"open":    false,
		"total":   len(events),
		"dropped": 0,
	})
}

func (a *Server) handleHistoryTCP(w http.ResponseWriter, r *http.Request, bid, fid string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if raw, err := a.hist.TCP(bid, fid); err == nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(raw)
		return
	}
	f, err := a.hist.Flow(bid, fid)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"chunks":   []proxy.TCPChunk{},
		"open":     false,
		"total":    0,
		"dropped":  0,
		"appProto": f.AppProto,
	})
}

func (a *Server) handleHistoryDNS(w http.ResponseWriter, r *http.Request, bid, fid string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	f, err := a.hist.Flow(bid, fid)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	reqRaw := a.readHistoryFlowRawBytes(bid, f, "req")
	respRaw := a.readHistoryFlowRawBytes(bid, f, "resp")
	if len(reqRaw) == 0 {
		if qBytes, ok := proxy.ExtractDoHQueryParam(f.URL); ok {
			reqRaw = qBytes
		}
	}
	isTCP := strings.EqualFold(f.Scheme, "tcp")
	writeJSON(w, http.StatusOK, proxy.DecodeFlowDNS(reqRaw, respRaw, isTCP))
}

func (a *Server) handleHistoryCBOR(w http.ResponseWriter, r *http.Request, bid, fid string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	f, err := a.hist.Flow(bid, fid)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	side := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("side")))
	if side != "req" {
		side = "resp"
	}
	raw := a.readHistoryFlowRawBytes(bid, f, side)
	val, err := proxy.DecodeCBOR(raw)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "value": val})
}

// historySaveReq 是保存请求。前端只传会话 id，服务端从实时库取完整 Flow，
// 保证「历史里的数据 = 正式记录」，而不是前端可能被裁剪过的摘要。
// handleHistoryWSMsg 下发归档 ws 消息的完整正文。
// ws.json 的消息带 FileOff/FileLen（指向归档的 ws.bin），此处按 seq 定位 + Range 下发。
func (a *Server) handleHistoryWSMsg(w http.ResponseWriter, r *http.Request, bid, fid string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	seq, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("seq")))
	if err != nil {
		a.writeAPIError(w, r, http.StatusBadRequest, "INVALID_SEQ", i18n.KeyCoreErrInvalidSeq)
		return
	}
	raw, err := a.hist.WS(bid, fid)
	if err != nil {
		a.writeAPIError(w, r, http.StatusNotFound, "HISTORY_NO_WS_SNAPSHOT", i18n.KeyCoreErrHistoryNoWsSnap)
		return
	}
	type histWSMsg struct {
		Seq     int    `json:"seq"`
		Text    string `json:"text"`
		RawB64  string `json:"rawB64"`
		Kind    string `json:"kind"`
		Size    int    `json:"size"`
		FileOff int64  `json:"fileOff"`
		FileLen int64  `json:"fileLen"`
	}
	var snap struct {
		Messages []histWSMsg `json:"messages"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		a.writeAPIError(w, r, http.StatusInternalServerError, "WS_SNAP_PARSE_FAIL", i18n.KeyCoreErrWsSnapParseFail)
		return
	}
	var m *histWSMsg
	for i := range snap.Messages {
		if snap.Messages[i].Seq == seq {
			m = &snap.Messages[i]
			break
		}
	}
	if m == nil {
		a.writeAPIError(w, r, http.StatusNotFound, "WS_MSG_NOT_FOUND", i18n.KeyCoreErrWsMsgNotFound)
		return
	}
	if m.FileLen <= 0 {
		var raw []byte
		if m.RawB64 != "" {
			if dec, derr := base64.StdEncoding.DecodeString(m.RawB64); derr == nil {
				raw = dec
			}
		}
		if raw == nil {
			raw = []byte(m.Text)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(raw)
		return
	}
	path, ok := a.hist.WSLogPath(bid, fid)
	if !ok {
		a.writeAPIError(w, r, http.StatusNotFound, "WS_NO_LOG", i18n.KeyCoreErrWsNoLog)
		return
	}
	fh, err := os.Open(path)
	if err != nil {
		a.writeAPIError(w, r, http.StatusNotFound, "WS_LOG_READ_FAIL", i18n.KeyCoreErrWsLogReadFail)
		return
	}
	defer fh.Close()
	sec := io.NewSectionReader(fh, m.FileOff, m.FileLen)
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Qing-WS-Seq", strconv.Itoa(seq))
	w.Header().Set("X-Qing-WS-Kind", m.Kind)
	w.Header().Set("X-Qing-WS-Size", strconv.Itoa(m.Size))
	http.ServeContent(w, r, fmt.Sprintf("wsmsg-%d.bin", seq), time.Time{}, sec)
}
