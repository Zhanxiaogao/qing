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
