//go:build http2legacy

package proxy

// h2LegacyBuild 在带 -tags http2legacy 构建时为 true。
//
// 该 tag 不是可选优化，而是 RFC 8441 的前提：x/net v0.62 在 go1.27 下会用 std 的 h2 薄壳
// 替代自带实现，h2xconnect.go 的 linkname 就写到一个没人读的变量上。
// 测试与运行期自检都靠这个常量区分「真的没声明 0x8」和「构建漏了 tag」。
const h2LegacyBuild = true
