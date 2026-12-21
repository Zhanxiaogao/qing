package rest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"qing/core/internal/i18n"
)

const (
	MaxCollectionDepth = 4
	MaxHistoryEntries  = 500
	MaxHistoryBodySize = 256 * 1024
)

type collectionDepthError struct{}

func (collectionDepthError) Error() string {
	return i18n.TActive(i18n.KeyCoreRestCollDepthErr)
}

var ErrCollectionDepth error = collectionDepthError{}

// Store 管理 REST 模块的本地持久化状态（集合 / 环境 / Cookie / 历史 / 工作区）。
type Store struct {
	dir string
	mu  sync.RWMutex

	collections []*CollectionNode
	envs        EnvStoreData
	cookies     []CookieEntry
	history     []HistoryEntry
	workspace   WorkspaceState
	loaded      bool
}

// NewStore 创建基于 dir/rest 的原子持久化存储。
func NewStore(configDir string) *Store {
	s := &Store{
		dir: filepath.Join(configDir, "rest"),
	}
	s.ensureLoadedLocked()
	return s
}

func (s *Store) ensureLoadedLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	_ = os.MkdirAll(s.dir, 0o755)
	_ = readJSONFile(filepath.Join(s.dir, "collections.json"), &s.collections)
	_ = readJSONFile(filepath.Join(s.dir, "environments.json"), &s.envs)
	_ = readJSONFile(filepath.Join(s.dir, "cookies.json"), &s.cookies)
	_ = readJSONFile(filepath.Join(s.dir, "history.json"), &s.history)
	s.workspace.Defaults = DefaultRequestSettings()
	_ = readJSONFile(filepath.Join(s.dir, "workspace.json"), &s.workspace)

	s.normalizeEnvsLocked()
	s.normalizeWorkspaceLocked()
}

func (s *Store) normalizeEnvsLocked() {
	hasGlobal := false
	for i := range s.envs.Environments {
		if s.envs.Environments[i].ID == GlobalEnvID {
			hasGlobal = true
			break
		}
	}
	if !hasGlobal {
		s.envs.Environments = append([]Environment{{
			ID:        GlobalEnvID,
			Name:      "全局变量", // i18n-ignore: default global env name
			Tag:       "unset",
			Variables: []EnvVar{},
		}}, s.envs.Environments...)
	}
	if s.envs.ActivatedID != "" {
		found := false
		for _, e := range s.envs.Environments {
			if e.ID == s.envs.ActivatedID && e.ID != GlobalEnvID {
				found = true
				break
			}
		}
		if !found {
			s.envs.ActivatedID = ""
		}
	}
}

func (s *Store) normalizeWorkspaceLocked() {
	if s.workspace.Defaults.Protocol == "" {
		s.workspace.Defaults = DefaultRequestSettings()
	}
	if s.workspace.Defaults.MaxRedirect < 0 {
		s.workspace.Defaults.MaxRedirect = 0
	}
	if s.workspace.Defaults.Proxy.Type == "" {
		s.workspace.Defaults.Proxy.Type = "system"
	}
	if s.workspace.Defaults.TimeoutMs <= 0 {
		s.workspace.Defaults.TimeoutMs = 60000
	}
	if s.workspace.Defaults.URLAutocomplete == nil {
		v := true
		s.workspace.Defaults.URLAutocomplete = &v
	}
	if s.workspace.Tabs == nil {
		s.workspace.Tabs = []RestTabState{}
	}
}

// ---------- Collections ----------

func (s *Store) Collections() []*CollectionNode {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*CollectionNode, len(s.collections))
	copy(out, s.collections)
	return out
}

func (s *Store) SaveCollections(nodes []*CollectionNode) error {
	for _, n := range nodes {
		if err := validateCollectionDepth(n, 1); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.collections = nodes
	return writeJSONAtomic(filepath.Join(s.dir, "collections.json"), s.collections)
}

func (s *Store) UpsertCollection(node *CollectionNode) error {
	if node == nil || strings.TrimSpace(node.ID) == "" {
		return errors.New(i18n.TActive(i18n.KeyCoreRestCollMissingId))
	}
	if err := validateCollectionDepth(node, 1); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	replaced := false
	for i, c := range s.collections {
		if c.ID == node.ID {
			s.collections[i] = node
			replaced = true
			break
		}
	}
	if !replaced {
		s.collections = append(s.collections, node)
	}
	return writeJSONAtomic(filepath.Join(s.dir, "collections.json"), s.collections)
}

func (s *Store) DeleteCollection(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]*CollectionNode, 0, len(s.collections))
	for _, c := range s.collections {
		if c.ID != id {
			next = append(next, c)
		}
	}
	s.collections = next
	return writeJSONAtomic(filepath.Join(s.dir, "collections.json"), s.collections)
}

func validateCollectionDepth(n *CollectionNode, depth int) error {
	if n == nil {
		return nil
	}
	if depth > MaxCollectionDepth {
		return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestCollDepthCur, "err", ErrCollectionDepth.Error(), "depth", depth), ErrCollectionDepth)
	}
	for _, ch := range n.Items {
		if err := validateCollectionDepth(ch, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// ---------- Environments ----------

func (s *Store) Environments() EnvStoreData {
	s.mu.RLock()
	defer s.mu.RUnlock()
	// 锁内深拷贝环境与变量切片，避免并发 SetVar 原地修改底层数组导致数据竞争。
	out := EnvStoreData{
		ActivatedID: s.envs.ActivatedID,
	}
	if len(s.envs.Environments) > 0 {
		out.Environments = make([]Environment, len(s.envs.Environments))
		for i, env := range s.envs.Environments {
			cp := env
			if len(env.Variables) > 0 {
				cp.Variables = append([]EnvVar(nil), env.Variables...)
			}
			out.Environments[i] = cp
		}
	}
	return out
}

func (s *Store) SaveEnvironments(data EnvStoreData) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.envs = data
	s.normalizeEnvsLocked()
	return writeJSONAtomic(filepath.Join(s.dir, "environments.json"), s.envs)
}

func (s *Store) ActivateEnvironment(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || id == GlobalEnvID {
		s.envs.ActivatedID = ""
	} else {
		found := false
		for _, e := range s.envs.Environments {
			if e.ID == id {
				found = true
				break
			}
		}
		if !found {
			return errors.New(i18n.TActive(i18n.KeyCoreRestEnvNotFound, "id", id))
		}
		s.envs.ActivatedID = id
	}
	return writeJSONAtomic(filepath.Join(s.dir, "environments.json"), s.envs)
}

// SetVar 写入或覆盖单个环境变量（targetEnv 为 "global" 时写全局，否则写当前激活环境，无激活则写全局）。
func (s *Store) SetVar(name, value, targetEnv string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	targetID := GlobalEnvID
	if targetEnv != "global" && s.envs.ActivatedID != "" {
		targetID = s.envs.ActivatedID
	}
	for i := range s.envs.Environments {
		if s.envs.Environments[i].ID == targetID {
			vars := s.envs.Environments[i].Variables
			updated := false
			for j := range vars {
				if vars[j].Name == name {
					vars[j].Value = value
					vars[j].Enabled = true
					updated = true
					break
				}
			}
			if !updated {
				vars = append(vars, EnvVar{Name: name, Value: value, Enabled: true})
			}
			s.envs.Environments[i].Variables = vars
			break
		}
	}
	return writeJSONAtomic(filepath.Join(s.dir, "environments.json"), s.envs)
}

// ---------- Cookies ----------

func (s *Store) Cookies() []CookieEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]CookieEntry, len(s.cookies))
	copy(out, s.cookies)
	return out
}

func (s *Store) SaveCookies(list []CookieEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if list == nil {
		list = []CookieEntry{}
	}
	s.cookies = list
	return writeJSONAtomic(filepath.Join(s.dir, "cookies.json"), s.cookies)
}

func (s *Store) StoreSetCookies(rawURL string, setCookies []string) {
	if len(setCookies) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := MergeCookiesFromSetCookie(s.cookies, rawURL, setCookies, time.Now())
	s.cookies = next
	_ = writeJSONAtomic(filepath.Join(s.dir, "cookies.json"), s.cookies)
}

// ---------- History ----------

func (s *Store) History() []HistoryEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]HistoryEntry, len(s.history))
	copy(out, s.history)
	return out
}

func (s *Store) AddHistory(item APIItem, res *SendResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var slim *SendResult
	if res != nil {
		cp := *res
		if len(cp.Body) > MaxHistoryBodySize {
			cp.Body = cp.Body[:MaxHistoryBodySize]
		}
		if len(cp.BodyBase64) > MaxHistoryBodySize {
			cp.BodyBase64 = ""
		}
		slim = &cp
	}
	entry := HistoryEntry{
		ID:        newUUIDv4(),
		Timestamp: time.Now().UnixMilli(),
		Name:      item.Name,
		Method:    item.Method,
		URL:       buildDisplayURL(item.URL),
		Request:   item,
		Result:    slim,
	}
	if res != nil {
		entry.StatusCode = res.StatusCode
		entry.Protocol = res.Protocol
		entry.DurationMs = res.Metrics.TotalMs
		entry.RespSize = res.Size
		entry.Error = res.Error
	}
	s.history = append([]HistoryEntry{entry}, s.history...)
	s.pruneHistoryLocked()
	_ = writeJSONAtomic(filepath.Join(s.dir, "history.json"), s.history)
}

// AddWSHistory 记录一条 WebSocket 连接握手历史。
func (s *Store) AddWSHistory(cfg WSConfig, hs *WSHandshakeResult, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := cfg
	cp.Type = "ws"
	if len(cfg.Headers) > 0 {
		cp.Headers = append([]KVItem(nil), cfg.Headers...)
	}
	if len(cfg.URL.Query) > 0 {
		cp.URL.Query = append([]KVItem(nil), cfg.URL.Query...)
	}
	if len(cfg.Subprotocols) > 0 {
		cp.Subprotocols = append([]string(nil), cfg.Subprotocols...)
	}
	if len(cfg.Presets) > 0 {
		cp.Presets = append([]WSPreset(nil), cfg.Presets...)
	}
	entry := HistoryEntry{
		ID:        newUUIDv4(),
		Kind:      "ws",
		Timestamp: time.Now().UnixMilli(),
		Name:      cfg.Name,
		Method:    "WS",
		URL:       buildDisplayURL(cfg.URL),
		Error:     errMsg,
		WSConfig:  &cp,
	}
	if hs != nil {
		entry.StatusCode = hs.StatusCode
		entry.Protocol = hs.Protocol
		entry.DurationMs = hs.Metrics.TotalMs
		if entry.Error == "" {
			entry.Error = hs.Error
		}
	}
	s.history = append([]HistoryEntry{entry}, s.history...)
	s.pruneHistoryLocked()
	_ = writeJSONAtomic(filepath.Join(s.dir, "history.json"), s.history)
}

func (s *Store) DeleteHistory(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		s.history = []HistoryEntry{}
	} else {
		next := make([]HistoryEntry, 0, len(s.history))
		for _, h := range s.history {
			if h.ID != id {
				next = append(next, h)
			}
		}
		s.history = next
	}
	return writeJSONAtomic(filepath.Join(s.dir, "history.json"), s.history)
}

func (s *Store) SetHistoryRetention(days int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if days < 0 {
		days = 0
	}
	s.workspace.HistoryDays = days
	s.pruneHistoryLocked()
	_ = writeJSONAtomic(filepath.Join(s.dir, "history.json"), s.history)
	return writeJSONAtomic(filepath.Join(s.dir, "workspace.json"), s.workspace)
}

func (s *Store) pruneHistoryLocked() {
	if s.workspace.HistoryDays > 0 {
		cutoff := time.Now().Add(-time.Duration(s.workspace.HistoryDays) * 24 * time.Hour).UnixMilli()
		kept := s.history[:0]
		for _, h := range s.history {
			if h.Timestamp >= cutoff {
				kept = append(kept, h)
			}
		}
		s.history = kept
	}
	if len(s.history) > MaxHistoryEntries {
		s.history = s.history[:MaxHistoryEntries]
	}
}

// ---------- Workspace & Defaults ----------

func (s *Store) Workspace() WorkspaceState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.workspace
}

func (s *Store) SaveWorkspace(ws WorkspaceState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspace = ws
	s.normalizeWorkspaceLocked()
	return writeJSONAtomic(filepath.Join(s.dir, "workspace.json"), s.workspace)
}

func buildDisplayURL(u URLSpec) string {
	base := strings.TrimSpace(u.Base)
	var qs []string
	for _, q := range u.Query {
		if q.Disabled || strings.TrimSpace(q.Key) == "" {
			continue
		}
		if q.Value == "" {
			qs = append(qs, q.Key)
		} else {
			qs = append(qs, q.Key+"="+q.Value)
		}
	}
	if len(qs) > 0 {
		sep := "?"
		if strings.Contains(base, "?") {
			sep = "&"
		}
		base += sep + strings.Join(qs, "&")
	}
	if u.Fragment != "" {
		base += "#" + u.Fragment
	}
	return base
}

func readJSONFile(path string, dst interface{}) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func writeJSONAtomic(path string, v interface{}) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	_ = tmp.Sync()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
