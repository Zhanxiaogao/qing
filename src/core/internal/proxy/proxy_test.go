package proxy

import (
	"net"
	"strings"
	"testing"
)

// 「非本机来源」判定：手机经 Clash/mihomo 转发进来的流量靠这个分支拿设备标签，
// 判反了会把本机流量误标成「手机」，或把手机流量标成本机。
func TestIsRemoteClient(t *testing.T) {
	// 这些都算本机（回环 / 未指定 / 解析不出来 —— 解析不出来时保守当本机）
	for _, ip := range []string{"", "127.0.0.1", "127.0.0.5", "::1", "0.0.0.0", "::", "not-an-ip"} {
		if isRemoteClient(ip) {
			t.Fatalf("isRemoteClient(%q) 期望 false（本机），实际 true", ip)
		}
	}

	// 本机真实网卡地址也必须判成本机
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		checked := 0
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP != nil {
				if isRemoteClient(ipn.IP.String()) {
					t.Fatalf("本机网卡地址 %s 被误判为远程", ipn.IP.String())
				}
				checked++
			}
		}
		t.Logf("核对了 %d 个本机网卡地址", checked)
	}

	// 明显不是本机的地址（TEST-NET-1/2，IANA 保留，不会分配给本机）
	for _, ip := range []string{"192.0.2.123", "203.0.113.9", "198.51.100.7"} {
		if !isRemoteClient(ip) {
			t.Fatalf("isRemoteClient(%q) 期望 true（远程），实际 false", ip)
		}
	}
}

// 设备标签格式：本机 → 「本机 <IP>」，非本机 → 「手机 <IP>」。
// 用户 定板：**本机也必须带 IP**（只写「本机」就把 IP 信息丢了）。
// 工作台「设备」分组按这个字符串筛选，所以格式必须稳定。
func TestDeviceLabelFormat(t *testing.T) {
	cases := []struct{ ip, want string }{
		{"192.168.21.75", "手机 192.168.21.75"},
		{"127.0.0.1", "本机 127.0.0.1"},
		{"", "本机"}, // 拿不到 IP 时只给标签，且不能留尾空格
	}
	for _, c := range cases {
		if got := deviceLabelOf(c.ip); got != c.want {
			t.Errorf("deviceLabelOf(%q) = %q，期望 %q", c.ip, got, c.want)
		}
	}

	// 本机真实网卡地址（如 10.x / 192.168.x）也要走「本机 <IP>」而不是被当成远程设备
	addrs, err := net.InterfaceAddrs()
	if err == nil {
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP != nil && ipn.IP.To4() != nil {
				ip := ipn.IP.String()
				want := localDeviceLabel + " " + ip
				if got := deviceLabelOf(ip); got != want {
					t.Errorf("本机网卡地址 %s 的标签 = %q，期望 %q", ip, got, want)
				}
				break
			}
		}
	}
}

// 核心回归：
// 非本机来源只写 DeviceName，**绝不能**再写进 AppName —— 否则「手机 xxx」会出现在
// 工作台「应用程序」分组里冒充一个应用；它应当落进「未知应用」。
func TestRemoteClientDoesNotPolluteAppName(t *testing.T) {
	remote := &Flow{}
	remote.setClient("192.0.2.9:51080", "") // TEST-NET-1 必判远程；该端口本机 TCP 表里也没有
	if remote.DeviceName != "手机 192.0.2.9" {
		t.Fatalf("远程设备标签不对：%q", remote.DeviceName)
	}
	if remote.AppName != "" {
		t.Fatalf("远程来源不应写入 AppName（会污染「应用程序」分组），实际 %q", remote.AppName)
	}

	local := &Flow{}
	local.setClient("127.0.0.1:51081", "")
	if local.DeviceName != "本机 127.0.0.1" {
		t.Fatalf("本机设备标签应带 IP（「本机 127.0.0.1」），实际 %q", local.DeviceName)
	}
}

// 客户端上报的包名来自**不可信输入**（HTTP 头），必须严格清洗：
// 只允许包名字符集、限长 255 字节，其余一律丢弃为空串（按「未知」处理，不报错）。
func TestSanitizeAppPackage(t *testing.T) {
	valid := map[string]string{
		"com.tencent.mm":        "com.tencent.mm",
		"  com.taobao.taobao  ": "com.taobao.taobao", // 前后空白被裁掉
		"a":                     "a",
		"a_b.c1":                "a_b.c1",
	}
	for in, want := range valid {
		if got := sanitizeAppPackage(in); got != want {
			t.Fatalf("sanitizeAppPackage(%q) = %q，期望 %q", in, got, want)
		}
	}

	invalid := []string{
		"",                        // 空
		"   ",                     // 全空白
		"com/tencent.mm",          // 含路径分隔符（目录穿越的原料）
		"com tencent.mm",          // 空格
		"com.tencent.mm;rm -rf",   // 命令注入原料
		"com.tencent.mm\nX-Evil:", // 头注入原料（换行）
		"包名",                      // 非 ASCII
		strings.Repeat("a", 256),  // 超长（255 上限）
	}
	for _, in := range invalid {
		if got := sanitizeAppPackage(in); got != "" {
			t.Fatalf("sanitizeAppPackage(%q) 期望被丢弃为空串，实际 %q", in, got)
		}
	}
	// 恰好 255 字节应当保留（边界）
	if got := sanitizeAppPackage(strings.Repeat("a", 255)); len(got) != 255 {
		t.Fatalf("255 字节包名应保留，实际长度 %d", len(got))
	}
}

// setClient 的包名优先级：客户端自报的 AppPackage 优先于本机进程反查的 AppName，
// 且**不会**因为上报了包名就把 AppName 也一起写脏（两者最多只有一个有值）。
func TestSetClientPrefersReportedPackage(t *testing.T) {
	f := &Flow{}
	f.setClient("192.0.2.9:51080", "com.tencent.mm")
	if f.AppPackage != "com.tencent.mm" {
		t.Fatalf("AppPackage 未写入，实际 %q", f.AppPackage)
	}
	if f.AppName != "" {
		t.Fatalf("上报了包名时不应再反查 AppName，实际 %q", f.AppName)
	}
	if f.DeviceName != "手机 192.0.2.9" {
		t.Fatalf("设备标签不应受包名影响，实际 %q", f.DeviceName)
	}
	// 不带包名 → 回到老行为（本机反查；远程查不到就是空）
	g := &Flow{}
	g.setClient("192.0.2.9:51080", "")
	if g.AppPackage != "" {
		t.Fatalf("未上报包名时 AppPackage 应为空，实际 %q", g.AppPackage)
	}
}

// Summary 是结构体浅拷贝，新增的 AppPackage 必须自动随列表下发（不需要额外改动）。
func TestSummaryCarriesAppPackage(t *testing.T) {
	f := &Flow{ID: "f-1", AppPackage: "com.tencent.mm", ReqBody: "secret"}
	s := f.Summary()
	if s.AppPackage != "com.tencent.mm" {
		t.Fatalf("Summary 未带 AppPackage，实际 %q", s.AppPackage)
	}
	if s.ReqBody != "" {
		t.Fatalf("Summary 仍应清空 ReqBody")
	}
}
