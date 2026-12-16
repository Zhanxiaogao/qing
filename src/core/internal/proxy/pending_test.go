package proxy

import "testing"

// （用户反馈「一次加载好几条请求」）：**请求开始就上屏**的语义测试。
//
// 这组测试锁住四件容易在后续改动里被悄悄破坏的事：
// ① publishStarted 必须先入库一条 Pending 快照，且**不与处理中的 Flow 共享可变状态**
// —— 共享的话，后续规则改写请求头会让订阅者读到撕裂数据（与「完整性修复 #5」同源）；
// ② 下发给订阅者的摘要必须带 pending=true —— 前端的「进行中」图标/结果圆点吃这个键；
// ③ 完成时 publish(f) 必须**原地替换**同一 ID（那一行是更新，不是又插一行）并清掉 Pending；
// ④ 首次入库时算出的**自动高亮必须接力**到完成那条 —— 高亮刻意只在首次插入时求值一次
// （见 autohl.go 文件头），不接力的话用户配的高亮规则会被静默抹掉；
// ⑤ finishPending 只给「仍是进行中」的会话兜底收尾，已正常完成的不会被重复发布。

func TestPublishStarted_PendingSnapshotNotShared(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	f := &Flow{ID: "f-1", Method: "GET", Host: "example.com", URL: "http://example.com/a",
		ReqHeaders: [][2]string{{"User-Agent", "ua-1"}}}
	s.publishStarted(f)

	s.mu.RLock()
	stored := s.flowIdx["f-1"]
	n := len(s.flows)
	s.mu.RUnlock()

	if stored == nil {
		t.Fatal("publishStarted 后库里应有一条会话")
	}
	if !stored.Pending {
		t.Fatal("入库的那条必须是 Pending（前端据此显示「进行中」）")
	}
	if stored == f {
		t.Fatal("入库的必须是副本：直接登记处理中的 Flow 会与规则改写共享可变状态（撕裂数据）")
	}
	if n != 1 {
		t.Fatalf("应恰好 1 条，实际 %d", n)
	}

	// 副本不能与源 Flow 共享 ReqHeaders 的底层数组
	if len(f.ReqHeaders) > 0 {
		f.ReqHeaders[0][1] = "mutated"
		if stored.ReqHeaders[0][1] == "mutated" {
			t.Fatal("快照与源 Flow 共享了 ReqHeaders 底层数组：源被改写后订阅者会读到脏数据")
		}
	}

	// 下发给订阅者的摘要必须带 pending=true
	select {
	case msg := <-ch:
		if msg == nil || msg.ID != "f-1" || !msg.Pending {
			t.Fatalf("SSE 摘要应带 pending=true，实际 %+v", msg)
		}
	default:
		t.Fatal("publishStarted 应推送一条摘要给订阅者")
	}
}

func TestPublishStarted_FinishReplacesInPlace(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := &Flow{ID: "f-2", Method: "GET", Host: "a.com", URL: "http://a.com/x"}
	s.publishStarted(f)

	// 完成：各路径照旧 publish(f)
	f.StatusCode = 200
	f.StatusText = "OK"
	s.publish(f)

	s.mu.RLock()
	stored := s.flowIdx["f-2"]
	n := len(s.flows)
	s.mu.RUnlock()

	if n != 1 {
		t.Fatalf("同一 ID 必须原地更新（列表里那一行是更新而不是多一行），实际 %d 条", n)
	}
	if stored != f {
		t.Fatal("完成那条应替换掉 Pending 快照")
	}
	if stored.Pending {
		t.Fatal("完成后 Pending 必须为 false")
	}
	if stored.StatusCode != 200 {
		t.Fatalf("完成后状态码应可见，实际 %d", stored.StatusCode)
	}
}

func TestPublishStarted_AutoHighlightCarriesOver(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := &Flow{ID: "f-3", Method: "GET", Host: "b.com", URL: "http://b.com/y"}
	s.publishStarted(f)

	// 模拟「首次入库时」由 applyAutoHL 算出的高亮
	s.mu.Lock()
	s.flowIdx["f-3"].Highlight = "red"
	s.mu.Unlock()

	f.StatusCode = 200
	s.publish(f)

	s.mu.RLock()
	got := s.flowIdx["f-3"].Highlight
	s.mu.RUnlock()
	if got != "red" {
		t.Fatalf("自动高亮必须从首次入库那条接力到完成那条，实际 %q（不接力会静默抹掉用户配的高亮规则）", got)
	}
}

func TestFinishPending_OnlySweepsStillPending(t *testing.T) {
	s := New("127.0.0.1:0", nil)

	// 场景一：某个 return 分支漏了 publish → 兜底收尾
	f := &Flow{ID: "f-4", Method: "GET", Host: "c.com", URL: "http://c.com/z"}
	s.publishStarted(f)
	s.finishPending(f)

	s.mu.RLock()
	stored := s.flowIdx["f-4"]
	n := len(s.flows)
	s.mu.RUnlock()
	if stored == nil || stored.Pending {
		t.Fatal("finishPending 应把漏 publish 的会话收尾（不能留一条永远「进行中」的僵尸行）")
	}
	if n != 1 {
		t.Fatalf("应收尾而不是新增，实际 %d 条", n)
	}

	// 场景二：已正常完成 → 再调一次必须无副作用
	f.StatusCode = 204
	s.publish(f)
	s.finishPending(f)
	s.mu.RLock()
	n2, stillPending := len(s.flows), s.flowIdx["f-4"].Pending
	s.mu.RUnlock()
	if n2 != 1 {
		t.Fatalf("已完成的不应被重复发布，实际 %d 条", n2)
	}
	if stillPending {
		t.Fatal("已完成的会话不能被兜底逻辑改回「进行中」")
	}
}
