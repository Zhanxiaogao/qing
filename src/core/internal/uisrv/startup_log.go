// startup_log.go —— 启动分段计时的统一日志出口。
//
// 背景：本体 qing.exe 以 -H windowsgui 编译（无控制台），log 输出被丢弃，
// 「启动慢在哪」只能靠落盘。后端（cmd/desktop 的各阶段）与前端
// （index.html 通过 /api/boot-mark 上报首屏分段）共用这一个文件。
//
// 铁律：永不 panic、永不阻塞启动 —— 任何写失败都静默吞掉
// （defer recover + 忽略 error），打点绝不允许影响业务行为。
package uisrv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// startupLogMu 串行化写入：前端 mark 与后端打点在同一进程里可能同时发生。
var startupLogMu sync.Mutex

// startupLogMaxLines 是日志文件保留的最大行数（自限长，避免无限增长）。
const startupLogMaxLines = 200

// StartupLog 追加一行启动打点日志，格式固定为：
//
// <2006-01-02T15:04:05.000> <pid> <TAG> k=v k=v ...
//
// 例： T16:20:01.123 14596 boot total=1180 cert=9 proxyNew=1 ...
//
// 路径：环境变量 QING_STARTUP_LOG 优先；否则 %APPDATA%\qing\startup.log。
// kv 为「键,值」交替的可变参数；不成对的尾巴键会被忽略。
//
// 本函数永不 panic、永不阻塞启动：内部 recover 兜底，写失败静默。
func StartupLog(tag string, kv ...any) {
	defer func() { _ = recover() }() // 打点绝不允许把启动流程带崩
	line := startupLogFormat(tag, kv...)
	if line == "" {
		return
	}
	startupLogAppend(line)
}

// startupLogPath 返回日志文件路径。
// QING_STARTUP_LOG 优先；否则 QING_CONFIG_DIR（隔离实例/单测，与 chooseConfigPath 同序）；
// 否则 %APPDATA%\qing\startup.log；两者都不可用时退回临时目录，保证仍有落点（不 panic）。
//
// 为什么要把 QING_CONFIG_DIR 排在 %APPDATA% 之前：
// 隔离实例（测试 / 多开调试）用 QING_CONFIG_DIR 指到临时目录，但此前本函数只认
// QING_STARTUP_LOG，于是打点会写进**真实**的 %APPDATA%\qing\startup.log ——
// 污染用户的启动日志、也让「这次启动是哪个实例」的排查失去依据。
// 真实用户不设 QING_CONFIG_DIR ⇒ 行为零变化。
func startupLogPath() string {
	if p := strings.TrimSpace(os.Getenv("QING_STARTUP_LOG")); p != "" {
		return p
	}
	if td := strings.TrimSpace(os.Getenv("QING_CONFIG_DIR")); td != "" {
		return filepath.Join(td, "startup.log")
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "qing", "startup.log")
	}
	return filepath.Join(os.TempDir(), "qing-startup.log")
}

// startupLogFormat 拼装一行（毫秒时间戳 + pid + TAG + 交替的 k=v）。
// 行内出现的换行/回车一律替换为空格，保证「一行一条」便于解析。
func startupLogFormat(tag string, kv ...any) string {
	var b strings.Builder
	b.WriteString(time.Now().Format("2006-01-02T15:04:05.000"))
	b.WriteByte(' ')
	fmt.Fprintf(&b, "%d", os.Getpid())
	b.WriteByte(' ')
	b.WriteString(tag)
	for i := 0; i+1 < len(kv); i += 2 {
		b.WriteByte(' ')
		fmt.Fprintf(&b, "%v=%v", kv[i], kv[i+1])
	}
	s := b.String()
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}

// startupLogAppend 追加一行，并把文件自限长到最近 startupLogMaxLines 行
// （追加前若已满，先截断到最近 startupLogMaxLines-1 行）。
// 全程持锁；任何文件错误都静默返回。
func startupLogAppend(line string) {
	startupLogMu.Lock()
	defer startupLogMu.Unlock()

	path := startupLogPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}

	existing, _ := os.ReadFile(path)
	body := strings.TrimSuffix(string(existing), "\n")
	var lines []string
	if body != "" {
		lines = strings.Split(body, "\n")
	}
	if len(lines) >= startupLogMaxLines {
		lines = lines[len(lines)-(startupLogMaxLines-1):]
	}
	lines = append(lines, line)
	_ = os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// ---- 启动回调（壳层注入；目前用于「页面首帧」回调撤掉原生启动画面）----

var (
	bootHookMu sync.Mutex
	bootHook   func(tag string, marks map[string]float64)
)

// SetBootHook 注册「收到前端 /api/boot-mark」时的回调（宿主在 Navigate 之前调用一次）。
func SetBootHook(fn func(tag string, marks map[string]float64)) {
	bootHookMu.Lock()
	bootHook = fn
	bootHookMu.Unlock()
}

// fireBootHook 触发上面的回调（无回调时不做任何事）。
func fireBootHook(tag string, marks map[string]float64) {
	bootHookMu.Lock()
	fn := bootHook
	bootHookMu.Unlock()
	if fn != nil {
		fn(tag, marks)
	}
}
