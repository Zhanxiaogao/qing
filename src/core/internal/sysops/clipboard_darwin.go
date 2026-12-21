//go:build darwin

package sysops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"qing/core/internal/i18n"
)

var clipboardMu sync.Mutex

// SetClipboardImagePNG 把 PNG 写入 macOS 剪贴板。
//
// 为什么走 osascript 而不是 cgo NSPasteboard：
// - 项目在 macOS 上已经有 CGO 依赖（Wails/WKWebView），但为了一个剪贴板
// 再引入 ObjC 桥不划算；
// - osascript 的 «class PNGf» 写入能被 Finder / 浏览器 / 微信正确识别为图片。
//
// 注意：必须先落临时文件（剪贴板保存的是数据快照，命令结束后文件可以删）。
// 无人值守（无 GUI 会话）时 osascript 会失败，调用方按「可选能力」处理即可。
func SetClipboardImagePNG(png []byte) error {
	if len(png) == 0 {
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreClipImgEmpty))
	}
	clipboardMu.Lock()
	defer clipboardMu.Unlock()

	f, err := os.CreateTemp("", "qing-clip-*.png")
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreClipTmpCreate, "err", err), err)
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err := f.Write(png); err != nil {
		f.Close()
		return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreClipTmpWrite, "err", err), err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreClipTmpClose, "err", err), err)
	}

	script := fmt.Sprintf(
		`set the clipboard to (read (POSIX file %s) as «class PNGf»)`,
		appleScriptQuote(path),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "osascript", "-e", script).CombinedOutput()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreClipOsascriptTimeout))
		}
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreClipOsascriptFail, "err", err, "out", strings.TrimSpace(string(out))))
	}
	return nil
}

// SetClipboardText 把 UTF-8 文本写入 macOS 系统剪贴板。
// WKWebView 在异步拉取正文后会失去用户手势，导致浏览器剪贴板 API 与 execCommand 均被拒绝，
// 由内核经 pbcopy 写入可绕过该限制；显式指定 LC_CTYPE=UTF-8 以避免 .app 环境下中文乱码。
func SetClipboardText(text string) error {
	clipboardMu.Lock()
	defer clipboardMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pbcopy")
	cmd.Stdin = strings.NewReader(text)
	cmd.Env = append(os.Environ(), "LC_CTYPE=UTF-8")
	out, err := cmd.CombinedOutput()
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreClipPbcopyTimeout))
		}
		return fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreClipPbcopyFail, "err", err, "out", strings.TrimSpace(string(out))))
	}
	return nil
}

// appleScriptQuote 把字符串包成 AppleScript 字面量。
// AppleScript 里反斜杠和双引号都要转义。
func appleScriptQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
