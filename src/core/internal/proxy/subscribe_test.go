package proxy

// ：「订阅通道」的容量与丢弃计数回归测试。
//
// 背景：突发（整页几十~几百个请求几乎同时完成）时界面来不及消费，而订阅通道缓冲原本只有 256，
// 满了就**静默丢弃**「完成」事件 —— 表现为列表里那几行一直停在「进行中」，且**完全无从观测**。
// 本轮把缓冲放大到 4096，并给丢弃加了计数（供 /api/perf-stats 暴露）。
//
// 这两个数都不该被随手改回去：缓冲改小会重新引入丢「完成」，计数拆掉就再也分不清
// 「内核推得比界面快」与「界面渲染侧的问题」。

import (
	"fmt"
	"testing"
)

// TestSubscribeBufferSize 钉住订阅通道缓冲大小。
func TestSubscribeBufferSize(t *testing.T) {
	s := extTestServer(t)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	if got := cap(ch); got != subChanBuf {
		t.Fatalf("订阅通道缓冲 = %d，期望 subChanBuf = %d", got, subChanBuf)
	}
	if subChanBuf < 1024 {
		t.Fatalf("缓冲 %d 太小：突发下会丢「完成」事件（历史值 256 就是这么出问题的）", subChanBuf)
	}
}

// TestSubscribeDropCounter 通道满时**只计数、不阻塞**：丢弃计数要如实增长，且不能卡住发送方。
func TestSubscribeDropCounter(t *testing.T) {
	s := extTestServer(t)
	before := s.DroppedEvents()

	ch := s.Subscribe() // 故意不消费
	defer s.Unsubscribe(ch)

	const extra = 8
	for i := 0; i < subChanBuf+extra; i++ {
		s.publish(makeFlow(fmt.Sprintf("drop-%d", i), "GET", "http://example.test/x"))
	}

	if got := s.DroppedEvents() - before; got < extra {
		t.Fatalf("丢弃计数只涨了 %d（期望 ≥%d）：满通道后必须计数，否则丢弃仍是静默的", got, extra)
	}
	if len(ch) == 0 {
		t.Fatalf("通道一条都没收到")
	}
}
