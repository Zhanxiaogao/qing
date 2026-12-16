package uisrv

// HTTP/2 配置往来的回归测试。
//
// 重点守两件容易出错的事：
// - 出厂默认必须是**开启**（老配置文件里没有 h2Enabled 字段，不能被 JSON 零值冲成关闭）；
// - 只提交其它字段时不能把 h2 开关带着一起改掉。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func postProxyConfig(t *testing.T, srv *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func TestH2Config_DefaultEnabled(t *testing.T) {
	srv := newTestServerWithProxy(t)
	if !srv.cfg.H2Enabled {
		t.Error("出厂默认 H2Enabled 应为 true（老配置没有该字段时必须保持开启）")
	}
	if !srv.srv.HTTP2Enabled() {
		t.Error("出厂默认应当把 HTTP/2 同步给代理")
	}
}

func TestH2Config_ToggleRoundTrip(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	// 显式关闭
	rec := postProxyConfig(t, srv, `{"h2Enabled": false}`)
	if rec.Code != 200 {
		t.Fatalf("关闭 h2 状态码 = %d（body=%s）", rec.Code, rec.Body.String())
	}
	if srv.srv.HTTP2Enabled() {
		t.Fatal("提交 h2Enabled=false 后代理侧仍开启（配置没生效）")
	}

	// 只提交别的字段：不能把 h2 带着一起改回默认
	rec = postProxyConfig(t, srv, `{"theme": "dark"}`)
	if rec.Code != 200 {
		t.Fatalf("只改主题时状态码 = %d", rec.Code)
	}
	if srv.srv.HTTP2Enabled() {
		t.Fatal("只提交其它字段却把 h2Enabled 冲回了默认值（缺省沿用逻辑失效）")
	}

	// 显式开启
	rec = postProxyConfig(t, srv, `{"h2Enabled": true}`)
	if rec.Code != 200 {
		t.Fatalf("开启 h2 状态码 = %d", rec.Code)
	}
	if !srv.srv.HTTP2Enabled() {
		t.Fatal("提交 h2Enabled=true 后代理侧仍未开启")
	}

	// GET 要能把当前值回给界面（设置面板靠它回填勾选态）。
	// 注意 GET 的响应形状是「Config 内嵌 + systemProxyActual」，字段在**顶层**；
	// 而 POST 的响应是 {"ok":…,"config":{…}}（内嵌一层）。两者不一样，别抄错。
	req := httptest.NewRequest(http.MethodGet, "/api/proxy/config", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	grec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(grec, req)
	var out struct {
		Config
		SystemProxyActual bool `json:"systemProxyActual"`
	}
	if err := json.Unmarshal(grec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析 GET 响应失败: %v", err)
	}
	if !out.H2Enabled {
		t.Error("GET /api/proxy/config 未返回 h2Enabled=true（界面无法回填勾选态）")
	}
}
