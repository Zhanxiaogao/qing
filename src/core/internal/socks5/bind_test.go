package socks5

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestSOCKS5_Bind_BidirectionalRelay(t *testing.T) {
	s := New("127.0.0.1:0", nil, nil)
	s.bindTimeout = 3 * time.Second
	ln := startSOCKS(t, s)

	c := wqDial(t, ln.Addr().String())
	defer c.Close()
	wqGreet(t, c)

	// 发送 BIND 请求（0.0.0.0:0 表示接受任意回连）
	if _, err := c.Write(wqIPv4Req(0x02, net.IPv4zero, 0)); err != nil {
		t.Fatalf("write BIND req: %v", err)
	}
	// 第一次应答：拿到代理监听的 IP:Port
	rep1 := wqReadReply(t, c)
	if rep1[1] != 0x00 || rep1[3] != 0x01 {
		t.Fatalf("first BIND reply failed: %x", rep1)
	}
	bindIP := net.IP(rep1[4:8]).String()
	bindPort := int(binary.BigEndian.Uint16(rep1[8:10]))
	if bindPort == 0 {
		t.Fatalf("expected non-zero bind port")
	}

	// 模拟远端主动回连代理绑定端口
	peer, err := net.DialTimeout("tcp", fmt.Sprintf("%s:%d", bindIP, bindPort), 2*time.Second)
	if err != nil {
		t.Fatalf("peer dial bind addr %s:%d failed: %v", bindIP, bindPort, err)
	}
	defer peer.Close()

	// 第二次应答：对端地址
	rep2 := wqReadReply(t, c)
	if rep2[1] != 0x00 {
		t.Fatalf("second BIND reply failed: %x", rep2)
	}

	// 双向数据传输
	if _, err := peer.Write([]byte("FTP-DATA-FROM-PEER")); err != nil {
		t.Fatalf("peer write: %v", err)
	}
	buf := make([]byte, 18)
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("client read from peer: %v", err)
	}
	if string(buf) != "FTP-DATA-FROM-PEER" {
		t.Fatalf("got %q, want FTP-DATA-FROM-PEER", string(buf))
	}

	if _, err := c.Write([]byte("ACK-CLIENT")); err != nil {
		t.Fatalf("client write: %v", err)
	}
	ack := make([]byte, 10)
	if _, err := io.ReadFull(peer, ack); err != nil {
		t.Fatalf("peer read from client: %v", err)
	}
	if string(ack) != "ACK-CLIENT" {
		t.Fatalf("got %q, want ACK-CLIENT", string(ack))
	}
}

func TestSOCKS5_Bind_TimeoutAndPolicyBlock(t *testing.T) {
	s := New("127.0.0.1:0", nil, nil)
	s.bindTimeout = 150 * time.Millisecond
	s.SetAccessPolicy(&AccessPolicy{AllowTarget: func(h string) bool { return h != "deny.bind.test" }})
	ln := startSOCKS(t, s)

	t.Run("policy_block", func(t *testing.T) {
		c := wqDial(t, ln.Addr().String())
		defer c.Close()
		wqGreet(t, c)
		if _, err := c.Write(wqDomainReq(0x02, "deny.bind.test", 21)); err != nil {
			t.Fatal(err)
		}
		if rep := wqReadReply(t, c); rep[1] != 0x02 {
			t.Fatalf("blocked BIND reply = 0x%02x, want 0x02", rep[1])
		}
	})

	t.Run("accept_timeout", func(t *testing.T) {
		c := wqDial(t, ln.Addr().String())
		defer c.Close()
		wqGreet(t, c)
		if _, err := c.Write(wqIPv4Req(0x02, net.IPv4zero, 0)); err != nil {
			t.Fatal(err)
		}
		rep1 := wqReadReply(t, c)
		if rep1[1] != 0x00 {
			t.Fatalf("first reply = 0x%02x, want 0x00", rep1[1])
		}
		rep2 := wqReadReply(t, c)
		if rep2[1] != 0x06 {
			t.Fatalf("timeout second reply = 0x%02x, want 0x06", rep2[1])
		}
	})
}
