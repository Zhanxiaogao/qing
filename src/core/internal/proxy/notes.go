package proxy

// 把「记录 / 改写能力受限」的原因显式带到界面上。
//
// 为什么需要单独一条通道：这类情况此前**完全静默** —— 用户配了响应改写规则却看不到生效、
// 抓到的 WebSocket 消息突然不再增加，都会以为是「工具漏抓」或「规则没保存」，
// 排障方向完全跑偏（留档 B6 / B8 就是这两件事）。
//
// 它们都**不是错误**：流量转发始终是完好的，只是记录/改写打了折扣。
// 所以不复用 Flow.Error（那是「请求失败」），而是单列 Notes，由界面原样展示。

import "fmt"

// AddNote 追加一条提示（去重，避免同一原因重复刷屏）。
func (f *Flow) AddNote(note string) {
	if f == nil || note == "" {
		return
	}
	for _, n := range f.Notes {
		if n == note {
			return
		}
	}
	f.Notes = append(f.Notes, note)
}

// humanBytes 把字节数格式化成易读形式（仅用于提示语，不参与任何判定）。
func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d 字节", n)
	}
}

// noteRespBodyRulesSkipped 记录「响应体重写 / 响应断点因正文不可整读而未生效」。
//
// 触发条件是 needRespBody 的门控：只可能是「长度已知但超过 maxBodyCapture」，
// 或「长度未知且 Content-Type 属于流式类型（SSE 等）」。两种情况下整读被跳过 ——
// 而按 Content-Length 分帧时，没法一边流式转发一边把完整正文交给规则引擎。
//
// 提示里必须写明「正文已原样转发」：否则用户会误以为响应被工具改坏了。
//
// ⚠ 原文案末尾有「（可在设置里调大记录上限）」，**是错的** ——
// maxBodyCapture 是硬编码常量（512KB），设置面板里根本没有这一项；而且对
// 「长度未知」这种最常见的情形，卡住的是 `ContentLength >= 0` 这个条件，
// 把上限调多大都没用。误导性建议已删除。分块响应的改写已由
// bufferUnknownRespBody（respbuf.go）救回，只有超时/超上限时才落到本提示。
func (f *Flow) noteRespBodyRulesSkipped(contentLength, limit int64) {
	why := fmt.Sprintf("响应体 %s 超过记录上限 %s", humanBytes(contentLength), humanBytes(limit))
	if contentLength < 0 {
		why = "响应体长度未知且属于流式类型（如 SSE），无法整读"
	}
	f.AddNote(why + "，响应体改写与响应断点未生效；正文已原样转发")
}

// noteRespBodyBuffered 记录「分块响应先缓冲后决定，最终仍放弃了缓冲」。
//
// 新增：分块响应不再直接判死 —— 先缓冲（受 512KB 上限 + 首字节/总时长
// 两个超时保护），读得完就照常改写；只有读不完时才退回流式并提示，避免用户
// 以为规则已生效。两种放弃原因分开写，便于排查（慢 vs 大）。
func (f *Flow) noteRespBodyBuffered(gaveUp bool) {
	if gaveUp {
		f.AddNote("响应体长度未知（分块传输）且上游响应过慢，响应体改写与响应断点未生效；正文已原样转发")
		return
	}
	f.AddNote("响应体长度未知（分块传输）且超过记录上限，响应体改写与响应断点未生效；正文已原样转发")
}

// noteReqBodyRulesSkipped 记录「请求体重写因正文不可整读而未生效」。
//
// 与响应侧对称：请求体走了 bodyCaptureReader（长度未知或超过上限）时，
// applyRequestRules 根本不会被调用（见各转发路径的 `if rb.cap == nil` 分支），
// 于是配好的请求体重写规则**静默失效**。
func (f *Flow) noteReqBodyRulesSkipped(contentLength, limit int64) {
	why := fmt.Sprintf("请求体 %s 超过记录上限 %s", humanBytes(contentLength), humanBytes(limit))
	if contentLength < 0 {
		why = "请求体长度未知（分块传输）"
	}
	f.AddNote(why + "，请求体改写未生效；正文已原样转发")
}

// noteWSParseStopped 记录「WebSocket 帧解析已降级为字节透传」（B6）。
//
// 降级本身是正确的（T7：抓包工具不能把人家网断了），但此前只 setOpen(false)，
// 用户在界面上只看到「消息不再增加」，无从判断是断了还是不再记录。
func (f *Flow) noteWSParseStopped() {
	f.AddNote("WebSocket 帧解析已停止（遇到超大帧或非 ws 数据），此后的消息不再记录；连接与字节转发不受影响")
}

// hasRequestBodyRule 判断是否有「命中当前请求、且必须拿到完整请求体」的请求规则。
//
// 与 hasResponseBodyRule 对称：请求侧目前只有旧版单目标规则（Target == "body"）
// 会改写正文（响应侧还多一种 replaceResponse）。用于在无法整读正文时给出提示。
func hasRequestBodyRule(rules []*Rule, f *Flow) bool {
	for _, r := range rules {
		if !r.Enabled || r.Kind != "request" || !ruleMatches(r, f) {
			continue
		}
		// R3：替换请求（启用了「请求体」部分）与修改请求（含任何改正文的操作）同样必须整读正文，
		// 否则规则会静默不生效 —— 与 hasResponseBodyRule 的门控口径保持一致。
		if r.Type == typeReplaceRequest && rulePartOn(r.BodyOn, r.BodyValue) {
			return true
		}
		if r.Type == typeModifyRequest && modScopeOn(r.BodyOn, r.Mods, modScopeBody) && hasBodyOp(r.Mods) {
			return true
		}
		if r.Type != "" {
			continue // 其余新类型不碰正文
		}
		if r.Target == "body" {
			return true
		}
	}
	return false
}
