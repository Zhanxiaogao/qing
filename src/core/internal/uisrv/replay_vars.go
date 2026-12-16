package uisrv

// 重放时的环境变量展开（<<var>> / {{var}}）。
//
// 为什么放在重放入口而不是前端：重放有三条入参形态（按 id、按 spec、AI/MCP 工具），
// 前端只能覆盖自己构造 spec 的那部分；把展开收进内核才能保证「同一条请求无论从哪条
// 路径重发，发出去的都是同一份实际内容」。Flow 里记录的也是展开后的值 —— 列表显示的
// 就是真发出去的东西，不会出现「界面显示模板、上游收到真值」的错位。

import (
	"encoding/base64"
	"strings"
	"unicode/utf8"

	"qing/core/internal/proxy"
	"qing/core/internal/rest"
)

// replayVarsBodyMax 是文本体展开的体量上限。
//
// 展开本身是纯字符串替换，但重放的体可能是几十 MB 的文本（日志上传、CSV 导入）。
// 这类体里几乎不会有占位符，为它做一次解码 + 拷贝 + 重编码不值得，所以超过上限原样放过。
const replayVarsBodyMax = 8 << 20

// resolveReplayVars 把 spec 里的环境变量占位符展开成实际值。
//
// 未命中占位符按 rest.ResolveVars 的既有语义原样保留（不做二次猜测）。
func (a *Server) resolveReplayVars(spec proxy.ReplaySpec) proxy.ReplaySpec {
	if a.restStore == nil {
		return spec
	}
	vars := rest.EffectiveEnvMap(a.restStore.Environments())
	port := (&uisrvRestBridge{a: a}).ProxyPort()
	resolve := func(s string) string { return rest.ResolveVars(s, vars, port) }

	spec.URL = resolve(spec.URL)
	// 复制一份再改：spec 是按值传进来的，但 Headers 是共享底层数组的 slice。
	// 批量 / 重复重放会把同一个 spec 交给多次调用，原地改写会污染调用方那份数据。
	if len(spec.Headers) > 0 {
		hs := make([][2]string, len(spec.Headers))
		copy(hs, spec.Headers)
		for i := range hs {
			hs[i][0] = resolve(hs[i][0])
			hs[i][1] = resolve(hs[i][1])
		}
		spec.Headers = hs
	}
	spec.Body = resolve(spec.Body)

	// BodyFile 是落盘全文的流式路径（大正文不整读进内存），展开要先整份读进来，
	// 会把这个设计的意义抵消掉，所以不处理。
	if spec.BodyB64 != "" && isTextualContentType(headerValue(spec.Headers, "Content-Type")) {
		if replaced, ok := resolveBase64Body(spec.BodyB64, resolve); ok {
			spec.BodyB64 = replaced
		}
	}
	return spec
}

// resolveBase64Body 对文本类正文做展开。
//
// 只有「解码成功 + 是合法 UTF-8 + 没超上限」时才重新编码；任何一步不成立都保持原样，
// 因为二进制体被当文本替换一次就是**静默损坏**（发出去不报错，上游拿到错字节）。
func resolveBase64Body(b64 string, resolve func(string) string) (string, bool) {
	trimmed := strings.TrimSpace(b64)
	// 先按 base64 长度粗判：解码本身要为整份体分配内存，几十 MB 的体不值得为了
	// 「里面大概没有占位符」去解码一次（1 个 base64 字符 ≈ 0.75 字节）。
	if len(trimmed) > replayVarsBodyMax*4/3+4 {
		return b64, false
	}
	raw, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil || len(raw) > replayVarsBodyMax || !utf8.Valid(raw) {
		return b64, false
	}
	return base64.StdEncoding.EncodeToString([]byte(resolve(string(raw)))), true
}

// isTextualContentType 判断 Content-Type 是否属于「可以安全当文本处理」的那一类。
//
// 只认白名单而不是「非二进制即文本」：multipart、octet-stream 之类一旦被当文本替换，
// 边界串/字节偏移都可能被改写，那是比漏展开严重得多的问题。
func isTextualContentType(ct string) bool {
	mt := strings.ToLower(strings.TrimSpace(ct))
	if i := strings.IndexByte(mt, ';'); i >= 0 {
		mt = strings.TrimSpace(mt[:i])
	}
	if mt == "" {
		return false
	}
	if strings.HasPrefix(mt, "text/") {
		return true
	}
	for _, key := range []string{
		"json", "xml", "x-www-form-urlencoded", "javascript", "graphql", "html", "csv",
	} {
		if strings.Contains(mt, key) {
			return true
		}
	}
	return false
}
