package history

import (
	"os"
	"path/filepath"
	"qing/core/internal/proxy"
	"testing"
)

func makeIndexTestFlow(id string) FlowInput {
	return FlowInput{
		Flow: &proxy.Flow{
			ID:     id,
			Method: "GET",
			URL:    "https://example.com/" + id,
			Host:   "example.com",
			Path:   "/" + id,
			Scheme: "https",
		},
	}
}

func TestBatchesIndex_BuildAndReuse(t *testing.T) {
	dir := t.TempDir()
	st := New(dir)
	if _, _, err := st.Save(SaveInput{
		AppRunID: "b1", StartedAt: 1000, Reason: "停止抓包",
		Flows: []FlowInput{makeIndexTestFlow("f1")},
	}); err != nil {
		t.Fatalf("save b1: %v", err)
	}
	if _, _, err := st.Save(SaveInput{
		AppRunID: "b2", StartedAt: 2000, Reason: "停止抓包",
		Flows: []FlowInput{makeIndexTestFlow("f2"), makeIndexTestFlow("f3")},
	}); err != nil {
		t.Fatalf("save b2: %v", err)
	}
	// 首次 ListLite 前，batches_index.json 不应被部分写入
	if _, err := os.Stat(st.batchesIndexPath()); !os.IsNotExist(err) {
		t.Fatalf("expected index file not to exist before initial ListLite")
	}
	list, err := st.ListLite()
	if err != nil {
		t.Fatalf("ListLite: %v", err)
	}
	if len(list) != 2 || list[0].ID != "b2" || list[1].ID != "b1" {
		t.Fatalf("unexpected list: %+v", list)
	}
	if _, err := os.Stat(st.batchesIndexPath()); err != nil {
		t.Fatalf("expected batches_index.json after ListLite: %v", err)
	}
	// 新建 Store 实例应直接命中 batches_index.json
	st2 := New(dir)
	list2, err := st2.ListLite()
	if err != nil || len(list2) != 2 || list2[0].Count != 2 || list2[1].Count != 1 {
		t.Fatalf("st2 ListLite mismatch: %+v, err=%v", list2, err)
	}
}

func TestBatchesIndex_SyncMutationsAndFallback(t *testing.T) {
	dir := t.TempDir()
	st := New(dir)
	if _, _, err := st.Save(SaveInput{
		AppRunID: "b1", StartedAt: 1000, Reason: "停止抓包",
		Flows: []FlowInput{makeIndexTestFlow("f1")},
	}); err != nil {
		t.Fatalf("save b1: %v", err)
	}
	if _, err := st.ListLite(); err != nil {
		t.Fatalf("ListLite: %v", err)
	}
	// 增量 Save 新批次应写入总清单
	if _, _, err := st.Save(SaveInput{
		AppRunID: "b2", StartedAt: 3000, Reason: "退出应用",
		Flows: []FlowInput{makeIndexTestFlow("f2")},
	}); err != nil {
		t.Fatalf("save b2: %v", err)
	}
	if _, err := st.Rename("b1", "核心接口"); err != nil {
		t.Fatalf("rename b1: %v", err)
	}
	if _, err := st.Star("b1", true); err != nil {
		t.Fatalf("star b1: %v", err)
	}
	list, err := New(dir).ListLite()
	if err != nil || len(list) != 2 {
		t.Fatalf("ListLite after save/rename/star: %+v, err=%v", list, err)
	}
	if list[0].ID != "b2" || list[1].Name != "核心接口" || !list[1].Star {
		t.Fatalf("unexpected synced metadata: %+v", list)
	}
	// Clear(keepStar=true) 应只保留星标批次 b1
	if n, err := st.Clear(true); err != nil || n != 1 {
		t.Fatalf("Clear(true) = %d, %v", n, err)
	}
	list, err = New(dir).ListLite()
	if err != nil || len(list) != 1 || list[0].ID != "b1" {
		t.Fatalf("after Clear(true): %+v, err=%v", list, err)
	}
	// 索引文件损坏时应自动回退扫描并重建
	if err := os.WriteFile(filepath.Join(dir, "batches_index.json"), []byte("{corrupt"), 0o644); err != nil {
		t.Fatalf("corrupt index: %v", err)
	}
	list, err = New(dir).ListLite()
	if err != nil || len(list) != 1 || list[0].ID != "b1" {
		t.Fatalf("after corrupt fallback: %+v, err=%v", list, err)
	}
	// DeleteBatch 后应同步移除
	if err := st.DeleteBatch("b1"); err != nil {
		t.Fatalf("DeleteBatch: %v", err)
	}
	list, err = New(dir).ListLite()
	if err != nil || len(list) != 0 {
		t.Fatalf("after DeleteBatch: %+v, err=%v", list, err)
	}
}
