package proxy

// AI 独立配置
//
// 语义（用户定板）：
// - MCP 窗口里可以勾选若干功能（重写 / 网关 / 断点 / 限速 / 镜像 / 脚本）。
// - 勾选的功能，AI 的改动写进**本文件管理的独立存储**，且只作用于「AI 来源」的请求
// （Origin = ai-local：AI 自己发的；ai-driven：AI 操控设备期间的流量）。
// - 未勾选的功能，AI 的改动仍写进用户自己的存储、全局生效 —— 靠「来源标记」提醒。
// - 主开关（Enabled）关闭 = 独立配置整体不生效，回到历史行为。
// - 用户的总开关（重写/网关/断点/限速/镜像/脚本各自的 Enabled）永远最高：
// 总开关关闭时，AI 独立规则也一律不生效（各匹配入口自己判，见 applyRequestRules 等）。
//
// 为什么独立存储而不是给用户规则加字段：
// ① AI 的规则不能污染用户的列表，也不能被用户误删/误改；
// ② 关闭开关要能「整体停用但保留」，独立文件天然满足；
// ③ 清单可一键清空，不用在用户规则里按来源筛选。
//
// 匹配顺序：用户规则先跑，AI 规则后跑（可覆盖），与用户定板一致。

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 功能键（与 MCP 工具、前端列表中英对照表共用同一套字符串）。
const (
	AIFeatureRewrite    = "rewrite"
	AIFeatureGateway    = "gateway"
	AIFeatureBreakpoint = "breakpoint"
	AIFeatureThrottle   = "throttle"
	AIFeatureMirror     = "mirror"
	AIFeatureScript     = "script"
)

// AIFeatures 是全部可独立配置的功能（顺序即界面展示顺序）。
var AIFeatures = []string{
	AIFeatureRewrite, AIFeatureGateway, AIFeatureBreakpoint,
	AIFeatureThrottle, AIFeatureMirror, AIFeatureScript,
}

// 流量来源（Flow.Origin）。空串 = 用户自己的流量（历史数据不带该字段，保持兼容）。
const (
	AIOriginLocal  = "ai-local"  // AI 自己发出的请求（replay 等）
	AIOriginDriven = "ai-driven" // AI 操控设备期间产生的流量（AI 调试端口 / 调试会话）
)

// AIScoped 是一条绑定了作用域的 AI 规则。
//
// DeviceID 为空 = 不限制设备（只按来源过滤）；非空 = 只对这台设备生效。
// Rule 内嵌原类型，序列化后与用户规则同形，便于复用同一套校验与匹配。
type AIScoped[T any] struct {
	ID       string    `json:"id"`
	DeviceID string    `json:"deviceId,omitempty"`
	AddedAt  time.Time `json:"addedAt"`
	Rule     T         `json:"rule"`
}

// AIConfig 对应 certs/ai_rules.json。
type AIConfig struct {
	Enabled    bool                         `json:"enabled"`
	Features   map[string]bool              `json:"features"`
	Rewrite    []AIScoped[*Rule]            `json:"rewrite,omitempty"`
	Gateway    []AIScoped[*GatewayEntry]    `json:"gateway,omitempty"`
	Breakpoint []AIScoped[*Breakpoint]      `json:"breakpoint,omitempty"`
	Throttle   []AIScoped[*ThrottleProfile] `json:"throttle,omitempty"`
	Mirror     []AIScoped[*ExtRule]         `json:"mirror,omitempty"`
	Script     []AIScoped[*ExtRule]         `json:"script,omitempty"`
}

func (c *AIConfig) normalize() {
	if c.Features == nil {
		c.Features = map[string]bool{}
	}
}

func (c *AIConfig) featureOn(f string) bool {
	if c == nil || !c.Enabled {
		return false
	}
	return c.Features[f]
}

// aiStore 存 *AIConfig 的只读快照；写入一律换整份（aiMu 保护读-改-写）。

// AIConfig 返回当前 AI 独立配置的快照（不会被原地修改）。
func (s *Server) AIConfig() *AIConfig {
	if v, ok := s.aiStore.Load().(*AIConfig); ok && v != nil {
		return v
	}
	return &AIConfig{Features: map[string]bool{}}
}

// AIEnabled 返回主开关状态。
func (s *Server) AIEnabled() bool { return s.AIConfig().Enabled }

// AIFeatureOn 返回某功能是否被勾选（同时要求主开关打开）。
func (s *Server) AIFeatureOn(f string) bool { return s.AIConfig().featureOn(f) }

// SetAIConfig 整份替换：内存快照 + 落盘。
func (s *Server) SetAIConfig(c *AIConfig) {
	if c == nil {
		c = &AIConfig{}
	}
	c.normalize()
	s.aiStore.Store(c)
	s.persistAIConfig(c)
}

// mutateAI 在锁内做读-改-写，保证并发调用（多个 MCP 客户端）不丢更新。
func (s *Server) mutateAI(fn func(*AIConfig)) *AIConfig {
	s.aiMu.Lock()
	defer s.aiMu.Unlock()
	cur := s.AIConfig()
	cp := *cur
	// 深拷贝切片：下面会 append / 改元素，浅拷贝会让新快照与旧快照共享底层数组，
	// 读者（每条请求的匹配路径）可能看到并发写入 ⇒ 数据竞争。
	cp.Rewrite = append([]AIScoped[*Rule](nil), cp.Rewrite...)
	cp.Gateway = append([]AIScoped[*GatewayEntry](nil), cp.Gateway...)
	cp.Breakpoint = append([]AIScoped[*Breakpoint](nil), cp.Breakpoint...)
	cp.Throttle = append([]AIScoped[*ThrottleProfile](nil), cp.Throttle...)
	cp.Mirror = append([]AIScoped[*ExtRule](nil), cp.Mirror...)
	cp.Script = append([]AIScoped[*ExtRule](nil), cp.Script...)
	if cp.Features != nil {
		f := make(map[string]bool, len(cp.Features))
		for k, v := range cp.Features {
			f[k] = v
		}
		cp.Features = f
	}
	fn(&cp)
	cp.normalize()
	s.aiStore.Store(&cp)
	s.persistAIConfig(&cp)
	return &cp
}

func (s *Server) aiIndependentPath() string {
	if v, ok := s.aiPathOverride.Load().(string); ok && v != "" {
		return v
	}
	if s.certMgr == nil {
		return "ai_rules.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "ai_rules.json"
	}
	return filepath.Join(dir, "ai_rules.json")
}

func (s *Server) persistAIConfig(c *AIConfig) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		log.Printf("ai_rules 序列化失败: %v", err)
		return
	}
	writeJSONAtomic(s.aiIndependentPath(), data)
}

// LoadAIConfig 启动时载入。文件不存在 ⇒ 全空（主开关关闭，行为与历史一致）。
func (s *Server) LoadAIConfig() *AIConfig {
	c := &AIConfig{Features: map[string]bool{}}
	data, err := os.ReadFile(s.aiIndependentPath())
	if err == nil {
		if e := json.Unmarshal(data, c); e != nil {
			log.Printf("ai_rules 解析失败，按空配置处理: %v", e)
			c = &AIConfig{Features: map[string]bool{}}
		}
	} else if !os.IsNotExist(err) {
		log.Printf("ai_rules 读取失败，按空配置处理: %v", err)
	}
	c.normalize()
	s.aiStore.Store(c)
	return c
}

// ---- 作用域判定 ----

// aiOriginOK 判断这条流量是否属于「AI 来源」。
// AI 独立规则**只**作用于 AI 来源，用户真实流量一条都不碰（用户定板）。
func aiOriginOK(f *Flow) bool {
	if f == nil {
		return false
	}
	return f.Origin == AIOriginLocal || f.Origin == AIOriginDriven
}

// aiScopeOK 判断「功能 + 设备 + 来源」三重条件是否同时满足。
func (s *Server) aiScopeOK(feature, deviceID string, f *Flow) bool {
	if !s.AIFeatureOn(feature) || !aiOriginOK(f) {
		return false
	}
	if deviceID == "" {
		return true
	}
	return s.DeviceIDOfIP(f.ClientIP) == deviceID
}

// ---- 读：按功能取作用域内的规则 ----

func (s *Server) aiRewriteRules(f *Flow) []*Rule {
	// 用户的总开关（「启用重写」）永远最高：关闭时 AI 独立规则也不生效。
	if !s.RewriteEnabled() {
		return nil
	}
	var out []*Rule
	for _, it := range s.AIConfig().Rewrite {
		if it.Rule == nil {
			continue
		}
		if s.aiScopeOK(AIFeatureRewrite, it.DeviceID, f) {
			out = append(out, it.Rule)
		}
	}
	return out
}

// rulesForFlow 返回「本请求实际参与重写匹配的规则」：用户规则在前，AI 独立规则在后。
// 只在 AI 功能确实生效时才拼一份新切片（关闭时返回原快照，零额外分配）。
func (s *Server) rulesForFlow(f *Flow) []*Rule {
	if f != nil && f.Hidden {
		return nil
	}
	// 来源必须在任何规则求值之前定下来（AI 独立规则只看 AI 来源）。
	s.ensureOrigin(f)
	base := s.snapshotRules()
	ai := s.aiRewriteRules(f)
	if len(ai) == 0 {
		return base
	}
	out := make([]*Rule, 0, len(base)+len(ai))
	out = append(out, base...)
	out = append(out, ai...)
	return out
}

// isAIRewriteRuleID 判断某条规则是否来自 AI 独立配置（打来源标记用）。
func (s *Server) isAIRewriteRuleID(id string) bool {
	for _, it := range s.AIConfig().Rewrite {
		if it.ID == id {
			return true
		}
	}
	return false
}

func (s *Server) aiGatewayEntries(f *Flow) []GatewayEntry {
	var out []GatewayEntry
	for _, it := range s.AIConfig().Gateway {
		if it.Rule == nil {
			continue
		}
		if s.aiScopeOK(AIFeatureGateway, it.DeviceID, f) {
			out = append(out, *it.Rule)
		}
	}
	return out
}

func (s *Server) aiBreakpoints(f *Flow) []*Breakpoint {
	var out []*Breakpoint
	for _, it := range s.AIConfig().Breakpoint {
		if it.Rule == nil {
			continue
		}
		if s.aiScopeOK(AIFeatureBreakpoint, it.DeviceID, f) {
			out = append(out, it.Rule)
		}
	}
	return out
}

func (s *Server) aiExtRules(kind string, f *Flow) []*ExtRule {
	feat := AIFeatureMirror
	if kind == ExtKindScript {
		feat = AIFeatureScript
	}
	// 用户的总开关永远最高：镜像/脚本各自的总开关关掉时，AI 独立规则也不生效。
	cfgExt := s.ExtConfig()
	if cfgExt == nil {
		return nil
	}
	if kind == ExtKindScript && !cfgExt.ScriptEnabled {
		return nil
	}
	if kind == ExtKindMirror && !cfgExt.MirrorEnabled {
		return nil
	}
	cfg := s.AIConfig()
	var list []AIScoped[*ExtRule]
	if kind == ExtKindScript {
		list = cfg.Script
	} else {
		list = cfg.Mirror
	}
	var out []*ExtRule
	for _, it := range list {
		if it.Rule == nil || it.Rule.Kind != kind || !it.Rule.Enabled {
			continue
		}
		if s.aiScopeOK(feat, it.DeviceID, f) {
			out = append(out, it.Rule)
		}
	}
	return out
}

// aiThrottleFor 返回该请求命中的 AI 独立限速（只对 AI 来源生效）。
// host 参与筛选：同设备可能配了多条不同 Host 的 AI 限速，取第一条真正命中的；
// 都不命中返回 nil，由调用方回落到用户当前生效的限速（不能把用户限速吞掉）。
func (s *Server) aiThrottleFor(f *Flow, host string) *ThrottleProfile {
	rule, _ := s.aiThrottleScopedFor(f, host)
	return rule
}

// aiThrottleScopedFor 同时返回命中规则及是否绑定了指定设备（DeviceID != ""），
// 供连接池隔离判断使用，避免 AI 按设备限速与普通设备连接串用。
func (s *Server) aiThrottleScopedFor(f *Flow, host string) (*ThrottleProfile, bool) {
	if f == nil || !s.AIFeatureOn(AIFeatureThrottle) || !aiOriginOK(f) {
		return nil, false
	}
	cfg := s.ThrottleConfig()
	if cfg == nil || !cfg.Enabled {
		return nil, false
	}
	deviceID := s.DeviceIDOfIP(f.ClientIP)
	for _, it := range s.AIConfig().Throttle {
		if it.Rule == nil {
			continue
		}
		if it.DeviceID != "" && it.DeviceID != deviceID {
			continue
		}
		if !throttleRuleMatches(it.Rule, f, host) {
			continue
		}
		return it.Rule, it.DeviceID != ""
	}
	return nil, false
}

// ---- 写：新增 / 列出 / 删除 ----

// AddAIRule 追加一条 AI 独立规则（按功能）并分配 id。
func (s *Server) AddAIRule(feature, deviceID string, rule any) string {
	id := "ai-" + feature + "-" + time.Now().Format("20060102150405.000000")
	id = strings.ReplaceAll(id, ".", "")
	now := time.Now()
	s.mutateAI(func(c *AIConfig) {
		switch feature {
		case AIFeatureRewrite:
			if r, ok := rule.(*Rule); ok && r != nil {
				if r.ID == "" {
					r.ID = id
				}
				c.Rewrite = append(c.Rewrite, AIScoped[*Rule]{ID: r.ID, DeviceID: deviceID, AddedAt: now, Rule: r})
				return
			}
		case AIFeatureGateway:
			if r, ok := rule.(*GatewayEntry); ok && r != nil {
				if r.ID == "" {
					r.ID = id
				}
				c.Gateway = append(c.Gateway, AIScoped[*GatewayEntry]{ID: r.ID, DeviceID: deviceID, AddedAt: now, Rule: r})
				return
			}
		case AIFeatureBreakpoint:
			if r, ok := rule.(*Breakpoint); ok && r != nil {
				if r.ID == "" {
					r.ID = id
				}
				c.Breakpoint = append(c.Breakpoint, AIScoped[*Breakpoint]{ID: r.ID, DeviceID: deviceID, AddedAt: now, Rule: r})
				return
			}
		case AIFeatureMirror, AIFeatureScript:
			if r, ok := rule.(*ExtRule); ok && r != nil {
				if r.ID == "" {
					r.ID = id
				}
				item := AIScoped[*ExtRule]{ID: r.ID, DeviceID: deviceID, AddedAt: now, Rule: r}
				if feature == AIFeatureScript {
					c.Script = append(c.Script, item)
				} else {
					c.Mirror = append(c.Mirror, item)
				}
				return
			}
		case AIFeatureThrottle:
			if r, ok := rule.(*ThrottleProfile); ok && r != nil {
				if r.ID == "" {
					r.ID = id
				}
				c.Throttle = append(c.Throttle, AIScoped[*ThrottleProfile]{ID: r.ID, DeviceID: deviceID, AddedAt: now, Rule: r})
				return
			}
		}
	})
	return id
}

// DeleteAIRule 删除某功能下 id 匹配的规则；返回是否删到。
func (s *Server) DeleteAIRule(feature, id string) bool {
	found := false
	s.mutateAI(func(c *AIConfig) {
		switch feature {
		case AIFeatureRewrite:
			c.Rewrite, found = delScoped(c.Rewrite, id)
		case AIFeatureGateway:
			c.Gateway, found = delScoped(c.Gateway, id)
		case AIFeatureBreakpoint:
			c.Breakpoint, found = delScoped(c.Breakpoint, id)
		case AIFeatureMirror:
			c.Mirror, found = delScoped(c.Mirror, id)
		case AIFeatureScript:
			c.Script, found = delScoped(c.Script, id)
		case AIFeatureThrottle:
			c.Throttle, found = delScoped(c.Throttle, id)
		}
	})
	return found
}

func delScoped[T any](list []AIScoped[T], id string) ([]AIScoped[T], bool) {
	out := make([]AIScoped[T], 0, len(list))
	found := false
	for _, it := range list {
		if it.ID == id {
			found = true
			continue
		}
		out = append(out, it)
	}
	return out, found
}

// ClearAIRules 清空某个功能（feature 为空 = 全部）的 AI 规则。
func (s *Server) ClearAIRules(feature string) int {
	n := 0
	s.mutateAI(func(c *AIConfig) {
		if feature == "" || feature == AIFeatureRewrite {
			n += len(c.Rewrite)
			c.Rewrite = nil
		}
		if feature == "" || feature == AIFeatureGateway {
			n += len(c.Gateway)
			c.Gateway = nil
		}
		if feature == "" || feature == AIFeatureBreakpoint {
			n += len(c.Breakpoint)
			c.Breakpoint = nil
		}
		if feature == "" || feature == AIFeatureMirror {
			n += len(c.Mirror)
			c.Mirror = nil
		}
		if feature == "" || feature == AIFeatureScript {
			n += len(c.Script)
			c.Script = nil
		}
		if feature == "" || feature == AIFeatureThrottle {
			n += len(c.Throttle)
			c.Throttle = nil
		}
	})
	if feature == "" {
		s.ClearAIChanges()
	}
	return n
}

// AIRuleCounts 返回各功能当前的 AI 规则条数（MCP 窗口展示）。
func (s *Server) AIRuleCounts() map[string]int {
	c := s.AIConfig()
	return map[string]int{
		AIFeatureRewrite:    len(c.Rewrite),
		AIFeatureGateway:    len(c.Gateway),
		AIFeatureBreakpoint: len(c.Breakpoint),
		AIFeatureThrottle:   len(c.Throttle),
		AIFeatureMirror:     len(c.Mirror),
		AIFeatureScript:     len(c.Script),
	}
}

// SetAIFeature 勾选/取消某功能。
func (s *Server) SetAIFeature(feature string, on bool) {
	s.mutateAI(func(c *AIConfig) { c.Features[feature] = on })
}

// AIGetRule 返回某条 AI 独立规则的副本（供 update 做「合并」而不是整条替换）。
func (s *Server) AIGetRule(feature, id string) (any, bool) {
	c := s.AIConfig()
	switch feature {
	case AIFeatureRewrite:
		for _, it := range c.Rewrite {
			if it.ID == id && it.Rule != nil {
				cp := *it.Rule
				return &cp, true
			}
		}
	case AIFeatureGateway:
		for _, it := range c.Gateway {
			if it.ID == id && it.Rule != nil {
				cp := *it.Rule
				return &cp, true
			}
		}
	case AIFeatureBreakpoint:
		for _, it := range c.Breakpoint {
			if it.ID == id && it.Rule != nil {
				cp := *it.Rule
				return &cp, true
			}
		}
	case AIFeatureThrottle:
		for _, it := range c.Throttle {
			if it.ID == id && it.Rule != nil {
				cp := *it.Rule
				return &cp, true
			}
		}
	case AIFeatureMirror:
		for _, it := range c.Mirror {
			if it.ID == id && it.Rule != nil {
				cp := *it.Rule
				return &cp, true
			}
		}
	case AIFeatureScript:
		for _, it := range c.Script {
			if it.ID == id && it.Rule != nil {
				cp := *it.Rule
				return &cp, true
			}
		}
	}
	return nil, false
}

// AIFindRule 找一条 AI 独立规则的设备 id（update 时沿用原设备用）。
func (s *Server) AIFindRule(feature, id string) (string, bool) {
	c := s.AIConfig()
	switch feature {
	case AIFeatureRewrite:
		for _, it := range c.Rewrite {
			if it.ID == id {
				return it.DeviceID, true
			}
		}
	case AIFeatureGateway:
		for _, it := range c.Gateway {
			if it.ID == id {
				return it.DeviceID, true
			}
		}
	case AIFeatureBreakpoint:
		for _, it := range c.Breakpoint {
			if it.ID == id {
				return it.DeviceID, true
			}
		}
	case AIFeatureThrottle:
		for _, it := range c.Throttle {
			if it.ID == id {
				return it.DeviceID, true
			}
		}
	case AIFeatureMirror:
		for _, it := range c.Mirror {
			if it.ID == id {
				return it.DeviceID, true
			}
		}
	case AIFeatureScript:
		for _, it := range c.Script {
			if it.ID == id {
				return it.DeviceID, true
			}
		}
	}
	return "", false
}

// SetAIEnabled 主开关。
func (s *Server) SetAIEnabled(on bool) {
	s.mutateAI(func(c *AIConfig) { c.Enabled = on })
}

// AIDeviceIDs 返回所有被 AI 规则绑定的设备 id（去重，供界面展示）。
func (s *Server) AIDeviceIDs() map[string]int {
	out := map[string]int{}
	c := s.AIConfig()
	add := func(ids []string) {
		for _, id := range ids {
			if id != "" {
				out[id]++
			}
		}
	}
	var rw, gw, bp, th, mi, sc []string
	for _, it := range c.Rewrite {
		rw = append(rw, it.DeviceID)
	}
	for _, it := range c.Gateway {
		gw = append(gw, it.DeviceID)
	}
	for _, it := range c.Breakpoint {
		bp = append(bp, it.DeviceID)
	}
	for _, it := range c.Throttle {
		th = append(th, it.DeviceID)
	}
	for _, it := range c.Mirror {
		mi = append(mi, it.DeviceID)
	}
	for _, it := range c.Script {
		sc = append(sc, it.DeviceID)
	}
	add(rw)
	add(gw)
	add(bp)
	add(th)
	add(mi)
	add(sc)
	return out
}
