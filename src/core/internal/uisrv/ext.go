package uisrv

// 扩展拦截器（镜像 / 脚本）的配置 API 。
//
// 端点：
//
// GET /api/interceptors 取 {config, rules}
// PUT /api/interceptors 保存（config / rules 各自**局部更新**，见下）
//
// 为什么配置与规则合在一个端点、一个文件：
// 与重写（/api/rules + /api/rewrite/config 分开）不同 —— 这两类规则和它们的
// 总开关/文件夹是**同时被用户编辑**的（界面上就是同一张表 + 同一个总开关），
// 分开反而会出现「切了总开关，列表还是旧的」这类中间态。合并后只有一次往返。
//
// 局部更新契约（与 /api/proxy/config、/api/rewrite/config 一致）：
// 只有请求里**真的带了**某个键才覆盖它。这样界面只想切总开关时
// 不必先把整个规则数组回传（既费流量，又容易用旧快照覆盖掉别人刚改的规则）。

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// interceptorsPayload 是 /api/interceptors 的请求与响应体。
type interceptorsPayload struct {
	Config *proxy.ExtConfig `json:"config,omitempty"`
	Rules  []*proxy.ExtRule `json:"rules,omitempty"`
}

func (a *Server) handleInterceptors(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cfg := a.srv.ExtConfig()
		if cfg == nil {
			cfg = &proxy.ExtConfig{}
		}
		rules := a.srv.ExtRules()
		if rules == nil {
			rules = []*proxy.ExtRule{}
		}
		writeJSON(w, 200, interceptorsPayload{Config: cfg, Rules: rules})

	case http.MethodPut, http.MethodPost:
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
			return
		}
		var in interceptorsPayload
		if err := json.Unmarshal(raw, &in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		var present map[string]json.RawMessage
		_ = json.Unmarshal(raw, &present)
		_, hasCfg := present["config"]
		_, hasRules := present["rules"]

		broadcastMirror := false
		broadcastScript := false
		if hasCfg {
			cur := a.srv.ExtConfig()
			next := &proxy.ExtConfig{
				MirrorEnabled: cur.MirrorEnabled,
				ScriptEnabled: cur.ScriptEnabled,
				MirrorFolders: cur.MirrorFolders,
				ScriptFolders: cur.ScriptFolders,
				ScriptEnv:     cur.ScriptEnv,
			}
			// config 内部同样按「带了才覆盖」处理。
			//
			// ⚠ 必须从**原始请求体**里取键是否存在，绝不能 `json.Marshal(in.Config)` 再反查 ——
			// ExtConfig 没有 omitempty，序列化后 4 个键**永远都在**，
			// 于是「没提交的字段」会被自己的零值覆盖：切一下总开关就把文件夹清空了。
			// （这正是 TestInterceptors_ConfigPartialUpdatePreservesFolders 抓到的 bug。）
			var cfgPresent map[string]json.RawMessage
			if rawCfg, ok := present["config"]; ok {
				_ = json.Unmarshal(rawCfg, &cfgPresent)
			}
			if _, ok := cfgPresent["mirrorEnabled"]; ok {
				next.MirrorEnabled = in.Config.MirrorEnabled
				broadcastMirror = true
			}
			if _, ok := cfgPresent["scriptEnabled"]; ok {
				next.ScriptEnabled = in.Config.ScriptEnabled
				broadcastScript = true
			}
			if _, ok := cfgPresent["mirrorFolders"]; ok {
				next.MirrorFolders = in.Config.MirrorFolders
				broadcastMirror = true
			}
			if _, ok := cfgPresent["scriptFolders"]; ok {
				next.ScriptFolders = in.Config.ScriptFolders
				broadcastScript = true
			}
			// ：脚本环境（python / node 路径）。
			// 与上面同理按「带了才覆盖」——不然只改总开关就会把用户填的路径清空。
			if _, ok := cfgPresent["scriptEnv"]; ok {
				next.ScriptEnv = in.Config.ScriptEnv
				broadcastScript = true
			}
			a.srv.SetExtConfig(next)
		}

		if hasRules {
			rules := in.Rules
			if rules == nil {
				rules = []*proxy.ExtRule{}
			}
			if err := validateExtRules(rules); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			a.srv.SetExtRules(rules)
			broadcastMirror = true
			broadcastScript = true
		}
		if broadcastMirror {
			a.broadcastConfigChanged("mirror")
		}
		if broadcastScript {
			a.broadcastConfigChanged("script")
		}

		writeJSON(w, 200, map[string]interface{}{
			"status": "ok",
			"config": a.srv.ExtConfig(),
			"rules":  a.srv.ExtRules(),
		})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// validateExtRules 保存前的整包校验。
//
// 与 A9 过滤表达式同一条思路 —— **fail closed，所以必须在写入前拒绝**：
// 非法表达式在匹配阶段只会「永不命中」，用户看到的现象是「规则配了却不生效」，
// 而列表里看不出任何异常。所以宁可 400 也不让脏数据落盘。
//
// 每条规则的三项必填（缺一即拒绝）：
// - Filter：匹配表达式。这里**没有**旧字段可回退（全新功能），
// 空表达式的规则等于「不知道匹配谁」，直接拒绝比让它静默失效好；
// - mirror → Target：形如 http(s)://host[:port]；
// - script → Script：脚本文件路径（是否存在**不在这里检查** ——
// 用户可能先配好规则、再把脚本拷过来；执行时找不到会在 Notes 里明确报出来）。
func validateExtRules(rules []*proxy.ExtRule) error {
	for i, r := range rules {
		if r == nil {
			return errf("%s", i18n.TActive(i18n.KeyCoreExtRuleEmpty, "n", i+1))
		}
		switch r.Kind {
		case proxy.ExtKindMirror, proxy.ExtKindScript:
		default:
			return errf("%s", i18n.TActive(i18n.KeyCoreExtBadKind, "n", i+1, "kind", r.Kind))
		}
		if strings.TrimSpace(r.Filter) == "" && strings.TrimSpace(r.URL) == "" {
			// （脚本新建）：脚本编辑器允许「先建草稿、再填 URL」——
			// 空匹配的脚本规则只在**停用**时放行（extRuleMatches 对空匹配恒返回 false，
			// 永不参与匹配），启用时必须给条件。镜像仍然强制要求匹配条件。
			if !(r.Kind == proxy.ExtKindScript && !r.Enabled) {
				return errf("%s", i18n.TActive(i18n.KeyCoreExtNoMatch, "n", i+1))
			}
		}
		if strings.TrimSpace(r.Filter) != "" {
			if err := proxy.ValidateFlowFilter(r.Filter); err != nil {
				return errf("%s", i18n.TActive(i18n.KeyCoreExtBadCond, "n", i+1, "err", err))
			}
		}
		// ：新增的「方法 + URL 通配」匹配。URL 为空时上面已保证表达式存在，
		// 这里只做长度/方法枚举的防呆，通配本身在匹配阶段按字面处理，不会解析失败。
		if u := strings.TrimSpace(r.URL); u != "" {
			if len(u) > 2048 {
				return errf("%s", i18n.TActive(i18n.KeyCoreExtUrlTooLong, "n", i+1))
			}
			if strings.ContainsAny(u, "\r\n\t") {
				return errf("%s", i18n.TActive(i18n.KeyCoreExtUrlBadCtrl, "n", i+1))
			}
			switch strings.ToUpper(strings.TrimSpace(r.Method)) {
			case "", "ANY", "*", "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "CONNECT", "TRACE":
			default:
				return errf("%s", i18n.TActive(i18n.KeyCoreExtBadMethod, "n", i+1, "method", r.Method))
			}
		}
		if r.Kind == proxy.ExtKindMirror {
			t := strings.TrimSpace(r.Target)
			if t == "" {
				return errf("%s", i18n.TActive(i18n.KeyCoreExtMirrorNoTarget, "n", i+1))
			}
			u, err := url.Parse(t)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				return errf("%s", i18n.TActive(i18n.KeyCoreExtMirrorBadTarget, "n", i+1, "target", t))
			}
			// ：镜像的三组改写策略（Host头 / SNI / 证书CN）。
			// 校验放在保存前，理由与上面的「空表达式一律拒绝」一致：
			// 证书CN 目前只有 preserve 能实现（见 proxy/mirror.go 文件头），
			// 若允许 cn=mirror 落盘，用户会得到一个「配了却不生效」的开关。
			if err := proxy.ValidateMirrorStrategy(r.HeaderHost, r.SNI, r.CertCN); err != nil {
				return errf("%s", i18n.TActive(i18n.KeyCoreExtMirrorErr, "n", i+1, "err", err))
			}
		} else {
			if strings.TrimSpace(r.Script) == "" {
				return errf("%s", i18n.TActive(i18n.KeyCoreExtScriptNoFile, "n", i+1))
			}
			switch r.Runtime {
			case "", "auto", "python", "python3", "py", "node", "nodejs":
			default:
				return errf("%s", i18n.TActive(i18n.KeyCoreExtScriptBadRt, "n", i+1, "rt", r.Runtime))
			}
			switch r.Phase {
			case "", "both", "request", "response":
			default:
				return errf("%s", i18n.TActive(i18n.KeyCoreExtScriptBadPhase, "n", i+1, "phase", r.Phase))
			}
		}
	}
	return nil
}

// errf 只是 fmt.Errorf 的短别名，让上面那张校验表读起来更紧凑。
func errf(format string, args ...interface{}) error { return fmt.Errorf(format, args...) }
