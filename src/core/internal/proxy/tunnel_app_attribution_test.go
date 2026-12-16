package proxy

import (
	"net"
	"testing"
)

// TestTunnelFlowsPreserveAppPackage 验证绕行、失败与「未发出 HTTP 请求」（f-989 同款场景）
// 隧道会话必须保留外层 CONNECT 上报的 AppPackage，且不污染 AppName。
func TestTunnelFlowsPreserveAppPackage(t *testing.T) {
	s := New(":0", nil)
	opt := tunnelOpt{proxyProto: "http", pkg: "com.example.demoapp"}

	s.publishNoRequestTunnelOpt("192.0.2.10:35040", "api.example.com:443", "api.example.com",
		"TLS 建连成功，但客户端未发送 HTTP/2 请求（连接已断开，未自动绕行）", opt)
	s.openFailFlowOpt("192.0.2.10:35041", "api.example.com:443", "",
		"上游拨号失败：dial tcp 198.18.0.45:9377: i/o timeout", opt)
	s.openBypassFlowWithStatusOpt("192.0.2.10:35042", "api.example.com:443", "api.example.com",
		"未解密（自动绕行）", opt)

	flows := s.Flows()
	if len(flows) != 3 {
		t.Fatalf("期望 3 条隧道会话，实际 %d", len(flows))
	}
	for i, f := range flows {
		if f.AppPackage != "com.example.demoapp" {
			t.Errorf("flows[%d] (%s) AppPackage = %q，期望 com.example.demoapp", i, f.StatusText, f.AppPackage)
		}
		if f.AppName != "" {
			t.Errorf("flows[%d] (%s) 远端来源不应写 AppName，实际 %q", i, f.StatusText, f.AppName)
		}
	}
}

// TestTunnelFlowsPreservePreResolvedLocalApp 验证本机连接在入口预解析出的进程名，
// 即使后续握手失败/断连时本地端口已不在 TCP 表（用 port=0 模拟）仍能准确保留。
func TestTunnelFlowsPreservePreResolvedLocalApp(t *testing.T) {
	s := New(":0", nil)

	// 本机连接 + 预解析进程名（端口 0 确保不会命中实时 TCP 表）
	localOpt := tunnelOpt{proxyProto: "http", localApp: "msedge.exe"}
	fLocal := s.openFailFlowOpt("127.0.0.1:0", "example.com:443", "example.com", "TLS 握手失败", localOpt)
	if fLocal.AppName != "msedge.exe" || fLocal.AppPackage != "" {
		t.Fatalf("本机预解析进程名未保留：AppName=%q AppPackage=%q", fLocal.AppName, fLocal.AppPackage)
	}

	// 远端 IP 绝不能误用 localApp
	remoteOpt := tunnelOpt{proxyProto: "http", localApp: "msedge.exe"}
	fRemote := s.openFailFlowOpt("192.0.2.9:51080", "example.com:443", "", "TLS 握手失败", remoteOpt)
	if fRemote.AppName != "" {
		t.Fatalf("远端来源不应写入 localApp，实际 AppName=%q", fRemote.AppName)
	}

	// pkg 优先于 localApp（两者最多只有一个有值）
	bothOpt := tunnelOpt{proxyProto: "http", pkg: "com.tencent.mm", localApp: "msedge.exe"}
	fBoth := s.openFailFlowOpt("127.0.0.1:0", "example.com:443", "", "TLS 握手失败", bothOpt)
	if fBoth.AppPackage != "com.tencent.mm" || fBoth.AppName != "" {
		t.Fatalf("pkg 应优先于 localApp：AppPackage=%q AppName=%q", fBoth.AppPackage, fBoth.AppName)
	}
}

// TestServeTunnelBypassDialFailPreservesPackage 端到端验证 ServeTunnel 在关闭自动解密
// 且上游拨号失败时，生成的失败隧道行仍携带外层传入的 AppPackage。
func TestServeTunnelBypassDialFailPreservesPackage(t *testing.T) {
	s := New(":0", nil)
	s.SetAutoDecrypt(false)

	c1, c2 := net.Pipe()
	defer c2.Close()

	// 127.0.0.1:1 必然拨号失败，立即触发 blindTunnelWithPrefix -> openFailFlowOpt
	s.ServeTunnel(c1, "127.0.0.1", 1, "com.example.mobile", "http", false)
	_ = c1.Close()

	flows := s.Flows()
	if len(flows) != 1 {
		t.Fatalf("期望 1 条拨号失败隧道会话，实际 %d", len(flows))
	}
	if flows[0].AppPackage != "com.example.mobile" {
		t.Fatalf("拨号失败隧道丢失 AppPackage：实际 %q，期望 com.example.mobile", flows[0].AppPackage)
	}
	if !flows[0].Tunnel {
		t.Fatalf("期望 Tunnel=true")
	}
}

// TestUDPRelayPreservesLocalApp 验证 SOCKS5 UDP / QUIC 记录在端口为 0 时仍能复用
// StartUDPAssociate 入口从控制连接预解析的本机进程名。
func TestUDPRelayPreservesLocalApp(t *testing.T) {
	s := New(":0", nil)
	r := &udpRelay{
		s:          s,
		clientIP:   net.IPv4(127, 0, 0, 1),
		proxyProto: "socks5",
		localApp:   "chrome.exe",
		sessions:   make(map[string]*udpSession),
		quicSeen:   make(map[string]*udpSession),
		h3Sessions: make(map[string]*h3MITMSession),
	}
	r.recordQUIC("quic.example.com", 443, []byte{0xc0, 0x00, 0x00, 0x00, 0x01})

	flows := s.Flows()
	if len(flows) != 1 {
		t.Fatalf("期望 1 条 QUIC 阻断会话，实际 %d", len(flows))
	}
	if flows[0].AppName != "chrome.exe" {
		t.Fatalf("QUIC 会话未复用预解析本机进程名：实际 %q，期望 chrome.exe", flows[0].AppName)
	}
}
