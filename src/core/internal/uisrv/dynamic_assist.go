package uisrv

// 重写规则「变量助手」只读接口。
//
// 端点：
// - POST /api/rewrite/dynamic/inspect ：同源解析原始请求样本（或指定抓包 flowId）、按目标值反查变量路径并实时试算模板。
// - GET  /api/rewrite/dynamic/recent  ：返回最近抓包列表摘要，优先列出命中当前规则 URL/方法的请求（最多 20 条）。

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

const dynamicAssistBodyLimit = 2 << 20 // 2MB，足够覆盖绝大多数抓包请求样本

type dynamicInspectReq struct {
	FlowID      string      `json:"flowId,omitempty"`
	Raw         string      `json:"raw,omitempty"`
	Scope       string      `json:"scope,omitempty"`
	Method      string      `json:"method,omitempty"`
	URL         string      `json:"url,omitempty"`
	Headers     [][2]string `json:"headers,omitempty"`
	ContentType string      `json:"contentType,omitempty"`
	Target      string      `json:"target,omitempty"`
	Expr        string      `json:"expr,omitempty"`
	Template    string      `json:"template,omitempty"`
}

type dynamicRecentFlowItem struct {
	ID          string `json:"id"`
	Method      string `json:"method"`
	URL         string `json:"url"`
	Path        string `json:"path"`
	StatusCode  int    `json:"statusCode"`
	ContentType string `json:"contentType,omitempty"`
	ReqSize     int    `json:"reqSize"`
	Matched     bool   `json:"matched"`
}

type dynamicRecentResp struct {
	OK    bool                    `json:"ok"`
	Items []dynamicRecentFlowItem `json:"items"`
	Total int                     `json:"total"`
}

func (a *Server) handleDynamicInspect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, dynamicAssistBodyLimit))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var in dynamicInspectReq
	if err := json.Unmarshal(body, &in); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}

	var flow *proxy.Flow
	if fid := strings.TrimSpace(in.FlowID); fid != "" {
		flow = a.srv.FlowByID(fid)
		if flow == nil {
			writeJSON(w, 200, map[string]any{
				"ok":    false,
				"error": a.tReq(r, i18n.KeyCoreErrFlowNotFound),
			})
			return
		}
	}

	sampleIn := proxy.DynamicSampleInput{
		Raw:         in.Raw,
		Scope:       in.Scope,
		Method:      in.Method,
		URL:         in.URL,
		Headers:     in.Headers,
		ContentType: in.ContentType,
	}
	res := proxy.InspectDynamicSample(flow, sampleIn, in.Target, in.Expr, in.Template)
	writeJSON(w, 200, res)
}

func (a *Server) handleDynamicRecent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	ruleURL := strings.TrimSpace(q.Get("url"))
	ruleMethod := strings.TrimSpace(q.Get("method"))
	wildcard := q.Get("wildcard") != "0"
	kw := strings.ToLower(strings.TrimSpace(q.Get("q")))
	limit := 20
	if ls := strings.TrimSpace(q.Get("limit")); ls != "" {
		if n, err := strconv.Atoi(ls); err == nil && n > 0 && n <= 100 {
			limit = n
		}
	}

	flows := a.srv.Flows()
	matched := make([]dynamicRecentFlowItem, 0, limit)
	others := make([]dynamicRecentFlowItem, 0, limit)

	for i := len(flows) - 1; i >= 0; i-- {
		f := flows[i]
		if f == nil {
			continue
		}
		if kw != "" {
			hay := strings.ToLower(f.Method + " " + f.URL + " " + f.Path + " " + f.ReqContentType)
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		isMatch := ruleURL != "" && proxy.MatchFlowForRule(ruleMethod, ruleURL, wildcard, f)
		item := dynamicRecentFlowItem{
			ID:          f.ID,
			Method:      f.Method,
			URL:         f.URL,
			Path:        f.Path,
			StatusCode:  f.StatusCode,
			ContentType: f.ReqContentType,
			ReqSize:     f.ReqSize,
			Matched:     isMatch,
		}
		if isMatch {
			if len(matched) < limit {
				matched = append(matched, item)
			}
		} else if len(others) < limit {
			others = append(others, item)
		}
		if len(matched) >= limit && (ruleURL != "" || len(others) >= limit) {
			break
		}
	}

	items := make([]dynamicRecentFlowItem, 0, limit)
	items = append(items, matched...)
	if len(items) < limit {
		need := limit - len(items)
		if need > len(others) {
			need = len(others)
		}
		items = append(items, others[:need]...)
	}

	writeJSON(w, 200, dynamicRecentResp{
		OK:    true,
		Items: items,
		Total: len(items),
	})
}
