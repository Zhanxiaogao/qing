package proxy

// Phase 3 A3：SSE（text/event-stream）实时流消息级解析与增量推送。
//
// 遵循 WHATWG EventSource 规范：
// - 支持 LF (\n)、CRLF (\r\n)、CR (\r) 行尾与任意 TCP/H2 chunk 边界切割；
// - 正确拼接多行 `data:` 字段，解析 `event:`、`id:`、`retry:` 与 `:` 注释行；
// - 遇到空行立即提交一条 SSEEvent，支持前端在长连接尚未结束时通过
//   `/api/flow/{id}/sse?after=N` 增量实时查看每一条 AI/流式事件。

import (
	"bytes"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SSEEvent 表示一条已解析的 Server-Sent Event。
type SSEEvent struct {
	Seq     int    `json:"seq"`
	ID      string `json:"id,omitempty"`
	Event   string `json:"event,omitempty"`
	Data    string `json:"data"`
	Retry   int    `json:"retry,omitempty"`
	Comment string `json:"comment,omitempty"`
	TimeMs  int64  `json:"timeMs"`
	Size    int    `json:"size"`
}

const (
	maxSSEEvents       = 5000
	maxSSELineBytes    = 1024 * 1024      // 单行防爆保护（1 MiB）
	maxSSEEventBytes   = 2 * 1024 * 1024  // 单事件数据体上限（2 MiB），防无空行无限累积
	maxSSESessionBytes = 16 * 1024 * 1024 // 单会话缓存事件总字节上限（16 MiB）
)

type sseSession struct {
	mu          sync.Mutex
	events      []SSEEvent
	storedBytes int
	seq         int
	dropped     int
	open        bool

	// 流式行缓冲与当前正在拼装的事件草稿
	lineBuf      []byte
	sawCR        bool
	curID        string
	hasID        bool
	curEvent     string
	curData      []string
	curDataBytes int
	curRetry     int
	curComm      []string
	curBytes     int
	lastID       string
	bomTrimed    bool
}

func isSSEContentType(ct string) bool {
	return strings.Contains(strings.ToLower(ct), "text/event-stream")
}

func newSSESession() *sseSession {
	return &sseSession{
		open: true,
	}
}

// Feed 将一段刚收到的响应字节喂入 SSE 解析器（线程安全，可边转发边调用）。
func (s *sseSession) Feed(chunk []byte) {
	if s == nil || len(chunk) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.bomTrimed {
		s.bomTrimed = true
		chunk = bytes.TrimPrefix(chunk, []byte{0xEF, 0xBB, 0xBF})
	}
	for _, b := range chunk {
		if s.sawCR {
			s.sawCR = false
			if b == '\n' {
				// CRLF 的 LF，上一字节已提交行
				continue
			}
		}
		if b == '\r' {
			s.sawCR = true
			s.processLineLocked(string(s.lineBuf))
			s.lineBuf = s.lineBuf[:0]
			continue
		}
		if b == '\n' {
			s.processLineLocked(string(s.lineBuf))
			s.lineBuf = s.lineBuf[:0]
			continue
		}
		if len(s.lineBuf) < maxSSELineBytes {
			s.lineBuf = append(s.lineBuf, b)
		}
	}
}

// Close 标记流已结束；若尾部有未以空行结尾的残留事件则一并刷出。
func (s *sseSession) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.lineBuf) > 0 {
		s.processLineLocked(string(s.lineBuf))
		s.lineBuf = s.lineBuf[:0]
	}
	s.dispatchLocked()
	s.open = false
}

func (s *sseSession) processLineLocked(line string) {
	if line == "" {
		s.dispatchLocked()
		return
	}
	s.curBytes += len(line) + 1
	if strings.HasPrefix(line, ":") {
		c := strings.TrimPrefix(line, ":")
		if strings.HasPrefix(c, " ") {
			c = c[1:]
		}
		if len(s.curComm) < 32 {
			s.curComm = append(s.curComm, c)
		}
		return
	}
	field := line
	value := ""
	if idx := strings.IndexByte(line, ':'); idx >= 0 {
		field = line[:idx]
		value = line[idx+1:]
		if strings.HasPrefix(value, " ") {
			value = value[1:]
		}
	}
	switch field {
	case "data":
		if s.curDataBytes < maxSSEEventBytes {
			remain := maxSSEEventBytes - s.curDataBytes
			if len(value) > remain {
				value = value[:remain]
			}
			s.curData = append(s.curData, value)
			s.curDataBytes += len(value) + 1
		}
	case "event":
		s.curEvent = value
	case "id":
		if !strings.ContainsRune(value, 0) {
			s.curID = value
			s.hasID = true
		}
	case "retry":
		if v, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && v >= 0 {
			s.curRetry = v
		}
	}
}

func (s *sseSession) dispatchLocked() {
	// 没有任何数据/事件/ID/重试/注释则忽略连续空行
	if len(s.curData) == 0 && s.curEvent == "" && !s.hasID && s.curRetry == 0 && len(s.curComm) == 0 {
		s.curBytes = 0
		return
	}
	if s.hasID {
		s.lastID = s.curID
	}
	evName := s.curEvent
	if evName == "" && len(s.curData) > 0 {
		evName = "message"
	}
	ev := SSEEvent{
		Seq:     s.seq,
		ID:      s.curID,
		Event:   evName,
		Data:    strings.Join(s.curData, "\n"),
		Retry:   s.curRetry,
		Comment: strings.Join(s.curComm, "\n"),
		TimeMs:  time.Now().UnixMilli(),
		Size:    s.curBytes,
	}
	s.seq++
	s.events = append(s.events, ev)
	s.storedBytes += sseEventMemBytes(&ev)
	// 同时受条数上限与整会话字节预算约束；至少保留最新 1 条，避免单条大事件被自己清空。
	for len(s.events) > maxSSEEvents || (len(s.events) > 1 && s.storedBytes > maxSSESessionBytes) {
		s.storedBytes -= sseEventMemBytes(&s.events[0])
		if s.storedBytes < 0 {
			s.storedBytes = 0
		}
		copy(s.events, s.events[1:])
		s.events = s.events[:len(s.events)-1]
		s.dropped++
	}
	s.curID = ""
	s.hasID = false
	s.curEvent = ""
	s.curData = s.curData[:0]
	s.curDataBytes = 0
	s.curRetry = 0
	s.curComm = s.curComm[:0]
	s.curBytes = 0
}

func sseEventMemBytes(ev *SSEEvent) int {
	if ev == nil {
		return 0
	}
	return len(ev.Data) + len(ev.Event) + len(ev.ID) + len(ev.Comment) + 64
}

// MemBytes 返回当前 SSE 会话在内存中驻留的近似字节数，供 flowMemBytes 计入全局内存护栏。
func (s *sseSession) MemBytes() int64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return int64(s.storedBytes + s.curDataBytes + len(s.lineBuf))
}

func (s *sseSession) snapshot(after int) (events []SSEEvent, open bool, total, dropped int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	total = s.seq
	dropped = s.dropped
	open = s.open
	if len(s.events) == 0 {
		return nil, open, total, dropped
	}
	out := make([]SSEEvent, 0, len(s.events))
	for _, ev := range s.events {
		if ev.Seq >= after {
			out = append(out, ev)
		}
	}
	return out, open, total, dropped
}

func (s *sseSession) Total() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seq
}

// ParseSSEBody 一次性将完整的 SSE 文本解析为事件列表（供历史回放 / 非流式分支使用）。
func ParseSSEBody(body string) []SSEEvent {
	if body == "" {
		return nil
	}
	ss := newSSESession()
	ss.Feed([]byte(body))
	ss.Close()
	evs, _, _, _ := ss.snapshot(0)
	return evs
}

// attachSSE 若响应是 SSE，则为 Flow 挂载实时 sseSession。
// 未压缩流立即边读边喂；带 Content-Encoding 时在流结束后再喂入解压文本。
func (f *Flow) attachSSE(ct, contentEncoding string, pre []byte) (*sseSession, bool) {
	if f == nil || !isSSEContentType(ct) {
		return nil, false
	}
	f.IsSSE = true
	f.RespContentType = ct
	ss := newSSESession()
	f.SSE = ss
	liveFeed := strings.TrimSpace(contentEncoding) == ""
	if liveFeed && len(pre) > 0 {
		ss.Feed(pre)
	}
	return ss, liveFeed
}

// finishSSE 结束 SSE 会话并回填事件总数。
func (f *Flow) finishSSE(ss *sseSession, liveFeed bool, decodedBody string) {
	if ss == nil {
		return
	}
	if !liveFeed && decodedBody != "" {
		ss.Feed([]byte(decodedBody))
	}
	ss.Close()
	if f != nil {
		f.SSECount = ss.Total()
	}
}

// SnapshotSSE 增量导出 SSE 事件列表（供 uisrv `/api/flow/{id}/sse?after=N` 调用）。
func (f *Flow) SnapshotSSE(after int) (events []SSEEvent, open bool, total, dropped int) {
	if f == nil {
		return nil, false, 0, 0
	}
	if f.SSE != nil {
		return f.SSE.snapshot(after)
	}
	if f.RespBody != "" && isSSEContentType(f.RespContentType) {
		all := ParseSSEBody(f.RespBody)
		total = len(all)
		out := make([]SSEEvent, 0, len(all))
		for _, ev := range all {
			if ev.Seq >= after {
				out = append(out, ev)
			}
		}
		return out, false, total, 0
	}
	return nil, false, 0, 0
}
