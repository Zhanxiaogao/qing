package shellgeom

import (
	"os"
	"path/filepath"
	"runtime"
)

// dirForHost 返回当前平台的几何目录；测试可整体替换以重定向落盘位置
// （生产代码恒走 Dir 的默认实现，不依赖环境变量 HOOK）。
var dirForHost = func() string {
	return dirFor(runtime.GOOS, os.UserConfigDir, os.UserHomeDir)
}

// Dir 返回几何记忆的落盘目录，两端约定如下（key 命名一致，目录随平台）：
//
// windows / 其它平台 → os.UserConfigDir/qing（Windows 上即 %APPDATA%\qing，
// 与旧壳 winGeomFile 完全一致）；
// darwin → ~/Library/Application Support/qing。
//
// 探测失败返回 ""，调用方按「无持久化」静默处理（与旧 winGeomFile 的失败姿态一致）。
func Dir() string {
	return dirForHost()
}

// dirFor 是 Dir 的纯函数形态：goos 与目录探测函数都可注入，
// 三端路径约定可在任意宿主上单测。内部用 filepath.Join 拼接，
// 生产环境各平台的分隔符天然正确。
func dirFor(goos string, userConfigDir, userHomeDir func() (string, error)) string {
	if goos == "darwin" {
		home, err := userHomeDir()
		if err != nil || home == "" {
			return ""
		}
		return filepath.Join(home, "Library", "Application Support", "qing")
	}
	d, err := userConfigDir()
	if err != nil || d == "" {
		return ""
	}
	return filepath.Join(d, "qing")
}

// FilePath 返回某个几何 key 的落盘路径（<Dir>/<key>.json）；
// Dir 不可用时返回 ""。key 两端一致：main-window、settings-window、
// rewriteedit-<ruleID>、bpedit-<bpID>、ai-window 等。
func FilePath(key string) string {
	d := Dir()
	if d == "" {
		return ""
	}
	return filepath.Join(d, key+".json")
}
