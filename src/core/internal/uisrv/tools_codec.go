package uisrv

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash"
	"net/http"
	"net/url"
	"strings"

	"qing/core/internal/i18n"
)

// ---------------- 编解码 / Hash / HMAC / 加解密 ----------------

// codecReq 是 /api/codec 的请求体。
type codecReq struct {
	Op       string `json:"op"`       // hash | hmac | encode | decode | encrypt | decrypt
	Algo     string `json:"algo"`     // md5|sha1|…|base64|url|hex|html|unicode|aes|des|3des
	Input    string `json:"input"`    // 文本输入
	InputB64 string `json:"inputB64"` // 二进制输入（优先于 Input）
	Key      string `json:"key"`      // HMAC 密钥 / 对称密钥
	KeyB64   string `json:"keyB64"`
	IV       string `json:"iv"`
	IVB64    string `json:"ivB64"`
	Mode     string `json:"mode"`    // cbc|ecb|cfb|ofb|ctr|gcm
	Padding  string `json:"padding"` // pkcs7|none
	Charset  string `json:"charset"` // utf-8|ascii|iso-8859-1|utf-16le|utf-16be
}

// handleCodec 是统一的编解码端点。
//
// 为什么把二十多个算法塞进一个端点：菜单里 7 个二级共 20+ 项，一个端点 + op/algo
// 两个参数就能全覆盖；前端只需要一个通用窗口，新增算法不用再动路由。
func (a *Server) handleCodec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	var in codecReq
	if !decodeJSONBody(w, r, 16<<20, &in) {
		return
	}
	out, err := runCodec(in)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "output": out})
}

// runCodec 是 handleCodec 的纯函数部分（便于单测）。
func runCodec(in codecReq) (string, error) {
	op := strings.ToLower(strings.TrimSpace(in.Op))
	algo := strings.ToLower(strings.TrimSpace(in.Algo))

	inputBytes, err := codecInputBytes(in)
	if err != nil {
		return "", err
	}

	switch op {
	case "hash":
		h, herr := newHash(algo)
		if herr != nil {
			return "", herr
		}
		_, _ = h.Write(inputBytes)
		return hex.EncodeToString(h.Sum(nil)), nil

	case "hmac":
		// ⚠ 必须每次调用都造**新的** hash 实例：crypto/hmac 在 Go 1.24+ 会检查
		// 「工厂函数是否产生唯一值」，复用同一个实例会直接 panic。
		factory, ferr := newHashFactory(algo)
		if ferr != nil {
			return "", ferr
		}
		keyBytes, kerr := codecKeyBytes(in)
		if kerr != nil {
			return "", kerr
		}
		if len(keyBytes) == 0 {
			return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecHmacNeedKey))
		}
		mac := hmac.New(factory, keyBytes)
		_, _ = mac.Write(inputBytes)
		return hex.EncodeToString(mac.Sum(nil)), nil

	case "encode", "decode":
		return codecText(op, algo, in.Input, inputBytes)

	case "encrypt", "decrypt":
		return codecCipher(op, algo, in, inputBytes)

	default:
		return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecUnknownOp, "op", in.Op))
	}
}

// codecInputBytes 取输入字节：inputB64 优先（二进制场景），否则按 charset 编文本。
func codecInputBytes(in codecReq) ([]byte, error) {
	if strings.TrimSpace(in.InputB64) != "" {
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(in.InputB64))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCodecInputB64Fail, "err", err), err)
		}
		return b, nil
	}
	return encodeCharset(in.Input, in.Charset)
}

func codecKeyBytes(in codecReq) ([]byte, error) {
	if strings.TrimSpace(in.KeyB64) != "" {
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(in.KeyB64))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCodecKeyB64Fail, "err", err), err)
		}
		return b, nil
	}
	return encodeCharset(in.Key, in.Charset)
}

// newHash 按算法名造 hash.Hash（含 SHA-512/224、SHA-512/256 两种截断变体）。
func newHash(algo string) (hash.Hash, error) {
	f, err := newHashFactory(algo)
	if err != nil {
		return nil, err
	}
	return f(), nil
}

// newHashFactory 返回一个「每次调用都造新实例」的工厂函数。
// HMAC 必须用它 —— 见 runCodec 里 hmac 分支的注释。
func newHashFactory(algo string) (func() hash.Hash, error) {
	switch algo {
	case "md5":
		return md5.New, nil
	case "sha1", "sha-1":
		return sha1.New, nil
	case "sha224", "sha-224":
		return sha256.New224, nil
	case "sha256", "sha-256":
		return sha256.New, nil
	case "sha384", "sha-384":
		return sha512.New384, nil
	case "sha512", "sha-512":
		return sha512.New, nil
	case "sha512_224", "sha-512/224", "sha512-224":
		return sha512.New512_224, nil
	case "sha512_256", "sha-512/256", "sha512-256":
		return sha512.New512_256, nil
	default:
		return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecBadHash, "algo", algo))
	}
}

// codecText 处理文本类编解码（Base64 / URL / Hex / HTML 实体 / Unicode 转义）。
func codecText(op, algo, raw string, inputBytes []byte) (string, error) {
	switch algo {
	case "base64":
		if op == "encode" {
			return base64.StdEncoding.EncodeToString(inputBytes), nil
		}
		s := strings.NewReplacer("\r", "", "\n", "", " ", "", "\t", "").Replace(raw)
		s = strings.NewReplacer("-", "+", "_", "/").Replace(s)
		if m := len(s) % 4; m != 0 {
			s += strings.Repeat("=", 4-m)
		}
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return "", fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCodecB64Fail, "err", err), err)
		}
		return string(b), nil

	case "url":
		if op == "encode" {
			return url.QueryEscape(raw), nil
		}
		out, err := url.QueryUnescape(raw)
		if err != nil {
			return "", fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCodecUrlFail, "err", err), err)
		}
		return out, nil

	case "hex":
		if op == "encode" {
			return hex.EncodeToString(inputBytes), nil
		}
		s := strings.NewReplacer(" ", "", "\r", "", "\n", "", "\t", "").Replace(raw)
		b, err := hex.DecodeString(s)
		if err != nil {
			return "", fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCodecHexFail, "err", err), err)
		}
		return string(b), nil

	case "html":
		if op == "encode" {
			r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
			return r.Replace(raw), nil
		}
		r := strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", `"`, "&#39;", "'", "&amp;", "&")
		return r.Replace(raw), nil

	case "unicode":
		if op == "encode" {
			return unicodeEscape(raw), nil
		}
		return unicodeUnescape(raw)

	default:
		return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecBadCodec, "algo", algo))
	}
}

// codecCipher 处理对称加解密（AES / DES / 3DES）。
func codecCipher(op, algo string, in codecReq, inputBytes []byte) (string, error) {
	key, err := codecKeyBytes(in)
	if err != nil {
		return "", err
	}
	if len(key) == 0 {
		return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecMissingKey))
	}
	encrypt := op == "encrypt"

	switch algo {
	case "aes", "des", "3des", "tripledes":
		block, berr := newSymmetricBlock(algo, key)
		if berr != nil {
			return "", berr
		}
		return runBlockCipher(block, in, inputBytes, encrypt)
	default:
		return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecBadCipher, "algo", algo))
	}
}

func newSymmetricBlock(algo string, key []byte) (cipher.Block, error) {
	switch algo {
	case "aes":
		switch len(key) {
		case 16, 24, 32:
		default:
			return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecAesKeyLen, "n", len(key)))
		}
		return aes.NewCipher(key)
	case "des":
		if len(key) != 8 {
			return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecDesKeyLen, "n", len(key)))
		}
		return des.NewCipher(key)
	case "3des", "tripledes":
		switch len(key) {
		case 24:
		case 16:
			key = append(append([]byte{}, key...), key[:8]...)
		default:
			return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecTdesKeyLen, "n", len(key)))
		}
		return des.NewTripleDESCipher(key)
	}
	return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecBadAlgo, "algo", algo))
}

// runBlockCipher 按 mode/padding 执行一次分组密码。
func runBlockCipher(block cipher.Block, in codecReq, inputBytes []byte, encrypt bool) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = "cbc"
	}
	padding := strings.ToLower(strings.TrimSpace(in.Padding))
	if padding == "" {
		padding = "pkcs7"
	}

	iv, err := codecIVBytes(in)
	if err != nil {
		return "", err
	}
	bs := block.BlockSize()

	if mode != "ecb" && mode != "gcm" && len(iv) != bs {
		return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecIvLen, "bs", bs, "n", len(iv)))
	}

	switch mode {
	case "gcm":
		gcm, gerr := cipher.NewGCM(block)
		if gerr != nil {
			return "", fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCodecGcmInit, "err", gerr), gerr)
		}
		if len(iv) != gcm.NonceSize() {
			return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecGcmNonce, "need", gcm.NonceSize(), "n", len(iv)))
		}
		if encrypt {
			return base64.StdEncoding.EncodeToString(gcm.Seal(nil, iv, inputBytes, nil)), nil
		}
		out, oerr := gcm.Open(nil, iv, inputBytes, nil)
		if oerr != nil {
			return "", fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCodecGcmDecrypt, "err", oerr), oerr)
		}
		return string(out), nil

	case "cbc", "ecb", "cfb", "ofb", "ctr":
		data := inputBytes
		// CFB / OFB / CTR 是**流模式**：按字节异或，不需要块对齐、也不做 PKCS7 填充。
		// （只有 CBC / ECB 这类分组模式才要 padding。）
		isStreamMode := mode == "cfb" || mode == "ofb" || mode == "ctr"
		if isStreamMode {
			padding = "none"
		}
		if encrypt {
			if padding == "pkcs7" {
				data = pkcs7Pad(data, bs)
			} else if !isStreamMode && len(data)%bs != 0 {
				return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecPlainAlign, "n", len(data), "bs", bs))
			}
		} else if padding == "pkcs7" && len(data) > 0 && len(data)%bs != 0 {
			return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecCipherAlignPkcs7, "n", len(data), "bs", bs))
		}

		out := make([]byte, len(data))
		switch mode {
		case "cbc":
			if encrypt {
				cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, data)
			} else {
				if len(data)%bs != 0 {
					return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecCipherAlign, "bs", bs))
				}
				cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, data)
			}
		case "ecb":
			for i := 0; i < len(data); i += bs {
				if encrypt {
					block.Encrypt(out[i:i+bs], data[i:i+bs])
				} else {
					block.Decrypt(out[i:i+bs], data[i:i+bs])
				}
			}
		case "cfb":
			if encrypt {
				cipher.NewCFBEncrypter(block, iv).XORKeyStream(out, data)
			} else {
				cipher.NewCFBDecrypter(block, iv).XORKeyStream(out, data)
			}
		case "ofb":
			cipher.NewOFB(block, iv).XORKeyStream(out, data)
		case "ctr":
			cipher.NewCTR(block, iv).XORKeyStream(out, data)
		}

		if !encrypt && padding == "pkcs7" {
			un, uerr := pkcs7Unpad(out, bs)
			if uerr != nil {
				return "", uerr
			}
			out = un
		}
		if encrypt {
			return base64.StdEncoding.EncodeToString(out), nil
		}
		return string(out), nil
	}
	return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecBadMode, "mode", mode))
}

func codecIVBytes(in codecReq) ([]byte, error) {
	if strings.TrimSpace(in.IVB64) != "" {
		b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(in.IVB64))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", i18n.TActive(i18n.KeyCoreCodecIvB64Fail, "err", err), err)
		}
		return b, nil
	}
	if strings.TrimSpace(in.IV) != "" {
		return []byte(in.IV), nil
	}
	return nil, nil
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	pad := blockSize - len(data)%blockSize
	return append(data, bytes.Repeat([]byte{byte(pad)}, pad)...)
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecPkcs7Len, "n", len(data)))
	}
	pad := int(data[len(data)-1])
	if pad == 0 || pad > blockSize || pad > len(data) {
		return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecPkcs7Pad, "pad", pad))
	}
	for _, b := range data[len(data)-pad:] {
		if int(b) != pad {
			return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecPkcs7Mismatch))
		}
	}
	return data[:len(data)-pad], nil
}

// encodeCharset 把文本按指定字符集编码成字节。
// 只实现 UTF-8 / ASCII / ISO-8859-1 / UTF-16；GBK 需要 x/text 依赖（当前未引入），
// 遇到 gbk 明确报错而不是静默按 UTF-8 处理。
func encodeCharset(s, charset string) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "", "utf-8", "utf8":
		return []byte(s), nil
	case "ascii", "us-ascii":
		for _, r := range s {
			if r > 127 {
				return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecNonAscii))
			}
		}
		return []byte(s), nil
	case "iso-8859-1", "latin1", "latin-1":
		out := make([]byte, 0, len(s))
		for _, r := range s {
			if r > 255 {
				return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecNonLatin1, "code", fmt.Sprintf("U+%04X", r)))
			}
			out = append(out, byte(r))
		}
		return out, nil
	case "utf-16le":
		return utf16Bytes(s, false), nil
	case "utf-16be":
		return utf16Bytes(s, true), nil
	case "gbk":
		return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecNoGbk))
	default:
		return nil, fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecBadCharset, "charset", charset))
	}
}

func utf16Bytes(s string, bigEndian bool) []byte {
	out := make([]byte, 0, len(s)*2)
	put := func(v uint16) {
		if bigEndian {
			out = append(out, byte(v>>8), byte(v))
		} else {
			out = append(out, byte(v), byte(v>>8))
		}
	}
	for _, r := range s {
		if r > 0xFFFF {
			r -= 0x10000
			put(uint16(0xD800 + (r >> 10)))
			put(uint16(0xDC00 + (r & 0x3FF)))
			continue
		}
		put(uint16(r))
	}
	return out
}

func unicodeEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 128 {
			b.WriteRune(r)
			continue
		}
		if r > 0xFFFF {
			b.WriteString(fmt.Sprintf("\\u%04X\\u%04X",
				0xD800+((r-0x10000)>>10), 0xDC00+((r-0x10000)&0x3FF)))
			continue
		}
		b.WriteString(fmt.Sprintf("\\u%04X", r))
	}
	return b.String()
}

func unicodeUnescape(s string) (string, error) {
	var b strings.Builder
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		if runes[i] != '\\' || i+1 >= len(runes) {
			b.WriteRune(runes[i])
			continue
		}
		switch runes[i+1] {
		case 'u':
			if i+6 > len(runes) {
				return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecUnicodeIncomplete, "pos", i))
			}
			var code int
			if _, err := fmt.Sscanf(string(runes[i+2:i+6]), "%04X", &code); err != nil {
				return "", fmt.Errorf("%s", i18n.TActive(i18n.KeyCoreCodecUnicodeInvalid, "pos", i, "err", err))
			}
			b.WriteRune(rune(code))
			i += 5
		case 'n':
			b.WriteRune('\n')
			i++
		case 'r':
			b.WriteRune('\r')
			i++
		case 't':
			b.WriteRune('\t')
			i++
		case '\\':
			b.WriteRune('\\')
			i++
		default:
			b.WriteRune(runes[i])
		}
	}
	return b.String(), nil
}
