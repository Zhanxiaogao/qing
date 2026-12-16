package proxy

// 重写规则的总开关与文件夹分组。
//
// 为什么要独立的「总开关」（而不是只看每条规则的启用位）：
// - 逐条开关做不到「一键全停」——想临时对比「有重写 / 无重写」的效果，
// 得一条条关掉再一条条开回来，容易漏；
// - 总开关关闭时所有规则一律不参与匹配（把 rulesCache 置空即可，
// 所有匹配路径都读它），语义与断点的 enabled 一致。
//
// 为什么文件夹单独存一个数组（与 BreakpointStore 同理由）：
// 用户可能先建好文件夹、再往里放规则，也可能把规则全移走而希望文件夹留着；
// 只从规则列表推导的话，空文件夹会凭空消失。
//
// 与断点的关键差异 —— **默认必须是「开」**：
// 断点是 才有的新功能，默认关掉更安全（不打扰用户）；
// 而重写是既有功能，历史用户机器上只有 rules.json、没有 rewrite.json。
// 若这里默认 false，老用户一升级规则就全部静默失效 —— 属于严重回归。
// 所以「配置文件不存在」一律按 Enabled=true 处理，并在 Load 时立即落盘固化。

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

// RewriteConfig 是重写规则的全局配置（对应 config 目录下的 rewrite.json）。
type RewriteConfig struct {
	Enabled bool     `json:"enabled"` // 「启用重写」总开关
	Folders []string `json:"folders"` // 文件夹名列表（含空文件夹）
}

// rewriteFilePath 返回重写配置的持久化路径（与 rules.json 同目录）。
func (s *Server) rewriteFilePath() string {
	if s.certMgr == nil {
		return "rewrite.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "rewrite.json"
	}
	return filepath.Join(dir, "rewrite.json")
}

// RewriteConfig 返回当前重写配置的快照。
// 从未设置过（Store 未写入）时返回「启用 + 无文件夹」，与 loadRewriteConfigLocked 的默认值一致。
func (s *Server) RewriteConfig() *RewriteConfig {
	if v, ok := s.rwStore.Load().(*RewriteConfig); ok && v != nil {
		cp := *v
		if cp.Folders == nil {
			cp.Folders = []string{}
		}
		return &cp
	}
	return &RewriteConfig{Enabled: true, Folders: []string{}}
}

// RewriteEnabled 返回重写总开关状态。未初始化时视为「开」（见文件头说明）。
func (s *Server) RewriteEnabled() bool { return s.RewriteConfig().Enabled }

// SetRewriteConfig 更新重写配置：内存态 + 落盘 + 重建规则快照。
// 重建是必需的 —— 总开关一变，生效的规则集合就整体变了。
func (s *Server) SetRewriteConfig(c *RewriteConfig) {
	if c == nil {
		c = &RewriteConfig{Enabled: true}
	}
	if c.Folders == nil {
		c.Folders = []string{}
	}
	s.rwStore.Store(c)
	s.persistRewrite(c)
	s.rebuildRulesCache()
}

// LoadRewriteConfig 启动时载入重写配置。
// 文件不存在/解析失败 → 视为「启用 + 无文件夹」（保持既有行为，绝不让规则静默失效）。
func (s *Server) LoadRewriteConfig() *RewriteConfig {
	path := s.rewriteFilePath()
	data, err := os.ReadFile(path)
	if err != nil {
		c := &RewriteConfig{Enabled: true, Folders: []string{}}
		s.rwStore.Store(c)
		return c
	}
	var c RewriteConfig
	if err := json.Unmarshal(data, &c); err != nil {
		log.Printf("重写配置解析失败(%s): %v（按「启用」处理，避免规则失效）", path, err)
		c = RewriteConfig{Enabled: true}
	}
	if c.Folders == nil {
		c.Folders = []string{}
	}
	s.rwStore.Store(&c)
	// 载入后立即重建快照：否则配置里 enabled=false 的机器重启后，
	// 快照仍是「全启用」状态，总开关形同失效。
	// （无论本函数与 LoadRules 谁先调用，后一个都会用最新的总开关重算一次。）
	s.rebuildRulesCache()
	log.Printf("重写配置已载入：总开关=%v，文件夹 %d 个", c.Enabled, len(c.Folders))
	return &c
}

// persistRewrite 把重写配置原子写入磁盘。
func (s *Server) persistRewrite(c *RewriteConfig) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		log.Printf("重写配置序列化失败: %v", err)
		return
	}
	writeJSONAtomic(s.rewriteFilePath(), data)
}

// rebuildRulesCache 依据「总开关 + 每条规则自身的启用位」重建只读快照。
//
// 所有匹配路径（matchRules / hasResponseRule / hasResponseBodyRule / applyRequestRules）
// 都只读 rulesCache，所以这里是总开关的**唯一收敛点**：总开关一关，
// 快照置空，全部规则立刻不生效，且不需要改任何匹配代码。
func (s *Server) rebuildRulesCache() {
	if !s.RewriteEnabled() {
		s.rulesCache.Store([]*Rule{})
		return
	}
	s.mu.RLock()
	all := append([]*Rule(nil), s.rules...)
	s.mu.RUnlock()
	active := make([]*Rule, 0, len(all))
	for _, r := range all {
		if r != nil && r.Enabled {
			active = append(active, r)
		}
	}
	s.rulesCache.Store(active)
}
