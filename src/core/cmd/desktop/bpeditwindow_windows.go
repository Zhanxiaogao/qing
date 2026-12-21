//go:build windows

package main

// 断点详情窗口：每条断点一个独立窗（多实例）。
//
// 与重写详情窗（rewriteeditwindow_windows.go）同构，理由也一样：
// - 用户定板「与在重写列表里打开一致」⇒ 断点列表 / 会话详情点「编辑/打开」都开这个窗；
// - childWin 是单实例结构，所以按断点 id 各持一个 *childWin（shown/posName 不能互踩）；
// - 交接用 URL 参数 ?id=<bpId>（多窗共享 localStorage，单一交接键必串）；
// - 空 bpID = 新建意图（同一时刻只开一个新建窗）。

import (
	"qing/core/internal/i18n"
	"net/url"
	"sync"

	webview "github.com/webview/webview_go"
)

var (
	bpEditMu   sync.Mutex
	bpEditWins = map[string]*childWin{}
)

// openBreakpointEditWindow 打开某条断点的详情窗；已存在则激活置前。
func openBreakpointEditWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL, bpID, bpName string, dark bool) bool {
	key := bpID
	path := "/bpedit"
	title := shellT(i18n.KeyShellTitleBpEdit)
	if bpID != "" {
		path = "/bpedit?id=" + url.QueryEscape(bpID)
		if bpName != "" {
			title = shellT(i18n.KeyShellTitleEditItem, "name", bpName)
		}
	} else {
		key = "__new__"
	}
	c := bpEditChildWin(key)
	// ：「新建」意图窗单次使用 —— 关闭即销毁，重开重新加载页面。
	// 否则隐藏复用会让页面停在上一条的 state（会覆盖已有断点），交接键也没人消费。
	// （定板）：编辑窗同样关闭即销毁 —— 隐藏复用会让页面停在保存前的表单，
	// 重开后按保存会新增一条重复断点（与重写详情同一根因）。
	c.destroyOnClose = true
	w, h := childDefaultSize("openBreakpointEditWindow")
	return c.open(mainWin, mainHwnd, uiURL, path,
		title, w, h, dark)
}

// bpEditChildWin 取（或创建）该 key 对应的子窗状态。
func bpEditChildWin(key string) *childWin {
	bpEditMu.Lock()
	defer bpEditMu.Unlock()
	c := bpEditWins[key]
	if c == nil {
		c = &childWin{posName: "bpedit-" + key, specName: "openBreakpointEditWindow"}
		bpEditWins[key] = c
	}
	return c
}

// closeBpEditWindowsNow 主窗关闭时带走全部断点详情窗（无 owner 不会自动带走）。
func closeBpEditWindowsNow() {
	bpEditMu.Lock()
	list := make([]*childWin, 0, len(bpEditWins))
	for _, c := range bpEditWins {
		list = append(list, c)
	}
	bpEditMu.Unlock()
	for _, c := range list {
		c.closeNow()
	}
}
