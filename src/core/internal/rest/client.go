package rest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/net/http2"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

const (
	maxSSEEvents = 2000
	maxSSEBytes  = 4 << 20
	maxBodyBytes = 16 << 20
)

// ProxyBridge 解耦 rest 包与 proxy/uisrv，提供运行时代理地址、CA 证书与脚本环境。
type ProxyBridge interface {
	ProxyAddr() string
	ProxyPort() int
	IsCapturing() bool
	CACertPEM() []byte
	UpstreamProxyURL() string
	ScriptEnv() proxy.ScriptEnv
}

// Client 执行独立 REST API 请求并支持取消在途请求。
type Client struct {
	store  *Store
	bridge ProxyBridge

	mu       sync.Mutex
	inflight map[string]context.CancelFunc
}

// NewClient 创建 REST 客户端执行器。
func NewClient(store *Store, bridge ProxyBridge) *Client {
	return &Client{
		store:    store,
		bridge:   bridge,
		inflight: make(map[string]context.CancelFunc),
	}
}

// Cancel 取消指定请求 ID 的在途请求。
func (c *Client) Cancel(reqID string) bool {
	c.mu.Lock()
	cancel, ok := c.inflight[reqID]
	c.mu.Unlock()
	if ok && cancel != nil {
		cancel()
		return true
	}
	return false
}

// Send 执行单条 APIItem 请求，完成继承合并、变量替换、Cookie 注入、授权、发送与后置提取。
func (c *Client) Send(ctx context.Context, reqID string, rawItem APIItem) *SendResult {
	if reqID == "" {
		reqID = newUUIDv4()
	}
	now := time.Now()
	res := &SendResult{
		ID:        reqID,
		Timestamp: now.UnixMilli(),
	}

	timeout := time.Duration(rawItem.Settings.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	c.mu.Lock()
	c.inflight[reqID] = cancel
	c.mu.Unlock()
	defer func() {
		cancel()
		c.mu.Lock()
		delete(c.inflight, reqID)
		c.mu.Unlock()
	}()

	proxyPort := 9000
	if c.bridge != nil && c.bridge.ProxyPort() > 0 {
		proxyPort = c.bridge.ProxyPort()
	}

	// 1. 集合级继承合并
	var item APIItem
	if c.store != nil {
		item = ResolveInheritance(c.store.Collections(), rawItem)
	} else {
		item = rawItem
	}

	// 2. 变量映射
	var vars map[string]string
	if c.store != nil {
		vars = EffectiveEnvMap(c.store.Environments())
	} else {
		vars = map[string]string{}
	}

	// 3. 构造目标 URL 与 Query
	method := strings.ToUpper(strings.TrimSpace(ResolveVars(item.Method, vars, proxyPort)))
	if method == "" {
		method = "GET"
	}
	baseURL := strings.TrimSpace(ResolveVars(item.URL.Base, vars, proxyPort))
	if baseURL == "" {
		res.Error = i18n.TActive(i18n.KeyCoreRestErrUrlEmpty)
		return res
	}
	if !strings.Contains(baseURL, "://") {
		baseURL = "http://" + baseURL
	}
	parsedBase, err := url.Parse(baseURL)
	if err != nil {
		res.Error = i18n.TActive(i18n.KeyCoreRestErrUrlParse, "err", err)
		return res
	}
	scheme := strings.ToLower(parsedBase.Scheme)
	if scheme != "http" && scheme != "https" {
		res.Error = i18n.TActive(i18n.KeyCoreRestErrBadScheme, "scheme", parsedBase.Scheme)
		return res
	}

	// 4. 构造请求头与授权
	var hdrPairs [][2]string
	disabledInternal := map[string]bool{}
	for _, h := range item.Headers {
		if h.Disabled {
			if h.Internal {
				k := strings.TrimSpace(ResolveVars(h.Key, vars, proxyPort))
				if k != "" {
					disabledInternal[strings.ToLower(k)] = true
				}
			}
			continue
		}
		k := strings.TrimSpace(ResolveVars(h.Key, vars, proxyPort))
		if k == "" {
			continue
		}
		v := ResolveVars(h.Value, vars, proxyPort)
		if errMsg := validateHeaderPair(k, v); errMsg != "" {
			res.Error = errMsg
			return res
		}
		hdrPairs = append(hdrPairs, [2]string{k, v})
	}

	queryItems := make([]KVItem, 0, len(item.URL.Query))
	for _, q := range item.URL.Query {
		if q.Disabled {
			continue
		}
		k := ResolveVars(q.Key, vars, proxyPort)
		if strings.TrimSpace(k) == "" {
			continue
		}
		queryItems = append(queryItems, KVItem{
			Key:   k,
			Value: ResolveVars(q.Value, vars, proxyPort),
		})
	}

	ApplyAuth(item.Auth, vars, proxyPort, &hdrPairs, &queryItems)

	finalURL := assembleURL(parsedBase, queryItems, ResolveVars(item.URL.Fragment, vars, proxyPort), item.Settings.OmitEqualSign)

	// 5. 自动 Cookie Jar 注入
	autoCookieActive := item.Settings.AutoCookie && c.store != nil && !disabledInternal["cookie"]
	manualCookie := hasHeader(hdrPairs, "Cookie")
	if autoCookieActive && !manualCookie {
		matched := MatchCookies(c.store.Cookies(), finalURL, now)
		if len(matched) > 0 {
			var ckParts []string
			for _, ck := range matched {
				ckParts = append(ckParts, ck.Name+"="+ck.Value)
			}
			hdrPairs = append(hdrPairs, [2]string{"Cookie", strings.Join(ckParts, "; ")})
		}
	}

	// 6. 自动 Qing-Id
	traceReqID := ""
	if item.Settings.AutoID && !disabledInternal["qing-id"] {
		if existing := getHeader(hdrPairs, "Qing-Id"); existing != "" {
			traceReqID = existing
		} else {
			traceReqID = "qing-id-" + newUUIDv4()
			hdrPairs = append(hdrPairs, [2]string{"Qing-Id", traceReqID})
		}
	}
	res.Metrics.RequestID = traceReqID

	// 7. 构造请求体
	bodyBytes, autoCT, isBinaryReq, berr := buildRequestBody(item.Body, vars, proxyPort)
	if berr != nil {
		res.Error = berr.Error()
		return res
	}
	if autoCT != "" && !hasHeader(hdrPairs, "Content-Type") && !disabledInternal["content-type"] {
		hdrPairs = append(hdrPairs, [2]string{"Content-Type", autoCT})
	}
	if !hasHeader(hdrPairs, "User-Agent") && !disabledInternal["user-agent"] {
		hdrPairs = append(hdrPairs, [2]string{"User-Agent", "qing/1.2"})
	}
	if !hasHeader(hdrPairs, "Accept") && !disabledInternal["accept"] {
		hdrPairs = append(hdrPairs, [2]string{"Accept", "*/*"})
	}
	if !hasHeader(hdrPairs, "Accept-Encoding") && !disabledInternal["accept-encoding"] {
		hdrPairs = append(hdrPairs, [2]string{"Accept-Encoding", "gzip, deflate, br, zstd"})
	}

	// 8. 前置脚本执行
	if item.Script.IsEnabled && strings.TrimSpace(item.Script.Code) != "" && c.bridge != nil {
		bodyStr := string(bodyBytes)
		sr, serr := RunRestScript(runCtx, c.bridge.ScriptEnv(), "request", item.Script.Code, scriptPayload{
			Phase: "request",
			Env:   vars,
			Request: &struct {
				Method  string      `json:"method"`
				URL     string      `json:"url"`
				Headers [][2]string `json:"headers"`
				Body    string      `json:"body"`
			}{Method: method, URL: finalURL, Headers: hdrPairs, Body: bodyStr},
		})
		res.Logs = append(res.Logs, sr.Logs...)
		if len(sr.EnvSet) > 0 && c.store != nil {
			for k, v := range sr.EnvSet {
				_ = c.store.SetVar(k, v, "")
				vars[k] = v
			}
		}
		if serr != nil {
			res.Error = serr.Error()
			return res
		}
		if sr.Abort {
			res.Error = i18n.TActive(i18n.KeyCoreRestErrPreAbort)
			return res
		}
		if sr.Method != "" {
			method = strings.ToUpper(sr.Method)
		}
		if sr.URL != "" {
			finalURL = sr.URL
		}
		if len(sr.Headers) > 0 {
			hdrPairs = sr.Headers
		}
		if sr.Body != nil {
			bodyBytes = []byte(*sr.Body)
		}
	}

	// 9. 构造 Transport（含协议与调试联动代理）
	tr, proxyLog := c.buildTransport(item.Settings)
	if proxyLog != "" {
		res.Logs = append(res.Logs, proxyLog)
	}
	defer tr.CloseIdleConnections()

	// 10. 执行 HTTP 请求并采集 8 段指标与重定向链
	var redirects []RedirectHop
	var hopStart = time.Now()
	httpClient := &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			prev := via[len(via)-1]
			var hopHdrs [][2]string
			var status int
			if req.Response != nil {
				status = req.Response.StatusCode
				for k, vs := range req.Response.Header {
					for _, v := range vs {
						hopHdrs = append(hopHdrs, [2]string{k, v})
					}
				}
			}
			redirects = append(redirects, RedirectHop{
				URL:        prev.URL.String(),
				StatusCode: status,
				Location:   req.URL.String(),
				DurationMs: float64(time.Since(hopStart).Microseconds()) / 1000.0,
				Headers:    hopHdrs,
			})
			hopStart = time.Now()
			maxR := item.Settings.MaxRedirect
			if maxR <= 0 {
				return http.ErrUseLastResponse
			}
			// 中间重定向跳的 Set-Cookie 立即写入 Cookie Jar，并为下一跳按目标 URL 重新匹配 Cookie。
			if autoCookieActive {
				if req.Response != nil {
					if hopSetCookies := req.Response.Header.Values("Set-Cookie"); len(hopSetCookies) > 0 {
						c.store.StoreSetCookies(prev.URL.String(), hopSetCookies)
					}
				}
				if !manualCookie {
					req.Header.Del("Cookie")
					matched := MatchCookies(c.store.Cookies(), req.URL.String(), time.Now())
					if len(matched) > 0 {
						ckParts := make([]string, 0, len(matched))
						for _, ck := range matched {
							ckParts = append(ckParts, ck.Name+"="+ck.Value)
						}
						req.Header.Set("Cookie", strings.Join(ckParts, "; "))
					}
				}
			}
			if len(via) >= maxR {
				return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreRestErrMaxRedirect, "max", maxR))
			}
			return nil
		},
	}

	reqSnapshot := &RawSentRequest{
		Method:  method,
		URL:     finalURL,
		Headers: hdrPairs,
	}
	if isBinaryReq {
		reqSnapshot.BodyBase64 = base64.StdEncoding.EncodeToString(bodyBytes)
	} else {
		reqSnapshot.Body = string(bodyBytes)
	}
	res.ReqSent = reqSnapshot

	resp, metrics, err := c.doWithTrace(runCtx, httpClient, method, finalURL, hdrPairs, bodyBytes)
	// Digest 自动质询重发
	if err == nil && resp != nil && resp.StatusCode == http.StatusUnauthorized &&
		strings.EqualFold(item.Auth.Mode, "digest") && item.Auth.Digest != nil &&
		(item.Auth.Digest.Resend == nil || *item.Auth.Digest.Resend) {
		if chal := resp.Header.Get("WWW-Authenticate"); strings.Contains(strings.ToLower(chal), "digest") {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			uParsed, _ := url.Parse(finalURL)
			reqURI := "/"
			if uParsed != nil && uParsed.RequestURI() != "" {
				reqURI = uParsed.RequestURI()
			}
			if authVal, ok := ComputeDigestHeader(*item.Auth.Digest, chal, method, reqURI, vars, proxyPort); ok {
				setOrAppendHeader(&hdrPairs, "Authorization", authVal)
				reqSnapshot.Headers = hdrPairs
				resp, metrics, err = c.doWithTrace(runCtx, httpClient, method, finalURL, hdrPairs, bodyBytes)
			}
		}
	}

	res.Metrics = metrics
	res.Metrics.RequestID = traceReqID
	res.Redirects = redirects
	if len(redirects) > 0 {
		var redirSum float64
		for _, h := range redirects {
			redirSum += h.DurationMs
		}
		res.Metrics.RedirectMs = redirSum
	}

	if err != nil {
		if errors.Is(err, context.Canceled) {
			res.Cancelled = true
			res.Error = i18n.TActive(i18n.KeyCoreRestErrCanceled)
		} else {
			res.Error = formatFriendlyNetError(err)
		}
		if item.Settings.AutoSave && c.store != nil {
			c.store.AddHistory(rawItem, res)
		}
		return res
	}
	defer resp.Body.Close()

	res.StatusCode = resp.StatusCode
	res.StatusText = resp.Status
	res.Protocol = resp.Proto
	reqSnapshot.Protocol = resp.Proto
	var respHdrs [][2]string
	var setCookies []string
	var respHdrBytes int64
	for k, vs := range resp.Header {
		for _, v := range vs {
			respHdrs = append(respHdrs, [2]string{k, v})
			respHdrBytes += int64(len(k) + len(v) + 4)
			if strings.EqualFold(k, "Set-Cookie") {
				setCookies = append(setCookies, v)
			}
		}
	}
	res.Headers = respHdrs
	res.Metrics.RespHeaderBytes = respHdrBytes

	if item.Settings.AutoCookie && len(setCookies) > 0 && c.store != nil {
		targetURL := finalURL
		if resp.Request != nil && resp.Request.URL != nil {
			targetURL = resp.Request.URL.String()
		}
		c.store.StoreSetCookies(targetURL, setCookies)
	}

	ct := resp.Header.Get("Content-Type")
	mimeType, _, _ := mime.ParseMediaType(ct)
	res.Mime = mimeType

	dlStart := time.Now()
	if strings.Contains(strings.ToLower(ct), "text/event-stream") {
		res.IsSSE = true
		events, rawSSE, truncated, truncReason, sseErr := readSSEStream(runCtx, resp.Body)
		res.SSEEvents = events
		res.Body = rawSSE
		res.Size = int64(len(rawSSE))
		res.Metrics.RespBodyBytes = res.Size
		res.Metrics.RespBodyUnzipBytes = res.Size
		if truncated {
			res.Truncated = true
			res.TruncatedReason = truncReason
		}
		if errors.Is(runCtx.Err(), context.Canceled) {
			res.Cancelled = true
			res.Error = i18n.TActive(i18n.KeyCoreRestErrCanceled)
		} else if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			res.Error = i18n.TActive(i18n.KeyCoreRestErrSseTimeout)
		} else if sseErr != nil {
			res.Error = i18n.TActive(i18n.KeyCoreRestErrSseRead, "err", sseErr)
		}
	} else {
		rawBytes, rerr := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes+1))
		if int64(len(rawBytes)) > maxBodyBytes {
			rawBytes = rawBytes[:maxBodyBytes]
			res.Truncated = true
			res.TruncatedReason = i18n.TActive(i18n.KeyCoreRestTrunc16m)
		}
		if rerr != nil {
			if errors.Is(rerr, context.Canceled) || errors.Is(runCtx.Err(), context.Canceled) {
				res.Cancelled = true
				res.Error = i18n.TActive(i18n.KeyCoreRestErrCanceled)
			} else {
				res.Error = rerr.Error()
			}
		} else if errors.Is(runCtx.Err(), context.Canceled) {
			res.Cancelled = true
			res.Error = i18n.TActive(i18n.KeyCoreRestErrCanceled)
		}
		res.Metrics.RespBodyBytes = int64(len(rawBytes))
		decoded, decTrunc := decodeRespBodyChecked(rawBytes, strings.Join(resp.Header.Values("Content-Encoding"), ", "))
		if decTrunc && !res.Truncated {
			res.Truncated = true
			res.TruncatedReason = i18n.TActive(i18n.KeyCoreRestTrunc16mDecomp)
		}
		res.Metrics.RespBodyUnzipBytes = int64(len(decoded))
		res.Size = int64(len(decoded))
		if isLikelyBinary(mimeType, decoded) {
			res.IsBinary = true
			res.BodyBase64 = base64.StdEncoding.EncodeToString(decoded)
		} else {
			res.Body = string(decoded)
		}
	}
	if len(resp.Trailer) > 0 {
		var trs [][2]string
		for k, vs := range resp.Trailer {
			for _, v := range vs {
				trs = append(trs, [2]string{k, v})
			}
		}
		res.Trailers = trs
	}
	dlDur := float64(time.Since(dlStart).Microseconds()) / 1000.0
	res.Metrics.DownloadMs = dlDur
	res.Metrics.RespEndMs = time.Now().UnixMilli()
	res.Metrics.TotalMs = float64(res.Metrics.RespEndMs - res.Metrics.ReqStartMs)
	if res.Metrics.TotalMs < 0 {
		res.Metrics.TotalMs = 0
	}
	known := res.Metrics.RedirectMs + res.Metrics.DNSMs + res.Metrics.ConnectMs + res.Metrics.TLSMs +
		res.Metrics.SendMs + res.Metrics.TTFBMs + res.Metrics.DownloadMs
	if res.Metrics.TotalMs > known {
		res.Metrics.OtherMs = res.Metrics.TotalMs - known
	}

	// 11. 后置脚本
	if item.Script.IsEnabled && strings.TrimSpace(item.Script.Code) != "" && c.bridge != nil {
		sr, serr := RunRestScript(runCtx, c.bridge.ScriptEnv(), "response", item.Script.Code, scriptPayload{
			Phase: "response",
			Env:   vars,
			Response: &struct {
				StatusCode int         `json:"statusCode"`
				Headers    [][2]string `json:"headers"`
				Body       string      `json:"body"`
			}{StatusCode: res.StatusCode, Headers: res.Headers, Body: res.Body},
		})
		res.Logs = append(res.Logs, sr.Logs...)
		if len(sr.EnvSet) > 0 && c.store != nil {
			for k, v := range sr.EnvSet {
				_ = c.store.SetVar(k, v, "")
			}
		}
		if serr != nil {
			res.Logs = append(res.Logs, i18n.TActive(i18n.KeyCoreRestPostScriptErr, "err", serr))
		} else if sr.Abort {
			res.Error = i18n.TActive(i18n.KeyCoreRestErrPostAbort)
		} else {
			if len(sr.Headers) > 0 {
				res.Headers = sr.Headers
			}
			if sr.Body != nil {
				res.Body = *sr.Body
			}
		}
	}

	// 12. 可视化后置提取
	if len(item.Script.Extracts) > 0 {
		res.ExtractedVars = RunExtracts(c.store, item.Script.Extracts, res)
	}

	if item.Settings.AutoSave && c.store != nil {
		c.store.AddHistory(rawItem, res)
	}
	return res
}

func (c *Client) doWithTrace(
	ctx context.Context,
	client *http.Client,
	method, targetURL string,
	hdrPairs [][2]string,
	bodyBytes []byte,
) (*http.Response, TimingMetrics, error) {
	var m TimingMetrics
	start := time.Now()
	m.ReqStartMs = start.UnixMilli()

	var dnsStart, connStart, tlsStart, wroteReq time.Time
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { dnsStart = time.Now() },
		DNSDone: func(httptrace.DNSDoneInfo) {
			if !dnsStart.IsZero() {
				m.DNSMs += float64(time.Since(dnsStart).Microseconds()) / 1000.0
			}
		},
		ConnectStart: func(_, _ string) { connStart = time.Now() },
		ConnectDone: func(_, addr string, err error) {
			if !connStart.IsZero() {
				m.ConnectMs += float64(time.Since(connStart).Microseconds()) / 1000.0
			}
			if err == nil && addr != "" {
				m.RemoteAddr = addr
			}
		},
		TLSHandshakeStart: func() { tlsStart = time.Now() },
		TLSHandshakeDone: func(cs tls.ConnectionState, err error) {
			if !tlsStart.IsZero() {
				m.TLSMs += float64(time.Since(tlsStart).Microseconds()) / 1000.0
			}
			if err == nil {
				m.TLSVersion = tlsVersionName(cs.Version)
				m.CipherSuite = tls.CipherSuiteName(cs.CipherSuite)
				m.ALPN = cs.NegotiatedProtocol
			}
		},
		GotConn: func(info httptrace.GotConnInfo) {
			m.SocketReused = info.Reused
			if info.Conn != nil && m.RemoteAddr == "" {
				m.RemoteAddr = info.Conn.RemoteAddr().String()
			}
		},
		WroteRequest: func(httptrace.WroteRequestInfo) {
			wroteReq = time.Now()
			m.ReqEndMs = wroteReq.UnixMilli()
			m.SendMs = float64(wroteReq.Sub(start).Microseconds()) / 1000.0
		},
		GotFirstResponseByte: func() {
			now := time.Now()
			m.RespStartMs = now.UnixMilli()
			if !wroteReq.IsZero() {
				m.TTFBMs = float64(now.Sub(wroteReq).Microseconds()) / 1000.0
			} else {
				m.TTFBMs = float64(now.Sub(start).Microseconds()) / 1000.0
			}
		},
	}

	var bodyReader io.Reader
	if len(bodyBytes) > 0 {
		bodyReader = bytes.NewReader(bodyBytes)
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), method, targetURL, bodyReader)
	if err != nil {
		return nil, m, err
	}
	var hdrSize int64
	for _, h := range hdrPairs {
		if strings.EqualFold(h[0], "Host") {
			req.Host = h[1]
		} else {
			req.Header.Add(h[0], h[1])
		}
		hdrSize += int64(len(h[0]) + len(h[1]) + 4)
	}
	m.ReqHeaderBytes = hdrSize
	m.ReqBodyBytes = int64(len(bodyBytes))

	resp, err := client.Do(req)
	if m.ReqEndMs == 0 {
		m.ReqEndMs = time.Now().UnixMilli()
	}
	if err != nil {
		m.TotalMs = float64(time.Since(start).Microseconds()) / 1000.0
	}
	return resp, m, err
}

func (c *Client) buildTransport(s RequestSettings) (*http.Transport, string) {
	tlsCfg := &tls.Config{
		InsecureSkipVerify: !s.SSLVerify, // nolint:gosec
	}
	var proxyFn func(*http.Request) (*url.URL, error)
	var logMsg string

	switch strings.ToLower(strings.TrimSpace(s.Proxy.Type)) {
	case "none":
		proxyFn = nil
	case "debug":
		addr := ""
		if c.bridge != nil {
			addr = strings.TrimSpace(c.bridge.ProxyAddr())
		}
		if addr != "" {
			if probe, perr := net.DialTimeout("tcp", addr, 250*time.Millisecond); perr == nil {
				_ = probe.Close()
				pURL, _ := url.Parse("http://" + addr)
				proxyFn = http.ProxyURL(pURL)
				if caPEM := c.bridge.CACertPEM(); len(caPEM) > 0 {
					pool, err := x509.SystemCertPool()
					if err != nil || pool == nil {
						pool = x509.NewCertPool()
					}
					pool.AppendCertsFromPEM(caPEM)
					tlsCfg.RootCAs = pool
				}
			} else {
				logMsg = i18n.TActive(i18n.KeyCoreRestLogProxyUnreach)
				proxyFn = nil
			}
		} else {
			logMsg = i18n.TActive(i18n.KeyCoreRestLogProxyUnset)
			proxyFn = nil
		}
	case "custom":
		raw := strings.TrimSpace(s.Proxy.Value)
		if raw != "" {
			if !strings.Contains(raw, "://") {
				raw = "http://" + raw
			}
			if u, err := url.Parse(raw); err == nil {
				proxyFn = http.ProxyURL(u)
			} else {
				logMsg = i18n.TActive(i18n.KeyCoreRestLogProxyInvalid, "val", s.Proxy.Value)
			}
		}
	default: // system
		if c.bridge != nil && strings.TrimSpace(c.bridge.UpstreamProxyURL()) != "" {
			if u, err := url.Parse(c.bridge.UpstreamProxyURL()); err == nil {
				proxyFn = http.ProxyURL(u)
			}
		} else {
			proxyFn = http.ProxyFromEnvironment
		}
	}

	tr := &http.Transport{
		Proxy: proxyFn,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSClientConfig:       tlsCfg,
		ForceAttemptHTTP2:     true,
		DisableCompression:    true, // 我们自行解压以统计原始压缩大小与解压后大小
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	switch strings.ToLower(strings.TrimSpace(s.Protocol)) {
	case "http1":
		tr.ForceAttemptHTTP2 = false
		tr.TLSNextProto = make(map[string]func(string, *tls.Conn) http.RoundTripper)
	case "http2":
		_ = http2.ConfigureTransport(tr)
	}
	return tr, logMsg
}

func buildRequestBody(b BodySpec, vars map[string]string, proxyPort int) (data []byte, autoCT string, isBinary bool, err error) {
	switch strings.ToLower(strings.TrimSpace(b.Mode)) {
	case "", "none":
		return nil, "", false, nil
	case "text":
		return []byte(ResolveVars(b.Text, vars, proxyPort)), "text/plain; charset=utf-8", false, nil
	case "json":
		clean := StripJSONComments(ResolveVars(b.Text, vars, proxyPort))
		return []byte(clean), "application/json; charset=utf-8", false, nil
	case "xml":
		return []byte(ResolveVars(b.Text, vars, proxyPort)), "application/xml; charset=utf-8", false, nil
	case "raw":
		return []byte(ResolveVars(b.Text, vars, proxyPort)), "", false, nil
	case "urlencode":
		vals := url.Values{}
		for _, kv := range b.Urlencodes {
			if kv.Disabled || strings.TrimSpace(kv.Key) == "" {
				continue
			}
			vals.Add(ResolveVars(kv.Key, vars, proxyPort), ResolveVars(kv.Value, vars, proxyPort))
		}
		return []byte(vals.Encode()), "application/x-www-form-urlencoded", false, nil
	case "multipart":
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for _, part := range b.Multiparts {
			if part.Disabled || strings.TrimSpace(part.Name) == "" {
				continue
			}
			name := ResolveVars(part.Name, vars, proxyPort)
			if part.Type == 2 {
				fn := part.FileName
				var fileBytes []byte
				if part.ContentB64 != "" {
					fileBytes, err = base64.StdEncoding.DecodeString(part.ContentB64)
					if err != nil {
						return nil, "", true, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestErrFormDecode, "err", err), err)
					}
				} else if part.Payload != "" {
					fileBytes, err = os.ReadFile(part.Payload)
					if err != nil {
						return nil, "", true, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestErrFormRead, "path", part.Payload, "err", err), err)
					}
					if fn == "" {
						fn = filepath.Base(part.Payload)
					}
				}
				if fn == "" {
					fn = "file"
				}
				h := make(textproto.MIMEHeader)
				h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, escapeQuotes(name), escapeQuotes(fn)))
				h.Set("Content-Type", "application/octet-stream")
				for _, ph := range part.Headers {
					if !ph.Disabled && ph.Key != "" {
						h.Set(ph.Key, ResolveVars(ph.Value, vars, proxyPort))
					}
				}
				pw, perr := mw.CreatePart(h)
				if perr != nil {
					return nil, "", true, perr
				}
				_, _ = pw.Write(fileBytes)
			} else {
				var pw io.Writer
				var perr error
				if len(part.Headers) > 0 {
					h := make(textproto.MIMEHeader)
					h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"`, escapeQuotes(name)))
					for _, ph := range part.Headers {
						if !ph.Disabled && strings.TrimSpace(ph.Key) != "" {
							h.Set(ph.Key, ResolveVars(ph.Value, vars, proxyPort))
						}
					}
					pw, perr = mw.CreatePart(h)
				} else {
					pw, perr = mw.CreateFormField(name)
				}
				if perr != nil {
					return nil, "", false, perr
				}
				_, _ = pw.Write([]byte(ResolveVars(part.Payload, vars, proxyPort)))
			}
		}
		_ = mw.Close()
		return buf.Bytes(), mw.FormDataContentType(), true, nil
	case "binary":
		if b.ContentB64 != "" {
			raw, derr := base64.StdEncoding.DecodeString(b.ContentB64)
			if derr != nil {
				return nil, "", true, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestErrBinDecode, "err", derr), derr)
			}
			ct := mime.TypeByExtension(filepath.Ext(b.FileName))
			if ct == "" {
				ct = "application/octet-stream"
			}
			return raw, ct, true, nil
		}
		if b.Path != "" {
			raw, rerr := os.ReadFile(b.Path)
			if rerr != nil {
				return nil, "", true, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestErrBodyRead, "path", b.Path, "err", rerr), rerr)
			}
			ct := mime.TypeByExtension(filepath.Ext(b.Path))
			if ct == "" {
				ct = "application/octet-stream"
			}
			return raw, ct, true, nil
		}
		return nil, "", true, nil
	}
	return nil, "", false, nil
}

func assembleURL(base *url.URL, query []KVItem, fragment string, omitEqual bool) string {
	cp := *base
	var rawParts []string
	if cp.RawQuery != "" {
		rawParts = append(rawParts, cp.RawQuery)
	}
	for _, q := range query {
		ek := url.QueryEscape(q.Key)
		if q.Value == "" && omitEqual {
			rawParts = append(rawParts, ek)
		} else {
			rawParts = append(rawParts, ek+"="+url.QueryEscape(q.Value))
		}
	}
	cp.RawQuery = strings.Join(rawParts, "&")
	if fragment != "" {
		cp.Fragment = fragment
	}
	return cp.String()
}

func readSSEStream(ctx context.Context, r io.Reader) ([]SSEEvent, string, bool, string, error) {
	lr := &io.LimitedReader{R: r, N: maxSSEBytes + 1}
	scanner := bufio.NewScanner(lr)
	scanner.Buffer(make([]byte, 0, 64*1024), maxSSEBytes+1)
	var events []SSEEvent
	var raw strings.Builder
	var curID, curEvent string
	var dataLines []string
	var truncated bool
	var truncReason string

	flush := func() {
		if len(dataLines) == 0 && curEvent == "" && curID == "" {
			return
		}
		events = append(events, SSEEvent{
			ID:     curID,
			Event:  curEvent,
			Data:   strings.Join(dataLines, "\n"),
			TimeMs: time.Now().UnixMilli(),
		})
		curID, curEvent, dataLines = "", "", nil
	}

	hitEventCap := false
	for scanner.Scan() {
		if ctx.Err() != nil {
			break
		}
		line := scanner.Text()
		if raw.Len()+len(line)+1 > maxSSEBytes {
			truncated = true
			truncReason = i18n.TActive(i18n.KeyCoreRestTruncSse4m)
			break
		}
		if hitEventCap {
			truncated = true
			truncReason = i18n.TActive(i18n.KeyCoreRestTruncSseEvents, "max", maxSSEEvents)
			break
		}
		raw.WriteString(line)
		raw.WriteByte('\n')
		if line == "" {
			flush()
			if len(events) >= maxSSEEvents {
				hitEventCap = true
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		k, v, hasColon := strings.Cut(line, ":")
		if hasColon {
			v = strings.TrimPrefix(v, " ")
		}
		switch k {
		case "id":
			curID = v
		case "event":
			curEvent = v
		case "data":
			dataLines = append(dataLines, v)
		}
	}
	if !truncated && lr.N <= 0 {
		truncated = true
		truncReason = i18n.TActive(i18n.KeyCoreRestTruncSse4m)
	}
	if !hitEventCap {
		flush()
	}
	serr := scanner.Err()
	if truncated && errors.Is(serr, bufio.ErrTooLong) {
		serr = nil
	}
	return events, raw.String(), truncated, truncReason, serr
}

func decodeRespBody(raw []byte, ce string) []byte {
	out, _ := decodeRespBodyChecked(raw, ce)
	return out
}

func decodeRespBodyChecked(raw []byte, ce string) ([]byte, bool) {
	if strings.TrimSpace(ce) == "" {
		return raw, false
	}
	if out, err := proxy.DecodeBodyBytes(raw, ce, maxBodyBytes+1); err == nil {
		if int64(len(out)) > maxBodyBytes {
			return out[:maxBodyBytes], true
		}
		return out, false
	} else if errors.Is(err, proxy.ErrBodyTooLarge) || strings.Contains(strings.ToLower(err.Error()), "limit") || strings.Contains(err.Error(), "上限") { // i18n-ignore: error text fallback
		if out, err2 := proxy.DecodeBodyBytes(raw, ce, maxBodyBytes); err2 == nil {
			return out, true
		}
		return raw, true
	}
	return raw, false
}

func isLikelyBinary(mimeType string, data []byte) bool {
	if len(data) == 0 {
		return false
	}
	mt := strings.ToLower(mimeType)
	// SVG 属于 XML 文本，保留源码文本供矢量预览与文本查看
	if mt == "image/svg+xml" {
		return false
	}
	if strings.HasPrefix(mt, "image/") || strings.HasPrefix(mt, "audio/") ||
		strings.HasPrefix(mt, "video/") || strings.HasPrefix(mt, "font/") ||
		strings.Contains(mt, "font-woff") || strings.Contains(mt, "font-ttf") ||
		strings.Contains(mt, "font-otf") || mt == "application/vnd.ms-fontobject" ||
		mt == "application/pdf" || mt == "application/octet-stream" || mt == "application/zip" {
		return true
	}
	if strings.HasPrefix(mt, "text/") || strings.Contains(mt, "json") ||
		strings.Contains(mt, "xml") || strings.Contains(mt, "javascript") {
		return false
	}
	if !utf8.Valid(data) {
		return true
	}
	checkLen := len(data)
	if checkLen > 512 {
		checkLen = 512
	}
	for _, b := range data[:checkLen] {
		if b == 0 {
			return true
		}
	}
	return false
}

func hasHeader(hdrs [][2]string, key string) bool {
	for _, h := range hdrs {
		if strings.EqualFold(h[0], key) {
			return true
		}
	}
	return false
}

func getHeader(hdrs [][2]string, key string) string {
	for _, h := range hdrs {
		if strings.EqualFold(h[0], key) {
			return h[1]
		}
	}
	return ""
}

func escapeQuotes(s string) string {
	return strings.ReplaceAll(s, `"`, `\"`)
}

func tlsVersionName(v uint16) string {
	switch v {
	case tls.VersionTLS13:
		return "TLS 1.3"
	case tls.VersionTLS12:
		return "TLS 1.2"
	case tls.VersionTLS11:
		return "TLS 1.1"
	case tls.VersionTLS10:
		return "TLS 1.0"
	default:
		return ""
	}
}

func validateHeaderPair(k, v string) string {
	for i := 0; i < len(k); i++ {
		b := k[i]
		if b <= 0x20 || b >= 0x7f || b == ':' {
			return i18n.TActive(i18n.KeyCoreRestErrHdrName, "name", k)
		}
	}
	for i := 0; i < len(v); i++ {
		b := v[i]
		if (b < 0x20 && b != '\t') || b == 0x7f {
			return i18n.TActive(i18n.KeyCoreRestErrHdrVal, "name", k)
		}
	}
	return ""
}

func formatFriendlyNetError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return i18n.TActive(i18n.KeyCoreRestErrTimeout, "err", err)
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return i18n.TActive(i18n.KeyCoreRestErrDnsHost, "host", dnsErr.Name, "err", dnsErr.Err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return i18n.TActive(i18n.KeyCoreRestErrNetTimeout, "err", err)
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "connection refused") || strings.Contains(low, "actively refused"):
		return i18n.TActive(i18n.KeyCoreRestErrConnRefused, "msg", msg)
	case strings.Contains(low, "connection reset"):
		return i18n.TActive(i18n.KeyCoreRestErrConnReset, "msg", msg)
	case strings.Contains(low, "eof") || strings.Contains(low, "closed"):
		return i18n.TActive(i18n.KeyCoreRestErrConnEof, "msg", msg)
	case strings.Contains(low, "x509:") || strings.Contains(low, "tls:"):
		return i18n.TActive(i18n.KeyCoreRestErrTls, "msg", msg)
	case strings.Contains(low, "no such host"):
		return i18n.TActive(i18n.KeyCoreRestErrDns, "msg", msg)
	default:
		return msg
	}
}
