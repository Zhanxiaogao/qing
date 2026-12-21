package uisrv

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"qing/core/internal/i18n"
	"qing/core/internal/sysnet"
	"sort"
	"strings"
	"sync"
	"time"
)

// defaultMCPLanPort 是独立局域网 MCP 监听器的默认端口（与 19001 本地管理端口隔离）。
const defaultMCPLanPort = 19002

type mcpLanState struct {
	mu         sync.Mutex
	enabled    bool
	port       int
	srv        *http.Server
	ln         net.Listener
	addr       string
	lastErr    string
	listenHost string // 默认为空（绑定 0.0.0.0）；单测可设为 127.0.0.1 以避免 Windows 防火墙弹窗
}

// mcpLanStatus 是 GET /api/mcp 与 /api/mcp/lan 返回的局域网 MCP 状态视图。
type mcpLanStatus struct {
	Enabled   bool     `json:"enabled"`
	Port      int      `json:"port"`
	Addr      string   `json:"addr,omitempty"`
	LanIPs    []string `json:"lanIps,omitempty"`
	Endpoints []string `json:"endpoints,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// SetCaptureController 注入平台级抓包控制钩子（如 Android VpnService 的 start/pause）。
// 未注入时 capture_control 沿用桌面端代理端口启停逻辑。
func (a *Server) SetCaptureController(fn func(action string) (string, error)) {
	a.captureCtrlMu.Lock()
	a.captureCtrl = fn
	a.captureCtrlMu.Unlock()
}

func (a *Server) captureController() func(action string) (string, error) {
	a.captureCtrlMu.RLock()
	fn := a.captureCtrl
	a.captureCtrlMu.RUnlock()
	return fn
}

// mcpLanHandler 仅暴露 /mcp 并强制私有网段/回环来源校验，绝不把管理 API 暴露到局域网。
func (a *Server) mcpLanHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isPrivateSource(r.RemoteAddr) {
			http.Error(w, "forbidden: only loopback or private LAN allowed", http.StatusForbidden)
			return
		}
		if r.URL.Path != "/mcp" {
			http.NotFound(w, r)
			return
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, Mcp-Session-Id")
			w.Header().Set("Access-Control-Expose-Headers", "Mcp-Session-Id")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		a.handleMCP(w, r)
	})
}

// StartMCPLan 热启动（或切换端口重启）独立局域网 MCP 监听器。
func (a *Server) StartMCPLan(port int) (mcpLanStatus, error) {
	if port <= 0 || port > 65535 {
		port = defaultMCPLanPort
	}

	a.mcp.mu.RLock()
	hasMCP := a.mcp.server != nil
	mcpErr := a.mcp.lastErr
	a.mcp.mu.RUnlock()
	if !hasMCP {
		err := fmt.Errorf("%s", i18n.T(a.EffectiveLocale(), i18n.KeyCoreErrMcpNotReady, "err", mcpErr))
		a.mcpLan.mu.Lock()
		a.mcpLan.lastErr = err.Error()
		a.mcpLan.mu.Unlock()
		return a.MCPLanStatus(), err
	}

	a.mcpLan.mu.Lock()
	if a.mcpLan.enabled && a.mcpLan.port == port && a.mcpLan.srv != nil {
		st := a.mcpLanStatusLocked()
		a.mcpLan.mu.Unlock()
		return st, nil
	}
	prevSrv := a.mcpLan.srv
	a.mcpLan.srv = nil
	a.mcpLan.ln = nil
	a.mcpLan.enabled = false
	a.mcpLan.addr = ""
	a.mcpLan.mu.Unlock()

	if prevSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = prevSrv.Shutdown(ctx)
		cancel()
	}

	a.mcpLan.mu.Lock()
	listenHost := a.mcpLan.listenHost
	a.mcpLan.mu.Unlock()
	if listenHost == "" {
		listenHost = "0.0.0.0"
	}
	listenAddr := net.JoinHostPort(listenHost, fmt.Sprintf("%d", port))
	ln, err := sysnet.ListenTCP(listenAddr)
	if err != nil {
		a.mcpLan.mu.Lock()
		a.mcpLan.port = port
		a.mcpLan.lastErr = err.Error()
		st := a.mcpLanStatusLocked()
		a.mcpLan.mu.Unlock()
		return st, err
	}

	actualPort := port
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok && tcpAddr.Port > 0 {
		actualPort = tcpAddr.Port
	}
	httpSrv := &http.Server{Handler: a.mcpLanHandler()}
	go func() {
		_ = httpSrv.Serve(ln)
	}()

	a.mcpLan.mu.Lock()
	a.mcpLan.enabled = true
	a.mcpLan.port = actualPort
	a.mcpLan.srv = httpSrv
	a.mcpLan.ln = ln
	a.mcpLan.addr = ln.Addr().String()
	a.mcpLan.lastErr = ""
	st := a.mcpLanStatusLocked()
	a.mcpLan.mu.Unlock()
	return st, nil
}

// StopMCPLan 热停止独立局域网 MCP 监听器（不影响本地 127.0.0.1 API 与 /mcp）。
func (a *Server) StopMCPLan() mcpLanStatus {
	a.mcpLan.mu.Lock()
	srv := a.mcpLan.srv
	a.mcpLan.srv = nil
	a.mcpLan.ln = nil
	a.mcpLan.enabled = false
	a.mcpLan.addr = ""
	a.mcpLan.lastErr = ""
	st := a.mcpLanStatusLocked()
	a.mcpLan.mu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = srv.Shutdown(ctx)
		cancel()
	}
	return st
}

// MCPLanStatus 返回当前局域网 MCP 监听状态与候选端点列表。
func (a *Server) MCPLanStatus() mcpLanStatus {
	a.mcpLan.mu.Lock()
	defer a.mcpLan.mu.Unlock()
	return a.mcpLanStatusLocked()
}

func (a *Server) mcpLanStatusLocked() mcpLanStatus {
	port := a.mcpLan.port
	if port <= 0 {
		port = defaultMCPLanPort
	}
	ips := localPrivateIPv4s()
	endpoints := make([]string, 0, len(ips))
	for _, ip := range ips {
		endpoints = append(endpoints, fmt.Sprintf("http://%s:%d/mcp", ip, port))
	}
	return mcpLanStatus{
		Enabled:   a.mcpLan.enabled,
		Port:      port,
		Addr:      a.mcpLan.addr,
		LanIPs:    ips,
		Endpoints: endpoints,
		Error:     a.mcpLan.lastErr,
	}
}

// localPrivateIPv4s 返回本机可用的局域网 IPv4（排除回环与 169.254 链路本地地址）。
func localPrivateIPv4s() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	out := make([]string, 0, 2)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		name := strings.ToLower(iface.Name)
		if strings.HasPrefix(name, "tun") || strings.HasPrefix(name, "ppp") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, ad := range addrs {
			ipNet, ok := ad.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			s := ip.String()
			if !isPrivateIP(ip) {
				continue
			}
			if _, dup := seen[s]; dup {
				continue
			}
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func isPrivateIP(ip net.IP) bool {
	return ip.IsPrivate()
}

// handleMCPLan 处理 GET/POST /api/mcp/lan。
// 开启局域网 MCP 时默认自动启用访问令牌校验（autoEnableToken 缺省为 true），
// 但仍允许调用方显式传 false 或在令牌开关中手动关闭。
func (a *Server) handleMCPLan(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, a.MCPLanStatus())
	case http.MethodPost:
		var in struct {
			Enabled         *bool `json:"enabled"`
			Port            int   `json:"port"`
			AutoEnableToken *bool `json:"autoEnableToken"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
			return
		}
		port := in.Port
		if port <= 0 {
			port = a.MCPLanStatus().Port
		}
		if port <= 0 || port > 65535 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": a.tReq(r, i18n.KeyCoreErrPortRange)})
			return
		}
		if in.Enabled == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": a.tReq(r, i18n.KeyCoreErrEnabledRequired)})
			return
		}
		if !*in.Enabled {
			st := a.StopMCPLan()
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":           true,
				"lan":          st,
				"tokenEnabled": a.aiStore != nil && a.aiStore.MCPTokenEnabled(),
				"tokenCount":   a.mcpTokenCount(),
			})
			return
		}

		autoTok := true
		if in.AutoEnableToken != nil {
			autoTok = *in.AutoEnableToken
		}
		tokenAutoEnabled := false
		if autoTok && a.aiStore != nil && !a.aiStore.MCPTokenEnabled() {
			if err := a.aiStore.SetMCPTokenEnabled(true); err == nil {
				tokenAutoEnabled = true
			}
		}

		st, err := a.StartMCPLan(port)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"ok":    false,
				"error": err.Error(),
				"lan":   st,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":               true,
			"lan":              st,
			"tokenEnabled":     a.aiStore != nil && a.aiStore.MCPTokenEnabled(),
			"tokenAutoEnabled": tokenAutoEnabled,
			"tokenCount":       a.mcpTokenCount(),
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *Server) mcpTokenCount() int {
	if a.aiStore == nil {
		return 0
	}
	return len(a.aiStore.ListMCPTokens())
}
