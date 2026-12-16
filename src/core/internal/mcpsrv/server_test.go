package mcpsrv

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// fakeInvoker 记录被调了哪些工具、传了什么参数。
type fakeInvoker struct {
	calls []call
	fail  bool
}

type call struct {
	name string
	args string
}

func (f *fakeInvoker) Invoke(ctx context.Context, name string, args json.RawMessage) (string, error) {
	f.calls = append(f.calls, call{name: name, args: string(args)})
	if f.fail {
		return "", errString("权限拒绝：当前为只读权限")
	}
	return "结果 from " + name, nil
}

func buildServer(t *testing.T) (*Server, *fakeInvoker) {
	t.Helper()
	return buildServerAuth(t, "")
}

// buildServerAuth 构造一个带可选 Bearer 校验的服务端（want 为空 = 不鉴权）。
func buildServerAuth(t *testing.T, want string) (*Server, *fakeInvoker) {
	t.Helper()
	ro := testTool("list_flows", false)
	mt := testTool("replay", true)
	inv := &fakeInvoker{}
	opts := Options{
		Tools: []ExposedTool{
			{MCPName: "qing_list_flows", Tool: &ro},
			{MCPName: "qing_replay", Tool: &mt},
		},
		Invoker: inv,
		Version: "test",
	}
	if want != "" {
		opts.Auth = func(r *http.Request) error {
			if r.Header.Get("Authorization") != "Bearer "+want {
				return errors.New("unauthorized")
			}
			return nil
		}
	}
	s, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s, inv
}

func doJSON(t *testing.T, h http.Handler, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// 端点常开：不配 Auth 时任何请求都能进。
func TestHandler_NoAuthWhenTokenDisabled(t *testing.T) {
	s, _ := buildServer(t)
	rec := doJSON(t, s.Handler(), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "")
	if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusNotFound {
		t.Fatalf("未启用令牌时不该拦截，实际 %d", rec.Code)
	}
}

// 配了 Auth：错 token / 无 token → 401；对 token 放行。
func TestHandler_TokenAuth(t *testing.T) {
	s, _ := buildServerAuth(t, "tok")
	h := s.Handler()
	if rec := doJSON(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "wrong"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("错 token 状态码 = %d，want 401", rec.Code)
	}
	if rec := doJSON(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("无 token 状态码 = %d，want 401", rec.Code)
	}
	if rec := doJSON(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "tok"); rec.Code == http.StatusUnauthorized {
		t.Fatalf("正确 token 不该 401，实际 %d", rec.Code)
	}
}

// New 的校验前移：坏的工具集合在构造期就炸，不留到运行时。
func TestNew_RejectsInvalid(t *testing.T) {
	if _, err := New(Options{Invoker: InvokerFunc(func(context.Context, string, json.RawMessage) (string, error) {
		return "", nil
	})}); err == nil {
		t.Fatal("没有工具时应报错")
	}
	if _, err := New(Options{
		Tools: []ExposedTool{{MCPName: "qing_x", Tool: nil}},
	}); err == nil {
		t.Fatal("Invoker 为 nil 时应报错")
	}
}

// ToolNames 暴露给外部用于「MCP 窗口展示工具列表」。
func TestServer_ToolNames(t *testing.T) {
	s, _ := buildServer(t)
	got := s.ToolNames()
	sort.Strings(got)
	want := []string{"qing_list_flows", "qing_replay"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("ToolNames = %v，want %v", got, want)
	}
}

// Invoker 收到的是**去掉前缀**的语义名（ai.Tool.Name），
// 因为权限门的 Scope、日志、审计都按内部名走。
func TestInvoker_ReceivesSemanticName(t *testing.T) {
	inv := &fakeInvoker{}
	ro := testTool("list_flows", false)
	s, err := New(Options{
		Tools:   []ExposedTool{{MCPName: "qing_list_flows", Tool: &ro}},
		Invoker: inv,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	sdkSrv := s.mcp
	// 用真实的 in-memory 传输来调用（比直接摸 handler 更接近真实链路）
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := sdkSrv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "qing_list_flows",
		Arguments: map[string]any{"flowId": "abc"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if res.IsError {
		t.Fatalf("不该是错误结果：%s", textOfResult(res))
	}
	if len(inv.calls) != 1 {
		t.Fatalf("Invoker 被调 %d 次，want 1", len(inv.calls))
	}
	if inv.calls[0].name != "list_flows" {
		t.Fatalf("Invoker 收到的名字 = %q，want list_flows（去前缀）", inv.calls[0].name)
	}
	if !strings.Contains(inv.calls[0].args, `"abc"`) {
		t.Fatalf("参数丢了：%q", inv.calls[0].args)
	}
}

// 工具执行失败 → 必须是 IsError=true 的工具结果，而不是协议级 error。
func TestInvoker_ErrorBecomesIsErrorResult(t *testing.T) {
	inv := &fakeInvoker{fail: true}
	mt := testTool("replay", true)
	s, err := New(Options{
		Tools:   []ExposedTool{{MCPName: "qing_replay", Tool: &mt}},
		Invoker: inv,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := s.mcp.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "qing_replay", Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("CallTool 本身不该报协议错：%v", err)
	}
	if !res.IsError {
		t.Fatal("权限拒绝应体现为 IsError=true")
	}
	if !strings.Contains(textOfResult(res), "只读权限") {
		t.Fatalf("错误内容应含原因，实际 %q", textOfResult(res))
	}
}

// tools/list 必须只返回白名单里的工具，且按字典序（SDK 行为，实测确认）。
func TestToolsList_OnlyWhitelisted(t *testing.T) {
	ro := testTool("list_flows", false)
	mt := testTool("replay", true)
	unwanted := testTool("shell", true) // 绝不能出现
	_ = unwanted
	s, err := New(Options{
		Tools: []ExposedTool{
			{MCPName: "qing_replay", Tool: &mt},
			{MCPName: "qing_list_flows", Tool: &ro},
		},
		Invoker: InvokerFunc(func(context.Context, string, json.RawMessage) (string, error) { return "", nil }),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := s.mcp.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	lt, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var names []string
	for _, tl := range lt.Tools {
		names = append(names, tl.Name)
	}
	want := []string{"qing_list_flows", "qing_replay"} // 字典序
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("tools/list = %v，want %v", names, want)
	}
	for _, n := range names {
		if n == "shell" || strings.Contains(n, "shell") {
			t.Fatalf("特权工具泄漏：%s", n)
		}
	}
}
