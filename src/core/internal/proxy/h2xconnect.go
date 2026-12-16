package proxy

// 强制打开 golang.org/x/net/http2 的 RFC 8441（扩展 CONNECT）支持。
//
// # 背景
//
// Go 1.24 起，net/http 与 x/net/http2 都因为 #71128 默认关闭
// SETTINGS_ENABLE_CONNECT_PROTOCOL（包级开关 disableExtendedConnectProtocol 默认 true），
// 只有进程启动前设置 GODEBUG=http2xconnect=1 才打开。在 main 里 Setenv 已经太晚
// —— http2 包的 init 早于 main 执行；而 std 那份是 internal 包，go:linkname 会被链接器拒绝
// （实测：`invalid reference to net/http/internal/http2.disableExtendedConnectProtocol`）。
//
// 所以走 x/net，并用 go:linkname 直接改写它的包级开关。
//
// # 为什么构建必须带 -tags http2legacy
//
// x/net v0.62 起，在 go1.27 下它把**所有自带实现**都用构建约束关掉了
// （`//go:build !(go1.27 && !http2legacy)`），换成 server_wrap.go 薄壳**委托给 std 的 h2**。
// 那份实现读的是 std 自己的开关，本文件改写的是 x/net 的开关 ⇒ 不生效，SETTINGS 不再声明 0x8，
// 浏览器静默回落 h1 WebSocket。
//
// 带上 `-tags http2legacy` 后 x/net 继续用自带实现，linkname 恢复有效。
// 构建脚本与 CI 入口均已统一携带该 tag（见 CONTRIBUTING.md 与 scripts/）；
// 漏带时 TestH2ServerAdvertisesExtendedConnect 会直接红并说明原因，不会静默降级。
//
// # 升级 x/net 时必须确认
//
// 1. 符号仍是 `golang.org/x/net/http2.disableExtendedConnectProtocol`（bool，包级 var）；
// 2. 构建仍带 http2legacy（若换了委托实现，先看新实现有没有官方开关）；
// 3. 重跑 TestH2ServerAdvertisesExtendedConnect（它直接读服务端第一个 SETTINGS 帧断言 0x8=1）。
//
// 安全性：只影响 qing 进程内的 h2 服务端；不改变任何系统环境变量。

import (
	_ "unsafe"

	_ "golang.org/x/net/http2"
)

//go:linkname xhttp2DisableExtendedConnect golang.org/x/net/http2.disableExtendedConnectProtocol
var xhttp2DisableExtendedConnect bool

func init() {
	xhttp2DisableExtendedConnect = false
}
