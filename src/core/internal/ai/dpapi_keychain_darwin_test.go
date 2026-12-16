//go:build darwin

package ai

// macOS Keychain 通道的命令契约测试（工单 #13）。
//
// AC：Keychain 读写过程中密码不出现在 argv（ps 窗口期内不可被窥探）。
// fakeKeychain 记录每一次调用的完整 argv 与 stdin，正好用来断言这条契约——
// 真实 security 由 scripts/build-macos.sh 产物人工验收（security -w 收尾
// 提示模式是 Apple 文档化行为，见 add-generic-password -h 输出末行）。

import (
	"encoding/hex"
	"strings"
	"testing"
)

// protectString 的 argv/stdin 契约：-w 是最后一个参数（触发 security 的 stdin
// 提示模式），argv 任何位置都没有密码明文，stdin 恰好是两行一致的密码。
func TestKeychainProtectStdinContract(t *testing.T) {
	const secret = "sk-secret-argv-セ-cret"
	before := len(testKeychain.calls)

	enc, err := protectString(secret)
	if err != nil {
		t.Fatalf("protect: %v", err)
	}
	if !strings.HasPrefix(enc, keychainPrefix) {
		t.Fatalf("保护串应带 kc: 前缀: %q", enc)
	}
	if strings.Contains(enc, secret) {
		t.Fatalf("保护串里出现明文: %q", enc)
	}

	if len(testKeychain.calls) != before+1 {
		t.Fatalf("应恰好一次命令调用，实际 %d 次", len(testKeychain.calls)-before)
	}
	call := testKeychain.calls[before]

	if !strings.HasPrefix(call.argv[0], "security") || call.argv[1] != "add-generic-password" {
		t.Fatalf("应为 security add-generic-password: %v", call.argv)
	}
	if call.argv[len(call.argv)-1] != "-w" {
		t.Fatalf("-w 必须是最后一个参数（触发 stdin 提示模式，Apple 文档化行为）: %v", call.argv)
	}
	if strings.Contains(strings.Join(call.argv, "\x00"), secret) {
		t.Fatalf("密码出现在 argv（ps 可窥探）: %v", call.argv)
	}
	if got, want := call.stdin, secret+"\n"+secret+"\n"; got != want {
		t.Fatalf("stdin 应为两行一致密码: got %q want %q", got, want)
	}

	// 读回走 find：argv 同样无密码；fake 返回的密码在 stdout（读回通道无外泄问题）。
	before = len(testKeychain.calls)
	got, err := unprotectString(enc)
	if err != nil || got != secret {
		t.Fatalf("roundtrip: %q %v", got, err)
	}
	if len(testKeychain.calls) != before+1 {
		t.Fatalf("读回应恰好一次命令调用")
	}
	find := testKeychain.calls[before]
	if find.argv[1] != "find-generic-password" {
		t.Fatalf("读回应为 find-generic-password: %v", find.argv)
	}
	if strings.Contains(strings.Join(find.argv, "\x00"), secret) {
		t.Fatalf("读回 argv 里出现密码: %v", find.argv)
	}
	if find.stdin != "" {
		t.Fatalf("读回不应写 stdin: %q", find.stdin)
	}
}

// protectString 拒绝含换行的密码：行式 stdin 无法承载，明确报错好过静默存坏
// （security 两行不一致时会静默存空密码且退出码 0，实测）。
func TestKeychainProtectRejectsNewline(t *testing.T) {
	before := len(testKeychain.calls)
	if _, err := protectString("line1\nline2"); err == nil {
		t.Fatal("含换行的密码应报错")
	}
	if _, err := protectString("line1\r\nline2"); err == nil {
		t.Fatal("含回车的密码应报错")
	}
	if after := len(testKeychain.calls); after != before {
		t.Fatalf("拒绝路径不应发命令，多出 %d 次", after-before)
	}
}

// 空密码不落库也不发命令（空 Key 意味着「没配」，历史上一直这么处理）。
func TestKeychainProtectEmptyNoop(t *testing.T) {
	before := len(testKeychain.calls)
	enc, err := protectString("")
	if err != nil || enc != "" {
		t.Fatalf("protect(\"\") = %q, %v", enc, err)
	}
	if after := len(testKeychain.calls); after != before {
		t.Fatalf("空密码不应发命令，多出 %d 次", after-before)
	}
}

// decodeKeychainOutput 还原 security find-generic-password -w 的两种输出形态：
// 纯 ASCII 原样；整串 hex（含非 ASCII 字节的密码实测输出形态）解回 UTF-8。
// 解码只在「能解出非 ASCII」时进行，纯 hex 外观的 ASCII 密钥原样放行。
func TestKeychainDecodeHexOutput(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"hello", "hello"},
		{"", ""},
		{"abc", "abc"},               // 奇数长度，不可能是 hex 载荷
		{"zz-not-hex", "zz-not-hex"}, // 非 hex 字符
		{"abcd1234", "abcd1234"},     // 纯 hex 但解出非法 UTF-8（控制字节）
		{"68656c6c6f", "68656c6c6f"}, // hex 解出纯 ASCII：不还原（保护 hex 外观密钥）
		{hex.EncodeToString([]byte("sk-abc中文")), "sk-abc中文"},
		{hex.EncodeToString([]byte("包含中文的密钥🔑")), "包含中文的密钥🔑"},
	}
	for _, c := range cases {
		if got := decodeKeychainOutput(c.in); got != c.want {
			t.Fatalf("decodeKeychainOutput(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
