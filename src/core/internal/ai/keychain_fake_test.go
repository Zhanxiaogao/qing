package ai

// Keychain 测试基座（工单 #13 / KNOWN-ISSUES #2）。
//
// 此前 internal/ai 的密钥往返测试直接执行真实 `security` 子命令：既在本机登录
// Keychain 里留下 qing.ai 残留条目，又因为同名旧条目/非 ASCII 读回格式导致
// TestDPAPIRoundTrip、TestUnprotectLegacyPlaintext 恒挂。现在整个包的测试统一
// 注入 fakeKeychain（runKeychain seam），任何测试都不再触碰系统状态。
//
// fake 模拟的是 security 的**外部行为**（不是实现细节）：
// - add-generic-password：两行一致的 stdin 才存对；不一致/缺失按实测病理行为
// 静默存空串（真实 security 会存空密码且退出码 0——本包若写坏 stdin，往返
// 断言会当场抓住）；
// - find-generic-password：命中返回密码+换行；未命中 exit 44；含非 ASCII 的
// 密码按整串 hex 输出（实测格式，decodeKeychainOutput 的还原对象）。
//
// darwin 生产路径的命令契约（argv 无密码、-w 收尾、stdin 两行）由
// dpapi_keychain_darwin_test.go 经同一 seam 断言；Windows DPAPI 与 linux 桩不
// 走该 seam，行为与此前完全一致。

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
)

// testKeychain 是全包共享的 fake 实例（TestMain 装配）；需要断言调用记录的
// 测试直接读它的 calls。
var testKeychain = &fakeKeychain{items: map[string]string{}}

func TestMain(m *testing.M) {
	runKeychain = testKeychain.run
	os.Exit(m.Run())
}

type fakeKeychainCall struct {
	argv  []string
	stdin string
}

type fakeKeychain struct {
	items map[string]string
	calls []fakeKeychainCall
}

func (f *fakeKeychain) run(argv []string, stdin string) ([]byte, []byte, error) {
	f.calls = append(f.calls, fakeKeychainCall{argv: argv, stdin: stdin})
	if len(argv) < 2 {
		return nil, nil, fmt.Errorf("fake: argv 过短: %v", argv)
	}
	switch argv[1] {
	case "add-generic-password":
		acct, ok := flagValue(argv, "-a")
		if !ok {
			return nil, nil, fmt.Errorf("fake: add 缺 -a: %v", argv)
		}
		lines := strings.Split(stdin, "\n")
		pw := ""
		if len(lines) >= 2 && lines[0] == lines[1] {
			pw = lines[0]
		}
		f.items[acct] = pw
		return nil, []byte("password data for new item: retype password for new item: "), nil
	case "find-generic-password":
		acct, ok := flagValue(argv, "-a")
		if !ok {
			return nil, nil, fmt.Errorf("fake: find 缺 -a: %v", argv)
		}
		pw, found := f.items[acct]
		if !found {
			return nil,
				[]byte("security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain."),
				fmt.Errorf("exit status 44")
		}
		if hasNonASCII(pw) {
			// 真实 security 对含非 ASCII 字节的密码按整串 hex 输出。
			return []byte(hex.EncodeToString([]byte(pw)) + "\n"), nil, nil
		}
		return []byte(pw + "\n"), nil, nil
	}
	return nil, nil, fmt.Errorf("fake: 不支持的子命令 %q", argv[1])
}

// flagValue 取 argv 里 flag 的后一个值（与 security 的 getopt 语义一致）。
func flagValue(argv []string, flag string) (string, bool) {
	for i, a := range argv {
		if a == flag && i+1 < len(argv) {
			return argv[i+1], true
		}
	}
	return "", false
}

func hasNonASCII(s string) bool {
	for _, r := range s {
		if r > 0x7F {
			return true
		}
	}
	return false
}
