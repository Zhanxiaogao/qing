// ui_newui.go —— 新前端切换通道（工单 #21 / 方案 §4.2）：同一个二进制同时携带
// 旧前端与新前端，按路由决定由谁响应。
//
// 三块内容：
//
//   - dist 嵌入：`//go:embed all:dist`。dist/ 下入库的只有占位文件 .gitkeep
//     （保证任何检出状态下 embed 都能编译——纯 Go 开发者不装 Node 也能 build）；
//     Vite 产物输出到子目录 app/，不入库（根 .gitignore）。`all:` 前缀必须保留：
//     普通 embed 模式不匹配点开头的文件。旧前端资源的 embed（uisrv.go 的 uiFS）
//     原样保留到 Phase 4。
//
//   - 路由登记表 newUIRoutes：「路由 → 新入口」登记，每条带「已切换」标记
//     （GLOSSARY：路由登记表 / 路由切换——登记 ≠ 默认启用）。
//
//   - 运行期开关 QING_NEW_UI（newUIActive）：
//
//     | 取值                                                | 效果                                   |
//     |-----------------------------------------------------|----------------------------------------|
//     | 未设置                                              | 只有已切换的已迁移路由走新前端         |
//     | 0/false/off/no/disable/disabled（与 QING_UI_DISK 同集合） | 全部走旧前端                     |
//     | 逗号分隔的路由列表，如 qr,settings                   | 列表里的已迁移路由走新前端（含尚未切换的，用于定向试用），其余走旧前端 |
//     | all                                                 | 全部已迁移路由走新前端（含尚未切换的） |
//
//     无论哪种取值，入口产物缺失一律回退旧前端；列表里未知或未迁移的路由名忽略。
//
//     优先级（评审 m1，有意为之）：否定值只匹配**整个取值**；列表模式里的否定 token
//     （off/0/…）按未知项忽略 ⇒ `off,qr`、`0,qr` 会服务新前端。要全部走旧前端，
//     否定值必须单独给（`QING_NEW_UI=off`），不能拼进列表。
//
// 静态资源 /assets/*（handleNewUIAssets）：映射到 dist/app/assets/，带内容哈希的
// 分片长缓存 immutable，路径清洗（禁止 ..，限定在 assets/ 下），按扩展名给 Content-Type。
//
// 磁盘热重载（dist/ 子路径、目录级快照）与界面指纹属工单 #22，不在此处。
package uisrv

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// newDistFS 返回以 dist/ 为根的产物 FS：入口路径形如 app/qr.html（与登记表的
// entry 字段同基准）。fs.Sub 恒成功（dist 目录由占位文件保证存在），错误分支
// 仅为满足编译器，回退整棵 embed（读方按「入口缺失回退旧前端」处理）。
func newDistFS() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		return distFS
	}
	return sub
}

// newUIEntry 是路由登记表的一条登记：「路由 → 新入口」+「已切换」标记。
type newUIEntry struct {
	// entry 是新入口 HTML 在 dist FS 内的路径（dist/ 为根，如 "app/qr.html"）。
	// Vite 多入口按窗口群组合并（方案 §4.1）：多个路由可指向同一入口 HTML。
	entry string
	// switched 是「已切换」标记：QING_NEW_UI 未设置时仅已切换路由走新前端。
	// 路由切换 = 置 true 并合入集成分支（GLOSSARY「路由切换」）；Phase 0 不切。
	switched bool
}

// newUIRoutes 是路由登记表（GLOSSARY：路由登记表）。
//
// 登记的路由必须是壳能力契约包 shellapi.Specs 的 25 路独立窗口表内的基路由
// （主窗 "/" 留到 Phase 4），由 TestNewUIRoutes_MembershipPin 钉住；
// 不要照抄 childlibs 的子窗裁剪表——那张表漏了 /upstream。
// Phase 0 只登记 /qr（试点窗口）且未切换；后续工单随迁移进度追加登记 / 置切换。
var newUIRoutes = map[string]newUIEntry{
	"/qr": {entry: "app/qr.html"},
}

// newUIEnv 是运行期开关的环境变量名（语义见文件头表格）。
const newUIEnv = "QING_NEW_UI"

// newUIActive 报告 route 本次是否应由新前端响应。
// 每请求读环境变量（与 childLibsEnabled / uiDiskEnabled 同风格），
// 单测才能用 t.Setenv 按用例切开关。route 取 r.URL.Path（只看路径，
// 查询串原样留给浏览器，多实例 ?id= 不受影响）。
func newUIActive(route string) bool {
	entry, ok := newUIRoutes[route]
	if !ok {
		return false // 未迁移路由永远走旧前端
	}
	v := strings.ToLower(strings.TrimSpace(os.Getenv(newUIEnv)))
	switch v {
	case "":
		return entry.switched // 未设置：只有已切换的已迁移路由
	case "0", "false", "off", "no", "disable", "disabled":
		return false // 否定值：全部旧前端（一键切回）
	case "all":
		return true // 全部已迁移路由（含尚未切换的）
	}
	// 逗号分隔的路由列表：列表内的已登记路由启用（含未切换的，定向试用）；
	// 项可带可不带前导 "/"，大小写不敏感；未知 / 未登记项忽略（空项同理）。
	want := strings.TrimPrefix(route, "/")
	for _, item := range strings.Split(v, ",") {
		if strings.TrimPrefix(strings.TrimSpace(item), "/") == want {
			return true
		}
	}
	return false
}

// serveNewUI 命中「已迁移路由 + 开关允许 + 入口产物可读」时直接写新入口 HTML
// 并返回 true——跳过子窗依赖裁剪（旧 index.html 的裁剪规则对新前端无意义）。
// 返回 false = 不归新前端（未登记 / 开关拒绝 / **产物缺失**），调用方走旧前端。
// 入口缺失回退旧前端是本函数的硬契约：产物没构建时任何开关取值下行为都不变。
func (a *Server) serveNewUI(w http.ResponseWriter, route string) bool {
	if a.dist == nil {
		return false
	}
	if !newUIActive(route) {
		return false
	}
	entry, ok := newUIRoutes[route]
	if !ok {
		return false
	}
	data, err := fs.ReadFile(a.dist, entry.entry)
	if err != nil {
		return false // 产物缺失一律回退旧前端
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// 入口 HTML 不长缓存：刷新即生效（长缓存只给带内容哈希的分片）。
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
	return true
}

// ---- 静态资源 /assets/* ----

// newUIAssetsPrefix 是新前端分片的 URL 前缀（routes() 注册 /assets/），
// 映射到产物目录的 dist/app/assets/ 下。
const newUIAssetsPrefix = "/assets/"

// distAssetsDir 是分片在 dist FS 内的目录（dist/ 为根）。
const distAssetsDir = "app/assets"

// viteHashSuffix 匹配 Vite 内容哈希文件名（[name]-[8位hash].[ext]，hash 取
// base64url 字符集）。带哈希的分片内容不变 ⇒ 长缓存 immutable。
var viteHashSuffix = regexp.MustCompile(`-[A-Za-z0-9_-]{8}(\.[A-Za-z0-9]+)+$`)

// distAssetContentType 按扩展名给出 Content-Type。不用 mime.TypeByExtension：
// 它读系统 mime 数据库，跨平台结果不一致（.js 在不同 OS 会给不同值），
// 与旧前端 handleUI 逐扩展名显式声明的做法保持一致。
func distAssetContentType(name string) string {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 {
		return "application/octet-stream"
	}
	switch strings.ToLower(name[dot+1:]) {
	case "js", "mjs":
		return "application/javascript; charset=utf-8"
	case "css":
		return "text/css; charset=utf-8"
	case "html":
		return "text/html; charset=utf-8"
	case "svg":
		return "image/svg+xml"
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	case "ico":
		return "image/x-icon"
	case "woff2":
		return "font/woff2"
	case "woff":
		return "font/woff"
	case "ttf":
		return "font/ttf"
	case "json", "map":
		return "application/json"
	case "txt":
		return "text/plain; charset=utf-8"
	}
	return "application/octet-stream"
}

// handleNewUIAssets 服务新前端分片：/assets/<name> → dist/app/assets/<name>。
//
// 安全与契约：
//   - 路径清洗：名字含 ".."、非 fs.ValidPath（根绝路径穿越——a.dist 是 fs.FS，
//     从不触碰操作系统路径）；越界一律 404。
//   - Content-Type 按扩展名（浏览器拒收错型样式表）。
//   - 缓存：带内容哈希的分片 immutable（内容变 ⇒ 名字变 ⇒ 不怕旧副本）；
//     无哈希的给 no-cache（改了要能刷出来）。入口 HTML 的缓存策略在 serveNewUI。
//   - 产物缺失返回 404（与基线 /assets/* 落进 handleUI 的 404 同形）。
func (a *Server) handleNewUIAssets(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, newUIAssetsPrefix)
	// 「..」按子串整名拒绝（评审 n2）：比工单「禁止 ..」更严是有意的——即便形如
	// x..y-AbCdEf12.js 的合法分片名也会 404。安全方向从严，不为罕见命名开例外。
	if name == "" || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	rel := distAssetsDir + "/" + name
	if !fs.ValidPath(rel) {
		http.NotFound(w, r)
		return
	}
	if a.dist == nil {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(a.dist, rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", distAssetContentType(name))
	if viteHashSuffix.MatchString(name) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	_, _ = w.Write(data)
}
