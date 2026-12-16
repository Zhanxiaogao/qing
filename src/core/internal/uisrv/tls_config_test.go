package uisrv

// 抓包策略配置往来的回归测试。
//
// 重点守三件容易出错的：
// - 默认值必须是「全关」（策略项会改变发往服务端的请求，不能默认替用户做主）；
// - 只提交其它字段时不能把这些开关带着一起改掉；
// - 填错（非法网段 / 只填证书不填私钥）必须 400 且**整条回滚**，
// 绝不能出现「界面显示已生效、实际没生效」。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestTLSConfig_DefaultsAllOff(t *testing.T) {
	srv := newTestServerWithProxy(t)
	if srv.cfg.IgnoreHosts != "" || !srv.cfg.SSLInsecure || srv.cfg.AntiCache || srv.cfg.AntiComp {
		t.Fatalf("出厂默认应为 SSLInsecure=true 且其余策略全关，实际 %+v", srv.cfg)
	}
	if got := srv.srv.IgnoreHosts(); got != "" {
		t.Errorf("代理侧 SkipDecrypt = %q，期望空", got)
	}
	if srv.srv.AntiCache() || srv.srv.AntiComp() {
		t.Error("代理侧 anticache/anticomp 应默认关闭")
	}
	if got := srv.srv.UpstreamTLS(); !got.Insecure || got.ExtraCAFile != "" || got.ClientCertFile != "" {
		t.Errorf("代理侧上游 TLS 应默认放行自签且无额外证书，实际 %+v", got)
	}
}

func TestTLSConfig_ApplyAndPreserve(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	// 一次性提交全部策略项
	body := `{"ignoreHosts":"*.pinned.com, 10.0.0.0/8","sslInsecure":true,"anticache":true,"anticomp":true}`
	rec := postProxyConfig(t, srv, body)
	if rec.Code != 200 {
		t.Fatalf("状态码 = %d（body=%s）", rec.Code, rec.Body.String())
	}
	if got := srv.srv.IgnoreHosts(); got == "" {
		t.Error("代理侧未收到跳过解密列表")
	}
	if !srv.srv.UpstreamTLS().Insecure {
		t.Error("代理侧未开启「不校验上游证书」")
	}
	if !srv.srv.AntiCache() || !srv.srv.AntiComp() {
		t.Error("代理侧未开启 anticache / anticomp")
	}
	if srv.srv.ShouldDecrypt("api.pinned.com") {
		t.Error("*.pinned.com 应当命中跳过解密")
	}

	// 只改主题：策略项必须原样保留（bool 的零值是 false，最容易被误冲掉）
	rec = postProxyConfig(t, srv, `{"theme":"dark"}`)
	if rec.Code != 200 {
		t.Fatalf("只改主题时状态码 = %d", rec.Code)
	}
	if !srv.srv.AntiCache() || !srv.srv.AntiComp() {
		t.Error("只提交主题却把 anticache/anticomp 冲回了默认（缺省沿用逻辑失效）")
	}
	if !srv.srv.UpstreamTLS().Insecure {
		t.Error("只提交主题却把 sslInsecure 冲回了默认")
	}
	if got := srv.srv.IgnoreHosts(); got == "" {
		t.Error("只提交主题却把跳过解密列表清空了")
	}

	// 显式关闭
	rec = postProxyConfig(t, srv, `{"sslInsecure":false,"anticache":false,"anticomp":false,"ignoreHosts":""}`)
	if rec.Code != 200 {
		t.Fatalf("关闭策略时状态码 = %d（body=%s）", rec.Code, rec.Body.String())
	}
	if srv.srv.UpstreamTLS().Insecure || srv.srv.AntiCache() || srv.srv.AntiComp() {
		t.Error("显式关闭未生效")
	}
	if got := srv.srv.IgnoreHosts(); got != "" {
		t.Errorf("清空跳过解密列表未生效：%q", got)
	}

	// GET 要把当前值回给界面（设置面板靠它回填）
	req := httptest.NewRequest(http.MethodGet, "/api/proxy/config", nil)
	req.RemoteAddr = "127.0.0.1:1234"
	grec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(grec, req)
	var out struct {
		Config
	}
	if err := json.Unmarshal(grec.Body.Bytes(), &out); err != nil {
		t.Fatalf("解析 GET 响应失败: %v", err)
	}
	if out.AntiCache || out.AntiComp || out.SSLInsecure {
		t.Error("GET 未反映已关闭的状态")
	}
}

func TestTLSConfig_InvalidRejectedAndRolledBack(t *testing.T) {
	srv := newTestServerWithProxy(t)
	forceCapturingOff(t, srv)

	// 先落一份基线
	if rec := postProxyConfig(t, srv, `{"ignoreHosts":"ok.com","anticache":true}`); rec.Code != 200 {
		t.Fatalf("基线配置失败: %d", rec.Code)
	}

	// 非法网段 → 400 且回滚
	rec := postProxyConfig(t, srv, `{"ignoreHosts":"ok.com, 10.0.0.0/33"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("非法网段状态码 = %d，期望 400（body=%s）", rec.Code, rec.Body.String())
	}
	if got := srv.srv.IgnoreHosts(); got != "ok.com" {
		t.Errorf("非法输入后未回滚：代理侧 = %q", got)
	}
	if srv.cfg.IgnoreHosts != "ok.com" {
		t.Errorf("非法输入后配置未回滚：%q", srv.cfg.IgnoreHosts)
	}

	// 只填客户端证书（缺私钥）→ 400 且回滚
	dir := t.TempDir()
	certOnly := filepath.Join(dir, "c.pem")
	if err := os.WriteFile(certOnly, []byte("-----BEGIN CERTIFICATE-----\nAA==\n-----END CERTIFICATE-----\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rec = postProxyConfig(t, srv, `{"clientCertFile":`+jsonString(certOnly)+`}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("只填客户端证书状态码 = %d，期望 400（body=%s）", rec.Code, rec.Body.String())
	}
	if srv.srv.UpstreamTLS().ClientCertFile != "" {
		t.Error("非法输入后代理侧仍保留了客户端证书配置")
	}
	// 之前的策略不能被这次失败带崩
	if !srv.srv.AntiCache() {
		t.Error("一次失败的策略提交把已生效的 anticache 也清掉了")
	}
}

// jsonString 把 Windows 路径安全地塞进 JSON（反斜杠要转义）。
func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
