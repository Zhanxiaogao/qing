//go:build !windows && !darwin

package ai

// 非 Windows 平台的占位实现：DPAPI 是 Windows 专有的。
// 本工程只发布 Windows 版，这里存在只是为了让 `go vet` / 交叉编译不炸。
// 语义上退化为明文（带 "plain:" 前缀标记），绝不静默当成加密。

import "strings"

const (
	dpapiPrefix = "dpapi:"
	plainPrefix = "plain:"
)

func protectString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	return plainPrefix + plain, nil
}

func unprotectString(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	return strings.TrimPrefix(enc, plainPrefix), nil
}
