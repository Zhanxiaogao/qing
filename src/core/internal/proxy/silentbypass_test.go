package proxy

import (
	"testing"

	"net"
)

// ① silent=false（默认）：绕行也要建会话
func TestOpenBypassFlow_DefaultRecords(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	// 默认配置（无 sslCfg 下发）⇒ SSLSilentBypass 为 false
	f := s.openBypassFlow("1.2.3.4:5678", "example.com:443", "example.com")
	if f == nil {
		t.Fatal("默认（silent=false）应记录绕行流量")
	}
	if f.Method != "CONNECT" {
		t.Errorf("Method 应为 CONNECT，实际 %q", f.Method)
	}
	if !f.Tunnel {
		t.Error("应标记 Tunnel（前端据此显示锁图标）")
	}
	if f.Host != "example.com" {
		t.Errorf("Host = %q", f.Host)
	}
	if f.ServerPort != 443 {
		t.Errorf("ServerPort = %d", f.ServerPort)
	}
	if f.StatusCode != 0 {
		t.Errorf("绕行没有 HTTP 状态码，应为 0，实际 %d", f.StatusCode)
	}
	if f.StatusText == "" {
		t.Error("StatusText 应有说明文字")
	}
	if f.URL == "" {
		t.Error("URL 不应为空")
	}
	// 已入库
	s.mu.RLock()
	_, ok := s.flowIdx[f.ID]
	s.mu.RUnlock()
	if !ok {
		t.Error("会话应已入库")
	}
}

// ② silent=true：不建会话（零开销）
func TestOpenBypassFlow_SilentSkips(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	cfg := DefaultSSLProxyingConfig()
	cfg.Profiles[0].Silent = true // 选中第 0 个
	s.SetSSLProxying(&cfg)
	if !s.SSLSilentBypass() {
		t.Fatal("前置：SSLSilentBypass 应为 true")
	}
	f := s.openBypassFlow("1.2.3.4:5678", "example.com:443", "")
	if f != nil {
		t.Errorf("silent=true 时不应建会话，实际 %+v", f)
	}
	// 库里也不该多出东西
	s.mu.RLock()
	n := len(s.flows)
	s.mu.RUnlock()
	if n != 0 {
		t.Errorf("库中不应有会话，实际 %d 条", n)
	}
}

// ③ 用 SNI 做展示名（CDN 场景 CONNECT 目标是 IP）
func TestOpenBypassFlow_UsesSNI(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := s.openBypassFlow("1.2.3.4:5678", "203.0.113.9:443", "real.example.com")
	if f == nil {
		t.Fatal("应记录")
	}
	if f.URL != "https://real.example.com/" {
		t.Errorf("URL 应用 SNI 展示，实际 %q", f.URL)
	}
	// Host 仍保留 CONNECT 目标（便于对齐列表「域名」列语义）
	if f.Host != "203.0.113.9" {
		t.Errorf("Host 应是 CONNECT 目标，实际 %q", f.Host)
	}
}

// ④ 结束时回填字节与时长
func TestCloseBypassFlow_FillsCounters(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := s.openBypassFlow("1.2.3.4:5678", "example.com:443", "")
	if f == nil {
		t.Fatal("应记录")
	}
	s.closeBypassFlow(f, 1024, 4096, 1500*1000*1000, "")

	s.mu.RLock()
	cur := s.flowIdx[f.ID]
	var reqSize, respSize, total int
	var dur int64
	if cur != nil {
		reqSize, respSize, total, dur = cur.ReqSize, cur.RespSize, cur.TotalSize, cur.DurationMs
	}
	s.mu.RUnlock()

	if reqSize != 1024 {
		t.Errorf("ReqSize = %d", reqSize)
	}
	if respSize != 4096 {
		t.Errorf("RespSize = %d", respSize)
	}
	if total != 5120 {
		t.Errorf("TotalSize = %d", total)
	}
	if dur != 1500 {
		t.Errorf("DurationMs = %d", dur)
	}
}

// ⑤ closeBypassFlow 对 nil / 已淘汰会话都要安全
func TestCloseBypassFlow_NilAndEvicted(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	s.closeBypassFlow(nil, 1, 2, 0, "") // 不应 panic

	f := s.openBypassFlow("1.2.3.4:5678", "a.com:443", "")
	if f == nil {
		t.Fatal("应记录")
	}
	// 模拟被上限淘汰
	s.mu.Lock()
	delete(s.flowIdx, f.ID)
	s.mu.Unlock()
	s.closeBypassFlow(f, 1, 2, 0, "") // 不应 panic
}

// ⑥ countingConn 真的在计数
func TestCountingConn_Counts(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	cc := &countingConn{Conn: c1}
	go func() {
		buf := make([]byte, 16)
		_, _ = c2.Read(buf)
		_, _ = c2.Write([]byte("hello"))
	}()

	_, _ = cc.Write([]byte("abcdef")) // 6 字节
	buf := make([]byte, 16)
	_, _ = cc.Read(buf) // 5 字节

	if cc.n != 11 {
		t.Errorf("countingConn 应计 11 字节（写6+读5），实际 %d", cc.n)
	}
}
