package uisrv

// 过滤表达式的校验。
//
// 端点：
//
// POST /api/filter/validate 校验一条表达式，返回 {ok, error}
//
// 为什么需要一个**独立的校验端点**，而不是只靠保存时的 400：
// 过滤表达式是用户手写的领域语言，写错的概率远高于"选错下拉框"。若只在整包保存时
// 才报错，用户点「保存」后看到的是笼统的"规则保存失败"，还得自己猜是哪条规则、
// 错在哪个字符。有了这个端点，编辑框可以在输入/失焦时立刻给出「位置 N：原因」。
//
// 该接口**只读、无副作用**（不落盘、不改任何状态）；用 POST 只是因为表达式可能较长，
// 塞进 query 既容易超长也不便于转义。
//
// 另一处闸门在保存路径上（validateRuleFilters / validateBreakpointFilters）：
// 万一有别的客户端绕过界面直接 PUT，也不会把非法表达式写进磁盘 ——
// 因为非法表达式在运行期是 **fail closed（一律不命中）**，用户看到的现象是
// "规则明明配了却不生效"，这类问题极难自查，必须挡在写入之前。

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// filterExprLimit 是校验接口的请求体上限。正常写法几十字符足够；
// 给到 8KB 是防误粘贴一大段文本时把日志打爆。
const filterExprLimit = 8 << 10

type filterValidateReq struct {
	Filter string `json:"filter"`
}

type filterValidateResp struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// handleFilterValidate 校验一条过滤表达式。
//
// 无论合法与否都返回 200 —— 这是「查询」不是「失败」：
// 前端拿 ok=false 在输入框下画红字，而不是走 catch/网络错误分支。
func (a *Server) handleFilterValidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, filterExprLimit))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var in filterValidateReq
	if err := json.Unmarshal(body, &in); err != nil {
		http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := proxy.ValidateFlowFilter(in.Filter); err != nil {
		writeJSON(w, 200, filterValidateResp{OK: false, Error: err.Error()})
		return
	}
	writeJSON(w, 200, filterValidateResp{OK: true})
}

// validateRuleFilters 保存重写规则前校验每条的 Filter。
// 返回的错误面向用户，带上「第几条 / 规则名」，否则一屏规则里找不到出错的那条。
func validateRuleFilters(rules []*proxy.Rule) error {
	for i, r := range rules {
		if r == nil {
			continue
		}
		if err := proxy.ValidateFlowFilter(r.Filter); err != nil {
			return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreFltRuleCondErr, "n", i+1, "name", ruleDisplayName(r.Name), "err", err))
		}
	}
	return nil
}

// validateBreakpointFilters 保存断点配置前校验每条的 Filter。
func validateBreakpointFilters(items []*proxy.Breakpoint) error {
	for i, b := range items {
		if b == nil {
			continue
		}
		if err := proxy.ValidateFlowFilter(b.Filter); err != nil {
			return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreFltBpCondErr, "n", i+1, "name", ruleDisplayName(b.Name), "err", err))
		}
	}
	return nil
}

func ruleDisplayName(name string) string {
	if name == "" {
		return i18n.TActive(i18n.KeyCoreFltUnnamed)
	}
	return name
}
