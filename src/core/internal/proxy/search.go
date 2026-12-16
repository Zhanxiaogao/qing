package proxy

// 全量会话搜索。
//
// 为什么要另起一套、不复用列表接口：
// /api/flows 为了控体积只下发 Summary（ReqHeaders/RespHeaders/ReqBody/RespBody 被清空，
// 见 proxy.go 的 Summary）。于是「搜 body / 搜请求头」在那份数据上**恒不命中** ——
// 旧的 keywordHit 就是这么变成死代码的。搜索必须回到**内部全量数据**（s.flows）取证。
//
// 性能三条（用户定板，改这里前先读）：
// 1. **新→旧**扫描：用户更关心最近发生的会话，命中上限 / 时间预算先满足近端；一旦
// len(IDs) >= Limit 或超过预算就停，并置 Truncated=true，绝不为了「扫全」卡住界面。
// 2. **逐条加锁**：整轮持 s.mu 会把抓包 goroutine 的 publish 挡在门外（表现为抓包卡顿）。
// 这里每处理一条会话只短暂持一次锁（取值 + 维护缓存），单次持锁时间有界
// （最坏 = 一次 ≤128KB 的小写 + 一次 map 写）。
// 3. **懒建截断小写缓存**：只缓存「头 + 前 64KB 正文」的小写副本（不驻留 512KB 全文）；
// 大小写敏感查询**不查缓存**（就地计算），正则类同理；缓存总预算 64MB，超了整体清空重建
// （简单有界，避免在抓包热路径上跑复杂 LRU 抢锁）。

import (
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// SearchQuery 是全量搜索的入参。零值语义：全字段(All) + contains + 大小写不敏感 + 不取反。
type SearchQuery struct {
	Q      string
	Fields []string // 空 = ["all"]；允许 all/url/method/status/reqType/reqHeader/reqBody/
	// respType/respHeader/respBody/highlight/interceptor/remark/console/server/client/host；
	// 未知名忽略；全被忽略则退化为 all。
	Op            string // contains(默认)/eq/startsWith/endsWith/wildcard/regex；其他值按 contains
	CaseSensitive bool
	Deep          bool // true = 深度搜索（正文同时做 \uXXXX Unicode 反转义匹配）
	Negate        bool // true = 返回**不匹配**的（对应前端的「不包含 / 不等于…」）
	Limit         int  // 命中上限，<=0 → searchDefaultLimit
	BudgetMs      int  // 时间预算，<=0 → searchDefaultBudget
	// IDs 非空时**只判这些 id**。
	//
	// 为什么需要：前端的服务端搜索把命中结果存成一个**快照**（state.srvFind.ids），
	// 新流量的 id 永远不在快照里 ⇒ 永不上屏（用户 报
	// 「筛选状态下流量列表不会自动刷新，要切换搜索条件才刷新」）。
	// 前端拿新流量的 id 单独问一次内核「这些 id 命中吗」，命中就补进快照。
	//
	// 语义：**nil / 空 = 不收窄**（全量扫描，与改动前逐字一致）。
	// 非空时只判这些 id，其余会话直接跳过（不计入 Scanned）。
	IDs []string
}

// SearchResult 是搜索结果。IDs 保证非 nil（前端会直接读 .length）。
type SearchResult struct {
	IDs         []string
	Scanned     int
	FileScanned int // 其中有多少条是**读落盘全文**才判定的
	Truncated   bool
}

const (
	// searchDefaultLimit 默认命中上限（与前端「未加载命中行」的展示量同量级即可）。
	searchDefaultLimit = 5000
	// searchDefaultBudget 默认时间预算：超过就停。搜索是交互式操作，宁可返回部分结果 + Truncated。
	//
	// ：300ms → **1500ms**。正文检索现在会读「落盘全文」（用户报「搜不到全部数据，
	// 尤其是请求响应体」），300ms 在几千条会话上几乎必然提前截断；1500ms 仍是交互可接受上限，
	// 界面会显示「已扫描 N 条 / 是否含落盘全文 / 是否被截断」。
	searchDefaultBudget = 1500 * time.Millisecond
	// searchBodyCacheLimit 缓存正文只留前 64KB —— 避免把 512KB 全文 ToLower 进内存。
	// ⚠ 超过 64KB 的部分不再靠缓存，而是走 searchFile 读落盘全文。
	searchBodyCacheLimit = 64 * 1024
	// searchBodyFileLimit 单文件最多读这么多字节（超大文件按前缀搜，避免一次读爆内存/预算）。
	searchBodyFileLimit = 64 << 20
	// searchFileChunk / searchFileOverlap：分块读；正则跨块命中靠 2KB 重叠兜住。
	searchFileChunk   = 256 << 10
	searchFileOverlap = 2 << 10
)

// searchCacheBudget 小写缓存的总预算（字节）。超了就整体清空重建（简单有界）。
//
// 是 var（非 const）**仅为单测**：测试里把它压到几百字节，才能在几毫秒内验证
// 「超预算会清空而非无限增长」，而不必真的堆 64MB 数据。
var searchCacheBudget int64 = 64 << 20

// searchCacheEntry 是一条会话的「头 + 前 64KB 正文 + 其余短字段」的小写副本。
//
// 只缓存**小写**形态：大小写不敏感是绝大多数搜索的默认，缓存后重复搜索不必再做一次 ToLower。
// 大小写敏感查询走「就地计算」，不读也不写缓存（理由见文件头第 3 条）。
type searchCacheEntry struct {
	fp       string   // 变更指纹；与当前会话不符即视为失效、重建
	reqHdr   []string // 小写 "Name: Value"（每条一个候选值）
	respHdr  []string
	reqBody  string // 小写，已截断到 searchBodyCacheLimit
	respBody string
	bytes    int64 // 计入 searchCacheBytes 的近似占用
}

// searchKnownFields 是合法字段名集合（与前端 findFieldValues 的分支对齐）。
var searchKnownFields = map[string]bool{
	"all": true, "url": true, "method": true, "status": true,
	"reqType": true, "reqHeader": true, "reqBody": true,
	"respType": true, "respHeader": true, "respBody": true,
	"highlight": true, "interceptor": true, "remark": true, "note": true,
	"console": true, "server": true, "client": true, "host": true,
}

// searchFieldsNeedCache 判断本次查询是否需要头/体缓存（"all" 含体，也要）。
func searchFieldsNeedCache(fields []string) bool {
	for _, f := range fields {
		switch f {
		case "all", "reqHeader", "respHeader", "reqBody", "respBody":
			return true
		}
	}
	return false
}

// normalizeSearchFields 归一化字段列表：去空白、去未知、去重；全部无效 → ["all"]。
func normalizeSearchFields(fields []string) []string {
	out := make([]string, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" || !searchKnownFields[f] || seen[f] {
			continue // 未知名/空/重复：忽略（对齐前端「未知字段返回 ['']，等于不参与有效匹配」）
		}
		seen[f] = true
		out = append(out, f)
	}
	if len(out) == 0 {
		out = []string{"all"}
	}
	return out
}

// highlighLabels / interceptorLabels 必须与 index.html 的 HL_LABELS / ITC_LABELS **逐字一致**，
// 否则「高亮 = 红色」这类搜索永远对不上（这正是本轮要消灭的那类缺陷）。
var highlightLabels = map[string]string{
	"": "无", "red": "红色", "yellow": "黄色", "green": "绿色",
	"blue": "蓝色", "teal": "青色", "strike": "划线",
}

var interceptorLabels = map[string]string{
	"gate": "网关", "rewrite": "重写", "mapLocal": "重写",
	"breakpoint": "断点", "mirror": "镜像", "script": "脚本",
}

// searchMatcher 把一次查询的算子/needle/正则编译一次，供逐条会话复用。
type searchMatcher struct {
	op     string
	cs     bool
	needle string         // 非正则算子的比较串（大小写敏感=原样，否则小写）
	re     *regexp.Regexp // wildcard/regex 的预编译；nil = 不命中（含坏正则）
}

func isRegexOp(op string) bool { return op == "wildcard" || op == "regex" }

func newSearchMatcher(q SearchQuery) *searchMatcher {
	op := strings.TrimSpace(q.Op)
	switch op {
	case "contains", "eq", "startsWith", "endsWith", "wildcard", "regex":
	default:
		op = "contains"
	}
	m := &searchMatcher{op: op, cs: q.CaseSensitive}
	switch op {
	case "wildcard":
		pat := wildcardPattern(q.Q)
		if !m.cs {
			pat = "(?i)" + pat
		}
		m.re = regexp.MustCompile(pat) // 已全部转义，不会失败
	case "regex":
		pat := q.Q
		if !m.cs {
			pat = "(?i)" + pat
		}
		// 坏正则按「无命中」处理：不报错、不影响其它会话（用户定板）。
		if re, err := regexp.Compile(pat); err == nil {
			m.re = re
		}
	default:
		if m.cs {
			m.needle = q.Q
		} else {
			m.needle = strings.ToLower(q.Q)
		}
	}
	return m
}

// wildcardPattern 把 `*`/`?` 通配符转成整串锚定的正则（与前端 wildcardToRegExp 语义一致：
// `*` = 任意串、`?` = 单字符、整串匹配）。
func wildcardPattern(pat string) string {
	var b strings.Builder
	b.WriteString("^")
	for _, r := range pat {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	return b.String()
}

// matchValue 判定单个候选值是否命中。v 的形态由 resolveSearchField 保证：
// 非正则算子且大小写不敏感时 v 已小写；正则/大小写敏感时 v 为原值。
func (m *searchMatcher) matchValue(v string) bool {
	switch m.op {
	case "wildcard", "regex":
		return m.re != nil && m.re.MatchString(v)
	case "eq":
		return v == m.needle
	case "startsWith":
		return strings.HasPrefix(v, m.needle)
	case "endsWith":
		return strings.HasSuffix(v, m.needle)
	default: // contains
		return strings.Contains(v, m.needle)
	}
}

// SearchFlows 执行全量搜索（新→旧）。
//
// 不返回 error：坏正则 = 无命中（IDs 给空集），与本项目「fail closed」的一贯取向一致。
func (s *Server) SearchFlows(q SearchQuery) SearchResult {
	limit := q.Limit
	if limit <= 0 {
		limit = searchDefaultLimit
	}
	budget := searchDefaultBudget
	if q.BudgetMs > 0 {
		budget = time.Duration(q.BudgetMs) * time.Millisecond
	}
	deadline := time.Now().Add(budget)

	fields := normalizeSearchFields(q.Fields)
	m := newSearchMatcher(q)
	// 只有「大小写不敏感 + 非深度解码 + 命中算子非正则 + 涉及头/体」时才使用/维护缓存：
	// · 正则类 / 大小写敏感 / 深度 Unicode 反转义均按原值实时计算。
	useCache := !q.CaseSensitive && !q.Deep && !isRegexOp(m.op) && searchFieldsNeedCache(fields)
	// ：正文命中判定补上「落盘全文」——内存副本只有前 64KB（缓存）/512KB（原文），
	// 更大的正文以前完全不参与搜索。这里只在「内存副本不完整 + 有落盘文件」时才读文件。
	bodyFields := searchBodyFields(fields)
	canFile := len(bodyFields) > 0 && fileCapableOp(m.op)

	res := SearchResult{IDs: []string{}}

	// 增量补搜（IDs 非空）：直接通过 s.flowIdx O(1) 定位目标会话，避免扫描数万条 s.flows 反复抢锁。
	// 按序号降序排列目标，保持与新→旧全量扫描一致的结果顺序与截断语义。
	if len(q.IDs) > 0 {
		seen := make(map[string]bool, len(q.IDs))
		candIDs := make([]string, 0, len(q.IDs))
		s.mu.RLock()
		for _, id := range q.IDs {
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			if s.flowIdx[id] != nil {
				candIDs = append(candIDs, id)
			}
		}
		s.mu.RUnlock()
		if len(candIDs) > 1 {
			// 按序号降序（新→旧）；非数字 ID 保持相对靠后
			for a := 1; a < len(candIDs); a++ {
				curID := candIDs[a]
				curSeq := flowSeqNum(curID)
				b := a - 1
				for b >= 0 && flowSeqNum(candIDs[b]) < curSeq {
					candIDs[b+1] = candIDs[b]
					b--
				}
				candIDs[b+1] = curID
			}
		}
		for _, id := range candIDs {
			hit, meta, ok := s.matchOneFlowForSearch(id, -1, fields, m, useCache, canFile, q.CaseSensitive, q.Deep)
			if !ok {
				continue
			}
			if !hit && meta.has() {
				if s.matchBodyFile(meta, m, bodyFields, q.CaseSensitive, q.Deep, deadline) {
					hit = true
					res.FileScanned++
				}
			}
			if q.Negate {
				hit = !hit
			}
			res.Scanned++
			if hit {
				res.IDs = append(res.IDs, id)
				if len(res.IDs) >= limit {
					res.Truncated = true
					return res
				}
			}
			if time.Now().After(deadline) {
				res.Truncated = true
				return res
			}
		}
		return res
	}

	s.mu.RLock()
	n := len(s.flows)
	s.mu.RUnlock()

	for i := n - 1; i >= 0; i-- {
		hit, meta, fid, ok, stop := s.matchSliceFlowForSearch(i, fields, m, useCache, canFile, q.CaseSensitive, q.Deep)
		if stop {
			break
		}
		if !ok {
			continue
		}
		// 落盘全文补搜：只读文件、不持锁；到预算就停。
		if !hit && meta.has() {
			if s.matchBodyFile(meta, m, bodyFields, q.CaseSensitive, q.Deep, deadline) {
				hit = true
				res.FileScanned++
			}
		}
		if q.Negate {
			hit = !hit
		}

		res.Scanned++
		if hit {
			res.IDs = append(res.IDs, fid)
			if len(res.IDs) >= limit {
				res.Truncated = true
				return res
			}
		}
		if time.Now().After(deadline) {
			res.Truncated = true
			return res
		}
	}
	return res
}

// matchOneFlowForSearch 按 ID 匹配单条会话（供增量补搜 O(1) 直查复用）。
func (s *Server) matchOneFlowForSearch(id string, _ int, fields []string, m *searchMatcher, useCache, canFile, cs, deep bool) (bool, bodyFileMeta, bool) {
	if !useCache {
		s.mu.RLock()
		f := s.flowIdx[id]
		if f == nil {
			s.mu.RUnlock()
			return false, bodyFileMeta{}, false
		}
		hit := matchFlowFields(f, fields, m, nil, cs, deep)
		var meta bodyFileMeta
		if !hit && canFile {
			meta = flowBodyFileMeta(f)
		}
		s.mu.RUnlock()
		return hit, meta, true
	}
	return s.matchCachedFlowByID(id, fields, m, canFile, cs, deep)
}

// matchSliceFlowForSearch 按下标匹配 s.flows[i]：缓存命中全程仅持 RLock，未命中时把 ToLower 放到锁外计算。
func (s *Server) matchSliceFlowForSearch(idx int, fields []string, m *searchMatcher, useCache, canFile, cs, deep bool) (hit bool, meta bodyFileMeta, fid string, ok bool, stop bool) {
	if !useCache {
		s.mu.RLock()
		if idx >= len(s.flows) {
			s.mu.RUnlock()
			return false, bodyFileMeta{}, "", false, true
		}
		f := s.flows[idx]
		if f == nil {
			s.mu.RUnlock()
			return false, bodyFileMeta{}, "", false, false
		}
		fid = f.ID
		hit = matchFlowFields(f, fields, m, nil, cs, deep)
		if !hit && canFile {
			meta = flowBodyFileMeta(f)
		}
		s.mu.RUnlock()
		return hit, meta, fid, true, false
	}

	s.mu.RLock()
	if idx >= len(s.flows) {
		s.mu.RUnlock()
		return false, bodyFileMeta{}, "", false, true
	}
	f := s.flows[idx]
	if f == nil {
		s.mu.RUnlock()
		return false, bodyFileMeta{}, "", false, false
	}
	fid = f.ID
	fp := searchFingerprint(f)
	if e := s.searchCache[fid]; e != nil && e.fp == fp {
		hit = matchFlowFields(f, fields, m, e, cs, deep)
		if !hit && canFile {
			meta = flowBodyFileMeta(f)
		}
		s.mu.RUnlock()
		return hit, meta, fid, true, false
	}
	// 缓存未命中：在读锁内仅拷贝轻量引用/切片副本，释放读锁后再执行耗时的 ToLower，避免阻塞抓包与详情接口。
	snap := snapshotForSearchCache(f)
	s.mu.RUnlock()

	entry := buildSearchCacheEntry(&snap, fp)

	s.mu.Lock()
	cur := s.flowIdx[fid]
	if cur == nil {
		s.mu.Unlock()
		return false, bodyFileMeta{}, "", false, false
	}
	if searchFingerprint(cur) == fp {
		s.putSearchCacheEntryLocked(fid, entry)
	} else {
		entry = s.searchCacheLocked(cur)
	}
	hit = matchFlowFields(cur, fields, m, entry, cs, deep)
	if !hit && canFile {
		meta = flowBodyFileMeta(cur)
	}
	s.mu.Unlock()
	return hit, meta, fid, true, false
}

func (s *Server) matchCachedFlowByID(fid string, fields []string, m *searchMatcher, canFile, cs, deep bool) (hit bool, meta bodyFileMeta, ok bool) {
	s.mu.RLock()
	f := s.flowIdx[fid]
	if f == nil {
		s.mu.RUnlock()
		return false, bodyFileMeta{}, false
	}
	fp := searchFingerprint(f)
	if e := s.searchCache[fid]; e != nil && e.fp == fp {
		hit = matchFlowFields(f, fields, m, e, cs, deep)
		if !hit && canFile {
			meta = flowBodyFileMeta(f)
		}
		s.mu.RUnlock()
		return hit, meta, true
	}
	snap := snapshotForSearchCache(f)
	s.mu.RUnlock()

	entry := buildSearchCacheEntry(&snap, fp)

	s.mu.Lock()
	cur := s.flowIdx[fid]
	if cur == nil {
		s.mu.Unlock()
		return false, bodyFileMeta{}, false
	}
	if searchFingerprint(cur) == fp {
		s.putSearchCacheEntryLocked(fid, entry)
	} else {
		entry = s.searchCacheLocked(cur)
	}
	hit = matchFlowFields(cur, fields, m, entry, cs, deep)
	if !hit && canFile {
		meta = flowBodyFileMeta(cur)
	}
	s.mu.Unlock()
	return hit, meta, true
}

// snapshotForSearchCache 构造只含缓存构建所需字段的轻量快照，允许在锁外安全做小写转换。
func snapshotForSearchCache(f *Flow) Flow {
	return Flow{
		ReqHeaders:  append([][2]string(nil), f.ReqHeaders...),
		RespHeaders: append([][2]string(nil), f.RespHeaders...),
		ReqBody:     f.ReqBody,
		RespBody:    f.RespBody,
	}
}

func (s *Server) putSearchCacheEntryLocked(id string, e *searchCacheEntry) {
	if s.searchCache == nil {
		s.searchCache = make(map[string]*searchCacheEntry, 256)
	}
	if old := s.searchCache[id]; old != nil {
		s.searchCacheBytes -= old.bytes
	}
	if s.searchCacheBytes+e.bytes > searchCacheBudget {
		s.searchCache = make(map[string]*searchCacheEntry, 256)
		s.searchCacheBytes = 0
	}
	s.searchCache[id] = e
	s.searchCacheBytes += e.bytes
}

// searchCacheLocked 在持 s.mu 写锁的前提下取/建某条会话的小写缓存。
func (s *Server) searchCacheLocked(f *Flow) *searchCacheEntry {
	fp := searchFingerprint(f)
	if e := s.searchCache[f.ID]; e != nil && e.fp == fp {
		return e
	}
	e := buildSearchCacheEntry(f, fp)
	if s.searchCache == nil {
		s.searchCache = make(map[string]*searchCacheEntry, 256)
	}
	// 先扣掉可能存在的旧条目，避免同一 id 反复重建导致记账虚高、过早清空。
	if old := s.searchCache[f.ID]; old != nil {
		s.searchCacheBytes -= old.bytes
	}
	if s.searchCacheBytes+e.bytes > searchCacheBudget {
		// 超预算：整体清空重建（简单有界）。清空后本条仍会写入，保证本次结果正确。
		s.searchCache = make(map[string]*searchCacheEntry, 256)
		s.searchCacheBytes = 0
	}
	s.searchCache[f.ID] = e
	s.searchCacheBytes += e.bytes
	return e
}

// buildSearchCacheEntry 构造小写缓存条目（正文截断到 searchBodyCacheLimit）。
func buildSearchCacheEntry(f *Flow, fp string) *searchCacheEntry {
	e := &searchCacheEntry{
		fp:       fp,
		reqHdr:   lowerHeaders(f.ReqHeaders),
		respHdr:  lowerHeaders(f.RespHeaders),
		reqBody:  strings.ToLower(capBody(f.ReqBody)),
		respBody: strings.ToLower(capBody(f.RespBody)),
	}
	e.bytes = int64(len(e.reqBody) + len(e.respBody))
	for _, h := range e.reqHdr {
		e.bytes += int64(len(h))
	}
	for _, h := range e.respHdr {
		e.bytes += int64(len(h))
	}
	return e
}

// searchFingerprint 是缓存失效判据：任何会让「头/体候选文本」变化的量都进来。
// 长度而非内容 —— 内容比对本身就要扫全文，得不偿失；长度变 = 一定重建，
// 长度不变而内容变（断点草稿回写 / 重写流程改正文）：由**内容边缘哈希**兜住（复核 #3）。
func searchFingerprint(f *Flow) string {
	// 复核 #3：**长度之外再加内容边缘哈希与头内容哈希** —— 断点草稿回写 / 重写流程会在原地
	// 改写 ReqBody/RespBody 或同条数改写 ReqHeaders/RespHeaders，纯长度指纹会漏判 ⇒ 缓存陈旧。
	return fmt.Sprintf("%d|%d|%d|%d|%x|%x|%x|%x|%s|%s|%s|%d",
		len(f.ReqBody), len(f.RespBody), len(f.ReqHeaders), len(f.RespHeaders),
		edgeHash(f.ReqBody), edgeHash(f.RespBody),
		headersHash(f.ReqHeaders), headersHash(f.RespHeaders),
		f.Remark, f.Highlight, strings.Join(f.Interceptors, ","), len(f.Notes))
}

func headersHash(headers [][2]string) uint64 {
	if len(headers) == 0 {
		return 0
	}
	h := fnv.New64a()
	var sep = []byte{0}
	for _, kv := range headers {
		_, _ = h.Write([]byte(kv[0]))
		_, _ = h.Write(sep)
		_, _ = h.Write([]byte(kv[1]))
		_, _ = h.Write(sep)
	}
	return h.Sum64()
}

// edgeHash 取字符串**首尾各 64 字节**做 FNV-64a —— 等长内容改写也能被指纹发现，
// 又不必扫全文（内容比对本身得不偿失）。
func edgeHash(s string) uint64 {
	const n = 64
	h := fnv.New64a()
	if len(s) <= 2*n {
		_, _ = h.Write([]byte(s))
	} else {
		_, _ = h.Write([]byte(s[:n]))
		_, _ = h.Write([]byte(s[len(s)-n:]))
	}
	return h.Sum64()
}

// capBody 把正文截断到 searchBodyCacheLimit，并退到 rune 边界（避免把多字节字符劈开）。
func capBody(s string) string {
	if len(s) <= searchBodyCacheLimit {
		return s
	}
	cut := searchBodyCacheLimit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// matchFlowFields 判定一条会话是否命中：任意字段的任意候选值命中即算命中（字段间为「或」）。
func matchFlowFields(f *Flow, fields []string, m *searchMatcher, entry *searchCacheEntry, cs, deep bool) bool {
	// lower 表示候选值应取小写形态（等价于「大小写不敏感 + 非正则」）。
	lower := !cs && !isRegexOp(m.op)
	for _, fld := range fields {
		for _, v := range resolveSearchField(f, fld, lower, entry, deep) {
			if m.matchValue(v) {
				return true
			}
		}
	}
	return false
}

// resolveSearchField 返回某字段的候选值（与前端 findFieldValues 的分支对齐）。
//
// lower=true 时：头/体优先取缓存（已小写），其余短字段就地小写；若内存正文超过 64KB 缓存上限，
// 追加完整内存正文的小写副本以消除 64KB–512KB 搜索盲区。
// lower=false 时：一律返回原值（大小写敏感查询、正则查询用），不额外截断内存正文。
func resolveSearchField(f *Flow, field string, lower bool, entry *searchCacheEntry, deep bool) []string {
	switch field {
	case "url":
		return []string{caseFold(flowURLCandidate(f), lower)}
	case "host":
		return []string{caseFold(f.Host, lower)}
	case "method":
		return []string{caseFold(f.Method, lower)}
	case "status":
		return []string{statusValue(f)}
	case "reqType":
		return []string{caseFold(reqContentType(f), lower)}
	case "respType":
		return []string{caseFold(f.RespContentType, lower)}
	case "reqHeader":
		if lower && entry != nil {
			return entry.reqHdr
		}
		return headerValues(f.ReqHeaders, lower)
	case "respHeader":
		if lower && entry != nil {
			return entry.respHdr
		}
		return headerValues(f.RespHeaders, lower)
	case "reqBody":
		return resolveBodyCandidates(f.ReqBody, lower, entry != nil, func() string { return entry.reqBody }, deep)
	case "respBody":
		return resolveBodyCandidates(f.RespBody, lower, entry != nil, func() string { return entry.respBody }, deep)
	case "highlight":
		return []string{highlightLabel(f.Highlight)}
	case "interceptor":
		return interceptorValues(f.Interceptors)
	case "remark", "note":
		return []string{caseFold(f.Remark, lower)}
	case "console":
		return consoleValues(f, lower)
	case "server":
		return hostPortValues(f.ServerIP, f.ServerPort, lower)
	case "client":
		return hostPortValues(f.ClientIP, f.ClientPort, lower)
	case "all":
		// 与前端 all 分支 1:1 对齐：完整覆盖搜索下拉全部 16 项字段（含请求/响应头与体、类型、地址、高亮、拦截器、备注、控制台）。
		// 未高亮会话不往 all 里注入「无」，避免搜「无」字命中所有未高亮流量。
		out := make([]string, 0, 16)
		appendNonEmpty := func(vals ...string) {
			for _, v := range vals {
				if v != "" {
					out = append(out, v)
				}
			}
		}
		appendNonEmpty(
			caseFold(flowURLCandidate(f), lower),
			caseFold(f.Host, lower),
			caseFold(f.Method, lower),
			statusValue(f),
			caseFold(reqContentType(f), lower),
			caseFold(f.RespContentType, lower),
			caseFold(f.Remark, lower),
		)
		if f.Highlight != "" {
			appendNonEmpty(highlightLabel(f.Highlight))
		}
		appendNonEmpty(interceptorValues(f.Interceptors)...)
		appendNonEmpty(hostPortValues(f.ServerIP, f.ServerPort, lower)...)
		appendNonEmpty(hostPortValues(f.ClientIP, f.ClientPort, lower)...)
		appendNonEmpty(consoleValues(f, lower)...)
		appendNonEmpty(resolveSearchField(f, "reqHeader", lower, entry, deep)...)
		appendNonEmpty(resolveSearchField(f, "respHeader", lower, entry, deep)...)
		appendNonEmpty(resolveSearchField(f, "reqBody", lower, entry, deep)...)
		appendNonEmpty(resolveSearchField(f, "respBody", lower, entry, deep)...)
		if len(out) == 0 {
			return []string{""}
		}
		return out
	}
	return []string{""}
}

// resolveBodyCandidates 生成正文搜索候选值：
// ① ≤64KB 且命中缓存 → 零拷贝直接复用缓存小写前缀；
// ② 64KB–512KB 内存正文 → 先给缓存前缀，再补完整内存正文，彻底消除 64KB–512KB 盲区；
// ③ deep=true 且含 \uXXXX → 追加 Unicode 反转义副本，与前端深度搜索一致。
func resolveBodyCandidates(raw string, lower, hasEntry bool, cached func() string, deep bool) []string {
	if raw == "" {
		return []string{""}
	}
	out := make([]string, 0, 3)
	if lower && hasEntry && !deep {
		c := cached()
		if len(raw) <= searchBodyCacheLimit {
			return []string{c}
		}
		if c != "" {
			out = append(out, c)
		}
		out = append(out, strings.ToLower(raw))
		return out
	}
	base := caseFold(raw, lower)
	out = append(out, base)
	if deep && strings.Contains(raw, `\u`) {
		if u := unescapeUnicode(raw); u != raw {
			out = append(out, caseFold(u, lower))
		}
	}
	return out
}

// unescapeUnicode 将文本中的 \uXXXX 反转义为对应字符（与前端 unEscapeUnicode 口径一致）。
func unescapeUnicode(s string) string {
	if !strings.Contains(s, `\u`) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if i+6 <= len(s) && s[i] == '\\' && s[i+1] == 'u' {
			if v, err := strconv.ParseUint(s[i+2:i+6], 16, 16); err == nil {
				b.WriteRune(rune(v))
				i += 6
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// caseFold 按需把字符串转小写。
func caseFold(s string, lower bool) string {
	if lower {
		return strings.ToLower(s)
	}
	return s
}

// flowURLCandidate 与前端 flowURL 一致：优先 URL，缺失时按 scheme://host+path 拼。
// 默认 scheme 取 https（与前端 `f.scheme||'https'` 对齐）。
func flowURLCandidate(f *Flow) string {
	if f.URL != "" {
		return f.URL
	}
	scheme := f.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return scheme + "://" + f.Host + f.Path
}

// statusValue 与前端 `String(f.statusCode||”)` 一致：0（进行中）对应空串。
func statusValue(f *Flow) string {
	if f.StatusCode == 0 {
		return ""
	}
	return strconv.Itoa(f.StatusCode)
}

// reqContentType 取请求头里的 Content-Type 值（`reqType` 字段口径，见前端 headerVal）。
func reqContentType(f *Flow) string {
	for _, h := range f.ReqHeaders {
		if strings.EqualFold(h[0], "content-type") {
			return h[1]
		}
	}
	return ""
}

// headerValues 把 [][2]string 拼成 "Name: Value" 与 "Name:Value" 候选值；空列表给 [""]（保证至少一个候选值）。
func headerValues(headers [][2]string, lower bool) []string {
	if len(headers) == 0 {
		return []string{""}
	}
	out := make([]string, 0, len(headers)*2)
	for _, h := range headers {
		out = append(out, caseFold(h[0]+": "+h[1], lower))
		out = append(out, caseFold(h[0]+":"+h[1], lower))
	}
	return out
}

// lowerHeaders 是 headerValues 的小写缓存版本（空头统一返回 [""]，与 headerValues 口径一致）。
func lowerHeaders(headers [][2]string) []string {
	if len(headers) == 0 {
		return []string{""}
	}
	out := make([]string, 0, len(headers)*2)
	for _, h := range headers {
		out = append(out, strings.ToLower(h[0]+": "+h[1]))
		out = append(out, strings.ToLower(h[0]+":"+h[1]))
	}
	return out
}

// hostPortValues 与前端一致：同时给「纯 IP」与「IP:端口」两个候选值。
func hostPortValues(ip string, port int, lower bool) []string {
	if ip == "" {
		return []string{""}
	}
	if port > 0 {
		return []string{caseFold(ip, lower), caseFold(ip+":"+strconv.Itoa(port), lower)}
	}
	return []string{caseFold(ip, lower)}
}

// highlightLabel 机器值 → 中文标签；未知值按「无」（与前端 HL_LABELS[...] || '无' 一致）。
func highlightLabel(v string) string {
	if l, ok := highlightLabels[v]; ok {
		return l
	}
	return "无"
}

// interceptorValues 机器值 → 中文标签并去重（rewrite 与 mapLocal 在界面上都是「重写」）。
func interceptorValues(interceptors []string) []string {
	out := make([]string, 0, len(interceptors))
	for _, k := range interceptors {
		label, ok := interceptorLabels[k]
		if !ok {
			continue
		}
		dup := false
		for _, x := range out {
			if x == label {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, label)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// consoleValues 与前端一致：Notes 各项 + Error；都空则给 [""]。
func consoleValues(f *Flow, lower bool) []string {
	out := make([]string, 0, len(f.Notes)+1)
	for _, n := range f.Notes {
		out = append(out, caseFold(n, lower))
	}
	if f.Error != "" {
		out = append(out, caseFold(f.Error, lower))
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

// SummariesByIDs 按 id 取会话摘要（不含 Body），供搜索结果里「未加载的命中行」展示。
// 与 Flows 同思路：只回 Summary，避免把 body 塞进响应。
func (s *Server) SummariesByIDs(ids []string) []*Flow {
	out := make([]*Flow, 0, len(ids))
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, id := range ids {
		if f := s.flowIdx[id]; f != nil {
			out = append(out, f.Summary())
		}
	}
	return out
}

// KeywordHit 报告某条会话（按 id）是否命中关键词（大小写不敏感的子串匹配）。
//
// 为什么需要它：/api/flows 的 q 过滤原先拿的是 Flows 的 Summary（头/体被清空），
// 于是「搜 body / 搜请求头」恒不命中。这里按 id 回到内部**全量**会话取证，
// 命中范围 = URL / Host / 请求头 / 响应头 / 请求体 / 响应体（正文与 keywordHit 同口径：
// 只搜前 64KB，避免大文本拖慢整表过滤）。
func (s *Server) KeywordHit(id, kw string) bool {
	if kw == "" {
		return true
	}
	kwl := strings.ToLower(kw)
	// 复核 #4：本函数**只读**（不碰 searchCache）—— 用 RLock。
	// 写锁会让 `/api/flows?q=` 的整表过滤把抓包 goroutine 挡住数万次（默认上限 5 万条）。
	s.mu.RLock()
	defer s.mu.RUnlock()
	f := s.flowIdx[id]
	if f == nil {
		return false
	}
	if strings.Contains(strings.ToLower(flowURLCandidate(f)), kwl) ||
		strings.Contains(strings.ToLower(f.Host), kwl) {
		return true
	}
	for _, h := range f.ReqHeaders {
		if strings.Contains(strings.ToLower(h[0]+": "+h[1]), kwl) {
			return true
		}
	}
	for _, h := range f.RespHeaders {
		if strings.Contains(strings.ToLower(h[0]+": "+h[1]), kwl) {
			return true
		}
	}
	if strings.Contains(strings.ToLower(capBody(f.ReqBody)), kwl) {
		return true
	}
	if strings.Contains(strings.ToLower(capBody(f.RespBody)), kwl) {
		return true
	}
	return false
}

// ---- 落盘正文补搜----
//
// 背景（用户报「搜索不到全部数据，尤其是请求响应体」）：
// · 缓存只留正文前 64KB；非缓存路径也只拿内存副本（≤512KB，且大正文/二进制类型可能为空）；
// · 完整字节早已落盘（RespBodyFile / ReqBodyFile），但搜索**从来没读过它**。
// 策略：内存副本完整 ⇒ 上面已判过，不读文件；不完整且算子是子串类 ⇒ 分块读文件。
// · 只读文件、不持 s.mu（读文件可能几十 ms，不能挡住抓包 publish）；
// · 分块 256KB，块间重叠 2KB（正则跨块命中）；
// · 单文件最多 64MB；每块检查一次时间预算，超时立刻放弃（外层标 Truncated）。

type bodyFileMeta struct {
	id       string
	reqFile  string
	respFile string
	reqSize  int64
	reqKept  int64
	respSize int64
	respKept int64
}

func (m bodyFileMeta) has() bool { return m.reqFile != "" || m.respFile != "" }

// flowBodyFileMeta 在持锁状态下复制「落盘正文」相关字段（只读快照，不引用切片）。
func flowBodyFileMeta(f *Flow) bodyFileMeta {
	return bodyFileMeta{
		id:       f.ID,
		reqFile:  f.ReqBodyFile,
		respFile: f.RespBodyFile,
		reqSize:  int64(f.ReqBodySize),
		reqKept:  f.ReqBodyKept,
		respSize: int64(f.RespBodySize),
		respKept: f.RespBodyKept,
	}
}

// searchBodyFields 取出「涉及正文」的字段名；all 展开成两侧正文。
func searchBodyFields(fields []string) []string {
	out := make([]string, 0, 2)
	for _, f := range fields {
		switch f {
		case "reqBody", "respBody":
			out = append(out, f)
		case "all":
			out = append(out, "reqBody", "respBody")
		}
	}
	return out
}

// fileCapableOp 只有子串类算子适合直接扫文件。
func fileCapableOp(op string) bool { return op == "contains" || op == "regex" }

// bodyFilePartial 内存副本是否不完整（不完整才值得读文件）。
func bodyFilePartial(size, kept int64) bool {
	if size <= 0 {
		return kept == 0
	}
	return kept == 0 || kept < size
}

// matchBodyFile 按字段逐个读落盘文件判定；任一命中即 true。
func (s *Server) matchBodyFile(meta bodyFileMeta, m *searchMatcher, fields []string, cs, deep bool, deadline time.Time) bool {
	for _, fld := range fields {
		var partial bool
		if fld == "respBody" {
			if meta.respFile == "" {
				continue
			}
			partial = bodyFilePartial(meta.respSize, meta.respKept)
		} else if fld == "reqBody" {
			if meta.reqFile == "" {
				continue
			}
			partial = bodyFilePartial(meta.reqSize, meta.reqKept)
		} else {
			continue
		}
		if !partial {
			continue // 内存副本完整 ⇒ 上面已判过，不重复读盘
		}
		var path string
		var ok bool
		if fld == "respBody" {
			path, ok = s.BodyFilePath(meta.id)
		} else {
			path, ok = s.ReqBodyFilePath(meta.id)
		}
		if !ok || path == "" {
			continue
		}
		if matchSearchFile(path, m, cs, deep, deadline) {
			return true
		}
	}
	return false
}

// matchSearchFile 分块读文件做匹配。needle 在 !cs 时已是小写；正则已按 cs 编译好。
func matchSearchFile(path string, m *searchMatcher, cs, deep bool, deadline time.Time) bool {
	fp, err := os.Open(path)
	if err != nil {
		return false
	}
	defer fp.Close()
	buf := make([]byte, searchFileChunk+searchFileOverlap)
	var carry []byte
	var total int64
	for total < searchBodyFileLimit {
		// deadline 零值 = 不限预算：
		// time.Now.After(零值) 恒为 true，直接判会一个字节都不读就返回不命中。
		// 实时路径 deadline 永不为零（SearchFlows 恒 Add(budget)），行为不变。
		if !deadline.IsZero() && time.Now().After(deadline) {
			return false
		}
		n, rerr := fp.Read(buf[len(carry):])
		chunk := append(append([]byte(nil), carry...), buf[len(carry):len(carry)+n]...)
		if n > 0 || len(carry) > 0 {
			if m.op == "regex" {
				if m.re != nil && m.re.Match(chunk) {
					return true
				}
				if deep && m.re != nil {
					hay := string(chunk)
					if strings.Contains(hay, `\u`) {
						if u := unescapeUnicode(hay); u != hay && m.re.MatchString(u) {
							return true
						}
					}
				}
			} else {
				hay := string(chunk)
				cmp := hay
				if !cs {
					cmp = strings.ToLower(hay)
				}
				if strings.Contains(cmp, m.needle) {
					return true
				}
				if deep && strings.Contains(hay, `\u`) {
					if u := unescapeUnicode(hay); u != hay {
						if !cs {
							u = strings.ToLower(u)
						}
						if strings.Contains(u, m.needle) {
							return true
						}
					}
				}
			}
		}
		total += int64(n)
		if rerr != nil {
			break
		}
		if len(chunk) > searchFileOverlap {
			carry = append(carry[:0], chunk[len(chunk)-searchFileOverlap:]...)
		} else {
			carry = append(carry[:0], chunk...)
		}
	}
	return false
}

// FlowSearchMatcher 是「单条会话 + 显式文件路径」的搜索器，供**历史批次**复用。
// 历史 flow 的 RespBodyFile / ReqBodyFile 是绝对路径（history.flowLocked 指回 resp.bin/req.bin），
// 实时 flow 的是 spool 文件名 ⇒ 实时路径仍走 Server.SearchFlows 的注册表解析。
type FlowSearchMatcher struct {
	fields     []string
	bodyFields []string
	m          *searchMatcher
	cs         bool
	deep       bool
	canFile    bool
}

func NewFlowSearchMatcher(q SearchQuery) *FlowSearchMatcher {
	fields := normalizeSearchFields(q.Fields)
	m := newSearchMatcher(q)
	bodyFields := searchBodyFields(fields)
	return &FlowSearchMatcher{
		fields:     fields,
		bodyFields: bodyFields,
		m:          m,
		cs:         q.CaseSensitive,
		deep:       q.Deep,
		canFile:    len(bodyFields) > 0 && fileCapableOp(m.op),
	}
}

// NeedsBody 报告本次查询是否涉及正文类字段（reqBody/respBody/all）。
// 历史批次搜索用它决定「要不要读 flow.json」：不涉及正文的查询（URL/头/状态码…）
// 在批次索引摘要上就能判完，省掉整块磁盘 IO。
func (fm *FlowSearchMatcher) NeedsBody() bool { return len(fm.bodyFields) > 0 }

// NeedsHeaders 报告本次查询是否涉及头类字段（reqHeader/respHeader/reqType/respType/all）。
// 与 NeedsBody 组合出迁移窗口判定：批次索引还没回填头时，头类查询也必须读 flow.json。
func (fm *FlowSearchMatcher) NeedsHeaders() bool {
	for _, f := range fm.fields {
		switch f {
		case "reqHeader", "respHeader", "reqType", "respType", "all":
			return true
		}
	}
	return false
}

// Match 判定一条会话；usedFile 表示这次判定读过了落盘正文。
func (fm *FlowSearchMatcher) Match(f *Flow, deadline time.Time) (hit bool, usedFile bool) {
	if f == nil {
		return false, false
	}
	if matchFlowFields(f, fm.fields, fm.m, nil, fm.cs, fm.deep) {
		return true, false
	}
	if !fm.canFile {
		return false, false
	}
	meta := flowBodyFileMeta(f)
	if !meta.has() {
		return false, false
	}
	if matchBodyFileDirect(meta, fm.m, fm.bodyFields, fm.cs, fm.deep, deadline) {
		return true, true
	}
	return false, false
}

// matchBodyFileDirect 用 meta 里的路径直接读文件（不做 spool 注册表解析）。
func matchBodyFileDirect(meta bodyFileMeta, m *searchMatcher, fields []string, cs, deep bool, deadline time.Time) bool {
	for _, fld := range fields {
		var path string
		var size, kept int64
		switch fld {
		case "respBody":
			path, size, kept = meta.respFile, meta.respSize, meta.respKept
		case "reqBody":
			path, size, kept = meta.reqFile, meta.reqSize, meta.reqKept
		default:
			continue
		}
		if path == "" {
			continue
		}
		if !filepath.IsAbs(path) {
			continue // 实时 spool 文件名：没有目录信息，交给 Server.SearchFlows 解析
		}
		if !bodyFilePartial(size, kept) {
			continue
		}
		if matchSearchFile(path, m, cs, deep, deadline) {
			return true
		}
	}
	return false
}
