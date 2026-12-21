package uisrv

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// maxDecodedBodyBytes 是「解码后正文」的下发上限（64MB）。
//
// 为什么必须有上限：落盘文件最多可达数百 MB，而 gzip/br 解压后还可能更大
// （压缩炸弹）。图片预览实际用不了这么大，超限就明确回 413，让前端提示
// 「图片过大，请另存为」，而不是把服务端内存吃满。
const maxDecodedBodyBytes = 64 << 20

// handleFlowBodyDecoded 下发「按 Content-Encoding 解码后的完整正文」。
//
// 默认服务于响应体（响应 spool）；`?side=req` 时服务请求体（ 起优先读
// 请求体 spool 文件，小请求回落内存副本 —— 见 handleFlowReqBodyDecoded）。
//
// 为什么单开一个端点：handleFlowBody 下发的是落盘文件里的**传输态**字节
// （压缩的仍压缩，见其注释），而图片预览 / 复制图片 / 另存为需要的是解码后的
// 图片字节 —— 浏览器（WebView2）解不了 brotli，只能由内核代劳。
func (a *Server) handleFlowBodyDecoded(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	f := a.srv.FlowByID(id)
	if f == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("side")), "req") {
		a.handleFlowReqBodyDecoded(w, r, f)
		return
	}
	var body []byte
	if path, ok := a.srv.BodyFilePath(id); ok {
		b, status, msg := decodeSpooledBody(path, headerValue(f.RespHeaders, "Content-Encoding"))
		if status != http.StatusOK {
			writeJSON(w, status, map[string]string{"error": msg})
			return
		}
		body = b
	} else {
		b, status, msg, ok := responseMemoryDecodedBytes(f)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error":  a.tReq(r, i18n.KeyCoreBodyNoResp),
				"reason": "no_body_file",
			})
			return
		}
		if status != http.StatusOK {
			writeJSON(w, status, map[string]string{"error": msg})
			return
		}
		body = b
	}
	ct := resolvePreviewContentType(f.RespContentType, headerValue(f.RespHeaders, "Content-Type"), f.URL, f.Path)
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

func responseMemoryDecodedBytes(f *proxy.Flow) ([]byte, int, string, bool) {
	if f == nil {
		return nil, http.StatusNotFound, "", false
	}
	if f.RespBodyBase64 != "" {
		raw, err := base64.StdEncoding.DecodeString(f.RespBodyBase64)
		if err != nil {
			return nil, http.StatusUnprocessableEntity, i18n.TActive(i18n.KeyCoreErrRespBase64Fail), true
		}
		ct := strings.ToLower(strings.TrimSpace(f.RespContentType))
		if ct == "" {
			ct = strings.ToLower(strings.TrimSpace(headerValue(f.RespHeaders, "Content-Type")))
		}
		if strings.HasPrefix(ct, "image/") {
			return raw, http.StatusOK, "", true
		}
		b, status, msg := decodeRawBody(raw, headerValue(f.RespHeaders, "Content-Encoding"))
		return b, status, msg, true
	}
	if f.RespBody != "" {
		return []byte(f.RespBody), http.StatusOK, "", true
	}
	if f.RespBodySize == 0 && f.RespBodyFile == "" && f.RespBodyOmitted == "" {
		return []byte{}, http.StatusOK, "", true
	}
	return nil, http.StatusNotFound, "", false
}

// serveRespBodyFromMemory 下发内存副本里的响应字节。
//
// 用于「没有落盘正文」的会话：导入文件标签、旧历史批次，以及大响应落盘关闭时的
// 小响应。图片等二进制走 RespBodyBase64 才能逐字节还原，因此优先它。
func serveRespBodyFromMemory(w http.ResponseWriter, f *proxy.Flow) {
	if f == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	var raw []byte
	if f.RespBodyBase64 != "" {
		b, err := base64.StdEncoding.DecodeString(f.RespBodyBase64)
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": i18n.TActive(i18n.KeyCoreErrRespBase64Fail)})
			return
		}
		raw = b
	} else {
		raw = []byte(f.RespBody)
	}
	ct := resolvePreviewContentType("", f.RespContentType, f.URL, f.Path)
	if strings.TrimSpace(ct) == "" {
		ct = headerValue(f.RespHeaders, "Content-Type")
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
	_, _ = w.Write(raw)
}

func resolvePreviewContentType(primary, headerCT, rawURL, rawPath string) string {
	for _, cand := range []string{primary, headerCT} {
		if s := strings.TrimSpace(cand); s != "" {
			return s
		}
	}
	ext := strings.ToLower(filepath.Ext(strings.SplitN(rawPath, "?", 2)[0]))
	if ext == "" && rawURL != "" {
		ext = strings.ToLower(filepath.Ext(strings.SplitN(rawURL, "?", 2)[0]))
	}
	switch ext {
	case ".pdf":
		return "application/pdf"
	case ".svg":
		return "image/svg+xml"
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".md", ".markdown":
		return "text/markdown; charset=utf-8"
	case ".xml", ".rss", ".atom":
		return "application/xml; charset=utf-8"
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".ogv":
		return "video/ogg"
	case ".mov":
		return "video/quicktime"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".ogg", ".oga":
		return "audio/ogg"
	case ".flac":
		return "audio/flac"
	case ".aac":
		return "audio/aac"
	case ".m4a":
		return "audio/mp4"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	default:
		return "application/octet-stream"
	}
}

// handleFlowReqBodyDecoded 下发请求体原始字节（按 Content-Encoding 解码）。
//
// （去截断）：**优先读请求体落盘全文**（bodyspool 的 reqKey 文件，
// 与响应侧同一个 bodies 目录）——大上传、请求图片从此完整。只有「没到落盘门槛的
// 小请求」才回落到内存副本（那时副本本来就是完整的）。
// 内存回退路径仍可能截断（旧会话/落盘失败），此时用 X-Qing-Body-Truncated 如实告知。
func (a *Server) handleFlowReqBodyDecoded(w http.ResponseWriter, r *http.Request, f *proxy.Flow) {
	if path, ok := a.srv.ReqBodyFilePath(f.ID); ok {
		enc := headerValue(f.ReqHeaders, "Content-Encoding")
		body, status, msg := decodeSpooledBody(path, enc)
		if status != http.StatusOK {
			writeJSON(w, status, map[string]string{"error": msg})
			return
		}
		ct := resolvePreviewContentType("", headerValue(f.ReqHeaders, "Content-Type"), f.URL, f.Path)
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Content-Disposition", "inline")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Qing-Body-Captured", strconv.FormatInt(f.ReqBodyFileSize, 10))
		if f.ReqBodyFileCapped {
			// 撞上单文件落盘上限（默认 512MB）——如实标记，不假装完整。
			w.Header().Set("X-Qing-Body-Truncated", "1")
			if f.ReqBodySize > 0 {
				w.Header().Set("X-Qing-Body-Total", strconv.Itoa(f.ReqBodySize))
			}
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
		return
	}
	// 没有落盘文件（小请求，内存副本本来就完整）⇒ 内存副本
	serveReqBodyFromMemoryReq(w, r, f)
}

// serveReqBodyFromMemory 用 Flow 里的内存副本（ReqBody/ReqBodyBase64/ReqBodyRawB64）
// 下发请求体字节 —— 实时会话的旧数据与历史会话（没有 req.bin 时）共用这条回退路径。
func serveReqBodyFromMemory(w http.ResponseWriter, f *proxy.Flow) {
	serveReqBodyFromMemoryReq(w, nil, f)
}

func serveReqBodyFromMemoryReq(w http.ResponseWriter, r *http.Request, f *proxy.Flow) {
	raw, fromBase64, ok := requestRawBytes(f)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{
			"error":  i18n.TActive(i18n.KeyCoreBodyNoReq),
			"reason": "no_request_bytes",
		})
		return
	}
	serveReqBodyFromRaw(w, r, f, raw, fromBase64)
}

// serveReqBodyFromRaw 下发一段请求体原始字节（按 Content-Encoding 解码 + 截断头）。
func serveReqBodyFromRaw(w http.ResponseWriter, r *http.Request, f *proxy.Flow, raw []byte, fromBase64 bool) {
	enc := ""
	if fromBase64 {
		enc = headerValue(f.ReqHeaders, "Content-Encoding")
	}
	body, status, msg := decodeRawBody(raw, enc)
	if status != http.StatusOK {
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	ct := resolvePreviewContentType("", headerValue(f.ReqHeaders, "Content-Type"), f.URL, f.Path)
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", "inline")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Qing-Body-Captured", strconv.Itoa(len(raw)))
	if total := contentLengthHeader(f.ReqHeaders); total > 0 && int64(len(raw)) < total {
		w.Header().Set("X-Qing-Body-Truncated", "1")
		w.Header().Set("X-Qing-Body-Total", strconv.FormatInt(total, 10))
	} else if f.ReqTruncated {
		w.Header().Set("X-Qing-Body-Truncated", "1")
		if total > 0 {
			w.Header().Set("X-Qing-Body-Total", strconv.FormatInt(total, 10))
		}
	}
	if r != nil {
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

// requestRawBytes 按「原始字节优先」取请求体：
// - ReqBodyBase64（multipart 原始字节）→ ReqBodyRawB64（非法 UTF-8/压缩体）
// - 只有 ReqBody 文本时返回文本本身，并标记 fromBase64=false（避免二次解码）
func requestRawBytes(f *proxy.Flow) (raw []byte, fromBase64 bool, ok bool) {
	if f == nil {
		return nil, false, false
	}
	for _, b64 := range []string{f.ReqBodyBase64, f.ReqBodyRawB64} {
		if b64 == "" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(b64)
		if err == nil {
			return b, true, true
		}
	}
	if f.ReqBody != "" {
		return []byte(f.ReqBody), false, true
	}
	return nil, false, false
}

// contentLengthHeader 读取 Content-Length（不存在/非法时为 0）。
func contentLengthHeader(headers [][2]string) int64 {
	if v := strings.TrimSpace(headerValue(headers, "Content-Length")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

// decodeSpooledBody 读取落盘正文并按 Content-Encoding 解码。
// 返回 (body, httpStatus, errMsg)：status == 200 表示成功；否则 errMsg 说明原因。
//
// 独立成函数是为了能脱离 HTTP 直接单测（临时文件 + 三种编码 + 超限）。
func decodeSpooledBody(path, contentEncoding string) ([]byte, int, string) {
	enc := strings.TrimSpace(contentEncoding)
	fh, err := os.Open(path)
	if err != nil {
		return nil, http.StatusNotFound, i18n.TActive(i18n.KeyCoreBodyReadSpoolFail)
	}
	defer fh.Close()
	if enc == "" {
		if st, serr := fh.Stat(); serr == nil && st.Size() > maxDecodedBodyBytes {
			return nil, http.StatusRequestEntityTooLarge,
				i18n.TActive(i18n.KeyCoreBodyTooLarge, "size", humanBytes(st.Size()), "limit", humanBytes(maxDecodedBodyBytes))
		}
	}
	raw, err := io.ReadAll(io.LimitReader(fh, maxDecodedBodyBytes+1))
	if err != nil {
		return nil, http.StatusNotFound, i18n.TActive(i18n.KeyCoreBodyReadSpoolFail)
	}
	if enc == "" && len(raw) > maxDecodedBodyBytes {
		return nil, http.StatusRequestEntityTooLarge,
			i18n.TActive(i18n.KeyCoreBodyTooLarge, "size", humanBytes(int64(len(raw))), "limit", humanBytes(maxDecodedBodyBytes))
	}
	return decodeRawBody(raw, contentEncoding)
}

// decodeRawBody 对一段原始字节按 Content-Encoding 解码（响应 spool 与请求体共用）。
func decodeRawBody(raw []byte, contentEncoding string) ([]byte, int, string) {
	enc := strings.TrimSpace(contentEncoding)
	if enc == "" {
		if len(raw) > maxDecodedBodyBytes {
			return nil, http.StatusRequestEntityTooLarge,
				i18n.TActive(i18n.KeyCoreBodyTooLarge, "size", humanBytes(int64(len(raw))), "limit", humanBytes(maxDecodedBodyBytes))
		}
		return raw, http.StatusOK, ""
	}
	b, err := proxy.DecodeBodyBytes(raw, enc, maxDecodedBodyBytes)
	if err == nil {
		return b, http.StatusOK, ""
	}
	if errors.Is(err, proxy.ErrBodyTooLarge) {
		return nil, http.StatusRequestEntityTooLarge,
			i18n.TActive(i18n.KeyCoreBodyDecodedTooLarge, "enc", enc, "limit", humanBytes(maxDecodedBodyBytes))
	}
	if errors.Is(err, proxy.ErrNoContentEncoding) {
		return raw, http.StatusOK, ""
	}
	return nil, http.StatusUnprocessableEntity, i18n.TActive(i18n.KeyCoreBodyDecodeFail, "enc", enc)
}
