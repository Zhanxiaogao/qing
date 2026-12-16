package mcpsrv

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"
)

// ActiveClientWindow 是「MCP 实例正在运行中」的活跃窗口。
//
// 为什么不用 SDK 的 session 数：Streamable HTTP 的会话只增不减（SDK 默认
// SessionTimeout=0），客户端每重连一次就多一个 session。实测一个 AI 客户端
// 能把「实例数」顶到 104，而真正在用的只有 1 个。这里改成按 HTTP 请求记账：
// 最近 5 分钟内有请求的客户端才算运行中。
const ActiveClientWindow = 5 * time.Minute

// clientTracker 记录每个客户端最后一次请求的时刻。
//
// 身份口径：
// - 启用访问令牌时按令牌区分（只存 SHA-256 前缀，不保存明文）；
// - 未启用令牌时按 IP + User-Agent 区分。
//
// 同一个客户端反复重连、开多个 session 都只算 1 个。
type clientTracker struct {
	mu   sync.Mutex
	seen map[string]time.Time
	now  func() time.Time
}

func newClientTracker() *clientTracker {
	return &clientTracker{seen: make(map[string]time.Time), now: time.Now}
}

func (t *clientTracker) touch(key string) {
	if t == nil || key == "" {
		return
	}
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seen[key] = now
	// 顺手裁剪过期记录，避免长时间运行后 map 只增不减。
	for k, at := range t.seen {
		if now.Sub(at) > ActiveClientWindow {
			delete(t.seen, k)
		}
	}
}

// count 返回最近 window 内有请求的客户端数。
func (t *clientTracker) count(window time.Duration) int {
	if t == nil {
		return 0
	}
	now := t.now()
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for k, at := range t.seen {
		if now.Sub(at) <= window {
			n++
		} else {
			delete(t.seen, k)
		}
	}
	return n
}

// clientKey 生成客户端身份。tokenAuth=true 表示当前启用了访问令牌。
func clientKey(r *http.Request, tokenAuth bool) string {
	if r == nil {
		return ""
	}
	if tokenAuth {
		if tok, ok := bearerToken(r); ok {
			sum := sha256.Sum256([]byte(tok))
			return "tok:" + hex.EncodeToString(sum[:8])
		}
	}
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return "ipua:" + host + "|" + r.UserAgent()
}
