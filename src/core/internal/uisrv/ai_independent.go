package uisrv

// MCP「AI 独立功能」的接口层
//
// 设计要点（用户定板）：
// - 功能列表：重写 / 网关 / 断点 / 限速 / 镜像 / 脚本，中英对照、可勾选；
// - 勾选 = AI 的改动进独立配置，只作用于 AI 来源（ai-local / ai-driven）的请求；
// - 未勾选 = AI 的改动走用户自己的规则、全局生效（靠「AI」标记提醒）；
// - 设备按 IP 起步，读到 ARP 就能升级成 MAC 绑定；
// - AI 可以改用户的规则，但每次改动留台账，点「AI」标记可还原。
//
// 本文件只做「HTTP 接口 + 状态组装」，真正的存储与匹配在 internal/proxy。

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"

	"qing/core/internal/proxy"
)

// aiFeatureLabel 是功能键 → 中文名（与 MCP 工具名一一对应）。
var aiFeatureLabel = map[string]string{
	proxy.AIFeatureRewrite:    "重写",
	proxy.AIFeatureGateway:    "网关",
	proxy.AIFeatureBreakpoint: "断点",
	proxy.AIFeatureThrottle:   "限速",
	proxy.AIFeatureMirror:     "镜像",
	proxy.AIFeatureScript:     "脚本",
}

// aiFeatureTool 是功能键 → MCP 工具名（界面展示「中文名 + 英文名」用）。
var aiFeatureTool = map[string]string{
	proxy.AIFeatureRewrite:    "rewrite_rules_crud",
	proxy.AIFeatureGateway:    "gateway_rules_crud",
	proxy.AIFeatureBreakpoint: "breakpoint_rules_crud",
	proxy.AIFeatureThrottle:   "throttle_rules_crud",
	proxy.AIFeatureMirror:     "mirror_rules_crud",
	proxy.AIFeatureScript:     "script_rules_crud",
}

// mcpToolLabels 是全部 MCP 工具的中文名（「可用工具」列表中西对照）。
var mcpToolLabels = map[string]string{
	"list_flows":            "会话列表",
	"get_flow":              "会话详情",
	"read_other_flows":      "读取其他会话",
	"get_stats":             "统计",
	"get_raw":               "原始报文",
	"replay":                "重放",
	"capture_control":       "抓包控制",
	"rewrite_rules_crud":    "重写",
	"gateway_rules_crud":    "网关",
	"breakpoint_rules_crud": "断点",
	"throttle_rules_crud":   "限速",
	"mirror_rules_crud":     "镜像",
	"script_rules_crud":     "脚本",
	"list_devices":          "设备列表",
	"begin_debug_session":   "开始调试会话",
	"end_debug_session":     "结束调试会话",
	"get_app_config":        "应用配置",
	"ssl_proxying_crud":     "SSL 代理",
}

type aiFeatureView struct {
	Key     string `json:"key"`
	NameCN  string `json:"nameCn"`
	Tool    string `json:"tool"`
	Checked bool   `json:"checked"`
	Count   int    `json:"count"`
}

type aiDeviceView struct {
	ID       string    `json:"id"`
	Name     string    `json:"name,omitempty"`
	IP       string    `json:"ip,omitempty"`
	MAC      string    `json:"mac,omitempty"`
	Vendor   string    `json:"vendor,omitempty"`
	Pinned   bool      `json:"pinned,omitempty"`
	LastSeen time.Time `json:"lastSeen"`
	Rules    int       `json:"rules"`
}

type aiIndependentStatus struct {
	Enabled  bool               `json:"enabled"`
	Features []aiFeatureView    `json:"features"`
	Devices  []aiDeviceView     `json:"devices"`
	AIProxy  string             `json:"aiProxy,omitempty"` // 当前监听地址（空 = 未开）
	Sessions []*proxy.AISession `json:"sessions,omitempty"`
	Changes  int                `json:"changes"`
}

func (a *Server) aiIndependentSnapshot() aiIndependentStatus {
	cfg := a.srv.AIConfig()
	counts := a.srv.AIRuleCounts()
	out := aiIndependentStatus{
		Enabled:  cfg.Enabled,
		Features: make([]aiFeatureView, 0, len(proxy.AIFeatures)),
		AIProxy:  a.srv.AIProxyAddr(),
		Sessions: a.srv.ActiveAISessions(),
		Changes:  len(a.srv.AIChanges()),
	}
	for _, k := range proxy.AIFeatures {
		out.Features = append(out.Features, aiFeatureView{
			Key: k, NameCN: aiFeatureLabel[k], Tool: aiFeatureTool[k],
			Checked: cfg.Features[k], Count: counts[k],
		})
	}
	bound := a.srv.AIDeviceIDs()
	thBound := a.srv.ThrottleDeviceIDs()
	hostsBound := make(map[string]bool)
	for _, id := range a.srv.HostsDeviceIDs() {
		hostsBound[id] = true
	}
	for _, d := range a.srv.Devices() {
		// 只列「有流量被识别到」、「被 AI 规则绑定」、「被限速规则绑定」或「被 Hosts 规则绑定」的设备
		n := bound[d.ID]
		if n == 0 && !thBound[d.ID] && !hostsBound[d.ID] && d.LastSeen.IsZero() {
			continue
		}
		out.Devices = append(out.Devices, aiDeviceView{
			ID: d.ID, Name: d.Name, IP: d.IP, MAC: d.MAC, Vendor: d.Vendor, Pinned: d.Pinned,
			LastSeen: d.LastSeen, Rules: n,
		})
	}
	return out
}

// aiDeviceViews 按 keep 过滤设备（keep=nil = 全部），供设备管理弹窗使用。
func (a *Server) aiDeviceViews(keep map[string]bool) []aiDeviceView {
	bound := a.srv.AIDeviceIDs()
	out := []aiDeviceView{}
	for _, d := range a.srv.Devices() {
		if keep != nil && !keep[d.ID] {
			continue
		}
		out = append(out, aiDeviceView{
			ID: d.ID, Name: d.Name, IP: d.IP, MAC: d.MAC, Vendor: d.Vendor, Pinned: d.Pinned,
			LastSeen: d.LastSeen, Rules: bound[d.ID],
		})
	}
	return out
}

// handleDevicesSync 处理 POST /api/devices/sync：把当前抓包列表里的设备登记进注册表，
// 返回「当前列表 ∪ 已固定 ∪ 已绑定 AI 规则 ∪ 已绑定限速规则 ∪ 已绑定 Hosts 规则」五类设备。
func (a *Server) handleDevicesSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	synced, added := a.srv.SyncDevicesFromFlows()
	keep := make(map[string]bool, len(synced)+8)
	for _, id := range synced {
		keep[id] = true
	}
	for id := range a.srv.AIDeviceIDs() {
		keep[id] = true
	}
	for id := range a.srv.ThrottleDeviceIDs() {
		keep[id] = true
	}
	for _, id := range a.srv.HostsDeviceIDs() {
		keep[id] = true
	}
	for _, d := range a.srv.Devices() {
		if d.Pinned {
			keep[d.ID] = true
		}
	}
	writeJSON(w, 200, map[string]any{
		"synced":  len(synced),
		"added":   added,
		"devices": a.aiDeviceViews(keep),
	})
}

// handleAIIndependent 处理 /api/mcp/ai-independent：
//
// GET → 状态（总开关 / 功能勾选 / 设备 / 调试端口 / 会话）
// POST → {enabled} 切总开关；{feature, checked} 勾选/取消某功能
func (a *Server) handleAIIndependent(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, a.aiIndependentSnapshot())
	case http.MethodPost:
		var in struct {
			Enabled *bool  `json:"enabled"`
			Feature string `json:"feature"`
			Checked *bool  `json:"checked"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad json"})
			return
		}
		if in.Enabled != nil {
			a.srv.SetAIEnabled(*in.Enabled)
		}
		if in.Feature != "" && in.Checked != nil {
			if _, ok := aiFeatureLabel[in.Feature]; !ok {
				writeJSON(w, 400, map[string]string{"error": "未知功能：" + in.Feature})
				return
			}
			a.srv.SetAIFeature(in.Feature, *in.Checked)
		}
		writeJSON(w, 200, a.aiIndependentSnapshot())
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleAIRules 处理 /api/mcp/ai-independent/rules：
//
// GET ?feature= → 该功能的 AI 规则（含设备名）
// DELETE ?feature= → 清空该功能（feature 为空 = 全部）
func (a *Server) handleAIRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, a.aiRulesView(r.URL.Query().Get("feature")))
	case http.MethodDelete:
		feature := r.URL.Query().Get("feature")
		id := r.URL.Query().Get("id")
		if id != "" {
			if !a.srv.DeleteAIRule(feature, id) {
				writeJSON(w, 404, map[string]string{"error": "未找到该 AI 规则"})
				return
			}
			if feature != "" {
				a.broadcastConfigChanged(feature)
			}
			writeJSON(w, 200, map[string]any{"ok": true, "cleared": 1})
			return
		}
		cleared := a.srv.ClearAIRules(feature)
		if cleared > 0 {
			if feature != "" {
				a.broadcastConfigChanged(feature)
			} else {
				for _, f := range proxy.AIFeatures {
					a.broadcastConfigChanged(f)
				}
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "cleared": cleared})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

type aiRuleRow struct {
	ID         string `json:"id"`
	Feature    string `json:"feature"`
	DeviceID   string `json:"deviceId,omitempty"`
	DeviceName string `json:"deviceName,omitempty"`
	IP         string `json:"ip,omitempty"`
	AddedAt    string `json:"addedAt,omitempty"`
	Name       string `json:"name,omitempty"`
	Rule       any    `json:"rule,omitempty"`
}

func (a *Server) aiRulesView(feature string) []aiRuleRow {
	cfg := a.srv.AIConfig()
	out := []aiRuleRow{}
	add := func(feat, id, devID, added, name string, rule any) {
		if feature != "" && feature != feat {
			return
		}
		row := aiRuleRow{ID: id, Feature: feat, DeviceID: devID, AddedAt: added, Name: name, Rule: rule}
		if d := a.srv.DeviceByID(devID); d != nil {
			row.DeviceName = d.Name
			row.IP = d.IP
		}
		out = append(out, row)
	}
	for _, it := range cfg.Rewrite {
		n := ""
		if it.Rule != nil {
			n = it.Rule.Name
		}
		add(proxy.AIFeatureRewrite, it.ID, it.DeviceID, it.AddedAt.Format(time.RFC3339), n, it.Rule)
	}
	for _, it := range cfg.Gateway {
		n := ""
		if it.Rule != nil {
			n = it.Rule.Name
		}
		add(proxy.AIFeatureGateway, it.ID, it.DeviceID, it.AddedAt.Format(time.RFC3339), n, it.Rule)
	}
	for _, it := range cfg.Breakpoint {
		n := ""
		if it.Rule != nil {
			n = it.Rule.Name
		}
		add(proxy.AIFeatureBreakpoint, it.ID, it.DeviceID, it.AddedAt.Format(time.RFC3339), n, it.Rule)
	}
	for _, it := range cfg.Throttle {
		n := ""
		if it.Rule != nil {
			n = it.Rule.Name
		}
		add(proxy.AIFeatureThrottle, it.ID, it.DeviceID, it.AddedAt.Format(time.RFC3339), n, it.Rule)
	}
	for _, it := range cfg.Mirror {
		n := ""
		if it.Rule != nil {
			n = it.Rule.Name
		}
		add(proxy.AIFeatureMirror, it.ID, it.DeviceID, it.AddedAt.Format(time.RFC3339), n, it.Rule)
	}
	for _, it := range cfg.Script {
		n := ""
		if it.Rule != nil {
			n = it.Rule.Name
		}
		add(proxy.AIFeatureScript, it.ID, it.DeviceID, it.AddedAt.Format(time.RFC3339), n, it.Rule)
	}
	return out
}

// handleAIRevert 处理 /api/mcp/ai-independent/revert（还原 AI 对用户规则的改动）。
func (a *Server) handleAIRevert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Feature string `json:"feature"`
		RuleID  string `json:"ruleId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Feature == "" || in.RuleID == "" {
		writeJSON(w, 400, map[string]string{"error": "feature 与 ruleId 必填"})
		return
	}
	if err := a.srv.RevertAIChange(in.Feature, in.RuleID); err != nil {
		writeJSON(w, 404, map[string]string{"error": err.Error()})
		return
	}
	a.broadcastConfigChanged(in.Feature)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// handleAITouched 处理 /api/mcp/ai-touched：返回各功能被 AI 动过的规则 id（界面打徽标）。
func (a *Server) handleAITouched(w http.ResponseWriter, r *http.Request) {
	out := map[string][]string{}
	for _, f := range proxy.AIFeatures {
		ids := a.srv.AITouchedIDs(f)
		list := make([]string, 0, len(ids))
		for id := range ids {
			list = append(list, id)
		}
		if len(list) > 0 {
			out[f] = list
		}
	}
	writeJSON(w, 200, map[string]any{"touched": out, "changes": a.srv.AIChanges()})
}

// handleDevices 处理 /api/devices：
//
// GET → 设备列表（别名 / IP / MAC / 厂商 / 最近活跃）
// PUT → {id, name} 设置别名
func (a *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.srv.SyncDevicesFromFlows()
		writeJSON(w, 200, a.aiIndependentSnapshot().Devices)
	case http.MethodPut:
		var in struct {
			ID     string  `json:"id"`
			Name   *string `json:"name"`
			Pinned *bool   `json:"pinned"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.ID == "" {
			writeJSON(w, 400, map[string]string{"error": "id 必填"})
			return
		}
		if in.Name == nil && in.Pinned == nil {
			writeJSON(w, 400, map[string]string{"error": "name 与 pinned 至少要给一个"})
			return
		}
		ok := false
		if in.Name != nil {
			ok = a.srv.RenameDevice(in.ID, *in.Name) || ok
		}
		if in.Pinned != nil {
			ok = a.srv.SetDevicePinned(in.ID, *in.Pinned) || ok
		}
		if !ok {
			writeJSON(w, 404, map[string]string{"error": "设备不存在（或本次没有要改的字段）"})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleAIProxy 处理 /api/mcp/ai-proxy：AI 调试端口的开关与端口。
func (a *Server) handleAIProxy(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		on, port := a.aiStore.AIProxyConfig()
		writeJSON(w, 200, map[string]any{"enabled": on, "port": port, "addr": a.srv.AIProxyAddr()})
	case http.MethodPost:
		var in struct {
			Enabled *bool `json:"enabled"`
			Port    int   `json:"port"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Enabled == nil {
			writeJSON(w, 400, map[string]string{"error": "enabled 必填"})
			return
		}
		if *in.Enabled && (in.Port <= 0 || in.Port > 65535) {
			writeJSON(w, 400, map[string]string{"error": "端口需在 1–65535 之间"})
			return
		}
		if err := a.aiStore.SetAIProxyConfig(*in.Enabled, in.Port); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		if err := a.applyAIProxy(); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "addr": a.srv.AIProxyAddr()})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// applyAIProxy 按配置启动/停止 AI 调试端口。返回绑定失败原因（界面直接展示）。
func (a *Server) applyAIProxy() error {
	on, port := a.aiStore.AIProxyConfig()
	if !on || port <= 0 {
		a.srv.StopAIProxy()
		return nil
	}
	host := a.cfg.ListenIP
	if host == "" {
		host = "127.0.0.1"
	}
	if err := a.srv.StartAIProxy(net.JoinHostPort(host, fmt.Sprintf("%d", port))); err != nil {
		return fmt.Errorf("AI 调试端口监听失败：%w", err)
	}
	return nil
}

// handleAISessions 处理 /api/mcp/ai-sessions：
//
// GET → 进行中的调试会话
// POST → {device, note, ttlSec} 开始
// DELETE ?id= → 结束
func (a *Server) handleAISessions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, map[string]any{"sessions": a.srv.ActiveAISessions()})
	case http.MethodPost:
		var in struct {
			Device string `json:"device"`
			Note   string `json:"note"`
			TTLSec int    `json:"ttlSec"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Device == "" {
			writeJSON(w, 400, map[string]string{"error": "device 必填"})
			return
		}
		sess, err := a.srv.BeginAISession(in.Device, in.Note, in.TTLSec)
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, sess)
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		if id == "" {
			writeJSON(w, 400, map[string]string{"error": "id 必填"})
			return
		}
		if !a.srv.EndAISession(id) {
			writeJSON(w, 404, map[string]string{"error": "会话不存在"})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
