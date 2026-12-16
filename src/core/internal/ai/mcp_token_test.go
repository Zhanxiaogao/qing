package ai

import (
	"strings"
	"testing"
)

// 令牌生成格式：`re` 前缀 + 64 位字母数字（总长 66 字符）。
func TestNewMCPTokenShape(t *testing.T) {
	tok, err := NewMCPToken()
	if err != nil {
		t.Fatalf("NewMCPToken: %v", err)
	}
	if !strings.HasPrefix(tok, "re") {
		t.Fatalf("前缀应为 re，实际 %q", tok)
	}
	if len(tok) != 66 {
		t.Fatalf("长度 = %d，want 66（re + 64）", len(tok))
	}
	for _, c := range tok[2:] {
		if !(c >= 'a' && c <= 'z') && !(c >= 'A' && c <= 'Z') && !(c >= '0' && c <= '9') {
			t.Fatalf("出现非字母数字字符 %q：%s", c, tok)
		}
	}
	if same, _ := NewMCPToken(); same == tok {
		t.Fatal("两次生成不应相同")
	}
	// 掩码：前 8 + **** + 后 2
	if got, want := MaskMCPToken(tok), tok[:8]+"****"+tok[len(tok)-2:]; got != want {
		t.Fatalf("掩码 = %q，want %q", got, want)
	}
}

// 旧版单一 token 字段在加载时被清掉。
func TestLegacyMCPTokenCleared(t *testing.T) {
	c := &Config{MCPTokenCipher: "legacy-cipher"}
	c.withDefaults()
	if c.MCPTokenCipher != "" {
		t.Fatalf("旧 token 应被清空，实际 %q", c.MCPTokenCipher)
	}
	if c.MCPTokenEnabled {
		t.Fatal("令牌开关默认必须是关闭")
	}
}

// 建/列/验/删 的完整链路；明文不落盘（列表里只有掩码）。
func TestMCPTokenCRUD(t *testing.T) {
	s := NewStoreInDir(t.TempDir())
	if s.MCPTokenEnabled() {
		t.Fatal("默认必须关闭")
	}
	plain, item, err := s.CreateMCPToken("  本地调试  ")
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}
	if item.Name != "本地调试" {
		t.Fatalf("名称未 trim：%q", item.Name)
	}
	if item.Masked != MaskMCPToken(plain) || strings.Contains(item.Masked, plain) {
		t.Fatalf("掩码不对：%q（明文 %q）", item.Masked, plain)
	}
	if _, _, err := s.CreateMCPToken("  "); err == nil {
		t.Fatal("空名称应被拒绝")
	}
	list := s.ListMCPTokens()
	if len(list) != 1 || list[0].ID != item.ID {
		t.Fatalf("列表 = %+v", list)
	}
	if id, ok := s.VerifyMCPToken(plain); !ok || id != item.ID {
		t.Fatalf("校验失败：id=%q ok=%v", id, ok)
	}
	if _, ok := s.VerifyMCPToken(plain + "x"); ok {
		t.Fatal("错误令牌不该通过")
	}
	s.TouchMCPToken(item.ID)
	got := s.ListMCPTokens()[0]
	if got.UseCount != 1 || got.LastUsedAt.IsZero() {
		t.Fatalf("访问记录未更新：%+v", got)
	}
	if err := s.DeleteMCPToken(item.ID); err != nil {
		t.Fatalf("DeleteMCPToken: %v", err)
	}
	if len(s.ListMCPTokens()) != 0 {
		t.Fatal("删除后列表应为空")
	}
	if _, ok := s.VerifyMCPToken(plain); ok {
		t.Fatal("删除后不该再通过校验")
	}
	if err := s.DeleteMCPToken("nope"); err == nil {
		t.Fatal("删除不存在的令牌应报错")
	}
}

// 开关可切换并持久化。
func TestMCPTokenEnabledSwitch(t *testing.T) {
	dir := t.TempDir()
	s := NewStoreInDir(dir)
	if err := s.SetMCPTokenEnabled(true); err != nil {
		t.Fatalf("SetMCPTokenEnabled: %v", err)
	}
	if !NewStoreInDir(dir).MCPTokenEnabled() {
		t.Fatal("开关没落盘")
	}
}
