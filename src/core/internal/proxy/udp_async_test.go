package proxy

import (
	"context"
	"fmt"
	"net"
	"testing"
	"time"
)

// socks5h 与 socks5 的差别：谁来解析域名。
// 断言直接用 openUpstreamUDP 的 host 字段：socks5h 保留域名，socks5 先本地解析成 IP。
func TestOpenUpstreamUDP_RemoteDNS(t *testing.T) {
	ctrlLn, relay := fakeSOCKS5Upstream(t)
	_ = relay
	url := "socks5h://" + ctrlLn.Addr().String()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	u, err := openUpstreamUDP(ctx, url, "localhost", 53)
	if err != nil {
		t.Fatalf("socks5h: %v", err)
	}
	if u.host != "localhost" {
		t.Fatalf("socks5h 应把域名交给上游（host=%q），实际被本地解析成 %q", "localhost", u.host)
	}
	u.Close()

	url = "socks5://" + ctrlLn.Addr().String()
	u2, err := openUpstreamUDP(ctx, url, "localhost", 53)
	if err != nil {
		t.Fatalf("socks5: %v", err)
	}
	defer u2.Close()
	if net.ParseIP(u2.host) == nil {
		t.Fatalf("socks5 应本地解析成 IP，实际 host=%q", u2.host)
	}
}

// 建连期间的报文必须缓存、连上后按序补发。
// 这里刻意让上游 SOCKS5 的 UDP ASSOCIATE 应答延迟 300ms，确保缓存分支真的被走到
// （直连 UDP 是微秒级返回，原来的写法根本进不了 pending 分支）。
func TestSOCKS5_UDP_BurstBeforeConnect(t *testing.T) {
	s, proxyAddr := newSOCKSTestProxy(t)
	upLn, _ := fakeSOCKS5UpstreamDelay(t, 300*time.Millisecond)
	if err := s.SetUpstreamProxy("socks5://" + upLn.Addr().String()); err != nil {
		t.Fatal(err)
	}

	ctrl, relayAddr, sock := socks5UDPAssociate(t, proxyAddr)
	defer ctrl.Close()
	defer sock.Close()

	start := time.Now()
	const n = 5
	for i := 0; i < n; i++ {
		pkt := makeSOCKS5UDPDatagram("1.1.1.1", 9999, []byte(fmt.Sprintf("p%d", i)))
		if _, err := sock.WriteToUDP(pkt, relayAddr); err != nil {
			t.Fatal(err)
		}
	}
	got := make(map[string]bool, n)
	_ = sock.SetReadDeadline(time.Now().Add(4 * time.Second))
	for i := 0; i < n; i++ {
		buf := make([]byte, 2048)
		rn, _, err := sock.ReadFromUDP(buf)
		if err != nil {
			t.Fatalf("第 %d 个回包读失败（缓存/补发丢了）: %v", i, err)
		}
		_, _, payload, ok := parseSOCKS5UDPDatagram(buf[:rn])
		if !ok {
			t.Fatalf("回包解析失败")
		}
		got[string(payload)] = true
	}
	if elapsed := time.Since(start); elapsed < 250*time.Millisecond {
		t.Fatalf("耗时 %v < 上游延迟 300ms，说明测试没走到缓存分支", elapsed)
	}
	for i := 0; i < n; i++ {
		if !got[fmt.Sprintf("p%d", i)] {
			t.Fatalf("缺少回包 p%d（%v）", i, got)
		}
	}
}
