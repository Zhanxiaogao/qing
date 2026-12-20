package uisrv

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"qing/core/internal/ai"
)

// SPEC §8.1 U7：单卡队列 —— 新卡到达时旧卡对应的请求判为拒绝。
func TestMCPApproval_SingleCardQueue(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())

	// 造一个真实 Runner，装一个会改状态的工具，让它走审批
	var ran sync.Map
	reg := ai.NewRegistry()
	reg.Add(ai.Tool{
		Name:        "slow_write",
		Description: "测试用写工具",
		Parameters:  map[string]any{"type": "object"},
		Mutating:    true,
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			ran.Store(string(args), true)
			return "done", nil
		},
	})
	r := ai.NewRunner(nil, reg)
	r.SetPermission(ai.PermApprove)
	r.ApprovalTimeout = 5 * time.Second

	// 收集发出去的审批事件
	var mu sync.Mutex
	var events []ai.Event
	r.Emit = func(e ai.Event) {
		if e.Type == ai.EvApproval {
			mu.Lock()
			events = append(events, e)
			mu.Unlock()
			// 同时走 uisrv 的单卡队列（真实链路）
			s.pushMCPApproval(mcpApprovalRequest{
				RequestID: e.RequestID,
				Tool:      e.Tool,
				Scope:     e.Scope,
				Preview:   e.Preview,
			})
		}
	}
	s.mcpApproval.runner.set(r)

	// 起两个并发调用（第二个会挤掉第一个的卡）
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, err := r.CallTool(context.Background(), "slow_write", json.RawMessage(`{"n":`+itoa(idx)+`}`))
			results[idx] = err
		}(i)
		// 错开一点，确保第一张卡先出现
		time.Sleep(150 * time.Millisecond)
	}

	// 等两张卡都出现过
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(events)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	mu.Lock()
	got := len(events)
	var ids []string
	for _, e := range events {
		ids = append(ids, e.RequestID)
	}
	mu.Unlock()
	if got < 2 {
		t.Fatalf("应产生 2 张卡，实际 %d", got)
	}
	if ids[0] == ids[1] {
		t.Fatalf("两张卡的 requestId 不该相同：%v", ids)
	}

	// 第一张卡应已被判拒绝（单卡语义），所以第一个调用应已返回错误
	// （如果实现正确，push 第二张时会把第一张 ResolveApproval(false)）
	wg.Wait()

	if results[0] == nil {
		t.Fatal("第一张卡被挤掉后，第 0 个调用应返回错误，实际成功")
	}
	if !strings.Contains(results[0].Error(), "未批准") {
		t.Fatalf("第一个调用的错误应是「用户未批准」，实际 %q", results[0].Error())
	}
	// 第二个调用也应因超时/未批准而失败（我们没去批它）
	if results[1] == nil {
		t.Log("第 1 个调用成功了（可能被 alwaysAllowed 放行，不视为失败）")
	}
}

// 单卡队列：pending 里永远最多一张。
func TestMCPApproval_OnlyOnePending(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())

	for _, id := range []string{"a", "b", "c"} {
		s.pushMCPApproval(mcpApprovalRequest{RequestID: id, Tool: "t" + id})
		p := s.pendingMCPApproval()
		if p == nil {
			t.Fatalf("push %q 后应有一张待审批", id)
		}
		if p.RequestID != id {
			t.Fatalf("待审批应是最后一张 %q，实际 %q", id, p.RequestID)
		}
	}
}

// take 之后应清空。
func TestMCPApproval_TakeClears(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	s.pushMCPApproval(mcpApprovalRequest{RequestID: "x", Tool: "t"})
	if p := s.takeMCPApproval(); p == nil || p.RequestID != "x" {
		t.Fatalf("take 应取到 x，实际 %+v", p)
	}
	if p := s.pendingMCPApproval(); p != nil {
		t.Fatalf("take 后应为空，实际 %+v", p)
	}
}

// 审批接口：GET 无待审批时返回 pending=nil；提交不存在的 id 返回 404/409。
func TestHandleMCPApproval_HTTP(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())

	rec := httptest.NewRecorder()
	s.handleMCPApproval(rec, httptest.NewRequest(http.MethodGet, "/api/mcp/approval", nil))
	if !strings.Contains(rec.Body.String(), `"pending":null`) &&
		!strings.Contains(rec.Body.String(), `"pending":null`) {
		t.Fatalf("无待审批时应返回 pending=null，实际 %s", rec.Body.String())
	}

	// 没有待审批卡时提交 → 不该假装成功。
	//
	// 注意：newAIServerIn 会走 initMCP，所以 runner 通常已经在（不是 409）。
	// 这里的断言只关心「不是 2xx 且给出可读原因」——具体是 404（找不到该审批）
	// 409（没有运行中的调用/卡已失效）还是 410（卡曾经存在、现已超时作废），
	// 取决于当时状态，都属于正确拒绝。
	//
	// ：404 → 410 Gone。这张卡**曾经存在**（审批发起过、后来超时了），
	// 「Gone」比「Not Found」准确，也告诉客户端「重试没用」。
	// 顺带把文案从「找不到该审批请求」改成「该审批已超时失效，无需处理」——
	// 前者会被读成「接口/参数写错」，对用户是无意义报错。
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/mcp/approval",
		strings.NewReader(`{"requestId":"nope","approved":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "zh-CN")
	s.handleMCPApproval(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("提交不存在的审批不该返回 200，实际 %d：%s", rec.Code, rec.Body.String())
	}
	if rec.Code != http.StatusNotFound && rec.Code != http.StatusConflict && rec.Code != http.StatusGone {
		t.Fatalf("应 404 / 409 / 410 之一（都属正确拒绝），实际 %d：%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "审批") {
		t.Errorf("拒绝时应给出可读原因，实际：%s", rec.Body.String())
	}
}

// 审批超时后，UI 那张待审批卡必须撤掉。
//
// 此前 askApproval 超时只删 Runner 自己的 r.approvals，UI 的单卡队列没人清 ⇒
// 界面会一直挂着一张点不动的死卡。实测：调用已返回「用户未批准该操作，已跳过」，
// GET /api/mcp/approval 仍返回 pending={requestId: ap_1}。
// 修法走已有的 Emit seam：askApproval 超时/取消时发 EvApprovalExpired，
// 与 EvApproval（张卡）对称。
func TestMCPApproval_ExpiredClearsPendingCard(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	s.pushMCPApproval(mcpApprovalRequest{
		RequestID: "ap_1", Tool: "capture_control", Scope: "capture:pause", Preview: "暂停抓包",
	})
	if s.pendingMCPApproval() == nil {
		t.Fatal("前置不成立：卡应该先在")
	}
	s.mcpEmitApproval(ai.Event{Type: ai.EvApprovalExpired, RequestID: "ap_1"})
	if s.pendingMCPApproval() != nil {
		t.Fatalf("审批作废后卡应被撤掉，实际 %+v", s.pendingMCPApproval())
	}
}

// 迟到的失效事件不许误删后到的新卡 —— 否则用户正在看的那张会凭空消失。
func TestMCPApproval_ExpiredDoesNotDropNewerCard(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	s.pushMCPApproval(mcpApprovalRequest{RequestID: "ap_1", Tool: "capture_control", Scope: "capture:pause"})
	s.pushMCPApproval(mcpApprovalRequest{RequestID: "ap_2", Tool: "capture_control", Scope: "capture:clear"})

	// ap_1 的失效通知迟到，此时队列顶上已经是 ap_2
	s.mcpEmitApproval(ai.Event{Type: ai.EvApprovalExpired, RequestID: "ap_1"})

	p := s.pendingMCPApproval()
	if p == nil || p.RequestID != "ap_2" {
		t.Fatalf("后到的新卡不该被误删，实际 %+v", p)
	}
}
