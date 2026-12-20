package rest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

// RunExtracts 执行可视化后置提取规则，返回提取到的变量值并写回环境存储。
func RunExtracts(store *Store, rules []ExtractRule, res *SendResult) map[string]string {
	if len(rules) == 0 || res == nil {
		return nil
	}
	extracted := make(map[string]string)
	for _, r := range rules {
		if !r.Enabled || strings.TrimSpace(r.VarName) == "" || strings.TrimSpace(r.Expr) == "" {
			continue
		}
		val, ok := evalExtractRule(r, res)
		if !ok {
			continue
		}
		extracted[r.VarName] = val
		if store != nil {
			_ = store.SetVar(r.VarName, val, r.TargetEnv)
		}
	}
	if len(extracted) == 0 {
		return nil
	}
	return extracted
}

func evalExtractRule(r ExtractRule, res *SendResult) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(r.Source)) {
	case "jsonpath":
		var doc interface{}
		if err := json.Unmarshal([]byte(res.Body), &doc); err != nil {
			return "", false
		}
		v, ok := lookupJSONPath(doc, r.Expr)
		if !ok {
			return "", false
		}
		switch t := v.(type) {
		case string:
			return t, true
		case float64:
			return strconv.FormatFloat(t, 'f', -1, 64), true
		case bool:
			return strconv.FormatBool(t), true
		case nil:
			return "null", true
		default:
			b, err := json.Marshal(t)
			if err != nil {
				return "", false
			}
			return string(b), true
		}
	case "regex":
		re, err := regexp.Compile(r.Expr)
		if err != nil {
			return "", false
		}
		m := re.FindStringSubmatch(res.Body)
		if len(m) == 0 {
			return "", false
		}
		if len(m) > 1 {
			return m[1], true
		}
		return m[0], true
	case "header":
		target := strings.TrimSpace(r.Expr)
		for _, h := range res.Headers {
			if strings.EqualFold(h[0], target) {
				return h[1], true
			}
		}
		return "", false
	case "cookie":
		target := strings.TrimSpace(r.Expr)
		hdr := http.Header{}
		for _, h := range res.Headers {
			if strings.EqualFold(h[0], "Set-Cookie") {
				hdr.Add("Set-Cookie", h[1])
			}
		}
		for _, c := range (&http.Response{Header: hdr}).Cookies() {
			if c.Name == target {
				return c.Value, true
			}
		}
		return "", false
	}
	return "", false
}

// lookupJSONPath 支持 $.a.b[0].c / data.token / $.["x-key"] 路径。
func lookupJSONPath(doc interface{}, path string) (interface{}, bool) {
	p := strings.TrimSpace(path)
	p = strings.TrimPrefix(p, "$")
	p = strings.TrimPrefix(p, ".")
	if p == "" {
		return doc, true
	}
	tokens := parseJSONPathTokens(p)
	cur := doc
	for _, tok := range tokens {
		if tok.isIndex {
			arr, ok := cur.([]interface{})
			if !ok || tok.index < 0 || tok.index >= len(arr) {
				return nil, false
			}
			cur = arr[tok.index]
		} else {
			m, ok := cur.(map[string]interface{})
			if !ok {
				return nil, false
			}
			val, exists := m[tok.key]
			if !exists {
				return nil, false
			}
			cur = val
		}
	}
	return cur, true
}

type jpToken struct {
	key     string
	index   int
	isIndex bool
}

func parseJSONPathTokens(p string) []jpToken {
	var out []jpToken
	i := 0
	n := len(p)
	for i < n {
		if p[i] == '.' {
			i++
			continue
		}
		if p[i] == '[' {
			end := strings.IndexByte(p[i:], ']')
			if end < 0 {
				break
			}
			inner := strings.TrimSpace(p[i+1 : i+end])
			if (strings.HasPrefix(inner, `"`) && strings.HasSuffix(inner, `"`)) ||
				(strings.HasPrefix(inner, `'`) && strings.HasSuffix(inner, `'`)) {
				out = append(out, jpToken{key: inner[1 : len(inner)-1]})
			} else if idx, err := strconv.Atoi(inner); err == nil {
				out = append(out, jpToken{index: idx, isIndex: true})
			} else {
				out = append(out, jpToken{key: inner})
			}
			i += end + 1
			continue
		}
		start := i
		for i < n && p[i] != '.' && p[i] != '[' {
			i++
		}
		if i > start {
			out = append(out, jpToken{key: p[start:i]})
		}
	}
	return out
}

type scriptPayload struct {
	Phase   string            `json:"phase"`
	Env     map[string]string `json:"env"`
	Request *struct {
		Method  string      `json:"method"`
		URL     string      `json:"url"`
		Headers [][2]string `json:"headers"`
		Body    string      `json:"body"`
	} `json:"request,omitempty"`
	Response *struct {
		StatusCode int         `json:"statusCode"`
		Headers    [][2]string `json:"headers"`
		Body       string      `json:"body"`
	} `json:"response,omitempty"`
}

type scriptResult struct {
	Abort   bool              `json:"abort,omitempty"`
	EnvSet  map[string]string `json:"envSet,omitempty"`
	Logs    []string          `json:"logs,omitempty"`
	Method  string            `json:"method,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers [][2]string       `json:"headers,omitempty"`
	Body    *string           `json:"body,omitempty"`
}

const pyScriptRunner = `import json, sys, io
_buf = io.StringIO()
_orig_stdout = sys.stdout
sys.stdout = _buf
payload = json.loads(sys.stdin.read())
env = dict(payload.get("env") or {})
env_set = {}
class _EnvDict(dict):
    def __setitem__(self, k, v):
        s = "" if v is None else str(v)
        super().__setitem__(k, s)
        env_set[k] = s
class _Ctx:
    def __init__(self):
        self.env = _EnvDict(env)
        self.shared = {}
class _Msg:
    def __init__(self, d):
        self._d = d
        self.method = d.get("method", "")
        self.url = d.get("url", "")
        self.status_code = d.get("statusCode", 0)
        self.code = self.status_code
        self.headers = {k: v for k, v in (d.get("headers") or [])}
        self.body = d.get("body", "")
user_code = payload.get("code", "")
ns = {}
exec(compile(user_code, "<qing-rest-script>", "exec"), ns)
ctx = _Ctx()
abort = False
if payload["phase"] == "request" and "onRequest" in ns:
    msg = _Msg(payload["request"])
    ret = ns["onRequest"](ctx, msg)
    if ret is None:
        abort = True
    else:
        out_hdrs = [[str(k), str(v)] for k, v in (ret.headers.items() if isinstance(ret.headers, dict) else ret.headers)]
        res = {"abort": False, "envSet": env_set, "logs": [l for l in _buf.getvalue().splitlines() if l], "method": ret.method, "url": ret.url, "headers": out_hdrs, "body": str(ret.body)}
        _orig_stdout.write(json.dumps(res, ensure_ascii=False))
        sys.exit(0)
elif payload["phase"] == "response" and "onResponse" in ns:
    msg = _Msg(payload["response"])
    ret = ns["onResponse"](ctx, msg)
    if ret is None:
        abort = True
    else:
        out_hdrs = [[str(k), str(v)] for k, v in (ret.headers.items() if isinstance(ret.headers, dict) else ret.headers)]
        res = {"abort": False, "envSet": env_set, "logs": [l for l in _buf.getvalue().splitlines() if l], "headers": out_hdrs, "body": str(ret.body)}
        _orig_stdout.write(json.dumps(res, ensure_ascii=False))
        sys.exit(0)
res = {"abort": abort, "envSet": env_set, "logs": [l for l in _buf.getvalue().splitlines() if l]}
_orig_stdout.write(json.dumps(res, ensure_ascii=False))
`

// RunRestScript 执行内联 Python 脚本（支持 onRequest/onResponse 钩子）。
func RunRestScript(ctx context.Context, env proxy.ScriptEnv, phase, code string, in scriptPayload) (scriptResult, error) {
	var out scriptResult
	if strings.TrimSpace(code) == "" {
		return out, nil
	}
	py := strings.TrimSpace(env.Python)
	if py == "" {
		for _, cand := range []string{"python3", "python", "py"} {
			if p, err := exec.LookPath(cand); err == nil {
				py = p
				break
			}
		}
	}
	if py == "" {
		return out, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreRestScNoPython))
	}

	runnerFile, err := os.CreateTemp("", "qing-rest-runner-*.py")
	if err != nil {
		return out, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestScTmpCreate, "err", err), err)
	}
	runnerPath := runnerFile.Name()
	defer os.Remove(runnerPath)
	if _, err := runnerFile.WriteString(pyScriptRunner); err != nil {
		_ = runnerFile.Close()
		return out, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestScTmpWrite, "err", err), err)
	}
	if err := runnerFile.Close(); err != nil {
		return out, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestScTmpClose, "err", err), err)
	}

	runCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	rawReq := map[string]interface{}{
		"phase":    in.Phase,
		"env":      in.Env,
		"code":     code,
		"request":  in.Request,
		"response": in.Response,
	}
	bodyBytes, err := json.Marshal(rawReq)
	if err != nil {
		return out, err
	}

	cmd := exec.CommandContext(runCtx, py, runnerPath)
	cmd.Env = append(os.Environ(), "QING_SCRIPT=1", "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	cmd.Stdin = bytes.NewReader(bodyBytes)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return out, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreRestScExecFail, "msg", msg))
	}
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &out); err != nil {
		return out, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreRestScOutParse, "err", err), err)
	}
	return out, nil
}
