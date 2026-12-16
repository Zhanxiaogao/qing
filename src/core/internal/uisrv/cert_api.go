package uisrv

import (
	"crypto/md5"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"qing/core/internal/certmgr"
	"qing/core/internal/sysnet"
	"qing/core/internal/sysops"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ---- 证书 ----

const certStatusCacheTTL = 2 * time.Second

func (a *Server) certTrustStatus(refresh bool) sysops.CertTrustStatus {
	checker := a.certChecker
	if checker == nil {
		checker = sysops.CheckCertInstalled
	}
	certPath := ""
	if a.srv != nil {
		certPath = a.srv.CACertPath()
	}
	if certPath == "" && a.certMgr != nil {
		certPath = a.certMgr.CAPEMPath()
	}
	a.certStatusMu.Lock()
	if !refresh && !a.certStatusAt.IsZero() && time.Since(a.certStatusAt) < certStatusCacheTTL {
		cached := a.certStatusCache
		a.certStatusMu.Unlock()
		return cached
	}
	a.certStatusMu.Unlock()

	st := checker(certPath)

	a.certStatusMu.Lock()
	a.certStatusCache = st
	a.certStatusAt = time.Now()
	a.certStatusMu.Unlock()
	return st
}

func (a *Server) invalidateCertTrustCache() {
	a.certStatusMu.Lock()
	a.certStatusAt = time.Time{}
	a.certStatusMu.Unlock()
}

func (a *Server) handleCert(w http.ResponseWriter, r *http.Request) {
	path := a.srv.CACertPath()
	pem, _ := os.ReadFile(path)
	refresh := r.URL.Query().Get("refresh") == "1"
	st := a.certTrustStatus(refresh)
	var info certmgr.CAInfo
	if a.certMgr != nil {
		info = a.certMgr.CAInfo()
	}
	installedCerts, _ := sysops.ListQingRootCerts(path)
	if installedCerts == nil {
		installedCerts = []sysops.InstalledRootCert{}
	}
	staleCerts := make([]sysops.InstalledRootCert, 0)
	for _, c := range installedCerts {
		if c.Stale {
			staleCerts = append(staleCerts, c)
		}
	}
	writeJSON(w, 200, map[string]any{
		"path":           path,
		"pem":            string(pem),
		"installed":      st.Installed,
		"verified":       st.Verified,
		"store":          st.Store,
		"error":          st.Error,
		"subject":        info.Subject,
		"sha1":           info.SHA1,
		"sha256":         info.SHA256,
		"notBefore":      info.NotBefore,
		"notAfter":       info.NotAfter,
		"expired":        info.Expired,
		"source":         info.Source,
		"desktopName":    info.DesktopName,
		"installedCerts": installedCerts,
		"staleCerts":     staleCerts,
		"os":             runtime.GOOS,
	})
}

// handleCertCleanup 删除系统根证书存储中已过期或重装遗留的旧版 qing Root CA。
func (a *Server) handleCertCleanup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Thumbprints []string `json:"thumbprints"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req)
	targets := req.Thumbprints
	if len(targets) == 0 {
		// 未指定时自动清理全部已过期/旧指纹的 qing Root CA
		if all, err := sysops.ListQingRootCerts(a.srv.CACertPath()); err == nil {
			for _, c := range all {
				if c.Stale {
					targets = append(targets, c.Thumbprint)
				}
			}
		}
	}
	if len(targets) == 0 {
		writeJSON(w, 200, map[string]any{"ok": true, "removed": 0, "message": "未发现需要清理的过期或旧版证书"})
		return
	}
	removed, err := sysops.DeleteRootCerts(targets)
	a.invalidateCertTrustCache()
	if err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "removed": removed, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":      true,
		"removed": removed,
		"message": fmt.Sprintf("已清理 %d 张过期/旧版 qing 证书", removed),
	})
}

// handleCertRegenerate 重新生成一张全新且唯一的桌面根 CA（原证书不再受信任，需重新安装）。
func (a *Server) handleCertRegenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if a.certMgr == nil {
		writeJSON(w, 500, map[string]any{"ok": false, "error": "证书管理器未初始化"})
		return
	}
	if err := a.certMgr.RegenerateCA(); err != nil {
		writeJSON(w, 500, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	a.invalidateCertTrustCache()
	info := a.certMgr.CAInfo()
	writeJSON(w, 200, map[string]any{
		"ok":      true,
		"message": "已重新生成全新根 CA，旧证书已失效，请重新安装信任",
		"sha256":  info.SHA256,
		"sha1":    info.SHA1,
	})
}

// handleCertInstall 触发证书自动安装（Windows 下调用 certutil，会弹 UAC）。
func (a *Server) handleCertInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	err := sysops.InstallCert(a.srv.CACertPath())
	a.invalidateCertTrustCache()
	if err != nil {
		st := a.certTrustStatus(true)
		writeJSON(w, 500, map[string]any{
			"ok":        false,
			"error":     err.Error(),
			"installed": st.Installed,
			"verified":  st.Verified,
			"store":     st.Store,
		})
		return
	}
	st := a.certTrustStatus(true)
	writeJSON(w, 200, map[string]any{
		"ok":        true,
		"message":   "证书已安装到受信任的根证书颁发机构",
		"installed": st.Installed,
		"verified":  st.Verified,
		"store":     st.Store,
	})
}

// handleCertDownload 导出根 CA 证书（仅公钥证书，不含私钥），供 iOS/安卓安装信任。
//
// ?format=pem → PEM 文本（.pem，安卓推荐）
// ?format=crt → DER 二进制（.crt，iOS 推荐）
func (a *Server) handleCertDownload(w http.ResponseWriter, r *http.Request) {
	format := strings.ToLower(r.URL.Query().Get("format"))
	switch format {
	case "crt", "der", "cer":
		data := a.certMgr.CADERBytes()
		if len(data) == 0 {
			http.Error(w, "证书不可用", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/x-x509-ca-cert")
		w.Header().Set("Content-Disposition", `attachment; filename="qing-ca.crt"`)
		w.Write(data)
	default: // pem
		data := a.certMgr.CAPEMBytes()
		if len(data) == 0 {
			http.Error(w, "证书不可用", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/x-pem-file")
		w.Header().Set("Content-Disposition", `attachment; filename="qing-ca.pem"`)
		w.Write(data)
	}
}

// handleCertSystem 返回安卓「系统证书」文件：内容为 PEM，文件名必须是
// OpenSSL subject_hash_old 得到的 8 位十六进制 + ".0"，
// Root/Magisk 用户把它 push 到 /system/etc/security/cacerts（或 Magisk 模块目录）即可。
func (a *Server) handleCertSystem(w http.ResponseWriter, r *http.Request) {
	der := a.certMgr.CADERBytes()
	if len(der) == 0 {
		http.Error(w, "证书不可用", http.StatusInternalServerError)
		return
	}
	name := "qing-ca.0"
	if h, err := subjectHashOld(der); err == nil {
		name = fmt.Sprintf("%08x.0", h)
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Write(a.certMgr.CAPEMBytes())
}

// handleMobileCert 返回手机扫码后打开的证书安装引导页（自包含 HTML，无外部资源）。
// 页面内 JS 自动识别安卓 / iOS 并推荐方案；代理主机/端口一律注入当前「抓包监听」配置
// （手机连代理必须与电脑监听网卡一致），而不再取访问 Host。
func (a *Server) handleMobileCert(w http.ResponseWriter, r *http.Request) {
	data, err := a.ui.read("mobile_cert.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	a.cfgMu.Lock()
	host := a.cfg.ListenIP
	port := a.cfg.Port
	pType := a.cfg.ProxyType
	a.cfgMu.Unlock()
	if host == "" || host == "0.0.0.0" || host == "::" {
		// 全网卡监听时回退为访问主机（手机从哪个 IP 来的就用哪个）
		host = r.URL.Hostname()
		if host == "" {
			host = strings.Split(r.Host, ":")[0]
		}
	}
	html := strings.NewReplacer(
		"__PROXY_HOST__", host,
		"__PROXY_PORT__", strconv.Itoa(port),
		"__PROXY_TYPE__", pType,
	).Replace(string(data))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, html)
}

// CertPortalHandler 返回挂在「代理监听端口」上的证书入口（需求：二维码地址为
// http://<抓包IP>:<抓包端口>/，无 /cert）。
//
// 只含证书相关路由 + 两个手机应用信息同步路由（/qing/ping、/qing/appinfo），
// 其余一律 403 —— 代理端口虽对局域网开放，但不泄露任何
// 抓包数据与管理能力（等价 UI 端口的 lanGuard 约束）。
// "/" 与 "/cert" 都回引导页（后者兼容旧链接）。
func (a *Server) CertPortalHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 手机应用信息同步与协同配对/规则同步端点：
		// 挂在代理端口与常驻管理端口（9001）两处，保证无论是否开启抓包都能完成配对与同步。
		if a.serveCollabOnPortal(w, r) {
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/", "/cert", "/index.html":
			a.handleMobileCert(w, r)
		case "/api/cert/download":
			a.handleCertDownload(w, r)
		case "/api/cert/system":
			a.handleCertSystem(w, r)
		case "/favicon.ico":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "forbidden", http.StatusForbidden)
		}
	})
}

// ---- 局域网白名单（证书二维码功能）----

// lanAllowedPrefixes 是非本机（局域网）来源允许访问的路径白名单。
// 除此之外的任何路径（会话数据、规则、代理控制等）一律 403，
// 保证开放 9001 端口仅用于手机安装证书，不泄露抓包数据与管理能力。
var lanAllowedExact = map[string]bool{
	"/cert":              true,
	"/api/cert/download": true,
	"/api/cert/system":   true,
	"/favicon.ico":       true,
}

// lanGuard 校验请求来源 IP：回环地址全放行；其他地址只允许访问证书相关白名单；
// 白名单请求还要通过「访问主机与抓包监听网卡一致」校验（j版需求：
// 只有手机访问的 IP:端口 与电脑抓包监听设置一致时才放行证书页）。
func (a *Server) lanGuard(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remote := r.RemoteAddr
		if i := strings.LastIndex(remote, ":"); i >= 0 {
			remote = remote[:i] // 去掉端口；IPv6 形如 [::1]:9001
		}
		remote = strings.Trim(remote, "[]")
		if ip := net.ParseIP(remote); ip != nil && ip.IsLoopback() {
			h.ServeHTTP(w, r)
			return
		}
		// 手机端局域网协同协议（/qing/ping、/qing/appinfo、/qing/collab/*）：
		// 仅放行私有网段来源（公网 IP 一律 403），且写/规则端点内部再做配对令牌校验，
		// 保证关闭抓包（9000 端口停止）时也能通过常驻 9001 端口完成配对、签发子 CA 与规则同步。
		if strings.HasPrefix(r.URL.Path, "/qing/") && isPrivateSource(r.RemoteAddr) {
			h.ServeHTTP(w, r)
			return
		}
		// OPTIONS 预检直接拒（白名单资源都是简单 GET，无跨域写操作）
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if !lanAllowedExact[r.URL.Path] {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, "仅允许访问证书安装页 (/cert) 与证书下载。")
			return
		}
		// 主机一致性校验：手机访问的主机必须与抓包监听 IP 一致
		listenIP := strings.ToLower(strings.TrimSpace(a.CurrentConfig().ListenIP))
		if !certHostAllowed(listenIP, r.Host) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, certDeniedPage(listenIP))
			return
		}
		h.ServeHTTP(w, r)
	})
}

// certHostAllowed 判断来自局域网的证书页访问 Host 是否与监听配置匹配。
// - listenIP 为空 / 0.0.0.0 / ::（全网卡监听）→ 任意 Host 放行；
// - listenIP 为回环（127.0.0.1/::1）→ 手机不可能访问到，一律拒绝；
// - 具体网卡 IP → 请求 Host 的主机部分必须与之相等。
func certHostAllowed(listenIP, reqHost string) bool {
	if listenIP == "" || listenIP == "0.0.0.0" || listenIP == "::" {
		return true
	}
	if listenIP == "127.0.0.1" || listenIP == "::1" {
		return false
	}
	h := reqHost
	if u, err := url.Parse("http://" + reqHost); err == nil && u.Host != "" {
		h = u.Hostname()
	} else if i := strings.LastIndex(h, ":"); i >= 0 && !strings.Contains(h, "[") {
		h = h[:i]
	}
	return strings.EqualFold(strings.Trim(h, "[]"), listenIP)
}

// certDeniedPage 是手机访问主机与抓包监听不一致时看到的中文引导页。
func certDeniedPage(listenIP string) string {
	var ipLines []string
	for _, li := range sysnet.ListLocalIPs() {
		if li.IsPrivate {
			ipLines = append(ipLines, li.IP+"  ("+li.Interface+")")
		}
	}
	if len(ipLines) == 0 {
		ipLines = []string{"（未检测到局域网 IP，请检查电脑网络）"}
	}
	tip := ""
	if listenIP == "127.0.0.1" || listenIP == "::1" || listenIP == "" {
		tip = "<p class=\"sub\">电脑当前的抓包监听地址为 <b>127.0.0.1（仅本机能访问）</b>，手机无法连接。</p>" +
			"<ol><li>回到电脑上的 qing，打开右上角「设置」；</li>" +
			"<li>将监听网卡从 127.0.0.1 改为电脑的局域网 IP（如 192.168.x.x）；</li>" +
			"<li>重新打开「证书二维码」，用手机扫码访问。</li></ol>" +
			"<p class=\"sub\">电脑当前可用的局域网地址：</p><pre>" + htmlEscape(strings.Join(ipLines, "\n")) + "</pre>"
	} else {
		tip = "<p class=\"sub\">你访问的地址与电脑抓包监听网卡不一致，证书服务已拒绝该访问。</p>" +
			"<p class=\"sub\">请在电脑上重新打开「证书二维码」扫码，或确认电脑监听地址为：</p>" +
			"<pre>" + htmlEscape(listenIP) + "</pre>"
	}
	return `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="theme-color" content="#f5f5f7" media="(prefers-color-scheme: light)">
<meta name="theme-color" content="#1e1f22" media="(prefers-color-scheme: dark)">
<title>无法访问证书下载页</title>
<style>
:root{--bg:#f5f5f7;--panel:#fff;--bg2:#f0f1f4;--line:#e2e5ea;--fg:#1c1f26;--fg2:#3a4250;--fg3:#646a73;--red:#d83931}
@media (prefers-color-scheme: dark){:root{--bg:#1e1f22;--panel:#26282c;--bg2:#2e3036;--line:#383b42;--fg:#ebedf0;--fg2:#c9ced6;--fg3:#8e95a2;--red:#f87171}}
body{margin:0;background:var(--bg);color:var(--fg);font:15px/1.6 -apple-system,"Segoe UI",Roboto,"PingFang SC","Microsoft YaHei",sans-serif;padding:24px}
.box{max-width:560px;margin:24px auto;background:var(--panel);border:1px solid var(--line);border-radius:12px;padding:24px 22px}
h1{font-size:18px;margin:0 0 12px;color:var(--red)}
.sub{color:var(--fg3);margin:8px 0}
ol{padding-left:22px;color:var(--fg2)}li{margin:6px 0}
pre{background:var(--bg2);border:1px solid var(--line);border-radius:8px;padding:10px 12px;white-space:pre-wrap;word-break:break-all;font-size:14px;color:var(--fg)}
b{color:var(--fg)}
</style></head><body><div class="box"><h1>⚠ 无法访问证书下载页</h1>` + tip + `</div></body></html>`
}

// htmlEscape 做最小 HTML 转义（拒绝页展示 IP 列表用）。
func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// subjectHashOld 计算安卓「系统证书」文件名所需的哈希（等价 OpenSSL 的
// X509_subject_name_hash_old）：对证书 Subject 的**原始 DER 编码**做 MD5，
// 取前 4 字节按小端拼成 32 位整数，输出 8 位十六进制 + ".0" 即文件名。
//
// ⚠️ 这里**绝不能**对 Subject DER 做任何"规范化改写"。
// 曾经的实现多了一步「RDN 的 SET→SEQUENCE、ATV 的 SEQUENCE→SET」重编码，
// 算出的名字与系统预期不符 —— 而安卓是**按文件名索引**系统证书的，
// 名字对不上这张 CA 就等于没装（症状：证书文件名看着正常，App 却依然抓不到 HTTPS）。
//
// `7536d200.0`，对其 Subject DER 用本函数计算应得 7536d200。
func subjectHashOld(der []byte) (uint32, error) {
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return 0, err
	}
	return subjectHashOfName(cert.RawSubject), nil
}

// subjectHashOfName 是 subjectHashOld 的纯算法部分（便于单测直接喂 Subject DER）。
func subjectHashOfName(rawSubject []byte) uint32 {
	sum := md5.Sum(rawSubject)
	return binary.LittleEndian.Uint32(sum[:4])
}
