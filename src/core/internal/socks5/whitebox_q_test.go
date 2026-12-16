package socks5

// internal/socks5 白盒补充测试。
//
// 目标：闭合 whitebox-brief 简报列出的每一个未覆盖函数 / 分支：
// socks4.go: handleConn(0x04/其他版本)、versionConn.Read/CloseWrite、
// writeSOCKS4Reply、readUntilNull、handleSOCKS4 全路径
// socks5.go: targetAllowed(拒绝)、halfCloseWrite(不支持半关闭)、StartAt(监听错误)、
// Restart、StartBackground(成功/重试失败)、Start(成功/错误)、
// Close(未启动)、readSOCKS5UserPass 全部错误分支、handle 全部解析分支
//
// 只新增，不改动产品代码与既有测试。
// 断言均可区分好坏实现：要么校验协议应答字节，要么校验「是否按时返回 / 是否闭合」。

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"
)

// ---------- 测试辅助 ----------

// wqSink 记录隧道生命周期，供断言（-race 下用互斥保护）。
type wqSink struct {
	mu       sync.Mutex
	opens    int
	closes   int
	targets  []string
	up, down int64
}

func (s *wqSink) OnTunnelOpen(clientAddr, target string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opens++
	s.targets = append(s.targets, target)
	return "wq-tun"
}

func (s *wqSink) OnTunnelClose(id string, up, down int64, d time.Duration, errMsg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closes++
	s.up, s.down = up, down
}

func (s *wqSink) stats() (opens, closes int, up, down int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opens, s.closes, s.up, s.down
}

// wqFreeAddr 取得一个当前空闲的回环地址（先占用再释放）。
func wqFreeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func wqPort(t *testing.T, addr string) int {
	t.Helper()
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split %q: %v", addr, err)
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		t.Fatalf("atoi %q: %v", p, err)
	}
	return n
}

func wqDial(t *testing.T, addr string) net.Conn {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	return c
}

func wqGreet(t *testing.T, c net.Conn) {
	t.Helper()
	if _, err := c.Write([]byte{0x05, 0x01, 0x00}); err != nil {
		t.Fatalf("写问候失败: %v", err)
	}
	got := make([]byte, 2)
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("读问候应答失败: %v", err)
	}
	if got[0] != 0x05 || got[1] != 0x00 {
		t.Fatalf("问候应答 = %x，want 05 00", got)
	}
}

func wqReadReply(t *testing.T, c net.Conn) []byte {
	t.Helper()
	rep := make([]byte, 10)
	if _, err := io.ReadFull(c, rep); err != nil {
		t.Fatalf("读 CONNECT 应答失败: %v", err)
	}
	return rep
}

func wqWait(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("等待超时: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// wqHandshakeAt 轮询等待服务就绪，再做一次 no-auth 握手（成功即证明端口在监听）。
func wqHandshakeAt(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		c, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(2 * time.Second))
			wqGreet(t, c)
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("服务未就绪: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func wqIPv4Req(cmd byte, ip net.IP, port int) []byte {
	req := []byte{0x05, cmd, 0x00, 0x01}
	req = append(req, ip.To4()...)
	return append(req, byte(port>>8), byte(port&0xff))
}

func wqDomainReq(cmd byte, host string, port int) []byte {
	req := []byte{0x05, cmd, 0x00, 0x03, byte(len(host))}
	req = append(req, []byte(host)...)
	return append(req, byte(port>>8), byte(port&0xff))
}

func wqIPv6Req(cmd byte, ip net.IP, port int) []byte {
	req := []byte{0x05, cmd, 0x00, 0x04}
	req = append(req, ip.To16()...)
	return append(req, byte(port>>8), byte(port&0xff))
}

// wqDriveFunc 起一个只接受一次连接的监听，在服务端跑 fn；客户端写入 payload 后
// 半关闭写方向，等 fn 返回，最后回读所有剩余字节（用于校验「是否应答 / 是否闭合」）。
func wqDriveFunc(t *testing.T, fn func(net.Conn), payload []byte) []byte {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, aerr := ln.Accept()
		if aerr != nil {
			return
		}
		fn(c)
	}()
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()
	if len(payload) > 0 {
		_, _ = c.Write(payload)
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("被测函数未在 3s 内返回，payload=%x", payload)
	}
	_ = c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	rest, _ := io.ReadAll(c)
	return rest
}

// ---------- SOCKS4 / 4a ----------

// SOCKS4 CONNECT 成功：应答 0x5A，隧道双向透传并上报 sink。
func TestWQ_SOCKS4_ConnectGrantedAndRelay(t *testing.T) {
	echo := startEchoServer(t)
	ea := echo.Addr().(*net.TCPAddr)

	sink := &wqSink{}
	s := New("127.0.0.1:0", nil, sink)
	ln := startSOCKS(t, s)

	c := wqDial(t, ln.Addr().String())
	req := []byte{0x04, 0x01, byte(ea.Port >> 8), byte(ea.Port & 0xff)}
	req = append(req, ea.IP.To4()...)
	req = append(req, []byte("user\x00")...) // USERID + NUL，内容不校验
	if _, err := c.Write(req); err != nil {
		t.Fatalf("写 SOCKS4 请求失败: %v", err)
	}
	rep := make([]byte, 8)
	if _, err := io.ReadFull(c, rep); err != nil {
		t.Fatalf("读 SOCKS4 应答失败: %v", err)
	}
	if rep[0] != 0x00 || rep[1] != socks4Granted {
		t.Fatalf("SOCKS4 应答 = %x，want [00 5A]", rep)
	}
	if _, err := c.Write([]byte("ping")); err != nil {
		t.Fatalf("隧道写失败: %v", err)
	}
	got := make([]byte, 4)
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("隧道读失败: %v", err)
	}
	if string(got) != "ping" {
		t.Fatalf("回显 = %q，want \"ping\"", got)
	}
	wqWait(t, func() bool { o, _, _, _ := sink.stats(); return o == 1 }, "OnTunnelOpen")
	_ = c.Close()
	wqWait(t, func() bool { _, cl, _, _ := sink.stats(); return cl == 1 }, "OnTunnelClose")
	_, _, up, down := sink.stats()
	if up < 4 || down < 4 {
		t.Fatalf("计数异常 up=%d down=%d（期望各 >=4）", up, down)
	}
}

// SOCKS4a：IP=0.0.0.1 触发域名扩展，域名放 USERID 之后再跟 NUL。
func TestWQ_SOCKS4a_DomainGranted(t *testing.T) {
	echo := startEchoServer(t)
	ea := echo.Addr().(*net.TCPAddr)

	s := New("127.0.0.1:0", nil, nil)
	ln := startSOCKS(t, s)

	c := wqDial(t, ln.Addr().String())
	req := []byte{0x04, 0x01, byte(ea.Port >> 8), byte(ea.Port & 0xff), 0x00, 0x00, 0x00, 0x01}
	req = append(req, []byte("user\x00")...)
	req = append(req, []byte("127.0.0.1\x00")...)
	if _, err := c.Write(req); err != nil {
		t.Fatalf("写 SOCKS4a 请求失败: %v", err)
	}
	rep := make([]byte, 8)
	if _, err := io.ReadFull(c, rep); err != nil {
		t.Fatalf("读 SOCKS4a 应答失败: %v", err)
	}
	if rep[1] != socks4Granted {
		t.Fatalf("SOCKS4a 应答码 = 0x%02x，want 0x5A", rep[1])
	}
	if _, err := c.Write([]byte("hi")); err != nil {
		t.Fatalf("隧道写失败: %v", err)
	}
	got := make([]byte, 2)
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("隧道读失败: %v", err)
	}
	if string(got) != "hi" {
		t.Fatalf("回显 = %q，want \"hi\"", got)
	}
}

// SOCKS4a 域名长度为空 → 拒绝（0x5B），一个字节都不拨出去。
func TestWQ_SOCKS4a_EmptyDomainRejected(t *testing.T) {
	s := New("127.0.0.1:0", nil, nil)
	ln := startSOCKS(t, s)

	c := wqDial(t, ln.Addr().String())
	req := []byte{0x04, 0x01, 0x00, 0x50, 0x00, 0x00, 0x00, 0x01}
	req = append(req, []byte("\x00")...) // USERID 空
	req = append(req, []byte("\x00")...) // 域名空
	if _, err := c.Write(req); err != nil {
		t.Fatalf("写请求失败: %v", err)
	}
	rep := make([]byte, 8)
	if _, err := io.ReadFull(c, rep); err != nil {
		t.Fatalf("读应答失败: %v", err)
	}
	if rep[1] != socks4Rejected {
		t.Fatalf("空域名应答码 = 0x%02x，want 0x5B", rep[1])
	}
}

// 仅支持 CONNECT：CD=0x02（BIND）→ 0x5B。
func TestWQ_SOCKS4_NonConnectRejected(t *testing.T) {
	s := New("127.0.0.1:0", nil, nil)
	ln := startSOCKS(t, s)

	c := wqDial(t, ln.Addr().String())
	req := []byte{0x04, 0x02, 0x00, 0x50, 127, 0, 0, 1}
	req = append(req, []byte("\x00")...)
	if _, err := c.Write(req); err != nil {
		t.Fatalf("写请求失败: %v", err)
	}
	rep := make([]byte, 8)
	if _, err := io.ReadFull(c, rep); err != nil {
		t.Fatalf("读应答失败: %v", err)
	}
	if rep[1] != socks4Rejected {
		t.Fatalf("非 CONNECT 应答码 = 0x%02x，want 0x5B", rep[1])
	}
}

// 目标不可达 → 0x5B。
func TestWQ_SOCKS4_DialFailRejected(t *testing.T) {
	closedPort := wqPort(t, wqFreeAddr(t))
	s := New("127.0.0.1:0", nil, nil)
	ln := startSOCKS(t, s)

	c := wqDial(t, ln.Addr().String())
	req := []byte{0x04, 0x01, byte(closedPort >> 8), byte(closedPort & 0xff), 127, 0, 0, 1}
	req = append(req, []byte("\x00")...)
	if _, err := c.Write(req); err != nil {
		t.Fatalf("写请求失败: %v", err)
	}
	rep := make([]byte, 8)
	if _, err := io.ReadFull(c, rep); err != nil {
		t.Fatalf("读应答失败: %v", err)
	}
	if rep[1] != socks4Rejected {
		t.Fatalf("拨号失败应答码 = 0x%02x，want 0x5B", rep[1])
	}
}

// SOCKS4 各段短读 / 版本不符 → 直接返回，不应答。
func TestWQ_HandleSOCKS4_MalformedRequests(t *testing.T) {
	s := New("127.0.0.1:0", nil, nil)
	cases := []struct {
		name string
		in   []byte
	}{
		{"空连接", nil},
		{"版本非4", []byte{0x05, 0x01}},
		{"缺CMD", []byte{0x04}},
		{"端口短读", []byte{0x04, 0x01, 0x00}},
		{"IP短读", []byte{0x04, 0x01, 0x00, 0x50, 127, 0, 0}},
		{"USERID无NUL", []byte{0x04, 0x01, 0x00, 0x50, 127, 0, 0, 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rest := wqDriveFunc(t, s.handleSOCKS4, c.in)
			if len(rest) != 0 {
				t.Fatalf("孤立请求不应有应答，得 %x（payload=%x）", rest, c.in)
			}
		})
	}
}

// ---------- versionConn ----------

// wqShortErrReader 一次性返回数据 + io.EOF，用于命中 bufio 的「大读直通」路径。
type wqShortErrReader struct{}

func (wqShortErrReader) Read(p []byte) (int, error) {
	return copy(p, []byte("hello")), io.EOF
}

func TestWQ_VersionConn_ReadAndCloseWrite(t *testing.T) {
	t.Run("首字节注入_p长度1", func(t *testing.T) {
		pr, pw := net.Pipe()
		defer pr.Close()
		defer pw.Close()
		vc := &versionConn{Conn: pr, r: bufio.NewReader(pr), first: 0xAB}
		b := make([]byte, 1)
		n, err := vc.Read(b)
		if n != 1 || err != nil || b[0] != 0xAB {
			t.Fatalf("Read = (%d,%v,%x)，want (1,nil,ab)", n, err, b)
		}
	})

	t.Run("首字节加底层数据", func(t *testing.T) {
		pr, pw := net.Pipe()
		defer pr.Close()
		defer pw.Close()
		vc := &versionConn{Conn: pr, r: bufio.NewReader(pr), first: 0xAB}
		go func() { _, _ = pw.Write([]byte("xyz")) }()
		b := make([]byte, 8)
		n, err := vc.Read(b)
		if err != nil || n != 4 || b[0] != 0xAB || string(b[1:4]) != "xyz" {
			t.Fatalf("Read = (%d,%v,%q)，want 4/ab+xyz", n, err, b[:n])
		}
	})

	t.Run("given后直读", func(t *testing.T) {
		pr, pw := net.Pipe()
		defer pr.Close()
		defer pw.Close()
		vc := &versionConn{Conn: pr, r: bufio.NewReader(pr), first: 0xAB, given: true}
		go func() { _, _ = pw.Write([]byte("hi")) }()
		b := make([]byte, 4)
		n, err := vc.Read(b)
		if err != nil || n != 2 || string(b[:2]) != "hi" {
			t.Fatalf("Read = (%d,%v,%q)，want 2/hi", n, err, b[:n])
		}
	})

	t.Run("底层数据同时带错误", func(t *testing.T) {
		// 小缓冲 + 大 p：bufio 走「大读直通」，底层返回 (5, io.EOF)。
		vc := &versionConn{Conn: nil, r: bufio.NewReaderSize(wqShortErrReader{}, 8), first: 0xAB}
		b := make([]byte, 100)
		n, err := vc.Read(b)
		if err != nil || n != 6 || b[0] != 0xAB || string(b[1:6]) != "hello" {
			t.Fatalf("Read = (%d,%v,%q)，want 6/ab+hello", n, err, b[:n])
		}
	})

	t.Run("CloseWrite_透传TCP", func(t *testing.T) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("listen: %v", err)
		}
		defer ln.Close()
		accepted := make(chan net.Conn, 1)
		go func() { c, _ := ln.Accept(); accepted <- c }()
		cli, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		defer cli.Close()
		srv := <-accepted
		defer srv.Close()
		vc := &versionConn{Conn: cli}
		if err := vc.CloseWrite(); err != nil {
			t.Fatalf("TCP 上 CloseWrite 应透传成功，得 %v", err)
		}
	})

	t.Run("CloseWrite_底层不支持", func(t *testing.T) {
		pr, pw := net.Pipe()
		defer pr.Close()
		defer pw.Close()
		vc := &versionConn{Conn: pr}
		if err := vc.CloseWrite(); err == nil {
			t.Fatal("net.Pipe 不支持 CloseWrite，应返回错误")
		}
	})
}

// halfCloseWrite：net.Pipe 不支持半关闭（false），TCP 支持（true）。
func TestWQ_HalfCloseWrite_Unsupported(t *testing.T) {
	pr, pw := net.Pipe()
	defer pr.Close()
	defer pw.Close()
	if halfCloseWrite(pr) {
		t.Fatal("net.Pipe 不应被判定为支持半关闭")
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	ch := make(chan net.Conn, 1)
	go func() { c, _ := ln.Accept(); ch <- c }()
	cli, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer cli.Close()
	srv := <-ch
	defer srv.Close()
	if !halfCloseWrite(cli) {
		t.Fatal("TCP 应被判定为支持半关闭")
	}
}

// ---------- handleConn 分发 ----------

// 版本字节既非 5 也非 4 → 直接关闭；读版本即失败（空连接）→ 关闭。
func TestWQ_HandleConn_Dispatch(t *testing.T) {
	s := New("127.0.0.1:0", nil, nil)

	if rest := wqDriveFunc(t, s.handleConn, []byte{0x03, 0x00}); len(rest) != 0 {
		t.Fatalf("未知版本不应有应答，得 %x", rest)
	}
	if rest := wqDriveFunc(t, s.handleConn, nil); len(rest) != 0 {
		t.Fatalf("空连接不应有应答，得 %x", rest)
	}
}

// ---------- SOCKS5 handle 解析分支 ----------

// 问候 + 不完整请求 → 各解析点报错返回，均不应答。
func TestWQ_Handle_MalformedRequests(t *testing.T) {
	s := New("127.0.0.1:0", nil, nil)
	g := []byte{0x05, 0x01, 0x00}
	cat := func(parts ...[]byte) []byte {
		var out []byte
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	cases := []struct {
		name string
		in   []byte
		want []byte // 期望回读到的剩余字节；nil=不应答
	}{
		// 问候完成前失败：不应答。
		{"空连接", nil, nil},
		{"版本非5", []byte{0x04, 0x01, 0x00}, nil},
		{"缺NMETHODS", []byte{0x05}, nil},
		{"方法列表短读", []byte{0x05, 0x02, 0x00}, nil},
		// 问候已完成（服务端已回 05 00），请求阶段失败：只应见问候应答。
		{"仅问候", g, []byte{0x05, 0x00}},
		{"请求版本非5", cat(g, []byte{0x04}), []byte{0x05, 0x00}},
		{"缺CMD", cat(g, []byte{0x05}), []byte{0x05, 0x00}},
		{"缺RSV", cat(g, []byte{0x05, 0x01}), []byte{0x05, 0x00}},
		{"缺ATYP", cat(g, []byte{0x05, 0x01, 0x00}), []byte{0x05, 0x00}},
		{"IPv4短读", cat(g, []byte{0x05, 0x01, 0x00, 0x01, 127, 0, 0}), []byte{0x05, 0x00}},
		{"域名长度缺失", cat(g, []byte{0x05, 0x01, 0x00, 0x03}), []byte{0x05, 0x00}},
		{"域名正文短读", cat(g, []byte{0x05, 0x01, 0x00, 0x03, 0x05, 'a', 'b'}), []byte{0x05, 0x00}},
		{"IPv6短读", cat(g, []byte{0x05, 0x01, 0x00, 0x04, 0, 0, 0, 0, 0}), []byte{0x05, 0x00}},
		{"ATYP非法", cat(g, []byte{0x05, 0x01, 0x00, 0x07}), []byte{0x05, 0x00}},
		{"端口短读", cat(g, []byte{0x05, 0x01, 0x00, 0x01, 127, 0, 0, 1}), []byte{0x05, 0x00}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rest := wqDriveFunc(t, s.handle, c.in)
			if !bytes.Equal(rest, c.want) {
				t.Fatalf("剩余字节 = %x，want %x（payload=%x）", rest, c.want, c.in)
			}
		})
	}
}

// SOCKS5 IPv4 CONNECT 成功：应答 0x00、透传、双向半关闭、sink 上报。
func TestWQ_SOCKS5_ConnectIPv4RelaySink(t *testing.T) {
	echo := startEchoServer(t)
	ea := echo.Addr().(*net.TCPAddr)

	sink := &wqSink{}
	s := New("127.0.0.1:0", nil, sink)
	ln := startSOCKS(t, s)

	c := wqDial(t, ln.Addr().String())
	wqGreet(t, c)
	if _, err := c.Write(wqIPv4Req(0x01, net.IPv4(127, 0, 0, 1), ea.Port)); err != nil {
		t.Fatalf("写 CONNECT 失败: %v", err)
	}
	if rep := wqReadReply(t, c); rep[1] != 0x00 {
		t.Fatalf("CONNECT 应答码 = 0x%02x，want 0x00", rep[1])
	}
	if _, err := c.Write([]byte("ping")); err != nil {
		t.Fatalf("隧道写失败: %v", err)
	}
	got := make([]byte, 4)
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("隧道读失败: %v", err)
	}
	if string(got) != "ping" {
		t.Fatalf("回显 = %q，want \"ping\"", got)
	}
	wqWait(t, func() bool { o, _, _, _ := sink.stats(); return o == 1 }, "OnTunnelOpen")

	// 半关闭上传方向，触发转发收尾路径
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _ = io.Copy(io.Discard, c)

	wqWait(t, func() bool { _, cl, _, _ := sink.stats(); return cl == 1 }, "OnTunnelClose")
	_, _, up, down := sink.stats()
	if up < 4 || down < 4 {
		t.Fatalf("计数异常 up=%d down=%d（期望各 >=4）", up, down)
	}
}

// SOCKS5 域名（ATYP=0x03）CONNECT 成功。
func TestWQ_SOCKS5_DomainConnect(t *testing.T) {
	echo := startEchoServer(t)
	ea := echo.Addr().(*net.TCPAddr)

	s := New("127.0.0.1:0", nil, nil)
	ln := startSOCKS(t, s)

	c := wqDial(t, ln.Addr().String())
	wqGreet(t, c)
	if _, err := c.Write(wqDomainReq(0x01, "127.0.0.1", ea.Port)); err != nil {
		t.Fatalf("写 CONNECT 失败: %v", err)
	}
	if rep := wqReadReply(t, c); rep[1] != 0x00 {
		t.Fatalf("域名 CONNECT 应答码 = 0x%02x，want 0x00", rep[1])
	}
	if _, err := c.Write([]byte("hi")); err != nil {
		t.Fatalf("隧道写失败: %v", err)
	}
	got := make([]byte, 2)
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatalf("隧道读失败: %v", err)
	}
	if string(got) != "hi" {
		t.Fatalf("回显 = %q，want \"hi\"", got)
	}
}

// 各拒绝/失败应答码：非 CONNECT(0x07)、策略拒绝(0x02)、拨号失败(0x05)、IPv6 解析后拨号失败(0x05)。
func TestWQ_SOCKS5_ReplyCodes(t *testing.T) {
	echo := startEchoServer(t)
	ea := echo.Addr().(*net.TCPAddr)
	closedPort := wqPort(t, wqFreeAddr(t))

	s := New("127.0.0.1:0", nil, nil)
	s.SetAccessPolicy(&AccessPolicy{AllowTarget: func(h string) bool { return h != "blocked.example" }})
	ln := startSOCKS(t, s)

	t.Run("不支持的命令", func(t *testing.T) {
		c := wqDial(t, ln.Addr().String())
		wqGreet(t, c)
		if _, err := c.Write(wqIPv4Req(0x09, net.IPv4(127, 0, 0, 1), ea.Port)); err != nil {
			t.Fatalf("写请求失败: %v", err)
		}
		if rep := wqReadReply(t, c); rep[1] != 0x07 {
			t.Fatalf("不支持命令应答码 = 0x%02x，want 0x07", rep[1])
		}
	})

	t.Run("目标被策略拒绝", func(t *testing.T) {
		c := wqDial(t, ln.Addr().String())
		wqGreet(t, c)
		if _, err := c.Write(wqDomainReq(0x01, "blocked.example", ea.Port)); err != nil {
			t.Fatalf("写请求失败: %v", err)
		}
		if rep := wqReadReply(t, c); rep[1] != 0x02 {
			t.Fatalf("被拒目标应答码 = 0x%02x，want 0x02", rep[1])
		}
	})

	t.Run("拨号失败", func(t *testing.T) {
		c := wqDial(t, ln.Addr().String())
		wqGreet(t, c)
		if _, err := c.Write(wqIPv4Req(0x01, net.IPv4(127, 0, 0, 1), closedPort)); err != nil {
			t.Fatalf("写请求失败: %v", err)
		}
		if rep := wqReadReply(t, c); rep[1] != 0x05 {
			t.Fatalf("拨号失败应答码 = 0x%02x，want 0x05", rep[1])
		}
	})

	t.Run("IPv6解析后拨号失败", func(t *testing.T) {
		c := wqDial(t, ln.Addr().String())
		wqGreet(t, c)
		if _, err := c.Write(wqIPv6Req(0x01, net.ParseIP("::1"), closedPort)); err != nil {
			t.Fatalf("写请求失败: %v", err)
		}
		if rep := wqReadReply(t, c); rep[1] != 0x05 {
			t.Fatalf("IPv6 拨号失败应答码 = 0x%02x，want 0x05", rep[1])
		}
	})
}

// 客户端 RST 关闭：隧道须在有限时间内上报关闭（覆盖转发收尾 / 异常关闭路径）。
func TestWQ_SOCKS5_ClientResetClosesTunnel(t *testing.T) {
	echo := startEchoServer(t)
	ea := echo.Addr().(*net.TCPAddr)

	sink := &wqSink{}
	s := New("127.0.0.1:0", nil, sink)
	ln := startSOCKS(t, s)

	c := wqDial(t, ln.Addr().String())
	wqGreet(t, c)
	if _, err := c.Write(wqIPv4Req(0x01, net.IPv4(127, 0, 0, 1), ea.Port)); err != nil {
		t.Fatalf("写 CONNECT 失败: %v", err)
	}
	if rep := wqReadReply(t, c); rep[1] != 0x00 {
		t.Fatalf("CONNECT 应答码 = 0x%02x，want 0x00", rep[1])
	}
	_, _ = c.Write([]byte("abc"))
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetLinger(0) // 触发 RST
	}
	_ = c.Close()
	wqWait(t, func() bool { _, cl, _, _ := sink.stats(); return cl == 1 }, "OnTunnelClose")
}

// ---------- RFC 1929 认证子协商 ----------

// readSOCKS5UserPass 全部错误分支 + 成功/失败应答。
func TestWQ_ReadSOCKS5UserPass_Branches(t *testing.T) {
	cases := []struct {
		name  string
		in    []byte
		want  bool
		reply []byte // nil = 不应有应答
	}{
		{"子协商版本非1", []byte{0x02, 0x01, 'a', 0x01, 'b'}, false, nil},
		{"ULEN读失败", []byte{0x01}, false, nil},
		{"用户名短读", []byte{0x01, 0x05, 'a', 'b'}, false, nil},
		{"PLEN读失败", []byte{0x01, 0x01, 'a'}, false, nil},
		{"口令短读", []byte{0x01, 0x01, 'a', 0x03, 'x'}, false, nil},
		{"凭据正确", []byte{0x01, 0x01, 'a', 0x01, 'b'}, true, []byte{0x01, 0x00}},
		{"口令错误", []byte{0x01, 0x01, 'a', 0x01, 'z'}, false, []byte{0x01, 0x01}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// net.Pipe：写入 pr 的数据要从 pw 读出（对端）。
			pr, pw := net.Pipe()
			defer pr.Close()
			defer pw.Close()
			br := bufio.NewReader(bytes.NewReader(c.in))
			var replyCh chan []byte
			if c.reply != nil {
				replyCh = make(chan []byte, 1)
				go func() {
					buf := make([]byte, 4)
					_ = pw.SetReadDeadline(time.Now().Add(time.Second))
					n, _ := pw.Read(buf)
					replyCh <- buf[:n]
				}()
			}
			got := readSOCKS5UserPass(br, pr, "a", "b")
			if got != c.want {
				t.Fatalf("返回 = %v，want %v", got, c.want)
			}
			if c.reply != nil {
				select {
				case r := <-replyCh:
					if !bytes.Equal(r, c.reply) {
						t.Fatalf("应答 = %x，want %x", r, c.reply)
					}
				case <-time.After(time.Second):
					t.Fatal("未收到认证应答")
				}
			}
		})
	}
}

// ---------- 服务器生命周期 ----------

func TestWQ_StartAt_ListenError(t *testing.T) {
	s := New("127.0.0.1:0", nil, nil)
	if err := s.StartAt("127.0.0.1:99999"); err == nil {
		t.Fatal("非法端口应返回监听错误")
	}
}

func TestWQ_Start_ListenErrorAndSuccess(t *testing.T) {
	if err := New("127.0.0.1:99999", nil, nil).Start(); err == nil {
		t.Fatal("非法地址 Start 应返回错误")
	}

	addr := wqFreeAddr(t)
	s := New(addr, nil, nil)
	errc := make(chan error, 1)
	go func() { errc <- s.Start() }()
	wqHandshakeAt(t, addr)
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	select {
	case <-errc:
	case <-time.After(2 * time.Second):
		t.Fatal("Close 后 Start 未返回")
	}
}

func TestWQ_StartBackground_SuccessAndClose(t *testing.T) {
	addr := wqFreeAddr(t)
	s := New("127.0.0.1:0", nil, nil)
	if err := s.StartBackground(addr); err != nil {
		t.Fatalf("StartBackground: %v", err)
	}
	wqHandshakeAt(t, addr)
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

// StartBackground 绑定失败要重试整个窗口后错误上抛（不得静默吞掉）。
func TestWQ_StartBackground_RetriesThenFails(t *testing.T) {
	s := New("x", nil, nil)
	start := time.Now()
	err := s.StartBackground("127.0.0.1:99999")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("非法地址应最终返回错误")
	}
	if elapsed < 2*time.Second {
		t.Fatalf("返回太快（%v），未走重试窗口（期望约 3s）", elapsed)
	}
}

func TestWQ_Restart_SwitchesListener(t *testing.T) {
	addr := wqFreeAddr(t)
	s := New("127.0.0.1:0", nil, nil)
	s.Restart(addr)
	wqHandshakeAt(t, addr)
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestWQ_Close_WithoutStart(t *testing.T) {
	s := New("x", nil, nil)
	if err := s.Close(); err != nil {
		t.Fatalf("未启动时 Close 应为 nil，得 %v", err)
	}
}

// ---------- 转发收尾：客户端连接不支持半关闭 ----------

// wqNoHalfClose 只暴露 net.Conn 的方法集（不含 CloseWrite），
// 用于命中 handle 下行 goroutine 的「!halfCloseWrite(conn) → closeBoth」分支。
// 生产路径下 conn 恒为 versionConn（透传 TCP 的 CloseWrite），该分支属防御性兜底。
type wqNoHalfClose struct{ net.Conn }

func TestWQ_SOCKS5_DownstreamWithoutHalfClose(t *testing.T) {
	echo := startEchoServer(t)
	ea := echo.Addr().(*net.TCPAddr)
	s := New("127.0.0.1:0", nil, nil)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		cc, aerr := ln.Accept()
		if aerr != nil {
			return
		}
		s.handle(&wqNoHalfClose{cc}) // 客户端连接无法半关闭
	}()

	c := wqDial(t, ln.Addr().String())
	wqGreet(t, c)
	if _, err := c.Write(wqIPv4Req(0x01, net.IPv4(127, 0, 0, 1), ea.Port)); err != nil {
		t.Fatalf("写 CONNECT 失败: %v", err)
	}
	if rep := wqReadReply(t, c); rep[1] != 0x00 {
		t.Fatalf("CONNECT 应答码 = 0x%02x，want 0x00", rep[1])
	}
	// 结束上传方向 → 触发下行收尾；conn 不支持半关闭时应整体关闭。
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	rest, _ := io.ReadAll(c)
	if len(rest) != 0 {
		t.Fatalf("收尾阶段不应再有数据，得 %x", rest)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handle 未在 2s 内返回（收尾分支可能未闭合连接）")
	}
}
