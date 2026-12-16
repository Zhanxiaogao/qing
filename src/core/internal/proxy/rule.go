package proxy

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
)

// Rule 是一条重写规则。Kind 为 "request" 或 "response"。
// 匹配逻辑：Method 为空表示任意方法，URLPattern 用子串匹配（可扩展为正则）。
//
// 字段说明（对齐编辑面板）：
// - Name ：规则名称（展示用，可空）
// - MatchType ：匹配类型 any | host | url | regex（空=按 urlPattern 子串匹配，兼容旧数据）
// - WildcardEnabled ：是否启用通配符（* / ?），默认启用
// - BodyType ：编辑器内容类型 text | json | xml | html（仅影响编辑体验）
// - Target ：header | body | url | status（请求/响应行、头、体）
type Rule struct {
	ID         string `json:"id"`
	Enabled    bool   `json:"enabled"`
	Kind       string `json:"kind"`       // request | response
	Method     string `json:"method"`     // 空 = 任意
	URLPattern string `json:"urlPattern"` // 子串/通配符匹配
	Target     string `json:"target"`     // header | body | url | status
	HeaderName string `json:"headerName"`
	Value      string `json:"value"` // 替换/设置的值
	Op         string `json:"op"`    // set | remove | replace
	// BodyMatch / BodyReplace 用于 body 重写（BUG-5 关联修复）：
	// 原实现把 URLPattern 当成「被替换文本」使用，导致 body 规则实际上永远不生效
	// （URL 匹配串不可能出现在正文里）。现在 body 的查找/替换文本独立成字段，
	// 未提供 BodyMatch 时按「整体覆盖」处理（等价于 set）。
	BodyMatch       string `json:"bodyMatch,omitempty"`
	BodyReplace     string `json:"bodyReplace,omitempty"`
	Name            string `json:"name,omitempty"`
	MatchType       string `json:"matchType,omitempty"`
	WildcardEnabled *bool  `json:"wildcardEnabled,omitempty"`
	BodyType        string `json:"bodyType,omitempty"`

	// Filter 是过滤表达式。
	//
	// 语义：**非空时优先于 Method / URLPattern / MatchType**；
	// 为空时完全走旧字段，保证历史配置行为逐字节不变（零迁移成本）。
	//
	// 为什么单独加一个字段而不是把 URLPattern 扩成表达式：
	// URLPattern 是**被替换文本以外**的必填匹配项，历史上已被大量配置使用，
	// 直接改语义会让老配置在新版里静默失配（比报错更糟）。
	// 加新字段则"老配置照旧、新能力显式启用"，两边都不牺牲。
	Filter string `json:"filter,omitempty"`

	// Folder 是所属文件夹名。
	// 用 omitempty 保证旧配置序列化后不多个空字段，老规则读回来就是「根目录」。
	Folder string `json:"folder,omitempty"`

	// 以下为「先选重写类型」模型新增。
	//
	// Type 为空表示旧版「单目标规则」（由 Target 驱动，历史配置全部走这条路径，保持兼容）；
	// 非空时按类型语义整体处理，此时 Target 仅作展示用、不参与生效判断。
	// redirect（重定向）/ replaceRequest（替换请求）/ replaceResponse（替换响应）
	// / modifyRequest（修改请求）/ modifyResponse（修改响应），后四种待实现。
	//
	// 替换响应规则的三部分内容各自独立，字段为空即表示该部分不参与替换
	// （对应编辑器三个页签上的状态点：有内容=绿点）：
	// - StatusValue ：响应行，状态码数字（如 "403"），仅接受 100~599
	// - HeadersValue：响应头，每行一条 "Name: Value"
	// - BodyValue ：响应体，整体替换为这段内容
	Type         string `json:"type,omitempty"`
	StatusValue  string `json:"statusValue,omitempty"`
	HeadersValue string `json:"headersValue,omitempty"`
	BodyValue    string `json:"bodyValue,omitempty"`

	// 三部分各自的「是否启用」（ 新增：新建规则时默认全部未启用，
	// 在编辑器里点「启用」才编辑该部分）。
	//
	// 为什么要独立于「字段是否为空」：在响应头「整体替换」语义下，
	// **启用响应头 + 内容留空** 是有意义的（= 把全部响应头删掉），
	// 光看空值表达不出来。用 *bool 是为了兼容旧数据：
	// nil = 老规则没这个标志 → 退回「有内容即视为启用」的旧行为。
	StatusOn  *bool `json:"statusOn,omitempty"`
	QueryOn   *bool `json:"queryOn,omitempty"` // 修改请求：「参数」页签是否启用（nil = 旧规则按该部位有修改项兼容启用）
	HeadersOn *bool `json:"headersOn,omitempty"`
	BodyOn    *bool `json:"bodyOn,omitempty"`

	// ---- R3：重定向 / 替换请求 / 修改类的字段 ----
	// 见 SPEC/ref §7
	// 全部 omitempty：老配置序列化后不会多出空字段，读回来仍是旧语义。
	RedirectTo      string     `json:"redirectTo,omitempty"`      // 重定向目标（`/*` 结尾 = 目录匹配）
	RedirectExclude string     `json:"redirectExclude,omitempty"` // 排除 URL（可选）
	PreserveHost    bool       `json:"preserveHost,omitempty"`    // 保留原 Host 头
	ReqMethod       string     `json:"reqMethod,omitempty"`       // 替换请求：方法
	ReqPath         string     `json:"reqPath,omitempty"`         // 替换请求：路径（可带查询串）
	Mods            []ModifyOp `json:"mods,omitempty"`            // 修改类：操作列表（按顺序执行）
}

// SetRulesE 先将重写规则原子落盘，落盘成功后再更新内存与匹配缓存。
// 这样磁盘写入失败时内存与磁盘保持一致，不会出现界面报错但规则已在内存生效的分裂状态。
func (s *Server) SetRulesE(rules []*Rule) error {
	if err := s.persistRulesE(rules); err != nil {
		return err
	}
	s.mu.Lock()
	s.rules = rules
	s.mu.Unlock()
	// 只读快照要同时考虑「重写总开关」与「每条规则自身的启用位」，
	// 统一交给 rebuildRulesCache（它读 rwStore + s.rules）——
	// 注意必须先释放 s.mu 再调用，它内部要加读锁。
	s.rebuildRulesCache()
	return nil
}

// SetRules 全量替换重写规则（兼容无需检查持久化结果的内部调用与单测）。
func (s *Server) SetRules(rules []*Rule) {
	s.mu.Lock()
	s.rules = rules
	s.mu.Unlock()
	s.rebuildRulesCache()

	_ = s.persistRulesE(rules)
}

// Rules 返回**全部**重写规则的快照（含被停用的、以及总开关关闭时的全部规则）。
//
// 严重数据丢失修复：本函数原先直接返回 snapshotRules，
// 而 snapshotRules 读的是 rulesCache —— 那是给抓包匹配用的**活跃子集**
// （只含「总开关开 && 单条 enabled」的规则，见 rebuildRulesCache）。
// 于是 GET /api/rules 会这样返回：
// - 总开关关闭时 → 空数组
// - 总开关开着但有停用规则 → 只返回启用的那几条
//
// 前端把 GET 的结果当成「全部规则」灌进内存，而它保存时是整包 PUT /api/rules
// （任何一次编辑：重命名 / 启停 / 移动 / 新建 / 导入 / 切总开关都会触发），
// 被过滤掉的那些规则就在磁盘上被**永久删除**了。
// 用户现象：「关过一次启用重写，重写规则就全没了」。
//
// 因此这里必须返回 s.rules 的完整副本；匹配路径继续用 snapshotRules/rulesCache，
// 两者语义不同、不能混用。
func (s *Server) Rules() []*Rule {
	s.mu.RLock()
	out := append([]*Rule(nil), s.rules...)
	s.mu.RUnlock()
	if out == nil {
		// nil slice 会被序列化成 JSON null，前端对其取 .length 会抛异常
		out = []*Rule{}
	}
	return out
}

// rulesFilePath 返回规则持久化文件路径（与证书同目录，随绿色版一起携带）。
func (s *Server) rulesFilePath() string {
	if s.certMgr == nil {
		return "rules.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "rules.json"
	}
	return filepath.Join(dir, "rules.json")
}

// LoadRules 从磁盘载入规则（应用启动时调用）。文件不存在时静默返回。
func (s *Server) LoadRules() []*Rule {
	path := s.rulesFilePath()
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var rules []*Rule
	if err := json.Unmarshal(data, &rules); err != nil {
		log.Printf("规则文件解析失败(%s): %v", path, err)
		return nil
	}
	if rules == nil {
		return nil
	}
	// 直接装载内存态，不再触发落盘（避免启动时无意义写盘）。
	// 快照统一由 rebuildRulesCache 建（同时考虑重写总开关）。
	s.mu.Lock()
	s.rules = rules
	s.mu.Unlock()
	s.rebuildRulesCache()
	log.Printf("已载入 %d 条重写规则", len(rules))
	return rules
}

// keepPrevAsBak 在覆盖前，把上一份文件另存为 <path>.bak（仅一份，滚动覆盖）。
//
// 为什么要这么做：规则/配置是「整包 PUT」模型，一旦前端因为任何原因
// （接口返回被过滤过的子集、内存态没载入成功、异常分支把数组清空……）拿空数组写回来，
// 磁盘上就是**不可逆**的丢失。留一份上一版，出事至少还能手工捞回来。
// 失败只记日志：备份属于兜底，绝不能因此挡住正常的保存。
func keepPrevAsBak(path string) {
	prev, err := os.ReadFile(path)
	if err != nil || len(prev) == 0 {
		return // 首次落盘没有上一份，正常
	}
	if err := os.WriteFile(path+".bak", prev, 0o644); err != nil {
		log.Printf("备份上一版失败(%s.bak): %v", path, err)
	}
}

// persistRulesE 将规则原子写入磁盘并保留上一份 .bak 备份，返回序列化或写盘错误。
func (s *Server) persistRulesE(rules []*Rule) error {
	data, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		log.Printf("规则序列化失败: %v", err)
		return err
	}
	return writeJSONAtomicE(s.rulesFilePath(), data)
}

// SetMaxFlows 设置会话列表最大保留条数。n<0 归一为 0（=不限制）；n==0 表示永不淘汰。
//
// 为什么用 s.mu 而不是像 bodySizeLimit 那样用 atomic：
// maxFlows 的**唯一读取点**是 publish —— 在那里它与 flows 切片长度一起、在同一把
// s.mu 临界区内被读写。走同一把锁可保证「上限值」与「切片长度」永远一致；
// 若改用 atomic，则必须在 publish 里先 Load 到局部变量再比较，否则会读到与
// 切片长度不匹配的瞬时值（本可行但无必要，加锁更直白）。
func (s *Server) SetMaxFlows(n int) {
	if n < 0 {
		n = 0
	}
	s.mu.Lock()
	s.maxFlows = n
	s.mu.Unlock()
}
