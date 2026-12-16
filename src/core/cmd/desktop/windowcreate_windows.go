//go:build windows

package main

// 子窗创建：全局串行 + 同 key 去重。
//
// 现象：同一窗口在首次 WebView2 尚未就绪时被连续打开两次，会创建出两个 HWND；
// 不同窗口同时打开时，两个 webview.New(false) 会在 UI 线程里嵌套跑各自的
// 消息泵，互相踩 WebView2 的控件初始化（白屏 / 句柄错乱 / 卡死）。
// 规则（实现约束）：
// · 占位必须发生在 Dispatch 之前 —— 真正的创建在 UI 线程执行，且可能重入；
// · 锁只保护 map，绝不覆盖 webview.New 的消息泵；
// · 全局同一时刻只有一个创建任务在跑，其余 FIFO 排队，任务结束（成功/失败/panic）自动放行下一条；
// · key：*childWin 用自身指针（同 ID 去重、不同 ID 串行开），
// 设置/重写/会话详情/AI 四个自建窗各用一个独立哨兵。
//
// 不改变已有「已存在则激活/置前」的语义：那只在创建完成后命中。
// 状态机本体见 windowqueue.go（不依赖 CGO，可单测）。

import webview "github.com/webview/webview_go"

var (
	windowCreateQ     = newCreateQueue()
	createTokSettings = new(byte)
	createTokRewrite  = new(byte)
	createTokDetail   = new(byte)
	createTokAI       = new(byte)
)

// beginWindowCreate 占位：同 key 已在排队/执行中则返回 false。
func beginWindowCreate(key any) bool {
	return windowCreateQ.reserve(key)
}

// enqueueWindowCreate 全局串行化子窗创建：同一时刻只允许一个 webview.New(false)
// 在 UI 线程执行。调用前必须已 beginWindowCreate 成功。
func enqueueWindowCreate(mainWin webview.WebView, key any, fn func()) {
	if mainWin == nil {
		// 拿不到 UI 线程只能放弃创建，但绝不能把占位留着 ——
		// 否则这个 key 之后再也打不开窗口。
		windowCreateQ.release(key)
		return
	}
	windowCreateQ.push(key, fn, func(f func()) { mainWin.Dispatch(f) })
}

// dispatchChildFocus 把「唤醒已存在的子窗口」送回 UI 线程执行。
//
// 调用方几乎都在 Bind 回调栈里（页面脚本调 window.openXxxWindow）：在这里
// 同步 ShowWindow / 置前 / 布局覆盖窗会在 WebMessageReceived 回调中重入窗口
// 管理，偶发把消息泵卡死。唤醒失败（窗口刚好已销毁或被淘汰）时无缝落入
// 创建队列，不把这次点击丢掉。
func dispatchChildFocus(mainWin webview.WebView, key any, handle func() (webview.WebView, uintptr), create func()) {
	mainWin.Dispatch(func() {
		// 排队期间窗口可能已被销毁/重建，必须重新取一次快照。
		v, h := handle()
		if v != nil && h != 0 && focusChildWindowAndClearHover(v, h) {
			return
		}
		if !beginWindowCreate(key) {
			return
		}
		enqueueWindowCreate(mainWin, key, create)
	})
}
