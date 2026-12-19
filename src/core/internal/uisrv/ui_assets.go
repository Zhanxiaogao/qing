// ui_assets.go —— 界面资源的「外置 + 热重载」。
//
// 背景：index.html 一直靠 //go:embed 内嵌进 qing.exe，于是「改一行前端」也必须重编
// 12 MB 的 CGO 本体、归档、过发布闸门 —— 这是开发循环里最大的固定成本。
// 本文件让 4 个界面资源**优先从 exe 同级 ui\ 目录读取**，缺文件才回落内嵌：
//
// · 磁盘优先：ui\<name> 存在且可读 ⇒ 用它；否则用内嵌那份（**逐文件**回落）。
// · 热重载：按 mtime+size 判缓存，文件没变就不重读（index.html 有 1.4 MB）。
// · 降级：读失败 / 读到 0 字节 ⇒ 用「上一次成功的那份」⇒ 再退回内嵌。
// 绝不因为一个半写/被占用的文件把界面弄成白屏。
// · 安全：只有 uiAssetNames 里的名字才走磁盘；其余一律走 embed（并由它给出 404），
// 杜绝 URL 路径穿越到任意文件。
//
// 环境变量：
//
// QING_UI_DIR 改「去哪找」ui 目录（默认 = exe 同级 ui\）；只改位置，不改优先级语义。
// QING_UI_DISK 设为 0/false/off 时**禁用磁盘**，强制只用内嵌（排障 / 对照验证）。
//
// 与发布链路的关系：真源永远是 源码\qing\core\internal\uisrv\index.html；
// 外置 ui\ 目录由前端源码同步而来（逐字节相同），因此发布检查的
// indexSha16 语义不变（见 run_suite.py / qing-guard 的 G4）。
package uisrv

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// uiAssetNames 是允许外置的界面资源清单：根目录固定资产 + init 时从 uiFS("web") 自动推导的子目录资产。
var uiAssetNames = []string{"index.html", "favicon.ico", "qrcode.min.js", "mobile_cert.html", "style.css", "editor.bundle.js", "hljs.bundle.js", "detail.css", "detail.js", "rest.css", "rest.js"}
var uiAssetAllowedSet map[string]bool

func init() {
	_ = fs.WalkDir(uiFS, "web", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		uiAssetNames = append(uiAssetNames, p)
		return nil
	})
	uiAssetAllowedSet = make(map[string]bool, len(uiAssetNames))
	for _, n := range uiAssetNames {
		uiAssetAllowedSet[n] = true
	}
}

// uiDirEnv / uiDiskEnv 见文件头注释。
const (
	uiDirEnv  = "QING_UI_DIR"
	uiDiskEnv = "QING_UI_DISK"
)

// uiAssetCache 是某个资源的最后一次**成功**读取结果。
type uiAssetCache struct {
	data      []byte
	hash      string // 8 位内容短哈希，供静态资源 ?v=<hash> 强缓存与热重载联动
	modTime   time.Time
	size      int64
	checkedAt time.Time
}

func shortContentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:4])
}

// uiAssets 负责「磁盘优先、内嵌兜底」地提供界面资源，并按 mtime+size 热重载。
//
// 零值不可用；用 newUIAssets / newUIAssetsAt 构造。
type uiAssets struct {
	dir     string        // ui 目录（可能不存在）
	diskOn  bool          // false = QING_UI_DISK=0，强制只用内嵌
	statTTL time.Duration // 磁盘 os.Stat 节流窗口（生产 300ms，测试默认 0 实时生效）

	mu        sync.Mutex
	cache     map[string]*uiAssetCache
	embedHash map[string]string
	// warnKey 记录每个资源「已经打过日志的故障描述」，避免同一故障每请求刷屏。
	warnKey map[string]string
	// srcKey 记录每个资源「已经打过日志的来源」，只在来源变化时再打。
	srcKey map[string]string
}

// newUIAssets 按环境变量构造（生产路径，启用 300ms os.Stat 节流以消除批量资源校验抖动）。
func newUIAssets() *uiAssets {
	u := newUIAssetsAt(uiDirFromEnv())
	u.statTTL = 300 * time.Millisecond
	return u
}

// newUIAssetsAt 用指定的 ui 目录构造（测试与 QING_UI_DIR 用）。
func newUIAssetsAt(dir string) *uiAssets {
	return &uiAssets{
		dir:       dir,
		diskOn:    uiDiskEnabled(),
		cache:     make(map[string]*uiAssetCache),
		embedHash: make(map[string]string),
		warnKey:   make(map[string]string),
		srcKey:    make(map[string]string),
	}
}

// uiDirFromEnv 解析「去哪找 ui 目录」：QING_UI_DIR 优先，否则 exe 同级 ui\。
//
// 取 exe 同级而不是 cwd，是因为本体以 -H windowsgui 编译、双击运行时 cwd 不可控
// （同 certsDir 的理由）。
func uiDirFromEnv() string {
	if p := strings.TrimSpace(os.Getenv(uiDirEnv)); p != "" {
		return p
	}
	exe, err := os.Executable()
	if err != nil {
		return "ui"
	}
	return resolveDefaultUIDir(exe, runtime.GOOS, func(dir string) bool {
		fi, stErr := os.Stat(dir)
		return stErr == nil && fi.IsDir()
	})
}

// resolveDefaultUIDir 解析默认外置 UI 目录：macOS .app 包优先查找符合 Apple Bundle
// 规范的 Contents/Resources/ui，其余场景回退 exe 同级 ui 目录。
func resolveDefaultUIDir(exePath, goos string, dirExists func(string) bool) string {
	exeDir := filepath.Dir(exePath)
	if goos == "darwin" && strings.HasSuffix(filepath.ToSlash(exeDir), ".app/Contents/MacOS") {
		resUI := filepath.Join(filepath.Dir(exeDir), "Resources", "ui")
		if dirExists != nil && dirExists(resUI) {
			return resUI
		}
	}
	return filepath.Join(exeDir, "ui")
}

// uiDiskEnabled 解析 QING_UI_DISK：显式的否定值才关闭磁盘，其余（含空）都开启。
func uiDiskEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(uiDiskEnv))) {
	case "0", "false", "off", "no", "disable", "disabled":
		return false
	}
	return true
}

// uiAssetAllowed 判断某资源名是否允许走磁盘（白名单，防目录穿越）。
func uiAssetAllowed(name string) bool {
	return uiAssetAllowedSet[name]
}

// read 返回资源内容：磁盘优先，内嵌兜底。
//
// 注意：**不会**因为磁盘文件有问题就报错 —— 兜底到内嵌是本函数的契约，
// 只有「磁盘与内嵌都拿不到」才返回 error（实践中 embed 永远有那 4 个文件）。
func (u *uiAssets) read(name string) ([]byte, error) {
	data, _, err := u.readWithHash(name)
	return data, err
}

// readWithHash 返回资源内容及其 8 位内容短哈希（供 ?v=<hash> 长缓存校验）。
func (u *uiAssets) readWithHash(name string) ([]byte, string, error) {
	if u.diskOn && uiAssetAllowed(name) {
		if data, h, ok := u.readDiskWithHash(name); ok {
			return data, h, nil
		}
	}
	data, err := uiFS.ReadFile(name)
	if err != nil {
		return nil, "", err
	}
	u.mu.Lock()
	if u.embedHash == nil {
		u.embedHash = make(map[string]string)
	}
	h := u.embedHash[name]
	if h == "" {
		h = shortContentHash(data)
		u.embedHash[name] = h
	}
	u.mu.Unlock()
	return data, h, nil
}

// hashOf 返回已知静态资源的当前 8 位内容短哈希（文件热更新后自动同步）。
func (u *uiAssets) hashOf(name string) string {
	_, h, err := u.readWithHash(name)
	if err != nil {
		return ""
	}
	return h
}

var (
	htmlAssetRefRe = regexp.MustCompile(`((?:src|href)="/)([^"?]+\.(?:js|css))(")`)
	htmlSVGRefRe   = regexp.MustCompile(`((?:href|content)="/)([^"?#]+\.svg)((?:#[^"]*)?")`)
)

// versionHTML 为 HTML 中引用的本地静态 JS/CSS/SVG 标签附加 ?v=<hash8>，
// 使 WebView2 子窗口能够直接命中内存/磁盘强缓存与 V8 Code Cache，同时保留磁盘 ui\ 热重载。
func (u *uiAssets) versionHTML(html []byte) []byte {
	apply := func(re *regexp.Regexp, src []byte) []byte {
		return re.ReplaceAllFunc(src, func(match []byte) []byte {
			sub := re.FindSubmatch(match)
			if len(sub) != 4 {
				return match
			}
			name := string(sub[2])
			if !uiAssetAllowed(name) {
				return match
			}
			h := u.hashOf(name)
			if h == "" {
				return match
			}
			out := make([]byte, 0, len(match)+len(h)+3)
			out = append(out, sub[1]...)
			out = append(out, sub[2]...)
			out = append(out, []byte("?v=")...)
			out = append(out, h...)
			out = append(out, sub[3]...)
			return out
		})
	}
	return apply(htmlSVGRefRe, apply(htmlAssetRefRe, html))
}

func (u *uiAssets) readDisk(name string) ([]byte, bool) {
	data, _, ok := u.readDiskWithHash(name)
	return data, ok
}

// readDiskWithHash 尝试从磁盘读并返回短哈希；ok=false 表示「应当回落内嵌」。
//
// 三条降级规则：
// 1. stat 失败且是「不存在」⇒ 静默回落（ui 目录不存在是正常形态，不是故障）。
// 2. 读失败（被占用 / 权限）⇒ 用上一次成功的那份；没有才回落内嵌。
// 3. 读到 0 字节（编辑器 truncate 后正在写）⇒ 同上。
func (u *uiAssets) readDiskWithHash(name string) ([]byte, string, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()

	full := filepath.Join(u.dir, filepath.FromSlash(name))
	now := time.Now()
	if u.statTTL > 0 {
		if c := u.cache[name]; c != nil && now.Sub(c.checkedAt) < u.statTTL {
			return c.data, c.hash, true
		}
	}
	fi, err := os.Stat(full)
	if err != nil {
		if !os.IsNotExist(err) {
			u.warn(name, fmt.Sprintf("stat 失败(%v)", err))
		}
		// 注意：**文件被删/原子替换的空窗**都走「上一次成功缓存」，而不是立刻退回内嵌 ——
		// 否则编辑器「写临时文件 + 改名」的瞬间会闪回旧内嵌界面。想强制回内嵌用
		// QING_UI_DISK=0，或把 ui 目录整个移走（下次启动缓存为空即回落内嵌）。
		if data, h, ok := u.lastGoodWithHash(name); ok {
			return data, h, true
		}
		u.srcLog(name, "embed")
		return nil, "", false
	}
	if fi.IsDir() {
		return u.fallBackWithHash(name, nil)
	}
	if c := u.cache[name]; c != nil && c.size == fi.Size() && c.modTime.Equal(fi.ModTime()) {
		c.checkedAt = now
		return c.data, c.hash, true // 没变 ⇒ 直接用缓存（index.html 1.4 MB，别每请求重读）
	}

	data, err := os.ReadFile(full)
	if err != nil {
		return u.fallBackWithHash(name, fmt.Errorf("read 失败(%v)", err))
	}
	if len(data) == 0 {
		return u.fallBackWithHash(name, errors.New("读到 0 字节（可能正在写入）"))
	}
	h := shortContentHash(data)
	u.cache[name] = &uiAssetCache{data: data, hash: h, modTime: fi.ModTime(), size: fi.Size(), checkedAt: now}
	u.warnKey[name] = "" // 恢复正常，下次故障能再报一次
	u.srcLog(name, "disk")
	return data, h, true
}

// fallBackWithHash 处理「读不到/读到坏内容」：先给上一次成功缓存，再退回内嵌（ok=false）。
func (u *uiAssets) fallBackWithHash(name string, warn error) ([]byte, string, bool) {
	if warn != nil {
		u.warn(name, warn.Error())
	}
	if data, h, ok := u.lastGoodWithHash(name); ok {
		return data, h, true
	}
	u.srcLog(name, "embed")
	return nil, "", false
}

// lastGoodWithHash 返回上一次成功缓存（调用方已持锁）；没有则 ok=false ⇒ 回落内嵌。
func (u *uiAssets) lastGoodWithHash(name string) ([]byte, string, bool) {
	if c := u.cache[name]; c != nil && len(c.data) > 0 {
		return c.data, c.hash, true
	}
	return nil, "", false
}

// warn 同一资源的同一条故障只打一次日志（避免每请求刷屏）；故障内容变化会再打。
func (u *uiAssets) warn(name, msg string) {
	if u.warnKey[name] == msg {
		return
	}
	u.warnKey[name] = msg
	log.Printf("外置 UI %s：%s ⇒ 降级（上次成功缓存 / 内嵌兜底）", name, msg)
}

// srcLog 只在「来源发生变化」时打一次日志（启动时首次也会打一次）。
func (u *uiAssets) srcLog(name, src string) {
	if u.srcKey[name] == src {
		return
	}
	u.srcKey[name] = src
	log.Printf("外置 UI %s：来源 = %s", name, src)
}

// sourceOf 返回该资源**当前**的来源（"disk" / "embed"）。
//
// 必须在 read 之后调用才准（read/readDisk 才会更新来源记录）。用途：按来源调整响应头
// —— 外置那份要「改完刷新即生效」，就不能给它下长缓存（见 handleFavicon）。
func (u *uiAssets) sourceOf(name string) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.srcKey[name] == "disk" {
		return "disk"
	}
	return "embed"
}

// startupSummary 汇总外置 UI 的启动状态（一行，供启动日志与排障）。
//
// 顺带做「磁盘那份 ⇄ 内嵌那份」的一致性检查：两者不一致只**告警**，不阻断启动
// —— 常见成因是「改了源码但忘了 ui-sync」。
func (u *uiAssets) startupSummary() (src, mismatch string) {
	parts := make([]string, 0, len(uiAssetNames))
	bad := make([]string, 0)
	for _, n := range uiAssetNames {
		s := "embed"
		if d, ok := u.readDisk(n); ok {
			s = "disk"
			if e, err := uiFS.ReadFile(n); err == nil && !bytes.Equal(d, e) {
				bad = append(bad, n)
			}
		}
		parts = append(parts, n+":"+s)
	}
	mm := "none"
	if len(bad) > 0 {
		mm = strings.Join(bad, ",")
		log.Printf("⚠ 外置 UI 与内嵌版本不一致（磁盘优先，实际用的是磁盘那份）：%s", mm)
	}
	return strings.Join(parts, ","), mm
}

// logStartup 打一行启动日志：目录 / 是否启用磁盘 / 每个资源的来源 / 不一致清单。
func (u *uiAssets) logStartup() {
	src, mm := u.startupSummary()
	mode := "on"
	if !u.diskOn {
		mode = "off(" + uiDiskEnv + "=0)"
	}
	StartupLog("ui", "dir", u.dir, "disk", mode, "src", src, "mismatch", mm)
}
