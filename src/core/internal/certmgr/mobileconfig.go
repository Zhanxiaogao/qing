package certmgr

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"strings"

	"qing/core/internal/i18n"
)

// BuildMobileConfig 将单张 X.509 公钥证书（DER）封装为未签名的 Apple .mobileconfig 描述文件。
//
// 为什么用基于证书指纹派生的确定性 Identifier 与 UUID：
// 同一张根 CA 多次导出时保持一致，便于 iOS 重复下载时覆盖更新而非堆叠同名描述文件；
// 桌面端重新生成根 CA 后指纹随之变化，避免与旧描述文件混淆。
// 仅封装公钥证书 DER，并经 x509.ParseCertificate 校验，防止误将私钥或无效字节写入描述文件。
// BuildMobileConfig 将单张 X.509 公钥证书（DER）按当前生效语言封装为未签名的 Apple .mobileconfig 描述文件。
func BuildMobileConfig(certDER []byte, displayName string) ([]byte, error) {
	return BuildMobileConfigLocale(certDER, displayName, i18n.ActiveLocale())
}

// BuildMobileConfigLocale 将单张 X.509 公钥证书（DER）按指定语言封装为未签名的 Apple .mobileconfig 描述文件。
func BuildMobileConfigLocale(certDER []byte, displayName, locale string) ([]byte, error) {
	if len(certDER) == 0 {
		return nil, fmt.Errorf("%s", i18n.T(locale, i18n.KeyCoreCertMcDerEmpty))
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", i18n.T(locale, i18n.KeyCoreCertMcDerInvalid, "err", err), err)
	}
	sum := sha256.Sum256(cert.Raw)
	shortHash := strings.ToUpper(hex.EncodeToString(sum[:6]))
	name := strings.TrimSpace(displayName)
	if name == "" {
		cn := strings.TrimSpace(cert.Subject.CommonName)
		if cn == "" {
			cn = "qing Root CA"
		}
		name = fmt.Sprintf("%s (%s)", cn, shortHash)
	}
	escapedName, err := xmlEscapeString(name)
	if err != nil {
		return nil, err
	}
	escapedPayloadDesc, err := xmlEscapeString(i18n.T(locale, i18n.KeyCoreCertMcPayloadDesc))
	if err != nil {
		return nil, err
	}
	escapedRootDesc, err := xmlEscapeString(i18n.T(locale, i18n.KeyCoreCertMcRootDesc))
	if err != nil {
		return nil, err
	}
	b64 := wrapBase64(cert.Raw, 76)
	profileUUID := deterministicUUID(cert.Raw, "profile")
	payloadUUID := deterministicUUID(cert.Raw, "root-cert")
	idSuffix := strings.ToLower(shortHash)

	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	buf.WriteString(`<plist version="1.0">` + "\n")
	buf.WriteString(`<dict>` + "\n")
	buf.WriteString(`	<key>PayloadContent</key>` + "\n")
	buf.WriteString(`	<array>` + "\n")
	buf.WriteString(`		<dict>` + "\n")
	buf.WriteString(`			<key>PayloadCertificateFileName</key>` + "\n")
	buf.WriteString(`			<string>qing-ca.crt</string>` + "\n")
	buf.WriteString(`			<key>PayloadContent</key>` + "\n")
	buf.WriteString("			<data>\n")
	buf.WriteString(b64)
	buf.WriteString("\n\t\t\t</data>\n")
	buf.WriteString(`			<key>PayloadDescription</key>` + "\n")
	buf.WriteString("\t\t\t<string>" + escapedPayloadDesc + "</string>\n")
	buf.WriteString(`			<key>PayloadDisplayName</key>` + "\n")
	buf.WriteString("			<string>" + escapedName + "</string>\n")
	buf.WriteString(`			<key>PayloadIdentifier</key>` + "\n")
	buf.WriteString("			<string>local.qing.rootca.cert." + idSuffix + "</string>\n")
	buf.WriteString(`			<key>PayloadType</key>` + "\n")
	buf.WriteString(`			<string>com.apple.security.root</string>` + "\n")
	buf.WriteString(`			<key>PayloadUUID</key>` + "\n")
	buf.WriteString("			<string>" + payloadUUID + "</string>\n")
	buf.WriteString(`			<key>PayloadVersion</key>` + "\n")
	buf.WriteString(`			<integer>1</integer>` + "\n")
	buf.WriteString(`		</dict>` + "\n")
	buf.WriteString(`	</array>` + "\n")
	buf.WriteString(`	<key>PayloadDescription</key>` + "\n")
	buf.WriteString("\t<string>" + escapedRootDesc + "</string>\n")
	buf.WriteString(`	<key>PayloadDisplayName</key>` + "\n")
	buf.WriteString("	<string>" + escapedName + "</string>\n")
	buf.WriteString(`	<key>PayloadIdentifier</key>` + "\n")
	buf.WriteString("	<string>local.qing.rootca." + idSuffix + "</string>\n")
	buf.WriteString(`	<key>PayloadOrganization</key>` + "\n")
	buf.WriteString(`	<string>qing</string>` + "\n")
	buf.WriteString(`	<key>PayloadRemovalDisallowed</key>` + "\n")
	buf.WriteString(`	<false/>` + "\n")
	buf.WriteString(`	<key>PayloadType</key>` + "\n")
	buf.WriteString(`	<string>Configuration</string>` + "\n")
	buf.WriteString(`	<key>PayloadUUID</key>` + "\n")
	buf.WriteString("	<string>" + profileUUID + "</string>\n")
	buf.WriteString(`	<key>PayloadVersion</key>` + "\n")
	buf.WriteString(`	<integer>1</integer>` + "\n")
	buf.WriteString(`</dict>` + "\n")
	buf.WriteString(`</plist>` + "\n")
	return buf.Bytes(), nil
}

// CAMobileConfigBytes 返回当前对外生效根 CA 的未签名 iOS 描述文件（.mobileconfig，仅公钥证书）。
func (m *Manager) CAMobileConfigBytes() ([]byte, error) {
	return m.CAMobileConfigBytesLocale(i18n.ActiveLocale())
}

// CAMobileConfigBytesLocale 按指定语言返回当前对外生效根 CA 的未签名 iOS 描述文件。
func (m *Manager) CAMobileConfigBytesLocale(locale string) ([]byte, error) {
	der := m.CADERBytes()
	if len(der) == 0 {
		return nil, fmt.Errorf("%s", i18n.T(locale, i18n.KeyCoreCertCaUnavailable))
	}
	return BuildMobileConfigLocale(der, "", locale)
}

func xmlEscapeString(s string) (string, error) {
	var buf bytes.Buffer
	if err := xml.EscapeText(&buf, []byte(s)); err != nil {
		return "", fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCertXmlEscapeFail, "err", err), err)
	}
	return buf.String(), nil
}

func wrapBase64(data []byte, lineLen int) string {
	encoded := base64.StdEncoding.EncodeToString(data)
	if lineLen <= 0 || len(encoded) <= lineLen {
		return "\t\t\t" + encoded
	}
	var out strings.Builder
	for i := 0; i < len(encoded); i += lineLen {
		if i > 0 {
			out.WriteByte('\n')
		}
		end := i + lineLen
		if end > len(encoded) {
			end = len(encoded)
		}
		out.WriteString("\t\t\t")
		out.WriteString(encoded[i:end])
	}
	return out.String()
}

func deterministicUUID(seed []byte, label string) string {
	h := sha256.New()
	h.Write([]byte("qing-mobileconfig:"))
	h.Write([]byte(label))
	h.Write([]byte{0})
	h.Write(seed)
	sum := h.Sum(nil)
	// 设置 RFC 4122 版本位（v4 布局）与变体位，确保苹果解析器视作标准 UUID。
	var b [16]byte
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08X-%04X-%04X-%04X-%012X", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
