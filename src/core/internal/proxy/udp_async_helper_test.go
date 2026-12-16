package proxy

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

// fakeSOCKS5Upstream 起一个只实现「NO AUTH + UDP ASSOCIATE + 原样回显」的假上游。
func fakeSOCKS5Upstream(t *testing.T) (net.Listener, *net.UDPConn) {
	return fakeSOCKS5UpstreamDelay(t, 0)
}

// fakeSOCKS5UpstreamDelay 同上，但把 UDP ASSOCIATE 的应答延迟 d 发出 ——
// 用来确保「建连期间报文缓存」那条分支真的被执行到。
func fakeSOCKS5UpstreamDelay(t *testing.T, d time.Duration) (net.Listener, *net.UDPConn) {
	t.Helper()
	ctrlLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ctrlLn.Close() })
	relay, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = relay.Close() })
	go func() {
		buf := make([]byte, 65535)
		for {
			n, addr, err := relay.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = relay.WriteToUDP(buf[:n], addr)
		}
	}()
	go func() {
		for {
			c, err := ctrlLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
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
				if d > 0 {
					time.Sleep(d)
				}
				skip := 2
				switch req[3] {
				case 0x01:
					skip += 4
				case 0x04:
					skip += 16
				}
				_, _ = io.CopyN(io.Discard, c, int64(skip))
				out := []byte{0x05, 0x00, 0x00, 0x01}
				ip4 := relay.LocalAddr().(*net.UDPAddr).IP.To4()
				out = append(out, ip4...)
				var pb [2]byte
				binary.BigEndian.PutUint16(pb[:], uint16(relay.LocalAddr().(*net.UDPAddr).Port))
				out = append(out, pb[:]...)
				_, _ = c.Write(out)
				_, _ = io.Copy(io.Discard, c)
			}(c)
		}
	}()
	return ctrlLn, relay
}
