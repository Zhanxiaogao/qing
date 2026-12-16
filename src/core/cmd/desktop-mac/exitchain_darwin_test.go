//go:build darwin

package main

// 退出链状态机（mac-parity 工单 #12）的行为测试。
//
// 与 Windows 壳退出链（notes/10-windows-shell.md §6）的对应关系：
// Windows: WM_CLOSE 拦截 → 300ms 遮罩 → Eval __qingFlushHistory（前端落盘）
// → winFinishClose → 二次 WM_CLOSE 放行 → 级联 → Run 返回 → api.Shutdown
// （20s 兜底：握手无响应也放行退出）
// mac: WindowClosing 拦截（ev.Cancel）→ 服务端权威 flush（20s 硬超时兜底，
// 前端握手降为尽力而为，spec 定板）→ mgr.FinishClose 级联 → app.Quit
// → Run 返回 → api.Shutdown（系统代理还原链不变）。
//
// 测试只经公开行为观察：事件序列（logEvent seam 记录）、cascade/quit 调用次数与
// 相对顺序、Begin 幂等性、Phase 迁移。不窥探内部字段。

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// chainRecorder 记录退出链的全部外部可观测事件（顺序敏感）。
type chainRecorder struct {
	mu     sync.Mutex
	events []string
}

func (r *chainRecorder) log(name string, kv ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, name)
}

func (r *chainRecorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.events))
	copy(out, r.events)
	return out
}

func (r *chainRecorder) contains(name string) bool {
	for _, e := range r.snapshot() {
		if e == name {
			return true
		}
	}
	return false
}

// noopFlush 是「落盘立即成功」的 seam。
func noopFlush() <-chan exitFlushResult {
	ch := make(chan exitFlushResult, 1)
	ch <- exitFlushResult{added: 1}
	return ch
}

// newTestChain 构造状态机；startFlush 为 nil 时用 noopFlush。flushWait 覆盖默认
// 20s（测试缩等待）。cascade/quit 用静默假件——事件序列全部来自状态机自身的
// logEvent（cascade/quit 事件在调用各 seam 之前打出，序列即真实顺序）。
func newTestChain(rec *chainRecorder, flushWait time.Duration, startFlush func() <-chan exitFlushResult) *exitChain {
	if startFlush == nil {
		startFlush = noopFlush
	}
	c := newExitChain(startFlush, func() {}, func() {}, rec.log)
	c.flushWait = flushWait
	return c
}

// callCounter 供断言 cascade/quit 只被调一次（幂等/单次执行）。
type callCounter struct {
	mu    sync.Mutex
	calls map[string]int
}

func newCallCounter() *callCounter { return &callCounter{calls: map[string]int{}} }

func (c *callCounter) mark(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls[name]++
}

func (c *callCounter) count(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls[name]
}

// waitUntil 轮询等待条件成立（退出链异步推进，测试不能假设瞬时完成）。
func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("等待超时: %s", what)
}

func TestExitChainFlushDoneThenCascadeThenQuit(t *testing.T) {
	rec := &chainRecorder{}
	c := newTestChain(rec, time.Second, nil)

	if !c.Begin() {
		t.Fatal("首次 Begin() 应启动退出链")
	}
	if got := c.Phase(); got != exitFlushing {
		t.Errorf("Begin 后 phase = %v, want exitFlushing", got)
	}

	// 完整序列：flush 完成 → 级联 → 退出；相对顺序固定。
	waitUntil(t, "退出链走到 quit", func() bool { return rec.contains("quit") })
	want := []string{"chain-begin", "flush-done", "cascade", "quit"}
	got := rec.snapshot()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("事件序列 = %v, want %v", got, want)
	}
	if got := c.Phase(); got != exitQuitting {
		t.Errorf("收尾 phase = %v, want exitQuitting", got)
	}
}

func TestExitChainFlushFallbackAfterDeadline(t *testing.T) {
	rec := &chainRecorder{}
	// 落盘永不返回：等价「握手无响应」（渲染进程死掉 / 磁盘卡死），20s 兜底
	// （测试用 30ms 缩短等待）必须仍级联并退出。
	c := newTestChain(rec, 30*time.Millisecond, func() <-chan exitFlushResult {
		ch := make(chan exitFlushResult) // 不缓冲、不发结果
		return ch
	})

	c.Begin()
	waitUntil(t, "兜底路径走到 quit", func() bool { return rec.contains("quit") })

	if !rec.contains("flush-fallback") {
		t.Errorf("事件序列缺 flush-fallback（20s 兜底未触发）: %v", rec.snapshot())
	}
	want := []string{"chain-begin", "flush-fallback", "cascade", "quit"}
	if got := rec.snapshot(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("事件序列 = %v, want %v", got, want)
	}
}

func TestExitChainBeginIsSingleRun(t *testing.T) {
	rec := &chainRecorder{}
	c := newTestChain(rec, time.Second, nil)

	if !c.Begin() {
		t.Fatal("首次 Begin() 应启动退出链")
	}
	for i := 0; i < 3; i++ {
		if c.Begin() {
			t.Error("重复 Begin() 必须返回 false（主窗红绿灯与 SIGTERM 并发进入同一条链）")
		}
	}
	waitUntil(t, "退出链收尾", func() bool { return rec.contains("quit") })
	if c.Begin() {
		t.Error("收尾后再 Begin() 仍必须返回 false（应用正在退出）")
	}
	// 并发进入也只跑一条链：cascade/quit 各恰好一次。
	nCascade, nQuit := 0, 0
	for _, e := range rec.snapshot() {
		switch e {
		case "cascade":
			nCascade++
		case "quit":
			nQuit++
		}
	}
	if nCascade != 1 || nQuit != 1 {
		t.Errorf("cascade=%d quit=%d, want 各 1 次（单次执行）", nCascade, nQuit)
	}
}

func TestExitChainQuitEvenIfCascadePanics(t *testing.T) {
	rec := &chainRecorder{}
	quitCalls := newCallCounter()
	c := newExitChain(
		noopFlush,
		func() { panic("级联炸了（防御路径：链崩了也必须退出）") },
		func() { quitCalls.mark("quit") },
		rec.log,
	)
	c.Begin()
	waitUntil(t, "panic 后仍退出", func() bool { return quitCalls.count("quit") == 1 })
	if !rec.contains("chain-panic") {
		t.Errorf("事件序列缺 chain-panic: %v", rec.snapshot())
	}
	if n := quitCalls.count("quit"); n != 1 {
		t.Errorf("quit 调用次数 = %d, want 1", n)
	}
}

func TestExitChainFlushFailureStillQuits(t *testing.T) {
	rec := &chainRecorder{}
	c := newTestChain(rec, time.Second, func() <-chan exitFlushResult {
		ch := make(chan exitFlushResult, 1)
		ch <- exitFlushResult{err: fmt.Errorf("磁盘不可用")}
		return ch
	})
	c.Begin()
	waitUntil(t, "flush 失败仍退出", func() bool { return rec.contains("quit") })
	if !rec.contains("flush-fail") {
		t.Errorf("事件序列缺 flush-fail: %v", rec.snapshot())
	}
	want := []string{"chain-begin", "flush-fail", "cascade", "quit"}
	if got := rec.snapshot(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("事件序列 = %v, want %v", got, want)
	}
}

func TestExitChainFlushWaitDefaultIs20s(t *testing.T) {
	// 与 Windows 壳兜底一致的 20s：握手窗口的契约值（AC 明确要求 20s 兜底路径）。
	c := newExitChain(noopFlush, func() {}, func() {}, nil)
	if c.flushWait != exitFlushWait {
		t.Errorf("默认 flushWait = %v, want %v", c.flushWait, exitFlushWait)
	}
	if exitFlushWait != 20*time.Second {
		t.Errorf("exitFlushWait = %v, want 20s（与 Windows 兜底一致）", exitFlushWait)
	}
}

// ————— 应用级终止闸门（shouldQuit，工单 #39） —————
//
// AppKit 的 applicationShouldTerminate:（Cmd+Q / Dock 退出 / AppleScript quit / 注销
// 关机）经 Options.ShouldQuit 进到这里。契约：返回 true = 终止进程，false = 取消
// 这次终止。退出链空闲时必须先落盘、落完才放行——不设闸门时 AppKit 直接终止，
// 最近一个自动保存周期内的会话随进程消失（#35 真机冒烟发现）。

func TestExitChainAppQuitFlushesBeforeAllowingTerminate(t *testing.T) {
	rec := &chainRecorder{}
	calls := newCallCounter()
	c := newExitChain(
		func() <-chan exitFlushResult { calls.mark("flush"); return noopFlush() },
		func() { calls.mark("cascade") },
		func() { calls.mark("quit") },
		rec.log,
	)

	if !c.shouldQuit() {
		t.Fatal("落盘完成后必须放行（返回 false = 取消这次 Cmd+Q/注销）")
	}
	if n := calls.count("flush"); n != 1 {
		t.Errorf("落盘调用次数 = %d, want 1（应用级终止也落盘）", n)
	}
	// 应用级终止由 AppKit 自己拆窗退出：不跑级联、不调 quit。quit seam 的
	// app.Quit 若在 applicationShouldTerminate: 里重入 terminate，外层还没跑
	// cleanup 进程就退出，OnShutdown（系统代理还原链）被跳过。
	if nc, nq := calls.count("cascade"), calls.count("quit"); nc != 0 || nq != 0 {
		t.Errorf("cascade=%d quit=%d, want 均 0（拆窗与退出由 AppKit 完成）", nc, nq)
	}
	want := []string{"app-quit-flush", "flush-done"}
	if got := rec.snapshot(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("事件序列 = %v, want %v", got, want)
	}
	if got := c.Phase(); got != exitQuitting {
		t.Errorf("放行后 phase = %v, want exitQuitting", got)
	}
	// 单次执行：此后再来的终止请求一律放行、不再落第二次盘；红绿灯/信号也进不来。
	if !c.shouldQuit() {
		t.Error("已放行后的终止请求必须继续放行")
	}
	if n := calls.count("flush"); n != 1 {
		t.Errorf("重复终止请求又落了一次盘：flush 调用次数 = %d, want 1", n)
	}
	if c.Begin() {
		t.Error("闸门放行后 Begin 仍必须返回 false（单次执行）")
	}
}

func TestExitChainAppQuitWaitsForFlush(t *testing.T) {
	// 落盘迟迟不返回时闸门必须等：放行早于落盘完成就是 #39 的现象（数据丢失）。
	release := make(chan struct{})
	started := make(chan struct{})
	c := newExitChain(func() <-chan exitFlushResult {
		close(started)
		ch := make(chan exitFlushResult, 1)
		go func() {
			<-release
			ch <- exitFlushResult{added: 2}
		}()
		return ch
	}, func() {}, func() {}, nil)

	answered := make(chan bool, 1)
	go func() { answered <- c.shouldQuit() }()
	<-started
	select {
	case allowed := <-answered:
		t.Fatalf("落盘未完成就答复了（放行=%v）", allowed)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	select {
	case allowed := <-answered:
		if !allowed {
			t.Error("落盘完成后必须放行")
		}
	case <-time.After(time.Second):
		t.Fatal("落盘完成后闸门仍未答复")
	}
}

func TestExitChainAppQuitFlushHangsFallsBackAndAllows(t *testing.T) {
	rec := &chainRecorder{}
	// 落盘永不返回（磁盘卡死）：flushWait 兜底后必须放行——本回调运行在
	// applicationShouldTerminate: 里，不答复应用就挂在「正在退出」。测试用 30ms
	// 缩短等待。
	c := newExitChain(func() <-chan exitFlushResult { return make(chan exitFlushResult) },
		func() {}, func() {}, rec.log)
	c.flushWait = 30 * time.Millisecond

	if !c.shouldQuit() {
		t.Fatal("兜底超时后必须放行（回绝 = 应用挂在 applicationShouldTerminate: 里）")
	}
	want := []string{"app-quit-flush", "flush-fallback"}
	if got := rec.snapshot(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("事件序列 = %v, want %v", got, want)
	}
}

func TestExitChainAppQuitFlushFailureStillAllows(t *testing.T) {
	rec := &chainRecorder{}
	c := newExitChain(func() <-chan exitFlushResult {
		ch := make(chan exitFlushResult, 1)
		ch <- exitFlushResult{err: fmt.Errorf("磁盘不可用")}
		return ch
	}, func() {}, func() {}, rec.log)

	if !c.shouldQuit() {
		t.Fatal("落盘失败也必须放行（最近一次抓包由前端 30s 自动保存兜底，退出不得挂死）")
	}
	want := []string{"app-quit-flush", "flush-fail"}
	if got := rec.snapshot(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("事件序列 = %v, want %v", got, want)
	}
}

func TestExitChainAppQuitFlushPanicStillAllows(t *testing.T) {
	rec := &chainRecorder{}
	c := newExitChain(func() <-chan exitFlushResult { panic("落盘 seam 炸了") },
		func() {}, func() {}, rec.log)

	if !c.shouldQuit() {
		t.Fatal("落盘阶段 panic 也必须放行（panic 冒出 applicationShouldTerminate: 或改为回绝都会卡死退出）")
	}
	if !rec.contains("chain-panic") {
		t.Errorf("事件序列缺 chain-panic: %v", rec.snapshot())
	}
	if got := c.Phase(); got != exitQuitting {
		t.Errorf("放行后 phase = %v, want exitQuitting", got)
	}
}

func TestExitChainAppQuitDuringInFlightChainDefersToChain(t *testing.T) {
	// 红绿灯（或 SIGTERM）已经启动退出链、正在落盘：此刻的 Cmd+Q 回绝，退出交给
	// 退出链——它落完盘会自己 app.Quit，届时经闸门放行。放行则进程在落盘完成前
	// 被终止。
	rec := &chainRecorder{}
	release := make(chan struct{})
	started := make(chan struct{})
	flushes := newCallCounter()
	quits := newCallCounter()
	c := newExitChain(func() <-chan exitFlushResult {
		flushes.mark("flush")
		close(started)
		ch := make(chan exitFlushResult, 1)
		go func() {
			<-release
			ch <- exitFlushResult{added: 2}
		}()
		return ch
	}, func() {}, func() { quits.mark("quit") }, rec.log)

	if !c.Begin() {
		t.Fatal("首次 Begin() 应启动退出链")
	}
	<-started // 等退出链真正进入落盘阶段，此刻的终止请求才是「链在途」
	if c.shouldQuit() {
		t.Error("退出链落盘中必须回绝终止请求（放行 = 进程在落盘完成前被终止）")
	}
	if n := flushes.count("flush"); n != 1 {
		t.Errorf("flush 调用次数 = %d, want 1（闸门不得另起一次落盘）", n)
	}
	want := []string{"chain-begin", "app-quit-defer"}
	if got := rec.snapshot(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("事件序列 = %v, want %v", got, want)
	}

	close(release)
	waitUntil(t, "退出链收尾", func() bool { return quits.count("quit") == 1 })
	want = []string{"chain-begin", "app-quit-defer", "flush-done", "cascade", "quit"}
	if got := rec.snapshot(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("事件序列 = %v, want %v", got, want)
	}
}

func TestExitChainAppQuitLetsChainOwnQuitThrough(t *testing.T) {
	// 退出链的 quit seam 调 app.Quit → [NSApp terminate:] → applicationShouldTerminate:
	// → 闸门。此刻必须放行，否则每次红绿灯关闭 / SIGTERM 都卡在 app.Quit。panic
	// 兜底路径（链崩了也必须退出）同样要能过闸。
	cases := []struct {
		name    string
		flush   func() <-chan exitFlushResult
		cascade func()
	}{
		{"normal", noopFlush, func() {}},
		{"cascade panics", noopFlush, func() { panic("级联炸了") }},
		{"flush panics", func() <-chan exitFlushResult { panic("落盘 seam 炸了") }, func() {}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			quitDone := make(chan struct{})
			var c *exitChain
			c = newExitChain(tc.flush, tc.cascade, func() {
				defer close(quitDone)
				if !c.shouldQuit() {
					t.Error("退出链自己的 app.Quit 被闸门回绝（应用会挂在半退出）")
				}
			}, nil)
			c.Begin()
			select {
			case <-quitDone:
			case <-time.After(2 * time.Second):
				t.Fatal("退出链没有走到 quit seam")
			}
		})
	}
}

// ————— quit seam 兜底（exitQuitAdapter，工单 #40） —————
//
// 启动头几毫秒内收到 SIGTERM 时，Wails a.impl 尚未就绪，app.Quit() 空操作直接
// 返回。exitQuitAdapter 在 appQuit 返回后打 quit-fallback 点、补跑 api.Shutdown
// 并 os.Exit(0)，避免进程留在「日志说已退出但应用继续运行且不再响应信号」的状态。

func TestExitQuitFallbackRunsShutdownAndExitWhenAppQuitReturns(t *testing.T) {
	rec := &chainRecorder{}
	var stepMu sync.Mutex
	var steps []string
	recordStep := func(s string) {
		stepMu.Lock()
		steps = append(steps, s)
		stepMu.Unlock()
	}

	exitCh := make(chan int, 1)
	quitFn := exitQuitAdapter(
		func() { recordStep("markExiting") },
		func() { recordStep("appQuit") }, // 模拟 Wails a.impl == nil 空操作返回
		func() { recordStep("shutdown") },
		func(code int) {
			recordStep("exit")
			exitCh <- code
		},
		func(name string, kv ...any) {
			recordStep("log:" + name)
			rec.log(name, kv...)
		},
	)

	c := newExitChain(noopFlush, func() {}, quitFn, rec.log)
	if !c.Begin() {
		t.Fatal("首次 Begin() 应启动退出链")
	}

	select {
	case code := <-exitCh:
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("appQuit 空操作返回后未触发兜底 exit(0)")
	}

	wantEvents := []string{"chain-begin", "flush-done", "cascade", "quit", "quit-fallback"}
	if got := rec.snapshot(); fmt.Sprint(got) != fmt.Sprint(wantEvents) {
		t.Errorf("事件序列 = %v, want %v", got, wantEvents)
	}

	stepMu.Lock()
	gotSteps := append([]string(nil), steps...)
	stepMu.Unlock()
	wantSteps := []string{"markExiting", "appQuit", "log:quit-fallback", "shutdown", "exit"}
	if fmt.Sprint(gotSteps) != fmt.Sprint(wantSteps) {
		t.Errorf("兜底调用顺序 = %v, want %v", gotSteps, wantSteps)
	}
}

func TestExitQuitFallbackNotTriggeredWhenAppQuitBlocks(t *testing.T) {
	rec := &chainRecorder{}
	calls := newCallCounter()
	quitEntered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan struct{})

	quitFn := exitQuitAdapter(
		func() { calls.mark("markExiting") },
		func() {
			calls.mark("appQuit")
			close(quitEntered)
			<-release
		},
		func() { calls.mark("shutdown") },
		func(int) { calls.mark("exit") },
		rec.log,
	)

	go func() {
		defer close(done)
		quitFn()
	}()

	select {
	case <-quitEntered:
	case <-time.After(time.Second):
		t.Fatal("appQuit 未被调用")
	}
	// 正常 darwin 路径下 appQuit 经 [NSApp terminate:] 直接退出、不会返回，不应触发兜底。
	time.Sleep(30 * time.Millisecond)
	if calls.count("markExiting") != 1 || calls.count("appQuit") != 1 {
		t.Errorf("markExiting=%d appQuit=%d, want 各 1 次",
			calls.count("markExiting"), calls.count("appQuit"))
	}
	if calls.count("shutdown") != 0 || calls.count("exit") != 0 {
		t.Errorf("appQuit 未返回时不应触发兜底: shutdown=%d exit=%d",
			calls.count("shutdown"), calls.count("exit"))
	}
	if rec.contains("quit-fallback") {
		t.Errorf("appQuit 未返回时不应打 quit-fallback: %v", rec.snapshot())
	}

	close(release)
	<-done
}

func TestExitQuitFallbackExitsEvenIfShutdownPanics(t *testing.T) {
	rec := &chainRecorder{}
	exitCh := make(chan int, 1)

	quitFn := exitQuitAdapter(
		func() {},
		func() {}, // 空操作返回
		func() { panic("shutdown 炸了") },
		func(code int) { exitCh <- code },
		rec.log,
	)

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		quitFn()
	}()

	if recovered == nil {
		t.Error("期望捕获到 shutdown 的 panic（测试场景本身）")
	}
	if !rec.contains("quit-fallback") {
		t.Errorf("事件序列缺 quit-fallback: %v", rec.snapshot())
	}
	select {
	case code := <-exitCh:
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	default:
		t.Error("shutdown panic 时仍必须通过 defer 调用 exit(0)")
	}
}
