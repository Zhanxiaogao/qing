package proxy

// 上游 SOCKS5 UDP 中继测试。
//
// 用一个最小的假 SOCKS5 上游（只实现 NO AUTH + UDP ASSOCIATE + 原样回显），
// 验证 openUpstreamUDP / send / recv 的握手、封装与解包。

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

func TestOpenUpstreamUDP_Echo(t *testing.T) {
	// 假上游的 TCP 控制监听
	ctrlLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ctrlLn.Close()

	// 假上游的 UDP 中继
	relay, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer relay.Close()
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := relay.ReadFromUDP(buf)
			if err != nil {
				return
			}
			// 原样回显（保留 SOCKS5 UDP 头）
			_, _ = relay.WriteToUDP(buf[:n], addr)
		}
	}()

	go func() {
		c, err := ctrlLn.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		var greet [2]byte
		if _, err := io.ReadFull(c, greet[:]); err != nil {
			return
		}
		methods := make([]byte, int(greet[1]))
		_, _ = io.ReadFull(c, methods)
		_, _ = c.Write([]byte{0x05, 0x00})
		var req [4]byte
		if _, err := io.ReadFull(c, req[:]); err != nil {
			return
		}
		var skip int
		switch req[3] {
		case 0x01:
			skip = 4
		case 0x04:
			skip = 16
		}
		skip += 2
		_, _ = io.CopyN(io.Discard, c, int64(skip))
		// 回 BND.ADDR/PORT = relay 地址
		out := []byte{0x05, 0x00, 0x00, 0x01}
		ip4 := relay.LocalAddr().(*net.UDPAddr).IP.To4()
		out = append(out, ip4...)
		var pb [2]byte
		binary.BigEndian.PutUint16(pb[:], uint16(relay.LocalAddr().(*net.UDPAddr).Port))
		out = append(out, pb[:]...)
		_, _ = c.Write(out)
		// 控制连接保持到测试结束
		_, _ = io.Copy(io.Discard, c)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u, err := openUpstreamUDP(ctx, "socks5://"+ctrlLn.Addr().String(), "127.0.0.1", 9999)
	if err != nil {
		t.Fatalf("openUpstreamUDP: %v", err)
	}
	defer u.Close()
	if u.relay == nil {
		t.Fatal("relay 地址为空")
	}
	if err := u.send([]byte("ping")); err != nil {
		t.Fatalf("send: %v", err)
	}
	buf := make([]byte, 32)
	_ = u.sock.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, err := u.recv(buf)
	if err != nil {
		t.Fatalf("recv: %v", err)
	}
	if string(buf[:n]) != "ping" {
		t.Fatalf("recv=%q", buf[:n])
	}
}
