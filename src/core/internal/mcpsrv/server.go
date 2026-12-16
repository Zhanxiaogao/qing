package mcpsrv

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"qing/core/internal/ai"
)

// Invoker 是「执行一次工具调用」的抽象。
//
// 为什么不直接用 ai.Tool.Run：工具调用还要走 ai.Runner（统一的事件、截断、
// 错误包装）。MCP 与内置 agent 因此共用同一条执行路径，不会漂移。
type Invoker interface {
	// Invoke 执行 mcpName 对应的工具。返回给模型看的纯文本。
	Invoke(ctx context.Context, toolName string, args json.RawMessage) (string, error)
}

// InvokerFunc 让调用方用函数字面量实现 Invoker。
type InvokerFunc func(ctx context.Context, toolName string, args json.RawMessage) (string, error)

// Invoke 实现 Invoker。
func (f InvokerFunc) Invoke(ctx context.Context, toolName string, args json.RawMessage) (string, error) {
	return f(ctx, toolName, args)
}

// Options 是构造 Server 的依赖。
type Options struct {
	// Tools 是要暴露的工具集合（调用方负责白名单，本包不做过滤）。
	Tools []ExposedTool
	// Invoker 执行工具调用。
	Invoker Invoker
	// Auth 是可选鉴权钩子：nil = 不校验（「访问令牌」关闭）。
	// 返回非 nil ⇒ 401。
	Auth func(r *http.Request) error
	// Version 是上报给客户端的 server 版本（一般传 qing 的版本号）。
	Version string
}

// Server 是 MCP 端点的装配体。
//
// 起端点**常开**（用户定板：不要总开关），是否要令牌由 Auth 决定。
type Server struct {
	opts    Options
	mcp     *mcp.Server
	handler http.Handler
	// tracker 按 HTTP 请求记账，供前端展示「X 个 MCP 实例正在运行中」。
	// ⚠ 不能用 mcp.Sessions：会话只增不减，数字会虚高（见 activity.go）。
	tracker *clientTracker
}

// New 构造 MCP server。
//
// 构造期就做完所有校验（ValidateTools），并**在此刻**注册全部工具——不搞
// 运行时增删，因为工具的集合在进程生命周期内是固定的；运行时变更只会引入
// 「客户端缓存了旧 tools/list」这类难查的问题。
func New(opts Options) (*Server, error) {
	if opts.Invoker == nil {
		return nil, errors.New("mcpsrv: Invoker 不能为 nil")
	}
	if err := ValidateTools(opts.Tools); err != nil {
		return nil, err
	}

	impl := &mcp.Implementation{Name: "qing", Version: orDefault(opts.Version, "dev")}
	sdk := mcp.NewServer(impl, nil)

	// mcpName -> ai.Tool 的索引，供 handler 回查（也便于日志用语义名）。
	byMCPName := make(map[string]*ai.Tool, len(opts.Tools))
	for _, t := range opts.Tools {
		byMCPName[t.MCPName] = t.Tool
	}

	for _, t := range opts.Tools {
		sdk.AddTool(ToMCPTool(t.MCPName, t.Tool), func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name := req.Params.Name
			args := req.Params.Arguments
			// mcpName 已经过 ValidateTools 校验，一定在表里；防御性取一下。
			tl, ok := byMCPName[name]
			if !ok {
				return CallResultOf("", fmt.Errorf("未知工具 %q", name)), nil
			}
			out, err := opts.Invoker.Invoke(ctx, tl.Name, args)
			return CallResultOf(out, err), nil
		})
	}

	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return sdk }, nil)

	s := &Server{opts: opts, mcp: sdk, handler: streamable, tracker: newClientTracker()}
	return s, nil
}

// Handler 返回带鉴权的 HTTP 入口，挂到 mux 的 /mcp 上。
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenAuth := s.opts.Auth != nil
		if tokenAuth {
			if err := s.opts.Auth(r); err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer realm="qing"`)
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
		}
		// 鉴权通过后才记账：未授权的探测请求不应该被算成「运行中的实例」。
		if s.tracker != nil {
			s.tracker.touch(clientKey(r, tokenAuth))
		}
		s.handler.ServeHTTP(w, r)
	})
}

// ToolNames 返回会暴露给客户端的工具名（排序后）。
func (s *Server) ToolNames() []string { return ToolNames(s.opts.Tools) }

// ActiveClients 返回最近 window 内有请求的客户端数（按令牌或 IP+UA 去重）。
//
// window <= 0 时退回 ActiveClientWindow。
func (s *Server) ActiveClients(window time.Duration) int {
	if window <= 0 {
		window = ActiveClientWindow
	}
	return s.tracker.count(window)
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
