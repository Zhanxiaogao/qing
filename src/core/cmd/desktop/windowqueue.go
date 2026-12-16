//go:build windows

package main

// 子窗口「打开 / 关闭」路径上三块必须离开当前消息栈的状态机。
//
// 为什么单独成文件：这三块逻辑（创建串行化、Eval 排队、关闭确认去重与超时）
// 都不碰 WebView2/CGO，放这里才能单测；壳层只负责把结果投递回 UI 线程。
//
// 共同约束（死锁根因）：在 WndProc 栈内（WM_CLOSE / WM_SIZE）或 Bind 回调栈内
// （WebMessageReceived）做同步的跨窗口 COM/Win32 UI 操作，会与 WebView2 自己的
// 消息泵互等 —— 轻则脚本不执行，重则关窗卡死。

import "sync"

// ---------- 子窗创建串行队列 ----------
//
// 现象：两个窗口同时创建时，webview.New(false) 会在 UI 线程里嵌套跑各自的
// 消息泵，交叉执行会互相踩 WebView2 的控件初始化（句柄错乱 / 白屏 / 卡死）。
// 规则：同一时刻只允许一个创建任务在 UI 线程执行，其余 FIFO 排队；
// 同一 key 在排队/执行期间重复请求直接忽略（保持原有的同 key 去重语义）。

type createJob struct {
	key      any
	run      func()
	dispatch func(func()) // 把任务送回 UI 线程；nil = 同线程直接执行（单测）
}

type createQueue struct {
	mu       sync.Mutex
	running  bool
	reserved map[any]struct{}
	fifo     []createJob
}

func newCreateQueue() *createQueue {
	return &createQueue{reserved: map[any]struct{}{}}
}

// reserve 占位：同一 key 已在排队/执行中则返回 false。
func (q *createQueue) reserve(key any) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, ok := q.reserved[key]; ok {
		return false
	}
	q.reserved[key] = struct{}{}
	return true
}

// push 排入一个创建任务。调用前必须 reserve 成功。
func (q *createQueue) push(key any, run func(), dispatch func(func())) {
	job := createJob{key: key, run: run, dispatch: dispatch}
	q.mu.Lock()
	if q.running {
		q.fifo = append(q.fifo, job)
		q.mu.Unlock()
		return
	}
	q.running = true
	q.mu.Unlock()
	q.schedule(job)
}

func (q *createQueue) schedule(job createJob) {
	if job.dispatch == nil {
		q.execute(job)
		return
	}
	job.dispatch(func() { q.execute(job) })
}

// execute 执行任务并保证释放占位：成功、失败、panic 都要放行下一条，
// 否则一个创建失败就把整个队列永久卡死。
func (q *createQueue) execute(job createJob) {
	defer q.finish(job.key)
	job.run()
}

// finish 释放 key 并调度队列里的下一条。
func (q *createQueue) finish(key any) {
	q.mu.Lock()
	delete(q.reserved, key)
	q.running = false
	var next createJob
	hasNext := false
	if len(q.fifo) > 0 {
		next = q.fifo[0]
		q.fifo = q.fifo[1:]
		q.running = true
		hasNext = true
	}
	q.mu.Unlock()
	if hasNext {
		// 用下一任务自己的调度器（同一进程内是同一个 UI 线程）。
		q.schedule(next)
	}
}

// release 放弃一个已占位但不会执行的任务（没有可用的 UI 线程调度器时）。
func (q *createQueue) release(key any) {
	q.mu.Lock()
	delete(q.reserved, key)
	q.mu.Unlock()
}

// ---------- 按窗口排队的 Eval ----------
//
// 为什么不能直接 Eval：WndProc（WM_SIZE / WM_CLOSE）与 Bind 回调里同步 Eval
// 会在 WebView2 正在处理消息的栈上重入 COM。这里只把脚本文本挂到目标 hwnd
// 名下，由壳层投递 wmEvalPending，回到 UI 线程的消息循环里再执行。

type evalQueue struct {
	mu      sync.Mutex
	pending map[uintptr][]string
}

func newEvalQueue() *evalQueue {
	return &evalQueue{pending: map[uintptr][]string{}}
}

func (q *evalQueue) push(hwnd uintptr, js string) {
	if hwnd == 0 || js == "" {
		return
	}
	q.mu.Lock()
	q.pending[hwnd] = append(q.pending[hwnd], js)
	q.mu.Unlock()
}

// drain 取走该窗口当前排队的全部脚本（保持入队顺序）。
func (q *evalQueue) drain(hwnd uintptr) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	js := q.pending[hwnd]
	delete(q.pending, hwnd)
	return js
}

// drop 丢弃该窗口的残留脚本：窗口已销毁，消息投不进去，留着只会泄漏内存。
func (q *evalQueue) drop(hwnd uintptr) {
	q.mu.Lock()
	delete(q.pending, hwnd)
	q.mu.Unlock()
}

// ---------- 子窗口关闭确认（脏数据握手）状态机 ----------
//
// 流程：WM_CLOSE → 投递 wmChildCloseConfirm → 页面确认后调 winFinishClose
// → nativeFinishClose 标记 approved 并重新投递 WM_CLOSE → 放行。
// 页面卡死或没注册钩子时必须有超时兜底，否则用户点了关闭却永远关不掉。
//
// pending 记「已投递、正在等前端响应」，prompting 记「前端已弹出确认框，正在等用户决定」：
// · 重复 WM_CLOSE 不再投递第二个确认框；
// · 只有 pending 且未进入 prompting 时才允许超时兜底，避免用户看弹窗或点取消后被 5s 定时器强杀；
// · 前端回电或取消后立刻撤销等待态，避免下一轮关闭被挡住。

type closeConfirmState struct {
	mu         sync.Mutex
	registered map[uintptr]bool // 需要前端脏确认的子窗口
	approved   map[uintptr]bool // 前端已放行（一次性，取走即失效）
	pending    map[uintptr]bool // 已投递确认、等前端响应
	prompting  map[uintptr]bool // 前端已打开确认框，等待用户选择
}

func newCloseConfirmState() *closeConfirmState {
	return &closeConfirmState{
		registered: map[uintptr]bool{},
		approved:   map[uintptr]bool{},
		pending:    map[uintptr]bool{},
		prompting:  map[uintptr]bool{},
	}
}

func (s *closeConfirmState) mark(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	s.mu.Lock()
	s.registered[hwnd] = true
	delete(s.approved, hwnd)
	delete(s.pending, hwnd)
	delete(s.prompting, hwnd)
	s.mu.Unlock()
}

func (s *closeConfirmState) unmark(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	s.mu.Lock()
	delete(s.registered, hwnd)
	delete(s.approved, hwnd)
	delete(s.pending, hwnd)
	delete(s.prompting, hwnd)
	s.mu.Unlock()
}

// begin 决定本次 WM_CLOSE 是否拦截：wait=true 拦截；post=true 表示还需要投递
// 确认消息（false = 确认已在等待中，重复关闭直接忽略）。
func (s *closeConfirmState) begin(hwnd uintptr) (wait, post bool) {
	if hwnd == 0 {
		return false, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.approved[hwnd] {
		delete(s.approved, hwnd)
		return false, false
	}
	if !s.registered[hwnd] {
		return false, false
	}
	if s.pending[hwnd] || s.prompting[hwnd] {
		return true, false
	}
	s.pending[hwnd] = true
	return true, true
}

// markPrompting 标记前端已响应并弹出关闭确认框，取消假死超时兜底。
func (s *closeConfirmState) markPrompting(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	s.mu.Lock()
	if s.registered[hwnd] {
		delete(s.pending, hwnd)
		s.prompting[hwnd] = true
	}
	s.mu.Unlock()
}

// cancelWait 撤销等待态与确认中状态（没有页面可询问，或用户点取消继续编辑）。
func (s *closeConfirmState) cancelWait(hwnd uintptr) {
	s.mu.Lock()
	delete(s.pending, hwnd)
	delete(s.prompting, hwnd)
	s.mu.Unlock()
}

// approve 前端确认放行。
func (s *closeConfirmState) approve(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	s.mu.Lock()
	delete(s.pending, hwnd)
	delete(s.prompting, hwnd)
	s.approved[hwnd] = true
	s.mu.Unlock()
}

// timeout 在等待超时后判断是否应放行：仅当该窗口仍处于未响应的 pending 态时返回 true。
func (s *closeConfirmState) timeout(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.pending[hwnd] || s.prompting[hwnd] {
		return false
	}
	delete(s.pending, hwnd)
	return true
}
