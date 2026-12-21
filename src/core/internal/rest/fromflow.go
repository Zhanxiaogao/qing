package rest

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"path"
	"strings"

	"qing/core/internal/proxy"
)

// APIItemFromFlow 将抓包会话（及可选的完整请求体原始字节）无损转换为可编辑调试的 APIItem。
func APIItemFromFlow(f *proxy.Flow, fullBody []byte, defaults RequestSettings) APIItem {
	if f == nil {
		return APIItem{
			Type:     "api",
			Name:     "新建请求", // i18n-ignore: default api sentinel
			Method:   "GET",
			Body:     BodySpec{Mode: "none"},
			Auth:     AuthSpec{Mode: "none"},
			Settings: defaults,
		}
	}

	rawURL := strings.TrimSpace(f.URL)
	if rawURL == "" {
		scheme := strings.TrimSpace(f.Scheme)
		if scheme == "" {
			scheme = "https"
		}
		rawURL = scheme + "://" + strings.TrimSpace(f.Host) + f.Path
	}

	var frag string
	if idx := strings.IndexByte(rawURL, '#'); idx >= 0 {
		frag = rawURL[idx+1:]
		rawURL = rawURL[:idx]
	}

	baseURL := rawURL
	var qItems []KVItem
	if idx := strings.IndexByte(rawURL, '?'); idx >= 0 {
		qStr := rawURL[idx+1:]
		baseURL = rawURL[:idx]
		for _, part := range strings.Split(qStr, "&") {
			if part == "" {
				continue
			}
			k, v, _ := strings.Cut(part, "=")
			qItems = append(qItems, KVItem{
				Key:   safeQueryUnescape(k),
				Value: safeQueryUnescape(v),
			})
		}
	}

	parsedBase, _ := url.Parse(baseURL)
	urlHost := ""
	if parsedBase != nil {
		urlHost = parsedBase.Host
	}

	var hdrs []KVItem
	var ct, ce string
	for _, h := range f.ReqHeaders {
		k := h[0]
		v := h[1]
		if strings.HasPrefix(k, ":") || strings.EqualFold(k, "Content-Length") {
			continue
		}
		if strings.EqualFold(k, "Host") && sameHost(v, urlHost, parsedBase) {
			continue
		}
		if strings.EqualFold(k, "Content-Type") {
			ct = v
		} else if strings.EqualFold(k, "Content-Encoding") {
			ce = v
		}
		hdrs = append(hdrs, KVItem{Key: k, Value: v})
	}

	rawBody := resolveFlowReqBytes(f, fullBody)
	if len(rawBody) > 0 && ce != "" {
		decoded := decodeFlowReqEncoding(rawBody, ce)
		if len(decoded) > 0 && !bytes.Equal(decoded, rawBody) {
			rawBody = decoded
			hdrs = removeHeaderKV(hdrs, "Content-Encoding")
		}
	}

	reqPath := f.Path
	if reqPath == "" && parsedBase != nil {
		reqPath = parsedBase.Path
	}
	bodySpec, parsedMultipart := buildBodySpecFromFlow(rawBody, ct, reqPath)
	if parsedMultipart {
		hdrs = removeHeaderKV(hdrs, "Content-Type")
	}

	settings := defaults
	switch strings.ToLower(strings.TrimSpace(f.Protocol)) {
	case "http/2", "h2":
		settings.Protocol = "http2"
	case "http/1.1", "http/1.0":
		settings.Protocol = "http1"
	}

	method := strings.ToUpper(strings.TrimSpace(f.Method))
	if method == "" {
		method = "GET"
	}

	name := baseURL
	if parsedBase != nil {
		if parsedBase.Path != "" && parsedBase.Path != "/" {
			name = parsedBase.Path
		} else if parsedBase.Host != "" {
			name = parsedBase.Host + parsedBase.Path
		}
	}

	return APIItem{
		ID:       "compose-" + f.ID,
		Type:     "api",
		Name:     name,
		Method:   method,
		URL:      URLSpec{Base: baseURL, Fragment: frag, Query: qItems},
		Headers:  hdrs,
		Body:     bodySpec,
		Auth:     AuthSpec{Mode: "none"},
		Settings: settings,
	}
}

func safeQueryUnescape(s string) string {
	if u, err := url.QueryUnescape(s); err == nil {
		return u
	}
	return s
}

func sameHost(hdrHost, urlHost string, parsed *url.URL) bool {
	if hdrHost == "" || urlHost == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(hdrHost), strings.TrimSpace(urlHost)) {
		return true
	}
	stripDefaultPort := func(h string) string {
		low := strings.ToLower(strings.TrimSpace(h))
		if parsed != nil {
			switch strings.ToLower(parsed.Scheme) {
			case "http":
				return strings.TrimSuffix(low, ":80")
			case "https":
				return strings.TrimSuffix(low, ":443")
			}
		}
		return low
	}
	return stripDefaultPort(hdrHost) == stripDefaultPort(urlHost)
}

func resolveFlowReqBytes(f *proxy.Flow, fullBody []byte) []byte {
	if len(fullBody) > 0 {
		return fullBody
	}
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
	if f.ReqBody != "" {
		return []byte(f.ReqBody)
	}
	return nil
}

func decodeFlowReqEncoding(raw []byte, ce string) []byte {
	// 仅在有明确常见压缩编码时尝试解压；多段编码取外层或保持原样
	first := strings.ToLower(strings.TrimSpace(strings.Split(ce, ",")[0]))
	switch first {
	case "gzip", "deflate", "br":
		return decodeRespBody(raw, first)
	default:
		return raw
	}
}

func removeHeaderKV(hdrs []KVItem, name string) []KVItem {
	out := make([]KVItem, 0, len(hdrs))
	for _, h := range hdrs {
		if strings.EqualFold(h.Key, name) {
			continue
		}
		out = append(out, h)
	}
	return out
}

func buildBodySpecFromFlow(raw []byte, ct, reqPath string) (BodySpec, bool) {
	if len(raw) == 0 {
		return BodySpec{Mode: "none"}, false
	}
	mimeType, params, _ := mime.ParseMediaType(ct)
	lowMime := strings.ToLower(strings.TrimSpace(mimeType))

	if strings.HasPrefix(lowMime, "multipart/") && params["boundary"] != "" {
		if parts, ok := parseMultipartParts(raw, params["boundary"]); ok {
			return BodySpec{Mode: "multipart", Multiparts: parts}, true
		}
	}

	if strings.Contains(lowMime, "x-www-form-urlencoded") {
		var pairs []KVItem
		for _, part := range strings.Split(string(raw), "&") {
			if part == "" {
				continue
			}
			k, v, _ := strings.Cut(part, "=")
			pairs = append(pairs, KVItem{
				Key:   safeQueryUnescape(k),
				Value: safeQueryUnescape(v),
			})
		}
		return BodySpec{Mode: "urlencode", Urlencodes: pairs}, false
	}

	if strings.Contains(lowMime, "json") {
		return BodySpec{Mode: "json", Text: string(raw)}, false
	}
	if strings.Contains(lowMime, "xml") {
		return BodySpec{Mode: "xml", Text: string(raw)}, false
	}

	if isLikelyBinary(lowMime, raw) {
		return BodySpec{
			Mode:       "binary",
			FileName:   inferBinaryName(reqPath, lowMime),
			ContentB64: base64.StdEncoding.EncodeToString(raw),
		}, false
	}

	if strings.TrimSpace(ct) == "" {
		return BodySpec{Mode: "raw", Text: string(raw)}, false
	}
	return BodySpec{Mode: "text", Text: string(raw)}, false
}

func parseMultipartParts(raw []byte, boundary string) ([]MultipartItem, bool) {
	mr := multipart.NewReader(bytes.NewReader(raw), boundary)
	var out []MultipartItem
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false
		}
		data, rerr := io.ReadAll(io.LimitReader(p, maxBodyBytes))
		_ = p.Close()
		if rerr != nil {
			return nil, false
		}

		var partHdrs []KVItem
		for k, vs := range p.Header {
			if strings.EqualFold(k, "Content-Disposition") {
				continue
			}
			for _, v := range vs {
				partHdrs = append(partHdrs, KVItem{Key: k, Value: v})
			}
		}

		name := p.FormName()
		fn := p.FileName()
		partCT := p.Header.Get("Content-Type")
		if fn != "" || isLikelyBinary(partCT, data) {
			if fn == "" {
				fn = "blob.bin"
			}
			out = append(out, MultipartItem{
				Type:       2,
				Name:       name,
				FileName:   fn,
				ContentB64: base64.StdEncoding.EncodeToString(data),
				Headers:    partHdrs,
			})
		} else {
			payload := string(data)
			tp := 0
			if strings.Contains(payload, "\n") {
				tp = 1
			}
			out = append(out, MultipartItem{
				Type:    tp,
				Name:    name,
				Payload: payload,
				Headers: partHdrs,
			})
		}
	}
	return out, len(out) > 0
}

func inferBinaryName(reqPath, mimeType string) string {
	base := path.Base(strings.Split(reqPath, "?")[0])
	if base != "" && base != "." && base != "/" {
		return base
	}
	if exts, _ := mime.ExtensionsByType(mimeType); len(exts) > 0 {
		return "request" + exts[0]
	}
	return "request.bin"
}

// WSConfigFromFlow 将抓包列表中的 WebSocket 会话转换为可编辑调试的 WSConfig。
// 自动将 http/https 转为 ws/wss，清洗瞬态升级头，并将 Sec-WebSocket-Protocol 抽离至 Subprotocols。
func WSConfigFromFlow(f *proxy.Flow, defaults RequestSettings) WSConfig {
	wsDef := DefaultWSSettings(defaults)
	if f == nil {
		return WSConfig{
			ID:       newUUIDv4(),
			Type:     "ws",
			Name:     "新建 WebSocket", // i18n-ignore: default ws sentinel
			Auth:     AuthSpec{Mode: "none"},
			Settings: wsDef,
		}
	}

	rawURL := strings.TrimSpace(f.URL)
	if rawURL == "" {
		scheme := strings.ToLower(strings.TrimSpace(f.Scheme))
		if scheme == "" {
			scheme = "wss"
		}
		rawURL = scheme + "://" + strings.TrimSpace(f.Host) + f.Path
	}

	var frag string
	if idx := strings.IndexByte(rawURL, '#'); idx >= 0 {
		frag = rawURL[idx+1:]
		rawURL = rawURL[:idx]
	}

	baseURL := rawURL
	var qItems []KVItem
	if idx := strings.IndexByte(rawURL, '?'); idx >= 0 {
		qStr := rawURL[idx+1:]
		baseURL = rawURL[:idx]
		for _, part := range strings.Split(qStr, "&") {
			if part == "" {
				continue
			}
			k, v, _ := strings.Cut(part, "=")
			qItems = append(qItems, KVItem{
				Key:   safeQueryUnescape(k),
				Value: safeQueryUnescape(v),
			})
		}
	}

	if low := strings.ToLower(baseURL); strings.HasPrefix(low, "https://") {
		baseURL = "wss://" + baseURL[len("https://"):]
	} else if strings.HasPrefix(low, "http://") {
		baseURL = "ws://" + baseURL[len("http://"):]
	}

	parsedBase, _ := url.Parse(baseURL)
	urlHost := ""
	if parsedBase != nil {
		urlHost = parsedBase.Host
	}

	var hdrs []KVItem
	var subprotos []string
	seenProto := map[string]bool{}
	for _, h := range f.ReqHeaders {
		k := strings.TrimSpace(h[0])
		v := h[1]
		if k == "" || strings.HasPrefix(k, ":") {
			continue
		}
		lowK := strings.ToLower(k)
		switch lowK {
		case "sec-websocket-key", "sec-websocket-version", "sec-websocket-extensions",
			"upgrade", "connection", "content-length":
			continue
		case "sec-websocket-protocol":
			for _, p := range strings.Split(v, ",") {
				p = strings.TrimSpace(p)
				if p != "" && !seenProto[p] {
					seenProto[p] = true
					subprotos = append(subprotos, p)
				}
			}
			continue
		case "host":
			if sameHost(v, urlHost, parsedBase) {
				continue
			}
		}
		hdrs = append(hdrs, KVItem{Key: k, Value: v})
	}

	name := baseURL
	if parsedBase != nil {
		if parsedBase.Path != "" && parsedBase.Path != "/" {
			name = parsedBase.Path
		} else if parsedBase.Host != "" {
			name = parsedBase.Host + parsedBase.Path
		}
	}

	id := "compose-ws-" + f.ID
	if strings.TrimSpace(f.ID) == "" {
		id = newUUIDv4()
	}

	return WSConfig{
		ID:           id,
		Type:         "ws",
		Name:         name,
		URL:          URLSpec{Base: baseURL, Fragment: frag, Query: qItems},
		Headers:      hdrs,
		Subprotocols: subprotos,
		Auth:         AuthSpec{Mode: "none"},
		Settings:     wsDef,
	}
}
