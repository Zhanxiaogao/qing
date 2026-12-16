//go:build darwin

package main

// 裸二进制运行提示（工单 #13）。
//
// scripts/build-macos.sh 打包出的 .app 与 `go run` / 直接执行 dist 产物的差别
// 用户感知不到——后者没有 Dock 图标、启动台入口，但数据目录（证书、配置、
// 窗口几何）一切照常。这里只在日志里提示一句数据目录在哪、怎么获得正式打包，
// 不阻断运行（自用/开发场景裸跑是常态）。

import (
	"path/filepath"
	"strings"
)

// isBareBinary 报告可执行文件不在 .app bundle 内（路径不含 .app/Contents/MacOS）。
func isBareBinary(execPath string) bool {
	return !strings.Contains(execPath, ".app/Contents/MacOS")
}

// bareBinaryNotice 返回裸二进制运行的提示文案（含数据目录位置；纯函数可测）。
func bareBinaryNotice(home string) string {
	dir := ""
	if home != "" {
		dir = filepath.Join(home, "Library", "Application Support", "qing")
	}
	if dir == "" {
		return "qing 以裸二进制方式运行（不在 .app bundle 内）：数据目录在 ~/Library/Application Support/qing" +
			"（证书、配置、窗口几何都在此），可正常使用；需要 Dock 图标请用 scripts/build-macos.sh 打包。"
	}
	return "qing 以裸二进制方式运行（不在 .app bundle 内）：数据目录在 " + dir +
		"（证书、配置、窗口几何都在此），可正常使用；需要 Dock 图标请用 scripts/build-macos.sh 打包。"
}
