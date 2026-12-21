package proxy

import (
	"time"
)

// EarlyHint 是一条 1xx 中间响应（RFC 9110 §15.2 的 informational response）。
//
// 为什么单独建类型、不塞进 RespHeaders：1xx 是**独立的响应**（有自己的状态码与头），
// 与最终响应的头混在一起既会污染「头部」页签，也会丢掉「哪几个头属于哪一条 1xx」这个信息。
//
// Code 是真实状态码；Status 是**本地补的**原因短语（httptrace 回调只给码，拿不到服务器原样写的那句，
// 这点与 Flow.StatusText 的来源不同，要如实记着）。
type EarlyHint struct {
	Code    int         `json:"code"`
	Status  string      `json:"status,omitempty"`
	Headers [][2]string `json:"headers,omitempty"`
}

// Flow 表示一次完整的请求-响应会话，是推送给 UI 的核心数据结构。
//
// 性能设计：列表查询只返回"摘要"（不含 Body），Body 按需单独拉取，
// 避免一次性把大量 Body 塞进列表响应导致前端卡死。
type Flow struct {
	ID          string      `json:"id"`
	Method      string      `json:"method"`
	Scheme      string      `json:"scheme"`
	Host        string      `json:"host"`
	Path        string      `json:"path"`
	URL         string      `json:"url"`
	StatusCode  int         `json:"statusCode"`
	StatusText  string      `json:"statusText"`
	ReqHeaders  [][2]string `json:"reqHeaders,omitempty"`
	RespHeaders [][2]string `json:"respHeaders,omitempty"`
	// ReqTrailers / RespTrailers 是 HTTP 尾字段（trailers，RFC 9110 §6.5）：
	// h1 依附在 chunked 终止块之后，h2 是独立的尾部 HEADERS 帧（gRPC 的
	//
	// 刻意**不**随 Summary 清空：它只有几行、体积可忽略，而「历史批次」是按
	// Summary 存进 IndexedDB 的 —— 清了的话历史会话里的尾部页签永远是空的。
	ReqTrailers  [][2]string `json:"reqTrailers,omitempty"`
	RespTrailers [][2]string `json:"respTrailers,omitempty"`
	// EarlyHints 是 1xx 中间响应（RFC 8297 的 `103 Early Hints` 最常见）：服务器在**最终响应之前**
	// 「早期提示」标签页。
	//
	// 一条请求**可以收到多条** 103（RFC 8297 允许多次），所以按到达顺序全部保留，不合并、不覆盖。
	//
	// 与 ReqTrailers 同理：刻意**不**随 Summary 清空 —— 它只有几行，而「历史批次」是按 Summary
	// 存进 IndexedDB 的，清了的话历史会话里的「早期提示」页签永远是空的。
	EarlyHints []EarlyHint `json:"earlyHints,omitempty"`
	ReqBody    string      `json:"reqBody,omitempty"`
	// ReqBodyRawB64 是请求体的**原始字节**（base64），只在「展示文本无法无损还原原始字节」
	// 时才填充（二进制正文、带 Content-Encoding 的正文），供重放逐字节还原 —— 详见 replay.go。
	// 判据是**逐字节比较**而非猜测，所以纯文本请求体（绝大多数）不会多占体积。
	//
	// 刻意**不**随 Summary 下发：它可能很大，而重放/导出都会先按 id 取详情。
	ReqBodyRawB64 string `json:"reqBodyRaw,omitempty"`
	// Replay 标记该会话由「重发 / 重放」产生，不是被抓到的流量。
	// 重放不经过重写规则与断点，所以一条会话上不会同时出现 replay 与 rewrite 标记。
	Replay bool `json:"replay,omitempty"`
	// ReqBodyBase64 保留请求体原始字节，供 multipart 图片等二进制字段预览。
	// ReqBody 仍保持可读文本，兼容现有 UI 与搜索逻辑。
	ReqBodyBase64 string `json:"reqBodyBase64,omitempty"`
	// RespBodyBase64 是响应体的**原始字节**（base64），目前只在图片响应时下发。
	// 为什么不直接用 RespBody：RespBody 是 string，JSON 序列化会把其中的无效 UTF-8
	// 字节替换成 U+FFFD，图片二进制塞进去等于把像素改坏。
	RespBodyBase64 string    `json:"respBodyBase64,omitempty"`
	RespBody       string    `json:"respBody,omitempty"`
	ReqSize        int       `json:"reqSize"`
	RespSize       int       `json:"respSize"`
	DurationMs     int64     `json:"durationMs"`
	Time           time.Time `json:"time"`
	Protocol       string    `json:"protocol"`
	ClientAddr     string    `json:"clientAddr"`
	Error          string    `json:"error,omitempty"`

	// 内容类型与截断标记
	RespContentType string `json:"respContentType,omitempty"`
	// ReqContentType 只在 Summary 里从 ReqHeaders 派生并保留，供列表/详情在
	// **不拉整份正文**时判断「这条请求体是不是图片/二进制」。
	ReqContentType string `json:"reqContentType,omitempty"`
	// ReqCookie / RespServer 在 Summary 里派生有界轻量副本，供实时列表自定义列直接渲染与排序。
	ReqCookie     string `json:"reqCookie,omitempty"`
	RespServer    string `json:"respServer,omitempty"`
	ReqTruncated  bool   `json:"reqTruncated,omitempty"`
	RespTruncated bool   `json:"respTruncated,omitempty"`
	// BodyLite 表示详情接口按 ?lite=1 剥离了至少一侧的大正文，正文需按需请求；
	// ReqBodyLite / RespBodyLite 精确标明哪一侧被剥离（小的一侧仍内联下发）。
	BodyLite     bool `json:"bodyLite,omitempty"`
	ReqBodyLite  bool `json:"reqBodyLite,omitempty"`
	RespBodyLite bool `json:"respBodyLite,omitempty"`

	// ---- 正文保留情况----
	//
	// 为什么单独三个字段：内存副本有 512KB 硬上限（maxBodyCapture），而界面过去**无从判断**
	// 「正文是完整的」还是「只有前 512KB」—— 用户看到的半截正文与完整正文长得一模一样，
	// 于是把「下载抓不全」当成「工具没抓到」。
	//
	// RespBodyKept：实际留在内存副本里的**原始字节数**（解码前；0 = 一点没留）。
	// RespBodyOmitted：正文没进内存副本的原因（"too_large" / "binary_type"）；
	// 空 = 正常保留（是否截断看 RespBodyKept 与 RespBodySize 的差）。
	// RespBodyFile/RespBodyFileSize：完整原始字节落盘的文件名与实际大小
	// （见 bodyspool.go；文件比 RespBodySize 小时说明撞上了单文件上限）。
	RespBodyKept       int64  `json:"respBodyKept,omitempty"`
	RespBodyOmitted    string `json:"respBodyOmitted,omitempty"`
	RespBodyFile       string `json:"respBodyFile,omitempty"`
	RespBodyFileSize   int64  `json:"respBodyFileSize,omitempty"`
	RespBodyFileCapped bool   `json:"respBodyFileCapped,omitempty"`

	// ---- 请求体保留情况----
	// 语义与响应侧四个字段一一对应：ReqBodyKept = 内存副本里的原始字节数；
	// ReqBodyOmitted = 没进内存/文件的原因（"spool_failed" / "spool_evicted"）；
	// ReqBodyFile/ReqBodyFileSize/ReqBodyFileCapped = 完整原始字节落盘的文件名/大小/是否撞单文件上限。
	// 请求体过去完全不落盘（bodydecoded.go 的注释即证），大上传与请求图片只能截断；
	// 现在与响应共用 bodyspool 的同一套目录/预算/淘汰（reqKey 键）。
	ReqBodyKept       int64  `json:"reqBodyKept,omitempty"`
	ReqBodyOmitted    string `json:"reqBodyOmitted,omitempty"`
	ReqBodyFile       string `json:"reqBodyFile,omitempty"`
	ReqBodyFileSize   int64  `json:"reqBodyFileSize,omitempty"`
	ReqBodyFileCapped bool   `json:"reqBodyFileCapped,omitempty"`

	// Notes 是「这条会话的记录/改写能力为何受限」的提示列表，由界面原样展示（见 notes.go）。
	// 与 Error 严格分开：Error 表示流量本身失败，Notes 表示转发完好、只是记录或改写打了折扣
	// （B6：ws 解析降级；B8：大 body 下改写规则未生效）。
	Notes []string `json:"notes,omitempty"`

	// Incognito 标记该会话捕获于无痕时段；历史归档入口必须跳过带此标记的会话。
	Incognito bool `json:"incognito,omitempty"`

	// BreakpointDraftDirty 标记「这条会话上的断点草稿被用户改过，但改的内容未生效」
	// 。典型场景：用户在断点执行窗里改了 body，60 秒超时后内核原样放行 ——
	// 修改没进真实报文，但为了「不要丢了更改后的内容」，我们把草稿内容写回了本记录的
	// body/header 副本，供用户在调试列表里查看/复制。
	//
	// ⚠ 语义边界（前端必须照此提示用户）：
	// 这是**记录副本**，不是客户端收到过的内容；点【执行】才真正改报文。
	// 用户点【执行】后由 applyXxxEdits 正常写回，本标记会被清掉。
	BreakpointDraftDirty bool `json:"breakpointDraftDirty,omitempty"`

	// ---- 列表列扩展（供列自定义展示）----

	// 服务端（目标服务器）
	ServerIP   string `json:"serverIP,omitempty"`
	ServerPort int    `json:"serverPort,omitempty"`
	// 客户端（发起请求的一方）
	ClientIP   string `json:"clientIP,omitempty"`
	ClientPort int    `json:"clientPort,omitempty"`
	// AppName 是根据客户端本地端口反查到的发起进程名（Windows）。
	AppName string `json:"appName,omitempty"`
	// AppPackage 是**远端设备**（手机经 Clash/mihomo 把出口指到本机）上报的 Android 包名，
	// 来自客户端追加的 X-Qing-App-Package 请求头 —— 只有 CMFA 打开
	// 「将 APP 信息同步上传（仅适用于 qing 抓包工具）」时才会有。
	//
	// 与 AppName 严格分开：AppName 是**本机**进程反查结果，AppPackage 是**客户端自报**；
	// 两者最多只有一个有值（见 setClient）。该头来自不可信客户端，**只用于展示**，
	// 绝不参与鉴权 / 放行 / 规则匹配等任何决策（详见 sanitizeAppPackage）。
	AppPackage string `json:"appPackage,omitempty"`
	// DeviceName 是「客户端设备」标签，供工作台「设备」分组使用，与 AppName 严格分开：
	// 本机来源 → "本机"；局域网设备（手机经 Clash/mihomo 把出口指到本机）→ "手机 <IP>"。
	// 为什么不并进 AppName：手机流量反查不到进程名，本该落在「未知应用」，
	// 不该在「应用程序」分组里冒充一个叫「手机 xxx」的应用。
	DeviceName string `json:"deviceName,omitempty"`

	// 时间线（毫秒时间戳，便于前端格式化）
	ReqStartMs  int64 `json:"reqStartMs,omitempty"`  // 请求开始
	ReqEndMs    int64 `json:"reqEndMs,omitempty"`    // 请求结束（发往服务器前）
	RespStartMs int64 `json:"respStartMs,omitempty"` // 响应开始（收到首个响应）
	RespEndMs   int64 `json:"respEndMs,omitempty"`   // 响应结束（转发完成）

	// 大小细分
	ReqBodySize  int `json:"reqBodySize,omitempty"`  // 请求体大小
	RespBodySize int `json:"respBodySize,omitempty"` // 响应体大小

	ReqHeadersSize  int    `json:"reqHeadersSize,omitempty"`  // 请求头（含请求行）大小
	RespHeadersSize int    `json:"respHeadersSize,omitempty"` // 响应头（含状态行）大小
	TotalSize       int    `json:"totalSize,omitempty"`       // 请求头+请求体+响应头+响应体（解码前）总量
	StreamID        int    `json:"streamId,omitempty"`        // 同一连接内的流序号（连接复用）
	ConnID          int    `json:"connId,omitempty"`          // TCP 连接 ID
	ProxyProto      string `json:"proxyProto,omitempty"`      // 代理协议：http / https / socks5
	Source          string `json:"source,omitempty"`          // 流量来源
	// Origin 是「这条请求是谁发出的」：
	// "" 用户自己的流量（历史数据不带该字段，保持兼容）
	// ai-local AI 自己发出的（MCP replay 等）
	// ai-driven AI 操控设备期间的流量（AI 调试端口 / 调试会话时间窗）
	// 取值见 ai_independent.go / ai_port.go。
	Origin    string `json:"origin,omitempty"`
	AISession string `json:"aiSession,omitempty"` // ai-driven 时的调试会话 id
	// AIRuleHit 表示这条会话被「AI 独立规则」处理过（界面打 AI 标记）。
	AIRuleHit bool `json:"aiRuleHit,omitempty"`
	Tunnel    bool `json:"tunnel,omitempty"`  // 是否为未解密隧道（SSL 绕行 / CONNECT）
	Pending   bool `json:"pending,omitempty"` // 是否进行中（尚未收到响应）
	// TLS 是这条 HTTPS 会话协商出的 TLS 细节（版本/套件/ALPN/证书）。
	//
	// 独立结构体用于承载会话详情中的「TLS/证书」信息。
	// 明文 HTTP 会话为 nil（前端据此隐藏区块）；HTTPS 未解密（Tunnel）也可能为 nil。
	// 采集点见 tlsinfo.go 与 policy.go 的 collectUpstreamTLS。
	TLS          *TLSInfo `json:"tls,omitempty"`
	Interceptors []string `json:"interceptors,omitempty"` // 处理过该请求的拦截器：gate / rewrite / mapLocal / breakpoint（见 addInterceptor）
	// InterceptorHits 是「精确到规则」的命中明细 + 次数（见 interceptor.go）。
	// 与上面的 Interceptors **并存且各有分工**：Interceptors 是去重的**类别集合**
	// （列表图标与「拦截器 = 重写」这类搜索条件吃它，格式不能动），
	// InterceptorHits 供详情「拦截器(N次)」页签与「打开该规则」使用。
	InterceptorHits []InterceptorHit `json:"interceptorHits,omitempty"`
	Remark          string           `json:"remark,omitempty"` // 用户备注（对齐 外部工具 官方「备注」列）
	// 取值见 flowmeta.go 的 Highlight* 常量：""=无 / red / yellow / green / blue / teal / strike（下划线）。
	// 为什么叫 Highlight 而不是 Color：它不只是颜色，还含「划线」这种非颜色样式，
	// 见 SPEC/ref §7
	Highlight string `json:"highlight,omitempty"`
	// 界面把已阅的会话**整行变暗**，用来表示「这条我看过了」。
	// 与 Highlight 互相独立：一条会话可以既高亮又已阅。
	// 注意它是值类型 bool，cloneFlow 的 `c := *f` 会自动带上，不需要额外深拷贝。
	Read bool `json:"read,omitempty"`
	// AutoHL 记录「当前这个高亮是自动规则给的」（见 autohl.go）。
	// 唯一用途是**保护手动高亮**：回溯时只改「没有高亮」或「上一次也是自动高亮」的会话，
	// 否则用户手动设过的颜色会被「保存规则」这个动作无声抹掉。
	AutoHL bool `json:"-"`
	// ClientModel 是客户端设备型号，**尽力**从请求头 User-Agent 里解析出来
	// （协议里没有该字段，抠不到就为空 —— 详见 clientmodel.go 的说明）。
	// 放在 Flow 上而不是只留在详情里，是为了让列表、工作台、历史批次都能用。
	ClientModel string `json:"clientModel,omitempty"`

	// IsWebSocket 标记该会话是 WebSocket 升级（101 Switching Protocols）。
	// 必须放在 Flow 上随 Summary 下发 —— 列表数据的 reqHeaders 是空的，
	// 前端无法从 upgrade 头自行判断。
	IsWebSocket bool `json:"isWebSocket,omitempty"`
	// WSClosed 标记该 WebSocket 连接已关闭并完成最终汇总，供历史归档终态锁定。
	WSClosed bool `json:"wsClosed,omitempty"`

	// WS 是 ws 会话的消息存储。**不**进 Summary / 详情 JSON（消息可能成千上万，
	// 且持续增长）—— 前端通过 /api/flow/{id}/ws 增量拉取。
	WS *wsSession `json:"-"`

	// IsSSE / SSECount / SSE：Server-Sent Events 实时流事件存储（Phase 3 A3）。
	// 前端通过 /api/flow/{id}/sse?after=N 增量实时拉取，流未结束时也能逐条查看。
	IsSSE    bool        `json:"isSSE,omitempty"`
	SSECount int         `json:"sseCount,omitempty"`
	SSE      *sseSession `json:"-"`

	// TCPChunkCount / AppProto / TCP：原始 TCP 实时消息流与协议嗅探结果（Phase 4 F2/F3）。
	// 前端通过 /api/flow/{id}/tcp?after=N 增量拉取消息块。
	TCPChunkCount int         `json:"tcpChunkCount,omitempty"`
	AppProto      string      `json:"appProto,omitempty"`
	TCP           *tcpSession `json:"-"`

	// ---- 网关----
	//
	// 刻意放在结构体**末尾**并单独成组：上面那一段是连续字段的 tag 对齐组，
	// 往中间插字段会把整组的对齐宽度改掉（gofmt -l 立刻报错，而唯一的常规修法是
	// gofmt -w 整份文件，会顺带重排几百行无关代码）。
	// bypass / block / blockIn / suspend / suspendIn 之一，空 = 没命中网关规则。
	// 放 Flow 上是为了让列表与详情能显示「这条被网关怎么处置了」，与 Interceptors 同思路。
	GatewayAction string `json:"gatewayAction,omitempty"`
	// GatewayRule 是命中的网关条目名（用户起的名字，可能为空）。
	// ：与 GatewayAction 一起在详情「总览」里显示「命中网关：<规则名> / <行为>」。
	GatewayRule string `json:"gatewayRule,omitempty"`
	// 见 SPEC/ref §7
	// 「仅允许」未命中都走这条）。刻意 json:"-" —— 它一旦为 true，这条 Flow
	// 根本不会被下发，前端没有它的概念；publish / publishStarted 都直接短路。
	Hidden bool `json:"-"`

	// gwInAction / gwInRule 是**响应方向**网关行为的判定结果（请求阶段算好、响应阶段执行）。
	// 为什么不在响应阶段重算：请求可能已被重写规则改过 URL/Host，重算会按改后的目标判定，
	// 与「按客户端实际发起的请求判定」相悖（见 gatewayL7Gate 的注释）。
	// 取值为 GWBlockIn / GWSuspendIn，空 = 响应方向不干预。
	gwInAction string
	gwInRule   string

	// 重定向规则定稿后的出站目标与 Host 策略（不序列化）：
	// 用于跨明文 HTTP / MITM H1 / H2 / H3 统一消费 PreserveHost，避免各入口局部变量覆盖。
	rewriteTargetHost   string
	rewriteHostOverride string
	rewriteHostLocked   bool

	// IsGRPC / GRPCStatus / GRPCMessage 在 Summary 与 ArchiveSummary 中派生，
	// 供抓包列表筛选、协议列标识与详情页顶栏徽标直接使用。
	IsGRPC      bool   `json:"isGrpc,omitempty"`
	GRPCStatus  string `json:"grpcStatus,omitempty"`
	GRPCMessage string `json:"grpcMessage,omitempty"`
}

// Summary 返回不含 Body 的轻量副本，供列表展示，显著降低传输与渲染压力。
//
// ⚠ ：**正文 base64 也必须清空**。
// 只清 RespBody/ReqBody 时，图片/二进制会话的 base64 会随每一帧 SSE 一起下发
// （实测一张 1MB PNG → 单个完成帧 700KB）。前端解析这些巨帧要占主线程，
// 夹在中间的「完成帧」因此被推后 —— 表现为「接口 0.1s 就完了，列表却晚一拍才显示完成态」。
// 详情页本来就**另发一次** GET /api/flow/{id}（完整对象）拿正文，图片还有
// /api/flow/{id}/body/decoded 懒加载通道，所以清这里不影响任何详情渲染。
func truncateSummaryHeader(v string, maxBytes int) string {
	if maxBytes <= 0 || len(v) <= maxBytes {
		return v
	}
	return v[:maxBytes]
}

func fillGRPCSummaryFields(c *Flow, src *Flow) {
	if c == nil || src == nil {
		return
	}
	reqCT := c.ReqContentType
	if reqCT == "" {
		reqCT = headerValue(src.ReqHeaders, "Content-Type")
	}
	respCT := c.RespContentType
	if respCT == "" {
		respCT = headerValue(src.RespHeaders, "Content-Type")
	}
	c.IsGRPC = IsGRPCContentType(reqCT) || IsGRPCContentType(respCT)
	st, msg := ExtractGRPCStatus(src.RespTrailers, src.RespHeaders)
	if st != "" {
		c.GRPCStatus = st
	}
	if msg != "" {
		c.GRPCMessage = truncateSummaryHeader(msg, 256)
	}
}

func (f *Flow) Summary() *Flow {
	c := *f
	// 列表里不带头，但「请求体是不是图片/二进制」与自定义头列（Cookie / Server）
	// 需要在清头前派生有界轻量字段。
	c.ReqContentType = headerValue(f.ReqHeaders, "Content-Type")
	c.ReqCookie = truncateSummaryHeader(headerValue(f.ReqHeaders, "Cookie"), 512)
	c.RespServer = truncateSummaryHeader(headerValue(f.RespHeaders, "Server"), 256)
	fillGRPCSummaryFields(&c, f)
	c.ReqHeaders = nil
	c.RespHeaders = nil
	c.ReqBody = ""
	c.ReqBodyRawB64 = "" // 可能很大；重放/导出都会先按 id 取详情
	c.RespBody = ""
	c.ReqBodyBase64 = ""  // 同上：详情按 id 取（见函数注释）
	c.RespBodyBase64 = "" // 同上；SSE 帧体积的主要来源
	return &c
}

// ArchiveSummary 返回历史批次索引用的摘要。
//
// 与 Summary 的唯一差别：**保留 ReqHeaders / RespHeaders** —— 批次搜索的 URL/方法/
// 状态码/头条件从此在批次索引上本地即时判（与实时列表同口径），只有正文仍需读 flow.json。
// 正文与 base64 照旧清空（正文只存 flow.json / resp.bin / req.bin，点开才读）。
// 顺带修一处遗漏：ReqBodyFile（抓包时的 spool 临时路径）此前会随 Summary 泄进 batch.json，
// 这里与 RespBodyFile 一并清掉。
func (f *Flow) ArchiveSummary() *Flow {
	c := *f
	c.ReqContentType = headerValue(f.ReqHeaders, "Content-Type")
	c.ReqCookie = truncateSummaryHeader(headerValue(f.ReqHeaders, "Cookie"), 512)
	c.RespServer = truncateSummaryHeader(headerValue(f.RespHeaders, "Server"), 256)
	fillGRPCSummaryFields(&c, f)
	c.ReqBody = ""
	c.ReqBodyRawB64 = ""
	c.RespBody = ""
	c.ReqBodyBase64 = ""
	c.RespBodyBase64 = ""
	c.RespBodyFile = ""
	c.ReqBodyFile = ""
	return &c
}

// publish 记录一条 Flow 并推送给订阅者。
// 优化点：超过上限时按块淘汰（而非每次重建切片），维护 id 索引供按需取详情。
func (s *Server) publish(f *Flow) {
	// 见 SPEC/ref §12
	// 判定放在最外层：session 的七处 publish 调用点全都不用关心网关，
	// 只要 f.Hidden 一置起，这条会话在库里、在 SSE 里都不存在。
	if f == nil || f.Hidden {
		return
	}
	if s.Incognito() {
		f.Incognito = true
	}
	var prev int64          // 被替换掉的旧条目字节（仅替换时有效）
	var spoolDrops []string // 被淘汰会话的 ID：正文文件要在释放列表锁之后删（见函数尾）
	s.mu.Lock()
	// 清空水位 / 删除墓碑屏障：
	// 清空前已分配 ID 的在途慢请求、或已手动删除的在途请求，其后续完成帧一律拦截，
	// 禁止重新插回 s.flows 或推送给 SSE（根治「清空后 6 重新出现」与「删进行中会话被复活」）。
	if s.isFlowDiscardedLocked(f.ID) {
		if !f.Pending && s.deletedInFlight != nil {
			delete(s.deletedInFlight, f.ID)
		}
		if f.RespBodyFile != "" || f.ReqBodyFile != "" {
			spoolDrops = append(spoolDrops, f.ID)
		}
		s.mu.Unlock()
		if len(spoolDrops) > 0 && s.spool != nil {
			s.spool.RemoveMany(spoolDrops)
		}
		return
	}
	if old, exists := s.flowIdx[f.ID]; exists {
		// 「请求开始」那条（Pending）→「完成」这条，必须把**首次入库时**算出的
		// 自动高亮接力过来 —— 不接力的话，用户配的自动高亮规则会在每次收尾时被静默抹掉。
		if f.Highlight == "" && old != nil && old.Highlight != "" {
			f.Highlight = old.Highlight
			f.AutoHL = old.AutoHL
		}
		// ：Read / Remark 同样属于「界面写、代理从不碰」的元数据，
		// 而完成帧是一条**新对象**（Read=false / Remark=""）。旧实现只接力 Highlight
		// ⇒ 对「进行中」的会话标记的已阅 / 备注，请求一完成就被静默抹掉
		// （界面表现：详情开着，行却重新亮回去）。只在**旧值有效**时接力，
		// 显式「取消已阅 / 清空备注」写的是旧对象本身，因此不会被复活。
		if !f.Read && old != nil && old.Read {
			f.Read = true
		}
		if f.Remark == "" && old != nil && old.Remark != "" {
			f.Remark = old.Remark
		}
		// 若请求开始时处于无痕模式，即使在完成前关闭了无痕，也必须延续无痕标记。
		if !f.Incognito && old != nil && old.Incognito {
			f.Incognito = true
		}
		// 收尾补算：Pending 那条入库时**响应还没到**，规则里带
		// 状态码 / 响应类型 / 拦截器时必然算不中 ⇒ 只在首次入库求值的话，用户配好规则后
		// 只有已有会话被回溯上色，**后续新抓到的流量永远不高亮**（用户报的「一次性生效」）。
		// 所以完成这一次再按最终字段补算一遍；仍然只改「没有高亮」的会话，
		// 手动设过的颜色（f.Highlight != ""）不会被覆盖。
		if f.Highlight == "" && old != nil && old.Pending {
			s.applyAutoHL(f)
		}
		// 同会话后续更新多集中在表尾（刚创建的 Pending 请求），倒序扫描可在 O(1) 步内命中，
		// 避免持有全局 s.mu 期间每次都从最旧记录正序扫满 5 万条。
		prev = flowMemBytes(old)
		s.flowIdx[f.ID] = f
		for i := len(s.flows) - 1; i >= 0; i-- {
			if s.flows[i].ID == f.ID {
				s.flows[i] = f
				break
			}
		}
	} else {
		// 自动高亮规则**只在首次入库时**求值一次（取舍见 autohl.go 文件头）：
		// 列表下发是高频路径，在那里跑规则会让抓包成本随规则数线性上涨。
		s.applyAutoHL(f)
		s.flows = append(s.flows, f)
		s.flowIdx[f.ID] = f
		// 仅在设置了上限（maxFlows > 0）时才淘汰；maxFlows == 0 表示不限制（永不淘汰）。
		if s.maxFlows > 0 && len(s.flows) > s.maxFlows {
			// 按块淘汰：一次丢弃超额部分 + 25% 冗余，避免每来一条就搬移整个切片
			drop := len(s.flows) - s.maxFlows + s.maxFlows/4
			for _, old := range s.flows[:drop] {
				delete(s.flowIdx, old.ID)
				s.dropSearchCacheLocked(old.ID)
				spoolDrops = append(spoolDrops, old.ID)
				if s.flowBytesBudget > 0 {
					s.flowBytes -= flowMemBytes(old)
				}
			}
			// 用 copy 原地前移，并清零尾部指针避免旧 *Flow 滞留底层数组阻止 GC
			n := copy(s.flows, s.flows[drop:])
			clear(s.flows[n:])
			s.flows = s.flows[:n]
			s.shrinkFlowsLocked()
		}
	}
	// 推送给订阅者的是摘要（不含 Body），降低传输与前端渲染压力。
	//
	// 修复（-race 抓到的真实竞态）：**发送必须与「快照订阅者」处在同一把锁里**。
	// 原实现是在锁内快照 subs、`s.mu.Unlock` 之后再 `ch <- sum`，而 Unsubscribe 是在
	// 锁内 `close(ch)` —— 两者交错就是「向已关闭的 channel 发送」：
	// Go 内存模型下这是数据竞争，时序不巧直接 panic（send on closed channel）；
	// 而 panic 发生在 publish 里，也就是发生在抓包主流程中 →
	// **整个抓包内核进程会跟着挂掉**（表现为开着界面点几下，工具突然消失）。
	// 触发窗口很小但真实：UI 的 /api/flows/stream 断开（关窗口/切页）
	// 恰好撞上任意一条会话上屏，就会踩到。
	//
	// 现在的写法：**不释放锁，直接持有到发送结束**（进入本函数时就已持锁）。
	// 发送是 non-blocking（select/default），持锁期间不会阻塞，所以没有额外代价；
	// Unsubscribe 也要拿同一把锁，天然与发送互斥。
	// ⚠ 注意这里**不能**再写一次 s.mu.Lock —— 会自死锁（sync.Mutex 不可重入）。
	// A+C：落盘文件可能在「写完 → 发布」之间被目录预算淘汰掉（复核 G1）。
	// 发布前再核一次登记表，避免界面显示「已保存」而点下载 404。
	if f.RespBodyFile != "" && s.spool != nil && !s.spool.Has(f.ID) {
		f.RespBodyFile = ""
		f.RespBodyFileSize = 0
		f.RespBodyFileCapped = false
		if f.RespBodyOmitted == "" {
			f.RespBodyOmitted = "spool_evicted"
		}
	}
	// 请求体落盘同理：键是 reqKey(f.ID)。
	if f.ReqBodyFile != "" && s.spool != nil && !s.spool.Has(reqKey(f.ID)) {
		f.ReqBodyFile = ""
		f.ReqBodyFileSize = 0
		f.ReqBodyFileCapped = false
		if f.ReqBodyOmitted == "" {
			f.ReqBodyOmitted = "spool_evicted"
		}
	}
	// 字节预算（可选护栏，默认 0 = 关闭）：按「长期驻留字节」再限流，避免二进制/大响应把内存吃满。
	// ⚠ 只在启用时记账与淘汰 ⇒ 关闭时这段**整体跳过**，行为与历史**完全一致**。
	if s.flowBytesBudget > 0 {
		s.flowBytes += flowMemBytes(f) - prev
		drop := 0
		for len(s.flows)-drop > 1 && s.flowBytes > s.flowBytesBudget {
			old := s.flows[drop]
			s.flowBytes -= flowMemBytes(old)
			delete(s.flowIdx, old.ID)
			s.dropSearchCacheLocked(old.ID)
			spoolDrops = append(spoolDrops, old.ID)
			drop++
		}
		if drop > 0 {
			n := copy(s.flows, s.flows[drop:])
			clear(s.flows[n:])
			s.flows = s.flows[:n]
			s.shrinkFlowsLocked()
		}
	}
	// A12：会话粘性 —— 从这条已完成的会话里学习 Cookie / Authorization。
	// 放在这里与 trimBodies 同一理由：**所有转发路径最终都经过 publish**，
	// 逐个路径挂钩既啰嗦又容易漏。两个开关都关时只是一次原子读（见 sticky.go）。
	if !f.Pending {
		s.stickyRemember(f)
	}

	if len(s.subs) > 0 {
		sum := f.Summary()
		for ch := range s.subs {
			select {
			case ch <- sum:
			default: // 订阅者来不及消费则丢弃，避免阻塞代理主流程
				s.subDrop.Add(1) // 只计数不阻塞：界面据此判断是否真丢过行
			}
		}
	}
	s.mu.Unlock()
	// 被淘汰会话的正文文件在锁外删（文件 IO 不占列表锁，见 bodyspool.go）。
	if len(spoolDrops) > 0 && s.spool != nil {
		s.spool.RemoveMany(spoolDrops)
	}
}

// cloneTLSInfo 深拷贝 TLSInfo（含内层 CertInfo 指针与 DNSNames 切片）。
func cloneTLSInfo(t *TLSInfo) *TLSInfo {
	if t == nil {
		return nil
	}
	c := *t
	c.ALPNOffered = append([]string(nil), t.ALPNOffered...)
	if t.ServerCert != nil {
		sc := *t.ServerCert
		sc.DNSNames = append([]string(nil), t.ServerCert.DNSNames...)
		c.ServerCert = &sc
	}
	if t.ClientCert != nil {
		cc := *t.ClientCert
		cc.DNSNames = append([]string(nil), t.ClientCert.DNSNames...)
		c.ClientCert = &cc
	}
	return &c
}

// DeleteByIDs 按 id 批量删除会话（供 UI 多选删除）。
func (s *Server) DeleteByIDs(ids []string) int {
	if len(ids) == 0 {
		return 0
	}
	del := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		del[id] = struct{}{}
	}
	s.mu.Lock()
	n := 0
	var deleted []string
	kept := s.flows[:0]
	for _, f := range s.flows {
		if _, ok := del[f.ID]; ok {
			n++
			deleted = append(deleted, f.ID)
			delete(s.flowIdx, f.ID)
			if f.Pending || f.Tunnel || f.IsWebSocket {
				if s.deletedInFlight == nil {
					s.deletedInFlight = make(map[string]struct{})
				}
				s.deletedInFlight[f.ID] = struct{}{}
			}
			s.dropSearchCacheLocked(f.ID)
			if s.flowBytesBudget > 0 {
				s.flowBytes -= flowMemBytes(f)
				if s.flowBytes < 0 {
					s.flowBytes = 0
				}
			}
			continue
		}
		kept = append(kept, f)
	}
	clear(s.flows[len(kept):])
	s.flows = kept
	s.shrinkFlowsLocked()
	s.mu.Unlock()
	// 正文文件与会话同生命周期：删会话必须删文件，否则 bodies 目录只会越长越大。
	// 必须在 s.mu 之外做（文件 IO 不该占着列表锁）。
	if s.spool != nil && len(deleted) > 0 {
		s.spool.RemoveMany(deleted)
	}
	return n
}
