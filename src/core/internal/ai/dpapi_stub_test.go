//go:build !windows && !darwin

package ai

import (
	"errors"
	"strings"
	"testing"
)

func TestSecretProtector_KeystoreAndPlainCompat(t *testing.T) {
	defer SetSecretProtector(nil, nil)

	// 未注入钩子：退化为 plain: 前缀标记
	enc, err := protectString("re123456")
	if err != nil {
		t.Fatalf("protectString plain failed: %v", err)
	}
	if !strings.HasPrefix(enc, plainPrefix) {
		t.Fatalf("expected plain prefix, got %q", enc)
	}
	dec, err := unprotectString(enc)
	if err != nil || dec != "re123456" {
		t.Fatalf("unprotectString plain = (%q, %v)", dec, err)
	}

	// 注入 Keystore 钩子：写入带 ks: 前缀并可正常解密
	SetSecretProtector(
		func(p string) (string, error) { return "ENC:" + p, nil },
		func(c string) (string, error) {
			if !strings.HasPrefix(c, "ENC:") {
				return "", errors.New("bad cipher")
			}
			return strings.TrimPrefix(c, "ENC:"), nil
		},
	)
	ksEnc, err := protectString("reSecret")
	if err != nil {
		t.Fatalf("protectString ks failed: %v", err)
	}
	if ksEnc != "ks:ENC:reSecret" {
		t.Fatalf("unexpected ks ciphertext: %q", ksEnc)
	}
	ksDec, err := unprotectString(ksEnc)
	if err != nil || ksDec != "reSecret" {
		t.Fatalf("unprotectString ks = (%q, %v)", ksDec, err)
	}
	// 旧 plain: 密文仍可兼容读取
	if old, err := unprotectString("plain:reLegacy"); err != nil || old != "reLegacy" {
		t.Fatalf("legacy plain compat failed: (%q, %v)", old, err)
	}

	// 未注入钩子时拒绝静默把 ks: 当明文
	SetSecretProtector(nil, nil)
	if _, err := unprotectString(ksEnc); err == nil {
		t.Fatalf("expected error when ks protector is missing")
	}
}
