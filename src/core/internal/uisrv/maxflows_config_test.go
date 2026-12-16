package uisrv

// Config.MaxFlows 的默认值与 JSON 往返测试。
//
// 语义定板：配置里**从未出现** maxFlows → 出厂默认 defaultMaxFlows（50000）；
// 一旦显式写过（含 0=不限制）→ 按写的来，且 0 必须能落盘、下次读回仍是 0。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"qing/core/internal/certmgr"
	"qing/core/internal/proxy"
)

// newConfigServerIn 在指定目录建一个 Server（配置路径 = <dir>/config.json）。
func newConfigServerIn(t *testing.T, dir string) *Server {
	t.Helper()
	t.Setenv("QING_CONFIG_DIR", dir)
	cm, err := certmgr.NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	p := proxy.New("127.0.0.1:0", cm)
	return New(p, cm, Config{ProxyType: "http", ListenIP: "127.0.0.1", Port: 9000, Theme: "dark"})
}

func TestMaxFlowsConfig_DefaultAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	// ① 无配置文件 → 出厂默认 50000
	s := newConfigServerIn(t, dir)
	s.cfgMu.Lock()
	got := s.cfg.MaxFlows
	s.cfgMu.Unlock()
	if got != defaultMaxFlows {
		t.Fatalf("无配置时 MaxFlows = %d，want %d", got, defaultMaxFlows)
	}

	// ② 显式 0：saveConfig 必须把 0 落盘（字段不加 omitempty）
	s.cfgMu.Lock()
	s.cfg.MaxFlows = 0
	s.cfgMu.Unlock()
	s.saveConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取落盘配置失败：%v", err)
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		t.Fatalf("落盘 JSON 解析失败：%v\n%s", err, data)
	}
	if _, ok := probe["maxFlows"]; !ok {
		t.Fatalf("落盘配置缺少 maxFlows 键（0 被 omitempty 吃掉了）：%s", data)
	}

	// ③ saveConfig → loadConfig 往返：新实例读同一份配置 → 仍是 0（不是默认 50000）
	s2 := newConfigServerIn(t, dir)
	s2.cfgMu.Lock()
	got2 := s2.cfg.MaxFlows
	s2.cfgMu.Unlock()
	if got2 != 0 {
		t.Fatalf("往返后 MaxFlows = %d，want 0（显式 0 未被保留）", got2)
	}

	// ④ 反向：配置里没有该字段 → 保持默认 50000（不能被零值冲掉）
	if err := os.WriteFile(path, []byte(`{"port":9000}`), 0o644); err != nil {
		t.Fatalf("写测试配置失败：%v", err)
	}
	s3 := newConfigServerIn(t, dir)
	s3.cfgMu.Lock()
	got3 := s3.cfg.MaxFlows
	s3.cfgMu.Unlock()
	if got3 != defaultMaxFlows {
		t.Fatalf("配置缺 maxFlows 时 = %d，want %d", got3, defaultMaxFlows)
	}
}

// TestMaxFlowsConfig_NegativeNormalized 覆盖 D-MF-2：负数 maxFlows 必须在
// 「写入 a.cfg 之前」归一为 0（=不限制），保证 GET 读回与 SetMaxFlows 行为一致。
func TestMaxFlowsConfig_NegativeNormalized(t *testing.T) {
	// ① loadConfig 路径：配置里写 maxFlows: -5 → 读回后 a.cfg.MaxFlows 归一到 0。
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"maxFlows":-5}`), 0o644); err != nil {
		t.Fatalf("写测试配置失败：%v", err)
	}
	s := newConfigServerIn(t, dir)
	s.cfgMu.Lock()
	gotLoad := s.cfg.MaxFlows
	s.cfgMu.Unlock()
	if gotLoad != 0 {
		t.Fatalf("loadConfig 读回负数后 MaxFlows = %d，want 0（负数应归一为不限制）", gotLoad)
	}

	// ② POST /api/proxy/config 路径：body maxFlows = -5 → 存入 a.cfg 的值不为负。
	// 配置里显式写 capturing:false / autoDebug:false，避免 handleProxyConfig
	// 触发真实监听绑定（capturingExplicit=true 会让 in.Capturing 沿用当前 false）。
	dir2 := t.TempDir()
	path2 := filepath.Join(dir2, "config.json")
	if err := os.WriteFile(path2, []byte(`{"autoDebug":false,"capturing":false,"maxFlows":100}`), 0o644); err != nil {
		t.Fatalf("写测试配置失败：%v", err)
	}
	s2 := newConfigServerIn(t, dir2)
	req := httptest.NewRequest(http.MethodPost, "/api/proxy/config", strings.NewReader(`{"maxFlows":-5}`))
	rec := httptest.NewRecorder()
	s2.handleProxyConfig(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/proxy/config 返回 %d，want 200；body=%s", rec.Code, rec.Body.String())
	}
	s2.cfgMu.Lock()
	gotPost := s2.cfg.MaxFlows
	s2.cfgMu.Unlock()
	if gotPost < 0 {
		t.Fatalf("POST maxFlows=-5 后 a.cfg.MaxFlows = %d，want 非负", gotPost)
	}
	if gotPost != 0 {
		t.Fatalf("POST maxFlows=-5 后 a.cfg.MaxFlows = %d，want 0（负数应归一）", gotPost)
	}

	// ③ 落盘 / GET 回显一致：POST 后配置文件里的 maxFlows 也应是 0（不是 -5）。
	data, err := os.ReadFile(path2)
	if err != nil {
		t.Fatalf("读取落盘配置失败：%v", err)
	}
	var probe struct {
		MaxFlows json.Number `json:"maxFlows"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		t.Fatalf("落盘 JSON 解析失败：%v\n%s", err, data)
	}
	if probe.MaxFlows.String() != "0" {
		t.Fatalf("落盘 maxFlows = %s，want 0（负数未归一就持久化）", probe.MaxFlows.String())
	}
}
