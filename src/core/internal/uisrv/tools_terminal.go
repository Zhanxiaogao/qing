package uisrv

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ---------------- 代理终端（curl 子集） ----------------

// terminalReq 是 /api/terminal/curl 的请求体。
type terminalReq struct {
	Cmd string `json:"cmd"`
}

// curlResult 是一次 curl 执行的回显。
type curlResult struct {
	Method      string      `json:"method"`
	URL         string      `json:"url"`
	Status      int         `json:"status"`
	StatusText  string      `json:"statusText"`
	Headers     [][2]string `json:"headers"`
	Body        string      `json:"body"`
	BodyB64     string      `json:"bodyB64,omitempty"`
	Truncated   bool        `json:"truncated"`
	DurationMs  int64       `json:"durationMs"`
	Size        int64       `json:"size"`
	ContentType string      `json:"contentType,omitempty"`
}

// handleTerminalCurl 执行 curl 子集命令。
//
// 支持的参数（与 curl 语义一致）：
//
// -X / --request 方法
// -H / --header 请求头（可多次）
// -d / --data / --data-raw / --data-binary 请求体
// -u / --user Basic 认证
// -k / --insecure 跳过 TLS 校验
// --compressed 接受压缩
// -F / --form 表单字段（仅文本字段，不支持 @file）
// -I / --head 只看响应头
//
// 明确不支持（遇到就报错，不静默忽略）：
//
// 管道 |、重定向 > >>、命令替换 $(...)、&& || ;、-o 输出到文件、@file 上传。
//
// 为什么不用 shell：把用户输入交给 shell 等于把整台机器交出去。
func (a *Server) handleTerminalCurl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var in terminalReq
	if !decodeJSONBody(w, r, 1<<20, &in) {
		return
	}
	res, err := runCurlSubset(in.Cmd)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
}

// runCurlSubset 解析并执行 curl 命令子集。
func runCurlSubset(raw string) (*curlResult, error) {
	args, err := splitCurlArgs(raw)
	if err != nil {
		return nil, err
	}
	if len(args) == 0 {
		return nil, fmt.Errorf("命令为空")
	}
	if args[0] != "curl" {
		return nil, fmt.Errorf("只支持 curl 命令，当前是 %q", args[0])
	}
	for _, a := range args {
		switch a {
		// （复核 P2#1）：splitCurlArgs 会把 `&&` 拆成两个 `&`、`>>` 拆成两个 `>`，
		// 所以这里必须**逐个单字符**列全，否则错误文案会误导（说「只支持一个 URL」而不是「不支持串接」）。
		case "|", ">", ">>", "<", "<<", "&", "&&", "||", ";":
			return nil, fmt.Errorf("不支持 shell 管道/重定向/串接（发现 %q）；请只发单条 curl", a)
		}
		if strings.Contains(a, "$(") || strings.Contains(a, "`") {
			return nil, fmt.Errorf("不支持命令替换 $(...) 或反引号")
		}
	}

	var method, user, targetURL string
	var headers [][2]string
	var bodyParts, formParts []string
	insecure, headOnly, useCompressed := false, false, false

	for i := 1; i < len(args); i++ {
		a := args[i]
		next := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("参数 %q 缺少值", a)
			}
			i++
			return args[i], nil
		}
		switch a {
		case "-X", "--request":
			v, e := next()
			if e != nil {
				return nil, e
			}
			method = v
		case "-H", "--header":
			v, e := next()
			if e != nil {
				return nil, e
			}
			k, val, ok := strings.Cut(v, ":")
			if !ok {
				return nil, fmt.Errorf("请求头格式应为 \"Name: value\"，实际 %q", v)
			}
			headers = append(headers, [2]string{strings.TrimSpace(k), strings.TrimSpace(val)})
		case "-d", "--data", "--data-raw", "--data-binary", "--data-ascii":
			v, e := next()
			if e != nil {
				return nil, e
			}
			if strings.HasPrefix(v, "@") {
				return nil, fmt.Errorf("不支持 @文件 上传（会把本机任意文件发出去）")
			}
			bodyParts = append(bodyParts, v)
		case "-F", "--form":
			v, e := next()
			if e != nil {
				return nil, e
			}
			if strings.Contains(v, "=@") || strings.Contains(v, "=<") {
				return nil, fmt.Errorf("不支持 -F 的文件上传（@file / <file）")
			}
			formParts = append(formParts, v)
		case "-u", "--user":
			v, e := next()
			if e != nil {
				return nil, e
			}
			user = v
		case "-k", "--insecure":
			insecure = true
		case "-I", "--head":
			headOnly = true
		case "--compressed":
			useCompressed = true
		case "-s", "--silent", "-S", "--show-error", "-v", "--verbose", "-L", "--location":
			// 无害开关，忽略
		case "-o", "--output", "-O", "--remote-name":
			return nil, fmt.Errorf("不支持输出到文件（-o / -O）")
		default:
			if strings.HasPrefix(a, "-") {
				return nil, fmt.Errorf("不支持的 curl 参数：%q", a)
			}
			if targetURL != "" {
				return nil, fmt.Errorf("只支持一个 URL，发现多个：%q 与 %q", targetURL, a)
			}
			targetURL = a
		}
	}
	if targetURL == "" {
		return nil, fmt.Errorf("缺少 URL")
	}
	if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
		targetURL = "http://" + targetURL
	}
	u, perr := url.Parse(targetURL)
	if perr != nil || u.Host == "" {
		return nil, fmt.Errorf("URL 无法解析：%q", targetURL)
	}

	body := strings.Join(bodyParts, "&")
	if len(formParts) > 0 {
		boundary := "----qingFormBoundary" + strconv.FormatInt(time.Now().UnixNano(), 36)
		var buf bytes.Buffer
		for _, f := range formParts {
			k, v, ok := strings.Cut(f, "=")
			if !ok {
				return nil, fmt.Errorf("-F 格式应为 name=value，实际 %q", f)
			}
			fmt.Fprintf(&buf, "--%s\r\nContent-Disposition: form-data; name=%q\r\n\r\n%s\r\n", boundary, k, v)
		}
		fmt.Fprintf(&buf, "--%s--\r\n", boundary)
		body = buf.String()
		headers = append(headers, [2]string{"Content-Type", "multipart/form-data; boundary=" + boundary})
	}

	if method == "" {
		if body != "" {
			method = http.MethodPost
		} else {
			method = http.MethodGet
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var reqBody io.Reader
	if body != "" {
		reqBody = strings.NewReader(body)
	}
	req, rerr := http.NewRequestWithContext(ctx, method, u.String(), reqBody)
	if rerr != nil {
		return nil, fmt.Errorf("构造请求失败：%w", rerr)
	}
	for _, h := range headers {
		req.Header.Add(h[0], h[1])
	}
	if user != "" {
		k, v := splitBasic(user)
		req.SetBasicAuth(k, v)
	}
	if useCompressed {
		req.Header.Set("Accept-Encoding", "gzip, deflate")
	}
	if headOnly {
		req.Method = http.MethodHead
	}

	client := &http.Client{
		// 明确不走系统代理：这是「代理终端」，用户要的是直连目标看真实响应。
		Transport: &http.Transport{
			Proxy:           nil,
			TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure, MinVersion: tls.VersionTLS12},
		},
		Timeout: 60 * time.Second,
	}

	t0 := time.Now()
	resp, derr := client.Do(req)
	if derr != nil {
		return nil, fmt.Errorf("请求失败：%w", derr)
	}
	defer resp.Body.Close()

	const maxBody = 1 << 20
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	truncated := len(bodyBytes) > maxBody
	if truncated {
		bodyBytes = bodyBytes[:maxBody]
	}
	res := &curlResult{
		Method:      method,
		URL:         u.String(),
		Status:      resp.StatusCode,
		StatusText:  strings.TrimSpace(strings.TrimPrefix(resp.Status, strconv.Itoa(resp.StatusCode))),
		DurationMs:  time.Since(t0).Milliseconds(),
		Size:        int64(len(bodyBytes)),
		Truncated:   truncated,
		ContentType: resp.Header.Get("Content-Type"),
	}
	for k, vs := range resp.Header {
		for _, v := range vs {
			res.Headers = append(res.Headers, [2]string{k, v})
		}
	}
	if isProbablyBinary(resp.Header.Get("Content-Type")) {
		res.BodyB64 = base64.StdEncoding.EncodeToString(bodyBytes)
	} else {
		res.Body = string(bodyBytes)
	}
	return res, nil
}

func splitBasic(s string) (string, string) {
	if k, v, ok := strings.Cut(s, ":"); ok {
		return k, v
	}
	return s, ""
}

func isProbablyBinary(ct string) bool {
	ct = strings.ToLower(ct)
	for _, p := range []string{"image/", "audio/", "video/", "application/octet-stream",
		"application/zip", "application/pdf", "font/"} {
		if strings.HasPrefix(ct, p) {
			return true
		}
	}
	return false
}

// splitCurlArgs 按 shell 风格切分参数（支持单双引号与反斜杠转义），
// 但**不执行**任何 shell 语义：管道/重定向等符号原样作为独立 token 交给上层拒绝。
func splitCurlArgs(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	var quote rune
	escaped := false
	hasToken := false
	for _, r := range s {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			hasToken = true
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			hasToken = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			cur.WriteRune(r)
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
			hasToken = true
		case ' ', '\t', '\n', '\r':
			if hasToken {
				out = append(out, cur.String())
				cur.Reset()
				hasToken = false
			}
		case '|', '>', '<', ';', '&':
			if hasToken {
				out = append(out, cur.String())
				cur.Reset()
				hasToken = false
			}
			out = append(out, string(r))
		default:
			cur.WriteRune(r)
			hasToken = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("引号未闭合")
	}
	if hasToken {
		out = append(out, cur.String())
	}
	return out, nil
}
