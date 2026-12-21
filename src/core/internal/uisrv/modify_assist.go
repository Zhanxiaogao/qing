package uisrv

// 重写规则「修改助手」只读与试算接口（修改请求 / 修改响应共用）。
//
// 端点：
// - POST /api/rewrite/modify/inspect ：解析抓包记录（flowId）或粘贴报文，返回 Query/Headers/Body 与 JSON 字段树。
// - POST /api/rewrite/modify/preview ：使用 Go 内核同源修改引擎逐条试算 mods，返回修改前后快照与每条命中明细。
// - GET  /api/rewrite/modify/recent  ：返回最近抓包列表摘要（复用 handleDynamicRecent）。

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

const modifyAssistBodyLimit = 2 << 20 // 2MB

type modifyInspectReq struct {
	FlowID  string `json:"flowId,omitempty"`
	Side    string `json:"side,omitempty"` // request | response
	Raw     string `json:"raw,omitempty"`
	RawType string `json:"rawType,omitempty"` // auto | http | json | query | headers | text
}

type modifyPreviewReq struct {
	FlowID  string           `json:"flowId,omitempty"`
	Side    string           `json:"side,omitempty"`
	Raw     string           `json:"raw,omitempty"`
	RawType string           `json:"rawType,omitempty"`
	Mods    []proxy.ModifyOp `json:"mods,omitempty"`
}

func (a *Server) handleModifyInspect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, modifyAssistBodyLimit))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var in modifyInspectReq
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
	res := proxy.InspectModifySample(flow, proxy.ModifySampleInput{
		Side:    in.Side,
		Raw:     in.Raw,
		RawType: in.RawType,
	})
	writeJSON(w, 200, res)
}

func (a *Server) handleModifyPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, modifyAssistBodyLimit))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var in modifyPreviewReq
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
	res := proxy.PreviewModifySample(flow, proxy.ModifySampleInput{
		Side:    in.Side,
		Raw:     in.Raw,
		RawType: in.RawType,
	}, in.Mods)
	writeJSON(w, 200, res)
}
