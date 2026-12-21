package uisrv

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"qing/core/internal/i18n"
)

func docsFolderForExecutable(executable string) string {
	dir := filepath.Dir(executable)
	candidates := []string{filepath.Join(dir, "docs")}
	parent := filepath.Dir(dir)
	if filepath.Base(dir) == "本体" { // i18n-ignore: release folder name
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
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": false, "reason": a.tReq(r, i18n.KeyCoreDocsNoExeDir)})
		return
	}
	a.handleDocsFolderAt(w, r, executable)
}

func (a *Server) handleDocsFolderAt(w http.ResponseWriter, r *http.Request, executable string) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreDocsGetPostOnly)})
		return
	}
	hook := currentRevealHook()
	if hook == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": false, "reason": a.tReq(r, i18n.KeyCoreDocsOpenFolderUnsupported)})
		return
	}
	path := docsFolderForExecutable(executable)
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": false, "reason": a.tReq(r, i18n.KeyCoreDocsDirMissing)})
		return
	}
	if r.Method == http.MethodPost {
		if err := hook(path); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreDocsOpenFail)})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "available": true})
}
