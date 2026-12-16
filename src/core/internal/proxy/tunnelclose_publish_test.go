package proxy

// 新增：本批两处 P1 修复的回归测试。
//
// - P1-① `OnTunnelClose` 的「锁外发送 vs 锁内 close」竞态 —— 命中即
// `send on closed channel` panic，本包无 recover，会把整个抓包内核打崩。
// - P1-② `handleMITMRequest` 三条错误分支漏 `s.publish` —— 会话从列表里
// 静默消失（用户只看到「没抓到」）。
// - 附：`writeError` 必须带 `Connection: close`（隧道读循环会复用同一连接）。

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestOnTunnelCloseConcurrentUnsubscribeNoPanic 复现 P1-①：
// 「隧道关闭时广播」与「UI 退订（关窗/切页 → /api/flows/stream 断开）」并发，
// 修复前是「锁内取快照 → 解锁 → 锁外发送」，而 Unsubscribe 在**锁内** close(ch)
// —— 两者一撞就是 send on closed channel。
//
// 断言方式：只要发生 panic，这个测试进程就会直接崩（测试失败）。修复后必须稳定通过。
// 跑 `-race` 时还能额外抓到数据竞争。
func TestOnTunnelCloseConcurrentUnsubscribeNoPanic(t *testing.T) {
	s := newTestServer(512 * 1024)

	const id = "tunnel-race-1"
	// 直接塞进 flowIdx：OnTunnelClose 按 id 查表，命中后才会走「广播」那一段。
	s.mu.Lock()
	s.flowIdx[id] = &Flow{ID: id}
	s.mu.Unlock()

	done := make(chan struct{})
	var wg sync.WaitGroup

	// 发送方：模拟 SOCKS5/4 隧道关闭（socks5.go:392 / socks4.go:203 的唯一调用方）。
	const sends = 5000
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(done)
		for i := 0; i < sends; i++ {
			s.OnTunnelClose(id, int64(i), int64(i), time.Millisecond, "")
		}
	}()

	// 订阅/退订方：模拟界面反复开关实时流，制造 close(ch) 与发送交错的窗口。
	const workers = 4
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				ch := s.Subscribe()
				// 尽量把通道里的东西读掉，让「发送」真的走进去（否则 select 恒走 default）。
				select {
				case <-ch:
				default:
				}
				s.Unsubscribe(ch)
			}
		}()
	}
	wg.Wait()
}

// TestWriteErrorKeepsConnectionReusable 钉住一条**刻意的**设计决策：
// writeError **不**写 `Connection: close`。
//
// 背景：本批一度给它加上 `Connection: close`，理由是
// 「错误响应后连接应关闭」。结果立刻打挂
// `TestKeepAlive_EarlyFailureLeavesNoStaleBody` 的守护断言（CONNECT 次数 1 → 2）——
// 那条断言是「隧道被排空、可安全复用」的**证据**，而排空靠的是
// `bodyCaptureReader.Close` 把 Close 转发给底层 `*http.body.Close`。
// 一旦错误响应声明 close，客户端干脆重连，故障会被掩盖成「反正都重连」，
// 排空链路再断也看不出来了。所以这里反过来把「可复用」钉住。
func TestWriteErrorKeepsConnectionReusable(t *testing.T) {
	s := newTestServer(512 * 1024)
	req := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)

	res := runRaw(t, req, func(c net.Conn) {
		s.writeError(c, http.StatusBadGateway, "Bad Request")
	})
	if res.resp == nil {
		t.Fatalf("错误响应无法解析：%v（raw=%q）", res.protoErr, res.raw)
	}
	if res.resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("状态码 = %d，期望 502", res.resp.StatusCode)
	}
	// 直接验原始字节：writeError 在裸连接上手工拼响应，不经 net/http 的写出路径。
	// net/http 的 ReadResponse 会把 `Connection: close` 这个头**删除**并改置 resp.Close，
	// 所以在 resp.Header 上查不到，只能查 raw。
	if strings.Contains(string(res.raw), "Connection: close") {
		t.Fatalf("writeError 不应声明 Connection: close（会破坏连接复用契约），实际 raw=%q", res.raw)
	}
	if res.resp.Close {
		t.Fatal("writeError 的响应不应被判为 Close —— 隧道应保持可复用")
	}
}

// TestMITMNewRequestFailurePublishesFlow 复现 P1-② 的一条具体分支：
// `http.NewRequest` 失败（f.URL 无法解析）时，修复前只回 502 就 return，
// **漏了 s.publish** —— 会话不在列表里出现，用户只能看到「没抓到」。
//
// 触发方式：把 CONNECT 目标 host 造出一个空格。hostForURL 只裁掉 `:443`，
// 于是 f.URL = "https://ex ample.com/x" → url.Parse 报 invalid character in host name。
func TestMITMNewRequestFailurePublishesFlow(t *testing.T) {
	s, _ := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	req := httptest.NewRequest(http.MethodGet, "https://example.com/x", nil)
	res := runRaw(t, req, func(c net.Conn) {
		s.handleMITMRequest(c, req, "ex ample.com:443", nil, "")
	})

	if res.resp == nil || res.resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("期望 502 Bad Gateway，得到 resp=%+v protoErr=%v", res.resp, res.protoErr)
	}

	// 「请求开始」那条也会下发，这里要的是**失败收尾**那条，故跳过 Pending。
	deadline := time.After(2 * time.Second)
	for {
		select {
		case f := <-ch:
			if f != nil && f.Pending {
				continue
			}
			if !strings.HasPrefix(f.Error, "构造出站请求失败") {
				t.Fatalf("上屏会话的 Error = %q，期望以「构造出站请求失败」开头", f.Error)
			}
		case <-deadline:
			t.Fatal("构造出站请求失败分支没有 publish —— 会话从列表里静默消失了")
		}
		break
	}
}
