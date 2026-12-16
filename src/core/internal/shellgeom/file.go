package shellgeom

import (
	"os"

	"qing/core/internal/atomicfile"
)

// Load 读取某个 key 的窗口几何。文件缺失、解析失败或数据明显不合法
// （W<400 || H<300）时返回 false —— 拒绝面与旧 Windows 壳 loadWinGeom 一致。
func Load(key string) (Geom, bool) {
	p := FilePath(key)
	if p == "" {
		return Geom{}, false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return Geom{}, false
	}
	g, err := Unmarshal(data)
	if err != nil {
		return Geom{}, false
	}
	if !g.Valid() {
		return Geom{}, false // 明显损坏（比如被写成 0×0），忽略
	}
	return g, true
}

// Save 记住窗口几何（失败静默：不是关键路径）。
// 写盘格式与旧 Windows 壳 saveWinGeom 逐字节一致：两空格缩进的 MarshalIndent，
// 目录 0755 自动创建，文件 0644。
func Save(key string, g Geom) {
	p := FilePath(key)
	if p == "" {
		return
	}
	data, err := MarshalIndent(g)
	if err != nil {
		return
	}
	_ = atomicfile.WriteFile(p, data, 0o644)
}
