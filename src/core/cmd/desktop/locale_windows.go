//go:build windows

package main

import (
	"sync"

	"github.com/webview/webview_go"

	"qing/core/internal/i18n"
)

// shellLocale 返回桌面原生壳当前生效语言（后端未就绪时回退系统语言）。
func shellLocale() string {
	if uiServerRef != nil {
		return uiServerRef.EffectiveLocale()
	}
	return i18n.EffectiveSystemLocale()
}

// shellT 按当前生效语言翻译 shell.* / common.* 文案。
func shellT(key string, args ...any) string {
	return i18n.T(shellLocale(), key, args...)
}

// syncAllChildTitles 在语言切换时同步全部已打开子窗的原生标题。
// 主窗标题恒为 "qing"（绑定单实例检测与 qingctl.py stop），绝不修改。
func syncAllChildTitles(effective string) {
	t := func(key string) string { return i18n.T(effective, key) }
	type titledChild struct {
		cw  *childWin
		key string
	}
	items := []titledChild{
		{&gwListWin, i18n.KeyShellTitleGateway},
		{&bpListWin, i18n.KeyShellTitleBreakpoint},
		{&bpExecWin, i18n.KeyShellTitleBpExec},
		{&bpRespWin, i18n.KeyShellTitleBpResp},
		{&qrWin, i18n.KeyShellTitleQr},
		{&mirrorWin, i18n.KeyShellTitleMirror},
		{&scriptWin, i18n.KeyShellTitleScript},
		{&scriptEditWin, i18n.KeyShellTitleScriptEdit},
		{&scriptTplWin, i18n.KeyShellTitleScriptTpl},
		{&mcpWin, i18n.KeyShellTitleMcp},
		{&throttleWin, i18n.KeyShellTitleThrottle},
		{&hostsWin, i18n.KeyShellTitleHosts},
		{&sslWin, i18n.KeyShellTitleSsl},
		{&terminalWin, i18n.KeyShellTitleTerminal},
		{&codecWin, i18n.KeyShellTitleCodec},
		{&devToolsWin, i18n.KeyShellTitleDevtools},
		{&ipQueryWin, i18n.KeyShellTitleIpquery},
		{&curlOptWin, i18n.KeyShellTitleCurlopt},
		{&reverseProxyWin, i18n.KeyShellTitleReverseproxy},
		{&upstreamWin, i18n.KeyShellTitleUpstream},
		{&shortcutsWin, i18n.KeyShellTitleShortcuts},
		{&dynAssistWin, i18n.KeyShellTitleDynAssist},
		{&modAssistWin, i18n.KeyShellTitleModAssist},
	}
	for _, it := range items {
		if it.cw == nil {
			continue
		}
		it.cw.mu.Lock()
		v := it.cw.view
		it.cw.mu.Unlock()
		if v != nil {
			title := t(it.key)
			v.Dispatch(func() { v.SetTitle(title) })
		}
	}
	syncView := func(mu *sync.Mutex, viewPtr *webview.WebView, key string) {
		mu.Lock()
		v := *viewPtr
		mu.Unlock()
		if v != nil {
			title := t(key)
			v.Dispatch(func() { v.SetTitle(title) })
		}
	}
	syncView(&settingsWinMu, &settingsWinView, i18n.KeyShellTitleSettings)
	syncView(&rewriteWinMu, &rewriteWinView, i18n.KeyShellTitleRewrite)
	syncView(&detailWinMu, &detailWinView, i18n.KeyShellTitleDetail)
	syncView(&aiWinMu, &aiWinView, i18n.KeyShellTitleAi)
}
