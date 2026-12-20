// Package i18n 提供 Go 内核与桌面原生壳共用的轻量多语言词典与区域解析。
// 无平台限制（不含 !android 标签），同时服务桌面端与 Android libqingcore.so。
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
)

const (
	// DefaultLocale 是词典缺键兜底的源语言基线。
	DefaultLocale = "zh-CN"
	// ModeSystem 表示跟随操作系统语言。
	ModeSystem = "system"
)

//go:embed locales/*.json
var localesFS embed.FS

var catalogs map[string]map[string]string
var activeLocale atomic.Value

// SetActiveLocale 更新当前进程生效语言（供不持有 http.Request 的底层包使用）。
func SetActiveLocale(locale string) {
	if norm := NormalizeLocale(locale); norm != "" {
		activeLocale.Store(norm)
	}
}

// ActiveLocale 返回当前进程生效语言（未设置时回退操作系统语言）。
func ActiveLocale() string {
	if v, ok := activeLocale.Load().(string); ok && v != "" {
		return v
	}
	return EffectiveSystemLocale()
}

// TActive 按当前进程生效语言返回译文。
func TActive(key string, args ...any) string {
	return T(ActiveLocale(), key, args...)
}

func init() {
	catalogs = make(map[string]map[string]string, len(AllLocales))
	for _, loc := range AllLocales {
		raw, err := localesFS.ReadFile("locales/" + loc + ".json")
		if err != nil {
			continue
		}
		var m map[string]string
		if err := json.Unmarshal(raw, &m); err != nil {
			continue
		}
		catalogs[loc] = m
	}
}

func matchPattern(s, pat string) bool {
	if strings.HasSuffix(pat, "*") {
		return strings.HasPrefix(s, strings.TrimSuffix(pat, "*"))
	}
	return s == pat
}

// NormalizeLocale 将任意 BCP-47 / POSIX 区域标签归一化为 AllLocales 之一；无法匹配时返回空串。
func NormalizeLocale(tag string) string {
	s := strings.TrimSpace(tag)
	if s == "" {
		return ""
	}
	// 去除 POSIX 编码或修饰后缀（例如 zh_CN.UTF-8@euro）
	if i := strings.IndexAny(s, ".@"); i >= 0 {
		s = s[:i]
	}
	s = strings.ToLower(strings.ReplaceAll(s, "_", "-"))
	for _, rule := range matchRules {
		for _, pat := range rule.Patterns {
			if matchPattern(s, pat) {
				return rule.Code
			}
		}
	}
	return ""
}

// NormalizeMode 校验并归一化用户设置的语言模式（"system" 或支持的具体语言代码）。
// 若传入非法值则返回空串（由调用方决定报错或回退）。
func NormalizeModeStrict(mode string) string {
	s := strings.TrimSpace(mode)
	if s == "" || strings.EqualFold(s, ModeSystem) {
		return ModeSystem
	}
	return NormalizeLocale(s)
}

// NormalizeMode 将任意输入归一化为合法模式，非法值回退为 ModeSystem。
func NormalizeMode(mode string) string {
	if m := NormalizeModeStrict(mode); m != "" {
		return m
	}
	return ModeSystem
}

// ResolveLocale 根据模式与系统区域标签解析实际生效语言，未命中兜底 SystemFallbackLocale（英文）。
func ResolveLocale(mode, systemTag string) string {
	norm := NormalizeMode(mode)
	if norm != ModeSystem {
		return norm
	}
	if loc := NormalizeLocale(systemTag); loc != "" {
		return loc
	}
	return SystemFallbackLocale
}

// EffectiveSystemLocale 探测当前操作系统语言并归一化（未匹配回退 SystemFallbackLocale）。
// 若环境变量 QING_LOCALE 非空且不为 system，优先按该值解析（便于 CI / 测试显式控制默认语言）。
func EffectiveSystemLocale() string {
	if env := strings.TrimSpace(os.Getenv("QING_LOCALE")); env != "" && !strings.EqualFold(env, ModeSystem) {
		if loc := NormalizeLocale(env); loc != "" {
			return loc
		}
		return SystemFallbackLocale
	}
	if loc := NormalizeLocale(detectSystemLocale()); loc != "" {
		return loc
	}
	return SystemFallbackLocale
}

// FromAcceptLanguage 按 RFC 权重解析 HTTP Accept-Language 头，返回首个命中的支持语言；未命中返回空串。
func FromAcceptLanguage(header string) string {
	type candidate struct {
		loc string
		q   float64
		idx int
	}
	parts := strings.Split(header, ",")
	cands := make([]candidate, 0, len(parts))
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		tag := part
		q := 1.0
		if semi := strings.IndexByte(part, ';'); semi >= 0 {
			tag = strings.TrimSpace(part[:semi])
			for _, param := range strings.Split(part[semi+1:], ";") {
				param = strings.TrimSpace(param)
				if strings.HasPrefix(strings.ToLower(param), "q=") {
					if v, err := strconv.ParseFloat(strings.TrimSpace(param[2:]), 64); err == nil {
						q = v
					}
				}
			}
		}
		if q <= 0 {
			continue
		}
		if loc := NormalizeLocale(tag); loc != "" {
			cands = append(cands, candidate{loc: loc, q: q, idx: i})
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].q != cands[j].q {
			return cands[i].q > cands[j].q
		}
		return cands[i].idx < cands[j].idx
	})
	return cands[0].loc
}

// T 返回指定语言下的译文；缺键时静默回退至 DefaultLocale，仍缺失则返回 key 本身。
// args 支持传入单个 map[string]any 或成对的 key, value 参数，用于替换模板中的 {name} 占位符。
func T(locale, key string, args ...any) string {
	loc := NormalizeLocale(locale)
	if loc == "" {
		loc = DefaultLocale
	}
	msg := ""
	if m := catalogs[loc]; m != nil {
		msg = m[key]
	}
	if msg == "" && loc != DefaultLocale {
		if m := catalogs[DefaultLocale]; m != nil {
			msg = m[key]
		}
	}
	if msg == "" {
		return key
	}
	if len(args) == 0 {
		return msg
	}
	var params map[string]any
	if len(args) == 1 {
		if kv, ok := args[0].(map[string]any); ok {
			params = kv
		}
	} else if len(args) >= 2 {
		params = make(map[string]any, len(args)/2)
		for i := 0; i+1 < len(args); i += 2 {
			params[fmt.Sprint(args[i])] = args[i+1]
		}
	}
	return formatICU(loc, msg, params)
}

// ErrorPayload 构造双轨错误响应体：同时携带稳定机器可读 code 与本地化用户可读 error。
func ErrorPayload(locale, code, key string, args ...any) map[string]any {
	return map[string]any{
		"ok":    false,
		"code":  code,
		"error": T(locale, key, args...),
	}
}
