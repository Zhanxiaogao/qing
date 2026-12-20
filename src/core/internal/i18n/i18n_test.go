package i18n

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestNormalizeLocale(t *testing.T) {
	cases := map[string]string{
		"zh-CN":       "zh-CN",
		"zh_CN.UTF-8": "zh-CN",
		"zh-SG":       "zh-CN",
		"zh-Hans-CN":  "zh-CN",
		"zh":          "zh-CN",
		"zh-TW":       "zh-TW",
		"zh-HK":       "zh-TW",
		"zh-MO":       "zh-TW",
		"zh-Hant-HK":  "zh-TW",
		"en":          "en",
		"en-US":       "en",
		"en_GB.UTF-8": "en",
		"en-XA":       "en-XA",
		"ja":          "ja",
		"ja-JP":       "ja",
		"ko":          "ko",
		"ko-KR":       "ko",
		"fr-FR":       "",
		"":            "",
	}
	for in, want := range cases {
		if got := NormalizeLocale(in); got != want {
			t.Errorf("NormalizeLocale(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveLocaleSystemFallback(t *testing.T) {
	if got := ResolveLocale(ModeSystem, "fr-FR"); got != "en" {
		t.Fatalf("ResolveLocale(system, fr-FR) = %q, want en", got)
	}
	if got := ResolveLocale(ModeSystem, "de-DE"); got != "en" {
		t.Fatalf("ResolveLocale(system, de-DE) = %q, want en", got)
	}
	if got := ResolveLocale(ModeSystem, "zh-HK"); got != "zh-TW" {
		t.Fatalf("ResolveLocale(system, zh-HK) = %q, want zh-TW", got)
	}
}

func TestEffectiveSystemLocaleEnvOverride(t *testing.T) {
	t.Setenv("QING_LOCALE", "en")
	if got := EffectiveSystemLocale(); got != "en" {
		t.Fatalf("QING_LOCALE=en got %q, want en", got)
	}
	t.Setenv("QING_LOCALE", "zh-CN")
	if got := EffectiveSystemLocale(); got != "zh-CN" {
		t.Fatalf("QING_LOCALE=zh-CN got %q, want zh-CN", got)
	}
	t.Setenv("QING_LOCALE", "fr-FR")
	if got := EffectiveSystemLocale(); got != SystemFallbackLocale {
		t.Fatalf("QING_LOCALE=fr-FR got %q, want %q", got, SystemFallbackLocale)
	}
}

func TestFromAcceptLanguage(t *testing.T) {
	if got := FromAcceptLanguage("fr-FR,ja-JP;q=0.9,en-US;q=0.8"); got != "ja" {
		t.Fatalf("got %q, want ja", got)
	}
	if got := FromAcceptLanguage("en-GB;q=0.5,zh-HK;q=0.9"); got != "zh-TW" {
		t.Fatalf("got %q, want zh-TW", got)
	}
	if got := FromAcceptLanguage("de-DE,fr;q=0.8"); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}

func TestCatalogCompletenessAndFallback(t *testing.T) {
	base := catalogs[DefaultLocale]
	if len(base) == 0 {
		t.Fatalf("default catalog %s is empty", DefaultLocale)
	}
	for _, loc := range AllLocales {
		m := catalogs[loc]
		if len(m) == 0 {
			t.Fatalf("catalog %s failed to load", loc)
		}
		for k := range base {
			if m[k] == "" {
				t.Errorf("catalog %s missing key %q", loc, k)
			}
		}
	}
	if got := T("en", KeyErrInvalidLocale, "mode", "xx"); got != "Unsupported locale mode: xx" {
		t.Errorf("interpolation got %q", got)
	}
	if got := T("en", "nonexistent.key"); got != "nonexistent.key" {
		t.Errorf("missing key fallback got %q", got)
	}
}

func TestErrorPayload(t *testing.T) {
	p := ErrorPayload("ja", "INVALID_JSON", KeyErrInvalidJson)
	if p["ok"] != false || p["code"] != "INVALID_JSON" {
		t.Fatalf("unexpected payload: %#v", p)
	}
	if p["error"] != catalogs["ja"][KeyErrInvalidJson] {
		t.Fatalf("unexpected localized error: %#v", p["error"])
	}
}

func TestICUCases(t *testing.T) {
	type icuCase struct {
		Name     string         `json:"name"`
		Locale   string         `json:"locale"`
		Template string         `json:"template"`
		Params   map[string]any `json:"params"`
		Expected string         `json:"expected"`
	}
	path := filepath.Join("..", "..", "..", "..", "i18n", "testdata", "icu_cases.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read icu_cases.json: %v", err)
	}
	var cases []icuCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("parse icu_cases.json: %v", err)
	}
	for _, tc := range cases {
		if got := formatICU(tc.Locale, tc.Template, tc.Params); got != tc.Expected {
			t.Errorf("[%s] formatICU(%q, %q, %v) = %q, want %q", tc.Name, tc.Locale, tc.Template, tc.Params, got, tc.Expected)
		}
	}
}
