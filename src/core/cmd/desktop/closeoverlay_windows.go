//go:build windows

package main

// 关闭链路的时序与打点。
//
// 画面本身已改到**页面内**显示（与启动画面同款 #bootMask，见 nativewindow 的
// wmCloseOverlay 处理）：覆盖的是「页面还活着、只是保存慢」这一类慢关闭 —— 遮罩
// 一旦显示就不需要再跑任何 JS，且天然跟随主题与窗口尺寸。已知边界：渲染进程卡死
// 时 Eval 不会执行、遮罩不出现（该情形仍由 20 秒兜底直接关窗）。
//
// 时序：主窗 WM_CLOSE 首帧被 mainCloseShouldDefer 拦下 → 延迟 closeOvDelayMS，
// 若此时仍在等回电，由 goroutine PostMessage(wmCloseOverlay) 回到 UI 线程执行 Eval；
// 关闭本来就快（<300ms）时这一帧永不出现，不会闪一下。
//
// 这里只保留「什么时候提示」与「打点」，不再持有任何窗口 / 位图资源。

import (
	"sync"
	"time"

	"qing/core/internal/uisrv"
)

const (
	wmCloseOverlay = 0x0400 + 0x72 // WM_APP + 0x72：请在 UI 线程显示「正在退出…」
	wmCloseFlush   = 0x0400 + 0x73 // WM_APP + 0x73：请在 UI 线程执行退出前的页面落盘脚本

	closeOvDelayMS = 300 // 点完 X 先等这么久，快关场景直接不出现
)

// ---------- 打点 ----------

var (
	closeT0Mu sync.Mutex
	closeT0   time.Time
)

// closeTraceBegin 在「首帧 WM_CLOSE 被推迟」时记下起点。
func closeTraceBegin(hwnd uintptr) {
	closeT0Mu.Lock()
	closeT0 = time.Now()
	closeT0Mu.Unlock()
	closeTrace("t0", "hwnd", hwnd)
}

// closeElapsedMS 返回距本次关闭起点的毫秒数（未开始返回 -1）。
func closeElapsedMS() int64 {
	closeT0Mu.Lock()
	t := closeT0
	closeT0Mu.Unlock()
	if t.IsZero() {
		return -1
	}
	return time.Since(t).Milliseconds()
}

// closeTrace 往 startup.log 追加一行 TAG=close 的记录。
// 字段顺序固定（ev 在前），便于和前端 /api/perf-log 的行对照。
func closeTrace(ev string, kv ...any) {
	args := make([]any, 0, len(kv)+4)
	args = append(args, "ev", ev, "dt", closeElapsedMS())
	args = append(args, kv...)
	uisrv.StartupLog("close", args...)
}

func errText(err error) string {
	if err == nil {
		return "-"
	}
	return err.Error()
}

// scheduleCloseOverlay 在关闭被推迟后调用：延迟一段再请 UI 线程显示页面内遮罩。
func scheduleCloseOverlay(top uintptr) {
	go func() {
		time.Sleep(closeOvDelayMS * time.Millisecond)
		if !mainCloseStillWaiting() {
			return // 已经关掉了，别闪一下
		}
		procPostMessageW.Call(top, wmCloseOverlay, 0, 0)
	}()
}
