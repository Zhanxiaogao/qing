package uisrv

// 过滤表达式在管理接口上的闸门测试。
//
// 为什么必须有这组测试：
// proxy/filter.go 里已经把「非法表达式」定义成 **fail closed（一律不命中）**，
// 这个选择本身是对的（宁可规则不生效，也不能误伤全部流量），但它带来一个副作用 ——
// 用户把表达式写错时会看到「规则配了却不生效」，而不是任何报错。
// 所以「保存前拒绝非法表达式」不是一个锦上添花的校验，而是这套 fail-closed 语义
// 能被用户接受的前提条件。这组测试钉住的就是这条前提。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// jsonReq 发一个带 application/json 的请求；RemoteAddr 固定为回环，
// 以便穿过 lanGuard 直达 csrfGuard 与业务处理。
// 固定 Accept-Language=zh-CN，避免英文 Linux CI 下本地化文案断言随宿主环境漂移。
func jsonReq(t *testing.T, srv *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", i18n.DefaultLocale)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func TestFilterValidateEndpoint(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	cases := []struct {
		name    string
		expr    string
		wantOK  bool
		wantSub string // 错误里应出现的片段（wantOK=false 时）
	}{
		{"合法-单个谓词", `~m POST`, true, ""},
		{"合法-组合", `~m POST && (~u /api/ || ~u /gateway/) && ~h Authorization:Bearer && !~u /health`, true, ""},
		{"合法-逗号列表", `~s 200, 204`, true, ""},
		{"合法-空表达式视为无过滤", ``, true, ""},
		{"合法-仅空白视为无过滤", `   `, true, ""},
		{"非法-未知谓词", `~x foo`, false, "位置"},
		{"非法-括号不闭合", `(~m GET`, false, "位置"},
		{"非法-多余内容", `~m GET ~m POST`, false, "多余"},
		{"非法-悬空运算符", `~m GET &&`, false, "缺少条件"},
		{"非法-正则写坏", `~u re:[`, false, ""},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b, _ := json.Marshal(map[string]string{"filter": c.expr})
			rec := jsonReq(t, srv, http.MethodPost, "/api/filter/validate", string(b))
			if rec.Code != 200 {
				t.Fatalf("状态码 = %d，期望 200（校验失败也是 200，它是查询不是错误）", rec.Code)
			}
			var got filterValidateResp
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("响应不是 JSON：%v / %s", err, rec.Body.String())
			}
			if got.OK != c.wantOK {
				t.Fatalf("表达式 %q：ok = %v，期望 %v（error=%q）", c.expr, got.OK, c.wantOK, got.Error)
			}
			if !c.wantOK {
				if got.Error == "" {
					t.Fatalf("表达式 %q：ok=false 却没给出 error，用户无从修改", c.expr)
				}
				if c.wantSub != "" && !strings.Contains(got.Error, c.wantSub) {
					t.Fatalf("表达式 %q：错误信息 %q 未包含 %q", c.expr, got.Error, c.wantSub)
				}
			}
		})
	}

	// 非 POST 一律 405：这是个只读接口，不该让 GET 也走一遍解析
	if rec := jsonReq(t, srv, http.MethodGet, "/api/filter/validate", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET 状态码 = %d，期望 405", rec.Code)
	}
	// 请求体不是 JSON → 400（而不是 200 里塞个 ok=false，避免掩盖协议错误）
	if rec := jsonReq(t, srv, http.MethodPost, "/api/filter/validate", "not-json"); rec.Code != http.StatusBadRequest {
		t.Fatalf("非 JSON 请求体状态码 = %d，期望 400", rec.Code)
	}
}

// 非法表达式必须被挡在写盘之前 —— 否则运行期 fail closed，
// 用户看到的是「规则配了却不生效」，这种问题极难自查。
func TestRulesSave_RejectsInvalidFilter(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	// 先放一条合法规则（带 filter），作为「被拒绝后状态不该变」的基准
	good := []*proxy.Rule{{
		ID: "r-good", Enabled: true, Kind: "response", Name: "基线",
		Filter: `~m POST && ~u /api/`, Type: "replaceResponse",
		BodyOn: boolPtr(true), BodyValue: "{}",
	}}
	if rec := jsonReq(t, srv, http.MethodPut, "/api/rules", mustJSON(t, good)); rec.Code != 200 {
		t.Fatalf("合法规则保存失败：%d %s", rec.Code, rec.Body.String())
	}
	if got := srv.srv.Rules(); len(got) != 1 || got[0].Filter != good[0].Filter {
		t.Fatalf("合法规则未正确落库：%+v", got)
	}

	// 非法表达式 → 400，且错误信息要能定位到「第几条 + 规则名」
	bad := []*proxy.Rule{
		{ID: "r-ok", Enabled: true, Kind: "response", Name: "正常规则", URLPattern: "/x", Type: "replaceResponse"},
		{ID: "r-bad", Enabled: true, Kind: "response", Name: "写错的规则", Filter: `~x nope`, Type: "replaceResponse"},
	}
	rec := jsonReq(t, srv, http.MethodPut, "/api/rules", mustJSON(t, bad))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法表达式状态码 = %d，期望 400（body=%s）", rec.Code, rec.Body.String())
	}
	msg := rec.Body.String()
	wantPrefix := strings.Split(i18n.TActive(i18n.KeyCoreFltRuleCondErr, "n", 2, "name", "写错的规则", "err", "ERR"), "ERR")[0]
	for _, want := range []string{wantPrefix, "写错的规则", "位置"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("错误信息 %q 未包含 %q（用户需要它来定位）", msg, want)
		}
	}
	// 拒绝之后，磁盘上的规则必须还是原来那条
	if got := srv.srv.Rules(); len(got) != 1 || got[0].ID != "r-good" {
		t.Fatalf("被拒绝的保存污染了既有规则：%+v", got)
	}
}

func TestBreakpointsSave_RejectsInvalidFilter(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	ok := &proxy.BreakpointStore{
		Enabled: true,
		Items: []*proxy.Breakpoint{{
			ID: "bp-good", Name: "基线", Enabled: true,
			OnRequest: true, Filter: `~d api.example.com && ~h req:Authorization`,
		}},
	}
	if rec := jsonReq(t, srv, http.MethodPut, "/api/breakpoints", mustJSON(t, ok)); rec.Code != 200 {
		t.Fatalf("合法断点保存失败：%d %s", rec.Code, rec.Body.String())
	}

	bad := &proxy.BreakpointStore{
		Enabled: true,
		Items: []*proxy.Breakpoint{{
			ID: "bp-bad", Name: "括号没闭合", Enabled: true,
			OnRequest: true, Filter: `(~m GET`,
		}},
	}
	rec := jsonReq(t, srv, http.MethodPut, "/api/breakpoints", mustJSON(t, bad))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法表达式状态码 = %d，期望 400（body=%s）", rec.Code, rec.Body.String())
	}
	if msg := rec.Body.String(); !strings.Contains(msg, "括号没闭合") {
		t.Fatalf("错误信息 %q 未指出是哪条断点", msg)
	}
	st := srv.srv.Breakpoints()
	if st == nil || len(st.Items) != 1 || st.Items[0].ID != "bp-good" {
		t.Fatalf("被拒绝的保存污染了既有断点：%+v", st)
	}
}

// 零迁移回归：不带 filter 的历史配置必须照旧保存，且 filter 保持为空。
// 「老配置行为逐字节不变」是 A9 的硬约束（见 proxy.go Rule.Filter 注释）。
func TestRulesSave_LegacyWithoutFilterStillWorks(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	legacy := []*proxy.Rule{{
		ID: "r-legacy", Enabled: true, Kind: "response", Name: "老规则",
		Method: "POST", URLPattern: "api.example.com/*", MatchType: "any",
		Type: "replaceResponse", BodyOn: boolPtr(true), BodyValue: "x",
	}}
	if rec := jsonReq(t, srv, http.MethodPut, "/api/rules", mustJSON(t, legacy)); rec.Code != 200 {
		t.Fatalf("历史配置保存失败：%d %s", rec.Code, rec.Body.String())
	}
	got := srv.srv.Rules()
	if len(got) != 1 {
		t.Fatalf("规则条数 = %d，期望 1", len(got))
	}
	if got[0].Filter != "" {
		t.Fatalf("历史配置被写入了 filter=%q，应为空", got[0].Filter)
	}
	if got[0].URLPattern != "api.example.com/*" || got[0].Method != "POST" {
		t.Fatalf("历史字段被改动：%+v", got[0])
	}
}

func mustJSON(t *testing.T, v interface{}) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return string(b)
}

func boolPtr(b bool) *bool { return &b }
