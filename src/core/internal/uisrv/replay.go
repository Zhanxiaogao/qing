package uisrv

// 重放 / 重发 API。
//
// 端点：
//
// POST /api/replay 单条：{"ids":["f-1"]} 或 {"spec":{...}}
// 也可带 {"count":N,"delayMs":D,"intervalMs":I} 做**重复重发**
// POST /api/replay-batch 批量：{"ids":[...]} / {"specs":[...]} + {"concurrency":N}
//
// 两种入参形态是刻意保留的（`ids` 优先）：
// - **ids**：内核里就有完整会话（含被截断的 body 之外的全部原始数据），界面不必先
// 逐条取详情再回传，批量时省掉 2N 次往返。这是界面右键「重发」与多选批量的路径。
// - **spec**：界面自己给出请求内容 —— 「编辑并重发」时用户改过方法/URL/头/体，
// 内核里那份已经不是用户想发的了。
//
// 安全：写操作 ⇒ 已被 csrfGuard 要求 `Content-Type: application/json`（见 uisrv.go 注释）；
// 目标协议白名单在 proxy.Replay 里；「打到本程序自己管理端口」的自环在这里拦
// （只有 API 层知道自己的监听地址 —— 从 r.Host 就能读到）。

import (
	"qing/core/internal/i18n"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"qing/core/internal/proxy"
)

// replaySingleBody 是 POST /api/replay 的入参。
type replaySingleBody struct {
	IDs            []string          `json:"ids,omitempty"`
	Spec           *proxy.ReplaySpec `json:"spec,omitempty"`
	HistoryBatchID string            `json:"historyBatchId,omitempty"`
	HistoryFlowID  string            `json:"historyFlowId,omitempty"`
	// 重复重发（界面右键「重发 ›」子菜单与自定义弹窗）。
	// 三个都是「非默认即走重复路径」—— 全默认时保持原来的单条同步语义，
	// 这样既有调用方（与既有断言）的行为逐字节不变。
	Count      int `json:"count,omitempty"`      // 次数；<=1 视为 1
	DelayMs    int `json:"delayMs,omitempty"`    // 第一条之前等多久
	IntervalMs int `json:"intervalMs,omitempty"` // 相邻两条之间等多久
}

// replayBatchBody 是 POST /api/replay-batch 的入参。
type replayBatchBody struct {
	IDs         []string           `json:"ids,omitempty"`
	Specs       []proxy.ReplaySpec `json:"specs,omitempty"`
	Concurrency int                `json:"concurrency,omitempty"`
}

// handleReplay 重放一条请求。
func (a *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in replaySingleBody
	if !decodeJSONBody(w, r, 8<<20, &in) {
		return
	}

	// ids 优先：内核里那份就是「当初真实发出去的」
	if len(in.IDs) > 1 {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrReplayUseBatch), http.StatusBadRequest)
		return
	}
	if len(in.IDs) == 1 {
		if repeatRequested(in) {
			spec, serr := specForReplayID(a.srv, in.IDs[0], in.Spec)
			if serr != nil {
				writeJSON(w, 200, map[string]interface{}{"ok": false, "error": serr.Error()})
				return
			}
			n := a.srv.ReplayRepeatedAsync(spec, in.Count, in.DelayMs, in.IntervalMs)
			writeJSON(w, 200, map[string]interface{}{"ok": true, "scheduled": n, "async": true})
			return
		}
		res := a.srv.ReplayIDs(in.IDs, 1)
		item := res.Results[0]
		if item.Error != "" {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "error": item.Error})
			return
		}
		writeJSON(w, 200, map[string]interface{}{
			"ok":    true,
			"flow":  a.srv.FlowByID(item.FlowID),
			"error": "",
		})
		return
	}

	// 历史批次原样重放：直接按 batchId + flowId 读取历史目录中的 flow.json 与 req.bin，
	// 保证二进制、压缩体与超出内存预览上限的大请求体也能逐字节原样重发。
	if strings.TrimSpace(in.HistoryBatchID) != "" && strings.TrimSpace(in.HistoryFlowID) != "" {
		spec, serr := a.specForHistoryFlow(strings.TrimSpace(in.HistoryBatchID), strings.TrimSpace(in.HistoryFlowID))
		if serr != nil {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "error": serr.Error()})
			return
		}
		if msg := selfLoopReason(parseURLOrNil(spec.URL), r.Host); msg != "" {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "error": msg})
			return
		}
		if repeatRequested(in) {
			n := a.srv.ReplayRepeatedAsync(spec, in.Count, in.DelayMs, in.IntervalMs)
			writeJSON(w, 200, map[string]interface{}{"ok": true, "scheduled": n, "async": true})
			return
		}
		f, err := a.srv.Replay(spec)
		if err != nil {
			writeJSON(w, 200, map[string]interface{}{"ok": false, "error": err.Error(), "flow": f})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "flow": f, "error": ""})
		return
	}

	if in.Spec == nil {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrReplayNeedIdsOrSpec), http.StatusBadRequest)
		return
	}
	if msg := selfLoopReason(parseURLOrNil(in.Spec.URL), r.Host); msg != "" {
		writeJSON(w, 200, map[string]interface{}{"ok": false, "error": msg})
		return
	}
	if repeatRequested(in) {
		n := a.srv.ReplayRepeatedAsync(*in.Spec, in.Count, in.DelayMs, in.IntervalMs)
		writeJSON(w, 200, map[string]interface{}{"ok": true, "scheduled": n, "async": true})
		return
	}
	f, err := a.srv.Replay(*in.Spec)
	if err != nil {
		msg := err.Error()
		// 一条带 Error 的会话已经被记录并上屏了，这里把它一并回给界面，
		// 界面可以直接选中那条失败会话让用户看原因。
		writeJSON(w, 200, map[string]interface{}{"ok": false, "error": msg, "flow": f})
		return
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "flow": f, "error": ""})
}

// repeatRequested 判断这次请求是否要走「重复重发」。
//
// 判据是「三个参数里有任何一个离开默认值」—— 而不是只看 count：
// 用户完全可能填「次数 1 + 延时 2000ms」（只想推迟两秒再发一条），
// 那也必须走重复路径（单条同步路径不支持延时）。
func repeatRequested(in replaySingleBody) bool {
	return in.Count > 1 || in.DelayMs > 0 || in.IntervalMs > 0
}

// specForReplayID 把「按 id 重发」转成可重复使用的 spec。
//
// 为什么要这一层：ids 路径的语义是「用内核里那份完整会话重发」，
// 而重复重发需要**同一份 spec 反复用**，不能每轮都去 FlowByID 取一次
// （会话可能中途被新流量挤出列表，第二次就取不到了 —— 但第一次明明成功）。
// 所以这里一次性取出来定住。
//
// 四条前置校验与 ReplayIDs 里的**逐字一致**：同一件事在两处给出不同措辞的
// 拒绝理由，会让用户以为是两个不同的问题。
func specForReplayID(s *proxy.Server, id string, override *proxy.ReplaySpec) (proxy.ReplaySpec, error) {
	f := s.FlowByID(id)
	switch {
	case f == nil:
		return proxy.ReplaySpec{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreReplayFlowGone))
	case f.IsWebSocket:
		return proxy.ReplaySpec{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreReplayWsUnsupported))
	case f.ReqTruncated && !s.HasFullRequestBody(f):
		return proxy.ReplaySpec{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreReplayBodyTruncatedNoSpool))
	case len(f.ReqHeaders) == 0 && f.URL == "":
		return proxy.ReplaySpec{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreReplayIncompleteReq))
	}
	// 去截断：请求体优先取落盘全文（大文件走 BodyFile 流式发送）。
	spec := s.SpecFromFlowFull(f)
	// 允许调用方只覆盖「代理 / 性能模式」这两个发送侧选项（界面弹窗里能改它们）
	if override != nil {
		spec.Proxy = override.Proxy
		spec.Pool = override.Pool
	}
	return spec, nil
}

// specForHistoryFlow 从历史批次读取完整会话（含落盘的 req.bin），构造逐字节保真的重放 spec。
func (a *Server) specForHistoryFlow(batchID, flowID string) (proxy.ReplaySpec, error) {
	if a.hist == nil {
		return proxy.ReplaySpec{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreReplayHistUninit))
	}
	f, err := a.hist.Flow(batchID, flowID)
	if err != nil || f == nil {
		return proxy.ReplaySpec{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreReplayHistMissing))
	}
	switch {
	case f.IsWebSocket:
		return proxy.ReplaySpec{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreReplayWsUnsupported))
	case len(f.ReqHeaders) == 0 && f.URL == "":
		return proxy.ReplaySpec{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreReplayIncompleteReq))
	}
	spec := a.srv.SpecFromFlowFull(f)
	if spec.BodyFile == "" && strings.TrimSpace(f.ReqBodyFile) != "" {
		spec.BodyFile = f.ReqBodyFile
	}
	if f.ReqTruncated && spec.BodyFile == "" && spec.BodyB64 == "" {
		return proxy.ReplaySpec{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreReplayHistBodyTruncated))
	}
	return spec, nil
}

// handleReplayBatch 批量重放。
func (a *Server) handleReplayBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in replayBatchBody
	if !decodeJSONBody(w, r, 64<<20, &in) {
		return
	}

	if len(in.IDs) > 0 {
		writeJSON(w, 200, a.srv.ReplayIDs(in.IDs, in.Concurrency))
		return
	}
	if len(in.Specs) == 0 {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrReplayNeedIdsOrSpecs), http.StatusBadRequest)
		return
	}

	// spec 路径：逐条走单条的校验与发送，结果汇总成同一结构（保持界面只需一套渲染）
	out := proxy.ReplayBatchResult{Total: len(in.Specs), Results: make([]proxy.ReplayResult, len(in.Specs))}
	conc := in.Concurrency
	if conc < 1 {
		conc = 1
	}
	if conc > proxy.ReplayMaxConcurrency {
		conc = proxy.ReplayMaxConcurrency
	}
	sem := make(chan struct{}, conc)
	done := make(chan int, len(in.Specs))
	uiHost := r.Host
	for i, spec := range in.Specs {
		go func(i int, spec proxy.ReplaySpec) {
			defer func() { done <- i }()
			sem <- struct{}{}
			defer func() { <-sem }()
			// selfLoopReason 是纯函数，这里并发调用不会碰响应写入器
			if msg := selfLoopReason(parseURLOrNil(spec.URL), uiHost); msg != "" {
				out.Results[i] = proxy.ReplayResult{ID: strconv.Itoa(i + 1), Error: msg}
				return
			}
			f, err := a.srv.Replay(spec)
			if err != nil {
				out.Results[i] = proxy.ReplayResult{ID: strconv.Itoa(i + 1), Error: err.Error()}
				return
			}
			out.Results[i] = proxy.ReplayResult{ID: strconv.Itoa(i + 1), FlowID: f.ID}
		}(i, spec)
	}
	for range in.Specs {
		<-done
	}
	for _, x := range out.Results {
		if x.Error != "" {
			out.Failed++
		} else {
			out.OK++
		}
	}
	writeJSON(w, 200, out)
}

// decodeJSONBody 读并解析 JSON 请求体；出错时**已经**写好响应，返回 false。
func decodeJSONBody(w http.ResponseWriter, r *http.Request, max int64, dst interface{}) bool {
	raw, err := io.ReadAll(io.LimitReader(r.Body, max))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

// rejectSelfLoop 拦住「重放目标就是本程序自己的管理端口」的自环，返回非空表示要拒绝。
//
// 为什么值得单独拦一道：把抓到的请求重放到自己的管理端口上，等于让本程序去调用自己的
// /api/* —— 典型后果是把抓包开关、系统代理这类状态按抓到的那个请求改掉（若那条请求
// 恰好是 POST + application/json，csrfGuard 也拦不住，因为这是服务端自己发的）。
// 这不是安全边界（用户本来就有界面权限），而是一道**防手滑**的护栏。
//
// 判据：目标端口 == 界面自己的端口（从 r.Host 取），且两侧主机名都是回环别名或同一个主机。
// 只比端口会误伤「本机 9001 上的另一个服务」，所以两侧主机也要对得上。
//
// ⚠ 本函数是**纯函数**（不碰 http.ResponseWriter）—— 批量重放时会从多个 goroutine 调用它，
// 早期版本把 w 传进来用于报错，那会在并发路径上造成对响应写入器的数据竞争。
func selfLoopReason(target *url.URL, uiHost string) string {
	if target == nil || uiHost == "" {
		return ""
	}
	uiPort := portOfHost(uiHost)
	if uiPort == "" {
		return ""
	}
	tPort := target.Port()
	if tPort == "" {
		if strings.EqualFold(target.Scheme, "https") {
			tPort = "443"
		} else {
			tPort = "80"
		}
	}
	if tPort != uiPort {
		return ""
	}
	tHost := strings.ToLower(strings.Trim(target.Hostname(), "[]"))
	uHost := strings.ToLower(strings.Trim(hostOnly(uiHost), "[]"))
	// 目标要么就是界面所用的那个主机，要么是回环别名 —— 两者之一才会打到界面自己。
	// ⚠ 这里**不能**写成「两边任一为回环别名即可拒绝」：界面本来就跑在回环上，
	// 那样写法会让「example.com:9001」这种明显不是本机的目标也被误拦。
	if tHost != uHost && !isLoopbackAlias(tHost) {
		return ""
	}
	return i18n.TActive(i18n.KeyCoreReplaySelfLoop, "host", uiHost)
}

// parseURLOrNil 解析 URL，失败返回 nil（把「为什么解析不了」留给 proxy.Replay 报）。
func parseURLOrNil(raw string) *url.URL {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil
	}
	return u
}

// portOfHost 从 "host:port" 里取端口；没有端口返回空串。
func portOfHost(h string) string {
	i := strings.LastIndex(h, ":")
	if i < 0 || i == len(h)-1 {
		return ""
	}
	p := h[i+1:]
	if _, err := strconv.Atoi(p); err != nil {
		return ""
	}
	return p
}

// hostOnly 去掉 host:port 里的端口部分。
func hostOnly(h string) string {
	if strings.HasPrefix(h, "[") { // IPv6 字面量 [::1]:9001
		if i := strings.LastIndex(h, "]"); i >= 0 {
			return h[:i+1]
		}
	}
	if i := strings.LastIndex(h, ":"); i >= 0 {
		return h[:i]
	}
	return h
}

// isLoopbackAlias 判断是否是回环的常见写法。
func isLoopbackAlias(h string) bool {
	switch strings.Trim(h, "[]") {
	case "127.0.0.1", "localhost", "::1":
		return true
	}
	return false
}
