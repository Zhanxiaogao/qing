package proxy

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 网关（流量控制）单测 。
//
// 这组测试锁住的是**语义**，不是实现细节。两条最容易写错、也最容易被后续改动悄悄破坏的规则：
//
// ① 「仅允许」不是「只抓白名单、其余屏蔽」，而是「其余按**绕行**处理」——
// 官方文档原文：非匹配的流量将执行绕行策略（非屏蔽）。写成屏蔽会直接断掉用户的网。
// ② 优先级 仅允许 > 绕行 > 屏蔽 > 挂起。同一条流量同时命中多条时必须按这个顺序取，
// 而不是「先匹配到的先赢」（那是断点/重写的语义，网关**不是**）。

func gwServer(t *testing.T, cfg *GatewayConfig) *Server {
	t.Helper()
	s := New("127.0.0.1:0", nil)
	s.SetGatewayConfig(cfg)
	return s
}

func gwEntry(name, layer, action, ruleType string, urls ...string) GatewayEntry {
	e := GatewayEntry{ID: name, Name: name, Layer: layer, Action: action, RuleType: ruleType, Enabled: true}
	for _, u := range urls {
		e.Rules = append(e.Rules, GatewayRule{URL: u, Wildcard: true, Enabled: true})
	}
	return e
}

const realCompatGateway = `{"gateways":[{"id":"579b61e4-f2ae-4599-976f-2e53d873049e","name":"绕行部分域名","action":{"type":1,"layer":1,"ruleType":2,"rules":[{"method":"","url":"*gateway.icloud.com*","wildcard":true,"isEnabled":true},{"method":"","url":"*github.com*","wildcard":true,"isEnabled":true},{"method":"","url":"*game.weixin.qq.com*","wildcard":true,"isEnabled":true}]},"isEnabled":true}],"isEnabled":true}`

func TestGateway_ImportRealCompatPayload(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	added, err := s.GatewayImportCompat([]byte(realCompatGateway))
	if err != nil {
		t.Fatalf("导入失败: %v", err)
	}
	if added != 1 {
		t.Fatalf("应导入 1 条，实际 %d", added)
	}
	c := s.GatewayConfig()
	if !c.Enabled {
		t.Fatal("外部工具 导出里 isEnabled=true，导入后总开关必须跟着打开（否则用户点了导入却什么都没生效）")
	}
	e := c.Entries[0]
	if e.Name != "绕行部分域名" {
		t.Fatalf("名称丢失: %q", e.Name)
	}
	// 实测锚点：layer=1 → L7；type=1 → 绕行；ruleType=2 → 域名
	if e.Layer != GWLayerL7 {
		t.Fatalf("layer=1 应译为 L7，实际 %q", e.Layer)
	}
	if e.Action != GWBypass {
		t.Fatalf("type=1 应译为绕行(bypass)，实际 %q", e.Action)
	}
	if e.RuleType != GWRuleDomain {
		t.Fatalf("ruleType=2 应译为域名，实际 %q", e.RuleType)
	}
	if len(e.Rules) != 3 {
		t.Fatalf("匹配项应 3 条，实际 %d", len(e.Rules))
	}
	if e.Rules[1].URL != "*github.com*" {
		t.Fatalf("匹配串丢失: %q", e.Rules[1].URL)
	}
}

func TestGateway_ExportRoundTripKeepsEnums(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("绕行部分域名", GWLayerL7, GWBypass, GWRuleDomain, "*github.com*"),
			gwEntry("只允许内网", GWLayerL4, GWAllow, GWRuleIP, "10.0.0.0/8"),
		},
	})
	data, err := s.GatewayExportCompat()
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	var doc struct {
		Gateways []struct {
			Action struct {
				Type     int `json:"type"`
				Layer    int `json:"layer"`
				RuleType int `json:"ruleType"`
			} `json:"action"`
			Enabled bool `json:"isEnabled"`
		} `json:"gateways"`
		Enabled bool `json:"isEnabled"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("导出的 JSON 结构不对: %v\n%s", err, data)
	}
	if len(doc.Gateways) != 2 {
		t.Fatalf("应导出 2 条，实际 %d", len(doc.Gateways))
	}
	if doc.Gateways[0].Action.Type != 1 || doc.Gateways[0].Action.Layer != 1 || doc.Gateways[0].Action.RuleType != 2 {
		t.Fatalf("绕行/域名 的整数枚举应为 1/1/2，实际 %d/%d/%d",
			doc.Gateways[0].Action.Type, doc.Gateways[0].Action.Layer, doc.Gateways[0].Action.RuleType)
	}
	if doc.Gateways[1].Action.Type != 0 || doc.Gateways[1].Action.Layer != 0 || doc.Gateways[1].Action.RuleType != 1 {
		t.Fatalf("仅允许(IP) 的整数枚举应为 0/0/1，实际 %d/%d/%d",
			doc.Gateways[1].Action.Type, doc.Gateways[1].Action.Layer, doc.Gateways[1].Action.RuleType)
	}
	// 再导回来，语义必须完全一致（否则「导出给同事、他导回去」就跑偏了）
	s2 := New("127.0.0.1:0", nil)
	if _, err := s2.GatewayImportCompat(data); err != nil {
		t.Fatalf("回导失败: %v", err)
	}
	c2 := s2.GatewayConfig()
	if len(c2.Entries) != 2 {
		t.Fatalf("回导后应 2 条，实际 %d", len(c2.Entries))
	}
	if c2.Entries[0].Action != GWBypass || c2.Entries[0].Layer != GWLayerL7 || c2.Entries[0].RuleType != GWRuleDomain {
		t.Fatalf("回导后第 1 条语义变了: %+v", c2.Entries[0])
	}
	if c2.Entries[1].Action != GWAllow || c2.Entries[1].Layer != GWLayerL4 || c2.Entries[1].RuleType != GWRuleIP {
		t.Fatalf("回导后第 2 条语义变了: %+v", c2.Entries[1])
	}
}

func TestGateway_L4BypassAndBlock(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("绕行github", GWLayerL4, GWBypass, GWRuleDomain, "*github.com*"),
			gwEntry("屏蔽广告", GWLayerL4, GWBlock, GWRuleDomain, "*ads.example.com*"),
		},
	})
	if d := s.GatewayL4Decision("api.github.com:443"); !d.Bypass {
		t.Fatalf("命中绕行条目应 Bypass，实际 %+v", d)
	}
	if d := s.GatewayL4Decision("ads.example.com:443"); !d.Block {
		t.Fatalf("命中屏蔽条目应 Block，实际 %+v", d)
	}
	// 未命中任何条目 → 不干预（正常抓包）
	if d := s.GatewayL4Decision("normal.example.com:443"); d.Hit {
		t.Fatalf("未命中任何网关条目时不该干预，实际 %+v", d)
	}
}

// 「仅允许」的未命中必须折算成**绕行**，不是屏蔽 —— 写成屏蔽会让用户直接断网。
func TestGateway_AllowOnlyFallsBackToBypassNotBlock(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("只抓内网", GWLayerL4, GWAllow, GWRuleDomain, "*internal.example.com*"),
		},
	})
	hit := s.GatewayL4Decision("api.internal.example.com:443")
	if hit.Bypass || hit.Block {
		t.Fatalf("命中「仅允许」的流量必须放行（既不绕行也不屏蔽），实际 %+v", hit)
	}
	other := s.GatewayL4Decision("www.google.com:443")
	if !other.Bypass {
		t.Fatalf("「仅允许」未命中必须走绕行（不是屏蔽），实际 %+v", other)
	}
	if other.Block {
		t.Fatal("「仅允许」未命中绝不能是屏蔽 —— 官方文档：非匹配的流量将执行绕行策略（非屏蔽）")
	}
}

// 优先级 仅允许 > 绕行 > 屏蔽 > 挂起：无论条目在列表里的先后，结果都必须一致。
func TestGateway_PriorityAllowBeatsBypassBeatsBlockBeatsSuspend(t *testing.T) {
	// 故意把优先级最低的排在最前面，确保实现不是「先匹配先赢」
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("挂起", GWLayerL7, GWSuspend, GWRuleDomain, "*x.com*"),
			gwEntry("屏蔽", GWLayerL7, GWBlock, GWRuleDomain, "*x.com*"),
			gwEntry("绕行", GWLayerL7, GWBypass, GWRuleDomain, "*x.com*"),
			gwEntry("允许", GWLayerL7, GWAllow, GWRuleDomain, "*x.com*"),
		},
	})
	f := &Flow{ID: "f", Method: "GET", Host: "x.com", URL: "https://x.com/a"}
	d := s.GatewayL7Decision(f, false)
	if d.Bypass || d.Block || d.Suspend {
		t.Fatalf("「仅允许」优先级最高，应放行，实际 %+v", d)
	}

	// 去掉「仅允许」→ 应剩绕行
	s2 := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("挂起", GWLayerL7, GWSuspend, GWRuleDomain, "*x.com*"),
			gwEntry("屏蔽", GWLayerL7, GWBlock, GWRuleDomain, "*x.com*"),
			gwEntry("绕行", GWLayerL7, GWBypass, GWRuleDomain, "*x.com*"),
		},
	})
	if d := s2.GatewayL7Decision(f, false); d.Action != GWBypass || !d.Bypass {
		t.Fatalf("应取绕行（优先级次高），实际 %+v", d)
	}

	// 只留屏蔽 + 挂起 → 屏蔽
	s3 := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("挂起", GWLayerL7, GWSuspend, GWRuleDomain, "*x.com*"),
			gwEntry("屏蔽", GWLayerL7, GWBlock, GWRuleDomain, "*x.com*"),
		},
	})
	if d := s3.GatewayL7Decision(f, false); d.Action != GWBlock {
		t.Fatalf("应取屏蔽，实际 %+v", d)
	}
}

// 总开关关掉时任何规则都不生效 —— 与断点/重写同一约定。
func TestGateway_MasterSwitchOffDisablesEverything(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: false,
		Entries: []GatewayEntry{gwEntry("绕行", GWLayerL4, GWBypass, GWRuleDomain, "*github.com*")},
	})
	if d := s.GatewayL4Decision("api.github.com:443"); d.Hit {
		t.Fatalf("总开关关闭时不该有任何判定，实际 %+v", d)
	}
	// 条目自身关闭同理
	s2 := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			func() GatewayEntry {
				e := gwEntry("绕行", GWLayerL4, GWBypass, GWRuleDomain, "*github.com*")
				e.Enabled = false
				return e
			}(),
		},
	})
	if d := s2.GatewayL4Decision("api.github.com:443"); d.Hit {
		t.Fatalf("条目未启用时不该命中，实际 %+v", d)
	}
}

func TestGateway_IPAndCIDRRule(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("屏蔽网段", GWLayerL4, GWBlock, GWRuleIP, "192.168.5.0/24"),
		},
	})
	// CONNECT 目标是域名时不做 DNS 解析（避免为判定而发 DNS 请求）⇒ 未命中
	if d := s.GatewayL4Decision("intranet.example.com:80"); d.Hit {
		t.Fatalf("域名不该按 CIDR 规则命中（不做 DNS 解析），实际 %+v", d)
	}
	// 目标是 IP 字面量 ⇒ 命中
	if d := s.GatewayL4Decision("192.168.5.9:80"); !d.Block {
		t.Fatalf("192.168.5.9 落在 192.168.5.0/24 内，应屏蔽，实际 %+v", d)
	}
	if d := s.GatewayL4Decision("192.168.6.9:80"); d.Hit {
		t.Fatalf("192.168.6.9 不在网段内，不该命中，实际 %+v", d)
	}
	// L7 阶段用已解析出的 ServerIP 判定
	f := &Flow{ID: "f", Method: "GET", Host: "intranet.example.com", URL: "http://intranet.example.com/x", ServerIP: "192.168.5.9"}
	if d := s.GatewayL7Decision(f, false); !d.Block {
		t.Fatalf("L7 阶段应按 ServerIP 命中 CIDR，实际 %+v", d)
	}
}

// L7 的 HTTP 规则：通配符 + 查询串都不该打败规则。
func TestGateway_L7HTTPRuleMatchesWithQueryString(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("绕行配置接口", GWLayerL7, GWBypass, GWRuleHTTP, "*/v2/config/app/getConfigs"),
		},
	})
	f := &Flow{
		ID: "f", Method: "GET", Host: "app.internal.example.com",
		URL: "https://app.internal.example.com/v2/config/app/getConfigs?ver=2",
	}
	if d := s.GatewayL7Decision(f, false); !d.Bypass {
		t.Fatalf("带查询串的请求也应命中路径式通配规则，实际 %+v", d)
	}
	// 方法不匹配时不命中
	f2 := &Flow{ID: "f2", Method: "POST", Host: "app.internal.example.com",
		URL: "https://app.internal.example.com/v2/config/app/getConfigs"}
	s2 := gwServer(t, &GatewayConfig{Enabled: true, Entries: []GatewayEntry{{
		ID: "m", Name: "m", Layer: GWLayerL7, Action: GWBypass, RuleType: GWRuleHTTP, Enabled: true,
		Rules: []GatewayRule{{Method: "GET", URL: "*/getConfigs", Wildcard: true, Enabled: true}},
	}}})
	if d := s2.GatewayL7Decision(f2, false); d.Hit {
		t.Fatalf("方法不符不该命中，实际 %+v", d)
	}
	if d := s2.GatewayL7Decision(&Flow{ID: "f3", Method: "GET", Host: "h", URL: "https://h/x/getConfigs"}, false); !d.Bypass {
		t.Fatalf("方法相符应命中，实际 %+v", d)
	}
}

// WS 规则只对 WebSocket 升级流量生效。
func TestGateway_WSRuleOnlyAppliesToWebSocket(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("绕行ws", GWLayerL7, GWBypass, GWRuleWS, "*wss.example.com*"),
		},
	})
	f := &Flow{ID: "f", Method: "GET", Host: "wss.example.com", URL: "https://wss.example.com/socket"}
	if d := s.GatewayL7Decision(f, false); d.Hit {
		t.Fatalf("非 ws 流量不该命中 ws 规则，实际 %+v", d)
	}
	if d := s.GatewayL7Decision(f, true); !d.Bypass {
		t.Fatalf("ws 流量应命中 ws 规则，实际 %+v", d)
	}
}

// 见 SPEC/ref §12
func TestGateway_BypassedFlowStaysOutOfList(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	f := &Flow{ID: "hw", Method: "GET", Host: "github.com", URL: "https://github.com/a", Hidden: true}
	s.publishStarted(f)
	s.publish(f)
	s.mu.RLock()
	n := len(s.flows)
	s.mu.RUnlock()
	if n != 0 {
		t.Fatalf("绕行的会话不该入库，实际 %d 条", n)
	}
	// 对照：普通会话照常入库（防止上面的断言因为别的原因「碰巧通过」）
	g := &Flow{ID: "vis", Method: "GET", Host: "example.com", URL: "https://example.com/a"}
	s.publishStarted(g)
	s.publish(g)
	s.mu.RLock()
	n2 := len(s.flows)
	s.mu.RUnlock()
	if n2 != 1 {
		t.Fatalf("普通会话应入库 1 条，实际 %d", n2)
	}
}

func TestGateway_DisplayLabels(t *testing.T) {
	if compatLayerToGW[1] != GWLayerL7 || gwLayerToCompat[GWLayerL7] != 1 {
		t.Fatal("layer=1 必须对应 L7（实测锚点）")
	}
	if compatTypeToGW[1] != GWBypass || gwTypeToCompat[GWBypass] != 1 {
		t.Fatal("type=1 必须对应绕行（实测锚点）")
	}
	if compatRuleTypeToGW[2] != GWRuleDomain || gwRuleTypeToCompat[GWRuleDomain] != 2 {
		t.Fatal("ruleType=2 必须对应域名（实测锚点）")
	}
}

// 挂起时长默认 60 秒；配置里给了就以配置为准。
func TestGateway_SuspendDuration(t *testing.T) {
	s := gwServer(t, &GatewayConfig{Enabled: true})
	if got := s.gwSuspendDuration(); got != gwSuspendDefaultSec {
		t.Fatalf("默认挂起时长应为 %d，实际 %d", gwSuspendDefaultSec, got)
	}
	s2 := gwServer(t, &GatewayConfig{Enabled: true, SuspendSec: 5})
	if got := s2.gwSuspendDuration(); got != 5 {
		t.Fatalf("配置为 5 时应取 5，实际 %d", got)
	}
}

// 导入无法识别的内容必须报错，而不是静默写入半条空规则。
func TestGateway_ImportRejectsGarbage(t *testing.T) {
	s := New("127.0.0.1:0", nil)
	if _, err := s.GatewayImportCompat([]byte("not json at all")); err == nil {
		t.Fatal("垃圾内容应报错")
	}
	if _, err := s.GatewayImportCompat([]byte("{}")); err == nil {
		t.Fatal("空对象应报错（既没有 gateways 也没有 gateways 字段）")
	}
	// 报错后配置必须原样不动
	if len(s.GatewayConfig().Entries) != 0 {
		t.Fatal("导入失败不该改动现有配置")
	}
}

// 落盘 / 载入往返：文件夹、折叠态、SuspendSec 都要留住。
func TestGateway_PersistAndLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := New("127.0.0.1:0", nil)
	s.SetGatewayFilePathForTest(dir + "/gateway.json")
	s.SetGatewayConfig(&GatewayConfig{
		Enabled:    true,
		Folders:    []string{"共配"},
		Collapsed:  map[string]bool{"共配": true},
		SuspendSec: 12,
		Entries:    []GatewayEntry{gwEntry("绕行", GWLayerL7, GWBypass, GWRuleDomain, "*github.com*")},
	})
	s2 := New("127.0.0.1:0", nil)
	s2.SetGatewayFilePathForTest(dir + "/gateway.json")
	c := s2.LoadGatewayConfig()
	if !c.Enabled || len(c.Entries) != 1 || len(c.Folders) != 1 || !c.Collapsed["共配"] || c.SuspendSec != 12 {
		t.Fatalf("落盘往返丢字段: %+v", c)
	}
	if c.Entries[0].Action != GWBypass || c.Entries[0].Rules[0].URL != "*github.com*" {
		t.Fatalf("落盘往返丢语义: %+v", c.Entries[0])
	}
	// 文件不存在时默认必须是「关」（新功能，不能突然改变用户流量行为）
	s3 := New("127.0.0.1:0", nil)
	s3.SetGatewayFilePathForTest(dir + "/nope.json")
	if c := s3.LoadGatewayConfig(); c.Enabled || len(c.Entries) != 0 {
		t.Fatalf("无配置文件时应为「关闭 + 空」，实际 %+v", c)
	}
}

func TestGateway_DomainBareAndSuffixForms(t *testing.T) {
	for _, pat := range []string{"github.com", "*.github.com", "*github.com*"} {
		s := gwServer(t, &GatewayConfig{Enabled: true, Entries: []GatewayEntry{
			gwEntry("g", GWLayerL4, GWBypass, GWRuleDomain, pat),
		}})
		if d := s.GatewayL4Decision("api.github.com:443"); !d.Bypass {
			t.Fatalf("模式 %q 应命中 api.github.com，实际 %+v", pat, d)
		}
	}
}

// 空模式 = 任意（与断点/重写的约定一致）—— 否则用户新建一条还没填匹配项的规则会「不生效」。
func TestGateway_EmptyPatternMatchesAnything(t *testing.T) {
	s := gwServer(t, &GatewayConfig{Enabled: true, Entries: []GatewayEntry{{
		ID: "any", Name: "any", Layer: GWLayerL4, Action: GWBlock, RuleType: GWRuleDomain, Enabled: true,
		Rules: []GatewayRule{{URL: "", Wildcard: true, Enabled: true}},
	}}})
	if d := s.GatewayL4Decision("whatever.example.com:443"); !d.Block {
		t.Fatalf("空匹配串应视为任意，实际 %+v", d)
	}
}

func TestGateway_ImportNativeShape(t *testing.T) {
	cfg := `{"enabled":true,"folders":["A"],"gateways":[{"id":"b1","name":"我的绕行","layer":"l4","action":"bypass","ruleType":"domain","enabled":true,"rules":[{"method":"","url":"*tower.im*","wildcard":true,"enabled":true}]}]}`
	s := New("127.0.0.1:0", nil)
	added, err := s.GatewayImportCompat([]byte(cfg))
	if err != nil {
		t.Fatalf("导入本工具形状失败: %v", err)
	}
	if added != 1 {
		t.Fatalf("应导入 1 条，实际 %d", added)
	}
	e := s.GatewayConfig().Entries[0]
	if e.Name != "我的绕行" || e.Layer != GWLayerL4 || e.Action != GWBypass {
		t.Fatalf("语义丢失: %+v", e)
	}
	if !strings.Contains(s.GatewayConfig().Entries[0].Rules[0].URL, "tower.im") {
		t.Fatal("匹配串丢失")
	}
}

// （用户定板）：L7 的「绕行 / 仅允许」域名规则必须在 CONNECT 阶段也生效。
//
// 背景：证书固定（pinning）的 App 走不到请求阶段，只在 CONNECT 留下一行「TLS 握手失败」；
// 绕行只判请求层时，用户配了 `*icloud.com*` 仍满屏是它（实测 402 条），看起来像「摆设」。
func TestGateway_L7BypassAlsoAppliesAtConnect(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("绕行icloud", GWLayerL7, GWBypass, GWRuleDomain, "*icloud.com*"),
			gwEntry("屏蔽广告", GWLayerL7, GWBlock, GWRuleDomain, "*ads.example.com*"),
		},
	})
	if d := s.GatewayL4Decision("gateway.icloud.com:443"); !d.Bypass {
		t.Fatalf("L7 绕行域名规则在 CONNECT 阶段也必须生效，实际 %+v", d)
	}
	// 屏蔽 / 挂起仍只在请求层判：它们要看真实的方法与 URL，且不能把整条连接断掉
	if d := s.GatewayL4Decision("ads.example.com:443"); d.Hit {
		t.Fatalf("L7 屏蔽不该在 CONNECT 阶段判，实际 %+v", d)
	}
}

// 「仅允许」配在 L7 时，未命中的 CONNECT 同样要绕行（否则白名单只挡住了请求层）。
func TestGateway_L7AllowOnlyBypassesConnect(t *testing.T) {
	s := gwServer(t, &GatewayConfig{Enabled: true, Entries: []GatewayEntry{
		gwEntry("只抓某站", GWLayerL7, GWAllow, GWRuleDomain, "*internal.example.com*"),
	}})
	if d := s.GatewayL4Decision("api.internal.example.com:443"); d.Bypass || d.Block {
		t.Fatalf("命中「仅允许」必须放行，实际 %+v", d)
	}
	if d := s.GatewayL4Decision("www.google.com:443"); !d.Bypass {
		t.Fatalf("「仅允许」未命中必须绕行，实际 %+v", d)
	}
}

// ：ServerIP 只接受 IP 字面量 —— 域名兜底会让 502 / 超时会话的
// 「服务器IP」列显示成域名（实测 72 条），既误导又让按 IP 过滤失真。
func TestSetServerAddrOnlyAcceptsIPLiteral(t *testing.T) {
	f := &Flow{}
	setServerAddr(f, "example.com:8443", 443)
	if f.ServerIP != "" {
		t.Fatalf("域名不许写进 ServerIP，实际 %q", f.ServerIP)
	}
	if f.ServerPort != 8443 {
		t.Fatalf("端口要照常记录，实际 %d", f.ServerPort)
	}
	f2 := &Flow{}
	setServerAddr(f2, "10.1.2.3:8080", 80)
	if f2.ServerIP != "10.1.2.3" || f2.ServerPort != 8080 {
		t.Fatalf("IP 字面量要照常记录，实际 %q:%d", f2.ServerIP, f2.ServerPort)
	}
	f3 := &Flow{}
	setServerAddr(f3, "10.1.2.3", 80) // 无端口 → 默认端口
	if f3.ServerIP != "10.1.2.3" || f3.ServerPort != 80 {
		t.Fatalf("缺端口时应补默认端口，实际 %q:%d", f3.ServerIP, f3.ServerPort)
	}
}

// ：屏蔽（入）/ 挂起（入）在请求阶段只记录、不拦请求；响应阶段才执行。
func TestGateway_InboundActionsDeferredToResponse(t *testing.T) {
	for _, tc := range []struct {
		action string
		want   gwRespAction
	}{
		{GWBlockIn, gwRespBlockIn},
		{GWSuspendIn, gwRespSuspendIn},
	} {
		s := gwServer(t, &GatewayConfig{Enabled: true, Entries: []GatewayEntry{
			gwEntry("入向", GWLayerL7, tc.action, GWRuleDomain, "*x.com*"),
		}})
		f := &Flow{ID: "f", Method: "GET", Host: "x.com", URL: "https://x.com/a", Time: time.Now()}
		req, _ := http.NewRequest("GET", "https://x.com/a", nil)
		if got := s.gatewayL7Gate(f, req, nil); got != gwGatePass {
			t.Fatalf("%s 不该在请求阶段拦下，实际 %v", tc.action, got)
		}
		if got := s.gatewayResponseAction(f); got != tc.want {
			t.Fatalf("%s 应映射到 %v，实际 %v", tc.action, tc.want, got)
		}
		if f.GatewayAction != tc.action {
			t.Fatalf("命中行为要写进会话，实际 %q", f.GatewayAction)
		}
		if f.gwInRule != "入向" {
			t.Fatalf("命中规则名要记下来，实际 %q", f.gwInRule)
		}
	}
}

// 屏蔽规则默认不记录到会话列表：仅当勾选「在列表显示匹配流量」时才入库。
func TestGateway_BlockHiddenUnlessShowInList(t *testing.T) {
	newFlow := func() *Flow {
		return &Flow{ID: "f", Method: "GET", Host: "x.com", URL: "https://x.com/a", Time: time.Now()}
	}
	req, _ := http.NewRequest("GET", "https://x.com/a", nil)

	s := gwServer(t, &GatewayConfig{Enabled: true, Entries: []GatewayEntry{
		gwEntry("屏蔽", GWLayerL7, GWBlock, GWRuleDomain, "*x.com*"),
	}})
	f := newFlow()
	if got := s.gatewayL7Gate(f, req, nil); got != gwGateBlocked {
		t.Fatalf("命中屏蔽应返回 gwGateBlocked，实际 %v", got)
	}
	if !f.Hidden {
		t.Fatal("未勾选 showInList 时不该上屏（Hidden 应为 true）")
	}
	if n := len(s.Flows()); n != 0 {
		t.Fatalf("未勾选 showInList 时不该入库，实际 %d 条", n)
	}

	e := gwEntry("屏蔽可见", GWLayerL7, GWBlock, GWRuleDomain, "*x.com*")
	e.ShowInList = true
	s2 := gwServer(t, &GatewayConfig{Enabled: true, Entries: []GatewayEntry{e}})
	f2 := newFlow()
	if got := s2.gatewayL7Gate(f2, req, nil); got != gwGateBlocked {
		t.Fatalf("命中屏蔽应返回 gwGateBlocked，实际 %v", got)
	}
	if f2.Hidden {
		t.Fatal("勾了 showInList 就应该上屏")
	}
	if n := len(s2.Flows()); n != 1 {
		t.Fatalf("勾了 showInList 应入库 1 条，实际 %d 条", n)
	}
}

func TestGateway_AppRuleMatching(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("绕行浏览器", GWLayerL7, GWBypass, GWRuleApp, "chrome", "*edge*", "com.tencent.*"),
			gwEntry("屏蔽空行", GWLayerL4, GWBlock, GWRuleApp, "", "   "),
		},
	})
	// 本机进程名：忽略大小写、.exe 双向容错、通配符
	for _, app := range []string{"chrome.exe", "CHROME.EXE", "chrome", "msedge.exe", "EdgeUpdate"} {
		if d := s.GatewayL4DecisionForClient("example.com:443", app, ""); !d.Bypass {
			t.Fatalf("应用 %q 应命中 L7 下沉的绕行规则，实际 %+v", app, d)
		}
		f := &Flow{ID: "f", Method: "GET", Host: "example.com", URL: "https://example.com/", AppName: app}
		if d := s.GatewayL7Decision(f, false); !d.Bypass {
			t.Fatalf("应用 %q 在 L7 应命中绕行规则，实际 %+v", app, d)
		}
	}
	// 手机包名通配匹配
	if d := s.GatewayL4DecisionForClient("api.weixin.qq.com:443", "", "com.tencent.mm"); !d.Bypass {
		t.Fatalf("手机包名 com.tencent.mm 应命中绕行规则，实际 %+v", d)
	}
	// 空白 app 规则永不命中，未匹配的应用 / 未知应用不受影响
	for _, tc := range []struct{ app, pkg string }{
		{"firefox.exe", ""},
		{"", "com.example.other"},
		{"", ""},
	} {
		if d := s.GatewayL4DecisionForClient("example.com:443", tc.app, tc.pkg); d.Hit {
			t.Fatalf("未匹配或未知应用(%q/%q) 不应命中空行或其它规则，实际 %+v", tc.app, tc.pkg, d)
		}
	}
}

func TestGateway_AppRuleLayerAndPriority(t *testing.T) {
	// L7 app block 不下沉到 L4；L4 app block 在 L4 与 L7（长连接补判）均生效
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("L7屏蔽微信", GWLayerL7, GWBlock, GWRuleApp, "com.tencent.mm"),
			gwEntry("L4屏蔽下载器", GWLayerL4, GWBlock, GWRuleApp, "aria2c.exe"),
		},
	})
	if d := s.GatewayL4DecisionForClient("wx.qq.com:443", "", "com.tencent.mm"); d.Hit {
		t.Fatalf("L7 屏蔽不应在 CONNECT/L4 触发，实际 %+v", d)
	}
	if d := s.GatewayL7Decision(&Flow{ID: "f1", Host: "wx.qq.com", AppPackage: "com.tencent.mm"}, false); !d.Block {
		t.Fatalf("L7 屏蔽应在 L7 触发，实际 %+v", d)
	}
	if d := s.GatewayL4DecisionForClient("dl.example.com:443", "aria2c.exe", ""); !d.Block {
		t.Fatalf("L4 屏蔽应在 L4 触发，实际 %+v", d)
	}
	if d := s.GatewayL7Decision(&Flow{ID: "f2", Host: "dl.example.com", AppName: "aria2c"}, false); !d.Block {
		t.Fatalf("L4 应用屏蔽应在 L7 长连接补判时同样触发，实际 %+v", d)
	}

	// 优先级：应用绕行 > 域名屏蔽；仅允许未命中（含未知应用）折算为绕行
	s2 := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("屏蔽广告域", GWLayerL4, GWBlock, GWRuleDomain, "ads.example.com"),
			gwEntry("绕行Chrome", GWLayerL7, GWBypass, GWRuleApp, "chrome.exe"),
		},
	})
	if blocked, _, _ := s2.ShouldBlockHostExForClient("ads.example.com:443", "chrome.exe", ""); blocked {
		t.Fatal("应用绕行优先级高于域名屏蔽，chrome.exe 不应被挡")
	}
	if blocked, _, _ := s2.ShouldBlockHostExForClient("ads.example.com:443", "firefox.exe", ""); !blocked {
		t.Fatal("未命中绕行规则的 firefox.exe 访问屏蔽域名应被拦")
	}

	sAllow := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("仅抓某App", GWLayerL7, GWAllow, GWRuleApp, "com.target.app"),
		},
	})
	if d := sAllow.GatewayL4DecisionForClient("a.com:443", "", "com.target.app"); d.Bypass || d.Block {
		t.Fatalf("命中仅允许的 App 应正常抓包，实际 %+v", d)
	}
	if d := sAllow.GatewayL4DecisionForClient("a.com:443", "", ""); !d.Bypass || d.Block {
		t.Fatalf("未知应用未命中仅允许应折算为绕行而非屏蔽，实际 %+v", d)
	}

	// 导出/回导保留 app 规则类型
	data, err := sAllow.GatewayExportCompat()
	if err != nil {
		t.Fatalf("导出失败: %v", err)
	}
	sRe := New("127.0.0.1:0", nil)
	if _, err := sRe.GatewayImportCompat(data); err != nil {
		t.Fatalf("回导失败: %v", err)
	}
	if got := sRe.GatewayConfig().Entries[0].RuleType; got != GWRuleApp {
		t.Fatalf("回导后 ruleType = %q，期望 %q", got, GWRuleApp)
	}
}

func TestGateway_PlainHTTPAppBypassAndBlock(t *testing.T) {
	var leakedPkg string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leakedPkg = r.Header.Get(appPackageHeader)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("upstream-ok"))
	}))
	defer upstream.Close()
	upHost := strings.TrimPrefix(upstream.URL, "http://")

	// 1. 绕行：透传响应、不入库、且剥离内部包名头
	s := newTestServer(64 * 1024)
	s.SetSkipLocalhost(false)
	s.SetGatewayConfig(&GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("绕行手机App", GWLayerL7, GWBypass, GWRuleApp, "com.bypass.app"),
			gwEntry("屏蔽手机App", GWLayerL4, GWBlock, GWRuleApp, "com.block.app"),
		},
	})

	req := httptest.NewRequest(http.MethodGet, "http://"+upHost+"/ping", nil)
	req.Host = upHost
	req.RemoteAddr = "10.0.0.8:54321"
	req.Header.Set(appPackageHeader, "com.bypass.app")
	rec := httptest.NewRecorder()
	s.handlePlainHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "upstream-ok" {
		t.Fatalf("绕行请求应透传成功，实际 code=%d body=%q", rec.Code, rec.Body.String())
	}
	if leakedPkg != "" {
		t.Fatalf("绕行透传不应泄露 %s 头，实际 %q", appPackageHeader, leakedPkg)
	}
	if n := len(s.Flows()); n != 0 {
		t.Fatalf("绕行请求不应记录进列表，实际 %d 条", n)
	}

	// 2. 屏蔽（默认不在列表显示）：返回 403 且不入库
	req2 := httptest.NewRequest(http.MethodGet, "http://"+upHost+"/secret", nil)
	req2.Host = upHost
	req2.RemoteAddr = "10.0.0.8:54322"
	req2.Header.Set(appPackageHeader, "com.block.app")
	rec2 := httptest.NewRecorder()
	s.handlePlainHTTP(rec2, req2)
	if rec2.Code != http.StatusForbidden {
		t.Fatalf("屏蔽请求应返回 403，实际 %d", rec2.Code)
	}
	if n := len(s.Flows()); n != 0 {
		t.Fatalf("未勾选 showInList 的屏蔽请求不应入库，实际 %d 条", n)
	}

	// 3. 屏蔽且勾选 showInList：返回 403 并记录到列表
	cfg := s.GatewayConfig()
	cfg.Entries[1].ShowInList = true
	s.SetGatewayConfig(cfg)
	rec3 := httptest.NewRecorder()
	s.handlePlainHTTP(rec3, req2)
	if rec3.Code != http.StatusForbidden {
		t.Fatalf("屏蔽请求应返回 403，实际 %d", rec3.Code)
	}
	flows := s.Flows()
	if len(flows) != 1 || flows[0].AppPackage != "com.block.app" {
		t.Fatalf("勾选 showInList 后应记录屏蔽会话并保留包名，实际 %+v", flows)
	}
}

func TestGateway_UDPAppBlockAndBypass(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("屏蔽游戏UDP", GWLayerL4, GWBlock, GWRuleApp, "game.exe"),
			gwEntry("绕行通话UDP", GWLayerL7, GWBypass, GWRuleApp, "zoom.exe"),
		},
	})
	if !s.blockHostForUDP("8.8.8.8", "game.exe") {
		t.Fatal("game.exe 的 UDP 应被屏蔽")
	}
	if s.blockHostForUDP("8.8.8.8", "chrome.exe") {
		t.Fatal("chrome.exe 的 UDP 不应被屏蔽")
	}
	if !s.bypassForUDP("8.8.8.8", "zoom.exe") {
		t.Fatal("zoom.exe 的 UDP 应命中绕行")
	}
	if s.bypassForUDP("8.8.8.8", "chrome.exe") {
		t.Fatal("chrome.exe 的 UDP 不应命中绕行")
	}
}

func TestBlindTunnelSilent_DialFailDoesNotPublishFlow(t *testing.T) {
	s := gwServer(t, &GatewayConfig{Enabled: true})
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	// silent=true（网关绕行）拨号失败必须完全静默：不发布失败流、不记入列表。
	s.blindTunnelSilent(c1, "127.0.0.1:1", "", tunnelOpt{localApp: "copilotapp.exe", proxyProto: "http"})
	if flows := s.Flows(); len(flows) != 0 {
		t.Fatalf("网关绕行拨号失败不应发布会话行，实际 %d 条: %+v", len(flows), flows)
	}

	// 对比：非 silent 的 blindTunnel 拨号失败仍需正常发布失败行。
	c3, c4 := net.Pipe()
	defer c3.Close()
	defer c4.Close()
	s.blindTunnel(c3, "127.0.0.1:1", "", tunnelOpt{localApp: "copilotapp.exe", proxyProto: "http"})
	if flows := s.Flows(); len(flows) != 1 {
		t.Fatalf("非静默绕行拨号失败应保留 1 条失败行，实际 %d 条", len(flows))
	}
}

func TestGatewayL7Bypass_SkipsInterceptors(t *testing.T) {
	s := gwServer(t, &GatewayConfig{
		Enabled: true,
		Entries: []GatewayEntry{
			gwEntry("绕行App", GWLayerL7, GWBypass, GWRuleApp, "copilotapp.exe"),
		},
	})
	s.SetRules([]*Rule{
		{ID: "rw1", Enabled: true, Kind: "request", Target: "header", HeaderName: "X-Rw", Value: "1", Op: "set", URLPattern: "*"},
		{ID: "rw2", Enabled: true, Kind: "response", Target: "header", HeaderName: "X-Rw-Resp", Value: "1", Op: "set", URLPattern: "*"},
	})
	s.SetBreakpoints(&BreakpointStore{
		Enabled: true,
		Items: []*Breakpoint{
			{ID: "bp1", Enabled: true, OnRequest: true, OnResponse: true, URLPattern: "*"},
		},
	})
	s.SetExtRules([]*ExtRule{
		{ID: "m1", Kind: ExtKindMirror, Enabled: true, Filter: "*", Target: "http://127.0.0.1:1"},
	})

	req := httptest.NewRequest(http.MethodGet, "https://example.com/api", nil)
	f := &Flow{
		ID:      "f-bypass",
		Method:  http.MethodGet,
		Scheme:  "https",
		Host:    "example.com",
		Path:    "/api",
		URL:     "https://example.com/api",
		AppName: "copilotapp.exe",
	}
	if res := s.gatewayL7Gate(f, req, nil); res != gwGatePass || !f.Hidden {
		t.Fatalf("应命中 L7 绕行并置位 Hidden，res=%v hidden=%v", res, f.Hidden)
	}
	if rules := s.rulesForFlow(f); len(rules) != 0 {
		t.Fatalf("绕行流不应返回重写规则，实际 %d", len(rules))
	}
	reqBody := []byte("hello")
	if blocked := s.applyRequestRules(f, req, &reqBody); blocked || req.Header.Get("X-Rw") != "" {
		t.Fatalf("绕行流不应命中请求重写：blocked=%v hdr=%q", blocked, req.Header.Get("X-Rw"))
	}
	resp := &http.Response{StatusCode: http.StatusOK, Header: make(http.Header)}
	respBody := []byte("world")
	s.applyResponseRules(f, resp, &respBody)
	if resp.Header.Get("X-Rw-Resp") != "" {
		t.Fatalf("绕行流不应命中响应重写：hdr=%q", resp.Header.Get("X-Rw-Resp"))
	}
	if !s.awaitRequestBreakpoint(f, req, &reqBody, true) || !s.awaitResponseBreakpoint(f, resp, &respBody) {
		t.Fatal("绕行流不应被断点挂起或中止")
	}
	if mt := s.ApplyMirror(f, reqBody); mt != nil {
		t.Fatalf("绕行流不应命中镜像：%v", mt)
	}
	if got := s.ApplyScriptRequest(f, req, reqBody, true); string(got) != "hello" {
		t.Fatalf("绕行流不应被请求脚本改动：%q", got)
	}
	if got := s.ApplyScriptResponse(f, resp, respBody); string(got) != "world" {
		t.Fatalf("绕行流不应被响应脚本改动：%q", got)
	}
}
