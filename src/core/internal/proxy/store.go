package proxy

import (
	"io"
	"net/http"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// subChanBuf：订阅通道缓冲。
// 为什么：突发（整页几十~几百个请求几乎同时完成）时界面来不及消费就会**静默丢弃**
// 「完成」事件，表现为那几行一直停在「进行中」。放大只是多占几十 KB 指针，
// 不改变丢弃语义 —— **不改成阻塞**：阻塞会把抓包主流程拖慢（见 publish 内注释）。
const subChanBuf = 4096

// Subscribe 订阅实时流量。返回的 channel 在流量到达时会收到 Flow。
func (s *Server) Subscribe() chan *Flow {
	ch := make(chan *Flow, subChanBuf)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	return ch
}

// DroppedEvents 返回订阅通道「慢消费被丢弃」的累计条数（进程内只增不减）。
// 供 /api/perf-stats 暴露给前端做观测；正常情况应长期为 0。
func (s *Server) DroppedEvents() int64 { return s.subDrop.Load() }

// Unsubscribe 取消订阅。
func (s *Server) Unsubscribe(ch chan *Flow) {
	s.mu.Lock()
	if _, ok := s.subs[ch]; ok {
		delete(s.subs, ch)
		close(ch)
	}
	s.mu.Unlock()
}

// Flows 返回所有已捕获的会话（摘要，不含 Body）。
func (s *Server) Flows() []*Flow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*Flow, len(s.flows))
	for i, f := range s.flows {
		out[i] = f.Summary()
	}
	return out
}

// Clear 清空已捕获的会话。
//
// 修复（BUG-6）：原实现 `s.flows = s.flows[:0]` 是在原底层数组上原地截断。
// 该切片容量可达 maxFlows(5000)，即使逻辑长度归零，底层数组仍被 Server
// 长期持有 —— 每个元素的指针（含 512KB 的 Body 字符串）都无法被 GC 回收，
// 表现为「清空列表后内存不下降」。改为分配全新的空切片，让旧数组整体释放。
func (s *Server) Clear() {
	// 「未捕获连接」计数与列表同生命周期：清空会话时一并归零，
	// 免得徽标上挂着上一轮的数字，误导用户以为现在还有东西没抓到。
	ResetUncapturedCount()
	s.mu.Lock()
	// 记录清空水位：所有在此次 Clear 之前已经分配 ID 的在途会话（seq <= clearedSeq），
	// 即使稍后才返回响应并调用 publish / finishPending，也不得再回流进列表或 SSE。
	s.clearedSeq = atomic.LoadUint64(&s.seq)
	s.deletedInFlight = nil
	s.flows = make([]*Flow, 0, 256)
	s.flowIdx = make(map[string]*Flow, 256)
	s.flowBytes = 0
	// 会话清空后旧缓存全部失效：一并清掉，避免占着 64MB 预算却搜不到任何会话。
	s.searchCache = make(map[string]*searchCacheEntry, 256)
	s.searchCacheBytes = 0
	s.mu.Unlock()
	// 正文文件与会话同生命周期（清空列表 = 没有任何会话能再引用这些文件）。
	if s.spool != nil {
		s.spool.Clear()
	}
	// 清空大批量会话后主动向 OS 归还空闲堆页，避免任务管理器内存长期虚高。
	debug.FreeOSMemory()
}

// ClearedSeq 返回最近一次 Clear() 时的会话序号水位，供前端同步拦截清空前已缓冲的旧 SSE 帧。
func (s *Server) ClearedSeq() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.clearedSeq
}

// flowSeqNum 解析 "f-<N>" 形式的会话 ID 为数字序号；非标准 ID 返回 0。
func flowSeqNum(id string) uint64 {
	if !strings.HasPrefix(id, "f-") {
		return 0
	}
	n, err := strconv.ParseUint(id[2:], 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// isFlowDiscardedLocked 判断某会话 ID 是否已被清空水位或单条删除墓碑拦截。
// 调用方必须已持有 s.mu（读锁或写锁）。
func (s *Server) isFlowDiscardedLocked(id string) bool {
	if seq := flowSeqNum(id); seq > 0 && seq <= s.clearedSeq {
		return true
	}
	if s.deletedInFlight != nil {
		if _, ok := s.deletedInFlight[id]; ok {
			return true
		}
	}
	return false
}

// dropSearchCacheLocked 在持 s.mu 写锁时摘除某条会话的搜索缓存并扣减字节计数。
func (s *Server) dropSearchCacheLocked(id string) {
	if e, ok := s.searchCache[id]; ok {
		delete(s.searchCache, id)
		if e != nil {
			s.searchCacheBytes -= e.bytes
			if s.searchCacheBytes < 0 {
				s.searchCacheBytes = 0
			}
		}
	}
}

// shrinkFlowsLocked 在批量淘汰或删除后释放过度冗余的底层切片数组，避免长跑峰值容量长期驻留。
// 调用方必须已持有 s.mu 写锁。
func (s *Server) shrinkFlowsLocked() {
	if cap(s.flows) <= 2048 || len(s.flows) >= cap(s.flows)/4 {
		return
	}
	newCap := len(s.flows) * 2
	if newCap < 256 {
		newCap = 256
	}
	shrunk := make([]*Flow, len(s.flows), newCap)
	copy(shrunk, s.flows)
	s.flows = shrunk
}

// OnTunnelClose 隧道关闭时按 ID 更新字节数/时长并再次推送。
// 会话若已因上限被淘汰则静默忽略。
func (s *Server) OnTunnelClose(id string, up, down int64, d time.Duration, errMsg string) {
	s.mu.Lock()
	if s.isFlowDiscardedLocked(id) {
		s.mu.Unlock()
		return
	}
	f, ok := s.flowIdx[id]
	if !ok {
		s.mu.Unlock()
		return
	}
	f.ReqSize = int(up)
	f.RespSize = int(down)
	f.TotalSize = int(up) + int(down)
	f.DurationMs = d.Milliseconds()
	f.Error = errMsg
	// 完整性修复 #5：快照必须在锁内取。原实现解锁后才调 f.Summary，
	// 同一 Flow 可能正被别的 goroutine 写字段 → 数据竞争 + 可能发布出撕裂数据。
	sum := f.Summary()
	// 修（与 publish 同源，属漏改）：**发送也必须在锁内**。
	// 原实现是「锁内取快照 → 解锁 → 锁外发送」，而 Unsubscribe 是在**锁内** close(ch)
	// —— 两者一撞就是 `send on closed channel` panic；本包没有 recover，会把整个
	// 抓包内核打崩（触发条件：SOCKS5/4 隧道关闭 socks5.go:392 / socks4.go:203
	// 恰好撞上界面关闭 /api/flows/stream 订阅）。
	// 发送是 non-blocking（select/default），持锁期间不会阻塞，所以没有额外代价 ——
	// 与 publish 内的同款写法保持一致。
	for ch := range s.subs {
		select {
		case ch <- sum:
		default: // 订阅者来不及消费则丢弃，避免阻塞隧道关闭流程
			s.subDrop.Add(1) // 同上：只计数
		}
	}
	s.mu.Unlock()
}

func (s *Server) snapshotRules() []*Rule {
	if v := s.rulesCache.Load(); v != nil {
		return v.([]*Rule)
	}
	return nil
}

// MaxFlows 返回当前会话保留上限（0 = 不限制）。
func (s *Server) MaxFlows() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.maxFlows
}

// SetFlowBytesBudget 设置会话「长期驻留字节」预算（n<0 归零；n==0 = 关闭，默认）。
// 从关闭切到启用时**重算一次总量**（O(n)，仅切换时），避免旧总量失真。
func (s *Server) SetFlowBytesBudget(n int64) {
	if n < 0 {
		n = 0
	}
	s.mu.Lock()
	s.flowBytesBudget = n
	if n > 0 {
		var tot int64
		for _, f := range s.flows {
			tot += flowMemBytes(f)
		}
		s.flowBytes = tot
	} else {
		s.flowBytes = 0
	}
	s.mu.Unlock()
}

// FlowBytesBudget 返回当前字节预算（0 = 关闭）。
func (s *Server) FlowBytesBudget() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.flowBytesBudget
}

// flowMemBytes 估算一条会话**长期驻留**的字节数。
// **近似**即可（只要与真实占用单调正相关）：结构体（840B 实测）+ 头/trailer 的近似固定开销 + 各正文字节。
// 量级参考：典型 ≈ 11KB/条、1.0MB（512KB 体）、2.3MB（含 base64）—— 见 memfootprint_test.go。
const flowFixedOverhead = 1536

// SetIncognito 同步无痕模式开关到抓包内核，用于在抓包发生时为会话打上无痕归档隔离标记。
func (s *Server) SetIncognito(on bool) {
	s.incognito.Store(on)
}

// Incognito 返回当前是否处于无痕抓包时段。
func (s *Server) Incognito() bool {
	return s.incognito.Load()
}

func flowMemBytes(f *Flow) int64 {
	if f == nil {
		return 0
	}
	n := int64(flowFixedOverhead)
	n += int64(len(f.ReqBody) + len(f.RespBody) + len(f.ReqBodyRawB64) + len(f.ReqBodyBase64) + len(f.RespBodyBase64))
	if f.SSE != nil {
		n += f.SSE.MemBytes()
	}
	for _, h := range f.ReqHeaders {
		n += int64(len(h[0]) + len(h[1]) + 32)
	}
	for _, h := range f.RespHeaders {
		n += int64(len(h[0]) + len(h[1]) + 32)
	}
	return n
}

// publishStarted 在**请求刚被接管**时先上屏一条「进行中」的会话。
//
// 为什么必须有它：原先所有转发路径都只在**响应写完之后**才 publish，列表里因此只有
// 「已完成」的会话 —— 请求在飞的那段时间列表是空的，而一次页面加载的几十个请求又几乎
// 同时完成，观感就是「一次冒出好几条」（自验实测：行出现时刻 − 请求开始 = 2017ms，恰好
// 等于那条请求 2 秒的时长；见 tools/ui-verify/assert_perf35d.js）。
//
// 发出去的是**副本**：publish 会把指针登记进 s.flows / flowIdx，并在锁内取 Summary 下发，
// 而后续处理会在**不持锁**的情况下继续写 f 的字段 —— 直接提前登记 f 本身，订阅者与
// /api/flows 就可能读到撕裂数据（与「完整性修复 #5」同源）。
// ReqHeaders 单独复制一份：规则引擎可能就地改这一片，副本不能与它共享底层数组。
//
// 收尾时各路径照旧 publish(f)：ID 相同 ⇒ 走「原地更新」分支，列表里那一行被替换成最终状态。
func (s *Server) publishStarted(f *Flow) {
	if f == nil || f.Hidden {
		return
	}
	snap := *f
	if len(f.ReqHeaders) > 0 {
		snap.ReqHeaders = append([][2]string(nil), f.ReqHeaders...)
	}
	snap.Pending = true
	s.publish(&snap)
}

// finishPending 是「进行中」的兜底：handler 返回时如果这条会话在库里**仍是**进行中
// （说明某个 return 分支漏了 publish），就用当前已知字段补发一次收尾，免得列表里留下一条
// 永远「进行中」的僵尸行。已正常收尾的那条不带 Pending，这里直接跳过（不会重复发布）。
func (s *Server) finishPending(f *Flow) {
	if f == nil {
		return
	}
	s.mu.RLock()
	discarded := s.isFlowDiscardedLocked(f.ID)
	cur := s.flowIdx[f.ID]
	still := !discarded && cur != nil && cur.Pending
	s.mu.RUnlock()
	if !still {
		return
	}
	f.Pending = false
	s.publish(f)
}

// FlowByID 按 id 取完整会话（含 Body），供详情面板按需拉取。
func (s *Server) FlowByID(id string) *Flow {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if f := s.flowIdx[id]; f != nil {
		// 完整性修复 #4：必须返回深拷贝。直接吐内部指针会让详情面板的 JSON
		// 序列化与抓包 goroutine 的字段写入并发访问同一结构体（数据竞争 +
		// 可能序列化出撕裂的 Headers 切片）。
		return cloneFlow(f)
	}
	return nil
}

// cloneFlow 复制一条 Flow 供跨 goroutine 只读使用：切片字段必须另开底层数组，
// 否则 append 到原切片仍可能改写共享数组。
func cloneFlow(f *Flow) *Flow {
	if f == nil {
		return nil
	}
	c := *f
	c.ReqHeaders = append([][2]string(nil), f.ReqHeaders...)
	c.RespHeaders = append([][2]string(nil), f.RespHeaders...)
	c.ReqTrailers = append([][2]string(nil), f.ReqTrailers...)
	c.RespTrailers = append([][2]string(nil), f.RespTrailers...)
	// EarlyHints 逐条深拷贝：外层切片与每条的 Headers 都要另开底层数组
	// （与上面同族理由 —— 共享底层数组时，后续写入会踩到已经下发出去的快照）。
	if len(f.EarlyHints) > 0 {
		hints := make([]EarlyHint, len(f.EarlyHints))
		for i, h := range f.EarlyHints {
			h.Headers = append([][2]string(nil), h.Headers...)
			hints[i] = h
		}
		c.EarlyHints = hints
	}
	c.Interceptors = append([]string(nil), f.Interceptors...)
	// InterceptorHits 同样必须深拷贝：与 Notes 同族理由 —— 明细会被后续 markInterceptor
	// 继续 append，共享底层数组会踩到已下发出去的快照（见 flowmeta_test 的深拷贝测试）。
	c.InterceptorHits = append([]InterceptorHit(nil), f.InterceptorHits...)
	// Notes 必须深拷贝：Summary 下发后前端与内部会话会各持一份，
	// 共享底层数组时后续 AddNote 的 append 可能踩到已发送的快照（与 #4 同类理由）。
	c.Notes = append([]string(nil), f.Notes...)
	// TLS 是结构体指针，必须深拷贝：Summary 是浅拷贝 `c := *f`，
	// 若共享同一个 *TLSInfo，后续对内部会话的改写会踩到已下发出去的快照
	// （与 Notes / InterceptorHits 同族理由）。
	if f.TLS != nil {
		c.TLS = cloneTLSInfo(f.TLS)
	}
	return &c
}

func (s *Server) nextID() string {
	id := atomic.AddUint64(&s.seq, 1)
	return "f-" + strconv.FormatUint(id, 10)
}

// connIDFor 为同一客户端地址（连接）分配稳定的连接 ID。
// 同一 TCP 连接上的多个请求（HTTP/1.1 keep-alive）共享同一 ConnID，
//
// 修复（PERF-5）：原实现在表满时把两张表整体清空重建，会让仍在活跃的连接
// 「ID 突变」（ConnectionID 跳变、StreamID 从 1 重新计数），且清理是无差别的、
// 不区分新旧。改为按最后访问时间淘汰最旧的一半，保留近期活跃连接。
func (s *Server) connIDFor(clientAddr string) int {
	if clientAddr == "" {
		return int(atomic.AddUint64(&s.connSeq, 1))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if id, ok := s.connIDs[clientAddr]; ok {
		s.connLastSeen[clientAddr] = now
		return id
	}
	id := int(atomic.AddUint64(&s.connSeq, 1))
	const maxConnEntries = 4096
	if len(s.connIDs) >= maxConnEntries {
		s.evictOldestConnsLocked(maxConnEntries / 2)
	}
	s.connIDs[clientAddr] = id
	s.connLastSeen[clientAddr] = now
	return id
}

// evictOldestConnsLocked 淘汰最久未使用的连接记录（按 lastSeen 升序）。
// 调用方必须已持有 s.mu 写锁。
func (s *Server) evictOldestConnsLocked(n int) {
	if n <= 0 || len(s.connLastSeen) == 0 {
		return
	}
	if n > len(s.connLastSeen) {
		n = len(s.connLastSeen)
	}
	type entry struct {
		addr string
		ts   time.Time
	}
	all := make([]entry, 0, len(s.connLastSeen))
	for a, t := range s.connLastSeen {
		all = append(all, entry{a, t})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].ts.Before(all[j].ts) })
	for i := 0; i < n; i++ {
		delete(s.connIDs, all[i].addr)
		delete(s.connStream, all[i].addr)
		delete(s.connLastSeen, all[i].addr)
	}
}

// nextStreamID 返回同一连接内的下一个流 ID（从 1 开始自增）。
// HTTP/2 场景下编号为奇数（1、3、5…），HTTP/1 场景下为 1、2、3…
func (s *Server) nextStreamID(clientAddr string, proto string) int {
	isH2 := strings.HasPrefix(proto, "HTTP/2") || proto == "h2"
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.connStream == nil {
		s.connStream = make(map[string]int, 256)
	}
	if s.connLastSeen == nil {
		s.connLastSeen = make(map[string]time.Time, 256)
	}
	s.connStream[clientAddr]++
	s.connLastSeen[clientAddr] = time.Now()
	n := s.connStream[clientAddr]
	if isH2 {
		return n*2 - 1 // 1、3、5…
	}
	return n
}

// headersByteSize 估算头部原始字节数（含首行），用于「大小」列的精确统计。
func headersByteSize(headers [][2]string, firstLine string) int {
	n := len(firstLine) + 2 // 首行 + CRLF
	for _, h := range headers {
		n += len(h[0]) + 2 + len(h[1]) + 2 // "Name: Value\r\n"
	}
	n += 2 // 结尾空行 CRLF
	return n
}

// ---- HTTP 处理 ----

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	// B3：来源白名单。绑局域网 IP 抓手机流量时，若不限制来源，
	// 同网段任何设备都能把本机当开放代理借用。白名单为空 = 不限制（历史行为）。
	if !s.clientAllowed(r.RemoteAddr) {
		diagLog("ACL", "reject-by-allowlist client=%s method=%s host=%s",
			r.RemoteAddr, r.Method, r.Host)
		http.Error(w, "proxy client not allowed", http.StatusForbidden)
		return
	}
	// 直连代理自身（手机访问证书页 http://<抓包IP>:<端口>/）→ 交证书入口，
	// 必须在任何会话记录/转发之前拦截；也必须排在代理认证**之前** ——
	// 否则开启代理认证后，手机连证书安装页都打不开，无法自助完成配置。
	// （/qing/ping 与 /qing/appinfo 也挂在这条分支上，CMFA 的应用信息同步才不会被打断。）
	if s.isDirectAccess(r) {
		if v := s.directHandler.Load(); v != nil {
			v.(http.Handler).ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
		return
	}
	// 见 SPEC/ref §7
	// 未配置账号时直接放行；配置后所有经代理的请求必须带 Proxy-Authorization: Basic。
	if !s.proxyAuthorized(r) {
		diagLog("AUTH", "407 client=%s method=%s host=%s", r.RemoteAddr, r.Method, r.Host)
		w.Header().Set("Proxy-Authenticate", `Basic realm="qing"`)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusProxyAuthRequired)
		io.WriteString(w, "Proxy authentication required")
		return
	}
	if r.Method == http.MethodConnect {
		if r.ProtoMajor == 2 {
			s.handleH2Connect(w, r)
			return
		}
		s.handleConnect(w, r)
		return
	}
	// 诊断（问题⑤）：明文 HTTP 入口（非 CONNECT）。OSS 上传走的是 HTTPS/CONNECT，
	// 这条只是用来兜底判定「代理到底有没有把流量送到 qing」。
	diagLog("HTTP-IN", "method=%s host=%s client=%s", r.Method, r.Host, r.RemoteAddr)

	s.handlePlainHTTP(w, r)
}
