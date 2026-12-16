package proxy

// 会话元数据（高亮 / 备注）与「被网关拦下也要入库」的单测。
//
// 为什么必须有这组测试：
// 本轮的起因是「搜索条件配了却不生效」，而高亮/备注/网关这三项恰好都属于
// **原本根本没有数据底座**的字段 —— 光把前端读的字段名改对（f.highlights → f.highlight）
// 是不够的，还必须保证：
// 1. 写入口只接受**界面认得的取值**（否则又制造出一批搜不出来的脏数据）；
// 2. 被拦的请求真的进了列表（否则「拦截器 = 网关」永远搜不到东西）；
// 3. 下发时字段没被 cloneFlow 丢掉。
// 下面三组测试分别钉住这三点。

import (
	"net/http"
	"strings"
	"testing"
)

// ===========================================================================
// 高亮取值表 + 校验
// ===========================================================================

// 见 SPEC/ref §5
// 顺序错位会让「Control+3」选中错误的颜色，这种 bug 用户很难描述清楚。
func TestHighlightValues_OrderMatchesHotkeys(t *testing.T) {
	got := HighlightValues()
	want := []string{"", "red", "yellow", "green", "blue", "teal", "strike"}
	if len(got) != len(want) {
		t.Fatalf("取值个数 = %d，期望 %d：%v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("第 %d 项 = %q，期望 %q（顺序即 Control+1..5 / - / 0）", i, got[i], want[i])
		}
	}
}

// 必须返回副本，否则调用方（界面枚举下发）一次改动就会污染全局常量表。
func TestHighlightValues_ReturnsCopy(t *testing.T) {
	got := HighlightValues()
	if len(got) == 0 {
		t.Fatal("取值表为空")
	}
	got[0] = "被外部改坏了"
	if again := HighlightValues(); again[0] != HighlightNone {
		t.Fatalf("内部取值表被外部改动污染：%q", again[0])
	}
}

func TestValidateHighlight(t *testing.T) {
	// 合法：六个颜色 + 划线，外加空串（= 取消高亮）
	for _, v := range []string{"", "red", "yellow", "green", "blue", "teal", "strike"} {
		if err := ValidateHighlight(v); err != nil {
			t.Errorf("合法值 %q 被拒：%v", v, err)
		}
	}
	// 见 SPEC/ref §5
	for _, v := range []string{"pink", "Red", "RED", "gray", "grey", "strikethrough", "none", " red"} {
		err := ValidateHighlight(v)
		if err == nil {
			t.Errorf("非法值 %q 竟然通过了 —— 会让「高亮」搜索条件永远搜不出它", v)
			continue
		}
		// 报错必须告诉用户「能用哪些」，否则界面只能弹一句"失败"
		if !strings.Contains(err.Error(), "red") || !strings.Contains(err.Error(), "strike") {
			t.Errorf("非法值 %q 的报错没列出可用取值：%v", v, err)
		}
	}
}

// ===========================================================================
// PatchFlows：批量写 + patch 语义
// ===========================================================================

// 造几条已入库的会话，返回它们的 id（按入库顺序）。
func seedFlows(t *testing.T, s *Server, n int) []string {
	t.Helper()
	ids := make([]string, 0, n)
	for i := 0; i < n; i++ {
		f := &Flow{
			ID:     s.nextID(),
			Method: http.MethodGet,
			Scheme: "https",
			Host:   "api.example.com",
			Path:   "/v1/ping",
			URL:    "https://api.example.com/v1/ping",
		}
		s.publish(f)
		ids = append(ids, f.ID)
	}
	return ids
}

func TestPatchFlows_HighlightOnly(t *testing.T) {
	s := newTestServer(512 * 1024)
	ids := seedFlows(t, s, 3)
	// 先给其中一条写上备注，用来验证「只改高亮」不会顺手动备注
	if n := s.PatchFlows(ids[:1], FlowMetaPatch{Remark: strPtr("原备注")}); n != 1 {
		t.Fatalf("预置备注 updated=%d，期望 1", n)
	}

	hl := HighlightRed
	if n := s.PatchFlows(ids, FlowMetaPatch{Highlight: &hl}); n != 3 {
		t.Fatalf("批量改高亮 updated=%d，期望 3", n)
	}
	for _, id := range ids {
		f := s.FlowByID(id)
		if f == nil {
			t.Fatalf("取不到会话 %s", id)
		}
		if f.Highlight != HighlightRed {
			t.Errorf("%s 的高亮 = %q，期望 red", id, f.Highlight)
		}
	}
	// patch 里没给的字段一律不动
	if f := s.FlowByID(ids[0]); f.Remark != "原备注" {
		t.Errorf("只改高亮，备注却被动了：%q", f.Remark)
	}

	// 空串 = 取消高亮，必须是合法且有意义的写入
	none := HighlightNone
	if n := s.PatchFlows(ids, FlowMetaPatch{Highlight: &none}); n != 3 {
		t.Fatalf("取消高亮 updated=%d，期望 3", n)
	}
	for _, id := range ids {
		if f := s.FlowByID(id); f.Highlight != "" {
			t.Errorf("%s 取消高亮后仍为 %q", id, f.Highlight)
		}
	}
}

func TestPatchFlows_RemarkOnly(t *testing.T) {
	s := newTestServer(512 * 1024)
	ids := seedFlows(t, s, 2)

	v := "登录接口 · 待复测"
	if n := s.PatchFlows(ids, FlowMetaPatch{Remark: &v}); n != 2 {
		t.Fatalf("批量写备注 updated=%d，期望 2", n)
	}
	for _, id := range ids {
		if f := s.FlowByID(id); f.Remark != v {
			t.Errorf("%s 的备注 = %q，期望 %q", id, f.Remark, v)
		}
		// 备注是高亮之外的另一条搜索条件，不能顺手改高亮
		if f := s.FlowByID(id); f.Highlight != "" {
			t.Errorf("只写备注，高亮却被设成了 %q", f.Highlight)
		}
	}

	// 空串 = 清除备注
	empty := ""
	if n := s.PatchFlows(ids, FlowMetaPatch{Remark: &empty}); n != 2 {
		t.Fatalf("清除备注 updated=%d，期望 2", n)
	}
	for _, id := range ids {
		if f := s.FlowByID(id); f.Remark != "" {
			t.Errorf("%s 清除备注后仍为 %q", id, f.Remark)
		}
	}
}

func TestPatchFlows_BothFieldsAtOnce(t *testing.T) {
	s := newTestServer(512 * 1024)
	ids := seedFlows(t, s, 1)
	hl, rm := HighlightTeal, "同时改两个"
	if n := s.PatchFlows(ids, FlowMetaPatch{Highlight: &hl, Remark: &rm}); n != 1 {
		t.Fatalf("updated=%d，期望 1", n)
	}
	f := s.FlowByID(ids[0])
	if f.Highlight != HighlightTeal || f.Remark != rm {
		t.Fatalf("两个字段未同时生效：highlight=%q remark=%q", f.Highlight, f.Remark)
	}
}

// 空 ids / 全部未命中 → 返回 0 且**不报错**：会话可能已因 5000 条上限被淘汰，
// 这属于正常情形，界面不该弹错误框。
func TestPatchFlows_NoopCasesReturnZero(t *testing.T) {
	s := newTestServer(512 * 1024)
	ids := seedFlows(t, s, 1)

	hl := HighlightBlue
	if n := s.PatchFlows(nil, FlowMetaPatch{Highlight: &hl}); n != 0 {
		t.Fatalf("空 ids → updated=%d，期望 0", n)
	}
	if n := s.PatchFlows([]string{}, FlowMetaPatch{Highlight: &hl}); n != 0 {
		t.Fatalf("空切片 ids → updated=%d，期望 0", n)
	}
	// 已淘汰的 id 不能计数，也不能因为 nil 而 panic
	if n := s.PatchFlows([]string{"f-999999"}, FlowMetaPatch{Highlight: &hl}); n != 0 {
		t.Fatalf("未命中 id → updated=%d，期望 0", n)
	}
	// 混合：命中 1 条 + 未命中 1 条 → 只计命中的
	if n := s.PatchFlows([]string{ids[0], "f-999999"}, FlowMetaPatch{Highlight: &hl}); n != 1 {
		t.Fatalf("混合 ids → updated=%d，期望 1", n)
	}
	// 一个字段都不给的 patch = 什么都不改，但仍算「命中」（便于界面统一处理）
	if n := s.PatchFlows(ids, FlowMetaPatch{}); n != 1 {
		t.Fatalf("空 patch → updated=%d，期望 1（命中即计数）", n)
	}
	if f := s.FlowByID(ids[0]); f.Highlight != HighlightBlue || f.Remark != "" {
		t.Fatalf("空 patch 竟然改了字段：highlight=%q remark=%q", f.Highlight, f.Remark)
	}
}

// 下发链路完整性：FlowByID（经 cloneFlow）与 Flows（经 Summary）都必须带上
// Highlight / Remark —— 前端就是拿这两份数据做搜索的，任何一层漏拷都会重现
// 「设了高亮却搜不出来」。
func TestFlowMeta_SurvivesCloneAndSummary(t *testing.T) {
	s := newTestServer(512 * 1024)
	ids := seedFlows(t, s, 1)
	hl, rm := HighlightYellow, "下发链路"
	if n := s.PatchFlows(ids, FlowMetaPatch{Highlight: &hl, Remark: &rm}); n != 1 {
		t.Fatal("写入失败")
	}

	// 详情（cloneFlow）
	if f := s.FlowByID(ids[0]); f.Highlight != hl || f.Remark != rm {
		t.Fatalf("cloneFlow 丢字段：highlight=%q remark=%q", f.Highlight, f.Remark)
	}

	// 列表（Summary）
	var sum *Flow
	for _, x := range s.Flows() {
		if x.ID == ids[0] {
			sum = x
		}
	}
	if sum == nil {
		t.Fatal("列表里找不到这条会话")
	}
	if sum.Highlight != hl || sum.Remark != rm {
		t.Fatalf("Summary 丢字段：highlight=%q remark=%q", sum.Highlight, sum.Remark)
	}
}

// cloneFlow 对 Interceptors 必须深拷贝（与 Notes 同理），否则列表快照下发后
// addInterceptor 的 append 可能改写已发出的切片底层数组。
func TestCloneFlow_DeepCopiesInterceptors(t *testing.T) {
	orig := &Flow{ID: "f-1", Interceptors: []string{"gate"}}
	c := cloneFlow(orig)
	c.Interceptors = append(c.Interceptors, "rewrite")
	if len(orig.Interceptors) != 1 {
		t.Fatalf("cloneFlow 未深拷贝 Interceptors，原会话被追加成 %v", orig.Interceptors)
	}
}

// ===========================================================================
// 网关：explicit 语义 + 被拦入库
// ===========================================================================

// ShouldBlockHostEx 的 explicit 决定「CONNECT 层要不要留痕」：
// 命中拦截名单（用户点名要拦）→ true；只是没在放行名单里 → false。
// 判错会让列表被浏览器那几十条 CONNECT 淹没。
func TestShouldBlockHostEx_ExplicitSemantics(t *testing.T) {
	cases := []struct {
		name         string
		block, allow string
		host         string
		wantBlocked  bool
		wantExplicit bool
	}{
		{"命中拦截名单 → explicit", "ads.example.com", "", "ads.example.com", true, true},
		{"通配命中拦截名单 → explicit", "*.ads.example.com", "", "t.ads.example.com", true, true},
		// 改：「仅允许」未命中由「拦但非 explicit」改为**绕行（不拦）**。
		// 官方文档：非匹配的流量将执行绕行策略，不是屏蔽。见 gate.go:ShouldBlockHostEx ①。
		{"allow 未命中 → 绕行（不拦）", "", "*.example.com", "ads.other.com", false, false},
		{"allow 命中 → 不拦", "", "*.example.com", "api.example.com", false, false},
		{"两张名单都空 → 不拦", "", "", "any.com", false, false},
		{"block 优先于 allow → explicit", "evil.example.com", "*.example.com", "evil.example.com", true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newTestServer(512 * 1024)
			if err := s.SetHostAccess(c.block, c.allow); err != nil {
				t.Fatalf("SetHostAccess: %v", err)
			}
			blocked, why, explicit := s.ShouldBlockHostEx(c.host)
			if blocked != c.wantBlocked || explicit != c.wantExplicit {
				t.Fatalf("ShouldBlockHostEx(%q) = (blocked=%v explicit=%v)，期望 (%v,%v)",
					c.host, blocked, explicit, c.wantBlocked, c.wantExplicit)
			}
			if blocked && why == "" {
				t.Error("拦下了却没给原因 —— 界面无法告诉用户为什么")
			}
			// 兼容包装：ShouldBlockHost 必须与 Ex 的 blocked 完全一致
			if b2, _ := s.ShouldBlockHost(c.host); b2 != blocked {
				t.Fatalf("ShouldBlockHost(%q)=%v 与 Ex 的 %v 不一致", c.host, b2, blocked)
			}
		})
	}
}

// 被拦的请求必须是一条**能在列表里看到的会话**，并且带 gate 拦截器标记 ——
// 「拦截器 = 网关」这条搜索条件的数据来源就在这里。
func TestPublishGateBlock_EntersListWithGateMarker(t *testing.T) {
	s := newTestServer(512 * 1024)
	ch := s.Subscribe()
	defer s.Unsubscribe(ch)

	f := s.publishGateBlock(gateBlock{
		Method:     http.MethodConnect,
		Scheme:     "https",
		Host:       "ads.example.com",
		Path:       "/",
		URL:        "https://ads.example.com/",
		ClientAddr: "127.0.0.1:5555",
		Package:    "com.example.app",
		Protocol:   "HTTP/1.1",
		ProxyProto: "http",
		Reason:     "命中拦截名单：ads.example.com",
	})
	if f == nil || f.ID == "" {
		t.Fatal("publishGateBlock 未返回有效会话")
	}

	// 上屏（订阅者拿到的摘要也要带标记，否则新建行不会有黄/红点与拦截器列）
	sum := waitFlow(t, ch)
	if sum.ID != f.ID {
		t.Fatalf("订阅到的是 %s，期望 %s", sum.ID, f.ID)
	}
	if !hasStr(sum.Interceptors, "gate") {
		t.Errorf("上屏摘要缺 gate 标记：%v", sum.Interceptors)
	}

	// 落库
	got := s.FlowByID(f.ID)
	if got == nil {
		t.Fatal("被拦会话没有入库 —— 「拦截器=网关」将永远搜不到")
	}
	if got.StatusCode != http.StatusForbidden || got.StatusText != "Forbidden" {
		t.Errorf("状态码 = %d %q，期望 403 Forbidden", got.StatusCode, got.StatusText)
	}
	if !hasStr(got.Interceptors, "gate") {
		t.Errorf("入库会话缺 gate 标记：%v", got.Interceptors)
	}
	if !strings.Contains(got.Error, "命中拦截名单") {
		t.Errorf("Error 未写明被拦原因：%q", got.Error)
	}
	// 用 Error 而不是 Notes：被拦是「没有转发」，属于失败，界面上应是红点
	if len(got.Notes) != 0 {
		t.Errorf("被拦不该写 Notes（那是「转发完好只是打了折扣」的语义）：%v", got.Notes)
	}
	if got.URL != "https://ads.example.com/" || got.Host != "ads.example.com" {
		t.Errorf("URL/Host 未按原样记录：url=%q host=%q", got.URL, got.Host)
	}
	if got.ReqEndMs < got.ReqStartMs {
		t.Errorf("被拦即终止，不应有负耗时：start=%d end=%d", got.ReqStartMs, got.ReqEndMs)
	}

	// 客户端信息（手机直连场景要能看出来源设备）
	if got.ClientAddr != "127.0.0.1:5555" || got.ClientIP != "127.0.0.1" || got.ClientPort != 5555 {
		t.Errorf("客户端字段未正确拆分：addr=%q ip=%q port=%d", got.ClientAddr, got.ClientIP, got.ClientPort)
	}
	if got.AppPackage != "com.example.app" {
		t.Errorf("远端自报包名未被采纳：%q", got.AppPackage)
	}
}

// 没有客户端地址时不能 panic，也不该编造一个 ConnID。
func TestPublishGateBlock_NoClientAddr(t *testing.T) {
	s := newTestServer(512 * 1024)
	f := s.publishGateBlock(gateBlock{
		Method: http.MethodGet, Scheme: "http", Host: "blocked.example.com",
		Path: "/x", URL: "http://blocked.example.com/x", Reason: "不在放行名单内",
	})
	got := s.FlowByID(f.ID)
	if got == nil {
		t.Fatal("未入库")
	}
	if got.ClientAddr != "" {
		t.Errorf("无来源地址却写了 ClientAddr=%q", got.ClientAddr)
	}
	if !strings.Contains(got.Error, "不在放行名单内") {
		t.Errorf("Error = %q，未带上原因", got.Error)
	}
}

// 被拦会话也必须能被高亮/备注 —— 用户常做的事就是「拦了一批，标个颜色再细看」。
func TestGateBlockedFlow_AcceptsHighlightAndRemark(t *testing.T) {
	s := newTestServer(512 * 1024)
	f := s.publishGateBlock(gateBlock{
		Method: http.MethodGet, Scheme: "http", Host: "ads.example.com",
		Path: "/t.gif", URL: "http://ads.example.com/t.gif", Reason: "命中拦截名单：ads.example.com",
	})
	hl, rm := HighlightRed, "误拦，待加白名单"
	if n := s.PatchFlows([]string{f.ID}, FlowMetaPatch{Highlight: &hl, Remark: &rm}); n != 1 {
		t.Fatalf("updated=%d，期望 1", n)
	}
	got := s.FlowByID(f.ID)
	if got.Highlight != hl || got.Remark != rm {
		t.Fatalf("被拦会话不接受元数据：highlight=%q remark=%q", got.Highlight, got.Remark)
	}
	// 高亮/备注不该动拦截器标记
	if !hasStr(got.Interceptors, "gate") {
		t.Errorf("写元数据后 gate 标记丢了：%v", got.Interceptors)
	}
}

// ===========================================================================
// 测试辅助
// ===========================================================================

func strPtr(s string) *string { return &s }

func hasStr(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

// ===========================================================================
// publish 接力：完成帧不得抹掉 Read / Remark
// ===========================================================================

// 代理路径每条请求的「完成帧」都是新建的 Flow（Read=false / Remark=""），
// publish 会用它替换同 ID 的旧对象。旧实现只接力 Highlight / AutoHL ⇒
// 对「进行中」的会话标记的已阅 / 备注在完成那一刻被静默抹掉。
func TestPublish_CarriesReadAndRemark(t *testing.T) {
	s := newTestServer(512 * 1024)
	ids := seedFlows(t, s, 1)

	read := true
	remark := "进行中写的备注"
	if n := s.PatchFlows(ids, FlowMetaPatch{Read: &read, Remark: &remark}); n != 1 {
		t.Fatalf("预置元数据 updated=%d，期望 1", n)
	}
	old := s.FlowByID(ids[0])
	done := *old
	done.Read = false // 完成帧没有这两个字段
	done.Remark = ""
	done.Pending = false
	done.StatusCode = 200
	s.publish(&done)

	got := s.FlowByID(ids[0])
	if got == nil {
		t.Fatalf("完成帧发布后取不到会话 %s", ids[0])
	}
	if !got.Read {
		t.Error("完成帧抹掉了已阅（界面表现：已阅行又亮回去）")
	}
	if got.Remark != remark {
		t.Errorf("完成帧抹掉了备注：%q，期望 %q", got.Remark, remark)
	}
}

// 反向：显式「取消已阅 / 清空备注」必须生效 —— 不能因为老对象上曾经是 true/非空就复活。
func TestPublish_ExplicitUnreadAndClearRemark(t *testing.T) {
	s := newTestServer(512 * 1024)
	ids := seedFlows(t, s, 1)
	yes, no := true, false
	remark, empty := "先写上", ""
	if n := s.PatchFlows(ids, FlowMetaPatch{Read: &yes, Remark: &remark}); n != 1 {
		t.Fatalf("预置元数据 updated=%d，期望 1", n)
	}
	if n := s.PatchFlows(ids, FlowMetaPatch{Read: &no, Remark: &empty}); n != 1 {
		t.Fatalf("取消元数据 updated=%d，期望 1", n)
	}
	old := s.FlowByID(ids[0])
	done := *old
	s.publish(&done)
	got := s.FlowByID(ids[0])
	if got.Read {
		t.Error("显式取消已阅被 publish 复活了")
	}
	if got.Remark != "" {
		t.Errorf("显式清空备注被 publish 复活了：%q", got.Remark)
	}
}
