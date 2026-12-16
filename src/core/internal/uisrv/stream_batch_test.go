package uisrv

import (
	"encoding/json"
	"net/http/httptest"
	"qing/core/internal/proxy"
	"strings"
	"testing"
)

func TestWriteSSEBatchAndStripTLS(t *testing.T) {
	f1 := &proxy.Flow{
		ID: "101", Method: "GET", URL: "https://a.test/1", Host: "a.test", Path: "/1", StatusCode: 200,
		TLS: &proxy.TLSInfo{Version: "TLS 1.3", CipherSuite: "TLS_AES_128_GCM_SHA256"},
	}
	f2 := &proxy.Flow{
		ID: "102", Method: "POST", URL: "https://a.test/2", Host: "a.test", Path: "/2", StatusCode: 201,
		TLS: &proxy.TLSInfo{Version: "TLS 1.3"},
	}

	// 1) 兼容模式（useBatchEvent=false）：单条原样输出
	recLegacy := httptest.NewRecorder()
	if err := writeSSEBatch(recLegacy, recLegacy, []*proxy.Flow{f1}, false); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(recLegacy.Body.String(), "data: ") || !strings.Contains(recLegacy.Body.String(), `"tls"`) {
		t.Fatalf("兼容模式应保持原单条 data 帧与 tls 字段: %s", recLegacy.Body.String())
	}

	// 2) batch=1 单条模式：剥离 TLS 但不污染原 Flow 指针
	recSingle := httptest.NewRecorder()
	if err := writeSSEBatch(recSingle, recSingle, []*proxy.Flow{f1}, true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(recSingle.Body.String(), `"tls"`) {
		t.Fatalf("batch=1 单条帧应剥离 TLS: %s", recSingle.Body.String())
	}
	if f1.TLS == nil {
		t.Fatalf("stripStreamFlow 不应修改原 Flow.TLS")
	}

	// 3) batch=1 多条合推模式：输出 event: batch 与 JSON 数组
	recMulti := httptest.NewRecorder()
	if err := writeSSEBatch(recMulti, recMulti, []*proxy.Flow{f1, f2}, true); err != nil {
		t.Fatal(err)
	}
	out := recMulti.Body.String()
	if !strings.HasPrefix(out, "event: batch\ndata: [") {
		t.Fatalf("期望 event: batch 数组帧，实得: %s", out)
	}
	if strings.Contains(out, `"tls"`) {
		t.Fatalf("批量帧应剥离 TLS: %s", out)
	}
	jsonPart := strings.TrimSpace(strings.TrimPrefix(out, "event: batch\ndata: "))
	var got []*proxy.Flow
	if err := json.Unmarshal([]byte(jsonPart), &got); err != nil || len(got) != 2 || got[0].ID != "101" || got[1].ID != "102" {
		t.Fatalf("解析批量帧失败: got=%+v err=%v", got, err)
	}
}
