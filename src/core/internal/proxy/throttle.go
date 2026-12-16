package proxy

// 网速限制 / 网络环境模拟。
//
// 网络限速配置模型：
// · 单条规则 = 域名（支持 * 与 ? 通配）+ 限速模式；
// · 模式：10 个内置预设 + 自定义 + 延迟放行；内置预设的带宽/延迟/丢包为内存常量，不落盘；
// · 带宽按区间定义，每次建连时在上下界内随机采样实际速率；
// · 延迟是每次读到/写到数据块时的最低延迟（ 修正：读到 0 字节不再计延迟，
// 否则一次小请求会被连接层的多次空读/小读放大 6 倍，见 throttle_test.go 的放大用例）；
// · 丢包是**每请求掷一次**，命中后按模式分两档：只有「离线（无响应）」预设挂住不响应，
// 其余（「离线（断开）」/ 弱网 / 2G / 自定义）命中即断开连接
// （ 定板：此前命中回 502，是「网关挂了」的假信号； 定板：
// 挂住改成预设专属，自定义 100% 归断开； 修正的是掷骰粒度：
// 标称 10% 实测 1KB 响应 35%、1MB 响应 100% 失败 —— 与「丢包率」这个标签语义不符）；
// · 同一时刻仅允许激活一条限速规则（单选语义）。
//
// 落点分两层：
// · **连接层**（gate.go dialWithMap → throttleConn）：带宽（令牌桶）与「每数据块延迟」，
// 一次覆盖上传（Write）与下载（Read），h1 / h2 / 重发全部走同一份 transport；
// · **请求层**（throttle_flow.go，4 个 HTTP 入口各两处）：丢包掷骰 + 「延迟放行」的
// 请求/响应整段等待。请求层才拿得到「一个请求」的边界，所以丢包与延迟放行都在这里。
// 刻意没做的边界（记录在案，别当成已支持）：
// · WebSocket 帧转发（wsrelay.go 自己 io.Copy）不受限（101 握手完成后的帧不经过这里）；
// · 未解密隧道（blindTunnel）不受限；
// · 本地映射（Map Local 直接回文件）不经过上游，因此不掷丢包、不加延迟放行。

import (
	"context"
	"encoding/json"
	"log"
	"math"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/time/rate"
)

// 预设模式标识（与前端下拉、落盘 JSON 共用；不要改字符串）。
const (
	// ThrottleOffline 是「离线（无响应）」：丢包 100%，**挂住不发任何字节**，
	// 等客户端自己超时。
	ThrottleOffline = "offline"
	// ThrottleOfflineDrop 是「离线（断开）」内置预设：
	// 数值同样是丢包 100%，但命中即**断开连接**（不发状态码），用于稳定验证断连逻辑。
	ThrottleOfflineDrop = "offline-drop"
	ThrottleBad         = "bad"
	ThrottleSlow        = "slow"
	ThrottleFast        = "fast"
	Throttle2G          = "2g"
	Throttle3G          = "3g"
	Throttle4G          = "4g"
	Throttle5G          = "5g"
	ThrottleWiFi        = "wifi"
	ThrottleCustom      = "custom"
	// ThrottleDelay 是「延迟放行」：按请求整段等待，不受带宽/丢包影响。
	// 它不是内置预设（没有固定数值），但和自定义一样可以由用户编辑。
	ThrottleDelay = "delay"
	// ThrottleMinDur 是「最小耗时」：一次请求从到达代理到写响应头至少 N 毫秒，
	// 不足才补齐、已超过则不再等（与「延迟放行」的"每次都追加"相反）。
	ThrottleMinDur = "mindur"
)

// 设备范围（ThrottleConfig.DeviceScope / ThrottleProfile.DeviceScope）。
//
// 老配置没有这两个字段 ⇒ 零值 "" 必须保持「全部设备」的原语义：
// · 全局："": 全部设备；all: 全部设备；selected: 只对 DeviceIDs 里的设备生效；
// · 规则：""/inherit: 跟随全局；all: 覆盖成全部设备；selected: 只对规则自己的 DeviceIDs。
const (
	// ThrottleDeviceAll 表示不限设备（含后续新接入的设备）。
	ThrottleDeviceAll = "all"
	// ThrottleDeviceSelected 表示只对 DeviceIDs 白名单里的设备生效。
	ThrottleDeviceSelected = "selected"
	// ThrottleDeviceInherit 是规则专用值：跟随全局的设备范围。
	ThrottleDeviceInherit = "inherit"
)

// 匹配维度（ThrottleProfile.Match）。
//
// 用户定板：下拉里只给「域名 / 路径」两项，**二选一**（不再同时要求主机+路径）。
// 旧的 "url"（主机 AND 路径）只作为**既有数据的兼容值**保留：UI 不再新建，
// 但老规则照旧按「主机且路径」命中，编辑时原样存回。
const (
	// ThrottleMatchHost 仅匹配主机名（默认模式）。
	ThrottleMatchHost = "host"
	// ThrottleMatchPath 只比路径，**主机不参与**（任意主机都算）。
	// 只开放给 HTTP 层的 delay / mindur —— 带宽与每块延迟在连接层，做不到按路径。
	ThrottleMatchPath = "path"
	// ThrottleMatchURL 是旧值：主机 AND 路径（仅兼容既有数据，UI 不再新建）。
	ThrottleMatchURL = "url"
)

// DelayRange 是一段「延迟放行」的等待区间（毫秒）。
//
// MinMs == MaxMs 即固定值；Range 的随机在**每个请求**上取一次，
// 与带宽「每次建连取一次」同款思路：单次请求内稳定，请求之间可抖动。
type DelayRange struct {
	MinMs int `json:"minMs"`
	MaxMs int `json:"maxMs"`
}

// Duration 返回本次要等待的时长（区间内随机）。
func (d DelayRange) Duration() time.Duration {
	lo, hi := d.MinMs, d.MaxMs
	if lo < 0 {
		lo = 0
	}
	if hi < lo {
		hi = lo
	}
	if hi > throttleDelayMaxMs {
		hi = throttleDelayMaxMs
	}
	if lo > throttleDelayMaxMs {
		lo = throttleDelayMaxMs
	}
	ms := lo
	if hi > lo {
		ms = lo + rand.Intn(hi-lo+1)
	}
	return time.Duration(ms) * time.Millisecond
}

// throttleDelayMaxMs 是单阶段延迟的上限（5 分钟）：再长基本等于挂死请求，
// 而且会长时间占住一条客户端连接。
const throttleDelayMaxMs = 300000

// ThrottleSpec 是**一个方向**的网络参数。
//
// MinKbps/MaxKbps 单位为 kbps（千比特每秒）：前端面板按 Mbps 展示，
// 但 2G/3G 的 240kbps 用 Mbps 表示会是 0.24，落盘用 kbps 更稳、也避免浮点展示误差。
type ThrottleSpec struct {
	MinKbps   float64 `json:"minKbps"`
	MaxKbps   float64 `json:"maxKbps"`
	LatencyMs int     `json:"latencyMs"`
	// Loss 是丢包概率（0~1）。1 = 全部命中（挂住无响应，等同离线）。
	Loss float64 `json:"loss"`
}

// ThrottlePreset 表示一条内置弱网/带宽预设参数。
type ThrottlePreset struct {
	Mode string       `json:"mode"`
	Name string       `json:"name"`
	Up   ThrottleSpec `json:"up"`
	Down ThrottleSpec `json:"down"`
}

// ThrottlePresets 定义全部 10 项内置弱网预设，数组顺序即界面下拉展示顺序。
// 其中 `offline` 模拟挂起无响应，`offline-drop` 模拟命中即断开连接。
var ThrottlePresets = []ThrottlePreset{
	{Mode: ThrottleOffline, Name: "离线（无响应）",
		Up:   ThrottleSpec{MinKbps: 0, MaxKbps: 0, LatencyMs: 0, Loss: 1},
		Down: ThrottleSpec{MinKbps: 0, MaxKbps: 0, LatencyMs: 0, Loss: 1}},
	{Mode: ThrottleOfflineDrop, Name: "离线（断开）",
		Up:   ThrottleSpec{MinKbps: 0, MaxKbps: 0, LatencyMs: 0, Loss: 1},
		Down: ThrottleSpec{MinKbps: 0, MaxKbps: 0, LatencyMs: 0, Loss: 1}},
	{Mode: ThrottleBad, Name: "弱网",
		Up:   ThrottleSpec{MinKbps: 0, MaxKbps: 1000, LatencyMs: 1000, Loss: 0.10},
		Down: ThrottleSpec{MinKbps: 0, MaxKbps: 1000, LatencyMs: 1000, Loss: 0.10}},
	{Mode: ThrottleSlow, Name: "较慢",
		Up:   ThrottleSpec{MinKbps: 1000, MaxKbps: 5000, LatencyMs: 100, Loss: 0},
		Down: ThrottleSpec{MinKbps: 1000, MaxKbps: 5000, LatencyMs: 100, Loss: 0}},
	{Mode: ThrottleFast, Name: "较快",
		Up:   ThrottleSpec{MinKbps: 5000, MaxKbps: 20000, LatencyMs: 30, Loss: 0},
		Down: ThrottleSpec{MinKbps: 5000, MaxKbps: 20000, LatencyMs: 30, Loss: 0}},
	{Mode: Throttle2G, Name: "2G",
		Up:   ThrottleSpec{MinKbps: 0, MaxKbps: 240, LatencyMs: 1200, Loss: 0.025},
		Down: ThrottleSpec{MinKbps: 0, MaxKbps: 200, LatencyMs: 1200, Loss: 0.025}},
	{Mode: Throttle3G, Name: "3G",
		Up:   ThrottleSpec{MinKbps: 0, MaxKbps: 780, LatencyMs: 400, Loss: 0},
		Down: ThrottleSpec{MinKbps: 0, MaxKbps: 330, LatencyMs: 400, Loss: 0}},
	{Mode: Throttle4G, Name: "4G",
		Up:   ThrottleSpec{MinKbps: 30000, MaxKbps: 50000, LatencyMs: 50, Loss: 0},
		Down: ThrottleSpec{MinKbps: 5000, MaxKbps: 10000, LatencyMs: 50, Loss: 0}},
	{Mode: Throttle5G, Name: "5G",
		Up:   ThrottleSpec{MinKbps: 40000, MaxKbps: 70000, LatencyMs: 0, Loss: 0},
		Down: ThrottleSpec{MinKbps: 7000, MaxKbps: 15000, LatencyMs: 0, Loss: 0}},
	{Mode: ThrottleWiFi, Name: "Wi-Fi",
		Up:   ThrottleSpec{MinKbps: 25000, MaxKbps: 40000, LatencyMs: 0, Loss: 0},
		Down: ThrottleSpec{MinKbps: 15000, MaxKbps: 30000, LatencyMs: 0, Loss: 0}},
}

// ThrottlePresetOf 按 mode 取预设（找不到返回 false）。
func ThrottlePresetOf(mode string) (ThrottlePreset, bool) {
	for _, p := range ThrottlePresets {
		if p.Mode == mode {
			return p, true
		}
	}
	return ThrottlePreset{}, false
}

// ThrottleProfile 是一条网速限制规则。
type ThrottleProfile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Host 是域名匹配串，支持 * 与 ?（复用 hostPatternMatch）；必填（空串的规则不参与匹配）。
	Host string `json:"host"`
	// Mode 是预设标识；custom 时读 Up/Down；delay 时读 ReqDelay/RespDelay。
	Mode string `json:"mode"`
	// Up/Down 只在 Mode=="" / "custom" 时生效（预设模式的参数以内置表为准，避免配置漂移）。
	Up   ThrottleSpec `json:"up"`
	Down ThrottleSpec `json:"down"`
	// Loss 是规则级丢包率（0~1），每个请求掷一次。
	// 旧配置里散在 Up.Loss/Down.Loss 上的值由 LossRate 兜底读取（见该方法）。
	Loss float64 `json:"loss"`
	// ReqDelay/RespDelay 是「延迟放行」的请求前 / 响应前等待区间，仅 Mode=="delay" 时生效。
	ReqDelay  DelayRange `json:"reqDelay"`
	RespDelay DelayRange `json:"respDelay"`
	// MinDuration 是「最小耗时」的总时长下限区间（毫秒），仅 Mode=="mindur" 时生效。
	// 起点 = 请求到达代理，补齐点 = 写响应头之前；已超过下限则不再等待。
	MinDuration DelayRange `json:"minDuration"`
	// Match 是匹配维度："host"（默认，只比主机）、"path"（只比路径，主机不参与）
	// 或 "url"（旧值：主机 AND 路径，仅兼容既有数据）。
	// path / url 只开放给 HTTP 层的模式（delay / mindur）—— 带宽与每块延迟在连接层，
	// 一条连接承载多个请求，做不到按路径，wrapThrottleProfile 会直接跳过这两类规则。
	Match string `json:"match,omitempty"`
	// Path 是 Match=="path" / "url" 时的路径模式（不含 query，与重写规则同一套匹配语义）。
	Path string `json:"path,omitempty"`
	// Wildcard 是路径维度的「通配符」开关（与重写规则编辑器的开关同义）：
	// 缺省 / true = 含 `*` / `?` 时走通配，否则子串；false = 一律按字面量子串。
	// 只作用于路径；域名维度恒按 hostPatternMatch（`*` 通配 + 网段）。
	Wildcard *bool `json:"wildcard,omitempty"`
	// DeviceScope 是该规则的设备范围："" / inherit 跟随全局，all 不限设备，
	// selected 只对 DeviceIDs 生效。缺省（老配置）= 跟随全局。
	DeviceScope string `json:"deviceScope,omitempty"`
	// DeviceIDs 是 DeviceScope==selected 时的设备白名单（mac:<mac> / ip:<ip>）。
	DeviceIDs []string `json:"deviceIds,omitempty"`
}

// ThrottleConfig 对应 certs/throttle.json。
type ThrottleConfig struct {
	Enabled  bool              `json:"enabled"`
	Profiles []ThrottleProfile `json:"profiles"`
	// Index 是当前激活的规则下标（-1 表示未启用）。
	Index int `json:"index"`
	// DeviceScope 是全局设备范围："" / all 不限设备（老配置默认），selected 只对 DeviceIDs 生效。
	DeviceScope string `json:"deviceScope,omitempty"`
	// DeviceIDs 是全局 DeviceScope==selected 时的设备白名单。
	DeviceIDs []string `json:"deviceIds,omitempty"`
}

// resolveEffectiveDeviceScope 解析一条规则**实际生效**的设备范围与白名单。
//
// 规则 ""/inherit → 继承全局；all → 全部设备（白名单无意义，返回空）；
// selected → 规则自己的白名单。全局 ""（老配置）/all/任何非法值一律归一成 all。
func resolveEffectiveDeviceScope(cfg *ThrottleConfig, p *ThrottleProfile) (string, []string) {
	globalScope := ThrottleDeviceAll
	var globalIDs []string
	if cfg != nil && strings.TrimSpace(cfg.DeviceScope) == ThrottleDeviceSelected {
		globalScope = ThrottleDeviceSelected
		globalIDs = cfg.DeviceIDs
	}
	if p == nil {
		return globalScope, globalIDs
	}
	switch strings.TrimSpace(p.DeviceScope) {
	case ThrottleDeviceAll:
		return ThrottleDeviceAll, nil
	case ThrottleDeviceSelected:
		return ThrottleDeviceSelected, p.DeviceIDs
	default: // "" / inherit / 非法值
		return globalScope, globalIDs
	}
}

// ThrottleSpecs 返回该规则实际生效的上下行参数（预设走内置表，自定义走自身字段）。
func (p ThrottleProfile) ThrottleSpecs() (up, down ThrottleSpec) {
	if preset, ok := ThrottlePresetOf(p.Mode); ok {
		return preset.Up, preset.Down
	}
	return p.Up, p.Down
}

// LossRate 返回该规则实际生效的丢包率（0~1，每请求掷一次）。
//
// 内置预设的上下行丢包率保持对称（离线 100/100、弱网 10/10、
// 2G 2.5/2.5、其余 0/0），所以合并成规则级一个值不丢信息；
// 自定义优先读规则级 Loss，旧配置（还没有规则级字段）回落到 Up/Down 里较大的那个。
func (p ThrottleProfile) LossRate() float64 {
	if preset, ok := ThrottlePresetOf(p.Mode); ok {
		return clampLoss(preset.Up.Loss)
	}
	if p.Loss > 0 {
		return clampLoss(p.Loss)
	}
	return clampLoss(math.Max(p.Up.Loss, p.Down.Loss))
}

// ThrottleDelays 返回「延迟放行」的请求前 / 响应前等待区间（非 delay 模式返回零区间）。
func (p ThrottleProfile) ThrottleDelays() (req, resp DelayRange) {
	if p.Mode != ThrottleDelay {
		return DelayRange{}, DelayRange{}
	}
	return p.ReqDelay, p.RespDelay
}

// ---- 持久化（照网关那套：certs 目录 + atomicWriteFile + atomic.Value 快照）----

// SetThrottleFilePathForTest 仅供测试：固定网速限制配置的落盘路径。
func (s *Server) SetThrottleFilePathForTest(path string) { s.thPathOverride.Store(path) }

func (s *Server) throttleFilePath() string {
	if v, ok := s.thPathOverride.Load().(string); ok && v != "" {
		return v
	}
	if s.certMgr == nil {
		return "throttle.json"
	}
	dir := filepath.Dir(s.certMgr.CAPEMPath())
	if dir == "" || dir == "." {
		return "throttle.json"
	}
	return filepath.Join(dir, "throttle.json")
}

// ThrottleConfig 返回当前配置快照（永不返回 nil）。
func (s *Server) ThrottleConfig() *ThrottleConfig {
	if v, ok := s.thStore.Load().(*ThrottleConfig); ok && v != nil {
		return v
	}
	return &ThrottleConfig{Enabled: false, Index: -1, Profiles: []ThrottleProfile{}}
}

// ThrottleDeviceIDs 返回当前网络限制配置（全局与各条规则）中引用的所有设备 id（去重）。
// 供 /api/devices/sync 保留已绑定限速的设备，避免清空抓包列表或设备离线后从选择器消失。
func (s *Server) ThrottleDeviceIDs() map[string]bool {
	cfg := s.ThrottleConfig()
	if cfg == nil {
		return nil
	}
	out := make(map[string]bool)
	if strings.TrimSpace(cfg.DeviceScope) == ThrottleDeviceSelected {
		for _, id := range cfg.DeviceIDs {
			if id = strings.TrimSpace(id); id != "" {
				out[id] = true
			}
		}
	}
	for _, p := range cfg.Profiles {
		if strings.TrimSpace(p.DeviceScope) == ThrottleDeviceSelected {
			for _, id := range p.DeviceIDs {
				if id = strings.TrimSpace(id); id != "" {
					out[id] = true
				}
			}
		}
	}
	return out
}

// normalizeIndex 维护「总开关开着、且有用户规则 ⇒ 一定有生效规则」这条不变量。
//
// 为什么必须在**配置层**兜：前端三条路径（顶栏图标 / Alt+J /
// 列表勾选框）都自己保证了它，但导入、外部 PUT、AI/MCP 删除都是直接写配置 ——
// 一旦落成 {enabled:true, index:-1}，界面就显示「已启用 / 当前：无」，顶栏图标还亮着，
// 实际一条都不限速（假启用）。这里与前端「启用时 index<0 就取第一条」保持同一口径。
//
// 空列表是唯一的例外（见下面的 ⚠）：AI 独立限速需要「enabled=true + 0 条用户规则」，
// 那种情况由前端按「有没有规则」显示成已禁用，不动语义。
func normalizeIndex(c *ThrottleConfig) {
	if c == nil {
		return
	}
	if len(c.Profiles) == 0 {
		c.Index = -1
		// ⚠ 这里**不能**顺手把 Enabled 关掉：AI 独立限速的规则存在 AIConfig 里，
		// 「enabled=true + 0 条用户规则」是它正常工作所必需的组合
		// （见 aiThrottleFor 与 TestAIThrottleOnlyAIOrigin）。
		// 用户侧的「假启用」改由前端按「有没有规则」显示（index.html thRender / thSyncTopIcon），
		// 不在这里改语义。
		return
	}
	if c.Index >= len(c.Profiles) {
		c.Index = len(c.Profiles) - 1
	}
	if c.Index < -1 {
		c.Index = -1
	}
	if c.Enabled && c.Index < 0 {
		c.Index = 0
	}
}

func (s *Server) throttleEpoch() (uint64, <-chan struct{}) {
	s.thCancelMu.Lock()
	if s.thCancelCh == nil {
		s.thCancelCh = make(chan struct{})
	}
	ch := s.thCancelCh
	gen := s.thGen.Load()
	s.thCancelMu.Unlock()
	return gen, ch
}

func (s *Server) bumpThrottleEpoch() {
	s.thCancelMu.Lock()
	s.thGen.Add(1)
	if s.thCancelCh != nil {
		close(s.thCancelCh)
	}
	s.thCancelCh = make(chan struct{})
	s.thCancelMu.Unlock()
}

// SetThrottleConfig 更新配置：内存态 + 世代递增（即时唤醒/解除活跃限速连接）+ 落盘 + 关空闲连接。
//
// 为什么必须关空闲连接：limit 是**建连时**包在 conn 上的，
// 已经建好的 keep-alive 连接不会突然被限速 —— 用户改完规则却发现「没反应」，
// 直到旧连接自然过期才生效。关掉空闲连接能把生效延迟压到「下一个请求」。
func (s *Server) SetThrottleConfig(c *ThrottleConfig) {
	if c == nil {
		c = &ThrottleConfig{}
	}
	if c.Profiles == nil {
		c.Profiles = []ThrottleProfile{}
	}
	normalizeIndex(c)
	s.thStore.Store(c)
	s.bumpThrottleEpoch()
	s.persistThrottle(c)
	s.closeIdleUpstreams()
}

// LoadThrottleConfig 启动时载入。文件不存在 / 解析失败 → 空配置 + 关闭（不覆盖原文件）。
func (s *Server) LoadThrottleConfig() *ThrottleConfig {
	path := s.throttleFilePath()
	data, err := os.ReadFile(path)
	if err != nil {
		c := &ThrottleConfig{Enabled: false, Index: -1, Profiles: []ThrottleProfile{}}
		s.thStore.Store(c)
		return c
	}
	var c ThrottleConfig
	if err := json.Unmarshal(data, &c); err != nil {
		log.Printf("网速限制配置解析失败(%s): %v（按「无规则 + 关闭」处理）", path, err)
		c = ThrottleConfig{Enabled: false, Index: -1}
	}
	if c.Profiles == nil {
		c.Profiles = []ThrottleProfile{}
	}
	normalizeIndex(&c)
	s.thStore.Store(&c)
	return &c
}

func (s *Server) persistThrottle(c *ThrottleConfig) {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		log.Printf("网速限制配置序列化失败: %v", err)
		return
	}
	writeJSONAtomic(s.throttleFilePath(), data)
}

// ActiveThrottle 返回当前生效的规则（总开关关 / 无规则 / 下标越界 → nil）。
func (s *Server) ActiveThrottle() *ThrottleProfile {
	c := s.ThrottleConfig()
	if c == nil || !c.Enabled {
		return nil
	}
	if c.Index < 0 || c.Index >= len(c.Profiles) {
		return nil
	}
	p := c.Profiles[c.Index]
	// 复核：路径维度不需要域名（主机不参与），空 Host 是**正常状态**；
	// 只有其它维度才把空域名当作假规则（否则会出现「图标亮着、一条都不限速」）。
	if p.Host == "" && p.Match != ThrottleMatchPath {
		return nil
	}
	return &p
}

// ---- 连接级限速（带宽 + 每数据块延迟）----

// throttleConn 在一条上游连接上做双向限速/延迟。
//
// 丢包**不在这里**：连接层看不到「一个请求」的边界，
// 按读/写调用掷骰会把「10% 丢包」放大成 35%~100% 的请求失败。
// 现在丢包在请求层（throttle_flow.go）每请求掷一次。
type throttleConn struct {
	net.Conn
	upLimit   *rate.Limiter
	downLimit *rate.Limiter
	upDelay   time.Duration
	downDelay time.Duration
	// ctx 在 Close 时取消：带宽等待（可能几分钟）必须能被连接关闭打断，
	// 否则客户端早就断了，这条 goroutine 还在为已经没人要的字节等令牌。
	ctx    context.Context
	cancel context.CancelFunc
	// srv / gen / cancelCh 用于在 SetThrottleConfig 切换开关或规则时
	// 即时解除已建连活跃连接的限速与延迟等待，而不粗暴断开正在传输的请求。
	srv      *Server
	gen      uint64
	cancelCh <-chan struct{}
}

// newThrottleConn 按一条规则包装 conn。带宽在区间内**随机取一次**（每次建连一次，
// 每次建连在区间内随机采样一次带宽，同一连接内保持稳定速率避免剧烈抖动）。
func newThrottleConn(c net.Conn, up, down ThrottleSpec) net.Conn {
	return newThrottleConnWithEpoch(c, up, down, nil, 0, nil)
}

func newThrottleConnWithEpoch(c net.Conn, up, down ThrottleSpec, srv *Server, gen uint64, cancelCh <-chan struct{}) net.Conn {
	if c == nil {
		return c
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &throttleConn{
		Conn:      c,
		upLimit:   limiterForSpec(up),
		downLimit: limiterForSpec(down),
		upDelay:   time.Duration(up.LatencyMs) * time.Millisecond,
		downDelay: time.Duration(down.LatencyMs) * time.Millisecond,
		ctx:       ctx,
		cancel:    cancel,
		srv:       srv,
		gen:       gen,
		cancelCh:  cancelCh,
	}
}

func (t *throttleConn) stillActive() bool {
	return t.srv == nil || t.srv.thGen.Load() == t.gen
}

// Close 先取消等待再关底层连接（见 throttleConn.ctx 的说明）。
func (t *throttleConn) Close() error {
	t.cancel()
	return t.Conn.Close()
}

func clampLoss(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// limiterForSpec 把 kbps 区间变成令牌桶。
//
// ⚠ MaxKbps<=0 时**返回 nil（不限速）**，不能退化成 1kbps：那会把连接降到
// 每秒一个字节、看起来像「卡死」，而用户的本意通常是「没配带宽」（离线模式靠
// 100% 丢包表达，不走带宽这条路）。
func limiterForSpec(s ThrottleSpec) *rate.Limiter {
	if s.MaxKbps <= 0 && s.MinKbps <= 0 {
		return nil
	}
	kbps := s.MinKbps
	if s.MaxKbps > s.MinKbps {
		kbps = s.MinKbps + rand.Float64()*(s.MaxKbps-s.MinKbps)
	}
	if kbps < 1 {
		kbps = 1
	}
	bytesPerSec := kbps * 1000 / 8
	if bytesPerSec < 1 {
		bytesPerSec = 1
	}
	burst := int(bytesPerSec)
	// burst 至少 32KB：分片等待按 16KB 走（见 throttleWait），burst 太小会让
	// 单次 16KB 的配额请求也超限。上限不必大 —— 大 burst 会让限速「先冲后停」。
	if burst < 32*1024 {
		burst = 32 * 1024
	}
	return rate.NewLimiter(rate.Limit(bytesPerSec), burst)
}

// throttleWait 把一次大块读写拆成小块等待配额。
//
// ⚠ 为什么要拆：`rate.Limiter.WaitN` 在 **n > burst** 时会直接返回
// `rate: Wait(n=…) exceeds limiter's burst`（x/time/rate 的硬限制），
// 而 TLS 记录 / bufio 一次可能给出 16KB~64KB —— 低带宽（<~135kbps）下
// burst 小于这个数就会把**正常连接判死**。
// 分片之后行为与 burst 大小解耦：每次只等 ≤16KB 的配额，速率仍然准确。
const throttleWaitChunk = 16 * 1024

func sleepInterruptible(ctx context.Context, cancelCh <-chan struct{}, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-cancelCh:
		return nil
	case <-timer.C:
		return nil
	}
}

func throttleWait(ctx context.Context, l *rate.Limiter, n int) error {
	return throttleWaitCancel(ctx, nil, l, n)
}

func throttleWaitCancel(ctx context.Context, cancelCh <-chan struct{}, l *rate.Limiter, n int) error {
	if l == nil || n <= 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for n > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-cancelCh:
			return nil
		default:
		}
		c := n
		if c > throttleWaitChunk {
			c = throttleWaitChunk
		}
		r := l.ReserveN(time.Now(), c)
		if !r.OK() {
			if err := l.WaitN(ctx, c); err != nil {
				return err
			}
			n -= c
			continue
		}
		if d := r.Delay(); d > 0 {
			timer := time.NewTimer(d)
			select {
			case <-ctx.Done():
				timer.Stop()
				r.Cancel()
				return ctx.Err()
			case <-cancelCh:
				timer.Stop()
				r.Cancel()
				return nil
			case <-timer.C:
			}
		}
		n -= c
	}
	return nil
}

// Read 是「上游 → qing」方向（下载）。
//
// 延迟只在实际读到数据时付：此前是「先睡再读」，于是
//
// · 读到 0 字节（阻塞/空闲流）也付一次；
// · 一次小响应被 bufio 拆成 5~6 次读，就付 5~6 次 —— 实测 100ms 配置下
// 一个 200B 响应耗时 600ms，预设「弱网 1000ms」实际 6 秒。
//
// 改成「读完 n>0 才睡」后，一次请求约付 1~2 次（与「每个数据包」的原意一致）。
func (t *throttleConn) Read(p []byte) (int, error) {
	n, err := t.Conn.Read(p)
	if n > 0 && t.stillActive() {
		if t.downDelay > 0 {
			if serr := sleepInterruptible(t.ctx, t.cancelCh, t.downDelay); serr != nil {
				return n, serr
			}
		}
		if t.stillActive() {
			// 按「已经读到的字节数」等待配额：等价于把交付速率压到目标带宽。
			if werr := throttleWaitCancel(t.ctx, t.cancelCh, t.downLimit, n); werr != nil {
				return n, werr
			}
		}
	}
	return n, err
}

// Write 是「qing → 上游」方向（上传）。
func (t *throttleConn) Write(p []byte) (int, error) {
	if len(p) > 0 && t.stillActive() {
		if t.upDelay > 0 {
			if serr := sleepInterruptible(t.ctx, t.cancelCh, t.upDelay); serr != nil {
				return 0, serr
			}
		}
		if t.stillActive() {
			if err := throttleWaitCancel(t.ctx, t.cancelCh, t.upLimit, len(p)); err != nil {
				return 0, err
			}
		}
	}
	return t.Conn.Write(p)
}

// wrapThrottle 给上游连接套上限速（未启用 / 无匹配规则 → 原样返回）。
func (s *Server) wrapThrottle(c net.Conn, host string) net.Conn {
	return s.wrapThrottleProfile(c, host, s.ActiveThrottle())
}

func (s *Server) wrapThrottleProfile(c net.Conn, host string, p *ThrottleProfile) net.Conn {
	if c == nil || p == nil {
		return c
	}
	// path / url 维度只走请求层：带宽与「每块延迟」是连接级的（一条连接承载多个请求、
	// h2 还会多路复用），按路径限速不成立；硬按主机套上去会变成「限了整站」。
	if p.Match == ThrottleMatchURL || p.Match == ThrottleMatchPath {
		return c
	}
	if !hostPatternMatch(p.Host, host) {
		return c
	}
	up, down := p.ThrottleSpecs()
	// 带宽与每块延迟全为零（例如「延迟放行」规则）→ 不必多包一层。
	if specEmpty(up) && specEmpty(down) {
		return c
	}
	gen, cancelCh := s.throttleEpoch()
	return newThrottleConnWithEpoch(c, up, down, s, gen, cancelCh)
}

// wrapThrottleForFlow 按「当前请求 + 它来自哪台设备」决定要不要套限速。
//
// 与 wrapThrottle 的唯一差别是命中判定多了一层设备白名单（Server.throttleRuleMatches）。
// 设备维度必须在这一层判：带宽与「每块延迟」是包在**连接**上的，等到请求层再判就晚了。
func (s *Server) wrapThrottleForFlow(c net.Conn, host string, f *Flow) net.Conn {
	if c == nil {
		return c
	}
	p := s.ActiveThrottle()
	if p == nil || !s.throttleRuleMatches(p, f, host) {
		return c
	}
	return s.wrapThrottleProfile(c, host, p)
}

// throttleNeedsPoolIsolation 报告本次请求是否必须绕开共享连接池。
//
// 只针对「指定设备」：共享 transport 的池按 host 归并，A 设备被限速的那条连接
// 会被 B 设备的下一个同 host 请求复用（反过来，被限速的设备也会捡到 B 的不限速连接），
// 限速状态就串到别的设备上了。设备范围是 all / 继承到 all 时不存在这个问题。
//
// 判定顺序与 dialWithMap / throttleFlowRule 保持一致，避免「在这里判定不隔离、
// 在拨号那里又包了限速」。
func (s *Server) throttleNeedsPoolIsolation(f *Flow, host string) bool {
	if f == nil {
		return false
	}
	cfg := s.ThrottleConfig()
	if aiOriginOK(f) {
		if ai, aiScoped := s.aiThrottleScopedFor(f, host); ai != nil {
			if aiScoped {
				return true
			}
			scope, _ := resolveEffectiveDeviceScope(cfg, ai)
			return scope == ThrottleDeviceSelected
		}
	}
	p := s.ActiveThrottle()
	if p == nil || !s.throttleRuleMatches(p, f, host) {
		return false
	}
	scope, _ := resolveEffectiveDeviceScope(cfg, p)
	return scope == ThrottleDeviceSelected
}

// throttleTransportFor 选出本次请求要用的上游 transport。
//
// base 为 nil、且既不命中「指定设备」限速也不命中设备 Hosts 时原样返回 —— 绝大多数请求仍走共享连接池。
func (s *Server) throttleTransportFor(base *http.Transport, f *Flow, host string) *http.Transport {
	if base == nil || (!s.throttleNeedsPoolIsolation(f, host) && !s.hostsNeedsPoolIsolation(f, host)) {
		return base
	}
	return s.deviceIsolatedTransport(base)
}

// deviceIsolatedTransport 返回「不复用连接」的专用 transport（h1 / h2 各缓存一份）。
//
// 用 base.Clone() 而不是重新 newUpstreamTransport：Clone 原样带上 DialTLSContext，
// 而那个回调在**运行时**读 base 的 TLSClientConfig，所以上游 TLS 配置改了也不会滞后；
// 二级代理则在下面用一层转发闭包跟随 base.Proxy 的当前值（SetUpstreamProxy 是整份替换）。
func (s *Server) deviceIsolatedTransport(base *http.Transport) *http.Transport {
	s.thrIsoMu.Lock()
	defer s.thrIsoMu.Unlock()
	isH2 := s.transportH2 != nil && base == s.transportH2
	cached := s.thrIsoH1
	if isH2 {
		cached = s.thrIsoH2
	}
	if cached != nil {
		return cached
	}
	s.mu.RLock()
	tr := base.Clone()
	s.mu.RUnlock()
	// 关闭长连接复用：这条专用 transport 的连接不会被别的设备捡走，也不会捡别人的。
	tr.DisableKeepAlives = true
	tr.MaxIdleConns = 0
	tr.MaxIdleConnsPerHost = 0
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		s.mu.RLock()
		fn := base.Proxy
		s.mu.RUnlock()
		if fn == nil {
			return nil, nil
		}
		return fn(req)
	}
	if isH2 {
		s.thrIsoH2 = tr
	} else {
		s.thrIsoH1 = tr
	}
	return tr
}

// closeThrottleIsolatedTransports 丢掉「按设备隔离」的专用 transport 缓存。
//
// 限速配置（含设备白名单）变了以后，旧 transport 上可能还有按旧配置建的连接，
// 必须连同缓存一起清掉，下一次命中时按新配置重建。
func (s *Server) closeThrottleIsolatedTransports() {
	s.thrIsoMu.Lock()
	h1, h2 := s.thrIsoH1, s.thrIsoH2
	s.thrIsoH1, s.thrIsoH2 = nil, nil
	s.thrIsoMu.Unlock()
	if h1 != nil {
		h1.CloseIdleConnections()
	}
	if h2 != nil {
		h2.CloseIdleConnections()
	}
}

// specEmpty 报告该方向的连接层参数是否全为零（没有限速工作要做）。
func specEmpty(s ThrottleSpec) bool {
	return s.MinKbps <= 0 && s.MaxKbps <= 0 && s.LatencyMs <= 0
}

// dialFlowKey 把当前请求的 Flow 塞进拨号 context —— 限速要看「哪台设备」，
// 而 dialWithMap 只拿得到 ctx。
type dialFlowKey struct{}

func withDialFlow(ctx context.Context, f *Flow) context.Context {
	if f == nil {
		return ctx
	}
	return context.WithValue(ctx, dialFlowKey{}, f)
}
