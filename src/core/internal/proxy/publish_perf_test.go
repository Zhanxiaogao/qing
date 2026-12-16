package proxy

import (
	"fmt"
	"testing"
	"time"
)

func TestPublishReverseUpdateFastAtScale(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	s.SetMaxFlows(50000)

	// 先播种 20,000 条存量会话模拟长跑抓包水位
	const baseN = 20000
	for i := 0; i < baseN; i++ {
		id := fmt.Sprintf("%d", i+1)
		s.publish(&Flow{
			ID: id, Method: "GET", Host: "seed.test", Path: "/" + id, URL: "https://seed.test/" + id, StatusCode: 200,
		})
	}

	// 再并发模拟 1,000 条「Pending -> 完成」原地更新（命中表尾）
	const updN = 1000
	t0 := time.Now()
	for i := 0; i < updN; i++ {
		id := fmt.Sprintf("%d", baseN+i+1)
		s.publish(&Flow{
			ID: id, Method: "GET", Host: "live.test", Path: "/" + id, URL: "https://live.test/" + id, Pending: true,
		})
		s.publish(&Flow{
			ID: id, Method: "GET", Host: "live.test", Path: "/" + id, URL: "https://live.test/" + id, StatusCode: 200, Pending: false,
		})
	}
	elapsed := time.Since(t0)

	if got := len(s.Flows()); got != baseN+updN {
		t.Fatalf("总条数异常: got=%d want=%d", got, baseN+updN)
	}
	last := s.FlowByID(fmt.Sprintf("%d", baseN+updN))
	if last == nil || last.Pending || last.StatusCode != 200 {
		t.Fatalf("尾条原地更新状态异常: %+v", last)
	}
	t.Logf("20k 存量水位下 1,000 组 Pending->Done 原地更新耗时: %v", elapsed)
}
