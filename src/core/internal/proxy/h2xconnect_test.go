package proxy

// RFC 8441 传输层验证。
//
// 背景：Go 1.24+ 默认关闭 SETTINGS_ENABLE_CONNECT_PROTOCOL，只在
// GODEBUG=http2xconnect=1 时打开。本轮改用 golang.org/x/net/http2 并用
// go:linkname 把它的包级开关置 false（见 h2xconnect.go）。
// 这条测试直接读服务端第一个 SETTINGS 帧，断言 0x8=1 —— 没有它，
// 浏览器永远不会发扩展 CONNECT，handler 就是死代码。

import (
	"crypto/tls"
	"testing"
	"time"

	"golang.org/x/net/http2"

	"qing/core/internal/certmgr"
)

func TestH2ServerAdvertisesExtendedConnect(t *testing.T) {
	if !h2LegacyBuild {
		t.Fatalf("构建缺少 -tags http2legacy：x/net v0.62 在 go1.27 下会把 h2 换成 std 的薄壳，" +
			"h2xconnect.go 的 linkname 就写到一个没人读的变量上（RFC 8441 静默降级）。" +
			"请使用 `go test -tags http2legacy` 运行测试。")
	}
	cm, err := certmgr.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := cm.LeafCert("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	srvCfg := &tls.Config{Certificates: []tls.Certificate{*leaf}, NextProtos: []string{"h2"}}
	ln, err := tls.Listen("tcp", "127.0.0.1:0", srvCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	s := newTestServer(512 * 1024)
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		if tc, ok := c.(*tls.Conn); ok {
			if err := tc.Handshake(); err != nil {
				return
			}
		}
		s.serveH2Tunnel(c, "example.com", "")
	}()

	cli, err := tls.Dial("tcp", ln.Addr().String(), &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"h2"}})
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	_ = cli.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := cli.Write([]byte(http2.ClientPreface)); err != nil {
		t.Fatal(err)
	}
	fr := http2.NewFramer(cli, cli)
	if err := fr.WriteSettings(); err != nil {
		t.Fatal(err)
	}
	// 服务端第一个帧应是 SETTINGS。
	for {
		f, err := fr.ReadFrame()
		if err != nil {
			t.Fatalf("读帧失败: %v", err)
		}
		sf, ok := f.(*http2.SettingsFrame)
		if !ok {
			continue
		}
		found := false
		_ = sf.ForeachSetting(func(st http2.Setting) error {
			if st.ID == http2.SettingEnableConnectProtocol && st.Val == 1 {
				found = true
			}
			return nil
		})
		if !found {
			t.Fatalf("服务端 SETTINGS 缺少 0x8=1（RFC 8441 未声明）")
		}
		break
	}
	<-done
}
