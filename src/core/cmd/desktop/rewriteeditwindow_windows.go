//go:build windows

package main

// 重写详情窗口：每条规则一个独立窗（多实例）。
//
// 采用多实例窗口设计，支持同时编辑多条重写规则。
// childWin 是单实例结构（view/hwnd/shown/posName 全在结构体里），所以这里按 ruleId
// 各持一个 *childWin —— 不能只按 hwnd 索引，否则 shown/posName 会互相踩。
//
// 交接：URL 参数 ?id=<ruleId>（多窗共享 localStorage，单一交接键必串，见 DECISIONS D68）；
// 标题「编辑：<规则名>」由调用方传入（任务栏/Alt+Tab 用），页面另写 .ctb-title。
// 几何记忆按规则各存一份（%APPDATA%\qing\rewriteedit-<id>.json），并排编辑不重叠。
// 空 ruleID = 新建意图（同一时刻只开一个新建窗）。
//
// （定板）：所有详情窗**关闭即销毁**（destroyOnClose）。原先隐藏复用的窗口
// 重开时页面不会重新加载 ⇒ 新建窗会带着上一次的表单与规则类型复活（"用过替换响应后
// 再也切不了类型"），编辑窗保存后 editingRuleId 已被清空、重开再保存会新增一条重复规则。
// 与 /bpedit 新建窗同一口径；几何记忆仍按 id 存盘，不受影响。

import (
	"qing/core/internal/i18n"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	webview "github.com/webview/webview_go"
)

const (
	rewriteNewKeyPrefix   = "__new__#"
	rewriteNewCascadeStep = 28
	rewriteNewCascadeMax  = 6
)

var (
	rewriteEditMu   sync.Mutex
	rewriteEditWins = map[string]*childWin{}
	rewriteNewSeq   uint64
)

// allocRewriteNewChildWin 为每次「新建规则」分配独立多实例窗口，
// 回收已确认销毁的旧新建窗，并对并发新建窗按 28px 级联错位。
func allocRewriteNewChildWin() (string, *childWin) {
	rewriteEditMu.Lock()
	defer rewriteEditMu.Unlock()
	activeNew := 0
	for k, c := range rewriteEditWins {
		if !strings.HasPrefix(k, rewriteNewKeyPrefix) {
			continue
		}
		if c == nil || atomic.LoadInt32(&c.closed) != 0 {
			delete(rewriteEditWins, k)
			continue
		}
		activeNew++
	}
	rewriteNewSeq++
	key := fmt.Sprintf("%s%d", rewriteNewKeyPrefix, rewriteNewSeq)
	c := &childWin{
		posName:        "rewriteedit-__new__",
		specName:       "openRewriteEditWindow",
		destroyOnClose: true,
		cascadeOffset:  int32(activeNew%rewriteNewCascadeMax) * rewriteNewCascadeStep,
		skipPosSave:    activeNew > 0,
	}
	rewriteEditWins[key] = c
	return key, c
}

// openRewriteEditWindow 打开某条规则的重写详情窗；编辑已有规则时已存在则激活置前，
// 空 ruleID（新建规则）每次分配独立新窗口。
func openRewriteEditWindow(mainWin webview.WebView, mainHwnd uintptr, uiURL, ruleID, ruleName string, dark bool) bool {
	w, h := childDefaultSize("openRewriteEditWindow")
	if ruleID == "" {
		_, c := allocRewriteNewChildWin()
		return c.open(mainWin, mainHwnd, uiURL, "/rewriteedit",
			shellT(i18n.KeyShellTitleRewriteNew), w, h, dark)
	}
	path := "/rewriteedit?id=" + url.QueryEscape(ruleID)
	title := shellT(i18n.KeyShellTitleRewriteEdit)
	if ruleName != "" {
		title = shellT(i18n.KeyShellTitleEditItem, "name", ruleName)
	}
	c := rewriteEditChildWin(ruleID)
	c.destroyOnClose = true // 每次打开都重新加载页面，绝不复用旧 DOM/旧 state
	return c.open(mainWin, mainHwnd, uiURL, path,
		title, w, h, dark)
}

// rewriteEditChildWin 取（或创建）该 key 对应的子窗状态。
func rewriteEditChildWin(key string) *childWin {
	rewriteEditMu.Lock()
	defer rewriteEditMu.Unlock()
	c := rewriteEditWins[key]
	if c == nil {
		c = &childWin{posName: "rewriteedit-" + key, specName: "openRewriteEditWindow"}
		rewriteEditWins[key] = c
	}
	return c
}

// closeRewriteEditWindowsNow 主窗关闭时带走全部详情窗（无 owner 不会自动带走，
// 留着会让 webview 引用计数不归零、进程退不掉）。
func closeRewriteEditWindowsNow() {
	rewriteEditMu.Lock()
	list := make([]*childWin, 0, len(rewriteEditWins))
	for _, c := range rewriteEditWins {
		list = append(list, c)
	}
	rewriteEditMu.Unlock()
	for _, c := range list {
		c.closeNow()
	}
}
