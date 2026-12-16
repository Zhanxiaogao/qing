package proxy

// Phase 4 F2：原始 TCP 实时消息流（移除 64KB 截断上限，按方向按块实时记录并支持增量拉取与协议嗅探）。

import (
	"encoding/base64"
	"encoding/hex"
	"sync"
	"time"
)

const (
	maxTCPChunks          = 2000
	tcpChunkPreviewBytes  = 4096
	tcpChunkHexBytes      = 512
	rawTCPMemPreviewLimit = 512 * 1024 // 内存摘要预览上限（由 64KB 提升至 512KB；启用 bodyspool 时完整落盘无上限）
)

// TCPChunk 表示原始 TCP 流上的一条收发消息块。
type TCPChunk struct {
	Seq     int    `json:"seq"`
	Dir     string `json:"dir"` // "up" (client->server) | "down" (server->client)
	Size    int    `json:"size"`
	TimeMs  int64  `json:"timeMs"`
	Text    string `json:"text,omitempty"`
	Hex     string `json:"hex,omitempty"`
	B64     string `json:"b64,omitempty"`
	Trunc   bool   `json:"trunc,omitempty"`
	Summary string `json:"summary,omitempty"`
}

type tcpSession struct {
	mu         sync.Mutex
	chunks     []TCPChunk
	seq        int
	dropped    int
	open       bool
	upBytes    int64
	downBytes  int64
	upFirst    []byte
	downFirst  []byte
	port       int
	appProto   string
	appSummary string
}

func newTCPSession(port int) *tcpSession {
	return &tcpSession{
		open: true,
		port: port,
	}
}

// Append 记录一段上行或下行数据块，并在首包到达时自动嗅探应用层协议。
// 返回 detected=true 表示刚刚新识别出应用层协议（调用方可刷新 Flow.Protocol）。
func (t *tcpSession) Append(dir string, data []byte) (protoName, summary string, detected bool) {
	if t == nil || len(data) == 0 {
		return "", "", false
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if dir == "up" {
		t.upBytes += int64(len(data))
		if len(t.upFirst) < 4096 {
			rem := 4096 - len(t.upFirst)
			if rem > len(data) {
				rem = len(data)
			}
			t.upFirst = append(t.upFirst, data[:rem]...)
		}
	} else {
		t.downBytes += int64(len(data))
		if len(t.downFirst) < 4096 {
			rem := 4096 - len(t.downFirst)
			if rem > len(data) {
				rem = len(data)
			}
			t.downFirst = append(t.downFirst, data[:rem]...)
		}
	}

	if t.appProto == "" {
		if p, s := SniffRawProtocol(t.port, t.upFirst, t.downFirst); p != "" {
			t.appProto = p
			t.appSummary = s
			protoName = p
			summary = s
			detected = true
		}
	}

	preview := data
	trunc := false
	if len(preview) > tcpChunkPreviewBytes {
		preview = preview[:tcpChunkPreviewBytes]
		trunc = true
	}
	hexSlice := preview
	if len(hexSlice) > tcpChunkHexBytes {
		hexSlice = hexSlice[:tcpChunkHexBytes]
	}

	chunkSummary := summarizeChunkByProto(t.appProto, dir, preview)
	ch := TCPChunk{
		Seq:     t.seq,
		Dir:     dir,
		Size:    len(data),
		TimeMs:  time.Now().UnixMilli(),
		Text:    escapeBinary(preview),
		Hex:     hex.EncodeToString(hexSlice),
		B64:     base64.StdEncoding.EncodeToString(preview),
		Trunc:   trunc,
		Summary: chunkSummary,
	}
	t.seq++
	if len(t.chunks) >= maxTCPChunks {
		copy(t.chunks, t.chunks[1:])
		t.chunks[len(t.chunks)-1] = ch
		t.dropped++
	} else {
		t.chunks = append(t.chunks, ch)
	}
	return protoName, summary, detected
}

func (t *tcpSession) Close() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.open = false
	t.mu.Unlock()
}

func (t *tcpSession) Total() int {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.seq
}

func (t *tcpSession) FirstPackets() (up, down []byte, proto string) {
	if t == nil {
		return nil, nil, ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]byte(nil), t.upFirst...), append([]byte(nil), t.downFirst...), t.appProto
}

func (t *tcpSession) snapshot(after int) (chunks []TCPChunk, open bool, total, dropped int, appProto, appSummary string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	total = t.seq
	dropped = t.dropped
	open = t.open
	appProto = t.appProto
	appSummary = t.appSummary
	if len(t.chunks) == 0 {
		return nil, open, total, dropped, appProto, appSummary
	}
	out := make([]TCPChunk, 0, len(t.chunks))
	for _, ch := range t.chunks {
		if ch.Seq >= after {
			out = append(out, ch)
		}
	}
	return out, open, total, dropped, appProto, appSummary
}

// SnapshotTCP 增量导出原始 TCP 会话的消息块（供 uisrv `/api/flow/{id}/tcp?after=N` 调用）。
func (f *Flow) SnapshotTCP(after int) (chunks []TCPChunk, open bool, total, dropped int, appProto, appSummary string) {
	if f == nil || f.TCP == nil {
		return nil, false, 0, 0, "", ""
	}
	return f.TCP.snapshot(after)
}
