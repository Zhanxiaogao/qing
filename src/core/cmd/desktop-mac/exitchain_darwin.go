//go:build darwin

package main

// exitchain_darwin.go 是 mac 壳的退出链状态机（mac-parity 工单 #12）。
//
// 与 Windows 壳退出链（cmd/desktop nativewindow_windows.go:1323-1394 +
// closeoverlay_windows.go，notes/10-windows-shell.md §6）的对应关系：
//
// Windows: WM_CLOSE 拦截（mainCloseShouldDefer）→ 300ms 遮罩（#bootMask
// 「正在退出…」）→ UI 线程 Eval __qingFlushHistory（前端 doSave 落盘）
// → winFinishClose → 二次 WM_CLOSE 放行 → 级联 force-close 全部子窗
// → w.Run 返回 → api.Shutdown；20s 兜底（mainCloseWaiting 期间
// 握手无响应也放行）。
//
// mac: 主窗 WindowClosing 拦截（ev.Cancel，winplatform_darwin.go）→ 本状态机
// 单次执行：服务端权威 flush（uisrv.FlushHistoryNow，20s 硬超时兜底）
// → mgr.FinishClose（winmgr 级联，#7 既有语义）→ app.Quit →
// AppKit terminate 的 cleanup 内跑 api.Shutdown（注册于 Options.
// OnShutdown；darwin 上 [NSApp terminate:] 直接 exit 进程、app.Run
// 不返回，系统代理还原链因此必须在 terminate 里执行）。
//
// 应用级终止（工单 #39）：Cmd+Q、Dock「退出」、AppleScript quit、注销/关机不触发
// 主窗的关闭事件，直接进 AppKit 的 applicationShouldTerminate:（Wails 把它接到
// Options.ShouldQuit）。这条入口不重跑上面的级联链——拆窗与退出由 AppKit 自己
// 完成——只在回调里同步做同一份服务端 flush，落盘后才放行（见 shouldQuit）。
// 退出链自己的 app.Quit 也经这个闸门：阶段到 quitting 即放行。
//
// 设计决策（路线 A「壳主导」，spec 定板依据）：spec 明确「历史库本就是 Go 权威
// 落盘，前端握手尽力而为；降级路径是在 Shutdown 里补一次服务端 flush」。mac 上
// 前端握手的两条触发途径都不可靠——
// 1. 壳 → 页面 Eval（Windows 用它调 __qingFlushHistory）：Wails 公开 ExecJS 以
// 「Wails runtime ready」消息为闸门，本壳前端是远程 origin，该消息不可靠
// （工单 #8 考证结论，桥注入因此走的是建窗 options.JS）；
// 2. Wails 事件 → 前端监听：前端一行不改是 spec 硬约束，前端没有也不会有
// 自定义事件监听。
// 故 mac 把 spec 的降级路径升格为主路径：落盘第一责任人 = 服务端 flush（在
// uisrv 进程内直调，不经 HTTP），前端 30s 自动保存 + doSave 兜底继续自然生效
// （beforeunload 等既有监听不动）。「300ms 遮罩」同为壳→页面通道（Windows 遮罩
// 本质是 UX），mac 一并退化：无遮罩，主窗在 flush 期间保持可见（与 Windows 的
// 遮罩期等价的等待窗口），数据安全不受影响。
//
// 线程约定：Begin 绝不阻塞、绝不同步触达 Wails/主线程（主窗钩子运行在事件
// 派发线程，同步调用会与 InvokeSync 死锁——winmgr 死锁约束同款）；整条链在独立
// goroutine 推进，cascade/quit 内部的主线程派发由 Wails InvokeSync 完成。
// 唯一的例外是 shouldQuit：它本来就运行在主线程（applicationShouldTerminate:
// 回调），只同步等服务端 flush——FlushHistoryNow 是纯 Go 文件写入，不触达
// Wails，等它不存在死锁面。

import (
	"fmt"
	"sync"
	"time"

	"qing/core/internal/uisrv"
)

// exitFlushWait 是落盘握手等待上限：与 Windows 壳 mainCloseShouldDefer 的 20s
// 兜底一致（AC 明确要求 20s 兜底路径）。超时后照常退出（级联链继续级联 + quit，
// 应用级终止闸门直接放行），未完成的落盘 goroutine 不取消——尽力而为，进程存活
// 期间还能写多少算多少（Windows 兜底同款语义：保存中途被兜底放行时同样不回滚
// 已写的部分）。
const exitFlushWait = 20 * time.Second

// exitPhase 是退出链的阶段：idle → flushing（落盘握手窗口）→ quitting（级联 +
// 退出）。单次执行：进入 flushing 后 Begin 一律拒绝（主窗红绿灯与 SIGTERM 并发
// 进入同一条链），终态 quitting 不再迁移。应用级终止闸门（shouldQuit）共用同一
// 组阶段：flushing 期间回绝终止请求，quitting 起放行。
type exitPhase int32

const (
	exitIdle exitPhase = iota
	exitFlushing
	exitQuitting
)

// exitFlushResult 是服务端 flush 的结果载荷（uisrv.FlushHistoryNow 的适配产物）。
type exitFlushResult struct {
	added   int
	updated int
	skipped int
	err     error
}

// exitChain 是退出链状态机。依赖全部经 seam 注入（构造参数），测试用假件驱动
// flush-done / flush-fallback / flush-fail / panic 各路径。
type exitChain struct {
	mu    sync.Mutex
	phase exitPhase

	// startFlush 启动一次服务端权威落盘，立即返回结果 channel（落盘异步进行）。
	// 生产实现见 main.go 的 exitFlushAdapter（uisrv.FlushHistoryNow）。
	startFlush func() <-chan exitFlushResult
	// cascade 级联关闭全部子窗（mgr.FinishClose，幂等）。
	cascade func()
	// quit 结束应用事件循环（app.Quit）；api.Shutdown 由 Options.OnShutdown 在
	// terminate 的 cleanup 内执行（darwin 上 Run 不返回，见 main.go 注释）。
	quit func()
	// flushWait 落盘握手等待上限（默认 exitFlushWait = 20s）。
	flushWait time.Duration
	// logEvent 关闭链路打点（StartupLog("close","ev",...) 适配；nil = 不打点）。
	logEvent func(name string, kv ...any)
	// after 定时器 seam（兜底迁移测试用；默认 time.After）。
	after func(d time.Duration) <-chan time.Time
}

// newExitChain 构造退出链。startFlush/cascade/quit 必填；logEvent 可 nil（不打点）。
func newExitChain(
	startFlush func() <-chan exitFlushResult,
	cascade func(),
	quit func(),
	logEvent func(name string, kv ...any),
) *exitChain {
	if logEvent == nil {
		logEvent = func(string, ...any) {}
	}
	return &exitChain{
		startFlush: startFlush,
		cascade:    cascade,
		quit:       quit,
		flushWait:  exitFlushWait,
		logEvent:   logEvent,
		after:      time.After,
	}
}

// Begin 启动退出链（幂等）：只有 idle 状态的首次调用会真正启动并返回 true；
// 其余调用（无论并发还是收尾后重入）返回 false。主窗红绿灯钩子与 SIGINT/SIGTERM
// 处理都从这里进入，两条入口天然收敛到同一条链。
func (c *exitChain) Begin() bool {
	if !c.enter() {
		return false
	}
	c.logEvent("chain-begin")
	go c.run()
	return true
}

// enter 是退出链的单次执行入口：仅当阶段为 idle 时迁到 flushing 并返回 true，
// 否则（已有一次执行在手，或已到终态）返回 false。Begin 与应用级终止闸门
// shouldQuit 共用它，几条入口因此只会落盘一次。
func (c *exitChain) enter() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phase != exitIdle {
		return false
	}
	c.phase = exitFlushing
	return true
}

// shouldQuit 是应用级终止闸门（Wails Options.ShouldQuit 的适配，工单 #39）。
// AppKit 的 applicationShouldTerminate: 把 Cmd+Q、Dock「退出」、AppleScript quit、
// 注销/关机，连同退出链自己的 app.Quit，全部汇到这里；返回 true 才终止进程，
// 返回 false = 取消这次终止。
//
// 退出链空闲时，在这里**同步**落盘、落完再放行，而不是像 Begin 那样异步推进：
//   - 终止请求必须一次答复。回绝之后 Cmd+Q 还能由退出链事后补一次 app.Quit，
//     注销/关机却会被系统直接取消——用户点了关机，机器退回桌面。
//   - 落盘（uisrv.FlushHistoryNow）是纯 Go 文件写入，不触达主线程；本回调就
//     运行在主线程，等它完成（flushWait 兜底）再放行即可。
//   - 这里不跑级联与 quit：级联要 InvokeSync 回主线程（死锁）；而放行后 AppKit
//     自己拆全部窗口，cleanup 内 OnShutdown 照常跑 api.Shutdown。
//
// 已有一次执行在手时把退出交给它：flushing 回绝本次请求（退出链落完盘会自己
// 退出），quitting 放行（退出链的 quit seam 正在 app.Quit）。
func (c *exitChain) shouldQuit() (quit bool) {
	if !c.enter() {
		quitting := c.Phase() == exitQuitting
		if !quitting {
			c.logEvent("app-quit-defer")
		}
		return quitting
	}
	// recover 兜底：本函数运行在 applicationShouldTerminate: 里，落盘阶段炸了
	// 也必须答复「放行」——把 panic 放出去或改成回绝，应用都会挂在半退出状态。
	// 结果用具名返回值：recover 之后函数体里的 return true 不会再执行，未具名时
	// 会带着零值（false = 回绝）返回。
	defer func() {
		if r := recover(); r != nil {
			c.logEvent("chain-panic", "err", fmt.Sprint(r))
			c.setQuitting()
			quit = true
		}
	}()
	c.logEvent("app-quit-flush")
	c.flushStep()
	return true
}

// Phase 返回当前阶段（测试与观测用）。
func (c *exitChain) Phase() exitPhase {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.phase
}

// setQuitting 迁到终态 quitting：此后应用级终止闸门一律放行。
func (c *exitChain) setQuitting() {
	c.mu.Lock()
	c.phase = exitQuitting
	c.mu.Unlock()
}

// run 推进整条链：flush（或 20s 兜底）→ 级联 → 退出。
// recover 兜底保证链上任何一环 panic 都不会把应用挂在半退出状态（quit 必达）；
// 兜底路径先迁到 quitting 再 quit——应用级终止闸门才会放行 quit seam 的 app.Quit。
func (c *exitChain) run() {
	defer func() {
		if r := recover(); r != nil {
			c.logEvent("chain-panic", "err", fmt.Sprint(r))
			c.setQuitting()
			c.quit()
		}
	}()

	c.flushStep()
	c.logEvent("cascade")
	c.cascade()
	c.logEvent("quit")
	c.quit()
}

// flushStep 是落盘阶段：等服务端 flush 完成、失败或 flushWait 兜底，三种结果都
// 打点，并迁到 quitting——落盘不是退出的前置条件。
func (c *exitChain) flushStep() {
	t0 := time.Now()
	resCh := c.startFlush()
	var res exitFlushResult
	fallback := false
	select {
	case res = <-resCh:
	case <-c.after(c.flushWait):
		fallback = true
	}

	switch {
	case fallback:
		// 20s 兜底（Windows mainCloseShouldDefer 的 fallback-20s 等价物）：
		// 握手无响应也放行退出。落盘协程不取消，见 exitFlushWait 注释。
		c.logEvent("flush-fallback", "wait-ms", c.flushWait.Milliseconds())
	case res.err != nil:
		// 落盘失败：最近一次抓包由前端 30s 自动保存兜底，退出链不得挂死。
		c.logEvent("flush-fail", "err", res.err.Error(), "ms", time.Since(t0).Milliseconds())
	default:
		c.logEvent("flush-done", "added", res.added, "upd", res.updated,
			"skip", res.skipped, "ms", time.Since(t0).Milliseconds())
	}

	c.setQuitting()
}

// exitFlushFlushReason 是服务端权威落盘的批次说明（与前端 doSave 的 reason 字面
// 量一致，历史面板里这批数据「怎么来的」显示同文案）。
const exitFlushFlushReason = "退出应用时自动保存"

// exitFlushAdapter 把 uisrv 的服务端权威落盘（FlushHistoryNow）适配成退出链的
// flush seam：异步启动落盘、立即返回结果 channel（带缓冲 1：兜底路径放弃等待后
// 落盘 goroutine 仍能完成并发送结果，不阻塞、不泄漏）。
func exitFlushAdapter(api *uisrv.Server) func() <-chan exitFlushResult {
	return func() <-chan exitFlushResult {
		ch := make(chan exitFlushResult, 1)
		go func() {
			res, err := api.FlushHistoryNow(exitFlushFlushReason)
			r := exitFlushResult{err: err}
			if res != nil {
				r.added, r.updated, r.skipped = res.Added, res.Updated, res.Skipped
			}
			ch <- r
		}()
		return ch
	}
}

// exitQuitAdapter 构造退出链的 quit seam，带「app.Quit 空操作返回」兜底（工单 #40）：
// darwin 上正常情况下 [NSApp terminate:] 直接 exit 进程，app.Quit 不会返回；
// 只有在启动头几毫秒、Wails a.impl 尚未在 app.Run 里赋值时，app.Quit 才是空操作
// 并立即返回。一旦返回，OnShutdown 不会执行且主线程会继续跑起事件循环、进程不再
// 响应后续信号——因此由本兜底路径打点 close ev=quit-fallback、补跑 api.Shutdown
// （幂等：停抓包 + 还原系统代理 + 落盘配置）并 os.Exit(0)。
//
// defer 调用 exit(0) 保证即使 shutdown 内部意外 panic，进程仍直接退出而不会冒出
// 到 exitChain.run 的 recover 再次触发 quit。
func exitQuitAdapter(
	markExiting func(),
	appQuit func(),
	shutdown func(),
	exit func(int),
	logEvent func(name string, kv ...any),
) func() {
	if logEvent == nil {
		logEvent = func(string, ...any) {}
	}
	return func() {
		if markExiting != nil {
			markExiting()
		}
		if appQuit != nil {
			appQuit()
		}
		// 正常路径在 darwin 上由 [NSApp terminate:] 直接结束进程，不会执行到这里；
		// 能返回即说明 appQuit 为空操作、进程未退成。
		logEvent("quit-fallback")
		defer func() {
			if exit != nil {
				exit(0)
			}
		}()
		if shutdown != nil {
			shutdown()
		}
	}
}
