package proxy

// 自动高亮规则。
//
// · 每个颜色（红/黄/绿/蓝/青/划线）配一组条件，命中就自动给会话上该颜色；
// · 条件四类：**方法 / 状态码 / 类型 / 拦截器** —— 与结构化搜索里的「点击添加值」同一套取值；
// · **类间「与」，类内「或」**：四类都非空时必须全部命中；同一类里列了多个值，命中任一即可；
// · 左下角是**总开关**，关掉则所有规则都不生效；
// · 保存后**回溯**应用到列表里已有的会话。
//
// 三条实现上的取舍：
// 1. **首次入库时求值 + 收尾时补算一次，而不是每次列表下发时求值** —— 列表下发是每秒
// 好几次的高频路径，在那里跑规则会让「抓包」本身的成本随规则数线性上涨。
// 补算的原因：首次入库那条是「请求开始」（Pending），当时还没有状态码 / 响应类型，
// 带这两类条件的规则必然算不中 —— 只在首次求值会让新流量永远不高亮。
// 2. **颜色优先级 = 界面 tab 的顺序**（红 > 黄 > 绿 > 蓝 > 青 > 划线），命中即停。
// 不做"多色混合"—— 一条会话只有一个 Highlight 字段，需要明确的胜出规则。
// 3. **回溯不覆盖手动高亮**：只改「没有高亮」或「上一次也是自动高亮」的会话
// （用 Flow.AutoHL 记录来源）。否则用户手动设的颜色会被保存规则时无声抹掉。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// autoHLColors 是自动高亮的颜色优先级顺序（与界面 tab 顺序一致，命中即停）。
var autoHLColors = []string{
	HighlightRed, HighlightYellow, HighlightGreen, HighlightBlue, HighlightTeal, HighlightStrike,
}

// AutoHLRule 是「某个颜色」的一组条件。四类之间是「与」，每类内部是「或」。
type AutoHLRule struct {
	Method      []string `json:"method,omitempty"`
	Status      []string `json:"status,omitempty"`
	Type        []string `json:"type,omitempty"`
	Interceptor []string `json:"interceptor,omitempty"`
}

// IsEmpty 表示这条规则没有任何条件（不应参与匹配，也不该算"配置过"）。
func (r AutoHLRule) IsEmpty() bool {
	return len(r.Method) == 0 && len(r.Status) == 0 && len(r.Type) == 0 && len(r.Interceptor) == 0
}

// AutoHLConfig 是自动高亮的整体配置。
type AutoHLConfig struct {
	Enabled bool                  `json:"enabled"`
	Colors  map[string]AutoHLRule `json:"colors"`
}

// autoHLMaxValues 是每一类条件的取值个数上限。
//
// 上限的意义：这些值会在**每条新会话入库时**逐个参与比较，属于热路径；
// 而且界面上一屏也放不下几十个 chip。超出的直接拒绝（而不是静默截断）——
// 静默截断会让用户以为配上了。
const autoHLMaxValues = 64

// typeMatchers 把界面上的「类型」取值映射到 Content-Type 片段。
//
// 为什么中间加一层映射、而不是让用户直接填 Content-Type：
// 用户想表达的是「JSON 响应」「图片」这类**类别**，而不是 `application/vnd.api+json` 这种具体串。
// 映射之后匹配用「包含」（大小写不敏感），既覆盖 `application/json` 也覆盖 `application/vnd...+json`。
var typeMatchers = []struct{ Label, Frag string }{
	{"JSON", "json"},
	{"XML", "xml"},
	{"HTML", "html"},
	{"CSS", "css"},
	{"JavaScript", "javascript"},
	{"表单", "x-www-form-urlencoded"},
	{"图片", "image/"},
	{"视频", "video/"},
	{"音频", "audio/"},
	{"字体", "font/"},
	{"纯文本", "text/plain"},
	{"二进制", "octet-stream"},
	{"Protobuf", "protobuf"},
}

// AutoHLTypeLabels 返回「类型」这一类的可选值（界面下拉用）。
func AutoHLTypeLabels() []string {
	out := make([]string, 0, len(typeMatchers))
	for _, m := range typeMatchers {
		out = append(out, m.Label)
	}
	return out
}

// autoHLInterceptorLabels 与界面「拦截器」下拉一致（顺序也一致）。
var autoHLInterceptorLabels = []string{"镜像", "网关", "重写", "断点", "脚本"}

// AutoHLInterceptorLabels 返回「拦截器」这一类的可选值（界面下拉用）。
func AutoHLInterceptorLabels() []string {
	return append([]string(nil), autoHLInterceptorLabels...)
}

// interceptorLabelOf 把内核的机器值映射成界面标签。
func interceptorLabelOf(v string) string {
	switch v {
	case "mirror":
		return "镜像"
	case "gate":
		return "网关"
	case "rewrite", "mapLocal":
		return "重写"
	case "breakpoint":
		return "断点"
	case "script":
		return "脚本"
	}
	return ""
}

// autoHLFilePath 自动高亮配置的落盘路径（与 interceptors.json 同目录）。
func (s *Server) autoHLFilePath() string {
	if p := s.extFilePath(); p != "" {
		return filepath.Join(filepath.Dir(p), "autohighlight.json")
	}
	return "autohighlight.json"
}

// AutoHLColors 返回自动高亮的颜色顺序（= 界面 tab 顺序 = 匹配优先级）。
// 返回副本：调用方（接口下发）改了它不能污染全局常量表。
func AutoHLColors() []string { return append([]string(nil), autoHLColors...) }

// InitAutoHL 在 Server 构造完成后调用一次：把磁盘上的规则读进原子快照。
// 显式调用（而不是在 New 里隐含）——测试里建 Server 时不一定要碰磁盘。
func (s *Server) InitAutoHL() { s.LoadAutoHLConfig() }

// AutoHLConfig 返回当前配置快照（含默认值）。未落盘时返回「总开关关 + 六个颜色都是空规则」。
func (s *Server) AutoHLConfig() *AutoHLConfig {
	if v := s.autoHLCache.Load(); v != nil {
		return v.(*AutoHLConfig)
	}
	return &AutoHLConfig{Enabled: false, Colors: map[string]AutoHLRule{}}
}

// LoadAutoHLConfig 从磁盘读取（文件不存在 = 默认配置，不算错误）。
func (s *Server) LoadAutoHLConfig() *AutoHLConfig {
	cfg := &AutoHLConfig{Enabled: false, Colors: map[string]AutoHLRule{}}
	b, err := os.ReadFile(s.autoHLFilePath())
	if err != nil {
		s.autoHLCache.Store(cfg)
		return cfg
	}
	var raw AutoHLConfig
	if err := json.Unmarshal(b, &raw); err != nil {
		// 配置坏了就当没有：自动高亮是"锦上添花"，绝不能因为一个坏文件让内核起不来。
		s.autoHLCache.Store(cfg)
		return cfg
	}
	if raw.Colors == nil {
		raw.Colors = map[string]AutoHLRule{}
	}
	s.autoHLCache.Store(&raw)
	return &raw
}

// ValidateAutoHLConfig 校验配置，返回可读的错误（界面直接展示）。
//
// 与「拦截器」的校验同一套思路：**存进去的必须是能生效的**。
// 非法颜色名、超长的取值列表、空串取值，一律拒绝并说明原因。
func ValidateAutoHLConfig(c *AutoHLConfig) error {
	if c == nil {
		return errAutoHL("配置为空")
	}
	for color, r := range c.Colors {
		okColor := false
		for _, k := range autoHLColors {
			if k == color {
				okColor = true
				break
			}
		}
		if !okColor {
			return errAutoHL("不支持的高亮色：" + color + "（可用：" + strings.Join(autoHLColors, " / ") + "）")
		}
		for name, vals := range map[string][]string{
			"方法": r.Method, "状态码": r.Status, "类型": r.Type, "拦截器": r.Interceptor,
		} {
			if len(vals) > autoHLMaxValues {
				return errAutoHL(color + " 的「" + name + "」最多 " + itoa(autoHLMaxValues) + " 个值")
			}
			for _, v := range vals {
				if strings.TrimSpace(v) == "" {
					return errAutoHL(color + " 的「" + name + "」里有空值")
				}
			}
		}
	}
	return nil
}

// normalizeAutoHL 去空白、去重、去空串，并把颜色补齐成固定六个。
func normalizeAutoHL(c *AutoHLConfig) *AutoHLConfig {
	out := &AutoHLConfig{Enabled: c.Enabled, Colors: map[string]AutoHLRule{}}
	for _, color := range autoHLColors {
		r := c.Colors[color]
		out.Colors[color] = AutoHLRule{
			// 方法统一**大写**：匹配本来就是大小写不敏感的，若不归一化，
			// 用户先后加了 "post" 与 "POST" 会各留一个 chip —— 看着像两条条件，其实同一条。
			// 状态码 / 类型 / 拦截器保持原样（它们是数字或界面固定标签，大小写无歧义）。
			Method:      cleanList(r.Method, true),
			Status:      cleanList(r.Status, false),
			Type:        cleanList(r.Type, false),
			Interceptor: cleanList(r.Interceptor, false),
		}
	}
	return out
}

func cleanList(in []string, upper bool) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if upper {
			v = strings.ToUpper(v)
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// SetAutoHLConfig 保存配置：校验 → 落盘 → 更新缓存 → **回溯已有会话**。
func (s *Server) SetAutoHLConfig(c *AutoHLConfig) error {
	if err := ValidateAutoHLConfig(c); err != nil {
		return err
	}
	norm := normalizeAutoHL(c)
	b, err := json.MarshalIndent(norm, "", "  ")
	if err != nil {
		return errAutoHL("序列化失败：" + err.Error())
	}
	path := s.autoHLFilePath()
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return errAutoHL("写入失败：" + err.Error())
	}
	s.autoHLCache.Store(norm)
	s.RetroApplyAutoHL()
	return nil
}

// matchAutoHL 判定一条会话应当被自动高亮成什么颜色。返回 "" 表示不命中。
//
// 规则语义：**类间与、类内或**；颜色按 autoHLColors 顺序，命中即停。
func matchAutoHL(cfg *AutoHLConfig, f *Flow) string {
	if cfg == nil || !cfg.Enabled || f == nil {
		return ""
	}
	for _, color := range autoHLColors {
		r := cfg.Colors[color]
		if r.IsEmpty() {
			continue
		}
		if autoHLRuleMatches(r, f) {
			return color
		}
	}
	return ""
}

// ⚠ 名字必须带 autoHL 前缀：项目里**已经有一个 `ruleMatches`**（重写规则用，接 *Rule）——
// 不带前缀就会与它重名而编译不过。
func autoHLRuleMatches(r AutoHLRule, f *Flow) bool {
	// 方法：大小写不敏感（HTTP 方法按 RFC 是大写，但用户手写时不一定）
	if len(r.Method) > 0 {
		m := strings.ToUpper(strings.TrimSpace(f.Method))
		hit := false
		for _, v := range r.Method {
			if strings.ToUpper(strings.TrimSpace(v)) == m {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	// 状态码：支持 200 这种精确值，也支持 2xx / 4xx 这类通配
	if len(r.Status) > 0 {
		hit := false
		for _, v := range r.Status {
			if statusMatches(v, f.StatusCode) {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	// 类型：界面标签 → Content-Type 片段，包含匹配（见 typeMatchers 的说明）
	if len(r.Type) > 0 {
		ct := strings.ToLower(f.RespContentType)
		if ct == "" {
			ct = strings.ToLower(headerValueOf(f.RespHeaders, "content-type"))
		}
		hit := false
		for _, v := range r.Type {
			frag := typeFragmentOf(v)
			if frag != "" && strings.Contains(ct, frag) {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	// 拦截器：会话身上带过哪些拦截器（机器值）→ 映射成界面标签后比对
	if len(r.Interceptor) > 0 {
		have := map[string]bool{}
		for _, v := range f.Interceptors {
			if lbl := interceptorLabelOf(v); lbl != "" {
				have[lbl] = true
			}
		}
		hit := false
		for _, v := range r.Interceptor {
			if have[strings.TrimSpace(v)] {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

func statusMatches(pat string, code int) bool {
	p := strings.ToLower(strings.TrimSpace(pat))
	if p == "" || code == 0 {
		return false
	}
	if strings.HasSuffix(p, "xx") && len(p) == 3 {
		d := p[0]
		if d < '1' || d > '5' {
			return false
		}
		return code/100 == int(d-'0')
	}
	return itoa(code) == p
}

func typeFragmentOf(label string) string {
	for _, m := range typeMatchers {
		if m.Label == label {
			return m.Frag
		}
	}
	// 没在映射表里：当成用户直接写的 Content-Type 片段用（包含匹配）
	return strings.ToLower(strings.TrimSpace(label))
}

func headerValueOf(hs [][2]string, name string) string {
	for _, h := range hs {
		if len(h) == 2 && strings.EqualFold(h[0], name) {
			return h[1]
		}
	}
	return ""
}

// applyAutoHL 给单条新会话套用自动高亮（在 publish 里、首次入库时调一次）。
func (s *Server) applyAutoHL(f *Flow) {
	color := matchAutoHL(s.AutoHLConfig(), f)
	if color == "" {
		return
	}
	f.Highlight = color
	f.AutoHL = true
}

// RetroApplyAutoHL 把当前规则回溯应用到列表里已有的会话。
//
// ⭐ 只改「没有高亮」或「上一次也是自动高亮」的会话（Flow.AutoHL）。
// 否则用户手动设过的颜色会被「保存规则」这个动作无声抹掉 —— 那是数据丢失，不是功能。
func (s *Server) RetroApplyAutoHL() int {
	cfg := s.AutoHLConfig()
	s.mu.Lock()
	var changed []*Flow
	for _, f := range s.flows {
		if f == nil {
			continue
		}
		if f.Highlight != "" && !f.AutoHL {
			continue // 手动设的高亮：不动
		}
		color := matchAutoHL(cfg, f)
		if color == f.Highlight && (color == "" || f.AutoHL) {
			continue
		}
		if color == "" {
			// 之前是自动上的色、现在不命中了 → 撤掉（但仍是「自动」来源，下次还能再上）
			if f.AutoHL {
				f.Highlight = ""
				changed = append(changed, f)
			}
			continue
		}
		f.Highlight = color
		f.AutoHL = true
		changed = append(changed, f)
	}
	s.mu.Unlock()

	// ⭐ 必须把改动的会话**重新上屏**：界面上的列表是流式推下来的快照，
	// 只在内核里改字段、不推一次，用户会看到「保存成功但颜色没变」——
	// 而实际上下次抓到新流量时才突然变。走既有 publish 路径（它负责原地更新 + 通知订阅者）。
	//
	// 注意：**不能持着 s.mu 调 publish**（publish 自己会取写锁），所以上面先解锁、收集完再推。
	for _, f := range changed {
		s.publish(f)
	}
	return len(changed)
}

// errAutoHL 是自动高亮配置的错误类型（便于界面区分）。
type autoHLError struct{ msg string }

func (e autoHLError) Error() string { return e.msg }
func errAutoHL(msg string) error    { return autoHLError{msg: msg} }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
