package uisrv

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"qing/core/internal/proxy"
)

// UpstreamProxyPreset 表示一条保存的二级代理预设（支持多条预设一键切换）。
type UpstreamProxyPreset struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url"`
	Mode  string `json:"mode,omitempty"`
	Rules string `json:"rules,omitempty"`
}

func upstreamBoolPtr(v bool) *bool { return &v }

func cfgUpstreamEnabled(cfg Config) bool {
	if cfg.UpstreamProxyEnabled != nil {
		return *cfg.UpstreamProxyEnabled
	}
	return strings.TrimSpace(cfg.UpstreamProxy) != ""
}

func cfgUpstreamFallbackDirect(cfg Config) bool {
	if cfg.UpstreamFallbackDirect != nil {
		return *cfg.UpstreamFallbackDirect
	}
	// 默认开启：连不上二级代理时自动降级直连，避免抓包期间整机断网。
	return true
}

func cfgUpstreamBypassLocal(cfg Config) bool {
	if cfg.UpstreamBypassLocal != nil {
		return *cfg.UpstreamBypassLocal
	}
	// 默认开启：localhost / 127.0.0.1 / ::1 绕行二级代理，避免本机调试请求被错发上游。
	return true
}

// applyUpstreamConfig 原子化校验并应用二级代理的全部开关、规则与地址。
func (a *Server) applyUpstreamConfig(cfg Config) error {
	if err := a.srv.SetUpstreamProxyRules(cfg.UpstreamProxyMode, cfg.UpstreamProxyRules); err != nil {
		return err
	}
	if err := a.srv.SetUpstreamProxy(cfg.UpstreamProxy); err != nil {
		return err
	}
	a.srv.SetUpstreamProxyEnabled(cfgUpstreamEnabled(cfg))
	a.srv.SetUpstreamFallbackDirect(cfgUpstreamFallbackDirect(cfg))
	a.srv.SetUpstreamBypassLocal(cfgUpstreamBypassLocal(cfg))
	return nil
}

// upstreamStatusResponse 是 /api/upstream/status 与 /api/upstream/retry 的统一返回结构。
type upstreamStatusResponse struct {
	OK bool `json:"ok"`
	proxy.UpstreamStatus
	Mode     string                `json:"mode"`
	Rules    string                `json:"rules"`
	ActiveID string                `json:"activeId,omitempty"`
	Presets  []UpstreamProxyPreset `json:"presets"`
}

func (a *Server) buildUpstreamStatusResp() upstreamStatusResponse {
	a.cfgMu.Lock()
	cfg := a.cfg
	a.cfgMu.Unlock()

	st := a.srv.UpstreamStatus()
	presets := cfg.UpstreamProxyPresets
	if presets == nil {
		presets = []UpstreamProxyPreset{}
	}
	mode := cfg.UpstreamProxyMode
	if mode == "" {
		mode = "allow"
	}
	return upstreamStatusResponse{
		OK:             true,
		UpstreamStatus: st,
		Mode:           mode,
		Rules:          cfg.UpstreamProxyRules,
		ActiveID:       cfg.UpstreamProxyActiveID,
		Presets:        presets,
	}
}

// GET /api/upstream/status：返回二级代理实时健康状态（disabled/ok/degraded/failed）与预设列表。
func (a *Server) handleUpstreamStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, 200, a.buildUpstreamStatusResp())
}

// POST /api/upstream/test：测试指定（或当前配置）二级代理的连通性、协议与认证。
func (a *Server) handleUpstreamTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		URL string `json:"url"`
	}
	if r.Body != nil {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		if err != nil {
			http.Error(w, "read body failed", http.StatusBadRequest)
			return
		}
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &req); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
		}
	}
	a.cfgMu.Lock()
	curURL := strings.TrimSpace(a.cfg.UpstreamProxy)
	selfAddr := listenAddr(a.cfg)
	a.cfgMu.Unlock()

	target := strings.TrimSpace(req.URL)
	if target == "" {
		target = curURL
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	res := proxy.TestUpstreamProxy(ctx, target, selfAddr)

	// 若测试的是当前配置的地址且通过，立即清除熔断态，让顶栏图标立刻变绿。
	if target != "" && target == curURL && res.OK {
		a.srv.ResetUpstreamHealth()
	}
	writeJSON(w, 200, struct {
		proxy.UpstreamTestResult
		Status proxy.UpstreamStatus `json:"status"`
	}{
		UpstreamTestResult: res,
		Status:             a.srv.UpstreamStatus(),
	})
}

// POST /api/upstream/retry：手动立即重连并探活当前二级代理，用于从降级/失败态立刻恢复。
func (a *Server) handleUpstreamRetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	res := a.srv.RetryUpstreamNow(ctx)
	writeJSON(w, 200, struct {
		proxy.UpstreamTestResult
		Status upstreamStatusResponse `json:"status"`
	}{
		UpstreamTestResult: res,
		Status:             a.buildUpstreamStatusResp(),
	})
}

// GET /api/upstream/detect：一键并发探测本机常见代理端口（自动跳过自身监听端口）。
func (a *Server) handleUpstreamDetect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	a.cfgMu.Lock()
	selfAddr := listenAddr(a.cfg)
	a.cfgMu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	items := proxy.DetectLocalProxies(ctx, selfAddr)
	if items == nil {
		items = []proxy.DetectedProxy{}
	}
	writeJSON(w, 200, map[string]any{
		"ok":    true,
		"items": items,
	})
}
