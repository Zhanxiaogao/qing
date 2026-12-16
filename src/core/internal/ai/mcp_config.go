package ai

// MCP（Model Context Protocol）端点的配置读写：访问令牌。
//
// 定板（用户）：
// · 令牌是**可命名的多条**，各自带访问记录；掩码显示前 8 + **** + 后 2；
// · 「访问令牌」总开关默认关闭：关 = 端点不校验令牌；开 = 必须带任一生效令牌；
// · 旧版单一 token（MCPTokenCipher）不再沿用，读到就清掉；
// · 权限档/审批已移除（MCP 不再走三档权限）。
//
// 为什么令牌放 ai.json：MCP 与 AI 共用同一个配置文件与 DPAPI 加密工具；
// 明文绝不落盘，只存 DPAPI 密文。

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// mcpTokenAlphabet 是令牌正文的字符集（纯字母数字）。
const mcpTokenAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// mcpTokenLen 是「re」前缀之后的正文长度：总计 66 字符（两个实测样本都是 66）。
const mcpTokenLen = 64

// mcpTokenTouchInterval 是访问记录落盘的最小间隔（避免每次工具调用都写文件）。
const mcpTokenTouchInterval = 3 * time.Second

// PublicMCPToken 是交给界面的令牌视图（不含明文，只有掩码）。
type PublicMCPToken struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Masked    string    `json:"masked"`
	CreatedAt time.Time `json:"createdAt"`
	// LastUsedAt 用指针：零值要**整个字段消失**（界面据此显示「无访问记录」）。
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	UseCount   int64      `json:"useCount,omitempty"`
}

// MCPTokenEnabled 读取「访问令牌」开关。
func (s *Store) MCPTokenEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.configLocked().MCPTokenEnabled
}

// SetMCPTokenEnabled 切换开关并落盘。
func (s *Store) SetMCPTokenEnabled(on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()
	c.MCPTokenEnabled = on
	return s.saveLocked()
}

// AIProxyConfig 读取「AI 调试端口」配置（启用 + 端口）。
func (s *Store) AIProxyConfig() (bool, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()
	return c.AIProxyEnabled, c.AIProxyPort
}

// SetAIProxyConfig 保存「AI 调试端口」配置。
func (s *Store) SetAIProxyConfig(on bool, port int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()
	c.AIProxyEnabled = on
	c.AIProxyPort = port
	return s.saveLocked()
}

// ListMCPTokens 返回全部令牌的界面视图（掩码由密文解密后计算）。
// 解密失败的单条会被跳过（不因一条坏数据让整个列表打不开）。
func (s *Store) ListMCPTokens() []PublicMCPToken {
	s.mu.Lock()
	toks := append([]MCPToken{}, s.configLocked().MCPTokens...)
	s.mu.Unlock()
	out := make([]PublicMCPToken, 0, len(toks))
	for _, t := range toks {
		plain, err := unprotectString(t.Cipher)
		if err != nil {
			continue
		}
		pub := PublicMCPToken{
			ID: t.ID, Name: t.Name, Masked: MaskMCPToken(plain),
			CreatedAt: t.CreatedAt, UseCount: t.UseCount,
		}
		if !t.LastUsedAt.IsZero() {
			used := t.LastUsedAt
			pub.LastUsedAt = &used
		}
		out = append(out, pub)
	}
	return out
}

// CreateMCPToken 新建一条令牌，返回**一次性**明文与界面视图。
func (s *Store) CreateMCPToken(name string) (string, PublicMCPToken, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", PublicMCPToken{}, errors.New("令牌名称不能为空")
	}
	plain, err := NewMCPToken()
	if err != nil {
		return "", PublicMCPToken{}, err
	}
	cipher, err := protectString(plain)
	if err != nil {
		return "", PublicMCPToken{}, err
	}
	id, err := newTokenID()
	if err != nil {
		return "", PublicMCPToken{}, err
	}
	item := MCPToken{ID: id, Name: name, Cipher: cipher, CreatedAt: time.Now()}

	s.mu.Lock()
	c := s.configLocked()
	c.MCPTokens = append(c.MCPTokens, item)
	err = s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		return "", PublicMCPToken{}, err
	}
	return plain, PublicMCPToken{
		ID: item.ID, Name: item.Name, Masked: MaskMCPToken(plain), CreatedAt: item.CreatedAt,
	}, nil
}

// DeleteMCPToken 删除指定令牌。
func (s *Store) DeleteMCPToken(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()
	out := make([]MCPToken, 0, len(c.MCPTokens))
	found := false
	for _, t := range c.MCPTokens {
		if t.ID == id {
			found = true
			continue
		}
		out = append(out, t)
	}
	if !found {
		return errors.New("令牌不存在")
	}
	c.MCPTokens = out
	return s.saveLocked()
}

// VerifyMCPToken 校验明文令牌，命中返回其 id。
// 比较用常量时间，避免按字节泄漏信息。
func (s *Store) VerifyMCPToken(plain string) (string, bool) {
	if strings.TrimSpace(plain) == "" {
		return "", false
	}
	s.mu.Lock()
	toks := append([]MCPToken{}, s.configLocked().MCPTokens...)
	s.mu.Unlock()
	got := []byte(plain)
	for _, t := range toks {
		dec, err := unprotectString(t.Cipher)
		if err != nil {
			continue
		}
		if subtle.ConstantTimeCompare(got, []byte(dec)) == 1 {
			return t.ID, true
		}
	}
	return "", false
}

// TouchMCPToken 记一次成功访问（时间 + 次数）。落盘做节流，最多每 3 秒一次。
func (s *Store) TouchMCPToken(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.configLocked()
	for i := range c.MCPTokens {
		if c.MCPTokens[i].ID != id {
			continue
		}
		c.MCPTokens[i].LastUsedAt = time.Now()
		c.MCPTokens[i].UseCount++
		if time.Since(s.mcpTouchedAt) >= mcpTokenTouchInterval {
			_ = s.saveLocked()
			s.mcpTouchedAt = time.Now()
		}
		return
	}
}

// RevealMCPToken 取回明文（仅用于「复制」按钮；不下发到列表里）。
func (s *Store) RevealMCPToken(id string) (string, error) {
	s.mu.Lock()
	toks := append([]MCPToken{}, s.configLocked().MCPTokens...)
	s.mu.Unlock()
	for _, t := range toks {
		if t.ID != id {
			continue
		}
		return unprotectString(t.Cipher)
	}
	return "", errors.New("令牌不存在")
}

// NewMCPToken 生成一枚令牌：`re` + 64 位字母数字（共 66 字符）。
func NewMCPToken() (string, error) {
	buf := make([]byte, mcpTokenLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	var b strings.Builder
	b.Grow(2 + mcpTokenLen)
	b.WriteString("re")
	for _, v := range buf {
		b.WriteByte(mcpTokenAlphabet[int(v)%len(mcpTokenAlphabet)])
	}
	return b.String(), nil
}

// MaskMCPToken 生成掩码：保留前 8 位与后 2 位，中间以 **** 隐藏。
func MaskMCPToken(plain string) string {
	if len(plain) <= 12 {
		return "****"
	}
	return plain[:8] + "****" + plain[len(plain)-2:]
}

func newTokenID() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// String 便于日志排查（不输出密文）。
func (t MCPToken) String() string {
	return fmt.Sprintf("MCPToken(%s,%s)", t.ID, t.Name)
}
