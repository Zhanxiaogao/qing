// Package proxy 实现 HTTP/HTTPS MITM 与透明隧道抓包内核。
package proxy

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log"
	"net"
	"net/http"
	"qing/core/internal/certmgr"
	"qing/core/internal/sysnet"
	"sync"
	"sync/atomic"
	"time"

	"github.com/quic-go/quic-go/http3"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
)

// Server 是代理服务器。
type Server struct {
	Addr    string
	certMgr *certmgr.Manager
	srv     *http.Server

	// 方案 C：先连上游拿真实证书，复制其 Subject/SAN 再签叶子证书。
	// 目的：兼容「SDK 校验 endpoint 父域而不是请求 Host」的场景
	// （aliyun-oss-android 就是如此）。失败时退回合成证书 + 父域兜底。
	upCertMu       sync.Mutex
	upCertCache    map[string]upCertEntry
	upCertInflight map[string]chan struct{}
	// upCertFetch 仅测试用：非 nil 时替代真实上游 TLS 握手。
	upCertFetch func(host, sni string) (*x509.Certificate, error)

	mu      sync.RWMutex
	flows   []*Flow
	flowIdx map[string]*Flow // id -> Flow，用于按需取详情
	subs    map[chan *Flow]struct{}
	// subDrop：订阅通道「满则静默丢弃」的累计条数。
	// 只做观测 —— 有了它，「列表缺行 / 行停在进行中」才分得清是内核推得比界面快（丢弃>0）
	// 还是界面渲染侧的问题；在此之前丢弃是**静默**的，只能靠猜。
	// 不改丢弃语义（改成阻塞会把内核拖慢，见 publish 内注释）。
	subDrop         atomic.Int64
	rules           []*Rule
	rulesCache      atomic.Value // []*Rule 的只读快照，避免每次请求都加锁复制
	seq             uint64
	clearedSeq      uint64              // 最近一次 Clear() 时的 seq 水位；受 s.mu 保护，防清空前在途会话复活
	deletedInFlight map[string]struct{} // 被 DeleteByIDs 删掉的在途会话墓碑；受 s.mu 保护，防完成帧复活
	maxFlows        int                 // 会话保留上限（>0 上限 / 0 不限）；受 s.mu 保护，见 SetMaxFlows
	// flowBytesBudget：会话**长期驻留字节**的预算上限（>0 启用 / 0 = 关闭，默认 0）。
	// 与 maxFlows 是**两道并行护栏**（条数 + 字节）；**只在 budget>0 时才维护/淘汰** ⇒ 关闭时零开销、行为与历史完全一致。
	flowBytesBudget int64
	flowBytes       int64 // 当前 s.flows 的「估算驻留字节」总量（仅 budget>0 时维护，见 flowMemBytes）
	// incognito 镜像界面无痕开关：在抓包发布瞬间给 Flow 打标，确保无痕时段流量
	// 即使在后续关闭无痕后再触发自动保存/退出保存也不会被写入历史库。
	incognito atomic.Bool

	// ---- 全量搜索缓存----
	//
	// 为什么需要：全量搜索要**新→旧**扫 s.flows，而列表接口只下发 Summary（头/体被清空）
	// ⇒ 只有回到内部数据才搜得到 headers/body。逐条 ToLower 512KB 正文代价太大，
	// 故把「头 + 前 64KB 正文 + 短字段」的小写结果缓存复用。两字段都由 s.mu 保护；
	// searchCacheBytes 是缓存近似占用，超过 searchCacheBudget（64MB）时整体清空重建。
	searchCache      map[string]*searchCacheEntry
	searchCacheBytes int64

	// ---- 断点----
	//
	// 断点必须「挂起」请求等用户操作，所以除了配置本身，还要一份内存态的运行时状态：
	// 谁正被挂着（pendings）、它们的结局（resolutions）。
	bpStore     atomic.Value // *breakpointStore：断点配置只读快照，避免每次请求都加锁
	pendMu      sync.Mutex
	pendings    map[string]*PendingBreakpoint
	pendBodies  map[string]*pendingBodies // 挂起项的原始字节（不进 JSON，见 breakpoint_body.go）
	pendSeq     uint64
	resolutions []*BreakpointResolution // 最近若干条处置记录（供前端提示「已超时放行」）
	// bpTimeoutMs 是断点挂起的最长等待时间（毫秒）；0 = 用包级默认值 breakpointTimeout。
	// 做成 atomic（而不是普通字段）：用户可在设置里随时改，而读取发生在每条命中断点的请求上。
	// A24， —— 与 scriptLimit 同一思路，区别是它需要运行期可改。
	bpTimeoutMs atomic.Int64

	// ---- 重写总开关与文件夹----
	//
	// rwStore 只存「总开关 + 文件夹列表」；规则本身仍在 rules / rulesCache 里。
	// 总开关的生效方式是重建 rulesCache（关闭时置空），见 rebuildRulesCache。
	rwStore atomic.Value // *RewriteConfig

	// ---- 反向代理----
	//
	// rpStore 存 *ReverseProxyConfig（总开关 + 规则）；rp.listeners 是运行时监听表。
	// 重建监听要「配置与监听表一起换」，所以两者共用 rpMu 保护。
	rpStore        atomic.Value // *ReverseProxyConfig
	rpPathOverride atomic.Value // string（仅测试用）
	rpMu           sync.Mutex
	rp             reverseProxyState

	// ---- AI 独立配置 / 设备注册表 / AI 调试端口----
	//
	// aiStore 存 *AIConfig 的只读快照；写路径一律「整份替换」，用 aiMu 串行化
	// 多个 MCP 客户端并发改同一份配置。
	aiMu           sync.Mutex
	aiStore        atomic.Value // *AIConfig
	aiPathOverride atomic.Value // string（单测钉路径）
	// aiChanges 是「AI 改过用户规则」的还原台账（见 ai_changes.go）。
	aiChangeMu sync.Mutex
	aiChanges  atomic.Value // []*AIChange
	// devMu / devs / devIP 是设备注册表（见 devices.go）。DeviceIDOfIP 在每条请求上读，
	// 所以用 RWMutex + map，读路径不加写锁。
	devMu           sync.RWMutex
	devs            map[string]*Device
	devIP           map[string]string
	devPathOverride atomic.Value // string
	devSaveMu       sync.Mutex   // 保护设备防抖定时器与落盘串行化
	devTimer        *time.Timer
	devClosed       bool
	// AI 调试端口（见 ai_port.go）：独立监听器 + 该监听器上活跃的连接地址集合。
	aiPortMu sync.Mutex
	aiLn     net.Listener
	aiAddr   string
	aiConns  sync.Map // RemoteAddr -> struct{}
	// aiConnN / aiSessN 是「当前是否有 AI 来源」的快速判据：
	// 两个都是 0、且主开关没开时，ensureOrigin 直接返回 —— 默认配置下不登记设备、
	// 不读 ARP、不写 devices.json，保证「AI 关闭 = 历史行为」在副作用上也成立。
	aiConnN    atomic.Int32
	aiSessN    atomic.Int32
	aiSessMu   sync.RWMutex
	aiSessions map[string]*AISession

	// ---- 网关：流量控制----
	//
	// 只存**配置**：网关的判定在每条流量上现场算（gatewayActive 会先短路掉
	// 「总开关关 / 无启用条目」的绝大多数情况），所以不需要像重写那样的规则快照。
	gwStore atomic.Value // *GatewayConfig
	// gwPathOverride 只在单测里非空：把 gateway.json 的落盘路径钉到临时目录，
	// 免得跑测试时去动用户真实的 certs 目录。
	gwPathOverride atomic.Value // string

	// ---- 网速限制：网络环境模拟----
	//
	// 与网关同构：只存**配置**，匹配发生在建连的那一刻（dialWithMap），
	// 不需要像重写那样的规则快照。
	thStore        atomic.Value // *ThrottleConfig
	thPathOverride atomic.Value // string
	// thGen / thCancelCh：每次 SetThrottleConfig 递增世代并广播关闭旧通道，
	// 让已建连的活跃 throttleConn（如 HTTP/2 长连接）即时解除限速并打断等待。
	thGen      atomic.Uint64
	thCancelMu sync.Mutex
	thCancelCh chan struct{}
	// 「指定设备」限速命中时改走这两份不带连接池的专用 transport（见 throttle.go
	// deviceIsolatedTransport），避免跨设备复用被限速 / 未限速的连接。
	thrIsoMu sync.Mutex
	thrIsoH1 *http.Transport
	thrIsoH2 *http.Transport

	// ---- 设备 Hosts（黑白名单模式）----
	hostsStore        atomic.Value // *hostsSnapshot
	hostsPathOverride atomic.Value // string（仅测试用）

	// ---- 扩展拦截器：镜像 / 脚本----
	//
	// 两类规则的**形状相同**（匹配表达式 + 一个「做什么」），所以共用一套存储：
	// extRules ：全部规则（含未启用），受 s.mu 保护
	// extRulesCache ：「总开关打开 + 自身启用」的只读快照，所有匹配路径只读它
	// extStore ：两个总开关 + 各自文件夹列表
	// ：mirrorClient 已移除 —— 镜像语义改成「改向」后，转发走 s.transport，
	// 不再需要那个「独立于系统代理」的客户端（见 internal/proxy/mirror.go 文件头）。
	extRules      []*ExtRule
	extRulesCache atomic.Value // []*ExtRule
	extStore      atomic.Value // *ExtConfig
	// 镜像失败日志的节流表（见 ext.go 的 mirrorLog）：
	// 镜像 goroutine 绝不能写 *Flow，所以失败只能进进程日志，而日志必须节流。
	mirrorLogMu sync.Mutex
	mirrorLogAt map[string]time.Time
	// scriptLimit 是单次脚本执行的超时；0 = 用包级默认值 scriptTimeout。
	// 做成字段而不是直接用常量：测试需要把它压到几十毫秒来验「超时」这条路径，
	// 否则一个超时用例要真等 8 秒。
	scriptLimit time.Duration
	// autoHLCache 是自动高亮配置的快照（atomic.Value，存 *AutoHLConfig）。
	// 用原子快照而不是加锁读：publish 是每条流量都要走的路径，匹配规则不能去抢 s.mu。
	autoHLCache atomic.Value

	// 性能配置
	maxBodyCapture int64 // 单个 Body 最大捕获字节数；超过则截断
	// spool 把「内存里装不下」的响应正文流式写到磁盘。
	// 默认关闭，由 uisrv 按配置注入目录后开启；关闭时行为与历史**逐字节一致**。
	spool *bodySpool
	// 「长度未知（分块传输）」响应体做「先缓冲后决定」的两个保护阈值
	// （首字节等待 / 缓冲总时长），默认取 respbuf.go 里的常量；单测可调小。
	respBufFirstByte time.Duration
	respBufTotal     time.Duration
	transport        *http.Transport
	upstreamStr      string       // 上游代理地址（FUNC-7），空=直连
	upstreamRaw      atomic.Value // string：供无锁读取
	// H12：二级代理的「允许/绕行」模式与域名规则。
	// 规则为空时 upstreamWanted 恒为 true ⇒ 与「一切走上游」的既有行为完全一致（零行为变化）。
	upstreamMode  atomic.Value // string："allow" | "bypass"
	upstreamRules atomic.Value // []string：域名模式（支持 *.example.com / *api.* / 10.0.0.0/8）
	// 二级代理增强：独立总开关 / 不可达自动回退直连 / 本地回环绕行 / 熔断健康状态机。
	upstreamEnabled     atomic.Bool
	upstreamFallback    atomic.Bool
	upstreamBypassLocal atomic.Bool
	upHealth            *upstreamHealth

	// 自动解密：开启时对所有 HTTPS 做 MITM；关闭时全部走盲转发（仅记录 CONNECT 元信息）
	autoDecrypt atomic.Bool

	// 见 SPEC/ref §7
	// 关闭时 MITM 的 tls.Config **不声明 ALPN**，行为与补齐前逐字节一致。
	http2Enabled atomic.Bool
	// transportH2 是「允许上游协商 h2」的那份 transport，仅在客户端腿也是 h2 时使用
	// （见 transportFor：h1 客户端腿必须留 h1，否则 ws 升级这类请求会失败）。
	transportH2 *http.Transport
	// transportH2C 是明文 HTTP/2（h2c，AllowHTTP=true）上游 transport（Phase 2 B2）。
	transportH2C *http2.Transport
	// transportH3 是上游 HTTP/3 (QUIC) transport（Phase 5 D1）。
	transportH3 *http3.Transport
	h3PinMu     sync.Mutex
	h3PinUntil  map[string]time.Time
	// outboundCtl 可选的出站 socket 控制钩子（Windows Wintun TUN 绑物理出口防环）。
	outboundCtl atomic.Value // func(network, address string, c syscall.RawConn) error
	// outboundRes 可选的纯 Go DNS 解析器（Windows TUN 激活时强制经物理出口解析，防止系统 GetAddrInfoW 回流 TUN）。
	outboundRes atomic.Value // *net.Resolver

	// clientTLS 缓存「客户端腿（浏览器 ⇄ qing）的 TLS 细节」，按连接地址索引。
	//
	// 为什么按连接地址：MITM 握手发生在 handleConnect 里，而 Flow 是在 handleMITMRequest
	// 里创建的；两者之间只传了 net.Conn，没有传 ConnectionState 的通道。
	// 加连接缓存可以**不改 handleMITMRequest 的签名**（它有 10 处测试调用），
	// 由 handleMITMRequest 按 conn.RemoteAddr 取一次。
	// 见 tlsinfo.go / client_tls.go。
	clientTLS *clientTLSCache

	// ---- 抓包策略----
	// ignoreHosts ：「跳过解密」的域名模式（空 = 全部解密）
	// upstreamTLS ：上游 TLS 校验开关 / 额外信任 CA / mTLS 客户端证书
	// antiCache / antiComp：抓包辅助开关（去缓存协商 / 去压缩协商）
	ignoreHosts atomic.Value // []string 只读快照
	upstreamTLS UpstreamTLSConfig
	antiCache   atomic.Bool
	antiComp    atomic.Bool
	// P1 协议与抓包增强开关：
	// - skipLocalhost：是否跳过全部本机回环目标（默认 false：仅豁免 qing 自身端口，其余本机服务允许抓包）
	// - stripAltSvc：是否在写回客户端前剥离 Alt-Svc 响应头，防浏览器升级逃逸至 QUIC
	// - allowLegacyTLS：MITM 与上游是否允许降级至 TLS 1.0/1.1（默认 false，按需兼容老旧客户端）
	// - quicMode：QUIC/HTTP3 处理策略（"block" | "mitm" | "passthrough"，默认 "block"）
	skipLocalhost   atomic.Bool
	stripAltSvc     atomic.Bool
	allowLegacyTLS  atomic.Bool
	quicMode        atomic.Value // string
	hostClientCerts atomic.Value // []compiledHostCert
	selfPortsMu     sync.RWMutex
	selfPorts       map[int]struct{}
	// sslCfg 是 SSL 代理（解密）配置快照，类型 *SSLProxyingConfig（可能为 nil）。
	//
	// ：替代旧 ignoreHosts 成为 MITM 判定的真源（见 sslproxying.go）。
	// 用 atomic.Value 存指针，读路径无锁；写入方是 uisrv 的 /api/sslproxying。
	sslCfg atomic.Value
	// autoBypass 维护内存态「TLS 握手失败自动临时绕行表」（重启自动清空）。
	autoBypass           *autoBypassStore
	onAutoBypassChangeMu sync.RWMutex
	onAutoBypassChange   func()

	// 见 SPEC/ref §7
	// hostGate ：拦截 / 放行名单的只读快照（*hostGate；nil = 闸门关闭）
	// mapLocal ：本地映射规则的只读快照（[]MapLocalRule；空 = 不映射）
	//
	// 判定点都在「转发之前」，且都只影响**要不要发 / 发去哪 / 记不记**，
	// 不改变任何一条已建立的连接语义（详见 gate.go 文件头）。
	hostGate atomic.Value
	mapLocal atomic.Value

	// 抓包总开关：关闭时上层会停止监听（彻底释放端口）
	capturing atomic.Bool

	// 见 SPEC/ref §7
	//
	// 背景（原报告 B3/A4）：手机抓包必须把代理绑到局域网 IP，此时若不限制来源，
	// 同网段任何设备都能把本机当开放代理借用；而此前连「代理认证」这个加固手段都没有。
	// authState 存 *proxyAuth；nil 或 user 为空 = 不认证（保持历史行为）
	// allowNets 存 []*net.IPNet 只读快照；空 = 不限制来源（保持历史行为）
	// 两者默认都是关闭的，避免打断既有的手机抓包流程。
	authState atomic.Value
	allowNets atomic.Value
	// H4：来源控制模式 "allow"（默认，命中才放行）| "deny"（命中则拒绝）。
	accessMode atomic.Value

	// 见 SPEC/ref §7
	//
	// 让 qing 临时充当「会话容器」，替那些不维护 Cookie / Authorization 的客户端
	// （脚本、curl、联调工具，以及本工具自己的「重发」）补上会话头。详见 sticky.go。
	//
	// 三个开关默认全关 —— 它会**改变发往服务端的请求**，必须用户显式开启。
	// 读路径（每次转发都要过）全是原子读，关闭时只有一次 atomic.Load 的开销。
	// stickyCookie / stickyAuth：两个功能开关
	// stickyHosts：生效域名范围（[]string 快照；空 = 全部域名）
	// stickyJar ：记忆体（内存态，不落盘；见 sticky.go 文件头对「为什么只存内存」的说明）
	stickyCookie atomic.Bool
	stickyAuth   atomic.Bool
	stickyHosts  atomic.Value // []string 只读快照
	stickyJar    stickyJar

	// 直连入口：手机浏览器直接访问代理端口（http://<抓包IP>:<抓包端口>/）
	// 时由此 Handler 回证书安装页，不记录、不转发。由装配层注入。
	directHandler atomic.Value // http.Handler

	// ReplaySpecResolver 允许 uisrv 在重放前改写 spec（展开环境变量占位符）。
	// 为 nil 时行为与历史完全一致。
	//
	// 放在 proxy 侧而不是 uisrv 侧：Replay / ReplayRepeated / ReplayIDs 与 AI/MCP
	// 工具都收敛到 Server.Replay 一个入口，只有注入点落在内核里才能一次覆盖全部路径。
	// 依赖方向是 rest → proxy，所以 proxy 不能直接 import rest，只能收一个函数。
	ReplaySpecResolver func(ReplaySpec) ReplaySpec

	// 动态启停相关
	ln          net.Listener
	running     bool
	runningAddr string
	// socksAcceptor：单端口协议复用时分给 SOCKS4/5 的处理器（见 protomux.go）。
	socksAcceptor atomic.Value // func(net.Conn)

	connSeq      uint64               // TCP 连接自增 ID
	connIDs      map[string]int       // clientAddr -> connID（同一连接复用同一 ID）
	connStream   map[string]int       // clientAddr -> 该连接上已处理的流数（流ID，从 1 开始）
	connLastSeen map[string]time.Time // clientAddr -> 最后访问时间（PERF-5：按 LRU 淘汰）

	// hosts 监视：hosts 文件 mtime 变化 ⇒ 清上游闲置连接。
	// 见 hostswatch.go；这两项只是运行时状态，不进配置、不落盘。
	hostsWatchMu sync.Mutex
	hostsWatch   *hostsWatch

	// Phase 3 A5：.proto Schema 注册表（纯 Go 编译 + 自动匹配 gRPC/Protobuf 解码）。
	protoReg *ProtoRegistry
}

// ProtoRegistry 返回内核持有的 .proto Schema 注册表（永不为 nil，并发安全）。
func (s *Server) ProtoRegistry() *ProtoRegistry {
	s.mu.RLock()
	reg := s.protoReg
	s.mu.RUnlock()
	if reg != nil {
		return reg
	}
	s.mu.Lock()
	if s.protoReg == nil {
		s.protoReg = NewProtoRegistry()
	}
	reg = s.protoReg
	s.mu.Unlock()
	return reg
}

// HTTP 代理监听器的超时策略。
//
// 三个监听入口（New / StartAt / StartBackground）共用 newProxyHTTPServer，
// 避免「某个入口漏设超时」这种最容易发生的漂移。
//
// - ReadHeaderTimeout：**只**限定「读完请求行 + 头」这一段，读完即把 deadline 清空
// （标准库 conn.readRequest 在 ReadTimeout 为 0 时会把 deadline 重置为零值），
// 所以对长连接 / 大文件 / SSE 一律无影响。它挡的是「连上却不发请求」的慢速资源
// 耗尽：此前 ReadTimeout=0 且无 header 超时，一个 TCP 连接就能永久占住一个
// goroutine 与一个 fd。
// - ReadTimeout / WriteTimeout 必须保持 0：本项目要转发 ws / SSE 等长连接，
// 任何非零值都会在半途把它们掐断。
// - TLSNextProto 置成空 map：CONNECT 必须按 h1 解析，不能让标准库接管 h2
// （真正的 h2 由 MITM 侧自行接管，见 h2.go）。
const proxyReadHeaderTimeout = 30 * time.Second

// newProxyHTTPServer 构造监听用的 http.Server（三处入口共用）。
// 用 h2c.NewHandler 包装以透明支持明文 HTTP/2（Prior Knowledge 与 Upgrade: h2c，Phase 2 B2），
// 普通 HTTP/1.1 请求（含 CONNECT 与 Upgrade: websocket）零开销直接透传内层 handler。
func newProxyHTTPServer(h http.Handler) *http.Server {
	h2cWrapped := h2c.NewHandler(h, &http2.Server{
		IdleTimeout:                  h2IdleTimeout,
		MaxReadFrameSize:             h2MaxReadFrameSize,
		MaxUploadBufferPerConnection: h2MaxUploadBufferPerConn,
		MaxUploadBufferPerStream:     h2MaxUploadBufferPerStream,
	})
	return &http.Server{
		Handler:           h2cWrapped,
		TLSNextProto:      make(map[string]func(*http.Server, *tls.Conn, http.Handler)),
		ReadHeaderTimeout: proxyReadHeaderTimeout,
		ReadTimeout:       0,
		WriteTimeout:      0,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			if oc, ok := c.(*http1ReqOrderConn); ok {
				return context.WithValue(ctx, http1ReqConnCtxKey{}, oc)
			}
			return ctx
		},
	}
}

// upCertEntry 是上游证书缓存项。cert 非 nil 表示成功；err 非 nil 表示失败，
// 失败只缓存 upCertErrTTL，避免每次连接都等一次超时。
type upCertEntry struct {
	cert *x509.Certificate
	err  error
	at   time.Time
}

// defaultMaxFlows 是会话列表默认保留条数（= uisrv.defaultMaxFlows，两处必须一致）。
// 语义：>0 为上限；0 = 不限制（负数由 SetMaxFlows 归一为 0）。
// 与 uisrv 包常量同源但分处两个包：uisrv 负责「配置默认值」，proxy 负责「构造默认值」。
const defaultMaxFlows = 50000

// New 创建代理服务器。
func New(addr string, cm *certmgr.Manager) *Server {
	s := &Server{
		Addr:           addr,
		certMgr:        cm,
		upCertCache:    make(map[string]upCertEntry),
		upCertInflight: make(map[string]chan struct{}),
		subs:           make(map[chan *Flow]struct{}),
		flowIdx:        make(map[string]*Flow, 4096),
		searchCache:    make(map[string]*searchCacheEntry, 256),
		connIDs:        make(map[string]int, 256),
		connStream:     make(map[string]int, 256),
		connLastSeen:   make(map[string]time.Time, 256),
		maxFlows:       defaultMaxFlows, // 会话上限（存的是摘要+截断body，单条体积小）
		maxBodyCapture: 512 * 1024,      // 单 Body 最多捕获 512KB
		spool:          newBodySpool(),  // 大正文落盘（默认未配置目录 ⇒ 关闭）
		// 分块响应「先缓冲后决定」的两个保护阈值（见 respbuf.go）
		respBufFirstByte: defaultRespBufFirstByte,
		respBufTotal:     defaultRespBufTotal,
		// AI 独立配置 / 设备注册表 / 调试会话
		devs:       map[string]*Device{},
		devIP:      map[string]string{},
		aiSessions: map[string]*AISession{},
	}
	// 复用连接池，避免每个请求都新建 TCP/TLS 连接（性能关键）。
	//
	// 这里建**两份** transport：上游走不走 h2 跟随「客户端腿」（见 transportFor）。
	// - 客户端腿是 HTTP/1.1 → 上游必须也留 h1：`Upgrade: websocket` 这类 h1 语义的
	// 请求塞进 h2 会直接失败（h2 没有 101 / Upgrade）；
	// - 客户端腿是 h2 → 允许上游协商 h2，抓包现场才与真实客户端一致。
	s.transport = s.newUpstreamTransport(false)
	s.transportH2 = s.newUpstreamTransport(true)
	s.transportH2C = s.newH2CUpstreamTransport()
	s.transportH3 = s.newH3UpstreamTransport()
	// 客户端腿 TLS 细节缓存（见 client_tls.go）。必须在这里初始化，
	// 否则 handleConnect 里的 store 是 nil receiver 调用（虽然 nil-safe，但取不到值）。
	s.clientTLS = newClientTLSCache()
	s.autoBypass = newAutoBypassStore()
	s.rulesCache.Store([]*Rule(nil))
	s.autoDecrypt.Store(true) // 默认开启自动解密
	s.capturing.Store(true)   // 默认处于抓包中
	s.http2Enabled.Store(true)
	s.upstreamEnabled.Store(true) // 底层默认开启（与历史 SetUpstreamProxy 行为一致）
	s.upHealth = newUpstreamHealth()
	s.ignoreHosts.Store([]string(nil))   // 默认全部解密（不做域名跳过）
	s.antiCache.Store(false)             // anticache 默认关（会改变服务端行为，需显式开启）
	s.antiComp.Store(false)              // anticomp 默认关
	s.authState.Store((*proxyAuth)(nil)) // 默认不认证
	// 转发策略（A13/A10）：默认全关 —— 保持与补齐前完全一致的行为。
	s.hostGate.Store((*hostGate)(nil))    // 不拦截任何域名
	s.mapLocal.Store([]MapLocalRule(nil)) // 不做本地映射
	s.allowNets.Store([]allowRule(nil))   // 默认不限制来源
	// A12 会话粘性：三个开关默认全关（会改变发往服务端的请求，需显式开启）。
	s.stickyCookie.Store(false)
	s.stickyAuth.Store(false)
	s.stickyHosts.Store([]string(nil)) // 空 = 对所有域名生效
	s.stickyJar.auth = make(map[string]string, 8)
	// 扩展拦截器（镜像 / 脚本）：默认两个总开关都关（见 ext.go 文件头）。
	s.extRulesCache.Store([]*ExtRule(nil))
	s.extStore.Store(&ExtConfig{MirrorFolders: []string{}, ScriptFolders: []string{}})
	// ：镜像专用客户端已移除。镜像语义是「改向」——命中规则时改写本次转发的
	// 目标地址，仍走 s.transport 正常转发，因此不存在「副本被再次送进本机代理」的问题。
	s.srv = newProxyHTTPServer(http.HandlerFunc(s.handle))
	// 反向代理：默认关，配置在 LoadReverseProxyConfig 里载入。
	s.rpStore.Store(&ReverseProxyConfig{Enabled: false, Rules: []ReverseProxyRule{}})
	s.rp.listeners = map[string]*rpListener{}
	// 设备 Hosts：绑定证书目录时自动从 certs/hosts.json 恢复配置。
	if cm != nil {
		s.LoadHostsConfig()
	} else {
		s.hostsStore.Store(compileHostsSnapshot(defaultHostsConfig(), true))
	}
	s.protoReg = NewProtoRegistry()
	return s
}

// Start 启动代理监听（阻塞，使用构造时的 Addr）。
func (s *Server) Start() error { return s.StartAt(s.Addr) }

// StartAt 在指定地址启动监听（阻塞）。用于运行时切换端口/网卡。
//
// 每次调用都会创建独立的 listener 与 http.Server 实例，互不干扰。
func (s *Server) StartAt(addr string) error {
	ln, err := sysnet.ListenTCP(addr)
	if err != nil {
		return fmt.Errorf("监听 %s 失败: %w", addr, err)
	}
	// 单端口协议复用：同一个端口同时接受 HTTP/h2c、HTTPS/H2 代理与 SOCKS4/5（见 protomux.go）。
	mux := newProtoMuxListener(ln, s.socksAcceptorFn(), s.handleHTTPSProxyConn)
	srv := newProxyHTTPServer(http.HandlerFunc(s.handle))
	s.mu.Lock()
	s.ln = mux
	s.srv = srv
	s.running = true
	s.runningAddr = addr
	s.Addr = addr
	s.mu.Unlock()

	err = srv.Serve(mux)
	s.mu.Lock()
	if s.ln == mux {
		s.running = false
	}
	s.mu.Unlock()
	return err
}

// Stop 停止当前监听并释放端口。同步返回，确保端口已释放。
func (s *Server) Stop() {
	s.mu.Lock()
	ln := s.ln
	s.running = false
	s.ln = nil
	s.mu.Unlock()
	if ln != nil {
		ln.Close()
	}
	// （复核 P1#2 回归）：这里**不能**调 StopReverseProxy。
	// Stop 同时被「暂停抓包」复用，而继续抓包走 StartBackground —— 它不重建反代，
	// 于是「暂停一次 → 反代端口永久消失」。反向代理只在 Shutdown（退出）时关。
}

// Restart 在运行时切换到新的监听地址：同步停止旧的，再异步启动新的。
func (s *Server) Restart(newAddr string) error {
	// 幂等：目标地址与当前一致且正在运行则无需重启
	if running, cur := s.Status(); running && cur == newAddr {
		return nil
	}
	// 先同步关闭旧监听，确保端口立即释放
	s.Stop()
	// 异步启动新监听（StartAt 会阻塞）
	go func() {
		if err := s.StartAt(newAddr); err != nil {
			log.Printf("代理重启失败: %v", err)
		}
	}()
	return nil
}

// StartBackground 同步绑定监听地址后在后台运行服务。
//
// 与异步 Restart 的区别同 socks5.Server.StartBackground：调用方返回 nil 即代表
// 端口已在监听，可以安全把系统代理指向它；绑定失败在 3s 重试后上抛真实错误，
// 不再出现「系统代理指向一个从未成功启动的死端口」导致的整机断网。
func (s *Server) StartBackground(addr string) error {
	var ln net.Listener
	var err error
	deadline := time.Now().Add(3 * time.Second)
	for {
		ln, err = sysnet.ListenTCP(addr)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("代理监听 %s 失败: %w", addr, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	srv := newProxyHTTPServer(http.HandlerFunc(s.handle))
	// 单端口协议复用：同一个端口同时接受 HTTP/h2c、HTTPS/H2 代理与 SOCKS4/5（见 protomux.go）。
	mux := newProtoMuxListener(ln, s.socksAcceptorFn(), s.handleHTTPSProxyConn)
	s.mu.Lock()
	s.ln = mux
	s.srv = srv
	s.running = true
	s.runningAddr = addr
	s.Addr = addr
	s.mu.Unlock()
	go func() {
		if serr := srv.Serve(mux); serr != nil {
			s.mu.Lock()
			// 仅当当前仍持有本监听实例时才置 false，防止 Stop→StartBackground 切换期旧 Serve 晚退出把新监听误标为未运行。
			if s.ln == mux {
				s.running = false
			}
			s.mu.Unlock()
		}
	}()
	return nil
}

// Status 返回当前代理运行状态与监听地址。
func (s *Server) Status() (running bool, addr string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running, s.runningAddr
}

// Shutdown 优雅关闭。
func (s *Server) Shutdown() error {
	s.stopDevicesPersist()
	s.StopHostsWatch() // 停掉 hosts 监视的 goroutine（见 hostswatch.go）
	s.mu.RLock()
	srv := s.srv
	s.mu.RUnlock()
	s.Stop()
	// ：反向代理的独立监听在这里关（退出才关；暂停抓包不关，见 Stop 的注释）。
	// 放在 s.Stop 之后：先停主监听、再停辅助监听，语义与执行顺序一致。
	s.StopReverseProxy()
	var err error
	if srv != nil {
		err = srv.Close()
	}
	// A+C：进程退出时把落盘正文全部删掉 —— 这些文件只服务于内存里的
	// 会话列表，退出后没有任何引用，留着只会白占磁盘（崩溃/强杀的场景由启动时
	// 「只清一天以前」的清扫兜底，见 bodyspool.sweep）。
	if s.spool != nil {
		s.spool.Clear()
	}
	if s.transportH3 != nil {
		_ = s.transportH3.Close()
	}
	return err
}

// ProxyMemStats 汇总抓包内核当前驻留内存的关键计数（只读诊断用）。
type ProxyMemStats struct {
	Flows              int   `json:"flows"`
	FlowCap            int   `json:"flowCap"`
	FlowIdx            int   `json:"flowIdx"`
	MaxFlows           int   `json:"maxFlows"`
	FlowBytes          int64 `json:"flowBytes"`
	FlowBytesBudget    int64 `json:"flowBytesBudget"`
	SearchCacheEntries int   `json:"searchCacheEntries"`
	SearchCacheBytes   int64 `json:"searchCacheBytes"`
	Subscribers        int   `json:"subscribers"`
	UpCertCache        int   `json:"upCertCache"`
	ConnTrackers       int   `json:"connTrackers"`
	Pendings           int   `json:"pendings"`
	Resolutions        int   `json:"resolutions"`
	SpoolEntries       int   `json:"spoolEntries"`
	SpoolBytes         int64 `json:"spoolBytes"`
	SpoolLiveFiles     int   `json:"spoolLiveFiles"`
}

// MemStats 返回抓包内核的只读内存诊断快照（各锁独立获取，不嵌套加锁）。
func (s *Server) MemStats() ProxyMemStats {
	s.mu.RLock()
	st := ProxyMemStats{
		Flows:              len(s.flows),
		FlowCap:            cap(s.flows),
		FlowIdx:            len(s.flowIdx),
		MaxFlows:           s.maxFlows,
		FlowBytes:          s.flowBytes,
		FlowBytesBudget:    s.flowBytesBudget,
		SearchCacheEntries: len(s.searchCache),
		SearchCacheBytes:   s.searchCacheBytes,
		Subscribers:        len(s.subs),
		ConnTrackers:       len(s.connIDs),
	}
	s.mu.RUnlock()

	s.upCertMu.Lock()
	st.UpCertCache = len(s.upCertCache)
	s.upCertMu.Unlock()

	s.pendMu.Lock()
	st.Pendings = len(s.pendings)
	st.Resolutions = len(s.resolutions)
	s.pendMu.Unlock()

	if s.spool != nil {
		st.SpoolEntries, st.SpoolBytes, st.SpoolLiveFiles = s.spool.Stats()
	}
	return st
}

// Capturing 返回抓包开关状态。
func (s *Server) Capturing() bool { return s.capturing.Load() }

// CACertPath 返回根 CA 证书的 PEM 文件路径（供界面引导用户安装信任）。
func (s *Server) CACertPath() string { return s.certMgr.CAPEMPath() }

// SetOnAutoBypassChange 注册临时绕行表变更回调（新增、移除或清空条目时触发），
// 供上层通过配置事件流实时刷新主窗口角标与 SSL 代理窗口。
func (s *Server) SetOnAutoBypassChange(fn func()) {
	if s == nil {
		return
	}
	s.onAutoBypassChangeMu.Lock()
	s.onAutoBypassChange = fn
	s.onAutoBypassChangeMu.Unlock()
}

func (s *Server) notifyAutoBypassChange() {
	if s == nil {
		return
	}
	s.onAutoBypassChangeMu.RLock()
	fn := s.onAutoBypassChange
	s.onAutoBypassChangeMu.RUnlock()
	if fn != nil {
		fn()
	}
}

// AutoBypassEnabled 报告当前是否开启「TLS 握手失败/证书被拒认时自动临时绕行」。
// 未配置 sslCfg 或未显式设置 autoBypassOnFail 时默认返回 false。
func (s *Server) AutoBypassEnabled() bool {
	if s == nil {
		return false
	}
	if v, ok := s.sslCfg.Load().(*SSLProxyingConfig); ok && v != nil {
		return v.AutoBypassEnabled()
	}
	return false
}

// IsAutoBypassed 检查域名是否命中内存临时绕行表（含 *.parent 通配符）；命中时更新放行计数与最近时间并返回副本。
func (s *Server) IsAutoBypassed(host string) (AutoBypassEntry, bool) {
	if s == nil || s.autoBypass == nil {
		return AutoBypassEntry{}, false
	}
	return s.autoBypass.IsAutoBypassed(host)
}

// MatchAutoBypass 只读查询域名是否命中内存临时绕行表（含 *.parent 通配符），不递增放行计数。
func (s *Server) MatchAutoBypass(host string) (AutoBypassEntry, bool) {
	if s == nil || s.autoBypass == nil {
		return AutoBypassEntry{}, false
	}
	return s.autoBypass.MatchAutoBypass(host)
}

// RecordTLSFailure 记录一次 TLS 握手失败或 0 请求断连；关闭自动绕行开关时直接忽略。
func (s *Server) RecordTLSFailure(host string, err error, immediate bool) bool {
	if s == nil || s.autoBypass == nil || !s.AutoBypassEnabled() {
		return false
	}
	if !immediate && !s.AutoBypassSilentPinEnabled() {
		return false
	}
	if s.IsExplicitlyIncludedHost(host) {
		return false
	}
	added, changed := s.autoBypass.recordFailureDevice("", "", host, err, immediate, false)
	if changed {
		s.notifyAutoBypassChange()
	}
	return added
}

// AutoBypassList 返回当前内存临时绕行表快照（按 LastAt 倒序）。
func (s *Server) AutoBypassList() []AutoBypassEntry {
	if s == nil || s.autoBypass == nil {
		return []AutoBypassEntry{}
	}
	return s.autoBypass.AutoBypassList()
}

// RemoveAutoBypass 精确从临时绕行表中移除指定域名（支持直接传 *.parent），并记入本次运行强制解密保护。
func (s *Server) RemoveAutoBypass(host string) bool {
	if s == nil || s.autoBypass == nil {
		return false
	}
	ok := s.autoBypass.removeDevice("", host, true)
	if ok {
		s.notifyAutoBypassChange()
	}
	return ok
}

// RemoveAutoBypassMatching 移除指定域名对应的精确项及命中的 *.parent 通配符条目，返回被移出的条目 host。
func (s *Server) RemoveAutoBypassMatching(host string) (string, bool) {
	if s == nil || s.autoBypass == nil {
		return "", false
	}
	removed, ok := s.autoBypass.removeMatchingDevice("", host, true)
	if ok {
		s.notifyAutoBypassChange()
	}
	return removed, ok
}

// ClearAutoBypass 清空全部内存临时绕行记录、失败计次、父域联动与强制解密保护，返回清除条数。
func (s *Server) ClearAutoBypass() int {
	if s == nil || s.autoBypass == nil {
		return 0
	}
	n := s.autoBypass.ClearAutoBypass()
	if n > 0 {
		s.notifyAutoBypassChange()
	}
	return n
}
