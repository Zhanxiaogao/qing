package proxy

// 完整性修复回归测试。
//
// 覆盖两项与「数据完整性」直接相关的修复：
// - #2 请求体超过捕获上限时，仍必须**完整**转发给上游（只截断展示副本）；
// - #3 响应体超过捕获上限时，即使命中了 body 重写规则，也必须**流式原样**转发，
// 绝不能把整读到的截断内容当作完整响应回写给客户端。
//
// 这两条都属于「静默数据损坏」类缺陷 —— 客户端拿到 200 和半截文件，不报错、不崩，
// 只有大文件上传/下载才会暴露，所以必须有自动化断言守着。

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// newTestServer 构造一个 maxBodyCapture 受控的代理实例（不启动监听）。
func newTestServer(maxCapture int64) *Server {
	s := New("127.0.0.1:0", nil)
	s.maxBodyCapture = maxCapture
	return s
}

// stubUpstream 把代理的 transport 替换为始终拨往本地 upstream 的 transport，
// 使 handlePlainHTTP 在遇到非本机 Host（如 example.com）时也能命中本地 upstream。
// 之所以不用真实本机地址，是因为 handlePlainHTTP 会跳过本机 Host 的记录（passthrough），
// 无法触发 publish，也就无法断言 Flow 的截断标记。
func stubUpstream(s *Server, upstream *httptest.Server) {
	addr := upstream.Listener.Addr().String()
	s.transport = &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}
}

func waitFlow(t *testing.T, flowCh <-chan *Flow) *Flow {
	t.Helper()
	// 「请求开始就上屏」后，**每条会话会经同一个通道下发两次** ——
	// 先是 Pending 快照，再是完成那条。本助手断言的都是完成态字段
	// （状态码 / 大小 / 截断标记 / 错误），所以必须跳过 Pending 那条。
	deadline := time.After(2 * time.Second)
	for {
		select {
		case flow := <-flowCh:
			if flow != nil && flow.Pending {
				continue
			}
			return flow
		case <-deadline:
			t.Fatal("timed out waiting for proxy flow")
			return nil
		}
	}
}

// TestLargeRequestIsForwardedWithoutCaptureTruncation 验证：请求体超过捕获上限时，
// 仍然完整转发给上游（不因捕获而截断），仅在 Flow 摘要上标记截断并只保留前 maxBodyCapture 字节。
func TestLargeRequestIsForwardedWithoutCaptureTruncation(t *testing.T) {
	const captureLimit = int64(8)
	requestBody := strings.Repeat("request-body-", 32)

	var gotBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()

	s := newTestServer(captureLimit)
	stubUpstream(s, upstream)
	flowCh := s.Subscribe()
	defer s.Unsubscribe(flowCh)

	req := httptest.NewRequest(http.MethodPost, "http://example.com/upload", strings.NewReader(requestBody))
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()

	s.handlePlainHTTP(rec, req)

	if gotBody != requestBody {
		t.Fatalf("upstream received %d bytes, want %d", len(gotBody), len(requestBody))
	}
	flow := waitFlow(t, flowCh)
	if !flow.ReqTruncated {
		t.Fatal("expected captured request to be marked truncated")
	}
	if flow.ReqBodyKept != captureLimit {
		t.Fatalf("captured request size = %d, want %d", flow.ReqBodyKept, captureLimit)
	}
	if flow.ReqBodySize != len(requestBody) {
		t.Fatalf("request body size = %d, want %d (true total, 2026-11-11)", flow.ReqBodySize, len(requestBody))
	}
}

// TestLargeResponseWithBodyRuleIsForwardedWithoutTruncation 验证：命中响应体重写规则、
// 但响应体超过捕获上限时，仍完整流式转发原始响应（不整读、不截断、不改写），
// 仅在 Flow 摘要上标记截断。
func TestLargeResponseWithBodyRuleIsForwardedWithoutTruncation(t *testing.T) {
	const captureLimit = int64(8)
	responseBody := strings.Repeat("response-body-", 32)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Content-Length", strconv.Itoa(len(responseBody)))
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, responseBody)
	}))
	defer upstream.Close()

	s := newTestServer(captureLimit)
	stubUpstream(s, upstream)
	flowCh := s.Subscribe()
	defer s.Unsubscribe(flowCh)

	s.SetRules([]*Rule{{
		Enabled:     true,
		Kind:        "response",
		Target:      "body",
		URLPattern:  "example.com",
		BodyMatch:   "response-body-",
		BodyReplace: "rewritten-",
	}})

	req := httptest.NewRequest(http.MethodGet, "http://example.com/data", nil)
	rec := httptest.NewRecorder()

	s.handlePlainHTTP(rec, req)

	if got := rec.Body.String(); got != responseBody {
		t.Fatalf("client received %d bytes or rewritten content, want original %d bytes", len(got), len(responseBody))
	}
	flow := waitFlow(t, flowCh)
	if !flow.RespTruncated {
		t.Fatal("expected captured response to be marked truncated")
	}
}

// TestBlindTunnelWithPrefixReplaysPeekedBytes 验证：MITM 握手失败降级盲转发时，
// 预读到的 ClientHello 字节必须原样回放给上游（完整性修复 #6）。
// 若丢前缀，真实服务器收到残缺握手会直接断开 —— 表现就是「证书固定的站点连不上」。
func TestBlindTunnelWithPrefixReplaysPeekedBytes(t *testing.T) {
	prefix := []byte("CLIENT-HELLO-PREFIX")
	rest := []byte("-TAIL")

	upstream, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer upstream.Close()

	got := make(chan string, 1)
	go func() {
		conn, aerr := upstream.Accept()
		if aerr != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 0, 64)
		tmp := make([]byte, 64)
		_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		for {
			n, rerr := conn.Read(tmp)
			if n > 0 {
				buf = append(buf, tmp[:n]...)
				if len(buf) >= len(prefix)+len(rest) {
					break
				}
			}
			if rerr != nil {
				break
			}
		}
		got <- string(buf)
	}()

	// 客户端侧：模拟「已被 peek 走前缀」的连接
	clientSide, clientPeer := net.Pipe()
	defer clientPeer.Close()
	go func() {
		_, _ = clientPeer.Write(rest)
	}()

	s := New("127.0.0.1:0", nil)
	s.blindTunnelWithPrefix(clientSide, upstream.Addr().String(), "", prefix, "", false)
	_ = clientSide.Close()

	select {
	case v := <-got:
		if want := string(prefix) + string(rest); v != want {
			t.Fatalf("upstream received %q, want %q", v, want)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("upstream never received forwarded bytes")
	}
}

// TestCloneFlowDoesNotAliasSliceHeaders 验证：FlowByID 返回的是深拷贝，
// 改动返回值不得影响内部会话（完整性修复 #4，防跨 goroutine 数据竞争）。
func TestCloneFlowDoesNotAliasSliceHeaders(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := &Flow{
		ID:           "flow-1",
		ReqHeaders:   [][2]string{{"A", "1"}},
		RespHeaders:  [][2]string{{"B", "2"}},
		Interceptors: []string{"rewrite"},
	}
	s.publish(f)

	got := s.FlowByID("flow-1")
	if got == nil {
		t.Fatal("FlowByID returned nil")
	}
	if &got.ReqHeaders[0] == &f.ReqHeaders[0] {
		t.Fatal("ReqHeaders 与内部会话共享底层数组，应为深拷贝")
	}
	got.ReqHeaders[0][1] = "mutated"
	got.Interceptors = append(got.Interceptors, "extra")

	if f.ReqHeaders[0][1] != "1" {
		t.Fatalf("内部会话被返回值改脏: %v", f.ReqHeaders)
	}
	if len(f.Interceptors) != 1 {
		t.Fatalf("内部 Interceptors 被追加: %v", f.Interceptors)
	}
}

// TestPublishAndUnsubscribeConcurrent 守住一个会让**整个内核挂掉**的竞态。
//
// 历史形态：publish 在锁内快照订阅者、解锁后再 `ch <- sum`；而 Unsubscribe 在锁内
// `close(ch)`。两者交错就是「向已关闭的 channel 发送」——在 Go 里这是数据竞争，
// 时序不巧直接 panic（send on closed channel）。panic 发生在 publish 里，
// 也就是发生在抓包主流程中 → 进程挂掉、界面突然断连。
//
// 触发窗口小但真实：UI 的 /api/flows/stream 断开（关窗口/切页）恰好撞上任意一条
// 会话上屏。这条断言把「重复订阅/退订」与「持续发布」压在一起跑，配合 -race 即可守住。
func TestPublishAndUnsubscribeConcurrent(t *testing.T) {
	s := newTestServer(512 * 1024)
	const (
		pubRounds = 3000
		subRounds = 300
	)
	var wg sync.WaitGroup
	wg.Add(2)

	// 持续发布（有界 + 主动让出：publish 全程持写锁，若不让出会把退订方饿死，
	// 第一次写这版测试就是这样被 -race 拖到超时的）
	go func() {
		defer wg.Done()
		for i := 0; i < pubRounds; i++ {
			s.publish(&Flow{
				ID:     fmt.Sprintf("f-%d", i),
				Method: "GET", Host: "example.com", Path: "/",
			})
			runtime.Gosched()
		}
	}()

	// 反复订阅/退订：Unsubscribe 会 close(ch)，正是与 publish 竞争的那一步
	go func() {
		defer wg.Done()
		for i := 0; i < subRounds; i++ {
			ch := s.Subscribe()
			s.Unsubscribe(ch)
			runtime.Gosched()
		}
	}()

	wg.Wait()
}

// TestUnsubscribeAfterPublishSnapshot 直接对标历史缺陷时序：
// 一个订阅者先订阅（让 publish 的快照里含它），退订后再发布一次。
// 修复前若发送发生在锁外，这一步就可能落到已关闭的 channel 上。
func TestUnsubscribeAfterPublishSnapshot(t *testing.T) {
	s := newTestServer(512 * 1024)
	ch := s.Subscribe()
	s.publish(&Flow{ID: "a", Method: "GET", Host: "example.com"})
	s.Unsubscribe(ch)
	// 退订后再发布：不应 panic（也不应把消息发给已关闭的 channel）
	s.publish(&Flow{ID: "b", Method: "GET", Host: "example.com"})
	if len(s.Flows()) != 2 {
		t.Fatalf("会话数 = %d，期望 2", len(s.Flows()))
	}
}

// TestStartBackgroundRestartDoesNotClearRunning 验证 Stop 紧接 StartBackground 时，
// 旧监听 Serve goroutine 晚退出不会把新监听的 running 状态覆盖为 false。
func TestStartBackgroundRestartDoesNotClearRunning(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	defer s.Stop()

	for i := 0; i < 20; i++ {
		if err := s.StartBackground("127.0.0.1:0"); err != nil {
			t.Fatalf("第 %d 轮 StartBackground 失败: %v", i, err)
		}
		s.Stop()
		if err := s.StartBackground("127.0.0.1:0"); err != nil {
			t.Fatalf("第 %d 轮重启 StartBackground 失败: %v", i, err)
		}
		// 给旧 Serve goroutine 充分调度窗口退出，确认其不会把新状态写坏。
		runtime.Gosched()
		time.Sleep(5 * time.Millisecond)
		if running, _ := s.Status(); !running {
			t.Fatalf("第 %d 轮重启后旧 Serve 退出覆盖了 running=false", i)
		}
	}
}
