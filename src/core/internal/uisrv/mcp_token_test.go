package uisrv

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// mcpAuthorize：开关关 → 放行；开 → 必须带有效 Bearer，并记一次访问。
func TestMCPAuthorize(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())
	req := func(tok string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		if tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		return r
	}

	// 默认关闭：不带令牌也放行
	if err := s.mcpAuthorize(req("")); err != nil {
		t.Fatalf("令牌关闭时应放行，实际 %v", err)
	}

	plain, item, err := s.aiStore.CreateMCPToken("测试")
	if err != nil {
		t.Fatalf("CreateMCPToken: %v", err)
	}
	if err := s.aiStore.SetMCPTokenEnabled(true); err != nil {
		t.Fatalf("SetMCPTokenEnabled: %v", err)
	}

	if err := s.mcpAuthorize(req("")); err == nil {
		t.Fatal("开启后无令牌应被拒")
	}
	if err := s.mcpAuthorize(req("re")); err == nil {
		t.Fatal("错误令牌应被拒")
	}
	if err := s.mcpAuthorize(req(plain)); err != nil {
		t.Fatalf("正确令牌应放行，实际 %v", err)
	}
	// 记录一次访问
	if got := s.aiStore.ListMCPTokens()[0]; got.ID != item.ID || got.UseCount != 1 {
		t.Fatalf("访问记录未更新：%+v", got)
	}
	// 大小写不敏感的 Bearer 前缀也应接受
	r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	r.Header.Set("Authorization", "bearer "+plain)
	if err := s.mcpAuthorize(r); err != nil {
		t.Fatalf("bearer 小写应接受，实际 %v", err)
	}
}

// /api/mcp/tokens 的增删改查（HTTP 层）。
func TestMCPTokensHTTP(t *testing.T) {
	s := newAIServerIn(t, t.TempDir())

	// 空列表
	rec := httptest.NewRecorder()
	s.handleMCPTokens(rec, httptest.NewRequest(http.MethodGet, "/api/mcp/tokens", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"tokens":[]`) {
		t.Fatalf("空列表返回 = %d %s", rec.Code, rec.Body.String())
	}

	// 新建
	rec = httptest.NewRecorder()
	s.handleMCPTokens(rec, tokenReq(http.MethodPost, "/api/mcp/tokens", `{"name":"CI"}`))
	if rec.Code != 200 {
		t.Fatalf("新建返回 = %d %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Token string `json:"token"`
		Item  struct {
			ID     string `json:"id"`
			Masked string `json:"masked"`
		} `json:"item"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Token == "" || created.Item.ID == "" {
		t.Fatalf("新建返回解析失败：%s", rec.Body.String())
	}
	if !strings.Contains(created.Item.Masked, "****") {
		t.Fatalf("掩码缺失：%q", created.Item.Masked)
	}

	// 列表应只给掩码，不回明文
	rec = httptest.NewRecorder()
	s.handleMCPTokens(rec, httptest.NewRequest(http.MethodGet, "/api/mcp/tokens", nil))
	body := rec.Body.String()
	if strings.Contains(body, created.Token) {
		t.Fatalf("列表泄漏了明文令牌：%s", body)
	}

	// 开关
	rec = httptest.NewRecorder()
	s.handleMCPTokens(rec, tokenReq(http.MethodPut, "/api/mcp/tokens", `{"enabled":true}`))
	if rec.Code != 200 || !s.aiStore.MCPTokenEnabled() {
		t.Fatalf("开关失败：%d %s", rec.Code, rec.Body.String())
	}

	// 删除
	rec = httptest.NewRecorder()
	s.handleMCPTokens(rec, httptest.NewRequest(http.MethodDelete, "/api/mcp/tokens?id="+created.Item.ID, nil))
	if rec.Code != 200 || len(s.aiStore.ListMCPTokens()) != 0 {
		t.Fatalf("删除失败：%d %s", rec.Code, rec.Body.String())
	}

	// 删除不存在的 → 404
	rec = httptest.NewRecorder()
	s.handleMCPTokens(rec, httptest.NewRequest(http.MethodDelete, "/api/mcp/tokens?id=zzz", nil))
	if rec.Code != 404 {
		t.Fatalf("删不存在应 404，实际 %d", rec.Code)
	}
}

func tokenReq(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	return r
}
