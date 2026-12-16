package proxy

import (
	"strconv"
	"testing"
)

// A19：界面日志的内存环形缓冲。
//
// 钉住四条最容易出错的：
// 1. 开关默认关，**关闭时一条都不许进**（正式版行为零改变）；
// 2. seq 单调递增，前端靠 after 做增量；
// 3. 清空后 **seq 必须继续递增** —— 归零会让前端的 after 与旧条目撞上，
// 现象是「点了清空，旧行又冒出来」；
// 4. 环形有上限，长时间开着不能把内存吃光。
func TestUILogsRingAndToggle(t *testing.T) {
	SetUILogs(false)
	ClearUILogs()
	if UILogsEnabled() {
		t.Fatal("界面日志默认必须是关闭")
	}

	// 1) 关闭状态：不进环形
	diagLog("T-OFF", "关闭时不该进环形")
	if e, _ := UILogs(0, 0); len(e) != 0 {
		t.Fatalf("关闭状态下不该有条目，实际 %d", len(e))
	}

	SetUILogs(true)
	defer func() { SetUILogs(false); ClearUILogs() }()

	// 2) 开启后进环形，字段齐
	diagLog("T-A", "第一条 %d", 1)
	diagLog("T-B", "第二条")
	e, last := UILogs(0, 0)
	if len(e) != 2 {
		t.Fatalf("期望 2 条，实际 %d", len(e))
	}
	if last != e[1].Seq {
		t.Fatalf("lastSeq 应等于末条 seq：last=%d seq=%d", last, e[1].Seq)
	}
	if e[0].Tag != "T-A" || e[0].Msg != "第一条 1" || e[0].AtMs == 0 {
		t.Fatalf("条目字段不对: %+v", e[0])
	}

	// 3) 增量：after=第一条 → 只回第二条
	e2, _ := UILogs(e[0].Seq, 0)
	if len(e2) != 1 || e2[0].Tag != "T-B" {
		t.Fatalf("增量拉取不对: %+v", e2)
	}

	// 4) 清空后 seq 继续递增
	before := last
	ClearUILogs()
	if e3, _ := UILogs(0, 0); len(e3) != 0 {
		t.Fatalf("清空后应为空，实际 %d", len(e3))
	}
	diagLog("T-C", "清空后")
	e4, last4 := UILogs(0, 0)
	if len(e4) != 1 || e4[0].Seq <= before {
		t.Fatalf("清空后 seq 必须继续递增：before=%d 实际=%+v", before, e4)
	}
	if last4 != e4[0].Seq {
		t.Fatalf("lastSeq 不对：%d vs %d", last4, e4[0].Seq)
	}

	// 5) 上限
	for i := 0; i < diagRingMax+50; i++ {
		diagLog("T-FLOOD", "行 %d", i)
	}
	e5, _ := UILogs(0, 0)
	if len(e5) != diagRingMax {
		t.Fatalf("环形上限应为 %d，实际 %d", diagRingMax, len(e5))
	}
	// 保留的必须是**最新**的那批
	if want := "行 " + strconv.Itoa(diagRingMax+49); e5[len(e5)-1].Msg != want {
		t.Fatalf("环形应保留最新的一批，末条 = %q（期望 %q）", e5[len(e5)-1].Msg, want)
	}
}
