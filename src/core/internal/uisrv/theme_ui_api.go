package uisrv

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"qing/core/internal/i18n"
	"qing/core/internal/sysops"
	"qing/core/internal/sysproc"
	"sort"
	"strings"
	"sync"
)

// handlePerfLog 接收前端「抓包性能安全阀」的进出降级事件。
//
// 为什么需要：极端流量下前端会临时切「每帧最多上屏 K 条」的聚合节奏（见 index.html
// PERF_DEGRADE_*），该行为刻意**不在界面上做任何提示**，故必须留下可事后对照的痕迹 ——
// 复用启动日志的落盘口（%APPDATA%\qing\startup.log，见 startup_log.go），TAG 由前端传入（默认 perf）。
//
// 低风险：宽松解析（字段缺失不报错）、body 上限 16KB、写失败静默（StartupLog 内部已 recover）。
func (a *Server) handlePerfLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false})
		return
	}
	var in struct {
		Tag string         `json:"tag"`
		KV  map[string]any `json:"kv"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 16<<10)).Decode(&in)
	tag := strings.TrimSpace(in.Tag)
	if tag == "" {
		tag = "perf"
	}
	// 固定键序：日志行可读、可 diff（map 遍历顺序随机，不排序每行都不一样）
	keys := make([]string, 0, len(in.KV))
	for k := range in.KV {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	args := make([]any, 0, len(keys)*2)
	for _, k := range keys {
		args = append(args, k, in.KV[k])
	}
	StartupLog(tag, args...)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handlePerfStats 报告 SSE 推送健康度（GET）。
//
// 用途：判断「列表缺行 / 长时间停在『进行中』」到底是内核推得比界面快（dropped>0），
// 还是界面渲染侧的问题 —— 加这个计数之前，丢弃是**静默**的，只能靠猜。
func (a *Server) handlePerfStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"dropped": a.srv.DroppedEvents(),
	})
}

// handleBootMark 接收前端首屏分段计时（window.__boot.marks），写入启动日志。
//
// 低风险只读小接口：宽松解析（字段缺失 / 类型不符都不报错），body 上限 64KB。
// 打点失败绝不影响前端 —— 始终返回 200。
func (a *Server) handleBootMark(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false})
		return
	}
	var in struct {
		Tag   string             `json:"tag"`
		Marks map[string]float64 `json:"marks"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in)
	tag := strings.TrimSpace(in.Tag)
	if tag == "" {
		tag = "web"
	}
	StartupLog(tag, bootMarksKV(in.Marks)...)
	fireBootHook(tag, in.Marks)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// bootMarksKV 把 marks 展开成 StartupLog 的「键,值」交替切片（值取整毫秒）。
// 已知键按固定顺序输出（便于人工 / 脚本解析），未知键按字母序补在后面 —— 什么键都不丢。
func bootMarksKV(m map[string]float64) []any {
	if len(m) == 0 {
		return nil
	}
	order := []string{
		"scriptStart", "initStart", "historyLoaded", "themeLoaded",
		"bootMaskHidden", "streamConnected", "firstRender",
		// 兼容示例 / 其它窗口可能用到的键名
		"navToPaint", "initAwaits",
	}
	kv := make([]any, 0, len(m)*2)
	seen := make(map[string]bool, len(m))
	for _, k := range order {
		if v, ok := m[k]; ok {
			kv = append(kv, k, int64(v))
			seen[k] = true
		}
	}
	rest := make([]string, 0, len(m))
	for k := range m {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		kv = append(kv, k, int64(m[k]))
	}
	return kv
}

// handleAppIcon 按**进程名**或**Android 包名**返回原始图标（PNG）。
//
// 故意只接受名称、不接受路径：本机进程的路径由 sysproc 在识别进程时内部登记，
// 手机应用的图标由 CMFA 推送后缓存在内存里，这样前端既拿不到本机绝对路径，
// 也不存在「传任意路径读文件」的口子。名称未登记或抽取失败一律 404，前端把 img 隐藏即可。
//
// /api/appicon?name=chrome.exe 本机进程图标（sysproc 抽 exe 资源）
// /api/appicon?pkg=com.tencent.mm 手机应用图标（CMFA 推送的 128×128 PNG）
func writePNGWithETag(w http.ResponseWriter, r *http.Request, data []byte, cacheControl string) {
	sum := sha256.Sum256(data)
	etag := `"` + hex.EncodeToString(sum[:8]) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", cacheControl)
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm != "" && (inm == etag || inm == "W/"+etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(data)
}

func (a *Server) handleAppIcon(w http.ResponseWriter, r *http.Request) {
	if pkg := strings.TrimSpace(r.URL.Query().Get("pkg")); pkg != "" {
		data := a.appIconByPackage(pkg)
		if len(data) == 0 {
			// 未到达的手机图标绝不缓存 404，防止后续同步补齐后浏览器仍命中旧失败态。
			w.Header().Set("Cache-Control", "no-store")
			http.NotFound(w, r)
			return
		}
		// 前端在图标版本号递增时会附带 _v 参数破缓存，此处启用强缓存 + ETag 消除列表重绘反复请求与闪烁。
		cc := "public, max-age=60, must-revalidate"
		if strings.TrimSpace(r.URL.Query().Get("_v")) != "" {
			cc = "public, max-age=86400, immutable"
		}
		writePNGWithETag(w, r, data, cc)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" || len(name) > 260 {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	// 查找优先级：
	// 1) 内存已登记进程（实时抓包最权威）→ 命中同时落盘刷新缓存；
	// 2) 磁盘持久缓存（%APPDATA%\qing\app-icons\desktop\，重启看历史零系统调用秒出）；
	// 3) 按需补查（运行中进程 → 注册表 App Paths → PATH/System32）→ 命中落盘缓存。
	data := sysproc.AppIconByName(name)
	if len(data) > 0 {
		if a.appIconCache != nil {
			a.appIconCache.PutDesktop(name, data)
		}
	} else {
		if a.appIconCache != nil {
			data = a.appIconCache.GetDesktop(name)
		}
		if len(data) == 0 {
			data = sysproc.ResolveAppIcon(name)
			if len(data) > 0 && a.appIconCache != nil {
				a.appIconCache.PutDesktop(name, data)
			}
		}
	}
	if len(data) == 0 {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	// 本机进程图标基本不变，结合 ETag 与一天缓存，避免列表重绘时反复回源解码。
	writePNGWithETag(w, r, data, "public, max-age=86400")
}

// handleAppPath 返回「本机进程名 → 可执行文件绝对路径」，供工作台右键「复制目录」。
//
// /api/apppath?name=WXWork.exe
//
// 只认 sysproc 内部登记过的名字（路径来自端口反查），**不接受路径入参、不读文件**；
// 未登记一律 404，前端据此把该项隐藏/提示。
func (a *Server) handleAppPath(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" && r.URL.Query().Get("what") == "docs" {
		a.handleDocsFolder(w, r)
		return
	}
	if name == "" || len(name) > 260 {
		http.NotFound(w, r)
		return
	}
	p := sysproc.AppPath(name)
	if p == "" {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, 200, map[string]any{"name": name, "path": p})
}

// handleFavicon 返回程序图标（外置 ui\ 优先，缺文件回落内嵌）。
// 需求②：窗口标题栏与浏览器标签页图标需与应用图标一致，
// 因此直接复用打包进 exe 的同一份 icon.ico，避免两处图形不一致。
func (a *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	data, err := a.ui.read("favicon.ico")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/x-icon")
	// 图标基本不变，按名称缓存一天，避免每次渲染工作台都回后端。
	// ⚠ 但**外置**那份必须「改完刷新即生效」⇒ 来源是磁盘时禁用长缓存，否则 F5 也刷不出来
	// （内容变了就不会再发请求，浏览器拿的是 24h 内的旧副本）。内嵌那份随 exe 发布、不变，照旧长缓存。
	//
	if a.ui.sourceOf("favicon.ico") == "disk" {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	_, _ = w.Write(data)
}

// handleUI 返回界面资源：exe 同级 ui\ 优先，缺文件回落内嵌（见 ui_assets.go）。
// 新前端切换通道（ui_newui.go）：命中已迁移路由且产物可读时直接返回新入口 HTML
// （serveNewUI 返回 false 的所有情形——未登记 / 开关拒绝 / 产物缺失——都走下面的旧路径，
// 逐字节保持原行为）。
func (a *Server) handleUI(w http.ResponseWriter, r *http.Request) {
	origPath := r.URL.Path
	if a.serveNewUI(w, origPath) {
		return
	}
	p := strings.TrimPrefix(origPath, "/")
	// /settings、/rewrite、/detail、/breakpoint、/bpexec、/bpresp、/gateway、/intercept、/qr、/ai：独立窗口与主窗口共用同一份界面，
	// 页面按路径切换模式。复用同一份 HTML/CSS/JS 是为了避免维护多套界面导致样式走样。
	// `intercept` 已拆分为 `mirror` 与 `script` 两个独立窗口，
	// 旧 `intercept` 路由按用户定板**删除**（不再作为独立窗口暴露）。
	if p == "" || p == "settings" || p == "rewrite" || p == "detail" ||
		p == "breakpoint" || p == "bpexec" || p == "bpresp" || p == "gateway" ||
		p == "mirror" || p == "script" || p == "scriptedit" || p == "scripttpl" ||
		p == "qr" || p == "ai" || p == "mcpwin" || p == "throttlewin" || p == "hostswin" || p == "ssl" ||
		p == "rewriteedit" || p == "bpedit" || p == "dynassist" || p == "modassist" ||
		// ：工具类窗口（见 cmd/desktop/toolwindows_windows.go）
		p == "terminal" || p == "codec" || p == "devtools" ||
		p == "ipquery" || p == "curlopt" || p == "reverseproxy" || p == "upstream" || p == "shortcuts" ||
		p == "grpc" || p == "protobuf" {
		p = "index.html"
	}
	if p == "index.html" {
		data, err := a.renderIndexHTML(origPath, a.EffectiveThemeOrDefault())
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
		return
	}
	data, hash, err := a.ui.readWithHash(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(p, ".html") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
	} else if strings.HasSuffix(p, ".js") {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		if hash != "" && r.URL.Query().Get("v") == hash {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-store")
		}
	} else if strings.HasSuffix(p, ".css") {
		// ：内联 <style> 外抽成 style.css ⇒ 必须显式给 text/css。
		// 否则 Go 按内容嗅探成 text/plain，标准模式下浏览器会拒收样式表（整页掉样式）。
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		if hash != "" && r.URL.Query().Get("v") == hash {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-store")
		}
	} else if strings.HasSuffix(p, ".json") {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if hash != "" && r.URL.Query().Get("v") == hash {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-store")
		}
	} else if strings.HasSuffix(p, ".woff2") {
		// Go 嗅探不出 woff2（会变 octet-stream），必须显式声明 MIME 与长缓存。
		w.Header().Set("Content-Type", "font/woff2")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else if strings.HasSuffix(p, ".svg") || strings.HasSuffix(p, ".png") {
		if strings.HasSuffix(p, ".svg") {
			w.Header().Set("Content-Type", "image/svg+xml")
		} else {
			w.Header().Set("Content-Type", "image/png")
		}
		if hash != "" && r.URL.Query().Get("v") == hash {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-store")
		}
	}
	w.Write(data)
}

var (
	ssrHTMLTag      = []byte(`<html lang="zh-CN" class="stale-hover">`)
	ssrHTMLLightTag = []byte(`<html lang="zh-CN" class="stale-hover light" data-ssr-theme="light">`)
	ssrHTMLDarkTag  = []byte(`<html lang="zh-CN" class="stale-hover" data-ssr-theme="dark">`)
	ssrBodyTag      = []byte(`<body class="booting">`)
	ssrBodyLightTag = []byte(`<body class="booting light">`)
)

// injectInitialTheme 在服务端返回 index.html 时直出当前有效明暗标记，消除首帧黑闪。
func injectInitialTheme(data []byte, effectiveTheme string) []byte {
	if effectiveTheme == "light" {
		out := bytes.Replace(data, ssrHTMLTag, ssrHTMLLightTag, 1)
		return bytes.Replace(out, ssrBodyTag, ssrBodyLightTag, 1)
	}
	return bytes.Replace(data, ssrHTMLTag, ssrHTMLDarkTag, 1)
}

// handleClipboardImage 把前端给的 PNG 字节写进系统剪贴板。
//
// 为什么不在前端用 navigator.clipboard.write 自己写（本轮新增的起因）：
// WebView2 / Chromium 写图片时只注册 PNG 自有格式 —— 微信能读，但资源管理器 / 画图
// 需要 CF_DIB，于是用户实测「复制成功、在桌面却粘不出来」。改由内核原生写
// CF_DIB（位图）+ CF_HDROP（临时 PNG 文件），各类接收方都能识别。
//
// 请求体：{"pngBase64":"..."}（也容忍直接传 data:image/png;base64,... 形式）
func (a *Server) handleClipboardImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		PNGBase64 string `json:"pngBase64"`
	}
	// LimitReader 兜底：避免畸形请求把整个大图读进内存之外的东西（64MB 上限）
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, i18n.ErrorPayload(a.RequestLocale(r), "INVALID_JSON", i18n.KeyErrInvalidJson))
		return
	}
	raw := strings.TrimSpace(in.PNGBase64)
	if i := strings.Index(raw, ","); i >= 0 && strings.HasPrefix(raw, "data:") {
		raw = raw[i+1:] // 容错：允许直接传 dataURL
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(data) == 0 {
		writeJSON(w, http.StatusBadRequest, i18n.ErrorPayload(a.RequestLocale(r), "INVALID_PNG", i18n.KeyErrInvalidPng))
		return
	}
	if err := sysops.SetClipboardImagePNG(data); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

var setClipboardTextFn = sysops.SetClipboardText

// handleClipboardText 把前端传入的纯文本写进系统剪贴板。
// 用于兜底 WKWebView 在异步拉取正文后用户手势失效、浏览器剪贴板写入被拒绝的场景。
func (a *Server) handleClipboardText(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<20)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, i18n.ErrorPayload(a.RequestLocale(r), "INVALID_JSON", i18n.KeyErrInvalidJson))
		return
	}
	if err := setClipboardTextFn(in.Text); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleTheme 查询/设置界面主题。
//
// 支持三种模式：
// - dark ：固定深色
// - light ：固定浅色
// - system ：跟随操作系统（暗/亮实时同步）
//
// config 里保存的是「用户选择的模式」；theme 字段始终保存实际生效的明暗，
// 这样 Windows 端窗口边框可以立即用 theme 值，而不必自己判断系统主题。
func (a *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.cfgMu.Lock()
		mode := a.cfg.Theme
		effective := a.cfg.EffectiveTheme
		a.cfgMu.Unlock()
		if mode == "" {
			mode = "dark"
		}
		// system 模式必须**每次现算**：存下来的 EffectiveTheme 是上一次的值，
		// 系统外观变了（或用户手动改了 Windows 的应用模式）之后它就是陈旧的。
		// 子窗口启动都拿这个值校准配色 ⇒ 返回陈旧值会把整个窗口刷成错误主题
		// 。
		if mode == "system" || effective == "" {
			effective = ResolveThemeMode(mode)
		}
		// 兼容老前端：theme 始终是实际生效的明暗值
		writeJSON(w, 200, map[string]any{"theme": effective, "mode": mode})
	case http.MethodPost:
		var in struct {
			Theme string `json:"theme"` // 实际生效值（dark|light）
			Mode  string `json:"mode"`  // 用户模式（dark|light|system），可选
		}
		json.NewDecoder(r.Body).Decode(&in)
		mode := in.Mode
		if mode != "light" && mode != "dark" && mode != "system" {
			// 未给 mode：按实际明暗值推断（兼容旧版前端）
			mode = in.Theme
		}
		if mode != "light" && mode != "dark" && mode != "system" {
			mode = "dark"
		}
		// 实际生效值：dark/light 一律以 mode 为准（避免陈旧 in.Theme 覆盖）；system 一律先清缓存再现算系统外观
		// （前端只知道自己的 prefers-color-scheme，那是 WebView2 的判断，不等于 Windows 的应用模式）。
		var effective string
		if mode == "light" || mode == "dark" {
			effective = mode
		} else {
			InvalidateSystemTheme()
			effective = ResolveThemeMode(mode)
		}
		a.cfgMu.Lock()
		a.cfg.Theme = mode
		a.cfg.EffectiveTheme = effective
		a.cfgMu.Unlock()
		a.saveConfig()
		// 通知桌面端立即同步窗口边框（替代轮询）
		a.notifyTheme(effective)
		writeJSON(w, 200, map[string]any{"ok": true, "theme": effective, "mode": mode})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// NotifySystemThemeChanged 在收到操作系统外观变更通知时刷新系统主题缓存；
// 若当前为 system 模式且生效明暗发生变化，立即向桌面端广播。
func (a *Server) NotifySystemThemeChanged() {
	InvalidateSystemTheme()
	a.cfgMu.Lock()
	mode := a.cfg.Theme
	prev := a.cfg.EffectiveTheme
	a.cfgMu.Unlock()
	if mode != "system" {
		return
	}
	effective := ResolveThemeMode("system")
	if effective == prev {
		return
	}
	a.cfgMu.Lock()
	if a.cfg.Theme != "system" {
		a.cfgMu.Unlock()
		return
	}
	a.cfg.EffectiveTheme = effective
	a.cfgMu.Unlock()
	a.notifyTheme(effective)
}

// EffectiveThemeOrDefault 返回实际生效的明暗主题，缺省为 "dark"。
// 供桌面端在启动时初始化窗口边框配色。
//
// theme=system 必须读 Windows 的应用外观（ResolveThemeMode）—— 修复前这里把 system
// 一律当 dark，导致窗口类背景刷 / WebView2 首屏底色在浅色系统上仍是近黑色（黑底根因）。
func (a *Server) EffectiveThemeOrDefault() string {
	a.cfgMu.Lock()
	defer a.cfgMu.Unlock()
	// system 模式每次现算（理由同 handleTheme 的 GET 分支）：存下来的 EffectiveTheme
	// 只在用户显式选 dark/light 时才是真源，system 下它会随系统外观变化而变陈旧。
	if a.cfg.Theme == "system" {
		return ResolveThemeMode(a.cfg.Theme)
	}
	if a.cfg.EffectiveTheme != "" {
		return a.cfg.EffectiveTheme
	}
	return ResolveThemeMode(a.cfg.Theme)
}

// themeSubs 主题变化订阅者（桌面端窗口边框用，替代 800ms 轮询）。
//
// 完整性修复 #9：原先用 sync.Map 是**假安全**。sync.Map 只保证自身读写安全，
// 挡不住「notifyTheme 正持 ch 准备发送」与「UnsubscribeTheme 关掉同一个 ch」
// 的竞争 —— 对已关闭 channel 发送会直接 panic 整个进程。
// 这里改成「一把互斥锁串行化订阅/退订/广播」，close 与 send 不可能交错。
var (
	themeSubsMu sync.Mutex
	themeSubs   = make(map[chan string]struct{})
)

// SubscribeTheme 订阅主题变化。返回的 channel 会在主题/模式变化时收到
// 实际生效的明暗值（"dark"/"light"），用于同步 Windows 窗口边框。
func (a *Server) SubscribeTheme() chan string {
	ch := make(chan string, 4)
	themeSubsMu.Lock()
	themeSubs[ch] = struct{}{}
	themeSubsMu.Unlock()
	return ch
}

// UnsubscribeTheme 取消订阅。
func (a *Server) UnsubscribeTheme(ch chan string) {
	themeSubsMu.Lock()
	if _, ok := themeSubs[ch]; ok {
		delete(themeSubs, ch)
		close(ch)
	}
	themeSubsMu.Unlock()
}

// notifyTheme 广播主题变化（非阻塞，慢订阅者丢弃旧值）。
func (a *Server) notifyTheme(effective string) {
	themeSubsMu.Lock()
	defer themeSubsMu.Unlock()
	for ch := range themeSubs {
		select {
		case ch <- effective:
		default:
			// 缓冲满：丢掉一个旧值再塞入最新值，保证订阅者最终拿到最新主题
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- effective:
			default:
			}
		}
	}
}
