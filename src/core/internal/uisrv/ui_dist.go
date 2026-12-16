// ui_dist.go —— 新前端 dist 的磁盘热重载（工单 #22 / 方案 §4.2「产物、嵌入与切换机制」）。
//
// 目标：真机热重载——`vite build --watch` 把产物写到磁盘，桌面壳内刷新即验，
// 不重编 Go 二进制。两个识别位置（复用旧前端外置机制的定位规则，ui_assets.go）：
//
//   - exe 同级 ui/dist/app/（双击运行时 cwd 不可控，取 exe 同级，与 certsDir 同理由）；
//   - QING_UI_DIR 指向目录下的 dist/app/（只改「去哪找」，不改优先级语义）。
//
// 语义：磁盘那份优先于内嵌（//go:embed all:dist，见 ui_newui.go）；磁盘目录
// 不存在/被拿走 ⇒ 回落内嵌。QING_UI_DISK=0 与旧前端同语义：强制只用内嵌（排障/对照）。
//
// 目录级快照：一次读入的全部文件作为一份 distSnapshot，请求只对已发布的快照解析。
// 每次请求先用「目录状态签名」（各文件 path+size+mtime）判断要不要重建；签名变了才
// 整目录重读，且读毕后复核签名——签名变了（重建撞上这次读盘）就作废重读，绝不发布
// 「一半 v1 一半 v2」的混合快照。这就是「旧 HTML 引用到已删除分片」白屏的根治：
// 入口与其分片要么都在当前快照里，要么都还在保留的上一份快照里（有界保留，见下）。
//
// 磁盘「没有可用产物」分两种情形，语义不同（评审 M1）：
//   - 目录整个消失（拿掉磁盘目录）⇒ 快照清空，整体回落内嵌（工单验收项）；
//   - 目录还在但没有可用文件（vite build --watch 的 emptyOutDir 先清空 app/ 再写入）
//     ⇒ 上一份完整快照原样保留并继续服务：在途页面取旧分片不白屏，入口请求不闪
//     旧前端，直到新快照发布。
//
// 本文件只管「产物从哪来」；路由登记表与 QING_NEW_UI 开关在 ui_newui.go，读方
// （serveNewUI / handleNewUIAssets）经 Server.dist（fs.FS）读取，不感知磁盘层。
package uisrv

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// distDirFromEnv 解析「去哪找新前端产物目录」：QING_UI_DIR 下的 dist/app/，
// 否则 exe 同级 ui/dist/app/。基目录定位复用 uiDirFromEnv（与旧前端外置机制同一规则）。
func distDirFromEnv() string {
	return filepath.Join(uiDirFromEnv(), "dist", "app")
}

// distSnapshot 是 dist 目录的一份快照：一次读入的全部文件，发布后不可变。
// files 的键以 dist/ 为根（"app/qr.html"、"app/assets/qr-xxxx.js"），与
// Server.dist 的读方契约（ui_newui.go）同基准。
type distSnapshot struct {
	files map[string][]byte
	sig   string // 构建时的目录状态签名（未变动 ⇒ 快照仍然新鲜）
	fp    string // 界面指纹（对快照清单求值，构建时算好；清单不变则指纹稳定）
}

// distManifestFingerprint 对 dist 清单（入口与分片文件名列表，排序后逐行拼接）
// 求 sha256 取前 16 个十六进制位——与 janklog 旧版 index.html 指纹同长度同字符集。
// 空清单（没有任何产物）返回空串，由调用方决定展示形态。清单只含**文件名**：
// Vite 分片带内容哈希，内容变 ⇒ 名字变 ⇒ 指纹变；产物不变 ⇒ 名字不变 ⇒ 指纹稳定。
func distManifestFingerprint(names []string) string {
	if len(names) == 0 {
		return ""
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	sum := sha256.New()
	for _, n := range sorted {
		sum.Write([]byte(n))
		sum.Write([]byte{'\n'})
	}
	return hex.EncodeToString(sum.Sum(nil)[:8])
}

// distManifestNames 收集产物 FS 里 app/ 子树下的全部文件名（清单：入口+分片）。
// 没有 app/ 目录（产物未构建）⇒ 空。
func distManifestNames(fsys fs.FS) []string {
	var names []string
	_ = fs.WalkDir(fsys, "app", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, p)
		}
		return nil
	})
	return names
}

// distSource 是 Server.dist 的生产实现：磁盘优先、内嵌兜底的产物 FS。
type distSource struct {
	dir    string // 磁盘产物目录（ui/dist/app，可能不存在）
	embed  fs.FS  // 内嵌产物（dist/ 为根）
	diskOn bool   // false = QING_UI_DISK=0，强制只用内嵌

	// afterRead 是测试钩子：在「一次读盘完成、目录签名复核前」触发，
	// 用来确定性地模拟 vite 重建撞上读盘（生产恒为 nil）。
	afterRead func()

	// now 是时钟（评审 m4）：测试注入假钟驱动 TTL，不需要 sleep（nil = time.Now）。
	now func() time.Time

	mu           sync.Mutex
	cur          *distSnapshot   // 当前快照（恒等于 kept 末位；nil = 磁盘无产物 ⇒ 内嵌）
	kept         []*distSnapshot // 有界保留：当前 + 刚被替换的（供在途页面取全分片）
	embedFP      string          // 内嵌清单的指纹（懒算一次；embed 不可变）
	sigCheckedAt time.Time       // 上次目录签名探查时刻（零值 = 尚未探查；TTL 内不重复探查）
}

// newDistSource 按环境变量构造（生产路径，New() 用）。
func newDistSource() fs.FS {
	return newDistSourceAt(distDirFromEnv(), newDistFS(), uiDiskEnabled())
}

// newDistSourceAt 用指定的磁盘目录与内嵌 FS 构造：生产经 newDistSource() 传入
// distDirFromEnv() 的解析结果（QING_UI_DIR 在其中解析）；测试直接指定目录与内嵌 FS。
func newDistSourceAt(dir string, embed fs.FS, diskOn bool) *distSource {
	return &distSource{dir: dir, embed: embed, diskOn: diskOn}
}

// distWalkInfo 是签名用的单文件状态（size+mtime，精度足以识别一次重建）。
type distWalkInfo struct {
	size  int64
	mtime int64
}

// statDistDir 遍历磁盘产物目录，返回「dist/app/ 内相对路径 → 文件状态」与
// 目录状态签名（排序后的 path+size+mtime 拼接）。目录不存在 ⇒ 空表（视为无产物）。
// 非常规文件（软链/设备/fifo 等，含指向目录外任意路径的软链）与读取失败
// （权限等）的文件一律跳过——软链名不进签名、内容绝不被服务（评审 m2）；
// 跳过的文件要么在下次签名变化时重读，要么回落内嵌。
func statDistDir(dir string) (map[string]distWalkInfo, string) {
	infos := make(map[string]distWalkInfo)
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil // 目录不存在/不可进 ⇒ 只汇总拿得到的文件
		}
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() {
			return nil // 软链等非常规文件：不进签名，也不读内容
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return nil
		}
		infos[filepath.ToSlash(rel)] = distWalkInfo{size: fi.Size(), mtime: fi.ModTime().UnixNano()}
		return nil
	})
	keys := make([]string, 0, len(infos))
	for k := range infos {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b []byte
	for _, k := range keys {
		b = append(b, k...)
		b = append(b, 0)
		b = strconv.AppendInt(b, infos[k].size, 10)
		b = append(b, ':')
		b = strconv.AppendInt(b, infos[k].mtime, 10)
		b = append(b, '\n')
	}
	return infos, string(b)
}

// distDirExists 报告磁盘产物目录是否仍是一个存在的目录：true = vite emptyOutDir
// 的清空窗口（保留上一份快照），false = 目录被整个拿掉（回落内嵌）。
func distDirExists(dir string) bool {
	fi, err := os.Stat(dir)
	return err == nil && fi.IsDir()
}

// 快照重建的最多尝试次数：每次重建撞车（读盘期间目录又变了）就重读一次；
// 三次仍在变（vite 正在疯狂输出）就接受最后一份完整读盘——它仍是「一次读入」
// 的自洽集合，下一次请求的签名比对会再触发重建。
const distBuildAttempts = 3

// distSnapshotsMax 是快照缓存的上限（当前 1 份 + 保留的历史 2 份）：
// `vite build --watch` 反复重建时，被替换的快照只保留最近两份——刚够覆盖
// 「重建前后各加载了一半的一次页面」，再多就是白占内存。产物每份至多几 MB，
// 上限保证热重载模式的内存有界（验收第 3 条）。
const distSnapshotsMax = 3

// distSigTTL 是磁盘态目录签名重新探查的最小间隔（评审 m4）：磁盘热重载只在开发机
// 使用，但页面一次加载会触发几十次读取，每次都整目录遍历（每文件一次 lstat）叠加
// 起来开销可观。TTL 之内沿用当前快照，重建最多延迟 distSigTTL 才被看到（刷新窗口
// 本来就不是即时的）；过期后的第一次读取重新探查。生产无磁盘目录时首次探查即失败，
// TTL 之内连这次失败的 lstat 都省了——不会多付任何代价。
const distSigTTL = 200 * time.Millisecond

// clock 返回当前时刻（测试可注入假钟）。
func (s *distSource) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// refresh 检查磁盘目录状态并按需重建快照（每次 ReadFile 前调用）。
// 目录签名的重新探查至多每 distSigTTL 一次（评审 m4）；「磁盘无可用产物」分两种
// 情形：目录整个消失 ⇒ 清掉快照（整体回落内嵌）；目录还在但没有文件（vite
// emptyOutDir 的清空窗口）⇒ 保留上一份快照继续服务。签名没变 ⇒ 什么都不做。
func (s *distSource) refresh() {
	if !s.diskOn {
		return
	}
	now := s.clock()
	s.mu.Lock()
	if !s.sigCheckedAt.IsZero() && now.Sub(s.sigCheckedAt) < distSigTTL {
		s.mu.Unlock()
		return // TTL 内 ⇒ 沿用当前快照，不重复走目录
	}
	s.mu.Unlock()

	infos, sig := statDistDir(s.dir)
	s.mu.Lock()
	s.sigCheckedAt = now
	if len(infos) == 0 {
		if distDirExists(s.dir) {
			// 清空窗口：保留上一份快照（入口不闪旧前端、在途分片不白屏）
			s.mu.Unlock()
			return
		}
		s.cur, s.kept = nil, nil // 目录整个消失 ⇒ 回落内嵌
		s.mu.Unlock()
		return
	}
	if s.cur != nil && s.cur.sig == sig {
		s.mu.Unlock()
		return // 没变 ⇒ 当前快照仍然新鲜
	}
	s.mu.Unlock()

	snap := s.buildSnapshot()
	s.mu.Lock()
	if snap == nil {
		// 读盘期间产物消失：目录还在（清空窗口）⇒ 原快照原样保留；目录没了 ⇒ 回落内嵌
		if !distDirExists(s.dir) {
			s.cur, s.kept = nil, nil
		}
	} else if s.cur == nil || s.cur.sig != snap.sig {
		s.kept = append(s.kept, snap)
		if len(s.kept) > distSnapshotsMax { // 有界：只留最近 distSnapshotsMax 份
			s.kept = s.kept[len(s.kept)-distSnapshotsMax:]
		}
		s.cur = snap
	}
	s.mu.Unlock()
}

// buildSnapshot 整目录读一遍产物（一次读入 = 一份快照），读毕复核目录签名：
// 不一致说明重建撞上了这次读盘，作废重读（最多 distBuildAttempts 次）。
// 读盘时没有可用产物 ⇒ nil（保留原快照还是回落内嵌由 refresh 按目录是否存在决定）。
func (s *distSource) buildSnapshot() *distSnapshot {
	var files map[string][]byte
	var sig string
	for attempt := 0; attempt < distBuildAttempts; attempt++ {
		infos, sig0 := statDistDir(s.dir)
		if len(infos) == 0 {
			return nil
		}
		pass := make(map[string][]byte, len(infos))
		for rel := range infos {
			b, err := os.ReadFile(filepath.Join(s.dir, filepath.FromSlash(rel)))
			if err == nil { // 读失败（权限/竞态删除）的文件跳过；0 字节是合法产物，照常进快照（评审 m3）——
				// 「重建写了一半」由读毕的目录签名复核兜底，不靠文件长度判断。
				pass["app/"+rel] = b
			}
		}
		if s.afterRead != nil {
			s.afterRead()
		}
		_, sig1 := statDistDir(s.dir)
		files, sig = pass, sig0
		if sig1 == sig0 {
			return newDistSnapshot(files, sig)
		}
	}
	return newDistSnapshot(files, sig)
}

// newDistSnapshot 组装快照并就地求界面指纹（清单 = 本快照的全部文件名）。
func newDistSnapshot(files map[string][]byte, sig string) *distSnapshot {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	return &distSnapshot{files: files, sig: sig, fp: distManifestFingerprint(names)}
}

// resolve 按快照取产物内容：先当前快照，miss 再沿保留的上一份回溯（刚被替换的
// 那份还在，在途页面取它的分片不会 404 白屏）。ok=false ⇒ 调用方回落内嵌。
func (s *distSource) resolve(name string) ([]byte, bool) {
	s.refresh()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.kept) - 1; i >= 0; i-- {
		if b, ok := s.kept[i].files[name]; ok {
			return b, true
		}
	}
	return nil, false
}

// ReadFile 返回产物内容：磁盘快照优先，内嵌兜底（fs.ReadFileFS，fs.ReadFile 直进这里）。
//
// 兜底是硬契约：磁盘关闭 / 目录不存在 / 该文件任何快照里都没有 ⇒ 回落内嵌——
// 绝不因为磁盘半写状态让界面失败。
func (s *distSource) ReadFile(name string) ([]byte, error) {
	if s.diskOn && fs.ValidPath(name) && !strings.Contains(name, "..") {
		if b, ok := s.resolve(name); ok {
			return b, nil
		}
	}
	return fs.ReadFile(s.embed, name)
}

// Open 以只读文件形态暴露同一份内容（满足 fs.FS；fs.ReadFile 的非 ReadFileFS
// 回退路径、以及未来可能的 fs.WalkDir 调用方都用它）。
func (s *distSource) Open(name string) (fs.File, error) {
	b, err := s.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return newByteFile(name, b), nil
}

// fingerprint 返回当前生效产物的界面指纹：磁盘快照的 fp；磁盘无产物（回落内嵌）
// 时取内嵌清单的 fp（懒算一次，embed 不可变）。空清单 ⇒ 空串。
func (s *distSource) fingerprint() string {
	s.refresh()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur != nil {
		return s.cur.fp
	}
	if s.embedFP == "" {
		s.embedFP = distManifestFingerprint(distManifestNames(s.embed))
	}
	return s.embedFP
}

// startupSummary 汇总热重载的启动状态（新前端产物摘要，工单 #22）：
// 目录、来源（disk/embed）、文件数与界面指纹。顺带把首次快照建好（预热）。
// 回落内嵌时报告**内嵌**清单的文件数与指纹（评审 m5），与 distFingerprint 的
// 内嵌分支同源，两者不会各说各话。
func (s *distSource) startupSummary() (src string, files int, fp string) {
	s.refresh()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cur == nil {
		names := distManifestNames(s.embed)
		if s.embedFP == "" {
			s.embedFP = distManifestFingerprint(names)
		}
		return "embed", len(names), s.embedFP
	}
	return "disk", len(s.cur.files), s.cur.fp
}

// logNewUIDist 往启动摘要写一行新前端产物的状态（dir/src/files/fp）。
// dist 不是 *distSource（测试注入内存产物）时，对注入的 FS 直接求清单指纹。
// fp 为空（无产物）记 "-"，保持该行可 grep。
func logNewUIDist(dist fs.FS) {
	var dir, src string
	var files int
	var fp string
	if ds, ok := dist.(*distSource); ok {
		dir = ds.dir
		src, files, fp = ds.startupSummary()
	} else {
		src = "embed"
		fp = distManifestFingerprint(distManifestNames(dist))
	}
	if fp == "" {
		fp = "-"
	}
	StartupLog("newui", "dir", dir, "src", src, "files", files, "fp", fp)
}

// distFingerprint 返回本 Server 当前生效产物的界面指纹（启动摘要与卡顿状态接口
// 都用它回答「现在跑的是哪一版新前端」）。dist 不是 *distSource（测试注入内存
// 产物）时对注入 FS 的清单求值；没有产物 ⇒ 空串（调用方自行回落旧语义）。
func (a *Server) distFingerprint() string {
	if ds, ok := a.dist.(*distSource); ok {
		return ds.fingerprint()
	}
	return distManifestFingerprint(distManifestNames(a.dist))
}

// byteFile 是内存产物文件的只读 fs.File（快照内容的视图）。
type byteFile struct {
	*bytes.Reader
	name string
	size int64
}

func newByteFile(name string, b []byte) *byteFile {
	return &byteFile{Reader: bytes.NewReader(b), name: name, size: int64(len(b))}
}

func (f *byteFile) Close() error               { return nil }
func (f *byteFile) Stat() (fs.FileInfo, error) { return byteFileInfo{f.name, f.size}, nil }

// byteFileInfo 是 byteFile 的元数据（产物内容在内存里，mtime 无意义，取零值）。
type byteFileInfo struct {
	name string
	size int64
}

func (i byteFileInfo) Name() string       { return i.name }
func (i byteFileInfo) Size() int64        { return i.size }
func (i byteFileInfo) Mode() fs.FileMode  { return 0o444 }
func (i byteFileInfo) ModTime() time.Time { return time.Time{} }
func (i byteFileInfo) IsDir() bool        { return false }
func (i byteFileInfo) Sys() any           { return nil }
