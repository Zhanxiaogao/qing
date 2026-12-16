package uisrv

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"qing/core/internal/history"
	"qing/core/internal/proxy"
)

// AI 上下文补正文与全来源定位的关键不变量：
// - 文件标签/历史批次的会话能按 batch + id 回源；
// - 摘要里没有正文时，能从内存副本或落盘文件补出来；
// - 二进制正文不硬塞乱码，而是如实标注类型与大小。

func TestAIActiveSourcesDedupAndIgnoreFav(t *testing.T) {
	refs := []aiFlowRef{
		{ID: "1", Batch: "fav"},
		{ID: "2", Batch: "fav:work"},
		{ID: "3"},
		{ID: "4", Batch: "file:abc"},
		{ID: "5", Batch: "file:abc"},
		{ID: "6", Batch: "run-1"},
	}
	got := aiActiveSources(refs)
	want := []string{"file:abc", "run-1"}
	if len(got) != len(want) {
		t.Fatalf("来源去重结果不对: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("来源顺序/内容不对: %v", got)
		}
	}
}

func TestResolveAIFlowFromImportTabAndHistory(t *testing.T) {
	s := newTestServerWithProxy(t)
	tab, err := s.importTabs.OpenMemory(`[{"id":"x","method":"GET","url":"http://file.test/a","respBody":"from-file"}]`, "mem", "flow")
	if err != nil {
		t.Fatalf("内存导入失败: %v", err)
	}
	f := s.resolveAIFlow(aiFlowRef{ID: "f-1", Batch: tab.ID})
	if f == nil || f.URL != "http://file.test/a" {
		t.Fatalf("文件标签回源失败: %+v", f)
	}

	h := history.New(t.TempDir())
	s.hist = h
	if _, _, err := h.Save(history.SaveInput{
		AppRunID:  "run-ai",
		StartedAt: 1000,
		Flows: []history.FlowInput{{Flow: &proxy.Flow{
			ID: "h1", Method: "POST", URL: "http://hist.test/api", ReqBody: "body",
		}}},
	}); err != nil {
		t.Fatalf("写历史失败: %v", err)
	}
	hf := s.resolveAIFlow(aiFlowRef{ID: "h1", Batch: "run-ai"})
	if hf == nil || hf.URL != "http://hist.test/api" {
		t.Fatalf("历史批次回源失败: %+v", hf)
	}
	// 收藏批次只给 id：兜底要能跨历史批次找到。
	if got := s.resolveAIFlow(aiFlowRef{ID: "h1", Batch: "fav"}); got == nil {
		t.Fatal("收藏批次兜底查找失败")
	}
}

func TestFlowToViewWithBodyMemoryAndBinary(t *testing.T) {
	s := newTestServerWithProxy(t)

	v := s.flowToViewWithBody(&proxy.Flow{
		ID: "a", Method: "POST", URL: "http://e/", ReqBody: "req-text", ReqContentType: "text/plain",
		RespBody: "resp-text", RespContentType: "application/json",
	}, aiContextBodyLimit)
	if v.ReqBody != "req-text" || v.RespBody != "resp-text" {
		t.Fatalf("文本正文未保留: %+v", v)
	}

	v2 := s.flowToViewWithBody(&proxy.Flow{
		ID: "b", Method: "GET", URL: "http://e/img",
		RespContentType: "image/png",
		RespBodyBase64:  base64.StdEncoding.EncodeToString([]byte{0x00, 0x01, 0xff}),
	}, aiContextBodyLimit)
	if !strings.Contains(v2.RespBody, "二进制响应体") || !strings.Contains(v2.RespBody, "3 字节") {
		t.Fatalf("二进制响应体应如实标注: %q", v2.RespBody)
	}
}

func TestFlowToViewWithBodyDecodesSpooledGzip(t *testing.T) {
	s := newTestServerWithProxy(t)
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte("decoded-body")); err != nil {
		t.Fatalf("gzip 写入失败: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("gzip 关闭失败: %v", err)
	}
	path := filepath.Join(t.TempDir(), "resp.bin")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("写落盘正文失败: %v", err)
	}

	v := s.flowToViewWithBody(&proxy.Flow{
		ID: "g1", Method: "GET", URL: "http://e/gz",
		RespHeaders:     [][2]string{{"Content-Type", "text/plain"}, {"Content-Encoding", "gzip"}},
		RespContentType: "text/plain",
		RespBodyFile:    path,
	}, aiContextBodyLimit)
	if v.RespBody != "decoded-body" {
		t.Fatalf("落盘 gzip 正文应解码为文本，实际 %q", v.RespBody)
	}
}

func TestAIBuildContextFromRefsFallsBackToInlineSummary(t *testing.T) {
	s := newTestServerWithProxy(t)
	fallback, _ := json.Marshal([]*proxy.Flow{{
		ID: "missing", Method: "GET", URL: "http://fallback.test/x", RespBody: "inline-body",
	}})
	block := s.aiBuildContextFromRefs([]aiFlowRef{{ID: "missing", Batch: "run-none"}}, fallback, aiContextBodyLimit)
	if !strings.Contains(block, "http://fallback.test/x") || !strings.Contains(block, "inline-body") {
		t.Fatalf("后端未找到时应使用内联摘要补位: %q", block)
	}
}

func TestReadOtherFlowsPrefersActiveSource(t *testing.T) {
	s := newTestServerWithProxy(t)
	tab, err := s.importTabs.OpenMemory(`[
		{"id":"a","method":"GET","url":"http://src.test/one"},
		{"id":"b","method":"GET","url":"http://src.test/two"}
	]`, "mem", "flow")
	if err != nil {
		t.Fatalf("内存导入失败: %v", err)
	}

	tool := s.aiToolReadOtherFlows([]string{tab.ID})
	args, _ := json.Marshal(map[string]any{"limit": 10})
	out, err := tool.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("工具执行失败: %v", err)
	}
	if !strings.Contains(out, "http://src.test/one") || !strings.Contains(out, "http://src.test/two") {
		t.Fatalf("应优先检索本轮来源，实际 %q", out)
	}
	if strings.Contains(out, "http://other.test") {
		t.Fatal("不应混入来源之外的会话")
	}

	// 显式 source=live 时不走 activeSources（这里实时列表为空 ⇒ 空结果）。
	liveArgs, _ := json.Marshal(map[string]any{"source": "live"})
	if out, _ := tool.Run(context.Background(), liveArgs); !strings.Contains(out, "没有匹配的会话") {
		t.Fatalf("live 空列表结果不对: %q", out)
	}
}
