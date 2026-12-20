//go:build !windows && !darwin

package uisrv

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"qing/core/internal/ai"
)

// installTestAISecretProtector 在 Linux 上注入可逆测试加解密器，
// 使 /api/ai/config 的无明文落盘与脱敏回归测试在 Linux 上真实运行。
func installTestAISecretProtector(t *testing.T) {
	t.Helper()
	ai.SetSecretProtector(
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
	t.Cleanup(func() { ai.SetSecretProtector(nil, nil) })
}
