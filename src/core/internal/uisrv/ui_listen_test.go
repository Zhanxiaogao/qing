package uisrv

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"qing/core/internal/testutil"
)

// 回归测试：当首选端口被「接受 TCP 连接但永不应答」的 IPv4 黑洞占位进程占住时（截图复现场景），
// StartUIServer 必须在毫秒~百毫秒级直接检测失败并顺延到下一个空闲端口，绝不双栈分裂，也绝不假死。
func TestStartUIServer_FallsBackOnOccupiedSilentIPv4Port(t *testing.T) {
	testutil.RequireWildcardBind(t)
	// 1) 占住一个 IPv4 0.0.0.0 端口，接受连接但永不应答
	squatter, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatalf("起 IPv4 占位监听失败: %v", err)
	}
	defer squatter.Close()
	go func() {
		var held []net.Conn
		defer func() {
			for _, c := range held {
				_ = c.Close()
			}
		}()
		for {
			c, aerr := squatter.Accept()
			if aerr != nil {
				return
			}
			held = append(held, c)
		}
	}()

	busyPort := squatter.Addr().(*net.TCPAddr).Port
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	t0 := time.Now()
	bind, err := srv.StartUIServer(fmt.Sprintf(":%d", busyPort), true)
	if err != nil {
		t.Fatalf("StartUIServer 顺延失败: %v", err)
	}
	defer srv.closeUIServer()
	defer srv.StopLANDiscovery()

	elapsed := time.Since(t0)
	if elapsed > 3*time.Second {
		t.Fatalf("顺延耗时过长 (%v)，存在阻塞风险", elapsed)
	}
	if !bind.Fallback || bind.Port == busyPort {
		t.Fatalf("期望顺延至新端口，实际 bind=%+v（busyPort=%d）", bind, busyPort)
	}
	if srv.APIAddr() != bind.LocalAddr {
		t.Fatalf("APIAddr=%q 未同步为 %q", srv.APIAddr(), bind.LocalAddr)
	}
	if srv.uiPortNumber() != bind.Port {
		t.Fatalf("uiPortNumber=%d 未同步为 %d", srv.uiPortNumber(), bind.Port)
	}
	if got := mcpEndpoint(srv.APIAddr()); got != fmt.Sprintf("http://127.0.0.1:%d/mcp", bind.Port) {
		t.Fatalf("MCP endpoint=%q，期望使用顺延端口 %d", got, bind.Port)
	}
}

// 回归测试：即使底层 Listen 因 OS 行为（例如 macOS SO_REUSEADDR）成功返回，
// 只要回环 127.0.0.1:<port> 实际打到了「返回错误 instanceId 或挂死」的劫持进程，
// StartUIServer 的回环自检必须立即识破并顺延到下一个空闲端口。
func TestStartUIServer_DetectsHijackedLoopbackInstanceID(t *testing.T) {
	// 起一个伪造服务，监听 127.0.0.1:<hijackPort>，返回另一个 instanceId
	hijacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","instanceId":"evil-other-process"}`))
	}))
	defer hijacker.Close()
	hijackPort := hijacker.Listener.Addr().(*net.TCPAddr).Port

	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	srv.disableLANDiscovery = true

	// 模拟 OS 允许二次绑定（如 macOS 下 0.0.0.0 与 127.0.0.1 共存）：
	// 首次候选端口返回一个假 listener（假装绑定了 hijackPort），后续候选走真实绑定。
	calls := 0
	bind, err := srv.startUIServerWithOpts(
		fmt.Sprintf(":%d", hijackPort),
		true,
		func(addr string) (net.Listener, error) {
			calls++
			if calls == 1 {
				// 借用一个真实未用监听，但伪装其 Addr 为 hijackPort，触发回环自检打到 hijacker
				realLn, lerr := net.Listen("tcp4", "127.0.0.1:0")
				if lerr != nil {
					return nil, lerr
				}
				return &spoofPortListener{Listener: realLn, fakePort: hijackPort}, nil
			}
			return net.Listen("tcp4", "127.0.0.1:0")
		},
		400*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("劫持后顺延失败: %v", err)
	}
	defer srv.closeUIServer()
	defer srv.StopLANDiscovery()

	if calls < 2 || !bind.Fallback || bind.Port == hijackPort {
		t.Fatalf("未识别回环 instanceId 劫持并顺延：calls=%d bind=%+v hijackPort=%d", calls, bind, hijackPort)
	}
}

type spoofPortListener struct {
	net.Listener
	fakePort int
}

func (l *spoofPortListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4zero, Port: l.fakePort}
}

// 安全回归：当管理端口顺延到非 9001（如 9002）时，来自 9001 占位页面的跨源请求必须被拒绝，
// 而实际端口（9002）的同源请求必须放行。
func TestCORSAndCSRF_FallbackPortRejectsSquatter9001Origin(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)
	srv.SetAPIAddr("127.0.0.1:9002")

	// 1) 来自 9001 的写请求必须 403
	code := csrfProbeHost(srv, http.MethodPost, "/api/capturing", "application/json",
		"http://127.0.0.1:9001", "127.0.0.1:9002")
	if code != http.StatusForbidden {
		t.Fatalf("顺延至 9002 时，来自 9001 的跨源写请求状态码 = %d，期望 403", code)
	}

	// 2) 来自 9001 的读请求不应拿到 ACAO
	req := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Host = "127.0.0.1:9002"
	req.Header.Set("Origin", "http://127.0.0.1:9001")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("顺延至 9002 时，9001 来源不应获得 ACAO，实际=%q", got)
	}

	// 3) 来自 9002 自身的写请求必须放行
	codeSelf := csrfProbeHost(srv, http.MethodPost, "/api/capturing", "application/json",
		"http://127.0.0.1:9002", "127.0.0.1:9002")
	if codeSelf == http.StatusForbidden || codeSelf == http.StatusUnsupportedMediaType {
		t.Fatalf("顺延至 9002 时，自身来源写请求被误拒：status=%d", codeSelf)
	}
	if !strings.Contains(srv.APIAddr(), ":9002") {
		t.Fatalf("APIAddr 异常: %q", srv.APIAddr())
	}
}
