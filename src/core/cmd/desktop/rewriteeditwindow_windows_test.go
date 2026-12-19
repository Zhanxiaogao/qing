//go:build windows

package main

import (
	"sync/atomic"
	"testing"
)

func TestAllocRewriteNewChildWinCascadeAndRecycle(t *testing.T) {
	rewriteEditMu.Lock()
	oldWins := rewriteEditWins
	oldSeq := rewriteNewSeq
	rewriteEditWins = map[string]*childWin{}
	rewriteNewSeq = 0
	rewriteEditMu.Unlock()
	t.Cleanup(func() {
		rewriteEditMu.Lock()
		rewriteEditWins = oldWins
		rewriteNewSeq = oldSeq
		rewriteEditMu.Unlock()
	})

	k1, c1 := allocRewriteNewChildWin()
	if c1.cascadeOffset != 0 || c1.skipPosSave || !c1.destroyOnClose {
		t.Fatalf("first new win unexpected: offset=%d skip=%v destroy=%v", c1.cascadeOffset, c1.skipPosSave, c1.destroyOnClose)
	}
	k2, c2 := allocRewriteNewChildWin()
	if k2 == k1 {
		t.Fatalf("expected distinct keys, got %q twice", k1)
	}
	if c2.cascadeOffset != rewriteNewCascadeStep || !c2.skipPosSave {
		t.Fatalf("second new win unexpected: offset=%d skip=%v", c2.cascadeOffset, c2.skipPosSave)
	}
	k3, c3 := allocRewriteNewChildWin()
	if k3 == k2 || k3 == k1 {
		t.Fatalf("expected distinct third key, got %q", k3)
	}
	if c3.cascadeOffset != rewriteNewCascadeStep*2 || !c3.skipPosSave {
		t.Fatalf("third new win unexpected: offset=%d skip=%v", c3.cascadeOffset, c3.skipPosSave)
	}

	// 仅标记 c1/c2 为已关闭，再次分配应自动回收旧条目且活跃数回落为 1
	atomic.StoreInt32(&c1.closed, 1)
	atomic.StoreInt32(&c2.closed, 1)
	_, c4 := allocRewriteNewChildWin()
	if c4.cascadeOffset != rewriteNewCascadeStep || !c4.skipPosSave {
		t.Fatalf("after recycling 2 closed wins, expected offset=%d skip=true, got offset=%d skip=%v",
			rewriteNewCascadeStep, c4.cascadeOffset, c4.skipPosSave)
	}
	rewriteEditMu.Lock()
	_, has1 := rewriteEditWins[k1]
	_, has2 := rewriteEditWins[k2]
	_, has3 := rewriteEditWins[k3]
	rewriteEditMu.Unlock()
	if has1 || has2 || !has3 {
		t.Fatalf("recycle mismatch: has1=%v has2=%v has3=%v", has1, has2, has3)
	}
}
