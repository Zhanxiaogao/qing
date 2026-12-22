package rest

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"qing/core/internal/proxy"
	"qing/core/internal/testutil"
)

// startMockWSServer 启动支持 Text/Binary/Ping/Pong/Close 的最小 RFC 6455 测试服务端。
func startMockWSServer(t *testing.T, onConn func(rw *bufio.ReadWriter, r *http.Request), useTLS bool) *httptest.Server {
	t.Helper()
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Sec-WebSocket-Key")
		if key == "" {
			http.Error(w, "missing key", http.StatusBadRequest)
			return
		}
		sum := sha1.New()
		_, _ = sum.Write([]byte(key))
		_, _ = sum.Write([]byte(wsClientGUID))
		accept := base64.StdEncoding.EncodeToString(sum.Sum(nil))

		hj, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "no hijack", http.StatusInternalServerError)
			return
		}
		conn, rw, err := hj.Hijack()
		if err != nil {
			return
		}
		defer conn.Close()

		var resp bytes.Buffer
		resp.WriteString("HTTP/1.1 101 Switching Protocols\r\n")
		resp.WriteString("Upgrade: websocket\r\n")
		resp.WriteString("Connection: Upgrade\r\n")
		fmt.Fprintf(&resp, "Sec-WebSocket-Accept: %s\r\n", accept)
		if proto := r.Header.Get("Sec-WebSocket-Protocol"); proto != "" {
			first := strings.TrimSpace(strings.Split(proto, ",")[0])
			if first != "" {
				fmt.Fprintf(&resp, "Sec-WebSocket-Protocol: %s\r\n", first)
			}
		}
		resp.WriteString("Set-Cookie: wssess=abc123; Path=/\r\n")
		resp.WriteString("X-Server-Echo: ok\r\n\r\n")
		if _, err := rw.Write(resp.Bytes()); err != nil {
			return
		}
		_ = rw.Flush()
		if onConn != nil {
			onConn(rw, r)
		}
	})
	if useTLS {
		return httptest.NewTLSServer(h)
	}
	return httptest.NewServer(h)
}

func writeServerWSFrame(rw *bufio.ReadWriter, opcode int, payload []byte) error {
	var hdr [10]byte
	hdr[0] = 0x80 | byte(opcode&0x0F)
	n := 2
	switch {
	case len(payload) < 126:
		hdr[1] = byte(len(payload))
	case len(payload) <= 0xFFFF:
		hdr[1] = 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(len(payload)))
		n = 4
	default:
		hdr[1] = 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(len(payload)))
		n = 10
	}
	if _, err := rw.Write(hdr[:n]); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := rw.Write(payload); err != nil {
			return err
		}
	}
	return rw.Flush()
}

func waitForStatus(t *testing.T, mgr *WSManager, tabKey, want string) *WSSessionState {
	t.Helper()
	deadline := time.Now().Add(testutil.RelaxUpper(3 * time.Second))
	for time.Now().Before(deadline) {
		st := mgr.State(tabKey, true)
		if st.Status == want {
			return st
		}
		time.Sleep(15 * time.Millisecond)
	}
	st := mgr.State(tabKey, true)
	t.Fatalf("等待状态 %q 超时，当前=%q err=%q", want, st.Status, st.Error)
	return st
}

func TestWSManager_ConnectSendReceiveAndTLS(t *testing.T) {
	var gotProto string
	var gotToken string
	var gotQuery string
	var mu sync.Mutex

	srv := startMockWSServer(t, func(rw *bufio.ReadWriter, r *http.Request) {
		mu.Lock()
		gotProto = r.Header.Get("Sec-WebSocket-Protocol")
		gotToken = r.Header.Get("X-Test-Token")
		gotQuery = r.URL.RawQuery
		mu.Unlock()
		for {
			_, op, payload, err := readWSFrame(rw.Reader)
			if err != nil {
				return
			}
			switch op {
			case wsOpText:
				_ = writeServerWSFrame(rw, wsOpText, []byte("echo:"+string(payload)))
			case wsOpBinary:
				_ = writeServerWSFrame(rw, wsOpBinary, payload)
			case wsOpPing:
				_ = writeServerWSFrame(rw, wsOpPong, payload)
			case wsOpClose:
				_ = writeServerWSFrame(rw, wsOpClose, payload)
				return
			}
		}
	}, true)
	defer srv.Close()

	store := NewStore(t.TempDir())
	_ = store.SaveEnvironments(EnvStoreData{
		Environments: []Environment{
			{ID: GlobalEnvID, Name: "global", Variables: []EnvVar{{Name: "tok", Value: "secret-val", Enabled: true}}},
		},
	})
	_ = store.SaveCollections([]*CollectionNode{
		{
			ID:      "col-1",
			Name:    "WS Col",
			Type:    "collection",
			Query:   []KVItem{{Key: "fromCol", Value: "1"}},
			Headers: []KVItem{{Key: "X-Test-Token", Value: "{{tok}}"}},
		},
	})

	mgr := NewWSManager(store, nil)
	defer mgr.CloseAll()

	wsURL := "wss://" + strings.TrimPrefix(srv.URL, "https://") + "/chat"
	cfg := WSConfig{
		ID:           "ws-1",
		Type:         "ws",
		Name:         "Chat",
		URL:          URLSpec{Base: wsURL},
		Subprotocols: []string{"graphql-ws", "json"},
		CollectionID: "col-1",
		Settings:     DefaultWSSettings(DefaultRequestSettings()),
	}
	cfg.Settings.SSLVerify = false
	cfg.Settings.Proxy = ProxySetting{Type: "none"}

	tabKey := "ws:test-1"
	_, ch, unsub := mgr.Subscribe(tabKey)
	defer unsub()

	if _, err := mgr.Connect(tabKey, cfg); err != nil {
		t.Fatalf("Connect 失败: %v", err)
	}
	st := waitForStatus(t, mgr, tabKey, "connected")
	if st.Handshake == nil || st.Handshake.StatusCode != 101 {
		t.Fatalf("握手状态异常: %+v", st.Handshake)
	}
	if st.Handshake.Metrics.TLSVersion == "" {
		t.Fatalf("wss 握手应记录 TLS 版本")
	}
	if st.Subprotocol != "graphql-ws" {
		t.Fatalf("协商子协议错误: got=%q", st.Subprotocol)
	}
	mu.Lock()
	if gotProto != "graphql-ws, json" || gotToken != "secret-val" || !strings.Contains(gotQuery, "fromCol=1") {
		mu.Unlock()
		t.Fatalf("集合继承或变量替换未生效: proto=%q token=%q query=%q", gotProto, gotToken, gotQuery)
	}
	mu.Unlock()

	// 发送 Text（含变量替换）
	if _, err := mgr.Send(WSSendRequest{TabKey: tabKey, Mode: "text", Payload: "hi {{tok}}"}); err != nil {
		t.Fatalf("Send text 失败: %v", err)
	}
	// 发送 Binary (Hex)
	if _, err := mgr.Send(WSSendRequest{TabKey: tabKey, Mode: "binary", Encoding: "hex", Payload: "DE AD BE EF"}); err != nil {
		t.Fatalf("Send binary hex 失败: %v", err)
	}
	// 发送非法 Hex 应报错
	if _, err := mgr.Send(WSSendRequest{TabKey: tabKey, Mode: "binary", Encoding: "hex", Payload: "ZZ"}); err == nil {
		t.Fatalf("非法 hex 应返回错误")
	}
	// 发送 Binary (Base64)
	if _, err := mgr.Send(WSSendRequest{TabKey: tabKey, Mode: "binary", Encoding: "base64", Payload: "SGVsbG8="}); err != nil {
		t.Fatalf("Send binary base64 失败: %v", err)
	}
	// 发送 Ping 并等待 Pong
	if _, err := mgr.Send(WSSendRequest{TabKey: tabKey, Mode: "ping", Payload: "p1"}); err != nil {
		t.Fatalf("Send ping 失败: %v", err)
	}

	deadline := time.Now().Add(testutil.RelaxUpper(3 * time.Second))
	var sawEcho, sawBin, sawPong bool
	for time.Now().Before(deadline) && (!sawEcho || !sawBin || !sawPong) {
		cur := mgr.State(tabKey, true)
		for _, m := range cur.Messages {
			if m.Dir == "down" && m.Kind == "text" && m.Text == "echo:hi secret-val" {
				sawEcho = true
			}
			if m.Dir == "down" && m.Kind == "binary" && m.RawB64 == base64.StdEncoding.EncodeToString([]byte{0xDE, 0xAD, 0xBE, 0xEF}) {
				sawBin = true
			}
			if m.Dir == "down" && m.Kind == "pong" && m.Text == "p1" {
				sawPong = true
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !sawEcho || !sawBin || !sawPong {
		t.Fatalf("未收到完整回显: echo=%v bin=%v pong=%v", sawEcho, sawBin, sawPong)
	}

	// 验证 SSE 通道确实收到实时事件
	select {
	case <-ch:
	default:
		t.Fatalf("SSE 订阅通道未收到事件")
	}

	// 验证历史记录与 Cookie 写入
	if len(store.History()) == 0 || store.History()[0].Kind != "ws" {
		t.Fatalf("应写入 WS 连接历史记录")
	}
	if len(store.Cookies()) == 0 {
		t.Fatalf("握手 Set-Cookie 应写入 CookieJar")
	}

	// 发送自定义 Close 帧断开
	if _, err := mgr.Send(WSSendRequest{TabKey: tabKey, Mode: "close", CloseCode: 1001, CloseReason: "bye"}); err != nil {
		t.Fatalf("Send close 失败: %v", err)
	}
	waitForStatus(t, mgr, tabKey, "disconnected")
}

func TestWSManager_AutoReconnectAndManualDisconnectNoReconnect(t *testing.T) {
	var connCount atomic.Int32
	srv := startMockWSServer(t, func(rw *bufio.ReadWriter, r *http.Request) {
		n := connCount.Add(1)
		if n == 1 {
			// 首连接建立后立刻异常关闭，触发重连
			time.Sleep(40 * time.Millisecond)
			return
		}
		// 第二次连接保持打开直至客户端手动断开
		for {
			_, op, payload, err := readWSFrame(rw.Reader)
			if err != nil {
				return
			}
			if op == wsOpClose {
				_ = writeServerWSFrame(rw, wsOpClose, payload)
				return
			}
		}
	}, false)
	defer srv.Close()

	mgr := NewWSManager(NewStore(t.TempDir()), nil)
	defer mgr.CloseAll()

	wsURL := "ws://" + strings.TrimPrefix(srv.URL, "http://") + "/rc"
	cfg := WSConfig{
		ID:       "ws-rc",
		Type:     "ws",
		Name:     "RC",
		URL:      URLSpec{Base: wsURL},
		Settings: DefaultWSSettings(DefaultRequestSettings()),
	}
	cfg.Settings.Proxy = ProxySetting{Type: "none"}
	cfg.Settings.ReconnectEnabled = true
	cfg.Settings.ReconnectMaxAttempts = 3
	cfg.Settings.ReconnectBaseMs = 100
	cfg.Settings.ReconnectMaxMs = 300

	tabKey := "ws:rc"
	if _, err := mgr.Connect(tabKey, cfg); err != nil {
		t.Fatalf("Connect 失败: %v", err)
	}

	deadline := time.Now().Add(testutil.RelaxUpper(4 * time.Second))
	for time.Now().Before(deadline) {
		if connCount.Load() >= 2 && mgr.State(tabKey, false).Status == "connected" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if connCount.Load() < 2 {
		t.Fatalf("期望异常断线后自动重连至第 2 次，实际 connCount=%d", connCount.Load())
	}

	// 手动断开不应触发再次重连
	before := connCount.Load()
	mgr.Disconnect(tabKey, 1000, "manual")
	time.Sleep(250 * time.Millisecond)
	if connCount.Load() != before {
		t.Fatalf("手动断开后不应再重连: before=%d after=%d", before, connCount.Load())
	}
}

func TestWSManager_LargeMessageAndRingLimit(t *testing.T) {
	s := &wsSession{
		tabKey:       "ws:ring",
		status:       "connected",
		fullPayloads: make(map[int][]byte),
		subs:         make(map[chan WSEvent]struct{}),
	}
	mgr := &WSManager{sessions: map[string]*wsSession{"ws:ring": s}}

	big := bytes.Repeat([]byte("A"), wsPreviewLimit+2048)
	s.mu.Lock()
	bigMsg := s.appendFrameLocked("down", "text", wsOpText, big, 0, "")
	s.mu.Unlock()
	if !bigMsg.Truncated || bigMsg.FullLen != len(big) {
		t.Fatalf("大消息应被截断并记录 FullLen: %+v", bigMsg)
	}
	full, ok := mgr.GetMessage("ws:ring", bigMsg.Seq)
	if !ok || len(full.Text) != len(big) {
		t.Fatalf("GetMessage 应能拉取大消息全文: ok=%v len=%d", ok, len(full.Text))
	}

	// 写入超过 2000 条，验证环形淘汰并清理 fullPayloads
	s.mu.Lock()
	for i := 0; i < wsMaxMessages+50; i++ {
		s.appendFrameLocked("down", "text", wsOpText, []byte("m"), 0, "")
	}
	s.mu.Unlock()
	st := mgr.State("ws:ring", false)
	if st.MsgCount != wsMaxMessages || st.Dropped != 51 {
		t.Fatalf("环形上限异常: count=%d dropped=%d", st.MsgCount, st.Dropped)
	}
	if _, still := s.fullPayloads[bigMsg.Seq]; still {
		t.Fatalf("被淘汰的大消息全文未清理")
	}
}

func TestWSConfigFromFlowAndExporters(t *testing.T) {
	f := &proxy.Flow{
		ID:     "flow-ws-1",
		Scheme: "https",
		Host:   "echo.example.com",
		Path:   "/socket",
		URL:    "https://echo.example.com/socket?token=abc#h",
		ReqHeaders: [][2]string{
			{"Host", "echo.example.com"},
			{"Upgrade", "websocket"},
			{"Connection", "Upgrade"},
			{"Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ=="},
			{"Sec-WebSocket-Version", "13"},
			{"Sec-WebSocket-Extensions", "permessage-deflate"},
			{"Sec-WebSocket-Protocol", "graphql-ws, json"},
			{"X-Custom", "1"},
		},
		IsWebSocket: true,
	}
	cfg := WSConfigFromFlow(f, DefaultRequestSettings())
	if cfg.URL.Base != "wss://echo.example.com/socket" {
		t.Fatalf("URL 未转为 wss://: got=%q", cfg.URL.Base)
	}
	if len(cfg.Subprotocols) != 2 || cfg.Subprotocols[0] != "graphql-ws" || cfg.Subprotocols[1] != "json" {
		t.Fatalf("Subprotocols 提取异常: %+v", cfg.Subprotocols)
	}
	for _, h := range cfg.Headers {
		low := strings.ToLower(h.Key)
		if low == "sec-websocket-key" || low == "sec-websocket-version" || low == "sec-websocket-extensions" || low == "upgrade" || low == "connection" || low == "sec-websocket-protocol" {
			t.Fatalf("未清洗瞬态升级头: %q", h.Key)
		}
	}
	if len(cfg.Headers) != 1 || cfg.Headers[0].Key != "X-Custom" {
		t.Fatalf("自定义请求头应保留: %+v", cfg.Headers)
	}

	cols := []*CollectionNode{
		{
			ID:   "c1",
			Name: "Mixed",
			Type: "collection",
			Items: []*CollectionNode{
				{ID: "w1", Name: "LiveWS", Type: "ws", WS: &cfg},
				{ID: "a1", Name: "PingAPI", Type: "api", API: &APIItem{Method: "GET", URL: URLSpec{Base: "https://example.com"}}},
			},
		},
	}
	if got := CountCollectionWSNodes(cols); got != 1 {
		t.Fatalf("CountCollectionWSNodes=%d want 1", got)
	}
	md := ExportCollectionMarkdownLocale(cols[0], "en")
	if !strings.Contains(md, "WS wss://echo.example.com/socket") || !strings.Contains(md, "graphql-ws") {
		t.Fatalf("Markdown 导出缺少 WS 章节: %s", md)
	}
	pm, err := ExportCollectionJSON("postman", cols)
	if err != nil {
		t.Fatalf("Postman 导出失败: %v", err)
	}
	if strings.Contains(pm, "LiveWS") || !strings.Contains(pm, "PingAPI") {
		t.Fatalf("Postman 导出应跳过 WS 节点并保留 API: %s", pm)
	}
}

func TestWSManager_AutoHeartbeat(t *testing.T) {
	var gotPing atomic.Int32
	srv := startMockWSServer(t, func(rw *bufio.ReadWriter, r *http.Request) {
		for {
			_, op, payload, err := readWSFrame(rw.Reader)
			if err != nil {
				return
			}
			if op == wsOpPing {
				gotPing.Add(1)
				_ = writeServerWSFrame(rw, wsOpPong, payload)
			} else if op == wsOpClose {
				return
			}
		}
	}, false)
	defer srv.Close()

	mgr := NewWSManager(NewStore(t.TempDir()), nil)
	defer mgr.CloseAll()

	wsURL := "ws://" + strings.TrimPrefix(srv.URL, "http://") + "/hb"
	cfg := WSConfig{
		ID:       "ws-hb",
		Type:     "ws",
		Name:     "HB",
		URL:      URLSpec{Base: wsURL},
		Settings: DefaultWSSettings(DefaultRequestSettings()),
	}
	cfg.Settings.Proxy = ProxySetting{Type: "none"}
	cfg.Settings.HeartbeatEnabled = true
	cfg.Settings.HeartbeatIntervalMs = 120

	if _, err := mgr.Connect("ws:hb", cfg); err != nil {
		t.Fatalf("Connect 失败: %v", err)
	}
	deadline := time.Now().Add(testutil.RelaxUpper(3 * time.Second))
	for time.Now().Before(deadline) {
		if gotPing.Load() >= 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = io.EOF
	t.Fatalf("自动心跳未在超时内发送 Ping")
}

type testWSProxyBridge struct {
	addr string
	port int
}

func (b *testWSProxyBridge) ProxyAddr() string        { return b.addr }
func (b *testWSProxyBridge) ProxyPort() int           { return b.port }
func (b *testWSProxyBridge) IsCapturing() bool        { return true }
func (b *testWSProxyBridge) CACertPEM() []byte        { return nil }
func (b *testWSProxyBridge) UpstreamProxyURL() string { return "" }
func (b *testWSProxyBridge) ScriptEnv() proxy.ScriptEnv {
	return proxy.ScriptEnv{}
}

func TestWSManager_DebugProxyCapturesFlow(t *testing.T) {
	srv := startMockWSServer(t, func(rw *bufio.ReadWriter, r *http.Request) {
		for {
			_, op, payload, err := readWSFrame(rw.Reader)
			if err != nil {
				return
			}
			if op == wsOpText {
				_ = writeServerWSFrame(rw, wsOpText, append([]byte("px:"), payload...))
			} else if op == wsOpClose {
				_ = writeServerWSFrame(rw, wsOpClose, payload)
				return
			}
		}
	}, false)
	defer srv.Close()

	// 分配空闲本地端口启动真实 proxy.Server
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("分配端口失败: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	addr := ln.Addr().String()
	_ = ln.Close()

	psrv := proxy.New(addr, nil)
	psrv.SetCapturing(true)
	go func() { _ = psrv.Start() }()
	defer psrv.Stop()
	// 等待代理监听就绪
	readyDeadline := time.Now().Add(testutil.RelaxUpper(2 * time.Second))
	for time.Now().Before(readyDeadline) {
		if c, derr := net.DialTimeout("tcp", addr, 50*time.Millisecond); derr == nil {
			_ = c.Close()
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	bridge := &testWSProxyBridge{addr: addr, port: port}
	mgr := NewWSManager(NewStore(t.TempDir()), bridge)
	defer mgr.CloseAll()

	wsURL := "ws://" + strings.TrimPrefix(srv.URL, "http://") + "/dbg"
	cfg := WSConfig{
		ID:       "ws-dbg",
		Type:     "ws",
		Name:     "DBG",
		URL:      URLSpec{Base: wsURL},
		Settings: DefaultWSSettings(DefaultRequestSettings()),
	}
	cfg.Settings.Proxy = ProxySetting{Type: "debug"}

	tabKey := "ws:dbg"
	if _, err := mgr.Connect(tabKey, cfg); err != nil {
		t.Fatalf("经调试代理 Connect 失败: %v", err)
	}
	waitForStatus(t, mgr, tabKey, "connected")

	if _, err := mgr.Send(WSSendRequest{TabKey: tabKey, Mode: "text", Payload: "hello-proxy"}); err != nil {
		t.Fatalf("经调试代理 Send 失败: %v", err)
	}

	deadline := time.Now().Add(testutil.RelaxUpper(3 * time.Second))
	var sawEcho, sawFlow bool
	for time.Now().Before(deadline) && (!sawEcho || !sawFlow) {
		for _, m := range mgr.State(tabKey, true).Messages {
			if m.Dir == "down" && m.Kind == "text" && m.Text == "px:hello-proxy" {
				sawEcho = true
			}
		}
		for _, f := range psrv.Flows() {
			if f != nil && f.IsWebSocket && strings.Contains(f.URL, "/dbg") {
				sawFlow = true
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !sawEcho {
		t.Fatalf("未收到经调试代理回显的消息")
	}
	if !sawFlow {
		t.Fatalf("主抓包列表中未记录调试代理发出的 WebSocket 会话")
	}
}

func TestWSManager_AutoReconnectStopsAtMaxAttempts(t *testing.T) {
	dropConn := make(chan struct{})
	srv := startMockWSServer(t, func(rw *bufio.ReadWriter, r *http.Request) {
		<-dropConn
	}, false)

	mgr := NewWSManager(NewStore(t.TempDir()), nil)
	defer mgr.CloseAll()

	wsURL := "ws://" + strings.TrimPrefix(srv.URL, "http://") + "/rc-max"
	cfg := WSConfig{
		ID:       "ws-rc-max",
		Type:     "ws",
		Name:     "RCMax",
		URL:      URLSpec{Base: wsURL},
		Settings: DefaultWSSettings(DefaultRequestSettings()),
	}
	cfg.Settings.Proxy = ProxySetting{Type: "none"}
	cfg.Settings.ReconnectEnabled = true
	cfg.Settings.ReconnectMaxAttempts = 2
	cfg.Settings.ReconnectBaseMs = 20
	cfg.Settings.ReconnectMaxMs = 40
	cfg.Settings.TimeoutMs = 500

	tabKey := "ws:rc-max"
	if _, err := mgr.Connect(tabKey, cfg); err != nil {
		close(dropConn)
		srv.Close()
		t.Fatalf("Connect 失败: %v", err)
	}
	waitForStatus(t, mgr, tabKey, "connected")

	// 关闭服务端监听并断开当前连接，迫使后续重连持续失败
	_ = srv.Listener.Close()
	close(dropConn)
	defer srv.Close()

	deadline := time.Now().Add(testutil.RelaxUpper(3 * time.Second))
	for time.Now().Before(deadline) {
		st := mgr.State(tabKey, false)
		if st.Status == "disconnected" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	st := mgr.State(tabKey, false)
	if st.Status != "disconnected" {
		t.Fatalf("达到最大重连次数后应停止并变为 disconnected，实际 status=%s attempt=%d", st.Status, st.ReconnectAttempt)
	}
	if st.ReconnectAttempt != 2 {
		t.Fatalf("期望重连尝试次数为 2，实际 %d", st.ReconnectAttempt)
	}
	time.Sleep(120 * time.Millisecond)
	after := mgr.State(tabKey, false)
	if after.Status != "disconnected" || after.ReconnectAttempt != 2 {
		t.Fatalf("达到上限后不应继续重连: status=%s attempt=%d", after.Status, after.ReconnectAttempt)
	}
}

func TestWSManager_AutoReconnectResetsAttemptAfterSuccess(t *testing.T) {
	var connCount atomic.Int32
	srv := startMockWSServer(t, func(rw *bufio.ReadWriter, r *http.Request) {
		n := connCount.Add(1)
		if n <= 2 {
			// 第 1 次（初连）和第 2 次（首次重连成功）建立后稍后断开，验证重连成功后计数归零
			time.Sleep(30 * time.Millisecond)
			return
		}
		for {
			_, op, payload, err := readWSFrame(rw.Reader)
			if err != nil {
				return
			}
			if op == wsOpClose {
				_ = writeServerWSFrame(rw, wsOpClose, payload)
				return
			}
		}
	}, false)
	defer srv.Close()

	mgr := NewWSManager(NewStore(t.TempDir()), nil)
	defer mgr.CloseAll()

	wsURL := "ws://" + strings.TrimPrefix(srv.URL, "http://") + "/rc-reset"
	cfg := WSConfig{
		ID:       "ws-rc-reset",
		Type:     "ws",
		Name:     "RCReset",
		URL:      URLSpec{Base: wsURL},
		Settings: DefaultWSSettings(DefaultRequestSettings()),
	}
	cfg.Settings.Proxy = ProxySetting{Type: "none"}
	cfg.Settings.ReconnectEnabled = true
	cfg.Settings.ReconnectMaxAttempts = 1
	cfg.Settings.ReconnectBaseMs = 20
	cfg.Settings.ReconnectMaxMs = 40

	tabKey := "ws:rc-reset"
	if _, err := mgr.Connect(tabKey, cfg); err != nil {
		t.Fatalf("Connect 失败: %v", err)
	}

	deadline := time.Now().Add(testutil.RelaxUpper(3 * time.Second))
	for time.Now().Before(deadline) {
		if connCount.Load() >= 3 && mgr.State(tabKey, false).Status == "connected" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if connCount.Load() < 3 || mgr.State(tabKey, false).Status != "connected" {
		t.Fatalf("重连成功后再次断线应重置计数并重新连上第 3 次，实际 connCount=%d status=%s",
			connCount.Load(), mgr.State(tabKey, false).Status)
	}
}
