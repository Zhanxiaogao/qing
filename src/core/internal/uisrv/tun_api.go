package uisrv

// Phase 5 E1/E2：Windows Wintun TUN 透明抓包控制 API。
//
// 端点：
// - GET  /api/tun/status  返回当前运行态、管理员权限、wintun.dll 就绪态、配置与统计
// - POST /api/tun/config  保存 TUN 配置（进程白/黑名单、网段、DNS 上游）到 tun_config.json
// - POST /api/tun/start   开启 Windows Wintun TUN 透明抓包（写路由快照 + IP_UNICAST_IF 防环）
// - POST /api/tun/stop    关闭 TUN 并精确恢复系统路由

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"qing/core/internal/atomicfile"
	"qing/core/internal/i18n"
	"qing/core/internal/tun"
)

func (a *Server) tunDir() string {
	p := a.configPath
	if p == "" {
		p = chooseConfigPath(a.certMgr)
	}
	dir := filepath.Dir(p)
	if dir == "" || dir == "." {
		return "."
	}
	return dir
}

func (a *Server) initTUNController() {
	dir := a.tunDir()
	snapPath := filepath.Join(dir, "tun_route_snapshot.json")
	ctrl := tun.NewController(a.srv, snapPath)
	if b, err := os.ReadFile(filepath.Join(dir, "tun_config.json")); err == nil {
		var cfg tun.Config
		if json.Unmarshal(b, &cfg) == nil {
			ctrl.SetConfig(cfg)
		}
	}
	a.tunCtrl = ctrl
}

func (a *Server) handleTUNStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	if a.tunCtrl == nil {
		a.initTUNController()
	}
	writeJSON(w, 200, map[string]any{
		"status": a.tunCtrl.Status(),
		"config": a.tunCtrl.Config(),
	})
}

func (a *Server) handleTUNConfig(w http.ResponseWriter, r *http.Request) {
	if a.tunCtrl == nil {
		a.initTUNController()
	}
	if r.Method == http.MethodGet {
		writeJSON(w, 200, map[string]any{"config": a.tunCtrl.Config(), "status": a.tunCtrl.Status()})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	var patch tun.ConfigPatch
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&patch); err != nil {
		writeJSON(w, 400, map[string]string{"error": a.tReq(r, i18n.KeyCoreErrJsonFormatErr, "err", err.Error())})
		return
	}
	saved := a.tunCtrl.PatchConfig(patch)
	if b, err := json.MarshalIndent(saved, "", "  "); err == nil {
		_ = atomicfile.WriteFile(filepath.Join(a.tunDir(), "tun_config.json"), b, 0o600)
	}
	writeJSON(w, 200, map[string]any{
		"ok":     true,
		"config": saved,
		"status": a.tunCtrl.Status(),
	})
}

func (a *Server) handleTUNStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	if a.tunCtrl == nil {
		a.initTUNController()
	}
	if err := a.tunCtrl.Start(); err != nil {
		if errors.Is(err, tun.ErrElevationCancelled) {
			writeJSON(w, 200, map[string]any{
				"ok":        false,
				"cancelled": true,
				"error":     err.Error(),
				"status":    a.tunCtrl.Status(),
			})
			return
		}
		writeJSON(w, 400, map[string]any{
			"ok":     false,
			"error":  err.Error(),
			"status": a.tunCtrl.Status(),
		})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":     true,
		"status": a.tunCtrl.Status(),
	})
}

func (a *Server) handleTUNRecover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	if a.tunCtrl == nil {
		a.initTUNController()
	}
	recovered, err := a.tunCtrl.RecoverStaleRoutesNow()
	if err != nil {
		if errors.Is(err, tun.ErrElevationCancelled) {
			writeJSON(w, 200, map[string]any{
				"ok":        false,
				"cancelled": true,
				"error":     err.Error(),
				"status":    a.tunCtrl.Status(),
			})
			return
		}
		writeJSON(w, 400, map[string]any{
			"ok":     false,
			"error":  err.Error(),
			"status": a.tunCtrl.Status(),
		})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":        true,
		"recovered": recovered,
		"status":    a.tunCtrl.Status(),
	})
}

func (a *Server) handleTUNStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "method not allowed"})
		return
	}
	if a.tunCtrl == nil {
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	err := a.tunCtrl.Stop()
	if err != nil {
		writeJSON(w, 500, map[string]any{
			"ok":     false,
			"error":  err.Error(),
			"status": a.tunCtrl.Status(),
		})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":     true,
		"status": a.tunCtrl.Status(),
	})
}
