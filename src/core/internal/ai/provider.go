package ai

// OpenAI Chat Completions 兼容客户端（流式 + 工具调用）。
//
// 为什么自写而不引第三方 SDK：
// - 本工程 go.mod 只有两个依赖，且要能 CGO_ENABLED=0 编；
// - 我们只需要「POST /chat/completions + 解析 SSE」这一条路径，
// 各家 SDK 反而把「自定义 BaseURL / 自定义请求头 / 自定义请求体字段」压得很难用，
// 而这几点恰恰是 SPEC §6.1「一定要完善」的诉求；
// - 自写约 200 行，可控。
//
// 出站策略（SPEC §6.5）：**直连、Proxy=nil**，不经过 qing 自身的代理，
// 否则 LLM 请求会出现在抓包列表里、甚至递归。

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// 角色常量。
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// Message 是对话里的一条消息。
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
	// Images 是随该条消息发送的图片（多模态）。⚠ `json:"-"`：
	// 线上形状由 WireMessages 单独构造（带图时 content 要变成 parts 数组），
	// 绝不能让 base64 经默认序列化漏到别处。
	Images []ImageRef `json:"-"`
}

// ToolCall 是模型请求调用某个工具。
type ToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type,omitempty"` // 恒为 "function"
	Function ToolCallFunction `json:"function"`
}

// ToolCallFunction 是工具调用的名字与参数（Arguments 是 JSON 字符串）。
type ToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolDef 是「告诉模型有哪些工具可用」的声明。
type ToolDef struct {
	Type     string     `json:"type"` // "function"
	Function ToolSchema `json:"function"`
}

// ToolSchema 是工具的 JSON Schema 描述。
type ToolSchema struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// Usage 是 token 用量。
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ChatRequest 是一次模型调用的入参（与厂商无关的部分）。
type ChatRequest struct {
	Model       string
	Messages    []Message
	Tools       []ToolDef
	Temperature *float64
	MaxTokens   *int
	// ReasoningEffort 是思考档位（OpenAI 兼容字段 reasoning_effort；值域由上游 /models 给出）。
	ReasoningEffort string
	// ExtraBody 会被**浅合并**进请求体（用于接各家私有字段）。
	ExtraBody map[string]any
	// Headers 是额外的请求头（例如 OpenRouter 的 HTTP-Referer）。
	Headers map[string]string
}

// StreamDelta 是流式过程中的一个增量（供 UI 即时渲染）。
// ⚠ 思考（Reasoning）与正文（Content）**必须分流**：早先版本把 reasoning_content
// 当成正文塞进 Content，导致「思考过程和答案混在同一个气泡里」。
type StreamDelta struct {
	Content   string
	Reasoning string
	ToolCalls []ToolCallDelta
}

// ToolCallDelta 是工具调用的增量片段。
type ToolCallDelta struct {
	Index     int
	ID        string
	Name      string
	Arguments string
}

// StreamResult 是一次流式调用的最终汇总。
type StreamResult struct {
	Content      string
	Reasoning    string
	ToolCalls    []ToolCall
	FinishReason string
	Usage        *Usage
}

// Client 是兼容协议客户端。用 NewClient 构造。
type Client struct {
	hc *http.Client
}

// NewClient 构造一个**直连**（Proxy=nil）的客户端。
func NewClient() *Client {
	return &Client{
		hc: &http.Client{
			// 整次对话可能很长，不设总超时；由 ctx 控制（用户点「停止」/ 审批超时）。
			Transport: &http.Transport{Proxy: nil},
		},
	}
}

// NewClientWith 用于测试注入（例如 httptest 的 client）。
func NewClientWith(hc *http.Client) *Client {
	if hc == nil {
		return NewClient()
	}
	return &Client{hc: hc}
}

// chatEndpoint 把 BaseURL 拼成 chat/completions 端点。
// 容忍 BaseURL 末尾带不带斜杠，也容忍它已带 /chat/completions。
func chatEndpoint(baseURL string) (string, error) {
	b := strings.TrimSpace(baseURL)
	if b == "" {
		return "", errors.New("BaseURL 为空")
	}
	b = strings.TrimRight(b, "/")
	if strings.HasSuffix(b, "/chat/completions") {
		return b, nil
	}
	return b + "/chat/completions", nil
}

// StreamChat 发一次流式对话请求。onDelta 可为 nil。
//
// 注意：本函数只负责「原生 function calling」这一种协议；
// 「模型不支持 tool calling 时降级文本协议」是上层（agent）的职责，见 SPEC §6.2。
func (c *Client) StreamChat(ctx context.Context, profile Profile, apiKey string, req ChatRequest, onDelta func(StreamDelta)) (StreamResult, error) {
	var res StreamResult
	endpoint, err := chatEndpoint(profile.BaseURL)
	if err != nil {
		return res, err
	}

	// Model 允许按调用覆盖；未给时用 profile 上配的模型。
	model := req.Model
	if model == "" {
		model = profile.Model
	}
	body := map[string]any{
		"model":    model,
		"messages": WireMessages(req.Messages),
		"stream":   true,
	}
	if len(req.Tools) > 0 {
		body["tools"] = req.Tools
		body["tool_choice"] = "auto"
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	if req.MaxTokens != nil {
		body["max_tokens"] = *req.MaxTokens
	}
	// 思考档位（仅当显式给了值；nil/空 = 不干预，交给上游默认）。
	if strings.TrimSpace(req.ReasoningEffort) != "" {
		body["reasoning_effort"] = req.ReasoningEffort
	}
	// 让厂商把 usage 放进流末尾（部分厂商忽略该字段，无害）。
	body["stream_options"] = map[string]any{"include_usage": true}
	for k, v := range req.ExtraBody { // 浅合并，允许覆盖上面任何键
		body[k] = v
	}

	buf, err := json.Marshal(body)
	if err != nil {
		return res, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return res, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}
	for k, v := range profile.Headers {
		httpReq.Header.Set(k, v)
	}
	for k, v := range req.Headers {
		httpReq.Header.Set(k, v)
	}

	resp, err := c.hc.Do(httpReq)
	if err != nil {
		return res, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		return res, fmt.Errorf("模型接口返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	return parseSSEStream(resp.Body, onDelta)
}

// chatChunk 是流式响应里单帧的形状（只取我们用得到的字段）。
type chatChunk struct {
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			// 部分 OpenAI 兼容网关使用 reasoning 而非 reasoning_content 承载思考流。
			Reasoning string `json:"reasoning"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *Usage `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error"`
}

// parseSSEStream 解析 SSE 流，边解边回调，最后汇总。
func parseSSEStream(r io.Reader, onDelta func(StreamDelta)) (StreamResult, error) {
	var res StreamResult
	// 工具调用按 index 累积（参数是分片到达的，必须拼接）。
	type acc struct {
		id   string
		name string
		args strings.Builder
	}
	accs := map[int]*acc{}
	var order []int

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		if payload == "[DONE]" {
			break
		}
		var ch chatChunk
		if err := json.Unmarshal([]byte(payload), &ch); err != nil {
			// 单帧解析失败不致命（有些厂商会夹注释帧），跳过。
			continue
		}
		if ch.Error != nil {
			return res, fmt.Errorf("模型返回错误: %s", ch.Error.Message)
		}
		if ch.Usage != nil {
			u := *ch.Usage
			res.Usage = &u
		}
		if len(ch.Choices) == 0 {
			continue
		}
		d := ch.Choices[0]
		if d.FinishReason != "" {
			res.FinishReason = d.FinishReason
		}
		var delta StreamDelta
		// 正文与思考**各走各的**（不要像早先那样把 reasoning_content 当正文）。
		if c := d.Delta.Content; c != "" {
			res.Content += c
			delta.Content = c
		}
		rc := d.Delta.ReasoningContent
		if rc == "" {
			rc = d.Delta.Reasoning
		}
		if rc != "" {
			res.Reasoning += rc
			delta.Reasoning = rc
		}
		for _, tc := range d.Delta.ToolCalls {
			a := accs[tc.Index]
			if a == nil {
				a = &acc{}
				accs[tc.Index] = a
				order = append(order, tc.Index)
			}
			if tc.ID != "" {
				a.id = tc.ID
			}
			if tc.Function.Name != "" {
				a.name = tc.Function.Name
			}
			a.args.WriteString(tc.Function.Arguments)
			delta.ToolCalls = append(delta.ToolCalls, ToolCallDelta{
				Index: tc.Index, ID: tc.ID, Name: tc.Function.Name, Arguments: tc.Function.Arguments,
			})
		}
		if onDelta != nil && (delta.Content != "" || delta.Reasoning != "" || len(delta.ToolCalls) > 0) {
			onDelta(delta)
		}
	}
	if err := sc.Err(); err != nil {
		return res, err
	}
	for _, idx := range order {
		a := accs[idx]
		res.ToolCalls = append(res.ToolCalls, ToolCall{
			ID:       a.id,
			Type:     "function",
			Function: ToolCallFunction{Name: a.name, Arguments: a.args.String()},
		})
	}
	return res, nil
}

// PingProfile 用最小请求探测一个 profile 是否可用（设置页的「测试连接」）。
// 不流式、只要一个 200 就够。
func (c *Client) PingProfile(ctx context.Context, profile Profile, apiKey string) error {
	endpoint, err := chatEndpoint(profile.BaseURL)
	if err != nil {
		return err
	}
	body := map[string]any{
		"model":      profile.Model,
		"messages":   []Message{{Role: RoleUser, Content: "ping"}},
		"max_tokens": 1,
	}
	buf, _ := json.Marshal(body)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buf))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	for k, v := range profile.Headers {
		req.Header.Set(k, v)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}

// ModelInfo 是上游 /models 里一条模型的（我们关心的）元数据。
//
// 「是否支持思考」与「思考档位」都**以上游为准**（不硬编码）：
// - SupportsReasoning 该模型是否支持思考
// - ReasoningSupportedEfforts 可选档位（如 ["low","high","max"]）
// - ReasoningDefaultEffort 默认档位
// - CanDisableThinking 能否关掉思考
//
// 依据：这些字段直接由上游给出；
// 且把非法档位塞进 `reasoning_effort` 会被网关拒绝（"the reasoning effort value is
// not supported by the current model"）⇒ 说明它确实是权威枚举，前端下拉应照它渲染。
type ModelInfo struct {
	ID                        string   `json:"id"`
	Name                      string   `json:"name,omitempty"`
	ContextLength             int      `json:"contextLength,omitempty"`
	MaxOutputTokens           int      `json:"maxOutputTokens,omitempty"`
	SupportsReasoning         bool     `json:"supportsReasoning"`
	CanDisableThinking        bool     `json:"canDisableThinking"`
	OnlyReasoning             bool     `json:"onlyReasoning"`
	ReasoningSupportedEfforts []string `json:"reasoningSupportedEfforts,omitempty"`
	ReasoningDefaultEffort    string   `json:"reasoningDefaultEffort,omitempty"`
	SupportsToolCall          bool     `json:"supportsToolCall"`
	SupportsImages            bool     `json:"supportsImages"`
	Credits                   string   `json:"credits,omitempty"`
	Description               string   `json:"description,omitempty"`
}

// upstreamModel 是上游 /models 的原始形状（字段名保持上游口径，便于对照）。
type upstreamModel struct {
	ID                        string   `json:"id"`
	Name                      string   `json:"name"`
	ContextLength             int      `json:"context_length"`
	MaxOutputTokens           int      `json:"max_output_tokens"`
	SupportsReasoning         bool     `json:"supports_reasoning"`
	CanDisableThinking        bool     `json:"can_disable_thinking"`
	OnlyReasoning             bool     `json:"only_reasoning"`
	ReasoningEffort           string   `json:"reasoning_effort"`
	ReasoningDefaultEffort    string   `json:"reasoning_default_effort"`
	ReasoningSupportedEfforts []string `json:"reasoning_supported_efforts"`
	SupportsToolCall          bool     `json:"supports_tool_call"`
	SupportsImages            bool     `json:"supports_images"`
	Credits                   string   `json:"credits"`
	Description               string   `json:"description"`
}

// modelsEndpoint 由 BaseURL 推出 /models 端点（容忍末尾斜杠与已带 /chat/completions）。
func modelsEndpoint(baseURL string) (string, error) {
	b := strings.TrimSpace(baseURL)
	if b == "" {
		return "", errors.New("BaseURL 为空")
	}
	b = strings.TrimRight(b, "/")
	b = strings.TrimSuffix(b, "/chat/completions")
	return b + "/models", nil
}

// ListModels 向上游拉取模型清单与能力元数据。
// 兼容两种返回：`{"data":[…]}` 与裸数组 `[…]`。
func (c *Client) ListModels(ctx context.Context, profile Profile, apiKey string) ([]ModelInfo, error) {
	endpoint, err := modelsEndpoint(profile.BaseURL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	for k, v := range profile.Headers {
		req.Header.Set(k, v)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var list []upstreamModel
	if err := json.Unmarshal(raw, &list); err != nil {
		var wrapper struct {
			Data []upstreamModel `json:"data"`
		}
		if err2 := json.Unmarshal(raw, &wrapper); err2 != nil {
			return nil, fmt.Errorf("解析模型清单失败: %v", err2)
		}
		list = wrapper.Data
	}
	out := make([]ModelInfo, 0, len(list))
	for _, m := range list {
		def := m.ReasoningDefaultEffort
		if def == "" {
			def = m.ReasoningEffort // 有些模型只有固定档位字段
		}
		out = append(out, ModelInfo{
			ID: m.ID, Name: m.Name,
			ContextLength: m.ContextLength, MaxOutputTokens: m.MaxOutputTokens,
			SupportsReasoning: m.SupportsReasoning, CanDisableThinking: m.CanDisableThinking,
			OnlyReasoning:             m.OnlyReasoning,
			ReasoningSupportedEfforts: m.ReasoningSupportedEfforts,
			ReasoningDefaultEffort:    def,
			SupportsToolCall:          m.SupportsToolCall, SupportsImages: m.SupportsImages,
			Credits: m.Credits, Description: m.Description,
		})
	}
	return out, nil
}
