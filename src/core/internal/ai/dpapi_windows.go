//go:build windows

package ai

// DPAPI 加解密（Windows 数据保护 API）。
//
// 为什么用 DPAPI 而不是自己的加密：API Key 要落的盘（%APPDATA%\qing\ai.json）对当前用户可读，
// 任何「用程序内置密钥加密」的方案都等于没加密（密钥就在同一个 exe 里）。
// DPAPI 的密钥材料由 Windows 按「当前用户 + 当前机器」托管，只有同一个用户能解 ——
// 换台机器 / 换个用户都解不开，这正是我们要的语义。
//
// 为什么不用 golang.org/x/sys/windows：本工程 go.mod 只有两个依赖（brotli + webview_go），
// 且内核用 CGO_ENABLED=0 编。CryptProtectData 走 syscall.NewLazyDLL 即可，纯 Go、零新依赖。
// （另：syscall 的 NewLazyDLL 只在 Windows 存在，所以本文件带 windows 构建约束。）

import (
	"encoding/base64"
	"errors"
	"strings"
	"syscall"
	"unsafe"
)

var (
	crypt32DLL         = syscall.NewLazyDLL("crypt32.dll")
	procCryptProtect   = crypt32DLL.NewProc("CryptProtectData")
	procCryptUnprotect = crypt32DLL.NewProc("CryptUnprotectData")
	kernel32DLL        = syscall.NewLazyDLL("kernel32.dll")
	procLocalFree      = kernel32DLL.NewProc("LocalFree")
)

// dpapiPrefix 标记「这段字符串是 DPAPI 密文」。带前缀的好处：
// - 老数据 / 手工填的明文（没有前缀）能被 unprotectString 原样放行；
// - 写入失败时也不会把明文伪装成密文。
const dpapiPrefix = "dpapi:"

// cryptprotectUIFORBIDDEN —— 禁止弹任何 UI（服务 / 后台进程必须用这个，否则会卡住）。
const cryptprotectUIFORBIDDEN = 0x01

// dataBlob 对应 Win32 的 DATA_BLOB。
type dataBlob struct {
	cbData uint32
	pbData *byte
}

func newBlob(d []byte) *dataBlob {
	if len(d) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{cbData: uint32(len(d)), pbData: &d[0]}
}

func (b *dataBlob) bytes() []byte {
	out := make([]byte, b.cbData)
	copy(out, unsafe.Slice(b.pbData, b.cbData))
	return out
}

// protectString 把明文加密成 "dpapi:<base64>"。空串原样返回（空 Key 不加密）。
func protectString(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	in := []byte(plain)
	inBlob := newBlob(in)
	var outBlob dataBlob
	r, _, callErr := procCryptProtect.Call(
		uintptr(unsafe.Pointer(inBlob)),
		0, // szDataDescr 可空
		0, // pOptionalEntropy 不用
		0, // pvReserved 必须为 0
		0, // pPromptStruct 不用
		cryptprotectUIFORBIDDEN,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if r == 0 {
		return "", errors.New("CryptProtectData 失败: " + callErr.Error())
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))
	return dpapiPrefix + base64.StdEncoding.EncodeToString(outBlob.bytes()), nil
}

// unprotectString 把 "dpapi:<base64>" 解密回明文。无前缀的串按明文原样返回
// （兼容手工编辑 / 早期数据）。空串返回空串。
func unprotectString(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	if !strings.HasPrefix(enc, dpapiPrefix) {
		return enc, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(enc, dpapiPrefix))
	if err != nil {
		return "", errors.New("DPAPI 密文 base64 解码失败: " + err.Error())
	}
	inBlob := newBlob(raw)
	var outBlob dataBlob
	r, _, callErr := procCryptUnprotect.Call(
		uintptr(unsafe.Pointer(inBlob)),
		0,
		0,
		0,
		0,
		cryptprotectUIFORBIDDEN,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if r == 0 {
		return "", errors.New("CryptUnprotectData 失败: " + callErr.Error())
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(outBlob.pbData)))
	return string(outBlob.bytes()), nil
}
