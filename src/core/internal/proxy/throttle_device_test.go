package proxy

// 网速限制·按设备（全局 + 规则三态）的内核侧测试。
//
// 锁四件事：
// ① 生效范围的解析口径（规则 ""/inherit 跟随全局、all 覆盖、selected 自带白名单）；
// ② 设备过滤与域名匹配取**交集**（任一维度不命中都不限速）；
// ③ 「指定设备」限速的请求绕开共享连接池，设备 A 被限速的连接不会被设备 B 捡走；
// ④ IP→MAC 升级时，限速配置里引用的旧设备 id 一起迁走并去重落盘。

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// 两台测试设备：A 进白名单，B 不进。
const (
	thDevIPa = "10.90.0.11"
	thDevIPb = "10.90.0.12"
	thDevA   = "mac:0a:0a:0a:0a:0a:0a"
	thDevB   = "mac:0b:0b:0b:0b:0b:0b"
)

// newDeviceThrottleServer 构造一个把限速 / 设备 / AI 配置都钉到临时目录的实例。
func newDeviceThrottleServer(t *testing.T) *Server {
	t.Helper()
	s := newTestServer(1 << 20)
	dir := t.TempDir()
	s.SetThrottleFilePathForTest(filepath.Join(dir, "throttle.json"))
	s.SetDevicesPathForTest(filepath.Join(dir, "devices.json"))
	s.SetAIPathForTest(filepath.Join(dir, "ai_rules.json"))
	return s
}

// seedDevice 直接写设备注册表：避开 ARP 查询，才能覆盖 mac:<mac> 形态的 id。
func seedDevice(t *testing.T, s *Server, id, ip string) {
	t.Helper()
	s.devMu.Lock()
	s.devs[id] = &Device{ID: id, IP: ip}
	s.devIP[ip] = id
	s.devMu.Unlock()
}

func TestResolveEffectiveDeviceScope(t *testing.T) {
	sel := []string{thDevA}
	cases := []struct {
		name  string
		cfg   *ThrottleConfig
		p     *ThrottleProfile
		scope string
		ids   []string
	}{
		{name: "无配置按全部设备", cfg: nil, p: nil, scope: ThrottleDeviceAll},
		{name: "老配置（空值）按全部设备", cfg: &ThrottleConfig{}, p: &ThrottleProfile{}, scope: ThrottleDeviceAll},
		{name: "规则跟随全局", cfg: &ThrottleConfig{DeviceScope: ThrottleDeviceSelected, DeviceIDs: sel},
			p: &ThrottleProfile{DeviceScope: ThrottleDeviceInherit}, scope: ThrottleDeviceSelected, ids: sel},
		{name: "规则空值等价跟随全局", cfg: &ThrottleConfig{DeviceScope: ThrottleDeviceSelected, DeviceIDs: sel},
			p: &ThrottleProfile{}, scope: ThrottleDeviceSelected, ids: sel},
		{name: "规则覆盖为全部设备", cfg: &ThrottleConfig{DeviceScope: ThrottleDeviceSelected, DeviceIDs: sel},
			p: &ThrottleProfile{DeviceScope: ThrottleDeviceAll}, scope: ThrottleDeviceAll},
		{name: "规则自带白名单", cfg: &ThrottleConfig{DeviceScope: ThrottleDeviceAll},
			p:     &ThrottleProfile{DeviceScope: ThrottleDeviceSelected, DeviceIDs: []string{thDevB}},
			scope: ThrottleDeviceSelected, ids: []string{thDevB}},
		{name: "非法全局值归一为全部设备", cfg: &ThrottleConfig{DeviceScope: "bogus", DeviceIDs: sel},
			p: &ThrottleProfile{}, scope: ThrottleDeviceAll},
		{name: "非法规则值按跟随全局", cfg: &ThrottleConfig{DeviceScope: ThrottleDeviceSelected, DeviceIDs: sel},
			p: &ThrottleProfile{DeviceScope: "bogus"}, scope: ThrottleDeviceSelected, ids: sel},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			scope, ids := resolveEffectiveDeviceScope(c.cfg, c.p)
			if scope != c.scope {
				t.Fatalf("范围应为 %q，实际 %q", c.scope, scope)
			}
			if !slices.Equal(ids, c.ids) {
				t.Fatalf("白名单应为 %v，实际 %v", c.ids, ids)
			}
		})
	}
}

// 设备维度与域名维度是**取交集**：设备命中但域名不命中 → 不限速，反之亦然。
func TestThrottleRuleMatches_DeviceScope(t *testing.T) {
	cases := []struct {
		name      string
		global    string
		globalIDs []string
		ruleScope string
		ruleIDs   []string
		clientIP  string
		host      string
		wantMatch bool
	}{
		{name: "全局全部设备", global: "", clientIP: thDevIPa, host: "api.example.com", wantMatch: true},
		{name: "全局指定且命中", global: ThrottleDeviceSelected, globalIDs: []string{thDevA}, clientIP: thDevIPa, host: "api.example.com", wantMatch: true},
		{name: "全局指定未命中", global: ThrottleDeviceSelected, globalIDs: []string{thDevA}, clientIP: thDevIPb, host: "api.example.com", wantMatch: false},
		{name: "规则跟随全局命中", global: ThrottleDeviceSelected, globalIDs: []string{thDevA}, ruleScope: ThrottleDeviceInherit, clientIP: thDevIPa, host: "api.example.com", wantMatch: true},
		{name: "规则跟随全局未命中", global: ThrottleDeviceSelected, globalIDs: []string{thDevA}, ruleScope: ThrottleDeviceInherit, clientIP: thDevIPb, host: "api.example.com", wantMatch: false},
		{name: "规则覆盖为全部设备", global: ThrottleDeviceSelected, globalIDs: []string{thDevA}, ruleScope: ThrottleDeviceAll, clientIP: thDevIPb, host: "api.example.com", wantMatch: true},
		{name: "规则指定设备未命中", global: ThrottleDeviceSelected, globalIDs: []string{thDevA}, ruleScope: ThrottleDeviceSelected, ruleIDs: []string{thDevB}, clientIP: thDevIPa, host: "api.example.com", wantMatch: false},
		{name: "规则指定设备命中", global: ThrottleDeviceSelected, globalIDs: []string{thDevA}, ruleScope: ThrottleDeviceSelected, ruleIDs: []string{thDevB}, clientIP: thDevIPb, host: "api.example.com", wantMatch: true},
		{name: "设备命中但域名不命中", global: ThrottleDeviceSelected, globalIDs: []string{thDevA}, clientIP: thDevIPa, host: "other.example.com", wantMatch: false},
		{name: "未登记设备也认 ip 兜底", global: ThrottleDeviceSelected, globalIDs: []string{"ip:" + "10.90.0.99"}, clientIP: "10.90.0.99", host: "api.example.com", wantMatch: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newDeviceThrottleServer(t)
			seedDevice(t, s, thDevA, thDevIPa)
			seedDevice(t, s, thDevB, thDevIPb)
			s.SetThrottleConfig(&ThrottleConfig{
				Enabled: true, Index: 0,
				DeviceScope: c.global, DeviceIDs: c.globalIDs,
				Profiles: []ThrottleProfile{{
					ID: "p", Name: "规则", Host: "api.example.com", Mode: Throttle5G,
					DeviceScope: c.ruleScope, DeviceIDs: c.ruleIDs,
				}},
			})
			f := &Flow{ClientIP: c.clientIP}
			p := s.ActiveThrottle()
			if p == nil {
				t.Fatal("规则未生效（ActiveThrottle 返回 nil）")
			}
			if got := s.throttleRuleMatches(p, f, c.host); got != c.wantMatch {
				t.Fatalf("命中结果应为 %v，实际 %v", c.wantMatch, got)
			}
			// 包级函数只看域名维度，不受设备影响（AI 规则与既有测试都靠它）。
			wantHostOnly := hostPatternMatch("api.example.com", c.host)
			if got := throttleRuleMatches(p, f, c.host); got != wantHostOnly {
				t.Fatalf("包级 throttleRuleMatches 只该看域名：期望 %v，实际 %v", wantHostOnly, got)
			}
		})
	}
}

// 连接层设备门：命中「指定设备」的请求才包 throttleConn，其余原样返回。
//
// 结构断言（类型），不靠计时：连接层没包上就说明「按设备限速」在这一层完全没生效。
func TestWrapThrottleForFlow_DeviceGate(t *testing.T) {
	s := newDeviceThrottleServer(t)
	seedDevice(t, s, thDevA, thDevIPa)
	seedDevice(t, s, thDevB, thDevIPb)
	s.SetThrottleConfig(&ThrottleConfig{
		Enabled: true, Index: 0,
		DeviceScope: ThrottleDeviceSelected, DeviceIDs: []string{thDevA},
		Profiles: []ThrottleProfile{{ID: "p", Host: "api.example.com", Mode: Throttle5G}},
	})

	cases := []struct {
		name string
		host string
		f    *Flow
		want bool
	}{
		{name: "白名单设备+域名命中", host: "api.example.com", f: &Flow{ClientIP: thDevIPa}, want: true},
		{name: "非白名单设备", host: "api.example.com", f: &Flow{ClientIP: thDevIPb}, want: false},
		{name: "白名单设备但域名不命中", host: "other.example.com", f: &Flow{ClientIP: thDevIPa}, want: false},
		{name: "无 Flow 不猜设备", host: "api.example.com", f: nil, want: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			got := s.wrapThrottleForFlow(a, c.host, c.f)
			_, wrapped := got.(*throttleConn)
			if wrapped != c.want {
				t.Fatalf("是否包限速应为 %v，实际 %v", c.want, wrapped)
			}
		})
	}
}

// 「指定设备」才需要绕开共享池；全部设备时必须原样返回，不能把所有人的连接复用都关掉。
func TestThrottleTransportFor_IsolationSwitch(t *testing.T) {
	s := newDeviceThrottleServer(t)
	seedDevice(t, s, thDevA, thDevIPa)
	seedDevice(t, s, thDevB, thDevIPb)
	base := s.transport
	fA, fB := &Flow{ClientIP: thDevIPa}, &Flow{ClientIP: thDevIPb}

	// 全局全部设备：谁都不隔离。
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "p", Host: "api.example.com", Mode: Throttle5G,
	}}})
	if got := s.throttleTransportFor(base, fA, "api.example.com"); got != base {
		t.Fatal("全部设备时不该切换 transport")
	}

	// 全局指定 A：A 走专用 transport，B 与别的域名都仍走共享池。
	s.SetThrottleConfig(&ThrottleConfig{
		Enabled: true, Index: 0,
		DeviceScope: ThrottleDeviceSelected, DeviceIDs: []string{thDevA},
		Profiles: []ThrottleProfile{{ID: "p", Host: "api.example.com", Mode: Throttle5G}},
	})
	if got := s.throttleTransportFor(base, fB, "api.example.com"); got != base {
		t.Fatal("未命中白名单的设备不该切换 transport")
	}
	if got := s.throttleTransportFor(base, fA, "other.example.com"); got != base {
		t.Fatal("域名不命中时不该切换 transport")
	}
	iso := s.throttleTransportFor(base, fA, "api.example.com")
	if iso == base || iso == nil {
		t.Fatal("命中「指定设备」时必须换成专用 transport")
	}
	if !iso.DisableKeepAlives || iso.MaxIdleConns != 0 || iso.MaxIdleConnsPerHost != 0 {
		t.Fatalf("专用 transport 必须关掉连接复用，实际 DisableKeepAlives=%v MaxIdleConns=%d MaxIdleConnsPerHost=%d",
			iso.DisableKeepAlives, iso.MaxIdleConns, iso.MaxIdleConnsPerHost)
	}
	// 同方向重复取要拿到同一份（否则每个请求都新建 transport，白耗内存）。
	if again := s.throttleTransportFor(base, fA, "api.example.com"); again != iso {
		t.Fatal("同一方向的专用 transport 必须复用缓存")
	}
	// 限速配置变更后缓存必须失效。
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: 0, Profiles: []ThrottleProfile{{
		ID: "p", Host: "api.example.com", Mode: Throttle5G,
	}}})
	if again := s.throttleTransportFor(base, fA, "api.example.com"); again != base {
		t.Fatal("配置改回全部设备后不该再走旧专用 transport")
	}
}

// 设备 A 限速、设备 B 不限速：两边的连接不得串用。
//
// 判据把**后端看到的客户端端口**当作连接身份（确定性，不靠计时）：
// · B 连续两次必须是同一条连接（共享池对 B 仍然有效）；
// · A 每次都必须换新连接（专用 transport 关了 keep-alive）；
// · A 用过之后 B 仍拿回**自己那条**，A 也不会捡到 B 的连接 —— 说明池没被串用。
func TestThrottleSelectedDevice_PoolIsolation(t *testing.T) {
	s := newDeviceThrottleServer(t)
	seedDevice(t, s, thDevA, thDevIPa)
	seedDevice(t, s, thDevB, thDevIPb)

	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 同一条 TCP 连接上 r.RemoteAddr 不变，用它当连接身份最直接。
		w.Header().Set("X-Conn", r.RemoteAddr)
		w.Header().Set("Content-Length", "2")
		_, _ = w.Write([]byte("ok"))
	}))
	defer up.Close()
	host := strings.TrimPrefix(up.URL, "http://")

	s.SetThrottleConfig(&ThrottleConfig{
		Enabled: true, Index: 0,
		DeviceScope: ThrottleDeviceSelected, DeviceIDs: []string{thDevA},
		Profiles: []ThrottleProfile{{ID: "p", Name: "5G", Host: "127.0.0.1", Mode: Throttle5G}},
	})

	do := func(t *testing.T, f *Flow) (conn string, reused bool) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, up.URL+"/x", nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		ctx := httptrace.WithClientTrace(withDialFlow(req.Context(), f), &httptrace.ClientTrace{
			GotConn: func(info httptrace.GotConnInfo) { reused = info.Reused },
		})
		req = req.WithContext(ctx)
		resp, err := s.throttleTransportFor(s.transport, f, host).RoundTrip(req)
		if err != nil {
			t.Fatalf("round trip: %v", err)
		}
		if _, err := io.Copy(io.Discard, resp.Body); err != nil {
			t.Fatalf("read body: %v", err)
		}
		_ = resp.Body.Close()
		return resp.Header.Get("X-Conn"), reused
	}

	fA, fB := &Flow{ClientIP: thDevIPa}, &Flow{ClientIP: thDevIPb}
	b1, reused := do(t, fB)
	if reused {
		t.Fatal("设备 B 的第一次请求不该复用连接")
	}
	if b2, again := do(t, fB); !again || b2 != b1 {
		t.Fatalf("设备 B 的第二次请求应复用自己那条连接（%s），实际 %s reused=%v", b1, b2, again)
	}
	a1, reusedA1 := do(t, fA)
	if reusedA1 {
		t.Fatalf("设备 A（命中指定设备限速）不能复用共享池连接（拿到 %s）", a1)
	}
	a2, reusedA2 := do(t, fA)
	if reusedA2 || a2 == a1 {
		t.Fatalf("设备 A 的专用 transport 必须每次新建连接，实际 %s → %s", a1, a2)
	}
	if a1 == b1 || a2 == b1 {
		t.Fatalf("设备 A 用了设备 B 的连接：A=%s/%s B=%s", a1, a2, b1)
	}
	if b3, _ := do(t, fB); b3 != b1 {
		t.Fatalf("设备 B 应拿回自己那条连接 %s，实际 %s（池被别的设备污染）", b1, b3)
	}
	a3, _ := do(t, fA)
	if a3 == b1 || a3 == a1 || a3 == a2 {
		t.Fatalf("设备 A 不该捡到共享池 / 旧连接：%s", a3)
	}
}

// IP→MAC 升级：限速配置里引用旧 id 的地方全部迁到新 id，并去重落盘。
func TestMigrateThrottleDeviceID(t *testing.T) {
	s := newDeviceThrottleServer(t)
	s.SetThrottleConfig(&ThrottleConfig{
		Enabled: true, Index: 0,
		DeviceScope: ThrottleDeviceSelected, DeviceIDs: []string{"mac:old", "mac:keep"},
		Profiles: []ThrottleProfile{
			{ID: "p1", Host: "a.example.com", Mode: Throttle5G,
				DeviceScope: ThrottleDeviceSelected, DeviceIDs: []string{"mac:old", "mac:old", "mac:z"}},
			{ID: "p2", Host: "b.example.com", Mode: Throttle5G, DeviceScope: ThrottleDeviceInherit},
		},
	})

	s.migrateThrottleDeviceID("mac:old", "mac:new")

	c := s.ThrottleConfig()
	if want := []string{"mac:new", "mac:keep"}; !slices.Equal(c.DeviceIDs, want) {
		t.Fatalf("全局白名单应为 %v，实际 %v", want, c.DeviceIDs)
	}
	if want := []string{"mac:new", "mac:z"}; !slices.Equal(c.Profiles[0].DeviceIDs, want) {
		t.Fatalf("规则白名单应去重后为 %v，实际 %v", want, c.Profiles[0].DeviceIDs)
	}
	if c.Profiles[1].DeviceIDs != nil {
		t.Fatalf("没引用旧 id 的规则不该被改动，实际 %v", c.Profiles[1].DeviceIDs)
	}

	raw, err := os.ReadFile(s.throttleFilePath())
	if err != nil {
		t.Fatalf("读落盘配置失败: %v", err)
	}
	var onDisk ThrottleConfig
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("落盘配置不是合法 JSON: %v", err)
	}
	if want := []string{"mac:new", "mac:keep"}; !slices.Equal(onDisk.DeviceIDs, want) {
		t.Fatalf("落盘白名单应为 %v，实际 %v", want, onDisk.DeviceIDs)
	}
	if want := []string{"mac:new", "mac:z"}; !slices.Equal(onDisk.Profiles[0].DeviceIDs, want) {
		t.Fatalf("落盘规则白名单应为 %v，实际 %v", want, onDisk.Profiles[0].DeviceIDs)
	}

	// 没有引用旧 id 时不该重写文件（配置没变就没有副作用）。
	before := string(raw)
	s.migrateThrottleDeviceID("mac:none", "mac:other")
	after, err := os.ReadFile(s.throttleFilePath())
	if err != nil {
		t.Fatalf("读落盘配置失败: %v", err)
	}
	if string(after) != before {
		t.Fatal("没有引用旧 id 时不该重写 throttle.json")
	}
}

// AI 独立限速按 AIScoped.DeviceID 绑定特定设备时，必须触发连接池隔离。
func TestAIThrottleDeviceBindingIsolatesPool(t *testing.T) {
	s := newDeviceThrottleServer(t)
	s.SetAIEnabled(true)
	s.SetThrottleConfig(&ThrottleConfig{Enabled: true, Index: -1})
	s.SetAIFeature(AIFeatureThrottle, true)
	dev := s.DeviceIDOfIP("10.0.0.88")
	s.AddAIRule(AIFeatureThrottle, dev, &ThrottleProfile{
		Name:        "AI设备限速",
		Host:        "api.example.com",
		Mode:        Throttle3G,
		DeviceScope: ThrottleDeviceInherit,
	})

	fTarget := &Flow{ClientIP: "10.0.0.88", Origin: AIOriginLocal}
	if !s.throttleNeedsPoolIsolation(fTarget, "api.example.com") {
		t.Fatal("绑定特定 DeviceID 的 AI 独立限速必须触发连接池隔离")
	}
	fOther := &Flow{ClientIP: "10.0.0.99", Origin: AIOriginLocal}
	if s.throttleNeedsPoolIsolation(fOther, "api.example.com") {
		t.Fatal("未命中的其他设备不应触发连接池隔离")
	}
}
