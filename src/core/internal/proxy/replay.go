package proxy

// 见 SPEC/ref §6
//
// # 为什么它需要单独一套校验
//
// 本项目此前每一段转发代码都是「客户端来了、我们才转发」—— 目的地由客户端决定，
// 代理只如实转达。重放是**第一个主动向外发请求**的功能：目的地由界面（即用户）给出。
// 因此：
// - 目标做**协议白名单**（只允许 http/https，挡掉 file:// 这类能读本机文件的协议）；
// - 打到本程序自己管理端口的「自环」由 API 层额外拦（只有它知道自己的端口号）；
// - 仍然遵守 A13 的拦截/放行名单 —— 那是访问控制，不是改写规则，重放不该绕开它。
//
// # 请求体为什么不能直接用 Flow.ReqBody
//
// Flow.ReqBody 是给界面看的**展示文本**：decodeContent 会把二进制转义成 `\xNN`、
// 把 gzip 解压。直接拿它重放，二进制正文（典型是 gRPC 的 protobuf）会被发成转义后的
// 文本、压缩正文会被解压却仍带着原来的 Content-Encoding 头 —— 上游收到的是错的，
// 而且**不报错**。所以捕获阶段会额外留下 ReqBodyRawB64（仅在展示文本无法无损还原
// 原始字节时才留，判据是逐字节比较而非猜测），重放优先用它。
//
// # 与重写规则 / 断点的关系
//
// 见 SPEC/ref §9
// 重放是用户主动发起的一次请求，「看到什么就发什么」，不该被规则静默改写。
// 未经规则，也就意味着界面上「重放」标记与「重写」标记不会同时出现在一条会话上。

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// 重放的时间与并发参数。
const (
	replayDefaultTimeout = 60 * time.Second
	replayMinTimeout     = 1 * time.Second
	replayMaxTimeout     = 10 * time.Minute
	// ReplayMaxConcurrency 是批量重放的并发上限（也是界面可传的最大值）。
	// 上限存在的意义：几百条一起打出去会把自己和上游都打挂，串行又太慢。
	ReplayMaxConcurrency = 8
)

// ErrReplayTarget 表示重放目标不合法（协议不支持 / 缺主机）。
var ErrReplayTarget = errors.New("重放目标不合法")

// ReplaySpec 描述一次要重放的请求（「编辑并重发」时就是用户改过的值）。
type ReplaySpec struct {
	Method  string      `json:"method"`
	URL     string      `json:"url"`
	Headers [][2]string `json:"headers,omitempty"`
	// Body 是请求体的**文本**形式（界面编辑器里显示/编辑的那份）。
	Body string `json:"body,omitempty"`
	// BodyB64 是请求体的**原始字节**（base64）。只要它有值就优先使用 —— 原因见文件头。
	BodyB64 string `json:"bodyBase64,omitempty"`
	// BodyFile 是请求体落盘全文的路径：BodyFile 有值时流式发送，
	// 不把大正文搬进内存（BodyB64/Body 均忽略）。由 SpecFromFlowFull 按体量选择。
	BodyFile string `json:"-"`
	// Protocol 只用于挑上游 transport（h1 / h2）。空 = 走 h1。
	Protocol string `json:"protocol,omitempty"`
	// TimeoutMs 单条超时；<=0 用默认值。
	TimeoutMs int `json:"timeoutMs,omitempty"`
	// Proxy 选择这次重发走不走上游代理：
	// "" = 跟随当前设置（默认）
	// "direct" = 强制直连（克隆一份 transport 并清掉 Proxy）
	// 对应界面「重发」弹窗里的「代理」下拉。做这个开关的理由：调试上游代理本身时，
	// 需要「配着代理但这一条直连」做对照，否则只能去改全局设置（会影响正在跑的其它流量）。
	Proxy string `json:"proxy,omitempty"`
	// Pool 是「性能模式：使用连接池复用空闲连接」。
	// nil / true = 复用（默认，与抓包主链路一致）；false = 每次新连接。
	// 用 *bool 而不是 bool：零值 false 会被误当成「用户明确关掉了复用」。
	Pool *bool `json:"pool,omitempty"`
	// ByAI 表示这次重放是 **AI 发起的**（MCP replay 工具），用于来源标记。
	// 用户自己点「重放 / 编辑并重发 / 批量重放」时保持 false —— 那些是用户流量，
	// 不能标成 ai-local（否则会被 AI 独立规则命中，正是用户红线）。
	ByAI bool `json:"-"`
}

// ReplayResult 是批量重放里单条的结果。
type ReplayResult struct {
	ID     string `json:"id"`               // 原会话 id
	FlowID string `json:"flowId,omitempty"` // 新产生的会话 id（失败时为空）
	Error  string `json:"error,omitempty"`
}

// ReplayBatchResult 是批量重放的汇总。
type ReplayBatchResult struct {
	Total   int            `json:"total"`
	OK      int            `json:"ok"`
	Failed  int            `json:"failed"`
	Results []ReplayResult `json:"results"`
}

// checkReplayTarget 校验重放目标，返回解析后的 URL。
//
// 只放行 http/https：其它协议要么能读本机文件（file://），要么我们根本没有正确处理
// 它的能力（ftp://、gopher://…），放进去只会产生难解释的失败。
func checkReplayTarget(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("%w：URL 无法解析", ErrReplayTarget)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return nil, fmt.Errorf("%w：只支持 http/https，实际是 %q", ErrReplayTarget, u.Scheme)
	}
	if strings.TrimSpace(u.Host) == "" {
		return nil, fmt.Errorf("%w：URL 缺少主机名", ErrReplayTarget)
	}
	return u, nil
}

// SpecFromFlow 从一条已捕获的会话构造「原样重发」的请求。
func SpecFromFlow(f *Flow) ReplaySpec {
	if f == nil {
		return ReplaySpec{}
	}
	// 原始字节优先：gzip 过的正文、二进制正文都靠它才能逐字节还原。
	// multipart 的原始字节历史上存在 ReqBodyBase64 里（界面 multipart 预览在用），
	// 这里复用，避免同一份 body 存两遍。
	raw := f.ReqBodyRawB64
	if raw == "" {
		raw = f.ReqBodyBase64
	}
	spec := ReplaySpec{
		Method:   f.Method,
		URL:      f.URL,
		Headers:  append([][2]string(nil), f.ReqHeaders...),
		Protocol: f.Protocol,
	}
	if raw != "" {
		spec.BodyB64 = raw // 有原始字节就不再带文本体，否则两个字段会打架
	} else {
		spec.Body = f.ReqBody
	}
	return spec
}

// replayInlineMax 重放时请求体「整读进内存」的上限。
// 超过它改用 BodyFile 流式发送 —— 否则一个 300MB 的上传体会先被 base64 撑到 400MB
// 字符串，再解码回 300MB 字节，内存直接翻几倍。
const replayInlineMax = 8 << 20

// HasFullRequestBody 报告该会话是否有**可重放的完整请求体**
// （落盘文件存在且没撞单文件上限）。
func (s *Server) HasFullRequestBody(f *Flow) bool {
	if f == nil || s == nil || s.spool == nil {
		return false
	}
	return f.ReqBodyFile != "" && !f.ReqBodyFileCapped
}

// SpecFromFlowFull 构造「原样重发」请求，请求体优先取**落盘全文**
// 。
//
// ≤ replayInlineMax 的体整读成 BodyB64（与原路径一致）；更大的体用 BodyFile 流式发送，
// 不把大正文搬进内存。
func (s *Server) SpecFromFlowFull(f *Flow) ReplaySpec {
	spec := SpecFromFlow(f)
	if f == nil || !s.HasFullRequestBody(f) {
		return spec
	}
	path, ok := s.ReqBodyFilePath(f.ID)
	if !ok {
		return spec
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return spec
	}
	if st.Size() > replayInlineMax {
		spec.BodyFile = path
		spec.BodyB64 = ""
		spec.Body = ""
		return spec
	}
	if b, rerr := os.ReadFile(path); rerr == nil && len(b) > 0 {
		spec.BodyB64 = base64.StdEncoding.EncodeToString(b)
		spec.Body = ""
	}
	return spec
}

// replayTimeout 把界面传来的超时收敛到 [replayMinTimeout, replayMaxTimeout]。
func replayTimeout(ms int) time.Duration {
	if ms <= 0 {
		return replayDefaultTimeout
	}
	d := time.Duration(ms) * time.Millisecond
	if d < replayMinTimeout {
		return replayMinTimeout
	}
	if d > replayMaxTimeout {
		return replayMaxTimeout
	}
	return d
}

// SetReplaySpecResolver 注入「重放前改写 spec」的钩子（uisrv 用它展开环境变量）。
//
// 传 nil 等价于没注入：Replay 里会跳过改写，行为与历史逐字节一致。
func (s *Server) SetReplaySpecResolver(fn func(ReplaySpec) ReplaySpec) {
	s.ReplaySpecResolver = fn
}

// Replay 重放一条请求，并把结果记成一条**新会话**（Replay=true）上屏。
//
// 失败时同样会生成一条带 Error 的会话并返回 —— 界面列表里能看到「这次重放失败了、
// 失败原因是什么」，比只弹一个 toast 有用得多。
func (s *Server) Replay(spec ReplaySpec) (*Flow, error) {
	// 改写必须发生在**校验之前**：占位符可能出现在主机名里，未展开的 URL 会校验失败；
	// 而且 Flow 要记录的是实际发出去的内容，不是带占位符的模板。
	if s.ReplaySpecResolver != nil {
		spec = s.ReplaySpecResolver(spec)
	}

	u, err := checkReplayTarget(spec.URL)
	if err != nil {
		return nil, err
	}

	// A13：拦截名单对重放同样生效（那是访问控制，不是改写规则）。
	if blocked, why := s.ShouldBlockHost(u.Host); blocked {
		return nil, fmt.Errorf("该主机在拦截名单里：%s", why)
	}

	method := strings.TrimSpace(spec.Method)
	if method == "" {
		method = http.MethodGet
	}

	// 请求体：原始字节优先（见文件头说明）；BodyFile 为落盘全文，流式发送不整读。
	var body []byte
	var bodyFile *os.File
	var bodySize int64
	switch {
	case spec.BodyFile != "":
		fh, ferr := os.Open(spec.BodyFile)
		if ferr != nil {
			return nil, fmt.Errorf("打开请求体落盘文件失败：%w", ferr)
		}
		bodyFile = fh
		defer fh.Close()
		if st, serr := fh.Stat(); serr == nil {
			bodySize = st.Size()
		}
	case spec.BodyB64 != "":
		b, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(spec.BodyB64))
		if derr != nil {
			return nil, fmt.Errorf("请求体 base64 解码失败：%w", derr)
		}
		body = b
		bodySize = int64(len(b))
	case spec.Body != "":
		body = []byte(spec.Body)
		bodySize = int64(len(body))
	}

	start := time.Now()
	proto := strings.TrimSpace(spec.Protocol)
	isGRPCReplay := IsGRPCContentType(headerValue(spec.Headers, "Content-Type"))
	if proto == "" {
		if isGRPCReplay {
			proto = "HTTP/2"
		} else {
			proto = "HTTP/1.1"
		}
	}

	f := &Flow{
		ID:         s.nextID(),
		Method:     method,
		Scheme:     strings.ToLower(u.Scheme),
		Host:       u.Hostname(),
		Path:       u.Path,
		URL:        u.String(),
		Replay:     true,
		Time:       start,
		Protocol:   protoLabel(proto),
		ProxyProto: strings.ToLower(u.Scheme),
		Source:     "qing",
	}
	// ：只有 AI 发起的重放才标 ai-local；用户自己的重放是用户流量。
	if spec.ByAI {
		f.Origin = AIOriginLocal
	}
	setServerAddr(f, u.Host, defaultPortForScheme(u.Scheme))
	f.ReqStartMs = start.UnixMilli()

	// （用户需求）：**请求一开始就上屏**一条「进行中」，完成时由各路径的
	// publish(f) 原地更新成最终状态；finishPending 兜住任何漏 publish 的 return 分支。
	s.publishStarted(f)
	defer s.finishPending(f)

	// 请求体与头部先落到 Flow 上：即便下面失败，列表里也能看到「发的是什么」
	switch {
	case bodyFile != nil:
		// 落盘全文流式发送：记录副本只留前 512KB 预览（体量太大，不留整份内存副本）
		n := int64(s.maxBodyCapture)
		if bodySize < n {
			n = bodySize
		}
		head := make([]byte, n)
		read, _ := io.ReadFull(bodyFile, head)
		// 读完预览必须回卷到开头 —— 否则真正发送时会缺掉前半段
		if _, serr := bodyFile.Seek(0, io.SeekStart); serr != nil {
			return nil, fmt.Errorf("请求体落盘文件回卷失败：%w", serr)
		}
		if read > 0 {
			f.ReqBody = decodeContent(head[:read], headerValue(spec.Headers, "Content-Encoding"))
			f.ReqBodyKept = int64(read)
		}
		f.ReqTruncated = bodySize > f.ReqBodyKept
		f.ReqBodySize = int(bodySize)
		f.ReqSize = int(bodySize)
	default:
		f.ReqBody = spec.Body
		if len(body) > 0 {
			f.ReqBodyRawB64 = base64.StdEncoding.EncodeToString(body)
		}
		f.ReqBodyKept = int64(len(body))
		f.ReqBodySize = len(body)
		f.ReqSize = len(body)
	}

	ctx, cancel := context.WithTimeout(context.Background(), replayTimeout(spec.TimeoutMs))
	defer cancel()

	var bodyReader io.Reader
	if bodyFile != nil {
		bodyReader = bodyFile
	} else if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	outReq, rerr := http.NewRequestWithContext(ctx, method, u.String(), bodyReader)
	if rerr != nil {
		f.Error = rerr.Error()
		s.publishReplay(f, nil)
		return f, rerr
	}
	if bodyFile != nil {
		outReq.ContentLength = bodySize
	}

	hdr := make(http.Header, len(spec.Headers))
	for _, kv := range spec.Headers {
		if len(kv) != 2 {
			continue
		}
		name := strings.TrimSpace(kv[0])
		if name == "" {
			continue
		}
		hdr.Add(name, kv[1])
	}
	// 逐跳头必须剥掉（复用转发路径同一套，语义一致）；重放不做 ws 升级，keepUpgrade=false
	sanitizeRequestHeaders(hdr, false)
	if isGRPCReplay || strings.EqualFold(proto, "HTTP/2") || strings.EqualFold(proto, "h2") {
		if isGRPCReplay {
			hdr.Set("Te", "trailers")
		}
	}
	// Content-Length 由 Go 按实际 body 重算 —— 原始头里的长度可能来自被截断的捕获体
	hdr.Del("Content-Length")
	// 例外：Body 被 maxBodyCapture 截断过的会话，重放出去的体跟当初不是同一个长度，
	// 这里的 Content-Length 必须以**实际要发的字节**为准（下面 Body 长度即真实长度）。
	outReq.Header = hdr
	if body != nil {
		outReq.ContentLength = int64(len(body))
	}
	// A11：anticache / anticomp 对重放同样适用（用户开关的字面语义就是「抓完整交换」）
	s.sanitizeAntiHeaders(outReq.Header)
	// A12：会话粘性对「重发」同样适用 —— 当初抓到的那条请求往往没带 Cookie
	// （由浏览器补的），不补会话头就会重发成 401。客户端的会话头仍然优先。
	s.stickyApplyToRequest(outReq)

	f.ReqHeaders = headersToSlice(outReq.Header)
	f.ReqHeadersSize = headersByteSize(f.ReqHeaders, method+" "+u.RequestURI()+" "+proto)
	f.ReqEndMs = time.Now().UnixMilli()

	// 重发可以强制直连 / 关掉连接复用（界面「重发」弹窗的两个选项）。
	// 默认路径直接返回共享 transport，零额外开销；只有需要改动时才新建一份。
	tr, releaseTr := s.replayTransport(proto, spec)
	defer releaseTr()

	// 捕获真实服务器 IP（此前重发会话一直显示重发目标的主机名）
	ipt := &fetchTrace{}
	outReq = outReq.WithContext(ipt.withTrace(outReq.Context()))

	resp, terr := s.roundTrip(tr, outReq, f)
	if terr != nil {
		// 失败也要回填 trace 拿到的 IP（DNSDone 兜底），否则服务器列只剩 "-"
		ipt.apply(f)
		f.Error = terr.Error()
		f.RespEndMs = time.Now().UnixMilli()
		f.DurationMs = time.Since(start).Milliseconds()
		s.publishReplay(f, nil)
		return f, terr
	}
	defer resp.Body.Close()
	// 真实解析到的 IP 优先（本机/回环地址不冒充「服务器IP」）
	ipt.apply(f)
	f.RespStartMs = time.Now().UnixMilli()

	// 读响应体：我们是这条请求的终点，不需要边转边写，但**必须读干净**（否则连接无法复用）。
	// 捕获上限与其它路径一致（maxBodyCapture），超出部分只计数不留内容。
	var captured []byte
	var total int64
	buf := make([]byte, 32*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			total += int64(n)
			if room := s.maxBodyCapture - int64(len(captured)); room > 0 {
				if int64(n) <= room {
					captured = append(captured, buf[:n]...)
				} else {
					captured = append(captured, buf[:room]...)
				}
			}
		}
		if rerr != nil {
			break
		}
	}

	ct := resp.Header.Get("Content-Type")
	f.StatusCode = resp.StatusCode
	f.StatusText = cleanStatusText(resp.StatusCode, resp.Status)
	f.RespHeaders = headersToSlice(resp.Header)
	f.RespContentType = ct
	f.RespBody = decodeContent(captured, resp.Header.Get("Content-Encoding"))
	f.captureImageBody(ct, resp.Header.Get("Content-Encoding"), captured)
	f.RespTrailers = headersToSlice(realTrailers(resp.Trailer))
	f.RespTruncated = total > int64(len(captured))
	f.RespBodyKept = int64(len(captured))
	f.RespSize = int(total)
	f.RespBodySize = int(total)
	f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)
	f.ReqSize = f.ReqHeadersSize + f.ReqBodySize
	f.TotalSize = f.ReqHeadersSize + f.ReqBodySize + f.RespHeadersSize + f.RespBodySize
	f.RespEndMs = time.Now().UnixMilli()
	f.DurationMs = time.Since(start).Milliseconds()

	s.publishReplay(f, resp)
	return f, nil
}

// directProxySentinel 是 ReplaySpec.Proxy 里表示「强制直连」的取值。
const directProxySentinel = "direct"

// replayTransport 按重发选项挑一份 transport。
//
// 为什么不直接用 base.Clone：`Transport.Clone` 会顺带把源实例的
// h2 配置定型（`onceSetNextProtoDefaults`），行为不是「原样拷贝」——
// 详情见 SKILL 第 8 节 #146。这里的新建方式把参数显式写死，可控得多。
func (s *Server) replayTransport(proto string, spec ReplaySpec) (*http.Transport, func()) {
	direct := strings.EqualFold(strings.TrimSpace(spec.Proxy), directProxySentinel)
	pool := spec.Pool == nil || *spec.Pool
	if !direct && pool {
		return s.transportFor(proto), func() {}
	}
	tr := s.newUpstreamTransport(strings.HasPrefix(proto, "HTTP/2"))
	if !direct {
		// 跟随当前上游代理：统一走 s.proxyFunc（支持总开关、allow/bypass 规则、本机回环绕行与熔断回退）。
		if strings.TrimSpace(s.UpstreamProxy()) != "" {
			tr.Proxy = s.proxyFunc()
		}
	}
	if !pool {
		// 「性能模式」关掉：不复用连接 —— 每次都新建连接，也不留空闲连接。
		tr.DisableKeepAlives = true
		tr.MaxIdleConns = 0
		tr.MaxIdleConnsPerHost = 0
	}
	return tr, func() { tr.CloseIdleConnections() }
}

// 重复重放的参数上限。取值理由：这些是**交互式**调试手段，不是压测工具 ——
// 次数给到 100、间隔给到 1 分钟已经远超正常使用；再往上放开只会让用户
// 一不小心把目标打挂、或者让界面长时间处于「还在发」的状态。
const (
	ReplayMaxCount    = 100
	replayMaxDelayMs  = 60_000
	replayMaxInterval = 60_000
)

func clampReplayCount(n int) int {
	if n < 1 {
		return 1
	}
	if n > ReplayMaxCount {
		return ReplayMaxCount
	}
	return n
}

func clampReplayMs(n int) int {
	if n < 0 {
		return 0
	}
	if n > replayMaxDelayMs {
		return replayMaxDelayMs
	}
	return n
}

// ReplayRepeated 同步重复重放：第 i 条与第 i+1 条之间等 intervalMs。
//
// 三条语义（与界面上的三个输入框一一对应）：
// - delayMs ：**第一条**发出之前的等待 —— 让用户点完「完成」还有时间切到别的窗口观察；
// - intervalMs ：相邻两条之间的等待；
// - count ：总条数。
//
// ⭐ 每条都走一次独立的 Replay：**各自 nextID、各自取全新的时间戳**，
// 只有请求内容（方法 / URL / 头 / 体）与原会话一致。这是本功能的语义核心 ——
// 否则列表里会出现一堆「id 相同、时间相同」的行，用户根本分不清先后与哪条是哪条。
func (s *Server) ReplayRepeated(spec ReplaySpec, count, delayMs, intervalMs int) ([]*Flow, error) {
	count = clampReplayCount(count)
	delayMs = clampReplayMs(delayMs)
	intervalMs = clampReplayMs(intervalMs)

	if delayMs > 0 {
		time.Sleep(time.Duration(delayMs) * time.Millisecond)
	}
	out := make([]*Flow, 0, count)
	for i := 0; i < count; i++ {
		if i > 0 && intervalMs > 0 {
			time.Sleep(time.Duration(intervalMs) * time.Millisecond)
		}
		f, err := s.Replay(spec)
		if err != nil && f == nil {
			// 连一条会话都没能生成（目标非法 / 在拦截名单里）：
			// 立刻返回，不要把同一个错误重复 N 次，也不要空转到天荒地老。
			return out, err
		}
		out = append(out, f)
	}
	return out, nil
}

// ReplayRepeatedAsync 异步重复重放：立刻返回「打算发多少条」，每条结果各自上屏。
//
// 为什么必须异步：count × interval 完全可能到分钟级（100 条 × 1 秒 = 100 秒）。
// 同步做会让这次 HTTP 请求一直挂着，界面转圈、浏览器还可能把它超时掐掉 ——
// 而实际上「已经发出去了几条」这个信息本来就能从列表里实时看到（每次 Replay 都会上屏）。
func (s *Server) ReplayRepeatedAsync(spec ReplaySpec, count, delayMs, intervalMs int) int {
	n := clampReplayCount(count)
	d, iv := clampReplayMs(delayMs), clampReplayMs(intervalMs)
	cp := spec
	go func() {
		if _, err := s.ReplayRepeated(cp, n, d, iv); err != nil {
			log.Printf("重复重放中止：%v", err)
		}
	}()
	return n
}

// publishReplay 上屏一条重放会话。
//
// 与其它路径共用 publish（因此自动获得 A16 的 body 体积护栏）；
// resp 仅在成功时为非 nil，用于多带一条「上游协议」信息。
func (s *Server) publishReplay(f *Flow, resp *http.Response) {
	if resp != nil && resp.Proto != "" {
		f.Protocol = protoLabel(resp.Proto)
	}
	s.publish(f)
}

// defaultPortForScheme 返回协议默认端口（仅用于把 ServerIP/ServerPort 填完整）。
func defaultPortForScheme(scheme string) int {
	if strings.EqualFold(scheme, "https") {
		return 443
	}
	return 80
}

// ReplayIDs 按会话 id 批量**原样**重放（界面多选后「重新发送」）。
//
// concurrency <= 1 表示串行；上限 ReplayMaxConcurrency。
// 结果按**输入顺序**返回，便于界面逐条汇报。
func (s *Server) ReplayIDs(ids []string, concurrency int) ReplayBatchResult {
	if concurrency < 1 {
		concurrency = 1
	}
	if concurrency > ReplayMaxConcurrency {
		concurrency = ReplayMaxConcurrency
	}

	out := ReplayBatchResult{Total: len(ids), Results: make([]ReplayResult, len(ids))}
	if len(ids) == 0 {
		return out
	}

	// 先按 id 取回完整会话（FlowByID 返回深拷贝）。取不到的在这里就定结果，
	// 不必进并发段 —— 也能让「会话已被挤出列表」这类情况给出明确原因。
	specs := make([]ReplaySpec, len(ids))
	for i, id := range ids {
		f := s.FlowByID(id)
		switch {
		case f == nil:
			out.Results[i] = ReplayResult{ID: id, Error: "会话已不在内核里（可能被新流量挤出或已清空）"}
		case f.IsWebSocket:
			// ws 会话重放要先做协议升级握手、再进入双向帧中继，与一次性地发/收不是一回事。
			// 明确拒绝，好过发出去拿个 101 然后被当普通响应处理成一条看不懂的会话。
			out.Results[i] = ReplayResult{ID: id, Error: "WebSocket 会话暂不支持重发"}
		case f.ReqTruncated && !s.HasFullRequestBody(f):
			// 请求体超过 maxBodyCapture 且**没有**可用的落盘全文：原样重发等于把
			// 残缺的体发出去，而且上游多半会当成一次合法请求处理 —— 这种静默出错必须挡住。
			//
			out.Results[i] = ReplayResult{ID: id, Error: "请求体超过捕获上限被截断，且没有可用的落盘全文，无法原样重发（可在详情面板用「编辑并重发」手动补全）"}
		case len(f.ReqHeaders) == 0 && f.URL == "":
			// 历史批次里只有摘要的会话会走到这里（没有头、没有 URL），重放出来是空请求。
			out.Results[i] = ReplayResult{ID: id, Error: "该会话的请求数据不完整（缺少 URL / 请求头），无法重发"}
		default:
			specs[i] = s.SpecFromFlowFull(f)
			out.Results[i] = ReplayResult{ID: id} // 占位，下面填结果
		}
	}

	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)
	var mu sync.Mutex
	for i := range ids {
		if out.Results[i].Error != "" {
			continue // 上面已经定论，无需发起
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			nf, err := s.Replay(specs[i])
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				out.Results[i].Error = err.Error()
				return
			}
			out.Results[i].FlowID = nf.ID
		}(i)
	}
	wg.Wait()

	for _, r := range out.Results {
		if r.Error != "" {
			out.Failed++
		} else {
			out.OK++
		}
	}
	return out
}
