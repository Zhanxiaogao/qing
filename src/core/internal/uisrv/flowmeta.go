package uisrv

// 会话元数据接口：高亮 / 备注。
//
// 端点（都是**批量**写）：
//
// POST /api/flows/highlight body: {"ids":[...],"value":"red"} value 空串 = 取消高亮
// POST /api/flows/remark body: {"ids":[...],"value":"备注内容"} value 空串 = 清除备注
//
// 快捷键（Control+1..5 / - / 0）也作用于当前多选。单条接口会让前端在多选场景下
// 连发 N 个请求，既慢又可能出现"改了一半"的中间态。
//
// 两者都经 csrfGuard（写操作必须 Content-Type: application/json），
// 并且**先校验后落库**：非法高亮值直接 400 拒绝，不写进内存 ——
// 详见 proxy/flowmeta.go 里"为什么不能让不认识的值落库"的说明。

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// flowMetaReq 是两个端点共用的请求体。IDs 为待修改的会话 id 列表。
type flowMetaReq struct {
	IDs   []string `json:"ids"`
	Value string   `json:"value"`
}

// remarkMaxRunes 是备注长度上限。
//
// 按**字符数**（rune）而不是字节数：中文用户按"多少字"理解更自然，
// 若按字节算，同样 2000 的额度中文只能写 ~666 字，容易被当成 bug。
const remarkMaxRunes = 2000

// handleFlowHighlight 批量设置/取消会话高亮。
//
// 非法取值返回 400 而不是"静默忽略"：界面上的高亮取值来自固定列表，
// 出现非法值只可能是第三方直接调接口或前端与内核版本不一致 —— 这两种情况
// 都必须让调用方看见，否则用户会看到"设置成功但列表没颜色"。
func (a *Server) handleFlowHighlight(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	var in flowMetaReq
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return // decodeJSONBody 内部已经写好响应
	}
	if err := proxy.ValidateHighlight(in.Value); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	hl := in.Value
	n := a.srv.PatchFlows(in.IDs, proxy.FlowMetaPatch{Highlight: &hl})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": n, "value": hl})
}

// handleFlowRead 批量设置/取消「已阅」。
//
// 与高亮 / 备注的区别：这个开关**是二值的**，所以请求体用 {"ids":[...],"value":true|false}，
// 而不是像备注那样用字符串长度表达。语义上「取消已阅」必须是显式动作 ——
// 用空串表达会把「没传」和「设为未读」混在一起。
func (a *Server) handleFlowRead(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	var in struct {
		IDs   []string `json:"ids"`
		Value *bool    `json:"value"`
	}
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return // decodeJSONBody 内部已经写好响应
	}
	if in.Value == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreMetaMissingValue)})
		return
	}
	v := *in.Value
	n := a.srv.PatchFlows(in.IDs, proxy.FlowMetaPatch{Read: &v})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": n, "read": v})
}

// handleAutoHighlight 读写「自动高亮规则」。
//
// 与 /api/interceptors 同一套契约：GET 返回配置；PUT 保存前**整包校验**，
// 非法值 400 且不落盘（存进去的必须是能生效的）。
//
// 为什么 GET 要把可选值一起下发：「点击添加值」需要知道四类各自有哪些可选项。
// 写死在前端迟早与后端不匹配（类型标签由后端 typeMatchers 定义），让内核当唯一真源。
func (a *Server) handleAutoHighlight(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, 200, map[string]interface{}{
			"config":     a.srv.AutoHLConfig(),
			"typeLabels": proxy.AutoHLTypeLabels(),
			"itcLabels":  proxy.AutoHLInterceptorLabels(),
			"colors":     proxy.AutoHLColors(),
		})
	case http.MethodPut:
		var in struct {
			Config *proxy.AutoHLConfig `json:"config"`
		}
		if !decodeJSONBody(w, r, 1<<20, &in) {
			return
		}
		if in.Config == nil {
			writeJSON(w, 400, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreMetaMissingConfig)})
			return
		}
		if err := a.srv.SetAutoHLConfig(in.Config); err != nil {
			writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "config": a.srv.AutoHLConfig()})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreMetaGetPutOnly)})
	}
}

// handleFlowRemark 批量写入/清除会话备注。
//
// 所以这里**不**做"空值拒绝"——那会与"取消备注"的需求直接冲突。
func (a *Server) handleFlowRemark(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrPostOnly)})
		return
	}
	var in flowMetaReq
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return
	}
	// 首尾空白去掉：备注框里手滑敲的空格没有意义，留着还会让"备注"搜索看起来命中得很怪。
	v := strings.TrimSpace(in.Value)
	if utf8.RuneCountInString(v) > remarkMaxRunes {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":    false,
			"error": a.tReq(r, i18n.KeyCoreMetaRemarkTooLong, "max", remarkMaxRunes),
		})
		return
	}
	n := a.srv.PatchFlows(in.IDs, proxy.FlowMetaPatch{Remark: &v})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": n, "value": v})
}
