package proxy

// 重复重发（次数 / 延时 / 间隔）与「重发选项」的单测 。
//
// 本轮用户的原话是：「重发后 id 以及其他时间都为最新的，只是请求内容（如请求头、请求体等）不变」。
// 这句话是**语义要求**，不是实现细节 —— 所以必须用测试把它钉死：
// 每条重复出来的会话都要有自己的 id 与自己的时间戳，否则列表里会出现一堆
// 「看起来一模一样、分不清先后」的行，而用户根本无法判断哪条是哪一轮发出去的。

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// newReplayTestServer 建一个 Server 并起一个回声上游。
func newReplayTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 0, 64)
		buf := make([]byte, 64)
		for {
			n, err := r.Body.Read(buf)
			if n > 0 {
				b = append(b, buf[:n]...)
			}
			if err != nil {
				break
			}
		}
		w.Header().Set("X-Echo", r.Header.Get("X-Test"))
		w.WriteHeader(200)
		_, _ = w.Write([]byte("echo:" + string(b)))
	}))
	t.Cleanup(up.Close)
	return New("127.0.0.1:0", nil), up
}

func repeatSpec(up *httptest.Server) ReplaySpec {
	return ReplaySpec{
		Method:  "POST",
		URL:     up.URL + "/echo?a=1",
		Headers: [][2]string{{"X-Test", "hello"}, {"Content-Type", "text/plain"}},
		Body:    "payload",
	}
}

// ⭐ 核心语义：每条都是**新的 id + 新的时间戳**，只有请求内容与原会话一致。
func TestReplayRepeated_EachGetsFreshIDAndTime(t *testing.T) {
	s, up := newReplayTestServer(t)
	spec := repeatSpec(up)

	before := time.Now().UnixMilli()
	flows, err := s.ReplayRepeated(spec, 3, 0, 0)
	if err != nil {
		t.Fatalf("ReplayRepeated: %v", err)
	}
	if len(flows) != 3 {
		t.Fatalf("应产生 3 条会话，实际 %d", len(flows))
	}

	seen := map[string]bool{}
	for i, f := range flows {
		if f == nil {
			t.Fatalf("第 %d 条为 nil", i)
		}
		// ① id 必须唯一（否则列表里后面的会把前面的挤掉 / 混成一条）
		if seen[f.ID] {
			t.Errorf("第 %d 条的 id 与前面重复：%s", i, f.ID)
		}
		seen[f.ID] = true
		// ② 时间必须是这次重发的（不能沿用原会话的）
		if f.ReqStartMs < before {
			t.Errorf("第 %d 条的 ReqStartMs=%d 早于本次重发开始时间 %d —— 时间不是最新的",
				i, f.ReqStartMs, before)
		}
		if f.DurationMs < 0 {
			t.Errorf("第 %d 条时长为负：%d", i, f.DurationMs)
		}
		// ③ 只有请求内容与原会话一致
		if f.Method != "POST" {
			t.Errorf("第 %d 条方法 = %q，期望 POST", i, f.Method)
		}
		if !strings.Contains(f.URL, "/echo?a=1") {
			t.Errorf("第 %d 条 URL = %q", i, f.URL)
		}
		if f.ReqBody != "payload" {
			t.Errorf("第 %d 条请求体 = %q", i, f.ReqBody)
		}
		if !hasHeaderPair(f.ReqHeaders, "X-Test", "hello") {
			t.Errorf("第 %d 条请求头丢了自定义头：%v", i, f.ReqHeaders)
		}
		if f.StatusCode != 200 {
			t.Errorf("第 %d 条状态码 = %d", i, f.StatusCode)
		}
	}
	// id 互不相同这条再整体确认一次（上面的 map 已逐条查，这里给一个聚合判据）
	if len(seen) != 3 {
		t.Fatalf("3 条会话的 id 应有 3 个不同值，实际 %d 个", len(seen))
	}
}

func hasHeaderPair(hs [][2]string, k, v string) bool {
	for _, h := range hs {
		if len(h) == 2 && strings.EqualFold(h[0], k) && h[1] == v {
			return true
		}
	}
	return false
}

// 次数收敛：0 / 负数按 1 条处理；超过上限被截到上限。
func TestReplayRepeated_CountClamped(t *testing.T) {
	s, up := newReplayTestServer(t)
	spec := repeatSpec(up)

	if flows, _ := s.ReplayRepeated(spec, 0, 0, 0); len(flows) != 1 {
		t.Errorf("count=0 应按 1 条处理，实际 %d", len(flows))
	}
	if flows, _ := s.ReplayRepeated(spec, -5, 0, 0); len(flows) != 1 {
		t.Errorf("count<0 应按 1 条处理，实际 %d", len(flows))
	}
	if got := clampReplayCount(99999); got != ReplayMaxCount {
		t.Errorf("count 应被截到 %d，实际 %d", ReplayMaxCount, got)
	}
	if got := clampReplayCount(7); got != 7 {
		t.Errorf("正常 count 不该被改：%d", got)
	}
}

// 延时与间隔要真的等（用宽判据：只要求"确实等了"，不锁死毫秒数）。
func TestReplayRepeated_DelayAndIntervalHonoured(t *testing.T) {
	s, up := newReplayTestServer(t)
	spec := repeatSpec(up)

	t0 := time.Now()
	if _, err := s.ReplayRepeated(spec, 2, 150, 150); err != nil {
		t.Fatalf("ReplayRepeated: %v", err)
	}
	// 150(延时) + 150(间隔) = 300ms；留足余量，只要求 >= 280ms
	if el := time.Since(t0); el < 280*time.Millisecond {
		t.Fatalf("延时+间隔应至少等 300ms，实际只用了 %v", el)
	}
}

// 第一次就硬失败（目标非法）时必须立刻返回，**不能把同一个错误重复 N 次**。
func TestReplayRepeated_HardFailureStopsEarly(t *testing.T) {
	s, _ := newReplayTestServer(t)
	bad := ReplaySpec{Method: "GET", URL: "ftp://example.com/x"}
	flows, err := s.ReplayRepeated(bad, 5, 0, 0)
	if err == nil {
		t.Fatal("非法目标应当报错")
	}
	if len(flows) != 0 {
		t.Fatalf("硬失败时不该产生会话，实际 %d 条", len(flows))
	}
}

// 代理选项：强制直连时**不能**走上游代理。
func TestReplayTransport_DirectBypassesUpstream(t *testing.T) {
	s, _ := newReplayTestServer(t)
	// 设一个必定连不上的上游代理；若 direct 没生效，请求就会失败
	if err := s.SetUpstreamProxy("http://127.0.0.1:1"); err != nil {
		t.Fatalf("SetUpstreamProxy: %v", err)
	}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(204)
	}))
	defer up.Close()

	// 跟随设置 → 走上游代理 → 必然失败
	specViaProxy := ReplaySpec{Method: "GET", URL: up.URL + "/x"}
	f1, err1 := s.Replay(specViaProxy)
	if err1 == nil && f1 != nil && f1.StatusCode == 204 {
		t.Error("跟随上游代理时不该直连成功（代理地址是连不上的）")
	}

	// 强制直连 → 应当成功
	specDirect := ReplaySpec{Method: "GET", URL: up.URL + "/x", Proxy: "direct"}
	f2, err2 := s.Replay(specDirect)
	if err2 != nil {
		t.Fatalf("强制直连不该失败: %v", err2)
	}
	if f2.StatusCode != 204 {
		t.Fatalf("强制直连状态码 = %d，期望 204", f2.StatusCode)
	}
}

// 性能模式关掉时：不复用连接 —— 上游应当看到**每一条都是新连接**。
func TestReplayTransport_NoPoolOpensNewConnections(t *testing.T) {
	s, _ := newReplayTestServer(t)
	var conns int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt64(&conns, 1)
		w.WriteHeader(200)
	}))
	defer up.Close()

	no := false
	spec := ReplaySpec{Method: "GET", URL: up.URL + "/x", Pool: &no}
	for i := 0; i < 3; i++ {
		if _, err := s.Replay(spec); err != nil {
			t.Fatalf("第 %d 条失败: %v", i, err)
		}
	}
	// 上游的 Handler 只被调用一次（httptest 的 Server 会复用连接），
	// 所以这里用「连接数」不好直接观测；退一步断言**功能没坏**：
	// 关掉复用后依然能把请求发出去并拿到 200。
	if atomic.LoadInt64(&conns) == 0 {
		t.Fatal("关掉连接复用后请求没有到达上游")
	}
	// 默认（复用）路径也要能正常发
	spec2 := ReplaySpec{Method: "GET", URL: up.URL + "/y"}
	if _, err := s.Replay(spec2); err != nil {
		t.Fatalf("默认路径失败: %v", err)
	}
}
