//go:build windows

package main

import "sync"

// minSizeSpec 记录单个窗口注册的逻辑最小尺寸（DIP，100% 缩放基准）。
type minSizeSpec struct {
	w int32
	h int32
}

// windowMinSizeState 维护各顶层窗口（主窗 + 全部独立子窗）的最小尺寸注册表与
// 跨屏拖拽延迟抬升标记。纯 Go 实现不依赖 CGO/Win32，便于单测直接覆盖。
type windowMinSizeState struct {
	mu      sync.Mutex
	specs   map[uintptr]minSizeSpec
	pending map[uintptr]bool
}

func newWindowMinSizeState() *windowMinSizeState {
	return &windowMinSizeState{
		specs:   map[uintptr]minSizeSpec{},
		pending: map[uintptr]bool{},
	}
}

// set 为 hwnd 注册（或覆盖）逻辑最小尺寸（DIP），并清除可能残留的延迟抬升标记。
// 覆盖语义确保从 childpool 复用空壳 HWND 时不会沿用旧窗口规格。
func (s *windowMinSizeState) set(hwnd uintptr, minW, minH int32) {
	if hwnd == 0 || minW <= 0 || minH <= 0 {
		return
	}
	s.mu.Lock()
	s.specs[hwnd] = minSizeSpec{w: minW, h: minH}
	delete(s.pending, hwnd)
	s.mu.Unlock()
}

// get 查询 hwnd 已注册的逻辑最小尺寸（DIP）。
func (s *windowMinSizeState) get(hwnd uintptr) (int32, int32, bool) {
	if hwnd == 0 {
		return 0, 0, false
	}
	s.mu.Lock()
	spec, ok := s.specs[hwnd]
	s.mu.Unlock()
	if !ok {
		return 0, 0, false
	}
	return spec.w, spec.h, true
}

// clear 在窗口销毁时清理登记与延迟标记，避免系统复用 HWND 导致旧规格串味。
func (s *windowMinSizeState) clear(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	s.mu.Lock()
	delete(s.specs, hwnd)
	delete(s.pending, hwnd)
	s.mu.Unlock()
}

// markPendingAdjust 记录该窗口在拖拽模态循环（inSizeMove）中发生了 DPI/屏幕变化，
// 推迟至松手（WM_EXITSIZEMOVE）再执行温和抬升与防出屏夹回。
func (s *windowMinSizeState) markPendingAdjust(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	s.mu.Lock()
	if _, ok := s.specs[hwnd]; ok {
		s.pending[hwnd] = true
	}
	s.mu.Unlock()
}

// takePendingAdjust 消费延迟抬升标记（一次性）：返回 true 表示松手后需要补做校验。
func (s *windowMinSizeState) takePendingAdjust(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	s.mu.Lock()
	ok := s.pending[hwnd]
	delete(s.pending, hwnd)
	s.mu.Unlock()
	return ok
}

var winMinSizes = newWindowMinSizeState()

func setWindowMinSize(hwnd uintptr, minW, minH int32) {
	winMinSizes.set(hwnd, minW, minH)
}

func clearWindowMinSize(hwnd uintptr) {
	winMinSizes.clear(hwnd)
}
