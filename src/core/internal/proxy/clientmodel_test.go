package proxy

import (
	"strings"
	"testing"
)

func TestClientModelFromUA(t *testing.T) {
	cases := []struct {
		name string
		ua   string
		want string
	}{
		{"空 UA", "", ""},
		{"Android 系统默认（Dalvik）",
			"Dalvik/2.1.0 (Linux; U; Android 13; SM-G9910 Build/TP1A.220624.014)", "SM-G9910"},
		{"Android 带语言段（要跨过 zh-CN 取到机型）",
			"Mozilla/5.0 (Linux; U; Android 13; zh-CN; SM-G9910 Build/TP1A.220624.014)", "SM-G9910"},
		{"Android WebView（机型含空格）",
			"Mozilla/5.0 (Linux; Android 13; Pixel 7 Pro Build/TQ3A.230805.001; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/119.0.0.0 Mobile Safari/537.36",
			"Pixel 7 Pro"},
		{"Android 华为长机型名",
			"Mozilla/5.0 (Linux; Android 12; HUAWEI Mate 40 Pro Build/HUAWEIMate40Pro) AppleWebKit/537.36", "HUAWEI Mate 40 Pro"},
		{"Android 但没带 Build（只能给到 Android）",
			"Mozilla/5.0 (Linux; Android 10) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/90.0.4430.91 Mobile Safari/537.36", "Android"},
		{"OkHttp 不带机型", "okhttp/4.9.0", ""},
		{"iPhone（UA 只给产品线）",
			"Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148", "iPhone"},
		{"iPad", "Mozilla/5.0 (iPad; CPU OS 16_6 like Mac OS X) AppleWebKit/605.1.15", "iPad"},
		{"鸿蒙", "Mozilla/5.0 (Phone; HarmonyOS 4.0) AppleWebKit/537.36", "HarmonyOS"},
		{"Windows 桌面不返回", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36", ""},
		{"macOS 不返回", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36", ""},
		{"curl 不返回", "curl/8.4.0", ""},
		{"Go 默认 UA 不返回", "Go-http-client/1.1", ""},
		{"Build/ 前是语言段（不能把 zh-cn 当型号）",
			"Mozilla/5.0 (Linux; Android 13; zh-cn Build/TP1A)", "Android"},
		{"候选段含斜杠（结构异常，回落 Android）",
			"Mozilla/5.0 (Linux; Android 13; foo/bar Build/TP1A)", "Android"},
		{"超长候选段被拒（回落 Android）",
			"Mozilla/5.0 (Linux; Android 13; " + strings.Repeat("X", 60) + " Build/TP1A)", "Android"},
	}
	for _, c := range cases {
		if got := clientModelFromUA(c.ua); got != c.want {
			t.Errorf("%s:\n  ua   = %q\n  got  = %q\n  want = %q", c.name, c.ua, got, c.want)
		}
	}
}

// TestSummaryKeepsClientModel 是本改动的关键保证：
// 列表下发走 Summary（会清掉头与体），clientModel 必须活下来，
// 否则列表、工作台、历史批次都拿不到设备型号。
func TestSummaryKeepsClientModel(t *testing.T) {
	f := &Flow{
		ID:          "f-1",
		Method:      "GET",
		URL:         "https://example.com/a",
		ClientModel: "SM-G9910",
		ReqHeaders:  [][2]string{{"User-Agent", "x"}, {"Host", "example.com"}},
		RespHeaders: [][2]string{{"Server", "nginx"}},
		ReqBody:     "body",
		RespBody:    "body",
	}
	s := f.Summary()
	if s.ClientModel != "SM-G9910" {
		t.Fatalf("Summary() 丢掉了 clientModel，列表/历史将拿不到设备型号")
	}
	if len(s.ReqHeaders) != 0 || len(s.RespHeaders) != 0 || s.ReqBody != "" || s.RespBody != "" {
		t.Fatalf("Summary() 应清空头与体，实际：%d/%d/%q/%q",
			len(s.ReqHeaders), len(s.RespHeaders), s.ReqBody, s.RespBody)
	}
	// 原对象不能被改坏
	if len(f.ReqHeaders) != 2 || f.ReqBody == "" {
		t.Fatalf("Summary() 不应改动原 Flow")
	}
}

func TestIsLangTag(t *testing.T) {
	yes := []string{"zh", "en", "zh-cn", "en-US", "ja"}
	no := []string{"SM-G9910", "Pixel", "HUAWEI Mate 40 Pro", "Android", "x", "toolonglang"}
	for _, s := range yes {
		if !isLangTag(s) {
			t.Errorf("isLangTag(%q) 应为 true", s)
		}
	}
	for _, s := range no {
		if isLangTag(s) {
			t.Errorf("isLangTag(%q) 应为 false", s)
		}
	}
}
