package uisrv

// 网速限制 / 网络环境模拟 API。
//
// 端点：
//
// GET /api/throttle 取整份配置 {enabled, profiles, index}
// PUT /api/throttle 整份覆盖写（列表窗口的保存语义，与 /api/gateway 同款）
// GET /api/throttle/presets 取内置预设（9 个）+ 每个预设的上下行参数
// POST /api/throttle/import 导入规则（请求体是导出文件的原文）
// GET /api/throttle/export?native=1 导出 qing 原生格式规则
//
// 预设值统一由后端作为单一数据源下发，避免前后端各自硬编码产生漂移（配置文件里
// 只存 mode 枚举，不存数值），qing 照抄这个结构；但数值必须只有一份真源 ——
// 前后端各写一份迟早漂移（重写规则的中文对照表就踩过这个坑）。

import (
	"qing/core/internal/i18n"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"qing/core/internal/proxy"
)

// handleThrottle 读写整份网速限制配置。
func (a *Server) handleThrottle(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		c := a.srv.ThrottleConfig()
		out := *c
		if out.Profiles == nil {
			out.Profiles = []proxy.ThrottleProfile{}
		}
		writeJSON(w, 200, &out)

	case http.MethodPut, http.MethodPost:
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
			return
		}
		var in proxy.ThrottleConfig
		if err := json.Unmarshal(raw, &in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		// 与导入同一套口径：空域名的规则永远匹配不到 host（看着开着却没效果），
		// 「延迟放行」两个阶段都为 0 也等于没配 —— 都直接拒绝，不静默吞掉。
		if idx, msg := validateThrottleProfiles(in.Profiles); msg != "" {
			writeJSON(w, 400, map[string]interface{}{
				"status":  "error",
				"message": a.tReq(r, i18n.KeyCoreErrThrottleRuleInvalid, "n", idx+1, "msg", msg),
			})
			return
		}
		// 设备范围：非法值归一、白名单去重清洗；「已选设备却一台都没勾」直接拒。
		if idx, msg := normalizeThrottleDeviceScope(&in); msg != "" {
			writeJSON(w, 400, map[string]interface{}{
				"status":  "error",
				"message": throttleDeviceScopeMsg(idx, msg),
			})
			return
		}
		a.srv.SetThrottleConfig(&in)
		a.broadcastConfigChanged("throttle")
		c := a.srv.ThrottleConfig()
		writeJSON(w, 200, map[string]interface{}{
			"status":   "ok",
			"enabled":  c.Enabled,
			"profiles": len(c.Profiles),
			"index":    c.Index,
		})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// handleThrottlePresets 下发内置预设（顺序即下拉顺序）。
func (a *Server) handleThrottlePresets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, 200, map[string]interface{}{"presets": proxy.ThrottlePresets})
}

// handleThrottleImport 导入规则：请求体是导出文件的原文。
//
// 接受两种形状：
// - 完整配置 {"enabled":…, "profiles":[…], "index":…}
// - 纯数组 [{...}, {...}]（用户手抄/别的工具导出的列表）
//
// 语义 = **替换**而不是合并：这是「导入一份配置」，不是「追加规则」；
// 想要追加可以导出后手工合并再导入（与断点/网关的导入口径一致）。
func (a *Server) handleThrottleImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var cfg proxy.ThrottleConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		var arr []proxy.ThrottleProfile
		if err2 := json.Unmarshal(raw, &arr); err2 != nil {
			writeJSON(w, 400, map[string]interface{}{"status": "error", "message": a.tReq(r, i18n.KeyCoreErrThrottleJsonShape)})
			return
		}
		cfg = proxy.ThrottleConfig{Enabled: true, Profiles: arr, Index: len(arr) - 1}
	}
	if cfg.Profiles == nil {
		cfg.Profiles = []proxy.ThrottleProfile{}
	}
	// 域名必填：空域名的规则永远匹配不到任何 host（ActiveThrottle 会直接返回 nil），
	// 用户会看到「明明开着却没效果」。导入时直接拒绝比静默吞掉更诚实。
	if idx, msg := validateThrottleProfiles(cfg.Profiles); msg != "" {
		writeJSON(w, 400, map[string]interface{}{
			"status":  "error",
			"message": a.tReq(r, i18n.KeyCoreErrThrottleRuleMissing, "n", idx+1, "msg", msg),
		})
		return
	}
	if idx, msg := normalizeThrottleDeviceScope(&cfg); msg != "" {
		writeJSON(w, 400, map[string]interface{}{
			"status":  "error",
			"message": throttleDeviceScopeMsg(idx, msg),
		})
		return
	}
	a.srv.SetThrottleConfig(&cfg)
	a.broadcastConfigChanged("throttle")
	c := a.srv.ThrottleConfig()
	writeJSON(w, 200, map[string]interface{}{
		"status":   "ok",
		"enabled":  c.Enabled,
		"profiles": len(c.Profiles),
	})
}

// handleThrottleExport 导出规则（qing 自己的形状，导回来能完整还原）。
func (a *Server) handleThrottleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	data, err := json.MarshalIndent(a.srv.ThrottleConfig(), "", "  ")
	if err != nil {
		http.Error(w, "marshal: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=qing-throttle.json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}

// validateThrottleProfiles 校验规则列表（PUT 与导入共用同一套口径）。
//
// 返回第一条不合法规则的下标（从 0 起）与原因；全部合法返回 (-1, "")。
// 只校验「会静默不生效」的三类：
//
// · 空域名 —— ActiveThrottle 直接返回 nil，看着开着却什么都没限；
// · 「延迟放行」两阶段都为 0 —— 等于配了一条什么都不做的规则；
// · 「最小耗时」下限为 0 —— 同上。
func validateThrottleProfiles(profiles []proxy.ThrottleProfile) (int, string) {
	for i, pr := range profiles {
		// ：匹配维度改成「域名 / 路径」二选一。
		// host → 域名必填（路径字段不参与，留着也无害）；
		// path → 路径必填，域名不参与（任意主机都算）；
		// url → 旧值（主机 AND 路径），只为兼容既有数据。
		if pr.Match == proxy.ThrottleMatchPath {
			if strings.TrimSpace(pr.Path) == "" {
				return i, i18n.TActive(i18n.KeyCoreThPathRequired)
			}
			if pr.Mode != proxy.ThrottleDelay && pr.Mode != proxy.ThrottleMinDur {
				return i, i18n.TActive(i18n.KeyCoreThPathDelayOnly)
			}
		} else {
			if strings.TrimSpace(pr.Host) == "" {
				return i, i18n.TActive(i18n.KeyCoreThDomainRequired)
			}
			if pr.Match == proxy.ThrottleMatchURL {
				if strings.TrimSpace(pr.Path) == "" {
					return i, i18n.TActive(i18n.KeyCoreThDompathRequired)
				}
				if pr.Mode != proxy.ThrottleDelay && pr.Mode != proxy.ThrottleMinDur {
					return i, i18n.TActive(i18n.KeyCoreThDompathDelayOnly)
				}
			}
		}
		if pr.Mode == proxy.ThrottleDelay {
			req, resp := pr.ThrottleDelays()
			if req.MinMs <= 0 && req.MaxMs <= 0 && resp.MinMs <= 0 && resp.MaxMs <= 0 {
				return i, i18n.TActive(i18n.KeyCoreThDelayRequired)
			}
		}
		if pr.Mode == proxy.ThrottleMinDur {
			if pr.MinDuration.MinMs <= 0 && pr.MinDuration.MaxMs <= 0 {
				return i, i18n.TActive(i18n.KeyCoreThMinDurRequired)
			}
		}
	}
	return -1, ""
}

// normalizeThrottleDeviceScope 规范化设备范围与白名单，并拦下「已选设备却一台都没勾」。
//
// 返回第一条不合法规则的下标（-1 = 全局字段的问题）与中文原因；全部合法返回 (-1, "")。
// 非法范围值一律归零成 ""（语义回到旧口径：全局 = 全部设备、规则 = 跟随全局）——
// 宁可退回老行为，也不要因为一个拼错的值把整份配置判成 400。
func normalizeThrottleDeviceScope(cfg *proxy.ThrottleConfig) (int, string) {
	cfg.DeviceScope = normalizeThrottleDeviceScopeValue(cfg.DeviceScope, false)
	cfg.DeviceIDs = cleanThrottleDeviceIDs(cfg.DeviceIDs)
	if cfg.DeviceScope == proxy.ThrottleDeviceSelected && len(cfg.DeviceIDs) == 0 {
		return -1, i18n.TActive(i18n.KeyCoreThPickDevice)
	}
	for i := range cfg.Profiles {
		cfg.Profiles[i].DeviceScope = normalizeThrottleDeviceScopeValue(cfg.Profiles[i].DeviceScope, true)
		cfg.Profiles[i].DeviceIDs = cleanThrottleDeviceIDs(cfg.Profiles[i].DeviceIDs)
		if cfg.Profiles[i].DeviceScope == proxy.ThrottleDeviceSelected && len(cfg.Profiles[i].DeviceIDs) == 0 {
			return i, i18n.TActive(i18n.KeyCoreThPickDevice)
		}
	}
	return -1, ""
}

// normalizeThrottleDeviceScopeValue 归一单处设备范围取值。
// perProfile 时多认一个「跟随全局」；其它未知值一律归零。
func normalizeThrottleDeviceScopeValue(v string, perProfile bool) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == proxy.ThrottleDeviceAll || v == proxy.ThrottleDeviceSelected {
		return v
	}
	if perProfile && v == proxy.ThrottleDeviceInherit {
		return v
	}
	return ""
}

// cleanThrottleDeviceIDs 去掉空白项与重复项（保持原顺序）；清空后返回 nil，
// 让 omitempty 把它落成「没有这个字段」。
func cleanThrottleDeviceIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// throttleDeviceScopeMsg 拼设备范围的错误文案：全局问题直接给原因，规则问题带下标。
func throttleDeviceScopeMsg(idx int, msg string) string {
	if idx < 0 {
		return msg
	}
	return i18n.TActive(i18n.KeyCoreErrThrottleRuleInvalid, "n", idx+1, "msg", msg)
}
