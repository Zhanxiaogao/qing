package proxy

// P2-f：Pendings 改为「锁内拷贝 + 锁外排序」后的回归测试。
//
// 守三件事：
// 1. 顺序仍按 Seq 升序（前端 tab 顺序依赖它）；
// 2. 拷贝语义不变：返回副本的 ch 必须为 nil，改副本不得影响内部状态；
// 3. **拷贝必须在锁内** —— 挪到锁外就会与并发的 addPending/removePending 争同一张 map。
// 第 3 条靠 -race 判（本文件必须用 `go test -race` 跑才有意义）。

import (
	"fmt"
	"sync"
	"testing"
)

func TestPendings_SortedBySeqAndIsolatedCopies(t *testing.T) {
	s := &Server{}
	const n = 200
	for i := 0; i < n; i++ {
		f := &Flow{ID: fmt.Sprintf("f%d", i), Method: "GET", URL: "/x"}
		s.addPending(newPendingFromFlow(f, phaseRequest, &Breakpoint{}, nil), nil)
	}

	got := s.Pendings()
	if len(got) != n {
		t.Fatalf("挂起项数 = %d，want %d", len(got), n)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].Seq >= got[i].Seq {
			t.Fatalf("未按 Seq 升序：第 %d 项 Seq=%d，第 %d 项 Seq=%d",
				i-1, got[i-1].Seq, i, got[i].Seq)
		}
	}
	for _, p := range got {
		if p.ch != nil {
			t.Fatalf("返回副本的 ch 必须为 nil（不能把内部通道泄给调用方）: %s", p.ID)
		}
	}

	// 改副本不得回渗到内部状态
	got[0].Method = "MUTATED"
	for _, p := range s.Pendings() {
		if p.Method == "MUTATED" {
			t.Fatal("副本被修改后回渗到了内部状态 —— 说明返回的不是深拷贝")
		}
	}
}

// 并发守护：读者持续拉 Pendings，写者持续 add/remove。
//
// 旧实现虽然也持锁，但**排序**在锁内：挂起项一多，临界区就长得足以让代理热路径
// 上的 addPending 排队。新实现把排序挪到锁外，同时必须保证**拷贝仍在锁内** ——
// 后者一旦写错，本用例在 -race 下会报 DATA RACE（读写同一张 map）。
func TestPendings_ConcurrentWithMutations(t *testing.T) {
	s := &Server{}

	const writers = 2
	const iters = 300

	var wgW sync.WaitGroup
	wgW.Add(writers)
	for w := 0; w < writers; w++ {
		go func() {
			defer wgW.Done()
			for i := 0; i < iters; i++ {
				f := &Flow{ID: "f", Method: "GET", URL: "/x"}
				p := newPendingFromFlow(f, phaseRequest, &Breakpoint{}, nil)
				s.addPending(p, nil)
				s.removePending(p.ID, "resume")
			}
		}()
	}

	done := make(chan struct{})
	var wgR sync.WaitGroup
	for r := 0; r < 3; r++ {
		wgR.Add(1)
		go func() {
			defer wgR.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				ps := s.Pendings()
				for i := 1; i < len(ps); i++ {
					if ps[i-1].Seq >= ps[i].Seq {
						t.Errorf("并发下 Pendings 结果未按 Seq 升序")
						return
					}
				}
			}
		}()
	}

	wgW.Wait()
	close(done)
	wgR.Wait()
}
