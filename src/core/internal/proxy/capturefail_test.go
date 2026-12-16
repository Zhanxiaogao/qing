package proxy

import (
	"net"
	"strings"
	"testing"
	"time"
)

// prefixConn 必须记住「前缀之后」从底层连接读走的字节（extras）。
//
// 为什么必须记：BRANCH-4 握手失败要降级盲转发时，
// 原来只回放 pre —— 而 Handshake 会从底层连接继续读，
// 那部分字节被 prefixConn 丢弃 ⇒ 上游收到残缺 ClientHello 必然断开。
// 触发条件正是 peekClientHello 返回**半截**的场景（PEEK-SHORT：
// ClientHello 跨 TCP 段到达 + 读超时，弱网 / 手机端首包慢）。
func TestPrefixConn_RecordsExtrasBeyondPrefix(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	go func() {
		_, _ = c2.Write([]byte("EXTRA-BYTES"))
	}()

	pc := &prefixConn{Conn: c1, prefix: []byte("PREFIX"), record: true}
	buf := make([]byte, 64)

	// ① 先吃掉前缀 —— 这段来自缓冲，不该被算进 extras
	n, err := pc.Read(buf)
	if err != nil || string(buf[:n]) != "PREFIX" {
		t.Fatalf("第一次读应返回前缀 %q，实得 %q err=%v", "PREFIX", buf[:n], err)
	}
	if got := pc.extras(); len(got) != 0 {
		t.Fatalf("吃前缀阶段不该记录 extras，实得 %q", got)
	}

	// ② 再读底层连接 —— 这段**必须**被记下来，供降级时回放
	done := make(chan struct{})
	var n2 int
	var err2 error
	go func() {
		defer close(done)
		buf2 := make([]byte, 64)
		n2, err2 = pc.Read(buf2)
		if err2 == nil && n2 > 0 {
			// 只为拿到字节内容，测试自己再断言 extras
			_ = buf2
		}
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("读底层连接超时")
	}
	if err2 != nil {
		t.Fatalf("第二次读失败: %v", err2)
	}
	if got := string(pc.extras()); got != "EXTRA-BYTES" {
		t.Fatalf("extras 应记下 %q，实得 %q", "EXTRA-BYTES", got)
	}
}

// 回放内容必须「前缀 + 额外字节」恰好还原客户端发出的流 —— 多一字节少一字节
// 都会让 TLS 记录层解析失败（它对字节数极其敏感）。
func TestPrefixConn_PrefixPlusExtrasEqualsClientStream(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	go func() {
		_, _ = c2.Write([]byte("WORLD"))
	}()

	pre := []byte("HELLO")
	pc := &prefixConn{Conn: c1, prefix: append([]byte{}, pre...), record: true}
	buf := make([]byte, 64)

	if _, err := pc.Read(buf); err != nil { // 吃前缀
		t.Fatal(err)
	}
	if _, err := pc.Read(buf); err != nil { // 吃底层
		t.Fatal(err)
	}

	replay := append(append([]byte{}, pre...), pc.extras()...)
	if string(replay) != "HELLOWORLD" {
		t.Fatalf("回放应为 %q，实得 %q —— 多一字节少一字节都会让 TLS 解析失败", "HELLOWORLD", replay)
	}
}

// openFailFlow 是「qing 自己抓不成」，**不受** SSLSilentBypass 影响 —— 失败必须永远可见。
// （silent 开关是给「用户配置的绕行」用的；失败如果也被隐藏，用户只会以为是网络问题。）
func TestOpenFailFlow_IgnoresSilentBypass(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	cfg := DefaultSSLProxyingConfig()
	cfg.Profiles[0].Silent = true
	s.SetSSLProxying(&cfg)
	if !s.SSLSilentBypass() {
		t.Fatal("前置不成立：SSLSilentBypass 应为 true")
	}

	// 对照：绕行确实被静音
	if f := s.openBypassFlow("1.2.3.4:5678", "example.com:443", ""); f != nil {
		t.Fatalf("对照组：silent=true 时绕行不该建会话，实得 %+v", f)
	}

	f := s.openFailFlow("1.2.3.4:5678", "example.com:443", "example.com", "MITM 失败：测试原因")
	if f == nil {
		t.Fatal("失败会话必须建 —— 它不受 silent 开关影响")
	}
	if !strings.Contains(f.StatusText, "MITM 失败") {
		t.Errorf("StatusText 应带原因，实得 %q", f.StatusText)
	}
	if !strings.Contains(f.Error, "测试原因") {
		t.Errorf("Error 应带原因（界面红点靠它），实得 %q", f.Error)
	}
	s.mu.RLock()
	_, ok := s.flowIdx[f.ID]
	s.mu.RUnlock()
	if !ok {
		t.Error("失败会话应已入库")
	}
}

// 失败会话要沿用「无 HTTP 内容的隧道」语义：StatusCode=0、Tunnel=true。
func TestOpenFailFlow_KeepsTunnelSemantics(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := s.openFailFlow("1.2.3.4:5678", "example.com:443", "example.com", "TLS 握手失败")
	if f.StatusCode != 0 {
		t.Errorf("没有 HTTP 语义可填，StatusCode 应为 0，实得 %d", f.StatusCode)
	}
	if !f.Tunnel {
		t.Error("应标记 Tunnel（前端据此显示「未解密」而不是拿 0 当错误）")
	}
	if f.Method != "CONNECT" {
		t.Errorf("Method 应为 CONNECT，实得 %q", f.Method)
	}
	if !strings.Contains(f.StatusText, "握手失败") {
		t.Errorf("StatusText 应带原因，实得 %q", f.StatusText)
	}
}
