package proxy

import (
	"bytes"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditFix_IncognitoFlowTagging(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	s.SetIncognito(false)

	normal := &Flow{ID: s.nextID(), Method: "GET", URL: "https://example.com/before"}
	s.publish(normal)

	s.SetIncognito(true)
	inc := &Flow{ID: s.nextID(), Method: "GET", URL: "https://example.com/secret"}
	s.publishStarted(inc)

	// 在途请求完成前关闭无痕：完成帧仍必须继承无痕标记
	s.SetIncognito(false)
	inc.StatusCode = 200
	s.publish(inc)

	after := &Flow{ID: s.nextID(), Method: "GET", URL: "https://example.com/after"}
	s.publish(after)

	if got := s.FlowByID(normal.ID); got == nil || got.Incognito {
		t.Fatalf("normal flow before incognito should not be marked incognito")
	}
	if got := s.FlowByID(inc.ID); got == nil || !got.Incognito {
		t.Fatalf("in-flight flow started during incognito must remain incognito=true")
	}
	if got := s.FlowByID(after.ID); got == nil || got.Incognito {
		t.Fatalf("flow after turning off incognito should not be marked incognito")
	}
}

func TestAuditFix_SSEByteBudgetsAndMemAccounting(t *testing.T) {
	ss := newSSESession()

	// 1. 单事件连续多行 data 不应突破 maxSSEEventBytes
	chunk := "data: " + strings.Repeat("a", 256*1024) + "\n"
	for i := 0; i < 16; i++ {
		ss.Feed([]byte(chunk))
	}
	ss.Feed([]byte("\n"))
	events, _, total, _ := ss.snapshot(0)
	if total != 1 || len(events) != 1 {
		t.Fatalf("expected 1 event, got total=%d len=%d", total, len(events))
	}
	if len(events[0].Data) > maxSSEEventBytes {
		t.Fatalf("single SSE event exceeded budget: %d > %d", len(events[0].Data), maxSSEEventBytes)
	}

	// 2. 连续大事件触发整会话字节预算淘汰
	bigEv := "data: " + strings.Repeat("b", 512*1024) + "\n\n"
	for i := 0; i < 40; i++ {
		ss.Feed([]byte(bigEv))
	}
	_, _, _, dropped := ss.snapshot(0)
	if dropped == 0 {
		t.Fatalf("expected old SSE events to be dropped when exceeding session byte budget")
	}
	if ss.MemBytes() > maxSSESessionBytes+maxSSEEventBytes {
		t.Fatalf("SSE session memory exceeded expected upper bound: %d", ss.MemBytes())
	}

	// 3. flowMemBytes 必须计入 SSE 会话内存
	base := &Flow{ID: "f-1"}
	withSSE := &Flow{ID: "f-1", SSE: ss}
	if flowMemBytes(withSSE) <= flowMemBytes(base) {
		t.Fatalf("flowMemBytes did not account for SSE session bytes: with=%d base=%d", flowMemBytes(withSSE), flowMemBytes(base))
	}
}

func TestAuditFix_RewriteBodyTypeFileReadsRealBytes(t *testing.T) {
	tmp := t.TempDir()
	binPath := filepath.Join(tmp, "payload.bin")
	want := []byte{0x00, 0x01, 0x02, 'Q', 'I', 'N', 'G', 0xFF, 0xFE}
	if err := os.WriteFile(binPath, want, 0o644); err != nil {
		t.Fatal(err)
	}

	on := true
	s := New("127.0.0.1:0", nil)
	s.SetRules([]*Rule{
		{
			ID:         "r-req-file",
			Enabled:    true,
			Kind:       "request",
			Type:       typeReplaceRequest,
			URLPattern: "example.com/upload",
			BodyOn:     &on,
			BodyType:   bodyTypeFile,
			BodyValue:  binPath,
		},
		{
			ID:         "r-resp-file",
			Enabled:    true,
			Kind:       "response",
			Type:       typeReplaceResponse,
			URLPattern: "example.com/download",
			BodyOn:     &on,
			BodyType:   bodyTypeFile,
			BodyValue:  binPath,
		},
		{
			ID:         "r-resp-missing",
			Enabled:    true,
			Kind:       "response",
			Type:       typeReplaceResponse,
			URLPattern: "example.com/missing",
			BodyOn:     &on,
			BodyType:   bodyTypeFile,
			BodyValue:  filepath.Join(tmp, "nonexistent.bin"),
		},
	})

	// 请求替换应写入文件真实字节
	reqURL, _ := url.Parse("https://example.com/upload")
	req := &http.Request{Method: "POST", URL: reqURL, Header: make(http.Header)}
	fReq := &Flow{Method: "POST", URL: reqURL.String()}
	reqBody := []byte("original-req")
	s.applyRequestRules(fReq, req, &reqBody)
	if !bytes.Equal(reqBody, want) {
		t.Fatalf("request file body mismatch: got=%x want=%x", reqBody, want)
	}

	// 响应替换应写入文件真实字节
	fResp := &Flow{Method: "GET", URL: "https://example.com/download"}
	resp := &http.Response{StatusCode: 200, Header: make(http.Header)}
	respBody := []byte("original-resp")
	s.applyResponseRules(fResp, resp, &respBody)
	if !bytes.Equal(respBody, want) {
		t.Fatalf("response file body mismatch: got=%x want=%x", respBody, want)
	}

	// 文件缺失时不得把路径文本当正文发出，且应记录备注
	fMiss := &Flow{Method: "GET", URL: "https://example.com/missing"}
	respMiss := &http.Response{StatusCode: 200, Header: make(http.Header)}
	missBody := []byte("keep-original")
	s.applyResponseRules(fMiss, respMiss, &missBody)
	if string(missBody) != "keep-original" {
		t.Fatalf("missing file should keep original body, got %q", string(missBody))
	}
	if len(fMiss.Notes) == 0 {
		t.Fatalf("expected note when bodyType=file fails to read")
	}
}
