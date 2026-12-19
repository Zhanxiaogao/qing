package uisrv

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"qing/core/internal/sysnet"
)

// UIServerBinding 描述已通过同步强绑定与回环 instanceId 自检的 UI/API 监听结果。
type UIServerBinding struct {
	LocalAddr     string // 本机回环访问地址，如 "127.0.0.1:9001"
	LocalURL      string // 完整本机 URL，如 "http://127.0.0.1:9001"
	ListenAddr    string // 实际监听地址，如 ":9001" 或 "127.0.0.1:9001"
	Port          int    // 实际生效端口
	PreferredPort int    // 期望端口
	Fallback      bool   // 是否因冲突/劫持触发了顺延换端口
	Server        *http.Server
}

const (
	uiFallbackSpan        = 10 // 默认顺延尝试范围：preferred .. preferred+9（如 9001..9010），随后回落随机端口 0
	uiHealthCheckTimeout  = 600 * time.Millisecond
	uiHealthCheckAttempts = 3
)

// StartUIServer 同步绑定管理端口并完成回环 instanceId 自检：
//   - 默认通配地址（":9001" / "0.0.0.0:9001"）：强制先绑 tcp4 0.0.0.0（Windows 开启 SO_EXCLUSIVEADDRUSE）
//     并尽力补绑 tcp6 [::]（IPV6_V6ONLY=1），彻底杜绝双栈分裂；
//   - 绑定后立刻向本机回环 /api/health 发快速校验，确认返回的 instanceId 确属本进程
//     （挡住 macOS SO_REUSEADDR 下其他进程占住 127.0.0.1:9001 劫持回环、或接受连接不应答的黑洞监听）；
//   - allowFallback=true 且首选端口冲突/劫持时，自动顺延 preferred+1..preferred+9，最后回落 OS 随机空闲端口，
//     并将最终实际端口同步到 APIAddr、proxy selfPorts 与 LAN 发现。
func (a *Server) StartUIServer(preferredAddr string, allowFallback bool) (UIServerBinding, error) {
	return a.startUIServerWithOpts(preferredAddr, allowFallback, sysnet.ListenTCP, uiHealthCheckTimeout)
}

func (a *Server) startUIServerWithOpts(
	preferredAddr string,
	allowFallback bool,
	listenFn func(string) (net.Listener, error),
	probeTimeout time.Duration,
) (UIServerBinding, error) {
	raw := strings.TrimSpace(preferredAddr)
	if raw == "" {
		raw = ":9001"
	}
	host, portStr, err := net.SplitHostPort(raw)
	if err != nil {
		return UIServerBinding{}, fmt.Errorf("无效的管理监听地址 %q: %w", raw, err)
	}
	prefPort := 0
	if portStr != "" {
		p, perr := strconv.Atoi(portStr)
		if perr != nil || p < 0 || p > 65535 {
			return UIServerBinding{}, fmt.Errorf("无效的管理端口 %q", portStr)
		}
		prefPort = p
	}

	cleanHost := strings.Trim(strings.TrimSpace(host), "[]")
	isWildcard := cleanHost == "" || cleanHost == "0.0.0.0" || cleanHost == "*"
	checkHost := cleanHost
	switch cleanHost {
	case "", "0.0.0.0", "*":
		checkHost = "127.0.0.1"
	case "::", "::0":
		checkHost = "::1"
	}

	candidates := uiCandidatePorts(prefPort, allowFallback)
	wantID := a.serverInstanceID()
	var lastErr error

	for _, candPort := range candidates {
		bindAddr := ""
		if isWildcard {
			bindAddr = fmt.Sprintf(":%d", candPort)
		} else {
			bindAddr = net.JoinHostPort(cleanHost, strconv.Itoa(candPort))
		}

		ln, lerr := listenFn(bindAddr)
		if lerr != nil {
			lastErr = fmt.Errorf("监听 %s 失败: %w", bindAddr, lerr)
			StartupLog("ui-bind", "port", candPort, "ok", false, "stage", "listen", "err", lerr.Error())
			continue
		}

		actualPort := candPort
		if ta, ok := ln.Addr().(*net.TCPAddr); ok && ta.Port > 0 {
			actualPort = ta.Port
		}
		if actualPort <= 0 {
			_ = ln.Close()
			lastErr = fmt.Errorf("监听 %s 返回无效端口 %v", bindAddr, ln.Addr())
			continue
		}

		srv := &http.Server{
			Addr:              bindAddr,
			Handler:           a.Handler(),
			ReadHeaderTimeout: 10 * time.Second,
			IdleTimeout:       120 * time.Second,
		}
		go func(s *http.Server, l net.Listener) {
			if serr := s.Serve(l); serr != nil && !errors.Is(serr, http.ErrServerClosed) && !errors.Is(serr, net.ErrClosed) {
				StartupLog("ui-serve", "err", serr.Error())
			}
		}(srv, ln)

		if verr := verifyUILoopbackOwner(checkHost, actualPort, wantID, probeTimeout); verr != nil {
			lastErr = fmt.Errorf("端口 %d 回环归属校验失败: %w", actualPort, verr)
			StartupLog("ui-bind", "port", actualPort, "ok", false, "stage", "self-check", "err", verr.Error())
			_ = srv.Close()
			_ = ln.Close()
			continue
		}

		localAddr := net.JoinHostPort(checkHost, strconv.Itoa(actualPort))
		localURL := "http://" + localAddr
		actualListen := bindAddr
		if candPort == 0 {
			if isWildcard {
				actualListen = fmt.Sprintf(":%d", actualPort)
			} else {
				actualListen = net.JoinHostPort(cleanHost, strconv.Itoa(actualPort))
			}
		}

		a.SetAPIAddr(localAddr)
		a.setUIServer(srv)
		if a.srv != nil {
			a.srv.AddSelfAddr(localAddr)
			a.srv.AddSelfAddr(fmt.Sprintf(":%d", actualPort))
		}
		a.StartLANDiscovery()

		fallback := prefPort > 0 && actualPort != prefPort
		StartupLog("ui-bind",
			"ok", true,
			"port", actualPort,
			"preferred", prefPort,
			"fallback", fallback,
			"localAddr", localAddr)
		return UIServerBinding{
			LocalAddr:     localAddr,
			LocalURL:      localURL,
			ListenAddr:    actualListen,
			Port:          actualPort,
			PreferredPort: prefPort,
			Fallback:      fallback,
			Server:        srv,
		}, nil
	}

	if lastErr == nil {
		lastErr = errors.New("未找到可用的管理端口")
	}
	return UIServerBinding{}, lastErr
}

func uiCandidatePorts(preferred int, allowFallback bool) []int {
	if preferred <= 0 {
		return []int{0}
	}
	if !allowFallback {
		return []int{preferred}
	}
	out := make([]int, 0, uiFallbackSpan+1)
	for i := 0; i < uiFallbackSpan; i++ {
		p := preferred + i
		if p > 65535 {
			break
		}
		out = append(out, p)
	}
	out = append(out, 0)
	return out
}

func verifyUILoopbackOwner(host string, port int, wantInstanceID string, timeout time.Duration) error {
	if timeout <= 0 {
		timeout = uiHealthCheckTimeout
	}
	cli := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:             nil,
			DisableKeepAlives: true,
		},
	}
	url := "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/api/health"
	var lastErr error
	for attempt := 0; attempt < uiHealthCheckAttempts; attempt++ {
		resp, err := cli.Get(url)
		if err != nil {
			lastErr = err
			// 若是超时（典型表现：占位进程接受 TCP 但永不应答），立即判定被劫持，不再浪费重试时间。
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				return fmt.Errorf("回环健康检查超时（疑似端口被无响应进程占用）: %w", err)
			}
			time.Sleep(30 * time.Millisecond)
			continue
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
		_ = resp.Body.Close()
		if rerr != nil {
			return fmt.Errorf("读取健康检查响应失败: %w", rerr)
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("健康检查返回状态码 %d（端口疑似被其他服务占用）", resp.StatusCode)
		}
		var payload struct {
			Status     string `json:"status"`
			InstanceID string `json:"instanceId"`
		}
		if jerr := json.Unmarshal(body, &payload); jerr != nil {
			return fmt.Errorf("健康检查响应非 qing JSON: %w", jerr)
		}
		if payload.Status != "ok" || payload.InstanceID == "" || payload.InstanceID != wantInstanceID {
			return fmt.Errorf("instanceId 不匹配（got=%q want=%q，端口被其他进程劫持）", payload.InstanceID, wantInstanceID)
		}
		return nil
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("回环健康检查未通过")
}

func (a *Server) setUIServer(srv *http.Server) {
	a.apiAddrMu.Lock()
	a.uiSrv = srv
	a.apiAddrMu.Unlock()
}

func (a *Server) closeUIServer() {
	a.apiAddrMu.Lock()
	srv := a.uiSrv
	a.uiSrv = nil
	a.apiAddrMu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

// boundUIPort 返回当前已绑定的管理端口；尚未设置时返回 0。
func (a *Server) boundUIPort() int {
	a.apiAddrMu.Lock()
	addr := strings.TrimSpace(a.apiAddr)
	a.apiAddrMu.Unlock()
	if addr == "" {
		return 0
	}
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	p, err := strconv.Atoi(portStr)
	if err != nil || p <= 0 || p > 65535 {
		return 0
	}
	return p
}

// normalizeLocalAPIAddr 将实际监听地址归一化为本机回环 host:port（如 "[::]:9001" / "0.0.0.0:9001" -> "127.0.0.1:9001"）。
func normalizeLocalAPIAddr(actualAddr, requestedAddr string) string {
	host, portStr, err := net.SplitHostPort(strings.TrimSpace(actualAddr))
	if err != nil {
		host, portStr, err = net.SplitHostPort(strings.TrimSpace(requestedAddr))
		if err != nil {
			return "127.0.0.1:9001"
		}
	}
	cleanHost := strings.Trim(strings.TrimSpace(host), "[]")
	switch cleanHost {
	case "", "0.0.0.0", "::", "::0", "*":
		cleanHost = "127.0.0.1"
	}
	if portStr == "" {
		portStr = "9001"
	}
	return net.JoinHostPort(cleanHost, portStr)
}
