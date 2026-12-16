package uisrv

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"qing/core/internal/ai"
	"qing/core/internal/mcpsrv"
	"qing/core/internal/proxy"
)

// aiToolListFlows 让模型（内置 AI 与外部 MCP 客户端共用）检索已抓到的会话。
//
// 与既有 read_other_flows 的区别：
// - 支持按 方法/状态码/URL 过滤（read_other_flows 只能按 URL 子串）
// - 明确分页语义与上限，超限时告知总数与缩小办法
// - 始终**不含 body**（要看 body 用 get_flow，避免一次拖爆 token）
func (a *Server) aiToolListFlows() ai.Tool {
	return ai.Tool{
		Name:        "list_flows",
		Description: "检索已抓到的会话列表（不含请求/响应体）。可按 URL / 方法 / 状态码过滤，结果按时间倒序、最多 500 条。要看某条的完整内容请用 get_flow。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "过滤关键字：URL 子串、HTTP 方法（GET/POST…）、或状态码（如 404）。不区分大小写。",
				},
				"limit": map[string]any{
					"type":        "integer",
					"description": "最多返回条数，默认 50，上限 500。",
				},
			},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Query string `json:"query"`
				Limit int    `json:"limit"`
			}
			_ = json.Unmarshal(args, &in)
			// 默认值与上限夹取都在 listFlowsTextFrom 里做（唯一入口），
			// 这里只负责解参数，避免两处各夹一次而漏掉一处。
			return a.listFlowsText(in.Query, in.Limit), nil
		},
	}
}

const (
	// defaultListFlowsLimit 是不传 limit 时的默认条数。
	defaultListFlowsLimit = 50
	// maxListFlowsLimit 是 limit 的硬上限 —— 再大就会把一次工具调用的返回
	// 撑到爆 token（每条约 120 字节，500 条约 60KB，已接近 ToolOutputLimit）。
	maxListFlowsLimit = 500
)

// listFlowsText 是 list_flows 的入口。
func (a *Server) listFlowsText(query string, limit int) string {
	return listFlowsTextFrom(a.srv.Flows(), query, limit)
}

// listFlowCT 给列表行补一个 Content-Type（请求优先、缺失时用响应），
// 让外部 AI 不用先 get_flow 就能看出哪条是表单 / JSON / multipart。
// 没有就返回空串 —— 不占位、不改其余格式。
func listFlowCT(f *proxy.Flow) string {
	ct := reqMIME(f)
	if strings.TrimSpace(ct) == "" {
		ct = respMIME(f)
	}
	ct = strings.TrimSpace(strings.Split(ct, ";")[0])
	if ct == "" {
		return ""
	}
	return " [" + ct + "]"
}

// listFlowsTextFrom 是 list_flows 的纯函数主体。
//
// 为什么把 flows 做成参数而不是在里面调 a.srv.Flows：这样测试能直接喂
// []*proxy.Flow，不必为了造数据给 proxy.Server 加一个只服务测试的导出方法
// （proxy 的 Flow 只能由真实请求产生，publish 是私有的）。
func listFlowsTextFrom(all []*proxy.Flow, query string, limit int) string {
	// 默认值与原值夹取放在这里而不是调用方：否则每个新调用点都要记得夹一次，
	// 漏一个就等于把「上限 500」的承诺作废（实测踩过：limit=9999 原样透传）。
	if limit <= 0 {
		limit = defaultListFlowsLimit
	}
	if limit > maxListFlowsLimit {
		limit = maxListFlowsLimit
	}
	q := strings.ToLower(strings.TrimSpace(query))

	var b strings.Builder
	n := 0
	// 从新到旧（用户/AI 关心的几乎总是最近的）
	for i := len(all) - 1; i >= 0 && n < limit; i-- {
		f := all[i]
		if q != "" && !flowMatches(f, q) {
			continue
		}
		fmt.Fprintf(&b, "%s %s %s -> %d (%s, %dms, %s)%s\n",
			f.ID, strings.ToUpper(f.Method), f.URL, f.StatusCode,
			f.Protocol, f.DurationMs, f.Time.Format("15:04:05"), listFlowCT(f))
		n++
	}

	if n == 0 {
		if q == "" {
			return "（暂无抓到的会话）"
		}
		return fmt.Sprintf("（没有匹配 %q 的会话；可用 query 只传 URL 的一部分，或去掉 query 看全部）", query)
	}

	head := fmt.Sprintf("共 %d 条（本次显示 %d，上限 %d）", len(all), n, limit)
	if len(all) > n {
		head += fmt.Sprintf("；还有更多，请加 query 过滤或提高 limit（上限 %d）", maxListFlowsLimit)
	}
	return head + "：\n" + b.String()
}

// flowMatches 判定一条会话是否命中过滤词。
//
// 过滤词可以同时是「URL 子串」「方法」「状态码」——不要求调用方声明类型，
// 因为 AI 用起来最省事的就是「把看到的东西粘进来」。三者都不命中才算不匹配。
func flowMatches(f *proxy.Flow, q string) bool {
	if strings.Contains(strings.ToLower(f.URL), q) {
		return true
	}
	if strings.ToLower(f.Method) == q {
		return true
	}
	if fmt.Sprintf("%d", f.StatusCode) == q {
		return true
	}
	return false
}

// aiToolGetStats 一次返回抓包全貌（统计/聚合），只读。
//
// 为什么是「多维一次返回」而不是 group_by 分次：AI 排障时通常要同时看
// 落点（域名）、结果（状态码）与代价（耗时/字节），分四次调既慢又费 token。
func (a *Server) aiToolGetStats() ai.Tool {
	return ai.Tool{
		Name:        "get_stats",
		Description: "统计当前抓包会话（一次调用拿全貌）：总数、按域名/状态码/方法分组计数、耗时 p50/p95、请求与响应总字节。支持 query 过滤（URL / 方法 / 状态码子串），不含 body。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "过滤关键字：URL 子串、HTTP 方法（GET/POST…）或状态码（如 404）。不区分大小写。",
				},
				"top": map[string]any{
					"type":        "integer",
					"description": "域名分组显示前 N 个，默认 10，上限 50。",
				},
			},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				Query string `json:"query"`
				Top   int    `json:"top"`
			}
			_ = json.Unmarshal(args, &in)
			return renderFlowStats(a.srv.Flows(), in.Query, in.Top), nil
		},
	}
}

// renderFlowStats 把会话列表聚合成给人/模型看的文本。
func renderFlowStats(flows []*proxy.Flow, query string, top int) string {
	if top <= 0 {
		top = 10
	}
	if top > 50 {
		top = 50
	}
	q := strings.ToLower(strings.TrimSpace(query))
	picked := make([]*proxy.Flow, 0, len(flows))
	for _, f := range flows {
		if f == nil {
			continue
		}
		if q != "" {
			hay := strings.ToLower(f.Method + " " + f.URL + " " + strconv.Itoa(f.StatusCode))
			if !strings.Contains(hay, q) {
				continue
			}
		}
		picked = append(picked, f)
	}
	if len(picked) == 0 {
		return "（没有匹配的会话）"
	}

	domains := map[string]int{}
	methods := map[string]int{}
	status := map[string]int{}
	durations := make([]int64, 0, len(picked))
	var reqBytes, respBytes int64
	for _, f := range picked {
		host := f.Host
		if host == "" {
			if u, err := url.Parse(f.URL); err == nil {
				host = u.Host
			}
		}
		if host == "" {
			host = "(无主机)"
		}
		domains[host]++
		methods[strings.ToUpper(f.Method)]++
		switch {
		case f.StatusCode >= 200 && f.StatusCode < 300:
			status["2xx"]++
		case f.StatusCode >= 300 && f.StatusCode < 400:
			status["3xx"]++
		case f.StatusCode >= 400 && f.StatusCode < 500:
			status["4xx"]++
		case f.StatusCode >= 500:
			status["5xx"]++
		default:
			status["无/进行中"]++
		}
		durations = append(durations, f.DurationMs)
		reqBytes += int64(f.ReqSize)
		respBytes += int64(f.RespSize)
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	pct := func(p float64) int64 {
		if len(durations) == 0 {
			return 0
		}
		i := int(p * float64(len(durations)-1))
		return durations[i]
	}

	type kv struct {
		k string
		n int
	}
	topDomains := make([]kv, 0, len(domains))
	for k, n := range domains {
		topDomains = append(topDomains, kv{k, n})
	}
	sort.Slice(topDomains, func(i, j int) bool {
		if topDomains[i].n != topDomains[j].n {
			return topDomains[i].n > topDomains[j].n
		}
		return topDomains[i].k < topDomains[j].k
	})

	var b strings.Builder
	head := fmt.Sprintf("共 %d 条会话", len(picked))
	if q != "" {
		head += fmt.Sprintf("（过滤：%q）", query)
	}
	b.WriteString(head + "\n")
	fmt.Fprintf(&b, "状态码：2xx %d / 3xx %d / 4xx %d / 5xx %d / 无或进行中 %d\n",
		status["2xx"], status["3xx"], status["4xx"], status["5xx"], status["无/进行中"])
	// 方法按次数降序
	ms := make([]kv, 0, len(methods))
	for k, n := range methods {
		ms = append(ms, kv{k, n})
	}
	sort.Slice(ms, func(i, j int) bool { return ms[i].n > ms[j].n })
	parts := make([]string, 0, len(ms))
	for _, x := range ms {
		parts = append(parts, fmt.Sprintf("%s %d", x.k, x.n))
	}
	fmt.Fprintf(&b, "方法：%s\n", strings.Join(parts, " / "))
	fmt.Fprintf(&b, "耗时：p50 %dms · p95 %dms · 最大 %dms\n", pct(0.5), pct(0.95), durations[len(durations)-1])
	fmt.Fprintf(&b, "字节：请求 %s / 响应 %s\n", humanBytes(reqBytes), humanBytes(respBytes))
	fmt.Fprintf(&b, "域名 Top %d：\n", minInt(top, len(topDomains)))
	for i, x := range topDomains {
		if i >= top {
			break
		}
		fmt.Fprintf(&b, "  %-40s %d\n", x.k, x.n)
	}
	if len(topDomains) > top {
		fmt.Fprintf(&b, "  …（另有 %d 个域名未列出）\n", len(topDomains)-top)
	}
	return b.String()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// aiToolGetRaw 取单条会话的原始报文视图（文本或 16 进制），只读。
//
// 与 get_flow 的分工：get_flow 面向「读内容」，会把文本内联并落盘；
// get_raw 面向「看字节」——二进制/压缩/乱码时用 hex 才能判断真实内容。
func (a *Server) aiToolGetRaw() ai.Tool {
	return ai.Tool{
		Name:        "get_raw",
		Description: "取单条会话的原始报文：side=req|resp，part=headers|body|all，format=text|hex（16 进制转储，含 ASCII 列）。二进制或乱码时用 hex；默认 resp/body/text，最多 8KB（可用 limit 调到 64KB）。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"flowId": map[string]any{"type": "string", "description": "会话 id（从 list_flows 取）"},
				"side":   map[string]any{"type": "string", "description": "req 或 resp，默认 resp"},
				"part":   map[string]any{"type": "string", "description": "headers / body / all，默认 body"},
				"format": map[string]any{"type": "string", "description": "text 或 hex，默认 text"},
				"limit":  map[string]any{"type": "integer", "description": "最多返回字节数，默认 8192，上限 65536"},
			},
			"required": []string{"flowId"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				FlowID string `json:"flowId"`
				Side   string `json:"side"`
				Part   string `json:"part"`
				Format string `json:"format"`
				Limit  int    `json:"limit"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if strings.TrimSpace(in.FlowID) == "" {
				return "", fmt.Errorf("flowId 不能为空")
			}
			f := a.srv.FlowByID(in.FlowID)
			if f == nil {
				return "", fmt.Errorf("找不到 flowId=%s 的会话（可能已被清空或 id 抄错）", in.FlowID)
			}
			side := strings.ToLower(strings.TrimSpace(in.Side))
			if side != "req" {
				side = "resp"
			}
			part := strings.ToLower(strings.TrimSpace(in.Part))
			switch part {
			case "headers", "all":
			default:
				part = "body"
			}
			format := strings.ToLower(strings.TrimSpace(in.Format))
			if format != "hex" {
				format = "text"
			}
			limit := in.Limit
			if limit <= 0 {
				limit = 8 * 1024
			}
			if limit > 64*1024 {
				limit = 64 * 1024
			}
			return renderRawView(f, side, part, format, limit), nil
		},
	}
}

// renderRawView 渲染 headers / body / all 的文本或 hex 视图。
func renderRawView(f *proxy.Flow, side, part, format string, limit int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s %s (%s)\n", strings.ToUpper(f.Method), f.URL, side)
	if part == "headers" || part == "all" {
		hs := f.RespHeaders
		if side == "req" {
			hs = f.ReqHeaders
		}
		b.WriteString("## 头\n")
		for _, kv := range hs {
			fmt.Fprintf(&b, "%s: %s\n", kv[0], kv[1])
		}
	}
	if part == "body" || part == "all" {
		raw := flowRawBody(f, side)
		b.WriteString("\n## 正文\n")
		if len(raw) == 0 {
			b.WriteString("（空）\n")
		} else {
			truncated := false
			if len(raw) > limit {
				raw = raw[:limit]
				truncated = true
			}
			if format == "hex" {
				b.WriteString(hexDump(raw))
			} else {
				b.WriteString(string(raw))
				if !strings.HasSuffix(string(raw), "\n") {
					b.WriteString("\n")
				}
			}
			if truncated {
				fmt.Fprintf(&b, "\n…（已截断，仅前 %d 字节；要看更多请调大 limit，上限 65536）\n", limit)
			}
		}
	}
	return b.String()
}

// flowRawBody 取某一侧的原始字节：优先用抓包时保留的 base64 原始字节。
func flowRawBody(f *proxy.Flow, side string) []byte {
	if side == "req" {
		if f.ReqBodyRawB64 != "" {
			if raw, err := base64.StdEncoding.DecodeString(f.ReqBodyRawB64); err == nil {
				return raw
			}
		}
		if f.ReqBodyBase64 != "" {
			if raw, err := base64.StdEncoding.DecodeString(f.ReqBodyBase64); err == nil {
				return raw
			}
		}
		return []byte(f.ReqBody)
	}
	if f.RespBodyBase64 != "" {
		if raw, err := base64.StdEncoding.DecodeString(f.RespBodyBase64); err == nil {
			return raw
		}
	}
	return []byte(f.RespBody)
}

// hexDump 输出经典的 16 字节一行转储：偏移 + hex + ASCII。
func hexDump(raw []byte) string {
	var b strings.Builder
	for off := 0; off < len(raw); off += 16 {
		end := off + 16
		if end > len(raw) {
			end = len(raw)
		}
		chunk := raw[off:end]
		fmt.Fprintf(&b, "%08x  ", off)
		for i := 0; i < 16; i++ {
			if i < len(chunk) {
				fmt.Fprintf(&b, "%02x ", chunk[i])
			} else {
				b.WriteString("   ")
			}
			if i == 7 {
				b.WriteString(" ")
			}
		}
		b.WriteString(" |")
		for _, c := range chunk {
			if c >= 0x20 && c < 0x7f {
				b.WriteByte(c)
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteString("|\n")
	}
	return b.String()
}

// aiToolGetFlow 返回单条会话的完整头部与 body。
//
// body 策略（SPEC §2 #15）：
// - 文本 body：前 8KB 内联（够看清结构），全量落盘并给出路径
// - 二进制 body：只给路径 + MIME + 大小（base64 塞给模型等于白烧 token）
func (a *Server) aiToolGetFlow(bodyStore *mcpsrv.BodyStore) ai.Tool {
	return ai.Tool{
		Name:        "get_flow",
		Description: "取单条会话的完整请求/响应头与 body。文本 body 内联前 8KB 并把完整内容落盘（返回文件路径）；二进制 body 只给路径、类型与大小。",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"flowId": map[string]any{
					"type":        "string",
					"description": "会话 id（可从 list_flows 的结果里取）",
				},
			},
			"required": []string{"flowId"},
		},
		Run: func(ctx context.Context, args json.RawMessage) (string, error) {
			var in struct {
				FlowID string `json:"flowId"`
			}
			if err := json.Unmarshal(args, &in); err != nil {
				return "", err
			}
			if strings.TrimSpace(in.FlowID) == "" {
				return "", fmt.Errorf("flowId 不能为空")
			}
			f := a.srv.FlowByID(in.FlowID)
			if f == nil {
				return "", fmt.Errorf("找不到 flowId=%s 的会话（可能已被清空或 id 抄错）", in.FlowID)
			}
			// body 落盘要顺手做一次清理（触发式，见 BodyStore.Cleanup 注释）
			if bodyStore != nil {
				_, _ = bodyStore.Cleanup()
			}
			return renderFlowDetail(f, bodyStore), nil
		},
	}
}

// renderFlowDetail 把一条 Flow 渲染成给模型看的文本。
func renderFlowDetail(f *proxy.Flow, store *mcpsrv.BodyStore) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s %s\n", strings.ToUpper(f.Method), f.URL)
	fmt.Fprintf(&b, "status: %d %s | protocol: %s | 耗时: %dms | 时间: %s\n",
		f.StatusCode, f.StatusText, f.Protocol, f.DurationMs, f.Time.Format("2006-01-02 15:04:05"))

	writeHeaders(&b, "请求头", f.ReqHeaders)
	if f.ReqBody != "" || f.ReqBodyBase64 != "" || f.ReqBodyRawB64 != "" {
		fmt.Fprintf(&b, "\n## 请求体（%d 字节）\n", f.ReqBodySize)
		b.WriteString(renderBody(store, f.ID, "req", f.ReqBody, f.ReqBodyBase64, reqMIME(f)))
		appendFormFields(&b, "表单字段", reqMIME(f), f.ReqBody)
	}
	writeHeaders(&b, "响应头", f.RespHeaders)
	if f.RespBody != "" || f.RespBodyBase64 != "" {
		fmt.Fprintf(&b, "\n## 响应体（%d 字节）\n", f.RespBodySize)
		b.WriteString(renderBody(store, f.ID, "resp", f.RespBody, f.RespBodyBase64, respMIME(f)))
		appendFormFields(&b, "响应表单字段", respMIME(f), f.RespBody)
	}
	return b.String()
}

// appendFormFields 在原始正文之后补一段结构化的表单字段。
// 只加不删：非表单类型不输出，原有段落与措辞一个字都不动。
// 为什么需要：外部 AI 拿到的是带 boundary 的裸文本，判断「哪个字段是什么」得自己再解一遍。
func appendFormFields(b *strings.Builder, title, ct, body string) {
	fields := formFieldsFrom(ct, body)
	if len(fields) == 0 {
		return
	}
	const maxShown = 50
	n := len(fields)
	if n > maxShown {
		n = maxShown
	}
	fmt.Fprintf(b, "\n## %s（%d 项）\n", title, len(fields))
	for i := 0; i < n; i++ {
		fmt.Fprintf(b, "- %s = %s\n", singleLineText(fields[i][0]), singleLineText(fields[i][1]))
	}
	if len(fields) > n {
		fmt.Fprintf(b, "- …（共 %d 项，已列前 %d 项）\n", len(fields), n)
	}
}

// formFieldsFrom 解析 urlencoded / multipart 表单；其它类型返回 nil。
// 注意：这里不做非 UTF-8 charset 解码（前端负责 GBK 的展示），
// 因此 GBK 字段在 MCP 输出里仍是 %XX —— 与「原文」一致，不额外编造。
func formFieldsFrom(ct, body string) [][2]string {
	mt := strings.ToLower(strings.TrimSpace(strings.Split(ct, ";")[0]))
	switch {
	case strings.HasPrefix(mt, "multipart/form-data"):
		mediaType, params, err := mime.ParseMediaType(ct)
		if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
			return nil
		}
		r := multipart.NewReader(strings.NewReader(body), params["boundary"])
		var out [][2]string
		for {
			p, err := r.NextPart()
			if err != nil {
				break
			}
			name := p.FormName()
			if name == "" {
				name = "(未命名字段)"
			}
			buf, _ := io.ReadAll(io.LimitReader(p, 64*1024))
			fn := p.FileName()
			_ = p.Close()
			if fn != "" {
				out = append(out, [2]string{name, fmt.Sprintf("%s（%s，%d 字节）", fn, orUnknown(p.Header.Get("Content-Type")), len(buf))})
			} else {
				// multipart 文本段末尾的 CRLF 属于分隔符，不属于字段值
				out = append(out, [2]string{name, strings.TrimRight(string(buf), "\r\n")})
			}
		}
		return out
	case strings.HasPrefix(mt, "application/x-www-form-urlencoded"):
		return parseFormPairs(body)
	}
	return nil
}

func parseFormPairs(body string) [][2]string {
	var out [][2]string
	for _, seg := range strings.Split(body, "&") {
		if seg == "" {
			continue
		}
		k, v := seg, ""
		if i := strings.IndexByte(seg, '='); i >= 0 {
			k, v = seg[:i], seg[i+1:]
		}
		if uk, err := url.QueryUnescape(k); err == nil {
			k = uk
		}
		if uv, err := url.QueryUnescape(v); err == nil {
			v = uv
		}
		out = append(out, [2]string{k, v})
	}
	return out
}

// singleLineText 把多行值压成一行并限长，避免单个 8KB 字段把工具输出撑爆。
func singleLineText(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "\\n")
	const maxLen = 200
	if utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	r := []rune(s)
	return string(r[:maxLen]) + "…"
}

func writeHeaders(b *strings.Builder, title string, hs [][2]string) {
	if len(hs) == 0 {
		return
	}
	fmt.Fprintf(b, "\n## %s\n", title)
	for _, kv := range hs {
		fmt.Fprintf(b, "%s: %s\n", kv[0], kv[1])
	}
}

// renderBody 输出单侧 body：内联片段 + 落盘路径。
func renderBody(store *mcpsrv.BodyStore, flowID, name, text, b64, mime string) string {
	if store == nil {
		// 没有 store（理论上不会发生）时退回纯文本，不丢信息
		if text != "" {
			return truncateText(text, mcpsrv.InlineBodyLimit)
		}
		return "（二进制 body，未配置落盘）\n"
	}
	info, err := store.ParseBody(flowID, name, text, b64, mime)
	if err != nil {
		return "（body 处理失败：" + err.Error() + "）\n"
	}
	var b strings.Builder
	if info.Binary {
		fmt.Fprintf(&b, "（二进制，%d 字节，%s）\n", info.Size, orUnknown(info.MIME))
	} else if info.Inline != "" {
		b.WriteString(info.Inline)
		if info.Truncated {
			fmt.Fprintf(&b, "\n…（已截断，仅前 %d 字节）\n", mcpsrv.InlineBodyLimit)
		}
		if !strings.HasSuffix(info.Inline, "\n") {
			b.WriteString("\n")
		}
	}
	if info.Path != "" {
		fmt.Fprintf(&b, "→ 完整内容已落盘：%s（%d 字节）\n", info.Path, info.Size)
	}
	return b.String()
}

func orUnknown(s string) string {
	if s == "" {
		return "未知类型"
	}
	return s
}

func truncateText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n…（已截断）\n"
}

// reqMIME / respMIME 从头部里取 Content-Type（没有就空）。
func reqMIME(f *proxy.Flow) string  { return headerValue(f.ReqHeaders, "Content-Type") }
func respMIME(f *proxy.Flow) string { return headerValue(f.RespHeaders, "Content-Type") }
