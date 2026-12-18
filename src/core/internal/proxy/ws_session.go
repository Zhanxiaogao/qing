package proxy

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"regexp"
	"sync"
	"time"
)

const (
	wsOpContinuation = 0x0
	wsOpText         = 0x1
	wsOpBinary       = 0x2
	wsOpClose        = 0x8
	wsOpPing         = 0x9
	wsOpPong         = 0xA

	wsMaxMessages = 2000 // 单会话最多记录的消息条数

	// wsPreviewMax 单条消息在**内存里**保留的预览字节。
	//
	// 历史：曾叫 wsMaxMsgKeep（1MiB）——超过就截断展示，用户看到「…（已截断）」。
	// 现在正文完整追加进 ws 消息日志（liveFile），内存只留预览供列表/默认展开秒开，
	// 全文走 GET /api/flow/{id}/wsmsg?seq=N 按需拉取（大消息分段 + 视口渲染）。
	wsPreviewMax = 8 << 10

	// wsMemFrameMax 单帧在内存里整读的上限（超过走流式分支，见 wsReadFrameRaw）。
	// 流式帧不再整帧驻留内存：边读边转发、正文旁路进消息日志。
	// （ 之前这里是 wsSingleFrameMax=16MB 且超限直接「解析下线」——
	// 一条大帧之后整个会话不再记录消息，比截断更糟；用户定板取消。）
	wsMemFrameMax = 4 << 20

	// wsMsgSpillMin 单条消息正文超过它就写入 ws 消息日志（小于它的完整留在内存）。
	wsMsgSpillMin = wsPreviewMax

	// wsMsgMemMax 单条消息在内存里**整体聚合**的上限（超过即切流式）。
	// 流式消息不支持挂起/改写（正文不驻留内存，如实标不可编辑）——
	// 取 1MiB 与旧 wsMaxMsgKeep 对齐：1MiB 内的消息保持完整语义（挂起/改写照旧），
	// 超过的优先保证「连接不断、正文不丢、消息不截断」。
	wsMsgMemMax = 1 << 20
)

// wsMessage 一条 WebSocket 消息（分片已合并）。
type wsMessage struct {
	Dir    string `json:"dir"`  // "up"（客户端→服务器）| "down"
	Kind   string `json:"kind"` // "text"|"binary"|"ping"|"pong"|"close"
	Opcode int    `json:"opcode,omitempty"`
	Size   int    `json:"size"` // 原始 payload 字节数（解压后为明文长度）
	Text   string `json:"text,omitempty"`
	// RawB64 为二进制帧、解不开的压缩帧或带载荷的控制帧保留无损预览字节（Base64），
	// 避免经 JSON string 序列化时非法 UTF-8 字节被替换为 U+FFFD。
	RawB64 string `json:"rawB64,omitempty"`
	// CloseCode/CloseReason 按 RFC 6455 §5.5.1 解析 Close 帧前 2 字节大端状态码与关闭原因。
	CloseCode   int    `json:"closeCode,omitempty"`
	CloseReason string `json:"closeReason,omitempty"`
	// Trunc 为 true 时 Text 只是预览（前 wsPreviewMax 字节），完整正文在消息日志里
	// （FileOff/FileLen）。 去截断：不再出现「正文只有一段」——
	// 要么 Text 就是全文（Trunc=false），要么全文可按需拉取。
	Trunc bool  `json:"trunc,omitempty"`
	Ts    int64 `json:"ts"` // UnixMilli

	// FileOff/FileLen：完整正文在 ws 消息日志（GET /api/flow/{id}/wsmsg?seq=N）里的
	// 偏移与长度。FileLen=0 表示没有日志副本（Text 即全文，或日志不可用）。
	FileOff int64 `json:"fileOff,omitempty"`
	FileLen int64 `json:"fileLen,omitempty"`
	// Capped：消息日志撞上单文件上限（默认 512MB），本条正文只存了前一段 —— 如实标注，
	// 免得界面把 FileLen 当全文。
	Capped bool `json:"capped,omitempty"`
	// Streamed：超大消息走流式转发（正文不驻留内存，不支持改写/挂起）——界面据此显示徽章。
	Streamed bool `json:"streamed,omitempty"`

	// 见 SPEC/ref §3
	Injected bool `json:"injected,omitempty"`
	Dropped  bool `json:"dropped,omitempty"`
	// Zipped 载荷本来是 permessage-deflate 压缩的，且我们成功解出了明文。
	Zipped bool `json:"zipped,omitempty"`
	// Opaque 压缩了但**没能解出来**（压缩窗口跨消息延续，无法逐条独立解压）。
	// 此时 Text 是原始压缩字节，界面必须如实标注，不能当明文展示。
	Opaque bool `json:"opaque,omitempty"`
	// Seq 消息在本会话中的序号（从 0 起），挂起动作与"编辑并发送"靠它定位。
	Seq int `json:"seq"`
	// Held 这条消息正挂在拦截点上等界面处理。
	Held bool `json:"held,omitempty"`
	// Editable 界面能否"编辑并发送 / 改写"它。控制帧与解不开的压缩帧为 false。
	Editable bool `json:"editable,omitempty"`
}

// wsSink 带锁的写出口。
//
// 为什么必须有锁：一个 ws 会话有**三个**写入者 —— 上行泵、下行泵、以及界面的「主动发送」。
// 前两个写的是不同通道（一个写 serverRW、一个写 clientW），本来不相干；但「发送」可能
// 同时命中其中一个方向，而 Hijack 路径上的 clientW 是 *bufio.ReadWriter（**非并发安全**），
// 两边同时写会把帧字节交错在一起 —— 对端收到坏帧后直接断连。
type wsSink struct {
	mu sync.Mutex
	w  io.Writer
}

var errWSNoSink = errors.New("ws 连接已关闭或该方向不可写")

func (s *wsSink) Write(p []byte) (int, error) {
	if s == nil || s.w == nil {
		return 0, errWSNoSink
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

// wsHoldAction 界面对一条挂起消息给出的动作。
type wsHoldAction struct {
	Drop    bool
	Modify  bool   // 用 Content 替换正文后转发
	Content []byte // Modify 时的新正文
	Opcode  int    // Modify 时可同时换 opcode（text ↔ binary）；0 表示不变
}

// 我们是 Go、钩子在用户手上，所以等价形态是「挂起 + 等界面动作 + 超时自动放行」。
type wsHeld struct {
	ID      int
	Seq     int // 对应的消息序号（界面据此把挂起项与列表行对上）
	Dir     string
	Opcode  int
	Kind    string
	Size    int
	Content []byte // 完整正文（能解压时是明文）
	// lens / rawFrames 是"原样转发"所需的原始分片信息：
	// 界面**放行且没改动**时要发回与收到时字节一致的帧，而不是重新编码一份 ——
	// 对抓包工具来说，未介入的流量必须零改动（压缩也不会被我们解开）。
	lens      []int
	rawFrames [][]byte

	secret   chan wsHoldAction
	deadline int64 // UnixMilli
}

// wsSession 一条 WebSocket 会话的消息集合（并发安全）。
type wsSession struct {
	mu       sync.Mutex
	messages []wsMessage
	open     bool
	dropped  int  // 超出上限被丢弃的条数
	parseOff bool // B6：帧解析已降级为字节透传，此后不再记录消息
	nextSeq  int
	// log 是本会话的消息日志：
	// 超过预览长度的正文完整追加进去，内存只留预览。nil = 落盘不可用（只留预览并如实标 Trunc）。
	log *liveFile

	// （A17）：双向写出口，供「主动发送」与挂起放行复用。
	toServer *wsSink
	toClient *wsSink

	// 挂起配置（= websocket_message 钩子的界面形态）
	holdOn      bool
	holdUp      bool
	holdDown    bool
	holdPat     string
	holdRE      *regexp.Regexp
	holdTimeout time.Duration
	holds       map[int]*wsHeld
	nextHoldID  int

	// 压缩扩展协商结果（从 101 响应的 Sec-WebSocket-Extensions 解析）
	deflate wsDeflateParams
	// opaqueUp/opaqueDown：该方向试过解压但失败（窗口跨消息延续）→ 之后一律原样转发。
	opaqueUp   bool
	opaqueDown bool
}

func newWSSession() *wsSession {
	return &wsSession{open: true, holds: map[int]*wsHeld{}, holdTimeout: defaultWSHoldTimeout}
}

// newWSSessionFor 创建会话并挂上消息日志。
// 落盘不可用时 log=nil，消息退化为「只留预览并如实标 Trunc」。
func (s *Server) newWSSessionFor(id string) *wsSession {
	sess := newWSSession()
	sess.log = s.openWSLog(id)
	return sess
}

// defaultWSHoldTimeout 挂起多久后自动放行。
//
// 必须有超时：挂起会把**整条长连接**卡住（两个方向的消息都在同一条 TCP 上排队），
// 界面一旦没人处理，用户的业务就断了 —— 这与 A24 里断点 60s 硬编码是同一类取舍，
// 区别是这里**可按会话配置**（? 见 SetWSHold），不重复 A24 的老毛病。
const defaultWSHoldTimeout = 30 * time.Second

// noteParseStopped 标记「帧解析已降级」（两个泵都会调，用锁串行）。
func (s *wsSession) noteParseStopped() {
	s.mu.Lock()
	s.parseOff = true
	s.mu.Unlock()
}

// parseStopped 读取降级标记。由 relayWS 在**两个泵都结束之后**单线程读取，
// 因此不会与 wsPump 里的写入并发（-race 下也是干净的）。
func (s *wsSession) parseStopped() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.parseOff
}

// add 追加一条消息并返回它的序号（挂起动作、编辑并发送都靠序号定位）。
//
// full = 完整正文（调用方持有 []byte）；为 nil 时用 m.Text 里现成的文本。
// （去截断）：正文超过预览长度时完整写进消息日志（log），内存只留预览；
// 旧的「单会话 16MB 字节预算」随截断一并移除 —— 磁盘预算（4GB 总量 + 512MB 单文件）
// 接管保护，条数上限 wsMaxMessages 照旧（列表/内存保护）。
func (s *wsSession) add(m wsMessage, full []byte) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	m.Seq = s.nextSeq
	s.nextSeq++
	if full == nil {
		full = []byte(m.Text)
	}
	s.fillBodyLocked(&m, full)
	s.messages = append(s.messages, m)
	if over := len(s.messages) - wsMaxMessages; over > 0 {
		n := copy(s.messages, s.messages[over:])
		clear(s.messages[n:])
		s.messages = s.messages[:n]
		s.dropped += over
	}
	return m.Seq
}

// fillBodyLocked 决定一条消息的正文形态：≤wsPreviewMax 全文进 Text；超过则
// 预览进 Text + 全文进日志（FileOff/FileLen），并如实置 Trunc。
// 调用方持锁（日志 Append 内部另有自己的锁，不冲突）。
func (s *wsSession) fillBodyLocked(m *wsMessage, full []byte) {
	m.Text, m.Trunc, m.FileOff, m.FileLen = wsBodyFields(full, s.log)
	if m.Kind == "binary" || m.Opaque || (m.Opcode >= wsOpClose && len(full) > 0) {
		preview := full
		if len(preview) > wsPreviewMax {
			preview = preview[:wsPreviewMax]
		}
		if len(preview) > 0 {
			m.RawB64 = base64.StdEncoding.EncodeToString(preview)
		} else {
			m.RawB64 = ""
		}
	} else {
		m.RawB64 = ""
	}
	if m.Kind == "close" {
		m.CloseCode, m.CloseReason = parseWSClosePayload(full)
	} else {
		m.CloseCode, m.CloseReason = 0, ""
	}
	if s.log != nil && s.log.Capped() {
		m.Capped = true // 日志撞单文件上限：本条只存了前一段（界面如实标注）
	}
}

// parseWSClosePayload 按 RFC 6455 §5.5.1 解析 Close 控制帧的状态码（大端 uint16）与关闭原因。
func parseWSClosePayload(payload []byte) (int, string) {
	if len(payload) < 2 {
		return 0, ""
	}
	code := int(binary.BigEndian.Uint16(payload[:2]))
	reason := ""
	if len(payload) > 2 {
		reason = string(payload[2:])
	}
	return code, reason
}

// wsBodyFields 把一段完整正文拆成（预览, 是否只留了预览, 日志偏移, 日志长度）。
func wsBodyFields(full []byte, log *liveFile) (string, bool, int64, int64) {
	if len(full) <= wsPreviewMax {
		return string(full), false, 0, 0
	}
	preview := string(full[:wsPreviewMax])
	off, n := log.Append(full)
	if n <= 0 {
		// 日志不可用/写失败：退化为「只留预览」，如实标 Trunc（不再假装全文在）。
		return preview, true, 0, 0
	}
	return preview, true, off, int64(n)
}

// findLocked 按序号定位消息。必须从后往前找：消息会从队首淘汰，序号却不是连续的。
func (s *wsSession) findLocked(seq int) *wsMessage {
	if seq < 0 {
		return nil
	}
	for i := len(s.messages) - 1; i >= 0; i-- {
		if s.messages[i].Seq == seq {
			return &s.messages[i]
		}
	}
	return nil
}

func (s *wsSession) markHeld(seq int, v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.findLocked(seq); m != nil {
		m.Held = v
	}
}

func (s *wsSession) markDropped(seq int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.findLocked(seq); m != nil {
		m.Dropped = true
	}
}

// updateMessageBody 改写成功后刷新记录里的正文，让界面看到的与真正发出去的一致。
func (s *wsSession) updateMessageBody(seq, opcode int, content []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.findLocked(seq)
	if m == nil {
		return
	}
	m.Opcode = opcode
	m.Kind = wsMessageKind(opcode)
	m.Size = len(content)
	m.Editable = true
	m.Opaque = false
	s.fillBodyLocked(m, content)
}

func (s *wsSession) setOpen(v bool) {
	s.mu.Lock()
	s.open = v
	s.mu.Unlock()
}

// 见 SPEC/ref §3

// wantHold 判断这条消息该不该挂在拦截点上。
func (s *wsSession) wantHold(dir string, content []byte) bool {
	s.mu.Lock()
	on, up, down, re := s.holdOn, s.holdUp, s.holdDown, s.holdRE
	s.mu.Unlock()
	if !on {
		return false
	}
	if dir == "up" && !up {
		return false
	}
	if dir == "down" && !down {
		return false
	}
	if re == nil {
		return true
	}
	return re.Match(content)
}

func (s *wsSession) holdTimeoutOf() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.holdTimeout <= 0 {
		return defaultWSHoldTimeout
	}
	return s.holdTimeout
}

func (s *wsSession) registerHold(h *wsHeld) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextHoldID++
	h.ID = s.nextHoldID
	h.deadline = time.Now().Add(s.holdTimeoutOfLocked()).UnixMilli()
	s.holds[h.ID] = h
}

func (s *wsSession) holdTimeoutOfLocked() time.Duration {
	if s.holdTimeout <= 0 {
		return defaultWSHoldTimeout
	}
	return s.holdTimeout
}

func (s *wsSession) unregisterHold(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.holds, id)
}

// resolveHold 把界面的动作投递给正在等待的中继。返回 false 表示该挂起项已不存在
// （多半是超时自动放行了）—— 界面据此如实提示，而不是假装成功。
func (s *wsSession) resolveHold(id int, a wsHoldAction) bool {
	s.mu.Lock()
	h := s.holds[id]
	s.mu.Unlock()
	if h == nil {
		return false
	}
	select {
	case h.secret <- a:
		return true
	default:
		return false
	}
}

func (s *wsSession) setSinks(up, down *wsSink) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.toServer, s.toClient = up, down
}

func (s *wsSession) setDeflate(p wsDeflateParams) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deflate = p
}

func (s *wsSession) markOpaque(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if dir == "up" {
		s.opaqueUp = true
	} else {
		s.opaqueDown = true
	}
}

// closeLog 关闭消息日志的写句柄（会话结束）。登记项保留 ——
// 全文仍可按需读取（GET /api/flow/{id}/wsmsg），直到会话被删除时才连文件一起清。
func (s *wsSession) closeLog() {
	if s == nil {
		return
	}
	s.mu.Lock()
	log := s.log
	s.log = nil
	s.mu.Unlock()
	log.Close()
}

// snapshot 返回序号 >= after 的增量消息（按累计 Seq 游标而非切片下标，
// 避免超过 wsMaxMessages 淘汰队首后增量拉取永远停在 len(messages) 处）。
func (s *wsSession) snapshot(after int) ([]wsMessage, bool, int, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if after < 0 {
		after = 0
	}
	out := []wsMessage{}
	if len(s.messages) > 0 && after < s.nextSeq {
		firstSeq := s.messages[0].Seq
		startIdx := 0
		if after > firstSeq {
			startIdx = after - firstSeq
			if startIdx > len(s.messages) {
				startIdx = len(s.messages)
			}
			for startIdx > 0 && s.messages[startIdx-1].Seq >= after {
				startIdx--
			}
			for startIdx < len(s.messages) && s.messages[startIdx].Seq < after {
				startIdx++
			}
		}
		if startIdx < len(s.messages) {
			out = append(out, s.messages[startIdx:]...)
		}
	}
	return out, s.open, s.nextSeq, s.dropped
}

// isWebSocketRequest 判断请求是否为 WebSocket 升级。
// Connection/Upgrade 头可能是 "keep-alive, Upgrade" 这类列表，用 token 包含判断。
func isWebSocketRequest(get func(string) string) bool {
	if get == nil {
		return false
	}
	up := get("Upgrade")
	return containsToken(up, "websocket")
}

func containsToken(list, token string) bool {
	start := 0
	for start <= len(list) {
		i := start
		for i < len(list) && list[i] != ',' {
			i++
		}
		if equalFoldASCII(trimASCII(list[start:i]), token) {
			return true
		}
		start = i + 1
	}
	return false
}

func trimASCII(s string) string {
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	return s
}

func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
