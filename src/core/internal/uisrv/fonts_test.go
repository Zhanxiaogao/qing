package uisrv

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 只测**接口契约**（假钩子）：真实枚举在 cmd/desktop-mac（CoreText）与 cmd/desktop
// （GDI），无头环境验不了 —— 与 pickdir_test.go 同一分工口径。
// 覆盖：无钩子(501) / 成功与空表(200) / 钩子报错(500) / 方法不对(405)。

func getFonts(t *testing.T, method string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/fonts", nil)
	rec := httptest.NewRecorder()
	s := &Server{}
	s.handleFonts(rec, req)
	return rec
}

func TestFonts_NoHookReturns501(t *testing.T) {
	SetFontListHook(nil)
	rec := getFonts(t, http.MethodGet)
	if rec.Code != http.StatusNotImplemented {
		t.Fatalf("无钩子应回 501，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	if got := decodeBody(t, rec)["reason"]; got != "no-font-list" {
		t.Fatalf("reason 应为 no-font-list，实际 %v", got)
	}
}

func TestFonts_SuccessReturnsFamilyAndName(t *testing.T) {
	defer SetFontListHook(nil)
	SetFontListHook(func() ([]FontFamily, error) {
		return []FontFamily{
			{Family: "PingFang SC", Name: "苹方-简"},
			{Family: "Noto Sans SC"}, // name 缺省：前端回退用 family 展示
		}, nil
	})
	rec := getFonts(t, http.MethodGet)
	if rec.Code != http.StatusOK {
		t.Fatalf("有钩子应回 200，实际 %d（%s）", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if body["ok"] != true {
		t.Fatalf("ok 应为 true，实际 %v", body["ok"])
	}
	fonts, ok := body["fonts"].([]any)
	if !ok || len(fonts) != 2 {
		t.Fatalf("fonts 应为 2 元素数组，实际 %v", body["fonts"])
	}
	first, _ := fonts[0].(map[string]any)
	if first["family"] != "PingFang SC" || first["name"] != "苹方-简" {
		t.Fatalf("第一条应为 {family:PingFang SC, name:苹方-简}，实际 %v", first)
	}
}

func TestFonts_NilListSerializedAsEmptyArray(t *testing.T) {
	defer SetFontListHook(nil)
	SetFontListHook(func() ([]FontFamily, error) { return nil, nil })
	rec := getFonts(t, http.MethodGet)
	if rec.Code != http.StatusOK {
		t.Fatalf("空表也应回 200（前端按不可用回退），实际 %d", rec.Code)
	}
	fonts, ok := decodeBody(t, rec)["fonts"].([]any)
	if !ok || len(fonts) != 0 {
		t.Fatalf("fonts 应序列化为 []（而不是 null），实际 %v", fonts)
	}
}

func TestFonts_HookErrorIs500(t *testing.T) {
	defer SetFontListHook(nil)
	SetFontListHook(func() ([]FontFamily, error) { return nil, errors.New("boom") })
	rec := getFonts(t, http.MethodGet)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("钩子报错应回 500，实际 %d（%s）", rec.Code, rec.Body.String())
	}
}

func TestFonts_GetOnly(t *testing.T) {
	rec := getFonts(t, http.MethodPost)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST 应回 405，实际 %d（%s）", rec.Code, rec.Body.String())
	}
}
