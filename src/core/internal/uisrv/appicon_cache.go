package uisrv

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"qing/core/internal/atomicfile"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// appIconCacheMaxFiles / appIconCacheMaxBytes 控制 %APPDATA%\qing\app-icons\ 静默自维护上限。
	// 手机端已安装应用常超过 800 个，提升到 2000 个 / 64MB 可避免正常应用图标被 LRU 互相挤掉。
	appIconCacheMaxFiles = 2000
	appIconCacheMaxBytes = 64 << 20
	// appIconTouchInterval 控制 LRU 命中刷 mtime 的最小间隔，避免每次 GET 都触发磁盘元数据写入。
	appIconTouchInterval = time.Hour
	// appIconPruneEvery 每累计写入多少个图标触发一次容量裁剪检查。
	appIconPruneEvery = 16
)

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

type persistedMobileMeta struct {
	Version int               `json:"version"`
	Apps    map[string]string `json:"apps"`
}

// appIconCache 负责 %APPDATA%\qing\app-icons\ 下的图标与手机应用元数据持久化。
//
// 布局：
//   - desktop/<sha256(lower(name))[:32]>.png  本机进程图标
//   - mobile/<sha256(pkg)[:32]>.png           手机应用图标（CMFA 推送）
//   - mobile/meta.json                        手机应用「包名 → 显示名」映射
//
// 所有文件名全部由 SHA-256 哈希派生，完全杜绝目录穿越与 Windows 保留文件名问题。
type appIconCache struct {
	dir      string
	maxFiles int
	maxBytes int64

	mu               sync.Mutex
	writesSincePrune int
	desktopSaved     map[string][32]byte // key(lower name) -> 上次落盘的 PNG sha256
	mobileSaved      map[string][32]byte // pkg -> 上次落盘的 PNG sha256
}

func newAppIconCache(dir string) *appIconCache {
	return &appIconCache{
		dir:          strings.TrimSpace(dir),
		maxFiles:     appIconCacheMaxFiles,
		maxBytes:     appIconCacheMaxBytes,
		desktopSaved: make(map[string][32]byte),
		mobileSaved:  make(map[string][32]byte),
	}
}

func isValidPNG(data []byte) bool {
	return len(data) >= len(pngMagic) && len(data) <= maxAppIconBytes && bytes.HasPrefix(data, pngMagic)
}

func appIconHashFile(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:16]) + ".png"
}

func (c *appIconCache) desktopPath(name string) (key, path string) {
	if c == nil || c.dir == "" {
		return "", ""
	}
	key = strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return "", ""
	}
	return key, filepath.Join(c.dir, "desktop", appIconHashFile(key))
}

func (c *appIconCache) mobilePath(pkg string) (key, path string) {
	if c == nil || c.dir == "" {
		return "", ""
	}
	key = strings.TrimSpace(pkg)
	if !validAppPackage(key) {
		return "", ""
	}
	return key, filepath.Join(c.dir, "mobile", appIconHashFile(key))
}

func (c *appIconCache) mobileMetaPath() string {
	if c == nil || c.dir == "" {
		return ""
	}
	return filepath.Join(c.dir, "mobile", "meta.json")
}

// GetDesktop 读取本机进程的持久化图标；未命中或文件损坏返回 nil。
func (c *appIconCache) GetDesktop(name string) []byte {
	_, p := c.desktopPath(name)
	return c.readIconFile(p)
}

// HasDesktop 快速检测磁盘是否已有该本机进程的有效图标文件（仅 stat，不读盘）。
func (c *appIconCache) HasDesktop(name string) bool {
	_, p := c.desktopPath(name)
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Size() >= int64(len(pngMagic)) && st.Size() <= maxAppIconBytes
}

// PutDesktop 将本机进程图标原子写入磁盘；内容未变化时跳过重复写盘。
func (c *appIconCache) PutDesktop(name string, data []byte) {
	if !isValidPNG(data) {
		return
	}
	key, p := c.desktopPath(name)
	if p == "" {
		return
	}
	sum := sha256.Sum256(data)
	c.mu.Lock()
	if prev, ok := c.desktopSaved[key]; ok && prev == sum {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()

	if err := atomicfile.WriteFile(p, data, 0o644); err != nil {
		return
	}
	c.mu.Lock()
	c.desktopSaved[key] = sum
	c.writesSincePrune++
	needPrune := c.writesSincePrune >= appIconPruneEvery
	if needPrune {
		c.writesSincePrune = 0
	}
	c.mu.Unlock()
	if needPrune {
		c.prune()
	}
}

// GetMobile 读取手机应用的持久化图标；未命中或文件损坏返回 nil。
func (c *appIconCache) GetMobile(pkg string) []byte {
	_, p := c.mobilePath(pkg)
	return c.readIconFile(p)
}

// HasMobile 快速检测磁盘是否已有该手机应用的有效图标文件（仅 stat，不读盘）。
func (c *appIconCache) HasMobile(pkg string) bool {
	_, p := c.mobilePath(pkg)
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir() && st.Size() >= int64(len(pngMagic)) && st.Size() <= maxAppIconBytes
}

// PutMobile 将手机应用图标原子写入磁盘；内容未变化时跳过重复写盘。
func (c *appIconCache) PutMobile(pkg string, data []byte) {
	if !isValidPNG(data) {
		return
	}
	key, p := c.mobilePath(pkg)
	if p == "" {
		return
	}
	sum := sha256.Sum256(data)
	c.mu.Lock()
	if prev, ok := c.mobileSaved[key]; ok && prev == sum {
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()

	if err := atomicfile.WriteFile(p, data, 0o644); err != nil {
		return
	}
	c.mu.Lock()
	c.mobileSaved[key] = sum
	c.writesSincePrune++
	needPrune := c.writesSincePrune >= appIconPruneEvery
	if needPrune {
		c.writesSincePrune = 0
	}
	c.mu.Unlock()
	if needPrune {
		c.prune()
	}
}

func (c *appIconCache) readIconFile(p string) []byte {
	if p == "" {
		return nil
	}
	st, err := os.Stat(p)
	if err != nil || st.IsDir() || st.Size() <= 0 || st.Size() > maxAppIconBytes {
		return nil
	}
	data, err := os.ReadFile(p)
	if err != nil || !isValidPNG(data) {
		return nil
	}
	// 距离上次使用超过 1 小时才刷新 mtime，为 LRU 淘汰提供信号同时避免高频写元数据
	if time.Since(st.ModTime()) > appIconTouchInterval {
		now := time.Now()
		_ = os.Chtimes(p, now, now)
	}
	return data
}

// LoadMobileMeta 读取磁盘上持久化的「包名 → 应用名」表。
func (c *appIconCache) LoadMobileMeta() map[string]string {
	p := c.mobileMetaPath()
	if p == "" {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil || len(raw) == 0 {
		return nil
	}
	var doc persistedMobileMeta
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Apps) == 0 {
		return nil
	}
	out := make(map[string]string, len(doc.Apps))
	for pkg, label := range doc.Apps {
		pkg = strings.TrimSpace(pkg)
		if !validAppPackage(pkg) {
			continue
		}
		label = strings.TrimSpace(label)
		if len(label) > maxAppLabelBytes {
			label = label[:maxAppLabelBytes]
		}
		out[pkg] = label
	}
	return out
}

// SaveMobileMeta 将全量「包名 → 应用名」表原子落盘。
func (c *appIconCache) SaveMobileMeta(apps map[string]string) {
	p := c.mobileMetaPath()
	if p == "" {
		return
	}
	clean := make(map[string]string, len(apps))
	for pkg, label := range apps {
		pkg = strings.TrimSpace(pkg)
		if !validAppPackage(pkg) {
			continue
		}
		clean[pkg] = strings.TrimSpace(label)
	}
	raw, err := json.Marshal(persistedMobileMeta{
		Version: 1,
		Apps:    clean,
	})
	if err != nil {
		return
	}
	_ = atomicfile.WriteFile(p, raw, 0o644)
}

type cachedIconEntry struct {
	path string
	size int64
	mod  time.Time
}

// prune 按最久未用（mtime 升序）裁剪 desktop/ 与 mobile/ 下的 PNG 缓存至上限内。
func (c *appIconCache) prune() {
	if c == nil || c.dir == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pruneLocked()
}

func (c *appIconCache) pruneLocked() {
	maxFiles := c.maxFiles
	maxBytes := c.maxBytes
	if maxFiles <= 0 && maxBytes <= 0 {
		return
	}
	var entries []cachedIconEntry
	var totalBytes int64
	for _, sub := range []string{"desktop", "mobile"} {
		dir := filepath.Join(c.dir, sub)
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(d.Name()), ".png") {
				return nil
			}
			info, ierr := d.Info()
			if ierr != nil {
				return nil
			}
			entries = append(entries, cachedIconEntry{
				path: path,
				size: info.Size(),
				mod:  info.ModTime(),
			})
			totalBytes += info.Size()
			return nil
		})
	}
	if (maxFiles <= 0 || len(entries) <= maxFiles) && (maxBytes <= 0 || totalBytes <= maxBytes) {
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		if !entries[i].mod.Equal(entries[j].mod) {
			return entries[i].mod.Before(entries[j].mod)
		}
		return entries[i].path < entries[j].path
	})
	remaining := len(entries)
	for _, e := range entries {
		if (maxFiles <= 0 || remaining <= maxFiles) && (maxBytes <= 0 || totalBytes <= maxBytes) {
			break
		}
		if err := os.Remove(e.path); err == nil {
			remaining--
			totalBytes -= e.size
		}
	}
	// 淘汰后清空内存去重快照，避免被删文件在同轮再次需要落盘时误以为已存在
	c.desktopSaved = make(map[string][32]byte)
	c.mobileSaved = make(map[string][32]byte)
}
