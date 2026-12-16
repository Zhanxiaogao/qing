package uisrv

// 见 SPEC/ref §12
//
// 端点：
//
// GET /api/gateway 取整份网关配置（{enabled, folders, collapsed, gateways, suspendSec}）
// PUT /api/gateway 保存整份配置（列表窗口的「全量覆盖写」，与 /api/breakpoints 同款）
//
// 为什么规则用「整份覆盖写」而不是像重写那样逐条：
// 网关的列表窗口就是一张可增删改排序的表 + 文件夹，与断点列表完全同构；
// 断点用的就是整份覆盖写，跟着它走能让两个窗口的前端代码保持一份心智模型。
// （代价是前端必须像断点那样有「载入前不许写回」的闸门，见 index.html 的 state.gwLoaded。）

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"qing/core/internal/proxy"
)

// handleGateway 读写整份网关配置。
func (a *Server) handleGateway(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		// 拷一份再发：folders/entries 的空值统一成 []（前端拿它直接分组渲染，
		// 见到 null 得自己兜底；在这里兜掉更省事，也避免把内部指针直接交出去）。
		c := a.srv.GatewayConfig()
		out := *c
		if out.Folders == nil {
			out.Folders = []string{}
		}
		if out.Entries == nil {
			out.Entries = []proxy.GatewayEntry{}
		}
		writeJSON(w, 200, &out)

	case http.MethodPut, http.MethodPost:
		raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
			return
		}
		var in proxy.GatewayConfig
		if err := json.Unmarshal(raw, &in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		a.srv.SetGatewayConfig(&in)
		a.broadcastConfigChanged("gateway")
		c := a.srv.GatewayConfig()
		writeJSON(w, 200, map[string]interface{}{
			"status":   "ok",
			"enabled":  c.Enabled,
			"gateways": len(c.Entries),
		})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// 请求体就是文件原文 —— 与断点/重写列表的「导入」交互一致（前端读文件后原样 POST）。
func (a *Server) handleGatewayImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	added, err := a.srv.GatewayImportCompat(raw)
	if err != nil {
		writeJSON(w, 400, map[string]interface{}{"status": "error", "message": err.Error()})
		return
	}
	a.broadcastConfigChanged("gateway")
	c := a.srv.GatewayConfig()
	writeJSON(w, 200, map[string]interface{}{
		"status":   "ok",
		"added":    added,
		"enabled":  c.Enabled,
		"gateways": len(c.Entries),
	})
}

// handleGatewayExport 导出网关规则。
//
// /api/gateway/export?native=1 → 本工具自己的形状（带文件夹与折叠态，导回来能完整还原）
func (a *Server) handleGatewayExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	native := strings.TrimSpace(r.URL.Query().Get("native")) != ""
	var (
		data []byte
		err  error
	)
	if native {
		data, err = json.MarshalIndent(a.srv.GatewayConfig(), "", "  ")
	} else {
		data, err = a.srv.GatewayExportCompat()
	}
	if err != nil {
		http.Error(w, "marshal: "+err.Error(), http.StatusInternalServerError)
		return
	}
	name := "gateway"
	if native {
		name = "gateway-native"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename="+name+".json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
