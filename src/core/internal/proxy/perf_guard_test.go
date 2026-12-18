package proxy

import (
	"fmt"
	"testing"
	"time"
)

func TestShrinkFlowsLocked(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	const n = 5000
	s.flows = make([]*Flow, n)
	s.flowIdx = make(map[string]*Flow, n)
	delIDs := make([]string, 0, n-10)
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("f-%d", i+1)
		f := &Flow{ID: id}
		s.flows[i] = f
		s.flowIdx[id] = f
		if i < n-10 {
			delIDs = append(delIDs, id)
		}
	}
	if got := s.DeleteByIDs(delIDs); got != n-10 {
		t.Fatalf("DeleteByIDs = %d, want %d", got, n-10)
	}
	s.mu.RLock()
	gotLen := len(s.flows)
	gotCap := cap(s.flows)
	s.mu.RUnlock()
	if gotLen != 10 {
		t.Fatalf("len(s.flows) = %d, want 10", gotLen)
	}
	if gotCap > 512 {
		t.Fatalf("cap(s.flows) = %d, want <= 512 after shrink", gotCap)
	}
}

func TestShouldLogTLSHandshakeFail(t *testing.T) {
	origNow := tlsFailLogNowFn
	defer func() {
		tlsFailLogNowFn = origNow
		tlsFailLogMu.Lock()
		clear(tlsFailLogLast)
		tlsFailLogMu.Unlock()
	}()

	now := time.Unix(1000, 0)
	tlsFailLogNowFn = func() time.Time { return now }
	tlsFailLogMu.Lock()
	clear(tlsFailLogLast)
	tlsFailLogMu.Unlock()

	if !shouldLogTLSHandshakeFail("192.168.10.195", "a.heytapmobi.com") {
		t.Fatal("first log should be allowed")
	}
	if shouldLogTLSHandshakeFail("192.168.10.195", "A.HEYTAPMOBI.COM") {
		t.Fatal("duplicate log within window should be throttled")
	}
	if !shouldLogTLSHandshakeFail("192.168.10.195", "b.heytapmobi.com") {
		t.Fatal("different host should be allowed")
	}
	now = now.Add(tlsFailLogWindow + time.Second)
	if !shouldLogTLSHandshakeFail("192.168.10.195", "a.heytapmobi.com") {
		t.Fatal("log after window should be allowed again")
	}
}
