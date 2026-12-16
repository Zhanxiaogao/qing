package main

// paritydump 的可测纯函数（渲染 / 拼接 / caps 比对）单测。
//
// 独立真值：用例里的期望 markdown / 期望 caps JSON 都是**手写字面量**，
// 与实现零共享——实现改了渲染格式而基准没改，测试立即红（防文档腐化的反向锚）。
// shellapi.Specs 本体只在 caps 比对测试里作「契约侧」输入，期望值不来自它。

import (
	"strings"
	"testing"

	"qing/core/internal/shellapi"
)

// fixtureSpecs 是合成的小契约表（不取 shellapi.Specs，避免期望值与被测数据同源）。
var fixtureSpecs = []shellapi.Spec{
	{Name: "openFooWindow", Path: "/foo", GeomKey: "foo-window", DefaultW: 800, DefaultH: 600, Title: "foo — qing"},
	{Name: "openBarWindow", Path: "/bar", GeomKey: "bar-<id>", DefaultW: 820, DefaultH: 760, Title: "bar — qing", MultiInstance: true, DestroyOnClose: true},
}

func TestRenderWindowsTable(t *testing.T) {
	want := strings.Join([]string{
		"| # | Bind 名 | 标题 | 路由 | 几何 key | 默认尺寸 | 多实例 | 关闭策略 | Windows | macOS |",
		"|---:|---|---|---|---|---|---|---|:---:|:---:|",
		"| 1 | `openFooWindow` | foo — qing | /foo | `foo-window` | 800×600 | — | 隐藏 LRU | ✅ | ✅ |",
		"| 2 | `openBarWindow` | bar — qing | /bar?id=… | `bar-<id>` | 820×760 | 是（按 id） | 销毁 | ✅ | ✅ |",
	}, "\n")
	if got := renderWindowsTable(fixtureSpecs); got != want {
		t.Errorf("renderWindowsTable 渲染不符：\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

const fixtureDoc = `# 标题

手写前言。

<!-- BEGIN GENERATED:windows —— 由 core/tools/paritydump 从 shellapi.Specs 生成（勿手改；变更后重跑 go run -tags http2legacy ./tools/paritydump -mode gen） -->
旧内容
旧行 2
<!-- END GENERATED:windows -->

手写后记。
`

func TestSpliceGeneratedSection(t *testing.T) {
	got, err := spliceGeneratedSection(fixtureDoc, "windows", "新内容\n新行 2\n新行 3")
	if err != nil {
		t.Fatalf("splice 不应报错：%v", err)
	}
	want := strings.Join([]string{
		"# 标题",
		"",
		"手写前言。",
		"",
		"<!-- BEGIN GENERATED:windows —— 由 core/tools/paritydump 从 shellapi.Specs 生成（勿手改；变更后重跑 go run -tags http2legacy ./tools/paritydump -mode gen） -->",
		"新内容",
		"新行 2",
		"新行 3",
		"<!-- END GENERATED:windows -->",
		"",
		"手写后记。",
		"",
	}, "\n")
	if got != want {
		t.Errorf("拼接结果不符：\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestSpliceGeneratedSectionIdempotent(t *testing.T) {
	once, err := spliceGeneratedSection(fixtureDoc, "windows", "内容 A")
	if err != nil {
		t.Fatalf("第一次 splice 报错：%v", err)
	}
	twice, err := spliceGeneratedSection(once, "windows", "内容 A")
	if err != nil {
		t.Fatalf("第二次 splice 报错：%v", err)
	}
	if once != twice {
		t.Errorf("拼接不幂等：\n--- once ---\n%s\n--- twice ---\n%s", once, twice)
	}
}

func TestSpliceGeneratedSectionErrors(t *testing.T) {
	cases := []struct {
		name string
		doc  string
	}{
		{"缺 BEGIN", "正文\n<!-- END GENERATED:windows -->\n"},
		{"缺 END", "正文\n<!-- BEGIN GENERATED:windows -->\n旧内容\n"},
		{"顺序颠倒", "<!-- END GENERATED:windows -->\n<!-- BEGIN GENERATED:windows -->\n"},
		{"id 不匹配", "<!-- BEGIN GENERATED:other -->\n<!-- END GENERATED:other -->\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := spliceGeneratedSection(tc.doc, "windows", "x"); err == nil {
				t.Errorf("标记残缺应报错，实际没有")
			}
		})
	}
}

// fixtureCapsJSON 是手写的 caps 响应字面量（shape 对照 uisrv/shellapi.go 文件头契约），
// 内容与 fixtureSpecs 逐字段一致 —— 比对通过的独立真值。
const fixtureCapsJSON = `{
  "ok": true,
  "shell": true,
  "ops": ["open", "close", "activate", "finishClose"],
  "windows": [
    {"name": "openFooWindow", "path": "/foo", "geomKey": "foo-window", "defaultW": 800, "defaultH": 600, "multiInstance": false, "destroyOnClose": false},
    {"name": "openBarWindow", "path": "/bar", "geomKey": "bar-<id>", "defaultW": 820, "defaultH": 760, "multiInstance": true, "destroyOnClose": true}
  ]
}`

func TestCompareCapsMatch(t *testing.T) {
	if got := compareCaps([]byte(fixtureCapsJSON), fixtureSpecs); len(got) != 0 {
		t.Errorf("一致的 caps 不应有 mismatch，实际：%v", got)
	}
}

func TestCompareCapsMismatches(t *testing.T) {
	cases := []struct {
		name    string
		json    string
		contain string // mismatch 文案必须包含的片段
	}{
		{
			name:    "ok=false",
			json:    strings.Replace(fixtureCapsJSON, `"ok": true`, `"ok": false`, 1),
			contain: "ok",
		},
		{
			name:    "shell=false",
			json:    strings.Replace(fixtureCapsJSON, `"shell": true`, `"shell": false`, 1),
			contain: "shell",
		},
		{
			name:    "ops 缺一项",
			json:    strings.Replace(fixtureCapsJSON, `"activate", `, "", 1),
			contain: "ops",
		},
		{
			name:    "ops 多一项",
			json:    strings.Replace(fixtureCapsJSON, `"finishClose"`, `"finishClose", "bogus"`, 1),
			contain: "ops",
		},
		{
			name:    "窗口字段漂移（defaultW）",
			json:    strings.Replace(fixtureCapsJSON, `"defaultW": 800`, `"defaultW": 810`, 1),
			contain: "openFooWindow",
		},
		{
			name:    "窗口字段漂移（destroyOnClose）",
			json:    strings.Replace(fixtureCapsJSON, `"destroyOnClose": true`, `"destroyOnClose": false`, 1),
			contain: "openBarWindow",
		},
		{
			name:    "缺一个窗口",
			json:    strings.Replace(fixtureCapsJSON, `{"name": "openFooWindow", "path": "/foo", "geomKey": "foo-window", "defaultW": 800, "defaultH": 600, "multiInstance": false, "destroyOnClose": false},`, "", 1),
			contain: "openFooWindow",
		},
		{
			name:    "多一个未知窗口",
			json:    strings.Replace(fixtureCapsJSON, `"openBarWindow"`, `"openBarWindowX"`, 1),
			contain: "openBarWindowX",
		},
		{
			name:    "不是合法 JSON",
			json:    `not json`,
			contain: "JSON",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := compareCaps([]byte(tc.json), fixtureSpecs)
			if len(got) == 0 {
				t.Fatalf("应报 mismatch，实际为空")
			}
			joined := strings.Join(got, "\n")
			if !strings.Contains(joined, tc.contain) {
				t.Errorf("mismatch 文案应含 %q，实际：%v", tc.contain, got)
			}
		})
	}
}
