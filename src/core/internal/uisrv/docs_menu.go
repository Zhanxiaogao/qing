package uisrv

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func docsFolderForExecutable(executable string) string {
	dir := filepath.Dir(executable)
	candidates := []string{filepath.Join(dir, "docs")}
	parent := filepath.Dir(dir)
	if filepath.Base(dir) == "本体" {
		module, err := os.ReadFile(filepath.Join(parent, "core", "go.mod"))
		if err == nil && strings.TrimSpace(strings.SplitN(string(module), "\n", 2)[0]) == "module qing/core" {
			candidates = append(candidates, filepath.Join(parent, "docs"))
		}
	}
	for _, candidate := range candidates {
		info, err := os.Lstat(candidate)
		if err != nil || !info.IsDir() {
			continue
		}
		entries, err := os.ReadDir(candidate)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			ext := strings.ToLower(filepath.Ext(entry.Name()))
			if ext != ".md" && ext != ".html" && ext != ".pdf" {
				continue
			}
			info, err := entry.Info()
			if err == nil && info.Mode().IsRegular() && info.Size() > 0 {
				return candidate
			}
		}
	}
	return ""
}

func (a *Server) handleDocsFolder(w http.ResponseWriter, r *http.Request) {
	executable, err := os.Executable()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": false, "reason": "无法确定程序目录"})
		return
	}
	a.handleDocsFolderAt(w, r, executable)
}

func (a *Server) handleDocsFolderAt(w http.ResponseWriter, r *http.Request, executable string) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "只支持 GET 和 POST"})
		return
	}
	hook := currentRevealHook()
	if hook == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": false, "reason": "当前运行方式不支持打开文件夹"})
		return
	}
	path := docsFolderForExecutable(executable)
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": false, "reason": "未找到随附文档目录或目录中没有文档"})
		return
	}
	if r.Method == http.MethodPost {
		if err := hook(path); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "打开文档目录失败"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": true})
}
