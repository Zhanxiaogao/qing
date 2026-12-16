package proxy

// ：正文搜索补上「落盘全文」的单元测试。
//
// 背景：内存副本只有前 64KB（搜索缓存）/前 512KB（原文），更大的正文以前完全不参与搜索。
// 这里钉住两条：
// · 关键词只在落盘文件里（内存副本没有）⇒ 必须命中，且标记用了文件；
// · 文件里也没有 ⇒ 不命中（不能因为「读过文件」就误判）。

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFlowSearchMatcher_FileBodyBeyondMemory(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "resp.bin")
	body := strings.Repeat("x", 100*1024) + "NEEDLE_AT_END"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &Flow{
		ID:           "f-file-1",
		RespBody:     strings.Repeat("x", 64*1024), // 内存副本只有前 64KB
		RespBodySize: len(body),
		RespBodyKept: 64 * 1024,
		RespBodyFile: p,
	}
	m := NewFlowSearchMatcher(SearchQuery{Q: "needle_at_end", Fields: []string{"respBody"}})
	hit, used := m.Match(f, time.Now().Add(3*time.Second))
	if !hit {
		t.Fatalf("只在落盘文件里的关键词没有命中")
	}
	if !used {
		t.Fatalf("命中应标记 usedFile=true（说明读了落盘文件）")
	}
}

func TestFlowSearchMatcher_FileBodyMiss(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "resp.bin")
	body := strings.Repeat("x", 100*1024)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &Flow{
		ID:           "f-file-2",
		RespBody:     strings.Repeat("x", 64*1024),
		RespBodySize: len(body),
		RespBodyKept: 64 * 1024,
		RespBodyFile: p,
	}
	m := NewFlowSearchMatcher(SearchQuery{Q: "not_there", Fields: []string{"respBody"}})
	hit, used := m.Match(f, time.Now().Add(3*time.Second))
	if hit {
		t.Fatalf("文件里没有的关键词不应命中")
	}
	if used {
		t.Fatalf("未命中时也应标记 usedFile=true（确实读过文件）；实际 false")
	}
}

func TestFlowSearchMatcher_CompleteMemoryNoFileRead(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "resp.bin")
	if err := os.WriteFile(p, []byte("FILE_ONLY_NEEDLE"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &Flow{
		ID:           "f-file-3",
		RespBody:     "hello world",
		RespBodySize: len("hello world"),
		RespBodyKept: int64(len("hello world")),
		RespBodyFile: p,
	}
	m := NewFlowSearchMatcher(SearchQuery{Q: "file_only_needle", Fields: []string{"respBody"}})
	hit, used := m.Match(f, time.Now().Add(3*time.Second))
	if hit || used {
		t.Fatalf("内存副本完整时不应再读文件（hit=%v used=%v）", hit, used)
	}
}
