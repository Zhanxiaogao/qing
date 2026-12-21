package uisrv

import (
	"encoding/json"
	"io"
	"net/http"
	"qing/core/internal/i18n"
	"strings"
)

// SetOnLocaleChange 注册语言生效值变更回调（供桌面原生壳动态刷新菜单与子窗标题）。
func (a *Server) SetOnLocaleChange(fn func(effective string)) {
	a.cfgMu.Lock()
	a.onLocaleChange = fn
	a.cfgMu.Unlock()
}

// EffectiveLocale 返回当前服务端配置解析后的生效语言（未命中时回退 zh-CN）。
func (a *Server) EffectiveLocale() string {
	a.cfgMu.Lock()
	mode := a.cfg.Locale
	a.cfgMu.Unlock()
	mode = i18n.NormalizeMode(mode)
	if mode != i18n.ModeSystem {
		return mode
	}
	return i18n.EffectiveSystemLocale()
}

// RequestLocale 解析单个请求应使用的语言：
// 1. 服务端显式指定了具体语言（mode != "system"）时，始终以服务端配置为准，
//    避免中文系统 WebView2 自动附带的 Accept-Language 把用户已切换的语言覆写回系统语言；
// 2. 服务端处于 "system" 模式时，优先采用 Accept-Language 命中的支持语言，未命中则回退操作系统语言。
func (a *Server) RequestLocale(r *http.Request) string {
	a.cfgMu.Lock()
	mode := i18n.NormalizeMode(a.cfg.Locale)
	a.cfgMu.Unlock()
	if mode != i18n.ModeSystem {
		return mode
	}
	if r != nil {
		if loc := i18n.FromAcceptLanguage(r.Header.Get("Accept-Language")); loc != "" {
			return loc
		}
	}
	return i18n.EffectiveSystemLocale()
}

// tReq 按请求语言返回本地化文案。
func (a *Server) tReq(r *http.Request, key string, args ...any) string {
	return i18n.T(a.RequestLocale(r), key, args...)
}

// writeAPIError 写入双轨错误响应：同时包含稳定机器可读 code 与本地化 error。
func (a *Server) writeAPIError(w http.ResponseWriter, r *http.Request, status int, code, key string, args ...any) {
	writeJSON(w, status, i18n.ErrorPayload(a.RequestLocale(r), code, key, args...))
}

// handleLocale 查询或设置界面语言模式（system | zh-CN | zh-TW | en | ja | ko）。
func (a *Server) handleLocale(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.cfgMu.Lock()
		mode := i18n.NormalizeMode(a.cfg.Locale)
		a.cfgMu.Unlock()
		effective := a.EffectiveLocale()
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"mode":      mode,
			"locale":    effective,
			"supported": i18n.SupportedLocales,
		})
	case http.MethodPost:
		var in struct {
			Mode   string `json:"mode"`
			Locale string `json:"locale"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, i18n.ErrorPayload(a.RequestLocale(r), "INVALID_JSON", i18n.KeyErrInvalidJson))
			return
		}
		raw := strings.TrimSpace(in.Mode)
		if raw == "" {
			raw = strings.TrimSpace(in.Locale)
		}
		norm := i18n.NormalizeModeStrict(raw)
		if norm == "" {
			writeJSON(w, http.StatusBadRequest, i18n.ErrorPayload(a.RequestLocale(r), "INVALID_LOCALE", i18n.KeyErrInvalidLocale, "mode", raw))
			return
		}
		a.cfgMu.Lock()
		a.cfg.Locale = norm
		cb := a.onLocaleChange
		a.cfgMu.Unlock()
		a.saveConfig()
		a.broadcastConfigChanged("locale")
		effective := a.EffectiveLocale()
		i18n.SetActiveLocale(effective)
		if cb != nil {
			cb(effective)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"mode":      norm,
			"locale":    effective,
			"supported": i18n.SupportedLocales,
		})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, i18n.ErrorPayload(a.RequestLocale(r), "METHOD_NOT_ALLOWED", i18n.KeyErrMethodNotAllowed))
	}
}
