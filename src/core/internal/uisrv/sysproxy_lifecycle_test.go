package uisrv

// 系统代理生命周期隐患的回归测试。
//
// 共同前提：这里只测**判定与拒绝路径**，绝不让测试走到"真的写注册表"那一步
// （SetSystemProxyEx / ClearSystemProxy 会改本机 Internet Settings）。
// 所以用例集中在：
// · 纯函数：地址归一化、漂移判定；
// · 拒绝路径：拿不到真实监听时必须 400 且不落地任何代理设置；
// · clearOwnedSystemProxy 的记账行为（fallback 用注入函数，不碰注册表）。

import (
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"qing/core/internal/sysops"
)

// P1-1：绑 0.0.0.0 / 留空 / :: 时，写进系统代理的必须是回环地址。
//
// 原因：系统代理是本机程序用的；把 0.0.0.0 原样写进 Internet Settings 之后，
// 各程序会去连 "0.0.0.0" 这个未定义目标，表现为「一开系统代理就断网」，
// 而检查注册表又"看起来很正常"。
func TestSystemProxyAddr_NormalizesWildcardListen(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"全网卡IPv4", "0.0.0.0:9000", "127.0.0.1:9000"},
		{"全网卡IPv6", "[::]:9000", "127.0.0.1:9000"},
		{"IPv6零地址", "[::0]:9000", "127.0.0.1:9000"},
		{"裸端口写法", ":9000", "127.0.0.1:9000"},
		{"星号", "*:9000", "127.0.0.1:9000"},

		// 绑了具体网卡 IP 时**原样保留**：那种配置下用户往往还要拿同一个值去配别的机器
		{"局域网IP保留", "192.168.1.100:9000", "192.168.1.100:9000"},
		{"回环原样", "127.0.0.1:9000", "127.0.0.1:9000"},

		// 解析不出来 → 原样返回（宁可退回旧行为，也不在这里编造地址）
		{"无端口原样", "127.0.0.1", "127.0.0.1"},
		{"空串原样", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := systemProxyAddr(c.in); got != c.want {
				t.Errorf("systemProxyAddr(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// P1-1 的另一半：归一化必须**贯穿到真正写出去的那一串**。
// 只改 systemProxyAddr 而 proxyOptions 没用它，等于没改 —— 这条把两者钉在一起。
func TestProxyOptions_WildcardListenWritesLoopback(t *testing.T) {
	cfg := Config{ListenIP: "0.0.0.0", Port: 9000, SysProxyRule: 2}
	opts := proxyOptions(systemProxyAddr("0.0.0.0:9000"), cfg)
	if opts.Server != "127.0.0.1:9000" {
		t.Fatalf("全网卡监听归一化后 Server 应为 127.0.0.1:9000，实得 %q", opts.Server)
	}
	if runtime.GOOS == "linux" {
		// Linux 的 sysops 是桩实现：ProxyServerValue 原样返回已归一化的 Server，同时 Socks/Rule 字段须准确传递。
		if val := opts.ProxyServerValue(); val != "127.0.0.1:9000" {
			t.Fatalf("linux 桩 ProxyServerValue 应为归一化回环地址，实得 %q", val)
		}
		cfg.ProxyType = "socks5"
		optsSocks := proxyOptions(systemProxyAddr(":9000"), cfg)
		if !optsSocks.Socks || optsSocks.Server != "127.0.0.1:9000" || optsSocks.ProxyServerValue() != "127.0.0.1:9000" {
			t.Fatalf("linux 桩 socks 选项异常: %+v", optsSocks)
		}
		return
	}
	val := opts.ProxyServerValue()
	if val != "http=http://127.0.0.1:9000;https=http://127.0.0.1:9000" {
		t.Fatalf("全网卡监听写出的系统代理值 = %q，期望回环写法", val)
	}
	if cfg.SysProxyRule = 1; proxyOptions(systemProxyAddr(":9000"), cfg).ProxyServerValue() != "127.0.0.1:9000" {
		t.Fatal("规则 1 下也应把 0.0.0.0 归一化成 127.0.0.1")
	}
	if cfg.ProxyType = "socks5"; proxyOptions(systemProxyAddr("0.0.0.0:9000"), cfg).ProxyServerValue() != "socks=127.0.0.1:9000" {
		t.Fatal("socks 写法下也应归一化")
	}
}

// P2-1：漂移判定的纯逻辑。
func TestSysProxyDrift(t *testing.T) {
	base := Config{SystemProxy: true, SysProxyWritten: "127.0.0.1:9000"}
	cases := []struct {
		name string
		cur  string
		cfg  Config
		want bool
	}{
		{"值一致不算漂移", "127.0.0.1:9000", base, false},
		{"空白与大小写不影响", "  127.0.0.1:9000 ", base, false},

		{"被改写：不同端口", "127.0.0.1:7890", base, true},
		{"被改写：同端口不同主机", "10.0.0.5:9000", base, true},
		{"被改写：socks前缀没了", "127.0.0.1:9000", Config{SystemProxy: true, SysProxyWritten: "socks=127.0.0.1:9000"}, true},

		{"未持有不报漂移", "127.0.0.1:7890", Config{SystemProxy: false, SysProxyWritten: "127.0.0.1:9000"}, false},
		{"无记录值不报漂移（老配置）", "127.0.0.1:7890", Config{SystemProxy: true}, false},
		{"注册表读不到不算改写（是被关掉）", "", base, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := sysProxyDrift(c.cur, c.cfg); got != c.want {
				t.Errorf("sysProxyDrift(%q, %+v) = %v, want %v", c.cur, c.cfg, got, c.want)
			}
		})
	}
	// macOS 下 Rule 2/3 读回为 host:port，不应误报为被改写
	macCfg := Config{SystemProxy: true, SysProxyWritten: "http=http://127.0.0.1:9000;https=http://127.0.0.1:9000"}
	if sysProxyDriftForOS("127.0.0.1:9000", macCfg, "darwin") {
		t.Error("macOS 下 Rule 2 读回 127.0.0.1:9000 不应误报漂移")
	}
	if !sysProxyDriftForOS("127.0.0.1:7890", macCfg, "darwin") {
		t.Error("macOS 下指向不同端口 7890 应报漂移")
	}
}

// sysProxyDriftOf 是薄封装，但必须保证「配置里根本没开系统代理」时不去读注册表也能给 false
// —— 这条顺带证明它不会在只读接口里制造副作用。
func TestSysProxyDriftOf_ShortCircuitsWhenNotHeld(t *testing.T) {
	if sysProxyDriftOf(Config{SystemProxy: false, SysProxyWritten: "127.0.0.1:9000"}) {
		t.Fatal("未持有系统代理时不应报告改写")
	}
	if sysProxyDriftOf(Config{SystemProxy: true}) {
		t.Fatal("没有记录值时不应报告改写（无基准不下结论）")
	}
}

// P2-2 的记账部分：clearOwnedSystemProxy 必须在"确实清理了"之后把
// SystemProxy / SysProxyWritten 双双复位，否则下次启动的残留又没人认领。
//
// 这里通过注入 fallback 控制"是否清理过"，完全不碰注册表；
// 记录值故意设成一个与真实注册表不同的值，这样精确匹配那一支必然不认领、
// 直接落到我们注入的 fallback 上（ClearOwnedSystemProxyExact 的不同值分支是无副作用的）。
func TestClearOwnedSystemProxy_Bookkeeping(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	srv.cfgMu.Lock()
	srv.cfg.SystemProxy = true
	srv.cfg.SysProxyWritten = "qing-selftest-not-a-real-proxy:1"
	srv.cfgMu.Unlock()

	// ① fallback 说"没清到" → 记账必须原样保留
	if srv.clearOwnedSystemProxy(func() bool { return false }) {
		t.Fatal("fallback 返回 false 时不应报告已清理")
	}
	srv.cfgMu.Lock()
	held, rec := srv.cfg.SystemProxy, srv.cfg.SysProxyWritten
	srv.cfgMu.Unlock()
	if !held || rec == "" {
		t.Fatalf("未清理时不该动记账，实际 SystemProxy=%v SysProxyWritten=%q", held, rec)
	}

	// ② fallback 说"清到了" → 两个字段都要复位
	if !srv.clearOwnedSystemProxy(func() bool { return true }) {
		t.Fatal("fallback 返回 true 时应报告已清理")
	}
	srv.cfgMu.Lock()
	held, rec = srv.cfg.SystemProxy, srv.cfg.SysProxyWritten
	srv.cfgMu.Unlock()
	if held || rec != "" {
		t.Fatalf("清理后应复位记账，实际 SystemProxy=%v SysProxyWritten=%q", held, rec)
	}
}

// 记账值为空时（老配置）不应调用精确匹配，直接走 fallback —— 行为与之前一致。
func TestClearOwnedSystemProxy_NoRecordFallsBackToHeuristic(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	called := false
	if !srv.clearOwnedSystemProxy(func() bool { called = true; return true }) {
		t.Fatal("无记录值时应由 fallback 决定结果")
	}
	if !called {
		t.Fatal("无记录值时必须走 fallback（老判据），否则老配置的残留再也清不掉")
	}
}

// P2-3 的判据本体：只看真实运行状态，且监听地址必须与配置一致。
//
// 为什么地址也要比：applyListen 是「先停旧监听 → 再绑新地址」，改端口/网卡时存在
// "监听还在旧地址、配置已是新地址"的过渡态，此时写系统代理会指向错误端口。
func TestSystemProxyReadyForEnable(t *testing.T) {
	cases := []struct {
		name    string
		running bool
		live    string
		want    string
		ok      bool
	}{
		{"运行中且地址一致", true, "127.0.0.1:9000", "127.0.0.1:9000", true},
		{"未运行", false, "", "127.0.0.1:9000", false},
		{"运行在旧地址（改端口的过渡态）", true, "127.0.0.1:8888", "127.0.0.1:9000", false},
		{"运行但地址为空", true, "", "127.0.0.1:9000", false},
		{"运行在别的网卡", true, "192.168.1.100:9000", "127.0.0.1:9000", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := systemProxyReadyForEnable(c.running, c.live, c.want); got != c.ok {
				t.Errorf("systemProxyReadyForEnable(%v, %q, %q) = %v, want %v",
					c.running, c.live, c.want, got, c.ok)
			}
		})
	}
}

// P2-3 的接线验证：配置说"抓包中"，但底层 proxy.Server 从未启动 → 必须 400。
func TestSystemProxy_RejectedWhenListenerNotRunning(t *testing.T) {
	srv := newTestServerWithProxy(t)
	srv.cfgMu.Lock()
	srv.cfg.Capturing = true     // 配置说"抓包中"，但底层 proxy.Server 从未启动
	srv.cfg.SysProxyWritten = "" // 确保走的是存活校验而不是别的分支
	srv.cfgMu.Unlock()

	rec := jsonReq(t, srv, http.MethodPost, "/api/systemproxy", `{"enable":true}`)
	if rec.Code != 400 {
		t.Fatalf("监听未运行时开启系统代理应被拒绝（400），实际 %d：%s", rec.Code, rec.Body.String())
	}
	// 拒绝之后不能留下"以为持有"的痕迹（否则前端会显示成已开启）
	srv.cfgMu.Lock()
	held := srv.cfg.SystemProxy
	srv.cfgMu.Unlock()
	if held {
		t.Fatal("被拒绝的开启操作把配置改成了「已持有系统代理」")
	}
}

// ：Socks 系统代理已支持；开启代理认证时必须自动退回 Web。
func TestEffectiveSystemProxyType(t *testing.T) {
	cases := []struct {
		name   string
		proxy  string
		authOn bool
		want   string
	}{
		{"default", "", false, "http"},
		{"http", "http", true, "http"},
		{"socks-no-auth", "socks5", false, "socks5"},
		{"socks-with-auth", "socks5", true, "http"},
	}
	for _, c := range cases {
		if got := effectiveSystemProxyType(Config{ProxyType: c.proxy}, c.authOn); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

// ：Socks 系统代理不仅 UI 可选，真正写出去的值也必须是 socks=...（Linux 桩保留 Socks 标志与归一化地址）。
func TestSetSysProxyAndRecord_WritesSocks(t *testing.T) {
	srv := newTestServerWithProxy(t)
	srv.cfgMu.Lock()
	srv.cfg.ProxyType = "socks5"
	srv.cfg.ListenIP = "127.0.0.1"
	srv.cfg.Port = 9000
	srv.cfg.SysProxyRule = 1
	srv.cfg.SysProxyLoopback = true
	cfg := srv.cfg
	srv.cfgMu.Unlock()

	old := setSystemProxyEx
	defer func() { setSystemProxyEx = old }()
	var got sysops.ProxyOptions
	setSystemProxyEx = func(o sysops.ProxyOptions) error {
		got = o
		return nil
	}
	if err := srv.setSysProxyAndRecord(cfg, "127.0.0.1:9000"); err != nil {
		t.Fatalf("setSysProxyAndRecord: %v", err)
	}
	if !got.Socks {
		t.Fatal("写系统代理时没有带 Socks 标志")
	}
	wantVal := "socks=127.0.0.1:9000"
	if runtime.GOOS == "linux" {
		wantVal = "127.0.0.1:9000"
	}
	if val := got.ProxyServerValue(); val != wantVal {
		t.Fatalf("ProxyServerValue=%q, want %q", val, wantVal)
	}
	srv.cfgMu.Lock()
	written := srv.cfg.SysProxyWritten
	srv.cfgMu.Unlock()
	if written != wantVal {
		t.Fatalf("SysProxyWritten=%q, want %q", written, wantVal)
	}
}

// ：SOCKS5 系统代理已放开（Windows 上实际为 SOCKS4）。
// 本用例守「旧文案不再出现 + 仍受存活校验保护」：
// 监听没起来时必须是 400（而不是去写一个死端口），且错误原因不再是「功能开发中」。
func TestSystemProxy_SocksNoLongerRejectedAsUnsupported(t *testing.T) {
	srv := newTestServerWithProxy(t)
	srv.cfgMu.Lock()
	srv.cfg.Capturing = true
	srv.cfg.ProxyType = "socks5"
	srv.cfgMu.Unlock()

	rec := jsonReq(t, srv, http.MethodPost, "/api/systemproxy", `{"enable":true}`)
	if rec.Code != 400 {
		t.Fatalf("监听未运行时仍应拒绝，实际 %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "功能开发中") {
		t.Fatalf("SOCKS5 仍被当成未支持功能：%s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "监听未在运行") {
		t.Fatalf("应因监听未运行而拒绝，实际：%s", rec.Body.String())
	}
}

// 确认只读接口把漂移字段一起吐出来（前端据此画提示）。
// 「记账值不被配置写入冲掉」由下面的 TestProxyConfig_WritesDoNotWipeProxyRecord 单独钉。
func TestProxyConfig_ExposesDriftField(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	rec := jsonReq(t, srv, http.MethodGet, "/api/proxy/config", "")
	if rec.Code != 200 {
		t.Fatalf("GET /api/proxy/config 状态码 = %d", rec.Code)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("响应不是 JSON：%v", err)
	}
	for _, k := range []string{"systemProxyActual", "systemProxyDrift"} {
		if _, ok := payload[k]; !ok {
			t.Fatalf("响应缺少字段 %q（前端靠它判断是否提示「系统代理已被改写」）", k)
		}
	}
	// 顺带确认 sysops 的只读接口在本机可用（返回空串也是合法的：从没设过代理）
	_ = sysops.SystemProxyServer()
}

// 记录值必须能穿过一次「不带该字段的」配置写入而不被清空。
func TestProxyConfig_WritesDoNotWipeProxyRecord(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	const marked = "qing-selftest-record:9000"
	srv.cfgMu.Lock()
	srv.cfg.SysProxyWritten = marked
	srv.cfgMu.Unlock()

	// ① 请求体里没有该字段（最常见的情况：前端只发布局/主题）
	if rec := jsonReq(t, srv, http.MethodPost, "/api/proxy/config", `{"theme":"dark"}`); rec.Code != 200 {
		t.Fatalf("配置写入失败：%d %s", rec.Code, rec.Body.String())
	}
	srv.cfgMu.Lock()
	got := srv.cfg.SysProxyWritten
	srv.cfgMu.Unlock()
	if got != marked {
		t.Fatalf("普通配置写入把记账值冲掉了：%q（应为 %q）—— 崩溃残留将无人认领", got, marked)
	}

	// ② 请求体里**显式**塞一个值也不行：它是内部记账，一旦可被外部设定，
	// 就等于把"清掉机器上任意代理（比如用户的 Clash）"的能力交了出去。
	if rec := jsonReq(t, srv, http.MethodPost, "/api/proxy/config",
		`{"sysProxyWritten":"127.0.0.1:7890"}`); rec.Code != 200 {
		t.Fatalf("配置写入失败：%d %s", rec.Code, rec.Body.String())
	}
	srv.cfgMu.Lock()
	got = srv.cfg.SysProxyWritten
	srv.cfgMu.Unlock()
	if got != marked {
		t.Fatalf("记账值被客户端写入了：%q（应为 %q）", got, marked)
	}
}
