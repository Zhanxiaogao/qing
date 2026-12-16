package proxy

import (
	"fmt"
	"strings"
	"testing"
)

func TestMemLeakFix_MaxFlowsEvictionClearsTailAndSearchCache(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	s.SetMaxFlows(8)

	for i := 1; i <= 9; i++ {
		f := &Flow{
			ID:      fmt.Sprintf("f-%d", i),
			Method:  "GET",
			URL:     fmt.Sprintf("http://example.com/%d", i),
			ReqBody: strings.Repeat("a", 128),
		}
		s.publish(f)
	}

	// 预先为将被淘汰和保留的条目写入搜索缓存
	s.SearchFlows(SearchQuery{Q: "aaaa", Fields: []string{"reqBody"}, Limit: 100})
	if len(s.searchCache) == 0 {
		t.Fatal("预期 searchCache 已被填充")
	}

	// 第 9 条已触发淘汰一次；再补到第 10 条确保稳定
	s.mu.RLock()
	n := len(s.flows)
	c := cap(s.flows)
	full := s.flows[:c]
	for i := n; i < c; i++ {
		if full[i] != nil {
			s.mu.RUnlock()
			t.Fatalf("maxFlows 淘汰后底层数组尾部 [%d] 仍持有非 nil 指针", i)
		}
	}
	for id := range s.searchCache {
		if s.flowIdx[id] == nil {
			s.mu.RUnlock()
			t.Fatalf("searchCache 仍残留已淘汰会话 %s", id)
		}
	}
	s.mu.RUnlock()
}

func TestMemLeakFix_FlowBytesBudgetClearsTailAndSearchCache(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	s.SetMaxFlows(0)
	sample := &Flow{ID: "sample", Method: "GET", URL: "http://example.com/s", RespBody: strings.Repeat("x", 4096)}
	one := flowMemBytes(sample)
	s.SetFlowBytesBudget(one * 2)

	for i := 1; i <= 5; i++ {
		f := &Flow{
			ID:       fmt.Sprintf("b-%d", i),
			Method:   "GET",
			URL:      fmt.Sprintf("http://example.com/%d", i),
			RespBody: strings.Repeat("x", 4096),
		}
		s.publish(f)
	}

	s.SearchFlows(SearchQuery{Q: "xxxx", Fields: []string{"respBody"}, Limit: 100})
	// 再插入一条触发字节预算淘汰
	s.publish(&Flow{
		ID:       "b-6",
		Method:   "GET",
		URL:      "http://example.com/6",
		RespBody: strings.Repeat("x", 4096),
	})

	s.mu.RLock()
	n := len(s.flows)
	c := cap(s.flows)
	full := s.flows[:c]
	for i := n; i < c; i++ {
		if full[i] != nil {
			s.mu.RUnlock()
			t.Fatalf("flowBytesBudget 淘汰后底层数组尾部 [%d] 仍持有非 nil 指针", i)
		}
	}
	var want int64
	for _, fl := range s.flows {
		want += flowMemBytes(fl)
	}
	if s.flowBytes != want {
		s.mu.RUnlock()
		t.Fatalf("flowBytes=%d 与剩余会话实际字节 %d 不一致", s.flowBytes, want)
	}
	for id := range s.searchCache {
		if s.flowIdx[id] == nil {
			s.mu.RUnlock()
			t.Fatalf("searchCache 仍残留已淘汰会话 %s", id)
		}
	}
	s.mu.RUnlock()
}

func TestMemLeakFix_DeleteByIDsAndClear(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	s.SetFlowBytesBudget(100 << 20)

	for i := 1; i <= 4; i++ {
		s.publish(&Flow{
			ID:       fmt.Sprintf("d-%d", i),
			Method:   "GET",
			URL:      fmt.Sprintf("http://example.com/%d", i),
			RespBody: strings.Repeat("z", 1024),
		})
	}
	s.SearchFlows(SearchQuery{Q: "zzzz", Fields: []string{"respBody"}, Limit: 100})

	deleted := s.DeleteByIDs([]string{"d-1", "d-3"})
	if deleted != 2 {
		t.Fatalf("DeleteByIDs 返回 %d，want 2", deleted)
	}

	s.mu.RLock()
	n := len(s.flows)
	c := cap(s.flows)
	full := s.flows[:c]
	for i := n; i < c; i++ {
		if full[i] != nil {
			s.mu.RUnlock()
			t.Fatalf("DeleteByIDs 后底层数组尾部 [%d] 仍持有非 nil 指针", i)
		}
	}
	var want int64
	for _, fl := range s.flows {
		want += flowMemBytes(fl)
	}
	if s.flowBytes != want {
		s.mu.RUnlock()
		t.Fatalf("DeleteByIDs 后 flowBytes=%d，want %d", s.flowBytes, want)
	}
	if s.searchCache["d-1"] != nil || s.searchCache["d-3"] != nil {
		s.mu.RUnlock()
		t.Fatal("DeleteByIDs 后 searchCache 仍保留已删会话")
	}
	s.mu.RUnlock()

	s.Clear()
	st := s.MemStats()
	if st.Flows != 0 || st.FlowIdx != 0 || st.FlowBytes != 0 || st.SearchCacheEntries != 0 || st.SearchCacheBytes != 0 {
		t.Fatalf("Clear 后 MemStats 未清零: %+v", st)
	}
}

func TestMemLeakFix_WSSessionSliceZeroing(t *testing.T) {
	sess := newWSSession()
	total := wsMaxMessages + 25
	for i := 0; i < total; i++ {
		sess.add(wsMessage{Dir: "up", Kind: "text", Text: fmt.Sprintf("msg-%d", i)}, nil)
	}

	sess.mu.Lock()
	defer sess.mu.Unlock()
	if len(sess.messages) != wsMaxMessages {
		t.Fatalf("messages 长度=%d，want %d", len(sess.messages), wsMaxMessages)
	}
	if sess.dropped != 25 {
		t.Fatalf("dropped=%d，want 25", sess.dropped)
	}
	if cap(sess.messages) > wsMaxMessages*2 {
		t.Fatalf("messages 容量异常膨胀: cap=%d", cap(sess.messages))
	}
	full := sess.messages[:cap(sess.messages)]
	for i := len(sess.messages); i < len(full); i++ {
		if full[i].Text != "" || full[i].Seq != 0 {
			t.Fatalf("wsSession 底层数组尾部 [%d] 未清零: %+v", i, full[i])
		}
	}
}
