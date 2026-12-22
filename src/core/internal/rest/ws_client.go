package rest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"qing/core/internal/i18n"
)

const (
	wsMaxMessages     = 2000
	wsPreviewLimit    = 8 * 1024
	wsMaxFramePayload = 16 << 20
	wsClientGUID      = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

	wsOpCont   = 0x0
	wsOpText   = 0x1
	wsOpBinary = 0x2
	wsOpClose  = 0x8
	wsOpPing   = 0x9
	wsOpPong   = 0xA
)

// WSEvent 描述推送给前端 SSE 的实时 WebSocket 事件。
type WSEvent struct {
	Type    string          `json:"type"` // snapshot|state|message|cleared
	State   *WSSessionState `json:"state,omitempty"`
	Message *WSMessage      `json:"message,omitempty"`
}

// WSSendRequest 描述前端发起的单帧发送请求。
type WSSendRequest struct {
	TabKey      string `json:"tabKey"`
	Mode        string `json:"mode"`     // text|json|binary|ping|pong|close
	Encoding    string `json:"encoding"` // hex|base64 (binary mode)
	Payload     string `json:"payload"`
	ResolveVars *bool  `json:"resolveVars,omitempty"`
	CloseCode   int    `json:"closeCode,omitempty"`
	CloseReason string `json:"closeReason,omitempty"`
}

// WSFullMessage 描述按序号拉取的完整大消息载荷。
type WSFullMessage struct {
	Seq     int    `json:"seq"`
	Kind    string `json:"kind"`
	FullLen int    `json:"fullLen"`
	Text    string `json:"text,omitempty"`
	RawB64  string `json:"rawB64,omitempty"`
}

// WSManager 管理多路独立的 WebSocket 客户端长连接与 SSE 事件订阅。
type WSManager struct {
	store    *Store
	bridge   ProxyBridge
	mu       sync.Mutex
	sessions map[string]*wsSession
}

type wsSession struct {
	mgr *WSManager
	mu  sync.Mutex

	tabKey           string
	cfg              WSConfig
	status           string
	url              string
	subprotocol      string
	connectedAt      int64
	reconnectAttempt int
	lastErr          string
	handshake        *WSHandshakeResult

	conn    net.Conn
	br      *bufio.Reader
	writeMu sync.Mutex
	gen     uint64 // 连接代际，防旧 readLoop/heartbeat 误操作新连接

	manualClose   bool
	everConnected bool
	runCancel     context.CancelFunc

	messages     []WSMessage
	fullPayloads map[int][]byte
	nextSeq      int
	dropped      int

	subs map[chan WSEvent]struct{}
}

// NewWSManager 创建 WebSocket 客户端管理器。
func NewWSManager(store *Store, bridge ProxyBridge) *WSManager {
	return &WSManager{
		store:    store,
		bridge:   bridge,
		sessions: make(map[string]*wsSession),
	}
}

func (m *WSManager) getOrCreateSession(tabKey string) *wsSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[tabKey]
	if !ok {
		s = &wsSession{
			mgr:          m,
			tabKey:       tabKey,
			status:       "disconnected",
			fullPayloads: make(map[int][]byte),
			subs:         make(map[chan WSEvent]struct{}),
		}
		m.sessions[tabKey] = s
	}
	return s
}

func (m *WSManager) getSession(tabKey string) *wsSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[tabKey]
}

// Connect 发起 WebSocket 连接（若同一 tabKey 已存在活跃连接，先优雅断开再建立新连接）。
func (m *WSManager) Connect(tabKey string, cfg WSConfig) (*WSSessionState, error) {
	tabKey = strings.TrimSpace(tabKey)
	if tabKey == "" {
		tabKey = newUUIDv4()
	}
	s := m.getOrCreateSession(tabKey)

	// 先校验 URL，避免无效地址破坏当前状态
	resolvedURL, err := m.previewResolvedURL(cfg)
	if err != nil {
		s.mu.Lock()
		s.status = "error"
		s.lastErr = err.Error()
		s.appendSysLocked("error", err.Error())
		snap := s.snapshotLocked(false)
		s.broadcastLocked(WSEvent{Type: "state", State: snap})
		s.mu.Unlock()
		return snap, err
	}

	// 取消旧连接/重连循环
	s.stopCurrent(true, 1000, "")

	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.gen++
	myGen := s.gen
	s.cfg = cfg
	s.url = resolvedURL
	s.status = "connecting"
	s.lastErr = ""
	s.subprotocol = ""
	s.manualClose = false
	s.everConnected = false
	s.reconnectAttempt = 0
	s.runCancel = cancel
	snap := s.snapshotLocked(false)
	s.broadcastLocked(WSEvent{Type: "state", State: snap})
	s.mu.Unlock()

	go s.runLifecycle(ctx, myGen, cfg)
	return snap, nil
}

// Disconnect 优雅断开指定标签页的 WebSocket 连接（标记手动断开，不触发自动重连）。
func (m *WSManager) Disconnect(tabKey string, code int, reason string) *WSSessionState {
	s := m.getSession(tabKey)
	if s == nil {
		return &WSSessionState{TabKey: tabKey, Status: "disconnected"}
	}
	if code <= 0 {
		code = 1000
	}
	s.stopCurrent(true, code, reason)
	s.mu.Lock()
	snap := s.snapshotLocked(false)
	s.mu.Unlock()
	return snap
}

// Send 发送一帧 WebSocket 消息（支持 text / json / binary / ping / pong / close）。
func (m *WSManager) Send(req WSSendRequest) (*WSMessage, error) {
	s := m.getSession(req.TabKey)
	if s == nil {
		return nil, errors.New(i18n.TActive(i18n.KeyCoreRestWsErrNotConnected))
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "text"
	}

	resolveVars := true
	if req.ResolveVars != nil {
		resolveVars = *req.ResolveVars
	}

	var vars map[string]string
	proxyPort := 9000
	if m.store != nil {
		vars = EffectiveEnvMap(m.store.Environments())
	}
	if m.bridge != nil && m.bridge.ProxyPort() > 0 {
		proxyPort = m.bridge.ProxyPort()
	}

	s.mu.Lock()
	conn := s.conn
	gen := s.gen
	status := s.status
	s.mu.Unlock()

	if conn == nil || status != "connected" {
		return nil, errors.New(i18n.TActive(i18n.KeyCoreRestWsErrNotConnected))
	}

	var (
		opcode      int
		kind        string
		payload     []byte
		closeCode   int
		closeReason string
	)

	switch mode {
	case "text", "json":
		opcode = wsOpText
		kind = "text"
		txt := req.Payload
		if resolveVars {
			txt = ResolveVars(txt, vars, proxyPort)
		}
		payload = []byte(txt)
	case "binary":
		opcode = wsOpBinary
		kind = "binary"
		enc := strings.ToLower(strings.TrimSpace(req.Encoding))
		compact := stripWhitespace(req.Payload)
		if enc == "base64" || enc == "b64" {
			raw, err := base64.StdEncoding.DecodeString(compact)
			if err != nil {
				return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreRestWsErrBadB64, "err", err.Error()))
			}
			payload = raw
		} else {
			raw, err := hex.DecodeString(compact)
			if err != nil {
				return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreRestWsErrBadHex, "err", err.Error()))
			}
			payload = raw
		}
	case "ping":
		opcode = wsOpPing
		kind = "ping"
		txt := req.Payload
		if resolveVars {
			txt = ResolveVars(txt, vars, proxyPort)
		}
		payload = []byte(txt)
		if len(payload) > 125 {
			return nil, errors.New(i18n.TActive(i18n.KeyCoreRestWsErrCtrlTooLong))
		}
	case "pong":
		opcode = wsOpPong
		kind = "pong"
		txt := req.Payload
		if resolveVars {
			txt = ResolveVars(txt, vars, proxyPort)
		}
		payload = []byte(txt)
		if len(payload) > 125 {
			return nil, errors.New(i18n.TActive(i18n.KeyCoreRestWsErrCtrlTooLong))
		}
	case "close":
		opcode = wsOpClose
		kind = "close"
		closeCode = req.CloseCode
		if closeCode <= 0 {
			closeCode = 1000
		}
		closeReason = req.CloseReason
		if resolveVars && closeReason != "" {
			closeReason = ResolveVars(closeReason, vars, proxyPort)
		}
		if len(closeReason)+2 > 125 {
			return nil, errors.New(i18n.TActive(i18n.KeyCoreRestWsErrCtrlTooLong))
		}
		payload = buildClosePayload(closeCode, closeReason)
		s.mu.Lock()
		s.manualClose = true
		if s.runCancel != nil {
			s.runCancel()
		}
		s.mu.Unlock()
	default:
		opcode = wsOpText
		kind = "text"
		txt := req.Payload
		if resolveVars {
			txt = ResolveVars(txt, vars, proxyPort)
		}
		payload = []byte(txt)
	}

	if err := s.writeFrame(conn, opcode, payload); err != nil {
		return nil, err
	}

	var msg WSMessage
	s.mu.Lock()
	msg = s.appendFrameLocked("up", kind, opcode, payload, closeCode, closeReason)
	s.mu.Unlock()

	if opcode == wsOpClose {
		_ = conn.Close()
		s.mu.Lock()
		if s.gen == gen {
			s.conn = nil
			s.br = nil
			s.status = "disconnected"
			s.connectedAt = 0
			s.appendSysLocked("disconnected", formatCloseSummary(closeCode, closeReason))
			s.broadcastLocked(WSEvent{Type: "state", State: s.snapshotLocked(false)})
		}
		s.mu.Unlock()
	}

	return &msg, nil
}

// State 返回指定标签页的当前会话快照（含全部窗口内消息）。
func (m *WSManager) State(tabKey string, includeMessages bool) *WSSessionState {
	s := m.getSession(tabKey)
	if s == nil {
		return &WSSessionState{TabKey: tabKey, Status: "disconnected"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked(includeMessages)
}

// GetMessage 返回被截断的大消息完整载荷。
func (m *WSManager) GetMessage(tabKey string, seq int) (*WSFullMessage, bool) {
	s := m.getSession(tabKey)
	if s == nil {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if raw, ok := s.fullPayloads[seq]; ok {
		kind := "binary"
		for _, msg := range s.messages {
			if msg.Seq == seq {
				kind = msg.Kind
				break
			}
		}
		res := &WSFullMessage{
			Seq:     seq,
			Kind:    kind,
			FullLen: len(raw),
		}
		if kind == "text" {
			res.Text = string(raw)
		} else {
			res.RawB64 = base64.StdEncoding.EncodeToString(raw)
		}
		return res, true
	}
	for _, msg := range s.messages {
		if msg.Seq == seq {
			res := &WSFullMessage{
				Seq:     seq,
				Kind:    msg.Kind,
				FullLen: msg.FullLen,
				Text:    msg.Text,
				RawB64:  msg.RawB64,
			}
			return res, true
		}
	}
	return nil, false
}

// ClearMessages 清空指定标签页的消息流与大消息缓存。
func (m *WSManager) ClearMessages(tabKey string) {
	s := m.getSession(tabKey)
	if s == nil {
		return
	}
	s.mu.Lock()
	s.messages = nil
	s.fullPayloads = make(map[int][]byte)
	s.dropped = 0
	s.broadcastLocked(WSEvent{Type: "cleared", State: s.snapshotLocked(false)})
	s.mu.Unlock()
}

// Subscribe 订阅指定标签页的实时 SSE 事件流，返回初始快照、事件通道与取消函数。
func (m *WSManager) Subscribe(tabKey string) (*WSSessionState, chan WSEvent, func()) {
	s := m.getOrCreateSession(tabKey)
	ch := make(chan WSEvent, 128)
	s.mu.Lock()
	snap := s.snapshotLocked(true)
	s.subs[ch] = struct{}{}
	s.mu.Unlock()

	unsub := func() {
		s.mu.Lock()
		if _, ok := s.subs[ch]; ok {
			delete(s.subs, ch)
			close(ch)
		}
		s.mu.Unlock()
	}
	return snap, ch, unsub
}

// CloseAll 优雅关闭全部活跃 WebSocket 连接并清理订阅通道。
func (m *WSManager) CloseAll() {
	m.mu.Lock()
	list := make([]*wsSession, 0, len(m.sessions))
	for _, s := range m.sessions {
		list = append(list, s)
	}
	m.mu.Unlock()

	for _, s := range list {
		s.stopCurrent(true, 1000, "shutdown")
		s.mu.Lock()
		for ch := range s.subs {
			delete(s.subs, ch)
			close(ch)
		}
		s.mu.Unlock()
	}
}

func (s *wsSession) stopCurrent(manual bool, closeCode int, closeReason string) {
	s.mu.Lock()
	if manual {
		s.manualClose = true
	}
	cancel := s.runCancel
	s.runCancel = nil
	conn := s.conn
	wasConnected := s.status == "connected"
	wasActive := wasConnected || s.status == "connecting" || s.status == "reconnecting"
	s.gen++
	s.conn = nil
	s.br = nil
	s.status = "disconnected"
	s.connectedAt = 0
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if conn != nil {
		if wasConnected {
			_ = conn.SetWriteDeadline(time.Now().Add(800 * time.Millisecond))
			_ = s.writeFrame(conn, wsOpClose, buildClosePayload(closeCode, closeReason))
		}
		_ = conn.Close()
	}
	if wasActive {
		s.mu.Lock()
		s.appendSysLocked("disconnected", formatCloseSummary(closeCode, closeReason))
		s.broadcastLocked(WSEvent{Type: "state", State: s.snapshotLocked(false)})
		s.mu.Unlock()
	}
}

func (s *wsSession) runLifecycle(ctx context.Context, gen uint64, rawCfg WSConfig) {
	maxAttempts := rawCfg.Settings.ReconnectMaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	attempt := 0
	for {
		isReconnect := attempt > 0
		conn, br, hs, err := s.mgr.dialAndHandshake(ctx, rawCfg)

		s.mu.Lock()
		if s.gen != gen || s.manualClose || ctx.Err() != nil {
			s.mu.Unlock()
			if conn != nil {
				_ = conn.Close()
			}
			return
		}
		if err != nil {
			s.lastErr = err.Error()
			if hs != nil {
				s.handshake = hs
			}
			if !isReconnect {
				if rawCfg.Settings.AutoSave && s.mgr.store != nil {
					s.mgr.store.AddWSHistory(rawCfg, hs, err.Error())
				}
				s.status = "error"
				s.appendSysLocked("error", err.Error())
				s.broadcastLocked(WSEvent{Type: "state", State: s.snapshotLocked(false)})
				s.mu.Unlock()
				return
			}
			if attempt >= maxAttempts {
				s.status = "disconnected"
				s.appendSysLocked("disconnected", err.Error())
				s.broadcastLocked(WSEvent{Type: "state", State: s.snapshotLocked(false)})
				s.mu.Unlock()
				return
			}
			s.mu.Unlock()
		} else {
			if !isReconnect && rawCfg.Settings.AutoSave && s.mgr.store != nil {
				s.mgr.store.AddWSHistory(rawCfg, hs, "")
			}
			s.conn = conn
			s.br = br
			s.handshake = hs
			s.url = hs.URL
			s.subprotocol = hs.Subprotocol
			s.status = "connected"
			s.connectedAt = time.Now().UnixMilli()
			s.lastErr = ""
			s.everConnected = true
			s.reconnectAttempt = 0
			attempt = 0
			s.appendSysLocked("connected", hs.URL)
			s.broadcastLocked(WSEvent{Type: "state", State: s.snapshotLocked(false)})
			s.mu.Unlock()

			// 启动自动心跳 Ping
			hbDone := make(chan struct{})
			hbCancelCtx, hbCancel := context.WithCancel(ctx)
			if rawCfg.Settings.HeartbeatEnabled {
				interval := time.Duration(rawCfg.Settings.HeartbeatIntervalMs) * time.Millisecond
				if interval < 100*time.Millisecond {
					interval = 30 * time.Second
				}
				go s.heartbeatLoop(hbCancelCtx, gen, conn, interval, hbDone)
			} else {
				close(hbDone)
			}

			// 阻塞读帧
			closeCode, closeReason, readErr := s.readLoop(gen, conn, br)
			hbCancel()
			<-hbDone
			_ = conn.Close()

			s.mu.Lock()
			if s.gen != gen {
				s.mu.Unlock()
				return
			}
			s.conn = nil
			s.br = nil
			s.connectedAt = 0
			manual := s.manualClose || ctx.Err() != nil
			if readErr != nil && !manual {
				s.lastErr = readErr.Error()
			}
			shouldReconnect := !manual && s.everConnected && rawCfg.Settings.ReconnectEnabled
			if !shouldReconnect || attempt >= maxAttempts {
				s.status = "disconnected"
				detail := formatCloseSummary(closeCode, closeReason)
				if detail == "" && readErr != nil && !manual {
					detail = readErr.Error()
				}
				s.appendSysLocked("disconnected", detail)
				s.broadcastLocked(WSEvent{Type: "state", State: s.snapshotLocked(false)})
				s.mu.Unlock()
				return
			}
			s.mu.Unlock()
		}

		// 计算指数退避重连等待时间
		attempt++
		baseMs := rawCfg.Settings.ReconnectBaseMs
		if baseMs <= 0 {
			baseMs = 1000
		}
		maxMs := rawCfg.Settings.ReconnectMaxMs
		if maxMs <= 0 {
			maxMs = 30000
		}
		delay := time.Duration(baseMs) * time.Millisecond
		for i := 1; i < attempt && delay < time.Duration(maxMs)*time.Millisecond; i++ {
			delay *= 2
		}
		if delay > time.Duration(maxMs)*time.Millisecond {
			delay = time.Duration(maxMs) * time.Millisecond
		}

		s.mu.Lock()
		if s.gen != gen || s.manualClose || ctx.Err() != nil {
			s.mu.Unlock()
			return
		}
		s.status = "reconnecting"
		s.reconnectAttempt = attempt
		s.appendSysLocked("reconnecting", fmt.Sprintf("#%d", attempt))
		s.broadcastLocked(WSEvent{Type: "state", State: s.snapshotLocked(false)})
		s.mu.Unlock()

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (s *wsSession) heartbeatLoop(ctx context.Context, gen uint64, conn net.Conn, interval time.Duration, done chan struct{}) {
	defer close(done)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			active := s.gen == gen && s.conn == conn && s.status == "connected"
			s.mu.Unlock()
			if !active {
				return
			}
			if err := s.writeFrame(conn, wsOpPing, nil); err != nil {
				return
			}
			s.mu.Lock()
			if s.gen == gen {
				s.appendFrameLocked("up", "ping", wsOpPing, nil, 0, "")
			}
			s.mu.Unlock()
		}
	}
}

func (s *wsSession) readLoop(gen uint64, conn net.Conn, br *bufio.Reader) (int, string, error) {
	var fragOp int
	var fragBuf bytes.Buffer

	for {
		fin, opcode, payload, err := readWSFrame(br)
		if err != nil {
			return 0, "", err
		}
		s.mu.Lock()
		stale := s.gen != gen
		s.mu.Unlock()
		if stale {
			return 0, "", nil
		}

		switch opcode {
		case wsOpPing:
			s.mu.Lock()
			s.appendFrameLocked("down", "ping", wsOpPing, payload, 0, "")
			s.mu.Unlock()
			if err := s.writeFrame(conn, wsOpPong, payload); err == nil {
				s.mu.Lock()
				s.appendFrameLocked("up", "pong", wsOpPong, payload, 0, "")
				s.mu.Unlock()
			}
		case wsOpPong:
			s.mu.Lock()
			s.appendFrameLocked("down", "pong", wsOpPong, payload, 0, "")
			s.mu.Unlock()
		case wsOpClose:
			code, reason := parseClosePayload(payload)
			s.mu.Lock()
			s.appendFrameLocked("down", "close", wsOpClose, payload, code, reason)
			s.mu.Unlock()
			// 回写 Close 帧完成 RFC 6455 关闭握手
			_ = conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
			_ = s.writeFrame(conn, wsOpClose, buildClosePayload(code, reason))
			return code, reason, nil
		case wsOpCont:
			if fragOp == 0 {
				continue
			}
			if fragBuf.Len()+len(payload) > wsMaxFramePayload {
				return 1009, "message too big", errors.New("websocket message exceeds limit")
			}
			fragBuf.Write(payload)
			if fin {
				full := append([]byte(nil), fragBuf.Bytes()...)
				kind := "text"
				op := fragOp
				if op == wsOpBinary {
					kind = "binary"
				}
				fragOp = 0
				fragBuf.Reset()
				s.mu.Lock()
				s.appendFrameLocked("down", kind, op, full, 0, "")
				s.mu.Unlock()
			}
		case wsOpText, wsOpBinary:
			if fin {
				kind := "text"
				if opcode == wsOpBinary {
					kind = "binary"
				}
				s.mu.Lock()
				s.appendFrameLocked("down", kind, opcode, payload, 0, "")
				s.mu.Unlock()
			} else {
				fragOp = opcode
				fragBuf.Reset()
				fragBuf.Write(payload)
			}
		}
	}
}

func (s *wsSession) writeFrame(conn net.Conn, opcode int, payload []byte) error {
	var buf bytes.Buffer
	encodeClientFrame(&buf, opcode, payload)
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	_, err := conn.Write(buf.Bytes())
	return err
}

func encodeClientFrame(out *bytes.Buffer, opcode int, payload []byte) {
	var hdr [14]byte
	hdr[0] = 0x80 | byte(opcode&0x0F)
	n := 2
	switch {
	case len(payload) < 126:
		hdr[1] = 0x80 | byte(len(payload))
	case len(payload) <= 0xFFFF:
		hdr[1] = 0x80 | 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(len(payload)))
		n = 4
	default:
		hdr[1] = 0x80 | 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(len(payload)))
		n = 10
	}
	out.Write(hdr[:n])

	var key [4]byte
	_, _ = rand.Read(key[:])
	out.Write(key[:])
	start := out.Len()
	out.Write(payload)
	b := out.Bytes()[start:]
	for i := range b {
		b[i] ^= key[i%4]
	}
}

func readWSFrame(br *bufio.Reader) (fin bool, opcode int, payload []byte, err error) {
	var hdr [2]byte
	if _, err = io.ReadFull(br, hdr[:]); err != nil {
		return false, 0, nil, err
	}
	fin = (hdr[0] & 0x80) != 0
	opcode = int(hdr[0] & 0x0F)
	masked := (hdr[1] & 0x80) != 0
	length := uint64(hdr[1] & 0x7F)

	switch length {
	case 126:
		var ext [2]byte
		if _, err = io.ReadFull(br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err = io.ReadFull(br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	if length > wsMaxFramePayload {
		return false, 0, nil, errors.New("websocket frame exceeds limit")
	}

	var maskKey [4]byte
	if masked {
		if _, err = io.ReadFull(br, maskKey[:]); err != nil {
			return false, 0, nil, err
		}
	}
	payload = make([]byte, length)
	if length > 0 {
		if _, err = io.ReadFull(br, payload); err != nil {
			return false, 0, nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= maskKey[i%4]
			}
		}
	}
	return fin, opcode, payload, nil
}

func (s *wsSession) appendFrameLocked(dir, kind string, opcode int, payload []byte, closeCode int, closeReason string) WSMessage {
	seq := s.nextSeq
	s.nextSeq++
	msg := WSMessage{
		Seq:         seq,
		Dir:         dir,
		Kind:        kind,
		Opcode:      opcode,
		FullLen:     len(payload),
		CloseCode:   closeCode,
		CloseReason: closeReason,
		TimeMs:      time.Now().UnixMilli(),
	}
	if len(payload) > wsPreviewLimit {
		msg.Truncated = true
		cp := make([]byte, len(payload))
		copy(cp, payload)
		s.fullPayloads[seq] = cp
		pv := payload[:wsPreviewLimit]
		if kind == "binary" {
			msg.RawB64 = base64.StdEncoding.EncodeToString(pv)
		} else {
			// 避免截断 UTF-8 多字节字符导致预览乱码
			for len(pv) > 0 && !utf8.Valid(pv) {
				pv = pv[:len(pv)-1]
			}
			msg.Text = string(pv)
		}
	} else if len(payload) > 0 {
		if kind == "binary" {
			msg.RawB64 = base64.StdEncoding.EncodeToString(payload)
		} else if kind == "close" {
			msg.Text = closeReason
		} else {
			msg.Text = string(payload)
		}
	}
	s.pushMessageLocked(msg)
	return msg
}

func (s *wsSession) appendSysLocked(event, detail string) WSMessage {
	seq := s.nextSeq
	s.nextSeq++
	msg := WSMessage{
		Seq:      seq,
		Dir:      "sys",
		Kind:     "sys",
		SysEvent: event,
		Text:     detail,
		TimeMs:   time.Now().UnixMilli(),
	}
	s.pushMessageLocked(msg)
	return msg
}

func (s *wsSession) pushMessageLocked(msg WSMessage) {
	if len(s.messages) >= wsMaxMessages {
		evicted := s.messages[0]
		s.messages = append(s.messages[1:], msg)
		s.dropped++
		delete(s.fullPayloads, evicted.Seq)
	} else {
		s.messages = append(s.messages, msg)
	}
	msgCopy := msg
	s.broadcastLocked(WSEvent{Type: "message", Message: &msgCopy})
}

func (s *wsSession) snapshotLocked(includeMessages bool) *WSSessionState {
	snap := &WSSessionState{
		TabKey:           s.tabKey,
		Status:           s.status,
		URL:              s.url,
		Subprotocol:      s.subprotocol,
		ConnectedAt:      s.connectedAt,
		ReconnectAttempt: s.reconnectAttempt,
		Error:            s.lastErr,
		Handshake:        s.handshake,
		MsgCount:         len(s.messages),
		Dropped:          s.dropped,
	}
	if includeMessages && len(s.messages) > 0 {
		cp := make([]WSMessage, len(s.messages))
		copy(cp, s.messages)
		snap.Messages = cp
	}
	return snap
}

func (s *wsSession) broadcastLocked(ev WSEvent) {
	for ch := range s.subs {
		select {
		case ch <- ev:
		default:
			// 慢消费者不阻塞收发主循环
		}
	}
}

func (m *WSManager) previewResolvedURL(rawCfg WSConfig) (string, error) {
	cfg := rawCfg
	if m.store != nil {
		cfg = ResolveWSInheritance(m.store.Collections(), rawCfg)
	}
	vars := map[string]string{}
	if m.store != nil {
		vars = EffectiveEnvMap(m.store.Environments())
	}
	proxyPort := 9000
	if m.bridge != nil && m.bridge.ProxyPort() > 0 {
		proxyPort = m.bridge.ProxyPort()
	}
	baseURL := strings.TrimSpace(ResolveVars(cfg.URL.Base, vars, proxyPort))
	if baseURL == "" {
		return "", errors.New(i18n.TActive(i18n.KeyCoreRestWsErrUrlEmpty))
	}
	if !strings.Contains(baseURL, "://") {
		baseURL = "ws://" + baseURL
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", errors.New(i18n.TActive(i18n.KeyCoreRestErrUrlParse, "err", err))
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "ws" && scheme != "wss" {
		return "", errors.New(i18n.TActive(i18n.KeyCoreRestWsErrBadScheme, "scheme", parsed.Scheme))
	}
	return parsed.String(), nil
}

func (m *WSManager) dialAndHandshake(ctx context.Context, rawCfg WSConfig) (net.Conn, *bufio.Reader, *WSHandshakeResult, error) {
	start := time.Now()
	hs := &WSHandshakeResult{
		Metrics: TimingMetrics{ReqStartMs: start.UnixMilli()},
	}

	proxyPort := 9000
	if m.bridge != nil && m.bridge.ProxyPort() > 0 {
		proxyPort = m.bridge.ProxyPort()
	}
	cfg := rawCfg
	if m.store != nil {
		cfg = ResolveWSInheritance(m.store.Collections(), rawCfg)
	}
	vars := map[string]string{}
	if m.store != nil {
		vars = EffectiveEnvMap(m.store.Environments())
	}

	baseURL := strings.TrimSpace(ResolveVars(cfg.URL.Base, vars, proxyPort))
	if baseURL == "" {
		hs.Error = i18n.TActive(i18n.KeyCoreRestWsErrUrlEmpty)
		return nil, nil, hs, errors.New(hs.Error)
	}
	if !strings.Contains(baseURL, "://") {
		baseURL = "ws://" + baseURL
	}
	parsedBase, err := url.Parse(baseURL)
	if err != nil {
		hs.Error = i18n.TActive(i18n.KeyCoreRestErrUrlParse, "err", err)
		return nil, nil, hs, errors.New(hs.Error)
	}
	scheme := strings.ToLower(parsedBase.Scheme)
	if scheme != "ws" && scheme != "wss" {
		hs.Error = i18n.TActive(i18n.KeyCoreRestWsErrBadScheme, "scheme", parsedBase.Scheme)
		return nil, nil, hs, errors.New(hs.Error)
	}

	var hdrPairs [][2]string
	for _, h := range cfg.Headers {
		if h.Disabled {
			continue
		}
		k := strings.TrimSpace(ResolveVars(h.Key, vars, proxyPort))
		if k == "" {
			continue
		}
		lowK := strings.ToLower(k)
		if lowK == "sec-websocket-key" || lowK == "sec-websocket-version" ||
			lowK == "upgrade" || lowK == "connection" || lowK == "sec-websocket-protocol" {
			continue
		}
		v := ResolveVars(h.Value, vars, proxyPort)
		if errMsg := validateHeaderPair(k, v); errMsg != "" {
			hs.Error = errMsg
			return nil, nil, hs, errors.New(errMsg)
		}
		hdrPairs = append(hdrPairs, [2]string{k, v})
	}

	queryItems := make([]KVItem, 0, len(cfg.URL.Query))
	for _, q := range cfg.URL.Query {
		if q.Disabled {
			continue
		}
		k := ResolveVars(q.Key, vars, proxyPort)
		if strings.TrimSpace(k) == "" {
			continue
		}
		queryItems = append(queryItems, KVItem{
			Key:   k,
			Value: ResolveVars(q.Value, vars, proxyPort),
		})
	}

	ApplyAuth(cfg.Auth, vars, proxyPort, &hdrPairs, &queryItems)

	finalURL := assembleURL(parsedBase, queryItems, ResolveVars(cfg.URL.Fragment, vars, proxyPort), cfg.Settings.OmitEqualSign)
	parsedFinal, err := url.Parse(finalURL)
	if err != nil {
		hs.Error = i18n.TActive(i18n.KeyCoreRestErrUrlParse, "err", err)
		return nil, nil, hs, errors.New(hs.Error)
	}
	hs.URL = finalURL

	// 自动 Cookie 注入（Cookie Jar 以 http/https 匹配）
	httpScheme := "http"
	if scheme == "wss" {
		httpScheme = "https"
	}
	cookieMatchURL := httpScheme + "://" + parsedFinal.Host + parsedFinal.RequestURI()
	if cfg.Settings.AutoCookie && m.store != nil && !hasHeader(hdrPairs, "Cookie") {
		matched := MatchCookies(m.store.Cookies(), cookieMatchURL, time.Now())
		if len(matched) > 0 {
			parts := make([]string, 0, len(matched))
			for _, ck := range matched {
				parts = append(parts, ck.Name+"="+ck.Value)
			}
			hdrPairs = append(hdrPairs, [2]string{"Cookie", strings.Join(parts, "; ")})
		}
	}

	if cfg.Settings.AutoID && !hasHeader(hdrPairs, "Qing-Id") {
		traceID := "qing-id-" + newUUIDv4()
		hdrPairs = append(hdrPairs, [2]string{"Qing-Id", traceID})
		hs.Metrics.RequestID = traceID
	}

	var subprotos []string
	for _, p := range cfg.Subprotocols {
		rp := strings.TrimSpace(ResolveVars(p, vars, proxyPort))
		if rp != "" {
			subprotos = append(subprotos, rp)
		}
	}

	timeout := time.Duration(cfg.Settings.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 解析代理配置
	proxyURL, tlsRootCAs := m.resolveWSProxy(cfg.Settings, parsedFinal)

	targetHost := parsedFinal.Hostname()
	targetPort := parsedFinal.Port()
	if targetPort == "" {
		if scheme == "wss" {
			targetPort = "443"
		} else {
			targetPort = "80"
		}
	}
	targetAddr := net.JoinHostPort(targetHost, targetPort)

	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	var rawConn net.Conn
	useAbsoluteURI := false

	if proxyURL != nil && (strings.EqualFold(proxyURL.Scheme, "http") || strings.EqualFold(proxyURL.Scheme, "https")) {
		pHost := proxyURL.Hostname()
		pPort := proxyURL.Port()
		if pPort == "" {
			if strings.EqualFold(proxyURL.Scheme, "https") {
				pPort = "443"
			} else {
				pPort = "80"
			}
		}
		pAddr := net.JoinHostPort(pHost, pPort)
		cStart := time.Now()
		pConn, derr := dialer.DialContext(dialCtx, "tcp", pAddr)
		hs.Metrics.ConnectMs = float64(time.Since(cStart).Microseconds()) / 1000.0
		if derr != nil {
			hs.Error = derr.Error()
			hs.Metrics.TotalMs = float64(time.Since(start).Microseconds()) / 1000.0
			return nil, nil, hs, derr
		}
		if strings.EqualFold(proxyURL.Scheme, "https") {
			pTLS := tls.Client(pConn, &tls.Config{ServerName: pHost, InsecureSkipVerify: !cfg.Settings.SSLVerify}) // nolint:gosec
			if herr := pTLS.HandshakeContext(dialCtx); herr != nil {
				_ = pConn.Close()
				hs.Error = herr.Error()
				return nil, nil, hs, herr
			}
			pConn = pTLS
		}
		if scheme == "wss" {
			// 通过 HTTP 代理发 CONNECT 建立隧道
			connectReq := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\n", targetAddr, targetAddr)
			if proxyURL.User != nil {
				pw, _ := proxyURL.User.Password()
				tok := base64.StdEncoding.EncodeToString([]byte(proxyURL.User.Username() + ":" + pw))
				connectReq += "Proxy-Authorization: Basic " + tok + "\r\n"
			}
			connectReq += "\r\n"
			_ = pConn.SetDeadline(time.Now().Add(timeout))
			if _, werr := pConn.Write([]byte(connectReq)); werr != nil {
				_ = pConn.Close()
				hs.Error = werr.Error()
				return nil, nil, hs, werr
			}
			pbr := bufio.NewReader(pConn)
			cResp, rerr := http.ReadResponse(pbr, &http.Request{Method: http.MethodConnect})
			if rerr != nil {
				_ = pConn.Close()
				hs.Error = rerr.Error()
				return nil, nil, hs, rerr
			}
			_ = cResp.Body.Close()
			if cResp.StatusCode != 200 {
				_ = pConn.Close()
				err := fmt.Errorf("proxy CONNECT failed: %s", cResp.Status)
				hs.Error = err.Error()
				return nil, nil, hs, err
			}
			_ = pConn.SetDeadline(time.Time{})
		} else {
			useAbsoluteURI = true
		}
		rawConn = pConn
		hs.Metrics.RemoteAddr = pConn.RemoteAddr().String()
	} else {
		// 直连：分离测量 DNS 与 TCP Connect 耗时
		dialAddr := targetAddr
		if net.ParseIP(targetHost) == nil {
			dStart := time.Now()
			ips, lerr := net.DefaultResolver.LookupIPAddr(dialCtx, targetHost)
			hs.Metrics.DNSMs = float64(time.Since(dStart).Microseconds()) / 1000.0
			if lerr == nil && len(ips) > 0 {
				dialAddr = net.JoinHostPort(ips[0].IP.String(), targetPort)
			}
		}
		cStart := time.Now()
		conn, derr := dialer.DialContext(dialCtx, "tcp", dialAddr)
		hs.Metrics.ConnectMs = float64(time.Since(cStart).Microseconds()) / 1000.0
		if derr != nil {
			hs.Error = derr.Error()
			hs.Metrics.TotalMs = float64(time.Since(start).Microseconds()) / 1000.0
			return nil, nil, hs, derr
		}
		rawConn = conn
		hs.Metrics.RemoteAddr = conn.RemoteAddr().String()
	}

	var conn net.Conn = rawConn
	if scheme == "wss" {
		tlsCfg := &tls.Config{
			ServerName:         targetHost,
			InsecureSkipVerify: !cfg.Settings.SSLVerify, // nolint:gosec
			NextProtos:         []string{"http/1.1"},
		}
		if tlsRootCAs != nil {
			tlsCfg.RootCAs = tlsRootCAs
		}
		tStart := time.Now()
		tConn := tls.Client(rawConn, tlsCfg)
		if herr := tConn.HandshakeContext(dialCtx); herr != nil {
			_ = rawConn.Close()
			hs.Error = herr.Error()
			hs.Metrics.TotalMs = float64(time.Since(start).Microseconds()) / 1000.0
			return nil, nil, hs, herr
		}
		hs.Metrics.TLSMs = float64(time.Since(tStart).Microseconds()) / 1000.0
		cs := tConn.ConnectionState()
		hs.Metrics.TLSVersion = tlsVersionName(cs.Version)
		hs.Metrics.CipherSuite = tls.CipherSuiteName(cs.CipherSuite)
		hs.Metrics.ALPN = cs.NegotiatedProtocol
		conn = tConn
	}

	// 构造 HTTP/1.1 Upgrade 握手请求
	var keyBytes [16]byte
	_, _ = rand.Read(keyBytes[:])
	wsKey := base64.StdEncoding.EncodeToString(keyBytes[:])

	reqURI := parsedFinal.RequestURI()
	if reqURI == "" {
		reqURI = "/"
	}
	if useAbsoluteURI {
		reqURI = httpScheme + "://" + parsedFinal.Host + reqURI
	}

	reqHeaders := http.Header{}
	for _, h := range hdrPairs {
		reqHeaders.Add(h[0], h[1])
	}
	if !hasHeader(hdrPairs, "User-Agent") {
		reqHeaders.Set("User-Agent", "qing/1.2")
	}
	reqHeaders.Set("Upgrade", "websocket")
	reqHeaders.Set("Connection", "Upgrade")
	reqHeaders.Set("Sec-WebSocket-Key", wsKey)
	reqHeaders.Set("Sec-WebSocket-Version", "13")
	if len(subprotos) > 0 {
		reqHeaders.Set("Sec-WebSocket-Protocol", strings.Join(subprotos, ", "))
	}
	if useAbsoluteURI && proxyURL != nil && proxyURL.User != nil {
		pw, _ := proxyURL.User.Password()
		tok := base64.StdEncoding.EncodeToString([]byte(proxyURL.User.Username() + ":" + pw))
		reqHeaders.Set("Proxy-Authorization", "Basic "+tok)
	}

	var reqBuf bytes.Buffer
	fmt.Fprintf(&reqBuf, "GET %s HTTP/1.1\r\n", reqURI)
	hostVal := parsedFinal.Host
	for _, h := range hdrPairs {
		if strings.EqualFold(h[0], "Host") {
			hostVal = h[1]
			reqHeaders.Del(h[0])
		}
	}
	fmt.Fprintf(&reqBuf, "Host: %s\r\n", hostVal)
	_ = reqHeaders.Write(&reqBuf)
	reqBuf.WriteString("\r\n")

	hs.ReqHeaders = [][2]string{{"Host", hostVal}}
	for k, vals := range reqHeaders {
		for _, v := range vals {
			hs.ReqHeaders = append(hs.ReqHeaders, [2]string{k, v})
		}
	}
	hs.Metrics.ReqHeaderBytes = int64(reqBuf.Len())

	sendStart := time.Now()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, werr := conn.Write(reqBuf.Bytes()); werr != nil {
		_ = conn.Close()
		hs.Error = werr.Error()
		hs.Metrics.TotalMs = float64(time.Since(start).Microseconds()) / 1000.0
		return nil, nil, hs, werr
	}
	hs.Metrics.SendMs = float64(time.Since(sendStart).Microseconds()) / 1000.0
	hs.Metrics.ReqEndMs = time.Now().UnixMilli()

	br := bufio.NewReaderSize(conn, 32*1024)
	ttfbStart := time.Now()
	resp, rerr := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	hs.Metrics.TTFBMs = float64(time.Since(ttfbStart).Microseconds()) / 1000.0
	hs.Metrics.RespStartMs = time.Now().UnixMilli()
	hs.Metrics.RespEndMs = hs.Metrics.RespStartMs
	hs.Metrics.TotalMs = float64(time.Since(start).Microseconds()) / 1000.0
	if rerr != nil {
		_ = conn.Close()
		hs.Error = rerr.Error()
		return nil, nil, hs, rerr
	}
	// 清除握手截止时间，进入长连接读取
	_ = conn.SetDeadline(time.Time{})

	hs.StatusCode = resp.StatusCode
	hs.StatusText = resp.Status
	hs.Protocol = resp.Proto
	var respHdrBytes int64
	for k, vals := range resp.Header {
		for _, v := range vals {
			hs.RespHeaders = append(hs.RespHeaders, [2]string{k, v})
			respHdrBytes += int64(len(k) + len(v) + 4)
		}
	}
	hs.Metrics.RespHeaderBytes = respHdrBytes
	hs.Subprotocol = strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Protocol"))

	if cfg.Settings.AutoCookie && m.store != nil {
		if sc := resp.Header.Values("Set-Cookie"); len(sc) > 0 {
			m.store.StoreSetCookies(cookieMatchURL, sc)
		}
	}

	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = resp.Body.Close()
		_ = conn.Close()
		err := errors.New(i18n.TActive(i18n.KeyCoreRestWsErrHandshakeStatus, "status", resp.Status))
		hs.Error = err.Error()
		return nil, nil, hs, err
	}
	expectedAccept := computeWSAccept(wsKey)
	if strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Accept")) != expectedAccept {
		_ = conn.Close()
		err := errors.New(i18n.TActive(i18n.KeyCoreRestWsErrBadAccept))
		hs.Error = err.Error()
		return nil, nil, hs, err
	}

	return conn, br, hs, nil
}

func (m *WSManager) resolveWSProxy(s WSSettings, target *url.URL) (*url.URL, *x509.CertPool) {
	switch strings.ToLower(strings.TrimSpace(s.Proxy.Type)) {
	case "none":
		return nil, nil
	case "debug":
		if m.bridge == nil {
			return nil, nil
		}
		addr := strings.TrimSpace(m.bridge.ProxyAddr())
		if addr == "" {
			return nil, nil
		}
		probe, err := net.DialTimeout("tcp", addr, 250*time.Millisecond)
		if err != nil {
			return nil, nil
		}
		_ = probe.Close()
		pURL, err := url.Parse("http://" + addr)
		if err != nil {
			return nil, nil
		}
		var pool *x509.CertPool
		if caPEM := m.bridge.CACertPEM(); len(caPEM) > 0 {
			pool, err = x509.SystemCertPool()
			if err != nil || pool == nil {
				pool = x509.NewCertPool()
			}
			pool.AppendCertsFromPEM(caPEM)
		}
		return pURL, pool
	case "custom":
		raw := strings.TrimSpace(s.Proxy.Value)
		if raw == "" {
			return nil, nil
		}
		if !strings.Contains(raw, "://") {
			raw = "http://" + raw
		}
		u, err := url.Parse(raw)
		if err != nil {
			return nil, nil
		}
		return u, nil
	default: // system
		if m.bridge != nil && strings.TrimSpace(m.bridge.UpstreamProxyURL()) != "" {
			if u, err := url.Parse(strings.TrimSpace(m.bridge.UpstreamProxyURL())); err == nil {
				return u, nil
			}
		}
		scheme := "http"
		if strings.EqualFold(target.Scheme, "wss") {
			scheme = "https"
		}
		req := &http.Request{URL: &url.URL{Scheme: scheme, Host: target.Host}}
		if u, err := http.ProxyFromEnvironment(req); err == nil {
			return u, nil
		}
		return nil, nil
	}
}

func computeWSAccept(key string) string {
	h := sha1.New()
	_, _ = h.Write([]byte(key))
	_, _ = h.Write([]byte(wsClientGUID))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

func buildClosePayload(code int, reason string) []byte {
	if code <= 0 {
		code = 1000
	}
	b := make([]byte, 2+len(reason))
	binary.BigEndian.PutUint16(b[:2], uint16(code))
	copy(b[2:], reason)
	return b
}

func parseClosePayload(p []byte) (int, string) {
	if len(p) < 2 {
		return 1005, ""
	}
	code := int(binary.BigEndian.Uint16(p[:2]))
	reason := ""
	if len(p) > 2 {
		reason = string(p[2:])
	}
	return code, reason
}

func formatCloseSummary(code int, reason string) string {
	if code <= 0 && reason == "" {
		return ""
	}
	if reason == "" {
		return fmt.Sprintf("%d", code)
	}
	return fmt.Sprintf("%d %s", code, reason)
}

func stripWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\r', '\n':
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
