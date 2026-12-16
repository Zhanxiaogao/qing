package uisrv

// 无痕模式（Incognito）的配置往返测试。
//
// 背景：Incognito 是本轮新增的 bool 字段。`saveConfig` 会把它落盘，但
// `loadConfig` **漏了回读** —— 复核实测的后果是：
//
// 磁盘 config.json incognito=true → 启动后内存 incognito=false
// → 无痕实际不生效（流量照常写历史）
// → 再改一次任何无关设置，磁盘的 true 被写成 false（用户设置永久丢失）
//
// 这里钉住三条语义：
// 1. 显式写 true → 重启后仍是 true（本轮修复的核心）
// 2. 显式写 false → 重启后是 false（不能被默认值冲成 true）
// 3. 老配置没有该键 → 沿用当前内存值（不因零值误判）

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// incognitoConfigPath 返回该 Server 的配置文件路径。
func incognitoConfigPath(t *testing.T, s *Server) string {
	t.Helper()
	return filepath.Join(filepath.Dir(s.configPath), "config.json")
}

func TestIncognitoConfig_RoundTripTrue(t *testing.T) {
	dir := t.TempDir()
	s := newConfigServerIn(t, dir)

	s.cfgMu.Lock()
	s.cfg.Incognito = true
	s.cfgMu.Unlock()
	s.saveConfig()

	// 落盘必须真的有 incognito:true
	path := incognitoConfigPath(t, s)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取落盘配置失败：%v", err)
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil {
		t.Fatalf("落盘 JSON 解析失败：%v\n%s", err, data)
	}
	if raw, ok := probe["incognito"]; !ok {
		t.Fatalf("落盘配置缺少 incognito 键：%s", data)
	} else if string(raw) != "true" {
		t.Fatalf("落盘 incognito = %s，want true", raw)
	}

	// 关键：重启（新建 Server 会走 loadConfig）后必须读回来
	s2 := newConfigServerIn(t, dir)
	s2.cfgMu.Lock()
	got := s2.cfg.Incognito
	s2.cfgMu.Unlock()
	if !got {
		t.Fatalf("重启后 Incognito = false，want true（loadConfig 没回读，无痕会静默失效）")
	}
}

func TestIncognitoConfig_RoundTripFalse(t *testing.T) {
	dir := t.TempDir()
	s := newConfigServerIn(t, dir)

	// 先开再关，确保落盘是显式 false
	s.cfgMu.Lock()
	s.cfg.Incognito = true
	s.cfgMu.Unlock()
	s.saveConfig()

	s.cfgMu.Lock()
	s.cfg.Incognito = false
	s.cfgMu.Unlock()
	s.saveConfig()

	s2 := newConfigServerIn(t, dir)
	s2.cfgMu.Lock()
	got := s2.cfg.Incognito
	s2.cfgMu.Unlock()
	if got {
		t.Fatalf("显式关闭后重启 Incognito = true，want false（不能把显式 false 当缺省）")
	}
}

func TestIncognitoConfig_MissingKeyKeepsDefault(t *testing.T) {
	dir := t.TempDir()

	// 手写一份**不含** incognito 的老配置
	old := `{"proxyType":"http","listenIP":"127.0.0.1","port":9000,"theme":"dark"}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(old), 0o644); err != nil {
		t.Fatalf("写老配置失败：%v", err)
	}

	s := newConfigServerIn(t, dir)
	s.cfgMu.Lock()
	got := s.cfg.Incognito
	s.cfgMu.Unlock()
	// 出厂默认是 false；关键是**不能因为「键不存在」而报错或异常**
	if got {
		t.Fatalf("老配置（无 incognito 键）读到 true，want false（出厂默认）")
	}
}
