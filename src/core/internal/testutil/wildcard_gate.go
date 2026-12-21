package testutil

import (
	"runtime"
	"testing"
)

// RequireWildcardBind 用于必须绑定非回环/通配地址（0.0.0.0 / :0 / [::] / 物理网卡 IP）的测试。
// 在 Windows 本地开发机上，go test 每次编译出随机临时路径的 *.test.exe，绑定通配/非回环地址会持续触发
// Windows Defender 防火墙入站放行弹窗（带管理员盾牌）；因此 Windows 本地默认跳过，仅在 CI 或显式设置
// QING_TEST_WILDCARD=1 时执行。非 Windows 平台不受影响，始终运行。
func RequireWildcardBind(t testing.TB) {
	t.Helper()
	if runtime.GOOS == "windows" && !IsCloudCI() && !isTruthyEnv("QING_TEST_WILDCARD") {
		t.Skip("skip wildcard/non-loopback bind test on local Windows to avoid firewall prompt; set QING_TEST_WILDCARD=1 or run in CI")
	}
}
