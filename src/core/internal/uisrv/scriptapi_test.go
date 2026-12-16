package uisrv

// 脚本功能辅助接口的测试 。
//
// 这里只锁三件最容易出事的事：
// 1) 保存校验：有 URL 时允许 filter 为空；URL 与 filter 都空时**只放行停用的脚本草稿**
// ，
// 启用态的空匹配仍必须拒绝（否则规则永远不生效还看不出来）；
// 2) 文件名白名单：`../config.json` 这类名字必须被拒（脚本接口能写盘）；
// 3) 脚本文件读写往返：写进去再读出来要一致。

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"qing/core/internal/proxy"
)

func TestValidateExtRules_URLAllowsEmptyFilter(t *testing.T) {
	rules := []*proxy.ExtRule{
		{ID: "s1", Kind: proxy.ExtKindScript, Method: "POST", URL: "http://api.example.com/*", Script: "scripts/a.py"},
	}
	if err := validateExtRules(rules); err != nil {
		t.Fatalf("有 URL 时不该要求 filter：%v", err)
	}
}

func TestValidateExtRules_BothEmptyOnlyForDisabledScriptDraft(t *testing.T) {
	// ① 停用 + 空匹配 + 有脚本 ⇒ 放行（脚本列表「新建」的草稿）
	draft := []*proxy.ExtRule{
		{ID: "s1", Kind: proxy.ExtKindScript, Enabled: false, Script: "scripts/a.py"},
	}
	if err := validateExtRules(draft); err != nil {
		t.Fatalf("停用的空匹配脚本草稿应放行：%v", err)
	}
	// ② 启用 + 空匹配 ⇒ 仍拒绝
	enabled := []*proxy.ExtRule{
		{ID: "s2", Kind: proxy.ExtKindScript, Enabled: true, Script: "scripts/a.py"},
	}
	if err := validateExtRules(enabled); err == nil {
		t.Fatal("启用的空匹配脚本必须拒绝")
	}
	// ③ 镜像即使停用也不能空匹配（镜像没有草稿语义）
	mirror := []*proxy.ExtRule{
		{ID: "m1", Kind: proxy.ExtKindMirror, Enabled: false, Target: "http://a.com"},
	}
	if err := validateExtRules(mirror); err == nil {
		t.Fatal("镜像空匹配必须拒绝")
	}
}

func TestValidateExtRules_RejectsBadMethodAndControlChars(t *testing.T) {
	bad := []*proxy.ExtRule{
		{ID: "s1", Kind: proxy.ExtKindScript, Method: "FETCH", URL: "http://a.com/*", Script: "a.py"},
		{ID: "s2", Kind: proxy.ExtKindScript, URL: "http://a.com/\r\nx", Script: "a.py"},
	}
	for _, r := range bad {
		if err := validateExtRules([]*proxy.ExtRule{r}); err == nil {
			t.Fatalf("应拒绝：method=%q url=%q", r.Method, r.URL)
		}
	}
}

func TestScriptFileName(t *testing.T) {
	ok := []string{"a.py", "s1.js", "x.mjs", "note.txt"}
	for _, n := range ok {
		if scriptFileName(n) != n {
			t.Fatalf("%q 应被接受", n)
		}
	}
	bad := []string{"", "..", "../config.json", "a/b.py", `a\b.py`, "C:evil.py", "a.exe", "a.py.js?x"}
	for _, n := range bad {
		if scriptFileName(n) != "" {
			t.Fatalf("%q 应被拒绝", n)
		}
	}
}

func TestScriptFileRoundTrip(t *testing.T) {
	srv := newTestServerWithProxy(t)
	// 测试服务器的 configPath 为空 ⇒ scriptDir 退化为相对目录，这里切到临时目录落地。
	dir := t.TempDir()
	old, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	defer os.Chdir(old)

	body := `{"name":"demo.py","content":"print(1)\n"}`
	rec := jsonReqCT(t, srv, http.MethodPut, "/api/script/file", body, "application/json")
	if rec.Code != 200 {
		t.Fatalf("写脚本 = %d：%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(srv.scriptDir(), "demo.py")); err != nil {
		t.Fatalf("脚本没落到 scripts/：%v", err)
	}
	rec = jsonReqCT(t, srv, http.MethodGet, "/api/script/file?name=demo.py", "", "")
	if rec.Code != 200 {
		t.Fatalf("读脚本 = %d：%s", rec.Code, rec.Body.String())
	}
	var out struct {
		Content string `json:"content"`
		Exists  bool   `json:"exists"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if !out.Exists || out.Content != "print(1)\n" {
		t.Fatalf("往返不一致：%+v", out)
	}
	// 越界名字必须被拒
	rec = jsonReqCT(t, srv, http.MethodPut, "/api/script/file", `{"name":"../evil.py","content":"x"}`, "application/json")
	if rec.Code != 400 {
		t.Fatalf("越界文件名应 400，实际 %d", rec.Code)
	}
}
