package uisrv

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"qing/core/internal/ai"
	"qing/core/internal/proxy"
	"strings"
	"time"
)

// ---- 上下文与工具 ----

// aiBuildContext 把选中的会话映射成喂给模型的文本块。
func (a *Server) aiBuildContext(flowIDs []string, bodyLimit int) string {
	if len(flowIDs) == 0 {
		return ""
	}
	views := make([]ai.SessionView, 0, len(flowIDs))
	for _, id := range flowIDs {
		f := a.srv.FlowByID(id)
		if f == nil {
			continue
		}
		views = append(views, flowToView(f))
	}
	if len(views) == 0 {
		return ""
	}
	return ai.FormatSessions(views, bodyLimit)
}

// aiBuildContextFromRaw 用前端内联送来的 Flow JSON 组装上下文。
// 解析失败/字段为空 ⇒ 返回空串，调用方回落到按 id 查询。
func (a *Server) aiBuildContextFromRaw(raw []byte, bodyLimit int) string {
	var flows []*proxy.Flow
	if err := json.Unmarshal(raw, &flows); err != nil {
		return ""
	}
	views := make([]ai.SessionView, 0, len(flows))
	for _, f := range flows {
		if f == nil {
			continue
		}
		views = append(views, flowToView(f))
	}
	if len(views) == 0 {
		return ""
	}
	return ai.FormatSessions(views, bodyLimit)
}

// aiBuildContextFromRefs 按 FlowRefs 回源取完整会话；后端找不到的条目用前端内联摘要补位。
func (a *Server) aiBuildContextFromRefs(refs []aiFlowRef, rawFallback json.RawMessage, bodyLimit int) string {
	if len(refs) == 0 {
		return ""
	}
	fallback := map[string]*proxy.Flow{}
	if len(rawFallback) > 0 {
		var flows []*proxy.Flow
		if err := json.Unmarshal(rawFallback, &flows); err == nil {
			for _, f := range flows {
				if f != nil && f.ID != "" {
					fallback[f.ID] = f
				}
			}
		}
	}
	views := make([]ai.SessionView, 0, len(refs))
	for _, ref := range refs {
		f := a.resolveAIFlow(ref)
		if f == nil {
			f = fallback[ref.ID]
		}
		if f == nil {
			continue
		}
		views = append(views, a.flowToViewWithBody(f, bodyLimit))
	}
	if len(views) == 0 {
		return ""
	}
	return ai.FormatSessions(views, bodyLimit)
}

// aiActiveSources 提取本轮选中会话的来源批次（去重、忽略收藏虚拟批次）。
// read_other_flows 用它把「其它会话」限定在用户当前打开的来源里。
func aiActiveSources(refs []aiFlowRef) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		batch := strings.TrimSpace(ref.Batch)
		if batch == "" || batch == "fav" || strings.HasPrefix(batch, "fav:") {
			continue
		}
		if seen[batch] {
			continue
		}
		seen[batch] = true
		out = append(out, batch)
	}
	return out
}

// resolveAIFlow 按来源定位一条完整会话。
func (a *Server) resolveAIFlow(ref aiFlowRef) *proxy.Flow {
	if a == nil || strings.TrimSpace(ref.ID) == "" {
		return nil
	}
	if strings.HasPrefix(ref.Batch, "file:") {
		if a.importTabs != nil {
			if f := a.importTabs.Flow(ref.Batch, ref.ID); f != nil {
				return f
			}
		}
	}
	if ref.Batch != "" && ref.Batch != "fav" && !strings.HasPrefix(ref.Batch, "fav:") {
		if a.hist != nil {
			if f, err := a.hist.Flow(ref.Batch, ref.ID); err == nil && f != nil {
				return f
			}
		}
	}
	if ref.Batch == "" && a.srv != nil {
		if f := a.srv.FlowByID(ref.ID); f != nil {
			return f
		}
	}
	// 收藏批次与上面未命中的情况：按 id 兜底（实时 → 文件标签 → 历史逐批）。
	if a.srv != nil {
		if f := a.srv.FlowByID(ref.ID); f != nil {
			return f
		}
	}
	if a.importTabs != nil {
		if f := a.importTabs.FindFlowByID(ref.ID); f != nil {
			return f
		}
	}
	if a.hist != nil {
		if batches, err := a.hist.ListLite(); err == nil {
			for _, b := range batches {
				if b == nil || b.ID == "" {
					continue
				}
				if f, err := a.hist.Flow(b.ID, ref.ID); err == nil && f != nil {
					return f
				}
			}
		}
	}
	return nil
}

// flowToViewWithBody 在 flowToView 基础上补齐内存视图里缺失的正文。
// 选中的常是摘要（没有正文）或落盘会话（正文在文件里），模型却需要可读正文。
func (a *Server) flowToViewWithBody(f *proxy.Flow, bodyLimit int) ai.SessionView {
	v := flowToView(f)
	if f == nil {
		return v
	}

	reqCT := strings.TrimSpace(f.ReqContentType)
	if reqCT == "" {
		reqCT = headerValue(f.ReqHeaders, "Content-Type")
	}
	if v.ReqBody == "" {
		var (
			raw []byte
			got bool
		)
		if f.ReqBodyFile != "" {
			path := f.ReqBodyFile
			if !filepath.IsAbs(path) && a.srv != nil {
				if p, ok := a.srv.ReqBodyFilePath(f.ID); ok {
					path = p
				}
			}
			if b, err := os.ReadFile(path); err == nil {
				raw, got = b, true
				if enc := headerValue(f.ReqHeaders, "Content-Encoding"); strings.TrimSpace(enc) != "" {
					if dec, _, _ := decodeRawBody(raw, enc); dec != nil {
						raw = dec
					}
				}
			}
		}
		if !got {
			if b, _, ok := requestRawBytes(f); ok {
				raw, got = b, true
				if enc := headerValue(f.ReqHeaders, "Content-Encoding"); strings.TrimSpace(enc) != "" {
					if dec, _, _ := decodeRawBody(raw, enc); dec != nil {
						raw = dec
					}
				}
			}
		}
		if got {
			if isTextual(raw, reqCT) {
				v.ReqBody = string(raw)
			} else {
				v.ReqBody = fmt.Sprintf("[二进制请求体, %d 字节, %s]", len(raw), reqCT)
			}
		}
	}

	respCT := strings.TrimSpace(f.RespContentType)
	if respCT == "" {
		respCT = headerValue(f.RespHeaders, "Content-Type")
	}
	if v.RespBody == "" || f.RespBodyFile != "" {
		var (
			raw []byte
			got bool
		)
		if f.RespBodyFile != "" {
			path := f.RespBodyFile
			if !filepath.IsAbs(path) && a.srv != nil {
				if p, ok := a.srv.BodyFilePath(f.ID); ok {
					path = p
				}
			}
			if b, status, _ := decodeSpooledBody(path, headerValue(f.RespHeaders, "Content-Encoding")); status == http.StatusOK {
				raw, got = b, true
			}
		}
		if !got {
			if f.RespBodyBase64 != "" {
				if b, err := base64.StdEncoding.DecodeString(f.RespBodyBase64); err == nil {
					raw, got = b, true
				}
			} else if f.RespBody != "" {
				raw, got = []byte(f.RespBody), true
			}
		}
		if got {
			if isTextual(raw, respCT) {
				v.RespBody = string(raw)
			} else {
				v.RespBody = fmt.Sprintf("[二进制响应体, %d 字节, %s]", len(raw), respCT)
			}
		}
	}
	return v
}

func flowToView(f *proxy.Flow) ai.SessionView {
	v := ai.SessionView{
		ID:         f.ID,
		Method:     f.Method,
		URL:        f.URL,
		StatusCode: f.StatusCode,
		StatusText: f.StatusText,
		Protocol:   f.Protocol,
		ReqSize:    f.ReqSize,
		RespSize:   f.RespSize,
		DurationMs: f.DurationMs,
		ReqBody:    f.ReqBody,
		RespBody:   f.RespBody,
		Err:        f.Error,
	}
	if !f.Time.IsZero() {
		v.StartTime = f.Time.Format("2006-01-02 15:04:05")
	}
	if len(f.Notes) > 0 {
		v.Note = strings.Join(f.Notes, "; ")
	}
	for _, h := range f.ReqHeaders {
		v.ReqHeaders = append(v.ReqHeaders, ai.HeaderKV{Name: h[0], Value: h[1]})
	}
	for _, h := range f.RespHeaders {
		v.RespHeaders = append(v.RespHeaders, ai.HeaderKV{Name: h[0], Value: h[1]})
	}
	return v
}

// aiRegistry 组装本对话可用的工具集。
// sourceSets 用变参承接「本轮来源」；其它调用方（MCP/子智能体）不传也能照旧工作。
func (a *Server) aiRegistry(workDir string, prof ai.Profile, key string, cfg ai.PublicConfig, emit func(ai.Event), sourceSets ...[]string) *ai.Registry {
	var activeSources []string
	if len(sourceSets) > 0 {
		activeSources = sourceSets[0]
	}
	reg := ai.NewRegistry()
	// 只读文件工具（P1）
	for _, t := range ai.FsTools(workDir) {
		reg.Add(t)
	}
	// 写文件 + 命令（P2；Mutating ⇒ 受权限档与审批约束；禁止直接改写运行时数据目录）
	var blockedDirs []string
	if a.configPath != "" {
		blockedDirs = []string{filepath.Dir(a.configPath)}
	}
	for _, t := range ai.WriteToolsWithGuard(workDir, blockedDirs) {
		reg.Add(t)
	}
	for _, t := range ai.ShellTools(workDir) {
		reg.Add(t)
	}
	// 联网（P2；只读）
	searchKey, _ := a.aiStore.ResolveSearchKey()
	for _, t := range ai.WebTools(cfg.SearchURL, cfg.SearchProvider, searchKey) {
		reg.Add(t)
	}
	// qing 内部能力
	reg.Add(a.aiToolReadOtherFlows(activeSources))
	// 会话读取（与 MCP 共用同一份定义，避免两套 schema 漂移）
	reg.Add(a.aiToolListFlows())
	reg.Add(a.aiToolGetStats())
	reg.Add(a.aiToolGetRaw())
	reg.Add(a.aiToolGetFlow(a.mcpBodyStore()))
	reg.Add(a.aiToolGetAppConfig())
	reg.Add(a.aiToolRewriteRules())
	reg.Add(a.aiToolReplay())
	reg.Add(a.aiToolBreakpoints())
	reg.Add(a.aiToolGateway())
	// ：AI 独立功能（限速 / 镜像 / 脚本 CRUD + SSL 代理 + 设备与调试会话）
	reg.Add(a.aiToolThrottle())
	reg.Add(a.aiToolExtRule(proxy.AIFeatureMirror))
	reg.Add(a.aiToolExtRule(proxy.AIFeatureScript))
	reg.Add(a.aiToolSSLProxying())
	reg.Add(a.aiToolListDevices())
	reg.Add(a.aiToolBeginSession())
	reg.Add(a.aiToolEndSession())
	// P3：导出 / 抓包控制 / 计划模式 / 子智能体
	reg.Add(a.aiToolExportHAR(workDir))
	reg.Add(a.aiToolCapture())
	reg.Add(a.aiToolPlan(emit))
	reg.Add(a.aiToolSpawnAgent(a.aiClient, prof, key, workDir, cfg))
	return reg
}

// aiToolReadOtherFlows 让模型检索选中之外的其它会话（只读）。
//
// sourceSets 是本轮选中的来源批次；未显式传 source 时优先在这些来源里检索，
// 避免模型在历史批次场景下误读实时列表。
func (a *Server) aiToolReadOtherFlows(sourceSets ...[]string) ai.Tool {
	var activeSources []string
	if len(sourceSets) > 0 {
		activeSources = sourceSets[0]
	}
	return ai.Tool{
		Name:        "read_other_flows",
		Description: "检索当前抓包列表里的其它会话（不只用户选中的那几条）。参数 query 可选（按 URL/方法/状态码子串过滤），limit 默认 50，source 可选（批次 id / file:... / live；不填则优先本轮来源）。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query":  map[string]any{"type": "string", "description": "过滤关键字（URL 子串，可选）"},
				"limit":  map[string]any{"type": "integer", "description": "最多返回条数（默认 50）"},
				"source": map[string]any{"type": "string", "description": "来源：批次 id / file:... / live（可选）"},
			},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Query  string `json:"query"`
				Limit  int    `json:"limit"`
				Source string `json:"source"`
			}
			_ = json.Unmarshal(args, &in)
			if in.Limit <= 0 {
				in.Limit = 50
			}
			q := strings.ToLower(strings.TrimSpace(in.Query))
			all := a.aiCollectSourceFlows(in.Source, activeSources)
			var b strings.Builder
			n := 0
			for i := len(all) - 1; i >= 0 && n < in.Limit; i-- {
				f := all[i]
				if f == nil {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(f.URL), q) {
					continue
				}
				fmt.Fprintf(&b, "%s %s -> %d (%s, %dms)\n", f.Method, f.URL, f.StatusCode, f.Protocol, f.DurationMs)
				n++
			}
			if n == 0 {
				return "（没有匹配的会话）", nil
			}
			return fmt.Sprintf("共 %d 条（最多显示 %d）：\n%s", n, in.Limit, b.String()), nil
		},
	}
}

// aiCollectSourceFlows 按显式 source 取会话；未指定时优先本轮来源，仍为空才回落到实时列表。
func (a *Server) aiCollectSourceFlows(source string, activeSources []string) []*proxy.Flow {
	if src := strings.TrimSpace(source); src != "" {
		return a.aiFlowsFromSource(src)
	}
	out := make([]*proxy.Flow, 0, 64)
	for _, src := range activeSources {
		out = append(out, a.aiFlowsFromSource(src)...)
	}
	if len(out) == 0 && a.srv != nil {
		out = a.srv.Flows()
	}
	return out
}

func (a *Server) aiFlowsFromSource(src string) []*proxy.Flow {
	switch {
	case src == "live":
		if a.srv != nil {
			return a.srv.Flows()
		}
	case strings.HasPrefix(src, "file:"):
		if a.importTabs != nil {
			if t := a.importTabs.Get(src); t != nil {
				return t.Flows
			}
		}
	case a.hist != nil:
		if b, err := a.hist.Batch(src); err == nil && b != nil {
			return b.Flows
		}
	}
	return nil
}

// aiToolRewriteRules 让模型增删改 qing 的重写规则（list 只读免审批，其余动作受权限档约束）。
func (a *Server) aiToolRewriteRules() ai.Tool {
	return ai.Tool{
		Name: "rewrite_rules_crud",
		Description: "读取/新增/修改/删除 qing 的重写规则，或切换重写总开关。action=list|add|update|delete|setEnabled。" +
			"list 返回 {enabled, folders, rules}；add 缺省 enabled=true，update 仅需传要改的字段（局部合并）。" +
			"独立模式（功能已勾选）下必须用 device 指定设备。" +
			"规则示例（单目标）：{\"name\":\"加头\",\"kind\":\"response\",\"urlPattern\":\"*api.example.com*\",\"target\":\"header\",\"headerName\":\"X-Test\",\"op\":\"set\",\"value\":\"1\"}；" +
			"新版 type 示例（redirect / replaceRequest / replaceResponse / modifyRequest / modifyResponse）：" +
			"{\"name\":\"替换响应体\",\"type\":\"replaceResponse\",\"urlPattern\":\"*api.example.com/v1*\",\"statusValue\":\"200\",\"bodyValue\":\"{\\\"ok\\\":true}\"}；" +
			"修改类 mods 字段项结构：{\"scope\":\"query|header|body\",\"action\":\"set|replace|remove|jsonSet|jsonRemove|textReplace\",\"key\":\"字段名或JSON路径\",\"value\":\"值\",\"valueType\":\"string|number|boolean|null|json\",\"createMissing\":true,\"pattern\":\"匹配串\",\"replace\":\"替换串\",\"regex\":false,\"caseSensitive\":false,\"enabled\":true}。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action":  map[string]any{"type": "string", "description": "list | add | update | delete | setEnabled", "enum": []string{"list", "add", "update", "delete", "setEnabled"}},
				"device":  map[string]any{"type": "string", "description": "设备（IP / MAC / 别名）；独立模式下必填"},
				"rule":    map[string]any{"type": "object", "description": "规则对象（add/update 时提供）"},
				"id":      map[string]any{"type": "string", "description": "规则 id（update/delete 时提供）"},
				"enabled": map[string]any{"type": "boolean", "description": "总开关（setEnabled 时提供）"},
			},
			"required": []string{"action"},
		},
		MutatingFromArgs: crudMutatingFromArgs,
		Scope:            func(args json.RawMessage) string { return "rewrite_rules" },
		Preview: func(args json.RawMessage) string {
			var in struct {
				Action  string          `json:"action"`
				ID      string          `json:"id"`
				Enabled *bool           `json:"enabled"`
				Rule    json.RawMessage `json:"rule"`
			}
			_ = json.Unmarshal(args, &in)
			switch in.Action {
			case "list":
				return "读取重写规则（不修改）"
			case "setEnabled":
				if in.Enabled != nil {
					return fmt.Sprintf("重写总开关 -> %v", *in.Enabled)
				}
			}
			return fmt.Sprintf("重写规则 %s id=%s\n%s", in.Action, in.ID, string(in.Rule))
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			if txt, handled, err := a.aiCRUD(proxy.AIFeatureRewrite, args); handled {
				return txt, err
			}
			var in struct {
				Action  string          `json:"action"`
				Rule    json.RawMessage `json:"rule"`
				ID      string          `json:"id"`
				Enabled *bool           `json:"enabled"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			rules := a.srv.Rules()
			if rules == nil {
				rules = []*proxy.Rule{}
			}
			switch in.Action {
			case "list":
				cfg := a.srv.RewriteConfig()
				if cfg == nil {
					cfg = &proxy.RewriteConfig{Enabled: true}
				}
				folders := cfg.Folders
				if folders == nil {
					folders = []string{}
				}
				data, _ := json.Marshal(map[string]any{
					"enabled": cfg.Enabled,
					"folders": folders,
					"rules":   rules,
				})
				return string(data), nil
			case "setEnabled":
				if in.Enabled == nil {
					return "", fmt.Errorf("setEnabled 需要 enabled")
				}
				cur := a.srv.RewriteConfig()
				if cur == nil {
					cur = &proxy.RewriteConfig{}
				}
				folders := cur.Folders
				if folders == nil {
					folders = []string{}
				}
				a.srv.SetRewriteConfig(&proxy.RewriteConfig{
					Enabled: *in.Enabled,
					Folders: folders,
				})
				a.broadcastConfigChanged("rewrite")
				return fmt.Sprintf("重写总开关已设为 %v", *in.Enabled), nil
			case "add":
				var rl proxy.Rule
				if len(in.Rule) == 0 {
					return "", fmt.Errorf("add 需要 rule")
				}
				if err := json.Unmarshal(in.Rule, &rl); err != nil {
					return "", err
				}
				if !jsonHasKey(in.Rule, "enabled") {
					rl.Enabled = true
				}
				normalizeAIRewriteRule(&rl, in.Rule)
				if rl.ID == "" {
					rl.ID = fmt.Sprintf("ai-%d", time.Now().UnixNano())
				}
				next := append(append([]*proxy.Rule{}, rules...), &rl)
				if err := validateRuleFilters(next); err != nil {
					return "", err
				}
				if err := a.srv.SetRulesE(next); err != nil {
					return "", err
				}
				a.srv.RecordAIChange(proxy.AIFeatureRewrite, rl.ID, "add", nil)
				a.broadcastConfigChanged("rewrite")
				return "已新增规则 " + rl.ID, nil
			case "update":
				if in.ID == "" {
					return "", fmt.Errorf("update 需要 id")
				}
				if len(in.Rule) == 0 {
					return "", fmt.Errorf("update 需要 rule")
				}
				next := append([]*proxy.Rule{}, rules...)
				idx := -1
				var before any
				for i := range next {
					if next[i].ID == in.ID {
						cp := *next[i]
						before = &cp
						idx = i
						break
					}
				}
				if idx < 0 {
					return "", fmt.Errorf("未找到规则 %s", in.ID)
				}
				var rl proxy.Rule
				if err := mergeJSON(next[idx], in.Rule, &rl); err != nil {
					return "", err
				}
				rl.ID = in.ID
				normalizeAIRewriteRule(&rl, in.Rule)
				next[idx] = &rl
				if err := validateRuleFilters(next); err != nil {
					return "", err
				}
				if err := a.srv.SetRulesE(next); err != nil {
					return "", err
				}
				a.srv.RecordAIChange(proxy.AIFeatureRewrite, in.ID, "update", before)
				a.broadcastConfigChanged("rewrite")
				return "已更新规则 " + in.ID, nil
			case "delete":
				if in.ID == "" {
					return "", fmt.Errorf("delete 需要 id")
				}
				next := make([]*proxy.Rule, 0, len(rules))
				found := false
				var before any
				for _, rr := range rules {
					if rr.ID == in.ID {
						cp := *rr
						before = &cp
						found = true
						continue
					}
					next = append(next, rr)
				}
				if !found {
					return "", fmt.Errorf("未找到规则 %s", in.ID)
				}
				if err := a.srv.SetRulesE(next); err != nil {
					return "", err
				}
				a.srv.RecordAIChange(proxy.AIFeatureRewrite, in.ID, "delete", before)
				a.broadcastConfigChanged("rewrite")
				return "已删除规则 " + in.ID, nil
			default:
				return "", fmt.Errorf("未知 action: %s", in.Action)
			}
		},
	}
}

// crudMutatingFromArgs 统一规则 CRUD 工具的权限判定：仅 list 为只读，其余动作均会改状态。
func crudMutatingFromArgs(args json.RawMessage) bool {
	var in struct {
		Action string `json:"action"`
	}
	_ = json.Unmarshal(args, &in)
	return in.Action != "list"
}

// normalizeAIRewriteRule 补齐 AI 构造重写规则时常见缺省开关，避免规则落盘却静默不生效。
func normalizeAIRewriteRule(r *proxy.Rule, raw json.RawMessage) {
	if r == nil {
		return
	}
	if r.Kind == "" {
		switch r.Type {
		case "replaceResponse", "modifyResponse":
			r.Kind = "response"
		case "replaceRequest", "modifyRequest", "redirect":
			r.Kind = "request"
		}
	}
	if strings.ContainsAny(r.URLPattern, "*?") && r.WildcardEnabled == nil && !jsonHasKey(raw, "wildcardEnabled") {
		on := true
		r.WildcardEnabled = &on
	}
	if r.Type == "replaceResponse" || r.Type == "replaceRequest" {
		statusHasVal := r.StatusValue != "" || jsonHasKey(raw, "statusValue")
		if r.Type == "replaceRequest" {
			statusHasVal = statusHasVal || r.ReqMethod != "" || r.ReqPath != "" || jsonHasKey(raw, "reqMethod") || jsonHasKey(raw, "reqPath")
		}
		if statusHasVal && r.StatusOn == nil && !jsonHasKey(raw, "statusOn") {
			on := true
			r.StatusOn = &on
		}
		if (r.HeadersValue != "" || jsonHasKey(raw, "headersValue")) && r.HeadersOn == nil && !jsonHasKey(raw, "headersOn") {
			on := true
			r.HeadersOn = &on
		}
		if (r.BodyValue != "" || jsonHasKey(raw, "bodyValue")) && r.BodyOn == nil && !jsonHasKey(raw, "bodyOn") {
			on := true
			r.BodyOn = &on
		}
	}
}
