package proxy

import (
	"fmt"
	"strings"
)

// SSLProxyingMode 定义 SSL 代理（解密）策略的两种模式。
//
// include：**只解密** rules 命中的域名（其余绕行）
// exclude：**绕行** rules 命中的域名（其余解密）
type SSLProxyingMode string

const (
	SSLModeInclude SSLProxyingMode = "include"
	SSLModeExclude SSLProxyingMode = "exclude"
)

// SSLProxyingProfile 定义一套 SSL 解密策略配置：
//
// {"id","name","rules":["*"],"mode":"include","silent":false}
//
// 说明：
// - 「全部拦截」内置配置为 `qing-internal-include-all`（mode=include, rules=["*"]）
// - 「全部绕行」内置配置为 `qing-internal-exclude-all`（mode=exclude, rules=["*"]）
// - `silent=true` 表示「绕行流量不进列表」
type SSLProxyingProfile struct {
	ID     string          `json:"id"`
	Name   string          `json:"name"`
	Rules  []string        `json:"rules"`
	Mode   SSLProxyingMode `json:"mode"`
	Silent bool            `json:"silent"`
	// Internal 标记内置 profile（「全部拦截」「全部绕行」），UI 中不允许改名或删除。
	Internal bool `json:"internal,omitempty"`
}

// SSLProxyingConfig 是 SSL 解密的总配置（{profiles, index, isEnabled}）。
type SSLProxyingConfig struct {
	Profiles         []SSLProxyingProfile `json:"profiles"`
	Index            int                  `json:"index"` // -1 表示未选
	IsEnabled        bool                 `json:"isEnabled"`
	AutoBypassOnFail *bool                `json:"autoBypassOnFail,omitempty"`
	// AutoBypassSilentPin 控制是否启用「静默断连检测（疑似证书固定）」：
	// 仅在总开关开启时生效，默认关闭，防止无 TLS 证书告警的预连接或连接池回收触发误伤。
	AutoBypassSilentPin *bool `json:"autoBypassSilentPin,omitempty"`
	// AutoBypassPromoteParent 控制「同父域自动联动」：同一设备同一父域内多个子域被证书拒认时，
	// 是否自动把 *.父域 一起临时绕行。默认关闭 —— 通配符会放大误伤面，必须用户显式开启。
	AutoBypassPromoteParent *bool `json:"autoBypassPromoteParent,omitempty"`
}

// 内置 profile 的固定 id
const (
	SSLInternalIncludeAllID = "qing-internal-include-all"
	SSLInternalExcludeAllID = "qing-internal-exclude-all"
)

// DefaultSSLProxyingConfig 返回默认配置：两个内置 profile + 选中「全部拦截」+ 总开关开。
//
// 为什么默认开：qing 历史上 `autoDecrypt` 默认 true（见 proxy.go 构造），
// 用户预期是「装上就抓 HTTPS」。改成 profile 形状后必须保持这个默认，否则是行为回退。
func DefaultSSLProxyingConfig() SSLProxyingConfig {
	autoBypass := false
	return SSLProxyingConfig{
		Profiles: []SSLProxyingProfile{
			{ID: SSLInternalIncludeAllID, Name: "全部拦截", Rules: []string{"*"},
				Mode: SSLModeInclude, Silent: false, Internal: true},
			{ID: SSLInternalExcludeAllID, Name: "全部绕行", Rules: []string{"*"},
				Mode: SSLModeExclude, Silent: false, Internal: true},
		},
		Index:            0,
		IsEnabled:        true,
		AutoBypassOnFail: &autoBypass,
	}
}

// AutoBypassEnabled 报告是否在 TLS 证书被客户端拒认时自动加入临时绕行表。
// 未设置（nil）视为默认关闭：抓包优先，避免用户无感知丢失明文流量，按需显式开启。
func (c *SSLProxyingConfig) AutoBypassEnabled() bool {
	if c == nil || c.AutoBypassOnFail == nil {
		return false
	}
	return *c.AutoBypassOnFail
}

// AutoBypassSilentPinEnabled 报告是否开启「静默断连检测（疑似证书固定）」子开关。
// 未设置（nil）视为关闭；实际运行时需与总开关同时开启才生效。
func (c *SSLProxyingConfig) AutoBypassSilentPinEnabled() bool {
	if c == nil || c.AutoBypassSilentPin == nil {
		return false
	}
	return *c.AutoBypassSilentPin
}

// AutoBypassPromoteParentEnabled 报告是否允许「同父域多子域联动绕行」。
// 未设置（nil）视为关闭：通配符条目的影响面远大于精确域名，不能默认替用户开启。
func (c *SSLProxyingConfig) AutoBypassPromoteParentEnabled() bool {
	if c == nil || c.AutoBypassPromoteParent == nil {
		return false
	}
	return *c.AutoBypassPromoteParent
}

// ExplicitlyIncluded 报告该域名是否命中了用户自定义「拦截模式」中的显式非通配 * 规则。
// 内置「全部拦截」或通配 "*" 属于全量解密兜底，不算显式指定；用户手写具体域名/子域规则时，
// 应优先遵守显式解密意图，避免被自动绕行静默覆盖。
func (c *SSLProxyingConfig) ExplicitlyIncluded(host string) bool {
	if c == nil || !c.IsEnabled {
		return false
	}
	p := c.Active()
	if p == nil || p.Internal || p.Mode != SSLModeInclude {
		return false
	}
	for _, pat := range p.Rules {
		if strings.TrimSpace(pat) == "*" {
			continue
		}
		if hostPatternMatch(pat, host) {
			return true
		}
	}
	return false
}

// Active 返回当前生效的 profile（index 越界或未选时返回 nil）。
func (c *SSLProxyingConfig) Active() *SSLProxyingProfile {
	if c == nil || c.Index < 0 || c.Index >= len(c.Profiles) {
		return nil
	}
	return &c.Profiles[c.Index]
}

// Validate 检查配置合法性（供「先校验后落地」用）。
func (c *SSLProxyingConfig) Validate() error {
	if c == nil {
		return fmt.Errorf("配置为空")
	}
	if len(c.Profiles) == 0 {
		return fmt.Errorf("至少要有一个 SSL 代理配置")
	}
	if c.Index < -1 || c.Index >= len(c.Profiles) {
		return fmt.Errorf("选中的配置序号 %d 越界（共 %d 个）", c.Index, len(c.Profiles))
	}
	seen := make(map[string]bool, len(c.Profiles))
	for i, p := range c.Profiles {
		if strings.TrimSpace(p.ID) == "" {
			return fmt.Errorf("第 %d 个配置缺少 id", i+1)
		}
		if seen[p.ID] {
			return fmt.Errorf("配置 id 重复：%s", p.ID)
		}
		seen[p.ID] = true
		switch p.Mode {
		case SSLModeInclude, SSLModeExclude:
		default:
			return fmt.Errorf("配置 %q 的 mode 非法：%q（只能是 include / exclude）", p.Name, p.Mode)
		}
	}
	return nil
}

// Decide 判定某个域名是否要解密。
//
// 返回 decrypt=false 表示「绕行（不解密）」。
//
// 匹配语义：
// - 总开关关闭 ⇒ 全部绕行
// - 无生效 profile ⇒ 全部解密（保守，与历史 autoDecrypt=true 一致）
// - mode=include ⇒ 命中 rules 才解密
// - mode=exclude ⇒ 命中 rules 才绕行
// - 空 rules ⇒ include 模式下全部不解密；exclude 模式下全部解密
func (c *SSLProxyingConfig) Decide(host string) bool {
	if c == nil || !c.IsEnabled {
		return false
	}
	p := c.Active()
	if p == nil {
		return true
	}
	hit := matchAnyHostPattern(p.Rules, host)
	if p.Mode == SSLModeInclude {
		return hit
	}
	return !hit // exclude
}

// Silent 报告当前生效 profile 是否要求「绕行流量不进列表」。
func (c *SSLProxyingConfig) Silent() bool {
	p := c.Active()
	if p == nil {
		return false
	}
	return p.Silent
}

// matchAnyHostPattern 用 qing 既有的域名通配匹配（* / ? / CIDR）判断是否命中任意模式。
//
// 复用 policy.go 的 hostPatternMatch（与「跳过解密」列表同一套语义），
// 保证旧配置迁移后行为逐字节不变。
func matchAnyHostPattern(patterns []string, host string) bool {
	for _, pat := range patterns {
		if hostPatternMatch(pat, host) {
			return true
		}
	}
	return false
}
