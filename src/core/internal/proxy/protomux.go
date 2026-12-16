package proxy

// 单端口协议复用。
//
// 背景：历史上「HTTP 代理」与「SOCKS5 代理」是二选一监听（uisrv 按 proxyType
// 启其中一个）。用户在系统代理里选错协议、或某个客户端只会说 SOCKS、另一个只会说
// HTTP 时，落单的那一类会直接「请求不通」。
//
// 单端口多协议复用：按客户端首字节自动识别协议——
// - 0x04 / 0x05 → SOCKS4 / SOCKS5，交给 socks5.Server.ServeConn
// - 其余（G/P/H/PUT/DEL/OPT/TRAC/PRI…）→ HTTP，交给 net/http
//
// ⚠ Accept 绝不能同步 sniff：一个「连上不发首字节」的连接会把整个 accept 循环
// 卡住（相当于拒绝服务）。这里每条连接独立 goroutine sniff，HTTP 结果经 channel
// 交回 Serve；SOCKS 直接派发。

import (
	"io"
	"net"
	"sync"
	"time"
)

// protoMuxListener 把一条 TCP 监听按首字节分给 HTTP/h2c、HTTPS/H2 代理或 SOCKS。
type protoMuxListener struct {
	net.Listener
	socks     func(net.Conn)
	tlsProxy  func(net.Conn, chan<- net.Conn, <-chan struct{})
	httpCh    chan net.Conn
	errCh     chan error
	closed    chan struct{}
	closeOnce sync.Once
}

func newProtoMuxListener(ln net.Listener, socks func(net.Conn), tlsProxy ...func(net.Conn, chan<- net.Conn, <-chan struct{})) *protoMuxListener {
	var tp func(net.Conn, chan<- net.Conn, <-chan struct{})
	if len(tlsProxy) > 0 {
		tp = tlsProxy[0]
	}
	m := &protoMuxListener{
		Listener: ln,
		socks:    socks,
		tlsProxy: tp,
		httpCh:   make(chan net.Conn, 128),
		errCh:    make(chan error, 1),
		closed:   make(chan struct{}),
	}
	go m.acceptLoop()
	return m
}

func (m *protoMuxListener) acceptLoop() {
	for {
		c, err := m.Listener.Accept()
		if err != nil {
			select {
			case <-m.closed:
				return
			default:
			}
			// 临时错误（EMFILE/ENFILE 等）退避重试；只有不可恢复错误才交给 Serve。
			if ne, ok := err.(net.Error); ok && ne.Temporary() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			select {
			case m.errCh <- err:
			default:
			}
			return
		}
		go m.route(c)
	}
}

func (m *protoMuxListener) route(c net.Conn) {
	b, err := readFirstByte(c)
	if err != nil {
		_ = c.Close()
		return
	}
	pc := &peekedConn{Conn: c, prefix: []byte{b}}
	if b == 0x04 || b == 0x05 {
		if m.socks == nil {
			_ = c.Close()
			return
		}
		m.socks(pc)
		return
	}
	// 首字节 0x16 = TLS ClientHello：HTTPS 正向代理（B3）或 HTTP/2 正向代理（F4）。
	if b == 0x16 && m.tlsProxy != nil {
		m.tlsProxy(pc, m.httpCh, m.closed)
		return
	}
	select {
	case <-m.closed:
		_ = c.Close()
		return
	default:
	}
	select {
	case m.httpCh <- newHTTP1ReqOrderConn(pc):
	case <-m.closed:
		_ = c.Close()
	}
}

func (m *protoMuxListener) Accept() (net.Conn, error) {
	select {
	case c := <-m.httpCh:
		return c, nil
	case err := <-m.errCh:
		return nil, err
	case <-m.closed:
		return nil, net.ErrClosed
	}
}

func (m *protoMuxListener) Close() error {
	m.closeOnce.Do(func() { close(m.closed) })
	err := m.Listener.Close()
	for {
		select {
		case c := <-m.httpCh:
			_ = c.Close()
		default:
			return err
		}
	}
}

// peekedConn 把 peek 出来的首字节拼回读流。
//
// 刻意不复用 prefixConn：那个类型会记录 extras（供 TLS 降级回放），
// 用在整条 HTTP 连接上会无限增长内存。
type peekedConn struct {
	net.Conn
	prefix []byte
}

func (c *peekedConn) Read(p []byte) (int, error) {
	if len(c.prefix) > 0 {
		n := copy(p, c.prefix)
		c.prefix = c.prefix[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

func (c *peekedConn) CloseWrite() error {
	if cw, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return io.ErrClosedPipe
}

// firstByteTimeout 只约束「连上后多久必须发出第一个字节」。
// 每条连接独立 goroutine，静默连接不会阻塞其它客户端。
const firstByteTimeout = 10 * time.Second

func readFirstByte(c net.Conn) (byte, error) {
	_ = c.SetReadDeadline(time.Now().Add(firstByteTimeout))
	var b [1]byte
	_, err := io.ReadFull(c, b[:])
	_ = c.SetReadDeadline(time.Time{})
	if err != nil {
		return 0, err
	}
	return b[0], nil
}

// SetSOCKSAcceptor 注入 SOCKS4/5 连接处理器（通常为 socks5.Server.ServeConn）。
// 未注入时，发往端口的 0x04/0x05 连接会被直接关闭（与旧版「未启动 SOCKS 监听」一致）。
func (s *Server) SetSOCKSAcceptor(fn func(net.Conn)) {
	if fn == nil {
		s.socksAcceptor.Store(func(net.Conn) {})
		return
	}
	s.socksAcceptor.Store(fn)
}

func (s *Server) socksAcceptorFn() func(net.Conn) {
	if v, ok := s.socksAcceptor.Load().(func(net.Conn)); ok && v != nil {
		return v
	}
	return nil
}
