package proxy

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"qing/core/internal/socks5"
)

// unusedLocalAddr 分配一个当前未监听的本地端口，用于构造「必定连接拒绝」的死二级代理。
func unusedLocalAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func TestUpstreamFallback_HTTPDeadProxyFallsBackToDirect(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		hits.Add(1)
		w.WriteHeader(200)
		_, _ = w.Write([]byte("direct:" + string(body)))
	}))
	defer target.Close()

	s := newTestServer(512 * 1024)
	deadAddr := unusedLocalAddr(t)
	if err := s.SetUpstreamProxy("http://" + deadAddr); err != nil {
		t.Fatalf("SetUpstreamProxy: %v", err)
	}
	s.SetUpstreamFallbackDirect(true)
	s.SetUpstreamFallbackTiming(300*time.Millisecond, 5*time.Second)

	// 第 1 条请求（含 POST Body）：连死代理失败 → 当次无损回退直连成功 + 进入 degraded 态
	req1, _ := http.NewRequest("POST", target.URL+"/hello", bytes.NewReader([]byte("payload-1")))
	f1 := &Flow{}
	resp1, err := s.roundTrip(s.transport, req1, f1)
	if err != nil {
		t.Fatalf("第 1 条回退直连不该失败: %v", err)
	}
	b1, _ := io.ReadAll(resp1.Body)
	_ = resp1.Body.Close()
	if string(b1) != "direct:payload-1" {
		t.Fatalf("第 1 条回退直连响应 = %q，期望 direct:payload-1", b1)
	}
	st := s.UpstreamStatus()
	if st.State != UpstreamStateDegraded || st.FallbackCount < 1 {
		t.Fatalf("期望状态为 degraded 且 fallbackCount>=1，实际 %+v", st)
	}
	if len(f1.Notes) == 0 || !strings.Contains(f1.Notes[0], "回退直连") {
		t.Fatalf("Flow.Notes 应记录自动回退直连，实际 %v", f1.Notes)
	}

	// 第 2 条请求（冷却期内）：0ms 跳过死代理直接直连
	req2, _ := http.NewRequest("GET", target.URL+"/second", nil)
	f2 := &Flow{}
	resp2, err := s.roundTrip(s.transport, req2, f2)
	if err != nil {
		t.Fatalf("冷却期内第 2 条直连失败: %v", err)
	}
	_ = resp2.Body.Close()
	if hits.Load() != 2 {
		t.Fatalf("期望目标收到 2 次直连请求，实际 %d", hits.Load())
	}
	if st2 := s.UpstreamStatus(); st2.FallbackCount < 2 {
		t.Fatalf("期望 fallbackCount>=2，实际 %+v", st2)
	}
}

func TestUpstreamFallback_StrictModeFailsWhenDisabled(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer target.Close()

	s := newTestServer(512 * 1024)
	deadAddr := unusedLocalAddr(t)
	if err := s.SetUpstreamProxy("http://" + deadAddr); err != nil {
		t.Fatalf("SetUpstreamProxy: %v", err)
	}
	s.SetUpstreamFallbackDirect(false)
	s.SetUpstreamFallbackTiming(300*time.Millisecond, 5*time.Second)

	req, _ := http.NewRequest("GET", target.URL+"/strict", nil)
	if resp, err := s.roundTrip(s.transport, req, &Flow{}); err == nil {
		_ = resp.Body.Close()
		t.Fatal("严格模式下连死代理应当失败")
	}
	if st := s.UpstreamStatus(); st.State != UpstreamStateFailed {
		t.Fatalf("严格模式失败后状态应为 failed（红），实际 %+v", st)
	}
}

func TestUpstreamFallback_AutoRecoveryAfterCooldown(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("ok"))
	}))
	defer target.Close()

	deadAddr := unusedLocalAddr(t)
	s := newTestServer(512 * 1024)
	if err := s.SetUpstreamProxy("http://" + deadAddr); err != nil {
		t.Fatalf("SetUpstreamProxy: %v", err)
	}
	s.SetUpstreamFallbackDirect(true)
	s.SetUpstreamFallbackTiming(300*time.Millisecond, 60*time.Millisecond)

	// 1. 先触发降级
	req1, _ := http.NewRequest("GET", target.URL+"/a", nil)
	resp1, err := s.roundTrip(s.transport, req1, &Flow{})
	if err != nil {
		t.Fatalf("降级直连失败: %v", err)
	}
	_ = resp1.Body.Close()
	if s.UpstreamStatus().State != UpstreamStateDegraded {
		t.Fatalf("期望 degraded，实际 %+v", s.UpstreamStatus())
	}

	// 2. 在原地址把一个真实 HTTP 代理拉起来（同时支持 CONNECT 探活与普通 HTTP 转发）
	var proxyHits atomic.Int32
	ln, err := net.Listen("tcp", deadAddr)
	if err != nil {
		t.Skipf("端口短时间无法重绑（跳过重绑恢复断言）: %v", err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				r, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				if r.Method == http.MethodConnect {
					_, _ = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
					return
				}
				proxyHits.Add(1)
				_, _ = io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 9\r\nConnection: close\r\n\r\nvia-proxy")
			}(c)
		}
	}()

	// 3. 等冷却到期，发一次请求触发单飞异步探活恢复
	time.Sleep(80 * time.Millisecond)
	req2, _ := http.NewRequest("GET", target.URL+"/trigger", nil)
	if resp2, err := s.roundTrip(s.transport, req2, &Flow{}); err == nil {
		_ = resp2.Body.Close()
	}

	// 4. 轮询等待异步探活把状态恢复回 ok
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if s.UpstreamStatus().State == UpstreamStateOK {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if st := s.UpstreamStatus(); st.State != UpstreamStateOK {
		t.Fatalf("期望自动探活恢复为 ok，实际 %+v", st)
	}

	// 5. 恢复后再发请求，必须重新经过二级代理
	req3, _ := http.NewRequest("GET", target.URL+"/after-recover", nil)
	resp3, err := s.roundTrip(s.transport, req3, &Flow{})
	if err != nil {
		t.Fatalf("恢复后请求失败: %v", err)
	}
	b3, _ := io.ReadAll(resp3.Body)
	_ = resp3.Body.Close()
	if string(b3) != "via-proxy" || proxyHits.Load() == 0 {
		t.Fatalf("恢复后应重新走二级代理，响应=%q proxyHits=%d", b3, proxyHits.Load())
	}
}

func TestUpstreamFallback_DialTargetFallsBackToDirect(t *testing.T) {
	_, target := echoServer(t)

	s := newTestServer(512 * 1024)
	if err := s.SetUpstreamProxy("http://" + unusedLocalAddr(t)); err != nil {
		t.Fatal(err)
	}
	s.SetUpstreamFallbackDirect(true)
	s.SetUpstreamFallbackTiming(300*time.Millisecond, 5*time.Second)

	conn, err := s.dialTargetTimeout(target)
	if err != nil {
		t.Fatalf("dialTarget 回退直连失败: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte("pong")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(conn, buf); err != nil || string(buf) != "pong" {
		t.Fatalf("echo=%q err=%v", buf, err)
	}
	if st := s.UpstreamStatus(); st.State != UpstreamStateDegraded {
		t.Fatalf("dialTarget 失败后应进入 degraded，实际 %+v", st)
	}
}

func TestUpstreamFallback_SelfLoopBypassLocalAndToggle(t *testing.T) {
	s := New("127.0.0.1:19876", nil)
	if err := s.SetUpstreamProxy("http://127.0.0.1:19876"); err == nil {
		t.Fatal("指向自身监听端口的二级代理必须被拦截（防死循环）")
	}
	if err := s.SetUpstreamProxy("socks5://localhost:19876"); err == nil {
		t.Fatal("localhost 指向自身端口也必须被拦截")
	}

	dead := "http://" + unusedLocalAddr(t)
	if err := s.SetUpstreamProxy(dead); err != nil {
		t.Fatalf("合法外部端口不应报错: %v", err)
	}
	// 独立开关关闭不清空地址
	s.SetUpstreamProxyEnabled(false)
	if s.UpstreamProxy() != dead {
		t.Fatalf("关闭开关后应保留地址，实际 %q", s.UpstreamProxy())
	}
	if st := s.UpstreamStatus(); st.State != UpstreamStateDisabled || st.Enabled {
		t.Fatalf("关闭开关后状态应为 disabled，实际 %+v", st)
	}

	// 开启后启用本地回环绕行：localhost / 127.0.0.1 不走上游，外网域仍走上游
	s.SetUpstreamProxyEnabled(true)
	s.SetUpstreamBypassLocal(true)
	if pu, _ := s.shouldRouteViaUpstream(context.Background(), "127.0.0.1:8080"); pu != nil {
		t.Fatal("开启本地回环绕行时 127.0.0.1 不应走二级代理")
	}
	if pu, _ := s.shouldRouteViaUpstream(context.Background(), "localhost:3000"); pu != nil {
		t.Fatal("开启本地回环绕行时 localhost 不应走二级代理")
	}
	if pu, _ := s.shouldRouteViaUpstream(context.Background(), "example.com:443"); pu == nil {
		t.Fatal("外网域名仍应走二级代理")
	}
}

func TestUpstreamProbe_HTTPAndSOCKS5(t *testing.T) {
	// 1. HTTP 407 鉴权失败检测
	authLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer authLn.Close()
	go func() {
		for {
			c, err := authLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				r, err := http.ReadRequest(br)
				if err != nil {
					return
				}
				if r.Header.Get("Proxy-Authorization") == "" {
					_, _ = io.WriteString(c, "HTTP/1.1 407 Proxy Authentication Required\r\nContent-Length: 0\r\n\r\n")
					return
				}
				_, _ = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n")
			}(c)
		}
	}()

	resFail := TestUpstreamProxy(context.Background(), "http://"+authLn.Addr().String(), "127.0.0.1:9000")
	if resFail.OK || !strings.Contains(resFail.Error, "407") {
		t.Fatalf("无凭据访问需认证 HTTP 代理应报 407，实际 %+v", resFail)
	}
	resOK := TestUpstreamProxy(context.Background(), "http://u:p@"+authLn.Addr().String(), "127.0.0.1:9000")
	if !resOK.OK {
		t.Fatalf("带凭据访问 HTTP 代理应测试通过，实际 %+v", resOK)
	}

	// 2. SOCKS5 探活检测
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	socksAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	socksSrv := socks5.New(socksAddr, nil, nil)
	if err := socksSrv.StartBackground(socksAddr); err != nil {
		t.Fatalf("start socks: %v", err)
	}
	defer socksSrv.Close()

	resSocks := TestUpstreamProxy(context.Background(), "socks5://"+socksAddr, "127.0.0.1:9000")
	if !resSocks.OK {
		t.Fatalf("SOCKS5 代理应测试通过，实际 %+v", resSocks)
	}

	// 3. 死端口测试应失败
	resDead := TestUpstreamProxy(context.Background(), "http://"+unusedLocalAddr(t), "127.0.0.1:9000")
	if resDead.OK {
		t.Fatalf("死端口不应测试通过: %+v", resDead)
	}
}
