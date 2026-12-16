package proxy

// ：断点执行器「延长」的回归测试。
//
// 守四件事：
// 1. 每次延长 +60s；
// 2. 单条累计上限 5 分钟（锚在「原始截止时间」上）；
// 3. 到上限后继续点既不改时间、也不再唤醒等待方，但返回 capped=true
// （前端据此提示「已达上限」，不能静默无反应）；
// 4. 未知 id 返回 ok=false —— 前端要能区分「已超时放行」与「成功」。

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestPending(s *Server) *PendingBreakpoint {
	f := &Flow{ID: "f-extend", Method: "GET", URL: "https://example.test/api"}
	p := newPendingFromFlow(f, phaseRequest, &Breakpoint{ID: "b1", Name: "R"}, nil)
	s.addPending(p, nil)
	return p
}

func TestExtendPending_StepAndCap(t *testing.T) {
	s := &Server{}
	p := newTestPending(s)

	base := p.DeadlineMs
	if base <= 0 {
		t.Fatalf("addPending 后 DeadlineMs 未设置: %d", base)
	}

	want := base + int64(breakpointExtendStep/time.Millisecond)
	got, capped, ok := s.ExtendPending(p.ID)
	if !ok {
		t.Fatal("ExtendPending 返回 ok=false，期望 true")
	}
	if got != want {
		t.Fatalf("首次延长后截止时间 = %d，want %d（+60s）", got, want)
	}
	if capped {
		t.Fatal("首次延长不应标记为已达上限")
	}

	// 继续点到上限：base + 5min
	maxMs := base + int64(breakpointExtendMax/time.Millisecond)
	for i := 0; i < 10; i++ {
		got, capped, ok = s.ExtendPending(p.ID)
		if !ok {
			t.Fatalf("第 %d 次延长返回 ok=false", i+2)
		}
		if got > maxMs {
			t.Fatalf("第 %d 次延长越过上限: %d > %d", i+2, got, maxMs)
		}
	}
	if got != maxMs {
		t.Fatalf("累计延长后截止时间 = %d，want 上限 %d", got, maxMs)
	}
	if !capped {
		t.Fatal("到达上限后应返回 capped=true，前端才能给出提示")
	}
}

func TestExtendPending_UnknownID(t *testing.T) {
	s := &Server{}
	if _, _, ok := s.ExtendPending("bp-not-exist"); ok {
		t.Fatal("未知 id 应返回 ok=false")
	}
}

// 延长必须真的唤醒等待方重置定时器，而不只是改一个数字。
// 这里不依赖真实定时（易 flaky），只验证：ExtendPending 之后，
// extCh 里确实有一个待处理信号，且等待循环收到后读到的截止时间已更新。
func TestExtendPending_NotifiesWaiter(t *testing.T) {
	s := &Server{}
	p := newTestPending(s)

	before := p.DeadlineMs
	if _, _, ok := s.ExtendPending(p.ID); !ok {
		t.Fatal("ExtendPending 返回 ok=false")
	}

	select {
	case <-p.extCh:
	default:
		t.Fatal("延长后 extCh 没有收到通知 —— 定时器不会被重置")
	}

	if d := s.pendingDeadline(p.ID); d <= before {
		t.Fatalf("pendingDeadline = %d，未大于延长前的 %d", d, before)
	}
}

// 等待方：收到 resume 应立即返回，不应等到超时。
func TestWaitPendingAction_Resolve(t *testing.T) {
	s := &Server{}
	p := newTestPending(s)

	go func() {
		time.Sleep(30 * time.Millisecond)
		s.ResolvePending(p.ID, &BreakpointAction{Action: "resume"})
	}()

	act, timedOut := s.waitPendingAction(p, 2*time.Second)
	if timedOut {
		t.Fatal("收到 resume 却按超时返回")
	}
	if act == nil || act.Action != "resume" {
		t.Fatalf("收到的动作 = %#v，want resume", act)
	}
}

// 等待方：没有任何处置时，到点必须返回 timedOut=true（不能永久挂住）。
func TestWaitPendingAction_Timeout(t *testing.T) {
	s := &Server{}
	p := newTestPending(s)

	act, timedOut := s.waitPendingAction(p, 60*time.Millisecond)
	if !timedOut {
		t.Fatalf("未处置时应超时返回，实际 act=%#v", act)
	}
}

// 「继续」在协议上就是 resume 且**不带任何编辑字段**。
// 这条钉住后端语义：空 action 不得改动方法/URL/正文/头 —— 否则前端的「继续」
// 会变成一次静默改包（用户看到的是「我没改，为什么服务端收到了别的」）。
func TestApplyEdits_EmptyActionKeepsOriginal(t *testing.T) {
	body := []byte(`{"a":1}`)
	req := httptest.NewRequest("POST", "https://example.test/api", bytes.NewReader(body))
	f := &Flow{
		Method: "POST", URL: "https://example.test/api", Host: "example.test",
		ReqBody: `{"a":1}`, ReqHeaders: [][2]string{{"Content-Type", "application/json"}},
	}
	s := &Server{}
	s.applyRequestEdits("", f, req, &body, &BreakpointAction{Action: "resume"})
	if f.Method != "POST" || f.URL != "https://example.test/api" || string(body) != `{"a":1}` {
		t.Fatalf("空 action 改动了请求: method=%q url=%q body=%q", f.Method, f.URL, string(body))
	}

	resp := &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{"X-A": {"1"}}}
	rb := []byte(`{"ok":true}`)
	f2 := &Flow{StatusCode: 200, StatusText: "200 OK", RespBody: `{"ok":true}`, RespHeaders: [][2]string{{"X-A", "1"}}}
	s.applyResponseEdits("", f2, resp, &rb, &BreakpointAction{Action: "resume"})
	if resp.StatusCode != 200 || string(rb) != `{"ok":true}` || resp.Header.Get("X-A") != "1" {
		t.Fatalf("空 action 改动了响应: status=%d body=%q hdr=%q", resp.StatusCode, string(rb), resp.Header.Get("X-A"))
	}
}
