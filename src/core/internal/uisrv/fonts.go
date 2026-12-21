package uisrv

import (
	"net/http"
	"sync"

	"qing/core/internal/i18n"
)

// 「界面字体」桥。
//
// 为什么需要它：设置里新增「界面字体」，可选本机系统字体。WKWebView / WebView2 都
// 没有字体枚举 API（Chrome 的 queryLocalFonts 需要权限弹窗且 Safari 不支持，刻意
// 不用），所以「本机装了哪些字体」只能由桌面壳在 Go 侧枚举（mac: CoreText，
// Windows: GDI EnumFontFamiliesEx）。
//
// 与 pickdir.go / savefile.go / reveal.go 完全同构：
// - 桌面壳启动时注册实现（能拿到自己进程所在机器的真实字体表）；
// - 无窗口内核（cmd/core）与普通浏览器不注册 ⇒ 本接口回 501；
// - 前端看到 501 / 非 200 / 空表时回退内置精选字体列表（「当前默认 / 跟随系统」
// 两项不依赖本接口，任何运行方式都可用）。
//
// 接口契约（前端用）：
//
// GET /api/fonts
// 200 {"ok":true,"fonts":[{"family":"PingFang SC","name":"苹方-简"},…]}
// 405 非 GET
// 500 枚举失败（错误原文在 error）
// 501 {"ok":false,"reason":"no-font-list"} 当前运行方式没有字体枚举能力
//
// family = 可直接写进 CSS font-family 的族名（前端应用时用它，显示时优先用 name）；
// name = 本地化显示名，可为空 —— 前端为空/缺省时回退用 family 展示。
// 排序口径：壳只做去重与确定性排序，最终展示顺序由前端 localeCompare 按本地化名排。
type FontFamily struct {
	Family string `json:"family"`
	Name   string `json:"name,omitempty"`
}

// FontListHook 由桌面壳实现：枚举本机可选字体族。返回空表不算错误
// （前端按「枚举不可用」回退精选列表）。
type FontListHook func() ([]FontFamily, error)

var (
	fontListMu   sync.Mutex
	fontListHook FontListHook
)

// SetFontListHook 注册字体枚举实现；传 nil = 取消注册（回到 501 行为）。
func SetFontListHook(fn FontListHook) {
	fontListMu.Lock()
	fontListHook = fn
	fontListMu.Unlock()
}

func currentFontListHook() FontListHook {
	fontListMu.Lock()
	defer fontListMu.Unlock()
	return fontListHook
}

// handleFonts 见文件头契约。
func (a *Server) handleFonts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrGetOnly)})
		return
	}
	hook := currentFontListHook()
	if hook == nil {
		// 「能力缺失」不是错误：web 壳 / 内核模式下前端走精选回退列表。
		writeJSON(w, http.StatusNotImplemented, map[string]any{"ok": false, "reason": "no-font-list"})
		return
	}
	fonts, err := hook()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if fonts == nil {
		fonts = []FontFamily{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "fonts": fonts})
}
