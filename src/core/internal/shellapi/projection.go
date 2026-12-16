package shellapi

// Spec → JSON 的 caps 投影单一定义源（mac-parity 复审收敛项）。
//
// 背景：caps 响应的 windows 元素 shape 此前在两处各写一份——uisrv 的 caps
// 实现（map 逐字段构造）与 paritydump 的比对结构（本地 struct + json 标签）。
// 本文件把它收敛为导出类型 + 投影函数：paritydump 直接消费；uisrv 侧按复审
// 定板**保持既有 map 构造**（响应已由契约测试锁定，不冒字节序变化的风险），
// 两处各带「shape 契约互为镜像」注释——改键集须三处同步：
// shellapi.CapsWindow / uisrv handleShellCaps / paritydump capsResponse。

// CapsWindow 是窗口契约的 caps JSON 投影：GET /api/shell/caps 响应 windows
// 数组元素的 shape 单一定义源，键集与值类型即跨端契约。title 刻意不进 caps
// （caps 是前端/CI 的只读能力表；标题由矩阵文档与 dump 模式承载，见
// paritydump main.go runDump：dump shape = caps shape + title）。
type CapsWindow struct {
	Name           string `json:"name"`
	Path           string `json:"path"`
	GeomKey        string `json:"geomKey"`
	DefaultW       int32  `json:"defaultW"`
	DefaultH       int32  `json:"defaultH"`
	MultiInstance  bool   `json:"multiInstance"`
	DestroyOnClose bool   `json:"destroyOnClose"`
}

// CapsWindows 把 Specs 全表投影为 caps windows 数组（顺序 = Specs 表序 =
// Windows 壳 Bind 顺序）。paritydump（caps 全量比对）消费本投影；
// TestCapsWindowsProjection 锁定键集与表序。
func CapsWindows() []CapsWindow {
	out := make([]CapsWindow, 0, len(Specs))
	for _, s := range Specs {
		out = append(out, CapsWindow{
			Name:           s.Name,
			Path:           s.Path,
			GeomKey:        s.GeomKey,
			DefaultW:       s.DefaultW,
			DefaultH:       s.DefaultH,
			MultiInstance:  s.MultiInstance,
			DestroyOnClose: s.DestroyOnClose,
		})
	}
	return out
}
