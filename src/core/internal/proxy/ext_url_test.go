package proxy

// 「方法 + URL 通配」匹配的单元测试。
//
// 为什么单独一份：这套匹配是**新增的第二条匹配路径**（旧路径仍是 filter 表达式），
// 最容易坏的地方是「两边并存时的优先级」和「通配符边界」：
// - URL 为空要回落到 filter；两边都空必须**永不命中**（而不是命中全部）；
// - 不含通配符按前缀匹配（用户填 http://11 要能命中 http://11/x）；
// - 通配符要大小写不敏感，且 `?` 只吃一个字符。

import "testing"

func TestWildcardMatchURL(t *testing.T) {
	cases := []struct {
		name    string
		pattern string
		url     string
		want    bool
	}{
		{"前缀-命中", "http://11", "http://11/a/b", true},
		{"前缀-不命中", "http://11", "http://110/a", false},
		{"星号-命中", "http://api.example.com/*", "http://api.example.com/v1/x?y=1", true},
		{"星号-前缀不同", "http://api.example.com/*", "https://api.example.com/v1", false},
		{"星号在中间", "http://a/*/c", "http://a/b/d/c", true},
		{"问号单字符", "http://a/?/c", "http://a/b/c", true},
		{"问号不吃多字符", "http://a/?/c", "http://a/bb/c", false},
		{"大小写不敏感", "HTTP://A.COM/*", "http://a.com/x", true},
		{"空模式", "", "http://a.com/x", false},
		{"空URL", "http://a.com/*", "", false},
		{"纯星号", "*", "http://anything/x", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := wildcardMatchURL(c.pattern, c.url); got != c.want {
				t.Fatalf("wildcardMatchURL(%q, %q) = %v，期望 %v", c.pattern, c.url, got, c.want)
			}
		})
	}
}

func TestExtRuleMatches_URLAndMethod(t *testing.T) {
	rule := &ExtRule{Kind: ExtKindScript, Enabled: true, Method: "POST", URL: "http://api.example.com/*"}
	if !extRuleMatches(rule, makeFlow("1", "POST", "http://api.example.com/v1/login"), phaseRequest) {
		t.Fatal("方法+URL 都命中时应匹配")
	}
	if extRuleMatches(rule, makeFlow("2", "GET", "http://api.example.com/v1/login"), phaseRequest) {
		t.Fatal("方法不匹配时不应命中")
	}
	if extRuleMatches(rule, makeFlow("3", "POST", "http://other.example.com/v1"), phaseRequest) {
		t.Fatal("URL 不匹配时不应命中")
	}
	// ANY / 空方法 = 不限方法
	for _, m := range []string{"", "ANY", "any"} {
		r := &ExtRule{Kind: ExtKindScript, Enabled: true, Method: m, URL: "http://a.com/*"}
		if !extRuleMatches(r, makeFlow("4", "DELETE", "http://a.com/x"), phaseRequest) {
			t.Fatalf("method=%q 应表示不限方法", m)
		}
	}
}

func TestExtRuleMatches_FallsBackToFilter(t *testing.T) {
	// URL 为空 → 用旧的表达式匹配（保证已有规则不失效）。
	legacy := &ExtRule{Kind: ExtKindScript, Enabled: true, Filter: "~d legacy.example.com"}
	if !extRuleMatches(legacy, makeFlow("1", "GET", "http://legacy.example.com/x"), phaseRequest) {
		t.Fatal("URL 为空时应回落到 filter 表达式")
	}
	// 两边都空 → 不命中任何流量（绝不能变成「全命中」）。
	empty := &ExtRule{Kind: ExtKindScript, Enabled: true}
	if extRuleMatches(empty, makeFlow("2", "GET", "http://b.com/x"), phaseRequest) {
		t.Fatal("URL 与 filter 都为空时必须永不命中")
	}
}

func TestScriptCommand_EnvOverride(t *testing.T) {
	if got, _, err := scriptCommand("python", "a.py", ScriptEnv{Python: `D:\py\python.exe`}); err != nil || got != `D:\py\python.exe` {
		t.Fatalf("Python 覆盖失败：%q %v", got, err)
	}
	if got, _, err := scriptCommand("node", "a.js", ScriptEnv{Node: `D:\node\node.exe`}); err != nil || got != `D:\node\node.exe` {
		t.Fatalf("Node 覆盖失败：%q %v", got, err)
	}
	// 未配置时保持原行为：走 PATH 里的 python / node。
	if got, _, err := scriptCommand("python", "a.py", ScriptEnv{}); err != nil || got != "python" {
		t.Fatalf("默认应走 PATH 的 python，实际 %q %v", got, err)
	}
	if got, _, err := scriptCommand("auto", "a.js", ScriptEnv{}); err != nil || got != "node" {
		t.Fatalf("auto 应按扩展名选 node，实际 %q %v", got, err)
	}
}
