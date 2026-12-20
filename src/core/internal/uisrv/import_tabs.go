package uisrv

// 「文件标签」内存托管（打开 HAR / .flow 文件后常驻内存的只读会话集）。
//
// 为什么需要它：导入的文件不在内核实时列表里，也不属于历史批次 —— 界面要把它们
// 当成一个能搜索、能看正文、能导出、能喂给 AI 的标签页，就必须有一份服务端的
// 权威副本。这里只负责**读和改内存**，绝不回写用户磁盘上的原始文件。
//
// 生命周期：打开时按内容嗅探（HAR / .flow）；同一路径重复打开复用同一个 id，
// 避免界面因为重新选文件而多出重复标签。内存导入（粘贴文本）用 MemoryOnly 标记。

import (
	"qing/core/internal/i18n"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"qing/core/internal/proxy"
)

// importFileMax 是单个导入文件的上限，与 HAR 导入端点的读取上限保持一致。
const importFileMax = 128 << 20

// importTab 是一个文件标签的内存状态。
type importTab struct {
	ID         string
	Name       string
	Path       string
	Kind       string
	MemoryOnly bool
	Flows      []*proxy.Flow
	ByID       map[string]*proxy.Flow
	Warnings   []string
}

// importTabStore 保护所有文件标签。order 记录打开顺序，让「按 id 找会话」这类
// 跨标签查找有确定结果（map 遍历顺序随机，会让同名 f-1 命中不稳定）。
type importTabStore struct {
	mu     sync.RWMutex
	tabs   map[string]*importTab
	byPath map[string]string
	order  []string
}

func newImportTabStore() *importTabStore {
	return &importTabStore{
		tabs:   make(map[string]*importTab),
		byPath: make(map[string]string),
	}
}

// normPathKey 把同一文件的不同写法收敛成同一个键。
// Windows 路径大小写不敏感，不折成小写会让「同一个文件选两次」变成两个标签。
func normPathKey(path string) string {
	clean := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

func importPathID(key string) string {
	return "file:" + importIDHex(key)
}

func importIDHex(key string) string {
	sum := sha1.Sum([]byte(key))
	return hex.EncodeToString(sum[:6])
}

// OpenPath 读取磁盘上的 HAR / .flow 文件并挂成一个文件标签。
//
// missing=true 表示文件不存在（由 handler 转成「未找到文件」提示），
// 其它读/解析错误通过 err 返回。
func (s *importTabStore) OpenPath(idHint, path, nameHint string) (tab *importTab, missing bool, err error) {
	st, statErr := os.Stat(path)
	if statErr != nil {
		if os.IsNotExist(statErr) {
			return nil, true, nil
		}
		return nil, false, statErr
	}
	if st.IsDir() {
		return nil, false, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreImpIsDir, "path", path))
	}
	if st.Size() > importFileMax {
		return nil, false, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreImpFileTooBig, "mb", importFileMax>>20))
	}
	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		return nil, false, readErr
	}
	flows, kind, warnings, parseErr := parseImportContent(raw, "")
	if parseErr != nil {
		return nil, false, parseErr
	}
	assignImportFlowIDs(flows)

	key := normPathKey(path)
	name := strings.TrimSpace(nameHint)
	if name == "" {
		name = filepath.Base(path)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	id := strings.TrimSpace(idHint)
	if id == "" {
		if existing, ok := s.byPath[key]; ok {
			id = existing
		} else {
			id = importPathID(key)
		}
	}
	// 同一路径只能绑定一个标签：用新 id 恢复重启状态时，清掉同路径的旧绑定。
	if oldID, ok := s.byPath[key]; ok && oldID != id {
		s.dropLocked(oldID)
	}
	// 同一个 id 指向了别的路径时，旧路径的反查也要一起清掉。
	if prev, ok := s.tabs[id]; ok && prev.Path != "" {
		if pk := normPathKey(prev.Path); s.byPath[pk] == id {
			delete(s.byPath, pk)
		}
	}
	tab = &importTab{
		ID:         id,
		Name:       name,
		Path:       path,
		Kind:       kind,
		MemoryOnly: false,
		Flows:      flows,
		ByID:       buildImportFlowIndex(flows),
		Warnings:   warnings,
	}
	s.tabs[id] = tab
	s.byPath[key] = id
	s.ensureOrderLocked(id)
	return tab, false, nil
}

// OpenMemory 把界面直接送来的文本挂成内存标签（不在磁盘上留任何东西）。
func (s *importTabStore) OpenMemory(text, nameHint, kindHint string) (*importTab, error) {
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreImpNoContent))
	}
	flows, kind, warnings, err := parseImportContent([]byte(text), strings.TrimSpace(kindHint))
	if err != nil {
		return nil, err
	}
	assignImportFlowIDs(flows)

	name := strings.TrimSpace(nameHint)
	if name == "" {
		name = i18n.TActive(i18n.KeyCoreImpMemName)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	base := "file:mem-" + importIDHex("mem:"+text)
	id := base
	for n := 2; ; n++ {
		if _, exists := s.tabs[id]; !exists {
			break
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
	tab := &importTab{
		ID:         id,
		Name:       name,
		Path:       "",
		Kind:       kind,
		MemoryOnly: true,
		Flows:      flows,
		ByID:       buildImportFlowIndex(flows),
		Warnings:   warnings,
	}
	s.tabs[id] = tab
	s.ensureOrderLocked(id)
	return tab, nil
}

// Get 返回标签指针；不存在时为 nil。
func (s *importTabStore) Get(id string) *importTab {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tabs[id]
}

// Flow 返回标签内的一条会话；不存在时为 nil。
func (s *importTabStore) Flow(id, fid string) *proxy.Flow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if t := s.tabs[id]; t != nil {
		return t.ByID[fid]
	}
	return nil
}

// Delete 释放一个标签；返回是否真的删掉了。
func (s *importTabStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tabs[id]; !ok {
		return false
	}
	s.dropLocked(id)
	return true
}

// DeleteFlow 只从内存标签里移除一条会话，**不改**用户磁盘上的原始文件。
func (s *importTabStore) DeleteFlow(id, fid string) (count int, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.tabs[id]
	if t == nil {
		return 0, false
	}
	if _, exists := t.ByID[fid]; !exists {
		return len(t.Flows), true
	}
	delete(t.ByID, fid)
	next := t.Flows[:0]
	for _, f := range t.Flows {
		if f == nil || f.ID == fid {
			continue
		}
		next = append(next, f)
	}
	t.Flows = next
	return len(t.Flows), true
}

// UpdateFlowMeta 只改内存标签里的高亮/备注/已阅。
func (s *importTabStore) UpdateFlowMeta(id, fid string, patch map[string]any) (*proxy.Flow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.tabs[id]
	if t == nil {
		return nil, fmt.Errorf("not found")
	}
	f := t.ByID[fid]
	if f == nil {
		return nil, fmt.Errorf("not found")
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
	return f, nil
}

// Search 在内存标签里做与历史搜索同口径的匹配。
// cursor/chunk 由 HTTP 层接受（前端按历史接口的协议传参），内存标签一次扫完即可。
func (s *importTabStore) Search(id string, sq proxy.SearchQuery) (ids []string, totalFlows, scanned, fileScanned int, ok bool) {
	s.mu.RLock()
	t := s.tabs[id]
	var flows []*proxy.Flow
	if t != nil {
		flows = append(flows, t.Flows...)
	}
	s.mu.RUnlock()
	if t == nil {
		return nil, 0, 0, 0, false
	}
	matcher := proxy.NewFlowSearchMatcher(sq)
	ids = make([]string, 0, 64)
	for _, f := range flows {
		if f == nil {
			continue
		}
		hit, used := matcher.Match(f, time.Time{})
		if sq.Negate {
			hit = !hit
		}
		scanned++
		if used {
			fileScanned++
		}
		if hit {
			ids = append(ids, f.ID)
		}
	}
	return ids, len(flows), scanned, fileScanned, true
}

// FindFlowByID 跨标签按会话 id 查找（AI 等只知道 id 的调用方用）。
func (s *importTabStore) FindFlowByID(fid string) *proxy.Flow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, id := range s.order {
		if t := s.tabs[id]; t != nil {
			if f := t.ByID[fid]; f != nil {
				return f
			}
		}
	}
	return nil
}

func (s *importTabStore) dropLocked(id string) {
	t := s.tabs[id]
	if t == nil {
		return
	}
	if t.Path != "" {
		if pk := normPathKey(t.Path); s.byPath[pk] == id {
			delete(s.byPath, pk)
		}
	}
	delete(s.tabs, id)
	for i, v := range s.order {
		if v == id {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
}

func (s *importTabStore) ensureOrderLocked(id string) {
	for _, v := range s.order {
		if v == id {
			return
		}
	}
	s.order = append(s.order, id)
}

func buildImportFlowIndex(flows []*proxy.Flow) map[string]*proxy.Flow {
	idx := make(map[string]*proxy.Flow, len(flows))
	for _, f := range flows {
		if f != nil && f.ID != "" {
			idx[f.ID] = f
		}
	}
	return idx
}

func assignImportFlowIDs(flows []*proxy.Flow) {
	for i, f := range flows {
		if f == nil {
			continue
		}
		f.ID = fmt.Sprintf("f-%d", i+1)
	}
}

// parseImportContent 按内容嗅探 HAR / qing .flow；hint 为界面明确告知的类型时优先按它解析。
func parseImportContent(raw []byte, hint string) ([]*proxy.Flow, string, []string, error) {
	if hint == "har" {
		var hf harFile
		if err := json.Unmarshal(raw, &hf); err != nil {
			return nil, "", nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreImpNotJson, "err", err))
		}
		if len(hf.Log.Entries) == 0 {
			return nil, "", nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreImpHarNoEntries))
		}
		flows, warns := harToFlows(&hf)
		return flows, "har", warns, nil
	}
	if hint == "flow" {
		flows, err := flowFileToFlows(raw)
		if err != nil {
			return nil, "", nil, err
		}
		return flows, "flow", []string{}, nil
	}
	var hf harFile
	if err := json.Unmarshal(raw, &hf); err == nil && len(hf.Log.Entries) > 0 {
		flows, warns := harToFlows(&hf)
		return flows, "har", warns, nil
	}
	if flows, err := flowFileToFlows(raw); err == nil {
		return flows, "flow", []string{}, nil
	}
	return nil, "", nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreImpUnrecognized))
}

// liteFlows 复制会话并剥离大正文字段（列表/打开响应只需要元数据）。
func liteFlows(flows []*proxy.Flow) []*proxy.Flow {
	out := make([]*proxy.Flow, 0, len(flows))
	for _, f := range flows {
		if f == nil {
			continue
		}
		c := *f
		c.ReqBody = ""
		c.ReqBodyRawB64 = ""
		c.ReqBodyBase64 = ""
		c.RespBody = ""
		c.RespBodyBase64 = ""
		out = append(out, &c)
	}
	return out
}

// ---- HTTP 端点 ----

type importTabOpenReq struct {
	ID   string `json:"id"`
	Path string `json:"path"`
	Name string `json:"name"`
	Text string `json:"text"`
	Kind string `json:"kind"`
}

func (a *Server) handleImportTabOpen(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		a.writeAPIError(w, r, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", i18n.KeyCoreErrPostOnly)
		return
	}
	var in importTabOpenReq
	if !decodeJSONBody(w, r, importFileMax, &in) {
		return
	}
	if a.importTabs == nil {
		a.writeAPIError(w, r, http.StatusServiceUnavailable, "FILE_TABS_UNINIT", i18n.KeyCoreErrFileTabsUninit)
		return
	}
	var (
		tab *importTab
		err error
	)
	if strings.TrimSpace(in.Path) != "" {
		var missing bool
		tab, missing, err = a.importTabs.OpenPath(in.ID, in.Path, in.Name)
		if missing {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok": false, "missing": true, "path": in.Path, "code": "FILE_NOT_FOUND", "error": a.tReq(r, i18n.KeyCoreErrFileNotFound, "path", in.Path),
			})
			return
		}
	} else {
		tab, err = a.importTabs.OpenMemory(in.Text, in.Name, in.Kind)
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"id":         tab.ID,
		"name":       tab.Name,
		"path":       tab.Path,
		"kind":       tab.Kind,
		"memoryOnly": tab.MemoryOnly,
		"count":      len(tab.Flows),
		"warnings":   tab.Warnings,
		"flows":      liteFlows(tab.Flows),
	})
}

// handleImportTab 处理 /api/import/tab/{id}[/...]。
func (a *Server) handleImportTab(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/import/tab/")
	seg := strings.Split(rest, "/")
	id := strings.TrimSpace(seg[0])
	if id == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "missing tab id"})
		return
	}
	if a.importTabs == nil {
		a.writeAPIError(w, r, http.StatusServiceUnavailable, "FILE_TABS_UNINIT", i18n.KeyCoreErrFileTabsUninit)
		return
	}
	if len(seg) == 1 {
		switch r.Method {
		case http.MethodGet:
			a.handleImportTabGet(w, r, id)
		case http.MethodDelete:
			a.importTabs.Delete(id)
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		}
		return
	}
	switch seg[1] {
	case "search":
		a.handleImportTabSearch(w, r, id)
	case "flow":
		if len(seg) < 3 || strings.TrimSpace(seg[2]) == "" {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "missing flow id"})
			return
		}
		fid := seg[2]
		if len(seg) == 3 {
			a.handleImportTabFlow(w, r, id, fid)
			return
		}
		switch seg[3] {
		case "meta":
			a.handleImportTabFlowMeta(w, r, id, fid)
		case "body":
			if len(seg) >= 5 && seg[4] == "decoded" {
				a.handleImportTabBodyDecoded(w, r, id, fid)
				return
			}
			a.handleImportTabBody(w, r, id, fid)
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		}
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
	}
}

func (a *Server) handleImportTabGet(w http.ResponseWriter, r *http.Request, id string) {
	tab := a.importTabs.Get(id)
	if tab == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	flows := tab.Flows
	if strings.TrimSpace(r.URL.Query().Get("lite")) == "1" {
		flows = liteFlows(tab.Flows)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"id":         tab.ID,
		"name":       tab.Name,
		"path":       tab.Path,
		"kind":       tab.Kind,
		"memoryOnly": tab.MemoryOnly,
		"count":      len(tab.Flows),
		"flows":      flows,
	})
}

func (a *Server) handleImportTabSearch(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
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
	ids, totalFlows, scanned, fileScanned, ok := a.importTabs.Search(id, sq)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	// 内存标签一次扫完：cursor/chunk 只为兼容历史搜索的协议（前端可能原样带参）。
	_ = parseIntParam(q.Get("cursor"))
	_ = parseIntParam(q.Get("chunk"))
	writeJSON(w, http.StatusOK, map[string]any{
		"ids": ids, "total": len(ids), "scanned": scanned, "fileScanned": fileScanned,
		"truncated": false, "done": true, "nextCursor": totalFlows, "totalFlows": totalFlows,
	})
}

func (a *Server) handleImportTabFlow(w http.ResponseWriter, r *http.Request, id, fid string) {
	switch r.Method {
	case http.MethodDelete:
		count, ok := a.importTabs.DeleteFlow(id, fid)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": count})
	case http.MethodGet:
		f := a.importTabs.Flow(id, fid)
		if f == nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
			return
		}
		if strings.TrimSpace(r.URL.Query().Get("lite")) == "1" {
			writeJSON(w, http.StatusOK, liteFlowDetail(f))
			return
		}
		writeJSON(w, http.StatusOK, f)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
	}
}

func (a *Server) handleImportTabFlowMeta(w http.ResponseWriter, r *http.Request, id, fid string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var patch map[string]any
	if !decodeJSONBody(w, r, 1<<20, &patch) {
		return
	}
	f, err := a.importTabs.UpdateFlowMeta(id, fid, patch)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "flow": f})
}

func (a *Server) handleImportTabBody(w http.ResponseWriter, r *http.Request, id, fid string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	f := a.importTabs.Flow(id, fid)
	if f == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("side")), "req") {
		raw := reqRawBytes(f)
		if len(raw) == 0 {
			a.writeAPIError(w, r, http.StatusNotFound, "NO_REQ_BODY_BYTES", i18n.KeyCoreErrNoReqBodyBytes)
			return
		}
		ct := resolvePreviewContentType("", headerValue(f.ReqHeaders, "Content-Type"), f.URL, f.Path)
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Content-Disposition", "inline")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(raw)))
		_, _ = w.Write(raw)
		return
	}
	var raw []byte
	if f.RespBodyBase64 != "" {
		b, err := base64.StdEncoding.DecodeString(f.RespBodyBase64)
		if err != nil {
			a.writeAPIError(w, r, http.StatusUnprocessableEntity, "RESP_BASE64_FAIL", i18n.KeyCoreErrRespBase64Fail)
			return
		}
		raw = b
	} else {
		raw = []byte(f.RespBody)
	}
	ct := resolvePreviewContentType("", f.RespContentType, f.URL, f.Path)
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(raw)))
	_, _ = w.Write(raw)
}

func (a *Server) handleImportTabBodyDecoded(w http.ResponseWriter, r *http.Request, id, fid string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	f := a.importTabs.Flow(id, fid)
	if f == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not found"})
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("side")), "req") {
		serveReqBodyFromMemoryReq(w, r, f)
		return
	}
	serveRespBodyFromMemory(w, f)
}
