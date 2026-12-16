// Package webprofile 负责 WebView2 用户数据目录的「认领」，避免改 exe 名导致
// 用户的前端数据（历史批次、列宽、布局、快捷键、主题等 localStorage）凭空消失。
//
// 背景（关键）：
// webview_go 的 Windows 实现按 **exe 文件名**生成 WebView2 用户数据目录：
//
// %APPDATA%\<exe 文件名>\EBWebView\...
//
// 而界面上所有偏好与历史批次都存在这个目录里。于是只要改一次 exe 名
// （更名、换版本文件名都算），程序就会去读一个全新的空目录 —— 用户设置与
// 历史记录看起来「全部丢失」。数据其实完好躺在旧目录里，只是没被认领。
//
// 本包在创建窗口之前做一次认领：把历史上最有价值的那个旧目录整体复制到
// 当前 exe 名对应的目录下。只复制、不删除，旧目录保留，回滚旧版 exe 仍可用。
package webprofile

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// localStoreRel 是 localStorage 在用户数据目录内的相对位置，
// 用它来判断「该目录到底有没有用户数据」。
var localStoreRel = filepath.Join("EBWebView", "Default", "Local Storage")

// historyMarkers 是判「这个目录里有没有历史批次」的字节标记。
//
// 为什么不解析 LevelDB：Chromium 的 localStorage 用 LevelDB 存，键以明文
// 落在 .log/.ldb 里，但块数据可能被 Snappy 压缩，完整解析要引入 LevelDB 依赖。
// 这里只做「找得到标记就是有数据」的概率判断 —— 认领决策容错即可。
//
// 坑（实测踩过）：键在 LevelDB 里可能是 **UTF-16LE** 存储
// （"rc.history" 的字节是 r\0c\0.\0h\0i\0s\0t\0o\0r\0y\0），
// 只按 ASCII 匹配会漏判，导致挑错目录。两种编码都要查。
var historyMarkers = func() [][]byte {
	keys := []string{"rc.history", "qing.history"}
	out := make([][]byte, 0, len(keys)*2)
	for _, k := range keys {
		out = append(out, []byte(k))       // ASCII / Latin-1
		out = append(out, utf16leBytes(k)) // UTF-16LE
	}
	return out
}()

// utf16leBytes 把 ASCII 字符串按 UTF-16LE 展开成字节序列（仅用于标记匹配）。
func utf16leBytes(s string) []byte {
	b := make([]byte, 0, len(s)*2)
	for i := 0; i < len(s); i++ {
		b = append(b, s[i], 0x00)
	}
	return b
}

// LocalStoreDir 返回某用户数据目录下 localStorage 的实际路径。
func LocalStoreDir(profileDir string) string {
	return filepath.Join(profileDir, localStoreRel)
}

// fingerprint 返回该用户数据目录里 localStorage 的最新文件时间。
// 目录不存在或没有文件时返回零值时间（= 无数据）。
func fingerprint(profileDir string) time.Time {
	lsDir := LocalStoreDir(profileDir)
	info, err := os.Stat(lsDir)
	if err != nil || !info.IsDir() {
		return time.Time{}
	}
	var newest time.Time
	_ = filepath.Walk(lsDir, func(_ string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		if fi.ModTime().After(newest) {
			newest = fi.ModTime()
		}
		return nil
	})
	return newest
}

// HasUserData 报告该用户数据目录里是否已有 localStorage 数据。
func HasUserData(profileDir string) bool {
	return !fingerprint(profileDir).IsZero()
}

// HasHistory 报告该用户数据目录里是否出现过历史批次键。
//
// 注意层级：Local Storage 下只有一个 leveldb/ 子目录，真正的 .log/.ldb
// 在它里面，所以必须递归下去找（早期实现只扫了 Local Storage 一层，
// 遇到 leveldb 目录就跳过，导致永远判不出历史批次 —— 已踩过此坑）。
func HasHistory(profileDir string) bool {
	lsDir := LocalStoreDir(profileDir)
	found := false
	_ = filepath.Walk(lsDir, func(path string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		for _, m := range historyMarkers {
			if bytes.Contains(raw, m) {
				found = true
				return filepath.SkipAll
			}
		}
		return nil
	})
	return found
}

// Candidate 是一个可认领的旧用户数据目录。
type Candidate struct {
	Dir        string
	ModTime    time.Time
	HasHistory bool
}

// PickLegacy 在 appData（Windows 的 %APPDATA%）下挑选最值得认领的旧用户数据目录。
//
// 选择规则（按优先级）：
// 1. 只考虑「以 .exe 结尾的目录」（webview 的命名规则），排除当前 exe 自己；
// 2. 必须有 localStorage 数据；
// 3. **优先选含历史批次的目录** —— 历史批次是用户最不可再生的数据，
// 而列宽/主题等偏好重设成本低，所以哪怕它更旧也优先认领；
// 4. 同档内取最后使用时间最新的那个。
//
// 返回空串表示没有可认领的目录（等价首次运行）。
func PickLegacy(appData, currentExeName string) (Candidate, []Candidate) {
	entries, err := os.ReadDir(appData)
	if err != nil {
		return Candidate{}, nil
	}
	var all []Candidate
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if name == currentExeName || !hasExeSuffix(name) {
			continue
		}
		dir := filepath.Join(appData, name)
		mt := fingerprint(dir)
		if mt.IsZero() {
			continue
		}
		all = append(all, Candidate{Dir: dir, ModTime: mt, HasHistory: HasHistory(dir)})
	}
	if len(all) == 0 {
		return Candidate{}, nil
	}
	// 排序：先按「有历史」优先，再按时间新→旧
	sorted := make([]Candidate, len(all))
	copy(sorted, all)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].HasHistory != sorted[j].HasHistory {
			return sorted[i].HasHistory
		}
		return sorted[i].ModTime.After(sorted[j].ModTime)
	})
	return sorted[0], sorted
}

func hasExeSuffix(name string) bool {
	return len(name) > 4 && name[len(name)-4:] == ".exe"
}

// CopyDir 递归复制目录（保留文件权限）。
func CopyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if fi.IsDir() {
			return os.MkdirAll(target, fi.Mode().Perm())
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

// Plan 描述一次认领决策，便于调用方记录日志与做单测断言。
type Plan struct {
	Action     string // "skip-has-data" | "adopt" | "first-run"
	CurrentDir string
	Source     Candidate
}

// Decide 只做决策、不落盘，便于单元测试。
func Decide(appData, currentExeName string) Plan {
	currentDir := filepath.Join(appData, currentExeName)
	if HasUserData(currentDir) {
		return Plan{Action: "skip-has-data", CurrentDir: currentDir}
	}
	best, _ := PickLegacy(appData, currentExeName)
	if best.Dir == "" {
		return Plan{Action: "first-run", CurrentDir: currentDir}
	}
	return Plan{Action: "adopt", CurrentDir: currentDir, Source: best}
}

// Ensure 执行认领：若当前 exe 名对应的目录还没数据，就把挑中的旧目录复制过来。
// 任何失败都不返回错误（静默降级为全新目录），保证启动流程不受影响。
func Ensure(appData, currentExeName string) (Plan, error) {
	plan := Decide(appData, currentExeName)
	if plan.Action != "adopt" {
		return plan, nil
	}
	if err := CopyDir(plan.Source.Dir, plan.CurrentDir); err != nil {
		return plan, err
	}
	return plan, nil
}
