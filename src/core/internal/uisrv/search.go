package uisrv

// 全量搜索的 HTTP 出口。
//
// 为什么不复用 /api/flows：那个端点为了控体积只下发 Summary（头/体被清空），
// 搜 body / 搜头在它上面恒不命中（旧 keywordHit 就是这么变成死代码的）。
// 搜索必须回到内核内部全量数据取证 ⇒ 单独一个端点，且**只回 id 列表**（体积可控），
// 需要行内容时由前端按 id 走 /api/flow/{id} 或带上 rows=1 让后端回摘要。
//
// 端点：GET /api/flows/search?q=&fields=a,b&op=&cs=&negate=&limit=&budget=&rows=
// q 关键词（原样传给内核，大小写由 cs 决定）
// fields 逗号分隔字段名；空 = all（见 proxy.SearchQuery 的字段清单）
// op contains(默认)/eq/startsWith/endsWith/wildcard/regex
// cs 1/true = 大小写敏感
// negate 1/true = 返回**不匹配**的
// limit 命中上限（<=0 / 非法 → 内核默认 5000）
// budget 时间预算毫秒（<=0 / 非法 → 内核默认 300）
// rows 1/true = 额外返回命中前 ≤200 条的摘要（f.Summary）

import (
	"net/http"
	"strconv"
	"strings"

	"qing/core/internal/proxy"
)

// searchRowsLimit 限制 rows 回给前端的摘要条数：搜索是交互式操作，行数据够「预览/滚动」即可。
const searchRowsLimit = 200

func (a *Server) handleFlowSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	res := a.srv.SearchFlows(proxy.SearchQuery{
		Q:             q.Get("q"),
		Fields:        splitSearchFields(q.Get("fields")),
		Op:            q.Get("op"),
		CaseSensitive: parseBoolParam(q.Get("cs")),
		Deep:          parseBoolParam(q.Get("deep")),
		Negate:        parseBoolParam(q.Get("negate")),
		Limit:         parseIntParam(q.Get("limit")),
		BudgetMs:      parseIntParam(q.Get("budget")),
		// ids= 增量补搜：非空时只判这些 id；空 = 全量（老行为不变）。
		IDs: splitSearchIDs(q.Get("ids")),
	})

	out := map[string]any{
		"ids":         res.IDs,
		"total":       len(res.IDs), // 与 limit 一致：不另算全量命中数（那需要把整库扫穿）
		"scanned":     res.Scanned,
		"fileScanned": res.FileScanned, // 其中读落盘全文才判定的条数
		"truncated":   res.Truncated,
	}
	if parseBoolParam(q.Get("rows")) {
		ids := res.IDs
		if len(ids) > searchRowsLimit {
			ids = ids[:searchRowsLimit]
		}
		out["rows"] = a.srv.SummariesByIDs(ids)
	}
	writeJSON(w, 200, out)
}

// splitSearchIDs 解析 ids=a,b,c。
// 空串 → nil（= 不收窄，走全量扫描的老路径）。
func splitSearchIDs(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// splitSearchFields 解析 fields=a,b,c；空串 → nil（内核按 all 处理）。
func splitSearchFields(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parseBoolParam 宽容解析布尔参数：1/true/yes/on（大小写不敏感）为真。
func parseBoolParam(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// parseIntParam 解析整数；非法/空 → 0（调用方约定 0 = 走内核默认值）。
func parseIntParam(s string) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}
