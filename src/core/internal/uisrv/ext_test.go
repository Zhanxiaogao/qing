package uisrv

// 扩展拦截器（镜像 / 脚本）接口的闸门与回环测试 。
//
// 与 proxy 包内单测的分工：
// - proxy/ext_test.go 负责规则语义（总开关、匹配、阶段）与「真的做了事」；
// - 本文件负责**协议与链路**：Content-Type 闸门、保存前整包校验、局部更新契约、
// 以及「写进去的值能从 GET 原样读回来」。
//
// 为什么「保存前校验」要单独测：镜像与脚本的匹配条件在后端是**必填**的
// （全新功能没有旧字段可回退）。若允许空表达式落盘，用户会得到一条
// 「看起来存在、实际上永不命中」的规则 —— 正是花整轮去修的那类缺陷的翻版。
// 所以这里必须证明：脏数据**进不去**（400），而不是进去之后不生效。

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// itcGet 读回 GET /api/interceptors。
func itcGet(t *testing.T, srv *Server) (proxy.ExtConfig, []proxy.ExtRule) {
	t.Helper()
	rec := jsonReqCT(t, srv, http.MethodGet, "/api/interceptors", "", "")
	if rec.Code != 200 {
		t.Fatalf("GET /api/interceptors = %d，期望 200，body=%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Config proxy.ExtConfig `json:"config"`
		Rules  []proxy.ExtRule `json:"rules"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析响应失败: %v  body=%s", err, rec.Body.String())
	}
	return out.Config, out.Rules
}

// itcPut 以 application/json 提交一次保存。
func itcPut(t *testing.T, srv *Server, body string) (int, string) {
	t.Helper()
	rec := jsonReqCT(t, srv, http.MethodPut, "/api/interceptors", body, "application/json")
	return rec.Code, rec.Body.String()
}

// 默认必须是「两个总开关都关 + 规则为空」—— 全新功能默认开会让升级后的用户
// 莫名其妙地把流量复制出去。
func TestInterceptors_DefaultsAllOff(t *testing.T) {
	srv := newTestServerWithProxy(t)
	cfg, rules := itcGet(t, srv)
	if cfg.MirrorEnabled || cfg.ScriptEnabled {
		t.Fatalf("默认应两个都关，实际 mirror=%v script=%v", cfg.MirrorEnabled, cfg.ScriptEnabled)
	}
	if len(rules) != 0 {
		t.Fatalf("默认不应有规则，实际 %d 条", len(rules))
	}
}

// 写接口必须过 CSRF 闸门：非 application/json 一律 415（否则本机任意网页可静默改配置）。
func TestInterceptors_PutRequiresJSONContentType(t *testing.T) {
	srv := newTestServerWithProxy(t)
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
		rec := jsonReqCT(t, srv, http.MethodPut, "/api/interceptors", `{"config":{"mirrorEnabled":true}}`, ct)
		if rec.Code != 415 {
			t.Errorf("Content-Type=%q 期望 415，实际 %d", ct, rec.Code)
		}
	}
}

func TestInterceptors_MethodNotAllowed(t *testing.T) {
	srv := newTestServerWithProxy(t)
	rec := jsonReqCT(t, srv, http.MethodDelete, "/api/interceptors", "", "application/json")
	if rec.Code != 405 {
		t.Fatalf("DELETE 期望 405，实际 %d", rec.Code)
	}
}

// 保存前的整包校验：每一条都必须被挡住，且错误信息要**说清楚哪一条、错在哪**。
func TestInterceptors_ValidationRejects(t *testing.T) {
	cases := []struct {
		name    string
		payload string
		mustHas string // 错误信息里必须出现的关键词（便于用户自查）
	}{
		{
			name:    "镜像缺目标地址",
			payload: `{"rules":[{"id":"1","kind":"mirror","enabled":true,"filter":"~u /api/"}]}`,
			mustHas: i18n.TActive(i18n.KeyCoreExtMirrorNoTarget, "n", 1),
		},
		{
			name:    "镜像目标地址非法",
			payload: `{"rules":[{"id":"1","kind":"mirror","enabled":true,"filter":"~u /api/","target":"不是地址"}]}`,
			mustHas: "http://host:port",
		},
		{
			name:    "镜像目标只有主机名没有协议",
			payload: `{"rules":[{"id":"1","kind":"mirror","enabled":true,"filter":"~u /api/","target":"mirror.local:8080"}]}`,
			mustHas: "http://host:port",
		},
		{
			name:    "脚本缺文件",
			payload: `{"rules":[{"id":"1","kind":"script","enabled":true,"filter":"~u /api/"}]}`,
			mustHas: i18n.TActive(i18n.KeyCoreExtScriptNoFile, "n", 1),
		},
		{
			name:    "缺匹配条件",
			payload: `{"rules":[{"id":"1","kind":"mirror","enabled":true,"target":"http://a.com"}]}`,
			mustHas: i18n.TActive(i18n.KeyCoreExtNoMatch, "n", 1),
		},
		{
			name:    "匹配条件非法",
			payload: `{"rules":[{"id":"1","kind":"mirror","enabled":true,"filter":"~zzz 坏","target":"http://a.com"}]}`,
			mustHas: strings.Split(i18n.TActive(i18n.KeyCoreExtBadCond, "n", 1, "err", "ERR"), "ERR")[0],
		},
		{
			name:    "类型非法",
			payload: `{"rules":[{"id":"1","kind":"gzip","enabled":true,"filter":"~u /a","target":"http://a.com"}]}`,
			mustHas: "mirror / script",
		},
		{
			name:    "脚本运行方式非法",
			payload: `{"rules":[{"id":"1","kind":"script","enabled":true,"filter":"~u /a","script":"a.rb","runtime":"ruby"}]}`,
			mustHas: "auto / python / node",
		},
		{
			name:    "脚本阶段非法",
			payload: `{"rules":[{"id":"1","kind":"script","enabled":true,"filter":"~u /a","script":"a.py","phase":"later"}]}`,
			mustHas: "both / request / response",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := newTestServerWithProxy(t)
			code, body := itcPut(t, srv, c.payload)
			if code != 400 {
				t.Fatalf("期望 400，实际 %d，body=%s", code, body)
			}
			if !strings.Contains(body, c.mustHas) {
				t.Errorf("错误信息应包含 %q，实际 %q", c.mustHas, body)
			}
			// 关键：被拒绝后**不能留下半截数据**（fail closed 的前提是脏数据进不去）
			_, rules := itcGet(t, srv)
			if len(rules) != 0 {
				t.Fatalf("保存被拒后不该落盘任何规则，实际 %d 条", len(rules))
			}
		})
	}
}

// （脚本新建）：空匹配的脚本规则只在停用时放行（草稿）；启用态仍 fail closed。
func TestInterceptors_ScriptDraftWithoutMatcher(t *testing.T) {
	srv := newTestServerWithProxy(t)

	// ① 停用 + 空匹配 + 有脚本 ⇒ 允许（脚本列表「新建」先落盘一条停用草稿）
	code, body := itcPut(t, srv, `{"rules":[{"id":"s1","kind":"script","enabled":false,"name":"未命名","url":"","script":"scripts/s1.py"}]}`)
	if code != 200 {
		t.Fatalf("停用空匹配草稿应允许保存，实际 %d，body=%s", code, body)
	}
	_, rules := itcGet(t, srv)
	if len(rules) != 1 || rules[0].Kind != "script" || rules[0].Enabled || rules[0].URL != "" {
		t.Fatalf("草稿未按预期落盘：%+v", rules)
	}

	// ② 启用 + 空匹配 ⇒ 仍拒绝（否则就是「配了却不生效」的静默规则）
	wantNoMatch := i18n.TActive(i18n.KeyCoreExtNoMatch, "n", 1)
	code, body = itcPut(t, srv, `{"rules":[{"id":"s2","kind":"script","enabled":true,"url":"","script":"scripts/s2.py"}]}`)
	if code != 400 || !strings.Contains(body, wantNoMatch) {
		t.Fatalf("启用空匹配应被拒，实际 %d body=%s", code, body)
	}

	// ③ 镜像即使在停用态也不能空匹配（镜像没有「草稿」语义）
	code, body = itcPut(t, srv, `{"rules":[{"id":"m1","kind":"mirror","enabled":false,"url":"","target":"http://a.com"}]}`)
	if code != 400 || !strings.Contains(body, wantNoMatch) {
		t.Fatalf("停用镜像空匹配应被拒，实际 %d body=%s", code, body)
	}
}

// 合法的规则要能原样读回来（含 kind / filter / target / script / phase 等字段）。
func TestInterceptors_RulesRoundTrip(t *testing.T) {
	srv := newTestServerWithProxy(t)
	payload := `{"rules":[
	  {"id":"m1","kind":"mirror","enabled":true,"name":"镜像到测试环境",
	   "filter":"~d api.example.com","target":"http://10.0.0.9:8080","folder":"线上复刻"},
	  {"id":"s1","kind":"script","enabled":true,"name":"请求加签",
	   "filter":"~m POST && ~u /v1/","script":"D:\\scripts\\sign.py","runtime":"python","phase":"request","folder":"线上复刻"}
	]}`
	if code, body := itcPut(t, srv, payload); code != 200 {
		t.Fatalf("合法规则应 200，实际 %d，body=%s", code, body)
	}
	_, rules := itcGet(t, srv)
	if len(rules) != 2 {
		t.Fatalf("应有 2 条规则，实际 %d", len(rules))
	}
	byID := map[string]proxy.ExtRule{}
	for _, r := range rules {
		byID[r.ID] = r
	}
	m := byID["m1"]
	if m.Kind != proxy.ExtKindMirror || m.Target != "http://10.0.0.9:8080" || m.Folder != "线上复刻" {
		t.Errorf("镜像规则读回不一致：%+v", m)
	}
	s := byID["s1"]
	if s.Script != `D:\scripts\sign.py` || s.Runtime != "python" || s.Phase != "request" {
		t.Errorf("脚本规则读回不一致：%+v", s)
	}
}

// 局部更新契约：只提交 config 的部分字段时，**没带的字段必须保持原值**。
// 否则「切一下总开关」会把用户辛苦建的文件夹一起清空。
func TestInterceptors_ConfigPartialUpdatePreservesFolders(t *testing.T) {
	srv := newTestServerWithProxy(t)
	// 先写入两个文件夹 + 打开总开关
	if code, body := itcPut(t, srv, `{"config":{"mirrorEnabled":true,"mirrorFolders":["线上复刻","灰度"]}}`); code != 200 {
		t.Fatalf("首次保存应 200，实际 %d body=%s", code, body)
	}
	cfg, _ := itcGet(t, srv)
	if len(cfg.MirrorFolders) != 2 {
		t.Fatalf("文件夹应写入，实际 %v", cfg.MirrorFolders)
	}
	// 只切总开关，不带 folders
	if code, body := itcPut(t, srv, `{"config":{"mirrorEnabled":false}}`); code != 200 {
		t.Fatalf("局部更新应 200，实际 %d body=%s", code, body)
	}
	cfg, _ = itcGet(t, srv)
	if cfg.MirrorEnabled {
		t.Error("总开关应已关闭")
	}
	if len(cfg.MirrorFolders) != 2 {
		t.Fatalf("局部更新不该清掉文件夹，实际 %v", cfg.MirrorFolders)
	}
	if cfg.ScriptEnabled {
		t.Error("没提交 scriptEnabled，它应保持 false（不能被默认值覆盖成 true）")
	}
}

// 规则数组是**整体覆盖**语义：不带 rules 时规则保持不变（与 config 的局部更新一致）。
func TestInterceptors_RulesNotSentKeepsThem(t *testing.T) {
	srv := newTestServerWithProxy(t)
	itcPut(t, srv, `{"rules":[{"id":"m1","kind":"mirror","enabled":true,"filter":"~u /a","target":"http://a.com"}]}`)
	if code, body := itcPut(t, srv, `{"config":{"mirrorEnabled":true}}`); code != 200 {
		t.Fatalf("期望 200，实际 %d body=%s", code, body)
	}
	_, rules := itcGet(t, srv)
	if len(rules) != 1 {
		t.Fatalf("只改配置不该动规则，实际 %d 条", len(rules))
	}
}

// 空规则数组是合法的（用户把规则全删了）—— 要能真的清空。
func TestInterceptors_ClearRules(t *testing.T) {
	srv := newTestServerWithProxy(t)
	itcPut(t, srv, `{"rules":[{"id":"m1","kind":"mirror","enabled":true,"filter":"~u /a","target":"http://a.com"}]}`)
	if code, body := itcPut(t, srv, `{"rules":[]}`); code != 200 {
		t.Fatalf("清空应 200，实际 %d body=%s", code, body)
	}
	if _, rules := itcGet(t, srv); len(rules) != 0 {
		t.Fatalf("规则应已清空，实际 %d 条", len(rules))
	}
}

// 端到端：接口写进去的规则，必须真的让 proxy 侧（搜索字段「拦截器」的数据来源）
// 判定为命中 —— 这是「拦截器 = 镜像」这条搜索条件能搜出东西的前提。
func TestInterceptors_RuleReachesProxyMatching(t *testing.T) {
	srv := newTestServerWithProxy(t)
	if code, body := itcPut(t, srv, `{"config":{"mirrorEnabled":true},"rules":[{"id":"m1","kind":"mirror","enabled":true,"filter":"~u /api/","target":"http://127.0.0.1:1/m"}]}`); code != 200 {
		t.Fatalf("期望 200，实际 %d body=%s", code, body)
	}
	f := &proxy.Flow{ID: "f", Method: "GET", URL: "http://a.com/api/x", Host: "a.com", Path: "/api/x", Scheme: "http"}
	if !srv.srv.HasMirrorRule(f, "request") {
		t.Fatal("接口写入的镜像规则应当被 proxy 的匹配判定命中")
	}
	// 总开关关掉后立刻不再命中（rebuildExtCache 是唯一收敛点）
	itcPut(t, srv, `{"config":{"mirrorEnabled":false}}`)
	if srv.srv.HasMirrorRule(f, "request") {
		t.Fatal("关闭总开关后不该再命中")
	}
}
