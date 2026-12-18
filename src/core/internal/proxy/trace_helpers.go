package proxy

import (
	"context"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"net/url"
	"qing/core/internal/sysproc"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// earlyHintCode 是**唯一**会被采集的 1xx 状态码（口径见上）。
const earlyHintCode = 103

// clientTrace 返回要挂到出站请求 context 上的 trace。
func (t *fetchTrace) clientTrace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		// ：DNS 解析结果先垫一层。
		// 只有 GotConn 时，凡是「解析成功但连接没建立起来」的会话（dial 超时 / 拒绝）
		// 都拿不到 IP，服务器列只能显示 "-"；而错误信息里明明有 IP。
		// GotConn 在 DNSDone 之后触发，会把它覆盖成**实际连上的那个**地址，所以这里只做兜底。
		DNSDone: func(info httptrace.DNSDoneInfo) {
			if info.Err != nil {
				return
			}
			for _, a := range info.Addrs {
				if a.IP != nil && !a.IP.IsUnspecified() {
					t.ip.Store(a.IP.String())
					return
				}
			}
		},
		GotConn: func(ci httptrace.GotConnInfo) {
			if ci.Conn == nil {
				return
			}
			ra := ci.Conn.RemoteAddr()
			if ra == nil {
				return
			}
			h, _, err := net.SplitHostPort(ra.String())
			if err == nil && h != "" {
				t.ip.Store(h)
			}
		},
		Got1xxResponse: func(code int, header textproto.MIMEHeader) error {
			if code != earlyHintCode {
				return nil
			}
			// 必须**拷贝**：header 的生命周期由 Transport 管，回调返回后可能被复用/回收。
			// 顺带把键排序 —— 展示与断言都需要稳定顺序（map 迭代顺序是随机的）。
			hdrs := make([][2]string, 0, len(header))
			for k, vs := range header {
				for _, v := range vs {
					hdrs = append(hdrs, [2]string{k, v})
				}
			}
			sort.SliceStable(hdrs, func(i, j int) bool {
				if hdrs[i][0] != hdrs[j][0] {
					return hdrs[i][0] < hdrs[j][0]
				}
				return hdrs[i][1] < hdrs[j][1]
			})
			t.hintMu.Lock()
			t.hints = append(t.hints, EarlyHint{Code: code, Status: earlyHintStatus(code), Headers: hdrs})
			t.hintMu.Unlock()
			return nil // 返回非 nil 会**中止请求**，这里永远不要报错
		},
	}
}

// earlyHintStatus 补一个本地原因短语（回调只给状态码，拿不到服务器原样写的那句）。
func earlyHintStatus(code int) string {
	if s := http.StatusText(code); s != "" {
		return strconv.Itoa(code) + " " + s
	}
	return strconv.Itoa(code)
}

// withTrace 把 trace 挂到 context 上，返回新的 context。
func (t *fetchTrace) withTrace(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, t.clientTrace())
}

// apply 把抓到的真实 IP 与 1xx 早期提示回填到 Flow。两者各自独立（都可能没有：
// DNS 失败拿不到 IP、对端没发 103 就没有早期提示），所以**不能**用提前 return 串起来。
//
// 刻意放在 RoundTrip **返回之后**再读，而不是在回调里直接写 f：
// 回调由 Transport 内部触发，直接写会让 `-race` 把这里判成数据竞争。
func (t *fetchTrace) apply(f *Flow) {
	if f == nil {
		return
	}
	t.hintMu.Lock()
	if len(t.hints) > 0 {
		// 换一个底层数组再挂上去：Summary 是浅拷贝（会共享底层数组），
		// 直接挂内部切片会让已下发出去的快照跟着后续 append 一起变。
		f.EarlyHints = append([]EarlyHint(nil), t.hints...)
	}
	t.hintMu.Unlock()

	v, _ := t.ip.Load().(string)
	if v == "" {
		return
	}
	// 抓到的若是**本机自己**的地址，说明这次出站并没有连到目标服务器
	// （走上游代理 = 连到本机代理端口，或命中本地映射 = 拨到本机），
	// 那就如实保留域名，绝不能把本机 IP 冒充成「服务器IP」。
	if isSelfServerIP(v) {
		return
	}
	f.ServerIP = v
}

// isSelfServerIP 判断抓到的远端地址是不是本机自己（回环 / 未指定 / 本机网卡地址）。
func isSelfServerIP(ip string) bool {
	if ip == "" {
		return true
	}
	p := net.ParseIP(ip)
	if p == nil {
		return false
	}
	return p.IsLoopback() || p.IsUnspecified() || isLocalIP(ip)
}

// applyConnServerIP 从已建立的上游连接提取真实远端 IP（过滤本机/回环地址）。
func applyConnServerIP(f *Flow, c net.Conn) {
	if f == nil || c == nil || f.ServerIP != "" {
		return
	}
	ra := c.RemoteAddr()
	if ra == nil {
		return
	}
	host, _, err := net.SplitHostPort(ra.String())
	if err != nil {
		host = ra.String()
	}
	host = strings.Trim(host, "[]")
	if net.ParseIP(host) == nil || isSelfServerIP(host) {
		return
	}
	f.ServerIP = host
}

// 工作台「设备」分组的标签：
// - 本机来源 → "本机 127.0.0.1"
// - 非本机来源 → "手机 192.168.21.75"
//
// 手机经 Clash/mihomo 把出口指到本机时反查不到进程名，用「标签 + 设备 IP」区分，
// 既与真正的进程名分开，又能按 IP 单独筛选。
// **本机同样要带上 IP** —— 只写「本机」会把 IP 信息丢掉。
// 常量本身不带尾随空格，靠 deviceLabelOf 拼接，避免出现 "手机 1.2.3.4" 这种双空格。
const (
	remoteDeviceLabel = "手机"
	localDeviceLabel  = "本机"
)

// deviceLabelOf 拼出「标签 + 客户端 IP」。
// IP 为空时只给标签（不留尾空格）—— 否则工作台里会出现 "本机 " 这种带尾空格的值，
// 点选筛选时又因首尾空格对不上候选值。
func deviceLabelOf(ip string) string {
	if isRemoteClient(ip) {
		return strings.TrimSpace(remoteDeviceLabel + " " + ip)
	}
	return strings.TrimSpace(localDeviceLabel + " " + ip)
}

// 本机网卡地址缓存：每次握手都去枚举网卡太贵，这里缓存 5 秒。
var (
	localIPMu  sync.RWMutex
	localIPSet = map[string]bool{}
	localIPAt  time.Time
)

func isLocalIP(ip string) bool {
	localIPMu.RLock()
	if !localIPAt.IsZero() && time.Since(localIPAt) < 5*time.Second {
		hit := localIPSet[ip]
		localIPMu.RUnlock()
		return hit
	}
	localIPMu.RUnlock()

	set := map[string]bool{}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if ipn, ok := a.(*net.IPNet); ok && ipn.IP != nil {
				set[ipn.IP.String()] = true
			}
		}
	}
	localIPMu.Lock()
	localIPSet, localIPAt = set, time.Now()
	localIPMu.Unlock()
	return set[ip]
}

// isRemoteClient 判断这个客户端 IP 是不是"本机以外的设备"。
// 回环、未指定地址、以及本机任一网卡地址都算本机；解析不出来也当本机（保守）。
func isRemoteClient(ip string) bool {
	if ip == "" {
		return false
	}
	p := net.ParseIP(ip)
	if p == nil || p.IsLoopback() || p.IsUnspecified() {
		return false
	}
	return !isLocalIP(ip)
}

// resolveLocalApp 在连接/隧道入口处提前反查本机发起进程名并登记图标路径。
// 非本机来源（手机/局域网设备）或无有效端口直接返回空串，避免无效的本机 TCP 表枚举。
func resolveLocalApp(addr string) string {
	ip, port := splitHostPort(addr)
	if port <= 0 || !isLocalIP(ip) {
		return ""
	}
	name, exePath := sysproc.InfoByLocalPort(port)
	if name != "" {
		sysproc.RegisterApp(name, exePath)
	}
	return name
}

// setClient 填充客户端 IP/端口、进程名（AppName）、远端上报包名（AppPackage）与设备标签（DeviceName）。
//
// pkg 是手机端（CMFA）经 X-Qing-App-Package 头自报的 Android 包名，已由 sanitizeAppPackage
// 清洗过；为空表示「没带这个头 / 值不合法」，此时退回本机进程反查的老逻辑。
func (f *Flow) setClient(addr, pkg string) {
	f.setClientWithLocalApp(addr, pkg, "")
}

// setClientWithLocalApp 与 setClient 相同，但允许传入在连接入口处提前解析好的本机进程名
// localApp，防止 TLS 握手失败、上游拨号超时或客户端断开后本地端口已从 TCP 表消失而丢失应用名。
func (f *Flow) setClientWithLocalApp(addr, pkg, localApp string) {
	f.ClientAddr = addr
	f.ClientIP, f.ClientPort = splitHostPort(addr)
	if pkg != "" {
		// 远端设备自报的包名优先于本机进程反查：这条连接来自手机经代理转发，
		// 它的「本地端口」在**手机**上，本机 TCP 表反查必然为空（见下方注释）。
		f.AppPackage = pkg
	} else if isLocalIP(f.ClientIP) {
		// 只有本机客户端才值得使用/反查本机进程名：远端设备（手机 / 另一台电脑）的端口
		// 记的是**对端**端口，本机 TCP 表里永远没有，查了必然未命中 ——
		// 那会触发一次整表重建（sysproc 的快照走「未命中就重建」路径），白付成本。
		if localApp != "" {
			f.AppName = localApp
		} else if f.ClientPort > 0 {
			name, exePath := sysproc.InfoByLocalPort(f.ClientPort)
			f.AppName = name
			// 把「进程名 → 可执行文件路径」登记到 sysproc，供 /api/appicon 抽原始图标。
			// 路径只在进程内流转，**不下发前端**（见 sysproc 里 RegisterApp 的说明）。
			sysproc.RegisterApp(name, exePath)
		}
	}
	// 设备标签只回答「这条流量从哪台设备来」，与 AppName（哪个进程）互不干扰；
	// 本机和远程都带上 IP（见 deviceLabelOf）。
	// 非本机来源（局域网设备，典型是手机经 Clash/mihomo 把出口指到本机）的
	// 「本地端口」在**对方机器**上，本机 TCP 表里查不到 → AppName 必然为空，
	// 于是它自然落进工作台的「未知应用」。
	// 起，若客户端（CMFA）带了 X-Qing-App-Package，则改用 AppPackage 填
	// 工作台的「应用程序」分组，不再永远显示「未知应用」。
	f.DeviceName = deviceLabelOf(f.ClientIP)
}

// appPackageHeader 是 CMFA（Clash Meta for Android）开启「将 APP 信息同步上传」后，
// 追加到发往本代理的 HTTP 代理请求上的自定义头，值为 Android 包名（如 com.tencent.mm）。
//
// 只在最外层 CONNECT 上（解密后的 TLS 请求里没有），因此包名绑定到**连接**而非单个请求。
// 头名固定，大小写不敏感（按 HTTP 规范，r.Header.Get 已做规范化）。
const appPackageHeader = "X-Qing-App-Package"

// sanitizeAppPackage 校验并清洗客户端上报的包名。
//
// 这个头来自**不可信的客户端**，只用于界面展示，绝不能参与鉴权、放行、规则匹配等任何决策。
// 非法值（空、超 255 字节、含包名字符集以外的字符）一律丢弃为空串，按「未知」处理，
// 不报错、不影响代理本身的可用性。
func sanitizeAppPackage(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 255 {
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_':
		default:
			return ""
		}
	}
	return s
}

// hostForURL 去掉 URL 中的默认端口（443），让展示更干净：
// "example.com:443" -> "example.com"，"example.com:8443" 保持不变。
func hostForURL(host string) string {
	if strings.HasSuffix(host, ":443") {
		return strings.TrimSuffix(host, ":443")
	}
	return host
}

func headersToSlice(h http.Header) [][2]string {
	out := make([][2]string, 0, len(h))
	for k, vs := range h {
		for _, v := range vs {
			out = append(out, [2]string{k, v})
		}
	}
	// 排序保证展示顺序稳定（否则每次遍历 map 顺序不同，UI 上会跳动）
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

func cloneHeader(h http.Header) http.Header {
	out := make(http.Header, len(h))
	for k, vs := range h {
		cp := make([]string, len(vs))
		copy(cp, vs)
		out[k] = cp
	}
	return out
}

// ParseURL 供上层做 URL 归一化的辅助函数。
func ParseURL(raw string) (*url.URL, error) { return url.Parse(raw) }

// cleanStatusText 剥离类似 "200 OK" 中与状态码重复的前导数字，只保留原因短语。
func cleanStatusText(code int, status string) string {
	s := strings.TrimSpace(status)
	if code <= 0 {
		return s
	}
	if s == "" {
		return http.StatusText(code)
	}
	prefix := strconv.Itoa(code)
	if strings.HasPrefix(s, prefix) {
		rest := s[len(prefix):]
		if rest == "" {
			return http.StatusText(code)
		}
		if rest[0] == ' ' || rest[0] == '\t' {
			trimmed := strings.TrimSpace(rest)
			if trimmed != "" {
				return trimmed
			}
			return http.StatusText(code)
		}
	}
	return s
}
