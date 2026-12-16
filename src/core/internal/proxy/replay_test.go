package proxy

// 重放 / 重发内核的测试。
//
// 重点在两个最容易静默出错的地方：
// 1. **请求体保真**：Flow.ReqBody 是展示文本（二进制被转义、压缩被解压），
// 拿它重放会发出「错的字节且不报错」。所以这里用真实 httptest 上游逐字节比对。
// 2. **护栏**：重放是第一个主动外发请求的功能，协议白名单、拦截名单、ws 会话、
// 被截断的请求体——每一条都要有明确结论，不能靠运气。

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestReplay_CheckTargetWhitelist(t *testing.T) {
	for _, ok := range []string{"http://a.com/x", "https://a.com:8443/x?y=1", "http://127.0.0.1:8080/p"} {
		if _, err := checkReplayTarget(ok); err != nil {
			t.Errorf("checkReplayTarget(%q) 应放行，实际 %v", ok, err)
		}
	}
	// file:// 能读本机文件、其余协议我们也没有正确处理的能力 —— 一律挡在门外
	for _, bad := range []string{"file:///c:/windows/win.ini", "ftp://a.com/x", "gopher://a.com/", "http://", "   "} {
		if _, err := checkReplayTarget(bad); err == nil {
			t.Errorf("checkReplayTarget(%q) 应拒绝", bad)
		}
	}
}

func TestReplay_SpecFromFlowPrefersRawBytes(t *testing.T) {
	// 纯文本：直接用展示文本，不带 base64（零额外开销）
	text := &Flow{Method: "POST", URL: "http://a.com/x", ReqBody: `{"a":1}`, ReqHeaders: [][2]string{{"A", "b"}}}
	if s := SpecFromFlow(text); s.Body != `{"a":1}` || s.BodyB64 != "" {
		t.Errorf("纯文本应走 Body：%+v", s)
	}

	// 有原始字节（二进制/压缩体）：必须优先用原始字节，且不再带文本体（否则两个字段打架）
	raw := []byte{0x00, 0xff, 0x01}
	bin := &Flow{Method: "POST", URL: "http://a.com/x", ReqBody: `\x00\xff\x01`,
		ReqBodyRawB64: base64.StdEncoding.EncodeToString(raw)}
	if s := SpecFromFlow(bin); s.BodyB64 != base64.StdEncoding.EncodeToString(raw) || s.Body != "" {
		t.Errorf("有原始字节时应优先用它：%+v", s)
	}

	// multipart：原始字节历史上存在 ReqBodyBase64，要能回落到它
	mp := &Flow{Method: "POST", URL: "http://a.com/x", ReqBody: "转义过的multipart",
		ReqBodyBase64: base64.StdEncoding.EncodeToString(raw)}
	if s := SpecFromFlow(mp); s.BodyB64 != base64.StdEncoding.EncodeToString(raw) {
		t.Errorf("multipart 应回落到 ReqBodyBase64：%+v", s)
	}

	if s := SpecFromFlow(nil); s.URL != "" {
		t.Error("nil 应返回空 spec")
	}
}

func TestReplay_TimeoutClamp(t *testing.T) {
	if got := replayTimeout(0); got != replayDefaultTimeout {
		t.Errorf("0 应取默认值，实际 %v", got)
	}
	if got := replayTimeout(10); got != replayMinTimeout {
		t.Errorf("过小应被抬到下限，实际 %v", got)
	}
	if got := replayTimeout(1 << 30); got != replayMaxTimeout {
		t.Errorf("过大应被压到上限，实际 %v", got)
	}
	if got := replayTimeout(5000); got != 5*time.Second {
		t.Errorf("正常值应原样，实际 %v", got)
	}
}

func TestReplay_SendsEditableRequestAndRecords(t *testing.T) {
	var gotBody, gotHeader string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		gotHeader = r.Header.Get("X-Edited")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer up.Close()

	s := newTestServer(512 * 1024)
	ch := s.Subscribe()

	f, err := s.Replay(ReplaySpec{
		Method: "POST",
		URL:    up.URL + "/api/x",
		// 「编辑并重发」的语义：用户改过的头与体就是最终发出去的东西
		Headers: [][2]string{{"X-Edited", "v1"}, {"Connection", "close"}},
		Body:    "hello",
	})
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}

	if gotHeader != "v1" || gotBody != "hello" {
		t.Fatalf("上游收到的与编辑内容不一致：header=%q body=%q", gotHeader, gotBody)
	}
	if f.StatusCode != http.StatusCreated || f.StatusText != "Created" {
		t.Errorf("状态没记录：%d %q", f.StatusCode, f.StatusText)
	}
	if f.RespBody != `{"ok":true}` {
		t.Errorf("响应体没记录：%q", f.RespBody)
	}
	if !f.Replay {
		t.Error("重放产生的新会话必须带 Replay 标记")
	}
	if f.Method != "POST" || f.ReqBody != "hello" || f.ReqBodySize != 5 {
		t.Errorf("请求侧记录不全：%+v", f)
	}
	if f.DurationMs < 0 || f.RespEndMs == 0 {
		t.Errorf("时间线没填：%+v", f)
	}
	// 逐跳头必须剥掉（Connection 不能泄漏给上游、也不该留在记录的请求头里）
	for _, kv := range f.ReqHeaders {
		if strings.EqualFold(kv[0], "Connection") {
			t.Errorf("Connection 属逐跳头，不该出现在记录里：%+v", f.ReqHeaders)
		}
	}
	// 上屏：订阅者应收到这条会话的**摘要**
	sum := waitFlow(t, ch)
	if sum.ID != f.ID {
		t.Fatalf("上屏的会话 id 不一致：%q vs %q", sum.ID, f.ID)
	}
	if !sum.Replay {
		t.Error("摘要里必须保留 Replay 标记（列表要据此显示「重放」）")
	}
	if sum.RespBody != "" || sum.ReqBody != "" {
		t.Error("摘要不该带 body")
	}
}

// TestReplay_BinaryBodyIsByteExact 是这一轮最关键的一条断言：
// 二进制体（gRPC 的 protobuf 就是）必须逐字节原样发出去。
// 若实现里误用了 Flow.ReqBody（转义后的展示文本），这里会立刻红。
func TestReplay_BinaryBodyIsByteExact(t *testing.T) {
	payload := []byte{0x00, 0x01, 0xff, 0xfe, 0x00, 0x7f, 0x80, 'A'}
	var got []byte
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		_, _ = io.WriteString(w, "ok")
	}))
	defer up.Close()

	s := newTestServer(512 * 1024)
	f, err := s.Replay(ReplaySpec{
		Method:  "POST",
		URL:     up.URL + "/grpc",
		BodyB64: base64.StdEncoding.EncodeToString(payload),
	})
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if len(got) != len(payload) {
		t.Fatalf("上游收到 %d 字节，期望 %d", len(got), len(payload))
	}
	for i := range payload {
		if got[i] != payload[i] {
			t.Fatalf("第 %d 字节被改动：0x%02x → 0x%02x（二进制体必须逐字节一致）", i, payload[i], got[i])
		}
	}
	// 记进 Flow 的原始字节也要在，否则下一步「再重放」就会掉精度
	if f.ReqBodyRawB64 != base64.StdEncoding.EncodeToString(payload) {
		t.Errorf("Flow 未保留原始请求字节：%q", f.ReqBodyRawB64)
	}
}

func TestReplay_BatchGuards(t *testing.T) {
	s := newTestServer(512 * 1024)
	// 用非 "f-" 前缀的 id，避免与 nextID 生成的 id 撞车
	s.publish(&Flow{ID: "src-ws", Method: "GET", URL: "http://a.com/ws", IsWebSocket: true})
	s.publish(&Flow{ID: "src-trunc", Method: "POST", URL: "http://a.com/up", ReqTruncated: true})
	s.publish(&Flow{ID: "src-bare", Method: "GET"}) // 没 URL、没头 = 只有摘要的会话

	res := s.ReplayIDs([]string{"src-ws", "src-trunc", "src-bare", "不存在"}, 4)

	if res.Total != 4 || res.OK != 0 || res.Failed != 4 {
		t.Fatalf("四条都该被挡下：%+v", res)
	}
	wants := map[string]string{
		"src-ws":    "WebSocket",
		"src-trunc": "截断",
		"src-bare":  "不完整",
		"不存在":       "不在内核里",
	}
	for _, r := range res.Results {
		want, ok := wants[r.ID]
		if !ok {
			t.Fatalf("意外的结果项：%+v", r)
		}
		if !strings.Contains(r.Error, want) {
			t.Errorf("%s 的拒绝理由应含 %q，实际 %q", r.ID, want, r.Error)
		}
	}
}

func TestReplay_BatchRunsAndKeepsOrder(t *testing.T) {
	// 并发重放时 handler 会被多个 goroutine 同时调用，计数必须用原子操作
	var hits atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		_, _ = io.WriteString(w, r.URL.Path)
	}))
	defer up.Close()

	s := newTestServer(512 * 1024)
	s.publish(&Flow{ID: "src-1", Method: "GET", URL: up.URL + "/1"})
	s.publish(&Flow{ID: "src-2", Method: "GET", URL: up.URL + "/2"})

	res := s.ReplayIDs([]string{"src-1", "src-2"}, 2)
	if res.OK != 2 || res.Failed != 0 {
		t.Fatalf("两条都该成功：%+v", res)
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("上游收到 %d 次请求，期望 2", got)
	}
	// 结果必须按**输入顺序**对齐，界面才能逐条汇报
	if res.Results[0].ID != "src-1" || res.Results[1].ID != "src-2" {
		t.Fatalf("结果顺序被打乱：%+v", res.Results)
	}
	for _, r := range res.Results {
		if r.FlowID == "" || s.FlowByID(r.FlowID) == nil {
			t.Errorf("重放产生的会话应能在内核里按 id 取到：%+v", r)
		}
	}
	// 空输入不该 panic
	if got := s.ReplayIDs(nil, 1); got.Total != 0 {
		t.Errorf("空输入：%+v", got)
	}
}

// 重放也要遵守 A13 的拦截名单 —— 那是访问控制，不是改写规则。
func TestReplay_HostGateRespected(t *testing.T) {
	s := newTestServer(512 * 1024)
	if err := s.SetHostAccess("blocked.example.com", ""); err != nil {
		t.Fatalf("SetHostAccess: %v", err)
	}
	_, err := s.Replay(ReplaySpec{Method: "GET", URL: "http://blocked.example.com/x"})
	if err == nil {
		t.Fatal("拦截名单里的主机不该被重放")
	}
	if !strings.Contains(err.Error(), "拦截") {
		t.Errorf("拒绝理由应说明是拦截名单，实际 %q", err.Error())
	}
}

// 上游连不上时，也要留下一条带 Error 的会话 —— 用户能在列表里看到失败原因。
func TestReplay_RecordsFailureFlow(t *testing.T) {
	s := newTestServer(512 * 1024)
	// 127.0.0.1:1 基本不可能有人监听
	f, err := s.Replay(ReplaySpec{Method: "GET", URL: "http://127.0.0.1:1/x", TimeoutMs: 1000})
	if err == nil {
		t.Skip("本机 127.0.0.1:1 竟然可连，跳过这条断言")
	}
	if f == nil {
		t.Fatal("失败时也应返回一条会话，便于界面展示原因")
	}
	if f.Error == "" {
		t.Error("失败会话必须带 Error")
	}
	if !f.Replay {
		t.Error("失败会话也要有 Replay 标记")
	}
	if s.FlowByID(f.ID) == nil {
		t.Error("失败会话也应进内核列表")
	}
}
