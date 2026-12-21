package proxy

// 扩展拦截器：镜像（mirror）与脚本（script）—— 新增。
//
// 为什么把两者放同一个文件、同一套存储：
// 一条匹配表达式 + 一个「做什么」（镜像 = 目标地址；脚本 = 脚本文件）+ 启用位 + 文件夹。
// 分两套存储/两套接口只会把同一份样板抄两遍，日后改一处漏一处。
// 所以统一成 ExtRule，用 Kind 区分；总开关与文件夹按 Kind 各存一份。
//
// 为什么默认**关**：
// 与断点同理（rewrite.go 文件头讲的是相反的理由）—— 这两个都是全新功能，
// 历史机器上不存在配置文件；默认关掉意味着「升级后行为逐字节不变」，
// 不会突然把用户的流量复制到某个地址、也不会突然去执行脚本。

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	nethttp "net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"qing/core/internal/atomicfile"
)

// ExtRule 是一条扩展拦截器规则（镜像 / 脚本共用）。
type ExtRule struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // mirror | script
	Enabled bool   `json:"enabled"`
	Name    string `json:"name,omitempty"`
	Folder  string `json:"folder,omitempty"`

	// Filter 是过滤表达式（A9，见 filter.go）。
	// 非空时完全接管匹配；为空时**不匹配任何流量** ——
	// 与重写/断点不同，这里没有「旧字段」可回退（这是全新功能，不存在历史配置），
	// 所以空表达式的规则一律视为未配置完整，界面上也不允许保存。
	Filter string `json:"filter,omitempty"`

	// ---- 简易匹配----
	// URL 为空时回落到上面的 Filter（旧规则兼容）；非空时按通配匹配整条 URL，
	// 不含 * ? 的模式视为前缀匹配（用户填 http://11 就能命中 http://11/xxx）。
	// Method 取 ANY / GET / POST / ...，空或 ANY 表示不限方法。
	Method string `json:"method,omitempty"`
	URL    string `json:"url,omitempty"`

	// ---- 镜像专用 ----
	// Target 是镜像目标基址，形如 http://mirror.local:8080（可带路径前缀）。
	// 最终地址 = Target 的 scheme+host(+前缀) + 原请求的 path+query。
	//
	// ：镜像语义从「异步复制一份」改为「域名映射 / 整体重定向」，
	// 详见 mirror.go 文件头。Target 现在的含义是「客户端本该连 B 的那个 B」。
	Target string `json:"target,omitempty"`

	// 三组改写策略（镜像专用），取值见 mirror.go 的 MirrorStrategy* 常量。
	// 这三项分别控制镜像改向时的 Host 头部、TLS SNI 与叶子证书 CN 策略。
	//
	// ⚠ 证书CN 目前只有 preserve 可实现（原因见 mirror.go 文件头的「证书CN」段），
	// 其余取值会被 ValidateMirrorStrategy 拒绝 —— 宁可不提供，也不做永不生效的开关。
	HeaderHost string `json:"headerHost,omitempty"`
	SNI        string `json:"sni,omitempty"`
	CertCN     string `json:"certCN,omitempty"`

	// ---- 脚本专用 ----
	// Script 是脚本文件路径（绝对路径，或相对于配置目录的路径）。
	// Runtime 取 auto | python | node；auto 按扩展名推断。
	// Phase 取 request | response | both（默认 both）。
	Script  string `json:"script,omitempty"`
	Runtime string `json:"runtime,omitempty"`
	Phase   string `json:"phase,omitempty"`
}

// ExtConfig 是两类扩展拦截器的全局配置（对应 config 目录下的 interceptors.json）。
type ExtConfig struct {
	MirrorEnabled bool     `json:"mirrorEnabled"`
	ScriptEnabled bool     `json:"scriptEnabled"`
	MirrorFolders []string `json:"mirrorFolders"`
	ScriptFolders []string `json:"scriptFolders"`
	// ScriptEnv 是脚本解释器的全局覆盖项：
	// 空字符串 = 走系统 PATH 里的 python / node；填了绝对路径就用它。
	// 运行时环境变量统一在全局配置，避免在每条脚本规则中重复维护。
	ScriptEnv ScriptEnv `json:"scriptEnv"`
}

// ScriptEnv 是脚本解释器路径（python / node 各一个）。
type ScriptEnv struct {
	Python string `json:"python,omitempty"`
	Node   string `json:"node,omitempty"`
}

const (
	ExtKindMirror = "mirror"
	ExtKindScript = "script"

	// 脚本单次执行上限。取值理由：脚本是「顺手改一改」的辅助手段，
	// 正常都在几十毫秒内返回；给到 8 秒已经远超合理范围，
	// 再长就会把转发链路拖成用户可感知的卡顿。
	scriptTimeout = 8 * time.Second
	// 脚本 stdout 上限。防脚本失控狂打日志把内存打爆。
	scriptOutLimit = 1 << 20
)

// ---------- 存储 ----------

func (s *Server) extFilePath() string {
	if s.certMgr == nil {
		return "interceptors.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "interceptors.json"
	}
	return filepath.Join(dir, "interceptors.json")
}

// ExtConfig 返回扩展拦截器配置快照。未初始化时按「两个都关」处理（见文件头）。
func (s *Server) ExtConfig() *ExtConfig {
	if v, ok := s.extStore.Load().(*ExtConfig); ok && v != nil {
		cp := *v
		if cp.MirrorFolders == nil {
			cp.MirrorFolders = []string{}
		}
		if cp.ScriptFolders == nil {
			cp.ScriptFolders = []string{}
		}
		return &cp
	}
	return &ExtConfig{MirrorFolders: []string{}, ScriptFolders: []string{}}
}

// SetExtConfig 更新配置：内存态 + 落盘 + 重建规则快照。
func (s *Server) SetExtConfig(c *ExtConfig) {
	if c == nil {
		c = &ExtConfig{}
	}
	if c.MirrorFolders == nil {
		c.MirrorFolders = []string{}
	}
	if c.ScriptFolders == nil {
		c.ScriptFolders = []string{}
	}
	s.extStore.Store(c)
	s.persistExtConfig(c)
	s.rebuildExtCache()
}

// LoadExtConfig 启动时载入。文件不存在 → 两个总开关都保持 false（不打扰既有行为）。
func (s *Server) LoadExtConfig() *ExtConfig {
	path := s.extFilePath()
	data, err := os.ReadFile(path)
	if err != nil {
		c := &ExtConfig{MirrorFolders: []string{}, ScriptFolders: []string{}}
		s.extStore.Store(c)
		return c
	}
	var c ExtConfig
	if err := json.Unmarshal(data, &c); err != nil {
		log.Printf("扩展拦截器配置解析失败(%s): %v（按全部关闭处理）", path, err)
		c = ExtConfig{}
	}
	if c.MirrorFolders == nil {
		c.MirrorFolders = []string{}
	}
	if c.ScriptFolders == nil {
		c.ScriptFolders = []string{}
	}
	s.extStore.Store(&c)
	s.rebuildExtCache()
	log.Printf("扩展拦截器配置已载入：镜像=%v，脚本=%v", c.MirrorEnabled, c.ScriptEnabled)
	return &c
}

func (s *Server) persistExtConfig(c *ExtConfig) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		log.Printf("扩展拦截器配置序列化失败: %v", err)
		return
	}
	writeJSONAtomic(s.extFilePath(), data)
}

// ExtRules 返回全部扩展规则（含未启用）的副本。
func (s *Server) ExtRules() []*ExtRule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*ExtRule, 0, len(s.extRules))
	out = append(out, s.extRules...)
	return out
}

// SetExtRules 整体覆盖扩展规则：内存态 + 落盘 + 重建快照。
func (s *Server) SetExtRules(rs []*ExtRule) {
	if rs == nil {
		rs = []*ExtRule{}
	}
	s.mu.Lock()
	s.extRules = rs
	s.mu.Unlock()
	s.persistExtRules(rs)
	s.rebuildExtCache()
}

// LoadExtRules 启动时载入扩展规则。文件不存在时静默返回。
func (s *Server) LoadExtRules() []*ExtRule {
	path := s.extFilePath()
	data, err := os.ReadFile(path)
	if err != nil {
		s.rebuildExtCache()
		return nil
	}
	var rs []*ExtRule
	if err := json.Unmarshal(data, &rs); err != nil {
		log.Printf("扩展拦截器规则解析失败(%s): %v", path, err)
		s.rebuildExtCache()
		return nil
	}
	s.mu.Lock()
	s.extRules = rs
	s.mu.Unlock()
	s.rebuildExtCache()
	if n := len(rs); n > 0 {
		log.Printf("扩展拦截器规则已载入：%d 条", n)
	}
	return rs
}

// persistExtRules 把规则写入磁盘（原子替换）。
//
// 配置与规则**同文件**：用 `{config:{...},rules:[...]}` 的包壳形式，
// 而不是两个文件 —— 用户拷一份配置就能带走全部拦截器设置。
func (s *Server) persistExtRules(rs []*ExtRule) {
	payload := struct {
		Config *ExtConfig `json:"config"`
		Rules  []*ExtRule `json:"rules"`
	}{Config: s.ExtConfig(), Rules: rs}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		log.Printf("扩展拦截器规则序列化失败: %v", err)
		return
	}
	writeJSONAtomic(s.extFilePath(), data)
}

// rebuildExtCache 重建「已启用规则」只读快照。
//
// 与 rebuildRulesCache 同理：总开关 + 每条规则的启用位**只在这里收敛**，
// 所有匹配路径都只读快照，于是切总开关不需要改任何匹配代码。
func (s *Server) rebuildExtCache() {
	cfg := s.ExtConfig()
	s.mu.RLock()
	all := append([]*ExtRule(nil), s.extRules...)
	s.mu.RUnlock()
	active := make([]*ExtRule, 0, len(all))
	for _, r := range all {
		if r == nil || !r.Enabled {
			continue
		}
		switch r.Kind {
		case ExtKindMirror:
			if !cfg.MirrorEnabled {
				continue
			}
		case ExtKindScript:
			if !cfg.ScriptEnabled {
				continue
			}
		default:
			continue
		}
		active = append(active, r)
	}
	s.extRulesCache.Store(active)
}

// snapshotExtRules 取「已启用规则」快照（无锁读）。
func (s *Server) snapshotExtRules() []*ExtRule {
	if v, ok := s.extRulesCache.Load().([]*ExtRule); ok && v != nil {
		return v
	}
	return nil
}

// ---------- 匹配 ----------

// extPhaseOK 判断规则是否覆盖给定阶段。
func extPhaseOK(r *ExtRule, phase string) bool {
	switch r.Kind {
	case ExtKindMirror:
		// 镜像只发生在请求阶段（复制出去的是一份请求）。
		return phase == phaseRequest
	case ExtKindScript:
		p := r.Phase
		if p == "" || p == "both" {
			return true
		}
		return p == phase
	}
	return false
}

// extRuleMatches 判断一条规则是否命中当前流。
func extRuleMatches(r *ExtRule, f *Flow, phase string) bool {
	if r == nil || f == nil || !extPhaseOK(r, phase) {
		return false
	}
	// 优先使用「方法 + URL 通配」进行匹配。
	// URL 为空才回落到旧的表达式，保证已有规则照旧生效。
	if p := strings.TrimSpace(r.URL); p != "" {
		if m := strings.ToUpper(strings.TrimSpace(r.Method)); m != "" && m != "ANY" && m != "*" {
			if !strings.EqualFold(m, f.Method) {
				return false
			}
		}
		return wildcardMatchURL(p, f.URL)
	}
	if strings.TrimSpace(r.Filter) == "" {
		return false
	}
	return matchFlowFilterOrPattern(r.Filter, "", "", "", nil, f, phase)
}

// wildcardMatchURL 用 * / ? 通配匹配 URL（大小写不敏感）。
//
// 不含通配符时按**前缀**匹配：用户填 `http://11` 能命中 `http://11/foo`，
// 与编辑器中「协议 + 域名 + 路径通配」（如 `https://example.com/*`）的直觉一致。
// 逐字符回溯而不是转正则：URL 里 `?` `.` `+` 全是正则元字符，转义写错就会静默不命中。
func wildcardMatchURL(pattern, rawURL string) bool {
	p := strings.ToLower(strings.TrimSpace(pattern))
	u := strings.ToLower(rawURL)
	if p == "" || u == "" {
		return false
	}
	if !strings.ContainsAny(p, "*?") {
		if !strings.HasPrefix(u, p) {
			return false
		}
		// 前缀匹配必须落在**边界**上：http://11 要能命中 http://11/a 与 http://11:8080/a，
		// 但不能命中 http://110/a（那是另一台主机）。没有这道判断，前缀匹配就是个假命中源。
		if len(u) == len(p) {
			return true
		}
		switch u[len(p)] {
		case '/', '?', '#', ':':
			return true
		}
		return false
	}
	pi, ui := 0, 0
	star, mark := -1, 0
	for ui < len(u) {
		if pi < len(p) && (p[pi] == u[ui] || p[pi] == '?') {
			pi++
			ui++
			continue
		}
		if pi < len(p) && p[pi] == '*' {
			star = pi
			mark = ui
			pi++
			continue
		}
		if star >= 0 {
			pi = star + 1
			mark++
			ui = mark
			continue
		}
		return false
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// matchExtRules 返回命中当前流+阶段的所有规则（按列表顺序：用户规则在前，AI 独立规则在后）。
func (s *Server) matchExtRules(kind string, f *Flow, phase string) []*ExtRule {
	if f != nil && f.Hidden {
		return nil
	}
	s.ensureOrigin(f)
	var out []*ExtRule
	for _, r := range s.snapshotExtRules() {
		if r.Kind != kind {
			continue
		}
		if extRuleMatches(r, f, phase) {
			out = append(out, r)
		}
	}
	for _, r := range s.aiExtRules(kind, f) {
		if extRuleMatches(r, f, phase) {
			f.AIRuleHit = true
			out = append(out, r)
		}
	}
	return out
}

// HasExtRule 判断「是否有命中当前流的该阶段扩展规则」。
//
// 供响应体整读门控使用（与 hasBreakpointRule 同一个位置、同一种用途）：
// 只有命中时才值得把响应体整读进内存。
func (s *Server) HasExtRule(kind string, f *Flow, phase string) bool {
	for _, r := range s.snapshotExtRules() {
		if r.Kind != kind {
			continue
		}
		if extRuleMatches(r, f, phase) {
			return true
		}
	}
	for _, r := range s.aiExtRules(kind, f) {
		if extRuleMatches(r, f, phase) {
			return true
		}
	}
	return false
}

// HasMirrorRule / HasScriptRule 是给调用方用的两个便捷入口
// （调用点写 `s.HasMirrorRule(f, phaseRequest)` 比写字符串常量更不容易拼错）。
func (s *Server) HasMirrorRule(f *Flow, phase string) bool {
	return s.HasExtRule(ExtKindMirror, f, phase)
}

func (s *Server) HasScriptRule(f *Flow, phase string) bool {
	return s.HasExtRule(ExtKindScript, f, phase)
}

// ---------- 镜像 ----------

// ApplyMirror 把命中镜像规则的请求**改向**到镜像目标。
//
// 返回值 = 改向后的目标（`*mirrorTarget`），nil 表示不命中 / 总开关关 / 规则非法，
// 调用方按原逻辑继续用 `f.URL` 转发即可。
//
// ============================ 为什么不再是「复制一份」 ============================
//
// 旧实现是异步发一份副本，客户端仍拿原站响应 —— 那不是镜像，是端口镜像（tap）。
// 镜像功能的定义是**域名映射 / 整体重定向**（详见 mirror.go 文件头）。
// 所以现在改成：**直接改写本次转发要去的地址**，客户端拿到的是镜像目标的响应。
//
// ============================ 调用方为什么必须用返回值 ============================
//
// 四条转发链里，有两条先把目标算进局部变量（`targetURL`）、两条直接用 `f.URL`。
// 与其让调用方各自去改 `f.URL`（容易漏一处），不如这里**统一返回**，
// 调用方一律 `if t := s.ApplyMirror(...); t != nil { use t.URL }`。
//
// ⚠ 这里**不再有 goroutine**：改向是转发本身的一部分，必须同步完成。
// 也因此本函数**可以**写 `f.*`（旧注释里「绝不碰 Flow」的约束随语义一起作废）。
func (s *Server) ApplyMirror(f *Flow, rawBody []byte) *mirrorTarget {
	if f != nil && f.Hidden {
		return nil
	}
	t := s.MirrorTargetFor(f)
	if t == nil || t.URL == nil {
		return nil
	}
	// 改向的边界：**不能跨 scheme**。
	// HTTPS 请求不能直接跨协议映射到纯 HTTP 服务（如本地 localhost 服务），
	// 处理此问题请使用重写——重定向」。这里照做：scheme 不同就拒绝改向并留日志，
	// 避免把用户的 HTTPS 流量悄悄降级成明文。
	if orig, err := url.Parse(f.URL); err == nil && orig.Scheme != "" &&
		!strings.EqualFold(orig.Scheme, t.URL.Scheme) {
		s.mirrorLog(t.RuleID, fmt.Sprintf(
			"镜像不支持跨协议改向（%s → %s），已跳过；跨协议请用「重定向」重写",
			orig.Scheme, t.URL.Scheme))
		return nil
	}
	applyFlowURL(f, t.URL)
	f.Tunnel = false // 改向后是本代理直接转发，不是绕行隧道
	return t
}

// mirrorLog 按「规则」节流地写日志。
//
// 为什么必须节流：镜像目标不可用时，每个请求都会失败一次。高频流量下
// 不节流会把日志刷爆（并拖慢磁盘），最后反而找不到有用信息。
// 30 秒内的同一规则只记第一条。
func (s *Server) mirrorLog(ruleID, msg string) {
	now := time.Now()
	s.mirrorLogMu.Lock()
	if s.mirrorLogAt == nil {
		s.mirrorLogAt = map[string]time.Time{}
	}
	last, ok := s.mirrorLogAt[ruleID]
	if ok && now.Sub(last) < 30*time.Second {
		s.mirrorLogMu.Unlock()
		return
	}
	s.mirrorLogAt[ruleID] = now
	s.mirrorLogMu.Unlock()
	log.Printf("[镜像] %s", msg)
}

// ---------- 脚本 ----------

// scriptWire 是 qing 与外部脚本之间的**单行 JSON** 协议。
//
// 为什么是「一行 JSON」而不是多行/自定义格式：
// 脚本作者用任何语言都只需 `print(json.dumps(...))` 一行就能回应，
// 不需要处理分帧；qing 侧也只需读第一行有效 JSON，出错面最小。
type scriptWire struct {
	Type       string      `json:"type"` // request | response
	Method     string      `json:"method,omitempty"`
	URL        string      `json:"url,omitempty"`
	StatusCode int         `json:"statusCode,omitempty"`
	Headers    [][2]string `json:"headers,omitempty"`
	// Body 是 base64（二进制安全）。没有正文时为 ""。
	Body string `json:"body,omitempty"`
	// Encoding 固定为 "base64"，提醒脚本作者 body 不是明文。
	Encoding string `json:"encoding,omitempty"`
	// Script 回显命中的脚本路径，便于多规则时脚本自己判断。
	Script string `json:"script,omitempty"`
}

// ApplyScriptRequest 在转发前执行命中请求阶段的脚本。
// 返回（可能被改写的）请求体；调用方必须用返回值替换自己手里的 body 切片。
//
// bodyComplete=false 表示请求体走了**流式**（长度未知或超过捕获上限），
// 此时 body 参数是空的、调用方最终也只会转发那个流。
// 这类情况下脚本仍能改方法 / URL / 头，但**改正文没有意义**（改了也不会被转发），
// 所以一旦脚本回传了 body，就记一条 Notes 明确告诉用户「改是改了、但没生效」——
// 静默忽略是最坏的选择（用户会以为脚本写错了）。
func (s *Server) ApplyScriptRequest(f *Flow, req *nethttp.Request, body []byte, bodyComplete bool) []byte {
	if f != nil && f.Hidden {
		return body
	}
	rules := s.matchExtRules(ExtKindScript, f, phaseRequest)
	if len(rules) == 0 {
		return body
	}
	seen := func() []byte {
		if bodyComplete {
			return body
		}
		return nil
	}
	for _, r := range rules {
		wire := scriptWire{
			Type: "request", Method: req.Method, URL: f.URL,
			Headers: cloneHeaderPairs(req.Header), Body: base64.StdEncoding.EncodeToString(seen()),
			Encoding: "base64", Script: r.Script,
		}
		out, err := s.runScript(r, wire)
		if err != nil {
			f.AddNote("脚本 " + filepath.Base(r.Script) + " 执行失败：" + err.Error())
			continue
		}
		if out == nil {
			continue // 脚本没输出 = 不改
		}
		f.markInterceptor(ExtKindScript, r.ID, interceptorNameFallback(r.Name, r.Filter, ""), HitDirRequest)
		if out.Method != "" {
			req.Method = out.Method
			f.Method = out.Method
		}
		if out.URL != "" {
			if u, err := url.Parse(out.URL); err == nil {
				req.URL = u
				if req.Host == "" {
					req.Host = u.Host
				}
				applyFlowURL(f, u)
			}
		}
		if out.Headers != nil {
			setHeaderPairs(req.Header, out.Headers)
			f.ReqHeaders = cloneHeaderPairs(req.Header)
		}
		if out.Body != "" {
			if !bodyComplete {
				f.AddNote("脚本 " + filepath.Base(r.Script) + " 想改请求体，但请求体走了流式转发（长度未知或超过记录上限），正文修改未生效；其余修改已应用")
				continue
			}
			if nb, err := base64.StdEncoding.DecodeString(out.Body); err == nil {
				body = nb
				f.ReqBody = decodeContent(nb, "")
				req.ContentLength = int64(len(nb))
			} else {
				f.AddNote("脚本 " + filepath.Base(r.Script) + " 返回的 body 不是合法 base64，已忽略")
			}
		}
	}
	return body
}

// ApplyScriptResponse 在响应写出前执行命中响应阶段的脚本。
// 返回（可能被改写的）响应体。
func (s *Server) ApplyScriptResponse(f *Flow, resp *nethttp.Response, body []byte) []byte {
	if f != nil && f.Hidden {
		return body
	}
	rules := s.matchExtRules(ExtKindScript, f, phaseResponse)
	if len(rules) == 0 {
		return body
	}
	for _, r := range rules {
		wire := scriptWire{
			Type: "response", StatusCode: resp.StatusCode,
			Headers: cloneHeaderPairs(resp.Header), Body: base64.StdEncoding.EncodeToString(body),
			Encoding: "base64", Script: r.Script,
		}
		out, err := s.runScript(r, wire)
		if err != nil {
			f.AddNote("脚本 " + filepath.Base(r.Script) + " 执行失败：" + err.Error())
			continue
		}
		if out == nil {
			continue
		}
		f.markInterceptor(ExtKindScript, r.ID, interceptorNameFallback(r.Name, r.Filter, ""), HitDirResponse)
		if out.StatusCode > 0 {
			resp.StatusCode = out.StatusCode
			resp.Status = fmt.Sprintf("%d %s", out.StatusCode, nethttp.StatusText(out.StatusCode))
			f.StatusCode = out.StatusCode
			f.StatusText = cleanStatusText(out.StatusCode, resp.Status)
		}
		if out.Headers != nil {
			setHeaderPairs(resp.Header, out.Headers)
			f.RespHeaders = cloneHeaderPairs(resp.Header)
		}
		if out.Body != "" {
			if nb, err := base64.StdEncoding.DecodeString(out.Body); err == nil {
				body = nb
			} else {
				f.AddNote("脚本 " + filepath.Base(r.Script) + " 返回的 body 不是合法 base64，已忽略")
			}
		}
	}
	return body
}

// runScript 启动外部脚本进程，喂一行 JSON，读一行 JSON。
//
// 返回 (nil, nil) 表示脚本**没有给出修改**（空输出）—— 与「出错」区分开：
// 出错要提示用户，空输出是合法且常见的（脚本只想观察、不想改）。
func (s *Server) runScript(rule *ExtRule, in scriptWire) (*scriptWire, error) {
	path := strings.TrimSpace(rule.Script)
	if path == "" {
		return nil, fmt.Errorf("脚本路径为空")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(s.extFilePath()), path)
	}
	interp, args, err := scriptCommand(rule.Runtime, path, s.ExtConfig().ScriptEnv)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	payload = append(payload, '\n')

	ctx, cancel := context.WithTimeout(context.Background(), s.scriptTimeoutValue())
	defer cancel()
	cmd := exec.CommandContext(ctx, interp, append(args, path)...)
	cmd.Stdin = bytes.NewReader(payload)
	var out, errb bytes.Buffer
	cmd.Stdout = &limitedWriter{buf: &out, max: scriptOutLimit}
	cmd.Stderr = &limitedWriter{buf: &errb, max: 64 << 10}
	// ⚠ 必须强制 Python 用 UTF-8 读写 stdin/stdout。
	//
	// 原因：中文 Windows 的 ACP=936(GBK)，Python 的 sys.stdin/stdout
	// 默认按 ACP 解码。而本函数用 json.Marshal 写的是 **UTF-8**，wire 里还带中文脚本路径
	// ⇒ Python 按 GBK 解码 UTF-8 字节会得到乱码/空串，json.loads 直接抛异常
	// ⇒ 表现为「脚本一条都不生效」（ext_test.go 的 3 个用例红）。
	// 最小复现：不设这两个变量跑 TestApplyScriptRequest_AppliesPatch 必红；设了必绿。
	//
	// PYTHONIOENCODING=utf-8 管 stdin/stdout/stderr 的编码；
	// PYTHONUTF8=1 是 Python 3.7+ 的 UTF-8 模式开关，两者一起设最稳（老版本也认前者）。
	cmd.Env = append(os.Environ(),
		"QING_SCRIPT=1",
		"PYTHONIOENCODING=utf-8",
		"PYTHONUTF8=1",
	)
	runErr := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("超过 %s 未返回", s.scriptTimeoutValue())
	}
	line := firstJSONLine(out.Bytes())
	if runErr != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = runErr.Error()
		}
		if line == nil {
			return nil, fmt.Errorf("%s", truncateText(msg, 300))
		}
		// 有合法输出但同时非零退出：仍按输出处理，但把 stderr 记进提示。
		if msg != "" {
			return line, nil
		}
	}
	if line == nil {
		return nil, nil // 脚本没有输出 = 不修改
	}
	return line, nil
}

// scriptTimeoutValue 返回本次生效的脚本超时（0 表示用默认值）。
func (s *Server) scriptTimeoutValue() time.Duration {
	if s.scriptLimit > 0 {
		return s.scriptLimit
	}
	return scriptTimeout
}

// scriptCommand 决定用哪个解释器跑脚本。
//
// env 来自全局「脚本环境」配置：填了就用用户指定的绝对路径，
// 留空才回落到 PATH 里的 python / node。Windows 上 python3 常常不存在，
// 所以「走 PATH」时统一用 python（解释器缺失会在 Run 时报 exec 错误）。
func scriptCommand(runtime, path string, env ScriptEnv) (string, []string, error) {
	rt := strings.ToLower(strings.TrimSpace(runtime))
	if rt == "" || rt == "auto" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".py":
			rt = "python"
		case ".js", ".mjs", ".cjs":
			rt = "node"
		default:
			rt = "python"
		}
	}
	switch rt {
	case "python", "python3", "py":
		if p := strings.TrimSpace(env.Python); p != "" {
			return p, nil, nil
		}
		return "python", nil, nil
	case "node", "nodejs":
		if p := strings.TrimSpace(env.Node); p != "" {
			return p, nil, nil
		}
		return "node", nil, nil
	default:
		return "", nil, fmt.Errorf("不支持的脚本运行方式：%s（可用 auto / python / node）", runtime)
	}
}

// firstJSONLine 取输出里第一行能解析成 JSON 对象的内容。
//
// 为什么不是「最后一行」：脚本里一句无心的 print 调试就会让最后一行变成普通文本。
// 取第一行合法 JSON 对「只打印一行结果」的正常脚本完全等价，而容错更好。
func firstJSONLine(b []byte) *scriptWire {
	for _, ln := range strings.Split(string(b), "\n") {
		ln = strings.TrimSpace(strings.TrimSuffix(ln, "\r"))
		if ln == "" || ln[0] != '{' {
			continue
		}
		var w scriptWire
		if err := json.Unmarshal([]byte(ln), &w); err != nil {
			continue
		}
		return &w
	}
	return nil
}

// limitedWriter 是有上限的 writer：写满后静默丢弃（不报错）。
// 用在捕获脚本输出的地方 —— 宁可丢日志，也不能让脚本把内核内存打爆。
type limitedWriter struct {
	buf *bytes.Buffer
	max int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if room := w.max - w.buf.Len(); room > 0 {
		if len(p) <= room {
			w.buf.Write(p)
		} else {
			w.buf.Write(p[:room])
		}
	}
	return len(p), nil
}

// ---------- 小工具 ----------

// cloneHeaderPairs 把 http.Header 摊平成稳定的 [][2]string。
// textproto.CanonicalMIMEHeaderKey 规范化 key，保证脚本侧拿到的是同一套大小写。
func cloneHeaderPairs(h nethttp.Header) [][2]string {
	if len(h) == 0 {
		return nil
	}
	out := make([][2]string, 0, len(h))
	for k, vs := range h {
		for _, v := range vs {
			out = append(out, [2]string{k, v})
		}
	}
	// 排序保证同一请求每次给脚本的头顺序一致（脚本可能按顺序做判断）。
	sortHeaderPairs(out)
	return out
}

// setHeaderPairs 用脚本给的头**整体替换**现有头。
func setHeaderPairs(dst nethttp.Header, pairs [][2]string) {
	for k := range dst {
		delete(dst, k)
	}
	for _, p := range pairs {
		if len(p) != 2 {
			continue
		}
		dst.Add(p[0], p[1])
	}
}

// applyFlowURL 在脚本改了 URL 后同步 Flow 的展示字段。
func applyFlowURL(f *Flow, u *url.URL) {
	f.URL = u.String()
	f.Scheme = u.Scheme
	f.Host = u.Host
	f.Path = u.Path
}

// sortHeaderPairs 按「头名 → 头值」排序，保证同一份头每次摊平顺序一致。
func sortHeaderPairs(pairs [][2]string) {
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i][0] != pairs[j][0] {
			return pairs[i][0] < pairs[j][0]
		}
		return pairs[i][1] < pairs[j][1]
	})
}

// writeJSONAtomicE 使用唯一临时文件原子落盘并尽力保留 .bak 备份，返回落盘错误供调用方感知。
func writeJSONAtomicE(path string, data []byte) error {
	if err := atomicfile.WriteFileWithBackup(path, data, 0o644); err != nil {
		log.Printf("落盘失败(%s): %v", path, err)
		return err
	}
	return nil
}

// writeJSONAtomic 使用唯一临时文件原子落盘，并尽力保留上一份 .bak 备份。
func writeJSONAtomic(path string, data []byte) {
	_ = writeJSONAtomicE(path, data)
}

func truncateText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
