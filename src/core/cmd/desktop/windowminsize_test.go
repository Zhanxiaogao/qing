//go:build windows

package main

import "testing"

func TestWindowMinSizeStateLifecycleAndDeferredAdjust(t *testing.T) {
	st := newWindowMinSizeState()
	const hwndA uintptr = 0x1001
	const hwndB uintptr = 0x1002

	// 1. 未注册窗口查询返回 false，延迟标记忽略。
	if _, _, ok := st.get(hwndA); ok {
		t.Fatal("未注册 hwnd 不应命中")
	}
	st.markPendingAdjust(hwndA)
	if st.takePendingAdjust(hwndA) {
		t.Fatal("未注册 hwnd 不应产生延迟标记")
	}

	// 2. 注册主窗与子窗，独立隔离。
	st.set(hwndA, 760, 540)
	st.set(hwndB, 440, 380)
	if w, h, ok := st.get(hwndA); !ok || w != 760 || h != 540 {
		t.Fatalf("hwndA = (%d,%d,%v), want (760,540,true)", w, h, ok)
	}
	if w, h, ok := st.get(hwndB); !ok || w != 440 || h != 380 {
		t.Fatalf("hwndB = (%d,%d,%v), want (440,380,true)", w, h, ok)
	}

	// 3. 拖拽中记录延迟抬升，松手一次性消费。
	st.markPendingAdjust(hwndA)
	if !st.takePendingAdjust(hwndA) {
		t.Fatal("首次 takePendingAdjust 应返回 true")
	}
	if st.takePendingAdjust(hwndA) {
		t.Fatal("二次 takePendingAdjust 应已清零返回 false")
	}

	// 4. 空壳池复用同一 HWND 时覆盖规格并清空陈旧延迟标记。
	st.markPendingAdjust(hwndB)
	st.set(hwndB, 640, 480)
	if w, h, ok := st.get(hwndB); !ok || w != 640 || h != 480 {
		t.Fatalf("覆盖后 hwndB = (%d,%d,%v), want (640,480,true)", w, h, ok)
	}
	if st.takePendingAdjust(hwndB) {
		t.Fatal("复用覆写后旧的延迟标记必须清除")
	}

	// 5. 销毁清理后彻底移除，防止系统复用 HWND 串味。
	st.markPendingAdjust(hwndA)
	st.clear(hwndA)
	if _, _, ok := st.get(hwndA); ok {
		t.Fatal("clear 后不应再命中")
	}
	if st.takePendingAdjust(hwndA) {
		t.Fatal("clear 后延迟标记不应残留")
	}
}
