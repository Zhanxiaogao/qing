//go:build !windows && !darwin

package ai

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

// installTestSecretProtector 在 Linux 等无系统 DPAPI/Keychain 的平台注入可逆测试加解密钩子，
// 使密钥无明文落盘与回读全链路测试在 Linux 上同样执行真实加密路径，而非 t.Skip。
func installTestSecretProtector(t *testing.T) {
	t.Helper()
	SetSecretProtector(
		func(plain string) (string, error) {
			return "testenc:" + base64.StdEncoding.EncodeToString([]byte(plain)), nil
		},
		func(cipher string) (string, error) {
			if !strings.HasPrefix(cipher, "testenc:") {
				return "", errors.New("invalid test ciphertext")
			}
			raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(cipher, "testenc:"))
			if err != nil {
				return "", err
			}
			return string(raw), nil
		},
	)
	t.Cleanup(func() { SetSecretProtector(nil, nil) })
}
