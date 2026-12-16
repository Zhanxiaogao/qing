package proxy

// 回归测试：SyncPendingDraft 必须**不**自死锁。
//
// 背景：
// SyncPendingDraft 的实现里先 `s.mu.Lock`，随后调用 `s.publish(f)`；
// 而 publish 内部**又** `s.mu.Lock`。Go 的 sync.Mutex 不可重入
// ⇒ 第二次 Lock 永久阻塞，且发生在**持有 s.mu 的状态下**。
//
// 后果比"这个请求没响应"严重得多：s.mu 是会话库的总锁，
// 代理主路径（每条流量上屏都要 publish）与 UI 的 /api/flows 全都要拿它
// ⇒ 整个抓包内核连同界面一起冻死；退出时 Shutdown 也要拿它 ⇒ 进程退不掉。
// 触发点极容易命中：断点执行窗里**每次输入**都会防抖 400ms 调一次本接口。
//
// 本测试用「限时完成」把死锁变成可判定的失败（Go test 默认 10 分钟才报超时，
// 这里自己给 3 秒并 t.Fatal，让它秒级变红）。

import (
	"testing"
	"time"
)

// TestSyncPendingDraft_NoSelfDeadlock 直接调 SyncPendingDraft，
// 验证它在**有限时间内返回**（死锁时会超时 ⇒ 红）。
func TestSyncPendingDraft_NoSelfDeadlock(t *testing.T) {
	s := extTestServer(t)

	// 造一条已入库的 flow（publish 会走「已存在 ⇒ 原地更新」分支）
	f := makeFlow("f-1", "POST", "http://example.test/api/a")
	f.ReqBody = `{"n":1}`
	s.publish(f) // 注意：publish 自己管锁，这里**不能**在持锁状态下调用

	// 造一条挂起项，指向上面那条 flow
	p := &PendingBreakpoint{ID: "bp-test-1", Flow: f.ID, Phase: phaseRequest, ch: make(chan *BreakpointAction, 1)}
	s.pendMu.Lock()
	if s.pendings == nil {
		s.pendings = map[string]*PendingBreakpoint{}
	}
	s.pendings[p.ID] = p
	s.pendMu.Unlock()

	body := `{"n":2}`
	act := &BreakpointAction{Action: "resume", ReqBody: &body}

	done := make(chan bool, 1)
	go func() {
		done <- s.SyncPendingDraft(p.ID, act)
	}()

	select {
	case ok := <-done:
		if !ok {
			t.Fatalf("SyncPendingDraft 返回 false（期望 true：pending 与 flow 都在）")
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("SyncPendingDraft 3 秒未返回 —— 自死锁（持有 s.mu 又调 publish，而 publish 内部再 Lock 同一把 sync.Mutex）")
	}

	// 顺带验证它确实把草稿写回了记录副本
	if got := s.FlowByID(f.ID); got == nil || got.ReqBody != `{"n":2}` {
		t.Fatalf("草稿未写回：FlowByID=%v", got)
	}
}

// TestSyncPendingDraft_LockStillFree 死锁的一个直接后果是「锁再也放不回来」。
// 本测试在调用之后再取一次 s.mu，验证它没被永久占用。
func TestSyncPendingDraft_LockStillFree(t *testing.T) {
	s := extTestServer(t)
	f := makeFlow("f-2", "GET", "http://example.test/api/b")
	s.publish(f)

	p := &PendingBreakpoint{ID: "bp-test-2", Flow: f.ID, Phase: phaseResponse, ch: make(chan *BreakpointAction, 1)}
	s.pendMu.Lock()
	if s.pendings == nil {
		s.pendings = map[string]*PendingBreakpoint{}
	}
	s.pendings[p.ID] = p
	s.pendMu.Unlock()

	code := 418
	st := "I'm a teapot"
	go func() {
		_ = s.SyncPendingDraft(p.ID, &BreakpointAction{Action: "resume", StatusCode: code, StatusText: st})
	}()
	time.Sleep(300 * time.Millisecond)

	locked := make(chan struct{})
	go func() {
		s.mu.Lock()
		s.mu.Unlock()
		close(locked)
	}()
	select {
	case <-locked:
		// 锁能拿到 —— 正常
	case <-time.After(3 * time.Second):
		t.Fatalf("s.mu 3 秒内取不回 —— SyncPendingDraft 把总锁永久占住了（自死锁）")
	}
}
