package ai

// Keychain security 子命令的执行 seam（工单 #13 / KNOWN-ISSUES #2）。
//
// 抽这个 seam 只为测试：dpapi_darwin 的测试原先直接执行真实 `security`，
// 既往本机登录 Keychain 写 qing.ai 残留条目，又因同名旧条目与非 ASCII 读回
// 格式恒挂（见 KNOWN-ISSUES #2）。测试经 TestMain 注入 fakeKeychain 后不再
// 触碰系统状态；生产路径就是下面的 os/exec 实现，两平台行为零变化——
// Windows 的 DPAPI（dpapi_windows.go）与 linux 桩（dpapi_stub.go）根本不经过
// 这个变量，本文件对它们只是新增代码。
//
// 契约：
// - argv 是完整命令行，**不得包含密码明文**（密码只允许经 stdin）；
// - stdin 为写入子进程标准输入的完整内容，空串表示不挂输入；
// - stdout 与 stderr 分离返回：find 的密码走 stdout，security 的提示文案
// 走 stderr，二者不能混（否则提示噪音会污染读回的密码）。

import (
	"bytes"
	"os/exec"
	"strings"
)

// keychainRunner 是 security 子命令的执行函数形态。
type keychainRunner func(argv []string, stdin string) (stdout []byte, stderr []byte, err error)

// runKeychain 是包级 seam 变量；测试在 TestMain 里替换成 fakeKeychain。
var runKeychain keychainRunner = runKeychainExec

// runKeychainExec 是 seam 的生产实现：os/exec，stdin 有内容才挂管道。
func runKeychainExec(argv []string, stdin string) ([]byte, []byte, error) {
	cmd := exec.Command(argv[0], argv[1:]...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	return out.Bytes(), errOut.Bytes(), err
}
