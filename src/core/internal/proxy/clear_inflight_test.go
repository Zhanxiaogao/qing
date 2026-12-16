package proxy

import (
	"testing"
	"time"
)

// TestClearBlocksInFlightResurrection 验证：清空列表时仍在途的慢会话（例如 f-6），
// 稍后完成调用 publish / finishPending / OnTunnelClose 均不得复活回列表或 SSE。
func TestClearBlocksInFlightResurrection(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	drain := func() []*Flow {
		var out []*Flow
		for {
			select {
			case f := <-ch:
				out = append(out, f)
			default:
				return out
			}
		}
	}

	// 模拟 f-1..f-10，其中 f-6 仍处于 Pending（慢请求尚未返回）
	var f6 *Flow
	for i := 1; i <= 10; i++ {
		f := &Flow{
			ID:     s.nextID(),
			Method: "GET",
			Scheme: "https",
			Host:   "example.com",
			Path:   "/api",
			Time:   time.Now(),
		}
		s.publishStarted(f)
		if i == 6 {
			f6 = f
			continue
		}
		f.StatusCode = 200
		f.Pending = false
		s.publish(f)
	}
	if len(s.Flows()) != 10 {
		t.Fatalf("want 10 flows before clear, got %d", len(s.Flows()))
	}
	_ = drain()

	// 清空列表
	s.Clear()
	if got := s.ClearedSeq(); got != 10 {
		t.Fatalf("ClearedSeq() = %d, want 10", got)
	}
	if len(s.Flows()) != 0 {
		t.Fatalf("want 0 flows after clear, got %d", len(s.Flows()))
	}

	// 清空后 f-6 慢请求才返回：publish / finishPending / OnTunnelClose 均应被水位拦截
	f6.StatusCode = 200
	f6.Pending = false
	s.publish(f6)
	s.finishPending(f6)
	s.OnTunnelClose(f6.ID, 128, 256, time.Second, "")

	if got := s.Flows(); len(got) != 0 {
		t.Fatalf("in-flight flow f-6 resurrected after Clear: %+v", got)
	}
	if evs := drain(); len(evs) != 0 {
		t.Fatalf("SSE received resurrected flow after Clear: %+v", evs)
	}

	// 清空后新发起的 f-11 必须正常入库与推送
	f11 := &Flow{
		ID:         s.nextID(),
		Method:     "POST",
		Scheme:     "https",
		Host:       "example.com",
		Path:       "/new",
		StatusCode: 201,
		Time:       time.Now(),
	}
	s.publish(f11)
	if got := s.Flows(); len(got) != 1 || got[0].ID != f11.ID {
		t.Fatalf("new flow after Clear not stored: %+v", got)
	}
	if evs := drain(); len(evs) != 1 || evs[0].ID != f11.ID {
		t.Fatalf("SSE missing new flow after Clear: %+v", evs)
	}
}

// TestDeleteByIDsBlocksPendingResurrection 验证：删除进行中的会话后，
// 其后续完成帧不得复活回列表。
func TestDeleteByIDsBlocksPendingResurrection(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := &Flow{
		ID:     s.nextID(),
		Method: "GET",
		Scheme: "http",
		Host:   "example.com",
		Path:   "/slow",
		Time:   time.Now(),
	}
	s.publishStarted(f)
	if n := s.DeleteByIDs([]string{f.ID}); n != 1 {
		t.Fatalf("DeleteByIDs = %d, want 1", n)
	}

	f.StatusCode = 200
	f.Pending = false
	s.publish(f)
	if got := s.Flows(); len(got) != 0 {
		t.Fatalf("deleted pending flow resurrected: %+v", got)
	}
}
