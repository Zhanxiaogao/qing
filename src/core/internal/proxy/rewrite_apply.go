package proxy

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ---- 重写规则引擎 ----

// applyRequestRules 应用请求侧规则：网关 L7 → 重写。
//
// body 传 nil 表示**拿不到完整请求正文**（超出记录上限 / 未知长度的流式上传）。
// 这时网关仍然要判（它是流量控制，跟正文无关），但改写整个跳过 ——
// 与既有行为一致：正文不完整时请求侧规则本来就不跑（见调用点的 noteReqBodyRulesSkipped）。
//
// 返回 true 表示这条请求已被网关拦下，调用方应回 403 并停止转发
// （会话已就地更新成 403/被拦截并重新上屏，不必再另行入库）。
//
// 顺序刻意是「先网关、后重写」，理由见 gatewayL7Gate。
//
// ：网关判定已前移到 publishStarted **之前**（见各 handle* 里的
// gatewayL7Gate 调用），这里只剩重写。返回值保留是为了调用点少改一处，
// 恒为 false。
func (s *Server) applyRequestRules(f *Flow, req *http.Request, body *[]byte) bool {
	if (f != nil && f.Hidden) || body == nil {
		return false
	}
	// ：来源必须在任何规则匹配前定下来（AI 独立规则只看 AI 来源的请求）。
	s.ensureOrigin(f)

	// R3：先跑「重定向 → 替换请求 → 修改请求」三个阶段（见 rewrite_modes.go）。
	// 必须放在最前面：文档规定替换与修改要匹配**重定向之后的新 URL**（SPEC §18.1），
	// 所以重定向得先把 f.URL/Host 改掉，后两阶段才会按新地址重新匹配。
	// 跨协议共用这一个入口（h1 明文 / h1 解密后 / h2 三处调用点都在转发之前），
	// 因此重定向不需要在各条转发路径上各改一遍。
	s.rewriteRequestPhase(f, req, body)

	for _, r := range s.rulesForFlow(f) {
		// 下面这个 switch 只处理**旧版单目标规则**（Type 为空）。
		// 带 Type 的规则一律由上一步的三个阶段处理 —— 否则它们会走进 Target 分支、
		// 命中不存在的 case，却仍然打上"命中重写"的标记（标记了但没改，最难查）。
		if !r.Enabled || r.Kind != "request" || r.Type != "" || !ruleMatches(r, f) {
			continue
		}
		switch r.Target {
		case "header":
			applyHeaderRule(req.Header, r)
		case "body":
			*body = []byte(applyBodyRule(string(*body), r))
			f.ReqBody = string(*body)
			// 有原始字节副本时同步更新（仅 multipart 请求会存），
			// 否则重写后前端预览到的仍是改写前的图片，与实际发出的报文不一致。
			if f.ReqBodyBase64 != "" {
				f.ReqBodyBase64 = base64.StdEncoding.EncodeToString(*body)
			}
		case "url":
			if r.Op == "replace" && r.Value != "" {
				f.URL = strings.ReplaceAll(f.URL, r.URLPattern, r.Value)
				f.Path = r.Value
			}
		}
		f.markInterceptor("rewrite", r.ID, interceptorNameFallback(r.Name, r.Filter, r.URLPattern), HitDirRequest) // 命中重写规则
	}
	// ：命中 AI 独立规则时打标记（界面「AI规则」徽标）
	if !f.AIRuleHit && s.AIFeatureOn(AIFeatureRewrite) {
		for _, h := range f.InterceptorHits {
			if h.Kind == "rewrite" && s.isAIRewriteRuleID(h.ID) {
				f.AIRuleHit = true
				break
			}
		}
	}
	return false
}

// gwGateResult 是「请求阶段网关」的处置结果。
type gwGateResult int

const (
	// gwGatePass：不干预（含「绕行」—— 此时 f.Hidden 已置起，后续 publish 会跳过）
	gwGatePass gwGateResult = iota
	// gwGateBlocked：已拦下，调用方回 403 并结束（会话是否入库由 showInList 决定）
	gwGateBlocked
	// gwGateSuspended：已挂起并收尾，调用方直接结束，不要再写响应
	gwGateSuspended
)

// gatewayL7Gate 按**原始请求**判定并执行网关 L7。
//
// 为什么必须在重写之前判（已定板）：网关是流量控制 / 安全边界，按客户端实际
// 发起的请求判定；若放到重写之后，用户配的「屏蔽 /api/secret」会被一条重写规则
// 把 URL 改掉就绕过了 —— 安全语义会被调试功能削弱。
//
// （用户定板）三点变更：
// 1. 必须在 publishStarted **之前**调用 —— 屏蔽规则默认不记录到会话列表，
// 若先上屏再撤，用户会看到一行闪一下。
// 2. 「挂起（出）」不再 sleep 60 秒后给 403，而是**一直挂到客户端断开**：
// wait 由调用方给（ResponseWriter 路径等请求 context，裸连接路径 Peek 等 EOF）。
// 3. 命中信息写进 f.GatewayAction / f.GatewayRule，详情页能看到「命中哪条规则」。
//
// 返回 gwGateBlocked / gwGateSuspended 时调用方必须立即结束本请求。
func (s *Server) gatewayL7Gate(f *Flow, req *http.Request, wait func()) gwGateResult {
	if f == nil {
		return gwGatePass
	}
	// ：来源先定下来（AI 独立网关规则只看 AI 来源的请求）。
	s.ensureOrigin(f)
	// 此刻 101 还没发生，只能按 Upgrade 头预判 ws（与 GatewayL7Decision 的约定一致）
	isWS := req != nil && isWebSocketRequest(req.Header.Get)
	d := s.GatewayL7Decision(f, isWS)
	if !d.Hit {
		return gwGatePass
	}
	f.GatewayAction = d.Action
	f.GatewayRule = d.EntryName

	// 响应方向的行为（屏蔽（入）/ 挂起（入））：请求照常发出去，
	// 处置留到响应阶段执行（见 gatewayResponseAction / markGatewayInbound）。
	if d.BlockIn || d.SuspendIn {
		if d.BlockIn {
			f.gwInAction = GWBlockIn
		} else {
			f.gwInAction = GWSuspendIn
		}
		f.gwInRule = d.EntryName
		diagLog("GATEWAY-L7", "inbound host=%s entry=%q action=%s", f.Host, d.EntryName, d.Action)
		return gwGatePass
	}

	switch {
	case d.Block:
		diagLog("GATEWAY-L7", "block host=%s entry=%q", f.Host, d.EntryName)
		now := time.Now()
		f.StatusCode = http.StatusForbidden
		f.StatusText = http.StatusText(http.StatusForbidden)
		// 用 Error 而不是 Notes：Notes 的语义是「转发完好、只是记录/改写打了折扣」，
		// 而被拦是**没有转发**，属于失败 —— 用 Error 界面上才是红点，详情里也有原因。
		f.Error = "被拦截：命中网关屏蔽（L7）：" + d.EntryName
		f.Interceptors = []string{"gate"}
		f.ReqEndMs = now.UnixMilli()
		f.DurationMs = time.Since(f.Time).Milliseconds()
		if d.ShowInList {
			// 勾了「在列表显示匹配流量」才入库；否则整条会话对列表/SSE 都不存在
			s.publish(f)
		} else {
			f.Hidden = true
		}
		return gwGateBlocked

	case d.Suspend:
		// 「挂起（出）」= 不中断连接、也不发响应，一直挂到客户端自己放弃。
		diagLog("GATEWAY-L7", "suspend host=%s entry=%q", f.Host, d.EntryName)
		// 先上屏「进行中」：挂起不是屏蔽，用户要能看见「这条被挂住了」
		s.publishStarted(f)
		if wait != nil {
			wait()
		} else {
			time.Sleep(time.Duration(s.gwSuspendDuration()) * time.Second)
		}
		now := time.Now()
		f.StatusCode = http.StatusForbidden
		f.StatusText = http.StatusText(http.StatusForbidden)
		f.Error = "被拦截：命中网关挂起（L7）：" + d.EntryName
		f.Interceptors = []string{"gate"}
		f.ReqEndMs = now.UnixMilli()
		f.DurationMs = time.Since(f.Time).Milliseconds()
		f.Pending = false
		s.publish(f)
		return gwGateSuspended

	case d.Bypass:
		// 绕行：照常转发，但不上屏 —— publish / publishStarted 都尊重 f.Hidden
		// （proxy.go 的注释：只要 f.Hidden 一置起，这条会话在库里、在 SSE 里都不存在）。
		diagLog("GATEWAY-L7", "bypass host=%s entry=%q", f.Host, d.EntryName)
		f.Hidden = true
		return gwGatePass

	default:
		// 「仅允许」命中 = 明确放行、不干预
		return gwGatePass
	}
}

// gwRespAction 是「响应方向」网关行为的处置方式。
type gwRespAction int

const (
	gwRespNone gwRespAction = iota
	// gwRespBlockIn：屏蔽（入）—— 丢弃服务器返回的数据并断开连接
	gwRespBlockIn
	// gwRespSuspendIn：挂起（入）—— 不转发响应、保持连接直到客户端断开
	gwRespSuspendIn
)

// gatewayResponseAction 读取请求阶段存下的入向判定结果。
func (s *Server) gatewayResponseAction(f *Flow) gwRespAction {
	if f == nil {
		return gwRespNone
	}
	switch f.gwInAction {
	case GWBlockIn:
		return gwRespBlockIn
	case GWSuspendIn:
		return gwRespSuspendIn
	}
	return gwRespNone
}

// markGatewayInbound 把「响应被网关拦下」写进会话并入库。
//
// （用户定板）：屏蔽（入）记**服务器真实状态码** + Error 标记，
// 而不是笼统的 403 —— 请求确实发到了服务器、服务器也确实回了，只是客户端没收到；
// 排查时最想知道的是「服务器原本回了什么」，所以能安全整读时把响应体也留下。
func (s *Server) markGatewayInbound(f *Flow, resp *http.Response, act gwRespAction) {
	if f == nil {
		return
	}
	now := time.Now()
	label := "屏蔽（入）"
	if act == gwRespSuspendIn {
		label = "挂起（入）"
	}
	if resp != nil {
		f.StatusCode = resp.StatusCode
		f.StatusText = cleanStatusText(resp.StatusCode, resp.Status)
		f.RespHeaders = headersToSliceOrdered(resp.Header, headerOrderFromSlice(f.RespHeaders))
		f.RespContentType = resp.Header.Get("Content-Type")
		f.RespHeadersSize = headersByteSize(f.RespHeaders, resp.Proto+" "+resp.Status)
		// 屏蔽（入）：响应体已收下但不转发，能整读就留档（超过记录上限的不读，
		// 免得为一个「本来就要丢掉」的响应把内存吃掉）。
		if act == gwRespBlockIn && respAllowsBody(resp) &&
			resp.ContentLength >= 0 && resp.ContentLength <= s.maxBodyCapture {
			raw, trunc := readBodyCapped(resp.Body, s.maxBodyCapture)
			f.RespBody = decodeContent(raw, resp.Header.Get("Content-Encoding"))
			f.captureImageBody(resp.Header.Get("Content-Type"), resp.Header.Get("Content-Encoding"), raw)
			f.RespBodyKept = int64(len(raw))
			f.RespBodySize = len(raw)
			f.RespTruncated = trunc
		}
	}
	f.Error = "被拦截：命中网关" + label + "（L7）：" + f.gwInRule
	f.Interceptors = []string{"gate"}
	f.GatewayAction = f.gwInAction
	f.GatewayRule = f.gwInRule
	f.RespStartMs = now.UnixMilli()
	f.RespEndMs = now.UnixMilli()
	f.DurationMs = time.Since(f.Time).Milliseconds()
	f.Pending = false
	s.publish(f)
}

// gatewayInboundOnConn 处理裸连接路径（明文隧道 / MITM 解密后）的入向网关行为。
// 返回 true = 已处置，调用方必须立即结束本请求（连接已被我们关掉）。
func (s *Server) gatewayInboundOnConn(f *Flow, resp *http.Response, conn net.Conn, br *bufio.Reader) bool {
	act := s.gatewayResponseAction(f)
	if act == gwRespNone {
		return false
	}
	if act == gwRespSuspendIn {
		// 不读 body、不转发：让上游把 TCP 窗口填满 —— 这才是「挂起服务器发给客户端的数据」
		diagLog("GATEWAY-L7", "suspend-in host=%s entry=%q", f.Host, f.gwInRule)
		waitClientGone(br)
	} else {
		diagLog("GATEWAY-L7", "block-in host=%s entry=%q", f.Host, f.gwInRule)
	}
	s.markGatewayInbound(f, resp, act)
	_ = conn.Close()
	return true
}

// gatewayInboundOnWriter 处理 http.ResponseWriter 路径（明文 HTTP）的入向网关行为。
// 返回 true = 已处置（连接已被接管并关闭）。
func (s *Server) gatewayInboundOnWriter(f *Flow, resp *http.Response, w http.ResponseWriter) bool {
	act := s.gatewayResponseAction(f)
	if act == gwRespNone {
		return false
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		// 理论上 h1 一定支持 Hijack；不支持时退化为「记录 + 让 net/http 关连接」
		s.markGatewayInbound(f, resp, act)
		panic(http.ErrAbortHandler)
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		s.markGatewayInbound(f, resp, act)
		return true
	}
	if act == gwRespSuspendIn {
		diagLog("GATEWAY-L7", "suspend-in host=%s entry=%q", f.Host, f.gwInRule)
		waitClientGone(brw.Reader)
	} else {
		diagLog("GATEWAY-L7", "block-in host=%s entry=%q", f.Host, f.gwInRule)
	}
	s.markGatewayInbound(f, resp, act)
	_ = conn.Close()
	return true
}

// waitClientGone 阻塞到客户端断开（或发来新数据）为止。
//
// 用 Peek(1) 而不是 Read：客户端若已经流水线发了下一条请求，字节会留在缓冲区里，
// 不会被我们吃掉（裸连接路径后面还要继续读请求）。
func waitClientGone(br *bufio.Reader) {
	if br == nil {
		return
	}
	_, _ = br.Peek(1)
}

// applyResponseRules 应用响应重写规则（BUG-5：补齐缺失的响应侧实现）。
//
// 两类规则并存：
// - 旧版单目标规则（Type 为空）：按 Target 分派 header / body / status
// - 新版「替换响应」规则（Type == replaceResponse）：三部分各自独立处理
//
// body 允许传 nil —— 表示本次调用**不处理响应体**（流式转发分支只改状态码/头，
// 不需要把 body 读进内存）。此时 body 类规则会被跳过，不会 panic。
//
// 调用后由调用方负责重新计算 Content-Length（body 可能变长/变短）。
func (s *Server) applyResponseRules(f *Flow, resp *http.Response, body *[]byte) {
	if f != nil && f.Hidden {
		return
	}
	// ：来源先定下来（响应侧的 AI 独立规则同样只看 AI 来源）。
	s.ensureOrigin(f)
	// R3：修改响应独立成一步（它和替换响应是两种不同语义，且修改类不碰状态码）。
	s.rewriteResponsePhase(f, resp, body)

	for _, r := range s.rulesForFlow(f) {
		if !r.Enabled || r.Kind != "response" || !ruleMatches(r, f) {
			continue
		}
		if r.Type == typeReplaceResponse {
			applyReplaceResponse(f, resp, body, r)
			f.markInterceptor("rewrite", r.ID, interceptorNameFallback(r.Name, r.Filter, r.URLPattern), HitDirResponse)
			continue
		}
		if r.Type != "" {
			continue // 带 Type 的其它类型由 rewriteResponsePhase 处理
		}
		switch r.Target {
		case "header":
			applyHeaderRule(resp.Header, r)
		case "body":
			if body == nil {
				continue // 未整读 body：该部分无法应用（调用方已按 hasResponseBodyRule 决定）
			}
			nb := applyBodyRule(string(*body), r)
			*body = []byte(nb)
			f.RespBody = nb
		case "status":
			if r.Op == "set" || r.Op == "replace" {
				if code, err := strconv.Atoi(strings.TrimSpace(r.Value)); err == nil && code >= 100 && code <= 599 {
					resp.StatusCode = code
					resp.Status = fmt.Sprintf("%d %s", code, http.StatusText(code))
					f.StatusCode = code
					f.StatusText = cleanStatusText(code, resp.Status)
				}
			}
		}
		f.markInterceptor("rewrite", r.ID, interceptorNameFallback(r.Name, r.Filter, r.URLPattern), HitDirResponse) // 命中重写规则
	}
	// 规则可能改了头：同步回 Flow 用于详情展示
	f.RespHeaders = headersToSliceOrdered(resp.Header, headerOrderFromSlice(f.RespHeaders))
	// ：响应侧命中 AI 独立规则时同样打标记
	if !f.AIRuleHit && s.AIFeatureOn(AIFeatureRewrite) {
		for _, h := range f.InterceptorHits {
			if h.Kind == "rewrite" && s.isAIRewriteRuleID(h.ID) {
				f.AIRuleHit = true
				break
			}
		}
	}
}

// 重写类型标识。Type 为空 = 旧版单目标规则（历史配置，保持原语义）。
const (
	typeReplaceResponse = "replaceResponse" // 替换响应（当前唯一已实现类型）
)

// applyReplaceResponse 应用「替换响应」规则：响应行 / 响应头 / 响应体三部分各自独立，
// 字段为空即表示该部分不参与替换（对应编辑器页签上的状态点）。
//
// 见 SPEC/ref §7
// - 响应行：直接替换状态码，仅接受 100~599，非法值忽略
// - 响应头：**整体替换** —— 原响应头全部丢弃，只保留预设行（详见下方说明）
// - 响应体：整体替换（无需查找旧内容）
//
// 从预设里过滤掉，由调用方按实际 body 长度写回 —— 否则长度与报文不符会读挂/截断。
// `Content-Encoding`，客户端会拿不到正确的类型/编码信息，可能解析失败 —— 这是
// 「整体替换」的固有代价，UI 上已在「响应头列表」下方提示。
//
// body 为 nil 表示调用方未整读响应体（流式转发分支），此时跳过响应体部分。
func applyReplaceResponse(f *Flow, resp *http.Response, body *[]byte, r *Rule) {
	// 三部分各自的启用开关（新建规则默认全部未启用，编辑器里点「启用」才参与替换）
	statusOn := rulePartOn(r.StatusOn, r.StatusValue)
	headersOn := rulePartOn(r.HeadersOn, r.HeadersValue)
	bodyOn := rulePartOn(r.BodyOn, r.BodyValue)

	// 响应行：状态码
	if statusOn {
		if v := strings.TrimSpace(r.StatusValue); v != "" {
			if code, err := strconv.Atoi(v); err == nil && code >= 100 && code <= 599 {
				resp.StatusCode = code
				resp.Status = fmt.Sprintf("%d %s", code, http.StatusText(code))
				f.StatusCode = code
				f.StatusText = cleanStatusText(code, resp.Status)
			}
		}
	}

	// 只保留下面预设的这几条）。
	//
	// 注意这里**没有**「内容为空就跳过」的判断：启用响应头但内容留空，
	// 含义就是「把全部响应头删掉」，这是整体替换语义下合法且有用的用法。
	//
	// 「Regardless of whether there is a preset Content-Length, the final Content-Length
	// value will be automatically recalculated」，所以这里把它过滤掉，由调用方按实际 body
	// 长度重算 —— 否则长度与报文不符，客户端会读挂或截断。
	if headersOn {
		nh := make(http.Header, 8)
		for _, line := range strings.Split(r.HeadersValue, "\n") {
			line = strings.TrimRight(line, "\r")
			if strings.TrimSpace(line) == "" {
				continue
			}
			name, val, ok := strings.Cut(line, ":")
			name = strings.TrimSpace(name)
			if !ok || name == "" {
				continue // 非法行（缺冒号）忽略，不让单行错误影响整条规则
			}
			if strings.EqualFold(name, "Content-Length") {
				continue // 见上：交给调用方按实际长度重算
			}
			nh.Add(name, strings.TrimSpace(val))
		}
		// 原地清空再写入：保留 resp.Header 的对象身份（别处可能持有引用）
		for k := range resp.Header {
			delete(resp.Header, k)
		}
		for k, vs := range nh {
			for _, v := range vs {
				resp.Header.Add(k, v)
			}
		}
	}

	// 响应体：整体替换（启用但内容为空 = 置空响应体）
	//
	// BodyType=dynamic 时，BodyValue 是 JSON 模板，占位符从本次请求取值；
	// BodyType=file 时，BodyValue 是本地文件路径，读取文件真实字节（缺失或超限时跳过替换并记备注）。
	if bodyOn && body != nil {
		switch normBodyType(r.BodyType) {
		case bodyTypeEmpty:
			*body = nil
			f.RespBody = ""
		case bodyTypeFile:
			raw, err := readRewriteBodyFile(r.BodyValue)
			if err != nil {
				f.AddNote("文件替换响应体未应用：" + err.Error())
			} else {
				*body = raw
				f.RespBody = string(raw)
			}
		case bodyTypeDynamic:
			out, err := renderDynamicResponse(r.BodyValue, f)
			if err != nil {
				f.AddNote("动态响应未应用：" + err.Error())
			} else {
				*body = []byte(out)
				f.RespBody = out
			}
		default:
			*body = []byte(r.BodyValue)
			f.RespBody = r.BodyValue
		}
	}
}

const (
	maxRewriteBodyFileBytes  = 16 << 20 // 与重写文件上传接口一致的 16 MiB 上限
	rewriteBodyFileCacheSize = 32
)

type rewriteFileCacheEntry struct {
	size    int64
	modTime time.Time
	data    []byte
}

var (
	rewriteFileCacheMu sync.Mutex
	rewriteFileCache   = make(map[string]rewriteFileCacheEntry)
)

// readRewriteBodyFile 读取 bodyType=file 重写规则指向的本地文件真实字节。
// 带按 (size, modTime) 校验的轻量缓存，高频命中同一规则时不反复读盘，文件变更可即时生效。
func readRewriteBodyFile(rawPath string) ([]byte, error) {
	path := strings.TrimSpace(rawPath)
	if path == "" {
		return nil, errors.New("文件路径为空")
	}
	fi, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("无法访问文件(%s): %w", path, err)
	}
	if fi.IsDir() {
		return nil, fmt.Errorf("目标路径是目录而非文件(%s)", path)
	}
	if fi.Size() > maxRewriteBodyFileBytes {
		return nil, fmt.Errorf("文件体积超过 %d MiB 上限", maxRewriteBodyFileBytes>>20)
	}
	rewriteFileCacheMu.Lock()
	if ent, ok := rewriteFileCache[path]; ok && ent.size == fi.Size() && ent.modTime.Equal(fi.ModTime()) {
		out := append([]byte(nil), ent.data...)
		rewriteFileCacheMu.Unlock()
		return out, nil
	}
	rewriteFileCacheMu.Unlock()

	fp, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败(%s): %w", path, err)
	}
	defer fp.Close()
	data, err := io.ReadAll(io.LimitReader(fp, maxRewriteBodyFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取文件失败(%s): %w", path, err)
	}
	if int64(len(data)) > maxRewriteBodyFileBytes {
		return nil, fmt.Errorf("文件体积超过 %d MiB 上限", maxRewriteBodyFileBytes>>20)
	}
	rewriteFileCacheMu.Lock()
	if len(rewriteFileCache) >= rewriteBodyFileCacheSize {
		clear(rewriteFileCache)
	}
	rewriteFileCache[path] = rewriteFileCacheEntry{
		size:    fi.Size(),
		modTime: fi.ModTime(),
		data:    append([]byte(nil), data...),
	}
	rewriteFileCacheMu.Unlock()
	return data, nil
}

// rulePartOn 解析「替换响应」规则里某一部分的启用状态。
//
// 显式标志优先；老数据（#115/#116 建的规则）没有标志时，退回
// 「内容非空即视为启用」的旧语义 —— 否则升级后老规则会把响应头/响应体误清空。
func rulePartOn(flag *bool, value string) bool {
	if flag != nil {
		return *flag
	}
	return strings.TrimSpace(value) != ""
}

// hasResponseBodyRule 判断是否有「命中当前请求、且需要读取响应体」的响应规则。
// 用于决定是否整读响应体（未命中时保持流式转发，不牺牲大文件吞吐）。
//
// 两类都要算：
// - 旧版单目标规则：Target == "body"
// - 新版替换响应规则：启用了「响应体」部分（含启用但内容为空 = 置空响应体的情况）
func hasResponseBodyRule(rules []*Rule, f *Flow) bool {
	for _, r := range rules {
		if !r.Enabled || r.Kind != "response" || !ruleMatches(r, f) {
			continue
		}
		if r.Type == typeReplaceResponse {
			if rulePartOn(r.BodyOn, r.BodyValue) {
				return true
			}
			continue
		}
		if r.Type == typeModifyResponse {
			if modScopeOn(r.BodyOn, r.Mods, modScopeBody) && hasBodyOp(r.Mods) {
				return true
			}
			continue
		}
		if r.Type != "" {
			continue
		}
		if r.Target == "body" {
			return true
		}
	}
	return false
}

// hasResponseRule 判断是否有任意「命中当前请求」的响应规则（改状态码 / 头 / 体都算）。
//
// 原实现只有 hasResponseBodyRule 一个门控，导致**只改状态码或响应头的规则完全不生效**：
// 那种规则不需要读 body，于是走「流式转发」分支，而 applyResponseRules 只被写在整读分支里。
// 现在流式分支也会先调用一次 applyResponseRules（body 传 nil），保证头部/状态码改动生效。
func hasResponseRule(rules []*Rule, f *Flow) bool {
	for _, r := range rules {
		if r.Enabled && r.Kind == "response" && ruleMatches(r, f) {
			return true
		}
	}
	return false
}

// requestBodyChanged 判断请求体在重写后是否与原始长度不一致（用于决定响应侧长度策略）。
func requestBodyChanged(f *Flow, body []byte) bool {
	return len(body) != f.ReqBodySize
}

// addInterceptor 追加一个拦截器标记（去重），用于列表「拦截器」列展示图标。
func (f *Flow) addInterceptor(name string) {
	for _, x := range f.Interceptors {
		if x == name {
			return
		}
	}
	f.Interceptors = append(f.Interceptors, name)
}

// ruleMatches 判断重写规则是否命中该流。
//
// 阶段由 r.Kind 决定（request → 请求阶段 / response → 响应阶段），
// 这样 `~s`（状态码）与响应头条件在响应规则里才会按预期成立。
func ruleMatches(r *Rule, f *Flow) bool {
	if r == nil {
		return false
	}
	return matchFlowFilterOrPattern(r.Filter, r.Method, r.URLPattern, r.MatchType, r.WildcardEnabled, f, phaseOfRuleKind(r.Kind))
}

// patternMatches 是重写规则与断点共用的「方法 + URL」匹配逻辑。
//
// 抽出来是为了两处行为严格一致：断点的新建对话框和重写规则的编辑器长得一样、
// 用户对「匹配条件」的预期也一样，如果各写一份，迟早出现「同一条 pattern
// 在重写里命中、在断点里不命中」这种没法解释的差异。
func patternMatches(method, pattern, matchType string, wildcardEnabled *bool, f *Flow) bool {
	// 方法约束：空 = 任意（见 Rule.Method 的说明）。
	// 修：**"ANY" / "*" 也当任意** —— 断点界面的方法下拉写的就是字面量 "ANY"
	// （BP_METHODS[0]），而旧实现拿它去和真实方法做相等比较 ⇒ 「从界面建出来的断点规则
	// 永远不可能命中」（用户报的「能开但不生效、不弹命中窗」就是这么来的）。
	// 重写界面写的是空串，所以只有断点这半边坏；现在两边的约定统一，且**已存成 ANY 的
	// 老规则立刻开始生效**。
	if m := strings.TrimSpace(method); m != "" && m != "*" && !strings.EqualFold(m, "any") {
		if !strings.EqualFold(m, f.Method) {
			return false
		}
	}
	if pattern == "" {
		return true
	}
	wildcard := wildcardEnabled == nil || *wildcardEnabled
	if wildcard && strings.ContainsAny(pattern, "*?") {
		if wildcardMatch(pattern, f.URL) {
			return true
		}
		// （用户反馈「断点能开但不生效」）：**URL 带查询串时不该打败路径式通配规则**。
		// 规则为 `*/v2/config/app/getConfigs` 而真实请求是 `.../getConfigs?ver=2` 时，
		// 永不命中（界面里看着"配了却没用"，正是用户报的现象）。
		// 现在：先按整串比（用户在 pattern 里显式写了查询串时命中这条），再去掉查询串 / fragment 比一次。
		return wildcardMatch(pattern, urlWithoutQuery(f.URL))
	}
	switch matchType {
	case "host":
		return strings.Contains(f.Host, pattern)
	case "url":
		return strings.Contains(f.URL, pattern)
	default: // any / 兼容旧数据：子串匹配
		return strings.Contains(f.URL, pattern)
	}
}

// urlWithoutQuery 去掉 URL 的查询串与 fragment（通配匹配的兜底比较用）。
func urlWithoutQuery(u string) string {
	if i := strings.IndexAny(u, "?#"); i >= 0 {
		return u[:i]
	}
	return u
}

// wildcardMatch 逐字符通配匹配：* 匹配任意长度，? 匹配单个字符。
// 采用迭代回溯实现，避免正则编译开销（规则可能较多）。
func wildcardMatch(pattern, s string) bool {
	px, sx := 0, 0
	nextPx, nextSx := -1, 0
	for sx < len(s) {
		if px < len(pattern) && (pattern[px] == '?' || pattern[px] == s[sx]) {
			px++
			sx++
		} else if px < len(pattern) && pattern[px] == '*' {
			nextPx = px
			nextSx = sx + 1
			px++
		} else if nextPx != -1 {
			px = nextPx + 1
			sx = nextSx
			nextSx++
		} else {
			return false
		}
	}
	for px < len(pattern) && pattern[px] == '*' {
		px++
	}
	return px == len(pattern)
}

func applyHeaderRule(h http.Header, r *Rule) {
	if r.HeaderName == "" {
		return
	}
	switch r.Op {
	case "remove":
		h.Del(r.HeaderName)
	default: // set / replace
		h.Set(r.HeaderName, r.Value)
	}
}

// applyBodyRule 按规则重写正文文本。
//
// - Op=replace 且给了 BodyMatch：把正文中所有 BodyMatch 替换为 BodyReplace
// - Op=replace/set 且未给 BodyMatch：整体覆盖为 BodyReplace（回退到 Value）
// - 兼容旧字段：BodyReplace 为空时回退使用 Value
func applyBodyRule(body string, r *Rule) string {
	newText := r.BodyReplace
	if newText == "" {
		newText = r.Value
	}
	if r.Op == "replace" && r.BodyMatch != "" {
		return strings.ReplaceAll(body, r.BodyMatch, newText)
	}
	// 整体覆盖（set 语义）
	return newText
}

// ---- 辅助 ----

// splitHostPort 把 "1.2.3.4:5678" 拆成 IP 与端口，失败时返回空/0。
func splitHostPort(addr string) (string, int) {
	h, p, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, 0
	}
	n, _ := strconv.Atoi(p)
	return h, n
}

// normalizeHostPort 给缺少端口的 host 补上默认端口。
func normalizeHostPort(host string, defPort int) string {
	if host == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	return host + ":" + strconv.Itoa(defPort)
}

// setServerAddr 记录会话的「服务器地址」。
//
// （用户定板）：ServerIP **只接受 IP 字面量**，域名一律留空。
//
// 早先这里直接写 host，于是所有「还没拿到真实上游 IP 就结束」的会话
// （DNS 解析失败 502、dial 超时、请求体读失败…）在列表「服务器IP」列显示成**域名** ——
// 一个兜底值冒充了 IP，既误导人，又让「按服务器 IP 过滤/导出」失真。
// 真实 IP 由 fetchTrace 在 RoundTrip 之后回填（见 fetchTrace.apply），拿不到就显示 "-"。
// 端口不受影响（端口与域名/IP 无关，仍然照常记录）。
func setServerAddr(f *Flow, host string, defPort int) {
	if f == nil {
		return
	}
	sh, sp := splitHostPort(normalizeHostPort(host, defPort))
	f.ServerPort = sp
	if ip := net.ParseIP(strings.Trim(sh, "[]")); ip != nil {
		f.ServerIP = ip.String()
	}
}

// ---- 出站请求的 httptrace 组件（真实服务器 IP + 1xx 早期提示）----
//
// 把 h1 MITM 里那段 httptrace 抽成组件，四条抓包路径 + 重发统一下挂，
// 修掉「只有 h1 MITM 装了 trace、其它路径把域名当服务器 IP 显示」。
//
// （B2-4）在同一个组件上补了 1xx 中间响应的采集，理由是同一条：**只有挂了 trace 才看得到**。
// net/http 的 Transport 默认把 1xx 丢掉、只把最终响应交给调用方，不注册 Got1xxResponse 回调
// 就永远拿不到 103 —— 这就是「早期提示」页签此前只能恒空的根因。
//
// 采集口径：**只收 103**（earlyHintCode）。
//
// · 100 Continue 是传输层握手细节，而且本内核自己也会给客户端生成 100（answerExpectContinue），
// 收进来只会让「早期提示」页签冒出用户看不懂的行；
//
// 见 SPEC/ref §7
//
// 将来要放宽，只需改 earlyHintCode 这一处判断。
//
// ⚠ 我们**只记录、不向客户端转发** 1xx（RFC 9110 §15.2 说代理"应当"转发）：
// Go 的 h2 ResponseWriter 根本不支持写 1xx，转发会退化成「只有 h1 客户端腿才有」的不对称行为；
// 本页签的目标是让用户**看得见**，转发是另一件事（已记进偏离表）。
type fetchTrace struct {
	ip atomic.Value // string

	// hints 是收到的 103（按到达顺序）。
	// Got1xxResponse 由 Transport 内部触发 —— 未必跑在调用方的 goroutine 上
	// （h2 有它自己的读循环），所以写入要加锁；读取统一在 RoundTrip 返回之后（见 apply）。
	hintMu sync.Mutex
	hints  []EarlyHint
}
