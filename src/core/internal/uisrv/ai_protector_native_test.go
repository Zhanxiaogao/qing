//go:build windows || darwin

package uisrv

import "testing"

// installTestAISecretProtector 在 Windows / macOS 上直接使用原生密钥加密通路。
func installTestAISecretProtector(t *testing.T) {
	t.Helper()
}
