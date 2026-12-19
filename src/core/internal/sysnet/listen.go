package sysnet

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ListenTCP 以防双栈分裂的策略监听 TCP 地址：
//   - 通配地址（":port" / "*:port"）：强制先绑 tcp4 0.0.0.0:port（Windows 开启 SO_EXCLUSIVEADDRUSE），
//     绑定失败直接返回错误，绝不静默滑落到仅 IPv6 的 [::]:port 造成与占位进程双栈分裂；
//     IPv4 成功后，再以 IPV6_V6ONLY=1 尽力补绑 tcp6 [::]:<actualPort>（失败静默降级为纯 IPv4）。
//   - 显式 IPv4 地址（如 "127.0.0.1:9001" / "0.0.0.0:9000" / "192.168.1.5:9000"）：绑 tcp4（Windows 开独占）。
//   - 显式 IPv6 地址（如 "[::]:9000" / "[::1]:9001"）：绑 tcp6（通配 "::" 开启 IPV6_V6ONLY=1）。
func ListenTCP(addr string) (net.Listener, error) {
	return ListenTCPContext(context.Background(), addr)
}

// ListenTCPContext 是带 context 的 ListenTCP。
func ListenTCPContext(ctx context.Context, addr string) (net.Listener, error) {
	host, portStr, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return nil, err
	}
	cleanHost := strings.Trim(strings.TrimSpace(host), "[]")
	switch cleanHost {
	case "", "*":
		return listenWildcardDualStack(ctx, portStr)
	case "::", "::0":
		lc := exclusiveListenConfig(true)
		return lc.Listen(ctx, "tcp6", net.JoinHostPort("::", portStr))
	}
	if ip := net.ParseIP(cleanHost); ip != nil {
		if ip.To4() != nil {
			lc := exclusiveListenConfig(false)
			return lc.Listen(ctx, "tcp4", net.JoinHostPort(ip.To4().String(), portStr))
		}
		lc := exclusiveListenConfig(false)
		return lc.Listen(ctx, "tcp6", net.JoinHostPort(ip.String(), portStr))
	}
	lc := exclusiveListenConfig(false)
	return lc.Listen(ctx, "tcp", net.JoinHostPort(cleanHost, portStr))
}

// ListenWildcardDualStack 显式以 tcp4 0.0.0.0:<port>（必选）+ tcp6 [::]:<port>（IPV6_V6ONLY=1，尽力）监听。
func ListenWildcardDualStack(port int) (net.Listener, error) {
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("invalid tcp port: %d", port)
	}
	return listenWildcardDualStack(context.Background(), strconv.Itoa(port))
}

func listenWildcardDualStack(ctx context.Context, portStr string) (net.Listener, error) {
	lc4 := exclusiveListenConfig(false)
	ln4, err := lc4.Listen(ctx, "tcp4", net.JoinHostPort("0.0.0.0", portStr))
	if err != nil {
		return nil, err
	}
	actualPort := portStr
	if ta, ok := ln4.Addr().(*net.TCPAddr); ok && ta.Port > 0 {
		actualPort = strconv.Itoa(ta.Port)
	}
	lc6 := exclusiveListenConfig(true)
	ln6, err6 := lc6.Listen(ctx, "tcp6", net.JoinHostPort("::", actualPort))
	if err6 != nil {
		// 本机禁用 IPv6 或仅 IPv6 侧被占时降级为纯 IPv4，保证 IPv4 必达且不拖垮启动。
		return ln4, nil
	}
	return newMultiListener(ln4, ln6), nil
}

// multiListener 将必选主监听（IPv4）与辅助监听（IPv6）合并为单一 net.Listener。
type multiListener struct {
	primary net.Listener
	others  []net.Listener
	connCh  chan net.Conn
	errCh   chan error
	closed  chan struct{}
	once    sync.Once
}

func newMultiListener(primary net.Listener, others ...net.Listener) *multiListener {
	m := &multiListener{
		primary: primary,
		others:  others,
		connCh:  make(chan net.Conn, 128),
		errCh:   make(chan error, 1),
		closed:  make(chan struct{}),
	}
	go m.serveOne(primary, true)
	for _, ln := range others {
		if ln != nil {
			go m.serveOne(ln, false)
		}
	}
	return m
}

func (m *multiListener) serveOne(ln net.Listener, isPrimary bool) {
	for {
		c, err := ln.Accept()
		if err != nil {
			select {
			case <-m.closed:
				return
			default:
			}
			if ne, ok := err.(net.Error); ok && ne.Temporary() {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			if isPrimary {
				select {
				case m.errCh <- err:
				default:
				}
			}
			return
		}
		select {
		case m.connCh <- c:
		case <-m.closed:
			_ = c.Close()
			return
		}
	}
}

func (m *multiListener) Accept() (net.Conn, error) {
	select {
	case c := <-m.connCh:
		return c, nil
	case err := <-m.errCh:
		return nil, err
	case <-m.closed:
		return nil, net.ErrClosed
	}
}

func (m *multiListener) Close() error {
	var firstErr error
	m.once.Do(func() {
		close(m.closed)
		if err := m.primary.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		for _, ln := range m.others {
			if ln != nil {
				if err := ln.Close(); err != nil && firstErr == nil {
					firstErr = err
				}
			}
		}
		for {
			select {
			case c := <-m.connCh:
				_ = c.Close()
			default:
				return
			}
		}
	})
	return firstErr
}

func (m *multiListener) Addr() net.Addr {
	return m.primary.Addr()
}
