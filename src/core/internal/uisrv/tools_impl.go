package uisrv

// tools_api.go 的平台相关实现。
//
// 只有两件事必须按平台分文件：
// - applyHideWindow：Windows 下执行外部命令时不弹黑窗
// - encodePKCS12PublicOnly：PKCS#12 的最小编码（纯 Go，与平台无关，但放这里便于集中看）
//
// 其余逻辑都在 tools_api.go（纯逻辑，可无平台依赖地单测）。

import (
	"crypto/x509"
	"errors"
	"os/exec"
	"strconv"
	"strings"

	"qing/core/internal/i18n"
)

// encodePKCS12PublicOnly 打一个**只含证书、不含私钥**的最小 PKCS#12。
//
// 为什么要自己写：标准库没有 p12 编码；引第三方库只为这一处用途不值当。
// 这里用的是 PKCS#12 的「certBag only」形态，口令留空、不做 MAC。
func encodePKCS12PublicOnly(cert *x509.Certificate) ([]byte, error) {
	if cert == nil || len(cert.Raw) == 0 {
		return nil, errors.New(i18n.TActive(i18n.KeyCoreErrNoCertToExport))
	}
	// CertBag ::= SEQUENCE { certId OID, certValue [0] EXPLICIT OCTET STRING }
	certBag := asn1Seq(
		asn1OID(oidCertTypeX509),
		asn1Explicit(0, asn1OctetString(cert.Raw)),
	)
	// SafeBag ::= SEQUENCE { bagId OID, bagValue [0] EXPLICIT CertBag }
	safeBag := asn1Seq(
		asn1OID(oidCertBag),
		asn1Explicit(0, certBag),
	)
	// SafeContents ::= SEQUENCE OF SafeBag
	safeContents := asn1Seq(safeBag)
	// AuthenticatedSafe ::= SEQUENCE OF ContentInfo
	content := asn1Seq(
		asn1OID(oidData),
		asn1Explicit(0, asn1OctetString(safeContents)),
	)
	authSafe := asn1Seq(
		asn1OID(oidData),
		asn1Explicit(0, asn1OctetString(asn1Seq(content))),
	)
	// PFX ::= SEQUENCE { version INTEGER(3), authSafe ContentInfo }
	return asn1Seq(asn1Int(3), authSafe), nil
}

// 最小 ASN.1 编码工具（只覆盖本文件需要的几种类型）。
const (
	oidData         = "1.2.840.113549.1.7.1"
	oidCertBag      = "1.2.840.113549.1.12.10.1.3"
	oidCertTypeX509 = "1.2.840.113549.1.9.22.1"
)

func asn1Len(n int) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}
	var tmp [4]byte
	i := len(tmp)
	for n > 0 {
		i--
		tmp[i] = byte(n)
		n >>= 8
	}
	out := []byte{byte(0x80 | (len(tmp) - i))}
	return append(out, tmp[i:]...)
}

func asn1Wrap(tag byte, body []byte) []byte {
	out := []byte{tag}
	out = append(out, asn1Len(len(body))...)
	return append(out, body...)
}

func asn1Seq(parts ...[]byte) []byte {
	var body []byte
	for _, p := range parts {
		body = append(body, p...)
	}
	return asn1Wrap(0x30, body)
}

func asn1Int(v int) []byte {
	if v == 0 {
		return []byte{0x02, 0x01, 0x00}
	}
	var b []byte
	for v > 0 {
		b = append([]byte{byte(v)}, b...)
		v >>= 8
	}
	if b[0]&0x80 != 0 {
		b = append([]byte{0}, b...)
	}
	return asn1Wrap(0x02, b)
}

func asn1OctetString(b []byte) []byte { return asn1Wrap(0x04, b) }

func asn1Explicit(tagNum int, inner []byte) []byte {
	return asn1Wrap(byte(0xA0+tagNum), inner)
}

func asn1OID(oid string) []byte {
	parts := strings.Split(oid, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		nums = append(nums, n)
	}
	if len(nums) < 2 {
		return nil
	}
	var body []byte
	body = append(body, byte(nums[0]*40+nums[1]))
	for _, n := range nums[2:] {
		var enc []byte
		enc = append(enc, byte(n&0x7F))
		n >>= 7
		for n > 0 {
			enc = append([]byte{byte(0x80 | (n & 0x7F))}, enc...)
			n >>= 7
		}
		body = append(body, enc...)
	}
	return asn1Wrap(0x06, body)
}

// applyHideWindow 在 Windows 下给 cmd 加 CREATE_NO_WINDOW，避免执行 keytool 时闪黑窗。
// 非 Windows 平台是空实现（见 tools_impl_other.go）。
var applyHideWindow = func(cmd *exec.Cmd) {}

// openExternalURL 在系统默认浏览器打开指定 http/https URL（平台实现见 tools_impl_*.go）。
var openExternalURL = func(rawURL string) error { return nil }
