//go:build darwin

package main

// macOS 壳的原生能力注入点。
//
// 对话框统一采用 Wails v3 原生 NSOpenPanel / NSSavePanel（经 app.Dialog），
// 相比 osascript：支持 Sheet 附着父窗、深浅色外观自动跟随、多选文件、
// 零 AppleScript 自动化权限提示，且无退出码歧义。

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"qing/core/internal/i18n"
	"qing/core/internal/uisrv"
)

type activeWinProvider func() *application.WebviewWindow

func resolveHookLocale(localeFn func() string) string {
	if localeFn != nil {
		if loc := localeFn(); loc != "" {
			return loc
		}
	}
	return i18n.EffectiveSystemLocale()
}

func validExistingDir(dir string) string {
	d := strings.TrimSpace(dir)
	if d == "" {
		return ""
	}
	if st, err := os.Stat(d); err == nil && st.IsDir() {
		return d
	}
	return ""
}

// newSaveFileHook 返回 macOS 原生保存文件实现（NSSavePanel）。
func newSaveFileHook(app *application.App, activeWin activeWinProvider, localeFn func() string) uisrv.SaveFileHook {
	return func(req uisrv.SaveFileRequest) (savedPath string, dir string, canceled bool, err error) {
		loc := resolveHookLocale(localeFn)
		name := strings.TrimSpace(req.Name)
		if name == "" {
			name = "qing-export"
		}
		dlg := app.Dialog.SaveFile().
			SetMessage(i18n.T(loc, i18n.KeyShellDialogSaveFile)).
			SetFilename(name).
			CanCreateDirectories(true)
		if d := validExistingDir(req.Dir); d != "" {
			dlg.SetDirectory(d)
		}
		if activeWin != nil {
			if w := activeWin(); w != nil {
				dlg.AttachToWindow(w)
			}
		}
		target, runErr := dlg.PromptForSingleSelection()
		if runErr != nil {
			return "", "", false, fmt.Errorf("%s", i18n.T(loc, i18n.KeyShellDialogErrSave, "err", runErr))
		}
		target = strings.TrimSpace(target)
		if target == "" {
			return "", "", true, nil
		}
		if err := os.WriteFile(target, req.Data, 0o644); err != nil {
			return "", "", false, fmt.Errorf("%s", i18n.T(loc, i18n.KeyShellDialogErrWrite, "path", target, "err", err))
		}
		return target, filepath.Dir(target), false, nil
	}
}

// newOpenFileHook 返回 macOS 原生打开文件实现（NSOpenPanel，支持多选）。
func newOpenFileHook(app *application.App, activeWin activeWinProvider, localeFn func() string) uisrv.OpenFileHook {
	return func(req uisrv.OpenFileRequest) (paths []string, dir string, canceled bool, err error) {
		loc := resolveHookLocale(localeFn)
		title := strings.TrimSpace(req.Title)
		if title == "" {
			title = i18n.T(loc, i18n.KeyShellDialogOpenSession)
		}
		dlg := app.Dialog.OpenFile().
			SetTitle(title).
			SetMessage(title).
			CanChooseFiles(true).
			CanChooseDirectories(false).
			AddFilter(i18n.T(loc, i18n.KeyShellDialogFilterSessions), "*.har;*.flow;*.json").
			AllowsOtherFileTypes(true)
		if d := validExistingDir(req.Dir); d != "" {
			dlg.SetDirectory(d)
		}
		if activeWin != nil {
			if w := activeWin(); w != nil {
				dlg.AttachToWindow(w)
			}
		}
		chosen, runErr := dlg.PromptForMultipleSelection()
		if runErr != nil {
			return nil, "", false, fmt.Errorf("%s", i18n.T(loc, i18n.KeyShellDialogErrOpen, "err", runErr))
		}
		if len(chosen) == 0 {
			return nil, "", true, nil
		}
		return chosen, filepath.Dir(chosen[0]), false, nil
	}
}

// newPickHook 返回 macOS 原生选择目录或文件实现（NSOpenPanel）。
func newPickHook(app *application.App, activeWin activeWinProvider, localeFn func() string) uisrv.PickHook {
	return func(req uisrv.PickRequest) (path string, canceled bool, err error) {
		loc := resolveHookLocale(localeFn)
		title := strings.TrimSpace(req.Title)
		if title == "" {
			if req.DirOnly {
				title = i18n.T(loc, i18n.KeyShellDialogPickFolder)
			} else {
				title = i18n.T(loc, i18n.KeyShellDialogPickFile)
			}
		}
		dlg := app.Dialog.OpenFile().
			SetTitle(title).
			SetMessage(title).
			CanChooseFiles(!req.DirOnly).
			CanChooseDirectories(req.DirOnly).
			CanCreateDirectories(req.DirOnly)
		if !req.DirOnly {
			if pattern := buildWailsFilterPattern(req.Exts); pattern != "" {
				dlg.AddFilter(i18n.T(loc, i18n.KeyShellDialogFilterSupported), pattern)
			}
		}
		if d := validExistingDir(req.Initial); d != "" {
			dlg.SetDirectory(d)
		}
		if activeWin != nil {
			if w := activeWin(); w != nil {
				dlg.AttachToWindow(w)
			}
		}
		chosen, runErr := dlg.PromptForSingleSelection()
		if runErr != nil {
			return "", false, fmt.Errorf("%s", i18n.T(loc, i18n.KeyShellDialogErrPick, "err", runErr))
		}
		chosen = strings.TrimSpace(chosen)
		if chosen == "" {
			return "", true, nil
		}
		return chosen, false, nil
	}
}

// buildWailsFilterPattern 把扩展名列表转为 Wails AddFilter 所需的 `"*.ext1;*.ext2"` 格式。
func buildWailsFilterPattern(exts []string) string {
	norm := normalizePickExts(exts)
	if len(norm) == 0 {
		return ""
	}
	parts := make([]string, 0, len(norm))
	for _, e := range norm {
		parts = append(parts, "*."+e)
	}
	return strings.Join(parts, ";")
}

// normalizePickExts 防御性归一扩展名：去空白 / 去点 / 小写 / 去空项 / 去重（保序）。
func normalizePickExts(exts []string) []string {
	seen := make(map[string]struct{}, len(exts))
	out := make([]string, 0, len(exts))
	for _, e := range exts {
		e = strings.ToLower(strings.TrimSpace(e))
		e = strings.TrimPrefix(e, ".")
		if e == "" {
			continue
		}
		if _, dup := seen[e]; dup {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	return out
}

// newRevealHook 在 Finder 中定位文件（等价 Windows 的 explorer /select）。
func newRevealHook() uisrv.RevealHook {
	return func(path string) error {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("%s", i18n.TActive(i18n.KeyShellErrPathEmpty))
		}
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyShellErrFileNotFound, "err", err), err)
		}
		if out, err := exec.Command("open", "-R", path).CombinedOutput(); err != nil {
			return fmt.Errorf("%s", i18n.TActive(i18n.KeyShellErrOpenRFail, "err", err, "out", strings.TrimSpace(string(out))))
		}
		return nil
	}
}
