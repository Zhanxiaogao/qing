package uisrv

// HAR 1.2 导入导出 + qing 自己的 .flow 格式。
//
// 端点：
//
// POST /api/export/har {"ids":["f-1",...]} 或 {"flows":[...]} → HAR 1.2 JSON
// POST /api/export/flow {"ids":["f-1",...]} 或 {"flows":[...]} → qing-flow JSON
// POST /api/import/har (body = HAR JSON) → {"ok":true,"flows":[...]}
// POST /api/import/flow (body = qing-flow) → {"ok":true,"flows":[...]}
//
// 为什么导出走「界面传 id、内核取数据」而不是「界面把整条会话传上来」：
// 内核内存里就有完整会话（含被截断之外的头部与正文），界面拿到的列表是**摘要**
// （Summary 不含 Body）。传 id 让内核自己取，既能拿到最全的数据，也省掉一轮大对象往返。
//
// 例外是 `flows` 形态：**历史批次与导入的会话根本不在内核里**
// （内核只保留最近一段实时流量），只认 id 的话把它们导出成空文档 —— 「导入 HAR →
// 再导出 HAR」这种正常的来回都会静默丢数据。所以界面也可以直接把那一批会话送上来。
//
// 为什么导入由**内核解析**、界面只负责落库：
// HAR 的坑很多（二进制走 base64、timings 用 -1 表示未知、postData 有三种形态、
// 压缩体与解码体的语义差别），放在 Go 里能用单测逐条钉住；写在 JS 里只能靠手点。
//
// 格式上的两处务实取舍（都如实标注）：
// 1. HAR 1.2 的 postData / content 都没有官方的 base64 字段。本项目沿用业界通行做法：
// `text` 放 base64 串 + 额外写一个 `encoding: "base64"` 指明；读取时两种都认。
// 2. 无法从 HAR 还原的东西（连接/流 ID、重写与断点标记、原始未解码响应字节等）
// 一律不猜 —— 导入后这些字段为空，`_qingSource` 注明来自 HAR。

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// qingCreatorVersion 与 assets/app.rc 的 FILEVERSION 保持一致（HAR 的 creator 要如实）。
const qingCreatorVersion = "1.0.0"

// ---- HAR 1.2 数据结构（只保留本项目实际用得到的字段）----

type harFile struct {
	Log harLog `json:"log"`
}

type harLog struct {
	Version string     `json:"version"`
	Creator harCreator `json:"creator"`
	Entries []harEntry `json:"entries"`
}

type harCreator struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type harEntry struct {
	StartedDateTime string      `json:"startedDateTime"`
	Time            float64     `json:"time"`
	Request         harRequest  `json:"request"`
	Response        harResponse `json:"response"`
	Cache           struct{}    `json:"cache"`
	Timings         harTimings  `json:"timings"`
	ServerIPAddress string      `json:"serverIPAddress,omitempty"`
	Connection      string      `json:"connection,omitempty"`
	Comment         string      `json:"comment,omitempty"`
	// 下划线前缀是 HAR 规范的扩展字段约定，别家工具会原样忽略
	QingID     string `json:"_qingId,omitempty"`
	QingReplay bool   `json:"_qingReplay,omitempty"`
}

type harNameValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type harPostData struct {
	MimeType string         `json:"mimeType"`
	Params   []harNameValue `json:"params,omitempty"`
	Text     string         `json:"text,omitempty"`
	Encoding string         `json:"encoding,omitempty"` // 非规范字段：值为 base64 时标明
}

type harRequest struct {
	Method      string         `json:"method"`
	URL         string         `json:"url"`
	HTTPVersion string         `json:"httpVersion"`
	Cookies     []harNameValue `json:"cookies"`
	Headers     []harNameValue `json:"headers"`
	QueryString []harNameValue `json:"queryString"`
	PostData    *harPostData   `json:"postData,omitempty"`
	HeadersSize int64          `json:"headersSize"` // -1 = 未知
	BodySize    int64          `json:"bodySize"`
}

type harContent struct {
	Size        int64  `json:"size"`
	Compression int64  `json:"compression,omitempty"`
	MimeType    string `json:"mimeType"`
	Text        string `json:"text,omitempty"`
	Encoding    string `json:"encoding,omitempty"`
}

type harResponse struct {
	Status      int            `json:"status"`
	StatusText  string         `json:"statusText"`
	HTTPVersion string         `json:"httpVersion"`
	Cookies     []harNameValue `json:"cookies"`
	Headers     []harNameValue `json:"headers"`
	Content     harContent     `json:"content"`
	RedirectURL string         `json:"redirectURL"`
	HeadersSize int64          `json:"headersSize"`
	BodySize    int64          `json:"bodySize"`
}

type harTimings struct {
	Blocked float64 `json:"blocked"`
	DNS     float64 `json:"dns"`
	Connect float64 `json:"connect"`
	Send    float64 `json:"send"`
	Wait    float64 `json:"wait"`
	Receive float64 `json:"receive"`
	SSL     float64 `json:"ssl"`
}

// ---- 导出：[]*Flow → HAR ----

// harHTTPVersion 把内部展示用的协议名映射成 HAR 里通行的写法。
// Chrome / 多数工具写 "h2" 而不是 "HTTP/2"，跟随通行写法兼容性最好。
func harHTTPVersion(p string) string {
	if strings.HasPrefix(p, "HTTP/2") {
		return "h2"
	}
	if p == "" {
		return "HTTP/1.1"
	}
	return p
}

// harTimestamp 输出 HAR 通行的绝对时间：UTC + 毫秒（3 位）+ Z。
// 不用 RFC3339Nano：Go 会按实际精度伸缩小数位（实测出现过 7 位小数），
// 严格的 HAR 1.2 解析器对时间小数位敏感，统一输出 3 位毫秒精度以兼容 Chrome 等标准实现。
func harTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000") + "Z"
}

// harStatusText 去掉内部把状态码拼在前面的写法（"200 OK" → "OK"）。
// HAR 的 statusText 只放 reason phrase，带码会被界面显示成「200 200 OK」。
func harStatusText(status int, text string) string {
	s := strings.TrimSpace(text)
	code := strconv.Itoa(status)
	if len(s) > len(code) && s[:len(code)] == code {
		rest := s[len(code):]
		if rest[0] == ' ' || rest[0] == '\t' {
			s = strings.TrimSpace(rest)
		}
	}
	// 只剩状态码（例如代理只拿到 "204"）也算没有原因短语，回落标准文案
	if s == "" || s == code {
		return http.StatusText(status)
	}
	return s
}

// mvPairs 把 [][2]string 转成 HAR 的 name/value 数组。
func mvPairs(pairs [][2]string) []harNameValue {
	out := make([]harNameValue, 0, len(pairs))
	for _, kv := range pairs {
		out = append(out, harNameValue{Name: kv[0], Value: kv[1]})
	}
	return out
}

// queryPairs 从原始 query 串解析键值对（保留重复键与顺序）。
func queryPairs(rawQuery string) []harNameValue {
	out := []harNameValue{}
	if rawQuery == "" {
		return out
	}
	for _, part := range strings.Split(rawQuery, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		ku, err1 := url.QueryUnescape(k)
		if err1 != nil {
			ku = k
		}
		vu, err2 := url.QueryUnescape(v)
		if err2 != nil {
			vu = v
		}
		out = append(out, harNameValue{Name: ku, Value: vu})
	}
	return out
}

// headerValue 取某个响应/请求头的值（大小写不敏感，取第一个）。
func headerValue(pairs [][2]string, name string) string {
	for _, kv := range pairs {
		if strings.EqualFold(kv[0], name) {
			return kv[1]
		}
	}
	return ""
}

// requestCookies 从 Cookie 头解析请求 cookies（HAR 的 request.cookies）。
func requestCookies(pairs [][2]string) []harNameValue {
	out := []harNameValue{}
	for _, kv := range pairs {
		if !strings.EqualFold(kv[0], "Cookie") {
			continue
		}
		for _, seg := range strings.Split(kv[1], ";") {
			seg = strings.TrimSpace(seg)
			if seg == "" {
				continue
			}
			k, v, _ := strings.Cut(seg, "=")
			out = append(out, harNameValue{Name: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
		}
	}
	return out
}

// responseCookies 从 Set-Cookie 头解析响应 cookies（只取 name/value，属性丢弃）。
func responseCookies(pairs [][2]string) []harNameValue {
	out := []harNameValue{}
	for _, kv := range pairs {
		if !strings.EqualFold(kv[0], "Set-Cookie") {
			continue
		}
		first, _, _ := strings.Cut(kv[1], ";")
		k, v, _ := strings.Cut(strings.TrimSpace(first), "=")
		if strings.TrimSpace(k) == "" {
			continue
		}
		out = append(out, harNameValue{Name: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
	}
	return out
}

// flowsToHAR 把若干条会话序列化成 HAR 1.2。
func flowsToHAR(flows []*proxy.Flow) *harFile {
	out := &harFile{Log: harLog{
		Version: "1.2",
		Creator: harCreator{Name: "qing", Version: qingCreatorVersion},
		Entries: make([]harEntry, 0, len(flows)),
	}}
	for _, f := range flows {
		if f == nil {
			continue
		}
		out.Log.Entries = append(out.Log.Entries, flowToHAREntry(f))
	}
	return out
}

func flowToHAREntry(f *proxy.Flow) harEntry {
	started := f.Time
	// 时间戳可能缺失（历史/导入数据），此时用「请求开始毫秒」兜底，仍缺就用零值
	if started.IsZero() && f.ReqStartMs > 0 {
		started = time.UnixMilli(f.ReqStartMs)
	}

	// timings：HAR 规定无法测量的项写 -1（不是 0）
	neg := float64(-1)
	tn := func(ms int64) float64 {
		if ms <= 0 {
			return neg
		}
		return float64(ms)
	}
	send, wait, recv := neg, neg, neg
	if f.ReqStartMs > 0 && f.ReqEndMs >= f.ReqStartMs {
		send = tn(f.ReqEndMs - f.ReqStartMs)
	}
	if f.RespStartMs > 0 && f.ReqEndMs > 0 && f.RespStartMs >= f.ReqEndMs {
		wait = tn(f.RespStartMs - f.ReqEndMs)
	}
	if f.RespEndMs > 0 && f.RespStartMs > 0 && f.RespEndMs >= f.RespStartMs {
		recv = tn(f.RespEndMs - f.RespStartMs)
	}

	req := harRequest{
		Method:      f.Method,
		URL:         f.URL,
		HTTPVersion: harHTTPVersion(f.Protocol),
		Cookies:     requestCookies(f.ReqHeaders),
		Headers:     mvPairs(f.ReqHeaders),
		// HAR 1.2 要求 queryString 是数组；无 query 时也必须给 []（给 null 会被
		// 避免被严格 HAR 解析器判为格式错误或整条丢弃）。
		QueryString: []harNameValue{},
		HeadersSize: -1, // 「已解码后的头部字节数」我们没单独记，HAR 允许 -1
		BodySize:    int64(f.ReqBodySize),
	}
	{
		u, err := url.Parse(f.URL)
		if err == nil && u.RawQuery != "" {
			req.QueryString = queryPairs(u.RawQuery)
		}
	}
	// 请求体：有原始字节就用原始字节（二进制走 base64 + encoding 标注）
	if raw := reqRawBytes(f); len(raw) > 0 {
		ct := headerValue(f.ReqHeaders, "Content-Type")
		pd := &harPostData{MimeType: ct}
		if isTextual(raw, ct) {
			pd.Text = string(raw)
		} else {
			pd.Text = base64.StdEncoding.EncodeToString(raw)
			pd.Encoding = "base64"
		}
		req.PostData = pd
	}

	// 响应体：优先 base64（二进制精确），否则用展示文本
	content := harContent{MimeType: f.RespContentType}
	switch {
	case f.RespBodyBase64 != "":
		content.Text = f.RespBodyBase64
		content.Encoding = "base64"
		if raw, err := base64.StdEncoding.DecodeString(f.RespBodyBase64); err == nil {
			content.Size = int64(len(raw))
		}
	case f.RespBody != "":
		content.Text = f.RespBody
		content.Size = int64(len(f.RespBody))
	default:
		content.Size = 0
	}

	entry := harEntry{
		Time:            float64(f.DurationMs),
		ServerIPAddress: f.ServerIP,
		Request:         req,
		Response: harResponse{
			Status:      f.StatusCode,
			StatusText:  harStatusText(f.StatusCode, f.StatusText),
			HTTPVersion: harHTTPVersion(f.Protocol),
			Cookies:     responseCookies(f.RespHeaders),
			Headers:     mvPairs(f.RespHeaders),
			Content:     content,
			HeadersSize: -1,
			BodySize:    int64(f.RespBodySize),
		},
		Timings: harTimings{
			Blocked: neg, DNS: neg, Connect: neg, SSL: neg,
			Send: send, Wait: wait, Receive: recv,
		},
		QingID:     f.ID,
		QingReplay: f.Replay,
	}
	if !started.IsZero() {
		entry.StartedDateTime = harTimestamp(started)
	} else {
		entry.StartedDateTime = harTimestamp(time.Now())
	}
	if f.ConnID > 0 {
		entry.Connection = strconv.Itoa(f.ConnID)
	}
	if f.Error != "" {
		entry.Comment = "qing: " + f.Error
	}
	return entry
}

// reqRawBytes 取出该会话的**原始请求字节**（供导出与重放）。
// 优先 ReqBodyRawB64；multipart 的历史字段 ReqBodyBase64 也认。
func reqRawBytes(f *proxy.Flow) []byte {
	enc := f.ReqBodyRawB64
	if enc == "" {
		enc = f.ReqBodyBase64
	}
	if enc != "" {
		if raw, err := base64.StdEncoding.DecodeString(enc); err == nil {
			return raw
		}
		return nil
	}
	if f.ReqBody != "" {
		return []byte(f.ReqBody)
	}
	return nil
}

// isTextual 判断正文能否安全地当文本放进 HAR 的 text 字段。
func isTextual(raw []byte, contentType string) bool {
	ct := strings.ToLower(contentType)
	if strings.HasPrefix(ct, "text/") ||
		strings.Contains(ct, "json") || strings.Contains(ct, "xml") ||
		strings.Contains(ct, "javascript") || strings.Contains(ct, "x-www-form-urlencoded") {
		return true
	}
	// 没有可靠类型时按内容判断：含 NUL 或非法 UTF-8 一律当二进制
	for _, b := range raw {
		if b == 0 {
			return false
		}
	}
	return strings.ToValidUTF8(string(raw), "\uFFFD") == string(raw)
}

// ---- 导入：HAR → []*Flow ----

// harToFlows 把 HAR 解析成会话列表。返回 flows 与「跳过/降级」的说明，便于界面如实汇报。
func harToFlows(hf *harFile) ([]*proxy.Flow, []string) {
	flows := make([]*proxy.Flow, 0, len(hf.Log.Entries))
	warnings := []string{}
	for i := range hf.Log.Entries {
		e := &hf.Log.Entries[i]
		if strings.TrimSpace(e.Request.URL) == "" {
			warnings = append(warnings, i18n.TActive(i18n.KeyCoreHarWarnNoUrl, "n", i+1))
			continue
		}
		f, w := harEntryToFlow(e, i+1)
		if w != "" {
			warnings = append(warnings, w)
		}
		flows = append(flows, f)
	}
	return flows, warnings
}

func harEntryToFlow(e *harEntry, seq int) (*proxy.Flow, string) {
	warn := ""
	u, err := url.Parse(e.Request.URL)
	if err != nil {
		u = &url.URL{}
	}
	started, terr := time.Parse(time.RFC3339Nano, e.StartedDateTime)
	if terr != nil {
		if t2, e2 := time.Parse(time.RFC3339, e.StartedDateTime); e2 == nil {
			started = t2
		} else {
			// 没有合法时间就按导入顺序造一个 —— 界面的排序与去重键都需要它
			started = time.Now().Add(time.Duration(seq) * time.Millisecond)
		}
	}

	f := &proxy.Flow{
		ID:         fmt.Sprintf("har-%d", seq),
		Method:     e.Request.Method,
		Scheme:     strings.ToLower(u.Scheme),
		Host:       u.Hostname(),
		Path:       u.Path,
		URL:        e.Request.URL,
		StatusCode: e.Response.Status,
		StatusText: e.Response.StatusText,
		Time:       started,
		// HAR 的 httpVersion 可能是 "h2"，转回内部展示用的写法
		Protocol:        fromHARHTTPVersion(e.Request.HTTPVersion),
		ProxyProto:      strings.ToLower(u.Scheme),
		Source:          "HAR",
		ReqHeaders:      mvToPairs(e.Request.Headers),
		RespHeaders:     mvToPairs(e.Response.Headers),
		ServerIP:        e.ServerIPAddress,
		ReqStartMs:      started.UnixMilli(),
		DurationMs:      int64(e.Time),
		ReqBodySize:     int(e.Request.BodySize),
		RespBodySize:    int(e.Response.BodySize),
		RespContentType: e.Response.Content.MimeType,
	}
	if f.Method == "" {
		f.Method = http.MethodGet
	}
	if p := u.Port(); p != "" {
		if n, e2 := strconv.Atoi(p); e2 == nil {
			f.ServerPort = n
		}
	}
	// 时间线：HAR 的 timings 里 -1 表示未知；已知的累加出各阶段毫秒
	cur := f.ReqStartMs
	if v := e.Timings.Send; v >= 0 {
		f.ReqEndMs = cur + int64(v)
	}
	if v := e.Timings.Wait; v >= 0 {
		base := f.ReqEndMs
		if base == 0 {
			base = cur
		}
		f.RespStartMs = base + int64(v)
	}
	if v := e.Timings.Receive; v >= 0 {
		base := f.RespStartMs
		if base == 0 {
			base = cur
		}
		f.RespEndMs = base + int64(v)
	}
	if f.DurationMs <= 0 {
		f.DurationMs = f.RespEndMs - f.ReqStartMs
	}

	// 正文：HAR 的 content.text 按规范是**已解码**的正文
	var reqRaw, respRaw []byte
	reqEnc := ""
	respEnc := ""
	if pd := e.Request.PostData; pd != nil {
		text := pd.Text
		if text == "" && len(pd.Params) > 0 {
			// 只有 params 没有 text：按 urlencoded 还原（HAR 规范允许这种形态）
			vals := url.Values{}
			for _, p := range pd.Params {
				vals.Add(p.Name, p.Value)
			}
			text = vals.Encode()
		}
		if pd.Encoding == "base64" {
			if b, derr := base64.StdEncoding.DecodeString(text); derr == nil {
				reqRaw = b
			} else {
				reqRaw = []byte(text)
				warn = i18n.TActive(i18n.KeyCoreHarWarnPostB64, "n", seq)
			}
		} else {
			reqRaw = []byte(text)
		}
	}
	if c := e.Response.Content; c.Text != "" {
		if c.Encoding == "base64" {
			if b, derr := base64.StdEncoding.DecodeString(c.Text); derr == nil {
				respRaw = b
			} else {
				respRaw = []byte(c.Text)
				respEnc = ""
				warn = i18n.TActive(i18n.KeyCoreHarWarnRespB64, "n", seq)
			}
		} else {
			respRaw = []byte(c.Text)
		}
	}
	f.ApplyRawBodies(reqRaw, respRaw, reqEnc, respEnc)
	// 头部/体的大小：HAR 里 headersSize 常为 -1，用实际头数补一个可用的值
	if e.Request.HeadersSize < 0 {
		f.ReqHeadersSize = 0
	}
	if e.Response.HeadersSize < 0 {
		f.RespHeadersSize = 0
	}
	f.ReqSize = f.ReqHeadersSize + f.ReqBodySize
	f.TotalSize = f.ReqHeadersSize + f.ReqBodySize + f.RespHeadersSize + f.RespBodySize
	return f, warn
}

func mvToPairs(mv []harNameValue) [][2]string {
	out := make([][2]string, 0, len(mv))
	for _, x := range mv {
		out = append(out, [2]string{x.Name, x.Value})
	}
	return out
}

// fromHARHTTPVersion 把 HAR 里的协议写法转回内部展示写法。
func fromHARHTTPVersion(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "h2", "http/2", "http/2.0":
		return "HTTP/2"
	case "":
		return "HTTP/1.1"
	default:
		if strings.EqualFold(v, "http/1.0") {
			return "HTTP/1.0"
		}
		return "HTTP/1.1"
	}
}

// ---- qing 自己的 .flow 格式 ----
//
// 与 HAR 的关系：HAR 是给别人/别家工具用的交换格式，**有损**（丢 ID、丢重写标记、
// 丢未解码的原始响应字节）。`.flow` 是本工具自己的完整存档 —— 结构就是 Flow 本身，
// 用来「换台机器继续调」或「留证据」，不做任何跨工具兼容取舍。

type flowFile struct {
	Type       string        `json:"_type"`    // 固定 "qing-flow"
	Version    int           `json:"_version"` // 1
	ExportedAt string        `json:"exportedAt,omitempty"`
	Flows      []*proxy.Flow `json:"flows"`
}

const flowFileType = "qing-flow"

func flowsToFlowFile(flows []*proxy.Flow) *flowFile {
	return &flowFile{
		Type:       flowFileType,
		Version:    1,
		ExportedAt: time.Now().Format(time.RFC3339),
		Flows:      flows,
	}
}

// flowFileToFlows 解析 .flow 存档。
//
// 接受两种形态：`{_type:"qing-flow", flows:[...]}` 与「直接是一个会话数组」。
// ⚠ 两种都**必须真的试过**才能下结论：会话数组喂给结构体、结构体喂给数组都会报错。
// 早期实现写成「先 unmarshal 结构体，失败就 return」，于是数组形态**永远走不到**
// （被 TestFlowFile_RoundTrip 当场抓到）。
func flowFileToFlows(raw []byte) ([]*proxy.Flow, error) {
	var ff flowFile
	if err := json.Unmarshal(raw, &ff); err == nil {
		if ff.Type != "" && ff.Type != flowFileType {
			return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreHarBadFlowType, "got", ff.Type, "want", flowFileType))
		}
		if ff.Flows != nil {
			return normalizeImportedFlows(ff.Flows), nil
		}
	}
	var arr []*proxy.Flow
	if err2 := json.Unmarshal(raw, &arr); err2 == nil {
		return normalizeImportedFlows(arr), nil
	}
	return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreHarNotFlowFile))
}

// normalizeImportedFlows 只补齐导入会话的**最小必需**字段，其余一律不猜。
func normalizeImportedFlows(flows []*proxy.Flow) []*proxy.Flow {
	for i, f := range flows {
		if f == nil {
			continue
		}
		if f.ID == "" {
			f.ID = fmt.Sprintf("qf-%d", i+1)
		}
		if f.Method == "" {
			f.Method = http.MethodGet
		}
		if f.Source == "" {
			f.Source = "flow"
		}
		if f.Time.IsZero() && f.ReqStartMs > 0 {
			f.Time = time.UnixMilli(f.ReqStartMs)
		}
	}
	return flows
}

// ---- HTTP 端点 ----

// exportIDsBody 是导出端点的入参。ids 为空表示「导出全部会话」。
type exportIDsBody struct {
	IDs []string `json:"ids"`
	// BatchID 非空表示这批 id 属于**历史批次**（批次 tab / 我的收藏）：
	// 界面手里的那些会话是摘要（没有请求头与正文），必须回历史库逐条取完整件，
	// 否则导出的 HAR 条目将缺少请求头与正文内容。
	BatchID string `json:"batchId,omitempty"`
	// Flows 是界面直接送来的会话（导入的数据）——内核里没有它们。
	// 非空时优先于 IDs，理由见文件头。
	Flows []*proxy.Flow `json:"flows"`
}

// pickExportFlows 决定这次导出哪些会话：界面直接送来的优先，其次历史批次，否则按 id 从内核取。
// 去截断：导出前把不完整的内存副本从落盘全文补全（见 enrichExportBodies）。
func (a *Server) pickExportFlows(in exportIDsBody) []*proxy.Flow {
	if len(in.Flows) > 0 {
		return a.enrichExportBodies(in.Flows)
	}
	if bid := strings.TrimSpace(in.BatchID); bid != "" {
		// 文件标签（打开 HAR/.flow 形成的内存批次）不在历史库里，按标签内的 id 取。
		if strings.HasPrefix(bid, "file:") {
			if a.importTabs == nil {
				return nil
			}
			tab := a.importTabs.Get(bid)
			if tab == nil {
				return nil
			}
			if len(in.IDs) == 0 {
				return a.enrichExportBodies(tab.Flows)
			}
			out := make([]*proxy.Flow, 0, len(in.IDs))
			for _, id := range in.IDs {
				if f := tab.ByID[id]; f != nil {
					out = append(out, f)
				}
			}
			return a.enrichExportBodies(out)
		}
		return a.enrichExportBodies(a.resolveHistoryFlows(bid, in.IDs))
	}
	if len(in.IDs) == 0 {
		return a.enrichExportBodies(a.resolveFlows(nil)) // 空 ids = 内核里全部实时会话
	}
	return a.enrichExportBodies(a.resolveAnyFlows(in.IDs))
}

// exportBodyInlineMax 导出时单条正文「从落盘文件整读进内存」的上限（128MB）。
// 超过的保持内存副本（HAR 里的 size 字段仍如实反映真实大小）—— 不为了导出
// 把几百 MB 的体再灌回内存一次。
const exportBodyInlineMax = 128 << 20

// enrichExportBodies 把「内存副本不完整」的正文从落盘全文补进 Flow 副本，
// 让 HAR / .flow 导出与界面看到的一致。
//
// ⚠ 路径语义不同：**实时会话**的 ReqBodyFile/RespBodyFile 只是
// 文件名（相对落盘目录），**历史会话**才是绝对路径 —— 所以实时会话必须经
// a.srv.ReqBodyFilePath/BodyFilePath 解析，不能直接 ReadFile 字段。
// readFileBounded 先按文件元数据拦截超限文件，再以 LimitReader 有界读取，
// 防止导出超大落盘正文（或读取过程中持续增长的文件）把整份大文件读入内存。
func readFileBounded(path string, maxBytes int64) ([]byte, bool) {
	if strings.TrimSpace(path) == "" || maxBytes <= 0 {
		return nil, false
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || st.Size() <= 0 || st.Size() > maxBytes {
		return nil, false
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || len(b) == 0 || int64(len(b)) > maxBytes {
		return nil, false
	}
	return b, true
}

func (a *Server) enrichExportBodies(flows []*proxy.Flow) []*proxy.Flow {
	for _, f := range flows {
		if f == nil {
			continue
		}
		if f.ReqBodyRawB64 == "" && f.ReqBodyBase64 == "" && f.ReqBodyFile != "" {
			path := f.ReqBodyFile
			// 只有实时会话的文件名才需要经 spool 解析；历史/导入会话已是绝对路径。
			if !filepath.IsAbs(path) {
				if p, ok := a.srv.ReqBodyFilePath(f.ID); ok {
					path = p
				}
			}
			if b, ok := readFileBounded(path, exportBodyInlineMax); ok {
				// reqRawBytes 优先 ReqBodyRawB64 ⇒ 补在这个字段上
				f.ReqBodyRawB64 = base64.StdEncoding.EncodeToString(b)
			}
		}
		if f.RespBodyBase64 == "" && f.RespBodyFile != "" {
			path := f.RespBodyFile
			if !filepath.IsAbs(path) {
				if p, ok := a.srv.BodyFilePath(f.ID); ok {
					path = p
				}
			}
			if b, ok := readFileBounded(path, exportBodyInlineMax); ok {
				f.RespBodyBase64 = base64.StdEncoding.EncodeToString(b)
			}
		}
	}
	return flows
}

// resolveHistoryFlows 从历史库里取**完整**会话（头、正文都在历史库那份里）。
// ids 为空 = 整批。
func (a *Server) resolveHistoryFlows(batchID string, ids []string) []*proxy.Flow {
	if a.hist == nil {
		return nil
	}
	if len(ids) == 0 {
		b, err := a.hist.Batch(batchID)
		if err != nil || b == nil {
			return nil
		}
		out := make([]*proxy.Flow, 0, len(b.Flows))
		for _, s := range b.Flows {
			if s == nil || s.ID == "" {
				continue
			}
			if f, err := a.hist.Flow(batchID, s.ID); err == nil && f != nil {
				out = append(out, f)
			}
		}
		return out
	}
	out := make([]*proxy.Flow, 0, len(ids))
	for _, id := range ids {
		if f, err := a.hist.Flow(batchID, id); err == nil && f != nil {
			out = append(out, f)
		}
	}
	return out
}

// resolveAnyFlows 先查实时列表，再去历史库里逐批找。
// 「我的收藏」是虚拟批次：里面的会话可能来自实时也可能来自历史，而界面手上只有摘要。
func (a *Server) resolveAnyFlows(ids []string) []*proxy.Flow {
	out := make([]*proxy.Flow, 0, len(ids))
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		if f := a.srv.FlowByID(id); f != nil {
			out = append(out, f)
			continue
		}
		if a.importTabs != nil {
			if f := a.importTabs.FindFlowByID(id); f != nil {
				out = append(out, f)
				continue
			}
		}
		want[id] = true
	}
	if len(want) == 0 || a.hist == nil {
		return out
	}
	// 只用批次元信息（ListLite）拿 id：List 会把每批的会话摘要整包读出来，
	// 对「按 id 找几条会话」是纯浪费。
	batches, err := a.hist.ListLite()
	if err != nil {
		return out
	}
	for _, b := range batches {
		if b == nil || b.ID == "" {
			continue
		}
		bb, err := a.hist.Batch(b.ID)
		if err != nil || bb == nil {
			continue
		}
		for _, s := range bb.Flows {
			if s == nil || !want[s.ID] {
				continue
			}
			if f, err := a.hist.Flow(b.ID, s.ID); err == nil && f != nil {
				out = append(out, f)
				delete(want, s.ID)
			}
		}
		if len(want) == 0 {
			break
		}
	}
	return out
}

// resolveFlows 按 id 取**完整**会话；ids 为空时取全部（按列表顺序）。
//
// ⚠ 必须逐条走 FlowByID：`Flows` 返回的是摘要（Summary 清掉了头与正文），
// 拿摘要去导出会得到一堆没有头和体的空壳 —— 看着成功，其实什么也没导出去。
func (a *Server) resolveFlows(ids []string) []*proxy.Flow {
	if len(ids) == 0 {
		sums := a.srv.Flows()
		out := make([]*proxy.Flow, 0, len(sums))
		for _, s := range sums {
			if f := a.srv.FlowByID(s.ID); f != nil {
				out = append(out, f)
			}
		}
		return out
	}
	out := make([]*proxy.Flow, 0, len(ids))
	for _, id := range ids {
		if f := a.srv.FlowByID(id); f != nil {
			out = append(out, f)
		}
	}
	return out
}

// handleExportHAR 导出为 HAR 1.2。
func (a *Server) handleExportHAR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in exportIDsBody
	if !decodeJSONBody(w, r, 128<<20, &in) {
		return
	}
	writeJSON(w, 200, flowsToHAR(a.pickExportFlows(in)))
}

// handleExportFlow 导出为 qing 自己的 .flow 存档。
func (a *Server) handleExportFlow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var in exportIDsBody
	if !decodeJSONBody(w, r, 128<<20, &in) {
		return
	}
	writeJSON(w, 200, flowsToFlowFile(a.pickExportFlows(in)))
}

// handleImportHAR 解析 HAR，返回可供界面落库的会话数组。
func (a *Server) handleImportHAR(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 128<<20))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	var hf harFile
	if err := json.Unmarshal(raw, &hf); err != nil {
		writeJSON(w, 200, map[string]interface{}{"ok": false, "error": a.tReq(r, i18n.KeyCoreImpNotJson, "err", err)})
		return
	}
	if len(hf.Log.Entries) == 0 {
		writeJSON(w, 200, map[string]interface{}{"ok": false, "error": a.tReq(r, i18n.KeyCoreImpHarNoEntries)})
		return
	}
	flows, warns := harToFlows(&hf)
	writeJSON(w, 200, map[string]interface{}{
		"ok": true, "flows": flows, "count": len(flows), "warnings": warns,
	})
}

// handleImportFlow 解析 .flow 存档。
func (a *Server) handleImportFlow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 128<<20))
	if err != nil {
		http.Error(w, "read body: "+err.Error(), http.StatusBadRequest)
		return
	}
	flows, perr := flowFileToFlows(raw)
	if perr != nil {
		writeJSON(w, 200, map[string]interface{}{"ok": false, "error": perr.Error()})
		return
	}
	writeJSON(w, 200, map[string]interface{}{
		"ok": true, "flows": flows, "count": len(flows), "warnings": []string{},
	})
}
