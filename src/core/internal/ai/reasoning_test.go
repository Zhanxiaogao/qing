package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// ListModels：解析 `{"data":[…]}`，并把上游能力字段映射到 ModelInfo。
func TestListModelsWrapped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("路径 = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("缺 Authorization")
		}
		_, _ = io.WriteString(w, `{"data":[
		  {"id":"cn:x","name":"X","context_length":1000,"max_output_tokens":100,
		   "supports_reasoning":true,"can_disable_thinking":true,"only_reasoning":true,
		   "reasoning_supported_efforts":["low","high","max"],"reasoning_default_effort":"high",
		   "supports_tool_call":true,"credits":"x0.11"},
		  {"id":"cn:y","name":"Y","supports_reasoning":false,"reasoning_effort":"high"}
		]}`)
	}))
	defer srv.Close()

	got, err := NewClientWith(srv.Client()).ListModels(context.Background(), Profile{BaseURL: srv.URL + "/v1"}, "k")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("数量 = %d", len(got))
	}
	m := got[0]
	if m.ID != "cn:x" || !m.SupportsReasoning || !m.CanDisableThinking || !m.OnlyReasoning || !m.SupportsToolCall {
		t.Fatalf("能力字段不对: %+v", m)
	}
	if len(m.ReasoningSupportedEfforts) != 3 || m.ReasoningDefaultEffort != "high" {
		t.Fatalf("档位不对: %+v", m)
	}
	if m.ContextLength != 1000 || m.MaxOutputTokens != 100 {
		t.Fatalf("长度不对: %+v", m)
	}
	// 第二个只有固定档位字段 ⇒ 回填成默认档。
	if got[1].ReasoningDefaultEffort != "high" {
		t.Fatalf("固定档位未回填: %+v", got[1])
	}
}

// 兼容裸数组返回。
func TestListModelsBareArray(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `[{"id":"a"},{"id":"b"}]`)
	}))
	defer srv.Close()
	got, err := NewClientWith(srv.Client()).ListModels(context.Background(), Profile{BaseURL: srv.URL}, "")
	if err != nil || len(got) != 2 {
		t.Fatalf("ListModels = %v, %v", got, err)
	}
}

// 上游报错要透出。
func TestListModelsHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":"bad key"}`)
	}))
	defer srv.Close()
	if _, err := NewClientWith(srv.Client()).ListModels(context.Background(), Profile{BaseURL: srv.URL}, ""); err == nil {
		t.Fatal("应报错")
	}
}

func TestModelsEndpoint(t *testing.T) {
	cases := map[string]string{
		"https://api.x.com/v1":                  "https://api.x.com/v1/models",
		"https://api.x.com/v1/":                 "https://api.x.com/v1/models",
		"https://api.x.com/v1/chat/completions": "https://api.x.com/v1/models",
		"http://127.0.0.1:7863/v1":              "http://127.0.0.1:7863/v1/models",
	}
	for in, want := range cases {
		got, err := modelsEndpoint(in)
		if err != nil || got != want {
			t.Fatalf("modelsEndpoint(%q) = %q, %v（want %q）", in, got, err, want)
		}
	}
}

// 思考档位要进请求体；为空时不出现。
func TestStreamChatSendsReasoningEffort(t *testing.T) {
	srv := newSeqServer(t, []string{sseText("ok")}, nil)
	defer srv.Close()
	c := NewClientWith(srv.Client())

	if _, err := c.StreamChat(context.Background(), Profile{BaseURL: srv.URL, Model: "m"}, "",
		ChatRequest{Messages: []Message{{Role: RoleUser, Content: "x"}}, ReasoningEffort: "max"}, nil); err != nil {
		t.Fatalf("StreamChat: %v", err)
	}
	if got := srv.request(0)["reasoning_effort"]; got != "max" {
		t.Fatalf("reasoning_effort = %v", got)
	}

	if _, err := c.StreamChat(context.Background(), Profile{BaseURL: srv.URL, Model: "m"}, "",
		ChatRequest{Messages: []Message{{Role: RoleUser, Content: "x"}}}, nil); err != nil {
		t.Fatalf("StreamChat#2: %v", err)
	}
	if _, has := srv.request(1)["reasoning_effort"]; has {
		t.Fatal("未设档位时不应发送 reasoning_effort")
	}
}

// 显式关闭思考（Reasoning=false）⇒ agent 不带档位；nil ⇒ 带上。
func TestAgentReasoningGate(t *testing.T) {
	yes, no := true, false
	srv := newSeqServer(t, []string{sseText("a"), sseText("b")}, nil)
	defer srv.Close()

	mk := func(reasoning *bool) *Runner {
		r := NewRunner(NewClientWith(srv.Client()), NewRegistry())
		r.Profile = Profile{BaseURL: srv.URL, Model: "m", Reasoning: reasoning, ReasoningEffort: "high"}
		return r
	}
	if _, err := mk(&yes).Run(context.Background(), InitialMessages("s", "", "q")); err != nil {
		t.Fatalf("run yes: %v", err)
	}
	if got := srv.request(0)["reasoning_effort"]; got != "high" {
		t.Fatalf("开启思考应带档位，得到 %v", got)
	}
	if _, err := mk(&no).Run(context.Background(), InitialMessages("s", "", "q")); err != nil {
		t.Fatalf("run no: %v", err)
	}
	if _, has := srv.request(1)["reasoning_effort"]; has {
		t.Fatal("关闭思考不应带档位")
	}
}

// 配置往返：reasoning / reasoningEffort 能存能读、且公开形态带上。
func TestProfileReasoningRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := NewStoreInDir(dir)
	yes := true
	profiles := []Profile{{ID: "p1", Name: "n", BaseURL: "https://x/v1", Model: "m", Reasoning: &yes, ReasoningEffort: "low"}}
	snap, err := s.Update(UpdateInput{Profiles: &profiles})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	p := snap.Profiles[0]
	if p.Reasoning == nil || !*p.Reasoning || p.ReasoningEffort != "low" {
		t.Fatalf("公开形态丢失: %+v", p)
	}
	got, _ := NewStoreInDir(dir).GetProfile("p1")
	if got.Reasoning == nil || !*got.Reasoning || got.ReasoningEffort != "low" {
		t.Fatalf("重载丢失: %+v", got)
	}
}

var _ = json.Marshal
