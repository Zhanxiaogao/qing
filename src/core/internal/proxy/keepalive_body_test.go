package proxy

// 复核上一轮留档的 P2-5
// 「readBodyCapped 达到上限后不排空剩余请求体 → keep-alive 连接串流错位」。
//
// 留档描述的场景是：请求体超过 maxBodyCapture 时只读走上限字节、剩下的留在连接里，
// 而 handleConnect 的 for 循环接着用**同一个 bufio.Reader** 读下一个请求 →
// 读到的是上一个请求的残余 body → 解析错乱。
//
// 代码核对结论：请求方向早就不用 readBodyCapped 了（完整性修复 #2 之后，
// 超限请求体走 bodyCaptureReader，由 Transport 边写边读、必然读完）。
// readBodyCapped 只剩三处调用，全部是 resp.Body。
//
// 但「结论对不对」不能靠读代码，要用**能复现原症状的测试**判。所以这个测试按
// 原描述的场景搭台：同一条隧道连发两个请求，第一个请求体远超捕获上限。
// 若串流错位，第二个请求必然解析失败或拿到错误的 path/body。

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"qing/core/internal/certmgr"
)

// countingBody 统计客户端实际从 body 读走了多少字节（即真正写进网络的量）。
type countingBody struct {
	r io.Reader
	n atomic.Int64
}

func (c *countingBody) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

// startProxyCountingConnect 与 startProxy 相同，但额外统计 CONNECT 次数。
// 用来证明「两条请求确实复用同一条隧道」—— 不复用的话这个测试就不成立。
func startProxyCountingConnect(t *testing.T, s *Server) (string, *atomic.Int32) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	var n atomic.Int32
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			n.Add(1)
		}
		s.handle(w, r)
	})
	srv := &http.Server{Handler: h}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln.Addr().String(), &n
}

// TestKeepAlive_OverCapBodyThenNextRequestStaysAligned 判定 P2-5 是否真实存在。
//
// 判据（三条同时成立才算「串流没有错位」）：
// 1. 两条请求复用同一条 CONNECT 隧道（否则测的不是这个场景）；
// 2. 第二条请求拿回**正确的 path 与 body 长度**（错位时会解析成垃圾或直接失败）；
// 3. 上游侧看到的两次请求体长度分别与客户端发出的完全一致（错位时第二条必然不符）。
func TestKeepAlive_OverCapBodyThenNextRequestStaysAligned(t *testing.T) {
	type seen struct {
		path string
		n    int
	}
	var mu sync.Mutex
	var ups []seen

	up := upServer(t, false, func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil {
			// 上游读体失败也如实记下来，便于失败时定位
			mu.Lock()
			ups = append(ups, seen{path: r.URL.Path + "!readerr", n: -1})
			mu.Unlock()
			w.WriteHeader(500)
			return
		}
		mu.Lock()
		ups = append(ups, seen{path: r.URL.Path, n: len(b)})
		mu.Unlock()
		// 回显「路径 + 体长度」：第二条请求若被错位解析，这里的值一定不对
		_, _ = fmt.Fprintf(w, "%s:%d", r.URL.Path, len(b))
	})

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := New("127.0.0.1:0", cm)
	const cap = 4096
	s.maxBodyCapture = cap // 远小于下面的请求体 → 强制走 bodyCaptureReader
	useUpstream(t, s, up)
	addr, connects := startProxyCountingConnect(t, s)
	client := proxyClientVia(t, addr, cm, false)

	const bigLen = 256 * 1024
	big := bytes.Repeat([]byte("A"), bigLen)

	post := func(path string, body []byte) string {
		t.Helper()
		resp, err := client.Post("https://example.com"+path, "application/octet-stream", bytes.NewReader(body))
		if err != nil {
			t.Fatalf("第 %s 次请求失败：%v（若发生在第二条，正是「串流错位」的症状）", path, err)
		}
		defer resp.Body.Close()
		got, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("读 %s 响应失败：%v", path, err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s 状态码 = %d，body=%q", path, resp.StatusCode, got)
		}
		return string(got)
	}

	echo1 := post("/up1", big)
	echo2 := post("/up2", []byte("second-request"))

	if got := connects.Load(); got != 1 {
		t.Fatalf("两次请求走了 %d 条 CONNECT 隧道，本测试要求复用同一条（客户端未复用 → 没测到 keep-alive 串流）", got)
	}
	if want := fmt.Sprintf("/up1:%d", bigLen); echo1 != want {
		t.Fatalf("第一条回显 = %q，want %q", echo1, want)
	}
	if want := "/up2:14"; echo2 != want {
		t.Fatalf("第二条回显 = %q，want %q —— 复用连接后的第二个请求没有被正确解析（串流错位）", echo2, want)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(ups) != 2 {
		t.Fatalf("上游只看到 %d 条请求，want 2：%+v", len(ups), ups)
	}
	if ups[0].path != "/up1" || ups[0].n != bigLen {
		t.Fatalf("上游第 1 条 = %+v，want {/up1 %d}（超限请求体必须完整转发，不能被捕获上限截断）", ups[0], bigLen)
	}
	if ups[1].path != "/up2" || ups[1].n != 14 {
		t.Fatalf("上游第 2 条 = %+v，want {/up2 14}", ups[1])
	}
}

// TestKeepAlive_OverCapBodyFlowsAreRecorded 顺带断言：超限请求体的会话仍然被记录，
// 且捕获副本被标记为截断（与代理完整性修复 #2 的语义一致）。
// 这条与 P2-5 无直接关系，但它保证「排空」这件事不是靠「干脆不读」实现的。
func TestKeepAlive_OverCapBodyFlowsAreRecorded(t *testing.T) {
	up := upServer(t, false, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(200)
	})

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := New("127.0.0.1:0", cm)
	const cap = 2048
	s.maxBodyCapture = cap
	useUpstream(t, s, up)
	addr, _ := startProxyCountingConnect(t, s)
	client := proxyClientVia(t, addr, cm, false)

	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	big := bytes.Repeat([]byte("B"), 64*1024)
	resp, err := client.Post("https://example.com/up", "application/octet-stream", bytes.NewReader(big))
	if err != nil {
		t.Fatalf("请求失败：%v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	sum := waitFlow(t, ch)
	if sum.Method != http.MethodPost {
		t.Fatalf("会话方法 = %q，want POST", sum.Method)
	}
	if sum.URL == "" {
		t.Fatal("会话 URL 为空")
	}
	full := s.FlowByID(sum.ID)
	if full == nil {
		t.Fatalf("取不到会话详情 ID=%s", sum.ID)
	}
	if !full.ReqTruncated {
		t.Fatalf("请求体 %d > 捕获上限 %d，应标记 ReqTruncated（界面才能提示「只保留了前 %d 字节」）",
			len(big), cap, cap)
	}
	if full.ReqBodyKept != int64(cap) {
		t.Fatalf("捕获副本大小 = %d，want %d", full.ReqBodyKept, cap)
	}
	if full.ReqBodySize != len(big) {
		t.Fatalf("请求体真实大小 = %d，want %d（2026-11-11：ReqBodySize 记真实总字节，副本大小记 ReqBodyKept）",
			full.ReqBodySize, len(big))
	}
	if len(full.ReqBody) > cap {
		t.Fatalf("捕获副本长度 = %d，超过上限 %d", len(full.ReqBody), cap)
	}
}

// TestKeepAlive_EarlyFailureLeavesNoStaleBody 探的是 P2-5 的**残留形态**：
// 上游拨号失败时 handleMITMRequest 会提前返回（502），此刻请求体**一个字节都没被消费**；
// 若调用方的 for 循环紧接着用同一个 bufio.Reader 读下一个请求，读到的就是上一个请求的残余 body。
//
// 这条与「readBodyCapped 不排空」不是同一件事 —— 那个机制在完整性修复 #2 之后已不存在
// （见本文件头部说明与 A/B 结果）。
//
// 实测结论（三轮取证：插桩 + 客户端计数 + A/B）：
// - 客户端确实把全部 65536 字节写进了网络，我们的捕获器一个字节都没读（拨号就失败了）；
// - 隧道却仍然干净 —— 排空来自 `bodyCaptureReader.Close` 转发到底层 `*http.body.Close`，
// 由标准库把剩余 body 读到 EOF；
// - **A/B 证据**：把 Close 改成 `return nil`（不转发）后，本用例的 CONNECT 次数立刻从 1 变 2
// （隧道被残余 body 污染 → 解析失败 → 关闭 → 客户端重连）。
//
// 所以这里的 `connects == 1` 断言就是那条隐式契约的守门人：它一挂，说明排空链路断了。
func TestKeepAlive_EarlyFailureLeavesNoStaleBody(t *testing.T) {
	up := upServer(t, false, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = fmt.Fprintf(w, "%s:ok", r.URL.Path)
	})

	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("certmgr.NewManager: %v", err)
	}
	s := New("127.0.0.1:0", cm)
	const cap = 4096
	s.maxBodyCapture = cap
	useUpstream(t, s, up)

	// 先让上游可用，随后关掉 —— 这样第一条请求的「上游不可达」是纯粹运行期失败，
	// 不掺杂地址解析等其它因素。
	addr, connects := startProxyCountingConnect(t, s)
	client := proxyClientVia(t, addr, cm, false)

	// 让第一次请求必失败：把两份 transport 都换成恒定拨号失败。
	// 判别实验：拨号失败**延迟 300ms**，确保客户端把整个请求体写完
	// （残余字节确定已到代理侧），这样才不会把「客户端早退没发完」误当成「排空生效」。
	failing := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			time.Sleep(300 * time.Millisecond)
			return nil, fmt.Errorf("dial refused for test")
		},
	}
	s.transport = failing
	s.transportH2 = failing

	// 客户端侧计数：确认客户端到底把多少 body 字节交了出去。
	// 若远小于 len(big)，说明客户端在收到 502 后中止了 body 写入 —— 那么「隧道没被污染」
	// 就不是因为我们排空了，而是因为压根没有残余字节。
	big := bytes.Repeat([]byte("C"), 64*1024)
	counter := &countingBody{r: bytes.NewReader(big)}
	req1, err := http.NewRequest(http.MethodPost, "https://example.com/boom", counter)
	if err != nil {
		t.Fatalf("构造请求失败：%v", err)
	}
	req1.Header.Set("Content-Type", "application/octet-stream")
	resp1, err1 := client.Do(req1)
	t.Logf("观测③：客户端交出的 body 字节 = %d / %d", counter.n.Load(), len(big))
	status1, body1 := 0, ""
	if resp1 != nil {
		status1 = resp1.StatusCode
		b, _ := io.ReadAll(resp1.Body)
		_ = resp1.Body.Close()
		body1 = strings.TrimSpace(string(b))
	}
	t.Logf("观测①：第一条 err=%v status=%d body=%q CONNECT=%d",
		err1, status1, body1, connects.Load())
	if err1 == nil && status1 != http.StatusBadGateway {
		t.Fatalf("上游不可达时状态码 = %d，want 502", status1)
	}

	// 恢复上游，验证同一条客户端连接上的下一个请求是否还能正确工作。
	useUpstream(t, s, up)

	resp2, err2 := client.Post("https://example.com/after", "text/plain", bytes.NewReader([]byte("next")))
	t.Logf("观测②：第二条 err=%v CONNECT=%d", err2, connects.Load())
	if err2 != nil {
		t.Fatalf("第一条失败后，同一客户端发出的第二条请求也失败了：%v（CONNECT=%d）", err2, connects.Load())
	}
	defer resp2.Body.Close()
	got, _ := io.ReadAll(resp2.Body)
	if resp2.StatusCode != http.StatusOK || string(got) != "/after:ok" {
		t.Fatalf("第二条请求 status=%d body=%q，want 200 \"/after:ok\"（隧道串流可能已错位）",
			resp2.StatusCode, got)
	}
	// 守门断言：隧道必须**没有被污染**，客户端才能继续复用同一条 CONNECT。
	// 实测：把 bodyCaptureReader.Close 的转发去掉后，这里会变成 2（隧道被迫重建）。
	if n := connects.Load(); n != 1 {
		t.Fatalf("客户端 CONNECT 次数 = %d，want 1：隧道被上一条请求的残余 body 弄脏了，客户端只能重连。\n"+
			"排查方向：bodyCaptureReader.Close() 是否还在把 Close 转发给底层 req.Body ——\n"+
			"排空未读完的请求体靠的就是标准库 http.body.Close() 的这个行为。", n)
	}
}
