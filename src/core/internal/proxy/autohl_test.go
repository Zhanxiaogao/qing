package proxy

// 自动高亮规则引擎的单测。
//
// 这组测试存在的理由：规则引擎的语义是**组合式**的（类间「与」、类内「或」、
// 颜色有优先级、保存后要回溯），只靠界面点几下验不完 —— 而配错的规则
// 不会报错，只会「有的颜色该上没有」，属于最难被发现的那类缺陷。

import (
	"os"
	"testing"
)

func autoHLTestServer(t *testing.T) *Server {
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

func mkHLFlow(method string, status int, ct string, itcs ...string) *Flow {
	return &Flow{ID: "f-x", Method: method, StatusCode: status,
		RespContentType: ct, Interceptors: itcs}
}

// 默认必须是关的 —— 全新功能默认开会把用户的列表染成一片颜色。
func TestAutoHL_DefaultOff(t *testing.T) {
	s := autoHLTestServer(t)
	if s.AutoHLConfig().Enabled {
		t.Fatal("默认应当关闭")
	}
	if c := matchAutoHL(s.AutoHLConfig(), mkHLFlow("GET", 200, "application/json")); c != "" {
		t.Fatalf("关闭时不该命中，实际 %q", c)
	}
}

// 类内「或」：同一类里列多个值，命中任一即可。
func TestAutoHL_WithinCategoryOr(t *testing.T) {
	cfg := &AutoHLConfig{Enabled: true, Colors: map[string]AutoHLRule{
		"red": {Method: []string{"POST", "PUT"}},
	}}
	if c := matchAutoHL(cfg, mkHLFlow("POST", 200, "")); c != "red" {
		t.Fatalf("POST 应命中，实际 %q", c)
	}
	if c := matchAutoHL(cfg, mkHLFlow("put", 200, "")); c != "red" {
		t.Fatalf("小写 put 也应命中（大小写不敏感），实际 %q", c)
	}
	if c := matchAutoHL(cfg, mkHLFlow("GET", 200, "")); c != "" {
		t.Fatalf("GET 不该命中，实际 %q", c)
	}
}

// 类间「与」：四类都非空时必须全部命中。
func TestAutoHL_BetweenCategoriesAnd(t *testing.T) {
	cfg := &AutoHLConfig{Enabled: true, Colors: map[string]AutoHLRule{
		"green": {Method: []string{"POST"}, Status: []string{"2xx"}, Type: []string{"JSON"}},
	}}
	if c := matchAutoHL(cfg, mkHLFlow("POST", 201, "application/json; charset=utf-8")); c != "green" {
		t.Fatalf("三类全中应命中，实际 %q", c)
	}
	if c := matchAutoHL(cfg, mkHLFlow("GET", 201, "application/json")); c != "" {
		t.Fatalf("方法不符不该命中，实际 %q", c)
	}
	if c := matchAutoHL(cfg, mkHLFlow("POST", 404, "application/json")); c != "" {
		t.Fatalf("状态码不符不该命中，实际 %q", c)
	}
	if c := matchAutoHL(cfg, mkHLFlow("POST", 201, "text/html")); c != "" {
		t.Fatalf("类型不符不该命中，实际 %q", c)
	}
}

// 状态码：精确值与 2xx / 4xx 通配都要支持。
func TestAutoHL_StatusPatterns(t *testing.T) {
	cases := []struct {
		pat  string
		code int
		want bool
	}{
		{"200", 200, true}, {"200", 201, false},
		{"2xx", 204, true}, {"2xx", 404, false},
		{"4xx", 404, true}, {"5xx", 404, false},
		{"xxx", 404, false}, {"abc", 404, false},
	}
	for _, c := range cases {
		if got := statusMatches(c.pat, c.code); got != c.want {
			t.Errorf("statusMatches(%q,%d) = %v，期望 %v", c.pat, c.code, got, c.want)
		}
	}
}

// 拦截器：机器值要经映射后与界面标签比对（mapLocal 归入「重写」）。
func TestAutoHL_InterceptorLabels(t *testing.T) {
	cfg := &AutoHLConfig{Enabled: true, Colors: map[string]AutoHLRule{
		"blue": {Interceptor: []string{"重写"}},
	}}
	if c := matchAutoHL(cfg, mkHLFlow("GET", 200, "", "mapLocal")); c != "blue" {
		t.Fatalf("mapLocal 应映射成「重写」并命中，实际 %q", c)
	}
	if c := matchAutoHL(cfg, mkHLFlow("GET", 200, "", "gate")); c != "" {
		t.Fatalf("gate 不该命中「重写」，实际 %q", c)
	}
	// 空条件的那一类不参与判定：只配了拦截器的规则，方法随便是什么都行
	if c := matchAutoHL(cfg, mkHLFlow("DELETE", 500, "text/plain", "rewrite")); c != "blue" {
		t.Fatalf("只配拦截器时其它维度不该参与，实际 %q", c)
	}
}

// 颜色优先级：同时命中多条时，取 autoHLColors 里靠前的那个。
func TestAutoHL_ColorPriority(t *testing.T) {
	cfg := &AutoHLConfig{Enabled: true, Colors: map[string]AutoHLRule{
		"yellow": {Method: []string{"GET"}},
		"red":    {Method: []string{"GET"}},
	}}
	if c := matchAutoHL(cfg, mkHLFlow("GET", 200, "")); c != "red" {
		t.Fatalf("红在黄之前，应命中 red，实际 %q", c)
	}
	// 去掉红 → 落回黄
	delete(cfg.Colors, "red")
	if c := matchAutoHL(cfg, mkHLFlow("GET", 200, "")); c != "yellow" {
		t.Fatalf("应为 yellow，实际 %q", c)
	}
}

// 校验：非法颜色 / 空值 / 超量都要被拒。
func TestAutoHL_Validate(t *testing.T) {
	bad := []*AutoHLConfig{
		{Enabled: true, Colors: map[string]AutoHLRule{"purple": {Method: []string{"GET"}}}},
		{Enabled: true, Colors: map[string]AutoHLRule{"red": {Method: []string{"  "}}}},
	}
	for i, c := range bad {
		if err := ValidateAutoHLConfig(c); err == nil {
			t.Errorf("第 %d 个非法配置应当被拒", i)
		}
	}
	over := make([]string, 0, autoHLMaxValues+1)
	for i := 0; i <= autoHLMaxValues; i++ {
		over = append(over, "M"+itoa(i))
	}
	if err := ValidateAutoHLConfig(&AutoHLConfig{Enabled: true,
		Colors: map[string]AutoHLRule{"red": {Method: over}}}); err == nil {
		t.Error("超量取值应当被拒")
	}
	if err := ValidateAutoHLConfig(&AutoHLConfig{Enabled: true,
		Colors: map[string]AutoHLRule{"red": {Method: []string{"GET"}}}}); err != nil {
		t.Errorf("合法配置不该被拒：%v", err)
	}
}

// 回溯：只改「没有高亮」或「上一次也是自动高亮」的会话，**不覆盖手动高亮**。
func TestAutoHL_RetroApplyProtectsManual(t *testing.T) {
	s := autoHLTestServer(t)
	cfg := &AutoHLConfig{Enabled: true, Colors: map[string]AutoHLRule{
		"red": {Method: []string{"GET"}},
	}}
	if err := s.SetAutoHLConfig(cfg); err != nil {
		t.Fatalf("SetAutoHLConfig: %v", err)
	}

	manual := mkHLFlow("GET", 200, "")
	manual.ID, manual.Highlight, manual.AutoHL = "f-manual", "blue", false
	auto := mkHLFlow("GET", 200, "")
	auto.ID, auto.Highlight, auto.AutoHL = "f-auto", "yellow", true
	none := mkHLFlow("GET", 200, "")
	none.ID = "f-none"
	s.mu.Lock()
	s.flows = []*Flow{manual, auto, none}
	s.flowIdx = map[string]*Flow{"f-manual": manual, "f-auto": auto, "f-none": none}
	s.mu.Unlock()

	n := s.RetroApplyAutoHL()
	if manual.Highlight != "blue" || manual.AutoHL {
		t.Errorf("手动高亮被覆盖了：highlight=%q auto=%v", manual.Highlight, manual.AutoHL)
	}
	if auto.Highlight != "red" || !auto.AutoHL {
		t.Errorf("自动高亮应更新为 red：%q", auto.Highlight)
	}
	if none.Highlight != "red" || !none.AutoHL {
		t.Errorf("无高亮应被上色为 red：%q", none.Highlight)
	}
	if n < 2 {
		t.Errorf("至少要改到 2 条，实际 %d", n)
	}
}

// 首次入库时自动上色；关掉总开关后新会话不再被上色。
func TestAutoHL_AppliedOnPublish(t *testing.T) {
	s := autoHLTestServer(t)
	if err := s.SetAutoHLConfig(&AutoHLConfig{Enabled: true,
		Colors: map[string]AutoHLRule{"teal": {Status: []string{"2xx"}}}}); err != nil {
		t.Fatalf("SetAutoHLConfig: %v", err)
	}
	f := mkHLFlow("GET", 204, "")
	f.ID = "f-pub"
	s.publish(f)
	if f.Highlight != "teal" || !f.AutoHL {
		t.Fatalf("入库时应被自动上色，实际 highlight=%q auto=%v", f.Highlight, f.AutoHL)
	}
	// 关掉总开关
	if err := s.SetAutoHLConfig(&AutoHLConfig{Enabled: false,
		Colors: map[string]AutoHLRule{"teal": {Status: []string{"2xx"}}}}); err != nil {
		t.Fatalf("SetAutoHLConfig: %v", err)
	}
	g := mkHLFlow("GET", 200, "")
	g.ID = "f-pub2"
	s.publish(g)
	if g.Highlight != "" {
		t.Fatalf("总开关关闭后不该上色，实际 %q", g.Highlight)
	}
}

// 配置能落盘并读回（六个颜色都会被补齐）。
// 自动高亮要能作用到**后续新流量**。
//
// 背景：publishStarted 先把「进行中」那条入库，此时还没有状态码 / 响应类型；
// 若只在首次入库求值，带 status / type 的规则必然算不中 ⇒ 用户配好规则后
// 只有已有会话被回溯上色，之后新抓到的流量永远不高亮（「一次性生效」）。
func TestAutoHL_AppliesOnCompletion(t *testing.T) {
	s := autoHLTestServer(t)
	if err := s.SetAutoHLConfig(&AutoHLConfig{Enabled: true,
		Colors: map[string]AutoHLRule{"red": {Status: []string{"4xx"}}}}); err != nil {
		t.Fatalf("SetAutoHLConfig: %v", err)
	}

	f := &Flow{ID: "f-done", Method: "GET", StatusCode: 0}
	s.publishStarted(f)
	if cur := s.flowIdx["f-done"]; cur == nil || cur.Highlight != "" {
		t.Fatalf("进行中的会话当时还没有状态码，不该被上色：%+v", cur)
	}

	// 收尾：4xx ⇒ 必须补算上红色
	f.StatusCode = 404
	f.RespContentType = "text/html"
	f.Pending = false
	s.publish(f)
	if cur := s.flowIdx["f-done"]; cur == nil || cur.Highlight != "red" || !cur.AutoHL {
		t.Fatalf("完成后应补上自动高亮（red/AutoHL），实际 %+v", cur)
	}
}

// 收尾补算不得覆盖**手动**设过的颜色。
func TestAutoHL_CompletionKeepsManualColor(t *testing.T) {
	s := autoHLTestServer(t)
	if err := s.SetAutoHLConfig(&AutoHLConfig{Enabled: true,
		Colors: map[string]AutoHLRule{"red": {Status: []string{"4xx"}}}}); err != nil {
		t.Fatalf("SetAutoHLConfig: %v", err)
	}
	f := &Flow{ID: "f-manual", Method: "GET"}
	s.publishStarted(f)
	blue := "blue"
	s.PatchFlows([]string{"f-manual"}, FlowMetaPatch{Highlight: &blue})
	f.StatusCode = 500
	f.Pending = false
	s.publish(f)
	if cur := s.flowIdx["f-manual"]; cur == nil || cur.Highlight != "blue" {
		t.Fatalf("手动高亮应原样保留，实际 %+v", cur)
	}
}

func TestAutoHL_RoundTrip(t *testing.T) {
	s := autoHLTestServer(t)
	if err := s.SetAutoHLConfig(&AutoHLConfig{Enabled: true,
		Colors: map[string]AutoHLRule{"red": {Method: []string{"post", "POST", "get"}}}}); err != nil {
		t.Fatalf("SetAutoHLConfig: %v", err)
	}
	s2 := New("127.0.0.1:0", nil)
	s2.InitAutoHL()
	c := s2.AutoHLConfig()
	if !c.Enabled {
		t.Fatal("总开关应当读回 true")
	}
	got := c.Colors["red"].Method
	// 去重（大小写不敏感）+ 统一大写 + 排序（normalizeAutoHL 的行为）
	if len(got) != 2 || got[0] != "GET" || got[1] != "POST" {
		t.Fatalf("取值应去重（大小写不敏感）后统一大写并排序，实际 %v", got)
	}
	if len(c.Colors) != 6 {
		t.Fatalf("六个颜色都应补齐，实际 %d 个", len(c.Colors))
	}
}
