package uisrv

// Config.FlowBytesBudget（内存护栏）的默认值 / 往返 / **局部更新闸门**测试
// 。
// （去截断）：BodySizeLimit（单条正文裁剪）已随「记录正文体积上限」功能移除，
// 本测试只守 FlowBytesBudget。
//
// ⚠ 关键安全性质：前端**暂无**该设置项 ⇒ 普通「应用设置」请求里**不带** flowBytesBudget 键，
// 必须由闸门 `if !has("flowBytesBudget")` 保留现值，**不能被冲成 0**（否则用户设的预算会被静默清掉）。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFlowBytesBudgetConfig_DefaultAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	// ① 无配置 → 沿用出厂默认 512MB（T6 起默认打开，不再是 0=关闭）
	s := newConfigServerIn(t, dir)
	s.cfgMu.Lock()
	got := s.cfg.FlowBytesBudget
	s.cfgMu.Unlock()
	if got != defaultFlowBytesBudget {
		t.Fatalf("无配置时 FlowBytesBudget = %d，want %d（出厂默认）", got, defaultFlowBytesBudget)
	}
	if b := s.srv.FlowBytesBudget(); b != defaultFlowBytesBudget {
		t.Fatalf("无配置时内核未拿到预算：srv.FlowBytesBudget() = %d", b)
	}

	// ①b profile 里显式写 0 = 关闭，不能被出厂默认盖回去
	dir0 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir0, "config.json"),
		[]byte(`{"flowBytesBudget":0}`), 0o644); err != nil {
		t.Fatalf("写配置文件失败：%v", err)
	}
	s0 := newConfigServerIn(t, dir0)
	s0.cfgMu.Lock()
	gotZero := s0.cfg.FlowBytesBudget
	s0.cfgMu.Unlock()
	if gotZero != 0 {
		t.Fatalf("显式 0 被默认值盖回：FlowBytesBudget=%d，want 0", gotZero)
	}
	if b := s0.srv.FlowBytesBudget(); b != 0 {
		t.Fatalf("显式 0 时内核预算应为关闭，实得 %d", b)
	}

	// ② 配置文件里有该键 → 读回一致
	if err := os.WriteFile(path, []byte(`{"flowBytesBudget":1048576}`), 0o644); err != nil {
		t.Fatalf("写测试配置失败：%v", err)
	}
	s2 := newConfigServerIn(t, dir)
	s2.cfgMu.Lock()
	got2 := s2.cfg.FlowBytesBudget
	s2.cfgMu.Unlock()
	if got2 != 1048576 {
		t.Fatalf("读回 FlowBytesBudget = %d，want 1048576", got2)
	}

	// ③ POST 带该键 → 存入 cfg 且**应用到 proxy**
	dir3 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir3, "config.json"),
		[]byte(`{"autoDebug":false,"capturing":false}`), 0o644); err != nil {
		t.Fatalf("写测试配置失败：%v", err)
	}
	s3 := newConfigServerIn(t, dir3)
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(`{"flowBytesBudget":2097152}`))
	rec := httptest.NewRecorder()
	s3.handleProxyConfig(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/proxy/config 返回 %d，want 200；body=%s", rec.Code, rec.Body.String())
	}
	s3.cfgMu.Lock()
	gotPost := s3.cfg.FlowBytesBudget
	s3.cfgMu.Unlock()
	if gotPost != 2097152 {
		t.Fatalf("POST 后 cfg.FlowBytesBudget = %d，want 2097152", gotPost)
	}
	if b := s3.srv.FlowBytesBudget(); b != 2097152 {
		t.Fatalf("POST 后未应用到 proxy：srv.FlowBytesBudget() = %d", b)
	}

	// ④ ⭐ 局部更新闸门：后续 POST **不带**该键（模拟前端「应用设置」）⇒ 现值必须保留
	req2 := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(`{"maxFlows":1234}`))
	rec2 := httptest.NewRecorder()
	s3.handleProxyConfig(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("第二次 POST 返回 %d，want 200", rec2.Code)
	}
	s3.cfgMu.Lock()
	gotKeep := s3.cfg.FlowBytesBudget
	s3.cfgMu.Unlock()
	if gotKeep != 2097152 {
		t.Fatalf("不带该键的 POST 把 FlowBytesBudget 冲成了 %d（want 2097152，闸门失效）", gotKeep)
	}
	if b := s3.srv.FlowBytesBudget(); b != 2097152 {
		t.Fatalf("不带该键的 POST 把 proxy 侧预算冲成了 %d", b)
	}

	// ⑤ 落盘 JSON 含该键
	data, err := os.ReadFile(filepath.Join(dir3, "config.json"))
	if err != nil {
		t.Fatalf("读取落盘配置失败：%v", err)
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		t.Fatalf("落盘 JSON 解析失败：%v\n%s", err, data)
	}
	if _, ok := probe["flowBytesBudget"]; !ok {
		t.Fatalf("落盘配置缺少 flowBytesBudget 键：%s", data)
	}

	// ⑥ 关掉（显式 0）⇒ cfg 与 proxy 都归零
	req3 := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(`{"flowBytesBudget":0}`))
	rec3 := httptest.NewRecorder()
	s3.handleProxyConfig(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("第三次 POST 返回 %d，want 200", rec3.Code)
	}
	if b := s3.srv.FlowBytesBudget(); b != 0 {
		t.Fatalf("显式 0 后 proxy 侧预算应关闭，实际 %d", b)
	}

	// ⑦ 显式 0 必须落盘、并在下次启动读回 0。
	// 曾用 omitempty ⇒ 0 被从 JSON 删掉 ⇒ 重启时 probe 找不到键 ⇒ 出厂默认 512MB
	// 把「用户已关闭」悄悄反向打开（bodySizeLimit 同病）。这里锁住这条产品路径。
	s4 := newConfigServerIn(t, dir3)
	s4.cfgMu.Lock()
	gotReload := s4.cfg.FlowBytesBudget
	s4.cfgMu.Unlock()
	if gotReload != 0 {
		t.Fatalf("重启后 FlowBytesBudget = %d，want 0（显式关闭被默认值覆盖）", gotReload)
	}
	if b := s4.srv.FlowBytesBudget(); b != 0 {
		t.Fatalf("重启后内核预算 = %d，want 0", b)
	}
}
