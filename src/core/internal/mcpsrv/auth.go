package mcpsrv

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
)

// tokenPrefix 是 Bearer 鉴权的前缀。
const tokenPrefix = "Bearer "

// tokenBytes 是生成的 token 的熵长度（字节）。
//
// 32 字节 = 256 bit，base64url 后 43 个字符。取 32 而不是 16 的理由：这个 token
// 保护的是「全部抓包内容」（含密码、cookie、会话票据），暴力猜测的代价必须
// 高到不成立；32 字节已经远超任何现实攻击能力，再长只是让用户复制更累。
const tokenBytes = 32

// ErrNoToken 表示调用方没有配置 token。
var ErrNoToken = errors.New("mcpsrv: 未配置 token")

// NewToken 生成一个新的随机 token（base64url，无填充）。
func NewToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// BearerAuth 返回一个校验 Bearer token 的中间件。
//
// 校验用 crypto/subtle.ConstantTimeCompare 而不是 == 的原因：普通字符串比较
// 会在第一个不同字节处提前返回，攻击者能靠响应时间差逐字节猜出 token。
// 这里的 token 保护的是全部抓包内容，值得按密码学标准处理。
//
// want 为空时一律 401——「没配 token」绝不能等价于「谁都能进」。
func BearerAuth(want string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if want == "" {
			// 与「配了但不匹配」返回同一个响应，避免暴露「这个端点是空口令」。
			unauthorized(w)
			return
		}
		got, ok := bearerToken(r)
		if !ok || !constantTimeEqual(got, want) {
			unauthorized(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// bearerToken 从 Authorization 头里取出 token。
//
// 按 RFC 9110，scheme 是大小写不敏感的（`bearer` / `BEARER` 都合法），
// 有些客户端就发小写。只认精确 "Bearer " 会把这些客户端挡在门外。
func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if len(h) < len(tokenPrefix) {
		return "", false
	}
	if !strings.EqualFold(h[:len(tokenPrefix)], tokenPrefix) {
		return "", false
	}
	tok := strings.TrimSpace(h[len(tokenPrefix):])
	if tok == "" {
		return "", false
	}
	return tok, true
}

func constantTimeEqual(a, b string) bool {
	// ConstantTimeCompare 在长度不同时直接返回 0，本身不泄漏内容；
	// 长度本身不是秘密（token 长度固定）。
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func unauthorized(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="qing-mcp"`)
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}
