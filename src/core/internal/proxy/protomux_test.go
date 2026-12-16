package proxy

// 单端口分流的纯单元测试。
// 不依赖物理网卡 / isLocalHost：直接验证 0x05 走 SOCKS、其它首字节走 HTTP，
// 且首字节被原样回放。

import (
	"io"
	"net"
	"testing"
	"time"
)

func TestProtoMux_RoutesByFirstByte(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	socksCh := make(chan net.Conn, 1)
	mux := newProtoMuxListener(ln, func(c net.Conn) { socksCh <- c })
	defer mux.Close()

	// SOCKS：首字节 0x05
	sc, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer sc.Close()
	if _, err := sc.Write([]byte{0x05}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-socksCh:
		defer got.Close()
		buf := make([]byte, 1)
		_ = got.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := got.Read(buf); err != nil || buf[0] != 0x05 {
			t.Fatalf("SOCKS 首字节=%v err=%v", buf, err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("0x05 没有被分到 SOCKS")
	}

	// HTTP：首字节 'G'
	hc, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer hc.Close()
	if _, err := hc.Write([]byte("GET ")); err != nil {
		t.Fatal(err)
	}
	httpConn, err := mux.Accept()
	if err != nil {
		t.Fatalf("Accept: %v", err)
	}
	defer httpConn.Close()
	buf := make([]byte, 4)
	_ = httpConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadFull(httpConn, buf); err != nil || string(buf) != "GET " {
		t.Fatalf("HTTP 首包=%q err=%v", buf, err)
	}
}
