package uisrv

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"qing/core/internal/ai"
	"qing/core/internal/proxy"
)

// SPEC §8.1 U6：limit 上限 500，超限被夹到 500 且返回总数。
func TestListFlows_LimitClampedTo500(t *testing.T) {
	var flows []*proxy.Flow
	for i := 0; i < 600; i++ {
		flows = append(flows, &proxy.Flow{
			ID:         fmt.Sprintf("f%d", i),
			Method:     "GET",
			URL:        fmt.Sprintf("https://a.example/%d", i),
			StatusCode: 200,
			Protocol:   "h2",
		})
	}

	out := listFlowsTextFrom(flows, "", 9999)
	if n := strings.Count(out, "GET "); n != maxListFlowsLimit {
		t.Fatalf("limit=9999 应夹到 %d 条，实际 %d", maxListFlowsLimit, n)
	}
	if !strings.Contains(out, "600") {
		t.Fatalf("应告知总条数 600，实际首行：%s", firstLine(out))
	}
	// 必须提示还能缩小范围
	if !strings.Contains(out, "query") && !strings.Contains(out, "limit") {
		t.Fatalf("超限时应给出缩小范围的办法，实际：%s", firstLine(out))
	}
}

// limit 的其它边界：0/负数走默认 50；正好 500 不夹。
func TestListFlows_LimitBoundaries(t *testing.T) {
	var flows []*proxy.Flow
	for i := 0; i < 600; i++ {
		flows = append(flows, &proxy.Flow{
			ID: fmt.Sprintf("f%d", i), Method: "GET",
			URL: fmt.Sprintf("https://a/%d", i), StatusCode: 200,
		})
	}
	for _, c := range []struct{ in, want int }{
		{0, 50}, {-1, 50}, {1, 1}, {50, 50}, {500, 500}, {501, 500},
	} {
		out := listFlowsTextFrom(flows, "", c.in)
		if n := strings.Count(out, "GET "); n != c.want {
			t.Fatalf("limit=%d 应返回 %d 条，实际 %d", c.in, c.want, n)
		}
	}
}

// 过滤：query 命中 URL 子串 / 方法 / 状态码任一即可。
func TestListFlows_Filter(t *testing.T) {
	flows := []*proxy.Flow{
		{ID: "a", Method: "GET", URL: "https://x.example/ok", StatusCode: 200},
		{ID: "b", Method: "POST", URL: "https://x.example/login", StatusCode: 401},
	}

	out := listFlowsTextFrom(flows, "401", 50)
	if !strings.Contains(out, "login") {
		t.Fatalf("应按状态码 401 命中 login：%s", out)
	}
	if strings.Contains(out, "/ok") {
		t.Fatalf("不该返回未命中的 /ok：%s", out)
	}

	out = listFlowsTextFrom(flows, "post", 50)
	if !strings.Contains(out, "login") || strings.Contains(out, "/ok") {
		t.Fatalf("按方法 post 过滤失败：%s", out)
	}

	out = listFlowsTextFrom(flows, "x.example", 50)
	if !strings.Contains(out, "/ok") || !strings.Contains(out, "login") {
		t.Fatalf("按域过滤应两条都命中：%s", out)
	}
}

// 空列表/无匹配要给出可操作提示。
func TestListFlows_EmptyHints(t *testing.T) {
	if out := listFlowsTextFrom(nil, "", 50); !strings.Contains(out, "暂无") {
		t.Fatalf("空列表应提示「暂无」，实际 %q", out)
	}
	if out := listFlowsTextFrom(nil, "zzz", 50); !strings.Contains(out, "没有匹配") {
		t.Fatalf("无匹配应提示，实际 %q", out)
	}
}

// 不返回 body（SPEC §2 #18）。
func TestListFlows_NoBody(t *testing.T) {
	flows := []*proxy.Flow{{
		ID: "a", Method: "GET", URL: "https://x/", StatusCode: 200,
		RespBody: "SECRET-BODY-CONTENT", ReqBody: "REQ-SECRET",
	}}
	out := listFlowsTextFrom(flows, "", 50)
	if strings.Contains(out, "SECRET") {
		t.Fatalf("list_flows 绝不能返回 body：%s", out)
	}
}

// get_flow 的错误路径。
func TestGetFlow_Errors(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	tool := s.aiToolGetFlow(nil)

	if _, err := tool.Run(context.Background(), json.RawMessage(`{"flowId":"nope"}`)); err == nil {
		t.Fatal("不存在的 flowId 应报错")
	} else if !strings.Contains(err.Error(), "nope") {
		t.Fatalf("错误应包含 id，实际 %q", err.Error())
	}
	if _, err := tool.Run(context.Background(), json.RawMessage(`{"flowId":"  "}`)); err == nil {
		t.Fatal("空 flowId 应报错")
	}
	if _, err := tool.Run(context.Background(), json.RawMessage(`{}`)); err == nil {
		t.Fatal("缺 flowId 应报错")
	}
}

// SPEC §2 #19：两个新工具必须同时注册给内置 AI。
func TestNewFlowToolsRegisteredForBuiltinAI(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	reg := s.aiRegistry(t.TempDir(), ai.Profile{}, "", ai.PublicConfig{MaxSteps: 5}, nil)
	for _, name := range []string{"list_flows", "get_flow"} {
		if _, ok := reg.Get(name); !ok {
			t.Fatalf("内置 AI 注册表缺 %q（SPEC §2 #19 要求两边都注册）", name)
		}
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
