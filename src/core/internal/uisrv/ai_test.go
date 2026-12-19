package uisrv

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"qing/core/internal/ai"
	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

func newAIServerIn(t *testing.T, dir string) *Server {
	t.Helper()
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	p := proxy.New("127.0.0.1:0", cm)
	return New(p, cm, Config{ProxyType: "http", ListenIP: "127.0.0.1", Port: 9000, Theme: "dark"})
}

// fakeModel 起一个只说一句话的假模型端点。
func fakeModel(t *testing.T, reply string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		frame, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": reply}}}})
		_, _ = io.WriteString(w, "data: "+string(frame)+"\n\ndata: [DONE]\n\n")
	}))
}

func TestAIConfigDefaultsAndProfiles(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("linux 无密钥加密通道")
	}
	dir := t.TempDir()
	s := newAIServerIn(t, dir)

	// GET：默认值 + 预设 + 模板。
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodGet, "/api/ai/config", nil))
	if rec.Code != 200 {
		t.Fatalf("GET 状态码 = %d", rec.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("解析: %v", err)
	}
	if got["presets"] == nil || got["templates"] == nil {
		t.Fatalf("缺少 presets/templates: %s", rec.Body.String())
	}
	cfg := got["config"].(map[string]any)
	if cfg["defaultPermission"] != ai.PermApprove {
		t.Fatalf("默认权限档 = %v", cfg["defaultPermission"])
	}

	// 工作目录回退：设置里没填时后端要给出 effectiveWorkDir，供前端做占位提示。
	if got["effectiveWorkDir"] == nil || got["effectiveWorkDir"] == "" {
		t.Fatalf("缺少 effectiveWorkDir: %s", rec.Body.String())
	}

	// POST：新增一个带 Key 的 profile。
	body := `{"profiles":[{"id":"p1","name":"t","baseUrl":"https://x/v1","model":"m","apiKey":"sk-secret"}]}`
	rec2 := httptest.NewRecorder()
	s.handleAIConfig(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/config", strings.NewReader(body)))
	if rec2.Code != 200 {
		t.Fatalf("POST 状态码 = %d: %s", rec2.Code, rec2.Body.String())
	}
	if strings.Contains(rec2.Body.String(), "sk-secret") {
		t.Fatal("响应里回显了明文 Key")
	}
	if !strings.Contains(rec2.Body.String(), `"hasKey":true`) {
		t.Fatalf("hasKey 应为 true: %s", rec2.Body.String())
	}
	// 磁盘上不得出现明文。
	raw, _ := os.ReadFile(filepath.Join(dir, ai.AIConfigName))
	if strings.Contains(string(raw), "sk-secret") {
		t.Fatal("ai.json 里出现明文 Key")
	}
}

func TestAIChatNotConfigured(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	body := `{"conversationId":"c1","message":"hi"}`
	rec := httptest.NewRecorder()
	s.handleAIChat(rec, httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("未配置时应 400，得到 %d", rec.Code)
	}
}

func TestAIChatSSE(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)
	model := fakeModel(t, "你好世界")
	defer model.Close()

	// 配置 profile 指向假模型。
	body := `{"profiles":[{"id":"p1","name":"t","baseUrl":` + jsonStr(model.URL) + `,"model":"m","apiKey":"k"}],"activeProfile":"p1"}`
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("配置失败: %d %s", rec.Code, rec.Body.String())
	}

	chat := `{"conversationId":"c1","flowIds":[],"message":"你好"}`
	rec2 := httptest.NewRecorder()
	s.handleAIChat(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(chat)))
	if rec2.Code != 200 {
		t.Fatalf("chat 状态码 = %d: %s", rec2.Code, rec2.Body.String())
	}
	out := rec2.Body.String()
	for _, want := range []string{`"type":"meta"`, `你好世界`, `"type":"done"`, `"type":"end"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("SSE 缺少 %s：\n%s", want, out)
		}
	}
}

func jsonStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// captureModel 起一个「记录收到的 messages」的假模型端点。
func captureModel(t *testing.T, got *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if msgs, ok := m["messages"].([]any); ok {
			for _, mm := range msgs {
				if mp, ok := mm.(map[string]any); ok {
					if c, ok := mp["content"].(string); ok {
						*got += c + "\n"
					}
				}
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		frame, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": "ok"}}}})
		_, _ = io.WriteString(w, "data: "+string(frame)+"\n\ndata: [DONE]\n\n")
	}))
}

// 「历史批次」里的会话（后端实时列表里**没有**）必须也能进上下文 —— 靠前端内联的 `flows`。
func TestAIChatInlinesFlows(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)
	var got string
	model := captureModel(t, &got)
	defer model.Close()

	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config",
		strings.NewReader(`{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"model":"m","apiKey":"k"}],"activeProfile":"p1"}`)))
	if rec.Code != 200 {
		t.Fatalf("配置失败: %d %s", rec.Code, rec.Body.String())
	}

	body := `{"conversationId":"c1","flowIds":[],"message":"看看","permission":"readonly","flows":[` +
		`{"id":"h1","method":"GET","url":"https://hist.example.com/x","statusCode":200,"statusText":"OK",` +
		`"protocol":"http/1.1","respBody":"批次里的响应正文","reqBody":"批次里的请求正文"}]}`
	rec2 := httptest.NewRecorder()
	s.handleAIChat(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/chat", strings.NewReader(body)))
	if rec2.Code != 200 {
		t.Fatalf("chat 状态码 = %d: %s", rec2.Code, rec2.Body.String())
	}
	for _, want := range []string{"hist.example.com/x", "批次里的响应正文", "批次里的请求正文"} {
		if !strings.Contains(got, want) {
			t.Fatalf("模型没收到 %q —— 上下文注入失败。收到的 prompt：\n%s", want, got)
		}
	}
}

// 只给 id、后端查不到（等价于历史批次）⇒ 上下文为空（**记录现状**，这正是当初的缺陷）。
func TestAIChatUnknownFlowIDsGivesNoContext(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)
	var got string
	model := captureModel(t, &got)
	defer model.Close()

	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config",
		strings.NewReader(`{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"model":"m","apiKey":"k"}],"activeProfile":"p1"}`)))
	if rec.Code != 200 {
		t.Fatalf("配置失败: %d %s", rec.Code, rec.Body.String())
	}
	rec2 := httptest.NewRecorder()
	s.handleAIChat(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
		strings.NewReader(`{"conversationId":"c2","flowIds":["nope"],"message":"看看","permission":"readonly"}`)))
	if rec2.Code != 200 {
		t.Fatalf("chat 状态码 = %d", rec2.Code)
	}
	if strings.Contains(got, "nope") {
		t.Fatalf("不该凭空造出会话内容：\n%s", got)
	}
}

// fakeModelList 起一个假上游 /models。
func fakeModelList(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("路径 = %s", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"cn:deepseek-v4.1-flash","name":"Deepseek-V4.1-Flash","supports_reasoning":true,"reasoning_supported_efforts":["low","high","max"],"reasoning_default_effort":"high","supports_tool_call":true,"context_length":1000000}]}`)
	}))
}

// GET 用已存 profile；POST 用编辑器里现填的 baseUrl（新增 profile 还没保存的场景）。
func TestAIModelsEndpoint(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)
	up := fakeModelList(t)
	defer up.Close()

	body := `{"profiles":[{"id":"p1","name":"t","baseUrl":` + jsonStr(up.URL+"/v1") + `,"model":"m","apiKey":"k"}]}`
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("配置失败: %d %s", rec.Code, rec.Body.String())
	}

	rec2 := httptest.NewRecorder()
	s.handleAIModels(rec2, httptest.NewRequest(http.MethodGet, "/api/ai/models?profileId=p1", nil))
	if rec2.Code != 200 {
		t.Fatalf("GET models 状态码 = %d: %s", rec2.Code, rec2.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), "reasoningSupportedEfforts") {
		t.Fatalf("缺少档位字段: %s", rec2.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), "deepseek-v4.1-flash") {
		t.Fatalf("缺少模型: %s", rec2.Body.String())
	}

	rec3 := httptest.NewRecorder()
	s.handleAIModels(rec3, httptest.NewRequest(http.MethodPost, "/api/ai/models",
		strings.NewReader(`{"baseUrl":`+jsonStr(up.URL+"/v1")+`,"apiKey":"k"}`)))
	if rec3.Code != 200 {
		t.Fatalf("POST models 状态码 = %d: %s", rec3.Code, rec3.Body.String())
	}

	rec4 := httptest.NewRecorder()
	s.handleAIModels(rec4, httptest.NewRequest(http.MethodPost, "/api/ai/models", strings.NewReader(`{}`)))
	if rec4.Code != http.StatusBadRequest {
		t.Fatalf("空 baseUrl 应 400，得到 %d", rec4.Code)
	}
}

func TestAIConfig_SendModeAndNoSystemPrompt(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodGet, "/api/ai/config", nil))
	if rec.Code != 200 {
		t.Fatalf("GET /api/ai/config = %d", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	cfg := payload["config"].(map[string]any)
	if cfg["sendMode"] != ai.SendModeQueue {
		t.Fatalf("默认 sendMode = %v, want %s", cfg["sendMode"], ai.SendModeQueue)
	}
	if _, exists := cfg["systemPrompt"]; exists {
		t.Fatalf("PublicConfig 不应再暴露 systemPrompt: %s", rec.Body.String())
	}

	// 更新 sendMode 为 interrupt。
	rec2 := httptest.NewRecorder()
	s.handleAIConfig(rec2, httptest.NewRequest(http.MethodPut, "/api/ai/config", strings.NewReader(`{"sendMode":"interrupt"}`)))
	if rec2.Code != 200 {
		t.Fatalf("PUT sendMode = %d: %s", rec2.Code, rec2.Body.String())
	}
	if !strings.Contains(rec2.Body.String(), `"sendMode":"interrupt"`) {
		t.Fatalf("响应未更新 sendMode: %s", rec2.Body.String())
	}
}

func TestAISystemPrompt_DynamicSnapshotAndMultiTurnRefresh(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)

	var mu sync.Mutex
	var sysPrompts []string
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var m struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(raw, &m)
		for _, msg := range m.Messages {
			if msg.Role == "system" {
				mu.Lock()
				sysPrompts = append(sysPrompts, msg.Content)
				mu.Unlock()
				break
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		frame, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": "ok"}}}})
		_, _ = io.WriteString(w, "data: "+string(frame)+"\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()

	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config",
		strings.NewReader(`{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"model":"m","apiKey":"k"}],"activeProfile":"p1"}`)))
	if rec.Code != 200 {
		t.Fatalf("配置失败: %d", rec.Code)
	}

	// 首次对话：0 条重写规则。
	rec1 := httptest.NewRecorder()
	s.handleAIChat(rec1, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
		strings.NewReader(`{"conversationId":"conv-snap","message":"首次提问"}`)))
	if rec1.Code != 200 {
		t.Fatalf("首次对话失败: %d", rec1.Code)
	}

	// 对话中途新增 1 条重写规则。
	s.srv.SetRules([]*proxy.Rule{{ID: "r1", Enabled: true, URLPattern: "*a.com*"}})

	// 续聊时 conv.messages[0] 必须刷新为最新快照。
	rec2 := httptest.NewRecorder()
	s.handleAIChat(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
		strings.NewReader(`{"conversationId":"conv-snap","message":"继续提问"}`)))
	if rec2.Code != 200 {
		t.Fatalf("续聊失败: %d", rec2.Code)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(sysPrompts) != 2 {
		t.Fatalf("应收到 2 轮 system prompt，实际 %d", len(sysPrompts))
	}
	if !strings.Contains(sysPrompts[0], "【当前 qing 运行配置快照】") || !strings.Contains(sysPrompts[0], "重写(开,0条)") {
		t.Fatalf("第 1 轮快照缺失或条数不对：\n%s", sysPrompts[0])
	}
	if !strings.Contains(sysPrompts[1], "重写(开,1条)") {
		t.Fatalf("第 2 轮未刷新快照：\n%s", sysPrompts[1])
	}
}

func TestAIConv_ConcurrentInterruptSerializes(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)

	turn1Entered := make(chan struct{})
	var callMu sync.Mutex
	callCount := 0
	var activeConcurrent int
	var maxConcurrent int

	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callMu.Lock()
		callCount++
		n := callCount
		activeConcurrent++
		if activeConcurrent > maxConcurrent {
			maxConcurrent = activeConcurrent
		}
		callMu.Unlock()
		defer func() {
			callMu.Lock()
			activeConcurrent--
			callMu.Unlock()
		}()

		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		if n == 1 {
			frame, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": "半截输出"}}}})
			_, _ = io.WriteString(w, "data: "+string(frame)+"\n\n")
			if fl != nil {
				fl.Flush()
			}
			close(turn1Entered)
			// 阻塞等待被 /api/ai/stop 取消。
			<-r.Context().Done()
			return
		}
		frame, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": "插队回复"}}}})
		_, _ = io.WriteString(w, "data: "+string(frame)+"\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()

	rec := httptest.NewRecorder()
	s.handleAIConfig(rec, httptest.NewRequest(http.MethodPost, "/api/ai/config",
		strings.NewReader(`{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"model":"m","apiKey":"k"}],"activeProfile":"p1"}`)))
	if rec.Code != 200 {
		t.Fatalf("配置失败: %d", rec.Code)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		rec1 := httptest.NewRecorder()
		s.handleAIChat(rec1, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
			strings.NewReader(`{"conversationId":"conv-race","message":"慢问题"}`)))
	}()

	select {
	case <-turn1Entered:
	case <-time.After(3 * time.Second):
		t.Fatal("等待第 1 轮进入模型超时")
	}

	// 模拟前端插队：取消进行中的旧请求，同时立刻发起新的 chat 请求。
	var turn2Body string
	wg.Add(2)
	go func() {
		defer wg.Done()
		stopRec := httptest.NewRecorder()
		s.handleAIStop(stopRec, httptest.NewRequest(http.MethodPost, "/api/ai/stop",
			strings.NewReader(`{"conversationId":"conv-race"}`)))
	}()
	go func() {
		defer wg.Done()
		rec2 := httptest.NewRecorder()
		s.handleAIChat(rec2, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
			strings.NewReader(`{"conversationId":"conv-race","message":"插队问题"}`)))
		turn2Body = rec2.Body.String()
	}()

	wg.Wait()

	if maxConcurrent != 1 {
		t.Fatalf("同一对话不应并发跑两轮 Runner.Run，maxConcurrent=%d", maxConcurrent)
	}
	if !strings.Contains(turn2Body, "插队回复") {
		t.Fatalf("第 2 轮未正常完成: %s", turn2Body)
	}
	conv := s.aiConvFor("conv-race")
	conv.mu.Lock()
	msgs := append([]ai.Message{}, conv.messages...)
	conv.mu.Unlock()
	if len(msgs) < 3 {
		t.Fatalf("历史消息异常缺失: %+v", msgs)
	}
	last := msgs[len(msgs)-1]
	if last.Role != ai.RoleAssistant || !strings.Contains(last.Content, "插队回复") {
		t.Fatalf("末条历史应为插队回复: %+v", last)
	}
}

type sseCaptureWriter struct {
	mu      sync.Mutex
	header  http.Header
	code    int
	buf     strings.Builder
	onFlush func(snapshot string)
}

func newSSECaptureWriter(onFlush func(string)) *sseCaptureWriter {
	return &sseCaptureWriter{header: make(http.Header), onFlush: onFlush}
}

func (w *sseCaptureWriter) Header() http.Header { return w.header }
func (w *sseCaptureWriter) WriteHeader(code int) {
	w.mu.Lock()
	if w.code == 0 {
		w.code = code
	}
	w.mu.Unlock()
}
func (w *sseCaptureWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	if w.code == 0 {
		w.code = http.StatusOK
	}
	n, err := w.buf.Write(p)
	w.mu.Unlock()
	return n, err
}
func (w *sseCaptureWriter) Flush() {
	if w.onFlush == nil {
		return
	}
	w.mu.Lock()
	snap := w.buf.String()
	w.mu.Unlock()
	w.onFlush(snap)
}
func (w *sseCaptureWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

func TestAIChatPhaseEventsWaitingPrevAndCancel(t *testing.T) {
	dir := t.TempDir()
	s := newAIServerIn(t, dir)

	turn1Entered := make(chan struct{})
	turn1Release := make(chan struct{})
	var callMu sync.Mutex
	callCount := 0
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callMu.Lock()
		callCount++
		n := callCount
		callMu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		fl, _ := w.(http.Flusher)
		if n == 1 {
			frame, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": "t1-partial"}}}})
			_, _ = io.WriteString(w, "data: "+string(frame)+"\n\n")
			if fl != nil {
				fl.Flush()
			}
			close(turn1Entered)
			select {
			case <-r.Context().Done():
			case <-turn1Release:
			}
			return
		}
		frame, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": "ok-" + string(rune('0'+n))}}}})
		_, _ = io.WriteString(w, "data: "+string(frame)+"\n\ndata: [DONE]\n\n")
	}))
	defer model.Close()
	defer close(turn1Release)

	recCfg := httptest.NewRecorder()
	s.handleAIConfig(recCfg, httptest.NewRequest(http.MethodPost, "/api/ai/config",
		strings.NewReader(`{"profiles":[{"id":"p1","name":"t","baseUrl":`+jsonStr(model.URL)+`,"model":"m","apiKey":"k"}],"activeProfile":"p1"}`)))
	if recCfg.Code != 200 {
		t.Fatalf("配置失败: %d %s", recCfg.Code, recCfg.Body.String())
	}

	turn1Done := make(chan struct{})
	go func() {
		defer close(turn1Done)
		rec1 := httptest.NewRecorder()
		s.handleAIChat(rec1, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
			strings.NewReader(`{"conversationId":"conv-phase","message":"t1"}`)))
	}()

	select {
	case <-turn1Entered:
	case <-time.After(3 * time.Second):
		t.Fatal("等待第 1 轮进入模型超时")
	}

	// 第 2 轮在等锁期间必须立刻下发 waiting_prev，且客户端取消后不得泄露锁。
	waitingSeen2 := make(chan struct{}, 1)
	w2 := newSSECaptureWriter(func(snap string) {
		if strings.Contains(snap, `"phase":"waiting_prev"`) {
			select {
			case waitingSeen2 <- struct{}{}:
			default:
			}
		}
	})
	ctx2, cancel2 := context.WithCancel(context.Background())
	req2 := httptest.NewRequest(http.MethodPost, "/api/ai/chat",
		strings.NewReader(`{"conversationId":"conv-phase","message":"t2"}`)).WithContext(ctx2)
	turn2Done := make(chan struct{})
	go func() {
		defer close(turn2Done)
		s.handleAIChat(w2, req2)
	}()
	select {
	case <-waitingSeen2:
	case <-time.After(2 * time.Second):
		t.Fatalf("第 2 轮未在锁释放前下发 waiting_prev: %s", w2.String())
	}
	cancel2()
	select {
	case <-turn2Done:
	case <-time.After(2 * time.Second):
		t.Fatal("第 2 轮取消后未及时返回")
	}

	// 第 3 轮排队后停止第 1 轮，验证 phase 顺序完整。
	waitingSeen3 := make(chan struct{}, 1)
	w3 := newSSECaptureWriter(func(snap string) {
		if strings.Contains(snap, `"phase":"waiting_prev"`) {
			select {
			case waitingSeen3 <- struct{}{}:
			default:
			}
		}
	})
	turn3Done := make(chan struct{})
	go func() {
		defer close(turn3Done)
		s.handleAIChat(w3, httptest.NewRequest(http.MethodPost, "/api/ai/chat",
			strings.NewReader(`{"conversationId":"conv-phase","message":"t3"}`)))
	}()
	select {
	case <-waitingSeen3:
	case <-time.After(2 * time.Second):
		t.Fatalf("第 3 轮未下发 waiting_prev: %s", w3.String())
	}

	stopRec := httptest.NewRecorder()
	s.handleAIStop(stopRec, httptest.NewRequest(http.MethodPost, "/api/ai/stop",
		strings.NewReader(`{"conversationId":"conv-phase"}`)))

	select {
	case <-turn1Done:
	case <-time.After(3 * time.Second):
		t.Fatal("第 1 轮未停止")
	}
	select {
	case <-turn3Done:
	case <-time.After(3 * time.Second):
		t.Fatal("第 3 轮未完成（可能 runMu 泄露）")
	}

	out := w3.String()
	idxMeta := strings.Index(out, `"type":"meta"`)
	idxWait := strings.Index(out, `"phase":"waiting_prev"`)
	idxAsm := strings.Index(out, `"phase":"assembling_context"`)
	idxCall := strings.Index(out, `"phase":"calling_model"`)
	idxDone := strings.Index(out, `"type":"done"`)
	if !(idxMeta >= 0 && idxMeta < idxWait && idxWait < idxAsm && idxAsm < idxCall && idxCall < idxDone) {
		t.Fatalf("phase 顺序异常: meta=%d wait=%d asm=%d call=%d done=%d\n%s",
			idxMeta, idxWait, idxAsm, idxCall, idxDone, out)
	}
}
