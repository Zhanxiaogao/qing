// ui_bundle.go —— 界面静态资源内存合并（CSS/JS Bundle）、子路由 DOM 裁剪与预编译 HTML 缓存。
//
// 背景：
//  1. index.html 引入 18 个阻塞渲染的 CSS 与 70+ 个同步 JS，HTTP/1.1 同源 6 连接上限导致
//     严重瀑布流（实测主窗 nav→firstPaint ~1.73s，子窗 140-314ms 仅消耗在 HTML 正则+os.Stat）。
//  2. 所有 29 个窗口共用 3286 行 index.html，子窗口需要解析全部无关窗口的大块 DOM。
//
// 方案：
// · 服务端在内存中将连续外链 CSS 合并为 1 个 Bundle、将连续外链 JS（以含代码的内联 <script>
//
//	为界严格保序）合并为少量 Bundle，URL 带内容短哈希 `?v=<id>` 走 `immutable` 强缓存；
//
// · 仅裁剪确定互斥的独立顶层窗口 DOM 容器（公共浮层/弹窗/菜单/标题栏/#bootMask 一律保留）；
// · 缓存预编译 HTML，并在 disk 热重载时随源文件 mtime/size 变化自动失效重建；
// · 开关：QING_UI_BUNDLE=0/false/off/... 可随时回退原零散资源模式用于排障或 A/B 对比。
package uisrv

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const uiBundleEnv = "QING_UI_BUNDLE"

// uiBundleEnabled 默认开启；显式否定值关闭（与 QING_CHILD_LIBS / QING_UI_DISK 同口径）。
func uiBundleEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(uiBundleEnv))) {
	case "0", "false", "off", "no", "disable", "disabled":
		return false
	}
	return true
}

// childDOMKeepRoutes 定义「独立顶层窗口容器 id → 允许保留该容器的路由集合」。
// 仅纳入确定互斥的大块业务页面容器；公共浮层、确认框、Toast、菜单、标题栏与共享编辑对话框
// 不在此表内，在全部路由下完整保留，确保 29 个窗口零功能回归。
var childDOMKeepRoutes = map[string]map[string]bool{
	"bodyRow":      {"/detail": true},
	"setDrawer":    {"/settings": true},
	"aiPage":       {"/ai": true},
	"termPage":     {"/terminal": true},
	"codecPage":    {"/codec": true},
	"dtPage":       {"/devtools": true},
	"ipqPage":      {"/ipquery": true},
	"coPage":       {"/curlopt": true},
	"rpPage":       {"/reverseproxy": true},
	"scPage":       {"/shortcuts": true},
	"mcpPage":      {"/mcpwin": true},
	"throttlePage": {"/throttlewin": true},
	"hostsPage":    {"/hostswin": true},
	"gwPage":       {"/gateway": true},
	"sslPage":      {"/ssl": true},
	"qwPage":       {"/qr": true},
	"bpPage":       {"/breakpoint": true, "/bpedit": true},
	"bpexecPage":   {"/bpexec": true, "/bpresp": true},
	"itcPage":      {"/mirror": true, "/script": true, "/scriptedit": true, "/scripttpl": true},
	"grpcPage":     {"/grpc": true},
	"protoPage":    {"/protobuf": true},
}

// childDOMOrder 固定遍历顺序，保证每次编译输出字节完全确定。
var childDOMOrder = []string{
	"bodyRow", "setDrawer", "aiPage",
	"termPage", "codecPage", "dtPage", "ipqPage", "coPage", "rpPage", "scPage",
	"mcpPage", "throttlePage", "hostsPage",
	"gwPage", "sslPage", "qwPage", "bpPage", "bpexecPage", "itcPage",
	"grpcPage", "protoPage",
}

// trimDOMForChildRoute 仅对已知子路由裁剪无关的独立顶层窗口容器；
// 主窗（"/"、"/index.html"）与未知路由一律原样返回。
func trimDOMForChildRoute(data []byte, route string) []byte {
	if _, ok := childLibNeedsByRoute[route]; !ok {
		return data
	}
	out := data
	for _, id := range childDOMOrder {
		if keep := childDOMKeepRoutes[id]; keep[route] {
			continue
		}
		out = removeDivByID(out, id)
	}
	return out
}

// trimMainWindowUnused 剥离主窗路由下已彻底废弃页内入口、仅子窗专属的资源与容器，
// 减少主窗首屏 HTML/CSS/JS 解析体积，同时不影响子窗或独立回归探针。
func trimMainWindowUnused(data []byte) []byte {
	out := bytes.ReplaceAll(data, childLibTagHostsCSS, nil)
	out = bytes.ReplaceAll(out, childLibTagHostsJS, nil)
	out = bytes.ReplaceAll(out, childLibTagGrpcProtoCSS, nil)
	out = bytes.ReplaceAll(out, childLibTagGrpcWinJS, nil)
	out = bytes.ReplaceAll(out, childLibTagProtoWinJS, nil)
	out = removeDivByID(out, "hostsPage")
	out = removeDivByID(out, "grpcPage")
	out = removeDivByID(out, "protoPage")
	return out
}

// removeDivByID 精确移除 `<div ... id="<id>" ...>...</div>` 整块（按嵌套 <div> 配平）。
// 未找到或标签未配平时原样返回，避免破坏文档结构。
func removeDivByID(src []byte, id string) []byte {
	needle := []byte(`id="` + id + `"`)
	pos := 0
	for pos < len(src) {
		idx := bytes.Index(src[pos:], needle)
		if idx < 0 {
			return src
		}
		idx += pos
		// 向前找所属的 `<`（必须在同一开标签内，中间不能有 `>`）
		openStart := bytes.LastIndexByte(src[:idx], '<')
		if openStart < 0 || bytes.IndexByte(src[openStart:idx], '>') >= 0 {
			pos = idx + len(needle)
			continue
		}
		// 确认标签名就是 `<div`（后接空白或 `>`）
		after := src[openStart+1:]
		if len(after) < 4 || !bytes.EqualFold(after[:3], []byte("div")) || (after[3] != ' ' && after[3] != '\t' && after[3] != '\n' && after[3] != '\r' && after[3] != '>') {
			pos = idx + len(needle)
			continue
		}
		openEnd := bytes.IndexByte(src[idx:], '>')
		if openEnd < 0 {
			return src
		}
		openEnd += idx + 1
		// 自闭合 `<div .../>` 直接切掉即可
		if openEnd >= 2 && src[openEnd-2] == '/' {
			out := make([]byte, 0, len(src)-(openEnd-openStart))
			out = append(out, src[:openStart]...)
			out = append(out, src[openEnd:]...)
			return out
		}
		// 向下配平嵌套 `<div>` / `</div>`
		depth := 1
		scan := openEnd
		for scan < len(src) && depth > 0 {
			lt := bytes.IndexByte(src[scan:], '<')
			if lt < 0 {
				return src // 未配平，安全放弃
			}
			lt += scan
			// 跳过 HTML 注释 `<!-- ... -->`
			if bytes.HasPrefix(src[lt:], []byte("<!--")) {
				endCmt := bytes.Index(src[lt+4:], []byte("-->"))
				if endCmt < 0 {
					return src
				}
				scan = lt + 4 + endCmt + 3
				continue
			}
			gt := bytes.IndexByte(src[lt:], '>')
			if gt < 0 {
				return src
			}
			tagEnd := lt + gt + 1
			inner := src[lt+1 : lt+gt]
			if len(inner) >= 4 && inner[0] == '/' && bytes.EqualFold(inner[1:4], []byte("div")) && (len(inner) == 4 || inner[4] == ' ' || inner[4] == '\t' || inner[4] == '\n' || inner[4] == '\r') {
				depth--
				scan = tagEnd
				if depth == 0 {
					out := make([]byte, 0, len(src)-(tagEnd-openStart))
					out = append(out, src[:openStart]...)
					out = append(out, src[tagEnd:]...)
					return out
				}
				continue
			}
			if len(inner) >= 3 && bytes.EqualFold(inner[:3], []byte("div")) && (len(inner) == 3 || inner[3] == ' ' || inner[3] == '\t' || inner[3] == '\n' || inner[3] == '\r' || inner[3] == '/') {
				if inner[len(inner)-1] != '/' {
					depth++
				}
			}
			scan = tagEnd
		}
		return src
	}
	return src
}

type bundleEntry struct {
	kind    string // "css" or "js"
	content []byte
}

type htmlCacheKey struct {
	route       string
	theme       string
	childLibsOn bool
	bundleOn    bool
}

type htmlCacheEntry struct {
	html      []byte
	checkedAt time.Time
	files     []string
	hashes    map[string]string
}

type uiBundler struct {
	mu      sync.RWMutex
	bundles map[string]bundleEntry // key: "css:<id>" or "js:<id>"
	order   []string               // 简单 FIFO 上限控制，防热更新无限增长
	html    map[htmlCacheKey]*htmlCacheEntry
}

const maxBundleEntries = 96

func newUIBundler() *uiBundler {
	return &uiBundler{
		bundles: make(map[string]bundleEntry),
		html:    make(map[htmlCacheKey]*htmlCacheEntry),
	}
}

func (b *uiBundler) putBundle(kind, id string, content []byte) {
	k := kind + ":" + id
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, exists := b.bundles[k]; exists {
		return
	}
	b.bundles[k] = bundleEntry{kind: kind, content: content}
	b.order = append(b.order, k)
	for len(b.order) > maxBundleEntries {
		old := b.order[0]
		b.order = b.order[1:]
		delete(b.bundles, old)
	}
}

func (b *uiBundler) getBundle(kind, id string) ([]byte, bool) {
	b.mu.RLock()
	e, ok := b.bundles[kind+":"+id]
	b.mu.RUnlock()
	return e.content, ok
}

func bundleHash16(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

var (
	cssLinkTagRe   = regexp.MustCompile(`<link\s+rel="stylesheet"\s+href="/([^"?]+\.css)">`)
	scriptTagAnyRe = regexp.MustCompile(`(?s)<script(?:\s+src="/([^"?]+\.js)")?\s*>(.*?)</script>`)
	htmlCommentRe  = regexp.MustCompile(`(?s)<!--.*?-->`)
	jsBlockCmtRe   = regexp.MustCompile(`(?s)/\*.*?\*/`)
	jsLineCmtRe    = regexp.MustCompile(`(?m)//[^\n]*`)
)

// isWhitespaceOrHTMLComment 判断两段标签之间是否只隔着空白与 HTML 注释。
func isWhitespaceOrHTMLComment(seg []byte) bool {
	cleaned := htmlCommentRe.ReplaceAll(seg, nil)
	return len(bytes.TrimSpace(cleaned)) == 0
}

// isEmptyOrCommentJS 判断内联 <script> 的主体是否不含任何可执行语句（仅空白与注释）。
func isEmptyOrCommentJS(body []byte) bool {
	s := jsBlockCmtRe.ReplaceAll(body, nil)
	s = jsLineCmtRe.ReplaceAll(s, nil)
	return len(bytes.TrimSpace(s)) == 0
}

// bundleCSSLinks 将 HTML 中连续的本地 <link rel="stylesheet"> 合并为单个内存 CSS Bundle。
func (b *uiBundler) bundleCSSLinks(html []byte, u *uiAssets, used map[string]string) []byte {
	locs := cssLinkTagRe.FindAllSubmatchIndex(html, -1)
	if len(locs) == 0 {
		return html
	}
	var out bytes.Buffer
	out.Grow(len(html))
	cursor := 0
	i := 0
	for i < len(locs) {
		name := string(html[locs[i][2]:locs[i][3]])
		if !uiAssetAllowed(name) {
			out.Write(html[cursor:locs[i][1]])
			cursor = locs[i][1]
			i++
			continue
		}
		// 收集从 i 起连续的本地 CSS 标签
		j := i + 1
		names := []string{name}
		for j < len(locs) {
			gap := html[locs[j-1][1]:locs[j][0]]
			if !isWhitespaceOrHTMLComment(gap) {
				break
			}
			nextName := string(html[locs[j][2]:locs[j][3]])
			if !uiAssetAllowed(nextName) {
				break
			}
			names = append(names, nextName)
			j++
		}
		out.Write(html[cursor:locs[i][0]])
		if len(names) == 1 {
			h := u.hashOf(names[0])
			used[names[0]] = h
			if h != "" {
				out.WriteString(`<link rel="stylesheet" href="/` + names[0] + `?v=` + h + `">`)
			} else {
				out.Write(html[locs[i][0]:locs[i][1]])
			}
		} else {
			var buf bytes.Buffer
			allOK := true
			for _, n := range names {
				d, h, err := u.readWithHash(n)
				if err != nil {
					allOK = false
					break
				}
				used[n] = h
				buf.WriteString("\n/* --- ")
				buf.WriteString(n)
				buf.WriteString(" --- */\n")
				buf.Write(d)
				buf.WriteByte('\n')
			}
			if allOK {
				content := buf.Bytes()
				id := bundleHash16(content)
				b.putBundle("css", id, content)
				out.WriteString(`<link rel="stylesheet" href="/__bundle/css/` + id + `.css?v=` + id + `">`)
			} else {
				out.Write(html[locs[i][0]:locs[j-1][1]])
			}
		}
		cursor = locs[j-1][1]
		i = j
	}
	out.Write(html[cursor:])
	return out.Bytes()
}

// bundleScripts 将 HTML 中连续的本地 <script src="/...js"> 合并为少量内存 JS Bundle，
// 遇到含可执行语句的内联 <script> 或非空白 HTML 节点时立即分段，严格保持执行顺序。
func (b *uiBundler) bundleScripts(html []byte, u *uiAssets, used map[string]string) []byte {
	locs := scriptTagAnyRe.FindAllSubmatchIndex(html, -1)
	if len(locs) == 0 {
		return html
	}
	var out bytes.Buffer
	out.Grow(len(html))
	cursor := 0
	i := 0
	for i < len(locs) {
		// 检查是否为本地外链 <script src="...">
		if locs[i][2] < 0 {
			out.Write(html[cursor:locs[i][1]])
			cursor = locs[i][1]
			i++
			continue
		}
		name := string(html[locs[i][2]:locs[i][3]])
		if !uiAssetAllowed(name) {
			out.Write(html[cursor:locs[i][1]])
			cursor = locs[i][1]
			i++
			continue
		}
		names := []string{name}
		lastIncluded := i
		j := i + 1
		for j < len(locs) {
			gap := html[locs[j-1][1]:locs[j][0]]
			if !isWhitespaceOrHTMLComment(gap) {
				break
			}
			if locs[j][2] < 0 {
				// 中间夹着的内联 <script>：仅当纯空/纯注释时可安全跨过
				inlineBody := html[locs[j][4]:locs[j][5]]
				if isEmptyOrCommentJS(inlineBody) {
					j++
					continue
				}
				break
			}
			nextName := string(html[locs[j][2]:locs[j][3]])
			if !uiAssetAllowed(nextName) {
				break
			}
			names = append(names, nextName)
			lastIncluded = j
			j++
		}
		out.Write(html[cursor:locs[i][0]])
		if len(names) == 1 {
			h := u.hashOf(names[0])
			used[names[0]] = h
			if h != "" {
				out.WriteString(`<script src="/` + names[0] + `?v=` + h + `"></script>`)
			} else {
				out.Write(html[locs[i][0]:locs[i][1]])
			}
		} else {
			var buf bytes.Buffer
			allOK := true
			for _, n := range names {
				d, h, err := u.readWithHash(n)
				if err != nil {
					allOK = false
					break
				}
				used[n] = h
				buf.WriteString("\n;/* --- ")
				buf.WriteString(n)
				buf.WriteString(" --- */\n")
				buf.Write(d)
				buf.WriteString("\n;")
			}
			if allOK {
				content := buf.Bytes()
				id := bundleHash16(content)
				b.putBundle("js", id, content)
				out.WriteString(`<script src="/__bundle/js/` + id + `.js?v=` + id + `"></script>`)
			} else {
				out.Write(html[locs[i][0]:locs[lastIncluded][1]])
			}
		}
		cursor = locs[lastIncluded][1]
		i = lastIncluded + 1
	}
	out.Write(html[cursor:])
	return out.Bytes()
}

// renderIndexHTML 返回（并缓存）指定路由与主题的最终 HTML。
// 命中缓存且所有依赖源文件未变时直接返回，免去正则扫描、DOM 裁剪与 Bundle 拼接。
func (a *Server) renderIndexHTML(origPath, effectiveTheme string) ([]byte, error) {
	if a.bundler == nil {
		a.bundler = newUIBundler()
	}
	childLibsOn := childLibsEnabled()
	bundleOn := uiBundleEnabled()
	key := htmlCacheKey{
		route:       origPath,
		theme:       effectiveTheme,
		childLibsOn: childLibsOn,
		bundleOn:    bundleOn,
	}

	now := time.Now()
	a.bundler.mu.RLock()
	cached := a.bundler.html[key]
	a.bundler.mu.RUnlock()

	if cached != nil {
		// 在 statTTL 窗口内直接命中内存缓存（0 次 os.Stat、0 次正则）
		if a.ui.statTTL > 0 && now.Sub(cached.checkedAt) < a.ui.statTTL {
			return cached.html, nil
		}
		// 窗口到期：校验 index.html 及依赖源文件哈希，未变则直接续期复用
		unchanged := true
		for _, f := range cached.files {
			if a.ui.hashOf(f) != cached.hashes[f] {
				unchanged = false
				break
			}
		}
		if unchanged {
			a.bundler.mu.Lock()
			if cur := a.bundler.html[key]; cur == cached {
				cur.checkedAt = now
			}
			a.bundler.mu.Unlock()
			return cached.html, nil
		}
	}

	raw, idxHash, err := a.ui.readWithHash("index.html")
	if err != nil {
		return nil, err
	}
	used := map[string]string{"index.html": idxHash}
	if h := a.ui.hashOf("web/icons/sprite.svg"); h != "" {
		used["web/icons/sprite.svg"] = h
	}

	data := injectInitialTheme(raw, effectiveTheme)
	if childLibsOn && origPath != "/" && origPath != "/index.html" {
		if trimmed, ok := trimIndexForChildRoute(data, origPath); ok {
			data = trimmed
		}
	}
	if bundleOn {
		if origPath != "/" && origPath != "/index.html" {
			data = trimDOMForChildRoute(data, origPath)
		} else {
			data = trimMainWindowUnused(data)
		}
		data = a.bundler.bundleCSSLinks(data, a.ui, used)
		data = a.bundler.bundleScripts(data, a.ui, used)
		// 兜底为剩余未合并的单个资产标签（如有）补 ?v=<hash>
		data = a.ui.versionHTML(data)
	} else {
		data = a.ui.versionHTML(data)
	}

	files := make([]string, 0, len(used))
	for f := range used {
		files = append(files, f)
	}
	a.bundler.mu.Lock()
	a.bundler.html[key] = &htmlCacheEntry{
		html:      data,
		checkedAt: now,
		files:     files,
		hashes:    used,
	}
	a.bundler.mu.Unlock()
	return data, nil
}

// handleUIBundle 提供 `/__bundle/css/<id>.css` 与 `/__bundle/js/<id>.js` 内存打包资源。
func (a *Server) handleUIBundle(w http.ResponseWriter, r *http.Request) {
	if a.bundler == nil {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/__bundle/")
	var kind, id, contentType string
	switch {
	case strings.HasPrefix(rest, "css/") && strings.HasSuffix(rest, ".css"):
		kind = "css"
		id = strings.TrimSuffix(strings.TrimPrefix(rest, "css/"), ".css")
		contentType = "text/css; charset=utf-8"
	case strings.HasPrefix(rest, "js/") && strings.HasSuffix(rest, ".js"):
		kind = "js"
		id = strings.TrimSuffix(strings.TrimPrefix(rest, "js/"), ".js")
		contentType = "application/javascript; charset=utf-8"
	default:
		http.NotFound(w, r)
		return
	}
	content, ok := a.bundler.getBundle(kind, id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(content)
}
