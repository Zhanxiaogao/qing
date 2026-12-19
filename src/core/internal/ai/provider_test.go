package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// sseServer 起一个假模型端点，按给定帧序列回 SSE。
func sseServer(t *testing.T, frames []string, onReq func(body map[string]any, hdr http.Header)) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if onReq != nil {
			raw, _ := io.ReadAll(r.Body)
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			onReq(m, r.Header)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, f := range frames {
			_, _ = io.WriteString(w, f+"\n\n")
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
		}
	}))
}

func TestStreamChatText(t *testing.T) {
	var gotBody map[string]any
	var gotAuth string
	srv := sseServer(t, []string{
		`data: {"choices":[{"delta":{"content":"He"}}]}`,
		`data: {"choices":[{"delta":{"content":"llo"}}]}`,
		`data: {"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2,"total_tokens":3}}`,
		`data: [DONE]`,
	}, func(b map[string]any, h http.Header) { gotBody = b; gotAuth = h.Get("Authorization") })
	defer srv.Close()

	c := NewClientWith(srv.Client())
	var deltas []string
	res, err := c.StreamChat(context.Background(),
		Profile{BaseURL: srv.URL, Model: "m1"},
		"sk-test",
		ChatRequest{Messages: []Message{{Role: RoleUser, Content: "hi"}}},
		func(d StreamDelta) {
			if d.Content != "" {
				deltas = append(deltas, d.Content)
			}
		})
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	if res.Content != "Hello" {
		t.Fatalf("Content = %q", res.Content)
	}
	if strings.Join(deltas, "") != "Hello" {
		t.Fatalf("增量回调 = %v", deltas)
	}
	if res.FinishReason != "stop" {
		t.Fatalf("FinishReason = %q", res.FinishReason)
	}
	if res.Usage == nil || res.Usage.TotalTokens != 3 {
		t.Fatalf("Usage = %+v", res.Usage)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if gotBody["model"] != "m1" || gotBody["stream"] != true {
		t.Fatalf("请求体不对: %+v", gotBody)
	}
}

func TestStreamChatToolCallsSplitAcrossFrames(t *testing.T) {
	srv := sseServer(t, []string{
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"read_file","arguments":"{\"pa"}}]}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"th\":\"a.txt\"}"}}]}}]}`,
		`data: {"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
		`data: [DONE]`,
	}, nil)
	defer srv.Close()

	c := NewClientWith(srv.Client())
	res, err := c.StreamChat(context.Background(),
		Profile{BaseURL: srv.URL, Model: "m1"}, "",
		ChatRequest{
			Messages: []Message{{Role: RoleUser, Content: "x"}},
			Tools:    []ToolDef{{Type: "function", Function: ToolSchema{Name: "read_file", Description: "d", Parameters: map[string]any{"type": "object"}}}},
		}, nil)
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	if len(res.ToolCalls) != 1 {
		t.Fatalf("ToolCalls 数量 = %d", len(res.ToolCalls))
	}
	tc := res.ToolCalls[0]
	if tc.ID != "call_1" || tc.Function.Name != "read_file" {
		t.Fatalf("ToolCall = %+v", tc)
	}
	if tc.Function.Arguments != `{"path":"a.txt"}` {
		t.Fatalf("拼接后的参数 = %q", tc.Function.Arguments)
	}
	if res.FinishReason != "tool_calls" {
		t.Fatalf("FinishReason = %q", res.FinishReason)
	}
}

func TestStreamChatHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"message":"bad key"}}`)
	}))
	defer srv.Close()
	c := NewClientWith(srv.Client())
	_, err := c.StreamChat(context.Background(), Profile{BaseURL: srv.URL, Model: "m"}, "", ChatRequest{}, nil)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("应报 401，得到 %v", err)
	}
}

func TestStreamChatInlineError(t *testing.T) {
	srv := sseServer(t, []string{`data: {"error":{"message":"rate limited","type":"rate_limit"}}`}, nil)
	defer srv.Close()
	c := NewClientWith(srv.Client())
	_, err := c.StreamChat(context.Background(), Profile{BaseURL: srv.URL, Model: "m"}, "", ChatRequest{}, nil)
	if err == nil || !strings.Contains(err.Error(), "rate limited") {
		t.Fatalf("应透出错误帧，得到 %v", err)
	}
}

func TestChatEndpoint(t *testing.T) {
	cases := map[string]string{
		"https://api.openai.com/v1":     "https://api.openai.com/v1/chat/completions",
		"https://api.openai.com/v1/":    "https://api.openai.com/v1/chat/completions",
		"http://localhost:11434/v1":     "http://localhost:11434/v1/chat/completions",
		"https://x/v1/chat/completions": "https://x/v1/chat/completions",
	}
	for in, want := range cases {
		got, err := chatEndpoint(in)
		if err != nil || got != want {
			t.Fatalf("chatEndpoint(%q) = %q, %v（want %q）", in, got, err, want)
		}
	}
	if _, err := chatEndpoint("  "); err == nil {
		t.Fatal("空 BaseURL 应报错")
	}
}

func TestPingProfile(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[]}`)
	}))
	defer srv.Close()
	if err := NewClientWith(srv.Client()).PingProfile(context.Background(), Profile{BaseURL: srv.URL, Model: "m"}, "k"); err != nil {
		t.Fatalf("PingProfile: %v", err)
	}
}

func TestStreamChatReasoningAndAlias(t *testing.T) {
	srv := sseServer(t, []string{
		`data: {"choices":[{"delta":{"reasoning_content":"先分析"}}]}`,
		`data: {"choices":[{"delta":{"reasoning":"再校验"}}]}`,
		`data: {"choices":[{"delta":{"reasoning_content":"优先字段","reasoning":"应被忽略"}}]}`,
		`data: {"choices":[{"delta":{"content":"结论"},"finish_reason":"stop"}]}`,
		`data: [DONE]`,
	}, nil)
	defer srv.Close()

	var rsns []string
	var texts []string
	res, err := NewClientWith(srv.Client()).StreamChat(
		context.Background(),
		Profile{BaseURL: srv.URL, Model: "m1"},
		"",
		ChatRequest{Messages: []Message{{Role: RoleUser, Content: "hi"}}},
		func(d StreamDelta) {
			if d.Reasoning != "" {
				rsns = append(rsns, d.Reasoning)
			}
			if d.Content != "" {
				texts = append(texts, d.Content)
			}
		},
	)
	if err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	wantRsn := "先分析再校验优先字段"
	if res.Reasoning != wantRsn || strings.Join(rsns, "") != wantRsn {
		t.Fatalf("Reasoning 不符: res=%q deltas=%v want=%q", res.Reasoning, rsns, wantRsn)
	}
	if res.Content != "结论" || strings.Join(texts, "") != "结论" {
		t.Fatalf("Content 不符: res=%q deltas=%v", res.Content, texts)
	}
}
