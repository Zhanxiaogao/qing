package uisrv

// Hosts 管理 HTTP API。
//
// 端点：
//
//	GET  /api/hosts        取当前 HostsConfig
//	PUT  /api/hosts        保存整份 HostsConfig（全量覆盖写）
//	POST /api/hosts        同 PUT
//	GET  /api/hosts/export 导出 HostsConfig JSON（附件下载）
//	POST /api/hosts/import 导入 HostsConfig JSON（默认覆写，?mode=merge 合并 profiles）

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// handleHosts 读写整份 Hosts 配置。
func (a *Server) handleHosts(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, a.srv.HostsConfig())

	case http.MethodPut, http.MethodPost:
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "read body: " + err.Error()})
			return
		}
		var cfg proxy.HostsConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json: " + err.Error()})
			return
		}
		if err := proxy.ValidateHostsConfig(cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if err := a.srv.SetHostsConfig(cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		a.broadcastConfigChanged("hosts")
		writeJSON(w, http.StatusOK, a.srv.HostsConfig())

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleHostsExport 导出当前 Hosts 配置为可重新导入的 JSON 附件。
func (a *Server) handleHostsExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	data, err := json.MarshalIndent(a.srv.HostsConfig(), "", "  ")
	if err != nil {
		http.Error(w, "marshal: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="qing-hosts.json"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// handleHostsImport 导入 Hosts 配置 JSON。
//
// 支持完整 HostsConfig 对象或纯 []HostsProfile 数组；
// 默认覆写当前配置，传 ?mode=merge 时按 profile 合并进现有配置。
func (a *Server) handleHostsImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "read body: " + err.Error()})
		return
	}
	incoming, err := decodeHostsImportPayload(raw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	cfg := incoming
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("mode")), "merge") {
		merged, err := mergeHostsConfigs(a.srv.HostsConfig(), incoming)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		cfg = merged
	}
	if err := proxy.ValidateHostsConfig(cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := a.srv.SetHostsConfig(cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	a.broadcastConfigChanged("hosts")
	writeJSON(w, http.StatusOK, a.srv.HostsConfig())
}

// decodeHostsImportPayload 解析导入请求体，兼容完整 HostsConfig 与纯 []HostsProfile 数组。
func decodeHostsImportPayload(raw []byte) (proxy.HostsConfig, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return proxy.HostsConfig{}, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreErrImportEmpty))
	}
	if trimmed[0] == '[' {
		var profiles []proxy.HostsProfile
		if err := json.Unmarshal(trimmed, &profiles); err != nil {
			return proxy.HostsConfig{}, fmt.Errorf("invalid hosts profiles json: %w", err)
		}
		wrapped, err := json.Marshal(map[string]any{
			"enabled":  true,
			"profiles": profiles,
		})
		if err != nil {
			return proxy.HostsConfig{}, fmt.Errorf("encode hosts config: %w", err)
		}
		var cfg proxy.HostsConfig
		if err := json.Unmarshal(wrapped, &cfg); err != nil {
			return proxy.HostsConfig{}, fmt.Errorf("invalid hosts config: %w", err)
		}
		return cfg, nil
	}
	var cfg proxy.HostsConfig
	if err := json.Unmarshal(trimmed, &cfg); err != nil {
		return proxy.HostsConfig{}, fmt.Errorf("invalid json: %w", err)
	}
	return cfg, nil
}

// mergeHostsConfigs 将导入配置的 profiles 合并进当前配置；同 id 项覆盖，新项追加。
// 通过 JSON 层合并，避免对 HostsConfig/HostsProfile 内部字段名产生强耦合。
func mergeHostsConfigs(cur, incoming proxy.HostsConfig) (proxy.HostsConfig, error) {
	curBytes, err := json.Marshal(cur)
	if err != nil {
		return proxy.HostsConfig{}, fmt.Errorf("marshal current hosts config: %w", err)
	}
	inBytes, err := json.Marshal(incoming)
	if err != nil {
		return proxy.HostsConfig{}, fmt.Errorf("marshal incoming hosts config: %w", err)
	}
	var curMap map[string]json.RawMessage
	var inMap map[string]json.RawMessage
	if err := json.Unmarshal(curBytes, &curMap); err != nil {
		return proxy.HostsConfig{}, fmt.Errorf("decode current hosts config: %w", err)
	}
	if err := json.Unmarshal(inBytes, &inMap); err != nil {
		return proxy.HostsConfig{}, fmt.Errorf("decode incoming hosts config: %w", err)
	}

	var curProfiles []json.RawMessage
	if rawProfiles, ok := curMap["profiles"]; ok && len(bytes.TrimSpace(rawProfiles)) > 0 && string(bytes.TrimSpace(rawProfiles)) != "null" {
		if err := json.Unmarshal(rawProfiles, &curProfiles); err != nil {
			return proxy.HostsConfig{}, fmt.Errorf("decode current profiles: %w", err)
		}
	}
	var inProfiles []json.RawMessage
	if rawProfiles, ok := inMap["profiles"]; ok && len(bytes.TrimSpace(rawProfiles)) > 0 && string(bytes.TrimSpace(rawProfiles)) != "null" {
		if err := json.Unmarshal(rawProfiles, &inProfiles); err != nil {
			return proxy.HostsConfig{}, fmt.Errorf("decode incoming profiles: %w", err)
		}
	}

	indexByID := make(map[string]int, len(curProfiles))
	for i, item := range curProfiles {
		var meta struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(item, &meta) == nil && meta.ID != "" {
			indexByID[meta.ID] = i
		}
	}
	for _, item := range inProfiles {
		var meta struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(item, &meta) == nil && meta.ID != "" {
			if idx, exists := indexByID[meta.ID]; exists {
				curProfiles[idx] = item
				continue
			}
			indexByID[meta.ID] = len(curProfiles)
		}
		curProfiles = append(curProfiles, item)
	}

	mergedProfiles, err := json.Marshal(curProfiles)
	if err != nil {
		return proxy.HostsConfig{}, fmt.Errorf("encode merged profiles: %w", err)
	}
	curMap["profiles"] = mergedProfiles

	mergedBytes, err := json.Marshal(curMap)
	if err != nil {
		return proxy.HostsConfig{}, fmt.Errorf("encode merged hosts config: %w", err)
	}
	var out proxy.HostsConfig
	if err := json.Unmarshal(mergedBytes, &out); err != nil {
		return proxy.HostsConfig{}, fmt.Errorf("decode merged hosts config: %w", err)
	}
	return out, nil
}
