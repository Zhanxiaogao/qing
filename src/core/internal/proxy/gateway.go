package proxy

// 见 SPEC/ref §12
//
// 为什么要这个功能：qing 已有的重写/断点只能「改」流量，缺一个「压根不碰」的手段。
// 典型痛点是带证书固定（pinning）的 App 与无关域名刷屏 —— 用户既不想解密它们，
//
// 网络层（L4）：仅允许 / 绕行 / 屏蔽 —— 规则类型 域名、IP/CIDR
// 应用层（L7）：仅允许 / 绕行 / 屏蔽（出）/ 屏蔽（入）/ 挂起（出）/ 挂起（入）
// —— 规则类型 域名、IP/CIDR、HTTP、WebSocket
// 「每种规则都可以配置多个，命中任意一个即可触发」
// 「同一个请求命中多个模式的处理优先级：仅允许 > 绕行 > 屏蔽 > 挂起」
//
// 三个语义细节（都是从官方文档抄下来的，实现里逐条对应）：
// 1. **仅允许**不是「只抓白名单、其余屏蔽」，而是「只抓白名单、其余按**绕行**处理」
// （要屏蔽剩下的流量必须另建一条「屏蔽」）。所以本文件把 allow 的未命中折进 bypass。
// 2. **绕行**是「不抓包但流量照常发给服务器」—— 与「屏蔽」严格区分。
// 3. **屏蔽**命中时默认**不出现在列表**，除非显式勾选「在列表显示匹配流量」。
//
// 与断点/重写一致的一点：默认必须是「关」。这是新功能，老机器上根本没有 gateway.json，
// 默认开会让用户的流量行为突然改变 —— 与断点（默认关）同策略。
//
// 见 SPEC/ref §12
// 见 SPEC/ref §12
// 见 SPEC/ref §12
// 一张映射表里，将来若证实编号不同，只改一处，磁盘上的用户数据不受影响。

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ---- 枚举：层 ----

const (
	GWLayerL4 = "l4" // 网络层（CONNECT 阶段判定）
	GWLayerL7 = "l7" // 应用层（解密后按请求判定）
)

// ---- 枚举：行为（模式）----

const (
	// 仅允许：L4 与 L7 是同一语义（L7 只是多了 HTTP/WebSocket 两种规则类型），所以只有一个常量。
	GWAllow     = "allow"     // 仅允许
	GWBypass    = "bypass"    // 绕行
	GWBlock     = "block"     // 屏蔽 / 屏蔽（出）
	GWBlockIn   = "blockIn"   // 屏蔽（入）
	GWSuspend   = "suspend"   // 挂起（出）
	GWSuspendIn = "suspendIn" // 挂起（入）
)

// ---- 枚举：规则类型 ----

const (
	GWRuleDomain = "domain" // 域名
	GWRuleIP     = "ip"     // IP / CIDR
	GWRuleHTTP   = "http"   // HTTP（仅 L7）
	GWRuleWS     = "ws"     // WebSocket（仅 L7）
	GWRuleApp    = "app"    // 应用程序（本机进程名 / 手机包名，L4 与 L7 均支持）
)

// 行为优先级：仅允许 > 绕行 > 屏蔽 > 挂起（官方文档原文）。
// 值越小越优先；未列出的（blockIn/suspendIn）与出向同档 —— 它们是「屏蔽/挂起」的入向变体。
var gwPriority = map[string]int{
	GWAllow:     0,
	GWBypass:    1,
	GWBlock:     2,
	GWBlockIn:   2,
	GWSuspend:   3,
	GWSuspendIn: 3,
}

// gwSuspendDefaultSec 是「挂起」模式的默认时长。
// 挂起的语义是「不中断连接、模拟超时效果」，所以时长要长到让客户端自己先超时；
// 60 秒够覆盖绝大多数客户端超时阈值，又不会把连接永久挂死。
const gwSuspendDefaultSec = 60

type GatewayRule struct {
	Method   string `json:"method"`   // 空 = 任意方法
	URL      string `json:"url"`      // 域名 / IP / CIDR / URL 通配
	Wildcard bool   `json:"wildcard"` // 是否启用 * ? 通配（外部工具 默认 true）
	Enabled  bool   `json:"enabled"`  // 该匹配项是否参与
}

type GatewayEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Layer    string `json:"layer"`    // l4 | l7
	Action   string `json:"action"`   // 见上面的行为枚举
	RuleType string `json:"ruleType"` // domain | ip | http | ws
	// 见 SPEC/ref §12
	// 只对 block / blockIn 有意义：默认 false（命中后不在列表出现）。
	ShowInList bool          `json:"showInList,omitempty"`
	Rules      []GatewayRule `json:"rules"`
	Enabled    bool          `json:"enabled"`
	// MigratedFrom 标记这条条目是由「老的拦截/放行名单」迁移来的（值：block / allow）。
	// 有了它，设置页里那两个输入框才能在迁移之后**继续写回**这两条条目 ——
	// 否则迁移只做一次，用户改名单就静默无效（R1 收尾时发现并修掉的真缺陷）。
	MigratedFrom string `json:"migratedFrom,omitempty"`
	// Folder 是所属文件夹名（空 = 根目录）。
	// 与断点/重写同一套做法：单层分组，名字存在配置的 folders 数组里（空文件夹要能独立存在，
	// 不能从条目反推），条目侧只存名字。引用了不存在的文件夹时按根目录处理，不丢条目。
	Folder string `json:"folder,omitempty"`
}

// GatewayConfig 是网关的全局配置（对应 config 目录下的 gateway.json）。
type GatewayConfig struct {
	Enabled bool `json:"enabled"` // 「启用网关」总开关
	// Folders 是文件夹名列表（含空文件夹）。与重写同理由：文件夹要能独立于规则存在，
	// 否则用户把规则全移走后文件夹会凭空消失。
	Folders []string `json:"folders"`
	// Collapsed 记录文件夹的折叠状态（键 = 文件夹名）。
	Collapsed map[string]bool `json:"collapsed,omitempty"`
	Entries   []GatewayEntry  `json:"gateways"`
	// SuspendSec 「挂起」时长（秒）；0 = 用默认 60。
	SuspendSec int `json:"suspendSec,omitempty"`
	// Migrated 记录「老的拦截/放行名单已并入网关」——迁移只做一次，且**幂等**：
	// 用标记而不是「有没有 L4 条目」来判断，否则用户把迁移生成的条目删掉后会被反复重建。
	Migrated bool `json:"migratedLegacy,omitempty"`
}

// ---- 持久化 ----

// SetGatewayFilePathForTest 仅供测试：固定网关配置的落盘路径。
func (s *Server) SetGatewayFilePathForTest(path string) { s.gwPathOverride.Store(path) }

func (s *Server) gatewayFilePath() string {
	if v, ok := s.gwPathOverride.Load().(string); ok && v != "" {
		return v
	}
	if s.certMgr == nil {
		return "gateway.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "gateway.json"
	}
	return filepath.Join(dir, "gateway.json")
}

// GatewayConfig 返回当前网关配置的快照（永不返回 nil）。
func (s *Server) GatewayConfig() *GatewayConfig {
	if v, ok := s.gwStore.Load().(*GatewayConfig); ok && v != nil {
		return v
	}
	return &GatewayConfig{Enabled: false, Folders: []string{}}
}

// GatewayEnabled 返回「启用网关」总开关状态。未初始化时视为**关**（见文件头）。
func (s *Server) GatewayEnabled() bool { return s.GatewayConfig().Enabled }

// SetGatewayConfig 更新网关配置：内存态 + 落盘。
// 与重写不同，这里**没有** rulesCache 要重建 —— 网关的判定不走规则快照，
// 而是每次经 gatewaySnapshot 读只读快照，所以换配置不需要额外动作。
func (s *Server) SetGatewayConfig(c *GatewayConfig) {
	if c == nil {
		c = &GatewayConfig{}
	}
	if c.Folders == nil {
		c.Folders = []string{}
	}
	if c.Entries == nil {
		c.Entries = []GatewayEntry{}
	}
	s.gwStore.Store(c)
	s.persistGateway(c)
}

// LoadGatewayConfig 启动时载入网关配置。文件不存在 → 空配置 + 总开关关闭。
func (s *Server) LoadGatewayConfig() *GatewayConfig {
	path := s.gatewayFilePath()
	data, err := os.ReadFile(path)
	if err != nil {
		c := &GatewayConfig{Enabled: false, Folders: []string{}, Entries: []GatewayEntry{}}
		s.gwStore.Store(c)
		return c
	}
	var c GatewayConfig
	if err := json.Unmarshal(data, &c); err != nil {
		log.Printf("网关配置解析失败(%s): %v（按「无规则 + 关闭」处理）", path, err)
		c = GatewayConfig{Enabled: false}
	}
	if c.Folders == nil {
		c.Folders = []string{}
	}
	if c.Entries == nil {
		c.Entries = []GatewayEntry{}
	}
	s.gwStore.Store(&c)
	n := 0
	for _, e := range c.Entries {
		if e.Enabled {
			n++
		}
	}
	log.Printf("网关配置已载入：总开关=%v，条目 %d 个（启用 %d），文件夹 %d 个",
		c.Enabled, len(c.Entries), n, len(c.Folders))
	return &c
}

func (s *Server) persistGateway(c *GatewayConfig) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		log.Printf("网关配置序列化失败: %v", err)
		return
	}
	writeJSONAtomic(s.gatewayFilePath(), data)
}

// gwSuspendDuration 返回「挂起」的等待时长。
func (s *Server) gwSuspendDuration() (sec int) {
	if c := s.GatewayConfig(); c.SuspendSec > 0 {
		return c.SuspendSec
	}
	return gwSuspendDefaultSec
}

// ---- 匹配 ----

// GWDecision 是一次网关判定的结果，供调用方决定怎么处置这条流量，
// 同时携带命中信息用于「拦截器」展示与列表上屏。
type GWDecision struct {
	Hit       bool   `json:"hit"`
	Action    string `json:"action,omitempty"`    // 命中行为（空 = 未命中任何网关规则）
	EntryID   string `json:"entryId,omitempty"`   // 命中的网关条目 id
	EntryName string `json:"entryName,omitempty"` // 命中的网关条目名
	Layer     string `json:"layer,omitempty"`
	// Bypass 表示「不抓包但照常转发」。由两种来源合成：
	// - 命中「绕行」条目；
	// - 存在「仅允许」条目、但本流量不在其中（官方文档：非匹配流量执行绕行策略）。
	Bypass bool `json:"bypass,omitempty"`
	// Block / Suspend 是「出向」的两种阻断（不把请求发给服务器）。
	Block   bool `json:"block,omitempty"`
	Suspend bool `json:"suspend,omitempty"`
	// BlockIn / SuspendIn 作用于**响应**（屏蔽/挂起来自服务器的那一份）。
	BlockIn   bool `json:"blockIn,omitempty"`
	SuspendIn bool `json:"suspendIn,omitempty"`
	// 见 SPEC/ref §12
	ShowInList bool `json:"showInList,omitempty"`
}

// gatewayActive 表示总开关开着且确实有启用的条目 —— 没有启用条目时判定直接短路，
// 避免每条流量都遍历一遍空表。
func (s *Server) gatewayActive() bool {
	c := s.GatewayConfig()
	if !c.Enabled {
		return false
	}
	for i := range c.Entries {
		if c.Entries[i].Enabled && len(c.Entries[i].Rules) > 0 {
			return true
		}
	}
	return false
}

// gwAppCandidateMatches 用单条应用模式匹配单个候选名（进程名或包名）。
// 大小写不敏感；支持 * / ? 通配；并对 .exe 后缀做双向容错（chrome 与 chrome.exe 互认）。
func gwAppCandidateMatches(pat string, wild bool, cand string) bool {
	cand = strings.TrimSpace(cand)
	if pat == "" || cand == "" {
		return false
	}
	lp := strings.ToLower(pat)
	lc := strings.ToLower(cand)
	lpNoExe := strings.TrimSuffix(lp, ".exe")
	lcNoExe := strings.TrimSuffix(lc, ".exe")
	if wild && strings.ContainsAny(lp, "*?") {
		if wildcardMatch(lp, lc) {
			return true
		}
		if lcNoExe != "" && lcNoExe != lc && wildcardMatch(lp, lcNoExe) {
			return true
		}
		if lpNoExe != "" && lpNoExe != lp && wildcardMatch(lpNoExe, lc) {
			return true
		}
		if lpNoExe != "" && lpNoExe != lp && lcNoExe != "" && lcNoExe != lc && wildcardMatch(lpNoExe, lcNoExe) {
			return true
		}
		return false
	}
	if lp == lc {
		return true
	}
	return lpNoExe != "" && lcNoExe != "" && lpNoExe == lcNoExe
}

// gwAppMatches 判定单条应用匹配串是否命中本机进程名（appName）或手机包名（appPkg）。
// 空匹配串永不命中（避免误配空行导致整机流量被绕行或屏蔽）；未知应用（两者皆空）亦永不命中。
func gwAppMatches(pat string, wild bool, appName, appPkg string) bool {
	pat = strings.TrimSpace(pat)
	if pat == "" {
		return false
	}
	if appName != "" && gwAppCandidateMatches(pat, wild, appName) {
		return true
	}
	if appPkg != "" && gwAppCandidateMatches(pat, wild, appPkg) {
		return true
	}
	return false
}

// gwRuleMatches 判定单条匹配项是否命中。
//
// domain：拿**主机名**比（L7 也只用主机名 —— 域名规则不该被路径干扰）
// ip ：拿**目标 IP** 比，支持 CIDR；主机名不是 IP 时不做 DNS 解析（避免为判定而发 DNS 请求）
// app ：拿**本机进程名 / 手机包名**比（忽略大小写、支持通配与 .exe 容错，空串不命中）
// http ：方法 + 整条 URL（复用 patternMatches，含通配与「去查询串再比一次」两条路径）
// ws ：同 http，但只对 WebSocket 升级流量生效
//
// f 为 nil 时（L4 阶段，还没解析出请求）只能走 domain/ip/app 三种类型。
func gwRuleMatches(r GatewayRule, ruleType, host, appName, appPkg string, f *Flow, isWS bool) bool {
	if !r.Enabled {
		return false
	}
	pat := strings.TrimSpace(r.URL)
	method := strings.TrimSpace(r.Method)
	wild := r.Wildcard

	switch ruleType {
	case GWRuleApp:
		if f != nil {
			if appName == "" {
				appName = f.AppName
			}
			if appPkg == "" {
				appPkg = f.AppPackage
			}
		}
		return gwAppMatches(pat, wild, appName, appPkg)

	case GWRuleIP:
		if pat == "" {
			return false
		}
		// 目标 IP：优先用已登记的（L7 的 f.ServerIP），没有就拿 host 当字面量试
		target := ""
		if f != nil {
			target = strings.TrimSpace(f.ServerIP)
		}
		if target == "" {
			target = stripPort(host)
		}
		if target == "" {
			return false
		}
		if strings.Contains(pat, "/") {
			if _, cidr, err := net.ParseCIDR(pat); err == nil {
				if ip := net.ParseIP(target); ip != nil {
					return cidr.Contains(ip)
				}
			}
			return false
		}
		if wild {
			return wildcardMatch(pat, target)
		}
		return strings.EqualFold(pat, target)

	case GWRuleWS:
		if f != nil && !isWS {
			return false
		}
		if f == nil {
			return false
		}
		return patternMatches(method, pat, "url", &wild, f)

	case GWRuleHTTP:
		if f == nil {
			return false
		}
		return patternMatches(method, pat, "url", &wild, f)

	default: // GWRuleDomain 及未知类型都按域名处理（老数据更安全）
		if pat == "" {
			// 空模式 = 任意（与断点/重写的约定一致）
			return true
		}
		h := stripPort(host)
		if h == "" {
			return false
		}
		if wild && strings.ContainsAny(pat, "*?") {
			// （通配），也可能写完整 URL。所以先按主机名比，再按整条 URL 比一次。
			if wildcardMatch(pat, h) {
				return true
			}
			if f != nil && wildcardMatch(pat, f.URL) {
				return true
			}
			return false
		}
		// 只做等值比较的话，用户写 `github.com` 会漏掉 `api.github.com` —— 而后者
		// 恰恰是他想处置的那一个（网关最常见的用法就是排除某个站点的全部接口）。
		lp := strings.ToLower(pat)
		if strings.EqualFold(pat, h) || strings.HasSuffix(strings.ToLower(h), "."+lp) {
			return true
		}
		if f != nil && strings.Contains(strings.ToLower(f.URL), lp) {
			return true
		}
		return false
	}
}

// stripPort 去掉 host:port 里的端口（IPv6 字面量 [::1]:443 也认）。
func stripPort(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		return strings.Trim(h, "[]")
	}
	return strings.Trim(host, "[]")
}

// gwDecide 在给定层级上做一次判定。layerFilter 为空表示「只看这一层」。
func (s *Server) gwDecide(layer, host, appName, appPkg string, f *Flow, isWS bool) GWDecision {
	if !s.gatewayActive() {
		return GWDecision{}
	}
	c := s.GatewayConfig()
	user := gwDecideEntries(c.Entries, layer, host, appName, appPkg, f, isWS)
	// ：AI 独立网关规则后跑，命中即覆盖用户判定（总开关关闭时不生效）。
	// L4（CONNECT）阶段拿不到 Flow，也就没有来源/设备可判 ⇒ AI 规则只在 L7 生效。
	if layer == GWLayerL7 && f != nil && s.AIFeatureOn(AIFeatureGateway) {
		if ai := s.aiGatewayEntries(f); len(ai) > 0 {
			if d := gwDecideEntries(ai, layer, host, appName, appPkg, f, isWS); d.Hit {
				f.AIRuleHit = true
				return d
			}
		}
	}
	return user
}

func gwDecideEntries(entries []GatewayEntry, layer, host, appName, appPkg string, f *Flow, isWS bool) GWDecision {
	best := GWDecision{}
	bestPrio := 1 << 30
	allowEntries := 0
	allowHit := false

	for i := range entries {
		e := &entries[i]
		if !e.Enabled || len(e.Rules) == 0 {
			continue
		}
		eLayer := strings.ToLower(strings.TrimSpace(e.Layer))
		rt := strings.ToLower(strings.TrimSpace(e.RuleType))
		if eLayer != layer {
			// L4 的 IP/CIDR 规则在 L7 阶段补判一次：CONNECT 的目标通常是域名，
			// 那一刻拿不到 IP；到请求阶段 f.ServerIP 已解析出来，补判才能让
			// 「按网段处置」对域名目标也生效。L4 的应用规则也在 L7 补判一次，
			// 使已建立的长连接（keep-alive/H2/H3）在规则刚开启时也能即时生效。
			l4IPAtL7 := layer == GWLayerL7 && eLayer == GWLayerL4 && (rt == GWRuleIP || rt == GWRuleApp)
			// （用户定板）：「绕行 / 仅允许」的 L7 域名、IP、应用规则在 CONNECT 阶段也生效。
			// 原因：证书固定（pinning）的 App 根本走不到请求阶段，只在 CONNECT 留下一行
			// 「TLS 握手失败」；若绕行只判请求层，用户配了绕行却仍满屏报错，
			// 表现为「网关是个摆设」。屏蔽/挂起仍只在请求层判 ——
			// 它们要看到真实的请求（方法/URL）才有意义，且不能把整条连接断掉。
			l7SkipAtL4 := layer == GWLayerL4 && eLayer == GWLayerL7 &&
				(rt == GWRuleDomain || rt == GWRuleIP || rt == GWRuleApp) &&
				(e.Action == GWBypass || e.Action == GWAllow)
			if !l4IPAtL7 && !l7SkipAtL4 {
				continue
			}
		}
		// ws / http 规则只在 L7 有意义
		if layer == GWLayerL4 && (rt == GWRuleHTTP || rt == GWRuleWS) {
			continue
		}
		hit := false
		for _, r := range e.Rules {
			if gwRuleMatches(r, rt, host, appName, appPkg, f, isWS) {
				hit = true
				break
			}
		}
		if e.Action == GWAllow {
			allowEntries++
			if hit {
				allowHit = true
			}
			// 仅允许命中 = 放行（不干预）；未命中由下面统一折算成绕行
			continue
		}
		if !hit {
			continue
		}
		p, ok := gwPriority[e.Action]
		if !ok {
			p = 2
		}
		if p < bestPrio {
			bestPrio = p
			best = GWDecision{Hit: true, Action: e.Action, EntryID: e.ID, EntryName: e.Name, Layer: layer, ShowInList: e.ShowInList}
		}
	}

	// 「仅允许」是最高优先级（仅允许 > 绕行 > 屏蔽 > 挂起）：只要命中了一条
	// 「仅允许」，其它更低优先级的命中（哪怕排在前面）都必须让路 —— 直接放行、不干预。
	// ⚠ 这一步必须放在「未命中折算绕行」之前：否则同一条流量上同时配了「仅允许」
	// 与「绕行」时，会先被绕行条目抢先（那正是本函数第一版写错的地方，
	// 由 TestGateway_PriorityAllowBeatsBypassBeatsBlockBeatsSuspend 抓出）。
	if allowHit {
		return GWDecision{}
	}
	// 「仅允许」的未命中 → 绕行（官方文档：非匹配的流量将执行绕行策略，**不是**屏蔽）。
	if allowEntries > 0 && !best.Hit {
		return GWDecision{Hit: true, Action: GWAllow, Layer: layer, Bypass: true}
	}
	if !best.Hit {
		return GWDecision{}
	}
	switch best.Action {
	case GWBypass:
		best.Bypass = true
	case GWBlock:
		best.Block = true
	case GWBlockIn:
		best.BlockIn = true
	case GWSuspend:
		best.Suspend = true
	case GWSuspendIn:
		best.SuspendIn = true
	}
	return best
}

// GatewayL4Decision 在 CONNECT 阶段判定（域名 / IP 规则，不含应用归属）。
// 返回的 Bypass ⇒ 调用方走 blindTunnel（不解密、不上屏）；Block ⇒ 回 403。
func (s *Server) GatewayL4Decision(host string) GWDecision {
	return s.gwDecide(GWLayerL4, host, "", "", nil, false)
}

// GatewayL4DecisionForClient 在 CONNECT / 明文入口 / SOCKS 阶段按「目标 + 发起应用」判定 L4 网关规则。
func (s *Server) GatewayL4DecisionForClient(host, appName, appPkg string) GWDecision {
	return s.gwDecide(GWLayerL4, host, appName, appPkg, nil, false)
}

// GatewayL7Decision 在拿到解密后的请求时判定。
// isWS 由调用方给出（此刻 101 还没发生，只能按 Upgrade 头预判）。
func (s *Server) GatewayL7Decision(f *Flow, isWS bool) GWDecision {
	if f == nil {
		return GWDecision{}
	}
	return s.gwDecide(GWLayerL7, f.Host, f.AppName, f.AppPackage, f, isWS)
}

// gatewayL4HostPatterns 把网关 L4 的「屏蔽」「仅允许」条目编译成 host 模式列表，
// 交给既有的闸门执行层（gate.go）使用。
//
// 为什么要「编译进老闸门」而不是另写一套判定：proxy.go 里有 5 处 ShouldBlockHost(Ex) 调用点
// （明文 HTTP / CONNECT / 明文隧道 / 解密后请求 / h2），它们各自还带着「命中留痕」「403 在 200 之前」
// 这些已经调好的细节。把 L4 规则编译进同一个快照，这 5 处的行为语义**一处都不用动**。
//
// 在 GatewayL7Decision 里判定。规则里的通配（`*github.com*`）由 hostPatternMatch 支持。
func (s *Server) gatewayL4HostPatterns() (block, allow []string) {
	c := s.GatewayConfig()
	if c == nil || !c.Enabled {
		return nil, nil
	}
	for i := range c.Entries {
		e := &c.Entries[i]
		if !e.Enabled || len(e.Rules) == 0 || strings.ToLower(strings.TrimSpace(e.Layer)) != GWLayerL4 {
			continue
		}
		if e.Action != GWBlock && e.Action != GWAllow {
			continue // 绕行/挂起不在这条路径上（绕行在 handleConnect 走盲转发）
		}
		rt := strings.ToLower(strings.TrimSpace(e.RuleType))
		if rt != GWRuleDomain && rt != GWRuleIP {
			continue
		}
		for _, r := range e.Rules {
			if !r.Enabled || strings.TrimSpace(r.URL) == "" {
				continue
			}
			if e.Action == GWBlock {
				block = append(block, r.URL)
			} else {
				allow = append(allow, r.URL)
			}
		}
	}
	return block, allow
}

// MigrateLegacyHostAccess 把老的「拦截名单 / 放行名单」一次性搬进网关。
//
// 拦截名单 → 一条 L4 条目 {action:屏蔽, ruleType:域名, rules:[...]}
// 放行名单 → 一条 L4 条目 {action:仅允许, ruleType:域名, rules:[...]}
//
// 迁移后老名单**不再单独生效**（判定统一走网关），但两条条目可以被用户自由编辑/删除。
//
// 返回 (新增条目数, 是否真的做了迁移)。
func (s *Server) MigrateLegacyHostAccess(blockSpec, allowSpec string) (int, bool) {
	blockSpec, allowSpec = strings.TrimSpace(blockSpec), strings.TrimSpace(allowSpec)
	c := s.GatewayConfig()
	// 两张名单都空：只要之前迁移过，就要**把迁移出来的条目删掉**（用户在设置页清空了名单）。
	// 没迁移过就直接返回 —— 否则每次启动（设置页没有名单时）都会去翻一遍配置。
	if blockSpec == "" && allowSpec == "" && !c.Migrated {
		return 0, false
	}
	split := func(spec string) []GatewayRule {
		var out []GatewayRule
		for _, p := range strings.FieldsFunc(spec, func(r rune) bool {
			return r == ',' || r == '\n' || r == ';' || r == ' ' || r == '\t' || r == '\r'
		}) {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, GatewayRule{URL: p, Wildcard: true, Enabled: true})
			}
		}
		return out
	}
	cp := *c
	cp.Entries = append([]GatewayEntry{}, c.Entries...)
	cp.Folders = append([]string{}, c.Folders...)
	added := 0
	upsert := func(from, name, action, spec string) {
		rs := split(spec)
		for i := range cp.Entries {
			if cp.Entries[i].MigratedFrom != from {
				continue
			}
			// 已有迁移条目 ⇒ **写回**（用户改名单要立刻生效，不能只迁一次）
			if len(rs) == 0 {
				cp.Entries = append(cp.Entries[:i], cp.Entries[i+1:]...)
			} else {
				cp.Entries[i].Rules = rs
				cp.Entries[i].Enabled = true
			}
			return
		}
		if len(rs) == 0 {
			return
		}
		cp.Entries = append(cp.Entries, GatewayEntry{
			ID: newGatewayID(), Name: name, Layer: GWLayerL4,
			Action: action, RuleType: GWRuleDomain, Rules: rs, Enabled: true,
			MigratedFrom: from,
		})
		added++
	}
	upsert("block", "拦截名单（网关 L4）", GWBlock, blockSpec)
	upsert("allow", "放行名单（网关 L4）", GWAllow, allowSpec)
	if added == 0 && c.Migrated {
		// 只是改名单：仍要落盘
		cp.Migrated = true
		s.SetGatewayConfig(&cp)
		return 0, true
	}
	if added == 0 {
		return 0, false
	}
	cp.Migrated = true
	// 迁移出的是「网关条目」，总开关必须打开才有意义 —— 但不擅自替用户改总开关：
	// 老名单本来就在生效，迁移后若总开关是关的，用户会以为"名单失效了"。
	if !cp.Enabled {
		cp.Enabled = true
	}
	s.SetGatewayConfig(&cp)
	return added, true
}

// {"gateways":[{"id","name","action":{"type","layer","ruleType","rules":[{method,url,wildcard,isEnabled}]},"isEnabled"}],"isEnabled"}
//
// 整数枚举映射 —— ⚠ 只有前三个是**实测**锚点（用户机器上只存在「绕行 + 域名」这一种组合），
// 其余按官方文档的枚举顺序排列推出，**未经证实**。全部集中在这里，便于日后一处修正。
//
// layer : 0 = L4（网络层） 1 = L7（应用层，实测）
// type : 0 = 仅允许 1 = 绕行（实测） 2 = 屏蔽 3 = 屏蔽（入） 4 = 挂起 5 = 挂起（入）
// ruleType : 1 = IP/CIDR 2 = 域名（实测） 3 = HTTP 4 = WebSocket
var (
	compatLayerToGW = map[int]string{0: GWLayerL4, 1: GWLayerL7}
	gwLayerToCompat = map[string]int{GWLayerL4: 0, GWLayerL7: 1}

	compatTypeToGW = map[int]string{
		0: GWAllow, 1: GWBypass, 2: GWBlock, 3: GWBlockIn, 4: GWSuspend, 5: GWSuspendIn,
	}
	gwTypeToCompat = map[string]int{
		GWAllow: 0, GWBypass: 1, GWBlock: 2, GWBlockIn: 3, GWSuspend: 4, GWSuspendIn: 5,
	}

	compatRuleTypeToGW = map[int]string{
		1: GWRuleIP, 2: GWRuleDomain, 3: GWRuleHTTP, 4: GWRuleWS, 5: GWRuleApp,
	}
	gwRuleTypeToCompat = map[string]int{
		GWRuleIP: 1, GWRuleDomain: 2, GWRuleHTTP: 3, GWRuleWS: 4, GWRuleApp: 5,
	}
)

type compatGatewayDoc struct {
	Gateways []compatGatewayEntry `json:"gateways"`
	Enabled  bool                 `json:"isEnabled"`
}

type compatGatewayEntry struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Action  compatGWAction `json:"action"`
	Enabled bool           `json:"isEnabled"`
}

type compatGWAction struct {
	Type     int                 `json:"type"`
	Layer    int                 `json:"layer"`
	RuleType int                 `json:"ruleType"`
	Rules    []compatGatewayRule `json:"rules"`
}

type compatGatewayRule struct {
	Method   string `json:"method"`
	URL      string `json:"url"`
	Wildcard bool   `json:"wildcard"`
	Enabled  bool   `json:"isEnabled"`
}

// 见 SPEC/ref §12
// 所以文件夹分组只存在于本工具自己的导出里（/api/gateway/export?native=1）。
func (s *Server) GatewayExportCompat() ([]byte, error) {
	c := s.GatewayConfig()
	out := compatGatewayDoc{Enabled: c.Enabled, Gateways: []compatGatewayEntry{}}
	for _, e := range c.Entries {
		ruleType := e.RuleType
		if e.Layer == GWLayerL4 && (ruleType == GWRuleHTTP || ruleType == GWRuleWS) {
			ruleType = GWRuleDomain
		}
		act := compatGWAction{
			Type:     gwTypeToCompat[e.Action],
			Layer:    gwLayerToCompat[e.Layer],
			RuleType: gwRuleTypeToCompat[ruleType],
		}
		for _, r := range e.Rules {
			act.Rules = append(act.Rules, compatGatewayRule{
				Method: r.Method, URL: r.URL, Wildcard: r.Wildcard, Enabled: r.Enabled,
			})
		}
		if act.Rules == nil {
			act.Rules = []compatGatewayRule{}
		}
		out.Gateways = append(out.Gateways, compatGatewayEntry{
			ID: e.ID, Name: e.Name, Action: act, Enabled: e.Enabled,
		})
	}
	return json.MarshalIndent(out, "", "  ")
}

// 见 SPEC/ref §12
func (s *Server) GatewayImportCompat(data []byte) (added int, err error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return 0, fmt.Errorf("内容为空")
	}
	var doc compatGatewayDoc
	if err := json.Unmarshal(data, &doc); err == nil && doc.Gateways != nil {
		entries := make([]GatewayEntry, 0, len(doc.Gateways))
		for i, g := range doc.Gateways {
			layer, ok := compatLayerToGW[g.Action.Layer]
			if !ok {
				layer = GWLayerL7
			}
			action, ok := compatTypeToGW[g.Action.Type]
			if !ok {
				action = GWBypass
			}
			ruleType, ok := compatRuleTypeToGW[g.Action.RuleType]
			if !ok {
				ruleType = GWRuleDomain
			}
			if layer == GWLayerL4 && (ruleType == GWRuleHTTP || ruleType == GWRuleWS) {
				ruleType = GWRuleDomain
			}
			name := g.Name
			if name == "" {
				name = fmt.Sprintf("导入规则 %d", i+1)
			}
			e := GatewayEntry{ID: g.ID, Name: name, Layer: layer, Action: action, RuleType: ruleType, Enabled: g.Enabled}
			for _, r := range g.Action.Rules {
				e.Rules = append(e.Rules, GatewayRule{Method: r.Method, URL: r.URL, Wildcard: r.Wildcard, Enabled: r.Enabled})
			}
			entries = append(entries, e)
		}
		return s.gatewayAppend(entries, nil, doc.Enabled), nil
	}
	// 再按本工具自己的形状试（导出过的文件再导回来）
	var cfg GatewayConfig
	if err := json.Unmarshal(data, &cfg); err == nil && cfg.Entries != nil {
		return s.gatewayAppend(cfg.Entries, cfg.Folders, cfg.Enabled), nil
	}
	return 0, fmt.Errorf("无法识别的内容（既不是 外部工具 的 capture_gateway，也不是本工具的导出）")
}

// gatewayAppend 把导入的条目并入现有配置，并**补全缺失字段**（导入的数据可能不完整）。
func (s *Server) gatewayAppend(entries []GatewayEntry, folders []string, enableMaster bool) int {
	c := s.GatewayConfig()
	cp := *c
	cp.Folders = append([]string{}, c.Folders...)
	cp.Entries = append([]GatewayEntry{}, c.Entries...)
	// 文件夹也要并进来：空格名丢掉、同名去重（保序，不排序 —— 文件夹顺序就是列表顺序）。
	// 另外条目引用了没声明的文件夹时**补进列表**：否则导入进来的条目会静默掉到根目录，
	// 用户只会看到「分组丢了」而不知道为什么。
	folderSeen := map[string]bool{}
	for _, f := range cp.Folders {
		folderSeen[f] = true
	}
	addFolder := func(f string) {
		if f = strings.TrimSpace(f); f != "" && !folderSeen[f] {
			cp.Folders = append(cp.Folders, f)
			folderSeen[f] = true
		}
	}
	for _, e := range entries {
		addFolder(e.Folder)
	}
	for _, f := range folders {
		addFolder(f)
	}
	seen := map[string]bool{}
	for _, e := range cp.Entries {
		seen[e.ID] = true
	}
	added := 0
	for _, e := range entries {
		if e.ID == "" || seen[e.ID] {
			e.ID = newGatewayID()
		}
		seen[e.ID] = true
		if e.Layer != GWLayerL4 {
			e.Layer = GWLayerL7
		}
		if _, ok := gwPriority[e.Action]; !ok {
			e.Action = GWBypass
		}
		switch e.RuleType {
		case GWRuleDomain, GWRuleIP, GWRuleHTTP, GWRuleWS, GWRuleApp:
		default:
			e.RuleType = GWRuleDomain
		}
		if e.Rules == nil {
			e.Rules = []GatewayRule{}
		}
		cp.Entries = append(cp.Entries, e)
		added++
	}
	if enableMaster {
		cp.Enabled = true
	}
	s.SetGatewayConfig(&cp)
	return added
}

// newGatewayID 生成网关条目的 id。只在导入的数据缺 id 时用到 ——
// 界面新建的条目 id 由前端生成（与断点/重写同款）。
func newGatewayID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("gw-%d", time.Now().UnixNano())
	}
	return "gw-" + hex.EncodeToString(b[:])
}

// gwIsUnused 仅用于测试：报告一个配置里有没有实际生效的条目。
func (c *GatewayConfig) gwIsUnused() bool {
	return !c.Enabled || len(c.Entries) == 0
}
