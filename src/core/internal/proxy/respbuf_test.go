package proxy

// 回归测试：**分块传输（长度未知）的响应体改写**。
//
// # 缺陷背景
//
// 响应体改写 / 响应断点 / 响应脚本都要求拿到**完整正文**，而旧门控写死成
// `resp.ContentLength >= 0 && <= maxBodyCapture` —— 长度未知（上游 chunked，
// 或 h2 上游没给 content-length）的响应被**直接判为「无法整读」**，规则静默失效。
// 现代动态接口（Nginx 动态内容、gzip 流式、反代未缓冲、HTTP/2 上游）大量是分块，
// 于是用户看到「部分重写不生效」。
//
// # 本次守住的三件事
//
// 1. 分块响应命中的 body 规则**必须生效**（修复前必红）；
// 2. 放弃缓冲（超上限 / 超时）时**字节零丢失**（Pre + Rest 拼起来 == 原始正文）；
// 3. 流式类型（SSE）/ 204·304 不进入缓冲。
//
// 顺带守住 `isSelfServerIP`：抓到的「远端 IP」若是本机自己（走上游代理 / 本地映射
// 时会这样），绝不能冒充成「服务器IP」显示 —— 用户 明确要求。

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ---- 可控的「长度未知」响应体 ----

type bodyStep struct {
	data []byte
	wait time.Duration
	err  error
}

type scriptedBody struct {
	steps []bodyStep
	i     int
	cur   []byte
}

func (b *scriptedBody) Read(p []byte) (int, error) {
	for len(b.cur) == 0 {
		if b.i >= len(b.steps) {
			return 0, io.EOF
		}
		s := b.steps[b.i]
		b.i++
		if s.wait > 0 {
			time.Sleep(s.wait)
		}
		if s.err != nil {
			return 0, s.err
		}
		b.cur = s.data
	}
	n := copy(p, b.cur)
	b.cur = b.cur[n:]
	return n, nil
}

func (b *scriptedBody) Close() error { return nil }

func unknownLenResp(b io.ReadCloser) *http.Response {
	// ContentLength = -1 就是「长度未知」在 net/http 里的表示
	return &http.Response{StatusCode: 200, Body: b, ContentLength: -1}
}

func drainRest(t *testing.T, rc io.ReadCloser) []byte {
	t.Helper()
	defer rc.Close()
	got, err := io.ReadAll(rc)
	if err != nil && err != io.EOF {
		t.Fatalf("读剩余流失败：%v", err)
	}
	return got
}

// ---- 单测：先缓冲后决定的四种结局 ----

// 读得完 → 拿到完整正文（正常改写路径）。
func TestBufferUnknownRespBodyCompleteRead(t *testing.T) {
	s := newTestServer(1024)
	body := []byte("hello-chunked-world")
	resp := unknownLenResp(&scriptedBody{steps: []bodyStep{
		{data: body[:5]},
		{data: body[5:12]},
		{data: body[12:]},
	}})

	r := s.bufferUnknownRespBody(resp)
	if !r.Complete {
		t.Fatalf("应当拿到完整正文，实际 Complete=false（Pre=%d 字节，GaveUp=%v）", len(r.Pre), r.GaveUp)
	}
	if string(r.Body) != string(body) {
		t.Fatalf("正文 = %q，want %q", r.Body, body)
	}
	if r.Rest != nil {
		t.Fatal("Complete 时不应返回剩余流")
	}
}

// 超过上限 → 放弃缓冲，但必须零丢失（Pre + Rest == 原始正文）。
func TestBufferUnknownRespBodyExceedsCapKeepsAllBytes(t *testing.T) {
	const cap = 64
	s := newTestServer(cap)
	total := make([]byte, 200)
	for i := range total {
		total[i] = byte('a' + i%26)
	}
	resp := unknownLenResp(&scriptedBody{steps: []bodyStep{
		{data: total[:50]},
		{data: total[50:120]},
		{data: total[120:]},
	}})

	r := s.bufferUnknownRespBody(resp)
	if r.Complete {
		t.Fatal("超过上限时不应判定为完整正文（否则会按截断内容改写并回写）")
	}
	if !r.Trunc {
		t.Fatal("超过上限时应置 Trunc")
	}
	if int64(len(r.Pre)) < cap {
		t.Fatalf("已缓冲 %d 字节，应至少读到上限 %d", len(r.Pre), cap)
	}
	got := append(append([]byte(nil), r.Pre...), drainRest(t, r.Rest)...)
	if string(got) != string(total) {
		t.Fatalf("字节丢失：Pre+Rest = %d 字节，want %d", len(got), len(total))
	}
}

// 首字节迟迟不来（长轮询）→ 放弃缓冲，但必须零丢失。
func TestBufferUnknownRespBodyFirstByteTimeoutKeepsAllBytes(t *testing.T) {
	s := newTestServer(1024)
	s.respBufFirstByte = 60 * time.Millisecond
	s.respBufTotal = time.Second

	body := []byte("late-but-intact")
	resp := unknownLenResp(&scriptedBody{steps: []bodyStep{
		{wait: 250 * time.Millisecond, data: body},
	}})

	r := s.bufferUnknownRespBody(resp)
	if r.Complete {
		t.Fatal("首字节超时不应判定为完整正文")
	}
	if !r.GaveUp {
		t.Fatal("首字节超时应置 GaveUp（提示文案要区分「慢」与「大」）")
	}
	got := append(append([]byte(nil), r.Pre...), drainRest(t, r.Rest)...)
	if string(got) != string(body) {
		t.Fatalf("字节丢失：%q，want %q", got, body)
	}
}

// 已经开始吐但太慢 → 放弃缓冲，但必须零丢失。
func TestBufferUnknownRespBodyTotalTimeoutKeepsAllBytes(t *testing.T) {
	s := newTestServer(1024)
	s.respBufFirstByte = 200 * time.Millisecond
	s.respBufTotal = 60 * time.Millisecond

	first := []byte("head-")
	rest := []byte("tail-after-slow")
	resp := unknownLenResp(&scriptedBody{steps: []bodyStep{
		{data: first},
		{wait: 250 * time.Millisecond, data: rest},
	}})

	r := s.bufferUnknownRespBody(resp)
	if r.Complete {
		t.Fatal("总缓冲超时不应判定为完整正文")
	}
	if !r.GaveUp {
		t.Fatal("总缓冲超时应置 GaveUp")
	}
	if string(r.Pre) != string(first) {
		t.Fatalf("已缓冲 = %q，want %q", r.Pre, first)
	}
	got := append(append([]byte(nil), r.Pre...), drainRest(t, r.Rest)...)
	if string(got) != string(first)+string(rest) {
		t.Fatalf("字节丢失：%q，want %q", got, string(first)+string(rest))
	}
}

// 上游中途断流 → 不能把半截正文当完整正文用（那会被规则改写后按完整响应回写）。
func TestBufferUnknownRespBodyUpstreamErrorNotComplete(t *testing.T) {
	s := newTestServer(1024)
	resp := unknownLenResp(&scriptedBody{steps: []bodyStep{
		{data: []byte("partial")},
		{err: io.ErrUnexpectedEOF},
	}})

	r := s.bufferUnknownRespBody(resp)
	if r.Complete {
		t.Fatal("上游断流时不能判定为完整正文")
	}
	got := append(append([]byte(nil), r.Pre...), drainRest(t, r.Rest)...)
	if string(got) != "partial" {
		t.Fatalf("断流前的字节丢了：%q", got)
	}
}

// ---- 单测：判定表 ----

func TestIsStreamingContentType(t *testing.T) {
	streaming := []string{
		"text/event-stream",
		"text/event-stream; charset=utf-8",
		"application/x-ndjson",
		"application/stream+json",
		"multipart/x-mixed-replace; boundary=xx",
	}
	for _, ct := range streaming {
		if !isStreamingContentType(ct) {
			t.Errorf("%q 应判为流式（不缓冲）", ct)
		}
	}
	notStreaming := []string{"", "application/json", "text/html; charset=utf-8", "text/plain", "application/javascript"}
	for _, ct := range notStreaming {
		if isStreamingContentType(ct) {
			t.Errorf("%q 不应判为流式", ct)
		}
	}
}

func TestRespAllowsBody(t *testing.T) {
	cases := []struct {
		code int
		want bool
	}{
		{200, true}, {204, false}, {304, false}, {100, false}, {101, false}, {302, true}, {500, true},
	}
	for _, c := range cases {
		if got := respAllowsBody(&http.Response{StatusCode: c.code}); got != c.want {
			t.Errorf("respAllowsBody(%d) = %v, want %v", c.code, got, c.want)
		}
	}
}

// isSelfServerIP：本机地址（回环 / 本机网卡）不得冒充「服务器IP」。
func TestIsSelfServerIP(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "::1", "0.0.0.0", ""} {
		if !isSelfServerIP(ip) {
			t.Errorf("%q 应判为本机自己", ip)
		}
	}
	for _, ip := range []string{"1.1.1.1", "8.8.8.8", "2606:4700:4700::1111"} {
		if isSelfServerIP(ip) {
			t.Errorf("%q 是公网地址，不应判为本机", ip)
		}
	}
	if isSelfServerIP("example.com") {
		t.Error("主机名不是 IP，不应判为本机")
	}
}

// ---- 端到端：分块响应必须能被 body 规则改写（修复前必红）----

// 只改内存、不落盘 —— 不用 SetRules 是为了避免测试往源码目录写 rules.json。
func setRulesInMemory(s *Server, rules []*Rule) {
	s.mu.Lock()
	s.rules = rules
	s.mu.Unlock()
	s.rebuildRulesCache()
}

// chunkedUpstream 起一个**必定分块传输**（无 Content-Length）的上游。
//
// 关键点是 `Flush`：Go 的 http.Server 在小响应上会自动补 Content-Length，
// 只有先 Flush（把响应头送出去）才会退化成 chunked —— 这正是要复现的场景。
func chunkedUpstream(t *testing.T, ct string, parts ...string) *httptest.Server {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", ct)
		w.WriteHeader(http.StatusOK)
		for i, p := range parts {
			_, _ = io.WriteString(w, p)
			if i == 0 {
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
		}
	}))
	t.Cleanup(up.Close)
	return up
}

func TestChunkedResponseBodyRuleApplies(t *testing.T) {
	up := chunkedUpstream(t, "application/json", `{"msg":"ORIG",`, `"n":1}`)

	s := newTestServer(512 * 1024)
	stubUpstream(s, up)
	setRulesInMemory(s, []*Rule{{
		Enabled:     true,
		Kind:        "response",
		Target:      "body",
		Op:          "replace",
		URLPattern:  "example.com",
		BodyMatch:   "ORIG",
		BodyReplace: "PATCHED",
	}})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://example.com/api", nil)
	s.handlePlainHTTP(rec, req)

	got := rec.Body.String()
	if !strings.Contains(got, "PATCHED") || strings.Contains(got, "ORIG") {
		t.Fatalf("分块响应的 body 规则未生效，客户端收到：%q", got)
	}
	// 改写之后必须重算长度头（否则客户端按旧长度读，会挂住或截断）
	if cl := rec.Header().Get("Content-Length"); cl != strconv.Itoa(len(got)) {
		t.Fatalf("Content-Length=%q，实际正文 %d 字节 —— 改写后长度头没重算", cl, len(got))
	}
}

// 分块 + 超过捕获上限 → 改写不生效（已提示），但**原始字节必须完整转发**。
func TestChunkedResponseOverCapForwardedIntact(t *testing.T) {
	const cap = 64
	long := strings.Repeat("0123456789", 40) // 400 字节，远超 cap
	up := chunkedUpstream(t, "text/plain", long[:100], long[100:250], long[250:])

	s := newTestServer(cap)
	stubUpstream(s, up)
	setRulesInMemory(s, []*Rule{{
		Enabled:     true,
		Kind:        "response",
		Target:      "body",
		Op:          "replace",
		URLPattern:  "example.com",
		BodyMatch:   "0123",
		BodyReplace: "XXXX",
	}})

	flowCh := s.Subscribe()
	defer s.Unsubscribe(flowCh)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://example.com/big", nil)
	s.handlePlainHTTP(rec, req)

	if got := rec.Body.String(); got != long {
		t.Fatalf("超上限的分块响应被改坏：收到 %d 字节，want %d（必须原样转发）", len(got), len(long))
	}
	flow := waitFlow(t, flowCh)
	if !flow.RespTruncated {
		t.Error("超上限时应标记 RespTruncated")
	}
	found := false
	for _, n := range flow.Notes {
		if strings.Contains(n, "分块传输") {
			found = true
		}
	}
	if !found {
		t.Errorf("超上限放弃缓冲时应留下提示，Notes=%v", flow.Notes)
	}
}

// SSE（text/event-stream）走流式类型，**不进入缓冲**：字节原样到达，且不留「改写未生效」提示。
func TestSSEResponseNotBuffered(t *testing.T) {
	events := "data: one\n\ndata: two\n\n"
	up := chunkedUpstream(t, "text/event-stream", "data: one\n\n", events[len("data: one\n\n"):])

	s := newTestServer(512 * 1024)
	stubUpstream(s, up)
	setRulesInMemory(s, []*Rule{{
		Enabled:     true,
		Kind:        "response",
		Target:      "body",
		Op:          "replace",
		URLPattern:  "example.com",
		BodyMatch:   "one",
		BodyReplace: "ONE",
	}})

	flowCh := s.Subscribe()
	defer s.Unsubscribe(flowCh)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://example.com/stream", nil)
	s.handlePlainHTTP(rec, req)

	if got := rec.Body.String(); got != events {
		t.Fatalf("SSE 正文应原样到达：%q，want %q", got, events)
	}
	flow := waitFlow(t, flowCh)
	for _, n := range flow.Notes {
		if strings.Contains(n, "分块传输") {
			t.Errorf("SSE 属于流式类型，不该提示「分块导致改写未生效」：Notes=%v", flow.Notes)
		}
	}
}
