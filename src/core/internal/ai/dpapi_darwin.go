//go:build darwin

package ai

// macOS 的密钥保护：写进 login keychain，而不是明文落盘。
//
// macOS 没有 DPAPI，等价物是 Keychain Generic Password：
// security add-generic-password -U -a <account> -s qing.ai -w
// security find-generic-password -a <account> -s qing.ai -w
//
// account 用 SHA-256(明文) 前 8 字节，有两个好处：
// - 配置文件里不出现任何明文片段（只有 kc:qing-ai-xxxx）；
// - 同一明文重复保存时 -U 更新同一条，不会堆一堆重复项。
//
// 密码通道（工单 #13）：写入时 -w 是**最后一个参数且后面不跟值**，security
// 进入 Apple 文档化的提示模式（`add-generic-password -h` 末行：Specify -w as
// the last option to be prompted），从 stdin 读两行「密码 + 复核」。密码只存在
// 于 stdin，argv 里没有它，ps 采样窗口拿不到。两条工程约束：
// - 含换行/回车的密码无法走行式 stdin，直接明确报错（API Key 实际不含换行；
// 不能学旧行为静默存坏——实测 security 两行不一致时会存入空密码且退出码 0）；
// - 两行必须由同一段内存字符串写出，本函数保证了这一点。
//
// 读回注意：find -w 对含非 ASCII 字节的密码把整串按 hex 输出（实测中文 API Key
// 读回纯 hex 文本，旧实现原样透出导致中文密钥往返必坏）；decodeKeychainOutput
// 做还原。无前缀的串按明文放行（与 Windows 版/dpapi_stub 的文档化契约一致）。
//
// 命令执行经 runKeychain seam（keychain_run.go）：测试注入 fake，不再触碰真实
// 登录 Keychain（KNOWN-ISSUES #2）。

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	keychainPrefix = "kc:"
	plainPrefix    = "plain:"
	keychainSvc    = "qing.ai"
	// dpapiPrefix 只在 darwin 用来给出「这是 Windows 密文」的提示（dpapi_windows.go /
	// dpapi_stub.go 各有同名定义，但都按构建标签互斥编译）。
	dpapiPrefix = "dpapi:"
)

func protectString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if strings.ContainsAny(plain, "\n\r") {
		return "", fmt.Errorf("API Key 不能包含换行符（macOS Keychain 行式 stdin 通道限制）")
	}
	sum := sha256.Sum256([]byte(plain))
	acct := "qing-ai-" + hex.EncodeToString(sum[:8])
	// -w 必须是最后一个参数：后面不跟值才触发提示模式（stdin 两行）。
	argv := []string{
		"security", "add-generic-password",
		"-U", "-a", acct, "-s", keychainSvc, "-w",
	}
	out, errOut, err := runKeychain(argv, plain+"\n"+plain+"\n")
	if err != nil {
		return "", fmt.Errorf("写入 Keychain 失败: %v\n%s", err, strings.TrimSpace(string(out)+string(errOut)))
	}
	return keychainPrefix + acct, nil
}

func unprotectString(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	switch {
	case strings.HasPrefix(enc, keychainPrefix):
		acct := strings.TrimPrefix(enc, keychainPrefix)
		out, _, err := runKeychain([]string{
			"security", "find-generic-password",
			"-a", acct, "-s", keychainSvc, "-w",
		}, "")
		if err != nil {
			return "", fmt.Errorf("从 Keychain 读取失败: %w", err)
		}
		return decodeKeychainOutput(strings.TrimRight(string(out), "\r\n")), nil
	case strings.HasPrefix(enc, plainPrefix):
		// 兼容旧版非 Windows 桩写下的明文
		return strings.TrimPrefix(enc, plainPrefix), nil
	case strings.HasPrefix(enc, dpapiPrefix):
		return "", fmt.Errorf("无法解开该密文（来自 Windows DPAPI，请在 mac 上重新填写 API Key）")
	}
	// 无前缀：按明文放行（手工编辑 / 早期数据；与 Windows 版、dpapi_stub 同契约）。
	return enc, nil
}

// decodeKeychainOutput 还原 find-generic-password -w 的输出。
//
// security 对含非 ASCII 字节的密码把**整串**按 hex 打印（实测 "sk-abc中文" 读回
// "736b2d616263e4b8ade69687"），纯 ASCII 密码原样输出。这里只在「输出是偶数长
// 纯 hex 且能解出含非 ASCII 字符的合法 UTF-8」时还原——纯 ASCII 密码不会走 hex
// 输出，所以误判只剩「密钥本身恰好是能解出非 ASCII UTF-8 的 hex 串」这一病态
// 角落；而旧实现对所有非 ASCII 密钥必然返回 hex 原文，两害相权取其轻。
func decodeKeychainOutput(s string) string {
	if s == "" || len(s)%2 != 0 {
		return s
	}
	for i := 0; i < len(s); i++ {
		if !isHexByte(s[i]) {
			return s
		}
	}
	raw, err := hex.DecodeString(s)
	if err != nil || !utf8.Valid(raw) {
		return s
	}
	for _, b := range raw {
		if b > 0x7F {
			return string(raw)
		}
	}
	return s
}

func isHexByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}
