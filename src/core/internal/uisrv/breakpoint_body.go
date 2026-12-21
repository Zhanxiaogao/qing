package uisrv

// 断点正文的按需读取 / 替换。
//
// 为什么单独开端点而不塞进 /api/breakpoints/pending：
// 以前 pending 每 600ms 把**整段转义文本**重发一次（512KB 图片 → 约 2.6MB/帧），
// 挂起 60 秒就一直在搬。现在 pending 只给元数据，字节由前端在用户真的要看/换时
// 才来取；换图/换文件也走这里（octet-stream，绕开 JSON 的 base64 4/3 膨胀与 8MB 上限）。

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// BreakpointUploadLimitJSON 是「换图/换文件」请求体的上限：
// base64 后约 4/3 膨胀，给 64MB 原始字节留出余量。
const BreakpointUploadLimitJSON int64 = 96 << 20

// handleBreakpointBody 读取 / 替换 / 撤销某条挂起项的一段正文。
//
// GET ?id=&side=req|resp&part=N 取该段字节（part=-1 为整包；有替换时返回替换后的内容）
// POST ?id=&side=&part=N&filename=&ct= body 为原始字节
// DELETE ?id=&side=&part=N 撤销替换
func (a *Server) handleBreakpointBody(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id := q.Get("id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	side := q.Get("side")
	if side != "resp" {
		side = "req"
	}
	part := -1
	if v := q.Get("part"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < -1 {
			http.Error(w, "invalid part", http.StatusBadRequest)
			return
		}
		part = n
	}

	switch r.Method {
	case http.MethodGet:
		if q.Get("as") == "text" {
			txt, trunc, err := a.srv.PendingBodyText(id, side, part, 64<<10)
			if err != nil {
				writeBpBodyErr(w, err)
				return
			}
			if trunc {
				txt += "\n" + a.tReq(r, i18n.KeyCoreBpTruncatedNote)
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = io.WriteString(w, txt)
			return
		}
		data, ct, err := a.srv.PendingBodyBytes(id, side, part)
		if err != nil {
			writeBpBodyErr(w, err)
			return
		}
		if ct == "" {
			ct = "application/octet-stream"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)

	case http.MethodPost:
		// 注意：本程序的写接口统一由 csrfGuard 要求 Content-Type: application/json
		// （见 uisrv.go），所以这里收 JSON + base64 而不是 octet-stream。
		// 一次性上传多 1/3 字节可以接受；轮询那条热路径早已不走 base64。
		var req struct {
			Data        string `json:"data"`
			Filename    string `json:"filename"`
			ContentType string `json:"contentType"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, BreakpointUploadLimitJSON)).Decode(&req); err != nil {
			http.Error(w, "invalid json: "+err.Error(), http.StatusBadRequest)
			return
		}
		data, err := base64.StdEncoding.DecodeString(req.Data)
		if err != nil {
			http.Error(w, "invalid base64: "+err.Error(), http.StatusBadRequest)
			return
		}
		if int64(len(data)) > proxy.BreakpointCaptureLimit {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		p, err := a.srv.SetPendingBody(id, side, part, data, req.Filename, req.ContentType)
		if err != nil {
			writeBpBodyErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]interface{}{"status": "ok", "part": p})

	case http.MethodDelete:
		if err := a.srv.ClearPendingBody(id, side, part); err != nil {
			writeBpBodyErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok"})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// writeBpBodyErr 把 proxy 侧的错误映射成合适的 HTTP 状态。
// 「挂起项已消失」必须是 409 —— 否则用户会以为自己的接图生效了，实际请求早已放行。
func writeBpBodyErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, proxy.ErrPendingGone):
		writeJSON(w, 409, map[string]string{"status": "gone", "message": i18n.TActive(i18n.KeyCoreBpGone)})
	case errors.Is(err, proxy.ErrBodyPartRange), errors.Is(err, proxy.ErrNoSuchPart):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
