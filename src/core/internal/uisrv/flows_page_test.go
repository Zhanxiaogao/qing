package uisrv

import (
	"testing"

	"qing/core/internal/proxy"
)

// B7：/api/flows 的 before 游标分页。
//
// 钉住四件事（这正是「翻页」最容易翻错的地方）：
// 1. 游标语义是「更旧」—— all 的顺序是旧→新，所以页在游标**之前**；
// 2. 不足一页时只返回剩下的（前端据此判「没有更早的了」）；
// 3. 游标已在最前 → 命中但空页（也是「没有了」，但不该当成「游标失效」）；
// 4. 游标不在缓冲里（被 maxFlows=5000 淘汰 / 换了筛选条件）→ 未命中，
// 调用方回空数组（前端统一按「没有更早了」处理）。
func TestPageBefore(t *testing.T) {
	mk := func(ids ...string) []*proxy.Flow {
		out := make([]*proxy.Flow, 0, len(ids))
		for _, id := range ids {
			out = append(out, &proxy.Flow{ID: id})
		}
		return out
	}
	idsOf := func(fs []*proxy.Flow) []string {
		out := make([]string, 0, len(fs))
		for _, f := range fs {
			out = append(out, f.ID)
		}
		return out
	}
	// 旧 → 新
	all := mk("f1", "f2", "f3", "f4", "f5")

	page, hit := pageBefore(all, "f5", 2)
	if !hit || len(page) != 2 || page[0].ID != "f3" || page[1].ID != "f4" {
		t.Fatalf("before=f5 limit=2 期望 [f3 f4]，实际 hit=%v page=%v", hit, idsOf(page))
	}

	// 不足一页
	page, hit = pageBefore(all, "f2", 10)
	if !hit || len(page) != 1 || page[0].ID != "f1" {
		t.Fatalf("before=f2 limit=10 期望 [f1]，实际 hit=%v page=%v", hit, idsOf(page))
	}

	// 已在最前 → 命中但空页
	page, hit = pageBefore(all, "f1", 10)
	if !hit || len(page) != 0 {
		t.Fatalf("before=f1 期望「命中且空页」，实际 hit=%v len=%d", hit, len(page))
	}

	// 游标不在缓冲里 → 未命中
	page, hit = pageBefore(all, "f0", 10)
	if hit || page != nil {
		t.Fatalf("未知游标应未命中，实际 hit=%v page=%v", hit, idsOf(page))
	}

	// limit<=0 → 取游标之前的全部
	page, hit = pageBefore(all, "f4", 0)
	if !hit || len(page) != 3 {
		t.Fatalf("limit=0 期望取全部更早（3 条），实际 hit=%v len=%d", hit, len(page))
	}
}
