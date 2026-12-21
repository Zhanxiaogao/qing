package uisrv

// 脚本管理与运行环境的辅助 API。
//
// 端点：
//
// GET /api/script/env 读「脚本环境」+ 检测结果（python / node 版本）
// PUT /api/script/env 保存 python / node 解释器路径（空 = 走 PATH）
// GET /api/script/file?name=x 读脚本文件（受管目录 配置目录/scripts/）
// PUT /api/script/file 写脚本文件 {name, content}
// GET /api/script/tpl 读「我的模板」
// PUT /api/script/tpl 保存「我的模板」{items:[{id,name,code,updated}]}
//
// 为什么脚本文件走接口而不是让编辑器直接写盘：
// 界面跑在 WebView2 里，没有文件系统权限；而且受管目录能保证「脚本文件都在一处」，
// 规则里只存相对名，换机器/迁移配置目录时不会断链。
//
// 安全边界：名字只接受单层文件名 + 白名单扩展名，解析后的绝对路径必须仍在 scripts/ 内，
// 否则一个 name=../../config.json 就能覆盖配置（这是本文件最需要注意的一条）。

import (
	"qing/core/internal/i18n"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"qing/core/internal/proxy"
)

const (
	scriptFileMaxBytes = 1 << 20 // 单个脚本 1MB，远超正常脚本体积
	scriptTplFileName  = "script-templates.json"
)

// scriptDir 返回受管的脚本目录（配置目录/scripts）。
func (a *Server) scriptDir() string {
	dir := filepath.Dir(a.configPath)
	if dir == "" || dir == "." {
		return "scripts"
	}
	return filepath.Join(dir, "scripts")
}

// scriptFileName 校验并返回安全文件名；不合法返回空串。
func scriptFileName(raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" || len(name) > 128 {
		return ""
	}
	// 只允许单层文件名：含分隔符 / 盘符 / 上跳一律拒绝。
	if strings.ContainsAny(name, `/\:*?"<>|`) || strings.Contains(name, "..") {
		return ""
	}
	if filepath.Base(name) != name {
		return ""
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".py", ".js", ".mjs", ".cjs", ".txt":
		return name
	}
	return ""
}

type scriptFileReq struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

func (a *Server) handleScriptFile(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		name := scriptFileName(r.URL.Query().Get("name"))
		if name == "" {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrScriptBadName), 400)
			return
		}
		p := filepath.Join(a.scriptDir(), name)
		data, err := os.ReadFile(p)
		if err != nil {
			writeJSON(w, 200, map[string]any{"name": name, "content": "", "exists": false})
			return
		}
		writeJSON(w, 200, map[string]any{"name": name, "content": string(data), "exists": true})
	case "PUT", "POST":
		raw, err := io.ReadAll(io.LimitReader(r.Body, scriptFileMaxBytes+64<<10))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), 400)
			return
		}
		var in scriptFileReq
		if err := json.Unmarshal(raw, &in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), 400)
			return
		}
		name := scriptFileName(in.Name)
		if name == "" {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrScriptBadNameExt), 400)
			return
		}
		if len(in.Content) > scriptFileMaxBytes {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrScriptTooLarge), 400)
			return
		}
		dir := a.scriptDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrScriptMkdirFail, "err", err.Error()), 500)
			return
		}
		p := filepath.Join(dir, name)
		// 双保险：即便名字校验被绕过，也不许写出 scripts/。
		if rel, err := filepath.Rel(dir, p); err != nil || strings.HasPrefix(rel, "..") {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrScriptBadPath), 400)
			return
		}
		if err := os.WriteFile(p, []byte(in.Content), 0o644); err != nil {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrScriptWriteFail, "err", err.Error()), 500)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": name, "path": p})
	default:
		http.Error(w, "method not allowed", 405)
	}
}

// ---------- 脚本环境 ----------

type scriptEnvInfo struct {
	Python        string `json:"python"`
	Node          string `json:"node"`
	PythonVersion string `json:"pythonVersion,omitempty"`
	NodeVersion   string `json:"nodeVersion,omitempty"`
	PythonPath    string `json:"pythonPath,omitempty"`
	NodePath      string `json:"nodePath,omitempty"`
	PythonError   string `json:"pythonError,omitempty"`
	NodeError     string `json:"nodeError,omitempty"`
}

// probeInterpreter 跑 `<exe> --version` 取版本；exe 为空表示走 PATH 的默认名。
func probeInterpreter(exe, fallback string) (path, version, errText string) {
	target := strings.TrimSpace(exe)
	if target == "" {
		target = fallback
	}
	// 用户填的是绝对路径时不查 PATH；只填名字时才解析。
	if resolved, err := exec.LookPath(target); err == nil {
		path = resolved
	} else if filepath.IsAbs(target) {
		path = target
	} else {
		return "", "", i18n.TActive(i18n.KeyCoreErrNotInPath, "target", target)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return path, "", truncateText(msg, 200)
	}
	// `python --version` 走 stdout，老版本走 stderr；CombinedOutput 都收。
	return path, strings.TrimSpace(string(out)), ""
}

func (a *Server) handleScriptEnv(w http.ResponseWriter, r *http.Request) {
	cfg := a.srv.ExtConfig()
	switch r.Method {
	case "GET":
		info := scriptEnvInfo{Python: cfg.ScriptEnv.Python, Node: cfg.ScriptEnv.Node}
		info.PythonPath, info.PythonVersion, info.PythonError = probeInterpreter(cfg.ScriptEnv.Python, "python")
		info.NodePath, info.NodeVersion, info.NodeError = probeInterpreter(cfg.ScriptEnv.Node, "node")
		writeJSON(w, 200, info)
	case "PUT", "POST":
		var in struct {
			Python string `json:"python"`
			Node   string `json:"node"`
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), 400)
			return
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), 400)
			return
		}
		py := strings.TrimSpace(in.Python)
		nd := strings.TrimSpace(in.Node)
		// 只做基本防呆：允许空（走 PATH）或绝对路径。不做「文件必须存在」的强校验 ——
		// 用户可能先填好、再把解释器拷过来（与脚本文件那条同样的取舍）。
		if py != "" && strings.ContainsAny(py, "\r\n") {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrScriptPythonBad), 400)
			return
		}
		if nd != "" && strings.ContainsAny(nd, "\r\n") {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrScriptNodeBad), 400)
			return
		}
		next := proxyExtConfigClone(cfg)
		next.ScriptEnv.Python = py
		next.ScriptEnv.Node = nd
		a.srv.SetExtConfig(next)
		writeJSON(w, 200, map[string]any{"ok": true, "python": py, "node": nd})
	default:
		http.Error(w, "method not allowed", 405)
	}
}

// ---------- 我的模板 ----------

type scriptTemplate struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Code    string `json:"code"`
	Updated string `json:"updated,omitempty"`
}

func (a *Server) scriptTplPath() string {
	dir := filepath.Dir(a.configPath)
	if dir == "" || dir == "." {
		return scriptTplFileName
	}
	return filepath.Join(dir, scriptTplFileName)
}

func (a *Server) handleScriptTpl(w http.ResponseWriter, r *http.Request) {
	path := a.scriptTplPath()
	switch r.Method {
	case "GET":
		items := []scriptTemplate{}
		if data, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(data, &items)
		}
		if items == nil {
			items = []scriptTemplate{}
		}
		writeJSON(w, 200, map[string]any{"items": items})
	case "PUT", "POST":
		var in struct {
			Items []scriptTemplate `json:"items"`
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			http.Error(w, "read body: "+err.Error(), 400)
			return
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			http.Error(w, "invalid json: "+err.Error(), 400)
			return
		}
		if in.Items == nil {
			in.Items = []scriptTemplate{}
		}
		data, _ := json.MarshalIndent(in.Items, "", "  ")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrMkdirFail, "err", err.Error()), 500)
			return
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrScriptWriteFail, "err", err.Error()), 500)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "items": in.Items})
	default:
		http.Error(w, "method not allowed", 405)
	}
}

// proxyExtConfigClone 复制一份 ExtConfig，避免改到共享快照（ExtConfig 已返回副本，
// 这里再克隆一次是为了让调用点读起来不会误解成「在原对象上改」）。
func proxyExtConfigClone(c *proxy.ExtConfig) *proxy.ExtConfig {
	if c == nil {
		return &proxy.ExtConfig{}
	}
	cp := *c
	if cp.MirrorFolders != nil {
		cp.MirrorFolders = append([]string(nil), cp.MirrorFolders...)
	}
	if cp.ScriptFolders != nil {
		cp.ScriptFolders = append([]string(nil), cp.ScriptFolders...)
	}
	return &cp
}
