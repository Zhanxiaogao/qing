package grpcclient

// gRPC 调用历史与命名收藏预设的原子持久化存储。

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"qing/core/internal/atomicfile"
)

const (
	maxHistoryEntries      = 200
	MaxHistoryPayloadBytes = 256 * 1024
)

// HistorySummary 是历史侧栏列表使用的轻量摘要（不含完整 Payload / Transport）。
type HistorySummary struct {
	ID               string `json:"id"`
	Timestamp        int64  `json:"timestamp"`
	Target           string `json:"target"`
	FullPath         string `json:"fullPath"`
	CallType         string `json:"callType"`
	Protocol         string `json:"protocol"`
	PayloadMode      string `json:"payloadMode"`
	PayloadSize      int    `json:"payloadSize,omitempty"`
	PayloadTruncated bool   `json:"payloadTruncated,omitempty"`
	Status           string `json:"status"`
	GRPCStatus       string `json:"grpcStatus,omitempty"`
	GRPCStatusName   string `json:"grpcStatusName,omitempty"`
	ElapsedMs        int64  `json:"elapsedMs"`
	MsgCount         int    `json:"msgCount"`
	Error            string `json:"error,omitempty"`
}

// HistoryItem 记录一次已执行的 gRPC 调用摘要与可重放请求参数。
type HistoryItem struct {
	ID               string           `json:"id"`
	Timestamp        int64            `json:"timestamp"`
	Target           string           `json:"target"`
	FullPath         string           `json:"fullPath"`
	CallType         string           `json:"callType"`
	Protocol         string           `json:"protocol"`
	PayloadMode      string           `json:"payloadMode"`
	Payload          string           `json:"payload"`
	PayloadSize      int              `json:"payloadSize,omitempty"`
	PayloadTruncated bool             `json:"payloadTruncated,omitempty"`
	ReqMessage       string           `json:"reqMessage,omitempty"`
	RespMessage      string           `json:"respMessage,omitempty"`
	Transport        TransportOptions `json:"transport"`
	Status           string           `json:"status"`
	GRPCStatus       string           `json:"grpcStatus,omitempty"`
	GRPCStatusName   string           `json:"grpcStatusName,omitempty"`
	ElapsedMs        int64            `json:"elapsedMs"`
	MsgCount         int              `json:"msgCount"`
	Error            string           `json:"error,omitempty"`
}

// PresetItem 保存一条用户命名的 gRPC 收藏预设。
type PresetItem struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Folder      string           `json:"folder,omitempty"`
	UpdatedAt   int64            `json:"updatedAt"`
	Target      string           `json:"target"`
	FullPath    string           `json:"fullPath"`
	CallType    string           `json:"callType"`
	Protocol    string           `json:"protocol"`
	PayloadMode string           `json:"payloadMode"`
	Payload     string           `json:"payload"`
	ReqMessage  string           `json:"reqMessage,omitempty"`
	RespMessage string           `json:"respMessage,omitempty"`
	Transport   TransportOptions `json:"transport"`
}

// Store 线程安全地管理 grpc_history.json 与 grpc_presets.json。
// 内存锁 mu 与落盘锁分离，避免慢速序列化/写盘阻塞并发列表读取；
// 通过单调递增序列号避免旧快照覆盖新快照。
type Store struct {
	mu          sync.Mutex
	historyPath string
	presetsPath string
	history     []HistoryItem
	presets     []PresetItem
	histSeq     uint64
	presetSeq   uint64

	histSaveMu     sync.Mutex
	histWrittenSeq uint64
	presetSaveMu   sync.Mutex
	presetWritten  uint64
}

func truncatePayloadUTF8(s string, maxBytes int) (string, int, bool) {
	origLen := len(s)
	if maxBytes <= 0 || origLen <= maxBytes {
		return s, origLen, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	if cut == 0 {
		cut = maxBytes
	}
	return s[:cut], origLen, true
}

func normalizeHistoryItem(item *HistoryItem) {
	if item.PayloadSize == 0 && len(item.Payload) > 0 {
		item.PayloadSize = len(item.Payload)
	}
	if len(item.Payload) > MaxHistoryPayloadBytes {
		trunc, orig, did := truncatePayloadUTF8(item.Payload, MaxHistoryPayloadBytes)
		item.Payload = trunc
		if orig > item.PayloadSize {
			item.PayloadSize = orig
		}
		item.PayloadTruncated = item.PayloadTruncated || did
	}
}

func toHistorySummary(it HistoryItem) HistorySummary {
	pSize := it.PayloadSize
	if pSize == 0 {
		pSize = len(it.Payload)
	}
	return HistorySummary{
		ID:               it.ID,
		Timestamp:        it.Timestamp,
		Target:           it.Target,
		FullPath:         it.FullPath,
		CallType:         it.CallType,
		Protocol:         it.Protocol,
		PayloadMode:      it.PayloadMode,
		PayloadSize:      pSize,
		PayloadTruncated: it.PayloadTruncated,
		Status:           it.Status,
		GRPCStatus:       it.GRPCStatus,
		GRPCStatusName:   it.GRPCStatusName,
		ElapsedMs:        it.ElapsedMs,
		MsgCount:         it.MsgCount,
		Error:            it.Error,
	}
}

func NewStore(configDir string) *Store {
	dir := strings.TrimSpace(configDir)
	if dir == "" {
		dir = "."
	}
	s := &Store{
		historyPath: filepath.Join(dir, "grpc_history.json"),
		presetsPath: filepath.Join(dir, "grpc_presets.json"),
		history:     []HistoryItem{},
		presets:     []PresetItem{},
	}
	s.loadLocked()
	return s
}

func (s *Store) loadLocked() {
	if b, err := os.ReadFile(s.historyPath); err == nil {
		var h []HistoryItem
		if json.Unmarshal(b, &h) == nil && h != nil {
			if len(h) > maxHistoryEntries {
				h = h[:maxHistoryEntries]
			}
			for i := range h {
				normalizeHistoryItem(&h[i])
			}
			s.history = h
		}
	}
	if b, err := os.ReadFile(s.presetsPath); err == nil {
		var p []PresetItem
		if json.Unmarshal(b, &p) == nil && p != nil {
			s.presets = p
		}
	}
}

func (s *Store) flushHistory(snap []HistoryItem, seq uint64) error {
	s.histSaveMu.Lock()
	defer s.histSaveMu.Unlock()
	if seq <= s.histWrittenSeq {
		return nil
	}
	// 使用紧凑 JSON 减少序列化耗时与文件体积（历史数据可达数十 MB）
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	if err := atomicfile.WriteFile(s.historyPath, b, 0o600); err != nil {
		return err
	}
	s.histWrittenSeq = seq
	return nil
}

func (s *Store) flushPresets(snap []PresetItem, seq uint64) error {
	s.presetSaveMu.Lock()
	defer s.presetSaveMu.Unlock()
	if seq <= s.presetWritten {
		return nil
	}
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	if err := atomicfile.WriteFile(s.presetsPath, b, 0o600); err != nil {
		return err
	}
	s.presetWritten = seq
	return nil
}

func newID(prefix string) string {
	var buf [6]byte
	_, _ = rand.Read(buf[:])
	return prefix + "-" + hex.EncodeToString(buf[:])
}

func (s *Store) ListHistory() []HistoryItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]HistoryItem{}, s.history...)
}

func (s *Store) ListHistorySummaries() []HistorySummary {
	s.mu.Lock()
	out := make([]HistorySummary, len(s.history))
	for i, it := range s.history {
		out[i] = toHistorySummary(it)
	}
	s.mu.Unlock()
	return out
}

func (s *Store) GetHistory(id string) (HistoryItem, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return HistoryItem{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, it := range s.history {
		if it.ID == id {
			return it, true
		}
	}
	return HistoryItem{}, false
}

func (s *Store) AddHistory(item HistoryItem) error {
	if item.ID == "" {
		item.ID = newID("gh")
	}
	if item.Timestamp == 0 {
		item.Timestamp = time.Now().UnixMilli()
	}
	normalizeHistoryItem(&item)

	s.mu.Lock()
	s.history = append([]HistoryItem{item}, s.history...)
	if len(s.history) > maxHistoryEntries {
		s.history = s.history[:maxHistoryEntries]
	}
	s.histSeq++
	seq := s.histSeq
	snap := append([]HistoryItem{}, s.history...)
	s.mu.Unlock()

	return s.flushHistory(snap, seq)
}

func (s *Store) DeleteHistory(id string) error {
	s.mu.Lock()
	if id == "" || id == "*" {
		s.history = []HistoryItem{}
	} else {
		out := make([]HistoryItem, 0, len(s.history))
		for _, it := range s.history {
			if it.ID != id {
				out = append(out, it)
			}
		}
		s.history = out
	}
	s.histSeq++
	seq := s.histSeq
	snap := append([]HistoryItem{}, s.history...)
	s.mu.Unlock()

	return s.flushHistory(snap, seq)
}

func (s *Store) ListPresets() []PresetItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]PresetItem{}, s.presets...)
}

func (s *Store) SavePreset(item PresetItem) (PresetItem, error) {
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" {
		item.Name = item.FullPath
	}
	if item.Name == "" {
		item.Name = "gRPC Request"
	}
	item.UpdatedAt = time.Now().UnixMilli()

	s.mu.Lock()
	if item.ID == "" {
		item.ID = newID("gp")
		s.presets = append([]PresetItem{item}, s.presets...)
	} else {
		replaced := false
		for i := range s.presets {
			if s.presets[i].ID == item.ID {
				s.presets[i] = item
				replaced = true
				break
			}
		}
		if !replaced {
			s.presets = append([]PresetItem{item}, s.presets...)
		}
	}
	s.presetSeq++
	seq := s.presetSeq
	snap := append([]PresetItem{}, s.presets...)
	s.mu.Unlock()

	return item, s.flushPresets(snap, seq)
}

func (s *Store) DeletePreset(id string) error {
	s.mu.Lock()
	out := make([]PresetItem, 0, len(s.presets))
	for _, it := range s.presets {
		if it.ID != id {
			out = append(out, it)
		}
	}
	s.presets = out
	s.presetSeq++
	seq := s.presetSeq
	snap := append([]PresetItem{}, s.presets...)
	s.mu.Unlock()

	return s.flushPresets(snap, seq)
}
