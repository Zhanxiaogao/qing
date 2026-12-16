//go:build !http2legacy

package proxy

// h2LegacyBuild 在**没带** -tags http2legacy 构建时为 false。
//
// 这种构建下 x/net v0.62 在 go1.27 上会把 h2 换成 std 的薄壳，h2xconnect.go 的 linkname
// 失效 ⇒ 服务端不再声明 SETTINGS_ENABLE_CONNECT_PROTOCOL，浏览器回落 h1 WebSocket。
// 功能仍可用，但 RFC 8441 静默降级；测试会因此变红并把原因说清楚。
const h2LegacyBuild = false
