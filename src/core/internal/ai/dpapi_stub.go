//go:build !windows && !darwin

package ai

// 非 Windows/macOS 平台默认无系统 DPAPI：支持通过 SetSecretProtector 注入平台安全存储
// （如 Android Keystore）；未注入时退化为带 "plain:" 前缀的明文标记，绝不静默伪装加密。

import (
	"errors"
	"strings"
	"sync"
)

const (
	dpapiPrefix = "dpapi:"
	plainPrefix = "plain:"
	ksPrefix    = "ks:"
)

var (
	secretProtectorMu sync.RWMutex
	secretProtectFn   func(string) (string, error)
	secretUnprotectFn func(string) (string, error)
)

// SetSecretProtector 注入平台级加解密实现（例如 Android Keystore + JNI）。
// 传 nil 可清除钩子，回退到 plain: 标记模式。
func SetSecretProtector(protect, unprotect func(string) (string, error)) {
	secretProtectorMu.Lock()
	secretProtectFn = protect
	secretUnprotectFn = unprotect
	secretProtectorMu.Unlock()
}

func protectString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	secretProtectorMu.RLock()
	fn := secretProtectFn
	secretProtectorMu.RUnlock()
	if fn != nil {
		enc, err := fn(plain)
		if err != nil {
			return "", err
		}
		if enc == "" {
			return "", errors.New("secret protector returned empty ciphertext")
		}
		return ksPrefix + enc, nil
	}
	return plainPrefix + plain, nil
}

func unprotectString(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	if strings.HasPrefix(enc, ksPrefix) {
		secretProtectorMu.RLock()
		fn := secretUnprotectFn
		secretProtectorMu.RUnlock()
		if fn == nil {
			return "", errors.New("keystore protector not registered")
		}
		return fn(strings.TrimPrefix(enc, ksPrefix))
	}
	if strings.HasPrefix(enc, plainPrefix) {
		return strings.TrimPrefix(enc, plainPrefix), nil
	}
	if strings.HasPrefix(enc, dpapiPrefix) {
		return "", errors.New("dpapi ciphertext is not supported on this platform")
	}
	return enc, nil
}
