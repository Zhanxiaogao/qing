package uisrv

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// collabPairToken 返回当前桌面端持久化的局域网协同配对令牌（首次访问时生成并写入 config.json）。
// 仅通过本机回环 /api/network 下发给桌面端 UI（用于二维码扫码或手动配对），绝不通过 /qing/ping 向局域网暴露。
func (a *Server) collabPairToken() string {
	a.collabMu.Lock()
	if a.collabToken != "" {
		tok := a.collabToken
		a.collabMu.Unlock()
		return tok
	}
	a.cfgMu.Lock()
	if existing := strings.TrimSpace(a.cfg.CollabToken); existing != "" {
		a.collabToken = existing
		a.cfgMu.Unlock()
		a.collabMu.Unlock()
		return existing
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		a.cfgMu.Unlock()
		a.collabMu.Unlock()
		panic("qing: failed to generate collab pair token: " + err.Error())
	}
	tok := hex.EncodeToString(b)
	a.collabToken = tok
	a.cfg.CollabToken = tok
	a.cfgMu.Unlock()
	a.collabMu.Unlock()
	a.saveConfig()
	return tok
}

func isLoopbackRemote(remoteAddr string) bool {
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (a *Server) checkCollabAccess(w http.ResponseWriter, r *http.Request, _ bool) bool {
	if !isPrivateSource(r.RemoteAddr) {
		writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreCollabLanOnly)})
		return false
	}
	return true
}

func (a *Server) uiPortNumber() int {
	a.apiAddrMu.Lock()
	addr := a.apiAddr
	a.apiAddrMu.Unlock()
	if addr != "" {
		if idx := strings.LastIndex(addr, ":"); idx >= 0 {
			var p int
			if _, err := fmt.Sscanf(addr[idx+1:], "%d", &p); err == nil && p > 0 {
				return p
			}
		}
	}
	return 9001
}

// registerCollabRoutes 注册挂在常驻管理端口（9001）上的手机协同端点。
// 这样即使桌面端关闭抓包（9000 端口停止监听），手机端依然可以完成扫码配对、签发子 CA、
// 远程开启抓包以及实时同步/编辑桌面端规则。
func (a *Server) registerCollabRoutes() {
	a.mux.HandleFunc("/qing/ping", a.handleQingPing)
	a.mux.HandleFunc("/qing/appinfo", a.handleQingAppInfo)
	a.mux.HandleFunc("/qing/appinfo/missing", a.handleQingAppInfoMissing)
	a.mux.HandleFunc("/qing/collab/pair-cert", a.handleCollabPairCert)
	a.mux.HandleFunc("/qing/collab/start-capture", a.handleCollabStartCapture)
	a.mux.HandleFunc("/qing/collab/rules-bundle", a.handleCollabRulesBundle)
	a.mux.HandleFunc("/qing/collab/rewrite", a.handleCollabRewrite)
	a.mux.HandleFunc("/qing/collab/rewrite/config", a.handleCollabRewriteConfig)
	a.mux.HandleFunc("/qing/collab/rewrite/upload", a.handleCollabRewriteUpload)
	a.mux.HandleFunc("/qing/collab/rewrite/dynamic/inspect", a.handleCollabDynamicInspect)
	a.mux.HandleFunc("/qing/collab/rewrite/dynamic/recent", a.handleCollabDynamicRecent)
	a.mux.HandleFunc("/qing/collab/rewrite/modify/inspect", a.handleCollabModifyInspect)
	a.mux.HandleFunc("/qing/collab/rewrite/modify/preview", a.handleCollabModifyPreview)
	a.mux.HandleFunc("/qing/collab/rewrite/modify/recent", a.handleCollabDynamicRecent)
	a.mux.HandleFunc("/qing/collab/filter/validate", a.handleCollabFilterValidate)
	a.mux.HandleFunc("/qing/collab/breakpoints", a.handleCollabBreakpoints)
	a.mux.HandleFunc("/qing/collab/breakpoints/pending", a.handleCollabBreakpointsPending)
	a.mux.HandleFunc("/qing/collab/breakpoints/extend", a.handleCollabBreakpointExtend)
	a.mux.HandleFunc("/qing/collab/breakpoints/resolve", a.handleCollabBreakpointResolve)
	a.mux.HandleFunc("/qing/collab/breakpoints/body", a.handleCollabBreakpointBody)
	a.mux.HandleFunc("/qing/collab/breakpoints/timeout", a.handleCollabBreakpointTimeout)
	a.mux.HandleFunc("/qing/collab/gateway", a.handleCollabGateway)
	a.mux.HandleFunc("/qing/collab/throttle", a.handleCollabThrottle)
	a.mux.HandleFunc("/qing/collab/throttle/presets", a.handleCollabThrottlePresets)
	a.mux.HandleFunc("/qing/collab/mcp-info", a.handleCollabMCPInfo)
}

// serveCollabOnPortal 供代理端口（9000）复用同一套协同路由。
func (a *Server) serveCollabOnPortal(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/qing/ping":
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return true
		}
		a.handleQingPing(w, r)
		return true
	case "/qing/appinfo":
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return true
		}
		a.handleQingAppInfo(w, r)
		return true
	case "/qing/appinfo/missing":
		a.handleQingAppInfoMissing(w, r)
		return true
	case "/qing/collab/pair-cert":
		a.handleCollabPairCert(w, r)
		return true
	case "/qing/collab/start-capture":
		a.handleCollabStartCapture(w, r)
		return true
	case "/qing/collab/rules-bundle":
		a.handleCollabRulesBundle(w, r)
		return true
	case "/qing/collab/rewrite":
		a.handleCollabRewrite(w, r)
		return true
	case "/qing/collab/rewrite/config":
		a.handleCollabRewriteConfig(w, r)
		return true
	case "/qing/collab/rewrite/upload":
		a.handleCollabRewriteUpload(w, r)
		return true
	case "/qing/collab/rewrite/dynamic/inspect":
		a.handleCollabDynamicInspect(w, r)
		return true
	case "/qing/collab/rewrite/dynamic/recent":
		a.handleCollabDynamicRecent(w, r)
		return true
	case "/qing/collab/rewrite/modify/inspect":
		a.handleCollabModifyInspect(w, r)
		return true
	case "/qing/collab/rewrite/modify/preview":
		a.handleCollabModifyPreview(w, r)
		return true
	case "/qing/collab/rewrite/modify/recent":
		a.handleCollabDynamicRecent(w, r)
		return true
	case "/qing/collab/filter/validate":
		a.handleCollabFilterValidate(w, r)
		return true
	case "/qing/collab/breakpoints":
		a.handleCollabBreakpoints(w, r)
		return true
	case "/qing/collab/breakpoints/pending":
		a.handleCollabBreakpointsPending(w, r)
		return true
	case "/qing/collab/breakpoints/extend":
		a.handleCollabBreakpointExtend(w, r)
		return true
	case "/qing/collab/breakpoints/resolve":
		a.handleCollabBreakpointResolve(w, r)
		return true
	case "/qing/collab/breakpoints/body":
		a.handleCollabBreakpointBody(w, r)
		return true
	case "/qing/collab/breakpoints/timeout":
		a.handleCollabBreakpointTimeout(w, r)
		return true
	case "/qing/collab/gateway":
		a.handleCollabGateway(w, r)
		return true
	case "/qing/collab/throttle":
		a.handleCollabThrottle(w, r)
		return true
	case "/qing/collab/throttle/presets":
		a.handleCollabThrottlePresets(w, r)
		return true
	case "/qing/collab/mcp-info":
		a.handleCollabMCPInfo(w, r)
		return true
	}
	return false
}

// handleCollabPairCert 为配对手机签发一张专属二级子 CA（同一根 CA 信任链，不暴露桌面根私钥）。
func (a *Server) handleCollabPairCert(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	if a.certMgr == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreCollabCertNotReady)})
		return
	}
	var req struct {
		DeviceID   string `json:"deviceId"`
		DeviceName string `json:"deviceName"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req)

	bundle, err := a.certMgr.IssueSubCA(req.DeviceID, req.DeviceName)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if bundle.RootUpgraded {
		a.invalidateCertTrustCache()
	}

	hashFile := "qing-ca.0"
	if h, err := subjectHashOld(a.certMgr.CADERBytes()); err == nil {
		hashFile = fmt.Sprintf("%08x.0", h)
	}
	hostName, _ := os.Hostname()
	if strings.TrimSpace(hostName) == "" {
		hostName = "qing Desktop"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"rootPem":      string(bundle.RootPEM),
		"subCertPem":   string(bundle.SubCertPEM),
		"subKeyPem":    string(bundle.SubKeyPEM),
		"rootSha256":   bundle.RootSHA256,
		"rootHashFile": hashFile,
		"desktopName":  hostName,
		"rootUpgraded": bundle.RootUpgraded,
	})
}

func isActiveLocalIP(ipStr string) bool {
	want := net.ParseIP(strings.Trim(strings.TrimSpace(ipStr), "[]"))
	if want == nil {
		return false
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		ipNet, ok := a.(*net.IPNet)
		if ok && ipNet.IP != nil && ipNet.IP.Equal(want) {
			return true
		}
	}
	return false
}

func requestHostIP(reqHost string) string {
	h := strings.TrimSpace(reqHost)
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	if ip := net.ParseIP(h); ip != nil {
		return ip.String()
	}
	return ""
}

// shouldSwitchListenIPForCollab 判断当前代理监听 IP 是否会导致协同手机无法连入：
// 1. 回环地址无法接受局域网连接；
// 2. 固定绑定的旧网卡 IP 已不在本机活跃网卡上（切网/DHCP 后常见）；
// 3. 手机实际通过本机另一块网卡 IP 抵达控制端口，与当前锁死的 listenIP 不一致。
func shouldSwitchListenIPForCollab(listenIP, reqHost string) bool {
	lip := strings.Trim(strings.TrimSpace(listenIP), "[]")
	if lip == "" || lip == "127.0.0.1" || lip == "::1" {
		return true
	}
	if lip == "0.0.0.0" || lip == "::" {
		return false
	}
	if !isActiveLocalIP(lip) {
		return true
	}
	if hostIP := requestHostIP(reqHost); hostIP != "" {
		parsedHost := net.ParseIP(hostIP)
		parsedListen := net.ParseIP(lip)
		if parsedHost != nil && !parsedHost.IsLoopback() && parsedListen != nil && !parsedHost.Equal(parsedListen) {
			return true
		}
	}
	return false
}

// handleCollabStartCapture 允许已配对的手机在协同点击「开始抓包」时自动唤起桌面端开启抓包监听。
func (a *Server) handleCollabStartCapture(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.cfgMu.Lock()
	wasCapturing := a.cfg.Capturing
	port := a.cfg.Port
	listenIP := strings.TrimSpace(a.cfg.ListenIP)
	a.cfgMu.Unlock()

	needSwitchListen := shouldSwitchListenIPForCollab(listenIP, r.Host)
	if running, liveAddr := a.srv.Status(); running && wasCapturing && !needSwitchListen {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"capturing":  true,
			"proxyPort":  port,
			"uiPort":     a.uiPortNumber(),
			"instanceId": a.serverInstanceID(),
			"listen":     liveAddr,
			"alreadyOn":  true,
		})
		return
	}

	// 若桌面端监听在回环、失效旧网卡 IP 或与手机连入网卡不一致，自动切换为 0.0.0.0（全网卡）以保证协同可达。
	a.cfgMu.Lock()
	prevListenIP := a.cfg.ListenIP
	prevCapturing := a.cfg.Capturing
	if needSwitchListen {
		a.cfg.ListenIP = "0.0.0.0"
	}
	a.cfg.Capturing = true
	a.capturingExplicit = true
	a.cfgMu.Unlock()

	addr, err := a.applyListenEx(true, false)
	if err != nil {
		a.cfgMu.Lock()
		a.cfg.Capturing = prevCapturing
		a.cfg.ListenIP = prevListenIP
		a.cfgMu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	a.saveConfig()
	a.cfgMu.Lock()
	port = a.cfg.Port
	a.cfgMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"capturing":  true,
		"proxyPort":  port,
		"uiPort":     a.uiPortNumber(),
		"instanceId": a.serverInstanceID(),
		"listen":     addr,
	})
}

// handleCollabRulesBundle 一次性返回桌面端 4 类规则（重写 / 断点 / 网关 / 限速）的完整快照与总开关，
// 供手机端工具页在协同连接期间单次往返拉齐全部数据。
func (a *Server) handleCollabRulesBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	rwCfg := a.srv.RewriteConfig()
	if rwCfg == nil {
		rwCfg = &proxy.RewriteConfig{Enabled: true, Folders: []string{}}
	}
	rwRules := a.srv.Rules()
	if rwRules == nil {
		rwRules = []*proxy.Rule{}
	}
	bp := a.srv.Breakpoints()
	if bp == nil {
		bp = &proxy.BreakpointStore{Folders: []string{}, Items: []*proxy.Breakpoint{}}
	}
	if bp.Items == nil {
		bp.Items = []*proxy.Breakpoint{}
	}
	if bp.Folders == nil {
		bp.Folders = []string{}
	}
	pendings := a.srv.Pendings()
	if pendings == nil {
		pendings = []*proxy.PendingBreakpoint{}
	}
	gw := a.srv.GatewayConfig()
	gwOut := *gw
	if gwOut.Folders == nil {
		gwOut.Folders = []string{}
	}
	if gwOut.Entries == nil {
		gwOut.Entries = []proxy.GatewayEntry{}
	}
	th := a.srv.ThrottleConfig()
	thOut := *th
	if thOut.Profiles == nil {
		thOut.Profiles = []proxy.ThrottleProfile{}
	}

	a.cfgMu.Lock()
	bpTimeoutSec := a.cfg.BreakpointTimeoutSec
	a.cfgMu.Unlock()

	autoHL := a.srv.AutoHLConfig()
	if autoHL.Colors == nil {
		autoHL.Colors = map[string]proxy.AutoHLRule{}
	}
	a.sslmu.Lock()
	sslCfg := a.loadSSLProxying().Cfg
	a.sslmu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"rewrite": map[string]any{
			"enabled": rwCfg.Enabled,
			"folders": rwCfg.Folders,
			"rules":   rwRules,
		},
		"breakpoints":          bp,
		"pendingBreakpoints":   len(pendings),
		"breakpointTimeoutSec": bpTimeoutSec,
		"gateway":              gwOut,
		"throttle":             thOut,
		"autoHighlight":        autoHL,
		"sslProxying":          sslCfg,
	})
}

// rewriteUploadMaxBytes 限制重写本地响应文件上传上限为 16MB（JSON base64 包壳放宽至 24MB）。
const (
	rewriteUploadMaxBytes = 16 << 20
	rewriteUploadMaxJSON  = 24 << 20
)

func (a *Server) rewriteFilesDir() string {
	if a.certMgr != nil {
		dir := filepath.Dir(a.certMgr.CAPEMPath())
		if dir != "" && dir != "." {
			return filepath.Join(dir, "rewrite_files")
		}
	}
	a.cfgMu.Lock()
	sp := strings.TrimSpace(a.cfg.StoragePath)
	a.cfgMu.Unlock()
	if sp != "" {
		return filepath.Join(sp, "rewrite_files")
	}
	return "rewrite_files"
}

func sanitizeUploadFilename(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == ".." {
		base = "body.bin"
	}
	var b strings.Builder
	for _, r := range base {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 32:
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" || out == "." || out == ".." {
		return "body.bin"
	}
	if len(out) > 96 {
		ext := filepath.Ext(out)
		if len(ext) > 16 {
			ext = ""
		}
		out = out[:96-len(ext)] + ext
	}
	return out
}

// handleRewriteUpload 保存客户端上传的重写替换正文文件（供手机单体与协同共用）。
func (a *Server) handleRewriteUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Filename string `json:"filename"`
		Data     string `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, rewriteUploadMaxJSON)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json: " + err.Error()})
		return
	}
	raw, err := base64.StdEncoding.DecodeString(req.Data)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid base64: " + err.Error()})
		return
	}
	if len(raw) > rewriteUploadMaxBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreCollabFileOver16m)})
		return
	}
	dir := a.rewriteFilesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreCollabUploadMkdirFail, "err", err)})
		return
	}
	cleanName := sanitizeUploadFilename(req.Filename)
	dstName := fmt.Sprintf("%d_%s", time.Now().UnixMilli(), cleanName)
	dstPath := filepath.Join(dir, dstName)
	if abs, err := filepath.Abs(dstPath); err == nil {
		dstPath = abs
	}
	if err := os.WriteFile(dstPath, raw, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreCollabSaveFileFail, "err", err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"path": dstPath,
		"name": cleanName,
		"size": len(raw),
	})
}

// handleBreakpointTimeout 读/写断点默认挂起超时时间（秒；0 表示使用默认 60 秒，自定义范围 5~600）。
func (a *Server) handleBreakpointTimeout(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.cfgMu.Lock()
		sec := a.cfg.BreakpointTimeoutSec
		a.cfgMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"timeoutSec": sec,
		})
	case http.MethodPut, http.MethodPost:
		var req struct {
			TimeoutSec int `json:"timeoutSec"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid json: " + err.Error()})
			return
		}
		if req.TimeoutSec != 0 && (req.TimeoutSec < 5 || req.TimeoutSec > 600) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreProxyApiBpTimeoutRange)})
			return
		}
		a.cfgMu.Lock()
		a.cfg.BreakpointTimeoutSec = req.TimeoutSec
		a.breakpointTimeoutExplicit = true
		a.cfgMu.Unlock()
		if a.srv != nil {
			a.srv.SetBreakpointTimeoutSec(req.TimeoutSec)
		}
		a.saveConfig()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"timeoutSec": req.TimeoutSec,
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) handleCollabRewriteUpload(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleRewriteUpload(w, r)
}

func (a *Server) handleCollabDynamicInspect(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleDynamicInspect(w, r)
}

func (a *Server) handleCollabDynamicRecent(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleDynamicRecent(w, r)
}

func (a *Server) handleCollabModifyInspect(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleModifyInspect(w, r)
}

func (a *Server) handleCollabModifyPreview(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleModifyPreview(w, r)
}

func (a *Server) handleCollabFilterValidate(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleFilterValidate(w, r)
}

func (a *Server) handleCollabBreakpointExtend(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleBreakpointExtend(w, r)
}

func (a *Server) handleCollabBreakpointBody(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleBreakpointBody(w, r)
}

func (a *Server) handleCollabBreakpointTimeout(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleBreakpointTimeout(w, r)
}

func (a *Server) handleCollabRewrite(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleRules(w, r)
}

func (a *Server) handleCollabRewriteConfig(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleRewriteConfig(w, r)
}

func (a *Server) handleCollabBreakpoints(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleBreakpoints(w, r)
}

func (a *Server) handleCollabBreakpointsPending(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleBreakpointsPending(w, r)
}

func (a *Server) handleCollabBreakpointResolve(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleBreakpointResolve(w, r)
}

func (a *Server) handleCollabGateway(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleGateway(w, r)
}

func (a *Server) handleCollabThrottle(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleThrottle(w, r)
}

func (a *Server) handleCollabThrottlePresets(w http.ResponseWriter, r *http.Request) {
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	a.handleThrottlePresets(w, r)
}

// handleCollabMCPInfo 向已配对的局域网手机端提供桌面端 MCP 只读元数据（绝不下发令牌明文/掩码或台账）。
func (a *Server) handleCollabMCPInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !a.checkCollabAccess(w, r, true) {
		return
	}
	st := a.mcpStatusSnapshot()
	hostName, _ := os.Hostname()
	if strings.TrimSpace(hostName) == "" {
		hostName = "qing Desktop"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"desktopName":  hostName,
		"available":    st.Available,
		"endpoint":     st.Endpoint,
		"clients":      st.Clients,
		"tokenEnabled": st.TokenEnabled,
		"toolCount":    len(st.Tools),
		"tools":        st.Tools,
		"toolLabels":   st.ToolLabels,
		"error":        st.Error,
	})
}
