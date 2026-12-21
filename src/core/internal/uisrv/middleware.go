package uisrv

import (
	"compress/gzip"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
	"strconv"
	"strings"
)

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// flowsGzipMinItems 是启用 gzip 压缩的最小快照条数。
// 低于此值压缩省下的字节不足以抵消 CPU 与往返开销，保持原样输出。
const flowsGzipMinItems = 2000

// clientAcceptsGzip 按 RFC 9110 §12.5.3 解析 Accept-Encoding，判断客户端是否接受 gzip。
//
// 关键点：
// - 没有该头 → 不压缩（保守，兼容不发此头的老客户端）；
// - 显式 gzip 优先于通配符 *（更具体的编码优先），多次出现取最大 q；
// - q=0 表示拒绝；大小写不敏感；仅当客户端**显式**列出的 identity 权重高于 gzip 时才优先 identity。
func clientAcceptsGzip(r *http.Request) bool {
	values := r.Header.Values("Accept-Encoding")
	if len(values) == 0 {
		return false
	}
	var gzipQ, starQ, identityQ float64
	var gzipSeen, starSeen, identitySeen bool
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			coding, q := parseAcceptEncodingItem(part)
			switch coding {
			case "gzip":
				if !gzipSeen || q > gzipQ {
					gzipQ, gzipSeen = q, true
				}
			case "identity":
				if !identitySeen || q > identityQ {
					identityQ, identitySeen = q, true
				}
			case "*":
				if !starSeen || q > starQ {
					starQ, starSeen = q, true
				}
			}
		}
	}
	// 显式 gzip 优先于通配符 *；两者都没有则不接受 gzip。
	gzipQEffective := 0.0
	if gzipSeen {
		gzipQEffective = gzipQ
	} else if starSeen {
		gzipQEffective = starQ
	}
	if gzipQEffective <= 0 {
		return false
	}
	// 只有显式列出 identity 时才比较权重：identity 更重就保持未压缩。
	// 常见的 "gzip, deflate, br" 并未显式列 identity（它只是隐含可接受），不能因此退回。
	if identitySeen && identityQ > gzipQEffective {
		return false
	}
	return true
}

// parseAcceptEncodingItem 解析单个 Accept-Encoding 项目，返回小写编码名与 q 值（缺省 1）。
func parseAcceptEncodingItem(item string) (string, float64) {
	item = strings.TrimSpace(item)
	if item == "" {
		return "", 0
	}
	q := 1.0
	if i := strings.IndexByte(item, ';'); i >= 0 {
		params := item[i+1:]
		item = strings.TrimSpace(item[:i])
		for _, p := range strings.Split(params, ";") {
			p = strings.ToLower(strings.TrimSpace(p))
			if strings.HasPrefix(p, "q=") {
				q = 0
				if v, err := strconv.ParseFloat(strings.TrimSpace(p[2:]), 64); err == nil {
					q = v
				}
				break
			}
		}
	}
	return strings.ToLower(strings.TrimSpace(item)), q
}

// writeFlowsJSON 输出 /api/flows 的全量摘要 JSON。
// 大快照且客户端协商接受 gzip 时用标准库 gzip(BestSpeed) 压缩，只减少传输字节，
// 不改变 JSON 内容：字段、顺序、筛选与未压缩路径完全相同（同一 flows 切片、同一编码器）。
//
// 保留 writeJSON 的既有语义：Content-Type: application/json、status 200、
// 编码错误忽略（客户端断开等场景不 panic、不改状态码）。
func writeFlowsJSON(w http.ResponseWriter, r *http.Request, flows []*proxy.Flow) {
	if len(flows) >= flowsGzipMinItems {
		// 大快照有两种变体（gzip / 未压缩），二者都声明 Vary（RFC 9110 §12.5.3）。
		// 用 Add 而非 Set：cors 中间件可能已设 Vary: Origin，不能覆盖。
		w.Header().Add("Vary", "Accept-Encoding")
		if clientAcceptsGzip(r) {
			if gz, err := gzip.NewWriterLevel(w, gzip.BestSpeed); err == nil {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Encoding", "gzip")
				w.WriteHeader(http.StatusOK)
				_ = json.NewEncoder(gz).Encode(flows)
				_ = gz.Close()
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, flows)
}

// cors 为本地管理 API 附加跨域头。
//
// 安全修复（ARCH-2）：原实现无条件 `Access-Control-Allow-Origin: *`，
// 意味着任何网页（含用户浏览的恶意站点）都能读取本机抓包数据 ——
// 代理里恰好包含用户的 Cookie、Token、账号密码等敏感内容，
// 这是实打实的「本地敏感数据被任意站点读取」漏洞。
//
// 现在只允许同源与本机回环来源：
// - 无 Origin 头（同源请求 / 原生 WebView）→ 不加 CORS 头，浏览器按同源处理；
// - Origin 为 http://127.0.0.1:* / http://localhost:* → 回显该 Origin；
// - 其他来源 → 不返回 CORS 头，浏览器自行拦截响应。
//
// csrfGuard 阻止「本机任意网页」用浏览器的简单请求（simple request）静默改写本程序状态。
//
// 问题：/api/* 的写接口此前既不校验 Content-Type 也没有 token，
//
// json.NewDecoder 只解析字节、不看类型。浏览器的「简单请求」（text/plain /
// application/x-www-form-urlencoded / multipart/form-data）**不触发 CORS 预检**，
// 因此即使 cors 不给跨源许可，请求也会被真实执行 —— CORS 只约束「读响应」。
// 结果：本机任意页面（本地开发服务器、被入侵的本机应用、诱导访问的 file:// 页面）
// 都能悄悄关掉抓包开关、切主题、甚至改系统代理。
//
// 对策（低成本本地 API 防护）：
// 1. 写操作（非 GET/HEAD/OPTIONS）必须声明 Content-Type: application/json。
// 浏览器无法在简单请求里使用该类型；跨源使用时必然先发预检 → 被 cors 拦下。
// 2. 若请求带 Origin，必须是本程序 UI 的精确来源（同时挡住 DNS rebinding 与其它本机端口页面）。
//
// 豁免：/qing/* 是手机端（CMFA）的设备推送通道，不是浏览器写接口，且有独立的来源控制，
// 不能要求它带 application/json。
func csrfGuard(h http.Handler) http.Handler {
	return csrfGuardWithOriginCheck(h, originIsSelfUI)
}

func (a *Server) csrfMiddleware(h http.Handler) http.Handler {
	return csrfGuardWithOriginCheck(h, a.originAllowedForUI)
}

func csrfGuardWithOriginCheck(h http.Handler, allowOrigin func(origin, reqHost string) bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			h.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/qing/") || r.URL.Path == "/mcp" {
			h.ServeHTTP(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !allowOrigin(origin, r.Host) {
			http.Error(w, "cross-origin write rejected", http.StatusForbidden)
			return
		}
		mt := ""
		if ct := r.Header.Get("Content-Type"); ct != "" {
			if parsed, _, err := mime.ParseMediaType(ct); err == nil {
				mt = parsed
			}
		}
		if mt != "application/json" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusUnsupportedMediaType)
			io.WriteString(w, i18n.TActive(i18n.KeyCoreErrContentTypeJson))
			return
		}
		h.ServeHTTP(w, r)
	})
}

// originAllowedForUI 在默认 9001 端口时保持与 originIsSelfUI 一致；
// 当管理端口因冲突顺延至非 9001 端口（如 9002）时，仅信任实际端口与同源回环，
// 不再信任 9001（避免占住 9001 的外部进程/网页借 9001 来源跨源访问本实例 API）。
func (a *Server) originAllowedForUI(origin, reqHost string) bool {
	if p := a.boundUIPort(); p > 0 && p != 9001 {
		if isLoopbackOriginPort(origin, p) {
			return true
		}
		return originMatchesLoopbackReqHost(origin, reqHost)
	}
	return originIsSelfUI(origin, reqHost)
}

func isLoopbackOriginPort(origin string, port int) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	pStr := strconv.Itoa(port)
	switch strings.ToLower(u.Host) {
	case "127.0.0.1:" + pStr, "localhost:" + pStr, "[::1]:" + pStr:
		return true
	default:
		return false
	}
}

func originMatchesLoopbackReqHost(origin, reqHost string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if reqHost == "" || !strings.EqualFold(u.Host, reqHost) {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "localhost", "::1":
		return true
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

// originIsSelfUI 判断写请求的 Origin 是不是「本程序 UI 自己」。
//
// 为什么不能只用 isLocalOrigin（硬编码 127.0.0.1:9001）：管理端口的监听地址是可配的
// （cmd/core 的 -api、以及将来改端口），一旦不是 9001，界面自己的写请求会被自己的
// CSRF 防护拒掉 —— 整个界面点不动。
//
// 双条件，两者都要求「主机部分是回环字面量」，所以 DNS rebinding 过不去
// （rebinding 场景下页面来自 evil.com，Host/Origin 的主机部分就是 evil.com）：
// 1. 命中已知本机来源（默认端口 9001）—— 与既有 isLocalOrigin 行为一致；
// 2. Origin 与本次请求的 Host 完全同源，且主机是回环字面量（127.x / ::1 / localhost）。
func originIsSelfUI(origin, reqHost string) bool {
	if isLocalOrigin(origin) {
		return true
	}
	return originMatchesLoopbackReqHost(origin, reqHost)
}

func cors(h http.Handler) http.Handler {
	return corsWithOriginCheck(h, originIsSelfUI)
}

func (a *Server) corsMiddleware(h http.Handler) http.Handler {
	return corsWithOriginCheck(h, a.originAllowedForUI)
}

func corsWithOriginCheck(h http.Handler, allowOrigin func(origin, reqHost string) bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 与 csrfGuard 同一判定：管理端口可配（cmd/core -api 或端口冲突顺延），只认 9001 会让
		// 自定义/顺延端口下的界面自己的预检/同源读写都没有 CORS 头，界面直接读不到数据。
		if origin := r.Header.Get("Origin"); origin != "" && allowOrigin(origin, r.Host) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, PUT, DELETE, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Mcp-Session-Id")
			w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// isLocalOrigin 判断是否为桌面管理 UI 的精确来源。
//
// 完整性修复 #10：原实现按 Hostname 放行「任意本机端口 + http/https」—— 只要
// 用户访问了同机任意端口上的网页（本地开发服务器、被入侵的本机应用、甚至一段
// 诱导浏览器请求 127.0.0.1 的脚本），该页面就能带着 CORS 头读取本程序的
// /api/flows 等管理接口，直接把抓到的全部明文流量拿走。
// 管理 UI 永远只跑在 http://127.0.0.1:9001（见 cmd/desktop 的 uiLocalURL），
// 因此只放行这两个精确来源即可。
func isLocalOrigin(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	switch strings.ToLower(u.Host) {
	case "127.0.0.1:9001", "localhost:9001":
		return true
	default:
		return false
	}
}
