package uisrv

// 重写规则的总开关与文件夹分组 API。
//
// 端点：
//
// GET /api/rewrite/config 取重写配置（{enabled, folders}）
// PUT /api/rewrite/config 保存重写配置（局部更新，见下）
//
// 为什么与规则本身（/api/rules，数组）分开：
// 两者写入时机完全不同 —— 总开关/文件夹是「配置级」低频写，
// 而规则是编辑器的「全量覆盖写」。分开后互不干扰，也避免每次编辑规则都动总开关。

import (
	"encoding/json"
	"io"
	"net/http"

	"qing/core/internal/proxy"
)

// handleRewriteConfig 读/写重写总开关与文件夹列表。
//
// 采用与 /api/proxy/config 一致的「原始 map + 结构体」双读局部更新契约：
// 只有请求里**真的带了**某字段才覆盖，否则沿用当前值。
// 这对 folders 尤其关键 —— 前端只想切一下总开关时若没带 folders，
// 「整体覆盖」会把用户辛苦建的文件夹全清空。
func (a *Server) handleRewriteConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		c := a.srv.RewriteConfig()
		if c == nil {
			c = &proxy.RewriteConfig{Enabled: true}
		}
		if c.Folders == nil {
			c.Folders = []string{}
		}
		writeJSON(w, 200, c)

	case http.MethodPut, http.MethodPost:
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
			return
		}
		var in proxy.RewriteConfig
		if err := json.Unmarshal(raw, &in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		var present map[string]json.RawMessage
		_ = json.Unmarshal(raw, &present)
		_, hasEnabled := present["enabled"]
		_, hasFolders := present["folders"]

		cur := a.srv.RewriteConfig()
		next := &proxy.RewriteConfig{Enabled: cur.Enabled, Folders: cur.Folders}
		if hasEnabled {
			next.Enabled = in.Enabled
		}
		if hasFolders {
			next.Folders = in.Folders
		}
		if next.Folders == nil {
			next.Folders = []string{}
		}
		a.srv.SetRewriteConfig(next)
		a.broadcastConfigChanged("rewrite")
		writeJSON(w, 200, map[string]interface{}{
			"status":  "ok",
			"enabled": next.Enabled,
			"folders": next.Folders,
		})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
