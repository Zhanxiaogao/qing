package proxy

import "strings"

// clientModelFromUA 从 User-Agent 里**尽力**解析「客户端设备型号」，供列表/详情展示。
//
// 为什么是「尽力」：HTTP 协议本身不携带设备型号，唯一的线索就是 UA 字符串，
// 而写不写型号完全由客户端决定 ——
// - Android 系统默认 UA、WebView、内置浏览器会带："…Android 13; SM-G9910 Build/TP1A…"
// - OkHttp（大量 App 的默认 HTTP 栈）不带："okhttp/4.9.0"
// - 自研 / 空 UA 基本不带
//
// 所以抠不到一律返回空串，由前端按「未识别」处理 —— 绝不编造、绝不猜。
//
// 安全：纯字符串解析，不执行、不反射、不落盘；返回值限长，避免异常 UA
// 把超长内容灌进列表与历史存档。
func clientModelFromUA(ua string) string {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return ""
	}

	// ① Android：以 "Build/" 为锚点，向左取**最近**一个分隔符之后的内容。
	// 取最近的（而不是第一个）才能跨过 zh-CN 这类中间段：
	// "…; Android 13; SM-G9910 Build/TP1A…" → SM-G9910
	// "…; Android 13; zh-CN; SM-G9910 Build/TP1A…" → SM-G9910
	if i := strings.Index(ua, "Build/"); i > 0 {
		seg := ua[:i]
		if j := strings.LastIndexAny(seg, ";("); j >= 0 {
			seg = seg[j+1:]
		}
		if m := cleanClientModel(seg); m != "" {
			return m
		}
	}

	// ② iOS 家族：UA 里只有产品线，没有具体机型（iPhone 自身不上报 "iPhone 15 Pro"）。
	for _, fam := range []string{"iPhone", "iPad", "iPod touch", "Apple TV", "Apple Watch"} {
		if strings.Contains(ua, fam) {
			return fam
		}
	}

	// ③ 鸿蒙
	if strings.Contains(ua, "HarmonyOS") || strings.Contains(ua, "OpenHarmony") {
		return "HarmonyOS"
	}

	// ④ 有 Android 字样但抠不出机型（如未带 Build/ 的 Chrome Mobile UA）
	if strings.Contains(ua, "Android") {
		return "Android"
	}

	return ""
}

// cleanClientModel 规整候选片段：去空白与残留分隔符、限长、挡掉明显不是型号的串。
func cleanClientModel(seg string) string {
	seg = strings.Trim(strings.TrimSpace(seg), ";,)")
	seg = strings.TrimSpace(seg)
	if seg == "" || len(seg) > 40 {
		return ""
	}
	// 语言标签（zh-cn / en-US）不是型号
	if isLangTag(seg) {
		return ""
	}
	// 型号里不该出现这些字符；出现说明 UA 结构异常，当成没抠到
	if strings.ContainsAny(seg, "/()\\:") {
		return ""
	}
	return seg
}

// isLangTag 判断是否形如 "zh" / "zh-cn" / "en-US" 的纯字母语言标签。
func isLangTag(s string) bool {
	parts := strings.Split(s, "-")
	if len(parts) < 1 || len(parts) > 2 {
		return false
	}
	for _, p := range parts {
		if len(p) < 2 || len(p) > 3 {
			return false
		}
		for i := 0; i < len(p); i++ {
			c := p[i]
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
				return false
			}
		}
	}
	return true
}
