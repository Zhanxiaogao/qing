package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 设备 Hosts 作用域常量。
const (
	HostsDeviceAll       = "all"
	HostsDeviceWhitelist = "whitelist"
	HostsDeviceBlacklist = "blacklist"
	HostsDeviceInherit   = "inherit"
)

// HostsConfig 表示设备级 Hosts 的完整配置，对应 certs/hosts.json。
type HostsConfig struct {
	Enabled     bool           `json:"enabled"`
	DeviceScope string         `json:"deviceScope,omitempty"` // ""|"all"|"whitelist"|"blacklist"
	DeviceIDs   []string       `json:"deviceIds,omitempty"`
	Profiles    []HostsProfile `json:"profiles"`
}

// HostsProfile 表示单个 Hosts 方案。
type HostsProfile struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Enabled     bool     `json:"enabled"`
	DeviceScope string   `json:"deviceScope,omitempty"` // ""|"inherit"|"all"|"whitelist"|"blacklist"
	DeviceIDs   []string `json:"deviceIds,omitempty"`
	Rules       string   `json:"rules"`
	UpdatedAt   int64    `json:"updatedAt,omitempty"`
}

type hostsRule struct {
	pattern    string
	targetIP   string
	targetPort string
}

type compiledHostsProfile struct {
	id          string
	deviceScope string
	deviceIDs   []string
	rules       []hostsRule
}

type hostsSnapshot struct {
	cfg            HostsConfig
	globalScope    string
	globalIDs      []string
	tier1          []compiledHostsProfile // 启用且为独立设备范围（whitelist / blacklist）
	tier2          []compiledHostsProfile // 启用且为 inherit / all
	hasActiveRules bool
}

var hostsIDSeq atomic.Uint64

func defaultHostsConfig() HostsConfig {
	return HostsConfig{
		Enabled:     false,
		DeviceScope: HostsDeviceAll,
		Profiles:    []HostsProfile{},
	}
}

func cloneStringSlice(src []string) []string {
	if len(src) == 0 {
		return nil
	}
	dst := make([]string, len(src))
	copy(dst, src)
	return dst
}

func cloneHostsConfig(cfg HostsConfig) HostsConfig {
	out := HostsConfig{
		Enabled:     cfg.Enabled,
		DeviceScope: cfg.DeviceScope,
		DeviceIDs:   cloneStringSlice(cfg.DeviceIDs),
		Profiles:    make([]HostsProfile, len(cfg.Profiles)),
	}
	for i, p := range cfg.Profiles {
		out.Profiles[i] = HostsProfile{
			ID:          p.ID,
			Name:        p.Name,
			Enabled:     p.Enabled,
			DeviceScope: p.DeviceScope,
			DeviceIDs:   cloneStringSlice(p.DeviceIDs),
			Rules:       p.Rules,
			UpdatedAt:   p.UpdatedAt,
		}
	}
	return out
}

func cleanDeviceIDList(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func hostsScopeLabel(scope string) string {
	switch scope {
	case HostsDeviceWhitelist:
		return "白名单"
	case HostsDeviceBlacklist:
		return "黑名单"
	default:
		return scope
	}
}

func parseHostsTarget(raw string) (ipStr, portStr string, err error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", fmt.Errorf("目标地址为空")
	}
	if strings.HasPrefix(s, "[") {
		if strings.HasSuffix(s, "]") {
			inner := s[1 : len(s)-1]
			ip := net.ParseIP(inner)
			if ip == nil {
				return "", "", fmt.Errorf("无效的 IPv6 地址 %q", raw)
			}
			return ip.String(), "", nil
		}
		h, p, serr := net.SplitHostPort(s)
		if serr != nil {
			return "", "", fmt.Errorf("无效的 IPv6 端口格式 %q", raw)
		}
		ip := net.ParseIP(h)
		if ip == nil {
			return "", "", fmt.Errorf("无效的 IPv6 地址 %q", raw)
		}
		if !validHostsPort(p) {
			return "", "", fmt.Errorf("无效的端口 %q（需为 1-65535）", p)
		}
		return ip.String(), p, nil
	}
	if ip := net.ParseIP(s); ip != nil {
		return ip.String(), "", nil
	}
	h, p, serr := net.SplitHostPort(s)
	if serr != nil {
		return "", "", fmt.Errorf("无效的目标地址 %q（需为 IPv4/IPv6 或 IP:端口）", raw)
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return "", "", fmt.Errorf("无效的 IP 地址 %q", h)
	}
	if !validHostsPort(p) {
		return "", "", fmt.Errorf("无效的端口 %q（需为 1-65535）", p)
	}
	return ip.String(), p, nil
}

func validHostsPort(p string) bool {
	if p == "" {
		return false
	}
	v, err := strconv.Atoi(p)
	return err == nil && v >= 1 && v <= 65535
}

func validateHostsDomain(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(raw))
	d = strings.TrimSuffix(d, ".")
	if d == "" {
		return "", fmt.Errorf("域名不能为空")
	}
	if strings.Contains(d, "://") || strings.ContainsAny(d, "/\\@:\t\r\n ") {
		return "", fmt.Errorf("域名 %q 格式无效", raw)
	}
	return d, nil
}

func parseHostsRules(text string) ([]hostsRule, error) {
	lines := strings.Split(text, "\n")
	var out []hostsRule
	for i, rawLine := range lines {
		lineNo := i + 1
		line := strings.TrimSuffix(rawLine, "\r")
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, fmt.Errorf("第 %d 行格式无效：请按「IP 域名」格式填写", lineNo)
		}
		ipStr, portStr, err := parseHostsTarget(fields[0])
		if err != nil {
			return nil, fmt.Errorf("第 %d 行%s", lineNo, err.Error())
		}
		for _, domRaw := range fields[1:] {
			dom, derr := validateHostsDomain(domRaw)
			if derr != nil {
				return nil, fmt.Errorf("第 %d 行%s", lineNo, derr.Error())
			}
			out = append(out, hostsRule{
				pattern:    dom,
				targetIP:   ipStr,
				targetPort: portStr,
			})
		}
	}
	return out, nil
}

// parseHostsRulesLenient 用于启动加载磁盘配置时宽容解析，跳过损坏行以保证其余有效规则仍可生效。
func parseHostsRulesLenient(text string) []hostsRule {
	lines := strings.Split(text, "\n")
	var out []hostsRule
	for _, rawLine := range lines {
		line := strings.TrimSuffix(rawLine, "\r")
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		ipStr, portStr, err := parseHostsTarget(fields[0])
		if err != nil {
			continue
		}
		for _, domRaw := range fields[1:] {
			dom, derr := validateHostsDomain(domRaw)
			if derr != nil {
				continue
			}
			out = append(out, hostsRule{
				pattern:    dom,
				targetIP:   ipStr,
				targetPort: portStr,
			})
		}
	}
	return out
}

// ValidateHostsConfig 校验设备 Hosts 配置的设备作用域、非空设备名单及规则文本语法。
func ValidateHostsConfig(cfg HostsConfig) error {
	globalScope := strings.TrimSpace(cfg.DeviceScope)
	switch globalScope {
	case "", HostsDeviceAll:
	case HostsDeviceWhitelist, HostsDeviceBlacklist:
		if len(cleanDeviceIDList(cfg.DeviceIDs)) == 0 {
			return fmt.Errorf("全局%s模式下请至少选择 1 台设备", hostsScopeLabel(globalScope))
		}
	default:
		return fmt.Errorf("全局设备范围无效：%q", cfg.DeviceScope)
	}

	for i, p := range cfg.Profiles {
		label := strings.TrimSpace(p.Name)
		if label == "" {
			label = fmt.Sprintf("#%d", i+1)
		}
		pScope := strings.TrimSpace(p.DeviceScope)
		switch pScope {
		case "", HostsDeviceInherit, HostsDeviceAll:
		case HostsDeviceWhitelist, HostsDeviceBlacklist:
			if len(cleanDeviceIDList(p.DeviceIDs)) == 0 {
				return fmt.Errorf("方案「%s」在%s模式下请至少选择 1 台设备", label, hostsScopeLabel(pScope))
			}
		default:
			return fmt.Errorf("方案「%s」的设备范围无效：%q", label, p.DeviceScope)
		}
		if _, err := parseHostsRules(p.Rules); err != nil {
			if strings.TrimSpace(p.Name) != "" {
				return fmt.Errorf("方案「%s」规则有误：%w", label, err)
			}
			return err
		}
	}
	return nil
}

func normalizeHostsConfig(cfg HostsConfig) HostsConfig {
	out := cloneHostsConfig(cfg)
	out.DeviceScope = strings.TrimSpace(out.DeviceScope)
	if out.DeviceScope == "" {
		out.DeviceScope = HostsDeviceAll
	}
	out.DeviceIDs = cleanDeviceIDList(out.DeviceIDs)
	if out.Profiles == nil {
		out.Profiles = []HostsProfile{}
	}
	for i := range out.Profiles {
		p := &out.Profiles[i]
		p.ID = strings.TrimSpace(p.ID)
		if p.ID == "" {
			seq := hostsIDSeq.Add(1)
			p.ID = fmt.Sprintf("hosts-%d-%d", time.Now().UnixNano(), seq)
		}
		p.DeviceScope = strings.TrimSpace(p.DeviceScope)
		if p.DeviceScope == "" {
			p.DeviceScope = HostsDeviceInherit
		}
		p.DeviceIDs = cleanDeviceIDList(p.DeviceIDs)
	}
	return out
}

func compileHostsSnapshot(cfg HostsConfig, lenient bool) *hostsSnapshot {
	norm := normalizeHostsConfig(cfg)
	snap := &hostsSnapshot{
		cfg:         norm,
		globalScope: norm.DeviceScope,
		globalIDs:   cloneStringSlice(norm.DeviceIDs),
	}
	if !norm.Enabled {
		return snap
	}
	for _, p := range norm.Profiles {
		if !p.Enabled {
			continue
		}
		var rules []hostsRule
		if lenient {
			rules = parseHostsRulesLenient(p.Rules)
		} else {
			rules, _ = parseHostsRules(p.Rules)
		}
		if len(rules) == 0 {
			continue
		}
		cp := compiledHostsProfile{
			id:          p.ID,
			deviceScope: p.DeviceScope,
			deviceIDs:   cloneStringSlice(p.DeviceIDs),
			rules:       rules,
		}
		switch p.DeviceScope {
		case HostsDeviceWhitelist, HostsDeviceBlacklist:
			snap.tier1 = append(snap.tier1, cp)
		default:
			snap.tier2 = append(snap.tier2, cp)
		}
	}
	snap.hasActiveRules = len(snap.tier1) > 0 || len(snap.tier2) > 0
	return snap
}

// SetHostsFilePathForTest 仅供测试：固定设备 Hosts 配置的落盘路径。
func (s *Server) SetHostsFilePathForTest(path string) { s.hostsPathOverride.Store(path) }

func (s *Server) hostsFilePath() string {
	if v, ok := s.hostsPathOverride.Load().(string); ok && v != "" {
		return v
	}
	if s.certMgr == nil {
		return "hosts.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "hosts.json"
	}
	return filepath.Join(dir, "hosts.json")
}

func (s *Server) hostsSnapshot() *hostsSnapshot {
	if v, ok := s.hostsStore.Load().(*hostsSnapshot); ok && v != nil {
		return v
	}
	return compileHostsSnapshot(defaultHostsConfig(), true)
}

// HostsConfig 返回当前设备 Hosts 配置快照的副本。
func (s *Server) HostsConfig() HostsConfig {
	return cloneHostsConfig(s.hostsSnapshot().cfg)
}

// SetHostsConfig 校验并保存设备 Hosts 配置，同时原子落盘并清理上游空闲连接。
func (s *Server) SetHostsConfig(cfg HostsConfig) error {
	if err := ValidateHostsConfig(cfg); err != nil {
		return err
	}
	snap := compileHostsSnapshot(cfg, false)
	s.hostsStore.Store(snap)
	s.persistHosts(snap.cfg)
	// 清空共享与隔离连接池中的空闲连接，确保新旧 Hosts 切换后下一个请求立即按新目标拨号。
	s.closeIdleUpstreams()
	return nil
}

// LoadHostsConfig 从证书目录载入 hosts.json；文件不存在或解析失败时回落为关闭的空配置。
func (s *Server) LoadHostsConfig() HostsConfig {
	path := s.hostsFilePath()
	data, err := os.ReadFile(path)
	if err != nil {
		snap := compileHostsSnapshot(defaultHostsConfig(), true)
		s.hostsStore.Store(snap)
		return cloneHostsConfig(snap.cfg)
	}
	var cfg HostsConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		log.Printf("设备 Hosts 配置解析失败(%s): %v（按「无规则 + 关闭」处理）", path, err)
		cfg = defaultHostsConfig()
	}
	snap := compileHostsSnapshot(cfg, true)
	s.hostsStore.Store(snap)
	return cloneHostsConfig(snap.cfg)
}

func (s *Server) persistHosts(cfg HostsConfig) {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		log.Printf("设备 Hosts 配置序列化失败: %v", err)
		return
	}
	writeJSONAtomic(s.hostsFilePath(), data)
}

// HostsDeviceIDs 返回当前 Hosts 配置（全局及各方案）在黑白名单中引用的所有设备 ID（去重保序）。
func (s *Server) HostsDeviceIDs() []string {
	cfg := s.hostsSnapshot().cfg
	seen := make(map[string]struct{})
	out := make([]string, 0)
	addIDs := func(scope string, ids []string) {
		if scope != HostsDeviceWhitelist && scope != HostsDeviceBlacklist {
			return
		}
		for _, raw := range ids {
			id := strings.TrimSpace(raw)
			if id == "" {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	addIDs(cfg.DeviceScope, cfg.DeviceIDs)
	for _, p := range cfg.Profiles {
		addIDs(p.DeviceScope, p.DeviceIDs)
	}
	return out
}

// normalizeClientIP 从 "ip:port" / "[::1]:1234" / "ip" 中提取纯 IP 字符串。
func normalizeClientIP(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(s); err == nil && h != "" {
		s = h
	}
	return strings.Trim(s, "[]")
}

func hostsDeviceInList(dev, ipID string, ids []string) bool {
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		if (dev != "" && id == dev) || (ipID != "" && id == ipID) {
			return true
		}
	}
	return false
}

func hostsScopeMatched(scope string, ids []string, dev, ipID string) bool {
	switch scope {
	case "", HostsDeviceAll:
		return true
	case HostsDeviceWhitelist:
		if dev == "" && ipID == "" {
			return false
		}
		return hostsDeviceInList(dev, ipID, ids)
	case HostsDeviceBlacklist:
		if dev == "" && ipID == "" {
			return false
		}
		return !hostsDeviceInList(dev, ipID, ids)
	default:
		return false
	}
}

func matchHostsRuleList(rules []hostsRule, hostLower string) (hostsRule, bool) {
	for _, r := range rules {
		if hostPatternMatch(r.pattern, hostLower) {
			return r, true
		}
	}
	return hostsRule{}, false
}

// HostsTargetFor 按两级优先级查询指定客户端与目标域名的设备 Hosts 拨号目标（ip:port）。
//
// 第一梯队：启用且配置了独立设备范围（whitelist / blacklist）的方案；
// 第二梯队：启用且配置为跟随全局（inherit）或全部设备（all）的方案。
// 本机回环（127.0.0.1 / ::1）作为普通设备同等参与匹配。
func (s *Server) HostsTargetFor(clientIP, host, port string) (string, bool) {
	snap := s.hostsSnapshot()
	if !snap.hasActiveRules {
		return "", false
	}
	h := hostOnlyLower(host)
	if h == "" {
		return "", false
	}

	ip := normalizeClientIP(clientIP)
	var dev, ipID string
	if ip != "" {
		dev = s.DeviceIDOfIP(ip)
		ipID = "ip:" + ip
	}

	var matched hostsRule
	hit := false

	// 第一梯队：独立设备规则（whitelist / blacklist）优先于跟随全局与全员规则。
	for _, p := range snap.tier1 {
		if !hostsScopeMatched(p.deviceScope, p.deviceIDs, dev, ipID) {
			continue
		}
		if r, ok := matchHostsRuleList(p.rules, h); ok {
			matched = r
			hit = true
			break
		}
	}

	// 第二梯队：跟随全局（inherit）或全部设备（all）。
	if !hit {
		for _, p := range snap.tier2 {
			scope, ids := p.deviceScope, p.deviceIDs
			if scope == "" || scope == HostsDeviceInherit {
				scope = snap.globalScope
				ids = snap.globalIDs
			}
			if !hostsScopeMatched(scope, ids, dev, ipID) {
				continue
			}
			if r, ok := matchHostsRuleList(p.rules, h); ok {
				matched = r
				hit = true
				break
			}
		}
	}

	if !hit {
		return "", false
	}

	dialPort := matched.targetPort
	if dialPort == "" {
		dialPort = strings.TrimSpace(port)
	}
	if dialPort == "" {
		if _, p, err := net.SplitHostPort(strings.TrimSpace(host)); err == nil && p != "" {
			dialPort = p
		}
	}
	if dialPort == "" {
		dialPort = "80"
	}
	return net.JoinHostPort(matched.targetIP, dialPort), true
}

// hostsNeedsPoolIsolation 报告本次请求是否需要绕开共享连接池。
// 命中设备 Hosts 的请求走非复用隔离连接池，防止不同设备的连接按 URL.Host 在共享池中串用。
func (s *Server) hostsNeedsPoolIsolation(f *Flow, host string) bool {
	if f == nil {
		return false
	}
	snap := s.hostsSnapshot()
	if !snap.hasActiveRules {
		return false
	}
	_, ok := s.HostsTargetFor(f.ClientIP, host, "")
	return ok
}

// hostsDefaultPort 从请求 URL 与 scheme 推导默认目标端口，供未指定端口的 Hosts 规则继承。
func hostsDefaultPort(rawURL, scheme string) string {
	if rawURL != "" {
		if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
			if _, p, serr := net.SplitHostPort(u.Host); serr == nil && p != "" {
				return p
			}
		}
	}
	if strings.EqualFold(scheme, "https") || strings.EqualFold(scheme, "wss") {
		return "443"
	}
	return "80"
}

// hostsBypassUpstreamCtxKey 标记本次请求因命中设备 Hosts 而强制直连，绕过二级代理。
type hostsBypassUpstreamCtxKey struct{}

func withHostsBypassUpstream(ctx context.Context) context.Context {
	return context.WithValue(ctx, hostsBypassUpstreamCtxKey{}, true)
}

func hostsBypassUpstreamFrom(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	v, _ := ctx.Value(hostsBypassUpstreamCtxKey{}).(bool)
	return v
}

// withHostsTarget 同时写入拨号目标改写与「绕过二级代理」标记。
func withHostsTarget(ctx context.Context, dial string) context.Context {
	return withHostsBypassUpstream(withMapTarget(ctx, dial))
}

// dialClientAddrCtxKey 在非 MITM / SOCKS 隧道拨号路径中透传客户端地址。
type dialClientAddrCtxKey struct{}

func withDialClientAddr(ctx context.Context, clientAddr string) context.Context {
	if strings.TrimSpace(clientAddr) == "" {
		return ctx
	}
	return context.WithValue(ctx, dialClientAddrCtxKey{}, clientAddr)
}

func dialClientAddrFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(dialClientAddrCtxKey{}).(string)
	return v
}

// onCloseReadCloser 在响应体关闭时执行一次清理回调，用于释放 H2C/H3 设备隔离临时 transport。
type onCloseReadCloser struct {
	io.ReadCloser
	once sync.Once
	fn   func()
}

func (c *onCloseReadCloser) Close() error {
	var err error
	if c.ReadCloser != nil {
		err = c.ReadCloser.Close()
	}
	c.once.Do(func() {
		if c.fn != nil {
			c.fn()
		}
	})
	return err
}

func wrapBodyOnClose(body io.ReadCloser, fn func()) io.ReadCloser {
	if fn == nil {
		return body
	}
	return &onCloseReadCloser{ReadCloser: body, fn: fn}
}
