package proxy

// AI 改动台账
//
// 用户定板：AI 可以改用户的规则（靠提示词授权），但每次改动都要**留痕**，
// 界面上点「AI」标记 → 确认 → 还原。
//
// 所以这里只记「用户规则被 AI 动过之后，改动长什么样」：
// - add ：AI 新增的用户规则 ⇒ 还原 = 删除
// - update ：AI 改过用户规则 ⇒ 还原 = 恢复 Before
// - delete ：AI 删过用户规则 ⇒ 还原 = 用 Before 重新加回去
//
// AI 独立配置（ai_rules.json）里的规则不走本台账 —— 它们本来就是 AI 自己的，
// 在 MCP 窗口里直接删除/清空即可。

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"time"
)

const aiChangeLimit = 200

// AIChange 是一条可还原的 AI 改动。
type AIChange struct {
	ID      string          `json:"id"`
	Feature string          `json:"feature"`
	RuleID  string          `json:"ruleId"`
	Kind    string          `json:"kind"` // add | update | delete
	Before  json.RawMessage `json:"before,omitempty"`
	At      time.Time       `json:"at"`
}

// AIChanges 返回全部台账（最近在前）。
func (s *Server) AIChanges() []*AIChange {
	if v, ok := s.aiChanges.Load().([]*AIChange); ok {
		return v
	}
	return nil
}

func (s *Server) aiChangesPath() string {
	if s.certMgr == nil {
		return "ai_changes.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "ai_changes.json"
	}
	return filepath.Join(dir, "ai_changes.json")
}

func (s *Server) persistAIChanges(list []*AIChange) {
	data, err := json.MarshalIndent(map[string]any{"changes": list}, "", "  ")
	if err != nil {
		return
	}
	writeJSONAtomic(s.aiChangesPath(), data)
}

// LoadAIChanges 启动时载入台账（坏文件按空处理，不影响启动）。
func (s *Server) LoadAIChanges() {
	var wrap struct {
		Changes []*AIChange `json:"changes"`
	}
	if data, err := os.ReadFile(s.aiChangesPath()); err == nil {
		if e := json.Unmarshal(data, &wrap); e != nil {
			log.Printf("ai_changes 解析失败，按空台账处理: %v", e)
		}
	}
	s.aiChanges.Store(wrap.Changes)
}

// RecordAIChange 记一条台账。
//
// 同一条规则只保留「第一次被 AI 动」的性质：
// - AI 新增（add）后又 update ⇒ 仍记 add（还原 = 删掉它），不能退化成「恢复成 AI 改的那版」；
// - AI 新增（add）后又 delete ⇒ 规则已不存在，台账一起清掉；
// - 其余情况用最新一条覆盖（还原只需要最近一次的 Before）。
func (s *Server) RecordAIChange(feature, ruleID, kind string, before any) {
	var raw json.RawMessage
	if before != nil {
		if b, err := json.Marshal(before); err == nil {
			raw = b
		}
	}
	s.aiChangeMu.Lock()
	defer s.aiChangeMu.Unlock()
	cur := s.AIChanges()
	out := make([]*AIChange, 0, len(cur)+1)
	skipNew := false
	dropAll := false
	for _, c := range cur {
		if c.Feature == feature && c.RuleID == ruleID {
			if c.Kind == "add" {
				if kind == "delete" {
					dropAll = true // 新增的规则又被删了 ⇒ 台账无需保留
					continue
				}
				out = append(out, c) // 保持「AI 新增」原记录，还原 = 删掉它
				skipNew = true
				continue
			}
			continue
		}
		out = append(out, c)
	}
	if !skipNew && !dropAll {
		out = append([]*AIChange{{
			ID:      "aic-" + time.Now().Format("20060102150405000000"),
			Feature: feature, RuleID: ruleID, Kind: kind, Before: raw, At: time.Now(),
		}}, out...)
	}
	if len(out) > aiChangeLimit {
		out = out[:aiChangeLimit]
	}
	s.aiChanges.Store(out)
	s.persistAIChanges(out)
}

// ClearAIChanges 清空台账（与「清空 AI 配置」一起走）。
func (s *Server) ClearAIChanges() {
	s.aiChangeMu.Lock()
	defer s.aiChangeMu.Unlock()
	s.aiChanges.Store([]*AIChange(nil))
	s.persistAIChanges(nil)
}

// AITouchedIDs 返回某功能下被 AI 动过的规则 id 集合（界面打「AI」徽标用）。
func (s *Server) AITouchedIDs(feature string) map[string]bool {
	out := map[string]bool{}
	for _, c := range s.AIChanges() {
		if c.Feature == feature {
			out[c.RuleID] = true
		}
	}
	return out
}

var errAINotFound = errors.New("没有找到这条 AI 改动记录")

// RevertAIChange 还原一条用户规则上的 AI 改动。
func (s *Server) RevertAIChange(feature, ruleID string) error {
	s.aiChangeMu.Lock()
	defer s.aiChangeMu.Unlock()
	cur := s.AIChanges()
	var hit *AIChange
	for _, c := range cur {
		if c.Feature == feature && c.RuleID == ruleID {
			hit = c
			break
		}
	}
	if hit == nil {
		return errAINotFound
	}
	if err := s.applyRevert(hit); err != nil {
		return err
	}
	out := make([]*AIChange, 0, len(cur))
	for _, c := range cur {
		if c == hit {
			continue
		}
		out = append(out, c)
	}
	s.aiChanges.Store(out)
	s.persistAIChanges(out)
	return nil
}

func (s *Server) applyRevert(c *AIChange) error {
	switch c.Feature {
	case AIFeatureRewrite:
		rules := s.Rules()
		var before *Rule
		if len(c.Before) > 0 {
			before = &Rule{}
			if err := json.Unmarshal(c.Before, before); err != nil {
				return err
			}
		}
		next := make([]*Rule, 0, len(rules)+1)
		found := false
		for _, r := range rules {
			if r.ID == c.RuleID {
				found = true
				if before != nil {
					next = append(next, before)
				}
				continue
			}
			next = append(next, r)
		}
		if !found && before != nil {
			next = append(next, before)
		}
		s.SetRules(next)
	case AIFeatureGateway:
		cfg := s.GatewayConfig()
		if cfg == nil {
			return errAINotFound
		}
		var before *GatewayEntry
		if len(c.Before) > 0 {
			before = &GatewayEntry{}
			if err := json.Unmarshal(c.Before, before); err != nil {
				return err
			}
		}
		next := make([]GatewayEntry, 0, len(cfg.Entries)+1)
		found := false
		for i := range cfg.Entries {
			e := cfg.Entries[i]
			if e.ID == c.RuleID {
				found = true
				if before != nil {
					next = append(next, *before)
				}
				continue
			}
			next = append(next, e)
		}
		if !found && before != nil {
			next = append(next, *before)
		}
		cfg.Entries = next
		s.SetGatewayConfig(cfg)
	case AIFeatureBreakpoint:
		st := s.Breakpoints()
		if st == nil {
			return errAINotFound
		}
		var before *Breakpoint
		if len(c.Before) > 0 {
			before = &Breakpoint{}
			if err := json.Unmarshal(c.Before, before); err != nil {
				return err
			}
		}
		next := make([]*Breakpoint, 0, len(st.Items)+1)
		found := false
		for _, b := range st.Items {
			if b != nil && b.ID == c.RuleID {
				found = true
				if before != nil {
					next = append(next, before)
				}
				continue
			}
			next = append(next, b)
		}
		if !found && before != nil {
			next = append(next, before)
		}
		st.Items = next
		s.SetBreakpoints(st)
	case AIFeatureMirror, AIFeatureScript:
		rules := s.ExtRules()
		var before *ExtRule
		if len(c.Before) > 0 {
			before = &ExtRule{}
			if err := json.Unmarshal(c.Before, before); err != nil {
				return err
			}
		}
		next := make([]*ExtRule, 0, len(rules)+1)
		found := false
		for _, r := range rules {
			if r != nil && r.ID == c.RuleID {
				found = true
				if before != nil {
					next = append(next, before)
				}
				continue
			}
			next = append(next, r)
		}
		if !found && before != nil {
			next = append(next, before)
		}
		s.SetExtRules(next)
	case AIFeatureThrottle:
		cfg := s.ThrottleConfig()
		if cfg == nil {
			return errAINotFound
		}
		var before *ThrottleProfile
		if len(c.Before) > 0 {
			before = &ThrottleProfile{}
			if err := json.Unmarshal(c.Before, before); err != nil {
				return err
			}
		}
		next := make([]ThrottleProfile, 0, len(cfg.Profiles)+1)
		found := false
		for i := range cfg.Profiles {
			p := cfg.Profiles[i]
			if p.ID == c.RuleID {
				found = true
				if before != nil {
					next = append(next, *before)
				}
				continue
			}
			next = append(next, p)
		}
		if !found && before != nil {
			next = append(next, *before)
		}
		cfg.Profiles = next
		s.SetThrottleConfig(cfg)
	default:
		return errAINotFound
	}
	return nil
}
