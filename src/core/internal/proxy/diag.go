package proxy

import (
	"fmt"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// diag.go — 问题⑤「手机 OSS PUT 上传在列表里完全没有、且上传失败」的诊断日志。
//
// 背景：该请求从未出现在列表 → 从未走到 handleMITMRequest。可能原因有两类：
// 1. 请求根本没进 qing（代理没指向本机 / 端口不对）；
// 2. 进了 CONNECT，但在 handleConnect 里走了 4 条「静默不记录」分支之一被丢掉。
//
// 判定方法：开着诊断跑一次，看日志里
// - 连 CONNECT 入口都没有 → 情况 1，去查代理指向；
// - 有入口但只看到 BRANCH-N → 情况 2，N 就是那条分支；
// - 看到 MITM-OK 却列表没有 → 情况 3，问题在记录/推送链路，不在 CONNECT。
//
// 设计约束：
// - **默认完全关闭**：不设环境变量时 diagLog 是一次空指针判断，零文件 IO、零行为改变，
// 因此这份代码可以安全留在正式版里，等定位完再摘除。
// - 只写到**隔离目录**（由 QING_DIAG_LOG 指定），绝不碰用户真实配置 %APPDATA%\qing\config.json，
// 也不碰历史批次所在的 WebView2 localStorage。
var (
	diagOnce  sync.Once
	diagFile  *os.File
	diagMu    sync.Mutex
	diagWhere string // 落盘路径，仅用于排查失败
)

// diagLog 追加一行诊断日志。未设置 QING_DIAG_LOG 时直接返回。
// tag 用大写短标识（如 BRANCH-3），format/a 为该行正文。
func diagLog(tag, format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	// A19：先喂「界面日志」内存环形（未开启时只是一次 atomic 读，零成本）。
	// 放在这里而不是各处单独打点：handleConnect 里那 10 处既有埋点自动进界面，
	// 不必再写第二套日志调用，也不会出现「界面日志」与「文件日志」内容不一致。
	appendUILog(tag, msg)
	p := os.Getenv("QING_DIAG_LOG")
	if p == "" {
		// 未开启 = 完全静默，一次分配都没有，正式版默认行为零改变。
		return
	}
	diagOnce.Do(func() {
		if dir := dirOf(p); dir != "" {
			_ = os.MkdirAll(dir, 0o755)
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			diagWhere = "open-failed: " + err.Error()
			log.Printf("[diag:file-failed] %v", err)
			return
		}
		diagFile = f
		diagWhere = p
	})
	// 先吐 stdout，再写文件：stdout 成功与否不依赖文件句柄。
	log.Printf("[diag] %s %s", tag, msg)
	if diagFile == nil {
		return
	}
	line := time.Now().Format("2006-01-02T15:04:05.000") + " " + tag + " " + msg + "\n"
	diagMu.Lock()
	_, _ = diagFile.WriteString(line)
	diagMu.Unlock()
}

// diagPath 返回当前诊断日志落盘路径（未开启时为空串）。
// 供 /api/diag 之类的自查接口或测试读取。
func diagPath() string {
	if os.Getenv("QING_DIAG_LOG") == "" {
		return ""
	}
	return diagWhere
}

func dirOf(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[:i]
		}
	}
	return ""
}

// diagResetForTest 仅供单元测试使用：关掉日志文件并解除 sync.Once，
// 让测试能在不同 QING_DIAG_LOG 路径下重复断言。生产代码不要调用。
func diagResetForTest() {
	diagMu.Lock()
	if diagFile != nil {
		_ = diagFile.Close()
	}
	diagFile = nil
	diagWhere = ""
	diagOnce = sync.Once{}
	diagMu.Unlock()
}

// ---------- 「未捕获连接」计数----------
//
// 记的是「qing 看到了这条连接、但抓包列表里**没有对应行**」的条数 ——
// 也就是用户报的「这个请求根本抓不到」。徽标一亮就代表确实有东西被藏起来了。
//
// 与「界面日志」开关**无关**：那个开关是给面板用的（关掉就零成本），
// 徽标要默认可见，否则用户得先知道有开关、才会去开 —— 那就等于没有。
//
// ⚠ 只统计「没有会话行」的情况。会产生隧道行的路径（绕行、MITM 失败降级盲转发…）
// 不计数 —— 那些用户在列表里能看见、能点开，不属于「抓不到」。
var uncapturedCount atomic.Int64

// NoteUncaptured 记一条「看到了但没进列表」的连接，并同时喂诊断日志。
// tag 用大写短标识（如 SILENT-BYPASS），便于在界面日志里对上号。
func NoteUncaptured(tag, format string, a ...any) {
	uncapturedCount.Add(1)
	diagLog(tag, format, a...)
}

// UncapturedCount 返回本次进程里「看到了但没进抓包列表」的连接条数。
func UncapturedCount() int64 { return uncapturedCount.Load() }

// ResetUncapturedCount 清零计数（「清空会话」时一并清，保持与列表同生命周期）。
func ResetUncapturedCount() { uncapturedCount.Store(0) }

// ---------- A19：给界面用的「日志」内存环形缓冲 ----------
//
// 与 QING_DIAG_LOG 的文件日志**相互独立**，各有各的用途：
//
// · 文件日志：环境变量开启、落盘、可长到几十 MB，用于事后排查（默认关闭，零 IO）；
// · 内存环形：用户在「设置 → 界面日志」里开启，只在内存里留最近 diagRingMax 条，
// 供界面实时查看（关窗口即消失，不落盘、不碰用户配置目录）。
//
// 为什么两套都要：文件日志要求用户会设环境变量、还得自己去翻文件，
// 抓手机包时往往「就在眼前看两眼」就够了 —— 界面面板解决的是这个场景。
const diagRingMax = 500

// DiagEntry 是界面日志的一行。
type DiagEntry struct {
	Seq  int64  `json:"seq"`  // 单调递增，前端用它做增量拉取
	AtMs int64  `json:"atMs"` // 毫秒时间戳（前端自己格式化，避免时区/格式分歧）
	Tag  string `json:"tag"`  // 大写短标识（BRANCH-3 / MITM-OK / ...）
	Msg  string `json:"msg"`
}

var (
	diagRingMu  sync.Mutex
	diagRing    []DiagEntry
	diagRingSeq int64
	// diagRingOn：界面日志开关。默认**关**（formal 版行为零改变）。
	diagRingOn atomic.Bool
)

// SetUILogs 开关「界面日志」。开启后 diagLog 写入的每一行都会进内存环形缓冲。
func SetUILogs(on bool) { diagRingOn.Store(on) }

// UILogsEnabled 报告界面日志是否开启。
func UILogsEnabled() bool { return diagRingOn.Load() }

// UILogs 返回 seq > after 的条目（最多 limit 条，limit<=0 表示不限）与当前最大 seq。
// 前端拿 lastSeq 作为下一次的 after，即得到增量。
func UILogs(after int64, limit int) ([]DiagEntry, int64) {
	diagRingMu.Lock()
	defer diagRingMu.Unlock()
	out := make([]DiagEntry, 0, len(diagRing))
	for _, e := range diagRing {
		if e.Seq > after {
			out = append(out, e)
		}
	}
	last := diagRingSeq
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, last
}

// ClearUILogs 清空环形缓冲。
// 序号**继续递增**而不是归零：否则前端的 after 会与旧条目的 seq 撞上，
// 表现为「清空后旧行又冒出来」。
func ClearUILogs() {
	diagRingMu.Lock()
	diagRing = nil
	diagRingMu.Unlock()
}

// LogEvent 供其它包写一行界面日志（如 uisrv 在「应用设置」成功时打一条）。
func LogEvent(tag, format string, a ...any) { diagLog(tag, format, a...) }

// appendUILog 把一行塞进环形缓冲。关闭时立即返回（一次 atomic 读）。
func appendUILog(tag, msg string) {
	if !diagRingOn.Load() {
		return
	}
	diagRingMu.Lock()
	diagRingSeq++
	diagRing = append(diagRing, DiagEntry{Seq: diagRingSeq, AtMs: time.Now().UnixMilli(), Tag: tag, Msg: msg})
	if len(diagRing) > diagRingMax {
		// 用 copy 重塑一份，别直接 reslice —— 后者会让底层数组一直往前爬、迟迟不回收。
		trimmed := make([]DiagEntry, diagRingMax)
		copy(trimmed, diagRing[len(diagRing)-diagRingMax:])
		diagRing = trimmed
	}
	diagRingMu.Unlock()
}
