package uisrv

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"qing/core/internal/history"
	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
	"strings"
	"time"
)

type historySaveReq struct {
	AppRunID  string   `json:"appRunId"`
	StartedAt int64    `json:"startedAt"`
	Reason    string   `json:"reason"`
	IDs       []string `json:"ids"`
}

// flushableFlowIDs 从内核会话摘要里挑出「可入档」的 id：剔除 nil / 空 id /
// 进行中（Pending）的会话 —— 与前端 doSave 的 `!f.pending && f.id` 过滤口径一致
// （进行中的请求退出时连响应都没有，存了也是残缺记录；它们完成后由 30s 自动
// 保存或下次 flush 收编）。
func flushableFlowIDs(sums []*proxy.Flow) []string {
	ids := make([]string, 0, len(sums))
	seen := make(map[string]bool, len(sums))
	for _, f := range sums {
		if f == nil || f.ID == "" || f.Pending || f.Incognito {
			continue
		}
		if seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		ids = append(ids, f.ID)
	}
	return ids
}

// historyFlowInputs 按 id 逐条取完整会话并连同正文/WS 附属文件打包成待归档输入
// （被实时库淘汰/清理的 id 跳过而不是写残缺记录）。handleHistorySave 与
// FlushHistoryNow 共用，保证「前端存的」和「服务端兜底存的」逐字段同源。
func (a *Server) historyFlowInputs(ids []string) []history.FlowInput {
	flows := make([]history.FlowInput, 0, len(ids))
	for _, id := range ids {
		f := a.srv.FlowByID(id)
		if f == nil || f.Incognito {
			continue // 已被实时库淘汰/清理或捕获于无痕时段，跳过归档
		}
		fi := history.FlowInput{Flow: f}
		if p, ok := a.srv.BodyFilePath(id); ok {
			fi.BodyPath = p
		}
		// 请求体 + ws 消息日志整份归档
		if p, ok := a.srv.ReqBodyFilePath(id); ok {
			fi.ReqBodyPath = p
		}
		if p, ok := a.srv.WSLogFilePath(id); ok {
			fi.WSLogPath = p
		}
		if f.WS != nil {
			if raw, err := marshalWSSnapshot(f); err == nil {
				fi.WSJSON = raw
			}
		}
		if f.SSE != nil {
			if raw, err := marshalSSESnapshot(f); err == nil {
				fi.SSEJSON = raw
			}
		}
		if f.TCP != nil {
			if raw, err := marshalTCPSnapshot(f); err == nil {
				fi.TCPJSON = raw
			}
		}
		flows = append(flows, fi)
	}
	return flows
}

// rememberHistRunRef 记录前端最近一次 /save 用的批次标识（appRunId + startedAt）。
// 前端每 30s 自动保存一次，正常退出时服务端早已见过本次运行的批次 id ——
// 服务端兜底 flush 用同一标识并入该批次，维持历史库「一次应用运行 = 一个批次」
// 的设计约定（见 history 包头注释），避免同一会话出现在两个批次里。
func (a *Server) rememberHistRunRef(appRunID string, startedAt int64) {
	if appRunID == "" {
		return
	}
	a.histRunMu.Lock()
	a.histRunID = appRunID
	if startedAt > 0 {
		a.histRunStartedAt = startedAt
	}
	a.histRunMu.Unlock()
}

// histRunRef 返回兜底 flush 应并入的批次标识；前端从未保存过（页面刚开就关，
// 自动保存一次都没跑过）时现场生成一个 run-shell-* 兜底 id。
func (a *Server) histRunRef() (string, int64) {
	a.histRunMu.Lock()
	defer a.histRunMu.Unlock()
	if a.histRunID != "" {
		return a.histRunID, a.histRunStartedAt
	}
	if a.histRunFallbackID == "" {
		a.histRunFallbackID = fmt.Sprintf("run-shell-%d-%04d", time.Now().Unix(), time.Now().UnixNano()%10000)
	}
	return a.histRunFallbackID, time.Now().UnixMilli()
}

func (a *Server) handleHistorySave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	// 无痕模式：该时段流量不写历史。
	// 这里直接返回 ok 且 added=0，**不报错** —— 前端是定时批量保存，
	// 报错会让它反复重试并弹 toast；「没保存」本身就是期望行为。
	a.cfgMu.Lock()
	incognito := a.cfg.Incognito
	a.cfgMu.Unlock()
	if incognito {
		writeJSON(w, http.StatusOK, map[string]any{
			"batch":     nil,
			"added":     0,
			"updated":   0,
			"skipped":   0,
			"total":     0,
			"incognito": true,
		})
		return
	}
	var in historySaveReq
	if !decodeJSONBody(w, r, 8<<20, &in) {
		return
	}
	// 关闭链路打点：区分「请求没到」「到了但写得慢」
	saveT0 := time.Now()
	StartupLog("close", "ev", "be-save-recv", "n", len(in.IDs))
	// 记住前端本次运行用的批次标识：退出链的服务端兜底 flush 并入同一批次
	// （一次应用运行 = 一个批次，见 rememberHistRunRef 注释）。
	a.rememberHistRunRef(in.AppRunID, in.StartedAt)
	// id 归一（TrimSpace + 去重）后交给共用的取数路径 —— 前端请求路径行为与
	// 提取前逐字节一致。
	ids := make([]string, 0, len(in.IDs))
	seen := make(map[string]bool, len(in.IDs))
	for _, id := range in.IDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	flows := a.historyFlowInputs(ids)
	if len(flows) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{
			"batch":   nil,
			"added":   0,
			"updated": 0,
			"skipped": len(ids),
			"total":   0,
		})
		return
	}
	b, res, err := a.hist.Save(history.SaveInput{
		AppRunID:  in.AppRunID,
		StartedAt: in.StartedAt,
		Reason:    in.Reason,
		Flows:     flows,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		StartupLog("close", "ev", "be-save-fail", "ms", time.Since(saveT0).Milliseconds(), "err", err.Error())
		return
	}
	StartupLog("close", "ev", "be-save-done", "ms", time.Since(saveT0).Milliseconds(),
		"added", res.Added, "upd", res.Updated, "skip", res.Skipped)
	// 只返回批次元信息（不携带全量 Flows），避免每 30 秒自动保存序列化并向前端回传几十 MB JSON。
	var meta *history.Batch
	if b != nil {
		meta = &history.Batch{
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
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"batch":   meta,
		"added":   res.Added,
		"updated": res.Updated,
		"skipped": res.Skipped,
		"total":   res.Total,
	})
}

// FlushHistoryNow 服务端权威历史落盘（mac-parity 工单 #12）：把内核内存里的全部
// 非 pending 会话一次性并入当前运行批次。调用方只有桌面壳退出链（关主窗握手 /
// 兜底路径）——它不依赖前端：前端握手（__qingFlushHistory → doSave）在 mac 上
// 不可靠（ExecJS 走 runtime-ready 闸门，工单 #8 考证结论），spec 定板「历史库
// 本就是 Go 权威落盘，前端握手尽力而为；降级路径是在 Shutdown 里补一次服务端
// flush」，本方法就是那条降级路径的正式实现（mac 上它升格为主路径）。
//
// Windows 壳不调用本方法（前端握手在 Windows 可靠工作），qingcore headless 无壳
// 更不会调 —— 现有端点与行为零变化，本方法纯增量、不经 HTTP 暴露（caps 的
// finishClose 能力位不对应任何端点，退出链只在进程内消费）。
//
// 返回值：res=nil 表示「内核无已完成会话，没有产生任何批次」（与前端
// saveCurrentBatch「没有真实流量不产生批次」 口径一致）；err 非 nil
// 表示落盘失败（磁盘不可用等）—— 调用方照常继续退出链，不得因此挂死退出。
func (a *Server) FlushHistoryNow(reason string) (*history.SaveResult, error) {
	if a.hist == nil || a.hist.Dir() == "" {
		return nil, errors.New(i18n.TActive(i18n.KeyCoreErrHistoryDirUnavailable))
	}
	// 无痕模式：退出链的兜底落盘同样跳过 —— 否则「无痕」只在
	// 定时保存里生效、退出时又被写进历史，语义自相矛盾。
	a.cfgMu.Lock()
	incognito := a.cfg.Incognito
	a.cfgMu.Unlock()
	if incognito {
		StartupLog("close", "ev", "be-flush-skip", "why", "incognito")
		return nil, nil
	}
	ids := flushableFlowIDs(a.srv.Flows())
	if len(ids) == 0 {
		StartupLog("close", "ev", "be-flush-skip", "why", "no-flows")
		return nil, nil
	}
	saveT0 := time.Now()
	runID, startedAt := a.histRunRef()
	StartupLog("close", "ev", "be-flush-recv", "n", len(ids), "batch", runID)
	_, res0, err := a.hist.Save(history.SaveInput{
		AppRunID:  runID,
		StartedAt: startedAt,
		Reason:    reason,
		Flows:     a.historyFlowInputs(ids),
	})
	if err != nil {
		StartupLog("close", "ev", "be-flush-fail", "ms", time.Since(saveT0).Milliseconds(), "err", err.Error())
		return nil, err
	}
	StartupLog("close", "ev", "be-flush-done", "ms", time.Since(saveT0).Milliseconds(),
		"added", res0.Added, "upd", res0.Updated, "skip", res0.Skipped)
	return &res0, nil
}

// marshalWSSnapshot 生成与 /api/flow/{id}/ws 同形状的快照，历史回看直接复用前端渲染。
func marshalWSSnapshot(f *proxy.Flow) ([]byte, error) {
	msgs, open, total, dropped := f.SnapshotWS(0)
	return json.Marshal(map[string]any{
		"messages": msgs,
		"open":     open,
		"total":    total,
		"dropped":  dropped,
		"holds":    f.WSHolds(),
		"state":    f.WSState(),
	})
}

func marshalSSESnapshot(f *proxy.Flow) ([]byte, error) {
	events, _, total, dropped := f.SnapshotSSE(0)
	if events == nil {
		events = []proxy.SSEEvent{}
	}
	return json.Marshal(map[string]any{
		"events":  events,
		"open":    false,
		"total":   total,
		"dropped": dropped,
	})
}

func marshalTCPSnapshot(f *proxy.Flow) ([]byte, error) {
	chunks, _, total, dropped, appProto, appSummary := f.SnapshotTCP(0)
	if chunks == nil {
		chunks = []proxy.TCPChunk{}
	}
	return json.Marshal(map[string]any{
		"chunks":     chunks,
		"open":       false,
		"total":      total,
		"dropped":    dropped,
		"appProto":   appProto,
		"appSummary": appSummary,
	})
}

func (a *Server) handleHistoryImportLegacy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var in struct {
		Batches []*history.Batch `json:"batches"`
	}
	if !decodeJSONBody(w, r, 256<<20, &in) {
		return
	}
	n, err := a.hist.ImportLegacy(in.Batches)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": n})
}

func (a *Server) handleHistoryRename(w http.ResponseWriter, r *http.Request, bid string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if !decodeJSONBody(w, r, 64<<10, &in) {
		return
	}
	b, err := a.hist.Rename(bid, in.Name)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (a *Server) handleHistoryStar(w http.ResponseWriter, r *http.Request, bid string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var in struct {
		Star bool `json:"star"`
	}
	if !decodeJSONBody(w, r, 64<<10, &in) {
		return
	}
	b, err := a.hist.Star(bid, in.Star)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func (a *Server) handleHistoryClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete && r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	keepStar := strings.TrimSpace(r.URL.Query().Get("keepStar")) == "1"
	n, err := a.hist.Clear(keepStar)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": n})
}

func (a *Server) handleHistoryPurge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	days := a.hist.Retention()
	var in struct {
		Days *int `json:"days"`
	}
	if r.ContentLength != 0 {
		if !decodeJSONBody(w, r, 64<<10, &in) {
			return
		}
		if in.Days != nil {
			days = *in.Days
		}
	}
	n, err := a.hist.PurgeExpired(days)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": n, "days": days})
}

func (a *Server) handleHistoryConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{
			"dir":           a.hist.Dir(),
			"retentionDays": a.hist.Retention(),
		})
	case http.MethodPost:
		var in struct {
			Dir           *string `json:"dir"`
			RetentionDays *int    `json:"retentionDays"`
		}
		if !decodeJSONBody(w, r, 64<<10, &in) {
			return
		}
		if in.Dir != nil {
			// （用户定板）：历史目录已并入「保存路径」，不再是独立设置项。
			// 拒绝而非静默忽略 —— 界面若还留着旧入口，必须给出明确去处。
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": a.tReq(r, i18n.KeyCoreErrHistoryDirMerged),
			})
			return
		}
		a.cfgMu.Lock()
		removed := 0
		hasRetention := in.RetentionDays != nil
		retentionDays := 0
		if hasRetention {
			retentionDays = *in.RetentionDays
			if retentionDays < 0 {
				retentionDays = 0
			}
			a.cfg.HistoryRetentionDays = retentionDays
			a.historyRetentionExplicit = true
		}
		a.cfgMu.Unlock()
		if hasRetention {
			a.hist.SetRetention(retentionDays)
			removed, _ = a.hist.PurgeExpired(retentionDays)
		}
		a.saveConfig()
		writeJSON(w, http.StatusOK, map[string]any{
			"dir":           a.hist.Dir(),
			"retentionDays": a.hist.Retention(),
			"removed":       removed,
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	}
}
