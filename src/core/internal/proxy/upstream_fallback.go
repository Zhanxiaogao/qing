package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 二级代理健康状态枚举（与前端顶栏纸飞机四态图标一一对应）。
const (
	UpstreamStateDisabled = "disabled" // 灰：未启用或未配置地址
	UpstreamStateOK       = "ok"       // 绿：已启用且正常
	UpstreamStateDegraded = "degraded" // 橙黄：不可达，已自动降级直连（冷却探活中）
	UpstreamStateFailed   = "failed"   // 红：不可达且关闭了回退直连（严格模式失败）
)

const (
	defaultUpstreamDialTimeout = 2 * time.Second
	defaultUpstreamCooldown    = 15 * time.Second
)

// UpstreamStatus 描述二级代理当前的运行时状态（供 /api/upstream/status 与顶栏图标消费）。
type UpstreamStatus struct {
	Enabled        bool   `json:"enabled"`
	URL            string `json:"url"`
	State          string `json:"state"`
	FallbackDirect bool   `json:"fallbackDirect"`
	BypassLocal    bool   `json:"bypassLocal"`
	LastError      string `json:"lastError,omitempty"`
	FailedAtMs     int64  `json:"failedAtMs,omitempty"`
	NextProbeAtMs  int64  `json:"nextProbeAtMs,omitempty"`
	FallbackCount  int64  `json:"fallbackCount"`
	DialTimeoutMs  int64  `json:"dialTimeoutMs"`
	CooldownMs     int64  `json:"cooldownMs"`
}

// upstreamHealth 管理二级代理的轻量熔断与自动恢复状态。
type upstreamHealth struct {
	mu            sync.Mutex
	degraded      bool
	failed        bool
	lastErr       string
	failedAt      time.Time
	nextProbeAt   time.Time
	probing       bool
	fallbackCount int64
	dialTimeout   time.Duration
	cooldown      time.Duration
	// gen 每次配置切换/手动重置时递增，避免旧的异步探活结果覆盖新配置状态。
	gen uint64
}

func newUpstreamHealth() *upstreamHealth {
	return &upstreamHealth{
		dialTimeout: defaultUpstreamDialTimeout,
		cooldown:    defaultUpstreamCooldown,
	}
}

func (h *upstreamHealth) ensureInit() {
	if h.dialTimeout <= 0 {
		h.dialTimeout = defaultUpstreamDialTimeout
	}
	if h.cooldown <= 0 {
		h.cooldown = defaultUpstreamCooldown
	}
}

func (s *Server) ensureUpstreamHealth() *upstreamHealth {
	if s.upHealth == nil {
		s.upHealth = newUpstreamHealth()
	}
	return s.upHealth
}

// SetUpstreamProxyEnabled 设置二级代理独立总开关（关闭时不清空已配置的 URL）。
func (s *Server) SetUpstreamProxyEnabled(on bool) {
	prev := s.upstreamEnabled.Swap(on)
	if prev != on {
		s.ResetUpstreamHealth()
		s.closeIdleUpstreams()
	}
}

// UpstreamProxyEnabled 返回二级代理总开关状态（默认 true，保持历史兼容）。
func (s *Server) UpstreamProxyEnabled() bool {
	return s.upstreamEnabled.Load()
}

// SetUpstreamFallbackDirect 设置二级代理不可达时是否自动回退直连。
func (s *Server) SetUpstreamFallbackDirect(on bool) {
	prev := s.upstreamFallback.Swap(on)
	if prev != on {
		// 切换模式时若正处于异常态，即时刷新状态归属（failed <-> degraded）
		h := s.ensureUpstreamHealth()
		h.mu.Lock()
		if h.degraded || h.failed {
			h.degraded = on
			h.failed = !on
			if on && h.nextProbeAt.IsZero() {
				h.ensureInit()
				h.nextProbeAt = time.Now().Add(h.cooldown)
			}
		}
		h.mu.Unlock()
	}
}

// UpstreamFallbackDirect 返回是否开启「不可达时自动回退直连」。
func (s *Server) UpstreamFallbackDirect() bool {
	return s.upstreamFallback.Load()
}

// SetUpstreamBypassLocal 设置是否默认绕行本地回环地址（localhost / 127.0.0.1 / ::1）。
func (s *Server) SetUpstreamBypassLocal(on bool) {
	prev := s.upstreamBypassLocal.Swap(on)
	if prev != on {
		s.closeIdleUpstreams()
	}
}

// UpstreamBypassLocal 返回是否默认绕行本地回环地址。
func (s *Server) UpstreamBypassLocal() bool {
	return s.upstreamBypassLocal.Load()
}

// SetUpstreamFallbackTiming 调整二级代理拨号超时与熔断冷却时间（<=0 使用默认值）。
func (s *Server) SetUpstreamFallbackTiming(dialTimeout, cooldown time.Duration) {
	h := s.ensureUpstreamHealth()
	h.mu.Lock()
	defer h.mu.Unlock()
	if dialTimeout > 0 {
		h.dialTimeout = dialTimeout
	} else {
		h.dialTimeout = defaultUpstreamDialTimeout
	}
	if cooldown > 0 {
		h.cooldown = cooldown
	} else {
		h.cooldown = defaultUpstreamCooldown
	}
}

func (s *Server) upstreamDialTimeout() time.Duration {
	h := s.ensureUpstreamHealth()
	h.mu.Lock()
	h.ensureInit()
	d := h.dialTimeout
	h.mu.Unlock()
	return d
}

// ResetUpstreamHealth 清除熔断/错误状态，让下一次请求立刻重新尝试二级代理。
func (s *Server) ResetUpstreamHealth() {
	h := s.ensureUpstreamHealth()
	h.mu.Lock()
	h.gen++
	h.degraded = false
	h.failed = false
	h.lastErr = ""
	h.failedAt = time.Time{}
	h.nextProbeAt = time.Time{}
	h.probing = false
	h.fallbackCount = 0
	h.mu.Unlock()
}

// UpstreamStatus 返回二级代理实时状态快照。
func (s *Server) UpstreamStatus() UpstreamStatus {
	raw := strings.TrimSpace(s.UpstreamProxy())
	enabled := s.UpstreamProxyEnabled() && raw != ""
	fb := s.UpstreamFallbackDirect()
	bypassLocal := s.UpstreamBypassLocal()

	h := s.ensureUpstreamHealth()
	h.mu.Lock()
	h.ensureInit()
	degraded := h.degraded
	failed := h.failed
	lastErr := h.lastErr
	failedAt := h.failedAt
	nextProbeAt := h.nextProbeAt
	fbCount := h.fallbackCount
	dialMs := h.dialTimeout.Milliseconds()
	coolMs := h.cooldown.Milliseconds()
	h.mu.Unlock()

	st := UpstreamStateDisabled
	if enabled {
		switch {
		case degraded && fb:
			st = UpstreamStateDegraded
		case failed || (degraded && !fb):
			st = UpstreamStateFailed
		default:
			st = UpstreamStateOK
		}
	}
	out := UpstreamStatus{
		Enabled:        enabled,
		URL:            raw,
		State:          st,
		FallbackDirect: fb,
		BypassLocal:    bypassLocal,
		LastError:      lastErr,
		FallbackCount:  fbCount,
		DialTimeoutMs:  dialMs,
		CooldownMs:     coolMs,
	}
	if !failedAt.IsZero() && enabled && (degraded || failed) {
		out.FailedAtMs = failedAt.UnixMilli()
	}
	if !nextProbeAt.IsZero() && enabled && degraded && fb {
		out.NextProbeAtMs = nextProbeAt.UnixMilli()
	}
	return out
}

func (s *Server) markUpstreamHealthy() {
	h := s.ensureUpstreamHealth()
	h.mu.Lock()
	if h.degraded || h.failed || h.lastErr != "" {
		h.degraded = false
		h.failed = false
		h.lastErr = ""
		h.failedAt = time.Time{}
		h.nextProbeAt = time.Time{}
		h.probing = false
		h.fallbackCount = 0
	}
	h.mu.Unlock()
}

func (s *Server) markUpstreamFailure(err error) {
	if err == nil {
		return
	}
	fb := s.UpstreamFallbackDirect()
	msg := shortUpstreamErr(err)
	now := time.Now()

	h := s.ensureUpstreamHealth()
	h.mu.Lock()
	h.ensureInit()
	wasDegraded := h.degraded
	h.lastErr = msg
	if h.failedAt.IsZero() {
		h.failedAt = now
	}
	if fb {
		h.degraded = true
		h.failed = false
		h.nextProbeAt = now.Add(h.cooldown)
		h.fallbackCount++
	} else {
		h.degraded = false
		h.failed = true
		h.nextProbeAt = time.Time{}
	}
	h.mu.Unlock()

	if fb && !wasDegraded {
		LogEvent("UPSTREAM", "二级代理不可达（%s），已自动降级为直连，将在 %s 后自动探活恢复", msg, h.cooldown)
	}
}

// isLocalUpstreamTarget 判断目标主机是否属于本地回环地址（用于「本地回环绕行二级代理」开关）。
func isLocalUpstreamTarget(host string) bool {
	h := strings.TrimSpace(host)
	if h == "" {
		return false
	}
	if sh, _, err := net.SplitHostPort(h); err == nil {
		h = sh
	}
	h = strings.Trim(strings.ToLower(strings.TrimSpace(h)), "[]")
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || h == "127.0.0.1" || h == "::1" || h == "0.0.0.0" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

// checkUpstreamSelfLoop 防止把二级代理配置成 qing 自身监听的地址/端口，避免代理死循环。
func checkUpstreamSelfLoop(u *url.URL, selfAddr string) error {
	if u == nil {
		return nil
	}
	selfAddr = strings.TrimSpace(selfAddr)
	if selfAddr == "" {
		return nil
	}
	selfHost, selfPortStr, err := net.SplitHostPort(selfAddr)
	if err != nil {
		return nil
	}
	selfPort, err := strconv.Atoi(selfPortStr)
	if err != nil || selfPort <= 0 {
		return nil
	}
	defPort := 80
	switch strings.ToLower(u.Scheme) {
	case "https":
		defPort = 443
	case "socks5", "socks5h":
		defPort = 1080
	}
	upAddr := proxyAddrWithDefault(u, defPort)
	upHost, upPortStr, err := net.SplitHostPort(upAddr)
	if err != nil {
		return nil
	}
	upPort, err := strconv.Atoi(upPortStr)
	if err != nil || upPort != selfPort {
		return nil
	}

	upHost = strings.Trim(strings.ToLower(upHost), "[]")
	selfHost = strings.Trim(strings.ToLower(selfHost), "[]")
	isSelfHost := false
	if upHost == selfHost || isLocalUpstreamTarget(upHost) {
		isSelfHost = true
	} else if selfHost == "" || selfHost == "0.0.0.0" || selfHost == "::" {
		// 监听通配地址时，检查上游是否指向本机任意网卡 IP
		if upIP := net.ParseIP(upHost); upIP != nil {
			if addrs, aerr := net.InterfaceAddrs(); aerr == nil {
				for _, a := range addrs {
					if ipNet, ok := a.(*net.IPNet); ok && ipNet.IP != nil && ipNet.IP.Equal(upIP) {
						isSelfHost = true
						break
					}
				}
			}
		}
	}
	if isSelfHost {
		return fmt.Errorf("二级代理不能指向本工具自身监听端口（%s），否则会造成代理死循环", upAddr)
	}
	return nil
}

// shouldRouteViaUpstream 统一决定某次出站目标是否应走二级代理。
//
// 返回值：
// - pu != nil：本次应当走该二级代理
// - degradedDirect == true：本应走二级代理，但因熔断冷却中已自动降级直连（0ms 无阻塞）
func (s *Server) shouldRouteViaUpstream(ctx context.Context, targetHost string) (pu *url.URL, degradedDirect bool) {
	if skipUpstreamFrom(ctx) {
		return nil, false
	}
	if !s.UpstreamProxyEnabled() {
		return nil, false
	}
	raw := strings.TrimSpace(s.UpstreamProxy())
	if raw == "" {
		return nil, false
	}
	if s.UpstreamBypassLocal() && isLocalUpstreamTarget(targetHost) {
		return nil, false
	}
	if !s.upstreamWanted(targetHost) {
		return nil, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, false
	}

	// 若处于熔断降级中，直接走直连，冷却到期后单飞异步探活恢复。
	if s.UpstreamFallbackDirect() {
		h := s.ensureUpstreamHealth()
		now := time.Now()
		needProbe := false
		var gen uint64

		h.mu.Lock()
		h.ensureInit()
		if h.degraded {
			h.fallbackCount++
			if !h.probing && !now.Before(h.nextProbeAt) {
				h.probing = true
				needProbe = true
				gen = h.gen
			}
			h.mu.Unlock()
			if needProbe {
				go s.probeUpstreamRecovery(raw, gen)
			}
			return nil, true
		}
		h.mu.Unlock()
	}

	return u, false
}

// probeUpstreamRecovery 冷却期满后的单飞异步探活：成功即恢复二级代理，失败则顺延下一个冷却窗口。
func (s *Server) probeUpstreamRecovery(rawURL string, gen uint64) {
	timeout := s.upstreamDialTimeout()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	res := TestUpstreamProxy(ctx, rawURL, s.Addr)

	h := s.ensureUpstreamHealth()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.gen != gen {
		// 期间配置已切换或被手动重置，丢弃旧探活结果
		return
	}
	h.probing = false
	if res.OK {
		h.degraded = false
		h.failed = false
		h.lastErr = ""
		h.failedAt = time.Time{}
		h.nextProbeAt = time.Time{}
		h.fallbackCount = 0
		LogEvent("UPSTREAM", "二级代理（%s）探活已恢复（%dms），自动切回二级代理", rawURL, res.LatencyMs)
	} else {
		h.ensureInit()
		h.lastErr = res.Error
		h.nextProbeAt = time.Now().Add(h.cooldown)
	}
}

// RetryUpstreamNow 立即清除冷却并执行一次同步探活（供前端「立即重连」按钮调用）。
func (s *Server) RetryUpstreamNow(ctx context.Context) UpstreamTestResult {
	raw := strings.TrimSpace(s.UpstreamProxy())
	if raw == "" {
		return UpstreamTestResult{OK: false, Error: "未配置二级代理地址"}
	}
	res := TestUpstreamProxy(ctx, raw, s.Addr)
	if res.OK {
		s.markUpstreamHealthy()
	} else {
		s.markUpstreamFailure(errors.New(res.Error))
	}
	return res
}

// ---------------------------------------------------------------------------
// Transport 请求级上下文与无损回退直连包装
// ---------------------------------------------------------------------------

type skipUpstreamCtxKey struct{}
type upstreamAttemptCtxKey struct{}

// upstreamAttempt 挂载在单次 RoundTrip 的 context 上，用于在 Proxy 回调、DialContext 与
// RoundTrip 失败点之间传递「本次确实尝试连接了哪个二级代理、是否在拨代理阶段失败」。
type upstreamAttempt struct {
	mu             sync.Mutex
	proxyURL       string
	proxyAddr      string
	dialFailed     bool
	dialErr        error
	degradedDirect bool
}

func (a *upstreamAttempt) setProxy(rawURL, addr string) {
	a.mu.Lock()
	a.proxyURL = rawURL
	a.proxyAddr = addr
	a.mu.Unlock()
}

func (a *upstreamAttempt) setDegradedDirect() {
	a.mu.Lock()
	a.degradedDirect = true
	a.mu.Unlock()
}

func (a *upstreamAttempt) markDialFailed(err error) {
	a.mu.Lock()
	a.dialFailed = true
	a.dialErr = err
	a.mu.Unlock()
}

func (a *upstreamAttempt) snapshot() (proxyURL, proxyAddr string, dialFailed bool, dialErr error, degradedDirect bool) {
	a.mu.Lock()
	proxyURL, proxyAddr, dialFailed, dialErr, degradedDirect = a.proxyURL, a.proxyAddr, a.dialFailed, a.dialErr, a.degradedDirect
	a.mu.Unlock()
	return
}

func withSkipUpstream(ctx context.Context) context.Context {
	return context.WithValue(ctx, skipUpstreamCtxKey{}, true)
}

func skipUpstreamFrom(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	if hostsBypassUpstreamFrom(ctx) {
		return true
	}
	v, _ := ctx.Value(skipUpstreamCtxKey{}).(bool)
	return v
}

func withUpstreamAttempt(ctx context.Context, a *upstreamAttempt) context.Context {
	return context.WithValue(ctx, upstreamAttemptCtxKey{}, a)
}

func upstreamAttemptFrom(ctx context.Context) *upstreamAttempt {
	if ctx == nil {
		return nil
	}
	a, _ := ctx.Value(upstreamAttemptCtxKey{}).(*upstreamAttempt)
	return a
}

// proxyFunc 返回供 http.Transport.Proxy 使用的统一回调（支持开关、允许/绕行规则、本地回环绕行、熔断直连、请求级跳过）。
func (s *Server) proxyFunc() func(*http.Request) (*url.URL, error) {
	return func(req *http.Request) (*url.URL, error) {
		if req == nil || req.URL == nil {
			return nil, nil
		}
		pu, degraded := s.shouldRouteViaUpstream(req.Context(), req.URL.Host)
		att := upstreamAttemptFrom(req.Context())
		if pu == nil {
			if degraded && att != nil {
				att.setDegradedDirect()
			}
			return nil, nil
		}
		if att != nil {
			defPort := 80
			switch strings.ToLower(pu.Scheme) {
			case "https":
				defPort = 443
			case "socks5", "socks5h":
				defPort = 1080
			}
			att.setProxy(pu.String(), proxyAddrWithDefault(pu, defPort))
		}
		return pu, nil
	}
}

// trackReadBody 记录请求体是否已经被读取过：若连代理阶段失败，Transport 尚未读取 Body，
// 即使流式上传（GetBody == nil）也能安全无损回退直连重试。
type trackReadBody struct {
	rc   io.ReadCloser
	read atomic.Bool
}

func (b *trackReadBody) Read(p []byte) (int, error) {
	b.read.Store(true)
	return b.rc.Read(p)
}

func (b *trackReadBody) Close() error {
	// 仅在真正用完或不可重试时由外层关闭；首次重试前若未读过则延迟关闭。
	return nil
}

// roundTrip 执行上游 HTTP 请求，负责两类无损容错：
// 1. 复用旧连接在 0 字节响应前即刻断链（EOF/reset/GOAWAY）时，清掉失效空闲连接并用全新连接安全重试 1 次；
// 2. 连不上二级代理时自动无缝回退直连。
func (s *Server) roundTrip(tr *http.Transport, outReq *http.Request, f *Flow) (*http.Response, error) {
	if tr == nil || outReq == nil {
		return nil, errors.New("invalid transport or request")
	}

	att := &upstreamAttempt{}
	req1 := outReq.WithContext(withUpstreamAttempt(outReq.Context(), att))

	var reused atomic.Bool
	var wroteAny atomic.Bool
	var gotFirstByte atomic.Bool
	req1 = req1.WithContext(httptrace.WithClientTrace(req1.Context(), &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			if info.Reused {
				reused.Store(true)
			}
		},
		WroteHeaders: func() {
			wroteAny.Store(true)
		},
		WroteRequest: func(httptrace.WroteRequestInfo) {
			wroteAny.Store(true)
		},
		GotFirstResponseByte: func() {
			gotFirstByte.Store(true)
		},
	}))

	var tracker *trackReadBody
	origBody := outReq.Body
	if origBody != nil && origBody != http.NoBody {
		tracker = &trackReadBody{rc: origBody}
		req1.Body = tracker
	}

	resp, err := tr.RoundTrip(req1)
	if skipUpstreamFrom(outReq.Context()) {
		if err == nil {
			if tracker != nil {
				_ = origBody.Close()
			}
			return resp, nil
		}
		if shouldRetryStaleReusedConnForRequest(outReq.Method, reused.Load(), wroteAny.Load(), gotFirstByte.Load(), err) {
			if retryReq, ok := buildReplayableRetryReq(outReq, outReq.Context(), origBody, tracker); ok {
				tr.CloseIdleConnections()
				resp2, err2 := tr.RoundTrip(retryReq)
				if err2 == nil {
					if f != nil {
						appendFlowNote(f, "上游旧连接已断开，已自动重建连接重试")
					}
					return resp2, nil
				}
				err = err2
			}
		} else if tracker != nil {
			_ = origBody.Close()
		}
		noteUpstreamTimeoutHint(f, err)
		return nil, err
	}

	proxyURL, _, dialFailed, dialErr, degradedDirect := att.snapshot()

	if degradedDirect && f != nil {
		appendFlowNote(f, "二级代理不可达，已自动回退直连（冷却恢复中）")
	}

	if err == nil {
		if tracker != nil {
			_ = origBody.Close()
		}
		if proxyURL != "" {
			s.markUpstreamHealthy()
		}
		return resp, nil
	}

	// 只有本次确实试图走二级代理，且错误来自「连接/握手二级代理失败」时才触发熔断与直连回退；
	// 目标站点自身的错误绝不误判为二级代理挂了。
	upstreamBroken := proxyURL != "" && (dialFailed || isUpstreamConnectError(err))
	if upstreamBroken {
		cause := err
		if dialErr != nil {
			cause = dialErr
		}
		s.markUpstreamFailure(cause)

		if !s.UpstreamFallbackDirect() {
			if tracker != nil {
				_ = origBody.Close()
			}
			noteUpstreamTimeoutHint(f, err)
			return nil, err
		}

		retryReq, ok := buildReplayableRetryReq(outReq, withSkipUpstream(outReq.Context()), origBody, tracker)
		if !ok {
			if tracker != nil {
				_ = origBody.Close()
			}
			return nil, err
		}
		resp2, err2 := tr.RoundTrip(retryReq)
		if f != nil {
			appendFlowNote(f, fmt.Sprintf("二级代理(%s)不可达（%s），已自动回退直连", proxyURL, shortUpstreamErr(cause)))
		}
		if err2 != nil {
			noteUpstreamTimeoutHint(f, err2)
		}
		return resp2, err2
	}

	// 保守安全重试：仅当明确复用了连接池旧连接、尚未收到任何响应字节、错误为瞬时断链（EOF/reset/GOAWAY），
	// 且确认尚未写出请求字节或方法属于只读安全方法（GET/HEAD/OPTIONS）时，才重建连接重试 1 次。
	if shouldRetryStaleReusedConnForRequest(outReq.Method, reused.Load(), wroteAny.Load(), gotFirstByte.Load(), err) {
		if retryReq, ok := buildReplayableRetryReq(outReq, outReq.Context(), origBody, tracker); ok {
			tr.CloseIdleConnections()
			resp2, err2 := tr.RoundTrip(retryReq)
			if err2 == nil {
				if proxyURL != "" {
					s.markUpstreamHealthy()
				}
				if f != nil {
					appendFlowNote(f, "上游旧连接已断开，已自动重建连接重试")
				}
				return resp2, nil
			}
			noteUpstreamTimeoutHint(f, err2)
			return nil, err2
		}
	}

	if tracker != nil {
		_ = origBody.Close()
	}
	noteUpstreamTimeoutHint(f, err)
	return nil, err
}

// buildReplayableRetryReq 构造用于单次重试的出站请求。
// 若无法安全重建请求体（如不可重放的流式上传且已被读过），返回 (nil, false)。
func buildReplayableRetryReq(outReq *http.Request, ctx context.Context, origBody io.ReadCloser, tracker *trackReadBody) (*http.Request, bool) {
	retryReq := outReq.Clone(ctx)
	switch {
	case origBody == nil || origBody == http.NoBody:
		retryReq.Body = origBody
		return retryReq, true
	case tracker != nil && !tracker.read.Load():
		// 尚未读取请求体，可直接复用原 body
		retryReq.Body = origBody
		return retryReq, true
	case outReq.GetBody != nil:
		nb, gerr := outReq.GetBody()
		if gerr != nil {
			if tracker != nil {
				_ = origBody.Close()
			}
			return nil, false
		}
		if tracker != nil {
			_ = origBody.Close()
		}
		retryReq.Body = nb
		return retryReq, true
	default:
		return nil, false
	}
}

// isSafeReadOnlyMethod 判断请求方法是否属于只读安全方法（GET/HEAD/OPTIONS）。
// 一旦请求字节可能已送达上游，代理仅对只读方法做透明重试/降级，避免替客户端重放写操作。
func isSafeReadOnlyMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "", http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}

// shouldRetryStaleReusedConnForRequest 在连接/错误条件之上叠加「是否已写出」与方法安全边界：
// 尚未写出请求头前可安全重试任意方法；已写出且结果未知时仅允许只读安全方法重试。
func shouldRetryStaleReusedConnForRequest(method string, reused, wroteAny, gotFirstByte bool, err error) bool {
	if !shouldRetryStaleReusedConn(reused, gotFirstByte, err) {
		return false
	}
	if !wroteAny {
		return true
	}
	return isSafeReadOnlyMethod(method)
}

// shouldRetryStaleReusedConn 判断错误是否属于「复用旧连接在 0 字节响应前遭遇瞬时断链」。
// 严格排除 context 取消与超时错误，避免对已发出后久等超时的非幂等请求盲目重发。
func shouldRetryStaleReusedConn(reused, gotFirstByte bool, err error) bool {
	if !reused || gotFirstByte || err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return false
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "timeout") || strings.Contains(msg, "did not properly respond") {
		return false
	}
	for _, kw := range []string{
		"connection reset by peer",
		"forcibly closed by the remote host",
		"broken pipe",
		"use of closed network connection",
		"server closed idle connection",
		"http2: client connection lost",
		"http2: server sent goaway",
		"connection closed before response",
	} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

// noteUpstreamTimeoutHint 当上游连接在疑似 TUN/VPN 虚拟网卡（198.18.0.0/15）或 TCP 重传超时中失败时，
// 在会话备注中补充可读的链路排障提示。
func noteUpstreamTimeoutHint(f *Flow, err error) {
	if f == nil || err == nil {
		return
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "198.18.") || strings.Contains(msg, "did not properly respond") {
		appendFlowNote(f, "上游连接超时（疑似经过本机 TUN/VPN 虚拟网卡或链路中断，请求未到达目标服务端）")
	}
}

// isUpstreamConnectError 判定 Go net/http.Transport 返回的错误是否来自上游代理建连/握手失败。
func isUpstreamConnectError(err error) bool {
	if err == nil {
		return false
	}
	var ue *upstreamDialError
	if errors.As(err, &ue) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, kw := range []string{
		"proxyconnect tcp:",
		"socks connect tcp",
		"socks5",
		"connecting to proxy",
		"connection refused",
		"connectex:",
	} {
		if strings.Contains(msg, kw) {
			// 注意：单独的 connection refused 只有在确实走了 proxyAddr（或在 proxyconnect/socks 中）才算；
			// 对于明文 HTTP 走 HTTP 代理，dialWithMap 会先标记 attempt.dialFailed=true，
			// 这里主要兜底 proxyconnect / socks 包装错误。
			if kw == "connection refused" || kw == "connectex:" {
				continue
			}
			return true
		}
	}
	return false
}

// upstreamDialError 包装「连接/握手二级代理本身失败」的错误，与「目标站拒绝」区分开。
type upstreamDialError struct {
	err error
}

func (e *upstreamDialError) Error() string { return e.err.Error() }
func (e *upstreamDialError) Unwrap() error { return e.err }

func shortUpstreamErr(err error) string {
	if err == nil {
		return ""
	}
	s := strings.TrimSpace(err.Error())
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}

// appendFlowNote 线程安全地往 Flow.Notes 追加一条说明（去重，避免同条重复刷）。
func appendFlowNote(f *Flow, note string) {
	if f == nil || strings.TrimSpace(note) == "" {
		return
	}
	for _, exist := range f.Notes {
		if exist == note {
			return
		}
	}
	f.Notes = append(f.Notes, note)
}
