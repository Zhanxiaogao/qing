package proxy

// 扩展拦截器（镜像 / 脚本）的单测 。
//
// 为什么要这组测试：
// 「拦截器」这个搜索字段里，镜像与脚本此前**根本没有数据底座**（把它们从
// 下拉里摘掉了，避免变成「配了永远搜不出结果」的死条件）。本轮把两者补齐，
// 于是必须钉住三层：
// ① **总开关语义** —— 默认必须关（升级后行为不变），关掉时规则一律不命中；
// ② **匹配语义** —— 过滤表达式 + 阶段（镜像只有请求阶段；脚本分请求/响应）；
// ③ **真的做了事** —— 脚本真的按协议改动了请求。
// 第 ③ 层最重要：前三层再对，功能没落地也等于零。
//
// ：镜像的语义从「异步复制一份」改成「域名映射 / 整体重定向」，
// 因此它的 ③ 层测试**整体搬到 mirror_test.go**（那里按改向语义重写，并覆盖三组策略）。
// 本文件继续只管「总开关 / 匹配 / 脚本」。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// extTestServer 建一个「配置/规则都落在临时目录」的 Server。
//
// 必须换目录：ExtRules/ExtConfig 的落盘路径在不给 certMgr 时退化成 CWD 下的
// interceptors.json —— 直接在包目录里跑测试会污染工作区（而且测试之间互相干扰）。
func extTestServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("取工作目录失败: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("切到临时目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	return New("127.0.0.1:0", nil)
}

// makeFlow 造一条用于匹配的会话。
func makeFlow(id, method, url string) *Flow {
	f := &Flow{ID: id, Method: method, URL: url}
	if i := strings.Index(url, "://"); i > 0 {
		rest := url[i+3:]
		f.Scheme = url[:i]
		if j := strings.IndexByte(rest, '/'); j >= 0 {
			f.Host, f.Path = rest[:j], rest[j:]
		} else {
			f.Host, f.Path = rest, "/"
		}
	}
	return f
}

// ---------------------------------------------------------------------------
// ① 总开关
// ---------------------------------------------------------------------------

// 两个总开关**默认都必须是关**：它们是全新功能，历史机器上没有配置文件。
// 默认开会让用户一升级就把流量复制到某个地址 / 去执行脚本 —— 严重且不可预期。
func TestExtConfig_DefaultsOff(t *testing.T) {
	s := extTestServer(t)
	c := s.ExtConfig()
	if c.MirrorEnabled || c.ScriptEnabled {
		t.Fatalf("默认必须是两个都关，实际 mirror=%v script=%v", c.MirrorEnabled, c.ScriptEnabled)
	}
	if s.HasMirrorRule(makeFlow("f", "GET", "http://a.com/x"), phaseRequest) {
		t.Fatal("没有任何规则时不该判定为命中")
	}
}

// 配置文件不存在时 LoadExtConfig 不能报错、也不能把默认值改成开。
func TestLoadExtConfig_MissingFileKeepsOff(t *testing.T) {
	s := extTestServer(t)
	c := s.LoadExtConfig()
	if c == nil || c.MirrorEnabled || c.ScriptEnabled {
		t.Fatalf("缺文件时应保持全关，实际 %+v", c)
	}
}

// 总开关关掉后，即使规则自身 enabled=true 也不能命中（rebuildExtCache 是唯一收敛点）。
func TestRebuildExtCache_HonorsMasterSwitch(t *testing.T) {
	s := extTestServer(t)
	s.SetExtRules([]*ExtRule{{
		ID: "m1", Kind: ExtKindMirror, Enabled: true,
		Filter: "~u /api/", Target: "http://127.0.0.1:1/mirror",
	}})
	f := makeFlow("f", "GET", "http://a.com/api/x")

	// 总开关默认关 → 不命中
	if s.HasMirrorRule(f, phaseRequest) {
		t.Fatal("总开关关闭时不该命中")
	}
	s.SetExtConfig(&ExtConfig{MirrorEnabled: true})
	if !s.HasMirrorRule(f, phaseRequest) {
		t.Fatal("总开关打开后应命中")
	}
	s.SetExtConfig(&ExtConfig{MirrorEnabled: false})
	if s.HasMirrorRule(f, phaseRequest) {
		t.Fatal("再次关闭后不该命中")
	}
}

// 规则自身的启用位同样要生效。
func TestRebuildExtCache_HonorsRuleEnabled(t *testing.T) {
	s := extTestServer(t)
	s.SetExtConfig(&ExtConfig{MirrorEnabled: true})
	s.SetExtRules([]*ExtRule{{
		ID: "m1", Kind: ExtKindMirror, Enabled: false,
		Filter: "~u /api/", Target: "http://127.0.0.1:1/m",
	}})
	f := makeFlow("f", "GET", "http://a.com/api/x")
	if s.HasMirrorRule(f, phaseRequest) {
		t.Fatal("规则自身停用时不该命中")
	}
}

// ---------------------------------------------------------------------------
// ② 匹配：过滤表达式 + 阶段
// ---------------------------------------------------------------------------

// 镜像只在**请求阶段**成立（副本就是一份请求）；脚本按 Phase 分阶段。
func TestExtRule_PhaseSemantics(t *testing.T) {
	s := extTestServer(t)
	s.SetExtConfig(&ExtConfig{MirrorEnabled: true, ScriptEnabled: true})
	s.SetExtRules([]*ExtRule{
		{ID: "m", Kind: ExtKindMirror, Enabled: true, Filter: "~u /api/", Target: "http://127.0.0.1:1/m", Phase: "response"},
		{ID: "s1", Kind: ExtKindScript, Enabled: true, Filter: "~u /api/", Script: "a.py", Phase: "request"},
		{ID: "s2", Kind: ExtKindScript, Enabled: true, Filter: "~u /api/", Script: "b.py", Phase: "response"},
		{ID: "s3", Kind: ExtKindScript, Enabled: true, Filter: "~u /api/", Script: "c.py", Phase: "both"},
	})
	f := makeFlow("f", "GET", "http://a.com/api/x")

	// 镜像即使把 Phase 写成 response，也只在请求阶段命中（阶段由类型决定）。
	if !s.HasMirrorRule(f, phaseRequest) {
		t.Error("镜像应在请求阶段命中")
	}
	if s.HasMirrorRule(f, phaseResponse) {
		t.Error("镜像不应在响应阶段命中")
	}
	if !s.HasScriptRule(f, phaseRequest) {
		t.Error("脚本 s1(request)/s3(both) 应在请求阶段命中")
	}
	if !s.HasScriptRule(f, phaseResponse) {
		t.Error("脚本 s2(response)/s3(both) 应在响应阶段命中")
	}

	// 只留一个 response 脚本：请求阶段就不该命中。
	s.SetExtRules([]*ExtRule{{ID: "s2", Kind: ExtKindScript, Enabled: true, Filter: "~u /api/", Script: "b.py", Phase: "response"}})
	if s.HasScriptRule(f, phaseRequest) {
		t.Error("仅 response 的脚本不该在请求阶段命中")
	}
	if !s.HasScriptRule(f, phaseResponse) {
		t.Error("仅 response 的脚本应在响应阶段命中")
	}
}

// 过滤表达式要真的参与判定：方法与主机条件都要能把不匹配的流量挡掉。
func TestExtRule_FilterRespected(t *testing.T) {
	s := extTestServer(t)
	s.SetExtConfig(&ExtConfig{MirrorEnabled: true})
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~m POST && ~d a.com", Target: "http://127.0.0.1:1/m",
	}})
	if !s.HasMirrorRule(makeFlow("f1", "POST", "http://a.com/x"), phaseRequest) {
		t.Error("POST + a.com 应命中")
	}
	if s.HasMirrorRule(makeFlow("f2", "GET", "http://a.com/x"), phaseRequest) {
		t.Error("GET 不该命中")
	}
	if s.HasMirrorRule(makeFlow("f3", "POST", "http://b.com/x"), phaseRequest) {
		t.Error("b.com 不该命中")
	}
}

// 非法表达式必须 fail closed（不命中），而不是把整条链路带崩。
func TestExtRule_InvalidFilterFailsClosed(t *testing.T) {
	s := extTestServer(t)
	s.SetExtConfig(&ExtConfig{MirrorEnabled: true})
	s.SetExtRules([]*ExtRule{{
		ID: "m", Kind: ExtKindMirror, Enabled: true,
		Filter: "~zzz 坏表达式", Target: "http://127.0.0.1:1/m",
	}})
	if s.HasMirrorRule(makeFlow("f", "GET", "http://a.com/x"), phaseRequest) {
		t.Fatal("非法表达式应一律不命中")
	}
}

// ---------------------------------------------------------------------------
// ③ 脚本真的按协议改动了请求
// ---------------------------------------------------------------------------

// 写一个临时 Python 脚本并返回路径；没有 python 就跳过（不在测试里强依赖外部运行时）。
func writePy(t *testing.T, body string) string {
	t.Helper()
	if _, err := exec.LookPath("python"); err != nil {
		t.Skip("环境里没有 python，跳过脚本执行类用例")
	}
	p := filepath.Join(t.TempDir(), "hook.py")
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatalf("写脚本失败: %v", err)
	}
	return p
}

// 脚本返回的修改必须真的落到请求上（头 / 方法 / 正文）。
func TestApplyScriptRequest_AppliesPatch(t *testing.T) {
	script := writePy(t, `
import sys, json, base64
line = sys.stdin.readline()
w = json.loads(line)
assert w["type"] == "request"
assert w["encoding"] == "base64"
assert base64.b64decode(w["body"]) == b"orig"
out = {
  "method": "PUT",
  "headers": [["X-Injected", "yes"], ["Content-Type", "text/plain"]],
  "body": base64.b64encode(b"patched").decode(),
}
print(json.dumps(out))
`)
	s := extTestServer(t)
	s.SetExtConfig(&ExtConfig{ScriptEnabled: true})
	s.SetExtRules([]*ExtRule{{
		ID: "s", Kind: ExtKindScript, Enabled: true,
		Filter: "~u /api/", Script: script, Phase: "request",
	}})

	f := makeFlow("f", "GET", "http://a.com/api/x")
	req, _ := http.NewRequest("GET", "http://a.com/api/x", nil)
	req.Header.Set("X-Orig", "1")

	body := s.ApplyScriptRequest(f, req, []byte("orig"), true)

	if req.Method != "PUT" {
		t.Errorf("方法 = %q，期望 PUT", req.Method)
	}
	if req.Header.Get("X-Injected") != "yes" {
		t.Errorf("注入头缺失，实际 %v", req.Header)
	}
	if req.Header.Get("X-Orig") != "" {
		t.Error("脚本给的 headers 是**整体替换**，原头应已被换掉")
	}
	if string(body) != "patched" {
		t.Errorf("正文 = %q，期望 patched", string(body))
	}
	if !hasStr(f.Interceptors, ExtKindScript) {
		t.Errorf("应打上 script 标记，实际 %v", f.Interceptors)
	}
}

// 脚本**不输出**任何东西 = 不修改（合法且常见：只想观察）。
func TestApplyScriptRequest_NoOutputNoChange(t *testing.T) {
	script := writePy(t, "import sys\nsys.stdin.readline()\n")
	s := extTestServer(t)
	s.SetExtConfig(&ExtConfig{ScriptEnabled: true})
	s.SetExtRules([]*ExtRule{{
		ID: "s", Kind: ExtKindScript, Enabled: true,
		Filter: "~u /api/", Script: script, Phase: "request",
	}})
	f := makeFlow("f", "GET", "http://a.com/api/x")
	req, _ := http.NewRequest("GET", "http://a.com/api/x", nil)
	body := s.ApplyScriptRequest(f, req, []byte("orig"), true)
	if req.Method != "GET" || string(body) != "orig" {
		t.Fatalf("空输出不该改动任何东西：method=%q body=%q", req.Method, body)
	}
	if hasStr(f.Interceptors, ExtKindScript) {
		t.Error("没有实际改动时不该打 script 标记")
	}
	if len(f.Notes) != 0 {
		t.Errorf("空输出是正常情况，不该产生提示：%v", f.Notes)
	}
}

// 脚本想改正文但正文是流式转发（无法整读）时：**必须给出提示**而不是静默忽略。
func TestApplyScriptRequest_StreamBodyChangeReported(t *testing.T) {
	script := writePy(t, `
import sys, json, base64
json.loads(sys.stdin.readline())
print(json.dumps({"body": base64.b64encode(b"nope").decode()}))
`)
	s := extTestServer(t)
	s.SetExtConfig(&ExtConfig{ScriptEnabled: true})
	s.SetExtRules([]*ExtRule{{
		ID: "s", Kind: ExtKindScript, Enabled: true,
		Filter: "~u /api/", Script: script, Phase: "request",
	}})
	f := makeFlow("f", "POST", "http://a.com/api/x")
	req, _ := http.NewRequest("POST", "http://a.com/api/x", nil)
	body := s.ApplyScriptRequest(f, req, nil, false) // bodyComplete=false
	if len(body) != 0 {
		t.Fatalf("流式正文不该被替换，实际 %q", string(body))
	}
	found := false
	for _, n := range f.Notes {
		if strings.Contains(n, "流式") {
			found = true
		}
	}
	if !found {
		t.Fatalf("应提示「正文修改未生效」，实际 %v", f.Notes)
	}
}

// 脚本执行失败（超时）→ 记 Notes，但不能把请求搞坏。
func TestApplyScriptRequest_TimeoutReported(t *testing.T) {
	script := writePy(t, "import sys, time\nsys.stdin.readline()\ntime.sleep(3)\n")
	s := extTestServer(t)
	s.scriptLimit = 300 * time.Millisecond
	s.SetExtConfig(&ExtConfig{ScriptEnabled: true})
	s.SetExtRules([]*ExtRule{{
		ID: "s", Kind: ExtKindScript, Enabled: true,
		Filter: "~u /api/", Script: script, Phase: "request",
	}})
	f := makeFlow("f", "GET", "http://a.com/api/x")
	req, _ := http.NewRequest("GET", "http://a.com/api/x", nil)
	body := s.ApplyScriptRequest(f, req, []byte("orig"), true)
	if string(body) != "orig" {
		t.Fatalf("超时后正文应保持原样，实际 %q", string(body))
	}
	hit := false
	for _, n := range f.Notes {
		if strings.Contains(n, "执行失败") {
			hit = true
		}
	}
	if !hit {
		t.Fatalf("超时应记入 Notes，实际 %v", f.Notes)
	}
}

// 响应阶段脚本：状态码 / 头 / 正文都要能改。
func TestApplyScriptResponse_AppliesPatch(t *testing.T) {
	script := writePy(t, `
import sys, json, base64
w = json.loads(sys.stdin.readline())
out = {
  "statusCode": 418,
  "headers": [["Content-Type", "application/json"]],
  "body": base64.b64encode(b'{"ok":false}').decode(),
}
print(json.dumps(out))
`)
	s := extTestServer(t)
	s.SetExtConfig(&ExtConfig{ScriptEnabled: true})
	s.SetExtRules([]*ExtRule{{
		ID: "s", Kind: ExtKindScript, Enabled: true,
		Filter: "~u /api/", Script: script, Phase: "response",
	}})
	f := makeFlow("f", "GET", "http://a.com/api/x")
	resp := &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{}}
	resp.Header.Set("X-Orig", "1")
	body := s.ApplyScriptResponse(f, resp, []byte("orig"))
	if resp.StatusCode != 418 {
		t.Errorf("状态码 = %d，期望 418", resp.StatusCode)
	}
	if f.StatusCode != 418 {
		t.Errorf("Flow.StatusCode 应同步为 418，实际 %d", f.StatusCode)
	}
	if string(body) != `{"ok":false}` {
		t.Errorf("正文 = %q", string(body))
	}
	if resp.Header.Get("X-Orig") != "" {
		t.Error("脚本给的 headers 应整体替换掉原头")
	}
}

// ---------------------------------------------------------------------------
// 纯函数
// ---------------------------------------------------------------------------

func TestScriptCommand_AutoByExtension(t *testing.T) {
	cases := []struct {
		runtime, path, want string
	}{
		{"", "a.py", "python"},
		{"auto", "a.py", "python"},
		{"auto", "a.js", "node"},
		{"auto", "a.mjs", "node"},
		{"auto", "noext", "python"}, // 无扩展名按 Python
		{"python", "a.txt", "python"},
		{"node", "a.txt", "node"},
	}
	for _, c := range cases {
		got, _, err := scriptCommand(c.runtime, c.path, ScriptEnv{})
		if err != nil {
			t.Errorf("scriptCommand(%q, %q) 报错: %v", c.runtime, c.path, err)
			continue
		}
		if got != c.want {
			t.Errorf("scriptCommand(%q, %q) = %q，期望 %q", c.runtime, c.path, got, c.want)
		}
	}
	if _, _, err := scriptCommand("ruby", "a.rb", ScriptEnv{}); err == nil {
		t.Error("不支持的解释器应当报错")
	}
}

// 输出解析：取第一行合法 JSON；前面的调试 print 不该干扰它。
func TestFirstJSONLine(t *testing.T) {
	got := firstJSONLine([]byte("debug line\n{\"statusCode\":201}\ntrailing\n"))
	if got == nil || got.StatusCode != 201 {
		t.Fatalf("应取到第一行合法 JSON，实际 %+v", got)
	}
	if firstJSONLine([]byte("")) != nil {
		t.Error("空输出应返回 nil")
	}
	if firstJSONLine([]byte("not json at all\n")) != nil {
		t.Error("没有 JSON 行应返回 nil")
	}
	if firstJSONLine([]byte("{bad json}\n")) != nil {
		t.Error("非法 JSON 应返回 nil")
	}
}

// 头摊平必须稳定排序 —— 否则同一请求每次给脚本的头顺序不同，
// 按顺序做判断的脚本会时灵时不灵（这类问题极难排查）。
func TestCloneHeaderPairs_StableOrder(t *testing.T) {
	h := http.Header{}
	h.Add("B", "2")
	h.Add("A", "1")
	h.Add("C", "3")
	h.Add("A", "0")
	a := cloneHeaderPairs(h)
	b := cloneHeaderPairs(h)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("两次摊平结果不一致：%s vs %s", ja, jb)
	}
	want := [][2]string{{"A", "0"}, {"A", "1"}, {"B", "2"}, {"C", "3"}}
	if fmt.Sprint(a) != fmt.Sprint(want) {
		t.Fatalf("排序结果 = %v，期望 %v", a, want)
	}
}

// 头整体替换：不能留下任何旧头（否则「删掉一个头」这种脚本意图根本表达不出来）。
func TestSetHeaderPairs_ReplacesAll(t *testing.T) {
	h := http.Header{}
	h.Set("Keep", "old")
	h.Set("Drop", "x")
	setHeaderPairs(h, [][2]string{{"Keep", "new"}, {"Added", "y"}})
	if h.Get("Keep") != "new" || h.Get("Added") != "y" {
		t.Fatalf("替换结果不对：%v", h)
	}
	if h.Get("Drop") != "" {
		t.Error("旧头应被整体清掉")
	}
}
