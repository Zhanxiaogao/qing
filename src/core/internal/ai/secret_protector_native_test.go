//go:build windows || darwin

package ai

import "testing"

// installTestSecretProtector 在 Windows / macOS 上无需注入，直接走原生 DPAPI / Keychain。
func installTestSecretProtector(t *testing.T) {
	t.Helper()
}
