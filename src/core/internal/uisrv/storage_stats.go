package uisrv

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"qing/core/internal/i18n"
)

// 「保存路径」占用统计。
//
// 用途只有一处：改「保存路径」前弹确认框时，告诉用户这次要搬多少数据。
// 只读、不修改任何文件；统计失败（目录不存在/无权限）不报错，按 0 计。
//
// 为什么单独开接口而不是塞进 /api/proxy/config：
// - 遍历几万个文件可能耗时几百毫秒到几秒，不能挂在每次配置读取上；
// - 前端是「先弹确认框、体量异步填」，需要一个可单独等待的只读端点。
//
// 接口契约：
//
// GET /api/storage/stats
// 200 {"ok":true,
// "bodies":{"files":123,"bytes":456789,"truncated":false},
// "history":{"files":7,"bytes":890,"truncated":false},
// "totalBytes":457679,"root":"C:\\Users\\...\\qing"}
// 405 非 GET
//
// ⚠ 目录可能很大：遍历上限 dirStatMaxFiles，超过就停下并把 truncated 置 true
// （前端显示「≥ X」），避免用户点一下要等半分钟。
const dirStatMaxFiles = 200000

// dirStatResult 是一个目录的统计结果。
type dirStatResult struct {
	Files     int64 `json:"files"`
	Bytes     int64 `json:"bytes"`
	Truncated bool  `json:"truncated"`
}

// effectiveStorageRoot 返回「保存路径」当前实际生效的根目录。
// 空配置 = 配置文件所在目录（与 storageRoots 同口径）。
func (a *Server) effectiveStorageRoot(in Config) string {
	bodies, _ := a.storageRoots(in)
	if bodies == "" {
		return ""
	}
	return filepath.Dir(bodies)
}

// handleStorageStats 见文件头契约。
func (a *Server) handleStorageStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreErrGetOnly)})
		return
	}
	a.cfgMu.Lock()
	cfg := a.cfg
	a.cfgMu.Unlock()

	bodies, history := a.storageRoots(cfg)
	b := dirStat(bodies)
	h := dirStat(history)
	writeJSON(w, 200, map[string]any{
		"ok":         true,
		"root":       a.effectiveStorageRoot(cfg),
		"bodies":     b,
		"history":    h,
		"totalBytes": b.Bytes + h.Bytes,
	})
}

// dirStat 递归统计 root 下的文件数与字节数（不跟随符号链接）。
// 目录不存在、无权限、单个文件 stat 失败：跳过，不把它当错误。
func dirStat(root string) dirStatResult {
	var out dirStatResult
	if root == "" {
		return out
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return out
	}
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // 单条读不了不影响整体统计
		}
		if d.IsDir() {
			return nil
		}
		if out.Files >= dirStatMaxFiles {
			out.Truncated = true
			return filepath.SkipAll
		}
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		out.Files++
		out.Bytes += info.Size()
		return nil
	})
	return out
}
