package grpcclient

// gRPC 4 模式客户端会话引擎（Unary / Server Stream / Client Stream / Bidi Stream）。
// 设计对齐 internal/rest/ws_client.go：多会话并发管理 + SSE 事件订阅 + 完整 Metadata/Trailers 采集。

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"qing/core/internal/proxy"

	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	maxMessagesPerSession       = 1000
	maxFrameRawBytes            = 64 * 1024 * 1024
	maxFrameDecompressedBytes   = 16 * 1024 * 1024
	maxSessionDecompressedBytes = 64 * 1024 * 1024
	maxStreamHexPreviewBytes    = 64 * 1024
	maxStreamB64PreviewBytes    = 64 * 1024
)

// readBounded 增量读取最多 n 字节，防止恶意帧头声明超大长度触发盲目预分配 OOM。
func readBounded(r io.Reader, n uint32) ([]byte, error) {
	if n == 0 {
		return nil, nil
	}
	initCap := int(n)
	if initCap > 32*1024 {
		initCap = 32 * 1024
	}
	buf := make([]byte, 0, initCap)
	var chunk [32 * 1024]byte
	rem := int64(n)
	for rem > 0 {
		want := len(chunk)
		if int64(want) > rem {
			want = int(rem)
		}
		nr, err := r.Read(chunk[:want])
		if nr > 0 {
			buf = append(buf, chunk[:nr]...)
			rem -= int64(nr)
		}
		if err != nil {
			if err == io.EOF && rem == 0 {
				return buf, nil
			}
			if err == io.EOF {
				return buf, io.ErrUnexpectedEOF
			}
			return buf, err
		}
	}
	return buf, nil
}

// StartRequest 启动一次 gRPC 调用或流式会话。
type StartRequest struct {
	SessionID   string           `json:"sessionId"`
	FullPath    string           `json:"fullPath"`    // /pkg.Service/Method
	CallType    string           `json:"callType"`    // unary | server_stream | client_stream | bidi_stream (空=按 Schema 自动)
	PayloadMode string           `json:"payloadMode"` // json | raw-hex | raw-b64
	Payload     string           `json:"payload"`     // 初始消息内容（Client/Bidi 可留空后逐条发送）
	ReqMessage  string           `json:"reqMessage,omitempty"`
	RespMessage string           `json:"respMessage,omitempty"`
	Transport   TransportOptions `json:"transport"`
}

// SendRequest 在活跃的 Client/Bidi 流上发送一条消息。
type SendRequest struct {
	SessionID   string `json:"sessionId"`
	PayloadMode string `json:"payloadMode"` // json | raw-hex | raw-b64 (空=沿用会话)
	Payload     string `json:"payload"`
}

// StreamMessage 记录时间线上的一条发送或接收消息帧。
type StreamMessage struct {
	Seq           int    `json:"seq"`
	Dir           string `json:"dir"` // "out" | "in"
	Timestamp     int64  `json:"timestamp"`
	RawSize       int    `json:"rawSize"`
	DecodedSize   int    `json:"decodedSize"`
	Compressed    bool   `json:"compressed,omitempty"`
	MessageType   string `json:"messageType,omitempty"`
	SchemaMatched bool   `json:"schemaMatched,omitempty"`
	JSON          any    `json:"json,omitempty"`
	Wire          any    `json:"wire,omitempty"`
	RawHex        string `json:"rawHex,omitempty"`
	RawB64        string `json:"rawB64,omitempty"`
	RawTruncated  bool   `json:"rawTruncated,omitempty"`
	Error         string `json:"error,omitempty"`
}

// SessionSnapshot 描述会话完整只读快照。
type SessionSnapshot struct {
	SessionID      string          `json:"sessionId"`
	Status         string          `json:"status"` // idle | connecting | streaming | half_closed | completed | error | cancelled
	Target         string          `json:"target"`
	FullPath       string          `json:"fullPath"`
	Protocol       string          `json:"protocol"`
	CallType       string          `json:"callType"`
	PayloadMode    string          `json:"payloadMode"`
	HTTPStatus     int             `json:"httpStatus,omitempty"`
	GRPCStatus     string          `json:"grpcStatus,omitempty"`
	GRPCStatusName string          `json:"grpcStatusName,omitempty"`
	GRPCMessage    string          `json:"grpcMessage,omitempty"`
	Error          string          `json:"error,omitempty"`
	Headers        [][2]string     `json:"headers,omitempty"`
	Trailers       [][2]string     `json:"trailers,omitempty"`
	Messages       []StreamMessage `json:"messages"`
	Dropped        int             `json:"dropped,omitempty"`
	StartedAt      int64           `json:"startedAt,omitempty"`
	EndedAt        int64           `json:"endedAt,omitempty"`
	ElapsedMs      int64           `json:"elapsedMs,omitempty"`
}

// StreamEvent 是 SSE 订阅通道推送的增量事件。
type StreamEvent struct {
	Type     string           `json:"type"` // state | headers | trailers | message | cleared
	State    *SessionSnapshot `json:"state,omitempty"`
	Headers  [][2]string      `json:"headers,omitempty"`
	Trailers [][2]string      `json:"trailers,omitempty"`
	Message  *StreamMessage   `json:"message,omitempty"`
}

type session struct {
	mu      sync.Mutex
	snap    SessionSnapshot
	nextSeq int

	cancel      context.CancelFunc
	runCtx      context.Context
	reqPipeW    *io.PipeWriter
	initDone    chan struct{}
	sendMu      sync.Mutex
	compression string
	protocol    string
	reqMD       protoreflect.MessageDescriptor
	respMD      protoreflect.MessageDescriptor
	reqMsgName  string
	reg         *proxy.ProtoRegistry
	runGen      uint64
	halfClosed  bool

	subs    map[chan StreamEvent]struct{}
	subDrop map[chan StreamEvent]int
}

// SessionManager 管理多个并发 gRPC 会话与可复用 HTTP/2 Transport 连接池。
type SessionManager struct {
	mu       sync.Mutex
	sessions map[string]*session
	clients  map[string]*http.Client
	reg      *proxy.ProtoRegistry
	onFinish func(snap SessionSnapshot, req StartRequest)
}

func NewSessionManager(reg *proxy.ProtoRegistry) *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*session),
		clients:  make(map[string]*http.Client),
		reg:      reg,
	}
}

func (m *SessionManager) getOrBuildClient(opts TransportOptions) (*http.Client, error) {
	key := TransportCacheKey(opts)
	m.mu.Lock()
	if c, ok := m.clients[key]; ok {
		m.mu.Unlock()
		return c, nil
	}
	m.mu.Unlock()

	c, err := BuildHTTPClient(opts)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	if existing, ok := m.clients[key]; ok {
		m.mu.Unlock()
		c.CloseIdleConnections()
		return existing, nil
	}
	m.clients[key] = c
	m.mu.Unlock()
	return c, nil
}

// SetOnFinish 注册会话结束时的回调（用于自动写入调用历史）。
func (m *SessionManager) SetOnFinish(fn func(snap SessionSnapshot, req StartRequest)) {
	m.mu.Lock()
	m.onFinish = fn
	m.mu.Unlock()
}

func (m *SessionManager) getOrCreate(id string) *session {
	id = strings.TrimSpace(id)
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[id]; ok {
		return s
	}
	s := &session{
		snap: SessionSnapshot{
			SessionID: id,
			Status:    "idle",
			Messages:  []StreamMessage{},
		},
		subs:    make(map[chan StreamEvent]struct{}),
		subDrop: make(map[chan StreamEvent]int),
	}
	m.sessions[id] = s
	return s
}

func (s *session) snapshotLocked(includeMsgs bool) SessionSnapshot {
	cp := s.snap
	if len(s.snap.Headers) > 0 {
		cp.Headers = append([][2]string{}, s.snap.Headers...)
	}
	if len(s.snap.Trailers) > 0 {
		cp.Trailers = append([][2]string{}, s.snap.Trailers...)
	}
	if includeMsgs {
		cp.Messages = append([]StreamMessage{}, s.snap.Messages...)
	} else {
		cp.Messages = nil
	}
	return cp
}

func (s *session) broadcastLocked(ev StreamEvent) {
	for ch := range s.subs {
		select {
		case ch <- ev:
		default:
			// 慢订阅者跳过避免阻塞收发循环，并记录丢失事件数供 SSE 提示前端 resync
			if s.subDrop != nil {
				s.subDrop[ch]++
			}
		}
	}
}

// DrainSubDropped 返回并清零某订阅通道累计丢失的事件数。
func (m *SessionManager) DrainSubDropped(sessionID string, ch <-chan StreamEvent) int {
	sessionID = strings.TrimSpace(sessionID)
	m.mu.Lock()
	s := m.sessions[sessionID]
	m.mu.Unlock()
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for subCh, n := range s.subDrop {
		if subCh == ch {
			s.subDrop[subCh] = 0
			return n
		}
	}
	return 0
}

func (s *session) appendMessageLocked(msg StreamMessage) StreamMessage {
	msg.Seq = s.nextSeq
	s.nextSeq++
	if msg.Timestamp == 0 {
		msg.Timestamp = time.Now().UnixMilli()
	}
	s.snap.Messages = append(s.snap.Messages, msg)
	if len(s.snap.Messages) > maxMessagesPerSession {
		overflow := len(s.snap.Messages) - maxMessagesPerSession
		s.snap.Messages = append([]StreamMessage{}, s.snap.Messages[overflow:]...)
		s.snap.Dropped += overflow
	}
	s.broadcastLocked(StreamEvent{Type: "message", Message: &msg})
	return msg
}

func (s *session) setStatusLocked(status string) {
	s.snap.Status = status
	cp := s.snapshotLocked(false)
	s.broadcastLocked(StreamEvent{Type: "state", State: &cp})
}

func (m *SessionManager) State(sessionID string, includeMsgs bool) SessionSnapshot {
	sessionID = strings.TrimSpace(sessionID)
	m.mu.Lock()
	s := m.sessions[sessionID]
	m.mu.Unlock()
	if s == nil {
		return SessionSnapshot{SessionID: sessionID, Status: "idle", Messages: []StreamMessage{}}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked(includeMsgs)
}

func (m *SessionManager) Subscribe(sessionID string) (SessionSnapshot, <-chan StreamEvent, func()) {
	s := m.getOrCreate(sessionID)
	ch := make(chan StreamEvent, 64)
	s.mu.Lock()
	snap := s.snapshotLocked(true)
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	unsub := func() {
		s.mu.Lock()
		if _, ok := s.subs[ch]; ok {
			delete(s.subs, ch)
			delete(s.subDrop, ch)
			close(ch)
		}
		s.mu.Unlock()
	}
	return snap, ch, unsub
}

func (m *SessionManager) Start(req StartRequest) (SessionSnapshot, error) {
	sid := strings.TrimSpace(req.SessionID)
	if sid == "" {
		return SessionSnapshot{}, errors.New("sessionId is required")
	}
	fullPath := strings.TrimSpace(req.FullPath)
	if fullPath == "" {
		return SessionSnapshot{}, errors.New("method path is required")
	}
	if !strings.HasPrefix(fullPath, "/") {
		fullPath = "/" + fullPath
	}
	protoMode := NormalizeProtocol(req.Transport.Protocol)
	scheme, hostPort, err := NormalizeTarget(req.Transport.Target, protoMode, req.Transport.UseTLSForWeb)
	if err != nil {
		return SessionSnapshot{}, err
	}

	payloadMode := strings.ToLower(strings.TrimSpace(req.PayloadMode))
	if payloadMode == "" {
		payloadMode = "json"
	}

	var reqMD, respMD protoreflect.MessageDescriptor
	var reqMsgName string
	callType := strings.ToLower(strings.TrimSpace(req.CallType))
	if m.reg != nil {
		if meth, ok := m.reg.MethodDescriptor(fullPath); ok && meth != nil {
			reqMD = meth.Input()
			respMD = meth.Output()
			reqMsgName = string(reqMD.FullName())
			if callType == "" {
				callType = methodCallTypeFromDesc(meth)
			}
		}
		if req.ReqMessage != "" {
			if md, ok := m.reg.MessageDescriptor(req.ReqMessage); ok {
				reqMD = md
				reqMsgName = string(md.FullName())
			}
		}
		if req.RespMessage != "" {
			if md, ok := m.reg.MessageDescriptor(req.RespMessage); ok {
				respMD = md
			}
		}
	}
	if callType == "" {
		callType = "unary"
	}
	if (protoMode == "grpc-web" || protoMode == "grpc-web-text") && (callType == "client_stream" || callType == "bidi_stream") {
		return SessionSnapshot{}, errors.New("gRPC-Web does not support client or bidirectional streaming")
	}
	if payloadMode == "json" && reqMD == nil {
		return SessionSnapshot{}, fmt.Errorf("schema not found for %s; load .proto / Reflection or switch to Raw (Hex/Base64) mode", fullPath)
	}

	client, err := m.getOrBuildClient(req.Transport)
	if err != nil {
		return SessionSnapshot{}, err
	}

	hasInitialPayload := strings.TrimSpace(req.Payload) != "" || callType == "unary" || callType == "server_stream"
	var initialWire []byte
	if hasInitialPayload {
		initialWire, err = encodeSinglePayload(m.reg, reqMsgName, payloadMode, req.Payload)
		if err != nil {
			return SessionSnapshot{}, err
		}
	}

	comp := strings.ToLower(strings.TrimSpace(req.Transport.Compression))
	if comp != "gzip" {
		comp = ""
	}

	s := m.getOrCreate(sid)
	// 先取消上一轮活跃流
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.reqPipeW != nil {
		_ = s.reqPipeW.Close()
		s.reqPipeW = nil
	}
	s.runGen++
	gen := s.runGen
	ctx := context.Background()
	var cancel context.CancelFunc
	if req.Transport.TimeoutMs > 0 {
		ctx, cancel = context.WithTimeout(ctx, time.Duration(req.Transport.TimeoutMs)*time.Millisecond)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	s.cancel = cancel
	s.runCtx = ctx
	s.initDone = nil
	s.compression = comp
	s.protocol = protoMode
	s.reqMD = reqMD
	s.respMD = respMD
	s.reqMsgName = reqMsgName
	s.reg = m.reg
	s.halfClosed = false
	s.nextSeq = 0
	startedAt := time.Now()
	s.snap = SessionSnapshot{
		SessionID:   sid,
		Status:      "connecting",
		Target:      hostPort,
		FullPath:    fullPath,
		Protocol:    protoMode,
		CallType:    callType,
		PayloadMode: payloadMode,
		Messages:    []StreamMessage{},
		StartedAt:   startedAt.UnixMilli(),
	}
	cp := s.snapshotLocked(true)
	s.broadcastLocked(StreamEvent{Type: "cleared", State: &cp})
	s.broadcastLocked(StreamEvent{Type: "state", State: &cp})
	s.mu.Unlock()

	isClientStream := callType == "client_stream" || callType == "bidi_stream"
	urlStr := scheme + "://" + hostPort + fullPath

	var reqBody io.Reader
	var pr *io.PipeReader
	var pw *io.PipeWriter
	var initDone chan struct{}
	if isClientStream {
		pr, pw = io.Pipe()
		reqBody = pr
		if hasInitialPayload {
			initDone = make(chan struct{})
		}
		s.mu.Lock()
		if s.runGen != gen {
			s.mu.Unlock()
			_ = pw.Close()
			_ = pr.Close()
			cancel()
			return m.State(sid, true), nil
		}
		s.reqPipeW = pw
		s.initDone = initDone
		s.mu.Unlock()
	} else {
		framed, ferr := proxy.EncodeGRPCFrame(initialWire, frameFormatForProto(protoMode), comp)
		if ferr != nil {
			s.finishWithError(gen, startedAt, ferr, m, req)
			return m.State(sid, true), nil
		}
		reqBody = bytes.NewReader(framed)
		s.recordOutMessage(gen, initialWire, comp)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, reqBody)
	if err != nil {
		if initDone != nil {
			close(initDone)
		}
		if pw != nil {
			_ = pw.Close()
		}
		s.finishWithError(gen, startedAt, err, m, req)
		return m.State(sid, true), nil
	}
	httpReq.Header.Set("Content-Type", contentTypeForProto(protoMode))
	httpReq.Header.Set("Te", "trailers")
	httpReq.Header.Set("Grpc-Accept-Encoding", "gzip, identity")
	if comp == "gzip" {
		httpReq.Header.Set("Grpc-Encoding", "gzip")
	}
	if protoMode == "grpc-web" || protoMode == "grpc-web-text" {
		httpReq.Header.Set("X-Grpc-Web", "1")
	}
	for _, kv := range ApplyAuthToMetadata(req.Transport.Auth, req.Transport.Metadata) {
		k := strings.TrimSpace(kv[0])
		if k == "" || strings.HasPrefix(k, ":") {
			continue
		}
		httpReq.Header.Add(k, kv[1])
	}

	if isClientStream && hasInitialPayload {
		go func() {
			defer close(initDone)
			if err := s.writeFramed(pw, initialWire, comp); err == nil {
				s.recordOutMessage(gen, initialWire, comp)
			} else if !errors.Is(err, io.ErrClosedPipe) {
				s.recordOutError(gen, err)
			}
		}()
	}

	go s.runCall(gen, startedAt, client, httpReq, protoMode, m, req)
	return m.State(sid, true), nil
}

func (s *session) runCall(
	gen uint64,
	startedAt time.Time,
	client *http.Client,
	httpReq *http.Request,
	protoMode string,
	m *SessionManager,
	req StartRequest,
) {
	defer func() {
		if r := recover(); r != nil {
			s.finishWithError(gen, startedAt, fmt.Errorf("grpc panic: %v", r), m, req)
		}
	}()

	resp, err := client.Do(httpReq)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			s.finishCancelled(gen, startedAt, m, req)
			return
		}
		s.finishWithError(gen, startedAt, err, m, req)
		return
	}
	defer resp.Body.Close()

	hdrs := headerToPairs(resp.Header)
	s.mu.Lock()
	if s.runGen != gen {
		s.mu.Unlock()
		return
	}
	s.snap.HTTPStatus = resp.StatusCode
	s.snap.Headers = hdrs
	if !s.halfClosed {
		s.snap.Status = "streaming"
	}
	s.broadcastLocked(StreamEvent{Type: "headers", Headers: append([][2]string{}, hdrs...)})
	cp := s.snapshotLocked(false)
	s.broadcastLocked(StreamEvent{Type: "state", State: &cp})
	s.mu.Unlock()

	grpcEnc := strings.TrimSpace(resp.Header.Get("Grpc-Encoding"))
	var webTrailers [][2]string

	var decompressedTotal int64
	if protoMode == "grpc-web-text" {
		raw, rerr := io.ReadAll(io.LimitReader(resp.Body, maxFrameRawBytes+1))
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			if errors.Is(rerr, context.Canceled) {
				s.finishCancelled(gen, startedAt, m, req)
				return
			}
			s.finishWithError(gen, startedAt, rerr, m, req)
			return
		}
		if int64(len(raw)) > maxFrameRawBytes {
			s.finishWithError(gen, startedAt, fmt.Errorf("grpc-web-text response exceeds %d bytes limit", maxFrameRawBytes), m, req)
			return
		}
		decoded, derr := proxy.DecodeGRPCFrames(raw, "application/grpc-web-text+proto", grpcEnc)
		if derr != nil {
			s.finishWithError(gen, startedAt, derr, m, req)
			return
		}
		webTrailers = decoded.Trailers
		for _, fr := range decoded.Frames {
			s.recordInFrame(gen, fr)
		}
	} else {
		// 逐帧流式读取（5B 帧头 + 增量读取 payload），支持 Server/Bidi Streaming 实时到达并防止盲目预分配
		for {
			var hdr [5]byte
			_, err := io.ReadFull(resp.Body, hdr[:])
			if err != nil {
				if err == io.EOF {
					break
				}
				if err == io.ErrUnexpectedEOF {
					s.finishWithError(gen, startedAt, fmt.Errorf("truncated gRPC frame header: %w", err), m, req)
					return
				}
				if errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "context canceled") {
					s.finishCancelled(gen, startedAt, m, req)
					return
				}
				s.finishWithError(gen, startedAt, err, m, req)
				return
			}
			flag := hdr[0]
			msgLen := binary.BigEndian.Uint32(hdr[1:5])
			if msgLen > maxFrameRawBytes {
				s.finishWithError(gen, startedAt, fmt.Errorf("frame too large: %d bytes", msgLen), m, req)
				return
			}
			payload, rerr := readBounded(resp.Body, msgLen)
			if rerr != nil {
				if errors.Is(rerr, context.Canceled) {
					s.finishCancelled(gen, startedAt, m, req)
					return
				}
				s.finishWithError(gen, startedAt, rerr, m, req)
				return
			}
			if flag&0x80 != 0 {
				tp := payload
				if flag&0x01 != 0 && grpcEnc != "" && !strings.EqualFold(grpcEnc, "identity") {
					remain := int64(maxSessionDecompressedBytes) - decompressedTotal
					if remain <= 0 {
						s.finishWithError(gen, startedAt, fmt.Errorf("session decompression limit (%d bytes) exceeded", maxSessionDecompressedBytes), m, req)
						return
					}
					capBytes := int64(maxFrameDecompressedBytes)
					if remain < capBytes {
						capBytes = remain
					}
					if dec, derr := proxy.DecodeBodyBytes(payload, grpcEnc, capBytes); derr == nil {
						decompressedTotal += int64(len(dec))
						tp = dec
					}
				}
				webTrailers = append(webTrailers, parseTrailerLines(tp)...)
				continue
			}
			fr := proxy.GRPCFrame{
				Compressed:  flag&0x01 != 0,
				RawSize:     len(payload),
				DecodedSize: len(payload),
				Payload:     payload,
			}
			if fr.Compressed {
				enc := grpcEnc
				if enc == "" {
					enc = "gzip"
				}
				fr.Encoding = enc
				remain := int64(maxSessionDecompressedBytes) - decompressedTotal
				if remain <= 0 {
					fr.Error = fmt.Sprintf("session decompression limit (%d bytes) exceeded", maxSessionDecompressedBytes)
					s.recordInFrame(gen, fr)
					s.finishWithError(gen, startedAt, errors.New(fr.Error), m, req)
					return
				}
				capBytes := int64(maxFrameDecompressedBytes)
				if remain < capBytes {
					capBytes = remain
				}
				dec, derr := proxy.DecodeBodyBytes(payload, enc, capBytes)
				if derr != nil {
					fr.Error = fmt.Sprintf("decompress(%s) failed: %v", enc, derr)
				} else {
					decompressedTotal += int64(len(dec))
					fr.Payload = dec
					fr.DecodedSize = len(dec)
				}
			}
			s.recordInFrame(gen, fr)
		}
	}

	trailers := mergePairs(webTrailers, headerToPairs(resp.Trailer))
	grpcStatus, grpcMsg := proxy.ExtractGRPCStatus(trailers, hdrs)
	finalStatus := "completed"
	finalErr := ""
	if grpcStatus == "" {
		if resp.StatusCode == http.StatusOK {
			// 缺失 grpc-status trailer 不能伪装成 0 (OK)，按 gRPC 语义标为 UNKNOWN(2)
			grpcStatus = "2"
			if grpcMsg == "" {
				grpcMsg = "missing grpc-status trailer"
			}
			finalStatus = "error"
			finalErr = grpcMsg
		} else if resp.StatusCode >= 400 {
			finalStatus = "error"
		}
	} else if grpcStatus != "0" {
		finalStatus = "error"
	} else if resp.StatusCode >= 400 {
		finalStatus = "error"
	}

	s.mu.Lock()
	if s.runGen != gen {
		s.mu.Unlock()
		return
	}
	now := time.Now()
	s.snap.Trailers = trailers
	s.snap.GRPCStatus = grpcStatus
	s.snap.GRPCStatusName = proxy.GRPCStatusName(grpcStatus)
	s.snap.GRPCMessage = grpcMsg
	s.snap.Status = finalStatus
	if finalErr != "" && s.snap.Error == "" {
		s.snap.Error = finalErr
	}
	s.snap.EndedAt = now.UnixMilli()
	s.snap.ElapsedMs = now.Sub(startedAt).Milliseconds()
	if s.reqPipeW != nil {
		_ = s.reqPipeW.Close()
		s.reqPipeW = nil
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.broadcastLocked(StreamEvent{Type: "trailers", Trailers: append([][2]string{}, trailers...)})
	snapCopy := s.snapshotLocked(true)
	stateCopy := s.snapshotLocked(false)
	s.broadcastLocked(StreamEvent{Type: "state", State: &stateCopy})
	s.mu.Unlock()

	m.notifyFinish(snapCopy, req)
}

func buildPreviewEncoding(raw []byte) (hexStr, b64Str string, truncated bool) {
	if len(raw) == 0 {
		return "", "", false
	}
	hexSlice := raw
	if len(hexSlice) > maxStreamHexPreviewBytes {
		hexSlice = hexSlice[:maxStreamHexPreviewBytes]
		truncated = true
	}
	hexStr = hex.EncodeToString(hexSlice)
	if len(raw) <= maxStreamB64PreviewBytes {
		b64Str = base64.StdEncoding.EncodeToString(raw)
	} else {
		truncated = true
	}
	return hexStr, b64Str, truncated
}

func buildStreamMessage(dir string, rawSize, decodedSize int, compressed bool, payload []byte, md protoreflect.MessageDescriptor, initErr string) StreamMessage {
	hexStr, b64Str, truncated := buildPreviewEncoding(payload)
	msg := StreamMessage{
		Dir:          dir,
		RawSize:      rawSize,
		DecodedSize:  decodedSize,
		Compressed:   compressed,
		RawHex:       hexStr,
		RawB64:       b64Str,
		RawTruncated: truncated,
		Error:        initErr,
	}
	if msg.Error == "" && md != nil {
		msg.MessageType = string(md.FullName())
		if jv, err := proxy.DecodeMessageWithDescriptor(payload, md); err == nil {
			msg.JSON = jv
			msg.SchemaMatched = true
		} else {
			msg.Error = err.Error()
		}
	}
	if msg.JSON == nil && len(payload) > 0 {
		if wv, err := proxy.DecodeProtobufWire(payload, 0); err == nil {
			msg.Wire = wv
		} else if msg.Error == "" {
			msg.Error = err.Error()
		}
	}
	return msg
}

func (s *session) recordOutError(gen uint64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runGen != gen {
		return
	}
	s.appendMessageLocked(StreamMessage{
		Dir:   "out",
		Error: err.Error(),
	})
}

func (s *session) recordOutMessage(gen uint64, wire []byte, comp string) {
	s.mu.Lock()
	if s.runGen != gen {
		s.mu.Unlock()
		return
	}
	md := s.reqMD
	s.mu.Unlock()

	msg := buildStreamMessage("out", len(wire), len(wire), comp == "gzip", wire, md, "")

	s.mu.Lock()
	if s.runGen != gen {
		s.mu.Unlock()
		return
	}
	s.appendMessageLocked(msg)
	s.mu.Unlock()
}

func (s *session) recordInFrame(gen uint64, fr proxy.GRPCFrame) {
	s.mu.Lock()
	if s.runGen != gen {
		s.mu.Unlock()
		return
	}
	md := s.respMD
	s.mu.Unlock()

	msg := buildStreamMessage("in", fr.RawSize, fr.DecodedSize, fr.Compressed, fr.Payload, md, fr.Error)

	s.mu.Lock()
	if s.runGen != gen {
		s.mu.Unlock()
		return
	}
	s.appendMessageLocked(msg)
	s.mu.Unlock()
}

func (s *session) finishWithError(gen uint64, startedAt time.Time, err error, m *SessionManager, req StartRequest) {
	s.mu.Lock()
	if s.runGen != gen {
		s.mu.Unlock()
		return
	}
	now := time.Now()
	s.snap.Status = "error"
	s.snap.Error = err.Error()
	s.snap.EndedAt = now.UnixMilli()
	s.snap.ElapsedMs = now.Sub(startedAt).Milliseconds()
	if s.reqPipeW != nil {
		_ = s.reqPipeW.Close()
		s.reqPipeW = nil
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	snapCopy := s.snapshotLocked(true)
	stateCopy := s.snapshotLocked(false)
	s.broadcastLocked(StreamEvent{Type: "state", State: &stateCopy})
	s.mu.Unlock()
	m.notifyFinish(snapCopy, req)
}

func (s *session) finishCancelled(gen uint64, startedAt time.Time, m *SessionManager, req StartRequest) {
	s.mu.Lock()
	if s.runGen != gen {
		s.mu.Unlock()
		return
	}
	now := time.Now()
	s.snap.Status = "cancelled"
	s.snap.EndedAt = now.UnixMilli()
	s.snap.ElapsedMs = now.Sub(startedAt).Milliseconds()
	if s.reqPipeW != nil {
		_ = s.reqPipeW.Close()
		s.reqPipeW = nil
	}
	s.cancel = nil
	snapCopy := s.snapshotLocked(true)
	stateCopy := s.snapshotLocked(false)
	s.broadcastLocked(StreamEvent{Type: "state", State: &stateCopy})
	s.mu.Unlock()
	m.notifyFinish(snapCopy, req)
}

func (m *SessionManager) notifyFinish(snap SessionSnapshot, req StartRequest) {
	m.mu.Lock()
	fn := m.onFinish
	m.mu.Unlock()
	if fn != nil {
		fn(snap, req)
	}
}

func (s *session) writeFramed(pw *io.PipeWriter, wire []byte, comp string) error {
	if pw == nil {
		return errors.New("stream is closed")
	}
	framed, err := proxy.EncodeGRPCFrame(wire, "grpc", comp)
	if err != nil {
		return err
	}
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	_, err = pw.Write(framed)
	return err
}

func (m *SessionManager) Send(req SendRequest) (StreamMessage, error) {
	sid := strings.TrimSpace(req.SessionID)
	m.mu.Lock()
	s := m.sessions[sid]
	m.mu.Unlock()
	if s == nil {
		return StreamMessage{}, errors.New("session not found")
	}
	s.mu.Lock()
	pw := s.reqPipeW
	initDone := s.initDone
	runCtx := s.runCtx
	gen := s.runGen
	comp := s.compression
	mode := strings.ToLower(strings.TrimSpace(req.PayloadMode))
	if mode == "" {
		mode = s.snap.PayloadMode
	}
	msgName := s.reqMsgName
	reqMD := s.reqMD
	reg := s.reg
	halfClosed := s.halfClosed
	s.mu.Unlock()

	if pw == nil || halfClosed {
		return StreamMessage{}, errors.New("client stream is not open for sending")
	}
	if initDone != nil {
		if runCtx != nil {
			select {
			case <-initDone:
			case <-runCtx.Done():
				return StreamMessage{}, errors.New("stream closed before initial send finished")
			}
		} else {
			<-initDone
		}
	}
	wire, err := encodeSinglePayload(reg, msgName, mode, req.Payload)
	if err != nil {
		return StreamMessage{}, err
	}
	if err := s.writeFramed(pw, wire, comp); err != nil {
		return StreamMessage{}, err
	}
	msg := buildStreamMessage("out", len(wire), len(wire), comp == "gzip", wire, reqMD, "")

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runGen != gen {
		return StreamMessage{}, errors.New("stream restarted")
	}
	return s.appendMessageLocked(msg), nil
}

// ClearMessages 清空指定会话的消息时间线并广播 cleared 事件。
func (m *SessionManager) ClearMessages(sessionID string) SessionSnapshot {
	sid := strings.TrimSpace(sessionID)
	m.mu.Lock()
	s := m.sessions[sid]
	m.mu.Unlock()
	if s == nil {
		return SessionSnapshot{SessionID: sid, Status: "idle", Messages: []StreamMessage{}}
	}
	s.mu.Lock()
	s.snap.Messages = []StreamMessage{}
	s.snap.Error = ""
	s.snap.Dropped = 0
	s.nextSeq = 0
	cp := s.snapshotLocked(true)
	s.broadcastLocked(StreamEvent{Type: "cleared", State: &cp})
	s.mu.Unlock()
	return cp
}

func (m *SessionManager) HalfClose(sessionID string) SessionSnapshot {
	sid := strings.TrimSpace(sessionID)
	m.mu.Lock()
	s := m.sessions[sid]
	m.mu.Unlock()
	if s == nil {
		return SessionSnapshot{SessionID: sid, Status: "idle", Messages: []StreamMessage{}}
	}
	s.mu.Lock()
	if s.reqPipeW != nil {
		_ = s.reqPipeW.Close()
		s.reqPipeW = nil
	}
	s.halfClosed = true
	if s.snap.Status == "streaming" || s.snap.Status == "connecting" {
		s.setStatusLocked("half_closed")
	}
	snap := s.snapshotLocked(false)
	s.mu.Unlock()
	return snap
}

func (m *SessionManager) Cancel(sessionID string) SessionSnapshot {
	sid := strings.TrimSpace(sessionID)
	m.mu.Lock()
	s := m.sessions[sid]
	m.mu.Unlock()
	if s == nil {
		return SessionSnapshot{SessionID: sid, Status: "idle", Messages: []StreamMessage{}}
	}
	s.mu.Lock()
	if s.reqPipeW != nil {
		_ = s.reqPipeW.Close()
		s.reqPipeW = nil
	}
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	if s.snap.Status == "connecting" || s.snap.Status == "streaming" || s.snap.Status == "half_closed" {
		s.snap.Status = "cancelled"
		s.snap.EndedAt = time.Now().UnixMilli()
		cp := s.snapshotLocked(false)
		s.broadcastLocked(StreamEvent{Type: "state", State: &cp})
	}
	snap := s.snapshotLocked(false)
	s.mu.Unlock()
	return snap
}

func (m *SessionManager) CloseSession(sessionID string) {
	sid := strings.TrimSpace(sessionID)
	m.Cancel(sid)
	m.mu.Lock()
	delete(m.sessions, sid)
	m.mu.Unlock()
}

func (m *SessionManager) CloseAll() {
	m.mu.Lock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	clients := make([]*http.Client, 0, len(m.clients))
	for k, c := range m.clients {
		clients = append(clients, c)
		delete(m.clients, k)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.CloseSession(id)
	}
	for _, c := range clients {
		c.CloseIdleConnections()
	}
}

func encodeSinglePayload(reg *proxy.ProtoRegistry, msgName, mode, raw string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "raw-hex", "hex":
		cleaned := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == ':' || r == '-' {
				return -1
			}
			return r
		}, raw)
		if cleaned == "" {
			return nil, nil
		}
		return hex.DecodeString(cleaned)
	case "raw-b64", "b64", "base64":
		cleaned := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return -1
			}
			return r
		}, raw)
		if cleaned == "" {
			return nil, nil
		}
		return base64.StdEncoding.DecodeString(cleaned)
	default: // json
		if reg == nil {
			return nil, errors.New("schema registry is unavailable")
		}
		return reg.MarshalJSONToWire(msgName, raw)
	}
}

func methodCallTypeFromDesc(md protoreflect.MethodDescriptor) string {
	switch {
	case md.IsStreamingClient() && md.IsStreamingServer():
		return "bidi_stream"
	case md.IsStreamingServer():
		return "server_stream"
	case md.IsStreamingClient():
		return "client_stream"
	default:
		return "unary"
	}
}

func contentTypeForProto(protoMode string) string {
	switch protoMode {
	case "grpc-web":
		return "application/grpc-web+proto"
	case "grpc-web-text":
		return "application/grpc-web-text+proto"
	default:
		return "application/grpc+proto"
	}
}

func frameFormatForProto(protoMode string) string {
	switch protoMode {
	case "grpc-web":
		return "grpc-web"
	case "grpc-web-text":
		return "grpc-web-text"
	default:
		return "grpc"
	}
}

func headerToPairs(h http.Header) [][2]string {
	var out [][2]string
	for k, vals := range h {
		for _, v := range vals {
			out = append(out, [2]string{k, v})
		}
	}
	return out
}

func parseTrailerLines(payload []byte) [][2]string {
	var out [][2]string
	for _, ln := range strings.Split(string(payload), "\n") {
		ln = strings.TrimRight(ln, "\r")
		if strings.TrimSpace(ln) == "" {
			continue
		}
		if k, v, ok := strings.Cut(ln, ":"); ok {
			out = append(out, [2]string{strings.TrimSpace(k), strings.TrimSpace(v)})
		}
	}
	return out
}

func mergePairs(a, b [][2]string) [][2]string {
	if len(a) == 0 {
		return b
	}
	if len(b) == 0 {
		return a
	}
	out := make([][2]string, 0, len(a)+len(b))
	seen := make(map[string]bool, len(a)+len(b))
	for _, kv := range append(append([][2]string{}, a...), b...) {
		key := strings.ToLower(kv[0]) + "=" + kv[1]
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, kv)
	}
	return out
}
