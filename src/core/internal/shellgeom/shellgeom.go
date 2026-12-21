// Package shellgeom 是 Windows 壳与 mac 壳共享的「窗口几何记忆」纯 Go 包。
//
// 双壳对每个窗口按 key（如 main-window、settings-window、rewriteedit-<id>）
// 各记一份五字段几何 {X,Y,W,H,Maximized}，落盘为 <目录>/<key>.json。
// schema 与 key 命名两端完全一致：既有 Windows 几何文件可以直接被 mac 侧读取，
// 未来若做配置迁移也可直读同一份数据。
//
// JSON 格式冻结：结构体不带 json tag，键即大写字段名（X/Y/W/H/Maximized），
// 序列化用两空格缩进 —— 与 Windows 壳自 v1.0 起的落盘格式逐字节兼容
// （由 shellgeom_test.go 里的字面量 fixture 锁定，勿改）。
//
// 本包无平台后缀、无平台条件编译，windows/darwin/linux 均可编译。
package shellgeom

import (
	"encoding/json"
)

// Geom 是持久化的窗口几何。字段顺序与拼写即 JSON 键序，勿加 json tag。
type Geom struct {
	X, Y, W, H int32
	Maximized  bool
}

// 校验阈值与旧 Windows 壳 loadWinGeom 一致：明显损坏（比如被写成 0×0）的几何拒绝。
const (
	minW = 400
	minH = 300
)

// MinWidth/MinHeight 是同一阈值（400×300）的导出形态：供各壳在系统层设置窗口
// 最小尺寸（macOS 壳的 Wails MinWidth/MinHeight，工单 #13），使「窗口不可缩到
// 荒谬尺寸」与几何记忆的拒收阈值同源。Windows 壳未使用（其最小尺寸语义由
// loadWinGeom 拒收承担，行为零变化）。
const (
	MinWidth  = minW
	MinHeight = minH
)

// Valid 报告几何是否可用。阈值与旧 Windows 壳 loadWinGeom 完全一致（W≥400 且 H≥300）。
func (g Geom) Valid() bool {
	return g.W >= minW && g.H >= minH
}

// MarshalIndent 以既有 Windows 壳落盘格式序列化（json.MarshalIndent 两空格缩进）。
func MarshalIndent(g Geom) ([]byte, error) {
	return json.MarshalIndent(g, "", "  ")
}

// Unmarshal 解析一份数据（既有 Windows 格式或本包写出的等价格式）。
func Unmarshal(data []byte) (Geom, error) {
	var g Geom
	err := json.Unmarshal(data, &g)
	return g, err
}

// WorkArea 描述显示器可用工作区矩形（坐标单位由调用方决定：Windows 为物理像素，macOS 为逻辑点）。
type WorkArea struct {
	Left, Top, Right, Bottom int32
}

// Width 返回工作区宽度。
func (w WorkArea) Width() int32 { return w.Right - w.Left }

// Height 返回工作区高度。
func (w WorkArea) Height() int32 { return w.Bottom - w.Top }

// Valid 报告工作区矩形是否有效（正宽高）。
func (w WorkArea) Valid() bool { return w.Width() > 0 && w.Height() > 0 }

// ScaleDIP 将 96 DPI 基准下的逻辑尺寸（DIP）换算为目标 DPI 下的像素值（四舍五入）。
// dpi <= 0 时按标准 96 DPI 处理。
func ScaleDIP(dip int32, dpi uint32) int32 {
	if dip <= 0 {
		return dip
	}
	if dpi == 0 {
		dpi = 96
	}
	return int32((int64(dip)*int64(dpi) + 48) / 96)
}

// EffectiveMinSize 按目标显示器 DPI 换算窗口最小逻辑尺寸（DIP），并在工作区有效时：
// - 以工作区 90% 封顶；
// - 绝对底线为 400×300 DIP（同 DPI 换算）：工作区不小于底线时封顶结果不低于底线；
// - 极端小屏（工作区本身小于底线）退让至工作区 100%，防止窗口无法完整落入屏幕。
func EffectiveMinSize(minW, minH int32, dpi uint32, work WorkArea) (int32, int32) {
	if minW <= 0 {
		minW = MinWidth
	}
	if minH <= 0 {
		minH = MinHeight
	}
	w := ScaleDIP(minW, dpi)
	h := ScaleDIP(minH, dpi)
	if !work.Valid() {
		return w, h
	}
	floorW := ScaleDIP(MinWidth, dpi)
	floorH := ScaleDIP(MinHeight, dpi)

	capW := work.Width() * 9 / 10
	if work.Width() >= floorW {
		if capW < floorW {
			capW = floorW
		}
	} else {
		capW = work.Width()
	}
	if w > capW {
		w = capW
	}

	capH := work.Height() * 9 / 10
	if work.Height() >= floorH {
		if capH < floorH {
			capH = floorH
		}
	} else {
		capH = work.Height()
	}
	if h > capH {
		h = capH
	}
	return w, h
}

// TargetWindowSize 按显示器 DPI 换算窗口默认逻辑尺寸（DIP），在工作区有效时以工作区 90% 封顶，
// 并确保不小于同屏幕下的有效最小尺寸。
func TargetWindowSize(defW, defH, minW, minH int32, dpi uint32, work WorkArea) (int32, int32) {
	effMinW, effMinH := EffectiveMinSize(minW, minH, dpi, work)
	w := ScaleDIP(defW, dpi)
	h := ScaleDIP(defH, dpi)
	if work.Valid() {
		maxW := work.Width() * 9 / 10
		if maxW < effMinW {
			maxW = effMinW
		}
		if maxW > work.Width() {
			maxW = work.Width()
		}
		if w > maxW {
			w = maxW
		}

		maxH := work.Height() * 9 / 10
		if maxH < effMinH {
			maxH = effMinH
		}
		if maxH > work.Height() {
			maxH = work.Height()
		}
		if h > maxH {
			h = maxH
		}
	}
	if w < effMinW {
		w = effMinW
	}
	if h < effMinH {
		h = effMinH
	}
	return w, h
}

// TargetChildSize 按显示器 DPI 换算子窗口默认逻辑尺寸，并在工作区有效时以工作区 90% 封顶。
func TargetChildSize(defW, defH int32, dpi uint32, work WorkArea) (int32, int32) {
	return TargetWindowSize(defW, defH, MinWidth, MinHeight, dpi, work)
}

// CenterInWorkArea 计算宽高 (w, h) 在工作区内居中的左上角坐标。
func CenterInWorkArea(w, h int32, work WorkArea) (int32, int32) {
	if !work.Valid() {
		return 0, 0
	}
	x := work.Left + (work.Width()-w)/2
	y := work.Top + (work.Height()-h)/2
	if x < work.Left {
		x = work.Left
	}
	if y < work.Top {
		y = work.Top
	}
	return x, y
}

// ClampPositionToWorkArea 在不缩小窗口尺寸的前提下，将窗口左上角夹回工作区内，
// 防止抬升尺寸后右/下边缘溢出屏幕。
func ClampPositionToWorkArea(x, y, w, h int32, work WorkArea) (int32, int32) {
	if !work.Valid() {
		return x, y
	}
	if x+w > work.Right {
		x = work.Right - w
	}
	if y+h > work.Bottom {
		y = work.Bottom - h
	}
	if x < work.Left {
		x = work.Left
	}
	if y < work.Top {
		y = work.Top
	}
	return x, y
}

// LiftToMinimum 确保几何宽高不小于目标默认值（保留更大的用户尺寸与 Maximized 标记）；
// 仅当宽或高发生抬升时返回 changed=true。
func LiftToMinimum(g Geom, targetW, targetH int32) (Geom, bool) {
	changed := false
	if targetW > 0 && g.W < targetW {
		g.W = targetW
		changed = true
	}
	if targetH > 0 && g.H < targetH {
		g.H = targetH
		changed = true
	}
	return g, changed
}

// ResolveWindowGeom 解析主窗或子窗的开窗几何（双端统一语义）：
// - 无历史记忆或历史几何损坏时，按 DPI 换算默认尺寸并受 90% 工作区上限与有效最小尺寸约束后居中；
// - 历史几何整块出屏或宽/高超出所在显示器工作区时，自愈为默认居中并要求回写；
// - 历史几何有效但宽高任一小于目标屏有效最小尺寸（minW×minH 换算与封顶后）时，
//   保底抬升至有效最小尺寸、将位置夹回工作区内并要求回写；
// - 历史几何已介于「有效最小尺寸」与工作区之间（含小于默认尺寸但合法的用户自定义缩小态）时，
//   原样保留，不强制抬回默认尺寸，不触发回写。
func ResolveWindowGeom(saved Geom, hasSaved bool, defW, defH, minW, minH int32, dpi uint32, work WorkArea) (resolved Geom, usedSaved bool, persist bool) {
	effMinW, effMinH := EffectiveMinSize(minW, minH, dpi, work)
	targetW, targetH := TargetWindowSize(defW, defH, minW, minH, dpi, work)
	makeDefault := func() Geom {
		x, y := CenterInWorkArea(targetW, targetH, work)
		return Geom{X: x, Y: y, W: targetW, H: targetH}
	}

	if !hasSaved || !saved.Valid() {
		return makeDefault(), false, false
	}

	if work.Valid() {
		offScreen := saved.X >= work.Right || saved.Y >= work.Bottom ||
			saved.X+saved.W <= work.Left || saved.Y+saved.H <= work.Top
		oversized := saved.W > work.Width() || saved.H > work.Height()
		if oversized || offScreen {
			return makeDefault(), false, true
		}
	}

	g, lifted := LiftToMinimum(saved, effMinW, effMinH)
	if lifted && work.Valid() {
		g.X, g.Y = ClampPositionToWorkArea(g.X, g.Y, g.W, g.H, work)
	}
	return g, true, lifted
}

// ClampRuntimeGeom 在运行期（DPI 切换、显示器热插拔、拖拽松手补检、隐藏缓存子窗唤醒）
// 对非最大化/非最小化窗口矩形执行温和自愈：
// - 宽/高超过当前显示器工作区时收拢至工作区范围；
// - 宽/高小于当前屏有效最小尺寸时抬升至有效最小尺寸；
// - 整块出屏时在工作区内居中；发生尺寸变化或标题栏顶边出屏时将位置夹回工作区内。
func ClampRuntimeGeom(cur Geom, minW, minH int32, dpi uint32, work WorkArea) (adjusted Geom, changed bool) {
	effMinW, effMinH := EffectiveMinSize(minW, minH, dpi, work)
	g := cur
	if work.Valid() {
		if g.W > work.Width() {
			g.W = work.Width()
			changed = true
		}
		if g.H > work.Height() {
			g.H = work.Height()
			changed = true
		}
	}
	var lifted bool
	g, lifted = LiftToMinimum(g, effMinW, effMinH)
	if lifted {
		changed = true
	}
	if work.Valid() {
		offScreen := g.X >= work.Right || g.Y >= work.Bottom ||
			g.X+g.W <= work.Left || g.Y+g.H <= work.Top
		if offScreen {
			g.X, g.Y = CenterInWorkArea(g.W, g.H, work)
			changed = true
		} else if changed || g.Y < work.Top {
			nx, ny := ClampPositionToWorkArea(g.X, g.Y, g.W, g.H, work)
			if nx != g.X || ny != g.Y {
				g.X, g.Y = nx, ny
				changed = true
			}
		}
	}
	return g, changed
}

// ResolveChildGeom 兼容入口：转调 ResolveWindowGeom（底线使用 minW/minH 参数）。
func ResolveChildGeom(saved Geom, hasSaved bool, defW, defH, minW, minH int32, dpi uint32, work WorkArea) (resolved Geom, usedSaved bool, persist bool) {
	return ResolveWindowGeom(saved, hasSaved, defW, defH, minW, minH, dpi, work)
}
