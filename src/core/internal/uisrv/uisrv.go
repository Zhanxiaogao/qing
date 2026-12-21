// Package uisrv 提供抓包内核的本地管理 API 与内嵌界面服务。
package uisrv

import (
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"path/filepath"
	"qing/core/internal/ai"
	"qing/core/internal/appver"
	"qing/core/internal/certmgr"
	"qing/core/internal/grpcclient"
	"qing/core/internal/history"
	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
	"qing/core/internal/rest"
	"qing/core/internal/shellapi"
	"qing/core/internal/socks5"
	"qing/core/internal/sysnet"
	"qing/core/internal/sysops"
	"qing/core/internal/tun"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// uiFS 与 embeddedAndroidCertModuleZip 由 embed_desktop.go / embed_android.go 按构建目标注入。

// Server 封装 API 路由与内嵌界面。
type Server struct {
	srv     *proxy.Server
	certMgr *certmgr.Manager
	socks   *socks5.Server
	tunCtrl *tun.Controller
	mux     *http.ServeMux

	// hist 是历史记录的权威落盘库。
	// 前端拿到的批次只是索引，详情/正文/WS 都从这里读。
	hist *history.Store
	// importTabs 托管「打开文件」形成的只读会话标签（HAR / .flow），见 import_tabs.go。
	importTabs *importTabStore
	// histWarmOnce 保证「过期清理 + 磁盘统计预热」只在首次打开历史时跑一次。
	// 以前这两件事在启动时跑，会碰整棵历史树把窗口拖住 55s，见 history_api.go 的 historyWarm。
	histWarmOnce sync.Once

	// histRun* 记录前端最近一次 /api/history/save 用的批次标识（appRunId +
	// startedAt）：退出链的服务端兜底落盘 FlushHistoryNow 用同一标识并入该批次，
	// 维持历史库「一次应用运行 = 一个批次」的设计约定（mac-parity 工单 #12）。
	// histRunFallbackID 是前端从未保存过时现场生成的兜底批次 id（run-shell-*）。
	histRunMu         sync.Mutex
	histRunID         string
	histRunStartedAt  int64
	histRunFallbackID string

	// ui 提供界面资源：exe 同级 ui\ 优先、内嵌兜底、按 mtime 热重载（见 ui_assets.go）。
	ui      *uiAssets
	bundler *uiBundler

	// dist 是新前端产物 FS（dist/ 为根，入口路径形如 app/qr.html，见 ui_newui.go）。
	// embed 兜底；接缝 B 测试直接整体替换注入内存产物。磁盘热重载归工单 #22。
	dist fs.FS

	cfgMu          sync.Mutex
	cfg            Config
	configPath     string // 配置文件路径；非空时设置会自动持久化
	onLocaleChange func(effective string)
	// capturingExplicit 记录配置文件里是否显式保存过 capturing 字段。
	// 老版本 config.json 没有该字段，此时应默认视为"抓包中"而不是被 JSON 零值冲掉。
	capturingExplicit bool

	// autoDebugExplicit 记录配置文件里是否显式保存过 autoDebug 字段（需求3）。
	// 老配置没有该字段时，沿用旧的"启动即抓包"行为，避免升级后行为突变。
	autoDebugExplicit bool

	// incognitoExplicit 记录配置里是否显式写过 incognito。
	// 与 autoDebug / capturing 同理：bool 零值是 false，不能拿零值当「缺省」，
	// 否则「用户显式关掉无痕」和「老配置没这个键」会被混为一谈。
	incognitoExplicit bool

	// ：以下 6 个字段此前**只落盘不回读**，
	// 导致「重启后设置丢失 + 下次保存把磁盘值冲成零值」。全部走 explicit 探测。
	//
	// 为什么必须逐个 explicit：这些字段的类型零值（false / 0 / ""）都是合法值，
	// 不能像字符串那样用 `!= ""` 判断「配置里有没有」。
	breakpointTimeoutExplicit bool
	uiLogsExplicit            bool
	jankLevelExplicit         bool
	stickyCookieExplicit      bool
	stickyAuthExplicit        bool
	stickyHostsExplicit       bool
	// sysProxyWrittenExplicit 单独说明：它不是用户设置，而是**崩溃残留认领的硬证据**
	// （见 Config.SysProxyWritten 的注释）。漏读的后果是 P2-2 修复失效 ——
	// 每次启动后它都是空，认领判据①永久失效，只能退化到会误判的启发式。
	sysProxyWrittenExplicit bool

	// loopbackExplicit 记录配置里是否显式写过 sysProxyLoopback（j版）。
	// 老配置无该字段时保持出厂默认 true（勾选配置回环）。
	loopbackExplicit bool

	// h2Explicit 记录配置里是否显式写过 h2Enabled。
	// 老配置没有该字段时必须保持出厂默认 true（开启），不能被 JSON 零值冲成「关闭」。
	h2Explicit bool

	// maxFlowsExplicit 记录配置里是否显式写过 maxFlows。
	// 0 是合法值（=不限制），不能用零值判断，必须探测键是否出现过：
	// 没写过 → 保持出厂默认 50000；写过（含 0）→ 按写的来。
	maxFlowsExplicit bool

	// flowBytesBudgetExplicit 同 maxFlows 的道理：
	// 0 是合法值（=关闭），profile 里显式写 0 不能被「默认值」盖回去。
	flowBytesBudgetExplicit bool

	// historyRetentionExplicit 记录配置里是否显式写过 historyRetentionDays。
	// 0 是合法值（=永远保留），不能靠零值判断缺省。
	historyRetentionExplicit bool
	// P1 协议与抓包增强字段的显式探测标记
	skipLocalhostExplicit   bool
	stripAltSvcExplicit     bool
	allowLegacyTLSExplicit  bool
	quicModeExplicit        bool
	hostClientCertsExplicit bool

	// sysProxyWasOn 记录"关闭抓包前系统代理是否开着"，用于重新开启抓包时恢复。
	sysProxyWasOn atomic.Bool

	// listenMu 串行化监听切换：旧监听关闭→新监听同步就绪是一组原子过程，
	// 避免连续多次配置/开关请求交叉重启导致最终无监听可用。
	listenMu sync.Mutex

	// ---- 列表视图配置----
	// 懒加载：第一次读 / 写时才去碰磁盘（见 listui.go）。
	// 故意与 cfg 分开一把锁 —— 列配置的写入频次（拖列宽）比设置项高得多，
	// 没必要去抢配置那把锁。
	listuiMu sync.Mutex
	listui   *ListUI

	// ---- SSL 解密策略----
	// 形状 = {profiles[], index, isEnabled}，替代旧的 config.json ignoreHosts 单一字符串。
	// 独立锁 + 独立文件：它直接决定 MITM 判定，与 listui 那种纯显示偏好不是一类。
	sslmu sync.Mutex
	sslui *SSLProxying

	// ---- AI 操作----
	// aiStore 是 ai.json 的读写器；aiClient 是直连的模型客户端；
	// aiConvs 是「对话 id → 服务端状态」，让多轮对话与审批在服务端闭环。
	aiMu     sync.Mutex
	aiStore  *ai.Store
	aiClient *ai.Client
	aiConvs  map[string]*aiConv
	// aiWorkDirDefault 是「设置里没填工作目录」时的运行时回退（不落盘）。
	aiWorkDirDefault string
	// aiOutputs 是「大输出托管」目录的读写器（%APPDATA%\qing\ai-output）。
	aiOutputs *ai.OutputStore
	// aiSchedStarted 保证调度器只起一次（见 StartAIScheduler）。
	aiSchedStarted bool

	// ---- MCP server（供外部 AI 客户端调用）----
	// mcp 是端点运行时状态（server 实例 / token / body 落盘器）。
	mcp mcpState
	// mcpLan 是独立局域网 MCP 监听器（仅挂载 /mcp，与管理 API 隔离）。
	mcpLan mcpLanState
	// captureCtrlMu / captureCtrl 是平台级抓包启停钩子（Android 注入 VpnService 控制）。
	captureCtrlMu sync.RWMutex
	captureCtrl   func(action string) (string, error)
	// mcpApproval 是「单卡队列」审批状态（SPEC §2 #14）。
	mcpApproval mcpApprovalState
	// mcpSubs 是主窗口订阅 MCP 审批事件的 SSE 通道集合。
	// 不能复用 AI 聊天那条：那条是请求级的，MCP 审批没有对应的浏览器请求。
	mcpSubs mcpSubsState
	// apiAddrMu / apiAddr 记下 ListenAndServe / StartUIServer 实际用的本机地址，
	// 让设置页能显示一个「可直接填进 MCP 客户端」的端点 URL；uiSrv 供 Shutdown 优雅关闭。
	apiAddrMu           sync.Mutex
	apiAddr             string
	uiSrv               *http.Server
	disableLANDiscovery bool

	// ---- 手机应用信息同步与图标持久缓存----
	// appMetaCache 缓存「Android 包名 → 应用名 / 图标」表：启动时从 app-icons/mobile/meta.json
	// 恢复历史应用名（图标按需读盘），收到 CMFA 新推送时实时覆盖并落盘。
	// appMetaPushed 只记本轮运行期间 CMFA 实时推送过的包名，供 /qing/ping 返回 apps 计数，
	// 确保 qing 重启后 CMFA 仍能感知并自动重推最新列表。
	appMetaMu     sync.RWMutex
	appMetaCache  map[string]appMeta
	appMetaPushed map[string]struct{}
	appIconCache  *appIconCache
	appMetaRev    atomic.Int64
	appMetaSubsMu sync.Mutex
	appMetaSubs   map[chan int64]struct{}
	// pingMu / pingBuckets 是 GET /qing/ping 的按来源 IP 令牌桶限流，
	// 允许正常双端口回退与并发健康检查突发，同时拦住持续高频扫描。
	pingMu      sync.Mutex
	pingBuckets map[string]*pingTokenBucket

	// ---- 本机证书信任检测与自动解密门禁----
	certTrustGate   bool
	certChecker     func(certPath string) sysops.CertTrustStatus
	certInstaller   func(certPath string) error
	certStatusMu    sync.Mutex
	certStatusCache sysops.CertTrustStatus
	certStatusAt    time.Time

	// ---- 手机端局域网协同配对令牌与进程实例标识 ----
	collabMu    sync.Mutex
	collabToken string
	instanceID  string

	// ---- 配置/规则变更轻量 SSE 广播 ----
	// 让独立规则窗口在 AI 工具或其它窗口修改配置后即时热刷新。
	cfgSubsMu sync.Mutex
	cfgSubs   map[chan configChangeEvent]struct{}
	cfgRev    atomic.Int64

	// ---- REST API 测试（自主发送请求 / 集合 / 环境变量 / WebSocket 客户端）----
	restStore  *rest.Store
	restClient *rest.Client
	wsClient   *rest.WSManager

	// ---- gRPC 调试客户端与 Protobuf Reflection 缓存 ----
	grpcMgr          *grpcclient.SessionManager
	grpcStore        *grpcclient.Store
	protoReflMu      sync.Mutex
	protoReflCache   map[string]proxy.ReflectionCacheEntry
	protoReflSeq     uint64
	protoReflSaveMu  sync.Mutex
	protoReflWritten uint64

	// ---- 检查更新缓存与内置下载器运行时状态 ----
	updState updateRuntimeState
}

// New 构造一个管理服务。
// startupCapturing 决定「启动时是否进入抓包」。
//
// 抽成纯函数是为了能穷举四种组合 —— 这段逻辑踩过一次优先级反转的坑，
// 靠「起真 Server 跑」既慢又会被端口/环境干扰（实测跑一组要 600 秒）。
//
// 优先级（三条都要成立）：
//
// ① autoDebug 显式存在 → 它就是启动态的唯一真源（需求3 / SPEC §1.5「自动启用」）
// ② autoDebug 缺省 + capturing 显式存在 → 尊重上次落盘的 capturing（老配置兼容）
// ③ 两个都缺省（极老配置）→ 沿用「启动即抓包」的历史行为
//
// 反例（曾经错过的实现）：把 ① ② 的顺序倒过来（capturing 永远赢）会导致
//
// autoDebug=true + capturing=false → 不抓包（自动启用失效）
// autoDebug=false + capturing=true → 抓包（启动不抓包失效，还会真写系统代理）
func startupCapturing(autoDebugExplicit, autoDebug, capturingExplicit, savedCapturing bool) bool {
	if autoDebugExplicit {
		return autoDebug
	}
	if capturingExplicit {
		return savedCapturing
	}
	return true
}

// defaultCertChecker 默认读取系统根证书存储状态；单测可临时替换以覆盖跨平台门控分支。
var defaultCertChecker = sysops.CheckCertInstalled

func New(httpSrv *proxy.Server, cm *certmgr.Manager, initial Config) *Server {
	gate := initial.EnforceCertTrustGate
	if v := strings.TrimSpace(os.Getenv("QING_CERT_GATE")); v == "1" {
		gate = true
	} else if v == "0" {
		gate = false
	}
	checker := defaultCertChecker
	if checker == nil {
		checker = sysops.CheckCertInstalled
	}
	a := &Server{
		srv:           httpSrv,
		certMgr:       cm,
		mux:           http.NewServeMux(),
		ui:            newUIAssets(),
		dist:          newDistSource(),
		bundler:       newUIBundler(),
		cfg:           initial,
		appMetaCache:  make(map[string]appMeta),
		appMetaPushed: make(map[string]struct{}),
		appMetaSubs:   make(map[chan int64]struct{}),
		cfgSubs:       make(map[chan configChangeEvent]struct{}),
		pingBuckets:   make(map[string]*pingTokenBucket),
		certTrustGate: gate,
		certChecker:   checker,
	}
	// 配置文件全局存放：%APPDATA%\qing\config.json（跨版本/跨目录共享，j版）。	// 首次使用全局路径时，若旧版证书目录下存在 config.json 则自动迁移一份过去。
	// 启动阶段计时：用户报「双击后窗口要等约 10 秒才出来」，
	// 而窗口显示要等后端 goroutine 跑完 New（见 cmd/desktop/main.go 的 join/nav/show），
	// 所以必须在 New 内部留下每段耗时，下次再慢能直接看出是哪一段。
	// 这个日志每次启动只多十来行，代价可以接受（StartupLog 自己会裁到最近 N 行）。
	bootT := time.Now()
	bootMark := func(step string) {
		StartupLog("boot", "phase", "step="+step, "ms", strconv.FormatInt(time.Since(bootT).Milliseconds(), 10))
		bootT = time.Now()
	}
	a.configPath = chooseConfigPath(cm)
	bootMark("configPath")
	a.initAppIconCache()
	bootMark("initAppIconCache")
	a.importTabs = newImportTabStore()
	a.initAI()
	bootMark("initAI")
	// MCP 端点在 initAI 之后初始化（它要读 ai.json 的配置与 token）。
	// 失败不阻断启动：MCP 是附加能力，原因见 StartupLog / 设置页。
	a.initMCP()
	bootMark("initMCP")
	// 外置 UI：启动日志记一行「去哪找 ui 目录 / 每个资源的来源 / 磁盘⇄内嵌是否一致」
	// （不一致只告警不阻断；常见成因是「改了源码但忘了 ui-sync」）。
	a.ui.logStartup()
	bootMark("uiLog")
	// 新前端产物摘要（工单 #22）：磁盘热重载目录 / 来源 / 文件数 / 界面指纹
	// （指纹对 dist 清单求值，产物变则指纹变——排障时据此分辨跑的是哪一版新前端）。
	logNewUIDist(a.dist)
	bootMark("newuiLog")
	// j版新字段出厂默认（写在 loadConfig 前；配置文件显式给出时会被覆盖）
	a.cfg.SysProxyRule = 1
	a.cfg.SysProxyLoopback = true
	a.cfg.DetailW = 40
	a.cfg.DetailH = 40
	a.cfg.H2Enabled = true                         // 出厂默认开启 HTTP/2（老配置里没这个字段也保持开启）
	a.cfg.SSLInsecure = true                       // 默认放行上游自签/测试证书并在详情告警，设置页可切回严格校验
	a.cfg.QUICMode = proxy.QUICModeBlock           // 默认阻断 QUIC 强制回落 TCP（P5 后可切 mitm）
	a.cfg.MaxFlows = defaultMaxFlows               // 会话保留上限出厂默认（配置里显式写过 maxFlows 时被覆盖）
	a.cfg.HistoryRetentionDays = 3                 // 历史默认保留 3 天（显式写过 0 时=永远）
	a.cfg.FlowBytesBudget = defaultFlowBytesBudget // 正文常驻字节预算默认 512MB（显式写 0 = 关闭）
	a.loadConfig()
	i18n.SetActiveLocale(a.EffectiveLocale())
	// 把内存护栏与无痕开关推给抓包内核：loadConfig 之后内核还不知道这些值，
	// 不能等前端 POST 一次配置才生效。
	a.srv.SetFlowBytesBudget(a.cfg.FlowBytesBudget)
	a.srv.SetIncognito(a.cfg.Incognito)
	bootMark("loadConfig")
	a.initHistory()
	bootMark("initHistory")
	a.initREST()
	bootMark("initREST")

	// ---- SSL 解密策略----
	// 顺序要紧：
	// 1) 先把旧的 ignoreHosts 迁成 profile（仅在 sslproxying.json 不存在时）
	// 2) 迁移成功后**从 config.json 删掉 ignoreHosts 字段**（用户定板：直接替换、不保留）
	// 3) 从 sslproxying.json 读生效配置并下发内核
	// 4) ：把旧「ignoreHosts ⇄ profile 自动同步」写坏的配置救回来（只在证据充分时删）
	//
	// 为什么第 4 步要做：那条同步链路会让 ignoreHosts 与 profile 互相喂食，最终把策略推成
	// exclude "*"（全部域名都不解密），用户看到的就是「SSL 设置莫名其妙被改了」。
	// 同步链路已删（见 sslproxying.go），这里只负责清理历史脏数据。
	a.sslmu.Lock()
	sslPath := a.sslProxyingPath()
	sslFileExists := false
	if sslPath != "" {
		_, statErr := os.Stat(sslPath)
		sslFileExists = statErr == nil
	}
	if a.migrateIgnoreHostsLocked(a.cfg.IgnoreHosts) {
		// 迁移完成 ⇒ 旧字段作废，落盘时不再写它（见 saveConfig 里的 has("ignoreHosts") 分支）
		a.cfg.IgnoreHosts = ""
		a.dropIgnoreHostsFromDisk()
		sslFileExists = true
	}
	s := a.loadSSLProxying()
	healed := a.healSyncedIgnoreHostsLocked(a.cfg.IgnoreHosts)
	if healed || a.cfg.IgnoreHosts != "" {
		// 旧字段已彻底失去作用（迁移或自愈完成后没人再读它）⇒ 清掉磁盘残留，
		// 免得回滚到旧版本时它又被当成真配置读一遍。
		a.cfg.IgnoreHosts = ""
		a.dropIgnoreHostsFromDisk()
	}
	// 新设备首次启动保护：尚未保存过 sslproxying.json 且明确检测到本机尚未安装根 CA 时，
	// 默认先关闭自动解密，避免「新装打开就显示成功，一抓包全网 HTTPS 报错」。
	if a.certTrustGate && !sslFileExists {
		st := a.certTrustStatus(true)
		if st.Verified && !st.Installed {
			s.Cfg.IsEnabled = false
			a.cfgMu.Lock()
			a.cfg.AutoDecrypt = false
			a.cfgMu.Unlock()
			a.srv.SetAutoDecrypt(false)
			log.Printf("首次启动检测到本机尚未安装根 CA 证书，自动解密默认保持关闭")
		}
	}
	a.applySSLProxyingLocked()
	sslLoaded := s.Cfg
	a.sslmu.Unlock()
	if a.srv != nil {
		// 临时绕行表变更（新增/移除/清空）时广播 ssl 配置事件，让主窗口角标与 SSL 代理窗口实时刷新。
		a.srv.SetOnAutoBypassChange(func() {
			a.broadcastConfigChanged("ssl")
		})
	}
	bootMark("ssl")
	log.Printf("SSL 解密策略已加载：%d 套配置，选中 #%d（%s），总开关=%v",
		len(sslLoaded.Profiles), sslLoaded.Index,
		func() string {
			if p := sslLoaded.Active(); p != nil {
				return p.Name
			}
			return "无"
		}(), sslLoaded.IsEnabled)
	// 需求3：启动时的抓包状态由「自动调试」决定。
	// autoDebug = true → 启动即进入抓包（监听）
	// autoDebug = false → 启动时不自动抓包（保持暂停，需手动点「调试」）
	// 兼容老配置：若配置文件里没写过 autoDebug，则沿用"首次启动即可用"的旧行为。
	//
	// ：优先级必须保持「autoDebug 优先」。
	//
	// ⚠ 这里踩过一次坑，记下来：上一版为了修「显式 capturing:false 被翻成 true」，
	// 把优先级整个反转成「capturing 永远赢」，结果两个方向的语义同时失效 ——
	// autoDebug=true + capturing=false → 不抓包（SPEC §1.5「自动启用」失效）
	// autoDebug=false + capturing=true → 抓包（需求3「启动不抓包」失效，还会真写系统代理）
	//
	// 正确优先级（三条都成立）：
	// ① autoDebug 显式存在 → 它就是启动态的唯一真源（需求3 / SPEC §1.5）
	// ② autoDebug 缺省 + capturing 显式存在 → 尊重上次落盘的 capturing（老配置兼容）
	// ③ 两个都缺省（极老配置）→ 沿用「启动即抓包」的历史行为
	a.cfg.Capturing = startupCapturing(a.autoDebugExplicit, a.cfg.AutoDebug,
		a.capturingExplicit, a.cfg.Capturing)
	a.socks = socks5.New(listenAddr(a.cfg), cm, httpSrv)
	// ：单端口协议复用 + SOCKS 隧道接管。
	// HTTP 监听器遇到 0x04/0x05 交给 SOCKS；SOCKS CONNECT 成功后交给 proxy 的 MITM 主流程。
	a.srv.SetSOCKSAcceptor(a.socks.ServeConn)
	a.socks.SetTunnelHandler(a.srv)
	bootMark("socks")
	// FUNC-7 + H12 + ：恢复二级代理地址、开关、回退直连与本地绕行策略（失败只记日志，不阻断启动）
	if err := a.applyUpstreamConfig(a.cfg); err != nil {
		log.Printf("恢复二级代理配置失败(%s): %v", a.cfg.UpstreamProxy, err)
		// 即使地址校验失败，仍把回退与绕行默认策略同步到内核
		httpSrv.SetUpstreamFallbackDirect(cfgUpstreamFallbackDirect(a.cfg))
		httpSrv.SetUpstreamBypassLocal(cfgUpstreamBypassLocal(a.cfg))
	}
	// ：HTTP/2 支持开关（构造时同步给代理）
	httpSrv.SetHTTP2(a.cfg.H2Enabled)
	bootMark("http2")
	// A24：断点挂起超时（启动时同步给代理；0 = 默认 60s）
	httpSrv.SetBreakpointTimeoutSec(a.cfg.BreakpointTimeoutSec)
	// A19：恢复「界面日志」开关（默认关）
	proxy.SetUILogs(a.cfg.UILogs)
	// 卡顿诊断日志档位：默认轻量档；顺带把目录建好，
	// 这样设置页「打开目录」在还没写过任何事件时也能用。
	SetJankLevel(a.cfg.JankLevel)
	_ = os.MkdirAll(filepath.Dir(jankPath()), 0o755)
	// A12：会话粘性（默认两个都关；记忆体只在内存里，重启即清空）
	httpSrv.SetStickyCookie(a.cfg.StickyCookie)
	httpSrv.SetStickyAuth(a.cfg.StickyAuth)
	httpSrv.SetStickyHosts(a.cfg.StickyHosts)
	// ：抓包策略（跳过解密 / 上游 TLS / anticache·anticomp）。
	// 启动阶段配置出错只记日志、不阻断启动 —— 否则用户填错一个路径就打不开工具了。
	if err := a.applyPolicy(a.cfg); err != nil {
		log.Printf("恢复抓包策略失败（已忽略该项，其余配置照常生效）: %v", err)
	}
	// 保存路径 / 正文与历史落盘目录。
	// 即使上面策略恢复失败也要设：否则正文不落盘，用户看到的是「大响应抓不到」。
	a.applyBodySpool(a.cfg)
	a.initGRPC()
	a.initTUNController()
	// ：恢复代理认证 / 来源白名单（与 HTTP 代理、SOCKS5 两侧同步）
	bootMark("policy")
	httpSrv.SetProxyAuth(a.cfg.ProxyAuthUser, a.cfg.ProxyAuthPass)
	if err := httpSrv.SetProxyAllowClients(a.cfg.ProxyAllowClients); err != nil {
		log.Printf("恢复代理来源白名单失败(%s): %v", a.cfg.ProxyAllowClients, err)
	}
	if err := httpSrv.SetProxyAccessMode(a.cfg.ProxyAccessMode); err != nil {
		log.Printf("恢复来源控制模式失败(%s): %v", a.cfg.ProxyAccessMode, err)
	}
	bootMark("proxyAuth")
	a.routes()
	a.applySocksPolicy()
	bootMark("routes")
	// AI 调试端口：配置里开了就跟着启动；失败只告警不阻断启动。
	if err := a.applyAIProxy(); err != nil {
		StartupLog("boot", "ai-proxy", "err", err.Error())
	}
	return a
}

// CurrentConfig 返回当前配置快照（供桌面入口应用主题等）。
func (a *Server) CurrentConfig() Config {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	return a.cfg
}

// SocksServer 返回 SOCKS5 服务器实例，供入口在需要时启动。
func (a *Server) SocksServer() *socks5.Server { return a.socks }

// Handler 返回带 CORS 与局域网白名单的完整路由处理器。
// Handler 返回 UI 端口的完整中间件链。
//
// 顺序：lanGuard（来源 IP）→ cors（跨源许可）→ csrfGuard（写操作加固）→ mux。
// cors 处理 OPTIONS 预检并直接返回，因此预检不会进到 csrfGuard。
func (a *Server) Handler() http.Handler {
	return a.lanGuard(a.corsMiddleware(a.csrfMiddleware(a.mux)))
}

// ListenAndServe 在指定地址启动服务（阻塞），内部使用防双栈分裂监听。
func (a *Server) ListenAndServe(addr string) error {
	ln, err := sysnet.ListenTCP(addr)
	if err != nil {
		return err
	}
	localAddr := normalizeLocalAPIAddr(ln.Addr().String(), addr)
	a.SetAPIAddr(localAddr)
	if a.srv != nil {
		a.srv.AddSelfAddr(addr)
		a.srv.AddSelfAddr(localAddr)
	}
	a.StartLANDiscovery()
	srv := &http.Server{
		Addr:              addr,
		Handler:           a.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	a.setUIServer(srv)
	return srv.Serve(ln)
}

// SetAPIAddr 记录实际管理端口地址，供桌面壳等直接启服入口同步局域网发现与配对端口信息。
func (a *Server) SetAPIAddr(addr string) {
	a.apiAddrMu.Lock()
	a.apiAddr = addr
	a.apiAddrMu.Unlock()
}

// APIAddr 返回实际用于 ListenAndServe 的地址（MCP 端点 URL 基于它拼）。
func (a *Server) APIAddr() string {
	a.apiAddrMu.Lock()
	defer a.apiAddrMu.Unlock()
	if a.apiAddr == "" {
		return "127.0.0.1:9001"
	}
	return a.apiAddr
}

func (a *Server) routes() {
	a.mux.HandleFunc("/api/flows", jankTimed("flows", a.handleFlows))
	// 二级代理增强：状态查询 / 连通性测试 / 立即重连 / 本机代理探测。
	a.mux.HandleFunc("/api/upstream/status", a.handleUpstreamStatus)
	a.mux.HandleFunc("/api/upstream/test", a.handleUpstreamTest)
	a.mux.HandleFunc("/api/upstream/retry", a.handleUpstreamRetry)
	a.mux.HandleFunc("/api/upstream/detect", a.handleUpstreamDetect)
	// 历史记录：权威落盘库的查询/保存/正文/WS/配置。
	a.mux.HandleFunc("/api/history", a.handleHistory)
	a.mux.HandleFunc("/api/history/", a.handleHistory)
	a.mux.HandleFunc("/api/flows/stream", a.handleStream)
	// 全量搜索：回到内核内部数据搜 body/头（列表只下发 Summary，搜不到）。
	a.mux.HandleFunc("/api/flows/search", a.handleFlowSearch)
	// 会话元数据：批量设置高亮 / 写备注。见 flowmeta.go。
	a.mux.HandleFunc("/api/flows/highlight", a.handleFlowHighlight)
	a.mux.HandleFunc("/api/flows/remark", a.handleFlowRemark)
	// 「标记已阅」（高亮子菜单里的一项，整行变暗）。
	a.mux.HandleFunc("/api/flows/read", a.handleFlowRead)
	a.mux.HandleFunc("/api/logs", a.handleLogs)     // A19：界面日志（增量拉取 / 清空）
	a.mux.HandleFunc("/api/sticky", a.handleSticky) // A12：会话粘性（记忆量查询 / 清空）
	a.mux.HandleFunc("/api/stats", a.handleStats)   // A23：流量统计报表（按维度聚合 + 排序）
	// 自动高亮规则（会话右键 →「高亮 ›」→「自动高亮规则」）。
	a.mux.HandleFunc("/api/autohighlight", a.handleAutoHighlight)
	// 列表视图配置（B2-2 保存筛选 / B2-3 列配置落后端）：列配置 + 保存的搜索条件。
	// 落 config.json 同目录的 listui.json，见 listui.go。
	a.mux.HandleFunc("/api/listui", a.handleListUI)
	// SSL 解密策略与自动绕行临时表
	a.mux.HandleFunc("/api/sslproxying", a.handleSSLProxying)
	a.mux.HandleFunc("/api/sslproxying/autobypass", a.handleSSLAutoBypass)
	// 配置/规则变更轻量 SSE 广播
	a.mux.HandleFunc("/api/config/stream", a.handleConfigStream)
	// AI 操作：配置 / 流式对话 / 审批 / 中断 / 清空 / 连通性自测。
	a.mux.HandleFunc("/api/ai/config", a.handleAIConfig)
	a.mux.HandleFunc("/api/ai/ping", a.handleAIPing)
	a.mux.HandleFunc("/api/ai/models", a.handleAIModels)
	a.mux.HandleFunc("/api/ai/profile/models", a.handleAIProfileModels)
	a.mux.HandleFunc("/api/ai/chat", a.handleAIChat)
	a.mux.HandleFunc("/api/ai/approve", a.handleAIApprove)
	a.mux.HandleFunc("/api/ai/stop", a.handleAIStop)
	a.mux.HandleFunc("/api/ai/reset", a.handleAIReset)
	a.mux.HandleFunc("/api/ai/history", a.handleAIHistory)
	a.mux.HandleFunc("/api/ai/history/image", a.handleAIHistoryImage)
	a.mux.HandleFunc("/api/ai/tasks/run", a.handleAITaskRun)
	a.mux.HandleFunc("/api/flow/", jankTimed("flow-detail", a.handleFlowDetail)) // 按需取单条详情 /api/flow/{id}
	// 重放 / 重发：单条 + 批量。同样必须各自单独注册。
	a.mux.HandleFunc("/api/replay", a.handleReplay)
	a.mux.HandleFunc("/api/replay-batch", a.handleReplayBatch)
	// 会话导出 / 导入：HAR 1.2 交换格式 + qing 自己的 .flow 存档。
	a.mux.HandleFunc("/api/export/har", a.handleExportHAR)
	a.mux.HandleFunc("/api/export/flow", a.handleExportFlow)
	a.mux.HandleFunc("/api/import/har", a.handleImportHAR)
	a.mux.HandleFunc("/api/import/flow", a.handleImportFlow)
	// 文件标签：打开 HAR/.flow 后常驻内存，供列表/搜索/正文/AI 共用（见 import_tabs.go）。
	a.mux.HandleFunc("/api/import/tab/open", a.handleImportTabOpen)
	a.mux.HandleFunc("/api/import/tab/", a.handleImportTab)
	a.mux.HandleFunc("/api/openfile", a.handleOpenFile)
	a.mux.HandleFunc("/api/rules", a.handleRules)
	// 重写总开关与文件夹：与规则数组分开，走局部更新契约。
	a.mux.HandleFunc("/api/rewrite/config", a.handleRewriteConfig)
	// 重写「替换响应 → 本地文件」文件上传（单体与协同通用，写入配置目录 rewrite_files/）
	a.mux.HandleFunc("/api/rewrite/upload", a.handleRewriteUpload)
	// 重写动态替换「变量助手」：同源解析请求样本 / 反查变量 / 试算预览 / 最近抓包列表。
	a.mux.HandleFunc("/api/rewrite/dynamic/inspect", a.handleDynamicInspect)
	a.mux.HandleFunc("/api/rewrite/dynamic/recent", a.handleDynamicRecent)
	// 重写局部修改「修改助手」：同源解析请求或响应样本 / 逐条试算 Diff / 最近抓包列表。
	a.mux.HandleFunc("/api/rewrite/modify/inspect", a.handleModifyInspect)
	a.mux.HandleFunc("/api/rewrite/modify/preview", a.handleModifyPreview)
	a.mux.HandleFunc("/api/rewrite/modify/recent", a.handleDynamicRecent)
	// 扩展拦截器：镜像 / 脚本。
	// 配置与规则**合一个端点**（界面上就是同一张表 + 同一个总开关，见 ext.go 文件头）。
	a.mux.HandleFunc("/api/interceptors", a.handleInterceptors)
	// 脚本功能辅助接口：脚本环境 / 脚本文件读写 / 我的模板。
	a.mux.HandleFunc("/api/script/env", a.handleScriptEnv)
	a.mux.HandleFunc("/api/script/file", a.handleScriptFile)
	a.mux.HandleFunc("/api/script/tpl", a.handleScriptTpl)
	// A9 过滤表达式校验（只读，POST 携带较长的表达式文本，见 filter.go）
	a.mux.HandleFunc("/api/filter/validate", a.handleFilterValidate)
	// 断点：配置读写 + 挂起列表 + 处置。
	// 注意三条都必须单独注册 —— Go 的 ServeMux 里不以 / 结尾的模式是**精确匹配**，
	// "/api/breakpoints" 不会顺带吃掉 "/api/breakpoints/pending"。
	a.mux.HandleFunc("/api/breakpoints", a.handleBreakpoints)
	a.mux.HandleFunc("/api/breakpoints/pending", a.handleBreakpointsPending)
	a.mux.HandleFunc("/api/breakpoints/extend", a.handleBreakpointExtend)
	a.mux.HandleFunc("/api/breakpoints/resolve", a.handleBreakpointResolve)
	a.mux.HandleFunc("/api/breakpoints/timeout", a.handleBreakpointTimeout)
	// 新增：草稿防抖写回（只写调试视图，不改客户端已放行的响应）
	a.mux.HandleFunc("/api/breakpoints/draft-sync", a.handleBreakpointDraftSync)
	a.mux.HandleFunc("/api/breakpoints/body", a.handleBreakpointBody)
	// 见 SPEC/ref §12
	a.mux.HandleFunc("/api/gateway", a.handleGateway)
	a.mux.HandleFunc("/api/gateway/import", a.handleGatewayImport)
	a.mux.HandleFunc("/api/gateway/export", a.handleGatewayExport)
	// 需求5：网速限制（网络环境模拟）
	a.mux.HandleFunc("/api/throttle", a.handleThrottle)
	a.mux.HandleFunc("/api/throttle/presets", a.handleThrottlePresets)
	a.mux.HandleFunc("/api/throttle/import", a.handleThrottleImport)
	a.mux.HandleFunc("/api/throttle/export", a.handleThrottleExport)
	a.mux.HandleFunc("/api/hosts", a.handleHosts)
	a.mux.HandleFunc("/api/hosts/import", a.handleHostsImport)
	a.mux.HandleFunc("/api/hosts/export", a.handleHostsExport)
	a.mux.HandleFunc("/api/cert", a.handleCert)
	a.mux.HandleFunc("/api/cert/install", a.handleCertInstall)
	a.mux.HandleFunc("/api/cert/cleanup", a.handleCertCleanup)
	a.mux.HandleFunc("/api/cert/regenerate", a.handleCertRegenerate)
	a.mux.HandleFunc("/api/cert/download", a.handleCertDownload) // 导出给 iOS/安卓
	a.mux.HandleFunc("/api/cert/system", a.handleCertSystem)     // 安卓系统证书（<hash>.0，需 Root）
	a.mux.HandleFunc("/cert", a.handleMobileCert)                // 手机扫码后的证书安装引导页
	a.registerCollabRoutes()                                     // 常驻 9001 协同配对/子 CA/规则同步端点
	a.mux.HandleFunc("/api/network", a.handleNetwork)            // 网卡 IP 列表
	a.mux.HandleFunc("/api/proxy/config", a.handleProxyConfig)
	// Phase 3 A4/A5：.proto Schema 管理与 gRPC / Protobuf 结构化解码
	a.mux.HandleFunc("/api/proto/config", a.handleProtoConfig)
	a.mux.HandleFunc("/api/proto/decode", a.handleProtoDecode)
	// Phase 5 E1/E2：Windows Wintun TUN 透明抓包控制
	a.mux.HandleFunc("/api/tun/status", a.handleTUNStatus)
	a.mux.HandleFunc("/api/tun/config", a.handleTUNConfig)
	a.mux.HandleFunc("/api/tun/start", a.handleTUNStart)
	a.mux.HandleFunc("/api/tun/stop", a.handleTUNStop)
	a.mux.HandleFunc("/api/tun/recover", a.handleTUNRecover)
	a.mux.HandleFunc("/api/systemproxy", a.handleSystemProxy)
	a.mux.HandleFunc("/api/autodecrypt", a.handleAutoDecrypt)        // 自动解密开关
	a.mux.HandleFunc("/api/capturing", a.handleCapturing)            // 抓包总开关
	a.mux.HandleFunc("/api/theme", a.handleTheme)                    // 主题（深色/浅色）
	a.mux.HandleFunc("/api/locale", a.handleLocale)                  // 界面语言（system / 5 语种）
	a.mux.HandleFunc("/api/clipboard/image", a.handleClipboardImage) // 图片写系统剪贴板（CF_DIB + CF_HDROP）
	a.mux.HandleFunc("/api/clipboard/text", a.handleClipboardText)   // 纯文本写系统剪贴板（兜底异步复制失焦/失手势）
	a.mux.HandleFunc("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		// uncaptured：「qing 看到了但没进抓包列表」的连接条数（顶栏徽标用）。
		// 放这里是因为前端 probeOnline 本来每 3 秒就在拉它 —— 徽标搭车即可，
		// 不必为此多起一个轮询。与「界面日志」开关无关：徽标要默认可见。
		// nativeDialogs：当前进程有没有原生对话框能力（桌面壳 = true，内核/浏览器 = false）。
		// 前端据此决定「选择…」「打开」按钮是否渲染 —— 能力缺失时不画死按钮。
		hostArch, translated := detectHostArchFunc()
		if strings.TrimSpace(hostArch) == "" {
			hostArch = runtime.GOARCH
		}
		writeJSON(w, 200, map[string]any{
			"status":        "ok",
			"instanceId":    a.serverInstanceID(),
			"os":            runtime.GOOS,
			"version":       appver.Current(),
			"repoUrl":       appver.RepoURL(),
			"releasesUrl":   appver.ReleasesURL(),
			"issuesUrl":     appver.IssuesNewURL(),
			"deviceLabel":   formatDeviceLabel(runtime.GOOS, runtime.GOARCH, hostArch, translated),
			"goVersion":     runtime.Version(),
			"license":       appver.License,
			"uncaptured":    proxy.UncapturedCount(),
			"nativeDialogs": NativeDialogsAvailable(),
		})
	})
	a.mux.HandleFunc("/api/update/check", a.handleUpdateCheck)
	a.mux.HandleFunc("/api/update/config", a.handleUpdateConfig)
	a.mux.HandleFunc("/api/update/download/start", a.handleUpdateDownloadStart)
	a.mux.HandleFunc("/api/update/download/status", a.handleUpdateDownloadStatus)
	a.mux.HandleFunc("/api/update/download/cancel", a.handleUpdateDownloadCancel)
	// 启动分段计时：前端首屏打点上报（写入 startup.log，见 startup_log.go）。
	a.mux.HandleFunc("/api/boot-mark", a.handleBootMark)
	a.mux.HandleFunc("/api/perf-log", a.handlePerfLog)             // 抓包性能安全阀日志（降级/恢复，静默落 startup.log）
	a.mux.HandleFunc("/api/jank", a.handleJank)                    // 卡顿诊断日志：前端事件上报（JSONL，见 janklog.go）
	a.mux.HandleFunc("/api/jank/status", a.handleJankStatus)       // 路径 / 占用 / 档位 / 探针开关
	a.mux.HandleFunc("/api/jank/clear", a.handleJankClear)         // 清空（留一行 cleared，记录清除前总量）
	a.mux.HandleFunc("/api/jank/tail", a.handleJankTail)           // 只读尾部（UI 回归断言用）
	JankStart()                                                    // 后台采样：GC 停顿 / goroutine 数（5s 一次）
	a.mux.HandleFunc("/api/perf-stats", a.handlePerfStats)         // SSE 推送健康度（订阅通道缓冲 / 累计丢弃条数）
	a.mux.HandleFunc("/api/debug/memstats", a.handleDebugMemStats) // 只读内存诊断（runtime + proxy + 桌面壳计数）
	a.mux.HandleFunc("/debug/pprof/", loopbackOnly(pprof.Index))
	a.mux.HandleFunc("/debug/pprof/cmdline", loopbackOnly(pprof.Cmdline))
	a.mux.HandleFunc("/debug/pprof/profile", loopbackOnly(pprof.Profile))
	a.mux.HandleFunc("/debug/pprof/symbol", loopbackOnly(pprof.Symbol))
	a.mux.HandleFunc("/debug/pprof/trace", loopbackOnly(pprof.Trace))
	a.mux.HandleFunc("/api/appicon", a.handleAppIcon) // 工作台「应用程序」条目左侧的原始进程图标
	a.mux.HandleFunc("/api/apppath", a.handleAppPath) // 工作台「复制目录」：已登记进程的 exe 绝对路径
	// 「另存为」桥：桌面壳注册系统对话框；内核模式不注册 ⇒ 501。
	// 起前端不再回退浏览器下载，只提示「仅桌面版支持导出」。
	a.mux.HandleFunc("/api/savefile", a.handleSaveFile)
	// 「在资源管理器中定位」桥：导出成功后 toast 里的「打开文件夹」。
	a.mux.HandleFunc("/api/reveal", a.handleReveal)
	// 「选择文件夹 / 文件」桥：设置里的路径输入点一下就选。
	// 桌面壳注册实现；内核/浏览器模式不注册 ⇒ 501 ⇒ 前端不渲染按钮。
	a.mux.HandleFunc("/api/pickdir", a.handlePickDir)
	a.mux.HandleFunc("/api/pickfile", a.handlePickFile)
	// 「界面字体」桥：设置里可选本机系统字体。桌面壳注册枚举实现
	// （mac: CoreText / Windows: GDI）；内核/浏览器模式不注册 ⇒ 501 ⇒ 前端回退
	// 内置精选字体列表。见 fonts.go 文件头契约。
	a.mux.HandleFunc("/api/fonts", a.handleFonts)
	// 「壳能力」桥（mac-parity 工单 #6）：caps 能力表 + JS 桥的窗口操作端点。
	// 路径以 shellapi 包常量为准（与桥模板同一定义源）；Windows 壳与 cmd/core
	// 不注册 hook ⇒ 恒 501，见 shellapi.go 文件头契约。
	a.mux.HandleFunc("/api/shell/caps", a.handleShellCaps)
	a.mux.HandleFunc(shellapi.WindowOpenURL, a.handleShellWindowOpen)
	a.mux.HandleFunc(shellapi.WindowCloseURL, a.handleShellWindowClose)
	a.mux.HandleFunc(shellapi.WindowActivateURL, a.handleShellWindowActivate)
	a.mux.HandleFunc(shellapi.WindowDragURL, a.handleShellWindowDrag)
	a.mux.HandleFunc(shellapi.WindowZoomURL, a.handleShellWindowZoom)
	a.mux.HandleFunc(shellapi.MenuStateURL, a.handleShellMenuState)
	// 「保存路径」占用统计：改路径前弹确认框时告诉用户要搬多少数据。
	a.mux.HandleFunc("/api/storage/stats", a.handleStorageStats)
	// 工具类端点：编解码 / 代理终端 / 反向代理 / Java 证书 / IP 查询。
	// 集中在一处注册，见 tools_api.go 的文件头。
	a.registerToolRoutes()
	a.registerRESTRoutes()
	a.registerGRPCRoutes()
	a.mux.HandleFunc("/api/appmeta", a.handleAppMeta) // 手机应用的「包名 → 应用名」表（CMFA 推送后缓存在内存）
	a.mux.HandleFunc("/api/apps", a.handleApps)       // 已知应用聚合列表（本机进程 + 手机包名，供网关应用规则速选）
	// ---- MCP server（供外部 AI 调用）----
	// 端点默认关闭；开启与 token 管理走 /api/mcp（见 mcp_bridge.go）。
	a.mux.HandleFunc("/mcp", a.handleMCP)
	a.mux.HandleFunc("/api/mcp", a.handleMCPConfig)
	a.mux.HandleFunc("/api/mcp/approval", a.handleMCPApproval)
	a.mux.HandleFunc("/api/mcp/approval/stream", a.handleMCPApprovalStream)
	a.mux.HandleFunc("/api/mcp/audit", a.handleMCPAudit)
	a.mux.HandleFunc("/api/mcp/tokens", a.handleMCPTokens)
	a.mux.HandleFunc("/api/mcp/tokens/reveal", a.handleMCPTokenReveal)
	a.mux.HandleFunc("/api/mcp/lan", a.handleMCPLan)
	// AI 独立功能：功能勾选 / 独立规则 / 还原 / 设备 / AI 调试端口 / 调试会话。
	a.mux.HandleFunc("/api/mcp/ai-independent", a.handleAIIndependent)
	a.mux.HandleFunc("/api/mcp/ai-independent/rules", a.handleAIRules)
	a.mux.HandleFunc("/api/mcp/ai-independent/revert", a.handleAIRevert)
	a.mux.HandleFunc("/api/mcp/ai-touched", a.handleAITouched)
	a.mux.HandleFunc("/api/mcp/ai-proxy", a.handleAIProxy)
	a.mux.HandleFunc("/api/mcp/ai-sessions", a.handleAISessions)
	a.mux.HandleFunc("/api/devices", a.handleDevices)
	a.mux.HandleFunc("/api/devices/sync", a.handleDevicesSync)
	a.mux.HandleFunc("/favicon.ico", a.handleFavicon) // 需求②：窗口/标签页图标 = 应用图标
	a.mux.HandleFunc("/__bundle/", a.handleUIBundle)
	// 新前端静态分片（ui-migration #21，见 ui_newui.go）：必须注册在兜底 "/" 之前。
	a.mux.HandleFunc(newUIAssetsPrefix, a.handleNewUIAssets)
	a.mux.HandleFunc("/", a.handleUI)
}

// configChangeEvent 是 /api/config/stream 推送的轻量变更通知。
type configChangeEvent struct {
	Type   string `json:"type"`
	Domain string `json:"domain"`
	Rev    int64  `json:"rev"`
}

// broadcastConfigChanged 向所有订阅 /api/config/stream 的客户端非阻塞推送配置变更事件。
func (a *Server) broadcastConfigChanged(domain string) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return
	}
	ev := configChangeEvent{
		Type:   "config_changed",
		Domain: domain,
		Rev:    a.cfgRev.Add(1),
	}
	// 必须在同一把锁内非阻塞发送：与 unsubscribeConfigChanged 的 close(ch) 串行化，
	// 避免并发退订触发 send on closed channel panic。
	a.cfgSubsMu.Lock()
	for ch := range a.cfgSubs {
		select {
		case ch <- ev:
		default:
			// 慢消费者丢弃本条，避免阻塞写入口。
		}
	}
	a.cfgSubsMu.Unlock()
	if domain == "breakpoint" {
		a.notifyBreakpointPrewarmHook()
	}
}

func (a *Server) subscribeConfigChanged() chan configChangeEvent {
	ch := make(chan configChangeEvent, 16)
	a.cfgSubsMu.Lock()
	if a.cfgSubs == nil {
		a.cfgSubs = make(map[chan configChangeEvent]struct{})
	}
	a.cfgSubs[ch] = struct{}{}
	a.cfgSubsMu.Unlock()
	return ch
}

func (a *Server) unsubscribeConfigChanged(ch chan configChangeEvent) {
	a.cfgSubsMu.Lock()
	if _, ok := a.cfgSubs[ch]; ok {
		delete(a.cfgSubs, ch)
		close(ch)
	}
	a.cfgSubsMu.Unlock()
}

// handleConfigStream 提供 GET /api/config/stream（SSE），供规则窗口订阅变更热刷新。
func (a *Server) handleConfigStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := a.subscribeConfigChanged()
	defer a.unsubscribeConfigChanged(ch)

	// 立即刷出初始注释帧，确保前端 EventSource 立刻就绪。
	_, _ = w.Write([]byte(": connected\n\n"))
	fl.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-heartbeat.C:
			_, _ = w.Write([]byte(": ping\n\n"))
			fl.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			writeSSE(fl, w, ev)
		}
	}
}

func loopbackOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		ip := net.ParseIP(strings.Trim(host, "[]"))
		if ip == nil || !ip.IsLoopback() {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}
