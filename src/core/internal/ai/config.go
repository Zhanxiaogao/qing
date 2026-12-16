package ai

// AI 功能的配置存储（落盘 = config.json 同目录的 ai.json）。
//
// 设计取舍：**内存里的 Config 与磁盘上的 JSON 逐字段一致** ——
// API Key 在内存里就已经是 dpapi 密文，加密/解密只发生在两个边缘：
// ① Update 收到前端传来的**明文** Key 时先加密再存；
// ② ResolveKey 在真正要发请求时解密。
// 这样 Load/Save 不需要任何字段变换，也就不存在「某条路径忘了加密」的漏点。
//
// 为什么单独一个文件而不是塞进 config.json：
// - 与 listui.json 同一理由（见 listui.go 顶部注释）——它是「AI 子系统的偏好」，
// 与抓包/代理设置生命周期不同；
// - ai.json 里会出现密文与多套 profile，塞进 config.json 会让那份文件继续膨胀。
//
// 局部更新契约沿用 /api/listui 与 /api/rewrite/config：**只覆盖请求里真带了的键**
// （指针字段区分「没带」与「显式写成零值」）。

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// 权限三档（与 SPEC §5 一致）。
const (
	PermReadOnly = "readonly" // 只读：只读会话与文件，绝不做任何写/执行
	PermApprove  = "approve"  // 授权：每次写/执行前先弹审批卡
	PermFull     = "full"     // 完全：不再逐次确认（越界写仍需确认）
)

// 工具调用协议模式（SPEC §6.2）。
const (
	ToolModeAuto   = "auto"   // 默认：先试原生 function calling，失败自动降级文本协议
	ToolModeNative = "native" // 强制原生 function calling
	ToolModeText   = "text"   // 强制文本工具协议
)

// AI 生成中再次发送消息的默认处理模式。
const (
	SendModeQueue     = "queue"     // 排队：等待当前回复结束后按序发送
	SendModeInterrupt = "interrupt" // 插队：中断当前回复并立即发送
)

// AIConfigName 是 AI 配置的文件名（落在 config.json 同目录）。
const AIConfigName = "ai.json"

// Profile 是一套模型接入配置。APIKey 全程是密文（除非用户手工写了明文，
// unprotectString 会把无前缀的串当明文放行）。
type Profile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
	Model   string `json:"model"`
	// Models 是同一接入点下可选的模型清单。Model 仍表示「默认模型」；
	// 读接口返回时保证清单包含默认模型。手填清单为空 = 只有默认模型。
	Models      []string          `json:"models,omitempty"`
	APIKey      string            `json:"apiKey,omitempty"`
	ClearKey    bool              `json:"clearKey,omitempty"` // 入参专用：true = 清掉已存的 Key
	Headers     map[string]string `json:"headers,omitempty"`
	ExtraBody   map[string]any    `json:"extraBody,omitempty"`
	Temperature *float64          `json:"temperature,omitempty"`
	MaxTokens   *int              `json:"maxTokens,omitempty"`
	ToolMode    string            `json:"toolMode,omitempty"`
	// Reasoning 是「是否启用思考」：nil = 跟随上游默认（不发 reasoning_effort）；
	// false = 显式关闭（不发该字段；⚠ upstream 标 only_reasoning 的模型关不掉）。
	Reasoning *bool `json:"reasoning,omitempty"`
	// ReasoningEffort 是思考档位（值域来自上游 reasoning_supported_efforts）。
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
}

// AITask 是一条「定时任务」：到点自动跑一次保存好的 prompt，结果写进对话历史。
//
// 两种排期（二选一，`DailyAt` 优先）：
// - `DailyAt` = "HH:MM"（每日一次；当天已跑过就不重复）
// - `EveryMinutes` > 0（每隔 N 分钟一次）
//
// 设计取舍：**不引入 cron 表达式**——本工具的定时任务是「让 AI 定期看一眼」，
// 把排期限制成这两种形态，用户一眼能懂，也避免引入调度依赖。
type AITask struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Prompt    string `json:"prompt"`
	ProfileID string `json:"profileId,omitempty"`
	// Model 是任务指定的模型（空 = 用接入点的默认模型）。
	Model        string `json:"model,omitempty"`
	Permission   string `json:"permission,omitempty"`
	DailyAt      string `json:"dailyAt,omitempty"`
	EveryMinutes int    `json:"everyMinutes,omitempty"`
	Enabled      bool   `json:"enabled"`
	// 运行时状态（由调度器写回，落盘以便界面显示「上次跑没跑成」）。
	LastRun    string `json:"lastRun,omitempty"`
	LastStatus string `json:"lastStatus,omitempty"` // ok | error
	LastError  string `json:"lastError,omitempty"`
}

// Config 是 ai.json 的完整形态。
type Config struct {
	Profiles           []Profile `json:"profiles"`
	ActiveID           string    `json:"activeProfile"`
	DefaultPermission  string    `json:"defaultPermission"`
	SendMode           string    `json:"sendMode,omitempty"`
	WorkDir            string    `json:"workDir"`
	HistoryEnabled     bool      `json:"historyEnabled"`
	MaxSteps           int       `json:"maxSteps"`
	TokenBudget        int       `json:"tokenBudget"`
	ToolOutputLimit    int       `json:"toolOutputLimit"`
	ApprovalTimeoutSec int       `json:"approvalTimeoutSec"`
	// SearchURL 是 web_search 的搜索地址模板（含 `{q}`）。空 = 用内置默认（Bing）。
	// 之所以做成配置：搜索源的可达性因网络而异，写死任何一个都会在某些网络下失效。
	SearchURL string `json:"searchUrl,omitempty"`
	// SearchProvider 选了「官方 API」搜索源时用（tavily|brave|exa），空 = 走网页抓取。
	SearchProvider string `json:"searchProvider,omitempty"`
	// SearchKey 是上面那家搜索服务的 API Key（**落盘为 DPAPI 密文**，与 profile 的 Key 同款）。
	SearchKey string `json:"searchKey,omitempty"`
	// ShowReasoning 控制 AI 窗口是否渲染「思考过程」。nil/true = 显示（默认开）。
	// 关掉后**连那一行都不渲染**（数据仍会收到，只是不显示）。
	ShowReasoning *bool    `json:"showReasoning,omitempty"`
	Tasks         []AITask `json:"tasks,omitempty"`
	// MCPTokenEnabled 是「访问令牌」总开关（设置 → 特性）。
	// 默认 false：端点不校验令牌（qing 的端点默认只在回环地址上监听）。
	MCPTokenEnabled bool `json:"mcpTokenEnabled,omitempty"`
	// MCPTokens 是可命名的访问令牌列表（可多条，各自有名称/掩码/访问记录）。
	// 明文**不落盘**：每条只存 DPAPI 密文。
	MCPTokens []MCPToken `json:"mcpTokens,omitempty"`
	// MCPTokenCipher 是早期版本的单一 token 字段（DPAPI 密文）。
	// **只用于迁移清理**：读到就丢弃。
	MCPTokenCipher string `json:"mcpTokenCipher,omitempty"`
	// AIProxyEnabled / AIProxyPort 是「AI 调试端口」。
	// 独立监听：AI 操控手机时把手机代理指到这个端口，该端口进来的流量天然是
	// ai-driven（不看时间窗、不依赖 AI 自觉），见 internal/proxy/ai_port.go。
	AIProxyEnabled bool `json:"aiProxyEnabled,omitempty"`
	AIProxyPort    int  `json:"aiProxyPort,omitempty"`
}

// MCPToken 是一条访问令牌。
type MCPToken struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Cipher 是明文 token 的 DPAPI 密文（绝不出明文到磁盘）。
	Cipher     string    `json:"cipher"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt,omitempty"`
	UseCount   int64     `json:"useCount,omitempty"`
}

// 护栏默认值（SPEC §6.6；均可被用户在设置里覆盖）。
const (
	DefaultMaxSteps           = 30
	DefaultTokenBudget        = 128000
	DefaultToolOutputLimit    = 64 * 1024
	DefaultApprovalTimeoutSec = 180
)

// withDefaults 把零值填成出厂默认。历史文件缺字段时也能正常工作。
func (c *Config) withDefaults() {
	if c.DefaultPermission == "" {
		c.DefaultPermission = PermApprove
	}
	if !validSendMode(c.SendMode) {
		c.SendMode = SendModeQueue
	}
	// 旧版单一 token（mcpTokenCipher）已废弃：读到就清掉。
	// 定板：访问令牌改为「可命名的多条」，默认关闭，旧 token 不再沿用。
	if c.MCPTokenCipher != "" {
		c.MCPTokenCipher = ""
	}
	if c.MaxSteps <= 0 {
		c.MaxSteps = DefaultMaxSteps
	}
	if c.TokenBudget <= 0 {
		c.TokenBudget = DefaultTokenBudget
	}
	if c.ToolOutputLimit <= 0 {
		c.ToolOutputLimit = DefaultToolOutputLimit
	}
	if c.ApprovalTimeoutSec <= 0 {
		c.ApprovalTimeoutSec = DefaultApprovalTimeoutSec
	}
	if c.Profiles == nil {
		c.Profiles = []Profile{}
	}
}

// Store 是 ai.json 的读写器。零值不可用，必须经 NewStore* 构造。
type Store struct {
	path string
	mu   sync.Mutex
	cfg  *Config
	// mcpTouchedAt 是令牌访问记录上一次落盘的时间（用于节流，见 TouchMCPToken）。
	mcpTouchedAt time.Time
}

// NewStore 用 ai.json 的**完整路径**构造。
func NewStore(path string) *Store { return &Store{path: path} }

// NewStoreInDir 在指定目录下构造（<dir>/ai.json）。
func NewStoreInDir(dir string) *Store {
	if dir == "" {
		return &Store{}
	}
	return &Store{path: filepath.Join(dir, AIConfigName)}
}

// Path 返回落盘路径（空串 = 无配置目录）。
func (s *Store) Path() string { return s.path }

// lock 载入 + 返回配置。调用方必须持有 mu（内部用）。
func (s *Store) configLocked() *Config {
	if s.cfg != nil {
		return s.cfg
	}
	// 出厂默认：**对话历史默认开**。
	// 用「键是否存在」区分「用户选过关」与「老配置/新安装没这个键」——
	// 后者按默认开处理，前者尊重用户存的值（否则用户关不掉）。
	c := &Config{HistoryEnabled: true}
	if s.path != "" {
		if raw, err := os.ReadFile(s.path); err == nil {
			var onDisk Config
			if uerr := json.Unmarshal(raw, &onDisk); uerr != nil {
				// 解析失败**不覆盖**文件（与 listui.go 同一纪律）：
				// 半截 JSON 不能顺带把用户已存的 profile / Key 删掉。
				logf("ai.json 解析失败(%s): %v", s.path, uerr)
			} else {
				c = &onDisk
				var probe map[string]json.RawMessage
				explicit := false
				if json.Unmarshal(raw, &probe) == nil {
					_, explicit = probe["historyEnabled"]
				}
				if !explicit {
					c.HistoryEnabled = true
				}
			}
		}
	}
	c.withDefaults()
	s.cfg = c
	return s.cfg
}

// saveLocked 落盘。调用方必须持有 mu。
func (s *Store) saveLocked() error {
	if s.path == "" {
		return errors.New("没有配置目录，无法保存 AI 配置")
	}
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, data, 0o600)
}

// PublicProfile 是交给前端的 profile 形态：**永不回传明文或密文 Key**，
// 只告诉前端「这个 profile 到底有没有设置 Key」。
type PublicProfile struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	BaseURL     string            `json:"baseUrl"`
	Model       string            `json:"model"`
	Models      []string          `json:"models,omitempty"`
	HasKey      bool              `json:"hasKey"`
	Headers     map[string]string `json:"headers,omitempty"`
	ExtraBody   map[string]any    `json:"extraBody,omitempty"`
	Temperature *float64          `json:"temperature,omitempty"`
	MaxTokens   *int              `json:"maxTokens,omitempty"`
	ToolMode    string            `json:"toolMode,omitempty"`
	// Reasoning 是「是否启用思考」：nil = 跟随上游默认（不发 reasoning_effort）；
	// false = 显式关闭（不发该字段；⚠ upstream 标 only_reasoning 的模型关不掉）。
	Reasoning *bool `json:"reasoning,omitempty"`
	// ReasoningEffort 是思考档位（值域来自上游 reasoning_supported_efforts）。
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
}

// PublicConfig 是交给前端的完整配置（Key 已抹掉）。
type PublicConfig struct {
	Profiles           []PublicProfile `json:"profiles"`
	ActiveID           string          `json:"activeProfile"`
	DefaultPermission  string          `json:"defaultPermission"`
	SendMode           string          `json:"sendMode,omitempty"`
	WorkDir            string          `json:"workDir"`
	HistoryEnabled     bool            `json:"historyEnabled"`
	MaxSteps           int             `json:"maxSteps"`
	TokenBudget        int             `json:"tokenBudget"`
	ToolOutputLimit    int             `json:"toolOutputLimit"`
	ApprovalTimeoutSec int             `json:"approvalTimeoutSec"`
	SearchURL          string          `json:"searchUrl,omitempty"`
	SearchProvider     string          `json:"searchProvider,omitempty"`
	HasSearchKey       bool            `json:"hasSearchKey"`
	ShowReasoning      bool            `json:"showReasoning"`
	Tasks              []AITask        `json:"tasks,omitempty"`
	Configured         bool            `json:"configured"` // 有可用 profile（含 BaseURL + Model）
	// MCPTokenEnabled 是「访问令牌」总开关（设置 → 特性）；默认关。
	MCPTokenEnabled bool `json:"mcpTokenEnabled"`
	// MCPTokenCount 是已创建的令牌条数（只回数量，不回任何明文）。
	MCPTokenCount int `json:"mcpTokenCount"`
}

func toPublic(c *Config) PublicConfig {
	out := PublicConfig{
		ActiveID:           c.ActiveID,
		DefaultPermission:  c.DefaultPermission,
		SendMode:           c.SendMode,
		WorkDir:            c.WorkDir,
		HistoryEnabled:     c.HistoryEnabled,
		MaxSteps:           c.MaxSteps,
		TokenBudget:        c.TokenBudget,
		ToolOutputLimit:    c.ToolOutputLimit,
		ApprovalTimeoutSec: c.ApprovalTimeoutSec,
		SearchURL:          c.SearchURL,
		SearchProvider:     c.SearchProvider,
		HasSearchKey:       c.SearchKey != "",
		ShowReasoning:      c.ShowReasoning == nil || *c.ShowReasoning,
		Profiles:           make([]PublicProfile, 0, len(c.Profiles)),
	}
	for _, p := range c.Profiles {
		out.Profiles = append(out.Profiles, PublicProfile{
			ID: p.ID, Name: p.Name, BaseURL: p.BaseURL, Model: p.Model,
			Models:  PublicModels(p.Model, p.Models),
			HasKey:  p.APIKey != "",
			Headers: p.Headers, ExtraBody: p.ExtraBody,
			Temperature: p.Temperature, MaxTokens: p.MaxTokens, ToolMode: p.ToolMode,
			Reasoning: p.Reasoning, ReasoningEffort: p.ReasoningEffort,
		})
	}
	for _, p := range c.Profiles {
		if p.BaseURL != "" && (p.Model != "" || len(p.Models) > 0) {
			out.Configured = true
			break
		}
	}
	if len(c.Tasks) > 0 {
		out.Tasks = append([]AITask{}, c.Tasks...)
	}
	out.MCPTokenEnabled = c.MCPTokenEnabled
	out.MCPTokenCount = len(c.MCPTokens)
	return out
}

// Snapshot 返回一份可安全交出去的副本（Key 已抹）。
func (s *Store) Snapshot() PublicConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return toPublic(s.configLocked())
}

// ResolveKey 取某个 profile 的**明文** Key（真正要发请求时才调）。找不到 profile 返回空串。
func (s *Store) ResolveKey(id string) (string, error) {
	s.mu.Lock()
	c := s.configLocked()
	var enc string
	found := false
	for _, p := range c.Profiles {
		if p.ID == id {
			enc, found = p.APIKey, true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		return "", fmt.Errorf("profile %q 不存在", id)
	}
	return unprotectString(enc)
}

// GetProfile 返回某个 profile 的**明文 Key 之外的**结构照抄（供构造请求用）。
func (s *Store) GetProfile(id string) (Profile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()
	for _, p := range c.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

// EffectiveProfile 返回当前激活的 profile（未设 ActiveID 时取第一个）。
func (s *Store) EffectiveProfile() (Profile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()
	if len(c.Profiles) == 0 {
		return Profile{}, false
	}
	if c.ActiveID != "" {
		for _, p := range c.Profiles {
			if p.ID == c.ActiveID {
				return p, true
			}
		}
	}
	return c.Profiles[0], true
}

// UpdateInput 是局部更新入参：指针字段区分「没带」与「显式零值」。
type UpdateInput struct {
	Profiles           *[]Profile `json:"profiles"`
	ActiveID           *string    `json:"activeProfile"`
	DefaultPermission  *string    `json:"defaultPermission"`
	SendMode           *string    `json:"sendMode,omitempty"`
	WorkDir            *string    `json:"workDir"`
	HistoryEnabled     *bool      `json:"historyEnabled"`
	MaxSteps           *int       `json:"maxSteps"`
	TokenBudget        *int       `json:"tokenBudget"`
	ToolOutputLimit    *int       `json:"toolOutputLimit"`
	ApprovalTimeoutSec *int       `json:"approvalTimeoutSec"`
	SearchURL          *string    `json:"searchUrl"`
	SearchProvider     *string    `json:"searchProvider"`
	SearchKey          *string    `json:"searchKey"`
	ClearSearchKey     bool       `json:"clearSearchKey,omitempty"`
	ShowReasoning      *bool      `json:"showReasoning"`
	Tasks              *[]AITask  `json:"tasks"`
}

// DecodeUpdate 严格解析请求体并检查「至少带了一个键」。
func DecodeUpdate(raw []byte) (UpdateInput, error) {
	var in UpdateInput
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return in, err
	}
	if in.Profiles == nil && in.ActiveID == nil && in.DefaultPermission == nil && in.SendMode == nil && in.WorkDir == nil &&
		in.HistoryEnabled == nil && in.MaxSteps == nil && in.TokenBudget == nil && in.ToolOutputLimit == nil &&
		in.ApprovalTimeoutSec == nil && in.SearchURL == nil && in.Tasks == nil &&
		in.SearchProvider == nil && in.SearchKey == nil && !in.ClearSearchKey && in.ShowReasoning == nil {
		return in, errors.New("请求体必须至少包含一个可更新字段")
	}
	return in, nil
}

// Update 应用局部更新并落盘，返回更新后的公开配置。
func (s *Store) Update(in UpdateInput) (PublicConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()

	if in.Profiles != nil {
		next, err := mergeProfiles(c.Profiles, *in.Profiles)
		if err != nil {
			return toPublic(c), err
		}
		c.Profiles = next
	}
	if in.ActiveID != nil {
		c.ActiveID = *in.ActiveID
	}
	if in.DefaultPermission != nil {
		if !validPerm(*in.DefaultPermission) {
			return toPublic(c), fmt.Errorf("非法权限档: %q", *in.DefaultPermission)
		}
		c.DefaultPermission = *in.DefaultPermission
	}
	if in.SendMode != nil {
		m := strings.TrimSpace(*in.SendMode)
		if m == "" {
			c.SendMode = SendModeQueue
		} else if !validSendMode(m) {
			return toPublic(c), fmt.Errorf("非法发送模式: %q", *in.SendMode)
		} else {
			c.SendMode = m
		}
	}
	if in.WorkDir != nil {
		c.WorkDir = *in.WorkDir
	}
	if in.HistoryEnabled != nil {
		c.HistoryEnabled = *in.HistoryEnabled
	}
	if in.MaxSteps != nil {
		// 0 = 明确「回到出厂默认」（设置页把数字框清空时提交 0）。
		if *in.MaxSteps == 0 {
			c.MaxSteps = DefaultMaxSteps
		} else {
			c.MaxSteps = clampInt(*in.MaxSteps, 1, 1000)
		}
	}
	if in.TokenBudget != nil {
		if *in.TokenBudget == 0 {
			c.TokenBudget = DefaultTokenBudget
		} else {
			c.TokenBudget = clampInt(*in.TokenBudget, 1000, 10_000_000)
		}
	}
	if in.ToolOutputLimit != nil {
		if *in.ToolOutputLimit == 0 {
			c.ToolOutputLimit = DefaultToolOutputLimit
		} else {
			c.ToolOutputLimit = clampInt(*in.ToolOutputLimit, 1024, 10_000_000)
		}
	}
	if in.ApprovalTimeoutSec != nil {
		// 0 = 明确「用默认值」，与 mcp_bridge.approvalTimeoutOf 的语义对齐。
		// 此前 0/1/3 一律被 clampInt 钳成 5，于是「想设默认」反而拿到 5 秒 ——
		// 两层对 0 的解释不一致（config 这层说 0→5，approvalTimeoutOf 说 0→180）。
		if *in.ApprovalTimeoutSec == 0 {
			c.ApprovalTimeoutSec = DefaultApprovalTimeoutSec
		} else {
			c.ApprovalTimeoutSec = clampInt(*in.ApprovalTimeoutSec, 5, 3600)
		}
	}
	if in.SearchURL != nil {
		c.SearchURL = strings.TrimSpace(*in.SearchURL)
	}
	if in.SearchProvider != nil {
		p := strings.TrimSpace(*in.SearchProvider)
		if p != "" && !ValidSearchProvider(p) {
			return toPublic(c), fmt.Errorf("非法搜索源: %q（可选 %v）", p, SearchProviderIDs())
		}
		c.SearchProvider = p
	}
	switch {
	case in.ClearSearchKey:
		c.SearchKey = ""
	case in.SearchKey != nil && *in.SearchKey != "":
		enc, err := protectString(*in.SearchKey)
		if err != nil {
			return toPublic(c), err
		}
		c.SearchKey = enc
	}
	if in.ShowReasoning != nil {
		v := *in.ShowReasoning
		c.ShowReasoning = &v
	}
	if in.Tasks != nil {
		next, err := mergeTasks(c.Tasks, *in.Tasks)
		if err != nil {
			return toPublic(c), err
		}
		c.Tasks = next
	}
	if err := s.saveLocked(); err != nil {
		return toPublic(c), err
	}
	return toPublic(c), nil
}

// mergeProfiles 用入参覆盖现有 profile 列表，逐条按 ID 处理明文 Key：
// - ClearKey → 清掉 Key；
// - APIKey 非空 → 当作**明文**加密后存；
// - APIKey 为空且不 ClearKey → 保留该 ID 已存的密文（前端不回传 Key 的自然结果）。
//
// ID 为空时分配一个新的（供「新建 profile」用）。
func mergeProfiles(old []Profile, incoming []Profile) ([]Profile, error) {
	oldKey := make(map[string]string, len(old))
	oldModels := make(map[string][]string, len(old))
	for _, p := range old {
		oldKey[p.ID] = p.APIKey
		oldModels[p.ID] = p.Models
	}
	out := make([]Profile, 0, len(incoming))
	used := map[string]bool{}
	for i := range incoming {
		p := incoming[i]
		if strings.TrimSpace(p.ID) == "" {
			p.ID = newProfileID(used)
		}
		if used[p.ID] {
			return nil, fmt.Errorf("profile id 重复: %q", p.ID)
		}
		used[p.ID] = true
		switch {
		case p.ClearKey:
			p.APIKey = ""
		case p.APIKey != "":
			enc, err := protectString(p.APIKey)
			if err != nil {
				return nil, err
			}
			p.APIKey = enc
		default:
			p.APIKey = oldKey[p.ID] // 保留原密文（可能是空）
		}
		p.ClearKey = false
		if p.Models == nil {
			// 旧前端（或不带该字段的调用方）保存时不该抹掉已有清单。
			p.Models = oldModels[p.ID]
		}
		p.Models = normalizeModels(p.Models)
		if p.Model != "" {
			p.Models = PublicModels(p.Model, p.Models)
		}
		if p.ToolMode != "" && !validToolMode(p.ToolMode) {
			return nil, fmt.Errorf("非法工具协议模式: %q", p.ToolMode)
		}
		out = append(out, p)
	}
	return out, nil
}

// ---- 模型清单----

const (
	maxModelNameLen     = 128
	maxModelsPerProfile = 200
)

// normalizeModels 去空、trim、去重（保序）、限制单条长度。
func normalizeModels(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if r := []rune(s); len(r) > maxModelNameLen {
			s = string(r[:maxModelNameLen])
		}
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// PublicModels 返回给前端的清单：默认模型排第一，其余去重保序。
func PublicModels(def string, list []string) []string {
	def = strings.TrimSpace(def)
	out := make([]string, 0, len(list)+1)
	seen := make(map[string]bool, len(list)+1)
	if def != "" {
		out = append(out, def)
		seen[def] = true
	}
	for _, m := range normalizeModels(list) {
		if seen[m] {
			continue
		}
		seen[m] = true
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// UpdateProfileModels 在 store 锁内追加 / 删除某个 profile 的模型清单。
//
// 为什么不复用 /api/ai/config：那里的 profiles 是**整表覆盖**，
// 两个窗口（AI 窗口 + 设置窗）同时改会互相覆盖。这里只做读改写局部字段。
func (s *Store) UpdateProfileModels(id string, add, remove []string) (PublicConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()
	idx := -1
	for i := range c.Profiles {
		if c.Profiles[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return toPublic(c), fmt.Errorf("profile %q 不存在", id)
	}
	p := &c.Profiles[idx]
	list := PublicModels(p.Model, p.Models)
	rem := make(map[string]bool, len(remove))
	for _, x := range normalizeModels(remove) {
		rem[x] = true
	}
	if p.Model != "" && rem[strings.TrimSpace(p.Model)] {
		return toPublic(c), fmt.Errorf("默认模型不能删除：%s", p.Model)
	}
	next := make([]string, 0, len(list)+len(add))
	for _, m := range list {
		if !rem[m] {
			next = append(next, m)
		}
	}
	for _, m := range normalizeModels(add) {
		dup := false
		for _, x := range next {
			if x == m {
				dup = true
				break
			}
		}
		if !dup {
			next = append(next, m)
		}
	}
	if len(next) == 0 {
		return toPublic(c), fmt.Errorf("模型清单不能为空")
	}
	if len(next) > maxModelsPerProfile {
		return toPublic(c), fmt.Errorf("模型太多（上限 %d）", maxModelsPerProfile)
	}
	if p.Model == "" {
		p.Model = next[0] // 第一次添加时顺带当作默认模型
	}
	p.Models = PublicModels(p.Model, next)
	if err := s.saveLocked(); err != nil {
		return toPublic(c), err
	}
	return toPublic(c), nil
}

// mergeTasks 规范化任务表：补 id、校验排期/权限，并**保留调用方没带的运行时状态**
// （LastRun/LastStatus/LastError 由调度器写；界面通常不回传 ⇒ 不带就沿用旧值）。
func mergeTasks(old []AITask, incoming []AITask) ([]AITask, error) {
	oldByID := make(map[string]AITask, len(old))
	for _, t := range old {
		oldByID[t.ID] = t
	}
	out := make([]AITask, 0, len(incoming))
	used := map[string]bool{}
	for _, t := range incoming {
		if strings.TrimSpace(t.ID) == "" {
			t.ID = newTaskID(used)
		}
		if used[t.ID] {
			return nil, fmt.Errorf("任务 id 重复: %q", t.ID)
		}
		used[t.ID] = true
		if strings.TrimSpace(t.Prompt) == "" {
			return nil, fmt.Errorf("任务 %s 的 prompt 不能为空", t.ID)
		}
		if t.Permission != "" && !validPerm(t.Permission) {
			return nil, fmt.Errorf("任务 %s 权限档非法: %q", t.ID, t.Permission)
		}
		if t.DailyAt != "" && !validDailyAt(t.DailyAt) {
			return nil, fmt.Errorf("任务 %s 的 dailyAt 必须是 HH:MM", t.ID)
		}
		if t.DailyAt == "" && t.EveryMinutes <= 0 {
			return nil, fmt.Errorf("任务 %s 需要 dailyAt 或 everyMinutes 之一", t.ID)
		}
		if prev, ok := oldByID[t.ID]; ok {
			if t.LastRun == "" {
				t.LastRun = prev.LastRun
			}
			if t.LastStatus == "" {
				t.LastStatus = prev.LastStatus
			}
			if t.LastError == "" {
				t.LastError = prev.LastError
			}
		}
		out = append(out, t)
	}
	return out, nil
}

func validDailyAt(s string) bool {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return false
	}
	h, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	m, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	return err1 == nil && err2 == nil && h >= 0 && h < 24 && m >= 0 && m < 60
}

func newTaskID(used map[string]bool) string {
	for i := 1; ; i++ {
		id := fmt.Sprintf("t%d", i)
		if !used[id] {
			return id
		}
	}
}

// ResolveSearchKey 取搜索源的**明文** Key（真正要发请求时才调）。没配则返回空串。
func (s *Store) ResolveSearchKey() (string, error) {
	s.mu.Lock()
	enc := s.configLocked().SearchKey
	s.mu.Unlock()
	return unprotectString(enc)
}

// TaskByID 取一条任务。
func (s *Store) TaskByID(id string) (AITask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.configLocked().Tasks {
		if t.ID == id {
			return t, true
		}
	}
	return AITask{}, false
}

// MarkTaskRun 写回任务的上次运行状态（调度器用）。
func (s *Store) MarkTaskRun(id, status, errMsg string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()
	for i := range c.Tasks {
		if c.Tasks[i].ID == id {
			c.Tasks[i].LastRun = at.Format(time.RFC3339)
			c.Tasks[i].LastStatus = status
			c.Tasks[i].LastError = errMsg
			return s.saveLocked()
		}
	}
	return fmt.Errorf("任务不存在: %s", id)
}

// TaskDue 判断任务在 now 是否该跑（调度器每半分钟问一次）。
func TaskDue(t AITask, lastRun time.Time, now time.Time) bool {
	if !t.Enabled {
		return false
	}
	if strings.TrimSpace(t.DailyAt) != "" {
		parts := strings.Split(strings.TrimSpace(t.DailyAt), ":")
		if len(parts) != 2 {
			return false
		}
		h, _ := strconv.Atoi(strings.TrimSpace(parts[0]))
		m, _ := strconv.Atoi(strings.TrimSpace(parts[1]))
		if now.Hour() != h || now.Minute() != m {
			return false // 只在那一分钟窗口内触发
		}
		return lastRun.Format("2006-01-02") != now.Format("2006-01-02")
	}
	if t.EveryMinutes > 0 {
		if lastRun.IsZero() {
			return true
		}
		return now.Sub(lastRun) >= time.Duration(t.EveryMinutes)*time.Minute
	}
	return false
}

func validPerm(v string) bool {
	return v == PermReadOnly || v == PermApprove || v == PermFull
}

func validSendMode(v string) bool {
	return v == SendModeQueue || v == SendModeInterrupt
}

func validToolMode(v string) bool {
	return v == ToolModeAuto || v == ToolModeNative || v == ToolModeText
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func newProfileID(used map[string]bool) string {
	for i := 1; ; i++ {
		id := fmt.Sprintf("p%d", i)
		if !used[id] {
			return id
		}
	}
}

// writeFileAtomic 同目录临时文件 → fsync → rename（读者只会看到完整内容）。
// 与 uisrv.atomicWriteFile 同款，但本包不依赖 uisrv，故自带一份。
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".ai-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
