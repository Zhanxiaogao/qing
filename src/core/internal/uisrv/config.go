package uisrv

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"qing/core/internal/atomicfile"
	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
	"qing/core/internal/socks5"
	"strings"

	"qing/core/internal/i18n"
)

// defaultMaxFlows 是「会话保留条数」的出厂默认值。
// 只在配置里从未出现过 maxFlows 时生效；显式写过（含 0=不限制）则按写的来。
// 与 proxy.defaultMaxFlows 同源、必须保持一致（proxy 侧用于 Server 构造默认值）。
const defaultMaxFlows = 50000

// 内存护栏的出厂默认值。
//
// 背景：此前 flowBytesBudget 的出厂值是 0（=不限制），实际只有 maxFlows 兜底 ——
// 1 万条会话、每条约 11KB 就是 ~110MB，5 万条直接 500MB+，且长跑越攒越多。
// 产品侧定为「1 万条常驻 ≤500MB」，所以闸门默认打开：全部正文常驻 512MB
// （超出按最老淘汰）。显式写 0 仍等于关闭（见 loadConfig 的 Explicit 探测）。
//
// （去截断）：旧 defaultBodySizeLimit（单条正文 512KB 裁剪）已随
// 「记录正文体积上限」功能一并移除 —— 正文完整落盘 + 按需读取取代了裁剪。
const (
	defaultFlowBytesBudget int64 = 512 * 1024 * 1024
)

// Config 是运行时可调整的代理配置。
type Config struct {
	ProxyType      string `json:"proxyType"`                // http | socks5
	ListenIP       string `json:"listenIP"`                 // 监听网卡 IP
	Port           int    `json:"port"`                     // 监听端口
	SystemProxy    bool   `json:"systemProxy"`              // 是否开启系统代理
	AutoDecrypt    bool   `json:"autoDecrypt"`              // 是否自动解密 HTTPS
	Theme          string `json:"theme"`                    // dark | light | system（用户选择的模式）
	EffectiveTheme string `json:"effectiveTheme,omitempty"` // 实际生效明暗（system 时由系统决定）
	Locale         string `json:"locale,omitempty"`         // system | zh-CN | zh-TW | en | ja | ko
	Capturing      bool   `json:"capturing"`                // 抓包开关：false=停止监听（彻底释放端口）

	// AutoDebug 需求3：程序启动后是否自动进入调试（抓包）状态。
	// 默认 false —— 启动程序时不自动开启抓包，需用户手动点击「调试」。
	AutoDebug bool `json:"autoDebug"`

	// Incognito 无痕模式。
	// 开启后**该时段的流量不写入历史批次**（实时列表照常显示、规则照常生效），
	// 用于「临时调试不想留痕」。语义边界：只跳过历史落盘，不改变抓包与转发行为。
	// 布尔字段不能加 omitempty，否则显式 false 会被省略、前端无法区分「关」与「缺省」。
	Incognito bool `json:"incognito"`

	// UpstreamProxy 上游代理（FUNC-7）：空=直连；形如 http://127.0.0.1:8080
	UpstreamProxy string `json:"upstreamProxy,omitempty"`

	// H12：二级代理的「允许/绕行」模式与域名规则（通配符，逗号/空白分隔）。
	// 规则为空 ⇒ 一切走上游（与既有行为一致）；mode 缺省 = allow。
	UpstreamProxyMode  string `json:"upstreamProxyMode,omitempty"`
	UpstreamProxyRules string `json:"upstreamProxyRules,omitempty"`
	// 二级代理增强：独立启停开关、不可达自动回退直连（默认开）、本地回环绕行（默认开）、多预设列表。
	UpstreamProxyEnabled   *bool                 `json:"upstreamProxyEnabled,omitempty"`
	UpstreamFallbackDirect *bool                 `json:"upstreamFallbackDirect,omitempty"`
	UpstreamBypassLocal    *bool                 `json:"upstreamBypassLocal,omitempty"`
	UpstreamProxyPresets   []UpstreamProxyPreset `json:"upstreamProxyPresets,omitempty"`
	UpstreamProxyActiveID  string                `json:"upstreamProxyActiveId,omitempty"`

	// 见 SPEC/ref §10
	// 默认**开启**：MITM 会声明 ALPN "h2,http/1.1"，上游也允许协商 h2。
	// 关闭后行为与补齐前一致（不声明 ALPN，一律 HTTP/1.1），
	// 用于「个别站点在 h2 下表现异常」时快速回退。注意布尔字段不能加 omitempty。
	H2Enabled bool `json:"h2Enabled"`

	// BreakpointTimeoutSec：断点挂起的最长等待时间（秒）。0 = 默认（60 秒）。
	// A24：原先是硬编码常量。断点会真的把请求卡住，卡多久该由用户决定 ——
	// 手工改包可能要几分钟，快速回归则只想挂几秒。合法范围 5~600 秒（0 除外）。
	BreakpointTimeoutSec int `json:"breakpointTimeoutSec,omitempty"`

	// UILogs：是否开启「界面日志」。
	// 开启后 proxy 会把每一行诊断日志同时留在内存环形缓冲里，界面「日志」面板按增量拉取。
	// 默认 false —— 关闭时 appendUILog 只是一次 atomic 读，正式版行为零改变。
	// 布尔字段不能加 omitempty，否则显式 false 会在 JSON 里被省略、前端无法区分「关」与「缺省」。
	UILogs bool `json:"uiLogs"`

	// JankLevel：卡顿诊断日志的档位。
	// "light"（缺省） 单文件 2MB×3，阈值 100ms
	// "detail" 单文件 10MB×3，阈值 30ms，且输入事件每次都记
	// 详细档是**持久化**的（用户明确要求：重启仍生效，直到手动关），
	// 所以设置页必须常驻提醒「详细档已开启，日志写得快」。
	JankLevel string `json:"jankLevel,omitempty"`

	// 见 SPEC/ref §10
	//
	// 让 qing 临时充当「会话容器」：替不维护 Cookie / Authorization 的客户端
	// （脚本、curl、联调工具，以及本工具自己的「重发」）补上会话头。详见 proxy/sticky.go。
	//
	// 默认两个都是 false —— 它们会**改变发往服务端的请求**，与 anticache/anticomp 同理，
	// 必须由用户显式开启。布尔字段不能加 omitempty，否则显式 false 会被省略、前端无法区分。
	StickyCookie bool `json:"stickyCookie"`
	StickyAuth   bool `json:"stickyAuth"`
	// StickyHosts：生效的域名范围（逗号/分号/空白分隔，语法同「跳过解密域名」）。
	// 空 = 对所有域名生效。用于「只想粘住某一个联调域名」的窄化场景。
	StickyHosts string `json:"stickyHosts,omitempty"`

	// 见 SPEC/ref §10
	//
	// IgnoreHosts：跳过解密的域名列表（逗号/分号/换行分隔）。空 = 全部解密。
	// 写法：example.com / *.example.com / 10.0.0.0/8 / 含 * ? 的通配。
	IgnoreHosts        string `json:"ignoreHosts,omitempty"`
	SSLInsecure        bool   `json:"sslInsecure"`
	SSLInsecureUserSet bool   `json:"sslInsecureUserSet,omitempty"`
	// UpstreamCAFile：额外信任的 CA（PEM 路径）。用于「上游自签但我知道它是谁」。
	UpstreamCAFile string `json:"upstreamCaFile,omitempty"`
	// ClientCertFile / ClientKeyFile：mTLS 客户端证书与私钥（支持 PEM 成对，或 .p12/.pfx 配合 ClientCertPassword）。
	ClientCertFile     string `json:"clientCertFile,omitempty"`
	ClientKeyFile      string `json:"clientKeyFile,omitempty"`
	ClientCertPassword string `json:"clientCertPassword,omitempty"`
	// HostClientCerts：按域名绑定的 mTLS 客户端证书列表（优先于全局证书，支持 PEM 与 .p12/.pfx）。
	HostClientCerts []proxy.HostClientCert `json:"hostClientCerts,omitempty"`
	// AllowLegacyTLS：允许 MITM 与上游降级至 TLS 1.0/1.1（默认 false）。
	AllowLegacyTLS bool `json:"allowLegacyTls"`
	// SkipLocalhost：跳过全部本机回环流量（默认 false：仅豁免 qing 自身端口，其余本机服务允许抓包）。
	SkipLocalhost bool `json:"skipLocalhost"`
	// StripAltSvc：是否在响应写回客户端前剥离 Alt-Svc 头（防浏览器切 QUIC 逃逸抓包）。
	StripAltSvc bool `json:"stripAltSvc"`
	// QUICMode：QUIC/HTTP3 处理模式："block"（默认）| "mitm" | "passthrough"。
	QUICMode string `json:"quicMode,omitempty"`
	// 默认 false —— 它们会**改变发往服务端的请求**，必须由用户显式开启。
	AntiCache bool `json:"anticache"`
	AntiComp  bool `json:"anticomp"`

	// 见 SPEC/ref §10
	//
	// ProxyAuthUser / ProxyAuthPass：代理认证。User 非空即启用 ——
	// HTTP 代理要求 Proxy-Authorization: Basic，SOCKS5 走 RFC 1929 用户名/口令。
	// 两者都空 = 不认证（保持历史行为，避免打断既有的手机抓包流程）。
	ProxyAuthUser string `json:"proxyAuthUser,omitempty"`
	ProxyAuthPass string `json:"proxyAuthPass,omitempty"`
	// ProxyAllowClients：代理端口的来源白名单（IP / CIDR，逗号、分号或空白分隔）。
	// 空 = 不限制来源（保持历史行为）；回环地址始终放行。
	// 用于「绑局域网 IP 抓手机流量」时避免被同网段设备当开放代理借用。
	ProxyAllowClients string `json:"proxyAllowClients,omitempty"`
	// H4：来源控制模式 "allow"（默认，命中才放行）| "deny"（命中则拒绝）。
	ProxyAccessMode string `json:"proxyAccessMode,omitempty"`

	// 见 SPEC/ref §10
	//
	// 语法与「跳过解密域名」一致：example.com / *.example.com / 10.0.0.0/8 / 含 *? 的通配。
	// block 优先于 allow；allow 非空时未命中 allow 的一律拒绝。两者都空 = 不拦（默认）。
	BlockHosts string `json:"blockHosts,omitempty"`
	AllowHosts string `json:"allowHosts,omitempty"`
	// example.com = 127.0.0.1:8080
	// *.cdn.example.com = D:/proj/dist
	// 目标是 host:port 时只改「拨到哪」（URL/Host/SNI 不变）；是路径时直接回本地文件。
	MapLocal string `json:"mapLocal,omitempty"`
	// ---- 保存路径----
	//
	// StoragePath：**全部落盘的统一根目录** —— 正文 <root>\bodies\ 、历史 <root>\history\。
	// 空 = <配置文件目录>（即 %APPDATA%\qing）。修改后已有文件自动迁移到新位置。
	// 它替代了三样旧东西：「记录正文体积上限」（bodySizeLimit，已删）、「大响应正文落盘」
	// 开关（bodySpoolDisabled，已删 —— 落盘恒开）、「历史目录」（historyDir，已并入）。
	// ⚠ 不带 omitempty：GET 配置必须恒定带这个键（空串 = 默认目录），
	// 否则「界面回填 / 断言存在性」拿不到它。
	StoragePath string `json:"storagePath"`

	// ---- 大响应正文落盘----
	//
	// 为什么需要：内存副本有 512KB 硬上限，下载 4MB 文件时详情里只有前 512KB，
	// zip/pdf/octet-stream/video 这类更是**一点正文都不留** —— 用户看到的是「抓不到」。
	// 落盘把完整原始字节写到 <保存路径>\bodies\，详情可打开/另存为/十六进制/按需分段拉取。
	// ⚠ 「落盘开关」已删。
	BodySpoolMaxFileMB  int64 `json:"bodySpoolMaxFileMB,omitempty"`  // 单文件上限（MB），0=默认 512
	BodySpoolMaxTotalMB int64 `json:"bodySpoolMaxTotalMB,omitempty"` // 目录总量上限（MB），0=默认 4096

	// ---- 历史记录----
	// HistoryDir：**已并入 StoragePath**。保留字段只为读旧配置做
	// 一次性迁移，不再是独立设置项 —— 历史固定在 <保存路径>\history。
	HistoryDir string `json:"historyDir,omitempty"`
	// HistoryRetentionDays：历史保留天数；0 = 永远保留，默认 3。
	HistoryRetentionDays int `json:"historyRetentionDays"`

	// FlowBytesBudget：会话**长期驻留字节**的预算上限（>0 启用 / 0 = 关闭）。
	// 未写过该键时用出厂默认 512MB（见 defaultFlowBytesBudget）。
	// 与 MaxFlows 并行（条数 + 字节两道护栏）。⚠ 同样不能 omitempty（同 BodySizeLimit）。
	FlowBytesBudget int64 `json:"flowBytesBudget"`

	// MaxFlows：会话列表（抓包记录）的最大保留条数。语义与 bodySizeLimit 同管道：
	// >0 = 上限（超限按块丢最旧）；0 = 不限制；负数一律按 0（不限制）处理。
	// 默认值 = 50000（常量 defaultMaxFlows）：仅当配置里**从未出现过**该字段时生效；
	// 一旦显式写过（含 0），就按写的来。
	// 不加 omitempty —— 否则显式的 0（=不限制）会在 JSON 里被省略，
	// 下一轮 loadConfig 就无法区分「显式 0」与「缺字段」，默认值会把 0 冲掉。
	MaxFlows int `json:"maxFlows"`

	// ---- 界面布局（水平/垂直）----
	Layout          string  `json:"layout,omitempty"`          // horizontal | vertical
	DetSplit        float64 `json:"detSplit,omitempty"`        // 请求面板占比 0-1
	SplitHorizontal float64 `json:"splitHorizontal,omitempty"` // 水平布局下列表宽度百分比
	SplitVertical   float64 `json:"splitVertical,omitempty"`   // 垂直布局下列表高度百分比

	// DetailW / DetailH 是会话详情浮窗尺寸（j版）：
	// 水平布局取 DetailW（浮窗宽度占主区百分比，默认 40）；
	// 垂直布局取 DetailW + DetailH（浮窗位于右下区域，默认均 40）。
	DetailW float64 `json:"detailW,omitempty"`
	DetailH float64 `json:"detailH,omitempty"`

	// ---- 系统代理右键菜单（j版）----
	// SysProxyAuto：开启抓包时自动设置系统代理（菜单「自动启用」）。
	// 注意：布尔字段不能加 omitempty，否则显式 false 会在 JSON 中省略，
	// 前端无法区分「显式关闭」与「缺省」，会导致勾选态无法切回。
	SysProxyAuto bool `json:"sysProxyAuto"`
	// SysProxyRule：Web 代理的 ProxyServer 写法 1=ip:port 2=http=http://ip:port;https=... 3=http=ip:port;https=...
	SysProxyRule int `json:"sysProxyRule,omitempty"`
	// SysProxyLoopback：菜单「配置回环」勾选态（默认勾选，ProxyOverride=<-loopback> 让回环流量也走代理）。
	SysProxyLoopback bool `json:"sysProxyLoopback"`

	// SysProxyWritten：本程序**最后一次写进注册表**的 ProxyServer 原文（空 = 不认为持有）。
	// 新增，解决两件事（P2-1 / P2-2）：
	//
	// P2-1 检测被改写：SystemProxy 只表示"本程序自认为持有"。若注册表当前值 ≠ 这个记录值，
	// 说明系统代理已被别的程序改掉 —— 此时不能再对外声称"流量正走本工具"。
	// P2-2 残留清理：崩溃后残留的代理，靠"端口上有没有监听"判断归属并不牢靠
	// （端口被无关程序占用就会被误判成"还活着"而永远清不掉）。
	// 「注册表值 == 我们记录的值」是硬证据，见 sysops.ClearOwnedSystemProxyExact。
	//
	// 为什么落盘而不是只放内存：崩溃后内存就没了，而这条记录正是用来处理崩溃残留的。
	SysProxyWritten string `json:"sysProxyWritten,omitempty"`

	// CollabToken 持久化局域网协同配对令牌，避免桌面端重启后已配对手机令牌失效。
	CollabToken string `json:"collabToken,omitempty"`

	// UpdateSource / UpdateCustomMirror 持久化检查更新与下载所使用的线路偏好：
	// UpdateSource 取值 auto（默认）| cn | github | custom；
	// UpdateCustomMirror 为 custom 模式下用户配置的 HTTPS 反代前缀。
	UpdateSource       string `json:"updateSource,omitempty"`
	UpdateCustomMirror string `json:"updateCustomMirror,omitempty"`

	// EnforceCertTrustGate 仅作启动选项（不落盘）：启用后，全新设备未装证书时默认关闭自动解密，
	// 且未带 force 的开启请求会被拦截并引导安装证书。
	EnforceCertTrustGate bool `json:"-"`
}

// applyPolicy 应用「抓包策略」（A2 跳过解密 / A3 上游 TLS / A6 mTLS / A11 anticache·anticomp
// 以及 补齐的 A13 拦截放行名单 / A10 本地映射 / A16 体积护栏）。
//
// 先做**纯校验**再落地：这几项都是自由文本（网段、CA 路径、证书路径），填错了必须
// 让用户看到具体原因；而且必须先全部校验通过再改状态，避免「第一项已生效、
// 第二项报错」的半吊子配置。
func (a *Server) applyPolicy(in Config) error {
	if err := proxy.ValidateIgnoreHosts(in.IgnoreHosts); err != nil {
		return err
	}
	tlsCfg := proxy.UpstreamTLSConfig{
		Insecure:           in.SSLInsecure,
		ExtraCAFile:        in.UpstreamCAFile,
		ClientCertFile:     in.ClientCertFile,
		ClientKeyFile:      in.ClientKeyFile,
		ClientCertPassword: in.ClientCertPassword,
		HostCerts:          in.HostClientCerts,
		AllowLegacyTLS:     in.AllowLegacyTLS,
	}
	if err := proxy.ValidateUpstreamTLS(tlsCfg); err != nil {
		return err
	}
	if err := proxy.ValidateQUICMode(in.QUICMode); err != nil {
		return err
	}
	// A13 / A10：两张域名名单与本地映射也全是自由文本，同样「先纯校验、再一起落地」，
	// 避免出现「前一项已生效、后一项报错」的半吊子状态（回滚由调用方整体完成）。
	if err := proxy.ValidateHostAccess(in.BlockHosts, in.AllowHosts); err != nil {
		return err
	}
	if err := proxy.ValidateMapLocal(in.MapLocal); err != nil {
		return err
	}
	if err := a.srv.SetIgnoreHosts(in.IgnoreHosts); err != nil {
		return err
	}
	// （定板 Q1）：这里曾经调 syncIgnoreHostsToProfile(in.IgnoreHosts)，
	// 把「旧扁平字段」双向同步进 SSL profile —— 那是「SSL 总被改成全部域名都不解密」的根因
	// （设置面板把当前 profile 的规则写回 ignoreHosts，后端又把它同步成一条 exclude "*" profile）。
	// 现在 ignoreHosts 只保留「首次启动一次性迁移」，不再参与运行时同步。详见 sslproxying.go。
	if err := a.srv.SetHostAccess(in.BlockHosts, in.AllowHosts); err != nil {
		return err
	}
	if err := a.srv.SetMapLocal(in.MapLocal); err != nil {
		return err
	}
	// 字节预算（纯数值，SetFlowBytesBudget 内部把负数归零）
	a.srv.SetFlowBytesBudget(in.FlowBytesBudget)
	// 会话保留上限（纯数值，不需要校验 —— SetMaxFlows 内部会把负数归零为 0=不限制）
	a.srv.SetMaxFlows(in.MaxFlows)
	if err := a.srv.SetUpstreamTLS(tlsCfg); err != nil {
		return err
	}
	a.srv.SetAntiCache(in.AntiCache)
	a.srv.SetAntiComp(in.AntiComp)
	a.srv.SetSkipLocalhost(in.SkipLocalhost)
	a.srv.SetStripAltSvc(in.StripAltSvc)
	if err := a.srv.SetQUICMode(in.QUICMode); err != nil {
		return err
	}
	// ⚠ 「保存路径」的搬迁**不在这里**：applyBodySpool 会真的移动 bodies/history，
	// 而 handleProxyConfig 在本函数之后还有断点超时 / 来源模式 / 白名单三道校验。
	// 放在这里会「先搬文件、后报 400」，config.json 仍指旧目录 ⇒ 下次启动看不到数据。
	// 现在由调用方在所有校验通过后调 applyBodySpool；启动路径见 New。
	return nil
}

// storageRoots 解析「保存路径」派生的两个落盘目录：正文 <root>\bodies 、历史 <root>\history。
// 空 StoragePath = <配置文件目录>（历史行为不变，零迁移）。
func (a *Server) storageRoots(in Config) (bodies, history string) {
	root := strings.TrimSpace(in.StoragePath)
	if root == "" && a.configPath != "" {
		root = filepath.Dir(a.configPath)
	}
	if root == "" {
		return "", ""
	}
	if !filepath.IsAbs(root) && a.configPath != "" {
		root = filepath.Join(filepath.Dir(a.configPath), root)
	}
	return filepath.Join(root, "bodies"), filepath.Join(root, "history")
}

func sameCleanPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
}

func isWithinPath(child, parent string) bool {
	if child == "" || parent == "" {
		return false
	}
	cAbs, errC := filepath.Abs(child)
	pAbs, errP := filepath.Abs(parent)
	if errC != nil || errP != nil {
		return false
	}
	rel, err := filepath.Rel(pAbs, cAbs)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func probeDirWritable(dir string) error {
	if st, err := os.Stat(dir); err == nil && !st.IsDir() {
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCfgNotDir, "path", dir))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCfgMkdirPerm, "err", err), err)
	}
	f, err := os.CreateTemp(dir, ".qing-probe-*")
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCfgNotWritable, "err", err), err)
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return nil
}

// validateStorageTarget 在修改配置或搬迁文件前校验目标保存目录合法性与可写性，
// 防止无效/无权限路径导致 bodies 与 history 半搬迁或静默写失败。
func (a *Server) validateStorageTarget(prev, next Config) (oldBodies, oldHist, newBodies, newHist string, err error) {
	oldBodies, oldHist = a.storageRoots(prev)
	newBodies, newHist = a.storageRoots(next)
	if newBodies == "" || newHist == "" {
		return oldBodies, oldHist, newBodies, newHist, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCfgStorageUnavail))
	}
	if sameCleanPath(oldBodies, newBodies) && sameCleanPath(oldHist, newHist) {
		return oldBodies, oldHist, newBodies, newHist, nil
	}
	newRoot := filepath.Dir(newHist)
	if st, statErr := os.Stat(newRoot); statErr == nil && !st.IsDir() {
		return oldBodies, oldHist, newBodies, newHist, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCfgNotDir, "path", newRoot))
	}
	if isWithinPath(newHist, oldHist) || isWithinPath(newRoot, oldHist) {
		return oldBodies, oldHist, newBodies, newHist, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCfgInsideHistory))
	}
	if isWithinPath(newBodies, oldBodies) || isWithinPath(newRoot, oldBodies) {
		return oldBodies, oldHist, newBodies, newHist, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCfgInsideBodies))
	}
	if err := probeDirWritable(newRoot); err != nil {
		return oldBodies, oldHist, newBodies, newHist, err
	}
	if err := probeDirWritable(newBodies); err != nil {
		return oldBodies, oldHist, newBodies, newHist, err
	}
	if err := probeDirWritable(newHist); err != nil {
		return oldBodies, oldHist, newBodies, newHist, err
	}
	return oldBodies, oldHist, newBodies, newHist, nil
}

// removeOldStorageSubdirs 仅在迁移成功后安全删除旧的 bodies 与 history 子目录，
// 绝不删除旧根目录本身（避免误删同级的 config.json、certs/ 或规则文件）。
func (a *Server) removeOldStorageSubdirs(oldBodies, oldHist, newBodies, newHist string) (bool, string) {
	configDir := ""
	if a.configPath != "" {
		configDir = filepath.Dir(a.configPath)
	}
	canRemove := func(oldDir, newDir string) bool {
		if oldDir == "" {
			return false
		}
		if sameCleanPath(oldDir, newDir) || isWithinPath(newDir, oldDir) || isWithinPath(oldDir, newDir) {
			return false
		}
		if configDir != "" && (sameCleanPath(oldDir, configDir) || isWithinPath(configDir, oldDir)) {
			return false
		}
		return true
	}
	removedAny := false
	var errs []string
	for _, pair := range [][2]string{{oldBodies, newBodies}, {oldHist, newHist}} {
		oldDir, newDir := pair[0], pair[1]
		if !canRemove(oldDir, newDir) {
			continue
		}
		if _, err := os.Stat(oldDir); err != nil {
			continue
		}
		if err := os.RemoveAll(oldDir); err != nil {
			errs = append(errs, err.Error())
		} else {
			removedAny = true
		}
	}
	return removedAny, strings.Join(errs, "; ")
}

// applyBodySpool 应用「正文落盘」配置。
// 目录 = <保存路径>\bodies；失败只影响「能否拿到完整文件」，绝不影响转发的任何字节。
//
// 「保存路径」变更时的迁移也在这里做（用户定板：改路径后所有落盘点都移到指定位置）：
// 正文目录走 spool.MoveTo（同卷瞬时 rename）、历史目录走 hist.MoveTo —— 两者都是
// 「登记表不动、文件换地方」，已抓会话的详情/下载不掉线。
func (a *Server) applyBodySpool(in Config) {
	dir, histDir := a.storageRoots(in)
	mb := func(v int64, def int64) int64 {
		if v <= 0 {
			v = def
		}
		return v << 20
	}
	// 先搬旧文件（sp.dir 变更），再 Configure —— 顺序反了 Configure 会清空登记表，
	// 导致搬迁空转（旧文件永远搬不过来）。
	if err := a.srv.MoveBodySpoolTo(dir); err != nil {
		log.Printf("正文落盘目录迁移失败（新文件仍写新目录，旧文件留在原地）: %v", err)
	}
	a.srv.SetBodySpool(dir, dir != "",
		mb(in.BodySpoolMaxFileMB, 512), mb(in.BodySpoolMaxTotalMB, 4096))
	if a.hist != nil && histDir != "" && !sameCleanPath(a.hist.Dir(), histDir) {
		if err := a.hist.MoveTo(histDir); err != nil {
			log.Printf("历史目录迁移失败（历史暂留原目录）: %v", err)
		}
	}
}

// applyStorageMigration 用于显式修改保存路径时执行可回滚的 bodies + history 迁移。
func (a *Server) applyStorageMigration(prev, in Config, removeOld bool) (removedOld bool, removeWarn string, err error) {
	oldBodies, oldHist, newBodies, newHist, verr := a.validateStorageTarget(prev, in)
	if verr != nil {
		return false, "", verr
	}
	mb := func(v int64, def int64) int64 {
		if v <= 0 {
			v = def
		}
		return v << 20
	}
	changed := !sameCleanPath(oldBodies, newBodies) || !sameCleanPath(oldHist, newHist)
	if changed {
		if err := a.srv.MoveBodySpoolTo(newBodies); err != nil {
			return false, "", fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCfgMigrateBodiesFail, "err", err), err)
		}
	}
	a.srv.SetBodySpool(newBodies, newBodies != "",
		mb(in.BodySpoolMaxFileMB, 512), mb(in.BodySpoolMaxTotalMB, 4096))
	if a.hist != nil && newHist != "" && !sameCleanPath(a.hist.Dir(), newHist) {
		if err := a.hist.MoveTo(newHist); err != nil {
			// 历史迁移失败时把正文目录回滚回旧位置，避免两侧分裂。
			if changed && oldBodies != "" {
				_ = a.srv.MoveBodySpoolTo(oldBodies)
				a.srv.SetBodySpool(oldBodies, oldBodies != "",
					mb(prev.BodySpoolMaxFileMB, 512), mb(prev.BodySpoolMaxTotalMB, 4096))
			}
			return false, "", fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCfgMigrateHistFail, "err", err), err)
		}
	}
	if changed && removeOld {
		removedOld, removeWarn = a.removeOldStorageSubdirs(oldBodies, oldHist, newBodies, newHist)
	}
	return removedOld, removeWarn, nil
}

// applyStorageSwitchOnly 仅校验并切换到新目录，不读取、不搬迁且不删除旧目录，
// 用于外部存储权限被撤回时仍能安全切回默认目录而不丢原文件。
func (a *Server) applyStorageSwitchOnly(prev, in Config) error {
	oldBodies, _, newBodies, newHist, verr := a.validateStorageTarget(prev, in)
	if verr != nil {
		return verr
	}
	mb := func(v int64, def int64) int64 {
		if v <= 0 {
			v = def
		}
		return v << 20
	}
	a.srv.SetBodySpool(newBodies, newBodies != "",
		mb(in.BodySpoolMaxFileMB, 512), mb(in.BodySpoolMaxTotalMB, 4096))
	if a.hist != nil && newHist != "" && !sameCleanPath(a.hist.Dir(), newHist) {
		if err := a.hist.SwitchTo(newHist); err != nil {
			a.srv.SetBodySpool(oldBodies, oldBodies != "",
				mb(prev.BodySpoolMaxFileMB, 512), mb(prev.BodySpoolMaxTotalMB, 4096))
			return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCfgSwitchHistFail, "err", err), err)
		}
	}
	return nil
}

// effectiveSystemProxyType 返回真正要写进系统代理的类型。
// 开启代理认证时，Windows 的 SOCKS4 系统代理无法携带认证 ⇒ 自动退回 Web。
func effectiveSystemProxyType(cfg Config, authOn bool) string {
	if cfg.ProxyType == "socks5" && authOn {
		return "http"
	}
	if cfg.ProxyType == "" {
		return "http"
	}
	return cfg.ProxyType
}

// proxyAuthConfigured 报告是否配置了代理认证。
// Windows 系统代理的 socks= 只实现 SOCKS4（没有认证字段）；
// 开启认证后再写 socks= 会让所有 WinINET 请求被拒，表现为整机断网。
func (a *Server) proxyAuthConfigured() bool {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	return strings.TrimSpace(a.cfg.ProxyAuthUser) != ""
}

// applySocksPolicy 把「代理认证 / 来源白名单」同步到 SOCKS5 服务。
// 两者共用同一份配置：否则 HTTP 端口锁了、SOCKS5 端口还敞着，等于没锁。
func (a *Server) applySocksPolicy() {
	if a.socks == nil {
		return
	}
	a.cfgMu.Lock()
	user, pass := a.cfg.ProxyAuthUser, a.cfg.ProxyAuthPass
	a.cfgMu.Unlock()
	a.socks.SetAccessPolicy(&socks5.AccessPolicy{
		AllowClient: func(remoteAddr string) bool { return a.srv.ClientAllowed(remoteAddr) },
		Credentials: func() (string, string) { return user, pass },
		// A13：域名拦截名单必须**两侧共用** —— 否则 HTTP 端口拦了、SOCKS5 端口还通着，
		// 等于没拦（与「代理认证/来源白名单」同一个理由）。
		AllowTarget: func(host string) bool {
			blocked, _ := a.srv.ShouldBlockHost(host)
			return !blocked
		},
	})
}

// configDirOf 从证书管理器中取出证书目录（旧版配置文件的存放目录）。
func configDirOf(cm *certmgr.Manager) string {
	p := cm.CAPEMPath()
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[:i]
		}
	}
	return ""
}

const (
	globalConfigDir = "qing"
)

// chooseConfigPath 决定配置文件位置（j版）：
// 优先使用全局目录 %APPDATA%\qing\config.json（各版本 exe 共享，
// 不再随 exe 所在目录/证书目录漂移）；全局配置首次创建时自动迁移旧配置，
// 全局目录不可用时回退到旧路径。
func chooseConfigPath(cm *certmgr.Manager) string {
	legacyCertDir := ""
	if dir := configDirOf(cm); dir != "" {
		legacyCertDir = filepath.Join(dir, "config.json")
	}
	// 显式覆盖（测试隔离 / 便携部署）：QING_CONFIG_DIR 指向目录
	if td := strings.TrimSpace(os.Getenv("QING_CONFIG_DIR")); td != "" {
		_ = os.MkdirAll(td, 0o755)
		return filepath.Join(td, "config.json")
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return legacyCertDir
	}
	gdir := filepath.Join(dir, globalConfigDir)
	gpath := filepath.Join(gdir, "config.json")
	if _, err := os.Stat(gpath); os.IsNotExist(err) {
		if mkErr := os.MkdirAll(gdir, 0o755); mkErr == nil {
			for _, src := range []string{
				legacyCertDir, // 更早的证书目录内配置
			} {
				if src == "" {
					continue
				}
				if data, rdErr := os.ReadFile(src); rdErr == nil {
					_ = os.WriteFile(gpath, data, 0o644) // 迁移失败静默，等价首次使用
					break
				}
			}
		}
	}
	return gpath
}

// loadConfig 从磁盘读取历史设置，覆盖默认值（字段缺失时保留默认）。
func (a *Server) loadConfig() {
	if a.configPath == "" {
		return
	}
	data, err := os.ReadFile(a.configPath)
	if err != nil {
		return
	}
	// 先探测 capturing 字段是否存在于配置里（老版本没有，不能当作 false）
	var probe map[string]json.RawMessage
	if json.Unmarshal(data, &probe) == nil {
		_, a.capturingExplicit = probe["capturing"]
		_, a.autoDebugExplicit = probe["autoDebug"]
		// ：incognito 是本轮新增的 bool 字段，
		// 必须和 capturing / autoDebug 一样走「显式出现过才覆盖」——
		// 否则缺省配置会被零值 false 冲掉，而显式的 false 又无法与缺省区分。
		_, a.incognitoExplicit = probe["incognito"]
		// ：补 7 个此前只落盘不回读的字段。
		_, a.breakpointTimeoutExplicit = probe["breakpointTimeoutSec"]
		_, a.uiLogsExplicit = probe["uiLogs"]
		_, a.jankLevelExplicit = probe["jankLevel"]
		_, a.stickyCookieExplicit = probe["stickyCookie"]
		_, a.stickyAuthExplicit = probe["stickyAuth"]
		_, a.stickyHostsExplicit = probe["stickyHosts"]
		_, a.sysProxyWrittenExplicit = probe["sysProxyWritten"]
		_, a.loopbackExplicit = probe["sysProxyLoopback"]
		_, a.h2Explicit = probe["h2Enabled"]
		// maxFlows：0 是合法值（=不限制），所以不能靠零值判断，必须探测键是否出现过。
		_, a.maxFlowsExplicit = probe["maxFlows"]
		_, a.flowBytesBudgetExplicit = probe["flowBytesBudget"]
		_, a.historyRetentionExplicit = probe["historyRetentionDays"]
		_, a.skipLocalhostExplicit = probe["skipLocalhost"]
		_, a.stripAltSvcExplicit = probe["stripAltSvc"]
		_, a.allowLegacyTLSExplicit = probe["allowLegacyTls"]
		_, a.quicModeExplicit = probe["quicMode"]
		_, a.hostClientCertsExplicit = probe["hostClientCerts"]
	}
	var saved Config
	if err := json.Unmarshal(data, &saved); err != nil {
		return
	}
	a.cfgMu.Lock()
	// 仅覆盖有意义的字段，避免空值把默认配置冲掉
	if saved.ProxyType != "" {
		a.cfg.ProxyType = saved.ProxyType
	}
	if saved.ListenIP != "" {
		a.cfg.ListenIP = saved.ListenIP
	}
	if saved.Port > 0 {
		a.cfg.Port = saved.Port
	}
	if saved.Theme != "" {
		a.cfg.Theme = saved.Theme
	}
	if saved.Locale != "" {
		a.cfg.Locale = saved.Locale
	}
	a.cfg.SystemProxy = saved.SystemProxy
	a.cfg.AutoDecrypt = saved.AutoDecrypt
	a.cfg.SysProxyAuto = saved.SysProxyAuto
	if saved.SysProxyRule >= 1 && saved.SysProxyRule <= 3 {
		a.cfg.SysProxyRule = saved.SysProxyRule
	}
	if a.loopbackExplicit {
		a.cfg.SysProxyLoopback = saved.SysProxyLoopback
	}
	// HTTP/2：只有配置里显式写过才覆盖（bool 的零值是 false，不能拿来做「缺省」判断）
	if a.h2Explicit {
		a.cfg.H2Enabled = saved.H2Enabled
	}
	// 抓包策略（A2/A3/A6/A11）
	if saved.IgnoreHosts != "" {
		a.cfg.IgnoreHosts = saved.IgnoreHosts
	}
	// 上游证书默认策略为放行自签证书并记录告警标记：
	// 旧配置里未带 sslInsecureUserSet 且为 false 属于历史默认值，平滑迁移至默认 true；
	// 用户显式在设置中切回 false 后会落盘 sslInsecureUserSet=true，永久尊重用户选择。
	if saved.SSLInsecureUserSet || saved.SSLInsecure {
		a.cfg.SSLInsecure = saved.SSLInsecure
		a.cfg.SSLInsecureUserSet = saved.SSLInsecureUserSet
	}
	if saved.UpstreamCAFile != "" {
		a.cfg.UpstreamCAFile = saved.UpstreamCAFile
	}
	if saved.ClientCertFile != "" {
		a.cfg.ClientCertFile = saved.ClientCertFile
		a.cfg.ClientKeyFile = saved.ClientKeyFile
		a.cfg.ClientCertPassword = saved.ClientCertPassword
	}
	if a.hostClientCertsExplicit {
		a.cfg.HostClientCerts = saved.HostClientCerts
	}
	if a.allowLegacyTLSExplicit {
		a.cfg.AllowLegacyTLS = saved.AllowLegacyTLS
	}
	if a.skipLocalhostExplicit {
		a.cfg.SkipLocalhost = saved.SkipLocalhost
	}
	if a.stripAltSvcExplicit {
		a.cfg.StripAltSvc = saved.StripAltSvc
	}
	if a.quicModeExplicit && saved.QUICMode != "" {
		a.cfg.QUICMode = saved.QUICMode
	}
	a.cfg.AntiCache = saved.AntiCache
	a.cfg.AntiComp = saved.AntiComp
	if saved.DetailW >= 20 && saved.DetailW <= 80 {
		a.cfg.DetailW = saved.DetailW
	}
	if saved.DetailH >= 20 && saved.DetailH <= 80 {
		a.cfg.DetailH = saved.DetailH
	}
	if saved.Layout != "" {
		a.cfg.Layout = saved.Layout
	}
	if saved.DetSplit > 0 {
		a.cfg.DetSplit = saved.DetSplit
	}
	if saved.SplitHorizontal > 0 {
		a.cfg.SplitHorizontal = saved.SplitHorizontal
	}
	if saved.SplitVertical > 0 {
		a.cfg.SplitVertical = saved.SplitVertical
	}
	if saved.UpstreamProxy != "" {
		a.cfg.UpstreamProxy = saved.UpstreamProxy
	}
	// H12：模式/规则按「有值才覆盖」（空 = 不限制，避免空值冲掉）
	if saved.UpstreamProxyMode != "" {
		a.cfg.UpstreamProxyMode = saved.UpstreamProxyMode
	}
	if saved.UpstreamProxyRules != "" {
		a.cfg.UpstreamProxyRules = saved.UpstreamProxyRules
	}
	if saved.UpstreamProxyEnabled != nil {
		a.cfg.UpstreamProxyEnabled = saved.UpstreamProxyEnabled
	}
	if saved.UpstreamFallbackDirect != nil {
		a.cfg.UpstreamFallbackDirect = saved.UpstreamFallbackDirect
	}
	if saved.UpstreamBypassLocal != nil {
		a.cfg.UpstreamBypassLocal = saved.UpstreamBypassLocal
	}
	if len(saved.UpstreamProxyPresets) > 0 {
		a.cfg.UpstreamProxyPresets = saved.UpstreamProxyPresets
	}
	if saved.UpstreamProxyActiveID != "" {
		a.cfg.UpstreamProxyActiveID = saved.UpstreamProxyActiveID
	}
	// ：代理认证与来源白名单（按「有值才覆盖」策略，避免空值冲掉默认）
	if saved.ProxyAuthUser != "" {
		a.cfg.ProxyAuthUser = saved.ProxyAuthUser
		a.cfg.ProxyAuthPass = saved.ProxyAuthPass
	}
	if saved.ProxyAllowClients != "" {
		a.cfg.ProxyAllowClients = saved.ProxyAllowClients
	}
	if saved.ProxyAccessMode != "" {
		a.cfg.ProxyAccessMode = saved.ProxyAccessMode
	}
	// 转发策略（A13/A10/A16）：同样「有值才覆盖」，避免空值把默认冲掉
	if saved.BlockHosts != "" {
		a.cfg.BlockHosts = saved.BlockHosts
	}
	if saved.AllowHosts != "" {
		a.cfg.AllowHosts = saved.AllowHosts
	}
	if saved.MapLocal != "" {
		a.cfg.MapLocal = saved.MapLocal
	}
	// flowBytesBudget 的 0 是合法值（=关闭）；只有显式写过才覆盖默认值。
	if saved.FlowBytesBudget != 0 || a.flowBytesBudgetExplicit {
		a.cfg.FlowBytesBudget = saved.FlowBytesBudget
	}
	// 保存路径 + 正文落盘上限：bodySizeLimit / bodySpoolDisabled
	// 两键已随功能删除 —— 老配置里的同名键会被 Unmarshal 忽略（结构体里没字段了）。
	a.cfg.StoragePath = saved.StoragePath
	a.cfg.BodySpoolMaxFileMB = saved.BodySpoolMaxFileMB
	a.cfg.BodySpoolMaxTotalMB = saved.BodySpoolMaxTotalMB
	// MaxFlows：0 是合法值（=不限制），只有配置里显式出现过该键才覆盖出厂默认 50000。
	// （不能像 flowBytesBudget 那样用 `!= 0` 判断 —— 那会把显式的 0 当缺省忽略掉。）
	if a.maxFlowsExplicit {
		a.cfg.MaxFlows = saved.MaxFlows
	}
	// 历史目录/保留天数：historyDir 只作一次性迁移；
	// 保留天数 0 是合法值，按「显式写过」判断。
	if saved.HistoryDir != "" {
		a.cfg.HistoryDir = saved.HistoryDir
	}
	if a.historyRetentionExplicit {
		a.cfg.HistoryRetentionDays = saved.HistoryRetentionDays
	}
	if a.cfg.HistoryRetentionDays < 0 {
		a.cfg.HistoryRetentionDays = 0
	}
	// 负数 maxFlows 一律归一为 0（=不限制），保证 GET 读回与行为一致（D-MF-2）。
	if a.cfg.MaxFlows < 0 {
		a.cfg.MaxFlows = 0
	}
	if a.autoDebugExplicit {
		a.cfg.AutoDebug = saved.AutoDebug
	}
	if a.capturingExplicit {
		a.cfg.Capturing = saved.Capturing
	}
	// ：补上 Incognito 的回读。
	// 漏了这行的后果（复核实测）：
	// 磁盘 config.json incognito=true → 启动后内存 incognito=false
	// → 无痕实际不生效（流量照常写历史）
	// → 再改一次任何无关设置，磁盘的 true 被写成 false（用户设置永久丢失）
	// SPEC §3.2 明写「开关存内核配置（config.json 的 incognito）」，存了必须读回来。
	if a.incognitoExplicit {
		a.cfg.Incognito = saved.Incognito
	}
	// ：补 7 个此前漏读的字段。
	// 漏读的后果（复核实测）：写盘带这些键 → 重启后内存全丢 → 再改任何无关设置
	// 就把磁盘上的值冲成零值（用户设置永久丢失）。
	if a.breakpointTimeoutExplicit {
		a.cfg.BreakpointTimeoutSec = saved.BreakpointTimeoutSec
	}
	if a.uiLogsExplicit {
		a.cfg.UILogs = saved.UILogs
	}
	if a.jankLevelExplicit {
		a.cfg.JankLevel = saved.JankLevel
	}
	if a.stickyCookieExplicit {
		a.cfg.StickyCookie = saved.StickyCookie
	}
	if a.stickyAuthExplicit {
		a.cfg.StickyAuth = saved.StickyAuth
	}
	if a.stickyHostsExplicit {
		a.cfg.StickyHosts = saved.StickyHosts
	}
	// SysProxyWritten：崩溃残留认领的硬证据，必须回读（见 Config 里那段注释）。
	// 空串是合法值（= 不认为持有代理），所以只能用 explicit 判断。
	if a.sysProxyWrittenExplicit {
		a.cfg.SysProxyWritten = saved.SysProxyWritten
	}
	if tok := strings.TrimSpace(saved.CollabToken); tok != "" {
		a.cfg.CollabToken = tok
	}
	if src := normalizeUpdateSourceMode(saved.UpdateSource); src != "" {
		a.cfg.UpdateSource = src
	}
	if cm := strings.TrimSpace(saved.UpdateCustomMirror); cm != "" {
		if norm, err := normalizeCustomMirrorPrefix(cm); err == nil {
			a.cfg.UpdateCustomMirror = norm
		}
	}
	a.cfgMu.Unlock()
	// 同步自动解密开关到代理
	a.srv.SetAutoDecrypt(a.cfg.AutoDecrypt)
}

// saveConfig 把当前配置写盘（失败静默，不阻塞主流程）。
func (a *Server) saveConfig() {
	if a.configPath == "" {
		return
	}
	a.cfgMu.Lock()
	data, _ := json.MarshalIndent(a.cfg, "", "  ")
	a.cfgMu.Unlock()
	// 完整性修复 #8：配置必须原子写。直接 os.WriteFile 若写到一半被中断
	// （进程被杀 / 磁盘写满），磁盘上会留下半截 JSON —— 下次启动解析失败，
	// 用户看到的就是「配置全丢」。临时文件 + fsync + rename 保证要么旧要么新。
	if err := atomicWriteFile(a.configPath, data, 0o644); err != nil {
		log.Printf("配置写入失败(%s): %v", a.configPath, err)
	}
}

// atomicWriteFile 通过共享原子落盘工具写入配置，避免并发写临时文件竞态。
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	return atomicfile.WriteFile(path, data, perm)
}
